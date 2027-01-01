# 0027. Voice transfer: put the call through to an agent

Design record · Proposed 2027-01-01 · Code claims checked against `f3e0ed2a`; agy facts tried with 1.6.7 on Linux, free plan, no phone; the daemon's side (C0 to C3) is built, the clients are not

The **front desk** is today's voice ([0004](0004-dual-brain.md)). A person can have their call **put through** to one agent, as at a call centre. Then they talk to that agent's own program, and come back with a button. The first program is Antigravity (`agy`), which has a voice mode.

## 1. In short

- The daemon plays the part of `agy mic-serve`. agy gets its microphone and speaker from a loopback address, and the daemon joins that address to the phone's existing voice socket. No second audio path in the app, no model call, no API key.
- One call at a time, one address for all agents. The daemon takes a connection only while a call to this agent is starting, and only from that agent's own process.
- While the call is on, the front desk is on hold: as if no phone were there. It hears nothing, says nothing and costs next to nothing.
- agy's voice is in charge, its permission questions included. Nothing changes for any other agent or outside the call.
- When anything fails, the person is back at the front desk with one plain sentence on the screen.

### Words

A **call** is the time a person talks to an agent's own voice. To **put through** is to start one. **On hold** is the front desk during a call. The **bridge** is the daemon's part that speaks agy's audio protocol. In the interface: **Talk to it**, **Back to Sheepdog**.

### What the owner decided

One front desk. A program with its own voice gets the call completely, and its approvals need not come back to Sheepdog. The way back is a button. Urgent news of other agents is shown, not spoken. App Store safe, no API-key spending, and no weaker rail outside the call.

## 2. Which agents

| Agent | Talk to it | What is shown |
|---|---|---|
| agy, started by Sheepdog after voice calls were switched on | yes | the button |
| agy, started before that, or by hand in another terminal | no | "It was started before calls were on, or outside Sheepdog. Start a new agent to talk." |
| agy on another computer of the herd (herdr-core remote) | no | "Voice calls work only for agents on the computer you are connected to." |
| agy inside a factory project | no | nothing: a factory terminal takes no person's input (`refuseFactoryPane`) |
| Claude Code | later: Sheepdog's own voice speaks for it | nothing |
| Codex | later: its voice answered 404 on the free plan (notes of 2027-01-01) | nothing |

**Why not one started elsewhere.** agy reads `ANTIGRAVITY_MIC` once, when it starts. No command sets it later.

**How the daemon knows.** It reads that one variable from the environment of the agent's process (`/proc/<pid>/environ`; on the Mac `KERN_PROCARGS2`) and compares it with its own address. It keeps no list, so the answer is right after a restart, and right for an agy typed by hand in a terminal that Sheepdog opened. When it cannot read it, the answer is no. This matters on a Mac: an agy without the variable would open **the Mac's own microphone** in an empty room. The check runs again just before the key is pressed. No other variable is kept or logged.

**Not only a project's lead.** Any agy agent in the table. For agy to *lead* a project ([0026](0026-projects.md)) is a later step: a third `Kind` in `internal/projects/types.go`, its launch arguments and allow rule for `sheepdog project`, delivery and rest checks on its screen, its session id for a fresh lead, its usage windows, and the six trial cases. Its voice would then need nothing more.

**The place for the others.** `GET /api/state` gives each agent `"call": {"can": true, "voice": "own"}` or `{"can": false, "reason": "no_line", "why": "…"}`. `voice: "sheepdog"` is kept for the day when Sheepdog speaks for Claude Code. An agent of a kind without a voice has no `call` at all, so clients show nothing.

## 3. Parts

```
phone ── /ws (16 kHz up, 24 kHz down) ── web.hub ──┬── front desk (voice.Session)     on hold during a call
                                                   └── voicecall.Bridge ── 127.0.0.1:P ── agy (two connections)
phone ── POST /api/agents/{pane}/call ── supervisor: checks, F6 ──────────────────────────┘
```

`internal/voicecall` holds the listener, the protocol, the buffers and the state of the one call. It imports neither `web` nor `supervisor`.

