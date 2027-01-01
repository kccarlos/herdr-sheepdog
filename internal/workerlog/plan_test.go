package workerlog

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func recorded(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "claudeplan", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.SplitAfter(strings.TrimSuffix(string(b), "\n"), "\n")
}

// planned is a transcript with the recorded lines up to and with the first one
// that holds until ("" is none of them), and its reader.
func planned(t *testing.T, until string) (r *Reader, path string, sess Session) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r, sess = New(Options{ClaudeSessions: t.TempDir()}), Session{Agent: "claude", Kind: "path", Value: path}
	if until != "" {
		appendLines(t, path, recordedUntil(t, until)...)
	}
	return r, path, sess
}

func recordedUntil(t *testing.T, until string) []string {
	t.Helper()
	lines := recorded(t, "main.jsonl")
	for i, l := range lines {
		if strings.Contains(l, until) {
			return append(lines[:i:i], strings.TrimSuffix(l, "\n")+"\n")
		}
	}
	t.Fatalf("nothing recorded holds %s", until)
	return nil
}

func wantPlan(t *testing.T, r *Reader, sess Session, when string, want ...string) {
	t.Helper()
	steps, err := r.Plan("w1:p1", sess)
	if err != nil {
		t.Fatalf("%s: %v", when, err)
	}
	var got []string
	for _, s := range steps {
		got = append(got, s.State+" "+s.Text)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: plan = %q, want %q", when, got, want)
	}
}

const (
	typed  = `{"type":"user","message":{"role":"user","content":"Cap it at three tries."}}` + "\n"
	queued = `{"type":"attachment","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Faster.","origin":{"kind":"human"}}}` + "\n"
)

func TestPlanFollowsTheRecordedSteps(t *testing.T) {
	for _, c := range []struct {
		when, until string
		want        []string
	}{
		{"asked for, not made yet", `"id":"toolu_01"`, nil},
		{"created", `"tool_use_id":"toolu_03"`, []string{"open Read the webhook code", "open Write the tests", "open Update the docs"}},
		{"begun", `"tool_use_id":"toolu_04"`, []string{"now Read the webhook code", "open Write the tests", "open Update the docs"}},
		{"finished and reworded", `"tool_use_id":"toolu_06"`, []string{"done Read the webhook code", "now Write the tests for three tries", "open Update the docs"}},
		{"removed; one that is not there is refused", `"tool_use_id":"toolu_10"`, []string{"done Read the webhook code", "now Write the tests for three tries"}},
		{"listed with a sub-agent's steps", `"tool_use_id":"toolu_12"`, []string{"done Read the webhook code", "done Write the tests for three tries"}},
		{"one more", `"tool_use_id":"toolu_13"`, []string{"done Read the webhook code", "done Write the tests for three tries", "open Open a pull request"}},
	} {
		r, _, sess := planned(t, c.until)
		wantPlan(t, r, sess, c.when, c.want...)
	}
}

func TestPlanDoesNotTakeARefusedChange(t *testing.T) {
	r, path, sess := planned(t, `"tool_use_id":"toolu_04"`)
	for _, l := range recorded(t, "main.jsonl") {
		if strings.Contains(l, `"99"`) { // the recorded refusal, of a step that is there
			appendLines(t, path, strings.ReplaceAll(l, `"99"`, `"1"`))
		}
	}
	wantPlan(t, r, sess, "refused", "now Read the webhook code", "open Write the tests", "open Update the docs")
}

func TestPlanOfASubAgentDoesNotCount(t *testing.T) {
	r, path, sess := planned(t, `"tool_use_id":"toolu_04"`)
	appendLines(t, path, recorded(t, "subagent.jsonl")...)
	wantPlan(t, r, sess, "its lines in the same record", "now Read the webhook code", "open Write the tests", "open Update the docs")
}

func TestPlanIsGoneWithTheNextMessage(t *testing.T) {
	for name, message := range map[string]string{"typed": typed, "sent while it worked": queued} {
		r, path, sess := planned(t, `"tool_use_id":"toolu_05"`)
		appendLines(t, path, message)
		wantPlan(t, r, sess, name)
		lines := recordedUntil(t, `"tool_use_id":"toolu_06"`)
		appendLines(t, path, lines[len(lines)-2:]...)
		wantPlan(t, r, sess, name+", then touched", "done Read the webhook code", "now Write the tests for three tries", "open Update the docs")
	}
	// What a program or another agent sends is no message of the user's.
	r, path, sess := planned(t, `"tool_use_id":"toolu_05"`)
	appendLines(t, path, recordedUntil(t, `"task-notification"`)...)
	for _, l := range recorded(t, "main.jsonl") {
		if strings.Contains(l, `"peer"`) {
			appendLines(t, path, l)
		}
	}
	wantPlan(t, r, sess, "a sub-agent reports", "done Read the webhook code", "open Write the tests", "open Update the docs")
}

