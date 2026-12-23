package herdrcore_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

func TestSubscribeStatusEvents(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(reported("t1", "claude-code", "idle"))
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()

	ch := b.Subscribe(ctx, "t1")
	awaitSubscribers(t, srv, 1)

	srv.SetStatus("t1", &hc.Status{State: "error", App: "claude-code"})
	ev := receive(t, ch)
	if ev.PaneID != "t1" || ev.Agent != "claude" || ev.State != herdr.StateDone ||
		ev.Source != "socket" || ev.At.IsZero() {
		t.Fatalf("event = %+v", ev)
	}
	srv.SetStatus("t1", &hc.Status{State: "blocked", App: "claude-code"})
	if ev := receive(t, ch); ev.State != herdr.StateBlocked {
		t.Fatalf("event = %+v", ev)
	}

	cancel()
	expectClosed(t, ch)
}

func TestSubscribeStatusEventCarriesTheSpace(t *testing.T) {
	b, srv := newBackend(t)
	agent := reported("t1", "claude-code", "idle")
	agent.Labels = map[string]string{"herdr.space": "s1", "herdr.tab": "a"}
	srv.Add(agent)
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()

	ch := b.Subscribe(ctx, "t1")
	awaitSubscribers(t, srv, 1)
	srv.SetStatus("t1", &hc.Status{State: "working", App: "claude-code"})
	if ev := receive(t, ch); ev.WorkspaceID != "s1" || ev.State != herdr.StateWorking {
		t.Fatalf("event = %+v", ev)
	}
}

func TestSubscribeEndsForMissingTerminals(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(reported("t1", "claude-code", "idle"))
	ctx := testContext(t)

	expectClosed(t, b.Subscribe(ctx, "t99"))
	expectClosed(t, b.Subscribe(ctx, "m/t1"))

	// A terminal that is removed ends its stream too.
	ch := b.Subscribe(ctx, "t1")
	awaitSubscribers(t, srv, 2)
	srv.Remove("t1")
	expectClosed(t, ch)
}

func TestSubscribeReconnectsAndSignalsResync(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(reported("t1", "claude-code", "idle"))
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()

	ch := b.Subscribe(ctx, "t1")
	awaitSubscribers(t, srv, 1)
	srv.DropSubscribers()
	receive(t, b.Resync())
	awaitSubscribers(t, srv, 2)

	srv.SetStatus("t1", &hc.Status{State: "working", App: "claude-code"})
	if ev := receive(t, ch); ev.State != herdr.StateWorking {
		t.Fatalf("event after reconnect = %+v", ev)
	}
}

func TestSubscribeScreenFallback(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(liveTerminal("t1", "codex"))
	srv.SetScreen("t1", "OpenAI Codex\n")
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()

	ch := b.Subscribe(ctx, "t1")
	awaitSubscribers(t, srv, 1)
	expectNone(t, ch, 100*time.Millisecond)

	srv.SetScreen("t1", trustScreen)
	ev := receive(t, ch)
	if ev.State != herdr.StateBlocked || ev.Agent != "codex" {
		t.Fatalf("fallback event = %+v", ev)
	}
	expectNone(t, ch, 100*time.Millisecond) // unchanged screen, no event

	srv.SetScreen("t1", "OpenAI Codex\n")
	if ev := receive(t, ch); ev.State != herdr.StateUnknown {
		t.Fatalf("fallback event = %+v", ev)
	}

	// Once the agent reports, its screen is no longer polled.
	srv.SetStatus("t1", &hc.Status{State: "working", App: "codex"})
	if ev := receive(t, ch); ev.State != herdr.StateWorking {
		t.Fatalf("status event = %+v", ev)
	}
	srv.SetScreen("t1", trustScreen)
	expectNone(t, ch, 150*time.Millisecond)
}

func TestSubscribeScreenFallbackBlockedAtSeed(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(liveTerminal("t1", "codex"))
	srv.SetScreen("t1", trustScreen)
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()

	ch := b.Subscribe(ctx, "t1")
	ev := receive(t, ch)
	if ev.State != herdr.StateBlocked || ev.Agent != "codex" {
		t.Fatalf("initial fallback event = %+v", ev)
	}
	expectNone(t, ch, 100*time.Millisecond)

	srv.SetScreen("t1", "OpenAI Codex\n")
	if ev := receive(t, ch); ev.State != herdr.StateUnknown {
		t.Fatalf("cleared fallback event = %+v", ev)
	}
}

