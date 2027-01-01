package web

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

const (
	wsReadLimit    = 1 << 20
	wsWriteTimeout = 5 * time.Second
	// backpressureEvery throttles web.client.backpressure events: one for
	// the first drop, then one per this many.
	backpressureEvery = 100
)

// clientAttacher is implemented by sessions that care whether a client
// is listening (GPT-Live opens a billed session only for one).
type clientAttacher interface{ ClientAttached(bool) }

// voiceStatser is implemented by sessions with counters for
// web.client.stats (GPT-Live's billed seconds).
type voiceStatser interface{ VoiceStats() map[string]any }

// audioEnder is implemented by sessions that can tell the model the
// microphone stream paused (Gemini: audioStreamEnd), so its VAD closes the
// user's turn when the browser's silence gate stops sending frames.
type audioEnder interface{ AudioStreamEnd() }

// playbackReporter takes the client's playback reports
// (dev/reference/ws-contract.md "Playback reports"): the session keeps "the
// model is speaking" true until the client has played the reply, and
// truncates a cut-off reply's transcript to what was heard.
type playbackReporter interface {
	ClientPlayback(state string, playedMs int)
}

// speechReporter takes the client's own speech detector (a speaking
// message, or its silence gate read the same way) for push timing.
type speechReporter interface{ ClientSpeaking(on bool) }

// audioFlusher purges queued session audio and returns the epoch fenced
// off by the flush.
type audioFlusher interface{ FlushAudio() uint64 }

// tagPusher is a session that carries tags onto a push
// (supervisor.TagPusher).
type tagPusher interface {
	PushTagged(text string, u voice.Urgency, tags map[string]any) error
}

// hub owns the single browser client and the daemon's view of the voice
// state (dev/reference/ws-contract.md).
type hub struct {
	s *Server

	mu     sync.Mutex
	client *client
	// clientInfo is the accepted client-ready identity of client.
	clientInfo *VoiceClientInfo
	seq        int
	// flushedEpoch is the highest voice audio epoch already flushed;
	// any late-arriving chunk at or below it is dropped.
	flushedEpoch uint64
	status       voice.Status
	reason       string
	stalled      bool
	muted        bool
	// unheard: model audio is being dropped for want of a client in the
	// current run (web.audio_unheard is logged once per run; a client
	// attaching or the model's turn completing starts a new run).
	unheard bool
	// outOpen: an `out` transcript went to the client without final, so
	// the turn's end owes it an empty final fragment (the clients' only
	// boundary for the voice's reply besides the next `in` and a flush).
	outOpen bool
	// turnOut is the out transcript of the model turn in progress (empty
	// between turns) and turnHeard how much of it, in bytes, the client
	// has acknowledged by a drained playback report; handedOff: the turn's
	// unheard part was already handed to the push queue (handoff).
	turnOut   string
	turnHeard int
	handedOff bool
	// attachMu orders what the session is told of the client (tellAttached).
	attachMu sync.Mutex
	call     hubCall // call.go
}

func newHub(s *Server) *hub {
	h := &hub{s: s, status: voice.StatusConnecting}
	if s.deps.Voice == nil {
		h.status, h.reason = voice.StatusClosed, "voice_off"
	} else if st, ok := s.deps.Voice.(interface{ Status() voice.Status }); ok {
		h.status = st.Status()
	}
	return h
}

// hubState is the daemon's view of the voice side for /api/state.
type hubState struct {
	status     voice.Status
	reason     string
	muted      bool
	stalled    bool
	client     bool
	clientInfo *VoiceClientInfo
}

// state returns the voice status, its reason, the mute and stalled flags
// and the attached browser client's identity.
func (h *hub) state() hubState {
	h.mu.Lock()
	defer h.mu.Unlock()
	var info *VoiceClientInfo
	if h.clientInfo != nil {
		clone := *h.clientInfo
		info = &clone
	}
	return hubState{status: h.status, reason: h.reason, muted: h.muted, stalled: h.stalled, client: h.client != nil, clientInfo: info}
}

func (h *hub) statusMsg() wsproto.Message {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := wsproto.Status(h.status.String(), h.muted, h.reason)
	m.Stalled = h.stalled
	if p := h.s.voiceProvider(); p != "off" {
		m.Provider = p
	}
	return m
}

// closedStatus is a status message announcing the connection is closing
// (a new client replaced it, or the daemon is shutting down). It carries
// the hub's real current mute state rather than a hard-coded one, so a
// status message never claims "unmuted" while the hub is actually muted,
// or vice versa (audit B2).
func (h *hub) closedStatus(reason string) wsproto.Message {
	h.mu.Lock()
	muted := h.muted
	h.mu.Unlock()
	return wsproto.Status(wsproto.VoiceClosed, muted, reason)
}

