# README and docs images

How every image and video under `assets/readme/` is made. Split out of
[development.md](development.md) on 2026-12-17; the launch video's own runbook is
[scripts/readme-media/launch/README.md](../../scripts/readme-media/launch/README.md).
The film's master (`launch.mp4`, `launch-vertical.mp4`) and `launch-poster.png` are not kept in the repo: the old ones are in git history at `2dd120055`, and `launch/make.sh` writes new ones to `assets/readme/`, where git ignores them.

Nothing in `assets/readme/` is edited by hand; each file has a script, run locally (never in CI):

| File | Script | What it needs |
| --- | --- | --- |
| `setup.gif` (the setup page, first run; **not committed**, no page uses it) | `scripts/readme-media/setup.sh` | Go, ffmpeg, a Chromium. It runs a private daemon with no keys on port 18001; a fake key is "checked" by the tool and the QR is not a real pairing code. It stays because the `browser` job of `ios/scripts/grok-test.sh` runs it as a check of `/setup`. |
| `app/*.png` (the four iPhone screenshots in the README) | `ios/scripts/readme-shots.sh` | Xcode, xcodegen, and the iPhone 18 Pro and iPad Air 11-inch (M4) simulators (`SHOTS_PHONE`, `SHOTS_IPAD`). It also writes shots that no page uses any more: commit only the four the README shows. |
| the other GIFs and videos | the other scripts in `scripts/readme-media/` | see each script's header |

Look at every image before you commit it: demo names only, no real host, address, key or name. Keep a PNG under 400 KB and a GIF under 3 MB.

The first start of Chrome on a Mac takes minutes, so the browser scripts start it once first (`warm_browser` in `scripts/readme-media/lib.sh`).

## The user docs' pictures

`assets/docs/<feature>-<web|web-phone|iphone|ipad>.webp` are screenshots of the current app, in the dark theme, under about 120 KB. `setup-web.webp` and `assistants-setup-web.webp` come from `scripts/readme-media/setup.sh docs`. `pairing-web-phone.webp` comes from `scripts/readme-media/scan.sh docs`, which also checks pairing with a fake camera on both decoder paths. No script in the tree makes the others: take the web ones from a private `--herdr=mock` daemon in a headless browser, and the iPhone and iPad ones from the offline demo or a `StubDaemon` scene on a simulator. When a screen changes, retake its picture under the same name. The names in them are invented; no real host, address, code or account may show. (`scripts/readme-media/factory-shots.sh` still writes its own set to `assets/readme/factory`, which no page uses and is not committed; it stays because the `browser` job of `ios/scripts/grok-test.sh` runs it as a check of `/factory`.)
