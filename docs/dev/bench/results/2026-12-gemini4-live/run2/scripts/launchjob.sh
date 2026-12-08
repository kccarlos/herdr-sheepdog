#!/bin/bash
# launchjob.sh NAME SCRIPT -> run SCRIPT as gui/<uid> LaunchAgent
set -e
NAME=$1; SCRIPT=$2; L=$HOME/sheepdog-study/runs/launchd
P=$HOME/Library/LaunchAgents/test.sheepdog.study.$NAME.plist
cat > $P <<EOS
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>test.sheepdog.study.$NAME</string>
<key>ProgramArguments</key><array><string>$SCRIPT</string></array>
<key>RunAtLoad</key><true/>
<key>StandardOutPath</key><string>$L/$NAME.out</string>
<key>StandardErrorPath</key><string>$L/$NAME.out</string>
</dict></plist>
EOS
launchctl bootout gui/$(id -u)/test.sheepdog.study.$NAME 2>/dev/null || true
launchctl bootstrap gui/$(id -u) $P && echo "launched $NAME"
