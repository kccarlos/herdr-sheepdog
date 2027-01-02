package supervisor

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// logSource is the source field of every event this package logs.
const logSource = "supervisor"

// Herdr is the subset of *herdr.Client the Supervisor needs.
type Herdr interface {
	Read(ctx context.Context, paneID string, source herdr.ReadSource, lines int) (herdr.ReadResult, error)
	Prompt(ctx context.Context, paneID, text string) (herdr.AgentInfo, error)
	SendKeys(ctx context.Context, paneID string, keys ...string) error
	Interrupt(ctx context.Context, paneID string) error
	ListAgents(ctx context.Context) ([]herdr.AgentInfo, error)
}

var _ Herdr = (*herdr.Client)(nil)

// Pusher delivers spoken text (or silent context) to the voice session;
// voice.Session satisfies it.
type Pusher interface {
	Push(text string, u voice.Urgency) error
}

// Listener is a Pusher that knows whether anyone can hear a spoken line
// now: a /ws client is attached to the voice session (voice.Switcher).
// A Pusher without it (--voice=off) is taken to always have one.
type Listener interface {
	HasListener() bool
}

// TagPusher is a Pusher that carries a tag onto the voice.push event it
// logs — answers_job, the investigation whose answer this push is, which
// the Conversation view links back to the acknowledgement. A Pusher
// without it still speaks the line; only the tag is lost.
type TagPusher interface {
	Pusher
	PushTagged(text string, u voice.Urgency, tags map[string]any) error
}

// Querier is the read-only CLI query tool of plan §3.5 (WP4). workspace
// is the agent's working directory; the result is raw text the orchestrator
// reads through its run_cli tool. nil means there is no such tool.
type Querier interface {
	Query(ctx context.Context, workspace, question string) (string, error)
}

// Config tunes the Supervisor; zero values take the defaults.
// DefaultReplyWait is brain.reply_wait_s's default: above the utterance
// budget (25 s) plus the final answer-only grace (3 s), so the orchestrator's
// answer is the to_supervisor call's own result. The 2026-10-03 A/B
// (dev/research/reply-as-function-response-2026-10-03.md) measured it
// against the old 2 s: no answer relayed back as the user's words
// (7 of 147 before), no Chinese answer lost (6 of 36 before), pass rate
// and latency unchanged.
const DefaultReplyWait = 30 * time.Second

