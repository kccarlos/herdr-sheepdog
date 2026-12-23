package gptlive

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// fakeConn is one fake Live WebSocket: it answers session.start with
// session.started and session.close with session.closed, records every
// client event, and lets the test inject server events.
type fakeConn struct {
	mu            sync.Mutex
	sent          []map[string]any
	in            chan []byte
	closed        chan struct{}
	once          sync.Once
	usage         float64
	holdClose     bool
	holdAppendAck bool
}

func newFakeConn() *fakeConn {
	return &fakeConn{in: make(chan []byte, 256), closed: make(chan struct{}), usage: 7}
}

func (c *fakeConn) Send(_ context.Context, ev any) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	select {
	case <-c.closed:
		return errors.New("closed")
	default:
	}
	c.mu.Lock()
	holdClose := c.holdClose
	holdAck := c.holdAppendAck
	// Recorded before the answer: a test that saw the answer's effect may
	// look for the event at once.
	c.sent = append(c.sent, m)
	c.mu.Unlock()
	switch m["type"] {
	case evSessionStart:
		c.server(map[string]any{"type": evSessionStarted, "client_event_id": m["event_id"], "session": map[string]any{"id": "live_fake", "model": "gpt-live-1"}})
	case evInstructionsAppend:
		if !holdAck {
			c.server(map[string]any{"type": evInstructionsApplied, "client_event_id": m["event_id"]})
		}
	case evThinkingAppend:
		if !holdAck {
			c.server(map[string]any{"type": evThinkingApplied, "client_event_id": m["event_id"]})
		}
	case evCommentaryAppend:
		if !holdAck {
			c.server(map[string]any{"type": evCommentaryApplied, "client_event_id": m["event_id"]})
		}
	case evSessionClose:
		if !holdClose {
			c.server(map[string]any{"type": evSessionClosed, "reason": "close_requested", "usage": map[string]any{"seconds": c.usage}})
		}
	}
	return nil
}

func (c *fakeConn) server(ev map[string]any) {
	b, _ := json.Marshal(ev)
	c.in <- b
}

func (c *fakeConn) Receive(ctx context.Context) ([]byte, error) {
	select {
	case b := <-c.in:
		return b, nil
	case <-c.closed:
		return nil, errors.New("closed")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *fakeConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

// events returns the sent events of the given types (audio appends
// excluded unless asked for).
func (c *fakeConn) events(types ...string) []map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []map[string]any
	for _, m := range c.sent {
		for _, t := range types {
			if m["type"] == t {
				out = append(out, m)
			}
		}
	}
	return out
}

type fakeDialer struct {
	mu    sync.Mutex
	conns []*fakeConn
	err   error
}

func (d *fakeDialer) Dial(context.Context, string, string) (Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err != nil {
		return nil, d.err
	}
	c := newFakeConn()
	d.conns = append(d.conns, c)
	return c, nil
}

func (d *fakeDialer) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.conns)
}

func (d *fakeDialer) last() *fakeConn {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.conns) == 0 {
		return nil
	}
	return d.conns[len(d.conns)-1]
}

// recLog records log events.
type recLog struct {
	mu  sync.Mutex
	evs []recEvent
}

type recEvent struct {
	typ     string
	payload map[string]any
}

func (l *recLog) Log(_, typ, _ string, payload any) {
	p, _ := payload.(map[string]any)
	l.mu.Lock()
	l.evs = append(l.evs, recEvent{typ, p})
	l.mu.Unlock()
}

func (l *recLog) find(typ string) []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for _, e := range l.evs {
		if e.typ == typ {
			out = append(out, e.payload)
		}
	}
	return out
}

func testConfig() Config {
	return Config{
		APIKey: "sk-test", Tick: 5 * time.Millisecond, IdleClose: 300 * time.Millisecond,
		SettleWait: 60 * time.Millisecond, SettleMax: 300 * time.Millisecond, SpeechHold: 60 * time.Millisecond,
		PauseHold: 80 * time.Millisecond, PushGap: time.Millisecond, CloseTimeout: 500 * time.Millisecond,
		OpenBackoff:  50 * time.Millisecond,
		Instructions: func() (string, error) { return "be brief", nil },
	}
}

