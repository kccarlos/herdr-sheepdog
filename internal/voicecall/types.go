// Package voicecall puts the person's voice call through to an agent that has
// a voice of its own (dev/design/0027-voice-transfer.md): the address the
// agent's program takes for its microphone and speaker, the protocol spoken
// there, the check of who connects, and the state of the one call. It imports
// neither internal/web nor internal/supervisor, and sees them only as Phone and
// Host.
//
// No sound and no words are written to disk or to the log.
//
// This file is the contract the packages around it are built against. Every
// time in it is UTC in whole seconds.
package voicecall

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// Options are for New(Options) *Exchange, which implements Calls: it reads
// FileName and opens the port when calls are switched on. It does not fail: a
// port that cannot be had is logged, and Addr is "".
type Options struct {
	Dir string // the data directory
	Log logging.Logger
}

// Calls is the one call of this computer, as internal/web and
// internal/supervisor see it.
//
// Locks: no method but Start, Agree, Attached and Close calls a Host or a
// Phone, and those four hold no lock that another method needs while they do.
// So a Host or a Phone may call Agreement, Addr, Now, End, Lost, Mic and
// Speaking at any time, also from inside one of its own methods and with any
// lock held: they never block. Start, Agree, Attached and Close are called with
// no lock held that a method of Host or Phone takes, and never from inside one.
type Calls interface {
	// SetHost and SetPhone are called once each, before the first client.
	// Without both, Start is refused with RefuseNoVoice.
	SetHost(Host)
	SetPhone(Phone)

	// Agreement is the setting. Agree changes it and keeps it on disk: on opens
	// the port; off ends the call (ReasonSwitchedOff). The port stays closed to
	// everybody but ours while agents may still have it in their environment.
	// device is who did it. After an error nothing has changed.
	Agreement() Agreement
	Agree(device string, on bool) error
	// Addr is what EnvMic is set to in a new pane, "127.0.0.1:P"; "" while
	// calls are switched off or no port could be had: then set no variable.
	Addr() string

	// Start checks and begins to ring; it returns the call in StateRinging and
	// what follows comes by Phone.Show. ctx is for the checks only. An error is
	// a *Refusal, or one of Host.Check that is none. via is a Via… constant.
	// That the caller's device holds the voice is for internal/web to check.
	Start(ctx context.Context, pane, device, via string) (Call, error)
	// End is the button, Back and Cancel. It returns at once. An id that is not
	// the call of now is a call that is over: nothing happens.
	End(id string)
	// Now is the call as it stands. After an end it is StateDesk with the reason
	// until the client has been shown it, then StateDesk alone.
	Now() Call

	// Attached: the client whose client-ready was accepted holds the voice now.
	// knows: it listed wsproto.FeatureVoiceCall. It is called after that client
	// became the one Phone.Show reaches, and shows it the call before it
	// returns. Lost: that client is gone, and no other took its place.
	Attached(knows bool)
	Lost()

	// Mic takes the phone's sound, s16le mono at 16 kHz, and copies it. False:
	// it is the front desk's. True from the start of a call until Release has
	// returned, also when the sound is dropped. Do not call it with sound of a
	// muted client, nor, for a client without echo cancellation, between its
	// playback "started" and "drained": the agent then hears silence.
	Mic(pcm16k []byte) bool
	// Speaking is the client's speech detector (or its silence gate read the
	// same way), for IdleTimeout and TailTimeout.
	Speaking(on bool)

	// Close ends the call with ReasonRestarted and closes the port.
	Close()
}

// Phone is what a call needs of the hub in internal/web. Its methods are never
// called from two goroutines at a time, Show apart: one Show never overlaps
// another, and they come in the order of the states.
type Phone interface {
	// Hold lets the front desk finish its sentence, until the client's "drained"
	// or the end of ctx, and then puts it on hold: ClientAttached(false), and
	// what the session says is dropped. It has done so when it returns, unless
	// ctx was cancelled: then nothing is changed.
	Hold(ctx context.Context)
	// Release follows every Hold, once: the front desk is back, if it was away.
	// ClientAttached(true) only when a client is there.
	Release()
	// Play sends the agent's sound, s16le mono at 24 kHz, and never blocks. pcm
	// is the Phone's to keep. Clear drops what the client has not played: the
	// existing flush with a new audio epoch, and later sound in a newer one.
	Play(pcm24k []byte)
	Clear()
	// Show sends the call message to the client, if there is one that knows
	// calls. It never blocks.
	Show(c Call)
}

