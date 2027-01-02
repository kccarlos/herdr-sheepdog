# Browser ↔ daemon WebSocket contract

Contract · Current · Routes, features and limits checked against the code 2026-12-23, behaviour prose only in part; JSON examples checked on 2026-12-17 by `internal/voice/wsproto/contract_test.go`

The Go types for every control message live in `internal/voice/wsproto`;
the WS server, the browser page and the iOS app are all built from this
document. Change the doc and the Go types together: every line of every
fenced `json` block below is one control message, and
`internal/voice/wsproto/contract_test.go` parses each one with the Go
type (unknown fields fail), re-encodes it and requires the same JSON back
(a field the type drops fails), and requires an example of every message
type. Schemas with placeholders (`true|false`, `N`) stay in tables and
inline code; only real messages go in `json` blocks.

## Endpoint

- `GET /ws` on the daemon's HTTP port, upgraded to a WebSocket. Same origin as
  `/voice`. Open to this computer (loopback) and to paired devices; see
  "Auth" below.
- **One client at a time.** A second connection replaces the first: the
  daemon sends the first client `{"type":"status","voice":"closed","reason":"replaced"}`
  and closes it with WebSocket code 1000, then serves the new one. The
  replacement waits for the new client's `client-ready` to be accepted
  (see *Protocol version and handshake*), so a refused client never
  kicks the attached one off. Until then the new client has had its
  connect `status` (with `muted:false`, the state it will start in) and
  nothing else; on attach it gets a fresh `status` if the voice state
  changed meanwhile. With no client attached a new one attaches at once.
- The Gemini session lives in the daemon (decision D2). Opening, closing or
  replacing a browser connection never restarts it. A new client immediately
  receives one `status` message describing the current voice state and then
  continues the same conversation.

## Protocol version and handshake

The daemon and its clients ship separately (the iOS app through
TestFlight, the daemon as a binary), so `/ws` carries a **protocol
version**: an integer that changes only when the contract below changes
in a way a client must know about. It is independent of the daemon's
binary version.

