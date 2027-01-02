// Package wsproto defines the JSON control messages exchanged over the
// browser ↔ daemon WebSocket (dev/reference/ws-contract.md). Binary frames carry raw
// PCM16 and need no types; every text frame is one Message.
//
// Both the WS server (WP5/WP7) and the tests for the browser page (WP6)
// import this package so the two sides cannot drift apart.
package wsproto

import (
	"encoding/json"
	"fmt"
	"time"
)

// Audio formats of the binary frames.
const (
	// ClientSampleRate is the sample rate of client→server PCM16 frames.
	ClientSampleRate = 16000
	// ServerSampleRate is the sample rate of server→client PCM16 frames.
	ServerSampleRate = 24000
)

// Protocol versions of the /ws contract (dev/reference/ws-contract.md "Protocol
// version and handshake"). ProtocolVersion is what this build speaks;
// MinProtocolVersion is the oldest client protocol the daemon still
// serves. A client that never sends client-ready is refused.
const (
	ProtocolVersion    = 1
	MinProtocolVersion = 1
)

// CloseProtocolUnsupported is the WebSocket close code the daemon uses
// after rejecting a client whose protocol is below its minimum (an
// application code, 4000–4999).
const CloseProtocolUnsupported = 4001

// ReasonProtocolTooOld is the status reason (voice "closed") sent to a
// client whose protocol is below the daemon's minimum.
const ReasonProtocolTooOld = "protocol_too_old"

