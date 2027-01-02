// Package projects keeps one conversation with a lead and its threads
// (dev/design/0026-projects.md): the record of each project, its rules and the
// texts the agents get. It imports neither internal/supervisor nor
// internal/web, and sees agents only through Host.
//
// This file is the contract the packages around it are built against. Every
// time in it is UTC in whole seconds, as the times of a chat are. A list that
// is always written is [] when it is empty, never null.
package projects

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// Host is what the engine needs of the supervisor. The engine never holds its
// mutex during a call, so a Host may call Observer from inside one.
type Host interface {
	// Ready says whether Start(s) could go, and opens nothing. folder is
	// s.Folder with its links followed. The error is a *factory.Refusal with
	// CodeFolder, CodeNotKind or CodeNoWorktree.
	Ready(ctx context.Context, s StartSpec) (folder string, err error)
	// Start opens a terminal and starts the agent. It sends no text. The text
	// of an error can be shown to a person.
	Start(ctx context.Context, s StartSpec) (Started, error)
	// Agent is the live row of a pane; ok is false when no agent is there.
	Agent(pane string) (now AgentNow, ok bool)
	// Deliver types text to r's agent when every check of design 7.2 passes.
	// r.Session is the session the text is for, "" before it is known. owner:
	// these are the owner's words, so the end of the turn is announced as that
	// of an instruction of theirs. The errors are below.
	Deliver(ctx context.Context, r Run, text string, owner bool) error
	// Interrupt returns stopped=true only when the turn was seen to end, or
	// there was none. What the owner holds for the agent no longer goes by
	// itself then. Interrupt, Close and Deliver act only on r's own agent
	// (Run.FirstSeen), never on a later one in its terminal.
	Interrupt(ctx context.Context, r Run) (stopped bool, err error)
	// Close ends the agent's process and its terminal, and removes no file.
	Close(ctx context.Context, r Run) error
	// Reopen opens r's own session again and returns its new terminal. A thread
	// opens in r.Cwd and nowhere else, with r.Model and r.Effort; r.Args and
	// r.Beside are filled for this call. The error is an ErrReopen when there is
	// something to say about it, and nothing runs then.
	Reopen(ctx context.Context, r Run) (Started, error)
	// Place looks whether r's folder is still there and, with r.Branch, still on
	// that branch. It reads files only and starts no process. The error is
	// PlaceGone(r) or PlaceOther(). Any other error, and nil, say nothing against
	// it: what cannot be read is not known, and not another branch.
	Place(ctx context.Context, r Run) error
	// Hold keeps the owner's words as the agent's held message, behind what is
	// held already, and returns the id of the whole. The error is a
	// *factory.Refusal when a person can do something about it.
	Hold(ctx context.Context, pane, text string) (id string, err error)
	// Chat and Picture read r's own record, also when its agent is gone.
	// Secrets are masked. Their errors are those of an agent's chat.
	Chat(ctx context.Context, r Run, q workerlog.ChatQuery) (workerlog.ChatPage, error)
	Picture(ctx context.Context, r Run, ref string) (workerlog.Picture, error)
	// Usage is what is left of the subscription of a program; nil: not known.
	Usage(ctx context.Context, kind string) []cli.UsageWindow
	// Notify tells the owner by push and voice (design 7.6).
	Notify(ctx context.Context, n Notice)
}

// StartSpec is one agent to start.
type StartSpec struct {
	Project, Run  string // "p3k9", "t2"; for the log
	Kind          string // KindClaude or KindCodex
	Model, Effort string // "" for the program's own
	Folder, Name  string
	// Beside is a pane of the space to open a tab in; "" opens a new workspace.
	Beside string
	// Branch, when not "", asks for a new worktree on this new branch.
	Branch string
	Args   []string // design 8.3

	base string // the commit of Branch, for the record
}

// Started is where the agent is now.
type Started struct{ Pane, Cwd string }

// AgentNow is what herdr and the agent's own record say of it.
type AgentNow struct {
	Kind     string
	State    herdr.State
	Since    time.Time            // State since
	Session  string               // state.Agent.SessionValue
	Question string               // id of its open question in /api/state, "" for none
	Stop     *workerlog.TurnError // why its last turn stopped; nil: it did not
	// FirstSeen is when this agent appeared in its terminal: a later one there
	// has another. It outlives the daemon and /clear.
	FirstSeen time.Time
	// Held is the id of the owner's held message, "" for none. HeldStays: it no
	// longer goes by itself. HeldGoes: it is being typed, and the agent may have
	// it already. HeldSent is the id of the last one that went.
	Held      string
	HeldStays bool
	HeldGoes  bool
	HeldSent  string
}

// Notice is one thing the owner should hear. Event is the number of the
// project's event behind it: each event is told once.
type Notice struct {
	Project, Name string // id and name
	Pane          string // the lead's
	Text          string
	Event         int64
	NeedsYou      bool
}

// The errors of Deliver. ErrWait, ErrGone and ErrSession: nothing was typed.
// ErrUnsure: it may have been typed, never send it again. Any other error:
// nothing was typed.
var (
	ErrUnsure  = errors.New("projects: the text may have been sent")
	ErrGone    = errors.New("projects: the agent is not in its terminal")
	ErrSession = errors.New("projects: the agent is in another session")
)

// ErrWait is a Deliver to try again later. It is returned as a value.
type ErrWait struct{ Code string }

func (e ErrWait) Error() string { return "projects: not now: " + e.Code }

// The codes of ErrWait.
const (
	WaitBusy        = "busy"        // in a turn, or at rest too short
	WaitAsks        = "asks"        // an open question
	WaitMenu        = "menu"        // a menu on the screen, or no input line
	WaitTyping      = "typing"      // unsent words in the terminal
	WaitOwnerFirst  = "owner_first" // a held message of the owner waits
	WaitUnreachable = "unreachable" // herdr does not answer
)

// ErrReopen is why Reopen opened nothing. It is returned as a value. Code is
// CodeFolder, CodeNotKind, CodeThreadOpen or CodeStartFailed.
type ErrReopen struct {
	Code string
	// Why is one sentence for the owner of a thread: "Codex is not installed on
	// this computer."
	Why string
	// Err is the error behind it, whose words the lead's Open again shows; nil:
	// Why.
	Err error
}

