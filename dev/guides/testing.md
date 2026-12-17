# Testing

How to run every test suite. Rules on what makes a good test are in
[AGENTS.md](../../AGENTS.md) and [CONTRIBUTING.md](../../CONTRIBUTING.md); which CI job
runs what is in [ci.md](ci.md); prompt and harness changes also need the eval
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

The unit suite (`SheepdogKitTests`) has about 1,250 tests. `LiveDaemonTests` and
the UI tests that need a daemon skip themselves when none answers on `127.0.0.1:7799`.
For UI tests that tap software keyboard keys (`ShellDemoUITests`, `IPadPortraitKeyboardUITests`), keep the on-screen keyboard visible by disabling Connect Hardware Keyboard (`defaults write com.apple.iphonesimulator ConnectHardwareKeyboard -bool false`) and, on headless simulators that have seen a hardware keyboard, turning off automatic minimization (`xcrun simctl spawn <udid> defaults write com.apple.keyboard.preferences AutomaticMinimizationEnabled -bool false` and `HardwareKeyboardLastSeen -bool false`).

**In CI** (`.github/workflows/ios.yml`, GitHub-hosted Macs) a smoke job and
seven shards split the suite (the first Mac job to claim the build compiles
the app and daemon once and shares them as an artifact, plus a `macos` job
runs `SheepdogKitMacTests`); which changes run which jobs is in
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
  the main daemon through it).
- `ReviewScreenshotsUITests` writes the screenshots below. Run it with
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
