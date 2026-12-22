#!/bin/bash
# grok-shard.sh <shard> [ref]: build and run one shard of ios/scripts/ci-shards.txt on a Grok macOS machine (trial).
# With a ref it checks that commit out first. A machine that already ran one keeps its build and its booted simulator.
SHARD=$1; REF=${2:-}; cd "$(git rev-parse --show-toplevel)" || exit 1
[ -z "$REF" ] || { git fetch -q origin "$REF" && git checkout -q --detach FETCH_HEAD || { echo "## end failed: cannot check out $REF"; exit 1; }; }
ROOT=$PWD; T=$HOME/ci; mkdir -p "$T"; export RESULTS=$T/res-$(date +%s); mkdir -p "$RESULTS"
t0=$(date +%s); mark(){ echo "## $1 +$(( $(date +%s) - t0 ))s load $(sysctl -n vm.loadavg)"; }
mark "start $SHARD"; git log -1 --oneline; for x in /Applications/Xcode*.app; do case "$(defaults read "$x/Contents/Info" CFBundleShortVersionString)" in 27.1*) export DEVELOPER_DIR="$x/Contents/Developer";; esac; done
xcodebuild -version | head -1; echo "cpu $(sysctl -n hw.ncpu) mem $(( $(sysctl -n hw.memsize) / 1073741824 ))GB host $(scutil --get LocalHostName)"
( while sleep 60; do echo "$(date +%T) load $(sysctl -n vm.loadavg | cut -d' ' -f2) $(sysctl -n vm.swapusage | grep -oE 'used = [0-9.]+M') top: $(ps -Aro %cpu,comm | sed -n '2,4p' | sed 's#/.*/##' | tr '\n' ' ')"; done > "$RESULTS/mem.log" ) & M=$!
trap 'kill $M 2>/dev/null' EXIT
make build > "$T/daemon.log" 2>&1 || { tail -20 "$T/daemon.log"; echo "## end failed"; exit 1; }
cd ios && xcodegen generate --spec project.yml > "$T/gen.log" 2>&1
xcodebuild build-for-testing -project Sheepdog.xcodeproj -scheme Sheepdog -configuration Debug -destination 'generic/platform=iOS Simulator' -derivedDataPath "$T/dd" -clonedSourcePackagesDirPath "$T/spm" -disableAutomaticPackageResolution -skipPackagePluginValidation ARCHS=arm64 COMPILER_INDEX_STORE_ENABLE=NO > "$T/build.log" 2>&1 || { grep error: "$T/build.log" | head; echo "## end failed"; exit 1; }
mark app-built
case $SHARD in shard-1|shard-6) N='iPad Pro 13-inch (M5)';; *) N='iPhone 18 Pro';; esac
U=$(xcrun simctl list devices available | grep -F "    $N (" | tail -1 | grep -oE '[0-9A-F-]{36}'); echo "$N $U"
if xcrun simctl list devices booted | grep -qF "$U"; then echo "already booted"; else
  xcrun simctl boot "$U"; xcrun simctl bootstatus "$U" -b | tail -1
  xcrun simctl launch "$U" com.apple.Preferences > /dev/null; xcrun simctl terminate "$U" com.apple.Preferences
fi
xcrun simctl privacy "$U" grant microphone com.github.kccarlos.herdr-sheepdog-ios
mark booted
# wait until the machine is quiet: load under 3 twice in a row, at most 12 minutes
q=0; for i in $(seq 1 36); do l=$(sysctl -n vm.loadavg | cut -d' ' -f2 | cut -d. -f1); [ "$l" -lt 3 ] && q=$((q+1)) || q=0; [ $q -ge 2 ] && break; sleep 20; done
mark quiet
export SHEEPDOG_DAEMON_REPO=$ROOT SHEEPDOG_FIXTURE_PORT=7799 SHEEPDOG_FIXTURE_PAIR_PORT=7798 SHEEPDOG_FIXTURE_DATA=$T/fixture
export TEST_RUNNER_SHEEPDOG_FIXTURE_PORT=7799 TEST_RUNNER_SHEEPDOG_FIXTURE_PAIR_PORT=7798 TEST_RUNNER_SHEEPDOG_LIVE_WS=127.0.0.1:7799
./scripts/fixture-daemons.sh start > /dev/null || { echo "## end failed"; exit 1; }
export XCTESTRUN=$(ls "$T"/dd/Build/Products/*.xctestrun)
sh scripts/ci-xctest.sh shard "$U" $(awk -v s="$SHARD" '$1==s{printf "-only-testing:%s ",$2}' scripts/ci-shards.txt) > "$RESULTS/out.txt" 2>&1; e=$?
mark "$SHARD exit $e"
./scripts/fixture-daemons.sh stop > /dev/null
echo "passed $(grep -hcE "^Test Case .* passed" "$RESULTS/shard.log") failed-tries $(grep -hcE "^Test Case .* failed" "$RESULTS/shard.log")"
grep -hE "error: -\[|exceeded execution time" "$RESULTS"/shard*.log | sed -E 's/^.*error: -.SheepdogUITests\.//' | cut -c1-200 | sort | uniq -c | sort -rn | head -14
echo "slowest:"; grep -hE "^Test Case .* (failed|passed)" "$RESULTS/shard.log" | sed -E "s/Test Case '-.SheepdogUITests\.//" | sort -t'(' -k2 -rn | head -8
echo "machine:"; awk 'NR%3==1' "$RESULTS/mem.log" | cut -c1-150 | head -22
echo "## end"
