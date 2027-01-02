package supervisor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// A message the user wrote while an agent works, held here until the agent is
// done (dev/reference/ws-contract.md "Held message"). Only the user's own
// screens hold one; then it takes the way of words they type (windowPrompt).
// Its text is never logged from here.

const (
	// heldMaxAge is how long a message goes by itself.
	heldMaxAge = 12 * time.Hour
	// heldSendTime bounds one try.
	heldSendTime = 90 * time.Second
)

// HeldError is why a held message could not be held, taken back or sent, in
// words for the user (a 409).
type HeldError string

func (e HeldError) Error() string { return string(e) }

const (
	errHeldGone    HeldError = "This message was already sent or deleted."
	errHeldChanged HeldError = "This message has changed. Look at it again."
	errHeldSending HeldError = "This message is on its way to the agent."
	errHeldStays   HeldError = "Another message waits that no longer goes by itself. Send, edit or delete it first."
	errHeldWaits   HeldError = "Another message waits for this agent. Send, edit or delete it first."
)

// errHeldNotYet: the agent is no longer done.
var errHeldNotYet = errors.New("the agent is not done")

// HeldMessage is an agent's held message as its page shows it.
type HeldMessage struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// Line says when it goes, or why it does not.
	Line string `json:"line"`
}

// SetTypingShut tells the supervisor which panes take no words now (a phone
// shell whose switch is off). It is called before Run.
func (s *Supervisor) SetTypingShut(shut func(paneID string) bool) { s.typingShut = shut }

// changeHeld is store.UpdateHeld. What fn says it did is logged as agent.held,
// after which clients read the state again.
func (s *Supervisor) changeHeld(paneID string, fn func(state.Agent, *state.HeldMessage) (*state.HeldMessage, string)) error {
	var did string
	size := 0
	changed, err := s.store.UpdateHeld(paneID, func(a state.Agent, h *state.HeldMessage) *state.HeldMessage {
		if h != nil {
			size = len(h.Text)
		}
		now, what := fn(a, h)
		if now != nil {
			size = len(now.Text)
		}
		did = what
		return now
	})
	if err != nil {
		if _, ok := s.store.Get(paneID); !ok {
			return ErrNoSuchAgent
		}
		// As elsewhere: the table in memory has it.
		s.log.Log(logSource, "supervisor.state_error", paneID, map[string]any{"error": err.Error()})
	}
	if changed && did != "" {
		s.log.Log(logSource, "agent.held", paneID, map[string]any{"what": did, "len": size})
	}
	return nil
}

// HoldMessage keeps text for when the agent is done. Words held before stay,
// and the new ones come after them.
func (s *Supervisor) HoldMessage(paneID, text string) error {
	_, err := s.hold(paneID, text, false)
	return err
}

// hold is HoldMessage, and returns the message's id. afterNo is for words that
// go with a No: they join no other message.
func (s *Supervisor) hold(paneID, text string, afterNo bool) (string, error) {
	text = strings.TrimSpace(text)
	_, coordinator, ok := s.windowAgent(paneID, false)
	if !ok || coordinator {
		return "", ErrNoSuchAgent
	}
	s.mu.Lock()
	id := s.nextID("held")
	s.mu.Unlock()
	var refused error
	err := s.changeHeld(paneID, func(a state.Agent, h *state.HeldMessage) (*state.HeldMessage, string) {
		all := text
		switch {
		case h == nil:
		case h.Sending:
			refused = errHeldSending
		case h.Manual:
			refused = errHeldStays
		case afterNo:
			refused = errHeldWaits
		default:
			all = h.Text + "\n\n" + text
		}
		if refused == nil && (text == "" || len(all) > WindowMaxText) {
			refused = fmt.Errorf("%w: the text must be 1 to %d bytes", ErrWindowInput, WindowMaxText)
		}
		if refused != nil {
			return h, ""
		}
		return &state.HeldMessage{ID: id, Text: all, At: s.cfg.Now(), Session: plainSession(a.SessionKind, a.SessionValue), Ready: resting(a), AfterNo: afterNo}, "held"
	})
	return id, errors.Join(err, refused)
}

// TakeHeld drops the held message and returns its words.
func (s *Supervisor) TakeHeld(paneID, id string) (text string, err error) {
	var refused error
	err = s.changeHeld(paneID, func(_ state.Agent, h *state.HeldMessage) (*state.HeldMessage, string) {
		if refused = heldIs(h, id); refused != nil {
			return h, ""
		}
		text = h.Text
		return nil, "taken"
	})
	return text, errors.Join(err, refused)
}