```go
// Line is a call that is on. agy's is the only one now; a voice that Sheepdog
// gives to another program later is a second one.
type Line interface {
	Mic(pcm16k []byte)        // never blocks; the bridge fills the pauses
	Out() <-chan Out          // audio at 24 kHz, or Clear
	Done() <-chan End         // one value: who ended it, and the words to show
	Close()
}
// Dial waits for the two connections of the process tree pids, calling ring
// (the key press) once it listens for them.
func (b *Bridge) Dial(ctx context.Context, pids func() []int, ring func(context.Context) error) (Line, error)
```

## 4. The bridge

### 4.1 One address

| Question | Answer |
|---|---|
| How many ports | **One** for the computer. There is one voice client, so one call |
| Which | Chosen once at random in 20000–29999, below the systems' own ranges, and kept in `<data_dir>/voicecall.json`: agents live for days and keep the address in their environment |
| When it listens | From the day voice calls are switched on, for as long as the daemon runs, so that no other program can take the port in between |
| When the port is taken at start | The daemon picks a new one and logs it. Agents with the old address show the sentence of section 2 |
| How agents get it | `herdr.PaneEnv` becomes a function and adds `ANTIGRAVITY_MIC=127.0.0.1:P` to every pane the daemon opens. Only agy reads it |
| New worktree | `worktree.create` takes no environment. For agy the daemon splits the new workspace's pane (`pane.split` takes one), starts there and closes the first pane |
| Before it is switched on | No port, no variable. Nothing changes for a person who never uses this |

**A cost on the Mac, said in the settings text:** an agy with this variable no longer uses the Mac's own microphone when the person presses F6 at the desk. The bridge answers such a call with agy's own refusal form, and agy shows the text word for word (tried): `… cannot play audio: Start the call from the Sheepdog app`. Who wants both starts agy in a terminal of their own.

### 4.2 Who may connect

Loopback is open to every program and every user of the computer. Who got through could speak to an agent as its owner, or hear it.

1. **No call starting: refused.** The speaker connection gets the `ERR` line, the microphone connection is closed. The normal state is a closed door.
2. **A call starting, for at most 5 s: exactly two connections,** one of each sort. Everything else is refused.
3. **The other end must be the agent.** From the peer's port the daemon finds the process that owns the socket, and it must be in the process tree of this pane (`treePIDs` in `internal/workerlog`). Linux: `/proc/net/tcp` and the `fd` links of those processes only. Mac: `lsof -a -p <tree> -iTCP:<port>`, as `lsof` is used there today. The check comes before the first byte of sound in either direction. agy waits at least 0.8 s for the answer (tried).
4. Cannot be checked: refused. When nobody else gets through, the call fails with that reason.

This stops other users, other agents and a stray F6. It does not stop a hostile program of the same user, which can already type into any terminal through herdr (0026, 8.2). A secret is not possible: agy's protocol has no field for one.

### 4.3 Protocol

| Step | Bytes |
|---|---|
| agy opens the microphone connection and sends nothing | the daemon streams s16le, 16 kHz, mono, one 20 ms frame each 20 ms, without a pause |
| agy opens the speaker connection and sends `JETSKI-AUDIO/1 speaker rate=24000\n` | the daemon answers `\nJETSKI-AUDIO/1 OK\n`, or `\nJETSKI-AUDIO/1 ERR <text>\n` |
| Frames on the speaker connection | 1 byte type, u32 little-endian length (at most 1 MiB), payload. `A` audio s16le 24 kHz mono, `C` clear |

A connection that is silent for 300 ms is the microphone.

**agy updates itself**, so each call checks the form and never the version number. Another header, rate, a longer frame or an odd number of bytes ends the call with "Antigravity has changed how its voice connects. Update Sheepdog to talk to it." A frame of an unknown type is skipped by its length and logged once. agy's version goes into the log line. The front desk takes over, as after every failure. There is no list of good versions to maintain.

### 4.4 Life cycle

| Event | What happens |
|---|---|
| No phone there | No call can start: it needs the client that holds the voice |
| The daemon restarts | agy's sockets close; it says "Stopped voice chat" and its turn goes on (tried). The app reconnects at the front desk and shows "The call ended because Sheepdog restarted." Nothing about a call is kept on disk |
| The agent ends | its sockets close: ended |
| Nobody speaks for 10 minutes | the daemon ends the call, so that a forgotten phone does not use up the plan |

## 5. Audio

Both sides already use the same formats: 16 kHz up, 24 kHz down, s16le mono. **No resampling in the daemon.**

