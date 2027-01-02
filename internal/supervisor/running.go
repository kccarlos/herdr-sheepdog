package supervisor

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// What an agent still has running after its turn
// (dev/reference/ws-contract.md "What still runs"), and the usage limit that
// its turn stopped at. Nothing here stops anything or goes on by itself, no
// model gets it, and only the numbers are logged.

// Running is how many things an agent started still run.
type Running struct {
	Commands int `json:"commands"`
	Agents   int `json:"agents"`
}

// Any reports whether something runs.
func (r Running) Any() bool { return r.Commands+r.Agents > 0 }

// words is "1 command still runs", "" for nothing.
func (r Running) words() string {
	var what []string
	for _, k := range []struct {
		n   int
		one string
	}{{r.Commands, "command"}, {r.Agents, "sub-agent"}} {
		switch {
		case k.n == 1:
			what = append(what, "1 "+k.one)
		case k.n > 1:
			what = append(what, fmt.Sprintf("%d %ss", k.n, k.one))
		}
	}
	switch r.Commands + r.Agents {
	case 0:
		return ""
	case 1:
		return what[0] + " still runs"
	}
	return strings.Join(what, " and ") + " still run"
}

const (
	// runningEvery is how often an agent at rest with something running is looked at.
	runningEvery = 5 * time.Second
	// runningHolds is how long after the end of its turn what an agent left running
	// holds back its finish and keeps the computer awake: a server never ends.
	runningHolds = push.FinishWait
)

// background is what an agent left running, and what of it failed after its
// turn.
type background struct{ runs, failed Running }

// runningSeen holds the last numbers of each agent that has any.
type runningSeen struct {
	mu     sync.Mutex
	now    map[string]background
	looked time.Time
}

func (s *Supervisor) work(row state.Agent) workerlog.Work {
	if hc.IsRemote(row.PaneID) || s.cfg.WorkerLog == nil {
		return workerlog.Work{}
	}
	w, err := s.cfg.WorkerLog.Work(row.PaneID, workerSessionWithRoots(row, workerlog.ProcessRoots{}))
	if err != nil {
		return workerlog.Work{} // the journal says why (worker.session_missing)
	}
	return w
}

func count(w workerlog.Work, row state.Agent) (b background) {
	rests := row.State == herdr.StateDone || row.State == herdr.StateIdle
	for _, j := range w.Jobs {
		n := &b.runs
		switch {
		case j.State == workerlog.JobRunning:
		case j.AfterTurn && rests:
			n = &b.failed
		default:
			continue
		}
		if j.Kind == workerlog.JobAgent {
			n.Agents++
		} else {
			n.Commands++
		}
	}
	return b
}

// Background counts what the agent in paneID has running now, and what of it
// failed since its last turn ended.
func (s *Supervisor) Background(paneID string) (runs, failed Running) {
	b, _ := s.backgroundOf(paneID)
	return b.runs, b.failed
}

// StillRuns is the first half of Background.
func (s *Supervisor) StillRuns(paneID string) Running {
	runs, _ := s.Background(paneID)
	return runs
}

func (s *Supervisor) backgroundOf(paneID string) (background, workerlog.Work) {
	var b background
	var w workerlog.Work
	if row, ok := s.store.Get(paneID); ok {
		w = s.work(row)
		b = count(w, row)
	}
	s.noteRunning(paneID, b)
	return b, w
}

// restsSince is when the agent's turn ended, by its record when that says it.
func restsSince(row state.Agent, w workerlog.Work) time.Time {
	if !w.Ended.IsZero() && (row.State == herdr.StateDone || row.State == herdr.StateIdle) {
		return w.Ended
	}
	return row.StateSince
}

// noteRunning says agent.running when the numbers of a pane changed.
func (s *Supervisor) noteRunning(paneID string, b background) {
	r := &s.running
	r.mu.Lock()
	was := r.now[paneID]
	if b != (background{}) {
		if r.now == nil {
			r.now = map[string]background{}
		}
		r.now[paneID] = b
	} else {
		delete(r.now, paneID)
	}
	r.mu.Unlock()
	if was != b {
		s.log.Log(logSource, "agent.running", paneID, map[string]any{"commands": b.runs.Commands, "agents": b.runs.Agents, "failed": b.failed.Commands + b.failed.Agents})
	}
}

