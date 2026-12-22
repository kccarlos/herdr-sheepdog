# CI and CD

How the GitHub Actions workflows, the self-hosted runners, the iOS jobs and the
release jobs fit together. Split out of [development.md](development.md) on
2026-12-17; the steps for a release are in [release.md](release.md).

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
| A PR that changes `ios/` (Markdown, `ios/docs/` and the paths of the last PR row aside) or `ios.yml`; a manual run | smoke and seven shards, the full suite |
| The same PR while it is a draft, unless it has the `ios-full` label | smoke |
| A PR that changes only the daemon's API: `cmd/`, `internal/web/`, `internal/voice/wsproto/`, `internal/termproto/`, `testdata/protocol/`, `go.mod`, `go.sum` | smoke |
| A PR that changes only what no UI test uses: `ios/Tests/SheepdogKitTests/`, `ios/Tests/SheepdogMacTests/`, `ios/ci_scripts/`, `scripts/testreport.py`, `scripts/testgate.py` (one other `ios/` file, known or not, makes it full) | smoke |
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
and the shards run side by side; the shards do not wait for smoke, because
that would add smoke's whole time to every run. A red job does not cancel the
others (`fail-fast: false`). It did until December 2026, so that a red
smoke stopped the shards; but of the 19 red full attempts on PRs merged from 2026-12-19 to 21,
14 were flakes or runner faults, and 12 cancelled running jobs, 543 Mac
minutes thrown away and run again. The price is that a real red uses its Macs
to the end, up to about 100 Mac minutes. A failed build still stops the
others, and a job that starts after it stops before it boots a simulator.
Each test job prints its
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
A debug build launched with any `-sheepdog…` argument starts no Live
Activity (`DebugLaunch.noLiveActivity`; `-sheepdogDemoLiveActivity` still
shows its sample). A test that ends with the app killed mid-session would
leave its activity behind; when the next `xcodebuild` step reinstalls the app,
the system ends that activity and launches the app in the background to tell
it, and a UI test whose launch joins that background launch runs with no
launch arguments. `ReconnectUITests` checks that its arguments arrived
(`-sheepdogProbeArgs`).

