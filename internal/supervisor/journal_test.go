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

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// jsonString is s as a JSON string literal.
func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// withWorkerLog points the transcript reader at a temp home.
func withWorkerLog(dir string) func(*Config) {
	return func(c *Config) {
		c.WorkerLog = workerlog.New(workerlog.Options{
			ClaudeProjects: filepath.Join(dir, "projects"),
			CodexSessions:  filepath.Join(dir, "sessions"),
			TreePIDs:       func(roots workerlog.ProcessRoots) []int { return roots.Direct() },
			AgyRoots:       []string{filepath.Join(dir, "agy")},
			GrokHome:       filepath.Join(dir, "grok"),
			OpenFiles:      func([]int) []string { return nil },
		})
	}
}

// claudeTurn writes one Claude Code turn — the instruction (as the
// orchestrator sent it, with the sign-off), an edit, the final message — to a
// transcript file and points the pane's row at it.
func claudeTurn(t *testing.T, h *harness, pane, final string) {
	t.Helper()
	path := filepath.Join(h.dir, "claude-session.jsonl")
	lines := []string{
		`{"type":"user","message":{"role":"user","content":` + jsonString(withSignOff("Fix the rounding bug")) + `}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Reading /work/w5/calc/total.go first."},{"type":"tool_use","name":"Edit","input":{"file_path":"/work/w5/calc/total.go"}}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":` + jsonString(final) + `}]}}`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update(pane, func(a *state.Agent) {
		a.SessionSource, a.SessionKind, a.SessionValue = "herdr:claude", herdr.SessionKindPath, path
	}); err != nil {
		t.Fatal(err)
	}
}

// A finish appends a journal entry from the worker's own transcript, and
// the announce turn hears what the worker wrote before its screen
// (dev/archive/iteration-2.md WP4: the orchestrator relayed working notes because the
// screen was all it had).
func TestDoneJournalsAndTheAnnounceHearsTheWorkerFirst(t *testing.T) {
	m := braintest.NewModel()
	m.EventDefault = announceReply("Auth fixed the rounding.", "idle", "", "", false)
	dir := t.TempDir()
	h := newBrainHarness(t, m, withWorkerLog(dir))
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	final := "The total now rounds half up; see /work/w5/calc/total.go.\nWhat changed: rounding.\nWhat needs a decision: nothing.\nWhat is next: nothing."
	claudeTurn(t, h, "w5:p1", final)
	h.sup.touch("w5:p1")
	doneAuth(h)

	row, _ := h.store.Get("w5:p1")
	if len(row.Journal) != 1 {
		t.Fatalf("journal = %+v", row.Journal)
	}
	e := row.Journal[0]
	if e.Event != "done" || !e.At.Equal(t0) {
		t.Errorf("entry = %+v", e)
	}
	if e.LastAssistant != "The total now rounds half up; see a file\nWhat changed: rounding.\nWhat needs a decision: nothing.\nWhat is next: nothing." {
		t.Errorf("last_assistant = %q (scrubbed line by line)", e.LastAssistant)
	}
	if e.Instruction != "Fix the rounding bug." {
		t.Errorf("instruction = %q (without the sign-off)", e.Instruction)
	}
	if !reflect.DeepEqual(e.FilesTouched, []string{"total.go"}) || !reflect.DeepEqual(e.Tools, map[string]int{"Edit": 1}) {
		t.Errorf("files %v tools %v", e.FilesTouched, e.Tools)
	}
	ev := h.log.ofType("worker.journal")
	if len(ev) != 1 || payload(ev[0])["agent"] != "auth" || payload(ev[0])["event"] != "done" {
		t.Errorf("worker.journal = %v", ev)
	}

	calls := m.Calls()
	if len(calls) == 0 {
		t.Fatal("no announce turn")
	}
	text := calls[0].Text()
	wrote := strings.Index(text, "What the worker wrote")
	screen := strings.Index(text, "The screen the supervisor read for this event")
	if wrote < 0 || screen < 0 || wrote > screen {
		t.Fatalf("worker's words at %d, screen at %d:\n%s", wrote, screen, text)
	}
	if !strings.Contains(text[wrote:screen], "source=transcript>>>") || !strings.Contains(text[wrote:screen], "What is next: nothing.") {
		t.Errorf("the worker's message is not wrapped as worker output:\n%s", text[wrote:screen])
	}

	// done -> idle is the same finish seen again: no second entry. A new
	// block with nothing new in the transcript adds none either.
	h.transition("w5:p1", herdr.StateDone, herdr.StateIdle)
	if row, _ := h.store.Get("w5:p1"); len(row.Journal) != 1 {
		t.Errorf("idle again added an entry: %+v", row.Journal)
	}
}

// No session reported: worker.session_missing once per pane and reason,
// and the entry still records the instruction the row knows.
func TestJournalWithoutASession(t *testing.T) {
	h := newHarness(t, withWorkerLog(t.TempDir()))
	h.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
	if _, err := h.store.Update("w5:p1", func(a *state.Agent) { a.CurrentTask = withSignOff("run the tests") }); err != nil {
		t.Fatal(err)
	}
	doneAuth(h)
	h.transition("w5:p1", herdr.StateDone, herdr.StateWorking)
	doneAuth(h)
	ev := h.log.ofType("worker.session_missing")
	if len(ev) != 1 || payload(ev[0])["reason"] != workerlog.ReasonNotReported || payload(ev[0])["agent"] != "auth" {
		t.Errorf("worker.session_missing = %v", ev)
	}
	row, _ := h.store.Get("w5:p1")
	if len(row.Journal) != 1 || row.Journal[0].Instruction != "run the tests." || row.Journal[0].LastAssistant != "" {
		t.Errorf("journal = %+v (one entry: the second finish knew nothing new)", row.Journal)
	}
	if row.LastTask != "run the tests." {
		t.Errorf("last_task = %q", row.LastTask)
	}
	// A pane first seen at rest has no news: no entry.
	old := filepath.Join(h.dir, "old.jsonl")
	if err := os.WriteFile(old, []byte(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Hours-old history."}]}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.sup.HandleTransition(t.Context(), herdr.Transition{PaneID: "w6:p1", To: herdr.StateDone, At: h.clock.Now(), Agent: "claude",
		Session: &herdr.AgentSession{Source: "herdr:claude", Kind: herdr.SessionKindPath, Value: old}})
	if row, ok := h.store.Get("w6:p1"); !ok || row.SessionValue != old || len(row.Journal) != 0 {
		t.Errorf("discovery journaled: %+v", row.Journal)
	}
}

// The ledger shows the last journal entries and recall finds all of them.
func TestJournalInTheLedgerAndRecall(t *testing.T) {
	m := braintest.NewModel(
		braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolRecall, map[string]any{"query": "rounding"})}},
		braintest.Step{Text: braintest.Reply("It fixed the rounding.", "")},
	)
	h := newBrainHarness(t, m)
	h.addAgent("w5:p1", "auth", "claude", herdr.StateIdle)
	for i, text := range []string{"Set up the project.", "Added the parser.", "Wrote the docs.", "Fixed the rounding in the total."} {
		if err := h.store.AppendJournal("w5:p1", state.JournalEntry{At: t0.Add(time.Duration(i) * time.Minute), Event: "done", LastAssistant: text}); err != nil {
			t.Fatal(err)
		}
	}
	h.clock.Advance(5 * time.Minute)
	h.say("what did auth fix?")
	calls := m.Calls()
	if len(calls) < 2 {
		t.Fatalf("calls = %d", len(calls))
	}
	system := calls[0].System()
	if strings.Contains(system, "Set up the project") || !strings.Contains(system, `ago: "Fixed the rounding in the total."`) || !strings.Contains(system, `"Added the parser."`) {
		t.Errorf("ledger:\n%s", system)
	}
	if !strings.Contains(calls[1].Text(), `auth journal (16:58, done): wrote "Fixed the rounding in the total."`) {
		t.Errorf("recall result:\n%s", calls[1].Text())
	}
}

