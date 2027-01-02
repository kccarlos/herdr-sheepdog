package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/ctxcap"
	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/feedback"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/inject"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
	"github.com/kccarlos/herdr-sheepdog/internal/panelsync"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/update"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
	"github.com/kccarlos/herdr-sheepdog/prompts"
	static "github.com/kccarlos/herdr-sheepdog/web"
)

// logSource is the source of every event this package logs.
const logSource = "web"

// Supervisor is what the web layer needs from the supervisor: the tool
// handler (cancel goes through it like every other tool), the runtime
// settings behind /api/settings, the user's typed inputs the one rail
// reads (dev/reference/roles.md "The one rail") and the tap behind
// POST /api/pending/answer.
type Supervisor interface {
	Handler() voice.ToolHandler
	Settings() supervisor.Settings
	SetSettings(supervisor.Settings) error
	ShepherdInput(kind supervisor.InputKind, text string)
	TypedTurn(ctx context.Context) (supervisor.TypedReply, error)
	AnswerTap(ctx context.Context, id string, option int) (voice.ToolResult, error)
	AnswerTapDevice(ctx context.Context, id string, option int, deviceID string) (voice.ToolResult, error)
	// AnswerTicks answers a question with several answers.
	AnswerTicks(ctx context.Context, id string, options []int) (voice.ToolResult, error)
	// AnswerWords answers a question with the user's own words.
	AnswerWords(ctx context.Context, id, text string) (voice.ToolResult, error)
	FactoryQuestions() []state.PendingAction
	// ConversationStartedAt and ResetConversation back GET /api/state's
	// conversation_started_at and POST /api/conversation/reset ("New
	// conversation", dev/reference/roles.md).
	ConversationStartedAt() time.Time
	ResetConversation(ctx context.Context, via string) (id string, at time.Time, err error)
	// Screen, WindowPrompt and WindowKeys back the agent window: GET
	// /api/agents/{pane_id}/screen and POST /api/agents/{pane_id}/input
	// (dev/reference/ws-contract.md "Agent window: screen and input").
	Screen(ctx context.Context, paneID string, lines int) (supervisor.Screen, error)
	// ScreenANSI backs the coloured snapshot (?ansi=1, screen-subscribe):
	// the visible screen with SGR colours, feature screen-ansi.
	ScreenANSI(ctx context.Context, paneID string) (supervisor.Screen, error)
	// Misread is the text for an issue about a screen read wrong.
	Misread(ctx context.Context, paneID string, about supervisor.MisreadAbout) (string, error)
	// LastMessage is what the agent wrote last, whole (message.go).
	LastMessage(ctx context.Context, paneID string) (supervisor.LastMessage, error)
	// Chat and ChatPicture are the agent's conversation (chat.go, feature chat).
	Chat(ctx context.Context, paneID string, q workerlog.ChatQuery) (workerlog.ChatPage, error)
	ChatPicture(ctx context.Context, paneID, ref string) (workerlog.Picture, error)
	// SearchChats backs POST /api/agents/search (feature search).
	SearchChats(ctx context.Context, panes []string, words string) (hits []supervisor.ChatHit, partial bool)
	// AgentCommands are the slash commands to offer (feature slash-commands).
	AgentCommands(ctx context.Context, paneID string, own bool) ([]supervisor.AgentCommand, error)
	WindowPrompt(ctx context.Context, paneID, text string) (supervisor.WindowResult, error)
	WindowPromptTo(ctx context.Context, paneID, text string, firstSeen time.Time) (supervisor.WindowResult, error)
	WindowKeys(ctx context.Context, paneID string, keys []string) (supervisor.WindowResult, error)
}

// AgentActions is the optional half of Supervisor behind the user's own
// agent actions (agents_actions.go, feature agent-actions).
type AgentActions interface {
	UserNewAgent(ctx context.Context, req supervisor.NewAgentRequest) (supervisor.NewAgentResult, error)
	Spaces(ctx context.Context) (supervisor.SpacesView, error)
	NewSpace(ctx context.Context, dir, name, branch string) (string, string, error)
	RenameSpace(ctx context.Context, id, name string) (string, error)
	CloseSpace(ctx context.Context, id string) (string, error)
	SpaceWorktrees(ctx context.Context, id string) (herdr.WorktreeList, error)
	OpenWorktree(ctx context.Context, id, path, branch string) (string, error)
	RemoveWorktree(ctx context.Context, id string, force bool) (string, error)
	SpaceCommands(ctx context.Context, id string) ([]supervisor.WrapUp, error)
	SaveCommand(ctx context.Context, id, cmdID, name, command string) (supervisor.WrapUp, error)
	DeleteCommand(ctx context.Context, id, cmdID string) error
	RunCommand(ctx context.Context, id, cmdID string) (string, error)
	RunLine(ctx context.Context, id, name, command string) (string, error)
	// SpaceFolder is the root of a space's file browser (files.go).
	SpaceFolder(ctx context.Context, id string) (string, error)
	UserRename(ctx context.Context, paneID, name string) (string, error)
	UserInterrupt(ctx context.Context, paneID string) (string, error)
	UserClose(ctx context.Context, paneID string) (string, error)
	// EndedAgents and UserReopen are Open again (feature agent-reopen).
	EndedAgents(shells bool) []supervisor.EndedAgent
	UserReopen(ctx context.Context, id string, shells bool) (supervisor.NewAgentResult, error)
	// EarlierAgents can be opened with UserReopen too (feature agent-earlier).
	EarlierAgents(ctx context.Context) ([]supervisor.EndedAgent, error)
}

// EventInjector is the Watcher's optional second input channel (POST
// /api/herdr/event), beside the herdr socket subscription.
type EventInjector interface {
	Inject(ev herdr.StatusEvent)
}

