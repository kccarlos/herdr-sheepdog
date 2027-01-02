package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/awake"
	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/ctxcap"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/inject"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
	"github.com/kccarlos/herdr-sheepdog/internal/pair"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/presence"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/gemini"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
	"github.com/kccarlos/herdr-sheepdog/prompts"
)

func (a *App) wire() error {
	cfg, opts := a.cfg, a.opts
	a.prompts = prompts.NewLoader(cfg.Prompts.Dir, a.log)
	store, err := state.Open(cfg.State.Path, state.Options{Aliases: cfg.Aliases, Warn: opts.Stderr, FullFsync: cfg.State.FullFsync})
	if err != nil {
		return err
	}
	a.store = store

	var inner supervisor.Herdr
	if opts.Herdr == HerdrSocket {
		a.backend, a.term = a.newBackend(cfg)
		inner = a.backend
		a.wref = &watcherRef{}
	}
	a.herdr = inject.NewHerdr(inner, a.log)
	a.wireMarks(cfg, opts.Stderr)
	a.wireMutes(cfg)
	a.wireRows(cfg)

	// The supervisor is built before the voice session (its Handler is the
	// session's tool handler); the pusher is filled in below. The querier
	// (WP4) is detected and built in Run, after daemon.start is logged, so
	// cli.detected never races ahead of it; a nil *lazyQuerier still
	// satisfies supervisor.Querier so the orchestrator's run_cli can route to it
	// once ready.
	pusher := &lazyPusher{}
	lazyQ := &lazyQuerier{}
	var querier supervisor.Querier // nil (not lazyQ) when --cli=off, so run_cli is unavailable entirely
	switch {
	case opts.Querier != nil:
		querier = opts.Querier
	case opts.CLI == CLIOn:
		querier = lazyQ
		a.queryLazy = lazyQ
	}
	switch {
	case opts.Brain == BrainOff:
		a.brainOff = "--brain=off"
	case opts.Brain == BrainFake:
		// An explicit dev flag, like --herdr=mock: brain.enabled is not
		// consulted.
		bcfg := BrainConfig(cfg)
		bcfg.Prompts = a.prompts
		// So no brain.step claims a real provider or model (unless the
		// state file's brain_provider / brain_model say so).
		bcfg.Provider, bcfg.Model = FakeBrainProvider, FakeBrainModel
		model, model2 := braintest.Reflex(), braintest.Reflex()
		model2.Models = braintest.Catalog2()
		if v := os.Getenv("SHEEPDOG_FAKE_BRAIN_DELAY_MS"); v != "" {
			// A dev knob for watching turns overlap (docs/config.md [brain]):
			// every fake model call takes this long.
			ms, err := strconv.Atoi(v)
			if err != nil || ms < 0 {
				return fmt.Errorf("app: SHEEPDOG_FAKE_BRAIN_DELAY_MS=%q: want a non-negative integer", v)
			}
			model.Delay, model2.Delay = time.Duration(ms)*time.Millisecond, time.Duration(ms)*time.Millisecond
		}
		b, err := brain.New(bcfg, model, a.log)
		if err != nil {
			return fmt.Errorf("app: brain: %w", err)
		}
		if err := b.AddProvider(FakeBrainProvider2, model2); err != nil {
			return fmt.Errorf("app: brain: %w", err)
		}
		a.brain = b
		a.brainProviders = []web.ProviderInfo{{ID: FakeBrainProvider, Label: "Fake", Available: true}, {ID: FakeBrainProvider2, Label: "Fake 2", Available: true}}
	case !cfg.Brain.Enabled:
		a.brainOff = "brain.enabled=false"
	case cfg.Brain.Provider == brain.ProviderGemini && cfg.Gemini.APIKey == "":
		a.brainOff, a.brainOffKey = "no Gemini key", "GEMINI_API_KEY"
	case cfg.Brain.Provider == brain.ProviderDeepSeek && cfg.DeepSeek.APIKey == "":
		a.brainOff, a.brainOffKey = "no DEEPSEEK_API_KEY", "DEEPSEEK_API_KEY"
	case cfg.Brain.Provider == brain.ProviderAnthropic && cfg.Anthropic.APIKey == "":
		a.brainOff, a.brainOffKey = "no ANTHROPIC_API_KEY", "ANTHROPIC_API_KEY"
	case cfg.Brain.Provider == brain.ProviderVertex && VertexBrainMissing(cfg.Gemini.Vertex) != "":
		a.brainOffKey = VertexBrainMissing(cfg.Gemini.Vertex)
		a.brainOff = "no " + a.brainOffKey
	case compatMissing(cfg, cfg.Brain.Provider) != "":
		a.brainOffKey = compatMissing(cfg, cfg.Brain.Provider)
		a.brainOff = "no " + a.brainOffKey
	default:
		b, err := buildBrain(cfg, a.prompts, a.log)
		if err != nil {
			return err
		}
		a.brain = b
		a.brainProviders = BrainProviders(cfg)
	}
	a.push, a.pushErr = push.New(push.Config{
		Mode: cfg.Push.EffectiveMode(), RelayURL: cfg.Push.Relay.URL,
		KeyPath: cfg.Push.APNs.KeyPath, KeyID: cfg.Push.APNs.KeyID, TeamID: cfg.Push.APNs.TeamID, Topic: cfg.Push.APNs.Topic,
		DataDir: cfg.DataDir, ComputerID: pushComputerID(cfg.DataDir),
	}, a.log)
	var notifier supervisor.Notifier
	if a.push != nil {
		notifier = a.push
	}
	var factoryHC *hc.Client
	if opts.Herdr == HerdrSocket {
		factoryHC = hc.NewClient(cfg.Herdr.HCSocketPath())
	}
	a.factory = factory.New(factory.Paths{DataDir: cfg.DataDir}, factoryHC)
	a.factory.Log = a.log
	// A run's `sheepdog factory …` must reach this daemon, whatever config it was started with.
	a.factory.RunEnv = map[string]string{"SHEEPDOG_WEB_PORT": strconv.Itoa(cfg.Web.Port)}
	if exe, err := os.Executable(); err == nil {
		a.factory.Bin = exe
	}
	sup, err := supervisor.New(store, a.herdr, querier, pusher, a.log, supervisor.Config{
		Redactor:         redact.ForConfig(cfg),
		PendingTTL:       time.Duration(cfg.PendingTTLS) * time.Second,
		DataDir:          cfg.DataDir,
		Chattiness:       cfg.Supervisor.Chattiness,
		RecentWindow:     time.Duration(cfg.Supervisor.RecentMinutes) * time.Minute,
		PromiseTTL:       time.Duration(cfg.Supervisor.PromiseTTLS) * time.Second,
		CancelWindow:     time.Duration(cfg.Supervisor.CancelWindowS) * time.Second,
		RepromptPoll:     time.Duration(cfg.Supervisor.RepromptPollS) * time.Second,
		Debounce:         time.Duration(cfg.DebounceMS) * time.Millisecond,
		SnapshotInterval: time.Duration(cfg.SnapshotIntervalS) * time.Second,
		AnnounceWait:     time.Duration(cfg.Brain.AnnounceWaitS) * time.Second,
		ReplyWait:        replyWait(cfg, opts),
		RepeatWindow:     time.Duration(cfg.Supervisor.RepeatWindowS) * time.Second,
		AuthoriseWindow:  time.Duration(cfg.Supervisor.AuthoriseWindowS) * time.Second,
		ProjectRoots:     cfg.Supervisor.ProjectRoots,
		OpenFolder:       openFolder(a.herdrBackend),
		ProtectedDirs:    ownDir(),
		OwnPane:          os.Getenv("HERDR_PANE_ID"),

		InvestigateMax:        time.Duration(cfg.Brain.InvestigateMaxS) * time.Second,
		InvestigateSessionTTL: time.Duration(cfg.Brain.InvestigateSessionTTLS) * time.Second,
		Brain:                 a.brain,
		BrainOffReason:        a.brainOff,
		Notifier:              notifier,
		Marker:                a.marker,
		Mutes:                 a.mutes,
		Rows:                  a.rows,
		Factory:               a.factory,
	})
	if err != nil {
		if a.brain != nil {
			_ = a.brain.Close()
		}
		return err
	}
	a.sup = sup
	a.wireProjects()
	muted := sup.PaneMuted
	a.mutedLog.muted.Store(&muted)

	// The voice context log (the /debug Context tab): every voice session
	// records what the daemon sent its model; context.step tells the tab.
	a.voiceCtx = ctxcap.NewVoiceLog(func(t ctxcap.VoiceTurn, updated bool) {
		a.log.Log("voice", "context.step", "", map[string]any{"pane": "voice", "turn": t.Turn, "kind": t.Kind, "session": t.Session, "updated": updated})
	})
	liveKey, vertex, _ := GeminiLive(cfg.Gemini)
	gcfg := gemini.Config{
		Context: a.voiceCtx,
		APIKey:  liveKey,
		Vertex:  vertex,
		Model:   cfg.Gemini.Model,
		Voice:   cfg.Gemini.Voice,
		Aliases: a.aliases(),
		// The running agents' spoken names, read at every (re)connect
		// (dev/reference/roles.md "Agent names").
		Names: sup.SpokenNames,
		// Every briefing about an agent names it by its spoken name and
		// says its state as of delivery (information, prompt v5).
		AgentNow: sup.AgentNow,
		// Every spoken announcement says whether a decision is open
		// as it reaches the model (information).
		DecisionsNow: sup.DecisionsNow,
		// The user's language setting (PUT /api/settings), read at
		// every (re)connect; a change mid-session goes as silent context.
		Language: sup.LanguageLine,
		Name:     cfg.Voice.Name,
		Handler:  sup.Handler(),
		Prompts:  a.prompts,

		StallAfter:       time.Duration(cfg.Gemini.StallAfterS) * time.Second,
		StartSensitivity: cfg.Gemini.StartSensitivity,
		EndSensitivity:   cfg.Gemini.EndSensitivity,
		BriefingChannel:  cfg.Gemini.BriefingChannel,
	}
	if _, err := gemini.SystemPrompt(gcfg); err != nil {
		return err
	}
	if opts.Voice != VoiceOff {
		sw, err := voice.NewSwitcher(a.voiceProviders(gcfg, sup.Handler()), initialVoiceProvider(cfg, opts), a.log)
		if err != nil {
			return fmt.Errorf("app: voice: %w", err)
		}
		sw.SetContextLog(a.voiceCtx)
		sw.SetOpenCheck(sup.OpenCheck) // unheard pushes and session refresh ask the supervisor
		a.voice = sw
		a.voiceSwitch = sw
		pusher.set(sw)
		sup.SetVoiceConnected(false) // the session's status events maintain it
	} else {
		// No voice model: pushes are logged as skipped so the blocked chain
		// stays visible, and the session counts as connected so the
		// supervisor produces them at all.
		// The text router stands in for the voice model: its session in
		// the voice context log shows what it relayed and what would have
		// been pushed.
		a.routerCtx = a.voiceCtx.Session("text-router", "")
		a.routerCtx.EpochOnFirstUse("text router (--voice=off)", "No voice model is running: the /debug text router stands in for it. Nothing here reaches a model; it shows what the router relayed and what a voice model would have been pushed.")
		skipped := inject.SkippedPusher{Log: a.log, Context: a.routerCtx, Shown: sup.PushShown}
		if opts.HeardEcho {
			skipped.Heard = func(text string, u voice.Urgency) { heardEcho(sup, voice.EventPush{Text: text, Urgency: u}, text) }
		}
		pusher.set(skipped)
		sup.SetVoiceConnected(true)
	}

	injector := inject.NewInjector(store, a.herdr, sup, a.log, nil)
	computer := identity.Computer{Name: identity.Name(cfg.Computer.Name)}
	if id, err := identity.DaemonID(cfg.DataDir); err != nil {
		a.log.Log("daemon", "daemon.identity_error", "", map[string]any{"error": err.Error()})
	} else {
		computer.ID = id
	}
	deps := web.Deps{
		Log:           a.elog,
		Logger:        a.log,
		Store:         store,
		Supervisor:    sup,
		Injector:      injector,
		Router:        &inject.Router{},
		Version:       opts.Version,
		Update:        opts.Update,
		InstallUpdate: opts.InstallUpdate,
		Panel:         opts.Panel,
		HerdrMode:     opts.Herdr,
		VoiceMode:     opts.Voice,
		NoVoice:       opts.Voice == VoiceOff && !cfg.Voice.Enabled,

		SystemPrompt:   func() string { s, _ := gemini.SystemPrompt(gcfg); return s },
		Aliases:        gcfg.Aliases,
		Names:          sup.SpokenNames,
		VoiceName:      cfg.Voice.Name,
		Computer:       computer,
		ReloadPrompts:  a.ReloadPrompts,
		Brain:          a.brain,
		BrainOffReason: a.brainOff,
		BrainOffKey:    a.brainOffKey,
		Accounts:       accountsOf(a.brain),
		GeminiKeysNote: cfg.Gemini.OldKeysNote(),
		BrainProviders: a.brainProviders,
		VoiceContext:   a.voiceCtx,
		RouterContext:  a.routerCtx,
		VoiceIssue:     a.VoiceIssue,
		VoiceModels:    a.fetchVoiceModels(opts),
		SetupNeeded:    a.SetupNeeded,
		Restart:        a.RequestRestart,
		DataDir:        cfg.DataDir,
		ProjectRoots:   cfg.Supervisor.ProjectRoots,
	}
	if a.queryLazy != nil {
		deps.PlanUsage, deps.UsageKinds = a.queryLazy.Usage, a.queryLazy.UsageKinds
	}
	if opts.HeardEcho && opts.Voice == VoiceOff {
		deps.HeardEcho = sup.OnVoiceEvent
	}
	if so := opts.Setup; so != nil {
		deps.Setup = &web.SetupDeps{
			ConfigPath: so.ConfigPath, EnvPath: so.EnvPath, Config: cfg, Endpoints: so.Endpoints,
			Service: so.Service, InstallService: so.InstallService, Demo: so.Demo,
			ClearOverrides: func(voiceBackend string) error { return clearOverrides(store, voiceBackend) },
			VoiceCheck:     a.setupVoiceCheck(gcfg),
			SysAddrs:       pair.SystemAddrs, TailscaleCLI: web.TailscaleInstalled, Boot: time.Now(),
		}
	}
	if opts.Dev || a.cfg.Web.Dev {
		deps.DevTestdataDir = a.cfg.Web.DevTestdataDir
		if deps.DevTestdataDir == "" {
			deps.DevTestdataDir = config.DefaultDevTestdataDir
		}
		// The sample orchestrator transcript sits next to the audio fixtures
		// (testdata/brain/), for the Supervisor tab's console handle.
		deps.DevBrainDir = filepath.Join(filepath.Dir(deps.DevTestdataDir), "brain")
	}
	if a.voice != nil {
		deps.Voice = a.voice
		deps.VoiceSwitch = a.voiceSwitch
	}
	if a.wref != nil {
		deps.Watcher = a.wref
	}
	if a.voice != nil && a.backend != nil {
		// A call needs a voice client, and agents that are real.
		a.calls = voicecall.New(voicecall.Options{Dir: cfg.DataDir, Log: a.log})
		sup.SetCalls(a.calls)
		deps.Calls = a.calls
	}
	if a.backend != nil {
		a.awake = awake.New(sup.KeepAwake, func(ctx context.Context) bool { return worksHere(ctx, a.backend) || sup.AnythingRuns(ctx) }, a.log)
		deps.Awake = a.awake.Status
	}
	deps.Term, deps.HerdrBackend = a.term, a.herdrBackend
	deps.HerdrBackends, deps.HerdrOverride = a.herdrBackends, a.herdrOverride()
	deps.DemoOpened = opts.DemoOpened
	deps.Shell, deps.Files, deps.Advertise = cfg.Web.Shell, cfg.Web.Files, cfg.Web.Advertise
	deps.TailscaleHTTPS = cfg.Web.TailscaleHTTPS
	deps.TailscaleCert = func(ctx context.Context) (string, []byte, []byte, error) {
		return web.TailscaleCertCLI(cfg.DataDir, a.Port())(ctx)
	}
	deps.TailscaleFunnel = web.TailscaleFunnelCLI()
	tlsID, err := web.LoadTLSIdentity(cfg.DataDir, nil)
	if err != nil {
		return err
	}
	deps.TLS = tlsID
	if a.push != nil {
		deps.Push = a.push
	}
	deps.Factory = a.factory
	if a.projects != nil { // a nil engine in the interface would look like one
		deps.Projects = a.projects
	}
	if deps.Plans, err = plans.Open(cfg.DataDir, a.factory.PlanBlocked); err != nil {
		// The file is left as it is; the plan routes answer 503.
		a.log.Log("daemon", "daemon.plans_error", "", map[string]any{"error": err.Error()})
	}
	repos := plans.NewRepos(cfg.Supervisor.ProjectRoots)
	deps.Repos = repos
	view := &assistantView{computer, homeFolders(), redact.ForConfig(cfg).String, store.List, store.Questions, a.herdr.Snapshot, a.factory.ProjectHeads, a.factory.Asks, nil, a.factory.PlanProgress, repos.Folder}
	if deps.Plans != nil {
		view.inbox = deps.Plans
		deps.Plans.Arrived = func(p plans.Plan) { a.planArrived(view, p) }
	}
	deps.MCP = mcp.Handler(view, mcp.Local, opts.Version, a.log)
	if u := cfg.Assistants.GatewayURL; u != "" {
		if l, err := gateway.New(gateway.Config{URL: u, DataDir: cfg.DataDir, Computer: computer.Name, Version: opts.Version, Tools: view, Log: a.log,
			Connected: func(assistant, name string) { a.assistantConnected(computer.Name, assistant, name) }}); err != nil {
			a.log.Log("daemon", "daemon.assistants_error", "", map[string]any{"error": err.Error()})
			deps.AssistantsDamaged = true
		} else {
			a.assistants, deps.Assistants = l, l
		}
	}
	srv, err := web.New(deps)
	if err != nil {
		return err
	}
	a.web = srv
	there := presence.New()
	a.push.SetHost(push.Host{
		NeedsYou: srv.NeedsYou, Asks: sup.PushAsks, Question: sup.PushQuestion, FinishStands: sup.PushFinishStands, StillRuns: sup.PushStillRuns,
		Here: there.Now, CanTell: there.CanTell,
	})
	if a.assistants != nil {
		a.assistants.Files = srv
	}
	return nil
}

