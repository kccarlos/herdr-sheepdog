# Measuring screen-sharing smoothness

"As smooth as Marionette" is a number, not an impression. This page is the
recipe: the same device, the same Mac, the same scene, recorded with
`xctrace` for Sheepdog's screen-sharing session and for Marionette, then turned
into one table. Sheepdog is within ~10 % of Marionette when every column is
within 10 %.

The kit has three parts:

- [`Sources/Sheepdog/Signposts.swift`](../../Sources/Sheepdog/Signposts.swift):
  the two `os_signpost` intervals the app emits.
- [`scripts/measure-screen.sh`](../../scripts/measure-screen.sh): it records
  the scene on a connected device and exports it.
- [`scripts/screen_metrics.py`](../../scripts/screen_metrics.py): it turns the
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

The display tables measure what the panel shows, whichever app draws it, so the
first three columns compare fairly. Marionette emits none of Sheepdog's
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
[Vendor/Marionette/README.md](../../Vendor/Marionette/README.md)):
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

Set this up once on the Mac you measure against. It must be a real
Apple-silicon Mac in High Performance mode; a VM's numbers do not count.

1. Open a long web page in Safari, such as a long encyclopedia article, at the
   top.
2. Leave a Finder window to drag next to it.
3. Open a local video in QuickTime Player, set to loop and paused.

Use the same device, orientation, network (LAN, then Tailscale), Mac
resolution and scene for both apps. Close other apps on the device.

`measure-screen.sh` records 35 s and prints a cue for each part. The scene
cannot be driven from code yet, so you follow the cues by hand:

| Time | Cue |
|---|---|
| 0–5 s | hands off (lead-in) |
| 5–15 s | scroll the web page up and down |
| 15–25 s | drag the Finder window around |
| 25–35 s | play the video, hands off |

## Recording

Find the device's id (UDID) with `xcrun xctrace list devices`. Then find each
app's process name, which you pass as `--process`. Run
`xcrun devicectl device info processes --device <UDID>` while the app is open.
Write the results outside the repo:

```sh
ios/scripts/measure-screen.sh record --device <UDID> --label Sheepdog \
  --process Sheepdog --out ~/screen-runs/<date>
ios/scripts/measure-screen.sh record --device <UDID> --label Marionette \
  --process <Marionette process name> --out ~/screen-runs/<date>
ios/scripts/measure-screen.sh table '<Sheepdog table argument>' '<Marionette table argument>'
```

Each `record` does the following:

1. It runs `xctrace record` with the **Animation Hitches** template plus the
   `os_signpost` instrument, `--all-processes`.
2. It exports the `displayed-surfaces-interval`, `hitches` and
   `OSSignpostIntervals` tables to `<label>-<table>.xml`, one file per
   table, because `xctrace export` writes only the first table an XPath
   matches. A table the template lacks is skipped.
3. It prints that app's row and its table argument
   (`LABEL:PROCESS=file,file,file`), which the `table` command takes to put
   both apps in one table.

Saving and exporting take minutes; a 3 s all-process recording took about
5 minutes end to end on a Mac.

Template choices:

- **Animation Hitches** has the display tables, the hitch table and Time
  Profiler samples (`time-profile`), so one recording covers the numbers and
  the CPU profile. Open the `.trace` in Instruments, or use
  `xcrun xctrace show`, to see where time went.
- **Metal System Trace** shows GPU and display detail. Pass
  `--template 'Metal System Trace'` when a number needs explaining. If it has no
  hitch table (not checked yet), that column reads `n/a`.

Both apps are recorded with `--all-processes` rather than `--attach`, because
an App Store build may refuse to be attached to (not checked yet). That keeps
the two recordings comparable.

### Marionette from the App Store

Install Marionette from the App Store on the same device and sign in to the
same Mac in High Performance mode. Run the same scene with the same cues.
Nothing in Sheepdog needs Marionette's source. Under the licence rules, do not
open its `App/` or `Packages/SwiftVNCClient` (see
[ios/Vendor/Marionette/README.md](../../Vendor/Marionette/README.md)). If it is
not on the App Store, build it for your own devices from a clone outside this
repo, without reading those folders.

### Touch-to-photon for Marionette

Signposts cannot reach into Marionette. Measure both apps with a 240 fps
slow-motion video instead:

1. Film the device and the Mac's display together while you tap a
   high-contrast button on the remote screen 10 times.
2. For each tap, count the frames from finger contact to the first change on
   the device's screen. Multiply by 4.17 ms.
3. Do the same for Sheepdog. Its camera numbers check its `TouchToFrame`
   signpost.

On the first device recording, check whether the `display-surface-swap`
table's `hid-time` column is filled. If it is, it may give touch-to-photon
for both apps without a camera.

## Status

- Done: the signpost names, the script, the parser and its tests.
- Not yet run on a device: the parser was written against the column lists of
  a Mac recording, whose display and hitch tables had no rows. Treat the first
  device run as the check. If a column is missing or empty, fix the parser
  with a fixture from that run, with names stripped.
- The present hook and `ScreenFrameMarks` are in place and tested; the
  session page (and its touch input, for `inputSent()`) does not call them
  yet. A headless Mac test reports a presented time of 0 for every present,
  so no test shows that real presents carry a time. `TouchToFrame` ends at the first frame presented after the input,
  which approximates "the first changed frame": while the Mac's screen is
  idle Screen Sharing sends no frames, so the next frame is the change.

Check on the first device run:

1. fps is at or below the panel's refresh rate, and the frame count agrees
   with `displayed-surfaces-per-second`. Overlapping surface rows would
   inflate fps without any error.
2. The `hitches` table's `process` cell names the app; the hitch ratio
   filters on it.
3. Whether `display-surface-swap`'s `hid-time` is filled (see above).
4. `TouchToFrame` and `FrameDecodeToPresent` intervals appear at all (a
   presented time of 0 would end none of them), and their end messages read
   `presented <t> now <t>` with `now` a little after `presented`.