// handle upgrades the request and serves the client until it goes away.
// A new client replaces the current one (contract: single client).
func (h *hub) handle(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		h.s.log.Log(logSource, "web.client.reject", "", map[string]any{"remote": r.RemoteAddr, "error": err.Error()})
		return
	}
	conn.SetReadLimit(wsReadLimit)
	c := newClient(h, conn, r.RemoteAddr, h.s.deps.OutQueue)
	c.device = deviceOf(r)
	initialReason := make(chan string, 1)
	untrack, tracked := h.s.track(r, func(reason string) {
		select {
		case initialReason <- reason:
		default:
		}
		code := websocket.StatusCode(4004)
		if reason == reasonDeviceRevoked {
			code = closeDeviceRevoked
		}
		c.closeAfterFlush(code, reason)
	})
	if !tracked {
		reason := <-initialReason
		code := websocket.StatusCode(4004)
		if reason == reasonDeviceRevoked {
			code = closeDeviceRevoked
		}
		_ = conn.Close(code, reason)
		return
	}
	defer untrack()

	h.mu.Lock()
	h.seq++
	c.id = h.seq
	c.flushedEpoch = h.flushedEpoch
	busy := h.client != nil
	h.mu.Unlock()

	// A new client replaces the attached one only once its handshake is
	// accepted (handshake.go): a client about to be refused for its
	// protocol must not kick a working one off. With nobody attached
	// there is nobody to kick, so it attaches at once, as before.
	replaced := false
	if busy {
		c.mu.Lock()
		c.pendingAttach = true
		c.mu.Unlock()
	} else {
		replaced = h.attach(c)
	}
	h.s.log.Log(logSource, "web.client.connect", "", map[string]any{"client_id": c.id, "remote": c.remote, "replaced": replaced, "pending": busy})

	// The contract: a status message before any binary frame, sent at
	// once, before the handshake. A pending client is told it starts unmuted (it will, on
	// attach) rather than the attached client's mute.
	st := h.statusMsg()
	if busy {
		unmuted := false
		st.Muted = &unmuted
	}
	first := controlFrame(st)
	c.mu.Lock()
	c.firstStatus = first.data
	c.mu.Unlock()
	c.enqueue(first)
	if !busy {
		h.sendAccounts(c)
	}
	c.startHandshake(h.s.deps.HandshakeTimeout)
	go c.writeLoop()
	go c.statsLoop(h.s.deps.StatsInterval)
	reason := c.readLoop(r.Context())
	c.stopHandshake()
	c.finish(reason)

	h.mu.Lock()
	c.gone = true
	last := h.client == c
	var rest string
	if last {
		h.client = nil
		rest = h.takeUnheardLocked()
		h.clientInfo = nil
	}
	h.mu.Unlock()
	if last {
		h.tellAttached()
		h.callClientGone()
		h.handoff(rest, "detach")
	}
}

// attach makes c the attached client, replacing (and closing) the one
// before it, and reports whether there was one. A client whose
// connection already ended is not attached.
func (h *hub) attach(c *client) bool {
	h.mu.Lock()
	if c.gone || h.client == c {
		h.mu.Unlock()
		return false
	}
	old := h.client
	h.client = c
	var rest string
	if old != nil {
		rest = h.takeUnheardLocked()
	}
	h.clientInfo = nil
	// dev/reference/ws-contract.md: "reconnecting clients start unmuted" — a new
	// client's mic is never silenced by whatever the previous client left
	// behind (audit B2).
	h.muted = false
	h.unheard = false
	h.mu.Unlock()
	if h.s.deps.Voice != nil {
		h.s.deps.Voice.SetMuted(false)
	}
	if old != nil {
		old.enqueue(controlFrame(h.closedStatus("replaced")))
		old.closeAfterFlush(websocket.StatusNormalClosure, "replaced")
		h.handoff(rest, "replaced")
	}
	h.tellAttached()
	return old != nil
}

// setClientInfo records the accepted client-ready identity of c. A client
// that lost a replacement race is ignored.
func (h *hub) setClientInfo(c *client, info *wsproto.ClientInfo) {
	if info == nil {
		return
	}
	h.mu.Lock()
	if h.client == c {
		h.clientInfo = &VoiceClientInfo{Name: info.Name, Platform: info.Platform, Since: h.s.deps.Now().UTC()}
	}
	h.mu.Unlock()
}

// current returns the attached client, if any.
func (h *hub) current() *client {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.client
}

// sendAudio forwards a model audio chunk to the client, if any. Audio
// with no client attached is dropped (dev/reference/ws-contract.md "Reconnect
// behaviour": the conversation is real time), but not silently: the
// first chunk of each unheard run logs web.audio_unheard, so the log
// shows the model spoke to nobody (the turn's voice.audio_timing has
// the length). Spoken pushes are held by the voice session for this
// reason; what remains here is the model's own answer to audio it
// heard before the page went away.
func (h *hub) sendAudio(chunk []byte) {
	h.sendAudioChunk(voice.AudioChunk{Data: chunk})
}

func (h *hub) sendAudioChunk(chunk voice.AudioChunk) {
	if h.onHold() {
		return
	}
	if n := len(chunk.FlushedEpochs); n > 0 {
		h.mu.Lock()
		latest := h.flushedEpoch
		c := h.client
		h.mu.Unlock()
		if c != nil {
			c.mu.Lock()
			if c.flushedEpoch < latest {
				latest = c.flushedEpoch
			}
			c.mu.Unlock()
		}
		if chunk.FlushedEpochs[n-1] > latest {
			for _, ep := range chunk.FlushedEpochs {
				if ep > latest {
					h.flush(ep)
				}
			}
		}
	}
	h.mu.Lock()
	if chunk.Epoch != 0 && chunk.Epoch <= h.flushedEpoch {
		h.mu.Unlock()
		return
	}
	c := h.client
	first := c == nil && !h.unheard
	if c == nil {
		h.unheard = true
	}
	h.mu.Unlock()
	seq := h.s.audio.Arrived(h.s.deps.Now(), len(chunk.Data))
	if first {
		h.s.log.Log(logSource, "web.audio_unheard", "", map[string]any{"bytes": len(chunk.Data), "provider": h.s.voiceProvider()})
	}
	if c == nil {
		return
	}
	c.enqueue(frame{binary: true, data: chunk.Data, audioSeq: seq, epoch: chunk.Epoch})
}