func TestSubscribeFleetEvents(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(liveTerminal("t1", "zsh"))
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()

	ch := b.SubscribeFleet(ctx)
	awaitSubscribers(t, srv, 1)

	// A shell is not an agent; a known program is, as soon as it is created.
	if _, err := hc.NewClient(srv.Path).Run(ctx, hc.RunParams{Argv: []string{"zsh"}}); err != nil {
		t.Fatal(err)
	}
	started, err := hc.NewClient(srv.Path).Run(ctx, hc.RunParams{Argv: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	ev := receive(t, ch)
	if ev.Kind != herdr.FleetAgentDetected || ev.PaneID != started.Address || ev.Agent != "claude" ||
		ev.Pane == nil || ev.Pane.PaneID != started.Address {
		t.Fatalf("created event = %+v", ev)
	}

	// The first status of a shell turns it into a detected agent, once.
	srv.SetStatus("t1", &hc.Status{State: "idle", App: "codex"})
	ev = receive(t, ch)
	if ev.Kind != herdr.FleetAgentDetected || ev.PaneID != "t1" || ev.Agent != "codex" {
		t.Fatalf("status event = %+v", ev)
	}
	srv.SetStatus("t1", &hc.Status{State: "working", App: "codex"})
	expectNone(t, ch, 100*time.Millisecond)

	srv.SetStatus("t1", nil)
	ev = receive(t, ch)
	if ev.Kind != herdr.FleetAgentDetected || ev.PaneID != "t1" || ev.Agent != "codex" || !ev.Released {
		t.Fatalf("released event = %+v", ev)
	}

	srv.Finish("t1", "exited")
	if ev := receive(t, ch); ev.Kind != herdr.FleetPaneExited || ev.PaneID != "t1" {
		t.Fatalf("finished event = %+v", ev)
	}
	srv.Remove("t1")
	if ev := receive(t, ch); ev.Kind != herdr.FleetPaneClosed || ev.PaneID != "t1" {
		t.Fatalf("removed event = %+v", ev)
	}

	srv.Missed()
	receive(t, b.Resync())

	cancel()
	expectClosed(t, ch)
}

func TestSubscribeFleetIncludesRemoteTerminals(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(reported("m/t1", "claude-code", "idle"))
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()

	ch := b.SubscribeFleet(ctx)
	awaitSubscribers(t, srv, 1)
	srv.Finish("m/t1", "exited")
	if ev := receive(t, ch); ev.Kind != herdr.FleetPaneExited || ev.PaneID != "m~t1" {
		t.Fatalf("finished event = %+v, want FleetPaneExited for m~t1", ev)
	}
}

// A numbered list the user sent is not a question of an agent that has not
// reported its state.
func TestScreenFallbackListIsNotBlocked(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(liveTerminal("t1", "codex"))
	srv.SetScreen("t1", "› 1. Fix the login test\n  2. Update the docs\n\n• Done.\n\n› Ask Codex to do anything\n\n  gpt-5.6-luna max")
	info, err := b.GetAgent(testContext(t), "t1")
	if err != nil || info.Status != herdr.StateUnknown {
		t.Fatalf("status = %q, %v, want unknown", info.Status, err)
	}
}

// OpenCode reports nothing to herdr-core: its permission box makes it
// blocked, and it is unknown again once its input is back.
func TestOpenCodePermissionIsBlocked(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(liveTerminal("t1", "opencode"))
	show := func(name string) herdr.State {
		text, err := os.ReadFile(filepath.Join("..", "..", "testdata", "herdr", name))
		if err != nil {
			t.Fatal(err)
		}
		srv.SetScreen("t1", string(text))
		info, err := b.GetAgent(testContext(t), "t1")
		if err != nil {
			t.Fatal(err)
		}
		return info.Status
	}
	if got := show("opencode-permission.screen.txt"); got != herdr.StateBlocked {
		t.Errorf("at its permission box = %q, want blocked", got)
	}
	if got := show("opencode-done.screen.txt"); got != herdr.StateUnknown {
		t.Errorf("at its input = %q, want unknown", got)
	}
}
