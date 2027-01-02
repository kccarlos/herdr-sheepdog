# Phone notifications (APNs)

Reference · Current · Daemon, relay and app code claims checked 2026-12-23; APNs and iOS behaviour and the deployed relay not re-tried

The daemon sends a system notification to the iOS companion app when an
agent needs the user, stops on an error or finishes, even when the app is
closed. This is the contract between the daemon, the push relay and the app; the code is
`internal/push` (sender, device registry, relay client, end-to-end
sealing), the hooks are `notify.go` and `finishes.go` in `internal/supervisor`, the HTTP routes
are `internal/web/push.go`, and the relay is `relay/` (a Cloudflare
Worker, [`../../relay/README.md`](../../relay/README.md)).

## Architecture

APNs accepts a notification only when it is signed with an auth key of
the Apple team that signed the app. The App Store build's key cannot be
handed to every user, so there are two delivery paths, picked by
`push.mode`:

```
relay (default):  daemon --(sealed payload + relay token)--> relay --(JWT, placeholder alert + e2e)--> APNs --> phone (extension decrypts)
apns:             daemon --(JWT, full payload)--------------------------------------------------------> APNs --> phone
```

- **`relay`**: the daemon holds no Apple key. It encrypts the notification
  with the phone's content key ("End-to-end encryption" below) and posts
  the ciphertext to the relay's `POST /v1/send` with the phone's relay
  token. The relay opens the relay token (AES-GCM under its own secret;
  it stores nothing), signs an ES256 provider token with the App Store
  team's key, and sends APNs a placeholder alert ("Sheepdog" / "New
  update", `mutable-content: 1`) carrying `e2e: {c, n}`. The app's
  Notification Service Extension decrypts `e2e` and replaces the alert
  with the real title, body and `sheepdog` dictionary. The relay sees the
  device token, the timing, the size and the kind, never the content.
- **`apns`**: the direct path, for a self-built app with your own key in
  `[push.apns]`; the payload goes to APNs in the clear ("Payload" below).
- **`off`**: nothing is sent; devices can still register.

With `push.mode` unset, a fully configured `[push.apns]` means `apns` (an
existing self-built setup keeps working), otherwise `relay` at
`push.relay.url` (default: the shared relay, the `DefaultRelayURL`
constant in `internal/config`).

