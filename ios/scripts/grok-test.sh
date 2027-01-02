#!/bin/bash
# Runs tests on a Grok Build cloud Mac, new or used before
# (dev/guides/testing.md, "On a cloud Mac"). The cloud agent only runs this
# script; whoever sent it checks the log by its hash.
#
#   grok-test.sh start <ref> <job> [id]   run a job in the background
#   grok-test.sh wait <id>                wait up to 9.5 minutes for it, then print where it is
#   grok-test.sh count <xcodebuild log>...
#
# <job> is a job of ci-shards.txt (shard-7, smoke), "unit", UI test classes or
# tests separated by commas (HealthUITests,CardsUITests/testX); 20x/ before any of
# these runs each test 20 times, without a second try, until one fails. Or one of these,
# which need no simulator:
#   go                    go test -race of every package
#   go-2of3               the second of three shares of them, for three machines
#   go/internal/web,cmd/sheepdog   only these packages
#   web                   make test-web
#   gateway               the gateway's type check and tests, on a clean npm install
#   mac                   SheepdogKitMac and SheepdogMac, built and tested, and the iOS app built for release
#   browser               /factory, /setup and pairing with the camera in headless Chrome (scripts/readme-media)
#
# Once the job is over, wait prints its whole log and then
#   ## end id=<id> exit=<status> lines=<n> sha256=<hash of the log above>
# exit is 0 when no test failed (one may need its second try, as in CI) and
# every class or test the job names had one that passed; in a shard-* job, one
# that ran, since some classes there skip themselves. 1: failed or incomplete.
# 2: the job could not run. 70: a machine fault, no result: send the job to
# another machine. "## result" before it has the counts, the skipped tests among
# them. wait prints a finished job's log again.
#
# A job drops every change in the checkout and shuts simulators down, so it
# refuses to run on any other Mac.
# A machine that sleeps between two jobs starts up again and boots the simulator
# again; one that gets its next job at once keeps the simulator booted.
set -u
CI=$HOME/ci
JOBS=$CI/jobs

die() { echo "grok-test: $*"; exit 2; }

cloud_mac() { case "$(scutil --get LocalHostName 2> /dev/null)" in Grok-Build*) ;; *) return 1 ;; esac; }
refusal="this runs only on a Grok Build cloud Mac: it drops the checkout's changes"

# count <log>...: one "<outcome> <Bundle>/<Class>/<test>" line for each test, by its last try
# in the logs: passed, retried (passed after a failed try), failed (also a test that
# started and never ended: a crash or its time limit) or skipped.
count() {
  cat "$@" | awk '
    match($0, /Test Case .-\[[A-Za-z0-9_.]+ [A-Za-z0-9_]+\]. (started|passed|failed|skipped)/) {
      split(substr($0, RSTART, RLENGTH), p, /[][]/); t = p[2]; sub(/[.]/, "/", t); sub(/ /, "/", t)
      what = p[3]; sub(/^. /, "", what)
      if (!(t in last)) order[++n] = t
      if (what == "failed" || (what == "started" && last[t] == "started")) bad[t] = 1
      last[t] = what
    }
    END {
      for (i = 1; i <= n; i++) {
        t = order[i]; o = last[t]
        if (o == "started") o = "failed"
        if (o == "passed" && (t in bad)) o = "retried"
        print o, t
      }
    }'
}

# udid <iphone|ipad>: the simulator CI picks (ios.yml): the newest iPhone that does not fold, or iPad Pro 13".
udid() {
  xcrun simctl list devices available --json | python3 -c '
import json, sys
ok = (lambda n: n.startswith("iPad Pro 13")) if sys.argv[1] == "ipad" else (lambda n: n.startswith("iPhone") and "Duo" not in n and "Fold" not in n)
found = [([int(p) for p in r.rsplit("iOS-", 1)[1].split("-")], d["udid"], d["name"])
         for r, ds in json.load(sys.stdin)["devices"].items() if "iOS-" in r for d in ds if ok(d["name"])]
if found:
    best = max(v for v, _, _ in found)
    print(next(u + " " + n for v, u, n in found if v == best))' "$1"
}

