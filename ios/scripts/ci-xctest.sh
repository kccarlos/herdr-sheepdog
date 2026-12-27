#!/bin/sh
# Runs tests from the shared build for ios.yml, then prints the summary
# (scripts/ci-test-summary.sh):
#   scripts/ci-xctest.sh <name> <udid> <xcodebuild test arguments...>
# writes $RESULTS/<name>.log and $RESULTS/<name>.xcresult. A failing test is
# run once more (-test-iterations 2). When the UI test runner failed to
# start with a known runner error (it never finished bootstrapping, timed
# out waiting for the AX loaded notification, or could not be launched
# while still installing: a busy runner Mac) and the log has no UI test
# case and no test outcome (a failed, crashed or timed-out test), the whole
# run is started once more; the first try stays as $RESULTS/<name>.first.log
# and .first.xcresult, RUNNER_RERUN=true in $GITHUB_ENV makes ios.yml upload
# them, and the job summary says so. A test that started and failed, even in
# its launch, is not run again this way.
# A test that failed and never passed makes the step fail, even when xcodebuild
# calls the run succeeded (its retry was skipped).
# A test that hangs fails after its execution time allowance: 3 minutes
# (the unmarked UI tests passed in at most about 110 s on a slow runner), or
# what a test marked "// slow:" sets for itself, at most 10. XCTest rounds an
# allowance up to whole minutes. xcodebuild does not retry a timed-out test: it
# restarts the test runner and goes on with the next one. So when at most two
# tests timed out and nothing else failed, this script runs those once more, with
# no further retry, into $RESULTS/<name>.rerun.log and .rerun.xcresult; the step
# passes only if they all pass. The first try's files stay, and a warning and the
# job summary describe both tries (scripts/testreport.py timeouts decides and
# reports). TIMEOUT_RERUN=true in $GITHUB_ENV makes ios.yml upload them.
# With REPEAT=<n> (the changed tests) each test runs n times with no retry,
# stopping at its first failure, a timeout included.
# An expected failure (XCTExpectFailure) makes the step fail, however it ends:
# with continueAfterFailure = false it ends the test on the spot, and xcodebuild
# still calls that test passed.
# Tests: bash scripts/ci-xctest_test.sh
name=$1
udid=$2
shift 2
log="$RESULTS/$name.log"
iterate="-retry-tests-on-failure -test-iterations 2"
if [ -n "${REPEAT:-}" ]; then iterate="-run-tests-until-failure -test-iterations $REPEAT"; fi
run() { # run <output name> <arguments...>
  out=$1
  shift
  rm -rf "$RESULTS/$out.xcresult"
  xcodebuild test-without-building \
    -xctestrun "$XCTESTRUN" \
    -destination "id=$udid" \
    -collect-test-diagnostics never \
    $iterate \
    -test-timeouts-enabled YES \
    -default-test-execution-time-allowance 180 \
    -maximum-test-execution-time-allowance 600 \
    -resultBundlePath "$RESULTS/$out.xcresult" \
    "$@" > "$RESULTS/$out.log" 2>&1
}
# xcodebuild launches the app with OS_ACTIVITY_DT_MODE=YES, which copies every
# os_log line to a pty that xcodebuild reads. That includes XCTest's own logging
# inside the app, hundreds of lines for each query. On a busy runner xcodebuild
# drains it at a few KB/s, the app's main thread waits on the write, and a query
# times out ("Timed out while evaluating UI query"). NO keeps them out of the pty;
# they stay in the simulator's log.
plutil -replace SheepdogUITests.UITargetAppEnvironmentVariables.OS_ACTIVITY_DT_MODE -string NO "$XCTESTRUN" ||
  { echo "::error::cannot set OS_ACTIVITY_DT_MODE in $XCTESTRUN"; exit 1; }
# A new simulator draws its wallpaper gallery at its boot and again later, on CI about 20 minutes
# after it: PosterBoard starts every poster extension at the same time, and a runner Mac stands
# still for minutes.
# Without PosterBoard the home screen is black; SpringBoard, widgets and app launches do not need it.
# Status 3 of bootout: it was not running. The limit is for a simulator that does not answer.
posterboard() { perl -e 'alarm 60; exec @ARGV' xcrun simctl spawn "$udid" launchctl "$1" user/foreground/com.apple.PosterBoard; }
if posterboard disable; then posterboard bootout; else false; fi
case $? in
  0 | 3) ;;
  *) echo "::warning title=Simulator wallpapers::cannot turn PosterBoard off; its wallpapers may slow the tests down" ;;
