package workerlog

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// What an agent started and left running: a command in the background or a
// sub-agent (dev/reference/ws-contract.md "What still runs"). Only shapes that
// were recorded are read (testdata/clauderunning). The list follows from the
// record, the files beside it and the clock alone, so that a restart of the
// daemon gives the same one.

// The kinds of a Job.
const (
	JobCommand = "command"
	JobAgent   = "agent"
)

// The states of a Job. JobUnknown: nobody wrote how it ended, and it is not
// known to run.
const (
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"
	JobStopped = "stopped"
	JobUnknown = "unknown"
)

// Job is one thing an agent started and did not wait for.
type Job struct {
	ID    string
	Kind  string
	Title string // as the agent wrote it, or its whole command: not masked or cut
	// Command is the whole command, "" for a sub-agent. Not masked.
	Command string
	State   string
	// Began and Ended are zero when the record does not say.
	Began, Ended time.Time
	// Answer is a sub-agent's, not masked.
	Answer string
	// AfterTurn: it failed while the agent was at rest, and no turn began since.
	AfterTurn bool

	heard  time.Time // the last line about it
	output string    // the file a command writes to, as the record has it
}

// Work is what an agent started, and what is known of its own turn.
type Work struct {
	Jobs []Job
	// Ended is when the turn ended that the agent rests from, zero when it works
	// or its record does not say. A turn that Claude Code began only to tell of a
	// job does not move it.
	Ended time.Time
	// Woken: the last turn was such a one.
	Woken bool
}

const (
	// jobLongest: nothing is said to run for longer. Claude Code writes no end for
	// some things ("these leave no transcript marker", in its own words).
	jobLongest = 12 * time.Hour
	// jobAnswer is how much of a sub-agent's answer is kept, in bytes.
	jobAnswer = 16 << 10
	// jobsEnded is how many that ended are kept, and jobsRunning how many that did not.
	jobsEnded   = 20
	jobsRunning = 100
	// jobCalls is how many calls are remembered: more than one message has.
	jobCalls = 64
	// jobsBack is how much of a record is read for its jobs alone, before the
	// window where a first read starts. No byte of it is read twice.
	jobsBack = 64 << 20
	// jobOutput is how much of the end of an output file is read.
	jobOutput = 64 << 10
)

// jobReader follows the jobs in the lines of one session's record.
type jobReader interface {
	line(b []byte)
	work() Work
}

// newJobReader is nil for a format whose jobs were never recorded.
func newJobReader(f Format) jobReader {
	if f == FormatClaude {
		return &claudeJobs{}
	}
	return nil
}

// Work returns what the agent in pane started: first what runs, the longest
// first, then what ended, the last first, then what is not known. Like Plan it
// reads on from the pane's cursor.
func (r *Reader) Work(pane string, sess Session) (Work, error) {
	cur, res, err := r.followKnown(pane, sess, func(f Format) bool { return newJobReader(f) != nil })
	if err != nil || cur == nil {
		return Work{}, err
	}
	cur.judge(r, res)
	return cur.work, nil
}

// followKnown is follow for what is asked at any moment; nil when wants does
// not want the format, or Read knew better which session this is. What is
// returned was read under the pane's lock and is the caller's.
func (r *Reader) followKnown(pane string, sess Session, wants func(Format) bool) (*workAndSteps, Resolved, error) {
	if sess.Pane == "" {
		sess.Pane = pane
	}
	if !wants(sess.format()) {
		return nil, Resolved{}, nil
	}
	defer r.lockPane(pane)()
	res, err := r.resolveKnown(sess)
	if err != nil {
		return nil, res, err
	}
	r.mu.Lock()
	cur := r.cursors[pane]
	r.mu.Unlock()
	if cur != nil && !res.FromPID && cur.session != res.key() {
		return nil, res, nil
	}
	if cur, err = r.follow(pane, res); err != nil {
		return nil, res, err
	}
	out := &workAndSteps{}
	if cur.plan != nil {
		out.steps = cur.plan.steps()
	}
	if cur.jobs != nil {
		out.work = cur.jobs.work()
	}
	return out, res, nil
}

