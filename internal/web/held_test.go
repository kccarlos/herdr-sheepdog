package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// The page of a working agent: hold, add, Edit with what an older look at the
// page shows, Send now. The words stand in /api/state only, never in the log
// before they are typed.
func TestHeldMessageRoutes(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	trackWorking(t, h, "fake:1", "auth", "ready")
	if !slices.Contains(h.srv.features(), wsproto.FeatureHeldMessage) {
		t.Error("the feature is not listed")
	}
	shown := func() (id, text, line string) {
		var st StateResponse
		h.getJSON("/api/state", &st)
		if len(st.Agents) == 1 && st.Agents[0].HeldMessage != nil {
			m := st.Agents[0].HeldMessage
			return m.ID, m.Text, m.Line
		}
		return "", "", ""
	}
	post := func(what string, body map[string]any, want int) map[string]any {
		t.Helper()
		var res map[string]any
		if code, raw := h.postJSON(windowPath("fake:1", what), body, &res); code != want {
			t.Fatalf("%s = %d %s, want %d", what, code, raw, want)
		}
		return res
	}
	post("held", map[string]any{"text": " marmalade "}, http.StatusOK)
	old, _, _ := shown()
	post("held", map[string]any{"text": "honey"}, http.StatusOK)
	id, text, line := shown()
	if text != "marmalade\n\nhoney" || line == "" {
		t.Fatalf("held = %q, %q", text, line)
	}
	post("held/take", map[string]any{"id": old}, http.StatusConflict)
	for _, ev := range h.log.Tail(0) {
		if strings.Contains(string(ev.Payload), "marmalade") {
			t.Errorf("%s has the words: %s", ev.Type, ev.Payload)
		}
	}
	if res := post("held/take", map[string]any{"id": id}, http.StatusOK); res["text"] != text {
		t.Errorf("taken = %v", res)
	}
	post("held/send", map[string]any{"id": id}, http.StatusConflict)

	post("held", map[string]any{"text": "jam"}, http.StatusOK)
	id, _, _ = shown()
	post("held/send", map[string]any{"id": id}, http.StatusOK)
	if _, text, _ := shown(); text != "" {
		t.Errorf("still held after it went: %q", text)
	}
	var scr ScreenResponse
	if h.getJSON(windowPath("fake:1", "screen"), &scr); !strings.Contains(scr.Text, "› jam") {
		t.Errorf("screen = %q", scr.Text)
	}
	post("held", map[string]any{"text": " "}, http.StatusBadRequest)
}

// With the phone shell switched off, the words held for an agent in one are
// not shown, and none are taken.
func TestHeldMessageInAShell(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	c, _ := helloReady(t, h)
	c.send(shellOpen(1, root+"/app"))
	pane := c.expect("term-opened").PaneID
	trackWorking(t, h, pane, "auth", "ready")
	for on, want := range map[bool]int{true: http.StatusOK, false: http.StatusForbidden} {
		h.srv.shellOn.Store(on)
		if code, raw := h.postJSON(windowPath(pane, "held"), map[string]any{"text": "jam"}, nil); code != want {
			t.Errorf("shell %v: hold = %d %s", on, code, raw)
		}
		if !on {
			_ = h.sup.HoldMessage(pane, "jam")
		}
		views, _, _ := h.srv.agentViews(t.Context(), h.store.List())
		if shown := views[0].HeldMessage != nil; shown != on {
			t.Errorf("shell %v: shown = %v", on, shown)
		}
	}
}
