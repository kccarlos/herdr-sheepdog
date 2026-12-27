package app

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr/herdrtest"
)

// A daemon that starts with the shell's switch off learns the phone shells
// from the watcher's snapshot: their agents stay shut, the others open.
func TestPhoneShellsAreKnownAtStart(t *testing.T) {
	cfg := testConfig(t)
	cfg.Web.Shell = false
	srv := herdrtest.New(t)
	if err := os.Symlink(srv.Path, cfg.Herdr.Socket); err != nil {
		t.Fatal(err)
	}
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w9", Label: herdr.PhoneShellWorkspace})
	for pane, ws := range map[string]string{"w9:p1": "w9", "w1:p1": "w1"} {
		srv.SetAgent(herdr.AgentInfo{PaneID: pane, WorkspaceID: ws, Agent: "codex", Status: herdr.StateWorking})
		srv.SetScreen(pane, "marmalade\n")
	}
	a, err := Build(cfg, Options{Voice: VoiceOff, Drain: time.Second, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	}()
	screen := func(pane string) int {
		resp, err := http.Get(a.URL() + "/api/agents/" + url.PathEscape(pane) + "/screen")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	waitFor(t, 5*time.Second, func() bool { return screen("w1:p1") == http.StatusOK }, "the ordinary agent's screen")
	if code := screen("w9:p1"); code != http.StatusForbidden {
		t.Errorf("the shell agent's screen = %d, want 403", code)
	}
}
