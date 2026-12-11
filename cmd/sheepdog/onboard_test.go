package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

const (
	initGeminiKey = "AIza-init-test-key-0123456789"
	initCompatKey = "sk-or-init-test-key"
)

// fakeKeyAPI accepts initGeminiKey on the Gemini model list and
// initCompatKey on an OpenAI-compatible /models; everything else is 401.
func fakeKeyAPI(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1beta/models") && r.Header.Get("x-goog-api-key") == initGeminiKey:
			_, _ = io.WriteString(w, `{"models":[{"name":"models/gemini-3.5-flash"}]}`)
		case strings.HasSuffix(r.URL.Path, "/v1beta/models"):
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error":{"message":"API key not valid. Please pass a valid API key."}}`)
		case strings.HasSuffix(r.URL.Path, "/models") && r.Header.Get("Authorization") == "Bearer "+initCompatKey:
			_, _ = io.WriteString(w, `{"data":[{"id":"vendor/model-a"}]}`)
		default:
			w.WriteHeader(401)
			_, _ = io.WriteString(w, `{"error":{"message":"Authentication Fails"}}`)
		}
	}))
	t.Cleanup(srv.Close)
	old := onboardEndpoints
	onboardEndpoints = func() onboard.Endpoints {
		return onboard.Endpoints{GeminiBase: srv.URL, OpenAIBase: srv.URL + "/v1"}
	}
	t.Cleanup(func() { onboardEndpoints = old })
}

// noOnboardKeys clears every key variable the developer's shell may
// carry, so no test reads (or sends anywhere) a real key.
func noOnboardKeys(t *testing.T) {
	t.Helper()
	noKeys(t)
	for _, k := range []string{"GEMINI_API_KEY_4", "GEMINI_API_KEY_5", "GEMINI_API_KEY_6", "GEMINI_API_KEY_7", "GEMINI_API_KEY_8", "GEMINI_API_KEY_9", "OPENAI_API_KEY", "VERTEX_API_KEY", "VERTEX_PROJECT", "OPENROUTER_API_KEY"} {
		t.Setenv(k, "")
	}
}

func runInitTest(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := runInit(context.Background(), args, strings.NewReader(stdin), &out, &out)
	return code, out.String()
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode().Perm()
}