Beside the test jobs, a `macos` job builds `SheepdogKitMac` (the Kit for
the Mac app, [0012-desktop-client.md](../design/0012-desktop-client.md)) and runs
its unit tests (`SheepdogKitMacTests`, the platform-neutral share of
`SheepdogKitTests`) on its own Mac with `xcodebuild -scheme SheepdogKitMac
-destination 'platform=macOS' test`, then the Mac app's (`SheepdogMacTests`,
scheme `SheepdogMac`, hosted in the app, signed ad hoc): no simulator, fixture
daemon or shared build, and nothing waits on it. A failing test there gets no
second run, and the test gates do not cover this job. It runs in the same tiers as the test jobs
(not on `none`), and `ios-summary` needs it. A `workflow_dispatch` run
with the `vendored` input ticked also runs the vendored Marionette packages'
own tests there (`ios/scripts/test-vendored.sh`, `swift test` per package
under `ios/Vendor/Marionette`; opt-in because they add minutes to a job every
PR waits for).
Each test step runs `ios/scripts/ci-xctest.sh`: a failing test is run once
more (`-retry-tests-on-failure -test-iterations 2`) and the job fails only
if it fails twice. A UI test runner that failed to start with a known
runner error (it never finished bootstrapping, timed out waiting for the
AX loaded notification, or was still installing on a busy runner), in a
log with no UI test case and no failed, crashed or timed-out test, gets
one more start; the job summary says so and the first try's log and
result bundle are uploaded (`RUNNER_RERUN`). A test
that passed only on the second run is a flake:
`ios/scripts/ci-test-summary.sh` puts a warning for it on the run, and on a
PR it fails `ios-summary` ([test gates](#test-gates)).
A test that hangs fails after 3 minutes (`-test-timeouts-enabled`;
XCTest rounds to whole minutes) instead of running until the job's limit;
a UI test that needs longer is marked `// slow: <reason>` and sets its own
`executionTimeAllowance`, at most 10 minutes. xcodebuild does not retry a test
stopped this way, so `ci-xctest.sh` does: when one or two tests timed out and
nothing else failed, it runs those once more, with no further retry, and the step
passes only if they pass. Three or more point at a sick runner and stay red, as
does a test that also failed by itself or had a second try already, a run whose
log does not show its end after the last stop (tests may not have run), and a
timeout in a changed test's 4 more runs. Each case gets a "Timed-out test" warning and a section in the job
summary (except in those 4 runs): the allowance, both tries, the last activity
before the stop, and the files of the first try. The `ios-test-results-<job>`
artifact has them (`<step>.log` and `.xcresult`, the second try's as
`<step>.rerun`); after a rerun it is uploaded from a green job too and kept 30
days instead of 7. In `ios-test-times` the test has both times and
`"timed_out": true`; the first is mostly the allowance, not a measured time: for
3 minutes the real stops came after 185 to 218 s. The summary gives a time only
when the log has one. It is not always the test that hung: when
the app's state takes more than 60 s to reach the test runner after a launch,
XCTest gives up and takes a spindump, which took 110 s on a loaded runner, and
the allowance ends before the launch failure is reported. The session log in the
result bundle (`xcrun xcresulttool export diagnostics`) shows it as "getting
spindump" before "exceeded execution time allowance".
It also launches the app with `OS_ACTIVITY_DT_MODE=NO` (set in the
`.xctestrun`): otherwise every `os_log` line, XCTest's own logging of each
query inside the app among them, goes to a pseudo-terminal that xcodebuild
reads, and on a busy runner the app's main thread waits on that write until
queries time out ("Timed out while evaluating UI query"). The app's log stays
in the simulator's unified log.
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

In `ci.yml`, `go test -race` is by far the longest step, so what does not
need it runs beside it, in other required jobs: `go vet` in `lint`, and the
script tests (`plugin-fetch_test.sh`, `install_test.sh`,
`release-build_test.sh`, `packaging/homebrew/tap-update_test.sh`) in
`cross (linux, amd64)`. The `test` job keeps `go test`, the docs check and
the [test gates](#test-gates). Add a new slow check to a short required job,
not to `test`, and do not add it as a job of its own: a check that branch
protection does not require cannot block a merge. `test` has a Go build cache
of its own (`go-test-…-<date>`), saved at most once a day by a green push to
`main` and only read by PRs; `-count=1` keeps cached test results out.

After the tests, each job's Test report step (`scripts/testreport.py`,
from its result bundles through `xcresulttool`) writes to the job summary
its 20 slowest tests, the tests that passed only on a retry, the passed tests
over their time budget (unit 1 s, UI 60 s), the tests stopped at their time
allowance and test-runner crashes (as errors, since neither is an assertion),
and its build and test time, and
uploads every test's time, outcome and retry as the
`ios-test-times-<job>-<attempt>` artifact. CI's `test` job does the same
for `go test -race -json` (the slowest 20 tests and packages, tests over
1 s; `go-test-times-<attempt>`) and lists every sleep (`Task.sleep`,
`sleep(`, `time.Sleep`, `RunLoop.run`) and yield wait (`Task.yield`,
`runtime.Gosched`) in test code as a warning. A `// slow: <reason>` line
directly above a test func exempts it from the budget, and `// slow:` or
`// sleep-ok: <reason>` on or above a wait exempts the wait. So does the poll interval of a loop that already ends on a state or a deadline (`bounded_poll` in `scripts/testreport.py`; the rule is in [testing.md](testing.md#checked-by-ci)). These are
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
archives its TestFlight builds ([dev/guides/xcode-cloud.md](xcode-cloud.md)). A `changes`
job in `ci.yml` (dorny/paths-filter) tells the other jobs whether anything
outside `ios/` changed. On an ios-only PR every required check still starts
and passes, but skips its heavy steps; only the policy guard and the docs
check (`TestMarkdownLinks`, `TestDocCommandsExist` and the file
sizes, `TestSourceFiles`) run, so the app's Markdown links are still checked. Never move this to workflow-level
`paths-ignore`: a required check that never starts stays pending and blocks
the merge. The relay workflow runs only for `relay/**`. The app's tags are
`ios-v*` (they start the TestFlight build); the daemon's releases are `v*`.

The original v1 plan and older run reports are in
[`history/`](../archive/history/).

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
  line above; the poll interval of a bounded loop needs no marker.
- **A changed Go test** runs 10 times with `-race` in the `test` job (3 when
  its first run is over 1 s, so a slow test cannot reach the 15-minute
  timeout); one failure, or a median run over 1 s, fails it. A test that needs
  longer is marked `// slow: <reason>` above its func.
- **An app test that passed only on a retry** (a timed-out test's one more run
  too), or that failed in one attempt of the run and passed in a later one (a
  re-run), fails `ios-summary` when it is one of the PR's changed tests; for
  any other test it is a warning in the summary. A failed run whose only
  failure messages are the app's launch timing out (`Failed to launch … Timed
  out while launching application via Xcode`: no test code ran, a fault of the
  hosted Mac) is a warning for any test, never that error; the times record each
  failed run's messages, and a record without them counts as a real failure.
  `IOS_RETRY_GATE: all` in `ios.yml` fails every one; the default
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

- **A new UI test** (a new func in `SheepdogUITests`, not in the opt-in screenshot
  and recording classes) fails `ios-summary` without `// ui-only: <reason>`
  on the line above or in its doc comment: why a unit test cannot catch it
  (`python3 scripts/testgate.py uitests origin/main`). The `plan` job runs the
  same check first, so a missing reason fails before any Mac starts. Only new
  funcs are checked, no old test; the reviewer judges the reason.

Each marker a PR adds is listed in the job summary and as a notice on its
line, so no exemption is silent. Pushes to `main` skip the gates and keep the
reports: the PR ran them, and a flake on `main` should not hold back its green
commit or a release. They need python3 and fail without it.
