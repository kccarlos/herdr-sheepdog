package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

const heldPane = "w5:p1"

// holding is an agent at work with "run the tests" held for it.
func holding(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.addAgent(heldPane, "auth", "codex", herdr.StateWorking)
	if err := h.sup.HoldMessage(heldPane, "run the tests"); err != nil {
		t.Fatal(err)
	}
	return h
}

// due is the supervisor's tick after d, with every send it started over.
func (h *harness) due(d time.Duration) {
	h.clock.Advance(d)
	h.sup.sendDueHeld()
	h.sup.replies.Wait()
}

// wantHeld fails unless so many prompts were typed, and the held message's
// line holds line ("": nothing is held).
func (h *harness) wantHeld(when string, typed int, line string) {
	h.t.Helper()
	if got := h.promptRequests(); len(got) != typed {
		h.t.Fatalf("%s: typed %v, want %d", when, got, typed)
	}
	got, ok := h.sup.HeldMessages()[heldPane]
	if ok != (line != "") || !strings.Contains(got.Line, line) {
		h.t.Fatalf("%s: held = %+v, want the line %q", when, got, line)
	}
}

func TestHeldMessageGoesOnceWhenTheAgentIsDone(t *testing.T) {
	h := holding(t)
	if err := h.sup.HoldMessage(heldPane, "then stop"); err != nil {
		t.Fatal(err)
	}
	h.due(time.Hour)
	h.wantHeld("working", 0, "Goes when the agent is done.")
	h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
	h.due(2 * time.Second)
	h.wantHeld("a flicker of rest", 0, "Goes when")
	h.transition(heldPane, herdr.StateDone, herdr.StateWorking)
	h.due(10 * time.Second)
	h.wantHeld("working again", 0, "Goes when")
	h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
	h.due(3 * time.Second)
	h.due(time.Minute)
	h.wantHeld("done", 1, "")
	if got := h.promptRequests()[0]; got != [2]string{heldPane, "run the tests\n\nthen stop"} {
		t.Errorf("typed %q", got)
	}
	for _, ev := range h.log.ofType("agent.held") {
		if b, _ := json.Marshal(ev.Payload); strings.Contains(string(b), "tests") {
			t.Errorf("the words are in the log: %s", b)
		}
	}
}

func TestHeldMessageWaits(t *testing.T) {
	t.Run("blocked", func(t *testing.T) {
		h := holding(t)
		h.block(heldPane, "codex-approval-prompt.screen.txt")
		h.due(time.Minute)
		h.wantHeld("at a question", 0, "asks something")
		h.srv.SetScreen(heldPane, "")
		h.transition(heldPane, herdr.StateBlocked, herdr.StateWorking)
		h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
		h.due(3 * time.Second)
		h.wantHeld("answered", 1, "")
	})
	t.Run("a menu on the screen of an agent said to be done", func(t *testing.T) {
		h := holding(t)
		h.transition(heldPane, herdr.StateWorking, herdr.StateIdle)
		h.srv.SetScreen(heldPane, fixture(t, "codex-update-menu.screen.txt"))
		h.due(3 * time.Second)
		h.wantHeld("at the menu", 0, "asks something")
		h.srv.SetScreen(heldPane, "")
		h.due(30 * time.Second)
		h.wantHeld("the menu is gone", 1, "")
	})
	t.Run("in a phone shell that is switched off", func(t *testing.T) {
		h, off := holding(t), true
		h.sup.SetTypingShut(func(string) bool { return off })
		h.transition(heldPane, herdr.StateWorking, herdr.StateIdle)
		h.due(time.Minute)
		h.wantHeld("off", 0, "Goes when")
		off = false
		h.due(time.Minute)
		h.wantHeld("on", 1, "")
	})
}

// Send now on two devices, and the daemon's own turn, all at once.
func TestHeldMessageIsTypedOnce(t *testing.T) {
	h := holding(t)
	id := h.sup.HeldMessages()[heldPane].ID
	h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
	h.clock.Advance(3 * time.Second)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = h.sup.SendHeld(context.Background(), heldPane, id)
		}()
	}
	h.sup.sendDueHeld()
	wg.Wait()
	h.sup.replies.Wait()
	h.wantHeld("sent", 1, "")
	if _, err := h.sup.TakeHeld(heldPane, id); !errors.Is(err, errHeldGone) {
		t.Errorf("Edit after it went = %v", err)
	}
}

// Each of these ends the message's own going, for good: another finish does
// not send it.
func TestHeldMessageNoLongerGoesByItself(t *testing.T) {
	for _, c := range []struct {
		name, line string
		typed      int
		do         func(*harness)
	}{
		{"the user stopped the agent", "you stopped", 0, func(h *harness) {
			if _, err := h.sup.UserInterrupt(context.Background(), heldPane); err != nil {
				h.t.Fatal(err)
			}
			// The daemon ticks while it still reads how the turn ended.
			h.clock.Advance(5 * time.Second)
			h.log.on = func(typ string) {
				if strings.HasPrefix(typ, "worker.") {
					h.clock.Advance(5 * time.Second)
					h.sup.sendDueHeld()
				}
			}
			h.transition(heldPane, herdr.StateWorking, herdr.StateIdle)
		}},
		{"no reply to the send", "may not have arrived", 1, func(h *harness) {
			base := h.sup.herdr
			h.sup.herdr = &interceptHerdr{Herdr: base, onPrompt: func(ctx context.Context, pane, text string) (herdr.AgentInfo, error) {
				_, _ = base.Prompt(ctx, pane, text)
				return herdr.AgentInfo{}, herdr.ErrNoReply
			}}
			h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
		}},
		{"too old", "over 12 hours", 0, func(h *harness) { h.due(13 * time.Hour) }},
		{"another conversation", "another conversation", 0, func(h *harness) {
			say := func(session string) {
				_, _ = h.store.Update(heldPane, func(a *state.Agent) { a.SessionKind, a.SessionValue = herdr.SessionKindID, session })
			}
			say("one")
			if err := h.sup.HoldMessage(heldPane, "and lint"); err != nil {
				h.t.Fatal(err)
			}
			h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
			say("two")
		}},
		{"a restart", "started again", 0, func(h *harness) {
			var err error
			if h.store, err = state.Open(h.store.Path(), state.Options{}); err != nil {
				h.t.Fatal(err)
			}
			if h.sup, err = New(h.store, h.client, nil, h.pusher, h.log, h.sup.cfg); err != nil {
				h.t.Fatal(err)
			}
			h.t.Cleanup(h.sup.shutdown)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := holding(t)
			c.do(h)
			h.due(time.Minute)
			h.wantHeld("first", c.typed, c.line)
			h.transition(heldPane, herdr.StateDone, herdr.StateWorking)
			h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
			h.due(time.Minute)
			h.wantHeld("another finish", c.typed, c.line)
		})
	}
}

func TestHeldMessageLeavesWithItsAgent(t *testing.T) {
	for name, next := range map[string]herdr.Transition{
		"its program ended":       {PaneID: heldPane, To: herdr.StateUnknown, Released: true},
		"another one in the pane": {PaneID: heldPane, To: herdr.StateWorking, Agent: "claude"},
	} {
		t.Run(name, func(t *testing.T) {
			h := holding(t)
			h.sup.HandleTransition(context.Background(), next)
			h.addAgent(heldPane, "auth", "claude", herdr.StateIdle)
			h.due(time.Minute)
			h.wantHeld("the next agent", 0, "")
		})
	}
}
