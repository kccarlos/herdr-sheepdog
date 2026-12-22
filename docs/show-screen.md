# Show screen

**See and control your Mac's screen from your iPhone or iPad.**

Needs: the Sheepdog app 0.2.16 or later (Fill screen needs 0.2.20, Standard the
next app release); a Mac that runs Sheepdog with Screen Sharing turned on;
and a connection from the phone straight to the Mac, at home on the same Wi-Fi
or over Tailscale. For the sharpest picture (High Performance): an Apple
silicon Mac with macOS 14 or later, and UDP 5900 to 5902 getting through.

Show screen is for what a terminal cannot show you: a macOS dialog, a browser
sign-in, an app that wants a click. It uses the Mac's own Screen Sharing, so
the Mac needs no Sheepdog update. The picture goes straight from the Mac to
your phone and never to an AI service ([Privacy](#privacy)).

## What the Mac needs

- **Screen Sharing is on:** System Settings, General, Sharing, Screen Sharing.
  Allow the Mac account you will sign in with.
- **High Performance** when it can: a sharp picture and a screen sized to
  your phone. It needs an Apple silicon Mac with macOS 14 or later, and a direct
  path from the phone to the Mac that lets UDP 5900 to 5902 through. Home
  Wi-Fi works. Over Tailscale it works when Tailscale connects directly, not
  through a relay ([remote-access.md](remote-access.md#show-screen-away-from-home)).
- **Standard** otherwise, by itself: when the Mac or the path can't do High
  Performance, the app shows the Mac's own screen instead, over the same
  connection as the sign-in, so it needs only TCP 5900. It is slower and softer,
  with no Mac sound. You see the Mac's own display (its main display only, when
  it has several) with black bands around it; zoom with two fingers. **In
  Standard, people at the Mac can see what you do, and you see whatever is on
  the Mac's display.** Once a visit is in Standard it stays there; leave and
  show the screen again to try High Performance. Behind a proxy set in iOS
  Settings, the screen comes in Standard through the proxy, still encrypted.
  Standard is tried on Apple silicon Macs with macOS 14 or later; on an Intel
  Mac or an older macOS it is untried.

A Linux computer has no Show screen.

## Open it

- On the Agents page, tap the screen button in the Mac's header.
- Or open Settings, then the Mac's page (with one computer, its row), and tap
  **Show screen**.
- In an agent's window, **⋯ ▸ Show screen** opens the screen of the Mac that
  agent runs on. **Done** brings you back to the agent.

The button appears once the app has found the Mac's Screen Sharing. The app
looks for it by itself when a computer's page opens and when a computer
connects over your local network: it checks port 5900 at the address it
reached the computer on, in the background and at most once a minute, and
reads only the version the Mac announces. A Mac reached only over Tailscale
is checked from its page. A Mac with Screen Sharing off shows no button and no
message. A Mac that is asleep or away keeps its button, so you can tap it and
see why it does not answer. The demo has no Show screen, and neither does an
agent on a machine added to herdr-core or an agent in its own iPad window.

## The first time

The first tap explains what the Mac needs. Then you enter the Mac account's name
and password, the ones you sign in to the Mac with.

- **Remember on this iPhone** (on an iPad, **Remember on this iPad**) is on by default. The password is saved only in
  this device's Keychain, never synced, and opened with Face ID or your
  passcode on every connection. The account name is shown only after Face ID
  too. **Forget password** on the computer's Screen sign-in page deletes it,
  and so does removing the computer from the app.
- With **Remember** off, or on a device with no passcode (Remember is then
  dimmed), the password stays in memory for one session and the app asks again
  next time.
- The password is saved once the Mac accepts it. If the Keychain cannot save it,
  the session's details say so, and the app asks for it next time.
- The password goes only to your Mac, encrypted, to sign in. The app requires
  Apple's secure sign-in, which also proves the Mac is the one you meant. A Mac
  that offers no such sign-in is refused, with no "connect anyway".

If someone else is signed in at the Mac, the app signs you in as yourself. It
does not ask to share their screen.

## In a session

The Mac's screen takes over the phone's screen. A toolbar over it has **Done**,
a badge that names the input (**Touch** or **Trackpad**, and **Standard** in
Standard mode), a keyboard button and
**More**. It hides after 4 seconds; tap the thin handle or swipe down to bring
it back. With VoiceOver on, it stays.

Tap the badge to switch between **Touch** and **Trackpad**, to turn **Fill
screen** on or off, or to show or hide the session details (High Performance or
Standard, the codec, the size and the encryption, and in Standard what it means; they also show for a few seconds when a
session starts). Each Mac starts in Touch with Fill screen off: the Mac's screen
keeps clear of the camera and the home indicator, with black bands around it.
With Fill screen on, the Mac's screen is resized to the whole screen (in High
Performance; Standard never resizes the Mac), under the camera too; the toolbar stays where you can reach it. The app remembers both
choices for each Mac, on this device only, and forgets them when you remove the
computer. After a switch, a short note says what the gestures do (VoiceOver
reads it instead).

In High Performance the Mac's screen is resized to the shape of your phone, so
text is readable without zooming; Standard shows the Mac's display as it is, and
Fill screen and rotating change only how it fits. On iPhone the session turns with the phone (portrait or either
landscape, not upside down; the rest of the app stays portrait, and leaving the
session returns to it). In High Performance, rotating the phone or changing the window size asks the
Mac for a new size once, after the window has stopped moving. The keyboard never
resizes the screen: the picture moves up so the text cursor stays visible.

### Gestures

| Gesture | Touch | Trackpad |
|---|---|---|
| Tap | Click where your finger is | Click at the pointer, a third of a second later (in case you touch again to drag) |
| Double tap | Double click | Double click |
| Touch and hold, lift | Right-click | Right-click at the pointer |
| Two-finger tap | Right-click | Right-click at the pointer |
| Touch and hold, then move | Drag | Drag |
| Tap, then touch again at once and move | Moves the pointer, no drag | Drag (the tap does not click) |
| Two fingers, move | Scroll, with momentum | Scroll at the pointer, with momentum |
| One finger, move | Pan when zoomed in, otherwise move the pointer to your finger | Move the pointer by how far your finger goes, further when you move fast; when zoomed in, the view follows the pointer |
| Pinch | Zoom the view around your fingers; the Mac does not see it | Zoom the view around the pointer; the Mac does not see it |
| Two-finger double tap | Back to fit (see below) | Back to fit |

In Touch mode taps land where your finger is, as on a touch screen. In Trackpad
mode the screen is a trackpad: the Mac's own cursor marks the pointer, and a
white ring shows around it while you move it and while the Mac hides its cursor
(when you type, for example); it fades out 1.5 seconds after you stop. With the
keyboard up the pointer stays above the Mac keys. While zoomed in, a two-finger
double tap goes back to fit, but the first tap has already right-clicked on the
Mac; press Esc or click to close the menu.

On an iPad, a mouse or the trackpad of a Magic Keyboard works as on a Mac, in
both modes: the Mac's pointer goes where you point, the buttons click and
right-click, two fingers or the wheel scroll, and a trackpad pinch zooms the
view. The iPad's own pointer hides over the Mac's picture and shows over the
edges and the toolbar.

### Keys

A row of Mac keys sits above the iPhone keyboard: Esc, Tab, the arrows, and
Control, Option, Shift and Command. A modifier key latches: tap once for the
next key only, again to lock it, again to release. **More** has shortcuts
(Mission Control, switching apps, Spotlight, a screenshot of a selection, copy,
paste) and the fn key: fn with the arrows gives Home, End, Page Up and Page
Down. A hardware keyboard types too.

If the Mac's screen is locked, type its password with the keyboard (the Mac's
lock screen has its password field ready). Keys go through the keyboard you
use, and a third-party keyboard with Full Access can see them, so type passwords
on the iPhone's own keyboard. The app can't always tell that the Mac is locked
(in High Performance it usually can't); when it can, a notice says so and the
keyboard switches to secure entry: iOS offers only its own keyboard, with no
dictation and no suggestions.

### Leaving the app

When you leave the app, the session pauses (one still connecting, once it
connects). Back within 60 seconds, it carries on. After that, or if the
connection dropped meanwhile, it reconnects once, behind Face ID. Changing the
iPhone's clock does not change how long you were away. If the network drops
during a session, the app retries once, quietly, without asking for Face ID
again.

### Mac sound

To hear the Mac, turn on **Mac sound** in **More**. Mac sound needs High
Performance; in Standard the item says so.
It is off each time you connect, and stays on when the app reconnects by itself after a short drop. It
plays only while the voice is off: when you tap the orb, Mac sound stops so the
voice can hear you, and it comes back by itself when you end the voice. It plays
even with the silent switch on, so mind where you turn it on, and it stops when
you leave the app. If you hear nothing, check the Mac's volume, and end any
call on this device: Mac sound cannot play during one.

### Clipboard

**More ▸ Clipboard, keys and shortcuts** has two rows for text.
**Paste to Mac** (the system Paste button) replaces the Mac's clipboard with the
text you copied on this device, then pastes it where the Mac's cursor is; iOS
asks no "Allow Paste" question. **Copy from Mac** copies the text on the Mac's
clipboard to this device only, not to your other devices: copy on the Mac first.
It is slow when the Mac's clipboard holds a large picture, and says so when the
Mac's clipboard has no text. Nothing moves between the two clipboards unless you
tap one of these rows, with one exception: the Mac types only plain English
letters as keys, so text you type beyond them (Chinese or Japanese from an input
method, accented letters, emoji) is pasted, which replaces the Mac's clipboard.
The word you are spelling stays on this device until you pick it. At the Mac's
lock screen, or while the Mac has secure typing on (a password field, or a
terminal's Secure Keyboard Entry), only plain letters go, and the app says when
it left something out.

## When it does not connect

Every failure is a page with the reason and the fix.

| The page says | Fix |
|---|---|
| Wrong password | Use the Mac account's own password, then **Try again**. |
| Screen Sharing is off | On the Mac: System Settings, General, Sharing, Screen Sharing. **Show me how** has the steps. |
| Can't reach the Mac | Put the phone and the Mac on the same Wi-Fi, or on Tailscale on both. A Mac that does not answer may be asleep: wake it, and allow Wake for network access in the Mac's settings. An address that does not answer at all can take up to 30 seconds to give up. |
| The picture can't get through | **Try again**: it switches to Standard by itself if it must. For High Performance, check the Mac's firewall for UDP 5900 to 5902; over Tailscale the path must be direct, not relayed. |
| Not a Mac's Screen Sharing | Show screen works for a Mac only. |
| The Mac turned the connection away | In the Mac's Screen Sharing options, allow the account you signed in with. |
| No safe sign-in offered, or the Mac might not be the one you meant | The app will not send your password to a Mac it cannot verify. Check you are on your own network. |
| Local Network is off | iOS Settings, Sheepdog, Local Network on. |
| Stopped halfway | Wake the Mac if its display is asleep, then try again; if it repeats, restart Screen Sharing on the Mac. |
| Ended on the Mac | The person at the Mac ended the session. **Connect again**. |

If the Show screen button is missing from a Mac, the app has not seen that Mac
answer yet: turn Screen Sharing on, wake the Mac, and reopen its page.

## Privacy

- The picture, the sound and your taps and keys go only between your phone and
  your Mac. They do not pass through Sheepdog's daemon or its push relay, and
  they never go to an AI service.
- The Mac password stays only in this device's Keychain, behind Face ID or your
  passcode, and is never synced. **Forget password**, or removing the
  computer, deletes it.
- Text moves between the clipboards only when you tap **Paste to Mac** or
  **Copy from Mac**, or type text beyond plain English letters, which is pasted.

The full policy is in [privacy.md](privacy.md#the-iphone-app).
