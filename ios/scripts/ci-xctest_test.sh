#!/usr/bin/env bash
# Tests scripts/ci-xctest.sh with a fake xcodebuild that replays real, cut-down
# logs: when a timed-out test runs once more, with which arguments, what the
# step's status is, and what is left to review. No Mac needed.
# Run: bash scripts/ci-xctest_test.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
logs="$here/../../scripts/testdata/testreport/timeouts"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fails=0
hung=SheepdogUITests/IPadUITests/testAllAgentsEmptyFilterShowsAll
ended="Test Case '-[SheepdogUITests.IPadUITests testAllAgentsEmptyFilterShowsAll]'"

mkdir "$work/bin"
printf '#!/bin/sh\n' > "$work/bin/plutil"
# Call n prints $FAKE/<n>.log, exits with $FAKE/<n>.status and leaves a result bundle.
cat > "$work/bin/xcodebuild" <<'EOF'
#!/bin/sh
n=$(($(wc -l < "$FAKE/calls") + 1))
echo "$*" >> "$FAKE/calls"
while [ "$1" != -resultBundlePath ]; do shift; done
mkdir "$2" && echo "$n" > "$2/run"
cat "$FAKE/$n.log"
exit "$(cat "$FAKE/$n.status")"
EOF
# Answers launchctl in the simulator: $FAKE/launchctl-<disable|bootout> has its exit status, 0 without one.
cat > "$work/bin/xcrun" <<'EOF'
#!/bin/sh
echo "$*, $(($(wc -l < "$FAKE/calls"))) runs before" >> "$FAKE/xcrun"
exit "$(cat "$FAKE/launchctl-$5" 2>/dev/null || echo 0)"
EOF
chmod +x "$work/bin/"*

# try <n> <status> <log file>: what xcodebuild's call n does.
try() { cp "$3" "$FAKE/$1.log"; echo "$2" > "$FAKE/$1.status"; }

new() {
  export FAKE="$work/$1" RESULTS="$work/$1/results"
  mkdir -p "$RESULTS"
  touch "$FAKE/calls"
  echo "$ended passed (57.204 seconds)." > "$FAKE/passed"
  echo "$ended failed (20.100 seconds)." > "$FAKE/failed"
  echo "$ended skipped (0.100 seconds)." > "$FAKE/skipped"
}

# check <name> <want status> <want xcodebuild calls> [text the summary has]: runs the step.
check() {
  local status=0 calls
  (cd "$here/.." && PATH="$work/bin:$PATH" XCTESTRUN=x JOB_NAME=shard-1 GITHUB_ENV="$FAKE/env" GITHUB_STEP_SUMMARY="$FAKE/summary" \
    sh scripts/ci-xctest.sh ipad UDID -only-testing:SheepdogUITests/IPadUITests -only-testing:SheepdogUITests/B) > "$FAKE/out" 2>&1 || status=$?
  calls=$(($(wc -l < "$FAKE/calls")))
  touch "$FAKE/summary" "$FAKE/env"
  expect "$1: status $2" [ "$status" = "$2" ]
  expect "$1: $3 runs" [ "$calls" = "$3" ]
  if [ -n "${4:-}" ]; then
    expect "$1: the summary says: $4" grep -qF -- "$4" "$FAKE/summary"
    expect "$1: one warning" [ "$(grep -c '^::warning title=Timed-out test::' "$FAKE/out")" = 1 ]
  else
    expect "$1: no timeout summary" [ -z "$(grep '^|' "$FAKE/summary")" ]
  fi
}

expect() {
  local name="$1"
  shift
  if "$@"; then echo "ok   $name"; else
    echo "FAIL $name"; fails=$((fails + 1)); sed 's/^/     /' "$FAKE/out" | tail -n 20
  fi
}

# Catches: the rerun with the step's other tests or with a retry, the first
# try's log or bundle overwritten, and a green job that uploads nothing.
new passes
try 1 65 "$logs/killed.log"; try 2 0 "$FAKE/passed"
check "killed, then passes" 0 2 "| $hung | 3 min | timed out (ended after 219 s) | passed in 57 s |"
second="$(sed -n 2p "$FAKE/calls")"
expect "only the killed test, once" [ "$(grep -oE -- '-only-testing:[^ ]+|-test-iterations|-retry-tests-on-failure' <<< "$second")" = "-only-testing:$hung" ]
expect "the first try's log stays" cmp -s "$logs/killed.log" "$RESULTS/ipad.log"
expect "both bundles stay" [ "$(cat "$RESULTS/ipad.xcresult/run" "$RESULTS/ipad.rerun.xcresult/run" | paste -sd' ' -)" = "1 2" ]
expect "ios.yml is told to upload them" grep -qx TIMEOUT_RERUN=true "$FAKE/env"
expect "the summary names the first try's file" grep -qF "\`results/ipad.log\` and \`ipad.xcresult\` in the artifact \`ios-test-results-shard-1\`" "$FAKE/summary"
expect "the summary has the last activity" grep -qF "Wait for com.apple.springboard to idle" "$FAKE/summary"

