package web

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/ctxcap"
	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/inject"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
	"github.com/kccarlos/herdr-sheepdog/prompts"
)

// fakeSession is an in-memory voice.Session.
type fakeSession struct {
	mu          sync.Mutex
	audio       chan []byte
	rawChunks   chan voice.AudioChunk
	outAudio    chan []byte
	audioChunks chan voice.AudioChunk
	flushed     chan struct{}
	closed      chan struct{}
	pumpHold    chan struct{}
	epoch       uint64
	flushes     []uint64
	events      chan voice.Event
	sent        [][]byte
	texts       []string
	pushes      []string
	muted       bool
	status      voice.Status
	ends        int // AudioStreamEnd calls
	speaks      bool
	// attached is the last ClientAttached value.
	attached bool
	// resets records every Reset(reason) call.
	resets []string
	// playback and speaking record ClientPlayback / ClientSpeaking.
	playback []string
	speaking []bool
	// pushTags records the tags of every PushTagged call.
	pushTags []map[string]any
	// pushUrgency records the urgency of every PushTagged call.
	pushUrgency []voice.Urgency
	onSetMuted  func(bool)

	trackPlayback bool
	play          voice.PlaybackTracker
	recap         voice.Recap
	outText       string
}

func newFakeSession() *fakeSession {
	f := &fakeSession{
		audio:       make(chan []byte, 64),
		rawChunks:   make(chan voice.AudioChunk, 64),
		outAudio:    make(chan []byte),
		audioChunks: make(chan voice.AudioChunk),
		flushed:     make(chan struct{}),
		closed:      make(chan struct{}),
		epoch:       voice.NextAudioEpoch(),
		events:      make(chan voice.Event, 64),
		status:      voice.StatusConnected,
	}
	go func() {
		defer close(f.outAudio)
		defer close(f.audioChunks)
		deliver := func(ch voice.AudioChunk) {
			f.mu.Lock()
			fl := f.flushed
			hold := f.pumpHold
			f.mu.Unlock()
			if hold != nil {
				select {
				case <-hold:
				case <-fl:
					return
				case <-f.closed:
					return
				}
			}
			select {
			case f.outAudio <- ch.Data:
			case f.audioChunks <- ch:
			case <-fl:
			case <-f.closed:
			}
		}
		for f.audio != nil || f.rawChunks != nil {
			select {
			case <-f.closed:
				return
			case b, ok := <-f.audio:
				if !ok {
					f.audio = nil
					continue
				}
				ep, fl := f.currentEpochAndFlushes()
				deliver(voice.AudioChunk{Data: b, Epoch: ep, FlushedEpochs: fl})
			case ch, ok := <-f.rawChunks:
				if !ok {
					f.rawChunks = nil
					continue
				}
				deliver(ch)
			}
		}
	}()
	return f
}

