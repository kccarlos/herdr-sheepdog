# Development guide

Set up a checkout and find the `make` targets in
[CONTRIBUTING.md](../../CONTRIBUTING.md) and the comments in the
[Makefile](../../Makefile); the code map is
[architecture.md](../reference/architecture.md), and what the daemon does and why is
[roles.md](../reference/roles.md).

## Running a daemon to work on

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

`/debug` shows every hop with its latency, each model's context, the live event
log and the state table, and can inject fake events.

`sheepdog dev --help` lists the developer commands (evals, benches, scorecard,
feedback marks, voice and orchestrator tests). What the numbers mean is in
[bench.md](../reference/bench.md), [scorecard.md](../reference/scorecard.md) and
[eval/README.md](../eval/README.md).

## Protocol goldens

`testdata/protocol/` holds what the daemon puts on
the wire: every `/ws` and `/term` message, `/api/hello` and `/api/state`.
`internal/web/protocol_golden_test.go` writes the files and fails when
they are stale. The app's `ProtocolGoldenTests` decode the same files, so
a wire change the app cannot read fails the iOS job. After a deliberate
wire change, run `PROTOCOL_GOLDEN_UPDATE=1 go test ./internal/web -run
TestProtocolGoldens` and commit the files with it.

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