func startSession(t *testing.T, cfg Config) (*Session, *fakeDialer, *recLog) {
	t.Helper()
	return startSessionWithClock(t, cfg, nil)
}

func startSessionWithClock(t *testing.T, cfg Config, now func() time.Time) (*Session, *fakeDialer, *recLog) {
	t.Helper()
	d := &fakeDialer{}
	l := &recLog{}
	s, err := newSession(cfg, l, d)
	if err != nil {
		t.Fatal(err)
	}
	if now != nil {
		s.now = now
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	go func() {
		for range s.Audio() {
		}
	}()
	t.Cleanup(func() { _ = s.Close() })
	return s, d, l
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// testClock is a clock the test moves (Session.now). startClocked
// also turns the tick loop off, so the session's windows (settle,
// speech hold, idle close, push gaps) pass only when the test advances
// the clock, and act only when the test runs a housekeeping pass
// (s.tick): a test that asserts nothing happened has run the pass that
// would have done it.
type testClock struct {
	mu    sync.Mutex
	t     time.Time
	reads int
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	return c.t
}

// Reads counts the calls to Now: with the tick loop off, a goroutine
// that reads the clock shows the test how far it got.
func (c *testClock) Reads() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func startClocked(t *testing.T, cfg Config) (*Session, *fakeDialer, *recLog, *testClock) {
	t.Helper()
	cfg.Tick = time.Hour // the test runs every tick itself
	clk := &testClock{t: time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)}
	s, d, l := startSessionWithClock(t, cfg, clk.Now)
	return s, d, l, clk
}

// openOrOpening reports whether a session is open or being opened: an
// open decision sets s.opening at once, before the dial counts.
func openOrOpening(s *Session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opening || s.live != nil
}

var barrierSeq atomic.Int64

// readerDone sends c an append acknowledgement and waits until the
// session has logged it: c's single reader handles events in order, so
// every event sent before it has been handled.
func readerDone(t *testing.T, c *fakeConn, l *recLog) {
	t.Helper()
	id := fmt.Sprintf("barrier_%d", barrierSeq.Add(1))
	c.server(map[string]any{"type": evCommentaryApplied, "client_event_id": id})
	waitFor(t, "reader barrier", func() bool {
		for _, p := range l.find("voice.append_ack") {
			if p["client_event_id"] == id {
				return true
			}
		}
		return false
	})
}

// tone returns a 16 kHz PCM16 frame of the given amplitude.
func tone(amp int16, samples int) []byte {
	b := make([]byte, samples*2)
	for i := 0; i < samples; i++ {
		v := amp
		if i%2 == 1 {
			v = -amp
		}
		binary.LittleEndian.PutUint16(b[i*2:], uint16(v))
	}
	return b
}

func b64(pcm []byte) string { return base64.StdEncoding.EncodeToString(pcm) }

func TestStartDoesNotDial(t *testing.T) {
	s, d, _, _ := startClocked(t, testConfig())
	s.tick() // a housekeeping pass with nothing to do: it must not open either
	if d.count() != 0 || openOrOpening(s) {
		t.Fatalf("dialed %d times at Start", d.count())
	}
	if s.Status() != voice.StatusConnected || s.Live() {
		t.Fatalf("status %v live %v", s.Status(), s.Live())
	}
	ev := <-s.Events()
	if st, ok := ev.(voice.EventStatus); !ok || st.Status != voice.StatusConnected || st.Reason != ReasonStandby {
		t.Fatalf("first event %#v", ev)
	}
}

func TestLoudAudioOpensOnlyForAttachedClient(t *testing.T) {
	s, d, l, _ := startClocked(t, testConfig())
	loud := tone(3000, 640)
	_ = s.SendAudio(loud) // no client attached
	_ = s.SendAudio(tone(50, 640))
	// SendAudio decides an open itself; a tick could too.
	s.tick()
	if d.count() != 0 || openOrOpening(s) {
		t.Fatal("opened without a client")
	}
	s.ClientAttached(true)
	_ = s.SendAudio(tone(50, 640)) // quiet: no open
	s.tick()
	if d.count() != 0 || openOrOpening(s) {
		t.Fatal("quiet audio opened a session")
	}
	_ = s.SendAudio(loud)
	waitFor(t, "session open", s.Live)
	c := d.last()
	start := c.events(evSessionStart)[0]["session"].(map[string]any)
	if start["model"] != DefaultModel || start["instructions"] != "be brief" {
		t.Fatalf("session.start %v", start)
	}
	audio := start["audio"].(map[string]any)
	if f := audio["format"].(map[string]any); f["rate"] != float64(24000) || f["type"] != "audio/pcm" {
		t.Fatalf("format %v", f)
	}
	if audio["output"].(map[string]any)["voice"] != DefaultVoice {
		t.Fatalf("voice %v", audio)
	}
	if start["delegation"].(map[string]any)["type"] != "client" {
		t.Fatalf("delegation %v", start["delegation"])
	}
	// The pre-roll and the triggering frame are replayed, upsampled 2:3.
	waitFor(t, "replayed audio", func() bool { return len(c.events(evInputAudioAppend)) >= 1 })
	first := c.events(evInputAudioAppend)[0]
	raw, _ := base64.StdEncoding.DecodeString(first["audio"].(string))
	if len(raw) < 900 {
		t.Fatalf("replayed chunk %d bytes, want ~960 (640 samples × 1.5 × 2)", len(raw))
	}
	// voice.session_open is logged after the replay, once Live is set.
	waitFor(t, "session_open logged", func() bool { return len(l.find("voice.session_open")) > 0 })
	if got := l.find("voice.session_open"); len(got) != 1 || got[0]["reason"] != "audio" {
		t.Fatalf("session_open %v", got)
	}
}

func TestDelegationRelaysUtteranceAndAnswersWithCommentary(t *testing.T) {
	cfg := testConfig()
	var got voice.ToolCall
	var mu sync.Mutex
	cfg.Handler = func(_ context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		mu.Lock()
		got = call
		mu.Unlock()
		return voice.ToolResult{Spoken: "Auth is waiting for approval.", Detail: "it wants to run migrations", Scheduling: voice.UrgencyIdle}, nil
	}
	s, d, _ := startSession(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	c.server(map[string]any{"type": evInputTranscript, "delta": " What's going", "start_ms": 1000, "end_ms": 1200})
	c.server(map[string]any{"type": evInputTranscript, "delta": " on?", "start_ms": 1200, "end_ms": 1400})
	c.server(map[string]any{"type": evDelegationCreated, "offset_ms": 1400, "delegation": map[string]any{"id": "item_1", "type": "delegation", "target": "client"}})
	waitFor(t, "commentary", func() bool { return len(c.events(evCommentaryAppend)) == 1 })
	mu.Lock()
	if got.Name != voice.ToolToSupervisor || got.Args["text"] != "What's going on?" || got.ID != "item_1" {
		t.Fatalf("tool call %+v", got)
	}
	mu.Unlock()
	com := c.events(evCommentaryAppend)[0]
	if com["delegation_id"] != "item_1" || com["content"] != "Auth is waiting for approval." {
		t.Fatalf("commentary %v", com)
	}
	th := c.events(evThinkingAppend)
	if len(th) != 1 || !strings.Contains(th[0]["content"].(string), "migrations") || th[0]["delegation_id"] != "item_1" {
		t.Fatalf("thinking %v", th)
	}
	// The transcript reached the event stream (the rail reads it) and was
	// closed with an empty final fragment once it settled.
	var in []voice.EventTranscript
	waitFor(t, "final transcript", func() bool {
		for {
			select {
			case ev := <-s.Events():
				if tr, ok := ev.(voice.EventTranscript); ok && tr.Dir == voice.DirIn {
					in = append(in, tr)
				}
			default:
				return len(in) == 3 && in[2].Final && in[2].Text == ""
			}
		}
	})
}

// A pending result (the orchestrator's reply comes later as a push, see
// brain.reply_wait_s) must not tell the model there is nothing to add.
func TestPendingDelegationResultDoesNotSayNothingToAdd(t *testing.T) {
	cfg := testConfig()
	cfg.Handler = func(context.Context, voice.ToolCall) (voice.ToolResult, error) {
		return voice.ToolResult{Pending: true, Scheduling: voice.UrgencySilent}, nil
	}
	s, d, _ := startSession(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	c.server(map[string]any{"type": evInputTranscript, "delta": " Why did it fail?", "start_ms": 1000, "end_ms": 1400})
	c.server(map[string]any{"type": evDelegationCreated, "offset_ms": 1400, "delegation": map[string]any{"id": "item_p", "type": "delegation", "target": "client"}})
	waitFor(t, "thinking", func() bool { return len(c.events(evThinkingAppend)) == 1 })
	th := c.events(evThinkingAppend)[0]["content"].(string)
	if strings.Contains(th, "nothing to add") || !strings.Contains(th, "on its own") {
		t.Fatalf("pending result appended %q", th)
	}
	if n := len(c.events(evCommentaryAppend)); n != 0 {
		t.Fatalf("pending result spoke %d commentary items", n)
	}
}

func TestIdleCloseBillsAndStaysArmedForTheNextUtterance(t *testing.T) {
	s, d, l := startSession(t, testConfig())
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	waitFor(t, "idle close", func() bool { return len(l.find("voice.session_close")) == 1 })
	if len(c.events(evSessionClose)) != 1 {
		t.Fatal("no session.close sent")
	}
	cl := l.find("voice.session_close")[0]
	if cl["reason"] != "idle" || cl["confirmed"] != true || cl["billed_s"] != float64(7) {
		t.Fatalf("session_close %v", cl)
	}
	if s.Live() || s.BilledSeconds() != 7 {
		t.Fatalf("live %v billed %v", s.Live(), s.BilledSeconds())
	}
	// The gate had closed (no frames): the next utterance opens a new
	// session at once, with the recap as history.
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "reopen", func() bool { return d.count() == 2 && s.Live() })
}

// TestIdleCloseWaitsForSpeechInProgress: loud frames without a
// transcript yet (the user's first words) hold the idle close off
// (seen live: the close fired 0.7 s into an utterance and lost it).
func TestIdleCloseWaitsForSpeechInProgress(t *testing.T) {
	cfg := testConfig()
	cfg.IdleClose = 100 * time.Millisecond
	cfg.NoiseRun = 10 * time.Second
	s, _, _, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 320))
	waitFor(t, "open", s.Live)
	// Loud frames every 50 ms for five times IdleClose, no transcript.
	for i := 1; i <= 10; i++ {
		clk.Advance(50 * time.Millisecond)
		_ = s.SendAudio(tone(3000, 320))
		s.tick()
		if !s.Live() {
			t.Fatalf("idle close fired %d ms into the shepherd's speech", i*50)
		}
	}
	// The frames stop: past the loud-frame hold, the same pass closes it.
	clk.Advance(2 * time.Second)
	s.tick()
	if s.Live() {
		t.Fatal("no idle close after the frames stopped")
	}
}

