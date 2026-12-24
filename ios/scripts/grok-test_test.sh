#!/usr/bin/env bash
# Tests scripts/grok-test.sh without a cloud Mac: how it counts a log's tests, the
# end line its reader checks, a job that was killed, and whole jobs in a small
# repository of their own, with stand-ins for Xcode, the simulator, the daemons, go and npm.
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
printf 'one\ntw\\o é\342\200 \033x\n' > "$HOME/ci/jobs/over/log.txt"
echo 65 > "$HOME/ci/jobs/over/exit"
expect "a finished job: its log without backslashes or broken characters, then the end line" \
  "$(printf 'one\ntw/o é  x\n## end id=over exit=65 lines=2 sha256=%s' "$(printf 'one\ntw/o é  x\n' | shasum -a 256 | cut -d' ' -f1)")" \
  "$(bash "$here/grok-test.sh" wait over)"

job killed
echo "## start unit" > "$HOME/ci/jobs/killed/log.txt"
true & wait $!
echo $! > "$HOME/ci/jobs/killed/pid"
expect "a killed job is a machine fault" "## end id=killed exit=70 lines=2" \
  "$(bash "$here/grok-test.sh" wait killed | tail -1 | sed 's/ sha256=.*//')"

# The next two run in an empty folder, so that a broken check could not touch a checkout.
job second
if command -v lockf > /dev/null; then # macOS only, like the script
  (cd "$work" && lockf "$HOME/ci/lock" bash -c "touch held; until [ -e release ]; do sleep 0.1; done") &
  until [ -e "$work/held" ]; do sleep 0.1; done
  (cd "$work" && bash "$here/grok-test.sh" job main unit second)
  expect "a second job beside a running one is a machine fault" "## machine fault: another job is running here, 70" \
    "$(tail -1 "$HOME/ci/jobs/second/log.txt"), $(cat "$HOME/ci/jobs/second/exit")"
  touch "$work/release"
  wait
fi

# Whole jobs. The script drops changes and shuts simulators down, so everything it calls is a stand-in,
# and it runs only in this repository.
repo="$work/repo" bin="$work/bin"
mkdir -p "$repo/.github/workflows" "$repo/ios/scripts" "$repo/scripts" "$bin"
cp "$here"/ci-xctest.sh "$here"/ci-test-summary.sh "$repo/ios/scripts/"
cp "$here/../../scripts/testreport.py" "$repo/scripts/"
echo "/Applications/Xcode_27.1.app" > "$repo/.github/workflows/ios.yml"
echo clean > "$repo/tracked"
cat > "$repo/ios/scripts/ci-shards.txt" <<'END'
smoke    SheepdogUITests/GoodUITests
smoke    SheepdogUITests/HistoryApprovalUITests
smoke    SheepdogUITests/ReconnectUITests
shard-1  SheepdogUITests/GoodUITests
shard-1  SheepdogUITests/SkipUITests
shard-2  SheepdogUITests/SkipUITests
shard-3  SheepdogUITests/GoodUITests
shard-3  SheepdogUITests/HistoryApprovalUITests
END
stub() { printf '#!/bin/bash\n%s\n' "${2-$(cat)}" > "$1"; chmod +x "$1"; } # stub <file> [text, else stdin]
stub "$repo/ios/scripts/fixture-daemons.sh" '[ "$1" != restart ] || [ ! -e "$HOME/no-restart" ]'
stub "$repo/ios/scripts/fixture-daemon-restarter.sh" 'exec sleep 5'
stub "$bin/scutil" 'cat "$HOME/host"'
stub "$bin/defaults" 'echo 27.1'
stub "$bin/sysctl" 'echo "{ 1.0 1.0 1.0 }"'
stub "$bin/make" '[ ! -e "$HOME/edits" ] || echo edited > tracked'
stub "$bin/sleep" '[ "$1" = 20 ] || exec /bin/sleep "$@"'
for tool in afplay plutil xcodegen; do stub "$bin/$tool" :; done
stub "$bin/xcrun" 'case "$*" in
  *--json) echo "{\"devices\": {\"iOS-27-1\": [{\"name\": \"iPhone 18\", \"udid\": \"U1\"}]}}" ;;
  "simctl list devices booted") echo "iPhone 18 (U1) (Booted)" ;;