// SendHeld sends the held message now, whatever the agent does.
func (s *Supervisor) SendHeld(ctx context.Context, paneID, id string) (WindowResult, error) {
	h, a, err := s.claimHeld(paneID, func(_ state.Agent, h *state.HeldMessage) error { return heldIs(h, id) })
	if err != nil {
		return WindowResult{}, err
	}
	return s.deliverHeld(ctx, a, h, false)
}

// heldIs says why h is not the message the user saw.
func heldIs(h *state.HeldMessage, id string) error {
	switch {
	case h == nil:
		return errHeldGone
	case h.ID != id:
		return errHeldChanged
	case h.Sending:
		return errHeldSending
	}
	return nil
}

// claimHeld marks the message as on its way, when may has nothing against it:
// of two who send it, one gets it. The mark is on disk before a word is typed.
func (s *Supervisor) claimHeld(paneID string, may func(state.Agent, *state.HeldMessage) error) (held state.HeldMessage, row state.Agent, err error) {
	var refused error
	err = s.changeHeld(paneID, func(a state.Agent, h *state.HeldMessage) (*state.HeldMessage, string) {
		if refused = may(a, h); refused != nil {
			return h, "kept" // may can have written why on it
		}
		h.Sending = true
		held, row = *h, a
		return h, "sending"
	})
	return held, row, errors.Join(err, refused)
}

// deliverHeld types a claimed message and settles it. The agent is checked
// once more when nobody else can type to it.
func (s *Supervisor) deliverHeld(ctx context.Context, to state.Agent, held state.HeldMessage, auto bool) (WindowResult, error) {
	res, err := s.windowPrompt(ctx, to.PaneID, held.Text, func(a state.Agent) error {
		if !a.FirstSeen.Equal(to.FirstSeen) {
			return ErrNoSuchAgent
		}
		if !auto {
			return nil
		}
		if !resting(a) || !a.StateSince.Equal(to.StateSince) {
			return errHeldNotYet
		}
		if a.Kind != kindAgy {
			return nil
		}
		// agy says done around its questions.
		read, err := s.herdr.Read(ctx, a.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
		if err != nil || stopsUnread(a.Kind, read.Text) || stopsAtQuestion(a.Kind, read.Text) {
			return ErrMenuOnScreen
		}
		return nil
	})
	if err == nil { // first, or a look between the two would take it for taken back
		s.noteHeldSent(to.PaneID, held.ID)
	}
	_ = s.changeHeld(to.PaneID, func(_ state.Agent, h *state.HeldMessage) (*state.HeldMessage, string) {
		if h == nil || h.ID != held.ID {
			return h, "" // it left with its agent
		}
		if err == nil {
			return nil, "sent"
		}
		h.Sending, h.Next = false, s.cfg.Now().Add(s.cfg.SnapshotInterval)
		switch {
		case errors.Is(err, errHeldNotYet), errors.Is(err, ErrNoSuchAgent):
		case h.Manual && nothingTyped(err):
		case errors.Is(err, ErrTerminalTyping):
			h.Why = "Waits: words that were not sent stand in its terminal."
		case errors.Is(err, ErrNoInputLine):
			h.Why = "Waits: Sheepdog can't tell whether the agent is ready for words."
		case nothingTyped(err):
			h.Why = heldAsks
		default:
			h.Manual, h.Why = true, "It may not have arrived ("+err.Error()+"). Look at the agent before you send it again."
		}
		return h, "kept"
	})
	if err == nil {
		s.poke(to.PaneID)
	}
	return res, err
}

const heldStopped = "Not sent: you stopped the agent."

// keepHeld makes the held message wait for the user. One that is on its way is
// waited for: it arrives, or it waits too.
func (s *Supervisor) keepHeld(ctx context.Context, paneID string) {
	for deadline := time.Now().Add(s.cfg.interruptCheck); ; {
		sending := false
		_ = s.changeHeld(paneID, func(_ state.Agent, h *state.HeldMessage) (*state.HeldMessage, string) {
			if h == nil || h.Manual || h.Sending {
				sending = h != nil && h.Sending
				return h, ""
			}
			h.Manual, h.Why = true, heldStopped
			return h, "kept"
		})
		if !sending || time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interruptPoll):
		}
	}
}

const heldAsks = "Waits: the agent asks something. Answer that first."

// nothingTyped tells a refusal from a send that may have arrived.
func nothingTyped(err error) bool {
	return errors.Is(err, herdr.ErrAgentBlocked) || errors.Is(err, ErrMenuOnScreen) || errors.Is(err, ErrNoInputLine) || errors.Is(err, ErrTerminalTyping)
}

func resting(a state.Agent) bool { return a.State == herdr.StateDone || a.State == herdr.StateIdle }