// A new setup: the key is validated and written 0600, config.toml is
// written 0600 and loads; nothing prints the key.
func TestInitNonInteractiveNew(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	dir := t.TempDir()
	cfgPath, envPath := filepath.Join(dir, "cfg", "config.toml"), filepath.Join(dir, "cfg", ".env")
	code, out := runInitTest(t, "", "--non-interactive", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	if strings.Contains(out, initGeminiKey) {
		t.Error("the key was printed")
	}
	env, err := onboard.ReadEnvFile(envPath)
	if err != nil || env["GEMINI_API_KEY"] != initGeminiKey {
		t.Fatalf("env file = %v (%v)", len(env), err)
	}
	if mode(t, envPath) != 0o600 || mode(t, cfgPath) != 0o600 {
		t.Errorf("modes %o %o", mode(t, envPath), mode(t, cfgPath))
	}
	cfg, err := config.Load(cfgPath)
	if err != nil || cfg.Brain.Provider != "gemini" {
		t.Errorf("config: %+v %v", cfg.Brain.Provider, err)
	}
}

// An existing config and token are never changed; only new keys go to
// the env file.
func TestInitKeepsExistingTokenAndConfig(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("GEMINI_API_KEY", initGeminiKey)
	dir := t.TempDir()
	cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
	orig := "[web]\nport = 7788\n"
	if err := os.WriteFile(cfgPath, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envPath, []byte("SHEEPDOG_COMPUTER_NAME=test-mac\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENROUTER_API_KEY", "")
	code, out := runInitTest(t, "", "--non-interactive", "--config", cfgPath, "--orchestrator", "compat", "--compat-name", "openrouter", "--compat-base-url", "https://example.invalid/api/v1", "--compat-model", "vendor/model-a", "--skip-validate")
	if code == 0 {
		t.Fatalf("compat without a key succeeded: %s", out)
	}
	t.Setenv("OPENROUTER_API_KEY", initCompatKey)
	code, out = runInitTest(t, "", "--non-interactive", "--config", cfgPath, "--orchestrator", "compat", "--compat-name", "openrouter", "--compat-base-url", "https://example.invalid/api/v1", "--compat-model", "vendor/model-a", "--skip-validate")
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	// The page's save: the provider entry is added to the existing
	// config (its other settings stay), the choice goes to the env file.
	data, _ := os.ReadFile(cfgPath)
	if !strings.HasPrefix(string(data), orig) || !strings.Contains(string(data), `[[brain.openai_compat]]`) || !strings.Contains(string(data), `base_url = "https://example.invalid/api/v1"`) {
		t.Errorf("config = %q", data)
	}
	env, _ := onboard.ReadEnvFile(envPath)
	if env["SHEEPDOG_BRAIN_PROVIDER"] != "openrouter" || env["SHEEPDOG_BRAIN_MODEL"] != "vendor/model-a" {
		t.Errorf("brain env = %q %q", env["SHEEPDOG_BRAIN_PROVIDER"], env["SHEEPDOG_BRAIN_MODEL"])
	}
	if env["SHEEPDOG_COMPUTER_NAME"] != "test-mac" || env["OPENROUTER_API_KEY"] != initCompatKey || env["GEMINI_API_KEY"] != initGeminiKey {
		t.Errorf("env = computer name %q, keys set %v %v", env["SHEEPDOG_COMPUTER_NAME"], env["OPENROUTER_API_KEY"] != "", env["GEMINI_API_KEY"] != "")
	}
}

// A rejected key stops init before anything is written.
func TestInitInvalidKeyWritesNothing(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("GEMINI_API_KEY", "AIza-wrong")
	dir := t.TempDir()
	code, out := runInitTest(t, "", "--non-interactive", "--config", filepath.Join(dir, "config.toml"))
	if code == 0 || !strings.Contains(out, "rejected the key") {
		t.Fatalf("code %d: %s", code, out)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("files written: %v", entries)
	}
	if strings.Contains(out, "AIza-wrong") {
		t.Error("the key was printed")
	}
}

// Interactive: Custom, Gemini voice, Other URL as the orchestrator;
// answer the questions, retry a wrong key; the written config loads with
// the entry as the provider and its model.
func TestInitInteractiveCompat(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	// card Custom, voice Gemini, wrong key then the key, model and voice
	// kept, orchestrator Other URL, name, base URL, key, model, no tool test.
	stdin := strings.Join([]string{"4", "1", "AIza-wrong", initGeminiKey, "", "", "9", "openrouter", "", initCompatKey, "vendor/model-a", "n"}, "\n") + "\n"
	code, out := runInitTest(t, stdin, "--config", cfgPath)
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	if strings.Contains(out, initGeminiKey) || strings.Contains(out, initCompatKey) {
		t.Error("a key was printed")
	}
	t.Setenv("OPENROUTER_API_KEY", initCompatKey)
	t.Setenv("SHEEPDOG_BRAIN_PROVIDER", "openrouter")
	t.Setenv("SHEEPDOG_BRAIN_MODEL", "vendor/model-a")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := cfg.Brain.CompatProvider("openrouter")
	if !ok || c.BaseURL != "https://openrouter.ai/api/v1" || c.APIKey != initCompatKey {
		t.Errorf("entry %+v", c.BaseURL)
	}
}

// doctor prints one line per check and exits 1 on a failure (herdr is
// not running here).
func TestDoctorCommand(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("GEMINI_API_KEY="+initGeminiKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Unsetenv("GEMINI_API_KEY")
	t.Cleanup(func() { _ = os.Unsetenv("GEMINI_API_KEY") })
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	cfgPath := filepath.Join(dir, "config.toml")
	body := "[herdr]\nsocket = " + strconv.Quote(filepath.Join(dir, "no.sock")) + "\n[web]\nport = " + strconv.Itoa(port) + "\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code := runDoctor(context.Background(), []string{"--config", cfgPath, "--env-file", envPath}, &out, &out)
	if code != 1 {
		t.Errorf("code = %d", code)
	}
	s := out.String()
	for _, want := range []string{"ok    config", "FAIL  herdr-tui", "ok    gemini key", "ok    web port", "ok    env file"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, initGeminiKey) {
		t.Error("the key was printed")
	}
}

// doctor --json gives an agent the same checks as fields: a rejected key
// names `sheepdog keys set gemini` and is marked for the person, and the
// voice check, which only looks at whether a key is set, fails as caused
// by the key instead of saying ok.
func TestDoctorJSON(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("GEMINI_API_KEY=AIza-wrong\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Unsetenv("GEMINI_API_KEY")
	t.Cleanup(func() { _ = os.Unsetenv("GEMINI_API_KEY") })
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	cfgPath := filepath.Join(dir, "config.toml")
	body := "[herdr]\nsocket = " + strconv.Quote(filepath.Join(dir, "no.sock")) + "\n[web]\nport = " + strconv.Itoa(port) + "\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := runDoctor(context.Background(), []string{"--json", "--config", cfgPath, "--env-file", envPath}, &out, &errOut)
	if code != 1 {
		t.Errorf("code = %d", code)
	}
	var rep onboard.JSONReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if rep.OK {
		t.Error("ok = true with failed checks")
	}
	got := map[string]onboard.JSONCheck{}
	for _, c := range rep.Checks {
		got[c.Name] = c
	}
	if c := got["gemini key"]; c.Status != "fail" || c.Command != "sheepdog keys set gemini" || !c.Person {
		t.Errorf("gemini key = %+v", c)
	}
	if c := got["voice"]; c.Status != "fail" || c.CausedBy != "gemini key" {
		t.Errorf("voice = %+v", c)
	}
	if c := got["config"]; c.Status != "ok" {
		t.Errorf("config = %+v", c)
	}
	if strings.Contains(out.String(), "AIza-wrong") {
		t.Error("the key was printed")
	}

	// A config that does not load is still one JSON object, ok false.
	bad := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(bad, []byte("[web\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := runDoctor(context.Background(), []string{"--json", "--config", bad, "--env-file", envPath}, &out, &errOut); code != 1 {
		t.Errorf("bad config code = %d", code)
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || len(rep.Checks) != 1 || rep.Checks[0].Name != "config" {
		t.Errorf("bad config report %+v (%v)", rep, err)
	}
}

// Run where nobody can answer (an agent's shell, a pipe), the questions
// end at once with what to do instead, and nothing is saved.
func TestInitWithoutATerminalSaysWhatToDo(t *testing.T) {
	noOnboardKeys(t)
	dir := t.TempDir()
	code, out := runInitTest(t, "", "--config", filepath.Join(dir, "config.toml"))
	if code == 0 || !strings.Contains(out, "no terminal to ask in") || !strings.Contains(out, "sheepdog setup --non-interactive") {
		t.Errorf("code %d\n%s", code, out)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("files written: %v", entries)
	}
}