// TestIdleCloseCountsMutedTimeAsIdle: the user talks, then mutes
// (the push-to-talk rhythm of 2026-09-23); with nothing playing and no
// push pending, the muted time counts toward IdleClose at once — the
// loud frames sent just before the mute do not hold the session open as
// "a sentence in progress".
func TestIdleCloseCountsMutedTimeAsIdle(t *testing.T) {
	cfg := testConfig()
	cfg.IdleClose = 100 * time.Millisecond
	cfg.NoiseRun = 10 * time.Second
	s, d, l, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 320))
	waitFor(t, "open", s.Live)
	for i := 0; i < 9; i++ {
		clk.Advance(20 * time.Millisecond)
		_ = s.SendAudio(tone(3000, 320))
	}
	s.SetMuted(true)
	// IdleClose on, the last loud frame is 100 ms old, well inside the
	// 1.5 s a sentence in progress holds the session: only the mute
	// lets this pass close it.
	clk.Advance(cfg.IdleClose)
	s.tick()
	if s.Live() {
		t.Fatal("the loud frames sent before the mute held the session open")
	}
	waitFor(t, "idle close while muted", func() bool { return len(l.find("voice.session_close")) == 1 })
	if len(d.last().events(evSessionClose)) != 1 || l.find("voice.session_close")[0]["reason"] != "idle" {
		t.Fatalf("session_close %v", l.find("voice.session_close"))
	}
}

