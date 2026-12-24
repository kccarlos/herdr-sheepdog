package main

import (
	"bytes"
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
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

const (
	initGeminiKey = "AIza-init-test-key-0123456789"
	initCompatKey = "sk-or-init-test-key"
)

// fakeKeyAPI accepts initGeminiKey on the Gemini model list and
// initCompatKey on an OpenAI-compatible /models; everything else is 401.
// The setup under test loads the env file it wrote into this process: the
// environment is put back after the test.
func fakeKeyAPI(t *testing.T) (url string) {
	t.Helper()
	env := os.Environ()
	t.Cleanup(func() { restoreEnv(env) })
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
	return srv.URL
}

// noOnboardKeys clears every key variable the developer's shell may
// carry, so no test reads (or sends anywhere) a real key.
func noOnboardKeys(t *testing.T) {
	t.Helper()
	noKeys(t)
	unsetEnv(t, "SHEEPDOG_VOICE_ENABLED", "SHEEPDOG_VOICE_PROVIDER", "SHEEPDOG_GEMINI_BACKEND", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_BRAIN_MODEL")
	dial := daemon.DialPort // on the default port nothing answers: init asks a running daemon
	t.Cleanup(func() { daemon.DialPort = dial })
	daemon.DialPort = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if strings.HasSuffix(addr, fmt.Sprintf(":%d", config.DefaultWebPort)) {
			return nil, errors.New("connection refused")
		}
		return dial(ctx, network, addr)
	}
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
	api := fakeKeyAPI(t) + "/v1" // the base URL typed, so no key reaches openrouter.ai
	noOnboardKeys(t)
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	// card Custom, voice Gemini, wrong key then the key, model and voice
	// kept, orchestrator Other URL, name, base URL, key, model, no tool test.
	stdin := strings.Join([]string{"5", "1", "AIza-wrong", initGeminiKey, "", "", "9", "openrouter", api, initCompatKey, "vendor/model-a", "n"}, "\n") + "\n"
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
	if !ok || c.BaseURL != api || c.APIKey != initCompatKey {
		t.Errorf("entry %+v", c.BaseURL)
	}
}

// doctor prints one line per check and exits 1 on a failure (herdr is
// not running here).
func TestDoctorCommand(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	// No herdr and no hc on PATH, and no socket of either below: the
	// machine's own decide nothing.
	t.Setenv("PATH", t.TempDir())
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
	dataDir := filepath.Join(dir, "data")
	body := "data_dir = " + strconv.Quote(dataDir) + "\n[herdr]\nsocket = " + strconv.Quote(filepath.Join(dir, "no.sock")) + "\nhc_socket = " + strconv.Quote(filepath.Join(dir, "no-hc.sock")) + "\n[web]\nport = " + strconv.Itoa(port) + "\n[assistants]\ngateway_url = \"https://127.0.0.1:1\"\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// A phone paired over Tailscale and a daemon on this machine only:
	// the bind line warns (doctor counts the devices itself).
	devs, _ := json.Marshal([]web.Device{{ID: "p", Kind: web.DeviceIOS, LastNetwork: pair.KindTailscale}})
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "devices.json"), devs, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dataDir, "plans.json"), []byte("[{"), 0o600) // unreadable: a WARN line
	_ = os.WriteFile(filepath.Join(dataDir, "assistants.json"), []byte("[{"), 0o600)
	var out bytes.Buffer
	code := runDoctor(context.Background(), []string{"--config", cfgPath, "--env-file", envPath}, &out, &out)
	if code != 1 {
		t.Errorf("code = %d", code)
	}
	s := out.String()
	for _, want := range []string{"ok    config", "FAIL  herdr-tui", "ok    gemini key", "ok    web port", "ok    env file", "WARN  bind", "WARN  plans", "move " + dataDir, "assistants.json is damaged"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, initGeminiKey) {
		t.Error("the key was printed")
	}
}

