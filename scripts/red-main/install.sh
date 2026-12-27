#!/usr/bin/env bash
# Install the red-main check as a systemd user timer (dev/design/0024-red-main.md).
#
#   scripts/red-main/install.sh [--live | --uninstall]
#
# Without an option it only writes down what it would do (--dry-run); --live
# lets it rerun jobs, start a repair agent and open pull requests. Run it again
# to update the script or to change the mode. --uninstall stops and removes
# everything but the records.
#
# Writes ~/.local/lib/sheepdog-red-main/red_main.py and
# ~/.config/systemd/user/sheepdog-red-main.{service,timer}.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NAME=sheepdog-red-main
LIB="$HOME/.local/lib/$NAME"
UNITS="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
RECORDS="${XDG_STATE_HOME:-$HOME/.local/state}/$NAME"
MODE=dry-run

case "${1:-}" in
  "") ;;
  --live) MODE=live;;
  --uninstall)
    systemctl --user disable --now "$NAME.timer" 2>/dev/null || true
    systemctl --user stop "$NAME.service" 2>/dev/null || true
    rm -f "$UNITS/$NAME.service" "$UNITS/$NAME.timer" "$LIB/red_main.py"
    rmdir "$LIB" 2>/dev/null || true
    systemctl --user daemon-reload
    echo "red-main: uninstalled; the records stay in $RECORDS"
    exit 0;;
  -h|--help) sed -n '2,13p' "$0"; exit 0;;
  *) echo "red-main: unknown argument: $1" >&2; exit 2;;
esac
[ $# -le 1 ] || { echo "red-main: one option at most" >&2; exit 2; }

/usr/bin/python3 -I -c 'import sys, zoneinfo; zoneinfo.ZoneInfo("America/Los_Angeles"); sys.exit(sys.version_info < (3, 12))' \
  || { echo "red-main: needs /usr/bin/python3 3.12 or newer, with time zone data" >&2; exit 1; }
for c in gh git claude codexbar; do # the PATH of the unit
  PATH="$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin" command -v "$c" >/dev/null \
    || echo "red-main: warning: $c is not in ~/.local/bin, /usr/local/bin or /usr/bin, so the service cannot find it" >&2
done

mkdir -p "$LIB" "$UNITS"
install -m 755 "$HERE/red_main.py" "$LIB/red_main.py"
if [ "$MODE" = live ]; then
  sed '/^ExecStart=/s/ --dry-run$//' "$HERE/$NAME.service" >"$UNITS/$NAME.service"
else
  cp "$HERE/$NAME.service" "$UNITS/$NAME.service"
fi
cp "$HERE/$NAME.timer" "$UNITS/$NAME.timer"
systemctl --user daemon-reload
systemctl --user enable --now "$NAME.timer"
echo "red-main: installed, mode $MODE; records in $RECORDS"
echo "red-main: the timer runs while you are logged out only with: loginctl enable-linger"
