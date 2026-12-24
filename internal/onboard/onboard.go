// Package onboard holds the checks behind `sheepdog init` and `sheepdog
// doctor`: live, cheap validation of each API key (with the balance or
// quota where the API exposes it), herdr's reachability, the web port,
// the bind address, the project folders, the push config and the voice
// backends. Each check returns a Result with a one-line fix. No check
// ever prints or returns a key.
package onboard

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/gemini"
)

// Status is a check's outcome.
type Status int

const (
	OK Status = iota
	Warn
	Fail
	// Skip is a check that does not apply (no key configured for an
	// optional service).
	Skip
)

func (s Status) String() string {
	switch s {
	case OK:
		return "ok"
	case Warn:
		return "WARN"
	case Fail:
		return "FAIL"
	}
	return "skip"
}

// Result is one check: what was checked, what was found and, when it is
// not OK, the fix in one line.
type Result struct {
	Name   string
	Status Status
	Detail string
	Fix    string
	// Command, when set, is the one command that applies the fix (run by
	// the person when Person is set: it asks for a key or a choice).
	Command string
	// Person marks a fix only the person can do: type a key, sign in,
	// start herdr where their agents live.
	Person bool
	// CausedBy names the failed check that explains this one: fixing that
	// one fixes this one too.
	CausedBy string
	// keyBad marks a key that is missing or was rejected (keyFix), the
	// only key failures that explain another check.
	keyBad bool
	// Problem says why a key failed its check ("" for anything else).
	Problem KeyProblem
}

// KeyProblem is why a key failed its live check, as a short code: a page
// words it itself, beside the key's field.
type KeyProblem string

const (
	KeyRejected    KeyProblem = "rejected"
	KeyQuota       KeyProblem = "quota"
	KeyBalance     KeyProblem = "balance"
	KeyUnreachable KeyProblem = "unreachable"
	KeyOther       KeyProblem = "other"
)

