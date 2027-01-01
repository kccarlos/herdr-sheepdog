package main

// `sheepdog init` and `sheepdog setup --terminal`: the setup page's
// Models step as terminal questions. The rules (what each choice means
// and what a save writes) are internal/onboard's, the same code the page
// calls; this file only asks the questions.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/app"
	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/service"
	"github.com/kccarlos/herdr-sheepdog/internal/style"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

// initPresets are the orchestrator presets init offers (tests point the
// local ones at a fake server).
var initPresets = onboard.Presets

func printInitUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog init [flags]")
	fprintln(w, "")
	fprintln(w, "Sets sheepdog up in the terminal, with the same choices as the setup page:")
	fprintln(w, "a starting point (No voice for now, Free trial, DeepSeek, Claude Sonnet 5.6 or")
	fprintln(w, "Custom),")
	fprintln(w, "the voice (Gemini Live on AI Studio or Vertex AI, or GPT-Live) with its model")
	fprintln(w, "and voice, and the orchestrator (a preset: Anthropic, Gemini, DeepSeek, Vertex")
	fprintln(w, "AI, OpenRouter, OpenAI, Ollama, LM Studio or any OpenAI-compatible URL) with")
	fprintln(w, "its model. Each key is checked with a live, free call before anything is")
	fprintln(w, "written; keys go to the env file and the choices to the env file and")
	fprintln(w, "config.toml (both 0600). Keys are typed without echo and never printed.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --config PATH          config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH        secret file (default .env next to the config file)")
	fprintln(w, "  --non-interactive      ask nothing: keys come from the environment (GEMINI_API_KEY,")
	fprintln(w, "                         ANTHROPIC_API_KEY, DEEPSEEK_API_KEY, OPENAI_API_KEY, VERTEX_API_KEY,")
	fprintln(w, "                         OPENROUTER_API_KEY, OPENAI_ORCH_API_KEY, --compat-key-env) or are kept")
	fprintln(w, "                         from the env file; without choices below: the free trial, or")
	fprintln(w, "                         no voice when nothing is chosen and there is no key yet")
	fprintln(w, "  --card ID              starting point: none (no voice, no key) | free | recommended | opus | custom")
	fprintln(w, "  --voice ID             gemini (AI Studio) | vertex | openai (GPT-Live)")
	fprintln(w, "  --voice-model ID       the voice's Live model (default: the configured one)")
	fprintln(w, "  --voice-name NAME      the voice (default: the configured one)")
	fprintln(w, "  --orchestrator ID      anthropic | gemini | deepseek | vertex | openrouter | openai |")
	fprintln(w, "                         ollama | lmstudio | other (compat is the same as other)")
	fprintln(w, "  --model ID             the orchestrator's model (default: the preset's)")
	fprintln(w, "  --vertex-project ID    Vertex AI: the Google Cloud project (or VERTEX_PROJECT)")
	fprintln(w, "  --vertex-location LOC  Vertex AI: the voice's location (default us-central1)")
	fprintln(w, "  --reuse-openai-key     OpenAI orchestrator: use the voice's OpenAI key")
	fprintln(w, "  --test-tools           also run the tool-calling test (a few tokens; may be billed)")
	fprintln(w, "  --compat-name NAME     other: provider name (default openrouter)")
	fprintln(w, "  --compat-base-url URL  other: API root (default https://openrouter.ai/api/v1)")
	fprintln(w, "  --compat-model ID      other: the model (same as --model)")
	fprintln(w, "  --compat-key-env VAR   other: the key's variable (default <NAME>_API_KEY)")
	fprintln(w, "  --skip-validate        do not call the APIs (offline setup)")
}

// initOptions are init's flags.
type initOptions struct {
	configPath, envPath string
	nonInteractive      bool
	card                string
	voice               string
	voiceModel          string
	voiceName           string
	orchestrator        string
	model               string
	compat              config.OpenAICompat
	vertexProject       string
	vertexLocation      string
	reuseOpenAIKey      bool
	testTools           bool
	skipValidate        bool
	fromSetup           bool // setup goes on: it starts the daemon and offers the service itself
}

