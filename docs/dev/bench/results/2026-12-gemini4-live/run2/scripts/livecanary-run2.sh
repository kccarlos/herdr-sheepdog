#!/bin/zsh
# Livecanary S6 (pre-registration): arms resume and chain (4 resumes),
# AI Studio text turns, 10 rounds; each round runs A1, A2, B in a shuffled
# order (fixed seed). GEMINI_API_KEY comes from op run (the bench key); run 2 (amendment 4).
set -u
ST=$HOME/sheepdog-study/runs/canary
mkdir -p $ST; cd $ST; export GEMINI_API_KEY=$BENCH_GEMINI_API_KEY
for i in {1..10}; do
  order=$(python3 -c "import random; r=random.Random(20261208+$i); a=['A1','A2','B']; r.shuffle(a); print(' '.join(a))")
  for arm in ${=order}; do
    m=gemini-3.8-live; [[ $arm == B ]] && m=gemini-4-live
    for kind in resume chain; do
      d=$ST/out/$arm/$kind; mkdir -p $d
      [[ -f $d/done-$i ]] && continue
      if [[ $kind == resume ]]; then
        ./livecanary -backend aistudio -text-turns -model $m -arm resume -out $d > $d/log-$i.txt 2>&1
      else
        ./livecanary -backend aistudio -text-turns -model $m -arm chain -chain-talk -chain-fill 0 -chain-n 4 -out $d > $d/log-$i.txt 2>&1
      fi
      echo "$(date +%H:%M:%S) round $i $arm $kind exit $?" | tee -a $ST/progress.log
      touch $d/done-$i
    done
  done
done
