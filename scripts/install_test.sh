#!/bin/sh
# Tests scripts/install.sh against a fake release directory (no network).
# Run: sh scripts/install_test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
fails=0

check() { # check <name> <condition exit status>
	if [ "$2" -eq 0 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails + 1)); fi
}

sum() {
	if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi
}

# The caller's PATH without any directory that holds a sheepdog: install.sh
# runs `sheepdog status` on the first one it finds, and a real one would
# probe the live daemon on the default port.
safe_path=
old_ifs=$IFS
IFS=:
for p in $PATH; do
	[ -n "$p" ] && [ ! -e "$p/sheepdog" ] || continue
	safe_path=${safe_path:+$safe_path:}$p
done
IFS=$old_ifs
PATH=$safe_path
export PATH
if command -v sheepdog >/dev/null 2>&1; then rc=1; else rc=0; fi
check "no real sheepdog on the test's PATH" "$rc"

home=$work/home
bin=$work/bin
rel=$work/rel
pkg=$work/pkg
mkdir -p "$home" "$rel" "$pkg"

# The stub logs setup, and reports a running daemon only when asked.
cat >"$pkg/sheepdog" <<EOF
#!/bin/sh
case "\${1:-}" in
version) echo "sheepdog v9.9.9" ;;
status) [ -z "\${SHEEPDOG_FAKE_STATUS_RUNNING:-}" ] || exit 0; exit 1 ;;
setup) echo setup >>"$work/setup-ran" ;;
restart) echo restart >>"$work/restart-ran"; [ -z "\${SHEEPDOG_FAKE_RESTART_FAILS:-}" ] || exit 1 ;;
*) exit 1 ;;
esac
EOF
chmod 755 "$pkg/sheepdog"
for target in linux_amd64 linux_arm64 darwin_arm64; do
	tar -C "$pkg" -czf "$rel/sheepdog_v9.9.9_$target.tar.gz" sheepdog
done
(cd "$rel" && for f in *.tar.gz; do sum "$f"; done >checksums.txt)

cleanup_run() {
	rm -rf "$bin"
	rm -f "$work/setup-ran"
}

