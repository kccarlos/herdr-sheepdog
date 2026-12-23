#!/bin/sh
# Tests scripts/changelog/release-gate.sh in a throwaway repository with its own
# origin. Run: sh scripts/changelog/release-gate_test.sh
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com \
    GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
fails=0

# origin: one released change, CHANGELOG.md written for ios-v0.1.0, the tag.
o="$work/origin"
mkdir -p "$o/changes" "$o/scripts/changelog"
cp "$here/changes.py" "$here/release-gate.sh" "$o/scripts/changelog/"
printf -- '---\nkind: new\nweight: minor\nproduct: app\n---\nA thing.\n' > "$o/changes/a.md"
git -C "$o" init -q && git -C "$o" add -A && git -C "$o" commit -qm a
python3 -I "$o/scripts/changelog/changes.py" changelog --as-tag ios-v0.1.0 --out "$o/CHANGELOG.md"
git -C "$o" add -A && git -C "$o" commit -qm prep && git -C "$o" tag ios-v0.1.0
git clone -q "$o" "$work/origin3" # the app's tag alone
git -C "$o" tag v0.1.0
git clone -q "$o" "$work/good"
# stale: a change merged before the tag that CHANGELOG.md does not have (its own origin)
git clone -q "$o" "$work/origin2"
printf -- '---\nkind: new\nweight: minor\nproduct: app\n---\nAnother.\n' > "$work/origin2/changes/b.md"
git -C "$work/origin2" add -A && git -C "$work/origin2" commit -qm b && git -C "$work/origin2" tag -f ios-v0.1.0 >/dev/null && git -C "$work/origin2" tag -f v0.1.0 >/dev/null
git clone -q "$work/origin2" "$work/stale"
git clone -q "$work/origin3" "$work/alone"
git -C "$work/origin3" tag v0.1.0 HEAD~1 && git clone -q "$work/origin3" "$work/apart"
git -C "$work/origin3" tag -d v0.1.0 >/dev/null
# a PATH with git and dirname but no python3, and one whose python3 cannot run
mkdir "$work/bin" "$work/broken"
for tool in git dirname; do ln -s "$(command -v "$tool")" "$work/bin/$tool"; ln -s "$(command -v "$tool")" "$work/broken/$tool"; done
printf '#!/bin/sh\necho "xcode-select: no developer tools were found" >&2\nexit 1\n' > "$work/broken/python3"
chmod +x "$work/broken/python3"

# expect <exit code> <text in the output> <name> <command...>
expect() {
    want="$1" text="$2" name="$3"; shift 3
    got=0; out="$("$@" 2>&1)" || got=$?
    if [ "$got" = "$want" ] && printf '%s' "$out" | grep -q "$text"; then echo "ok   $name"; else
        echo "FAIL $name (want exit $want and '$text', got $got)"; printf '%s\n' "$out" | sed 's/^/     /'; fails=$((fails + 1))
    fi
}
gate() { (cd "$1" && shift && "$@" /bin/sh scripts/changelog/release-gate.sh ios-v0.1.0); }

expect 0 "is current" "current: passes" gate "$work/good" env
expect 1 "not current for ios-v0.1.0" "stale: fails the build" gate "$work/stale" env
expect 1 "v0.1.0 is not a tag on this commit" "no v* tag: fails the build" gate "$work/alone" env
expect 1 "v0.1.0 is not a tag on this commit" "the v* tag on another commit: fails the build" gate "$work/apart" env
expect 0 "skipped.*no python3" "no python3: warns and passes" gate "$work/stale" env PATH="$work/bin"
expect 0 "skipped.*no python3" "a python3 that cannot run: warns and passes" gate "$work/stale" env PATH="$work/broken"
git -C "$work/stale" remote set-url origin "$work/nowhere"
expect 0 "skipped.*fetch" "the fetch fails: warns and passes" gate "$work/stale" env

if [ "$fails" != 0 ]; then echo "$fails failed"; exit 1; fi
echo "all passed"