// runningTick looks again at the agents that had something running: one that
// ends need not start a turn. Run calls it every second.
func (s *Supervisor) runningTick() {
	now, r := s.cfg.Now(), &s.running
	r.mu.Lock()
	if len(r.now) == 0 || now.Sub(r.looked) < runningEvery {
		r.mu.Unlock()
		return
	}
	r.looked = now
	panes := make([]string, 0, len(r.now))
	for pane := range r.now {
		panes = append(panes, pane)
	}
	r.mu.Unlock()
	for _, pane := range panes {
		s.StillRuns(pane)
	}
}

// AnythingRuns reports whether an agent of this computer that is done left
// something running that keeps the computer awake ("Keep the computer awake while
// agents work"). One that waits for the user does not, nor one that was put away;
// one that works does so itself.
func (s *Supervisor) AnythingRuns(context.Context) bool {
	return slices.ContainsFunc(s.store.List(), func(row state.Agent) bool {
		if row.State != herdr.StateDone && row.State != herdr.StateIdle || s.asksNow(row.PaneID) || s.rowOf(row.PaneID).Away != nil {
			return false
		}
		b, w := s.backgroundOf(row.PaneID)
		return b.runs.Any() && s.since(restsSince(row, w)) < runningHolds
	})
}

// warm reads the records for the first time, which can take half a second for a
// long one, before a client asks for the state; and it forgets a usage limit of
// an agent that went on while the daemon was down. Run starts it.
func (s *Supervisor) warm() {
	var wg sync.WaitGroup
	slots := make(chan struct{}, warmAtOnce)
	for _, row := range s.store.List() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			s.StillRuns(row.PaneID)
			s.checkUsageLimit(row)
		}()
	}
	wg.Wait()
}

// warmAtOnce is how many records are read at the same time.
const warmAtOnce = 4

// checkUsageLimit clears the limit of an agent whose record no longer ends at one.
func (s *Supervisor) checkUsageLimit(row state.Agent) {
	if row.UsageLimit == nil || s.cfg.WorkerLog == nil || hc.IsRemote(row.PaneID) {
		return
	}
	d, err := s.cfg.WorkerLog.Tail(workerSessionWithRoots(row, workerlog.ProcessRoots{}))
	if err != nil {
		return // nobody knows
	}
	if _, still := d.Error.UsageLimit(); !still {
		s.noteUsageLimit(row.PaneID, nil)
	}
}

func (s *Supervisor) since(t time.Time) time.Duration { return s.cfg.Now().Sub(t) }

// PushStillRuns is the sentence that the notification of a finish ends with when
// it goes out, "" when nothing runs.
func (s *Supervisor) PushStillRuns(paneID string) string {
	if words := s.StillRuns(paneID).words(); words != "" {
		return words + "."
	}
	return ""
}

// The limits of an AgentJob.
const (
	jobTitle   = 120     // letters
	jobOutput  = 4 << 10 // bytes
	jobOutputs = 5       // how many of a list have their output
	jobCommand = 500     // letters
)

// AgentJob is one thing an agent started, for the user's own screens.
type AgentJob struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	State     string     `json:"state"`
	Began     *time.Time `json:"began,omitempty"`
	Ended     *time.Time `json:"ended,omitempty"`
	Output    string     `json:"output,omitempty"`
	OutputCut bool       `json:"output_cut,omitempty"`
	// Command is there only for one that is asked for alone.
	Command string `json:"command,omitempty"`
	// Answer is a sub-agent's.
	Answer    string `json:"answer,omitempty"`
	AnswerCut bool   `json:"answer_cut,omitempty"`
}

