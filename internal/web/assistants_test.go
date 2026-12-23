package web

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
)

type fakeLink struct{ did []string }

func (f *fakeLink) State() gateway.State {
	return gateway.State{Linked: true, Connections: []gateway.Connection{}, Request: &gateway.Request{Assistant: "claude"}}
}
func (f *fakeLink) Open(_ context.Context, a string) (string, error) {
	f.did = append(f.did, "open "+a)
<<<<<<< HEAD
	if err, ok := map[string]error{"often": gateway.ErrTooMany, "away": gateway.ErrAway, "key": gateway.ErrKey, "other": gateway.ErrUnknown}[a]; ok {
		return "", err
=======
	if a == "often" {
		return "", gateway.ErrTooMany
	}
	if a != "claude" {
		return "", gateway.ErrUnknown
>>>>>>> origin/main
	}
	return "https://gateway.example/start/CANARY", nil
}
func (f *fakeLink) Disconnect(_ context.Context, id string) error {
	f.did = append(f.did, "disconnect "+id)
	if id == "local" {
		return gateway.ErrUnknown
	}
	if id == "unsaved" {
		return errors.New("the disk is full")
	}
	return nil
}

// The command for Claude Code has the address the daemon answers this computer on.
func TestMCPURL(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:7801": "http://127.0.0.1:7801/mcp",
		"[::1]:7801":     "http://[::1]:7801/mcp",
		"[::]:7801":      "http://127.0.0.1:7801/mcp",
		"192.0.2.5:7801": "http://127.0.0.1:7801/mcp",
		"":               "",
	} {
		if got := mcpURL(addr); got != want {
			t.Errorf("listening on %q: %q, want %q", addr, got, want)
		}
	}
	h := newHarness(t, harnessOpts{})
	h.srv.deps.MCP = http.NotFoundHandler()
	if err := h.srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	var state struct {
		MCPURL string `json:"mcp_url"`
	}
	if h.getJSON("/api/state", &state); state.MCPURL != "http://"+h.srv.Addr()+"/mcp" {
		t.Errorf("state has %q", state.MCPURL)
	}
}

// The web app's invitation ends for every browser, also after a restart. Another website open
// on this computer cannot end it.
func TestAssistantInvite(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.DataDir = t.TempDir()
	h.srv.deps.MCP = http.NotFoundHandler()
	if err := h.srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	invited := func() bool {
		var state struct {
			MCPInvite bool `json:"mcp_invite"`
		}
		h.getJSON("/api/state", &state)
		return state.MCPInvite
	}
	if !invited() {
		t.Fatal("no invitation at first")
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
		if got := invited(); resp.StatusCode != c.code || got != c.invite {
			t.Errorf("not now from %q = %d, invited %v", c.origin, resp.StatusCode, got)
		}
	}
}

// After Disconnect nobody can start what that assistant left waiting. What runs goes on, and the
// plans of others stay, also when somebody asks to disconnect the programs on this computer.
func TestDisconnectDeclinesWaitingPlans(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	store, _ := plans.Open("", func(string) error { return nil })
	h.srv.deps.Assistants, h.srv.deps.Plans = &fakeLink{}, store
	ids := map[string]string{}
	for _, p := range [][2]string{{"c1", "started"}, {"c1", "waiting"}, {"unsaved", "waiting"}, {"c2", "waiting"}, {"local", "waiting"}} {
		d := planDraft("/code/notes-app", p[0]+" "+p[1])
		d.Connection = p[0]
		kept, err := store.Propose(d)
		if err != nil {
			t.Fatal(err)
		}
		if ids[d.Title] = kept.ID; p[1] == "started" {
			if _, err := store.Start(kept.ID, plans.Choice{Fingerprint: kept.Fingerprint(), As: plans.AsFactory}, func(plans.Plan) (plans.Result, error) { return plans.Result{}, nil }); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, id := range []string{"c1", "unsaved", "local"} {
		r := httptest.NewRequest("DELETE", "/api/assistants/"+id, nil)
		r.RemoteAddr, r.Host = "127.0.0.1:5000", "127.0.0.1:7777"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://127.0.0.1:7777")
		h.srv.Handler().ServeHTTP(httptest.NewRecorder(), r)
	}
	logged, _ := json.Marshal(h.log.Tail(0))
	for title, want := range map[string]plans.State{"c1 started": plans.Started, "c1 waiting": plans.Declined, "unsaved waiting": plans.Declined, "c2 waiting": plans.Waiting, "local waiting": plans.Waiting} {
		p, _ := store.Get(ids[title])
		if told := strings.Contains(string(logged), `"plan":"`+p.ID); p.State != want || told != (want == plans.Declined) { // the open apps read the list again on it
			t.Errorf("%s is %s, want %s; told the apps: %v", title, p.State, want, told)
		}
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
	browser := func(r *http.Request) {
		paired(r)
		r.Header.Del("Authorization")
		r.Header.Set("Origin", "https://"+r.Host)
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: ticket})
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
		{"POST", "/api/assistants/open", `{"assistant":"often"}`, "open often", "too_many", 429},
<<<<<<< HEAD
		{"POST", "/api/assistants/open", `{"assistant":"away"}`, "open away", "gateway_away", 503},
		{"POST", "/api/assistants/open", `{"assistant":"key"}`, "open key", "key_refused", 503},
=======
		{"POST", "/api/assistants/number", `{"number":"CANARY"}`, "number CANARY", "wrong", 200},
		{"POST", "/api/assistants/numbers", "{}", "numbers", "gateway_away", 503},
		{"POST", "/api/assistants/number", `{"number":"0"}`, "number 0", "key_refused", 503},
>>>>>>> origin/main
		{"DELETE", "/api/assistants/unsaved", "", "disconnect unsaved", "the disk is full", 500},
		{"DELETE", "/api/assistants/c1", "", "disconnect c1", "{}", 200},
	}
	for who, change := range map[string]func(*http.Request){"setup page": setup, "paired device": paired, "paired phone's browser": browser} {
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