// Every instruction the orchestrator sends carries the sign-off; nothing the
// user hears or the roster keeps does.
func TestPromptCarriesTheSignOff(t *testing.T) {
	m := braintest.NewModel(
		braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolPrompt, map[string]any{"agent": "auth", "text": "Run the tests"})}},
		braintest.Step{Text: braintest.Reply("Telling auth to run the tests.", "")},
		braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolPrompt, map[string]any{"agent": "auth", "text": "Now the docs."})}},
		braintest.Step{Text: braintest.Reply("Telling auth to do the docs.", "")},
	)
	h := newBrainHarness(t, m, func(c *Config) { c.Chattiness = string(Chatty) })
	h.addAgent("w5:p1", "auth", "codex", herdr.StateIdle)
	h.say("tell auth to run the tests")
	got := h.promptRequests()
	if len(got) != 1 || got[0][1] != "Run the tests. "+SignOff {
		t.Fatalf("prompts = %v", got)
	}
	p, _ := h.pending()
	if p.SpokenSummary != "Telling auth to run the tests." {
		t.Errorf("pending summary = %q", p.SpokenSummary)
	}
	row, _ := h.store.Get("w5:p1")
	if row.CurrentTask != "Run the tests." {
		t.Errorf("current task = %q", row.CurrentTask)
	}
	h.clock.Advance(time.Second)
	h.transition("w5:p1", herdr.StateIdle, herdr.StateWorking)
	// Silent context here (just sent); its text is what matters.
	if all := h.pusher.all(); len(all) == 0 || all[len(all)-1].Text != `auth started on "Run the tests".` {
		t.Errorf("started push = %+v", all)
	}
	h.transition("w5:p1", herdr.StateWorking, herdr.StateIdle)
	h.say("now the docs")
	if got := h.promptRequests(); len(got) != 2 || !strings.HasSuffix(got[1][1], SignOff) {
		t.Errorf("second prompt = %v", got)
	}
	if n := h.log.count("supervisor.signoff"); n != 1 {
		t.Errorf("supervisor.signoff logged %d times, want once", n)
	}
	if withoutSignOff(withSignOff("Run the tests")) != "Run the tests." || withSignOff(withSignOff("x.")) != "x. "+SignOff {
		t.Error("withSignOff / withoutSignOff do not round-trip")
	}
}