// projectsClock is time.Now; a test lets the time of the rules pass.
var projectsClock = time.Now

// wireProjects builds the engine of projects and attaches it to the supervisor.
// Without its records the daemon runs as if there were no projects: the routes
// answer 503 and no client is told of the feature.
func (a *App) wireProjects() {
	bin, err := os.Executable()
	if err != nil {
		bin = "sheepdog"
	}
	engine, err := projects.New(projects.Options{
		Dir: filepath.Join(a.cfg.DataDir, "projects"), Bin: bin, Host: a.sup.ProjectHost(),
		Blocked: a.factory.PlanBlocked, Log: a.log, Now: projectsClock,
		Device: func(id string) string { return a.web.DeviceName(id) }, // an act comes through the web server, which is made later
	})
	if err != nil {
		a.log.Log("daemon", "daemon.projects_error", "", map[string]any{"error": err.Error()})
		return
	}
	a.projects = engine
	a.sup.SetProjects(engine)
}

// worksHere says whether an agent on this computer works now. It asks herdr,
// not the state table, which leaves out the factory's agents.
func worksHere(ctx context.Context, b herdr.Backend) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	snap, err := b.Snapshot(ctx)
	return err == nil && slices.ContainsFunc(snap.Agents, func(a herdr.AgentInfo) bool {
		return a.Status == herdr.StateWorking && !hc.IsRemote(a.PaneID)
	})
}

