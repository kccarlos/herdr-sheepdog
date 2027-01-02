#!/usr/bin/env bash
# Plans the iOS CI run (.github/workflows/ios.yml's plan job) from
# scripts/ci-shards.txt. dev/guides/ci.md has the tiers.
#
#   scripts/ci-plan.sh tier < changed-paths     # prints full, smoke or none
#   scripts/ci-plan.sh plan <event>   # in the checkout: tier=..., draft=... (env DRAFT, LABELS, LAST_GREEN)
#   scripts/ci-plan.sh check [shards] [uitests dir]
#       fails unless every UI test class is in exactly one job and no job
#       mixes iPad and iPhone tests
#   scripts/ci-plan.sh matrix <full|smoke> [shards]
#       prints the jobs as a GitHub Actions matrix (JSON)
#
# Tests: bash scripts/ci-plan_test.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
default_shards="$here/ci-shards.txt"
default_tests="$here/../Tests/SheepdogUITests"

# The changed paths (one per line on stdin) decide what runs on a Mac:
#   full   the app itself, its CI (this script's inputs included) or ios.yml,
#          and every ios/ path not named under smoke
#   smoke  the daemon's API the app talks to, and its wire goldens; and what
#          no UI test uses: the unit tests (smoke runs them all), the test
#          report and test gate scripts (smoke runs them too) and Xcode
#          Cloud's ci_scripts
#   none   anything else, including all Markdown
tier() {
  # It reads all of stdin, never returning early: a writer such as
  # git diff would get SIGPIPE from a closed pipe, and under pipefail a diff
  # of thousands of files then failed the caller with 141.
  local path result=none
  while IFS= read -r path; do
    case "$path" in
      ''|*.md|ios/docs/*) continue ;;
      ios/Tests/SheepdogKitTests/*|ios/Tests/SheepdogMacTests/*|ios/ci_scripts/*|scripts/testreport.py|scripts/testgate.py|\
      cmd/*|internal/web/*|internal/voice/wsproto/*|internal/termproto/*|testdata/protocol/*|testdata/pair/*|internal/projects/testdata/*|internal/voicecall/testdata/*|go.mod|go.sum)
        [[ "$result" == full ]] || result=smoke ;;
      # git quotes a path with a quote or control character: not readable here.
      ios/*|.github/workflows/ios.yml|\"*) result=full ;;
    esac
  done
  echo "$result"
}

# The changed paths. A moved file counts under its old path too (an app source
# moved into the unit tests), and no path is quoted for being non-ASCII.
changed() { git -c core.quotePath=false diff --no-renames --name-only "$1" HEAD; }

# The tier of a run of ios.yml (the plan job).
#   pull_request  what the PR changes (HEAD^1..HEAD); a draft gets smoke, not
#                 full (draft=true), unless labelled ios-full (LABELS: a,b)
#   push          the changes since LAST_GREEN, main's newest green commit
#                 (the previous push's run may have been cancelled), at most
#                 smoke (the full suite ran on the PR); smoke if it is unknown
plan() {
  local t draft=false base="${LAST_GREEN:-}"
  case "${1:?event}" in
    workflow_dispatch) t=full ;;
    pull_request)
      t="$(changed HEAD^1 | tier)"
      if [[ "$t" == full && "${DRAFT:-}" == true && ",${LABELS:-}," != *,ios-full,* ]]; then
        t=smoke draft=true
      fi
      ;;
    push)
      if [[ -n "$base" ]] && { git cat-file -e "$base^{commit}" 2>/dev/null \
        || git fetch -q --depth=1 origin "$base" 2>/dev/null; }; then
        t="$(changed "$base" | tier)"
        if [[ "$t" == full ]]; then t=smoke; fi
      else
        t=smoke
      fi
      ;;
    *) t=none ;;
  esac
  echo "tier=$t"
  echo "draft=$draft"
}

# The entries, without comments and blank lines: "job id" per line.
entries() {
  sed -e 's/#.*//' "$1" | awk 'NF { print }'
}