# A supported host is required for the end-to-end release cases. The
# unsupported-platform cases use fake uname below and run everywhere.
case "$(uname -s)_$(uname -m)" in
Darwin_arm64 | Linux_x86_64 | Linux_amd64 | Linux_aarch64 | Linux_arm64)
	# 1. Good release, checksum, install, PATH hint, and next step.
	out=$(HOME=$home SHELL=/bin/zsh SHEEPDOG_INSTALL_DIR=$bin \
		SHEEPDOG_RELEASE_URL="file://$rel" SHEEPDOG_NO_SETUP=1 \
		sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	check "release installs" "$rc"
	if [ -x "$bin/sheepdog" ] && [ "$("$bin/sheepdog" version)" = "sheepdog v9.9.9" ]; then rc=0; else rc=1; fi
	check "installed binary runs" "$rc"
	case "$out" in *"sha256 verified"*) rc=0 ;; *) rc=1 ;; esac
	check "says it verified the checksum" "$rc"
	# shellcheck disable=SC2016 # $PATH is the literal text the installer prints.
	case "$out" in *"Add this line to ~/.zshrc:"*'export PATH="'*"$bin"*'$PATH"'*) rc=0 ;; *) rc=1 ;; esac
	check "prints the shell PATH line" "$rc"
	case "$out" in *"Next: sheepdog setup"*) rc=0 ;; *) rc=1 ;; esac
	check "NO_SETUP prints the next step" "$rc"
	if [ ! -e "$work/setup-ran" ]; then rc=0; else rc=1; fi
	check "NO_SETUP runs no setup" "$rc"

	# A running old daemon is restarted by the new binary; without a
	# config, setup is still the next step.
	out=$(HOME=$home SHELL=/bin/zsh PATH="$bin:$PATH" SHEEPDOG_INSTALL_DIR=$bin \
		SHEEPDOG_FAKE_STATUS_RUNNING=1 SHEEPDOG_RELEASE_URL="file://$rel" \
		SHEEPDOG_NO_SETUP=1 sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	if [ -e "$work/restart-ran" ]; then rc=0; else rc=1; fi
	check "running daemon is restarted" "$rc"
	case "$out" in *"Next: sheepdog setup"*) rc=0 ;; *) rc=1 ;; esac
	check "unconfigured install still offers setup" "$rc"
	rm -f "$work/restart-ran"

	# A failed restart falls back to the instruction.
	out=$(HOME=$home SHELL=/bin/zsh PATH="$bin:$PATH" SHEEPDOG_INSTALL_DIR=$bin \
		SHEEPDOG_FAKE_STATUS_RUNNING=1 SHEEPDOG_FAKE_RESTART_FAILS=1 SHEEPDOG_RELEASE_URL="file://$rel" \
		SHEEPDOG_NO_SETUP=1 sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	case "$out" in *"Restart it to use the new version: sheepdog restart"*) rc=0 ;; *) rc=1 ;; esac
	check "failed restart gets the restart line" "$rc"
	rm -f "$work/restart-ran"

	# An upgrade of a configured install: no setup step, the daemon is
	# restarted, no restart instruction.
	mkdir -p "$home/.config/sheepdog"
	: >"$home/.config/sheepdog/config.toml"
	out=$(HOME=$home SHELL=/bin/zsh PATH="$bin:$PATH" SHEEPDOG_INSTALL_DIR=$bin \
		SHEEPDOG_FAKE_STATUS_RUNNING=1 SHEEPDOG_RELEASE_URL="file://$rel" \
		sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	check "configured upgrade installs" "$rc"
	if [ -e "$work/restart-ran" ] && [ ! -e "$work/setup-ran" ]; then rc=0; else rc=1; fi
	check "configured upgrade restarts and runs no setup" "$rc"
	case "$out" in *"sheepdog setup"* | *"Restart it to use"*) rc=1 ;; *) rc=0 ;; esac
	check "configured upgrade prints no setup or restart step" "$rc"
	rm -rf "$home/.config" "$work/restart-ran"

	# Another sheepdog earlier on PATH: said, and the new one still runs.
	other=$work/other
	mkdir -p "$other"
	cp "$pkg/sheepdog" "$other/sheepdog"
	out=$(HOME=$home SHELL=/bin/zsh PATH="$other:$bin:$PATH" SHEEPDOG_INSTALL_DIR=$bin \
		SHEEPDOG_RELEASE_URL="file://$rel" SHEEPDOG_NO_SETUP=1 \
		sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	check "installs with another sheepdog first on PATH" "$rc"
	case "$out" in *"Note: $other/sheepdog comes first on PATH"*) rc=0 ;; *) rc=1 ;; esac
	check "says another sheepdog comes first" "$rc"
	rm -rf "$other"

	# 2. A bad checksum fails before anything is installed.
	cleanup_run
	for f in "$rel"/*.tar.gz; do printf 'x' >>"$f"; done
	HOME=$home SHEEPDOG_INSTALL_DIR=$bin SHEEPDOG_RELEASE_URL="file://$rel" \
		SHEEPDOG_NO_SETUP=1 sh "$here/install.sh" >"$work/out" 2>&1 && rc=1 || rc=0
	check "bad checksum fails" "$rc"
	grep -q "does not match checksums.txt" "$work/out"
	check "bad checksum says so" "$?"
	if [ ! -e "$bin/sheepdog" ]; then rc=0; else rc=1; fi
	check "bad checksum installs nothing" "$rc"

	# Restore good assets for the symlink and version cases.
	rm -rf "$rel"
	mkdir -p "$rel"
	for target in linux_amd64 linux_arm64 darwin_arm64; do
		tar -C "$pkg" -czf "$rel/sheepdog_v9.9.9_$target.tar.gz" sheepdog
	done
	(cd "$rel" && for f in *.tar.gz; do sum "$f"; done >checksums.txt)

	# 3. An existing symlink (the plugin's link) is left alone.
	cleanup_run
	mkdir -p "$bin"
	ln -s "$pkg/sheepdog" "$bin/sheepdog"
	out=$(HOME=$home SHEEPDOG_INSTALL_DIR=$bin SHEEPDOG_RELEASE_URL="file://$rel" \
		SHEEPDOG_NO_SETUP=1 sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	if [ "$rc" -eq 0 ] && [ -L "$bin/sheepdog" ]; then rc=0; else rc=1; fi
	check "existing symlink exits successfully and stays a symlink" "$rc"
	case "$out" in *"herdr plugin update kccarlos.sheepdog"*) rc=0 ;; *) rc=1 ;; esac
	check "symlink says how the plugin upgrades" "$rc"

	# 4. A Homebrew Cellar binary is left alone.
	cleanup_run
	brewbin=$work/homebrew-bin
	cellar=$work/homebrew/Cellar/sheepdog/1.0.0/bin
	mkdir -p "$brewbin" "$cellar"
	cp "$pkg/sheepdog" "$cellar/sheepdog"
	ln -s "$cellar/sheepdog" "$brewbin/sheepdog"
	out=$(HOME=$home PATH="$brewbin:$PATH" SHEEPDOG_INSTALL_DIR=$bin \
		SHEEPDOG_RELEASE_URL="file://$rel" SHEEPDOG_NO_SETUP=1 \
		sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	if [ "$rc" -eq 0 ] && [ ! -e "$bin/sheepdog" ]; then rc=0; else rc=1; fi
	check "Homebrew install is left alone" "$rc"
	case "$out" in *"upgrade it with: brew upgrade sheepdog"*) rc=0 ;; *) rc=1 ;; esac
	check "Homebrew says how it upgrades" "$rc"

	# 5. SHEEPDOG_VERSION pins the release URL. A fake curl maps GitHub
	# releases to the local files and logs the requested URLs.
	cleanup_run
	fake=$work/fake
	mkdir -p "$fake" "$work/pinned"
	for f in "$rel"/*; do cp "$f" "$work/pinned/"; done
	cat >"$fake/curl" <<EOF
#!/bin/sh
url=
out=
while [ "\$#" -gt 0 ]; do
	case "\$1" in
	-o) out=\$2; shift 2 ;;
	http://* | https://* | file://*) url=\$1; shift ;;
	*) shift ;;
	esac
done
printf '%s\n' "\$url" >>"$work/curl-urls"
case "\$url" in
https://github.com/kccarlos/herdr-sheepdog/releases/download/v0.1.18/*)
	cp "$work/pinned/\${url##*/}" "\$out"
	;;
