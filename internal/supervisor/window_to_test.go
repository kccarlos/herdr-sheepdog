package supervisor

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// Words that waited are for one agent. Catches them being typed to another
// one in its pane: there from the start, or come while the screen was read.
func TestWindowPromptToTypesToNobodyElse(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "claude", herdr.StateIdle)
	first, _ := h.store.Get("w5:p1")
	// The app keeps milliseconds.
	if _, err := h.sup.WindowPromptTo(context.Background(), "w5:p1", "one", first.FirstSeen.Truncate(time.Millisecond)); err != nil {
		t.Fatalf("the same agent: %v", err)
	}

	replace := func() {
		h.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w5:p1", Closed: true, At: h.clock.Now()})
		h.clock.Advance(time.Second)
		h.addAgent("w5:p1", "auth", "claude", herdr.StateIdle)
	}
	base, came := h.sup.herdr, false
	h.sup.herdr = &interceptHerdr{Herdr: base, onRead: func(ctx context.Context, pane string, source herdr.ReadSource, lines int) (herdr.ReadResult, error) {
		if !came {
			came = true
			replace()
		}
		return base.Read(ctx, pane, source, lines)
	}}
	sent := len(h.promptRequests())
	if _, err := h.sup.WindowPromptTo(context.Background(), "w5:p1", "two", first.FirstSeen); !errors.Is(err, ErrOtherAgent) {
		t.Errorf("replaced while the screen was read: %v", err)
	}
	if !came {
		t.Fatal("the screen was not read: the replacement came nowhere")
	}
	if _, err := h.sup.WindowPromptTo(context.Background(), "w5:p1", "three", first.FirstSeen); !errors.Is(err, ErrOtherAgent) {
		t.Errorf("replaced before: %v", err)
	}
	if got := h.promptRequests(); len(got) != sent {
		t.Errorf("typed to the other agent: %v", got[sent:])
	}
	// Without an agent to compare with it is as always.
	if _, err := h.sup.WindowPrompt(context.Background(), "w5:p1", "four"); err != nil {
		t.Errorf("an older client: %v", err)
	}
}