// TestIdleCloseWaitsForADelegationWhileMuted: a muted user waiting
// for an answer (delegation in flight) keeps the session: closing it
// would leave the answer queued until they unmute.
func TestIdleCloseWaitsForADelegationWhileMuted(t *testing.T) {
	cfg := testConfig()
	cfg.IdleClose = 100 * time.Millisecond
	release := make(chan struct{})
	cfg.Handler = func(ctx context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return voice.ToolResult{Spoken: "done"}, nil
	}
	s, d, l, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	d.last().server(map[string]any{"type": evInputTranscript, "delta": "what did auth find?"})
	d.last().server(map[string]any{"type": evDelegationCreated, "offset_ms": 0, "delegation": map[string]any{"id": "del_1", "target": "client"}})
	readerDone(t, d.last(), l)
	clk.Advance(delegationSettle) // the utterance settles: the delegation takes it
	waitFor(t, "tool call", func() bool { return len(l.find("voice.tool_call")) == 1 })
	s.SetMuted(true)
	clk.Advance(2 * time.Second) // past IdleClose and the loud-frame hold
	s.tick()
	if len(l.find("voice.session_close")) != 0 || !s.Live() {
		t.Fatal("idle close fired with a delegation in flight")
	}
	close(release)
	waitFor(t, "delegation done", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.inflight) == 0
	})
	clk.Advance(2 * time.Second)
	s.tick()
	if s.Live() {
		t.Fatal("no idle close once the answer was in")
	}
}