// Tier-3 bench 2026-10-03 (run A, herdr.send): a Chinese instruction
// reached the worker as "请运行 shop 相关的测试。. When you finish, …".
// The sign-off join respects CJK terminators.
func TestSignOffJoinRespectsCJKTerminators(t *testing.T) {
	for in, want := range map[string]string{
		"请运行 shop 相关的测试。": "请运行 shop 相关的测试。 " + SignOff,
		"请运行 shop 相关的测试":  "请运行 shop 相关的测试。 " + SignOff,
		"能修好吗？":           "能修好吗？ " + SignOff,
		"Run the tests":   "Run the tests. " + SignOff,
		"Run the tests!":  "Run the tests! " + SignOff,
	} {
		if got := withSignOff(in); got != want {
			t.Errorf("withSignOff(%q) = %q, want %q", in, got, want)
		}
	}
}

// A slash command goes to the worker bare, without trailing punctuation;
// prose, even starting with "/", keeps the trailer.
func TestSignOffSkipsSlashCommands(t *testing.T) {
	for in, want := range map[string]string{
		"/permissions":         "/permissions",
		"/permissions.":        "/permissions",
		"/permissions。":        "/permissions",
		"  /model gpt-5  ":     "/model gpt-5",
		"/model gpt-5!":        "/model gpt-5",
		"/compact":             "/compact",
		"/compact\nthen go on": "/compact\nthen go on. " + SignOff,
		"Run the tests":        "Run the tests. " + SignOff,
		"  Run the tests  ":    "Run the tests. " + SignOff,
	} {
		if got := withSignOff(in); got != want {
			t.Errorf("withSignOff(%q) = %q, want %q", in, got, want)
		}
	}
	if withoutSignOff(withSignOff("/permissions")) != "/permissions" {
		t.Error("a slash command's task text is not the command")
	}
}

