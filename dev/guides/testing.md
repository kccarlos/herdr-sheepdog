# Testing

How to run every test suite. The rules on what makes a good test are
[at the end of this page](#test-rules); which CI job runs what is in [ci.md](ci.md); prompt and harness changes also need the eval
evidence in [eval/README.md](../eval/README.md).

## The daemon, the browser pages and the panel

From the repository root:

```sh
make test          # go test -race ./...; includes internal/docscheck
make test-web      # the browser pages' and the herdr-app panel's *.test.mjs (needs node)
make test-panel    # only the panel's tests, mods/sheepdog
make vet lint
make eval          # offline eval sets: no network, no keys
```

`go test ./internal/docscheck` checks every relative link in the Markdown
files, every `sheepdog …` command in the user docs, and the facts that
tests pin in the reference docs (for example the
[ws contract](../reference/ws-contract.md) and the
[term contract](../reference/term-contract.md), whose JSON examples round-trip
through the code in `internal/voice/wsproto` and `internal/termproto`).
After a deliberate wire change, regenerate the protocol goldens as
[development.md](development.md) says.

## The app (ios/)

Run these from `ios/`.

```sh
xcodegen generate
xcodebuild -scheme Sheepdog -destination 'platform=iOS Simulator,name=iPhone 17 Pro' -skipPackagePluginValidation build test
```

The unit suite (`SheepdogKitTests`) has about 1,800 tests. `LiveDaemonTests` and
the UI tests that need a daemon skip themselves when none answers on `127.0.0.1:7799`.
For UI tests that tap software keyboard keys (`ShellDemoUITests`, `IPadPortraitKeyboardUITests`), keep the on-screen keyboard visible by disabling Connect Hardware Keyboard (`defaults write com.apple.iphonesimulator ConnectHardwareKeyboard -bool false`) and, on headless simulators that have seen a hardware keyboard, turning off automatic minimization (`xcrun simctl spawn <udid> defaults write com.apple.keyboard.preferences AutomaticMinimizationEnabled -bool false` and `HardwareKeyboardLastSeen -bool false`). On a new simulator iOS's "slide to type" tip can cover all the keys a second or two after the first keyboard comes up: a test that taps keys must tap its Continue button when it shows (`tapKey` in `ShellDemoUITests` does).

**In CI** (`.github/workflows/ios.yml`, GitHub-hosted Macs) a smoke job and
seven shards split the suite (the first Mac job to claim the build compiles
the app and daemon once and shares them as an artifact, plus a `macos` job
runs `SheepdogKitMacTests` and `SheepdogMacTests`); which changes run which jobs is in
[ci.md](ci.md). Each iPhone test job
starts both fixture daemons on free ports with
`scripts/fixture-daemons.sh start` (it also seeds one exchange and restarts
the main daemon, so the history has a restart divider), and passes the
ports as `TEST_RUNNER_SHEEPDOG_FIXTURE_PORT` and
`TEST_RUNNER_SHEEPDOG_FIXTURE_PAIR_PORT`. Smoke runs
`HistoryApprovalUITests` after `scripts/fixture-daemons.sh restart` and
`ReconnectUITests` with `scripts/fixture-daemon-restarter.sh` running. Only
the opt-in recording and screenshot tests skip there.

The vendored Marionette packages (`Vendor/Marionette`) keep their own tests:
`scripts/test-vendored.sh` runs `swift test` for each on the Mac (all
of them, or the packages named; `--list` names them). CI runs it only when
`ios.yml` is started by hand with the `vendored` input.

On a real iPad set to Full Screen Apps (Settings ▸ Multitasking & Gestures),
run with `TEST_RUNNER_SHEEPDOG_FULL_SCREEN_APPS=1`: the window cannot be
resized there, so `IPadUITests.testWindowedControlsClearHeaders` skips.
Without the flag it fails when the window does not shrink.

**A new UI test class** goes into [`scripts/ci-shards.txt`](../../ios/scripts/ci-shards.txt),
in the shortest shard (the plan job fails until it is listed); run
`bash scripts/ci-plan_test.sh` to check.

To run the UI tests for real on your Mac, start the two fixture daemons
from the daemon repository root (`..` from `ios/`). Neither needs a model
key: `--brain=fake` is a scripted local model, and `--voice=off` means there
is no live session. The script does it (`SHEEPDOG_FIXTURE_PORT`,
`SHEEPDOG_FIXTURE_PAIR_PORT` and `SHEEPDOG_FIXTURE_DATA` move it off 7799,
7798 and `/tmp/sd-bugs`; `stop` stops them). The daemons keep their data,
an empty config and their `HOME` in that directory, so they never read
your own `~/.config/sheepdog` (prompts, config) or your herdr socket:

```sh
make build && SHEEPDOG_DAEMON_REPO=$PWD ios/scripts/fixture-daemons.sh start
```

or by hand:

```sh
cd ..   # the repository root; build bin/sheepdog first with make build
mkdir -p /tmp/sheepdog-ios/home /tmp/sheepdog-ios-pair && : > /tmp/sheepdog-ios/config.toml
HOME=/tmp/sheepdog-ios/home SHEEPDOG_DATA_DIR=/tmp/sheepdog-ios SHEEPDOG_STATE_PATH=/tmp/sheepdog-ios/state.json \
  bin/sheepdog serve --config /tmp/sheepdog-ios/config.toml --brain=fake --herdr=mock --voice=off --dev --port 7799 --env-file /dev/null &
HOME=/tmp/sheepdog-ios/home SHEEPDOG_DATA_DIR=/tmp/sheepdog-ios-pair SHEEPDOG_STATE_PATH=/tmp/sheepdog-ios-pair/state.json \
  SHEEPDOG_WEB_BIND=0.0.0.0 SHEEPDOG_WEB_ADVERTISE=127.0.0.1:7798 \
  bin/sheepdog serve --config /tmp/sheepdog-ios/config.toml --brain=fake --herdr=mock --voice=off --dev --port 7798 --env-file /dev/null &

cd ios
xcrun simctl privacy <udid> grant microphone com.github.kccarlos.herdr-sheepdog-ios
xcodebuild -scheme SheepdogUITests -destination 'platform=iOS Simulator,name=iPhone 17 Pro' -skipPackagePluginValidation test
```

- `HistoryApprovalUITests` expects a restart divider, so restart the 7799
  daemon shortly before it runs.
- `ReconnectUITests` skips unless `scripts/fixture-daemon-restarter.sh` is
  running (with the same environment as `fixture-daemons.sh`; it restarts
  the main and voice daemons through it).
- `ReviewScreenshotsUITests` writes review screenshots of the app. Run it with
  `TEST_RUNNER_SHEEPDOG_SHOTS=light|dark|xxxl` against a fixture daemon on
  7797.
- `ScreenCredentialDeviceTests` checks the screen-sharing credential store
  on the real Keychain. Run it on a device with
  `TEST_RUNNER_SHEEPDOG_KEYCHAIN_DEVICE=1`; it needs no human. Without a
  passcode it checks that nothing is saved; with one it saves, sees the item
  without Face ID and forgets it. The Face ID read itself is a manual check
  until the sign-in page exists: on a phone with a passcode, save, then read
  with a reason (Face ID shows the reason; Cancel gives `.cancelled`, not
  `.none`), then Forget and read again (`.none`, no Face ID).
- `AgentScreenUITests` opens an agent window, presses Enter, cancels a
  Ctrl-C and sends a prompt, and writes the agent-window screenshots. Same
  flags as the review screenshots; it needs a daemon with the
  `/api/agents/{pane_id}/screen` and `/input` routes and skips otherwise.

### On a cloud Mac

[`ios/scripts/grok-test.sh`](../../ios/scripts/grok-test.sh) runs one job on a Grok Build cloud Mac, new or used
before, so several can run at once without a Mac of yours. The cloud agent
only runs the script:

```sh
bash ~/grok-test.sh start <ref> <job>   # shard-7, smoke, unit, or HealthUITests,CardsUITests/testX
                                        # go, go-2of3, go/internal/web, web, gateway, mac, browser
bash ~/grok-test.sh wait <id>           # up to 9.5 minutes; again until it prints "## end"
```

- Copy the script out of the checkout first (`git show FETCH_HEAD:ios/scripts/grok-test.sh > ~/grok-test.sh`): `start` checks out `<ref>` and drops every local change, so it refuses to run on another Mac.
- It uses CI's Xcode, simulator, fixture daemons and `ci-xctest.sh`, and clears the app's data, keychain and permissions first. It waits until the machine is quiet, because tests started on a busy one time out; after 12 minutes it tests anyway. CI's four extra runs of the changed tests are not done here.
- `exit=0` means that no test failed and that every class or test you named had one that passed. Skipped tests are counted in the `## result` line. In a `shard-*` job a class may skip itself; the history and reconnect tests may not.
- `20x/ShellDemoUITests/testX` runs a test 20 times without a second try and stops at its first failure; the log has the line and the last steps before each failure.
- An expected failure (`XCTExpectFailure`) in a UI test makes the job red: it can end the test on the spot, and xcodebuild still calls it passed.
- The jobs of the second line need no simulator. `go` is `go test -race` of every package, `go-2of3` the second of three shares for three machines (`internal/factory` is most of one), `go/<package>,<package>` only those; every package must have its result. `web` is `make test-web`, `gateway` a clean `npm ci --ignore-scripts`, the type check and the tests, `mac` the `macos` job of `ios.yml`, `browser` the page checks of `scripts/readme-media` (`/factory`, `/setup` and pairing with a fake camera) in headless Chrome.
- The last line has the log's line count and sha256. Check them: an agent may shorten or change what it passes on. `exit=70` is a machine fault (the simulator did not stay booted, the Mac's sound hangs, the machine started again), not a test result: run the job on another machine.
- A cloud Mac that sleeps between jobs keeps its disk and its build but starts up again, so its simulator boots again. The next job sent at once finds it booted.
- `bash scripts/grok-test_test.sh` tests the script without a cloud Mac, with stand-ins for Xcode, the simulator, Go and npm.

