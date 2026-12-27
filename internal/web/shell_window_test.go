package web

import (
	"net/http"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/termproto"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// shellAgent is a tracked agent running in a phone shell, with the shell on.
func shellAgent(t *testing.T) (*harness, string) {
	t.Helper()
	h, _, root := newShellHarness(t, true)
	c, _ := helloReady(t, h)
	c.send(shellOpen(1, root+"/app"))
	pane := c.expect("term-opened").PaneID
	trackWorking(t, h, pane, "auth", "marmalade")
	return h, pane
}

// An agent in a phone shell is behind the shell's switch for reading its
// screen and typing to it too. An ordinary agent keeps both.
func TestScreenAndInputInAShell(t *testing.T) {
	h, pane := shellAgent(t)
	trackWorking(t, h, "fake:1", "billing", "ready")
	keys := map[string]any{"keys": []string{"esc"}}
	text := map[string]any{"text": "ls"}

	var scr ScreenResponse
	if code := h.getJSON(windowPath(pane, "screen"), &scr); code != http.StatusOK || scr.Text != "marmalade" {
		t.Errorf("screen with the switch on = %d %+v", code, scr)
	}
	if code, body := h.postJSON(windowPath(pane, "input"), keys, nil); code != http.StatusOK {
		t.Errorf("input with the switch on = %d %s", code, body)
	}

	h.srv.shellOn.Store(false)
	typed := len(agentInputs(t, h))
	for _, q := range []string{"", "?ansi=1", "?hash=x"} {
		var body map[string]any
		if code := h.getJSON(windowPath(pane, "screen")+q, &body); code != http.StatusForbidden || body["error"] != "the shell is off on this computer" || body["text"] != nil {
			t.Errorf("screen%s with the switch off = %d %v", q, code, body)
		}
	}
	for _, in := range []map[string]any{keys, text} {
		var body map[string]any
		if code, _ := h.postJSON(windowPath(pane, "input"), in, &body); code != http.StatusForbidden || body["error"] != "the shell is off on this computer" {
			t.Errorf("input %v with the switch off = %d %v", in, code, body)
		}
	}
	if got := len(agentInputs(t, h)); got != typed {
		t.Errorf("refused input was logged as sent: %v", agentInputs(t, h)[typed:])
	}

	if code := h.getJSON(windowPath("fake:1", "screen"), &scr); code != http.StatusOK || scr.Text != "ready" {
		t.Errorf("an ordinary agent's screen with the switch off = %d %+v", code, scr)
	}
	if code, body := h.postJSON(windowPath("fake:1", "input"), keys, nil); code != http.StatusOK {
		t.Errorf("an ordinary agent's input with the switch off = %d %s", code, body)
	}
}

// screen-subscribe is the same window over /ws: refused with the switch off,
// and ended when the switch goes off during a subscription.
func TestWSScreenInAShell(t *testing.T) {
	h, pane := shellAgent(t)
	c, _ := readyClient(t, h)

	c.send(wsproto.ScreenSubscribe(pane))
	if m := c.expect(wsproto.TypeScreen); m.Screen.PaneID != pane {
		t.Fatalf("screen = %+v", m.Screen)
	}
	h.srv.shellOn.Store(false)
	m := c.expect(wsproto.TypeScreenError)
	if m.PaneID != pane || m.Message != "the shell is off on this computer" || !m.Ended {
		t.Errorf("switched off while subscribed = %+v", m)
	}
	if end := waitScreenEnd(t, h, 1); end["reason"] != "shell_off" {
		t.Errorf("web.screen.end = %v", end)
	}

	c.send(wsproto.ScreenSubscribe(pane))
	// expect skips other types, so a screen frame must be ruled out by order.
	got, _, err := c.read(3 * time.Second)
	for err == nil && got.Type != wsproto.TypeScreen && got.Type != wsproto.TypeScreenError {
		got, _, err = c.read(3 * time.Second)
	}
	if err != nil || got.Type != wsproto.TypeScreenError || !got.Ended {
		t.Errorf("subscribe with the switch off = %+v %v", got, err)
	}
	if end := waitScreenEnd(t, h, 2); end["reads"] != float64(0) {
		t.Errorf("web.screen.end = %v, want no read", end)
	}
}

// shellDoors asks every way to read or type into pane that the switch gates,
// and says which of them let it through.
func shellDoors(t *testing.T, h *harness, pane string) []string {
	t.Helper()
	var open []string
	for _, what := range []string{"screen", "chat", "chat/image", "message", "misread"} {
		if code := h.getJSON(windowPath(pane, what), &map[string]any{}); code != http.StatusForbidden {
			open = append(open, what)
		}
	}
	if code, _ := h.postJSON(windowPath(pane, "input"), map[string]any{"keys": []string{"esc"}}, nil); code != http.StatusForbidden {
		open = append(open, "input")
	}
	c, _ := helloReady(t, h)
	c.send(openMsg(1, pane, termproto.ModeObserve))
	got, _ := c.next()
	if got.Type != termproto.TypeClosed || got.Reason != termproto.RefusedShellOff {
		open = append(open, "term")
	}
	return open
}

// After a restart the daemon has not opened a shell itself. With the switch
// off a shell's agent stays shut all the same: every pane is, until herdr's
// pane list has been read, and then only the shells. No shell is opened here.
func TestShellAgentAfterARestart(t *testing.T) {
	h, fs, root := newShellHarness(t, false)
	fs.snap.Workspaces = []herdr.WorkspaceInfo{{WorkspaceID: "w9", Label: ShellWorkspace}}
	pane := fs.add("w9", root+"/app").PaneID
	trackWorking(t, h, pane, "auth", "marmalade")
	trackWorking(t, h, "fake:1", "billing", "ready")

	for _, p := range []string{pane, "fake:1"} {
		if open := shellDoors(t, h, p); len(open) != 0 {
			t.Errorf("before the pane list is read, %s is open: %v", p, open)
		}
	}

	snap, _ := fs.Snapshot(t.Context())
	h.srv.SeeSnapshot(snap)
	if open := shellDoors(t, h, pane); len(open) != 0 {
		t.Errorf("the shell's agent is open: %v", open)
	}
	// chat and chat/image have nothing to show for this agent; not refused.
	if open := shellDoors(t, h, "fake:1"); len(open) != 7 {
		t.Errorf("an ordinary agent is open only to %v", open)
	}
}

// With the switch on nothing waits for the pane list.
func TestUnreadShellsWithTheSwitchOn(t *testing.T) {
	h, _, _ := newShellHarness(t, true)
	trackWorking(t, h, "fake:1", "billing", "ready")
	if code := h.getJSON(windowPath("fake:1", "screen"), &map[string]any{}); code != http.StatusOK {
		t.Errorf("screen = %d", code)
	}
}

// A snapshot taken before a shell was opened does not drop it, and one that
// shows its pane id as another pane's does.
func TestShellBookSee(t *testing.T) {
	fs, b := &fakeShells{}, NewShellBook()
	before, _ := fs.Snapshot(t.Context())
	p, _, err := b.Open(t.Context(), fs, "/srv/app")
	if err != nil {
		t.Fatal(err)
	}
	b.See(fs, before)
	if !b.Has(p.PaneID) {
		t.Error("an older snapshot dropped the new shell")
	}
	b.See(fs, herdr.Snapshot{Panes: []herdr.PaneInfo{{PaneID: p.PaneID, WorkspaceID: "w1"}}})
	if b.Has(p.PaneID) {
		t.Error("a reused pane id is still a shell")
	}
}
