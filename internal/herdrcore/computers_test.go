package herdrcore_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// startComputers watches one agent here and two on the computer studio.
func startComputers(t *testing.T, debounce, grace time.Duration) (*hctest.Server, <-chan herdr.Transition) {
	t.Helper()
	b, srv := newBackend(t)
	srv.SetMachine("studio", hc.MachineConnected)
	srv.Add(reported("t1", "claude-code", "working"))
	srv.Add(reported("studio/t1", "claude-code", "working"))
	srv.Add(reported("studio/t2", "claude-code", "working"))
	w := herdr.NewWatcher(b, herdr.WatcherConfig{Debounce: debounce, SnapshotInterval: 20 * time.Millisecond, LostGrace: grace}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	for range 3 {
		if tr := receive(t, w.Transitions()); tr.To != herdr.StateWorking {
			t.Fatalf("first transitions = %+v", tr)
		}
	}
	awaitSubscribers(t, srv, 4)
	return srv, w.Transitions()
}

// moreLists waits until the watcher has read n whole snapshots from now.
func moreLists(t *testing.T, srv *hctest.Server, n int) {
	t.Helper()
	want := countRequests(srv, "terminal.list") + n + 1
	for deadline := time.Now().Add(3 * time.Second); countRequests(srv, "terminal.list") < want; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the watcher stopped reading snapshots")
		}
	}
}

// A lost connection was taken for closed panes: every agent there "has gone
// away" and its question was dropped (trial 2026-12-21). A pane that closed
// meanwhile is still reported, before the computer's return.
func TestLostComputerIsReportedOnceAndItsPanesStay(t *testing.T) {
	for _, lost := range []string{"unreachable", "connecting", hctest.MachineSilent} {
		t.Run(lost, func(t *testing.T) {
			srv, ch := startComputers(t, 50*time.Millisecond, 30*time.Millisecond)
			srv.SetMachine("studio", lost)
			if tr := receive(t, ch); tr.Computer != "studio" || !tr.Unreachable || tr.PaneID != "" {
				t.Fatalf("after the drop: %+v, want studio unreachable", tr)
			}
			moreLists(t, srv, 4)
			srv.Remove("studio/t2")
			if tr := receive(t, ch); !tr.Closed || tr.PaneID != "studio~t2" {
				t.Fatalf("after t2 closed: %+v", tr)
			}
			srv.SetMachine("studio", hc.MachineConnected)
			if tr := receive(t, ch); tr.Computer != "studio" || tr.Unreachable {
				t.Fatalf("after the return: %+v, want studio back and nothing else", tr)
			}
			srv.SetStatus("studio/t1", &hc.Status{State: "done", App: "claude-code"})
			if tr := receive(t, ch); tr.PaneID != "studio~t1" || tr.From != herdr.StateWorking || tr.To != herdr.StateDone {
				t.Fatalf("t1 afterwards: %+v, want its row kept", tr)
			}
		})
	}
}

// A line that drops for a moment is not news.
func TestShortDropIsSilent(t *testing.T) {
	srv, ch := startComputers(t, 50*time.Millisecond, time.Hour)
	srv.SetMachine("studio", "unreachable")
	moreLists(t, srv, 3)
	srv.SetMachine("studio", hc.MachineConnected)
	moreLists(t, srv, 3)
	select {
	case tr := <-ch:
		t.Fatalf("a short drop was reported: %+v", tr)
	default:
	}
}

// A question that had not settled when the line dropped is asked once the
// computer is back, not while nobody can read it.
func TestUnsettledBlockWaitsForTheComputer(t *testing.T) {
	srv, ch := startComputers(t, 500*time.Millisecond, 30*time.Millisecond)
	srv.SetStatus("studio/t1", &hc.Status{State: "blocked", App: "claude-code"})
	srv.SetMachine("studio", "unreachable")
	if tr := receive(t, ch); tr.Computer != "studio" || !tr.Unreachable {
		t.Fatalf("after the drop: %+v, want only the computer", tr)
	}
	srv.SetMachine("studio", hc.MachineConnected)
	if tr := receive(t, ch); tr.Computer != "studio" || tr.Unreachable {
		t.Fatalf("after the return: %+v", tr)
	}
	if tr := receive(t, ch); tr.PaneID != "studio~t1" || tr.To != herdr.StateBlocked {
		t.Fatalf("after the return: %+v, want the question", tr)
	}
}

// The last agent of a computer that answers has really closed.
func TestLastPaneOfAReachableComputerCloses(t *testing.T) {
	b, srv := newBackend(t)
	srv.SetMachine("studio", hc.MachineConnected)
	snap, err := b.Snapshot(testContext(t))
	if err != nil || len(snap.Unreachable) != 0 {
		t.Fatalf("a computer without agents: unreachable %v, %v", snap.Unreachable, err)
	}
	srv.SetMachine("studio", hctest.MachineSilent)
	if snap, err = b.Snapshot(testContext(t)); err != nil || len(snap.Unreachable) != 1 {
		t.Fatalf("a computer that does not answer: unreachable %v, %v", snap.Unreachable, err)
	}
}

// A computer that was only too late for the list keeps its agents: without
// the second list they counted as closed.
func TestLateComputerKeepsItsPanes(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(reported("studio/t1", "claude-code", "working"))
	srv.SetMachine("studio", hctest.MachineLate)
	snap, err := b.Snapshot(testContext(t))
	if err != nil || len(snap.Unreachable) != 0 || len(snap.Agents) != 1 {
		t.Fatalf("agents %+v, unreachable %v, %v; want studio's agent", snap.Agents, snap.Unreachable, err)
	}
}

// A line lost during the call may have carried it, so it must not become
// "I can't reach studio, so nothing was sent".
func TestLineLostDuringTheCallIsNotARefusal(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(reported("studio/t1", "claude-code", "idle"))
	srv.SetMachine("studio", hctest.MachineCut)
	var lost *herdr.UnreachableError
	if err := b.SendKeys(testContext(t), "studio~t1", "1"); err == nil || errors.As(err, &lost) {
		t.Fatalf("SendKeys = %v, want an error that does not say nothing was sent", err)
	}
}

func TestCallsToALostComputerNameIt(t *testing.T) {
	b, srv := newBackend(t)
	srv.Add(reported("studio/t1", "claude-code", "idle"))
	srv.SetMachine("studio", "unreachable")
	ctx := testContext(t)
	_, prompt := b.Prompt(ctx, "studio~t1", "hello")
	_, read := b.Read(ctx, "studio~t1", herdr.SourceVisible, 0)
	for name, err := range map[string]error{"prompt": prompt, "read": read, "keys": b.SendKeys(ctx, "studio~t1", "1"), "interrupt": b.Interrupt(ctx, "studio~t1"), "close": b.ClosePane(ctx, "studio~t1")} {
		var lost *herdr.UnreachableError
		if !errors.As(err, &lost) || err.Error() != "I can't reach studio right now" {
			t.Errorf("%s: %v, want an UnreachableError naming studio", name, err)
		}
	}
}