// Line renders the result as one line: status, name, detail, fix.
func (r Result) Line() string {
	s := fmt.Sprintf("%-4s  %-18s %s", r.Status, r.Name, r.Detail)
	if r.Fix != "" && r.Status != OK {
		s += " — fix: " + r.Fix
	}
	return strings.Map(func(r rune) rune { // a server's words must not write a line of their own
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
}

// keyFix is the fix of a missing or rejected key: where to get one and
// the command that checks and saves it, never a hand edit of the file.
func keyFix(r Result, keyVar, consoleURL string) Result {
	r.Command, r.Person, r.keyBad = KeysSetCommand(keyVar), true, true
	if r.Command == "" {
		r.Command = "sheepdog setup"
	}
	r.Fix = fmt.Sprintf("get a key at %s, then run %s: it checks the key and saves it as %s", consoleURL, r.Command, keyVar)
	return r
}

// Endpoints are the API roots the key checks call; tests point them at
// an httptest server.
type Endpoints struct {
	// GeminiBase is the AI Studio API root
	// (https://generativelanguage.googleapis.com).
	GeminiBase string
	// OpenAIBase is the OpenAI API root (https://api.openai.com/v1).
	OpenAIBase string
	// VertexBase is the Vertex AI REST root for the key and project
	// check ("": https://aiplatform.googleapis.com).
	VertexBase string
	// VertexLive opens a setup-only Gemini Live session on Vertex AI and
	// closes it (CheckVertex's location check); nil skips that check.
	VertexLive func(ctx context.Context, apiKey, project, location, model string) error
	// GeminiLive is VertexLive for an AI Studio key (doctor's voice check).
	GeminiLive func(ctx context.Context, apiKey, model string) error
	// AnthropicBase is the Anthropic API root ("":
	// https://api.anthropic.com).
	AnthropicBase string
	// HTTP is the client (default: a 10 s timeout).
	HTTP *http.Client
}

// DefaultEndpoints are the real API roots.
func DefaultEndpoints() Endpoints {
	return Endpoints{GeminiBase: "https://generativelanguage.googleapis.com", OpenAIBase: "https://api.openai.com/v1", VertexLive: gemini.CheckVertexLive, GeminiLive: gemini.CheckLive}
}

func (e Endpoints) client() *http.Client {
	if e.HTTP != nil {
		return e.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// direct follows no redirect: one could lead to a local route of this computer.
func (e Endpoints) direct() *http.Client {
	c := *e.client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// httpStatusError is a non-2xx answer: the status and the API's message.
type httpStatusError struct {
	Status  int
	Message string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message)
}

// getJSON GETs url with the given headers and decodes a 2xx JSON body
// into out (nil: body discarded). The URL never carries a key.
func getJSON(ctx context.Context, c *http.Client, u string, header map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &httpStatusError{Status: resp.StatusCode, Message: apiMessage(data, resp.Status)}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

// apiMessage extracts error.message from an API error body (Google and
// OpenAI shapes alike), else its first line.
func apiMessage(data []byte, fallback string) string {
	var body struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &body) == nil && body.Error.Message != "" {
		return body.Error.Message
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(data)), "\n")
	if line == "" {
		return fallback
	}
	if len(line) > 200 {
		line = line[:200]
	}
	return line
}

// statusOf returns the HTTP status of err (an httpStatusError or a
// brain.APIError), 0 when there is none.
func statusOf(err error) (int, string) {
	var he *httpStatusError
	if errors.As(err, &he) {
		return he.Status, he.Message
	}
	var ae *brain.APIError
	if errors.As(err, &ae) {
		return ae.Status, ae.Message
	}
	return 0, ""
}

// keyFailure turns a failed key call into a Result naming the service
// and the fix: an invalid key, an exhausted quota or balance, or an
// unreachable API. The key is taken out of the provider's text: some APIs
// repeat the key they refuse.
func keyFailure(name, service, keyVar, consoleURL, key string, err error) Result {
	status, msg := statusOf(err)
	msg = redact.New().String(scrub(msg, key)) // and a masked copy's tail
	if service == "openrouter" {
		service = brain.ServiceOf(service).Name
	}
	switch brain.AccountProblemOf(status, msg) {
	case brain.ProblemInvalidKey:
		r := keyFix(Result{Name: name, Status: Fail, Detail: fmt.Sprintf("%s rejected the key (HTTP %d: %s)", service, status, msg)}, keyVar, consoleURL)
		r.Problem = KeyRejected
		return r
	case brain.ProblemQuota:
		return Result{Name: name, Status: Fail, Problem: KeyQuota, Detail: fmt.Sprintf("%s says the quota is used up (HTTP %d: %s)", service, status, msg), Fix: fmt.Sprintf("wait for the quota to reset or raise it (%s)", consoleURL)}
	case brain.ProblemBalance:
		if strings.Contains(consoleURL, "openrouter.ai") {
			consoleURL = brain.ServiceOf("openrouter").TopUp
		}
		return Result{Name: name, Status: Fail, Problem: KeyBalance, Detail: fmt.Sprintf("%s says the balance is used up (HTTP %d: %s)", service, status, msg), Fix: fmt.Sprintf("top up the account (%s)", consoleURL)}
	}
	if status != 0 {
		return Result{Name: name, Status: Fail, Detail: fmt.Sprintf("%s answered HTTP %d: %s", service, status, msg), Fix: "check the key and the service status, then run sheepdog doctor again"}
	}
	return Result{Name: name, Status: Fail, Problem: KeyUnreachable, Detail: fmt.Sprintf("%s unreachable: %s", service, scrub(err.Error(), key)), Fix: "check the network (and base_url), then run sheepdog doctor again"}
}

// CheckGeminiKey validates an AI Studio key with a model-list call (free).
// The key goes in the x-goog-api-key header, never the URL.
func CheckGeminiKey(ctx context.Context, ep Endpoints, key string) Result {
	const name, console = "gemini key", "https://aistudio.google.com/apikey"
	if key == "" {
		return keyFix(Result{Name: name, Status: Fail, Detail: "GEMINI_API_KEY is not set"}, "GEMINI_API_KEY", console+" (free)")
	}
	var out struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	u := strings.TrimSuffix(ep.GeminiBase, "/") + "/v1beta/models?pageSize=1000"
	if err := getJSON(ctx, ep.client(), u, map[string]string{"x-goog-api-key": key}, &out); err != nil {
		return keyFailure(name, "Gemini (AI Studio)", "GEMINI_API_KEY", console, key, err)
	}
	return Result{Name: name, Status: OK, Detail: fmt.Sprintf("valid (%d models); AI Studio does not expose the quota left — a 429 means today's free quota is used up", len(out.Models))}
}

// CheckOpenAIVoiceKey validates the GPT-Live key with a model-list call.
func CheckOpenAIVoiceKey(ctx context.Context, ep Endpoints, key string) Result {
	const name, console = "openai voice key", "https://platform.openai.com/api-keys"
	if key == "" {
		return Result{Name: name, Status: Skip, Detail: "OPENAI_API_KEY not set (GPT-Live voice unavailable; optional)"}
	}
	u := strings.TrimSuffix(ep.OpenAIBase, "/") + "/models"
	if err := getJSON(ctx, ep.client(), u, map[string]string{"Authorization": "Bearer " + key}, nil); err != nil {
		return keyFailure(name, "OpenAI", "OPENAI_API_KEY", console, key, err)
	}
	return Result{Name: name, Status: OK, Detail: "valid; billed per minute of open session (balance not exposed by the API)"}
}

// Compat describes one OpenAI-compatible orchestrator provider to check.
type Compat struct {
	// Name is the provider id (deepseek, or a [[brain.openai_compat]]
	// name).
	Name    string
	BaseURL string
	APIKey  string
	// KeyEnv names the key's variable, for the fix line.
	KeyEnv string
	// NoKey: a loopback server that needs no key.
	NoKey bool
	// Model is the model the probe runs ("" skips the probe).
	Model string
	// Thinking is DeepSeek's thinking field (nil for a generic provider).
	Thinking *bool
}

// probeTool is the one tool the tool-calling probe declares.
const probeTool = "report_ready"

// CheckCompat validates an OpenAI-compatible provider: the key with
// GET /models (free), the balance where the API exposes it (DeepSeek
// /user/balance, OpenRouter /key), and — when probe is set and Model is
// not empty — one tiny tool-calling turn (a few tokens), since the
// orchestrator cannot work on a model without tool calling.
func CheckCompat(ctx context.Context, ep Endpoints, c Compat, probe bool) []Result {
	name := c.Name + " key"
	if c.APIKey == "" && !c.NoKey {
		return []Result{keyFix(Result{Name: name, Status: Fail, Detail: c.KeyEnv + " is not set"}, c.KeyEnv, consoleOf(c.Name, c.BaseURL))}
	}
	m, err := brain.NewOpenAICompatModel(brain.OpenAICompatConfig{Provider: c.Name, BaseURL: c.BaseURL, APIKey: c.APIKey, NoKey: c.NoKey, Thinking: c.Thinking, HTTPClient: ep.client()})
	if err != nil {
		return []Result{{Name: name, Status: Fail, Detail: err.Error(), Fix: "fix the provider's config ([[brain.openai_compat]] in https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/config.md)"}}
	}
	console := consoleOf(c.Name, c.BaseURL)
	models, err := m.ListModels(ctx)
	if err != nil {
		return []Result{keyFailure(name, c.Name, c.KeyEnv, console, c.APIKey, err)}
	}
	detail := fmt.Sprintf("valid (%d models)", len(models))
	if c.NoKey && c.APIKey == "" {
		detail = fmt.Sprintf("local server reachable (%d models)", len(models))
	}
	out := []Result{{Name: name, Status: OK, Detail: detail}}
	if b, ok := balanceOf(ctx, ep, c); ok {
		if b.Problem == KeyRejected {
			return []Result{b}
		}
		out = append(out, b)
	}
	if probe && c.Model != "" {
		out = append(out, probeToolCall(ctx, m, c, console))
	}
	return out
}

// generator is the one call the tool-calling probe makes (an
// OpenAI-compatible or an Anthropic model).
type generator interface {
	Generate(ctx context.Context, model string, contents []*genai.Content, cfg *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error)
}

// probeToolCall runs one tiny turn that must call probeTool.
func probeToolCall(ctx context.Context, m generator, c Compat, console string) Result {
	name := c.Name + " tools"
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cfg := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText("You are a connectivity probe. Call the "+probeTool+" tool and nothing else.", genai.RoleUser),
		Tools:             []*genai.Tool{{FunctionDeclarations: []*genai.FunctionDeclaration{{Name: probeTool, Description: "Report that you are ready.", Parameters: &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{}}}}}},
		ThinkingConfig:    &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelMinimal},
	}
	resp, err := m.Generate(ctx, c.Model, []*genai.Content{genai.NewContentFromText("Call the tool now.", genai.RoleUser)}, cfg)
	if errors.Is(err, brain.ErrRefused) {
		return Result{Name: name, Status: Warn, Detail: fmt.Sprintf("model %s declined the probe request", c.Model), Fix: "try again, or pick another model"}
	}
	if err != nil {
		r := keyFailure(name, c.Name, c.KeyEnv, console, c.APIKey, err)
		if status, _ := statusOf(err); status == http.StatusNotFound || status == http.StatusBadRequest {
			r.Fix = fmt.Sprintf("check that model %q exists on %s and supports tool calling", c.Model, brain.ServiceOf(c.Name).Name)
		}
		return r
	}
	if len(resp.FunctionCalls()) == 0 {
		return Result{Name: name, Status: Warn, Detail: fmt.Sprintf("model %s answered without calling the probe tool", c.Model), Fix: "pick a model with reliable tool calling; the orchestrator acts only through tools"}
	}
	return Result{Name: name, Status: OK, Detail: fmt.Sprintf("model %s calls tools", c.Model)}
}