// Deps are the components the server exposes. Log and Store are
// required; the rest may be nil (the matching endpoints then answer 503).
type Deps struct {
	// Computer is this computer's id and name for GET /api/hello.
	Computer identity.Computer
	// Log is the event log the SSE endpoint tails.
	Log *eventlog.Log
	// Logger is where this package writes its own events (default Log;
	// the daemon passes a tee when --verbose echoes events to stderr).
	Logger     logging.Logger
	Store      *state.Store
	Supervisor Supervisor
	Injector   *inject.Injector
	// Router is the text-only tool router used for simulated utterances
	// when Voice is nil.
	Router *inject.Router
	// HeardEcho, when set (--voice=off with `serve --heard-echo`), gets
	// the voice events a voice session would report around a routed
	// utterance: the to_supervisor call, then the answer spoken in full
	// and the end of the turn.
	HeardEcho func(voice.Event)
	// Voice is the live voice session; nil means --voice=off.
	Voice voice.Session
	// VoiceSwitch backs GET /api/voice/providers and PUT
	// /api/voice/provider (the runtime voice provider switch, persisted
	// in Store's session.voice_provider); nil (--voice=off) answers the
	// GET with provider "off" and the PUT with 503.
	VoiceSwitch VoiceSwitcher
	// Calls puts a voice call through to an agent (call.go); nil without the
	// feature voice-call. It needs Voice.
	Calls voicecall.Calls
	// VoiceModels, when set, fetches a voice provider's live model list
	// for GET /api/voice/providers (voicemodels.go); nil: built-in lists
	// only.
	VoiceModels VoiceModelFetcher
	// Watcher receives POST /api/herdr/event status events; nil means
	// --herdr=mock.
	Watcher EventInjector
	// PlanUsage asks a coding agent's own program what is left of the user's
	// subscription (usage.go); nil: no client is told of it.
	PlanUsage func(context.Context, cli.Backend) ([]cli.UsageWindow, error)
	// UsageKinds are the programs found here that PlanUsage can be asked
	// about; it starts none. nil leaves the page Usage out.
	UsageKinds func() []cli.Backend
	// Brain backs GET /api/brain/{transcript,context,system_prompt,models}
	// and PUT /api/brain/model (the runtime provider/model switch,
	// persisted in Store's session.brain_provider / brain_model); nil
	// means the orchestrator is off and those answer 503 with BrainOffReason
	// ("--brain=off", "brain.enabled=false", "no Gemini key").
	Brain          *brain.Brain
	BrainOffReason string
	// BrainOffKey names the variable the orchestrator is off for
	// ("GEMINI_API_KEY", "ANTHROPIC_API_KEY", …; "" for another reason).
	// The 503 carries it as "key", so a client need not read the reason.
	BrainOffKey string
	// Accounts is the daemon's set of account problems (an invalid key,
	// a used-up quota or balance) shared with the orchestrator; the hub
	// shows each one to the client once and again to a client that
	// connects later, and adds the voice provider's own (accounts.go).
	// nil gets an empty set.
	Accounts *brain.AccountAlerts
	// GeminiKeysNote is config.Gemini.OldKeysNote.
	GeminiKeysNote string
	// BrainProviders lists the providers the picker offers, available
	// or not (with the reason: "no DEEPSEEK_API_KEY"); nil lists the
	// orchestrator's registered providers, all available.
	BrainProviders []ProviderInfo
	// HerdrMode and VoiceMode are reported by /api/state ("socket"|"mock",
	// "gemini"|"off").
	HerdrMode, HerdrBackend, HerdrOverride, VoiceMode string
	HerdrBackends                                     func(context.Context) []string
	// NoVoice: the voice is off because the person chose that in setup, not
	// for one run (--voice=off).
	NoVoice bool
	// SystemPrompt and Aliases are what GET /api/voice/system_prompt
	// answers: the voice system prompt the session runs with (or would,
	// with --voice=off) and the aliases rendered into it. SystemPrompt is
	// a func, not a string, so a prompts.Loader reload (SIGHUP, POST
	// /api/prompts/reload) is reflected without rebuilding Deps; nil
	// means no system prompt configured (404).
	SystemPrompt func() string
	Aliases      []string
	// Names, when set, returns the running agents' current spoken names
	// (dev/reference/roles.md "Agent names"): the list the system prompt is
	// rendered with at the next (re)connect. GET /api/voice/system_prompt
	// answers it in place of Aliases (the static start-up list) whenever
	// it returns any.
	Names func() []string
	// VoiceName is the voice's own name (config voice.name), served on
	// /api/state so the pages can label its side of the conversation.
	VoiceName string
	Version   string
	// Update, when set, backs /api/state's update field.
	Update func() update.Status
	// InstallUpdate, when set, backs POST /api/update: it starts what
	// `sheepdog update` does, or says why it cannot.
	InstallUpdate func() error
	// Panel, when set, backs /api/state's panel field.
	Panel func() panelsync.State
	// Awake, when set, offers the setting keep_awake: whether the computer
	// is held awake now, and why it cannot be ("" when it can).
	Awake func() (holding bool, problem string)
	// ReloadPrompts, when set, backs POST /api/prompts/reload: it
	// rescans the prompt override directory and returns the resulting
	// file list for the response and the prompts.reloaded log line.
	ReloadPrompts func() []prompts.File
	// DevTestdataDir, when set, serves GET /testdata/<name>.wav from that
	// directory (the /voice page's file-source test mode). Empty (the
	// default) registers no route: this is a developer feature.
	DevTestdataDir string
	// DevBrainDir, when set with DevTestdataDir, serves GET
	// /testdata/brain/<name>.jsonl from that directory: the sample orchestrator
	// transcripts the /debug Supervisor tab's console handle loads.
	DevBrainDir string

	// VoiceContext backs GET /api/context/voice and the voice half of
	// /api/context/timeline (the /debug Context tab); nil answers 503.
	VoiceContext *ctxcap.VoiceLog
	// RouterContext records the text router's utterances, tool calls and
	// results into VoiceContext (--voice=off: the router stands in for
	// the voice model); nil records nothing.
	RouterContext *ctxcap.VoiceSession

	// Push backs POST/DELETE /api/push/register and GET /api/push/status
	// (the iOS app's device registration, dev/reference/push.md); nil answers 503.
	Push PushService

	// Heartbeat is the SSE keepalive period (default 15 s).
	Heartbeat time.Duration
	// SessionsTick is how often a client of /events has the sessions that
	// share a terminal looked at (default 5 s; sessions.go).
	SessionsTick time.Duration
	// OutQueue is the per-client outbound frame limit (default 256).
	OutQueue int
	// StatsInterval is how often a web.client.stats event reports the
	// attached client's frame counters (default 5 s).
	StatsInterval time.Duration
	// ToolTimeout bounds one tool call or injected chain (default 90 s).
	ToolTimeout time.Duration
	// HandshakeTimeout is how long /ws waits for a client-ready before
	// it refuses the client (default 10 s;
	// dev/reference/ws-contract.md "Protocol version and handshake").
	HandshakeTimeout time.Duration
	// MinProtocol is the oldest /ws client protocol served (default
	// wsproto.MinProtocolVersion); a lower one is refused with
	// status closed/protocol_too_old.
	MinProtocol int
	// ScreenInterval is how often a /ws screen subscription reads the
	// agent's window (default 1 s); ScreenMinGap is the least time between
	// two reads, when a transition or an input asks for one sooner
	// (default 250 ms). dev/reference/ws-contract.md "Agent window over /ws".
	ScreenInterval time.Duration
	ScreenMinGap   time.Duration
	// Now overrides the clock (tests).
	Now func() time.Time

	// VoiceIssue, when set, says why the voice is not connected (setup
	// mode, a failed connect being retried; "" when nothing is wrong):
	// GET /api/state voice.problem.
	VoiceIssue func() string
	// SetupNeeded, when set, reports whether the voice has no
	// credentials yet (GET /api/state voice.setup_needed).
	SetupNeeded func() bool
	// DemoOpened, when set, makes this `sheepdog demo` without a voice
	// key: GET /api/state says demo, for the page's words, and every GET
	// of the /voice page calls it.
	DemoOpened func()
	// Setup, when set, serves the setup page (/setup, /api/setup/*) to
	// loopback clients (setup.go).
	Setup *SetupDeps
	// Restart, when set, makes the daemon reload its env file and config
	// and rebuild itself in place (the setup page, after saving keys or
	// changing the bind).
	Restart func(reason string)

	// Term backs GET /term, the terminal socket of the app's live agent
	// windows (dev/reference/term-contract.md), and the `term` feature; nil
	// (herdr mock mode) serves neither.
	Term *TermDeps
	// Shell is config web.shell: paired devices may open the phone shell
	// and send attachments and files for plans (on by default; the setup page switches it).
	Shell bool
	// Files is config web.files: paired devices may browse files.
	Files bool
	// ProjectRoots is config supervisor.project_roots: the folder picker
	// browses and makes folders only inside these (folders.go).
	ProjectRoots []string
	// Advertise is config web.advertise: more host:port addresses the
	// pairing code lists after the daemon's own (a router's port forward).
	Advertise []string
	// TailscaleHTTPS is config web.tailscale_https: serve the *.ts.net
	// certificate TailscaleCert fetches to browsers asking for that name
	// (tsnet.go). The setup page switches it.
	TailscaleHTTPS  bool
	TailscaleCert   TailscaleCertFunc
	TailscaleFunnel TailscaleFunnelFunc

	// DataDir is the daemon's data directory; attachments are kept in its
	// attachments/ folder. Empty answers the attachments route with 503.
	DataDir string
	// GitBin is the program the changes view runs (default "git").
	GitBin string
	// Factory backs POST /api/factory/{start,stop,setting,report}; nil answers 503.
	Factory Factory
	// Projects backs /api/projects and the feature projects; nil answers 503.
	Projects projects.API
	// Plans backs /api/plans; nil answers 503.
	Plans *plans.Store
	// Repos finds and clones the repository of a plan that names one; set with Plans.
	Repos planRepos
	// MCP answers POST /mcp for programs on this computer (internal/mcp); nil answers 503.
	MCP http.Handler
	// Assistants backs /api/assistants; nil (off) answers 503.
	Assistants Assistants
	// AssistantsDamaged: a gateway is set, but its key or list on this computer cannot be used.
	AssistantsDamaged bool

	// TLS is the daemon's key and self-signed certificate (tlsid.go),
	// served on the same port as plain HTTP; nil makes a fresh one in
	// memory (tests).
	TLS *TLSIdentity
}

