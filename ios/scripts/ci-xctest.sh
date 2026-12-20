#!/bin/sh
# Runs tests from the shared build for ios.yml, then prints the summary
# (scripts/ci-test-summary.sh):
#   scripts/ci-xctest.sh <name> <udid> <xcodebuild test arguments...>
# writes $RESULTS/<name>.log and $RESULTS/<name>.xcresult. A failing test is
# run once more (-test-iterations 2). When the test runner itself never
# starts ("never finished bootstrapping": a simulator that has just booted
# can stall it), no test has run, so the whole run is started once more.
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
    -default-test-execution-time-allowance "${allowance:-180}" \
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
status=0
# TEMP, drop this commit: hang the history test's first try. The app is frozen
# 5 s after it starts, and this try's allowance is 1 minute (XCTest's smallest).
app='/Sheepdog\.app/Sheepdog( |$)'
if [ "$name" = history ]; then
  pkill -9 -f "$app"
  allowance=60
  (until pgrep -f "$app" > /dev/null; do sleep 0.2; done; sleep 5; pkill -STOP -f "$app"; echo "TEMP: froze the app") &
  freezer=$!
fi
run "$name" "$@" || status=$?
if [ "$name" = history ]; then
  kill "$freezer" 2> /dev/null
  pkill -9 -f "$app"
  allowance=180
fi
if [ "$status" -ne 0 ] && grep -q "never finished bootstrapping" "$log" && ! grep -q "^Test Case " "$log"; then
  echo "::warning title=Test runner::the test runner never started ($name); running the tests once more"
  mv "$log" "$RESULTS/$name.first.log"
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
