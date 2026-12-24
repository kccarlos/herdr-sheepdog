# Sheepdog on your Mac (herdr-app)

**Talk to your agents from herdr-app and the menu bar.**

<p align="center">
  <img src="../assets/readme/herdr-app-panel.webp" alt="herdr-app with an agent asking a question and the Sheepdog panel beside it, showing the same question and the voice controls" width="760">
</p>

The panel shows the conversation in herdr-app's sidebar. Sheepdog.app, in the
menu bar, gives it the microphone, speaker, notifications and a shortcut.

## Requirements

- macOS 14 Sonoma or newer.
- The sheepdog daemon on the same Mac, at its default loopback address.
- For the panel: herdr-app on herdr-core. With herdr-tui and no herdr-app there
  is no panel: Sheepdog.app's menu says **Open voice page**, and a click on a
  notification opens it.
- For Sheepdog.app: Apple silicon.

## Set it up

1. Install [herdr-app](install.md#first-herdr), then Sheepdog
   ([quick start](quick-start.md#2-install-sheepdog)). Run `sheepdog setup`: it
   installs the panel and ends in it.
2. No key is needed to answer your agents: an agent's question shows in the panel
   with a button for each answer. If you see **Welcome** first, press **Skip**.
3. For a voice, press **Add a key** (on Welcome, or in the panel's Settings),
   choose **Free trial** or a choice for daily use, and paste the key (skip this
   if setup already has one).
4. Run `brew install --cask kccarlos/tap/sheepdog-app` and open the app. Hold
   Option+Space and talk.

## Welcome

Until you have a factory project, a voice key or a paired phone, the panel
offers **Build something** (a [factory](factory.md) project), **Add a key**,
**Show a code** for your iPhone and, if missing, **Get Sheepdog.app**. **Skip**
goes back to the conversation.

## Sheepdog.app

It has no window or Dock icon. Its menu has Talk, mute and stop, **Use here**,
**Pair browser…**, **Launch at login** and **Update**. To clear the
conversation, say *"new conversation"* or *"start over"* and confirm.

## Agents on other machines

Agents on a machine added with `hc machine add` appear too, named after it
("Claude on studio"). Files, Changes,
attachments, Spaces, the phone shell and investigations do not work for them.

## If it does not work

| You see | Fix |
|---|---|
| **Sheepdog isn't installed on this computer** | Press **Set up with an agent** or **Install Sheepdog** ([how](mac-details.md#adding-the-panel-without-setup)). Already installed? Press **Start Sheepdog**. |
| **Sheepdog is not reachable** | Run `sheepdog start`; if that fails, `sheepdog doctor`. |
| **Voice on iPhone** | Choose **Use here**. |
| Sheepdog.app is not installed | Run the Homebrew line above; the panel notices within 30 seconds. |
| **Open panel** says it isn't installed | [Install the panel](install.md#the-herdr-app-panel). |
| **Microphone off** | System Settings, Privacy & Security, Microphone: turn on Sheepdog. |
| No notifications | System Settings, Notifications, Sheepdog: allow them. |
| Wrong port | [Set the same port in both](mac-details.md#a-daemon-on-another-port). |

## More

- [Every control in the panel and the app](mac-details.md)
- [The iPhone app](phone.md)
- [What stays on your computer](privacy.md#the-mac-client)