type workAndSteps struct {
	steps []PlanStep
	work  Work
}

// judge says of each job that has no end whether it can still run. It can while
// the Claude Code that started it has the session open: silence proves nothing.
func (w *workAndSteps) judge(r *Reader, res Resolved) {
	now, jobs := r.now(), w.work.Jobs
	var live []LiveSession
	looked := false
	for i := range jobs {
		job := &jobs[i]
		if job.State != JobRunning {
			continue
		}
		if !looked {
			live, looked = r.liveClaude(res.ID, res.Path), true
		}
		if !job.runs(live, now) {
			job.State = JobUnknown
		}
	}
	rank := func(j Job) int {
		switch j.State {
		case JobRunning:
			return 0
		case JobUnknown:
			return 2
		}
		return 1
	}
	slices.Reverse(jobs) // for those that ended in the same moment
	slices.SortStableFunc(jobs, func(a, b Job) int {
		if c := rank(a) - rank(b); c != 0 {
			return c
		}
		if a.State == JobRunning {
			return cmp.Or(a.Began.Compare(b.Began), strings.Compare(a.ID, b.ID))
		}
		return b.heard.Compare(a.heard)
	})
}

func (j Job) runs(live []LiveSession, now time.Time) bool {
	if !slices.ContainsFunc(live, func(s LiveSession) bool { return !s.Started.After(j.heard) }) {
		return false
	}
	began := j.Began
	if began.IsZero() {
		began = j.heard
	}
	return now.Sub(began) < jobLongest
}

var (
	jobID  = regexp.MustCompile(`^[0-9A-Za-z_-]{1,64}$`)
	uuidRe = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

// outputFile is the file a command writes to, "" unless it is where Claude Code
// keeps such files: <session>/tasks/<id>.output. A record is not to name any
// other file. The session can be one from before a /clear.
func (j Job) outputFile() string {
	dir := filepath.Dir(j.output)
	if j.Kind != JobCommand || !filepath.IsAbs(j.output) || filepath.Base(j.output) != j.ID+".output" ||
		filepath.Base(dir) != "tasks" || !uuidRe.MatchString(filepath.Base(filepath.Dir(dir))) {
		return ""
	}
	return j.output
}

// Output is the end of what a command printed, without terminal codes, "" when
// there is nothing. whole: it is all of it. It is not masked, and a first line
// that was cut is left out.
func (j Job) Output() (text string, whole bool) {
	path := j.outputFile()
	if path == "" {
		return "", true
	}
	// No link, which could lead anywhere, and no pipe, which would wait.
	fh, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", true
	}
	defer func() { _ = fh.Close() }()
	st, err := fh.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return "", true
	}
	start := max(0, st.Size()-jobOutput)
	b, err := io.ReadAll(io.NewSectionReader(fh, start, st.Size()-start))
	if err != nil {
		return "", true
	}
	// A progress line is written over and over with \r alone.
	said := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(string(b), ""))
	if start > 0 {
		_, said, _ = strings.Cut(said, "\n")
	}
	return strings.Trim(plain(said), " \t\n"), start == 0
}

// liveClaude are the processes that have the session open. The files are few, one
// for each process.
func (r *Reader) liveClaude(id, path string) []LiveSession {
	id = cmp.Or(id, strings.TrimSuffix(filepath.Base(path), ".jsonl"))
	files, _ := filepath.Glob(filepath.Join(r.opts.ClaudeSessions, "*.json"))
	var found []LiveSession
	for _, f := range files {
		data, err := os.ReadFile(f)
		pid, notPID := strconv.Atoi(strings.TrimSuffix(filepath.Base(f), ".json"))
		if err != nil || notPID != nil || !strings.Contains(string(data), id) {
			continue
		}
		if !r.alive(pid) {
			continue
		}
		if s, ok := r.claudeFile(pid, r.startOf); ok && s.ID == id {
			found = append(found, s)
		}
	}
	return found
}

