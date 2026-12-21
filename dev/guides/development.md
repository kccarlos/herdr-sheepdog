# Development guide

For people working on sheepdog itself. Users: [docs/README.md](../../docs/README.md).
The design decisions are in [`design/`](../README.md#design-records), the code map in
[`architecture.md`](../reference/architecture.md), every config key in
[`docs/config.md`](../../docs/config.md), the commands users run in
[`commands.md`](../../docs/commands.md).

## Developer commands and daemon flags

The developer commands are under `sheepdog dev` (`sheepdog dev --help`);
each also still runs under its older top-level name (`sheepdog eval` =
`sheepdog dev eval`):

| Command | What it does |
|---|---|
| `sheepdog herdr watch` | Print debounced agent state transitions as JSONL; `--once` prints the persisted state table. |
| `sheepdog voice-test` | Stream a WAV (or `--text`) through a Gemini Live session with echo tools; no daemon needed. |
| `sheepdog brain-test` | Run one orchestrator turn against a mock herdr and a screen fixture (`--question`, `--say`, `--provider`; `--fake` needs no network). |
| `sheepdog prompts export` \| `show` | Seed `prompts.dir` from the embedded prompts \| print one file's effective text and source. |
| `sheepdog eval` | The conversation eval sets (`--set assistant\|svp\|regressions\|extracted\|expanded\|all`); offline by default, `--live` calls the model. `eval extract` / `eval expand` build cases from the event log. `eval sim` runs simulated-user conversations graded by an LLM judge (`--live`, `--repeat`, `--fallback-provider`; [`../eval/reports/2026-10-03-eval-campaign.md`](../eval/reports/2026-10-03-eval-campaign.md)). |
| `sheepdog scorecard` | Ear and latency metrics over the event log ([`iteration-2.md`](../archive/iteration-2.md) "Scorecard metrics"). |
| `sheepdog feedback` | The user's feedback marks from the app ("that paused", `POST /api/feedback`), each diagnosed from its 30 s snapshot: model gap, delivery gap, client playback, reply wait (`--last N`, `--format json`; [`ws-contract.md`](../reference/ws-contract.md) "Feedback and drains"). |
| `sheepdog bench` \| `bench validate` | The tier-2 voice benchmark: synthetic speech through a phone emulator into scratch daemons ([`../reference/bench.md`](../reference/bench.md), results in [`../eval/reports/2026-10-03-bench-tier2.md`](../eval/reports/2026-10-03-bench-tier2.md); experiment index in [`eval/README.md`](../eval/README.md)). |
| `sheepdog audio-e2e` | Speak scripted scenarios (macOS `say` + noise) into a running daemon's `/ws` ([`../archive/history/audio-e2e-results.md`](../archive/history/audio-e2e-results.md)). |
| `sheepdog version` \| `help` | Version, commit and build date \| the command list. |

Useful `serve` flags:

```sh
sheepdog serve --voice=off --herdr=mock --dev              # no voice, no herdr: drive it from /debug
sheepdog serve --brain=fake --voice=off --herdr=mock --dev # the orchestrator loop over a scripted model, no key
sheepdog serve --voice=fake --dev                          # a voice with no model or network (private e2e: e2e.md)
sheepdog serve --voice=openai                              # start on GPT-Live (on | gemini | openai | off)
sheepdog serve --brain=off                                 # no orchestrator: code sentences only, nothing sent to a worker
sheepdog serve --cli=off                                   # no read-only CLI lookups
sheepdog serve --verbose --port 8080                       # echo every event to stderr
```

`scripts/e2e/up.sh` starts a private daemon, core and Herdr window to verify a
change end to end ([`e2e.md`](e2e.md)).

`--config`, `--env-file` (default `./.env`) and `--data-dir` point it at
other files.

`/debug` has six tabs: **Swimlane** (every hop between user, voice,
orchestrator and workers with its latency), **Conversation** (the voice session
as a chat), **Supervisor** (the orchestrator's transcript and prompt budget),
**Context** (each model's exact or reconstructed context, step by step;
[`architecture.md`](../reference/architecture.md) "Context capture"),
**Events** (the live event log) and **State** (the state table, the
pending action, fake-event injection). Its header switches the orchestrator
provider and model, the voice provider and the chattiness level at
runtime. **New conversation** (on `/debug` and `/voice`, or saying
"start over" and confirming) resets the orchestrator's transcript and the voice
model's memory but keeps the roster, promises and open prompts.

## How it behaves

The voice relays what you say to the orchestrator; the orchestrator answers, acts on
the workers (`prompt`, `send_keys`, `interrupt`), starts background
read-only **investigations** for questions a screen cannot answer, and
decides what is worth telling you when a worker blocks or finishes. The
contract is [`roles.md`](../reference/roles.md).

- **Promises:** "tell me when auth is done" is recorded and spoken at the
  matching event at every chattiness level; it survives a restart and
  expires after `supervisor.promise_ttl_s`.
- **Stop:** a bare "stop" (or "wait", "cancel", …) is acknowledged at
  once by the daemon and interrupts what is in flight; "never mind" is
  not a stop.
- **The one rail:** a worker's approval prompt is answered only on your
  own recorded words (or a tap) in that turn, with a key from the
  prompt's options. The code enforces it, not a prompt.
- **Prompts:** `sheepdog prompts export` seeds
  `~/.config/sheepdog/prompts/`; edits are picked up on `SIGHUP` or
  `POST /api/prompts/reload` ([`roles.md`](../reference/roles.md) "Prompt
  files").

## Development

Requires Go (`go.mod`), [golangci-lint](https://golangci-lint.run/) v2,
and Node for the browser tests.

```sh
make build         # bin/sheepdog
make run-dev       # serve --voice=off --herdr=mock --dev, for poking at /debug
make test          # go test -race ./...
make test-web      # web/voice, web/debug, web/static, web/setup, web/factory *.test.mjs, and the panel's (skipped without node)
make test-panel    # only the herdr-app panel's tests, mods/sheepdog (`herdr-app check mods/sheepdog` is its load check, run by hand)
make vet lint
make eval          # offline eval sets (no network)
make eval-live     # the small eval sets against the real model (burns quota)
make cross         # dist/sheepdog-darwin-arm64, dist/sheepdog-linux-amd64, dist/sheepdog-linux-arm64
make install       # copy bin/sheepdog to ~/.local/bin/
make changelog     # regenerate CHANGELOG.md
make release-sign TAG=v0.1.0   # local fallback: sign and notarize a release's darwin binary (signing.md)
```

**Protocol goldens.** `testdata/protocol/` holds what the daemon puts on
the wire: every `/ws` and `/term` message, `/api/hello` and `/api/state`.
`internal/web/protocol_golden_test.go` writes the files and fails when
they are stale. The app's `ProtocolGoldenTests` decode the same files, so
a wire change the app cannot read fails the iOS job. After a deliberate
wire change, run `PROTOCOL_GOLDEN_UPDATE=1 go test ./internal/web -run
TestProtocolGoldens` and commit the files with it.

### CI, release and README images

- CI and CD: [ci.md](ci.md).
- Releases (daemon, app, Homebrew, website): [release.md](release.md).
- README and docs images: [readme-media.md](readme-media.md).
- Running the Go, web and app tests: [testing.md](testing.md).

## Known limits

- **agy blocks:** herdr 0.9.0 does not detect Antigravity CLI prompts as
  `blocked` (needs a local agent-detection override or an upstream fix), so
  sheepdog cannot tell you an agy agent is waiting.
- **Self-built iOS apps need their own APNs key or relay**
  ([push.md](../reference/push.md)): the shared push relay (`push.mode = "relay"`,
  on by default) works out of the box for the published TestFlight and App
  Store app, while a self-built app under your own Apple team must configure
  `[push.apns]` or a self-hosted relay for background notifications.
- **Not yet checked on a device:** AirPods and route changes
  ([status-2026-11-25.md](../archive/status-2026-11-25.md)).