func (e ErrReopen) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Why
}

func (e ErrReopen) Unwrap() error { return e.Err }

// The sentences of ErrReopen that name no program, so that both sides say the
// same. Those of a folder are in PlaceGone and PlaceOther.
const (
	SayOtherFolder = "Its conversation belongs to another folder."
	SayNotKept     = "Its conversation was not kept."
	SayMayBeOpen   = "Its conversation may be open in another terminal. Write to it there, or close it and try again in five minutes."
)

const fixNewThread = "Ask the lead for a new thread."

// PlaceGone and PlaceOther are the refusals of Host.Place.
func PlaceGone(r Run) *factory.Refusal {
	why := "Its folder is gone."
	if r.Branch != "" {
		why = "Its copy of the folder is gone."
	}
	return &factory.Refusal{Code: CodeFolder, Why: why, Fix: fixNewThread}
}

// PlaceOther: the worktree is on another branch than the run's, or on none.
func PlaceOther() *factory.Refusal {
	return &factory.Refusal{Code: CodeFolder, Why: "Its copy is on another branch now.", Fix: fixNewThread}
}

// API is the engine as internal/web and the voice (design 7.7) see it. dev is
// who acts: the paired device, which web has checked, or DevVoice. An error for a person is a *factory.Refusal with a code of
// Status; Chat and Picture also pass on the errors of Host.
type API interface {
	// Heads are all projects, the newest first, archived ones included.
	Heads() []Head
	View(id string) (View, error)
	Create(ctx context.Context, dev string, in Create) (Head, error)
	Say(ctx context.Context, dev, id string, w Words) (Said, error)
	// Act is every other act of the owner.
	Act(ctx context.Context, dev, id string, a Act) (View, error)
	// Chat is one chat over all leads (design 5.2); Picture takes its refs.
	Chat(ctx context.Context, id string, q workerlog.ChatQuery) (workerlog.ChatPage, error)
	Picture(ctx context.Context, id, ref string) (workerlog.Picture, error)
	// Report is the agents' command. A refused command is a Reply, not an error.
	Report(ctx context.Context, c Command) (Reply, error)
	Observer
}

// Observer is the engine as the events of the supervisor see it. Both return at once and
// call no Host, so they may be called with a lock held.
type Observer interface {
	// Poke says that the agent in this pane moved.
	Poke(pane string)
	// RoleOf is the tag of an agent of a project that is not archived, for
	// /api/state and the quiet rules.
	RoleOf(pane string) (Tag, bool)
}

// DevVoice is the dev of API for what the owner said aloud.
const DevVoice = "voice"

// The programs a lead or a thread can be.
const (
	KindClaude = "claude" // also when none is named
	KindCodex  = "codex"
)

// The roles of a run.
const (
	RoleLead   = "lead"
	RoleThread = "thread"
)

// ByOwner is the By of what the owner did. Any other By is the id of a run.
const ByOwner = "owner"

// ByLead is the lead in Run.EndedBy and Suggestion.By, whichever lead it was.
const ByLead = "lead"

// The phases of a run (design 7.1). A lead is only starting, ready or closed;
// a thread is never ready.
const (
	PhaseStarting = "starting"
	PhaseReady    = "ready"
	PhaseWorking  = "working"
	PhaseAsked    = "asked"
	PhaseBlocked  = "blocked"
	PhaseReturned = "returned"
	PhaseSilent   = "silent"
	PhaseStopped  = "stopped"
	PhaseFailed   = "failed"
	PhaseClosed   = "closed"

	// PhaseOpening: a thread that ended works again as soon as its agent has
	// the owner's words. It is only in memory: in the file the thread stays what
	// it was (Opening), and to a client it is PhaseStarting.
	PhaseOpening = "opening"
)

// StatusWaiting is the one RunView.Status that is no phase: a starting or
// working thread has an open question on its screen.
const StatusWaiting = "waiting"

// The states of HeadLead.
const (
	LeadStarting   = "starting"
	LeadWorking    = "working"
	LeadWaiting    = "waiting"
	LeadIdle       = "idle"
	LeadOutOfQuota = "out_of_quota"
	LeadGone       = "gone"
)

// The holds of a project: why no thread starts and no wake goes.
const (
	HoldNone    = ""
	HoldStopped = "stopped"
	HoldRestart = "restart"
	HoldQuota   = "quota"
	HoldUnsure  = "unsure"
)

// The kinds of an Event. A client shows one it does not know by its Say.
const (
	EventStarted  = "started"
	EventReturned = "returned"
	EventChecked  = "checked"
	EventAsked    = "asked"
	EventTold     = "told"
	EventBlocked  = "blocked"
	EventFailed   = "failed"
	EventSilent   = "silent"
	EventStopped  = "stopped"
	EventClosed   = "closed"
	EventDecision = "decision"
	EventDecided  = "decided"
	EventIncluded = "included"
	EventNote     = "note"
	EventLead     = "lead"
	EventHold     = "hold"
	// The card of a suggestion shows these two, so a page that has it draws
	// neither.
	EventSuggested = "suggested" // a card was closed
	EventUnstarted = "unstarted" // a suggested thread did not begin after all
	// EventReopened: the owner wrote to a thread that had ended.
	EventReopened = "reopened"
)

// The types in the event log. None carries words.
const (
	LogChanged  = "project.changed"  // {project}
	LogCommand  = "project.command"  // {project, run, verb, code}
	LogDelivery = "project.delivery" // {project, run, n, items, state, error}
)

