package supervisor

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// An approval whose command cannot be read (a layout the parser does not
// know) used to pass as an ordinary question: "auth is asking do you want to
// proceed.", and a yes approved a command nobody had seen or heard.

const unreadSaid = "auth needs your approval. " + herdr.UnreadLine

// unreadScreen is a real approval under a header no parser knows.
func unreadScreen(t *testing.T) string {
	return strings.Replace(fixture(t, "claude-2.1.354-bash.screen.txt"), " Bash command\n", " Shell request\n", 1)
}

func blockUnread(t *testing.T, h *harness) {
	t.Helper()
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	h.srv.SetScreen("w5:p1", unreadScreen(t))
	h.transition("w5:p1", herdr.StateWorking, herdr.StateBlocked)
}

func TestUnreadApprovalCardSaysSo(t *testing.T) {
	h := newHarness(t)
	blockUnread(t, h)
	card, err := h.sup.buildCard(context.Background(), brain.CardRequest{Kind: brain.ShowApproval, PaneID: "w5:p1"})
	if err != nil || card.Question != `Can't read the command. Look at the terminal, then tap the card or say "option one".` {
		t.Errorf("card = %+v, %v", card, err)
	}
	// The phone's and the web page's question card show the summary.
	if p, _ := h.pending(); p.SpokenSummary != unreadSaid {
		t.Errorf("summary = %q", p.SpokenSummary)
	}
}

func TestUnreadApprovalVoiceLine(t *testing.T) {
	for _, state := range []herdr.State{herdr.StateBlocked, herdr.StateDone} { // done: never "finished"
		h := newHarness(t)
		h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		h.srv.SetScreen("w5:p1", unreadScreen(t))
		h.transition("w5:p1", herdr.StateWorking, state)
		if got := h.pusher.last(t).Text; got != unreadSaid {
			t.Errorf("%s: said %q, want %q", state, got, unreadSaid)
		}
	}
}

func TestUnreadApprovalRefusesABareYes(t *testing.T) {
	t.Run("fast path", func(t *testing.T) {
		h := newHarness(t)
		blockUnread(t, h)
		if res := h.say("yes"); res.Spoken != unreadSaid {
			t.Errorf("yes = %+v", res)
		}
		if keys := h.sendKeysRequests(); len(keys) != 0 {
			t.Fatalf("send_keys = %v, want none", keys)
		}
		// A tap on the card still answers.
		p, _ := h.pending()
		h.clock.Advance(time.Second)
		if _, err := h.sup.AnswerTap(context.Background(), p.ID, 1); err != nil {
			t.Errorf("tap: %v", err)
		}
		if keys := h.sendKeysRequests(); len(keys) != 1 {
			t.Errorf("send_keys after the tap = %v", keys)
		}
	})
	t.Run("orchestrator/enter", func(t *testing.T) {
		for words, sent := range map[string]int{"yes": 0, "option one": 1, "option two": 0} {
			m := braintest.NewModel(
				braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolSendKeys, map[string]any{"agent": "auth", "keys": []any{"enter"}})}},
				braintest.Step{Text: braintest.Reply("Done.", "")},
			)
			h := newBrainHarness(t, m, func(c *Config) { c.bareAnswers = false })
			blockUnread(t, h)
			h.say(words)
			if keys := h.sendKeysRequests(); len(keys) != sent || sent == 1 && keys[0][1] != "1" {
				t.Errorf("%q with enter: send_keys = %v, want %d", words, keys, sent)
			}
		}
	})
	// Whatever the words and the language, only an option by its number approves.
	for words, sent := range map[string]int{"yes": 0, "好的": 0, "可以": 0, "go for it": 0, "option two": 0, "option one": 1, "the first one": 1} {
		t.Run("orchestrator/"+words, func(t *testing.T) {
			m := braintest.NewModel(
				braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolSendKeys, map[string]any{"agent": "auth", "keys": []any{"1"}})}},
				braintest.Step{Text: braintest.Reply("Look at the terminal first.", "")},
			)
			h := newBrainHarness(t, m, func(c *Config) { c.bareAnswers = false })
			blockUnread(t, h)
			h.say(words)
			if keys := h.sendKeysRequests(); len(keys) != sent {
				t.Errorf("send_keys = %v, want %d", keys, sent)
			}
			if n := h.log.count("brain.rail_blocked"); n != 1-sent {
				t.Errorf("rail_blocked = %d, want %d", n, 1-sent)
			}
		})
	}
}

func TestUnreadApprovalStatusLine(t *testing.T) {
	h := newHarness(t)
	blockUnread(t, h)
	if got, _ := h.sup.briefingText(); got != "One agent: "+unreadSaid {
		t.Errorf("status = %q", got)
	}
}

func TestUnreadApprovalHasNoLockScreenButtons(t *testing.T) {
	fn := &fakeNotifier{}
	h := newHarness(t, withNotifier(fn))
	blockUnread(t, h)
	got := fn.all()
	if len(got) != 1 || len(got[0].Options) != 0 || got[0].Text != unreadSaid || !got[0].NeedsYou {
		t.Errorf("notifications = %+v, want one that needs the user, without options", got)
	}
}
