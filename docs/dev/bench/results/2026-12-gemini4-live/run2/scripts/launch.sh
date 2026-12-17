#!/bin/bash
# launch.sh NAME driver-args...  -> runs the driver as a gui/<uid> LaunchAgent (Keychain unlocked)
set -e
NAME=$1; shift
R=$HOME/sheepdog-study/runs; L=$R/launchd; mkdir -p $L
W=$L/$NAME.sh
{
  echo '#!/bin/zsh'
  echo 'export PATH=$HOME/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin'
  echo "cd $R"
  echo 'set -a; . ./bench.env; set +a'
  printf 'exec caffeinate -i python3 %s/tools/driver.py' "$R"
  for a in "$@"; do printf ' %q' "$a"; done
  echo
} > $W
chmod 700 $W
P=$HOME/Library/LaunchAgents/test.sheepdog.study.$NAME.plist
cat > $P <<EOS
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>test.sheepdog.study.$NAME</string>
<key>ProgramArguments</key><array><string>$W</string></array>
<key>RunAtLoad</key><true/>
<key>StandardOutPath</key><string>$L/$NAME.out</string>
<key>StandardErrorPath</key><string>$L/$NAME.out</string>
</dict></plist>
EOS
launchctl bootout gui/$(id -u)/test.sheepdog.study.$NAME 2>/dev/null || true
launchctl bootstrap gui/$(id -u) $P && echo "launched $NAME"
