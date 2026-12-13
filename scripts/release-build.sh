#!/bin/sh
# Builds the release assets into <dir> (default release/): one
# sheepdog_<tag>_<os>_<arch>.tar.gz per target, holding only the binary
# stamped with the tag, and checksums.txt. release.yml's release job runs
# it; scripts/install.sh, scripts/plugin-fetch.sh and `sheepdog update`
# pick the asset by these names.
#
#   scripts/release-build.sh v0.1.0 [dir]
#
# Tests: sh scripts/release-build_test.sh
set -eu

tag=${1:?usage: release-build.sh <tag> [dir]}
mkdir -p "${2:-release}"
out=$(cd "${2:-release}" && pwd)
cd "$(dirname "$0")/.."

# Apple-silicon Mac, Linux x86-64 and Linux ARM64. No Intel Mac.
targets="darwin/arm64 linux/amd64 linux/arm64"
commit=$(git rev-parse --short HEAD)
ldflags="-X 'main.version=$tag' -X 'main.commit=$commit' -X 'main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)'"
dist=$(mktemp -d)
trap 'rm -rf "$dist"' EXIT HUP INT TERM

for t in $targets; do
	goos=${t%/*}
	goarch=${t#*/}
	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -ldflags "$ldflags" -o "$dist/sheepdog" ./cmd/sheepdog
	tar -C "$dist" -czf "$out/sheepdog_${tag}_${goos}_${goarch}.tar.gz" sheepdog
	rm -f "$dist/sheepdog"
done

cd "$out"
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum -- *.tar.gz >checksums.txt
else
	shasum -a 256 -- *.tar.gz >checksums.txt
fi