func setSessionLines(t *testing.T, h *harness, pane, kind string, lines ...string) {
	t.Helper()
	path := filepath.Join(h.dir, strings.ReplaceAll(pane, ":", "-")+"-"+kind+".jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update(pane, func(a *state.Agent) {
		a.SessionSource, a.SessionKind, a.SessionValue = "herdr:"+kind, herdr.SessionKindPath, path
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStopErrorsNeverSayFinishedWithoutBrain(t *testing.T) {
	t.Run("claude 529 overloaded speaks at chatty and never says finished", func(t *testing.T) {
		h := newHarness(t, withWorkerLog(t.TempDir()), func(c *Config) { c.Chattiness = string(Chatty) })
		h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		setSessionLines(t, h, "w5:p1", "claude",
			`{"type":"user","message":{"role":"user","content":"Audit the auth handler."}}`,
			`{"type":"assistant","isApiErrorMessage":true,"error":"server_error","apiErrorStatus":529,"message":{"role":"assistant","content":[{"type":"text","text":"API Error: 529 {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}"}]}}`,
		)
		// Chatty announces an uninvolved stop honestly.
		doneAuth(h)

		got := h.pusher.last(t).Text
		want := "auth stopped because the model provider returned 529 overloaded."
		if got != want {
			t.Fatalf("push = %q, want %q", got, want)
		}
		row, _ := h.store.Get("w5:p1")
		if row.LastResult == nil || row.LastResult.Spoken != "stopped because the model provider returned 529 overloaded" || row.LastResult.StopReason != "stopped because the model provider returned 529 overloaded" {
			t.Fatalf("LastResult = %+v", row.LastResult)
		}
		if len(row.Journal) != 1 || row.Journal[0].Error != "stopped because the model provider returned 529 overloaded" || row.Journal[0].LastAssistant != "" {
			t.Fatalf("Journal = %+v", row.Journal)
		}

		brief, _ := h.sup.briefingText()
		if !strings.Contains(brief, "it stopped under a minute ago because the model provider returned 529 overloaded") || strings.Contains(brief, "finished work") {
			t.Errorf("briefing = %q", brief)
		}
		h.clock.Advance(3 * time.Minute)
		brief3, _ := h.sup.briefingText()
		if !strings.Contains(brief3, "it stopped 3 min ago because the model provider returned 529 overloaded") || strings.Contains(brief3, "finished work") {
			t.Errorf("briefing after 3m = %q", brief3)
		}
		_, st, ok := h.sup.AgentNow("auth")
		if !ok || !strings.Contains(st, "it last stopped 3 min ago because the model provider returned 529 overloaded") || strings.Contains(st, "finished work") {
			t.Errorf("AgentNow = %q", st)
		}
	})

	t.Run("codex quota wall on working to idle", func(t *testing.T) {
		h := newHarness(t, withWorkerLog(t.TempDir()), func(c *Config) { c.Chattiness = string(Chatty) })
		h.addAgent("w6:p1", "docs", "codex", herdr.StateWorking)
		setSessionLines(t, h, "w6:p1", "codex",
			`{"type":"event_msg","payload":{"type":"user_message","message":"Write release notes."}}`,
			`{"type":"event_msg","payload":{"type":"error","message":"You've hit your usage limit. Try again in 2 hours.","codex_error_info":"usage_limit_exceeded"}}`,
			`{"type":"event_msg","payload":{"type":"turn_aborted","reason":"interrupted"}}`,
		)
		h.srv.SetScreen("w6:p1", "Usage limit exceeded")
		h.transition("w6:p1", herdr.StateWorking, herdr.StateIdle)

		if got, want := h.pusher.last(t).Text, "docs stopped because it hit its usage limit, resets in 2 hours."; got != want {
			t.Errorf("push = %q, want %q", got, want)
		}
	})

	t.Run("user abort stays quiet when uninvolved at normal, honest when involved", func(t *testing.T) {
		h := newHarness(t, withWorkerLog(t.TempDir()), func(c *Config) { c.Chattiness = string(Normal) })
		h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		setSessionLines(t, h, "w5:p1", "claude",
			`{"type":"user","message":{"role":"user","content":"Search everything."}}`,
			`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user]"}]}}`,
		)
		doneAuth(h)
		if all := h.pusher.all(); len(all) != 0 {
			t.Errorf("uninvolved abort pushed at normal: %+v", all)
		}
		row, _ := h.store.Get("w5:p1")
		if row.LastResult == nil || row.LastResult.StopReason != "stopped because its turn was aborted" {
			t.Errorf("LastResult = %+v", row.LastResult)
		}

		// Involved agent aborting is spoken honestly.
		h.addAgent("w6:p1", "docs", "claude", herdr.StateWorking)
		h.sup.touch("w6:p1")
		setSessionLines(t, h, "w6:p1", "claude",
			`{"type":"user","message":{"role":"user","content":"Build docs."}}`,
			`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user]"}]}}`,
		)
		h.srv.SetScreen("w6:p1", "Interrupted")
		h.transition("w6:p1", herdr.StateWorking, herdr.StateDone)
		if got, want := h.pusher.last(t).Text, "docs stopped because its turn was aborted."; got != want {
			t.Errorf("involved abort push = %q, want %q", got, want)
		}
	})
}

func TestStopErrorsAndNarrationReachBrain(t *testing.T) {
	t.Run("orchestrator reply is preserved", func(t *testing.T) {
		m := braintest.NewModel()
		m.EventDefault = announceReply("Auth stopped after a provider error.", "idle", "", "", false)
		h := newBrainHarness(t, m, withWorkerLog(t.TempDir()))
		h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		h.sup.touch("w5:p1")
		setSessionLines(t, h, "w5:p1", "claude",
			`{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":529,"message":{"content":"API Error: 529 Overloaded"}}`,
		)
		doneAuth(h)
		if got := h.pusher.last(t).Text; got != "Auth stopped after a provider error." {
			t.Fatalf("push = %q", got)
		}
	})
	t.Run("quota wall reaches announce turn and read_screen session", func(t *testing.T) {
		m := braintest.NewModel(
			braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolReadScreen, map[string]any{"agent": "auth", "source": "session"})}},
			*announceReply("Auth hit its usage limit and resets at 3pm.", "idle", "", "", false),
		)
		h := newBrainHarness(t, m, withWorkerLog(t.TempDir()))
		m.EventDefault = nil
		h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		setSessionLines(t, h, "w5:p1", "claude",
			`{"type":"user","message":{"role":"user","content":"Finish the migration."}}`,
			`{"type":"assistant","isApiErrorMessage":true,"error":"rate_limit","message":{"role":"assistant","content":[{"type":"text","text":"You've hit your limit · resets 3pm (America/Los_Angeles)"}]}}`,
		)
		h.sup.touch("w5:p1")
		doneAuth(h)

		calls := m.Calls()
		if len(calls) < 2 {
			t.Fatalf("calls = %d, want 2", len(calls))
		}
		first := calls[0].Text()
		if !strings.Contains(first, `template="auth stopped because it hit its usage limit, resets 3pm."`) || !strings.Contains(first, "did not finish cleanly") {
			t.Errorf("announce request missing stop error:\n%s", first)
		}
		if !strings.Contains(first, "source=transcript>>>") || !strings.Contains(first, "You've hit your limit") {
			t.Errorf("announce turn missing wrapped transcript stop detail:\n%s", first)
		}
		second := calls[1].Text()
		if !strings.Contains(second, "How its last turn ended: stopped because it hit its usage limit, resets 3pm") {
			t.Errorf("read_screen(source=session) missing stop error:\n%s", second)
		}
	})

	t.Run("owed stop timeout falls back to stop sentence instead of noFindingSentence", func(t *testing.T) {
		m := braintest.NewModel(
			// Twice: a second Gemini model is asked when the first does not answer.
			braintest.Step{Err: context.DeadlineExceeded}, braintest.Step{Err: context.DeadlineExceeded},
		)
		h := newBrainHarness(t, m, withWorkerLog(t.TempDir()))
		m.EventDefault = nil
		h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		now := h.clock.Now()
		if _, err := h.store.Update("w5:p1", func(a *state.Agent) {
			a.CurrentTask = "Run the migration."
			a.LastInteraction = &now
		}); err != nil {
			t.Fatal(err)
		}
		setSessionLines(t, h, "w5:p1", "claude",
			`{"type":"user","message":{"role":"user","content":"Run the migration."}}`,
			`{"type":"assistant","isApiErrorMessage":true,"error":"server_error","apiErrorStatus":529,"message":{"role":"assistant","content":[{"type":"text","text":"API Error: 529 {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}"}]}}`,
		)
		doneAuth(h)
		if got, want := h.pusher.last(t).Text, "auth stopped because the model provider returned 529 overloaded."; got != want {
			t.Errorf("timeout fallback push = %q, want %q", got, want)
		}
	})

	t.Run("narration-only claude turn populates journal and announce transcript", func(t *testing.T) {
		m := braintest.NewModel()
		m.EventDefault = announceReply("Auth fixed the race.", "idle", "", "", false)
		h := newBrainHarness(t, m, withWorkerLog(t.TempDir()))
		h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		setSessionLines(t, h, "w5:p1", "claude",
			`{"type":"user","message":{"role":"user","content":"Fix the race in pool."}}`,
			`{"type":"assistant","thinkingDisplay":"updates","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Fixed the pool race and verified with -race.","signature":"EpgBbmFycmF0aW9u"}]}}`,
		)
		h.sup.touch("w5:p1")
		doneAuth(h)

		row, _ := h.store.Get("w5:p1")
		if len(row.Journal) != 1 || row.Journal[0].LastAssistant != "Fixed the pool race and verified with -race." {
			t.Fatalf("Journal = %+v", row.Journal)
		}
		calls := m.Calls()
		if len(calls) == 0 || !strings.Contains(calls[0].Text(), "Fixed the pool race and verified with -race.") {
			t.Fatalf("narration missing from announce turn:\n%+v", calls)
		}
	})
}

