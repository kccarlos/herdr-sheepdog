# Show screen

**See and control your Mac's screen from your iPhone or iPad.**

Needs: the Sheepdog app 0.2.16 or later (Fill screen needs 0.2.20, Standard the
next app release) and a Mac running Sheepdog.

For what a terminal cannot show you: a macOS dialog, a browser sign-in, an app
that wants a click.

## What the Mac needs

- **Screen Sharing on:** System Settings, General, Sharing, Screen Sharing.
  Allow the Mac account you will sign in with.
- **A direct path:** the same Wi-Fi, or
  [Tailscale](remote-access.md#show-screen-away-from-home) on both.

The app picks the picture by itself
([details](app-screens.md#picture-modes)):

| | High Performance | Standard (fallback) |
|---|---|---|
| Needs | Apple silicon, macOS 14 or later, UDP 5900 to 5902 | TCP 5900 |
| Picture | Sharp, sized to your phone | Slower, softer, no Mac sound |
| At the Mac | | **people at the Mac can see what you do** |

A Linux computer has no Show screen.

## Open it

Tap the screen button in the Mac's header on the **Agents** page, or
**⋯ ▸ Show screen** in an agent's window.

## The first time

Enter the Mac account's name and password. **Remember** keeps the password only
on this device, behind Face ID or your passcode
([more](app-screens.md#signing-in)).

## In a session

Tap the badge to choose **Touch** or **Trackpad**, or **Fill screen**. **More**
has [shortcuts](app-screens.md#keys-on-the-mac),
[Mac sound](app-screens.md#mac-sound) (off each time you connect, plays only
while the voice is off, even with the silent switch on) and
[the clipboard](app-screens.md#clipboard) (**Paste to Mac** replaces the Mac's
clipboard; **Copy from Mac**). Leave the app for under 60 seconds and the session
carries on.

### Gestures

| Gesture | Does |
|---|---|
| Tap, double tap | Click, double click |
| Two-finger tap, or touch and hold | Right-click |
| Touch and hold, then move | Drag |
| Two fingers, move | Scroll |
| Pinch | Zoom your view |
| Two-finger double tap | Back to fit |

In Trackpad mode one finger moves the pointer. While zoomed in, the first tap of
a two-finger double tap has already right-clicked: press Esc.
[Every gesture](app-screens.md#touch-and-trackpad).

## When it does not connect

| The page says | Fix |
|---|---|
| Wrong password | Use the Mac account's own password, then **Try again**. |
| Screen Sharing is off | Turn it on (above). **Show me how** has the steps. |
| Can't reach the Mac | Same Wi-Fi, or Tailscale on both. Wake the Mac and allow Wake for network access; giving up can take 30 seconds. |
| The picture can't get through | **Try again** falls back to Standard. For High Performance, open UDP 5900 to 5902 in the Mac's firewall; over Tailscale the path must be direct, not relayed. |

Every other error page names its fix
([all of them](app-screens.md#other-connection-errors)). No Show screen button?
Wake the Mac and reopen its page ([why](app-screens.md#the-screen-button)).

## Privacy

Picture, sound, taps and keys go only between your phone and your Mac, never to
an AI service ([full policy](privacy.md#the-iphone-app)).