// send delivers a control message to the client, if any.
func (h *hub) send(m wsproto.Message) {
	if c := h.current(); c != nil {
		c.enqueue(controlFrame(m))
	}
}

// onVoiceEvent mirrors session events to the client.
func (h *hub) onVoiceEvent(ev voice.Event) {
	switch e := ev.(type) {
	case voice.EventStatus:
		h.mu.Lock()
		h.status, h.reason, h.stalled = e.Status, e.Reason, e.Stalled
		h.mu.Unlock()
		// End the account problem before announcing the status, so a
		// client that sees "connected" never finds the problem in force.
		h.voiceConnected(e)
		h.send(h.statusMsg())
	case voice.EventInterrupted:
		h.mu.Lock()
		h.endTurnLocked() // cut on purpose: what was not heard is not owed
		hold := h.call.hold
		h.mu.Unlock()
		if hold {
			return // what plays is the agent's
		}
		h.flush(e.Epoch)
	case voice.EventTurnComplete:
		h.s.audio.EndRun()
		h.mu.Lock()
		h.unheard = false // the next unheard audio is another turn
		closeOut := h.outOpen
		h.outOpen = false
		// A turn that completes with nobody attached, after part of it
		// was handed off, hands off what it generated since.
		var rest string
		if h.client == nil && h.handedOff {
			rest = h.takeUnheardLocked()
		}
		h.endTurnLocked()
		h.mu.Unlock()
		if closeOut {
			h.send(wsproto.Transcript(wsproto.DirOut, "", true))
		}
		h.handoff(rest, "detach")
	case voice.EventTranscript:
		if e.Cut != nil {
			return // a correction for the orchestrator, not a caption
		}
		if e.Dir == voice.DirOut {
			h.mu.Lock()
			h.outOpen = !e.Final
			h.turnOut += e.Text
			h.mu.Unlock()
		}
		h.send(wsproto.Transcript(e.Dir.String(), e.Text, e.Final))
	case voice.EventError:
		if e.Err != nil && !h.voiceAccountError(e.Err) {
			h.send(wsproto.Error(e.Err.Error()))
		}
	}
}

// endTurnLocked forgets the model turn's transcript bookkeeping: it
// completed or was cut. Caller holds h.mu.
func (h *hub) endTurnLocked() {
	h.turnOut, h.turnHeard, h.handedOff = "", 0, false
}

// takeUnheardLocked returns the part of the turn in progress that the
// client has not acknowledged and marks the whole turn as handed off, so
// the same text is never handed off twice. "" when no turn is running or
// nothing is left. Caller holds h.mu.
func (h *hub) takeUnheardLocked() string {
	if h.turnOut == "" {
		return ""
	}
	rest := strings.TrimSpace(h.turnOut[h.turnHeard:])
	h.turnHeard, h.handedOff = len(h.turnOut), true
	return rest
}

// handoff pushes the unheard rest of a model turn (dev/reference/ws-contract.md
// "Mid-turn handoff"): the voice moved on (reason replaced or detach)
// while the model was speaking, so the next client would never hear it.
// The push goes through the session's push queue like any spoken push: it
// is held while no client is attached (voice.push_held, five minutes) and
// said after the model's turn. The chat item keeps the full text: the
// push carries the handoff tag, which /api/conversation skips.
func (h *hub) handoff(rest, reason string) {
	if rest == "" || h.s.deps.Voice == nil {
		return
	}
	h.s.log.Log(logSource, "web.turn_handoff", "", map[string]any{"reason": reason, "chars": len([]rune(rest))})
	text := "The user did not hear the end of what you were saying, because they switched devices or left. Say the rest of it again, briefly and naturally: " + rest
	if err := h.push(text, voice.UrgencyIdle, map[string]any{voice.TagHandoff: true}); err != nil {
		h.s.log.Log(logSource, "web.push_error", "", map[string]any{"error": err.Error()})
	}
}

// push sends a tagged push to the voice session (a plain one when the
// session takes no tags).
func (h *hub) push(text string, u voice.Urgency, tags map[string]any) error {
	if tp, ok := h.s.deps.Voice.(tagPusher); ok {
		return tp.PushTagged(text, u, tags)
	}
	return h.s.deps.Voice.Push(text, u)
}