// Server is the HTTP server. Create with New, then Listen + Serve.
type Server struct {
	attachmentMu sync.Mutex
	deps         Deps
	// voiceModels caches the live voice model lists (voicemodels.go).
	voiceModels voiceModelCache
	log         logging.Logger
	mux         *http.ServeMux
	hub         *hub
	term        *termServer
	// noAccessLogged are the folders web.spaces.no_access already named
	// (path -> true), so a phone polling /api/spaces logs each once.
	noAccessLogged sync.Map
	// shellOn is config web.shell, live: the setup page switches it
	// without a restart (shell.go). kindHook, when set, classifies a
	// request's peer in place of remoteKind (tests).
	shellOn atomic.Bool
	// planUpload is how long the upload of a plan's file may take.
	planUpload time.Duration
	// searches and searchTime are of the search in the chats (search.go).
	searches   chatSearches
	searchTime time.Duration
	usage      planUsage // usage.go
	agyUsage   planUsage
	// tsOn is web.tailscale_https, live; tsErr the last failure to get
	// the certificate (tsnet.go).
	tsOn     atomic.Bool
	tsErr    atomic.Value
	kindHook func(remote string) string

	// devices, auth, enroll and live are device auth
	// (dev/design/0008-security.md): the paired devices, open challenges
	// and tickets, the one-time pairing code, and every long-lived
	// connection by device.
	devices       *deviceStore
	auth          *authState
	enroll        enrollCodes
	browserEnroll enrollCodes
	live          liveConns
	// activityWatch backs the Live Activity pushes (activity.go).
	activityWatch activityWatch
	// code is where the code of the stopped agents stands (code_state.go).
	code *codeStates
	// limits rate-limits sign-in and pairing per source address; conns
	// caps open non-loopback connections (limits.go).
	limits *rateLimiter
	conns  *capListener
	// audio records the voice's output chunks for user.feedback
	// snapshots (POST /api/feedback).
	audio *feedback.AudioLog

	// closing is closed by Serve on shutdown so long-lived handlers (SSE)
	// end before http.Server.Shutdown waits for them.
	closing chan struct{}

	// phones remembers the last authorized request from another machine
	// (the setup page's "Connected").
	phones phoneTracker
	funnel funnelCache
	// idem keeps the replies to POSTs sent with an Idempotency-Key.
	idem *idemStore
	// projectFolders are in use by a request that makes a project.
	projectFolders foldersInUse

	mu sync.Mutex
	ln net.Listener
}

