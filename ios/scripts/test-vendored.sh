#!/usr/bin/env bash
# The vendored Marionette packages' own tests (Vendor/Marionette, see its
# README): `swift test` for each package, each in its own throwaway build
# folder. Every package supports macOS, so the tests run on the Mac itself;
# none needs a simulator.
#
#   scripts/test-vendored.sh [package...]   # all packages, or the ones named
#   scripts/test-vendored.sh --list         # the package names
#
# A failing package does not stop the others; the exit code is 1 if any
# failed, 2 for a name that is not a package. VENDORED_DIR overrides the
# folder (for the tests: bash scripts/test-vendored_test.sh).
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
vendor="${VENDORED_DIR:-$here/../Vendor/Marionette}"

packages() {
  local d
  for d in "$vendor"/*/; do
    [[ -f "$d/Package.swift" ]] && basename "$d"
  done | LC_ALL=C sort
}

if [[ "${1:-}" == --list ]]; then packages; exit 0; fi

if [[ $# -gt 0 ]]; then
  names=("$@")
  for p in "${names[@]}"; do
    if [[ ! -f "$vendor/$p/Package.swift" ]]; then
      echo "test-vendored: no package $p in $vendor (--list names them)" >&2
      exit 2
    fi
  done
else
  names=()
  while IFS= read -r p; do names+=("$p"); done < <(packages)
fi

scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
summary=()
failed=0
for p in "${names[@]}"; do
  echo "::group::$p"
  start=$SECONDS
  status=0
  swift test --package-path "$vendor/$p" --scratch-path "$scratch/$p" || status=$?
  echo "::endgroup::"
  # Each package builds its dependencies again; drop them before the next.
  rm -rf "${scratch:?}/$p"
  if [[ $status -eq 0 ]]; then
    summary+=("ok   $p ($((SECONDS - start)) s)")
  else
    summary+=("FAIL $p (exit $status)")
    failed=1
  fi
done
printf '%s\n' "${summary[@]}"
exit $failed