// flush drops queued pre-flush audio, fences off epoch, and tells the client
// to drop its buffer. Epoch-tagged flushes are idempotent so a flush barrier
// delivered ahead of newer-epoch audio is not sent a second time when the
// matching EventInterrupted arrives.
func (h *hub) flush(epoch uint64) {
	h.mu.Lock()
	alreadyFlushed := epoch != 0 && epoch <= h.flushedEpoch
	if !alreadyFlushed {
		if epoch > h.flushedEpoch {
			h.flushedEpoch = epoch
		}
		h.s.audio.EndRun()
	}
	c := h.client
	h.mu.Unlock()
	if c == nil {
		return
	}
	if dropped, sent := c.flush(epoch, controlFrame(wsproto.Flush())); sent {
		h.s.log.Log(logSource, "web.client.flush", "", map[string]any{"client_id": c.id, "dropped_audio": dropped})
	}
}

// cancel runs the stop tool and applies its effect to the audio pipe
// (the /ws cancel message and POST /api/voice/stop). via is the tool's
// origin ("ws" or "http").
func (h *hub) cancel(via string) error {
	ctx, cancel := h.s.toolCtx()
	defer cancel()
	res, err := h.s.runTool(ctx, voice.ToolCall{ID: via + "-cancel", Name: supervisor.ToolStop}, via)
	if err != nil {
		return err
	}
	h.afterCancel(res)
	return nil
}

// afterCancel is the stop tool's effect on the audio pipe: stop what is
// playing now, and let the model say the result (an interrupting push,
// which also makes the session emit Interrupted → flush for whatever it
// was saying). Without a voice session the result is shown as a
// transcript so the page has something to display.
func (h *hub) afterCancel(res voice.ToolResult) {
	var ep uint64
	if fa, ok := h.s.deps.Voice.(audioFlusher); ok {
		ep = fa.FlushAudio()
	}
	h.flush(ep)
	if h.s.deps.Voice != nil {
		// Tagged stop: the one reply that stays INTERRUPT even while the
		// model (or the client's playback) counts as speaking.
		if err := h.push(res.Spoken, voice.UrgencyInterrupt, map[string]any{"stop": true}); err != nil {
			h.s.log.Log(logSource, "web.push_error", "", map[string]any{"error": err.Error()})
		}
		return
	}
	h.send(wsproto.Transcript(wsproto.DirOut, res.Spoken, true))
}

// setMuted records the mute state and mirrors it to the session. via
// identifies the control path in web.client.mute ("ws" or "http").
func (h *hub) setMuted(on bool, via string) {
	h.mu.Lock()
	h.muted = on
	h.mu.Unlock()
	h.s.log.Log(logSource, "web.client.mute", "", map[string]any{"muted": on, "via": via})
	if h.s.deps.Voice != nil {
		h.s.deps.Voice.SetMuted(on)
	}
	h.send(h.statusMsg())
}

// setSilence records a silence-gate transition reported by the client and,
// when the gate closed, tells the session the audio stream paused. From a
// client that never sent a speaking message the gate is also its speech
// detector: open means speaking (dev/reference/ws-contract.md "Client speech
// detector").
func (h *hub) setSilence(c *client, m wsproto.Message) {
	on := *m.On
	now := h.s.deps.Now()
	c.mu.Lock()
	c.silent = on
	c.silenceTransitions++
	gateIsDetector := !c.speakingReports
	audioFrames := c.audioFramesIn
	excess, hadPrior := c.noteMonoLocked(now, m.MonoMs)
	c.mu.Unlock()
	if h.current() != c {
		return
	}
	payload := map[string]any{"client_id": c.id, "on": on}
	if on {
		if m.SpeechEndMs != nil {
			payload["speech_end_ms"] = *m.SpeechEndMs
		}
		if m.Seq != nil {
			payload["seq"] = *m.Seq
			payload["audio_frames_in"] = audioFrames
		}
		if m.MonoMs != nil && hadPrior {
			var baseOneWay int64
			if m.RTTMs != nil {
				baseOneWay = int64(*m.RTTMs) / 2
			}
			payload["uplink_lag_ms"] = excess + baseOneWay
		}
	}
	h.s.log.Log(logSource, "web.client.silence", "", payload)
	if h.inCall() {
		if gateIsDetector {
			h.callSpeaking(!on)
		}
		return
	}
	if on {
		if v, ok := h.s.deps.Voice.(audioEnder); ok {
			v.AudioStreamEnd()
		}
	}
	if gateIsDetector {
		if v, ok := h.s.deps.Voice.(speechReporter); ok {
			v.ClientSpeaking(!on)
		}
	}
}

// setSpeaking records the client's own speech detector (a speaking
// message): from then on it, not the silence gate, is the signal.
func (h *hub) setSpeaking(c *client, on bool) {
	c.mu.Lock()
	c.speakingReports = true
	c.mu.Unlock()
	if h.current() != c {
		return
	}
	h.s.log.Log(logSource, "web.client.speaking", "", map[string]any{"client_id": c.id, "on": on})
	if h.callSpeaking(on) {
		return
	}
	if v, ok := h.s.deps.Voice.(speechReporter); ok {
		v.ClientSpeaking(on)
	}
}

// setPlayback forwards a client playback report to the session, which
// logs it (voice.playback) with the run it describes.
func (h *hub) setPlayback(c *client, state string, playedMs int) {
	c.mu.Lock()
	c.playbackReports++
	c.playing = state == voice.PlaybackStarted
	c.mu.Unlock()
	h.mu.Lock()
	active := h.client == c
	if active && state == voice.PlaybackDrained {
		// The client played everything it was sent: the turn's text so
		// far was heard (the handoff's acknowledged position).
		h.turnHeard = len(h.turnOut)
	}
	h.mu.Unlock()
	if !active || h.onHold() {
		return
	}
	if v, ok := h.s.deps.Voice.(playbackReporter); ok {
		v.ClientPlayback(state, playedMs)
	}
}