// consoleOf is where the user manages the provider's key.
func consoleOf(name, base string) string {
	switch {
	case name == brain.ProviderDeepSeek:
		return "https://platform.deepseek.com"
	case name == brain.ProviderAnthropic:
		return brain.ServiceOf(brain.ProviderAnthropic).Console
	case strings.Contains(base, "openrouter.ai"):
		return brain.ServiceOf("openrouter").Console
	case strings.Contains(base, "groq.com"):
		return "https://console.groq.com/keys"
	}
	return "the provider's console"
}

// openRouterKey is what OpenRouter's GET /key says about a key.
type openRouterKey struct {
	Usage float64  `json:"usage"`
	Limit *float64 `json:"limit"`
	// Only Remaining says a limit is reached: it can reset, Usage does not.
	Remaining  *float64 `json:"limit_remaining"`
	IsFreeTier bool     `json:"is_free_tier"`
}

func readOpenRouterKey(ctx context.Context, ep Endpoints, base, key string) (openRouterKey, error) {
	var out struct {
		Data openRouterKey `json:"data"`
	}
	err := getJSON(ctx, ep.client(), strings.TrimSuffix(base, "/")+"/key", map[string]string{"Authorization": "Bearer " + key}, &out)
	return out.Data, err
}

// ModelInUse is brain.model for the configured orchestrator, else c's own.
func ModelInUse(cfg config.Config, c config.OpenAICompat) string {
	if cfg.Brain.Provider == c.Name && cfg.Brain.Model != "" {
		return cfg.Brain.Model
	}
	return c.Model
}

