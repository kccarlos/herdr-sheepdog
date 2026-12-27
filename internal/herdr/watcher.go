package herdr

import (
	"context"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
)

// Transition is one confirmed agent state change, after dedup and debounce.
type Transition struct {
	PaneID string `json:"pane_id"`
	// From is the previous confirmed state; empty when the pane was just
	// discovered.
	From State     `json:"from,omitempty"`
	To   State     `json:"to"`
	At   time.Time `json:"at"`
	// Agent is the kind label (codex, claude, …); Name the herdr agent name
	// when one was assigned.
	Agent          string `json:"agent,omitempty"`
	Name           string `json:"name,omitempty"`
	WorkspaceID    string `json:"workspace_id,omitempty"`
	WorkspaceLabel string `json:"workspace_label,omitempty"`
	// Closed is set when the pane (or its workspace) went away; To is then
	// StateUnknown and the pane will not be reported again.
	Closed bool `json:"closed,omitempty"`
	// Released is set when the agent went away but its pane stayed as a
	// shell. To is StateUnknown and the pane can host a new agent later.
	Released bool `json:"released,omitempty"`
	// Renamed marks a name-only update: herdr's agent name changed (a
	// rename in herdr's own UI or `herdr agent rename`) while the state
	// did not, so From == To. It reports nothing else: no event of
	// herdr's carries the agent name (pane_updated's PaneInfo has none),
	// so the session.snapshot diff finds it, within SnapshotInterval.
	Renamed bool `json:"renamed,omitempty"`
	// Source is the channel that delivered the triggering event.
	Source string `json:"source,omitempty"`
	// Session is the agent's reported session as last seen in a snapshot
	// (the status events do not carry it), and Cwd the pane's working
	// directory; the supervisor reads the worker's own transcript from
	// them (dev/archive/iteration-2.md WP4). Not logged: a session names a
	// transcript on disk.
	Session *AgentSession     `json:"-"`
	Cwd     string            `json:"-"`
	Labels  map[string]string `json:"labels,omitempty"`
	// Computer marks an update about another computer, not a pane: herdr
	// lost its connection to it (Unreachable) or has it back.
	Computer    string `json:"computer,omitempty"`
	Unreachable bool   `json:"unreachable,omitempty"`
}

// WatcherConfig tunes the Watcher; zero values take the defaults below.
type WatcherConfig struct {
	// Debounce is how long `blocked` must persist before it is emitted
	// (default 3 s). Other states are emitted immediately.
	Debounce time.Duration
	// SnapshotInterval is the period of the session.snapshot diff (default
	// 30 s).
	SnapshotInterval time.Duration
	// DedupWindow is how long a repeated (pane, state) from another channel
	// is considered the same event (default 2 s).
	DedupWindow time.Duration
	// LostGrace is how long another computer must stay unreachable before
	// it is reported (default 10 s); meanwhile snapshots come twice as often.
	LostGrace time.Duration
	// Known seeds the pane set with panes the caller already has rows for
	// (pane id -> last known state), typically the persisted state table.
	// The first snapshot then reports any of them that no longer exist as
	// closed, instead of leaving a stale row behind after a restart, and
	// does not re-emit the ones whose state is unchanged.
	Known map[string]State
	// KnownLabels optionally carries each seeded pane's last persisted terminal
	// labels so restart-time close transitions preserve them.
	KnownLabels map[string]map[string]string
	// OnSnapshot, when set, is given every snapshot Run reads, before the
	// transitions it leads to.
	OnSnapshot func(Snapshot)
}

func (c WatcherConfig) withDefaults() WatcherConfig {
	if c.Debounce == 0 {
		c.Debounce = 3 * time.Second
	}
	if c.SnapshotInterval == 0 {
		c.SnapshotInterval = 30 * time.Second
	}
	if c.DedupWindow == 0 {
		c.DedupWindow = 2 * time.Second
	}
	if c.LostGrace == 0 {
		c.LostGrace = 10 * time.Second
	}
	return c
}

// Watcher turns herdr's raw event streams into deduplicated, debounced
// Transitions (plan §3.1). It discovers panes through the fleet subscription
// and a periodic session.snapshot diff, keeps one status subscription per
// known pane, accepts a second input channel through Inject (POST
// /api/herdr/event), and funnels every channel through the same
// dedup + debounce path. All bookkeeping is owned by the Run goroutine; no
// locks are needed.
type Watcher struct {
	client EventSource
	cfg    WatcherConfig
	log    Logger

	inject chan StatusEvent // Inject()
	status chan paneStatus  // fan-in of per-pane subscriptions
	fired  chan uint64      // debounce timers
	out    chan Transition
	done   chan struct{}

	// beat is the Unix nanoseconds of the last sign of life: a
	// successful snapshot or an event from herdr (LastBeat).
	beat atomic.Int64

	// Owned by Run.
	panes    map[string]*paneState
	wsLabels map[string]string
	seq      uint64
	ticker   *time.Ticker
	lost     map[string]time.Time // unreachable computers, since when
	told     map[string]bool      // the ones reported
}