// replyWait is supervisor.Config.ReplyWait: brain.reply_wait_s, except
// with --voice=off, where it is negative (always wait for the reply). No
// voice said "on it" there and nothing fills the dead air; the /debug
// text router shows the tool result it gets, and a late reply would only
// reach the event log as a skipped push.
func replyWait(cfg config.Config, opts Options) time.Duration {
	if opts.Voice == VoiceOff {
		return -1
	}
	return time.Duration(cfg.Brain.ReplyWaitS) * time.Second
}

// buildQuerier detects codex/claude on PATH (logging cli.detected) and, if
// either is found, builds the Runner that backs the orchestrator's run_cli and
// investigations. Called
// from Run, once, right after daemon.start. Neither found returns
// (nil, nil): the deep path is simply unavailable, per plan §3.5 ("if
// absent, the orchestrator simply has no run_cli tool).
func (a *App) buildQuerier() (*cli.Runner, error) {
	cfg := cli.Config{
		Prefer:          a.cfg.CLI.Prefer,
		CodexBin:        a.cfg.CLI.CodexBin,
		ClaudeBin:       a.cfg.CLI.ClaudeBin,
		CodexCmd:        a.cfg.CLI.CodexCmd,
		ClaudeCmd:       a.cfg.CLI.ClaudeCmd,
		CodexResumeCmd:  a.cfg.CLI.CodexResumeCmd,
		ClaudeResumeCmd: a.cfg.CLI.ClaudeResumeCmd,
		ClaudeModel:     a.cfg.CLI.ClaudeModel,
		CodexReasoning:  a.cfg.CLI.CodexReasoning,
		Timeout:         time.Duration(a.cfg.CLI.TimeoutS) * time.Second,
		MaxOutputBytes:  a.cfg.CLI.MaxOutputKB << 10,
		Log:             a.log,
		WithholdEnv:     cliWithheldEnv(a.cfg, a.opts.EnvFileNames),
	}
	det := cli.Detect(cfg, a.log)
	if !det.Codex && !det.Claude {
		return nil, nil
	}
	runner, err := cli.NewRunner(cfg, det)
	if err != nil {
		return nil, fmt.Errorf("app: cli: %w", err)
	}
	return runner, nil
}

