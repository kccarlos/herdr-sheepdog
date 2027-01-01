package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/panelsync"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
	"github.com/kccarlos/herdr-sheepdog/internal/update"
)

// shown is what draw prints for a person, on one line, without colours.
func shown(draw func(style.Out)) string {
	var b bytes.Buffer
	draw(style.On(&b, 80, false, true))
	return strings.Join(strings.Fields(b.String()), " ")
}

func runningReport() statusReport {
	at := time.Now().Add(-3 * time.Hour)
	return statusReport{
		Running: true, PID: 4821, StartedAt: &at, StartedBy: "background", Version: "v0.2.0", CLIVersion: "v0.2.0", URL: "http://127.0.0.1:1", Service: "not installed",
		Voice:        statusVoice{Provider: "gemini", Model: "live-1", Source: "daemon"},
		Orchestrator: statusOrchestrator{Enabled: true, Provider: "anthropic", Model: "model-1", Source: "daemon"},
		Herdr:        statusHerdr{Reachable: true, Program: "herdr-tui", Socket: "/s/herdr.sock"},
		Phones:       &statusPhones{PushDevices: 2}, LogFile: "/d/logs/sheepdog.log", DataDir: "/d",
	}
}

// Each problem alone stands before the first ✓, with its text and its way out.
func TestShowStatusProblemsFirst(t *testing.T) {
	for _, tc := range []struct {
		name string
		with func(*statusReport)
		want []string
	}{
		{"voice", func(r *statusReport) { r.Voice.Problem = "the key was refused. Retrying in 5s." }, []string{"but the voice is not connected", "gemini (live-1). NOT connected: the key was refused. Retrying in 5s.", "→ sheepdog doctor --config /c"}},
		{"version", func(r *statusReport) { r.Version = "v0.1.0" }, []string{"v0.1.0 is running, this sheepdog is v0.2.0", "→ sheepdog restart --config /c"}},
		{"herdr", func(r *statusReport) {
			r.Herdr = statusHerdr{Program: "herdr-core", Detail: "no socket", fix: "start the core", command: "hc server start"}
		}, []string{"herdr-core NOT reachable: no socket", "start the core → hc server start"}},
		{"keys gone", func(r *statusReport) { r.Keys = &statusKeys{EnvFile: "/p/.env", Problem: "that file is gone"} }, []string{"NOT FOUND: that file is gone", "restore the file", "→ sheepdog setup"}},
		{"keys elsewhere", func(r *statusReport) { r.Keys = &statusKeys{EnvFile: "/p/.env", Advice: "x"} }, []string{"from /p/.env, not the default env file", "→ copy it to", "chmod 600"}},
		{"update waiting", func(r *statusReport) {
			r.Update = &update.Status{RestartPending: true, RestartTo: "v0.3.0", AutoRestart: true}
		}, []string{"v0.3.0 is installed, but not running yet", "it restarts itself when idle", "→ sheepdog update"}},
		{"panel", func(r *statusReport) {
			r.Panel = &panelsync.State{Installed: true, UpdateAvailable: true, Version: "v0.1.0"}
		}, []string{"herdr-app panel (v0.1.0) is older and panel.auto_update is off", "→ sheepdog setup"}},
		{"keep awake", func(r *statusReport) { r.KeepAwake = &statusKeepAwake{Problem: "no helper"} }, []string{"NOT possible on this computer: no helper", "→ if you do not need it, turn it off"}},
	} {
		r := runningReport()
		tc.with(&r)
		out := shown(func(o style.Out) { showStatus(o, r, " --config /c", time.Now()) })
		problems, _, fine := strings.Cut(out, "✓")
		if !fine {
			t.Errorf("%s: nothing is fine:\n%s", tc.name, out)
		}
		for _, want := range tc.want {
			if !strings.Contains(problems, want) {
				t.Errorf("%s: no %q before the first ✓:\n%s", tc.name, want, out)
			}
		}
	}
}

// "up to date" is said only when a check has found it, and a newer release
// is said with its command.
func TestShowStatusUpdate(t *testing.T) {
	r := runningReport()
	draw := func(o style.Out) { showStatus(o, r, "", time.Now()) }
	r.Update = &update.Status{Current: "v0.2.0"}
	if out := shown(draw); strings.Contains(out, "up to date") {
		t.Errorf("never checked:\n%s", out)
	}
	r.Update.Latest = "v0.2.0"
	if out := shown(draw); !strings.Contains(out, "v0.2.0, up to date") {
		t.Errorf("checked:\n%s", out)
	}
	r.Update = &update.Status{Current: "v0.2.0", Latest: "v0.3.0", Available: true, How: "sheepdog update"}
	if out := shown(draw); strings.Contains(out, "up to date") || !strings.Contains(out, "v0.3.0 is available (you have v0.2.0)") || !strings.HasSuffix(out, "→ sheepdog update") {
		t.Errorf("a newer one:\n%s", out)
	}
}

// Not running, the last error and the crash output say why it stopped.
func TestShowStatusNotRunningSaysWhy(t *testing.T) {
	dir := t.TempDir()
	stdio := daemon.StdioFile(dir)
	if err := os.MkdirAll(filepath.Dir(stdio), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stdio, []byte("panic"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := statusReport{URL: "http://127.0.0.1:1", Service: "not installed", DataDir: dir, LogFile: "/d/sheepdog.log",
		Voice:        statusVoice{Provider: "gemini", Source: "config", Problem: "no credentials", fix: "set a key"},
		Orchestrator: statusOrchestrator{Source: "config", Problem: "no key for it", command: "sheepdog keys set gemini"},
		LastError:    &statusLastError{Time: time.Now(), What: "web.error", Message: "address in use"}}
	out := shown(func(o style.Out) { showStatus(o, r, "", time.Now()) })
	for _, want := range []string{"sheepdog is not running → sheepdog start", "Will not connect: no credentials → set a key", "off, from config: no key for it → sheepdog keys set gemini", "web.error: address in use", "/d/sheepdog.log", stdio} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}
