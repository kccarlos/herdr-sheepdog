# Mac details

**Every control in the herdr-app panel and Sheepdog.app.**

How to set them up is in [mac.md](mac.md). `sheepdog setup` with herdr-app
installed installs the panel, switches herdr-app to the Sheepdog layout and ends
in the panel.

## The panel in herdr-app

The Sheepdog block in herdr-app's sidebar contains:

- **The conversation**, newest first. It has what you and the voice said, what
  your agents did and the questions waiting for you. Drawing the last row loads
  older messages.
- **A box to type to Sheepdog.** Enter sends (or queues a follow-up while a turn
  is running); Shift+Enter adds a line. Failed or queued sends stay above the
  box with **Retry**, **Edit** and **Remove**, and unsent drafts plus active or
  queued sends survive panel reloads. The reply is text and becomes part of the
  conversation on the phone too. When the panel has focus, Enter focuses the
  box, `?` opens the keyboard shortcuts sheet, and Esc leaves the panel (or
  returns to it from the box).
- **Questions with one button per answer.** Tap an option to answer the agent,
  or press 1-9 when the panel has focus. Suggested replies take 1-9 as well.
  A factory question has no option buttons: where Sheepdog.app is installed its
  card has **Answer…**, which opens the question in Sheepdog.app (an older
  Sheepdog.app gets "Get the latest Sheepdog.app (brew upgrade --cask kccarlos/tap/sheepdog-app) to answer here"); elsewhere it says
  where to answer ([factory.md](factory.md#when-it-needs-you)). While the
  coordinator's terminal runs, the start card also offers it: say start there
  (**Show the coordinator**).
  Long questions (or questions in a short window) shrink to an **Answer** bar
  that opens the options (click it, or press `a` when the panel has focus).
- **Voice controls:** **Talk**, **Mute**, **Stop** and **Hold to talk**. The
  buttons control whichever device holds the voice, including your phone.
- **Settings** for models (the voice provider in use also lists its voice
  models; a new one first says one test sentence), languages, reply style,
  [**Keep awake**](config.md#keep-the-computer-awake), **Devices** (rename,
  remove, **Let phones connect**), **Voice use** (GPT-Live minutes and about
  what they cost), **Keys and checks** (what `sheepdog doctor` says to fix; **Add or change a key** and **Run the
  checks in a tab** open the terminal, so no key is typed in the panel) and
  **Updates** (the phone's **Update** button). **Let phones
  connect** asks first. A change Sheepdog refuses keeps the old value and says why. **Pair a phone** shows a QR code and link. **New conversation**
  clears Sheepdog's working memory after you confirm (or say *"new
  conversation"* or *"start over"* and confirm within 20 seconds with *"yes,
  start over"* or *"confirm reset"*).
- **Agent details** when you tap an agent's name, and cards the orchestrator
  shows. A card can bring its agent forward in herdr-app.
- **Factory**, the panel's second tab: your [factory](factory.md) projects, each
  with its state and one line (a question for you first, then a coordinator
  stuck at a prompt, then a problem, then the task counts). Pressing a project
  shows its coordinator's terminal and its board: the goal, **Stop** (after you
  confirm), **Resume**, which starts it again with the same goal, **New goal**
  and the tasks by stage. **Graph** (two tasks or more; herdr-app 0.1.21 or later, which can draw its lines) opens the task graph as on
  the phone: Not done, Working or All, **Fit**, and a task's worker on a click. Pressing a task opens its page, as on the phone:
  its stage, steps, last decision and when, brief and log, with **Show the worker** while it has a terminal. **History** opens the
  project's log (newest first, **Show routine checks**, **Close**). A new factory question also puts a herdr-app notice up once, and
  herdr-app's Dock icon counts the open questions (herdr-app 0.1.16 or later).
  **Project settings** opens the project's settings and models as on the
  phone. A change is proposed, not saved: Sheepdog asks "Save …?" as a question,
  and the row keeps its old value, with the new one shown as proposed, until you
  answer it: **Answer…** opens it in Sheepdog.app, or answer on your phone or by
  voice, or at /factory in a paired browser; the row says so before you press **Change**. With no paired phone and no voice key, the row says to add one. **Run the factory
  checks** runs `sheepdog factory doctor` on the project's folder in a tab. The Stop and Start buttons run `sheepdog factory stop` and
  `sheepdog factory start` for you, the same as typing them in a terminal on
  this Mac; they are not the owner's proof a paired phone gives, and a
  question is still answered as above. The Factory tab is mouse only for now.
- **The Software factory mod** is the same board in a tab of its own, as wide as
  the window: add it from the herdr.dev gallery (source:
  [gallery/factory](https://github.com/kccarlos/herdr-sheepdog/tree/main/gallery/factory)),
  then open **Software factory** from the command palette. With it installed the
  panel's tab reads **Factory ↗** and opens that tab instead of drawing the board
  twice. Run `sheepdog setup` once after adding it: setup brings it to the
  daemon's version, and the daemon then keeps it up to date with the panel.

In a narrow sidebar the panel becomes a small rail with the Sheepdog logo, a
voice dot and a count of agents that need you. Click the rail to open the full
panel as a window.

## The menu-bar app

Sheepdog.app has no window and no Dock icon. Its menu-bar icon shows the voice
state and how many agents need you. From its menu you can:

- **Talk, mute and stop** the voice, and use the microphone and speaker on this
  Mac.
- **Use here** to move the voice from your phone or a browser to this Mac.
- **Hold Option+Space to talk.** A brief tap of Option+Space mutes or unmutes.
  You can choose Control+Space or Control+Option+Space instead.
- **Open the panel**, choose **Launch at login**, or quit the app. Launch at
  login is off until you turn it on.
- **Answer a factory question** from the panel's **Answer…**: Sheepdog.app
  shows the question with its options and **Not now** (Return and Escape are
  Not now too). If you removed this Mac from the Devices list, it asks "This
  Mac was removed. Pair it again?" and sends nothing unless you choose **Pair
  Again**.
- **Pair browser…** to get a one-time short code for a local browser (for
  example the `/factory` page). On first use, Sheepdog.app enrols itself with
  the local daemon over loopback — no phone access required — and appears as
  a **Mac** row in the Devices list on `sheepdog setup`'s `/setup` page, where
  you can rename or revoke it.
- **herdr: tui / core** to switch the daemon between running herdr-tui and
  herdr-core backends after confirming.
- **Update** when the menu says **Update available**. It does what
  `sheepdog update` does: the daemon installs the release the way sheepdog was
  installed, upgrades Sheepdog.app when Homebrew installed it, and restarts
  straight away. The menu shows the progress or the daemon's error; the app
  reopens itself when its own copy was replaced. When the daemon does not
  answer, the release page opens in your browser.
- Receive **notifications** (posted by the Mac itself, so phone push is not
  needed) when an agent asks a question, finishes or reports
  a voice problem. Click one to open the Sheepdog panel
  (the voice page with herdr-tui and no herdr-app).

The panel has no separate architecture requirement; use whatever herdr-app supports. You can use the panel without a browser: a browser is still useful for `sheepdog setup`, but it is not needed to talk once Sheepdog.app is installed.

After the Homebrew install, reopen Applications to find Sheepdog.app. If you
denied the microphone, the menu has **Open Microphone Settings…**.

## Welcome in the panel

Until there is a factory project, a voice key or a paired phone, the panel shows
Welcome. **Skip** goes back to the conversation for good; the rest stays in the
Factory tab, Settings and the ⋯ menu.

- **Build something** (also in the Factory tab: the empty list, or **New project**
  above the projects): it says first that a factory project needs a GitHub
  repository with CI ([what it needs](factory.md#what-you-need)).
  **Set up with an agent** opens a new space on this Mac with a coding agent
  the factory can use (Claude Code, Codex or Antigravity CLI, as the daemon
  finds them installed, a signed-in one first). It opens in the focused
  terminal's folder when that is a git repository (the agent asks whether to
  use it), else in a new empty folder in your home folder (`~/new-project`,
  then `~/new-project-2`, …; an empty one left by a stopped setup is used
  again), never the home folder itself: if no folder can be made, the card
  says so. If the agent asks whether you trust the folder, choose Yes. The
  agent gets one message: run `sheepdog factory --skill` (by its full path),
  that the project needs GitHub with CI, which folder, and ask what to build.
  While that space is open and no project has appeared, the panel's Factory
  tab says "Claude Code is setting it up" with **Show it** and what happens
  next. If the agent asked you to sign in first, send it the message the card
  shows (**Copy** copies it). If the daemon refuses a start
  (`sheepdog factory start` names the failed checks), the card shows that
  folder and the checks. If the space closes, the agent quits (for 3 seconds:
  starting it again clears it), or herdr-app does not open the space, the card
  says **Setup stopped** and what happened, with **Set
  up again** and **Not now**. With no agent installed the card lists the three
  with **How to install**, and notices one within about two minutes while it shows.
- **Talk to your agents:** **Add a key** runs `sheepdog setup --terminal` in a
  tab: it asks which voice
  to use and for its key, then restarts the daemon. The Setup needed banner does
  the same.
- **Use your iPhone:** **Show a code** opens the pairing code. With phone access
  off (the default), it first offers **Turn on phone access**, the setup page's
  step: Sheepdog restarts on your network and the code follows. To turn it off:
  the setup page (`sheepdog setup`), **Turn phone access off**.
- **Answer on this Mac**, on a Mac without Sheepdog.app: **Get Sheepdog.app**
  runs the Homebrew line in a tab.

## Other machines in the panel

Agents in terminals on a machine you added to herdr-core with `hc machine add`
show up like the ones on this Mac: in the panel, in
[the iPhone app](phone.md#agents-on-other-machines) and to the voice, with
their status, screen reads, prompts, answers and focus in herdr-app. Features
that read or open a folder on this Mac — file browsing, Changes, attachments,
Spaces, the phone shell and local investigations — are unavailable for remote
agents, because their folders live on the other machine.

## Move between Mac and phone

There is one voice at a time. Starting the voice on your phone takes it from
the Mac. The panel then says **Voice on iPhone** and offers **Use here**. Start
the voice on the Mac from **Use here** in the panel, **Use here** in the
menu-bar app, or **Talk**.

The conversation does not move between separate copies: both clients use the
same daemon. A line you type in the panel appears with the same reply on the
phone. You can keep typing and answering questions in the panel while the phone
holds the voice; **Mute**, **Stop** and **Hold to talk** are sent to the phone.

Read [the iPhone app guide](phone.md) for pairing, notifications and using
the phone away from your desk.

## A daemon on another port

The default is `http://127.0.0.1:7777`. The daemon's port is `web.port` in
[config.md](config.md).

For the panel, set `url` in the layout block's `props`, or the shared key
`sheepdog.url`, to the plain HTTP address, for example
`http://127.0.0.1:7801`. The panel's event stream does not support HTTPS.

For Sheepdog.app, quit it, then change its port:

```sh
defaults write com.github.kccarlos.herdr-sheepdog-mac sheepdogDaemonPort -int 7801
```

Open Sheepdog.app again. Its other address default is the
`sheepdogDaemonHost` key, which is `127.0.0.1` unless changed. The desktop
client is for a daemon on this Mac, so leave the host at loopback.

## What the Mac clients send

The panel and Sheepdog.app talk only to the sheepdog daemon on your Mac over
loopback. The panel never opens the microphone; Sheepdog.app sends microphone
audio to your daemon, which uses the same AI voice and orchestrator services
you configured for the phone. Mac notifications stay on the Mac.

See [what stays on your computer and what leaves it](privacy.md), including [the Mac client](privacy.md#the-mac-client).

## Adding and updating the panel

The panel puts Sheepdog's conversation in herdr-app's sidebar
([mac.md](mac.md)). Run `sheepdog setup` after herdr-app is installed. It
installs or updates the panel, offers the Sheepdog layout and switches herdr-app
to it, and can add a keyboard shortcut (`Cmd+Shift+S` on macOS, `Ctrl+Shift+S`
on Linux) that focuses the panel. It never replaces a shortcut you already have
unless you confirm.

The layout is herdr-app's usual window with the panel docked on the right.
Setup builds it from herdr-app's own window, so it keeps herdr-app's current
look. If you say no, or keep your own layout, choose **Sheepdog** in herdr-app's
command palette (herdr-app 0.1.18 or later) to open the panel as a window. The
panel is checked on herdr-app 0.1.21; 0.1.12 cannot load it.

When herdr-app is running and shows the panel, setup ends with "Done. The rest
is in the panel." and opens no browser. The panel's Welcome then helps you add
a voice key, pair a phone and start a factory project
([mac.md](mac.md#welcome)).

The panel comes with the `sheepdog` program. After an update, the
daemon swaps in the new panel and layout, and herdr-app reloads the panel
without a restart. It does this only for a panel that setup installed and that
you have not changed. Turn it off with `panel.auto_update = false`
([config.md](config.md#panel)). If you changed a panel file, or installed the
panel another way, Sheepdog leaves it alone: the panel then says "A newer panel
is available", with a button that runs `sheepdog setup`.

### Adding the panel without setup

The panel is listed on
[herdr.dev/mods](https://herdr.dev/mods/), and you can ask a coding agent to
add it:

```text
Read ~/.config/herdr-app/AGENTS.md, then add this mod: https://github.com/kccarlos/herdr-sheepdog
```

Or copy it by hand from a copy of this repository, then let setup build the
layout:

```sh
HERDR_APP_HOME="${HERDR_APP_HOME:-$HOME/.config/herdr-app}"
mkdir -p "$HERDR_APP_HOME/mods"
cp -R mods/sheepdog "$HERDR_APP_HOME/mods/"
herdr-app check "$HERDR_APP_HOME/mods/sheepdog"
sheepdog setup
```

If Sheepdog isn't installed on the computer yet, the panel says so. **Set up
with an agent** opens Claude Code, Codex or Antigravity CLI in a new space (press
**change** to pick another one you have) with the line from
[Ask your coding agent](install.md#ask-your-coding-agent). **Install Sheepdog**
runs the one-line installer in a new space instead. Without a coding agent it
offers to install Claude Code. Nothing is installed until you press a button.

A panel added these ways is not updated by the daemon until you run
`sheepdog setup`, which hands its updates, and the layout, to Sheepdog.