// clientDrain logs a client drain message (dev/reference/ws-contract.md
// "Feedback and drains"). Diagnostic only: "speaking" and the playback
// run stay with the playback reports. skew_ms is the daemon's receive
// time minus the client's at: message latency plus clock offset.
func (h *hub) clientDrain(c *client, m wsproto.Message) {
	p := map[string]any{"client_id": c.id, "at": m.At, "buffer_ms": *m.BufferMs, "played_ms": *m.PlayedMs}
	if m.ReceivedMs != nil {
		p["received_ms"] = *m.ReceivedMs
	}
	if m.Reason != "" {
		p["reason"] = m.Reason
	}
	if at, err := time.Parse(time.RFC3339Nano, m.At); err == nil {
		p["skew_ms"] = h.s.deps.Now().Sub(at).Milliseconds()
	}
	h.s.log.Log(logSource, "web.client.drain", "", p)
}

// shutdown closes the client with a final status (daemon stopping).
func (h *hub) shutdown(reason string) {
	c := h.current()
	if c == nil {
		return
	}
	c.enqueue(controlFrame(h.closedStatus(reason)))
	c.closeAfterFlush(websocket.StatusGoingAway, reason)
}

// frame is one outbound WebSocket message.
type frame struct {
	binary bool
	data   []byte
	// close, when set, closes the connection after the queue drained.
	close  bool
	code   websocket.StatusCode
	reason string
	// at is when the frame was enqueued (set by enqueue if zero), used to
	// measure how long an audio frame waited in the per-client queue
	// before writeLoop sent it (web.client.stats send_wait_*).
	at time.Time
	// audioSeq is an audio frame's number in the server's AudioLog
	// (0: not recorded), so writeLoop can note when it went out.
	audioSeq uint64
	// epoch is the voice interrupt epoch of a binary audio frame.
	epoch uint64
}

func controlFrame(m wsproto.Message) frame {
	b, err := m.Encode()
	if err != nil {
		b = []byte(`{"type":"error","message":"encode failure"}`)
	}
	return frame{data: b}
}

// client is one browser connection: a reader (the handler goroutine) and
// a writer draining a bounded queue.
type client struct {
	h      *hub
	id     int
	conn   *websocket.Conn
	remote string
	max    int
	start  time.Time

	mu           sync.Mutex
	queue        []frame
	flushedEpoch uint64
	closing      bool
	notify       chan struct{}
	done         chan struct{}
	once         sync.Once

	// counters (under mu)
	framesIn, framesOut   int
	audioFramesIn         int
	bytesIn, bytesOut     int
	droppedAudio, dropped int // dropped = total drops, for throttling
	mutedDrops            int
	// skew-free uplink lag tracking (under mu): minMonoOffset is the
	// smallest observed (server_mono_ms - client_mono_ms) on this socket.
	hasMonoOffset bool
	minMonoOffset int64
	// silence gate, as reported by the client (silence messages and the
	// counters carried by its pings)
	silent             bool
	silenceTransitions int
	// speakingReports: the client sent a speaking message, so its
	// silence gate no longer stands in for its speech detector.
	speakingReports bool
	// playbackReports counts playback messages (web.client.stats).
	playbackReports int
	gatedFrames     int
	peak            int
	// playback stats reported by the browser's jitter buffer (Player in
	// audio-util.js), carried on ping messages.
	underruns int
	drains    int
	bufferMs  int
	// rate / stretchedMs: the time-stretch's current playback rate and
	// the wall-clock ms played at a rate other than 1.0 (ping rate,
	// stretched_ms).
	rate        float64
	stretchedMs int
	// playbackAt is when a ping last carried the playback counters: the
	// page pings every few seconds while statsLoop logs on its own
	// interval, so web.client.stats reports their age (playback_age_ms)
	// rather than passing a stale sample off as current (2026-09-24
	// 18:21:30–40: one 15 s-old sample of buffer_ms 3155 read as a
	// player frozen for 15 s). audioState is the page's AudioContext
	// state from the same ping.
	playbackAt time.Time
	audioState string
	// aec is the client's microphone echo cancellation from its ping
	// ("true", "false", "unknown"; empty: never reported).
	aec string
	// playing: its player has sound, by its playback reports.
	playing bool
	// device is the paired device it is ("local" for this computer), and
	// knowsCalls what its client-ready said.
	device     string
	knowsCalls bool
	app        bool // an app of ours, which cancels the echo and does not report aec
	// hs is the protocol handshake (handshake.go).
	hs handshake
	// screen is the client's one agent-window subscription (screen.go).
	screen *screenSub
	// visible / voiceScreen: the client's last visibility report
	// (cards.go); visReported once it sent one.
	visible, voiceScreen, visReported bool
	// pendingAttach: another client was attached when this one
	// connected, so it replaces that one only once its handshake is
	// accepted. firstStatus is the status it was sent on connect.
	pendingAttach bool
	firstStatus   []byte
	// gone (under hub.mu): the connection ended; never attach it.
	gone bool
	// sendWaits is a bounded rolling window of how long recent audio
	// frames waited in the outbound queue before writeLoop sent them
	// (ms), for web.client.stats send_wait_p95_ms / send_wait_max_ms.
	sendWaits []float64
}

