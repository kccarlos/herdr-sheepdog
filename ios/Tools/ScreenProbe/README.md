# screen-probe

A command-line probe that connects to a Mac's built-in Screen Sharing with the vendored
[Marionette packages](../../Vendor/Marionette/README.md) (Apache-2.0), prints what the two sides
negotiated, and disconnects. It shows what the Mac offers (High Performance or not, and why), the
mode the session got, the picture codec, the display size and whether sound is available.

```sh
cd ios/Tools/ScreenProbe
swift build -c release
.build/release/screen-probe --user NAME [--codec automatic|hevc|h264] [--virtual WxH] HOST[:PORT]
```

- The password is read from standard input (without echo at a terminal), never from the arguments.
- The host and any IPv4 address are replaced with `<host>` and `<ip>` in what it prints.
- It first tries the best mode; when High Performance is unavailable it prints the reason and
  connects again in Standard.
- Run it from a local shell, such as Terminal. Started over ssh it failed with
  `localNetworkDenied` on one Mac, most likely macOS's Local Network privacy; at a local shell
  macOS may ask once for that permission.
- `swift test` runs its unit tests, which use the simulated back end and need no Mac.
