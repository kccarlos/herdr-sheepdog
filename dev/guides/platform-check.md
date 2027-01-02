# Platform check

Reader: anyone changing code. One rule: **for every change, check whether the other platforms need the same change, before you say it is done.** Most "missed" bugs were a change made in the daemon and one client while another client kept the old behaviour.

## The platforms

| # | Platform | Look in | Test |
|---|---|---|---|
| 1 | iPhone app | `ios/Sources/Sheepdog`, `ios/Sources/SheepdogKit` | `xcodebuild … test` ([testing](testing.md#the-app-ios)) |
| 2 | iPad app: the same `ios/` target, with its own layout (`IPadRootView.swift`, `IPadCapsulePlace.swift`) | same as 1; check iPad-only views | the iPad simulator in the same run |
| 3 | Web front end: `/voice`, `/debug`, `/projects`, setup page | `web/voice`, `web/debug`, `web/setup`, `web/factory`, `web/projects` | `make test-web` |
| 4 | herdr mod and layout | source: `mods/sheepdog/`; generated copies: `sheepdog-layout/mods/sheepdog/` and `gallery/factory/` | `make test-web`, `make test` |
| 5 | Mac menu-bar app | `ios/Sources/SheepdogMac` (shares `SheepdogKit` with the iPhone app) | the Mac scheme in `ios/` |
| 6 | Docs | `docs/` (users), `dev/reference/`, `changes/` | `go test ./internal/docscheck` |

Also check the **daemon API consumers**: when a change touches `/api/*` or the WebSocket messages ([ws-contract](../reference/ws-contract.md)), the iOS client (`DaemonClient.swift`, `DaemonModels.swift`, `WSMessage.swift`), the mod's `net/` client and the web pages all read them. Change them in the same release: there is no code for older versions, and a change an installed app would misread needs a higher `/ws` protocol number, so that the app says "update".

Notes:

- **The mod's source is `mods/sheepdog/`.** `sheepdog-layout/mods/sheepdog/` and `gallery/factory/` are generated copies (spec in `gallery.go`). Edit only the source, then run `make sync-layout`; `TestGalleryCopiesStayInSync` fails on a stale copy. `panel.go` embeds the source, and `scripts/plugin-fetch.sh` builds the daemon from the repository (`scripts/plugin-fetch_test.sh` shows the shipped files).
- **Tests next to the mod live in the source only** (`*.test.mjs`); the copies hold the shipped files.
- The Mac app has its own code only in `SheepdogMac`; anything in `SheepdogKit` or `Sheepdog` it shares is covered by the iPhone checks plus a Mac build.

## How to check

1. Pick the identifier your change is about (a config key, a JSON field, a message type, a label) and grep for it everywhere:

   ```sh
   rg -n "<identifier>" internal cmd ios web mods sheepdog-layout docs dev changes
   ```

2. For each platform with a hit, decide: same change, a deliberate difference, or not applicable. Say which in the PR description (one line each is enough).
3. Run the test of every platform you changed (table above). A platform you skipped on purpose gets a sentence saying why.
4. Add the `changes/` entry for a user-visible change and update the user page that names it.

## Worked example: change the default voice model

1. **Daemon:** the default in `internal/voice`, its config key in [docs/config.md](../../docs/config.md), and the provider list in `internal/web/voiceprovider.go`.
2. **Setup summary:** `internal/onboard/setupcore.go` and `internal/web/setup_voice.go` print the model; update the cases and their tests.
3. **iOS and iPadOS:** `SettingsModel.swift`, `VoiceProviders.swift` and `ModelsView.swift`. The app picks the model from what the daemon reports, so do not hard-code the new name; check the picker still lists every model the daemon offers.
4. **Web:** `web/voice`, `web/debug/voicepicker.js` and `web/setup` show or send the model name.
5. **Mod:** the Settings overlay (`mods/sheepdog/ui/settings.js`, `model/settings.js`); then `make sync-layout`.
6. **Docs:** the user page that names the model, and a `changes/` entry.

Run `make test`, `make test-web` and the iOS tests, then list the platforms you checked in the PR.
