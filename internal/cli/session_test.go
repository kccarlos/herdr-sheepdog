package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSessionCaptureAndResume proves both halves of an investigation's
// follow-up: the session id comes out of each backend's own output
// (codex's thread.started, claude's session_id), and the resume template
// is rendered with it — the argv verified against the real CLIs in
// dev/reference/vendors/cli-query-tools.md §3, exercised here against the fake binary.
func TestSessionCaptureAndResume(t *testing.T) {
	bin := fakeBinPath(t)
	cfg := Config{
		CodexBin: bin, ClaudeBin: bin,
		CodexCmd:        []string{bin, "-C", "{cwd}", "{question}"},
		ClaudeCmd:       []string{bin, "{question}"},
		CodexResumeCmd:  []string{bin, "exec", "resume", "{session}", "{question}", "-c", "sandbox_mode=read-only"},
		ClaudeResumeCmd: []string{bin, "{question}", "--resume", "{session}"},
	}
	r := newTestRunner(t, cfg, Detection{Codex: true, Claude: true})
	ws := t.TempDir()

	t.Setenv("FAKE_SESSION", "sess-1")
	for _, tc := range []struct {
		backend Backend
		env     string
	}{{Codex, "FAKE_CODEX_JSONL"}, {Claude, "FAKE_CLAUDE_JSON"}} {
		t.Run(string(tc.backend), func(t *testing.T) {
			t.Setenv(tc.env, "1")
			res, err := r.Run(context.Background(), Query{Backend: tc.backend, Workspace: ws, Question: "why did it fail?"})
			if err != nil {
				t.Fatalf("first run: %v", err)
			}
			if res.SessionID != "sess-1" || res.Resumed {
				t.Fatalf("first run = %+v (want the reported session, not a resume)", res)
			}
			if !strings.Contains(res.Raw, "why did it fail?") {
				t.Errorf("answer not extracted: %q", res.Raw)
			}

			res, err = r.Run(context.Background(), Query{Backend: tc.backend, Workspace: ws, Question: "and why does that guard exist?", Session: res.SessionID})
			if err != nil {
				t.Fatalf("resume: %v", err)
			}
			if !res.Resumed || res.SessionID != "sess-1" {
				t.Errorf("resume = %+v", res)
			}
			argv := strings.Join(res.Argv, " ")
			if !strings.Contains(argv, "sess-1") || !strings.Contains(argv, "and why does that guard exist?") {
				t.Errorf("resume argv = %q (want {session} and {question} substituted)", argv)
			}
			if strings.Contains(argv, "{session}") || strings.Contains(argv, "{question}") {
				t.Errorf("resume argv still holds a placeholder: %q", argv)
			}
		})
	}
}

// TestCodexJSONLParsing covers the shapes stdout can take: the verified
// event stream, a truncated head (the output cap keeps the tail, so the
// thread id can be missing) and plain text from a template without
// --json.
func TestCodexJSONLParsing(t *testing.T) {
	const stream = `{"type":"thread.started","thread_id":"01a0c540-e202-74a3-9439-8ec094855a8a"}
{"type":"turn.started"}
{"type":"item.started","item":{"id":"item_0","type":"command_execution","command":"ls"}}
{"type":"item.completed","item":{"id":"item_0","type":"command_execution","command":"ls","exit_code":0}}
{"type":"item.completed","item":{"id":"item_1","type":"agent_message","text":"The clamp test asserts the wrong bound."}}
{"type":"turn.completed","usage":{"input_tokens":24665,"output_tokens":143}}`
	answer, thread, ok := parseCodexJSONL(stream)
	if !ok || answer != "The clamp test asserts the wrong bound." || thread != "01a0c540-e202-74a3-9439-8ec094855a8a" {
		t.Errorf("parse = %q %q %t", answer, thread, ok)
	}

	tail := "ted\":2}}\n{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"only the tail survived\"}}"
	answer, thread, ok = parseCodexJSONL(tail)
	if !ok || answer != "only the tail survived" || thread != "" {
		t.Errorf("truncated parse = %q %q %t", answer, thread, ok)
	}

	if _, _, ok := parseCodexJSONL("Files in the directory:\n- README.md\n"); ok {
		t.Error("plain text parsed as JSONL")
	}
}

