#!/bin/sh
# Tests scripts/release-build.sh: one tarball per release target, holding
# only the binary, and a checksums.txt that verifies them. Builds the real
# module, so it needs go. Run: sh scripts/release-build_test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
fails=0

check() { # check <name> <condition exit status>
	if [ "$2" -eq 0 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails + 1)); fi
}

out=$work/release
sh "$here/release-build.sh" v9.9.9 "$out" >"$work/log" 2>&1 && rc=0 || rc=$?
check "builds" "$rc"
[ "$rc" -eq 0 ] || cat "$work/log"

# A failing git rev-parse stops the build instead of stamping an empty commit.
mkdir -p "$work/fakegit"
real_git=$(command -v git)
# shellcheck disable=SC2016 # $1 belongs to the fake git.
printf '#!/bin/sh\n[ "$1" = rev-parse ] && exit 128\nexec "%s" "$@"\n' "$real_git" >"$work/fakegit/git"
chmod 755 "$work/fakegit/git"
PATH="$work/fakegit:$PATH" sh "$here/release-build.sh" v9.9.9 "$work/nocommit" >/dev/null 2>&1 && rc=1 || rc=0
check "a failing git rev-parse fails the build" "$rc"

# Each target, and nothing else: Apple-silicon Mac, Linux x86-64 and ARM64.
names=$(cd "$out" 2>/dev/null && ls || true)
want="checksums.txt
sheepdog_v9.9.9_darwin_arm64.tar.gz
sheepdog_v9.9.9_linux_amd64.tar.gz
sheepdog_v9.9.9_linux_arm64.tar.gz"
[ "$names" = "$want" ] && rc=0 || rc=1
check "one tarball per target" "$rc"
[ "$rc" -eq 0 ] || printf 'got:\n%s\n' "$names"

if command -v sha256sum >/dev/null 2>&1; then verify="sha256sum -c"; else verify="shasum -a 256 -c"; fi
[ "$(wc -l <"$out/checksums.txt" 2>/dev/null)" -eq 3 ] && (cd "$out" && $verify checksums.txt >/dev/null) && rc=0 || rc=1
check "checksums.txt verifies every tarball" "$rc"

# The linux_arm64 tarball holds one file, an ELF for aarch64 (e_machine 0xb7).
mkdir -p "$work/arm"
a=$out/sheepdog_v9.9.9_linux_arm64.tar.gz
[ "$(tar -tzf "$a" 2>/dev/null)" = sheepdog ] && tar -xzf "$a" -C "$work/arm" &&
	[ "$(od -An -tx1 -N4 "$work/arm/sheepdog" | tr -d ' ')" = 7f454c46 ] &&
	[ "$(od -An -tx1 -j18 -N2 "$work/arm/sheepdog" | tr -d ' ')" = b700 ] && rc=0 || rc=1
check "linux_arm64 holds only an aarch64 ELF sheepdog" "$rc"

check "TEMPORARY deliberate failure" 1
[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
echo "all passed"
