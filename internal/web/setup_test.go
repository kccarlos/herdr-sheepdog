package web

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
)

const goodKey = "AIzaGoodKeyForTheSetupTest0000000000"

// fakeGemini answers the key check: goodKey is valid, anything else is
// Google's 400 API_KEY_INVALID.
func fakeGemini(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") == goodKey {
			_, _ = io.WriteString(w, `{"models":[{"name":"models/a"},{"name":"models/b"}]}`)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

type setupFixture struct {
	h        *harness
	sd       *SetupDeps
	dir, env string
	restarts chan string
	demo     *fakeDemo
}

func newSetupFixture(t *testing.T, cfg config.Config) *setupFixture {
	t.Helper()
	if cfg.Push.Mode == "" {
		cfg.Push.Mode = "off" // never call the deployed relay from tests
	}
	dir := t.TempDir()
	if cfg.DataDir == config.Default().DataDir {
		cfg.DataDir = dir // not this computer's
	}
	f := &setupFixture{dir: dir, env: filepath.Join(dir, ".env"), restarts: make(chan string, 8), demo: &fakeDemo{}}
	sd := &SetupDeps{
		ConfigPath: filepath.Join(dir, "config.toml"), EnvPath: f.env, Config: cfg,
		Endpoints: onboard.Endpoints{GeminiBase: fakeGemini(t), HTTP: &http.Client{Timeout: 5 * time.Second}},
		Service:   nil, Demo: f.demo, Boot: time.Unix(1, 0),
		SysAddrs: func() ([]pair.IfaceAddr, error) {
			return []pair.IfaceAddr{{Iface: "en0", IP: net.ParseIP("192.168.1.20")}}, nil
		},
		TailscaleCLI: func() bool { return false },
	}
	f.sd = sd
	f.h = newHarness(t, harnessOpts{setup: sd, restart: func(r string) { f.restarts <- r }})
	return f
}

func (f *setupFixture) post(t *testing.T, path, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(f.h.http.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (f *setupFixture) get(t *testing.T, path string) string {
	t.Helper()
	resp, err := http.Get(f.h.http.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %s", path, resp.Status)
	}
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func (f *setupFixture) waitRestart(t *testing.T) string {
	t.Helper()
	select {
	case r := <-f.restarts:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("no restart requested")
		return ""
	}
}

// TestSetupIsLoopbackOnly: the page and its API answer only a loopback
// client that names a loopback host, and a change only from this
// origin as JSON; no device key is needed there.
func TestSetupIsLoopbackOnly(t *testing.T) {
	f := newSetupFixture(t, config.Default())
	mux := f.h.srv.Handler()
	do := func(method, path, remote, host string, hdr map[string]string) *httptest.ResponseRecorder {
		var body io.Reader
		if method == http.MethodPost {
			body = strings.NewReader(`{"action":"ping"}`)
		}
		r := httptest.NewRequest(method, path, body)
		r.RemoteAddr, r.Host = remote, host
		if !strings.HasPrefix(remote, "127.") && !strings.HasPrefix(remote, "[::1]") {
			r.TLS = &tls.ConnectionState{} // another machine comes over TLS
		}
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	json := map[string]string{"Content-Type": "application/json"}
	cases := []struct {
		name, method, path, remote, host string
		hdr                              map[string]string
		want                             int
	}{
		{"page from loopback", "GET", "/setup", "127.0.0.1:5000", "127.0.0.1:7777", nil, 200},
		{"page from ::1 as localhost", "GET", "/setup/setup.js", "[::1]:5000", "localhost:7777", nil, 200},
		{"state from loopback, no device key", "GET", "/api/setup/state", "127.0.0.1:5000", "127.0.0.1:7777", nil, 200},
		{"page from the LAN", "GET", "/setup", "192.168.1.50:5000", "192.168.1.20:7777", nil, 403},
		{"api from the LAN", "GET", "/api/setup/state", "100.101.1.2:5000", "100.101.1.1:7777", nil, 403},
		{"rebinding host name", "GET", "/api/setup/state", "127.0.0.1:5000", "evil.example:7777", nil, 403},
		{"post from another origin", "POST", "/api/setup/demo", "127.0.0.1:5000", "127.0.0.1:7777", map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}, 403},
		{"form post", "POST", "/api/setup/demo", "127.0.0.1:5000", "127.0.0.1:7777", map[string]string{"Content-Type": "text/plain"}, 403},
		{"post from this origin", "POST", "/api/setup/demo", "127.0.0.1:5000", "127.0.0.1:7777", map[string]string{"Content-Type": "application/json", "Origin": "http://127.0.0.1:7777"}, 200},
		{"models from the LAN", "POST", "/api/setup/models", "192.168.1.50:5000", "192.168.1.20:7777", json, 403},
		{"probe from the LAN", "POST", "/api/setup/probe", "192.168.1.50:5000", "192.168.1.20:7777", json, 403},
		{"models from another origin", "POST", "/api/setup/models", "127.0.0.1:5000", "127.0.0.1:7777", map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}, 403},
		{"post without origin", "POST", "/api/setup/demo", "127.0.0.1:5000", "127.0.0.1:7777", json, 200},
	}
	for _, c := range cases {
		w := do(c.method, c.path, c.remote, c.host, c.hdr)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d (%s)", c.name, w.Code, c.want, w.Body.String())
		}
		if c.want == 403 && c.name != "rebinding host name" && !strings.Contains(c.name, "another origin") && !strings.Contains(w.Body.String(), "The setup page only opens on the computer sheepdog runs on") {
			t.Errorf("%s: body %q", c.name, w.Body.String())
		}
	}
	// The voice page's API still needs a paired device from the LAN.
	if w := do("GET", "/api/state", "192.168.1.50:5000", "192.168.1.20:7777", nil); w.Code != 401 {
		t.Errorf("/api/state from the LAN without a device: %d", w.Code)
	}
}

func TestSetupKeysValidateSaveAndNeverEcho(t *testing.T) {
	f := newSetupFixture(t, config.Default())

	// A key that is needed and missing: nothing saved.
	code, body := f.post(t, "/api/setup/keys", `{}`)
	if code != 422 || !strings.Contains(body, "GEMINI_API_KEY is needed and not saved yet") || !strings.Contains(body, "aistudio.google.com/apikey") {
		t.Fatalf("missing key: %d %s", code, body)
	}
	// A rejected key: nothing saved, the plain reason.
	bad := "AIzaRejectedKeyForTheSetupTest000000"
	code, body = f.post(t, "/api/setup/keys", `{"gemini_key":"`+bad+`"}`)
	if code != 422 || !strings.Contains(body, "rejected the key") || strings.Contains(body, bad) {
		t.Fatalf("bad key: %d %s", code, body)
	}
	if _, err := os.Stat(f.env); !os.IsNotExist(err) {
		t.Fatalf("a rejected key wrote the env file: %v", err)
	}
	// Live validation alone.
	code, body = f.post(t, "/api/setup/validate", `{"kind":"gemini","key":"`+goodKey+`"}`)
	if code != 200 || !strings.Contains(body, `"status": "ok"`) || strings.Contains(body, goodKey) {
		t.Fatalf("validate: %d %s", code, body)
	}
	// A good key: saved 0600, the daemon asked to restart, never echoed.
	code, body = f.post(t, "/api/setup/keys", `{"gemini_key":"  `+goodKey+` "}`)
	if code != 200 || !strings.Contains(body, `"restarting": true`) || strings.Contains(body, goodKey) {
		t.Fatalf("good key: %d %s", code, body)
	}
	f.waitRestart(t)
	st, err := os.Stat(f.env)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("env file: %v %v", err, st)
	}
	env, _ := onboard.ReadEnvFile(f.env)
	if env["GEMINI_API_KEY"] != goodKey || env["SHEEPDOG_VOICE_PROVIDER"] != "gemini" || env["SHEEPDOG_BRAIN_PROVIDER"] != "gemini" {
		t.Errorf("env = %v", keysOf(env))
	}
	state := f.get(t, "/api/setup/state")
	var logged bytes.Buffer
	evs, _, _ := f.h.log.Since(0, 100000)
	for _, ev := range evs {
		b, _ := json.Marshal(ev)
		logged.Write(b)
	}
	if !strings.Contains(logged.String(), "web.setup_saved") || !strings.Contains(logged.String(), "GEMINI_API_KEY") {
		t.Fatalf("the event log does not have the save (so the check below proves nothing): %d bytes", logged.Len())
	}
	// The cards, cost lines and summary template come from the daemon
	// (onboard.Start), the table the terminal setup prints from too.
	var served struct{ Start onboard.StartInfo }
	if err := json.Unmarshal([]byte(state), &served); err != nil || !reflect.DeepEqual(served.Start, onboard.Start()) {
		t.Errorf("state.start = %+v (%v)", served.Start.Cards, err)
	}
	if strings.Contains(state, goodKey) || strings.Contains(logged.String(), goodKey) || strings.Contains(logged.String(), bad) {
		t.Error("a key reached the state or the event log")
	}
}

func keysOf(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestSetupKeysKeepsTheSavedKey: an empty field with a saved key keeps
// it (setup run twice), and going from DeepSeek back to Gemini drops
// DeepSeek's model.
func TestSetupKeysKeepsTheSavedKey(t *testing.T) {
	cfg := config.Default()
	cfg.Gemini.APIKey = goodKey
	cfg.DeepSeek.APIKey = "sk-saved"
	f := newSetupFixture(t, cfg)
	if err := onboard.UpsertEnvFile(f.env, map[string]string{"GEMINI_API_KEY": goodKey, "SHEEPDOG_BRAIN_PROVIDER": "deepseek", "SHEEPDOG_BRAIN_MODEL": "deepseek-flash", "OTHER": "kept"}); err != nil {
		t.Fatal(err)
	}
	code, body := f.post(t, "/api/setup/keys", `{"gemini_key":"","orchestrator":"gemini"}`)
	if code != 200 || !strings.Contains(body, "keeping the saved key") {
		t.Fatalf("%d %s", code, body)
	}
	env, _ := onboard.ReadEnvFile(f.env)
	if env["GEMINI_API_KEY"] != goodKey || env["SHEEPDOG_BRAIN_PROVIDER"] != "gemini" || env["OTHER"] != "kept" {
		t.Errorf("env = %v", keysOf(env))
	}
	if _, ok := env["SHEEPDOG_BRAIN_MODEL"]; ok {
		t.Error("DeepSeek's model stayed behind")
	}
}

// TestSetupCompatAddsTheProvider: an OpenAI-compatible orchestrator
// (a loopback one needs no key) is added to a new config that loads.
func TestSetupCompatAddsTheProvider(t *testing.T) {
	cfg := config.Default()
	cfg.Gemini.APIKey = goodKey
	f := newSetupFixture(t, cfg)
	compat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":[{"id":"local-model"}]}`)
	}))
	defer compat.Close()
	code, body := f.post(t, "/api/setup/keys", `{"orchestrator":"compat","compat":{"name":"Ollama","base_url":"`+compat.URL+`","model":"local-model"}}`)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	loaded, err := config.Load(filepath.Join(f.dir, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := loaded.Brain.CompatProvider("ollama"); !ok || c.Model != "local-model" {
		t.Errorf("compat provider = %+v %v", c, ok)
	}
	env, _ := onboard.ReadEnvFile(f.env)
	if env["SHEEPDOG_BRAIN_PROVIDER"] != "ollama" || env["SHEEPDOG_BRAIN_MODEL"] != "local-model" {
		t.Errorf("env = %v", env)
	}
}

// TestSetupPhoneAccess: phone access binds every address; off goes back
// to loopback. No secret is written: devices pair with a one-time code.
func TestSetupPhoneAccess(t *testing.T) {
	f := newSetupFixture(t, config.Default())
	if code, body := f.post(t, "/api/setup/phone", `{"enable":true}`); code != 200 || strings.Contains(body, "token") {
		t.Fatalf("enable: %d %s", code, body)
	}
	f.waitRestart(t)
	env, _ := onboard.ReadEnvFile(f.env)
	if env["SHEEPDOG_WEB_BIND"] != "0.0.0.0" || len(env) != 1 {
		t.Fatalf("env = %v", keysOf(env))
	}
	if code, _ := f.post(t, "/api/setup/phone", `{"enable":false}`); code != 200 {
		t.Fatal("off")
	}
	env, _ = onboard.ReadEnvFile(f.env)
	if env["SHEEPDOG_WEB_BIND"] != "127.0.0.1" {
		t.Errorf("off: %v", keysOf(env))
	}
}

// TestSetupPhoneConnected: a paired device's request from another machine
// shows as the phone connecting.
func TestSetupPhoneConnected(t *testing.T) {
	cfg := config.Default()
	cfg.Web.Bind = "0.0.0.0"
	f := newSetupFixture(t, cfg)
	d := f.h.pairDevice()
	mux := f.h.srv.Handler()
	r := httptest.NewRequest("GET", "/api/state", nil)
	r.RemoteAddr = "192.168.1.77:4000"
	r.TLS = &tls.ConnectionState{}
	r.Header.Set("Authorization", "Bearer "+ticketPrefix+d.ticket)
	mux.ServeHTTP(httptest.NewRecorder(), r)
	body := f.get(t, "/api/setup/state")
	var st SetupState
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Phone.Enabled || !st.Phone.Connected || st.Phone.Remote != "192.168.1.77" {
		t.Errorf("phone = %+v", st.Phone)
	}
	if strings.Contains(body, d.ticket) {
		t.Error("the ticket is in the state")
	}
}

// TestSetupPhoneExplain: the state says which address the QR leads with.
func TestSetupPhoneExplain(t *testing.T) {
	cfg := config.Default()
	cfg.Web.Bind = "0.0.0.0"
	f := newSetupFixture(t, cfg)
	old := pairSysAddrs
	t.Cleanup(func() { pairSysAddrs = old })
	if err := f.h.srv.Listen("0.0.0.0:0"); err != nil { // the daemon as phone access binds it
		t.Fatal(err)
	}
	for _, c := range []struct {
		sys  []pair.IfaceAddr
		want string
	}{
		{[]pair.IfaceAddr{{Iface: "en0", IP: net.ParseIP("192.168.1.20")}, {Iface: "utun3", IP: net.ParseIP("198.18.0.1")}}, "Uses your Wi-Fi address 192.168.1.20: the phone must be on the same Wi-Fi"},
		{[]pair.IfaceAddr{{Iface: "en0", IP: net.ParseIP("192.168.1.20")}, {Iface: "utun5", IP: net.ParseIP("100.101.102.103")}}, "Uses your Tailscale address 100.101.102.103: works anywhere your phone is on Tailscale"},
	} {
		sys := c.sys
		pairSysAddrs = func() ([]pair.IfaceAddr, error) { return sys, nil }
		var st SetupState
		if err := json.Unmarshal([]byte(f.get(t, "/api/setup/state")), &st); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(st.Phone.Explain, c.want) {
			t.Errorf("explain = %q, want %q", st.Phone.Explain, c.want)
		}
	}
}

// TestSetupDemoRoutes: start, ping and stop go to the demo control.
func TestSetupDemoRoutes(t *testing.T) {
	f := newSetupFixture(t, config.Default())
	for _, a := range []string{"start", "ping", "stop"} {
		if code, body := f.post(t, "/api/setup/demo", `{"action":"`+a+`"}`); code != 200 {
			t.Fatalf("%s: %d %s", a, code, body)
		}
	}
	if got := strings.Join(f.demo.calls(), ","); got != "start,ping,stop" {
		t.Errorf("calls %s", got)
	}
	if code, _ := f.post(t, "/api/setup/demo", `{"action":"explode"}`); code != 400 {
		t.Errorf("bad action: %d", code)
	}
}

type fakeDemo struct {
	mu      sync.Mutex
	log     []string
	on      bool
	lastCfg config.Config
}

func (d *fakeDemo) calls() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string{}, d.log...)
}
func (d *fakeDemo) Start(cfg config.Config) (DemoState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.log, d.on, d.lastCfg = append(d.log, "start"), true, cfg
	return DemoState{Running: true, URL: "http://127.0.0.1:7778"}, nil
}
func (d *fakeDemo) Stop(string) {
	d.mu.Lock()
	d.log, d.on = append(d.log, "stop"), false
	d.mu.Unlock()
}
func (d *fakeDemo) Ping() { d.mu.Lock(); d.log = append(d.log, "ping"); d.mu.Unlock() }
func (d *fakeDemo) State() DemoState {
	d.mu.Lock()
	defer d.mu.Unlock()
	return DemoState{Running: d.on}
}

