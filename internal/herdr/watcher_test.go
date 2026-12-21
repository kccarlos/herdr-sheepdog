package herdr_test

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr/herdrtest"
)

const (
	debounce = 150 * time.Millisecond
	dedupWin = 100 * time.Millisecond
)

// startWatcher runs a Watcher against srv with fast timings and returns it
// once its fleet subscription and the per-pane subscriptions for the panes
// in the initial snapshot are open.
func startWatcher(t *testing.T, srv *herdrtest.Server, snapshotEvery time.Duration, initialPanes int) (*herdr.Watcher, *recLogger, context.CancelFunc) {
	t.Helper()
	c, log := newClient(t, srv)
	w := herdr.NewWatcher(c, herdr.WatcherConfig{Debounce: debounce, SnapshotInterval: snapshotEvery, DedupWindow: dedupWin}, log)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { errc <- w.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-errc:
			if err != nil {
				t.Errorf("Run returned %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("Run did not return after cancel")
		}
	})
	waitSubs(t, srv, 1+initialPanes)
	return w, log, cancel
}

func recvTransition(t *testing.T, ch <-chan herdr.Transition) herdr.Transition {
	t.Helper()
	select {
	case tr, ok := <-ch:
		if !ok {
			t.Fatal("transitions channel closed")
		}
		return tr
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for transition")
	}
	return herdr.Transition{}
}

func expectNoTransition(t *testing.T, ch <-chan herdr.Transition, d time.Duration) {
	t.Helper()
	select {
	case tr := <-ch:
		t.Fatalf("unexpected transition %+v", tr)
	case <-time.After(d):
	}
}

func expectTransition(t *testing.T, ch <-chan herdr.Transition, from, to herdr.State) herdr.Transition {
	t.Helper()
	tr := recvTransition(t, ch)
	if tr.From != from || tr.To != to {
		t.Fatalf("transition = %s -> %s (%+v), want %s -> %s", tr.From, tr.To, tr, from, to)
	}
	return tr
}

func TestWatcherBootstrapAndImmediateStates(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w5", Label: "sheepdog-recon"})
	srv.SetAgent(codexAgent())
	w, _, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()

	tr := expectTransition(t, ch, "", herdr.StateIdle)
	if tr.PaneID != "w5:p1" || tr.Agent != "codex" || tr.Name != "recon" || tr.WorkspaceLabel != "sheepdog-recon" || tr.Source != "snapshot" {
		t.Errorf("bootstrap transition = %+v", tr)
	}

	srv.EmitStatus("w5:p1", herdr.StateWorking)
	tr = expectTransition(t, ch, herdr.StateIdle, herdr.StateWorking)
	if tr.Source != "socket" || tr.At.IsZero() {
		t.Errorf("working transition = %+v", tr)
	}
	srv.EmitStatus("w5:p1", herdr.StateDone)
	expectTransition(t, ch, herdr.StateWorking, herdr.StateDone)
	// A repeated state beyond the dedup window is not a transition either.
	time.Sleep(dedupWin + 20*time.Millisecond) // sleep-ok: the test is the real dedup window passing; the watcher has no clock hook
	srv.EmitStatus("w5:p1", herdr.StateDone)
	expectNoTransition(t, ch, 2*debounce)
}

func TestWatcherBlockedDebounce(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetAgent(codexAgent())
	w, log, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)

	srv.EmitStatus("w5:p1", herdr.StateWorking)
	expectTransition(t, ch, herdr.StateIdle, herdr.StateWorking)

	// Flap: blocked for less than the debounce, then working again.
	srv.EmitStatus("w5:p1", herdr.StateBlocked)
	time.Sleep(debounce / 3) // sleep-ok: the flap must end inside the real debounce window; the watcher has no clock hook
	srv.EmitStatus("w5:p1", herdr.StateWorking)
	expectNoTransition(t, ch, 3*debounce)
	if log.count("herdr.debounce_cancelled") != 1 {
		t.Errorf("debounce_cancelled entries = %d, want 1", log.count("herdr.debounce_cancelled"))
	}

	// A blocked that persists is emitted exactly once, not before the
	// debounce, stamped with the time herdr first reported it.
	start := time.Now()
	srv.EmitStatus("w5:p1", herdr.StateBlocked)
	tr := expectTransition(t, ch, herdr.StateWorking, herdr.StateBlocked)
	if since := time.Since(start); since < debounce {
		t.Errorf("blocked emitted after %v, before the %v debounce", since, debounce)
	}
	if tr.At.Before(start) || tr.At.After(start.Add(debounce)) {
		t.Errorf("transition At %v not within [start, start+debounce]", tr.At)
	}
	expectNoTransition(t, ch, 2*debounce)

	// Blocked → done (Esc declined) is immediate.
	srv.EmitStatus("w5:p1", herdr.StateDone)
	expectTransition(t, ch, herdr.StateBlocked, herdr.StateDone)
}