// New builds the server and its routes.
func New(deps Deps) (*Server, error) {
	if deps.Log == nil || deps.Store == nil {
		return nil, errors.New("web: Log and Store are required")
	}
	if deps.SessionsTick <= 0 {
		deps.SessionsTick = 5 * time.Second
	}
	if deps.Heartbeat <= 0 {
		deps.Heartbeat = 15 * time.Second
	}
	if deps.OutQueue <= 0 {
		deps.OutQueue = 256
	}
	if deps.StatsInterval <= 0 {
		deps.StatsInterval = 5 * time.Second
	}
	if deps.ToolTimeout <= 0 {
		deps.ToolTimeout = 90 * time.Second
	}
	if deps.HandshakeTimeout <= 0 {
		deps.HandshakeTimeout = 10 * time.Second
	}
	if deps.MinProtocol <= 0 {
		deps.MinProtocol = wsproto.MinProtocolVersion
	}
	if deps.ScreenInterval <= 0 {
		deps.ScreenInterval = time.Second
	}
	if deps.ScreenMinGap <= 0 {
		deps.ScreenMinGap = 250 * time.Millisecond
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.HerdrMode == "" {
		deps.HerdrMode = "socket"
		if deps.Watcher == nil {
			deps.HerdrMode = "mock"
		}
	}
	if deps.VoiceMode == "" {
		deps.VoiceMode = "gemini"
		if deps.Voice == nil {
			deps.VoiceMode = "off"
		}
	}
	if deps.Logger == nil {
		deps.Logger = deps.Log
	}
	if deps.Accounts == nil {
		deps.Accounts = brain.NewAccountAlerts()
	}
	if deps.TLS == nil {
		id, err := LoadTLSIdentity("", deps.Now)
		if err != nil {
			return nil, err
		}
		deps.TLS = id
	}
	s := &Server{deps: deps, log: deps.Logger, mux: http.NewServeMux(), closing: make(chan struct{}), audio: feedback.NewAudioLog(), limits: newRateLimiter(), planUpload: planUploadTime, code: newCodeStates(deps.Now), searchTime: searchTime}
	s.hub = newHub(s)
	if deps.Calls != nil {
		deps.Calls.SetPhone(callPhone{s.hub})
	}
	s.idem = newIdemStore(deps.Now)
	if ch, ok := s.cardHost(); ok {
		ch.SetCardSink(cardSink{s.hub})
	}
	s.term = newTermServer(s, deps.Term)
	if h, ok := deps.Supervisor.(interface{ SetPhoneShells(func(string) bool) }); ok {
		h.SetPhoneShells(s.term.isShell)
	}
	if h, ok := deps.Supervisor.(HeldMessages); ok {
		h.SetTypingShut(s.shellShut)
	}
	s.shellOn.Store(deps.Shell)
	s.tsOn.Store(deps.TailscaleHTTPS)
	devs, err := loadDeviceStore(deps.DataDir)
	if err != nil {
		return nil, err
	}
	s.devices, s.auth = devs, newAuthState()
	deps.Accounts.Subscribe(s.hub.onAccount)
	if err := s.routes(); err != nil {
		return nil, err
	}
	s.pruneAttachments()
	return s, nil
}

// access is who may use a route (dev/design/0008-security.md "Loopback-only
// routes"). Every route is registered through routeTable with one, so a
// new route without a rule cannot exist.
type access int

const (
	// accessPublic: anyone who reaches the port (the pages and
	// /api/hello).
	accessPublic access = iota
	// accessDevice: a paired device, or this computer itself.
	accessDevice
	// accessLoopback: this computer only (debug and internal routes).
	accessLoopback
	// accessSetup: this computer only, and a change only from this
	// origin as JSON (the setup page, setup.go localOnly).
	accessSetup
)

// route is one entry of the route table.
type route struct {
	pattern string
	access  access
	h       http.HandlerFunc
}

func (s *Server) routes() error {
	table, err := s.routeTable()
	if err != nil {
		return err
	}
	for _, rt := range table {
		h := s.guardSessions(rt)
		if rt.access == accessDevice && strings.HasPrefix(rt.pattern, "POST ") {
			// Any POST a paired device makes takes an Idempotency-Key
			// (idempotency.go).
			h = s.idempotent(h)
		}
		s.mux.HandleFunc(rt.pattern, s.wrap(rt.access, h))
	}
	return nil
}

// wrap puts the access check for a in front of h.
func (s *Server) wrap(a access, h http.HandlerFunc) http.HandlerFunc {
	switch a {
	case accessDevice:
		return s.authFunc(h)
	case accessLoopback:
		return s.loopbackOnly(h)
	case accessSetup:
		return s.localOnly(h)
	}
	return h
}

// loopbackOnly refuses any caller other than a direct local loopback client
// (never proxied headers or active Tailscale Funnel) with 403
// {"error":"loopback_only"}.
func (s *Server) loopbackOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var why string
		switch {
		case s.kindOf(r.RemoteAddr) != "loopback":
			why = "not_loopback"
		case !isLoopbackHost(r.Host):
			why = "host"
		default:
			why = s.isUntrustedLoopback(r)
		}
		if why != "" {
			s.log.Log(logSource, "web.loopback_only", "", map[string]any{"path": r.URL.Path, "remote": r.RemoteAddr, "why": why})
			if why == "tailscale_funnel" {
				explain(w, pageFunnel)
			} else {
				explain(w, pageElsewhere)
			}
			writeError(w, http.StatusForbidden, "loopback_only")
			return
		}
		h(w, r)
	}
}