// Host is what a call needs of the supervisor. It is called with no lock held,
// for one call at a time; PIDs may be called from two goroutines at once.
type Host interface {
	// Check says whether a call to this pane can start: the kind, the place, its
	// line, no open question, menu or unsent words on its screen. The line: MicAddr(pid) (string, error), which reads
	// EnvMic of one process, gives Calls.Addr for the agent's own process. Its
	// shell has the variable too and proves nothing.
	// The error is a *Refusal, or another one for a pane that is not there. The
	// running call and the client are checked before it. Spoken is filled also
	// with a *Refusal: before the agreement no agent has a line, and the sheet
	// needs the name.
	Check(ctx context.Context, pane string) (Agent, error)
	// PIDs is the process tree of the pane now. Empty: nobody is let in.
	PIDs(pane string) []int
	// Ring makes the checks again, for the very agent that Check saw, and presses
	// F6, nothing else. An error means that the key was not pressed.
	Ring(ctx context.Context, pane string) error
	// LastLine is why the agent's program ended or did not take the call: its
	// own last line ("⎿ …") without the mark, cleaned, at most MaxLastLine
	// characters; "" when it says no more than that the voice chat is over.
	LastLine(ctx context.Context, pane string) string
	// Held: the front desk is on hold and the key is about to be pressed. What
	// the person said before counts as used.
	Held(c Call)
	// Ended follows every Held, once, before Phone.Release: take the pushes of
	// the call out of the queue, put the silent ones back, add the silent fact,
	// and, unless Chosen(e.Call.Reason), push the one spoken sentence. The
	// session keeps it until Release.
	Ended(e Ended)
}

// Agent is who is called.
type Agent struct {
	Spoken       string // the name in the sentences, "blog"
	CanInterrupt bool   // voice.fullDuplex of agy's own settings
	Version      string // agy's, for the log; "" when it is not known
}

// Ended is a call that is over.
type Ended struct {
	Call Call // StateDesk, with Reason and Text
	// On is when the agent answered, zero when it never did: then there is no
	// fact to tell.
	On, Off time.Time
}

// Line is a call that is on. agy's is the only one now; a voice that Sheepdog
// gives to another program later is a second one.
type Line interface {
	// Mic never blocks and copies; the line fills the pauses with silence. Of
	// more than MicBuffer the oldest sound goes first.
	Mic(pcm16k []byte)
	// Out is never closed.
	Out() <-chan Out
	// Done gives one value, when the line ended by itself.
	Done() <-chan End
	// Close ends the line and returns when nothing of it is left. Twice is fine.
	Close()
	Stats() Stats
}

// Out is sound at 24 kHz, or Clear: what was sent before and is not heard yet
// is not to be heard.
type Out struct {
	PCM   []byte
	Clear bool
}

// End is why a line ended: ReasonHungUp, ReasonChanged or ReasonFailed.
type End struct{ Reason string }

// Stats counts bytes of sound: Up to the agent without the filling, Dropped of
// it for being late, Down from the agent.
type Stats struct{ Up, Dropped, Down int64 }

// Dialer waits for the two connections of the process tree pids, calling ring
// (the key press) once it listens for them. It gives up after RingTimeout. An
// error is ErrNoAnswer, ErrChanged, ErrUnchecked, the one of ring or of ctx.
type Dialer interface {
	Dial(ctx context.Context, pids func() []int, ring func(context.Context) error) (Line, error)
}

// The errors of Dial.
var (
	ErrNoAnswer  = errors.New("voicecall: the agent did not connect")
	ErrChanged   = errors.New("voicecall: the agent speaks another protocol")
	ErrUnchecked = errors.New("voicecall: cannot check which process connected")
)

