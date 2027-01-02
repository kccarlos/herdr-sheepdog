package workerlog

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// jobRecord is a copy of a recorded session that a live Claude Code has open.
type jobRecord struct {
	t     *testing.T
	r     *Reader
	sess  Session
	path  string
	lines []string
	now   time.Time
	dead  bool
	opts  Options
}

func newJobRecord(t *testing.T, name string) *jobRecord {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "clauderunning", "2.1.358-"+name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	j := &jobRecord{t: t, lines: strings.SplitAfter(strings.TrimSuffix(string(b), "\n"), "\n")}
	j.lines[len(j.lines)-1] += "\n"
	dir := t.TempDir()
	j.path = filepath.Join(dir, "11111111-2222-4333-8444-555555555555.jsonl")
	j.sess = Session{Agent: "claude", Kind: "path", Value: j.path}
	j.opts = Options{ClaudeSessions: t.TempDir(), Now: func() time.Time { return j.now }, Alive: func(int) bool { return !j.dead }, ProcStart: func(int) string { return "14098" }}
	j.r = New(j.opts)
	j.claude("shell", "2027-01-01T23:48:53Z", "2027-01-01T23:48:53Z")
	return j
}

// claude writes Claude Code's own file about the session, as it was recorded.
func (j *jobRecord) claude(status, started, since string) {
	j.t.Helper()
	b, err := os.ReadFile("testdata/clauderunning/2.1.358-session.json")
	if err != nil {
		j.t.Fatal(err)
	}
	text := strings.NewReplacer(`"shell"`, `"`+status+`"`, "1798847333625", fmt.Sprint(clock(j.t, started).UnixMilli()), "1798847372158", fmt.Sprint(clock(j.t, since).UnixMilli())).Replace(string(b))
	if err := os.WriteFile(filepath.Join(j.opts.ClaudeSessions, "4242.json"), []byte(text), 0o600); err != nil {
		j.t.Fatal(err)
	}
}