// The codes of a refusal.
const (
	CodeProofRequired   = "proof_required" // web's own, no device
	CodeUnknownProject  = "unknown_project"
	CodeUnknownThread   = "unknown_thread"
	CodeUnknownItem     = "unknown_item" // a note or an open decision
	CodeBadInput        = "bad_input"
	CodeFolder          = "folder"
	CodeFolderTaken     = "folder_taken"
	CodeFactoryRunning  = "factory_running"
	CodeTooManyProjects = "too_many_projects"
	CodeArchived        = "archived"
	CodeLeadGone        = "lead_gone"
	CodeLeadAsks        = "lead_asks"
	CodeLeadBusy        = "lead_busy"
	CodeNotStarted      = "not_started" // it has no lead before its first message
	CodeTyping          = "typing"
	CodeMessageWaits    = "message_waits" // an unsent message of the owner is in the way
	CodeUnsure          = "unsure"
	CodeNotKind         = "not_kind"
	CodeThreadOpen      = "thread_open"
	CodeStillWorking    = "still_working"
	CodeStartFailed     = "start_failed"
	CodeUnreachable     = "unreachable"
	CodeRecord          = "record"
	CodeCardOld         = "card_old" // also for a command

	// For a command, and for words to a thread that ended.
	CodeHeld          = "held"
	CodeLimitAtOnce   = "limit_at_once"
	CodeLimitComputer = "limit_computer"
	CodeQuota         = "quota"
	CodeSameFiles     = "same_files"

	// Only for a command.
	CodeBadKey       = "bad_key"
	CodeWrongRole    = "wrong_role"
	CodeLimitDay     = "limit_day"
	CodeLimitTell    = "limit_tell"
	CodeNoFiles      = "no_files"
	CodeNoWorktree   = "no_worktree"
	CodeNotReturned  = "not_returned"
	CodeLimitSuggest = "limit_suggest"
	CodeSuggested    = "suggested"     // this work stands in a card already
	CodeStarted      = "started"       // the suggestion is a thread already
	CodeNoSuggestion = "no_suggestion" // no such number
	CodeNotAnswered  = "not_answered"  // the owner's words did not begin this turn
)

// Status is the HTTP status of each refusal of an owner's route. A command
// that is refused has none: it is a Reply, and /report answers 200 with it.
var Status = map[string]int{
	CodeProofRequired:   http.StatusForbidden,
	CodeUnknownProject:  http.StatusNotFound,
	CodeUnknownThread:   http.StatusNotFound,
	CodeUnknownItem:     http.StatusNotFound,
	CodeBadInput:        http.StatusBadRequest,
	CodeFolder:          http.StatusConflict,
	CodeFolderTaken:     http.StatusConflict,
	CodeFactoryRunning:  http.StatusConflict,
	CodeTooManyProjects: http.StatusConflict,
	CodeArchived:        http.StatusConflict,
	CodeLeadGone:        http.StatusConflict,
	CodeLeadAsks:        http.StatusConflict,
	CodeLeadBusy:        http.StatusConflict,
	CodeNotStarted:      http.StatusConflict,
	CodeTyping:          http.StatusConflict,
	CodeMessageWaits:    http.StatusConflict,
	CodeUnsure:          http.StatusConflict,
	CodeNotKind:         http.StatusConflict,
	CodeThreadOpen:      http.StatusConflict,
	CodeStillWorking:    http.StatusConflict,
	CodeStartFailed:     http.StatusBadGateway,
	CodeUnreachable:     http.StatusServiceUnavailable,
	CodeRecord:          http.StatusInternalServerError,
	CodeCardOld:         http.StatusConflict,
	CodeHeld:            http.StatusConflict,
	CodeLimitAtOnce:     http.StatusConflict,
	CodeLimitComputer:   http.StatusConflict,
	CodeQuota:           http.StatusConflict,
	CodeSameFiles:       http.StatusConflict,
}

// What the record keeps (design 4). Lengths are in characters.
const (
	MaxProjects  = 10 // not archived
	MaxName      = 40 // a project's name, and the name of an agent
	MaxWords     = 20
	MaxWordsText = 4000 // the goal is refused above it, a later message is kept cut
	MaxSayBytes  = 60 << 10
	// MaxTextBytes is the most Deliver types at once. It is in bytes: a
	// character can have four.
	MaxTextBytes  = 64 << 10
	MaxRuns       = 200
	MaxNotes      = 30
	MaxNoteText   = 300
	MaxPinned     = 5
	MaxDecisions  = 3 // open
	MaxEvents     = 300
	MaxDeliveries = 50
	MaxReplies    = 20
	MaxSteps      = 12
	MaxStepText   = 80
	MaxSaid       = 20 // messages of the owner to one thread
)

// What a command may carry (design 6.2). Lengths are in characters.
const (
	MaxTitle      = 80
	MaxBrief      = 2000
	MaxPoints     = 10
	MaxFiles      = 20
	MaxTell       = 2000
	MaxAccept     = 500
	MaxDecide     = 300
	MaxOptions    = 4
	MaxOptionText = 80
	MaxReason     = 400
	MaxState      = 1000
	MaxAsk        = 500
	MaxBlocked    = 500
	MinResult     = 20
	MaxResult     = 2000
	MaxPaths      = 10
	MaxLinks      = 10
	MaxNotDone    = 5
	MaxPart       = 500 // one point, file, path, link, not-done or question
	MaxLine       = 140
)

// How much may run (design 6.3 and 7.3).
const (
	AtOnce         = 3 // open threads of a project, until the owner sets it
	MaxAtOnce      = 5
	MaxOpenThreads = 8 // over all projects
	StartsPerDay   = 12
	TellsPerHour   = 20
	MinQuotaLeft   = 10 // percent
	WakesPerHour   = 20
	WakesAlone     = 30 // since the owner's last message or Continue
	WakeItems      = 10
	WakeChars      = 12000
)

// The cards of suggested threads.
const (
	MaxSuggest = 3              // rows of a card
	MaxCards   = 5              // kept
	CardKept   = 24 * time.Hour // then a card is only to read
)

// MaxHeadSay is the most characters of Head.Say.
const MaxHeadSay = 120

// Times.
const (
	Tick      = 5 * time.Second
	UsageKept = 5 * time.Minute
	BriefWait = 10 * time.Minute // for a thread's first text; a question stops the clock
	RestWait  = 2 * time.Minute  // at rest without a report, before the reminder and after it
	WakeDelay = 20 * time.Second // of the oldest item
	FactWait  = 2 * time.Second  // for each fact
)