// routeTable is every route the daemon serves, with who may use it.
func (s *Server) routeTable() ([]route, error) {
	t := []route{
		{"GET /{$}", accessPublic, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/voice", http.StatusFound)
		}},
	}
	for _, p := range []struct {
		name string
		a    access
	}{{"voice", accessPublic}, {"static", accessPublic}, {"factory", accessPublic}, {"projects", accessPublic}, {"debug", accessLoopback}} {
		pages, err := s.staticRoutes(p.name, p.a)
		if err != nil {
			return nil, err
		}
		if opened := s.deps.DemoOpened; p.name == "voice" && opened != nil {
			for i := range pages {
				serve := pages[i].h
				pages[i].h = func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/voice" || r.URL.Path == "/voice/" { // the page, not its files
						opened()
					}
					serve(w, r)
				}
			}
		}
		t = append(t, pages...)
	}
	t = append(t,
		// Public: a client has to reach /api/hello to learn it found a
		// sheepdog daemon before it can authenticate at all.
		route{"GET /api/hello", accessPublic, s.handleHello},
		// Pairing and signing in: the one-time code and the device's
		// signature are the credentials.
		route{"GET /api/auth/challenge", accessPublic, s.handleChallenge},
		route{"POST /api/auth/session", accessPublic, s.handleSession},
		route{"POST /api/devices/enroll", accessPublic, s.handleEnroll},

		// A paired device: the app and the voice page. /ws, /events and
		// /term authenticate before the upgrade like any other request.
		route{"GET /events", accessDevice, s.handleEvents},
		route{"GET /ws", accessDevice, s.hub.handle},
		route{"GET /term", accessDevice, s.handleTerm},
		route{"GET /api/devices/self", accessDevice, s.handleDeviceSelf},
		route{"DELETE /api/devices/self", accessDevice, s.handleDeviceUnpair},
		route{"POST /api/shells/{pane_id}/close", accessDevice, s.handleShellClose},
		route{"GET /api/state", accessDevice, s.handleState},
		route{"POST /api/update", accessDevice, s.handleUpdate},
		route{"POST /api/voice/mute", accessDevice, s.handleVoiceMute},
		route{"POST /api/voice/stop", accessDevice, s.handleVoiceStop},
		route{"POST /api/voice/ptt", accessDevice, s.handleVoicePTT},
		route{"GET /api/agents", accessDevice, s.handleAgents},
		route{"GET /api/agents/{pane_id}/screen", accessDevice, s.handleAgentScreen},
		route{"GET /api/agents/{pane_id}/message", accessDevice, s.handleAgentMessage},
		route{"GET /api/agents/{pane_id}/chat", accessDevice, s.handleAgentChat},
		route{"GET /api/agents/{pane_id}/chat/image", accessDevice, s.handleChatImage},
		route{"GET /api/agents/{pane_id}/commands", accessDevice, s.handleAgentCommands},
		route{"GET /api/agents/{pane_id}/misread", accessDevice, s.handleAgentMisread},
		route{"POST /api/agents/{pane_id}/input", accessDevice, s.handleAgentInput},
		route{"POST /api/agents/{pane_id}/held", accessDevice, s.handleHold},
		route{"POST /api/agents/{pane_id}/held/take", accessDevice, s.handleHeldTake},
		route{"POST /api/agents/{pane_id}/held/send", accessDevice, s.handleHeldSend},
		route{"POST /api/agents/{pane_id}/call", accessDevice, s.handleCall},
		route{"POST /api/call/end", accessDevice, s.handleCallEnd},
		route{"GET /api/spaces", accessDevice, s.handleSpaces},
		route{"GET /api/folders", accessDevice, s.handleFolders},
		route{"GET /api/folders/new", accessDevice, s.handleFolderNew},
		route{"POST /api/folders", accessDevice, s.handleFolderCreate},
		route{"POST /api/spaces", accessDevice, s.handleNewSpace},
		route{"POST /api/spaces/{id}/rename", accessDevice, s.handleSpaceRename},
		route{"POST /api/spaces/{id}/close", accessDevice, s.handleSpaceClose},
		route{"GET /api/spaces/{id}/worktrees", accessDevice, s.handleSpaceWorktrees},
		route{"POST /api/spaces/{id}/worktrees/open", accessDevice, s.handleWorktreeOpen},
		route{"POST /api/spaces/{id}/worktree/remove", accessDevice, s.handleWorktreeRemove},
		route{"GET /api/spaces/{id}/commands", accessDevice, s.handleSpaceCommands},
		route{"POST /api/spaces/{id}/commands", accessDevice, s.handleSaveCommand},
		route{"PUT /api/spaces/{id}/commands/{cid}", accessDevice, s.handleSaveCommand},
		route{"DELETE /api/spaces/{id}/commands/{cid}", accessDevice, s.handleDeleteCommand},
		route{"POST /api/spaces/{id}/commands/{cid}/run", accessDevice, s.handleRunCommand},
		route{"POST /api/spaces/{id}/run", accessDevice, s.handleRunLine},
		route{"POST /api/agents", accessDevice, s.handleNewAgent},
		route{"GET /api/agents/earlier", accessDevice, s.handleEarlier},
		route{"POST /api/agents/reopen", accessDevice, s.handleReopen},
		route{"POST /api/agents/search", accessDevice, s.handleChatSearch},
		route{"GET /api/usage/kinds", accessDevice, s.handleUsageKinds},
		route{"POST /api/usage/{kind}", accessDevice, s.handleUsage},
		route{"POST /api/agents/{pane_id}/seen", accessDevice, s.handleAgentSeen},
		route{"POST /api/agents/{pane_id}/pin", accessDevice, s.handleAgentPin},
		route{"POST /api/agents/{pane_id}/put-away", accessDevice, s.handlePutAway},
		route{"POST /api/agents/{pane_id}/later", accessDevice, s.handleLater},
		route{"POST /api/spaces/{id}/mute", accessDevice, s.handleSpaceMute},
		route{"POST /api/agents/{pane_id}/rename", accessDevice, s.handleAgentRename},
		route{"POST /api/agents/{pane_id}/interrupt", accessDevice, s.handleAgentInterrupt},
		route{"POST /api/agents/{pane_id}/close", accessDevice, s.handleAgentClose},
		route{"POST /api/agents/{pane_id}/attachments", accessDevice, s.handleAttachment},
		route{"POST /api/attachments", accessDevice, s.handleAttachment},
		route{"GET /api/agents/{pane_id}/plan", accessDevice, s.handleAgentPlan},
		route{"GET /api/agents/{pane_id}/running", accessDevice, s.handleAgentRunning},
		route{"GET /api/agents/{pane_id}/changes", accessDevice, s.handleChanges},
		route{"POST /api/agents/{pane_id}/code-state", accessDevice, s.handleCodeState},
		route{"GET /api/agents/{pane_id}/changes/{path...}", accessDevice, s.handleChangeDiff},
		route{"GET /api/agents/{pane_id}/files", accessDevice, s.handleFilesList},
		route{"GET /api/agents/{pane_id}/files/{path...}", accessDevice, s.handleFileRead},
		route{"GET /api/spaces/{id}/files", accessDevice, s.handleFilesList},
		route{"GET /api/spaces/{id}/files/{path...}", accessDevice, s.handleFileRead},
		route{"GET /api/events", accessDevice, s.handleEventsTail},
		route{"GET /api/conversation", accessDevice, s.handleConversation},
		route{"POST /api/conversation/reset", accessDevice, s.handleConversationReset},
		route{"POST /api/utterance", accessDevice, s.handleUtterance},
		route{"POST /api/turn", accessDevice, s.handleTurn},
		route{"GET /api/voice/providers", accessDevice, s.handleVoiceProviders},
		route{"PUT /api/voice/provider", accessDevice, s.handleSetVoiceProvider},
		route{"GET /api/brain/models", accessDevice, s.handleBrainModels},
		route{"PUT /api/brain/model", accessDevice, s.handleSetBrainModel},
		route{"PUT /api/herdr/backend", accessDevice, s.handleHerdrBackend},
		route{"GET /api/settings", accessDevice, s.handleGetSettings},
		route{"PUT /api/settings", accessDevice, s.handlePutSettings},
		route{"POST /api/pending/cancel", accessDevice, s.handleCancel},
		route{"POST /api/pending/answer", accessDevice, s.handlePendingAnswer},
		route{"GET /api/pending/{id}/edit", accessDevice, s.handlePendingEdit},
		route{"POST /api/push/register", accessDevice, s.handlePushRegister},
		route{"DELETE /api/push/register", accessDevice, s.handlePushUnregister},
		route{"POST /api/push/activity", accessDevice, s.handlePushActivity},
		route{"DELETE /api/push/activity", accessDevice, s.handlePushActivityEnd},
		route{"POST /api/push/activity-start", accessDevice, s.handlePushActivityStart},
		route{"DELETE /api/push/activity-start", accessDevice, s.handlePushActivityStartEnd},
		route{"GET /api/push/status", accessDevice, s.handlePushStatus},
		route{"POST /api/feedback", accessDevice, s.handleFeedback},
		route{"GET /api/factory/projects", accessDevice, s.handleFactoryView("projects")},
		route{"GET /api/factory/agents", accessDevice, s.handleFactoryAgents},
		route{"POST /api/factory/projects/check", accessDevice, s.handleFactoryOwner("check")},
		route{"POST /api/factory/projects/start", accessDevice, s.handleFactoryOwner("start")},
		route{"POST /api/factory/projects/stop", accessDevice, s.handleFactoryOwner("stop")},
		route{"POST /api/factory/projects/{id}/say", accessDevice, s.handleFactorySay},
		route{"GET /api/factory/projects/{id}/graph", accessDevice, s.handleFactoryView("graph")},
		route{"GET /api/factory/projects/{id}/log", accessDevice, s.handleFactoryView("log")},
		route{"GET /api/factory/settings", accessDevice, s.handleFactorySettings},
		route{"GET /api/factory/projects/{id}/settings", accessDevice, s.handleFactorySettings},
		route{"POST /api/factory/projects/{id}/settings", accessDevice, s.handleFactorySettings},
		route{"GET /api/factory/asks", accessDevice, s.handleFactoryAsks},
		route{"POST /api/factory/asks/{id}/answer", accessDevice, s.handleFactoryAskAnswer},
		route{"GET /api/plans", accessDevice, s.handlePlanList},
		route{"GET /api/plans/{id}", accessDevice, s.handlePlan("read")},
		route{"POST /api/plans/{id}/check", accessDevice, s.handlePlan("check")},
		route{"POST /api/plans/{id}/start", accessDevice, s.handlePlan("start")},
		route{"POST /api/plans/{id}/decline", accessDevice, s.handlePlan("decline")},
		route{"POST /api/plans/{id}/files", accessDevice, s.handlePlanFile},
		route{"DELETE /api/plans/{id}/files/{n}", accessDevice, s.handlePlanFile},
		route{"GET /api/projects", accessDevice, s.projectRead(s.handleProjects)},
		route{"POST /api/projects", accessDevice, s.projectOwner(s.handleProjectCreate)},
		route{"GET /api/projects/{id}", accessDevice, s.projectRead(s.handleProject)},
		route{"GET /api/projects/{id}/chat", accessDevice, s.projectRead(s.handleProjectChat)},
		route{"GET /api/projects/{id}/chat/image", accessDevice, s.projectRead(s.handleProjectImage)},
		route{"POST /api/projects/{id}/say", accessDevice, s.projectOwner(s.handleProjectSay)},
		route{"POST /api/projects/{id}/stop", accessDevice, s.handleProjectAct(projects.ActStop)},
		route{"POST /api/projects/{id}/continue", accessDevice, s.handleProjectAct(projects.ActContinue)},
		route{"POST /api/projects/{id}/lead", accessDevice, s.handleProjectAct(projects.ActLead)},
		route{"POST /api/projects/{id}/settings", accessDevice, s.handleProjectAct(projects.ActSettings)},
		route{"POST /api/projects/{id}/archive", accessDevice, s.handleProjectAct(projects.ActArchive)},
		route{"POST /api/projects/{id}/opened", accessDevice, s.handleProjectAct(projects.ActOpened)},
		route{"POST /api/projects/{id}/decisions/{n}", accessDevice, s.handleProjectAct(projects.ActDecide)},
		route{"POST /api/projects/{id}/suggestions/{n}/start", accessDevice, s.handleProjectAct(projects.ActSuggestStart)},
		route{"POST /api/projects/{id}/notes", accessDevice, s.handleProjectAct(projects.ActNote)},
		route{"POST /api/projects/{id}/notes/{n}", accessDevice, s.handleProjectAct(projects.ActNotePin)},
		route{"DELETE /api/projects/{id}/notes/{n}", accessDevice, s.handleProjectAct(projects.ActNoteDelete)},
		route{"POST /api/projects/{id}/threads/{t}/stop", accessDevice, s.handleProjectAct(projects.ActThreadStop)},
		route{"POST /api/projects/{id}/threads/{t}/close", accessDevice, s.handleProjectAct(projects.ActThreadClose)},
		route{"GET /api/assistants", accessDevice, s.handleAssistants("read")},
		route{"POST /api/assistants/open", accessDevice, s.handleAssistants("open")},
		route{"POST /api/assistants/not-now", accessDevice, s.handleAssistants("not-now")},
		route{"DELETE /api/assistants/{id}", accessDevice, s.handleAssistants("disconnect")},
		route{"POST /api/pair/browser-code", accessDevice, s.handleBrowserCode},

		// This computer only: pairing, debug and internal routes.
		route{"GET /api/pair", accessLoopback, s.handlePair},
		route{"GET /api/pair/qr.svg", accessLoopback, s.handlePairQR},
		route{"GET /api/pair/qr.json", accessLoopback, s.handlePairQRJSON},
		route{"GET /api/devices", accessLoopback, s.handleDevices},
		route{"PATCH /api/devices/{id}", accessSetup, s.handleDeviceRename},
		route{"DELETE /api/devices/{id}", accessSetup, s.handleDeviceRevoke},
		route{"POST /api/devices/disconnect-all", accessSetup, s.handleDisconnectAll},
		route{"POST /api/devices/reset-pairing", accessSetup, s.handleResetPairing},
		route{"POST /api/inject/blocked", accessLoopback, s.handleInjectBlocked},
		route{"POST /api/inject/pane", accessLoopback, s.handleInjectPane},
		route{"POST /api/inject/done", accessLoopback, s.handleInjectDone},
		route{"POST /api/inject/state", accessLoopback, s.handleInjectState},
		route{"POST /api/inject/screen", accessLoopback, s.handleInjectScreen},
		route{"POST /api/inject/remove", accessLoopback, s.handleInjectRemove},
		route{"POST /api/herdr/event", accessLoopback, s.handleHerdrEvent},
		route{"POST /api/prompts/reload", accessLoopback, s.handleReloadPrompts},
		route{"GET /api/voice/system_prompt", accessLoopback, s.handleSystemPrompt},
		route{"GET /api/brain/transcript", accessLoopback, s.handleBrainTranscript},
		route{"GET /api/brain/context", accessLoopback, s.handleBrainContext},
		route{"GET /api/brain/system_prompt", accessLoopback, s.handleBrainSystemPrompt},
		route{"GET /api/context/brain", accessLoopback, s.handleContextBrain},
		route{"GET /api/context/voice", accessLoopback, s.handleContextVoice},
		route{"GET /api/context/timeline", accessLoopback, s.handleContextTimeline},
		route{"GET /api/factory/status", accessLoopback, s.handleFactoryView("status")},
		route{"POST /api/factory/start", accessLoopback, s.handleFactory("start")},
		route{"POST /api/factory/stop", accessLoopback, s.handleFactory("stop")},
		route{"POST /api/factory/setting", accessLoopback, s.handleFactory("setting")},
		route{"POST /api/factory/report", accessLoopback, s.handleFactory("report")},
		route{"POST /api/projects/report", accessLoopback, s.projectRead(s.handleProjectReport)},
		route{"POST /mcp", accessSetup, s.handleMCP},
	)
	setup, err := s.setupRoutes()
	if err != nil {
		return nil, err
	}
	t = append(t, setup...)
	if s.deps.DevTestdataDir != "" {
		t = append(t, route{"GET /testdata/{name}", accessLoopback, func(w http.ResponseWriter, r *http.Request) {
			s.serveFixture(w, r, s.deps.DevTestdataDir, ".wav", "audio/wav")
		}})
		if s.deps.DevBrainDir != "" {
			t = append(t, route{"GET /testdata/brain/{name}", accessLoopback, func(w http.ResponseWriter, r *http.Request) {
				s.serveFixture(w, r, s.deps.DevBrainDir, ".jsonl", "application/x-ndjson")
			}})
		}
	}
	return t, nil
}