esac'
# Each class has one test: GoodUITests passes, SkipUITests skips, BadUITests fails; other names are ignored, as in
# Xcode. History and Reconnect skip without their daemon. $HOME/xcode is the exit status to give in every case.
stub "$bin/xcodebuild" <<'END'
case $1 in build-for-testing) mkdir -p "$HOME/ci/dd/Build/Products"; touch "$HOME/ci/dd/Build/Products/a.xctestrun"; exit ;; esac
echo "$*" > "$HOME/xcode-args"
code=0 runs=1
case "$*" in *-run-tests-until-failure*) [ -e "$HOME/no-repeat" ] || runs=$(sed -E 's/.*-test-iterations ([0-9]+).*/\1/' <<< "$*") ;; esac
for arg; do
  case $arg in
    *Good*) class=GoodUITests end=passed ;;
    *History*) class=HistoryApprovalUITests; if [ -e "$HOME/history-skips" ]; then end=skipped; else end=passed; fi ;;
    *Reconnect*) class=ReconnectUITests end=passed ;;
    *Skip*) class=SkipUITests end=skipped ;;
    *Bad*) class=BadUITests end=failed code=65 ;;
    *Early*) class=EarlyUITests end=passed; echo "/x/PaneSwitch.swift:23: Expected failure in -[SheepdogUITests.EarlyUITests testA]: no hit point" ;;
    *) continue ;;
  esac
  for _ in $(seq "$runs"); do
    echo "Test Case '-[SheepdogUITests.$class testA]' started."
    echo "Test Case '-[SheepdogUITests.$class testA]' $end (1.0 seconds)."
  done
done
if [ -e "$HOME/xcode" ]; then code=$(cat "$HOME/xcode"); fi
exit $code
END
g() { git -C "$repo" -c user.name=t -c user.email=t@example.com "$@"; }
g init -q -b main
g add .
g commit -qm fake
g remote add origin "$repo"
echo Grok-Build-1 > "$work/host"

run_job() { # run_job <job>: its exit status and what it says made it red
  rm -rf "$work/results" && mkdir -p "$work/results" "$work/ci"
  local code=0
  (cd "$repo" && PATH="$bin:$PATH" RESULTS="$work/results" bash "$here/grok-test.sh" locked main "$1") > "$work/job.log" 2>&1 < /dev/null || code=$?
  echo "$code$(sed -nE 's/^(not green|## stopped|## machine fault): /; /p' "$work/job.log" | tr -d '\n')"
}
expect "a job whose tests all pass" "0" "$(run_job GoodUITests)"
expect "the counts, skipped tests among them" "passed=1 failed=0 retried=0 skipped=1" \
  "$(run_job shard-1 > /dev/null; grep -oE 'passed=.*skipped=[0-9]+' "$work/job.log")"
expect "a class in a shard may skip itself" "0" "$(run_job shard-1)"
expect "a shard where nothing passed" "1; no test passed" "$(run_job shard-2)"
expect "a failed test" "1; the test step ended with 65; 1 failed or never ended; nothing in SheepdogUITests/BadUITests passed or retried" \
  "$(run_job GoodUITests,BadUITests)"
expect "a test that an expected failure ended early" "1; tests cut short by an expected failure; the test step ended with 1" "$(run_job GoodUITests,EarlyUITests)"
expect "the raw counts" "started 2, passed 1, failed 1, skipped 0, over time 0, cut short 0" \
  "$(run_job GoodUITests,BadUITests > /dev/null; sed -n 's/^in the raw logs: //p' "$work/job.log")"