// TestNoisyRoomClosesAndDisarms: loud frames that go on past NoiseRun
// with nothing transcribed are room noise: the session closes, and the
// same noise does not reopen it until the gate closes.
func TestNoisyRoomClosesAndDisarms(t *testing.T) {
	cfg := testConfig()
	cfg.IdleClose = 100 * time.Millisecond
	cfg.NoiseRun = 150 * time.Millisecond
	s, d, l, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	noise := func() {
		clk.Advance(20 * time.Millisecond)
		_ = s.SendAudio(tone(3000, 320))
		s.tick()
	}
	_ = s.SendAudio(tone(3000, 320))
	waitFor(t, "open", s.Live)
	for i := 0; s.Live(); i++ {
		if i == 50 {
			t.Fatal("a second of noise held the session open")
		}
		noise()
	}
	waitFor(t, "idle close", func() bool { return len(l.find("voice.session_close")) == 1 })
	// The same noise goes on; SendAudio decides an open itself.
	for i := 0; i < 10; i++ {
		noise()
		if d.count() != 1 || openOrOpening(s) {
			t.Fatalf("the noise reopened the session (%d dials)", d.count())
		}
	}
	s.AudioStreamEnd()
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "reopen after the gate closed", func() bool { return d.count() == 2 })
}

func TestKeepAliveSendsSilenceWhileGateClosed(t *testing.T) {
	s, d, _ := startSession(t, testConfig())
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	n := len(c.events(evInputAudioAppend))
	waitFor(t, "keep-alive frames", func() bool { return len(c.events(evInputAudioAppend)) > n+3 })
}

func TestPushOpensSessionOnlyWithListener(t *testing.T) {
	cfg := testConfig()
	cfg.PushTTL = 100 * time.Millisecond
	s, d, l := startSession(t, cfg)
	_ = s.Push("docs finished", voice.UrgencyIdle)
	// Every tick until PushTTL dropped the push saw it with nobody listening.
	waitFor(t, "push dropped", func() bool { return len(l.find("voice.push_dropped")) == 1 })
	if d.count() != 0 || openOrOpening(s) {
		t.Fatal("push opened a session with nobody listening")
	}
	s.ClientAttached(true)
	_ = s.Push("auth needs you", voice.UrgencyIdle)
	waitFor(t, "commentary", func() bool {
		c := d.last()
		return c != nil && len(c.events(evCommentaryAppend)) == 1
	})
	com := d.last().events(evCommentaryAppend)[0]
	if com["content"] != "auth needs you" || com["delegation_id"] != nil {
		t.Fatalf("push commentary %v", com)
	}
	if got := l.find("voice.session_open"); got[0]["reason"] != "push" {
		t.Fatalf("session_open %v", got)
	}
}