func (f *fakeSession) Start(context.Context) error { return nil }
func (f *fakeSession) Close() error {
	f.holdPump(false)
	close(f.closed)
	close(f.audio)
	close(f.rawChunks)
	close(f.events)
	return nil
}
func (f *fakeSession) holdPump(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if on {
		if f.pumpHold == nil {
			f.pumpHold = make(chan struct{})
		}
		return
	}
	if f.pumpHold != nil {
		close(f.pumpHold)
		f.pumpHold = nil
	}
}
func (f *fakeSession) SendAudio(pcm []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, append([]byte(nil), pcm...))
	return nil
}
func (f *fakeSession) SendText(text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texts = append(f.texts, text)
	return nil
}
func (f *fakeSession) Push(text string, _ voice.Urgency) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pushes = append(f.pushes, text)
	return nil
}
func (f *fakeSession) PushTagged(text string, u voice.Urgency, tags map[string]any) error {
	f.mu.Lock()
	f.pushes = append(f.pushes, text)
	f.pushTags = append(f.pushTags, tags)
	f.pushUrgency = append(f.pushUrgency, u)
	interrupt := f.trackPlayback && u == voice.UrgencyInterrupt
	f.mu.Unlock()
	if interrupt {
		ep := f.FlushAudio()
		f.emit(voice.EventInterrupted{Epoch: ep})
	}
	return nil
}
func (f *fakeSession) pushUrgencies() []voice.Urgency {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]voice.Urgency(nil), f.pushUrgency...)
}
func (f *fakeSession) taggedPushes() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.pushTags...)
}
func (f *fakeSession) Audio() <-chan []byte                 { return f.outAudio }
func (f *fakeSession) AudioChunks() <-chan voice.AudioChunk { return f.audioChunks }
func (f *fakeSession) currentEpoch() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.epoch
}
func (f *fakeSession) currentEpochAndFlushes() (uint64, []uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.epoch, f.flushes
}
func (f *fakeSession) pushAudio(pcm []byte) {
	ep, fl := f.currentEpochAndFlushes()
	f.rawChunks <- voice.AudioChunk{Data: pcm, Epoch: ep, FlushedEpochs: fl}
}
func (f *fakeSession) pushTrackedSpeech(pcm []byte, text string) {
	f.mu.Lock()
	f.play.Sent(time.Now(), len(pcm))
	if text != "" {
		f.play.Said(text)
		f.outText += text
	}
	ep, fl := f.epoch, f.flushes
	f.mu.Unlock()
	if text != "" {
		f.emit(voice.EventTranscript{Dir: voice.DirOut, Text: text})
	}
	f.rawChunks <- voice.AudioChunk{Data: pcm, Epoch: ep, FlushedEpochs: fl}
}
func (f *fakeSession) endTrackedTurn() {
	f.mu.Lock()
	f.play.TurnComplete()
	seq := f.recap.AddSeq(voice.RecapAssistant, f.outText)
	f.play.SetRecapSeq(seq)
	f.outText = ""
	f.mu.Unlock()
	f.emit(voice.EventTurnComplete{})
}
func (f *fakeSession) recapEntries() []voice.RecapEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.recap.Entries()
}
func (f *fakeSession) emitChunk(ch voice.AudioChunk) {
	f.rawChunks <- ch
}
func (f *fakeSession) purgeQueueLocked(barrier bool) uint64 {
	for {
		select {
		case <-f.audio:
		case <-f.rawChunks:
		default:
			close(f.flushed)
			f.flushed = make(chan struct{})
			old := f.epoch
			if barrier {
				f.flushes = voice.AppendFlushEpoch(f.flushes, old)
			}
			f.epoch = voice.NextAudioEpoch()
			return old
		}
	}
}
func (f *fakeSession) FlushAudio() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.trackPlayback {
		seq := f.recap.AddSeq(voice.RecapAssistant, f.outText)
		f.outText = ""
		if f.attached {
			f.play.FlushMeta(time.Now(), voice.FlushMeta{RecapSeq: seq})
		} else {
			f.play.Detach()
		}
	}
	return f.purgeQueueLocked(true)
}
func (f *fakeSession) PurgeAudio() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.purgeQueueLocked(false)
}
func (f *fakeSession) ExpectFlush() {
	f.mu.Lock()
	if f.trackPlayback && f.attached {
		f.play.Flush(time.Now())
	}
	f.mu.Unlock()
}
func (f *fakeSession) BumpAudioEpoch() {
	f.mu.Lock()
	f.epoch = voice.NextAudioEpoch()
	f.mu.Unlock()
}
func (f *fakeSession) Events() <-chan voice.Event { return f.events }
func (f *fakeSession) SetMuted(m bool) {
	f.mu.Lock()
	f.muted = m
	cb := f.onSetMuted
	f.mu.Unlock()
	if cb != nil {
		cb(m)
	}
}
func (f *fakeSession) Status() voice.Status { return f.status }
func (f *fakeSession) Speaking() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.speaks
}
func (f *fakeSession) setSpeaking(on bool) {
	f.mu.Lock()
	f.speaks = on
	f.mu.Unlock()
}
func (f *fakeSession) sentFrames() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.sent) }
func (f *fakeSession) sentTexts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}
func (f *fakeSession) pushed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.pushes...)
}
func (f *fakeSession) isMuted() bool   { f.mu.Lock(); defer f.mu.Unlock(); return f.muted }
func (f *fakeSession) AudioStreamEnd() { f.mu.Lock(); f.ends++; f.mu.Unlock() }
func (f *fakeSession) ClientAttached(a bool) {
	f.mu.Lock()
	f.attached = a
	if f.trackPlayback {
		f.play.Detach()
	}
	f.mu.Unlock()
}
func (f *fakeSession) ClientPlayback(state string, playedMs int) {
	f.mu.Lock()
	f.playback = append(f.playback, fmt.Sprintf("%s:%d", state, playedMs))
	var cutEv *voice.EventTranscript
	if f.trackPlayback {
		rep := f.play.Report(time.Now(), state, playedMs)
		if state == voice.PlaybackFlushed && !rep.Awaited {
			f.purgeQueueLocked(false)
		}
		if rep.Cut != nil {
			if !rep.Awaited && rep.RecapSeq == 0 {
				rep.RecapSeq = f.recap.AddSeq(voice.RecapAssistant, f.outText)
				f.outText = ""
			}
			f.recap.CutSeq(rep.RecapSeq, rep.Cut.Full, rep.Heard, rep.Cut.HeardMs)
			cutEv = &voice.EventTranscript{Dir: voice.DirOut, Text: rep.Heard, Final: true, Cut: rep.Cut}
		}
	}
	f.mu.Unlock()
	if cutEv != nil {
		f.emit(*cutEv)
	}
}
func (f *fakeSession) ClientSpeaking(on bool) {
	f.mu.Lock()
	f.speaking = append(f.speaking, on)
	f.mu.Unlock()
}
func (f *fakeSession) playbackReports() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.playback...)
}
func (f *fakeSession) speakingReports() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.speaking...)
}
func (f *fakeSession) isAttached() bool    { f.mu.Lock(); defer f.mu.Unlock(); return f.attached }
func (f *fakeSession) HasListener() bool   { return f.isAttached() }
func (f *fakeSession) streamEnds() int     { f.mu.Lock(); defer f.mu.Unlock(); return f.ends }
func (f *fakeSession) emit(ev voice.Event) { f.events <- ev }

