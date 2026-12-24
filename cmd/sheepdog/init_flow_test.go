package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// Fake keys of the terminal-flow tests. No real key is ever used: the
// package's TestMain clears the shell's, and every call goes to a fake.
const (
	flowGemini    = "AIza-flow-gemini-0123456789"
	flowOpenAI    = "sk-flow-openai-0123456789"
	flowAnthropic = "sk-ant-flow-0123456789"
	flowDeepSeek  = "sk-flow-deepseek-0123456789"
	flowRouter    = "sk-or-flow-0123456789"
	flowVertex    = "AQ.flow-vertex-0123456789"
)

var allFlowKeys = []string{flowGemini, flowOpenAI, flowAnthropic, flowDeepSeek, flowRouter, flowVertex}

// hostRewrite sends a request for another host (a preset's real API root)
// to the fake server under /h/<host>/..., and refuses the *.down hosts
// like a server that is not running.
type hostRewrite struct{ target *url.URL }

func (h hostRewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Hostname(), ".down") {
		return nil, fmt.Errorf("dial tcp %s: connection refused", r.URL.Host)
	}
	if r.URL.Host == h.target.Host {
		return http.DefaultTransport.RoundTrip(r)
	}
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host = h.target.Scheme, h.target.Host
	r2.URL.Path = "/h/" + r.URL.Host + r.URL.Path
	r2.Host = h.target.Host
	return http.DefaultTransport.RoundTrip(r2)
}

func jsonOK(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}

