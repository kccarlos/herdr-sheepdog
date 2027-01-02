package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/style"
)

func plansAt(t *testing.T, now time.Time, windows map[string]string) []planLeft {
	t.Helper()
	var out []planLeft
	for _, kind := range []string{"claude", "codex", "agy"} {
		p := planLeft{Kind: kind, Name: programNames[kind], State: windows[kind], Limits: []limitLeft{}}
		if strings.HasPrefix(p.State, "[") {
			var w []planWindow
			if err := json.Unmarshal([]byte(p.State), &w); err != nil {
				t.Fatal(err)
			}
			p.State, p.Limits = "read", limitsOf(w, now)
			for i := range p.Limits { // the test's clock is UTC
				for _, at := range []*time.Time{p.Limits[i].FullAgain, p.Limits[i].AsOf} {
					if at != nil {
						*at = at.UTC()
					}
				}
			}
		}
		out = append(out, p)
	}
	return out
}

// Every state of a limit: what is left and never what is used, no number once
// its time has come, old numbers with their time, a length without a name left
// out, and the three programs without numbers.
func TestUsageView(t *testing.T) {
	plans := plansAt(t, agentsNow, map[string]string{
		"claude": `[{"minutes":300,"left":62,"resets_at":"2027-01-01T16:10:00Z"},{"minutes":10080,"left":81,"resets_at":"2027-01-04T09:00:00Z"},{"minutes":10080,"model":"Fable","left":44,"resets_at":"2027-01-04T09:00:00Z"}]`,
		"codex":  `[{"minutes":300,"left":9,"resets_at":"2027-01-01T11:45:00Z","as_of":"2027-01-01T11:20:00Z"},{"minutes":10080,"left":37,"resets_at":"2027-01-03T20:00:00Z","as_of":"2027-01-01T11:20:00Z"},{"minutes":60,"left":5,"resets_at":"2027-01-03T20:00:00Z"}]`,
		"agy":    `[{"minutes":300,"group":"Gemini","left":100},{"minutes":300,"group":"Claude and GPT","left":71,"resets_at":"2027-01-01T15:30:00Z","as_of":"2027-01-01T14:00:00Z"}]`,
	})
	draw := func(v readView) { v.plans(plans, agentsNow) }
	sameText(t, "80", readShown(80, true, draw), `▐•▾•▌ What is left

  Claude Code
     5 hours                   62% left   full again at 16:10
     Week                      81% left   full again Mon 9:00
     Week, Fable               44% left   full again Mon 9:00

  Codex                       as of 11:20
     5 hours                              full again since 11:45, not read yet
     Week                      37% left   full again Sun 20:00

  Antigravity
     5 hours, Gemini          100% left
     5 hours, Claude and GPT   71% left   full again at 15:30
`)
	for _, line := range strings.Split(readShown(60, true, draw), "\n") {
		if style.Cells(line) > 60 {
			t.Errorf("wider than 60: %q", line)
		}
	}
	plans = plansAt(t, agentsNow, map[string]string{
		"claude": `[{"minutes":300,"left":0,"resets_at":"2027-01-01T16:10:00Z"},{"minutes":10080,"left":8,"resets_at":"2027-01-04T09:00:00Z"}]`,
		"codex":  "unknown", "agy": "unknown",
	})
	sameText(t, "little", readShown(80, true, draw), `▐•▾•▌ What is left

  Claude Code
     5 hours  nothing left   until 16:10
     Week          8% left   full again Mon 9:00

  Codex
     Codex does not say what is left.

  Antigravity
     Not known. To see it here, install CodexBar.
`)
	plans = plansAt(t, agentsNow, map[string]string{
		"claude": `[{"minutes":300,"left":0,"resets_at":"2027-01-01T16:10:00Z"},{"minutes":10080,"left":8,"resets_at":"2027-01-04T09:00:00Z"}]`,
		"codex":  `[{"minutes":300,"left":9,"resets_at":"2027-01-01T11:45:00Z","as_of":"2026-12-31T11:20:00Z"}]`, "agy": "failed",
	})
	sameText(t, "44, no UTF-8", readShown(44, false, draw), `[o.o] What is left

  Claude Code
     5 hours
     nothing left until 16:10
     Week
     8% left, full again Mon 9:00

  Codex
     as of Thu 11:20
     5 hours
     full again since 11:45, not read yet

  Antigravity
     Could not read this.
`)
	var b bytes.Buffer
	v := readView{projectsView{o: style.On(&b, 80, true, true), out: &b}}
	v.plans(plans, agentsNow)
	if got := b.String(); !strings.Contains(got, "\x1b[31mnothing left\x1b[0m") || !strings.Contains(got, "\x1b[31m8% left\x1b[0m") || strings.Count(got, "\x1b[31m") != 2 {
		t.Errorf("red is for what is under 10 per cent: %q", got)
	}
}