// The times of a call.
const (
	HoldTimeout = 4 * time.Second  // for the front desk's sentence
	RingTimeout = 5 * time.Second  // from the open door to both connections
	WaitTimeout = 30 * time.Second // without a client
	IdleTimeout = 10 * time.Minute // nobody speaks
	TailTimeout = 3 * time.Second  // for a sentence that the end of the call cuts
)

// The audio of the agent's program. Both directions are s16le mono.
const (
	UpRate     = wsproto.ClientSampleRate
	DownRate   = wsproto.ServerSampleRate
	FrameEvery = 20 * time.Millisecond
	FrameBytes = UpRate / 50 * 2 // one FrameEvery
	// MicBuffer is the most sound that waits for the agent: 1 s.
	MicBuffer = UpRate * 2
	// OutBuffer is the most sound that waits for the Phone: 2 s, or one frame.
	OutBuffer = 2 * DownRate * 2
	// MaxFrame is the longest frame taken from the agent.
	MaxFrame = 1 << 20
)

// The clients' playback buffer while a call is on, the third profile beside
// gemini and openai.
const (
	PlaybackStart = 250 * time.Millisecond
	PlaybackCap   = 800 * time.Millisecond
)

// The address.
const (
	// EnvMic is the variable that gives agy its microphone and speaker.
	EnvMic = "ANTIGRAVITY_MIC"
	// The port is chosen once from PortMin to PortMax and kept in FileName of
	// the data directory, with the agreement.
	PortMin  = 20000
	PortMax  = 29999
	FileName = "voicecall.json"
)

// MaxLastLine is the longest line of the agent's program that is shown.
const MaxLastLine = 200

// Call is the one call on the wire.
type Call = wsproto.Call

// The states of a call, and StateAgree, which is none: a spoken wish before the
// agreement.
const (
	StateDesk    = wsproto.CallDesk
	StateRinging = wsproto.CallRinging
	StateOn      = wsproto.CallOn
	StateWaiting = wsproto.CallWaiting
	StateAgree   = wsproto.CallAgree
)

// Why a call ended.
const (
	ReasonBack        = "back"         // Back to Sheepdog, or Cancel
	ReasonHungUp      = "hung_up"      // the agent's program ended it
	ReasonAgentEnded  = "agent_ended"  // the same, and it says why
	ReasonNoAnswer    = "no_answer"    // ringing failed: offer Try again
	ReasonChanged     = "changed"      // another protocol
	ReasonOffline     = "offline"      // no client for WaitTimeout, or while ringing
	ReasonReplaced    = "replaced"     // a client without calls took the voice
	ReasonIdle        = "idle"         // nobody spoke for IdleTimeout
	ReasonSwitchedOff = "switched_off" // in Settings
	ReasonRestarted   = "restarted"    // the daemon stops
	ReasonFailed      = "failed"       // the sound stopped getting through
)

// Reasons are all of them.
var Reasons = []string{
	ReasonBack, ReasonHungUp, ReasonAgentEnded, ReasonNoAnswer, ReasonChanged, ReasonOffline,
	ReasonReplaced, ReasonIdle, ReasonSwitchedOff, ReasonRestarted, ReasonFailed,
}

// Chosen reports whether the person ended the call, so that nothing is said.
func Chosen(reason string) bool { return reason == ReasonBack || reason == ReasonSwitchedOff }

// EndText is the sentence of an end, "" for one that needs none. line is
// Host.LastLine.
func EndText(reason, spoken, line string) string {
	says := ""
	if line != "" {
		says = " Antigravity says: " + line
	}
	switch reason {
	case ReasonHungUp:
		return "The " + AgentName(spoken) + " hung up."
	case ReasonAgentEnded:
		return "The call ended." + says
	case ReasonNoAnswer:
		return "Could not reach the " + AgentName(spoken) + "." + says
	case ReasonChanged:
		return "Antigravity has changed how its voice connects. Update Sheepdog to talk to it."
	case ReasonOffline:
		return "The call ended while you were offline."
	case ReasonIdle:
		return "The call ended because nobody spoke for 10 minutes."
	case ReasonSwitchedOff:
		return "The call ended because voice calls were switched off."
	case ReasonRestarted:
		return "The call ended because Sheepdog restarted."
	case ReasonFailed:
		return "The call ended because the sound no longer got through."
	}
	return ""
}