// Features a bot-ready message can list: optional parts of the contract
// (and the HTTP API next to it) this daemon serves, so a client can
// branch on a name instead of a version number.
const (
	// FeaturePlayback: playback reports drive "speaking" and cut-off
	// transcripts ("Playback reports").
	FeaturePlayback = "playback"
	// FeatureSpeaking: the client speech detector ("Client speech
	// detector").
	FeatureSpeaking = "speaking"
	// FeatureSilence: the silence gate ("Silence gate").
	FeatureSilence = "silence"
	// FeatureProvider: status.provider and the runtime voice provider
	// switch ("Voice provider"); absent with --voice=off.
	FeatureProvider = "provider"
	// FeatureHistory: /events resume, GET /api/conversation, POST
	// /api/conversation/reset and POST /api/pending/answer ("History
	// and resume").
	FeatureHistory = "history"
	// FeaturePush: APNs registration (dev/reference/push.md); absent when the
	// daemon has no push service.
	FeaturePush = "push"
	// FeatureModels: the orchestrator model picker (GET /api/brain/models, PUT
	// /api/brain/model); absent when the orchestrator is off.
	FeatureModels = "models"
	// FeatureScreen: the agent window over /ws (screen-subscribe,
	// screen-unsubscribe, screen, screen-error; "Agent window over /ws");
	// absent when the daemon has no supervisor.
	FeatureScreen = "screen"
	// FeatureFeedback: POST /api/feedback (the user's "that paused"
	// marks) and the client's drain messages ("Feedback and drains").
	FeatureFeedback = "feedback"
	// FeatureCards: the client's visibility reports and the daemon's
	// card messages (the orchestrator's show tool; "Cards").
	FeatureCards = "cards"
	// FeatureTerm: the terminal socket GET /term (dev/reference/term-contract.md);
	// listed only when herdr is new enough for its terminal bridge.
	FeatureTerm = "term"
	// FeatureVoiceCommand: the voice-command message and POST
	// /api/voice/stop and /ptt ("Voice commands over HTTP"); listed when a
	// voice is configured.
	FeatureVoiceCommand = "voice-command"
	// FeatureScreenANSI: screen frames and ?ansi=1 on the screen route
	// give the visible screen with SGR colours.
	FeatureScreenANSI = "screen-ansi"
	// FeatureChat: an agent's conversation, GET /api/agents/{pane_id}/chat.
	FeatureChat = "chat"
	// FeatureSearch: words looked for in the agents' chats, POST
	// /api/agents/search.
	FeatureSearch = "search"
	// FeatureSlashCommands: what to offer while "/" is typed to an agent, GET
	// /api/agents/{pane_id}/commands.
	FeatureSlashCommands = "slash-commands"
	// FeatureHeldMessage: held_message on an agent of /api/state and POST
	// /api/agents/{pane_id}/held, /held/take and /held/send.
	FeatureHeldMessage = "held-message"
	// FeatureAgentActions: the user's own agent and space actions — GET
	// /api/spaces and the /api/spaces/{id}/… routes, POST /api/agents (new agent) and POST
	// /api/agents/{pane_id}/rename|interrupt|close.
	FeatureAgentActions = "agent-actions"
	// FeatureAgentModel: POST /api/agents takes "model", and a kind of
	// GET /api/spaces may list "models".
	FeatureAgentModel = "agent-model"
	// FeatureNewAgentAttachments: POST /api/attachments takes a file before
	// its agent exists, for New agent's first prompt.
	FeatureNewAgentAttachments = "new-agent-attachments"
	// FeatureAgentReopen: ended_agents in /api/state and POST
	// /api/agents/reopen.
	FeatureAgentReopen = "agent-reopen"
	// FeatureAgentEarlier: the conversations from before, GET
	// /api/agents/earlier; POST /api/agents/reopen opens them too.
	FeatureAgentEarlier = "agent-earlier"
	// FeaturePlanUsage: what is left of the user's own subscription, POST
	// /api/usage/{kind}.
	FeaturePlanUsage = "plan-usage"
	// FeatureUsagePage: the page Usage, GET /api/usage/kinds, and groups and
	// limits past their reset in POST /api/usage/{kind}.
	FeatureUsagePage = "usage-page"
	// FeatureAttention: /api/state gives each agent an "attention" (group,
	// unread, pinned, …) beside attention_counts; POST
	// /api/agents/{pane_id}/seen and /pin; the agent.attention event.
	FeatureAttention = "attention"
	// FeatureSpaceMute: POST /api/spaces/{id}/mute, space_mutes in
	// /api/state, muted on a space and the space.muted event.
	FeatureSpaceMute = "space-mute"
	// FeatureFiles: the read-only file browser, GET
	// /api/agents/{pane_id}/files[/{path}] and /api/spaces/{id}/files[/{path}]
	// ("Files").
	FeatureFiles = "files"
	// FeatureFolders: the folder picker, GET /api/folders[?path=]
	// ("Folders").
	FeatureFolders = "folders"
	// FeatureFoldersCreate: POST /api/folders, a new folder inside a
	// project root ("Folders").
	FeatureFoldersCreate = "folders.create"
	// FeaturePlans: the plans assistants proposed, GET /api/plans and the
	// /api/plans/{id} routes ("Plans"); absent when plans.json cannot be read.
	FeaturePlans = "plans"
	// FeatureProjects: one conversation with a lead and its threads, the
	// /api/projects routes, and "projects" in /api/state ("Projects"). No
	// answer lists it before the daemon serves them.
	FeatureProjects = "projects"
	// FeatureProjectGoalOptional: POST /api/projects takes no goal, and the
	// first message to that project becomes it ("Projects"). Always with
	// FeatureProjects.
	FeatureProjectGoalOptional = "project-goal-optional"
	// FeatureProjectSuggest: threads the lead suggests and a device starts
	// ("suggestions" of a project and its route), and where a project stands in
	// a list ("group"). Always with FeatureProjects.
	FeatureProjectSuggest = "project-suggest"
	// FeatureProjectThreadSay: the owner writes to a thread that ended, and it
	// works again ("say", "said" and "earlier" of a thread and its route).
	// Always with FeatureProjects.
	FeatureProjectThreadSay = "project-thread-say"
	// FeatureVoiceCall: a call put through to an agent's own voice: the call
	// message, "call" on an agent of /api/state, POST
	// /api/agents/{pane_id}/call, POST /api/call/end and voice_calls in
	// /api/settings ("Voice calls"). A client that knows calls lists it in
	// its client-ready. No daemon lists it before it serves them.
	FeatureVoiceCall = "voice-call"
	// FeaturePendingEdit: the change a question is about: edit on a question of
	// /api/state, GET /api/pending/{id}/edit, and edit_hash and edit_seen on
	// POST /api/pending/answer ("The edit").
	FeaturePendingEdit = "pending-edit"
	// FeatureAgentLater: POST /api/agents/{pane_id}/put-away and /later, and
	// put_away, later and back_from_later in an agent's attention ("Later and
	// Put away").
	FeatureAgentLater = "agent-later"
	// FeatureAgentPlan: plan on an agent of /api/state and GET
	// /api/agents/{pane_id}/plan ("An agent's plan").
	FeatureAgentPlan = "agent-plan"
	// FeatureAgentRunning: running on an agent of /api/state, still_running in
	// its attention and GET /api/agents/{pane_id}/running ("What still runs").
	FeatureAgentRunning = "agent-running"
	// FeatureUsageLimit: usage_limit on an agent of /api/state ("Stopped at a
	// usage limit").
	FeatureUsageLimit = "usage-limit"
)

