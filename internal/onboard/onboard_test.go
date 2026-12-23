package onboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/gemini"
)

const goodKey = "AIza-good-key-0123456789"

// fakeAPI answers the Gemini, OpenAI, DeepSeek and OpenRouter calls the
// checks make, keyed on the credentials, and records every URL.
type fakeAPI struct {
	srv  *httptest.Server
	mu   sync.Mutex
	urls []string
	// toolCall: the chat completion calls the probe tool.
	toolCall bool
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{toolCall: true}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.urls = append(f.urls, r.URL.String())
		toolCall := f.toolCall
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		auth := r.Header.Get("Authorization")
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1beta/models"):
			switch r.Header.Get("x-goog-api-key") {
			case goodKey:
				_, _ = io.WriteString(w, `{"models":[{"name":"models/gemini-3.5-flash"},{"name":"models/gemini-3.8-live"}]}`)
			case "quota-key":
				w.WriteHeader(429)
				_, _ = io.WriteString(w, `{"error":{"code":429,"message":"Quota exceeded for metric generate_content_free_tier_requests","status":"RESOURCE_EXHAUSTED"}}`)
			default:
				w.WriteHeader(400)
				_, _ = io.WriteString(w, `{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}`)
			}
		case auth == "Bearer broke-key":
			w.WriteHeader(402)
			_, _ = io.WriteString(w, `{"error":{"message":"Insufficient Balance"}}`)
		case auth == "Bearer masked-key":
			w.WriteHeader(401)
			_, _ = io.WriteString(w, `{"error":{"message":"Authentication Fails, Your api key: ****qzxv is invalid"}}`)
		case auth != "Bearer good" && auth != "":
			w.WriteHeader(401)
			_, _ = io.WriteString(w, `{"error":{"message":"Authentication Fails"}}`)
		case strings.HasSuffix(r.URL.Path, "/models"):
			_, _ = io.WriteString(w, `{"data":[{"id":"m1"},{"id":"m2"},{"id":"m3"}]}`)
		case strings.HasSuffix(r.URL.Path, "/user/balance"):
			_, _ = io.WriteString(w, `{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"42.50"}]}`)
		case strings.HasSuffix(r.URL.Path, "/key"):
			_, _ = io.WriteString(w, `{"data":{"usage":61.25,"limit":5,"limit_remaining":3.75}}`)
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			msg := map[string]any{"role": "assistant", "content": "ready"}
			if toolCall {
				msg = map[string]any{"role": "assistant", "content": "", "tool_calls": []map[string]any{{"id": "c1", "type": "function", "function": map[string]any{"name": probeTool, "arguments": "{}"}}}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"index": 0, "finish_reason": "stop", "message": msg}}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) endpoints() Endpoints {
	return Endpoints{GeminiBase: f.srv.URL, OpenAIBase: f.srv.URL + "/oai/v1"}
}

func TestCheckGeminiKey(t *testing.T) {
	f := newFakeAPI(t)
	ctx := context.Background()
	if r := CheckGeminiKey(ctx, f.endpoints(), goodKey); r.Status != OK || !strings.Contains(r.Detail, "2 models") {
		t.Errorf("good: %+v", r)
	}
	r := CheckGeminiKey(ctx, f.endpoints(), "bad-key")
	if r.Status != Fail || !strings.Contains(r.Detail, "rejected the key") || !strings.Contains(r.Fix, "GEMINI_API_KEY") {
		t.Errorf("bad: %+v", r)
	}
	if r := CheckGeminiKey(ctx, f.endpoints(), "quota-key"); r.Status != Fail || !strings.Contains(r.Detail, "quota is used up") {
		t.Errorf("quota: %+v", r)
	}
	if r := CheckGeminiKey(ctx, f.endpoints(), ""); r.Status != Fail || !strings.Contains(r.Fix, "aistudio") {
		t.Errorf("empty: %+v", r)
	}
	for _, u := range f.urls {
		if strings.Contains(u, "key") && strings.Contains(u, "AIza") {
			t.Errorf("key in URL: %s", u)
		}
	}
}

