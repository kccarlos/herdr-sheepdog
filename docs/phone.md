# iPhone and iPad app

**Talk to your agents, answer them and hear when they need you, from your pocket.**

Needs: an iPhone or iPad with iOS or iPadOS 26 or later, and a computer running
Sheepdog ([install it](quick-start.md)). Your models, keys and agents stay on
that computer; the app is its microphone, speaker and screen.

**On Android?** There is no Android app yet. Use Sheepdog
[in your phone's browser](browser.md#on-android).

## Install

[Join the TestFlight beta](https://testflight.apple.com/join/bjCaFYgK): install
TestFlight first, then open the link. The App Store name is "Sheepdog: Voice for
AI Agents". Or [build it yourself](../ios/README.md).

## Try it without a computer: the demo

Tap **Try the demo**: scripted agents, no computer, key or network.

## Pair

1. **Turn on phone access** on the computer. It is off by default. Use the Phone
   row of `sheepdog setup`, or **Turn on phone access** in the Mac panel. Over
   SSH, run `sheepdog pair`, choose a phone and answer `y`. Only paired devices
   get in, over an encrypted link ([what protects it](data.md#who-can-reach-sheepdog)).
2. **Show a code:** the Phone row, or `sheepdog pair`. The code works once, for 10
   minutes.
3. **Scan it.** Have the app? **Scan the pairing code** there. If not, point the
   phone's camera at the code and open the page: it gets you the app from TestFlight
   and then opens it with the same code, or you go on
   [in the browser](browser.md#open-it).
4. Allow notifications. To talk, also allow the microphone and tap the orb. The
   setup page says your phone is connected. Not yours? **Remove it**.

<p align="center">
  <img src="../assets/docs/pairing-iphone.webp" alt="The app asking whether to pair with a computer named Work Mac" width="240"><br><sub>The app asks before it pairs from a link.</sub>
</p>

To use it away from home, put [Tailscale](remote-access.md) on both, then scan a
new code.

## Every day

- **Ask:** "What's going on?" "Why did the build fail?" "Tell me when the auth
  agent is done."
- **Answer:** tap an option on the card or say it. An approval needs your own
  words or tap ([safety.md](safety.md)).
- **Watch:** **Agents**, then an agent's round button, for its live terminal,
  changes and files.
- **Start:** **+ ▸ New agent** or **New factory project**.
- **Mac screen:** see [Show screen](show-screen.md).

| iPhone | iPad |
|---|---|
| ![The list of agents on an iPhone, with the one that needs you first and its question](../assets/docs/agents-iphone.webp) | ![The same agents on an iPad, with a sidebar beside them](../assets/docs/agents-ipad.webp) |

Agents, in the offline demo.

Every screen and button: [App screens](app-screens.md). On a wide iPad you get
[a sidebar, two agents side by side and shortcuts](app-screens.md#ipad).

## Talk to an agent directly

An agent with a voice of its own can take a **voice call**: you talk to it, not
about it. Today that is Antigravity (`agy`).

1. Open the agent and tap **Talk to it** in the empty message field, or tap the
   wave beside it in **Agents**.
2. The first time, read what changes and tap **Agree**. Your microphone then goes
   to Google through your own Antigravity account ([privacy](privacy.md#voice-calls)).
   Agents that run already cannot take calls: start a new one.
3. Sheepdog puts you through. A short sound says that the agent is on.

**Who am I talking to?** Sheepdog is round and orange. An agent in a call is a
square with its first letter, on brown. A green ring means it listens, blue rings
that it speaks, grey that it can't hear you.

- **Back to Sheepdog** ends the call. Until then Sheepdog is on hold and hears nothing.
- **Use the rest of the app:** swipe the call down. It goes on as a row with **Mute**
  and **Back**. A wide iPad on its side shows it in a column beside the page.
- **The agent asks for an approval:** tap an answer, or say it to the agent. What
  you say there goes to its own program, and Sheepdog does not check it.
- **Another agent or a project asks:** a yellow line says who. While you have its question open, the
  agent in the call can't hear you, so a "yes" said aloud reaches nobody. Tap the answer.
- **Paused, with Resume:** a phone call or another app took the sound. Tap **Resume**
  when that is over.
- **With the screen locked:** the Lock Screen and the Dynamic Island show the call, with
  **Mute** and **Back**.

It works for agents on the computer you are connected to. Switch it off in **⋯ ▸
Settings ▸ Voice ▸ Voice calls**; that also ends a call.

## Notifications

When an agent needs you, your computer notifies the phone, even with the app
closed. It does the same when an agent fails: it stopped on an error, hit its usage
limit or exited while it was busy. To hear of every finish too, open **⋯ ▸ Settings ▸
Notifications** and choose **Also when an agent finishes**. It also tells you when a [plan is handed over](commands.md#hand-over-a-plan);
tap that notification and the plan opens, also on a computer you are not talking to. A
[project](app-screens.md#projects) notifies you when it needs you or is ready, and the tap opens it.
**Approve** and **Decline** work from the notification, with your passcode. To silence a
project, [mute its space](app-screens.md#notifications).

Notifications can also [wait while you sit at the computer](app-screens.md#notifications): under
**When I'm at the computer** choose **Wait a little, or until I leave**. The number on the app's
icon is how many agents need you.

A [banner on the Lock Screen](app-screens.md#live-activity) also shows who is
waiting while the app is closed. The first time, tap **Always Allow** on the
banner, so that it can update and go away.

<p align="center">
  <img src="../assets/docs/notifications-iphone.webp" alt="The notification settings: the computer sends through the shared relay, and a switch for the Lock Screen" width="240">
</p>

`push.mode` in [config.md](config.md#push) picks how they are sent:

- **Shared relay (default):** nothing to set up. The content is end-to-end
  encrypted ([what the relay sees](privacy.md#phone-notifications)).
- **Your own Apple key**, or [your own relay](../relay/README.md): for an app you
  build yourself ([how](app-screens.md#notifications)).
- **`off`:** nothing arrives while the app is closed.

`sheepdog doctor`'s `push` line shows whether it works.

## How the app finds your computer

The code holds the computer's addresses and the app uses the first that answers
with its certificate. No address to type, no password.
[Connection details](app-screens.md#connection-and-addresses).

## Several computers

Run `sheepdog pair` on each and tap **⋯ ▸ Settings ▸ Add a computer**. The voice
talks to one at a time, the one you picked
([more](app-screens.md#computers)).

## Agents on other machines

Agents on machines added to herdr-core show too
([limits](app-screens.md#agents-on-added-machines)).

## AI services and your consent

Before your first voice session the app asks: your voice and words go to your
computer, and on to the AI services you set up there. Take it back in
**Settings ▸ Privacy** ([privacy.md](privacy.md#ai-services)).

If the computer has no voice set up, the app does not ask for the microphone:
you answer questions by tapping. The keyboard button for typing to Sheepdog
stays only if an orchestrator model is set up to answer. To add a voice, open
the setup page or run `sheepdog setup` on the computer ([quick start](quick-start.md)).

## When something is wrong

A blank page in Safari with the Tailscale code, and the rest: see
[troubleshooting](troubleshooting.md#iphone-and-ipad-app). Right after it
happens, tap the flag button (**Mark this moment**).
