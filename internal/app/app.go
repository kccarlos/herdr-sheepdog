package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/awake"
	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/ctxcap"
	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/inject"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
	"github.com/kccarlos/herdr-sheepdog/internal/observe"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/panelsync"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/update"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
	"github.com/kccarlos/herdr-sheepdog/internal/web"
	"github.com/kccarlos/herdr-sheepdog/prompts"
)

// Modes for Options.Voice, Options.Herdr and Options.CLI.
const (
	// VoiceOn (the default) runs the voice on the provider the state file
	// or voice.provider names; VoiceGemini and VoiceOpenAI force the
	// initial provider for this run; VoiceOff runs without a voice model.
	VoiceOn     = "on"
	VoiceGemini = "gemini"
	VoiceOpenAI = "openai"
	VoiceOff    = "off"
	// VoiceFake runs a voice session with no model and no network
	// (internal/voice/fakevoice): open at once, holds a /ws client, answers
	// a text message with a canned transcript. Dev only (needs --dev), for
	// the private end-to-end environment (dev/guides/e2e.md).
	VoiceFake   = "fake"
	HerdrSocket = "socket"
	HerdrMock   = "mock"
	CLIOn       = "on"
	CLIOff      = "off"
	BrainOn     = "on"
	BrainOff    = "off"
	// BrainFake runs the orchestrator loop over braintest.Reflex, a model that
	// answers from what it sees (a question → read the screen, an
	// instruction → prompt)
	// without any network call: a developer mode for the /debug
	// Supervisor tab, like --herdr=mock. Needs no Gemini key.
	BrainFake = "fake"
	// FakeBrainModel is the model name --brain=fake reports in brain.step
	// and /api/brain/context; FakeBrainProvider and FakeBrainProvider2
	// are its two providers (each a reflex model with a static catalog),
	// so provider switching can be exercised without a network.
	FakeBrainModel     = braintest.FakeModel
	FakeBrainProvider  = "fake"
	FakeBrainProvider2 = "fake2"
)

// Options select the daemon's mode; zero values take the defaults noted.
type Options struct {
	// Voice is VoiceOn (default), VoiceGemini, VoiceOpenAI, VoiceFake (dev
	// only) or VoiceOff.
	Voice string
	// Herdr is HerdrSocket (default) or HerdrMock.
	Herdr string
	// CLI is CLIOn (default) or CLIOff (`--cli=off` takes the orchestrator's
	// run_cli tool away; it then answers from the screen alone).
	CLI string
	// Brain is BrainOn (default), BrainOff (`--brain=off`: the daemon
	// speaks its code sentences and sends nothing) or BrainFake (the
	// reflex fake model, dev only). On needs config brain.enabled and a
	// Gemini key; without a key the orchestrator is silently off.
	Brain string
	// Port overrides config web.port when > 0; 0 with an empty config
	// port picks a free port (tests).
	Port int
	// Dev turns on the developer-only web routes (config web.dev; the
	// `serve --dev` flag). See config.Web.
	Dev bool
	// EnvFileNames are the environment names loaded from the daemon env file.
	EnvFileNames []string
	// Version is reported in daemon.start and /api/state.
	Version string
	// Update, when set, is the update notice /api/state reports.
	Update func() update.Status
	// InstallUpdate, when set, backs POST /api/update.
	InstallUpdate func() error
	// Panel, when set, is the herdr-app panel state /api/state reports.
	Panel func() panelsync.State
	// Stderr receives one-line warnings; nil means os.Stderr.
	Stderr io.Writer
	// Drain bounds the HTTP shutdown (default 5 s).
	Drain time.Duration
	// Echo, when set, also receives every event (for --verbose).
	Echo logging.Logger
	// WatcherRetry is the wait before re-running a Watcher whose initial
	// snapshot failed (default 5 s).
	WatcherRetry time.Duration
	// Querier, when set, answers run_cli and (when it implements
	// supervisor.Investigator) investigations instead of the codex/claude
	// CLIs found on PATH; CLI is then ignored. The voice bench's scratch
	// daemons use it to give scripted findings (internal/bench), so a
	// benchmark never runs a real coding agent.
	Querier supervisor.Querier
	// HeardEcho, with VoiceOff, reports every spoken push and every text
	// router answer back to the supervisor as a voice session would
	// (sent, spoken in full, turn complete), so the heard bookkeeping —
	// what a "yes" answers, the relay gate — works without a voice
	// model. For harnesses that stand in for the user (`sheepdog
	// bench run --tier 3`); `serve --heard-echo`.
	HeardEcho bool
	// DemoOpened, when set, makes this `sheepdog demo` without a voice
	// key (web.Deps.DemoOpened).
	DemoOpened func()
	// Setup, when set, serves the setup page (/setup, loopback only)
	// that writes these files (sheepdog serve sets it; the bench and the
	// demo do not).
	Setup *SetupOptions
}