// fakeFlowAPI is every API the flow calls: Gemini (model list), OpenAI,
// Anthropic, Vertex (countTokens), DeepSeek, OpenRouter and a local
// Ollama.
func fakeFlowAPI(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		p := r.URL.Path
		switch {
		case p == "/v1beta/models":
			if r.Header.Get("x-goog-api-key") != flowGemini {
				w.WriteHeader(400)
				jsonOK(w, `{"error":{"message":"API key not valid. Please pass a valid API key."}}`)
				return
			}
			jsonOK(w, `{"models":[
				{"name":"models/gemini-3.8-live","supportedGenerationMethods":["bidiGenerateContent"]},
				{"name":"models/gemini-3.5-live","supportedGenerationMethods":["bidiGenerateContent"]},
				{"name":"models/gemini-3.5-flash","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-3.8-flash","supportedGenerationMethods":["generateContent"]}]}`)
		case p == "/v1/models" && r.Header.Get("x-api-key") != "":
			if r.Header.Get("x-api-key") != flowAnthropic {
				w.WriteHeader(401)
				jsonOK(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
				return
			}
			jsonOK(w, `{"data":[{"id":"claude-sonnet-5-6","display_name":"Claude Sonnet 5.6","type":"model","created_at":"2026-09-01T00:00:00Z"},{"id":"claude-sonnet-5-5","display_name":"Claude Sonnet 5.5","type":"model","created_at":"2026-09-01T00:00:00Z"}],"has_more":false}`)
		case p == "/v1/models", p == "/h/api.openai.com/v1/models":
			if bearer != flowOpenAI {
				w.WriteHeader(401)
				jsonOK(w, `{"error":{"message":"Incorrect API key"}}`)
				return
			}
			jsonOK(w, `{"data":[{"id":"gpt-live-1"},{"id":"gpt-live-2"},{"id":"gpt-5-mini"},{"id":"text-embedding-3-small"}]}`)
		case strings.Contains(p, ":countTokens"):
			if r.Header.Get("x-goog-api-key") != flowVertex {
				w.WriteHeader(400)
				jsonOK(w, `{"error":{"code":400,"message":"API key not valid.","status":"INVALID_ARGUMENT","details":[{"reason":"API_KEY_INVALID"}]}}`)
				return
			}
			jsonOK(w, `{"totalTokens":1}`)
		case p == "/h/api.deepseek.com/models":
			if bearer != flowDeepSeek {
				w.WriteHeader(401)
				jsonOK(w, `{"error":{"message":"Authentication Fails"}}`)
				return
			}
			jsonOK(w, `{"data":[{"id":"deepseek-flash"}]}`)
		case p == "/h/openrouter.ai/api/v1/models":
			if bearer != flowRouter {
				w.WriteHeader(401)
				jsonOK(w, `{"error":{"message":"No auth credentials found"}}`)
				return
			}
			jsonOK(w, `{"data":[
				{"id":"vendor/no-tools","supported_parameters":["temperature"]},
				{"id":"vendor/with-tools","supported_parameters":["temperature","tools"]},
				{"id":"vendor/also-tools","supported_parameters":["tools"]}]}`)
		case p == "/h/ollama.test/v1/models":
			jsonOK(w, `{"data":[{"id":"nomic-embed-text"},{"id":"llama3.2"}]}`)
		case strings.HasSuffix(p, "/chat/completions"):
			jsonOK(w, `{"choices":[{"index":0,"message":{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"report_ready","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	oldEp, oldPresets := onboardEndpoints, initPresets
	onboardEndpoints = func() onboard.Endpoints {
		return onboard.Endpoints{GeminiBase: srv.URL, OpenAIBase: srv.URL + "/v1", VertexBase: srv.URL, AnthropicBase: srv.URL,
			HTTP: &http.Client{Transport: hostRewrite{target}}}
	}
	initPresets = func() []onboard.Preset {
		ps := onboard.Presets()
		for i := range ps {
			switch ps[i].ID {
			case "ollama":
				ps[i].BaseURL = "http://ollama.test/v1"
			case "lmstudio":
				ps[i].BaseURL = "http://lmstudio.down/v1"
			}
		}
		return ps
	}
	t.Cleanup(func() { onboardEndpoints, initPresets = oldEp, oldPresets })
}

// keyPrompts records the label of every hidden prompt for the test.
func keyPrompts(t *testing.T) *[]string {
	t.Helper()
	var labels []string
	secretPromptHook = func(l string) { labels = append(labels, l) }
	t.Cleanup(func() { secretPromptHook = nil })
	return &labels
}

type flowRun struct {
	code           int
	out            string
	cfgPath, envPa string
	env            map[string]string
	cfg            string
}

// runFlow runs init in a fresh directory with the scripted answers.
func runFlow(t *testing.T, stdin string, args ...string) flowRun {
	t.Helper()
	dir := t.TempDir()
	r := flowRun{cfgPath: filepath.Join(dir, "config.toml"), envPa: filepath.Join(dir, ".env")}
	fakeService(t)
	var out bytes.Buffer
	r.code = runInit(context.Background(), append([]string{"--config", r.cfgPath}, args...), strings.NewReader(stdin), &out, &out)
	r.out = out.String()
	r.env, _ = onboard.ReadEnvFile(r.envPa)
	if b, err := os.ReadFile(r.cfgPath); err == nil {
		r.cfg = string(b)
	}
	for _, k := range allFlowKeys {
		if strings.Contains(r.out, k) {
			t.Errorf("a key reached the output")
		}
	}
	return r
}

// webSave is what the setup page's save writes for the same choices: the
// shared resolve and save, on a fresh directory.
func webSave(t *testing.T, in onboard.ModelsInput) (env map[string]string, cfg string) {
	t.Helper()
	dir := t.TempDir()
	cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
	ch, msg := onboard.ResolveModels(config.Default(), initPresets(), in)
	if msg != "" {
		t.Fatal(msg)
	}
	if _, err := onboard.SaveModels(cfgPath, envPath, map[string]string{}, ch, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		if err := onboard.WriteConfig(cfgPath, "gemini", nil); err != nil {
			t.Fatal(err)
		}
	}
	env, _ = onboard.ReadEnvFile(envPath)
	b, _ := os.ReadFile(cfgPath)
	return env, string(b)
}

// sameSaved compares a terminal run with the page's save.
func sameSaved(t *testing.T, r flowRun, wantEnv map[string]string, wantCfg string) {
	t.Helper()
	got := r.env
	if len(got) != len(wantEnv) {
		t.Errorf("env names: terminal %v, page %v", names(got), names(wantEnv))
	}
	for k, v := range wantEnv {
		if got[k] != v {
			t.Errorf("env %s: terminal %q, page %q", k, got[k], v)
		}
	}
	if r.cfg != wantCfg {
		t.Errorf("config differs from the page's:\n%s\n---\n%s", r.cfg, wantCfg)
	}
}

func names(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func answers(a ...string) string { return strings.Join(a, "\n") + "\n" }

func TestFlowCards(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	prompts := keyPrompts(t)
	cases := []struct {
		name    string
		stdin   string
		summary string
		keys    map[string]string
		input   onboard.ModelsInput
		labels  int
	}{
		{
			// 4 Claude Sonnet 5.6: Gemini key; voice model and voice kept; the
			// Anthropic key and model kept; no tool test.
			name:    "opus",
			stdin:   answers("4", flowGemini, "", "", flowAnthropic, "", "n", "n"),
			summary: "Summary: You talk to gemini-live-1 (Google AI Studio). Your agents are handled by claude-sonnet-5-6 (Anthropic). Cost: free with daily limits · $2/$10 per million tokens",
			keys:    map[string]string{"GEMINI_API_KEY": flowGemini, "ANTHROPIC_API_KEY": flowAnthropic},
			input:   onboard.ModelsInput{Voice: "gemini", Orchestrator: "anthropic"},
			labels:  2,
		},
		{
			// 3 DeepSeek, and the third listed Live model (the
			// default is first) and a voice.
			name:    "recommended",
			stdin:   answers("3", flowGemini, "3", "kore", flowDeepSeek, "n"),
			summary: "Summary: You talk to gemini-3.5-live (Google AI Studio). Your agents are handled by deepseek-flash (DeepSeek). Cost: free with daily limits · pay per use",
			keys:    map[string]string{"GEMINI_API_KEY": flowGemini, "DEEPSEEK_API_KEY": flowDeepSeek},
			input:   onboard.ModelsInput{Voice: "gemini", Orchestrator: "deepseek", VoiceModel: "gemini-3.5-live", VoiceName: "Kore"},
			labels:  2,
		},
		{
			// 2 Free trial: one key for both; the orchestrator
			// model is the second one listed (the default is first).
			name:    "free",
			stdin:   answers("2", flowGemini, "", "", "2", "n"),
			summary: "Summary: You talk to gemini-live-1 (Google AI Studio). Your agents are handled by gemini-3.8-flash (Gemini). Cost: free with daily limits",
			keys:    map[string]string{"GEMINI_API_KEY": flowGemini},
			input:   onboard.ModelsInput{Voice: "gemini", Orchestrator: "gemini", GeminiModel: "gemini-3.8-flash"},
			labels:  1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			*prompts = nil
			r := runFlow(t, c.stdin)
			if r.code != 0 {
				t.Fatalf("code %d\n%s", r.code, r.out)
			}
			if !strings.Contains(r.out, c.summary) {
				t.Errorf("summary missing:\n%s", r.out)
			}
			if trial := strings.Contains(r.out, "You are on the free trial"); trial != (c.name == "free") {
				t.Errorf("free trial line at the end: %v", trial)
			}
			if use := onboard.DataUse(c.input.Voice, c.input.Orchestrator); use == "" || strings.Count(r.out, use) != 1 {
				t.Errorf("what the companies may do with your words is not there once: %q\n%s", use, r.out)
			}
			if len(*prompts) != c.labels {
				t.Errorf("hidden key prompts: %v", *prompts)
			}
			for env, v := range c.keys {
				if r.env[env] != v {
					t.Errorf("%s not saved", env)
				}
			}
			wantEnv, wantCfg := webSave(t, c.input)
			for k, v := range c.keys {
				wantEnv[k] = v
			}
			sameSaved(t, r, wantEnv, wantCfg)
			if mode(t, r.envPa) != 0o600 || mode(t, r.cfgPath) != 0o600 {
				t.Error("files are not 0600")
			}
		})
	}
}

// On a fresh install, Enter at Custom's questions asks for the free Gemini
// key only (at the starting point it needs none: TestFlowNoVoice).
func TestFlowFreshInstallDefaultsAreFree(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	prompts := keyPrompts(t)
	for name, tc := range map[string]struct{ stdin, want string }{
		"custom": {answers("5", "1", flowGemini, "", "", "", "", "n"), "Orchestrator (the model that reads"},
	} {
		t.Run(name, func(t *testing.T) {
			*prompts = nil
			r := runFlow(t, tc.stdin)
			if r.code != 0 || !strings.Contains(r.out, tc.want) || strings.Contains(r.out, "Step 1") || r.env["SHEEPDOG_BRAIN_PROVIDER"] != "gemini" {
				t.Fatalf("code %d, orchestrator %q\n%s", r.code, r.env["SHEEPDOG_BRAIN_PROVIDER"], r.out)
			}
			if use := onboard.DataUse("gemini", "gemini"); strings.Count(r.out, use) != 1 {
				t.Errorf("want once: %s\n%s", use, r.out)
			}
			if len(*prompts) != 1 || !strings.Contains((*prompts)[0], "Gemini") {
				t.Errorf("key prompts %v, want the Gemini key only", *prompts)
			}
		})
	}
}

// Without a network a good key was called bad, and Enter then said "a key is
// needed". It can be saved unchecked, and three tries end with the next step.
func TestFlowKeyWithoutNetwork(t *testing.T) {
	for name, tc := range map[string]struct {
		down  bool
		stdin string
		code  int
		want  string
	}{
		"saved unchecked": {true, answers("2", flowGemini, "", "", "", "", "n"), 0, "Not checked."},
		"three tries":     {true, answers("2", flowGemini, "n", "", "n", "", "n"), 1, "When the network works, run sheepdog setup again"},
		"a bad key":       {false, answers("2", "bad", "bad", "bad"), 1, "no working key after 3 tries, so nothing was saved. Get a key at the address above, then run sheepdog setup again"},
	} {
		t.Run(name, func(t *testing.T) {
			fakeFlowAPI(t)
			noOnboardKeys(t)
			ep := onboardEndpoints()
			if tc.down {
				ep.GeminiBase = "http://gemini.down"
			}
			onboardEndpoints = func() onboard.Endpoints { return ep } // fakeFlowAPI puts it back
			r := runFlow(t, tc.stdin)
			if r.code != tc.code || !strings.Contains(r.out, tc.want) || strings.Contains(r.out, "That is the network, not your key.") != tc.down || strings.Contains(r.out, "a key is needed") {
				t.Errorf("exit %d\n%s", r.code, r.out)
			}
			if saved := r.env["GEMINI_API_KEY"] == flowGemini; saved != (tc.code == 0) {
				t.Errorf("key saved %v", saved)
			}
		})
	}
}

// Running init again and pressing Enter keeps a saved DeepSeek choice: only
// a new install starts without a voice.
func TestFlowEnterKeepsASavedDeepSeekChoice(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	fakeService(t)
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	saved := "GEMINI_API_KEY=" + flowGemini + "\nDEEPSEEK_API_KEY=" + flowDeepSeek + "\nSHEEPDOG_BRAIN_PROVIDER=deepseek\n"
	if err := os.WriteFile(envPath, []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := runInitTest(t, answers("", "", "", "", "", "n"), "--config", filepath.Join(dir, "config.toml"))
	env, err := onboard.ReadEnvFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 || !strings.Contains(out, "Starting point: DeepSeek") || env["SHEEPDOG_BRAIN_PROVIDER"] != "deepseek" {
		t.Fatalf("code %d, orchestrator %q\n%s", code, env["SHEEPDOG_BRAIN_PROVIDER"], out)
	}
}

// Enter through the whole menu on a saved setup keeps the model picked
// before, whatever the provider; with no pick it saves none.
func TestFlowEnterKeepsTheSavedModel(t *testing.T) {
	keys := "GEMINI_API_KEY=" + flowGemini + "\nDEEPSEEK_API_KEY=" + flowDeepSeek + "\nANTHROPIC_API_KEY=" + flowAnthropic + "\nVERTEX_API_KEY=" + flowVertex + "\nOPENROUTER_API_KEY=" + flowRouter + "\n"
	for provider, model := range map[string]string{
		"deepseek": "deepseek-v4-pro", "gemini": "gemini-3.8-flash", "anthropic": "claude-sonnet-5-5",
		"vertex": "gemini-4-hydrogen", "openrouter": "vendor/picked", "ollama": "nomic-embed-text",
	} {
		for _, where := range []string{"env", "toml", "nowhere"} {
			saved, compat := model, config.DefaultModelFor(provider) == ""
			if where == "nowhere" {
				saved = ""
			}
			if where != "env" && compat {
				continue // an OpenAI-compatible provider always has a model
			}
			t.Run(provider+"/"+where, func(t *testing.T) {
				fakeFlowAPI(t)
				noOnboardKeys(t)
				fakeService(t)
				keyPrompts(t)
				dir := t.TempDir()
				cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
				cfg, env := "[gemini.vertex]\nproject = \"my-project\"\n", keys+"SHEEPDOG_BRAIN_PROVIDER="+provider+"\n"
				if pr, ok := onboard.CompatPreset(initPresets(), provider); ok {
					cfg += "[[brain.openai_compat]]\nname = \"" + provider + "\"\nbase_url = \"" + pr.BaseURL + "\"\nmodel = \"" + saved + "\"\n"
				}
				if where == "toml" {
					cfg += "[brain]\nmodel = \"" + saved + "\"\n"
				}
				if where == "env" {
					env += "SHEEPDOG_BRAIN_MODEL=" + saved + "\n"
				}
				if err := errors.Join(os.WriteFile(cfgPath, []byte(cfg), 0o600), os.WriteFile(envPath, []byte(env), 0o600)); err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				code := runInit(context.Background(), []string{"--config", cfgPath}, strings.NewReader(strings.Repeat("\n", 30)), &out, &out)
				got, _ := onboard.ReadEnvFile(envPath)
				if code != 0 || got["SHEEPDOG_BRAIN_PROVIDER"] != provider || got["SHEEPDOG_BRAIN_MODEL"] != saved {
					t.Errorf("code %d: %s on %q, want %s on %q\n%s", code, got["SHEEPDOG_BRAIN_PROVIDER"], got["SHEEPDOG_BRAIN_MODEL"], provider, saved, out.String())
				}
			})
		}
	}
}

func TestFlowCustomOllama(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	prompts := keyPrompts(t)
	// Custom; voice Gemini and its key (model and voice kept); the
	// orchestrator Ollama (7): found running, the embedding model is not
	// the suggestion, pick llama3.2 by Enter; no tool test.
	r := runFlow(t, answers("5", "1", flowGemini, "", "", "7", "", "n", "n"))
	if r.code != 0 {
		t.Fatalf("code %d\n%s", r.code, r.out)
	}
	if !strings.Contains(r.out, "Ollama is running (2 models)") || !strings.Contains(r.out, "Summary: You talk to gemini-live-1 (Google AI Studio). Your agents are handled by llama3.2 (Ollama). Cost: free with daily limits · free on this computer") {
		t.Errorf("output:\n%s", r.out)
	}
	if len(*prompts) != 1 {
		t.Errorf("key prompts %v: Ollama needs no key", *prompts)
	}
	for _, k := range allFlowKeys[1:] {
		for _, v := range r.env {
			if v == k {
				t.Error("another key was saved")
			}
		}
	}
	in := onboard.ModelsInput{Voice: "gemini", Orchestrator: "ollama"}
	in.Compat.Model = "llama3.2"
	wantEnv, wantCfg := webSave(t, in)
	wantEnv["GEMINI_API_KEY"] = flowGemini
	sameSaved(t, r, wantEnv, wantCfg)
	if !strings.Contains(r.cfg, `name = "ollama"`) || !strings.Contains(r.cfg, `base_url = "http://localhost:11434/v1"`) && !strings.Contains(r.cfg, "ollama.test") {
		t.Errorf("config:\n%s", r.cfg)
	}
}

// A saved local model that is no longer installed would leave the
// orchestrator without a model: setup says so and offers an installed one.
func TestFlowSavedLocalModelNoLongerInstalled(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	fakeService(t)
	dir := t.TempDir()
	cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
	ollama, _ := onboard.CompatPreset(initPresets(), "ollama")
	cfg := "[[brain.openai_compat]]\nname = \"ollama\"\nbase_url = \"" + ollama.BaseURL + "\"\nmodel = \"gone:7b\"\n"
	env := "GEMINI_API_KEY=" + flowGemini + "\nSHEEPDOG_BRAIN_PROVIDER=ollama\nSHEEPDOG_BRAIN_MODEL=gone:7b\n"
	if err := errors.Join(os.WriteFile(cfgPath, []byte(cfg), 0o600), os.WriteFile(envPath, []byte(env), 0o600)); err != nil {
		t.Fatal(err)
	}
	code, out := runInitTest(t, strings.Repeat("\n", 30), "--config", cfgPath)
	got, _ := onboard.ReadEnvFile(envPath)
	if code != 0 || got["SHEEPDOG_BRAIN_MODEL"] != "llama3.2" || !strings.Contains(out, "gone:7b is not installed") {
		t.Errorf("code %d, model %q\n%s", code, got["SHEEPDOG_BRAIN_MODEL"], out)
	}
}

func TestFlowLocalServerNotRunning(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	// LM Studio (8) is down: it is reported with the fix, "s" types the
	// model name instead.
	r := runFlow(t, answers("5", "1", flowGemini, "", "", "8", "s", "my-model", "n", "n"))
	if r.code != 0 || !strings.Contains(r.out, "LM Studio is not running. Start LM Studio, then press Check again.") || r.env["SHEEPDOG_BRAIN_MODEL"] != "my-model" {
		t.Fatalf("code %d\n%s", r.code, r.out)
	}
}

func TestFlowOpenRouterListsToolModelsFirst(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	prompts := keyPrompts(t)
	// OpenRouter (5): the key is hidden; models with tool calling come
	// first and are marked; "1" picks the first of them.
	r := runFlow(t, answers("5", "1", flowGemini, "", "", "5", flowRouter, "1", "n", "n"))
	if r.code != 0 {
		t.Fatalf("code %d\n%s", r.code, r.out)
	}
	i, j, k := strings.Index(r.out, "1) vendor/with-tools (default, tool calling)"), strings.Index(r.out, "2) vendor/also-tools (tool calling)"), strings.Index(r.out, "3) vendor/no-tools (no tool calling)")
	if i < 0 || j < i || k < j {
		t.Errorf("list order:\n%s", r.out)
	}
	if r.env["SHEEPDOG_BRAIN_PROVIDER"] != "openrouter" || r.env["SHEEPDOG_BRAIN_MODEL"] != "vendor/with-tools" || r.env["OPENROUTER_API_KEY"] != flowRouter {
		t.Errorf("env %v", names(r.env))
	}
	if len(*prompts) != 2 || !strings.Contains((*prompts)[1], "openrouter API key") {
		t.Errorf("prompts %v", *prompts)
	}
}

func TestFlowGPTLiveAndOpenAIOrchestratorReusingTheKey(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	prompts := keyPrompts(t)
	// Custom; voice GPT-Live (3) + its key, model 2, voice kept; the
	// orchestrator OpenAI (6): reuse the voice key (y); model: the newest
	// small chat model is suggested (Enter); test tool calling (y).
	r := runFlow(t, answers("5", "3", flowOpenAI, "2", "", "6", "y", "", "y", "n"))
	if r.code != 0 {
		t.Fatalf("code %d\n%s", r.code, r.out)
	}
	if len(*prompts) != 1 {
		t.Errorf("key prompts %v: the voice key is reused", *prompts)
	}
	if r.env["SHEEPDOG_VOICE_PROVIDER"] != "openai" || r.env["SHEEPDOG_VOICE_OPENAI_MODEL"] != "gpt-live-2" || r.env["OPENAI_API_KEY"] != flowOpenAI {
		t.Errorf("voice env %v", names(r.env))
	}
	if _, ok := r.env["OPENAI_ORCH_API_KEY"]; ok {
		t.Error("the voice key was copied to the orchestrator's entry")
	}
	if r.env["SHEEPDOG_BRAIN_PROVIDER"] != "openai" || r.env["SHEEPDOG_BRAIN_MODEL"] != "gpt-5-mini" || !strings.Contains(r.cfg, `api_key_env = "OPENAI_API_KEY"`) {
		t.Errorf("brain %q %q\n%s", r.env["SHEEPDOG_BRAIN_PROVIDER"], r.env["SHEEPDOG_BRAIN_MODEL"], r.cfg)
	}
	if !strings.Contains(r.out, "openai tools") || !strings.Contains(r.out, "Cost: $0.05/min of open session · pay per use") {
		t.Errorf("output:\n%s", r.out)
	}
	in := onboard.ModelsInput{Voice: "openai", Orchestrator: "openai", VoiceModel: "gpt-live-2"}
	in.Compat.Model, in.Compat.ReuseKey = "gpt-5-mini", true
	wantEnv, wantCfg := webSave(t, in)
	wantEnv["OPENAI_API_KEY"] = flowOpenAI
	sameSaved(t, r, wantEnv, wantCfg)
}

func TestFlowVertexVoiceAndOrchestrator(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	prompts := keyPrompts(t)
	// Custom; voice Vertex (2): project, location kept, key; Live model
	// and voice kept; orchestrator Vertex (4): its model kept.
	r := runFlow(t, answers("5", "2", "my-project", "", flowVertex, "", "", "4", ""))
	if r.code != 0 {
		t.Fatalf("code %d\n%s", r.code, r.out)
	}
	if len(*prompts) != 1 {
		t.Errorf("key prompts %v: the project and key are asked once", *prompts)
	}
	if r.env["VERTEX_API_KEY"] != flowVertex || r.env["SHEEPDOG_GEMINI_BACKEND"] != "vertex" || r.env["SHEEPDOG_BRAIN_PROVIDER"] != "vertex" {
		t.Errorf("env %v", names(r.env))
	}
	if !strings.Contains(r.cfg, `project = "my-project"`) || !strings.Contains(r.cfg, `location = "us-central1"`) {
		t.Errorf("config:\n%s", r.cfg)
	}
	if !strings.Contains(r.out, "Google Vertex AI") || !strings.Contains(r.out, "billed to your Google Cloud project") {
		t.Errorf("summary:\n%s", r.out)
	}
	in := onboard.ModelsInput{Voice: "vertex", Orchestrator: "vertex"}
	in.Vertex.Project = "my-project"
	wantEnv, wantCfg := webSave(t, in)
	wantEnv["VERTEX_API_KEY"] = flowVertex
	sameSaved(t, r, wantEnv, wantCfg)
}

func TestFlowWrongKeyIsRetriedAndNeverPrinted(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	r := runFlow(t, answers("2", "AIza-flow-wrong-key", flowGemini, "", "", "", "n"))
	if r.code != 0 || !strings.Contains(r.out, "rejected the key") || strings.Contains(r.out, "AIza-flow-wrong-key") {
		t.Fatalf("code %d\n%s", r.code, r.out)
	}
}

func TestFlowNonInteractiveFlags(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	t.Setenv("GEMINI_API_KEY", flowGemini)
	t.Setenv("OPENROUTER_API_KEY", flowRouter)
	// A card.
	t.Setenv("DEEPSEEK_API_KEY", flowDeepSeek)
	r := runFlow(t, "", "--non-interactive", "--card", "recommended", "--voice-name", "Puck")
	if r.code != 0 || r.env["SHEEPDOG_BRAIN_PROVIDER"] != "deepseek" || r.env["DEEPSEEK_API_KEY"] != flowDeepSeek || !strings.Contains(r.out, "Starting point: DeepSeek") {
		t.Fatalf("recommended: code %d\n%s", r.code, r.out)
	}
	// Custom with flags: a preset, a model, a Live model.
	r = runFlow(t, "", "--non-interactive", "--orchestrator", "openrouter", "--model", "vendor/with-tools", "--voice-model", "gemini-3.5-live")
	if r.code != 0 || r.env["SHEEPDOG_BRAIN_PROVIDER"] != "openrouter" || r.env["SHEEPDOG_BRAIN_MODEL"] != "vendor/with-tools" || r.env["SHEEPDOG_GEMINI_MODEL"] != "gemini-3.5-live" {
		t.Fatalf("openrouter: code %d\n%s", r.code, r.out)
	}
	// A local preset picks its suggested model; the key checks and model
	// list go to the fake.
	r = runFlow(t, "", "--non-interactive", "--orchestrator", "ollama")
	if r.code != 0 || r.env["SHEEPDOG_BRAIN_MODEL"] != "llama3.2" {
		t.Fatalf("ollama: code %d\n%s", r.code, r.out)
	}
	// A missing key or an unknown choice is an error and writes nothing.
	t.Setenv("ANTHROPIC_API_KEY", "")
	r = runFlow(t, "", "--non-interactive", "--card", "opus")
	if r.code == 0 || !strings.Contains(r.out, "ANTHROPIC_API_KEY") || len(r.env) > 0 {
		t.Errorf("opus without a key: code %d\n%s", r.code, r.out)
	}
	if r := runFlow(t, "", "--non-interactive", "--card", "nope"); r.code == 0 || !strings.Contains(r.out, "--card") {
		t.Errorf("unknown card: %d %s", r.code, r.out)
	}
	if r := runFlow(t, "", "--non-interactive", "--orchestrator", "nope"); r.code == 0 {
		t.Errorf("unknown orchestrator: %d %s", r.code, r.out)
	}
}

func TestFlowNonInteractiveVertexAndToolTest(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	t.Setenv("VERTEX_API_KEY", flowVertex)
	t.Setenv("ANTHROPIC_API_KEY", flowAnthropic)
	r := runFlow(t, "", "--non-interactive", "--voice", "vertex", "--vertex-project", "p-1", "--vertex-location", "us-central1", "--orchestrator", "anthropic", "--model", "claude-sonnet-5-5")
	if r.code != 0 || r.env["VERTEX_API_KEY"] != flowVertex || r.env["SHEEPDOG_BRAIN_MODEL"] != "claude-sonnet-5-5" || !strings.Contains(r.cfg, `project = "p-1"`) {
		t.Fatalf("code %d\n%s", r.code, r.out)
	}
	if !strings.Contains(r.out, "$2/$10 per million tokens") {
		t.Errorf("summary:\n%s", r.out)
	}
}

func TestFlowLegacyFlagsStillWork(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	t.Setenv("GEMINI_API_KEY", flowGemini)
	t.Setenv("MY_API_KEY", "sk-flow-mine")
	r := runFlow(t, "", "--non-interactive", "--orchestrator", "compat", "--compat-name", "mine", "--compat-base-url", "http://mine.down/v1", "--compat-model", "m1", "--compat-key-env", "MY_API_KEY", "--skip-validate")
	if r.code != 0 || r.env["MY_API_KEY"] != "sk-flow-mine" || r.env["SHEEPDOG_BRAIN_PROVIDER"] != "mine" || !strings.Contains(r.cfg, `api_key_env = "MY_API_KEY"`) {
		t.Fatalf("code %d\n%s\n%s", r.code, r.out, r.cfg)
	}
	// --skip-validate saved the keys unchecked: the run says so for each
	// and names doctor, so a wrong key is not first found on the phone.
	for _, env := range []string{"GEMINI_API_KEY", "MY_API_KEY"} {
		if !strings.Contains(r.out, env+" will be saved without checking it (--skip-validate): run sheepdog doctor to check it") {
			t.Errorf("no unchecked notice for %s:\n%s", env, r.out)
		}
	}
}

// Non-interactive with a key missing: the error names the command the
// person runs to type it, since an agent cannot type a key for them.
func TestFlowMissingKeyNamesACommand(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	r := runFlow(t, "", "--non-interactive", "--orchestrator", "deepseek")
	if r.code == 0 || !strings.Contains(r.out, "fix: the person runs sheepdog keys set gemini") {
		t.Errorf("code %d\n%s", r.code, r.out)
	}
}

// Enter never writes a shell or numbered key, and a saved one is not copied.
func TestFlowKeepsOnlyKeysOnDisk(t *testing.T) {
	const other = "AIza-shell-other"
	enter := strings.Repeat("\n", 8)
	for _, tc := range []struct {
		name, shell, env, toml, want string // want: GEMINI_API_KEY in the env file after
		auto                         bool   // --non-interactive
		code                         int
	}{
		{name: "file beats shell", shell: "GEMINI_API_KEY", env: "GEMINI_API_KEY=" + flowGemini + "\n", want: flowGemini},
		{name: "shell only: asked", shell: "GEMINI_API_KEY", code: 1},
		{name: "numbered in the shell: asked", shell: "GEMINI_API_KEY_3", code: 1},
		{name: "numbered in the file", env: "GEMINI_API_KEY_2=" + flowGemini + "\n", auto: true},
		{name: "config.toml", toml: "[gemini]\napi_keys = [\"" + flowGemini + "\"]\n", auto: true},
		{name: "config.toml, Enter", toml: "[gemini]\napi_key = \"" + flowGemini + "\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeFlowAPI(t)
			noOnboardKeys(t)
			unsetEnv(t, "GEMINI_API_KEY")
			fakeService(t)
			if tc.shell != "" {
				t.Setenv(tc.shell, other)
			}
			dir := t.TempDir()
			cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
			for p, b := range map[string]string{cfgPath: tc.toml, envPath: tc.env} {
				if err := os.WriteFile(p, []byte(b), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"--config", cfgPath, "--non-interactive=" + strconv.FormatBool(tc.auto)}
			var out bytes.Buffer
			code := runInit(context.Background(), args, strings.NewReader(enter), &out, &out)
			env, _ := onboard.ReadEnvFile(envPath)
			if code != tc.code || env["GEMINI_API_KEY"] != tc.want || strings.Contains(out.String(), flowGemini) {
				t.Errorf("code %d, wrote the other key: %v\n%s", code, env["GEMINI_API_KEY"] == other, out.String())
			}
		})
	}
}

// Saved Opus: Enter keeps it; choosing the Sonnet card saves Sonnet.
func TestFlowSonnetCardOverSavedOpus(t *testing.T) {
	for stdin, opus := range map[string]bool{strings.Repeat("\n", 12): true, "4" + strings.Repeat("\n", 12): false} {
		fakeFlowAPI(t)
		noOnboardKeys(t)
		fakeService(t)
		dir := t.TempDir()
		envPath := filepath.Join(dir, ".env")
		env := "GEMINI_API_KEY=" + flowGemini + "\nANTHROPIC_API_KEY=" + flowAnthropic + "\nSHEEPDOG_BRAIN_PROVIDER=anthropic\nSHEEPDOG_BRAIN_MODEL=claude-opus-5-5\n"
		if err := os.WriteFile(envPath, []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		code := runInit(context.Background(), []string{"--config", filepath.Join(dir, "config.toml")}, strings.NewReader(stdin), &out, &out)
		b, _ := os.ReadFile(envPath)
		if code != 0 || strings.Contains(string(b), "claude-opus-5-5") != opus || strings.Contains(out.String(), "Starting point: Claude Sonnet") == opus {
			t.Errorf("opus kept %v: code %d\n%s", opus, code, out.String())
		}
	}
}

// The state the page loads names the same cards and summary the terminal
// printed.
func TestStartTableIsJSONServedToThePage(t *testing.T) {
	b, err := json.Marshal(onboard.Start())
	if err != nil || !strings.Contains(string(b), `"id":"recommended"`) || !strings.Contains(string(b), `"template":"You talk to {voice_model}`) {
		t.Errorf("%v %s", err, b)
	}
}

// Enter keeps the voice of someone whose last daemon had its keys elsewhere:
// "no voice" is not preselected.
func TestFlowVoiceFromAnotherEnvFile(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	fakeService(t)
	keyPrompts(t)
	dir := t.TempDir()
	t.Setenv("SHEEPDOG_DATA_DIR", dir)
	if err := daemon.WriteEnvRecord(dir, daemon.EnvRecord{Path: filepath.Join(dir, "project.env"), HadKeys: true}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	runInit(context.Background(), []string{"--config", filepath.Join(dir, "config.toml")}, strings.NewReader(answers("")), &out, &out)
	if !strings.Contains(out.String(), "Starting point: Free trial") {
		t.Error(out.String())
	}
}

// A config that does not load stops init before anything is saved.
func TestFlowBrokenConfigSavesNothing(t *testing.T) {
	noOnboardKeys(t)
	dir := t.TempDir()
	cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
	if err := os.WriteFile(cfgPath, []byte("[web\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code := runInit(context.Background(), []string{"--config", cfgPath, "--non-interactive", "--card", "none"}, strings.NewReader(""), &out, &out)
	if _, err := os.Stat(envPath); code != 1 || !os.IsNotExist(err) || !strings.Contains(out.String(), cfgPath) {
		t.Errorf("exit %d, env file: %v\n%s", code, err, out.String())
	}
}

// A new install and Enter at the starting point: no key is asked for, only
// "no voice" is saved, and it stays the choice on the next run. Then one card
// adds a voice and turns it on; and going back to none keeps the saved keys.
func TestFlowNoVoice(t *testing.T) {
	fakeFlowAPI(t)
	noOnboardKeys(t)
	fakeService(t)
	prompts := keyPrompts(t)
	dir := t.TempDir()
	cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
	for _, step := range []struct {
		name, stdin, want string
		args              []string
		enabled           string
		keys              int // hidden key prompts so far
	}{
		{"new, Enter", answers("", "n"), "Starting point: No voice for now.", nil, "false", 0},
		{"again, Enter", answers("", "n"), "Starting point: No voice for now.", nil, "false", 0},
		{"an agent, no card", "", "Starting point: No voice for now.", []string{"--non-interactive"}, "false", 0},
		{"add a voice", answers("2", flowGemini, "", "", "", "n"), "Starting point: Free trial", nil, "true", 1},
		{"Enter keeps the voice", answers("", "", "", "", "", "n"), "Starting point: Free trial", nil, "true", 1},
		{"back to none", "", "Starting point: No voice for now.", []string{"--non-interactive", "--card", "none"}, "false", 1},
	} {
		var out bytes.Buffer
		code := runInit(context.Background(), append([]string{"--config", cfgPath}, step.args...), strings.NewReader(step.stdin), &out, &out)
		env, err := onboard.ReadEnvFile(envPath)
		if err != nil {
			t.Fatal(err)
		}
		if code != 0 || !strings.Contains(out.String(), step.want) || env["SHEEPDOG_VOICE_ENABLED"] != step.enabled || len(*prompts) != step.keys {
			t.Fatalf("%s: code %d, enabled %q, key prompts %v\n%s", step.name, code, env["SHEEPDOG_VOICE_ENABLED"], *prompts, out.String())
		}
		if step.keys == 0 && len(env) != 1 {
			t.Errorf("%s: saved %v, want only the choice", step.name, names(env))
		}
		if step.keys > 0 && (env["GEMINI_API_KEY"] != flowGemini || env["SHEEPDOG_VOICE_PROVIDER"] != "gemini") {
			t.Errorf("%s: the saved key or voice is gone: %v", step.name, names(env))
		}
	}
}