// A look at the folder of a thread that ended (Host.Place).
const (
	PlaceKept = 10 * time.Second
	PlaceWait = 200 * time.Millisecond // for all of one View
)

// What the lead is told of the owner's words to a thread.
const (
	SaidNotes     = 5   // in one text
	SaidNoteChars = 300 // of each
)

// The mailbox of Codex (design 8.5).
const (
	MailLook     = time.Second
	MailWait     = 30 * time.Second
	MailMaxBytes = 64 << 10
)

// What goes into a first text (design 9).
const (
	BriefWords      = 3
	BriefWordsChars = 3000 // together
	BriefNotesChars = 2000 // together
	HandoverWords   = 5
	// PartBytes bounds each list and long text in a first text, so that the
	// whole is below MaxTextBytes.
	PartBytes = 8 << 10
)

// RecordVersion is Project.V. A record with a higher one is not written.
const RecordVersion = 1

// Project is the record, <data_dir>/projects/<id>/project.json.
type Project struct {
	V      int    `json:"v"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Folder string `json:"folder"`
	// Goal is "" before the project's first message, which becomes it.
	Goal string `json:"goal"`
	// Draft is the first message while its lead is being started, and after that
	// failed. The goal and Words have it only once there is a lead to read it.
	Draft     string     `json:"draft,omitempty"`
	Created   time.Time  `json:"created"`
	Archived  bool       `json:"archived"`
	Hold      string     `json:"hold"`
	HoldSince *time.Time `json:"hold_since"`
	// HoldUntil is when the quota of HoldQuota starts again, nil: not known.
	HoldUntil *time.Time `json:"hold_until,omitempty"`
	// Stop is how the last Stop all went, until Continue.
	Stop   *StopResult `json:"stop,omitempty"`
	AtOnce int         `json:"at_once"`
	// Last has the last number given in each list: an entry that is dropped or
	// deleted never gives its number to another one.
	Last       Last       `json:"last"`
	Words      []Message  `json:"words"`
	StateNote  *StateNote `json:"state_note"`
	Runs       []Run      `json:"runs"`
	Notes      []Note     `json:"notes"`
	Decisions  []Decision `json:"decisions"`
	Cards      []Card     `json:"cards,omitempty"` // the oldest first
	Queue      []Item     `json:"queue"`
	Deliveries []Delivery `json:"deliveries"`
	Events     []Event    `json:"events"`
	// Held are words of the owner in the lead's held message. They count as
	// said once it went, and not at all when the owner took it back.
	Held    []HeldWords `json:"held,omitempty"`
	Replies []Kept      `json:"replies"`
	// Starts are those of the last day, Tells and Wakes those of the last hour.
	Starts []time.Time `json:"starts"`
	Tells  []time.Time `json:"tells"`
	Wakes  []time.Time `json:"wakes"`
	// WakesAlone counts the wakes since the owner's last message or Continue.
	WakesAlone int `json:"wakes_alone"`
	// Told is the last event behind "3 threads returned", so that a restart
	// neither repeats nor loses it.
	Told int64 `json:"told,omitempty"`
	// ReadyAt is Head.ReadyAt. It is kept, since a look at the terminal changes
	// the state of an agent at rest.
	ReadyAt *time.Time `json:"ready_at,omitempty"`
	// Opened is the ReadyAt that the owner has opened, on any device.
	Opened *time.Time `json:"opened,omitempty"`
}

// Last are the last numbers given.
type Last struct {
	Thread   int   `json:"thread"`
	Words    int64 `json:"words"`
	Note     int64 `json:"note"`
	Decision int64 `json:"decision"`
	Item     int64 `json:"item"`
	Delivery int64 `json:"delivery"`
	Event    int64 `json:"event"`
	// Card and Suggestion number those of the whole project.
	Card       int64 `json:"card,omitempty"`
	Suggestion int64 `json:"suggestion,omitempty"`
	Said       int64 `json:"said,omitempty"` // ThreadWords.N
}

// Words are what the owner says to the lead. Heard is what speech recognition
// heard when the owner spoke and the orchestrator wrote Text, "" for typed
// words. No client may send it.
type Words struct{ Text, Heard string }

// Message is the owner's Words in the record; the first is the goal. There is
// none in a project that has not started.
type Message struct {
	N     int64     `json:"n"`
	At    time.Time `json:"at"`
	Text  string    `json:"text"`
	Heard string    `json:"heard"`
}

// HeldWords wait in the lead's held message ID. With Decision they answer it.
type HeldWords struct {
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
	Text     string    `json:"text"`
	Heard    string    `json:"heard"`
	Decision int64     `json:"decision,omitempty"`
	Answer   string    `json:"answer,omitempty"`
	Say      string    `json:"say,omitempty"` // of the event, once it went
	Device   string    `json:"device,omitempty"`
	// Card is the newest card the owner could see when they wrote this.
	Card int64 `json:"card,omitempty"`
}

// StateNote is the lead's word on where the project stands.
type StateNote struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// Run is one lead ("l1") or thread ("t2") from start to end. The digits of a
// lead's id are its number in the chat.
type Run struct {
	ID     string `json:"id"`
	Role   string `json:"role"`
	Kind   string `json:"kind"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	// Key never goes to a client, an event or a log (design 8.2).
	Key     string `json:"key"`
	Pane    string `json:"pane"`
	Session string `json:"session"`
	// Earlier are a lead's sessions before this one, the oldest first: /clear
	// begins another. The project's chat goes on over them.
	Earlier []string `json:"earlier,omitempty"`
	// FirstSeen is AgentNow.FirstSeen of the run's own agent.
	FirstSeen time.Time `json:"first_seen,omitzero"`
	// Briefed is the session that has the first text.
	Briefed string     `json:"briefed,omitempty"`
	Cwd     string     `json:"cwd"`
	Phase   string     `json:"phase"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended"`

	// Only of a thread.
	Title  string `json:"title,omitempty"`
	Brief  *Brief `json:"brief,omitempty"`
	Write  bool   `json:"write,omitempty"`
	Branch string `json:"branch,omitempty"`
	Base   string `json:"base,omitempty"` // the commit the branch began at
	// Nudged: it was reminded in this stretch of work.
	Nudged bool   `json:"nudged,omitempty"`
	Steps  []Step `json:"steps,omitempty"`
	// Why is the question of asked, and the reason of blocked and failed.
	Why     string   `json:"why,omitempty"`
	Result  *Result  `json:"result,omitempty"`
	Checked *Checked `json:"checked,omitempty"`
	// Suggestion is the row of a card it was started from.
	Suggestion string `json:"suggestion,omitempty"`
	// Void: a suggested thread that never began. Nobody sees it as a thread;
	// its row says why and can be started again.
	Void bool `json:"void,omitempty"`
	// EndedBy says who stopped or closed it: ByOwner, ByLead, or "" when nobody
	// of the two did, or it is not known.
	EndedBy string `json:"ended_by,omitempty"`

	// Said are the owner's messages to this thread, the last MaxSaid.
	Said []ThreadWords `json:"said,omitempty"`
	// Opening is there only while the phase is PhaseOpening.
	Opening *Opening `json:"opening,omitempty"`

	// Suggest: this lead was told how to suggest threads.
	Suggest bool `json:"suggest,omitempty"`

	// Args and Beside are those of StartSpec for Host.Reopen. The engine fills
	// them for that call only; they are not in the record.
	Args   []string `json:"-"`
	Beside string   `json:"-"`
}