**Up.** The clients keep sending as today, with silence gate and mute, so frames stop in pauses. agy needs a stream without gaps, and finds the end of a sentence by silence. The bridge writes what has arrived and fills with zeros; the test ran in just this way. Its buffer holds at most 1 s; after a network stall the oldest sound goes first.

**Down.** agy sends about 180 ms of sound each 180 ms, at real time. With today's start target of 150 ms every small delay would be heard. The clients get a third profile beside `gemini` and `openai`: **start 250 ms, cap 800 ms**, used while a call is on. Everything else of the jitter buffer stays.

| From the end of the person's sentence to the first sound | ms |
|---|---|
| capture and frame on the phone | 60–130 |
| network, both ways | 40–160 |
| bridge | 20 |
| agy and Google (measured 1.1 s, with 0.2 s of silence in the files) | 900–1 100 |
| playback buffer | 250 |
| **together, expected** | **1.3–1.7 s** |

**Clear.** `C` becomes the existing `flush` with a new audio epoch. The client drops its buffer and answers `playback flushed`, as at any barge-in.

**Mute.** The app's mute, as today: no frames leave the phone, and the bridge sends zeros. agy still says "listening". The daemon never uses agy's own mute (F6 in a call): two mutes would get out of step.

**Interrupting.** Out of the box agy does not listen while it speaks. `/voice duplex on` changes that, and with it `C` came 0.29 s after the interruption. It is stored in the person's own `settings.json`; giving it for one session with `--settings` had no effect (tried). The daemon only reads `voice.fullDuplex` at the start of a call and tells the client. Without it the screen says "It listens when it has finished speaking." Section 11, point 1.

**Echo.**

| Client | Echo cancellation | In a call |
|---|---|---|
| iPhone, iPad | voice processing on the input node | as it is |
| Mac app | voice processing | as it is |
| Browser, `aec: "true"` | the browser's | as it is |
| Browser, `aec` false or unknown | none | the bridge sends zeros from `playback started` to `drained`. No interrupting there; the page already advises headphones |

The daemon's echo gate belongs to the Gemini session and is not used in a call.

## 6. The call as a state machine

One value in the daemon, sent to the client on every change and when it attaches.

| State | Enters | Leaves |
|---|---|---|
| `desk` | start; every end | a request that passes the checks → `ringing` |
| `ringing` | the checks passed | both connections accepted → `on`; 5 s, a refusal or **Cancel** → `desk` with words |
| `on` | sound flows | see the ends below; the client's socket is lost → `waiting` |
| `waiting` | no client. agy hears silence, its sound is dropped | a client that knows calls attaches within 30 s → `on`; otherwise → `desk` |

**Ringing, step by step.** (1) Checks: kind, place, variable, agreement, no other call, no open question of this agent. (2) The front desk finishes its sentence: until `drained`, at most 4 s. (3) It goes on hold. (4) The bridge listens for this agent. (5) The daemon presses **F6** in the pane. F6 and not the text `/voice live`: it leaves a half-written line in the input alone and works in the middle of a turn. In a running call F6 would only mute, but then the bridge would hold that call's connections and step 1 refuses. (6) Both connections come, are checked and accepted: `on`, and a short sound.

### 6.1 Start

| Way | How |
|---|---|
| From the agent's page | **Talk to it**. The app connects the voice first if it is off, then asks |
| From the voice screen | the same button in the agent's row and in its card |
| By voice, "put me through to the blog agent" | the existing tool `prompt` gets one optional parameter, `transfer: true`, without `text`. No new tool. It passes the words rail like a new agent does (`wordsRailLocked`): the person's own fresh words, used once. The front desk says "Putting you through to the blog agent." and step 2 waits for that |

`show` was the other candidate. It is display only, and that promise is worth keeping.

### 6.2 The front desk on hold

The hub sends the phone's sound to the bridge instead of the session, drops what the session says, and tells it `ClientAttached(false)`: the state it knows from every time the phone is away. Nothing new in the two providers.

| | On hold, as chosen | Closing the session |
|---|---|---|
| Two voices at once | impossible: the hub has one source of sound | impossible |
| GPT-Live, billed by the minute | closes by itself after 45 s without use | at once |
| Gemini Live | stays connected, no sound in, none out | saves nothing more |
| Return | at once, with its memory | a new session with a recap, 1–2 s, and a second way to fail |

The orchestrator runs no turn: nobody speaks to it. Typed lines still get a typed answer. Changing the voice model waits until the call is over.