esac
unfinished() { # the last word of every way out below
  ended=$?
  # -retry-tests-on-failure calls the run succeeded when the retry of a failed
  # test is skipped, so a test that failed and passed in no later try fails here.
  never=$(cat "$RESULTS/$name.log" "$RESULTS/$name.rerun.log" 2>/dev/null |
    sed -nE "s/^Test Case '-\[([^]]+)\]' (passed|failed) .*/\2 \1/p" |
    awk '{ t = $2 " " $3 } $1 == "failed" { f[t] = 1 } $1 == "passed" { delete f[t] } END { for (t in f) print t }' | sort)
  if [ "$ended" -eq 0 ] && [ -n "$never" ]; then
    echo "$never" | while read -r t; do
      echo "::error title=Failed test::$t failed and never passed (its retry was skipped or did not run)"
    done
    ended=1
  fi
  tests=$(sed -nE 's/^.*Expected failure in -\[([^]]+)\]: .*/\1/p' "$RESULTS/$name.log" "$RESULTS/$name".*.log 2>/dev/null | sort -u)
  [ -n "$tests" ] || exit "$ended"
  echo "$tests" | while read -r t; do
    echo "::error title=Expected failure::$t recorded an expected failure, which can end a test early and still call it passed"
  done
  [ "$ended" -ne 0 ] || ended=1
  exit "$ended"
}
trap unfinished EXIT
rm -f "$RESULTS/$name.first.log" "$RESULTS/$name.rerun.log" # an older run's, in a reused folder
status=0
run "$name" "$@" || status=$?
runner_error=$(grep -oE -m1 "never finished bootstrapping|failed to initialize for UI testing|Failed to install or launch the test runner" "$log" | head -n 1)
if [ "$status" -ne 0 ] && [ -n "$runner_error" ] &&
  ! grep -qE "^Test Case '-\[SheepdogUITests\.|^Test Case '.*' (failed|exceeded)|^Restarting after unexpected exit|^Failing tests:" "$log"; then
  echo "::warning title=Test runner::the UI test runner ran no test ($name: $runner_error); running the tests once more"
  if [ -n "${GITHUB_ENV:-}" ]; then echo "RUNNER_RERUN=true" >> "$GITHUB_ENV"; fi
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    echo "$name: the UI test runner ran no test ($runner_error); started once more, first try in results/$name.first.log" >> "$GITHUB_STEP_SUMMARY"
  fi
  mv "$log" "$RESULTS/$name.first.log"
  rm -rf "$RESULTS/$name.first.xcresult"
  mv "$RESULTS/$name.xcresult" "$RESULTS/$name.first.xcresult" 2>/dev/null || true
  status=0
  run "$name" "$@" || status=$?
fi
here=$(dirname "$0")
sh "$here/ci-test-summary.sh" "$log" "$status"
if [ "$status" -eq 0 ] || [ -n "${REPEAT:-}" ]; then exit "$status"; fi

# The tests to run once more; none when the failure stands.
tests=$(python3 -I "$here/../../scripts/testreport.py" timeouts "$log") || exit "$status"
echo "Timed out, running once more: $tests"
if [ -n "${GITHUB_ENV:-}" ]; then echo "TIMEOUT_RERUN=true" >> "$GITHUB_ENV"; fi
for arg; do # those tests in place of the step's
  shift
  case $arg in -only-testing:*) ;; *) set -- "$@" "$arg" ;; esac
done
iterate=""
again=0
# shellcheck disable=SC2086 # tests is a list of arguments
run "$name.rerun" $tests "$@" || again=$?
sh "$here/ci-test-summary.sh" "$RESULTS/$name.rerun.log" "$again"
python3 -I "$here/../../scripts/testreport.py" timeouts "$log" "$RESULTS/$name.rerun.log" "$again" || exit "$status"