// ThreadWords is a message of the owner to a thread that had ended.
type ThreadWords struct {
	ID     string    `json:"id"` // made by the client, the same for a repeat
	N      int64     `json:"n"`
	At     time.Time `json:"at"`
	Text   string    `json:"text"`
	Device string    `json:"device,omitempty"` // its name then
	// State is WordsWaits exactly while the phase is PhaseOpening, or while
	// Delivery is being typed.
	State string `json:"state"`
	// Code and Why are of WordsFailed. Code is left out when no refusal is
	// behind it: a stop, or the end of the daemon.
	Code     string `json:"code,omitempty"`
	Why      string `json:"why,omitempty"`
	Delivery int64  `json:"delivery,omitempty"`
	Told     bool   `json:"told,omitempty"` // the lead knows
}

// The states of ThreadWords.
const (
	WordsWaits  = "waits"
	WordsSent   = "sent"
	WordsUnsure = "unsure" // they may have been typed, and never are again
	WordsFailed = "failed" // nothing was typed
)

// Opening is the other half of a thread that is being opened. In memory it has
// what the thread was; in the file the two halves are exchanged, so that an
// older daemon finds the thread as it was before the message.
type Opening struct {
	Phase     string     `json:"phase"`
	Why       string     `json:"why,omitempty"`
	EndedBy   string     `json:"ended_by,omitempty"`
	Ended     *time.Time `json:"ended,omitempty"`
	Nudged    bool       `json:"nudged,omitempty"`
	Pane      string     `json:"pane"`
	FirstSeen time.Time  `json:"first_seen,omitzero"`
	// Session: what a terminal that was opened and closed again began is not the
	// conversation of the thread.
	Session string `json:"session,omitempty"`
	Fresh   bool   `json:"fresh,omitempty"` // this message opened a terminal
}

// Brief is a thread's task.
type Brief struct {
	Text   string   `json:"text"`
	Points []string `json:"points"`
	Files  []string `json:"files"`
}

// Step is one line of a thread's checklist.
type Step struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Result is what a thread says it did; Facts is what code found.
type Result struct {
	At       time.Time `json:"at"`
	Text     string    `json:"text"`
	Points   []string  `json:"points"`
	Paths    []string  `json:"paths"`
	Links    []string  `json:"links"`
	NotDone  []string  `json:"not_done"`
	Question string    `json:"question"`
	Facts    Facts     `json:"facts"`
	// After is the N of the last ThreadWords that went before it came.
	After int64 `json:"after,omitempty"`
}

// Facts are what code found when the result came in (design 6.4). What could
// not be found out in time is left out: a path, or Git.
type Facts struct {
	Paths []PathFact `json:"paths"`
	Git   *GitFacts  `json:"git"` // nil also without a worktree
}

// PathFact says whether a path of the result is there.
type PathFact struct {
	Path  string `json:"path"`
	Found bool   `json:"found"`
}

// GitFacts are of a thread's worktree since Run.Base.
type GitFacts struct {
	Commits     int      `json:"commits"`
	Uncommitted bool     `json:"uncommitted"`
	Outside     []string `json:"outside"` // changed files outside Brief.Files
}

// Checked is the lead's word on a result.
type Checked struct {
	At   time.Time `json:"at"`
	By   string    `json:"by"` // the lead's run
	Text string    `json:"text"`
}

// Note is a fact for everybody. By is ByOwner or a run.
type Note struct {
	N      int64     `json:"n"`
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Text   string    `json:"text"`
	Pinned bool      `json:"pinned"`
}

// Decision is a question for the owner. Closed without an Answer: dismissed.
type Decision struct {
	N       int64     `json:"n"`
	At      time.Time `json:"at"`
	Text    string    `json:"text"`
	Options []string  `json:"options"`
	Reason  string    `json:"reason,omitempty"` // why the lead asks
	Answer  string    `json:"answer"`
	Closed  bool      `json:"closed"`
}

// Card is what a lead suggested in one turn. The owner sees it from Closed on.
type Card struct {
	N      int64        `json:"n"`
	At     time.Time    `json:"at"`     // of its last suggestion
	Closed *time.Time   `json:"closed"` // nil: the lead's turn still runs
	Lead   string       `json:"lead"`   // the run
	Items  []Suggestion `json:"items"`
}