func clock(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// at is the record after n of its lines, a moment after the last of them.
func (j *jobRecord) at(n int) {
	j.t.Helper()
	if err := os.WriteFile(j.path, []byte(strings.Join(j.lines[:n], "")), 0o600); err != nil {
		j.t.Fatal(err)
	}
	j.now = clock(j.t, chatTime(decode([]byte(j.lines[n-1]))["timestamp"])).Add(2 * time.Second)
}

func (j *jobRecord) jobs() ([]Job, error) {
	w, err := j.r.Work("w1:p1", j.sess)
	return w.Jobs, err
}

func (j *jobRecord) want(when string, want ...string) {
	j.t.Helper()
	jobs, err := j.jobs()
	if err != nil {
		j.t.Fatalf("%s: %v", when, err)
	}
	if got := jobWords(jobs); !reflect.DeepEqual(got, want) {
		j.t.Errorf("%s:\n got %q\nwant %q", when, got, want)
	}
}

func jobWords(jobs []Job) (out []string) {
	for _, j := range jobs {
		out = append(out, j.State+" "+j.Kind+" "+j.Title)
	}
	return out
}

func TestJobsFollowTheRecord(t *testing.T) {
	j := newJobRecord(t, "main")
	for _, c := range []struct {
		when string
		line int
		want []string
	}{
		{"asked for, not started", 2, nil},
		{"three commands that outlive the turn; one without a description", 9, []string{"running command Water the beds", "running command Weed the path", "running command ./slow.sh 300"}},
		{"one failed", 10, []string{"running command Water the beds", "running command ./slow.sh 300", "failed command Weed the path"}},
		{"the agent heard of it", 14, []string{"running command Water the beds", "running command ./slow.sh 300", "failed command Weed the path"}},
		{"one ended well", 19, []string{"running command ./slow.sh 300", "done command Water the beds", "failed command Weed the path"}},
		{"the agent stopped the last", 22, []string{"stopped command ./slow.sh 300", "done command Water the beds", "failed command Weed the path"}},
		{"two sub-agents", 28, []string{"running agent Count the seeds", "running agent Name the birds", "stopped command ./slow.sh 300", "done command Water the beds", "failed command Weed the path"}},
		{"one of them ended", 33, []string{"running agent Name the birds", "done agent Count the seeds", "stopped command ./slow.sh 300", "done command Water the beds", "failed command Weed the path"}},
	} {
		j.at(c.line)
		j.want(c.when, c.want...)
	}
	jobs, _ := j.jobs()
	if got := jobs[1]; !got.Began.Equal(clock(t, "2027-01-01T23:50:07Z").Add(got.Began.Sub(got.Began.Truncate(time.Second)))) || got.Ended.Sub(got.Began) < 8*time.Second || got.Ended.Sub(got.Began) > 9*time.Second {
		t.Errorf("Count the seeds ran from %v to %v", got.Began, got.Ended)
	}
	first := func(n int) []string {
		j.at(n)
		jobs, err := j.jobs()
		if err != nil {
			t.Fatal(err)
		}
		return jobWords(jobs[:2])
	}
	for _, c := range []struct {
		when string
		line int
		want []string
	}{
		{"sent to the background by the user", 60, []string{"running command Rake the leaves", "done agent Mix the soil"}},
		{"after /compact", 66, []string{"running command Rake the leaves", "done agent Mix the soil"}},
		{"stopped by the user, whom no turn follows", 67, []string{"stopped command Rake the leaves", "done agent Mix the soil"}},
	} {
		if got := first(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.when, got, c.want)
		}
	}
	// Claude Code was closed, which stopped the command; the resumed session does
	// not know how the sub-agent ended.
	j.at(83)
	jobs, _ = j.jobs()
	if got := jobWords(jobs); got[0] != "stopped command Dig the trench" || got[len(got)-1] != "unknown agent Plan the hedge" {
		t.Errorf("resumed: %q", got)
	}
}

// Catches a sub-agent that is shown as done while it works on a second message:
// the agent hears of its first end only after it sent that.
func TestJobsOfAClearedSession(t *testing.T) {
	j := newJobRecord(t, "cleared")
	j.at(23)
	j.want("the first answer", "running command Watch the rain", "done agent Pick the plums", "done command Oil the hinge")
	j.at(61)
	j.want("sent another message", "running command Watch the rain", "running agent Pick the plums", "done command Oil the hinge")
	j.dead = true // kill -9 writes nothing
	j.want("killed", "done command Oil the hinge", "unknown command Watch the rain", "unknown agent Pick the plums")
}

// Each of these would show a thing as running for ever.
func TestJobsDoNotRunForEver(t *testing.T) {
	const began = "2027-01-01T23:49:13Z"
	running := "running command ./slow.sh 300"
	unknown := "unknown command ./slow.sh 300"
	setup := func(t *testing.T) (*jobRecord, func(when, want string)) {
		j := newJobRecord(t, "main")
		j.at(19)
		return j, func(when, want string) {
			t.Helper()
			jobs, err := j.jobs()
			if err != nil {
				t.Fatal(err)
			}
			for _, job := range jobs {
				if job.ID == "bhc8zsxwi" {
					if got := job.State + " " + job.Kind + " " + job.Title; got != want || !job.Ended.IsZero() {
						t.Errorf("%s: %s, ended %v; want %s", when, got, job.Ended, want)
					}
					return
				}
			}
			t.Errorf("%s: it is gone", when)
		}
	}
	t.Run("another process", func(t *testing.T) {
		j, is := setup(t)
		j.claude("shell", "2027-01-01T23:49:30Z", "2027-01-01T23:49:30Z")
		is("resumed after it began", unknown)
	})
	t.Run("no process", func(t *testing.T) {
		j, is := setup(t)
		if err := os.Remove(filepath.Join(j.opts.ClaudeSessions, "4242.json")); err != nil {
			t.Fatal(err)
		}
		is("no session file", unknown)
	})
	t.Run("for long", func(t *testing.T) {
		j, is := setup(t)
		j.now = clock(t, began).Add(jobLongest - time.Minute) // a server says nothing for hours
		is("nearly 12 hours", running)
		j.now = clock(t, began).Add(jobLongest + time.Minute)
		is("12 hours", unknown)
	})
	t.Run("a second process with the session", func(t *testing.T) {
		j, is := setup(t)
		first, err := os.ReadFile(filepath.Join(j.opts.ClaudeSessions, "4242.json"))
		if err != nil {
			t.Fatal(err)
		}
		j.claude("shell", "2027-01-01T23:49:30Z", "2027-01-01T23:49:30Z")
		if err := os.WriteFile(filepath.Join(j.opts.ClaudeSessions, "4141.json"), first, 0o600); err != nil {
			t.Fatal(err)
		}
		is("the older one still runs it", running)
	})
	t.Run("the number of another process", func(t *testing.T) {
		j, is := setup(t)
		j.opts.ProcStart = func(int) string { return "99999" }
		j.r = New(j.opts)
		is("its pid was given anew", unknown)
	})
}