// Reset implements the optional voice.Session Reset ("New conversation")
// so tests can see a reset reach the voice side through the pusher
// indirection (fakeSession doubles as supervisor.Pusher when it is
// Deps.Voice directly, not behind a Switcher).
func (f *fakeSession) Reset(reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets = append(f.resets, reason)
	return nil
}
func (f *fakeSession) resetReasons() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.resets...)
}

// fakeWatcher records injected status events.
type fakeWatcher struct {
	mu     sync.Mutex
	events []herdr.StatusEvent
}

func (w *fakeWatcher) Inject(ev herdr.StatusEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.events = append(w.events, ev)
}

// harness is a fully wired server over in-memory components.
type harness struct {
	t       *testing.T
	log     *eventlog.Log
	store   *state.Store
	herdr   *inject.Herdr
	sup     *supervisor.Supervisor
	srv     *Server
	http    *httptest.Server
	session *fakeSession
	// session2 is the "openai" provider's session (harnessOpts.switcher).
	session2 *fakeSession
	sw       *voice.Switcher
	watcher  *fakeWatcher
	// model is the orchestrator's scripted model when harnessOpts.brain is set.
	model *braintest.Model
	// orchestrator is the orchestrator when harnessOpts.brain is set.
	brain  *brain.Brain
	cancel context.CancelFunc
}