// Suggestion is a thread the owner can start with one tap. What it says never
// changes.
type Suggestion struct {
	ID    string `json:"id"` // "s4"
	Title string `json:"title"`
	Line  string `json:"line"` // for the owner
	Brief Brief  `json:"brief"`
	Write bool   `json:"write,omitempty"`
	Copy  bool   `json:"copy,omitempty"` // it gets its own worktree
	Begin bool   `json:"begin,omitempty"`
	Kind  string `json:"kind"`
	Model string `json:"model,omitempty"`

	Run    string       `json:"run,omitempty"` // the thread it became
	By     string       `json:"by,omitempty"`  // who started it: ByOwner or ByLead
	Failed *StartFailed `json:"failed,omitempty"`
	// Told is the run the lead was last told of.
	Told string `json:"told,omitempty"`
}

// StartFailed is why the last start of a suggestion did not go.
type StartFailed struct {
	At   time.Time `json:"at"`
	Code string    `json:"code"`
	Why  string    `json:"why"`
}

// The kinds of an Item: five wake the lead, two go to a thread.
const (
	ItemResult  = "result"
	ItemAsk     = "ask"
	ItemBlocked = "blocked"
	ItemFailed  = "failed"
	ItemSilent  = "silent"
	ItemTell    = "tell"
	ItemRemind  = "remind"
)

// Item is one thing that waits to be delivered. It leaves the queue when its
// delivery is sent or unsure.
type Item struct {
	N    int64     `json:"n"`
	To   string    `json:"to"`
	Kind string    `json:"kind"`
	From string    `json:"from"` // a run, "" for the daemon
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	Sent int64     `json:"sent"` // the delivery it is going with, 0 while it waits
}

// The states of a Delivery. One of which nothing was typed is taken out.
const (
	DeliverySending = "sending"
	DeliverySent    = "sent"
	DeliveryUnsure  = "unsure"
)

// Delivery is one message typed to a run. N is the number in its first line,
// "[sheepdog p3k9 #7]".
type Delivery struct {
	N     int64     `json:"n"`
	To    string    `json:"to"`
	At    time.Time `json:"at"`
	Wake  bool      `json:"wake"` // not caused by the owner
	State string    `json:"state"`
	Items []int64   `json:"items"`
}

