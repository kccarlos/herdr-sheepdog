#!/bin/sh
# Diagnostic only (draft branch diag/ui-launch-starvation): samples the
# runner's memory and processes in the background while the UI tests run,
# to find what starves a UI test's app launch on a GitHub-hosted Mac.
#   scripts/ci-sampler.sh start <dir>   # every ${SAMPLE_EVERY:-5} s, appends to <dir>/samples.txt
#   scripts/ci-sampler.sh stop <dir>    # stops it; writes <dir>/test-times.txt
# It reads RESULTS (the xcodebuild logs) to tag each sample with the test
# that was running. It touches no test and no simulator state.
cmd=$1
dir=$2
mkdir -p "$dir"
case "$cmd" in
  start)
    (
      while :; do
        {
          echo "=== sample $(date -u +%Y-%m-%dT%H:%M:%SZ) $(date +%s)"
          log=$(ls -t "$RESULTS"/*.log 2>/dev/null | head -n 1)
          if [ -n "$log" ]; then
            echo "--- last test line ($(basename "$log")): $(grep -E "^Test Case " "$log" | tail -n 1)"
          fi
          echo "--- load $(sysctl -n vm.loadavg)  pressure_level $(sysctl -n kern.memorystatus_vm_pressure_level)  free% $(sysctl -n kern.memorystatus_level)"
          echo "--- memory_pressure: $(memory_pressure -Q 2>&1 | tail -n 1)"
          echo "--- swap: $(sysctl -n vm.swapusage)"
          echo "--- vm_stat"
          vm_stat
          echo "--- top 15 by CPU"
          ps -Ao pid,ppid,pri,state,%cpu,%mem,rss,time,ucomm -r | head -n 16
          echo "--- top 15 by RSS"
          ps -Ao pid,ppid,pri,state,%cpu,%mem,rss,time,ucomm -m | head -n 16
          echo "--- simulator and test processes"
          ps -Ao pid,ppid,pri,state,%cpu,%mem,rss,time,args \
            | grep -E "launchd_sim|SimRenderServer|Sheepdog|xcodebuild|xctest|testmanagerd|XCTRunner|backboardd|SpringBoard" \
            | grep -v grep | cut -c 1-220
        } >> "$dir/samples.txt" 2>&1
        sleep "${SAMPLE_EVERY:-5}"
      done
    ) < /dev/null > /dev/null 2>&1 &
    echo $! > "$dir/sampler.pid"
    echo "sampler started (pid $!), writing $dir/samples.txt"
    ;;
  stop)
    if [ -f "$dir/sampler.pid" ]; then kill "$(cat "$dir/sampler.pid")" 2>/dev/null || true; fi
    # Every test case's wall time from the XCTest logs, slowest first.
    grep -hE "^Test Case '.*' (passed|failed) \([0-9.]+ seconds\)" "$RESULTS"/*.log 2>/dev/null \
      | sed -E "s/^Test Case '-\[([^]]+)\]' (passed|failed) \(([0-9.]+) seconds\).*/\3 \2 \1/" \
      | sort -rn > "$dir/test-times.txt" || true
    grep -hn "Timed out while launching\|never finished bootstrapping" "$RESULTS"/*.log > "$dir/launch-timeouts.txt" 2>/dev/null || true
    echo "$(grep -c '^=== sample' "$dir/samples.txt" 2>/dev/null || echo 0) samples in $dir/samples.txt"
    ;;
  *) sed -n '2,8p' "$0" >&2; exit 2 ;;
esac