func TestHerdrBackendSwitch(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	f := newSetupFixture(t, cfg)
	f.h.srv.deps.HerdrBackend = config.HerdrBackendHerdr
	f.h.srv.deps.HerdrBackends = func(context.Context) []string { return []string{config.HerdrBackendHC} }

	if code, body := f.h.sendJSON(http.MethodPut, "/api/herdr/backend", map[string]any{"backend": "tmux"}, nil); code != http.StatusBadRequest {
		t.Fatalf("bad backend = %d %s, want 400", code, body)
	}
	if code, body := f.h.sendJSON(http.MethodPut, "/api/herdr/backend", map[string]any{"backend": "herdr"}, nil); code != http.StatusConflict || !strings.Contains(body, "herdr-tui is not running") {
		t.Fatalf("unavailable backend = %d %s, want 409 not running", code, body)
	}
	f.h.srv.deps.HerdrOverride = "set by SHEEPDOG_HERDR_BACKEND in the environment"
	if code, body := f.h.sendJSON(http.MethodPut, "/api/herdr/backend", map[string]any{"backend": "hc"}, nil); code != http.StatusConflict || !strings.Contains(body, "SHEEPDOG_HERDR_BACKEND") {
		t.Fatalf("overridden = %d %s, want 409 override reason", code, body)
	}
	f.h.srv.deps.HerdrOverride = ""
	var out map[string]string
	if code, body := f.h.sendJSON(http.MethodPut, "/api/herdr/backend", map[string]any{"backend": "hc"}, &out); code != http.StatusOK || out["backend"] != "hc" {
		t.Fatalf("switch to hc = %d %s, want 200 hc", code, body)
	}
	if reason := f.waitRestart(t); !strings.Contains(reason, "hc") {
		t.Errorf("restart reason = %q, want hc", reason)
	}
	data, err := os.ReadFile(f.env)
	if err != nil || !strings.Contains(string(data), "SHEEPDOG_HERDR_BACKEND=hc") {
		t.Errorf("env file = %q (%v), want SHEEPDOG_HERDR_BACKEND=hc", string(data), err)
	}
}