// initKey is one key init asks for: its variable, what it is for, and
// how it is validated.
type initKey struct {
	env, label string
	optional   bool // a loopback compat server
	// saved is the key when it is on disk elsewhere: a numbered one or config.toml's.
	saved string
	check func(ctx context.Context, key string) onboard.Result
}

// runInit implements `sheepdog init`.
func runInit(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, code, ok := parseInitFlags(args, stderr)
	if !ok {
		return code
	}
	if !o.nonInteractive && noTerminal(stdin, "init", o.configPath, o.envPath, stderr) {
		return 1
	}
	p := newPrompter(stdin, stdout)
	p.ctx = ctx
	return runInitOptions(ctx, o, p, stdout, stderr)
}

// noTerminal reports, before anything is printed or asked, that stdin is
// /dev/null, a file or a pipe (an agent's shell, a script), so no one can
// answer. It names setup --non-interactive for init too: init's own resets
// a saved choice to the free trial, setup's keeps it. A reader that is
// not a file is a test's scripted answers.
func noTerminal(stdin io.Reader, cmd, configPath, envPath string, stderr io.Writer) bool {
	f, ok := stdin.(*os.File)
	if !ok || style.IsTerminal(f) {
		return false
	}
	instead := "sheepdog setup --non-interactive"
	if configPath != "" {
		instead += " --config " + shellArg(configPath)
	}
	if envPath != "" {
		instead += " --env-file " + shellArg(envPath)
	}
	fprintf(stderr, "sheepdog %s: no terminal to ask in: run this in your own terminal, or run %s (sheepdog agent-guide)\n", cmd, instead)
	return true
}

// shellArg is s as one shell word, quoted only when it needs it.
func shellArg(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("/._-", r)
	}) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// runInitWith is setup's init, with a prompter setup shares (one reader per
// stdin: a second one would lose what the first buffered).
func runInitWith(ctx context.Context, args []string, in *prompter, stdout, stderr io.Writer) int {
	o, code, ok := parseInitFlags(args, stderr)
	if !ok {
		return code
	}
	o.fromSetup = true
	return runInitOptions(ctx, o, in, stdout, stderr)
}

// parseInitFlags reads init's flags; when not ok, init ends with code.
func parseInitFlags(args []string, stderr io.Writer) (o initOptions, code int, ok bool) {
	fs := initFlagSet(&o)
	fs.SetOutput(stderr)
	fs.Usage = func() { printInitUsage(stderr) }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, 0, false
		}
		return o, 2, false
	}
	return o, 0, true
}

// initFlagSet is init's flags, bound to o. setup --non-interactive takes
// the model flags among them (initModelFlags).
func initFlagSet(o *initOptions) *flag.FlagSet {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.StringVar(&o.configPath, "config", "", "config file")
	fs.StringVar(&o.envPath, "env-file", "", "secret file")
	fs.BoolVar(&o.nonInteractive, "non-interactive", false, "ask nothing")
	fs.StringVar(&o.card, "card", "", "starting point")
	fs.StringVar(&o.voice, "voice", "", "gemini | vertex | openai")
	fs.StringVar(&o.voiceModel, "voice-model", "", "voice Live model")
	fs.StringVar(&o.voiceName, "voice-name", "", "voice name")
	fs.StringVar(&o.orchestrator, "orchestrator", "", "orchestrator preset")
	fs.StringVar(&o.model, "model", "", "orchestrator model")
	fs.StringVar(&o.vertexProject, "vertex-project", "", "Vertex AI project")
	fs.StringVar(&o.vertexLocation, "vertex-location", "", "Vertex AI location")
	fs.BoolVar(&o.reuseOpenAIKey, "reuse-openai-key", false, "reuse the voice's OpenAI key")
	fs.BoolVar(&o.testTools, "test-tools", false, "run the tool-calling test")
	fs.StringVar(&o.compat.Name, "compat-name", "", "compat provider name")
	fs.StringVar(&o.compat.BaseURL, "compat-base-url", "", "compat API root")
	fs.StringVar(&o.compat.Model, "compat-model", "", "compat model")
	fs.StringVar(&o.compat.APIKeyEnv, "compat-key-env", "", "compat key variable")
	fs.BoolVar(&o.skipValidate, "skip-validate", false, "do not call the APIs")
	return fs
}

