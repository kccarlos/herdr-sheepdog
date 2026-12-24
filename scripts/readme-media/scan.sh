#!/usr/bin/env bash
# scan.sh: checks pairing with the camera on /voice and /factory in a headless
# Chromium, and takes the pictures of it.
#
#   scripts/readme-media/scan.sh             # the check; pictures go to SHOTS
#   scripts/readme-media/scan.sh docs        # also writes assets/docs/pairing-web-phone.webp
#
# It builds the daemon from this checkout and runs it privately (port 18077, a
# throwaway home, a mock herdr, no keys). The browser's camera is a video file
# that scan-shots.mjs draws with a real pairing code of that daemon; the code is
# dead once the daemon stops. Needs Go, Node 22 and a Chromium (BROWSER; default
# Chrome, else Brave, else Edge) on a computer with a network address.
#
# The daemon listens on 0.0.0.0, not 127.0.0.1: with only a loopback address it
# makes no pairing code, and a page opened on 127.0.0.1 is this computer's own,
# which needs no pairing and offers no scan. Off loopback it speaks only TLS and
# lets only paired devices in, and it runs for the few minutes of the check.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
. "$here/lib.sh"
work=$(mktemp -d -t sheepdog-scan)
shots=${SHOTS:-$(mktemp -d -t sheepdog-scan-shots)}
port=18077
if [ -z "${BROWSER:-}" ]; then
	for b in "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser" \
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"; do
		[ -x "$b" ] && BROWSER=$b && break
	done
fi
[ -n "${BROWSER:-}" ] || { echo "no Chromium found: set BROWSER" >&2; exit 1; }

pid=""
cleanup() {
	if [ -n "$pid" ]; then
		kill "$pid" 2>/dev/null || true
		wait "$pid" 2>/dev/null || true
	fi
	rm -rf "$work"
}
trap cleanup EXIT

mkdir -p "$work"/{home,xdg/config,xdg/data,xdg/state,xdg/cache,data} "$shots"
(cd "$repo" && go build -o "$work/sheepdog" ./cmd/sheepdog)
warm_browser "$BROWSER"
private=(env -i HOME="$work/home" XDG_CONFIG_HOME="$work/xdg/config" XDG_DATA_HOME="$work/xdg/data"
	XDG_STATE_HOME="$work/xdg/state" XDG_CACHE_HOME="$work/xdg/cache" PATH=/usr/bin:/bin:/usr/sbin:/sbin
	SHEEPDOG_COMPUTER_NAME=Studio SHEEPDOG_WEB_BIND=0.0.0.0 SHEEPDOG_WEB_PORT=$port SHEEPDOG_DATA_DIR="$work/data"
	SHEEPDOG_WEB_ADVERTISE=100.101.102.103) # an example, so that the setup page offers Tailscale too
"${private[@]}" "$work/sheepdog" serve --herdr=mock --cli=off --port "$port" --data-dir "$work/data" </dev/null >"$work/daemon.log" 2>&1 &
pid=$!
for _ in $(seq 1 40); do
	curl -fs --max-time 2 "http://127.0.0.1:$port/api/hello" >/dev/null && break
	sleep 0.5
done
"${private[@]}" "$work/sheepdog" pair --plain --browser tailscale >"$work/pair.txt"
"${private[@]}" "$work/sheepdog" pair --plain --compact >"$work/compact.txt"
node "$here/scan-shots.mjs" "$BROWSER" "$port" "$work" "$shots"
if [ "${1:-}" = docs ]; then
	cp "$shots/pairing-web-phone.webp" "$repo/assets/docs/"
fi
echo "pictures: $shots"
