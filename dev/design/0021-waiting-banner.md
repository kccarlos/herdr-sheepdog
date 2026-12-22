# 0021. The banner that appears when an agent waits

Design record · Proposed on 2026-12-22, not built · Code claims checked against main at f271f90c, Apple's rules against its [ActivityKit push page](https://developer.apple.com/documentation/activitykit/starting-and-updating-live-activities-with-activitykit-push-notifications), on 2026-12-22

With the app closed and no voice running, an agent that begins to wait puts Sheepdog's banner on the Lock Screen and in the Dynamic Island (and, by iOS itself, on the Watch and the CarPlay dashboard). Today the banner exists only while a voice session runs.

## 1. In short

1. **One banner, the one we have.** The daemon starts the same Live Activity (`VoiceSessionAttributes`, phase `away`) by push. When voice starts, the app takes that banner over.
2. **Off until the phone asks.** The app sends a push-to-start token. Without one, nothing changes.
3. **A question starts a banner at most once.** Swiped away, it does not come back for that question.
4. **The banner approves nothing.** A tap on a row opens the agent.

## 2. Three points for the owner to confirm

Built as the spec suggests; each is one place to change.

| Point | Built as | To change it |
|---|---|---|
| Sound | the start's alert has no sound; the notification rings | `startAlert` in `internal/push/activity_start.go` (the relay already lets `sound: "default"` through) |
| Several agents | the first starts the banner, the rest update it | the condition in `activityStartStep` |
| Words | "An agent is waiting for you", no name, no question | `startAlert` |

## 3. When the daemon starts a banner

Every 5 seconds, for each phone with a start token, it sends one start if **all** hold:

- an agent in a space that is not muted **began to wait after the last moment a banner was up** (or after the daemon started);
- the phone has no banner: none registered, and no start sent in the last 8 hours that the app has not answered;
- the phone has had no connection for 30 seconds, the wait banner updates already have.

A start that fails is not repeated for the same question. The notification goes out as today in every case.

## 4. The life of the one banner

| What happens | Who owns the banner | What the user sees |
|---|---|---|
| App closed, an agent waits | daemon | the banner, at most 35 seconds after the app was left, else within 5 seconds |
| iOS wakes the app to hand it the banner's own token | daemon, once the app has sent the token with `waiting_only: true` | no change; now it can be updated and ended |
| Another agent waits | daemon: update | a second row, no second banner |
| Answered on the computer, or anywhere | daemon: end, when nobody waits in a space that is not muted | the banner goes within 5 seconds |
| App opened | app: it keeps the banner and updates it itself | the same banner |
| App left again, still waiting | daemon | the same banner |
| Voice started | app: same activity; sends the token again without `waiting_only` | the banner turns into the voice banner |
| Voice ended | app: ends it, as today | gone; it does not return for the questions it showed |
| Swiped away | nobody | gone for those questions; a new question may start a new one |
| 8 hours | iOS ends it | a later question starts a new one |

**Why `waiting_only`.** Without it the daemon could not tell this banner from a voice banner whose phone lost its network for 30 seconds, and would end the banner of a running voice session.

**The app must claim, not clean up.** `VoiceLiveActivity.init` ends every activity the last run left, so it would close a pushed banner at once. New rule: keep the newest one whose content is phase `away` with someone waiting, end all others.

## 5. When something is missing

| Case | What happens |
|---|---|
| **The app never sends the banner's token** (iOS did not wake it, or the phone cannot reach the computer) | The daemon can neither change nor end the banner. After 30 minutes iOS marks it out of date. It starts no second one until the app connects, or 8 hours pass. **The largest risk: section 8, test 1** |
| Start token no longer valid | Apple answers `410`; the daemon drops it; the app sends the current one at each launch |
| Phone restarted | Whether iOS keeps the banner is not known. If it is gone, that is the same as swiped away. Before the first unlock the key is not readable: counts only |
| Daemon restarted | The tokens and "a start is under way" are on disk. What waited before the restart starts nothing |
| Old app | Sends no start token: as today |
| Old relay (before 1.2.0) | Answers `400`: no banner, notification as today |
| Old daemon | Answers `404` to the new route; the app ignores it. It also ignores `waiting_only` |
| Two computers paired | Only the **current** computer gets the start token, as only it updates the voice banner today. Switching deletes it on the old one. If that computer is off just then, two banners are possible until the app is next opened, which keeps one |
| iPhone and iPad | Each has its own token and its own banner |
| Live Activities off in iOS, or our setting off | The app deletes the start token |

## 6. What can ring twice

The notification rings, once per question, as today. A start carries the alert Apple requires, without a sound. Updates and ends carry no alert. So one sound per question is expected; that a silent alert neither rings nor vibrates is **not proved** (test 2).

## 7. What the relay and Apple can read

- **New in the clear:** that a banner starts, the fixed alert text, and the name `Sheepdog`. A name the user gave the voice is not sent, so a banner that voice takes over keeps saying "Sheepdog".
- **As today:** the push token, the time, and how many agents wait, work and are done.
- **Sealed:** agent names, questions and pane ids. The relay refuses a start with another type, another field or a long text, so a mistake in the daemon cannot turn it into an open text channel.
- `docs/privacy.md` changes with the app PR: until then nobody can switch this on.

## 8. Not provable without a real phone

1. The app is **swiped out of the app switcher**: does iOS still wake it and hand over the banner's token? Apple says it wakes the app on a start; it does not mention this case. If not, the banner cannot be ended from the computer. The way out would be a broadcast channel (iOS 18), which needs no token from the app but new work in the relay; we do not build it on a guess.
2. A start without a sound, next to the notification: one ring, no second vibration.
3. Woken on Tailscale or Wi-Fi with the screen locked, the app reaches the computer in the time iOS gives it.
4. What Apple answers to an update for a swiped banner. If not `410`, the daemon starts no new banner until the app is opened or 8 hours pass.
5. How often iOS lets an app be started by push; Apple gives no number.
6. The Watch, the CarPlay dashboard, and a restart with the banner up.

## 9. Pull requests

| PR | Holds | Lines | Alone on main |
|---|---|---|---|
| Relay | `/v1/activity` takes `start`, checked | 110 | nothing sends it. **Merging deploys the relay** (`.github/workflows/relay.yml`) |
| Daemon 1 | keeps start tokens, can send a start | 300 | nothing calls it |
| Daemon 2, after daemon 1 | the routes, when to start, when to end | 335 | no published app sends a token |
| App 1 | claims the banner, sends the token, setting, words for a banner without voice, privacy page | 350 | an old daemon answers `404`, an old relay `400` |
| App 2 | the small view for Watch and CarPlay | 150 | look only |

Relay, daemon and app can merge in any order; only daemon 2 needs daemon 1.

## 10. Left out on purpose

- **A pause before ending** in case the agent asks again: a new question starts a new banner.
- **Refreshing a banner that has not changed for 30 minutes:** it dims, as the voice banner does today.
- **Banners from several computers at once**, and telling the user which computer sent one.
- **An expiry date for start tokens:** the spec asks for one, but Apple's `410` and revoking the device already end them.
- **Remembering which relay is old:** one refused request per question costs nothing.
- **The alert in the phone's language:** the app has no translations yet.
