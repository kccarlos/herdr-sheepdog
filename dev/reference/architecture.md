# Architecture

Reference · Current; the package names are checked by `internal/docscheck` · Package sentences checked against the package comments 2026-12-21

A map, not a manual: find your row, open that package, and read its package
comment and the files the row names. How things must behave is in the
[contracts](#contracts). Where this page and [`roles.md`](roles.md) differ,
`roles.md` is the intent. The iPhone, iPad and Mac app has its own page,
[app-architecture.md](app-architecture.md): audio, voice detection, the
terminal surface and the remote screen are there.

## The three layers

| Layer | Owns | Never does |
|---|---|---|
| Voice model (Gemini Live or GPT-Live) | hearing, speaking, turn-taking; two tools: `to_supervisor(text)` relays the user's words verbatim, `stop()` runs the stop procedure | name an agent, touch herdr, hold task state, plan work |
| Supervisor and its orchestrator (the daemon) | state, the pending action, event routing, every model call that is not voice | speak; bypass a worker's approval gate (the one rail: `send_keys` only on the user's words, from the prompt's options) |
| Workers (herdr panes) | changing code; their own approval prompts | |

The voice session lives in the daemon: a browser or the app is an audio pipe.

## How a request flows

- **The user speaks.** `/ws` (`internal/web/ws.go`) → the voice session
  (`internal/voice/gemini` or `gptlive`, behind `voice.Switcher`) → the
  model calls `to_supervisor` → `internal/supervisor/utterance.go`: a code
  fast path (`fastpath.go`) or one orchestrator turn (`internal/brain`), whose
  tools act through the supervisor → the reply goes back as the tool result, or
  as a push when it is late (`reply.go`).
- **A worker blocks or finishes.** The `Watcher` in `internal/herdr` turns
  herdr's events into a `Transition` → the supervisor's `transitions.go` updates
  `internal/state` → `announce.go` runs an announce turn and picks the one line and its urgency →
  a voice push, and `notify.go` → `internal/push` for the phone.
  `POST /api/herdr/event` is a second way in to the same `Watcher`.
- **The user taps or types.** A route in `internal/web` → the supervisor.
  `/api/pending/answer` runs the same rail as speech; `/api/turn` is a typed
  utterance.
- **The factory.** `internal/factory`'s `Engine` loops: observe
  (`world`), decide (`flow`, pure), act (`world`). Its questions reach the
  user as `fask-` cards through the supervisor.
- **Everything is logged** to `internal/eventlog`, which feeds `/events` (SSE),
  `/debug`, the conversation history and the scorecard.

## Contracts

| Contract | Page | Code |
|---|---|---|
| Who decides and says what; the one rail; stop; pushes | [roles.md](roles.md) | `internal/supervisor`, `internal/brain` |
| `/ws`, the HTTP routes, auth | [ws-contract.md](ws-contract.md) | `internal/voice/wsproto`, `internal/web` |
| `/term` | [term-contract.md](term-contract.md) | `internal/termproto` |
| Timing and collisions | [timelines.md](timelines.md) | `internal/supervisor`, `internal/voice` |
| Phone notifications | [push.md](push.md) | `internal/push`, `relay/` |
| The factory engine | [factory/design.md](factory/design.md) | `internal/factory/flow` |
| Pairing, keys, threat model | [0008-security.md](../design/0008-security.md) | `internal/web`, `internal/pair` |
| herdr's protocol | [vendors/herdr-protocol.md](vendors/herdr-protocol.md) | `internal/herdr/conformance` runs one set of scenarios on both herdr backends |

## Smallest test for your change

| You changed | Run |
|---|---|
| one Go package | `go test -race ./internal/<name>/...` |
| a prompt or the orchestrator | `go test -race ./prompts ./internal/brain/... ./internal/supervisor`, then `make eval` (read [eval/README.md](../eval/README.md) first) |
| a wire message | `go test ./internal/voice/wsproto ./internal/termproto ./internal/docscheck`, and the app's mirror |
| `web/` pages | `make test-web` |
| the panel, `mods/sheepdog` | `make test-panel`; `make sync-layout` refreshes the gallery copies |
| Markdown, a new package | `go test ./internal/docscheck` |
| the app | [testing.md](../guides/testing.md#the-app-ios) |

What to run before a change is done is in [testing.md](../guides/testing.md).

## Package map

A nested package is named in its parent's row.

**Starting and wiring**

| Package | Owns |
|---|---|
| `cmd/sheepdog` | Flags, the user's subcommands ([commands.md](../../docs/commands.md)), the `sheepdog dev` commands, and wiring into `internal/app`. |
| `internal/app` | Assembles the daemon (config, log, state, herdr, orchestrator, factory, supervisor, voice, web) and owns start and shutdown; `backend.go` picks the herdr backend. |
| `internal/config` | `config.toml`, the `SHEEPDOG_*` overrides and `--env-file` ([config.md](../../docs/config.md)). |
| `internal/daemon` | The pid file, the lock, the runtime log and the single-instance rule. |
| `internal/service` | `sheepdog service`: the launchd agent or systemd user unit. |
| `internal/update` | The release check, `sheepdog update` and the restart into a replaced binary ([update.md](update.md)). |
| `internal/onboard` | The checks behind `init`, `setup` and `doctor`, each a `Result` with a one-line fix; the env-file writer; the panel and layout install. |
| `internal/identity` | The daemon id, made once, and the computer's name. |
| `internal/pair` | The pairing link and its QR forms. The one-time code is never logged. |
| `internal/style` | How the command looks at a person's terminal, and when it stays plain ([0028](../design/0028-cli-look.md)). |
| `internal/demo` | `sheepdog demo`: a daemon over a mock herdr with three scripted workers. |

**The voice and the orchestrator**

| Package | Owns |
|---|---|
| `internal/voice` | The provider-neutral session contract, and `Switcher`, which changes provider at runtime. `internal/voice/gemini` and `internal/voice/gptlive` implement it; `internal/voice/wsproto` holds the `/ws` messages, `internal/voice/audiotiming` measures how bursty audio arrives, `internal/voice/wav` reads and writes WAV, `internal/voice/fakevoice` is `--voice=fake`, `internal/voice/echotools` is a test double. |
| `internal/voicecall` | A voice call put through to an agent that has its own voice ([0027](../design/0027-voice-transfer.md)): the contract (`types.go`) and its samples (`testdata/`), the one call's state (`exchange.go`), and the bridge that is agy's microphone and speaker (`bridge.go`, `line.go`, `protocol.go`), which lets only the agent's own process in (`owner.go`). `internal/voicecall/fakeagy` stands in for agy in tests. `internal/supervisor/call.go` checks the agent and presses the key, `internal/web/call.go` has the routes and the sound. |
| `internal/brain` | The orchestrator: the turn loop, its tools, the `send_keys` rail, the context window and its compaction, failover, and the adapters for Gemini, Vertex, Anthropic and OpenAI-compatible providers. `internal/brain/braintest` holds the scripted model. |
| `internal/supervisor` | The coordinator, the only part that acts on the user's agents (the factory drives its own), and the orchestrator's `Host`. One file per job: `utterance.go`, `transitions.go` (where a worker's block or finish enters), `announce.go`, `pending.go`, `displaced.go` (which question a yes may answer: the approval rail), `stop.go`, `heldmessage.go` (what waits until an agent is done), `ownwords.go` (an answer in the user's own words), `spawn.go`, `investigate.go`, `reset.go`. |
| `internal/cli` | Read-only `codex` and `claude` runs, for `run_cli` and investigations, and what is left of the Claude subscription (`usage.go`) and, from Codex's own records, of the Codex plan (`codexusage.go`), and through CodexBar of Antigravity's (`agyusage.go`, whose parser the factory's pools use too). |
| `internal/workerlog` | Reads the new part of a worker's own transcript into a digest and a title, the shell command or the edits it waits with, and the steps it lists for itself (`plan.go`), and what it left running (`running.go`). For the user's own screens: its last message whole, and the conversation page by page (`chat.go`, `chat_formats.go`), and the search in it (`search.go`), and the list of earlier conversations (`earlier.go`). |
| `internal/sqlitefile` | Reads the rows of a table from another program's SQLite file, for `internal/workerlog` (Grok Build 2 keeps its sessions in one). Read only, no SQL. |
| `internal/prose` | Text helpers: what goes into a model, and what may be said aloud (`Spoken`). |
| `internal/lang` | The language setting and the one line both models get about it. |
| `prompts/` | The embedded prompts (`assistant.md`, `USER.md`, `svp/`) and the override `Loader`. |

**Agents and state**

| Package | Owns |
|---|---|
| `internal/herdr` | The `Backend` interface the daemon holds, the old herdr's socket client, and the `Watcher` (deduplicated, debounced transitions). `internal/herdr/conformance` is the shared backend suite, `internal/herdr/herdrtest` a fake server. |
| `internal/herdrcore` | The herdr-core backend over `internal/hc` ([0011](../design/0011-herdr-core-backend.md)). |
| `internal/hc` | The herdr-core JSON-RPC client; `internal/hc/hctest` is a fake core. |
| `internal/state` | The persisted table: a row per pane, `Questions` (one open question per pane), the single pending action, session bookkeeping. |
| `internal/attention` | Needs you, Working or Done; unread, pinned and muted; what was put off or put away (`later.go`); the list order the phone and the panel share. |
| `internal/awake` | The setting "Keep the computer awake while agents work": one child process that holds off idle sleep and ends with the daemon. |
| `internal/procprio` | Runs workers and sub-agents at low OS priority, so live audio keeps the fast cores. |
| `internal/factory` | The factory engine and its views ([design](factory/design.md)): `internal/factory/flow` is the pure records and rule tables, `internal/factory/world` runs git, `gh`, `hc` and the agent CLIs. |
| `internal/plans` | Assistants' plans that wait for the person's Start or Decline ([0019](../design/0019-connect-assistants.md)): limits, cleaning, expiry, `plans.json`, and the files that come with a plan (`files.go`, `plan-files/`), and the clone of a repository that a plan names (`repo.go`). A waiting plan goes nowhere. |
| `internal/projects` | Projects, one conversation with a lead and its threads ([0026](../design/0026-projects.md)): the contract (`types.go`) and its samples (`testdata/`), the record and every rule (`engine.go`, `commands.go` for the agents, `owner.go` for the owner, `wake.go` for what is typed) and every text (`texts.go`). `internal/supervisor/projects.go` is its `Host`, `internal/web/projects.go` has the routes, `internal/app` joins them. |

**Serving clients**

| Package | Owns |
|---|---|
| `internal/web` | The pages, the JSON API, `/ws`, `/events`, `/term`, TLS, tickets and the loopback rules; a file per route family. |
| `internal/mcp` | What an assistant may ask or propose over MCP ([0019](../design/0019-connect-assistants.md)): the tool list, the `Sheepdog` interface that is all a tool can reach, and the stateless HTTP handler. Only this package imports the vendor SDK. `internal/web` serves it at `POST /mcp` to this computer; `internal/app/assistant.go` decides what the tools say; a plan goes to `plans.Inbox` and nowhere else. |
| `internal/gateway` | The computer's end of the link to the gateway for assistants on the web ([0019](../design/0019-connect-assistants.md)): its key, the proof, its own list of connections, without which it does not dial, the redial, also after sleep, the daemon's own limits, opening a sign-in, and Disconnect. A question reaches the `internal/mcp` tools and nothing else; a file that an assistant sends for its own plan goes to `internal/web/plan_files.go` (`files.go`). With no line in the config it is the shared gateway, and `assistants.gateway_url = ""` turns it off; `internal/web/assistants.go` has its routes. The frames are in [gateway/README.md](../../gateway/README.md). |
| `internal/termproto` | The `/term` wire format. |
| `internal/presence` | Whether somebody is at this computer now: here, away or unknown. Asked only while a notification waits for it. |
| `internal/push` | The phone registry and the two senders, the relay and direct APNs; which alerts wait (`hold.go`) and which questions are settled (`settled.go`). |
| `internal/edit` | The change that a question of an agent is about: which waiting call the screen shows, its name (a keyed hash), and how it looks, with what looks like a key hidden ([the edit](ws-contract.md#the-edit)). |
| `internal/files` | The read-only file browser and its rails ([0014](../design/0014-file-browser.md)). |
| `internal/fsaccess` | Tests folder access without blocking on a macOS permission prompt. |
| `internal/feedback` | The user's feedback marks: the 30 s snapshot and its diagnosis. |
| `internal/panelsync`, `internal/modcopy` | Keep the installed panel in step with the binary; make the gallery's copies of the panel. |
| `web/voice`, `web/debug`, `web/setup`, `web/factory`, `web/projects` | Embedded plain-JS pages; the logic is in modules without the DOM, tested with `node --test`. In `web/voice`, `app.js` holds the call, the sign-in and the answers, `model.js` works out what shows, `screens.js` makes the HTML and `ui.js` puts it on the page. A voice call to an agent is `call.js`, its rules, the pause of the microphone above all, and `callui.js`, the page; `decisions.js` has the projects' decisions that wait beside it, `background.js` has what an agent left running (the bar, the list, one entry), `limit.js` the words and the card of a usage limit, `outbox.js` has the messages that wait for a computer that does not answer ([the rules](app-architecture.md#messages-that-wait)), `find.js` is find in an agent's chat, whose older pages `chat.js` reads, and `calltabs.js` lets the projects page, which cannot hold a call, show the one of another tab (`web/projects/callbar.js`). `/voice?dev=1` is the test page the scripts use, on the same `app.js`. In `web/projects`, `rows.js` puts a project's events between the words of its lead (the chat is `web/voice/chat.js`), `links.js` makes the names of threads in its words links (the cases, which the app shares, are `internal/projects/testdata/links.json`), `view.js` makes the HTML, `say.js` has your words to a thread that ended: the line and the field at the foot (the cases, which the app shares, are `internal/projects/testdata/thread-foot.json`), its drafts, and what became of a message, which `threadfield.js` draws and sends, `tray.js` has the files that go with a message to the lead, `detail.js` draws the thread or brief that is open beside the conversation or in its place and keeps the line you read when the width changes, and `app.js` has the address, the focus and the columns, reads, sends and draws. |
| `mods/sheepdog` | The herdr-app panel ([0012](../design/0012-desktop-client.md)): `net/` talks to the daemon, `model/` is pure, `ui/` draws with `gpui-kit` and `gpui-base`, and only `main.js` imports `herdr`. It never opens `/ws`: a second client would replace the phone. |
| root package | `panel.go` embeds the panel and the layout; `gallery.go` lists the gallery copies. |
| `sheepdog-layout`, `gallery/factory` | Gallery listings with copies made from `mods/sheepdog`: edit the source, then `make sync-layout`. |

**The log and measuring**

| Package | Owns |
|---|---|
| `internal/logging` | The `Logger` interface every component logs through. |
| `internal/eventlog` | The append-only JSONL log: day files, ring, SSE fan-out, resume by id. |
| `internal/redact` | Removes secrets from logs, events and doctor reports, and from a screen a person wants to report (`Screen`: much wider rules, for what looks like a secret or an address, also over two rows). |
| `internal/observe` | Watches the log off the main path: `turn.latency` and the watchdog. |
| `internal/ctxcap` | What each model was given, for `/debug`. |
| `internal/scorecard`, `internal/earmetrics`, `internal/northstar` | Read-only metrics over recorded logs ([scorecard.md](scorecard.md)). |
| `internal/eval` | `sheepdog eval`: the conversation sets, offline and live; `internal/eval/gen` expands them. |
| `internal/bench` | `sheepdog bench` ([bench.md](bench.md)): `internal/bench/speech`, `internal/bench/voiceclient` (a phone emulator), `internal/bench/world` (scripted workers), `internal/bench/tier3` (real agents), `internal/bench/pcm`. |
| `internal/audioe2e` | `sheepdog audio-e2e`: spoken scenarios into a running daemon. |
| `internal/inject` | Fake herdr events, for `/debug` and tests. |
| `internal/docscheck` | The checks on the docs and the shape of the code; tests only. |

## Context capture

The Context tab of `/debug` shows what each model was given. The orchestrator's
side is the exact request (`internal/brain/capture.go`), also kept in
`<data_dir>/brain/<run>.requests.jsonl`. The voice's side is
**reconstructed** from what the daemon sent, because both providers keep the
context on their servers: their compression and truncation, and what a resumed
session still holds, cannot be seen. Token counts are estimates. Link ids
(`internal/ctxcap/links.go`) tie a piece in one pane to the other. The API is
in `internal/web/context.go`.

## Observers

`internal/observe` reads a lossy tap of the log, so it can never slow the main
path; what does not fit is counted in `observe.dropped`. Its limits are
constants on purpose, not config.

### Event ids

`utterance_id` names one user utterance, from the relay to the playback of the
reply; `turn_id` names one orchestrator turn, unique across daemon runs. An
emitter sets them as payload keys and `internal/eventlog` lifts them to the top
of the line. Join events by these, not by time. Older lines have neither.

### turn.latency

One line per utterance: the wait from the user's last word to the first audio
of the answer, cut into segments. `internal/observe/latency.go` defines them;
`sheepdog dev scorecard` prints them.

### Watchdog

Checks the orchestrator, the push queue, herdr and the voice, and logs
`daemon.heartbeat_missed` and `daemon.heartbeat_ok`. It restarts nothing. The
limits are in `internal/observe/watchdog.go`.

## Event types

There is no list to keep: every `Log(source, type, paneID, payload)` call's
`type` is the ground truth. This prints them, except the few whose name is in
a variable:

```sh
grep -rhE '[lL]og(Event)?\(' internal cmd prompts --include='*.go' --exclude='*_test.go' | grep -oE '"[a-z_]+(\.[a-z_]+)+",' | sort -u
```

For what an event means and carries, open the place that logs it, for example
`grep -rn '"voice.push_held"' internal`. When you read an old log, the fields
have drifted: a key can be missing, and one key can have another type on another
event (`acted` is a count on `brain.turn` and a boolean on `brain.fallback`).

A new family (the word before the first dot) also goes into `eventKinds` in
`internal/web/sse.go`, or `/events?kinds=` refuses it.