func TestStopAnnouncementRespectsReply(t *testing.T) {
	for _, tc := range []struct{ name, spoken, urgency string }{{"honest", "Auth hit its limit.", "idle"}, {"skip", "", "skip"}} {
		t.Run(tc.name, func(t *testing.T) {
			m := braintest.NewModel()
			m.EventDefault = announceReply(tc.spoken, tc.urgency, "", "", false)
			h := newBrainHarness(t, m, withWorkerLog(t.TempDir()))
			h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
			h.sup.touch("w5:p1")
			setSessionLines(t, h, "w5:p1", "claude", `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":529,"message":{"content":"API Error: 529 Overloaded"}}`)
			doneAuth(h)
			pushes := h.pusher.all()
			if tc.spoken == "" {
				if len(pushes) != 0 {
					t.Errorf("skip pushed: %+v", pushes)
				}
				return
			}
			if len(pushes) != 1 || pushes[0].Text != tc.spoken {
				t.Errorf("pushes = %+v", pushes)
			}
		})
	}
}

func TestUninvolvedTransientStopQuietAtNormal(t *testing.T) {
	h := newHarness(t, withWorkerLog(t.TempDir()), func(c *Config) { c.Chattiness = string(Normal) })
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	setSessionLines(t, h, "w5:p1", "claude", `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":529,"message":{"content":"API Error: 529 Overloaded"}}`)
	doneAuth(h)
	if pushes := h.pusher.all(); len(pushes) != 0 {
		t.Errorf("pushes = %+v", pushes)
	}
}