func TestSilentPushInStandbyGoesIntoNextHistory(t *testing.T) {
	s, d, _, _ := startClocked(t, testConfig())
	_ = s.Push("the build is green", voice.UrgencySilent)
	s.tick()
	if d.count() != 0 || openOrOpening(s) {
		t.Fatal("silent push opened a session")
	}
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	start := d.last().events(evSessionStart)[0]["session"].(map[string]any)
	input, _ := start["input"].([]any)
	if len(input) != 1 || !strings.Contains(fmt.Sprint(input[0]), "the build is green") {
		t.Fatalf("input %v", input)
	}
}

func TestInterruptPushDeferredWhileSpeaking(t *testing.T) {
	s, d, l, clk := startClocked(t, testConfig())
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	// The model is talking, and the clock stands still.
	c.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(tone(4000, 480))})
	waitFor(t, "speaking", s.Speaking)
	_ = s.Push("promise due", voice.UrgencyInterrupt)
	s.tick()
	s.tick() // a second pass while speaking must not defer it again
	if len(c.events(evInstructionsAppend)) != 0 || len(c.events(evCommentaryAppend)) != 0 {
		t.Fatal("push went out while the model was speaking")
	}
	if len(l.find("voice.push_deferred")) != 1 {
		t.Fatal("no voice.push_deferred")
	}
	clk.Advance(time.Second) // the speech is over
	s.tick()
	if len(c.events(evCommentaryAppend)) != 1 || len(c.events(evInstructionsAppend)) != 0 {
		t.Fatal("the deferred push did not go out as commentary")
	}
	// An exempt interrupt goes at once as instructions.
	_ = s.PushTagged("decide now", voice.UrgencyInterrupt, map[string]any{"needs_user": true})
	s.tick()
	if len(c.events(evInstructionsAppend)) != 1 {
		t.Fatal("the exempt interrupt did not go out as instructions")
	}
}

func TestOutputAudioSilenceDroppedAndTurnComplete(t *testing.T) {
	d := &fakeDialer{}
	l := &recLog{}
	cfg := testConfig()
	cfg.Tick = time.Hour // the test runs every tick itself
	s, err := newSession(cfg, l, d)
	if err != nil {
		t.Fatal(err)
	}
	clk := &testClock{t: time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)}
	s.now = clk.Now
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	var mu sync.Mutex
	got := 0
	go func() {
		for chunk := range s.Audio() {
			mu.Lock()
			got += len(chunk)
			mu.Unlock()
		}
	}()
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	silent := make([]byte, 960)
	c.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(silent)}) // leading silence: dropped
	c.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(tone(4000, 480))})
	c.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(silent)}) // a pause: kept
	waitFor(t, "audio", func() bool { mu.Lock(); defer mu.Unlock(); return got == 960+960 })
	clk.Advance(cfg.SpeechHold)
	s.tick()
	sawDone := false
	waitFor(t, "turn complete", func() bool {
		for {
			select {
			case ev := <-s.Events():
				if _, ok := ev.(voice.EventTurnComplete); ok {
					sawDone = true
				}
			default:
				return sawDone
			}
		}
	})
	clk.Advance(cfg.PauseHold)
	c.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(silent)}) // past PauseHold: dropped
	readerDone(t, c, l)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outBytes != 1920 {
		t.Fatalf("forwarded %d bytes, want 1920", s.outBytes)
	}
}

func TestAudioTimingLoggedPerTurn(t *testing.T) {
	s, d, l, clk := startClocked(t, testConfig())
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	c.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(tone(4000, 960))})
	c.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(tone(4000, 960))})
	readerDone(t, c, l)
	clk.Advance(testConfig().SpeechHold) // the turn ends on the next pass
	s.tick()
	if len(l.find("voice.audio_timing")) != 1 {
		t.Fatalf("voice.audio_timing %v, want one for the turn", l.find("voice.audio_timing"))
	}
	p := l.find("voice.audio_timing")[0]
	if p["chunks"] != 2 {
		t.Fatalf("chunks = %v, want 2", p["chunks"])
	}
	if p["bytes"] != 3840 {
		t.Fatalf("bytes = %v, want 3840", p["bytes"])
	}
	for _, k := range []string{"turn", "audio_ms", "wall_ms", "max_gap_ms", "p95_gap_ms"} {
		if _, ok := p[k]; !ok {
			t.Errorf("missing %s in %v", k, p)
		}
	}
}