// Message types. Client→server: client-ready, mute, silence, speaking,
// playback, drain, cancel, text, ping, screen-subscribe, screen-unsubscribe,
// visibility. Server→client: bot-ready, flush, status, transcript, error,
// pong, screen, screen-error, card, voice-command, call.
const (
	TypeClientReady = "client-ready"
	TypeBotReady    = "bot-ready"
	TypeMute        = "mute"
	TypeSilence     = "silence"
	TypeSpeaking    = "speaking"
	TypePlayback    = "playback"
	TypeDrain       = "drain"
	TypeCancel      = "cancel"
	TypeText        = "text"
	TypePing        = "ping"
	TypeFlush       = "flush"
	TypeStatus      = "status"
	TypeTranscript  = "transcript"
	TypeError       = "error"
	TypePong        = "pong"

	TypeScreenSubscribe   = "screen-subscribe"
	TypeScreenUnsubscribe = "screen-unsubscribe"
	TypeScreen            = "screen"
	TypeScreenError       = "screen-error"

	TypeVisibility = "visibility"
	TypeCard       = "card"

	TypeVoiceCommand = "voice-command"

	TypeCall = "call"
)

// Actions of a voice-command message (dev/reference/ws-contract.md "Voice
// commands over HTTP").
const (
	// ActionStop: the speech was cut; the client drops what it plays.
	ActionStop = "stop"
	// ActionPTT: hold-to-talk; On says whether to open the microphone.
	ActionPTT = "ptt"
	// ActionMute: POST /api/voice/mute; On says whether to mute. A client
	// that owns its mute state takes this as the user's own mute.
	ActionMute = "mute"
)

// Voice states carried by a status message.
const (
	VoiceConnecting   = "connecting"
	VoiceConnected    = "connected"
	VoiceReconnecting = "reconnecting"
	VoiceClosed       = "closed"
)

// Playback states carried by a playback message (dev/reference/ws-contract.md
// "Playback reports").
const (
	PlaybackStarted = "started"
	PlaybackDrained = "drained"
	PlaybackFlushed = "flushed"
)

// Transcript directions.
const (
	DirIn  = "in"  // what the model heard from the user
	DirOut = "out" // what the model is saying
)

// ClientInfo identifies the client in a client-ready message.
type ClientInfo struct {
	// Name is the client ("sheepdog-ios", "sheepdog-voice").
	Name string `json:"name"`
	// Version is the client's own version ("0.1.0 (10)").
	Version string `json:"version"`
	// Platform is where it runs ("ios", "web").
	Platform string `json:"platform"`
}

// DaemonInfo identifies the daemon in a bot-ready message.
type DaemonInfo struct {
	// Version is the daemon's binary version (as /api/hello "version").
	Version string `json:"version"`
}