# Catches a failed, skipped or twice timed-out second try that turns the step green.
new fails; try 1 65 "$logs/killed.log"; try 2 65 "$FAKE/failed"
check "killed, then fails" 65 2 "| failed in 20 s |"
new skips; try 1 65 "$logs/killed.log"; try 2 0 "$FAKE/skipped"
check "killed, then skips" 65 2 "| skipped in 0 s |"
new again; try 1 65 "$logs/killed.log"; try 2 65 "$logs/killed.log"
check "killed twice" 65 2 "| timed out again (3 min) |"

# Catches a rerun of a failure that had its chance or is no timeout.
new many; try 1 65 "$logs/five-killed.log"
check "5 killed" 65 1 "Not run again: 5 tests timed out, more than 2"
expect "no measured time, none claimed" grep -qF "| 6 min | timed out | not run again |" "$FAKE/summary"
expect "5 killed: nothing more to upload" [ ! -s "$FAKE/env" ]
new had-its-retry; try 1 65 "$logs/failed-then-killed.log"
check "failed, then killed" 65 1 "Not run again: the run has failures besides the timeouts"
new cut-short; grep -v "^Test Suite" "$logs/killed.log" > "$FAKE/cut"; try 1 65 "$FAKE/cut"
check "killed, the rest never ran" 65 1 "Not run again: the run did not reach its end"
new plain; try 1 65 "$FAKE/failed"
check "no timeout" 65 1
new green; try 1 0 "$FAKE/passed"
check "green" 0 1

# Catches a test with no pass in a green step: xcodebuild says TEST EXECUTE
# SUCCEEDED (exit 0) when a failed test's retry skips (a real log).
new retry-skipped; try 1 0 "$here/testdata/failed-then-skipped.log"
check "failed, its retry skipped" 1 1
expect "the error names the test" grep -qF "::error title=Failed test::SheepdogUITests.ReconnectUITests testADaemonRestartReconnectsByItselfWithNoBanner failed" "$FAKE/out"
new retry-passed; cat "$FAKE/failed" "$FAKE/passed" > "$FAKE/flaky"; try 1 0 "$FAKE/flaky"
check "failed, then passes on the retry" 0 1

# Catches a runner that ran no UI test (the unit tests passed) failing the
# step without a second start, and a second start hiding a real failure.
init="$here/testdata/runner-init-failed.log"
new runner-init; try 1 65 "$init"; try 2 0 "$FAKE/passed"
check "the UI test runner ran no test, then passes" 0 2
expect "the first start's log stays" cmp -s "$init" "$RESULTS/ipad.first.log"
expect "the first start's bundle stays" [ "$(cat "$RESULTS/ipad.first.xcresult/run")" = 1 ]
expect "ios.yml is told to upload them" grep -qx RUNNER_RERUN=true "$FAKE/env"
expect "the job summary names the step and the error" grep -qF "ipad: the UI test runner ran no test (failed to initialize for UI testing)" "$FAKE/summary"
new runner-init-twice; try 1 65 "$init"; try 2 65 "$init"
check "the UI test runner ran no test twice" 65 2
# Catches a whole-step rerun that hides a real unit test failure: a unit
# test that crashed or ran out of time (no "failed" line for either), and a
# step with no test output at all (a build or xctestrun error), plain and in
# the changed tests' REPEAT=4 runs.
unit() { # unit <crash|timeout|none>: a unit-test-only log
  echo "Test Suite 'Selected tests' started at 2026-12-21 14:58:56.590."
  case $1 in
    crash) echo "Test Case '-[SheepdogKitTests.A b]' started (Iteration 1 of 2)."
      echo "Restarting after unexpected exit, crash, or test timeout in A.b(); summary will include totals from previous launches."
      printf 'Failing tests:\n\tA.b()\n' ;;
    timeout) echo "Test Case '-[SheepdogKitTests.A b]' started (Iteration 1 of 2)."
      echo "Test Case '-[SheepdogKitTests.A b]' exceeded execution time allowance of 3 minutes."
      echo "Test Case '-[SheepdogKitTests.A b]' passed (218.000 seconds)." ;;
    none) echo "xcodebuild: error: Failed to build workspace." ;;
  esac
  echo "** TEST EXECUTE FAILED **"
}
for kind in crash timeout none; do
  new "unit-$kind"; unit "$kind" > "$FAKE/unit"; try 1 65 "$FAKE/unit"; try 2 0 "$FAKE/passed"
  want=""; if [ "$kind" = timeout ]; then want="Not run again"; fi # the timeout report, no rerun
  check "unit $kind, no UI test: not started again" 65 1 "$want"
  new "unit-$kind-repeat"; unit "$kind" > "$FAKE/unit"; try 1 65 "$FAKE/unit"; try 2 0 "$FAKE/passed"
  REPEAT=4 check "unit $kind, REPEAT: not started again" 65 1