// RunningJobs is what the agent in paneID started, what runs first, or, with an
// id, that one alone. Its secrets are masked before the text is cut: half a
// secret no longer looks like one.
func (s *Supervisor) RunningJobs(paneID, id string) []AgentJob {
	row, _, ok := s.windowAgent(paneID, false)
	if !ok {
		return nil
	}
	var out []AgentJob
	outputs := 0
	for _, j := range s.work(row).Jobs {
		if id != "" && j.ID != id {
			continue
		}
		a := AgentJob{ID: j.ID, Kind: j.Kind, State: j.State, Title: s.jobLine(j.Title), Began: utcTime(j.Began), Ended: utcTime(j.Ended)}
		open := j.State != workerlog.JobDone && j.State != workerlog.JobStopped
		if j.Kind == workerlog.JobAgent {
			a.Answer, a.AnswerCut = cutText(s.cfg.Redactor.String(j.Answer), jobOutput)
		} else if id != "" || open && outputs < jobOutputs {
			if outputs++; id != "" {
				a.Command = cutLetters(strings.TrimSpace(s.cfg.Redactor.String(j.Command)), jobCommand)
			}
			text, whole := j.Output()
			a.Output, a.OutputCut = outputEnd(s.cfg.Redactor.String(text), jobOutput)
			a.OutputCut = a.Output != "" && (a.OutputCut || !whole)
		}
		out = append(out, a)
	}
	return out
}

// cutText is the beginning of text, at most most bytes.
func cutText(text string, most int) (string, bool) {
	if len(text) <= most {
		return text, false
	}
	return strings.TrimSpace(strings.ToValidUTF8(text[:most], "")), true
}

func utcTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	t = t.UTC().Truncate(time.Second)
	return &t
}

// jobLine is the first line of a title, masked and cut.
func (s *Supervisor) jobLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s.cfg.Redactor.String(text)), "\n")
	return cutLetters(strings.Join(strings.Fields(line), " "), jobTitle)
}

func cutLetters(text string, most int) string {
	if r := []rune(text); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return text
}

// outputEnd is the end of text, whole lines of at most most bytes; of a longer
// last line its end.
func outputEnd(text string, most int) (end string, cut bool) {
	if len(text) <= most {
		return text, false
	}
	end = strings.ToValidUTF8(text[len(text)-most:], "")
	if _, rest, ok := strings.Cut(end, "\n"); ok && text[len(text)-most-1] != '\n' && strings.TrimSpace(rest) != "" {
		end = rest
	}
	return end, true
}

// noteUsageLimit keeps on the row that the agent's turn stopped at its usage
// limit, until it works again or is gone (stop is nil then).
func (s *Supervisor) noteUsageLimit(paneID string, stop *workerlog.TurnError) {
	var limit *state.UsageLimit
	if which, ok := stop.UsageLimit(); ok {
		limit = &state.UsageLimit{Which: which, Resets: workerlog.Clip(stop.ResetsAt, 60), ResetsAt: s.limitReset(stop)}
	}
	row, ok := s.store.Get(paneID)
	if !ok || limit == nil && row.UsageLimit == nil {
		return
	}
	if _, err := s.store.Update(paneID, func(a *state.Agent) { a.UsageLimit = limit }); err != nil {
		s.log.Log(logSource, "supervisor.state_error", paneID, map[string]any{"error": err.Error()})
	}
}

// limitZone is what a sentence must name before its time is told as an instant.
var limitZone = regexp.MustCompile(`\((?:UTC|[A-Za-z_]+/[A-Za-z0-9_/+-]+)\)`)

// sessionLongest is more than the limit of 5 hours ever lasts.
const sessionLongest = 6 * time.Hour

// limitReset is when the limit ends, nil unless the program gave a number or a
// time with its zone: "3pm" alone would be a guess. It is the first such moment
// after the program wrote it, however late it is read.
func (s *Supervisor) limitReset(stop *workerlog.TurnError) *time.Time {
	if stop.ResetAfter <= 0 && !limitZone.MatchString(stop.Message) {
		return nil
	}
	from := stop.At
	if from.IsZero() {
		from = s.cfg.Now()
	}
	at := projects.LimitReset(stop, from)
	if which, _ := stop.UsageLimit(); at != nil && which == "session" && at.Sub(from) > sessionLongest {
		return nil
	}
	return at
}