type harnessOpts struct {
	voice   bool
	watcher bool
	// devTestdata serves /testdata/ from this directory (dev mode);
	// devBrain /testdata/brain/.
	devTestdata, devBrain string
	// statsInterval shortens the web.client.stats period.
	statsInterval time.Duration
	// reloadPrompts backs POST /api/prompts/reload; nil leaves it unset
	// (503).
	reloadPrompts func() []prompts.File
	// orchestrator attaches an orchestrator over the reflex fake model (--brain=fake)
	// to the supervisor and the server; providers, when set, registers
	// a second reflex provider "deepseek" (Catalog2) and lists gemini,
	// deepseek and an unavailable "openai" through Deps.BrainProviders.
	brain     bool
	providers bool
	// brainOffKey is Deps.BrainOffKey (the orchestrator is off for it).
	brainOffKey string
	// awake is Deps.Awake.
	awake func() (bool, string)
	// shellOff turns the computer's shell switch off (web.shell).
	shellOff bool
	filesOff bool
	// switcher runs the fake session behind a voice.Switcher with a
	// second fake provider "openai" (h.session2) and an unavailable
	// "other", as Deps.Voice and Deps.VoiceSwitch.
	switcher bool
	// voiceCheck, when set, is the "gemini" provider's speak check.
	voiceCheck func(ctx context.Context, model string) error
	// voiceModels is Deps.VoiceModels (the live model lists).
	voiceModels VoiceModelFetcher
	// wrapVoice, when set, wraps the switcher as Deps.VoiceSwitch.
	wrapVoice func(VoiceSwitcher) VoiceSwitcher
	// voiceCtx attaches a voice context log (the Context tab) with the
	// text router's session recording into it, as the daemon does with
	// --voice=off.
	voiceCtx bool
	// push backs the /api/push routes (Deps.Push).
	push PushService
	// handshakeTimeout and minProtocol set Deps.HandshakeTimeout and
	// Deps.MinProtocol (the /ws protocol handshake).
	handshakeTimeout time.Duration
	minProtocol      int
	// screenInterval and screenMinGap set Deps.ScreenInterval and
	// Deps.ScreenMinGap (the agent window over /ws).
	screenInterval, screenMinGap time.Duration
	// setup serves the setup page (Deps.Setup); restart is Deps.Restart.
	setup   *SetupDeps
	restart func(string)
	// term backs GET /term (Deps.Term).
	term *TermDeps
	// dataDir is Deps.DataDir (attachments).
	dataDir string
	// demoOpened is Deps.DemoOpened.
	demoOpened func()
	// marks gives the supervisor an attention.Local marker over the
	// injector's panes, as the daemon does with --herdr=mock; mutes its
	// space mute store; wrap replaces the Supervisor the server gets (a
	// test double for the attention half).
	marks bool
	mutes *attention.Mutes
	wrap  func(*supervisor.Supervisor) Supervisor
	// inner answers for the panes that are not injected; workerLog reads the
	// agents' records.
	inner     supervisor.Herdr
	workerLog *workerlog.Reader
	now       func() time.Time
	// trackPlayback wires PlaybackTracker and Recap into fakeSession so
	// end-to-end /ws tests exercise real flush acknowledgement slots,
	// underruns, cuts, and stop pushes.
	trackPlayback bool
	// factory wires a fake or real factory engine into the supervisor.
	factory supervisor.Factory
	// notifier is supervisor.Config.Notifier.
	notifier supervisor.Notifier
	// calls is Deps.Calls.
	calls voicecall.Calls
}

// testFleet is the fleet a test's marks follow: the injector's panes.
type testFleet struct{ h *inject.Herdr }

func (f testFleet) Snapshot(ctx context.Context) (herdr.Snapshot, error) {
	return f.h.MarkSnapshot(ctx)
}