### 6.3 The way back

| What ends it | What the daemon does | What the person gets |
|---|---|---|
| **Back to Sheepdog** | closes both connections. No key is pressed, so it works at a permission question too, and no key can land in another program. agy's turn goes on (tried) | a short sound; the front desk listens |
| agy hangs up (goodbye, Esc or F7 at the computer) | sees the speaker connection close | "The blog agent hung up." |
| The phone is gone for 30 s | as the button | on reconnecting: "The call ended while you were offline." |
| Another device takes the voice | the call goes with it, as the conversation does today. A client without the feature ends it | |
| The agent ends, or agy stops for its quota or an error | reads agy's own last line (`⎿ …`) from the screen and shows it, cleaned, at most 200 characters | "The call ended. Antigravity says: …" |
| Ringing fails | the same | "Could not reach the blog agent. Antigravity says: …", **Try again** |

After an end that the person did not choose, the front desk also says one short sentence, because the phone may be in a pocket. After the button it says nothing.

**What the front desk knows afterwards** is one silent fact made by code: *"The user talked with the blog agent by its own voice from 9:02 to 9:06. You did not hear it. It is working now."* Spoken pushes that came during the call are taken out before the session hears that the phone is back (`DrainPushes`, which the `Switcher` must pass on) and are not read aloud one after the other; silent facts go back in. If one question is still open, it says that question; of several only the number: "Two agents are waiting for you." Until a question of that time was told, no spoken or typed words answer it.

**No transcript goes anywhere.** The bridge stores no sound and no words, and agy's protocol gives no text. One limit: agy writes the conversation into its own session, as with typed words. So during the call the daemon sends no announcement about this agent to the front desk. Afterwards its chat is shown to the person as always. The orchestrator reads it only when the person asks about this agent; the privacy text says so.

## 7. Permissions

- **agy asks and takes the answer by voice,** with its own rules. Its voice may offer "allow for our conversation"; that is agy's choice of words and its own setting. Sheepdog adds nothing.
- **Sheepdog's card of the same question stays, quietly:** no sound, no push, not spoken, under the line "Say it, or tap". It is the way out in a loud place.
- **No double answer.** A tap takes today's path: the daemon reads the screen and presses a key only while this very question is there, otherwise `409` and the card goes. When agy has heard the answer, the question leaves the screen and the card closes. The daemon never answers because of something in the call.
- **The one rail is untouched.** The front desk is on hold, so no words of the call can become "the user's own words" for `send_keys` or `prompt`. Words said before the call count as used when it starts.
- **Other agents** keep asking on the phone as today. Nothing said in the call can answer them.

**Logged** (`voice.call`): call id, pane, device, started how, `ringing`, `on`, the end and its reason, seconds, bytes each way, drops, agy's version. For a question that closed in a call: its id and `answered: in_call` or `answered: tap`. In a call the daemon does not know *what* was answered and does not guess. Never logged: sound, words, other variables.

## 8. Contract

| | |
|---|---|
| `POST /api/agents/{pane_id}/call` | `202` with the call. Same access as `/ws`, and only for the client that holds the voice |
| `POST /api/call/end` `{"id"}` | any paired device, and the Lock Screen button. Ending twice is `200` |
| Refusals | `409 {"reason","error"}`: `agree_first`, `no_line`, `other_computer`, `in_call`, `question_open`, `no_voice`, `not_supported` |
| `/ws`, daemon → client | one new message: `{"type":"call","call":{"id","pane_id","spoken","state","since","can_interrupt"}}`; at the end `state:"desk"` with `reason` and `text`; for a spoken wish before the agreement `state:"agree"` |
| `/ws`, client → daemon | nothing new: sound, `mute`, `playback`, `flush` as they are |
| Feature | `voice-call`. Protocol stays 1 |
| Setting | `voice_calls` in `/api/settings`: off, or on with the time and the device that agreed |

## 9. Screens, in words

For the designer. One accent for each screen: in a call it is the orb ([brand.md](../reference/brand.md)).

