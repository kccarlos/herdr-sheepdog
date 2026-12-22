package factory

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// The factory checks an agent reads in factory doctor --json say which
// fixes only the owner can do (a sign-in, starting herdr-core where their
// agents live, as sheepdog doctor says too) and which command does each.
func TestFactoryChecksMarkThePerson(t *testing.T) {
	ctx := context.Background()
	clis := newFakeEnv("claude", "codex", "agy")
	clis.handlers["claude auth"] = func(string, []string, []string) CommandOutput {
		return CommandOutput{Stdout: `{"loggedIn":false}`, Exit: 1}
	}
	clis.handlers["codex login"] = func(string, []string, []string) CommandOutput {
		return CommandOutput{Stdout: "Not logged in\n", Exit: 1}
	}
	clis.handlers["agy models"] = func(string, []string, []string) CommandOutput {
		return CommandOutput{Stderr: "Error: Please sign in\n", Exit: 1}
	}
	got := map[string]onboard.Result{}
	for _, r := range CheckAgentCLIs(ctx, DoctorOptions{TempDir: t.TempDir(), LookPath: clis.lookPath, RunCommand: clis.run, Canary: true}, true) {
		got[r.Name] = r
	}
	got["herdr-core"] = CheckHerdrCore(ctx, DoctorOptions{LookPath: newFakeEnv("hc").lookPath, HCSocket: filepath.Join(t.TempDir(), "dead.sock"), AuthTimeout: 200 * time.Millisecond})
	got["gh push access"] = runStart(t, goodWorkflow, startFake{"viewerPermission": {Exit: 1, Stderr: "Could not resolve"}})["gh push access"]
	got["gh checks read"] = runStart(t, goodWorkflow, startFake{rollupKey: {Exit: 1, Stderr: "gh: Resource not accessible by personal access token"}})["gh checks read"]
	got["gh no push"] = runStart(t, goodWorkflow, startFake{"viewerPermission": out(`{"defaultBranchRef":{"name":"main"},"viewerPermission":"READ"}`)})["gh push access"]
	// The start checks (factory start, the New project form) say the same.
	so := DoctorOptions{TempDir: t.TempDir(), RunCommand: clis.run, AuthTimeout: time.Second}
	got["start claude"] = checkStartCLI(ctx, so, "claude", claudeLoggedIn, "claude", "auth", "status", "--json")
	got["start codex"] = checkStartCLI(ctx, so, "codex", codexLoggedIn, "codex", "login", "status")
	got["start agy"] = checkStartAgy(ctx, so)
	for _, tc := range []struct {
		name, command string
		person        bool
	}{
		{"claude", "claude auth login", true},
		{"codex", "codex login", true},
		{"agy", "agy", true},
		{"gh push access", "gh auth login", true},
		{"herdr-core", "hc server start", true},
		{"start claude", "claude auth login", true},
		{"start codex", "codex login", true},
		{"start agy", "agy", true},
		{"gh checks read", "gh auth login", true},
		{"gh no push", "", false}, // no access: a login does not fix it
	} {
		r := got[tc.name]
		if r.Status == onboard.OK || r.Command != tc.command || r.Person != tc.person {
			t.Errorf("%s = %+v, want command %q person %v", tc.name, r, tc.command, tc.person)
		}
	}
}
