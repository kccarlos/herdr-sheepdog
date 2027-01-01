package web

import (
	"bytes"
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
)

// fakeCalls is the calls as the routes and the hub see them. The test plays the
// call itself, through the Phone.
type fakeCalls struct {
	mu       sync.Mutex
	phone    voicecall.Phone
	taking   bool
	mic      []byte
	speaking []bool
	client   []string
	ended    []string
	started  []string
	agreed   voicecall.Agreement
	err      error
}

func (f *fakeCalls) SetHost(voicecall.Host)     {}
func (f *fakeCalls) SetPhone(p voicecall.Phone) { f.phone = p }
func (f *fakeCalls) Agreement() voicecall.Agreement {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.agreed
}
func (f *fakeCalls) Agree(device string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agreed = voicecall.Agreement{}
	if on {
		f.agreed = voicecall.Agreement{On: true, Device: device}
	}
	return nil
}
func (f *fakeCalls) Addr() string { return "" }
func (f *fakeCalls) Start(_ context.Context, pane, device, via string) (voicecall.Call, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, pane+" "+device+" "+via)
	return voicecall.Call{ID: "c1", PaneID: pane, Spoken: "blog", State: voicecall.StateRinging, Since: time.Unix(1, 0).UTC()}, f.err
}
func (f *fakeCalls) End(id string)       { f.mu.Lock(); f.ended = append(f.ended, id); f.mu.Unlock() }
func (f *fakeCalls) Now() voicecall.Call { return voicecall.Call{State: voicecall.StateDesk} }
func (f *fakeCalls) Attached(knows bool) {
	word := "old"
	if knows {
		word = "new"
	}
	f.note(word)
	f.phone.Show(voicecall.Call{State: voicecall.StateDesk})
}
func (f *fakeCalls) Lost() { f.note("lost") }
func (f *fakeCalls) note(s string) {
	f.mu.Lock()
	f.client = append(f.client, s)
	f.mu.Unlock()
}
func (f *fakeCalls) Mic(pcm []byte) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.taking {
		f.mic = append(f.mic, pcm...)
	}
	return f.taking
}
func (f *fakeCalls) Speaking(on bool) {
	f.mu.Lock()
	f.speaking = append(f.speaking, on)
	f.mu.Unlock()
}
func (f *fakeCalls) Close() {}

func (f *fakeCalls) take(on bool) { f.mu.Lock(); f.taking = on; f.mu.Unlock() }
func (f *fakeCalls) clients() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.client, " ")
}
func (f *fakeCalls) heard() []byte { f.mu.Lock(); defer f.mu.Unlock(); return bytes.Clone(f.mic) }

// callHarness is a server with calls, and the ticket of a paired phone.
func callHarness(t *testing.T) (*harness, *fakeCalls, string) {
	t.Helper()
	f := &fakeCalls{}
	h := newHarness(t, harnessOpts{voice: true, calls: f})
	return h, f, h.pairDevice().ticket
}

var knowsCalls = []string{wsproto.FeatureVoiceCall}

// dialCaller is a client of the device with this ticket ("": this computer).
func dialCaller(t *testing.T, h *harness, ticket string, features []string) *wsClient {
	t.Helper()
	c, _ := dialReady(t, h, ticket, features)
	return c
}

func dialReady(t *testing.T, h *harness, ticket string, features []string) (*wsClient, wsproto.Message) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	opts := &websocket.DialOptions{}
	if ticket != "" {
		opts.HTTPHeader = http.Header{"Authorization": {"Bearer sds_" + ticket}}
	}
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(h.http.URL, "http")+"/ws", opts)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { _ = conn.CloseNow() })
	c := &wsClient{t: t, conn: conn, ctx: ctx}
	info := testClient
	if len(features) > 1 {
		info.Platform = features[1] // no feature anybody knows
	}
	ready := wsproto.ClientReady(wsproto.ProtocolVersion, info)
	ready.Features = features
	c.send(ready)
	return c, c.expect(wsproto.TypeBotReady)
}

