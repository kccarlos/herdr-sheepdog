# Shared helpers for the README media scripts (sourced, not run).

# warm_browser BINARY: start the Chromium once, load an empty page and quit.
# The first start of Google Chrome on a Mac takes minutes (123 to 182 s on
# three new cloud Macs, the next one 6 s), while the Go tools give its DevTools
# page 20 s. Call it before them. The alarm only ends a browser that hangs.
warm_browser() {
	local profile
	profile=$(mktemp -d -t sheepdog-warm)
	perl -e 'alarm 400; exec @ARGV' "$1" --headless=new --user-data-dir="$profile" --no-first-run \
		--no-default-browser-check --use-mock-keychain --dump-dom about:blank >/dev/null 2>&1 ||
		{ echo "the browser did not start: $1" >&2; return 1; }
	rm -rf "$profile"
}

# to_gif IN OUT WIDTH FPS [EXTRA_FILTER]: a palette GIF, scaled to WIDTH,
# then squeezed with gifsicle when it is installed.
to_gif() {
	local in=$1 out=$2 width=$3 fps=$4 extra=${5:-}
	local pre="fps=$fps,scale=$width:-1:flags=lanczos"
	[ -n "$extra" ] && pre="$extra,$pre"
	ffmpeg -loglevel error -y -i "$in" -filter_complex \
		"$pre,split[a][b];[a]palettegen=stats_mode=diff:max_colors=128[p];[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle" \
		"$out"
	if command -v gifsicle >/dev/null; then
		gifsicle -O3 --batch "$out"
	fi
	ls -l "$out" | awk '{printf "%s: %.0f KB\n", $NF, $5/1024}'
}