*) exit 22 ;;
esac
EOF
	chmod 755 "$fake/curl"
	out=$(HOME=$home SHELL=/bin/zsh PATH="$fake:$PATH" SHEEPDOG_INSTALL_DIR=$bin \
		SHEEPDOG_VERSION=v0.1.18 SHEEPDOG_NO_SETUP=1 \
		sh "$here/install.sh" 2>&1) && rc=0 || rc=$?
	check "pinned release installs" "$rc"
	grep -q "https://github.com/kccarlos/herdr-sheepdog/releases/download/v0.1.18/checksums.txt" "$work/curl-urls"
	check "pinned release uses the tag URL" "$?"
	;;
*)
	echo "skip supported-release cases on $(uname -s) $(uname -m)"
	;;
esac

# uname_dir <os> <arch> <name>: a directory whose uname reports os and arch.
uname_dir() {
	dir=$work/uname-$3
	mkdir -p "$dir"
	cat >"$dir/uname" <<EOF
#!/bin/sh
case "\${1:-}" in
-s) echo "$1" ;;
-m) echo "$2" ;;
*) exit 1 ;;
esac
EOF
	chmod 755 "$dir/uname"
}

# 6. Linux on ARM installs the linux_arm64 build, on any host: the fake
# uname says aarch64 and the release holds only that tarball.
uname_dir Linux aarch64 linux-aarch64
armrel=$work/armrel
mkdir -p "$armrel"
cp "$rel/sheepdog_v9.9.9_linux_arm64.tar.gz" "$armrel/"
(cd "$armrel" && for f in *.tar.gz; do sum "$f"; done >checksums.txt)
HOME=$home PATH="$dir:/usr/bin:/bin" SHEEPDOG_INSTALL_DIR=$work/armbin \
	SHEEPDOG_RELEASE_URL="file://$armrel" SHEEPDOG_NO_SETUP=1 \
	sh "$here/install.sh" >"$work/out" 2>&1 &&
	[ "$("$work/armbin/sheepdog" version 2>/dev/null)" = "sheepdog v9.9.9" ] && rc=0 || rc=1
check "Linux aarch64 installs the linux_arm64 build and it runs" "$rc"

# A release from before linux/arm64 (pinned, or the latest before the next
# tag) still points ARM Linux at building from source.
oldrel=$work/oldrel
mkdir -p "$oldrel"
cp "$rel/sheepdog_v9.9.9_linux_amd64.tar.gz" "$rel/sheepdog_v9.9.9_darwin_arm64.tar.gz" "$oldrel/"
(cd "$oldrel" && for f in *.tar.gz; do sum "$f"; done >checksums.txt)
HOME=$home PATH="$work/uname-linux-aarch64:/usr/bin:/bin" SHEEPDOG_INSTALL_DIR=$work/never \
	SHEEPDOG_RELEASE_URL="file://$oldrel" SHEEPDOG_NO_SETUP=1 \
	sh "$here/install.sh" >"$work/out" 2>&1 && rc=1 || rc=0
check "a release without linux_arm64 fails" "$rc"
grep -q "the release has no linux_arm64 asset; build from source: https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/quick-start.md#other-ways-to-install" "$work/out" && rc=0 || rc=1
check "a release without linux_arm64 says build from source" "$rc"

# 7. Unsupported platforms get one clear line before downloads. The fake
# uname is first on PATH, so neither curl nor tar is needed.
fake_uname() { # fake_uname <os> <arch> <name> <expected>
	uname_dir "$1" "$2" "$3"
	HOME=$home PATH="$dir:/usr/bin:/bin" SHEEPDOG_INSTALL_DIR=$work/never \
		sh "$here/install.sh" >"$work/out" 2>&1 && rc=1 || rc=0
	check "$3 is rejected" "$rc"
	grep -q "$4" "$work/out"
	check "$3 has the expected message" "$?"
}

fake_uname MINGW64_NT x86_64 windows "Windows is not supported."
fake_uname Linux armv7l linux-arm32 "No release build for Linux armv7l; build from source: https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/quick-start.md#other-ways-to-install"
fake_uname Darwin x86_64 intel-mac "No release build for Darwin x86_64; build from source: https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/quick-start.md#other-ways-to-install"
[ ! -e "$work/never/sheepdog" ]
rc=$?
check "unsupported platforms install nothing" "$rc"

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
echo "all passed"