# On some of these machines the Mac's own sound hangs until it starts again; an app that plays any then hangs or aborts.
sound() { perl -e 'alarm 20; exec @ARGV' afplay /System/Library/Sounds/Ping.aiff > /dev/null 2>&1; }

booted() { xcrun simctl list devices booted | grep -qF "$1"; }

boot() { # boot <udid>
  if booted "$1"; then echo "simulator still booted"; return; fi
  xcrun simctl shutdown all
  # At most 10 minutes; a boot takes 1 to 5.
  xcrun simctl boot "$1" && perl -e 'alarm 600; exec @ARGV' xcrun simctl bootstatus "$1" -b > /dev/null || { echo "simctl could not boot it"; return 1; }
  # One app launch settles the just-booted system (ios.yml).
  xcrun simctl launch "$1" com.apple.Preferences > /dev/null
  xcrun simctl terminate "$1" com.apple.Preferences
  echo "simulator booted"
}

load() { sysctl -n vm.loadavg | cut -d' ' -f2; }
mark() { echo "## $1 +$(($(date +%s) - T0))s load $(load)"; }
stop() { echo "## stopped: $*"; exit 2; }
fault() { echo "## machine fault: $*"; exit 70; }

# Any of these makes the job red. A tool's own status stays out of the exit status: it can be 70 too.
red() { echo "not green: $*"; red=1; }

verdict() { # verdict <status of the test step>: red unless it is 0, nothing failed and something passed
  [ "$1" -eq 0 ] || red "the test step ended with $1"
  [ "$failed" -eq 0 ] || red "$failed failed or never ended"
  [ "$passed" -gt 0 ] || red "no test passed"
}

finish() { # the job's last lines and its exit status
  git diff --quiet HEAD -- || red "tracked files changed during the run: $(git diff --name-only HEAD | head -5 | tr '\n' ' ')"
  echo "## result commit=$sha job=$1 passed=$passed failed=$failed retried=$retried skipped=$skipped seconds=$(($(date +%s) - T0))"
  exit "$red"
}

counts() { # the numbers of outcomes.txt, one "<outcome> <test>" line each
  n() { grep -c "^$1 " "$RESULTS/outcomes.txt"; }
  passed=$(($(n passed) + $(n retried))) failed=$(n failed) retried=$(n retried) skipped=$(n skipped)
}

xcode() { # the Xcode CI uses
  want=$(sed -nE 's#.*/Applications/Xcode_([0-9.]+)\.app.*#\1#p' .github/workflows/ios.yml | head -1)
  for app in /Applications/Xcode*.app; do
    case "$(defaults read "$app/Contents/Info" CFBundleShortVersionString)" in "$want" | "$want".*) export DEVELOPER_DIR=$app/Contents/Developer ;; esac
  done
  [ -n "${DEVELOPER_DIR:-}" ] || fault "no Xcode $want, which CI uses"
}

need() { for tool; do command -v "$tool" > /dev/null || fault "no $tool on this machine"; done; }

brief() { cut -c1-220 | head -"${1:-120}"; } # the log goes through an agent, so it stays short
compile_errors() { # of a build's log: those with a place in the code, else any
  { grep -E '\.swift:[0-9]+:[0-9]+: error:' "$1" || grep error: "$1"; } | sort -u | brief 40
}

# share <k> <n>: the k-th of n shares of the packages, about equal by the size of their tests.
share() {
  go list -f '{{.ImportPath}} {{.Dir}}' ./... | python3 -I -c '
import os, sys
k, n = int(sys.argv[1]), int(sys.argv[2])
size = lambda d: sum(os.path.getsize(os.path.join(d, f)) for f in os.listdir(d) if f.endswith("_test.go"))
shares = [[0, []] for _ in range(n)]
for s, p in sorted(((size(d), p) for p, d in (l.split(" ", 1) for l in sys.stdin.read().splitlines())), reverse=True):
    lightest = min(shares, key=lambda x: x[0])
    lightest[0] += s
    lightest[1].append(p)
print("\n".join(shares[k - 1][1]))' "$1" "$2"
}

