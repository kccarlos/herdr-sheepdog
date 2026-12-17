# README and docs images

How every image and video under `assets/readme/` is made. Split out of
[development.md](development.md) on 2026-12-17; the launch video's own runbook is
[scripts/readme-media/launch/README.md](../../scripts/readme-media/launch/README.md).

Nothing in `assets/readme/` is edited by hand; each file has a script, run locally (never in CI):

| File | Script | What it needs |
| --- | --- | --- |
| `setup.gif` (the setup page, first run) | `scripts/readme-media/setup.sh` | Go, ffmpeg, a Chromium. It runs a private daemon with no keys on port 18001; a fake key is "checked" by the tool and the QR is not a real pairing code. |
| `app/*.png` (iPhone and iPad screenshots in the README and [iphone-app.md](../../docs/app-screens.md#screenshots)) | `ios/scripts/readme-shots.sh` | Xcode, xcodegen, and the iPhone 18 Pro and iPad Air 11-inch (M4) simulators (`SHOTS_PHONE`, `SHOTS_IPAD`; `SHOTS_SET=factory` for the factory shots alone). It reuses the screenshot hooks of `LaunchReviewScreenshotsUITests`, `RedesignShotsUITests`, `FilesDemoUITests`, `ChangesDemoUITests` and `IPadFactoryUITests`, in the offline demo and `StubDaemon` factory scenes, status bar 9:41. |
| `factory/*.png` (`/factory` screenshots in the README and [factory.md](../../docs/factory.md)) | `scripts/readme-media/factory-shots.sh` | Go, python3, and a Chromium (`BROWSER`). Runs a private `--herdr=mock` daemon on port 17820 against fixture projects in `/tmp/sheepdog-demo` (`scripts/readme-media/factory/`), driven by `factory-shots.go`; no keys or real CLIs. |
| the other GIFs and videos | the other scripts in `scripts/readme-media/` | see each script's header |

Look at every image before you commit it: demo names only, no real host, address, key or name. Keep a PNG under 400 KB and a GIF under 3 MB.
