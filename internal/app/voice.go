package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/inject"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/fakevoice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/gemini"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/gptlive"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
	"github.com/kccarlos/herdr-sheepdog/prompts"
)

// VoiceIssue says why the voice is not connected ("" when nothing is
// wrong).
func (a *App) VoiceIssue() string {
	a.issueMu.Lock()
	defer a.issueMu.Unlock()
	return a.voiceIssue
}

func (a *App) setVoiceIssue(s string) {
	a.issueMu.Lock()
	a.voiceIssue = s
	a.issueMu.Unlock()
}

// noteVoice keeps the issue of a voice that cannot reconnect until it is
// connected again; startVoice does so for the first connect.
func (a *App) noteVoice(ev voice.Event) {
	if st, ok := ev.(voice.EventStatus); ok && st.Status == voice.StatusConnected {
		a.setVoiceIssue("")
	}
	if e, ok := ev.(voice.EventError); ok && e.Err != nil && a.voiceSwitch != nil && a.voiceSwitch.Status() == voice.StatusReconnecting {
		issue := voiceIssueText(a.VoiceProvider(), e.Err, 0, a.cfg.Gemini.OldKeysNote())
		a.setVoiceIssue(strings.TrimSuffix(issue, " in 0s.") + ".") // the session does not say when it tries again
	}
}

// initialVoiceProvider is the provider the voice starts on before the
// state file is consulted: the --voice flag when it names one, else
// voice.provider.
func initialVoiceProvider(cfg config.Config, opts Options) string {
	if opts.Voice == VoiceGemini || opts.Voice == VoiceOpenAI || opts.Voice == VoiceFake {
		return opts.Voice
	}
	return cfg.Voice.Provider
}

// voiceProviders lists both voice providers for the switcher, the one
// without a key unavailable with the reason.
func (a *App) voiceProviders(gcfg gemini.Config, handler voice.ToolHandler) []voice.Provider {
	if a.opts.Voice == VoiceFake {
		return []voice.Provider{{
			ProviderInfo: voice.ProviderInfo{ID: VoiceFake, Label: "Fake voice", Model: "none", Available: true},
			New:          func(string) (voice.Session, error) { return fakevoice.New(), nil },
		}}
	}
	cfg := a.cfg
	_, _, missing := GeminiLive(cfg.Gemini)
	g := voice.Provider{ProviderInfo: voice.ProviderInfo{ID: VoiceGemini, Label: geminiLabel(gcfg.Vertex), Model: gcfg.Model, Available: missing == "",
		DefaultModel: gemini.DefaultModel, Builtin: gemini.AIStudioModels, ModelsSource: "builtin", MemoryKey: "gemini"}}
	if gcfg.Vertex != nil {
		// Vertex refuses model listing with an API key: a fixed list.
		g.DefaultModel, g.Builtin, g.ModelsSource, g.MemoryKey = gemini.VertexDefaultModel, gemini.VertexModels, "fixed", "vertex"
	}
	if g.Model == "" {
		g.Model = g.DefaultModel
	}
	if g.Available {
		g.New = func(model string) (voice.Session, error) {
			c := gcfg
			c.Model = model
			return gemini.New(c, a.log)
		}
		g.Check = func(ctx context.Context, model string) error {
			return scrubKeys(gemini.SpeakCheck(ctx, gcfg, model), gcfg.APIKey)
		}
	} else {
		g.Reason = "no " + missing
	}
	oc := cfg.Voice.OpenAI
	o := voice.Provider{ProviderInfo: voice.ProviderInfo{ID: VoiceOpenAI, Label: "GPT-Live", Model: oc.Model, Available: oc.APIKey != "", Billing: voice.BillingPerMinute,
		DefaultModel: gptlive.DefaultModel, Builtin: []string{gptlive.DefaultModel}, ModelsSource: "builtin", MemoryKey: "openai"}}
	if o.Available {
		router := &inject.Router{}
		name, aliases, names, pl := cfg.Voice.Name, gcfg.Aliases, gcfg.Names, a.prompts
		language := gcfg.Language
		if language == nil {
			language = func() string { return "" }
		}
		ocfg := gptlive.Config{
			APIKey: oc.APIKey, Model: oc.Model, Voice: oc.Voice,
			IdleClose: time.Duration(oc.IdleCloseS) * time.Second,
			Handler:   handler,
			Classify:  router.Route,
			Context:   a.voiceCtx,
			// The spoken names are key terms of the heard check.
			Names: names,
			Instructions: func() (string, error) {
				list := aliases
				if names != nil {
					if n := names(); len(n) > 0 {
						list = n
					}
				}
				text, _ := pl.Render(prompts.AssistantGPTLive, prompts.AssistantVars(name, list))
				return prompts.WithLanguage(text, language()), nil
			},
		}
		o.New = func(model string) (voice.Session, error) {
			c := ocfg
			c.Model = model
			return gptlive.New(c, a.log)
		}
		o.Check = func(ctx context.Context, model string) error {
			return scrubKeys(gptlive.SpeakCheck(ctx, ocfg, model), ocfg.APIKey)
		}
	} else {
		o.Reason = "no OPENAI_API_KEY"
	}
	return []voice.Provider{g, o}
}

