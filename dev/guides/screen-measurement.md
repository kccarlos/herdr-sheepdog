# Measuring screen-sharing smoothness

"As smooth as Marionette" is a number, not an impression. This page is the
recipe: the same device, the same Mac, the same scene, recorded with
`xctrace` for Sheepdog's screen-sharing session and for Marionette, then turned
into one table. Sheepdog is within ~10 % of Marionette when every column is
within 10 %.

The kit has three parts:

- [`Sources/Sheepdog/Signposts.swift`](../../ios/Sources/Sheepdog/Signposts.swift):
  the two `os_signpost` intervals the app emits.
- [`scripts/measure-screen.sh`](../../ios/scripts/measure-screen.sh): it records
  the scene on a connected device and exports it.
- [`scripts/screen_metrics.py`](../../ios/scripts/screen_metrics.py): it turns the
  export into the table. It uses only the Python standard library. Its tests run
  against a small synthetic export:
  `python3 -I -m unittest discover -s ios/scripts -p 'screen_metrics_test.py'`.

Commit the script and the numbers, never the `.trace` files.

## The numbers

| Column | Source (xctrace table) | Both apps? |
|---|---|---|
| fps | `displayed-surfaces-interval`: frames on the busiest display, divided by the time from the first frame to the end of the last | yes |
| frame p50 / p95 ms | The same rows: how long each frame stayed on screen, nearest-rank percentile | yes |
| hitch ms/s | `hitches`: total hitch time of the app's process per second of frames (Apple's hitch ratio) | yes |
| touch→photon p50 / p95 ms | `OSSignpostIntervals`: Sheepdog's `TouchToFrame` interval, ended at the presented time (see [Where an interval ends](#where-an-interval-ends)) | Sheepdog only |
| decode→present p50 / p95 ms | `OSSignpostIntervals`: Sheepdog's `FrameDecodeToPresent` interval, the same way | Sheepdog only |
| fps while changing | The display rows again, leaving out frames left on screen for 100 ms (`IDLE_MS`) or longer: frames per second of the time the picture changes | yes |
| idle s | The phase's length minus that changing time: how long the picture sat still | yes |
| decoded fps while changing | `FrameDecodeToPresent` intervals per second of changing time. One interval is open at a time, so this is a lower bound on the Mac frames shown | Sheepdog only |
| Mac encoded fps | The Mac's encoder log (`avconferenced`, `VCPEncStatsMonitor … Enc_fps`, one line a second per session), averaged over the phase's wall-clock window (from the trace's `start-date`) | yes |

The display tables measure what the panel shows, whichever app draws it, so the
fps, frame-time and hitch columns compare fairly. Raw fps also counts still
time (between strokes, during a long press), so read fps while changing beside
it. The Mac's encoded fps is what the Mac sends, not a count of picture
changes: in the first final runs it fell to 0 on a still screen in Sheepdog's
sessions but stayed near 40 in Marionette's. Marionette emits none of Sheepdog's
signposts, so its two latency columns read `n/a`. For its touch-to-photon
number, see [Touch-to-photon for Marionette](#touch-to-photon-for-marionette).

## The signposts

Both intervals use the subsystem `com.github.kccarlos.herdr-sheepdog-ios.screen`
and the category `ScreenMeasure`. `screen_metrics.py` matches these exact
names, and its test reads `Signposts.swift` so the two cannot drift. Wrap a
call like this:

```swift
let state = Signposts.begin(Signposts.frameDecodeToPresent)
// ... later, wherever the interval ends:
Signposts.end(Signposts.frameDecodeToPresent, state)
```

`ScreenFrameMarks` (in SheepdogKit) decides where they begin and end, and
`Signposts.marks()` turns them into signposts. The renderer feeds it through
Sheepdog's present hook in the vendored renderer
(`DisplayRenderer.setFrameObserver(_:)`, which reports each submitted frame,
each `drawable.addPresentedHandler` in `RenderCore.render` and each
`suspendDrawing()`; see
[Vendor/Marionette/README.md](../../ios/Vendor/Marionette/README.md)):
`Signposts.observe(renderer, into: marks)`. Frame serials are per renderer,
so each renderer gets its own `marks()`.

- **`FrameDecodeToPresent`**
  - Begin: the renderer takes a frame from the mailbox (`submitted`). The
    back end decodes before the mailbox, so this starts after the decode.
  - End: the presented time of the first draw of that frame, or of a newer
    frame that replaced it before it was drawn. One interval is open at a
    time.
- **`TouchToFrame`**
  - Begin: the session's touch input calls `marks.inputSent()` when an input
    event goes to the Mac. Keep at most one open; inputs while one is open
    are ignored.
  - End: the first present of a frame submitted after the input. A redraw of
    an older frame, such as the local pointer moving, does not end it. High
    Performance frames are whole pictures (`damage: .full`), so there is no
    dirty-rect check.

A drawable the system dropped reports a presented time of 0 and ends nothing.

### Where an interval ends

The signpost itself ends when Metal's presented handler runs, on its callback
thread, some time after the frame reached the screen. So `Signposts` writes the
real time into the end message, `presented <t> now <t>` (both
`CACurrentMediaTime` seconds: the drawable's `presentedTime` and the moment
the handler ran), and `screen_metrics.py` takes `now − presented` off the
interval. An interval without that message (an older build) keeps its recorded
length. In the Simulator, whose drawables have no presented handler, the
"presented" time is when the GPU finished the draw; no Simulator numbers are
recorded.

### Intervals nothing answers

An interval stays open until a frame answers it. A tap that changes nothing on
the Mac keeps `TouchToFrame` open until some unrelated frame (a clock tick, a
cursor blink, the next part of the scene) seconds later, and inputs in between
are ignored. One such outlier would wreck a 20-sample p95. Two guards:

- **Suspend.** `suspendDrawing()` (the app leaving the foreground) reports
  `.suspended`, and `Signposts.observe` calls `marks.reset()`. The open
  intervals end with the message `dropped`, and `screen_metrics.py` skips them.
- **Cap.** `screen_metrics.py` leaves out any interval over 1 s (`CAP_MS`)
  after the presented-time correction. It prints how many it left out, and how
  many were dropped, on stderr, for example
  `Sheepdog: left out TouchToFrame: 1 over 1000 ms, 0 dropped; …`. Quote
  those counts with the results; many left out means the scene's taps did not
  change the screen.

Signposts cost almost nothing when Instruments is not recording, so they stay
in release builds.

## The scene

Measure against a real Apple-silicon Mac in High Performance mode; a VM's
numbers do not count. Make the scene's files with
[`scripts/screen-scene.sh`](../../ios/scripts/screen-scene.sh) and copy them to
`~/screen-scene` on that Mac (`scp -r`). The Mac needs Screen Sharing on and
nothing else: no Accessibility or Automation grant, because the phone drives
the scene and the script only runs `open`, `pkill`, `osacompile` and
`log show` over ssh.

The pages are shown by [`scripts/scene-viewer.js`](../../ios/scripts/scene-viewer.js),
not Safari: a plain window with a WebKit view, 520 points wide, 250 points
below the top of the menu-bar screen, made fresh each run and placed again
once when the session's virtual display arrives. Safari restores its last
session's windows even when started with `open -F`, and in the first runs a
looping video restored that way played behind the page in some runs only, and
showed on one app's display but not on the other's. `measure-screen.sh`
compiles the viewer on the Mac (`osacompile`) the first time, as two
applets: "Scene Page" and "Scene Video".

[`ScreenSceneUITests`](../../ios/Tests/SheepdogUITests/ScreenSceneUITests.swift)
plays it on the device, for Sheepdog or for any other app given by bundle id
(`TEST_RUNNER_SHEEPDOG_SCENE_APP`):

| Phase | What happens | Lasts |
|---|---|---|
| unlock | Sheepdog signs in at the Mac's lock screen itself (the script launched it with the password); another app has the test type it (macOS locks again when the session ends) | — |
| scroll | two-finger strokes, 0.8 s each, down and up, 10 of them, between 0.85 and 0.5 of the screen's height on the long page; each is an activity `SCENE stroke` | about 14.7 s (each stroke adds about 0.5 s of event setup) |
| drag | long-press the scene window's title bar (`--drag x,y,dy`, fractions of the screen), then in one press drag it down, up and down again; it ends moved by `dy` | about 6 s |
| video | the script opens "Scene Video" on the Mac (a muted 1080p video plays at once in its own window over the page); hands off | 10 s, after 3 s to start |

Each phase runs in an XCTest activity `SCENE phase <name>`. XCTest records
activities as signposts, so `screen_metrics.py --phases` cuts the recording
into one row per phase. (Signposts of the test runner's own were missing from
some all-process recordings; XCTest's were not.) Two-finger strokes go
through XCTest's event synthesizer by name
([`SynthesizedTouches`](../../ios/Tests/SheepdogUITests/SynthesizedTouches.swift)),
because XCUITest has no public two-finger drag.

Pick `--drag` from the `connected` screenshot of a first run, for each app
and device: the two apps lay the Mac's display out differently. In every run,
check the screenshots: `connected` the same for both apps (the page at its
top, nothing else moving, nothing over the stroke band), `after scroll` with
the page back near its top (a stroke that starts on anything but the page
scrolls nothing), `after drag` with the window moved down, and
`video` and `video end` different from each other (the video plays).
`TEST_RUNNER_SHEEPDOG_SCENE_STEP=probe` plays one scroll stroke and takes a
screenshot, which shows how far one stroke scrolls in each app.

## Recording

Build the UI tests once (`xcodebuild build-for-testing -scheme Sheepdog
-destination generic/platform=iOS -derivedDataPath <dd>`), save the other app's
Mac in it once (`TEST_RUNNER_SHEEPDOG_SCENE_STEP=setup`; that run's log holds
the typed password, so delete it), then per run:

```sh
ios/scripts/measure-screen.sh scene --device <UDID> --label sheepdog-1 \
  --app com.github.kccarlos.herdr-sheepdog-ios --process Sheepdog --out ~/screen-runs/<date> \
  --xctestrun <dd>/Build/Products/<…>.xctestrun --host <Mac address> --account <account> \
  --keychain <keychain service> --mac <ssh destination> --drag <x,y,dy>
```

Interleave the apps (Sheepdog, other, Sheepdog, …), three runs each, and take
the median per phase. Only one viewer gets High Performance at a time, and
other work on the Mac skews its encoder: keep the Mac quiet (no builds or
simulators) while recording.

What `scene` does, and why:

1. It quits Safari and the scene's applets and opens "Scene Page" fresh on the
   long page, so every run starts the same.
2. It starts `xctrace record` **before** the test, with the **Time Profiler**
   template plus the **Display**, **Hitches** and **os_signpost** instruments,
   `--all-processes`:
   - The **Animation Hitches** template drops every device recording within
     about a second ("Device disconnected"), on an iPhone 13 and an iPad on
     iOS 27; the same instruments added to Time Profiler record.
   - A recording started while an XCUITest session runs drops the same way.
     Started first, it survives the test.
   - Some recordings still drop at once, at random. The script checks the
     xctrace log 5 s in and starts again, up to 4 times. One recording crashed
     xctrace (`Abort trap`) mid-run; run that one again.
3. Each recording also leaves a 1–5 GB `instruments*.ktrace` in `$TMPDIR`
   that xctrace does not remove (a day of runs filled a disk). `scene`
   deletes the ones made during its run and refuses to start with under
   15 GB free.
4. For Sheepdog the password never goes to the test runner. The test
   starts with only the host, the account, `ATTACH=1` and a nonce, and waits for the app; once the test
   case has started, the script launches the app with `xcrun devicectl device process launch
   --environment-variables` (password, nonce and a lock-check token: the time at which it saw the Mac
   locked over ssh; a Mac that is not locked gets none) and the app signs in at the lock screen itself
   (`ScreenTestUnlock`). The test finds this run's app by the nonce in its log. This is the flow of
   `ScreenClipboardUITests`. The script installs the build next to the `.xctestrun` first, because
   `test-without-building` installs the app only when the test launches it. It prints the number of log
   lines that hold the password and exits non-zero unless it is 0 for Sheepdog. The password is in
   `devicectl`'s `--environment-variables` argument, so `ps` shows it for a moment (no file or stdin
   form is known); it is never written to a file. The token is taken just before the launch, since the app
   accepts it for 60 s. The test case must start within 300 s. On any exit, `scene` also stops
   `xcodebuild` and `xctrace` and quits the app on the device, so its environment does not live on.
5. It runs the test, opens the video at `SCENE video`, stops the recording
   when the test ends, saves the Mac's encoder log lines since the run began
   (`LABEL-mac-enc.log`) and the trace's table of contents (`LABEL-toc.xml`),
   and prints one row per phase. XCTest writes typed text into its activity
   names, so for another app the test log and the signpost export hold the Mac's password
   (Sheepdog types nothing from the test, so they hold none). `scene` replaces it with `[redacted]` (a token that keeps the XML valid),
   deletes the result bundle and the trace, and keeps the screenshots and the
   exported tables.

`record` is the hand-driven version (you follow printed cues); it uses
Animation Hitches by default, which drops on device as above, so pass
`--template 'Time Profiler'` and add the instruments, or use `scene`.

### The other app (Marionette)

Build it from a clone outside this repo for your own devices, without reading
its `App/` or `Packages/SwiftVNCClient` (licence rules:
[Vendor/Marionette/README.md](../../ios/Vendor/Marionette/README.md)): run its
`Scripts/bootstrap.sh`, change `PRODUCT_BUNDLE_IDENTIFIER` in its
`project.yml` to an identifier of your own (and drop the
`PROVISIONING_PROFILE` line), `xcodegen generate`, then
`xcodebuild build -project Marionette.xcodeproj -scheme Marionette
-configuration Debug -destination generic/platform=iOS -allowProvisioningUpdates
DEVELOPMENT_TEAM=<team> CODE_SIGN_STYLE=Automatic` and
`xcrun devicectl device install app`. Launched with `-MarionetteDiagnostics`
(the test does this), its remote display's accessibility value gives the mode
and display size. Its defaults (Mode Automatic, Show "Fit This Device",
Retina) ask for High Performance with a display sized to the device, as
Sheepdog does; check the mode in each run's `SCENE details` line.

### Touch-to-photon for Marionette

Signposts cannot reach into Marionette. Measure both apps with a 240 fps
slow-motion video instead:

1. Film the device and the Mac's display together while you tap a
   high-contrast button on the remote screen 10 times.
2. For each tap, count the frames from finger contact to the first change on
   the device's screen. Multiply by 4.17 ms.
3. Do the same for Sheepdog. Its camera numbers check its `TouchToFrame`
   signpost.

The `display-surface-swap` table cannot stand in for the camera. Its
`hid-time` is 0 on almost every row; on the few rows that have it (34 in a
14.7 s scroll phase), swap time minus `hid-time` is the time from a touch
to the next swap of the device's display, whatever that frame shows. It is
not the round trip to the Mac.

## Status

- First device runs: 2026-12-14, iPhone 13 and iPad, against a real
  Apple-silicon Mac; results and the exact commands are kept outside the repo
  with the other run notes. Their scenes differed between runs (a restored
  video played behind the page in some), and their drags missed the window.
- Final iPhone 13 runs, 2026-12-14, with this recipe (fresh scene window,
  one-press drag, the video in its own window): kept outside the repo too.
  Every drag moved the window and every video played. In the first series
  the up strokes started on a stale Mac dialog in Sheepdog's layout only, so
  they scrolled nothing; the stroke band was moved lower and the series run
  again.
- After a day of recordings the iPhone itself ran out of storage ("No space
  left on device" installing the test runner) and `xctrace` hung while
  stopping; a reboot of the phone freed the space.
- Checked on those runs: frame counts are at or below the panel's refresh
  rate; `TouchToFrame` and `FrameDecodeToPresent` intervals appear, ended by
  real presented times.
- Not done: touch-to-photon for the other app (needs the camera method above).