// Guards against a page that is never heard: one that was told of calls sends no
// sound before the first call message, and a browser that is not paired got none.
func TestCallsAreNamedOnlyToAClientThatGetsThem(t *testing.T) {
	h, _, phone := callHarness(t)
	for _, c := range []struct {
		who, ticket string
		features    []string
		want        bool
	}{
		{"this computer, not paired", "", knowsCalls, false},
		{"paired", phone, knowsCalls, true},
		{"paired, and knows no calls", phone, nil, false},
	} {
		ws, ready := dialReady(t, h, c.ticket, c.features)
		ws.send(wsproto.Ping())
		sent := false
		for m := ws.nextControl(); m.Type != wsproto.TypePong; m = ws.nextControl() {
			sent = sent || m.Type == wsproto.TypeCall
		}
		if named := slices.Contains(ready.Features, wsproto.FeatureVoiceCall); named != c.want || sent != c.want {
			t.Errorf("%s: named %v, call sent %v, want %v", c.who, named, sent, c.want)
		}
		if !slices.Contains(ready.Features, wsproto.FeatureFeedback) {
			t.Errorf("%s: features %q", c.who, ready.Features)
		}
	}
}

func callEventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no " + what)
		}
	}
}

// sound reads until n bytes of sound have come, and returns them and the types of
// the messages between them.
func (c *wsClient) sound(n int) (pcm []byte, types []string) {
	c.t.Helper()
	for len(pcm) < n {
		m, data, err := c.read(3 * time.Second)
		if err != nil {
			c.t.Fatalf("after %d bytes of sound and %v: %v", len(pcm), types, err)
		}
		if data != nil {
			pcm = append(pcm, data...)
		} else {
			types = append(types, m.Type)
		}
	}
	return pcm, types
}

// Guards against two voices at once, sound that goes to the front desk or to its
// provider during a call, and a front desk that stays silent after it.
func TestCallHasTheSound(t *testing.T) {
	h, f, phone := callHarness(t)
	c := dialCaller(t, h, phone, knowsCalls)
	c.expect(wsproto.TypeCall)
	up := func(b byte) []byte { return bytes.Repeat([]byte{b, 0}, 320) }
	c.sendAudio(up(1))
	callEventually(t, "sound for the front desk", func() bool { return h.session.sentFrames() == 1 })

	f.take(true)
	f.phone.Hold(t.Context())
	if h.session.isAttached() {
		t.Error("the front desk thinks that a client listens")
	}
	c.sendAudio(up(2))
	c.send(wsproto.Speaking(true))
	c.send(wsproto.Silence(true))
	c.send(wsproto.Playback(wsproto.PlaybackStarted, 0))
	c.send(wsproto.Ping())
	c.expect(wsproto.TypePong)
	f.mu.Lock()
	if !slices.Equal(f.speaking, []bool{true}) {
		t.Errorf("speech for the call: %v", f.speaking)
	}
	f.mu.Unlock()
	if got := f.heard(); !bytes.Equal(got, up(2)) {
		t.Errorf("the agent heard %d bytes", len(got))
	}
	h.session.mu.Lock()
	if len(h.session.sent) != 1 || len(h.session.speaking) != 0 || h.session.ends != 0 || len(h.session.playback) != 0 {
		t.Errorf("the front desk got %d frames, speech %v, %d ends, playback %v", len(h.session.sent), h.session.speaking, h.session.ends, h.session.playback)
	}
	h.session.mu.Unlock()

	// What the front desk says is dropped, and so is its interruption.
	h.session.pushAudio(up(9))
	h.session.emit(voice.EventInterrupted{Epoch: h.session.FlushAudio()})
	h.session.emit(voice.EventTranscript{Dir: voice.DirOut, Text: "typed answer", Final: true})
	for m := (wsproto.Message{}); m.Type != wsproto.TypeTranscript; {
		var err error
		if m, _, err = c.read(3 * time.Second); err != nil {
			t.Fatal(err)
		}
		if m.Type == wsproto.TypeFlush {
			t.Error("the front desk cuts the agent")
		}
	}
	f.phone.Play(up(3))
	pcm, types := c.sound(len(up(3)))
	if !bytes.Equal(pcm, up(3)) || len(types) != 0 {
		t.Errorf("heard %v with %v", pcm[:4], types)
	}
	f.phone.Clear()
	f.phone.Play(up(4))
	pcm, types = c.sound(len(up(4)))
	if !bytes.Equal(pcm, up(4)) || !slices.Equal(types, []string{wsproto.TypeFlush}) {
		t.Errorf("after the Clear: %v with %v", pcm[:4], types)
	}
	f.phone.Clear()

	f.phone.Release()
	f.take(false)
	if !h.session.isAttached() {
		t.Error("the front desk thinks that nobody listens")
	}
	h.session.pushAudio(up(5)) // its epoch is older than those of the call
	pcm, _ = c.sound(len(up(5)))
	if !bytes.Equal(pcm, up(5)) {
		t.Errorf("after the call: %v", pcm[:4])
	}
	c.sendAudio(up(6))
	callEventually(t, "sound for the front desk again", func() bool { return h.session.sentFrames() == 2 })
}