type paneState struct {
	id, workspace, agent, name string

	// session and cwd are the latest snapshot's agent_session and cwd,
	// carried on every Transition.
	session     *AgentSession
	cwd         string
	labels      map[string]string
	labelsKnown bool

	state State // confirmed state ("" until first emit)

	lastEv   State // dedup: last accepted raw event
	lastEvAt time.Time

	pending *pendingBlock // debounce in flight
	cancel  context.CancelFunc

	// seeded marks a pane from WatcherConfig.Known that has not been seen
	// alive yet (no subscription open).
	seeded bool
	// released is set after the agent left and the row was removed. The
	// pane stays watched for a later agent in the same shell.
	released bool
}

type pendingBlock struct {
	seq    uint64
	at     time.Time
	source string
	timer  *time.Timer
}

type paneStatus struct {
	pane *paneState
	ev   StatusEvent
}

// NewWatcher builds a Watcher over client (a *Client or another backend's
// EventSource). log may be nil.
func NewWatcher(client EventSource, cfg WatcherConfig, log Logger) *Watcher {
	if log == nil {
		log = NopLogger{}
	}
	w := &Watcher{
		client:   client,
		cfg:      cfg.withDefaults(),
		log:      log,
		inject:   make(chan StatusEvent, 64),
		status:   make(chan paneStatus, 64),
		fired:    make(chan uint64, 64),
		out:      make(chan Transition, 64),
		done:     make(chan struct{}),
		panes:    map[string]*paneState{},
		wsLabels: map[string]string{},
		lost:     map[string]time.Time{},
		told:     map[string]bool{},
	}
	w.alive()
	return w
}

// alive records a sign of life (LastBeat).
func (w *Watcher) alive() { w.beat.Store(time.Now().UnixNano()) }

// LastBeat is when the watcher last heard from herdr: its last
// successful session.snapshot (every SnapshotInterval) or socket event.
// The daemon watchdog reads it (internal/observe); a watcher that has not
// heard anything since it was built reports its creation time.
func (w *Watcher) LastBeat() time.Time { return time.Unix(0, w.beat.Load()) }

// Transitions is the output channel; it is closed when Run returns.
func (w *Watcher) Transitions() <-chan Transition { return w.out }

// Inject feeds a status event from another channel (POST
// /api/herdr/event) into the same dedup/debounce path as the socket subscription. It
// stamps At and Source when they are empty. It never blocks once Run has
// returned.
func (w *Watcher) Inject(ev StatusEvent) {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	if ev.Source == "" {
		ev.Source = "inject"
	}
	select {
	case w.inject <- ev:
	case <-w.done:
	}
}

// Run drives the watcher until ctx is cancelled, then closes Transitions().
// The initial snapshot failure is returned unless ctx was cancelled
// meanwhile; later failures are logged and retried on the next tick.
func (w *Watcher) Run(ctx context.Context) error {
	defer close(w.done)
	defer close(w.out)
	// Everything Run starts (subscriptions, debounce timers) hangs off this
	// context so an early error return does not leak goroutines.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	fleet := w.client.SubscribeFleet(ctx)

	// Seed persisted panes without a subscription: refreshSnapshot removes
	// the ones that are gone and ensurePane subscribes the rest on sight.
	for id, st := range w.cfg.Known {
		if _, ok := w.panes[id]; !ok && id != "" {
			w.panes[id] = &paneState{id: id, state: st, labels: maps.Clone(w.cfg.KnownLabels[id]), labelsKnown: true, seeded: true}
		}
	}
	w.ticker = time.NewTicker(w.cfg.SnapshotInterval)
	defer w.ticker.Stop()
	if err := w.refreshSnapshot(ctx); err != nil {
		if ctx.Err() != nil {
			// Stopped while the first snapshot was in flight: a stop,
			// not a failure (the dial or read fails as cancelled).
			return nil
		}
		return err
	}
	w.alive()

	for {
		select {
		case <-ctx.Done():
			for _, p := range w.panes {
				w.dropPane(p)
			}
			return nil
		case ev, ok := <-fleet:
			if !ok {
				fleet = nil
				continue
			}
			w.alive()
			w.handleFleet(ctx, ev)
		case ps := <-w.status:
			w.alive()
			w.handlePaneStatus(ctx, ps)
		case ev := <-w.inject:
			w.handleInject(ctx, ev)
		case seq := <-w.fired:
			w.handleFired(ctx, seq)
		case <-w.client.Resync():
			// A subscription was re-established (after events_lost or a
			// drop): reconcile at once instead of waiting for the ticker.
			if err := w.refreshSnapshot(ctx); err != nil {
				w.log.Log("herdr", "herdr.snapshot_error", "", map[string]any{"error": err.Error()})
			} else {
				w.alive()
			}
		case <-w.ticker.C:
			if err := w.refreshSnapshot(ctx); err != nil {
				w.log.Log("herdr", "herdr.snapshot_error", "", map[string]any{"error": err.Error()})
			} else {
				w.alive()
			}
		}
	}
}

