package web

import (
	"fmt"
	"slices"
	"time"

	"github.com/coder/websocket"

	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// The /ws protocol handshake (dev/reference/ws-contract.md "Protocol version and
// handshake"). Every client sends client-ready as its first frame and the
// daemon answers bot-ready. A client whose first frame is anything else
// predates the handshake: it is refused like a client below the minimum
// protocol. One that sends nothing for Deps.HandshakeTimeout may be a
// current app that was suspended: it is closed, and connects again.

// unreadyProtocol is the protocol a client that skipped client-ready is
// refused as: older than every protocol the daemon serves.
const unreadyProtocol = 0

// handshake is a client's handshake state, under client.mu.
type handshake struct {
	// resolved: a client-ready arrived, or the client was refused for
	// skipping it.
	resolved bool
	protocol int
	timer    *time.Timer
}

// features lists the optional parts of the contract this daemon serves
// right now (bot-ready "features").
func (s *Server) features() []string {
	f := []string{wsproto.FeaturePlayback, wsproto.FeatureSpeaking, wsproto.FeatureSilence}
	if s.deps.VoiceSwitch != nil {
		f = append(f, wsproto.FeatureProvider)
	}
	f = append(f, wsproto.FeatureHistory)
	if s.deps.Files {
		f = append(f, wsproto.FeatureFiles)
	}
	if s.deps.Voice != nil {
		f = append(f, wsproto.FeatureVoiceCommand)
	}
	if s.deps.Push != nil {
		f = append(f, wsproto.FeaturePush)
	}
	if s.deps.Brain != nil {
		f = append(f, wsproto.FeatureModels)
	}
	if s.deps.Supervisor != nil {
		f = append(f, wsproto.FeatureScreen, wsproto.FeatureScreenANSI, wsproto.FeatureChat, wsproto.FeatureSearch, wsproto.FeatureSlashCommands)
		if _, ok := s.deps.Supervisor.(AgentActions); ok {
			f = append(f, wsproto.FeatureAgentActions, wsproto.FeatureAgentModel, wsproto.FeatureAgentReopen, wsproto.FeatureNewAgentAttachments)
			if s.deps.HerdrMode != "mock" { // a demo shows nothing of the person's own
				f = append(f, wsproto.FeatureAgentEarlier)
			}
			if s.deps.PlanUsage != nil {
				f = append(f, wsproto.FeaturePlanUsage)
				if s.deps.UsageKinds != nil {
					f = append(f, wsproto.FeatureUsagePage)
				}
			}
		}
		if _, ok := s.deps.Supervisor.(pendingEdits); ok {
			f = append(f, wsproto.FeaturePendingEdit)
		}
		if _, ok := s.deps.Supervisor.(HeldMessages); ok {
			f = append(f, wsproto.FeatureHeldMessage)
		}
		if _, ok := s.deps.Supervisor.(PlanSource); ok {
			f = append(f, wsproto.FeatureAgentPlan)
		}
		if _, ok := s.deps.Supervisor.(RunningSource); ok {
			f = append(f, wsproto.FeatureAgentRunning, wsproto.FeatureUsageLimit)
		}
		if a, ok := s.deps.Supervisor.(Attention); ok {
			if a.HasAttention() {
				f = append(f, wsproto.FeatureAttention)
			}
			if a.HasSpaceMutes() {
				f = append(f, wsproto.FeatureSpaceMute)
			}
		}
		if _, ok := s.laterHost(); ok {
			f = append(f, wsproto.FeatureAgentLater)
		}
	}
	if _, ok := s.cardHost(); ok {
		f = append(f, wsproto.FeatureCards)
	}
	f = append(f, wsproto.FeatureFolders, wsproto.FeatureFoldersCreate)
	if s.term.available() {
		f = append(f, wsproto.FeatureTerm)
	}
	if s.deps.Plans != nil {
		f = append(f, wsproto.FeaturePlans)
	}
	if s.deps.Projects != nil {
		f = append(f, wsproto.FeatureProjects, wsproto.FeatureProjectGoalOptional, wsproto.FeatureProjectSuggest, wsproto.FeatureProjectThreadSay)
	}
	if s.deps.Calls != nil {
		f = append(f, wsproto.FeatureVoiceCall)
	}
	return append(f, wsproto.FeatureFeedback)
}

// startHandshake arms the handshake timer for a new client.
func (c *client) startHandshake(timeout time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hs.timer = time.AfterFunc(timeout, func() { _ = c.readyOrRefuse("timeout") })
}

// stopHandshake disarms the handshake timer (the connection ended).
func (c *client) stopHandshake() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hs.timer != nil {
		c.hs.timer.Stop()
	}
}

