package onboard

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
)

// DoctorOptions configures Doctor.
type DoctorOptions struct {
	// Endpoints are the key checks' API roots (DefaultEndpoints).
	Endpoints Endpoints
	// Probe runs one tiny tool-calling turn on each OpenAI-compatible
	// orchestrator provider (a few tokens each).
	Probe bool
	// ConfigPath and EnvPath are the files checked for permissions ("":
	// not checked).
	ConfigPath, EnvPath string
	// PortClient is the client of the port check's /api/hello call.
	PortClient *http.Client
	// Environment adds the herdr-app, Sheepdog.app and backend checks when
	// non-nil.
	Environment *Environment
	// TailscaleFunnel, when set, checks whether Tailscale Funnel is exposing
	// cfg.Web.Port to the public internet.
	TailscaleFunnel func(ctx context.Context, port int) (bool, error)
	// Home, HerdrAppHomeEnv and HCSessionEnv carry shell environment overrides
	// so Doctor can warn when a shell diverges from the login service.
	Home            string
	HerdrAppHomeEnv string
	HCSessionEnv    string
	// ServiceInstalled and ServicePATH describe the installed login service
	// unit when present.
	ServiceInstalled bool
	ServicePATH      string
	// RemoteDevices is the number of paired devices that reach the daemon
	// over the network (RemoteDevices(cfg.DataDir)); with the daemon on
	// loopback the bind check warns that they cannot connect.
	RemoteDevices int
}

// Doctor runs every check on the effective config, in a fixed order.
func Doctor(ctx context.Context, cfg config.Config, o DoctorOptions) []Result {
	var out []Result
	out = append(out, CheckHerdr(cfg.Herdr))
	if o.Environment != nil {
		out = append(out, environmentChecks(cfg, *o.Environment, o)...)
	}
	if o.ServiceInstalled {
		goos := ""
		if o.Environment != nil {
			goos = o.Environment.OS
		}
		if missing := service.MissingFallbackDirs(o.ServicePATH, o.Home, goos); len(missing) > 0 {
			out = append(out, Result{
				Name:   "login service",
				Status: Warn,
				Detail: fmt.Sprintf("installed unit PATH omits %s (GUI launches may miss herdr/hc)", strings.Join(missing, ", ")),
				Fix:    "run: sheepdog service install",
			})
		} else {
			out = append(out, Result{Name: "login service", Status: OK, Detail: "installed, PATH includes user tool directories"})
		}
	}
	out = append(out, checkGeminiKeys(ctx, o.Endpoints, cfg)...)
	if cfg.Gemini.Vertex.APIKey != "" || cfg.Gemini.Vertex.Project != "" {
		r := Result{Name: "vertex", Status: OK, Detail: "VERTEX_API_KEY and VERTEX_PROJECT set (not checked live)"}
		if cfg.Gemini.Vertex.APIKey == "" || cfg.Gemini.Vertex.Project == "" {
			r = Result{Name: "vertex", Status: Fail, Detail: "only one of VERTEX_API_KEY and VERTEX_PROJECT is set", Fix: "set both, or neither"}
		}
		out = append(out, r)
	}
	if cfg.DeepSeek.APIKey != "" {
		model := brain.DefaultDeepSeekModel
		if cfg.Brain.Provider == brain.ProviderDeepSeek {
			model = cfg.Brain.Model
		}
		off := false
		out = append(out, CheckCompat(ctx, o.Endpoints, Compat{Name: brain.ProviderDeepSeek, BaseURL: cfg.DeepSeek.BaseURL, APIKey: cfg.DeepSeek.APIKey, KeyEnv: "DEEPSEEK_API_KEY", Model: model, Thinking: &off}, o.Probe)...)
	}
	if cfg.Anthropic.APIKey != "" {
		out = append(out, checkAnthropic(ctx, o, cfg)...)
	}
	for _, c := range cfg.Brain.OpenAICompat {
		if !c.Usable() {
			st := Skip
			if cfg.Brain.Provider == c.Name {
				st = Fail
			}
			r := Result{Name: c.Name + " key", Status: st, Detail: c.APIKeyEnv + " is not set"}
			if st == Fail {
				r = keyFix(r, c.APIKeyEnv, consoleOf(c.Name, c.BaseURL))
			} else {
				r.Fix = "put the key in " + c.APIKeyEnv + " (sheepdog setup writes it)"
			}
			out = append(out, r)
			continue
		}
		out = append(out, CheckCompat(ctx, o.Endpoints, Compat{Name: c.Name, BaseURL: c.BaseURL, APIKey: c.APIKey, KeyEnv: c.APIKeyEnv, NoKey: c.KeyOptional(), Model: c.Model}, o.Probe)...)
	}
	out = append(out, checkOrchestrator(cfg))
	out = append(out, CheckOpenAIVoiceKey(ctx, o.Endpoints, cfg.Voice.OpenAI.APIKey))
	out = append(out, CheckVoice(cfg))
	out = append(out, CheckPort(ctx, o.PortClient, cfg.Web.Bind, cfg.Web.Port))
	out = append(out, CheckBind(cfg.Web, o.RemoteDevices))
	if o.TailscaleFunnel != nil {
		if active, err := o.TailscaleFunnel(ctx, cfg.Web.Port); err == nil && active {
			out = append(out, Result{
				Name:   "tailscale funnel",
				Status: Fail,
				Detail: fmt.Sprintf("Tailscale Funnel is exposing port %d to the public internet", cfg.Web.Port),
				Fix:    "run tailscale funnel reset (use tailscale serve for tailnet-only access)",
			})
		}
	}
	out = append(out, CheckProjectRoots(cfg.Supervisor.ProjectRoots)...)
	out = append(out, CheckPush(ctx, o.Endpoints, cfg.Push))
	if o.ConfigPath != "" {
		out = append(out, CheckSecretFile("config file", o.ConfigPath))
	}
	if o.EnvPath != "" {
		out = append(out, CheckSecretFile("env file", o.EnvPath))
	}
	return linkCauses(cfg, out)
}

