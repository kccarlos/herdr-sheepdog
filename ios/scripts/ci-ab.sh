#!/bin/bash
# Throwaway: ReconnectUITests again and again on one simulator, with and
# without the simulator's apsd by turns (ABBA...), one xcodebuild each, no retry.
#   ci-ab.sh <udid> <rounds> <first: on|off>
udid=$1 rounds=$2 cond=$3
here=$(dirname "$0")
sim() { xcrun simctl spawn "$udid" "$@"; }
rt=$(xcrun simctl list runtimes --json | python3 -c 'import json,sys; print([r["runtimeRoot"] for r in json.load(sys.stdin)["runtimes"] if r["platform"]=="iOS" and r["isAvailable"]][-1])')
plist=$(ls "$rt"/System/Library/LaunchDaemons/com.apple.apsd*.plist | head -1)
echo "plist $plist"
apsd() {
  if [ "$1" = off ]; then sim launchctl bootout user/foreground/com.apple.apsd; else { sim launchctl bootstrap user/foreground "$plist" || sim launchctl bootstrap system "$plist"; }; fi
  sleep 1
  pgrep -fl 'RuntimeRoot.*/apsd' | sed 's/.*RuntimeRoot/  running: /' || echo "  apsd not running"
}
plutil -replace SheepdogUITests.UITargetAppEnvironmentVariables.OS_ACTIVITY_DT_MODE -string NO "$XCTESTRUN"
mkdir -p "$SHEEPDOG_CONTROL_DIR"
"$here/fixture-daemon-restarter.sh" > "$RUNNER_TEMP/restarter.log" 2>&1 & restarter=$!
export TEST_RUNNER_SHEEPDOG_CONTROL_DIR="$SHEEPDOG_CONTROL_DIR"
taskpolicy -b python3 "$here/ci-stall.py" bg "$RESULTS/bg.txt" & bg=$!
python3 "$here/ci-stall.py" who "$RESULTS/who.txt" & who=$!
xcrun -sdk iphonesimulator clang -arch arm64 -mios-simulator-version-min=26.0 "$here/ci-simbg.c" -o "$RUNNER_TEMP/simbg"
xcrun simctl spawn "$udid" "$RUNNER_TEMP/simbg" "$RESULTS/simbg.txt" & sleep 2; pgrep -fl simbg
now=on
for i in $(seq 1 "$rounds"); do
  if [ "$cond" != "$now" ]; then apsd "$cond"; now=$cond; fi
  sleep 2
  echo "$(date +%s) round $i $cond start" >> "$RESULTS/rounds.txt"
  start=$(date '+%Y-%m-%d %H:%M:%S') t0=$(date +%s) status=0
  xcodebuild test-without-building -xctestrun "$XCTESTRUN" -destination "id=$udid" \
    -collect-test-diagnostics never -test-timeouts-enabled YES \
    -default-test-execution-time-allowance 180 -maximum-test-execution-time-allowance 600 \
    -resultBundlePath "$RESULTS/ab-$i.xcresult" \
    -only-testing:SheepdogUITests/ZzLaunchProbeUITests > "$RESULTS/ab-$i.log" 2>&1 || status=$?
  took=$(( $(date +%s) - t0 ))
  echo "$(date +%s) round $i $cond end" >> "$RESULTS/rounds.txt"
  xcrun simctl spawn "$udid" log show --style compact --start "$start" \
    --predicate '(process == "testmanagerd" OR process == "runningboardd") AND eventMessage CONTAINS "herdr-sheepdog-ios"' > "$RESULTS/ab-$i.launch.log" 2>/dev/null
  python3 "$here/ci-late.py" "$RESULTS/ab-$i.launch.log" "$i" "$cond" "$status" "$took" "$(grep -c 'does not have a process ID' "$RESULTS/ab-$i.log")" | tee -a "$RESULTS/ab.tsv"
  [ "$status" -eq 0 ] && rm -rf "$RESULTS/ab-$i.xcresult"
  # on off off on on off off on ...
  if [ $(( i % 2 )) -eq 1 ]; then [ "$cond" = on ] && cond=off || cond=on; fi
done
kill "$restarter" "$who"; kill -9 "$bg"; pkill -9 simbg
echo "== all"; cat "$RESULTS/ab.tsv"