// serveFixture serves one fixture by base name from dir (dev mode only).
// Only plain names with the given extension are accepted, so nothing
// outside the directory is reachable.
func (s *Server) serveFixture(w http.ResponseWriter, r *http.Request, dir, ext, ctype string) {
	name := r.PathValue("name")
	if name != filepath.Base(name) || !strings.HasSuffix(name, ext) || strings.HasPrefix(name, ".") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", ctype)
	http.ServeFile(w, r, filepath.Join(dir, name))
}

// staticRoutes serves /<name> (index.html) and /<name>/* from the
// embedded FS, with access a.
func (s *Server) staticRoutes(name string, a access) ([]route, error) {
	sub, err := fs.Sub(static.FS, name)
	if err != nil {
		return nil, fmt.Errorf("web: embedded %s: %w", name, err)
	}
	files := http.FileServerFS(sub)
	serve := func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path // no folder listings (static has no index.html) and no test files
		if strings.HasSuffix(p, "/") && (p != "/" || name == "static") || strings.Contains(p, "testdata") || strings.HasSuffix(p, ".test.mjs") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	}
	return []route{
		{"GET /" + name, a, func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = "/"
			serve(w, r)
		}},
		{"GET /" + name + "/", a, http.StripPrefix("/"+name, http.HandlerFunc(serve)).ServeHTTP},
	}, nil
}