A pass here is evidence for a review; the required check stays `ios.yml`.

## Test rules

Every rule comes from a failure we had. A rule a script can check is a CI gate;
the others are for the writer and the reviewer. A marker is `// <kind>: <reason>`
on the line or the comment above it, and CI lists every marker a PR adds.

A test must not depend on timing, order, speed, the network, the clock or this
machine: wait for a state that lasts instead of sleeping, and use a fake clock
and its own temporary folder. UI tests tap through the helpers in
`ios/Tests/SheepdogUITests/PaneSwitch.swift` (`tapWhenTappable`,
`tapMenuItem(until:)`, `typeWhenFocused`), wait for a label or value with
`waitForText` (`WaitForText.swift`), and launch with
`-sheepdogNoAnimations`, so a tap never lands on something still moving; the
offline demo is launched with `-sheepdogDemoSilent`, since audio can hang on a CI
Mac. Run a new or changed
timing-sensitive or UI test several times before you call it done.

### Checked by CI

Mechanics are in [ci.md](ci.md#test-gates).

- **No sleep added to a test** without `// sleep-ok:`. A 250 ms `Task.sleep` in UIAndLifecycleAuditTests passed only on a retry 30+ times until #958 awaited the task. The poll interval of a loop that already ends on a state or a deadline needs no marker: the last statement of a `while`, `repeat` or `for` that compares the clock and also waits on a state (or leaves through a `break`/`return` in an `if` on a state, not an error return or a failure). A bare sleep, a loop whose only exit is the deadline, a loop over a collection, a closure, a window that only asserts nothing happens and an inner loop's `break` still need one.
- **A changed test must not pass only on a retry** (`IOS_RETRY_GATE`), the one more run of a timed-out test included. In 39 runs 25 tests passed only on a retry.
- **A changed Go test runs 10 times with `-race`.** A 200 ms send budget ran out under `-race` on a slow runner (#983).
- **A changed test stays under its time budget** or says `// slow:`. The first big PR marked six tests instead of speeding them up.
- **No expected failure (`XCTExpectFailure`) in a UI test,** and every UI test class derives from `UITestCase`. With `continueAfterFailure = false` an expected failure ends the test on the spot, and XCTest calls it passed: `isTappable` cut 83 of 10,871 UI test runs short that way in a week (December 2026), and all were green. `ci-xctest.sh` now makes such a run red.
- **Every UI test class is in exactly one shard.** RemoteCardActionsUITests ran in no job (#962).
- **A new UI test says `// ui-only: <reason>`:** the system, gesture, navigation or layout at a real size that a unit test cannot catch. The reviewer judges the reason. Pass 2 found 31 UI tests that could be unit tests.

### Rules that need judgment

1. **Name the mutation that fails the test, and run it.** Break the behaviour where it really lives; if you cannot name a mutation, do not add the test. #989's first cover claim broke `Flock.sections`, but the screen sorts at FlockView.swift:202.
2. **Assert what the user sees.** Break the behaviour and the test fails; restructure the internals with the same result and it still passes. The iPad RenderChurn tests counted redraws and failed while the menu worked; #981 checks the open menu.
3. **Lowest level that can catch it.** Logic goes in SheepdogKit or Go; UI tests cover gestures, navigation, scenes and layout at real sizes. The two flakes that found real bugs were a unit test (#953) and a Go test (#970).
4. **A flaky test is a bug report:** find whether the test or the app is wrong. A test that passes only on a retry is a bug; never answer it with a longer wait, a retry or a skip. #970's watcher returned the cancelled dial error when stopped during its first snapshot.
5. **Prove a flake fix.** Put a delay at the gap: the old test fails every time with CI's message, the new one passes with the delay still in. CardLabel failed 2 of 2 with a 17 s hold, then passed 10 of 10 after #963.
6. **Wait for what you assert.** Wait on the event you then read, not on a neighbour. Three of six Go flakes waited for the send and then read the log line once.
7. **A deadline only bounds a failure.** The pass path waits for an event (await the task, an expectation, a gate the test opens); never assert that something took, or stayed under, a wall-clock time. VoiceEngine's 3 s deadline had 24 retry passes (#958).
8. **After a tap, wait for its effect** (`tapMenuItem(until:)`, a switch's value), never a fixed time or another tap. SettingsMenu and VoiceRobustness lost switch flips even through a wait-then-tap helper; the cause is open.
9. **Start from a state, not the clock.** CardLabel starts its overlay by a launch argument at a screen state, not after a fixed time (#963).
10. **Launches are the cost.** The first query after launch took up to 108 s on slow runners. A helper must not open with a query for something absent (up to 30 s each, PaneSwitch.swift). Share a launch rather than add one; mark a merged test over 60 s `// slow: shares a launch`. Do not relaunch to recover; a relaunch is fine when it is what you test.
11. **Shared state (fixture daemon, simulator, device): do not depend on what another test left.** DemoUITests' `resetAuthorizationStatus(for: .microphone)` undid the job's privacy grant, so VoiceRobustness failed its first try in every shard-4 run.
12. **A test that cannot fail is a finding.** `_ = waitUntil { … }` drops the result (IPadFactory); `png.count > 8000`; a semaphore already used up (#988).
13. **Deleting a test:** name the kept test that catches it, show a mutation failing there, and say what is lost. Five pass-2 deletions were restored when the mutation passed.
14. **A layout test names the size it holds for.** FactorySettingsWords failed every time on an 844 pt iPhone (#963).
15. **Code no job runs is untested,** and a gate fails safe when its input is missing. SHEEPDOG_PROPERTY_FULL is set nowhere; a class outside the shards (#962); #986 "left no test times".

### Keeping the rules alive

- Every CI run lists its retry passes and added markers in the summary. A weekly retry report is planned, not built.
- Before working on a flaky-test list, check each entry against the commits since: 4 of 21 were already fixed.
- A PR that fixes a flaky test replaces a rule's example when its own is better (never add a second), or proposes a check.
- New lessons go into a rule here; counts and status go to the report, not here.
- Switch `IOS_RETRY_GATE` to `all` when the known flaky tests are fixed.