The shared relay has a second address, `SharedRelayFallbackURL`, for networks that block
the first. When the default address cannot be reached, or something that is not the relay
answers there (a filter's block page), the daemon makes that request at the second one and
stays with it for an hour. A relay's own answer, also an error, never does this, and neither
does your own `push.relay.url`. A notification or Live Activity push that may have arrived
(no answer after it went out, or a proxy's 5xx) is not sent again at the other address, so
none shows twice; the next one goes there. `sheepdog doctor` names the address that answers.

## Configuration

`[push]` and `[push.apns]` in the config file, or the `SHEEPDOG_PUSH_*`
and `SHEEPDOG_APNS_*` environment variables (see
[`docs/config.md`](../../docs/config.md)):

```toml
[push]
mode = "relay"            # or "apns", "off"; unset: apns when [push.apns] is complete

[push.relay]
# url = "https://relay.example.com"   # only for your own relay; unset: https://push.sheepdog.top
```

For `push.mode = "apns"`:

```toml
[push.apns]
key_path = "~/.config/sheepdog/apns/AuthKey_XXXXXXXXXX.p8"
key_id = "XXXXXXXXXX"
team_id = "GV776BZVA8"
topic = "com.github.kccarlos.herdr-sheepdog-ios"
```

All four are needed for the direct path. With any one missing, or the key file unreadable or
not a P-256 PKCS#8 key, sending is disabled: `push.disabled` is logged at
startup with the reason, `GET /api/push/status` reports it, and devices
can still register. An APNs auth key is team-wide, so one key serves
every app of the team; a key from another team is refused by APNs with
`403 InvalidProviderToken`.

## Device registration (HTTP)

The same auth as every other `/api` route (a paired device's session
ticket, [`ws-contract.md`](ws-contract.md) "Auth").

| Route | Body | Answer |
|---|---|---|
| `POST /api/push/register` | `{"token":"<hex device token>","relay_token":"<optional>","environment":"production"\|"sandbox","device":"<optional name>","finishes":true?,"silent":true?,"when":"always"\|"away"?}` | `200 {"ok":true,"content_key":"<base64, 32 bytes>","encryption":"aes-256-gcm"}`. Idempotent: the same token again updates its environment, name, relay token and `finishes` and answers the **same** content key. The registration belongs to the paired device whose ticket sent it: a device has one registration (a new token replaces its old one), and revoking the device drops it. A new device's pairing pushes every other registered device (kind `device_paired`: "New device paired to <computer>. Not you? Open the computer's setup page to revoke."). `finishes`: this phone also gets the [plain finishes](#plain-finishes); left out, as by an older app, it is no. `when: "away"`: alerts [wait](#waiting-at-the-computer) while the user is at this computer; anything else, and nothing, is `always`. `silent`: the app knows the silent push of [an answered question](#a-question-that-was-answered). `token` may be left out when `relay_token` is given (then `environment` is optional). `400` for a token that is not hex (64+ hex digits), a relay token that is not base64url, or an unknown environment; `503` when the daemon has no push service. |
| `DELETE /api/push/register` | `{"token":"..."}` or `{"relay_token":"..."}` | `200 {"ok":true}`, also for an unknown token. |
| `POST /api/push/activity` | `{"token":"<hex activity push token>","environment":"production"\|"sandbox","waiting_only":true?}` | `200 {"ok":true}`. With `waiting_only` (a banner the daemon started and no voice took over) the daemon ends it when nobody waits. The voice session's Live Activity push token, for the paired device whose ticket sent it (one per device; a new one replaces it; revoking the device ends the banner with one push, best effort, and drops it). Kept in `push_activities.json` under the data directory (mode 0600) so a restart keeps updating the banner, at most 8 hours. `400` from loopback (no paired device) or for a bad token or environment. See "Live Activity updates". |
| `DELETE /api/push/activity` | — | `200 {"ok":true}`: the activity ended. |
| `POST /api/push/activity-start` | `{"token":"<hex push-to-start token>","environment":"production"\|"sandbox"}` | `200 {"ok":true}`. Lets the daemon start the banner while the app is closed ("Starting the banner" below). One per paired device, in `push_activity_starts.json` (mode 0600) until APNs says it is gone (`410`), the device is revoked or the app deletes it. `400` as above. |
| `DELETE /api/push/activity-start` | — | `200 {"ok":true}`: do not start banners on this device. |
| `GET /api/push/status` | — | `{"enabled":bool,"reason":"<why not, when disabled>","devices":N,"mode":"relay"\|"apns"\|"off","finish_choice":true,"away_choice":true,"presence":"known"\|"unknown"}`. `away_choice`: this daemon knows `when`. `presence`: whether this computer can tell if the user is there; `unknown` also after an answer it could not read, and then no alert waits. `finish_choice`: this daemon knows `finishes`; the app shows the choice only then. |

The app need not talk to the relay itself: in relay mode the daemon
trades a registered device token for a relay token (`POST /v1/register`
on the relay, with the app's bundle id: `[push.apns] topic`, else the App
Store build's) before the first notification, and keeps it. An app may
instead send a `relay_token` it got from the relay; the daemon uses it as
is. A relay token the relay refuses with `401` (another relay, or a
rotated relay secret) is renewed once from the device token; one without
a device token behind it is dropped.

## End-to-end encryption

Each registered phone has a **content key**: 32 random bytes the daemon
generates at the phone's first registration and answers (base64) in
every `POST /api/push/register` response, over the same authenticated
connection as the rest of `/api` (it is as private as the device's key). The
app keeps it where its Notification Service Extension can read it (the
shared app-group keychain), with a copy in a file of the App Group's
container for the Live Activity, whose extension could not read the keychain
([app-architecture.md](app-architecture.md#notifications-and-the-live-activity)): same
protection (readable after the first unlock), not in backups, gone with
the key. It lives in `push_devices.json` (mode 600)
with the device and goes when the device is unregistered or dropped. A
device registered before content keys existed gets one at its next
notification, and the app learns it at its next registration (every
launch).

For the relay path the daemon seals the same JSON object the direct path
sends as its body (`{"aps": …, "sheepdog": …}`, "Payload" below) with
AES-256-GCM under the content key, a fresh random 12-byte nonce and no
associated data. `POST /v1/send` carries
`payload.ciphertext` (standard base64 of the ciphertext with the 16-byte
tag appended) and `payload.nonce` (standard base64), and APNs delivers
them as `e2e.c` and `e2e.n`. In CryptoKit:
`AES.GCM.open(AES.GCM.SealedBox(nonce: n, ciphertext: c.dropLast(16), tag: c.suffix(16)), using: key)`.
The extension copies `aps.alert`, `aps.thread-id` and the `sheepdog`
dictionary from the plaintext into the notification it shows; if it
cannot decrypt, the placeholder stays. The sealed JSON is kept under
2400 bytes (the relay's 3500-character ciphertext cap keeps the APNs
payload under 4 KiB): a longer sentence is cut with an ellipsis.

In the clear, the relay gets `kind` (`approval`, `blocked`, `failed`,
`done`, `idle`, `device_paired`, `assistant_connected`, `plan`), because the category and interruption level an extension cannot
change follow from it (`approval` → `APPROVAL`, anything else → `AGENT`;
`approval` and `blocked` are `time-sensitive`, others `active`), and
`collapse_id` (the pending or event id: an opaque counter, or for a plan `plan:` and the plan's random id).

`SheepdogNotificationService` (`ios/Sources/SheepdogNotificationService/`)
decrypts the sealed payload before display; if decryption fails (for example
when no content key is stored yet), the placeholder alert stays and a tap
still opens the app.

TestFlight and App Store builds register `production`; Xcode debug builds
`sandbox` (the APNs environment the token was issued for). Tokens are
stored lowercased in `<data_dir>/push_devices.json` (mode 600).

## When a notification is sent

Once per worker event that needs the user or is owed to them, at the place the
supervisor decides an announcement's line (`codePath`, `applyResult`,
`dropLate` in `announce.go`, plus the block whose screen could not be
read):

- a **blocked** agent: an approval prompt (`kind: approval`, with the
  pending action's options) or a block with nothing answerable
  (`kind: blocked`);
- an agent that **stopped on an error** or hit its usage limit (`kind: failed`): the daemon's own
  sentence, which names the reason and, when the agent's transcript has it, when the limit resets
  (`TurnError.Sentence`). It goes out at once, whatever the orchestrator or the chattiness level
  says. With a question on its screen it is an `approval` with the same sentence;
- an agent that **exited while it was busy** (`kind: failed`, `notifyExit`). Not when the user ended
  it: a close or an interrupt through Sheepdog, Esc or Ctrl-C in the app's key bar, a turn that the
  transcript calls aborted, or a pane or space closed in herdr (`pane_closed`, `workspace_closed`).
  Not seen as the user's: Ctrl-C typed in a terminal when it ends the agent at once, and a terminal
  killed in herdr-core (`pane_exited`, as for a crash);
- the **finish of the user's own instruction** (`kind: done`), sent by voice or typed to the agent
  in the app, unless the orchestrator leaves it unsaid: then it is a plain finish;
- a **kept promise** the user asked for ("tell me when auth
  finishes"): `kind` is the promise's event (`done`, `idle`, …);
- a **new connection of an assistant** on the web (`kind: assistant_connected`, no ids, from
  `internal/app/assistant.go`): once for each connection, in the daemon's own words;
- a **new plan** that waits for Start or Decline (`kind: plan`, also from `assistant.go`): once for
  each plan, not again when the same plan is sent again while it waits. It says only who sent it and
  the folder's name ("claude.ai sent a plan for notes-app. Nothing runs until you press Start."),
  never the plan's title, text or "done when" lines. `NeedsYou: false`, so it is `active`, and a
  muted space does not stop it. In the iPhone and iPad app a tap on it opens that plan
  (`sheepdog.plan_id` on the computer `sheepdog.computer`);
- a **factory ask** (`fask-<ask_id>`, from `internal/supervisor/factory.go`
  for every open gated factory ask, including gates and overrides): always
  sent as `kind: blocked` (`NeedsYou: true`, `aps.category: "AGENT"`,
  `aps.interruption-level: "time-sensitive"`, `pending_id: "fask-<ask_id>"`)
  with **no quick-reply `options`** (O32 / AQ2 in
  [`factory/design.md`](factory/design.md#71-asks)), so lock-screen
  Approve / Decline is never offered and tapping opens the card to pick a
  stored option;
- a **factory override result** (the single summary line emitted for an
  answered-Yes override card, [`factory/design.md`](factory/design.md) §4.3b): sent as
  `kind: done` (`NeedsYou: false`, `aps.category: "AGENT"`,
  `aps.interruption-level: "active"`, no card).

Starts, status chatter and silent context are never
sent. The notification goes out whether or not a voice client is
attached and regardless of the chattiness level (a block is spoken at
every level anyway); the app suppresses the banner itself while it is in
the foreground and shows or says the same. Only a push with a `pane_id` can be
suppressed: no screen shows the others, such as `device_paired`. When the orchestrator's line about a question is skipped as stale
(the prompt was answered meanwhile) or the orchestrator decides to say nothing,
nothing is sent either: the phone hears exactly what the voice would.

### Plain finishes

A finish that nobody is owed goes only to the phones that asked for it (`finishes` in their
registration), as `kind: done` and `active`. The app asks under **Settings ▸ Notifications**, once
for all its computers. The text is the orchestrator's line when it wrote one, heard or not, else
"<agent> finished."; no model is asked for it. `internal/supervisor/finishes.go` holds it back:

- It waits 10 seconds, and is dropped when the agent works again, asks something or is gone.
- While something the agent started still runs, it waits for that
  ([What still runs](ws-contract.md#what-still-runs)), and then the 10 seconds: Claude Code starts a turn
  when it hears of the end, and that turn's finish is the one that is sent. It waits 15 minutes at
  most, counted from the end of the turn that the user or the agent's own work began, not from such a
  turn. Once a finish was told while something ran, the turns that only tell how it ended send
  nothing, unless one asked the user something. One that waited is not sent when the user saw the answer or put the agent away meanwhile.
  It waits in memory: a daemon that restarts, for an update too, forgets it, and the list still shows
  the agent.
- An alert about a finish ends with what runs as it goes out: "auth finished. 1 command still runs."
- Finishes that follow within 10 seconds of each other become one, "3 agents finished.", after
  at most 30 seconds. Its `pane_id` is the last agent's, which a tap opens.
- None for an agent that lived under 20 seconds, and no second one of an agent within a minute,
  also after a finish that was sent as a promise or the user's own instruction.
- It makes no `push.notice`: the web app has no such choice.

### Waiting at the computer

A phone registered with `when: "away"` (**Settings ▸ Notifications ▸ When I'm at the computer**)
gets its alerts later while the user sits at this computer. `internal/push/hold.go` holds them in
memory; the other phones, the page, the voice and `push.notice` are not touched.

- **Here** is: this computer's screen is unlocked and was used in the last 3 minutes
  (`internal/presence`). Away, unknown, an error, no screen and an answer that takes over 2 seconds
  are all the same: the alert goes at once.
- A question, a failure and a plan wait 2 minutes at most, a finish 15, from the end of its turn:
  the wait for what still runs counts too. Everything goes as soon as
  the user locks the screen or leaves; that is looked at every 5 seconds.
- Before it goes a question must still be open (only an answer drops it, not Later or a mute), and a
  finish must not have been seen, nor its agent work again, other than in the turn that only tells how
  something it left running ended. When the agent's question changed
  meanwhile, the alert is about the new one.
- `device_paired` and `assistant_connected` never wait.
- The start of the [banner](#starting-the-banner) waits in the same way; a banner that is up goes on.
- `push_devices.json` keeps the ids of the questions that a phone still has to hear of (`owed`).
  After a restart the open ones wait or go. At shutdown a failure that waits is sent; a finish is
  dropped.

Presence is asked only while an alert waits for a phone that chose this, and only "here", "away" or
"unknown" leaves the package; nothing of it is logged. macOS: `ioreg` (the idle time of
`IOHIDSystem`, and `IOConsoleLocked` and the console user's session in `Root`). Linux: `loginctl`, only for a
session of type `x11` or `wayland` on a seat. Its `IdleHint` follows the desktop's own idle time,
not our 3 minutes, and a desktop that never set it since the login (`IdleSinceHint=0`) is unknown.

A **muted space** ([Attention](ws-contract.md#attention)) sends nothing
for its agents' blocks, finishes, errors and exits: the mute is checked in code where the
announcement is decided, so the phone hears what the voice would, and the
voice is silent about that space too. A kept promise and the finish of the
user's own instruction are exceptions: they still speak and still push. The
question card stays in `/api/state`.

Dedupe: the sender remembers the last 512 event ids (or pending ids when
no event id was minted) and sends each once, so a late orchestrator line about
an event already notified is not sent again.

## Payload

```json
{
  "aps": {
    "alert": {"title": "auth", "body": "auth asks to run git push. Yes or no?"},
    "sound": "default",
    "thread-id": "w5:p1",
    "interruption-level": "time-sensitive",
    "category": "APPROVAL"
  },
  "sheepdog": {
    "kind": "approval",
    "pane_id": "w5:p1",
    "agent": "auth",
    "pending_id": "ap-tm9bu0-1",
    "event_id": "evt-12",
    "needs_you": 2,
    "at": 1798000000000,
    "options": [{"index": 1, "label": "Yes, proceed"}, {"index": 2, "label": "No"}],
    "computer": "q9V2xk3m7RtLwB8nYc1d0A"
  }
}
```

- `aps.alert.title` is the agent's alias, or `Sheepdog` when it has none;
  `aps.alert.body` is the same spoken sentence the voice says.
- `aps.thread-id` is the pane id, so the app groups an agent's alerts.
- `aps.category` is `APPROVAL` when there is a pending worker answer-prompt
  action with quick-reply options (the app can answer it with
  `POST /api/pending/answer {"id": pending_id, "option": index}`),
  otherwise `AGENT`. Factory asks (`fask-<ask_id>`) always use `AGENT` with
  no quick-reply options (O32 / AQ2).
- `aps.interruption-level` is `time-sensitive` for needs-you events
  (blocked, approval, factory ask) and `active` for a failure, a finish, a kept promise, a
  factory override result or a plan. On the direct path `device_paired` and
  `assistant_connected` are `time-sensitive` too (the relay sends them as
  `active`). Time-sensitive
  alerts need the app's
  `com.apple.developer.usernotifications.time-sensitive` entitlement;
  without it iOS delivers them as `active`.
- `sheepdog.plan_id` is present only for `kind: plan` (its `event_id` is `plan:` and the same id).
- `sheepdog.project` is present only for `kind: project`: a tap opens that project. `pane_id` is its
  lead's, which an app that does not know projects opens (`internal/projects/testdata/push.json`).
- `sheepdog.pending_id` is present for worker approvals and factory asks
  (`fask-<ask_id>`); `sheepdog.options` is present only for worker approvals
  (omitted on factory asks per O32 / AQ2); `sheepdog.event_id` when the
  supervisor minted one (with the orchestrator on), and for a plan.
- `sheepdog.needs_you` is how many things stand under Needs you on this computer as the alert goes
  out (`NeedsYou` in `internal/web/needs_you.go`, the app's own count), and `sheepdog.at` when that
  was, in milliseconds. Every alert has them. The app adds up its computers for
  [the number on its icon](#the-number-on-the-icon); an older one ignores both.
- On the direct path `aps` also has `mutable-content: 1`, so that the extension can set that number.
- `sheepdog.computer` is this daemon's id (`tls/daemon_id`), so an app
  paired with several computers knows which one an alert is from, answers
  it there, and adds the computer's name to the title.

Headers: `apns-push-type: alert`, `apns-topic: <topic>`,
`apns-priority: 10` for every alert (a kept promise was asked for, so it is not left to power batching),
`apns-collapse-id` = the pending id, else the event id (a later alert
about the same prompt replaces the earlier one).

## The number on the icon

The icon shows what stands under **Needs you** on all computers of the phone, and nothing for zero.
The extension sets it from each alert, the app from what it sees while it is open. Each computer has
one small file `{count, at}` in the folder `NeedsYou` of the App Group (`NeedsYouStore`): computer ids,
numbers and times, no name and no word, readable after the first unlock. An entry with an older `at`
never replaces a newer one; one over 24 hours old, or of a computer that is not paired any more,
counts zero.

## A question that was answered

**Off.** `silentPushes` (`internal/push/settled.go`) and `SilentPush.isOn` (`SheepdogPush`) are
false until a real iPhone has shown that a silent push wakes the app in the background, and how
late. Until then the app takes an answered question off when it runs, and the number changes with the
next alert. Switch both on together; the relay must be 1.3.0 by then.

With it on, a phone that registered `silent: true` and got an alert about a question is told when the
question is settled, and for no other reason (not when only the number changed). What is
settled within 2 seconds goes together, at most one push in 20 seconds goes to a phone, and the last one
always goes. One that fails is sent three times at most. `push_devices.json` keeps the ids (`got`), so
a restart forgets none.

```json
{"kind": "settled", "pending_ids": ["ap-tm9bu0-1"], "needs_you": 2, "at": 1798000000000, "computer": "q9V2xk3m7RtLwB8nYc1d0A"}
```

- **Relay path:** sealed like an alert, `POST /v1/background` ([relay/README.md](../../relay/README.md)).
  A relay before 1.3.0 answers `404`: no silent push for 24 hours, logged once; alerts go on.
- **Direct path:** the same object as `sheepdog` beside `aps: {"content-available": 1}`.
- Both: `apns-push-type: background`, `apns-priority: 5`, no alert, no sound.
- The app removes the alerts with these ids, sets the number, and remembers the ids for a day: an
  alert that comes after its silent push says "Already answered.", without sound and buttons.

**To try it on an iPhone:** turn both switches on in a build of each, and let the daemon reach relay
1.3.0 or Apple directly. `go run ./cmd/sheepdog dev push-settled --number 7` sends one silent push to every
registered phone and prints when; the number on the icon changes to 7 when the app was woken.

## Delivery and errors

Relay path: `200` is `push.sent`; `410` (APNs said `Unregistered`,
`BadDeviceToken` or `DeviceTokenNotForTopic`) removes the device; `401`
renews the relay token as above; anything else (`502` with APNs' status
and reason, `429` from the relay's per-device rate limit) is
`push.failed {status, reason}` and keeps the device.

Direct path: the provider token is an ES256 JWT (`kid` = key id, `iss` = team id,
`iat`), signed with `crypto/ecdsa` and reused for 50 minutes; a
`403 ExpiredProviderToken` mints a fresh one and retries once. Each
device is sent to its own environment's host (`api.push.apple.com` or
`api.sandbox.push.apple.com`) over HTTP/2. A `410 Unregistered` or
`400 BadDeviceToken` removes the device.

Events (source `push`): `push.notice {id, kind, title, text, pending_id, needs_you}` with the
`pane_id`, once per notification (not for a plain finish), also with no phone and with sending off (the
web app shows it, [ws-contract.md](ws-contract.md#browser-notifications)); `push.enabled {mode, …}` / `push.disabled {mode, reason}` at
startup, `push.registered`, `push.unregistered {reason}`, `push.sent`,
`push.failed {status, reason}`, `push.forget_failed`, `push.settled.sent {settled}`,
`push.settled.failed {status, reason}`,
`push.activity.registered`, `push.activity.start_registered`,
`push.activity.sent {event, priority, waiting}` and
`push.activity.failed {status, reason}`. A log line carries only the token's last
six characters (`token_tail`), never the whole token, and never anything
from the key file.

## Live Activity updates

The iPhone app shows the voice session as a Live Activity on the lock
screen: the voice's phase, up to three agents waiting for an answer with
their questions, and how many agents are working and done. While the app
runs it updates the banner itself. It requests the activity with a push
token and sends it to `POST /api/push/activity`, so the daemon can keep
the banner current once the app is away (suspended with the screen
locked, or closed).

- **When.** Every 5 seconds the daemon looks at each registered activity.
  While its device holds a connection (`/ws`, `/term`, `/events`), the app
  is in charge and the daemon only notes what the banner shows. After 30
  seconds without one, each change of the banner's content is pushed:
  phase `away` ("Not listening"), the waiting rows and the counts. A new
  waiting agent and an answered one go at priority 10, so at most one every 5
  seconds; anything else goes at 5 (iOS rate-limits priority 10 per activity;
  priority 5 is not counted, but an iPhone still showed the old count 8 minutes
  later). In a [muted space](ws-contract.md#attention) both go at 5;
  the rows and the counts are the same. Each update moves
  the stale date 30 minutes on. An activity older than 8 hours (iOS ends
  it) is forgotten, and so is one APNs reports gone (`410`).
- **Privacy.** The content state's `rows` (agent names, questions, pane
  ids) are sealed like a notification: `sealed {c, n}`, AES-256-GCM under
  the phone's content key, with `rows: []` in the clear. The relay and
  Apple see the phase and the three counts only. The widget opens the rows
  with its copy of the key (above); without a key (the phone never
  registered for notifications) the daemon sends the counts alone.
- **Relay path:** the activity token is traded for a relay token with
  `/v1/register` like a device token, then `POST /v1/activity` with
  `{relay_token, event, content_state, timestamp, stale_date, priority}`
  ([relay/README.md](../../relay/README.md)). A relay older than 1.1.0
  answers `404` and the banner simply stops updating while the app is
  away.
- **Direct path:** `apns-push-type: liveactivity`, topic
  `<topic>.push-type.liveactivity`, body `{"aps": {timestamp, event,
  content-state, stale-date}}`.

### Starting the banner

A device whose app sent a push-to-start token gets the banner without a voice
session: when an agent in a space that is not muted begins to wait, the device
has no banner and has been away for 30 seconds, the daemon sends one `start`.
The app (0.2.25 on) sends it; **Show on the Lock Screen
when an agent waits** in its notification settings turns it off. The design is
`dev/design/0021-waiting-banner.md`.

- **Once for each question.** Whatever waits while a banner is up, or was up
  before the daemon started, never starts another. Until the app sends the new
  banner's own token or connects, no second start goes out for 30 minutes, when
  that banner is out of date.
- **`waiting_only: true`** in the content state, in the clear, says that no
  voice session stands behind the banner, so the phone shows no Mute and End.
  Relays pass the content state on unchecked, so an old one is no obstacle.
- **Long waits.** A `waiting_only` banner that has not changed is sent again
  every 25 minutes at priority 5, so it never dims while it is right, and is
  ended five minutes before the 8 hours are up. An end that fails is tried
  again once a minute.
- **One more try.** An update or end that got no answer, or `500`, `503` or `504`, is
  sent once more at once (not `502`: the relay answers it for Apple's refusals). It says the whole state and carries its time, so a second
  copy changes nothing. A start is never sent twice.
- **In the clear:** the counts, the name `Sheepdog` and the alert "An agent is
  waiting for you", which has no sound. Agents and questions are sealed as
  above.
- **Relay path:** `event: "start"` needs relay 1.2.0. An older one answers
  `400`: no banner, and the notification still comes.

The content state is the app's `LiveActivityContent`
(`ios/Sources/SheepdogKit/LiveActivityContent.swift`); `ActivityState` in
`internal/push/activity.go` mirrors it.