// balanceOf reads the balance or credit left where the API exposes it.
// OpenRouter lists its models to anyone, so there a wrong key shows only
// here: the result is then the key's.
func balanceOf(ctx context.Context, ep Endpoints, c Compat) (Result, bool) {
	name := c.Name + " balance"
	auth := map[string]string{"Authorization": "Bearer " + c.APIKey}
	switch {
	case c.Name == brain.ProviderDeepSeek:
		var out struct {
			IsAvailable  *bool `json:"is_available"`
			BalanceInfos []struct {
				Currency     string `json:"currency"`
				TotalBalance string `json:"total_balance"`
			} `json:"balance_infos"`
		}
		if err := getJSON(ctx, ep.client(), strings.TrimSuffix(c.BaseURL, "/")+"/user/balance", auth, &out); err != nil {
			return Result{Name: name, Status: Warn, Detail: "could not read the balance: " + scrub(err.Error(), c.APIKey)}, true
		}
		if out.IsAvailable == nil {
			return Result{Name: name, Status: Warn, Detail: "could not read the balance: the answer does not say it"}, true
		}
		var parts []string
		for _, b := range out.BalanceInfos {
			parts = append(parts, b.TotalBalance+" "+b.Currency)
		}
		left := strings.Join(parts, ", ")
		if !*out.IsAvailable {
			if left != "" {
				left = " (" + left + ")"
			}
			return Result{Name: name, Status: Fail, Problem: KeyBalance, Detail: "balance used up" + left, Fix: "top up at https://platform.deepseek.com"}, true
		}
		return Result{Name: name, Status: OK, Detail: cmp.Or(left, "some") + " left"}, true
	case strings.Contains(c.BaseURL, "openrouter.ai"):
		d, err := readOpenRouterKey(ctx, ep, c.BaseURL, c.APIKey)
		if err != nil {
			if status, _ := statusOf(err); status == http.StatusUnauthorized {
				return keyFailure(c.Name+" key", c.Name, c.KeyEnv, consoleOf(c.Name, c.BaseURL), c.APIKey, err), true
			}
			return Result{Name: name, Status: Warn, Detail: "could not read the key's credit: " + scrub(err.Error(), c.APIKey)}, true
		}
		switch {
		case d.Remaining != nil && *d.Remaining <= 0:
			return Result{Name: name, Status: Fail, Problem: KeyBalance, Detail: "the key reached its spending limit", Fix: "raise the key's limit at https://openrouter.ai/settings/keys or wait for its reset"}, true
		case d.IsFreeTier && !strings.HasSuffix(c.Model, ":free") && c.Model != "openrouter/free":
			// The key's own limit says nothing about the account's money:
			// without bought credits every paid model answers 402.
			return Result{Name: name, Status: Warn, Detail: "the account has never bought credits, so only models ending in :free work", Fix: "buy credits at " + brain.ServiceOf("openrouter").TopUp + " or pick a :free model"}, true
		case d.IsFreeTier: // a :free model: the key's dollar limit is not money it has
			return Result{Name: name, Status: OK, Detail: "free tier (daily request limit; :free models only)"}, true
		case d.Remaining != nil && d.Limit != nil:
			return Result{Name: name, Status: OK, Detail: fmt.Sprintf("$%.2f of $%.2f left", *d.Remaining, *d.Limit)}, true
		}
		return Result{Name: name, Status: OK, Detail: fmt.Sprintf("$%.2f used", d.Usage)}, true
	}
	return Result{}, false
}

