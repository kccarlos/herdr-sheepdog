#!/bin/bash
# grok-sample.sh: run one demo test and record what the app's main thread waits for (trial)
cd "$(git rev-parse --show-toplevel)/ios" || exit 1
T=$HOME/ci; export RESULTS=$T/res-sample; rm -rf "$RESULTS"; mkdir -p "$RESULTS"
echo "== audio devices"; system_profiler SPAudioDataType 2>&1 | head -30; ps -Ao pid,etime,%cpu,comm | grep -iE "coreaudiod|audiomxd|mediaserverd|speechsynth|voicebank" | grep -v grep | sed 's#/.*/##'
U=$(xcrun simctl list devices booted | grep -oE '[0-9A-F-]{36}' | head -1)
[ -n "$U" ] || { U=$(xcrun simctl list devices available | grep -F "    iPhone 18 Pro (" | tail -1 | grep -oE '[0-9A-F-]{36}'); xcrun simctl boot "$U"; xcrun simctl bootstatus "$U" -b | tail -1; }
export XCTESTRUN=$(ls "$T"/dd/Build/Products/*.xctestrun)
sh scripts/ci-xctest.sh sample "$U" -only-testing:SheepdogUITests/DemoUITests/testTryTheDemoFromTheFirstRun > "$RESULTS/out.txt" 2>&1 & X=$!
n=0; for i in $(seq 1 90); do sleep 4; p=$(pgrep -f 'Sheepdog.app/Sheepdog' | head -1); kill -0 $X 2>/dev/null || break
  [ -n "$p" ] || continue; age=$(ps -o etime= -p "$p" | awk -F: '{print $(NF-1)*60+$NF}')
  if [ "$age" -ge 12 ] && [ $n -lt 3 ]; then n=$((n+1)); sample "$p" 2 -mayDie -file "$RESULTS/s$n.txt" > /dev/null 2>&1; sleep 10; fi; done
wait $X; echo "## test exit $?"
grep -hE "error: -|' (passed|failed)" "$RESULTS"/sample*.log | cut -c1-240 | sort -u | head
for f in "$RESULTS"/s?.txt; do echo "== $(basename $f)"; awk '/Call graph/{p=1} p' "$f" | grep -m1 -A45 "main-thread" | cut -c1-170; done
xcrun simctl spawn "$U" log show --last 6m --predicate 'process == "Sheepdog"' --style compact 2>/dev/null | grep -iE "audio|speech|voice|hang|AVSpeech|AVAudio" | cut -c1-200 | head -30
echo "## end"
