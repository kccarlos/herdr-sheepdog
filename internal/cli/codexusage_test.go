package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Catches: used taken for left, the old seconds until the reset read as no
// reset or counted from now, another limit shown as the plan's, an old record
// preferred because its folder is newer, an API key's empty limits passed over
// for an older plan's, words that only look like a record, and a number or a
// session's words in the log.
func TestCodexUsageIsReadFromTheNewestRecord(t *testing.T) {
	home, log := t.TempDir(), &recLog{}
	t.Setenv("CODEX_HOME", home)
	r := newTestRunner(t, Config{Log: log}, Detection{})
	at := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	line := func(ago time.Duration, limits string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":%s}}`, at.Add(-ago).Format(time.RFC3339Nano), limits)
	}
	write := func(day string, ago time.Duration, lines ...string) {
		t.Helper()
		p := filepath.Join(home, "sessions", "2026", "12", day, "rollout-"+day+".jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at.Add(-ago)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what string, want ...UsageWindow) {
		t.Helper()
		if got, _ := r.Usage(t.Context(), Codex); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", what, got, want)
		}
	}
	check("no records")

	old := at.Add(-3 * time.Hour)
	write("29", 3*time.Hour, line(3*time.Hour, `{"primary":{"used_percent":12.4,"window_minutes":299,"resets_in_seconds":14400},"secondary":{"used_percent":104,"window_minutes":10079,"resets_in_seconds":90000}}`))
	check("Codex 0.46",
		UsageWindow{Minutes: 300, Left: 88, ResetsAt: old.Add(4 * time.Hour), AsOf: old},
		UsageWindow{Minutes: 10080, Left: 0, ResetsAt: old.Add(25 * time.Hour), AsOf: old})

	resets := at.Add(48 * time.Hour)
	now := fmt.Sprintf(`{"limit_id":"codex","primary":{"used_percent":38.0,"window_minutes":10080,"resets_at":%d},"secondary":null,"plan_type":"plus"}`, resets.Unix())
	write("02", time.Minute, line(2*time.Hour, strings.Replace(now, "38.0", "20.0", 1)), line(time.Minute, now),
		line(time.Minute, strings.NewReplacer(`"codex"`, `"codex_other"`, "38.0", "1.0").Replace(now)),
		`{"timestamp":"2026-12-30T12:00:00Z","type":"event_msg","payload":{"type":"agent_message","message":"SECRET \"token_count\""}}`, `{"timestamp":"2026-12-30T12:0`)
	check("an old session gone on with", UsageWindow{Minutes: 10080, Left: 62, ResetsAt: resets, AsOf: at.Add(-time.Minute)})

	write("30", 0, line(0, `{"limit_id":"codex","primary":null,"secondary":null}`))
	check("an API key since")

	if said := fmt.Sprint(log.events); len(log.events) != 4 || strings.Contains(said, "SECRET") || strings.Contains(said, "62") {
		t.Errorf("logged %s", said)
	}
}