go_job() { # go_job <job>
  local pkgs status=0 k=1 of=1
  need go python3
  case $1 in
    go/*) pkgs=${1#go/} pkgs=./${pkgs//,/ ./} ;;
    *)
      if [[ $1 =~ ^go-([1-9])of([1-9])$ ]]; then k=${BASH_REMATCH[1]} of=${BASH_REMATCH[2]}; elif [ "$1" != go ]; then stop "there is no $1"; fi
      [ "$k" -le "$of" ] || stop "there is no $1"
      pkgs=$(share "$k" "$of") ;;
  esac
  [ -n "$pkgs" ] || stop "no package in $1"
  # shellcheck disable=SC2086 # a list of packages, here and below
  go list $pkgs > "$RESULTS/packages.txt" 2> "$RESULTS/list.txt" || { brief 5 < "$RESULTS/list.txt"; stop "no such package"; }
  echo "$(go version), $(sysctl -n hw.ncpu) CPUs, $(wc -l < "$RESULTS/packages.txt" | tr -d ' ') packages"
  # A simulator left booted takes CPU from timed tests.
  xcrun simctl shutdown all > /dev/null 2>&1
  go build -o "$RESULTS/sheepdog" ./cmd/sheepdog 2>&1 | brief 20 # some tests build it; now it comes from the cache (ci.yml)
  mark built
  # shellcheck disable=SC2086
  go test -race -count=1 -timeout=30m -json $pkgs > "$RESULTS/go.json" 2> "$RESULTS/go.err" || status=$?
  mark "tested, status $status"
  brief 20 < "$RESULTS/go.err"
  # Each test once, by its last run; what the failed ones printed; a package without a result.
  python3 - "$RESULTS" > "$RESULTS/go.txt" << 'END'
import sys
sys.path.insert(0, "scripts")
import testreport
results = sys.argv[1]
with open(results + "/go.json", encoding="utf-8", errors="replace") as f:
    tests, pkgs = testreport.go_tests(f, "", emit=lambda s: print(s) if s and not s.startswith(("ok ", "?", "PASS", "coverage:")) else None)
with open(results + "/outcomes.txt", "w") as f:
    f.writelines("%s %s\n" % (r["outcome"], t) for t, r in tests.items())
with open(results + "/missing.txt", "w") as f:
    f.writelines(p + "\n" for p in open(results + "/packages.txt").read().split() if pkgs.get(p, {}).get("outcome") not in ("passed", "skipped"))
with open(results + "/slowest.txt", "w") as f:
    f.writelines("%7.1f s  %s\n" % (r["duration"], p) for p, r in sorted(pkgs.items(), key=lambda x: -x[1]["duration"])[:5])
END
  brief < "$RESULTS/go.txt"
  grep '^failed ' "$RESULTS/outcomes.txt" | brief 40
  echo "slowest:"
  cat "$RESULTS/slowest.txt"
  counts
  verdict $status
  [ ! -s "$RESULTS/missing.txt" ] || red "no pass from $(head -5 "$RESULTS/missing.txt" | tr '\n' ' ')"
}

web_job() {
  local status=0
  need node make
  echo "node $(node --version)"
  make test-web > "$RESULTS/web.txt" 2>&1 || status=$?
  # node's summary: "# pass 12" or, for a person, "i pass 12".
  total() { awk -v w="$1" 'NF == 3 && $2 == w && $3 ~ /^[0-9]+$/ { v = $3 } END { print v + 0 }' "$RESULTS/web.txt"; }
  passed=$(total pass) failed=$(($(total fail) + $(total cancelled))) skipped=$(($(total skipped) + $(total todo)))
  mark "tested, status $status"
  [ "$status" -eq 0 ] || grep -E -A14 '^ *(✖|not ok) ' "$RESULTS/web.txt" | brief
  verdict $status
}

gateway_job() {
  local status=0
  need node npm python3
  echo "node $(node --version), npm $(npm --version)"
  cd gateway || stop "no gateway in this commit"
  npm ci --ignore-scripts --no-audit --no-fund > "$RESULTS/npm.txt" 2>&1 || { tail -15 "$RESULTS/npm.txt" | brief; stop "npm ci failed"; }
  mark installed
  npm run typecheck > "$RESULTS/types.txt" 2>&1 || { brief 40 < "$RESULTS/types.txt"; red "the type check failed"; }
  ./node_modules/.bin/vitest run --reporter=default --reporter=json --outputFile.json="$RESULTS/vitest.json" > "$RESULTS/vitest.txt" 2>&1 || status=$?
  mark "tested, status $status"
  read -r passed failed skipped <<< "$(python3 -I -c '
import json, sys
r = json.load(open(sys.argv[1]))
print(r["numPassedTests"], r["numFailedTests"], r["numPendingTests"] + r.get("numTodoTests", 0))' "$RESULTS/vitest.json" 2> /dev/null || echo 0 0 0)"
  [ "$status" -eq 0 ] || sed $'s/\033\\[[0-9;]*m//g' "$RESULTS/vitest.txt" | grep -vE '^ *✓' | brief
  cd ..
  verdict $status
}

mac_job() { # as ios.yml's macos job
  local status=0 scheme
  need xcodegen python3
  xcode
  echo "Xcode $want, $(sysctl -n hw.ncpu) CPUs"
  cd ios || stop "no ios in this commit"
  xcodegen generate --spec project.yml > "$RESULTS/xcodegen.log" 2>&1 || { tail -5 "$RESULTS/xcodegen.log"; stop "xcodegen failed"; }
  for scheme in SheepdogKitMac SheepdogMac; do
    # At most 20 minutes each: a hang must not stop the next one.
    perl -e 'alarm 1200; exec @ARGV' xcodebuild test -project Sheepdog.xcodeproj -scheme $scheme -configuration Debug -destination 'platform=macOS' \
      -test-timeouts-enabled YES -default-test-execution-time-allowance 180 -maximum-test-execution-time-allowance 600 \
      -derivedDataPath "$CI/dd-mac" -clonedSourcePackagesDirPath "$CI/spm" -skipPackagePluginValidation \
      COMPILER_INDEX_STORE_ENABLE=NO CODE_SIGN_IDENTITY=- > "$RESULTS/$scheme.log" 2>&1 || { status=$?; red "$scheme ended with $status"; }
    mark "$scheme"
    grep -E 'error:|exceeded execution time|Fatal error' "$RESULTS/$scheme.log" | sort -u | brief 40
    count "$RESULTS/$scheme.log" | grep -q '^passed ' || red "no test of $scheme passed"
  done
  # Tests build Debug only; what ships is Release, where every "#if DEBUG" is gone.
  perl -e 'alarm 1200; exec @ARGV' xcodebuild build -project Sheepdog.xcodeproj -scheme Sheepdog -configuration Release \
    -destination 'generic/platform=iOS Simulator' -derivedDataPath "$CI/dd-release" -clonedSourcePackagesDirPath "$CI/spm" \
    -disableAutomaticPackageResolution -skipPackagePluginValidation ARCHS=arm64 COMPILER_INDEX_STORE_ENABLE=NO CODE_SIGNING_ALLOWED=NO \
    > "$RESULTS/release-build.log" 2>&1 || { red "the app does not build for release"; compile_errors "$RESULTS/release-build.log"; }
  mark "app built for release"
  cd ..
  count "$RESULTS/SheepdogKitMac.log" "$RESULTS/SheepdogMac.log" > "$RESULTS/outcomes.txt"
  counts
  grep '^failed ' "$RESULTS/outcomes.txt" | brief 40
  verdict 0
}

browser_job() { # the README's pictures: each script starts a private daemon, checks its pages in Chrome and fails on a wrong one
  local page
  need go python3 ffmpeg node
  export SHOTS=$RESULTS/shots
  for page in factory-shots setup scan; do
    if perl -e 'alarm 600; exec @ARGV' bash scripts/readme-media/$page.sh > "$RESULTS/$page.txt" 2>&1; then
      passed=$((passed + 1))
    else
      failed=$((failed + 1))
      echo "failed $page.sh:"
      tail -25 "$RESULTS/$page.txt" | brief
    fi
    mark "$page"
  done
  git checkout -q -- assets # the pictures it wrote
  # Those of scan.sh can be fetched from here with the cloud agents' API.
  local files=${ARTIFACTS:-/opt/cursor/artifacts}
  { mkdir -p "$files" || sudo -n sh -c "mkdir -p $files && chmod 777 $files"; } 2> /dev/null
  cp "$SHOTS"/* "$files/" || echo "could not hand over the pictures"
  verdict 0
}

run() { # run <ref> <job>: the job itself; its output is the job's log
  cloud_mac || { echo "$refusal"; exit 2; }
  T0=$(date +%s)
  echo "## start $2 script $(shasum -a 256 "$0" | cut -c1-16)"
  [ -z "$(git status --porcelain)" ] || { echo "dropping changes in the checkout:"; git status --porcelain | head -5; }
  git fetch -q origin "$1" && git checkout -qf --detach FETCH_HEAD && git clean -fdq || stop "cannot check out $1"
  local passed=0 failed=0 retried=0 skipped=0 sha root=$PWD want app device tests="" history="" reconnect="" status=0 red=0 need="passed|retried"
  sha=$(git rev-parse HEAD)
  git log -1 --format='commit %H %s' | cut -c1-120

  # What a cloud agent's shell adds for git (GIT_CONFIG_COUNT and its keys) breaks tests that hide keys from git; CI has none.
  # shellcheck disable=SC2086 # names
  unset ${!GIT_@}
  case $2 in
    go | go-* | go/*) go_job "$2"; finish "$2" ;;
    web | gateway | mac | browser) "$2_job"; finish "$2" ;;
  esac
  case $2 in pics-*) . ios/scripts/b9-pics.sh; pics_job "${2#pics-}"; finish "$2" ;; esac
  tests=$2
  if [[ $2 =~ ^([2-9]|[1-9][0-9])x/(.+)$ ]]; then export REPEAT=${BASH_REMATCH[1]} tests=${BASH_REMATCH[2]}; fi
  case $tests in
    unit) ids=SheepdogKitTests ;;
    smoke | shard-*) ids=$(awk -v j="$tests" '$1 == j { print $2 }' ios/scripts/ci-shards.txt) ;;
    *)
      ids=""
      for id in ${tests//,/ }; do
        [[ "$id" =~ ^[A-Z][A-Za-z0-9_]*(/test[A-Za-z0-9_]*)?$ ]] || stop "$id is not a UI test class or test; unit, smoke and shard-* run alone"
        ids="$ids SheepdogUITests/$id"
      done ;;
  esac
  case $tests in shard-*) need="$need|skipped" ;; esac
  tests=""
  # Without a test xcodebuild would run all of them.
  [ -n "$ids" ] || stop "ci-shards.txt has no job $2"
  for id in $ids; do
    case $id in
      SheepdogUITests/HistoryApprovalUITests*) history="$history -only-testing:$id" ;;
      SheepdogUITests/ReconnectUITests*) reconnect="$reconnect -only-testing:$id" ;;
      *) tests="$tests -only-testing:$id" ;;
    esac
  done
  device=iphone
  case $tests in *SheepdogUITests/IPad*)
    device=ipad
    for id in $ids; do case $id in SheepdogUITests/IPad*) ;; *) stop "$2 mixes iPad and iPhone tests" ;; esac; done ;;
  esac

  xcode
  sound || fault "sound hangs on this machine"
  read -r udid name <<< "$(udid $device)"
  [ -n "$udid" ] || fault "no $device simulator"
  echo "Xcode $want, $name $udid, $(sysctl -n hw.ncpu) CPUs, up since $(sysctl -n kern.boottime | sed 's/.*} //')"
  (while sleep 60; do
    echo "$(date +%T) load $(load) $(sysctl -n vm.swapusage | grep -oE 'used = [0-9.]+M') $(ps -Aro %cpu,comm | sed -n '2,4p' | sed 's#/.*/##' | tr '\n' ' ')"
  done > "$RESULTS/machine.txt") &
  machine=$!
  disown $machine # no "Terminated" line in the log
  trap 'kill $machine; "$root/ios/scripts/fixture-daemons.sh" stop > /dev/null 2>&1' EXIT

  # The simulator settles for minutes after its boot; the build meanwhile costs less than waiting twice.
  boot "$udid" > "$RESULTS/boot.txt" 2>&1 &
  booting=$!
  make build > "$RESULTS/daemon-build.log" 2>&1 || { tail -20 "$RESULTS/daemon-build.log"; stop "the daemon does not build"; }
  cd ios || exit 2
  xcodegen generate --spec project.yml > "$RESULTS/xcodegen.log" 2>&1 || { tail -5 "$RESULTS/xcodegen.log"; stop "xcodegen failed"; }
  rm -f "$CI"/dd/Build/Products/*.xctestrun
  xcodebuild build-for-testing -project Sheepdog.xcodeproj -scheme Sheepdog -configuration Debug \
    -destination 'generic/platform=iOS Simulator' -derivedDataPath "$CI/dd" -clonedSourcePackagesDirPath "$CI/spm" \
    -disableAutomaticPackageResolution -skipPackagePluginValidation ARCHS=arm64 COMPILER_INDEX_STORE_ENABLE=NO ENABLE_DEBUG_DYLIB=NO \
    > "$RESULTS/build.log" 2>&1 || { compile_errors "$RESULTS/build.log"; stop "the app does not build"; }
  mark "built, $(grep -c '^SwiftCompile ' "$RESULTS/build.log") Swift compile steps"
  # A boot can end without an error and leave the simulator shut down; xcodebuild would then boot it under the tests.
  { wait $booting && booted "$udid"; } || { tail -5 "$RESULTS/boot.txt"; fault "the simulator did not stay booted"; }
  mark "$(tail -1 "$RESULTS/boot.txt")"
  # As on CI's new simulator: no app data, keychain items or answered permissions from the job before.
  app=com.github.kccarlos.herdr-sheepdog-ios
  {
    xcrun simctl uninstall "$udid" $app
    xcrun simctl keychain "$udid" reset
    xcrun simctl privacy "$udid" reset all $app
    xcrun simctl privacy "$udid" grant microphone $app
  } > "$RESULTS/reset.txt" 2>&1

  # Tests started on a busy machine time out, so wait for a low load twice in a row, at most 12 minutes. Under 3
  # after a boot; a simulator that stayed booted has settled, and diagnosticd alone keeps the load at 3 to 4.
  limit=3
  if grep -q 'still booted' "$RESULTS/boot.txt"; then limit=5; fi
  quiet=0
  for _ in $(seq 36); do
    if [ "$(load | cut -d. -f1)" -lt $limit ]; then quiet=$((quiet + 1)); else quiet=0; fi
    [ $quiet -lt 2 ] || break
    sleep 20
  done
  if [ $quiet -ge 2 ]; then mark quiet; else mark "still busy after 12 minutes, testing anyway"; fi

  booted "$udid" || fault "the simulator shut down while it settled"
  sound || fault "sound hangs on this machine since the simulator booted"

  export SHEEPDOG_DAEMON_REPO=$root SHEEPDOG_FIXTURE_PORT=7799 SHEEPDOG_FIXTURE_PAIR_PORT=7798
  export SHEEPDOG_FIXTURE_DATA=$CI/fixture SHEEPDOG_CONTROL_DIR=$RESULTS/control
  export TEST_RUNNER_SHEEPDOG_FIXTURE_PORT=7799 TEST_RUNNER_SHEEPDOG_FIXTURE_PAIR_PORT=7798 TEST_RUNNER_SHEEPDOG_LIVE_WS=127.0.0.1:7799
  XCTESTRUN=$(ls "$CI"/dd/Build/Products/*.xctestrun) || stop "the build left no xctestrun file"
  export XCTESTRUN
  if [ $device = iphone ]; then
    rm -rf "$SHEEPDOG_FIXTURE_DATA"
    ./scripts/fixture-daemons.sh start > "$RESULTS/fixture.txt" 2>&1 || { tail -5 "$RESULTS/fixture.txt"; stop "the fixture daemons did not start"; }
  fi
  # The same steps as ios.yml, but not its four extra runs of changed tests.
  # shellcheck disable=SC2086 # lists of arguments, here and below
  if [ -n "$tests" ]; then sh scripts/ci-xctest.sh tests "$udid" $tests > "$RESULTS/tests.out" 2>&1 || status=$?; fi
  if [ -n "$history" ]; then
    ./scripts/fixture-daemons.sh restart > "$RESULTS/restart.txt" 2>&1 || { tail -5 "$RESULTS/restart.txt"; stop "the fixture daemons did not restart"; }
    # shellcheck disable=SC2086
    sh scripts/ci-xctest.sh history "$udid" $history > "$RESULTS/history.out" 2>&1 || status=$?
  fi
  if [ -n "$reconnect" ]; then
    ./scripts/fixture-daemon-restarter.sh > "$RESULTS/restarter.txt" 2>&1 &
    restarter=$!
    disown $restarter
    # shellcheck disable=SC2086
    TEST_RUNNER_SHEEPDOG_CONTROL_DIR=$SHEEPDOG_CONTROL_DIR \
      sh scripts/ci-xctest.sh reconnect "$udid" $reconnect > "$RESULTS/reconnect.out" 2>&1 || status=$?
    kill $restarter
  fi
  mark "tested, status $status, simulator $(booted "$udid" && echo still booted || echo shut down)"

  logs=()
  for f in tests tests.rerun history history.rerun reconnect reconnect.rerun; do [ ! -f "$RESULTS/$f.log" ] || logs+=("$RESULTS/$f.log"); done
  count "${logs[@]}" > "$RESULTS/outcomes.txt"
  counts
  if [ -n "${REPEAT:-}" ]; then # a commit whose ci-xctest.sh does not know REPEAT runs each test once
    least=$(grep -hoE "^Test Case .-\[.*\]. passed \(" "${logs[@]}" | sort | uniq -c | sort -n | awk 'NR == 1 { print $1 }')
    echo "asked for $REPEAT runs of each test, passed at least ${least:-0} times"
    [ "$failed" -gt 0 ] || [ "${least:-0}" -ge "$REPEAT" ] || red "a test ran fewer than $REPEAT times"
  fi
  # An expected failure ends a UI test on the spot, and xcodebuild calls it passed.
  tries() { grep -hE "^Test Case .-\[.*\]. ($1)" "${logs[@]}" | wc -l | tr -d ' '; }
  cut=$(grep -hoE 'Expected failure in -\[[^]]+\]' "${logs[@]}" | sort | uniq -c)
  echo "in the raw logs: started $(tries started), passed $(tries 'passed \('), failed $(tries 'failed \('), skipped $(tries 'skipped \('), over time $(tries exceeded), cut short $(grep -c . <<< "$cut")"
  [ -z "$cut" ] || { echo "$cut" | brief 40; red "tests cut short by an expected failure"; }
  grep -E '^(failed|retried) ' "$RESULTS/outcomes.txt" | head -40
  # The last two are what a crash leaves: the app's own last words and xcodebuild's note.
  grep -hE 'error: -\[|exceeded execution time|Fatal error|Aborting now|^Restarting after' "${logs[@]}" |
    sed -E 's#^.*/([A-Za-z0-9_+]+\.swift:[0-9]+): error: -\[[A-Za-z]+\.([^]]*)\] : #\1 \2: #; s/^.*error: -\[[A-Za-z]+\.//; s/^[0-9-]+ [0-9:.+-]+ [A-Za-z]+\[[0-9:a-f]+\] //' | cut -c1-220 | sort | uniq -c | sort -rn | head -15
  if grep -qhE 'error: -\[' "${logs[@]}"; then
    echo "the steps before each failure:"
    grep -hE -B8 'error: -\[' "${logs[@]}" | grep -E '^ +t = |error: -\[' | sed -E 's#^/.*/##' | cut -c1-200 | head -60
  fi
  echo "slowest:"
  grep -hE "^Test Case .* (failed|passed) \(" "${logs[@]}" | sed -E "s/^Test Case '-\[[A-Za-z]+\.//; s/\]'//" | sort -t'(' -k2 -rn | head -5
  echo "machine:"
  awk 'NR % 4 == 1' "$RESULTS/machine.txt" | cut -c1-130 | tail -12
  verdict "$status"
  for id in $ids; do # xcodebuild ignores a name it does not know
    want=$need
    case "$history $reconnect " in *":$id "*) want="passed|retried" ;; esac # they skip only without their daemon
    grep -qE "^($want) $id(/|$)" "$RESULTS/outcomes.txt" || red "nothing in $id ${want//|/ or }"
  done
  finish "$2"
}