check() {
  local shards="${1:-$default_shards}" tests="${2:-$default_tests}"
  [[ -f "$shards" ]] || { echo "ci-plan: no shard list $shards" >&2; return 2; }
  [[ -d "$tests" ]] || { echo "ci-plan: no UI tests in $tests" >&2; return 2; }
  # Every test class in the UI test sources (a subclass of UITestCase, XCTestCase or a
  # *UITests class; UITestCase itself has no test), and every test method.
  local classes methods
  classes="$(grep -rhoE '^[[:space:]]*(final[[:space:]]+)?class[[:space:]]+[A-Za-z0-9_]+[[:space:]]*:[[:space:]]*(UITestCase|XCTestCase|[A-Za-z0-9_]+UITests)\b' "$tests" \
    | sed -E 's/.*class[[:space:]]+([A-Za-z0-9_]+).*/\1/' | grep -vx UITestCase | sort -u)"
  methods="$(grep -rhoE 'func[[:space:]]+test[A-Za-z0-9_]*[[:space:]]*\(' "$tests" \
    | sed -E 's/func[[:space:]]+([A-Za-z0-9_]+).*/\1/' | sort -u)"
  entries "$shards" | CLASSES="$classes" METHODS="$methods" awk -v file="$shards" '
    BEGIN {
      n = split(ENVIRON["CLASSES"], c, "\n"); for (i = 1; i <= n; i++) if (c[i] != "") known[c[i]] = 1
      n = split(ENVIRON["METHODS"], m, "\n"); for (i = 1; i <= n; i++) if (m[i] != "") meth[m[i]] = 1
    }
    function err(msg) { printf "ci-plan: %s: %s\n", file, msg; bad = 1 }
    {
      if (NF != 2) { err("want \"<job> <test>\", got: " $0); next }
      job = $1; id = $2
      if (job !~ /^(smoke|shard-[0-9]+)$/) err("job " job " must be smoke or shard-<n>")
      k = split(id, p, "/")
      # One simulator per job: the iPad classes get jobs of their own.
      dev = (k >= 2 && p[2] ~ /^IPad/) ? "ipad" : "iphone"
      if ((job in jdev) && jdev[job] != dev) err("job " job " mixes iPad and iPhone tests (" id "); one simulator per job")
      jdev[job] = dev
      if (p[1] == "SheepdogKitTests") {
        if (k != 1 || job != "smoke") err("SheepdogKitTests runs whole, in smoke")
        kit = 1; next
      }
      if (p[1] != "SheepdogUITests" || k < 2 || k > 3) { err("unknown test " id); next }
      if (!(p[2] in known)) { err(id ": no class " p[2] " in the UI tests (renamed or removed?)"); next }
      if (k == 2) {
        whole[p[2]]++; wjob[p[2]] = wjob[p[2]] " " job; wone[p[2]] = job
      } else {
        if (!(p[3] in meth)) err(id ": no test method " p[3])
        nm++; mcl[nm] = p[2]; mjob[nm] = job; mname[nm] = id
      }
    }
    END {
      if (!kit) err("SheepdogKitTests is in no job; smoke runs the unit tests")
      for (cl in known) {
        if (!(cl in whole)) err(cl " is in no job: add \"shard-<n> SheepdogUITests/" cl "\"")
        else if (whole[cl] > 1) err(cl " is in more than one job:" wjob[cl])
      }
      for (i = 1; i <= nm; i++) if (wone[mcl[i]] == mjob[i]) err(mname[i] " is in the same job as its class")
      exit bad
    }
  ' || return 1
  echo "ci-plan: ok ($(echo "$classes" | grep -c .) UI test classes)"
}

matrix() {
  local which="${1:?full or smoke}" shards="${2:-$default_shards}"
  [[ "$which" == full || "$which" == smoke ]] || { echo "ci-plan: matrix full|smoke" >&2; return 2; }
  entries "$shards" | awk -v which="$which" '
    which == "smoke" && $1 != "smoke" { next }
    {
      if (!($1 in seen)) { seen[$1] = 1; order[++jobs] = $1 }
      n++; ejob[n] = $1; eid[n] = $2
    }
    function add(dev, j, arg) {
      if (dev == "ipad") ipad[j] = ipad[j] (ipad[j] == "" ? "" : " ") arg
      else iphone[j] = iphone[j] (iphone[j] == "" ? "" : " ") arg
    }
    END {
      for (i = 1; i <= n; i++) if (split(eid[i], p, "/") == 2) whole[p[2]] = 1
      for (i = 1; i <= n; i++) {
        j = ejob[i]; k = split(eid[i], p, "/"); cl = p[2]
        # A method whose whole class runs in another job of this tier is
        # left to that job.
        if (k == 3 && (cl in whole)) continue
        if (k == 2 && cl == "HistoryApprovalUITests") { history[j] = 1; continue }
        if (k == 2 && cl == "ReconnectUITests") { reconnect[j] = 1; continue }
        dev = (cl ~ /^IPad/) ? "ipad" : "iphone"
        add(dev, j, "-only-testing:" eid[i])
      }
      printf "{\"include\":["
      for (o = 1; o <= jobs; o++) {
        j = order[o]
        printf "%s{\"name\":\"%s\",\"iphone\":\"%s\",\"ipad\":\"%s\",\"history\":%s,\"reconnect\":%s}", \
          (o > 1 ? "," : ""), j, iphone[j], ipad[j], (history[j] ? "true" : "false"), (reconnect[j] ? "true" : "false")
      }
      print "]}"
    }
  '
}

cmd="${1:-}"
shift || true
case "$cmd" in
  tier) tier ;;
  plan) plan "$@" ;;
  check) check "$@" ;;
  matrix) matrix "$@" ;;
  *) sed -n '2,12p' "${BASH_SOURCE[0]}" >&2; exit 2 ;;
esac
