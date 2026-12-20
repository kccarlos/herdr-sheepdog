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
# allowance up to whole minutes. A timed-out test is not run again: xcodebuild
# restarts the test runner and goes on with the next test, and the job fails.
# With REPEAT=<n> (the changed tests) each test runs n times with no retry,
# stopping at its first failure.
name=$1
udid=$2
shift 2
log="$RESULTS/$name.log"
iterate="-retry-tests-on-failure -test-iterations 2"
if [ -n "${REPEAT:-}" ]; then iterate="-run-tests-until-failure -test-iterations $REPEAT"; fi
run() {
  rm -rf "$RESULTS/$name.xcresult"
  xcodebuild test-without-building \
    -xctestrun "$XCTESTRUN" \
    -destination "id=$udid" \
    -collect-test-diagnostics never \
    $iterate \
    -test-timeouts-enabled YES \
    -default-test-execution-time-allowance 180 \
    -maximum-test-execution-time-allowance 600 \
    -resultBundlePath "$RESULTS/$name.xcresult" \
    "$@" > "$log" 2>&1
}
# xcodebuild launches the app with OS_ACTIVITY_DT_MODE=YES, which copies every
# os_log line to a pty that xcodebuild reads. That includes XCTest's own logging
# inside the app, hundreds of lines for each query. On a busy runner xcodebuild
# drains it at a few KB/s, the app's main thread waits on the write, and a query
# times out ("Timed out while evaluating UI query"). NO keeps them out of the pty;
# they stay in the simulator's log.
plutil -replace SheepdogUITests.UITargetAppEnvironmentVariables.OS_ACTIVITY_DT_MODE -string NO "$XCTESTRUN" ||
  { echo "::error::cannot set OS_ACTIVITY_DT_MODE in $XCTESTRUN"; exit 1; }
# MEASUREMENT BRANCH ONLY: keep the screen recordings of tests that pass.
plutil -replace SheepdogUITests.SystemAttachmentLifetime -string keepAlways "$XCTESTRUN" ||
  { echo "::error::cannot set SystemAttachmentLifetime in $XCTESTRUN"; exit 1; }
status=0
run "$@" || status=$?
if [ "$status" -ne 0 ] && grep -q "never finished bootstrapping" "$log" && ! grep -q "^Test Case " "$log"; then
  echo "::warning title=Test runner::the test runner never started ($name); running the tests once more"
  mv "$log" "$RESULTS/$name.first.log"
  status=0
  run "$@" || status=$?
fi
grep '^MEASURE ' "$log" || true # measurement branch only
sh "$(dirname "$0")/ci-test-summary.sh" "$log" "$status"