// readyOrRefuse reports whether the client's handshake is done, so the
// frame that prompted it may be handled. A client that has not sent
// client-ready is refused here: why is "timeout" (nothing within
// HandshakeTimeout) or "first_frame" (it sent something else first).
func (c *client) readyOrRefuse(why string) bool {
	c.mu.Lock()
	if c.hs.resolved {
		c.mu.Unlock()
		return true
	}
	c.hs.resolved, c.hs.protocol = true, unreadyProtocol
	if c.hs.timer != nil {
		c.hs.timer.Stop()
	}
	closed := c.closing
	c.mu.Unlock()
	if closed {
		return false
	}
	ok := false
	if why == "timeout" {
		// Not too old, as far as anyone knows: no such words, and a close
		// after which the apps and the page connect again by themselves.
		c.closeAfterFlush(websocket.StatusTryAgainLater, "no client-ready in time: connect again")
	} else {
		ok = c.checkProtocol(unreadyProtocol)
	}
	c.h.s.log.Log(logSource, "web.client.hello", "", map[string]any{
		"client_id": c.id, "protocol": unreadyProtocol, "client": nil, "why": why, "accepted": ok,
	})
	return ok
}

// onClientReady answers a client-ready: bot-ready when its protocol is
// served, otherwise the rejection. A second client-ready on the same
// connection is ignored.
func (c *client) onClientReady(m wsproto.Message) {
	c.mu.Lock()
	if c.hs.resolved {
		c.mu.Unlock()
		return
	}
	c.hs.resolved, c.hs.protocol = true, *m.Protocol
	if c.hs.timer != nil {
		c.hs.timer.Stop()
	}
	_, _ = c.noteMonoLocked(c.h.s.deps.Now(), m.MonoMs)
	// Any program on this computer can connect here. It must not go on with a
	// call of the person's, so only a paired device takes one over (call.go).
	c.knowsCalls = isPaired(c.device) && slices.Contains(m.Features, wsproto.FeatureVoiceCall)
	c.app = m.Client != nil && (m.Client.Platform == "ios" || m.Client.Platform == "macos")
	c.mu.Unlock()
	var info any
	if m.Client != nil {
		info = map[string]any{"name": m.Client.Name, "version": m.Client.Version, "platform": m.Client.Platform}
	}
	ok := c.checkProtocol(*m.Protocol)
	c.h.s.log.Log(logSource, "web.client.hello", "", map[string]any{"client_id": c.id, "protocol": *m.Protocol, "client": info, "accepted": ok})
	if !ok {
		return
	}
	c.attachIfPending()
	c.h.setClientInfo(c, m.Client)
	// The daemon speaks its own protocol; a newer client steps down to
	// it (or closes, if it cannot).
	features := c.h.s.features()
	if !c.knows() {
		// It gets no call message, and one that is promised it waits for it: until
		// then it does not know who hears it, and sends no sound.
		features = slices.DeleteFunc(slices.Clone(features), func(f string) bool { return f == wsproto.FeatureVoiceCall })
	}
	c.enqueue(controlFrame(wsproto.BotReady(wsproto.ProtocolVersion, c.h.s.deps.MinProtocol, c.h.s.deps.Version, features)))
	c.h.callClientReady(c)
}

// attachIfPending attaches a client that connected while another was
// attached, now that its handshake is accepted: only then does it replace
// that one. It is sent a fresh status if the hub's differs from the one
// it got on connect.
func (c *client) attachIfPending() {
	c.mu.Lock()
	pending := c.pendingAttach
	c.pendingAttach = false
	first := c.firstStatus
	c.mu.Unlock()
	if !pending {
		return
	}
	replaced := c.h.attach(c)
	c.h.s.log.Log(logSource, "web.client.attach", "", map[string]any{"client_id": c.id, "replaced": replaced})
	if now := controlFrame(c.h.statusMsg()); string(now.data) != string(first) {
		c.enqueue(now)
	}
	c.h.sendAccounts(c)
}

// checkProtocol refuses a client below the daemon's minimum: an error a
// person can read (an old app shows it as is), a closed status with
// reason protocol_too_old, and a close with CloseProtocolUnsupported.
// It reports whether the protocol is served.
func (c *client) checkProtocol(protocol int) bool {
	min := c.h.s.deps.MinProtocol
	if protocol >= min {
		return true
	}
	c.enqueue(controlFrame(wsproto.Error(fmt.Sprintf(
		"This app is too old for the Sheepdog on your computer (version %s). Update the app.",
		c.h.s.deps.Version))))
	c.enqueue(controlFrame(c.h.closedStatus(wsproto.ReasonProtocolTooOld)))
	c.closeAfterFlush(websocket.StatusCode(wsproto.CloseProtocolUnsupported),
		fmt.Sprintf("update the app: /ws protocol %d < %d", protocol, min))
	return false
}
