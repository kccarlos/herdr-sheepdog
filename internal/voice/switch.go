package voice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/ctxcap"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// Billing modes a provider reports (GET /api/voice/providers).
const (
	// BillingPerMinute: the provider bills session duration, idle or not.
	BillingPerMinute = "per_minute"
)

// ProviderInfo describes one voice provider for the API and the /debug
// picker. Unavailable providers are listed with the reason.
type ProviderInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Model is the model this provider runs: its remembered choice, else
	// the configured one (in a Provider given to NewSwitcher: the
	// configured one, or the default).
	Model     string `json:"model"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Billing   string `json:"billing,omitempty"`
	// DefaultModel is the model the provider runs when nothing is
	// configured or remembered.
	DefaultModel string `json:"default_model,omitempty"`
	// Models are the models PUT /api/voice/provider accepts for this
	// provider (ModelChoices). Always present on a daemon that accepts a
	// model in that PUT: clients show the picker only when it is.
	Models []ModelChoice `json:"models"`
	// ModelsSource says where Models came from: "builtin" (the built-in
	// list; a live list may replace it), "live" (fetched from the
	// provider within the cache time), "stale" (the last fetched list: the
	// refresh failed, ModelsError says why) or "fixed" (the list cannot be
	// fetched: Vertex AI, or an unavailable provider). The switcher itself
	// reports only "builtin" and "fixed"; the web layer adds the rest.
	ModelsSource string `json:"models_source,omitempty"`
	// ModelsError is why the last fetch of the list failed ("": it did
	// not, or none ran).
	ModelsError string `json:"models_error,omitempty"`
	// ModelsFetchedAt is when the live list was fetched (nil: never).
	ModelsFetchedAt *time.Time `json:"models_fetched_at,omitempty"`
	// MemoryKey is where the provider's chosen model is kept in the state
	// file's session.voice_models: "gemini" (AI Studio), "vertex" or
	// "openai", so a choice made on one backend never applies to another.
	// Empty: not kept.
	MemoryKey string `json:"-"`
	// Builtin are the provider's built-in models (ModelChoices adds the
	// default, the configured and the remembered one).
	Builtin []string `json:"-"`
}

// ModelChoice is one model of a provider's list.
type ModelChoice struct {
	ID      string `json:"id"`
	Default bool   `json:"default,omitempty"`
}

// ModelChoices is a provider's model list: the default first, then the
// current model when it differs, then the others in order, without
// repeats or empty ids. The current and configured models are always in
// it, so the picker always shows what runs.
func ModelChoices(def, current string, others ...string) []ModelChoice {
	out := []ModelChoice{}
	seen := map[string]bool{}
	for i, id := range append([]string{def, current}, others...) {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, ModelChoice{ID: id, Default: i == 0})
	}
	return out
}

// Provider is a ProviderInfo plus the constructor of its Session for a
// model (nil when unavailable).
type Provider struct {
	ProviderInfo
	New func(model string) (Session, error)
	// Check, when set, opens one real session on model, has it say one
	// sentence and closes it (SpeakCheck). nil: models are not checked.
	Check func(ctx context.Context, model string) error
}

// ErrUnknownProvider and ErrUnavailableProvider are SetProvider's
// refusals.
var (
	ErrUnknownProvider     = errors.New("voice: unknown provider")
	ErrUnavailableProvider = errors.New("voice: provider unavailable")
	// ErrUnknownModel: CheckVoice was given a model not in the
	// provider's list.
	ErrUnknownModel = errors.New("voice: unknown model")
	// ErrBusy: a start or a switch is in progress.
	ErrBusy = errors.New("voice: the voice is connecting; try again in a moment")
	// ErrModelCheck: SpeakCheck's session did not speak.
	ErrModelCheck = errors.New("voice: the model failed the voice check")
)

// Switcher is the daemon's one voice.Session: it runs the current
// provider's session behind stable Audio and Events channels, so the
// provider can change at runtime (PUT /api/voice/provider) without the
// consumers noticing. The client's mute and attach state is replayed
// onto a new provider's session.
type Switcher struct {
	log       logging.Logger
	providers []Provider
	// ctxlog, when set, gets a marker at every provider switch (the
	// /debug Context tab).
	ctxlog *ctxcap.VoiceLog

	audio       chan []byte
	audioChunks chan AudioChunk
	events      chan Event

	mu        sync.RWMutex
	ctx       context.Context
	started   bool
	closed    bool
	switching bool
	starting  bool
	current   string
	// models is each provider's model (by id): what New is called with.
	models map[string]string
	// live is each provider's last fetched model list (SetLiveModels).
	live map[string][]string
	// changed gets a token when SetVoice changes the provider or model
	// before Start (Changed).
	changed      chan struct{}
	inner        Session
	innerRetired chan struct{}
	innerEpoch   atomic.Uint64
	muted        bool
	client       bool
	openCheck    OpenCheck
	// billedRetired is the billed duration of retired sessions (a
	// GPT-Live session switched away from).
	billedRetired float64
	fwd           sync.WaitGroup
	retire        sync.WaitGroup
	// emitMu guards sending on events against its close.
	emitMu       sync.RWMutex
	eventsClosed bool
}

// NewSwitcher builds a Switcher starting on initial, which must be one
// of providers. An unavailable initial provider (no key yet: the
// daemon's setup mode) is accepted; Start then reports
// ErrUnavailableProvider, and the stable Audio and Events channels exist
// either way.
func NewSwitcher(providers []Provider, initial string, log logging.Logger) (*Switcher, error) {
	if log == nil {
		log = logging.NopLogger{}
	}
	sw := &Switcher{
		log:         log,
		providers:   providers,
		audio:       make(chan []byte),
		audioChunks: make(chan AudioChunk),
		events:      make(chan Event, 1024),
		models:      map[string]string{},
		changed:     make(chan struct{}, 1),
	}
	for _, p := range providers {
		sw.models[p.ID] = p.Model
	}
	if _, err := sw.lookup(initial); err != nil && !errors.Is(err, ErrUnavailableProvider) {
		return nil, err
	}
	sw.current = initial
	return sw, nil
}

func (sw *Switcher) lookup(id string) (Provider, error) {
	for _, p := range sw.providers {
		if p.ID == id {
			if !p.Available || p.New == nil {
				reason := p.Reason
				if reason == "" {
					reason = "not configured"
				}
				return p, fmt.Errorf("%w: %s (%s)", ErrUnavailableProvider, id, reason)
			}
			return p, nil
		}
	}
	return Provider{}, fmt.Errorf("%w: %q", ErrUnknownProvider, id)
}

// SetContextLog sets the voice context log the switch is marked in.
// Call before Start.
func (sw *Switcher) SetContextLog(l *ctxcap.VoiceLog) { sw.ctxlog = l }

// Providers lists every provider, available or not, each with the model
// it runs now and its model list.
func (sw *Switcher) Providers() []ProviderInfo {
	sw.mu.RLock()
	defer sw.mu.RUnlock()
	out := make([]ProviderInfo, len(sw.providers))
	for i, p := range sw.providers {
		info := p.ProviderInfo
		info.Model = sw.models[p.ID]
		others := append([]string{p.Model}, sw.live[p.ID]...)
		info.Models = ModelChoices(p.DefaultModel, info.Model, append(others, p.Builtin...)...)
		if info.ModelsSource == "" || !info.Available {
			info.ModelsSource = "fixed"
		}
		out[i] = info
	}
	return out
}

// SetLiveModels sets provider id's fetched model list: Providers lists
// it after the default, the running and the configured model and before
// the built-in ones, and CheckVoice accepts its models. nil forgets it.
func (sw *Switcher) SetLiveModels(id string, models []string) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.live == nil {
		sw.live = map[string][]string{}
	}
	sw.live[id] = append([]string(nil), models...)
}

// MemoryKey is provider id's ProviderInfo.MemoryKey ("" when unknown).
func (sw *Switcher) MemoryKey(id string) string {
	for _, p := range sw.providers {
		if p.ID == id {
			return p.MemoryKey
		}
	}
	return ""
}

// CheckVoice reports whether SetVoice(id, model) would be accepted: the
// provider exists and is available (ErrUnknownProvider,
// ErrUnavailableProvider), and model, when not empty, is in its list
// (ErrUnknownModel, naming the choices). It changes nothing.
func (sw *Switcher) CheckVoice(id, model string) error {
	if _, err := sw.lookup(id); err != nil {
		return err
	}
	if model == "" {
		return nil
	}
	var ids []string
	for _, p := range sw.Providers() {
		if p.ID != id {
			continue
		}
		for _, m := range p.Models {
			if m.ID == model {
				return nil
			}
			ids = append(ids, m.ID)
		}
	}
	return fmt.Errorf("%w: %q is not a %s voice model; choose one of: %s", ErrUnknownModel, model, id, strings.Join(ids, ", "))
}

// SpeakCheck checks the model SetVoice(id, model) would run ("": the
// provider's remembered model) with the provider's Check: one real
// session that must say one sentence, so a model that cannot run fails
// before it is saved instead of at the next voice session. It does
// nothing when that SetVoice would change nothing or the provider has no
// Check. A failure wraps ErrModelCheck. It changes nothing; call
// CheckVoice first.
func (sw *Switcher) SpeakCheck(ctx context.Context, id, model string) error {
	sw.mu.RLock()
	p, err := sw.lookup(id)
	if model == "" {
		model = sw.models[id]
	}
	noop := id == sw.current && model == sw.models[sw.current]
	sw.mu.RUnlock()
	if err != nil {
		return err
	}
	if noop || p.Check == nil {
		return nil
	}
	if err := p.Check(ctx, model); err != nil {
		return fmt.Errorf("%w: %s did not say a test sentence: %v", ErrModelCheck, model, err)
	}
	return nil
}

// RememberModel sets provider id's model without switching to it: the
// model its next session starts with (the state file's
// session.voice_models at startup). The model is not checked against
// the list: a remembered model stays what the user chose. Refused for
// the running provider after Start (use SetVoice).
func (sw *Switcher) RememberModel(id, model string) error {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if _, err := sw.lookup(id); errors.Is(err, ErrUnknownProvider) {
		return err
	}
	if model == "" {
		return nil
	}
	if (sw.started || sw.starting || sw.switching) && id == sw.current {
		return fmt.Errorf("voice: %s is running; switch with SetVoice", id)
	}
	sw.models[id] = model
	return nil
}

// Changed gets a token when SetVoice changes the provider or the model
// before Start succeeded, so a daemon waiting to retry a failed start
// can retry at once with the new choice.
func (sw *Switcher) Changed() <-chan struct{} { return sw.changed }

// Provider is the current provider's id.
func (sw *Switcher) Provider() string {
	sw.mu.RLock()
	defer sw.mu.RUnlock()
	return sw.current
}

// Model is the current provider's model.
func (sw *Switcher) Model() string {
	sw.mu.RLock()
	defer sw.mu.RUnlock()
	return sw.models[sw.current]
}

// Start implements Session: it starts the current provider's session.
// A failed Start may be retried (the daemon does, with a backoff, when
// the voice cannot connect: docs/lifecycle "degraded").
func (sw *Switcher) Start(ctx context.Context) error {
	sw.mu.Lock()
	switch {
	case sw.closed:
		sw.mu.Unlock()
		return errors.New("voice: switcher closed")
	case sw.started:
		sw.mu.Unlock()
		return errors.New("voice: Start called twice")
	case sw.starting:
		sw.mu.Unlock()
		return errors.New("voice: a start is already in progress")
	}
	p, err := sw.lookup(sw.current)
	if err != nil {
		sw.mu.Unlock()
		return err
	}
	sw.starting = true
	model := sw.models[sw.current]
	sw.mu.Unlock()

	// Built and started outside the lock: a Gemini Start dials, and a
	// dial that hangs (no network) must not block Provider, Status and
	// the pages that read them while the daemon retries.
	inner, err := p.New(model)
	if err == nil {
		err = inner.Start(ctx)
	}
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.starting = false
	if err != nil {
		return err
	}
	if sw.closed {
		go func() { _ = inner.Close() }()
		return errors.New("voice: switcher closed")
	}
	sw.ctx, sw.started, sw.inner = ctx, true, inner
	// Tell the first session whether a /ws client is attached — at
	// daemon start usually none — exactly as a provider switch does, so
	// a push made before the page connects is held for it instead of
	// spoken to nobody (Gemini's hold is off until told).
	if ca, ok := inner.(interface{ ClientAttached(bool) }); ok {
		ca.ClientAttached(sw.client)
	}
	setOpenCheck(inner, sw.openCheck)
	sw.forwardLocked(inner, 0, nil)
	return nil
}

// SetProvider switches to provider id on its remembered model
// (SetVoice with no model).
func (sw *Switcher) SetProvider(id, via string) error { return sw.SetVoice(id, "", via) }

// SetVoice switches to provider id running model ("": the provider's
// remembered model). Nothing happens when both are already current.
// Before Start it only changes what Start begins with (the state file's
// session.voice_provider and voice_models) and signals Changed. After
// Start the new session is started before the old one is closed (in the
// background, so a graceful close does not hold the caller), the client
// state is replayed onto it, and the old session's final "closed" status
// is not forwarded; a model change on the same provider takes this same
// path. If the new session fails to start, the old one keeps running and
// nothing changes. The model is not checked against the provider's list
// (CheckVoice does). Logs voice.provider_changed.
func (sw *Switcher) SetVoice(id, model, via string) error {
	sw.mu.Lock()
	if sw.closed {
		sw.mu.Unlock()
		return errors.New("voice: switcher closed")
	}
	// A bad id is the caller's mistake whatever else is running, so it
	// is checked before the busy check (the web layer maps it to a 400).
	p, err := sw.lookup(id)
	if err != nil {
		sw.mu.Unlock()
		return err
	}
	if sw.switching || sw.starting {
		sw.mu.Unlock()
		return ErrBusy
	}
	if model == "" {
		model = sw.models[id]
	}
	from, fromModel := sw.current, sw.models[sw.current]
	if id == from && model == fromModel {
		sw.mu.Unlock()
		return nil
	}
	changed := map[string]any{"from": from, "to": id, "from_model": fromModel, "model": model, "via": via}
	if !sw.started {
		sw.current = id
		sw.models[id] = model
		sw.mu.Unlock()
		select {
		case sw.changed <- struct{}{}:
		default:
		}
		sw.log.Log("voice", "voice.provider_changed", "", changed)
		return nil
	}
	sw.switching = true
	ctx := sw.ctx
	sw.mu.Unlock()

	// Built and started outside the lock: a Gemini Start dials.
	inner, err := p.New(model)
	if err == nil {
		err = inner.Start(ctx)
	}
	sw.mu.Lock()
	sw.switching = false
	if err != nil {
		sw.mu.Unlock()
		return fmt.Errorf("voice: start %s: %w", id, err)
	}
	if sw.closed {
		sw.mu.Unlock()
		_ = inner.Close()
		return errors.New("voice: switcher closed")
	}
	old := sw.inner
	if sw.innerRetired != nil {
		close(sw.innerRetired)
		sw.innerRetired = nil
	}
	fence := NextAudioEpoch()
	sw.current, sw.inner = id, inner
	sw.models[id] = model
	muted, client, check := sw.muted, sw.client, sw.openCheck
	ready := make(chan struct{})
	sw.forwardLocked(inner, fence, ready)
	if b, ok := inner.(interface{ BumpAudioEpoch() }); ok {
		b.BumpAudioEpoch()
	}
	sw.retire.Add(1)
	sw.mu.Unlock()

	if pa, ok := old.(interface{ PurgeAudio() uint64 }); ok {
		pa.PurgeAudio()
	} else if fa, ok := old.(interface{ FlushAudio() uint64 }); ok {
		fa.FlushAudio()
	}
	inner.SetMuted(muted)
	if ca, ok := inner.(interface{ ClientAttached(bool) }); ok {
		ca.ClientAttached(client)
	}
	if client {
		if ef, ok := inner.(interface{ ExpectFlush() }); ok {
			ef.ExpectFlush()
		}
	}
	setOpenCheck(inner, check)
	sw.log.Log("voice", "voice.provider_changed", "", changed)
	sw.carryRecap(old, inner, from, id)
	sw.carryPushes(old, inner, from, id)
	if id == from {
		sw.ctxlog.Marker("model switch", fmt.Sprintf("Voice model switched from %s to %s (via %s): the new session holds none of the old one's context.", fromModel, model, via), false)
	} else {
		sw.ctxlog.Marker("provider switch", fmt.Sprintf("Voice provider switched from %s to %s (via %s): the new provider holds none of the old one's context.", from, id, via), false)
	}
	sw.emit(EventInterrupted{Epoch: fence}) // drop the old voice's audio (its queued pushes were carried)
	close(ready)
	go func() {
		defer sw.retire.Done()
		_ = old.Close()
		if b, ok := old.(interface{ BilledSeconds() float64 }); ok {
			sw.mu.Lock()
			sw.billedRetired += b.BilledSeconds()
			sw.mu.Unlock()
		}
	}()
	return nil
}

// carryRecap gives the new session the old one's recent conversation
// (its filtered Recap: the user's words, the voice's replies cut to
// what was heard, the spoken pushes), so a provider switch does not
// start the new voice with no idea what was just said. Gemini sends it
// at once as silent context on its live connection; GPT-Live keeps it
// for the history its next billed session opens with. It goes before
// the carried pushes. Logs voice.recap_carried {items, from, to}.
func (sw *Switcher) carryRecap(old, inner Session, from, to string) {
	src, ok := old.(interface{ RecapEntries() []RecapEntry })
	if !ok {
		return
	}
	dst, ok := inner.(interface{ SeedRecap([]RecapEntry) })
	if !ok {
		return
	}
	// The supervisor's current-focus line goes along, ahead of the
	// recap that a Gemini session sends at once (TagFocus).
	if fs, ok := old.(interface{ RecapFocus() string }); ok {
		if fd, ok := inner.(interface{ SeedFocus(string) }); ok {
			if f := fs.RecapFocus(); f != "" {
				fd.SeedFocus(f)
			}
		}
	}
	entries := src.RecapEntries()
	if len(entries) == 0 {
		return
	}
	dst.SeedRecap(entries)
	sw.log.Log("voice", "voice.recap_carried", "", map[string]any{"items": len(entries), "from": from, "to": to})
}

// carryPushes moves the pushes still queued in the retired session onto
// the new one, in order, so a provider switch does not discard lines
// nobody has heard yet (dev/reference/timelines.md C15: the old session's queue
// used to be closed with it, with no event). Each goes through the new
// session's own queue and rules (hold, urgency, arbitration); its queue
// age restarts. Logs voice.push_carried {count}; a line the new session
// refuses is logged voice.push_dropped {reason: provider_switch}. A
// session without DrainPushes carries nothing.
func (sw *Switcher) carryPushes(old, inner Session, from, to string) {
	d, ok := old.(interface{ DrainPushes() []QueuedPush })
	if !ok {
		return
	}
	queued := d.DrainPushes()
	if len(queued) == 0 {
		return
	}
	carried := 0
	for _, q := range queued {
		var err error
		if tp, ok := inner.(interface {
			PushTagged(string, Urgency, map[string]any) error
		}); ok {
			err = tp.PushTagged(q.Text, q.Urgency, q.Tags)
		} else {
			err = inner.Push(q.Text, q.Urgency)
		}
		if err != nil {
			p := map[string]any{"text": q.Text, "urgency": q.Urgency.String(), "reason": "provider_switch", "error": err.Error(), "from": from, "to": to}
			for k, v := range q.Tags {
				p[k] = v
			}
			sw.log.Log("voice", "voice.push_dropped", "", p)
			continue
		}
		carried++
	}
	sw.log.Log("voice", "voice.push_carried", "", map[string]any{"count": carried, "from": from, "to": to})
}

// forwardLocked pumps inner's audio and events onto the switcher's while
// inner is the current session. When ready is non-nil, forwarding waits
// until ready closes (after SetProvider has flushed the retired session and
// emitted its EventInterrupted barrier).
func (sw *Switcher) forwardLocked(inner Session, fence uint64, ready <-chan struct{}) {
	ctx := sw.ctx
	retired := make(chan struct{})
	sw.innerRetired = retired
	floor := NextAudioEpoch()
	sw.innerEpoch.Store(floor)
	var fenceOnly []uint64
	if fence != 0 {
		fenceOnly = []uint64{fence}
	}
	waitReady := func() bool {
		if ready == nil {
			return true
		}
		select {
		case <-ready:
			return true
		case <-retired:
			return false
		case <-ctx.Done():
			return false
		}
	}
	stampFence := func(flushes []uint64) []uint64 {
		if fence == 0 {
			return flushes
		}
		if len(flushes) == 0 {
			return fenceOnly
		}
		for _, ep := range flushes {
			if ep == fence {
				return flushes
			}
		}
		out := make([]uint64, 0, len(flushes)+1)
		inserted := false
		for _, ep := range flushes {
			if !inserted && ep > fence {
				out = append(out, fence)
				inserted = true
			}
			out = append(out, ep)
		}
		if !inserted {
			out = append(out, fence)
		}
		return out
	}
	sw.fwd.Add(2)
	go func() {
		defer sw.fwd.Done()
		if !waitReady() {
			return
		}
		send := func(chunk AudioChunk) {
			if !sw.isCurrent(inner) {
				return
			}
			// Lift chunks queued during Start before BumpAudioEpoch above fence while staying <= inner's bumped epoch.
			if fence != 0 && chunk.Epoch <= fence {
				chunk.Epoch = floor
			}
			chunk.FlushedEpochs = stampFence(chunk.FlushedEpochs)
			select {
			case sw.audio <- chunk.Data:
			case sw.audioChunks <- chunk:
			case <-retired:
			case <-ctx.Done():
			}
		}
		if ac, ok := inner.(interface{ AudioChunks() <-chan AudioChunk }); ok {
			for chunk := range ac.AudioChunks() {
				send(chunk)
			}
			return
		}
		for data := range inner.Audio() {
			send(AudioChunk{Data: data, Epoch: sw.innerEpoch.Load()})
		}
	}()
	go func() {
		defer sw.fwd.Done()
		if !waitReady() {
			return
		}
		for ev := range inner.Events() {
			if !sw.isCurrent(inner) {
				continue // a retired session's goodbyes
			}
			sw.emit(ev)
		}
	}()
}

func (sw *Switcher) isCurrent(s Session) bool {
	sw.mu.RLock()
	defer sw.mu.RUnlock()
	return sw.inner == s
}

func (sw *Switcher) emit(ev Event) {
	sw.emitMu.RLock()
	defer sw.emitMu.RUnlock()
	if sw.eventsClosed {
		return
	}
	select {
	case sw.events <- ev:
	default:
		sw.log.Log("voice", "voice.event_dropped", "", map[string]any{"event": fmt.Sprintf("%T", ev)})
	}
}

// Report emits ev on Events as if the current session had: the daemon
// tells the pages and the supervisor why the voice is not connected
// while no session runs (setup mode, a failed connect being retried).
func (sw *Switcher) Report(ev Event) {
	sw.mu.RLock()
	closed := sw.closed
	sw.mu.RUnlock()
	if !closed {
		sw.emit(ev)
	}
}

// Close implements Session. Audio and Events are closed whether or not
// a session was ever started, so their consumers end.
func (sw *Switcher) Close() error {
	sw.mu.Lock()
	if sw.closed {
		sw.mu.Unlock()
		return nil
	}
	if !sw.started {
		sw.closed = true
		close(sw.audio)
		close(sw.audioChunks)
		sw.closeEvents()
		sw.mu.Unlock()
		return nil
	}
	sw.closed = true
	if sw.innerRetired != nil {
		close(sw.innerRetired)
		sw.innerRetired = nil
	}
	inner := sw.inner
	sw.mu.Unlock()
	err := inner.Close()
	sw.retire.Wait()
	sw.fwd.Wait()
	close(sw.audio)
	close(sw.audioChunks)
	sw.closeEvents()
	return err
}

func (sw *Switcher) closeEvents() {
	sw.emitMu.Lock()
	sw.eventsClosed = true
	close(sw.events)
	sw.emitMu.Unlock()
}

func (sw *Switcher) cur() Session {
	sw.mu.RLock()
	defer sw.mu.RUnlock()
	return sw.inner
}

// ErrNotStarted is returned by the forwarding methods before Start: there is
// no voice yet (none is chosen, or its key is missing).
var ErrNotStarted = errors.New("voice: not started")

// SendAudio implements Session.
func (sw *Switcher) SendAudio(pcm16 []byte) error {
	if s := sw.cur(); s != nil {
		return s.SendAudio(pcm16)
	}
	return ErrNotStarted
}

// SendText implements Session.
func (sw *Switcher) SendText(text string) error {
	if s := sw.cur(); s != nil {
		return s.SendText(text)
	}
	return ErrNotStarted
}

// Push implements Session.
func (sw *Switcher) Push(text string, u Urgency) error {
	if s := sw.cur(); s != nil {
		return s.Push(text, u)
	}
	return ErrNotStarted
}

// PushTagged forwards a tagged push (supervisor.TagPusher) when the
// current session takes tags.
func (sw *Switcher) PushTagged(text string, u Urgency, tags map[string]any) error {
	s := sw.cur()
	if s == nil {
		return ErrNotStarted
	}
	if tp, ok := s.(interface {
		PushTagged(string, Urgency, map[string]any) error
	}); ok && len(tags) > 0 {
		return tp.PushTagged(text, u, tags)
	}
	return s.Push(text, u)
}

// DrainPushes empties the push queue of the current session and returns what was
// in it: after a call the front desk says none of it (internal/voicecall).
func (sw *Switcher) DrainPushes() []QueuedPush {
	if d, ok := sw.cur().(interface{ DrainPushes() []QueuedPush }); ok {
		return d.DrainPushes()
	}
	return nil
}

// Reset drops the current session's conversational memory and starts it
// over fresh, on the same provider ("New conversation",
// dev/reference/roles.md): for Gemini, the resumption handle is dropped and the
// session reconnects with none; for GPT-Live, an open billed session is
// closed (no recap) and reopens later on the next speech or push. A
// no-op before Start, after Close, or when the current provider's
// session does not implement it.
func (sw *Switcher) Reset(reason string) error {
	if s, ok := sw.cur().(interface{ Reset(string) error }); ok {
		return s.Reset(reason)
	}
	return nil
}

// Recycle asks the current provider's session to swap its connection
// for one resumed from its handle (Gemini only; a no-op elsewhere): a
// debugging and bench hook that forces one resume.
func (sw *Switcher) Recycle(reason string) bool {
	if s, ok := sw.cur().(interface{ Recycle(string) }); ok {
		s.Recycle(reason)
		return true
	}
	return false
}

// Speaking implements Session.
func (sw *Switcher) Speaking() bool {
	if s := sw.cur(); s != nil {
		return s.Speaking()
	}
	return false
}

// Audio implements Session.
func (sw *Switcher) Audio() <-chan []byte { return sw.audio }

// AudioChunks yields outbound audio frames paired with their flush epoch.
func (sw *Switcher) AudioChunks() <-chan AudioChunk { return sw.audioChunks }

// FlushAudio purges any queued outbound audio in the current session and
// returns the flushed epoch so the caller can drop racing pre-flush frames.
func (sw *Switcher) FlushAudio() uint64 {
	cur := sw.cur()
	if fa, ok := cur.(interface{ FlushAudio() uint64 }); ok {
		return fa.FlushAudio()
	}
	old := sw.innerEpoch.Swap(NextAudioEpoch())
	if old == 0 {
		return NextAudioEpoch()
	}
	return old
}

// Events implements Session.
func (sw *Switcher) Events() <-chan Event { return sw.events }

// SetMuted implements Session (remembered for the next provider).
func (sw *Switcher) SetMuted(muted bool) {
	sw.mu.Lock()
	sw.muted = muted
	s := sw.inner
	sw.mu.Unlock()
	if s != nil {
		s.SetMuted(muted)
	}
}

// ClientAttached tells the session whether a /ws client is attached
// (remembered for the next provider).
func (sw *Switcher) ClientAttached(attached bool) {
	sw.mu.Lock()
	sw.client = attached
	s := sw.inner
	sw.mu.Unlock()
	if ca, ok := s.(interface{ ClientAttached(bool) }); ok {
		ca.ClientAttached(attached)
	}
}

// SetOpenCheck installs the supervisor's OpenCheck on the current
// session and every later one (a provider switch).
func (sw *Switcher) SetOpenCheck(f OpenCheck) {
	sw.mu.Lock()
	sw.openCheck = f
	s := sw.inner
	sw.mu.Unlock()
	setOpenCheck(s, f)
}

// setOpenCheck hands f to s when it takes one.
func setOpenCheck(s Session, f OpenCheck) {
	if oc, ok := s.(interface{ SetOpenCheck(OpenCheck) }); ok && f != nil {
		oc.SetOpenCheck(f)
	}
}

// PushBacklog implements PushBacklogger for the current session (none
// queued when it has no push queue).
func (sw *Switcher) PushBacklog() (n int, oldest time.Time) {
	if pb, ok := sw.cur().(PushBacklogger); ok {
		return pb.PushBacklog()
	}
	return 0, time.Time{}
}

// HasListener reports whether a /ws client is attached now
// (supervisor.Listener): a reply returned as a tool result would be
// spoken to nobody without one.
func (sw *Switcher) HasListener() bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return sw.client
}

// ClientPlayback forwards a /ws client playback report to the current
// session (dev/reference/ws-contract.md "Playback reports").
func (sw *Switcher) ClientPlayback(state string, playedMs int) {
	if p, ok := sw.cur().(interface{ ClientPlayback(string, int) }); ok {
		p.ClientPlayback(state, playedMs)
	}
}

// ClientSpeaking forwards the /ws client's speech detector.
func (sw *Switcher) ClientSpeaking(on bool) {
	if p, ok := sw.cur().(interface{ ClientSpeaking(bool) }); ok {
		p.ClientSpeaking(on)
	}
}

// LastPlayback is the current session's last client playback report.
func (sw *Switcher) LastPlayback() PlaybackReport {
	if p, ok := sw.cur().(interface{ LastPlayback() PlaybackReport }); ok {
		return p.LastPlayback()
	}
	return PlaybackReport{}
}

// LastSpeechOnset is when the current session's client speech detector
// last opened (ok false when unknown).
func (sw *Switcher) LastSpeechOnset() (time.Time, bool) {
	if p, ok := sw.cur().(interface{ LastSpeechOnset() (time.Time, bool) }); ok {
		return p.LastSpeechOnset()
	}
	return time.Time{}, false
}

// AudioStreamEnd forwards the client's silence gate closing.
func (sw *Switcher) AudioStreamEnd() {
	if ae, ok := sw.cur().(interface{ AudioStreamEnd() }); ok {
		ae.AudioStreamEnd()
	}
}

// Status reports the current session's status.
func (sw *Switcher) Status() Status {
	sw.mu.RLock()
	closed := sw.closed
	s := sw.inner
	sw.mu.RUnlock()
	if closed {
		return StatusClosed
	}
	if st, ok := s.(interface{ Status() Status }); ok {
		return st.Status()
	}
	return StatusConnecting
}

// BilledSeconds is the per-minute provider duration billed in this run:
// retired sessions plus the current one (0 for Gemini).
func (sw *Switcher) BilledSeconds() float64 {
	sw.mu.RLock()
	t := sw.billedRetired
	s := sw.inner
	sw.mu.RUnlock()
	if b, ok := s.(interface{ BilledSeconds() float64 }); ok {
		t += b.BilledSeconds()
	}
	return t
}

// VoiceStats is merged into web.client.stats: the provider, the billed
// seconds so far and the current session's own stats.
func (sw *Switcher) VoiceStats() map[string]any {
	out := map[string]any{}
	if vs, ok := sw.cur().(interface{ VoiceStats() map[string]any }); ok {
		for k, v := range vs.VoiceStats() {
			out[k] = v
		}
	}
	out["voice_provider"] = sw.Provider()
	out["voice_billed_seconds"] = sw.BilledSeconds()
	return out
}