// OnVoiceEvent forwards a voice session event to the connected browser
// (status, transcript, flush, error). The daemon's event fan-out calls it
// for every event; the supervisor gets the same events separately.
func (s *Server) OnVoiceEvent(ev voice.Event) { s.hub.onVoiceEvent(ev) }

// audioChunker is implemented by voice sessions that stamp outbound
// audio chunks with an interrupt epoch so an in-flight chunk cannot
// overtake a flush.
type audioChunker interface {
	AudioChunks() <-chan voice.AudioChunk
}

// Run pumps model audio to the browser until ctx ends or the session's
// Audio channel closes. It returns immediately when there is no voice
// session.
func (s *Server) Run(ctx context.Context) {
	if s.deps.Voice == nil {
		return
	}
	if ac, ok := s.deps.Voice.(audioChunker); ok {
		chunks := ac.AudioChunks()
		for {
			select {
			case <-ctx.Done():
				return
			case chunk, ok := <-chunks:
				if !ok {
					return
				}
				s.hub.sendAudioChunk(chunk)
			}
		}
	}
	audio := s.deps.Voice.Audio()
	for {
		select {
		case <-ctx.Done():
			return
		case chunk, ok := <-audio:
			if !ok {
				return
			}
			s.hub.sendAudio(chunk)
		}
	}
}