func TestWatcherDedupAcrossChannels(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetAgent(codexAgent())
	w, log, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)

	// Same transition on the socket and on the HTTP channel (POST /api/herdr/event).
	srv.EmitStatus("w5:p1", herdr.StateWorking)
	w.Inject(herdr.StatusEvent{PaneID: "w5:p1", WorkspaceID: "w5", Agent: "codex", State: herdr.StateWorking, Source: "http"})
	expectTransition(t, ch, herdr.StateIdle, herdr.StateWorking)
	expectNoTransition(t, ch, debounce)

	srv.EmitStatus("w5:p1", herdr.StateBlocked)
	w.Inject(herdr.StatusEvent{PaneID: "w5:p1", WorkspaceID: "w5", Agent: "codex", State: herdr.StateBlocked, Source: "http"})
	expectTransition(t, ch, herdr.StateWorking, herdr.StateBlocked)
	expectNoTransition(t, ch, 2*debounce)

	if n := log.count("herdr.dedup"); n < 2 {
		t.Errorf("herdr.dedup entries = %d, want >= 2", n)
	}
	// Only the first of each pair became a herdr.state event.
	if n := log.count("herdr.state"); n != 3 { // idle (bootstrap), working, blocked
		t.Errorf("herdr.state entries = %d, want 3", n)
	}
}

func TestWatcherSnapshotDiffReemitsMissedTransition(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetAgent(codexAgent())
	w, _, _ := startWatcher(t, srv, 100*time.Millisecond, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)

	// herdr changes state but neither event channel delivers it.
	srv.SetStatus("w5:p1", herdr.StateDone)
	tr := expectTransition(t, ch, herdr.StateIdle, herdr.StateDone)
	if tr.Source != "snapshot" {
		t.Errorf("source = %q, want snapshot", tr.Source)
	}

	// A missed blocked still goes through the debounce.
	start := time.Now()
	srv.SetStatus("w5:p1", herdr.StateBlocked)
	expectTransition(t, ch, herdr.StateDone, herdr.StateBlocked)
	if since := time.Since(start); since < debounce {
		t.Errorf("snapshot-sourced blocked emitted after %v, before the debounce", since)
	}

	// Agent exits without any event: the pane is still there, so the row is
	// released rather than closed.
	srv.RemoveAgent("w5:p1")
	tr = expectTransition(t, ch, herdr.StateBlocked, herdr.StateUnknown)
	if !tr.Released || tr.Closed {
		t.Errorf("pane with a shell left should be Released, not Closed: %+v", tr)
	}
	// And when the pane itself vanishes, it is reported closed.
	srv.RemovePane("w5:p1")
	tr = expectTransition(t, ch, herdr.StateUnknown, herdr.StateUnknown)
	if !tr.Closed {
		t.Errorf("vanished pane should be Closed: %+v", tr)
	}
}

func TestWatcherReconnectsAfterServerDropsSubscriptions(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetAgent(codexAgent())
	w, log, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)

	srv.CloseSubscriptions()
	waitSubs(t, srv, 2) // fleet + one pane, both back

	srv.EmitStatus("w5:p1", herdr.StateWorking)
	expectTransition(t, ch, herdr.StateIdle, herdr.StateWorking)
	if log.count("herdr.reconnect") < 2 {
		t.Errorf("herdr.reconnect entries = %d, want >= 2 (fleet + pane)", log.count("herdr.reconnect"))
	}
}

