#!/usr/bin/env bash
# Records the fixed screen-sharing scene on a connected iPhone or iPad with
# xctrace, exports the frame, hitch and signpost tables to XML and prints the
# smoothness table (screen_metrics.py). Recipe: ios/docs/dev/screen-measurement.md.
#
#   measure-screen.sh record --device UDID --label NAME --process PROCESS --out DIR
#                            [--template NAME] [--seconds N]
#   measure-screen.sh table LABEL:PROCESS=EXPORT.xml [...]
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
usage() { sed -n '6,8p' "${BASH_SOURCE[0]}" | sed 's/^# //' >&2; exit 2; }

[[ $# -gt 0 ]] || usage
cmd="$1"; shift
if [[ "$cmd" == table ]]; then
  exec python3 -I "$here/screen_metrics.py" "$@"
fi
[[ "$cmd" == record ]] || usage

device="" label="" process="" out="" template="Animation Hitches" seconds=35
while [[ $# -gt 0 ]]; do
  case "$1" in
    --device) device="$2" ;;
    --label) label="$2" ;;
    --process) process="$2" ;;
    --out) out="$2" ;;
    --template) template="$2" ;;
    --seconds) seconds="$2" ;;
    *) usage ;;
  esac
  shift 2
done
[[ -n "$device" && -n "$label" && -n "$process" && -n "$out" ]] || usage

mkdir -p "$out"
trace="$out/$label.trace"
started="sheepdog.measure-screen.$$"
[[ ! -e "$trace" ]] || { echo "$trace exists; pick another --out or --label" >&2; exit 1; }

echo "Open $label on the device, connect to the Mac and show the scene's web page."
read -r -p "Press Enter to start recording ($seconds s)... "

# xctrace posts a Darwin notification once tracing runs; the cues wait for it.
notifyutil -1 "$started" >/dev/null &
waiter=$!
xcrun xctrace record --device "$device" --template "$template" --instrument os_signpost \
  --all-processes --time-limit "${seconds}s" --notify-tracing-started "$started" \
  --no-prompt --output "$trace" &
recorder=$!
while kill -0 "$waiter" 2>/dev/null; do
  kill -0 "$recorder" 2>/dev/null || { kill "$waiter"; wait "$recorder" || true; echo "xctrace record stopped before tracing started" >&2; exit 1; }
  sleep 0.2
done

# The fixed scene: lead-in, scroll, window drag, video (10 s each).
cue() { printf '%s  %s\n' "$(date +%T)" "$1"; sleep "$2"; }
cue "hands off (lead-in)" 5
cue "SCROLL the long web page up and down" 10
cue "DRAG a window around the Mac's screen" 10
cue "PLAY the video, hands off" 10
wait "$recorder"

# One export per table: xctrace exports only the first table an XPath matches.
exports=""
for schema in displayed-surfaces-interval hitches OSSignpostIntervals; do
  # A template without this table (Metal System Trace has no hitches) is a gap, not an error.
  xcrun xctrace export --input "$trace" --output "$out/$label-$schema.xml" \
    --xpath "/trace-toc/run[@number=\"1\"]/data/table[@schema=\"$schema\"]" || continue
  exports="${exports:+$exports,}$out/$label-$schema.xml"
done
python3 -I "$here/screen_metrics.py" "$label:$process=$exports"
echo "Trace: $trace (do not commit it). Table argument: $label:$process=$exports"