// AgentName is a spoken name in a sentence: "blog" and "blog agent" are both
// "blog agent".
func AgentName(spoken string) string {
	if s := strings.ToLower(spoken); s == "agent" || strings.HasSuffix(s, " agent") {
		return spoken
	}
	return strings.TrimSpace(spoken + " agent")
}

// Who started a call, for the log.
const (
	ViaAgent = "agent" // the agent's page
	ViaVoice = "voice" // the voice screen
	ViaWords = "words" // "put me through to the blog agent"
)

// Refusal is a call that does not start, and the body of its answer.
type Refusal struct {
	Reason string `json:"reason"`
	Text   string `json:"error"`
}

func (r *Refusal) Error() string { return r.Text }

// RefusalStatus is the status of every Refusal.
const RefusalStatus = http.StatusConflict

// Why a call does not start.
const (
	RefuseAgreeFirst    = "agree_first"
	RefuseNoLine        = "no_line"
	RefuseOtherComputer = "other_computer"
	RefuseInCall        = "in_call"
	RefuseQuestionOpen  = "question_open"
	RefuseNoVoice       = "no_voice" // the caller does not hold the voice
	RefuseNotSupported  = "not_supported"
	RefuseTyping        = "typing"    // unsent words on the agent's screen
	RefuseNotReady      = "not_ready" // its screen cannot be read, or has no input box
)

// RefusalText is the sentence of each. An Offer that cannot has the same.
var RefusalText = map[string]string{
	RefuseAgreeFirst:    "I need your OK on the screen first.",
	RefuseNoLine:        "It was started before calls were on, or outside Sheepdog. Start a new agent to talk.",
	RefuseOtherComputer: "Voice calls work only for agents on the computer you are connected to.",
	RefuseInCall:        "You are already on a call.",
	RefuseQuestionOpen:  "This agent is waiting for an answer. Answer it first, then talk to it.",
	RefuseNoVoice:       "Connect the voice on this device first.",
	RefuseNotSupported:  "This agent has no voice of its own.",
	RefuseTyping:        "Words that were not sent stand in this agent's terminal. Send or delete them first, then talk to it.",
	RefuseNotReady:      "Sheepdog can't tell whether this agent is ready. Look at its terminal, then try again.",
}

// Refuse makes the Refusal of a reason.
func Refuse(reason string) *Refusal { return &Refusal{Reason: reason, Text: RefusalText[reason]} }

// Offer is the "call" of an agent in GET /api/state. An agent of a kind without
// a voice, and one of a factory project, has none. Voice is set when Can is,
// Reason (a Refuse… constant) and Why, its sentence, when it is not.
type Offer struct {
	Can    bool   `json:"can"`
	Voice  string `json:"voice,omitempty"`
	Reason string `json:"reason,omitempty"`
	Why    string `json:"why,omitempty"`
}

// Cannot is the Offer of an agent that cannot be called now.
func Cannot(reason string) Offer { return Offer{Reason: reason, Why: RefusalText[reason]} }

// Whose voice an Offer is.
const (
	VoiceOwn      = "own"      // the program's own
	VoiceSheepdog = "sheepdog" // kept for later: Sheepdog speaks for it
)

// Agreement is "voice_calls" in GET /api/settings: off, or on with who agreed
// and when. PUT takes true or false.
type Agreement struct {
	On     bool      `json:"on"`
	At     time.Time `json:"at,omitzero"`
	Device string    `json:"device,omitempty"`
}

// EndRequest is the body of POST /api/call/end.
type EndRequest struct {
	ID string `json:"id"`
}

// LogType is the event of a call: metadata only. The supervisor's line for a
// question that closed in a call has "answered", one of Answered….
const (
	LogType        = "voice.call"
	AnsweredInCall = "in_call"
	AnsweredTap    = "tap"
)
