#!/usr/bin/env bash
# Records the fixed screen-sharing scene on a connected iPhone or iPad with
# xctrace, exports the frame, hitch and signpost tables to XML and prints the
# smoothness table (screen_metrics.py). Recipe: dev/guides/screen-measurement.md.
#
#   measure-screen.sh scene --device UDID --label NAME --app BUNDLE_ID --process PROCESS --out DIR
#                           --xctestrun FILE --host ADDRESS --account NAME --keychain SERVICE
#                           --mac SSH_DESTINATION [--drag X,Y,DY] [--click X,Y] [--saved-mac NAME]
#   measure-screen.sh record --device UDID --label NAME --process PROCESS --out DIR
#                            [--template NAME] [--seconds N]
#   measure-screen.sh table [--phases] LABEL:PROCESS=EXPORT.xml [...]
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
usage() { sed -n '6,11p' "${BASH_SOURCE[0]}" | sed 's/^# //' >&2; exit 2; }

# The tables screen_metrics.py reads, one export each: xctrace exports only the
# first table an XPath matches. A table the recording lacks is a gap, not an error.
export_tables() {
  local trace=$1 out=$2 label=$3 exports=""
  for schema in displayed-surfaces-interval hitches OSSignpostIntervals; do
    xcrun xctrace export --input "$trace" --output "$out/$label-$schema.xml" \
      --xpath "/trace-toc/run[@number=\"1\"]/data/table[@schema=\"$schema\"]" >/dev/null 2>&1 || continue
    exports="${exports:+$exports,}$out/$label-$schema.xml"
  done
  echo "$exports"
}

# scene: ScreenSceneUITests plays the scene (unlock, scroll, drag, video) while
# xctrace records. The recording starts first: one started while an XCUITest
# session runs drops within a second ("Device disconnected"), and so do some
# others, so it is checked 5 s in and started again (up to 4 tries). The Mac
# account's password comes from the login keychain. For Sheepdog it never goes to
# the test runner's environment (xcodebuild writes that into the result bundle's
# session log): the script launches the app itself with devicectl, with the
# password and, when the Mac is locked, a lock-check token, and the test attaches;
# the app signs in at the lock screen. For another app (--app other than
# Sheepdog) the test types the password, so it is in the runner's environment,
# and the log is redacted and the result bundle deleted.
# yes when the Mac's lock screen is up (over ssh).
mac_locked() {
  [[ "$(ssh "$1" "ioreg -n Root -d1 | grep -oE 'CGSSessionScreenIsLocked\"=(Yes|No)' | sort -u")" == 'CGSSessionScreenIsLocked"=Yes' ]] && echo yes || echo no
}

# Stops what scene started and quits Sheepdog on the device (its launch environment holds the password).
scene_cleanup() {
  [[ -z "${SC_TEST:-}" ]] || kill "$SC_TEST" 2>/dev/null || true
  [[ -z "${SC_REC:-}" ]] || kill -INT "$SC_REC" 2>/dev/null || true
  [[ -n "${SC_APP:-}" ]] || return 0
  local j pids p; j=$(mktemp)
  xcrun devicectl device info processes --device "$SC_DEVICE" --json-output "$j" >/dev/null 2>&1 || true
  pids=$(perl -MJSON::PP -0777 -ne 'my $d = eval { decode_json($_) } or exit; for (@{$d->{result}{runningProcesses} || []}) { print "$_->{processIdentifier} " if ($_->{executable} // "") =~ m{/Sheepdog\.app/} }' "$j" 2>/dev/null); rm -f "$j"
  for p in $pids; do xcrun devicectl device process terminate --device "$SC_DEVICE" --pid "$p" >/dev/null 2>&1 || true; done
}