// "No voice for now" is a choice, not a fault: key, voice and orchestrator are
// skipped. The same computer without that choice lacks a key, and fails.
func TestDoctorNoVoice(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("SHEEPDOG_ASSISTANTS_GATEWAY_URL", "") // else doctor asks the real one
	t.Setenv("PATH", t.TempDir())
	for env, want := range map[string]string{"SHEEPDOG_VOICE_ENABLED=false\n": "skip", "": "FAIL"} {
		unsetEnv(t, "SHEEPDOG_VOICE_ENABLED")
		dir := t.TempDir()
		cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
		if err := errors.Join(os.WriteFile(cfgPath, fmt.Appendf(nil, "data_dir = %q\n[push]\nmode = \"off\"\n[web]\nport = %d\n", dir, freePort(t)), 0o600), os.WriteFile(envPath, []byte(env), 0o600)); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		runDoctor(context.Background(), []string{"--config", cfgPath, "--env-file", envPath}, &out, &out)
		for _, name := range []string{"gemini key", "voice", "orchestrator"} {
			if !strings.Contains(out.String(), want+"  "+name+" ") {
				t.Errorf("%q: %s is not %q\n%s", env, name, want, out.String())
			}
		}
	}
}

// A key that is set but rejected: its fix names a command, not a hand edit
// of the env file, the voice line names the key as its cause, and the key
// is never printed.
func TestDoctorNamesTheCause(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("SHEEPDOG_ASSISTANTS_GATEWAY_URL", "") // else doctor asks the real one
	unsetEnv(t, "GEMINI_API_KEY")
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("GEMINI_API_KEY=AIza-wrong\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.toml")
	body := "[herdr]\nsocket = " + strconv.Quote(filepath.Join(dir, "no.sock")) + "\n[web]\nport = 1\n" // closed: no daemon is asked
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := runDoctor(context.Background(), []string{"--config", cfgPath, "--env-file", envPath, "--no-probe"}, &out, &out); code != 1 {
		t.Errorf("code = %d", code)
	}
	s := out.String()
	if !strings.Contains(s, "rejected the key") || !strings.Contains(s, "then run sheepdog keys set gemini") || strings.Contains(s, "put a valid key in") || strings.Contains(s, "AIza-wrong") {
		t.Errorf("gemini key line:\n%s", s)
	}
	// Doctor links the voice line to the key (the cases: TestLinkCauses).
	if !strings.Contains(s, "fix gemini key first") {
		t.Errorf("voice line not linked to the key:\n%s", s)
	}
}