type Config struct {
	// PendingTTL is how long a send_instruction pending action stays
	// cancellable (default 120 s). An answer_prompt has no clock: it
	// lives while its pane is blocked at the same prompt (pending.go).
	PendingTTL time.Duration
	// SessionsFresh is how long a look at the sessions in a terminal counts
	// (default 2 s).
	SessionsFresh time.Duration
	// BrainOffReason is why there is no orchestrator, as the app found it
	// ("--brain=off", "brain.enabled=false", "no ANTHROPIC_API_KEY", …);
	// the no-orchestrator answer tells the voice (noBrainDetail). Empty when
	// there is one, or the reason is not known.
	BrainOffReason string
	// ExpiryTick is the period of the expiry check in Run (default 1 s).
	ExpiryTick time.Duration
	// ReadLines is how many recent lines a pane read asks for (default
	// 200: enough to see an agent's final message above its status bar).
	ReadLines int
	// DataDir is where notes.jsonl is appended; empty keeps notes in the
	// state table only.
	DataDir string
	// Chattiness is the initial push policy ("quiet" | "normal" | "chatty",
	// default normal); the session's runtime choice, when one was made,
	// wins over it.
	Chattiness string
	// RecentWindow is how recently the user must have dealt with an agent
	// for the normal level to announce its finish (default 30 min).
	RecentWindow time.Duration
	// PromiseTTL is how long an open promise waits for its event before
	// it expires silently (default 2 h).
	PromiseTTL time.Duration
	// CancelWindow is how soon after an instruction went to a working
	// agent a stop still interrupts it (default 30 s, dev/reference/roles.md
	// "Stop" phase 3).
	CancelWindow time.Duration
	// RepromptPoll is how long the post-answer poll watches a pane after
	// keys go to it, in case it is already showing a different prompt
	// within herdr's own poll window with no state change in between
	// (dev/reference/roles.md "blocked -> blocked is a block", reprompt.go). Zero
	// (the default) turns the poll off: production always sets
	// supervisor.reprompt_poll_s (10 s); a test that does not exercise
	// this feature never spawns its goroutine.
	RepromptPoll time.Duration
	// RepromptPollInterval is the poll's cadence (default 1 s; tests
	// only — not in docs/config.md, the design fixes it at 1 s).
	RepromptPollInterval time.Duration
	// Debounce is how long an agent must be at rest before its held message
	// goes (heldmessage.go): config debounce_ms, the watcher's own pause
	// against flicker (default 3 s).
	Debounce time.Duration
	// SnapshotInterval is how often the reconciler (reprompt.go) sweeps
	// every blocked pane for a prompt the poll's window closed on or one
	// that appeared while the daemon was down (default 30 s: the same
	// cadence as the herdr Watcher's own session.snapshot diff, config
	// snapshot_interval_s, though the two loops are not the same one).
	SnapshotInterval time.Duration
	// InvestigateMax is the sanity ceiling of one background
	// investigation — the only time limit on its answer (default 600 s,
	// dev/reference/roles.md "Investigations and explanations").
	InvestigateMax time.Duration
	// InvestigateSessionTTL is how long a finished investigation's
	// sub-agent session stays resumable; a follow-up past it starts cold
	// with the previous answer prepended (default 1 h).
	InvestigateSessionTTL time.Duration
	// AnnounceWait is how long a block waits for the orchestrator's announce turn
	// before the daemon's own code sentence (the parsed prompt) is spoken
	// (default 2 s, brain.announce_wait_s). Past it the orchestrator's line is
	// dropped unless it says the user must act (dev/reference/roles.md
	// "Pushes"). A finish does not use it: a finish is not urgent and
	// waits for the turn's own budget. Negative waits for the turn's own
	// timeout on a block too.
	AnnounceWait time.Duration
	// ReplyWait is how long a to_supervisor call waits for the orchestrator's
	// reply before it returns a silent pending result and the reply is
	// pushed when it lands (default DefaultReplyWait, brain.reply_wait_s;
	// reply.go). Above the utterance budget, the reply is the tool
	// result (Gemini: the late function response) unless the user
	// barges in, the connection goes or the page leaves, which push it
	// (dev/research/reply-as-function-response-2026-10-03.md). Negative
	// waits for the whole turn under the call's own context, so a barge-in
	// cancels the turn (--voice=off, brain-test).
	ReplyWait time.Duration
	// RepeatWindow is how long an unchanged roster sentence counts as
	// "already reported" (default 60 s, supervisor.repeat_window_s,
	// dev/archive/history/issues-2026-09-18.md "Smaller items"): a status question
	// inside it gets a context note the orchestrator can use to say "no change
	// since I last checked" instead of repeating the roster; with no
	// orchestrator, the code fallback sentence itself is prefixed that way.
	RepeatWindow time.Duration
	// AuthoriseWindow is how recent a user input must be to authorise
	// answering a worker's approval prompt (default 30 s,
	// supervisor.authorise_window_s, dev/reference/roles.md "The one rail";
	// inputs.go).
	AuthoriseWindow time.Duration
	// ProjectRoots are where a new agent may be started (spawn.go,
	// supervisor.project_roots): their immediate subdirectories are the
	// candidates, and any directory inside one is allowed.
	ProjectRoots []string
	// OpenFolder is the command that, with a folder after it, opens that
	// folder in the herdr in use (userDirError).
	OpenFolder string
	// ProtectedDirs are directories whose agents are closed only when
	// the orchestrator says the user named that very agent (close.go): the
	// daemon's own working directory, where the user's orchestrator
	// session works.
	ProtectedDirs []string
	// OwnPane is the herdr pane the daemon itself runs in (its
	// HERDR_PANE_ID), "" when none; it is protected like ProtectedDirs.
	OwnPane string
	// Brain, when set, is the one model that decides and phrases
	// (dev/reference/roles.md); without it the daemon speaks code sentences and
	// sends nothing. New attaches the Supervisor as its Host.
	Brain *brain.Brain
	// Notifier, when set, gets one phone notification per announced
	// event that needs the user or is owed to them (notify.go), and the plain
	// finishes (finishes.go), whether or not a voice client is attached.
	Notifier Notifier
	// Marker keeps the agents' seen and pinned marks (attention.go); nil
	// leaves /api/state without an attention field and the seen and pin
	// routes unavailable.
	Marker herdr.Marker
	// Mutes is the set of muted spaces (attention.Mutes). Nil mutes
	// nothing; with nothing muted every decision is what it was before
	// mutes existed.
	Mutes *attention.Mutes
	// Rows is what the user put off or put away (later.go); nil leaves both
	// unavailable.
	Rows *attention.Rows
	// Factory is the optional factory engine bridged into supervisor asks and
	// owner voice start/stop commands (design.md 12.3).
	Factory Factory
	// Now overrides the clock (tests).
	Now func() time.Time
	// WorkerLog reads the workers' own session transcripts for the work
	// journal (journal.go); default the real ~/.claude and ~/.codex.
	WorkerLog *workerlog.Reader
	// Redactor masks worker excerpts before they enter the persisted journal.
	Redactor *redact.Redactor

	chattiness Chattiness // parsed Chattiness

	// inputGrace is how long a to_supervisor call with no fresh user
	// input waits for one (default inputGraceDefault; negative does not
	// wait). Not a knob: only tests change it (inputs.go).
	inputGrace time.Duration
	// relayAfter is how long a user utterance may go unanswered
	// before the daemon relays it itself (default relayUnansweredAfter;
	// negative never relays). Not a knob: only tests change it
	// (relay.go).
	relayAfter time.Duration
	// namesDebounce is how long the names line waits for the roster to
	// settle (default namesDebounceDefault; negative pushes it at once).
	// Not a knob: only tests change it (names.go).
	namesDebounce time.Duration
	// bareAnswers turns the old bare-answer fast path back on with a
	// orchestrator (a bare "yes"/"no"/"option two" sent as keys without it).
	// Only the test harness sets it: since dual-brain ablation G4 a
	// daemon with an orchestrator leaves every reading of the user's words
	// to the orchestrator; a brain-less one keeps the fast path.
	bareAnswers bool
	// editReadFor is how long a change is read (default 1 s; tests shorten it).
	editReadFor time.Duration
	// interruptCheck is how long the orchestrator's interrupt waits for the
	// pane to leave working after each Ctrl-C (default
	// interruptCheckDefault). Not a knob: only tests change it
	// (brainhost.go, Interrupt).
	interruptCheck time.Duration
	// tickWait is how long a key of an answer with several ticks may take to
	// show on the screen (ticks.go); only tests change it.
	tickWait time.Duration
}