// linkCauses marks the checks that only fail because another one did.
// The voice and orchestrator checks look at whether a key is set; when the
// key is set but its own check failed, they would say ok while the daemon
// cannot use it. They then fail too and name the check to fix first, so a
// reader (a person or an agent) fixes the cause and not the symptom.
func linkCauses(cfg config.Config, out []Result) []Result {
	// keyFailed reports whether every check named name (or "name i/n")
	// failed, and the name of the first one.
	keyFailed := func(name string) (string, bool) {
		first, failed, any := "", true, false
		for _, r := range out {
			if r.Name != name && !strings.HasPrefix(r.Name, name+" ") {
				continue
			}
			any = true
			if r.Status != Fail {
				failed = false
			} else if first == "" {
				first = r.Name
			}
		}
		return first, any && failed
	}
	for i, r := range out {
		if r.Status == Fail || r.Status == Skip {
			continue
		}
		switch r.Name {
		case "voice":
			if cfg.Voice.Provider != "gemini" || cfg.Gemini.Backend == "vertex" {
				continue
			}
			cause, bad := keyFailed("gemini key")
			if !bad {
				continue
			}
			r.Detail = "starts on gemini, but no Gemini key passed its check"
			r.Status = Fail
			if cfg.Voice.OpenAI.APIKey != "" {
				r.Status = Warn
				r.Detail += " (openai is set up and can be picked on the phone)"
			}
			r.CausedBy = cause
			out[i] = r
		case "orchestrator":
			keyCheck := cfg.Brain.Provider + " key"
			if cfg.Brain.Provider == brain.ProviderVertex {
				keyCheck = "vertex"
			}
			cause, bad := keyFailed(keyCheck)
			if !bad {
				continue
			}
			r.Status = Fail
			r.Detail = fmt.Sprintf("brain.provider %s: its key failed its check, so the orchestrator would be off", cfg.Brain.Provider)
			r.CausedBy = cause
			out[i] = r
		}
	}
	return out
}