// initModelFlags names init's flags that choose the models: all but the
// paths and --non-interactive, which setup has of its own.
func initModelFlags() []string {
	var names []string
	initFlagSet(&initOptions{}).VisitAll(func(f *flag.Flag) {
		if f.Name != "config" && f.Name != "env-file" && f.Name != "non-interactive" {
			names = append(names, f.Name)
		}
	})
	return names
}

func runInitOptions(ctx context.Context, o initOptions, in *prompter, stdout, stderr io.Writer) int {
	if o.configPath == "" {
		o.configPath = config.DefaultPath()
	}
	if o.envPath == "" {
		o.envPath = filepath.Join(filepath.Dir(o.configPath), ".env")
	}
	if o.model == "" {
		o.model = o.compat.Model
	}
	in.nonInteractive = o.nonInteractive
	if err := initRun(ctx, o, in, stdout); err != nil {
		fprintf(stderr, "sheepdog init: %v\n", err)
		return 1
	}
	if !o.nonInteractive && !o.fromSetup {
		offerService(ctx, o, in, stdout, stderr)
	}
	return 0
}

// offerService is init's last step: it offers `sheepdog service install`
// unless the service is installed already. Declining or failing is not
// a failure of init; the keys and the config are written by then. It reports
// whether an install failed.
func offerService(ctx context.Context, o initOptions, in *prompter, stdout, stderr io.Writer) (failed bool) {
	var extra []string
	if o.configPath != config.DefaultPath() {
		extra = append(extra, "--config", o.configPath)
	}
	if o.envPath != config.DefaultEnvPath() {
		extra = append(extra, "--env-file", o.envPath)
	}
	spec, err := serviceSpec(o.configPath, o.envPath, "")
	if err != nil {
		fprintf(stderr, "sheepdog init: not offering the login service: %v\n", err)
		return true
	}
	flags := pathFlags(o.configPath, o.envPath)
	later := "sheepdog stop" + flags + " && sheepdog service install" + flags
	m := service.Manager{Spec: spec, Run: serviceRunner, Out: stdout}
	if st, _ := m.Status(ctx); !strings.HasPrefix(st, "not installed") {
		if !serviceOurs(m, cfgDataDir(o.configPath)) {
			st = "for another config, so it is left alone: " + spec.UnitPath()
		}
		fprintln(stdout, "sheepdog init: the login service is already installed ("+st+")")
		return false
	}
	if !m.Available(ctx) {
		fprintln(stdout, "sheepdog init: start at login is not available in this login (no systemd user session).")
		return false
	}
	if info, ok := daemon.Running(cfgDataDir(o.configPath)); ok && info.Background {
		fprintln(stdout, "sheepdog init: Sheepdog is running in the background. To start it at login: "+later)
		return false
	}
	fprintln(stdout, "")
	fprintln(stdout, "Start at login (optional): this installs a background service (a launchd agent on macOS,")
	fprintln(stdout, "a systemd user unit on Linux) that runs sheepdog whenever you log in and restarts it if it")
	fprintln(stdout, "crashes. It does not need admin rights. Undo it any time with: sheepdog service uninstall")
	yes, err := in.yesNo("Install it now?", true)
	if err != nil || !yes {
		fprintln(stdout, "sheepdog init: skipped. To start at login later: "+later)
		return false
	}
	if code := runService(ctx, append([]string{"install"}, extra...), stdout, stderr); code != 0 {
		fprintln(stderr, "sheepdog init: start at login was not set up (see above)")
		return true
	}
	return false
}