func newHarness(t *testing.T, o harnessOpts) *harness {
	t.Helper()
	log, err := eventlog.Open("", eventlog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := state.Open("", state.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h := inject.NewHerdr(o.inner, log)
	var vctx *ctxcap.VoiceLog
	var routerCtx *ctxcap.VoiceSession
	if o.voiceCtx {
		vctx = ctxcap.NewVoiceLog(func(t ctxcap.VoiceTurn, updated bool) {
			log.Log("voice", "context.step", "", map[string]any{"pane": "voice", "turn": t.Turn, "updated": updated})
		})
		routerCtx = vctx.Session("text-router", "")
		routerCtx.EpochOnFirstUse("text router (--voice=off)", "no voice model")
	}
	var pusher supervisor.Pusher = inject.SkippedPusher{Log: log, Context: routerCtx}
	var session *fakeSession
	if o.voice {
		session = newFakeSession()
		session.trackPlayback = o.trackPlayback
		pusher = session
	}
	var b *brain.Brain
	var model *braintest.Model
	if o.brain {
		model = braintest.Reflex()
		b, err = brain.New(brain.Config{PruneAfterTurns: 1}, model, log)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = b.Close() })
	}
	var providers []ProviderInfo
	if o.providers {
		second := braintest.Reflex()
		second.Models = braintest.Catalog2()
		if err := b.AddProvider(brain.ProviderDeepSeek, second); err != nil {
			t.Fatal(err)
		}
		providers = []ProviderInfo{{ID: "gemini", Label: "Gemini", Available: true}, {ID: "deepseek", Label: "DeepSeek", Available: true}, {ID: "openai", Label: "OpenAI", Available: false, Reason: "no OPENAI_API_KEY"}}
	}
	scfg := supervisor.Config{Brain: b, Mutes: o.mutes, Factory: o.factory, Notifier: o.notifier, WorkerLog: o.workerLog, SessionsFresh: 20 * time.Millisecond}
	if o.marks {
		local, err := attention.NewLocal("", testFleet{h}, attention.Options{})
		if err != nil {
			t.Fatal(err)
		}
		scfg.Marker = local
		if scfg.Rows, err = attention.OpenRows(""); err != nil {
			t.Fatal(err)
		}
		h.Changed = func() { _ = local.Refresh(context.Background()) }
	}
	sup, err := supervisor.New(store, h, nil, pusher, log, scfg)
	if err != nil {
		t.Fatal(err)
	}
	var serverSup Supervisor = sup
	if o.wrap != nil {
		serverSup = o.wrap(sup)
	}
	sup.SetVoiceConnected(true)
	injector := inject.NewInjector(store, h, sup, log, nil)
	deps := Deps{Log: log, Store: store, Supervisor: serverSup, Injector: injector, Router: &inject.Router{}, Version: "test", Computer: identity.Computer{ID: "AAAAAAAAAAAAAAAAAAAAAA", Name: "Test Mac"}, Heartbeat: 200 * time.Millisecond, SessionsTick: 100 * time.Millisecond, OutQueue: 8, DevTestdataDir: o.devTestdata, DevBrainDir: o.devBrain, StatsInterval: o.statsInterval,
		SystemPrompt: func() string { return "You are the voice. Aliases: auth." }, Aliases: []string{"auth"}, ReloadPrompts: o.reloadPrompts, Brain: b, BrainOffReason: "--brain=off", BrainOffKey: o.brainOffKey, Awake: o.awake, BrainProviders: providers, Shell: !o.shellOff, Files: !o.filesOff, VoiceContext: vctx, RouterContext: routerCtx, Push: o.push,
		HandshakeTimeout: o.handshakeTimeout, MinProtocol: o.minProtocol, ScreenInterval: o.screenInterval, ScreenMinGap: o.screenMinGap,
		Setup: o.setup, Restart: o.restart, Term: o.term, DataDir: o.dataDir, DemoOpened: o.demoOpened, Now: o.now, VoiceModels: o.voiceModels, Calls: o.calls}
	var sw *voice.Switcher
	var session2 *fakeSession
	if session != nil {
		deps.Voice = session
		if o.switcher {
			session2 = newFakeSession()
			session2.trackPlayback = o.trackPlayback
			sw, err = voice.NewSwitcher([]voice.Provider{
				{ProviderInfo: voice.ProviderInfo{ID: "gemini", Label: "Gemini Live", Model: "gemini-3.8-live", Available: true, DefaultModel: "gemini-live-1", Builtin: []string{"gemini-live-1", "gemini-3.8-live"}, ModelsSource: "builtin", MemoryKey: "gemini"}, New: func(string) (voice.Session, error) { return session, nil }, Check: o.voiceCheck},
				{ProviderInfo: voice.ProviderInfo{ID: "openai", Label: "GPT-Live", Model: "gpt-live-1", Available: true, Billing: voice.BillingPerMinute, DefaultModel: "gpt-live-1", Builtin: []string{"gpt-live-1"}, ModelsSource: "builtin", MemoryKey: "openai"}, New: func(string) (voice.Session, error) { return session2, nil }},
				{ProviderInfo: voice.ProviderInfo{ID: "other", Label: "Other", Model: "x", Available: false, Reason: "no OTHER_KEY"}},
			}, "gemini", log)
			if err != nil {
				t.Fatal(err)
			}
			if err := sw.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			deps.Voice, deps.VoiceSwitch = sw, sw
			if o.wrapVoice != nil {
				deps.VoiceSwitch = o.wrapVoice(sw)
			}
		}
	}
	var watcher *fakeWatcher
	if o.watcher {
		watcher = &fakeWatcher{}
		deps.Watcher = watcher
	}
	srv, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go srv.Run(ctx)
	if session != nil {
		var events <-chan voice.Event = session.events
		if sw != nil {
			events = sw.Events()
		}
		go func() {
			for ev := range events {
				sup.OnVoiceEvent(ev)
				srv.OnVoiceEvent(ev)
			}
		}()
	}
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A client the test makes look remote (kindHook) comes over TLS,
		// as every real one does.
		if srv.kindHook != nil && srv.kindHook(r.RemoteAddr) != "loopback" && r.TLS == nil {
			r.TLS = &tls.ConnectionState{}
		}
		srv.Handler().ServeHTTP(w, r)
	}))
	hh := &harness{t: t, log: log, store: store, herdr: h, sup: sup, srv: srv, http: hs, session: session, session2: session2, sw: sw, watcher: watcher, model: model, brain: b, cancel: cancel}
	t.Cleanup(func() {
		hs.Close()
		cancel()
		switch {
		case sw != nil:
			_ = sw.Close()
		case session != nil:
			_ = session.Close()
		}
		_ = log.Close()
	})
	return hh
}