func environmentChecks(cfg config.Config, env Environment, o DoctorOptions) []Result {
	var out []Result
	switch env.Panel {
	case PanelNotApplicable:
		out = append(out, Result{Name: "herdr-app panel", Status: Skip, Detail: "herdr-app not found"})
	case PanelMissing:
		out = append(out, Result{Name: "herdr-app panel", Status: Warn, Detail: "not installed", Fix: "sheepdog setup installs it"})
	case PanelOutdated:
		out = append(out, Result{Name: "herdr-app panel", Status: Warn, Detail: "older than this sheepdog", Fix: "sheepdog setup installs it"})
	case PanelCurrent:
		out = append(out, Result{Name: "herdr-app panel", Status: OK, Detail: "matches this sheepdog"})
	}
	if env.HerdrApp && env.Panel != PanelNotApplicable && env.Panel != PanelMissing && !env.PanelDocked {
		out = append(out, Result{
			Name:   "herdr-app layout",
			Status: Warn,
			Detail: fmt.Sprintf("the panel is installed but not docked in the layout herdr-app shows (%s)", env.ShownLayout),
			Fix:    "sheepdog setup switches to the Sheepdog layout, or open the panel and choose Copy my layout",
		})
	}
	if env.OS == "darwin" && env.HerdrApp {
		const fix = "brew install --cask kccarlos/tap/sheepdog-app"
		if env.SheepdogApp {
			out = append(out, Result{Name: "Sheepdog.app", Status: OK, Detail: "installed"})
		} else {
			out = append(out, Result{Name: "Sheepdog.app", Status: Warn, Detail: "not installed", Fix: fix})
		}
	}
	if advice := AdviseBackend(cfg, env); advice.Ask {
		out = append(out, Result{Name: "herdr backend", Status: Warn, Detail: advice.Why, Fix: "run sheepdog setup to choose"})
	}
	if appEnv := strings.TrimSpace(o.HerdrAppHomeEnv); appEnv != "" {
		def := ""
		if o.Home != "" {
			def = filepath.Join(o.Home, ".config", "herdr-app")
		}
		if def == "" || filepath.Clean(appEnv) != filepath.Clean(def) {
			out = append(out, Result{
				Name:   "HERDR_APP_HOME",
				Status: Warn,
				Detail: fmt.Sprintf("HERDR_APP_HOME=%s overrides ~/.config/herdr-app in this shell", appEnv),
				Fix:    "unset HERDR_APP_HOME unless you mean to target a separate herdr-app home",
			})
		}
	}
	if sess := strings.TrimSpace(o.HCSessionEnv); sess != "" && sess != "default" {
		out = append(out, Result{
			Name:   "HC_SESSION",
			Status: Warn,
			Detail: fmt.Sprintf("HC_SESSION=%s points this shell at a non-default herdr-core session (the login service uses default unless herdr.hc_socket is set)", sess),
			Fix:    "unset HC_SESSION, or set herdr.hc_socket in config.toml so the daemon uses the same session",
		})
	}
	return out
}

// checkAnthropic checks the Anthropic key with the free model list and,
// with o.Probe, runs the tool-calling probe on the model the
// orchestrator would use.
func checkAnthropic(ctx context.Context, o DoctorOptions, cfg config.Config) []Result {
	ep := o.Endpoints
	if ep.AnthropicBase == "" {
		ep.AnthropicBase = cfg.Anthropic.BaseURL
	}
	orch := cfg.Brain.Provider == brain.ProviderAnthropic
	r := CheckAnthropicKey(ctx, ep, cfg.Anthropic.APIKey)
	if orch {
		r.Detail += " (the orchestrator)"
	}
	out := []Result{r}
	if o.Probe && r.Status == OK {
		model := brain.DefaultAnthropicModel
		if orch && cfg.Brain.Model != "" {
			model = cfg.Brain.Model
		}
		out = append(out, ProbeAnthropic(ctx, ep, cfg.Anthropic.APIKey, model))
	}
	return out
}