func TestAgentNowDoesNotRepeatStop(t *testing.T) {
	now := time.Now()
	a := state.Agent{State: herdr.StateWorking, LastResult: &state.Result{At: now.Add(-time.Minute), StopReason: "stopped because its turn was aborted"}, Journal: []state.JournalEntry{{At: now.Add(-time.Minute), Error: "stopped because its turn was aborted"}}}
	if got := agentState(a, now); strings.Count(got, "because its turn was aborted") != 1 {
		t.Errorf("state = %q", got)
	}
}

func TestSignOffPreservesTrailingImagePath(t *testing.T) {
	if isSlashCommand("/tmp/photo.png") {
		t.Error("image path is not a slash command")
	}
	for _, in := range []string{"look\n/tmp/photo.png", "~/photo.png", "/tmp/photo.png"} {
		got := withSignOff(in)
		if got != in+"\n"+SignOff {
			t.Errorf("got %q", got)
		}
		if again := withSignOff(got); again != got {
			t.Errorf("sign-off duplicated: %q", again)
		}
	}
}

func TestJournalRedactsWorkerSecrets(t *testing.T) {
	h := newHarness(t, withWorkerLog(t.TempDir()))
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	secret := "sk-" + "example1234567890abcdef"
	claudeTurn(t, h, "w5:p1", "result "+secret)
	row, _ := h.store.Get("w5:p1")
	h.sup.recordJournal(t.Context(), row, workerlog.ProcessRoots{}, "done", false)
	row, _ = h.store.Get("w5:p1")
	if len(row.Journal) != 1 || strings.Contains(row.Journal[0].LastAssistant, secret) || !strings.Contains(row.Journal[0].LastAssistant, "[REDACTED]") {
		t.Error("journal did not redact the worker secret")
	}
}
