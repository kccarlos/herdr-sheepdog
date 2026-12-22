# iPhone app

**Talk to your agents, answer them and hear when they need you, from your pocket.**

Needs: an iPhone with iOS 26 or later (an iPad with iPadOS 26 works too; see
[ipad.md](ipad.md)), and a computer running Sheepdog ([install it](quick-start.md)) with phone access on.

The app is the microphone, the speaker and the screen. Sheepdog on your
computer does the work: it holds the models, your keys and the connection to
your agents. The app talks to your computer, to Apple for notifications, and,
if you use [Show screen](show-screen.md), straight to your Mac's Screen Sharing.

Every screen and button is described in [App screens](app-screens.md). This
page covers setting the app up and the things you do every day.

## Install

- **TestFlight:** [join the beta](https://testflight.apple.com/join/bjCaFYgK).
  Install the TestFlight app first, then open the link. The App Store name is
  "Sheepdog: Voice for AI Agents"; the home-screen label is "Sheepdog".
- **Build it yourself:** the source is in [`ios/`](../ios/README.md) in this
  repository, with the steps (XcodeGen, Xcode, your own Apple team).

## Try it without a computer: the demo

Tap **Try the demo** on the first screen. Scripted agents run on the phone: one
finishes, one fails, one asks for an approval you can answer. The voice reads
the news aloud with on-device speech, and you can tap a suggested question,
type one, or ask it aloud. The demo starts with the microphone off and asks for
the microphone and speech recognition when you first tap it. It needs no
computer, no key and no network. **Leave** returns to setup.

## Pair

1. **Turn on phone access on the computer first.** It is off by default, so no
   phone can reach Sheepdog until you turn it on. Use the Phone row
   of `sheepdog setup`, or **Turn on phone access** in the Mac panel. Over SSH,
   run `sheepdog pair` in your terminal: while phone access is off it asks
   whether to turn it on (Enter means no), restarts Sheepdog and shows the code.
2. **Show a pairing code.** Open the setup page (`sheepdog setup`), or run
   `sheepdog pair`, and choose **Sheepdog app**. No app? Use the phone's browser
   ([browser.md](browser.md#open-it)). Each code works once, for 10 minutes. Showing a new one
   replaces it.
3. **Scan it in the app:** **Scan the pairing code** on the first screen. Later,
   to scan again, open ⋯ ▸ Settings, your computer's row, **Scan a new code**.
   The app asks for the camera first.
4. The app checks the computer's key against the code, makes this phone's own
   key and shows **Paired with <computer>**. Every other paired device is told
   that a new one was added.
5. Allow the microphone and notifications. Tap the orb to connect.

On the same Wi-Fi this just works. To use the app away from home, put Tailscale
on the computer and the phone, then pair again ([remote-access.md](remote-access.md)).

### How the app finds your computer

The connection is encrypted, and the app checks the computer's certificate on
every connection. There is no address to type and no password.

The app tries the computer's addresses from the code one after another, a third
of a second apart, and uses the first that answers with this computer's
certificate. It remembers which one worked on Wi-Fi and which on cellular, so at
home it goes straight to the Wi-Fi address and away from home to the Tailscale
one. Leaving home or coming back needs nothing from you.

Settings, your computer's row, **Connection** shows the address in use, the
date you paired and the start of the certificate's fingerprint, with **Test
connection**, **Scan a new code** and **Remove** (the computer forgets this
phone too).

**Addresses** lists the computer's addresses from the code. The one in use says
why ("In use on Wi-Fi"); **Preferred** marks the one the app tries first. Tap
another address to prefer it: the app moves there if it answers, and stays where
it is if not. An address where something answered with another certificate says
"Answered with another key": the app sends nothing there. Swipe left to remove
an address that is neither preferred nor in use.

If you reach the computer through a router's port forward, tap **Add address**
and type the router's address and port (for example `100.101.1.1:7777`), or put
it in `web.advertise` on the computer
([remote-access.md](remote-access.md#through-a-router)). The app keeps an
address only after it answers with this computer's certificate. Use an IP
address, not a `.ts.net` name.

The certificate renews itself every year. The app learns the next one in
advance, so nothing changes for you. Only a phone that was not used for the
whole month before the renewal asks you to scan again. If the app says
**Please scan again** or **Not verified**, see
[troubleshooting.md](troubleshooting.md#iphone-and-ipad-app).

### Several computers

Each computer runs its own Sheepdog, with its own voice, orchestrator and
conversation. To add one, run `sheepdog pair` on it and tap ⋯ ▸ Settings ▸
**Add a computer**. Scanning a computer you already paired updates it instead
of adding it twice.

- The voice talks to one computer at a time, the one you picked last (at first,
  the one you paired first). The app never switches on its own. To switch, tap
  the capsule's name ▸ **Talk to**, or tap **Talk to Home Mac** on a question.
  The voice never talks about the other computers.
- The Agents page has one section per computer, in the order you paired them.
  Tap a computer's name to fold or unfold its agents. A waveform after the name
  marks the computer the voice talks to.
- A question from another computer floats under the current one's, labelled
  with that computer's name. Tapping an answer sends it to that computer.
- Notifications from another computer carry its name.
- Settings ▸ **Computers** lists them. A computer's page renames it on this
  phone, switches to it, and removes it.

### Agents on other machines

If a Mac runs herdr-core with machines added through `hc machine add`, agents on
those machines appear in the conversation, the Agents list and the agent window
like the Mac's own. Anything that uses a folder on the Mac (Spaces, **Open shell
here**, **Files**, **Changes** and **Attach**) is not available for them,
because their folders are on the other machine.

## Everyday use

### Ask what is going on

Tap the orb and talk. "What's going on?" names who needs you first, then who
finished. "Why did the build fail?" reads the agent's screen and, if that is
not enough, asks the agent itself. "Tell me when the auth agent is done", and
it tells you.

Tap the keyboard in the capsule to type instead. Tap the orb's stop badge to
stop the voice mid-sentence. To start a fresh conversation, tap the voice's
name ▸ **New conversation**, or say "start over" and confirm. More in
[App screens](app-screens.md#the-voice-capsule).

### Answer an agent

When an agent asks something, a card shows its question with one button per
option. Tap one, or say it. Sheepdog answers an approval only on your own words
or your tap in that turn ([safety.md](safety.md)).

You can also answer from a notification without opening the app (see
[Notifications](#notifications)). While a voice session runs, the Lock
Screen's Live Activity shows who is waiting; tap one to open its window.

### Watch an agent work

Tap **Agents**, then an agent's round button to open its window: its live
terminal, the keys to answer it and a box to send it a prompt. From its ⋯ menu,
**Changes** shows what it changed and **Files** lets you read its folder. See
[Agent window](app-screens.md#agent-window).

### Start an agent

Tap **+ ▸ New agent**, pick where (a space or a project folder) and which
coding agent, and optionally type its first prompt. Start waits until the agent
is ready, then opens its window. See [New agent](app-screens.md#new-agent).

### See your Mac's screen

On a Mac with Screen Sharing on, tap the screen button in its header on the
Agents page. See [show-screen.md](show-screen.md).

### Follow a factory project

On a computer with herdr-core, the app shows your [factory](factory.md)
projects beside your agents. Start one with **+ ▸ New factory project**, talk to
its coordinator in its terminal, and answer its questions on the card. See
[Factory projects](app-screens.md#factory-projects).

### Without looking at the phone

- **Earbuds:** play/pause on earbuds or AirPods mutes and unmutes the
  microphone; next track stops what is in flight.
- **Siri and Shortcuts:** "Talk to Sheepdog" starts a session. The Action
  Button can run it too.
- **Control Center and the Lock Screen:** a control opens the app to talk.
- **Live Activity:** while a voice session runs, the Lock Screen and the
  Dynamic Island show what the voice is doing and who is waiting
  ([Live Activity](app-screens.md#live-activity)).

## Notifications

When an agent needs you, your computer sends a time-sensitive notification
through Apple's push service, even if the app is closed. **Approve** and
**Decline** work from it (both need your passcode); tapping it opens that
agent. A factory question has no Approve or Decline on the notification: tap
it to open the card and pick an option, or say the option.

**Mute a space.** ⋯ ▸ **Spaces**, then swipe a space right (or long-press it, or
open it and tap **Mute notifications**) and choose **For 1 hour**, **Until
tomorrow morning** (08:00 on your phone's clock) or **Until I turn them back
on**. Sheepdog then sends no alert and says nothing about that space, but
nothing is hidden: its agents and their questions still show (a question in a
muted space is marked and answered by tap), and the voice still answers when you
ask. A muted space shows a crossed bell. A computer whose Sheepdog is too old
for this does not show the controls.

Apple delivers a notification only when it is sent with the push key of the
team that publishes the app, so there are three ways to set this up
(`push.mode` in [config.md](config.md#push)):

1. **The shared relay (the default, nothing to set up).** Your computer sends
   each notification through Sheepdog's push relay, which holds the App Store
   app's key. The content is end-to-end encrypted: your computer gives the
   phone its own key when the phone registers, and encrypts every notification
   with it. The relay sees your phone's push token, when a notification is
   sent, its size and its kind (approval, blocked, done), never the agent, the
   text or the options ([privacy.md](privacy.md#phone-notifications)).
2. **Your own key, with an app you build yourself.** Build the app under your
   own Apple team, create an APNs key and put it in `[push.apns]`. Your
   computer then talks to Apple directly, with no relay. With all four
   `[push.apns]` values set and `push.mode` unset, this is what it uses.
3. **Your own relay.** Deploy `relay/` to your own Cloudflare account with your
   own Apple key and point `push.relay.url` at it
   ([relay/README.md](../relay/README.md)). This keeps a self-built app's key
   off your computer, or serves several computers from one key.

`sheepdog doctor`'s `push` line shows the mode and whether the relay answers.
`push.mode = "off"` turns notifications off. Without them the app still works
while it is open and connected, with the Live Activity and the earbud remote,
but nothing arrives while it is closed.

## AI services and your consent

The first time you start a real voice session or send a typed line, the app asks
once: your voice and words go to your own computer, and from there to the AI
voice and answer services you set up on it (for example Google Gemini, DeepSeek
or OpenAI). The app's developer never sees your voice, text, photos or screens;
the push relay only forwards notifications to Apple and cannot read them. Tap
**Agree** to go on, or **Learn more** for the
[privacy policy](privacy.md#ai-services). The demo never asks.

To take it back, open Settings, **Privacy**, and turn off **Send to AI
services**. A running voice session ends, and the app starts no voice session
and sends no typed line until you agree again (turn the switch on, or tap
**Turn it back on** on the screen the app shows). Your agents keep working.

## When something is wrong

See [troubleshooting.md](troubleshooting.md#iphone-and-ipad-app). To report a
problem from the app, tap the flag button (**Mark this moment**) at the top
right right after it happens.