// events_lost ends the subscription: it is logged distinctly, and the
// snapshot is re-read on reconnect without waiting for the ticker (an hour
// here), so a transition missed in the gap is not lost.
func TestWatcherEventsLostResyncsAtOnce(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetAgent(codexAgent())
	w, log, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)

	srv.EmitEventsLost()
	srv.SetStatus("w5:p1", herdr.StateDone) // changed while the subscription was down
	tr := expectTransition(t, ch, herdr.StateIdle, herdr.StateDone)
	if tr.Source != "snapshot" {
		t.Errorf("source = %q, want snapshot", tr.Source)
	}
	if log.count("herdr.events_lost") < 1 {
		t.Errorf("herdr.events_lost entries = %d, want >= 1", log.count("herdr.events_lost"))
	}
}

func TestWatcherFleetDiscoveryAndClose(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w4", Label: "kvoice"})
	srv.SetPane(herdr.PaneInfo{PaneID: "w4:p1", WorkspaceID: "w4"})
	w, _, _ := startWatcher(t, srv, time.Hour, 0)
	ch := w.Transitions()
	expectNoTransition(t, ch, debounce) // a shell without an agent is not tracked

	// New workspace + agent appear, announced by the fleet stream.
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w7", Label: "Auth Service"})
	srv.SetAgent(herdr.AgentInfo{PaneID: "w7:p1", WorkspaceID: "w7", Status: herdr.StateUnknown, Agent: "claude"})
	srv.EmitAgentDetected("w7:p1", "w7", "claude", false, "")
	tr := expectTransition(t, ch, "", herdr.StateUnknown)
	if tr.PaneID != "w7:p1" || tr.Agent != "claude" || tr.WorkspaceLabel != "Auth Service" {
		t.Errorf("discovery transition = %+v", tr)
	}
	waitSubs(t, srv, 2)

	srv.EmitStatus("w7:p1", herdr.StateWorking)
	expectTransition(t, ch, herdr.StateUnknown, herdr.StateWorking)

	// Agent exits: released + unknown, then the workspace is closed.
	srv.EmitAgentDetected("w7:p1", "w7", "claude", true, herdr.StateDone)
	srv.RemoveAgent("w7:p1")
	srv.EmitStatus("w7:p1", herdr.StateUnknown)
	for !tr.Released {
		tr = recvTransition(t, ch)
	}
	if tr.To != herdr.StateUnknown || tr.Closed {
		t.Errorf("released agent transition = %+v, want unknown and not Closed", tr)
	}

	srv.RemovePane("w7:p1")
	srv.EmitWorkspaceClosed("w7")
	tr = expectTransition(t, ch, herdr.StateUnknown, herdr.StateUnknown)
	if !tr.Closed || tr.Source != "workspace_closed" {
		t.Errorf("close transition = %+v", tr)
	}
	waitSubs(t, srv, 1)

	// pane_closed for a second pane.
	srv.SetAgent(herdr.AgentInfo{PaneID: "w4:p2", WorkspaceID: "w4", Status: herdr.StateIdle, Agent: "codex"})
	srv.EmitAgentDetected("w4:p2", "w4", "codex", false, "")
	expectTransition(t, ch, "", herdr.StateIdle)
	srv.RemovePane("w4:p2")
	srv.EmitPaneClosed("w4:p2", "w4")
	tr = expectTransition(t, ch, herdr.StateIdle, herdr.StateUnknown)
	if !tr.Closed || tr.Source != "pane_closed" {
		t.Errorf("pane_closed transition = %+v", tr)
	}
}

func TestWatcherFreshAgentAfterReleaseStartsUnknown(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w5", Label: "shell"})
	srv.SetAgent(herdr.AgentInfo{PaneID: "w5:p1", WorkspaceID: "w5", Status: herdr.StateIdle, Agent: "claude"})
	w, _, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)

	srv.EmitAgentDetected("w5:p1", "w5", "claude", true, herdr.StateDone)
	srv.RemoveAgent("w5:p1")
	srv.EmitStatus("w5:p1", herdr.StateUnknown)
	var tr herdr.Transition
	for !tr.Released {
		tr = recvTransition(t, ch)
	}

	srv.SetAgent(herdr.AgentInfo{PaneID: "w5:p1", WorkspaceID: "w5", Status: herdr.StateUnknown, Agent: "codex"})
	srv.EmitAgentDetected("w5:p1", "w5", "codex", false, "")
	srv.EmitStatus("w5:p1", herdr.StateUnknown)
	tr = expectTransition(t, ch, "", herdr.StateUnknown)
	if tr.Agent != "codex" {
		t.Fatalf("fresh agent transition = %+v", tr)
	}
}