func (c Config) withDefaults() Config {
	if c.PendingTTL == 0 {
		c.PendingTTL = 120 * time.Second
	}
	if c.SessionsFresh == 0 {
		c.SessionsFresh = sessionsFresh
	}
	if c.ExpiryTick == 0 {
		c.ExpiryTick = time.Second
	}
	if c.ReadLines == 0 {
		c.ReadLines = 200
	}
	if c.Chattiness == "" {
		c.Chattiness = string(Chatty)
	}
	if c.RecentWindow == 0 {
		c.RecentWindow = 30 * time.Minute
	}
	if c.PromiseTTL == 0 {
		c.PromiseTTL = 2 * time.Hour
	}
	if c.CancelWindow == 0 {
		c.CancelWindow = 30 * time.Second
	}
	if c.RepromptPollInterval == 0 {
		c.RepromptPollInterval = defaultRepromptPollInterval
	}
	if c.Debounce == 0 {
		c.Debounce = 3 * time.Second
	}
	if c.SnapshotInterval == 0 {
		c.SnapshotInterval = 30 * time.Second
	}
	if c.AnnounceWait == 0 {
		c.AnnounceWait = 2 * time.Second
	}
	if c.ReplyWait == 0 {
		c.ReplyWait = DefaultReplyWait
	}
	if c.RepeatWindow == 0 {
		c.RepeatWindow = 60 * time.Second
	}
	if c.AuthoriseWindow == 0 {
		c.AuthoriseWindow = 30 * time.Second
	}
	if c.inputGrace == 0 {
		c.inputGrace = inputGraceDefault
	}
	if c.relayAfter == 0 {
		c.relayAfter = relayUnansweredAfter
	}
	if c.namesDebounce == 0 {
		c.namesDebounce = namesDebounceDefault
	}
	if c.tickWait == 0 {
		c.tickWait = tickWaitDefault
	}
	if c.interruptCheck == 0 {
		c.interruptCheck = interruptCheckDefault
	}
	if c.InvestigateMax == 0 {
		c.InvestigateMax = 600 * time.Second
	}
	if c.InvestigateSessionTTL == 0 {
		c.InvestigateSessionTTL = time.Hour
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.WorkerLog == nil {
		c.WorkerLog = workerlog.New(workerlog.Options{})
	}
	return c
}

// Supervisor is safe for concurrent use: tool handlers, HandleTransition,
// OnVoiceEvent and Run may all run at once. One mutex orders every change
// to the pending slot and the briefing cache; model calls, pane reads and
// herdr sends happen outside it, with per-pane send locks ordering writes
// to the same pane so an answer, a stop and an instruction cannot interleave.
type Supervisor struct {
	// attMu guards attLast, the attention each pane's last agent.attention
	// event reported; idxMu guards idx, the folder index the mute check
	// uses (attention.go).
	attMu   sync.Mutex
	attLast map[string]AgentAttention
	held    map[string]bool // question ids held out of the pending slot (holdQuestion)
	missMu  sync.Mutex
	idxMu   sync.Mutex
	idx     *folderIndex
	missAt  time.Time

	// noProcessInfo is latched once an older herdr rejects pane.process_info
	// as an unknown method, so later transitions fall back to agent_session
	// without repeating the RPC.
	noProcessInfo atomic.Bool

	finishes finishNews  // finishes.go
	running  runningSeen // running.go

	projects projectSide // projects.go
	call     callSide    // call.go

	// sendMu guards paneSends. Each pane's mutex serializes write RPCs
	// (Prompt, SendKeys, Interrupt) on that pane without holding s.mu
	// across socket I/O. Lock order: paneSend(paneID) before s.mu.
	sendMu    sync.Mutex
	paneSends map[string]*paneLock

	// sends is each pane's in-flight Prompt (guarded by s.mu), so the
	// stop procedure can abort it instead of waiting out its timeout.
	sends map[string]*inflightSend

	sessions sessionList // (sessions.go)

	// ended is the list of ended agents once endedRead, reopening the ones a
	// tap is opening (ended.go), openedEarlier when a tap opened an earlier
	// conversation (earlier.go); all under endedMu.
	endedMu    sync.Mutex
	ended      []EndedAgent
	endedRead  bool
	reopening  map[string]bool
	phoneShell func(paneID string) bool
	typingShut func(paneID string) bool // heldmessage.go

	openedEarlier map[string]time.Time

	store   *state.Store
	herdr   Herdr
	querier Querier
	// investigator is the querier's background half, when it has one
	// (investigate.go); nil refuses investigations.
	investigator Investigator
	pusher       Pusher
	log          logging.Logger
	cfg          Config
	brain        *brain.Brain // nil: code sentences only

	mu            sync.Mutex
	briefing      string               // cached sentence; "" means recompute
	briefingPanes []string             // panes the cached sentence names
	briefingAt    time.Time            // when the cached sentence was composed
	seq           uint64               // pending action ids
	leftPrompt    map[string]time.Time // pane -> when it left a prompt for an unknown state, still listed
	userStops     map[string]time.Time // pane -> when the user closed it or pressed a stop key (finishes.go)
	interrupted   map[string]time.Time // pane -> when cancel sent Ctrl-C (suppresses the next "finished")
	lastSubject   string               // pane most recently spoken about (last push subject or tool target)
	mentioned     map[string]time.Time // pane -> when a spoken briefing last named it
	lastPrompt    map[string]string    // pane -> signature of the last answer_prompt built for it (reprompt.go)
	rekeyed       map[string]uint64    // question ID -> inputSeq when its keys last changed (rekeyLocked)
	utterance     *inflightUtterance   // the to_supervisor call in flight (stop.go phases 1 and 2)
	// declined is the last prompt the user declined per pane, for
	// the menu guard (tools.go, menuOnScreen).
	declined map[string]declineMark
	// eventIDs is each pane's latest worker event id (links.go): the
	// announce turn and pushes about that event carry it, so the Context
	// tab links them to the orchestrator's worker_event message.
	eventIDs map[string]string
	// eventLines are the spoken lines pushed about each worker event,
	// recent ones only (eventlines.go): the announce turn's facts and the
	// anti-loop cap.
	eventLines map[string][]eventLine
	// answeredPrompt is the id of each pane's last answer_prompt the
	// user answered (answerKeys): the announce facts tell "answered"
	// from "the agent left it" (eventlines.go).
	answeredPrompt map[string]string
	// investigating is the one running background job per pane
	// (investigate.go).
	investigating map[string]*liveInvestigation
	// names is the voice names line bookkeeping (names.go).
	names namesState
	// focus is the voice's current-focus line bookkeeping (focus.go).
	focus focusState
	// cards is the screen and the card store (cards.go).
	cards cardState

	// startedAt is when this run's Supervisor was built: openPromises
	// created before it are from an earlier run (promises.go,
	// announceStartupPromises).
	startedAt time.Time
	// startupAnnounced guards announceStartupPromises: it runs once, the
	// first time SetVoiceConnected(true) fires.
	startupAnnounced bool
	// lastBriefingText / lastBriefingAt are the roster sentence last
	// delivered to the user in a KindUtterance request, and when
	// (briefing.go's briefingRepeat, supervisor.repeat_window_s); reset
	// on any worker transition, pending change, promise change or
	// investigation event (invalidateBriefing and its callers).
	lastBriefingText string
	lastBriefingAt   time.Time

	// inputs is what the user actually said, typed or tapped, newest
	// last (inputs.go): the one rail reads these, never the voice model's
	// tool argument.
	inputs []*shepherdInput
	// inputSeq numbers every input (each voice fragment bumps it);
	// relayedSeq is its value when the last to_supervisor call was
	// accepted and pushSeq its value when the last spoken push was sent
	// to the voice model (EventPush, not when it was queued), so a call
	// with no input newer than both is the model's own. lastPush is that
	// push's text, for the self-relay check (inputs.go).
	inputSeq   uint64
	relayedSeq uint64
	pushSeq    uint64
	lastPush   string
	// sentPushes are the last few spoken pushes sent to the voice model,
	// oldest first: what the user had or had not heard when an
	// utterance began (heard.go).
	sentPushes []brain.PushedLine
	// promptHeard is whether the user has likely heard the open prompt's
	// announcement (buried.go).
	promptHeard promptHearing
	// told is which questions the user was told about, for the
	// displacement rail (displaced.go); reasks are its re-ask lines
	// waiting to be pushed once s.mu is released.
	told   toldState
	reasks []reask
	// acceptedSeq counts the user's requests the daemon took up: every
	// to_supervisor call claimInput accepted, and every tap. A late
	// utterance reply is stale once it moved on (reply.go). Unlike
	// relayedSeq it never moves for transcript fragments that trail the
	// same relay.
	acceptedSeq uint64
	// lastOutcome is what became of the newest utterance turn that
	// delivered (answered or fell back), and voiceSpokeAt when the voice
	// last said something of its own (not a push): a re-relay right
	// after either is told what happened, or retries a failed turn
	// (rerelay.go).
	lastOutcome  *relayOutcome
	voiceSpokeAt time.Time
	// unanswered are the user's questions that got no real answer, and
	// answeredRecs the utterances whose answers went to the voice last
	// (unanswered.go).
	unanswered   []unansweredQ
	answeredRecs []askedRec
	// replies tracks every background goroutine that may call the orchestrator
	// after the call that started it returned: detached utterance turns
	// and their late delivery (utterance.go, reply.go), the daemon's own relay
	// (relay.go) and investigation jobs with their delivery turn
	// (investigate.go). shutdown waits for it, so the orchestrator is never
	// closed under a turn; a test waits on it for a late reply to land.
	// Add only through track (or under s.mu with shut false).
	replies sync.WaitGroup
	// shut is set, under s.mu, once shutdown began: nothing new is
	// tracked in replies after it.
	shut bool
	// life is cancelled by shutdown: the parent of every detached orchestrator
	// turn, so none holds the daemon's drain for its full budget.
	life    context.Context
	endLife context.CancelFunc
	// inputWake is closed and replaced whenever an input arrives, for a
	// call waiting out inputGrace; graceWaiters counts active waits.
	inputWake    chan struct{}
	graceWaiters int
	// relay is the unanswered-utterance watch (relay.go).
	relay relayWatch
	// echo is what the voice is saying or just said, for the echo guard
	// (echo.go).
	echo echoWatch
	// promptSeenAt is when each pane's current prompt (lastPrompt's
	// signature) was first recorded, so a revived pending action keeps
	// the time the prompt really appeared (inputs.go).
	promptSeenAt map[string]time.Time
	// editSecret keys the names of changes (editSecretIn); editReads are
	// the questions whose change is being read, editReadFor for how long, and
	// editNotes the notification that stands for each pane's edits (edits.go).
	editSecret  []byte
	editReads   map[string]chan struct{}
	editReadFor time.Duration
	editNotes   map[string]editNote
	// spawns are when the last new agents were started (spawn.go's
	// rate cap).
	spawns []time.Time

	// wrapMu guards the spaces' wrap-up commands file (spaces.go);
	// wrapMem holds them without a data dir (tests).
	wrapMu  sync.Mutex
	wrapMem map[string][]WrapUp

	// conversationStartedAt is when the current conversation began: the
	// last reset, or startedAt (reset.go, GET /api/state).
	conversationStartedAt time.Time
	// resetConfirm is the "start a new conversation?" question waiting
	// for its confirm phrase (reset.go), nil when none is open.
	resetConfirm *resetConfirmState
	// resets counts "New conversation"s: a claim made before the latest
	// one starts no turn.
	resets uint64

	// journal is the work journal's own bookkeeping (journal.go).
	journal journalState

	factoryOpMu sync.Mutex // lock order: factoryOpMu -> s.mu -> factoryMu
	factoryMu   sync.Mutex
	factoryAsks []state.PendingAction
	factoryCh   <-chan factory.Change
}

// interruptGrace is how long after a user cancel a pane's working -> done
// is treated as "interrupted", not "finished".
const interruptGrace = 15 * time.Second

// New wires a Supervisor. store and h are required; orchestrator (Config.Brain),
// querier, pusher and log may be nil (nil orchestrator = code sentences only,
// nil pusher = no voice session, nil log discards).
func New(store *state.Store, h Herdr, querier Querier, pusher Pusher, log logging.Logger, cfg Config) (*Supervisor, error) {
	if store == nil || h == nil {
		return nil, errors.New("supervisor: store and herdr client are required")
	}
	if log == nil {
		log = logging.NopLogger{}
	}
	cfg = cfg.withDefaults()
	level, err := ParseChattiness(cfg.Chattiness)
	if err != nil {
		return nil, err
	}
	cfg.chattiness = level
	s := &Supervisor{store: store, herdr: h, querier: querier, pusher: pusher, log: log, cfg: cfg, brain: cfg.Brain, startedAt: cfg.Now(), conversationStartedAt: cfg.Now(),
		leftPrompt: map[string]time.Time{}, interrupted: map[string]time.Time{}, userStops: map[string]time.Time{}, mentioned: map[string]time.Time{}, lastPrompt: map[string]string{}, promptSeenAt: map[string]time.Time{}, inputWake: make(chan struct{}), investigating: map[string]*liveInvestigation{}}
	s.editSecret, s.editReadFor = editSecretIn(cfg.DataDir), cmp.Or(cfg.editReadFor, editReadFor)
	s.life, s.endLife = context.WithCancel(context.Background())
	for _, q := range store.Questions() {
		if q.Held {
			s.holdQuestion(q.ID)
		}
	}
	s.restoreRows()
	s.restoreTold()
	s.restoreEditNotes()
	s.restoreHeld()
	// A querier that can keep a sub-agent session backs the investigate
	// tool as well (investigate.go); one that cannot still answers
	// run_cli.
	if inv, ok := querier.(Investigator); ok {
		s.investigator = inv
	}
	s.restoreInvestigations()
	s.loadCards()
	if cfg.Mutes != nil {
		cfg.Mutes.OnExpire(s.muteExpired)
	}
	if cfg.Factory != nil {
		s.factoryCh = cfg.Factory.Changes()
	}
	if s.brain != nil {
		s.brain.SetHost(brainHost{s})
		// The orchestrator's notices about itself (a provider failing over and
		// over) are spoken like any daemon line, in the user's language.
		s.brain.SetNotifier(func(n brain.Notice) { s.push("", s.noticeText(n), voice.UrgencyIdle) })
		s.restorePromises()
		// The roster is loaded (state.Open ran before New), so the
		// system text is what the first turn sends: write the prompt
		// cache now, in the background, for a provider that needs it
		// (Anthropic; a no-op for the others).
		s.brain.WarmCache()
	}
	return s, nil
}

// Brain returns the attached orchestrator, or nil.
func (s *Supervisor) Brain() *brain.Brain { return s.brain }

// Run drives pending-action and promise expiry, and the reprompt
// reconciler, until ctx ends. It is optional for tests that call
// ExpirePending / ExpirePromises / reconcileReprompts directly.
func (s *Supervisor) Run(ctx context.Context) {
	expiry := time.NewTicker(s.cfg.ExpiryTick)
	defer expiry.Stop()
	reconcile := time.NewTicker(s.cfg.SnapshotInterval)
	defer reconcile.Stop()
	defer s.shutdown()
	// Once at startup, the roster is already loaded (state.Open ran
	// before New): catches a pane whose prompt changed while the daemon
	// was down, which no post-answer poll ever ran for.
	factoryCh := s.factoryCh
	if s.cfg.Factory != nil {
		if factoryCh == nil {
			factoryCh = s.cfg.Factory.Changes()
		}
		s.syncFactoryAsks()
	}
	s.reconcileReprompts(ctx)
	s.replies.Add(1)
	go func() { defer s.replies.Done(); s.warm() }()
	for {
		select {
		case <-ctx.Done():
			return
		case c, ok := <-factoryCh:
			if !ok {
				factoryCh = nil
			} else {
				s.handleFactoryChange(c)
			}
		case <-expiry.C:
			s.ExpirePending()
			s.ExpirePromises()
			s.remindBuriedPrompt()
			s.sendDueHeld()
			s.rowsTick(ctx)
			s.runningTick()
			s.sendDueFinishes()
		case <-reconcile.C:
			s.reconcileReprompts(ctx)
		}
	}
}

// shutdown ends the supervisor's background work and waits for it. The
// invariant it protects: no goroutine of the supervisor calls the orchestrator
// once Run has returned, because the daemon closes the orchestrator right
// after (app.go), and a turn racing Brain.Close is a data race on the
// orchestrator's after-turn WaitGroup (CI, PR #63). In order:
//   - nothing new is tracked, and no unanswered utterance is relayed
//     into a daemon going down;
//   - every detached turn's context ends (life), so a delivery turn
//     returns at once instead of after its full budget;
//   - the sub-agent of a running investigation dies with the daemon, so
//     nothing is left claiming an agent's one live slot;
//   - a user turn still running past its tool call is dropped: its
//     reply would have nobody to reach (utterance.go);
//   - then it waits for all of them (replies).
//
// Safe to call more than once (Run calls it; test harnesses call it in
// cleanup, before the orchestrator closes).
func (s *Supervisor) shutdown() {
	s.mu.Lock()
	s.shut = true
	s.mu.Unlock()
	s.stopNames()
	s.stopRelay()
	s.endLife()
	s.cancelInvestigations("shutdown")
	s.abandonUtterance()
	s.replies.Wait()
}

// track registers one background goroutine in replies, or reports false
// once shutdown began (the caller then does not start it). The goroutine
// calls s.replies.Done when it ends.
func (s *Supervisor) track() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shut {
		return false
	}
	s.replies.Add(1)
	return true
}