// aliases returns the spoken names known at start (config + state table)
// for the voice model's vocabulary.
func (a *App) aliases() []string {
	seen := map[string]bool{}
	for _, v := range a.cfg.Aliases {
		seen[v] = true
	}
	for _, row := range a.store.List() {
		if row.Alias != "" {
			seen[row.Alias] = true
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// heardEcho reports a line as a voice session reports one it spoke in
// full: first (when set) the event that starts it, then the assistant's
// output transcript and the end of the turn (Options.HeardEcho). On its
// own goroutine: a push may come with supervisor locks held.
func heardEcho(sup *supervisor.Supervisor, start voice.Event, text string) {
	go func() {
		if start != nil {
			sup.OnVoiceEvent(start)
		}
		sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirOut, Text: text, Final: true})
		sup.OnVoiceEvent(voice.EventTurnComplete{})
	}()
}

// ownDir is the daemon's working directory, whose agents are closed only
// when the user named them (supervisor.Config.ProtectedDirs): the user's
// orchestrator session works there.
func ownDir() []string {
	if wd, err := os.Getwd(); err == nil {
		return []string{wd}
	}
	return nil
}

// accountsOf is the orchestrator's set of account problems, shared with
// the web layer; nil without an orchestrator (the web layer then keeps
// the voice's alone).
func accountsOf(b *brain.Brain) *brain.AccountAlerts {
	if b == nil {
		return nil
	}
	return b.Accounts()
}

// pushComputerID is the daemon id push payloads carry ("" without a data
// dir or when it cannot be read; the app then cannot tell computers apart).
func pushComputerID(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	id, err := identity.DaemonID(dataDir)
	if err != nil {
		return ""
	}
	return id
}

// herdrTerm is the old herdr's live terminal: one `herdr terminal session`
// bridge per channel, listed only for a herdr new enough to have it.
func herdrTerm(cfg config.Config, client *herdr.Client) *web.TermDeps {
	return &web.TermDeps{
		Bin: cfg.Herdr.Bin, Socket: cfg.Herdr.Socket,
		Version: func(ctx context.Context) (string, error) {
			p, err := client.Ping(ctx)
			return p.Version, err
		},
		Size: client.PaneSize, Shells: shellHost(client), ProjectRoots: cfg.Supervisor.ProjectRoots,
	}
}

// cliWithheldEnv keeps dotenv secrets and configured provider keys out of children.
func cliWithheldEnv(cfg config.Config, names []string) []string {
	var out []string
	for _, n := range names {
		if redact.IsSecretEnvName(n) {
			out = append(out, n)
		}
	}
	for _, provider := range cfg.Brain.OpenAICompat {
		if provider.APIKeyEnv != "" {
			out = append(out, provider.APIKeyEnv)
		}
	}
	return out
}
