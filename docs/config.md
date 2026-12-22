# sheepdog configuration

Sheepdog reads its settings from `~/.config/sheepdog/config.toml` when
that file exists. `sheepdog config init` writes a commented template of
every key below (`--force` to overwrite one). `SHEEPDOG_*` environment
variables override the file, and the environment always wins.

Keys for AI services live in `~/.config/sheepdog/.env`, the file
`sheepdog setup` and `sheepdog init` write (mode 0600). It holds
`KEY=VALUE` lines such as `GEMINI_API_KEY`,
`VERTEX_API_KEY`, `VERTEX_PROJECT`, `VERTEX_LOCATION`, `DEEPSEEK_API_KEY`,
`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, and the key each
`[[brain.openai_compat]]` entry names (`OPENROUTER_API_KEY`,
`OPENAI_ORCH_API_KEY`). `sheepdog serve --env-file PATH` reads another
file instead; a daemon started that way remembers the path (never a value)
in `<data_dir>/env-file.json`, so `restart` uses it again.

Useful commands:

- `sheepdog config show` prints the settings in use, with secrets hidden.
- `sheepdog init` (or `sheepdog setup --terminal`) is the setup in the
  terminal, with the same choices as the setup page. It checks each key with
  a free call before it saves anything, and never prints a key.
- `sheepdog doctor` checks the result and prints one line per check with
  its fix. It exits 1 on any failure.

A config error names the file, the line and the key, and what is wrong:

```
config: /Users/me/.config/sheepdog/config.toml line 5, key supervisor.chattiness: "loud" is not valid (want one of quiet, normal, chatty)
config: /Users/me/.config/sheepdog/config.toml line 2, key web.port: wrong type: want an integer, got a string (in quotes)
```

Two keys — `[aliases]` and the `[cli]` argv templates (`codex_cmd`,
`claude_cmd`, `codex_resume_cmd`, `claude_resume_cmd`) — can only be set
in the file. They have no `SHEEPDOG_*` override.

## Top level

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `data_dir` | `SHEEPDOG_DATA_DIR` | `~/.local/share/sheepdog` | Where the daemon keeps its own files: the JSONL event log and (unless overridden) the state file. |
| `debounce_ms` | `SHEEPDOG_DEBOUNCE_MS` | `3000` | How long a herdr `blocked` state must persist before it becomes a transition (plan §3.1); filters transient flicker. |
| `snapshot_interval_s` | `SHEEPDOG_SNAPSHOT_INTERVAL_S` | `30` | Period of the herdr `session.snapshot` diff loop that catches panes the event stream missed. |
| `pending_ttl_s` | `SHEEPDOG_PENDING_TTL_S` | `120` | How long an in-flight instruction's pending action stays cancellable before it expires. An unanswered agent question has no TTL: it lives while the agent is blocked at that prompt (herdr state and screen), and the bare yes/no fast path answers it only within a minute of its announcement; later the words go to the orchestrator. |
| `aliases` | *(TOML only)* | `{}` | Table mapping a herdr pane id to a spoken alias, e.g. `"w9:p1" = "auth"`. Pinned aliases win over derived ones, for new agents and for rows already on disk. |

## `[herdr]`

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `herdr.backend` | `SHEEPDOG_HERDR_BACKEND` | `auto` | Which herdr the agents run in: `herdr` means [herdr-tui](https://github.com/herdrdev/herdr), `hc` means herdr-core, and `auto` takes whichever answers (`herdr` when both do). `sheepdog setup` asks only when both are running, and never changes a choice you set. Settings in the iPhone app and the Sheepdog.app menu bar change it too. `sheepdog status` shows the one in use. On herdr-core some things are not available yet: renaming or closing a space, worktrees and renaming an agent. |
| `herdr.socket` | `SHEEPDOG_HERDR_SOCKET` | `~/.config/herdr/herdr.sock` | Path of the herdr-tui unix domain socket (`--herdr=socket`, the default; ignored under `--herdr=mock`). |
| `herdr.bin` | `SHEEPDOG_HERDR_BIN` | *(empty)* | The herdr-tui binary the daemon runs for the iPhone app's live agent windows (`herdr terminal session control`, one child process per open window, pointed at `herdr.socket`). Empty finds `herdr` on `PATH`, then `~/.local/bin/herdr`. The live window needs herdr-tui 0.9.2 or newer; with an older herdr-tui the app shows the read-only screen instead. |
| `herdr.hc_socket` | `SHEEPDOG_HC_SOCKET` | hc's own: `$HC_SOCKET`, else `<session>.sock` in `$XDG_RUNTIME_DIR/herdr-core/`, else `~/.local/state/herdr-core/<session>/<session>.sock` (`HC_SESSION`, default `default`) | Path of herdr-core's socket, for `herdr.backend = "hc"` or `auto`. |

## `[state]`

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `state.path` | `SHEEPDOG_STATE_PATH` | `~/.local/share/sheepdog/state.json` | JSON file the persisted state table is written to. It does not follow a changed `data_dir`: a second (scratch) daemon must set both. |
| `state.full_fsync` | `SHEEPDOG_STATE_FULL_FSYNC` | `false` | Turn on the hardware-durable fsync pass after a mutation (debounced to one flush per ~100ms burst, plus a final one on shutdown). Off by default: on macOS the durable path is `F_FULLFSYNC`, dramatically slower than the plain fsync used otherwise (see `internal/state`); turn it on only if the state table must survive a power loss, not just a process crash. |

## `[gemini]`

The Gemini Live voice session.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `gemini.api_key` | `GEMINI_API_KEY` | `""` | The Google AI Studio key, for the voice and the `gemini` orchestrator. Normally left out of the TOML file and set via the environment (or `--env-file`) so the key never sits in a checked-in file. Older versions switched between several keys (`GEMINI_API_KEY_1`…`GEMINI_API_KEY_9`, `gemini.api_keys`). Those still load, but only one key is used: `GEMINI_API_KEY`, else the first numbered one, else the first in the file. `sheepdog doctor` says when others are left over. |
| `gemini.model` | `SHEEPDOG_GEMINI_MODEL` | `gemini-live-1` | The Live API model name. A voice model picked while the daemon runs is kept in the state file's `session.voice_models`, separately for AI Studio, Vertex AI and GPT-Live, and wins over this and `voice.openai.model` on restart; saving the voice on the setup page forgets that backend's pick. |
| `gemini.voice` | `SHEEPDOG_GEMINI_VOICE` | `Puck` | The prebuilt voice name. The setup page's voice picker writes the model and the voice to the env file ([docs/models.md](models.md#choosing-the-voice-on-the-setup-page)). |
| `gemini.stall_after_s` | `SHEEPDOG_GEMINI_STALL_AFTER_S` | `10` | Seconds an utterance may go without any model response (tool call or audio) before `voice.stalled` is logged and the pages show "stalled". The second stall on one connection (or the second idle push that outwaits the 30 s turn timeout) recycles the connection: a reconnect with the still-valid resumption handle (`voice.recycle`), keeping the conversation. |
| `gemini.start_sensitivity` | `SHEEPDOG_GEMINI_START_SENSITIVITY` | `low` | Live's automatic activity detection, start of speech: `low`, `high` or `default` (the server's own). `low` needs clearer speech before a turn starts, so room noise is not transcribed as words ("fishing", "Discord" were heard from noise at the default). |
| `gemini.end_sensitivity` | `SHEEPDOG_GEMINI_END_SENSITIVITY` | `default` | End of speech: `low` (waits longer before closing the turn), `high` (closes sooner) or `default`. |
| `gemini.briefing_channel` | `SHEEPDOG_GEMINI_BRIEFING_CHANNEL` | `function_response` | How the daemon's and the orchestrator's words reach the Live model: `function_response` (a function response to a call the model never made, named `briefing`, labelled with who it comes from, the time and how it relates to earlier briefings) or `user_turn` (the older marked user-role client turn). |
| `gemini.backend` | `SHEEPDOG_GEMINI_BACKEND` | `aistudio` | Where the Gemini Live connection goes: `aistudio` (Google AI Studio, `gemini.api_key`) or `vertex` (Vertex AI, `[gemini.vertex]`). Only the connection differs: session, pushes, re-seed, tools and playback are the same. The `/debug` voice picker labels the backend ("Gemini Live (Vertex)") and `voice.connect` carries `backend`. The orchestrator uses the AI Studio key as provider `gemini`; with `[gemini.vertex]` key and project set it can also run on Vertex as provider `vertex`, whatever this says (`[brain]`). |

### `[gemini.vertex]`

Gemini Live on Vertex AI, used when `gemini.backend = "vertex"`. A
rate limit (429 / `RESOURCE_EXHAUSTED`) logs
`voice.rate_limited`, waits (the server's retry delay, else 30 s) and
retries the same key, never a hot retry. `gemini.model` stays the bare
id (`gemini-3.8-live`).

The same key and project also back the orchestrator's `vertex`
provider ("Gemini (Vertex)" in the `/debug` picker), whatever
`gemini.backend` says: with both set it is registered next to `gemini`
and `deepseek`, and `sheepdog brain-test --provider vertex` runs a turn on
it. The orchestrator calls the native `generateContent`
(`https://aiplatform.googleapis.com/v1beta1/projects/{project}/locations/global/publishers/google/models/{model}:generateContent`,
key in `x-goog-api-key`) at location **`global`, always**:
`gemini.vertex.location` is for the Live model only (the text models are
served at `global` and not at `us-central1`; `gemini-3.8-live` is the
other way round). It is the
same adapter as `gemini` (bare model ids such as `gemini-3.8-flash`;
thought signatures replayed with the model's tool calls), one key: a 429
logs `brain.rate_limited {provider: "vertex"}` and fails that call, no
retry. Vertex's model listing refuses an API key, so the picker shows a
fixed list: `gemini-3.8-flash`, `gemini-3.5-flash`,
`gemini-3.5-flash-lite`. Paid per token on the project's billing account.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `gemini.vertex.api_key` | `VERTEX_API_KEY` | `""` | The Vertex AI API key (restricted to `aiplatform.googleapis.com`, bound to a service account). Normally set via the environment or `--env-file`; an empty env value does not clear a file value. Never logged: `config show` prints `set`/`unset`. |
| `gemini.vertex.project` | `VERTEX_PROJECT` | `""` | The Google Cloud project id. |
| `gemini.vertex.location` | `VERTEX_LOCATION` | `us-central1` | The Vertex AI location. `gemini-3.8-live` is served from `us-central1` and the `us` multi-region, not from `global` (the setup is refused with close 1008 "Publisher model … was not found"). |

The setup page's "Google Cloud (Vertex AI)" block writes `project` and
`location` here and the key to the env file as `VERTEX_API_KEY`; it removes
`VERTEX_PROJECT` and `VERTEX_LOCATION` from the env file, which would
otherwise override them (a variable exported in the shell that starts the
daemon still wins). Choosing "Gemini Live on Vertex AI" also sets
`SHEEPDOG_GEMINI_BACKEND=vertex` in the env file (`aistudio` for Gemini Live
on AI Studio). A saved key is reused only for the project it was saved for.

## `[voice]`

The voice you talk to.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `voice.name` | `SHEEPDOG_VOICE_NAME` | `Sheepdog` | What the voice calls itself. Substituted into `prompts/assistant.md` (and `prompts/assistant-gptlive.md`) as `{name}`, so it is the name the voice model introduces itself by and answers to; the aliases of the agents it herds are separate (`[aliases]`). |
| `voice.provider` | `SHEEPDOG_VOICE_PROVIDER` | `gemini` | The voice model the daemon starts on: `gemini` (Gemini Live, `[gemini]`; an idle session costs nothing) or `openai` (GPT-Live, `[voice.openai]`; **billed $0.05 per minute of open session**, so it opens only for speech or a push and closes when idle). A voice picked while the daemon runs (in the iPhone app, the Mac panel or `/debug`) is kept in the state file's `session.voice_provider` and wins over this on restart. `serve --voice=gemini` / `--voice=openai` force it for one run. |

### `[voice.openai]`

GPT-Live (`gpt-live-1`) over the Live WebSocket in **client
delegation** mode: when the model hands work off
(`session.delegation.created`) the daemon relays the user's
transcribed words to the supervisor as a `to_supervisor` call — the
orchestrator answers exactly as with Gemini — and the result goes back with
`session.commentary.append`. Pushes become `session.commentary.append`
(spoken), `session.thinking.append` (silent) or
`session.instructions.append` (interrupt). The session is lazy: it opens
(`voice.session_open {reason: audio|push}`) only while a `/ws` client is
attached and unmuted and there is speech (a frame loud enough) or a push
to say, and closes (`voice.session_close {reason, dur_ms, billed_s}`)
after `voice.openai.idle_close_s` without a transcript, a reply, a
delegation or a push. A reopened session gets the last few turns as text
history. `voice.billed_seconds {total_s}` is logged at every close and
`web.client.stats` carries `voice_billed_seconds`.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `voice.openai.api_key` | `OPENAI_API_KEY` | `""` | The OpenAI API key for GPT-Live. The voice only: the orchestrator uses it only when the user ticks "Use the same OpenAI key" for the OpenAI orchestrator preset ([the OpenAI key rule](#brainopenai_compat)). Normally left out of the TOML file and set via the environment or `--env-file`; an empty env value does not clear a file value. Never logged: `config show` prints `set`/`unset`. Without it `openai` is listed by `GET /api/voice/providers` as unavailable ("no OPENAI_API_KEY"). |
| `voice.openai.model` | `SHEEPDOG_VOICE_OPENAI_MODEL` | `gpt-live-1` | The Live model. |
| `voice.openai.voice` | `SHEEPDOG_VOICE_OPENAI_VOICE` | `marin` | The output voice (`marin`, `cedar`, `quartz`, `vesper`, …; fixed per session). The setup page's voice picker writes it to the env file ([docs/models.md](models.md#choosing-the-voice-on-the-setup-page)). |
| `voice.openai.idle_close_s` | `SHEEPDOG_VOICE_OPENAI_IDLE_CLOSE_S` | `45` | Close the live GPT-Live session after this many seconds with no input transcript, no model speech, no delegation or push in flight. A client that disconnects, mutes or goes silent stops all of those, so this is also how long a forgotten session keeps billing. While the client is muted, loud frames sent just before the mute and an unsettled input transcript do not hold the session open: muted, nothing playing and no push pending is idle (a delegation in flight still holds it for its answer). After an idle close the same room noise does not reopen it: the next opening needs the client's silence gate to close first, a quiet second, an unmute or a reconnect. |

## `[deepseek]`

The second orchestrator provider: DeepSeek's OpenAI-compatible chat
completions API (`deepseek-flash`, `deepseek-v4-pro`), **paid per
token**. With a key, `deepseek` is offered in the `/debug` model picker
whatever `brain.provider` says, and `sheepdog brain-test --provider
deepseek` runs a turn on it. The voice session never uses it.

**Event turns do not think.** An announce or investigation-delivery
turn is sent with `"thinking": {"type": "disabled"}` and no
`reasoning_effort`, whatever `deepseek.thinking` says (on Gemini: the
`minimal` thinking level, `low` on a Pro model); so is the compaction
summary: reasoning tokens cost latency, and a judgement call on an
announce does not need them. User turns
keep the setting below.

**The reasoning replay trade-off.** DeepSeek's thinking mode returns a
`reasoning_content` with every assistant message and, while tools are
declared, requires it back on the assistant messages of the current
turn's tool loop (a missing one is a 400). The orchestrator keeps it on the
transcript message (`raw`, tagged with `provider` and `model`) and
replays it only for messages the same provider and model produced in
the current turn, and never into a call with thinking disabled; a
Gemini step is rebuilt as a plain tool call for DeepSeek and vice
versa. Earlier turns' reasoning stays on disk: the API accepts the
messages without it (verified live with a seeded transcript whose `raw`
was stripped), and replaying it costs prompt tokens the window's estimate
does not see (`brain.window_tokens` counts content only). Dropping
it ends the prefix cache's match at the previous turn, which the next
request pays for once. Switch models mid-turn and the running turn still
finishes on the pair it started with.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `deepseek.api_key` | `DEEPSEEK_API_KEY` | `""` | The DeepSeek API key (Bearer). Like `GEMINI_API_KEY`, normally left out of the TOML file and set via the environment or `--env-file`; an empty env value does not clear a file value. Never logged: `config show` prints `set`/`unset`. Without it the provider is listed in the picker as unavailable ("no DEEPSEEK_API_KEY") and `brain.provider = "deepseek"` leaves the orchestrator off. A 429 fails the turn (`brain.rate_limited`, then the daemon's own sentence), it is not retried. |
| `deepseek.base_url` | `SHEEPDOG_DEEPSEEK_BASE_URL` | `https://api.deepseek.com` | API root; `/chat/completions` and `/models` are appended. |
| `deepseek.thinking` | `SHEEPDOG_DEEPSEEK_THINKING` | `true` | DeepSeek's thinking mode for user turns (`"thinking": {"type": "enabled"}`); `false` sends `disabled`. Event turns and compaction summaries are always sent `disabled` (above). On, the orchestrator replays the current turn's `reasoning_content` as described above. |
| `deepseek.reasoning_effort` | `SHEEPDOG_DEEPSEEK_REASONING_EFFORT` | `low` | `low`, `high` or `max`; sent only with thinking on (so never on an event turn). `low` and `high` measured the same latency on screen questions, so the cheaper one is the default; `max` is untested. |

## `[anthropic]`

The native Anthropic orchestrator provider: Claude over the Messages
API (official Go SDK), **paid per token** (docs/models.md). With a key,
`anthropic` is offered in the `/debug` model picker whatever
`brain.provider` says, and `sheepdog brain-test --provider anthropic`
runs a turn on it. `brain.provider = "anthropic"` without `brain.model`
starts on `claude-sonnet-5-6`. The voice session never uses it.

**Thinking is always on** on the current models, so effort is the only
control: `anthropic.effort` on user turns, `anthropic.event_effort` on
announce and investigation-delivery turns and on the compaction summary.

**Thinking blocks are replayed for the current turn only.** Claude's
thinking blocks are bound to the conversation that produced them: an
edited history (pruned tool results, a compaction, the refreshed state
block) would invalidate them, and accounts created on or after
2026-08-31 get a 400 for that. The orchestrator replays a block only
in the turn that produced it and keeps that turn append-only. Every
request also asks the API to drop, not reject, a block whose history
changed (`thinking-binding-controls-2026-08-01`, `drop_block`). A
drop is logged as `brain.thinking_dropped`. Earlier turns go back as
their text and tool calls.

**Refusals.** With `anthropic.fallbacks` on (the default), a request the
safety classifiers decline is re-served inside the same call by the
model Anthropic recommends for the category (`fallbacks: "default"`,
beta `server-side-fallback-2026-07-01`; for Sonnet 5.6 and 5.5, Opus 5.6,
5.5 and 5, and Fable 5.1). A request still refused fails the turn (`refused
(category …)` on `brain.step`) and the daemon answers for itself.

The SDK client reads nothing from the environment besides what the
table lists: `ANTHROPIC_BASE_URL` and `ANTHROPIC_AUTH_TOKEN` (which Claude
Code sets for itself) are ignored. No SDK retries: a 429, a 529 or a 5xx
fails the call and the orchestrator's failover decides.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `anthropic.api_key` | `ANTHROPIC_API_KEY` | `""` | The Anthropic API key (`x-api-key`). Normally left out of the TOML file and set via the environment or `--env-file`; an empty env value does not clear a file value. Never logged: `config show` prints `set`/`unset`. Without it the provider is listed in the picker as unavailable ("no ANTHROPIC_API_KEY") and `brain.provider = "anthropic"` leaves the orchestrator off. A 401 or 402 marks the provider down (`brain.provider_down`) and the user is told which key to fix or to top up. |
| `anthropic.base_url` | `SHEEPDOG_ANTHROPIC_BASE_URL` | `https://api.anthropic.com` | API root. A proxy here that rejects the beta headers is retried once without them. |
| `anthropic.effort` | `SHEEPDOG_ANTHROPIC_EFFORT` | `medium` | `output_config.effort` on user turns: `low`, `medium`, `high`, `xhigh` or `max`. `medium` is Sonnet 5.6's own default. |
| `anthropic.event_effort` | `SHEEPDOG_ANTHROPIC_EVENT_EFFORT` | `low` | The same on event turns and the compaction summary, which have the shortest budgets (`brain.announce_turn_timeout_s`). Measured at `low` with Opus 5.5 (not yet with Sonnet 5.6): 4.8 s median, 7.2 s p90 against the 6 s budget. |
| `anthropic.fallbacks` | `SHEEPDOG_ANTHROPIC_FALLBACKS` | `true` | Server-side refusal fallbacks (above). `false` sends none: a refusal fails the turn. |

## `[web]`

The HTTP server. Binds to `web.bind:web.port`, loopback only by
default; a phone on the LAN or over Tailscale can reach it once
`web.bind` is a non-loopback address, over TLS and only as a paired
device (docs/remote-access.md).

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `web.bind` | `SHEEPDOG_WEB_BIND` | `127.0.0.1` | The listen address. `127.0.0.1` (or `localhost`, `::1`) is loopback: reachable only from this machine. Any other address — a LAN IP, a Tailscale IP, or `0.0.0.0` for every interface — lets paired devices in: off this machine the daemon answers TLS only, with its own certificate, and every request needs a paired device's session. With a non-loopback bind, `daemon.start`'s `urls` and the startup banner list every non-loopback IPv4 address of the host, so you can read the LAN URL off the log instead of guessing which interface it is. A single LAN or Tailscale IP also gets a loopback listener on the same port, so `sheepdog status`, `open`, `pair` and the setup page keep working on this machine. |
| `web.port` | `SHEEPDOG_WEB_PORT` | `7777` | TCP port (`serve --port N` overrides it for one run, including the logged `web.port` and the `SHEEPDOG_WEB_PORT` passed to factory runs). `0` with an empty config picks a free port (used by tests). |
| `web.dev` | *(flag only: `serve --dev`)* | `false` | Turns on developer-only routes: `/testdata/<name>.wav` serves the audio fixtures so `/voice?src=file` can use one as a fake microphone. |
| `web.dev_testdata_dir` | *(TOML only)* | `testdata/audio` (relative to the working directory) | Where `/testdata/` serves from when `web.dev` is on and this is empty. |
| `web.shell` | `SHEEPDOG_WEB_SHELL` | `true` | Lets paired devices open the iPhone app's plain shell and send attachments, on every network. One switch per computer: the setup page's **Shell from your phone** writes it to the env file and applies it at once, with no restart. Off, the shell target of `/term` answers `refused:shell_off`, attachments and wrap-up commands answer `403`; agent windows, git changes and the read-only file browser stay available. See [docs/remote-access.md](remote-access.md#the-phone-shell). |
| `web.files` | `SHEEPDOG_WEB_FILES` | `true` | The phone's read-only file browser. When `false`, the file routes refuse and the phone shows no Files entries; Changes stays. |
| `web.advertise` | `SHEEPDOG_WEB_ADVERTISE` (comma-separated) | `[]` | More `host:port` addresses for the pairing code, listed after the daemon's own Tailscale and LAN addresses: a router's port forward, whose address the daemon cannot see (for example `["100.101.1.1:7777"]`). A host without a port gets `7777`. Subnet routing needs nothing. See [docs/remote-access.md](remote-access.md#through-a-router). |
| `web.tailscale_https` | `SHEEPDOG_WEB_TAILSCALE_HTTPS` | `false` | Serve a real certificate for this computer's Tailscale name (`<machine>.<tailnet>.ts.net`, from `tailscale cert`) to browsers that open that name, so `/voice` opens in a browser without a certificate warning. **Off by default: turning it on logs the machine name publicly** in the certificate transparency logs. The pairing code's browser link then uses the name; the app keeps using the addresses and the daemon's own pinned key. Needs Tailscale on this computer with HTTPS certificates enabled for the tailnet. Set by the setup page's switch. See [docs/remote-access.md](remote-access.md#a-real-certificate-for-browsers). |

## `[cli]`

The read-only CLI query tool: codex and/or claude,
invoked non-interactively and read-only to answer questions the orchestrator
cannot answer from a screen alone (its `run_cli` tool).

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `cli.prefer` | `SHEEPDOG_CLI_PREFER` | `auto` | Picks the backend: `codex`, `claude`, or `auto` (codex if detected on `PATH`, else claude, else the orchestrator simply has no `run_cli` tool). |
| `cli.codex_bin` | `SHEEPDOG_CLI_CODEX_BIN` | `codex` | Looked up on `PATH`, or an absolute path; also becomes `argv[0]` of `cli.codex_cmd`. |
| `cli.claude_bin` | `SHEEPDOG_CLI_CLAUDE_BIN` | `claude` | Same, for the claude backend and `cli.claude_cmd`. |
| `cli.codex_cmd` | *(TOML only)* | see `internal/config/sections.go`'s `defaultCLI` | Argv template for the codex invocation; `{question}`, `{cwd}`, `{model}`, `{reasoning}` are substituted. No shell is invoked. It asks for `--json`, so the sub-agent's thread id is captured and an investigation's follow-up can resume it. |
| `cli.claude_cmd` | *(TOML only)* | see `internal/config/sections.go`'s `defaultCLI` | Same, for claude; its `session_id` comes from the JSON result. |
| `cli.codex_resume_cmd` | *(TOML only)* | see `internal/config/sections.go`'s `defaultCLI` | Argv template of a follow-up in an existing codex session (`codex exec resume`): `{session}` is substituted as well. `resume` has no `--sandbox`, `-C` or `--color` of its own, so the sandbox is set with `-c sandbox_mode=read-only` and the directory by the child's cwd. |
| `cli.claude_resume_cmd` | *(TOML only)* | see `internal/config/sections.go`'s `defaultCLI` | Same, for claude (`claude -p --resume {session}`), with the same read-only flags as `cli.claude_cmd`. |
| `cli.claude_model` | `SHEEPDOG_CLI_CLAUDE_MODEL` | `claude-haiku-4-5-20251001` | Fills `{model}` in `cli.claude_cmd`. |
| `cli.codex_reasoning` | `SHEEPDOG_CLI_CODEX_REASONING` | `low` | Fills `{reasoning}` in `cli.codex_cmd`. |
| `cli.timeout_s` | `SHEEPDOG_CLI_TIMEOUT_S` | `60` | Bounds one invocation of the orchestrator's `run_cli` lookup; the process group is killed on expiry. It does **not** bound a background investigation, which has `brain.investigate_max_s` instead. |
| `cli.max_output_kb` | `SHEEPDOG_CLI_MAX_OUTPUT_KB` | `16` | Caps captured stdout; the tail is kept. |

## `[supervisor]`

How much the voice tells you on its own. The `supervisor.chattiness` row
says what each level announces. The iPhone app (Settings ▸ Diagnostics ▸
Health) and the Mac panel's settings change it too.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `supervisor.chattiness` | `SHEEPDOG_SUPERVISOR_CHATTINESS` | `chatty` | The initial push policy: `quiet` (agent questions and exits, plus what you are owed at every level: a kept promise, the finish of an instruction you gave), `normal` (plus the finish of any agent you dealt with recently, with a one-line result), or `chatty` (every finish, plus "started on …" when an instruction you sent is picked up). Changeable at runtime from the `/debug` header or `PUT /api/settings {"chattiness": …}`; the runtime choice is kept in the state file's `session.chattiness` and wins over this value on restart. |
| `supervisor.recent_minutes` | `SHEEPDOG_SUPERVISOR_RECENT_MINUTES` | `30` | The `normal` level's window: a finish is announced when the agent was blocked, was sent an answer or an instruction, was asked about, or was named in a spoken briefing within this many minutes. |
| `supervisor.promise_ttl_s` | `SHEEPDOG_SUPERVISOR_PROMISE_TTL_S` | `7200` | How long a promise ("tell me when it's done") waits for its event before it expires silently (`promise.expired`). Open promises live in the state file's `session.promises`, so a restart keeps them. |
| `supervisor.cancel_window_s` | `SHEEPDOG_SUPERVISOR_CANCEL_WINDOW_S` | `30` | How soon after an instruction went to a *working* agent a "stop" still interrupts it with Ctrl-C. Past it a stop no longer touches the agent: use an instruction ("tell it to revert that") instead. |
| `supervisor.reprompt_poll_s` | `SHEEPDOG_SUPERVISOR_REPROMPT_POLL_S` | `10` | How long the post-answer poll watches a pane, once every second, after keys go to it: herdr reports a pane's status only on change, so a worker that answers one prompt and is already showing the next within herdr's own poll window never leaves `blocked`. A periodic reconciler (the `snapshot_interval_s` cadence) and a startup sweep catch what the poll's window missed. |
| `supervisor.repeat_window_s` | `SHEEPDOG_SUPERVISOR_REPEAT_WINDOW_S` | `60` | How long an identical roster sentence counts as "already reported": a status question inside the window carries a note the orchestrator can act on ("no change since I last checked") instead of the roster spoken again in full; with the orchestrator off, the daemon's own fallback sentence is prefixed the same way. |
| `supervisor.authorise_window_s` | `SHEEPDOG_SUPERVISOR_AUTHORISE_WINDOW_S` | `30` | How recent the user's own words must be to answer a worker's approval prompt. The daemon records every user input — a voice transcript, typed text (`/api/utterance`, the `/voice` text box) or a tap (`POST /api/pending/answer`) — and `send_keys` or the bare-answer fast path runs only when one arrived after the prompt appeared and within this many seconds, and that input's own text (never the voice model's tool argument) answers it. A refusal logs `brain.rail_blocked {reason}`. |
| `supervisor.project_roots` | `SHEEPDOG_SUPERVISOR_PROJECT_ROOTS` (`:`-separated) | `["~/Documents"]` | Where the orchestrator may start a new Claude Code or Codex agent by voice ("open a new Claude in sheepdog-bench", the `prompt` tool's `new_agent_*` parameters). A new agent may start in a folder at any depth below one of these directories (not the directory itself), or in the directory of an existing herdr workspace; any other path is refused, symlinks included (`supervisor.spawn_refused {reason}`). The app's folder picker browses only these directories, and its New folder makes folders only inside them. A leading `~/` is the home directory. |

Two timings are fixed, not options: a `to_supervisor` call with no fresh user input
waits up to 1.5 s for the input transcription (it and the tool call reach
the daemon on different paths, and Gemini's transcription can trail the
call). An utterance with no
tool call and no speech from the voice for 4 s is relayed by the daemon.

## `[brain]`

The orchestrator: the model that reads your agents' screens, answers
your questions about them and sends them your instructions. It runs on
Gemini (`[gemini]`), DeepSeek (`[deepseek]`), Anthropic (`[anthropic]`),
Gemini on Vertex AI (`[gemini.vertex]`) or any OpenAI-compatible endpoint
(`[[brain.openai_compat]]`, below). It keeps one transcript per daemon run
at `<data_dir>/brain/<run-id>.jsonl`. When it errors or runs out of time,
the daemon speaks its own short sentence instead ("auth finished.").

You can switch its provider and model while the daemon runs. The new
choice is used from the next turn, and it is kept in the state file's
`session.brain_provider` / `session.brain_model`, which win over
`brain.provider` / `brain.model` on restart. The Gemini free tier's daily
cap is per model ([models.md](models.md)). `sheepdog serve --brain=off`
turns it off for one run; it is also off when the starting provider has no
key.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `brain.enabled` | `SHEEPDOG_BRAIN_ENABLED` | `true` | Route the user's words (`to_supervisor`) and the workers' events through the orchestrator (`serve --brain` overrides). |
| `brain.provider` | `SHEEPDOG_BRAIN_PROVIDER` | `gemini` | The provider the orchestrator starts on: `gemini` (`[gemini]`), `deepseek` (`[deepseek]`), `anthropic` (`[anthropic]`), `vertex` (Gemini on Vertex AI with the `[gemini.vertex]` key and project) or the `name` of a `[[brain.openai_compat]]` entry. Set `brain.model` to a model of this provider; an OpenAI-compatible entry with no `brain.model` uses its own `model`. A choice made at runtime wins over this on restart. |
| `brain.model` | `SHEEPDOG_BRAIN_MODEL` | the provider's: `gemini-helium`, `claude-sonnet-5-6`, `deepseek-flash` or, on Vertex, `gemini-3.5-flash` | The function-calling model the orchestrator starts on, a model of `brain.provider`. Leave it out to follow sheepdog's default for that provider, which can change with an update. The initial value only: a model picked at runtime (`/debug`, `PUT /api/brain/model`) is kept in the state file's `session.brain_model` and wins over this on restart. |
| `brain.max_steps` | `SHEEPDOG_BRAIN_MAX_STEPS` | `6` | Model calls one turn may make (each tool round is one); beyond it the turn falls back. |
| `brain.utterance_timeout_s` | `SHEEPDOG_BRAIN_UTTERANCE_TIMEOUT_S` | `25` | Wall-clock budget of one utterance turn — the orchestrator's turn over the user's relayed words, which may be a question or an instruction — and of an investigation's delivery turn, tool rounds included. When less than `brain.step_reserve_s` of it remains after a tool round (or at the last step) the next model call is answer-only (tools disabled, "time is up") and may run up to `brain.final_grace_s` past the budget; only then does the daemon answer for itself. 25 s since the 2026-10-03 eval campaign (at 12 s, 45 of 130 Vertex runs had a turn time out); `brain.reply_wait_s` (30 s) is above this budget, so the answer is the `to_supervisor` call's own result and a longer budget only delays the slowest answers. |
| `brain.window_tokens` | `SHEEPDOG_BRAIN_WINDOW_TOKENS` | `12000` | Context window target in estimated tokens; above it the oldest half of the window is compacted into one summary message (`brain.compaction`, capped at 600 tokens). A trigger, not a hard cap: the turn that crosses it runs on the full window and compaction follows it. |
| `brain.prune_after_turns` | `SHEEPDOG_BRAIN_PRUNE_AFTER_TURNS` | `2` | Turns a tool result (screen, CLI output) stays verbatim in the window before it becomes a one-line stub; the disk transcript keeps the full text. While it is verbatim, the window holds at most its last 4 KB (fixed); the transcript keeps it whole. |
| `brain.step_reserve_s` | `SHEEPDOG_BRAIN_STEP_RESERVE_S` | `0` (default `3`) | When less of the turn's timeout remains after a tool round than this, the next model call is answer-only (no more tools), so the turn ends with an answer instead of another read. `0` takes the package default (3s); negative is rejected. |
| `brain.final_grace_s` | `SHEEPDOG_BRAIN_FINAL_GRACE_S` | `0` (default `3`) | How far past the turn's timeout that one forced answer-only call may still run before the turn falls back to the code sentence. `0` takes the package default (3s); negative disables the grace entirely (fall back right at the timeout). |
| `brain.announce_turn_timeout_s` | `SHEEPDOG_BRAIN_ANNOUNCE_TURN_TIMEOUT_S` | `6` | Budget of an ordinary event turn: the `announce` turn that decides what the assistant says about a block or finish and how urgently (`supervisor.chattiness`). A finish waits this long (plus `brain.final_grace_s`) for the orchestrator's line before anything is said about it; on expiry the daemon's own sentence is spoken instead (`brain.push_decision {via: template, reason: timeout, wait: turn}`; a promise falls back to "As you asked: …"). Event turns get only the read tools. An announce the user is owed gets the longer `brain.announce_timeout_s` instead. |
| `brain.announce_timeout_s` | `SHEEPDOG_BRAIN_ANNOUNCE_TIMEOUT_S` | `15` | Budget of an announce turn the user is owed: a finish (or block) that keeps a promise, or the finish of an instruction the user gave this run. Such a finish waits up to this long for the orchestrator's line with the finding and speaks it alone; if the turn times out, the one line is the code sentence saying the findings could not be had ("auth finished, but I couldn't get its findings in time. Ask me and I'll read its screen."). Every other event turn keeps `brain.announce_turn_timeout_s`. A timed-out model call logs `prompt_tokens_est` on its `brain.step`. Note: one model call can run this long, and a user utterance waiting behind it only overtakes it between steps. |
| `brain.announce_wait_s` | `SHEEPDOG_BRAIN_ANNOUNCE_WAIT_S` | `2` | How long a **block** (an approval prompt, or a finish that left a prompt on screen) waits for the orchestrator's announce turn before the daemon speaks its own code sentence, the parsed prompt (`brain.push_decision {via: template, reason: wait, wait: announce_wait}`). A finish does not use it: a finish is not urgent and waits for the announce turn's own budget (`brain.announce_turn_timeout_s`, or `brain.announce_timeout_s` when owed). A orchestrator line that lands after the prompt was spoken is dropped (`brain.push_late`) unless it says the user must act (`needs_user`), or it is the finding of an owed finish that also asked; either is added once at idle. A line about a prompt that was answered meanwhile is dropped too. |
| `brain.reply_wait_s` | `SHEEPDOG_BRAIN_REPLY_WAIT_S` | `30` | How long a `to_supervisor` call waits for the orchestrator's reply. A reply inside the wait is the tool result, as before; past it the call returns at once with a silent `pending` result (the voice has already said "on it"; `brain.reply_pending`) and the reply is pushed at the next pause when it lands, tagged `answers_utterance` (`brain.reply_delivered`). A late reply is stale once the user's next request was accepted: dropped if the turn sent nothing (`brain.reply_stale`), pushed silently as context if it acted. A stop still cancels the turn and nothing is delivered. `0` takes the default; negative waits for the whole turn (the synchronous behaviour, which `--voice=off` and `brain-test` always use). |
| `brain.investigate_max_s` | `SHEEPDOG_BRAIN_INVESTIGATE_MAX_S` | `600` | Sanity ceiling of one background investigation (`investigate`) — the only limit on how long its answer may take, so a stuck job dies. What is bounded tightly is the acknowledgement, which is an ordinary orchestrator turn. A job past the ceiling is killed and logged as `investigation.error`. |
| `brain.investigate_session_ttl_s` | `SHEEPDOG_BRAIN_INVESTIGATE_SESSION_TTL_S` | `3600` | How long a finished investigation's sub-agent session stays resumable: within it, `investigate(follow_up_of: …)` continues the same CLI session (`cli.codex_resume_cmd` / `cli.claude_resume_cmd`); past it the follow-up starts a fresh sub-agent with the previous answer prepended to the question. The ledger row itself stays either way (`session.investigations`, the last 20). |
| `brain.openai_compat` | — (the key: the variable `api_key_env` names) | none | Extra orchestrator providers over any OpenAI-compatible chat completions endpoint, one `[[brain.openai_compat]]` table each (below). |

### `[[brain.openai_compat]]`

Any OpenAI-compatible chat completions endpoint can run the orchestrator:
OpenRouter, a local Ollama (`/v1`), Groq, a self-hosted vLLM, and so on.
Each table adds one provider. With its key set, you can pick it with
`brain.provider = "<name>"` or switch to it while the daemon runs, and it
is tried after the built-in providers when one fails. The voice never uses
these providers.

The model must support **tool calling**; a model without it fails every
turn and the daemon answers for itself. How good the orchestrator is
depends on the model ([models.md](models.md)).

```toml
[[brain.openai_compat]]
name = "openrouter"
base_url = "https://openrouter.ai/api/v1"
api_key_env = "OPENROUTER_API_KEY"   # the default for this name anyway
model = "deepseek/deepseek-v3.2"

[[brain.openai_compat]]
name = "ollama"
base_url = "http://localhost:11434/v1"   # loopback: no key needed
model = "qwen3:8b"

[[brain.openai_compat]]
name = "groq"
base_url = "https://api.groq.com/openai/v1"
model = "openai/gpt-oss-120b"
```

| Key | Default | Meaning |
|---|---|---|
| `name` | required | The provider id: lowercase letters, digits, `-`, `_` (at most 32); not `gemini`, `deepseek`, `vertex`, `anthropic` or `fake…`; unique. |
| `label` | `name` | The display name in the `/debug` picker. |
| `base_url` | required | The API root, `http(s)://…`; `/chat/completions` and `/models` are appended (a trailing `/` is ignored). |
| `api_key_env` | `<NAME>_API_KEY` (`-` as `_`) | The environment variable (or `--env-file` entry) holding the key. The key itself never goes in the TOML file. Not needed when `base_url` is a loopback address (`localhost`, `127.0.0.1`, `::1`): the provider is registered without a key and sends no `Authorization` header. |
| `model` | required | The model the provider runs by default: the initial `brain.model` when `brain.provider` names this entry and `brain.model` is not set, and the model a failover to this provider uses. |

**Entries the setup page writes.** Picking the OpenRouter, OpenAI, Ollama or
LM Studio preset in `sheepdog setup` creates the entry named after it, or
updates its `base_url`, `api_key_env` and `model` in place (a `label` and
comments stay), and sets `SHEEPDOG_BRAIN_PROVIDER` / `SHEEPDOG_BRAIN_MODEL`
in the env file. The file must still load, or the old one is restored.

| Preset | `name` | `base_url` | `api_key_env` |
|---|---|---|---|
| OpenRouter | `openrouter` | `https://openrouter.ai/api/v1` | `OPENROUTER_API_KEY` |
| OpenAI | `openai` | `https://api.openai.com/v1` | `OPENAI_ORCH_API_KEY`, or `OPENAI_API_KEY` when reused |
| Ollama | `ollama` | `http://localhost:11434/v1` | none needed (loopback) |
| LM Studio | `lmstudio` | `http://localhost:1234/v1` | none needed (loopback) |

**The OpenAI key rule.** `OPENAI_API_KEY` is the GPT-Live voice key
(`[voice.openai]`). The OpenAI orchestrator keeps its own key in
`OPENAI_ORCH_API_KEY`, even when the name `openai` is typed under Other URL.
Only when the user ticks "Use the same OpenAI key (also used for the voice)"
(offered when a voice key is saved, off by default) does the entry point at
the voice key with `api_key_env = "OPENAI_API_KEY"`; the setup page then
writes no key. Unticking it later switches the same entry back to
`OPENAI_ORCH_API_KEY`, which then needs a key.

## `[prompts]`

Your own versions of
the embedded `assistant.md`, `assistant-gptlive.md`, `USER.md` and
`svp/{SOUL,RULES}.md`.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `prompts.dir` | `SHEEPDOG_PROMPTS_DIR` | `~/.config/sheepdog/prompts` | Override directory: `<dir>/<name>` (the same relative path as under `prompts/` in the repo, e.g. `assistant.md`, `svp/RULES.md`) replaces the matching embedded file when present; a missing file or directory is not an error. Re-read on `SIGHUP` and `POST /api/prompts/reload`, not just at daemon start. An override of `svp/RULES.md` that drops the rail or the provenance sentence is rejected (`prompts.override_rejected`) and the embedded file is used instead — the one rail cannot be removed by a prompt edit. `sheepdog prompts export [dir]` seeds this directory from the embedded defaults; `sheepdog prompts show <name>` prints the effective text and its source. |

## `[log]`

The runtime log, `<data_dir>/logs/sheepdog.log` (`sheepdog logs`): every
line the daemon prints, each with a UTC timestamp, plus the events
`log.level` selects as one text line each. Secrets — every key and token
in the config and the environment, and anything shaped like one
(`AIza…`, `sk-…`, `Bearer …`, `token=…`) — are replaced by `[REDACTED]`
before a line is written.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `log.level` | `SHEEPDOG_LOG_LEVEL` | `info` | Which events are mirrored into the runtime log: `debug` every event, `info` errors, warnings and the daemon's lifecycle (`daemon.*`), `warn` errors and warnings, `error` errors only. The daemon's own lines (the banner, warnings, the exit reason) are always written. `serve --verbose` additionally echoes every event to stderr as JSON. |
| `log.max_size_mb` | *(TOML only)* | `10` | The log is rotated when it would grow past this: `sheepdog.log` becomes `sheepdog.log.1`, `.1` becomes `.2`, and so on. |
| `log.max_files` | *(TOML only)* | `3` | Rotated files kept; the oldest is deleted. With the defaults the log takes at most 40 MB. |

## `[events]`

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `events.retention_days` | `SHEEPDOG_EVENTS_RETENTION_DAYS` | `14` | Days of event log kept. The event log (`<data_dir>/events/YYYY-MM-DD.jsonl`) and the orchestrator's transcripts in `<data_dir>/brain/` hold what you said and what the voice and the orchestrator answered. Older files are deleted when the daemon starts and once a day; `0` keeps them forever. `sheepdog data clear` deletes them now. |

## `[update]`

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `update.check` | `SHEEPDOG_UPDATE_CHECK` | `true` | Once a day (and shortly after the daemon starts, when the last check is older than a day) the daemon asks `api.github.com` for the latest `v*` release of `kccarlos/herdr-sheepdog` and, when a newer one exists, shows a notice in `sheepdog status`, and the setup and voice pages. The result is cached in `<data_dir>/update-check.json`. One request, nothing personal sent ([privacy](privacy.md)). The voice never speaks it. `false` turns the check and every notice off. |
| `update.auto_restart` | `SHEEPDOG_UPDATE_AUTO_RESTART` | `true` | After an upgrade (the `sheepdog` executable on disk changed) the daemon restarts itself into the new one right away (it checks every minute); only a demo running on the setup page holds it back. A voice session drops for a few seconds and reconnects. `false` leaves the restart to you (`sheepdog update` restarts it); the pages and `sheepdog status` still say the update is installed. `sheepdog update` itself always restarts the daemon right away. |


## `[panel]`

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `panel.auto_update` | `SHEEPDOG_PANEL_AUTO_UPDATE` | `true` | After an upgrade, the daemon replaces the herdr-app panel (`<herdr-app home>/mods/sheepdog`) and the Sheepdog layout (`layouts/sheepdog.json`) with the versions built into it, when `sheepdog setup` installed them and you have not changed a file (checked against `.sheepdog-install.json` in the panel folder). herdr-app reloads the panel by itself. A panel you changed, or one that was not installed by `sheepdog setup`, is never touched: the panel shows "A newer panel is available" and `sheepdog setup` updates it. With this on, `sheepdog setup` updates an unchanged panel without asking. The daemon never creates the panel folder. `false` turns the replacement off; the notice stays. Logged as `panel.updated`. |

## `[computer]`

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `computer.name` | `SHEEPDOG_COMPUTER_NAME` | the system's computer name | What the apps call this computer (`GET /api/hello` `computer.name`). Empty uses macOS's computer name (System Settings ▸ General ▸ Sharing), else the host name. The app may rename it on the phone. The app tells computers apart by the daemon id in `<data_dir>/tls/daemon_id`, made once at first start. |

## Factory settings

These settings live in each factory project's `state.json`, not in the
config file. You change them by asking Sheepdog; it reads the change back
and saves it only when you confirm (`Save` / `Keep current`), and it takes
effect on the next pass ([factory.md](factory.md#how-the-factory-stays-safe)).

| Setting | Default | Range | Meaning |
|---|---|---|---|
| `review_rounds` | `2` | 1–5 | Passing review rounds required covering the head commit `H` before the ladder says `passed` (L8). |
| `max_rounds` | `5` | `review_rounds`–10 | Maximum reviewer rounds per attempt before the ladder stops the task at a `review` recap (L12). |
| `plan_review_rounds` | `1` | 0–1 | Plan review rounds run before newly submitted tasks start (J16, N10). `0` disables plan review and marks nothing; `1` (the default) marks tasks added by `plan apply` or `plan amend` as `unreviewed` and holds them at N10 until the plan review is accepted (failing open as `unavailable` when no plan reviewer can run). |
| `retro_after_rounds_with_majors` | `2` | 2–4 | Consecutive reviewer rounds with `majors > 0` (once round `retro_from_round` is reached) before the ladder treats the task as non-converging (routes to a retro round when `retros_per_task` allows, else opens a `review` recap at L12). |
| `retro_from_round` | `3` | 2–6 | Earliest reviewer round at which the `retro_after_rounds_with_majors` streak triggers non-convergence (routes to a retro round when `retros_per_task` allows, else opens a `review` recap at L12). |
| `checks_grace_minutes` | `5` | 1–60 | Minutes to wait for CI checks to appear on a new head commit (and after a workflow dispatch) before dispatching or waking the coordinator. |
| `ci_stalled_minutes` | `90` | 10–600 | Minutes CI checks may stay pending on a head commit before N36 raises the `ci_stalled` alert and wakes the coordinator once for that head. |
| `main_red_minutes` | `60` | 5–600 | Minutes the base branch's newest finished push run may stay red before the engine tells the oldest N38-held task's worker once per red spell to merge the base and say ready, and wakes the coordinator. |
| `ci_fails_per_hour` | `3` | 1–10 | Distinct commits of a task with a failing CI check run in the last hour (and since the last recap decision) before the task stops at a `ci` recap (N13). |
| `build_hours` | `4` | 1–48 | Hours a worker run may spend in `working` in one attempt (since the last recap decision, accumulated per pass on Go's monotonic clock so machine sleep is excluded) before N14 opens a `time` recap and N6 tells the worker to stop. |
| `flake_reruns` | `1` | 0–3 | How many times the engine re-runs the failed or externally-cancelled jobs of each workflow run per head commit before telling the worker or waking the coordinator (0 disables re-runs). A failed re-run request counts, and nothing is re-run while a check of the PR is still running. |
| `start_minutes` | `2` | 1–15 | Minutes a `starting` run may wait without a usable status before ending as `blank`/`stuck` (R11), minimum run age before `blocked`/`auth` ends as `signed_out` (R14) or an early `exit` marks a resume unresumable (R13), and minimum descendant-process age relative to the agent before a foreground child counts as activity. |
| `idle_grace_seconds` | `20` | 5–120 | Seconds a `working` run must stay `idle`, `done`, or `error` before delivering a held message (R18), detecting a usage limit (R19), or transitioning to `idle` (R20). |
| `quiet_minutes` | `20` | 5–120 | Minutes without activity before an interrupt (R21), and the window within which a second coordinator turn-end error stops the coordinator (J8). |
| `interrupt_seconds` | `90` | 10–600 | Seconds after a quiet-timeout interrupt (R21) before a run that stays quiet is stopped as `stuck` (R22). |
| `review_minutes` | `45` | 10–240 | Maximum live age in minutes of a single reviewer run (accumulated per pass on Go's monotonic clock so machine sleep is excluded) before N29 stops it and 4.8 retries up to `reviewer_retries`. |
| `blocked_minutes` | `10` | 1–120 | Minutes a run may stay `blocked` at a dialog before R29 stops it (`stuck` or `signed_out`). |
| `worker_restarts` | `3` | 0–10 | Maximum counted worker restarts per attempt before the task stops and wakes the coordinator (section 4.8, N5). |
| `reviewer_retries` | `2` | 0–5 | Maximum counted reviewer retries per round after no valid report (or a dirty worktree) before failing to N5 (section 4.8). |
| `ensure_failures` | `3` | 1–10 | Consecutive counted failures on one act key before the task stops at N5 and wakes the coordinator once (a `settled` failure stops at N5 at once; failures while `hc_unavailable` or `github_unavailable` is known are not counted). |
| `ensure_backoff_minutes` | `1` | 1–60 | Base back-off in minutes before retrying a failed act key or restarting a worker run, doubling on each consecutive failure or restart. |
| `coordinator_starts_per_hour` | `3` | 1–10 | Maximum coordinator starts allowed within an hour before J6 holds further restarts. |
| `coordinator_gap_minutes` | `10` | 1–60 | Minimum minutes between coordinator starts before J6 allows a restart. |
| `coordinator_silent_minutes` | `30` | 5–240 | Minutes without a coordinator turn after delivered wakes before J9 stops the coordinator so J7 restarts it. |
| `handoff_minutes` | `5` | 1–30 | Minutes a worker or designer has to write its handoff and stop after its pool reaches `pool_floor_percent` before the engine stops it with `quota` (R31). |
| `heartbeat_minutes` | `60` | 10–600 | Minutes with no wake while the coordinator is idle before J13 sends a heartbeat wake with the status of open tasks. |
| `continues_per_task` | `3` | 0–3 | How many times a task may `continue`. |
| `retros_per_task` | `1` | 0–2 | Maximum retro records a task may use across attempts (0 disables retros); every retro record counts, delta checks included, so at 2 a `FIX` and its delta check use both. |
| `continue_lines` | `400` | 0–500 | A recap's `continue` sets the cap to the changed lines now plus this. |
| `task_size_limit` | `400` | 50–2000 | A planned task estimated above this many changed lines is refused: split it first. |
| `size_cap_factor` | `3` | 1–5 | A task's size cap is this times its `estimate_lines`; past it the task stops at a size recap. |
| `max_running` | `5` | 1–20 | Maximum concurrent tasks; set at a project's first start with `sheepdog factory start --max-running N` and changed later in the settings panel on `/factory`. One extra slot beyond `max_running` is available for a task with `priority: "urgent"` or one the owner just answered. |
| `sweep_minutes` | `5` | 1–60 | Minutes between periodic sweeps of stray factory-labelled terminals, leftover worktrees and branches, local base commits ahead of the last-fetched remote tracking ref, and the shared Codex home (also runs once at daemon start). |
| `pool_floor_percent` | `1` | 0–50 | Minimum percent left required on every provider-supported quota window before starting a coordinator, worker or reviewer on that pool; a pool at or below this floor waits for its reset, and an unreadable reading is unknown and never blocks. |
| `pool_minutes` | `5` | 1–60 | Minutes a shared CodexBar quota reading per provider stays fresh before the engine reads it again; a reading whose window reset time passes is refreshed on the next pass even inside this interval. |
| `disk_full_percent` | `90` | 50–99 | Percent used on the project folder's volume or the data directory's volume at or above which the `disk` stopping alert is raised; clears when a write succeeds and both volumes read below this threshold. |
| `second_reviewer` | `"opus"` | `opus`, `codex` | Older reviewer choice for projects without a `models.reviewer` list. With `codex`, Codex (`gpt-6.2-sol`, read-only) follows Claude opus. Factory Codex runs use their own home under `<data_dir>/factory/codex-home`, which links only your `~/.codex/auth.json`, so they read none of your global `AGENTS.md`, config or skills. |
| `dispatch_workflow` | `""` | a `.yml` or `.yaml` file name under `.github/workflows`: letters, digits, `.`, `_`, `-`, starting with a letter or digit, no path | The one workflow the engine may dispatch on a PR branch when no checks appear past `checks_grace_minutes` (N35), and only if that file exists at the PR head. The engine calls that file's own dispatch endpoint, so a workflow id or display name never selects another workflow. Empty never dispatches: the engine wakes the coordinator instead. Dispatch is opt-in by name because a dispatchable workflow can deploy or release. |
| `models` | *(unset: Claude opus coordinator, Claude sonnet worker, Claude opus then sonnet reviewer — or Codex `gpt-6.2-sol` when `second_reviewer` is `codex` — and Claude opus plan reviewer, all `medium` effort; Claude opus `high` effort `retro`)* | role (`coordinator`, `worker`, `reviewer`, `plan_reviewer`, `retro`, `designer`, `verifier`) → non-empty list of `{cli, model, effort}` (`cli`: `claude`, `codex`, `agy`; `effort`: `low`, `medium`, `high`) | Ordered list of agents to try for each role. `claude`, `codex` and `agy` can run as coordinator, worker and reviewer; only `claude` and `agy` as `retro` and `plan_reviewer`. The first one that is installed, signed in and offered the model is used; a reviewer must differ from the worker. `models.plan_reviewer` falls back to the reviewer list, `models.retro` never does. Factory agy runs never get your `GEMINI_API_KEY`. An explicit `models.reviewer` list wins over `second_reviewer`. |
| `design_gate` | `""` | `owner`, `review`, or `""` | When set to `"owner"`, design tasks (`kind: "design"`) require an owner gate at N30/N31 (equivalent to `gate: "owner"` on the task). |

## What sheepdog stores

Everything is under two directories (and `data_dir` moves the second).
Nothing is sent anywhere except to the model providers you configured.

| Path | What it holds | Kept |
|---|---|---|
| `~/.config/sheepdog/config.toml` | Your settings (mode 0600). | Until you delete it (`sheepdog uninstall` asks). |
| `~/.config/sheepdog/.env` | Your API keys (mode 0600). | Until you delete it. |
| `~/.config/sheepdog/prompts/` | Your prompt overrides, if you made any (`prompts.dir`). | Until you delete it. |
| `~/.local/share/sheepdog/events/YYYY-MM-DD.jsonl` | The event log: every event of the daemon, including **transcripts of what you said**, the voice's and the orchestrator's answers, and agent screen excerpts. | `events.retention_days` (14 days). `sheepdog data clear --events` deletes it now. |
| `~/.local/share/sheepdog/brain/<run>.jsonl`, `<run>.requests.jsonl` | The orchestrator's transcripts and the requests it sent to its model, one pair per daemon run: they include what you said. | `events.retention_days`, counted from the run's start and its last write. Deleted with the event log. |
| `~/.local/share/sheepdog/cards.jsonl` | Cards the orchestrator showed on your screen (`show` tool): markdown notes, agent cards, terminal excerpts and approval prompt snapshots (mode 0600, capped at the newest 500 cards). | `events.retention_days`. Deleted with the event log (`sheepdog data clear --events`). |
| `~/.local/share/sheepdog/notes.jsonl` | The notes the orchestrator wrote down about your agents (its `note` tool). | Until you delete it. |
| `~/.local/share/sheepdog/state.json` | The agent table, aliases, pending questions and your runtime settings (`state.path`). | Overwritten as it changes. |
| `~/.local/share/sheepdog/agent_marks.json` | With the original herdr, which has no labels: for each terminal, how many turns it finished, the last one you looked at, and whether you pinned it (mode 0600). herdr-core keeps these in terminal labels instead. No text from your sessions. | Each terminal's entry is removed when the terminal closes. |
| `~/.local/share/sheepdog/space_mutes.json` | Which spaces you muted notifications for, by folder path, when, until when and from where (mode 0600). No text from your sessions. | A mute is removed when it ends, when you turn it off, or at start when its folder no longer exists. |
| `~/.local/share/sheepdog/wrapups.json` | Wrap-up commands you saved per project folder from the iPhone app: label, shell command and folder path (mode 0600). | Until you delete a command in the app or run `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/attachments/<pane>/` | Photos and files you attached from the iPhone app for an agent (mode 0600). | 7 days. |
| `~/.local/share/sheepdog/plans.json` | Plans an assistant [handed over](commands.md#hand-over-a-plan): title, text, "done when" lines, folder, who sent it, and what became of it (mode 0600). | 90 days after a plan ended or you started or declined it; one nobody starts ends after 14 days. |
| `~/.local/share/sheepdog/push_devices.json` | The phones registered for notifications: device tokens, relay tokens and each phone's notification content key. | Until a phone unregisters. |
| `~/.local/share/sheepdog/logs/sheepdog.log` | The runtime log (`[log]`), secrets redacted. | Rotated at `log.max_size_mb`, `log.max_files` old files. |
| `~/.local/share/sheepdog/logs/stdio.log` | What a background daemon printed outside its log: an error before the log opened, or a crash. Normally empty. | Until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/env-file.json` | The path of the env file the last daemon loaded its keys from, and whether it had them. A path only, no value. | Until you delete it. |
| `~/.local/share/sheepdog/tls/` | This computer's id for the apps (`daemon_id`, 16 random bytes), its TLS key and self-signed certificate (`key.pem`, `cert.pem`; during a renewal also `next_key.pem`, `next_cert.pem`), and when `web.tailscale_https = true` the cached Tailscale certificate and key (`tsnet.crt`, `tsnet.key`). Directory 0700, files 0600. No personal data. | Until you delete it; Reset pairing replaces the self-signed key and certificate. |
| `~/.local/share/sheepdog/assistants.json`, `tls/gateway_key` | Only with `assistants.gateway_url`: the assistants you connected (a name, an id and since when) and the open sign-in, and the key that proves this computer to the gateway (both mode 0600). | Until you delete them. |
| `~/.local/share/sheepdog/devices.json` | The paired phones and browsers: a name, a kind, each one's public key, when it paired and was last seen, and whether it was revoked (mode 0600). No secret: the private keys stay on the devices. | Until you delete it. |
| `~/.local/share/sheepdog/sheepdog.pid` | The running daemon's pid, URL and version (empty when it is stopped). | While it runs. |
| `~/.local/share/sheepdog/update-check.json`, `update-notice.json`, `update-restart.json` | The last answer of the daily update check, when a command last printed the update notice, and the last automatic restart after an upgrade. No personal data. | Until you delete them. |
| `~/.local/share/sheepdog/factory/projects/<id>/state.json`, `log.jsonl` | For each project started with `sheepdog factory start`: the project record, settings, tasks and commits (`state.json`), and the pass log (`log.jsonl`), both mode 0600. `state.json` also keeps a hash of each run's random token, which tells the daemon which run a report comes from ([factory.md](factory.md#how-the-factory-stays-safe)). | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/worktrees/<task>-<attempt>/` | Git worktrees created from the fresh remote base for each factory task attempt (`task/<id>-<slug>`), where workers edit and commit. | Until task cleanup removes a clean worktree, `sheepdog data clear --all`, or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/briefs/<task>.md` | Task brief and outcomes markdown written for a worker handoff (mode 0600), passed by path so resumed/handoff runs read the full specification. | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/reports/<task>-r<n>.md` | Findings and notes read from each accepted review round's terminal report (mode 0600), passed to the worker as a file path when changes are needed. | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/proofs.json` | Verified owner `AnswerProof` records minted for paired-device taps and live voice answers to gated factory asks (`proof_id`, `ask_id`, `option`, `input_kind`, `device_id`, `answered_at`; mode 0600, never spoken words). | 24 hours (pruned on the next mint/check), or until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/factory/pool-cooldowns.json` | Per-candidate quota cooldown reset timestamps recorded when a factory run hits a provider usage limit (mode 0600). | Pruned once expired, or until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/factory/codex-home/` | Shared `CODEX_HOME` directory for factory Codex runs: sheepdog creates only a symlink to your `~/.codex/auth.json` (`$CODEX_HOME` if set) so Codex reads none of your global `AGENTS.md`, config or skills, while Codex writes its own session and log files there (inspected by the sweep and `sheepdog factory doctor`). | Until you delete it or run `sheepdog data clear --all`. |
| `<repo>/.git/config` (`sheepdog.projectId`) | The project id written to local git config by `sheepdog factory start`, so renaming or moving the checkout keeps the same project. | Until you unset `sheepdog.projectId` in the repo. |
| `<git-dir>/sheepdog-proofs/<head>-<n>.log` | Command output logs written in the worktree's git directory (`git rev-parse --absolute-git-dir`, e.g. `<repo>/.git/worktrees/<wt>/sheepdog-proofs/`) when `sheepdog factory report ready` runs `--proof` commands (mode 0600). | Until the worktree's git directory is pruned or deleted. |

`sheepdog data clear --events` deletes the event log, `--all` everything
under `data_dir`; both ask first. `sheepdog uninstall` removes the
service and asks before deleting either directory.

## `[push]`

Phone notifications for the iPhone and iPad app. The three ways to set
them up are in [phone.md](phone.md#notifications).

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `push.mode` | `SHEEPDOG_PUSH_MODE` | unset: `apns` when all four `[push.apns]` keys are set, else `relay` | How notifications reach Apple. `relay`: through sheepdog's shared relay (or your own, `push.relay.url`); the daemon needs no Apple key, and the content is end-to-end encrypted with a key only the phone has, so the relay sees only the device token, the timing, the size and the kind. `apns`: straight to Apple with your own key (`[push.apns]`), for an app you build yourself. `off`: no notifications (phones can still register). |
| `push.relay.url` | `SHEEPDOG_PUSH_RELAY_URL` | sheepdog's shared relay | The relay's base URL, for `push.mode = "relay"`. Point it at your own deployment of `relay/` (relay/README.md) to self-host. |

## `[assistants]`

Lets an assistant on the web, such as Claude, ask your computer how your agents
are doing. Off, and not ready for daily use: there is no shared gateway yet and
no button to connect. For now the assistant can only ask for the status
([what it sees](privacy.md#what-goes-to-which-provider)).

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `assistants.gateway_url` | `SHEEPDOG_ASSISTANTS_GATEWAY_URL` | empty (off) | `https://` and the host name of the gateway your computer dials out to (your own copy of [gateway/](../gateway/README.md)). It dials only while a sign-in is open or an assistant is connected. With the address emptied nothing dials, but the list of your assistants stays: the same address later brings them back. Another address ends the connections here, but the old gateway is not told: remove Sheepdog in the assistant too. `sheepdog doctor` checks that the gateway answers and that the key and the list can be read. Restart the daemon after a change. |

## `[push.apns]`

Direct delivery to the Apple Push Notification service with your own key,
used when `push.mode` is `apns` (or unset with all four keys present). All
four keys are needed; with any one empty, sending is disabled and `push.disabled` at startup says which
are missing (devices can still register, so nothing is lost while the key
is being set up). `config show` prints `key_path` as set/unset only; the
key file's contents are never read into a log.

| Key | Env override | Default | Meaning |
|---|---|---|---|
| `push.apns.key_path` | `SHEEPDOG_APNS_KEY_PATH` | empty (disabled) | The `.p8` APNs auth key (ES256, PKCS#8 PEM) from the Apple Developer account. A leading `~/` is expanded. Keep it mode 600. |
| `push.apns.key_id` | `SHEEPDOG_APNS_KEY_ID` | empty | The auth key's 10-character Key ID (the JWT `kid`). |
| `push.apns.team_id` | `SHEEPDOG_APNS_TEAM_ID` | empty | The Apple Developer Team ID the key belongs to (the JWT `iss`). A key from another team is rejected by APNs with `403 InvalidProviderToken`. |
| `push.apns.topic` | `SHEEPDOG_APNS_TOPIC` | empty | The iOS app's bundle id (`apns-topic`). |

Registered devices, with each phone's relay token and end-to-end content key, persist in `<data_dir>/push_devices.json` (mode 600).
