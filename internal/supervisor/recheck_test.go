package supervisor

import (
	"context"
	"errors"
	"strings"
	"testing"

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