// TestSetupUsesBoundPortAfterEphemeralListen proves setup checks and demo start
// resolve Web.Port from the bound listener when configured with port 0.
func TestSetupUsesBoundPortAfterEphemeralListen(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(cfg.DataDir, "plans.json"), []byte("[{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Web.Port = 0
	cfg.Assistants.GatewayURL = "https://127.0.0.1:1"
	_ = os.WriteFile(filepath.Join(cfg.DataDir, "assistants.json"), []byte("[{"), 0o600)
	f := newSetupFixture(t, cfg)
	var funnelPort int
	f.h.srv.deps.TailscaleFunnel = func(_ context.Context, port int) (bool, error) {
		funnelPort = port
		return false, nil
	}
	if err := f.h.srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.h.srv.Serve(ctx, time.Second) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	_, portStr, err := net.SplitHostPort(f.h.srv.Addr())
	if err != nil {
		t.Fatal(err)
	}
	bound, err := strconv.Atoi(portStr)
	if err != nil || bound <= 0 {
		t.Fatalf("bound port %q: %v", portStr, err)
	}
	base := "http://" + f.h.srv.Addr()

	resp, err := http.Get(base + "/api/setup/checks")
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Checks []SetupCheck `json:"checks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		_ = resp.Body.Close()
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	wantAddr := "127.0.0.1:" + portStr
	var found bool
	for _, c := range out.Checks {
		if c.Name == "web port" {
			found = true
			if !strings.Contains(c.Detail, wantAddr) {
				t.Errorf("web port detail = %q, want %q", c.Detail, wantAddr)
			}
		}
	}
	if !found || !strings.Contains(fmt.Sprint(out.Checks), "assistants.json is damaged") {
		t.Fatalf("missing web port or assistants check: %+v", out.Checks)
	}
	if !slices.ContainsFunc(out.Checks, func(c SetupCheck) bool { return c.Name == "plans" }) {
		t.Errorf("no check says that plans.json cannot be read: %+v", out.Checks)
	}
	if funnelPort != bound {
		t.Errorf("TailscaleFunnel port = %d, want %d", funnelPort, bound)
	}

	dresp, err := http.Post(base+"/api/setup/demo", "application/json", strings.NewReader(`{"action":"start"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = dresp.Body.Close()
	if dresp.StatusCode != http.StatusOK {
		t.Fatalf("/api/setup/demo status = %d", dresp.StatusCode)
	}
	f.demo.mu.Lock()
	gotDemoPort := f.demo.lastCfg.Web.Port
	f.demo.mu.Unlock()
	if gotDemoPort != bound {
		t.Errorf("demo Start Web.Port = %d, want %d", gotDemoPort, bound)
	}
}

type setupTransport func(*http.Request) string

func (f setupTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(f(r)))}, nil
}

