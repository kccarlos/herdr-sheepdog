# Status (2026-11-23)

Current `MARKETING_VERSION` in `ios/project.yml` is **`0.2.12`** (latest
TestFlight tag `ios-v0.2.12`). Major features shipped since the 0.1.x notes
below include paired-device pinned TLS ([`0008-security.md`](../design/0008-security.md)), the iPhone
redesign and iPad sidebar/split/multi-window layout (`IPadRootView.swift`),
several paired computers (`ComputerFleet`), live terminal windows (`/term`,
SwiftTerm), Spaces and worktrees, read-only file browsing (`internal/files`),
AI consent flow (`AIConsentModel`), and `SheepdogKitMac` / `Sheepdog.app`
(`ios/Sources/SheepdogMac/`).

## Earlier 0.1.x milestones (historical)

### Agent window over /ws (in 0.1.5 (57))

The agent window streams its screen over the existing `/ws` connection
when the daemon lists the `screen` feature (daemon #151): one
subscription, a frame only when the window changed, unsubscribe on close,
resubscribe after a reconnect. It polls `GET /api/agents/{pane}/screen`
every 1.5 s as before with an older daemon or while the socket is down.
Kit tests: `AgentScreenStreamTests`; `AgentScreenUITests.testTheWindowStreamsOverTheSocket`
connects with the orb, opens a window, sees new output arrive and checks the
daemon logged the subscribe and the unsubscribe (passed on the iPhone 17
simulator against a `--herdr=mock` scratch daemon with daemon #151). In
TestFlight 0.1.5 (57).

## Polish batch B (PR #36, in 0.1.4 (48))

In TestFlight 0.1.4 (48): connection chip words
(Connecting on the first connect, Reconnecting after a drop, Offline, a
refused-pairing state, spinner while in flight; a quiet `/events` stream counts as open once
the daemon answers 200), one agent window for the strip and the Flock cards,
Health behind the chip and under Settings ▸ Diagnostics, empty and error
states as `ContentUnavailableView`, Reduce Motion on the orb, and a shallow
Settings menu with no Save or Cancel. Simulator only so far.

## Distribution

Current version in `ios/project.yml` is **`0.2.12`** (tag `ios-v0.2.12`,
check `git tag -l 'ios-v*'`). Earlier 0.1.x milestones: **0.1.5 (57)**
(`ios-v0.1.5`, agent window over `/ws`), **0.1.4 (48)** (`ios-v0.1.4`, UI
polish + Live Activity widget, App Intents and earbud remote), and **0.1.3
(35)** (Settings ▸ Languages).
Xcode Cloud only archives TestFlight builds on `ios-v*` tags ([`xcode-cloud.md`](../guides/xcode-cloud.md));
the tests run on GitHub Actions (`.github/workflows/ios.yml`, below).
The App Store Connect record is still **"Sheepdog for herdr"**; the store name is decided as **"Sheepdog: Voice for AI Agents"** and the CEO renames the record at submission ([app-store-review.md](../guides/app-store-review.md)). For setup,
workflows and troubleshooting, see [`xcode-cloud.md`](../guides/xcode-cloud.md).

## Verified on a real iPhone

The CEO checked these on 2026-10-01 and 2026-10-02 with TestFlight build
0.1.0 against a live daemon (Gemini Live, with the brain on Vertex AI):

- Voice interaction: talking to the dog and hearing it answer.
- Answering approvals by voice.
- A push notification on the lock screen, answered with **Approve**.

On 2026-10-22, with TestFlight 0.1.16: pairing on a real iPhone over
Tailscale, scanning the code with the in-app camera, then enrolling and
signing in over pinned TLS. The same path (code, pinned TLS, enroll,
ticket, `/ws`, revoke) runs in the simulator against the pair fixture
daemon (`PairingE2ETests`, `PairingLinkUITests`).

## Not verified on a device yet

- **The offline demo:** simulator only (`DemoUITests`, `DemoWorldTests`,
  `DemoDaemonTests`). Spoken questions (on-device speech recognition) are
  untested: the simulator has no usable input, so the demo there runs on
  the suggested questions and typing. To check on a phone: the voice reads
  the announcements, a spoken "what failed?" is answered, mute stops
  listening, and the voice does not hear itself.

- **Everything new in 0.1.1 (20)** has only run in the simulator and the
  unit and fixture-daemon tests: the `client-ready` / `bot-ready`
  handshake and the Protocol row against the user's own daemon (the
  handshake itself is checked by `LiveHandshakeTests` against a fixture
  daemon), the Models screen, the running-only flock and Markdown.
- **The agent window (#31, since 0.1.2 (29)):** a live terminal and key bar per agent from its Flock card, over the daemon's `/api/agents/{pane}/screen` and `.../input`.
- **Settings ▸ Languages (#33):** pick the languages you speak, most
  preferred first, from the daemon's catalog (`GET /api/settings`
  `language_options`; 简体中文 and 繁體中文 are separate); each change is
  `PUT /api/settings {"languages": [...]}` and both brains are told
  (daemon #142). In 0.1.3 (35); unit tests and a simulator build only so far, not tried on the phone.
- **Away from the screen (#37, shipped since 0.1.4 (48)):** the voice
  session's Live Activity on the lock screen and in the Dynamic Island
  (listening / speaking / muted / thinking / paused, agents waiting for
  an answer, Mute and End buttons), the earbud remote (play/pause toggles
  mute, next track is Stop, Now Playing shows the session), "Talk to
  Sheepdog" (Siri, Shortcuts, the Action Button, an iOS 18 Control Center
  control), `sheepdog://talk` and `sheepdog://agent/<pane id>`, and runs
  of daemon pushes and notices folded into one "N updates" row. Unit
  tests and simulator builds only. A headless simulator neither locks nor
  draws the Dynamic Island, and `simctl openurl` stops at the system's
  "Open in Sheepdog?" prompt, so the activity's views were checked in the
  in-app gallery (below), not on a real lock screen. Whether AirPods send
  play/pause to the app during a `.voiceChat` session is the main thing
  to try on the phone.
- **AirPods and audio route changes.** This includes AirPods going in or
  out mid-session and whether the needs-you chime reaches them.
- **AskUserQuestion with several questions** in one prompt.
- **Voice session refresh, unheard pushes, and spoken agent names** on a
  real phone (shipped in the daemon on 2026-10-03).

## Known rough edges

- The blocked state is **amber** here (asset catalog `Blocked`, plus the
  darker `BlockedText` for words). The daemon's `/debug` page uses red. On a
  phone a red dot reads as "broken", while a blocked agent is only waiting
  for you. This difference is deliberate.
- `SheepdogUITests` sometimes fails with "Timed out while evaluating UI
  query" while the app is reconnecting. A re-run passes.
- **iPad, turning to portrait.** With the keyboard up, any terminal (a
  project's or an agent's) loses the keyboard on the turn, and a tap in the
  field brings it back. A project's page keeps its unsent words. This
  happens in ios-v0.2.13 too (checked 2026-12-11 on the iPad Air simulator;
  main also on a real iPad), so it is not from the side-by-side project
  page.

## Running the tests

Moved to [guides/testing.md](../guides/testing.md#the-app-ios) on 2026-12-17.

## Screenshots

The screenshots of this page were removed from the tree on 2026-12-23 (they
showed the app before its redesign); git history has them.
