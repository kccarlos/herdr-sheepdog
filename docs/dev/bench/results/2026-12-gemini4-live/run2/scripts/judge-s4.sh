#!/bin/zsh
# Run 2, S4: blind the barge-in runs and rejudge them (tier 2, run level), 2 at a time.
export PATH=$HOME/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin
R=$HOME/sheepdog-study/runs; S=$HOME/sheepdog-study/wt
if pgrep -f "tools/driver.py" >/dev/null; then echo "voice runs going; not judging"; exit 2; fi
cd $R && python3 $R/tools/s4.py blind $R/s4/out $R/s4/blind $R/s4/blind-key.json || exit 1
cd $S
todo=()
for d in $R/s4/blind/*(/); do [[ -e $d.rejudged ]] || todo+=$d; done
echo "$(date +%T) to judge: ${#todo}"
for d in $todo; do
  while (( $(pgrep -f "sheepdog bench rejudge" | wc -l) >= 2 )); do sleep 2; done
  ( ./bin/sheepdog bench rejudge --from $d --config $R/s4/config.toml --judge claude > $d.rejudge.log 2>&1 && touch $d.rejudged ) &
  sleep 1
done
while pgrep -f "sheepdog bench rejudge" >/dev/null; do sleep 5; done
echo "$(date +%T) not rejudged: $(for d in $R/s4/blind/*(/); do [[ -e $d.rejudged ]] || echo $d; done | wc -l)"
echo JUDGE-DONE
