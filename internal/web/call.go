package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
)

// Voice calls to an agent (dev/reference/ws-contract.md "Voice calls", feature
// voice-call). The rules and the state are internal/voicecall's. Here are the
// routes, and the hub as its Phone: during a call the client's sound goes to the
// agent and not to the voice session, and only the agent's sound goes to the
// client. The session is told that no client is there, which it knows from every
// time the phone is away.

const (
	holdPoll = 50 * time.Millisecond // while the front desk finishes its sentence
	callWait = 15 * time.Second      // for the checks of a call
	// maxCallFrame keeps a long frame of the agent below what clients take as one
	// message.
	maxCallFrame = 1 << 18
)

// hubCall is the hub's side of a call. hold and epoch are under hub.mu.
type hubCall struct {
	hold bool // the front desk is on hold
	// epoch is that of the agent's sound now: each Clear begins a new one.
	epoch uint64
	// clientMu keeps what Calls is told of the client in order.
	clientMu sync.Mutex
}

// callPhone is the hub as the calls see it.
type callPhone struct{ h *hub }

var _ voicecall.Phone = callPhone{}

// Hold implements voicecall.Phone. The session counts as speaking until the
// client has played its sentence.
func (p callPhone) Hold(ctx context.Context) {
	h := p.h
	for h.s.deps.Voice.Speaking() && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-time.After(holdPoll):
		}
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return // no call after all: the front desk goes on
	}
	if ctx.Err() != nil { // it talks on: cut it
		h.flush(h.newVoiceEpoch())
	}
	h.mu.Lock()
	h.call.hold, h.call.epoch = true, voice.NextAudioEpoch()
	h.mu.Unlock()
	h.tellAttached()
}

// Release implements voicecall.Phone.
func (p callPhone) Release() {
	h := p.h
	if !h.onHold() {
		return
	}
	if c := h.current(); c != nil && !c.knows() {
		p.Clear() // it took the voice, and is not to hear the rest of the agent
	}
	// The epochs of the call are newer than that of the session, whose sound
	// would be taken for flushed.
	h.newVoiceEpoch()
	h.mu.Lock()
	h.call.hold = false
	h.mu.Unlock()
	h.tellAttached()
}

// newVoiceEpoch drops what the session has queued and returns its epoch.
func (h *hub) newVoiceEpoch() uint64 {
	if fa, ok := h.s.deps.Voice.(audioFlusher); ok {
		return fa.FlushAudio()
	}
	return 0
}

// Play implements voicecall.Phone.
func (p callPhone) Play(pcm []byte) {
	h := p.h
	h.mu.Lock()
	c, epoch := h.client, h.call.epoch
	h.mu.Unlock()
	if c == nil || !c.knows() {
		return // perhaps it took the voice just now
	}
	for len(pcm) > 0 {
		n := min(len(pcm), maxCallFrame)
		seq := h.s.audio.Arrived(h.s.deps.Now(), n)
		c.enqueue(frame{binary: true, data: pcm[:n], audioSeq: seq, epoch: epoch})
		pcm = pcm[n:]
	}
}

// Clear implements voicecall.Phone.
func (p callPhone) Clear() {
	h := p.h
	h.mu.Lock()
	old := h.call.epoch
	h.call.epoch = voice.NextAudioEpoch()
	h.mu.Unlock()
	h.flush(old)
}

// Show implements voicecall.Phone.
func (p callPhone) Show(call voicecall.Call) {
	c := p.h.current()
	if c == nil {
		return
	}
	if call.State == voicecall.StateDesk && voicecall.Chosen(call.Reason) && p.h.onHold() {
		p.Clear() // the button is quicker than what the phone still has to play
	}
	if c.knows() {
		c.enqueue(controlFrame(wsproto.CallFrame(call)))
	}
}

// knows: the client said that it knows calls.
func (c *client) knows() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.knowsCalls
}

func (h *hub) onHold() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.call.hold
}

// tellAttached tells the session whether a client is there for it. Each caller
// has changed the client or the hold before; the last one tells what is so.
func (h *hub) tellAttached() {
	ca, ok := h.s.deps.Voice.(clientAttacher)
	if !ok {
		return
	}
	h.attachMu.Lock()
	defer h.attachMu.Unlock()
	h.mu.Lock()
	there := h.client != nil && !h.call.hold
	h.mu.Unlock()
	ca.ClientAttached(there)
}

// callClientReady: c's client-ready was accepted.
func (h *hub) callClientReady(c *client) {
	if h.s.deps.Calls == nil {
		return
	}
	h.call.clientMu.Lock()
	defer h.call.clientMu.Unlock()
	if h.current() == c {
		h.s.deps.Calls.Attached(c.knows())
	}
}