alive() { # the pid in a job's folder is still that job (pids start again after a restart)
  [ -f "$1/pid" ] && ps -o command= -p "$(cat "$1/pid")" | grep -qF "$(basename "$1")"
}

case "${1:-}" in
  start)
    cloud_mac || die "$refusal"
    ref=${2:?ref} job=${3:?job} id=${4:-$(date +%s)}
    [[ "$ref $job $id" =~ ^[A-Za-z0-9._/-]+\ [A-Za-z0-9_,/-]+\ [A-Za-z0-9_-]+$ ]] || die "bad ref, job or id"
    [ ! -d "$JOBS/$id" ] || { echo "$id was started before"; exit 0; }
    root=$(git rev-parse --show-toplevel) && cd "$root" || die "not in the repository"
    # The last five jobs stay, with their result bundles.
    mkdir -p "$JOBS" && (cd "$JOBS" && ls -t | tail -n +5 | xargs rm -rf)
    mkdir "$JOBS/$id" || die "cannot make $JOBS/$id"
    screen -dmS "$id" bash "$0" job "$ref" "$job" "$id"
    echo "started $id"
    ;;
  job) # what start runs in the background
    dir=$JOBS/$4
    echo $$ > "$dir/pid"
    export RESULTS=$dir
    # One job at a time: the lock goes with its process, however that ends.
    lockf -s -t 0 "$CI/lock" bash "$0" locked "$2" "$3" > "$dir/log.txt" 2>&1 < /dev/null
    code=$?
    if [ $code -eq 75 ]; then echo "## machine fault: another job is running here" >> "$dir/log.txt"; code=70; fi
    echo $code > "$dir/exit"
    ;;
  locked) run "$2" "$3" ;;
  wait)
    dir=$JOBS/${2:?id}
    [ -d "$dir" ] || die "no job $2"
    for _ in $(seq 114); do
      [ ! -f "$dir/exit" ] || break
      sleep 5
      alive "$dir" || [ -f "$dir/exit" ] || { echo "## machine fault: the job was killed, or the machine started again" >> "$dir/log.txt"; echo 70 > "$dir/exit"; }
    done
    if [ ! -f "$dir/exit" ]; then
      grep '^##' "$dir/log.txt" | tail -1
      echo "not finished: run the same command again"
      exit 0
    fi
    # Only what survives the way to its reader: no half characters (cut makes them), control characters or
    # backslashes (an agent's own loop prints with echo, which in zsh turns them into something else).
    python3 -I -c '
import sys
text = sys.stdin.buffer.read().decode("utf-8", "ignore").replace("\\", "/")
text += "" if text.endswith("\n") else "\n"
sys.stdout.buffer.write("".join(c if c == "\n" or c.isprintable() else " " for c in text).encode())' < "$dir/log.txt" > "$dir/printed.txt"
    cat "$dir/printed.txt"
    echo "## end id=$2 exit=$(cat "$dir/exit") lines=$(wc -l < "$dir/printed.txt" | tr -d ' ') sha256=$(shasum -a 256 < "$dir/printed.txt" | cut -d' ' -f1)"
    ;;
  count) shift; count "$@" ;;
  *) awk 'NR > 1 { if (!/^#/) exit; print }' "$0"; exit 2 ;;
esac
