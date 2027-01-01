package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// askForm is Claude Code 2.1.358's "Which toppings?" on authPane: a digit ticks
// its box, is text on the fourth row and does nothing on "Next", where enter
// goes on to "Which size?".
type askForm struct {
	mu     sync.Mutex
	ticked [3]bool
	cursor int // 0 to 2, 3 the text row, 4 Next
	keys   []string
	typed  string
	deaf   string // a key that does nothing
	shot   string
	show   func(string)
}

func newAskForm(t *testing.T, h *harness, ticks string, cursor int) *askForm {
	f := &askForm{cursor: cursor, shot: fixture(t, "claude-2.1.358-ask-toppings.screen.txt"), show: func(s string) { h.srv.SetScreen(authPane, s) }}
	for i := range f.ticked {
		f.ticked[i] = strings.Contains(ticks, string(rune('1'+i)))
	}
	size := fixture(t, "claude-2.1.358-ask-size.screen.txt")
	h.srv.Handle("pane.send_keys", func(p json.RawMessage) (any, error) {
		var req struct {
			Keys []string `json:"keys"`
		}
		_ = json.Unmarshal(p, &req)
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, k := range req.Keys {
			f.keys = append(f.keys, k)
			switch {
			case k == f.deaf:
			case k == "enter" && f.cursor == 4:
				f.show(size)
				return map[string]any{"type": "ok"}, nil
			case k == "up":
				f.cursor--
			case k == "down":
				f.cursor++
			case f.cursor == 3:
				f.typed += k
			case f.cursor < 3 && k >= "1" && k <= "3":
				f.ticked[k[0]-'1'] = !f.ticked[k[0]-'1']
			}
		}
		f.draw()
		return map[string]any{"type": "ok"}, nil
	})
	h.addAgent(authPane, "auth", "claude", herdr.StateWorking)
	f.draw()
	h.transition(authPane, herdr.StateWorking, herdr.StateBlocked)
	h.clock.Advance(time.Second)
	return f
}

func (f *askForm) draw() {
	s := strings.Replace(f.shot, "  ❯ 1.", "    1.", 1)
	for i, label := range []string{"Cheese", "Ham", "Olives"} {
		if f.ticked[i] {
			s = strings.Replace(s, "[ ] "+label, "[✔] "+label, 1)
		}
	}
	row := []string{"1. [", "2. [", "3. [", "4. ["}
	if f.cursor < 4 {
		s = strings.Replace(s, "    "+row[f.cursor], "  ❯ "+row[f.cursor], 1)
	} else {
		s = strings.Replace(s, "       Next", "  ❯    Next", 1)
	}
	f.show(s)
}

func (f *askForm) sent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.keys, " ")
}

// The answer starts from the boxes as they are on the screen now: a box that is
// right is left alone, no digit goes out on the text row, and enter only on Next.
func TestTicksPressOnlyWhatDiffers(t *testing.T) {
	for _, tc := range []struct {
		name, ticks string
		cursor      int
		keys        string
	}{
		{"none ticked", "", 0, "1 2 down down down down enter"},
		{"one right, one wrong", "13", 1, "2 3 down down down enter"},
		{"all right, on Next", "12", 4, "enter"},
		{"on the text row", "1", 3, "up 2 down down enter"},
		{"on Next", "", 4, "up up 1 2 down down enter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			f := newAskForm(t, h, tc.ticks, tc.cursor)
			p, _ := h.pending()
			res, err := h.sup.AnswerTicks(context.Background(), p.ID, []int{2, 1})
			if err != nil || res.Spoken != "Told auth Cheese, Ham." || f.sent() != tc.keys || f.typed != "" {
				t.Errorf("%v %q, keys %q, typed %q", err, res.Spoken, f.sent(), f.typed)
			}
			if _, open := h.store.Question(p.ID); open {
				t.Error("the answered question is still open")
			}
		})
	}
}

