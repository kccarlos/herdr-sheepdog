#!/bin/zsh
# Run 2: blind finished runs, then rejudge every unjudged blind run, 2 at a time
# (amendment 4). Run as a gui-session LaunchAgent so claude -p uses the Keychain.
export PATH=$HOME/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin
R=$HOME/sheepdog-study/runs
S=$HOME/sheepdog-study/wt
cd $R; JOBS=${JOBS:-$(cat $R/tools/judge.jobs 2>/dev/null)}
if pgrep -f "tools/driver.py" >/dev/null; then echo "voice runs going; not judging"; exit 2; fi
python3 $R/tools/blind.py $R/main/out $R/main/blind $R/main/blind-key.json --seed 20261208 || exit 1
cd $S
todo=()
for d in $R/main/blind/*(/); do
  grep -q '"segment_judge"' $d/tier3.json || todo+=$d
done
echo "$(date +%T) to judge: ${#todo}"
for d in $todo; do
  free=$(memory_pressure | sed -n 's/.*percentage: //p' | tr -d '%')
  while (( free < 20 )); do echo "memory free $free%; waiting"; sleep 60; free=$(memory_pressure | sed -n 's/.*percentage: //p' | tr -d '%'); done
  ./bin/sheepdog bench rejudge --from $d --files 'testdata/bench/tier3/*.json' --judge claude > $d.rejudge.log 2>&1 &
  # jobs -r is empty in a non-interactive zsh under launchd: count real processes
  while (( $(pgrep -f "sheepdog bench rejudge" | wc -l) >= ${JOBS:-2} )); do sleep 2; done
done
while pgrep -f "sheepdog bench rejudge" >/dev/null; do sleep 5; done
echo "$(date +%T) still unjudged: $(grep -L '"segment_judge"' $R/main/blind/*/tier3.json | wc -l)"
echo JUDGE-DONE
