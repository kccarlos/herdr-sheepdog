#!/bin/zsh
export PATH=$HOME/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin
cd $HOME/sheepdog-study/runs && set -a && . ./bench.env && set +a
$HOME/sheepdog-study/runs/tools/livecanary-run2.sh
echo CANARY-DONE