// doctor --json gives an agent the checks as fields, always one JSON
// object with every field: a rejected or missing key names the command
// that saves one and is for the person, and the voice line names the key
// as its cause; a config or env file that does not load is still one
// object. The machine's own PATH, data and daemon play no part.
func TestDoctorJSON(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("SHEEPDOG_ASSISTANTS_GATEWAY_URL", "") // else doctor asks the real one
	unsetEnv(t, "GEMINI_API_KEY")
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	wrongEnv, noKeyEnv := filepath.Join(dir, "wrong.env"), filepath.Join(dir, "none.env")
	for p, body := range map[string]string{wrongEnv: "GEMINI_API_KEY=AIza-wrong\n", noKeyEnv: "SHEEPDOG_COMPUTER_NAME=test\n"} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	good, bad := filepath.Join(dir, "config.toml"), filepath.Join(dir, "bad.toml")
	body := "data_dir = " + strconv.Quote(filepath.Join(dir, "data")) + "\n[herdr]\nsocket = " + strconv.Quote(filepath.Join(dir, "no.sock")) + "\n[web]\nport = " + strconv.Itoa(port) + "\n"
	for p, b := range map[string]string{good: body, bad: "[web\n"} {
		if err := os.WriteFile(p, []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	type want struct {
		status, command, cause string
		person                 bool
	}
	keyFail := want{"fail", "sheepdog keys set gemini", "", true}
	causedByKey := want{"fail", "sheepdog keys set gemini", "gemini key", true}
	for _, tc := range []struct {
		name, cfg, env string
		want           map[string]want
		checks         int // 0: any number
	}{
		{"rejected key", good, wrongEnv, map[string]want{"config": {status: "ok"}, "gemini key": keyFail, "voice": causedByKey}, 0},
		{"missing key", good, noKeyEnv, map[string]want{"gemini key": keyFail, "voice": causedByKey, "orchestrator": causedByKey}, 0},
		{"config does not load", bad, wrongEnv, map[string]want{"config": {status: "fail"}}, 1},
		{"env file does not load", good, filepath.Join(dir, "missing.env"), map[string]want{"env file": {status: "fail"}}, 1},
	} {
		_ = os.Unsetenv("GEMINI_API_KEY") // the env file loads into the process: no row sees the last one's key
		var out, errOut bytes.Buffer
		if code := runDoctor(context.Background(), []string{"--json", "--no-probe", "--config", tc.cfg, "--env-file", tc.env}, &out, &errOut); code != 1 {
			t.Errorf("%s: code = %d", tc.name, code)
		}
		var rep struct {
			OK     bool             `json:"ok"`
			Checks []map[string]any `json:"checks"`
		}
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("%s: not one JSON object: %v\n%s", tc.name, err, out.String())
		}
		if rep.OK || (tc.checks > 0 && len(rep.Checks) != tc.checks) {
			t.Errorf("%s: ok %v with %d checks", tc.name, rep.OK, len(rep.Checks))
		}
		got := map[string]want{}
		for _, c := range rep.Checks {
			if len(c) != 7 { // every field, always: an agent never guesses
				t.Errorf("%s: %v has %d fields", tc.name, c["name"], len(c))
			}
			person, _ := c["person"].(bool)
			got[fmt.Sprint(c["name"])] = want{fmt.Sprint(c["status"]), fmt.Sprint(c["command"]), fmt.Sprint(c["caused_by"]), person}
		}
		for name, w := range tc.want {
			if got[name] != w {
				t.Errorf("%s: %s = %+v, want %+v", tc.name, name, got[name], w)
			}
		}
		if strings.Contains(out.String(), "AIza-wrong") {
			t.Errorf("%s: the key was printed", tc.name)
		}
	}
	// --json goes with the checks, not with the report bundle.
	var out bytes.Buffer
	if code := runDoctor(context.Background(), []string{"--json", "--report", "--config", good, "--env-file", wrongEnv}, &out, &out); code != 2 {
		t.Errorf("--json --report: code %d", code)
	}
}

// TestPrompterStopsOnInterrupt: Ctrl+C (the command's context ending) ends a
// prompt that waits for a line; before, `sheepdog setup --terminal` ignored
// it at every prompt (new-user trial row 19).
func TestPrompterStopsOnInterrupt(t *testing.T) {
	r, w := io.Pipe() // input that never comes
	defer func() { _ = w.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	p := newPrompter(r, io.Discard)
	p.ctx = ctx
	cancel()
	done := make(chan error, 1)
	go func() {
		_, err := p.chooseDef("Starting point", []string{"a", "b"}, []string{"A", "B"}, "a")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("an interrupted prompt returned a choice")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the prompt still waits for a line after the interrupt")
	}
}

// doctor and its report check the configured provider, and name the model
// the running daemon uses when that is another.
func TestDoctorNamesTheRunningModel(t *testing.T) {
	fakeKeyAPI(t)
	noOnboardKeys(t)
	t.Setenv("SHEEPDOG_ASSISTANTS_GATEWAY_URL", "") // else doctor asks the real one
	unsetEnv(t, "GEMINI_API_KEY")
	t.Setenv("PATH", t.TempDir())
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/hello":
			_, _ = io.WriteString(w, `{"name":"sheepdog"}`)
		case "/api/state":
			_, _ = io.WriteString(w, `{"brain":{"provider":"gemini","model":"picked-model"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(daemon.Close)
	_, port, err := net.SplitHostPort(daemon.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	envPath, cfgPath := filepath.Join(dir, ".env"), filepath.Join(dir, "config.toml")
	body := "data_dir = " + strconv.Quote(filepath.Join(dir, "data")) + "\n[herdr]\nsocket = " + strconv.Quote(filepath.Join(dir, "no.sock")) + "\n[web]\nport = " + port + "\n"
	for p, b := range map[string]string{envPath: "GEMINI_API_KEY=" + initGeminiKey + "\n", cfgPath: body} {
		if err := os.WriteFile(p, []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	doctor := func(args ...string) string {
		var out bytes.Buffer
		runDoctor(context.Background(), append(args, "--config", cfgPath, "--env-file", envPath, "--no-probe"), &out, &out)
		return out.String()
	}
	for _, args := range [][]string{nil, {"--report"}} {
		if s := doctor(args...); !strings.Contains(s, "starts on gemini/"+config.DefaultBrainModel+"; running gemini/picked-model") {
			t.Errorf("doctor %v:\n%s", args, s)
		}
	}
	// The configured provider has no key: a failure whatever runs now.
	if err := os.WriteFile(cfgPath, []byte(body+"[brain]\nprovider = \"deepseek\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := doctor(); !strings.Contains(s, "FAIL  orchestrator") {
		t.Errorf("doctor:\n%s", s)
	}
}
