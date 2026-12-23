package supervisor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
)

// An answer is pressed only into the question still on the screen, on the
// orchestrator's path and the fast path alike.
func TestAnswerReadsTheQuestionAgain(t *testing.T) {
	const pane = "w5:p1"
	asked := func(t *testing.T) (*harness, string) {
		h := newHarness(t)
		h.addAgent(pane, "auth", "codex", herdr.StateWorking)
		h.block(pane, "codex-approval-prompt.screen.txt")
		return h, fixture(t, "codex-approval-prompt.screen.txt")
	}
	answer := func(h *harness) error {
		_, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), pane, []string{"y"})
		return err
	}
	nothingPressed := func(t *testing.T, h *harness) {
		t.Helper()
		if got := h.sendKeysRequests(); len(got) != 0 {
			t.Errorf("pressed %v", got)
		}
	}
	t.Run("changed", func(t *testing.T) {
		h, screen := asked(t)
		h.hear("yes")
		h.srv.SetScreen(pane, strings.ReplaceAll(screen, "printf", "rmdir"))
		err := answer(h)
		if !errors.Is(err, brain.ErrNotPermitted) || !strings.Contains(err.Error(), "changed") || !strings.Contains(err.Error(), "rmdir") {
			t.Errorf("err = %v", err)
		}
		if answer(h) == nil {
			t.Error("the same words answered the new question")
		}
		nothingPressed(t, h)
		h.sup.replies.Wait()
		if said := strings.Join(h.pushTexts(), " | "); !strings.Contains(said, "rmdir") {
			t.Errorf("the person was not told: %q", said)
		}
		h.hear("yes")
		if err := answer(h); err != nil || len(h.sendKeysRequests()) != 1 {
			t.Errorf("a new yes: %v, %v", err, h.sendKeysRequests())
		}
	})
	for _, fast := range []bool{false, true} {
		t.Run(map[bool]string{false: "gone", true: "gone, fast path"}[fast], func(t *testing.T) {
			h, _ := asked(t)
			h.srv.SetScreen(pane, "done\n")
			said := ""
			if fast {
				said = h.say("yes").Spoken
			} else {
				h.hear("yes")
				said = answer(h).Error()
			}
			if !strings.Contains(said, "is gone") || strings.Contains(said, "changed") {
				t.Errorf("said %q", said)
			}
			if p, ok := h.pending(); ok {
				t.Errorf("still pending: %+v", p)
			}
			nothingPressed(t, h)
		})
	}
	// The voice is on docs, and the answer names auth, whose screen moved on.
	for _, told := range []bool{true, false} {
		for _, words := range []string{"Yes to auth.", "yes"} {
			t.Run(fmt.Sprintf("other pane, told %v, %s", told, words), func(t *testing.T) {
				h := newHarness(t)
				h.addAgent(authPane, "auth", "codex", herdr.StateWorking)
				h.addAgent(docsPane, "docs", "codex", herdr.StateWorking)
				for _, p := range []string{authPane, docsPane} {
					h.block(p, "codex-approval-prompt.screen.txt")
					if told {
						h.speak(h.lastPushText())
					}
					h.clock.Advance(2 * time.Second)
				}
				h.hear(words)
				h.srv.SetScreen(authPane, strings.ReplaceAll(fixture(t, "codex-approval-prompt.screen.txt"), "printf", "rmdir"))
				if _, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), authPane, []string{"y"}); err == nil {
					t.Error("answered")
				}
				nothingPressed(t, h)
			})
		}
	}
	// The reconciler swaps the question between the read and the press.
	for _, told := range []bool{true, false} {
		for _, fast := range []bool{true, false} {
			t.Run(fmt.Sprintf("swapped while read, told %v, fast %v", told, fast), func(t *testing.T) {
				h, screen := asked(t)
				if told {
					h.speak(h.lastPushText())
				}
				h.clock.Advance(2 * time.Second)
				first := true
				h.sup.herdr = &interceptHerdr{Herdr: h.client, onRead: func(ctx context.Context, id string, src herdr.ReadSource, n int) (herdr.ReadResult, error) {
					r, err := h.client.Read(ctx, id, src, n)
					if first {
						first = false
						h.srv.SetScreen(pane, strings.ReplaceAll(screen, "printf", "rmdir"))
						h.sup.reconcileReprompts(ctx)
					}
					return r, err
				}}
				if fast {
					h.say("yes")
				} else {
					h.hear("yes")
					if answer(h) == nil {
						t.Error("answered")
					}
				}
				nothingPressed(t, h)
			})
		}
	}
	// Claude Code's folder question is answered by moving its cursor: once the
	// cursor moved, the old keys for Yes would choose "No, exit".
	for _, fast := range []bool{true, false} {
		t.Run(fmt.Sprintf("cursor moved, fast %v", fast), func(t *testing.T) {
			h := newHarness(t)
			h.addAgent(pane, "auth", "claude", herdr.StateWorking)
			h.block(pane, "claude-trust-dialog.screen.txt")
			before, _ := h.pending()
			screen := fixture(t, "claude-trust-dialog.screen.txt")
			moved := strings.Replace(strings.Replace(screen, "❯ No, exit", "  No, exit", 1), "  Yes, I trust this folder", "❯ Yes, I trust this folder", 1)
			if moved == screen {
				t.Fatal("the cursor did not move")
			}
			h.srv.SetScreen(pane, moved)
			if fast {
				h.say("yes")
			} else {
				h.hear("yes")
				if _, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), pane, before.Options[1].Keys); err == nil {
					t.Error("answered")
				}
			}
			nothingPressed(t, h)
		})
	}
	t.Run("unreadable", func(t *testing.T) {
		h, _ := asked(t)
		before, _ := h.pending()
		h.hear("yes")
		h.sup.herdr = &interceptHerdr{Herdr: h.client, onRead: func(context.Context, string, herdr.ReadSource, int) (herdr.ReadResult, error) {
			return herdr.ReadResult{}, errors.New("lost")
		}}
		if err := answer(h); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
			t.Errorf("err = %v", err)
		}
		if p, ok := h.pending(); !ok || p.ID != before.ID {
			t.Error("the question was dropped")
		}
		nothingPressed(t, h)
	})
}
