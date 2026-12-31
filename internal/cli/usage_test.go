package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const usageReport = `{"type":"system","subtype":"init"}
{"type":"assistant","message":{"content":[{"type":"text","text":"Current session 26% used"}]},"usage_report":{"session":{},"rate_limits":{"limits":[
{"kind":"session","group":"session","percent":26.4,"resets_at":"2026-12-31T14:10:00+00:00","scope":null,"severity":"normal","is_active":true},
{"kind":"weekly_all","percent":4,"resets_at":"2027-01-04T05:00:00+00:00","scope":null},
{"kind":"weekly_scoped","percent":0,"resets_at":"2027-01-04T05:00:00+00:00","scope":{"model":{"display_name":"Fable"},"surface":null}}ODD],"extra_usage":{}}}}
{"type":"result","is_error":false}`

// usageOutput is Claude Code's answer, one JSON object a line, with more rows.
func usageOutput(odd string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(usageReport, "ODD", odd), ",\n", ","), "[\n", "[")
}

// Catches: used taken for left, a week for the session, a model's limit shown
// as everybody's, and one odd row that takes the good ones with it.
func TestClaudeUsageIsReadFromTheReport(t *testing.T) {
	week := time.Date(2027, 1, 4, 5, 0, 0, 0, time.UTC)
	want := []UsageWindow{
		{Minutes: 300, Left: 74, ResetsAt: time.Date(2026, 12, 31, 14, 10, 0, 0, time.UTC)},
		{Minutes: 10080, Left: 96, ResetsAt: week},
		{Minutes: 10080, Model: "Fable", Left: 100, ResetsAt: week},
	}
	at := `"resets_at":"2027-01-04T05:00:00Z"`
	for name, odd := range map[string]string{
		"no odd row":       "",
		"text for percent": `,{"kind":"session","percent":"9%",` + at + `}`,
		"no percent":       `,{"kind":"session",` + at + `}`,
		"over 100":         `,{"kind":"session","percent":101,` + at + `}`,
		"below 0":          `,{"kind":"session","percent":-1,` + at + `}`,
		"no reset":         `,{"kind":"session","percent":9,"resets_at":null}`,
		"a new kind":       `,{"kind":"monthly","percent":9,` + at + `}`,
		"of a surface":     `,{"kind":"weekly_scoped","percent":9,` + at + `,"scope":{"model":{"display_name":"Fable"},"surface":{"display_name":"Web"}}}`,
		"of nothing":       `,{"kind":"weekly_scoped","percent":9,` + at + `,"scope":null}`,
	} {
		got := parseClaudeUsage(usageOutput(odd))
		for i := range got {
			got[i].ResetsAt = got[i].ResetsAt.UTC()
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for _, none := range []string{"", "Not logged in", `{"type":"assistant","message":{}}`, `{"usage_report":{"rate_limits":null}}`, `{"usage_report":{"rate_limits":{"limits":null}}}`} {
		if got := parseClaudeUsage(none); got != nil {
			t.Errorf("%q: %+v", none, got)
		}
	}
}

// Catches: a run in a project's folder or with the user's hooks, a number or
// Claude Code's words in the log, and a failed run taken for an answer.
func TestUsageRunsClaudeAsideAndLogsNoNumber(t *testing.T) {
	bin, log := fakeBinPath(t), &recLog{}
	r := newTestRunner(t, Config{ClaudeBin: bin, Log: log}, Detection{Claude: true})
	if got := r.Usage(t.Context(), Codex); got != nil || len(log.events) != 0 {
		t.Errorf("Codex was asked: %+v", got)
	}
	t.Setenv("FAKE_STDOUT", usageOutput(""))
	if got := r.Usage(t.Context(), Claude); len(got) != 3 {
		t.Errorf("usage = %+v", got)
	}
	t.Setenv("FAKE_EXIT", "1")
	if got := r.Usage(t.Context(), Claude); got != nil {
		t.Errorf("a failed run gave %+v", got)
	}
	runs := log.ofType("cli.usage")
	if len(runs) != 2 {
		t.Fatalf("logged %+v", log.events)
	}
	for i, ev := range runs {
		p := ev.Payload.(map[string]any)
		delete(p, "dur_ms")
		if want := map[string]any{"backend": "claude", "exit": i, "killed": false, "known": i == 0}; !reflect.DeepEqual(p, want) {
			t.Errorf("logged %v, want %v", p, want)
		}
	}

	// What it runs, and where.
	dir := t.TempDir()
	script := filepath.Join(dir, "claude")
	if err := os.WriteFile(script, []byte("#!/bin/sh\npwd -P > \"$OUT\"\nprintf '%s\\n' \"$@\" >> \"$OUT\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	t.Setenv("OUT", out)
	newTestRunner(t, Config{ClaudeBin: script}, Detection{Claude: true}).Usage(t.Context(), Claude)
	ran, _ := os.ReadFile(out)
	cwd, args, _ := strings.Cut(string(ran), "\n")
	if temp, _ := filepath.EvalSymlinks(os.TempDir()); cwd != temp {
		t.Errorf("ran in %q", cwd)
	}
	var settings struct{ DisableAllHooks bool }
	_, last, _ := strings.Cut(args, "--settings\n")
	if err := json.Unmarshal([]byte(last), &settings); err != nil || !settings.DisableAllHooks || !strings.Contains(args, "--setting-sources\nuser\n") || !strings.Contains(args, "--no-session-persistence\n") {
		t.Errorf("ran with %q", args)
	}
}