// fetchVoiceModels is web.Deps.VoiceModels: the Live models Google AI
// Studio (onboard.ListLiveModels) or OpenAI (ListGPTLiveModels) lists for
// the running config's key. Vertex AI is never fetched (its listing
// refuses an API key; the web layer asks only "builtin" providers).
// nil without SetupOptions: only `sheepdog serve` names the endpoints
// (tests point them at fakes), so a daemon built without them never
// calls out.
func (a *App) fetchVoiceModels(opts Options) web.VoiceModelFetcher {
	if opts.Setup == nil {
		return nil
	}
	ep := opts.Setup.Endpoints
	cfg := a.cfg
	return func(ctx context.Context, id string) ([]string, error) {
		var ids []string
		var res onboard.Result
		switch id {
		case VoiceGemini:
			ids, res = onboard.ListLiveModels(ctx, ep, cfg.Gemini.APIKey)
		case VoiceOpenAI:
			ids, res = onboard.ListGPTLiveModels(ctx, ep, cfg.Voice.OpenAI.APIKey)
		default:
			return nil, fmt.Errorf("no model list for %s", id)
		}
		if res.Status != onboard.OK {
			return nil, errors.New(res.Detail)
		}
		return ids, nil
	}
}

// setupVoiceCheck is web.SetupDeps.VoiceCheck: a speak check of model on
// AI Studio (gcfg's prompt and voice) or GPT-Live with key, the key
// the setup page is about to save.
func (a *App) setupVoiceCheck(gcfg gemini.Config) func(ctx context.Context, v, key, model string) error {
	return func(ctx context.Context, v, key, model string) error {
		if v == VoiceOpenAI {
			oc := a.cfg.Voice.OpenAI
			return scrubKeys(gptlive.SpeakCheck(ctx, gptlive.Config{APIKey: key, Voice: oc.Voice}, model), key)
		}
		c := gcfg
		c.APIKey, c.Vertex = key, nil
		return scrubKeys(gemini.SpeakCheck(ctx, c, model), key)
	}
}

// scrubKeys is err with every key in its text replaced, so a check's
// error can be shown and logged.
func scrubKeys(err error, keys ...string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, k := range keys {
		if k != "" {
			msg = strings.ReplaceAll(msg, k, "…")
		}
	}
	if msg == err.Error() {
		return err
	}
	return errors.New(msg)
}

// restoreVoiceProvider applies what was picked at runtime in an earlier
// run (PUT /api/voice/provider) over the configuration: each provider's
// model from the state file's session.voice_models, by its backend key
// (so a Vertex pick never applies on AI Studio), then the provider from
// session.voice_provider, unless --voice named a provider for this run
// (the models still apply). Stored models are not checked: one that no
// longer works fails the connect, and the user picks another. A provider
// that is unavailable now (its key is gone) is logged as
// daemon.voice_provider_error and the configured one kept. Called from
// Run before the voice starts.
func (a *App) restoreVoiceProvider() {
	if a.voiceSwitch == nil {
		return
	}
	ss := a.store.Snapshot().Session
	for _, p := range a.voiceSwitch.Providers() {
		if m := ss.VoiceModels[p.MemoryKey]; p.MemoryKey != "" && m != "" {
			if err := a.voiceSwitch.RememberModel(p.ID, m); err != nil {
				a.log.Log("daemon", "daemon.voice_provider_error", "", map[string]any{"provider": p.ID, "model": m, "error": err.Error()})
			}
		}
	}
	id := ss.VoiceProvider
	if id == "" || a.opts.Voice != VoiceOn {
		return
	}
	if err := a.voiceSwitch.SetProvider(id, "state"); err != nil {
		a.log.Log("daemon", "daemon.voice_provider_error", "", map[string]any{"provider": id, "error": err.Error()})
	}
}

// clearOverrides forgets the runtime picks a setup save replaces: the
// voice provider, the orchestrator, and the voice model of voiceBackend
// (the other backends keep theirs).
func clearOverrides(store *state.Store, voiceBackend string) error {
	return store.UpdateSession(func(s *state.Session) {
		s.VoiceProvider, s.BrainProvider, s.BrainModel = "", "", ""
		delete(s.VoiceModels, voiceBackend)
	})
}

