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
	// VoiceLive opens the Gemini Live socket once (checkVoiceLive).
	VoiceLive bool
	// SharedGateway asks sheepdog's shared gateway whether it answers. Off on the setup
	// page: nothing goes there before the person presses Continue.
	SharedGateway bool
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
	// Linger reads whether systemd user lingering is on for the current user
	// (SystemLinger). It is only called on Linux with the login service
	// installed; an error means "could not tell" and adds no result.
	Linger func(ctx context.Context) (on bool, user string, err error)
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
		if goos == "linux" && o.Linger != nil {
			if on, user, err := o.Linger(ctx); err == nil && !on {
				out = append(out, Result{
					Name:   "systemd linger",
					Status: Warn,
					Detail: "systemd lingering is off: the daemon stops when you log out",
					Fix:    "run: loginctl enable-linger " + user,
				})
			}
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
			if cfg.Brain.Provider == c.Name && cfg.Voice.Enabled {
				st = Fail
			}
			out = append(out, keyFix(Result{Name: c.Name + " key", Status: st, Detail: c.APIKeyEnv + " is not set"}, c.APIKeyEnv, consoleOf(c.Name, c.BaseURL)))
			continue
		}
		out = append(out, CheckCompat(ctx, o.Endpoints, Compat{Name: c.Name, BaseURL: c.BaseURL, APIKey: c.APIKey, KeyEnv: c.APIKeyEnv, NoKey: c.KeyOptional(), Model: ModelInUse(cfg, c)}, o.Probe)...)
	}
	out = append(out, checkOrchestrator(cfg))
	out = append(out, CheckOpenAIVoiceKey(ctx, o.Endpoints, cfg.Voice.OpenAI.APIKey))
	out = append(out, CheckVoice(cfg))
	out = append(out, CheckPort(ctx, o.PortClient, cfg.Web.Bind, cfg.Web.Port))
	out = append(out, CheckBind(cfg.Web, RemoteDevices(cfg.DataDir)))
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
	u := cfg.Assistants.GatewayURL
	shared := config.GatewayHost(u) == config.GatewayHost(config.DefaultGatewayURL)
	if u != "" && (o.SharedGateway || !shared) {
		out = append(out, CheckGateway(ctx, o.Endpoints, u, shared))
	}
	if o.ConfigPath != "" {
		out = append(out, CheckSecretFile("config file", o.ConfigPath))
	}
	if o.EnvPath != "" {
		out = append(out, CheckSecretFile("env file", o.EnvPath))
	}
	out = linkCauses(cfg, out)
	for i, r := range out {
		if r.Name == "voice" && r.Status == OK {
			out[i] = checkVoiceLive(ctx, o.Endpoints, cfg, r, o.VoiceLive)
		}
	}
	return out
}

// KeyFailures are the failed checks of a key the config uses that is not
// set: the voice, the orchestrator and the Gemini key they need. No API is
// called; doctor reports a rejected key.
func KeyFailures(cfg config.Config) []Result {
	rs := []Result{checkOrchestrator(cfg), CheckVoice(cfg)}
	if geminiKeyNeeded(cfg) && cfg.Gemini.APIKey == "" {
		rs = append([]Result{CheckGeminiKey(context.Background(), Endpoints{}, "")}, rs...) // no call without a key
	}
	var out []Result
	for _, r := range rs {
		if r.Status == Fail {
			out = append(out, r)
		}
	}
	return out
}

// linkCauses marks the checks that fail only because a key does, so the
// cause gets fixed: they say "fix <key> first", with the key's command.
// The voice check looks only at whether a key is set: with the Gemini
// key missing or rejected it fails too (a key that could not be checked,
// offline, explains nothing). The orchestrator is linked only to a
// missing key: the daemon keeps it on with a rejected one.
func linkCauses(cfg config.Config, out []Result) []Result {
	// badKey is the check named name when its key is missing or rejected.
	badKey := func(name string) (cause Result, missing, ok bool) {
		for _, r := range out {
			if r.Name == name {
				return r, r.Problem != KeyRejected, r.Status == Fail && r.keyBad
			}
		}
		return Result{}, false, false
	}
	link := func(r, cause Result) Result {
		r.CausedBy, r.Fix, r.Command, r.Person = cause.Name, "fix "+cause.Name+" first", cause.Command, cause.Person
		return r
	}
	for i, r := range out {
		switch {
		case r.Name == "voice" && r.Status != Skip && cfg.Voice.Provider == "gemini" && cfg.Gemini.Backend != "vertex":
			cause, _, ok := badKey("gemini key")
			if !ok {
				continue
			}
			if r.Status == OK {
				r.Status, r.Detail = Fail, "starts on gemini, but the Gemini key did not pass its check"
				if cfg.Voice.OpenAI.APIKey != "" {
					r.Status = Warn
					r.Detail += " (openai is set up and can be picked on the phone)"
				}
			}
			out[i] = link(r, cause)
		case r.Name == "orchestrator" && r.Status == Fail:
			if cause, missing, ok := badKey(cfg.Brain.Provider + " key"); ok && missing {
				out[i] = link(r, cause)
			}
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
// key: the voice on Gemini AI Studio, or an enabled orchestrator on
// gemini. A key left in the env file by an earlier setup does not count.
func geminiKeyNeeded(cfg config.Config) bool {
	voice := cfg.Voice.Enabled && cfg.Voice.Provider == "gemini" && cfg.Gemini.Backend != "vertex"
	// Without a voice the orchestrator is an extra: no key, no orchestrator.
	brainOn := cfg.Brain.Enabled && cfg.Brain.Provider == brain.ProviderGemini && (cfg.Voice.Enabled || cfg.Gemini.APIKey != "")
	return voice || brainOn
}

// checkGeminiKeys checks the Gemini key when a configured provider needs
// it, and says so when other keys are left from when several were used.
func checkGeminiKeys(ctx context.Context, ep Endpoints, cfg config.Config) []Result {
	key := cfg.Gemini.APIKey
	if !geminiKeyNeeded(cfg) {
		detail := "not needed by this config"
		if key == "" {
			detail = "GEMINI_API_KEY not set (not needed by this config)"
		}
		return []Result{{Name: "gemini key", Status: Skip, Detail: detail}}
	}
	out := []Result{CheckGeminiKey(ctx, ep, key)}
	if len(cfg.Gemini.OldKeys) > 0 {
		out = append(out, Result{Name: "extra gemini keys", Status: Warn, Detail: "sheepdog uses one Gemini key now: GEMINI_API_KEY, or else the first one it finds. Your other Gemini keys are not used any more",
			Fix: "save the key you want with sheepdog keys set gemini, then delete GEMINI_API_KEY_1 to _9 and gemini.api_keys where you set them"})
	}
	return out
}

// OrchestratorReady reports whether the daemon runs the orchestrator with cfg.
func OrchestratorReady(cfg config.Config) bool { return checkOrchestrator(cfg).Status == OK }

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
		if cfg.Gemini.APIKey == "" {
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
	if missing != "" && !cfg.Voice.Enabled {
		return Result{Name: name, Status: Skip, Detail: "off: no " + missing + " (you chose no voice for now)"}
	}
	if missing != "" {
		r := Result{Name: name, Status: Fail, Detail: fmt.Sprintf("brain.provider %s has no %s: the orchestrator would be off", p, missing), Fix: "set " + missing + " (sheepdog setup), or pick another brain.provider", Command: "sheepdog setup", Person: true}
		if cmd := KeysSetCommand(missing); cmd != "" {
			r.Command, r.Fix = cmd, "run "+cmd+" (it saves "+missing+"), or pick another brain.provider"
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