| Screen | What is there |
|---|---|
| **Ringing** | the agent's name, "Putting you through…", **Cancel**. At most 5 s |
| **In call** | The voice screen with another face, so that nobody mistakes who listens: the agent's name large, "Antigravity" under it, the time, the orb, **Mute**, and the widest button, **Back to Sheepdog**. No live words: there are none. "Open its chat" leads to the agent's page, with a slim bar "On a call · 2:14 · Back" on every screen |
| **Hint** | once in a call, only without interrupting: "It listens when it has finished speaking." |
| **Its question** | the usual approval card above the buttons, "Say it, or tap" |
| **Urgent news of others** | one quiet line at the top, the newest, with a number: "Shop tests needs an answer · 2". A tap opens the card over the call; the call goes on. Amber, no sound, no motion but its arrival. Finished work is not shown |
| **Ended, not by you** | a line on the voice screen that stays until it is read |
| **Failed** | the sentence of 6.3, **Try again**, **Back to Sheepdog** |
| **Cannot** | the button is dimmed; a tap says why (section 2) and offers **New agent** |

| Platform | Difference |
|---|---|
| iPhone, locked | The call goes on when **Keep listening when locked** is on. Otherwise it is muted, and after 30 s it ends. The Live Activity keeps its rows and shows "On a call with blog agent", the time and **Back to Sheepdog**, an intent that calls `/api/call/end`. Others' questions come as notifications, as today. Not CallKit: this is no phone call, and the system's call list and screen would be wrong |
| iPad | the in-call panel takes the place of the voice capsule; the agent's page can be beside it |
| Web | the in-call bar sits in the voice page; **Talk to it** in the agent's window. Without echo cancellation the existing headphones line |
| Mac | the menu-bar item: "On a call with blog agent · 2:14", **Mute**, **Back to Sheepdog**. Started from the phone, the web page or by voice |

VoiceOver says when a call begins and ends. Two sounds: put through, and back.

## 10. Privacy and agreement

In a call the phone's microphone sound goes to **Google, through the person's own Antigravity account**, under that account's terms and its plan's limits. Not through the API key, and not to the provider of the front desk. The path is phone → the person's computer → agy → Google. Sheepdog's developer gets nothing.

**First time,** on the phone, Mac or web page, before any port is opened:

> **Talk to your agent directly?**
> Antigravity has its own voice. During a call your microphone goes to Google through your own Antigravity account on this computer, not to Sheepdog's voice service. Antigravity answers you and takes your approvals by voice. Sheepdog does not record the call. Agents you start from now on get a line for calls; on a Mac, Antigravity's voice then works through Sheepdog and not at the desk.
> **Agree** · **Not now** · Learn more

It is stored in the daemon, because it changes how agents start. Asked for by voice, the front desk says "I need your OK on the screen first." Switched off in Settings: the call ends and new agents get no variable. The port stays ours with the door closed, because agents that run still have its address. The app's **Send to AI services** switch still rules over everything: off means no voice and no call.

| Document | Change |
|---|---|
| `docs/privacy.md` | a row in "What goes where": microphone sound in a call, to Google through your own Antigravity account; the same in "AI services"; "Microphone" in the permissions table; the limit of 6.3; what the event log keeps; the withdrawal |
| `docs/safety.md` | in a call the program's own voice takes approvals, and how to end it |
| `docs/iphone-app.md`, `browser.md`, `mac.md`, `troubleshooting.md` | how to call, interrupt, and the refusals |
| App Store review notes and the consent version in the app | name Google and the Antigravity account |

## 11. Work

| | Package | Owns | Needs |
|---|---|---|---|
| **C0** | Contract, merged first | `internal/voicecall/types.go`, `testdata/`, `internal/voice/wsproto`, `dev/reference/ws-contract.md`, the `call` field of an agent, `architecture.md` line, glossary | |
| **C1** | Bridge | the rest of `internal/voicecall`: listener, protocol, peer check, buffers; `internal/voicecall/fakeagy` | C0 |
| **C2** | Hub and routes | `internal/web/call.go`, its places in `ws.go`, `server.go`, `api.go`; the setting | C0 |
| **C3** | Supervisor | `internal/supervisor/call.go` (checks, F6, last line of agy, quiet during a call, the fact afterwards); `PaneEnv` in `internal/herdr` and `internal/herdrcore`; the worktree path in `spawn.go`; wiring in `internal/app` | C0 |
| **C4** | iPhone, iPad, Live Activity | `SheepdogKit/VoiceCall.swift`, `Sheepdog/CallView.swift`, its places in `SessionCore`, `PlaybackQueue` (profile), `WSMessage`, `AgentScreenView`, `LiveActivityContent`, the consent sheet, demo | C0, drawings |
| **C5** | Web | `web/voice/call.js`, its places in `app.js`, `agent.js`, `audio-util.js` (profile) | C0, drawings |
| **C6** | Mac | its places in `MacVoiceHost`, `MenuBarState` | C4 |
| **C7** | By voice | `transfer` in `internal/brain/tools.go`, `prompts/svp/RULES.md` | C3; needs bench evidence, which costs API money |
| **C8** | Docs and trial | section 10, `changes/` | all |