expect "a repeated test" "0" "$(run_job 3x/GoodUITests)"
expect "it asks xcodebuild for the runs, with no second try" "1" "$(grep -c -- '-run-tests-until-failure -test-iterations 3' "$work/xcode-args")"
touch "$work/no-repeat"
expect "a commit that cannot repeat" "1; a test ran fewer than 3 times" "$(run_job 3x/GoodUITests)"
rm "$work/no-repeat"
expect "one run is not a repeat" "2; 1x/GoodUITests is not a UI test class or test; unit, smoke and shard-* run alone" "$(run_job 1x/GoodUITests)"
expect "a class that does not exist" "1; nothing in SheepdogUITests/GoneUITests passed or retried" "$(run_job GoodUITests,GoneUITests)"
expect "a test that does not exist" "1; nothing in SheepdogUITests/GoodUITests/testB passed or retried" "$(run_job GoodUITests/testB)"
expect "a named class that only skips" "1; nothing in SheepdogUITests/SkipUITests passed or retried" "$(run_job GoodUITests,SkipUITests)"
expect "a job name in a list" "2; unit is not a UI test class or test; unit, smoke and shard-* run alone" "$(run_job unit,GoodUITests)"
expect "smoke with its three steps" "0" "$(run_job smoke)"
touch "$work/no-restart"
expect "fixture daemons that do not restart" "2; the fixture daemons did not restart" "$(run_job smoke)"
rm "$work/no-restart"
touch "$work/history-skips"
expect "a history step that only skips" "1; nothing in SheepdogUITests/HistoryApprovalUITests passed or retried" "$(run_job smoke)"
expect "the same in a shard" "1; nothing in SheepdogUITests/HistoryApprovalUITests passed or retried" "$(run_job shard-3)"
echo 0 > "$work/xcode"
expect "a failed test that xcodebuild passes over" "1; the test step ended with 1; 1 failed or never ended" "$(run_job GoodUITests,BadUITests | sed 's/; nothing in.*//')"
echo 70 > "$work/xcode"
expect "xcodebuild's own 70 is no machine fault" "1; the test step ended with 70" "$(run_job GoodUITests)"
rm "$work/xcode"
touch "$work/edits"
expect "a build that changes tracked files" "1; tracked files changed during the run: tracked " "$(run_job GoodUITests)"
rm "$work/edits"

g checkout -qf main
# The jobs without a simulator. go: one line of go test -json for each "<action> <package> [<test>]" of $HOME/go.
mkdir -p "$repo/a" "$repo/b" "$repo/c" "$repo/gateway/node_modules/.bin" "$repo/scripts/readme-media" "$repo/assets"
head -c 900 /dev/zero > "$repo/a/a_test.go"
head -c 500 /dev/zero > "$repo/b/b_test.go"
head -c 300 /dev/zero > "$repo/c/c_test.go"
echo old > "$repo/assets/shot"
stub "$repo/scripts/readme-media/factory-shots.sh" 'echo new > assets/shot'
stub "$repo/scripts/readme-media/setup.sh" '[ ! -e "$HOME/bad-page" ]'
stub "$repo/scripts/readme-media/scan.sh" 'mkdir -p "$SHOTS" && echo scan > "$SHOTS/scan.png"'
stub "$repo/gateway/node_modules/.bin/vitest" <<'END'
read -r p f <<< "$(cat "$HOME/vitest")"
for arg; do case $arg in --outputFile.json=*) echo "{\"numPassedTests\": $p, \"numFailedTests\": $f, \"numPendingTests\": 0}" > "${arg#*=}" ;; esac; done
[ "$f" = 0 ]
END
g add -f .
g commit -qm more
stub "$bin/node" 'echo v24'
stub "$bin/npm" '[ "$1" != run ] || [ ! -e "$HOME/bad-types" ]'
stub "$bin/ffmpeg" :
stub "$bin/go" <<'END'
case "$1 $2" in
  "list -f") for p in a b c; do echo "x/$p $PWD/$p"; done ;;
  list*) shift; for p; do p=${p#./} p=${p#x/}; [ -d "$p" ] || exit 1; echo "x/$p"; done ;;
  test*)
    echo "$*${GIT_CONFIG_COUNT:+ and git settings of the agent}" > "$HOME/go-args"
    while read -r action package test; do
      echo "{\"Action\": \"$action\", \"Package\": \"x/$package\"${test:+, \"Test\": \"$test\"}, \"Elapsed\": 1}"
    done < "$HOME/go"
    ! grep -q ^fail "$HOME/go" ;;