// refreshSnapshot reconciles the known pane set with session.snapshot and
// feeds every agent's current state through the normal path, so anything
// both event channels missed is re-emitted.
func (w *Watcher) refreshSnapshot(ctx context.Context) error {
	snap, err := w.client.Snapshot(ctx)
	if err != nil {
		return err
	}
	if w.cfg.OnSnapshot != nil {
		w.cfg.OnSnapshot(snap)
	}
	at := time.Now()
	for _, ws := range snap.Workspaces {
		w.wsLabels[ws.WorkspaceID] = ws.Label
	}
	seen := map[string]bool{}
	for _, a := range snap.Agents {
		seen[a.PaneID] = true
		known, wasKnown := w.panes[a.PaneID]
		firstSight := !wasKnown || known.seeded
		p := w.ensurePane(ctx, a.PaneID, a.WorkspaceID, a.Agent)
		p.activate()
		// A pane already reported (state set) whose herdr name differs
		// from the one it was reported with. A persisted pane seen for
		// the first time has no name on record here; its row keeps
		// whatever name it had, and the next state change carries the
		// current one.
		renamed := !firstSight && a.Name != "" && a.Name != p.name && p.state != ""
		before := p.state
		if a.Name != "" {
			p.name = a.Name
		}
		if a.Session != nil && a.Session.Value != "" {
			sess := *a.Session
			p.session = &sess
		}
		if a.Cwd != "" {
			p.cwd = a.Cwd
		}
		p.labels, p.labelsKnown = maps.Clone(a.Labels), true
		w.applyEvent(ctx, p, StatusEvent{PaneID: a.PaneID, WorkspaceID: a.WorkspaceID, Agent: a.Agent, State: a.Status, At: at, Source: "snapshot"})
		if renamed && p.state == before {
			// The state did not change (a change would have carried the
			// new name already): the rename alone reaches the daemon
			// now, not at the agent's next state change.
			w.emitRename(ctx, p, at)
		}
	}
	livePanes := map[string]bool{}
	for _, p := range snap.Panes {
		livePanes[p.PaneID] = true
	}
	for id, p := range w.panes {
		if seen[id] {
			continue
		}
		if slices.Contains(snap.Unreachable, hc.Computer(id)) {
			// Not closed. An unsettled block is judged again on its return.
			if p.pending != nil {
				p.pending.timer.Stop()
				p.pending = nil
			}
			p.lastEv = ""
			continue
		}
		if !livePanes[id] {
			w.removePane(ctx, p, at, "snapshot")
			continue
		}
		// Pane still exists but hosts no agent any more. Panes that never
		// reported a state are left alone (their first status event is
		// probably in flight).
		if p.state == "" {
			continue
		}
		w.releasePane(ctx, p, at, "snapshot")
	}
	w.noteComputers(ctx, snap.Unreachable, at)
	return nil
}

// noteComputers reports each computer that stays unreachable once, and its
// return after the changes its agents came back with.
func (w *Watcher) noteComputers(ctx context.Context, unreachable []string, at time.Time) {
	report := func(name string, lost bool) {
		t := Transition{At: at, Source: "snapshot", Computer: name, Unreachable: lost}
		w.log.Log("herdr", "herdr.transition", "", t)
		select {
		case w.out <- t:
		case <-ctx.Done():
		}
	}
	before := len(w.lost)
	for _, name := range unreachable {
		if since, ok := w.lost[name]; !ok {
			w.lost[name] = at
		} else if !w.told[name] && at.Sub(since) >= w.cfg.LostGrace {
			w.told[name] = true
			report(name, true)
		}
	}
	for name := range w.lost {
		if !slices.Contains(unreachable, name) {
			if w.told[name] {
				report(name, false)
			}
			delete(w.lost, name)
			delete(w.told, name)
		}
	}
	if len(w.lost) > 0 {
		w.ticker.Reset(min(w.cfg.SnapshotInterval, w.cfg.LostGrace/2))
	} else if before > 0 {
		w.ticker.Reset(w.cfg.SnapshotInterval)
	}
}