// TestWatcherReplayFixture pushes the verbatim capture through the watcher
// at 20 ms spacing. Every `blocked` is therefore a flap shorter than the
// debounce: no blocked transition may come out, while the working/done/idle
// edges are reported as they happened.
func TestWatcherReplayFixture(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w5", Label: "sheepdog-recon"})
	srv.SetAgent(herdr.AgentInfo{PaneID: "w5:p1", WorkspaceID: "w5", Status: herdr.StateUnknown})
	w, log, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateUnknown)

	n := srv.Replay(t, filepath.Join(fixtureDir, "events-agent-status.jsonl"), 20*time.Millisecond)
	if n != 24 {
		t.Fatalf("replayed %d events, want 24", n)
	}

	var got []herdr.State
	deadline := time.After(3 * debounce)
collect:
	for {
		select {
		case tr := <-ch:
			if tr.To == herdr.StateBlocked {
				t.Errorf("flapping blocked leaked through: %+v", tr)
			}
			if tr.To == herdr.StateUnknown && len(got) > 0 && got[len(got)-1] == herdr.StateUnknown {
				continue // released event and its following status arrived in either order
			}
			got = append(got, tr.To)
		case <-deadline:
			break collect
		}
	}
	// Codex: idle working done working [blocked] working done working
	// [blocked] done working done unknown; Claude: [blocked] idle working
	// [blocked] working done unknown. Dropping the bracketed flaps and
	// collapsing the resulting same-state edges (working→working) gives:
	want := []herdr.State{
		"idle", "working", "done", "working", "done", "working", "done", "working", "done", "unknown", // codex
		"idle", "working", "done", "unknown", // claude
	}
	if len(got) != len(want) {
		t.Fatalf("got %d transitions %v, want %d %v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("transition %d = %s, want %s (all: %v)", i, got[i], want[i], got)
		}
	}
	if log.count("herdr.debounce_cancelled") != 4 {
		t.Errorf("debounce_cancelled = %d, want 4 (one per fixture blocked)", log.count("herdr.debounce_cancelled"))
	}
}

func TestWatcherInjectAfterStopDoesNotBlock(t *testing.T) {
	srv := herdrtest.New(t)
	w, _, cancel := startWatcher(t, srv, time.Hour, 0)
	cancel()
	for range 100 {
		w.Inject(herdr.StatusEvent{PaneID: "w1:p1", State: herdr.StateWorking})
	}
}

// Known (persisted) panes: one that is gone is reported closed by the
// first snapshot; one still alive with an unchanged state is not re-emitted
// but does get its subscription; a changed state is a normal transition.
func TestWatcherKnownPanesReconciledBySnapshot(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w5", Label: "sheepdog-recon"})
	srv.SetAgent(codexAgent()) // w5:p1 idle
	c, log := newClient(t, srv)
	w := herdr.NewWatcher(c, herdr.WatcherConfig{
		Debounce: debounce, SnapshotInterval: time.Hour, DedupWindow: dedupWin,
		Known: map[string]herdr.State{"w5:p1": herdr.StateIdle, "w9:p1": herdr.StateWorking},
	}, log)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = w.Run(ctx) }()
	ch := w.Transitions()

	tr := recvTransition(t, ch)
	if tr.PaneID != "w9:p1" || !tr.Closed || tr.From != herdr.StateWorking || tr.Source != "snapshot" {
		t.Fatalf("stale pane transition = %+v, want w9:p1 closed from working", tr)
	}
	// w5:p1 is unchanged (idle -> idle): no transition, but it is subscribed.
	expectNoTransition(t, ch, 2*debounce)
	waitSubs(t, srv, 2)
	srv.EmitStatus("w5:p1", herdr.StateWorking)
	tr = expectTransition(t, ch, herdr.StateIdle, herdr.StateWorking)
	if tr.Source != "socket" {
		t.Errorf("transition = %+v", tr)
	}
}