C1 to C5 run side by side, C4 and C5 against the fixtures. Roughly 1 000 lines of Go, 800 of Swift, 300 of JavaScript, and about as much again in tests. C1 and C3 get a security review of their own.

**First version: C0 to C5 and C8.** C7 follows as soon as the bench allows; it is what makes it feel like a call centre. It waits for the owner, because the bench costs API money. Could be dropped without harm: the Mac item (C6), **Try again**, the sound on the way back, the headphones rule of section 5 (then no calls in such a browser).

### 11.1 Tests without agy

`fakeagy` is a small program that reads `ANTIGRAVITY_MIC`, opens the two connections on F6, sends recorded frames and can misbehave. It runs in a test terminal, so the peer check is real.

| Test | The mistake it catches |
|---|---|
| Two connections in either order, a header in pieces, `OK` after 0.8 s | a call that never begins |
| A connection with no call starting; from another process while one is; a third one | another program speaks to the agent |
| Agent without the variable, or with an old port | F6 opens the Mac's own microphone |
| Other header, rate, type, length over 1 MiB, odd length, half a frame | a new agy makes noise or hangs the daemon |
| Gate closed, mute, a stall and a burst | agy waits for ever, or answers seconds late |
| `C` in the middle of sound | old words after an interruption |
| In a call: a push, a promise, speech of the front desk | two voices at once |
| Words before the call, then a question; tap and voice answer at the same time | an answer nobody gave; a double answer |
| Client lost for 29 s and 31 s, replaced by a new and an old client; daemon restart | a call to nobody |
| A playback timeline of 180 ms frames with jitter, in Swift and JavaScript | stutter in every sentence |
| Log and `data_dir` searched for a marker word and sample | sound or words on disk |

### 11.2 The owner, with a real phone

The daemon runs where agy is signed in. About 20 minutes: (1) ten exchanges on the loudspeaker, on Wi-Fi and on mobile data: delay, echo, does it cut itself off; (2) the same with AirPods; (3) interrupting, after `/voice duplex on`; (4) a permission by voice, one by tap, one refused; (5) lock the phone for two minutes, then **Back** from the Lock Screen; (6) airplane mode for 10 s and for 40 s; (7) say goodbye to agy; (8) how much of the free plan is gone.

### 11.3 Risks and open points

| | Point | Recommendation |
|---|---|---|
| 1 | **Interrupting is off in agy by default,** and only the person's own global setting changes it | Explain it and change nothing. Better, if the owner agrees: a switch **Let me interrupt it** that types `/voice duplex on` once, after saying that it changes Antigravity everywhere |
| 2 | **The protocol is not documented** and agy updates itself | Strict checks and plain words (4.3). Ask Google to document it. Each release tries one real call |
| 3 | **Reading the variable and the socket's owner on a Mac** is from reading only | C1 tries both on the Mac first. If the variable cannot be read, a list of panes started by Sheepdog replaces it |
| 4 | **F6 through herdr and herdr-core**, and a person who changed agy's keys | C3 tries both. No connection within 5 s is an ordinary failure |
| 5 | **Starting while a question is open** is not tried, so it is refused | Try it in C3; allow it if agy then reads the question aloud |
| 6 | **Echo behind agy's half duplex**: agy stops listening by its own clock, and the phone plays about 0.4 s later | Test 1 and 2 of the owner. If it hears itself, the rule for browsers applies to all |
| 7 | **The weekly limit of the free plan** may end a call in the middle | agy's own line is shown. No number is promised |

## 12. Left out

Codex and Claude Code calls, agy as a project's lead, calls to another computer, two calls or a conference, a transfer from one agent straight to another, speaking other agents' news in a call, live words on the screen, recording, CallKit, agy's dictation, starting agy again with a line in the same conversation, writing agy's settings without being asked, and a call that goes on without a phone. Each can come later without changing section 8.