// A DeepSeek key whose balance is used up is not saved: it would only fail
// at the first question.
func TestSetupRefusesAKeyWithoutBalance(t *testing.T) {
	cfg := config.Default()
	cfg.Gemini.APIKey = goodKey
	f := newSetupFixture(t, cfg)
	f.sd.Endpoints.HTTP = &http.Client{Transport: setupTransport(func(r *http.Request) string {
		if strings.HasSuffix(r.URL.Path, "/user/balance") {
			return `{"is_available":false}`
		}
		return `{"data":[{"id":"deepseek-flash"}]}`
	})}
	code, body := f.post(t, "/api/setup/keys", `{"orchestrator":"deepseek","deepseek_key":"sk-empty-account"}`)
	if code != 422 || !strings.Contains(body, `"problem": "balance"`) || strings.Contains(body, "sk-empty-account") {
		t.Errorf("%d %s", code, body)
	}
	if _, err := os.Stat(f.env); !os.IsNotExist(err) {
		t.Errorf("the env file was written: %v", err)
	}
}

// The setup state carries the account problems in force, in the daemon's
// words.
func TestSetupStateAlerts(t *testing.T) {
	f := newSetupFixture(t, config.Default())
	alerts := func() []SetupAlert {
		var st SetupState
		if err := json.Unmarshal([]byte(f.get(t, "/api/setup/state")), &st); err != nil {
			t.Fatal(err)
		}
		return st.Alerts
	}
	if a := alerts(); a == nil || len(a) != 0 {
		t.Errorf("no problem: %#v, want an empty list", a)
	}
	a := brain.NewAccountAlert(brain.RoleOrchestrator, brain.ProviderGemini, brain.ProblemQuota, false)
	a.Message = "The orchestrator's Gemini quota is used up until midnight."
	f.h.srv.deps.Accounts.Report(a)
	if got, want := alerts(), (SetupAlert{"orchestrator", "gemini", "quota", a.Message, a.Fix}); len(got) != 1 || got[0] != want {
		t.Errorf("alerts = %+v, want %+v", got, want)
	}
}