// A key that does not do what it should stops the answer, and the question stays.
func TestTicksStopWhenTheScreenDoesNotFollow(t *testing.T) {
	for _, tc := range []struct{ deaf, keys string }{
		{"2", "1 2"},
		{"down", "1 2 down"},
		{"enter", "1 2 down down down down enter"},
	} {
		t.Run(tc.deaf, func(t *testing.T) {
			h := newHarness(t, func(c *Config) { c.tickWait = 60 * time.Millisecond })
			f := newAskForm(t, h, "", 0)
			f.deaf = tc.deaf
			p, _ := h.pending()
			res, err := h.sup.AnswerTicks(context.Background(), p.ID, []int{1, 2})
			if !errors.Is(err, ErrNotSent) || !strings.Contains(res.Spoken, "answer it in the terminal") || f.sent() != tc.keys {
				t.Errorf("%v %q, keys %q", err, res.Spoken, f.sent())
			}
			if _, open := h.store.Question(p.ID); !open {
				t.Error("the question is gone")
			}
		})
	}
}

// A single option, the text row or nothing at all is no answer here.
func TestTicksRefuseAnyOtherAnswer(t *testing.T) {
	h := newHarness(t)
	f := newAskForm(t, h, "", 0)
	p, _ := h.pending()
	if _, err := h.sup.AnswerTap(context.Background(), p.ID, 1); !errors.Is(err, ErrNoSuchOption) {
		t.Errorf("an older app's tap: %v", err)
	}
	for _, options := range [][]int{{4}, {1, 1}, {}, {9}} {
		if _, err := h.sup.AnswerTicks(context.Background(), p.ID, options); !errors.Is(err, ErrNoSuchOption) {
			t.Errorf("%v: %v", options, err)
		}
	}
	if h.say("yes"); f.sent() != "" {
		t.Errorf("keys %q", f.sent())
	}
}

// By voice the orchestrator sends the digits of every option that was named,
// past the same rail: its own words, and not a second time.
func TestTicksByVoice(t *testing.T) {
	keys := func(keys ...any) braintest.Step {
		return braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolSendKeys, map[string]any{"agent": "auth", "keys": keys})}}
	}
	m := braintest.NewModel(keys("1", "4"), keys("1", "2"), keys("1", "2"), braintest.Step{Text: braintest.Reply("Told auth cheese and ham.", "")})
	h := newBrainHarness(t, m)
	f := newAskForm(t, h, "1", 0)
	h.say("cheese and ham")
	if f.sent() != "2 down down down down enter" || h.log.count("brain.rail_blocked") != 2 {
		t.Errorf("keys %q, %d refused", f.sent(), h.log.count("brain.rail_blocked"))
	}
	calls := m.Calls()
	if roster := calls[len(calls)-4].System(); !strings.Contains(roster, `1 "Cheese" -> keys [1] (ticked), 2 "Ham" -> keys [2], `) || !strings.Contains(roster, "several may be chosen") {
		t.Errorf("roster:\n%s", roster)
	}
}

// A form that the user takes on at the computer stays blocked all the time. A
// screen between two questions that shows none ended the card, and the next
// question was never read; the same question coming back was not either.
func TestBlockedFormIsReadAgainAfterAScreenWithNoQuestion(t *testing.T) {
	h := newHarness(t)
	f := newAskForm(t, h, "", 0)
	f.ticked[1] = true
	f.draw()
	h.sup.reconcileReprompts(context.Background())
	if p, _ := h.pending(); !p.Options[1].Ticked {
		t.Errorf("the card does not show the tick: %+v", p.Options)
	}
	for _, next := range []string{"toppings", "review"} {
		h.srv.SetScreen(authPane, "  Loading…\n")
		h.sup.reconcileReprompts(context.Background())
		if _, open := h.pending(); open {
			t.Fatal("a question with no question on the screen")
		}
		h.srv.SetScreen(authPane, fixture(t, "claude-2.1.358-ask-"+next+".screen.txt"))
		h.sup.reconcileReprompts(context.Background())
		if _, open := h.pending(); !open {
			t.Errorf("%s was not read", next)
		}
	}
}