// initFlow is one run of the questions.
type initFlow struct {
	ctx       context.Context
	o         initOptions
	in        *prompter
	out       io.Writer
	ep        onboard.Endpoints
	presets   []onboard.Preset
	existing  map[string]string // the env file as read
	cur       config.Config     // what the config says today
	noVoice   bool              // the voice is off, or nothing is chosen yet
	cardModel string            // the model the chosen card is about ("": any)
	keys      map[string]string // env variable -> a key to write
	have      map[string]string // env variable -> every key known this run (typed or saved)
	// ask is the model input being built.
	input onboard.ModelsInput
	// orchModel is the orchestrator model for the summary.
	preset onboard.Preset
}

// initRun is init's flow; it returns before writing anything when a key
// does not validate.
func initRun(ctx context.Context, o initOptions, in *prompter, out io.Writer) error {
	_, statErr := os.Stat(o.configPath)
	newConfig := errors.Is(statErr, os.ErrNotExist)
	if statErr != nil && !newConfig {
		return statErr
	}
	existing, err := onboard.ReadEnvFile(o.envPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", o.envPath, err)
	}
	// What the daemon would read today, also the keys and choices only in the
	// environment. When it cannot, nothing is written.
	seen, err := config.LoadSaved(o.configPath, existing)
	if err != nil {
		return fmt.Errorf("nothing was saved: %w", err)
	}
	// What the config says today (the herdr socket, an existing token).
	cur := config.Default()
	if !newConfig {
		if cur, err = config.Load(o.configPath); err != nil {
			return fmt.Errorf("nothing was saved: %w", err)
		}
	}
	// The env file overrides the config, as it does for the daemon.
	if p := existing["SHEEPDOG_BRAIN_PROVIDER"]; p != "" && p != cur.Brain.Provider {
		cur.Brain.Provider = p
		if !config.FileSetsBrainModel(o.configPath) {
			cur.Brain.Model = config.DefaultModelFor(p)
		}
	}
	cur.Brain.Model = onboard.OrDefault(existing["SHEEPDOG_BRAIN_MODEL"], cur.Brain.Model)
	cur.Voice.Enabled = seen.Voice.Enabled
	f := &initFlow{noVoice: !cur.Voice.Enabled || newInstall(ctx, seen, existing, o.configPath), ctx: ctx, o: o, in: in, out: out, ep: onboardEndpoints(), presets: initPresets(), existing: existing, cur: cur,
		keys: map[string]string{}, have: map[string]string{}}
	f.ep = onboard.AnthropicEndpoints(f.ep, cur)

	hr := onboard.CheckHerdr(cur.Herdr)
	_, tuiErr := exec.LookPath("herdr")
	if _, hcErr := exec.LookPath("hc"); hr.Status != onboard.OK && o.nonInteractive && (tuiErr == nil || hcErr == nil) { // installed, not running: setup and doctor check it again
		hr = onboard.Result{Name: "herdr", Status: onboard.Skip, Detail: "not running yet (sheepdog doctor checks it)"}
	}
	line := "sheepdog init: " + hr.Line()
	if noHerdr(cur) {
		line = "No herdr yet. You can go on, and " + onboard.HerdrInstall + " later."
	}
	fprintln(out, line)

	card, err := f.startingPoint()
	if err != nil {
		return err
	}
	f.cardModel = card.Model
	voice := card.Voice
	if voice != onboard.VoiceNone {
		if voice, err = f.voiceStep(card); err != nil {
			return err
		}
		if _, err := f.orchestratorStep(card, voice); err != nil {
			return err
		}
	}

	f.input.Voice = voice
	ch, msg := onboard.ResolveModels(cur, f.presets, f.input)
	if msg != "" {
		return errors.New(msg)
	}
	if ch.Compat != nil && !ch.IsPreset && o.compat.APIKeyEnv != "" {
		ch.Compat.APIKeyEnv = o.compat.APIKeyEnv
	}
	if voice != onboard.VoiceNone {
		fprintln(out, "")
		fprintln(out, "Summary: "+f.summary(ch))
	}

	set := map[string]string{}
	for k, v := range f.keys {
		if v != existing[k] {
			set[k] = v
		}
	}

	// The same save the setup page does.
	names, err := onboard.SaveModels(o.configPath, o.envPath, existing, ch, set)
	if err != nil {
		return err
	}
	if _, err := os.Stat(o.configPath); errors.Is(err, os.ErrNotExist) {
		if err := onboard.WriteConfig(o.configPath, brain.ProviderGemini, nil); err != nil {
			return err
		}
	}
	if _, err := config.Load(o.configPath); err != nil {
		return fmt.Errorf("the config %s does not load: %w", o.configPath, err)
	}
	switch {
	case newConfig:
		fprintf(out, "sheepdog init: wrote %s (0600)\n", o.configPath)
	case ch.Compat != nil || ch.VertexProject != "":
		fprintf(out, "sheepdog init: updated %s\n", o.configPath)
	default:
		fprintf(out, "sheepdog init: kept %s as it is\n", o.configPath)
	}
	fprintf(out, "sheepdog init: wrote %s (0600): %s\n", o.envPath, strings.Join(names, ", "))
	if !o.fromSetup {
		fprintf(out, "sheepdog init: next: sheepdog doctor%[1]s, then sheepdog start%[1]s, and open http://127.0.0.1:%[2]d/voice (sheepdog open%[1]s)\n", pathFlags(o.configPath, o.envPath), cur.Web.Port)
	}
	if voice == onboard.VoiceNone {
		if !f.noVoice {
			fprintln(out, "sheepdog init: this turns the voice off. The keys and models you saved stay.")
		}
		if line, on := orchestratorNow(seen); on || !f.noVoice {
			fprintln(out, "sheepdog init: "+line)
		}
		fprintln(out, "sheepdog init: to add a voice later, run sheepdog setup again.")
	}
	if f.preset.ID == brain.ProviderGemini {
		fprintln(out, "sheepdog init: "+onboard.TrialLine+": run sheepdog setup again.")
	}
	return nil
}

