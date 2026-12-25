package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// A Claude Code command taller than the screen: the card shows the whole of it
// from the worker's transcript, or still says that it cannot be read.

// tallCommand is the command of claude-bash-prompt-long.screen.txt, with its
// first line writing to file.
func tallCommand(file string) string {
	out := []string{"echo step-01 > " + file}
	for i := 2; i <= 45; i++ {
		out = append(out, fmt.Sprintf("echo step-%02d >> steps.txt", i))
	}
	return strings.Join(out, "\n")
}

// tallScreen is that capture with its first 20 command lines off the top.
func tallScreen(t *testing.T) string {
	t.Helper()
	_, rest, ok := strings.Cut(fixture(t, "claude-bash-prompt-long.screen.txt"), " │ echo step-20 >> steps.txt\n")
	if !ok {
		t.Fatal("the capture has no line 20")
	}
	return rest
}

// writeAsked makes command the one the pane's worker waits with.
func writeAsked(t *testing.T, h *harness, pane, command string) {
	t.Helper()
	path := filepath.Join(h.dir, strings.ReplaceAll(pane, ":", "-")+".jsonl")
	b, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	line := `{"type":"assistant","message":{"id":"m1","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":` + string(b) + `}}]}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update(pane, func(a *state.Agent) {
		a.SessionSource, a.SessionKind, a.SessionValue = "herdr:claude", herdr.SessionKindPath, path
	}); err != nil {
		t.Fatal(err)
	}
}

func blockTall(t *testing.T, h *harness, command string) state.PendingAction {
	t.Helper()
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	if command != "" {
		writeAsked(t, h, "w5:p1", command)
	}
	h.srv.SetScreen("w5:p1", tallScreen(t))
	h.transition("w5:p1", herdr.StateWorking, herdr.StateBlocked)
	p, ok := h.pending()
	if !ok {
		t.Fatal("no question")
	}
	return p
}

// Regression: the card of a command taller than the screen shows no command, its
// notification can answer it, or each look at the screen takes the same question
// for a new one.
func TestTallCommandIsWholeOnTheCard(t *testing.T) {
	fn := &fakeNotifier{}
	h := newHarness(t, withNotifier(fn), withWorkerLog(t.TempDir()))
	p := blockTall(t, h, tallCommand("steps.txt"))
	if !p.Unread || p.Command != tallCommand("steps.txt") || p.SpokenSummary != tallSaid {
		t.Errorf("unread=%v summary=%q command=%q, want the whole command, to be looked at", p.Unread, p.SpokenSummary, p.Command)
	}
	card, err := h.sup.buildCard(context.Background(), brain.CardRequest{Kind: brain.ShowApproval, PaneID: "w5:p1"})
	if err != nil || card.Command != tallCommand("steps.txt") || card.Question != herdr.LookLine {
		t.Errorf("card = %+v, %v", card, err)
	}
	if n := fn.all(); len(n) != 1 || len(n[0].Options) != 0 || n[0].Text != tallSaid {
		t.Errorf("notifications = %+v, want one without answer buttons", n)
	}
	if got, _ := h.sup.briefingText(); got != "One agent: "+tallSaid {
		t.Errorf("status = %q", got)
	}
	h.sup.reconcileReprompts(context.Background())
	if now, _ := h.pending(); now.ID != p.ID {
		t.Errorf("the same question became %q, was %q", now.ID, p.ID)
	}
	if _, err := h.sup.AnswerTap(context.Background(), p.ID, 1); err != nil {
		t.Errorf("tap: %v", err)
	}
	if keys := h.sendKeysRequests(); len(keys) != 1 {
		t.Errorf("send_keys = %v, want one", keys)
	}
}

const tallSaid = "auth needs your approval. " + herdr.LookLine

// Regression: words approve a command that came from the transcript, on the fast
// path or through the orchestrator.
func TestTallCommandTakesNoYes(t *testing.T) {
	for _, words := range []string{"yes", "go for it", "好的"} {
		h := newHarness(t, withWorkerLog(t.TempDir()))
		blockTall(t, h, tallCommand("steps.txt"))
		h.speak(h.lastPushText())
		h.clock.Advance(time.Second)
		if words == "yes" {
			if res := h.say(words); res.Spoken != tallSaid {
				t.Errorf("fast path: %+v", res)
			}
		}
		h.hear(words)
		_, err := brainHost{h.sup}.AnswerPrompt(context.Background(), "w5:p1", []string{"1"})
		if err == nil || !strings.Contains(err.Error(), "tap the card") {
			t.Errorf("%q through the orchestrator: %v, want it refused", words, err)
		}
		if keys := h.sendKeysRequests(); len(keys) != 0 {
			t.Errorf("%q: send_keys = %v, want none", words, keys)
		}
		if _, ok := h.pending(); !ok {
			t.Errorf("%q: the question is gone", words)
		}
	}
}

// Regression: the transcript catches up while the card is open, and a tap on the
// old card sends its key, or drops the question while the agent still waits.
func TestTapWhileTheCommandArrives(t *testing.T) {
	for _, state := range []herdr.State{herdr.StateBlocked, herdr.StateDone} {
		for _, tapped := range []bool{true, false} { // or the reconciler sees it first
			h := newHarness(t, withWorkerLog(t.TempDir()))
			h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
			h.srv.SetScreen("w5:p1", tallScreen(t))
			h.transition("w5:p1", herdr.StateWorking, state)
			old, _ := h.pending()
			said := len(h.pusher.all())
			writeAsked(t, h, "w5:p1", tallCommand("steps.txt"))
			if !tapped {
				h.sup.reconcileReprompts(context.Background())
			}
			if _, err := h.sup.AnswerTap(context.Background(), old.ID, 1); err == nil {
				t.Errorf("%s: the tap on the old card was taken", state)
			}
			if keys := h.sendKeysRequests(); len(keys) != 0 {
				t.Errorf("%s: send_keys = %v, want none", state, keys)
			}
			p, ok := h.pending()
			if !ok || p.ID == old.ID || p.Command != tallCommand("steps.txt") {
				t.Fatalf("%s: tapped=%v: question = %+v, want a new one with the command", state, tapped, p)
			}
			if n := len(h.store.Questions()); n != 1 || len(h.pusher.all()) != said {
				t.Errorf("%s: %d questions, %d new lines said, want 1 and 0", state, n, len(h.pusher.all())-said)
			}
			if _, err := h.sup.AnswerTap(context.Background(), p.ID, 1); err != nil {
				t.Errorf("%s: tap on the new card: %v", state, err)
			}
			if keys := h.sendKeysRequests(); len(keys) != 1 {
				t.Errorf("%s: send_keys = %v, want one", state, keys)
			}
		}
	}
}

// Control for the next test: the same words answer the card while it is the same.
func TestOptionOneOnAnUnreadTallCommand(t *testing.T) {
	h := newHarness(t, withWorkerLog(t.TempDir()))
	blockTall(t, h, "")
	h.clock.Advance(time.Second)
	h.hear("option one")
	if _, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), "w5:p1", []string{"1"}); err != nil {
		t.Errorf("answer: %v", err)
	}
	if keys := h.sendKeysRequests(); len(keys) != 1 {
		t.Errorf("send_keys = %v, want one", keys)
	}
}

// Regression: an option named for the old card answers the new one.
func TestWordsFromBeforeTheCommandArrived(t *testing.T) {
	for _, tc := range []struct{ heard, reconciled bool }{{true, true}, {true, false}, {false, true}, {false, false}} {
		reconciled := tc.reconciled
		h := newHarness(t, withWorkerLog(t.TempDir()))
		blockTall(t, h, "")
		if tc.heard { // or it is only on the card
			h.speak(h.lastPushText())
		}
		h.clock.Advance(time.Second)
		h.hear("option one")
		h.clock.Advance(time.Second)
		writeAsked(t, h, "w5:p1", tallCommand("steps.txt"))
		if reconciled {
			h.sup.reconcileReprompts(context.Background())
		}
		for range 2 {
			if _, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), "w5:p1", []string{"1"}); err == nil {
				t.Errorf("reconciled=%v: answered", reconciled)
			}
		}
		if keys := h.sendKeysRequests(); len(keys) != 0 {
			t.Errorf("reconciled=%v: send_keys = %v, want none", reconciled, keys)
		}
		if p, ok := h.pending(); !ok || p.Command == "" {
			t.Errorf("reconciled=%v: question = %+v, want the new card", reconciled, p)
		}
	}
}

// Regression: an option named while the card showed a command answers the card
// after Sheepdog withdrew that command.
func TestWordsFromBeforeTheCommandWasWithdrawn(t *testing.T) {
	for _, reconciled := range []bool{true, false} {
		h := newHarness(t, withWorkerLog(t.TempDir()))
		blockTall(t, h, tallCommand("steps.txt"))
		h.clock.Advance(time.Second)
		h.hear("option one")
		h.clock.Advance(time.Second)
		writeAsked(t, h, "w5:p1", "go test ./...") // not the command on the screen
		if reconciled {
			h.sup.reconcileReprompts(context.Background())
		}
		for range 2 {
			if _, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), "w5:p1", []string{"1"}); err == nil {
				t.Errorf("reconciled=%v: answered", reconciled)
			}
		}
		if keys := h.sendKeysRequests(); len(keys) != 0 {
			t.Errorf("reconciled=%v: send_keys = %v, want none", reconciled, keys)
		}
		if p, ok := h.pending(); !ok || p.Command != "" {
			t.Errorf("reconciled=%v: question = %+v, want the card without a command", reconciled, p)
		}
	}
}

// Regression: a question the voice moved past is revived from a screen read
// without the transcript's command, so it is taken for another question.
func TestRevivedTallQuestionKeepsItsCommand(t *testing.T) {
	h := newHarness(t, withWorkerLog(t.TempDir()))
	blockTall(t, h, tallCommand("steps.txt"))
	s := h.sup.readScreen(context.Background(), "w5:p1")
	h.sup.mu.Lock()
	defer h.sup.mu.Unlock()
	open, _ := h.pending()
	p, revived, ok, why := h.sup.revivePrompt("w5:p1", "send_keys", s)
	if !ok || revived || p.ID != open.ID || p.Command != tallCommand("steps.txt") {
		t.Errorf("revived = %+v, new=%v ok=%v %q, want the open question with its command", p, revived, ok, why)
	}
}

// Regression: a command that is not known to be the one on the screen is shown.
func TestTallCommandStaysUnread(t *testing.T) {
	for name, asked := range map[string]string{
		"no transcript":      "",
		"another command":    "go test ./...",
		"one line different": strings.Replace(tallCommand("steps.txt"), "step-30", "step-31", 1),
		"goes on":            tallCommand("steps.txt") + "\nrm -rf build",
	} {
		h := newHarness(t, withWorkerLog(t.TempDir()))
		if p := blockTall(t, h, asked); !p.Unread || p.Command != "" || p.SpokenSummary != unreadSaid {
			t.Errorf("%s: %+v, want an unread question", name, p)
		}
	}
	// Another agent of the same project waits with that very command.
	h := newHarness(t, withWorkerLog(t.TempDir()))
	h.addAgent("w5:p2", "auth", "claude", herdr.StateWorking)
	writeAsked(t, h, "w5:p2", tallCommand("steps.txt"))
	if p := blockTall(t, h, ""); !p.Unread || p.Command != "" {
		t.Errorf("another pane's command: %+v", p)
	}
}

// Regression: the card shows one command and the tap approves another that ends
// in the same rows.
func TestTapOnATallCommandThatChanged(t *testing.T) {
	h := newHarness(t, withWorkerLog(t.TempDir()))
	p := blockTall(t, h, tallCommand("steps.txt"))
	writeAsked(t, h, "w5:p1", tallCommand("other.txt"))
	if _, err := h.sup.AnswerTap(context.Background(), p.ID, 1); err == nil {
		t.Error("the tap on the old card was taken")
	}
	if keys := h.sendKeysRequests(); len(keys) != 0 {
		t.Errorf("send_keys = %v, want none", keys)
	}
	if now, ok := h.pending(); !ok || now.Command != tallCommand("other.txt") {
		t.Errorf("question = %+v, want the command that waits now", now)
	}
}