func TestCheckCompat(t *testing.T) {
	f := newFakeAPI(t)
	ctx := context.Background()
	off := false
	rs := CheckCompat(ctx, f.endpoints(), Compat{Name: brain.ProviderDeepSeek, BaseURL: f.srv.URL, APIKey: "good", KeyEnv: "DEEPSEEK_API_KEY", Model: "deepseek-flash", Thinking: &off}, true)
	if len(rs) != 3 || rs[0].Status != OK || rs[1].Detail != "42.50 CNY left" || rs[2].Status != OK {
		t.Errorf("deepseek: %+v", rs)
	}
	rs = CheckCompat(ctx, f.endpoints(), Compat{Name: "openrouter", BaseURL: f.srv.URL + "/openrouter.ai/api/v1", APIKey: "good", KeyEnv: "OPENROUTER_API_KEY", Model: "x/y"}, false)
	if len(rs) != 2 || rs[1].Detail != "$3.75 of $5.00 left" {
		t.Errorf("openrouter: %+v", rs)
	}
	rs = CheckCompat(ctx, f.endpoints(), Compat{Name: "groq", BaseURL: f.srv.URL + "/v1", APIKey: "nope", KeyEnv: "GROQ_API_KEY", Model: "m"}, true)
	if len(rs) != 1 || rs[0].Status != Fail || !strings.Contains(rs[0].Fix, "GROQ_API_KEY") {
		t.Errorf("invalid: %+v", rs)
	}
	rs = CheckCompat(ctx, f.endpoints(), Compat{Name: brain.ProviderDeepSeek, BaseURL: f.srv.URL, APIKey: "broke-key", KeyEnv: "DEEPSEEK_API_KEY"}, false)
	if rs[0].Status != Fail || !strings.Contains(rs[0].Detail, "balance is used up") || !strings.Contains(rs[0].Fix, "top up") {
		t.Errorf("402: %+v", rs)
	}
	if rs := CheckCompat(ctx, f.endpoints(), Compat{Name: "x", BaseURL: f.srv.URL, KeyEnv: "X_API_KEY"}, false); rs[0].Status != Fail || !strings.Contains(rs[0].Detail, "X_API_KEY is not set") {
		t.Errorf("no key: %+v", rs)
	}
	rs = CheckCompat(ctx, f.endpoints(), Compat{Name: brain.ProviderDeepSeek, BaseURL: f.srv.URL, APIKey: "masked-key", KeyEnv: "DEEPSEEK_API_KEY"}, false)
	if rs[0].Status != Fail || !strings.Contains(rs[0].Detail, "Authentication Fails") || strings.Contains(rs[0].Detail, "qzxv") {
		t.Errorf("masked key: %+v", rs)
	}
	f.mu.Lock()
	f.toolCall = false
	f.mu.Unlock()
	rs = CheckCompat(ctx, f.endpoints(), Compat{Name: "ollama", BaseURL: f.srv.URL + "/v1", NoKey: true, Model: "small"}, true)
	if len(rs) != 2 || !strings.Contains(rs[0].Detail, "local server") || rs[1].Status != Warn {
		t.Errorf("no tool call: %+v", rs)
	}
}

func TestCheckOpenAIVoiceKey(t *testing.T) {
	f := newFakeAPI(t)
	ctx := context.Background()
	if r := CheckOpenAIVoiceKey(ctx, f.endpoints(), ""); r.Status != Skip {
		t.Errorf("unset: %+v", r)
	}
	if r := CheckOpenAIVoiceKey(ctx, f.endpoints(), "good"); r.Status != OK {
		t.Errorf("good: %+v", r)
	}
	if r := CheckOpenAIVoiceKey(ctx, f.endpoints(), "bad"); r.Status != Fail || !strings.Contains(r.Fix, "OPENAI_API_KEY") {
		t.Errorf("bad: %+v", r)
	}
}

func TestCheckPort(t *testing.T) {
	ctx := context.Background()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	if r := CheckPort(ctx, nil, "127.0.0.1", port); r.Status != OK || !strings.Contains(r.Detail, "free") {
		t.Errorf("free: %+v", r)
	}
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"name":"sheepdog","version":"v1.2.3"}`)
	}))
	defer daemon.Close()
	dport, _ := strconv.Atoi(daemon.URL[strings.LastIndex(daemon.URL, ":")+1:])
	if r := CheckPort(ctx, nil, "0.0.0.0", dport); r.Status != OK || !strings.Contains(r.Detail, "daemon is up") {
		t.Errorf("daemon: %+v", r)
	}
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	oport, _ := strconv.Atoi(other.URL[strings.LastIndex(other.URL, ":")+1:])
	if r := CheckPort(ctx, nil, "127.0.0.1", oport); r.Status != Fail {
		t.Errorf("other: %+v", r)
	}
}

func TestCheckBindPushVoice(t *testing.T) {
	// Devices paired over the network cannot reach a daemon on loopback:
	// doctor warns and says how to turn phone access on.
	for _, tc := range []struct {
		bind    string
		remote  int
		want    Status
		detail  string
		fixHint string
	}{
		{"127.0.0.1", 0, OK, "this machine only", ""},
		{"127.0.0.1", 2, Warn, "2 device(s) paired over the network cannot reach it", "sheepdog setup"},
		{"0.0.0.0", 0, OK, "paired devices", ""},
		{"0.0.0.0", 3, OK, "paired devices", ""},
	} {
		r := CheckBind(config.Web{Bind: tc.bind}, tc.remote)
		if r.Status != tc.want || !strings.Contains(r.Detail, tc.detail) || !strings.Contains(r.Fix, tc.fixHint) {
			t.Errorf("CheckBind(%s, %d) = %+v", tc.bind, tc.remote, r)
		}
	}

	ctx := context.Background()
	if r := CheckPush(ctx, Endpoints{}, config.Push{Mode: config.PushModeOff}); r.Status != Skip {
		t.Errorf("off: %+v", r)
	}
	if r := CheckPush(ctx, Endpoints{}, config.Push{APNs: config.APNs{KeyID: "K"}, Relay: config.PushRelay{URL: "https://relay.example"}}); r.Status != Fail {
		t.Errorf("partial: %+v", r)
	}
	if r := CheckPush(ctx, Endpoints{}, config.Push{Mode: config.PushModeAPNs}); r.Status != Fail {
		t.Errorf("apns, empty: %+v", r)
	}
	// The shared relay's URL before its first deploy is a placeholder.
	if r := CheckPush(ctx, Endpoints{}, config.Push{Relay: config.PushRelay{URL: "https://sheepdog-relay.REPLACE.workers.dev"}}); r.Status != Warn || !strings.Contains(r.Detail, "not deployed") {
		t.Errorf("placeholder relay: %+v", r)
	}
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/health" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"version":"1.0.0"}`))
	}))
	defer relay.Close()
	if r := CheckPush(ctx, Endpoints{HTTP: relay.Client()}, config.Push{Relay: config.PushRelay{URL: relay.URL}}); r.Status != OK || !strings.Contains(r.Detail, "end-to-end") {
		t.Errorf("relay up: %+v", r)
	}
	if r := CheckPush(ctx, Endpoints{HTTP: relay.Client()}, config.Push{Relay: config.PushRelay{URL: relay.URL + "/nope"}}); r.Status != Fail {
		t.Errorf("relay wrong: %+v", r)
	}
	p8 := filepath.Join(t.TempDir(), "AuthKey.p8")
	if err := os.WriteFile(p8, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A complete [push.apns] with the mode unset is the apns mode.
	a := config.Push{APNs: config.APNs{KeyPath: p8, KeyID: "K", TeamID: "T", Topic: "com.example.app"}}
	if r := CheckPush(ctx, Endpoints{}, a); r.Status != Warn {
		t.Errorf("readable: %+v", r)
	}
	_ = os.Chmod(p8, 0o600)
	if r := CheckPush(ctx, Endpoints{}, a); r.Status != OK || !strings.Contains(r.Detail, "apns") {
		t.Errorf("ok: %+v", r)
	}

	cfg := config.Default()
	if r := CheckVoice(cfg); r.Status != Fail {
		t.Errorf("no key: %+v", r)
	}
	cfg.Gemini.APIKey = "k"
	if r := CheckVoice(cfg); r.Status != OK {
		t.Errorf("gemini: %+v", r)
	}
	cfg.Voice.Provider = "openai"
	if r := CheckVoice(cfg); r.Status != Fail || !strings.Contains(r.Fix, "OPENAI_API_KEY") {
		t.Errorf("openai: %+v", r)
	}
}

func TestEnvFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", ".env")
	if err := UpsertEnvFile(path, map[string]string{"B": "2", "A": "1"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# keep me\nA=1\nOTHER=\"x y\"\n\nB=2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := UpsertEnvFile(path, map[string]string{"B": "3", "C": "4"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if got := string(data); got != "# keep me\nA=1\nOTHER=\"x y\"\n\nB=3\nC=4\n" {
		t.Errorf("file = %q", got)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o", st.Mode().Perm())
	}
	m, err := ReadEnvFile(path)
	if err != nil || m["OTHER"] != "x y" || m["B"] != "3" {
		t.Errorf("read = %v %v", m, err)
	}
	if err := UpsertEnvFile(path, map[string]string{"D": "a\nb"}); err == nil {
		t.Error("a value with a newline was written")
	}
	if m, err := ReadEnvFile(filepath.Join(t.TempDir(), "none")); err != nil || len(m) != 0 {
		t.Errorf("missing = %v %v", m, err)
	}
}

// Doctor runs every check and never prints a key.
func TestDoctor(t *testing.T) {
	f := newFakeAPI(t)
	t.Setenv("PATH", t.TempDir()) // with hc on PATH the herdr line is herdr-core's
	cfg := config.Default()
	cfg.Herdr.Socket = filepath.Join(t.TempDir(), "none.sock")
	cfg.Herdr.HCSocket = filepath.Join(t.TempDir(), "none-hc.sock")
	cfg.Gemini.APIKey = goodKey
	cfg.Brain.OpenAICompat = []config.OpenAICompat{{Name: "openrouter", BaseURL: f.srv.URL + "/v1", APIKeyEnv: "OPENROUTER_API_KEY", Model: "x/y", APIKey: "good"}, {Name: "groq", BaseURL: "https://api.groq.com/openai/v1", APIKeyEnv: "GROQ_API_KEY", Model: "m"}}
	cfg.Brain.Provider = "openrouter"
	cfg.Push.Mode = config.PushModeOff // the relay check has its own test; no network here
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	cfg.Web.Port = l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	cfgFile := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(cfgFile, []byte("# config\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rs := Doctor(context.Background(), cfg, DoctorOptions{Endpoints: f.endpoints(), Probe: true, ConfigPath: cfgFile})
	byName := map[string]Result{}
	var all strings.Builder
	for _, r := range rs {
		byName[r.Name] = r
		all.WriteString(r.Line() + "\n")
	}
	for name, want := range map[string]Status{"herdr-tui": Fail, "gemini key": OK, "openrouter key": OK, "openrouter tools": OK, "groq key": Skip, "orchestrator": OK, "voice": OK, "web port": OK, "bind": OK, "push": Skip, "openai voice key": Skip, "config file": Warn} {
		if r, ok := byName[name]; !ok || r.Status != want {
			t.Errorf("%s = %+v (present=%v), want %v\n%s", name, r, ok, want, all.String())
		}
	}
	if strings.Contains(all.String(), goodKey) || strings.Contains(all.String(), "Bearer good") {
		t.Error("a key leaked into the output")
	}
	if !Failed(rs) {
		t.Error("Failed = false with herdr down")
	}
	cfg.Brain.Provider = "groq"
	if r := checkOrchestrator(cfg); r.Status != Fail || !strings.Contains(r.Detail, "GROQ_API_KEY") {
		t.Errorf("orchestrator without key: %+v", r)
	}
}

func TestDoctorFailsOnActiveTailscaleFunnel(t *testing.T) {
	f := newFakeAPI(t)
	cfg := config.Default()
	cfg.Herdr.Socket = filepath.Join(t.TempDir(), "none.sock")
	cfg.Herdr.HCSocket = filepath.Join(t.TempDir(), "none-hc.sock")
	cfg.Gemini.APIKey = goodKey
	cfg.Push.Mode = config.PushModeOff
	cfg.Web.Port = 1 // closed: no daemon on this machine is asked

	rs := Doctor(context.Background(), cfg, DoctorOptions{
		Endpoints: f.endpoints(),
		TailscaleFunnel: func(_ context.Context, port int) (bool, error) {
			return port == 1, nil
		},
	})
	var found *Result
	for i := range rs {
		if rs[i].Name == "tailscale funnel" {
			found = &rs[i]
			break
		}
	}
	if found == nil || found.Status != Fail || !strings.Contains(found.Fix, "tailscale funnel reset") {
		t.Fatalf("tailscale funnel check = %+v, want Fail with tailscale funnel reset fix", found)
	}
}

func TestAccountProblemOf(t *testing.T) {
	for _, tc := range []struct {
		status int
		msg    string
		want   brain.AccountProblem
	}{
		{401, "Authentication Fails", brain.ProblemInvalidKey},
		{403, "PERMISSION_DENIED", brain.ProblemInvalidKey},
		{400, "API key not valid. Please pass a valid API key.", brain.ProblemInvalidKey},
		{400, "bad tool schema", brain.ProblemNone},
		{402, "Insufficient Balance", brain.ProblemBalance},
		{429, "Quota exceeded for metric", brain.ProblemQuota},
		{429, "Rate limit reached, slow down", brain.ProblemNone},
		{503, "overloaded", brain.ProblemNone},
	} {
		if got := brain.AccountProblemOf(tc.status, tc.msg); got != tc.want {
			t.Errorf("%d %q = %q, want %q", tc.status, tc.msg, got, tc.want)
		}
	}
}

// doctor checks the Gemini key only when a configured provider uses it: not
// for an OpenAI voice with a non-Gemini (or disabled) orchestrator, even
// with no key or a stale one in the env file.
func TestGeminiKeyOnlyWhenNeeded(t *testing.T) {
	f := newFakeAPI(t)
	cfg := config.Default()
	cfg.Voice.Provider = "openai"
	cfg.Brain.Provider = "deepseek"
	for _, key := range []string{"", "stale-key"} {
		cfg.Gemini.APIKey, cfg.Gemini.OldKeys = key, []string{"old"}
		rs := checkGeminiKeys(context.Background(), f.endpoints(), cfg)
		if len(rs) != 1 || rs[0].Status != Skip {
			t.Errorf("openai voice + deepseek, key %q: %+v, want one Skip", key, rs)
		}
	}
	cfg.Gemini.APIKey = ""
	cfg.Brain.Provider = "gemini"
	cfg.Brain.Enabled = false
	if rs := checkGeminiKeys(context.Background(), f.endpoints(), cfg); rs[0].Status != Skip {
		t.Errorf("openai voice + disabled gemini orchestrator: %+v, want Skip", rs)
	}
	cfg.Brain.Enabled = true
	if rs := checkGeminiKeys(context.Background(), f.endpoints(), cfg); rs[0].Status != Fail {
		t.Errorf("openai voice + enabled gemini orchestrator, no key: %+v, want Fail", rs)
	}
	cfg.Voice.Provider = "gemini"
	cfg.Brain.Provider = "deepseek"
	if rs := checkGeminiKeys(context.Background(), f.endpoints(), cfg); rs[0].Status != Fail {
		t.Errorf("gemini voice, no key: %+v, want Fail", rs)
	}
	// Several keys from an older setup: the used one is checked, the rest get
	// one line together, which stops nothing.
	cfg.Gemini.APIKey, cfg.Gemini.OldKeys = goodKey, []string{"old-1", "old-2"}
	rs := checkGeminiKeys(context.Background(), f.endpoints(), cfg)
	if len(rs) != 2 || rs[0].Status != OK || rs[1].Status != Warn || !strings.Contains(rs[1].Detail, "not used any more") {
		t.Errorf("old keys: %+v, want the key ok and one Warn", rs)
	}
}

func TestCheckHerdrFollowsBackend(t *testing.T) {
	dir, err := os.MkdirTemp("", "sdhc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	hcSock, none := filepath.Join(dir, "hc.sock"), filepath.Join(dir, "none.sock")
	// PATH holds only the fake programs a row names: the machine's own
	// herdr and hc must not decide the result.
	bins := map[string]string{}
	for _, set := range []string{"", "hc", "hc herdr", "herdr"} {
		b := filepath.Join(dir, "bin-"+strings.ReplaceAll(set, " ", "-"))
		if err := os.MkdirAll(b, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, prog := range strings.Fields(set) {
			if err := os.WriteFile(filepath.Join(b, prog), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		bins[set] = b
	}
	t.Setenv("PATH", bins[""])
	l, err := net.Listen("unix", hcSock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	for _, tc := range []struct {
		h    config.Herdr
		want Status
	}{
		{config.Herdr{Backend: config.HerdrBackendAuto, Socket: none, HCSocket: hcSock}, OK},
		{config.Herdr{Backend: config.HerdrBackendHC, Socket: none, HCSocket: hcSock}, OK},
		{config.Herdr{Backend: config.HerdrBackendHC, Socket: none, HCSocket: none}, Fail},
		{config.Herdr{Backend: config.HerdrBackendHerdr, Socket: none, HCSocket: hcSock}, Fail},
	} {
		if r := CheckHerdr(tc.h); r.Status != tc.want {
			t.Errorf("CheckHerdr(%+v) = %v %q, want %v", tc.h, r.Status, r.Detail, tc.want)
		}
	}

	// HerdrTarget names the program CheckHerdr checked, with its socket
	// (sheepdog status prints it).
	for _, tc := range []struct {
		h            config.Herdr
		name, socket string
	}{
		{config.Herdr{Backend: config.HerdrBackendAuto, Socket: none, HCSocket: hcSock}, "herdr-core", hcSock},
		{config.Herdr{Backend: config.HerdrBackendAuto, Socket: none, HCSocket: none}, "herdr-tui", none},
		{config.Herdr{Backend: config.HerdrBackendHC, Socket: none, HCSocket: hcSock}, "herdr-core", hcSock},
		{config.Herdr{Backend: config.HerdrBackendHerdr, Socket: none, HCSocket: hcSock}, "herdr-tui", none},
	} {
		if name, socket := HerdrTarget(tc.h); name != tc.name || socket != tc.socket {
			t.Errorf("HerdrTarget(%+v) = %s %s, want %s %s", tc.h, name, socket, tc.name, tc.socket)
		}
	}

	// auto with neither herdr answering follows the one installed: only
	// hc on PATH means herdr-core, whose fix starts it, not herdr-tui's
	// install hint.
	auto := config.Herdr{Backend: config.HerdrBackendAuto, Socket: none, HCSocket: none}
	for _, tc := range []struct {
		path, name, fix string
	}{
		{"hc", "herdr-core", "hc server start"},
		{"hc herdr", "herdr-tui", "start herdr-tui"},
		{"herdr", "herdr-tui", "start herdr-tui"},
		{"", "herdr-tui", HerdrInstallHint},
	} {
		t.Setenv("PATH", bins[tc.path])
		r := CheckHerdr(auto)
		name, _ := HerdrTarget(auto)
		if r.Name != tc.name || name != tc.name || r.Status != Fail || !strings.Contains(r.Fix, tc.fix) {
			t.Errorf("PATH %q: CheckHerdr = %+v, HerdrTarget = %s, want %s with fix %q", tc.path, r, name, tc.name, tc.fix)
		}
	}
}

// TestLinkCauses: only a key that is missing or rejected explains the
// voice line: it then fails too and its fix says to fix the key first (the
// setup page shows that fix). A key that cannot be checked (offline) blames
// nothing; with the OpenAI
// voice set up it only warns. The orchestrator line is never changed: the
// daemon keeps it on with a rejected key.
func TestLinkCauses(t *testing.T) {
	f := newFakeAPI(t)
	ctx := context.Background()
	rejected := CheckGeminiKey(ctx, f.endpoints(), "AIza-wrong")
	missing := CheckGeminiKey(ctx, f.endpoints(), "")
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	offline := CheckGeminiKey(ctx, Endpoints{GeminiBase: closed.URL}, goodKey)
	good := CheckGeminiKey(ctx, f.endpoints(), goodKey)
	if rejected.Status != Fail || missing.Status != Fail || offline.Status != Fail || good.Status != OK {
		t.Fatalf("fixtures: %v %v %v %v", rejected.Status, missing.Status, offline.Status, good.Status)
	}

	cfg := config.Default()
	cfg.Brain.Enabled = true
	cfg.Brain.Provider = brain.ProviderDeepSeek
	cfg.Voice.Provider = "gemini"
	cfg.Gemini.Backend = "aistudio"
	withOpenAI := cfg
	withOpenAI.Voice.OpenAI.APIKey = "set"
	geminiBrain := cfg
	geminiBrain.Brain.Provider = brain.ProviderGemini
	voiceOK := Result{Name: "voice", Status: OK}
	// What CheckVoice and checkOrchestrator say with no key at all.
	voiceNoKey := Result{Name: "voice", Status: Fail, Detail: "voice.provider gemini has no credentials"}
	orchNoKey := Result{Name: "orchestrator", Status: Fail, Detail: "brain.provider gemini has no GEMINI_API_KEY"}
	for _, tc := range []struct {
		name   string
		cfg    config.Config
		in     []Result
		check  string
		want   Status
		causer string
	}{
		{"rejected key", cfg, []Result{rejected, voiceOK}, "voice", Fail, "gemini key"},
		{"missing key", cfg, []Result{missing, voiceOK}, "voice", Fail, "gemini key"},
		{"offline: the key could not be checked", cfg, []Result{offline, voiceOK}, "voice", OK, ""},
		{"rejected key, openai voice set up", withOpenAI, []Result{rejected, voiceOK}, "voice", Warn, "gemini key"},
		{"rejected deepseek key leaves the orchestrator", cfg, []Result{{Name: "deepseek key", Status: Fail, keyBad: true}, {Name: "orchestrator", Status: OK}}, "orchestrator", OK, ""},
		{"good key", cfg, []Result{good, voiceOK}, "voice", OK, ""},
		{"missing key, voice already failing", cfg, []Result{missing, voiceNoKey}, "voice", Fail, "gemini key"},
		{"missing key turns the orchestrator off", geminiBrain, []Result{missing, orchNoKey}, "orchestrator", Fail, "gemini key"},
		{"rejected key leaves the orchestrator on", geminiBrain, []Result{rejected, {Name: "orchestrator", Status: OK}}, "orchestrator", OK, ""},
	} {
		var got Result
		for _, r := range linkCauses(tc.cfg, tc.in) {
			if r.Name == tc.check {
				got = r
			}
		}
		if got.Status != tc.want || got.CausedBy != tc.causer {
			t.Errorf("%s: %s = %+v, want %v caused by %q", tc.name, tc.check, got, tc.want, tc.causer)
		}
		if tc.causer != "" {
			if fix := CheckOf(got).Fix; fix != "fix "+tc.causer+" first" {
				t.Errorf("%s: the page's fix is %q", tc.name, fix)
			}
			// The command and the person come from the cause.
			if got.Command != "sheepdog keys set gemini" || !got.Person {
				t.Errorf("%s: command %q person %v", tc.name, got.Command, got.Person)
			}
		}
	}
}

// TestJSONContract: what an agent reads in doctor --json, one row per
// check: the status words, the command that fixes it and whether only
// the person can. A skipped line carries no fix, command or person.
func TestJSONContract(t *testing.T) {
	dir := t.TempDir()
	noHerdr, withHerdr := filepath.Join(dir, "empty"), filepath.Join(dir, "herdr")
	for _, d := range []string{noHerdr, withHerdr} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(withHerdr, "herdr"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dead := filepath.Join(dir, "dead.sock")
	pathed := func(p string, f func() Result) Result { t.Setenv("PATH", p); return f() }
	noDeepSeek := config.Default()
	noDeepSeek.Brain.Enabled, noDeepSeek.Brain.Provider = true, brain.ProviderDeepSeek
	unusedKey := keyFix(Result{Name: "openrouter key", Status: Skip, Detail: "OPENROUTER_API_KEY is not set"}, "OPENROUTER_API_KEY", "https://openrouter.ai/keys")
	for _, tc := range []struct {
		name    string
		r       Result
		status  string
		command string
		person  bool
	}{
		{"herdr-core not running", checkHC(dead), "fail", "hc server start", true},
		{"herdr-tui not installed", pathed(noHerdr, func() Result { return checkOldHerdr(dead) }), "fail", "", true},
		{"herdr-tui installed, not running", pathed(withHerdr, func() Result { return checkOldHerdr(dead) }), "fail", "", true},
		{"phones cannot reach a loopback daemon", CheckBind(config.Web{Bind: "127.0.0.1"}, 1), "warn", "sheepdog setup --non-interactive --phone-access on", true},
		{"orchestrator without its key", checkOrchestrator(noDeepSeek), "fail", "sheepdog keys set deepseek", true},
		{"unused provider without a key", unusedKey, "skip", "", false},
		{"a key keys set does not know", keyFix(Result{Name: "k", Status: Fail}, "MY_API_KEY", "https://example.invalid"), "fail", "sheepdog setup", true},
		{"ok", Result{Name: "config", Status: OK, Fix: "x", Command: "y", Person: true}, "ok", "", false},
	} {
		c := Report([]Result{tc.r}).Checks[0]
		if c.Status != tc.status || c.Command != tc.command || c.Person != tc.person {
			t.Errorf("%s: %+v, want %s command %q person %v", tc.name, c, tc.status, tc.command, tc.person)
		}
		if (c.Status == "ok" || c.Status == "skip") && c.Fix != "" {
			t.Errorf("%s: fix %q on a %s line", tc.name, c.Fix, c.Status)
		}
	}
	// The status words are fixed, not the text labels.
	for st, want := range map[Status]string{OK: "ok", Warn: "warn", Fail: "fail", Skip: "skip"} {
		if got := Report([]Result{{Status: st}}).Checks[0].Status; got != want {
			t.Errorf("status %v = %q, want %q", st, got, want)
		}
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The setup page checks a pasted key: a rejected one is fixed by checking
// what was copied, not by a terminal command.
func TestRejectedDeepSeekKeyFix(t *testing.T) {
	answer := roundTripper(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	c := ValidateKey(context.Background(), Endpoints{HTTP: &http.Client{Transport: answer}}, config.Default(), Presets(), ValidateRequest{Kind: "deepseek", Key: "sk-wrong"})
	if c.Status != "fail" || !strings.Contains(c.Fix, "copied the whole key") || strings.Contains(c.Fix, "sheepdog keys set") {
		t.Errorf("check = %+v", c)
	}
}

func TestAServerWritesNoLineOfItsOwn(t *testing.T) {
	if s := (Result{Detail: "HTTP 500: a\x1b[2J\nok    brain", Fix: "b\U0000202e"}).Line(); strings.ContainsAny(s, "\x1b\n\U0000202e") {
		t.Errorf("%q", s)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Where a network blocks the shared relay's domain, doctor says which address notifications use.
func TestCheckPushSharedRelayBlocked(t *testing.T) {
	e := Endpoints{HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if "https://"+r.URL.Host == config.DefaultRelayURL {
			return nil, errors.New("no such host")
		}
		w := httptest.NewRecorder()
		_, _ = w.WriteString(`{"ok":true,"version":"1.2.0"}`)
		return w.Result(), nil
	})}}
	r := CheckPush(t.Context(), e, config.Default().Push)
	if r.Status != OK || !strings.Contains(r.Detail, config.SharedRelayFallbackURL+" answers") || !strings.Contains(r.Detail, config.DefaultRelayURL+" cannot be reached") {
		t.Errorf("%+v", r)
	}
}

func TestCheckGateway(t *testing.T) {
	const good = `{"ok":true,"version":"0.1.0"}`
	for body, want := range map[string]Status{good: OK, `{"ok":false,"version":"0.1.0"}`: Warn, "This gateway is not set up": Fail, "{}": Fail, "elsewhere": Fail,
		`{"ok":true,"version":"1\nok    brain"}`: Fail} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/health" {
				_, _ = w.Write([]byte(good)) // what a redirect leads to
			} else if body == "elsewhere" {
				http.Redirect(w, r, "/", http.StatusFound)
			}
			_, _ = w.Write([]byte(body))
		}))
		e := Endpoints{HTTP: srv.Client()}
		if r := CheckGateway(context.Background(), e, srv.URL+"/", false); r.Status != want {
			t.Errorf("%s: %+v, want %s", body, r, want)
		}
		relay := strings.Replace(srv.URL, "://", "://me:hunter2"+"@", 1)
		if r := CheckPush(context.Background(), e, config.Push{Relay: config.PushRelay{URL: relay}}); body == "elsewhere" && r.Status != Fail || body == good && r.Status != OK || strings.Contains(r.Detail, "hunter2") {
			t.Errorf("the relay's redirect was followed, or its password is shown: %+v", r)
		}
		srv.Close()
		if r := CheckGateway(context.Background(), e, srv.URL, false); r.Status != Fail {
			t.Errorf("gone: %+v", r)
		}
		if r := CheckGateway(context.Background(), e, srv.URL, true); r.Status != Warn {
			t.Errorf("the shared one is gone: %+v, and doctor fails for people who never used it", r)
		}
	}
}

// The setup page's checks run when the page opens: they ask a gateway of your own, never the
// shared one, however its address is written.
func TestDoctorAsksTheSharedGatewayOnlyWhenTold(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	gone, cancel := context.WithCancel(context.Background()) // no check gets out
	cancel()
	for _, tc := range []struct {
		address     string
		told, asked bool
	}{
		{config.DefaultGatewayURL, false, false},
		{config.DefaultGatewayURL + "/", false, false},
		{"https://Gateway.Sheepdog.top", false, false},
		{config.DefaultGatewayURL + "/", true, true},
		{"https://gateway.example", false, true},
		{"", true, false},
	} {
		cfg := config.Default()
		cfg.DataDir = t.TempDir()
		cfg.Herdr.Socket, cfg.Herdr.HCSocket = filepath.Join(cfg.DataDir, "no.sock"), filepath.Join(cfg.DataDir, "no-hc.sock")
		cfg.Web.Port = 1
		cfg.Push.Mode = config.PushModeOff
		cfg.Assistants.GatewayURL = tc.address
		asked := false
		for _, r := range Doctor(gone, cfg, DoctorOptions{SharedGateway: tc.told}) {
			asked = asked || r.Name == "assistants"
		}
		if asked != tc.asked {
			t.Errorf("%q, told %v: asked %v", tc.address, tc.told, asked)
		}
	}
}

// Why a key failed is a code the setup page words itself. A used-up
// DeepSeek balance or OpenRouter limit fails the key too (the model list
// still answers then), and so does an OpenRouter key only /key refuses; a
// balance that cannot be read only warns. No text repeats the key.
func TestValidateKeyProblem(t *testing.T) {
	type answers map[string]string // "status body" by the end of the path; nil: no connection
	const models = `200 {"data":[{"id":"m1"}]}`
	openrouter := ValidateRequest{Kind: "compat", Preset: "openrouter"}
	for _, tc := range []struct {
		name    string
		req     ValidateRequest
		api     answers
		status  string
		problem KeyProblem
		detail  string
	}{
		{"rejected", ValidateRequest{Kind: "gemini"}, answers{"/models": `400 {"error":{"message":"API key not valid: sk-test"}}`}, "fail", KeyRejected, "rejected the key"},
		{"quota", ValidateRequest{Kind: "gemini"}, answers{"/models": `429 {"error":{"message":"Quota exceeded"}}`}, "fail", KeyQuota, "quota is used up"},
		{"unreachable", ValidateRequest{Kind: "anthropic"}, nil, "fail", KeyUnreachable, "unreachable"},
		{"other", ValidateRequest{Kind: "openai"}, answers{"/models": "503 down"}, "fail", KeyOther, "HTTP 503"},
		{"vertex rejected", ValidateRequest{Kind: "vertex", Project: "p"}, answers{":countTokens": `400 {"error":{"message":"API key not valid."}}`}, "fail", KeyRejected, "rejected the key"},
		{"vertex unreachable", ValidateRequest{Kind: "vertex", Project: "p"}, nil, "fail", KeyUnreachable, "unreachable"},
		{"no project", ValidateRequest{Kind: "vertex"}, nil, "fail", KeyOther, "no Google Cloud project"},
		{"deepseek", ValidateRequest{Kind: "deepseek"}, answers{"/models": models, "/user/balance": `200 {"is_available":true}`}, "ok", "", "valid"},
		{"deepseek, no balance", ValidateRequest{Kind: "deepseek"}, answers{"/models": models, "/user/balance": `200 {"is_available":false,"balance_infos":[{"currency":"USD","total_balance":"0.00"}]}`}, "fail", KeyBalance, "balance used up (0.00 USD)"},
		{"deepseek, balance not read", ValidateRequest{Kind: "deepseek"}, answers{"/models": models, "/user/balance": "500 down"}, "warn", "", "could not read the balance"},
		{"deepseek, no balance and no sums", ValidateRequest{Kind: "deepseek"}, answers{"/models": models, "/user/balance": `200 {"is_available":false}`}, "fail", KeyBalance, "balance used up"},
		{"deepseek, answer without is_available", ValidateRequest{Kind: "deepseek"}, answers{"/models": models, "/user/balance": "200 {}"}, "warn", "", "could not read the balance"},
		{"openrouter, limit reached", openrouter, answers{"/models": models, "/key": `200 {"data":{"usage":5,"limit":5,"limit_remaining":0}}`}, "fail", KeyBalance, "reached its spending limit"},
		{"openrouter, limit reset since", openrouter, answers{"/models": models, "/key": `200 {"data":{"usage":60,"limit":5,"limit_remaining":4.5,"limit_reset":"monthly"}}`}, "ok", "", "valid"},
		{"openrouter, never bought credits", openrouter, answers{"/models": models, "/key": `200 {"data":{"limit":1,"limit_remaining":1,"is_free_tier":true}}`}, "warn", "", "never bought credits"},
		{"openrouter, wrong key", openrouter, answers{"/models": models, "/key": `401 {"error":{"message":"No user for sk-test"}}`}, "fail", KeyRejected, "rejected the key"},
		{"openrouter, credit refused", openrouter, answers{"/models": models, "/key": "403 not for sk-test"}, "warn", "", "could not read the key's credit"},
		{"openrouter, credit down", openrouter, answers{"/models": models, "/key": "503 down"}, "warn", "", "could not read the key's credit"},
		{"openrouter, credit unreachable", openrouter, answers{"/models": models}, "warn", "", "could not read the key's credit"},
		{"openrouter, credit unreadable", openrouter, answers{"/models": models, "/key": "200 <html>"}, "warn", "", "could not read the key's credit"},
	} {
		api := roundTripper(func(r *http.Request) (*http.Response, error) {
			for end, a := range tc.api {
				if strings.HasSuffix(r.URL.Path, end) {
					status, body, _ := strings.Cut(a, " ")
					code, _ := strconv.Atoi(status)
					return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
				}
			}
			return nil, io.ErrUnexpectedEOF
		})
		ep := DefaultEndpoints()
		ep.HTTP = &http.Client{Transport: api}
		tc.req.Key = "sk-test"
		c := ValidateKey(context.Background(), ep, config.Default(), Presets(), tc.req)
		if c.Status != tc.status || c.Problem != tc.problem || !strings.Contains(c.Detail, tc.detail) || strings.Contains(c.Name, "balance") || strings.Contains(c.Detail, "sk-test") || strings.Contains(c.Detail, "()") {
			t.Errorf("%s: %+v", tc.name, c)
		}
	}
}

// Doctor opens the Live socket when asked to, fails on what that says, and
// otherwise says that it did not connect (0.1.41: "voice starts" with no voice).
func TestDoctorOpensTheVoice(t *testing.T) {
	f := newFakeAPI(t)
	cfg := config.Default()
	cfg.Herdr.Socket = filepath.Join(t.TempDir(), "none.sock")
	cfg.Herdr.HCSocket = filepath.Join(t.TempDir(), "none-hc.sock")
	cfg.Gemini.APIKey = goodKey
	cfg.Push.Mode = config.PushModeOff
	cfg.Web.Port = 1 // closed: no daemon on this machine is asked
	openai := cfg
	openai.Voice.Provider, openai.Voice.OpenAI.APIKey = "openai", "set"
	badKey := cfg
	badKey.Gemini.APIKey = "AIza-wrong"
	for _, tc := range []struct {
		name  string
		cfg   config.Config
		live  bool
		err   error
		want  Status
		says  string
		dials int
		fix   string
	}{
		{"connects", cfg, true, nil, OK, "Gemini Live connected", 1, ""},
		{"refused", cfg, true, errors.New("HTTP 404 for " + goodKey), Fail, "HTTP 404 for [key]", 1, "check the key"},
		{"too old", cfg, true, &gemini.HandshakeError{Status: 404}, Fail, "HTTP 404", 1, "sheepdog update"},
		{"offline", cfg, true, fmt.Errorf("failed: %w", &net.OpError{Op: "dial", Err: errors.New("no route to host")}), Fail, "no connection to Google", 1, "network"},
		{"not asked to", cfg, false, nil, OK, "did not connect", 0, ""},
		{"GPT-Live is billed", openai, true, nil, OK, "did not connect", 0, ""},
		{"the key failed already", badKey, true, nil, Fail, "did not pass its check", 0, "fix gemini key first"},
	} {
		dials := 0
		ep := f.endpoints()
		ep.GeminiLive = func(_ context.Context, key, model string) error {
			dials++
			if key != goodKey || model != cfg.Gemini.Model {
				t.Errorf("%s: dialled with model %q", tc.name, model)
			}
			return tc.err
		}
		for _, r := range Doctor(context.Background(), tc.cfg, DoctorOptions{Endpoints: ep, VoiceLive: tc.live}) {
			if r.Name == "voice" && (r.Status != tc.want || !strings.Contains(r.Detail, tc.says) || !strings.Contains(r.Fix, tc.fix)) {
				t.Errorf("%s: %+v", tc.name, r)
			}
		}
		if dials != tc.dials {
			t.Errorf("%s: %d dials, want %d", tc.name, dials, tc.dials)
		}
	}
}