// Over midnight and into next week the time must still name one moment.
func TestOclock(t *testing.T) {
	late := time.Date(2027, 1, 1, 23, 30, 0, 0, time.UTC) // a Friday
	for in, want := range map[time.Duration]string{
		2 * time.Hour: "1:30", 24*time.Hour - time.Minute: "23:29", 24 * time.Hour: "Sat 23:30", 7*24*time.Hour - time.Minute: "Fri 23:29",
		7 * 24 * time.Hour: "8 Jan", -2 * time.Hour: "21:30", -25 * time.Hour: "Thu 22:30", -200 * time.Hour: "24 Dec",
	} {
		if got := oclock(late.Add(in), late); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
}

// The command against a daemon: the pipe's fixed columns, one program alone,
// --json without a number that is over, and each exit.
func TestUsageCommand(t *testing.T) {
	soon, over := time.Now().Add(2*time.Hour).Truncate(time.Second), time.Now().Add(-time.Hour).Truncate(time.Second)
	var kinds atomic.Value
	kinds.Store(`{"kinds":[{"kind":"claude","name":"Claude Code"},{"kind":"codex","name":"Codex"},{"kind":"agy","name":"Antigravity"}]}`)
	asked := func(kind, answer string) (string, func() string) {
		return "POST /api/usage/" + kind, func() string { return answer }
	}
	routes := map[string]func() string{"GET /api/usage/kinds": func() string { return kinds.Load().(string) }}
	for kind, answer := range map[string]string{
		"claude": `{"windows":[{"minutes":300,"left":62,"resets_at":"` + soon.UTC().Format(time.RFC3339) + `"},{"minutes":10080,"model":"Fable","left":7,"resets_at":"` + over.UTC().Format(time.RFC3339) + `","as_of":"` + over.Add(-time.Hour).UTC().Format(time.RFC3339) + `"}]}`,
		"codex":  `{"windows":[]}`, "agy": `{"windows":[],"failed":true}`,
	} {
		path, f := asked(kind, answer)
		routes[path] = f
	}
	cfg, _, wrote := readDaemon(t, routes)
	at := func(v time.Time) string { return v.Local().Format(time.RFC3339) }
	want := "Claude Code\t5 hours\t62\t" + at(soon) + "\t\n" +
		"Claude Code\tWeek, Fable\t\t" + at(over) + "\t" + at(over.Add(-time.Hour)) + "\n" +
		"Codex\t\t\t\tunknown\nAntigravity\t\t\t\tfailed\n"
	if code, out, errs := runCLI("usage", "--config", cfg); code != 0 || out != want || errs != "" {
		t.Errorf("exit %d %q\n%q, want\n%q", code, errs, out, want)
	}
	if code, out, _ := runCLI("usage", "agy", "--config", cfg); code != 0 || out != "Antigravity\t\t\t\tfailed\n" {
		t.Errorf("one: exit %d %q", code, out)
	}
	if code, out, _ := runCLI("usage", "claude", "--json", "--config", cfg); code != 0 || strings.Contains(out, "7,") || !strings.Contains(out, `"left": null`) || !strings.Contains(out, `"state": "read"`) {
		t.Errorf("--json: exit %d %s", code, out)
	}
	for _, wrong := range []string{"grok", "--watch"} {
		if code, out, _ := runCLI("usage", wrong, "--config", cfg); code != 2 || out != "" {
			t.Errorf("%s: exit %d %q", wrong, code, out)
		}
	}
	for _, w := range wrote() {
		if !strings.HasPrefix(w, "POST /api/usage/") {
			t.Errorf("it wrote: %s", w)
		}
	}
	kinds.Store(`{"kinds":[]}`)
	if code, out, errs := runCLI("usage", "--config", cfg); code != 0 || out != "" || errs != noPlans+"\n" {
		t.Errorf("none: exit %d %q %q", code, out, errs)
	}
	off, _, _ := lifeSetup(t, "")
	if code, _, errs := runCLI("usage", "--config", off); code != 3 || !strings.HasPrefix(errs, "sheepdog is not running, so what is left cannot be read.\n") {
		t.Errorf("not running: exit %d %q", code, errs)
	}
}