// HerdrInstallHint is the one-line fix when herdr-tui is missing.
const HerdrInstallHint = "install herdr-tui from https://github.com/herdrdev/herdr/releases and start it with herdr, then run sheepdog doctor again"

// HerdrInstall names both herdr apps, for a computer that has neither.
const HerdrInstall = "install herdr-app (https://herdr.dev/download/) or herdr-tui (https://github.com/herdrdev/herdr)"

// CheckHerdr reports whether the multiplexer herdr.backend picks
// answers: herdr-tui's socket (and its binary on PATH), herdr-core's socket,
// or with auto either of them.
func CheckHerdr(h config.Herdr) Result {
	switch h.Backend {
	case config.HerdrBackendHC:
		return checkHC(h.HCSocketPath())
	case config.HerdrBackendAuto, "":
		if r := checkHC(h.HCSocketPath()); r.Status == OK && !socketAnswers(h.Socket) {
			return r
		}
		if onlyHCInstalled(h) {
			return checkHC(h.HCSocketPath())
		}
	}
	return checkOldHerdr(h.Socket)
}

// onlyHCInstalled reports, for herdr.backend auto with neither herdr
// answering, whether herdr-core is the one installed: hc on PATH and no
// herdr-tui. auto then follows herdr-core, and its check must say how to
// start herdr-core, not how to install herdr-tui.
func onlyHCInstalled(h config.Herdr) bool {
	if socketAnswers(h.Socket) {
		return false
	}
	_, hcErr := exec.LookPath("hc")
	_, tuiErr := exec.LookPath("herdr")
	return hcErr == nil && tuiErr != nil
}

// HerdrTarget is the herdr program CheckHerdr checks for h, by its name
// in the docs (herdr-tui or herdr-core), and that program's socket.
func HerdrTarget(h config.Herdr) (name, socket string) {
	switch h.Backend {
	case config.HerdrBackendHC:
		return "herdr-core", h.HCSocketPath()
	case config.HerdrBackendAuto, "":
		if (socketAnswers(h.HCSocketPath()) && !socketAnswers(h.Socket)) || onlyHCInstalled(h) {
			return "herdr-core", h.HCSocketPath()
		}
	}
	return "herdr-tui", h.Socket
}

