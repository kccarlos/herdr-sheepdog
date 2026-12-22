package web

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
)

type fakeLink struct{ did []string }

func (f *fakeLink) State() gateway.State {
	return gateway.State{Linked: true, Connections: []gateway.Connection{}, Request: &gateway.Request{Assistant: "claude"}}
}
func (f *fakeLink) Open(_ context.Context, a string) (string, error) {
	f.did = append(f.did, "open "+a)
	if a != "claude" {
		return "", gateway.ErrUnknown
	}
	return "https://gateway.example/start/CANARY", nil
}
func (f *fakeLink) Numbers(context.Context) (bool, error) {
	f.did = append(f.did, "numbers")
	return false, gateway.ErrAway
}
func (f *fakeLink) Number(_ context.Context, n string) (string, error) {
	f.did = append(f.did, "number "+n)
	if n == "0" {
		return "", gateway.ErrKey
	}
	return "wrong", nil
}
func (f *fakeLink) Disconnect(_ context.Context, id string) error {
	f.did = append(f.did, "disconnect "+id)
	if id == "unsaved" {
		return errors.New("the disk is full")
	}
	return nil
}

// The command for Claude Code has the daemon's own port, and the invitation to it
// ends for every browser, also after a restart. Another website cannot end it.
func TestClaudeCodeInvite(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.DataDir = t.TempDir()
	h.srv.deps.MCP = http.NotFoundHandler()
	if err := h.srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	state := func() (out struct {
		MCPURL    string `json:"mcp_url"`
		MCPInvite bool   `json:"mcp_invite"`
	}) {
		h.getJSON("/api/state", &out)
		return out
	}
	if s := state(); s.MCPURL != fmt.Sprintf("http://127.0.0.1:%d/mcp", h.srv.Port()) || !s.MCPInvite {
		t.Fatalf("state = %+v", s)
	}
	for _, c := range []struct {
		origin string
		code   int
		invite bool
	}{{"https://evil.example", 403, true}, {"", 200, false}, {"", 200, false}} {
		r, _ := http.NewRequest("POST", h.http.URL+"/api/assistants/not-now", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if s := state(); resp.StatusCode != c.code || s.MCPInvite != c.invite {
			t.Errorf("not now from %q = %d, invite %v", c.origin, resp.StatusCode, s.MCPInvite)
		}
	}
	h.srv.deps.MCP = nil
	if s := state(); s.MCPURL != "" || s.MCPInvite {
		t.Errorf("without tools: %+v", s)
	}
}

// A paired device and the setup page on this computer may connect an assistant. Another
// website open on this computer, a plain form post, a proxy and the network may not, and
// the log holds neither the sign-in link nor the number.
func TestAssistantsRoutes(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	ticket := h.pairDevice().ticket
	send := func(method, path, body string, change func(*http.Request)) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = "127.0.0.1:5000", "127.0.0.1:7777"
		r.Header.Set("Content-Type", "application/json")
		change(r)
		w := httptest.NewRecorder()
		h.srv.Handler().ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	setup := func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:7777") }
	paired := func(r *http.Request) {
		r.RemoteAddr, r.Host, r.TLS = "192.0.2.50:5000", "192.0.2.20:7777", &tls.ConnectionState{}
		r.Header.Set("Authorization", "Bearer "+ticketPrefix+ticket)
	}
	if code, body := send("GET", "/api/assistants", "", setup); code != 503 || !strings.Contains(body, `"off"`) {
		t.Errorf("without a gateway = %d %s, want 503 off", code, body)
	}
	link := &fakeLink{}
	h.srv.deps.Assistants = link
	calls := []struct {
		method, path, body, did, want string
		code                          int
	}{
		{"POST", "/api/assistants/open", `{"assistant":"claude"}`, "open claude", "/start/CANARY", 200},
		{"POST", "/api/assistants/open", `{"assistant":"other"}`, "open other", "not_found", 404},
		{"POST", "/api/assistants/number", `{"number":"CANARY"}`, "number CANARY", "wrong", 200},
		{"POST", "/api/assistants/numbers", "{}", "numbers", "gateway_away", 503},
		{"POST", "/api/assistants/number", `{"number":"0"}`, "number 0", "key_refused", 503},
		{"DELETE", "/api/assistants/unsaved", "", "disconnect unsaved", "the disk is full", 500},
		{"DELETE", "/api/assistants/c1", "", "disconnect c1", "{}", 200},
	}
	for who, change := range map[string]func(*http.Request){"setup page": setup, "paired device": paired} {
		if code, body := send("GET", "/api/assistants", "", change); code != 200 || !strings.Contains(body, `"linked": true`) || !strings.Contains(body, `"assistant": "claude"`) {
			t.Errorf("%s: state = %d %s", who, code, body)
		}
		for _, c := range calls {
			link.did = nil
			if code, body := send(c.method, c.path, c.body, change); code != c.code || !strings.Contains(body, c.want) || !slices.Equal(link.did, []string{c.did}) {
				t.Errorf("%s: %s %s = %d %s, did %q", who, c.method, c.path, code, body, link.did)
			}
		}
	}
	link.did = nil
	for who, change := range map[string]func(*http.Request){
		"another website":        func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"another website's name": func(r *http.Request) { r.Host = "evil.example:7777" },
		"a form":                 func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		"a proxy":                func(r *http.Request) { r.Header.Set("X-Forwarded-For", "192.0.2.50") },
		"the network":            func(r *http.Request) { r.RemoteAddr, r.TLS = "192.0.2.50:5000", &tls.ConnectionState{} },
	} {
		for _, c := range calls {
			if code, body := send(c.method, c.path, c.body, change); code != 401 && code != 403 {
				t.Errorf("%s: %s %s = %d %s, want a refusal", who, c.method, c.path, code, body)
			}
		}
	}
	if code, _ := send("GET", "/api/assistants", "", func(r *http.Request) { r.RemoteAddr, r.TLS = "192.0.2.50:5000", &tls.ConnectionState{} }); code != 401 || link.did != nil {
		t.Errorf("the network reads the state: %d; a refused caller did %q", code, link.did)
	}
	logged, _ := json.Marshal(h.log.Tail(0))
	if s := string(logged); strings.Contains(s, "CANARY") || !strings.Contains(s, "web.assistants") {
		t.Errorf("log = %s", s)
	}
}