// rested: the agent is at rest for the pause against flicker, and no
// instruction went to it within that pause.
func (s *Supervisor) rested(a state.Agent) bool {
	now := s.cfg.Now()
	quiet := func(at time.Time) bool { return now.Sub(at) >= s.cfg.Debounce }
	return resting(a) && quiet(a.StateSince) && (a.CurrentTask == "" || a.LastInteraction == nil || quiet(*a.LastInteraction))
}

// heldAtRest: the agent came to rest, and what it wrote was read. Its held
// message may go, unless the turn was cut short.
func (s *Supervisor) heldAtRest(paneID string, stopErr *workerlog.TurnError) {
	s.mu.Lock()
	at, stopped := s.interrupted[paneID]
	stopped = stopped && s.cfg.Now().Sub(at) <= interruptGrace
	s.mu.Unlock()
	_ = s.changeHeld(paneID, func(_ state.Agent, h *state.HeldMessage) (*state.HeldMessage, string) {
		switch {
		case h == nil || h.Manual || h.Sending:
			return h, ""
		case stopped:
			h.Manual, h.Why = true, heldStopped
		case stopErr != nil && (!h.AfterNo || stopErr.Kind != workerlog.StopAborted):
			h.Manual, h.Why = true, "Not sent: the agent "+stopErr.Summary()+"."
		default:
			h.Ready, h.AfterNo = true, false
			return h, ""
		}
		return h, "kept"
	})
}

// sendDueHeld sends the messages whose agent is done: at rest for the pause
// against flicker, with no question open and nothing sent to it meanwhile.
func (s *Supervisor) sendDueHeld() {
	for paneID, seen := range s.store.HeldMessages() {
		if seen.Manual || seen.Sending {
			continue
		}
		asks := s.asks(paneID)
		shut := s.typingShut != nil && s.typingShut(paneID) || s.justDelivered(paneID) || s.inCall(paneID)
		held, to, err := s.claimHeld(paneID, func(a state.Agent, h *state.HeldMessage) error {
			now := s.cfg.Now()
			if h == nil || h.Manual || h.Sending {
				return errHeldGone
			}
			if now.Sub(h.At) > heldMaxAge {
				h.Manual, h.Why = true, fmt.Sprintf("Not sent by itself: it has waited over %d hours.", int(heldMaxAge.Hours()))
				return errHeldNotYet
			}
			if !h.Ready || asks || shut || waitsUnread(a) || a.Unreachable || now.Before(h.Next) || !s.rested(a) {
				return errHeldNotYet
			}
			if is := plainSession(a.SessionKind, a.SessionValue); h.Session != "" && is != "" && is != h.Session {
				h.Manual, h.Why = true, "Not sent by itself: the agent began another conversation."
				return errHeldNotYet
			}
			return nil
		})
		if err != nil {
			continue
		}
		if !s.track() {
			return // found as on its way after the next start
		}
		go func() {
			defer s.replies.Done()
			ctx, cancel := context.WithTimeout(s.life, heldSendTime)
			defer cancel()
			_, _ = s.deliverHeld(ctx, to, held, true)
		}()
	}
}

// asks reports whether the agent has an open question.
func (s *Supervisor) asks(paneID string) bool {
	for _, q := range s.store.Questions() {
		if q.PaneID == paneID {
			return true
		}
	}
	return false
}

func waitsUnread(a state.Agent) bool { return a.LastBlock != nil && a.LastBlock.Unread }

// restoreHeld: what was held before this start no longer goes by itself. The
// agent may be another one by now, or done since long.
func (s *Supervisor) restoreHeld() {
	for paneID := range s.store.HeldMessages() {
		_ = s.changeHeld(paneID, func(_ state.Agent, h *state.HeldMessage) (*state.HeldMessage, string) {
			switch {
			case h == nil:
				return nil, ""
			case h.Sending:
				h.Why = "Sheepdog stopped while it sent this. Look at the agent before you send it again."
			case !h.Manual:
				h.Why = "Not sent by itself: Sheepdog was started again since."
			}
			h.Manual, h.Sending = true, false
			return h, "kept"
		})
	}
}

// HeldMessages are the held messages by pane, each with its line.
func (s *Supervisor) HeldMessages() map[string]HeldMessage {
	out := map[string]HeldMessage{}
	for paneID, h := range s.store.HeldMessages() {
		a, ok := s.store.Get(paneID)
		if !ok {
			continue
		}
		line := "Goes when the agent is done."
		switch {
		case h.Sending:
			line = "On its way to the agent."
		case h.Manual:
			line = h.Why
		case a.Unreachable:
			line = "Waits until the computer of the agent can be reached."
		case a.State == herdr.StateBlocked || waitsUnread(a) || s.asks(paneID):
			line = heldAsks
		case resting(a) && h.Why != "":
			line = h.Why
		}
		out[paneID] = HeldMessage{ID: h.ID, Text: h.Text, Line: line}
	}
	return out
}
