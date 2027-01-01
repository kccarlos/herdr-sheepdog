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
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// askRow is Claude Code 2.1.358's "Which colour?" on authPane, with its cursor
// on Red. The line of keys on the text row is the one of "Which toppings?"; what
// typed words look like there is made up (no recording has it).
type askRow struct {
	mu     sync.Mutex
	cursor int
	typed  string
	did    []string // every key and text, in order
	shut   bool     // the text row does not open
	shows  string   // what the row shows in place of the typed words
	deaf   bool     // enter does nothing
}

func newAskRow(t *testing.T, h *harness, f *askRow) *askRow {
	colour, size := fixture(t, "claude-2.1.358-ask-colour.screen.txt"), fixture(t, "claude-2.1.358-ask-size.screen.txt")
	draw := func() {
		if f.cursor == 3 {
			s := strings.Replace(colour, "  ❯ 1.", "    1.", 1)
			label := "Type something else"
			if f.typed != "" {
				label = f.typed
			}
			s = strings.Replace(s, "    4. Type something else", "  ❯ 4. "+label, 1)
			if !f.shut {
				s = strings.Replace(s, "enter to select", "enter to select · ctrl+g to edit in Vim", 1)
			}
			h.srv.SetScreen(authPane, s)
			return
		}
		h.srv.SetScreen(authPane, colour)
	}
	ok := map[string]any{"type": "ok"}
	h.srv.Handle("pane.send_keys", func(p json.RawMessage) (any, error) {
		var req struct{ Keys []string }
		_ = json.Unmarshal(p, &req)
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, k := range req.Keys {
			f.did = append(f.did, k)
			if k == "enter" && !f.deaf {
				h.srv.SetScreen(authPane, size)
				return ok, nil
			}
			if k == "down" {
				f.cursor++
			}
		}
		draw()
		return ok, nil
	})
	h.srv.Handle("pane.send_text", func(p json.RawMessage) (any, error) {
		var req struct{ Text string }
		_ = json.Unmarshal(p, &req)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.did = append(f.did, "text:"+req.Text)
		if f.typed = req.Text; f.shows != "" {
			f.typed = f.shows
		}
		draw()
		return ok, nil
	})
	h.addAgent(authPane, "auth", "claude", herdr.StateWorking)
	draw()
	h.transition(authPane, herdr.StateWorking, herdr.StateBlocked)
	h.clock.Advance(time.Second)
	return f
}

func (f *askRow) sent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.did, " | ")
}

// A line break in the words would have sent the first line alone.
func TestOwnAnswerIsTypedOnItsRowOnOneLine(t *testing.T) {
	h := newHarness(t)
	f := newAskRow(t, h, &askRow{})
	p, _ := h.pending()
	if _, err := h.sup.AnswerWords(context.Background(), p.ID, " 2 shades:\nteal and red\n"); err != nil {
		t.Fatal(err)
	}
	if want := "down | down | down | text:2 shades: teal and red | enter"; f.sent() != want {
		t.Errorf("sent %q, want %q", f.sent(), want)
	}
	if _, open := h.store.Question(p.ID); open {
		t.Error("the answered question is still open")
	}
	for _, push := range h.pusher.all() {
		if strings.Contains(push.Text, "teal") {
			t.Errorf("the voice was given the words: %q", push.Text)
		}
	}
}

// Whatever does not fit stops it there, and the question stays for the terminal.
func TestOwnAnswerStopsWhenTheScreenDoesNotFollow(t *testing.T) {
	const moved, typed = "down | down | down", "down | down | down | text:teal"
	for name, tc := range map[string]struct {
		row  *askRow
		sent string
	}{
		"the row does not open":   {&askRow{shut: true}, moved},
		"other words stand there": {&askRow{shows: "te"}, typed},
		"enter does nothing":      {&askRow{deaf: true}, typed + " | enter"},
		"words stand there":       {&askRow{cursor: 3, typed: "red and"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.tickWait = 60 * time.Millisecond })
			f := newAskRow(t, h, tc.row)
			p, _ := h.pending()
			res, err := h.sup.AnswerWords(context.Background(), p.ID, "teal")
			if !errors.Is(err, ErrNotSent) || !strings.Contains(res.Spoken, "answer it in the terminal") || f.sent() != tc.sent {
				t.Errorf("%v %q, sent %q, want %q", err, res.Spoken, f.sent(), tc.sent)
			}
			h.sup.reconcileReprompts(context.Background())
			if _, open := h.store.Question(p.ID); !open {
				t.Error("the card is gone, and the words on it")
			}
		})
	}
}