// Guards against a sentence of the front desk that is cut, one that holds the
// call up for ever, and a front desk on hold for a call that was cancelled.
func TestHoldLetsTheFrontDeskFinish(t *testing.T) {
	h, f, phone := callHarness(t)
	c := dialCaller(t, h, phone, knowsCalls)
	h.session.setSpeaking(true)
	done := make(chan struct{})
	go func() { f.phone.Hold(t.Context()); close(done) }()
	select {
	case <-done:
		t.Fatal("it did not wait")
	case <-time.After(3 * holdPoll):
	}
	h.session.setSpeaking(false)
	<-done
	if h.session.isAttached() {
		t.Error("not on hold")
	}
	f.phone.Release()

	h.session.setSpeaking(true)
	ctx, cancel := context.WithTimeout(t.Context(), 2*holdPoll)
	defer cancel()
	f.phone.Hold(ctx)
	c.expect(wsproto.TypeFlush)
	if h.session.isAttached() {
		t.Error("not on hold at the end of the time")
	}
	f.phone.Release()

	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	f.phone.Hold(ctx)
	if !h.session.isAttached() {
		t.Error("on hold after Cancel")
	}
	f.phone.Release()
}

// Guards against a call to nobody, and a call that an old app cannot see or end:
// the calls are told of each client in order, and an old one gets no message it
// does not know. A client that comes during a call is not the front desk's.
func TestCallIsToldOfTheClients(t *testing.T) {
	h, f, phone := callHarness(t)
	old := dialCaller(t, h, phone, nil)
	old.send(wsproto.Ping())
	for {
		m, _, err := old.read(3 * time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if m.Type == wsproto.TypeCall {
			t.Fatal("an old client got a call message")
		}
		if m.Type == wsproto.TypePong {
			break
		}
	}
	c := dialCaller(t, h, phone, knowsCalls)
	c.expect(wsproto.TypeCall)
	f.take(true)
	f.phone.Hold(t.Context())
	_ = c.conn.CloseNow()
	callEventually(t, "loss", func() bool { return f.clients() == "old new lost" })
	c = dialCaller(t, h, phone, knowsCalls)
	c.expect(wsproto.TypeCall)
	if h.session.isAttached() {
		t.Error("the front desk got the client of the call")
	}
	f.phone.Release()
	if !h.session.isAttached() {
		t.Error("the front desk does not get it after the call")
	}
	if got := f.clients(); got != "old new lost new" {
		t.Errorf("told %q", got)
	}

	// The phone goes away in a call: nobody is there when it ends.
	f.phone.Hold(t.Context())
	_ = c.conn.CloseNow()
	callEventually(t, "second loss", func() bool { return f.clients() == "old new lost new lost" })
	f.phone.Release()
	if h.session.isAttached() {
		t.Error("the front desk speaks to nobody")
	}
}

// Guards against a program on this computer that takes the voice over in a call and
// goes on with it as the owner: it is a client that knows no calls.
func TestLocalClientDoesNotTakeACallOver(t *testing.T) {
	h, f, phone := callHarness(t)
	dialCaller(t, h, phone, knowsCalls).expect(wsproto.TypeCall)
	f.take(true)
	f.phone.Hold(t.Context())
	local := dialCaller(t, h, "", knowsCalls)
	callEventually(t, "take-over", func() bool { return f.clients() == "new old" })
	f.phone.Play([]byte{1, 0})
	f.phone.Show(voicecall.Call{ID: "c1", PaneID: "w1:p1", Spoken: "blog", State: voicecall.StateOn, Since: time.Unix(1, 0).UTC()})
	local.send(wsproto.Ping())
	for m := (wsproto.Message{}); m.Type != wsproto.TypePong; {
		var pcm []byte
		var err error
		if m, pcm, err = local.read(3 * time.Second); err != nil {
			t.Fatal(err)
		}
		if m.Type == wsproto.TypeCall || pcm != nil {
			t.Error("it is shown the call, or hears the agent")
		}
	}
}

// Guards against an agent that hears itself and answers, in a browser that does
// not cancel the echo.
func TestNoEchoInABrowserWithoutCancellation(t *testing.T) {
	pcm := []byte{7, 0, 7, 0}
	for _, c := range []struct {
		platform, aec, playback string
		heard                   bool
	}{
		{"web", "false", "started", false}, {"web", "unknown", "started", false}, {"web", "", "started", false},
		{"web", "false", "drained", true}, {"web", "true", "started", true},
		{"ios", "", "started", true}, {"macos", "", "started", true}, // the apps cancel it and do not say so
	} {
		t.Run(c.platform+" "+c.aec+" "+c.playback, func(t *testing.T) {
			h, f, phone := callHarness(t)
			ws := dialCaller(t, h, phone, []string{wsproto.FeatureVoiceCall, c.platform})
			f.take(true)
			ping := wsproto.Ping()
			ping.AEC = c.aec
			ws.send(ping)
			ws.send(wsproto.Playback(wsproto.PlaybackStarted, 0))
			if c.playback != "started" {
				ws.send(wsproto.Playback(c.playback, 100))
			}
			ws.sendAudio(pcm)
			ws.send(wsproto.Speaking(true)) // handled after the sound
			callEventually(t, "end of the sound", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.speaking) == 1 })
			if got := len(f.heard()) > 0; got != c.heard {
				t.Errorf("heard: %v", got)
			}
			if h.session.sentFrames() != 0 {
				t.Error("the front desk heard it")
			}
		})
	}
}

