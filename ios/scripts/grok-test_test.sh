#!/usr/bin/env bash
# Tests the parts of scripts/grok-test.sh that need no cloud Mac: how it counts a
# log's tests, the end line its reader checks, and a job that was killed.
# Run: bash scripts/grok-test_test.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
logs="$here/../../scripts/testdata/testreport/timeouts"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export HOME="$work"
fails=0

expect() { # expect <name> <want> <got>
  if [ "$2" = "$3" ]; then echo "ok: $1"; else printf 'FAIL: %s\nwant: %s\ngot:  %s\n' "$1" "$2" "$3"; fails=1; fi
}
outcomes() { bash "$here/grok-test.sh" count "$@" | cut -d' ' -f1 | sort | uniq -c | awk '{ printf "%s%s %s", (NR > 1 ? ", " : ""), $1, $2 }'; }
job() { mkdir -p "$HOME/ci/jobs/$1"; }

case_line() { echo "Test Case '-[SheepdogUITests.A $1]' $2"; }
expect "tests stopped at their time limit failed" "5 failed" "$(outcomes "$logs/five-killed.log")"
{ case_line testRetry started.; case_line testRetry "failed (1.0 seconds)."; case_line testRetry started.
  case_line testRetry "passed (1.0 seconds)."; case_line testSkip started.; case_line testSkip "skipped (0.1 seconds)."
  case_line testCrash started.; case_line testHang started.; case_line testHang "exceeded execution time allowance of 3 minutes."; } > "$work/mixed.log"
expect "a test that never ended failed; a second try is a retry" "2 failed, 1 retried, 1 skipped" "$(outcomes "$work/mixed.log")"
{ for t in testCrash testHang; do case_line $t started.; case_line $t "passed (1.0 seconds)."; done; } > "$work/rerun.log"
expect "the rerun's log decides, as a retry" "3 retried, 1 skipped" "$(outcomes "$work/mixed.log" "$work/rerun.log")"

job over
printf 'one\ntw\\o\n' > "$HOME/ci/jobs/over/log.txt"
echo 65 > "$HOME/ci/jobs/over/exit"
expect "a finished job: its log without backslashes, then the end line" \
  "$(printf 'one\ntw/o\n## end id=over exit=65 lines=2 sha256=%s' "$(printf 'one\ntw/o\n' | shasum -a 256 | cut -d' ' -f1)")" \
  "$(bash "$here/grok-test.sh" wait over)"

job killed
echo "## start unit" > "$HOME/ci/jobs/killed/log.txt"
true & wait $!
echo $! > "$HOME/ci/jobs/killed/pid"
expect "a killed job is a machine fault" "## end id=killed exit=70 lines=2" \
  "$(bash "$here/grok-test.sh" wait killed | tail -1 | sed 's/ sha256=.*//')"

# In an empty folder, so that a broken check could not touch a checkout.
expect "start refuses to run on any other Mac" "grok-test: start runs only on a Grok Build cloud Mac" \
  "$(cd "$work" && bash "$here/grok-test.sh" start main unit x 2>&1 | cut -d: -f1,2)"

exit "$fails"