// newInstall is onboard.NewInstall for a command, which cannot see the keys a
// running daemon has from the shell that started it: with a voice or an
// orchestrator there, or no answer, it is no new install.
func newInstall(ctx context.Context, cfg config.Config, saved map[string]string, configPath string) bool {
	if !onboard.NewInstall(cfg, saved, configPath) {
		return false
	}
	info, _, running := (&lifecycle{cfg: cfg}).running(ctx)
	if !running {
		return true
	}
	var st web.StateResponse
	err := getJSON(ctx, info.URL, "/api/state", &st)
	return err == nil && st.Brain == nil && (st.Voice.Mode == app.VoiceOff || st.Voice.SetupNeeded)
}

// orchestratorNow says, for someone without a voice, whether the orchestrator
// is on with cfg, and who then reads the agents' text.
func orchestratorNow(cfg config.Config) (line string, on bool) {
	if !onboard.OrchestratorReady(cfg) {
		return "The orchestrator is off: it has no key here.", false
	}
	id, _ := onboard.PresetOf(initPresets(), cfg, cfg.Brain.Provider)
	name := cfg.Brain.Provider
	if p, ok := onboard.PresetByID(initPresets(), id); ok && id != onboard.PresetOther {
		name = p.Label
	}
	return "The orchestrator is on: what you type and what your agents write goes to " + name + ".", true
}

// noHerdr reports whether this computer has no herdr at all: none is installed
// and none answers.
func noHerdr(cfg config.Config) bool {
	for _, name := range []string{"herdr", "hc"} {
		if _, err := exec.LookPath(name); err == nil {
			return false
		}
	}
	return !onboard.Detect(cfg, setupEnvironmentProbe(), setupPanel).HerdrApp && onboard.CheckHerdr(cfg.Herdr).Status != onboard.OK
}

// savedVoice is the voice card the saved setup uses: none when the voice is
// off or nothing is chosen yet.
func (f *initFlow) savedVoice() string {
	if f.noVoice {
		return onboard.VoiceNone
	}
	provider := onboard.OrDefault(f.existing["SHEEPDOG_VOICE_PROVIDER"], onboard.OrDefault(f.cur.Voice.Provider, onboard.VoiceGemini))
	backend := onboard.OrDefault(f.existing["SHEEPDOG_GEMINI_BACKEND"], f.cur.Gemini.Backend)
	switch {
	case provider == onboard.VoiceOpenAI:
		return onboard.VoiceOpenAI
	case backend == onboard.VoiceVertex:
		return onboard.VoiceVertex
	}
	return onboard.VoiceGemini
}

