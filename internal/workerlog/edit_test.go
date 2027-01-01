package workerlog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Regression: an edit that waits is missed, or one that has run is taken for the
// one on the screen.
func TestWaitingEdits(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "claude", "waiting-edits.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	record := string(b)
	side := `{"type":"assistant","timestamp":"2027-01-01T15:05:36Z","message":{"id":"a1","content":[{"type":"tool_use","id":"s1","name":"Edit","input":{"file_path":"/w/shop/side.ts"}}]}}` + "\n"
	for name, tc := range map[string]struct {
		lines, agent string
		want         string // the ids
		reason       string
	}{
		"three in one message": {lines: record, want: "toolu_01 toolu_02 toolu_03"},
		"the first has run":    {lines: record + answered("toolu_01") + "\n", want: "toolu_02 toolu_03"},
		"a sub-agent's too":    {lines: record + answered("toolu_01") + "\n" + answered("toolu_02") + "\n", agent: side, want: "toolu_03 s1"},
		"a line half written":  {lines: strings.TrimSuffix(record, "\n"), reason: ReasonUnreadable},
		"no transcript":        {reason: ReasonNotFound},
	} {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		if tc.lines != "" {
			if err := os.WriteFile(path, []byte(tc.lines), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if tc.agent != "" {
			dir := filepath.Join(filepath.Dir(path), "s", "subagents")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "agent-1.jsonl"), []byte(tc.agent), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		calls, err := New(Options{}).WaitingEdits(Session{Agent: "claude", Kind: "path", Value: path})
		var ids []string
		for _, c := range calls {
			ids = append(ids, c.ID)
		}
		if strings.Join(ids, " ") != tc.want || (err == nil) != (tc.reason == "") || err != nil && Reason(err) != tc.reason {
			t.Errorf("%s: %v, %v, want %q %q", name, ids, err, tc.want, tc.reason)
		}
		if name != "three in one message" || len(calls) == 0 {
			continue
		}
		var in map[string]any
		if err := json.Unmarshal(calls[0].Input, &in); err != nil || in["old_string"] != "export const limit = 3;" || calls[0].Tool != "Edit" ||
			!calls[0].At.Equal(time.Date(2027, 1, 1, 15, 5, 36, 491e6, time.UTC)) {
			t.Errorf("first call = %+v %v", calls[0], err)
		}
	}
}

// Regression (S6): a pipe in the place of a record holds the daemon for ever.
func TestAPipeIsNoRecord(t *testing.T) {
	dir := t.TempDir()
	path, agents := filepath.Join(dir, "s.jsonl"), filepath.Join(dir, "s", "subagents")
	if err := os.MkdirAll(agents, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, pipe := range []string{filepath.Join(agents, "x.jsonl"), path} {
		_ = os.Remove(pipe)
		if err := syscall.Mkfifo(pipe, 0o600); err != nil {
			t.Fatal(err)
		}
		if pipe != path {
			if err := os.WriteFile(path, []byte(answered("none")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got := make(chan error, 1)
		go func() {
			_, err := New(Options{}).WaitingEdits(Session{Agent: "claude", Kind: "path", Value: path})
			got <- err
		}()
		select {
		case err := <-got:
			if err == nil {
				t.Errorf("%s: nothing was missed", pipe)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the read hangs", pipe)
		}
	}
}

// Regression (C3): what a sub-agent wrote since the last look is not seen.
func TestASubAgentsRecordIsReadAgainWhenItGrows(t *testing.T) {
	dir := t.TempDir()
	path, agents := filepath.Join(dir, "s.jsonl"), filepath.Join(dir, "s", "subagents")
	if err := os.MkdirAll(agents, 0o700); err != nil {
		t.Fatal(err)
	}
	side := `{"type":"assistant","message":{"id":"a1","content":[{"type":"tool_use","id":"s1","name":"Edit","input":{}}]}}` + "\n"
	r, sub := New(Options{}), filepath.Join(agents, "agent-1.jsonl")
	for _, step := range []struct {
		lines string
		want  int
	}{{side, 1}, {side, 1}, {side + answered("s1") + "\n", 0}} {
		for p, lines := range map[string]string{path: answered("none") + "\n", sub: step.lines} {
			if err := os.WriteFile(p, []byte(lines), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if calls, err := r.WaitingEdits(Session{Agent: "claude", Kind: "path", Value: path}); err != nil || len(calls) != step.want {
			t.Errorf("%d calls, %v, want %d", len(calls), err, step.want)
		}
	}
}
