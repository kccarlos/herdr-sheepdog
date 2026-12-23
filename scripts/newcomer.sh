#!/bin/sh
# Walks a newcomer's path without any key: installs a release into an empty
# HOME, starts `sheepdog demo`, opens its page, waits for the question,
# answers it, and ends the demo. Exits 1 when a step fails. When the time is
# up, whatever it waits for, it kills all it started and exits 1.
#
#   scripts/release-build.sh v0.0.0-try release   # or any release's files
#   scripts/newcomer.sh release [seconds]         # default 300
#
# Needs curl, jq and perl. It uses no secret and no network beyond this computer.
set -eu

say() { printf '%4ss  %s\n' "$(($(date +%s) - start))" "$1"; }

# The outer run: the walk is a process group of its own, so that the watchdog
# and the cleanup reach the install, the demo and all they start.
if [ -z "${NEWCOMER_WORK:-}" ]; then
	release=$(cd "${1:?usage: newcomer.sh <dir with the release files> [seconds]}" && pwd)
	limit=${2:-300}
	start=$(date +%s)
	work=$(mktemp -d)
	walk=
	dog=
	# shellcheck disable=SC2329 # the trap calls it
	cleanup() {
		[ -z "$dog" ] || kill "$dog" 2>/dev/null || :
		if [ -n "$walk" ] && kill -s TERM -- "-$walk" 2>/dev/null; then
			for _ in 1 2 3 4 5 6 7 8 9 10; do
				kill -s 0 -- "-$walk" 2>/dev/null || break
				sleep 0.5
			done
			kill -s KILL -- "-$walk" 2>/dev/null || :
		fi
		rm -rf "$work"
	}
	trap cleanup EXIT
	trap 'exit 1' HUP INT TERM

	NEWCOMER_WORK=$work NEWCOMER_START=$start perl -e 'setpgrp(0, 0); exec @ARGV or die' sh "$0" "$release" &
	walk=$!
	perl -e 'sleep $ARGV[1]; open(F, ">", $ARGV[2]); kill "KILL", -$ARGV[0]' "$walk" "$limit" "$work/late" &
	dog=$!
	code=0
	wait "$walk" 2>/dev/null || code=$?
	[ ! -f "$work/late" ] || say "FAIL: not done within $limit s; killed after the step above" >&2
	if [ "$code" -ne 0 ]; then
		for log in install demo; do
			[ ! -f "$work/$log.log" ] || sed "s/^/      $log: /" "$work/$log.log" >&2
		done
		exit 1
	fi
	exit 0
fi

# The walk.
release=$1
start=$NEWCOMER_START
work=$NEWCOMER_WORK
home=$work/home
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$home" "$work/tmp"

die() {
	say "FAIL: $1" >&2
	exit 1
}
# still <what>: a pause between two looks, while the demo lives.
still() {
	kill -0 "$pid" 2>/dev/null || die "the demo ended before $1"
	sleep 0.5
}
state() { curl -fsS --max-time 10 "$url/api/state"; }

# Nothing of this computer's environment: no key, no config, no sheepdog.
env -i HOME="$home" TMPDIR="$work/tmp" PATH=/usr/bin:/bin SHEEPDOG_NO_SETUP=1 \
	SHEEPDOG_RELEASE_URL="file://$release" sh "$here/install.sh" >"$work/install.log" 2>&1 || die "the install"
say "installed: $(sed -n 's/^sheepdog v/v/p' "$work/install.log")"

env -i HOME="$home" TMPDIR="$work/tmp" PATH=/usr/bin:/bin \
	"$home/.local/bin/sheepdog" demo --no-open >"$work/demo.log" 2>&1 &
pid=$!
until url=$(sed -n 's|.*Open \(http://127.0.0.1:[0-9]*\)/voice.*|\1|p' "$work/demo.log") && [ -n "$url" ]; do
	still "it said its address"
done
say "the demo runs"

curl -fsS --max-time 10 "$url/voice" | grep -q 'src="/voice/app.js"' || die "the page"
say "the page is open"

until q=$(state | jq -ce '.questions[0] // empty'); do
	still "a question came"
done
say "a question: $(printf %s "$q" | jq -r '"\(.agent) asks, first option \(.options[0].label)"')"

# The request the page sends for a tap on the first option.
printf %s "$q" | jq -c '{id, option: .options[0].index}' |
	curl -fsS --max-time 30 -H 'Content-Type: application/json' -H "Idempotency-Key: newcomer-$pid" \
		-d @- "$url/api/pending/answer" | jq -e .ok >/dev/null || die "the answer"
label=$(printf %s "$q" | jq -r '.options[0].label')
until state | jq -e --arg l "$label" '(.questions | length) == 0 and any(.agents[]; .last_block.answer == $l)' >/dev/null; do
	still "the question went away"
done
say "answered, and the question is gone"

kill "$pid"
code=0
wait "$pid" || code=$?
[ "$code" -eq 0 ] || die "the demo ended with exit $code"
left=$(cd "$home" && find . -type f ! -path ./.local/bin/sheepdog)$(ls -A "$work/tmp")
[ -z "$left" ] || die "the demo left files: $left"
say "PASS"