// socketAnswers reports whether a unix socket accepts a connection.
func socketAnswers(socket string) bool {
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// checkHC reports whether herdr-core's socket answers.
func checkHC(socket string) Result {
	const name = "herdr-core"
	if socketAnswers(socket) {
		return Result{Name: name, Status: OK, Detail: "socket " + socket + " answers"}
	}
	return Result{Name: name, Status: Fail, Detail: "herdr-core's socket " + socket + " does not answer", Fix: "run: hc server start (or set herdr.hc_socket / SHEEPDOG_HC_SOCKET)", Command: "hc server start", Person: true}
}

// checkOldHerdr reports whether herdr-tui's socket answers and its binary is
// on PATH.
func checkOldHerdr(socket string) Result {
	const name = "herdr-tui"
	_, binErr := exec.LookPath("herdr")
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err == nil {
		_ = conn.Close()
		return Result{Name: name, Status: OK, Detail: "socket " + socket + " answers"}
	}
	if binErr != nil {
		return Result{Name: name, Status: Fail, Detail: "no herdr-tui on PATH and no socket at " + socket, Fix: HerdrInstallHint, Person: true}
	}
	return Result{Name: name, Status: Fail, Detail: "herdr-tui is installed but its socket " + socket + " does not answer", Fix: "start herdr-tui (or set herdr.socket / SHEEPDOG_HERDR_SOCKET to its socket)", Person: true}
}

// DialPort is how CheckPort tries the web port; tests guard it so none
// reaches a daemon running on this machine.
var DialPort = net.DialTimeout

// CheckPort reports whether the web port is free, serves this daemon, or
// is taken by another program.
func CheckPort(ctx context.Context, c *http.Client, bind string, port int) Result {
	const name = "web port"
	host := bind
	if ip := net.ParseIP(bind); bind == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := DialPort("tcp", addr, time.Second)
	if err != nil {
		return Result{Name: name, Status: OK, Detail: addr + " is free (the daemon is not running)"}
	}
	_ = conn.Close()
	if c == nil {
		c = &http.Client{Timeout: 3 * time.Second}
	}
	var hello struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := getJSON(ctx, c, "http://"+addr+"/api/hello", nil, &hello); err == nil && hello.Name == "sheepdog" {
		return Result{Name: name, Status: OK, Detail: fmt.Sprintf("the daemon is up on %s (version %s)", addr, hello.Version)}
	}
	return Result{Name: name, Status: Fail, Detail: addr + " is taken by another program", Fix: "stop that program or set web.port / SHEEPDOG_WEB_PORT to a free port"}
}

// CheckBind says who can reach the daemon. remoteDevices counts the
// paired devices that last came in over the network (Tailscale or LAN):
// with the daemon on this machine only they cannot connect, a warning.
func CheckBind(w config.Web, remoteDevices int) Result {
	const name = "bind"
	if w.IsLoopback() {
		if remoteDevices > 0 {
			return Result{Name: name, Status: Warn,
				Detail: fmt.Sprintf("bind %s: this machine only, so %d device(s) paired over the network cannot reach it (phone access is off)", w.Bind, remoteDevices),
				Fix:    "turn phone access on: sheepdog setup --non-interactive --phone-access on", Command: "sheepdog setup --non-interactive --phone-access on", Person: true}
		}
		return Result{Name: name, Status: OK, Detail: "bind " + w.Bind + ": this machine only (turn on phone access in sheepdog setup for the app)"}
	}
	return Result{Name: name, Status: OK, Detail: "bind " + w.Bind + ": TLS and paired devices only (pair with sheepdog pair)"}
}

// RemoteDevices counts the paired, not revoked devices in
// <dataDir>/devices.json that last reached the daemon over the network
// (Tailscale or LAN). A missing or unreadable file counts 0.
func RemoteDevices(dataDir string) int {
	if dataDir == "" {
		return 0
	}
	b, err := os.ReadFile(filepath.Join(dataDir, "devices.json"))
	if err != nil {
		return 0
	}
	var list []struct {
		LastNetwork string          `json:"last_network"`
		Revoked     json.RawMessage `json:"revoked"`
	}
	if json.Unmarshal(b, &list) != nil {
		return 0
	}
	n := 0
	for _, d := range list {
		if (len(d.Revoked) == 0 || string(d.Revoked) == "null") && (d.LastNetwork == pair.KindTailscale || d.LastNetwork == pair.KindLAN) {
			n++
		}
	}
	return n
}

// JSONCheck is one check of `sheepdog doctor --json`: the same facts as
// Line, as fields an agent reads without parsing text. Status is one of
// ok, warn, fail, skip; Fix, Command and Person are set only for warn and
// fail. Every field is always present. Check names (and so CausedBy) are
// a stable API: agents match on them, so do not rename a check.
type JSONCheck struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
	Fix      string `json:"fix"`
	Command  string `json:"command"`
	Person   bool   `json:"person"`
	CausedBy string `json:"caused_by"`
}

// JSONReport is the whole of `sheepdog doctor --json`. OK is false when
// any check failed, the same as the exit code.
type JSONReport struct {
	OK     bool        `json:"ok"`
	Checks []JSONCheck `json:"checks"`
	// Help is doctor's link for its first failure (HelpURL).
	Help string `json:"help,omitempty"`
}

// jsonStatus is each Status as doctor --json spells it, fixed whatever
// the text labels become.
var jsonStatus = map[Status]string{OK: "ok", Warn: "warn", Fail: "fail", Skip: "skip"}

// Report turns results into the JSON report.
func Report(rs []Result) JSONReport {
	rep := JSONReport{OK: !Failed(rs), Checks: make([]JSONCheck, 0, len(rs))}
	for _, r := range rs {
		c := JSONCheck{Name: r.Name, Status: jsonStatus[r.Status], Detail: r.Detail, CausedBy: r.CausedBy}
		if r.Status == Warn || r.Status == Fail {
			c.Fix, c.Command, c.Person = r.Fix, r.Command, r.Person
		}
		rep.Checks = append(rep.Checks, c)
	}
	return rep
}

