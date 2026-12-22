# Marionette packages (vendored)

The Apple Screen Sharing client from [Marionette](https://github.com/TuringSoftware/Marionette)
(Turing Software, LLC), copied here so the app can show and control the paired Mac's screen
through the Screen Sharing server built into macOS ("Show screen" on a Mac's computer page).

## Where it comes from

- Marionette commit `854290c3f68b9f6e46e73fc097eb10842d10f0ac` (version 1.0.1, 2026-12-01), the
  folders of the same names under `Packages/`.
- libsrtp commit `448c27f9d976330f42f000000d6a0719b63dd073`, the commit Marionette pins as a
  submodule. Only the C files that `SwiftSRTP/Package.swift` compiles, the headers and `LICENSE`
  are copied, into `SwiftSRTP/Sources/CLibSRTP/libsrtp`, unmodified, except for its crypto backend
  (see "Changes from Marionette", 2026-12-14).

| Package | Products | What it is |
|---|---|---|
| `AppleScreenSharing` | `AppleScreenSharing`, `ARDProtocol`, `ARDCrypto` | Apple's Screen Sharing protocol: login (SRP), encryption, High Performance and Standard modes |
| `RemoteDesktopCore` | `RemoteDesktopCore`, `RemoteDesktopSimulated`, `RemoteDesktopConformance` | The back-end contract, transport protocols and value types |
| `RemoteDesktopDecode` | `RemoteDesktopDecode` | VideoToolbox and AudioToolbox decoding |
| `RemoteDesktopTransport` | `RemoteDesktopTransport` | TCP, UDP and SOCKS5 |
| `SwiftSRTP` | `SwiftSRTP` | libsrtp on CommonCrypto, for High Performance media |
| `RemoteDesktopMedia` | `RemoteDesktopRender` | The Metal renderer and audio output |
| `RemoteDesktopInteraction` | `RemoteDesktopInteraction` | Touch, pointer and keyboard translation |

## Licence

These packages are licensed under the Apache License 2.0 ([LICENSE-APACHE](LICENSE-APACHE)); each
source file says so in its SPDX header. Sheepdog's own code stays under its MIT licence. The
third-party work they build on is listed in [NOTICE](NOTICE): libsrtp (BSD 3-Clause, its licence in
`SwiftSRTP/Sources/CLibSRTP/libsrtp/LICENSE`), BigInt (MIT, fetched by Swift Package Manager), and
remotex and rootshell-vnc (MIT, whose notices are in the files that follow them).

Not copied, and not to be copied: Marionette's `App/` folder and its `SwiftVNCClient` package,
which are GPL-3.0-or-later, and `MarionetteKit`, which links `SwiftVNCClient`. `SwiftSSH2` and
`COpenSSL` are left out because Sheepdog does not tunnel Screen Sharing over SSH.

## Changes from Marionette

Each changed file says so under its SPDX header.

- `RemoteDesktopTransport`: removed `SSHConnection.swift`, `SFTPFileTransfer.swift` and
  `SSHTunnelTests.swift`, and the `SwiftSSH2` dependency in `Package.swift`, so the build needs
  neither libssh2 nor OpenSSL.
- `AppleScreenSharing`: BigInt is pinned with `exact: "5.7.0"` in place of `from: "5.7.0"`, as every
  package of the app is pinned exactly; removed `Tests/AppleScreenSharingTests/LiveTests.swift`,
  which needs a real Mac and the SSH tunnel.
- `RemoteDesktopMedia` (2026-12-13): `DisplayRenderer.setFrameObserver(_:)` reports each submitted
  frame, each present (`drawable.addPresentedHandler` in `RenderCore.render`) and each
  `suspendDrawing()`. The app's screen measurement uses them to end its signposts at the time a
  frame reached the screen (in the Simulator, whose drawables have no presented handler, when the
  GPU finished the draw) and to drop open ones when drawing stops
  ([dev/guides/screen-measurement.md](../../../dev/guides/screen-measurement.md)). Changed:
  `DisplayRenderer.swift`, `RenderCore.swift`, and `DisplayRendererTests.swift` (its tests).

- `RemoteDesktopCore` and `AppleScreenSharing` (2026-12-14): `SessionNotice.remoteDisplaysAsleep(Bool)`,
  sent by `ARDEngine` when the Mac's status 5 or 6 (displays asleep, awake) changes the state. A Mac whose
  displays sleep (about 30 s idle at its lock screen) sends no picture and ignores display changes
  until woken; the app wakes it before resizing and says so meanwhile. The media stall watch rests
  while the displays sleep and counts again from the wake, so a sleeping Mac does not end the session.
  Changed: `Session.swift`, `ARDEngine.swift`, `ARDSessionCore.swift`, and `ScriptedMacTests.swift`
  (their tests).
- `RemoteDesktopMedia` (2026-12-14): on iOS and visionOS, `DisplayRenderer` draws at most once per
  display refresh (`FramePacer`, ticked by a `CADisplayLink` that runs while draws are asked for and
  stops after 100 ms without one). A request draws at once if nothing was drawn since the last tick,
  and otherwise waits for the next tick, which draws the newest state. Before, every frame and every
  pointer move was a draw of its own: in a drag they came faster than the display, each draw waited a
  refresh for a drawable, and a Mac frame reached the screen 61 ms (median) after it was decoded; paced,
  47 ms on the same scene. Frames that arrive two to a refresh now show only the newer one. On macOS it
  draws on every request, as before. Changed: `DisplayRenderer.swift`,
  `DisplayRendererTests.swift` (`FramePacingTests`); new: `FramePacer.swift`, `FramePacerTests.swift`.

- `SwiftSRTP` (2026-12-14): libsrtp's AES-ICM and HMAC-SHA1 come from Apple's CommonCrypto, so the
  app compiles no cipher or hash of its own and can declare `ITSAppUsesNonExemptEncryption = false`
  ([app-store-review.md](../../../dev/guides/app-store-review.md#61-export-compliance)).
  - **New:** `libsrtp/crypto/cipher/aes_icm_cc.c` and `libsrtp/crypto/hash/hmac_cc.c`. They are
    libsrtp's own OpenSSL backend files (`aes_icm_ossl.c`, `hmac_ossl.c`, same commit) with
    CommonCrypto calls in place of OpenSSL's: `CCCryptorCreateWithMode` with `kCCModeCTR` and
    `kCCModeOptionCTR_BE`, `CCCryptorReset` per packet, and `CCHmacInit`/`Update`/`Final` with
    `kCCHmacAlgSHA1`. They register what libsrtp registers without `GCM`: AES-ICM-128, AES-ICM-256
    and HMAC-SHA1. As libsrtp's built-in files do, they refuse to run the 16-bit block counter past
    0xFFFF, and refuse keys and tags over 20 bytes.
  - **Removed (no longer compiled, so not copied):** `aes.c`, `aes_icm.c`, `sha1.c` and `hmac.c`. Their
    headers stay; `srtp_priv.h` still includes `aes.h`, for declarations only.
  - **Unchanged:** libsrtp's protocol code (`srtp.c`, the kernel, replay and key-limit files).
  - **Changed:** `Package.swift` and `config/config.h` (its comment only).
  - **Tests:** `Tests/SwiftSRTPTests/RFCVectorTests.swift` covers RFC 3711 B.2 and B.3, RFC 6188 7.1
    and 7.2, RFC 2202, libsrtp's reference packets and its self-tests, all through libsrtp's own API.
    It reaches that API through a test-only C target, `Tests/CLibSRTPTestSupport`, which the app does
    not link.
- `RemoteDesktopTransport` (2026-12-15): when the peer's end comes with the last bytes,
  `TCPByteStream.read` keeps it and the next `read` returns `nil`. Network.framework answers a
  receive after that end with ENODATA, which surfaced as `.other` (the probe's "can't reach" when
  the read started after the close was already in). Changed: `TCPByteStream.swift`, and
  `TransportTests.swift` (`readReturnsNilAfterAnEndThatCameWithTheLastBytes`, and a
  `GreetingServer` that can close after its greeting); the app's `ScreenSharingProbeTests` test
  it too.
- `RemoteDesktopCore` and `AppleScreenSharing` (2026-12-21): `ClipboardSync.untilInputFlows()` (a no-op by
  default) returns once input is no longer held after the login or a display change; `ARDClipboard` polls
  the hold in steps of at most 50 ms. The app's typed paste waits for it, so its clipboard write cannot
  overtake a held ⌘V. Changed: `Capabilities.swift`, `AppleScreenSharingBackend.swift`, and
  `ScriptedMacTests.swift` (its test).
- `RemoteDesktopCore` (2026-12-21): `FrameMailbox.next()` in a cancelled task returns `nil` before it
  looks at a pending frame, and its cancellation wakes only its own wait. Before, a renderer's old
  frame task, cancelled while drawing, could take the next frame and drop it, or wake a newer consumer
  of the same mailbox with `nil`. The single-consumer precondition stays. Changed: `Frame.swift` and
  `FrameDeliveryTests.swift` (`aCancelledConsumerLeavesTheFrameAndTheWaitingConsumerAlone`).
- `RemoteDesktopInteraction` (2026-12-21): in trackpad style a tap's click waits out the double-tap
  interval (0.30 s). A touch in that interval that moves begins a drag with one press and the click
  is dropped; one that lifts sends the held click and its own (a double click). Before, tap then
  touch and move sent a click and a press about 0.1 s apart, which a Mac counts as a double click,
  and a title bar does not move its window on one. Changed: `GestureEngine.swift`, and
  `TrackpadInterpreterTests.swift` and `MacTrackpadTests.swift` (their tests).

## Updating

Copy the same folders from a newer Marionette commit, apply the changes above again, check that no
copied file has a GPL SPDX header (`grep -rl GPL --include='*.swift' --include='*.c' --include='*.h' ios/Vendor/Marionette` finds none), and update the
commits named here and the pins in `ios/Package.resolved`.