done
# Catches a runner-start error that hides a unit test outcome in the same log.
for kind in crash timeout; do
  new "runner-and-unit-$kind"; { unit "$kind"; grep -F "failed to initialize for UI testing" "$init"; } > "$FAKE/unit"
  try 1 65 "$FAKE/unit"; try 2 0 "$FAKE/passed"
  want=""; if [ "$kind" = timeout ]; then want="Not run again"; fi
  check "a runner error and a unit $kind: not started again" 65 1 "$want"
done

# Catches a UI test that an expected failure ended early and xcodebuild calls passed: on the
# first try, on the second try of a stopped test, and in the changed tests' runs.
early() { # the lines of a real run, cut down
  echo "/ci/ios/Tests/SheepdogUITests/PaneSwitch.swift:23: Expected failure in -[SheepdogUITests.IPadUITests testAllAgentsEmptyFilterShowsAll]: Failed to determine hittability of \"x\" Button: Activation point invalid"
  cat "$FAKE/passed"
}
says="::error title=Expected failure::SheepdogUITests.IPadUITests testAllAgentsEmptyFilterShowsAll"
new early; early > "$FAKE/early"; try 1 0 "$FAKE/early"
check "ended early" 1 1
expect "ended early: named" grep -qF "$says" "$FAKE/out"
new early-before; early > "$RESULTS/ipad.first.log"; early > "$RESULTS/ipad.rerun.log"; try 1 0 "$FAKE/passed"
check "ended early in an older run in the same folder" 0 1
new early-second; early > "$FAKE/early"; try 1 65 "$logs/killed.log"; try 2 0 "$FAKE/early"
check "killed, then ended early" 1 2 "| passed in 57 s |"
new early-repeat; early > "$FAKE/early"; try 1 0 "$FAKE/early"
REPEAT=4 check "ended early, REPEAT" 1 1
expect "every UI test class derives from UITestCase" [ -z "$(grep -rnE 'class +[A-Za-z0-9_]+ *: *XCTestCase' "$here/../Tests/SheepdogUITests" | grep -v 'class UITestCase:')" ]
expect "no UI test expects a failure" [ -z "$(grep -rnE 'XCTExpect(Failure|edFailure)|withKnownIssue' "$here/../Tests/SheepdogUITests")" ]

# Catches tests that start with the simulator's wallpapers still on, and a simulator that
# cannot turn them off (another iOS version) failing the step or going unnoticed.
off="simctl spawn UDID launchctl disable user/foreground/com.apple.PosterBoard, 0 runs before
simctl spawn UDID launchctl bootout user/foreground/com.apple.PosterBoard, 0 runs before"
for bootout in 0 3; do
  new "wallpapers-$bootout"; echo "$bootout" > "$FAKE/launchctl-bootout"; try 1 0 "$FAKE/passed"
  check "wallpapers off, bootout $bootout" 0 1
  expect "wallpapers off before the tests, bootout $bootout" [ "$(cat "$FAKE/xcrun")" = "$off" ]
  expect "no warning, bootout $bootout" [ -z "$(grep '^::' "$FAKE/out")" ]
done
for verb in disable bootout; do
  new "wallpapers-no-$verb"; echo 142 > "$FAKE/launchctl-$verb"; try 1 0 "$FAKE/passed"
  check "wallpapers stay on, $verb fails" 0 1
  expect "$verb fails: a warning" [ "$(grep -c '^::warning title=Simulator wallpapers::' "$FAKE/out")" = 1 ]
done

# Catches a changed test's timeout in its 4 more runs run again.
new repeat; try 1 65 "$logs/killed.log"
REPEAT=4 check "REPEAT" 65 1

if [ "$fails" -ne 0 ]; then echo "$fails failed"; exit 1; fi
echo "all passed"