// Event is one thing that happened, in a sentence by code. Run is "" when it
// is of no run.
type Event struct {
	N    int64     `json:"n"`
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	Run  string    `json:"run"`
	Say  string    `json:"say"`
	// Count is the number of reports of included, left out for every other kind.
	Count int `json:"count,omitempty"`
	// Text is what the lead wrote, of told, or the owner, of reopened. Answers is the event asked that it
	// answers, 0 for words nobody asked for. Like the next ones they are absent
	// in events of an older daemon.
	Text    string `json:"text,omitempty"`
	Answers int64  `json:"answers,omitempty"`
	// Decision is the Decision.N of decision and decided.
	Decision int64 `json:"decision,omitempty"`
	// By is who ended the thread, of stopped and closed: ByOwner, the lead's run,
	// or the thread's own when its agent ended; "" when it is not known, as after
	// a stop in its terminal. Of started with a Suggestion: who took it up. Of
	// reopened: ByOwner.
	By string `json:"by,omitempty"`
	// Device is the name, at that time, of the device the owner answered on, of
	// decided and reopened; "" for the voice.
	Device string `json:"device,omitempty"`
	// Card is that of suggested, Suggestion the row behind started and unstarted.
	Card       int64  `json:"card,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Kept is the reply to a command, for a repeat of it.
type Kept struct {
	ID    string `json:"id"`
	Reply Reply  `json:"reply"`
}

// Head is a project in a list and in /api/state.
type Head struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Folder   string `json:"folder"`
	Archived bool   `json:"archived"`
	// Unreadable: the record could not be read. Only ID, Name (the id) and
	// Line say something then, and View refuses with CodeRecord.
	Unreadable bool `json:"unreadable,omitempty"`
	// NotStarted: it has no goal yet and nothing runs; the owner's first message
	// starts the lead. LineKind is LineReady and Lead.State LeadIdle then, which
	// older clients show as a project at rest.
	NotStarted bool     `json:"not_started,omitempty"`
	Lead       HeadLead `json:"lead"`
	Hold       string   `json:"hold"`
	Line       string   `json:"line"` // design 5.1
	// LineKind is what Line is about, one of the constants: the sign beside it.
	LineKind string `json:"line_kind"`
	// LineRun is the one thread Line names: it needs the owner, failed or went
	// quiet.
	LineRun string `json:"line_run,omitempty"`
	// Group is where the project stands in a list, one of the constants.
	Group string `json:"group"`
	// Suggested counts the rows that can be started, while Line says them.
	Suggested int `json:"suggested,omitempty"`
	// NeedsYou counts the open questions on screens and the open decisions.
	NeedsYou int `json:"needs_you"`
	// QuestionIDs are of questions in /api/state, the lead's included.
	QuestionIDs []string `json:"question_ids"`
	// Asks is who asks the oldest thing that needs the owner.
	Asks    *Asks       `json:"asks,omitempty"`
	Threads HeadThreads `json:"threads"`
	// Steps are those of the open threads together, nil when none gave any.
	Steps *HeadSteps `json:"steps,omitempty"`
	// Results counts the threads with a result, LeftOut the not-done lines of
	// the results since the owner last wrote.
	Results int       `json:"results"`
	LeftOut int       `json:"left_out,omitempty"`
	LastAt  time.Time `json:"last_at"` // of the last event
	// OpenDecision is the oldest open decision without an answer.
	OpenDecision *OpenDecision `json:"open_decision,omitempty"`
	// Say is the first sentence of the state note, cut to MaxHeadSay.
	Say string `json:"say,omitempty"`
	// ReadyAt is when everything was done: the last thread and the lead ended
	// their turns. It is there only while nothing is open, nothing waits and
	// there is no hold.
	ReadyAt *time.Time `json:"ready_at,omitempty"`
	// Opened: the owner opened it since ReadyAt, on one of their devices.
	Opened bool `json:"opened,omitempty"`
	// HoldUntil is when the quota starts again, only with HoldQuota and only
	// when the program said it. Line has its own words.
	HoldUntil *time.Time `json:"hold_until,omitempty"`
}

// Asks is a run that needs the owner. Title is that of a thread, "" for the
// lead. QuestionID is "" when it is Head.OpenDecision.
type Asks struct {
	Run        string `json:"run"`
	Title      string `json:"title"`
	Role       string `json:"role"`
	QuestionID string `json:"question_id,omitempty"`
}

// HeadSteps are steps done, of all.
type HeadSteps struct {
	Done int `json:"done"`
	Of   int `json:"of"`
}

// The values of Head.LineKind. An unsent message of the owner is LineHeld.
const (
	LineNeedsYou = "needs_you"
	LineStopped  = "stopped" // Stop all, and the archive
	LineHeld     = "held"    // it waits for the owner, or for a time
	LineGone     = "gone"
	LineFailed   = "failed"
	LineWorking  = "working"
	LineReady    = "ready"
)

// The values of Head.Group, in the order of a list.
const (
	GroupYou     = "you"     // it waits for the owner
	GroupWorking = "working" // it goes on by itself
	GroupRest    = "rest"    // at rest, or it waits for a time
)

// HeadLead is the present lead. PaneID is its last terminal, also when the
// lead is gone.
type HeadLead struct {
	Run    string `json:"run"`
	PaneID string `json:"pane_id"`
	Kind   string `json:"kind"`
	State  string `json:"state"`
	Number int    `json:"number"`
}

// HeadThreads counts by RunView.Status: starting and working, then waiting,
// asked and blocked, then returned. Others are in none.
type HeadThreads struct {
	Working  int `json:"working"`
	Waiting  int `json:"waiting"`
	Returned int `json:"returned"`
}

// View is the whole project for its page.
type View struct {
	Head
	Goal string `json:"goal"`
	// Draft is a first message whose lead could not be started, only with
	// NotStarted: it can be sent again.
	Draft     string     `json:"draft,omitempty"`
	AtOnce    int        `json:"at_once"`
	Limits    Limits     `json:"limits"`
	StateNote *StateNote `json:"state_note"`
	// Runs are the threads, the first started first, closed ones included.
	Runs      []RunView      `json:"runs"`
	Decisions []OpenDecision `json:"decisions"`
	Notes     []Note         `json:"notes"`
	Events    []Event        `json:"events"` // oldest first
	Waiting   Waiting        `json:"waiting"`
	Stop      *StopResult    `json:"stop,omitempty"` // from Stop all until Continue
	Leads     []LeadView     `json:"leads"`          // the first first
	// Suggestions are the closed cards, the oldest first. Left out in a project
	// that has not started.
	Suggestions []CardView `json:"suggestions,omitzero"`
}

// CardView is a card for a client. Of the cards at most one is not Old.
type CardView struct {
	N      int64     `json:"n"`
	At     time.Time `json:"at"`
	Closed time.Time `json:"closed"`
	// Old: only to read. Room is 0 then, and Blocked says nothing.
	Old bool `json:"old"`
	// Room is how many more threads can start now, at most MaxSuggest. RoomSay
	// says so when it is less than the rows that are left.
	Room    int    `json:"room"`
	RoomSay string `json:"room_say"`
	// Blocked is why none can start now.
	Blocked string           `json:"blocked"`
	Items   []SuggestionView `json:"items"`
}

// SuggestionView is one row of a card. Brief, Points and Files are what the
// thread gets, word for word.
type SuggestionView struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Line   string   `json:"line"`
	Brief  string   `json:"brief"`
	Points []string `json:"points"`
	Files  []string `json:"files"`
	Write  bool     `json:"write"`
	// Copy: it works in its own copy of the folder, without the changes there
	// that are not committed.
	Copy   bool         `json:"copy"`
	Kind   string       `json:"kind"`
	Model  string       `json:"model"`
	Begin  bool         `json:"begin"` // ticked at first
	Run    string       `json:"run"`   // the thread it became, "" for none
	By     string       `json:"by"`
	Failed *StartFailed `json:"failed,omitempty"`
	// Blocked is why this one cannot start now, although others may.
	Blocked string `json:"blocked"`
}

// Limits are what the settings may show.
type Limits struct {
	AtOnceMax int `json:"at_once_max"`
	PerDay    int `json:"per_day"`
	Today     int `json:"today"` // starts in the last 24 hours
}

// RunView is a thread for a client. Done, Of and Now come from Steps.
type RunView struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Kind       string     `json:"kind"`
	PaneID     string     `json:"pane_id"`
	Status     string     `json:"status"` // a phase, or StatusWaiting
	Write      bool       `json:"write"`
	Branch     string     `json:"branch"`
	Brief      string     `json:"brief"`
	Points     []string   `json:"points"`
	Files      []string   `json:"files"`
	Steps      []Step     `json:"steps"`
	Done       int        `json:"done"`
	Of         int        `json:"of"`
	Now        string     `json:"now"` // the first step not done
	QuestionID string     `json:"question_id"`
	Why        string     `json:"why"` // Run.Why
	Started    time.Time  `json:"started"`
	Ended      *time.Time `json:"ended"`
	Result     *Result    `json:"result"`
	Checked    *Checked   `json:"checked"`
	// Suggestion is the row it was started from, EndedBy is Run.EndedBy.
	Suggestion string `json:"suggestion,omitempty"`
	EndedBy    string `json:"ended_by,omitempty"`
	// Say is there only for a thread that ended: whether the owner can write to
	// it. Said is their last message, without Delivery and Told.
	Say  *SayView     `json:"say,omitempty"`
	Said *ThreadWords `json:"said,omitempty"`
	// Earlier: Result is from before the owner's last message that went.
	Earlier bool `json:"earlier,omitempty"`
}

// SayView is whether the owner can write to a thread that ended.
type SayView struct {
	Can bool `json:"can"` // false: no field, Why says why
	// Why is one sentence or two for the owner, "" in an archived project.
	Why string `json:"why,omitempty"`
	// Blocked: the field stays, Send is off, this stands above it.
	Blocked string `json:"blocked,omitempty"`
}

// OpenDecision is a Decision that waits for the owner.
type OpenDecision struct {
	N       int64     `json:"n"`
	At      time.Time `json:"at"`
	Text    string    `json:"text"`
	Options []string  `json:"options"`
	Reason  string    `json:"reason,omitempty"` // why the lead asks
	// Answer is given and waits in the lead's held message. The question is
	// open again when the owner takes that message back.
	Answer string `json:"answer,omitempty"`
}

// Waiting is what has not reached the lead yet.
type Waiting struct {
	Reports int    `json:"reports"`
	Why     string `json:"why"`
}

// The values of Waiting.Why.
const (
	WhySoon     = ""          // nothing waits, or it goes when the lead is at rest
	WhyHold     = "hold"      // Head.Hold
	WhyLeadGone = "lead_gone" // it waits for Open again or Fresh lead
	WhyHour     = "hour"      // WakesPerHour
	WhyOwner    = "owner"     // WakesAlone; Continue starts the count again
	WhyMessage  = "message"   // an unsent message of the owner goes first
)

// StopResult is how Stop all went. Both lists name runs, the lead included.
type StopResult struct {
	Stopped    []string     `json:"stopped"`
	NotStopped []NotStopped `json:"not_stopped"`
	// Roles has the role of each run in the two lists.
	Roles map[string]string `json:"roles"`
	// Done of Of turns are ended or given up on. Stop all still runs while Done
	// is below Of, and the lists are filled when it is over.
	Done int `json:"done"`
	Of   int `json:"of"`
}

// NotStopped is a run whose turn was not seen to end.
type NotStopped struct {
	Run string `json:"run"`
	Say string `json:"say"`
}

// LeadView is one lead; Ended is nil for the present one.
type LeadView struct {
	Run     string     `json:"run"`
	Number  int        `json:"number"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended"`
}