// Screen is one frame of an agent's window on a screen message: the body
// of GET /api/agents/{pane_id}/screen without "unchanged" (a frame is only
// sent when it changed).
type Screen struct {
	PaneID     string `json:"pane_id"`
	Alias      string `json:"alias"`
	Spoken     string `json:"spoken,omitempty"`
	Kind       string `json:"kind,omitempty"`
	State      string `json:"state"`
	StateSince string `json:"state_since,omitempty"`
	Text       string `json:"text"`
	Lines      int    `json:"lines"`
	Truncated  bool   `json:"truncated"`
	Hash       string `json:"hash"`
	// ANSI marks Text as SGR-coloured lines (feature screen-ansi).
	ANSI bool `json:"ansi,omitempty"`
}

// Card is a card on a card message: something the orchestrator put on
// the user's screen ("Cards"). Kind card carries Title and Markdown;
// agent names the agent whose window it opens (PaneID); excerpt adds
// Text, the agent's screen lines verbatim; approval adds the open
// question (PendingID, Question, Command, Options), read-only.
type Card struct {
	ID        string       `json:"card_id"`
	Kind      string       `json:"kind"`
	At        string       `json:"at"`
	Title     string       `json:"title"`
	Markdown  string       `json:"markdown,omitempty"`
	Agent     string       `json:"agent,omitempty"`
	Spoken    string       `json:"spoken,omitempty"`
	PaneID    string       `json:"pane_id,omitempty"`
	Text      string       `json:"text,omitempty"`
	PendingID string       `json:"pending_id,omitempty"`
	Question  string       `json:"question,omitempty"`
	Command   string       `json:"command,omitempty"`
	Options   []CardOption `json:"options,omitempty"`
}

// CardOption is one option of an approval card's question (as
// /api/state's pending_action lists it).
type CardOption struct {
	Index   int      `json:"index"`
	Label   string   `json:"label"`
	Keys    []string `json:"keys"`
	Default bool     `json:"default"`
}

// Card kinds.
const (
	CardKindCard     = "card"
	CardKindAgent    = "agent"
	CardKindExcerpt  = "excerpt"
	CardKindApproval = "approval"
)

// Call is the one voice call on a call message ("Voice calls"). The desk
// before any call is State alone. Since is UTC in whole seconds: when the
// ringing began, when the agent answered (waiting does not change it), and
// at the desk when the call ended.
type Call struct {
	ID     string    `json:"id,omitempty"`
	PaneID string    `json:"pane_id,omitempty"`
	Spoken string    `json:"spoken,omitempty"`
	State  string    `json:"state"`
	Since  time.Time `json:"since,omitzero"`
	// CanInterrupt: the agent listens while it speaks.
	CanInterrupt bool `json:"can_interrupt"`
	// Reason is why a call ended (voicecall.Reason…), and Text the sentence
	// to show as it is, absent when there is nothing to say.
	Reason string `json:"reason,omitempty"`
	Text   string `json:"text,omitempty"`
}

// States of a Call.
const (
	CallDesk    = "desk"    // the front desk has the voice
	CallRinging = "ringing" // the agent is being reached
	CallOn      = "on"      // the person talks with the agent
	CallWaiting = "waiting" // on, and the client is away
	// CallAgree is no state of a call: the person asked by voice, and must
	// agree on the screen first.
	CallAgree = "agree"
)

