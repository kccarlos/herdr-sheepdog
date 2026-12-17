# Development guide

For people working on sheepdog itself. Users: [../README.md](../README.md).
The design is in [`design-overview.md`](design-overview.md), the code map in
[`architecture.md`](architecture.md), every config key in
[`CONFIG.md`](../../CONFIG.md), the commands users run in
[`commands.md`](../commands.md).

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
| `sheepdog eval` | The conversation eval sets (`--set assistant\|svp\|regressions\|extracted\|expanded\|all`); offline by default, `--live` calls the model. `eval extract` / `eval expand` build cases from the event log. `eval sim` runs simulated-user conversations graded by an LLM judge (`--live`, `--repeat`, `--fallback-provider`; [`eval/eval-campaign-2026-10-03.md`](eval/eval-campaign-2026-10-03.md)). |
| `sheepdog scorecard` | Ear and latency metrics over the event log ([`iteration-2.md`](iteration-2.md) "Scorecard metrics"). |
| `sheepdog feedback` | The user's feedback marks from the app ("that paused", `POST /api/feedback`), each diagnosed from its 30 s snapshot: model gap, delivery gap, client playback, reply wait (`--last N`, `--format json`; [`ws-contract.md`](ws-contract.md) "Feedback and drains"). |
| `sheepdog bench` \| `bench validate` | The tier-2 voice benchmark: synthetic speech through a phone emulator into scratch daemons ([`bench/README.md`](bench/README.md), results in [`bench/tier2-2026-10-03.md`](bench/tier2-2026-10-03.md); experiment index in [`eval/README.md`](eval/README.md)). |
| `sheepdog audio-e2e` | Speak scripted scenarios (macOS `say` + noise) into a running daemon's `/ws` ([`history/audio-e2e-results.md`](history/audio-e2e-results.md)). |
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
[`architecture.md`](architecture.md) "Context capture"),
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
contract is [`roles.md`](roles.md).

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
  `POST /api/prompts/reload` ([`roles.md`](roles.md) "Prompt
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

### CI/CD

GitHub Actions runs Linux jobs, on self-hosted runners in Cloud Run
worker pools ([infra/ci-runners](../../infra/ci-runners/README.md); repo variable
`CI_RUNNER=ubuntu-latest` switches back to GitHub-hosted): vet, test, lint, web
tests, the offline eval, the policy guard and the cross-compile on every PR, and the
Ubuntu release on `v*` tags. The one exception is `ios.yml`, which runs the iPhone app's tests
on GitHub-hosted Macs (free for a public repository; the `xcode-27`
image, Xcode 27.1 picked with `xcode-select`). A Linux `plan` job reads the
paths a PR or push changes (`ios/scripts/ci-plan.sh tier`) and picks a tier:

Route iOS-tier PRs through one integration branch at a time and run the full
suite once: a full run uses nine Mac jobs (smoke, seven shards and `macos`),
while the account limit is five. Open a PR as a draft (`gh pr create --draft`):
a draft runs at most smoke, and marking it ready (`gh pr ready`, after its
reviews and the local check) runs its full tier once.
Keep Go-only PRs separate so they do not queue behind that integration run.

| Change | Mac jobs |
|---|---|
| A PR that changes `ios/` (Markdown and `ios/docs/` aside), `ios.yml`, `scripts/testreport.py` or `scripts/testgate.py`; a manual run | smoke and seven shards, the full suite |
| The same PR while it is a draft, unless it has the `ios-full` label | smoke |
| A PR that changes only the daemon's API: `cmd/`, `internal/web/`, `internal/voice/wsproto/`, `internal/termproto/`, `testdata/protocol/`, `go.mod`, `go.sum` | smoke |
| A push to `main`, when any of the above changed since main's last green run | smoke |
| Anything else (docs, other Go code, the web UI) | none |

Smoke is the unit tests (`SheepdogKitTests`, which include the protocol
goldens) and the fixture-daemon UI tests closest to the API (pairing,
history, settings, reconnect, questions), about ten minutes of tests; the
shards split the other UI test classes, balanced by their CI durations:
`shard-1` and `shard-6` run the iPad classes on an iPad, the others split
the rest on an iPhone (`shard-5` holds the two classes that run at the
largest text, which are slow on a cloud Mac).
`ios/scripts/ci-shards.txt` lists which job runs which tests, and the
`plan` job fails if a UI test class is in no job or a job mixes iPad and
iPhone tests (`ci-plan.sh check`, tested by `ci-plan_test.sh`), so a new
class cannot be skipped silently.

Every iOS Mac job is a test job (one Mac, one simulator), eight with the
shards (plus the `macos` job below, nine Mac jobs in all): GitHub runs five macOS jobs of an account at once, so the sixth
to ninth wait for a slot, and a separate build job beside the test jobs could
wait for a slot while they wait for it. One
of them, the first to get a Mac (each job that finds no build yet
uploads a tiny claim artifact, and the oldest claim wins; a job named in
advance could get its Mac last while the others wait), builds the app
and its test bundles once
(`build-for-testing` for any simulator, arm64 only, no index store, about
three minutes; twelve with a simulator booting beside it, so it boots its
own only after the upload) and the daemon, and hands Build/Products,
`bin/sheepdog` and the scripts and test sources the tests read to the
others as one zstd tar (an artifact of about 50 MB, kept for a day). The
others boot their simulator meanwhile (two to eight minutes, the biggest
fixed cost of a test job), wait for the boot to finish, then wait for the
artifact (polled through the job's Actions runtime token, as
`actions/download-artifact` itself does; the building job uploads a
marker when its build fails, so they stop at once; when no build has come
10 minutes after its boot, the job with the second-oldest claim builds it
itself and the others wait 20 minutes more), download it and run
`xcodebuild test-without-building -xctestrun` for their tests; they need
no checkout, Go or XcodeGen. A booting simulator slows everything else
on the Mac badly (a download or the daemon's first launch takes minutes
beside it), so nothing but the build runs beside it. A test job less saves
Mac minutes and a test job more saves wall clock. The shards are sized
to finish in about 45 minutes on a slow runner (runner speed varies about
2x), under the 75-minute limit. Smoke
and the shards run side by side and the first that fails cancels the
rest (`fail-fast`); the shards do not wait for smoke, because that would
add smoke's whole time to every run. Each test job prints its
timings (build, boot, download, first test) in the job summary and every test
case with its time in the log. Each iPhone job starts two fixture daemons
on free ports
(`ios/scripts/fixture-daemons.sh`, `--brain=fake --herdr=mock --voice=off`,
with data, config and `HOME` in a temp dir, so they never read the Mac's
`~/.config/sheepdog` or its herdr socket) for its tests; `HistoryApprovalUITests` runs after
a fresh daemon restart, and `ReconnectUITests` with
`ios/scripts/fixture-daemon-restarter.sh` running. `IPadUITests` runs on an
iPad simulator, the rest on the newest iPhone that is not a foldable. Only the opt-in
recording and screenshot tests skip. The tap-flow UI tests launch the app with
`-sheepdogNoAnimations` (debug builds only), which turns UIKit and
SwiftUI animations off, so a tap never lands on a sheet or menu that is
still moving; they tap through helpers that wait for an element to be on
screen and check that the tap landed (`ios/Tests/SheepdogUITests/PaneSwitch.swift`).

Beside the test jobs, a `macos` job builds `SheepdogKitMac` (the Kit for
the Mac app, [desktop-client.md](design/desktop-client.md)) and runs
its unit tests (`SheepdogKitMacTests`, the platform-neutral share of
`SheepdogKitTests`) on its own Mac with `xcodebuild -scheme SheepdogKitMac
-destination 'platform=macOS' test`: no simulator, fixture daemon or shared
build, and nothing waits on it. It runs in the same tiers as the test jobs
(not on `none`), and `ios-summary` needs it. A `workflow_dispatch` run
with the `vendored` input ticked also runs the vendored Marionette packages'
own tests there (`ios/scripts/test-vendored.sh`, `swift test` per package
under `ios/Vendor/Marionette`; opt-in because they add minutes to a job every
PR waits for).
Each test step runs `ios/scripts/ci-xctest.sh`: a failing test is run once
more (`-retry-tests-on-failure -test-iterations 2`) and the job fails only
if it fails twice, and a test runner that never started (once seen on a
simulator that had just booted) gets one more start; a test
that passed only on the second run is a flake:
`ios/scripts/ci-test-summary.sh` puts a warning for it on the run, and on a
PR it fails `ios-summary` ([test gates](#test-gates)).
A test that hangs fails after 3 minutes (`-test-timeouts-enabled`;
XCTest rounds to whole minutes) instead of running until the job's limit;
a UI test that needs longer is marked `// slow: <reason>` and sets its own
`executionTimeAllowance`, at most 10 minutes.
It builds for the simulator only and
uses no secrets. Archives, signing
and TestFlight stay on Xcode Cloud, which runs no tests, and no signing
certificate or App Store Connect key for the app goes into GitHub. The other exception
is `release.yml`'s `sign-macos` job, which signs and notarizes the daemon's
darwin binary and builds, signs, notarizes and staples Sheepdog.app on a
GitHub-hosted Mac in the `release` environment
(maintainer approval, `v*` tags only), followed by the `homebrew` job that
pushes the formula, and the cask when the app signed and verified, to the tap
([signing.md](signing.md)). The `policy` CI
job (`scripts/workflow-policy.sh`, tested by
`scripts/workflow-policy_test.sh`) fails if a macOS runner or `xcodebuild`
appears anywhere else, including a `release.yml` job without
`environment: release`, if `release.yml` reads a secret other than
`GITHUB_TOKEN` outside such a job, or if `ios.yml` reads any secret.

After the tests, each job's Test report step (`scripts/testreport.py`,
from its result bundles through `xcresulttool`) writes to the job summary
its 20 slowest tests, the tests that passed only on a retry, the passed tests
over their time budget (unit 1 s, UI 60 s) and its build and test time, and
uploads every test's time, outcome and retry as the
`ios-test-times-<job>-<attempt>` artifact. CI's `test` job does the same
for `go test -race -json` (the slowest 20 tests and packages, tests over
1 s; `go-test-times-<attempt>`) and lists every sleep (`Task.sleep`,
`sleep(`, `time.Sleep`, `RunLoop.run`) and yield wait (`Task.yield`,
`runtime.Gosched`) in test code as a warning. A `// slow: <reason>` line
directly above a test func exempts it from the budget, and `// slow:` or
`// sleep-ok: <reason>` on or above a wait exempts the wait. These are
reports; on a PR the [test gates](#test-gates) fail on the part of them that
the PR adds. A runner without python3 runs plain `go test` and skips the
reports.

A newer run of a PR or of `main` cancels the older one. On `main` the plan
job diffs against the newest commit whose run passed (`ios-summary` saves it
as a cache entry, `ios-green-main-<sha>`; none found means smoke), so a docs
push that cancels an app push still runs smoke for the app change
(`ci-plan.sh plan`, tested by `ci-plan_test.sh`). Re-running a green main
run finds its own commit, so it runs no Mac job. Adding any label to a PR
starts a new run that cancels the one in progress.

`ios.yml` starts on every PR (no `paths:` filter), so its `ios-summary`
job always reports: it passes when the tier's Mac jobs passed, or when the
tier is none and none ran, and fails otherwise. It is the one iOS check to
require in the branch protection of `main`; the per-job `tests (…)` checks
come and go with the tier and must not be required. A draft's smoke-only run
reports as `ios-summary (draft, smoke only)` instead, so the PR has no green
`ios-summary` until the full run after it is marked ready.

The iPhone app lives in [`ios/`](../../ios/README.md); Xcode Cloud only
archives its TestFlight builds ([ios/docs/dev/xcode-cloud.md](../../ios/docs/dev/xcode-cloud.md)). A `changes`
job in `ci.yml` (dorny/paths-filter) tells the other jobs whether anything
outside `ios/` changed. On an ios-only PR every required check still starts
and passes, but skips its heavy steps; only the policy guard and the docs
check (`TestMarkdownLinks`, `TestDocCommandsExist`) run, so the app's
Markdown links are still checked. Never move this to workflow-level
`paths-ignore`: a required check that never starts stays pending and blocks
the merge. The relay workflow runs only for `relay/**`. The app's tags are
`ios-v*` (they start the TestFlight build); the daemon's releases are `v*`.

The original v1 plan and older run reports are in
[`history/`](history/).

#### Test gates

On a pull request CI fails on what makes tests flaky or slow, but only in
what the PR adds or changes, so old code does not block it
(`scripts/testgate.py`, tested by `scripts/testgate_test.py`; on your
committed changes: `python3 scripts/testgate.py waits origin/main`, or `go`
instead of `waits`). A test counts as changed when an added line, or a deleted
one, is inside its func or in the comments right above it; a test moved to
another file counts as changed (a renamed file does not).

- **A sleep added to test code** fails CI's `test` job: the sleeps of the
  wait report above, on an added line of a `*_test.go` file or of `ios/Tests`.
  Wait for a lasting state with a timeout, or use a fake clock; a wait that
  must be real is marked `// sleep-ok: <reason>` on its line or the comment
  line above.
- **A changed Go test** runs 10 times with `-race` in the `test` job (3 when
  its first run is over 1 s, so a slow test cannot reach the 15-minute
  timeout); one failure, or a median run over 1 s, fails it. A test that needs
  longer is marked `// slow: <reason>` above its func.
- **An app test that passed only on a retry**, or that failed in one attempt
  of the run and passed in a later one (a re-run), fails `ios-summary` when it
  is one of the PR's changed tests; for any other test it is a warning in the
  summary. `IOS_RETRY_GATE: all` in `ios.yml` fails every one; the default
  `changed` is temporary until the known flaky tests are fixed. The failure
  names the test, its job and the attempt whose step log has both runs. No
  marker exempts it: fix the flake, in its own PR when it is not this PR's.
  `ios-summary` also fails when a test job left no test times. Once a commit
  had such a changed-test flake, every later run of that commit fails too (a cache entry
  `ios-gate-failed-<sha>`), so neither a re-run nor a label clears it.
- **A changed app test** runs 4 more times (5 in all), with no retry, in the
  test job that runs its class, after the job's other tests and before
  `HistoryApproval` and `Reconnect` (no extra Mac job or simulator boot); one
  failure fails that job, and a median run over its budget (unit 1 s, UI 60 s)
  without `// slow: <reason>` fails `ios-summary`. A job runs at most 12
  minutes of these, judged by each test's first run (a notice names the tests
  left out); tests of the `HistoryApproval` or `Reconnect` step or of a class
  outside the tier (a draft's smoke) do not run again. The cost is the changed
  tests' time 4 times: a 40 s UI test adds under 3 minutes to its job.

Each marker a PR adds is listed in the job summary and as a notice on its
line, so no exemption is silent. Pushes to `main` skip the gates and keep the
reports: the PR ran them, and a flake on `main` should not hold back its green
commit or a release. They need python3 and fail without it.

### README and docs images

Nothing in `assets/readme/` is edited by hand; each file has a script, run locally (never in CI):

| File | Script | What it needs |
| --- | --- | --- |
| `setup.gif` (the setup page, first run) | `scripts/readme-media/setup.sh` | Go, ffmpeg, a Chromium. It runs a private daemon with no keys on port 18001; a fake key is "checked" by the tool and the QR is not a real pairing code. |
| `app/*.png` (iPhone and iPad screenshots in the README and [iphone-app.md](../iphone-app.md#screenshots)) | `ios/scripts/readme-shots.sh` | Xcode, xcodegen, and the iPhone 18 Pro and iPad Air 11-inch (M4) simulators (`SHOTS_PHONE`, `SHOTS_IPAD`; `SHOTS_SET=factory` for the factory shots alone). It reuses the screenshot hooks of `LaunchReviewScreenshotsUITests`, `RedesignShotsUITests`, `FilesDemoUITests`, `ChangesDemoUITests` and `IPadFactoryUITests`, in the offline demo and `StubDaemon` factory scenes, status bar 9:41. |
| `factory/*.png` (`/factory` screenshots in the README and [factory.md](../factory.md)) | `scripts/readme-media/factory-shots.sh` | Go, python3, and a Chromium (`BROWSER`). Runs a private `--herdr=mock` daemon on port 17820 against fixture projects in `/tmp/sheepdog-demo` (`scripts/readme-media/factory/`), driven by `factory-shots.go`; no keys or real CLIs. |
| the other GIFs and videos | the other scripts in `scripts/readme-media/` | see each script's header |

Look at every image before you commit it: demo names only, no real host, address, key or name. Keep a PNG under 400 KB and a GIF under 3 MB.

## Known limits

- **agy blocks:** herdr 0.9.0 does not detect Antigravity CLI prompts as
  `blocked` (needs a local agent-detection override or an upstream fix), so
  sheepdog cannot tell you an agy agent is waiting.
- **Self-built iOS apps need their own APNs key or relay**
  ([push.md](push.md)): the shared push relay (`push.mode = "relay"`,
  on by default) works out of the box for the published TestFlight and App
  Store app, while a self-built app under your own Apple team must configure
  `[push.apns]` or a self-hosted relay for background notifications.
- **Not yet checked on a device:** AirPods and route changes
  ([status.md](status.md)).