// The turn that the agent rests from, which the wait of its finish counts from:
// the turns that Claude Code begins to tell of an end do not move it, and words
// of the user's do.
func TestWorkKnowsTheTurn(t *testing.T) {
	j := newJobRecord(t, "main")
	for _, c := range []struct {
		line  int
		ended string // "" while it works
		woken bool
	}{
		{8, "", false}, {9, "2027-01-01T23:49:14Z", false}, {13, "", true}, {14, "2027-01-01T23:49:14Z", true},
		{19, "2027-01-01T23:49:14Z", true}, {20, "", false}, {28, "2027-01-01T23:50:08Z", false}, {38, "2027-01-01T23:50:08Z", true},
	} {
		j.at(c.line)
		w, err := j.r.Work("w1:p1", j.sess)
		if err != nil {
			t.Fatal(err)
		}
		ended := ""
		if !w.Ended.IsZero() {
			ended = w.Ended.Format("2006-01-02T15:04:05Z")
		}
		if ended != c.ended || w.Woken != c.woken {
			t.Errorf("line %d: ended %q, woken %v", c.line, ended, w.Woken)
		}
	}
}

// What failed after the turn is news until the agent hears of it.
func TestFailedAfterTheTurn(t *testing.T) {
	j := newJobRecord(t, "main")
	for line, want := range map[int]bool{11: true, 12: false, 14: false} {
		j.r = New(j.opts)
		j.at(line)
		jobs, _ := j.jobs()
		for _, job := range jobs {
			if job.ID == "bfaei6yfh" && (job.State != JobFailed || job.AfterTurn != want) {
				t.Errorf("line %d: %s, after the turn %v", line, job.State, job.AfterTurn)
			}
		}
	}
}

func TestAnswerOfASubAgent(t *testing.T) {
	j := newJobRecord(t, "cleared")
	answer := func(line int) string {
		j.at(line)
		jobs, _ := j.jobs()
		for _, job := range jobs {
			if job.Kind == JobAgent {
				return job.Answer
			}
		}
		return "no agent"
	}
	if got := answer(23); got != "3 plums" {
		t.Errorf("answer = %q", got)
	}
	if got := answer(61); got != "" {
		t.Errorf("it works on another: %q", got)
	}
}

type countReads struct {
	io.ReaderAt
	n *atomic.Int64
}

func (c countReads) ReadAt(b []byte, off int64) (int, error) {
	n, err := c.ReaderAt.ReadAt(b, off)
	c.n.Add(int64(n))
	return n, err
}