// Message is the union of all control messages. Type selects which of the
// optional fields are meaningful; unused fields are omitted on the wire.
type Message struct {
	Type string `json:"type"`

	// client-ready and bot-ready (dev/reference/ws-contract.md "Protocol version
	// and handshake"): the protocol the client speaks / the daemon will
	// speak on this connection, who is talking, and the daemon's
	// optional features (on client-ready, the ones the client knows and the
	// daemon must be told of: FeatureVoiceCall). MinProtocol (bot-ready) is the oldest client
	// protocol the daemon serves.
	Protocol    *int        `json:"protocol,omitempty"`
	MinProtocol *int        `json:"min_protocol,omitempty"`
	Client      *ClientInfo `json:"client,omitempty"`
	Daemon      *DaemonInfo `json:"daemon,omitempty"`
	Features    []string    `json:"features,omitempty"`

	// mute, silence and speaking; voice-command with action ptt
	On *bool `json:"on,omitempty"`
	// silence (on: true) and ping / client-ready timing stamps (optional,
	// dev/reference/ws-contract.md "Silence gate"): SpeechEndMs is client
	// monotonic ms elapsed since the last voiced frame in the open segment
	// (omitted when 0 voiced frames occurred); Seq is cumulative binary
	// PCM frames sent on this socket so far; MonoMs is the client's
	// monotonic clock in ms when sent; RTTMs is the latest /ws ping→pong
	// round-trip ms.
	SpeechEndMs *int   `json:"speech_end_ms,omitempty"`
	Seq         *int   `json:"seq,omitempty"`
	MonoMs      *int64 `json:"mono_ms,omitempty"`
	RTTMs       *int   `json:"rtt_ms,omitempty"`

	// playback: the client's player started, drained or flushed, and
	// how much of the current spoken run it played (ms of the 24 kHz
	// stream the daemon sent).
	State    string `json:"state,omitempty"`
	PlayedMs *int   `json:"played_ms,omitempty"`

	// drain: the client's player ran dry (dev/reference/ws-contract.md "Feedback
	// and drains"). At is when, on the client's clock (RFC 3339 with
	// milliseconds); PlayedMs and ReceivedMs are the run's stream ms
	// played and received by then, BufferMs what the client believed was
	// still buffered (0 for an ordinary dry ring: more than 0 means
	// audio the player dropped). Reason says how the client noticed it.
	At         string `json:"at,omitempty"`
	ReceivedMs *int   `json:"received_ms,omitempty"`

	// ping (optional client counters, mirrored into web.client.stats)
	GatedFrames *int `json:"gated_frames,omitempty"`
	Peak        *int `json:"peak,omitempty"`
	// Underruns, Drains and BufferMs are the playback worklet's jitter
	// buffer stats (audio-util.js Player), reported so the daemon's
	// web.client.stats carries the browser's underrun count and current
	// buffer target/level without a separate channel.
	Underruns *int `json:"underruns,omitempty"`
	Drains    *int `json:"drains,omitempty"`
	BufferMs  *int `json:"buffer_ms,omitempty"`
	// Rate and StretchedMs are the adaptive time-stretch's current
	// playback rate and the total wall-clock ms played at a rate other
	// than 1.0, dev/reference/ws-contract.md "Playback jitter buffer".
	Rate        *float64 `json:"rate,omitempty"`
	StretchedMs *int     `json:"stretched_ms,omitempty"`
	// AudioState is the page's AudioContext state ("running",
	// "suspended", "interrupted", "closed"): a context that is not
	// running plays nothing, and its worklet stops reporting, so the
	// playback counters above stay frozen at their last values.
	AudioState string `json:"audio_state,omitempty"`
	// AEC is whether the microphone's echo cancellation is on, as the
	// browser reports it (track.getSettings().echoCancellation):
	// AECOn, AECOff or AECUnknown. Other values are ignored.
	AEC string `json:"aec,omitempty"`

	// text (client→server: simulated utterance) and transcript (server→client)
	Text string `json:"text,omitempty"`

	// status
	Voice   string `json:"voice,omitempty"`
	Muted   *bool  `json:"muted,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Stalled bool   `json:"stalled,omitempty"`
	// Provider is the voice provider behind the session ("gemini",
	// "openai"); set on status messages when a voice is configured.
	Provider string `json:"provider,omitempty"`

	// transcript
	Dir   string `json:"dir,omitempty"`
	Final *bool  `json:"final,omitempty"`

	// error and screen-error
	Message string `json:"message,omitempty"`
	// error about an account problem (dev/reference/ws-contract.md "Account
	// problems"): Problem is invalid_key, quota or balance, Role what it
	// blocks (orchestrator, voice), Provider (above) the service, and Fix
	// the one-line fix. Absent on any other error.
	Problem string `json:"problem,omitempty"`
	Role    string `json:"role,omitempty"`
	Fix     string `json:"fix,omitempty"`

	// screen-subscribe (PaneID), screen-error (PaneID, Ended) and
	// screen (Screen): the agent window over /ws. Ended is set on a
	// screen-error that ended the subscription.
	PaneID string  `json:"pane_id,omitempty"`
	Screen *Screen `json:"screen,omitempty"`
	Ended  bool    `json:"ended,omitempty"`

	// visibility (client→server): whether the client's screen is
	// visible (the app in the foreground, the page not hidden) and its
	// voice screen is the one in front. card (server→client): Card.
	Visible     *bool `json:"visible,omitempty"`
	VoiceScreen *bool `json:"voice_screen,omitempty"`
	Card        *Card `json:"card,omitempty"`

	// voice-command (server→client): Action is ActionStop, ActionPTT (On
	// says whether to talk) or ActionMute (On says whether to mute).
	Action string `json:"action,omitempty"`

	// call (server→client)
	Call *Call `json:"call,omitempty"`
}

// ClientReady builds the client→server handshake message, the first text
// frame a protocol-aware client sends.
func ClientReady(protocol int, client ClientInfo) Message {
	return Message{Type: TypeClientReady, Protocol: &protocol, Client: &client}
}

// BotReady builds the server→client reply to ClientReady: the protocol
// the daemon speaks on this connection, the oldest it serves, its
// version and its features.
func BotReady(protocol, minProtocol int, daemonVersion string, features []string) Message {
	return Message{Type: TypeBotReady, Protocol: &protocol, MinProtocol: &minProtocol, Daemon: &DaemonInfo{Version: daemonVersion}, Features: features}
}

// Mute builds a client→server mute message.
func Mute(on bool) Message { return Message{Type: TypeMute, On: &on} }

// Silence builds a client→server silence-gate message: on means the
// client's capture gate closed (near-zero input, no frames follow until
// off). See dev/reference/ws-contract.md, "Silence gate".
func Silence(on bool) Message { return Message{Type: TypeSilence, On: &on} }

// Speaking builds a client→server speech-detector message: on means the
// client hears the user speaking. See dev/reference/ws-contract.md, "Client
// speech detector".
func Speaking(on bool) Message { return Message{Type: TypeSpeaking, On: &on} }

// Playback builds a client→server playback report.
func Playback(state string, playedMs int) Message {
	return Message{Type: TypePlayback, State: state, PlayedMs: &playedMs}
}

// Drain builds a client→server drain message; at is RFC 3339 and reason
// may be empty.
func Drain(at string, bufferMs, playedMs, receivedMs int, reason string) Message {
	return Message{Type: TypeDrain, At: at, BufferMs: &bufferMs, PlayedMs: &playedMs, ReceivedMs: &receivedMs, Reason: reason}
}

// Drain reasons (Message.Reason on a drain message).
const (
	// DrainDry: the predicted playhead ran out of audio.
	DrainDry = "dry"
	// DrainEarly: the player said it had finished before the predicted
	// playhead got there (iOS: an engine restart discards what was
	// scheduled); BufferMs is the audio that never played.
	DrainEarly = "early"
)

// Cancel builds the client→server "stop" message.
func Cancel() Message { return Message{Type: TypeCancel} }

// SimulateText builds a client→server simulated utterance.
func SimulateText(text string) Message { return Message{Type: TypeText, Text: text} }

// Values of Message.AEC (ping).
const (
	AECOn      = "true"
	AECOff     = "false"
	AECUnknown = "unknown"
)

// ValidAEC reports whether v is one of the ping's aec values.
func ValidAEC(v string) bool { return v == AECOn || v == AECOff || v == AECUnknown }

// Ping builds a client→server liveness probe.
func Ping() Message { return Message{Type: TypePing} }

// Flush builds the server→client "drop your playback buffer" message.
func Flush() Message { return Message{Type: TypeFlush} }

// Status builds a server→client status message. reason may be empty.
func Status(voice string, muted bool, reason string) Message {
	return Message{Type: TypeStatus, Voice: voice, Muted: &muted, Reason: reason}
}

// Transcript builds a server→client transcript fragment.
func Transcript(dir, text string, final bool) Message {
	return Message{Type: TypeTranscript, Dir: dir, Text: text, Final: &final}
}

// Error builds a server→client non-fatal error message.
func Error(msg string) Message { return Message{Type: TypeError, Message: msg} }

// AccountError builds the error message for an account problem: the
// plain sentence naming the service, and the problem, the role it
// blocks, the provider and the fix as fields.
func AccountError(msg, problem, role, provider, fix string) Message {
	return Message{Type: TypeError, Message: msg, Problem: problem, Role: role, Provider: provider, Fix: fix}
}

// Pong builds the reply to Ping.
func Pong() Message { return Message{Type: TypePong} }

// VoiceStop builds the server→client voice-command message that tells
// the client its speech was cut.
func VoiceStop() Message { return Message{Type: TypeVoiceCommand, Action: ActionStop} }

// VoicePTT builds the server→client voice-command message for
// hold-to-talk: on opens the client's microphone, off closes it.
func VoicePTT(on bool) Message {
	return Message{Type: TypeVoiceCommand, Action: ActionPTT, On: &on}
}

// VoiceMute builds the server→client voice-command message for a mute
// from another client (POST /api/voice/mute): on mutes, off unmutes.
func VoiceMute(on bool) Message {
	return Message{Type: TypeVoiceCommand, Action: ActionMute, On: &on}
}

// ScreenSubscribe builds the client→server request for an agent's window.
func ScreenSubscribe(paneID string) Message {
	return Message{Type: TypeScreenSubscribe, PaneID: paneID}
}

// ScreenUnsubscribe builds the client→server end of the subscription.
func ScreenUnsubscribe() Message { return Message{Type: TypeScreenUnsubscribe} }

// ScreenFrame builds a server→client screen frame.
func ScreenFrame(s Screen) Message { return Message{Type: TypeScreen, Screen: &s} }

// ScreenError builds a server→client screen-error; ended means the
// subscription is over.
func ScreenError(paneID, msg string, ended bool) Message {
	return Message{Type: TypeScreenError, PaneID: paneID, Message: msg, Ended: ended}
}

// Visibility builds the client→server visibility report.
func Visibility(visible, voiceScreen bool) Message {
	return Message{Type: TypeVisibility, Visible: &visible, VoiceScreen: &voiceScreen}
}

// CardFrame builds a server→client card message.
func CardFrame(c Card) Message { return Message{Type: TypeCard, Card: &c} }

// CallFrame builds a server→client call message.
func CallFrame(c Call) Message { return Message{Type: TypeCall, Call: &c} }

// validate checks that the fields the state requires are present.
func (c *Call) validate() error {
	if c == nil {
		return fmt.Errorf("wsproto: call: missing \"call\"")
	}
	switch c.State {
	case CallDesk:
		if c.ID == "" { // no call before
			return nil
		}
		if c.Reason == "" {
			return fmt.Errorf("wsproto: call: an ended call without \"reason\"")
		}
	case CallRinging, CallOn, CallWaiting:
		if c.ID == "" {
			return fmt.Errorf("wsproto: call: %s: missing \"id\"", c.State)
		}
	case CallAgree:
	default:
		return fmt.Errorf("wsproto: call: bad state %q", c.State)
	}
	if c.PaneID == "" || c.Spoken == "" || c.Since.IsZero() {
		return fmt.Errorf("wsproto: call: %s: missing \"pane_id\", \"spoken\" or \"since\"", c.State)
	}
	return nil
}

// Parse decodes one text frame and validates the fields the type requires.
func Parse(data []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		return Message{}, fmt.Errorf("wsproto: %w", err)
	}
	if err := m.Validate(); err != nil {
		return Message{}, err
	}
	return m, nil
}

// Validate checks that the fields required by m.Type are present.
func (m Message) Validate() error {
	if (m.SpeechEndMs != nil && *m.SpeechEndMs < 0) ||
		(m.Seq != nil && *m.Seq < 0) ||
		(m.MonoMs != nil && *m.MonoMs < 0) ||
		(m.RTTMs != nil && *m.RTTMs < 0) {
		return fmt.Errorf("wsproto: %s: negative timing stamp", m.Type)
	}
	switch m.Type {
	case TypeClientReady:
		if m.Protocol == nil {
			return fmt.Errorf("wsproto: client-ready: missing \"protocol\"")
		}
	case TypeBotReady:
		if m.Protocol == nil {
			return fmt.Errorf("wsproto: bot-ready: missing \"protocol\"")
		}
		if m.Daemon == nil {
			return fmt.Errorf("wsproto: bot-ready: missing \"daemon\"")
		}
	case TypeMute, TypeSilence, TypeSpeaking:
		if m.On == nil {
			return fmt.Errorf("wsproto: %s: missing \"on\"", m.Type)
		}
	case TypePlayback:
		switch m.State {
		case PlaybackStarted:
		case PlaybackDrained, PlaybackFlushed:
			if m.PlayedMs == nil {
				return fmt.Errorf("wsproto: playback: %s: missing \"played_ms\"", m.State)
			}
		default:
			return fmt.Errorf("wsproto: playback: bad state %q", m.State)
		}
		if m.PlayedMs != nil && *m.PlayedMs < 0 {
			return fmt.Errorf("wsproto: playback: negative \"played_ms\"")
		}
	case TypeDrain:
		if m.At == "" {
			return fmt.Errorf("wsproto: drain: missing \"at\"")
		}
		if _, err := time.Parse(time.RFC3339Nano, m.At); err != nil {
			return fmt.Errorf("wsproto: drain: bad \"at\": %v", err)
		}
		if m.PlayedMs == nil || m.BufferMs == nil {
			return fmt.Errorf("wsproto: drain: missing \"played_ms\" or \"buffer_ms\"")
		}
		if *m.PlayedMs < 0 || *m.BufferMs < 0 || (m.ReceivedMs != nil && *m.ReceivedMs < 0) {
			return fmt.Errorf("wsproto: drain: negative duration")
		}
	case TypeText:
		if m.Text == "" {
			return fmt.Errorf("wsproto: text: missing \"text\"")
		}
	case TypeStatus:
		switch m.Voice {
		case VoiceConnecting, VoiceConnected, VoiceReconnecting, VoiceClosed:
		default:
			return fmt.Errorf("wsproto: status: bad voice %q", m.Voice)
		}
	case TypeTranscript:
		if m.Dir != DirIn && m.Dir != DirOut {
			return fmt.Errorf("wsproto: transcript: bad dir %q", m.Dir)
		}
	case TypeError:
		if m.Message == "" {
			return fmt.Errorf("wsproto: error: missing \"message\"")
		}
	case TypeScreenSubscribe:
		if m.PaneID == "" {
			return fmt.Errorf("wsproto: screen-subscribe: missing \"pane_id\"")
		}
	case TypeScreen:
		if m.Screen == nil || m.Screen.PaneID == "" {
			return fmt.Errorf("wsproto: screen: missing \"screen\"")
		}
	case TypeScreenError:
		if m.PaneID == "" || m.Message == "" {
			return fmt.Errorf("wsproto: screen-error: missing \"pane_id\" or \"message\"")
		}
	case TypeVisibility:
		if m.Visible == nil {
			return fmt.Errorf("wsproto: visibility: missing \"visible\"")
		}
	case TypeCard:
		if m.Card == nil || m.Card.ID == "" || m.Card.Kind == "" {
			return fmt.Errorf("wsproto: card: missing \"card\" with \"card_id\" and \"kind\"")
		}
	case TypeVoiceCommand:
		switch m.Action {
		case ActionStop:
		case ActionPTT, ActionMute:
			if m.On == nil {
				return fmt.Errorf("wsproto: voice-command: %s: missing \"on\"", m.Action)
			}
		default:
			return fmt.Errorf("wsproto: voice-command: bad action %q", m.Action)
		}
	case TypeCall:
		return m.Call.validate()
	case TypeCancel, TypePing, TypeFlush, TypePong, TypeScreenUnsubscribe:
	case "":
		return fmt.Errorf("wsproto: missing \"type\"")
	default:
		return fmt.Errorf("wsproto: unknown type %q", m.Type)
	}
	return nil
}

// Encode renders m as one text frame.
func (m Message) Encode() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(m)
}