// LastBeat moves on every successful snapshot and every socket event
// (the daemon watchdog's herdr probe).
func TestWatcherLastBeat(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w5", Label: "sheepdog-recon"})
	srv.SetAgent(codexAgent())
	w, _, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)
	before := w.LastBeat()
	if before.IsZero() || time.Since(before) > 3*time.Second {
		t.Fatalf("LastBeat after the initial snapshot = %v", before)
	}
	time.Sleep(5 * time.Millisecond) // sleep-ok: LastBeat is compared with After, so the wall clock must have moved
	srv.EmitStatus("w5:p1", herdr.StateWorking)
	expectTransition(t, ch, herdr.StateIdle, herdr.StateWorking)
	if !w.LastBeat().After(before) {
		t.Errorf("LastBeat did not move on a socket event: %v, then %v", before, w.LastBeat())
	}
}

// A rename in herdr's own UI changes no state and no event carries the
// agent name, so the snapshot diff reports it as a name-only transition
// (Renamed, From == To) at once instead of at the agent's next state
// change; an unchanged name reports nothing.
func TestWatcherSnapshotReportsRename(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetAgent(codexAgent())
	w, _, _ := startWatcher(t, srv, 100*time.Millisecond, 1)
	ch := w.Transitions()
	if tr := expectTransition(t, ch, "", herdr.StateIdle); tr.Name != "recon" || tr.Renamed {
		t.Fatalf("first transition = %+v", tr)
	}
	expectNoTransition(t, ch, 300*time.Millisecond)

	a := codexAgent()
	a.Name = "docs"
	srv.SetAgent(a)
	tr := expectTransition(t, ch, herdr.StateIdle, herdr.StateIdle)
	if !tr.Renamed || tr.Name != "docs" || tr.Closed || tr.Source != "snapshot" {
		t.Fatalf("rename transition = %+v", tr)
	}
	expectNoTransition(t, ch, 300*time.Millisecond)

	// A rename that comes with a state change rides on that transition.
	a.Name, a.Status = "docs2", herdr.StateWorking
	srv.SetAgent(a)
	if tr := expectTransition(t, ch, herdr.StateIdle, herdr.StateWorking); tr.Renamed || tr.Name != "docs2" {
		t.Fatalf("state change with rename = %+v", tr)
	}
	expectNoTransition(t, ch, 300*time.Millisecond)
}

type scriptedEventSource struct {
	mu       sync.Mutex
	snapshot func(ctx context.Context) (herdr.Snapshot, error)
	paneCh   chan herdr.StatusEvent
	fleetCh  chan herdr.FleetEvent
	resyncCh chan struct{}
	subs     atomic.Int32
}

func (s *scriptedEventSource) Snapshot(ctx context.Context) (herdr.Snapshot, error) {
	s.mu.Lock()
	fn := s.snapshot
	s.mu.Unlock()
	return fn(ctx)
}

func (s *scriptedEventSource) Subscribe(ctx context.Context, _ string) <-chan herdr.StatusEvent {
	s.subs.Add(1)
	out := make(chan herdr.StatusEvent)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-s.paneCh:
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}

func (s *scriptedEventSource) SubscribeFleet(context.Context) <-chan herdr.FleetEvent {
	return s.fleetCh
}

func (s *scriptedEventSource) Resync() <-chan struct{} {
	return s.resyncCh
}

