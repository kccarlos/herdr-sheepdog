package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// Regression: the card of a command taller than the screen cannot be read, or
// each look at the screen takes the same question for a new one.
func TestTallCommandIsWholeOnTheCard(t *testing.T) {
	fn := &fakeNotifier{}
	h := newHarness(t, withNotifier(fn), withWorkerLog(t.TempDir()))
	p := blockTall(t, h, tallCommand("steps.txt"))
	if p.Unread || p.Command != tallCommand("steps.txt") {
		t.Errorf("unread=%v command=%q, want the whole command", p.Unread, p.Command)
	}
	card, err := h.sup.buildCard(context.Background(), brain.CardRequest{Kind: brain.ShowApproval, PaneID: "w5:p1"})
	if err != nil || card.Command != tallCommand("steps.txt") || card.Question != "do you want to proceed" {
		t.Errorf("card = %+v, %v", card, err)
	}
	if n := fn.all(); len(n) != 1 || len(n[0].Options) == 0 {
		t.Errorf("notifications = %+v, want one with its answer buttons", n)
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
}