// sendWaitWindow bounds the rolling window of recorded audio send-wait
// samples (recent behaviour matters more than the whole connection's).
const sendWaitWindow = 200

// recordSendWait appends one audio frame's queue-wait duration (ms).
func (c *client) recordSendWait(ms float64) {
	c.mu.Lock()
	c.sendWaits = append(c.sendWaits, ms)
	if len(c.sendWaits) > sendWaitWindow {
		c.sendWaits = c.sendWaits[len(c.sendWaits)-sendWaitWindow:]
	}
	c.mu.Unlock()
}

// sendWaitStats returns the max and p95 (nearest-rank) of the current
// rolling window, or (0, 0) if empty. Caller must not hold c.mu.
func (c *client) sendWaitStats() (maxMS, p95MS float64) {
	c.mu.Lock()
	n := len(c.sendWaits)
	if n == 0 {
		c.mu.Unlock()
		return 0, 0
	}
	sorted := make([]float64, n)
	copy(sorted, c.sendWaits)
	c.mu.Unlock()
	sort.Float64s(sorted)
	maxMS = sorted[n-1]
	idx := int(math.Ceil(0.95*float64(n))) - 1
	if idx < 0 {
		idx = 0
	}
	p95MS = sorted[idx]
	return maxMS, p95MS
}

func newClient(h *hub, conn *websocket.Conn, remote string, maxQueue int) *client {
	return &client{h: h, conn: conn, remote: remote, max: maxQueue, start: h.s.deps.Now(), notify: make(chan struct{}, 1), done: make(chan struct{})}
}

// noteMonoLocked updates the minimum observed (server_mono_ms - client_mono_ms)
// offset on this connection and returns the excess delay above that baseline.
// Comparing elapsed ms since c.start against client mono_ms keeps uplink_lag_ms
// completely immune to wall-clock skew and NTP jumps. Caller holds c.mu.
func (c *client) noteMonoLocked(now time.Time, monoMs *int64) (excessMS int64, hadPrior bool) {
	if monoMs == nil {
		return 0, false
	}
	offset := now.Sub(c.start).Milliseconds() - *monoMs
	if !c.hasMonoOffset {
		c.hasMonoOffset = true
		c.minMonoOffset = offset
		return 0, false
	}
	if offset < c.minMonoOffset {
		c.minMonoOffset = offset
	}
	return max(int64(0), offset-c.minMonoOffset), true
}

// enqueue adds f to the outbound queue, dropping the oldest audio frame
// (or the oldest frame of any kind) when the queue is full.
func (c *client) enqueue(f frame) {
	if f.at.IsZero() {
		f.at = c.h.s.deps.Now()
	}
	c.mu.Lock()
	bp, ok := c.enqueueLocked(f)
	c.mu.Unlock()
	if bp > 0 {
		c.h.s.log.Log(logSource, "web.client.backpressure", "", map[string]any{"client_id": c.id, "dropped": bp, "queue": c.max})
	}
	if !ok {
		return
	}
	select {
	case c.notify <- struct{}{}:
	default:
	}
}

// enqueueLocked appends f to c.queue while holding c.mu. If backpressure
// drops a frame that should be logged, bpDropped > 0 is returned so the
// caller can log after releasing c.mu.
func (c *client) enqueueLocked(f frame) (bpDropped int, enqueued bool) {
	if c.closing && !f.close {
		return 0, false
	}
	if f.binary && f.epoch != 0 && f.epoch <= c.flushedEpoch {
		return 0, false
	}
	if len(c.queue) >= c.max {
		idx := 0
		for i, q := range c.queue {
			if q.binary {
				idx = i
				break
			}
		}
		if c.queue[idx].binary {
			c.droppedAudio++
		}
		c.dropped++
		c.queue = append(c.queue[:idx], c.queue[idx+1:]...)
		if c.dropped == 1 || c.dropped%backpressureEvery == 0 {
			bpDropped = c.dropped
		}
	}
	c.queue = append(c.queue, f)
	return bpDropped, true
}

// flush atomically advances the client's flushed audio epoch, drops queued
// pre-flush audio frames while preserving newer-epoch frames behind the
// barrier, and enqueues ctrl ahead of any newer-epoch audio.
func (c *client) flush(epoch uint64, ctrl frame) (int, bool) {
	if ctrl.at.IsZero() {
		ctrl.at = c.h.s.deps.Now()
	}
	c.mu.Lock()
	n, bp, ok := c.flushLocked(epoch, ctrl)
	c.mu.Unlock()
	if bp > 0 {
		c.h.s.log.Log(logSource, "web.client.backpressure", "", map[string]any{"client_id": c.id, "dropped": bp, "queue": c.max})
	}
	if ok {
		select {
		case c.notify <- struct{}{}:
		default:
		}
	}
	return n, ok
}