// SetupOptions are what the setup page needs from the process that runs
// the daemon: the files it writes and the hooks that outlive one build
// of the daemon (the login service, the demo).
type SetupOptions struct {
	ConfigPath, EnvPath string
	Endpoints           onboard.Endpoints
	Service             func(ctx context.Context) web.ServiceState
	InstallService      func() error
	Demo                web.DemoControl
}

func (o Options) withDefaults() Options {
	if o.Voice == "" {
		o.Voice = VoiceOn
	}
	if o.Herdr == "" {
		o.Herdr = HerdrSocket
	}
	if o.CLI == "" {
		o.CLI = CLIOn
	}
	if o.Brain == "" {
		o.Brain = BrainOn
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	if o.Drain <= 0 {
		o.Drain = 5 * time.Second
	}
	if o.WatcherRetry <= 0 {
		o.WatcherRetry = 5 * time.Second
	}
	if o.Version == "" {
		o.Version = "dev"
	}
	return o
}

// App is the assembled daemon.
type App struct {
	cfg  config.Config
	opts Options

	elog    *eventlog.Log
	log     logging.Logger
	store   *state.Store
	herdr   *inject.Herdr
	backend herdr.Backend // nil in mock mode
	wref    *watcherRef   // nil in mock mode
	// marker keeps the seen and pinned marks: the backend's labels on
	// herdr-core, else attention.Local. marksRun keeps it current until
	// the daemon stops, and marksPoke asks it to look again after a state
	// change (nil when the backend needs neither).
	marker    herdr.Marker
	marksRun  func(ctx context.Context)
	marksPoke func()
	// mutes are the muted spaces (<data_dir>/space_mutes.json); mutedLog
	// is the logger that marks a muted agent's notification events.
	mutes    *attention.Mutes
	rows     *attention.Rows // what the user put off or away
	mutedLog *mutedLogger
	// term backs /term (the live terminal); nil in mock mode.
	term        *web.TermDeps
	sup         *supervisor.Supervisor
	brain       *brain.Brain // nil when off
	brainOff    string       // why the orchestrator is off (web.Deps.BrainOffReason)
	brainOffKey string       // the key it is off for, "" for another reason (web.Deps.BrainOffKey)
	// brainProviders lists the orchestrator's providers for the picker,
	// unavailable ones with the reason (web.Deps.BrainProviders).
	brainProviders []web.ProviderInfo
	voice          voice.Session // nil when off
	voiceSwitch    *voice.Switcher
	voiceCtx       *ctxcap.VoiceLog     // the voice context log (/debug Context tab)
	routerCtx      *ctxcap.VoiceSession // the text router's session in it (--voice=off)
	web            *web.Server
	assistants     *gateway.Link // nil when off
	factory        *factory.Engine
	projects       *projects.Engine    // nil when its records cannot be read
	calls          *voicecall.Exchange // nil without a voice or real agents
	awake          *awake.Keeper       // nil in mock mode
	prompts        *prompts.Loader

	queryLazy *lazyQuerier // nil when --cli=off; filled in by Run after daemon.start

	// observer runs the observers (internal/observe) off a lossy tap of
	// the event log.
	observer *observe.Observer
	watchdog *observe.Watchdog

	// push sends phone notifications to the iOS app (nil when its device
	// file could not be read: pushErr says why).
	push    *push.Sender
	pushErr error

	// voiceIssue says why the voice is not connected ("" when it is, or
	// is connecting for the first time): no key yet (setup mode), or a
	// failed connect being retried. /api/state, the pages and
	// `sheepdog status` show it.
	issueMu    sync.Mutex
	voiceIssue string
	// restart asks Run to shut down and return ErrRestart (RequestRestart).
	restart       chan string
	restartOnce   sync.Once
	restartReason string
	herdrBackend  string
	// awaitHerdr, set when auto found neither herdr running, runs until
	// one answers (awaitFirstHerdr).
	awaitHerdr func(context.Context)
}

// ReasonUpdate is the restart reason that moves the daemon into a new
// executable after an upgrade: serve re-executes it (or exits for the
// login service to start it).
const ReasonUpdate = "update installed"

// ReasonServiceHandoff is the restart reason that hands the daemon over
// to the login service: serve installs the service and exits instead of
// building the daemon again.
const ReasonServiceHandoff = "setup: start at login"

// RestartReason is the reason RequestRestart was given ("" before).
func (a *App) RestartReason() string {
	a.issueMu.Lock()
	defer a.issueMu.Unlock()
	return a.restartReason
}

// ErrRestart is what Run returns after RequestRestart: the caller
// (sheepdog serve) reloads the env file and the config and builds the
// daemon again in the same process, so new keys or a new bind take
// effect without the user restarting anything.
var ErrRestart = errors.New("app: restart requested")

// RequestRestart makes Run shut down cleanly and return ErrRestart.
// Safe to call more than once and from any goroutine.
func (a *App) RequestRestart(reason string) {
	a.restartOnce.Do(func() {
		a.log.Log("daemon", "daemon.restart_requested", "", map[string]any{"reason": reason})
		a.issueMu.Lock()
		a.restartReason = reason
		a.issueMu.Unlock()
		a.restart <- reason
	})
}

// SetupNeeded reports whether the voice has no credentials (the daemon
// runs in setup mode).
func (a *App) SetupNeeded() bool {
	if a.voiceSwitch == nil {
		return false
	}
	cur := a.voiceSwitch.Provider()
	for _, p := range a.voiceSwitch.Providers() {
		if p.ID == cur {
			return !p.Available
		}
	}
	return false
}

// Check reports the error Build would refuse cfg and opts with (a bad
// mode flag, a missing voice key, a non-loopback bind without a token)
// without building anything, so serve can say so before it takes the
// single-instance lock or opens a file.
func Check(cfg config.Config, opts Options) error {
	opts = opts.withDefaults()
	switch opts.Voice {
	case VoiceOn, VoiceGemini, VoiceOpenAI, VoiceOff:
	case VoiceFake:
		if !opts.Dev && !cfg.Web.Dev {
			return errors.New("app: --voice=fake is a developer mode; add --dev")
		}
	default:
		return fmt.Errorf("app: --voice must be %s, %s, %s, %s or %s", VoiceOn, VoiceGemini, VoiceOpenAI, VoiceFake, VoiceOff)
	}
	if opts.Herdr != HerdrSocket && opts.Herdr != HerdrMock {
		return fmt.Errorf("app: --herdr must be %s or %s", HerdrSocket, HerdrMock)
	}
	if opts.CLI != CLIOn && opts.CLI != CLIOff {
		return fmt.Errorf("app: --cli must be %s or %s", CLIOn, CLIOff)
	}
	if opts.Brain != BrainOn && opts.Brain != BrainOff && opts.Brain != BrainFake {
		return fmt.Errorf("app: --brain must be %s, %s or %s", BrainOn, BrainOff, BrainFake)
	}
	if opts.Port < 0 || opts.Port > 65535 {
		return fmt.Errorf("app: --port=%d: want a port number", opts.Port)
	}
	if cfg.Web.Port < 0 || cfg.Web.Port > 65535 {
		return fmt.Errorf("app: web.port=%d: want a port number", cfg.Web.Port)
	}
	// A missing voice key is not an error with the default --voice=on:
	// the daemon starts in setup mode (web server up, voice off until
	// `sheepdog setup` saves a key). Only a provider forced by the flag
	// must have its key.
	if opts.Voice == VoiceGemini || opts.Voice == VoiceOpenAI {
		switch initialVoiceProvider(cfg, opts) {
		case VoiceGemini:
			if _, _, missing := GeminiLive(cfg.Gemini); missing != "" {
				return fmt.Errorf("app: the gemini voice (backend %s) needs %s; use --voice=off to run without it", cfg.Gemini.Backend, missing)
			}
		case VoiceOpenAI:
			if cfg.Voice.OpenAI.APIKey == "" {
				return errors.New("app: the openai voice needs OPENAI_API_KEY (or voice.openai.api_key); use --voice=off to run without it")
			}
		}
	}
	return nil
}

// Build validates the options and wires every component. Nothing is
// started; the state table is loaded and the event log opened.
func Build(cfg config.Config, opts Options) (*App, error) {
	opts = opts.withDefaults()
	if err := Check(cfg, opts); err != nil {
		return nil, err
	}
	if opts.Port > 0 {
		cfg.Web.Port = opts.Port
	}
	if opts.Voice == VoiceOn && !cfg.Voice.Enabled {
		opts.Voice = VoiceOff
	}

	elog, err := eventlog.Open(cfg.DataDir, eventlog.Options{Stderr: opts.Stderr})
	if err != nil {
		return nil, err
	}
	// The event files and /events are readable by paired devices: mask the
	// daemon's keys in them as in daemon.log (serve.go).
	elog.SetRedactor(redact.ForConfig(cfg).String)
	var log logging.Logger = elog
	if opts.Echo != nil {
		log = teeLogger{elog, opts.Echo}
	}
	ml := &mutedLogger{Logger: log}
	a := &App{cfg: cfg, opts: opts, elog: elog, log: ml, mutedLog: ml, restart: make(chan string, 1)}
	if err := a.wire(); err != nil {
		_ = elog.Close()
		return nil, err
	}
	a.observer = observe.New(a.log, elog.Tap(observe.TapBuffer), a.observers()...)
	return a, nil
}

// Listen binds web.bind:<port> (web.bind defaults to 127.0.0.1). URL and Port
// are valid afterwards, and factory RunEnv reflects the actual bound port
// (including when port 0 picks an ephemeral port).
func (a *App) Listen() error {
	if err := a.web.Listen(net.JoinHostPort(a.cfg.Web.Bind, strconv.Itoa(a.cfg.Web.Port))); err != nil {
		return err
	}
	if p := a.web.Port(); p > 0 {
		a.factory.RunEnv["SHEEPDOG_WEB_PORT"] = strconv.Itoa(p)
	}
	return nil
}

// Port returns the bound TCP port once Listen has succeeded, else the
// configured web.port.
func (a *App) Port() int {
	if a.web != nil {
		if p := a.web.Port(); p > 0 {
			return p
		}
	}
	return a.cfg.Web.Port
}

// URL returns the base URL of the web server ("" before Listen).
func (a *App) URL() string {
	addr := a.web.Addr()
	if addr == "" {
		return ""
	}
	return "http://" + addr
}

// URLs returns every URL the daemon can be reached on: just URL() for a
// loopback bind (unchanged); for a non-loopback bind (docs/config.md
// "web.bind"), "https://<ip>:<port>" for every non-loopback IPv4 address
// of the host, so the operator can read the LAN or Tailscale URL off the
// log instead of guessing which interface it is — falling back to
// URL() alone when none was found (no network, or interface enumeration
// failed).
func (a *App) URLs() []string {
	addr := a.web.Addr()
	if addr == "" {
		return nil
	}
	if a.cfg.Web.IsLoopback() {
		return []string{a.URL()}
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return []string{a.URL()}
	}
	if urls := lanURLs(port); len(urls) > 0 {
		return urls
	}
	return []string{a.URL()}
}

// lanURLs returns "https://<ip>:<port>" for every non-loopback IPv4
// address of the host, sorted. Best-effort: a failure to enumerate
// interfaces yields nil, never an error (the caller falls back to
// URL()).
func lanURLs(port string) []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}
		ip4 := ipnet.IP.To4()
		if ip4 == nil {
			continue
		}
		out = append(out, "https://"+net.JoinHostPort(ip4.String(), port))
	}
	sort.Strings(out)
	return out
}

// Config is the config the daemon runs with (Web.Port reflects the bound port
// once Listen has succeeded).
func (a *App) Config() config.Config {
	cfg := a.cfg
	cfg.Web.Port = a.Port()
	return cfg
}

// Log returns the daemon's logger (the event log, plus the echo).
func (a *App) Log() logging.Logger { return a.log }