// paneSend returns the per-pane mutex that serializes herdr write RPCs
// (Prompt, SendKeys, Interrupt) on paneID. Acquire before s.mu, never while
// holding s.mu.
func (s *Supervisor) paneSend(paneID string) *paneLock {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.paneSends == nil {
		s.paneSends = map[string]*paneLock{}
	}
	m, ok := s.paneSends[paneID]
	if !ok {
		m = &paneLock{ch: make(chan struct{}, 1)}
		s.paneSends[paneID] = m
	}
	return m
}

// paneLock is a mutex whose wait can be abandoned: the stop procedure
// must not sit behind a send for the send's whole timeout.
type paneLock struct{ ch chan struct{} }

// Lock waits for the lock.
func (l *paneLock) Lock() { l.ch <- struct{}{} }

// Unlock releases it.
func (l *paneLock) Unlock() { <-l.ch }

// LockCtx waits for the lock or for ctx, whichever ends first; the lock
// is held only when it returns nil.
func (l *paneLock) LockCtx(ctx context.Context) error {
	select {
	case l.ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// inflightSend is a Prompt on its way to a pane: cancel aborts the RPC,
// utt is the utterance turn that owns it (nil when unowned), and byStop
// records that the stop procedure aborted it (so the send path leaves its
// pending action for the stop to settle).
type inflightSend struct {
	cancel context.CancelFunc
	utt    *inflightUtterance
	byStop bool
}

// beginSendLocked derives the context a pane's Prompt runs under and
// registers it so Stop can abort it. Caller holds s.mu and the pane's
// send lock; endSendLocked deregisters.
func (s *Supervisor) beginSendLocked(ctx context.Context, paneID string) (context.Context, *inflightSend) {
	sctx, cancel := context.WithCancel(ctx)
	f := &inflightSend{cancel: cancel, utt: utteranceOf(ctx)}
	if s.sends == nil {
		s.sends = map[string]*inflightSend{}
	}
	s.sends[paneID] = f
	return sctx, f
}

// endSendLocked deregisters f and reports whether Stop aborted it. Caller
// holds s.mu.
func (s *Supervisor) endSendLocked(paneID string, f *inflightSend) (byStop bool) {
	if s.sends[paneID] == f {
		delete(s.sends, paneID)
	}
	f.cancel()
	return f.byStop
}

// SetVoiceConnected records whether a voice session is attached
// (session.voice_connected, /api/state). Pushes are not gated on it —
// pushTagged hands them to the session regardless, which queues them
// while reconnecting (audit B3). The first time it turns on — a live
// connect event, or at once for --voice=off (dev/archive/history/roles-status.md) —
// it also runs announceStartupPromises, once per daemon run.
func (s *Supervisor) SetVoiceConnected(connected bool) {
	_ = s.store.UpdateSession(func(ss *state.Session) { ss.VoiceConnected = connected })
	if !connected {
		return
	}
	s.mu.Lock()
	already := s.startupAnnounced
	s.startupAnnounced = true
	s.mu.Unlock()
	if !already {
		s.announceStartupPromises()
	}
	s.announceFactoryAsks()
}

// OnVoiceEvent feeds voice session events: connection status maintains
// session.voice_connected, a resumed connection gets the briefing pushed
// silently so the model re-learns the situation (plan §6), the
// transcripts (the user's verbatim words, what the assistant said) go into
// the shepherd-input ledger (inputs.go) and the orchestrator's transcript, and
// tool calls, spoken pushes and the voice's own speech drive the
// unanswered-utterance watch (relay.go).
func (s *Supervisor) OnVoiceEvent(ev voice.Event) {
	switch e := ev.(type) {
	case voice.EventStatus:
		s.SetVoiceConnected(e.Status == voice.StatusConnected)
	case voice.EventResumed:
		s.pushBriefing()
	case voice.EventTranscript:
		if _, on := s.onHold(); on && e.Dir == voice.DirIn {
			return // words from before the call, and those count as used
		}
		if e.Cut != nil {
			// Not new speech: the client cut the last spoken run short,
			// and the orchestrator should remember only what was heard.
			if s.brain != nil {
				s.brain.SaidCut(e.Text, e.Cut.Full, e.Cut.HeardMs)
			}
			s.onAnswerCut(e.Cut, e.Text) // unanswered.go
			s.onToldCut(e.Cut, e.Text)   // displaced.go
			return
		}
		if e.Dir == voice.DirIn {
			s.heard(e.Text, e.Final)
			// names.go: a name the user used stays. Every fragment, since
			// Gemini rarely marks its input transcription final.
			s.noteNamesSaid(e.Text)
		} else {
			s.voiceSpoke(e.Text)
			if e.Final {
				s.noteNamesSaid(e.Text) // names.go: what the user was told
			}
		}
		if s.brain != nil {
			if e.Dir == voice.DirIn {
				s.brain.Heard(e.Text, e.Final)
			} else {
				s.brain.Said(e.Text, e.Final)
			}
		}
	case voice.EventTurnComplete:
		s.closeVoiceInput()
		s.pushSpoken(false)
		s.mu.Lock()
		s.notePushTurnDoneLocked()
		s.mu.Unlock()
		s.voiceStopped()
		s.promptTurnDone() // buried.go
		if s.brain != nil {
			s.brain.TurnComplete()
		}
		// The voice's turn is over: the focus of the reply it just
		// spoke goes in as context for the follow-up (focus.go).
		s.flushFocus()
	case voice.EventToolCall:
		// The voice took up whatever was said: no daemon relay for it
		// (relay.go).
		s.toolCalled()
	case voice.EventPush:
		if e.Urgency != voice.UrgencySilent {
			// Sent to the model now, not when it was queued: only from
			// here can it prompt a relay of its own (inputs.go,
			// markPushed). A silent push is context the voice never
			// speaks.
			s.pushSpoken(true)
			s.markPushed(e.Text, e.PendingID)
			s.noteNamesSaid(e.Text) // names.go: what the user was told
		}
	case voice.EventInterrupted:
		// The user barged in on whatever was playing, a push
		// included: what the voice says next answers them.
		s.mu.Lock()
		s.notePushInterruptedLocked()
		s.mu.Unlock()
		s.pushSpoken(false)
		s.voiceStopped()
		s.flushFocus()
	case voice.EventToolResult:
		s.onToolResult(e) // displaced.go
	case voice.EventPushUnheard:
		s.onPushUnheard(e) // unheard.go
	}
}

// push delivers text to the voice session. A spoken push about a pane
// makes that pane the current subject (what "it" means in the next
// ask).
func (s *Supervisor) push(paneID, text string, u voice.Urgency) {
	s.pushTagged(paneID, text, u, fromDaemon(nil))
}

// pushTagged is push with tags for the voice.push event (answers_job).
// It hands the push to the voice layer even while a session is
// reconnecting: the session's own queue (Gemini's pushQ, GPT-Live's
// standby queue) holds it and sends it once the connection is back, so a
// kept promise or a block line is never lost to a reconnect (audit B3).
// Only a daemon without a session (--voice=off, or a voice that has not
// started, as before setup) skips the push outright, logged as supervisor.push_skipped.
func (s *Supervisor) pushTagged(paneID, text string, u voice.Urgency, tags map[string]any) bool {
	if text == "" {
		return false
	}
	if called, on := s.onHold(); on && u != voice.UrgencySilent {
		return s.pushOnHold(called, paneID, text)
	}
	if paneID != "" && u != voice.UrgencySilent {
		s.setSubject(paneID)
	}
	if row, ok := s.store.Get(paneID); ok && row.Alias != "" && tags["agent"] == nil {
		// The agent a push is about, on its voice.push event: the
		// conversation history (GET /api/conversation) labels it.
		tagged := map[string]any{"agent": row.Alias}
		for k, v := range tags {
			tagged[k] = v
		}
		tags = tagged
	}
	tags = s.withPushID(tags)
	if u != voice.UrgencySilent && !s.noteEventLine(paneID, text, tags) {
		return false
	}
	if u != voice.UrgencySilent {
		s.notePromptLine(text, tags) // buried.go
	}
	err := voice.ErrNotStarted
	if s.pusher != nil {
		err = s.pushTo(text, u, tags)
	}
	if errors.Is(err, voice.ErrNotStarted) {
		payload := map[string]any{"text": text, "urgency": u.String()}
		for k, v := range tags {
			payload[k] = v
		}
		s.log.Log(logSource, "supervisor.push_skipped", paneID, payload)
		return false
	}
	if err != nil {
		s.log.Log(logSource, "supervisor.push_error", paneID, map[string]any{"text": text, "urgency": u.String(), "error": err.Error()})
		return false
	}
	if u != voice.UrgencySilent && s.brain != nil {
		// Queued is not spoken: the relay gate moves only when the voice
		// session sends the push to the model (OnVoiceEvent's EventPush,
		// markPushed).
		s.brain.PushedLinked(s.aliasOf(paneID), text, u.String(), pushLink(tags))
	}
	return true
}

// pushTo hands the line to the pusher, with the tags when it takes them.
func (s *Supervisor) pushTo(text string, u voice.Urgency, tags map[string]any) error {
	if len(tags) > 0 {
		if tp, ok := s.pusher.(TagPusher); ok {
			return tp.PushTagged(text, u, tags)
		}
	}
	return s.pusher.Push(text, u)
}

// pushIf pushes text at idle urgency when the current chattiness level
// speaks pushes of kind k (every policy-gated push is a low-priority one;
// questions and exits bypass it); otherwise it logs supervisor.push_quiet
// so the decision stays visible in the event log.
func (s *Supervisor) pushIf(k pushKind, paneID, text string) {
	s.pushIfTagged(k, paneID, text, nil)
}

// pushIfTagged is pushIf with tags for the voice.push event.
func (s *Supervisor) pushIfTagged(k pushKind, paneID, text string, tags map[string]any) {
	level := s.chattiness()
	if !level.allows(k) {
		s.log.Log(logSource, "supervisor.push_quiet", paneID, map[string]any{"text": text, "chattiness": string(level)})
		return
	}
	s.pushTagged(paneID, text, voice.UrgencyIdle, tags)
}

// pushBriefing pushes the current briefing as silent context.
func (s *Supervisor) pushBriefing() {
	text, _ := s.briefingText()
	s.push("", text, voice.UrgencySilent)
}

// setSubject records the pane the conversation is about.
func (s *Supervisor) setSubject(paneID string) {
	s.mu.Lock()
	s.lastSubject = paneID
	s.mu.Unlock()
}

func (s *Supervisor) nextID(prefix string) string {
	s.seq++
	return prefix + "-" + strconv.FormatInt(s.cfg.Now().Unix(), 36) + "-" + strconv.FormatUint(s.seq, 10)
}
