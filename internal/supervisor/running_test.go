package supervisor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// runWorld is a muteWorld whose agent is the recorded Claude Code session.
type runWorld struct {
	*muteWorld
	t     *testing.T
	lines []string
	path  string
	dir   string // of Claude Code's session files
}

const runPane = "w5:p1"

func newRunWorld(t *testing.T, opts ...func(*Config)) *runWorld {
	t.Helper()
	recorded, err := os.ReadFile("../workerlog/testdata/clauderunning/2.1.358-main.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	retry := journalRetry
	journalRetry = 0 // the record is there
	t.Cleanup(func() { journalRetry = retry })
	w := &runWorld{muteWorld: newMuteWorld(t, nil, Normal), t: t, lines: strings.SplitAfter(string(recorded), "\n"), dir: t.TempDir()}
	w.path = filepath.Join(t.TempDir(), "11111111-2222-4333-8444-555555555555.jsonl")
	w.clock.Advance(time.Date(2027, 1, 1, 23, 49, 15, 0, time.UTC).Sub(w.clock.Now())) // just after line 9
	w.sup.editReadFor = 50 * time.Millisecond                                          // no question here is about a change
	w.sup.cfg.WorkerLog = workerlog.New(workerlog.Options{
		ClaudeProjects: t.TempDir(), ClaudeSessions: w.dir, CodexSessions: t.TempDir(),
		Now: func() time.Time { return w.clock.Now() }, Alive: func(int) bool { return true }, ProcStart: func(int) string { return "14098" },
	})
	for _, opt := range opts {
		opt(&w.sup.cfg)
	}
	session, err := os.ReadFile("../workerlog/testdata/clauderunning/2.1.358-session.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, "4242.json"), session, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.Update(runPane, func(a *state.Agent) {
		a.Kind, a.SessionSource, a.SessionKind, a.SessionValue = "claude", "herdr:claude", herdr.SessionKindPath, w.path
	}); err != nil {
		t.Fatal(err)
	}
	w.aged(t, runPane)
	return w
}