esac
END
printf '%s\n' "pass a TestOne" "skip a TestTwo" "pass a" "pass b TestOne" "pass b" "skip c" > "$work/go"
expect "go: every package has its result" "0" "$(run_job go)"
expect "go: the counts" "passed=2 failed=0 retried=0 skipped=1" "$(grep -oE 'passed=.*skipped=[0-9]+' "$work/job.log")"
printf '%s\n' "pass a TestOne" "pass a" > "$work/go"
expect "go: a package without a result" "1; no pass from x/b " "$(run_job go/a,b)"
printf '%s\n' "fail a TestOne" "fail a" > "$work/go"
expect "go: a failed test" "1; the test step ended with 1; 1 failed or never ended; no test passed; no pass from x/a " "$(run_job go/a)"
expect "go: a package that does not exist" "2; no such package" "$(run_job go/gone)"
shares() { for k in 1 2; do run_job go-${k}of2 > /dev/null; grep -oE 'x/.*' "$work/go-args"; done; }
expect "go: two shares, about equal, with every package once" "$(printf 'x/a\nx/b x/c')" "$(shares)"
expect "go: the git settings of the agent's shell stay out" "test -race -count=1 -timeout=30m -json ./a" \
  "$(export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=a.b GIT_CONFIG_VALUE_0=c; run_job go/a > /dev/null; cat "$work/go-args")"
for share in go-3of2 go-0of3 go-2of10 go-of3; do
  expect "go: a share that does not exist" "2; there is no $share" "$(run_job $share)"
done

stub "$bin/make" 'cat "$HOME/web"; ! grep -q "fail [1-9]" "$HOME/web"'
printf '# pass 3\n# fail 0\n# cancelled 0\n# skipped 1\n' > "$work/web"
expect "web: all pass" "0" "$(run_job web)"
printf 'ℹ pass 3\nℹ fail 2\nℹ cancelled 0\n' > "$work/web"
expect "web: failed tests" "1; the test step ended with 1; 2 failed or never ended" "$(run_job web)"
printf 'ℹ pass 3\nℹ fail 0\nℹ cancelled 2\n' > "$work/web"
expect "web: cancelled tests" "1; 2 failed or never ended" "$(run_job web)"
echo "test-web: node not found, skipping" > "$work/web"
expect "web: make test-web that skips itself" "1; no test passed" "$(run_job web)"

echo "5 0" > "$work/vitest"
expect "gateway: all pass" "0" "$(run_job gateway)"
touch "$work/bad-types"
expect "gateway: a type error" "1; the type check failed" "$(run_job gateway)"
rm "$work/bad-types"
echo "4 1" > "$work/vitest"
expect "gateway: a failed test" "1; the test step ended with 1; 1 failed or never ended" "$(run_job gateway)"

export ARTIFACTS=$work/artifacts
expect "browser: the pages are right, and the new pictures are dropped" "0" "$(run_job browser)"
expect "browser: the scanner's pictures are handed over" "scan" "$(cat "$work/artifacts/scan.png")"
touch "$work/bad-page"
expect "browser: a wrong page" "1; 1 failed or never ended" "$(run_job browser)"

stub "$bin/xcodebuild" <<'END'
case "$*" in *"-scheme SheepdogMac "*) end=$(cat "$HOME/mac") ;; *) end=passed ;; esac
[ -z "$end" ] || { echo "Test Case '-[MacTests.A testA]' started."; echo "Test Case '-[MacTests.A testA]' $end (1.0 seconds)."; }
[ "$end" != failed ]
END
echo passed > "$work/mac"
expect "mac: both schemes pass" "0" "$(run_job mac)"
echo failed > "$work/mac"
expect "mac: a failed test" "1; SheepdogMac ended with 1; no test of SheepdogMac passed; 1 failed or never ended" "$(run_job mac | sed 's/; no test passed//')"
echo > "$work/mac"
expect "mac: a scheme that ran no test" "1; no test of SheepdogMac passed" "$(run_job mac)"

# The same dirty checkout, and only the Mac's name differs.
checkout() { # checkout <LocalHostName> <command>...
  echo "$1" > "$work/host"
  echo mine > "$repo/tracked"
  shift
  (cd "$repo" && PATH="$bin:$PATH" RESULTS="$work/results" bash "$here/grok-test.sh" "$@") > "$work/job.log" 2>&1 < /dev/null || true
  echo "$(cat "$repo/tracked"), $(grep -c "runs only on a Grok Build cloud Mac" "$work/job.log")"
}
expect "a job drops the checkout's changes on a cloud Mac" "clean, 0" "$(checkout Grok-Build-1 locked main GoodUITests)"
expect "a job refuses to run on any other Mac" "mine, 1" "$(checkout Some-Mac locked main GoodUITests)"
expect "start refuses to run on any other Mac" "mine, 1" "$(checkout Some-Mac start main GoodUITests x)"
g reset -q --hard

exit "$fails"
