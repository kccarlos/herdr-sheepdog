# App architecture

Reference · Current · Rewritten from the page of 2026-12-16; type, file and test names checked against the code 2026-12-21

The iPhone, iPad and Mac app. This page holds what the code does not show: the
rules that cross files, and the reasons and platform quirks. What a type does
is in the comment above it. Find your row, then read that section and those
files only.

One rule shapes everything: what can be tested without a microphone or a
screen lives in `SheepdogKit`, as values and pure functions. The app target is
SwiftUI views and `@MainActor` models over it.

## Where things are

Sources are in `ios/Sources`; the unit tests in `ios/Tests/SheepdogKitTests`
mostly carry the name of the type. How to run them is in
[testing.md](../guides/testing.md#the-app-ios).

| Area | Start in | Tests | Contract or design |
|---|---|---|---|
| voice session decisions | `SessionCore`, `VoiceEngine` | `SessionCoreTests`, `VoiceEngineTests` | [ws-contract.md](ws-contract.md) |
| `/ws` messages and handshake | `WSMessage`, `VoiceSocket`, `ProtocolHandshake` | `WSMessageTests`, `ProtocolGoldenTests` | [ws-contract.md](ws-contract.md) |
| audio in and out | `AudioEngine`, `PlaybackQueue`, `VoiceActivityDetector` | `PlaybackQueueTests`, `VoiceActivityDetectorTests` | [Audio](#audio) |
| can the app reach a computer | `ComputerLink`, `LinkRuntime` | `LinkTests`, `LinkRuntimeTests` | [0009](../design/0009-ios-state-architecture.md) |
| several computers | `ComputerFleet`, `ComputerModel`, `ActionRunner` | `ComputerRuntimeTests`, `ComputersUITests` | [0009](../design/0009-ios-state-architecture.md) |
| pairing and keys | `PairingFlow.swift`, `DeviceCredentials`, `PinnedTrustDelegate` | `PairingE2ETests`, `PairingLinkUITests` | [0008](../design/0008-security.md) |
| conversation | `ConversationHistory`, `ConversationTimeline` | `ConversationHistoryTests` | [0010](../design/0010-conversation-timeline.md) |
| questions and approvals, with own words (`OwnWordsField.swift`) | `ApprovalFlow` | `ApprovalFlowTests` | [ws-contract.md](ws-contract.md) |
| the order of questions, and the line that names the next agent after an answer (`NextLine.swift`) | `QuestionOrder`, `AfterAnswer` | `AfterAnswerTests`, `NextAgentUITests` | [ws-contract.md](ws-contract.md) |
| agent list, unread, mute | `Flock`, `Attention.swift`, `FlockView` | `FlockTests`, `AttentionTests.swift` | [ws-contract.md](ws-contract.md#attention) |
| a list of agents stands still under a finger, and "1 needs you" | `StillList.swift`, `ListHold.swift`, `HeldRows.swift` | `StillListTests`, `StillListUITests` | [app-screens.md](../../docs/app-screens.md#agents) |
| the change a question is about: in its card, and whole (only when the daemon lists `pending-edit`) | `PendingEdit.swift`, `EditPreview.swift`, `EditFullView.swift` | `EditCardTests`, `EditCardUITests` | [ws-contract.md](ws-contract.md#the-edit) |
| Later and Put away (only when the daemon lists `agent-later`) | `AgentLater.swift`, `RowSwipe.swift`, `SwipeRow.swift`, `SteadyButton.swift` (a touch that moved presses nothing), `RowMoves.swift`, `LaterPage.swift` | `AgentLaterTests`, `RowSwipeTests`, `RowSwipeUITests` | [ws-contract.md](ws-contract.md#later-and-put-away) |
| agents that ended, Open again (only when the daemon lists `agent-reopen`), and earlier conversations (`agent-earlier`) | `EndedAgent.swift`, `EndedAgentsSection.swift` | `EndedAgentTests` | [ws-contract.md](ws-contract.md#open-again) |
| search over the agent lists (in the chats only when the daemon lists `search`) | `AgentSearch.swift`, `AgentSearchView.swift` | `AgentSearchTests` | [ws-contract.md](ws-contract.md#search-in-the-chats) |
| New agent (the subscription line only when the daemon lists `plan-usage`) | `NewAgentSheet.swift`, `AgentActions.swift`, `PlanUsage.swift` | `DaemonClientTests`, `PlanUsageTests` | [ws-contract.md](ws-contract.md#subscription-left) |
| Usage (only when the daemon lists `usage-page`; in the demo with `-sheepdogDemoBoard usage`) | `UsageView.swift`, `PlanUsage.swift`, `PlanUsageBoard.swift`, `DemoUsage.swift` | `PlanUsageTests` | [ws-contract.md](ws-contract.md#subscription-left) |
| agent window, terminal | `AgentWindowState`, `TermSocket`, `SwiftTermSurface`, `TerminalLinks.swift` | `AgentWindowTests`, `TerminalWidthTests` | [term-contract.md](term-contract.md), [0006](../design/0006-phone-terminal.md) |
| the keys under the terminal: what the agent can do now, and when a key counts at a question (the web page has the same in `web/voice/keys.js`; both read `Terminal/agent-keys.json` in their tests) | `AgentKeys.swift`, `KeyClock.swift`, `KeyPad.swift`, `KeyBar.swift` | `AgentKeysTests`, `KeyClockTests`, `KeyPadTests` | [term-contract.md](term-contract.md) |
| agent window, View as chat (only when the daemon lists `chat`) | `AgentChat.swift`, `AgentChatRows.swift`, `AgentChatController`, `AgentChatList`, `ChatFiles.swift` | `AgentChatTests`, `AgentChatScreenTests.swift`, `AgentChatUITests` | [ws-contract.md](ws-contract.md#agent-window-the-chat) |
| find in a chat (the web page has the same in `web/voice/find.js`; both read `Terminal/chat-find.json` in their tests) | `ChatFind.swift` (what matches, the places, a part further up), `ChatFindController.swift`, `AgentChatController+Find.swift`, `ChatFindBar.swift`, `AgentChatList` (the way to a row) | `ChatFindTests`, `ChatFindScreenTests.swift`, `AgentChatUITests` | [ws-contract.md](ws-contract.md#agent-window-the-chat) |
| the commands offered after "/" (only when the daemon lists `slash-commands`) | `AgentCommands.swift`, `SlashCommandList` | `AgentCommandsTests` | [ws-contract.md](ws-contract.md#slash-commands) |
| the agent's own plan, "3 of 7" (only when the daemon lists `agent-plan`) | `AgentPlan.swift`, `PlanLine.swift` | `AgentPlanTests` | [ws-contract.md](ws-contract.md#an-agents-plan) |
| what an agent still runs, and its usage limit (only when the daemon lists `agent-running` and `usage-limit`; in the demo with `-sheepdogDemoBoard running`) | `AgentRunning.swift` (who still runs, the order of the list), `AgentRunningWords.swift` (all words), `AgentStandingView.swift` (the dot, the limit's card), `BackgroundWork.swift`, `BackgroundWorkView.swift` | `AgentRunningTests`, `BackgroundWorkTests` | [ws-contract.md](ws-contract.md#what-still-runs) |
| the message that waits until an agent is done (only when the daemon lists `held-message`) | `HeldMessage.swift`, `HeldMessageView.swift` | `HeldMessageTests` | [ws-contract.md](ws-contract.md#held-message) |
| messages that wait for the computer, and the kept chat and list | `AgentOutbox.swift` (what stands under each, `OutboxTouch`), `AgentOutboxes.swift` (when one goes), `AgentChatCache.swift`, `FlockCache.swift`, `OfflineLine`, `OfflineKeeper.swift`, `OutboxBubble.swift`, `OfflineViews.swift` | `AgentOutboxTests`, `AgentOutboxesTests`, `KeptOfflineTests`, `OfflineUITests` | [Messages that wait](#messages-that-wait) |
| an agent's changes, and comments on them | `AgentChanges.swift`, `DiffComments.swift`, `ChangesView.swift`, `DiffCommentsView.swift` | `AgentChangesTests.swift`, `DiffCommentsTests` | [ws-contract.md](ws-contract.md#changes) |
| projects, only when `/api/state` has `projects` | `ProjectStore`, `ProjectRows.swift` (the conversation's rows), `ProjectSuggestions.swift` and `ProjectStarts.swift` (the cards of suggested threads and their starts, only when the daemon lists `project-suggest`), `ProjectWords.swift`, `ProjectColumns.swift` (what stands beside what on iPad), `ProjectPageView`, `ProjectColumnsView.swift` (the frames of an open thread, and what a window keeps of it), `ProjectThreadPage.swift`, `ProjectResultPills.swift`, `ProjectBriefPage.swift`, `ProjectSuggestionViews.swift`, `ProjectsSection.swift` | `ProjectsTests`, `ProjectRowsTests`, `ProjectStoreTests`, `ProjectWordsTests`, `ProjectSuggestionsTests`, `ProjectColumnsTests`, `ProjectsUITests`, `SuggestedThreadsUITests`, `IPadProjectUITests` (pictures: `ProjectShotsUITests`) | [0026](../design/0026-projects.md), [ws-contract.md](ws-contract.md#projects) |
| factory pages | `Factory.swift`, `FactoryProjectView` | `FactoryTests.swift`, `FactoryAgentsUITests` | [0016](../design/0016-factory-ui.md), [0017](../design/0017-task-graph.md) |
| assistants' plans, only when `/api/hello` lists `plans` | `Plans.swift`, `PlanFiles.swift`, `PlanSheet`, `PlanFilesSection` | `PlansTests`, `PlanCardUITests` | [0019](../design/0019-connect-assistants.md) |
| main screen, voice capsule, menus | `MainView`, `VoiceBar.swift`, `WindowMenus.swift`, `StableMenu` | `VoiceBarModelTests`, `StableMenuTests`, `RenderChurnUITests` | [Re-renders](#re-renders) |
| Settings | `SettingsView`, `SettingsScreens.swift`, `SettingsStore` | `SettingsStoreTests`, `FactorySettingsTests` | [Settings](#settings) |
| iPad layout and windows | `IPadRootView`, `SceneCoordinator` | `IPadUITests` | [0007](../design/0007-app-redesign.md) |
| Mac screen | `ScreenSessionMachine`, `ScreenSessionModel` | `Tests/SheepdogKitTests/Screen` | [Remote screen](#remote-screen) |
| notifications, Live Activity | `PushCoordinator`, `LiveActivityContent` | `PushTests`, `LiveActivityContentTests` | [push.md](push.md) |
| voice call to an agent (only with a daemon that lists `voice-call`) | `VoiceCallCore` (what shows, when the microphone is shut), `VoiceCallWords`, `VoiceCallAsk`, `VoiceCallModel`, `CallScreen.swift`, `CallPlaces.swift` | `VoiceCallCoreTests`, `VoiceCallAskTests`, `VoiceCallTests`, `VoiceCallUITests` | [Voice calls](#voice-calls), [0027](../design/0027-voice-transfer.md) |
| offline demo | `DemoWorld`, `DemoDaemon` | `DemoTests` | [The offline demo](#the-offline-demo) |
| Mac menu-bar app | `Sources/SheepdogMac` | `Tests/SheepdogMacTests` | [0012](../design/0012-desktop-client.md) |

The app logs through `os_log`: subsystem `com.github.kccarlos.herdr-sheepdog-ios`
with the categories `audio`, `socket`, `session` (`SheepdogLog`) and `screen`; the
Mac app is `com.github.kccarlos.herdr-sheepdog-mac`, category `app`.

## The daemon contract, mirrored

`WSMessage` mirrors the daemon's `internal/voice/wsproto`; tests decode the JSON
the Go side writes, so change both together. Rules the message list does not
show:

- **Mute.** To mute, stop the microphone *and then* send `mute on`. To unmute,
  send `mute off` *first* and then resume. While muted send no binary frames,
  never zero-filled ones.
- **Every (re)connection** sends mute, gate and speaking again: the daemon
  treats a client that reconnects as unmuted and ungated.
- **Nothing waits for `bot-ready`.** Audio and mute follow `client-ready` at
  once. A protocol mismatch closes the socket
  without reconnecting and says which side to update.
- **No paths for older daemons.** `ProtocolHandshake` holds the one
  check: a daemon below `minDaemonProtocol`, or a release before
  `minDaemonVersion`, gets one "update it there" message on that computer only.
  `/ws` asks it with `bot-ready`; the link's probe and the Mac's menu ask it with
  the version in `/api/state`, since most computers do not hold the voice. The features still checked (`files`, `term`,
  `plans`, `provider`, `push`, `models`) follow a setting or herdr, not our version.
- **Tickets never go in a URL.** The session ticket is a header on every request,
  the WebSocket upgrades included.

## Events

`GET /events` is the second input. Any client of this daemon hits three traps:

1. Foundation's `AsyncLineSequence` drops empty lines, and an empty line ends an
   SSE record. The client reads bytes and splits on `\n` itself.
2. The stream needs its own `URLSession`. `timeoutIntervalForRequest` is an
   inactivity timeout, and the value for the JSON routes would kill the stream
   between the daemon's 15 s keepalives.
3. `URLSession.bytes(for:)` asks only the *task-level* auth challenge. With a
   session-level method alone the pin was never checked, the system refused the
   self-signed certificate (-1202) and the stream never opened on a paired
   phone. `PinnedTrustDelegate` answers at the task level only.
   `EventsTLSE2ETests` holds this.

An event that is a conversation item has the same id in `/api/conversation`, so
the two copies merge. Transcript fragments are the exception: `/ws` brings them
sooner, without ids, and a sync shortly after the turn replaces them. Folding
is idempotent: a replayed `pending.created` cannot reopen an answered question,
and haptics fire only for events less than a minute old.

The conversation cache is one file per computer, whatever address reached it,
left out of backups; the ticket is in neither the file nor its name.

New conversation adds no divider of its own: the daemon logs the reset before it
answers, so the divider arrives as an ordinary item.

## Approvals

`ApprovalFlow` is the one answer state per question, kept with its computer. Every
surface reads it and every answer goes through it under the question's key, so a
tap, a notification's Approve and the voice join instead of sending twice.
`/api/state` is the truth and `pending.*` events are the fast path.

- The POST takes the option's **1-based** `index`.
- Question ids are unique only within one daemon. Another computer's question
  carries `remote:<computer>|<id>`.
- Option labels are the agent's words, verbatim.

## The session core

`SessionCore` holds every decision of the voice session as a value. A callback
becomes a `SessionEvent`; `apply(_:now:)` returns the `SessionEffect`s to run.
`VoiceEngine` runs the voice's effects and hands the rest to its host,
`SessionViewModel`. Put a new decision in the core, with an event sequence in
`SessionCoreTests`, not in a callback.

- **The app owns mute.** It says its mute state on every connect and corrects a
  daemon that disagrees. Adopting the daemon's state once muted the phone in
  hold-to-talk, where no Mute button shows. A `voice-command` `mute` from the
  panel is obeyed as the user's own.
- **Reconnecting is the link's job** ([The connection](#the-connection)). The orb
  says "Reconnecting…" until End and raises no banner of its own. A refused
  ticket ends the session at once. When another client takes the session, the
  app says so once and waits.
- **Keep listening when locked** is on by default. Off, the background pauses
  the microphone and sends `mute`, so a per-minute GPT-Live session stops
  billing.
- **The orb is one value.** `SessionState` comes from one ordered list of rules,
  most urgent first; the orb, the words and the buttons all render it, so they
  cannot disagree. Mute is not a state while the voice speaks or thinks: the
  orb wears a red badge instead. *Speaking* is held for 800 ms across gaps,
  except after a flush or Stop.

## Audio

```
microphone → input tap (hardware format) → copy off the render thread → main actor
  → PCMConverter (16 kHz mono Int16) → FrameChunker (640 samples = 40 ms)
  → CaptureGate (voice detection, or hold-to-talk) → VoiceSocket, a frame each
/ws → PlaybackQueue (24 kHz, jitter buffer, rate) → player node
  → AVAudioUnitTimePitch → mixer → speaker
```

The session is `.playAndRecord` with mode `.voiceChat`, with Bluetooth and the
speaker as options. **`.voiceChat` alone does not cancel echo for
`AVAudioEngine`:** `setVoiceProcessingEnabled(true)` on the input node does, before
the engine starts and again after every rebuild (iPhone and Mac). The conversion is not a bottleneck: `AudioLatencyTests` measured about 0.07 ms for
an 85 ms tap buffer on a simulator.

**Route changes and interruptions** are where the crashes were:

- A route change alters the hardware rate under the tap, so the capture chain is
  rebuilt.
- Nothing touches the input while iOS holds the audio (a call, Siri, another
  app). A route change then is only remembered, and `reactivate` rebuilds.
- Every `installTap` goes through `requireCapturable`, which throws a Swift
  error where AVFoundation would raise an `NSException` that Swift cannot
  catch. TestFlight 0.2.3 (132) crashed there: a route change during another
  app's interruption, whose failed rebuild made the core start the engine again
  inside the handler.
- So after a failed rebuild the core does not start the engine at once
  (`suspension.engineStopped`, "tap to resume"). It starts on
  `audioAvailable` or when the user asks, and `VoiceEngine` delivers both
  callbacks on the next main-actor turn, never inside the handler.
- At start the engine clears two input mutes, the voice-processing unit's own and
  iOS's app-wide one; either can leave a microphone that is on and silent.

**No microphone signal.** `MicSignalWatchdog` reports 3 s of exact digital zero
while unmuted: a quiet room is never exactly zero, so the capture path is broken.
In hold-to-talk it judges only while the orb is held; each press starts a new
grace period, or an idle orb raises a false alarm.

**Voice Isolation.** iOS shows its microphone-mode panel empty unless the
microphone runs, so the Settings row opens it only then.

**The question cue.** The haptic engine and the chime's player can block, so
`NeedsYouVibration` and `NeedsYouChime` use them only on queues of their own. A chime more than a second late
is dropped.

### Playback

`PlaybackQueue` keeps its own playhead, from chunk durations, because
`AVAudioPlayerNode`'s completion callbacks come late and jittery.

- Running dry counts as an underrun only if more of the same utterance comes
  within 300 ms. Each underrun raises the buffer target, a clean utterance
  lowers it a little; a flush does not move it.
- The player slows down when the buffer runs low (to 0.85, pitch kept), and
  speeds up to 1.05 only to win back latency it added itself. Without that
  "latency debt", Gemini, which sends far ahead of real time, would always play
  5 % fast.
- The targets per provider (`PlaybackProfile`) are the same numbers as in
  `web/voice/audio-util.js`, [ws-contract.md](ws-contract.md) and the bench's
  `internal/bench/voiceclient/player.go`: change them together.
- `played_ms` is stream time: 1 s of audio stretched to 0.85× reports 1000.
- A drain marked `early` means the node finished well before the playhead: an
  engine restart threw scheduled buffers away.

### Voice detection (what gets sent)

`VoiceActivityDetector` compares each 40 ms frame with how loud the room has
been; the algorithm and every number are in its file (`VADTuning`). It replaces
the browser's peak threshold, which on a phone almost never closed, so room
noise reached the model and came back as words.

Measured with macOS text-to-speech from `ios/scripts/make-fixtures.sh`, mixed with
noise; `VoiceActivityDetectorTests` prints these numbers:

| Noise | SNR | Opens after, median / worst | Speech covered (worst) |
|---|---|---|---|
| white | 20 / 10 / 5 dB | 120 / 120–160 ms | 100 % |
| pink | 20 / 10 / 5 dB | 120–160 / 160–200 ms | 100 % |
| brown | 20 / 10 / 5 dB | 120–160 / 120–200 ms | 100 % |
| babble (other voices) | 20 / 10 dB | 120 / 160 ms | 100 % |
| babble | 5 dB | 160 / **1 120 ms** | **29 %** |
| keyboard clicks | 20 / 10 / 5 dB | 160 / 200 ms | 100 % |

It never opened on noise alone, between utterances or in 60 s of each kind. The
weak cell is one voice barely above a room of others; it is asserted
separately, and Voice Isolation is the answer for that room.

### The Mac's audio (`MacAudioEngine`)

The same Kit pieces, with no `AVAudioSession`. The Mac's voice-processing input is
not mono: an experiment saw six channels at 48 kHz with channel 0 silent. So
`MicMixdown` averages only the channels that carry something in that buffer.
Reading channel 0 gives silence, averaging all gives a quiet signal.

## The connection

`ComputerLink` is one computer's connection as a value, the one truth for "can the
app talk to this computer, and if not, why". `LinkRuntime` runs its effects.
Every status surface renders the same `LinkPresentation`; none works it out from a
socket. The design is
[0009](../design/0009-ios-state-architecture.md) sections 3.2 to 3.4.

- **No socket retries by itself.** `/ws`, `/events` and `/term` are channels of the
  link. A drop tells the link, which probes `GET /api/state` once (still
  "Connected") and says when to reopen. Do not add a retry loop to a socket.
- **A pin mismatch is not "scan again".** It is judged for that one request. The
  link then tries the other addresses: any address that shows the pinned key *is*
  the computer. Only a mismatch inside the certificate's rotation window asks
  for a new scan.
- **A slow answer is not "offline".** With the link up, a timeout says "taking
  longer than usual" where the user tapped (`RequestFailure`).
- **Epochs.** New credentials start a new epoch, and late replies from an older
  one land nowhere. A new address does not: the pin, not the address, is the
  computer.
- **A new interface reopens every channel,** because a socket on the old one is
  dead before its keepalive says so. The first interface reported is not a
  change.

What may be open (`LinkDemand.channels(on:)`):

| | current computer | other computers |
|---|---|---|
| foreground | `/events`, `/term`, and `/ws` while the voice is on | `/events` (not in Low Data Mode), `/term` |
| background, voice on, Keep listening on | `/ws` only | nothing |
| background otherwise | nothing; the audio is paused | nothing |
| an answer in flight | REST only, until it finishes | the same |

## Messages that wait

`AgentOutboxes` sends nothing twice and nothing late without a tap. The page has the same
rules in `web/voice/outbox.js`; change them together.

- **The daemon forgets its `Idempotency-Key`s when it restarts.** So a waiting message gets one
  request (`ActionRunner.Kind.waited`), "going" is on the disk before it, and without a reply
  only the user decides. Its id is the key in every try, and part of the runner's own key: two
  messages under one key would join, and the second would count as sent.
- **The daemon also keeps a refusal for 10 minutes,** so Try again after a `4xx`
  gives the message a new id, as Edit does. A `5xx` is no refusal: herdr can have typed the words
  before it failed. Then the id stays, and for 10 minutes Send again gets that same answer.
- **Pane ids are used again.** Only an agent with a `first_seen` has waiting messages. It is
  compared after every wait, and by the daemon just before it types.
- **Only a fresh answer decides.** What the phone knew before a break, and what it kept on the
  disk, sends nothing (`AgentOutboxes.link`, `answered`).
- **A button must not change under a finger.** A list hears of a touch late, so a recognizer
  of its own notes when it came down (`AgentChatTouchClock`), and `OutboxTouch` counts it only
  if the buttons had then stood for half a second.
- **In the browser** a duplicated tab has a copy of `sessionStorage`. Only the page that holds
  the Web Lock of a message's id sends it by itself.

## Several computers

Each paired computer has its own `ComputerModel` and link, the current one
included. Switching changes one id: the session attaches to the other model, and
nothing is rebuilt. The app never changes the current computer on its own.

- **Reads** on the current computer go through `current { … }`: a reply is dropped
  when the app has moved to another computer meanwhile.
- **Every tap that changes something** goes through the computer's `ActionRunner`,
  captured when it is tapped, and finishes on *that* computer even if the app
  switches. Two runs under one key join, so a key must carry what is sent (the
  prompt, a name): the same words twice join, other words both go. Key presses
  add a sequence, since every press counts.
- **Retry once, only with no reply,** and only when it is safe: an answer (it is
  idempotent by question), or a daemon that lists `idempotency_keys`. A reply,
  even a refusal, is never retried.
- `showsComputerLabels` is the one switch for labels that name a computer. Their
  accessibility identifiers start with `computerLabel.`, so a UI test catches
  one that shows with a single computer.
- **Another computer's agent window** is live, but without the agent actions,
  files and shell; a new shell opens only on the current computer.

## Windows, sheets and the iPad

- **One session, several windows.** The app holds one `SessionViewModel`.
  `SceneCoordinator` names two windows: the *audio owner* (the oldest, or the one
  that tapped Use here) reports what is on screen and drives foreground and
  background from the **app-wide** phase, so another window that goes away does
  not end the session. The *presenter* shows the session's sheets; otherwise
  every window would open the same one.
- **One sheet at a time.** Session sheets are `Presentation` cases. The id comes
  from what is shown, never `UUID()`, or a re-render closes and reopens the
  sheet. The next one shows from `onDismiss`, never after a guessed delay; work
  that needs a clear screen is `dismiss(then:)`.
- **A rotation makes the iPad's detail anew,** because the split view's style
  changes. What must outlive it, such as unsent words, belongs in `SceneUI`.
- **Keyboard shortcuts are invisible buttons in the window,** not app
  `Commands`: the demo is a cover with its own model, and a window's shortcuts
  reach it and work while a terminal has the keyboard.
- **The dock** (`FloatingDock`) is one view for both layouts. On iPad a terminal
  has its own composer and keys, which a floating capsule must never cover, so
  the capsule waits at the foot of the sidebar (`IPadCapsulePlace`). The
  detail's inset stays as it is, so a draft in a capsule under a pushed page
  survives.
- **iPad UI tests** run on an iPad simulator only for the classes that
  `ios/scripts/ci-shards.txt` lists there.

## Voice calls

- **The daemon owns the call, the app the microphone.** `VoiceCallModel` turns taps, `call`
  messages and socket events into `VoiceCallEvent`s; `micHeld` of the core shuts the
  microphone without touching the person's own mute (`SessionCore.callChanged`).
- **After a lost connection the microphone stays shut** until the daemon has said what the
  call is: it puts a client that comes back straight into the call.
- **Without this device's sound** (`SessionCore.callAudio`) the call says Paused, never
  Listening, with Resume where only the person can bring it back: the orb is not there.
- **One place at a time** (`VoiceCallPlace`): large over everything, a row, or iPad's
  column. An agent's page shows the row above its message field and reports itself
  (`CallPageReport`); elsewhere it stands where the capsule does.
- **What else waits** is one list (`VoiceCallAsk`): agents' questions and projects'
  decisions. A decision is never the called agent's own, also when its lead is in the
  call: the daemon takes the answer on its own route only, so it needs a tap.
- **A project's page** shows the row above its field and no voice bar: Sheepdog is on hold.
  The lead and the threads have **Talk to it** in their own windows, the page has none yet
  (`VoiceCallModel.start` is the way in for it).
- `-sheepdogCallGallery <state>` draws one state from fixed values (`CallGallery`), and
  `-sheepdogLiveActivityGallery call` or `call-paused` the banner.

## Re-renders

`SessionViewModel` is still one `ObservableObject`, so what it announces
re-renders every view that observes it. The models split out of it
(`AgentsModel`, `LinkModel`, `ConversationModel`, `VoiceEngine` and others) are
`@Observable`. The rules that keep this cheap:

- **Assign only on change** (`SessionViewModel.assign`, `ComputerModel.set`). An
  equal value still announces a change, also from an `@Observable` setter.
- **A high-frequency value has one reader.** Terminal frames go from the socket
  to the surface and audio levels to the orb and the mic button; no published
  property carries them. What changes more than twice a second names its only
  reader in a comment.
- **A menu that stays open is drawn from values** (`StableMenu`, or an
  `Equatable` view). SwiftUI also refreshes an open `Menu` on every update around
  it, even when its body did not run, and each refresh dims it. So the menus on
  screens that change often are a UIKit button, `BarMenuButton`, over
  `MenuEntry` values.
- `RenderChurnUITests` and `IPadRenderChurnUITests` open the menus while the
  model announces ten changes a second (`-sheepdogRenderChurn`).

## Concurrency

Swift 5 language mode is on purpose. The audio path (tap callbacks,
`AVAudioConverter` input blocks, player completion handlers) is not
`Sendable`-clean. The design is safe because the Kit types are values, the models
and the audio engine are `@MainActor`, and the one real-time boundary is the
buffer copy in the tap.

## The terminal surface

`SwiftTermSurface.swift` is the only file that imports
[SwiftTerm](https://github.com/migueldeicaza/SwiftTerm); the rest of the app sees
`TerminalSurface` and `TerminalGrid`, so another renderer replaces one file. It
is in `SheepdogKit` so the unit tests reach the headless grid and the static
library is linked into one binary only.

**The pin.** `ios/project.yml` pins SwiftTerm with `exactVersion`. The generated
project is not committed, so `ios/Package.resolved` is, and XcodeGen's
`postGenCommand` (`ios/scripts/install-package-resolved.sh`) copies it in: Xcode
Cloud does not resolve packages itself. SwiftTerm also runs a build-tool plugin
that Xcode asks a person to trust: `ci_post_clone.sh` does it on Xcode Cloud,
command-line builds pass `-skipPackagePluginValidation`, and in Xcode you click
Trust & Enable.

To update it: find the newest tag, change `exactVersion` and
`TerminalRenderer.name`, run `xcodegen generate` and then
`scripts/install-package-resolved.sh --update` from `ios/`, run the tests (above
all `TerminalWidthTests`), and commit `project.yml` with `Package.resolved`.

**Width agreement.** herdr composes the screen with ghostty-vt and places cells by
absolute column, so a renderer that disagrees about one character's width breaks
the line. `TerminalWidthTests` replays recorded frames with CJK, emoji, ZWJ,
flags, box drawing and combining marks. SwiftTerm 1.99.0 agrees on all of them.

### The live agent window

`AgentWindowState` (Kit) decides, `AgentWindowController` runs its commands,
`TermHub` shares one `/term` connection between the windows.

- **Frames are diffs,** so a missed one corrupts the screen. On a `seq` gap the
  channel drops diffs and sends `term-resize` at its present size, which herdr
  answers with a full frame. For the same reason a resize to the same size is
  sent, not skipped.
- **Open once, at the right size.** The channel opens on the first grid after
  layout, so the pane is resized once. The font changes when a pinch ends.
- **The window decides where a drag goes,** so SwiftTerm's taps, scrolling and
  mouse reports are off. herdr-tui owns the scrollback and never reports its
  position, so the window counts its own scrolls, and "Latest" scrolls back by
  that count ([Wheel notches](term-contract.md#wheel-notches)). On herdr-core
  the surface keeps the output and scrolls itself, unless the program takes the
  mouse (`SwiftTermSurface.scrollsItself`).
- **The background closes every channel,** so the computer gets its own layout
  back.
- **An old daemon and an old herdr look the same here,** so the snapshot notice
  names both.
- `inputView` is an empty view: selecting text must never raise a keyboard.
- Paste shows only on a live `control` channel. SwiftTerm always offers it, so
  `GatedTerminalView` withholds the action's target.

## Notifications and the Live Activity

The wire formats, encryption and timing are in [push.md](push.md).

- `SHEEPDOG_PUSH_ENVIRONMENT` must match the `aps-environment` entitlement; both
  are in `ios/project.yml` (Debug is `sandbox`, Release is `production`).
- The content key is a keychain item readable after the *first unlock*, because a
  push arrives while the phone is locked. In a development build on an
  iPhone the widget extension got `errSecNotAvailable` for every keychain query
  (not measured in a TestFlight build), so `PushContentKeyStore` keeps a copy for
  it in the App Group's container, written with the key and, for the paired computers only, at every launch.
- **The passcode gate.** The device key and the computer records are readable
  after the first unlock too, so that Approve can work from a notification.
  `.authenticationRequired` on both actions (`PushNotifications.swift`) is the
  only passcode gate. Never remove it.
- `Sources/SheepdogPush` is compiled into both SheepdogKit and the notification
  extension, which links nothing else. The Mac Kit takes only `PushE2E.swift`. The
  test vector comes from `ios/scripts/push-e2e-vector.go`, which seals like the
  daemon.
- The number on the icon is the sum of `NeedsYouStore`'s files, one for each computer. The
  extension writes them from an alert (`PushArrival`), `PushCoordinator` from each
  state it reads; what the app sees itself always wins.
- `SilentPush.isOn` is the app's half of a switch that is off
  ([push.md](push.md#a-question-that-was-answered)). The background mode
  `remote-notification` is for it alone.
- `Activity.request` fails in the background, so the activity starts with the voice
  session. Without one the daemon starts it by push (`dev/design/0021-waiting-banner.md`),
  and `VoiceLiveActivity.observe` takes it over. iOS may launch the app in the
  background only for that, with no `SessionViewModel`, so `PushCoordinator` sends
  the tokens (`BannerTokens`). A token iOS gave before the observer is not repeated:
  read `activity.pushToken` first. iOS ends one after 8 hours and drops an update over 4 KB, so questions
  and names are cut.
- The lock screen gives about 160 pt of height; rows get fewer lines as the text
  grows. The widget has no asset catalog, so its colours are in code
  (`ActivityPalette`).
- `-sheepdogLiveActivityGallery <state>` draws the banner on a stand-in lock screen:
  a script cannot lock a simulator.

## Look and words

- Colours, radii and the one easing come from `Theme`, backed by colour sets with a
  light and a dark value from `assets/brand/colors.json`. Text on orange is always
  ink. Blocked is amber, not red: red reads as "broken".
- The app needs iOS 26 (Liquid Glass) and swaps glass for a solid surface under
  Reduce Transparency; the easing becomes a short fade under Reduce Motion.
- An empty page says why it is empty (`FlockPaneState`), with one action. Agents
  already on screen are never hidden by a connection problem.
- The agent order (`AgentOrder`) is tested against
  `ios/Tests/Fixtures/agent-attention.json`, which the daemon's Go tests share.
- `FolderPicker.validName` checks bytes and scalars, as Go does, not Swift
  characters: "." with a combining accent starts with a dot there too. The app
  sends back only a path the daemon gave or the user typed.

## Settings

Everything applies at once; there is no Save. Each paired computer is one keychain
record keyed by its daemon id (`ComputerStore`); the order and the current id are
in `UserDefaults`. Pairing the same id again updates it in place. There is no
migration from the record before several computers: that user pairs again.

Pairing tries every address at once over TLS pinned to the code's pin, makes the
key, enrols **once** (codes are one-time), signs in, and only then saves. A link
from outside the app asks first, showing every address in it, and nothing is
contacted before Pair. For a known id with another pin it is refused
(`SessionViewModel.linkStage`): only a code scanned in the app replaces a pin.

Debug launches: `-sheepdogComputers "Work Mac=127.0.0.1:7801;…"` starts with
fixture daemons as computers, `-sheepdogPairingScreen <stage>` shows a pairing
stage, `-sheepdogNoNetwork` has no network, `-sheepdogCapsuleGallery` shows every
look of the voice capsule.

## The offline demo

Settings ▸ Try the demo is for App Store review and for people without a daemon:
a reviewer must be able to try the core flow with no server. `DemoWorld` is the
scripted story on an injected clock. `DemoDaemon` serves it through a
`URLProtocol` on the daemon's own routes, for the host `demo.sheepdog.invalid`, so
the real views and client run and no request leaves the app. A new route or
field that a main screen needs must be added there too.

The demo is a second `SessionViewModel(demo:)` with its own settings and a temporary
cache; the real model is untouched. It has no `/ws`: `DemoVoice` speaks and listens
on the device only, and no cloud model is called.

## Remote screen

"Show screen" shows a paired Mac through the Mac's own Screen Sharing:
High Performance where it works, else Standard. The daemon has no part in it.
The protocol is the vendored Marionette packages in `ios/Vendor/Marionette` (Apache
2.0): change a vendored file only with a "Modified for Sheepdog" line, which a
licence test and the vendored README track.

- **Probe.** `ScreenSharingProbe` reads the version banner on port 5900 and writes
  nothing. Its budget is 12 s because a sleeping Mac takes 9 to 11 s. Only a
  banner replaces the saved answer; a refusal or silence keeps it, so the row
  survives a cold launch.
- **Credentials.** `ScreenCredentialStore` tells a cancelled Face ID from "nothing
  saved". One item per computer, this device only, behind user presence. The
  demo never touches the Keychain.
- **Session.** `ScreenSessionMachine` is the pure reducer, `ScreenSessionModel`
  runs it. The connector requires Apple's SRP login and encryption. When High
  Performance fails where `ScreenModeRule` allows, it tries Standard once on the
  same address, and the visit stays on Standard until the person leaves. A
  refusal is told from a timeout by the transport's errno text, which a test
  pins. One quiet reconnect per session; after 60 s in the background it is
  behind Face ID.
- **Sizer.** `ScreenSizerDriver` makes the Mac's virtual display the shape of the
  pane, after the pane has been still for 0.35 s. Never pass it the keyboard's
  height: the keyboard is an obstruction the picture moves above.
- **Pointer.** The Mac reports our own moves back a round trip late, so
  `placePointer` takes a position only when we have sent nothing for
  `quietTime`, and never one we sent ourselves.
- **Touch and mouse share one pointer, and one owns the input at a time.** Mouse
  input is dropped while a finger touches; fingers are ignored while a mouse
  button is held. `UIApplicationSupportsIndirectInputEvents` makes clicks arrive
  as touches app-wide, and a trackpad's scroll reaches only a pan with
  `allowedScrollTypesMask` set, as on the terminal.
- **Sound** is off at each connect and never plays while a voice holds the audio
  session (`VoiceAudioClaim`: held until a voice reports, so a missing report
  keeps sound off). A stopped player keeps the session it set up, so each start
  makes a new one. Two costs are accepted, not bugs: once sound was on, the
  session goes on decoding it until it ends, because the vendored stream has no
  `onTermination`; and the audio session stays in `.playback` after the sound
  stops, so until the voice's first use in that launch a chime ignores the silent
  switch.
- **Clipboard.** The Mac announces a change count, never content. Content moves
  only on a tap, text only, and copies here are `.localOnly`. Logs carry counts and
  outcomes only.
- **Typing beyond ASCII.** The Mac types Unicode keysyms as Latin letters (seen on
  macOS 27), so other text is pasted: clipboard, then ⌘V, in a queue that later
  keys wait for. `pasteSettle` (250 ms) follows each ⌘V because the Mac reads its
  clipboard only when it handles the key. At the lock screen or with secure input
  on, only ASCII is sent. The Mac's old clipboard is not put back: that would read
  it without a tap, and could race the ⌘V.
- **Device tests** can force the fallbacks in debug builds:
  `SHEEPDOG_SCREEN_TEST_NO_UDP=1` and `SHEEPDOG_SCREEN_TEST_UDP_LOSS`. Measuring is
  in [screen-measurement.md](../guides/screen-measurement.md).

## Sheepdog.app (macOS)

`SheepdogMac` is a menu-bar item with no window and no Dock icon, not sandboxed,
hardened runtime. It shows the daemon's state, opens the panel, and holds the
voice: `MacVoiceHost` runs `SessionCore` over `MacAudioEngine`. Everything that
touches the system is behind a protocol with a fake in
`ios/Tests/SheepdogMacTests/Fakes.swift`.

- A menu-bar app does not get the shell's `PATH`, so `PanelOpener` adds the usual
  install directories.
- `sheepdogDaemonHost` and `sheepdogDaemonPort` in `UserDefaults` point it at
  another daemon.
- The unit tests are hosted in the app, which skips its set-up when
  `XCTestConfigurationFilePath` is set, so a test never asks a daemon anything or
  opens the microphone.
- The microphone permission is asked on the first Talk. When it is refused, the
  engine does not start (it would run without hearing); the session still carries
  the voice's words.
- When another client takes the voice, the Mac does not reconnect; Use here takes
  it back. A lost socket reopens after 3 s, because the Mac has no
  `ComputerLink`.
- `sheepdog://answer/<id>` names only the question; the app reads the rest from the
  daemon and shows its words. **Not now** is the default, and no option has a key,
  because an option may be called "Cancel" or "Don't Save", which AppKit binds to
  Escape and Cmd-D. A key monitor makes Escape Not now. The answer carries this
  Mac's ticket, so the daemon's owner rule decides.
- A removed Mac keeps its record until **Pair Again**
  ([why](../design/0008-security.md#what-we-do-not-defend-against)).
