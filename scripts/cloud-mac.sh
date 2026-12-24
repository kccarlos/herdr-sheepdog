#!/bin/bash
# Runs one script of this repo on a Grok Build cloud Mac (skill grok-cloud-mac; this file is a copy from there).
#   cloud-mac.sh start <sha> <script> <id>   check out <sha>, run <script> in the background
#   cloud-mac.sh wait <id>                   wait up to 9 minutes, then print the log and
#                                            "## end id= exit= lines= sha256=", or "not finished"
# The script gets $OUT: files it leaves there come back. It keeps its output short: it goes through an agent.
set -u
case "$(scutil --get LocalHostName 2> /dev/null)" in Grok-Build*) ;; *) echo "only on a Grok Build cloud Mac: it drops the checkout's changes"; exit 2 ;; esac
DIR=$HOME/cloud-jobs/${4:-${2:?}}
FILES=/opt/cursor/artifacts   # what the API can download
case "$1" in
  start)
    [ ! -d "$DIR" ] || { echo "started before"; exit 0; }
    cd "$(git rev-parse --show-toplevel)" && git checkout -qf --detach "$2" && git clean -fdq || exit 2
    mkdir -p "$DIR/out"
    screen -dmS "job$4" bash -c 'OUT="$1/out" bash "$2" > "$1/log.txt" 2>&1 < /dev/null; echo $? > "$1/exit"' _ "$DIR" "$3"
    echo "started $4" ;;
  wait)
    [ -d "$DIR" ] || { echo "no job $2"; exit 2; }
    for _ in $(seq 108); do [ ! -f "$DIR/exit" ] || break; sleep 5; done
    [ -f "$DIR/exit" ] || { tail -1 "$DIR/log.txt" | cut -c1-200; echo "not finished: run the same command again"; exit 0; }
    if [ ! -f "$DIR/printed.txt" ]; then
      { mkdir -p "$FILES" || sudo -n sh -c "mkdir -p $FILES && chmod 777 $FILES"; } 2> /dev/null
      { for f in "$DIR"/out/*; do [ ! -f "$f" ] || cp "$f" "$FILES/$2-$(basename "$f")" || echo "could not hand over $f"; done; } >> "$DIR/log.txt" 2>&1
      # Only characters that survive the way to the reader.
      python3 -I -c '
import sys
t = sys.stdin.buffer.read().decode("utf-8", "ignore").replace("\\", "/")
t += "" if t.endswith("\n") else "\n"
sys.stdout.buffer.write("".join(c if c == "\n" or c.isprintable() else " " for c in t).encode())' < "$DIR/log.txt" > "$DIR/printed.txt"
    fi
    cat "$DIR/printed.txt"
    echo "## end id=$2 exit=$(cat "$DIR/exit") lines=$(wc -l < "$DIR/printed.txt" | tr -d ' ') sha256=$(shasum -a 256 < "$DIR/printed.txt" | cut -d' ' -f1)" ;;
esac