// startOf is procStart of a process that runs, asked once a minute: on a Mac it
// starts a program.
func (r *Reader) startOf(pid int) string {
	now := r.now()
	r.mu.Lock()
	was, ok := r.starts[pid]
	r.mu.Unlock()
	if ok && now.Sub(was.at).Abs() < time.Minute {
		return was.start
	}
	start := r.procStart(pid)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.starts == nil || len(r.starts) >= startsMax {
		r.starts = map[int]procBegan{}
	}
	r.starts[pid] = procBegan{at: now, start: start}
	return start
}

type procBegan struct {
	at    time.Time
	start string
}

const startsMax = 200

func (r *Reader) alive(pid int) bool {
	if r.opts.Alive != nil {
		return r.opts.Alive(pid)
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func (r *Reader) now() time.Time {
	if r.opts.Now != nil {
		return r.opts.Now()
	}
	return time.Now()
}

// claudeJobs reads Claude Code's record (2.1.358). A start is the result of the
// call; an end is a <task-notification>, which is written when it happens, as a
// queue-operation, and once more when the agent hears of it.
type claudeJobs struct {
	calls []object // the last calls that can start one
	list  []Job    // those that run in the order they began, those that ended in that order

	rests bool      // the last turn ended
	woken bool      // it was begun by a notice of a job
	ended time.Time // when it, or the one before those that were, ended
}

var (
	bashTool    = []byte(`"Bash"`)
	monitorTool = []byte(`"Monitor"`)
	turnLine    = []byte(`"turn_duration"`)
	endTurn     = []byte(`"end_turn"`)
	jobMarks    = [][]byte{
		[]byte(`<task-notification>`), []byte(`"backgroundTaskId"`), []byte(`"async_launched"`),
		[]byte(`"resumedAgentId"`), []byte(`"task_status"`), []byte(`"task_type"`), []byte(`"timeoutMs"`),
	}
)

func (c *claudeJobs) line(b []byte) {
	// Most lines are none of these, and some are megabytes.
	turn := bytes.Contains(b, turnLine) || bytes.Contains(b, endTurn) || !bytes.Contains(b, toolResult) && (bytes.Contains(b, userLine) || bytes.Contains(b, queuedLine))
	if !turn && !bytes.Contains(b, bashTool) && !bytes.Contains(b, monitorTool) && !slices.ContainsFunc(jobMarks, func(m []byte) bool { return bytes.Contains(b, m) }) {
		return
	}
	var o object
	if json.Unmarshal(b, &o) != nil || yes(o, "isSidechain") {
		return
	}
	at, _ := time.Parse(time.RFC3339, str(o, "timestamp"))
	if begins, woken := c.turnBegins(o); begins {
		c.begins(woken)
	}
	switch str(o, "type") {
	case "system":
		if str(o, "subtype") == "turn_duration" {
			c.turnEnded(at)
		}
	case "queue-operation":
		if str(o, "operation") == "enqueue" {
			c.notified(str(o, "content"), at)
		}
	case "attachment":
		switch a := sub(o, "attachment"); str(a, "type") {
		case "queued_command":
			if str(a, "commandMode") == "task-notification" {
				text, _ := a["prompt"].(string)
				c.notified(text, at)
			}
		case "task_status":
			c.status(a, at)
		}
	case "user":
		if text, ok := sub(o, "message")["content"].(string); ok {
			if str(sub(o, "origin"), "kind") == "task-notification" {
				c.notified(text, at)
			}
			return
		}
		for _, bl := range objects(sub(o, "message")["content"]) {
			if str(bl, "type") == "tool_result" && !yes(bl, "is_error") {
				var call object
				if i := slices.IndexFunc(c.calls, func(call object) bool { return str(call, "id") == str(bl, "tool_use_id") }); i >= 0 {
					call = c.calls[i]
				}
				c.result(call, sub(o, "toolUseResult"), at)
			}
		}
	case "assistant":
		// Claude Code without a terminal writes no turn_duration.
		if str(sub(o, "message"), "stop_reason") == "end_turn" {
			c.turnEnded(at)
		}
		for _, bl := range objects(sub(o, "message")["content"]) {
			if name := str(bl, "name"); str(bl, "type") == "tool_use" && (name == "Bash" || name == "Monitor") {
				if len(c.calls) >= jobCalls {
					c.calls = slices.Delete(c.calls, 0, 1)
				}
				c.calls = append(c.calls, bl)
			}
		}
	}
}

// turnBegins reports whether a turn begins with the line, or becomes another's, and
// whether a job's notice woke it. Words of the user, of another agent or of a
// schedule are no notice, also when they come while the agent works.
func (c *claudeJobs) turnBegins(o object) (begins, woken bool) {
	if claudeUserWrote(o) {
		return true, false
	}
	a := sub(o, "attachment")
	switch {
	case str(o, "type") == "user":
		text, ok := sub(o, "message")["content"].(string)
		switch kind := str(sub(o, "origin"), "kind"); {
		case kind == "task-notification":
			return ok, true
		case kind != "":
			return true, false
		}
		// A schedule's words are marked as the program's own.
		return ok && c.rests && yes(o, "isMeta") && !strings.HasPrefix(text, "<") && !strings.HasPrefix(text, "Stop hook feedback"), false
	case str(a, "type") == "queued_command":
		return str(a, "commandMode") != "task-notification" && str(sub(a, "origin"), "kind") != "", false
	}
	return false, false
}

// turnEnded: the turn is over, or this far over when a hook lets it go on.
func (c *claudeJobs) turnEnded(at time.Time) {
	if c.rests = true; !c.woken || c.ended.IsZero() {
		c.ended = at
	}
}

// begins: a turn began, woken by a notice or not.
func (c *claudeJobs) begins(woken bool) {
	c.rests, c.woken = false, woken
	for i := range c.list {
		c.list[i].AfterTurn = false
	}
}

// result plays what a call gave.
func (c *claudeJobs) result(call, out object, at time.Time) {
	in := sub(call, "input")
	command := Job{Kind: JobCommand, Title: cmp.Or(strings.TrimSpace(str(in, "description")), str(in, "command")), Command: str(in, "command")}
	switch {
	case str(out, "backgroundTaskId") != "":
		command.ID, command.output = str(out, "backgroundTaskId"), str(out, "backgroundOutputPath")
		c.began(command, at)
	case str(call, "name") == "Monitor":
		command.ID = str(out, "taskId")
		c.began(command, at)
	case str(out, "status") == "async_launched":
		c.began(Job{ID: str(out, "agentId"), Kind: JobAgent, Title: str(out, "description")}, at)
	case str(out, "resumedAgentId") != "":
		// It was sent another message, and works again.
		if j := c.find(str(out, "resumedAgentId")); j != nil {
			again := *j
			again.Ended, again.Answer, again.AfterTurn = time.Time{}, "", false
			c.began(again, at)
		}
	case str(out, "task_type") != "":
		c.end(str(out, "task_id"), JobStopped, at) // TaskStop
	}
}

// status is what Claude Code lists again after it compacted. It matters for what
// began before the part of the record that was read.
func (c *claudeJobs) status(a object, at time.Time) {
	id, state := str(a, "taskId"), str(a, "status")
	kind, ok := map[string]string{"local_bash": JobCommand, "local_agent": JobAgent}[str(a, "taskType")]
	if !ok || state != JobRunning && state != "completed" {
		return
	}
	if j := c.find(id); j != nil {
		if j.State == JobRunning && state == "completed" {
			c.end(id, JobDone, at)
			c.find(id).Ended = time.Time{} // it ended before this
		}
		return
	}
	title := cmp.Or(strings.TrimSpace(str(a, "description")), str(sub(a, "shell"), "command"))
	c.began(Job{ID: id, Kind: kind, Title: title, Command: str(sub(a, "shell"), "command"), output: str(a, "outputFilePath")}, at)
	if state == "completed" {
		c.end(id, JobDone, at)
	}
	if j := c.find(id); j != nil {
		j.Began, j.Ended = time.Time{}, time.Time{} // before this, nobody knows when
	}
}

var (
	noticeID     = regexp.MustCompile(`<task-id>([^<]*)</task-id>`)
	noticeStatus = regexp.MustCompile(`<status>([^<]*)</status>`)
)

// notified plays a <task-notification>. One without a status is an event of a
// Monitor. Its text after <result> is a sub-agent's.
func (c *claudeJobs) notified(text string, at time.Time) {
	if !strings.HasPrefix(text, "<task-notification>") {
		return
	}
	whole := text
	text, _, _ = strings.Cut(text, "<summary>")
	id, status := noticeID.FindStringSubmatch(text), noticeStatus.FindStringSubmatch(text)
	if id == nil {
		return
	}
	if status == nil {
		if j := c.find(id[1]); j != nil && at.After(j.heard) {
			j.heard = at
		}
		return
	}
	switch status[1] {
	case "completed":
		c.end(id[1], JobDone, at)
	case "failed":
		c.end(id[1], JobFailed, at)
	case "killed":
		c.end(id[1], JobStopped, at)
	default:
		// "stopped" is what a resumed session says of what it finds without an end.
		c.end(id[1], JobUnknown, at)
	}
	if j := c.find(id[1]); j != nil && j.Kind == JobAgent && j.Answer == "" && j.heard.Equal(at) {
		j.Answer = noticeAnswer(whole)
	}
}

func noticeAnswer(notice string) string {
	_, text, _ := strings.Cut(notice, "<result>")
	i := strings.LastIndex(text, "</result>")
	if i < 0 {
		return ""
	}
	text = strings.TrimSpace(plain(text[:i]))
	return strings.ToValidUTF8(text[:min(jobAnswer, len(text))], "")
}

func (c *claudeJobs) find(id string) *Job {
	for i := range c.list {
		if c.list[i].ID == id {
			return &c.list[i]
		}
	}
	return nil
}

func (c *claudeJobs) began(j Job, at time.Time) {
	if !jobID.MatchString(j.ID) {
		return
	}
	j.State, j.Began, j.heard = JobRunning, at, at
	c.list = append(slices.DeleteFunc(c.list, func(o Job) bool { return o.ID == j.ID }), j)
	c.trim(jobsRunning, func(j Job) bool { return j.State == JobRunning })
}

// end takes the first end of a job. One that was written before the job began
// is that of the run before.
func (c *claudeJobs) end(id, state string, at time.Time) {
	i := slices.IndexFunc(c.list, func(j Job) bool { return j.ID == id })
	if i < 0 || c.list[i].State != JobRunning || at.Before(c.list[i].heard) {
		return
	}
	j := c.list[i]
	j.State, j.heard = state, at
	j.AfterTurn = state == JobFailed && c.rests
	if state != JobUnknown {
		j.Ended = at
	}
	c.list = append(slices.Delete(c.list, i, i+1), j) // the last that ended is the last
	c.trim(jobsEnded, func(j Job) bool { return j.State != JobRunning })
}

// trim forgets the first of those that are, when they are more than most.
func (c *claudeJobs) trim(most int, are func(Job) bool) {
	n := 0
	for _, j := range c.list {
		if are(j) {
			n++
		}
	}
	if n > most {
		i := slices.IndexFunc(c.list, are)
		c.list = slices.Delete(c.list, i, i+1)
	}
}

func (c *claudeJobs) work() Work {
	w := Work{Jobs: slices.Clone(c.list), Woken: c.woken}
	if c.rests {
		w.Ended = c.ended
	}
	return w
}

// jobsBefore reads for its jobs what a read skips, from start to skipTo, with
// the line that goes on past it.
func (cur *cursor) jobsBefore(fh io.ReaderAt, start, skipTo, size int64) error {
	from := max(start, skipTo-jobsBack)
	n, err := scan(io.NewSectionReader(fh, from, skipTo-from), from > start, cur.jobs.line)
	if err != nil {
		return err
	}
	// The line that goes on past skipTo, or begins there: the read from there
	// leaves out its first line.
	if skipTo-from-n > MaxLine {
		return nil
	}
	// In small steps: what follows the line is read next.
	line, err := bufio.NewReaderSize(io.NewSectionReader(fh, from+n, min(MaxLine, size-from-n)), 4096).ReadBytes('\n')
	if err == nil {
		cur.jobs.line(bytes.TrimSpace(line))
	} else if err != io.EOF {
		return err
	}
	return nil
}