// Catches a daemon that forgets, after a restart, what was started long ago in a
// long record, and one that reads the record twice for it.
func TestJobsAfterARestart(t *testing.T) {
	j := newJobRecord(t, "main")
	filler := func(n int) string { return strings.Repeat("x", n-1) + "\n" }
	lines := append([]string{}, j.lines[:28]...)
	// The sub-agents' start stands across the edge of the window of a first read.
	tail := strings.Join(j.lines[28:33], "")
	edge := lines[25]
	pad := TailWindow - len(tail) - len(strings.Join(lines[26:], "")) - len(edge)/2
	text := strings.Join(lines[:10], "") + filler(1500000) + strings.Join(lines[10:], "") + filler(pad) + tail
	if err := os.WriteFile(j.path, []byte(text[:len(text)/3]), 0o600); err != nil {
		t.Fatal(err)
	}
	j.now = clock(t, "2027-01-01T23:50:20Z")
	var read atomic.Int64
	reader := func() *Reader {
		r := New(j.opts)
		r.wrap = func(at io.ReaderAt) io.ReaderAt { return countReads{at, &read} }
		return r
	}
	list := func(r *Reader) []string {
		t.Helper()
		if _, err := r.Read("w1:p1", j.sess); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Plan("w1:p1", j.sess); err != nil {
			t.Fatal(err)
		}
		work, err := r.Work("w1:p1", j.sess)
		if err != nil {
			t.Fatal(err)
		}
		return jobWords(work.Jobs)
	}
	followed := reader()
	list(followed)
	if err := os.WriteFile(j.path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	was := list(followed)
	want := []string{"running agent Name the birds", "done agent Count the seeds", "stopped command ./slow.sh 300", "done command Water the beds", "failed command Weed the path"}
	if !reflect.DeepEqual(was, want) {
		t.Fatalf("before: %q", was)
	}
	read.Store(0)
	if got := list(reader()); !reflect.DeepEqual(got, was) {
		t.Errorf("after a restart %q, before it %q", got, was)
	}
	if n, size := read.Load(), int64(len(text)); n < size-4096 || n > size+MaxLine/100 {
		t.Errorf("read %d bytes of a record of %d", n, size)
	}
	read.Store(0)
	list(followed)
	if n := read.Load(); n != 0 {
		t.Errorf("read %d bytes of a record that did not change", n)
	}
}

// Catches what starts exactly where the window of a first read begins: a line of
// its own, which that read leaves out.
func TestJobsAtTheEdgeOfTheWindow(t *testing.T) {
	j := newJobRecord(t, "main")
	tail := strings.Join(j.lines[2:9], "") // from the start of Water the beds on
	text := strings.Repeat("x", 5000) + "\n" + j.lines[1] + tail
	text += strings.Repeat("x", TailWindow-len(tail)-1) + "\n"
	if err := os.WriteFile(j.path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	j.now = clock(t, "2027-01-01T23:49:20Z")
	j.want("the window begins with its start", "running command Water the beds", "running command Weed the path", "running command ./slow.sh 300")
}

// After /compact the record names again what runs and what ended, also what began
// before the part that was read.
func TestJobsNamedAgain(t *testing.T) {
	j := newJobRecord(t, "compacted")
	j.at(len(j.lines))
	j.want("read from the beginning", "running agent Draw the map", "done agent Stack the pots")
	jobs, _ := j.jobs()
	if jobs[0].Began.IsZero() || jobs[1].Ended.IsZero() || jobs[1].Answer == "" {
		t.Errorf("what was known is forgotten: %+v", jobs)
	}
	j.lines = j.lines[len(j.lines)-2:]
	j.at(2)
	j.r = New(j.opts)
	j.want("from there on", "running agent Draw the map", "done agent Stack the pots")
	jobs, _ = j.jobs()
	if !jobs[0].Began.IsZero() || !jobs[1].Ended.IsZero() {
		t.Errorf("nobody knows when: %+v", jobs)
	}
}

func TestJobsStaySmall(t *testing.T) {
	j := newJobRecord(t, "main")
	j.at(1)
	var b strings.Builder
	for i := range 50 {
		id := fmt.Sprintf("bjob%02d", i)
		for _, l := range []int{1, 2, 14} { // Water the beds: the call, its start, its end
			b.WriteString(strings.NewReplacer("toolu_01", "toolu_x"+id, "b1qfxv8dm", id, "Water the beds", "Bed "+id).Replace(j.lines[l]))
		}
	}
	appendLines(t, j.path, b.String())
	jobs, err := j.jobs()
	if err != nil || len(jobs) != jobsEnded || jobs[0].ID != "bjob49" || jobs[0].Title != "Bed bjob49" {
		t.Errorf("%d jobs (%v): %q", len(jobs), err, jobWords(jobs))
	}
}

// A record must not make the daemon read a file that is no command's output.
func TestJobOutput(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "11111111-2222-4333-8444-555555555555", "tasks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good := write(filepath.Join(dir, "b1.output"), "\x1b[32mwatering\x1b[0m bed 1\r\nwatering bed 2\n\n")
	long := write(filepath.Join(dir, "b2.output"), strings.Repeat("watering a bed\n", jobOutput/10))
	other := write(filepath.Join(dir, "secret"), "no")
	outside := write(filepath.Join(t.TempDir(), "b1.output"), "no")
	link := filepath.Join(dir, "b3.output")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	if text, whole := (Job{ID: "b1", Kind: JobCommand, output: good}).Output(); text != "watering bed 1\nwatering bed 2" || !whole {
		t.Errorf("%q, whole %v", text, whole)
	}
	bar := write(filepath.Join(dir, "b4.output"), strings.Repeat("\r 10% of the beds", jobOutput/10)+"\r 99%")
	if text, whole := (Job{ID: "b4", Kind: JobCommand, output: bar}).Output(); whole || !strings.HasSuffix(text, " 10% of the beds\n 99%") || strings.Contains(text, "\r") {
		t.Errorf("progress: %d letters, whole %v", len(text), whole)
	}
	if text, whole := (Job{ID: "b2", Kind: JobCommand, output: long}).Output(); whole || !strings.HasPrefix(text, "watering a bed\n") || len(text) > jobOutput {
		t.Errorf("long: %d letters, whole %v", len(text), whole)
	}
	for name, job := range map[string]Job{
		"another name": {ID: "b1", Kind: JobCommand, output: other}, "another folder": {ID: "b1", Kind: JobCommand, output: outside},
		"a link": {ID: "b3", Kind: JobCommand, output: link}, "a sub-agent": {ID: "b1", Kind: JobAgent, output: good},
		"up": {ID: "b1", Kind: JobCommand, output: dir + "/../tasks/../../b1.output"},
	} {
		if text, _ := job.Output(); text != "" {
			t.Errorf("%s: %q", name, text)
		}
	}
}

func TestUsageLimitOfAStop(t *testing.T) {
	for _, c := range []struct {
		code, text, which string
		status            int
		limit             bool
	}{
		{"rate_limit", "You've hit your session limit · resets 3pm (America/Los_Angeles)", "session", 429, true},
		{"rate_limit", "You've hit your weekly limit · resets Jan 5 at 3pm", "week", 429, true},
		{"rate_limit", "You've hit your limit · resets 3pm", "", 429, true},
		{"usage_limit_exceeded", "You've hit your usage limit. Try again in 2 hours.", "", 0, true},
		{"billing_error", "Your credit balance is too low", "credit", 402, true},
		{"rate_limit", "Too many requests", "", 429, false},
	} {
		if which, ok := ClassifyError(c.status, c.code, c.text, 0).UsageLimit(); which != c.which || ok != c.limit {
			t.Errorf("%s: %q, %v", c.text, which, ok)
		}
	}
	if _, ok := (*TurnError)(nil).UsageLimit(); ok {
		t.Error("no stop is no limit")
	}
}