| Protocol | Contract |
|---|---|
| 1 | Everything in this document (the contract as of the handshake's introduction, plus the handshake itself). |

- **`GET /api/hello`** carries `protocol` (what the daemon speaks),
  `min_protocol` (the oldest client protocol it still serves), `shell`
  (whether the phone shell is offered now), and `term_unavailable` (the
  daemon's plain-words reason when the live terminal is unavailable), so a
  client can tell before it connects. `shell` is false without a working
  live terminal or with the shell switch off; `term_unavailable` is absent
  when the live terminal is available.
- **`client-ready`.** Every client sends this as its **first text
  frame**, before `mute`, `silence`, `speaking` or any audio:

  ```json
  {"type":"client-ready","protocol":1,"client":{"name":"sheepdog-ios","version":"0.2.0 (12)","platform":"ios"}}
  {"type":"client-ready","protocol":1,"client":{"name":"sheepdog-mac","version":"0.1.0 (1)","platform":"macos"}}
  {"type":"client-ready","protocol":1,"client":{"name":"sheepdog-voice","version":"embedded","platform":"web"}}
  ```

  `protocol` is required; `client` (`name`, `version`, `platform`) is
  for the log and should always be sent. `features` lists what the client knows and
  the daemon must be told of: today only `voice-call` (*Voice calls*). Without it the field
  is left out.
- **`bot-ready`.** The daemon answers with the protocol it will speak on
  this connection (its own: a newer client steps down to it, or closes if
  it cannot), the oldest it serves, its binary version and its
  **features** — optional parts of the contract and the HTTP API beside
  it, so a client branches on a name rather than a version number:

  ```json
  {"type":"bot-ready","protocol":1,"min_protocol":1,"daemon":{"version":"0.4.2"},"features":["playback","speaking","silence","provider","history","push","models","screen","feedback"]}
  ```

  | Feature | Meaning | Listed |
  |---|---|---|
  | `playback` | playback reports drive "speaking" and cut transcripts (*Playback reports*) | always |
  | `speaking` | the client speech detector (*Client speech detector*) | always |
  | `silence` | the silence gate (*Silence gate*) | always |
  | `provider` | `status.provider` and the runtime voice switch (*Voice provider*) | when a voice is configured |
  | `history` | `/events` resume, `/api/conversation`, reset, answer by tap (*History and resume*) | always |
  | `push` | Push registration and the content key ([`push.md`](push.md)) | when the daemon has a push service |
  | `models` | the orchestrator model picker (`/api/brain/models`) | when the orchestrator is on |
  | `screen` | the agent window over `/ws` (*Agent window over /ws*) | when the daemon has a supervisor (always, in practice) |
  | `voice-command` | the `voice-command` message and `POST /api/voice/stop` and `/ptt` (*Voice commands over HTTP*) | when a voice is configured |
  | `feedback` | `POST /api/feedback` and the client's `drain` messages (*Feedback and drains*) | always |
  | `cards` | the client's `visibility` reports and the daemon's `card` messages (*Cards*) | when the daemon has a supervisor (always, in practice) |
  | `screen-ansi` | coloured window frames: every `screen` frame, and `?ansi=1` on the screen route (*Agent window over /ws*) | with `screen` |
  | `chat` | an agent's conversation as a chat (*Agent window: the chat*) | with `screen` |
  | `search` | words looked for in the agents' chats (*Search in the chats*) | with `screen` |
  | `slash-commands` | the commands to offer while "/" is typed to an agent (*Slash commands*) | with `screen` |
  | `held-message` | a message that waits until an agent is done: `held_message` on an agent of `/api/state`, `POST /api/agents/{pane_id}/held`, `/held/take` and `/held/send` (*Held message*) | with `screen` |
  | `agent-actions` | the user's own New agent, Rename, Stop and Close routes (*Agent actions*) | with `screen` |
  | `agent-model` | `"model"` on `POST /api/agents`, `"models"` on a kind of `GET /api/spaces` (*Agent actions*) | with `agent-actions` |
  | `new-agent-attachments` | `POST /api/attachments` (*Attachments*) | with `agent-actions` |
  | `agent-reopen` | `ended_agents` in `/api/state` and `POST /api/agents/reopen` (*Open again*) | with `agent-actions` |
  | `agent-earlier` | `GET /api/agents/earlier`, and `POST /api/agents/reopen` takes its ids (*Earlier conversations*) | with `agent-actions`, not with `--herdr=mock` |
  | `plan-usage` | `POST /api/usage/{kind}` (*Subscription left*) | with `agent-actions`, unless the daemon runs with `--cli=off` |
| `usage-page` | `GET /api/usage/kinds`, and `agy`, `group` and limits past their time in `POST /api/usage/{kind}` (*Subscription left*) | with `plan-usage` |
  | `attention` | each agent of `/api/state` has an `attention`, plus `attention_counts`; `POST /api/agents/{pane_id}/seen` and `/pin`; the `agent.attention` event (*Attention*) | when the daemon keeps seen and pinned marks (always, in practice) |
  | `space-mute` | `POST /api/spaces/{id}/mute`, `space_mutes` in `/api/state`, `muted` on a space, the `space.muted` event (*Attention*) | when the daemon keeps space mutes (always, in practice) |
  | `term` | the terminal socket `GET /term` for live agent windows ([`term-contract.md`](term-contract.md)) | when herdr is 0.9.2 or newer, or herdr-core has `terminal.attach` (not with `--herdr=mock`) |
  | `files` | the read-only file browser of an agent's or a space's folder (*Files*) | unless `web.files` is false |
  | `folders` | the folder picker, `GET /api/folders` (*Folders*) | always |
  | `folders.create` | New folder here, `POST /api/folders` (*Folders*) | with `folders` |
  | `plans` | the plans assistants proposed, `/api/plans` (*Plans*) | when `plans.json` can be read (always, in practice) |
  | `projects` | one conversation with a lead and its threads, `/api/projects` (*Projects*) | when the records of projects can be read (always, in practice) |
  | `project-goal-optional` | `POST /api/projects` takes no `goal`; the first message becomes it (*Projects*) | with `projects` |
  | `project-new-folder` | `new_folder` in `POST /api/projects`, `GET /api/folders/new` (*Folders*) | with `projects` |
  | `project-suggest` | suggested threads and their start, `suggestions`, `group`, `suggested`, `suggestion`, `ended_by` (*Projects*) | with `projects` |
  | `voice-call` | a call put through to an agent's own voice: the `call` message, `call` on an agent of `/api/state`, `POST /api/agents/{pane_id}/call`, `POST /api/call/end`, `voice_calls` in the settings (*Voice calls*) | with a voice and real agents (not with `--voice=off` or `--herdr=mock`) |
  | `pending-edit` | the change a question is about: `edit` on a question, `GET /api/pending/{id}/edit`, `edit_hash` and `edit_seen` on an answer (*The edit*) | with `screen` |
  | `agent-later` | `POST /api/agents/{pane_id}/put-away` and `/later`; `put_away`, `later` and `back_from_later` in an `attention` (*Later and Put away*) | with `attention` |
  | `agent-plan` | `plan` on an agent of `/api/state`, `GET /api/agents/{pane_id}/plan` (*An agent's plan*) | with `screen` |
  | `agent-running` | `running` on an agent of `/api/state`, `still_running` in an `attention` and in `attention_counts`, `GET /api/agents/{pane_id}/running`, the `agent.running` event (*What still runs*) | with `screen` |
  | `usage-limit` | `usage_limit` on an agent of `/api/state` (*Stopped at a usage limit*) | with `screen` |

  A new optional part of the contract is a new feature, not a new
  protocol: a client uses it only when `bot-ready` lists it, and a
  daemon without it never sees its messages, so `protocol` stays 1.

- **Order.** The daemon sends its `status` **at once** on connect,
  before the handshake; `bot-ready` follows the client's `client-ready`. A client must
  not wait for `bot-ready` before it sends audio or its `mute`/`silence`
  state — it sends `client-ready` first and carries on.
- **No `client-ready`.** A client whose first frame is anything other
  than `client-ready` (a control message or audio) predates the
  handshake. It is refused as protocol 0, as under *Too old*, and nothing
  it sent reaches the voice. One that sends nothing for **10 s** may be a
  current app that was suspended: it gets no `error`, only a close with
  code **1013**, and should connect again.
- **Too old.** A client below `min_protocol` (a `client-ready` with a
  lower `protocol`, or another first frame)
  gets an `error` it can show as is, then `status` `closed` with reason
  `protocol_too_old`, then a close with WebSocket code **4001** and a
  short reason; it sees no `bot-ready`. It should not reconnect in a
  loop: it tells the user to update the app. A refused client never
  replaces the client already attached.

  ```json
  {"type":"error","message":"This app is too old for the Sheepdog on your computer (version 0.4.2). Update the app."}
  {"type":"status","voice":"closed","muted":false,"reason":"protocol_too_old"}
  ```

- **Too new.** A client that needs a newer daemon than the one it got (a
  `bot-ready` `protocol` below the client's own minimum) closes and tells
  the user to update the daemon.
- `web.client.connect {client_id, remote, replaced, pending}` —
  `pending` when another client was attached, in which case
  `web.client.attach {client_id, replaced}` follows once the handshake is
  accepted.
- Logged as `web.client.hello {client_id, protocol, client, accepted}`:
  `client` is the `client-ready`'s `{name, version, platform}` (null
  without one); a client refused for skipping `client-ready` adds `why`
  (`first_frame` or `timeout`). A second `client-ready` on the same
  connection is ignored.

## Frame types

| Frame        | Direction        | Payload                                             |
|--------------|------------------|-----------------------------------------------------|
| binary       | client → server  | raw PCM16 little-endian, mono, **16 000 Hz**        |
| binary       | server → client  | raw PCM16 little-endian, mono, **24 000 Hz**        |
| text         | both             | one JSON object per frame, `{"type": …}`            |

There is no framing inside a binary frame: it is a contiguous run of samples
(`byte length` must be even). Recommended client frame size is 20–100 ms
(640–3 200 bytes at 16 kHz); the daemon forwards frames as they arrive.
Server frames are whatever the model returns (observed 40–730 ms); the client
must play them gaplessly by appending to a playback buffer, never by
scheduling each frame at "now".

## Client → server control messages

| Message                              | Meaning                                                                                                   |
|--------------------------------------|-----------------------------------------------------------------------------------------------------------|
| `{"type":"mute","on":true\|false}`   | Mute state changed. See *Mute semantics*.                                                                 |
| `{"type":"silence","on":true\|false,"speech_end_ms":N?,"seq":N?,"mono_ms":N?,"rtt_ms":N?}` | The client's silence gate closed (`on:true`, no binary frames follow) or reopened (`on:false`). Optional timing stamps on `on:true` decompose end-of-speech latency; see *Silence gate*. |
| `{"type":"speaking","on":true\|false}` | The client's own speech detector opened (`on:true`, it hears the user) or closed. Optional; see *Client speech detector*. |
| `{"type":"playback","state":"started\|drained\|flushed","played_ms":N}` | The client's player started, drained or flushed. See *Playback reports*. `played_ms` is required for `drained` and `flushed` (optional, taken as 0, for `started`). |
| `{"type":"drain","at":"…","buffer_ms":N,"played_ms":N,"received_ms":N?,"reason":"dry\|early"?}` | The client's player ran dry, for diagnosis only. Requires the `feedback` feature. See *Feedback and drains*. |
| `{"type":"cancel"}`                  | The "stop" button. The daemon stops current playback (it will send `flush`) and runs the `stop` tool (the stop procedure) in the supervisor. Equivalent to the user saying "stop". |
| `{"type":"text","text":"…"}`         | Simulate an utterance: the text is fed to the voice session as if the user had spoken it (`/debug` and the `/voice` text box use this). It is recorded as a typed user input, which the one rail accepts like a transcript (dev/reference/roles.md "The one rail"). Without a voice session (`--voice=off`) the daemon echoes it as an `in` transcript and answers through its text router with one `out` transcript (a text routed to `cancel` yields `flush` then the `out`), or with an `error` when the text cannot be routed. |
| `{"type":"screen-subscribe","pane_id":"…"}` | Show me this agent's window; `screen` frames follow. Replaces the client's previous subscription. See *Agent window over /ws*. |
| `{"type":"screen-unsubscribe"}`      | Stop the window's `screen` frames. |
| `{"type":"visibility","visible":true\|false,"voice_screen":true\|false}` | Whether the client's screen can be seen now (`visible`: the app in the foreground, the page not hidden) and its voice screen is the one in front (`voice_screen`, taken as false when absent). Requires the `cards` feature. See *Cards*. |
| `{"type":"ping","gated_frames":N?,"peak":N?,"underruns":N?,"drains":N?,"buffer_ms":N?,"rate":F?,"stretched_ms":N?,"audio_state":S?,"aec":S?}` | Liveness probe; the daemon answers `pong`. Clients should send one every 5–30 s; `/voice` sends one every 5 s (the `web.client.stats` interval) and waits for the pong before the next. The optional counters (frames withheld by the silence gate so far; last input peak in Int16 LSB; the playback jitter buffer's underrun and drain counts and the audio buffered right now in ms; the time-stretch's current playback rate and the total wall-clock ms played at a rate other than 1.0 — see "Playback jitter buffer" below; the page's AudioContext state, `running`/`suspended`/`interrupted`/`closed` — a context that is not running plays nothing and stops updating the counters; `aec`, the microphone's echo cancellation as the browser reports it in `track.getSettings().echoCancellation`: `"true"`, `"false"`, or `"unknown"` when the browser does not say — other values are ignored; `/voice` also shows "Use headphones or the app: this browser's echo cancellation is off" when it is `false`, or `unknown` on a mobile browser) are copied into every following `web.client.stats` event until the next ping, with `playback_age_ms` (how old that sample is; absent before the first ping with `buffer_ms`), `audio_state` and `aec`. A value repeated across stats lines with a growing `playback_age_ms` is one old sample, not a stalled player. The event also carries `send_wait_max_ms`/`send_wait_p95_ms` (how long a recent audio frame waited in the daemon's per-client send queue; near 0 in normal operation), and with Gemini Live the echo gate's `echo_armed`, `echo_withheld_frames`, `echo_released_frames`, `echo_opens` (dev/eval/reports/2026-10-03-echo.md: once this client's echo has shown itself, microphone audio the playing reply explains is held back). |

Unknown `type` values are answered with an `error` message and otherwise
ignored; the connection stays open. Unknown *fields* are ignored (a newer
client's extra `ping` counters must not break an older daemon).

Examples (`client-ready` is under *Protocol version and handshake*):

```json
{"type":"mute","on":true}
{"type":"silence","on":false}
{"type":"silence","on":true,"speech_end_ms":300,"seq":48,"mono_ms":12400,"rtt_ms":22}
{"type":"speaking","on":true}
{"type":"cancel"}
{"type":"text","text":"what is auth doing"}
{"type":"screen-subscribe","pane_id":"w1:p2"}
{"type":"screen-unsubscribe"}
{"type":"visibility","visible":true,"voice_screen":true}
{"type":"visibility","visible":false,"voice_screen":true}
{"type":"ping"}
{"type":"ping","gated_frames":120,"peak":3400,"underruns":1,"drains":4,"buffer_ms":180,"rate":0.97,"stretched_ms":2300,"audio_state":"running","aec":"true"}
```

## Server → client control messages

| Message                                                                  | Meaning                                                                                                         |
|--------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------|
| `{"type":"flush"}`                                                       | **Drop the playback buffer now.** Sent when the model was interrupted (barge-in, `cancel`, an interrupting push). Audio frames received before this message must not be played; frames received after it start a new utterance. |
| `{"type":"status","voice":"connecting\|connected\|reconnecting\|closed","muted":bool,"reason":"…"?,"stalled":true?,"provider":"gemini\|openai"?}` | Voice session state. Sent once on connect and on every change. `reason` is set for `closed` (e.g. `"replaced"`, `"shutdown"`, `"error"`); with GPT-Live, `connected` carries `reason:"standby"` while no billed session is open (it opens on the next speech or push) and no reason while one is. `muted` echoes the daemon's view of the mute state. `stalled` is present (true) while the model has not reacted to the user's last utterance for `gemini.stall_after_s`; the next status without it means the model answered or the connection was recycled. `provider` is the voice provider behind the session (absent with `--voice=off`); a provider switch sends `flush` then a fresh `status` with the new provider. |
| `{"type":"transcript","dir":"in\|out","text":"…","final":bool}`          | Incremental transcription. `in` = what the model heard from the user, `out` = what the model is saying. Fragments of one utterance arrive in order; `final:true` closes it. Output fragments rarely carry `final:true`; treat the next `in` transcript or a `flush` as the boundary. When the model's turn completes while an `out` utterance is open, the daemon also sends an empty closing fragment (`"text":"","final":true`, once per turn); append nothing and mark the utterance final. An older daemon never sends it, so a client also closes an utterance that got no fragment for a few seconds. GPT-Live has no end-of-utterance event: the daemon closes an `in` utterance with an **empty** fragment (`"text":"","final":true`) once the words stop; a client appends nothing and starts a new bubble for the next `in` text. |
| `{"type":"error","message":"…","problem":"…"?,"role":"…"?,"provider":"…"?,"fix":"…"?}` | A non-fatal problem the user should see (e.g. rate limited, bad control message). The connection stays open. With `problem` it is an account problem; see *Account problems*. |
| `{"type":"pong"}`                                                        | Reply to `ping`.                                                                                                |
| `{"type":"screen","screen":{…}}`                                         | The subscribed agent's window changed (*Agent window over /ws*).                                                 |
| `{"type":"screen-error","pane_id":"…","message":"…","ended":true?}`      | The subscribed window could not be read; `ended` means the subscription is over.                                 |
| `{"type":"card","card":{…}}`                                             | The orchestrator put something on the user's screen (*Cards*). Only sent to a client that reported itself visible (`voice_screen` or not). |
| `{"type":"voice-command","action":"stop"\|"ptt"\|"mute","on":bool?}`      | Another client of the daemon controls this one's voice (*Voice commands over HTTP*). Requires the `voice-command` feature; a client that does not know the type ignores it. |
| `{"type":"call","call":{…}}`                                             | The one voice call changed (*Voice calls*). Only sent to a client that listed `voice-call` in its `client-ready`. |

Examples (`bot-ready` is under *Protocol version and handshake*):

```json
{"type":"flush"}
{"type":"status","voice":"connected","muted":false,"provider":"gemini"}
{"type":"status","voice":"connected","muted":false,"reason":"standby","provider":"openai"}
{"type":"status","voice":"connected","muted":true,"stalled":true,"provider":"gemini"}
{"type":"status","voice":"closed","muted":false,"reason":"replaced"}
{"type":"transcript","dir":"in","text":"is auth done","final":true}
{"type":"transcript","dir":"out","text":"Auth finished its tests.","final":false}
{"type":"error","message":"rate limited, retrying"}
{"type":"error","message":"DeepSeek says the balance is used up, so the orchestrator cannot use it.","problem":"balance","role":"orchestrator","provider":"deepseek","fix":"top up the account (https://platform.deepseek.com)"}
{"type":"pong"}
{"type":"voice-command","action":"stop"}
{"type":"voice-command","action":"ptt","on":true}
```

## Account problems

When the orchestrator's or the voice's provider fails because of the
account — an invalid key (`problem:"invalid_key"`), a used-up quota
(`"quota"`, not a per-minute rate limit) or a used-up balance
(`"balance"`, HTTP 402) — the daemon sends one `error` message with
these optional fields:

- `message`: a plain sentence naming the service and what it blocks;
- `problem`: `invalid_key`, `quota` or `balance`;
- `role`: what it blocks, `orchestrator` or `voice`;
- `provider`: the provider id (`gemini`, `vertex`, `deepseek`, `openai`, or an
  OpenAI-compatible provider's name);
- `fix`: the one-line fix, which may name the key's variable and the
  console URL.

It is sent once when the problem starts, not on every retry, and again
to each client that attaches while it lasts (after the first `status`).
It lasts until the provider answers again (or, for the orchestrator, the
provider is selected again in the model picker). Nothing tells the
client that it ended; a client may hide it after a while. Show `message`
and `fix`; `message` alone is a complete sentence. The orchestrator's problems are also spoken once by the voice,
in the user's language (and are the answer to the user's words while the
orchestrator has no provider left). The voice's own problems cannot be
spoken by the voice: `/voice` reads them aloud once with the browser's
speech synthesis.

## Mute semantics

- **Muted means silence, not zeros.** While muted the client sends **no
  binary frames at all** (do not send zero-filled frames). The daemon also
  drops any audio frame that arrives while it believes the client is muted,
  so a race around the `mute` message cannot leak audio.
- The client sends `{"type":"mute","on":true}` *before* it stops sending and
  `{"type":"mute","on":false}` *before* it resumes. The daemon confirms the
  state in the next `status` message.
- Muting does not stop playback: the model can keep speaking and pushes are
  still delivered. There is no barge-in from a muted mic (plan §6).
- Reconnecting clients start **unmuted**; a client that wants to stay muted
  sends `mute` right after connecting.
- `POST /api/voice/mute {"on":true|false}` changes the same hub mute
  state without opening `/ws` (a second `/ws` client would replace the
  attached one). It has the same auth as `GET /api/state`, sends the
  attached `/ws` client the same confirmation `status`, and answers
  `{"muted":bool now}`. A body without a boolean `on` is `400`; with
  `--voice=off` it is `503` with
  `{"error":"the voice is off (--voice=off)"}`. The
  `web.client.mute` event carries `via:"http"`, versus `via:"ws"` for
  the control message. Like every mute, it lasts until the next `/ws` client connects
  (which starts unmuted).
- `POST /api/turn {"text":"…"}` is a typed turn for the orchestrator with a
  text reply: it answers `{"reply":"…","turn_id":"…","acted":bool}` once the
  turn is over. It runs the same orchestrator turn a spoken `to_supervisor`
  does (tools, approvals and history as for speech), but waits for the reply
  whatever `brain.reply_wait_s` is, and nothing is spoken. The voice gets one
  `voice.push` at `urgency: silent` saying what was typed and answered, so its
  next spoken turn knows. `turn_id` is the utterance id on the turn's `brain.*`
  events. A missing, empty or non-string `text` is `400`; with the orchestrator
  off it is `503` with `{"error":"the orchestrator is off (<reason>)"}`, plus
  `"key"` naming the variable when a missing key is the reason
  (`"GEMINI_API_KEY"`, `"ANTHROPIC_API_KEY"`, …); if a
  spoken turn claimed the typed words first (it answers them), `409`. It
  takes an `Idempotency-Key` like any device `POST`. `GET /api/conversation`
  shows the typed line (`kind:"shepherd"`, `via:"typed"`) and the reply
  (`kind:"dog"`, `via:"typed"`).

## Voice commands over HTTP

A client that does not hold `/ws` (the desktop panel) controls the voice
of the one that does. Both routes have the same auth as `GET /api/state`
and the checks of `POST /api/voice/mute`: with `--voice=off` they are
`503` with `{"error":"the voice is off (--voice=off)"}`, and with no
attached `/ws` client `409` with `{"error":"no voice client"}`. They
answer `{"ok":true}`.

- `POST /api/voice/stop` (no body) cuts the current speech. The daemon
  does it itself, through the path of the `cancel` control message (the
  stop tool, `flush`, an interrupting push of the result), so it works
  with any client. It then sends the holder
  `{"type":"voice-command","action":"stop"}` as a notice: a client that
  keeps its own playback or capture state can follow (end push-to-talk,
  show "stopped"). The client sends nothing back.
- `POST /api/voice/ptt {"on":true|false}` is hold-to-talk: the daemon has
  no state to change, so it only sends the holder
  `{"type":"voice-command","action":"ptt","on":true|false}`. The client
  opens its microphone while `on` is true and closes it when false, with
  the usual `mute`, `silence` and `speaking` messages. A body without a
  boolean `on` is `400`. Logged as `web.client.ptt {on}`.
- `POST /api/voice/mute {"on":true|false}` (*Mute semantics*) also sends
  the holder `{"type":"voice-command","action":"mute","on":true|false}`,
  **before** the `status` that confirms the mute. A client that owns its
  mute state and answers a disagreeing `status` by restating its own (the
  iPhone app and Sheepdog.app) takes the command as the user's own mute,
  so the status that follows agrees. Unlike the two routes above, mute
  needs no holder: with none it only changes the hub state.

```json
{"type":"voice-command","action":"stop"}
{"type":"voice-command","action":"ptt","on":false}
{"type":"voice-command","action":"mute","on":true}
```

A client that does not know `voice-command`, or one of its actions,
ignores it, as it does any message it does not know. The iPhone app
implements `mute` only.

## Silence gate

Near-zero PCM streamed continuously degrades the model session (WP7b:
turns answered only after 4–35 s, idle pushes swallowed), and a hardware-muted or very quiet microphone produces exactly
that. The client therefore gates its capture:

- A frame whose peak is below **8 LSB** (Int16) counts as silent. After
  **300 ms** of consecutive silent frames the gate closes: the client sends
  `{"type":"silence","on":true}` and then **no binary frames** until the
  input rises again.
- The first frame at or above the floor reopens the gate: the client sends
  `{"type":"silence","on":false}`, then the last **100 ms** of withheld
  frames (pre-roll, so the first syllable is not clipped), then the live
  frames.
- The daemon logs each transition as `web.client.silence {on}`; when the
  client includes optional timing stamps on `on:true` (`speech_end_ms`,
  ms elapsed on the client since the last voiced frame in the open
  segment, omitted when 0 voiced frames occurred; `seq`, cumulative
  binary frames sent on this socket; `mono_ms`, client monotonic ms, also
  sent on `client-ready` and `ping`; `rtt_ms`, latest `/ws` `ping`→`pong`
  round-trip ms), the daemon logs `speech_end_ms`, `seq`,
  `audio_frames_in` and skew-free `uplink_lag_ms` alongside `on`. On
  `on:true` it tells the model the audio stream paused (Gemini: 1 s of a
  ±8 LSB comfort-noise floor at real-time pace, then `audioStreamEnd`,
  the same signal `mute` sends) so the server VAD closes the user's turn
  instead of waiting for frames that will not come — without the tail an
  utterance followed by digital silence was never transcribed (the
  audio-e2e harness, `dev/archive/history/audio-e2e-results.md`). The next binary frame
  cancels a tail still running and reopens the stream on the model side.
  GPT-Live instead gets silence frames from the daemon while the gate is
  closed, since its session timeline advances with input audio.
- `web.client.stats` reports `silent` (gate closed right now),
  `silence_transitions`, and the ping-carried `gated_frames` and `peak`.
- The thresholds are the client's; `/voice` takes `?gate=off` and
  `?gate_floor=LSB&gate_hold=ms&gate_preroll=ms`. A client that never sends
  `silence` is treated as always open, and a reconnecting client starts
  open (send `silence` right after connecting if the gate is closed).

`mute` and `silence` are independent: a muted client sends neither frames
nor `silence` transitions; the gate resumes its own bookkeeping on unmute.

## Playback reports

Added for WP-B, WP-C, WP-D. The daemon only knows what it *sent*; Gemini generates
~4× real time, so the model's turn is over seconds before the user
has heard it. The client therefore reports what its player does:

```json
{"type":"playback","state":"started","played_ms":0}
{"type":"playback","state":"drained","played_ms":4200}
{"type":"playback","state":"flushed","played_ms":1850}
```

- **`started`** — the player began playing after being empty (the
  jitter buffer reached its start target). Not sent when it resumes
  from a mid-reply underrun (see `drained`).
- **`drained`** — the queue ran empty, the last sample played, and no
  new audio arrived within the underrun window (300 ms; *Playback
  jitter buffer*). An underrun that resumes within the window is the
  same run: no `drained`, no `started`, and `played_ms` keeps counting.
  A client that cannot tell may send `drained` at every dry ring: the
  daemon keeps "speaking" for 300 ms after `drained` and carries the
  run's remaining audio over, so the only cost is an extra message.
- **`flushed`** — on **every** `flush` from the daemon (and on a local
  flush such as the page's stop button), even with nothing playing
  (`played_ms: 0`).
- **`played_ms`** is the audio of the current run actually played since
  the last `drained`/`flushed` — at `drained` the run's whole length,
  at `flushed` how much of the cut-off run was heard. It is measured in
  **stream time**: milliseconds of the daemon's 24 kHz audio consumed
  by the player (samples received minus samples still buffered), not
  wall-clock time, so the adaptive time-stretch (0.85–1.05×) does not
  skew it. The web page's `Player` (`audio-util.js`) implements this;
  the iOS app must match (stream time, and `flushed` on every flush).

What the daemon does with them:

- **"Speaking" means the user is still hearing it.** The voice
  session counts as speaking while the model generates **or** the
  client plays: from `started` until `drained` (+ 300 ms, a gap hold)
  or `flushed`; audio sent that the client has not started yet counts
  until its expected end. An INTERRUPT push that arrives while the
  client still plays a finished turn is deferred to WHEN_IDLE
  (`voice.push_deferred`) instead of cutting the sentence, and the gap
  between spoken pushes (`PushGap`, 2 s) runs from `drained`. A started
  run with no `drained` stops counting 5 s after the expected end of
  the audio sent (a lost message cannot pin the voice "speaking"), and
  a client that detaches or is replaced is forgotten at once.
- **Without playback reports** (`voice-test`) the
  daemon falls back to a timing guess: a reply counts as playing until
  the audio sent so far would have finished at real time from when it
  started arriving (audio_ms delivered minus wall time), with no
  jitter-buffer allowance. The session treats a client as reporting
  once it has sent one `playback` message.
- **The orchestrator hears what the user heard.** Each `flushed` whose
  `played_ms` is short of the run (by more than 150 ms) maps
  `played_ms` onto the run's output transcript — each transcript
  fragment is placed at the number of audio bytes sent when it arrived,
  and the fragment straddling the cut contributes a proportional share
  of its words — and the orchestrator's `Assistant said` line for that speech
  becomes `Assistant said (cut off after N s): "…heard part…"`. GPT-Live
  uses the same byte-count method rather than the `start_ms`/`end_ms` on
  its output transcript: the daemon drops silent output audio before it
  reaches `/ws`, so the model's own timeline is not the stream the
  client played.
- Each report is logged as `voice.playback {state, played_ms, run_ms}`
  (`run_ms`: audio the daemon sent in that run; a cut adds `cut`,
  `heard`, `said`).
- Not done (TODO): telling the voice model silently which part was
  heard ("the user heard only: …"). A context push right after a
  barge-in lands while the user is talking, where Gemini's turn
  handling is most fragile, and it cannot be verified offline.

## Feedback and drains

The user can mark a moment of the conversation from the app ("that
paused"), and the mark has to say where the pause came from: the voice
model stopped sending audio, the audio was late on its way to the
phone, or the phone's player lost or ran out of audio it had. Both
parts are behind the `feedback` feature.

**`POST /api/feedback`** (auth like every `/api` route). Body:

```text
{"tag":"paused","note":"that paused","client_ts":"2026-10-08T00:49:01.250Z","conversation_turn":"b-12"}
```

- `tag` is one of `paused` (the app's one-tap default, and what an
  empty tag means), `wrong_answer`, `too_short`, `too_long`,
  `misheard`, `other`; anything else is `400`.
- `note` is optional free text (the first 500 characters are kept);
  `client_ts` is when the user tapped, RFC 3339 on the phone's clock
  (`400` if it does not parse); `conversation_turn` optionally names
  the conversation item on screen (the app's own id).
- Answer: `{"ok":true,"id":"fb-…","ts":"…"}`.
- Logged as `user.feedback {id, tag, note, server_ts, client_ts,
  skew_ms, conversation_turn, snapshot}`. `skew_ms` is the server
  time minus `client_ts` (request latency plus clock offset). The
  `snapshot` is the last 30 s as the daemon saw it: the voice provider
  and model; each run of the voice's output audio with a chunk in the
  window, with its timing (the `voice.audio_timing` shape) and every
  chunk's arrival, length and write to the client
  (`[arrival ms, audio ms, written ms or -1]` from the run's start);
  the window's transcripts, playback reports, drains, client stats,
  pushes, tool calls and orchestrator turns (long strings cut to 200
  characters); and the orchestrator turns still in flight.
  `sheepdog feedback` lists the marks with a diagnosis read off it.

**`drain`** (client → server). Each time the client's player runs out
of audio — the end of every reply as well as a mid-reply underrun — it
may send:

```json
{"type":"drain","at":"2026-10-08T00:48:51.950Z","buffer_ms":0,"played_ms":3850,"received_ms":3850,"reason":"dry"}
{"type":"drain","at":"2026-10-08T00:48:51.950Z","buffer_ms":3900,"played_ms":3850,"received_ms":7800,"reason":"early"}
```

- `at` (required) is when it ran dry, RFC 3339 with milliseconds on
  the client's clock; `played_ms` (required) and `received_ms` are the
  current run's stream ms played and received by then (as in
  *Playback reports*); `buffer_ms` (required) is what the client
  believed it still had buffered: 0 for an ordinary dry ring, more when
  the player finished early and that audio never played.
- `reason`: `dry` (the predicted playhead ran out) or `early` (the
  player said it had finished before the predicted playhead got there:
  on iOS an audio-engine restart discards what was scheduled).
- **Diagnostic only.** It does not count as a playback report: the
  `started`/`drained` reports still drive "speaking", and a daemon
  without the feature answers it with an `error`, so a client sends it
  only when `bot-ready` lists `feedback`.
- Logged as `web.client.drain {client_id, at, buffer_ms, played_ms,
  received_ms, reason, skew_ms}` (`skew_ms`: the daemon's receive time
  minus `at`).

## Client speech detector

Push timing needs to know when the user is talking; the input
transcript arrives late (the daemon's own rule is "an input transcript
within 1.5 s"), so a push can start just as the user does.

- A client with its own voice-activity detector sends
  `{"type":"speaking","on":true}` when it opens on the user's
  speech and `{"type":"speaking","on":false}` when it closes. Once a
  client has sent one `speaking` message, `speaking` is
  **authoritative** for that connection.
- A client that never sends `speaking` has its **silence gate** read
  the same way: `silence` `on:false` (the gate reopened) counts as
  speaking, `on:true` as not. This is what `/voice` does today — its
  "detector" is the gate, which opens on any input above the noise
  floor.
- While the detector is open, spoken pushes wait (both urgencies); when
  it closes they wait 300 ms more. An open detector holds pushes on its
  own for at most 8 s since it opened — a gate held open by room noise
  must not hold pushes forever; past that only input transcripts hold
  them. The transcript rule stays in force alongside (whichever holds
  longer): after `silence on:true` the daemon still streams 1 s of
  comfort noise before `audioStreamEnd`, so the model's own turn for
  the user is still open for a moment.
- Logged as `web.client.speaking {client_id, on}` (`speaking`
  messages; gate transitions stay `web.client.silence`).

## Playback jitter buffer

Server audio frames arrive in bursts (observed 40–730 ms per frame, and
on GPT-Live, gaps up to ~1.5 s within one reply — `dev/archive/history/audio-e2e-results.md`,
"GPT-Live playback gaps"), and GPT-Live delivered its audio at
only **0.72–0.86× real time** on sustained average until the daemon paced
its input at real time (2026-09-25: ≈1.0×, gaps under ~320 ms; see
"GPT-Live input pacing" in `dev/archive/history/audio-e2e-results.md`). A client that starts
playing a frame the instant it arrives, or that buffers a fixed small
amount, underruns audibly mid-sentence. Every client (the web page's
`audio-util.js` `Player` + `Wsola`; the iOS app implements the **same
numbers**) runs an **adaptive jitter buffer with pitch-preserving
adaptive time-stretch**:

**Target per provider** (the client learns the provider from
`status.provider`; until it knows, Gemini's):

| Provider | Start target (and floor) | Cap |
|---|---|---|
| `gemini` | 150 ms | 500 ms |
| `openai` (GPT-Live) | 400 ms | 2000 ms |

- **Start**: buffer the target before playing the first frame of an
  utterance (or of a resume after running dry); a short utterance that
  never reaches it starts anyway after target + 250 ms of waiting.
- **On a mid-utterance underrun** (the buffer ran dry and more audio
  arrives within 300 ms — not the natural end of the reply): raise the
  target by **100 ms**, up to the cap, and do **not** resume on the first
  new chunk — wait until the buffer refills to the (now higher) target.
  The raised target persists for the session.
- **After an utterance that played through without an underrun**, decay
  the target by **20 ms**, floored at the provider's start value.
- **Playback rate** r is a function of the buffered audio b (everything
  received and not yet played, including the stretcher's own lookahead)
  against the current target T:

  | b | r |
  |---|---|
  | b > 2T | 1.05 while the lag debt is > 0 (catch up), else 1.00 |
  | T ≤ b ≤ 2T | 1.00 |
  | T/2 ≤ b < T | linear, 0.90 at T/2 → 1.00 at T |
  | T/4 < b < T/2 | linear, 0.85 at T/4 → 0.90 at T/2 |
  | b ≤ T/4 | 0.85 (floor) |

  r < 1 plays slower than real time, so the buffer drains more slowly.
  **Catch-up only pays back lag the slow-down added:** while r < 1 the
  client accumulates a lag debt of (1 − r)·dt; r = 1.05 is allowed only
  while the debt is > 0 and b > 2T, and each step at r > 1 subtracts
  (r − 1)·dt (the debt never goes below 0). The debt is reset at the end
  of each reply (a drain) and on `flush`. So a source that arrives far
  ahead of real time (Gemini, ~4×) plays at 1.00, not 5 % fast.
  Rate changes are **slewed at most 0.02 per 20 ms** of output (re-evaluated
  every 10 ms hop), so they are inaudible. r is only applied while playing.
- **Time-stretch is pitch-preserving WSOLA** (waveform-similarity
  overlap-add) on the 24 kHz mono stream, before resampling to the device
  rate: frame **20 ms** (480 samples), overlap **10 ms** (50 %, periodic
  Hann windows that sum to 1), similarity search **±8 ms** (±192 samples)
  around the nominal input position, maximising the normalised
  cross-correlation with the natural continuation of the previous frame
  over the overlap. The output advances 10 ms per frame, the input
  10 ms × r on average. At r = 1 every frame is the natural continuation,
  which reconstructs the input exactly. With less lookahead than a frame
  plus the search (the end of a reply, a nearly dry buffer) the stretcher
  plays the continuation at r = 1, and with less than a frame it passes
  the remaining samples through unchanged — it never holds audio back.
- **Cross-fade every start or resume over ~8 ms** (ramp in from silence)
  so a fresh utterance or a post-underrun resume never clicks; fade out
  over ~2 ms on a drain or a `flush`, which also resets the rate to 1 and
  the lag debt to 0 and empties the stretcher.
- Report `underruns`, `drains`, `buffer_ms` (audio buffered right now,
  including the stretcher's lookahead), the current `rate` and
  `stretched_ms` (total wall-clock ms played at r ≠ 1.0, either direction)
  on the `ping`
  message (above) so `web.client.stats` can see them.

This does not guarantee zero underruns: the floor is 0.85×, so a reply
whose audio arrives slower than that on sustained average
(`realtime_ratio` in the daemon's `voice.audio_timing` log) still runs dry
once the buffer is spent. On the recorded GPT-Live timelines
(`web/voice/testdata/gptlive-*.json`, 0.78× and 0.69×) underruns go from
3 → 0, 2 → 1 and 4 → 1 (chained) versus the Gemini policy without
stretch (`playback-timeline.test.mjs`); on a synthetic 60 s reply built
from the same recorded gaps (0.73×) from 23 → 11. What the policy
reliably removes is the *click* — an underrun is a faded pause.

## Ordering guarantees

- Within one direction, frames are delivered in the order sent (WebSocket
  guarantee). The daemon emits `flush` on the same connection *before* the
  first audio frame of the next model utterance, so "everything received
  before `flush` is stale" is exact.
- Text and binary frames are interleaved in the order the daemon produced
  them; a `transcript` may precede or follow the audio it describes by a few
  frames, so clients must not synchronise captions to audio byte counts.
- The daemon never sends binary frames before the first `status` message.
  `bot-ready` comes after that `status`, in reply to `client-ready`;
  audio may arrive before it.
- Client control messages are handled in order; `cancel` followed by audio
  frames means the audio is a new utterance.

## Reconnect behaviour

- **Browser reconnect.** The daemon session persists. The new client gets a
  `status` and then continues: any model audio produced while no client was
  attached is **dropped**, not queued (the conversation is real time), and
  logged once per model turn as `web.audio_unheard {bytes, provider}` (the
  turn's `voice.audio_timing` has its length). A pending `flush` is not
  replayed.
- **Pushes wait for a listener.** While no client is attached, the voice
  session holds every spoken push (idle or interrupt) — an orchestrator reply that
  came after the page closed, an announce, a kept promise — instead of
  making the model say it to nobody: `voice.push_held {text, urgency,
  reason: no_listener, push_id, …}` once per push, then `voice.push_released
  {…, held_ms}` and the usual `voice.push` when a client attaches, where
  it goes out under the usual urgency rules (after the model's turn, never
  over the user). A push held 5 minutes is dropped
  (`voice.push_dropped {reason: no_listener, age_ms}`). Silent pushes are
  context and are never held. Both providers log `voice.client {attached}`
  when the attach state changes; an open GPT-Live session is not kept open
  (billed) for a held push, and a fresh one opens for it on attach. What
  cannot be held is the model's own reply to audio it heard before the
  page went away (see `web.audio_unheard` above), except for the
  mid-turn handoff below.
- **Mid-turn handoff.** When the client is replaced or detaches while the
  model is speaking a turn (its `turn complete` has not come), the part of
  the turn's out transcript the user has not heard becomes a push, so the
  next client says the rest: the daemon logs `web.turn_handoff {reason
  replaced|detach, chars}` and pushes it (`when_idle`, tagged `handoff`)
  through the session's push queue, where it is held like any spoken push
  (`voice.push_held`, dropped after 5 minutes). *Heard* is what the
  playback reports acknowledge: the turn's transcript up to the last
  `drained` report from the attached client, so with no `drained` yet the
  whole turn so far is handed off. The report gives no finer position
  mid-turn, and a handoff is better too long than silent. What the model
  generates after a detach is audio for nobody; when the turn completes
  with nobody attached, that tail is handed off as a second push. A text
  is handed off once (replacing twice hands off nothing the second time),
  a turn that is complete or was cut (`flush`, barge-in) hands off nothing,
  and the reply Gemini finished generating but the client is still playing
  is out of scope (its turn is complete). `/api/conversation` keeps the
  turn's full text as its `dog` item; the handoff push is not a chat item.
- **Voice reconnect.** When the daemon reconnects to the model (GoAway, drop,
  rate limit), clients see `status: reconnecting` then `status: connected`.
  Audio frames the client sends during the gap are buffered by the daemon
  (bounded, oldest dropped) and replayed on reconnect; nothing is required
  from the client.
- **Voice closed.** `status: closed` with a `reason` means the voice session
  is gone for good (daemon shutting down, the API key rate limited). The client
  should stop capturing and show the reason. It may retry `/ws` after a few
  seconds; a `connecting` status means the daemon is trying again.

## Transport

One port carries TLS and plain HTTP ([0008-security.md](../design/0008-security.md#32-one-port-two-protocols)).
The daemon reads the first byte of each connection: `0x16` starts a TLS
handshake (TLS 1.2 or newer, ECDHE only, HTTP/1.1), anything else is
plain HTTP.

- **TLS** uses the daemon's own self-signed P-256 certificate, valid for
  one year, kept in `<data_dir>/tls/` (`key.pem`, `cert.pem`; the
  directory 0700, the files 0600). Clients pin its key, never a host name
  or address: the pin is `base64url(SHA-256(SubjectPublicKeyInfo))`
  without padding.
- **Plain HTTP is served to loopback only** (`127.0.0.0/8`, `::1`), for
  the local pages, the herdr hooks and the CLI. From any other address a
  page (`GET /`, `/voice`, `/debug`, their assets) answers `308` to the
  same path over `https://` at the same host and port, and everything
  else (`/api/*`, `/ws`, `/events`, `/term`) answers
  `426 {"error":"tls_required"}`, logged as `web.tls_required {path, remote}`.
- **On loopback every route checks `Host`**: it must be `127.0.0.1` (any
  `127.x`), `::1` or `localhost`, with any port. Anything else answers
  `403 {"error":"host_not_allowed"}` (`web.host_refused`), which stops a
  DNS-rebinding page.
- **A browser that opens a refused address gets a page**, not the body
  given here (`internal/web/errorpage.go`): any error of any route. The
  request's headers decide: `Accept` contains `text/html`, `Sec-Fetch-Mode`
  is absent or `navigate`, and there is no `Upgrade`. The status is the same.
  A program that sends such headers gets the page too; ask for
  `application/json` or `*/*` to get the body as written here.
- A connection has 10 seconds to send its first byte, and the TLS
  handshake and request headers must arrive within 10 seconds.

`GET /api/hello` carries the served key as `security`:
`{"pin":"<pin>","cert_expires":"2027-10-21T00:00:00Z","tailscale_https":"<name>"?}`.
The pin is a public key hash; a client never trusts this field, only the
pin in the pairing code. `tailscale_https` is the computer's `*.ts.net`
name while `web.tailscale_https` is on and its real certificate is
served: a TLS client asking for that name (SNI) gets it, every other
client (the app connects by address, with no SNI) gets the pinned key.
The pairing link's browser host is then that name; the `u=` addresses
stay the same.

### Loopback-only routes

These answer only this computer (`127.0.0.0/8`, `::1`) and refuse any
other caller with `403 {"error":"loopback_only"}` (`web.loopback_only
{path, remote}`), whatever it presents:

- pairing: `GET /api/pair`, `GET /api/pair/qr.svg`, `GET /api/pair/qr.json`;
- debug and internal: the `/debug` page, `/api/inject/*` (blocked,
  pane, done, state, screen, remove), `POST /api/herdr/event` (the herdr
  hooks), `POST /api/prompts/reload`, `GET /api/voice/system_prompt`,
  `GET /api/brain/{transcript,context,system_prompt}`,
  `GET /api/context/*`, `/testdata/*`;
- factory CLI control: `GET /api/factory/status`,
  `POST /api/factory/{start,stop,setting,report}`;
- projects: `POST /api/projects/report` (*Projects*);
- the setup page (`/setup`, `/api/setup/*`), the device list's changes and
  `POST /mcp` (the local way in for assistants), which also want a change
  from their own origin as JSON (*Auth*).

The model picker (`GET /api/brain/models`, `PUT /api/brain/model`), the
composer (`POST /api/utterance`) and pending cancellation
(`POST /api/pending/cancel`) stay open to a paired device (`accessDevice`):

- `GET /api/brain/models[?provider=<id>&refresh=1]` →
  `{"provider":"…","model":"…","providers":[{"id":"…","label":"…","default_model":"…","available":true|false,"reason":"…"?}],"models":["…"],"notes":{"<model>":"…"}?,"account_problem":{"provider":"…","kind":"…","status":401,"detail":"…","fix":"…","at":"…"}?,"error":"…"?,"notice":"…"?}`
  (`503` when the orchestrator is off). `notice` is one line to show with the
  picker: Google's free limit was reached, while the orchestrator is on Gemini and
  Google refused a call on its free tier's daily limit in the last 24 hours; a
  later answer from Gemini clears it.
- `PUT /api/brain/model {"provider":"…"?, "model":"…"}` switches the
  orchestrator's provider and/or model at runtime (`brain.SetModel`),
  persists `session.brain_provider` and `session.brain_model` in the
  state file, and returns `{"provider":"…","model":"…"}` (`400` on an
  invalid or unavailable provider/model, `503` when the orchestrator is
  off).
- `POST /api/utterance {"text":"…"}` (was `/api/inject/utterance`) feeds
  a user utterance through `HandleUtterance` (`400` when `text` is empty,
  `503` without a supervisor) and returns `{"ok":true}`.
- `POST /api/pending/cancel {"id":"…"}` cancels the open pending question
  matching `id` (`pending.cancelled {reason:"manual"}`, `200 {"ok":true}`,
  `409 {"error":"no matching pending action"}` when `id` does not match,
  `503` without a supervisor).

`internal/web/routes_test.go` walks the route table: every route has
exactly one of public, device, loopback or setup.

### Idempotency keys

Any `POST` a paired device makes may carry `Idempotency-Key: <key>`
(1–128 visible ASCII characters; anything else is `400`). The daemon
keeps the reply for 10 minutes per device, route and key. A repeat with
the same key gets the same status and body, with
`Idempotent-Replayed: true`, and the action does not run again
(`web.idempotent_replay {path, status}`); a repeat that arrives while the
first is still running waits for it. Another key, another device or
another route runs as usual, and so does a request with no key.
`GET /api/hello` says `"idempotency_keys": true`; the app retries a
non-idempotent action only on a daemon that says so.

The app sends a fresh key with every action that is not idempotent on
its own (a typed line, `POST /api/agents`, agent input, the Spaces
actions) and reuses it only to retry after a timeout or a lost
connection, so a retry never starts a second agent or types a line
twice. Memory is bounded: at most 256 replies per device and 1024 in
all, the oldest finished one going first, and a reply over 64 KiB is not
kept (a later repeat runs again, and one that was waiting for it gets `409`). The replies live in memory only; a
restart forgets them.

## Pairing

The setup page (`/setup`) and `sheepdog pair` show a QR code holding one
link ([0008-security.md](../design/0008-security.md#41-the-qr)):

```
https://100.101.102.103:7777/voice#pair=1&d=<daemon id>&n=<name>&k=<pin>&e=<code>&u=100.101.102.103:7777&u=192.168.1.20:7777
```

- It opens `/voice` at the first address, so a phone camera or a laptop
  opens it in the browser, which pairs itself (*Browser pairing*). The
  app's scanner reads the same link and never opens the browser.
- Everything after `#` is a fragment, form-encoded: browsers never send
  it to a server. Parse the raw fragment (`%26` in a name is a literal
  `&`).
- `d`: the daemon id. `n`: the computer's name (`computer.name`). `k`: the
  TLS pin (*Transport*). `e`: the **enroll code**, 16 random bytes,
  base64url.
- `u` (one or more): `host:port` addresses, Tailscale first (100.64.0.0/10
  or a `tailscale*` interface), then real LAN addresses (RFC 1918 on a
  non-virtual interface, the default route's first), then
  [`web.advertise`](../../docs/config.md). With a loopback bind and no
  `web.advertise` there is no code.

**The enroll code works once and expires 10 minutes after it is made.**
Only this computer gets one (loopback only):

- `GET /api/pair` answers `{"link":"…","expires":"…","addresses":[{"url":"https://…","kind":"tailscale"|"lan"|"advertised"}]}`,
  with `opens` (the `host:port` a camera opens in the browser), `trusted` (that
  address has the Tailscale certificate, so no warning), `via` (what `?via=`
  can be on this computer) and `code_id` (names the code without being one),
  or `{"addresses":[],"error":"…"}` when there is no reachable address, with
  `"phone_access_off":true` when the daemon listens on loopback only
  (`POST /api/setup/phone {"enable":true}` turns phone access on and restarts it).
  Reading it again returns the same code until it expires or is used;
  `?new=1` makes a new one, which invalidates the old one.
  `?via=lan` or `?via=tailscale` opens the computer's address of that kind in the
  browser (the `*.ts.net` name when its certificate is on; else a
  `web.advertise` one of that kind), because a browser's key belongs to one
  address. The code and the `u` list stay the same, so the app reads any of
  them. A kind the computer lacks answers an `error` and no link.
- `GET /api/pair/qr.svg` is the current code as SVG (`?new=1` and `?via=` as above).
- `GET /api/pair/qr.json` is the current code as
  `{"size":n,"modules":["010…","…"]}` (`?new=1` and `?via=` as above). `modules` has
  `n` rows, each `n` characters: `1` is a dark module and `0` is light.
  The quiet zone is included, and these are the same modules the SVG
  draws. Rows of strings are smaller than a boolean matrix.
- `web.pair.code {expires}` is logged for each new code. No event, page
  state or log line carries a code.

**Enrolling.** `POST /api/devices/enroll` (public; the code is the
credential) `{"code":"…","public_key":"<base64url>","name":"iPhone","kind":"ios"|"ipados"|"browser"|"macos","hardware":true}`:

- `public_key` is the device's P-256 public key as the uncompressed point
  (65 bytes, `0x04‖X‖Y`); a DER SubjectPublicKeyInfo is accepted too.
- `200 {"device_id":"…","daemon_id":"…","name":"…"}`. The same key
  enrolled again (the app scanning a new code for a computer it knows)
  keeps its device id.
- `410 {"error":"This code was already used or has expired…","reason":"code_used"|"code_expired"}`,
  logged as `web.pair.code_refused {reason, remote}`. A code never shown
  is `code_used`.
- `400` for a bad key or kind. Logged as `web.device.enroll {device_id,
  kind, name, hardware, remote_kind}`.
- `kind: "macos"` (used by `Sheepdog.app`) accepts an empty `code` only from
  unproxied loopback with a loopback `Host` (`403 loopback_only` /
  `host_not_allowed` otherwise, `400` with a non-empty `code`), defaulting the
  name to `"Mac"`. Wrong-code guesses on loopback are rate-limited like remote
  callers (`429 rate_limited` on the 6th wrong guess in a minute). A removed
  Mac's key is refused with `403 {"reason":"device_revoked"}`
  ([0008-security.md](../design/0008-security.md#what-we-do-not-defend-against)).

**Local browser short code.** `POST /api/pair/browser-code` (`accessDevice`,
refusing ticketless loopback with `403 device_session_required`) issues a
5-minute, single-use 8-character short code (`{"code","expires","expires_in":300}`)
for `kind: "browser"` only, without disturbing active phone QR codes.
`Sheepdog.app` (**Pair browser…**) uses it after enrolling as `macos` so the
owner can pair a local browser on `/factory` to answer gated asks
([`factory/design.md`](factory/design.md) §7.1). Without `Sheepdog.app`,
`sheepdog pair --browser here` writes such a code to `<data_dir>/browser-code`
(mode 0600) and prints an `http://127.0.0.1:<port>/voice#pair=1&…` link with it
in a terminal; the daemon reads and removes the file at enrolment. Phone access
can stay off, and no HTTP answer holds the code.

After pairing, a phone that allows notifications registers with
`POST /api/push/register` (authenticated like the rest of `/api`). The
answer carries the phone's **notification content key**
(`{"ok":true,"content_key":"<base64, 32 bytes>","encryption":"aes-256-gcm"}`):
generated by the daemon for that phone at its first registration, the
same on every later one. The app keeps it for its notification service
extension, which decrypts the end-to-end encrypted notifications that
come through the push relay ([`push.md`](push.md), "End-to-end
encryption"). Its body may have `"silent": true` and `"when": "always" | "away"`:
what the daemon does with them is in [`push.md`](push.md).

### Browser pairing

`/voice` opened with a pairing fragment removes it from the address bar
(`history.replaceState`), then:

- on an iPhone or iPad offers **Use in this browser** and **Open in the
  Sheepdog app** (`sheepdog://pair#<the same fragment>`), with the TestFlight
  link; the code is used only by whichever enrolls;
- elsewhere, or after "Use in this browser", makes a non-extractable
  WebCrypto P-256 key, enrolls it (`kind: "browser"`, a name such as
  "Android · Chrome"), keeps it in IndexedDB keyed by daemon id, and signs
  in for the session cookie (`web/voice/pairing.js`).

A browser on a later visit that gets a `401` signs a new challenge with
its saved key; without one it asks the user to scan the pairing code.

## Auth

Every device holds its own P-256 key; there is no shared secret
([0008-security.md](../design/0008-security.md#5-device-authentication)).

- **This computer** (loopback, with a loopback `Host`) needs nothing: the
  local pages, the herdr hooks and the CLI. A ticket presented on
  loopback is still checked.
- **Public:** `GET /`, `/voice`, `/factory`, `/static` and their assets, `GET /api/hello`,
  `GET /api/auth/challenge`, `POST /api/auth/session` and
  `POST /api/devices/enroll`.
- **Loopback only:** the routes in *Loopback-only routes*.
- **Everything else** — `GET /ws`, `GET /events`, `GET /term` and every
  other `/api/*` route — needs a session ticket, before any upgrade: the
  app sends `Authorization: Bearer sds_<ticket>`, a browser the
  `sheepdog_session` cookie (`HttpOnly`, `Secure` over TLS,
  `SameSite=Strict`). No credential is ever put in a URL.

**Signing in.**

1. `GET /api/auth/challenge` → `{"nonce":"<base64url, 32 bytes>","daemon_id":"…","expires_in":60}`.
   The nonce works once, for 60 seconds.
2. The device signs, ECDSA P-256 with SHA-256, the UTF-8 text
   `sheepdog-auth-v1\n<daemon id>\n<pin>\n<device id>\n<nonce>\n<unix time>\nsession`.
   A browser signs an empty pin line. The signature may be ASN.1 DER
   (Security framework) or `r‖s` (WebCrypto), in any base64 alphabet.
3. `POST /api/auth/session {"device_id","nonce","time","signature","client":"app"|"browser"}`
   → `200 {"ticket":"…","expires_in":43200,"device":{"id","name"},"cert_expires":"2027-10-21T00:00:00Z","next_pin":"…"?}`;
   a browser also gets the cookie. `cert_expires` is when the served
   certificate expires. `next_pin` appears from 37 days before that, when
   the daemon has made its next key; 7 days before it the daemon serves
   that key, and the session then accepts a signature over the new pin
   only (or the empty browser pin). An app keeps both pins, accepts either
   in the TLS handshake and signs with the one the server's key matched
   ([security design §4.4](../design/0008-security.md#44-certificate-rotation)). Refused with `401 {"error":"unauthorized","reason":…}`:
   `bad_nonce`, `bad_time` (more than 5 minutes off), `bad_signature`,
   `unknown_device`, `device_revoked`. Logged as `web.device.session
   {device_id, remote_kind}` or `web.device.auth_failed {reason, remote,
   device_id}`.
4. Tickets live in memory for 12 hours; a restart forgets them all.

**Refusals.** A request without a usable ticket answers
`401 {"error":"unauthorized","reason":"no_session"|"session_expired"|"device_revoked"|"unknown_device"}`
(never the ticket in a log). On `no_session` or `session_expired` sign
again and retry once; on `device_revoked` or `unknown_device` the device
must scan a new code. A WebSocket upgrade or an SSE stream refused this
way never reaches the contract below it.

**Origin.** An upgrade, or a request that changes something, with an
`Origin` that is not the daemon's own is refused with
`403 {"error":"origin_not_allowed"}` (cross-site WebSocket hijacking,
request forgery). The app sends no `Origin`.

**Devices.**

- `GET /api/devices/self` is the caller's record; `DELETE /api/devices/self`
  unpairs it (the app's Remove), logged as `web.device.revoke {device_id, by: "self"}`.
- The setup page's list (loopback only; a change only from its own
  origin as JSON): `GET /api/devices` → `{"devices":[{"id","name","kind","public_key","hardware","created","last_seen","last_network"}],"paired":{"code_id","device_id","name"}}`,
  where `paired` is the pairing code used last and the device that used it (a
  device that scans again keeps its id);
  `PATCH /api/devices/{id} {"name"}`; `DELETE /api/devices/{id}`;
  `POST /api/devices/disconnect-all` → `{"ok":true,"count":n}` (the
  certificate stays); `POST /api/devices/reset-pairing` (also a new TLS
  key, certificate and pin; the daemon id stays). Logged as
  `web.device.revoke {device_id, by: "setup"}`,
  `web.device.disconnect_all {count}`, `web.device.reset_pairing {count}`.
- **Revoking** drops the device's tickets and closes its `/ws` and
  `/term` (close code **4003**, reason `device_revoked`) and its
  `/events` stream at once.

- The setup page itself, `/setup` and `/api/setup/*`, answers only a
  loopback client that names a loopback host (`127.0.0.1`, `::1`,
  `localhost`), and a request that changes something only from that
  origin as JSON; anything else gets `403` with "The setup page only
  opens on the computer sheepdog runs on…".
- When `web.files` is false, `files` is omitted from both feature lists and the four file routes return 403 with reason `files_off`; Changes remains available.
- `GET /api/hello` answers `{"name":"sheepdog","version":"…","voice_name":"…","auth":"device","ws":"/ws","audio":{"in_hz":16000,"out_hz":24000,"format":"pcm16le mono"},"voice_provider":"gemini"|"openai"|"off","voice_model":"…","protocol":1,"min_protocol":1,"features":["playback","speaking","silence","history","files","feedback"],"computer":{"id":"…","name":"Studio Mac"},"security":{"pin":"…","cert_expires":"…","tailscale_https":"…"?},"idempotency_keys":true,"shell":true|false}`. `features` lists the daemon's current optional contract features, matching `/ws` `bot-ready`; it lets clients expose available features before opening a voice session. The answer lets a
  client confirm it found a sheepdog daemon, this contract's audio format, the voice model behind it and the
  `/ws` protocol (*Protocol version and handshake*) before it ever opens
  `/ws`. `computer.id` is the daemon id (`<data_dir>/tls/daemon_id`, 16
  random bytes base64url, made once): the app keys a computer's
  settings, cache and pushes by it. `computer.name` is
  [`computer.name`](../../docs/config.md), else the system's computer name;
  the app may rename it locally.

## Voice provider

The voice behind `/ws` is Gemini Live (`gemini`) or GPT-Live
(`openai`), switchable at runtime. **The `/ws` contract does not change
with the provider**: 16 kHz PCM16 in, 24 kHz PCM16 out, the same
control messages; the daemon resamples for GPT-Live (which runs at
24 kHz both ways).

- `GET /api/voice/providers` (device-authenticated) →
  `{"provider":"gemini","model":"gemini-live-1","providers":[{"id":"gemini","label":"Gemini Live","model":"gemini-live-1","available":true,"default_model":"gemini-live-1","models":[{"id":"gemini-live-1","default":true},{"id":"gemini-3.8-live"}],"models_source":"builtin"},{"id":"openai","label":"GPT-Live","model":"gpt-live-1","available":false,"reason":"no OPENAI_API_KEY","billing":"per_minute","default_model":"gpt-live-1","models":[{"id":"gpt-live-1","default":true}],"models_source":"fixed"}]}`.
  `reason` appears only on an unavailable provider, `billing:"per_minute"`
  only on one billed by session time (GPT-Live, $0.05/min). With
  `--voice=off`: `{"provider":"off","model":"","providers":[]}`.
  Each provider's `model` is the model it runs: its remembered choice,
  else the configured one, else `default_model`. `models` is the list a
  PUT accepts: the default first, then `model`, then the rest; it always
  holds `model`. `models_source` is `builtin` (the built-in list: no
  fetch has worked yet), `live` (Google AI Studio's or OpenAI's own model
  list, fetched within 10 minutes, merged after the default, running and
  configured models and before the built-in ones), `stale` (the last
  fetched list; the refresh failed) or `fixed` (a list that cannot be
  fetched: Vertex AI, or an unavailable provider). `models_error` says why
  the last fetch failed (no key text); `models_fetched_at` is when the live
  list was fetched. The GET never waits on a provider's API: a list older
  than 10 minutes, or none yet, is fetched in the background (one fetch per
  provider at a time, at most 10 s) and a later GET shows it.
  `GET /api/voice/providers?refresh=1` waits for that fetch for at most 5 s,
  and also retries a failed one at once. The live list counts for the PUT:
  any model it named is accepted. **`models` is the capability signal:** a daemon without it
  ignores a `model` in the PUT (unknown fields are ignored), so a client
  sends `model` only when the GET carried `models`.
- `PUT /api/voice/provider {"provider":"openai","model":"gpt-live-1"}`
  switches (`model` optional: without it, the provider's remembered
  model): the current voice session closes, the new one starts (GPT-Live:
  in standby, opening on the next speech or push), the choice is kept in
  the state file (`session.voice_provider`, and with a `model`
  `session.voice_models` under the backend key `gemini`, `vertex` or
  `openai`; both win over the configuration on restart) and
  `voice.provider_changed {from, to, from_model, model, via}` is logged.
  A model change on the same provider switches the same way; the same
  provider and model is a no-op. **Before anything changes, the model the
  switch would run is checked for real** (`voice.Switcher.SpeakCheck`):
  one Live session with the voice's own config is opened, asked to say one
  sentence and closed at its first audio (at most 15 s, so a client waits
  longer than that for this PUT; on GPT-Live that is a short billed
  session). A no-op PUT is not checked. It answers with the GET shape;
  `400 {"error":"provider \"x\": …"}` for an unknown or unavailable
  provider (the reason is in the message) or a model not in that
  provider's `models`; `409` while the voice is connecting or switching;
  `502` when the model fails that check (`"… did not say a test sentence: …; pick
  another model"`) or the new session fails to start (the old one keeps
  running, nothing is kept); `503` with `--voice=off`.
- `GET /api/state`: `voice.setup_needed` means a voice is wanted but has no key; `voice.no_voice`
  (with `mode` `off`) that the person chose no voice for now in setup. Both are left out when false.
- `GET /api/state` has top-level `voice_provider` and `voice_model`, and
  `conversation_started_at`: when the current conversation began (the
  last "New conversation" reset, below, or daemon start), and `update`,
  the update notice (omitted when the daemon does not track updates):
  `{current, latest, available, how, url, restart_pending, restart_to,
  auto_restart, can_install, state, error}`. `available`: `latest` is a newer `v*` release than
  `current` (a test build counts as the release it is based on; never for `dev`); `how` is the upgrade command
  for the install method; `restart_pending`: the program on disk is not the
  one running ("update installed, restart to finish"), `restart_to` its
  version; `can_install`: `POST /api/update` can install it (not a source
  checkout); `state`: `installing` while that runs, `failed` with `error`
  when it did not finish. `POST /api/update` starts it: `202` with this
  object, `409 {"error": …}` when there is nothing to do. The voice never
  speaks it ([`update.md`](update.md#the-update-button-post-apiupdate)). `panel` is the herdr-app panel installed on
  this computer against the one built into the daemon (omitted when the
  daemon does not track it): `{installed, version, modified,
  update_available, auto_update, layout, layout_base}` (`layout`, when set:
  `newer` or `no_place`, see [`update.md`](update.md#the-panel-after-an-upgrade)); `version` is the sheepdog that installed
  it (empty without an install marker), `modified`: not exactly what setup
  wrote, so the daemon never replaces it ([`update.md`](update.md#the-panel-after-an-upgrade)).
- `GET /api/state`'s `voice` object reports `speaking`: true while the
  live voice session's `Speaking()` says the model's speech is reaching
  the user, and false when the voice is off or there is no session.
- `GET /api/state`'s `voice.client` is `{name, platform, since}` for the
  client holding `/ws`, taken from its accepted `client-ready` handshake
  (the `version` is not included). `since` is when that handshake was
  accepted. The field is omitted when no client holds `/ws`, or when a
  connected client has not supplied `client` in its handshake. It is
  cleared when that client disconnects and replaced when a new client's
  accepted handshake takes over `/ws`.
- **GPT-Live is billed per second of open session**, so the daemon opens
  one only while a client is attached (`/ws` connected) and unmuted and
  there is speech (a frame loud enough) or a push to say, and closes it
  after `voice.openai.idle_close_s` (default 45 s) without a transcript,
  a reply, a delegation or a push (`voice.session_open {reason}` /
  `voice.session_close {reason, dur_ms, billed_s}`;
  `web.client.stats` carries `voice_billed_seconds` and
  `voice_session_open`). The first words after a standby are buffered
  (about 0.5 s of pre-roll plus the ~0.6–0.9 s the session takes to
  open) and replayed, so nothing the user says is lost; a client
  needs no special handling beyond showing `standby` as "ready".
  Disconnecting, muting or letting the silence gate close all let the
  idle timer run.

Off-loopback connections and auth endpoints are rate-limited per source IP
(`internal/web/limits.go`): `maxRemoteConns = 32` concurrent non-loopback
connections, `challengesPerMinute = 30` (`GET /api/auth/challenge`),
`badSignaturesPerMinute = 10` (`POST /api/auth/session`) and
`badCodesPerMinute = 5` (`POST /api/devices/enroll`, loopback guesses
included). Too many bad signatures or codes block the address for 5 minutes
(`limitBlock`). A refusal is `429` with `Retry-After: 60` and
`{"error":"…","reason":"rate_limited"}`.

## Settings

`GET /api/settings` (device-authenticated; also the `settings` field of
`GET /api/state`) →
`{"chattiness":"normal","levels":["quiet","normal","chatty"],"languages":["zh-Hans","en"],"language_options":[{"code":"en","name":"English","native":"English","providers":["gemini","openai"]},{"code":"zh-Hans","name":"Chinese (Simplified)","native":"简体中文","providers":["gemini","openai"]},…]}`.

- `languages` is the user's language preference, most preferred
  first (`[]` when none is set). `language_options` is the catalog a
  client offers, in display order (English, 简体中文, 繁體中文, then
  alphabetical); `providers` lists the voice providers that support each
  entry (today every entry is supported by both;
  [`../design/0005-language-preference.md`](../design/0005-language-preference.md)).
- `keep_awake` (`true` or `false`, off by default) is the setting "Keep
  the computer awake while agents work"; it is left out by a daemon without
  real agents (mock herdr). `keeping_awake: true` is there while the daemon
  holds the computer awake, and `keep_awake_problem` says why this computer
  cannot do it.
- `PUT /api/settings` takes one or more of `chattiness`, `languages` and
  `keep_awake`; a field left out is
  unchanged (`{"chattiness":"quiet"}` keeps the languages,
  `{"languages":["zh-Hans","en"]}` keeps the level, `{"languages":[]}`
  clears the preference). Codes match case-insensitively and come back
  in catalog spelling, duplicates dropped. It answers with the GET shape;
  `400 {"error":…}` for an unknown level or language code, or
  `"keep_awake":true` on a computer that cannot do it (nothing is
  changed). The choice is kept in the state file (`session.chattiness`,
  `session.languages`, `session.keep_awake`) and logged as `supervisor.settings`.
- A changed language preference is information for the voice and the orchestrator: the
  orchestrator's state block gets it on its next call, the running voice
  session gets it at once as silent context (`supervisor.languages`,
  then a `voice.push`), and every new voice session has it as the last
  line of its system instruction (`voice.system_prompt` carries
  `language`). Nothing in the daemon picks a language for the models.

## History and resume

Added so a client that was away (a phone asleep, a browser tab
reloaded, the daemon restarted) can show the conversation it missed and
answer a question by tap. All three need a paired device under "Auth".

- **Event ids.** Every event-log line carries `id`: an integer, strictly
  increasing across day files and daemon restarts, close to the event's
  time in Unix microseconds (the log takes max(now, last + 1)). Lines
  written before ids existed get one derived the same way when read
  back.
- **`GET /events` resumes.** Every SSE frame is `id: <event id>`,
  `event: log`, `data: <the JSON line>`. A reconnecting `EventSource`
  sends `Last-Event-ID` itself; `?since=<id>` does the same by hand
  (the header wins). The daemon replays what came after that id from the
  log — across days and restarts — then streams live, with no
  duplicates. The replay is bounded to the newest 2 000 events after the
  id (a `: replay truncated …` comment says so). `?n=<count>` replays the
  last count events of the current run instead (what `/debug` does on a
  fresh load; a `?since=` below 10¹² is read as a count, as before).
- **`GET /events?kinds=<kind,...>`** keeps only events whose `type` has
  one of the comma-separated first dotted components as its kind:
  `herdr.state` is `herdr`, `pending.created` is `pending`, and
  `supervisor.relay` is `supervisor`. The current kinds are `agent`,
  `brain`, `card`, `cli`, `context`, `conversation`, `daemon`,
  `eventlog`, `events`, `factory`, `files`, `herdr`, `investigation`, `mcp`,
  `note`, `observe`, `panel`, `pending`, `promise`, `prompts`, `push`, `question`,
  `space`, `supervisor`, `turn`, `user`, `voice`, `web`, and `worker`.
  An unknown kind is a 400 with
  `{"error":"unknown event kind \"…\""}`. Without `kinds`, the existing
  `source`, `pane`, and `type` filters behave as before. `GET /api/events`
  accepts the same filters. The herdr-app panel (`mods/sheepdog`,
  a client of this section over loopback, never `/ws`) asks for the `kinds`
  it reads (`mods/sheepdog/model/events.js`)
  and `since=<newest conversation item id>`, sends `Last-Event-ID` on a
  reconnect, reads the stream over a raw socket (so it de-chunks the HTTP
  body) and takes the `: keepalive` comment as its liveness: no frame for
  40 s and it reconnects. An event tells it to ask `GET /api/state`
  and `GET /api/conversation` again; the one payload it reads is a
  `voice.tool_result` of `to_supervisor`, whose `options` are the suggested
  replies it offers (the conversation items do not carry them). Its overlays
  use daemon routes too (settings, pairing, agent details, the factory); the
  list is `mods/sheepdog/net/http.js`. It resets the conversation with
  `{"via":"app"}` after a confirmation, and sends an `Idempotency-Key` with
  the turn, answer, reset and voice POSTs. It reuses a typed line's key only
  when the send got no answer, because the daemon keeps a refusal under its
  key too.
- **`GET /api/conversation?limit=200&before=<id>`** answers
  `{"items": [...], "next_before": <id>|null}`: the conversation rebuilt
  from the log, newest last, at most `limit` items (default 200, at most
  1 000) older than `before` (omit it for the newest page); pass
  `next_before` as the next `before` to page back, until it is `null`.
  Each item is `{id, ts, kind, text, via?, agent?, urgency?, pending_id?,
  options?, answered?, answered_at?, answer?, resolution?, subkind?, reason?, version?,
  card_id?, card?}`
  with `kind`:
  - `shepherd` — what the user said (voice transcript fragments
    merged per turn, `via: "voice"`) or typed (`via: "typed"`);
  - `dog` — what the voice said (output transcript merged per turn, or the
    spoken reply with `--voice=off`);
  - `push` — a push the voice spoke (never a silent one), with `urgency`
    and the `agent` it is about;
  - `approval` — a worker's approval prompt: `text` its summary,
    `agent`, `pending_id`, `options` `[{index, label, keys, default}]`,
    `answered`, `answered_at`, `answer` and `via` (`tap`, `fast_path`,
    `brain`) once answered, `resolution` `open` | `confirmed` | `expired` |
    `cancelled` | `replaced`; once closed unanswered, `reason` says how:
    `expired`, `replaced`, or the cancel reason (`prompt_gone`,
    `agent_exited`, `pane_closed`, `closed`, `brain_interrupt`; absent on
    lines logged before the reason was);
  - `card` — a card the orchestrator showed (*Cards*): `text` its title,
    `card_id`, `agent`, and `card`;
  - `notice` — a divider, told apart by `subkind`: `start` (the daemon
    started; `version` is its version), `reset` (`text: "New
    conversation"`), `closed` (the voice session closed; `reason` the
    event's), `context_lost` (the voice dropped its resumption handle;
    `reason` the handle drop's), `fresh` (reconnected with a fresh session,
    earlier context lost) or `resumed` (reconnected, the conversation
    continues). A client that sees one it
    does not know reads `text`.

  `id` is the first event's id, so items sort and page with the SSE
  stream's ids.
- **New conversation.** `POST /api/conversation/reset {"via":"app"|
  "debug"|"voice_page"}` resets the orchestrator's transcript window (a fresh
  segment; the compaction summary is gone) and the voice model's own
  session (Gemini: a fresh reconnect with no resumption handle;
  GPT-Live: an open billed session closes now, no recap, and reopens
  later) — the roster, its ledger, open approval prompts, promises,
  notes, investigations and the event log itself are untouched
  (dev/reference/roles.md "New conversation"). It answers `{"ok":true,
  "reset_id":"<id>","at":"<RFC3339>"}`, logs `conversation.reset {via,
  reset_id, at}` (so the SSE stream and a reconnecting client's replay
  both carry it), and adds the `notice`/`reset` item above to
  `GET /api/conversation`. The same reset is reachable by a bare voice
  phrase ("start over", "new conversation", "start from scratch", "reset
  the conversation", "clear the conversation"): the voice asks "Start a
  new conversation? Say \"yes, start over\" to confirm.", and only the
  exact confirm phrase ("yes, start over" / "confirm reset"), from real
  user input, within 20 s, carries it out — a bare "yes" keeps its
  ordinary approval-prompt meaning, and the fresh session then says one
  short line ("Fresh start. What's next?").
- **Approve by tap.** `GET /api/state`'s `pending_action` (and the
  `pending.created` event) carries `agent`, `summary`, `question`,
  `command` and `options: [{index, label, keys, default, description?,
  recommended?, title?}]`. `label` is the option as the screen shows it;
  `summary` names a command by its first words and then ends in "…" (the whole one is
  `command`); `spoken_summary`, for the voice, does not show the cut.
  `description` is the text the prompt draws under it (Claude Code's
  AskUserQuestion), never part of `label`; `recommended` is true when the
  label ends in the agent's recommendation marker ("(Recommended)",
  "(推荐)"), and `title` is then the label without it. The three are
  optional additions. It is the
  question the voice is on. `questions` lists **every** open question
  in the same shape, oldest first: one per blocked agent whose prompt
  was read, `pending_action`'s among them, so each blocked agent gets
  its answer buttons. A question leaves the list when it is answered,
  its agent leaves blocked or closes, or its prompt is gone from the
  screen (checked on every reconcile tick; a different prompt replaces
  it quietly). Factory asks stand after the agents' questions. A client
  shows all of them, also of several daemons, in one order by
  `created_at`, oldest first: cards, "1 of 3" and the next one after an
  answer.
  `POST /api/pending/answer {"id": "<pending id>", "option": <index>}`
  answers any of them; for one the voice is not on, the daemon reads the
  agent's screen first and refuses (`409`) when the prompt changed, and
  the voice stays on its own question. The answer: the tap is recorded as a user input and passes the same
  rail as a spoken answer (dev/reference/roles.md "The one rail"), the option's
  keys go to the worker, and the answer is `{"ok": true, "spoken":
  "Told auth Yes."}`; the voice is told silently ("The user tapped
  Yes on auth's question"). Open gated factory asks also appear in
  `questions` with `id: "fask-<ask_id>"` (`pane_id: "factory:<project>"`),
  and answering one through `POST /api/pending/answer` requires a paired
  device session (`403 proof_required` on ticketless loopback) and mints an
  in-process `AnswerProof` ([`factory/design.md`](factory/design.md)
  §7.1); factory ask pushes carry no quick-reply options (O32, [`push.md`](push.md)).
  A question that is no longer open (answered,
  replaced, or expired and gone from the screen) is `409
  {"error":"that question is no longer open"}`; an option the question
  does not have is `400`.
- **Several answers.** An open question that takes several (Claude Code's
  AskUserQuestion) is in neither list above, so that a client that does not
  know it shows the agent as one to answer in its terminal. It is in
  `tick_questions`, in the same shape, with `button` (the screen's word for
  going on, "Next" or "Submit") and `ticked: true` on the options whose box has
  a tick now; `default` is where the cursor is and means nothing else. Its
  `pending.created` event has `options: []` and `button`. Answer it with
  `POST /api/pending/answer {"id": …, "options": [1, 2]}`: all the options that
  are to be ticked, at least one. The daemon reads the screen, presses the digit
  of each box that differs, moves to the last row and presses enter there,
  looking at the screen after every key. When a key does not do what it should,
  it stops with `502`: `error` says to answer in the terminal, and the question
  stays open with what is ticked by then. `option` for such a question, or
  `options` for another, is `400`.
- **Own words.** A question of Claude Code that the user can answer in their own
  words has `own_words` (also in `pending.created`): `"answer"`, typed on its row
  "Type something", or `"decline"`, a permission question with a plain No. It is
  absent on every other question: another agent's, a factory coordinator's, one with
  several answers, and `"answer"` where the backend cannot type without Enter
  (herdr-core). A client shows no field for a value it does not know. Answer with
  `POST /api/pending/answer {"id": …, "text": "…"}`, without `option`; only this route
  takes words, no tool of the voice, the orchestrator or an assistant does.
  - `answer` (`internal/supervisor/ownwords.go`): the words become one line, at most
    800 characters. The daemon reads the screen, moves the cursor down to the row, and
    types only once the line of keys says that the row takes text (`ctrl+g to edit`)
    and nothing stands in it. It presses enter only when the row shows exactly the
    words, and then looks that the question has gone.
  - `decline`: the option No is pressed like any tap, and the words are a
    [held message](#held-message), which the turn that the No ends does not keep from
    going. Words that start with `!` or are a slash command are refused, and so is a
    `decline` while another message is held.

  `502` with a sentence in `error` means that it stopped: nothing more was typed, the
  question stays open and the client keeps the words. `409` is a question that is no
  longer open: both apps then put the words in the agent's message field.
- **The chosen answer.** An agent's `last_block` is `{question, seen_at,
  answered, answer?, via?}`: when sheepdog sent the answer, `answer` is
  the option's label and `via` is `voice` or `tap`; both are absent when
  the agent left the question some other way (answered at the computer,
  cancelled). `unread: true` means that the agent waits at a screen that gave
  Sheepdog no question to show; it goes away when the agent goes on. Each
  agent also carries `title`, its own session title
  (Claude Code's, Codex's thread name) when it has one.
- **Another computer.** An agent on a computer added to herdr carries
  `computer`, its name; the spoken name ends in it too. `unreachable: true`
  means that herdr has no connection to it now: the row is the last one known,
  and input is refused with `502` and a sentence naming the computer. Both are
  absent otherwise.
- **An agent exit.** When an agent exits back to its shell, it leaves
  `GET /api/state`'s `agents` (and `/api/agents`) on the next watcher
  transition; the terminal remains a shell and still appears in its
  space's `shells`. If a later agent starts in that same terminal, it gets
  a fresh state-table row and kind.

## The edit

Feature `pending-edit`. The change that a question of an agent is about. Each
item of `questions`, and `pending_action`, has an `edit` when its question is
about one:

```text
"edit": {"state": "shown", "hash": "b3…", "added": 80, "deleted": 27,
  "files": [{"path": "src/webhook.ts", "status": "modified", "state": "shown",
             "masked": false, "added": 41, "deleted": 23},
            {"path": ".env", "status": "modified", "state": "sensitive",
             "masked": false, "added": 1, "deleted": 0}],
  "head": "@@ -12,4 +12,13 @@\n-export …", "head_lines": 13, "whole": false,
  "source": "transcript"}
```

- `state` is `reading` (1 s at most, when the question comes), `shown`, `partly`
  (a file is not shown, something is masked, or a changed line or the path has a
  character that cannot be seen or turns text round: it is drawn by its number, as
  `<U+202E>`) or `unknown`.
- `hash` names the change: an HMAC with a secret of the daemon over the waiting
  call, its input unmasked. It is absent for `reading` and `unknown`.
- A file's `state` is `shown`, `sensitive` (it may hold secrets) or `binary`;
  `status` is as in [Changes](#changes).
- `head` is there for one file with state `shown`: its first 24 lines at most, whole
  lines, 4 KB, as a unified diff. `head_lines` counts the changed lines in it,
  `whole` says that it is all of the change. `source` is `transcript` or
  `screen`, for the log.

**`GET /api/pending/{id}/edit`** → `{"hash", "files": [{"path", "status",
"state", "masked", "added", "deleted", "diff", "truncated"}]}`, with a `diff`
only for a file that is `shown`. `404` when the question is gone. Device access,
as for [Changes](#changes).

**`POST /api/pending/answer`** takes `"edit_hash": "b3…"`, the change that was
shown, or `"edit_seen": "unknown"`; a client that knows the feature always sends
one of them for an edit. `409 {"error": "The change is not the one you saw.",
"reason": "edit_changed"}` when the call is another one, cannot be read at that
moment, or is known although `unknown` was sent; `409` with reason
`edit_reading` while it is read. Neither sends a key. Without both fields the id
decides: another known change is another question, with an id of its own.

**Another change is another question.** Two edits of one file are asked for in the
same words. A change that took the place of a known one, and one that the agent
wrote after the question was seen, gets a new id, a `pending.created` of its own
and a notification in the place of the old one; the old id answers nothing. So
does a change that was known and cannot be told any more (its text left the file,
or the calls that wait do not fit the screen): it may be another one, and is
`unknown`. The first change that is read while the state is `reading` keeps the id.
Of two that are both `unknown` the second has an id of its own as soon as a call that
the first one may be waits no more; where no calls are known (agy, Codex) it keeps the
id, as any question in the same words does.

**Where it comes from.** Claude Code's own record (`transcript`): the one waiting
`Edit` or `Write` that alone fits the lines on its screen; none or several is
`unknown`. Its box on the screen (`screen`), from rule to rule, where there is no
record to read, as for an agent on another computer. The edits of agy and Codex
are `unknown`. The file has to lie in the agent's folder;
one of Claude Code's own worktrees (`.claude/worktrees/<name>`) counts as such.

**`reading` and `partly`** are approved by a tap only: no words count, and the
notification has no buttons. `unknown` hides nothing that the daemon knows of, and is
answered as any question: by a tap, by words and by the notification's buttons. What a
button or a yes was for still has to be the change that waits (above).

The event log has counts, state and source, never lines or paths; `pending.created`
has `"edit": {"state", "added", "deleted", "files", "source"}`, with `files` as a
number, and `pending.edit` says that an edit was read. A client takes the change
itself from `/api/state`. `state.json` keeps the name of the change, or of the
calls that one which cannot be shown may be, not the change:
after a restart it is read again, and the question keeps its id only when the same
change is found. The secret is in `edit.key` in the data folder.

## Agent window: screen and input

Not part of `/ws`: three device-authenticated JSON routes let the app show an
agent's terminal window, report it and operate it. All serve ordinary tracked agents
and the factory's current coordinator, even without a row in
`GET /api/agents`. Worker and reviewer pane IDs are refused with
`404 {"error":"no such agent"}`. A pane id with `:` or `%` is path-escaped
as usual. A terminal on a machine added with `hc machine add` has a pane id
with `~` between the machine and the terminal (`devbox~t4`); its processes
run on that machine, not on the daemon's.

For an agent that runs in a phone shell, all of these need
[`web.shell`](../../docs/config.md) on as well: off, they
answer `403 {"error":"the shell is off on this computer"}`. From a daemon start
until herdr's panes have been read once, with the switch off, they answer that
for every pane ([term-contract.md](term-contract.md), *The gate*).

- **`GET /api/agents/{pane_id}/screen?lines=N&hash=H`** — the agent's
  current screen: the same herdr read the orchestrator's `read_screen` uses
  (`pane.read`, source `recent-unwrapped`, ANSI stripped; no model is
  involved). `lines` defaults to 120 and is capped at 500. The answer is

  ```jsonc
  {"pane_id": "w1:p2", "alias": "auth", "spoken": "Auth fix", "kind": "codex",
   "state": "working", "state_since": "…", "text": "…", "lines": 120,
   "truncated": true, "hash": "9f2c0e1a44b7d310", "unchanged": false}
  ```

  `hash` is a fingerprint of `state` and `text`. A client that polls
  passes the last `hash` back as `?hash=`; when nothing changed the
  answer is `{"pane_id", "alias", "spoken", "kind", "state", "state_since",
  "lines", "hash", "unchanged": true}` without `text`, so an idle window
  costs a few bytes. A client whose daemon lists the `screen` feature
  streams the window over `/ws` instead (*Agent window over /ws*); this
  route is for one-off reads, where polling
  every 1–2 s is the intended use. A read herdr refuses is `502`. Reading a window does not
  make the agent the conversation's subject: looking is not talking.
- **`GET /api/agents/{pane_id}/misread`** — `{"text": "…"}`, Markdown for a
  person to paste into an issue when Sheepdog read this screen wrong: the
  versions, the agent's kind and state, the terminal's size, what the prompt
  reader makes of the screen now (question, command, options and their keys)
  and the screen itself (the same read, as many lines as the prompt reader
  gets). `redact.Screen` masks what looks like a secret or an address, also
  when it wraps over two rows; it hides too much rather than too little and
  can still miss some, as the page says. Who may read `/screen` may read this.
  `Cache-Control: no-store`, and nothing of it is logged or kept.
- **`GET /api/agents/{pane_id}/message`** — what the agent wrote last,
  whole: `{"text": "…", "cut": true}`, Markdown, read from the agent's own
  session record at that moment (Claude Code, Codex, agy, Grok Build). Its
  paths stay; what looks like a secret is masked. `cut` is absent unless the
  text is not all of it: it is over 256 Ki characters, or the agent's own
  record holds only a part. While the agent works this can be a sentence
  between two steps. No model gets this text: the orchestrator reads the
  journal's copy in `/api/state`, scrubbed and at most 600 characters.
  When there is nothing to show, `404 {"error", "reason"}`: `error` is a
  sentence to show as it is, `reason` one of `no_agent`, `remote` (the
  agent is on another computer), `not_reported`, `unsupported_kind`,
  `not_found`, `unreadable`, `empty`; a client then keeps the journal's
  copy and offers the terminal. Who may read `/screen` may read this.
  `Cache-Control: no-store`, and nothing of it is logged or kept.
- **`GET /api/agents/{pane_id}/chat`** and **`/chat/image?ref=`** — the
  conversation itself (feature `chat`): *Agent window: the chat*.
- **`POST /api/agents/{pane_id}/input`** — the user operating the window
  himself. Exactly one of:
  - `{"text": "…", "submit": true}` — a prompt, sent as one submission
    (`agent.prompt`, text + Enter; `submit` defaults to true, `false` is
    `400`). Text is trimmed, non-empty, at most 64 KB (a pasted log or
    file reaches the agent whole). The agent's `current_task`, and the
    orchestrator's note below, get its first 600 bytes. An agent waiting at an approval or
    question prompt refuses a prompt: `409` with the reason, also when only
    its screen shows the prompt, or herdr does not know the agent's state and
    the screen shows no input line.

    With `"first_seen"`, the agent's own from `/api/state` (to the
    millisecond), the prompt is for that agent only: pane ids are used again.
    Is another one in the pane by now, also one that came while the daemon read
    the screen, nothing is typed: `409`. A client sends it with words that
    waited; an older daemon does not look at it. A `5xx` does not say that
    nothing was typed.
  - `{"keys": ["enter"]}` — up to 8 keys from the allow-list `enter`,
    `esc`, `ctrl+c`, `1`…`9`, `up`, `down`, `tab` (anything else is
    `400`), sent as one `pane.send_keys`.

  The answer is `{"ok": true, "kind": "prompt"|"keys"|"answer", "spoken":
  "…"}`. The authority is the user's own tap, so this does not pass the
  orchestrator's approval rail (dev/reference/roles.md "The one rail"); instead every
  input is logged as `web.agent_input {kind, len}` (a prompt's length,
  never its text) or `{kind, keys}`. For regular agents the orchestrator gets
  a transcript line ("the user typed a prompt in Auth fix's window: …", "the
  User pressed esc in Auth fix's window"). When
  the keys select one option of the open approval question for that
  agent (the option's own keys or the digit it is listed under), they answer
  it through the tap path (`POST /api/pending/answer`'s
  code): `kind` is `answer`, the pending action is confirmed and cleared
  (`pending.confirmed {via: "tap"}`), and the voice and orchestrator hear it the
  way they hear a tap. `enter` (and every other key) goes to the pane
  as it is: the user may have moved the cursor with `up`/`down`, so the
  recorded default is not necessarily what it selects; the transition
  off `blocked` closes the question. A herdr send that fails is `502`.

  Coordinator input goes straight to the terminal without creating a roster
  row, a transcript line, an owner wake, or an answer proof. A blocked
  coordinator refuses text with `409` and still takes keys for its terminal
  dialog. The screen and input routes also handle a tracked blocked
  coordinator while the engine catches up.

## Held message

Feature `held-message`: what the user writes while an agent works can wait in the
daemon until the agent is done ("Send when done"). Nothing is typed before that, so it
works for every agent, and no agent's own queue is read. Only these routes hold one:
no tool of the voice, the orchestrator or an assistant does. A client without the
feature in the list does not offer it.

| Route | Body | Does |
|---|---|---|
| `POST /api/agents/{pane_id}/held` | `{"text"}` | holds it; with one held already, adds it after a blank line (64 KB in all) |
| `POST /api/agents/{pane_id}/held/take` | `{"id"}` | drops it and answers its words, `{"ok": true, "text"}`: Edit and Delete |
| `POST /api/agents/{pane_id}/held/send` | `{"id"}` | sends it now, whatever the agent does; answers as `/input` does |

An agent of `/api/state` then has `"held_message": {"id", "text", "line"}`. `line` says
when it goes or why it does not, as a sentence to show as it is. `id` is another one each
time words are added, so that nobody sends or drops words that they did not see: an older
one is `409`. So is a message that went, was taken or is on its way, and holding more
beside one that no longer goes by itself. `404` is an agent that is not tracked (a
factory coordinator, a view-only session); `403` and no `held_message` is a phone shell
whose switch is off.

**When it goes** (`internal/supervisor/heldmessage.go`). The state is `done` or `idle`
and has been for `debounce_ms`, no question of the agent is open, and no prompt went to it
in that time. Then it takes the way of `/input`, with its checks: a menu on the screen or
unsent words in the terminal type nothing, and it is tried again after
`snapshot_interval_s`.

**Once.** It is marked as on its way in `state.json` before a word is typed. Of two who send
it, one gets it and the other `409`. When no answer says whether it arrived, or the daemon
ended meanwhile, it is not sent again by itself.

**Not by itself any more** (`line` says which): the user stopped the agent, its turn ended on
an error, it began another conversation, 12 hours passed, the send was unsure, or the
daemon was started again. It leaves with its agent: closed, released, or another kind in
the pane.

Each step logs `agent.held {what, len}` (`held`, `taken`, `sending`, `sent`, `kept`), never the
text; clients read `/api/state` again. The prompt it becomes is logged by the herdr
backend like every prompt.

## Agent window: the chat

Feature `chat`: an agent's own session record (Claude Code, Codex, agy, Grok
Build) as the conversation a person reads ("View as chat"). Read only: words,
keys, answers and files go through the routes the terminal's window uses. A
client offers the chat only when the feature is listed. It is then the default,
and the terminal takes its place where this route has none to give.

**`GET /api/agents/{pane_id}/chat`**

| Query | Answer |
|---|---|
| none | the newest page, about 40 items |
| `rev=R&from=L` | what is new: `unchanged`, or every item from line `L` on |
| `rev=R&before=L` | the page before line `L` |

```
{
  "rev": "a1b2c3.18233",
  "more": true,
  "context_used": 62,
  "items": [
    {"id": "17020.0", "line": 17020, "kind": "user", "at": "2026-12-26T09:00:00Z", "text": "Fix the total.",
     "images": [{"ref": "a1b2c3.17020.0", "name": "total.png"}]},
    {"id": "18233.0", "line": 18233, "kind": "tool",
     "tool": {"name": "Bash", "what": "run", "title": "go test ./...", "output": "ok", "state": "done"}}
  ]
}
```

- `rev` is opaque: send back the last one. `unchanged` comes with no items.
  `reset` means that the client must drop every item it holds and take these,
  the newest page: the record is another one now (a new session, or Grok
  compacted), the user went back to before `from` (Codex, agy; Claude Code
  keeps in its record what was gone back over), or the client is hundreds of
  items behind. `more`: there are older items. `from`, in an answer to
  `from=L`: these items take the place of the client's from this line on, not
  from `L`, because `L` is more than 16 MiB back.
- `context_used`, optional, is how full the agent's context is, in percent, as
  Codex shows it itself (without the 12,000 tokens that are always in it). Only
  Codex has it: Claude Code's record does not have the size of the window. In an
  answer to `from` its absence says nothing new, and the client keeps the last one;
  the newest page or a `reset` without it means that it is not known. A page
  before a line never has it.
- Items are oldest first. `id` is unique and stays; `line` grows downwards,
  and several items can share one. `kind` is `user`, `assistant` (its `text`
  is Markdown), `thinking`, `tool` or `notice` (interrupted, compacted, an
  error, what a command printed). `at` is absent where the record has no time
  (Grok). `cut` says that `text` is not all of it: at most 256 Ki characters,
  8,000 for a thought.
- `tool.what` is `run`, `read`, `edit`, `search`, `web`, `agent`, `ask` or
  `other`; `title` one line, maybe empty; `input` (a whole command, a diff with
  `-` and `+` lines) and `output` plain text of at most 4,000 characters each;
  `state` `running`, `done` or `failed`. Grok before 2.0 does not record that a tool
  failed.
- `images` are pictures the record holds, and picture files whose path the
  words name (absolute, `~/`, `file://`, or relative to the agent's folder in a
  Markdown picture or link, or in backticks), if they are there now. `text`
  keeps the path.

For news a client sends as `from` the line of the oldest of its last 150 items
that is a tool still `running`, else of its last item; it then replaces its
items from that line on, or from the answer's `from`. It asks every 1.5 s while the agent works or a sent
message is not there yet, else every 4 s, and not at all while the chat is
hidden. An unchanged record costs the daemon a look at the file, and every five
seconds one at the agent's processes, so that another session opened in the same
window is noticed.

Find in a chat has no route of its own: a client reads page after page with `before=` and the last
`rev`, and looks itself. Because it lets go of its oldest items, it keeps the lines of what it found
and where pages begin, and asks with `before=` once more to show one. A `reset` in such an answer
makes all of those lines worthless.

Errors are those of `/message`, without `empty`: a record that holds nothing yet
is `200` with no items. A `from` or `before` that is no number is `400`.

**`GET /api/agents/{pane_id}/chat/image?ref=`** answers the bytes of a PNG,
JPEG, GIF or WebP of at most 16 MiB. A client names a picture only by a `ref`
from the chat, never by a path. The bytes must be a picture's, whatever the name
says. A file under a name that *Files* hides stays hidden, except in the folders
where the agents' own programs keep pictures (`.claude`, `.codex`, `Library`), and so does
Sheepdog's data folder but for the files the user sent. Errors are `{"error",
"reason"}`, `error` a sentence to show: those of `/chat`, `404 gone`, `403 files_off` (`web.files`
is false; pictures inside the record still show) or `sensitive`, `413
too_large`, `415 not_image`.

What looks like a secret is masked in all text; a picture is as it is. Who may read `/screen` may read this, on a paired
device; a phone shell's pane also needs `web.shell` (`403`). `Cache-Control:
no-store`, and nothing of it is logged, kept or given to a model.

## Search in the chats

Feature `search`: which agents' chats have some words. Without the feature a
client offers only what it can do itself, the search by name.

**`POST /api/agents/search`** with `{"q": "refund bug"}`, 2 to 200 characters
(else `400`). It is a POST only to keep the words out of the address and so out
of a proxy's log; it changes nothing.

```
{
  "hits": [{"pane_id": "w1:p2", "text": "…at login, then the refund bug came back"}],
  "partial": true
}
```

- A chat has the words when they stand together in one message of the user or the
  agent (`user` and `assistant` items), whatever the case; any white space counts
  as one space. `text` is a line of the newest such message: 20 characters before
  the words, 100 after, with `…` where it was cut.
- It searches the agents and sessions of `/api/state` that a client may read the
  chat of now, by the rules and with the masking of `/chat`: one that `/chat`
  refuses is never a hit, and a masked secret is not found. A client leaves out
  hits of agents that its list does not show.
- Bounds: the last 8 MiB of each record, one after the other, 4 seconds in all.
  `partial` says that a record without a hit was longer than that, or that the
  time ran out.
- A device has one search at a time. A newer one ends the older, which answers
  `409`, reason `superseded`. A client that hangs up ends its own.
- `Cache-Control: no-store`. Neither the words nor what is found is logged, kept
  or given to a model.

## Slash commands

Feature `slash-commands`: what a client offers while the words in an agent's
field begin with `/`. It is a help to type and no rule: any other command is
sent as before, with `POST /api/agents/{pane_id}/input`. Without the feature a
client shows nothing.

**`GET /api/agents/{pane_id}/commands`**

```
{
  "commands": [
    {"name": "/model", "about": "Switch the model, for new sessions too", "args": ["opus", "sonnet"], "menu": "Model"},
    {"name": "/web:deploy", "about": "Ship the shop to staging"}
  ]
}
```

- `args` are words to offer after the name and a space: for `/model` the
  `models` of the kind in `GET /api/spaces`. A client filters by what is typed,
  puts the choice in the field and sends nothing by itself. For `/effort` of
  Claude Code they are its effort levels and `auto`.
- `menu` marks a command whose words a client may also offer in the open
  agent's menu, under that title. A pick sends `<name> <word>` with
  `POST /api/agents/{pane_id}/input`, as typed words, so it is refused at a
  question. Only Claude Code's `/model` and `/effort` have it: they take the
  word on the command itself. A daemon without it offers nothing in the menu.
- First a short fixed list for Claude Code and Codex, from their documentation
  (`builtinCommands`). A command that ends or wipes the conversation is not in it.
  Another kind of agent has an empty list.
- Then, for Claude Code, the user's own: `skills/<name>/SKILL.md` and
  `commands/**.md` in Claude Code's folder (`~/.claude`) and in `.claude` of the
  agent's folder, not of the folders above it. One of the user's takes the place of
  a fixed one with its name. Only the name and the `description` go out, secrets
  masked, 120 characters at most; a skill with `user-invocable: false` is left out.
- Bounds and rails: 500 folder entries looked at, 100 commands, 4 KiB read of each file; no
  symbolic link inside those folders is followed; names that *Files* hides are left out, and
  so is the project of an agent whose folder *Files* refuses. A folder macOS has not
  allowed yet is skipped. With `web.files` false, or for an agent on another
  computer reached through herdr, only the fixed list.
- Who may read `/chat` may read this, but a view-only session answers `403
  view_only`: it takes no words. An unknown agent is `404 no_agent`.
  `Cache-Control: no-store`, and nothing of it is logged, kept or given to a model.

## Sessions in one terminal

`claude remote-control` runs several Claude Code sessions below one terminal.
Each is an entry of its own in `agents` of `GET /api/state`, after the agents,
to look at only ([0025](../design/0025-sessions-in-one-terminal.md) has the
rule that finds them). No feature names this: without the fields there is no
such session.

| Field | On | Meaning |
|---|---|---|
| `view_only` | a session | `true`: offer nothing that writes to it, and no terminal |
| `terminal` | a session | the `pane_id` of the agent whose terminal carries it |
| `sessions` | that agent | how many it carries. A client leaves this agent out of its lists, unless its group is `needs_you`, and opens it from a session. Its chat and last message answer `404`, reason `carries_sessions` |

A session's `pane_id` is `<pane id>.<session id>`: take it as it is, path-escaped
as usual. `state` is `working`, `idle` or `unknown`. Its `attention` never
has an unread turn or a pin. With `unknown` its `group` is `running`, which no agent
has (it runs, and more is not known), or `needs_you`: it asks the user something
where it was started. There is no question for it and no way to answer; a
client says where to answer. `attention_counts` counts the sessions, and
the agent that carries them only while it needs the user. `chat`, `chat/image`, `message`, `changes`, `files` and the
routes below the last two serve it like an agent. Every other
`/api/agents/{pane_id}/…` route answers `403 {"error": "…", "reason":
"view_only"}`, and `/term` and `screen-subscribe` refuse it as a pane that is not
tracked. In a phone shell its `chat`, `chat/image` and `message` answer `403`
while the shell is off, as an agent's do; `changes` and `files` stay. After it has ended, or after `/clear`, which gives it
another id and so another entry, all of them answer as for an unknown agent.

`GET /api/agents`, the voice, notifications and the factory do not know these
sessions. While a client listens to `/events` the daemon looks at them every 5
seconds, `GET /api/state` answers with the last look (one more than 30 seconds
old is not used: it waits for a new one, at most a second), and the daemon logs `agent.attention` with `via: "session"` for each that
began, ended (`group: "not_running"`) or changed its state or name.

## Agent actions

Feature `agent-actions`. Device-authenticated JSON routes for what the
user does with a tap in the app: start, rename, stop or close an agent.
The tap is the user's own, so these do not pass the words rail that
guards the orchestrator's writes ([roles.md](roles.md#the-users-own-actions));
the rails that are not about who asked stay in the supervisor. Errors are
`{"error": "…"}` in plain words: `400` a bad name, kind or branch, `403` a
rail (outside the project roots, the runaway cap, the daemon's own pane,
or a factory pane for rename, interrupt or close),
`404` an agent the daemon does not track, `502` herdr failed or cannot
do it here. Every call is logged as `web.agent_action {action, …}` with
metadata only (a first prompt's length, never its text), and the
orchestrator gets one transcript line ("the user closed Auth fix from the
phone").

| Route | Body | Answer |
|---|---|---|
| `POST /api/agents` | `{"kind", "space"}` or `{"kind", "dir", "worktree"?: {"branch"}}`, plus `"text"?`, `"name"?`, `"model"?`, `"effort"?` | `{"ok": true, "pane_id", "spoken", "blocked"}` once the agent is ready |
| `POST /api/agents/{pane_id}/rename` | `{"name"}` | `{"ok": true, "spoken"}` |
| `POST /api/agents/{pane_id}/interrupt` | | `{"ok": true, "spoken"}` |
| `POST /api/agents/{pane_id}/close` | | `{"ok": true, "spoken"}` |

- **New agent.** `kind` is one of the `kinds` of `GET /api/spaces`
  ([Spaces](#spaces)). `model` (feature `agent-model`) is the model the
  agent starts with, the CLI's model flag: a letter or digit, then up to 63
  letters, digits and `. _ : / -`, as by voice (`400` otherwise); without it
  the CLI picks its default. `effort` is one of the kind's `efforts` in
  `GET /api/spaces` (`400` otherwise): Claude Code gets `--effort <level>`,
  Codex `-c model_reasoning_effort=<level>`. Without it nothing is added. The
  voice, the orchestrator and reopening an agent do not set it. With `space` (a space's `id`) the agent joins that
  space: its pane is split from the space's first pane, in the space's
  folder. With `dir` a folder's name or full path is resolved as for the
  orchestrator (inside a project root, or an open space's own folder, a
  trailing slash or symlink aside): when a space already works there the
  agent joins it, exactly as with `space` (`supervisor.spawn` has
  `joined: true`), and only a folder with no space opens a new one.
  With `worktree` (a branch name: letters, digits and `. _ / -`), herdr's
  `worktree.create` makes the branch's worktree in that repository and
  a new space opens there, even when a space works in the folder. A folder that
  is itself a linked worktree is refused (`400`): herdr makes worktrees only from
  the main one, which the error names. herdr's `agent.start` starts the agent in
  the new shell, and the answer comes once herdr reports it ready (up to
  about a minute): `spoken` is "Claude is ready in bench.", or, with
  `blocked: true`, the agent started at a question (its first-run trust
  question), which is now an open question. `text`, at most 64 KB, is
  sent once the agent sits idle at its prompt. `name` (at most 60
  characters) becomes the agent's herdr name once the launch is done, as
  a rename would. Counts toward the cap of
  3 new agents per 10 minutes. A start that fails once its pane is open
  is `502` `{"error", "pane_id", "reason"}`: the pane is left at its
  shell prompt, so the app can offer to open it.
- **Reasons.** An error the app has its own screen for carries
  `reason`: `not_installed` (`400`, the kind is not installed here),
  `not_git` (`400`, a worktree for a folder outside git),
  `branch_exists` (`400`, the branch is already checked out in a
  worktree of the repository: open that worktree instead; an existing
  branch checked out nowhere is fine), `timeout` (`502`, herdr never saw the agent running) and
  `start_failed` (`502`, herdr refused `agent.start`).
- **Rename** takes 1 to 60 characters, as the orchestrator's rename does
  (herdr gets its own spelling when it allows one).
- **Interrupt** stops the current turn the way the orchestrator's
  `interrupt` does: Ctrl-C, then a check, and a second one if the turn
  still runs; it drops the agent's open question.
- **Close** ends the agent's pane (`pane.close`). The app confirms it with
  the agent's name first. The pane sheepdog itself runs in is refused.

### Open again

Feature `agent-reopen`. `GET /api/state` lists the agents that ended, or whose
window was closed, and that can be opened again with their conversation, newest
first (the key is absent when there are none):

```
"ended_agents": [{"id": "0199aaaa-1111-4222-8333-000000000001", "kind": "claude",
  "name": "Login fix", "given": "login fix", "cwd": "/Users/u/code/shop", "ended_at": "2026-12-31T10:00:00Z"}]
```

`id` is the program's own session id, `given` the name the user gave the agent,
if any. The daemon lists an agent it saw end itself, of kind `claude` or
`codex`, whose session id (a UUID, nothing else) and folder it knows and whose
program kept a record: at most the last 20, for at most 14 days, in
`<data_dir>/ended_agents.json` (mode 0600). Agents of the factory, on another
computer and those whose session runs again are left out, and so is one that ran
in a phone shell while the shell is off (`phone_shell: true` while it is on).
`agent.ended {kind}` is logged when one is added.

`POST /api/agents/reopen {"id"}` starts the program in that folder with its own
option, `claude --resume <id>` ([its docs](https://code.claude.com/docs/en/sessions))
or `codex resume <id>` ([its source](https://github.com/openai/codex/blob/main/codex-rs/cli/src/main.rs),
`ResumeCommand`). It is New agent with that folder as `dir`: the same answer,
folder rule, cap and `reason`s, plus `folder_gone` (`400`) and `running` (`409`:
an agent in herdr has the session, a Claude Code outside herdr has it, or another
tap is opening it; a Codex outside herdr is not seen). An `id` that is not listed
is a `404`. The agent leaves the list once it runs; after a failed start it stays.
No voice tool, orchestrator tool or assistant can open one or gets the list.

### Earlier conversations

Feature `agent-earlier`. `GET /api/agents/earlier` (device-authenticated,
`Cache-Control: no-store`) lists the Claude Code and Codex conversations on this
computer that *Open again* does not have, the one written last first, at most 30:

```
{"earlier_agents": [{"id": "0199aaaa-1111-4222-8333-000000000002", "kind": "codex",
  "name": "Mend the login", "cwd": "/Users/u/code/shop", "ended_at": "2026-12-20T10:00:00Z"}]}
```

The fields are those of `ended_agents`: `name` is the record's own title or else the
first line the user wrote (one line, masked, at most 120 characters), `ended_at` when
the record was written last. The daemon reads the records at each request, with limits
on files and bytes (`internal/workerlog/earlier.go`), and keeps and logs nothing of them.

`POST /api/agents/reopen` with such an `id` is *Open again*: the daemon finds the
record anew, and takes the folder and the program from there. Errors call it "this
conversation", because they are logged. Left out of the list:

- what may be open, for which `reopen` answers `409` `running`: a session that an
  agent in herdr has (also the factory's), all of a program's in the folder of an agent
  there whose session cannot be told, one that a Claude Code outside herdr has open, and
  a record written in the last 5 minutes. An idle Codex outside herdr is not seen;
- a folder that is gone or where New agent would not start one, and the factory's worktrees;
- a file whose name has no UUID, one that a symbolic link leads to, and a Claude Code
  record that is not below its folder's own name;
- sub-agents, headless runs (Claude Code's `entrypoint` `sdk-…`, Codex's `source`
  `exec` or `mcp`), and a record in which the user said nothing;
- what `ended_agents` has, also one hidden because the phone shell is off.

### Subscription left

Feature `plan-usage`, for the line on New agent, and `usage-page`, for the page Usage and
`sheepdog usage`. `POST /api/usage/{kind}`
(device-authenticated, no body; a POST because it can start a program) answers `{"windows": [{"minutes": 300, "left": 62,
"resets_at": "2026-12-31T14:10:00Z"}, {"minutes": 10080, "model": "Fable", …}]}`:
what is left, in percent, of each limit of the user's own subscription with that
kind, and when it starts again. `minutes` is the limit's length (300 is 5 hours,
10080 a week); a client leaves out a length it has no word for. `model` is there
when the limit is for one model only. `as_of`, the same on every window, is there
when the numbers are not of now but of that time: from an hour on a client says how
old they are. A client writes the words, in its own time zone, and never makes
anything wait for the answer.

With `usage-page`, `GET /api/usage/kinds` lists the programs found on the computer, in the
page's order, and starts none: `{"kinds": [{"kind": "claude", "name": "Claude Code"}, {"kind":
"codex", "name": "Codex"}, {"kind": "agy", "name": "Antigravity"}]}`. A window may have a
`group`: the models it is for, a name to show as it is ("Gemini"). `resets_at` is absent when
it was not said.

A window whose `resets_at` has passed stays in the list. Its `left` is about a limit that is
over: a client shows no number for it, the page says since when it is full again, and the line
on New agent leaves it out.

`windows` is `[]`, never an error, for another kind and when it is not known: no Claude Code,
no sign-in with a plan, an older Claude Code, no Codex record with limits, no CodexBar. With
`"failed": true` beside it the program was asked and the run failed or said nothing. After a
failure the numbers from before are sent again, with the `as_of` of when they were read.

For `claude` the daemon runs `claude -p /usage` (`internal/cli/usage.go`) and
reads only the structured [`usage_report`](https://code.claude.com/docs/en/agent-sdk/typescript#sdkusagereport)
of its answer, which Anthropic calls experimental. It does so only when asked, one
run at a time, for at most 15 seconds, and uses the answer, also "not known" and a failure,
for 5 minutes. `cli.usage` in the log says how the run ended, without the numbers.

For `codex` it runs nothing (`internal/cli/codexusage.go`): Codex writes the limits
into its session record with every answer, and the daemon reads the last 1 MiB of at
most the five records written last, for the newest limits of the plan itself. `as_of`
is when Codex wrote them. A record without limits, as with an API key, gives `[]`.

For `agy` it runs `codexbar usage --provider antigravity --json` when `codexbar` is on its
`PATH` (`internal/cli/agyusage.go`), with the same limits as for `claude`. CodexBar says the
same window in `primary` or `secondary` and in `extraRateWindows`: it is sent once. The
account in its answer is not read. The factory reads its pools with the same parser.

## Spaces

Feature `agent-actions`, same errors and logging as [Agent actions](#agent-actions)
(`404` also for a space or command that does not exist, `409` for a
close or removal refused while an agent there is busy, or a dirty
worktree). A **space** is a herdr workspace: a folder with its agents and
shells. Each action is logged as `web.space_action {action, space}` and
`supervisor.space_*` / `supervisor.worktree_*` / `supervisor.wrapup_*`,
and told to the orchestrator in one line. A `409` says which it is in
`reason`: `busy`, `dirty` (only this one is answered with `force`) or
`open_worktrees` (herdr closes a repository's main space only after the
spaces of its worktrees; `error` names them).

**`needs_access`** (always present, `[]` when nothing is blocked) lists the
folders the daemon could not read, so `GET /api/spaces` answers within a
couple of seconds instead of waiting on them. `path` is the folder that
needs the user's permission (on macOS the protected folder itself, such as
`~/Documents`, `~/Desktop`, `~/Downloads` or iCloud Drive; otherwise the
folder) and `reason` is `denied` (the system refused) or `slow` (the read
did not answer in time: macOS is showing its permission prompt). Spaces
inside such a folder are still listed, with their `path` as herdr reported
it and `git` false, no `repo` or `branch`; its project folders are left
out of `folders`. The first time a path appears the daemon logs
`web.spaces.no_access {path, reason}` (again only after it was readable
in between). The app shows "sheepdog needs access to <folder>: allow it in
System Settings, Privacy & Security, Files and Folders" instead of
"Couldn't reach your computer".

| Route | Body | Answer |
|---|---|---|
| `GET /api/spaces` | | `{"spaces": [Space], "folders": [{"name", "path", "git"}], "kinds": [{"kind", "name", "models"?, "efforts"?}], "worktrees": true, "needs_access": [{"path", "reason"}]}` |
| `POST /api/spaces` | `{"dir", "name"?, "worktree"?: {"branch"}}` | `{"ok": true, "space", "pane_id"}` |
| `POST /api/spaces/{id}/rename` | `{"name"}` | `{"ok": true, "spoken"}` |
| `POST /api/spaces/{id}/close` | | `{"ok": true, "spoken"}` |
| `GET /api/spaces/{id}/worktrees` | | `{"repo", "repo_root", "worktrees": [{"path", "branch", "label", "is_linked_worktree", "is_detached", "is_prunable", "is_bare", "open_workspace_id"}]}` |
| `POST /api/spaces/{id}/worktrees/open` | `{"path"}` or `{"branch"}` | `{"ok": true, "pane_id"}` |
| `POST /api/spaces/{id}/worktree/remove` | `{"force"?}` | `{"ok": true, "spoken"}` |
| `GET /api/spaces/{id}/commands` | | `{"commands": [{"id", "name", "command"}]}` |
| `POST /api/spaces/{id}/commands` | `{"name", "command"}` | `{"ok": true, "command": {"id", "name", "command"}}` |
| `PUT /api/spaces/{id}/commands/{cid}` | `{"name", "command"}` | `{"ok": true, "command"}` |
| `DELETE /api/spaces/{id}/commands/{cid}` | | `{"ok": true}` |
| `POST /api/spaces/{id}/commands/{cid}/run` | | `{"ok": true, "pane_id"}` |
| `POST /api/spaces/{id}/run` | `{"command", "name"?}` | `{"ok": true, "pane_id"}` |
| `POST /api/spaces/{id}/mute` | `{"muted": true, "until"?: "RFC 3339"}` or `{"muted": false}` | `{"ok": true, "space": {"id", "path", "muted", "until"?}}` (feature `space-mute`, see [Attention](#attention)) |

A `Space` is `{"id", "name", "path", "git", "repo"?, "branch"?,
"worktree", "agents": [{"pane_id", "alias", "name", "kind", "state",
"title"?}], "shells": ["<pane_id>"], "commands": [{"id", "name",
"command"}], "muted", "until"?}`:

- `id` is herdr's workspace id and `name` its label. `path` is its
  folder: the checkout of a worktree space, else the folder of its first
  pane. `git` says the folder is in a git repository; `repo` is the
  repository's folder name and `branch` its checked-out branch (a short
  commit when detached), read from `.git` without running git.
  `worktree` marks a linked worktree, not the repository's main checkout.
- `muted` is true while the space's notifications are muted
  ([Attention](#attention)); `until` is when that ends, absent for "until
  I turn them back on". An old phone ignores both.
- `agents` are the space's tracked agents with their spoken `name`;
  `shells` are its panes with no agent.
- **Folders** are the folders directly inside `supervisor.project_roots`
  that no space works in yet, and the git repositories (their top folder) of
  terminals that no space lists (started with plain `hc run`), without the
  factory's own: where a new space can open.
- **Kinds** are the agent kinds herdr supports (its agent manifests,
  `server.agent_manifests`) whose executable is on the daemon's PATH, in
  herdr's order, each with the `name` the user hears ("agy",
  "Antigravity"). They are the kinds a tap may start; the orchestrator
  still starts only Claude and Codex. `worktrees` says this herdr can make
  a fresh worktree (a space's `git` says whether its folder can have one).
- **New space** opens a space with no agent yet: a herdr workspace in
  `dir` (resolved as for a new agent), or a fresh worktree of its
  repository with `worktree`, named `name` (at most 60 characters;
  default the folder's name, or the branch). It answers with the space
  and its first pane, a shell. Errors and `reason` codes are those of a
  new agent.
- **Close** ends the space and every pane in it (`workspace.close`). It is
  refused (`409`) while one of its agents is working or waiting for an
  answer, and for the space sheepdog itself runs in (`403`). The app
  confirms first.
- **Worktrees** are the checkouts of the space's repository
  (`worktree.list`; `400` when the space is not in a git repository).
  **Open** opens a space for one of them (`worktree.open`, unfocused) and
  returns its root pane. **Remove** removes the linked worktree the space
  works in and closes the space (`worktree.remove`). It is refused for a
  repository's main checkout (`400`), while an agent there is busy
  (`409`), and for a checkout with uncommitted changes (`409`, from `git
  status --porcelain`) unless `force` is set. The app confirms first.
- **Wrap-up commands** are saved per space folder in
  `<data_dir>/wrapups.json` (mode 0600), at most 20 per space: a `name` of
  1 to 40 characters and a one-line `command` of at most 1000 bytes. GET
  `/api/spaces` carries them too. **Run** opens a new tab in the space,
  in its folder, waits for the shell and types the command with Enter
  (herdr's `pane run`), then answers with `{"ok": true, "pane_id"}` (the
  app shows a confirmation notice, `Started "…" in a new tab of …`).
  Running a command is shell-equivalent, so it
  sits behind the [phone shell's](term-contract.md#the-plain-shell) gate
  (`403` where the shell is off). **Run a line** (`POST
  /api/spaces/{id}/run`) runs a one-off `command` the same way without
  saving it, in a tab named `name` or after the command's first word,
  behind the same gate.

## Attention

Features `attention` and `space-mute`. Which agents want a person's eyes,
and which spaces the user asked not to hear about. The design and its
decisions are in [0013](../design/0013-unread-pinned-mute.md); words follow
the [glossary](glossary.md). "Space mute" is not the voice mute
(`POST /api/voice/mute`, which turns the microphone off).

**Marks.** The seen and pinned state of one terminal. They belong to the
terminal, not to the agent in it: an agent that exits and a new one started
in the same shell keep them, and they end when the terminal closes. On
herdr-core they are the terminal labels `herdr.seen=<turn>` and
`herdr.pinned=1` that herdr-app uses too, so a pin set on the phone shows in
every Herdr window and the other way round. On the original herdr, which has
no labels, the daemon keeps them in `<data_dir>/agent_marks.json`
(`attention.shared` is then false: "Seen and pinned on this computer only").

**`GET /api/state`.** Every agent gains `attention`; the top level gains
`attention_counts` and `space_mutes`. A daemon without the feature sends none
of them, and a client then groups by `state` alone.

```text
{"pane_id": "w5:p1", "alias": "auth", "state": "done", "...": "...",
 "attention": {"group": "done", "unread": true, "pinned": false,
               "turn": 7, "seen": 6, "muted": false, "shared": true}}
"attention_counts": {"needs_you": 1, "working": 2, "done_unread": 1},
"space_mutes": [{"path": "/Users/u/code/auth", "name": "auth",
                 "until": "2026-11-03T11:00:00Z"}]
```

- `group` is `needs_you` (blocked, herdr-core's status word `error`, or
  an agy agent that is done or idle with `last_block.unread`),
  `working`, `done` (idle or done) or `not_running`. `unread` is true only
  for a `done` agent that finished a turn nobody looked at: `turn` (the
  backend's count of finished turns) is above `seen`; with no `seen` record
  the backend's own word decides (`done` is unread, `idle` is read).
  `pinned` is set in every group. The daemon computes all three once
  (`attention.Classify`); the order is the client's: groups in that order,
  pinned first within a group, unread first within Done, then by spoken name.
- `seen` is absent when there is no record. `shared` says the marks are hc
  labels every Herdr client shares. `muted` is true when the agent's space is
  muted.
- `attention_counts` count the same groups across all agents. **The badges do
  not count unread done agents**: the Agents badge and the panel's amber
  stay "needs you" only; unread shows as a bold name. (Product default, design
  question Q3.)
- `space_mutes` lists the muted spaces (folder, the space's name, the end
  time when there is one). A mute that ended is not listed.

| Route | Body | Answer |
|---|---|---|
| `POST /api/agents/{pane_id}/seen` | `{"turn": 7}` | `{"ok": true, "attention": {…}}` |
| `POST /api/agents/{pane_id}/seen` | `{"unread": true}` | `{"ok": true, "attention": {…}}` |
| `POST /api/agents/{pane_id}/pin` | `{"pinned": true}` | `{"ok": true, "attention": {…}}` |
| `POST /api/spaces/{id}/mute` | `{"muted": true, "until"?: "RFC 3339"}` | `{"ok": true, "space": {"id", "path", "muted", "until"?}}` |

All of them are for a paired device (or this computer), take an
`Idempotency-Key`, use the usual `{"error"}` body and log metadata only
(`web.agent_action` `seen`, `unread`, `pin`; `web.space_action` `mute`).
`400` is a bad body, `404` an agent or space the daemon does not track, `502`
herdr refused the write, `503` a daemon without the feature.

- **`seen` with `turn`** is the turn the client showed. The daemon writes
  `min(turn, current turn)` only when that raises the mark: it never goes
  down, and never above a turn nobody saw. A lower value is not an error (the
  answer shows the marks as they are); a `turn` above the current one is
  clamped, not refused. `turn: 0` is a valid turn. Exactly one of `turn` and
  `unread: true` is required (`400` otherwise).
- **`seen` with `unread: true`** is Mark as unread: `seen` becomes one turn
  short of the current turn. At turn 0 nothing changes and the answer says so.
- **Hearing the voice announce a finish does not mark it seen.** The agent
  stays under Done, unread, until a client shows it. (Product default,
  design question Q2.)
- **`mute`.** The space `id` is resolved to its folder (the `path` of
  `GET /api/spaces`) and the mute is stored by that folder in
  `<data_dir>/space_mutes.json` (mode 0600), so it survives herdr renumbering
  its workspaces; two spaces in one folder share a mute. `muted: false`
  removes it (`until` with it is `400`). `until` is when it ends; in the past
  is `400`; absent means until it is turned off. A mute that ended while the
  daemon was down, and one whose folder no longer exists, are dropped at
  start. The phone offers "For 1 hour", "Until tomorrow morning" (08:00
  local) and "Until I turn them back on", and sends the instant. (Product
  defaults, design question Q4: `attention.MuteForHour`,
  `attention.UntilTomorrowMorning`.)

**What a space mute silences**, and nothing else. The lists, the groups, the
unread state, the badges, the question cards, answering by tap or by voice
and "what needs me" are unchanged. The check is in code, next to the
chattiness ceiling, not in a prompt.

| Channel | Muted space | Still comes through |
|---|---|---|
| Voice announcements (a block, a finish) | No orchestrator turn and no sentence; `supervisor.push_quiet` with `reason: "space_muted"`. The worker event still reaches the orchestrator's window as context. | A **kept promise** ("tell me when auth finishes") and the finish of the user's **own instruction** still speak. |
| Phone alerts (`approval`, `blocked`) | Not sent: the phone hears what the voice would, as before ([`push.md`](push.md#when-a-notification-is-sent)). | A kept-promise push still goes. |
| Live Activity | A new waiting agent in a muted space updates the banner at priority 5, not 10, so it does not alert. | The rows and counts. |
| Sheepdog.app notifications | `pending.created` and `herdr.transition` events carry `muted: true` for the agent; the app drops their notifications. | Voice-error notices. |
| Phone haptics for `pending.created` | Off for events with `muted: true`. | |

**A held question is never answered by "yes".** A question from a muted
space is not announced, and a spoken or typed "yes" may only answer what the
user was told about, so it never takes the voice's pending slot, not even
when it is the only open question (nor does it replace a question the user
did hear). It is listed in `questions` for the phone and answerable by tap
or API on its own id (`pending.created` carries `held: true`). With only
held questions open, a bare yes or no sends nothing and the voice says
"Nothing is waiting for an answer here. auth has a question in a muted
space; you can answer it on your phone."; the orchestrator's `answer_prompt`
on it is refused for the same reason. A held question becomes the pending
answer (`pending.promoted`) only when it is announced: by a kept promise or
the user's own instruction (the exceptions above), or when the space is
unmuted or its mute ends, which announces the held questions once. So a
question is answerable by voice only after it was heard.

Prompt reminders ("Still waiting for your answer") are held back in a muted
space too. Exit-while-busy notices and "started" lines are not about a block
or a finish and are not muted.

**Events** (`GET /events`, `GET /api/events`; the families `agent` and
`space`):

| Type | Fields | Who reacts |
|---|---|---|
| `agent.attention` | `group, unread, pinned, turn, seen?, via` (`phone`, `panel`, `herdr`, `tui_focus`, `session`) | clients re-read `/api/state` (debounced, as for `herdr.transition`) |
| `space.muted` | `path, name, muted, until?, via` (`phone`, `panel`, `expired`) | phone, panel, Sheepdog.app |

`agent.attention` is logged when a mark changes and the new attention differs
from the last one logged for the pane. `via: "herdr"` covers a change that
came in on a label (herdr-app, another `hc` client); `tui_focus` a pane
looked at in the original herdr's own window; an own write carries the
caller's `via`. The orchestrator gets one line for a space mute ("the user
muted auth's notifications from the phone") and none for seen or pin.

**Back-compat.** A client uses the fields and routes only when `bot-ready`
lists the feature (the panel, which never opens `/ws`, checks whether
`attention` is in `/api/state`). A new phone on an old daemon sees no
`attention`, groups by state, offers no pin or mute and writes nothing. An
old phone on a new daemon ignores the new fields, never writes seen (unread
then clears only from another client) and never mutes. `/ws` protocol stays
1. A pane the daemon's marker does not follow (the debug injector's panes on
herdr-core) has an `attention` computed from its state alone and answers
seen and pin with `404`.

### Later and Put away

Feature `agent-later`, in the `attention` of an agent:

```text
"put_away": true,
"later": {"pending_id": "…", "until": "2027-01-02T08:00:00+01:00"},
"back_from_later": true
```

Each is absent when it is not so; `later` always has an `until`. `attention_counts.needs_you`
leaves out what was put off, and `later` and `put_away` count beside it.

| Route | Body |
|---|---|
| `POST /api/agents/{pane_id}/put-away` | `{"on": true, "turn": 12}` |
| `POST /api/agents/{pane_id}/later` | `{"pending_id": "…", "until": "…"}` or `{"pending_id": "…", "off": true}` |

Both answer `{"ok": true, "attention": {…}, "undo": {…}}`, where `undo` is the
body that puts back what was there. `409` when the turn or the question is no
longer the one on the screen; `400` without a time, and for one in the past or
more than 7 days away; `404` for no such agent. A change goes out as
`agent.attention`, with the same three fields. Neither route answers, stops or
closes anything.

- **Later** is for an agent with an open question (`pending_id`), whatever its
  `group` (agy is `done` at its approval prompts), and belongs to that question.
  It ends at its time, and as soon as the question is
  no longer open, also when the same words come again: after the agent worked, or
  about another change (*The edit*). At its time the question
  has `back_from_later` until it is answered, and is announced and notified
  once more. Until then it stays in `questions` and its card can be answered by
  a tap, but it is held as in a muted space: no reminder, no spoken yes, and it
  is not in the Live Activity.
- **Put away** is for an agent in `done` without an open question, and marks it as
  seen. It ends when the agent works, asks, needs the user or finishes another turn, and when it is marked as
  unread. `{"on": false, "turn": 12}` is Undo: the agent is unread again if it
  was. `{"on": false}` is Bring back: it stays read.

The daemon keeps both by terminal in `<data_dir>/agent_rows.json` (mode 0600).

### An agent's plan

Feature `agent-plan`. An agent of `/api/state` has `plan` only while it works on
its own list of steps: `{"step": 3, "total": 7, "text": "Write the tests"}`, where
`step` is done + 1 and never over `total`, and `text` has at most 120 letters,
redacted. `GET /api/agents/{pane_id}/plan` → `{"state": "live" | "stopped" |
"none", "steps": [{"text": "…", "state": "done" | "now" | "open"}]}`, at most 100
steps of at most 500 letters, redacted. Device access; `403` for a phone shell that is switched off.
Nothing of it is logged, and no model or voice gets it.

- **`live`**: the agent works, a step is open, and the list was written or changed
  after the user's last message, in this session. `plan` is there then, unless
  the agent's `attention.group` is not `working` (herdr can mark a working agent with an error,
  which puts it under Needs you). Clients show it only on a row under Working.
- **`stopped`**: the same, but the agent is `done` or `idle`; no step is `now`. Only the
  agent's page says so. A list of more than 100 steps is never `stopped`, since a client counts it.
- **`none`** in every other case: no list, all done, older than the user's last message,
  an agent that waits for an answer, a session (`view_only`), another computer's agent.

Only Claude Code's `TaskCreate`, `TaskUpdate` and `TaskList` are read, in the shape recorded in
`internal/workerlog/testdata/claudeplan` (2.1.358). A call counts once its result says it was done. A
deleted step leaves the total. A list whose steps were all done when the user wrote is over: the next
step begins a new one. A sub-agent's steps are in its own record and do not count. **No plan rather
than a wrong one:** when the daemon did not read a session's record from its beginning (it reads the
last 2 MB of a long one), there is none until the agent lists its tasks or creates its first.

Nothing polls. The record is read when a client reads `/api/state` or the plan, only what is new in
it, with the journal's own cursor: what is read for the plan is not read again for the journal
(`Reader.Plan`). No event says that a step changed; clients see it with their next look at the state.

### What still runs

Feature `agent-running`. What an agent started and left running: a command in the
background, or a sub-agent. Its turn can be over, and its `state` `done`, while a build or a
test run goes on. An agent of `/api/state` has `running` only while something does:

```text
{"state": "done", "running": {"commands": 1, "agents": 2},
 "attention": {"group": "done", "still_running": true, "unread": true, "...": "..."}}
"attention_counts": {"needs_you": 0, "working": 2, "done_unread": 1, "still_running": 1}
```

- `state`, `attention.group` and the counts of before do not change, so an old client shows
  what it always did. **`still_running` is for a client that knows the feature: list this agent
  under Working**, and say what runs. It is there only when `group` is `done`, the agent is
  not put away and it has no `usage_limit`. `unread` and Put away work as for any `done` agent.
  `attention_counts.still_running` counts these agents; `working` leaves them out,
  and `done_unread` still has the unread ones.
- `running` is there in every state, also while the agent works or asks.
- `failed`, `{"commands": 1, "agents": 0}` beside `running`, counts what failed after the agent's
  last turn had ended; absent for none. A new turn sets it to none: the agent has seen it then.

`GET /api/agents/{pane_id}/running` → `{"items": […]}`, device access, `403` for a phone shell
that is switched off, `Cache-Control: no-store`. `items` is `[]` for an agent of which nothing
is known.

```text
{"id": "b1qfxv8dm", "kind": "command", "title": "Water the beds", "state": "running",
 "began": "2027-01-01T23:49:13Z", "output": "watering bed 1\nwatering bed 2"}
{"id": "af5484a9374c25016", "kind": "agent", "title": "Count the seeds", "state": "done",
 "began": "2027-01-01T23:48:07Z", "ended": "2027-01-01T23:48:15Z", "answer": "12 seeds"}
```

- `kind` is `command` or `agent`. `title` is one line of at most 120 letters, redacted: the
  agent's own description, else the first line of the command. It can be empty.
- `state` is `running`, `done`, `failed`, `stopped` (by the agent or the user) or `unknown`:
  it does not run any more as far as anyone can say, and nobody wrote how it ended. `ended` is
  absent for `running` and `unknown`; both times are absent when only a later line names the thing.
- What runs comes first, the longest first, then what ended, the last first, then `unknown`. Of
  what no longer runs there are the last 20.
- `output` is there for a `command` that runs, failed or is `unknown`, for the first five of these in the list:
  the last lines of its output file, redacted, at most 4 KB. `output_cut` says that there
  was more before. It is absent when the file is gone or empty.
- `answer` is a sub-agent's, once it ended: redacted, the first 4 KB, with `answer_cut` when there is more.
- `?id=` gives one thing alone, a command then with its output whatever its state and with `command`, its
  own words (redacted, at most 500 letters); `items` is `[]` when
  it is not there any more.

Only Claude Code is read, in the shapes recorded in `internal/workerlog/testdata/clauderunning`
(2.1.358): `Bash` in the background, also when the user sent it there, `Monitor` (a `command`), and
`Agent`. A sub-agent that is sent another message runs again, under the same `id`. What a sub-agent
itself started is not listed. After `/clear` the record is a new one, so what was started before
is not in the list, though Claude Code may still run it. Codex and the others have no list.

**When something becomes `unknown`.** Claude Code writes an end for what ends by itself or is stopped, but not
always: its own words are that some ends "leave no transcript marker". Silence is no proof of an end: a
build can say nothing for an hour. So something is `running` until its end is written, unless

- no Claude Code process that was there when it began has this session open any more. After `kill -9` no
  end is written, and a command may even live on, where nobody hears of it. A session that is
  resumed says itself that it does not know;
- or it began 12 hours ago.

The list is worked out from the record, Claude Code's own file about its process and the clock alone, so a restart of the
daemon gives the same one. Of a record that the daemon did not follow from its beginning it reads
the last 64 MB for this; after `/compact` Claude Code names again what runs, also what began before.

**What counts as working.** What an agent left running holds "Keep the computer awake while agents
work" and its plain finish ([push.md](push.md#plain-finishes)), both until it ends and for 15 minutes after the end of the
turn at most: a server never ends. An agent that waits for an answer or was put away does not keep the
computer awake. The row does not change at that moment. A question, an error, a stop and the finish of the user's own
instruction are told at once. An agent that was put away stays away when something ends, unless it works
again (Claude Code starts a turn when it hears of the end) or needs the user.

`agent.running` (`commands`, `agents`, and `failed`, how many of both) on `/events` says that the numbers changed: with a change of
the agent's state, when a client reads `/api/state`, and within about 5 s when something ends. What a
working agent starts has no event of its own. Titles and output are never logged, and no model or voice gets them.

### Stopped at a usage limit

Feature `usage-limit`. An agent of `/api/state` whose last turn stopped at its plan's usage limit, or for want of credit, has

```text
"usage_limit": {"which": "session", "resets": "Jan 2, 3pm", "resets_at": "2027-01-02T23:00:00Z"}
```

- `which` is `session` (the 5 hours), `week`, `month` or `credit` (none is left), absent when the program did not say.
- `resets` is the time in the program's own words. `resets_at` is an instant, there only when the
  program gave a number, or a time with its zone: "3pm" alone is never guessed to be one. It is the first such moment after the
  program wrote it; for `session` within 6 hours, else it is absent. Without it a client says "Usage limit" alone.
- It goes when the agent works again, also when it did so while the daemon was down, not when the time has come: **nothing goes on by itself
  after the reset**, and a client compares `resets_at` with its clock. The sentence of before (`last_result.stop_reason`, the journal's `error`) is unchanged.

Samples of both, for the clients' tests: `internal/web/testdata/agentrunning`, which the
daemon's own tests keep equal to what it sends.

## Attachments

**`POST /api/agents/{pane_id}/attachments`** — a photo or file the user
attaches in the agent window (dev/design/0006-phone-terminal.md, phase 4).
The body is `multipart/form-data` with one `file` field, at most 20 MB.
The daemon sniffs the type from the bytes (the client's header is
ignored) and takes PNG, JPEG, GIF, WebP, PDF and plain text; anything else
is `415`. It saves the file as `<data_dir>/attachments/<pane>/<time>-<random>-<name>`
(mode 0600, folder 0700): the name is the client's base name with only letters
and digits of any script and `. _ -` (no spaces, so the path reads as one word
in a prompt), at most 64 characters and about 180 bytes before the extension,
which is the sniffed type's; text keeps its own. The answer is
`201`:

```jsonc
{"path": "/Users/me/.local/share/sheepdog/attachments/w1_p2/20261020-101500-3fa2c1-screenshot.png",
 "name": "20261020-101500-3fa2c1-screenshot.png", "bytes": 48213, "type": "image/png"}
```

**`POST /api/attachments`** (feature `new-agent-attachments`) is the same for
the first prompt of a new agent, which has no pane yet: same body, answer,
limits and shell switch, saved under `<data_dir>/attachments/new/`.

The app puts `path` into the prompt; Claude Code and Codex read an image
or file path given in a prompt. Files older than 7 days are removed when
the daemon starts and on every upload. Errors: `404` for a pane the daemon
does not track, `413 {"error":"too big (max 20 MB)"}`, `400` for a missing
or empty file, `503` without a data directory. Each upload is logged as
`web.attachment {bytes, type, remote_kind}`, never the file's name.

Uploads follow the computer's shell switch ([`web.shell`](../../docs/config.md)):
off, `403` ("attachments are off on this computer, like the shell"),
since they write files on the computer.

## Changes

A read-only look at what the agent changed in its working directory
(`cwd` in `GET /api/agents`), computed by `git` on the computer. git runs
with an argument list (no shell), a 5 s timeout per call,
`--no-optional-locks` and `GIT_OPTIONAL_LOCKS=0` (so it never takes the
index lock the agent's own git needs), `core.fsmonitor=false`,
`--no-ext-diff` and `--no-textconv`. A file's diff takes its path as a name,
never as a pattern (`GIT_LITERAL_PATHSPECS`).

- **`GET /api/agents/{pane_id}/changes`** — the changed files against
  `HEAD` (staged, unstaged and untracked together):

  ```jsonc
  {"repo": true, "root": "/Users/me/code/app", "branch": "fix-login",
   "files": [
     {"path": "internal/auth/token.go", "status": "modified", "added": 30, "deleted": 5},
     {"path": "new.txt", "old_path": "old.txt", "status": "renamed", "added": 0, "deleted": 0},
     {"path": "logo.png", "status": "untracked", "added": 0, "deleted": 0, "binary": true}
   ],
   "added": 30, "deleted": 5}
  ```

  `status` is `modified`, `added`, `deleted`, `renamed`, `typechange`,
  `untracked` or `conflicted`; `branch` is empty when detached. At most
  500 files are listed; `truncated: true` says there were more. A changed
  file the Files rule hides (a sensitive name on its path, or on either side
  of a rename; see *Files*) is left out of the list and of the totals, and
  counted in `hidden` (absent when 0). When there
  is no repository the answer is still `200`, with `{"repo": false,
  "reason": "not_repo"|"no_cwd"|"no_git", "files": []}`. An untracked
  `pane_id` is `404 {"error":"not a tracked agent"}`; when the agent's
  `cwd` (or the repository root) has a sensitive segment it is
  `403 {"error":"hidden for safety","reason":"sensitive"}`, and when it is
  the home folder, an ancestor of it, or the daemon's data folder (or an
  ancestor or child of it) it is `403` with `reason` `home_root` or
  `private_root`.

  Each file also has `hash`, which changes when its diff does: a client keeps
  it to know that a file marked as viewed is unchanged. It is absent where that
  is not known, such as a submodule. The list has `base` (`"main"`) when
  `?view=branch` can be asked; a client offers no second list without it, so an
  older daemon looks as before.
- **`GET /api/agents/{pane_id}/changes?view=branch`** — the same shape, with
  `"view": "branch"` and `"base"`: everything since the branch left its base,
  committed or not, and untracked files. The base is the one of *Code state*:
  the default branch, here or on `origin` as last fetched, whichever the branch
  left last. It is `404 {"error"}` on the default branch itself, when that
  branch is not known, without common history and in a shallow clone. Its git
  calls also run no hook and no filter program, fetch nothing, and do not look
  inside a submodule. Limits and hidden files are as above.
- **`GET /api/agents/{pane_id}/changes/{path}`** — one file's unified
  diff: the file's fields plus `"diff": "…"` (empty for a binary file)
  and `truncated` past 512 KB. `path` is the file's `path` from the list,
  slashes unescaped. Only a path the status call lists is served, so no
  other file, inside or outside the repository, can be read; anything else
  is `404`. A hidden file, or a path with a sensitive segment, is `403`
  `{"error", "reason": "sensitive"}`. An untracked symlink is listed as
  binary and never followed. With `?view=branch` the diff, and the paths that
  are served, are those of that list.

Both are logged as metadata only: `web.changes {repo, files, hidden, truncated,
dur_ms}` and `web.changes.diff {bytes, truncated, status}`, never a path or
a line of the diff.

Comments on a diff's lines have no route: the app and the web page keep them in
memory and send them as one prompt with `POST /api/agents/{pane_id}/input`. Both
write the same text (`DiffCommentsText`, `commentsText`). A comment belongs to
the list it was written in, and those of `?view=branch` go under their own first
line, which says where their old line numbers count. The cases are in
`ios/Tests/Fixtures/diff-comments.json`.

## Code state

One line on where the code of a stopped agent stands: `code_state` on an agent
of `GET /api/state`, in the daemon's words, for its card and its page.

| Line | Means |
|---|---|
| `3 files not committed` | what `changes` counts, hidden files included |
| `2 commits not on main yet` | commits whose work the default branch lacks, here and on `origin` as last fetched |
| `1 commit not on origin/main yet` | on the local default branch, not on `origin`'s as last fetched |
| `all on main` | nothing is left: `origin`'s default branch, or the local one without a remote, has every commit, the same changes, or the same content of every file the branch changed (a squash) |

The name is the repository's own default branch: `origin/HEAD`, else `main` or
`master` when only one of them exists. **No line rather than a false one.** The
field is absent when the agent is not `done` or `idle`, while any agent works in
that repository, for a session (`view_only`) or another computer's agent, in a
folder the changes view refuses, and when git leaves a doubt: no known default
branch, no common history, a git call that fails or runs out of time. Commits are
also not counted when the branch's upstream is gone (it was probably merged),
with a remote named `upstream`, or in a shallow clone; "all on" is not said with
submodules, whose own changes are not looked for. A squash after which `main`
changed the same files again still counts as commits not on `main`.

git looks once when an agent stops (`working` or `blocked` to `done` or `idle`)
and once for **`POST /api/agents/{pane_id}/code-state`**, which a client sends
when somebody opens the agent. It answers `202 {"ok": true}` at once, `404` for
an untracked pane. Nothing polls and nothing is looked at when the daemon starts:
one folder at a time, 10 s at most, and agents in one folder share a look. When
a line changed, `agent.code_state {dur_ms}` is logged, without a path or the
line, and clients read `/api/state` again. The lines are kept in memory only;
no model and no voice gets them.

The look follows the rules of *Changes*, and also runs no hook and no filter
program (`filter.*`) and never fetches: with a changed file that has a filter
(Git LFS) there is no line, since only the filter knows if it changed.

**The pull request.** `pull_request` on the same agent is the one of the branch
that is checked out, for its card and, as a link, its page:
`{"line": "PR #12: checks running", "url": "https://github.com/acme/demo/pull/12"}`.

| After `PR #12: ` | Means |
|---|---|
| `checks running`, `2 checks failed`, `1 check cancelled`, `checks passed` | the newest run of each check, a failure first; one that ran out of time has failed |
| `open` | no check ran or may be read, or the pull request's last commit is not the one checked out here |
| `draft` | whatever its checks say |
| `merged` | with the commit that is checked out; if the branch went on, there is no field |

Each look also asks GitHub, after git's line is out, with one call of the user's
own `gh` in that folder (`gh pr view --repo … --json … -- <branch>`; once more without the
checks when its token may not read them): no shell, no input, 5 s and 1 MiB at most,
and at most once in 30 s per folder and branch. An answer shows for 10 minutes. After a
turn that ends within those 30 s it is gone until one more look when they are over. Sheepdog
reads no token. Only for a branch that is not the known default one, with an `origin`
whose addresses are all on `github.com` as written (not through an ssh alias). The field
is absent in every case where `code_state` must be (an agent that works, another
computer's), with no `gh`, not signed in, offline, for a closed pull request or one from a
fork, and when anything in the answer does not fit. Of the answer only the number and
an address `https://github.com/…/pull/<number>` go on, never the title, and nothing
about it is logged. Clients open `url` only when it is `https`.

## Files

Feature `files`. A read-only browser of the agent's folder (`cwd` in
`GET /api/agents`) or a space's folder (its `path` in `GET /api/spaces`),
for a paired device or this computer, `GET` only; nothing writes a file.
The design is [`../design/0014-file-browser.md`](../design/0014-file-browser.md). A client
never names a folder, only a path relative to the daemon's: clean, with
`/` between segments, no `.`, `..`, empty segment or leading `/`
(`internal/files`).

| Route | Answer |
|---|---|
| `GET /api/agents/{pane_id}/files?path=<rel>&q=<text>` | a list |
| `GET /api/agents/{pane_id}/files/{path...}` | one file |
| `GET /api/spaces/{id}/files?path=<rel>&q=<text>` | a list |
| `GET /api/spaces/{id}/files/{path...}` | one file |

**List.** `path` is the folder (absent or empty for the root):

```jsonc
{"root_name": "shop", "path": "docs", "truncated": false, "hidden": 1,
 "entries": [{"name": "plots", "path": "docs/plots", "kind": "dir", "size": 0, "modified": "2026-11-03T21:02:11Z"},
             {"name": "report.md", "path": "docs/report.md", "kind": "file", "size": 1204, "modified": "2026-11-03T21:02:11Z"},
             {"name": "outside", "path": "docs/outside", "kind": "link", "size": 0, "modified": "2026-11-03T21:02:11Z", "blocked": true}]}
```

- `root_name` is the folder's own name. `kind` is `file`, `dir` or `link`;
  `size` is a file's (0 for the others); `modified` is UTC, whole seconds.
  A link whose target leaves the folder (an absolute target, or one that
  climbs above it) has `blocked: true`. FIFOs, sockets and devices are not
  listed.
- Folders first, then by name ignoring case. At most 2,000 entries, and at
  most 20,000 names read from one folder; past either, `truncated: true`.
- `hidden` counts the sensitive names left out (below), so the app can say
  so.
- With `q`, the answer is a search instead: the names under `path` that
  contain `q` ignoring case (names, not contents), in the same shape and
  order. The walk goes shallowest first, does not follow links, skips
  `node_modules`, never matches or looks under a sensitive name (`hidden`
  counts the ones that would have matched), and stops at 20,000 entries
  seen, 200 matches or 2 s with `truncated: true`.

**Check.** With one or more `check=<path>`, the list route answers instead which of
those paths are files that a read would open, so that a client links only to those
(the file names in an agent's chat):

```jsonc
// ?check=docs/report.md&check=%2FUsers%2Fme%2Fshop%2Fa.go&check=.env&check=gone.md
{"found": {"docs/report.md": "docs/report.md", "/Users/me/shop/a.go": "a.go"}}
```

A path is relative to the folder, absolute, or `~/…`; the value is the path to
read it with. Only a regular file under the rails below is in `found`: no folder,
nothing outside, nothing sensitive. At most 50 paths are looked at. A client
sends a path without its `:line`. Nothing is logged. An older daemon ignores
`check` and answers a list, which has no `found`.

**One file.** `path` is the file's `path` from a list, slashes unescaped.
JSON unless `?raw=1`:

```jsonc
{"path": "docs/report.md", "size": 1204, "modified": "2026-11-03T21:02:11Z", "kind": "text", "text": "…", "truncated": false}
```

- `kind` comes from the file's first bytes, never its name: `image` for
  PNG, JPEG, GIF and WebP, `text` for UTF-8 with no NUL byte (SVG is text),
  else `binary`. Only `text` carries `text` (absent for an empty file):
  at most 1 MiB, cut on a character boundary, with `truncated: true` past
  it.
- `?raw=1` serves an image's bytes with the content type of its format,
  `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src
  'none'; sandbox` and `Cache-Control: no-store`. Over 16 MiB is `413`; a
  file that is not an image is `415`.
- Only a regular file is read: its type comes from the open handle (the
  open does not wait, so a FIFO cannot hang it). A link inside the folder is
  followed; every name it passes through gets the sensitive rule.

**Errors** are `{"error": "…", "reason": "…"}`:

| Status | `reason` | Meaning |
|---|---|---|
| 404 | `no_agent`, `no_space` | No such agent or space. |
| 404 | `no_cwd` | The agent or space has no folder yet. |
| 404 | `not_found` | Gone, the folder was removed, or a list of something that is not a folder. |
| 403 | `outside` | The path leaves the folder through a link. |
| 403 | `sensitive` | Hidden for safety. |
| 403 | `home_root` | The folder is the user's home folder or above it. |
| 403 | `private_root` | The folder is the daemon's data folder, above it, or inside it. |
| 403 | `files_off` | File browsing is disabled (`web.files = false`). |
| 403 | `not_file` | A read of a folder, FIFO, socket or device. |
| 403 | `denied` | The system refused. |
| 413 | `too_large` | `?raw=1` on an image over 16 MiB. |
| 415 | `not_image` | `?raw=1` on a file that is not an image. |
| 400 | `bad_path` | Absolute, or not a clean relative path. |
| 500 | `failed` | Any other error. |

The `error` text is fixed words; it never carries a path on the computer or a
system error. A list or search that outlasts its 5 s timeout answers what it has, with
`truncated: true`. A space route is also `503` on a daemon without spaces; when herdr
cannot say where the space is, it is `500` `failed`.

**Sensitive names** are not listed, searched or read: the list in
[the design](../design/0014-file-browser.md#5-sensitive-names) (`.git`, `.env`,
`.envrc`, `.ssh`, private keys, `*.tfvars`, `credentials`, …), kept in code as
`files.Sensitive` and matched on any segment of the path or of a link's
target, under Unicode case folding and NFC (so `id_rſa` is `id_rsa`, as on
APFS). A folder whose own path has a sensitive segment is not served at all:
`403` `sensitive`. This is a rail against the likely case, not a promise: a
paired phone can read the agents' folders.

Each read is logged as `files.read {path, raw, size}` (with `space` for a
space's folder, the agent's pane on the event), or `{path, raw, reason}`
when it was refused; never a line of the file. A list logs nothing.

## Folders

Features `folders` and `folders.create`. The folder picker for New
space, New agent and New shell: it browses `supervisor.project_roots` one
level at a time, checks a pasted path, and makes a new empty folder. A
paired device or this computer (`accessDevice`, like the routes beside
it); it works with the phone shell switched off (`can_shell` reports the
switch) and with any herdr backend. The picker only advises: `POST
/api/spaces`, `POST /api/agents` and the shell still check the folder
themselves, and the app shows their refusal unchanged.

| Route | Answer |
|---|---|
| `GET /api/folders` | the roots |
| `GET /api/folders?path=<p>` | one folder and its child folders |
| `POST /api/folders {"parent", "name"}` | `201 {"path", "display"}`: the new folder |
| `GET /api/folders/new?name=&parent=` | what a new folder for a project of that name would be; makes nothing |

**The roots.**

```jsonc
{"roots": [{"name": "code", "path": "/Users/me/code", "display": "~/code"},
           {"name": "gone", "path": "", "display": "~/gone", "missing": true}],
 "shell": true, "needs_access": []}
```

`path` is the real path (symlinks resolved), `display` writes the home
folder as `~`, `missing` marks a root that does not resolve to a
folder. With no roots configured, `roots` is `[]`. `needs_access` is as
in [Spaces](#spaces).

**One folder.** `path` is absolute or starts with `~/`; the app sends back
a `path` the daemon gave and never builds one itself.

```jsonc
{"path": "/Users/me/code/blog-engine", "display": "~/code/blog-engine", "name": "blog-engine",
 "root": "/Users/me/code", "parent": "/Users/me/code", "git": "repo",
 "can_start": true, "can_shell": true, "truncated": false, "needs_access": [],
 "entries": [{"name": "api", "path": "/Users/me/code/blog-engine/api"},
             {"name": "shared", "path": "/Users/me/code/infra/shared", "link": true, "git": "repo"}]}
```

- `root` is the outermost root that holds the folder, so nested roots
  answer the same in any order. `parent` is `null` at that root, so Up
  never leaves the roots.
- `git` (on the folder and on each entry): `repo` when its own `.git` is a
  folder, `worktree` when it is a file, absent otherwise. A parent's
  `.git` does not count.
- `can_start`: New space and New agent may use it (strictly inside a root,
  and the daemon has agent actions). `can_shell`: a shell may open here
  (the root itself counts) and the shell switch is on.
- `entries`: child folders only, sorted ignoring case; names starting with
  `.` are left out. A symlink is listed with `link: true` and its real
  path only when that lies inside a root (this one or another); otherwise
  it is left out and its target never shown. The link's target is checked
  as text before it is followed, so a link out of the roots is never
  touched. At most 500 entries, and at
  most 5,000 names read; past either, `truncated: true`.
- A folder the system will not let the daemon read answers `200` with
  `entries: []` and `needs_access` (`denied` or `slow`, as in
  [Spaces](#spaces)). When the access probe stops it before the folder is
  opened, only `entries`, `truncated` and `needs_access` are sent.

**New folder.** `parent` passes the same check as a browsed path (so it
is a root or inside one, and the new folder is always strictly inside a
root). `name` is one plain name: not empty, no `/` or `\`, no control
characters, not starting with `.` (so not `.` or `..`), at most 255
bytes. The folder is made relative to the opened real root (`os.Root`),
so a parent swapped for a symlink out of the root while the request runs
is refused, and an existing name, even a dangling symlink, is `409`.

**A new folder for a project**, feature `project-new-folder`. First ask without `parent`, then show the answer and
send it back:

```jsonc
// GET /api/folders/new?name=Garden%20site
{"parents": [{"path": "/Users/me/code", "display": "~/code"}],
 "parent": "/Users/me/code", "parent_display": "~/code",
 "name": "Garden site", "path": "/Users/me/code/Garden site", "display": "~/code/Garden site"}
// POST /api/projects
{"name": "Garden site", "new_folder": {"parent": "/Users/me/code", "name": "Garden site"}}
```

- `parents`, only without `parent` in the query, are the places to offer, the best first: where most folders of projects
  (archived ones too) and spaces are, then the project roots; never outside the roots, in a git repository, or where the
  daemon may not write. `[]` comes with `why`, a few words without a full stop: show New folder, off, with them. Any other folder that `GET /api/folders` lists may be the `parent` too, but for one in a git repository (`409 in_repository`).
- `name` of the answer is the project's name made fit: `/`, `\` and `:` become `-`, and `.`, `-`, `~` and spaces go from its
  start, `.`, `-` and spaces from its end. A name that is taken gets a number ("garden 2"); an empty folder without an open project is not taken, and
  the answer has `"exists": true`: say that it is used, not made. Joiners (U+200C, U+200D) stay inside emoji and scripts that need them.
  Without `name` in the query, `name`, `path` and `display` are left out. Nothing left of the name is `400 bad_name`.
  A client never makes a name itself: `POST` refuses one that is not fit.
- `new_folder` stands instead of `folder`. The daemon makes exactly that folder, or uses it when it is there, empty and
  without an open project, and then makes the project. Refusals are those of a project: `folder` (409) for a place or a
  name that cannot be, `folder_exists` (409) when something else got the name meanwhile; its `fix` names the one to propose next, so ask again.
- When the project is refused, the folder is removed if this request made it (that very folder, not one that took its name), it is empty,
  no other request makes a project in it, and no agent was to start in it (`start_failed`). A refusal with `"folder"` names a folder that is there all the same: after `start_failed` send that as `folder`.
- No answer: the same request again, with the same key. Ask for no other name before an answer came, also when the form was left: the folder may be there.
- The same request after a restart of the daemon is `folder_taken` with the project's `folder`, not a second project.
- No `git init`: without a commit a thread that writes could not begin a branch, and would be refused. Without git it works in the folder.

**The rail.** A path is first checked as text: after `~` and
`filepath.Clean` it must lie under a root, as configured or as resolved
(the roots themselves are resolved on disk). Only then is the disk touched:
the access probe reads the matched root (or the macOS-protected folder the
path is in), never the path itself, and the folder is opened relative to
the real root through `os.Root`, which refuses a `..` or a symlink that
leaves that root without following it. So a path outside the roots, or
reached through a symlink out of one, gets the same `403` whether it
exists, is readable or not, and never makes macOS ask for access. A pasted
path through an absolute symlink is refused too, even one that points
inside the root: browse to it from the listing, which gives each link's
real path. An agent's working folder never widens any of this.

**Errors** are `{"error": "…", "reason": "…"}` with fixed words, never a
path:

| Status | `reason` | Meaning |
|---|---|---|
| 400 | `bad_path` | Empty, relative, a NUL byte, or over 4,096 bytes. |
| 400 | `bad_name` | The new folder's name breaks the rule above. |
| 400 | `bad_body` | `POST`: the body is not the expected JSON. |
| 403 | `outside_projects` | Not inside a project root (as text, or once opened). |
| 403 | `needs_access` | `POST` only: the system will not let the daemon use the parent (`GET` answers `200` with `needs_access`). |
| 404 | `not_a_folder` | Inside a root, but no folder there (for `POST`: the parent is gone). |
| 409 | `exists` | `POST`: something with that name is already there. |
| 500 | `failed` | Any other error. |

Each refusal is logged as `web.folders_refused {reason}` and each new
folder as `web.folder_created`, with no path or name. A listing logs
nothing.

## Agent window over /ws

Feature `screen`. The same window as `GET /api/agents/{pane_id}/screen`,
pushed over the `/ws` connection the app already holds instead of
polled. The client asks for one agent's window; the daemon sends a
frame at once and then whenever the window changes.

- **`screen-subscribe {pane_id}`** starts the subscription. **At most
  one per client**: a second subscribe replaces the first (to switch
  agents, or to get a fresh frame at once). It accepts the same panes as
  the screen route. The window is the coloured one (feature
  `screen-ansi`): herdr's visible screen with its SGR colours kept
  (`pane.read` format `ansi`), one line per row at the pane's own width.
  Its frames carry `ansi: true`. `GET /api/agents/{pane_id}/screen?ansi=1`
  is the same read. The app uses it when the live terminal (`term`,
  [term-contract.md](term-contract.md)) is not available, drawing it in
  the same terminal renderer. (With `--herdr=mock`, which has no colour
  read, the frames are the plain screen without `ansi`.)

  ```json
  {"type":"screen-subscribe","pane_id":"w1:p2"}
  {"type":"screen","screen":{"pane_id":"w1:p2","alias":"auth","spoken":"Auth fix","kind":"codex","state":"working","text":"\u001b[1;32m•\u001b[0m Running go test ./...","lines":1,"truncated":false,"hash":"77d1a90c3e2b4f05","ansi":true}}
  ```

- **`screen-unsubscribe`** ends it. Closing the window sends it; the
  connection ending (closed, replaced, refused, daemon shutdown) ends
  it too, and a reconnecting client subscribes again: nothing carries
  over to the next connection, nor to a client that replaces this one.
- **`screen {screen}`**: `screen` is the route's body without
  `unchanged`: `pane_id`, `alias`, `spoken`, `kind`, `state`,
  `state_since`, `text`, `lines`, `truncated`, `hash`, `ansi`. The first frame
  comes right after the subscribe; after that a frame is sent only when
  `hash` (state and text) changed, so an idle window sends nothing.

  ```json
  {"type":"screen","screen":{"pane_id":"w1:p2","alias":"auth","spoken":"Auth fix","kind":"codex","state":"working","state_since":"2026-10-05T09:12:03Z","text":"› run the tests\n• Running go test ./...","lines":200,"truncated":true,"hash":"9f2c0e1a44b7d310"}}
  ```

- **`screen-error {pane_id, message, ended?}`**: `ended: true` when the
  subscription is over. The screen route would refuse the pane
  (`no such agent`, or a phone shell's pane while `web.shell` is off, also
  when the switch goes off during the subscription), or the daemon has no
  supervisor. Otherwise a read
  failed (herdr down): it is sent once per run of failures, reads go on,
  and the next good read sends a full `screen` frame even if nothing
  changed, so the client can clear its error.

  ```json
  {"type":"screen-error","pane_id":"w1:p9","message":"no such agent","ended":true}
  {"type":"screen-error","pane_id":"w1:p2","message":"herdr: pane.read: read: EOF"}
  ```

- **When the daemon reads.** herdr offers no plain "output changed"
  event to wait on (`events.wait` refuses output matches, herdr protocol
  22; a catch-all `pane.output_matched` subscription was not evaluated),
  so the daemon reads the subscribed window itself, the same `pane.read` the route does: every
  **1 s**, and sooner when the event log shows the watcher's debounced
  `herdr.transition` or a `herdr.send` for that pane (a state change,
  or input the user, the orchestrator or a tap sent it). **Rate cap:** two
  reads are never less than **250 ms** apart, so at most four frames a
  second and usually one. With one `/ws` client and one subscription
  per client, the daemon reads at most one window this way, however
  the app is used.
- **Fallback.** A client without a `/ws` connection at the moment
  polls the route. A subscribed client that loses its
  `/ws` connection polls until it is back, then subscribes again.
- Logged as `web.screen.subscribe {client_id}` and
  `web.screen.end {client_id, reason, frames, reads, failures}` with the
  pane id; `reason` is `unsubscribe`, `resubscribe`, `gone`, `shell_off`, `closed`
  (replaced, refused or shut down) or `disconnect`. Each read logs
  `herdr.read` as the route's does.

## Cards

Feature `cards`. The orchestrator's `show` tool puts something on the
user's screen instead of saying it — a list, a table, steps, a diff,
an agent's window, a screen excerpt, an open approval — and the voice
says one short sentence ("it's on your screen") with the gist. It is
display only: a card changes nothing, and an approval card carries no
way to answer (the user answers through the existing approval card,
`POST /api/pending/answer`, dev/reference/roles.md "The one rail").

- **`visibility {visible, voice_screen}`** (client → server): the client
  says whether its screen can be seen. The iOS app sends it on every
  change of its scene phase and of the screen in front; `/voice` sends
  it on `visibilitychange` (its page is the voice screen). The daemon
  sends a card only while the **attached** client's last report was
  `visible: true`. With `voice_screen: true` the card is presented; with
  `voice_screen: false` (the app is open on another screen) it is sent
  all the same and the client files it as a conversation row (a notice
  the user can tap), and the orchestrator is told so. A client starts not
  visible, and a replaced or disconnected client stops counting, so a
  client that never reports never gets a card:
  the tool then answers "not visible" and the orchestrator speaks.
  Logged as `web.client.visibility {client_id, visible, voice_screen}`
  on a change.
- **`card {card}`** (server → client): `card` is `card_id`, `kind`,
  `at` (RFC 3339) and `title`, plus by kind:

  | `kind` | Fields | Show it as |
  |---|---|---|
  | `card` | `markdown` (at most 6 000 bytes; a longer one is cut and ends `…(cut)`) | rendered markdown: headings, lists, tables, code fences |
  | `agent` | `agent` (alias), `spoken`, `pane_id` | a way into that agent's window (*Agent window*) |
  | `excerpt` | `agent`, `spoken`, `pane_id`, `text` (the last lines of its screen, verbatim, read by the daemon) | monospace text |
  | `approval` | `agent`, `spoken`, `pane_id`, `pending_id`, `question`, `command`, `options` (`{index, label, keys, default}`, `supervisor.PendingOption`) | the question, read-only, pointing at the approval card that answers it |

  A client shows a new card once by itself (a sheet), keeps it in the
  conversation as a row that opens it again, and never pops up a card
  it got from history or replay.

  ```json
  {"type":"card","card":{"card_id":"cmh2x1","kind":"card","at":"2026-10-20T09:12:03Z","title":"Failing tests","markdown":"| Test | Error |\n|---|---|\n| TestLogin | timeout |"}}
  {"type":"card","card":{"card_id":"cmh2x2","kind":"approval","at":"2026-10-20T09:13:10Z","title":"Auth fix is asking","agent":"auth","spoken":"Auth fix","pane_id":"w1:p2","pending_id":"p7","question":"to run the migration","command":"make migrate","options":[{"index":1,"label":"Yes","keys":["y"],"default":true},{"index":2,"label":"No","keys":["n"],"default":false}]}}
  ```

- **History.** The card is stored in `<data_dir>/cards.jsonl` (the
  newest 500 are kept) and logged as `card.shown {card_id, kind,
  agent, turn, title_chars, bytes, options}` with the pane id: metadata
  only. `GET /api/conversation` has a `card` item at that point: `text`
  is the title, `card_id`, `agent`, and `card` (the card as above;
  absent, with a text that says so, once the store no longer has it).
  A show refused because the app was not visible logs `card.refused
  {kind, turn, reason}` (`not_visible`, or `not_delivered` when the
  client went away between the check and the send).

## Phone notifications

Not part of `/ws`: the iOS app registers its APNs device token over
`POST /api/push/register` and the daemon sends system notifications for
events that need the user, whether or not a `/ws` client is attached.
The contract (routes, payload, when an alert is sent) is in
[`push.md`](push.md).

### Browser notifications

The web app shows each `push.notice` event of `GET /events` (the daemon's own
decision, [`push.md`](push.md#when-a-notification-is-sent)) with the browser's
`Notification`, unless a tab of it is in front. One with a `pending_id` waits for a
fresh `/api/state` and is dropped when that question is closed; an open one is
taken away when it closes. One without `needs_you` (a finish or a plan) is dropped when its `ts` is over 5 minutes before
the state's `now`. There is no service worker and no Web Push: browsers
refuse a service worker under the daemon's own certificate, so a closed page
hears nothing. `web/voice/notify.js` has the rules.

### Desktop notifications

Sheepdog.app uses the same `GET /events` stream for local macOS notifications;
there is no desktop push registration. It notifies for an answerable
`pending.created` (the title is the agent and the body is
`PendingAction.displaySummary`), a `herdr.transition` from `working` to `done`
or `idle` (`"<agent> finished."`), and a failed or unexpectedly closed voice
session (`voice.connect_error`, `voice.session_error`, `daemon.voice_error`,
`daemon.voice_provider_error`, or a `voice.closed` other than `shutdown`,
`replaced`, and `voice_off`). The voice wording comes from `LocalNotice`, so
it matches the phone's own notice text.

An event with `muted: true` (the agent's space is muted, [Attention](#attention))
does not become a notification.

The app asks for notification permission when the first such event arrives,
not at launch. Until the panel reports whether it is visible, the stand-in is
the voice state: while this Mac holds `/ws` and the client's existing
microphone speech detector (`core.mic.speaking`) says the user is talking,
the event does not become a notification. Clicking one runs
`herdr-app do mod.open --name sheepdog` through the same panel opener as the
menu.

The global shortcut is local to Sheepdog.app, not part of this protocol. It
uses Carbon's `RegisterEventHotKey` on Option+Space by default (Control+Space
and Control+Option+Space are the other fixed choices), with no Accessibility
permission. Key-down starts push-to-talk; a release at or after 300 ms ends
it, while a shorter release also toggles mute. The choice is stored in the
app's `UserDefaults` as `hotkey.shortcut`.

## Factory

The factory engine (`internal/factory`) serves HTTP routes alongside the
`/factory` board, whose files are public like `/voice`'s: it holds no data, and
off this computer it signs in with the browser's paired key or says how to pair
(`renewSession`). Per rule V1 in
[`factory/design.md`](factory/design.md#121-what-the-surfaces-read), the
Go structs returned by `internal/factory` and `internal/web/factory.go` are
the single source of truth for factory JSON shapes.

- **Paired device (`accessDevice`):** `GET /api/factory/projects`,
  `POST /api/factory/projects/{check,start,stop}` (`start` and `stop` refuse
  ticketless loopback with `403 proof_required`),
  `GET /api/factory/settings`, `GET` and `POST
  /api/factory/projects/{id}/settings` (a `POST` opens a setting's card and
  also needs a paired device),
  `GET /api/factory/projects/{id}/graph`, `GET /api/factory/projects/{id}/log`,
  `GET /api/factory/asks`, and `POST /api/factory/asks/{id}/answer` (refuses
  ticketless loopback with `403 proof_required` and mints an in-process
  `AnswerProof` for paired devices). `GET /api/factory/asks` also says `voice`:
  whether the voice is set up, so the page may offer a spoken answer.
- `GET /api/factory/agents` (`accessDevice`, read only) lists the agent
  programs the factory can launch (`claude`, `codex`, `agy`) as
  `{"agents":[{"cli","name","known","installed","signed_in","prompt_flag","install"}]}`,
  probed in herdr-core's shell and cached with the launches' probes for 2
  minutes. `known: false` means no probe could tell yet (it is asked again next
  time), not "not installed". The herdr-app panel's Welcome opens only an installed one.
- To tell a project, `POST /api/factory/projects/{id}/say` takes
  `{"text":"…"}` and returns `{"ok":true}` when it queues an instruction,
  including while stopped. It requires a paired-device identity and returns
  `403 proof_required` to ticketless loopback. It takes an exact project ID
  (`404` if unknown), refuses empty text or text over 1,000 characters with `400`, and
  refuses a finished project with `409 already_closed`.
- **Loopback only (`accessLoopback`):** `GET /api/factory/status`,
  `POST /api/factory/start`, `POST /api/factory/stop`,
  `POST /api/factory/setting` (opens a setting's card, saves nothing), and
  `POST /api/factory/report`.

`GET /api/state` includes `factory` when there are projects. Each entry has
`id`, `name`, `goal`, `state` (running, stopped or finished), and `counts`
(task counts by stage). The `goal` of a project that an assistant's plan
started is the plan's title, and `plan` is the plan's id (left out when no plan
gave the goal); a start with that title means the plan's whole goal. The entry also includes `folder` when known,
`coordinator_pane` when the coordinator has a live pane, and `alert` when
one is open. `blocked: true` marks a running project of which no agent works (its
coordinator is idle or gone) and whose alert (`no_pool`, `disk`,
`consent_prompt`, or `agents_down` for a signed-out coordinator) lets none
start: clients say that instead of running. The alert has `kind`, `cause`, and an optional `fix`. The
stopping alert wins, then the first `agents_down` alert by key, then the
first remaining alert by key. It also includes `goal_undelivered: true` when
a running project's current new goal has no queued or in-flight delivery and
no handling evidence in the current generation. The project view shares
`name`, `goal`, `plan`, `coordinator_pane`, `alert`, `blocked` and `goal_undelivered` with
this entry.
The name comes from the last
part of the folder path and falls back to the id when there is no folder.

Factory question cards include `factory` with `project` (the id), `kind`,
`task` when the ask is about a task, and `asked_by` (who opened it, such as
`coordinator` or `worker`). Their `agent` is the project name.
Graph tasks can include `run_role`, `run_cli` and `run_started_at` from
the live run (left out while the task is held, for example for quota),
`ended_at` on a done task (the time of the engine's last rule on it), plus `last_actor_decision` with `by`, `decision`, `at` and
`why` when available. It is the most recent nonempty decision for the task
by the coordinator or owner. `last_rule` and `last_decision` still carry
the engine's task rule and decision.

`factory.changed` carries `{project}` when the project gets a log line
or its `/api/state` entry changes. Clients can use it to refresh the
project state. Factory-quiet `herdr.transition` events carry `muted: true`.

See [`factory/design.md`](factory/design.md) §7.1 (asks, browser
enrolment, `AnswerProof`, and O32 no-quick-reply pushes) and §12.1 (views).

## Plans

Plans an assistant proposed (design 0019, section 6). All seven routes are
`accessDevice` and answer `503` when `plans.json` cannot be read. A refusal is
`{"code", "error"}`: `404 not_found`, `400 bad_choice` for an unknown `as` or a
`kind` that does not fit it, `409` for the others below. No event
carries a plan's words. `web.plan` logs the id and the `action`: `propose` when a new
plan arrives, `start` and `decline` with the device, `file_added` (with `bytes` and
`type`) and `file_removed`: read the list and the open plan again on it. A plan
that expires, or that is sent again while it waits, sends none.

- `GET /api/plans` returns `{"protocol":1,"plans":[…]}`, newest first, each with
  `id`, `source`, `folder`, `folder_name`, `title`, `state` (`waiting`,
  `starting`, `started`, `declined`, `expired`), `created_at` and `changed_at`.
  `source` is the daemon's own word for who sent it, never the sender's: `claude.ai`
  for an assistant on the web, `a program on this computer` with the `connection`
  `local`. Every card shows it, as "Plan from claude.ai".
  `repo` (`owner/name`, only when the plan names a GitHub repository): Start clones it into
  `folder`, or uses that folder when it holds the repository. Show both, outside the
  assistant's words.
  `GET /api/plans/{id}` adds `text`, `done_when`, `files`, `added` and `fingerprint`.
  Show the text whole and raw, with Start below it.
- `files` is the assistant's list of files the plan needs, at most 10:
  `[{"name","bytes"?,"sha256"?,"note"?}]`. These are the assistant's words, like the text.
  After Start the agent gets the `name` of an entry that a file was added for, among the assistant's
  words, as it gets `repo`; a `note` never reaches it.
- `added` is what is really there, in Sheepdog's words:
  `[{"n","name","bytes","sha256","type","by","connection"?,"for"?,"problem"?}]`. `by` is
  `person`, or `assistant` with its `connection`. `for` is the entry of `files` it was added
  for, counted from 1; an entry that no file is `for` is missing, and the plan can start without
  it. `problem` is a sentence to show: the file has another SHA-256, or without one another
  size, than the entry says. An assistant's own file (`by` is `assistant`) always has the listed size and
  SHA-256, or it is not taken; its `name` is neutral (`file-2.md` for entry 2), and `for` says which entry it is ([gateway/README.md](../../gateway/README.md#files)); `file_added` then has `by` and no `bytes`, and
  `error` when it was refused.
- `POST /api/plans/{id}/files?for=N` adds one file: `multipart/form-data` with a `file` field, as
  for [attachments](#attachments), and also ZIP. Leave `for` out for a file that is not on the list.
  At most 20 MB for one file, and 20 files with 50 MB for one plan. It answers `201` with the plan,
  whose `fingerprint` is new. A card that shows this answer may keep what the person picked when their own
  file is all that changed; any other change needs a new look before Start. No answer does not mean that it
  is not there: read the plan, and compare `sha256` and `for`, before you send it again. Only a paired device may, as for start,
  only while [`web.shell`](../../docs/config.md) is on (else `403`), and only while the plan is `waiting`
  (else `409 already_closed`). Also `409 file_there` (the entry has its file: remove that first),
  `409 too_many_files`, `413 too_large`, `400 bad_file`, and `415` for another type.
  An upload has 15 minutes (20 MB at 200 kbit/s), then `408`. When it is complete, the device, its
  sign-in, the switch and the plan are checked again: one that was removed meanwhile gets `401`.
  The daemon stores the file as it is, in `<data_dir>/plan-files/<plan id>/` (folder 0700,
  file 0600, name cleaned as for attachments; a ZIP ends in `.zip` unless it is a `.docx`, `.xlsx`
  or `.pptx`), and never unpacks, shows or runs it. No route reads it back.
- `DELETE /api/plans/{id}/files/{n}` removes the file with that `n` and answers with the plan, under
  the same conditions. An `n` is never used again in its plan.
- After Start the agent gets the absolute paths, below the plan's words. The files are deleted when the plan is
  declined or expires, and 7 days after it started.
- `POST /api/plans/{id}/check` runs the start checks. Call it only when the person
  opens the card: it returns `{"recommend":"factory"|"agent","reason","fix"?,"results"?}`.
  A full disk is a warning named `disk`, and recommends an agent. When the folder
  is the home folder, `reason` first says so, and that the agent gets a space of
  its own. For a `repo` that is not there yet the start checks cannot run: it recommends an agent and says so.
- `POST /api/plans/{id}/start` takes `{"fingerprint","files"?,"as":"factory"|"agent","kind"?,"again"?,"repo"?}`
  and returns the plan with its `project` or `pane_id`. Only a paired device may:
  this computer itself gets `403 proof_required`. `plan_changed` means another text
  or other added files than the ones shown, `project_running` that the folder's project is not finished,
  `files_not_shown` that `files`, how many `added` files the card showed (left out for none), is not how many there are,
  so the person may not have seen them: the app must show them,
  `file_changed` that the added file named in `error` is gone from the computer or was changed there,
  `already_closed` that the plan is no longer waiting. `repo` is the plan's own, sent back by a client
  that shows it: without it `repo_not_shown`. The clone comes first and may take 5 minutes, so wait 7 for
  the answer. `repo_not_ready` means that it failed,
  that something else is in its folder, or, for the factory, that the person has not trusted the folder in Claude yet
  or that `gh` could not say whether they may push; `error` is a sentence to show, and the next start clones nothing again. `start_unclear` means the
  daemon stopped during an earlier start: ask the person to look, then send
  `"again": true`. A failed start leaves the plan as it was.
- `POST /api/plans/{id}/decline` ends it. Only a paired device may, as for start.

## Projects

Feature `projects`, listed while the daemon can read its records of projects; without it
these routes answer 503. A project is one conversation with a lead, the user's own agent, and its
threads (design [0026](../design/0026-projects.md)); a factory project is something else
(*Factory*). The structs and constants in `internal/projects/types.go` are the source of
truth for every shape, limit and code below, and `internal/projects/testdata/` has a
sample of each, which the clients' tests read too.

Each `{id}` route is below `/api/projects`. Reading is `accessDevice`. An act needs a paired
device: this computer itself gets `403 proof_required`.

| Route | Body | Answer |
|---|---|---|
| `GET /api/projects` | | `{"projects":[Head],"archived":[Head]}`, each the newest first |
| `POST /api/projects` | `{"folder"` or `"new_folder"` (*Folders*)`,"goal"?,"name"?,"kind"?,"model"?,"effort"?}` | `201` Head |
| `GET /{id}` | | View |
| `GET /{id}/chat?rev=&from=&before=` | | one chat over all leads, as *Agent window: the chat* |
| `GET /{id}/chat/image?ref=` | | a picture of it |
| `POST /{id}/say` | `{"text"}` | `{"kind":"sent"\|"held","included":2}`: `held` is the lead's *Held message*, `included` the reports that went with it. `"started":true`: it was the first message |
| `POST /{id}/stop` | `{}` | View with `stop`: Stop all |
| `POST /{id}/continue` | `{}` | View |
| `POST /{id}/lead` | `{"how":"reopen"\|"fresh"}` | View |
| `POST /{id}/settings` | `{"name"?,"at_once"?}` | View |
| `POST /{id}/archive` | `{"on":true}` | View |
| `POST /{id}/opened` | `{"ready_at"}`, as the Head had it | View with `opened`. For another `ready_at` nothing changes. An older daemon has no such route: `404` |
| `POST /{id}/decisions/{n}` | `{"option":0}`, `{"text"}` or `{"dismiss":true}` | View; options count from 0 |
| `POST /{id}/suggestions/{n}/start` | `{"items":["s4","s5"]}`, 1 to 3 of the card `n` | View: each item has its `run`, `failed` or `blocked`. One that did not start is no error |
| `POST /{id}/notes` | `{"text","pinned"?}` | View |
| `POST /{id}/notes/{n}` | `{"pinned":true}` | View |
| `DELETE /{id}/notes/{n}` | | View, also when the note is gone |
| `POST /{id}/threads/{t}/stop` and `/close` | `{}` | View. A thread whose turn was not seen to end keeps its status |
| `POST /api/projects/report` | Command | Reply. This computer only: `sheepdog project` of an agent, which its `key` names |

- **A refusal** is `{"code","error","fix"?}`: show `error`, then `fix`. `projects.Status` has each
  code's status. A refused command is `200` with `{"ok":false,"code","why","fix"?}`.
- **Head** has `line`, the status line to show as it is, `line_kind`, what it is about, for the sign beside it
  (`needs_you`, `stopped`, `held`, `gone`, `failed`, `working`, `ready`; take an unknown one for `working`), and `hold` (`""`, `stopped`, `restart`,
  `quota`, `unsure`). Offer Continue while `hold` is set or `waiting.why` of the View is `owner`, and Open again and Fresh
  lead while `lead.state` is `gone`. `"unreadable":true`, else left out: the record could not be read, and
  the View is `500 record`. Each of these is left out when there is nothing to say: `open_decision`, the oldest open
  decision, which a list may answer in place; `say`, one sentence of the lead on where the project stands; `ready_at`,
  when everything was done (absent while anything is open, waits or is on hold); `opened`, true once the person opened it since `ready_at` on any of their devices (`head-opened.json`); `hold_until`, with `hold` `quota`, when
  the quota starts again if the program said so. `head-ready.json` and `head-quota.json` have the last two.
  `question_ids` and `results`, the number of threads with a result, are always there. Left out when empty: `asks`, who
  asks the oldest thing that needs the person (`title` is `""` for the `role` `lead`; without
  `question_id` it is `open_decision`); `line_run`, the one thread `line` names; `steps`, `{"done","of"}` over the open threads;
  `left_out`, how many things the results since the person last wrote name as not done.
- **Not started.** With the feature `project-goal-optional` a project needs no `goal`; without the feature an empty one
  is refused. Nothing runs then, and its Head has `"not_started":true`, else left out, with `line` "Not started",
  `line_kind` `ready`, `lead.state` `idle` and no `pane_id`; its chat is empty. The first message (`say`) is its goal, with a goal's
  limit, and its answer waits until the lead is started, as that of creating one does: `{"kind":"held","included":0,"started":true}`.
  No held message goes with it: the words are `goal` of the View from then on. When the lead cannot be
  started the refusal says why, the project has not started, and `draft` of the View, else left out, has the words to send
  again, also after a restart of the daemon in between. Send them with a new `Idempotency-Key`, since an error is replayed too. Until the
  first message, `/lead` is `409 not_started`, and `/stop` and `/continue` change nothing. `view-not-started.json` is a sample.
- **The order of a list**, with the feature `project-suggest`: `group` of the Head is `you`, `working` or `rest`. Show them in
  that order; in `you` those with `line_kind` `needs_you` first; in `you` and `rest` the latest `last_at` first; `working` as the
  daemon sends it. `suggested` is how many threads can be started, while `line` says so. Without `group` take `needs_you`, `gone`
  and `held` (but not with `hold` `quota`) for `you`, and `working` for `working`. `states.json` has one Head for each line.
- **Suggested threads**, with the same feature. `suggestions` of the View are cards, the oldest first, at most five; a card
  comes when the lead's turn is over. Of an item, `title` and `line` are for the person, and `brief`, `points` and `files` are what the
  thread will get, word for word. `files` are what it changes only with `write`; without, it may change nothing and they are to look at. `begin`: tick it at first, in order and up to `room`, unless it is `blocked`. `room` is how many more can
  start now, `room_say` says so when that is less than the rows left, `blocked` of the card why none can, `blocked` of an item why
  that one cannot. `run` is the thread it became, `by` `owner` or `lead`; `failed`, `{"at","code","why"}`, the last try, and it can be
  started again. `copy`: it works in its own copy of the folder, without changes that are not committed. `old`: only to read.
  A card stands after the lead's last words before the first message that is later than `at`; `cards.json` has the cases. Do not draw
  the events `suggested` and `unstarted`, nor a `started` with a `suggestion`: the card shows them. A `suggested` whose
  `card` is not in the View any more shows its `say`.
- **The start of a suggestion** needs the person's tap on a paired device. One tap is one request: an item that runs
  already stays as it is and is no error, so two devices cannot start it twice. When no answer came, do not send again: read the View.
  `card_old` (409): a newer card, a fresh lead or 24 hours made it old. `unknown_item` (404): no such card or item. `view-suggested.json`
  and `view-suggested-started.json` are before and after.
- **View** is Head and the rest of the page. `question_ids`, and `question_id` of a thread, are ids of
  `questions` in `/api/state`: draw that card. `status` of a thread is `starting`, `working`, `waiting`, `asked`,
  `blocked`, `returned`, `silent`, `stopped`, `failed` or `closed`. `result` is the thread's word, `checked` the
  lead's, and `facts` in `result` what code found; a path that is not in `facts`, or `git` null, was not
  looked at. `by` is `owner` or a run's id. `ended_by` of a thread is `owner` or `lead`, left out when neither stopped or closed it
  or it is not known; `suggestion` is the row it came from. A decision may have a `reason`, why the lead asks,
  and an `answer`, which is given and waits in the lead's held message: show it as answered. It is gone again when the
  message is taken back. `waiting.why` `message`: an unsent message of the person goes first. `stop` has the `roles`
  of the runs it names, run to `lead` or `thread`; while `done` is below `of`, Stop all still runs and its lists are not
  full. An event `included` has the number of reports in `count`.
- **What an event knows**, each absent when it is not known and in every event of an older daemon: `text`, what the lead
  wrote, and `answers`, the `n` of the `asked` it answers (`told`); `decision`, the `n` of the decision (`decision`,
  `decided`); `by`, `owner`, the lead's run or the thread's own when its agent ended (`stopped`, `closed`; of a `started` with a
  `suggestion`, who took it up); `card` of `suggested`; `suggestion` of `started` and `unstarted`; `device`, the
  name of the device the person answered on (`decided`). Show them, and never take one for an approval. `events.json` has
  the words of each row.
- **The chat** goes over all leads, and over what a lead wrote before `/clear`. `line` is the number of the record times
  2^40 plus the line in it, and `id`, `ref` and `rev` begin with `<number>~`. A client needs to know neither. `more` is
  also true while an earlier record exists.
- **Rows.** `events` stand between the chat's items by time. The chat keeps its order; an item without `at`, or with
  an earlier one than the item before, has that one's time. An event comes after every item of its own
  second, and events of one second go by `n`. While `more` is true, leave out the events before the chat's first
  time. An unknown `kind` shows its `say`. `rows.json` has the cases.
- **`/api/state`** has `projects`, the Heads that are not archived, and `project` on each agent of one:
  `{"id","role":"lead"|"thread","thread"?}`.
- **`project.changed {project}`** in the event log: read the View again, at most once a second. It has no words,
  nor have `project.command` and `project.delivery`.
- **A push** of the kind `project` has the project's id in `sheepdog.project` and the lead's pane in `pane_id`:
  open the project; an app that does not know projects opens the lead. `push.json` is one.

## Voice calls

Feature `voice-call`. The person's call is put through to an agent that has a voice of its own (design
[0027](../design/0027-voice-transfer.md)); the front desk, the voice of the rest of this page,
is on hold meanwhile. The structs and constants in `internal/voicecall/types.go` are the
source of truth for every shape, limit, reason and sentence below, and
`internal/voicecall/testdata/voicecall/` has a sample of each, which the clients' tests read too.

| Route | Body | Answer |
|---|---|---|
| `POST /api/agents/{pane_id}/call` | | `202` with the call, in state `ringing`. Same access as `/ws`, and only for the client that holds the voice |
| `POST /api/call/end` | `{"id"}` | `{"ok":true}`, also for a call that is over. Any paired device |

- **Who.** To start a call and to agree, a paired device: this computer itself gets `403` with the
  reason `proof_required`, for an agent on it could do it too. A pane that is not there is `404`.
- **A refusal** is `409 {"reason","error"}`: show `error`, also for a reason you do not know. The reasons are `agree_first` (show the
  agreement), `no_line` and `other_computer` (the agent cannot), `in_call`, `question_open`, `no_voice`
  (this client does not hold the voice: connect it, then ask again), `not_supported`, `typing` (unsent
  words stand in the agent's terminal) and `not_ready` (its screen cannot be read now).
- **The client says that it knows calls** with `"features":["voice-call"]` in its `client-ready`. To one
  that does not, and to one that is not a paired device, no `call` is sent, and a call that is on ends when it takes the voice.
  `bot-ready` lists `voice-call` only to a client that gets `call`: with it, wait for the first `call` before you send
  sound; without it, send at once. `/api/hello` lists what the daemon has, whoever asks.
- **Sentences** (`error`, `why`, `text`) are shown unchanged. A client chooses only its button by the `reason`.
- **`call {call}`** (daemon → client) comes on every change, and once after `bot-ready` when a
  client attaches:

  | `state` | Means |
  |---|---|
  | `desk` | The front desk has the voice. Without an `id` there is nothing to tell. With one a call has ended: `reason`, and `text`, a sentence to show as it is until it is read; no `text`, nothing to show |
  | `ringing` | The agent is being reached: **Cancel** is `POST /api/call/end`. The front desk may finish a sentence first, for at most 4 s; then it takes at most 5 s |
  | `on` | The person talks with the agent |
  | `waiting` | The call is on and its client is away. Seen only by others; a client that attaches within 30 s gets `on` |
  | `agree` | No call and no state of one: the person asked for this agent by voice, and must agree on the screen first |

  `since` is the start of the ringing, then the time the agent answered, which `waiting` does not change,
  and at the desk the end. With `can_interrupt` false the agent listens only when it has finished speaking.

  ```json
  {"type":"client-ready","protocol":1,"client":{"name":"sheepdog-ios","version":"0.3.0 (20)","platform":"ios"},"features":["voice-call"]}
  {"type":"call","call":{"state":"desk","can_interrupt":false}}
  {"type":"call","call":{"id":"c7f3a91b2","pane_id":"w3:p6","spoken":"blog","state":"on","since":"2027-01-02T09:02:00Z","can_interrupt":false}}
  {"type":"call","call":{"id":"c7f3a91b2","pane_id":"w3:p6","spoken":"blog","state":"desk","since":"2027-01-02T09:06:00Z","can_interrupt":false,"reason":"hung_up","text":"The blog agent hung up."}}
  ```

- **Reasons of an end:** `back` (the button, and Cancel), `hung_up`, `agent_ended`, `no_answer` (ringing
  failed: offer **Try again**), `changed`, `offline`, `replaced`, `idle`, `switched_off`, `restarted`, `failed`.
  A daemon that was killed cannot send `restarted`: a client that had a call and, after it
  reconnects, gets a `desk` without that call's `id` shows "The call ended because Sheepdog restarted."
- **Sound** is as always: 16 kHz up, 24 kHz down, `mute`, `silence`, `speaking`, `playback` and `flush` as they
  are. A browser whose `ping` does not say `"aec":"true"` is not heard while it plays. After an end that the
  person did not choose, their sound is dropped until `speaking` is off, for at most 3 s. From `on` until `desk` the playback buffer has a profile of its own: start 250 ms, cap 800 ms.
- **`/api/state`** has `call` on each agent of a kind with a voice: `{"can":true,"voice":"own"}`, or
  `{"can":false,"reason":"no_line","why":"…"}`: the button is dimmed and a tap shows `why`; `reason` is a refusal's
  (`no_line`, `other_computer`, `question_open`) and says what to offer. No `call`: show nothing.
  `"voice":"sheepdog"` is kept for later. Before the person agreed every such agent of this computer has
  `"can":true`: the tap leads to `agree_first`. After that the agents that were started before say why they cannot.
- **`/api/settings`** has `voice_calls`: `{"on":false}`, or `{"on":true,"at","device"}` with the time and the
  device that agreed. `PUT` takes `{"voice_calls":true}` after the person agreed on the screen, or `false`,
  which ends a call and is open to this computer too.
- **Meanwhile** the front desk says nothing. A question of the called agent is in `questions` as always, without a
  push: show its card quietly. Other agents' questions are in `questions` and come as pushes: show them, make no sound.
  A typed line still gets its answer as a `transcript`, never as sound. `PUT /api/voice/provider` is `409`.
- **`voice.call`** in the event log is metadata only: never sound, words, or a `text`.

## Demo

`GET /api/state` has `demo: true` in `sheepdog demo` without a voice key, and only there: `/voice`
then says which card to tap, and has no Talk button, no text field, no invitation to connect an
assistant, and no way to Setup, to herdr's spaces or to a new factory project. The scripted agents begin at the first `GET /voice` or `GET /voice/`.

## Assistants

`GET /api/state` has `mcp_url`, the address Claude Code on this computer asks (its port is the
daemon's; a page behind an SSH tunnel has another), and `mcp_invite` while the web app may invite
the person to connect one. `POST /api/assistants/not-now` with `{}` ends that for every browser.

Assistants on the web that may ask this computer (design 0019). These routes take a paired
device, or this computer through the setup page's check (`Host`, `Origin`, JSON). `503` has a
`code`: `off` (`assistants.gateway_url` is empty), `files_damaged` (its files cannot be read or written: see the log), `gateway_away`,
`gateway_refused` or `key_refused`. `web.assistants` logs the action, never a link.
Its action `connected`, with the `assistant`, means a new connection: read the list again. Paired
phones get a push too ([push.md](push.md)).

- `GET /api/assistants` returns `{"protocol":1,"computer","host","offers","linked","problem"?,"connections":[{"id","assistant","since"}],"request"?}`.
  `computer` is this computer's name as the sign-in page shows it, `host` the gateway's.
  `offers` are the assistants a page may show, such as `["claude","grok","muse","chatgpt","gemini"]`.
  `request` is the open sign-in: `assistant`, `opened_at` and `ended`, the
  gateway's word for how it ended.
- `POST /api/assistants/open` takes `{"assistant"}`, one of `offers`, and returns `{"link"}`, which works
  once: open it in the browser where the person uses the assistant. `429 too_many`: 10 were opened in 15 minutes.
- `DELETE /api/assistants/{id}` disconnects, here at once, and declines the plans of that connection that
  still wait (a `web.plan` for each). `500`: not saved yet, the daemon keeps trying.

## Non-goals

No compression, no multiple clients, no more than one agent window per client, no client-side resampling contract
beyond "send 16 kHz PCM16 mono", no timestamps in frames. Never put the
port on the open internet: off this computer it is TLS and paired
devices only (*Transport*, *Auth*), but it is meant for a private network
(a LAN you trust, or a tailnet).
