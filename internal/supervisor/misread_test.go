package supervisor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
)

func misread(t *testing.T, h *harness) string {
	t.Helper()
	text, err := h.sup.Misread(context.Background(), "w5:p1", MisreadAbout{
		Sheepdog: "1.2.3 (linux/arm64)", Herdr: "herdr-core 0.1.15", Cols: 58, Rows: 30,
		Me: redact.Me{Home: "/home/alice", Names: []string{"alice"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// The report has the screen, what Sheepdog made of it with the keys it would
// send, and the versions, and no secret: not in the screen, and not in the
// command, which Sheepdog puts together from several rows.
func TestMisreadSaysWhatWasReadAndHidesSecrets(t *testing.T) {
	h := agyStops(t, "Command\n"+strings.Repeat("─", 58)+"\n\nRequesting permission for:\n   curl -H token:sk-"+"Jx7vQp2LmZ9wRt4K\n   cB8nYd3FhG5sAq6X /home/alice/app\n\nRun this command?\n"+
		"> 1. Yes, run command\n  2. No, cancel\n\n  ↑/↓ Navigate · tab Amend · ctrl+g edit/expand command\nesc to cancel")
	before := len(h.log.events)
	text := misread(t, h)
	for _, want := range []string{
		"- Sheepdog: 1.2.3 (linux/arm64)\n", "- herdr: herdr-core 0.1.15\n", "- Agent: agy, done\n", "- Size: 58 columns, 30 rows\n",
		"- Read as: a question with 2 options\n", "- Question: ", "- Command: curl -H token:", "- Option 1: Yes, run command, keys: ", "- Option 2: No, cancel, keys: ",
		"```text\nCommand\n", "Run this command?\n> 1. Yes, run command\n", "~/app",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	for _, secret := range []string{"Jx7v", "Rt4K", "cB8n", "Aq6X", "alice"} {
		if strings.Contains(text, secret) {
			t.Errorf("%q is in\n%s", secret, text)
		}
	}
	for _, l := range h.log.events[before:] {
		if strings.Contains(fmt.Sprintf("%+v", l.Payload), "Run") {
			t.Errorf("%s has the screen: %+v", l.Type, l.Payload)
		}
	}
}

// A screen with a code fence in it cannot end the report's own.
func TestMisreadFence(t *testing.T) {
	h := agyStops(t, "```go\nx\n```\n")
	if text := misread(t, h); !strings.Contains(text, "\n````text\n```go\nx\n```\n````\n") {
		t.Errorf("text = %s", text)
	}
}

func TestMisreadOfAnUnknownPane(t *testing.T) {
	h := newHarness(t)
	if _, err := h.sup.Misread(context.Background(), "w9:p9", MisreadAbout{}); !errors.Is(err, ErrNoSuchAgent) {
		t.Errorf("err = %v", err)
	}
}

// An agent that waits at a screen with no question to answer says so in its
// state, until it goes on.
func TestUnreadScreenIsInTheState(t *testing.T) {
	h := agyStops(t, "Something agy never showed before\n\n  press any key")
	unread := func() bool { a, _ := h.store.Get("w5:p1"); return a.LastBlock != nil && a.LastBlock.Unread }
	if !unread() {
		t.Fatal("the unread screen is not in the state")
	}
	if text := misread(t, h); !strings.Contains(text, "- Read as: a screen that Sheepdog cannot read\n") {
		t.Errorf("text = %s", text)
	}
	h.transition("w5:p1", herdr.StateDone, herdr.StateIdle) // the user looked at it
	if !unread() {
		t.Error("looking at the pane took it back")
	}
	h.transition("w5:p1", herdr.StateIdle, herdr.StateWorking)
	if unread() {
		t.Error("the agent works again, but its screen still counts as unread")
	}
	h.srv.SetScreen("w5:p1", "no options here")
	h.transition("w5:p1", herdr.StateWorking, herdr.StateBlocked)
	if !unread() {
		t.Error("blocked without a question: not unread")
	}
	h.transition("w5:p1", herdr.StateBlocked, herdr.StateWorking)
	h.block("w5:p1", "agy-1.6.4-command-wrapped.screen.txt")
	if unread() {
		t.Error("a question that was read counts as unread")
	}
}