func TestPlanBeginsAnewAfterAFinishedOne(t *testing.T) {
	r, path, sess := planned(t, `"tool_use_id":"toolu_12"`)
	appendLines(t, path, typed)
	all := recorded(t, "main.jsonl")
	appendLines(t, path, all[len(all)-2], all[len(all)-1]+"\n")
	wantPlan(t, r, sess, "a new step", "open Open a pull request")
}

func TestPlanIsNotGuessedWhenLinesWereSkipped(t *testing.T) {
	r, path, sess := planned(t, `"tool_use_id":"toolu_03"`)
	pad := `{"type":"system","content":"` + strings.Repeat("x", 1<<20) + `"}` + "\n"
	appendLines(t, path, pad, pad, pad)
	all := recorded(t, "main.jsonl")
	appendLines(t, path, all[7:13]...)
	wantPlan(t, r, sess, "its beginning is out of reach")
	appendLines(t, path, recordedUntil(t, `"tool_use_id":"toolu_09"`)[13:]...)
	wantPlan(t, r, sess, "the agent looked at the whole list", "done Read the webhook code", "now Write the tests for three tries")
}

// The journal must hear the same of a turn whether or not somebody looked at
// the plan meanwhile, and no line is read twice.
func TestPlanTakesNothingFromTheJournal(t *testing.T) {
	path, sess := copyFixture(t)
	looked, alone := New(Options{}), New(Options{})
	lines := recorded(t, "main.jsonl")
	steps := func() {
		t.Helper()
		if _, err := looked.Plan("w1:p1", sess); err != nil {
			t.Fatal(err)
		}
	}
	steps()
	appendLines(t, path, typed)
	steps()
	appendLines(t, path, lines[1:9]...)
	appendLines(t, path, `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"The cap is in."}]}}`+"\n")
	steps()
	got, err := looked.Read("w1:p1", sess)
	if err != nil {
		t.Fatal(err)
	}
	want, err := alone.Read("w1:p1", sess)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || got.Tools["TaskCreate"] != 3 {
		t.Errorf("after looks = %+v\nwithout = %+v", got, want)
	}
	if again, err := looked.Read("w1:p1", sess); err != nil || again.Bytes != 0 || again.LastAssistant != "The cap is in." {
		t.Errorf("read again = %+v, %v", again, err)
	}
	wantPlan(t, looked, sess, "after the journal", "now Read the webhook code", "open Write the tests", "open Update the docs")
}

// Several devices ask at once: each line still counts once.
func TestPlanAskedAtOnceReadsEachLineOnce(t *testing.T) {
	path, sess := copyFixture(t)
	r := New(Options{})
	if _, err := r.Read("w1:p1", sess); err != nil {
		t.Fatal(err)
	}
	appendLines(t, path, typed, strings.Repeat(recorded(t, "main.jsonl")[9], 2000))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _, _ = r.Plan("w1:p1", sess) })
	}
	wg.Wait()
	if d, err := r.Read("w1:p1", sess); err != nil || d.Tools["TaskUpdate"] != 2000 {
		t.Errorf("read = %v, %v", d.Tools, err)
	}
}

func TestPlanIsThisSessions(t *testing.T) {
	projects, sessions := t.TempDir(), t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(projects, "-w", "one.jsonl"), strings.Join(recordedUntil(t, `"tool_use_id":"toolu_04"`), ""))
	write(filepath.Join(projects, "-w", "two.jsonl"), typed)
	write(filepath.Join(sessions, "7.json"), `{"sessionId":"one","cwd":"/w"}`)
	r := New(Options{ClaudeProjects: projects, ClaudeSessions: sessions, TreePIDs: func(ProcessRoots) []int { return []int{7} }})
	sess := Session{Pane: "w1:p1", Agent: "claude", Roots: ProcessRoots{PID: 7}, Cwd: "/w"}
	if _, err := r.Read("w1:p1", sess); err != nil {
		t.Fatal(err)
	}
	known := Session{Agent: "claude", Kind: "id", Source: "herdr:claude", Value: "one", Cwd: "/w"}
	wantPlan(t, r, known, "the first session", "now Read the webhook code", "open Write the tests", "open Update the docs")
	write(filepath.Join(sessions, "7.json"), `{"sessionId":"two","cwd":"/w"}`) // /clear
	wantPlan(t, r, known, "after /clear, before herdr knows")
}

func TestPlanOnlyFromARecordedFormat(t *testing.T) {
	sess := Session{Agent: "codex", Source: "herdr:codex", Kind: "id", Value: codexID}
	r := fixtureReader()
	wantPlan(t, r, sess, "Codex")
	if len(r.cursors) != 0 {
		t.Error("a record without a known plan was read")
	}
}