func TestWatcherBufferedStatusAfterCloseDoesNotResurrectPane(t *testing.T) {
	paneCh := make(chan herdr.StatusEvent)
	src := &scriptedEventSource{
		paneCh:   paneCh,
		fleetCh:  make(chan herdr.FleetEvent),
		resyncCh: make(chan struct{}, 1),
		snapshot: func(context.Context) (herdr.Snapshot, error) {
			return herdr.Snapshot{
				Workspaces: []herdr.WorkspaceInfo{{WorkspaceID: "w5", Label: "auth"}},
				Panes:      []herdr.PaneInfo{{PaneID: "w5:p1", WorkspaceID: "w5"}},
				Agents:     []herdr.AgentInfo{{PaneID: "w5:p1", WorkspaceID: "w5", Agent: "codex", Status: herdr.StateIdle}},
			}, nil
		},
	}

	w := herdr.NewWatcher(src, herdr.WatcherConfig{Debounce: debounce, SnapshotInterval: time.Hour, DedupWindow: dedupWin}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	ch := w.Transitions()
	expectTransition(t, ch, "", herdr.StateIdle)
	if got := src.subs.Load(); got != 1 {
		t.Fatalf("initial pane subscriptions = %d, want 1", got)
	}

	// On resync, while Run is paused inside Snapshot, buffer a status event from
	// the existing per-pane subscription into w.status before removePane runs.
	src.mu.Lock()
	src.snapshot = func(context.Context) (herdr.Snapshot, error) {
		paneCh <- herdr.StatusEvent{PaneID: "w5:p1", WorkspaceID: "w5", Agent: "codex", State: herdr.StateWorking, Source: "socket"}
		paneCh <- herdr.StatusEvent{PaneID: "w5:p1", WorkspaceID: "w5", Agent: "codex", State: herdr.StateDone, Source: "socket"}
		paneCh <- herdr.StatusEvent{PaneID: "w5:p1", WorkspaceID: "w5", Agent: "codex", State: herdr.StateIdle, Source: "socket"}
		return herdr.Snapshot{}, nil
	}
	src.mu.Unlock()
	src.resyncCh <- struct{}{}

	tr := expectTransition(t, ch, herdr.StateIdle, herdr.StateUnknown)
	if !tr.Closed {
		t.Fatalf("expected closed transition, got %+v", tr)
	}

	// Buffered status events from the removed pane must be dropped, never resurrecting it.
	expectNoTransition(t, ch, 150*time.Millisecond)
	if got := src.subs.Load(); got != 1 {
		t.Fatalf("pane subscriptions after close = %d, want 1 (closed pane was re-subscribed)", got)
	}
}

func TestWatcherReusedShellPaneClearsExitedAgentNameAndSession(t *testing.T) {
	srv := herdrtest.New(t)
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w5", Label: "shell"})
	srv.SetPane(herdr.PaneInfo{PaneID: "w5:p1", WorkspaceID: "w5"})
	srv.SetAgent(herdr.AgentInfo{
		PaneID:      "w5:p1",
		WorkspaceID: "w5",
		Status:      herdr.StateIdle,
		Agent:       "claude",
		Name:        "old-claude",
		Session:     &herdr.AgentSession{Kind: "claude", Value: "/tmp/old-claude.jsonl"},
	})
	w, _, _ := startWatcher(t, srv, time.Hour, 1)
	ch := w.Transitions()

	first := expectTransition(t, ch, "", herdr.StateIdle)
	if first.Name != "old-claude" || first.Session == nil || first.Session.Value != "/tmp/old-claude.jsonl" {
		t.Fatalf("initial transition = %+v, session=%+v", first, first.Session)
	}

	// Agent exits to shell (pane stays alive).
	srv.EmitAgentDetected("w5:p1", "w5", "claude", true, herdr.StateDone)
	srv.RemoveAgent("w5:p1")
	var rel herdr.Transition
	for !rel.Released {
		rel = recvTransition(t, ch)
	}

	// A new unnamed, sessionless agent starts in the same shell pane.
	srv.SetAgent(herdr.AgentInfo{
		PaneID:      "w5:p1",
		WorkspaceID: "w5",
		Status:      herdr.StateIdle,
		Agent:       "codex",
	})
	srv.EmitAgentDetected("w5:p1", "w5", "codex", false, "")

	fresh := expectTransition(t, ch, "", herdr.StateIdle)
	if fresh.Agent != "codex" {
		t.Fatalf("fresh agent = %q, want codex", fresh.Agent)
	}
	if fresh.Name != "" {
		t.Errorf("fresh agent inherited exited agent's name %q, want empty", fresh.Name)
	}
	if fresh.Session != nil {
		t.Errorf("fresh agent inherited exited agent's session %+v, want nil", fresh.Session)
	}
}