func TestBareStopWithoutDelegationRunsStop(t *testing.T) {
	cfg := testConfig()
	calls := make(chan voice.ToolCall, 4)
	cfg.Handler = func(_ context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		calls <- call
		return voice.ToolResult{Spoken: "Stopped.", Scheduling: voice.UrgencyInterrupt}, nil
	}
	cfg.Classify = func(text string) (voice.ToolCall, bool) {
		if strings.EqualFold(strings.Trim(strings.TrimSpace(text), ".!"), "stop") {
			return voice.ToolCall{Name: voice.ToolStop}, true
		}
		return voice.ToolCall{Name: voice.ToolToSupervisor, Args: map[string]any{"text": text}}, true
	}
	s, d, _ := startSession(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	c.server(map[string]any{"type": evInputTranscript, "delta": " Stop."})
	select {
	case call := <-calls:
		if call.Name != voice.ToolStop {
			t.Fatalf("call %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stop not run")
	}
	// Its result is said at once (exempt interrupt → instructions).
	waitFor(t, "stop result", func() bool { return len(c.events(evInstructionsAppend)) == 1 })
	// A delegation that trails the stop finds nothing left to relay.
	c.server(map[string]any{"type": evDelegationCreated, "delegation": map[string]any{"id": "item_9", "target": "client"}})
	waitFor(t, "empty delegation note", func() bool { return len(c.events(evThinkingAppend)) == 1 })
	select {
	case call := <-calls:
		t.Fatalf("unexpected second call %+v", call)
	default:
	}
}

func TestSendTextSkipsVoiceModel(t *testing.T) {
	cfg := testConfig()
	cfg.Handler = func(_ context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		return voice.ToolResult{Spoken: "Docs is idle.", Scheduling: voice.UrgencyIdle}, nil
	}
	s, d, _ := startSession(t, cfg)
	s.ClientAttached(true)
	if err := s.SendText("how is docs"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "spoken reply", func() bool {
		c := d.last()
		return c != nil && len(c.events(evCommentaryAppend)) == 1
	})
	start := d.last().events(evSessionStart)[0]["session"].(map[string]any)
	if !strings.Contains(fmt.Sprint(start["input"]), "how is docs") {
		t.Fatalf("typed text not in history: %v", start["input"])
	}
}

func TestOpenFailureBacksOff(t *testing.T) {
	cfg := testConfig()
	s, d, l, clk := startClocked(t, cfg)
	d.err = &HTTPError{Status: 401, Err: errors.New("unauthorized")}
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "session_error", func() bool { return len(l.find("voice.session_error")) == 1 })
	// SendAudio decides an open itself.
	_ = s.SendAudio(tone(3000, 640))
	if n := len(l.find("voice.session_error")); n != 1 || openOrOpening(s) {
		t.Fatalf("retried without backoff: %d errors", n)
	}
	clk.Advance(cfg.OpenBackoff)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "a retry after the backoff", func() bool { return len(l.find("voice.session_error")) == 2 })
	if got := (&HTTPError{Status: 401}).Error(); !strings.Contains(got, "OpenAI rejected the key") {
		t.Errorf("401: %q", got)
	}
	if !isRateLimited(&HTTPError{Status: 429}) || isRateLimited(&HTTPError{Status: 401}) {
		t.Fatal("isRateLimited")
	}
}

func TestCloseClosesLiveSessionGracefully(t *testing.T) {
	d := &fakeDialer{}
	l := &recLog{}
	s, _ := newSession(testConfig(), l, d)
	_ = s.Start(context.Background())
	go func() {
		for range s.Audio() {
		}
	}()
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	cl := l.find("voice.session_close")
	if len(cl) != 1 || cl[0]["reason"] != "shutdown" || cl[0]["confirmed"] != true {
		t.Fatalf("session_close %v", cl)
	}
	for range s.Events() {
	}
}