// RecycleVoice forces the voice session to reconnect with its resumption
// handle (a Gemini resume), reporting whether the provider supports it.
// For the bench and debugging; the daemon never calls it on its own.
func (a *App) RecycleVoice(reason string) bool {
	if a.voiceSwitch == nil {
		return false
	}
	return a.voiceSwitch.Recycle(reason)
}

// VoiceProvider reports the voice provider ("off" without a voice).
func (a *App) VoiceProvider() string {
	if a.voiceSwitch == nil {
		return VoiceOff
	}
	return a.voiceSwitch.Provider()
}

// Voice start backoff: the first retry after voiceRetryMin, doubling up
// to voiceRetryMax. Variables so tests can shorten them.
var (
	voiceRetryMin = 5 * time.Second
	voiceRetryMax = 5 * time.Minute
)

// startVoice starts the voice session, retrying a failed connect with a
// backoff until it succeeds or ctx ends. With no credentials for the
// provider it does not retry: the daemon is in setup mode until
// `sheepdog setup` saves a key (and restarts it). Every failure is
// logged (daemon.voice_error) and reported to the pages as a closed
// status with the reason, and an account problem (a rejected key, a
// used-up quota) as the voice's account alert.
func (a *App) startVoice(ctx context.Context) {
	wait := voiceRetryMin
	var changed <-chan struct{}
	if a.voiceSwitch != nil {
		changed = a.voiceSwitch.Changed()
	}
	for attempt := 1; ; attempt++ {
		// A change made before this attempt is covered by it.
		select {
		case <-changed:
		default:
		}
		err := a.voice.Start(ctx)
		if err == nil {
			a.setVoiceIssue("")
			if attempt > 1 {
				a.log.Log("daemon", "daemon.voice_recovered", "", map[string]any{"attempts": attempt})
			}
			return
		}
		if ctx.Err() != nil {
			return
		}
		provider := a.VoiceProvider()
		if errors.Is(err, voice.ErrUnavailableProvider) {
			issue := SetupIssue(provider)
			a.setVoiceIssue(issue)
			a.log.Log("daemon", "daemon.setup_mode", "", map[string]any{"voice_provider": provider, "reason": issue})
			a.voiceSwitch.Report(voice.EventStatus{Status: voice.StatusClosed, Reason: "setup_needed"})
			return
		}
		issue := voiceIssueText(provider, err, wait, a.cfg.Gemini.OldKeysNote())
		a.setVoiceIssue(issue)
		a.log.Log("daemon", "daemon.voice_error", "", map[string]any{"error": err.Error(), "attempt": attempt, "retry_in_s": int(wait.Seconds())})
		a.voiceSwitch.Report(voice.EventError{Err: err})
		a.voiceSwitch.Report(voice.EventStatus{Status: voice.StatusClosed, Reason: issue})
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-changed:
			// A new provider or model was picked (PUT
			// /api/voice/provider): try it now, not after the backoff.
			wait = voiceRetryMin
			continue
		}
		wait *= 2
		if wait > voiceRetryMax {
			wait = voiceRetryMax
		}
	}
}

// SetupIssue is the voice issue of setup mode: the provider has no key.
func SetupIssue(provider string) string {
	if provider == VoiceOpenAI {
		return "Setup needed: the GPT-Live voice has no OpenAI key yet. Run `sheepdog setup`."
	}
	return "Setup needed: no Gemini API key yet. Run `sheepdog setup`."
}

// voiceIssueText words a failed voice connect for a screen: the account
// problem when it is one, else the error, and when the next try is.
// geminiNote is config.Gemini.OldKeysNote.
func voiceIssueText(provider string, err error, wait time.Duration, geminiNote string) string {
	retry := fmt.Sprintf(" Retrying in %s.", wait.Round(time.Second))
	svc := provider
	if svc == VoiceOpenAI {
		svc = "openai"
	}
	if p := brain.AccountProblemOfErr(err); p != brain.ProblemNone {
		al := brain.NewVoiceAlert(svc, p, geminiNote)
		return al.Message + " Fix: " + al.Fix + "." + retry
	}
	// The raw dial error (an address and a socket call) is in the event log.
	if ne := net.Error(nil); errors.As(err, &ne) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		who := "Google"
		if provider == VoiceOpenAI {
			who = "OpenAI"
		}
		return "The voice cannot connect: " + who + " did not answer. Check this computer's network." + retry
	}
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	if !errors.Is(err, gemini.ErrRateLimited) {
		geminiNote = "" // not about the key
	}
	return "The voice cannot connect (" + msg + ")" + geminiNote + "." + retry
}