// offering is a supervisor that has an offer for every agent.
type offering struct{ *supervisor.Supervisor }

func (offering) CallOffer(context.Context, state.Agent) *voicecall.Offer {
	return &voicecall.Offer{Can: true, Voice: voicecall.VoiceOwn}
}

// Guards against a program on this computer that calls an agent, or agrees, in
// the person's name, and a second device that starts a call on the first one's
// microphone.
func TestWhoMayCall(t *testing.T) {
	f := &fakeCalls{}
	h := newHarness(t, harnessOpts{voice: true, calls: f, wrap: func(s *supervisor.Supervisor) Supervisor { return offering{s} }})
	phone, tablet := h.pairDevice(), h.pairDevice()
	post := func(ticket, method, path string, body any) (int, map[string]any) {
		t.Helper()
		var out map[string]any
		code, _ := h.do(h.authedRequest(method, path, ticket, nil, body), &out)
		return code, out
	}
	const call = "/api/agents/w1:p1/call"
	refused := func(name string, code int, out map[string]any, wantCode int, want string) {
		t.Helper()
		if code != wantCode || out["reason"] != want || out["error"] == "" {
			t.Errorf("%s: %d %v, want %d %s", name, code, out, wantCode, want)
		}
	}

	local := dialCaller(t, h, "", knowsCalls)
	code, out := post("", "POST", call, nil)
	refused("this computer, which has the voice", code, out, 403, reasonPaired)
	code, out = post("", "PUT", "/api/settings", map[string]any{"voice_calls": true})
	refused("this computer agrees", code, out, 403, reasonPaired)
	code, out = post(phone.ticket, "POST", call, nil)
	refused("a phone without the voice", code, out, 409, voicecall.RefuseNoVoice)
	_ = local.conn.CloseNow()
	if len(f.started) != 0 || f.Agreement().On {
		t.Fatalf("started %v, agreed %+v", f.started, f.Agreement())
	}

	c := dialCaller(t, h, phone.ticket, knowsCalls)
	code, out = post(tablet.ticket, "POST", call, nil)
	refused("another device", code, out, 409, voicecall.RefuseNoVoice)
	if code, out = post(phone.ticket, "POST", call, nil); code != 202 || out["id"] != "c1" || out["state"] != "ringing" {
		t.Errorf("the phone: %d %v", code, out)
	}
	if want := []string{"w1:p1 " + phone.id + " " + voicecall.ViaAgent}; !reflect.DeepEqual(f.started, want) {
		t.Errorf("started %v, want %v", f.started, want)
	}
	f.err = voicecall.Refuse(voicecall.RefuseNoLine)
	code, out = post(phone.ticket, "POST", call, nil)
	refused("an agent without a line", code, out, 409, voicecall.RefuseNoLine)
	f.err = supervisor.ErrNoSuchAgent
	if code, _ = post(phone.ticket, "POST", call, nil); code != 404 {
		t.Errorf("no agent: %d", code)
	}

	// Anyone may hang up, and take the agreement back.
	for _, ticket := range []string{tablet.ticket, ""} {
		if code, out = post(ticket, "POST", "/api/call/end", voicecall.EndRequest{ID: "c1"}); code != 200 || out["ok"] != true {
			t.Errorf("end: %d %v", code, out)
		}
	}
	if code, _ = post("", "POST", "/api/call/end", map[string]any{}); code != 400 || !slices.Equal(f.ended, []string{"c1", "c1"}) {
		t.Errorf("end without an id: %d, ended %v", code, f.ended)
	}
	if code, out = post(phone.ticket, "PUT", "/api/settings", map[string]any{"voice_calls": true}); code != 200 || out["voice_calls"].(map[string]any)["device"] != phone.id {
		t.Errorf("the phone agrees: %d %v", code, out["voice_calls"])
	}
	if code, out = post(phone.ticket, "PUT", "/api/settings", map[string]any{"chattiness": "quiet"}); code != 200 || !f.Agreement().On {
		t.Errorf("another setting: %d, agreed %v", code, out["voice_calls"])
	}
	if code, _ = post("", "PUT", "/api/settings", map[string]any{"voice_calls": false}); code != 200 || f.Agreement().On {
		t.Errorf("switched off here: %d %+v", code, f.Agreement())
	}

	if !slices.Contains(h.srv.features(), wsproto.FeatureVoiceCall) {
		t.Error("the feature is not listed")
	}
	if _, _, err := h.store.Apply(herdr.Transition{PaneID: "w1:p1", Agent: "agy", To: herdr.StateIdle, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var st struct{ Agents []AgentView }
	if h.getJSON("/api/state", &st); len(st.Agents) != 1 || st.Agents[0].Call == nil || !st.Agents[0].Call.Can {
		t.Errorf("agents %+v", st.Agents)
	}
	_ = c
}

// Guards against a daemon without calls that says it has them.
func TestWithoutCalls(t *testing.T) {
	h := newHarness(t, harnessOpts{voice: true})
	if slices.Contains(h.srv.features(), wsproto.FeatureVoiceCall) || h.srv.settings().VoiceCalls != nil {
		t.Error("calls are offered")
	}
	for path, method := range map[string]string{"/api/agents/w1:p1/call": "POST", "/api/call/end": "POST", "/api/settings": "PUT"} {
		if code, _ := h.sendJSON(method, path, map[string]any{"id": "c1", "voice_calls": true}, nil); code != 503 {
			t.Errorf("%s: %d", path, code)
		}
	}
}