// TestCodexSessionSurvivesTheOutputCap: codex streams every command's
// output, so a real investigation's stdout is far past cli.max_output_kb
// and the tail no longer holds the first line. The session id must still
// come back, or every follow-up would silently start cold.
func TestCodexSessionSurvivesTheOutputCap(t *testing.T) {
	bin := fakeBinPath(t)
	cfg := Config{CodexBin: bin, CodexCmd: []string{bin, "{question}"}, MaxOutputBytes: 2 << 10}
	r := newTestRunner(t, cfg, Detection{Codex: true})
	t.Setenv("FAKE_CODEX_JSONL", "1")
	t.Setenv("FAKE_SESSION", "thread-42")
	t.Setenv("FAKE_BIG", "8000") // one noisy command, past the 2 KiB cap

	res, err := r.Run(context.Background(), Query{Backend: Codex, Workspace: t.TempDir(), Question: "why did it fail?"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !res.Capped {
		t.Fatal("the test did not actually exceed the cap")
	}
	if res.SessionID != "thread-42" {
		t.Errorf("session = %q, want it recovered from the kept head", res.SessionID)
	}
	if !strings.Contains(res.Raw, "why did it fail?") {
		t.Errorf("answer = %q, want the agent_message from the kept tail", res.Raw)
	}
}

// TestRunSlotAndTimeout proves a background investigation does not lock
// the orchestrator out of a short lookup in the same repository, and that its
// own timeout is what bounds it.
func TestRunSlotAndTimeout(t *testing.T) {
	bin := fakeBinPath(t)
	cfg := Config{CodexBin: bin, CodexCmd: []string{bin, "{question}"}, Timeout: time.Minute} // only the last query times out, by its own limit
	r := newTestRunner(t, cfg, Detection{Codex: true})
	ws := t.TempDir()

	r.mu.Lock()
	r.busy[ws] = true // a run_cli lookup in flight
	r.mu.Unlock()
	if _, err := r.Run(context.Background(), Query{Backend: Codex, Workspace: ws, Question: "q"}); err != ErrBusy {
		t.Errorf("same slot = %v, want ErrBusy", err)
	}
	if _, err := r.Run(context.Background(), Query{Backend: Codex, Workspace: ws, Question: "q", Slot: "investigation:" + ws}); err != nil {
		t.Errorf("own slot = %v, want it to run anyway", err)
	}

	t.Setenv("FAKE_SLEEP", "1")
	start := time.Now()
	if _, err := r.Run(context.Background(), Query{Backend: Codex, Workspace: t.TempDir(), Question: "q", Slot: "s", Timeout: 80 * time.Millisecond}); err == nil || !strings.Contains(err.Error(), "80ms") {
		t.Errorf("timeout = %v, want the query's own", err)
	}
	if d := time.Since(start); d > 900*time.Millisecond {
		t.Errorf("the query's timeout did not apply (took %s)", d)
	}
}

// TestCodexFailureReportsTheRealError: a failed codex investigation was
// reported as only codex's stderr notice "Reading additional input from
// stdin...", because the reason is in the JSON events on stdout. The fixture
// is a recorded failed stream: a recovered retry notice, then the sign-in
// failure as "error" and "turn.failed" events.
func TestCodexFailureReportsTheRealError(t *testing.T) {
	stream, err := os.ReadFile(filepath.Join("testdata", "codex-failed.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "Your access token could not be refreshed because your refresh token was already used. Please log out and sign in again. (HTTP 401)"
	// The fixture ends with a later "error" event; the failed turn still wins.
	if got := parseCodexError(string(stream)); got != want {
		t.Errorf("parseCodexError = %q, want %q", got, want)
	}
	long := `{"type":"error","message":"line one\n\n  line two ` + strings.Repeat("x", 400) + `"}`
	if got := parseCodexError(long); strings.ContainsAny(got, "\n") || len([]rune(got)) > 301 || !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, "line one line two xx") {
		t.Errorf("long message = %q", got)
	}
	if got := parseCodexError(`{"type":"error","message":"stream disconnected"}`); got != "stream disconnected" {
		t.Errorf("an error event alone = %q", got)
	}
	if got := parseCodexError(`{"type":"turn.completed"}`); got != "" {
		t.Errorf("no error in the stream = %q", got)
	}

	bin := fakeBinPath(t)
	r := newTestRunner(t, Config{CodexBin: bin, CodexCmd: []string{bin, "{question}"}}, Detection{Codex: true})
	t.Setenv("FAKE_STDERR", "Reading additional input from stdin...")
	t.Setenv("FAKE_STDOUT", string(stream))

	t.Setenv("FAKE_EXIT", "1")
	_, err = r.RunBackend(context.Background(), Codex, t.TempDir(), "why")
	if err == nil || err.Error() != "cli: codex: exit 1: "+want {
		t.Errorf("exit 1: %v", err)
	}

	// Exit 0 with no answer and a failed turn is an error with its reason,
	// not "empty output".
	t.Setenv("FAKE_EXIT", "0")
	_, err = r.RunBackend(context.Background(), Codex, t.TempDir(), "why")
	if err == nil || err.Error() != "cli: codex reported an error: "+want {
		t.Errorf("exit 0: %v", err)
	}

	// Only a retry notice and no answer: say there was no answer; the
	// notice is detail, not the reason.
	t.Setenv("FAKE_STDOUT", `{"type":"turn.started"}
{"type":"error","message":"Reconnecting... 2/5 (stream disconnected)"}`)
	_, err = r.RunBackend(context.Background(), Codex, t.TempDir(), "why")
	if err == nil || err.Error() != "cli: codex reported an error: codex gave no answer; its last notice was: Reconnecting... 2/5 (stream disconnected)" {
		t.Errorf("notice only: %v", err)
	}
}
