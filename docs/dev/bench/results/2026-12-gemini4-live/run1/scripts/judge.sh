#!/bin/zsh
# Blind new finished runs, then rejudge every unjudged blind run (4 at a time).
ST=/private/tmp/claude-501/s/316723289911/scratchpad/study
S=$HOME/Documents/herdr-sheepdog-wt-g4study
left=$(codexbar usage --provider claude --no-color | sed -n 's/.*Session: *\([0-9]*\)% left.*/\1/p' | head -1)
if [[ -n $left && $left -le 8 ]]; then echo "claude ${left}% left; skip judging"; exit 2; fi
python3 $ST/blind.py $ST/main/out $ST/main/blind $ST/main/blind-key.json || exit 1
cd $S
todo=()
for d in $ST/main/blind/*(/); do
  grep -q '"segment_judge"' $d/tier3.json || todo+=$d
done
echo "to judge: ${#todo}"
for d in $todo; do
  ./bin/sheepdog bench rejudge --from $d --files 'testdata/bench/tier3/*.json' --judge claude > $d.rejudge.log 2>&1 &
  while (( $(jobs -r | wc -l) >= 4 )); do sleep 2; done
done
wait
grep -L '"segment_judge"' $ST/main/blind/*/tier3.json | wc -l | xargs echo "still unjudged:"
