# CI and CD

What runs when, and the rules for changing it. How each step works is in the
comments of the workflow or script that does it. The steps for a release are in
[release.md](release.md).

| Workflow | Runs | On |
|---|---|---|
| `ci.yml` | vet, lint, Go tests with `-race`, web tests, the offline eval, cross-builds, the `policy` guard | every PR and `main`; Linux |
| `ios.yml` | the app's tests, by the tiers below | every PR and `main`; GitHub-hosted Macs |
| `changelog.yml` | the `changes/` files, the PR's title, session links and co-author trailers (job `pr-text`, not a required check yet, so a red one does not block a merge) | every PR, again when its text is edited |
| `gateway-health.yml` | asks the shared gateway's `/v1/health`; mails once for each outage; off until the repo variable `GATEWAY_URL` is set | every 5 minutes; GitHub may run it late or skip one |
| `gateway-deploy.yml` | puts the shared gateway on its domain ([gateway-opening.md](gateway-opening.md)) | by hand on `main`, with the host typed; the maintainer approves it in the `gateway` environment |
| `release.yml` | the daemon release, signing and Homebrew ([signing.md](signing.md)) | `v*` tags |
| `gateway.yml`, `relay.yml` | the tests of `gateway/` and `relay/`; `relay.yml` also deploys the relay from `main` ([relay](../../relay/README.md#development)) | PRs and `main` that change that folder |
| `site.yml` | tests and deploys the website ([site.md](site.md#when-it-deploys)) | PRs that change the site, and after each release |
| Xcode Cloud | archives the TestFlight build and runs no tests ([xcode-cloud.md](xcode-cloud.md)) | `ios-v*` tags |

The repo variable `CI_RUNNER` picks where the Linux jobs of `ci.yml`,
`gateway.yml`, `relay.yml` and the release build run: `ubuntu-latest` (set since
2026-10-16) is GitHub's runners; unset, they are the self-hosted ones in Cloud Run
([infra/ci-runners](../../infra/ci-runners/README.md)). A fork's PR always runs
on GitHub's.

## The app's tiers

`ios/scripts/ci-plan.sh` reads the changed paths and picks one:

| Change | Mac jobs |
|---|---|
| A PR that changes `ios/` or `ios.yml`; a manual run | the full suite: smoke, seven shards and `macos` |
| The same PR while it is a draft, unless it has the `ios-full` label | smoke |
| A PR that changes only the daemon's API: `cmd/`, `internal/web/`, `internal/voice/wsproto/`, `internal/termproto/`, `testdata/protocol/`, `testdata/pair/`, `internal/projects/testdata/`, `internal/voicecall/testdata/`, `go.mod`, `go.sum` | smoke |
| A PR that changes only what no UI test uses: `ios/Tests/SheepdogKitTests/`, `ios/Tests/SheepdogMacTests/`, `ios/ci_scripts/`, `scripts/testreport.py`, `scripts/testgate.py` | smoke |
| A push to `main` with any of the above since main's last green run | smoke |
| Anything else: Markdown (also in `ios/`), other Go code, the web pages | none |

**Macs are scarce.** The account runs five macOS jobs at once and a full run needs
nine. So open app PRs as drafts, mark one ready once, after its reviews and the
local check, and take app PRs through one integration branch at a time. Keep
Go-only PRs apart, so they do not queue behind it. Any label added to a PR
restarts its run.

Smoke is the unit tests and the UI tests closest to the daemon's API.
`ios/scripts/ci-shards.txt` says which job runs which UI test class; a new class
goes into the shortest shard, or the `plan` job fails.

**A red Mac job does not cancel the others.** It did until December 2026. Of the 19
red full attempts on PRs merged from 2026-12-19 to 21, 14 were flakes or runner
faults, and 12 cancelled running jobs: 543 Mac minutes thrown away and run
again. The price is up to about 100 Mac minutes for a real red. A failed build still
stops the others.

## Rules for changing CI

- **macOS runners and secrets.** A macOS runner or `xcodebuild` may appear only in
  `ios.yml`, which reads no secret, and in a `release.yml` job in the `release`
  environment (the maintainer approves it; `v*` tags only). No signing
  certificate or App Store Connect key for the app goes into GitHub. The
  `policy` job enforces it (`scripts/workflow-policy.sh`).
- **Never use workflow-level `paths-ignore`.** A required check that never starts
  stays pending and blocks the merge. A job that has nothing to do starts and
  passes: on an ios-only PR `ci.yml` runs only the policy guard and the docs
  check.
- **Require `ios-summary`,** not the `tests (…)` checks, which come and go with the
  tier. A draft's run reports as `ios-summary (draft, smoke only)`, so a PR has
  no green `ios-summary` before its full run.
- **Put a new slow check into a short required job,** such as `lint` or
  `cross (linux, amd64)`: not into `test`, the longest, and not into a job of its
  own, since a check that is not required cannot block a merge.

## Reading a red app run

- **The `ios-test-results-<job>` artifact** has the logs and result bundles, the
  first try's too.
- **"Timed-out test":** it is not always the test that hung. When the app's state
  takes more than 60 s to reach the test runner, XCTest takes a spindump, which
  used up the test's 3 minutes on a loaded runner. The result bundle's session log
  (`xcrun xcresulttool export diagnostics`) then says "getting spindump" before
  "exceeded execution time allowance".
- **"does not have a process ID":** the app did start. `testmanagerd` in the
  simulator learns of it on a background-priority thread, which waits in a queue
  with the simulator's other background work; XCTest gives up after 60 s.
  `simulator-launch.log` shows it: "reported to RB as running", then much later
  "passing update … running foreground". `cpu.log` says who used the CPU
  meanwhile. What fills the queue is not known. Launches over 10 s late on
  2026-12-22: 16 of 256 with Spotlight on, 2 of 108 with it off (p 0.11, not
  settled); 7 of 92 with the simulator's `apsd`, 5 of 92 without. `apsd`
  reconnects about 500 times a minute on these Macs and makes the queue longer.
- **A UI test that ran without its launch arguments:** an earlier test left a Live
  Activity behind, and the system launched the app in the background to end it.
  That is why a debug build with any `-sheepdog…` argument starts no Live
  Activity.
- **"extract.actionsdata … no such file" and "no Siri model":** the build left the
  App Intents metadata out, with only "warning: Metadata extraction skipped, no
  AppIntents.framework dependency found" in `build.log`. A Debug target with a
  debug dylib links `X.debug.dylib` and `__preview.dylib` side by side, and both
  write `X_dependency_info.dat`, which the extraction reads; when the preview one
  is last, AppIntents is not in it. CI builds with `ENABLE_DEBUG_DYLIB=NO`. A
  local Debug build can still hit it. A Release archive (TestFlight) has one link
  for each target.

## Test gates

On a PR, CI fails on what makes tests flaky or slow, but only in tests the PR adds
or changes: a changed line inside the test's func or in the comments right above
it. Tests on `main` only get reports. `scripts/testgate.py` is the code; try it on
your committed changes with `python3 scripts/testgate.py waits origin/main` (or
`go`, or `uitests`).

| Gate | Fails when | Marker that exempts it |
|---|---|---|
| Sleeps | a sleep is added to test code; the poll interval of a loop that ends on a state or a deadline is fine | `// sleep-ok: <reason>` on the line or above |
| Changed Go test | one of 10 runs with `-race` fails (3 runs when the first takes over 1 s), or the median is over 1 s | `// slow: <reason>` above the func, for the time only |
| Changed app test | one of 4 more runs without a retry fails, or the median is over 1 s (unit) or 60 s (UI) | `// slow: <reason>`, for the time only |
| Retry | a changed app test passed only on a retry or in a later attempt; for other tests it is a warning | none: fix the flake, in its own PR when it is not yours |
| New UI test | it does not say why a unit test cannot catch it | `// ui-only: <reason>` |

- A flake of a changed test is kept for that commit, so a re-run or a label does not
  clear it.
- An app launch that timed out before any test code ran is the runner's fault and
  only a warning.
- A test that failed and never passed in a later try (its retry was skipped) fails
  its test job (`ci-xctest.sh`), although xcodebuild calls such a run succeeded.
- `IOS_RETRY_GATE: all` in `ios.yml` would fail every retry pass. `changed` is
  temporary, until the known flaky tests are fixed.
- Every marker a PR adds is listed in the job summary, so no exemption is silent.
