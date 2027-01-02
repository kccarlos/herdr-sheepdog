# Sourced by grok-test.sh on tmp/b8-pics only: pictures of B8PicsUITests, throw-away.
pics_job() { # <device>-<look>_<look>[/test,test]
  local what=${1%%/*} list="" t look large udid name files only=()
  case $1 in */*) list=${1#*/} ;; esac
  mkdir -p "$RESULTS/pics"
  xcode
  read -r udid name <<< "$(udid "${what%%-*}")"
  [ -n "$udid" ] || fault "no simulator"
  echo "$name $udid"
  boot "$udid" > "$RESULTS/boot.txt" 2>&1 || fault "no boot"
  case $what in *large*) large=true ;; *) large=false ;; esac
  defaults write com.apple.iphonesimulator ConnectHardwareKeyboard -bool $large
  xcrun simctl spawn "$udid" defaults write com.apple.keyboard.preferences AutomaticMinimizationEnabled -bool $large
  xcrun simctl shutdown "$udid"
  boot "$udid" >> "$RESULTS/boot.txt" 2>&1 || fault "no second boot"
  xcrun simctl status_bar "$udid" override --time 14:36 --batteryState discharging --batteryLevel 100 --cellularBars 4 --wifiBars 3
  cd ios || stop "no ios"
  xcodegen generate --spec project.yml > "$RESULTS/xcodegen.log" 2>&1 || stop "xcodegen failed"
  xcodebuild build-for-testing -project Sheepdog.xcodeproj -scheme Sheepdog -configuration Debug -destination 'generic/platform=iOS Simulator' \
    -derivedDataPath "$CI/dd" -clonedSourcePackagesDirPath "$CI/spm" -disableAutomaticPackageResolution -skipPackagePluginValidation ARCHS=arm64 \
    COMPILER_INDEX_STORE_ENABLE=NO ENABLE_DEBUG_DYLIB=NO > "$RESULTS/build.log" 2>&1 || { compile_errors "$RESULTS/build.log"; stop "the app does not build"; }
  mark built
  XCTESTRUN=$(ls -t "$CI"/dd/Build/Products/*.xctestrun | head -1)
  if [ -n "$list" ]; then for t in ${list//,/ }; do only+=("-only-testing:SheepdogUITests/B8PicsUITests/$t"); done; else only=(-only-testing:SheepdogUITests/B8PicsUITests); fi
  for look in $(echo "${what#*-}" | tr _ ' '); do
    large=0; [ "$look" != large ] || large=1
    t=light; [ "$look" != dark ] || t=dark
    xcrun simctl ui "$udid" appearance $t
    TEST_RUNNER_B8_SHOTS="$RESULTS/pics" TEST_RUNNER_B8_LOOK=$t TEST_RUNNER_B8_LARGE=$large \
      perl -e 'alarm 3000; exec @ARGV' xcodebuild test-without-building -xctestrun "$XCTESTRUN" -destination "id=$udid" -collect-test-diagnostics never \
      -test-timeouts-enabled YES -default-test-execution-time-allowance 600 -maximum-test-execution-time-allowance 600 \
      -resultBundlePath "$RESULTS/$look.xcresult" "${only[@]}" > "$RESULTS/$look.log" 2>&1
    mark "$look: status $?, $(ls "$RESULTS"/pics/*.png 2> /dev/null | wc -l | tr -d ' ') pictures so far"
    grep -E "^Test Case .* (passed|failed) \(" "$RESULTS/$look.log" | sed -E "s/^Test Case '-\[SheepdogUITests\.//" | head -20
    grep -hE 'error: -\[|Fatal error' "$RESULTS/$look.log" | sed -E 's#^/.*/##' | cut -c1-200 | head -30
  done
  xcrun simctl ui "$udid" appearance light
  xcrun simctl status_bar "$udid" clear
  cd "$RESULTS/pics" || stop "no pictures"
  for t in *.png; do sips -Z 1300 "$t" > /dev/null 2>&1; done
  cat missed-*.txt 2> /dev/null | sort | uniq -c | head -40
  zip -q -r "$RESULTS/pics.zip" .
  files=/opt/cursor/artifacts
  { mkdir -p "$files" || sudo -n sh -c "mkdir -p $files && chmod 777 $files"; } 2> /dev/null
  cp "$RESULTS/pics.zip" "$files/$(basename "$RESULTS")-pics.zip" || echo "could not hand over the pictures"
  cd "$root" || stop "no root"
  passed=1
}
