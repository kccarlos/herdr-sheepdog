#!/usr/bin/env bash
# Makes the measurement scene's files in DIR: a long web page, a page that plays
# a 1080p video muted and looping, the video (ffmpeg's moving test pattern,
# 30 s, no sound) and the window that shows them (scene-viewer.js, which
# measure-screen.sh compiles on the Mac). Copy DIR to ~/screen-scene on the Mac
# you measure against.
# Recipe: ios/docs/dev/screen-measurement.md.
#
#   screen-scene.sh DIR
set -euo pipefail
[[ $# -eq 1 ]] || { sed -n '7p' "${BASH_SOURCE[0]}" | sed 's/^# //' >&2; exit 2; }
dir="$1"
mkdir -p "$dir"
{
  echo '<!doctype html><html><head><meta charset="utf-8"><title>Scene page</title>'
  echo '<style>body{font:18px -apple-system;margin:2em;max-width:60em}h2{color:#246}</style></head><body>'
  echo '<h1>Smoothness scene: a long page</h1>'
  line="The quick brown fox jumps over the lazy dog while the screen keeps changing line after line. "
  for i in $(seq 1 400); do
    printf '<h2>Section %d</h2><p>%s%s%s%s%s%s</p>\n' "$i" "$line" "$line" "$line" "$line" "$line" "$line"
  done
  echo '</body></html>'
} >"$dir/scene.html"
# Safari plays a muted video without a click; opening the .mp4 itself shows a dialog.
cat >"$dir/video.html" <<'HTML'
<!doctype html><html><head><meta charset="utf-8"><title>Scene video</title><style>html,body{margin:0;background:#000;height:100%}video{width:100%;height:100%;object-fit:contain}</style></head><body><video src="scene-1080p.mp4" autoplay muted loop playsinline></video></body></html>
HTML
[[ -f "$dir/scene-1080p.mp4" ]] || ffmpeg -loglevel error -f lavfi -i testsrc2=size=1920x1080:rate=30 -t 30 \
  -c:v libx264 -pix_fmt yuv420p -preset veryfast -crf 20 -an "$dir/scene-1080p.mp4"
cp "$(dirname "${BASH_SOURCE[0]}")/scene-viewer.js" "$dir/"
echo "Scene in $dir: scene.html, video.html, scene-1080p.mp4, scene-viewer.js"