func TestUpsampler(t *testing.T) {
	var u upsampler
	in := make([]byte, 0, 8)
	for _, v := range []int16{0, 300, 600, 900} {
		in = binary.LittleEndian.AppendUint16(in, uint16(v))
	}
	out := u.process(in)
	// 4 samples: one full pair consumed (needs a lookahead) → 3 outputs,
	// 2 samples carried.
	if len(out) != 6 {
		t.Fatalf("out %d bytes", len(out))
	}
	vals := []int16{}
	for i := 0; i < len(out); i += 2 {
		vals = append(vals, int16(binary.LittleEndian.Uint16(out[i:])))
	}
	if vals[0] != 0 || vals[1] != 200 || vals[2] != 400 {
		t.Fatalf("vals %v", vals)
	}
	// A long stream converts at 3/2 overall.
	total := 0
	for i := 0; i < 50; i++ {
		total += len(u.process(make([]byte, 1280)))
	}
	if want := (50*640 + 4) * 3 / 2 * 2; total < want-12 || total > want+12 {
		t.Fatalf("total %d want ~%d", total, want)
	}
}

func TestRetiringSessionDoesNotCorruptNewSession(t *testing.T) {
	cfg := testConfig()
	cfg.CloseTimeout = 2 * time.Second
	calls := make(chan voice.ToolCall, 4)
	cfg.Handler = func(_ context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		calls <- call
		return voice.ToolResult{Spoken: "Docs is idle.", Scheduling: voice.UrgencyIdle}, nil
	}

	d := &fakeDialer{}
	l := &recLog{}
	s, err := newSession(cfg, l, d)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	// Open first live session c1, and hold its session.closed ack when retiring.
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "c1 open", s.Live)
	c1 := d.last()
	c1.mu.Lock()
	c1.holdClose = true
	c1.mu.Unlock()

	if err := s.Reset("new_conversation"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "c1 session.close sent", func() bool { return len(c1.events(evSessionClose)) == 1 })
	if s.Live() {
		t.Fatal("session still reported live after Reset")
	}

	// Trailing frames from retiring c1 arrive before session.closed.
	c1.server(map[string]any{"type": evInputTranscript, "delta": "stale words from c1 "})
	c1.server(map[string]any{"type": evOutputTranscript, "delta": "stale assistant reply"})

	// Open second live session c2 while c1 is still waiting for session.closed.
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "c2 open", func() bool { return d.count() == 2 && s.Live() })
	c2 := d.last()

	// User speaks on c2 and c2 queues two voiced output audio chunks (the second stays in s.out).
	c2.server(map[string]any{"type": evInputTranscript, "delta": "check docs status"})
	c2.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(tone(4000, 480))})
	c2.server(map[string]any{"type": evOutputAudioDelta, "delta": b64(tone(4000, 480))})
	waitFor(t, "c2 transcript logged", func() bool {
		for _, p := range l.find("voice.transcript.in") {
			if p["text"] == "check docs status" {
				return true
			}
		}
		return false
	})

	// Now retiring c1 finally delivers session.closed; its finalize must not wipe c2's state or audio.
	c1.server(map[string]any{"type": evSessionClosed, "reason": "close_requested", "usage": map[string]any{"seconds": 5}})
	waitFor(t, "c1 session_close logged", func() bool { return len(l.find("voice.session_close")) == 1 })

	// Drain both of c2's queued audio chunks; c1's finalize must not have flushed s.out.
	for i := 0; i < 2; i++ {
		select {
		case chunk := <-s.Audio():
			if len(chunk) == 0 {
				t.Fatalf("chunk %d was empty", i)
			}
		case <-time.After(500 * time.Millisecond):
			t.Fatalf("c2 output audio chunk %d was flushed by retiring c1 finalize", i)
		}
	}
	go func() {
		for range s.Audio() {
		}
	}()

	// Delegation on c2 must still find c2's utterance intact (without c1's stale words).
	c2.server(map[string]any{"type": evDelegationCreated, "offset_ms": 500, "delegation": map[string]any{"id": "del_c2", "target": "client"}})
	select {
	case call := <-calls:
		if call.Args["text"] != "check docs status" {
			t.Fatalf("delegated text = %q, want %q", call.Args["text"], "check docs status")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("c2 delegation did not reach handler (delegation_empty = %d)", len(l.find("voice.delegation_empty")))
	}
}
