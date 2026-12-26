package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// The whole last message goes to a paired device and to nobody else; nothing
// of it is logged or cached.
func TestAgentMessage(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	trackWorking(t, h, "fake:1", "auth", "working")
	record := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(record, []byte(`{"type":"assistant","content":"marmalade, see /tmp/shots/total.png"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update("fake:1", func(a *state.Agent) {
		a.Kind, a.SessionSource, a.SessionKind, a.SessionValue = "grok", "herdr:grok", herdr.SessionKindPath, record
	}); err != nil {
		t.Fatal(err)
	}
	path := windowPath("fake:1", "message")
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
	var body map[string]any
	h.do(h.authedRequest("GET", path, dev.ticket, nil, nil), &body)
	if len(body) != 1 || body["text"] != "marmalade, see /tmp/shots/total.png" {
		t.Errorf("body = %v", body)
	}
	for _, ev := range h.log.Tail(0)[before:] {
		if strings.Contains(string(ev.Payload), "marmalade") {
			t.Errorf("%s has the message: %s", ev.Type, ev.Payload)
		}
	}
	body = nil
	if code, _ := h.do(h.authedRequest("GET", windowPath("other:9", "message"), dev.ticket, nil, nil), &body); code != http.StatusNotFound || body["reason"] != "no_agent" || body["error"] == "" {
		t.Errorf("a pane that is no agent = %d %v", code, body)
	}
}
