#!/bin/sh
# Walks a newcomer's path without any key: installs a release into an empty
# HOME, starts `sheepdog demo`, opens its page, waits for the question,
# answers it, and ends the demo. Exits 1 when a step fails or the time is up.
#
#   scripts/release-build.sh v0.0.0-try release   # or any release's files
#   scripts/newcomer.sh release [seconds]         # default 300
#
# Needs curl and jq. It uses no secret and no network beyond this computer.
set -eu

release=$(cd "${1:?usage: newcomer.sh <dir with the release files> [seconds]}" && pwd)
limit=${2:-300}
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
home=$work/home
mkdir -p "$home" "$work/tmp"
pid=
start=$(date +%s)

cleanup() {
	[ -z "$pid" ] || kill "$pid" 2>/dev/null || :
	rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

took() { echo $(($(date +%s) - start)); }
say() { printf '%4ss  %s\n' "$(took)" "$1"; }
die() {
	say "FAIL: $1" >&2
	[ ! -f "$work/demo.log" ] || sed 's/^/      demo: /' "$work/demo.log" >&2
	exit 1
}
# in_time <what>: a pause between two looks, until the time is up.
in_time() {
	[ "$(took)" -lt "$limit" ] || die "$1: not within $limit s"
	sleep 0.5
}
state() { curl -fsS --max-time 10 "$url/api/state"; }

# Nothing of this computer's environment: no key, no config, no sheepdog.
env -i HOME="$home" TMPDIR="$work/tmp" PATH=/usr/bin:/bin SHEEPDOG_NO_SETUP=1 \
	SHEEPDOG_RELEASE_URL="file://$release" sh "$here/install.sh" >"$work/install.log" 2>&1 || {
	cat "$work/install.log" >&2
	die "the install"
}
say "installed: $(sed -n 's/^sheepdog v/v/p' "$work/install.log")"

env -i HOME="$home" TMPDIR="$work/tmp" PATH=/usr/bin:/bin \
	"$home/.local/bin/sheepdog" demo --no-open >"$work/demo.log" 2>&1 &
pid=$!
until url=$(sed -n 's|.*Open \(http://127.0.0.1:[0-9]*\)/voice.*|\1|p' "$work/demo.log") && [ -n "$url" ]; do
	kill -0 "$pid" 2>/dev/null || die "the demo ended"
	in_time "the demo's address"
done
say "the demo runs"

curl -fsS --max-time 10 "$url/voice" | grep -q 'src="/voice/app.js"' || die "the page"
say "the page is open"

until q=$(state | jq -ce '.questions[0] // empty'); do
	in_time "a question"
done
say "a question: $(printf %s "$q" | jq -r '"\(.agent) asks, first option \(.options[0].label)"')"

# The request the page sends for a tap on the first option.
printf %s "$q" | jq -c '{id, option: .options[0].index}' |
	curl -fsS --max-time 30 -H 'Content-Type: application/json' -H "Idempotency-Key: newcomer-$pid" \
		-d @- "$url/api/pending/answer" | jq -e .ok >/dev/null || die "the answer"
label=$(printf %s "$q" | jq -r '.options[0].label')
until state | jq -e --arg l "$label" '(.questions | length) == 0 and any(.agents[]; .last_block.answer == $l)' >/dev/null; do
	in_time "the question to go away"
done
total=$(took)
say "answered, and the question is gone"

kill "$pid"
code=0
wait "$pid" || code=$?
pid=
[ "$code" -eq 0 ] || die "the demo ended with exit $code"
left=$(cd "$home" && find . -type f ! -path ./.local/bin/sheepdog)
[ -z "$left" ] && [ -z "$(ls -A "$work/tmp")" ] || die "the demo left files: $left $(ls -A "$work/tmp")"
[ "$total" -le "$limit" ] || die "it took $total s, the limit is $limit s"
say "PASS: from the install to the answer in $total s"
