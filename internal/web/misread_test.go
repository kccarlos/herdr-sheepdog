package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

// The report of a screen goes to whoever may see the window, and to nobody
// else; nothing of it is logged or cached.
func TestMisreadAccess(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.Version, h.srv.deps.Computer.Name = "1.2.3", "Quillbox"
	trackWorking(t, h, "fake:1", "auth", "marmalade on Quillbox")
	path := windowPath("fake:1", "misread")
	dev := h.pairDevice()
	h.asRemote()
	if code, _ := h.do(h.authedRequest("GET", path, "", nil, nil), nil); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	before := len(h.log.Tail(0))
	res, err := http.DefaultClient.Do(h.authedRequest("GET", path, dev.ticket, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if cc := res.Header.Get("Cache-Control"); res.StatusCode != http.StatusOK || cc != "no-store" {
		t.Errorf("paired = %d, Cache-Control %q", res.StatusCode, cc)
	}
	var body map[string]string
	h.do(h.authedRequest("GET", path, dev.ticket, nil, nil), &body)
	if text := body["text"]; !strings.Contains(text, "- Sheepdog: 1.2.3 (") || !strings.Contains(text, "marmalade on [REDACTED]") {
		t.Errorf("text = %s", text)
	}
	for _, ev := range h.log.Tail(0)[before:] {
		if strings.Contains(string(ev.Payload), "marmalade") {
			t.Errorf("%s has the screen: %s", ev.Type, ev.Payload)
		}
	}
	if code, _ := h.do(h.authedRequest("GET", windowPath("other:9", "misread"), dev.ticket, nil, nil), nil); code != http.StatusNotFound {
		t.Errorf("a pane that is no agent = %d", code)
	}
	if code, _ := h.do(h.authedRequest("DELETE", "/api/devices/self", dev.ticket, nil, nil), nil); code != http.StatusOK {
		t.Fatalf("unpair = %d", code)
	}
	if code, _ := h.do(h.authedRequest("GET", path, dev.ticket, nil, nil), nil); code != http.StatusUnauthorized {
		t.Errorf("after unpairing = %d", code)
	}
}

// An agent the user started in a phone shell is behind the shell's switch,
// as its live window is. The report names herdr and its version.
func TestMisreadInAShell(t *testing.T) {
	h, _, root := newShellHarness(t, true)
	h.srv.deps.HerdrBackend = config.HerdrBackendHerdr
	c, _ := helloReady(t, h)
	c.send(shellOpen(1, root+"/app"))
	pane := c.expect("term-opened").PaneID
	trackWorking(t, h, pane, "auth", "marmalade")
	path := "/api/agents/" + url.PathEscape(pane) + "/misread"
	var body map[string]string
	if code := h.getJSON(path, &body); code != http.StatusOK || !strings.Contains(body["text"], "- herdr: herdr-tui 0.9.5\n") {
		t.Errorf("switch on = %d %v", code, body)
	}
	h.srv.shellOn.Store(false)
	body = nil
	if code := h.getJSON(path, &body); code != http.StatusForbidden || body["text"] != "" {
		t.Errorf("switch off = %d %v", code, body)
	}
}