func codexScreen(t *testing.T) string {
	t.Helper()
	return screenFixture(t, "codex-approval-prompt.screen.txt")
}

func screenFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "herdr", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// postJSON posts v and decodes the reply into out (may be nil).
func (h *harness) postJSON(path string, v any, out any) (int, string) {
	h.t.Helper()
	return h.sendJSON(http.MethodPost, path, v, out)
}

// putModel PUTs v to /api/brain/model and decodes the reply into out.
func (h *harness) putModel(v any, out any) (int, string) {
	h.t.Helper()
	return h.sendJSON(http.MethodPut, "/api/brain/model", v, out)
}

func (h *harness) sendJSON(method, path string, v any, out any) (int, string) {
	h.t.Helper()
	body, _ := json.Marshal(v)
	req, err := http.NewRequest(method, h.http.URL+path, strings.NewReader(string(body)))
	if err != nil {
		h.t.Fatalf("%s %s: %v", method, path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var buf strings.Builder
	dec := json.NewDecoder(resp.Body)
	var raw json.RawMessage
	_ = dec.Decode(&raw)
	buf.Write(raw)
	if out != nil {
		_ = json.Unmarshal(raw, out)
	}
	return resp.StatusCode, buf.String()
}

func (h *harness) getJSON(path string, out any) int {
	h.t.Helper()
	resp, err := http.Get(h.http.URL + path)
	if err != nil {
		h.t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			h.t.Fatalf("GET %s: decode: %v", path, err)
		}
	}
	return resp.StatusCode
}

// authedRequest builds a request against path, optionally carrying a
// session ticket (as the app sends it), cookies, or a JSON body.
func (h *harness) authedRequest(method, path, bearer string, cookies []*http.Cookie, body any) *http.Request {
	h.t.Helper()
	var r *http.Request
	var err error
	if body != nil {
		b, _ := json.Marshal(body)
		r, err = http.NewRequest(method, h.http.URL+path, strings.NewReader(string(b)))
		if err == nil {
			r.Header.Set("Content-Type", "application/json")
		}
	} else {
		r, err = http.NewRequest(method, h.http.URL+path, nil)
	}
	if err != nil {
		h.t.Fatalf("%s %s: %v", method, path, err)
	}
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+ticketPrefix+bearer)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

// do sends req and returns the status, the decoded body (when out is
// not nil) and the response's own Set-Cookie headers.
func (h *harness) do(req *http.Request, out any) (int, []*http.Cookie) {
	h.t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode, resp.Cookies()
}

// types returns the logged event types in order.
func (h *harness) types() []string {
	var out []string
	for _, ev := range h.log.Tail(0) {
		out = append(out, ev.Type)
	}
	return out
}

// subsequence checks that want appears in order (not necessarily
// adjacent) in got.
func subsequence(got, want []string) bool {
	i := 0
	for _, g := range got {
		if i < len(want) && g == want[i] {
			i++
		}
	}
	return i == len(want)
}

// waitFor polls until cond holds or the deadline passes.
func waitFor(t *testing.T, d time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", msg)
}
