package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func codexBarOutput(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "factory", "testdata", "codexbar", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Catches: the same limit twice (CodexBar says it in two places), used taken
// for left, and a group without the name that CodexBar gives it. Both outputs
// are real: 0.84.0 with two groups, 0.88.3 with one week only.
func TestParseCodexBarAntigravity(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	const both = "Claude and GPT"
	for name, want := range map[string]Quota{
		"antigravity.json": {at("2026-11-22T19:47:32Z"), []QuotaWindow{
			{300, 87, at("2026-11-22T23:11:33Z"), "gemini", "Gemini"}, {10080, 87, at("2026-11-28T08:48:11Z"), "gemini", "Gemini"},
			{300, 100, at("2026-11-23T00:47:32Z"), "3p", both}, {10080, 0, at("2026-11-25T17:34:18Z"), "3p", both},
		}},
		"antigravity-week.json": {at("2027-01-01T17:54:23Z"), []QuotaWindow{{10080, 94, at("2027-01-08T06:47:35Z"), "gemini", "Gemini"}}},
	} {
		if got, ok := ParseCodexBar("antigravity", codexBarOutput(t, name)); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %+v", name, ok, got)
		}
	}
	// A group nobody has seen yet keeps its own name, cleaned, and comes once.
	odd := `[{"provider":"antigravity","rateWindowLabels":{"primary":"Nano\u001b[2J Models"},"usage":{
		"primary":{"usedPercent":10,"windowMinutes":300},
		"extraRateWindows":[{"id":"x","title":"Nano\u001b[2J 5-hour","window":{"usedPercent":10,"windowMinutes":300}}]}}]`
	if got, _ := ParseCodexBar("antigravity", odd); len(got.Windows) != 1 || got.Windows[0].Group != "Nano[2J" || got.Windows[0].Family != "" {
		t.Errorf("an unknown group: %+v", got)
	}
}

// Catches: "not known" for a CodexBar that failed (the page would say to
// install what is there), a failure for one that is missing, a run that hangs,
// and the account or a number in the log or the answer.
func TestUsageAsksCodexBarForAntigravity(t *testing.T) {
	bin, log := t.TempDir(), &recLog{}
	r := newTestRunner(t, Config{Log: log}, Detection{})
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	if got, err := r.Usage(t.Context(), Agy); got != nil || err != nil || len(log.events) != 0 {
		t.Errorf("without CodexBar: %+v %v, logged %+v", got, err, log.events)
	}
	args := filepath.Join(t.TempDir(), "args")
	install := func(script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "codexbar"), []byte("#!/bin/sh\necho \"$*\" > "+args+"\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	out := strings.Replace(codexBarOutput(t, "antigravity-week.json"), `"identity":{`, `"identity":{"accountEmail":"account@example.invalid",`, 1)
	install("cat <<'END'\n" + out + "\nEND\n")
	got, err := r.Usage(t.Context(), Agy)
	want := []UsageWindow{{Minutes: 10080, Group: "Gemini", Left: 94, ResetsAt: time.Date(2027, 1, 8, 6, 47, 35, 0, time.UTC), AsOf: time.Date(2027, 1, 1, 17, 54, 23, 0, time.UTC)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("usage = %+v, %v", got, err)
	}
	if b, _ := os.ReadFile(args); string(b) != "usage --provider antigravity --json\n" {
		t.Errorf("it ran codexbar %s", b)
	}
	for name, script := range map[string]string{
		"exit 1": "cat <<'END'\n" + out + "\nEND\nexit 1\n", "no JSON": "echo sorry\n", "nothing in it": "echo '[]'\n",
	} {
		install(script)
		if got, err := r.Usage(t.Context(), Agy); got != nil || !errors.Is(err, ErrUsage) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	if said, _ := json.Marshal(got); strings.Contains(string(said), "account") {
		t.Errorf("the account left the parser: %s", said)
	}
	runs := log.ofType("cli.usage")
	if len(runs) != 4 {
		t.Errorf("logged %+v", runs)
	}
	for i, ev := range runs {
		p := ev.Payload.(map[string]any)
		delete(p, "dur_ms")
		if p["known"] != (i == 0) || len(p) != 4 {
			t.Errorf("logged %v", p)
		}
	}
}

// Catches: a program listed that is not here, one left out, and a look for
// them that runs one of them.
func TestUsageKindsStartsNothing(t *testing.T) {
	bin, ran := t.TempDir(), filepath.Join(t.TempDir(), "ran")
	t.Setenv("PATH", bin)
	r := newTestRunner(t, Config{}, Detection{Codex: true})
	if got := r.UsageKinds(); !reflect.DeepEqual(got, []Backend{Codex}) {
		t.Errorf("without agy: %v", got)
	}
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\n: > "+ran+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r = newTestRunner(t, Config{}, Detection{Claude: true, Codex: true})
	if got := r.UsageKinds(); !reflect.DeepEqual(got, []Backend{Claude, Codex, Agy}) {
		t.Errorf("all: %v", got)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("it ran agy")
	}
}