// savedOrch is the orchestrator preset the saved setup uses.
func (f *initFlow) savedOrch() string {
	id, _ := onboard.PresetOf(f.presets, f.cur, onboard.OrDefault(f.existing["SHEEPDOG_BRAIN_PROVIDER"], f.cur.Brain.Provider))
	return id
}

func (f *initFlow) hasPreset(id string) bool {
	_, ok := onboard.PresetByID(f.presets, id)
	return ok
}

// startingPoint asks for the card. With --card it is that card;
// with --voice or --orchestrator it is Custom; non-interactive with no
// choice at all it is the free trial, or no voice where savedVoice says so;
// otherwise the default is the setup page's: the card that matches the
// saved setup, which on a new install is no voice.
func (f *initFlow) startingPoint() (onboard.StartCard, error) {
	cards := onboard.StartCards()
	if f.o.card != "" {
		c, ok := onboard.CardByID(f.o.card)
		if !ok {
			return c, fmt.Errorf("--card %q: want none, free, recommended, opus or custom", f.o.card)
		}
		if c.Orch != "" && !f.hasPreset(c.Orch) {
			return c, fmt.Errorf("--card %s needs the %s preset", c.ID, c.Orch)
		}
		return f.announce(c), nil
	}
	if f.o.voice != "" || f.o.orchestrator != "" {
		c, _ := onboard.CardByID(onboard.CardCustom)
		return c, nil
	}
	if f.in.nonInteractive {
		c, _ := onboard.CardByID(onboard.CardFree)
		if f.savedVoice() == onboard.VoiceNone {
			c, _ = onboard.CardByID(onboard.CardNone)
		}
		return f.announce(c), nil
	}
	init := onboard.InitialChoice(f.savedVoice(), f.savedOrch(), f.cur.Brain.Model)
	ids, labels := make([]string, len(cards)), make([]string, len(cards))
	for i, c := range cards {
		ids[i], labels[i] = c.ID, c.Label+": "+c.Note
		if c.Need != "" {
			labels[i] += " " + c.Need
		}
	}
	fprintln(f.out, onboard.Start().DataNote+" Compare: "+onboard.Start().CompareURL)
	id, err := f.in.chooseDef("Starting point", ids, labels, init.Card)
	if err != nil {
		return onboard.StartCard{}, err
	}
	c, _ := onboard.CardByID(id)
	return f.announce(c), nil
}

// announce says what a card picks (Custom picks nothing).
func (f *initFlow) announce(c onboard.StartCard) onboard.StartCard {
	if c.Voice == onboard.VoiceNone {
		fprintf(f.out, "Starting point: %s. %s\n", c.Label, c.Short)
	} else if c.Voice != "" {
		p, _ := onboard.PresetByID(f.presets, c.Orch)
		fprintf(f.out, "Starting point: %s (voice: %s, orchestrator: %s)\n", c.Label, voiceLabel(c.Voice), p.Label)
		f.sayUse(c.Voice, c.Orch)
	}
	return c
}

// sayUse is the page's line about what the companies may do with your words.
func (f *initFlow) sayUse(voice, orch string) {
	if use := onboard.DataUse(voice, orch); use != "" {
		fprintln(f.out, use)
	}
}

// summary is the page's summary line for the resolved choice.
func (f *initFlow) summary(ch onboard.ModelsChoice) string {
	gp, op := onboard.VoicePicks(f.cur)
	vm := gp.Model
	if ch.Voice == onboard.VoiceOpenAI {
		vm = op.Model
	}
	if ch.VoiceSel.Model != "" {
		vm = ch.VoiceSel.Model
	}
	om := ch.Model
	if om == "" {
		om = f.preset.DefaultModel
	}
	p := f.preset
	return onboard.Summary(onboard.SummaryInput{Voice: ch.Voice, VoiceModel: vm, Preset: &p, OrchModel: om, OtherName: f.input.Compat.Name})
}