func (c *client) flushLocked(epoch uint64, ctrl frame) (n, bp int, ok bool) {
	if ctrl.at.IsZero() {
		ctrl.at = c.h.s.deps.Now()
	}
	if epoch != 0 && epoch <= c.flushedEpoch {
		return 0, 0, false
	}
	if epoch > c.flushedEpoch {
		c.flushedEpoch = epoch
	}
	kept := make([]frame, 0, len(c.queue)+1)
	inserted := false
	canSendCtrl := !c.closing || ctrl.close
	for _, f := range c.queue {
		if f.binary {
			if epoch == 0 || f.epoch == 0 || f.epoch <= epoch {
				n++
				continue
			}
			if !inserted && canSendCtrl {
				kept = append(kept, ctrl)
				inserted = true
			}
		}
		kept = append(kept, f)
	}
	if inserted {
		c.queue = kept
		if len(c.queue) > c.max {
			idx := 0
			for i, q := range c.queue {
				if q.binary {
					idx = i
					break
				}
			}
			if c.queue[idx].binary {
				c.droppedAudio++
			}
			c.dropped++
			c.queue = append(c.queue[:idx], c.queue[idx+1:]...)
			if c.dropped == 1 || c.dropped%backpressureEvery == 0 {
				bp = c.dropped
			}
		}
		ok = true
	} else {
		c.queue = kept
		bp, ok = c.enqueueLocked(ctrl)
	}
	return n, bp, ok
}

// closeAfterFlush lets queued frames go out, then closes.
func (c *client) closeAfterFlush(code websocket.StatusCode, reason string) {
	c.mu.Lock()
	c.closing = true
	c.mu.Unlock()
	// Nothing more is sent to a closing client: its window stops now.
	c.stopScreen("closed")
	c.enqueue(frame{close: true, code: code, reason: reason})
}

// writeLoop drains the queue until the connection closes.
func (c *client) writeLoop() {
	for {
		select {
		case <-c.done:
			return
		case <-c.notify:
		}
		for {
			c.mu.Lock()
			if len(c.queue) == 0 {
				c.mu.Unlock()
				break
			}
			f := c.queue[0]
			c.queue = c.queue[1:]
			c.mu.Unlock()
			if f.close {
				_ = c.conn.Close(f.code, f.reason)
				return
			}
			typ := websocket.MessageText
			if f.binary {
				typ = websocket.MessageBinary
				if !f.at.IsZero() {
					wait := float64(c.h.s.deps.Now().Sub(f.at)) / float64(time.Millisecond)
					if wait < 0 {
						wait = 0
					}
					c.recordSendWait(wait)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), wsWriteTimeout)
			err := c.conn.Write(ctx, typ, f.data)
			cancel()
			if err != nil {
				_ = c.conn.CloseNow()
				return
			}
			if f.audioSeq != 0 {
				c.h.s.audio.Sent(f.audioSeq, c.h.s.deps.Now())
			}
			c.mu.Lock()
			c.framesOut++
			c.bytesOut += len(f.data)
			c.mu.Unlock()
		}
	}
}

// readLoop handles inbound frames until the connection ends; it returns
// the disconnect reason.
func (c *client) readLoop(ctx context.Context) string {
	for {
		typ, data, err := c.conn.Read(ctx)
		if err != nil {
			var ce websocket.CloseError
			switch {
			case errors.As(err, &ce):
				if ce.Reason != "" {
					return ce.Reason
				}
				return ce.Code.String()
			case ctx.Err() != nil:
				return "request cancelled"
			default:
				return "read error: " + err.Error()
			}
		}
		c.mu.Lock()
		c.framesIn++
		c.bytesIn += len(data)
		closing := c.closing
		c.mu.Unlock()
		if closing {
			// Replaced, shutting down or refused (protocol_too_old):
			// nothing more reaches the session.
			continue
		}
		if typ == websocket.MessageBinary {
			c.onAudio(data)
			continue
		}
		c.onControl(data)
	}
}

// onAudio forwards a microphone frame to the session.
func (c *client) onAudio(data []byte) {
	if !c.readyOrRefuse("first_frame") {
		return
	}
	h := c.h
	c.mu.Lock()
	c.audioFramesIn++
	c.mu.Unlock()
	h.mu.Lock()
	active := h.client == c
	muted := h.muted
	h.mu.Unlock()
	if !active {
		return
	}
	if muted || h.s.deps.Voice == nil {
		c.mu.Lock()
		c.mutedDrops++
		c.mu.Unlock()
		return
	}
	if h.callMic(c, data) {
		return
	}
	if err := h.s.deps.Voice.SendAudio(data); err != nil {
		c.enqueue(controlFrame(wsproto.Error("audio: " + err.Error())))
	}
}