scene() {
  local device="" label="" app="" process="" out="" xctestrun="" host="" account="" keychain="" mac=""
  local drag="0.5,0.1,0.25" saved="" click=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --device) device="$2" ;; --label) label="$2" ;; --app) app="$2" ;; --process) process="$2" ;;
      --out) out="$2" ;; --xctestrun) xctestrun="$2" ;; --host) host="$2" ;; --account) account="$2" ;;
      --keychain) keychain="$2" ;; --mac) mac="$2" ;; --drag) drag="$2" ;; --saved-mac) saved="$2" ;; --click) click="$2" ;;
      *) usage ;;
    esac
    shift 2
  done
  [[ -n "$device" && -n "$label" && -n "$app" && -n "$process" && -n "$out" && -n "$xctestrun" \
     && -n "$host" && -n "$account" && -n "$keychain" && -n "$mac" ]] || usage
  mkdir -p "$out"
  local trace="$out/$label.trace" log="$out/$label.log" xlog="$out/$label.xctrace.log" rec="" try
  # Globals, not locals: the EXIT trap runs after this function has returned.
  SC_DEVICE="$device" SC_APP="" SC_TEST="" SC_REC=""
  [[ ! -e "$trace" ]] || { echo "$trace exists; pick another --out or --label" >&2; exit 1; }
  local password; password="$(security find-generic-password -s "$keychain" -a "$account" -w)"
  local sheepdog=com.github.kccarlos.herdr-sheepdog-ios attach=0 apppath="" nonce="" token=""
  if [[ "$app" == "$sheepdog" ]]; then
    attach=1; nonce="$(uuidgen)"; SC_APP="$app"
    apppath="$(compgen -G "$(dirname "$xctestrun")/*-iphoneos/Sheepdog.app" | head -1)"
    [[ -d "$apppath" ]] || { echo "no Sheepdog.app next to $xctestrun; build for testing first" >&2; exit 1; }
  fi
  local free; free=$(df -g "${TMPDIR:-/tmp}" | awk 'NR==2{print $4}')
  [[ $free -ge 15 ]] || { echo "only ${free} GB free in ${TMPDIR:-/tmp}; a recording needs up to 5 GB there" >&2; exit 1; }
  # xctrace leaves an instruments*.ktrace of up to 5 GB in $TMPDIR per recording.
  local mark; mark=$(mktemp)
  # On any exit (also an interrupt): stop xcodebuild and xctrace, and quit the app, so a session
  # does not stay open and the app's environment (the password) does not live on.
  trap 'scene_cleanup; find "${TMPDIR:-/tmp}" -maxdepth 1 -name "instruments*.ktrace" -newer "'"$mark"'" -exec rm -rf {} +; rm -f "'"$mark"'"' EXIT
  trap 'exit 130' INT TERM

  # The same scene every run: the long page at its top in a window made fresh
  # (scene-viewer.js). Safari restores its last session's windows whatever
  # open -F says, and a restored video kept playing behind the page.
  ssh "$mac" 'cd ~/screen-scene && pkill -x Safari; pkill -f "screen-scene/Scene "
    for app in "Scene Page" "Scene Video"; do
      [[ -d "$app.app" ]] || osacompile -s -l JavaScript -o "$app.app" scene-viewer.js || exit 1
    done
    sleep 2; open -a "$HOME/screen-scene/Scene Page.app"'
  sleep 4
  local unlock_flag=""
  if [[ $attach -eq 1 ]]; then
    # Only whether the test should wait for the app's sign-in; the token itself is taken just before the
    # launch (the app accepts it for 60 s).
    [[ "$(mac_locked "$mac")" == yes ]] && unlock_flag=1
    xcrun devicectl device install app --device "$device" "$apppath" >/dev/null 2>&1 || { echo "app install failed" >&2; exit 1; }
  fi
  local since; since="$(date '+%Y-%m-%d %H:%M:%S')"
  for try in 1 2 3 4; do
    rm -rf "$trace"
    notifyutil -1 "sheepdog.measure-screen.$.$try" >/dev/null & local waiter=$!
    xcrun xctrace record --device "$device" --template "Time Profiler" --instrument Display \
      --instrument Hitches --instrument os_signpost --all-processes --time-limit 180s \
      --notify-tracing-started "sheepdog.measure-screen.$.$try" --no-prompt --output "$trace" >"$xlog" 2>&1 &
    rec=$!; SC_REC=$rec
    wait "$waiter"; sleep 5
    if kill -0 "$rec" 2>/dev/null && ! grep -q disconnected "$xlog"; then break; fi
    kill -INT "$rec" 2>/dev/null || true; wait "$rec" || true; rec=""; sleep 5
  done
  [[ -n "$rec" ]] || { echo "xctrace kept dropping the recording" >&2; exit 1; }

  : >"$log"
  # The password is in the runner's environment only for another app (the test types it).
  local -a runner_pw=()
  if [[ $attach -eq 1 ]]; then
    runner_pw=(TEST_RUNNER_SHEEPDOG_SCREEN_TEST_ATTACH=1 TEST_RUNNER_SHEEPDOG_SCREEN_TEST_NONCE="$nonce" TEST_RUNNER_SHEEPDOG_SCREEN_TEST_UNLOCK="$unlock_flag")
  else
    runner_pw=(TEST_RUNNER_SHEEPDOG_SCREEN_TEST_PASSWORD="$password")
  fi
  env TEST_RUNNER_SHEEPDOG_SCENE_APP="$app" TEST_RUNNER_SHEEPDOG_SCENE_UNLOCK=1 TEST_RUNNER_SHEEPDOG_SCENE_LEAD=3 \
    TEST_RUNNER_SHEEPDOG_SCENE_DRAG="$drag" TEST_RUNNER_SHEEPDOG_SCENE_MAC="$saved" TEST_RUNNER_SHEEPDOG_SCENE_CLICK="$click" \
    TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST="$host" TEST_RUNNER_SHEEPDOG_SCREEN_TEST_ACCOUNT="$account" \
    "${runner_pw[@]}" \
    xcodebuild test-without-building -xctestrun "$xctestrun" -destination "id=$device" \
    -resultBundlePath "$out/$label.xcresult" -only-testing:SheepdogUITests/ScreenSceneUITests >>"$log" 2>&1 &
  local test=$! video="" leak=0; SC_TEST=$test
  if [[ $attach -eq 1 ]]; then
    # The test waits for the app (ATTACH=1); launch it once the test case has started. The environment goes
    # to devicectl as an argument (seen by ps for a moment, never written to a file). "--" ends devicectl's
    # own options: without it, -sheepdogNoAnimations is read as devicectl's -t.
    local waited=0
    until grep -q "Test Case .* started" "$log" 2>/dev/null; do
      kill -0 "$test" 2>/dev/null || { echo "xcodebuild ended before the test case started; see $log" >&2; exit 1; }
      (( ++waited <= 300 )) || { echo "the test case did not start within 300 s; see $log" >&2; exit 1; }
      sleep 1
    done
    # The lock check and its time, now: the app accepts the token for 60 s.
    [[ "$(mac_locked "$mac")" == yes ]] && token="$(date +%s)"
    local envjson lout
    envjson="$(HOST="$host" ACCT="$account" PW="$password" TOKEN="$token" NONCE="$nonce" perl -MJSON::PP -e 'print encode_json({SHEEPDOG_SCREEN_TEST_HOST=>$ENV{HOST}, SHEEPDOG_SCREEN_TEST_ACCOUNT=>$ENV{ACCT}, SHEEPDOG_SCREEN_TEST_PASSWORD=>$ENV{PW}, SHEEPDOG_SCREEN_TEST_UNLOCK=>$ENV{TOKEN}, SHEEPDOG_SCREEN_TEST_NONCE=>$ENV{NONCE}})')"
    lout="$(xcrun devicectl device process launch --device "$device" --terminate-existing --environment-variables "$envjson" \
      "$app" -- -sheepdogNoAnimations 2>&1)" || echo "app launch failed: $(printf '%s' "$lout" | PW="$password" perl -pe 's/\Q$ENV{PW}\E/[redacted]/g' | tail -2)" >&2
    unset envjson lout
  fi
  while kill -0 "$test" 2>/dev/null; do
    if [[ -z "$video" ]] && grep -q "SCENE video" "$log"; then
      video=1
      ssh "$mac" 'open -a "$HOME/screen-scene/Scene Video.app"'
    fi
    sleep 0.2
  done
  local code=0; wait "$test" || code=$?
  sleep 2; kill -INT "$rec" 2>/dev/null || true; wait "$rec" || true
  ssh "$mac" 'pkill -f "screen-scene/Scene "' || true
  # The Mac's encoder stats, a line a second per session (read-only): its own frame rate, for either app.
  ssh "$mac" "/usr/bin/log show --start '$since' --style compact --predicate 'process == \"avconferenced\"'" \
    | grep VCPEncStatsMonitor >"$out/$label-mac-enc.log" || true

  # A plain token: the exports are XML, and "<redacted>" would break them.
  # Counts only: for Sheepdog the log must hold no password at all (the redaction is a second line of defence).
  leak="$(PW="$password" perl -ne '$n++ if index($_, $ENV{PW}) >= 0; END { print $n+0 }' "$log")"
  echo "password occurrences in the test log: $leak"
  PW="$password" perl -pi -e 's/\Q$ENV{PW}\E/[redacted]/g' "$log"
  sed -i '' "s/$host/<host>/g" "$log"
  xcrun xcresulttool export attachments --path "$out/$label.xcresult" --output-path "$out/$label-att" >/dev/null 2>&1 || true
  find "$out/$label-att" -name '*.txt' -delete 2>/dev/null || true
  rm -rf "$out/$label.xcresult"
  [[ $attach -eq 0 || "$leak" == 0 ]] || { rm -rf "$trace"; echo "the test log held the password $leak time(s): do not keep or share $out/$label*" >&2; exit 1; }
  grep -E "SCENE details|Test Case" "$log" | sed 's/^ *t = *[0-9.]*s *//'
  [[ $code -eq 0 ]] || { rm -rf "$trace"; echo "the scene test failed ($code); see $log" >&2; exit "$code"; }
  local exports; exports="$(export_tables "$trace" "$out" "$label")"
  xcrun xctrace export --input "$trace" --toc --output "$out/$label-toc.xml" >/dev/null 2>&1
  exports="$exports,$out/$label-toc.xml,$out/$label-mac-enc.log"
  # XCTest records the typed text in its activity names, so the signpost
  # export and the trace hold the password: redact the one, delete the other.
  PW="$password" perl -pi -e 's/\Q$ENV{PW}\E/[redacted]/g' "$out/$label"-*.xml; unset password
  rm -rf "$trace"
  python3 -I "$here/screen_metrics.py" --phases "$label:$process=$exports"
  echo "Table argument: $label:$process=$exports"
}

[[ $# -gt 0 ]] || usage
cmd="$1"; shift
if [[ "$cmd" == table ]]; then
  exec python3 -I "$here/screen_metrics.py" "$@"
fi
if [[ "$cmd" == scene ]]; then
  scene "$@"
  exit 0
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

exports="$(export_tables "$trace" "$out" "$label")"
python3 -I "$here/screen_metrics.py" "$label:$process=$exports"
echo "Trace: $trace (do not commit it). Table argument: $label:$process=$exports"
