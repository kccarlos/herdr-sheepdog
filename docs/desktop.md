# Sheepdog on your Mac (herdr-app)

**The same conversation and voice, beside your agents.**

The herdr-app panel shows Sheepdog's conversation in the sidebar. Sheepdog.app
is a small menu-bar app that gives the panel the microphone, the speaker,
notifications and a global shortcut. The sheepdog daemon still does the work,
and the phone can use the same daemon.

## What you get

### The panel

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
  Sheepdog.app gets "Get the latest Sheepdog.app (brew upgrade --cask sheepdog-app) to answer here"); elsewhere it says
  where to answer ([factory.md](factory.md#when-it-needs-you)). While the
  coordinator's terminal runs, the start card also offers it: say start there
  (**Show the coordinator**).
  Long questions (or questions in a short window) shrink to an **Answer** bar
  that opens the options (click it, or press `a` when the panel has focus).
- **Voice controls:** **Talk**, **Mute**, **Stop** and **Hold to talk**. The
  buttons control whichever device holds the voice, including your phone.
- **Settings** for models, languages, reply style, **Devices** (rename,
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

### Sheepdog.app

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
- Receive **notifications** when an agent asks a question, finishes or reports
  a voice problem. Click one to open the Sheepdog panel.

## Requirements

- **herdr-app on herdr-core.** The desktop client does not use herdr-tui
  interface.
- **The sheepdog daemon on the same Mac as herdr-app**, at its default loopback
  address. The desktop client is not for a daemon on another computer.
- **macOS 14 Sonoma or newer.**
- **Apple silicon** for Sheepdog.app. The panel has no separate architecture
  requirement; use whatever herdr-app supports.

You can use the panel without a browser. A browser is still useful for
`sheepdog setup`, but it is not needed to talk once Sheepdog.app is installed.

## Install

### 1. Install sheepdog

Install the daemon with the one-liner from
[the quick start](quick-start.md#herdr-app-on-herdr-core)
or `brew install kccarlos/tap/sheepdog`, then run `sheepdog setup`.

### 2. Choose herdr-core if both backends are running

`sheepdog setup` uses the herdr that is running, or the only one installed,
without asking. It asks whether to use `herdr-core` or
[herdr-tui](https://github.com/herdrdev/herdr) only when both are running and
none is pinned yet, and restarts a running daemon when it pins one.
For non-interactive or manual configuration, see
[`herdr.backend`](../CONFIG.md#herdr).

### 3. Install the panel and layout

Run `sheepdog setup` after herdr-app is installed. It installs or updates the
panel, offers the Sheepdog layout and switches herdr-app to it, and optionally
adds a keyboard shortcut (`Cmd+Shift+S` on macOS, `Ctrl+Shift+S` on Linux) in
`~/.config/herdr-app/keys.json` that focuses the panel (or opens its window when
collapsed to the narrow rail) without overwriting an existing binding unless you
confirm. After a "no" to the shortcut, setup does not ask again until the panel is removed (`sheepdog uninstall`) and installed anew. The layout is herdr-app's usual window with the panel docked on the
right. Setup builds it on your computer from herdr-app's own window (`layouts/main.json`; when you
switch from herdr-app's main layout it has herdr-app copy it first, which keeps its theme and sizes), so
it has herdr-app's current look. If you say no, or keep your own layout, choose **Sheepdog** in herdr-app's
command palette (herdr-app 0.1.18 or newer) to open the panel as a window; when the
panel is docked on screen (not as the narrow rail) it takes the keyboard instead. The panel is
checked on herdr-app 0.1.21; 0.1.12 cannot load it (its `gpui-base` has no `ScrollHandle`).

When herdr-app is running and shows the panel, setup ends with "Done. The rest
is in the panel." and opens no browser; it prints the setup page's address for
start at login. If herdr-app is closed (setup says to open it) or did not switch,
over SSH, without herdr-app, or when you say no to the panel or the layout, it
ends on the setup page as before.

#### Welcome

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
  tab: it asks for the key and restarts the daemon. The Setup needed banner does
  the same.
- **Use your iPhone:** **Show a code** opens the pairing code. With phone access
  off (the default), it first offers **Turn on phone access**, the setup page's
  step: Sheepdog restarts on your network and the code follows. To turn it off:
  the setup page (`sheepdog setup`), **Turn phone access off**.
- **Answer on this Mac**, on a Mac without Sheepdog.app: **Get Sheepdog.app**
  runs the Homebrew line in a tab.

#### Updating the panel

The panel comes with the `sheepdog` program. After you upgrade sheepdog (and
the daemon restarts into the new version), the daemon atomically swaps in the
new panel and layout, and herdr-app reloads the panel without a restart. It does
this only for a panel that `sheepdog setup` installed and that you have not
changed (setup leaves `.sheepdog-install.json` in the panel folder to tell). It
never creates the panel folder; that is setup's job. Turn it off with
`panel.auto_update = false` ([CONFIG.md](../CONFIG.md#panel)).

If you changed a panel file, or installed the panel another way (herdr.dev, by
hand, an agent), sheepdog leaves it alone. The panel then says "A newer panel is
available" with a button that runs `sheepdog setup`; `sheepdog status` says it
too. Setup replaces the panel with the new one (it asks first).

When herdr-app's own window changes (an herdr-app update), the daemon builds the
Sheepdog layout again from it, if the layout is still exactly what sheepdog
wrote (resizing or hiding panes does not count). A layout from an older sheepdog
that you never edited is built the same way. If you edited it, or herdr-app
docked another mod into it, it stays as it is and the panel says once
"herdr-app has a newer window" with **Use it**, which runs
`sheepdog setup --layout`: your layout is kept as
`layouts/sheepdog.json.old-<time>` and a new one is built.

`sheepdog uninstall` (preview with `sheepdog uninstall --dry-run`) removes an
unchanged panel, layout and setup-installed shortcut, and switches herdr-app
back to your previous layout when `sheepdog` is still active; modified files are
preserved. From a layout you edited it takes out only the Sheepdog block, and
keeps the file as it was in `layouts/sheepdog.json.old-<time>`.

You can also ask a coding agent to add the panel:

```text
Read ~/.config/herdr-app/AGENTS.md, then add this mod: https://github.com/kccarlos/herdr-sheepdog
```

It is listed on https://herdr.dev/mods/. A panel added this way is not updated
by the daemon; run `sheepdog setup` to hand its updates, and the layout, to
sheepdog.

If you need to install it by hand from a checkout of this repository, copy the
panel, then let setup build the layout:

```sh
HERDR_APP_HOME="${HERDR_APP_HOME:-$HOME/.config/herdr-app}"
mkdir -p "$HERDR_APP_HOME/mods"
cp -R mods/sheepdog "$HERDR_APP_HOME/mods/"
herdr-app check "$HERDR_APP_HOME/mods/sheepdog"
sheepdog setup
```

As a last fallback, you can open the panel with
`herdr-app do mod.open --name sheepdog` and choose **Copy my layout**. That
makes a layout you own; add a block for the mod `sheepdog` on its right side
and reload herdr-app. The
[panel README](../mods/sheepdog/README.md) explains the docking rules.

### 4. Install Sheepdog.app

```sh
brew install --cask kccarlos/tap/sheepdog-app
```

Sheepdog.app is available from the first sheepdog release that ships it;
older releases do not have the cask. Open **Sheepdog** from Applications. The
microphone prompt appears the first time you press **Talk** or hold
Option+Space.

The panel only needs the daemon for typing and reading the conversation. It
offers the voice controls when it finds Sheepdog.app in `/Applications` or
`~/Applications`.

## Agents on other machines

Agents in terminals on a machine you added to herdr-core with `hc machine add`
show up like the ones on this Mac: in the panel, in
[the iPhone app](iphone-app.md#agents-on-other-machines) and to the voice, with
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

Read [the iPhone app guide](iphone-app.md) for pairing, notifications and using
the phone away from your desk.

## Troubleshooting

| You see | Fix |
|---|---|
| **Sheepdog isn't running** in the panel | Start the daemon with `sheepdog start`. If it will not start, run `sheepdog doctor` and follow its fix. |
| **Voice on iPhone**, or another device has the voice | That device took the voice. Choose **Use here** in the panel or the menu-bar app to bring it back. |
| The voice controls are off and the panel says Sheepdog.app is not installed | Install it with `brew install --cask kccarlos/tap/sheepdog-app`, then reopen Applications. The panel notices it within 30 seconds. |
| **Open panel** says the Sheepdog panel isn't installed in herdr-app | Install the panel (step 3 above), then choose **Open panel** again. |
| The microphone prompt was denied, or the menu says **Microphone off** | Open System Settings, Privacy & Security, Microphone, and turn on Sheepdog. The app's menu also has **Open Microphone Settings…** after a denial. |
| There are no notifications | Open System Settings, Notifications, Sheepdog, and allow notifications. Sheepdog.app posts them locally; you do not need phone push for them. |
| The panel cannot find the daemon, or Sheepdog.app talks to the wrong port | Point both clients at the same port, below. |

### A daemon on another port

The default is `http://127.0.0.1:7777`. The daemon's port is `web.port` in
[CONFIG.md](../CONFIG.md).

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

## Privacy

The panel and Sheepdog.app talk only to the sheepdog daemon on your Mac over
loopback. The panel never opens the microphone; Sheepdog.app sends microphone
audio to your daemon, which uses the same AI voice and orchestrator services
you configured for the phone. Mac notifications stay on the Mac.

See [what stays on your computer and what leaves it](privacy.md), including
[the Mac client](privacy.md#the-mac-client).
