package supervisor

import (
	"context"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// Claude Code's folder question is answered by moving its cursor, so a cursor
// moved in the terminal changes the keys of the same question.
func TestCursorMovedInTheTerminal(t *testing.T) {
	const pane = "w5:p1"
	screen := fixture(t, "claude-trust-dialog.screen.txt")
	moved := strings.Replace(strings.Replace(screen, "❯ No, exit", "  No, exit", 1), "  Yes, I trust this folder", "❯ Yes, I trust this folder", 1)
	asked := func(t *testing.T, opts ...func(*Config)) (*harness, string) {
		h := newHarness(t, opts...)
		h.addAgent(pane, "auth", "claude", herdr.StateWorking)
		h.block(pane, "claude-trust-dialog.screen.txt")
		p, _ := h.pending()
		if moved == screen || strings.Join(p.Options[1].Keys, " ") != "down enter" {
			t.Fatalf("unexpected fixture: %v", p.Options)
		}
		return h, p.ID
	}
	// The question stays as it was, with the keys of the new cursor.
	rekeyed := func(t *testing.T, h *harness, id string, pushes int) {
		t.Helper()
		h.sup.replies.Wait()
		p, ok := h.pending()
		if !ok || p.ID != id || strings.Join(p.Options[1].Keys, " ") != "enter" || !p.Options[1].Default {
			t.Errorf("pending = %v %+v", ok, p)
		}
		if q, ok := h.store.Question(id); !ok || strings.Join(q.Options[1].Keys, " ") != "enter" {
			t.Errorf("open question = %v %+v", ok, q.Options)
		}
		if got := h.pushTexts()[pushes:]; len(got) != 0 {
			t.Errorf("announced %q", got)
		}
	}
	t.Run("tap", func(t *testing.T) {
		h, id := asked(t)
		n := len(h.pushTexts())
		h.srv.SetScreen(pane, moved)
		// A tap names the option: it presses that row's keys as they are now.
		if _, err := h.sup.AnswerTap(context.Background(), id, 2); err != nil {
			t.Errorf("tap: %v", err)
		}
		if got := h.sendKeysRequests(); len(got) != 1 || got[0][1] != "enter" {
			t.Errorf("keys = %v", got)
		}
		if got := h.pushTexts()[n:]; len(got) != 0 {
			t.Errorf("announced %q", got)
		}
	})
	// The key bar's Enter is the key itself, not the option that was on enter.
	t.Run("key bar", func(t *testing.T) {
		h, _ := asked(t)
		for _, k := range []string{"down", "enter"} {
			r, err := h.sup.WindowKeys(context.Background(), pane, []string{k})
			if err != nil || r.Kind != "keys" {
				t.Errorf("%s: %+v, %v", k, r, err)
			}
			h.srv.SetScreen(pane, moved)
		}
		if got := h.sendKeysRequests(); len(got) != 2 || got[1][1] != "enter" {
			t.Errorf("keys = %v", got)
		}
	})
	// The reconciler, for a question the voice has moved past.
	t.Run("reconcile, other pane", func(t *testing.T) {
		h, id := asked(t)
		h.addAgent("w6:p1", "shop", "codex", herdr.StateWorking)
		h.block("w6:p1", "codex-approval-prompt.screen.txt")
		current, _ := h.pending()
		n := len(h.pushTexts())
		h.srv.SetScreen(pane, moved)
		h.sup.reconcileReprompts(context.Background())
		h.sup.replies.Wait()
		if q, ok := h.store.Question(id); !ok || strings.Join(q.Options[1].Keys, " ") != "enter" {
			t.Errorf("open question = %v %+v", ok, q.Options)
		}
		if p, _ := h.pending(); p.ID != current.ID || len(h.pushTexts()) != n {
			t.Errorf("pending moved to %q, pushes %q", p.PaneID, h.pushTexts()[n:])
		}
	})
	for _, st := range []herdr.State{herdr.StateBlocked, herdr.StateDone} {
		t.Run("reconcile "+string(st), func(t *testing.T) {
			var h *harness
			var id string
			if st == herdr.StateBlocked {
				h, id = asked(t)
			} else { // a finish that asks
				h = newHarness(t)
				h.addAgent(pane, "auth", "claude", herdr.StateWorking)
				h.srv.SetScreen(pane, screen)
				h.transition(pane, herdr.StateWorking, st)
				h.sup.replies.Wait()
				p, ok := h.pending()
				if !ok {
					t.Fatal("no question on the done pane")
				}
				id = p.ID
			}
			h.hear("yes")
			n := len(h.pushTexts())
			h.srv.SetScreen(pane, moved)
			h.sup.reconcileReprompts(context.Background())
			rekeyed(t, h, id, n)
			// Words said before the change may mean the old cursor.
			if _, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), pane, []string{"enter"}); err == nil {
				t.Error("old words answered")
			}
			if len(h.sendKeysRequests()) != 0 {
				t.Errorf("keys = %v", h.sendKeysRequests())
			}
		})
	}
	for _, fast := range []bool{true, false} {
		name := map[bool]string{true: "spoken, fast path", false: "spoken, model"}[fast]
		t.Run(name, func(t *testing.T) {
			h, id := asked(t)
			n := len(h.pushTexts())
			answer := func(keys ...string) string {
				if fast {
					return h.say("yes").Spoken
				}
				h.hear("yes")
				out, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), pane, keys)
				if err != nil {
					return err.Error()
				}
				return out
			}
			h.srv.SetScreen(pane, moved)
			if said := answer("down", "enter"); !strings.Contains(said, "answer again") || len(h.sendKeysRequests()) != 0 {
				t.Errorf("said %q, keys %v", said, h.sendKeysRequests())
			}
			rekeyed(t, h, id, n)
			answer("enter")
			if got := h.sendKeysRequests(); len(got) != 1 || got[0][1] != "enter" {
				t.Errorf("keys = %v", got)
			}
		})
	}
	// The voice is on another pane: the answer finds the question by reading.
	t.Run("spoken, other pane", func(t *testing.T) {
		h, id := asked(t)
		h.addAgent("w6:p1", "shop", "codex", herdr.StateWorking)
		h.block("w6:p1", "codex-approval-prompt.screen.txt")
		h.hear("yes to auth")
		h.srv.SetScreen(pane, moved)
		_, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), pane, []string{"down", "enter"})
		if err == nil || !strings.Contains(err.Error(), "answer again") || len(h.sendKeysRequests()) != 0 {
			t.Errorf("err = %v, keys %v", err, h.sendKeysRequests())
		}
		if q, ok := h.store.Question(id); !ok || strings.Join(q.Options[1].Keys, " ") != "enter" {
			t.Errorf("open question = %v %+v", ok, q.Options)
		}
	})
	// Our own "down enter" moves the cursor before the dialog closes.
	t.Run("own press", func(t *testing.T) {
		h, _ := asked(t, pollOpts)
		h.sup.herdr = &interceptHerdr{Herdr: h.client, onSendKeys: func(ctx context.Context, id string, keys ...string) error {
			err := h.client.SendKeys(ctx, id, keys...)
			h.srv.SetScreen(pane, moved)
			return err
		}}
		n := len(h.pushTexts())
		h.say("yes")
		waitFor(t, func() bool { return h.log.count("supervisor.reprompt_poll") == 1 }, "the poll to end")
		h.sup.replies.Wait()
		if p, ok := h.pending(); ok {
			t.Errorf("the question came back: %+v", p)
		}
		if got := h.pushTexts()[n:]; len(got) != 0 {
			t.Errorf("announced %q", got)
		}
	})
}