// callClientGone: the attached client went away.
func (h *hub) callClientGone() {
	if h.s.deps.Calls == nil {
		return
	}
	h.call.clientMu.Lock()
	defer h.call.clientMu.Unlock()
	if h.current() == nil {
		h.s.deps.Calls.Lost()
	}
}

// inCall: the client's sound is not the front desk's, from the start of a call
// until the front desk is back.
func (h *hub) inCall() bool { return h.s.deps.Calls != nil && h.s.deps.Calls.Mic(nil) }

// callMic gives the client's sound to the call; false: there is none. A browser
// that does not say that it cancels the echo is not heard while it plays, or the
// agent would hear itself.
func (h *hub) callMic(c *client, pcm []byte) bool {
	if h.s.deps.Calls == nil {
		return false
	}
	c.mu.Lock()
	if c.playing && !c.app && c.aec != wsproto.AECOn {
		pcm = nil
	}
	c.mu.Unlock()
	return h.s.deps.Calls.Mic(pcm)
}

// callSpeaking gives the client's speech detector to the call, as callMic.
func (h *hub) callSpeaking(on bool) bool {
	if !h.inCall() {
		return false
	}
	h.s.deps.Calls.Speaking(on)
	return true
}

// callOffer is an agent's "call" in /api/state.
func (s *Server) callOffer(ctx context.Context, a state.Agent) *voicecall.Offer {
	h, ok := s.deps.Supervisor.(interface {
		CallOffer(context.Context, state.Agent) *voicecall.Offer
	})
	if s.deps.Calls == nil || !ok {
		return nil
	}
	return h.CallOffer(ctx, a)
}

// reasonPaired refuses this computer itself: an agent on it could call, or agree,
// in the person's name.
const reasonPaired = "proof_required"

func isPaired(device string) bool { return device != "" && device != localDevice }

func paired(w http.ResponseWriter, r *http.Request) bool {
	if isPaired(deviceOf(r)) {
		return true
	}
	writeJSON(w, http.StatusForbidden, voicecall.Refusal{Reason: reasonPaired, Text: "Only a paired device can do this. Pair this browser, or use the app."})
	return false
}

func (s *Server) callsOr503(w http.ResponseWriter) bool {
	if s.deps.Calls == nil {
		writeError(w, http.StatusServiceUnavailable, "voice calls are not available")
		return false
	}
	return true
}

// handleCall is POST /api/agents/{pane_id}/call.
func (s *Server) handleCall(w http.ResponseWriter, r *http.Request) {
	if !s.callsOr503(w) || !paired(w, r) {
		return
	}
	pane, dev := r.PathValue("pane_id"), deviceOf(r)
	var call voicecall.Call
	var err error
	if c := s.hub.current(); c == nil || c.device != dev {
		err = voicecall.Refuse(voicecall.RefuseNoVoice)
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), callWait)
		call, err = s.deps.Calls.Start(ctx, pane, dev, voicecall.ViaAgent)
		cancel()
	}
	var refusal *voicecall.Refusal
	switch {
	case err == nil:
		writeJSON(w, http.StatusAccepted, call)
	case errors.As(err, &refusal):
		s.log.Log(logSource, "web.call_refused", pane, map[string]any{"reason": refusal.Reason, "device_id": dev})
		writeJSON(w, voicecall.RefusalStatus, refusal)
	case errors.Is(err, supervisor.ErrNoSuchAgent):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusBadGateway, err.Error())
	}
}

// handleCallEnd is POST /api/call/end. Any device may hang up, this computer too.
func (s *Server) handleCallEnd(w http.ResponseWriter, r *http.Request) {
	if !s.callsOr503(w) {
		return
	}
	var req voicecall.EndRequest
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, `want {"id": "…"}`)
		return
	}
	s.deps.Calls.End(req.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// mayAgree says whether r may change voice_calls. Agreeing is the person's own
// act on a paired device; taking it back is open to this computer too.
func (s *Server) mayAgree(w http.ResponseWriter, r *http.Request, on bool) bool {
	return s.callsOr503(w) && (!on || paired(w, r))
}

func (s *Server) agree(w http.ResponseWriter, r *http.Request, on bool) bool {
	err := s.deps.Calls.Agree(deviceOf(r), on)
	s.log.Log(logSource, "web.voice_calls", "", map[string]any{"on": on, "device_id": deviceOf(r), "ok": err == nil})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "voice calls could not be changed: "+err.Error())
		return false
	}
	return true
}