// Tag is "project" of an agent in /api/state. Thread is left out for a lead.
type Tag struct {
	ID     string `json:"id"`
	Role   string `json:"role"`
	Thread string `json:"thread,omitempty"`
}

// List is the answer of GET /api/projects, each list the newest first.
type List struct {
	Projects []Head `json:"projects"`
	Archived []Head `json:"archived"`
}

// Create is the body of POST /api/projects. Goal "" starts nothing: the first
// message becomes it. Name "" is the folder's own name, Kind "" KindClaude,
// Model and Effort "" the program's own.
type Create struct {
	Folder string `json:"folder"`
	Goal   string `json:"goal,omitempty"`
	Name   string `json:"name,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	Heard  string `json:"-"` // Words.Heard of the goal; no client may send it
}

// The kinds of Said.
const (
	SaidSent = "sent"
	SaidHeld = "held" // it is the lead's held message now
)

// Said is the answer of say. Included counts the reports that went with it.
// Started: these words are the goal now and started the lead. Kind is SaidHeld
// then, although the lead has no held message: no chat will show them as sent.
type Said struct {
	Kind     string `json:"kind"`
	Included int    `json:"included"`
	Started  bool   `json:"started,omitempty"`
}

// Act is an act of the owner. Web makes it from the route and its body; it is
// not sent in this form. Each verb says which fields it reads.
type Act struct {
	Verb   string
	Target string
	Text   string
	N      int64
	Option *int // counted from 0
	On     bool
	At     time.Time
	Items  []string // ids of suggestions
	ID     string   // of a message, made by the client and the same for a repeat
}

// The verbs of Act.
const (
	ActStop        = "stop"         // Stop all
	ActContinue    = "continue"     // lifts any hold
	ActLead        = "lead"         // Target: HowReopen or HowFresh
	ActSettings    = "settings"     // Text: the name, "" as it is; N: threads at once, 0 as it is
	ActArchive     = "archive"      // On; false takes it back
	ActDecide      = "decide"       // N; Option, or Text, or On to dismiss it
	ActNote        = "note"         // Text; On: pinned
	ActNotePin     = "note_pin"     // N, On
	ActNoteDelete  = "note_delete"  // N; one that is gone is no error
	ActThreadStop  = "thread_stop"  // Target: the thread
	ActThreadClose = "thread_close" // Target: the thread
	ActOpened      = "opened"       // At: the Head.ReadyAt that was on the screen; another one is no error
	// ActSuggestStart starts Items of the card N. One that cannot start is no
	// error: the View says why.
	ActSuggestStart = "suggest_start"
	// ActThreadSay writes to a thread that ended, and opens it again. Target:
	// the thread; Text; ID.
	ActThreadSay = "thread_say"
)

// The targets of ActLead.
const (
	HowReopen = "reopen"
	HowFresh  = "fresh"
)

// Refused is the body of a refused route of the owner; Status has its HTTP
// status.
type Refused struct {
	Code  string `json:"code"`
	Error string `json:"error"`
	Fix   string `json:"fix,omitempty"`
}

// Command is what `sheepdog project` sends, by HTTP or by mail. Target is the
// thread of tell, accept, stop and close. Text is the words without a flag,
// the number for step. Flags are named without "--"; one that takes no value
// is ["true"].
type Command struct {
	ID     string              `json:"id"` // made by the command, the same for a repeat
	Key    string              `json:"key"`
	Verb   string              `json:"verb"`
	Target string              `json:"target"`
	Text   string              `json:"text"`
	Flags  map[string][]string `json:"flags"`
}

// The verbs of Command (design 6.2).
const (
	VerbStatus  = "status"
	VerbStart   = "start"
	VerbTell    = "tell"
	VerbAccept  = "accept"
	VerbStop    = "stop"
	VerbClose   = "close"
	VerbDecide  = "decide"
	VerbState   = "state"
	VerbSteps   = "steps"
	VerbStep    = "step"
	VerbAsk     = "ask"
	VerbBlocked = "blocked"
	VerbResult  = "result"
	VerbNote    = "note"
	VerbSuggest = "suggest"
)

// Reply is the answer to a Command: Say, or with OK false Code, Why and Fix.
type Reply struct {
	OK   bool   `json:"ok"`
	Say  string `json:"say,omitempty"`
	Code string `json:"code,omitempty"`
	Why  string `json:"why,omitempty"`
	Fix  string `json:"fix,omitempty"`
}