func (w *Watcher) handleFleet(ctx context.Context, ev FleetEvent) {
	w.log.Log("herdr", "herdr.fleet", ev.PaneID, ev)
	switch ev.Kind {
	case FleetAgentDetected:
		if ev.Released {
			if p, ok := w.panes[ev.PaneID]; ok {
				w.releasePane(ctx, p, ev.At, string(ev.Kind))
			}
			return
		}
		p := w.ensurePane(ctx, ev.PaneID, ev.WorkspaceID, ev.Agent)
		p.agent = ev.Agent
		p.activate()
		// Bootstrap the new pane's state and workspace label right away
		// rather than waiting for the next tick.
		if err := w.refreshSnapshot(ctx); err != nil {
			w.log.Log("herdr", "herdr.snapshot_error", ev.PaneID, map[string]any{"error": err.Error()})
		}
	case FleetPaneClosed, FleetPaneExited:
		if p, ok := w.panes[ev.PaneID]; ok {
			w.removePane(ctx, p, ev.At, string(ev.Kind))
		}
	case FleetWorkspaceClosed:
		for _, p := range w.panes {
			if p.workspace == ev.WorkspaceID {
				w.removePane(ctx, p, ev.At, string(ev.Kind))
			}
		}
		delete(w.wsLabels, ev.WorkspaceID)
	case FleetPaneCreated:
		// No agent yet; pane_agent_detected will follow if one starts.
	}
}

func (w *Watcher) handlePaneStatus(ctx context.Context, ps paneStatus) {
	ev := ps.ev
	if ps.pane == nil || ev.PaneID == "" || !ev.State.Valid() {
		return
	}
	if w.panes[ev.PaneID] != ps.pane {
		return
	}
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	w.applyEvent(ctx, ps.pane, ev)
}

func (w *Watcher) handleInject(ctx context.Context, ev StatusEvent) {
	if ev.PaneID == "" || !ev.State.Valid() {
		return
	}
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	p := w.ensurePane(ctx, ev.PaneID, ev.WorkspaceID, ev.Agent)
	w.applyEvent(ctx, p, ev)
}

// applyEvent is the single dedup + debounce path for every channel.
func (w *Watcher) applyEvent(ctx context.Context, p *paneState, ev StatusEvent) {
	if ev.Agent != "" {
		p.agent = ev.Agent
	}
	if ev.WorkspaceID != "" {
		p.workspace = ev.WorkspaceID
	}
	if !p.labelsKnown {
		return
	}
	if ev.State != StateUnknown {
		p.activate()
	}
	if ev.Source == "snapshot" && ev.State == p.state && p.pending == nil {
		return
	}
	if ev.State == p.lastEv && ev.At.Sub(p.lastEvAt) < w.cfg.DedupWindow {
		w.log.Log("herdr", "herdr.dedup", p.id, map[string]any{"state": ev.State, "source": ev.Source})
		return
	}
	p.lastEv, p.lastEvAt = ev.State, ev.At
	// Every snapshot repeats each live agent's current state. Only log a
	// snapshot when it reports a state change; the rest of this path still
	// runs so pending transitions and dedup behave exactly as before.
	if ev.Source != "snapshot" || ev.State != p.state {
		w.log.Log("herdr", "herdr.state", p.id, map[string]any{
			"state":  ev.State,
			"source": ev.Source,
			"agent":  p.agent,
		})
	}

	if p.pending != nil {
		if ev.State == StateBlocked {
			return // already waiting for this state to settle
		}
		p.pending.timer.Stop()
		w.log.Log("herdr", "herdr.debounce_cancelled", p.id, map[string]any{
			"pending_ms": ev.At.Sub(p.pending.at).Milliseconds(),
			"state":      ev.State,
		})
		p.pending = nil
	}

	if ev.State == StateBlocked && p.state != StateBlocked && w.cfg.Debounce > 0 {
		w.seq++
		seq := w.seq
		p.pending = &pendingBlock{seq: seq, at: ev.At, source: ev.Source}
		p.pending.timer = time.AfterFunc(w.cfg.Debounce, func() {
			select {
			case w.fired <- seq:
			case <-ctx.Done():
			}
		})
		return
	}
	w.emit(ctx, p, ev.State, ev.At, ev.Source, false, false)
}