// Another question than the one on the card gets nothing at all.
func TestOwnWordsNeedTheQuestionOnTheCard(t *testing.T) {
	h := newHarness(t)
	f := newAskRow(t, h, &askRow{})
	p, _ := h.pending()
	h.srv.SetScreen(authPane, fixture(t, "claude-2.1.354-bash.screen.txt"))
	if _, err := h.sup.AnswerWords(context.Background(), p.ID, "teal"); !errors.Is(err, ErrPendingGone) || f.sent() != "" {
		t.Errorf("%v, sent %q", err, f.sent())
	}
}

// "Decline and send" presses the option No, whichever place it has, and types
// into no question: the words go once the agent is at rest. Claude Code records
// the turn a No ends as interrupted, which kept a held message from going.
func TestDeclineAndSendIsNoAndThenTheWords(t *testing.T) {
	for file, key := range map[string]string{"bash": "4", "fetch": "3"} {
		t.Run(file, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent(authPane, "auth", "claude", herdr.StateWorking)
			h.block(authPane, "claude-2.1.354-"+file+".screen.txt")
			p, _ := h.pending()
			h.clock.Advance(time.Second)
			if _, err := h.sup.AnswerWords(context.Background(), p.ID, "yes, but\nuse make"); err != nil {
				t.Fatal(err)
			}
			if got := h.sendKeysRequests(); len(got) != 1 || got[0][1] != key {
				t.Errorf("keys %v, want %s", got, key)
			}
			h.due(time.Minute)
			if got := h.promptRequests(); len(got) != 0 {
				t.Fatalf("typed %v while the agent is blocked", got)
			}
			h.srv.SetScreen(authPane, fixture(t, "claude-idle.screen.txt"))
			h.sup.heldAtRest(authPane, &workerlog.TurnError{Kind: workerlog.StopAborted})
			h.transition(authPane, herdr.StateBlocked, herdr.StateIdle)
			h.due(time.Minute)
			if got := h.promptRequests(); len(got) != 1 || got[0][1] != "yes, but\nuse make" {
				t.Errorf("typed %v", got)
			}
		})
	}
}

// What cannot be both a No and the words is neither: nothing is pressed.
func TestDeclineAndSendRefusesBeforeTheNo(t *testing.T) {
	h := newHarness(t)
	h.addAgent(authPane, "auth", "claude", herdr.StateWorking)
	if err := h.sup.HoldMessage(authPane, "later"); err != nil {
		t.Fatal(err)
	}
	h.block(authPane, "claude-2.1.354-bash.screen.txt")
	p, _ := h.pending()
	for words, why := range map[string]string{"!rm x": "as a command", "/clear": "as a command", "use make": "Another message waits"} {
		if res, err := h.sup.AnswerWords(context.Background(), p.ID, words); !errors.Is(err, ErrNotSent) || !strings.Contains(res.Spoken, why) {
			t.Errorf("%q: %v %q", words, err, res.Spoken)
		}
	}
	if got := h.sendKeysRequests(); len(got) != 0 || h.sup.HeldMessages()[authPane].Text != "later" {
		t.Errorf("keys %v, held %+v", got, h.sup.HeldMessages())
	}
}

// Nobody types into a factory coordinator's terminal, and another agent's No
// may do something else.
func TestOwnWordsAreForClaudeCodeOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		kind   string
		labels map[string]string
		want   string
	}{
		"Claude Code":   {"claude", nil, "decline"},
		"another agent": {"pi", nil, ""},
		"a coordinator": {"claude", map[string]string{"sheepdog.project": "shop"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.addAgent(authPane, "auth", tc.kind, herdr.StateWorking)
			if _, err := h.store.Update(authPane, func(a *state.Agent) { a.Labels = tc.labels }); err != nil {
				t.Fatal(err)
			}
			prompt, _ := herdr.Screens("claude").ParsePrompt(fixture(t, "claude-2.1.354-bash.screen.txt"))
			if got := h.sup.ownWords(authPane, prompt); got != tc.want {
				t.Errorf("own words %q, want %q", got, tc.want)
			}
		})
	}
}

// A No that could not be pressed sends no words later either.
func TestDeclineThatFailsHoldsNoWords(t *testing.T) {
	h := newHarness(t)
	h.addAgent(authPane, "auth", "claude", herdr.StateWorking)
	h.block(authPane, "claude-2.1.354-bash.screen.txt")
	p, _ := h.pending()
	h.srv.Handle("pane.send_keys", func(json.RawMessage) (any, error) { return nil, errors.New("no") })
	if _, err := h.sup.AnswerWords(context.Background(), p.ID, "use make"); !errors.Is(err, ErrNotSent) {
		t.Error(err)
	}
	if held := h.sup.HeldMessages(); len(held) != 0 {
		t.Errorf("held %+v", held)
	}
}
