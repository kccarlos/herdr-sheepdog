#!/bin/bash
# Temporary: red/green proof and before/after pictures; removed before review.
set -u
want=$(sed -nE 's#.*/Applications/Xcode_([0-9.]+)\.app.*#\1#p' .github/workflows/ios.yml | head -1)
for app in /Applications/Xcode*.app; do
  case "$(defaults read "$app/Contents/Info" CFBundleShortVersionString)" in "$want"|"$want".*) export DEVELOPER_DIR=$app/Contents/Developer ;; esac
done
T=$(mktemp -d); HEADSHA=$(git rev-parse HEAD)
UDID=$(xcrun simctl list devices available --json | python3 -c '
import json,sys
f=[([int(p) for p in r.rsplit("iOS-",1)[1].split("-")],d["udid"]) for r,ds in json.load(sys.stdin)["devices"].items() if "iOS-" in r for d in ds if d["name"].startswith("iPhone") and "Duo" not in d["name"] and "Fold" not in d["name"]]
print(max(f)[1])')
xcrun simctl shutdown all; xcrun simctl boot "$UDID" && xcrun simctl bootstatus "$UDID" -b >/dev/null || exit 70
go build -o "$T/sheepdog" ./cmd/sheepdog || exit 70
printf '[update]\ncheck = false\nauto_restart = false\n' > "$T/config.toml"
HOME="$T" SHEEPDOG_DATA_DIR="$T" SHEEPDOG_STATE_PATH="$T/state.json" "$T/sheepdog" serve --config "$T/config.toml" --brain=off --herdr=mock --voice=off --cli=off --dev --port 7799 --env-file /dev/null >"$T/daemon.log" 2>&1 &
DPID=$!
trap 'kill $DPID' EXIT
(cd ios && xcodegen generate >/dev/null) || exit 70
xc() { (cd ios && xcodebuild -scheme Sheepdog -destination "id=$UDID" -derivedDataPath "$T/dd" -skipPackagePluginValidation "$@"); }
shot() {
  xc build -quiet >"$OUT/build-$1.log" 2>&1 || { echo "build $1 failed"; grep error: "$OUT/build-$1.log" | head -5; exit 1; }
  xcrun simctl uninstall "$UDID" com.github.kccarlos.herdr-sheepdog-ios 2>/dev/null
  xcrun simctl install "$UDID" "$T/dd/Build/Products/Debug-iphonesimulator/Sheepdog.app" || exit 70
  xcrun simctl launch "$UDID" com.github.kccarlos.herdr-sheepdog-ios -sheepdogResetState -sheepdogNoAnimations -sheepdogAddress 127.0.0.1:7799 >/dev/null || exit 70
  sleep 25
  xcrun simctl io "$UDID" screenshot "$OUT/$1.png" >/dev/null 2>&1; sips -Z 1200 "$OUT/$1.png" >/dev/null
  echo "shot $1"
}
git checkout -q e79ef1513 -- ios/Sources; shot before
git checkout -q "$HEADSHA" -- ios/Sources; shot after
run() {
  xc test -only-testing:SheepdogKitTests/NoVoiceTests >"$OUT/test-$1.log" 2>&1
  echo "$1: xcodebuild exit $?"
  grep -E "Test Case .*(failed|passed)|error: .*XCTAssert|Executed [0-9]+ tests" "$OUT/test-$1.log" | cut -c1-200 | grep -E "NeedsSomething|failed|error|Executed" | head -8
}
sed -i '' 's/conversationModel.sendingTyped, canAsk else/conversationModel.sendingTyped else/' ios/Sources/Sheepdog/SessionViewModel.swift
git diff --stat HEAD -- ios/Sources | tail -1
run red
git checkout -q "$HEADSHA" -- ios/Sources
run green