// CheckProjectRoots checks that the project folders can be listed. On
// macOS a protected folder (Documents, Desktop, Downloads, iCloud Drive)
// blocks until the program is allowed in, and sheepdog skips it; the
// daemon is allowed separately from the terminal this runs in.
func CheckProjectRoots(roots []string) []Result {
	const name = "project folders"
	var bad []string
	seen := map[string]bool{}
	for _, r := range roots {
		if b := fsaccess.Probe(r); b != nil && !seen[b.Path] {
			seen[b.Path] = true
			bad = append(bad, b.Path)
		}
	}
	if len(bad) == 0 {
		return []Result{{Name: name, Status: OK, Detail: "readable"}}
	}
	return []Result{{Name: name, Status: Warn, Detail: "sheepdog cannot read " + strings.Join(bad, ", "),
		Fix: "Allow sheepdog in System Settings ▸ Privacy & Security ▸ Files and Folders (or Full Disk Access)"}}
}

var reVersion = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,31}$`)

// CheckGateway asks the gateway for assistants on the web (GET /v1/health) whether it is
// there and set up. It sends no id and no key.
// The shared one only warns: nobody chose it, and voice, phone and factory work without it.
func CheckGateway(ctx context.Context, e Endpoints, base string, shared bool) Result {
	r := Result{Name: "assistants", Status: Fail, Fix: "check the network and assistants.gateway_url (gateway/README.md)"}
	if shared {
		r.Status, r.Fix = Warn, "nothing, unless an AI personal assistant is connected: then check the network and try again later"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/v1/health", nil)
	var res *http.Response
	if err == nil {
		res, err = e.direct().Do(req)
	}
	if err != nil {
		r.Detail = "the gateway does not answer: " + err.Error()
		return r
	}
	defer func() { _ = res.Body.Close() }()
	var h struct {
		OK      bool
		Version string
	}
	switch {
	case json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&h) != nil || res.StatusCode != http.StatusOK || !reVersion.MatchString(h.Version):
		r.Detail = fmt.Sprintf("%s answers HTTP %d: not a sheepdog gateway, or one that is not set up", base, res.StatusCode)
	case !h.OK:
		r.Status, r.Detail, r.Fix = Warn, "the gateway "+base+" is paused", ""
	default:
		return Result{Name: r.Name, Status: OK, Detail: fmt.Sprintf("the gateway %s answers (v%s)", base, h.Version)}
	}
	return r
}

// CheckPush checks phone notifications by push.mode: the relay's
// GET /v1/health (relay), the [push.apns] key file (apns), or nothing
// (off). A half-filled [push.apns] is reported in every mode: with the
// mode unset it is why the relay is used instead.
func CheckPush(ctx context.Context, e Endpoints, p config.Push) Result {
	const name = "push"
	set := 0
	for _, v := range []string{p.APNs.KeyPath, p.APNs.KeyID, p.APNs.TeamID, p.APNs.Topic} {
		if strings.TrimSpace(v) != "" {
			set++
		}
	}
	mode := p.EffectiveMode()
	if set > 0 && set < 4 && mode != config.PushModeOff {
		return Result{Name: name, Status: Fail, Detail: fmt.Sprintf("[push.apns] has %d of its 4 values (push.mode %s)", set, mode), Fix: "set key_path, key_id, team_id and topic, or none (dev/reference/push.md)"}
	}
	switch mode {
	case config.PushModeOff:
		return Result{Name: name, Status: Skip, Detail: "push.mode is off: no phone notifications (https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/phone.md#notifications)"}
	case config.PushModeRelay:
		v, relay, err := push.Health(ctx, e.direct(), p.Relay.URL)
		switch {
		case err != nil && strings.Contains(p.Relay.URL, ".REPLACE."):
			return Result{Name: name, Status: Warn, Detail: "push.mode relay: " + err.Error(), Fix: "set push.relay.url to your own relay, or push.mode = \"apns\" with your own key (https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/phone.md#notifications)"}
		case err != nil:
			return Result{Name: name, Status: Fail, Detail: "push relay " + config.HideLogin(p.Relay.URL+": "+err.Error()), Fix: "check the network and push.relay.url (relay/README.md)"}
		}
		detail := fmt.Sprintf("push.mode relay: %s answers (v%s); notification content is end-to-end encrypted", config.HideLogin(relay), v)
		if relay == config.SharedRelayFallbackURL && relay != strings.TrimRight(p.Relay.URL, "/") {
			detail += "; " + p.Relay.URL + " cannot be reached from here, so notifications use this address"
		}
		return Result{Name: name, Status: OK, Detail: detail}
	}
	a := p.APNs
	if set == 0 {
		return Result{Name: name, Status: Fail, Detail: "push.mode is apns but [push.apns] is empty", Fix: "set key_path, key_id, team_id and topic, or push.mode = \"relay\" (dev/reference/push.md)"}
	}
	st, err := os.Stat(a.KeyPath)
	if err != nil {
		return Result{Name: name, Status: Fail, Detail: "APNs key file: " + err.Error(), Fix: "point push.apns.key_path at the .p8 file (dev/reference/push.md)"}
	}
	if st.Mode().Perm()&0o077 != 0 {
		return Result{Name: name, Status: Warn, Detail: "APNs key file is readable by other users", Fix: "chmod 600 " + a.KeyPath}
	}
	return Result{Name: name, Status: OK, Detail: "push.mode apns: APNs configured for " + a.Topic}
}

// CheckVoice reports which voice backends have what they need and
// whether voice.provider is one of them.
func CheckVoice(cfg config.Config) Result {
	const name = "voice"
	if !cfg.Voice.Enabled {
		return Result{Name: name, Status: Skip, Detail: "off: you chose no voice for now (sheepdog setup adds one)"}
	}
	var have []string
	geminiOK := false
	switch cfg.Gemini.Backend {
	case "vertex":
		geminiOK = cfg.Gemini.Vertex.APIKey != "" && cfg.Gemini.Vertex.Project != ""
	default:
		geminiOK = cfg.Gemini.APIKey != ""
	}
	if geminiOK {
		have = append(have, "gemini ("+cfg.Gemini.Backend+")")
	}
	openaiOK := cfg.Voice.OpenAI.APIKey != ""
	if openaiOK {
		have = append(have, "openai")
	}
	if (cfg.Voice.Provider == "gemini" && !geminiOK) || (cfg.Voice.Provider == "openai" && !openaiOK) {
		fix := "set GEMINI_API_KEY (sheepdog setup)"
		switch {
		case cfg.Voice.Provider == "openai":
			fix = "set OPENAI_API_KEY, or voice.provider = \"gemini\""
		case cfg.Gemini.Backend == "vertex":
			fix = "set VERTEX_API_KEY and VERTEX_PROJECT, or gemini.backend = \"aistudio\""
		}
		return Result{Name: name, Status: Fail, Detail: "voice.provider " + cfg.Voice.Provider + " has no credentials", Fix: fix}
	}
	return Result{Name: name, Status: OK, Detail: "starts on " + cfg.Voice.Provider + "; available: " + strings.Join(have, ", ")}
}

// checkVoiceLive is r, a voice check that passed, after opening the Gemini
// Live socket once. Nothing is said, so it costs nothing. With try false,
// or for GPT-Live (billed while a session is open), r says it did not connect.
func checkVoiceLive(ctx context.Context, ep Endpoints, cfg config.Config, r Result, try bool) Result {
	g := cfg.Gemini
	vertex := g.Backend == "vertex"
	if !try || cfg.Voice.Provider != "gemini" || (vertex && ep.VertexLive == nil) || (!vertex && ep.GeminiLive == nil) {
		r.Detail += " (this check did not connect)"
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	key, model := g.APIKey, g.Model
	var err error
	if vertex {
		key, model = g.Vertex.APIKey, g.VertexModel()
		err = ep.VertexLive(ctx, key, g.Vertex.Project, g.Vertex.Location, model)
	} else {
		err = ep.GeminiLive(ctx, key, model)
	}
	if err != nil {
		r = Result{Name: r.Name, Status: Fail, Detail: "Gemini Live did not connect with " + model + ": " + scrub(err.Error(), key), Fix: "check the key and the voice model (sheepdog setup)"}
		var refused *gemini.HandshakeError
		if ne := net.Error(nil); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
			r.Fix = "run sheepdog update"
		} else if errors.As(err, &ne) {
			r.Detail, r.Fix = "no connection to Google: "+scrub(err.Error(), key), "check this computer's network, then run sheepdog doctor again"
		}
		return r
	}
	r.Detail += "; Gemini Live connected"
	return r
}

// CheckSecretFile warns when a file holding secrets is readable by other
// users (a missing file is fine).
func CheckSecretFile(name, path string) Result {
	st, err := os.Stat(path)
	if err != nil {
		return Result{Name: name, Status: Skip, Detail: path + " not present"}
	}
	if st.Mode().Perm()&0o077 != 0 {
		return Result{Name: name, Status: Warn, Detail: fmt.Sprintf("%s is readable by other users (%04o)", path, st.Mode().Perm()), Fix: "chmod 600 " + path}
	}
	return Result{Name: name, Status: OK, Detail: path + " is private (0600)"}
}