// onControl routes one JSON control message.
func (c *client) onControl(data []byte) {
	h := c.h
	m, err := wsproto.Parse(data)
	if err == nil && m.Type == wsproto.TypeClientReady {
		c.onClientReady(m)
		return
	}
	if !c.readyOrRefuse("first_frame") {
		return
	}
	if err != nil {
		c.enqueue(controlFrame(wsproto.Error(err.Error())))
		return
	}
	switch m.Type {
	case wsproto.TypePing:
		c.mu.Lock()
		if m.GatedFrames != nil {
			c.gatedFrames = *m.GatedFrames
		}
		if m.Peak != nil {
			c.peak = *m.Peak
		}
		if m.Underruns != nil {
			c.underruns = *m.Underruns
		}
		if m.Drains != nil {
			c.drains = *m.Drains
		}
		if m.BufferMs != nil {
			c.bufferMs = *m.BufferMs
		}
		if m.Rate != nil {
			c.rate = *m.Rate
		}
		if m.StretchedMs != nil {
			c.stretchedMs = *m.StretchedMs
		}
		if m.BufferMs != nil {
			c.playbackAt = c.h.s.deps.Now()
		}
		if m.AudioState != "" {
			c.audioState = m.AudioState
		}
		if wsproto.ValidAEC(m.AEC) {
			c.aec = m.AEC
		}
		_, _ = c.noteMonoLocked(c.h.s.deps.Now(), m.MonoMs)
		c.mu.Unlock()
		c.enqueue(controlFrame(wsproto.Pong()))
	case wsproto.TypeMute:
		if h.current() == c {
			h.setMuted(*m.On, "ws")
		}
	case wsproto.TypeSilence:
		h.setSilence(c, m)
	case wsproto.TypeSpeaking:
		h.setSpeaking(c, *m.On)
	case wsproto.TypePlayback:
		played := 0
		if m.PlayedMs != nil {
			played = *m.PlayedMs
		}
		h.setPlayback(c, m.State, played)
	case wsproto.TypeDrain:
		h.clientDrain(c, m)
	case wsproto.TypeScreenSubscribe:
		c.subscribeScreen(m.PaneID)
	case wsproto.TypeScreenUnsubscribe:
		c.stopScreen("unsubscribe")
	case wsproto.TypeVisibility:
		c.setVisibility(*m.Visible, m.VoiceScreen != nil && *m.VoiceScreen)
	case wsproto.TypeCancel:
		if err := h.cancel("ws"); err != nil {
			c.enqueue(controlFrame(wsproto.Error("cancel: " + err.Error())))
		}
	case wsproto.TypeText:
		if h.s.deps.Voice != nil {
			h.s.log.Log(logSource, "web.utterance", "", map[string]any{"text": m.Text, "via": "voice", "client_id": c.id})
			h.s.typed(m.Text)
			if err := h.s.deps.Voice.SendText(m.Text); err != nil {
				c.enqueue(controlFrame(wsproto.Error("text: " + err.Error())))
			}
			return
		}
		// Echo the utterance first so the page shows it before the reply.
		c.enqueue(controlFrame(wsproto.Transcript(wsproto.DirIn, m.Text, true)))
		ctx, cancel := h.s.toolCtx()
		call, res, err := h.s.routeUtterance(ctx, m.Text)
		cancel()
		if err != nil {
			c.enqueue(controlFrame(wsproto.Error(err.Error())))
			return
		}
		if call.Name == supervisor.ToolStop {
			return // afterCancel already flushed and spoke the result
		}
		c.enqueue(controlFrame(wsproto.Transcript(wsproto.DirOut, res.Spoken, true)))
	default:
		// Server→client types arriving from the client.
		c.enqueue(controlFrame(wsproto.Error("unexpected message type " + m.Type)))
	}
}

// statsLoop logs web.client.stats with the counters every interval while
// the client is attached, so "muting sends zero frames" can be read off
// the event log without disconnecting (plan §9 WP6).
func (c *client) statsLoop(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-t.C:
			payload := c.counters()
			if vs, ok := c.h.s.deps.Voice.(voiceStatser); ok {
				for k, v := range vs.VoiceStats() {
					payload[k] = v
				}
			}
			c.h.s.log.Log(logSource, "web.client.stats", "", payload)
		}
	}
}

// counters snapshots the frame counters for an event payload.
func (c *client) counters() map[string]any {
	maxWait, p95Wait := c.sendWaitStats()
	now := c.h.s.deps.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]any{
		"client_id": c.id,
		"frames_in": c.framesIn, "bytes_in": c.bytesIn, "frames_out": c.framesOut, "bytes_out": c.bytesOut,
		"dropped_audio": c.droppedAudio, "muted_drops": c.mutedDrops, "queued": len(c.queue),
		"silent": c.silent, "silence_transitions": c.silenceTransitions, "gated_frames": c.gatedFrames, "peak": c.peak,
		"playback_reports": c.playbackReports,
		"underruns":        c.underruns, "drains": c.drains, "buffer_ms": c.bufferMs,
		"rate": c.rate, "stretched_ms": c.stretchedMs,
		"send_wait_max_ms": round1(maxWait), "send_wait_p95_ms": round1(p95Wait),
		"dur_ms": now.Sub(c.start).Milliseconds(),
	}
	// Absent until the first ping with playback counters: the zeros
	// above are then placeholders, not a measurement.
	if !c.playbackAt.IsZero() {
		out["playback_age_ms"] = now.Sub(c.playbackAt).Milliseconds()
	}
	if c.audioState != "" {
		out["audio_state"] = c.audioState
	}
	if c.aec != "" {
		out["aec"] = c.aec
	}
	return out
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// finish logs the disconnect and stops the writer. Safe to call twice.
func (c *client) finish(reason string) {
	c.once.Do(func() {
		c.stopScreen("disconnect")
		close(c.done)
		_ = c.conn.CloseNow()
		payload := c.counters()
		payload["remote"] = c.remote
		payload["reason"] = reason
		c.h.s.log.Log(logSource, "web.client.disconnect", "", payload)
	})
}