// geminiKeyNeeded reports whether the configured providers use the Gemini
// key pool: the voice on Gemini AI Studio, or an enabled orchestrator on
// gemini. A key left in the env file by an earlier setup does not count.
func geminiKeyNeeded(cfg config.Config) bool {
	voice := cfg.Voice.Provider == "gemini" && cfg.Gemini.Backend != "vertex"
	brainOn := cfg.Brain.Enabled && cfg.Brain.Provider == brain.ProviderGemini
	return voice || brainOn
}

// checkGeminiKeys checks every key of the Gemini pool, and only when a
// configured provider needs one.
func checkGeminiKeys(ctx context.Context, ep Endpoints, cfg config.Config) []Result {
	keys := cfg.Gemini.APIKeys
	if !geminiKeyNeeded(cfg) {
		detail := "not needed by this config"
		if len(keys) == 0 {
			detail = "GEMINI_API_KEY not set (not needed by this config)"
		}
		return []Result{{Name: "gemini key", Status: Skip, Detail: detail}}
	}
	if len(keys) == 0 {
		return []Result{CheckGeminiKey(ctx, ep, "")}
	}
	var out []Result
	for i, k := range keys {
		r := CheckGeminiKey(ctx, ep, k)
		if len(keys) > 1 {
			r.Name = fmt.Sprintf("gemini key %d/%d", i+1, len(keys))
		}
		out = append(out, r)
	}
	return out
}

// checkOrchestrator reports whether brain.provider has what it needs (the
// daemon turns the orchestrator off silently otherwise).
func checkOrchestrator(cfg config.Config) Result {
	const name = "orchestrator"
	if !cfg.Brain.Enabled {
		return Result{Name: name, Status: Warn, Detail: "brain.enabled = false: the daemon answers with its own sentences only", Fix: "set brain.enabled = true"}
	}
	p := cfg.Brain.Provider
	missing := ""
	switch p {
	case brain.ProviderGemini:
		if len(cfg.Gemini.APIKeys) == 0 {
			missing = "GEMINI_API_KEY"
		}
	case brain.ProviderDeepSeek:
		if cfg.DeepSeek.APIKey == "" {
			missing = "DEEPSEEK_API_KEY"
		}
	case brain.ProviderAnthropic:
		if cfg.Anthropic.APIKey == "" {
			missing = "ANTHROPIC_API_KEY"
		}
	case brain.ProviderVertex:
		switch {
		case cfg.Gemini.Vertex.APIKey == "":
			missing = "VERTEX_API_KEY"
		case cfg.Gemini.Vertex.Project == "":
			missing = "VERTEX_PROJECT"
		}
	default:
		if c, ok := cfg.Brain.CompatProvider(p); ok && !c.Usable() {
			missing = c.APIKeyEnv
		}
	}
	if missing != "" {
		r := Result{Name: name, Status: Fail, Detail: fmt.Sprintf("brain.provider %s has no %s: the orchestrator would be off", p, missing), Fix: "set " + missing + " (sheepdog setup), or pick another brain.provider"}
		if cmd := KeysSetCommand(missing); cmd != "" {
			r.Command = cmd
			r.Person = true
			r.Fix = "run " + cmd + " (it saves " + missing + "), or pick another brain.provider"
		}
		return r
	}
	return Result{Name: name, Status: OK, Detail: fmt.Sprintf("starts on %s/%s", p, cfg.Brain.Model)}
}

// Failed reports whether any result is a failure.
func Failed(rs []Result) bool {
	for _, r := range rs {
		if r.Status == Fail {
			return true
		}
	}
	return false
}