// Listen binds addr (host:port; ":0" picks a free port). Addr() is valid
// afterwards.
//
// A specific non-loopback address (web.bind set to one LAN IP) also gets a
// loopback listener on the same port: plain HTTP is served to loopback
// only, so the CLI (`status`, `open`, `pair`) and the setup page reach the
// daemon at 127.0.0.1 whatever the bind.
func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("web: listen %s: %w", addr, err)
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		if ip := net.ParseIP(host); ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() {
			_, port, _ := net.SplitHostPort(ln.Addr().String())
			lo, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
			if err != nil {
				_ = ln.Close()
				return fmt.Errorf("web: listen 127.0.0.1:%s next to %s: %w", port, addr, err)
			}
			ln = newMergedListener(ln, lo)
		}
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	return nil
}

// Addr returns the bound address ("" before Listen).
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Port returns the bound TCP port once Listen has succeeded, else 0.
func (s *Server) Port() int {
	if addr := s.Addr(); addr != "" {
		if _, p, err := net.SplitHostPort(addr); err == nil {
			if n, err := strconv.Atoi(p); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

// Serve serves on the listener from Listen until ctx ends, then shuts
// down gracefully with the given drain timeout (SSE and WS clients are
// told to go away first).
func (s *Server) Serve(ctx context.Context, drain time.Duration) error {
	s.mu.Lock()
	ln := s.ln
	s.mu.Unlock()
	if ln == nil {
		return errors.New("web: Serve before Listen")
	}
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	capped := &capListener{Listener: ln, max: maxRemoteConns, onRefuse: func(remote string) {
		s.log.Log(logSource, "web.conn.refused", "", map[string]any{"remote": remote, "reason": "too_many_connections"})
	}}
	s.mu.Lock()
	s.conns = capped
	s.mu.Unlock()
	s.maintainTLS()
	sl := newSniffListener(capped, s.deps.TLS.TLSConfig(), sniffTimeout)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(sl) }()
	go s.watchActivities(ctx)
	go s.watchCode(ctx, s.deps.Log.Tap(codeTapBuffer))
	go s.watchTLS(ctx)
	go s.watchTailscale(ctx)
	go s.watchPlanFiles(ctx)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	close(s.closing)
	if s.deps.Calls != nil {
		s.deps.Calls.Close() // first, so that the client is told why the call ends
	}
	s.hub.shutdown("shutdown")
	shutCtx, cancel := context.WithTimeout(context.Background(), drain)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		_ = srv.Close()
		return err
	}
	return nil
}

// handler is the routed mux behind the guard (sniff.go); a person sees its
// errors as a page (errorpage.go).
func (s *Server) handler() http.Handler { return pageErrors(s.guard(s.mux)) }

// writeJSON encodes v with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// writeError answers {"error": msg}.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// readJSON decodes a bounded JSON body into v.
func readJSON(r *http.Request, v any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return errors.New("empty body")
	}
	return json.Unmarshal(body, v)
}