// activate starts a fresh agent in a pane whose previous row was released.
// Caller owns the Watcher goroutine.
func (p *paneState) activate() {
	if !p.released {
		return
	}
	p.state, p.lastEv, p.lastEvAt = "", "", time.Time{}
	p.name, p.session = "", nil
	p.released = false
}

func (w *Watcher) handleFired(ctx context.Context, seq uint64) {
	for _, p := range w.panes {
		if p.pending != nil && p.pending.seq == seq {
			pb := p.pending
			p.pending = nil
			w.emit(ctx, p, StateBlocked, pb.at, pb.source, false, false)
			return
		}
	}
}

func (w *Watcher) emit(ctx context.Context, p *paneState, to State, at time.Time, source string, closed, released bool) {
	if p.state == to && !closed && !released {
		return
	}
	t := Transition{
		PaneID:         p.id,
		From:           p.state,
		To:             to,
		At:             at,
		Agent:          p.agent,
		Name:           p.name,
		WorkspaceID:    p.workspace,
		WorkspaceLabel: w.wsLabels[p.workspace],
		Closed:         closed,
		Released:       released,
		Source:         source,
		Cwd:            p.cwd,
		Labels:         maps.Clone(p.labels),
	}
	if p.session != nil {
		sess := *p.session
		t.Session = &sess
	}
	p.state = to
	if released {
		p.released = true
	}
	w.log.Log("herdr", "herdr.transition", p.id, t)
	select {
	case w.out <- t:
	case <-ctx.Done():
	}
}

// emitRename reports a name-only update of a pane in its confirmed
// state (Transition.Renamed).
func (w *Watcher) emitRename(ctx context.Context, p *paneState, at time.Time) {
	t := Transition{
		PaneID:         p.id,
		From:           p.state,
		To:             p.state,
		At:             at,
		Agent:          p.agent,
		Name:           p.name,
		WorkspaceID:    p.workspace,
		WorkspaceLabel: w.wsLabels[p.workspace],
		Source:         "snapshot",
		Renamed:        true,
		Cwd:            p.cwd,
		Labels:         maps.Clone(p.labels),
	}
	if p.session != nil {
		sess := *p.session
		t.Session = &sess
	}
	w.log.Log("herdr", "herdr.renamed", p.id, map[string]any{"name": p.name, "state": p.state})
	select {
	case w.out <- t:
	case <-ctx.Done():
	}
}

// ensurePane returns the pane record, creating it and opening its status
// subscription on first sight.
func (w *Watcher) ensurePane(ctx context.Context, id, workspace, agent string) *paneState {
	p, ok := w.panes[id]
	if ok && !p.seeded {
		return p
	}
	subCtx, cancel := context.WithCancel(ctx)
	if ok {
		// A seeded (persisted) pane seen alive for the first time: keep its
		// last known state so an unchanged state is not re-emitted, and
		// open its subscription now.
		p.seeded, p.cancel = false, cancel
		if p.workspace == "" {
			p.workspace = workspace
		}
		if p.agent == "" {
			p.agent = agent
		}
	} else {
		p = &paneState{id: id, workspace: workspace, agent: agent, cancel: cancel}
		w.panes[id] = p
	}
	pane := p
	ch := w.client.Subscribe(subCtx, id)
	go func() {
		for ev := range ch {
			select {
			case w.status <- paneStatus{pane: pane, ev: ev}:
			case <-subCtx.Done():
				return
			}
		}
	}()
	return p
}

// removePane forgets a pane and reports it as closed.
func (w *Watcher) removePane(ctx context.Context, p *paneState, at time.Time, source string) {
	w.dropPane(p)
	delete(w.panes, p.id)
	if p.state != "" {
		w.emit(ctx, p, StateUnknown, at, source, true, false)
	}
}

// releasePane removes the agent row while keeping the pane watched as a
// shell, so a later agent in the same terminal starts fresh.
func (w *Watcher) releasePane(ctx context.Context, p *paneState, at time.Time, source string) {
	if p.state == "" || p.released {
		return
	}
	if p.pending != nil {
		p.pending.timer.Stop()
		p.pending = nil
	}
	p.lastEv, p.lastEvAt = StateUnknown, at
	w.emit(ctx, p, StateUnknown, at, source, false, true)
}

func (w *Watcher) dropPane(p *paneState) {
	if p.pending != nil {
		p.pending.timer.Stop()
		p.pending = nil
	}
	if p.cancel != nil {
		p.cancel()
	}
}
