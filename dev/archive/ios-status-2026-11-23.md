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
Settings menu with no Save or Cancel. Simulator only so far. Screenshots:
`docs/screenshots/polish-{light,dark,xxxl}-*.png` (the older `review-*` ones
are the "before" for chip, Flock, Health and Settings).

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

These come from the simulator (iPhone 17 Pro, iOS 27) against a fixture
daemon. The launch flags `-sheepdogFakeVoice`, `-sheepdogFakeProviders` and
the DEBUG-only `-sheepdogDemoMarkdown` stand in for things a fixture daemon
cannot produce.

| Light | Dark | What |
|---|---|---|
| ![](../../ios/docs/screenshots/review-light-first-run.png) | ![](../../ios/docs/screenshots/review-dark-first-run.png) | First run. Test connection sits right under the fields. |
| ![](../../ios/docs/screenshots/review-light-voicebar-disconnected.png) | ![](../../ios/docs/screenshots/review-dark-voicebar-disconnected.png) | Not connected: "Tap the orb to connect". |
| ![](../../ios/docs/screenshots/review-light-voicebar-live.png) | ![](../../ios/docs/screenshots/review-dark-voicebar-live.png) | The voice bar: mic, orb, status line, Type, End. |
| ![](../../ios/docs/screenshots/review-light-voicebar-muted.png) | ![](../../ios/docs/screenshots/review-dark-voicebar-muted.png) | Muted. The first time, the status line explains what Mute does. |
| ![](../../ios/docs/screenshots/review-light-conversation-approval.png) | ![](../../ios/docs/screenshots/review-dark-conversation-approval.png) | A long approval with nothing truncated. The question's other copies fold to a pointer. |
| ![](../../ios/docs/screenshots/review-light-flock.png) | ![](../../ios/docs/screenshots/review-dark-flock.png) | Flock: blocked agents first, with the amber badge. |
| ![](../../ios/docs/screenshots/review-light-flock-markdown.png) | ![](../../ios/docs/screenshots/review-dark-flock-markdown.png) | Markdown in a task and in a worker's message. |
| ![](../../ios/docs/screenshots/review-light-flock-not-running.png) | ![](../../ios/docs/screenshots/review-dark-flock-not-running.png) | "Not running (1)", opened. |
| ![](../../ios/docs/screenshots/review-light-health.png) | ![](../../ios/docs/screenshots/review-dark-health.png) | Health: voice and brain shown read-only, with "Change in Settings ›". |
| ![](../../ios/docs/screenshots/review-light-models.png) | ![](../../ios/docs/screenshots/review-dark-models.png) | Settings ▸ Models: voice and brain. |
| ![](../../ios/docs/screenshots/review-light-models-notifications.png) | ![](../../ios/docs/screenshots/review-dark-models-notifications.png) | Notifications: this phone, and the daemon's `GET /api/push/status`. |
| ![](../../ios/docs/screenshots/review-light-agent-screen.png) | ![](../../ios/docs/screenshots/review-dark-agent-screen.png) | Agent window: an agent's live terminal from its Flock card, wide lines scrolling sideways, with the key bar and prompt field. |
| ![](../../ios/docs/screenshots/review-light-agent-screen-confirm.png) | ![](../../ios/docs/screenshots/review-dark-agent-screen-confirm.png) | Ctrl-C asks before it is sent (Esc no longer does, so Esc Esc works). |
| ![](../../ios/docs/screenshots/review-light-agent-screen-sent.png) | ![](../../ios/docs/screenshots/review-dark-agent-screen-sent.png) | A prompt sent from the window, echoed on the (mock) screen. |

The Live Activity's lock-screen banner, drawn in the DEBUG gallery
(`-sheepdogLiveActivityGallery one`) on a stand-in lock screen: listening,
two agents waiting with their questions, the counts of agents working and
done, Mute and End. `-sheepdogDemoLiveActivity listening|speaking|muted`
starts a real activity with no session.

| Light | Dark |
|---|---|
| ![](../../ios/docs/screenshots/live-activity-light.png) | ![](../../ios/docs/screenshots/live-activity-dark.png) |

Batch B (`polish-*`, light and dark; `polish-xxxl-*` at the largest size):

| Light | Dark | What |
|---|---|---|
| ![](../../ios/docs/screenshots/polish-light-conversation-strip.png) | ![](../../ios/docs/screenshots/polish-dark-conversation-strip.png) | Chip, two panes, strip: tap a chip for the agent window. |
| ![](../../ios/docs/screenshots/polish-light-agent-window.png) | ![](../../ios/docs/screenshots/polish-dark-agent-window.png) | Agent window: state, kind, workspace and the open question in its header. |
| ![](../../ios/docs/screenshots/polish-light-chip-popover.png) | ![](../../ios/docs/screenshots/polish-dark-chip-popover.png) | The chip's popover, with Health. |
| ![](../../ios/docs/screenshots/polish-light-health.png) | ![](../../ios/docs/screenshots/polish-dark-health.png) | Health, pushed from the popover. |
| ![](../../ios/docs/screenshots/polish-light-settings-menu.png) | ![](../../ios/docs/screenshots/polish-dark-settings-menu.png) | Settings as a shallow menu. |
| ![](../../ios/docs/screenshots/polish-light-flock-empty.png) | ![](../../ios/docs/screenshots/polish-dark-flock-empty.png) | No agents: one action. |
| ![](../../ios/docs/screenshots/polish-light-flock-unreachable.png) | ![](../../ios/docs/screenshots/polish-dark-flock-unreachable.png) | Daemon unreachable: Offline chip, one action. |

At the largest accessibility text size (AX5):

| | | | |
|---|---|---|---|
| ![](../../ios/docs/screenshots/review-xxxl-voicebar-live.png) | ![](../../ios/docs/screenshots/review-xxxl-conversation-approval.png) | ![](../../ios/docs/screenshots/review-xxxl-flock.png) | ![](../../ios/docs/screenshots/review-xxxl-flock-markdown.png) |
