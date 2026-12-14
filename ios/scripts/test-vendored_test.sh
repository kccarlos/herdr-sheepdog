#!/usr/bin/env bash
# Tests scripts/test-vendored.sh against fixture packages and a fake swift
# that records its arguments and fails for the packages named in FAIL.
# Run: bash scripts/test-vendored_test.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$here/test-vendored.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fails=0

ok() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fails=$((fails + 1)); }

# Three packages and a folder that is not one.
vendor="$work/vendor"
for p in Beta Alpha Gamma; do mkdir -p "$vendor/$p"; touch "$vendor/$p/Package.swift"; done
mkdir -p "$vendor/NotAPackage"

mkdir -p "$work/bin"
cat > "$work/bin/swift" <<'EOF'
#!/usr/bin/env bash
echo "$*" >> "$CALLS"
pkg=""; scratch=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --package-path) pkg="$(basename "$2")"; shift ;;
    --scratch-path) scratch="$2"; shift ;;
  esac
  shift
done
[[ -n "$scratch" ]] && mkdir -p "$scratch" && echo "$scratch" >> "$SCRATCHES"
for f in ${FAIL:-}; do [[ "$f" == "$pkg" ]] && { echo "error: $pkg broke"; exit 1; }; done
echo "Test run with 1 test passed"
EOF
chmod +x "$work/bin/swift"

# run <name> [args...]: runs the script; sets code and out.
run() {
  : > "$work/calls"; : > "$work/scratches"
  code=0
  PATH="$work/bin:$PATH" VENDORED_DIR="$vendor" CALLS="$work/calls" SCRATCHES="$work/scratches" \
    bash "$script" "$@" > "$work/out" 2>&1 || code=$?
  out="$(cat "$work/out")"
}

run
if [[ $code -eq 0 ]]; then ok "all pass: exit 0"; else bad "all pass: exit $code"; echo "$out"; fi
got="$(sed -E 's/.*--package-path [^ ]*\/([A-Za-z]+).*/\1/' "$work/calls" | tr '\n' ' ')"
if [[ "$got" == "Alpha Beta Gamma " ]]; then ok "every package, sorted, not the folder without Package.swift"; else bad "packages run: '$got'"; fi
if grep -q -- "^test --package-path $vendor/Alpha --scratch-path " "$work/calls"; then ok "swift test with the package path"; else bad "swift arguments: $(head -1 "$work/calls")"; fi
if [[ "$(sort -u "$work/scratches" | wc -l | tr -d ' ')" == 3 ]]; then ok "a scratch path per package"; else bad "scratch paths: $(cat "$work/scratches")"; fi
left=0; while read -r s; do [[ -e "$s" ]] && left=1; done < "$work/scratches"
if [[ $left -eq 0 ]]; then ok "scratch paths removed"; else bad "a scratch path is left behind"; fi

FAIL=Beta run
if [[ $code -eq 1 ]]; then ok "a failing package: exit 1"; else bad "a failing package: exit $code"; fi
if [[ "$(wc -l < "$work/calls" | tr -d ' ')" == 3 ]]; then ok "the packages after a failure still run"; else bad "calls after a failure: $(cat "$work/calls")"; fi
if grep -q "FAIL Beta" <<<"$out" && grep -q "ok   Alpha" <<<"$out"; then ok "the summary names each package's result"; else bad "summary: $out"; fi
if grep -q "error: Beta broke" <<<"$out"; then ok "a failing package's output is shown"; else bad "no failure output: $out"; fi

run Gamma Alpha
got="$(sed -E 's/.*--package-path [^ ]*\/([A-Za-z]+).*/\1/' "$work/calls" | tr '\n' ' ')"
if [[ $code -eq 0 && "$got" == "Gamma Alpha " ]]; then ok "named packages only, in the order given"; else bad "named packages: exit $code, ran '$got'"; fi

run Alpha Nope
if [[ $code -eq 2 && ! -s "$work/calls" ]]; then ok "an unknown package: exit 2 before running anything"; else bad "unknown package: exit $code, calls $(cat "$work/calls")"; fi

run NotAPackage
if [[ $code -eq 2 ]]; then ok "a folder without Package.swift is not a package"; else bad "NotAPackage: exit $code"; fi

# The real vendored folder: the default list is the seven packages.
real="$(bash "$script" --list)"
if [[ "$(wc -l <<<"$real" | tr -d ' ')" == 7 ]] && grep -qx AppleScreenSharing <<<"$real"; then ok "--list names the seven vendored packages"; else bad "--list: $real"; fi

if [[ $fails -gt 0 ]]; then echo "$fails failed"; exit 1; fi
echo "all passed"
