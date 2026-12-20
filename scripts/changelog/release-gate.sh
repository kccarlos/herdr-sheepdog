#!/bin/sh
# The changelog gate for an ios-v* tag on Xcode Cloud (ios/ci_scripts/ci_post_clone.sh;
# dev/guides/release.md). Fails only when the check ran and CHANGELOG.md is not current.
# When it cannot run (no python3 that runs, or no history and tags) it warns
# and passes: the changelog check on every PR is the backstop. release.yml runs the
# same check for v* tags, strictly.
#   sh scripts/changelog/release-gate.sh ios-v0.2.23      Tests: release-gate_test.sh
set -u
tag="${1:?usage: release-gate.sh <tag>}"
script="$(cd "$(dirname "$0")" && pwd)/changes.py"
skip() {
    echo "warning: changelog gate skipped for $tag: $1. The changelog check on the next PR catches a stale CHANGELOG.md." >&2
    exit 0
}
python3 -c 'import sys' >/dev/null 2>&1 || skip "no python3 that runs on this machine"
unshallow=
[ "$(git rev-parse --is-shallow-repository 2>/dev/null)" = true ] && unshallow=--unshallow
git fetch --quiet $unshallow --tags origin || skip "git fetch of the history and tags failed"
[ "$(git rev-parse --is-shallow-repository)" = true ] && skip "the clone is still shallow"
exec python3 -I "$script" check-changelog --tag "$tag"