func (w *runWorld) record(n int) {
	w.t.Helper()
	if err := os.WriteFile(w.path, []byte(strings.Join(w.lines[:n], "")), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *runWorld) tick(d time.Duration) {
	w.clock.Advance(d)
	w.sup.runningTick()
	w.sup.sendDueFinishes()
}

func (w *runWorld) finish() { w.transition(runPane, herdr.StateWorking, herdr.StateDone) }
func (w *runWorld) work()   { w.transition(runPane, herdr.StateDone, herdr.StateWorking) }

// The recorded session: three commands outlive the turn; each end wakes the
// agent for a short turn. Catches a "finished" on the phone while a build runs,
// and one for each of those turns.
func TestPlainFinishWaitsForWhatRuns(t *testing.T) {
	w := newRunWorld(t)
	w.record(9)
	w.finish()
	w.tick(2 * time.Minute)
	wantNotices(t, w.muteWorld)
	for _, line := range []int{14, 19} { // one failed, then one ended well: the agent says so each time
		w.record(line)
		w.work()
		w.clock.Advance(time.Second)
		w.finish()
		w.tick(2 * time.Minute)
		wantNotices(t, w.muteWorld)
	}
	w.record(22) // the last was stopped
	w.tick(runningEvery)
	wantNotices(t, w.muteWorld)
	w.tick(finishSettle)
	wantNotices(t, w.muteWorld, "plain done w5:p1: auth finished.")
	w.tick(time.Hour)
	wantNotices(t, w.muteWorld, "plain done w5:p1: auth finished.")
}

// A server never ends: 15 minutes after the turn the finish goes, once. What the
// agent says later of an end is no second one, what it does for the user is.
func TestPlainFinishDoesNotWaitForEver(t *testing.T) {
	const docs, auth = "plain done w6:p1: docs finished.", "plain done w5:p1: auth finished."
	w := newRunWorld(t)
	w.addAgent("w6:p1", "docs", "codex", herdr.StateWorking)
	w.aged(t, "w6:p1")
	w.record(9)
	w.finish()
	w.tick(time.Minute)
	w.transition("w6:p1", herdr.StateWorking, herdr.StateDone)
	w.tick(finishSettle)
	wantNotices(t, w.muteWorld, docs) // the one that waits holds up no other
	w.tick(5 * time.Minute)
	w.record(14) // one failed and the agent said so: the wait does not begin again
	w.work()
	w.finish()
	w.tick(7*time.Minute + 30*time.Second)
	wantNotices(t, w.muteWorld, docs) // at 13 minutes and 40 seconds
	if !w.sup.AnythingRuns(context.Background()) {
		t.Error("the computer may sleep before the 15 minutes are over")
	}
	w.tick(90 * time.Second)
	wantNotices(t, w.muteWorld, docs, auth)
	if got := w.sup.PushStillRuns(runPane); got != "2 commands still run." {
		t.Errorf("the alert ends with %q", got)
	}
	if w.sup.AnythingRuns(context.Background()) {
		t.Error("a server keeps the computer awake for ever")
	}
	w.tick(time.Hour)
	w.record(19) // another ended, and the agent said so
	w.work()
	w.finish()
	w.tick(time.Hour)
	wantNotices(t, w.muteWorld, docs, auth)
	for _, line := range []int{28, 33, 38} { // the user asked for two sub-agents, and both ended
		w.record(line)
		w.work()
		w.finish()
		w.tick(finishSettle)
	}
	wantNotices(t, w.muteWorld, docs, auth, auth)
}

// A finish that was told, and the turn that tells of an end asks something first.
// Catches a silent end after the answer: the question made it news again.
func TestFinishAfterAQuestionOfAWokenTurn(t *testing.T) {
	w := newRunWorld(t)
	w.record(9)
	w.finish()
	w.tick(runningHolds)
	wantNotices(t, w.muteWorld, "plain done w5:p1: auth finished.")
	w.clock.Advance(2 * time.Minute)
	w.record(13)
	w.work()
	w.srv.SetScreen(runPane, fixture(t, "claude-permission-prompt.screen.txt"))
	w.transition(runPane, herdr.StateWorking, herdr.StateBlocked)
	w.srv.SetScreen(runPane, "")
	w.transition(runPane, herdr.StateBlocked, herdr.StateWorking)
	w.record(14)
	w.finish()
	w.tick(runningHolds)
	if got := w.notices(); len(got) != 3 || got[2] != "plain done w5:p1: auth finished." {
		t.Errorf("notifications = %q", got)
	}
}

// A Monitor wakes the agent every few minutes. Catches a finish that waits anew
// after each of these turns, and so never goes, and one for each of them.
func TestPlainFinishWithAMonitor(t *testing.T) {
	w := newRunWorld(t)
	w.record(9)
	w.finish()
	line := func(text string) {
		w.lines = append(w.lines[:len(w.lines):len(w.lines)], strings.ReplaceAll(text, "AT", w.clock.Now().Format(time.RFC3339))+"\n")
		w.record(len(w.lines))
	}
	w.lines = w.lines[:9]
	event := func() {
		line(`{"type":"user","message":{"role":"user","content":"<task-notification>\n<task-id>bk0kdaaqf</task-id>\n<summary>Monitor event: \"Watch the rain\"</summary>\n<event>watering bed 3</event>\n</task-notification>"},"origin":{"kind":"task-notification"},"timestamp":"AT"}`)
		w.work()
		w.clock.Advance(2 * time.Second)
		line(`{"type":"system","subtype":"turn_duration","timestamp":"AT"}`)
		w.finish()
	}
	for range 2 {
		w.tick(5 * time.Minute)
		event()
	}
	w.tick(4 * time.Minute)
	wantNotices(t, w.muteWorld) // 14 minutes
	w.tick(time.Minute)
	wantNotices(t, w.muteWorld, "plain done w5:p1: auth finished.")
	for range 3 {
		w.tick(5 * time.Minute)
		event()
	}
	w.tick(time.Minute)
	wantNotices(t, w.muteWorld, "plain done w5:p1: auth finished.")
}

// The user saw the answer, or put the row away, while the finish waited.
func TestPlainFinishThatWasSeenMeanwhile(t *testing.T) {
	seen := uint64(1)
	for name, c := range map[string]struct {
		marks herdr.Marks
		want  []string
	}{
		"seen":     {herdr.Marks{Turn: 1, Seen: &seen, Word: herdr.StateDone}, nil},
		"not seen": {herdr.Marks{Turn: 1, Word: herdr.StateDone}, []string{"plain done w5:p1: auth finished."}},
	} {
		w := newRunWorld(t, func(c *Config) {
			c.Marker = &fakeMarker{marks: map[string]herdr.Marks{runPane: {Turn: 1, Word: herdr.StateDone}}}
		})
		w.record(9)
		w.finish()
		w.tick(2 * time.Minute)
		w.sup.cfg.Marker.(*fakeMarker).marks[runPane] = c.marks
		w.tick(14 * time.Minute)
		t.Log(name)
		wantNotices(t, w.muteWorld, c.want...)
	}
}

// A question or a stop while the finish waits: the finish is no news any more.
func TestWaitingFinishIsDropped(t *testing.T) {
	t.Run("a question", func(t *testing.T) {
		w := newRunWorld(t)
		w.record(9)
		w.finish()
		w.tick(time.Minute)
		for st, awake := range map[herdr.State]bool{herdr.StateBlocked: false, herdr.StateDone: true} { // also at a screen nobody can read
			if _, err := w.store.Update(runPane, func(a *state.Agent) { a.State = st }); err != nil {
				t.Fatal(err)
			}
			if w.sup.AnythingRuns(context.Background()) != awake {
				t.Errorf("%s: kept awake is not %v", st, awake)
			}
		}
		if _, err := w.store.Update(runPane, func(a *state.Agent) { a.State = herdr.StateDone }); err != nil {
			t.Fatal(err)
		}
		w.srv.SetScreen(runPane, fixture(t, "claude-permission-prompt.screen.txt"))
		w.transition(runPane, herdr.StateDone, herdr.StateBlocked)
		if got := w.fn.all(); len(got) != 1 || !got[0].NeedsYou {
			t.Fatalf("the question was not told at once: %+v", got)
		}
		if w.sup.AnythingRuns(context.Background()) {
			t.Error("an agent that waits for an answer keeps the computer awake")
		}
		w.tick(time.Hour)
		if got := w.fn.all(); len(got) != 1 {
			t.Errorf("notifications = %+v", got)
		}
	})
	t.Run("the user stops it", func(t *testing.T) {
		w := newRunWorld(t)
		w.record(9)
		w.finish()
		w.tick(time.Minute)
		w.work()
		w.sup.noteUserStop(runPane)
		w.finish()
		w.tick(time.Hour)
		wantNotices(t, w.muteWorld)
	})
}

// What needs the user is told at once, whatever runs.
func TestWhatRunsHoldsUpNothingElse(t *testing.T) {
	t.Run("an error", func(t *testing.T) {
		w := newRunWorld(t)
		w.lines = append(w.lines[:9:9], `{"type":"assistant","isApiErrorMessage":true,"error":"rate_limit","apiErrorStatus":429,"message":{"role":"assistant","content":[{"type":"text","text":"You've hit your session limit · resets 3pm (America/Los_Angeles)"}]}}`+"\n")
		w.record(10)
		w.finish()
		wantNotices(t, w.muteWorld, "failed w5:p1: auth stopped because it hit its usage limit, resets 3pm.")
	})
	t.Run("the user's own instruction", func(t *testing.T) {
		w := newRunWorld(t)
		w.record(9)
		w.send(runPane, "water the garden")
		w.finish()
		wantNotices(t, w.muteWorld, "done w5:p1: auth finished.")
		w.clock.Advance(10 * time.Minute)
		w.record(19) // the agent tells of two that ended
		w.work()
		w.finish()
		w.tick(time.Hour)
		wantNotices(t, w.muteWorld, "done w5:p1: auth finished.")
	})
}

func TestStillRunningInTheAttention(t *testing.T) {
	rows, err := attention.OpenRows("")
	if err != nil {
		t.Fatal(err)
	}
	marker := &fakeMarker{marks: map[string]herdr.Marks{runPane: {Turn: 1, Word: herdr.StateDone}}}
	w := newRunWorld(t, func(c *Config) { c.Marker, c.Rows = marker, rows })
	ctx := context.Background()
	look := func() (AgentAttention, AttentionCounts) {
		t.Helper()
		st := w.sup.AttentionState(ctx, w.store.List())
		return st.Agents[runPane], st.Counts
	}
	w.record(9)
	if a, n := look(); a.Group != attention.GroupWorking || a.StillRunning || a.Running != (Running{Commands: 3}) || n != (AttentionCounts{Working: 1}) {
		t.Errorf("working: %+v, %+v", a, n)
	}
	w.finish()
	if a, n := look(); a.Group != attention.GroupDone || !a.Unread || !a.StillRunning || n != (AttentionCounts{DoneUnread: 1, StillRunning: 1}) {
		t.Errorf("done: %+v, %+v", a, n)
	}
	turn := uint64(1)
	if _, _, err := w.sup.SetPutAway(ctx, runPane, PutAwayChange{On: true, Turn: &turn}, ViaPhone); err != nil {
		t.Fatal(err)
	}
	for _, line := range []int{9, 10, 22} { // all run, one ended, none runs
		w.record(line)
		w.tick(runningEvery)
		if w.sup.AnythingRuns(ctx) {
			t.Errorf("line %d: an agent that was put away keeps the computer awake", line)
		}
		if a, n := look(); !a.PutAway || a.StillRunning || n != (AttentionCounts{PutAway: 1}) {
			t.Errorf("put away, line %d: %+v, %+v", line, a, n)
		}
	}
	if n := w.sup.AnythingRuns(ctx); n {
		t.Error("the computer is kept awake for nothing")
	}
	if _, err := w.store.Update(runPane, func(a *state.Agent) { a.UsageLimit = &state.UsageLimit{Which: "week"} }); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.sup.SetPutAway(ctx, runPane, PutAwayChange{}, ViaPhone); err != nil {
		t.Fatal(err)
	}
	w.record(28)
	if a, _ := look(); a.StillRunning || a.Running != (Running{Agents: 2}) {
		t.Errorf("at a limit it does not go on: %+v", a)
	}
	if !w.sup.AnythingRuns(ctx) {
		t.Error("the computer may sleep while two sub-agents work")
	}
	var said []string
	for _, ev := range w.log.ofType("agent.running") {
		b, err := json.Marshal(ev.Payload)
		if err != nil {
			t.Fatal(err)
		}
		said = append(said, string(b))
	}
	want := []string{`{"agents":0,"commands":3,"failed":0}`, `{"agents":0,"commands":2,"failed":1}`, `{"agents":0,"commands":0,"failed":0}`, `{"agents":2,"commands":0,"failed":0}`}
	if !reflect.DeepEqual(said, want) {
		t.Errorf("events = %q", said)
	}
}

func TestRunningJobsAreMaskedAndCut(t *testing.T) {
	const secret = "hunter2-not-a-real-secret"
	w := newRunWorld(t, func(c *Config) { c.Redactor = redact.New(secret) })
	tasks := filepath.Join(t.TempDir(), "11111111-2222-4333-8444-555555555555", "tasks")
	if err := os.MkdirAll(tasks, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range w.lines {
		w.lines[i] = strings.NewReplacer("/tmp/claude-1000/-home-me-garden/11111111-2222-4333-8444-555555555555/tasks", tasks,
			`"Weed the path"`, `"Weed with `+secret+` `+strings.Repeat("é", 200)+`"`, `./slow.sh 300`, `cat <<E\nthe second line`).Replace(w.lines[i])
	}
	w.record(10)
	// The secret stands across the place where the text is cut.
	long := "first\n" + secret + "\n" + strings.Repeat("x", jobOutput-len(secret)/2)
	for name, text := range map[string]string{"b1qfxv8dm": long, "bfaei6yfh": "token " + secret + "\nlast\n"} {
		if err := os.WriteFile(filepath.Join(tasks, name+".output"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := w.sup.RunningJobs(runPane, "")
	if len(got) != 3 {
		t.Fatalf("jobs = %+v", got)
	}
	beds, heredoc, path := got[0], got[1], got[2]
	if heredoc.Title != "cat <<E" || heredoc.Output != "" || heredoc.OutputCut {
		t.Errorf("no description, no file: %+v", heredoc)
	}
	if beds.Output != redact.Mask+"\n"+strings.Repeat("x", jobOutput-len(secret)/2) || !beds.OutputCut {
		t.Errorf("cut: %d letters of %q…, cut %v", len(beds.Output), beds.Output[:min(30, len(beds.Output))], beds.OutputCut)
	}
	if path.State != "failed" || path.Output != "token "+redact.Mask+"\nlast" || path.OutputCut || path.Ended == nil {
		t.Errorf("failed: %+v", path)
	}
	if beds.Command != "" {
		t.Errorf("the list has a command: %+v", beds)
	}
	if one := w.sup.RunningJobs(runPane, "b1qfxv8dm"); len(one) != 1 || one[0].Command != "./slow.sh 6" || one[0].Output != beds.Output {
		t.Errorf("one alone: %+v", one)
	}
	if r := []rune(path.Title); len(r) != jobTitle || !strings.HasPrefix(path.Title, "Weed with "+redact.Mask) {
		t.Errorf("title = %q", path.Title)
	}
}

func TestUsageLimitOnTheRow(t *testing.T) {
	w := newRunWorld(t)
	w.lines = nil
	wrote := ""
	limit := func(text string) {
		w.lines = append(w.lines, `{"type":"assistant","timestamp":"`+wrote+`","isApiErrorMessage":true,"error":"rate_limit","apiErrorStatus":429,"message":{"role":"assistant","content":[{"type":"text","text":`+jsonString(text)+`}]}}`+"\n")
		w.record(len(w.lines))
		w.finish()
	}
	row := func() *state.UsageLimit {
		r, _ := w.store.Get(runPane)
		return r.UsageLimit
	}
	wrote = "2027-01-02T05:10:00+00:00"
	w.clock.Advance(time.Date(2027, 1, 3, 1, 0, 0, 0, time.UTC).Sub(w.clock.Now())) // read on the next day
	for text, want := range map[string]string{                                      // an instant only from a zone
		"You've hit your session limit · resets 1am (America/Los_Angeles)":     "session 1am 2027-01-02T09:00:00Z",
		"You've hit your session limit · resets 9pm (America/Los_Angeles)":     "session 9pm ", // that was ten minutes before
		"You've hit your session limit · resets 1am":                           "session 1am ",
		"You've hit your weekly limit · resets 9pm (America/Los_Angeles)":      "week 9pm 2027-01-03T05:00:00Z",
		"You've hit your weekly limit · resets Jan 5 at 3pm":                   "week Jan 5 at 3pm ",
		"You've hit your weekly limit · resets Jan 5 at 3pm (America/Chicago)": "week Jan 5 at 3pm 2027-01-05T21:00:00Z",
	} {
		limit(text)
		got := row()
		if got == nil {
			t.Fatalf("%s: none", text)
		}
		at := ""
		if got.ResetsAt != nil {
			at = got.ResetsAt.Format(time.RFC3339)
		}
		if said := got.Which + " " + got.Resets + " " + at; said != want {
			t.Errorf("%s: %q, want %q", text, said, want)
		}
		w.work()
	}
	limit("You've hit your session limit · resets 3pm (America/Los_Angeles)")
	w.clock.Advance(48 * time.Hour) // nothing goes on by itself
	w.tick(time.Second)
	if r, _ := w.store.Get(runPane); r.UsageLimit == nil || r.State != herdr.StateDone {
		t.Errorf("after the reset: %+v, %s", r.UsageLimit, r.State)
	}
	w.sup.warm() // a restart
	if row() == nil {
		t.Error("a restart forgets the limit")
	}
	w.lines = append(w.lines, `{"type":"user","message":{"role":"user","content":"Go on."}}`+"\n", `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Done."}]}}`+"\n")
	w.record(len(w.lines))
	w.sup.warm() // it went on while the daemon was down
	if got := row(); got != nil {
		t.Errorf("a limit that is long over: %+v", got)
	}
	limit("You've hit your weekly limit")
	w.work()
	if got := row(); got != nil {
		t.Errorf("it works again: %+v", got)
	}
	limit("Your credit balance is too low")
	if got := row(); got == nil || got.Which != "credit" {
		t.Errorf("no credit: %+v", got)
	}
}
