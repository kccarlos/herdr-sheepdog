# App screens

**Every screen, and what each control does: the iPhone and iPad app, the Mac
panel and Sheepdog.app, and the factory board.**

On a Mac: [the panel and Sheepdog.app](#the-mac-panel-and-sheepdogapp). In a
browser: [the factory board](#the-factory-board-in-a-browser).

Needs, for the app screens: the Sheepdog app on iOS or iPadOS 26 or later, paired with a computer
([phone.md](phone.md#pair)). Some controls need an up-to-date Sheepdog on that
computer; the app says so where one is missing.

For the everyday tasks, start with [phone.md](phone.md). The iPad's own layout
is in [ipad.md](ipad.md), and Show screen has its own page,
[show-screen.md](show-screen.md).

## Screenshots

Taken on an iPhone 18 Pro and an iPad Air 11-inch, from the app's offline demo
and simulated factory projects.

<table>
  <tr>
    <td align="center" valign="top"><img src="../assets/readme/app/conversation.png" alt="The conversation: the voice answers what failed and suggests what to ask next" width="240"><br><sub>The conversation</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/agents.png" alt="Agents under their computer's header, grouped as Needs you, Working and Done" width="240"><br><sub>Agents: Needs you, Working, Done</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/approval.png" alt="An approval card with the agent's question and its options" width="240"><br><sub>An approval</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/agent-window.png" alt="An agent's window: its terminal and the keys to answer it" width="240"><br><sub>An agent's window</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top"><img src="../assets/readme/app/files.png" alt="The Files browser for an agent's folder" width="240"><br><sub>Files</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/markdown.png" alt="A Markdown file shown as a formatted page" width="240"><br><sub>A Markdown file</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/changes.png" alt="Changes: an agent's diff, with added and removed lines" width="240"><br><sub>Changes: a diff</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/dark-approval.png" alt="The same approval in dark mode" width="240"><br><sub>Dark mode</sub></td>
  </tr>
</table>

### Factory

<table>
  <tr>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-board.png" alt="A factory project board on iPhone: project state, Graph, Settings, New goal and Stop controls, and the working tasks with one line each on why they wait" width="240"><br><sub>Project board</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-coordinator.png" alt="The coordinator's terminal on iPhone, with a waiting question, the keys and the prompt box" width="240"><br><sub>The coordinator's terminal</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-new-project.png" alt="The New project sheet on iPhone: the folder list with one git repository picked and two folders greyed out as already projects, the goal, one failing start check with a copyable terminal fix, Check again, and a Start button that stays off" width="240"><br><sub>New project with start checks</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-settings.png" alt="Factory project settings on iPhone: per-role model rows and a read-back confirmation ask for max running with Save (Recommended) and Keep current" width="240"><br><sub>Settings with a read-back ask</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/dark-factory-board.png" alt="The same factory project board in dark mode" width="240"><br><sub>Project board in dark mode</sub></td>
    <td></td>
  </tr>
</table>

<p align="center"><img src="../assets/readme/app/ipad-factory.png" alt="On iPad a factory project shows the sidebar, the coordinator's terminal with its keys and prompt box on the left, and the Board with the open question and the tasks on the right" width="720"><br><sub>On iPad: the coordinator's terminal with the Board beside it</sub></p>

## The main screen

At the top: **Conversation | Agents** (the badge counts the agents waiting on
you), a flag button (**Mark this moment**), **+** (New agent, New factory
project, New shell) and **⋯** (Spaces, Settings).

Hands-free, you can start a fresh conversation by saying "new conversation" or
"start over" and confirming within 20 seconds with "yes, start over" or
"confirm reset".

## The voice capsule

The capsule at the bottom holds the microphone, the orb, the voice's name and
status, and the keyboard.

- Talk to the voice; the mic button turns off only the microphone.
- While the voice talks or thinks, the orb wears a small stop badge: tap it to
  stop.
- Tap the name for the voice menu: the connection (tap it for the details and
  Health), Manage computers…, **New conversation** (on iPad also ↺ above the
  conversation), **Stop** (stops the voice talking or thinking, whatever the
  orb shows) and **End voice session** (your agents keep working). After you
  end it the capsule says "Not talking": tap the orange orb to start again.
  Agents, typing and answering keep working meanwhile.
- "Hold to talk" is an option in Settings.
- The keyboard turns the capsule into a text field when you cannot talk; the
  orb on its left goes back to voice.

## The conversation

What you and the voice said, the questions agents ask and what agents did.
Three or more agent updates in a row fold into one "N agent updates" row (it
shows the newest two; tap to open it).

- **You** are a bubble on the right (with a "Typed" caption if you typed it),
  **the voice** a bubble on the left. Nothing else is a bubble.
- **What agents did** are full-width lines with a round icon: blue for news (a
  moon for what came while you were away), green for an answer you approved,
  grey for one you declined or that closed by itself. Lines in a row share one
  card. Day headings mark the start of each day.
- **An open question** is one line, "Codex asked — answer below"; you answer on
  the card above the voice bar. At the largest text sizes that card is a bar,
  "Codex asked" and **Answer**, that opens the question.
- **A question that has ended** is one line, for example "Codex's question
  (allow Computer Use to use Finder) — closed", or the answer you gave. Tap it
  for the whole question, how it ended and what the voice said about it. Until
  the computer says why, a closed question reads "It was closed on the
  computer."
- **While you were away:** updates that came while no phone was listening read
  "While you were away · …" and fold into one row ("6 updates while you were
  away"). Its **Catch me up** button asks the orchestrator what you missed, the
  same as typing it, and says "Asking…" until the voice starts to answer.
- **Details and suggestions:** the orchestrator's reply sits under the voice's
  bubble as **Details**. When it suggests next steps ("Yes, start the logging",
  "Not yet"), tap one to send it: it is the same as typing those words, and it
  shows as your typed line. Only the newest reply you have not answered has
  buttons. Once you reply, or the conversation moves on, its suggestions turn
  into plain text, with the one you chose ticked.
- **Markers:** "Talking to Work Mac" marks where you switched computers.
  "Sheepdog restarted" marks a restart of the daemon. "Voice restarted — it may
  not remember the last minute" appears only when the voice reconnected within
  five minutes of something said.
- **Audio changes** are not in the list. A small glyph after the status in the
  voice bar shows where the sound goes (speaker, headphones, car), and a banner
  appears when something needs your tap ("Tap the orb to resume", the voice
  being off, audio stopped).

**Mark this moment.** Right after something goes wrong, tap the flag button at
the top right. It asks "What went wrong?" (you can skip it) and records a
30-second diagnostic snapshot in the event log on your computer, so a bug
report can point to it.

**Technical events.** Settings ▸ Diagnostics ▸ Health ▸ **Show technical events** shows every
row with its original text, the exact time and a three-letter code (DLG, ASK,
UPD, CTX, SYS) in a gutter. A "Technical events shown" tag marks the page, and a
long press on a row copies its raw JSON.

## Approvals

A card shows who is asking, the command and one button per option. Tap an
answer or say it.

## Agents

The cards sit under **Needs you**, **Working** and **Done** (an empty section is
left out). One compact card per agent shows its state, for how long, and what it
works on.

- **Order:** pinned agents come first in their section. In Done, the ones that
  finished something you have not looked at yet come first, with a bold name.
- **Seen and unread:** opening an agent's window, or expanding its card, marks
  it seen. **Mark as unread** marks it unread again. The badge on the tab counts
  the agents that need you, never the unread ones.
- **An expanded card** shows the last result, what the agent last wrote, the
  files it touched, the last question it was asked and your answer, and its
  space, with one row of buttons: **Pin to top · Mark as unread · Files**. A
  waiting card has the same in its long-press menu. These work on every
  computer's agents, and the voice stays where it is.
- On herdr-core, seen state and pins are shared with herdr. On herdr-tui they
  are kept on that computer only, and the card says so.
- **Every waiting agent** shows its question and the agent's own answers as
  buttons, so you can answer any of them, not only the one the voice is on.
- **The round button** opens the agent's window ([Agent window](#agent-window)).

### New agent

**+ ▸ New agent** takes two steps.

1. **Where:** one of the spaces herdr has open (with the agents already in it),
   or a folder in your project folders (`supervisor.project_roots`). A folder
   that already has a space adds the agent there; only a folder with none opens
   a new space (a new worktree always does). **Choose another folder…** opens
   the folder picker.
2. **Which agent:** the coding agents installed on your computer (Claude Code,
   Codex, agy and the others herdr knows), **New worktree** (off by default; it
   gives the agent its own branch and folder, and is hidden when the folder is
   not a git repository), and an optional first prompt.

Start waits until the agent is ready, then opens its window. If it does not
start, the sheet says why (not installed, not a git repository, the branch is
checked out elsewhere, it took too long) and, when a pane was left open, offers
**Open the pane**.

### The folder picker

New agent, New space and New shell use it ("Choose another folder…"). It starts
at your computer's project folders (`supervisor.project_roots`) and lists the
folders inside, one level at a time, marked **repo** (a git checkout) or
**space**. Hidden folders are left out, and Up never goes above a project
folder.

- New agent and New space need a folder inside a project folder; a shell may
  open in a project folder itself.
- Paste or type a path to open that folder. A path outside your project folders
  gets "That path is outside your project folders".
- **New folder here** makes an empty folder: a name without / or \, not
  starting with a dot.
- If macOS has not let Sheepdog read a folder, the picker says so with
  **Retry**.

## Spaces

⋯ ▸ **Spaces** lists herdr's spaces on your computer (a folder with its agents
and shells), each with its branch and how its agents are doing.

- Swipe one to **Rename** or **Close** it. Close asks first, names what will
  stop, and waits until no agent there is working or waiting on you.
- **+** opens a space in a project folder that has none; **+ ▸ Choose another
  folder…** picks one in the folder picker.
- A space's page has **Files** (a read-only file browser for that folder) and
  **Changes** (its git diff), and lists its agents (tap one for its window) and
  its **worktrees** (⋯ opens one as its own space; a worktree space can be
  removed, and a checkout with uncommitted changes asks a second time).
- **Wrap-up commands**, such as "Run tests · `npm test`": tap one to run it in a
  new tab of that space on your computer, swipe to **Edit** or **Delete**, use
  **Run a command…** for a one-off command, or **Save a command…** to keep one.
  Commands are saved on your computer and need the phone shell to be on.
- An agent's space also opens from its expanded card (**Space · webapp ›**, or
  **Open space** in its long-press menu). This works for the computer the voice
  is on.
- To mute a space's notifications, see [phone.md](phone.md#notifications).

## Agent window

**Open window** on an agent shows its live terminal, sized to the phone, in the
agent's own colours. While the window is open, the agent's pane on your computer
takes the phone's size; it goes back when you leave the window or the app goes
to the background.

- **Pinch** to change the text size (⋯ ▸ Reset text size undoes it). **Drag** to
  scroll back through the output, and **Latest** returns to the bottom. A
  **tap** clicks, for programs that use the mouse. On herdr-core, dragging
  scrolls only programs that use the mouse (Codex, Claude Code's full-screen
  mode), because herdr-core keeps no scrollback for the others. **Long-press**
  selects text to copy; ⋯ ▸ Copy screen copies all of it.
- **The keys** under the terminal send esc, tab, the arrows and return straight
  to the agent. Control-C is at the top of **···** (More keys), under Interrupt,
  and goes at once; esc already stops Claude and Codex. In a shell window
  control-C sits on the bar.
- **⌨︎** types straight into the terminal with the phone's keyboard, dictation
  and input methods included, with **⌃**, which holds Control for the next key.
- **···** has the rest: Ctrl and Alt for the next key, shift-tab, the arrows,
  Home, End, Page up and down, y, n, the digits, F1–F12, and your **snippets**
  (saved text: a tap puts it in the field, or types it in typing mode; swipe to
  delete).
- **The prompt field** sends a prompt, the same as saying it (up to 64 KB, so a
  pasted log arrives whole). With the field empty while the agent works, its
  button is **Stop**, which ends the current turn. When the agent asks for
  approval, the approval card is there too.
- **Attach** (the paper clip beside the prompt field) sends a photo, a camera
  shot, a file or a copied image to your computer, up to 20 MB (images, text and
  PDF). Its path on the computer goes into the prompt, and the agent reads it
  from there. The file stays on your computer and is deleted after 7 days
  ([privacy.md](privacy.md)).
- **⋯ ▸ Rename**, **Stop current turn** and **Close agent** (it asks, naming the
  agent; the session ends and its pane closes on your computer).
- **⋯ ▸ Switch agent** opens another agent's window in place, listed by name.
- **Another device has control** means another phone or iPad has this window
  open. You can watch; **Take over** (it asks first) moves control here.
- **⋯ ▸ Show screen** opens the screen of the Mac the agent runs on
  ([show-screen.md](show-screen.md)).

The live window needs herdr-tui 0.9.2 or newer, or herdr-core, and an
up-to-date Sheepdog on your computer. Otherwise the window is a snapshot of the
screen that refreshes every few seconds, and it says so. "herdr is not running"
means Sheepdog cannot reach herdr: start it on your computer, then tap **Try
again**.

### Changes

**⋯ ▸ Changes** lists the files the agent changed in its folder, with lines
added and removed; tap one for its diff. It only shows changes and never edits
anything. "No repository" means the agent's folder is not a git repository.

### Files

**⋯ ▸ Files** (and **Files** on a space's page) opens a read-only browser for
the agent's or space's folder; it never changes a file. Folders come first, then
files by name or modified date, with a path bar to step back up and a file-name
search (which skips `.git`, `node_modules` and hidden names). Tap a file to read
it: Markdown with a **Raw** toggle, text and code with line numbers, and images
with pinch-to-zoom. SVG is shown as text, so the app never runs active content;
other binary files show only their size and date. On iPad the list and the file
sit side by side.

- **Hidden for safety.** Because a phone can be lost, Sheepdog hides common
  secret and key names, such as `.env`, `.ssh`, `.git` and key files: they
  aren't listed, searched or read, and the screen says how many are hidden. Only
  regular files inside a project folder can be read. Symlinks that leave the
  folder are marked blocked, folders with a hidden name on their own path say
  "Hidden for safety", and your home folder and Sheepdog's data folder say they
  cannot be opened.
- **Limits.** A folder shows up to 2,000 entries (reading at most 20,000 names),
  search returns up to 200 matches (across 20,000 entries or 2 seconds), text
  files show the first 1 MiB before marking the rest truncated, and images are
  served up to 16 MiB.
- Set `web.files = false` on the computer to hide Files; Changes stays
  available.

### The shell

**⋯ ▸ Open shell here** opens a plain shell in the agent's folder, titled "Shell
· folder". It has the same terminal and keys, no prompt field, and starts in
typing mode.

**+ ▸ New shell** first asks where: your spaces, with the one you were last in
first (marked Default), or **Choose another folder…** (the folder picker, where
a project folder itself is allowed). One tap opens the shell on the computer the
voice is on. Each folder has one shell, which the app reuses. On your computer
it opens beside the work in that folder: herdr-tui puts it in its "phone shell"
workspace, and herdr-core adds a tab to the folder's space or opens a new space.
Leaving the window keeps the shell running; ⋯ ▸ **Close shell** ends it (it asks
first).

The shell is on unless **Shell from your phone** is turned off on your
computer's setup page ([remote-access.md](remote-access.md#the-phone-shell)).
Where it is off, + ▸ New shell is greyed out, and Settings says why. The shell
opens only in your project folders or an agent's own folder.

## Factory projects

On a computer that runs Sheepdog on herdr-core, the app shows your
[factory](factory.md) projects beside your agents.

**Start one:** **+ ▸ New factory project**. Pick a git repository folder Sheepdog
knows on your computer (folders that are already a project cannot be picked
again), say what you want in a sentence, and press **Start**. The project starts
with your computer's default settings, and its coordinator talks the rest over
with you. To start with other models, use
[the factory page](factory.md#start-a-project-from-factory) on your computer.
Any failing start check shows its fix, with **Copy** for terminal commands, and
keeps Start off until **Check again** passes. Once started, the project opens in
its coordinator's terminal, and the coordinator
[waits for you to say start](factory.md#the-coordinator-asks-before-it-starts).

**A running project:** open it in **Agents** and you are in its coordinator's
live terminal. Type there to ask or tell it something. It keeps Esc, Control-C
and raw typing, and leaves out the agent menu, **Stop** and **Attach**. Words you
have not sent stay until you leave the project's page. On iPad the voice capsule
moves to the foot of the sidebar beside it.

The line above the terminal shows the one thing to know: how many questions wait
for you, a problem, or how the tasks are going. It is amber when there is
something for you to do. Tap it to answer the questions; typing in the terminal
does not answer them. Without a question it opens the **Board**.

**The Board** is one tap away at the top. It has the project's tasks, open
questions, and the **Stop**, **Resume**, **New goal** or **Reopen with a new
goal** controls. It is the whole page while there is no terminal: the project is
stopped or finished, its coordinator is starting, or your computer cannot be
reached. A finished project needs a new goal to reopen.

- Each task has one line under its title: who works on it and for how long, or
  what it waits for. An amber heading means it waits for you; a blocked task is
  grey, because it waits for the coordinator or a worker.
- Tasks that have not started are folded under **not started**, and finished
  ones under **done**, the newest first.
- Tap a task for its read-only view: its steps, live run, review rounds, last
  decision and brief. Worker and reviewer terminals are not opened on the phone.
- With two or more tasks, tap **Graph** to see which task waits for which:
  choose **Not done**, **Working** or **All**, drag and pinch, tap **Fit** to see
  everything, and tap a task to follow its lines, then **Open task**. The voice
  goes on; tap **Close** to come back.

### Factory settings

Tap **Settings** on a project's Board (running, stopped or finished). The page
shows the settings that matter most, each with what it does, then the models for
each role. **More settings** has the rest, and its folded **Engine** section has
the factory's own timers and retries, which you rarely need. A setting you
changed says so, with its default and **Back to the default**.

Every change is read back to you first (**Save** or **Keep current**), never
applied directly. When you propose a model list, Sheepdog checks that the role
can launch each CLI and that it is installed and signed in.

## Cards

Ask for a list or the details ("show me the failing tests", "show me what auth
is asking") while the app is open on the conversation, and the orchestrator puts
them on your screen: a card with a table, a list, an agent's screen or a way into
its window. It opens once by itself and stays in the conversation, so a tap
opens it again. A card only shows things; you still answer approvals on the
approval card.

With the phone locked or the app in the background, the voice says it instead.
With another screen open, a small "Card: ..." label shows at the top for a few
seconds; tap it to open the card. The demo's "Show me the agents" shows one.

## Settings

⋯ ▸ **Settings** has three parts.

- **Computer:** your computer with how the phone reaches it (tap it for the
  connection), and what belongs to that computer: **Models**, **Languages**,
  **herdr** and the shell's state.
- **This phone:** Voice (microphone mode, hold to talk, keep listening with the
  screen locked), Notifications, Privacy, and (with more than one computer)
  Computers.
- **Help:** Diagnostics and About. **Try the demo** is at the bottom.

**Models** switches the voice and the orchestrator ([models.md](models.md)).
Under the voice provider, **Voice model** picks that provider's model from
the list your computer gets from Google or OpenAI (Vertex AI has a fixed
list); the default is gemini-live-1. Each provider keeps its own choice. A new
model first says one test sentence on your computer: if it cannot run, the
choice stays as it was and the reason shows in red under the list. With an
older Sheepdog on the computer there is no model list: update it.
**Languages** sets the languages you speak, most preferred first; the voice and
the orchestrator answer in the language you use. **herdr** switches the computer
between herdr-tui (`tui`) and herdr-core (`core`) when the other one is running,
after confirming. **Diagnostics ▸ Health ▸ Chattiness** chooses Quiet, Normal or Chatty
([config.md](config.md#supervisor)).

### Update notice

When your computer knows of a newer Sheepdog, the top of Settings and a banner
on the main screen say so, with an **Update** button. It does what
`sheepdog update` does on the computer ([install.md](install.md#update)). The
notice says "Installing…" until Sheepdog is back on the new version; if the
install fails, it shows the error and **Try again**. A Sheepdog run from a
source checkout shows the command to run instead. There is no notice when
Sheepdog is up to date or has `update.check` off.

## Live Activity

While a voice session runs, the Lock Screen shows what the voice is doing, up to
three agents waiting for an answer with their questions, and how many agents are
working and done. The Dynamic Island works the same way.

- Tap an agent to open its window. **Mute** and **End** work without opening the
  app (ending the voice session leaves your agents working).
- With **Hold to talk** on, the Lock Screen cannot hold a button, so the mic
  button becomes tap to talk: the banner says "Tap to talk". Tap once to start
  ("Talking — tap to send"), tap again to send. A tap you forget sends by itself
  after 60 seconds.
- The banner starts and ends with the voice session. When the app has been away
  for half a minute, your computer keeps it current through the same push
  service as notifications, with the agents' names and questions encrypted for
  your phone. A banner nothing has updated for a while dims and says "May have
  ended".
- Turn it off in iOS Settings ▸ Sheepdog ▸ Live Activities.

## Earbuds, Siri and Control Center

- **Earbuds:** play/pause on earbuds or AirPods mutes and unmutes the
  microphone; next track stops what is in flight.
- **Siri, Shortcuts and the Action Button:** "Talk to Sheepdog" starts a session.
- **Control Center and the Lock Screen:** a control opens the app to talk.

## The Mac panel and Sheepdog.app

How to set them up is in [mac.md](mac.md).

### The panel in herdr-app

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
- **Settings** for models (the voice provider in use also lists its voice
  models; a new one first says one test sentence), languages, reply style, **Devices** (rename,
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

### The menu-bar app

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
  a voice problem. Click one to open the Sheepdog panel
  (the voice page with herdr-tui and no herdr-app).

The panel has no separate architecture requirement; use whatever herdr-app supports. You can use the panel without a browser: a browser is still useful for `sheepdog setup`, but it is not needed to talk once Sheepdog.app is installed.

### Welcome in the panel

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

### Other machines in the panel

Agents in terminals on a machine you added to herdr-core with `hc machine add`
show up like the ones on this Mac: in the panel, in
[the iPhone app](phone.md#agents-on-other-machines) and to the voice, with
their status, screen reads, prompts, answers and focus in herdr-app. Features
that read or open a folder on this Mac — file browsing, Changes, attachments,
Spaces, the phone shell and local investigations — are unavailable for remote
agents, because their folders live on the other machine.

### Move between Mac and phone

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

### A daemon on another port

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

### What the Mac clients send

The panel and Sheepdog.app talk only to the sheepdog daemon on your Mac over
loopback. The panel never opens the microphone; Sheepdog.app sends microphone
audio to your daemon, which uses the same AI voice and orchestrator services
you configured for the phone. Mac notifications stay on the Mac.

See [what stays on your computer and what leaves it](privacy.md), including [the Mac client](privacy.md#the-mac-client).

## The factory board in a browser

What the factory is and how to start one is in [factory.md](factory.md).

### What the factory needs, in full

- **A Mac (or Linux machine) running sheepdog on `herdr-core` (`hc`).** The factory uses `herdr-core`, not `herdr-tui`. On a Mac, [herdr-app and Sheepdog.app](mac.md) let you pair your local browser to start projects, change settings, and answer asks right on `/factory`.
- **A local git repository (Git 2.38 or later) with a GitHub remote and push access.** Install the [GitHub CLI (`gh`)](https://cli.github.com) and sign in with an account that can push to the repo and read its CI. A fine-grained token needs, besides write access to **Contents** and **Pull requests**, read access to **Commit statuses** and **Actions** (it cannot be given Checks, so the factory reads only the checks' overall state and the workflow runs; without them it never sees CI finish and merges nothing). With such a token a red CI cannot name the failed check, so the worker is told to look with `gh run list`, and a flaky job is not re-run for it.
- **A pull-request CI workflow on the default branch** (under `.github/workflows/`), with **no required approving or code-owner review** on that branch—the factory merges passing PRs itself.
- **The coding CLIs you want to use, installed and signed in.** A new project defaults to Claude Code (`claude`) for the coordinator, workers, and reviewers; you can choose Codex (`codex`) or Antigravity CLI (`agy`) for coordinator, worker, and reviewer roles—and `claude` or `agy` (not `codex`) for retro and plan reviewer roles—when you start a project or later in settings.
- **`codexbar` (optional)** if you want the factory to pause before a provider quota window runs dry.

To check a folder from the terminal before starting, run:

```sh
sheepdog factory doctor ~/repo
```

Every failing check prints a one-line fix (`--no-canary` skips the short test prompt so it spends no tokens).

### The New project form

Make sure the daemon is running (`sheepdog start`), then open the factory page in a browser on the computer running sheepdog:

```text
http://127.0.0.1:7777/factory
```

Use your configured `web.port` if you changed it from `7777`.

**From a phone or another computer:** turn on phone access and pair that browser once by scanning the code ([browser.md](browser.md#open-it)), then follow **factory** at the top of the voice page. Every button works there too. A browser that is not paired sees no project, only how to pair. To cut one off, press **Revoke** on the setup page.

Click **New project** to set up your repository:

1. **Pick the folder** (or choose one under **folders sheepdog knows**) and write the **goal** in plain words.
2. **Choose models** if you want anything other than the Claude defaults, and set **Tasks at once** (how many tasks run at once; default `5`).
3. **Check this folder.** The **start checks** card verifies git, your chosen coding CLIs, GitHub access, your PR workflow, branch review rules, and base protection. A warning does not stop you; every failure shows a fix, and terminal commands (`run:` fixes) include a **Copy** button. If a failure is for a CLI you do not use, change the models above and click **Check again**.
4. **Click Start the project and its agents** once no check fails. The first time you start a project or answer an ask from `/factory`, the page asks for a one-time browser pairing code ([remote-access.md](remote-access.md#pair-a-phone-or-a-browser)).

<p align="center">
  <img src="../assets/readme/factory/new-project.png" alt="The New project form on /factory: folder picker, goal, per-role model lists, max running, and start checks with fixes" width="760">
</p>

You can also start a project from the terminal (`sheepdog factory start ~/repo --goal "Add dark mode to the settings screen"`), which runs the same start checks first. See [commands.md](commands.md#factory) for all CLI flags.

### Watching a factory

`/factory` refreshes automatically every few seconds.

#### Several projects at once

When you have two or more projects, `/factory` opens the **projects** overview—one card per project, ordered so projects that need you or are actively running come first. Click any card to open its board, or **+ New project** to add another repository.

<p align="center">
  <img src="../assets/readme/factory/overview.png" alt="The /factory projects overview showing a running project with an open ask and a finished project" width="760">
</p>

#### The task list and step bars

Inside a project, the **list** view groups tasks in attention order—**needs your approval**, **waiting on you**, **blocked**, **waiting on CI**, **working**, **waiting on others**, **queued**, and a collapsed **done** list. Each row shows a step progress bar (**plan review → planned → implementing → review → CI → merged** by default, plus **retro** if a retro round runs and an ended step—**closed**, **dropped**, or **split**—when a task ends without merging) and the active model. The sidebar shows open **asks for you** and currently running **agents** (one active worker or reviewer per task).

<p align="center">
  <img src="../assets/readme/factory/board-list.png" alt="The /factory task list view with attention-ordered groups, step progress bars, asks for you, and running agents" width="760">
</p>

#### The task graph

Switch to **graph** to see how tasks depend on one another across layers. On a narrow window, the graph scrolls sideways (or you can switch back to **list**). Click any node to open that task.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/readme/factory/graph-dark.png">
    <img src="../assets/readme/factory/graph-light.png" alt="The /factory task dependency graph showing twenty tasks across five layers and their states" width="760">
  </picture>
</p>

Every task state you will see on the graph and board:

| State | Meaning |
| --- | --- |
| **needs your approval** | Waiting on an owner gate you need to approve before it moves on. |
| **waiting on you** | Waiting on your answer to an open ask. |
| **blocked** | Paused or parked (for example waiting on the coordinator after a recap or failure). |
| **waiting on CI** | Reviews passed; waiting on GitHub CI checks and merge. |
| **working** | A worker is implementing (or fixing review findings), or a reviewer is checking the diff. |
| **waiting on others** | Depends on upstream tasks that are not done yet. |
| **queued** | Ready to run as soon as a concurrency slot opens. |
| **done** | Squash-merged into the base branch. On the **list**, **closed**, **dropped**, and **split** tasks also group under **done**; the **graph** shows them separately below. |
| **closed** *(graph)* | Ended without merging (for example its PR was closed or nothing needed changing). |
| **dropped** *(graph)* | Removed from the plan by the coordinator without merging. |
| **split** *(graph)* | Ended without merging after a recap split the task into smaller tasks. |

#### Inside a task

Click any task in the list or graph to see its steps checklist, its **brief**, the engine's current status (with an expandable **details** fold), its dependencies, and the log filtered to that task.

<p align="center">
  <img src="../assets/readme/factory/task-view.png" alt="A task detail view on /factory showing the steps checklist, brief, current review status, dependencies, and task log" width="760">
</p>

#### The project log

At the bottom of the board, **log** records the story of the project—when you started it, what the coordinator planned, each PR opened, every review verdict, and each merge. Filter by a single task or tick **show routine checks** when you want the fuller trace.

<p align="center">
  <img src="../assets/readme/factory/recipes-log.png" alt="A finished project on /factory with its Reopen with a new goal button and full project log from start to merge" width="760">
</p>

From a terminal, `sheepdog factory status` prints every task's state plus any active alerts, and `sheepdog factory log -n 30` shows the recent steps.

### Answering a factory question

While the factory runs, routine worker, reviewer, and coordinator updates stay quiet so they do not interrupt your voice session or spam phone notifications. You hear from it only when:

- **An ask needs the owner** (such as a gate, delete, install, release, setting change, or merge override; routine design choices stay between workers and the coordinator).
- **An override finishes or stops.**
- **The coordinator is stuck** on a terminal prompt.

Whenever any project has an open ask, the **needs you** button in the top right of `/factory` opens a list across all projects and jumps straight to the ask card.

<p align="center">
  <img src="../assets/readme/factory/needs-you.png" alt="The needs you panel at the top of /factory listing an open ask across projects" width="760">
</p>

You can answer an open ask in four ways:

1. **In Sheepdog.app (Mac).** Press **Answer…** on the ask's card in the Sheepdog panel in herdr-app. Sheepdog.app shows the question and its options; **Not now** (also Return and Escape) sends nothing. The first answer adds this Mac to sheepdog's paired devices, with no code.
2. **On the card in `/factory`.** Click an option button on the card. A phone or another computer needs a browser you paired by scanning the code. On the computer itself, the first press asks for a pairing code ([remote-access.md](remote-access.md#pair-a-phone-or-a-browser)), then your answer sends automatically.
3. **On the card in the iPhone or iPad app.** Factory asks arrive as push notifications and appear as question cards. Tap the notification to open the card and choose an option—factory notifications deliberately have no lock-screen **Approve** or **Decline** buttons ([phone.md](phone.md#notifications)).
4. **By live voice.** While a voice session is live, sheepdog reads open asks with their options and recommendation. Say the option label, or *"option 1"* through *"option 3"* (*"first"* through *"third"*) to pick options 1–3 on any ask; bare numbers like *"1"* are not matched, and options 4 and above require the exact label. If more than one ask is open, name it too—a task ask is named by its task ID, and a project-wide ask by its project ID.

On Linux (or a Mac without `Sheepdog.app`), run `sheepdog pair` in a terminal and paste the link it prints into the page, or answer from a paired phone or by live voice. Typed chat messages and agents can never answer a gated ask ([how the factory stays safe](factory.md#how-the-factory-stays-safe)).

The Sheepdog panel in herdr-app shows an open ask too, but does not answer it itself: its card (behind **See question** when the panel is short) lists the options, and keys 1-9 do nothing while it is the first question. On a Mac with Sheepdog.app installed the card has **Answer…**, which opens the ask in Sheepdog.app; with an older Sheepdog.app it says "Get the latest Sheepdog.app (brew upgrade --cask sheepdog-app) to answer here". Elsewhere the card says to answer in one of the other ways. While the coordinator's terminal runs, the **Start with this plan?** card also says to say start there, with **Show the coordinator**.

### Merging early (overrides)

If you want to merge a ready task without waiting for review or CI, tell the coordinator in its terminal (for example, *"merge T1 now"*). The coordinator opens an **override** card filled directly from live git and GitHub state (task, PR, commit, CI state, and whether the worktree has unreported work) with **Yes, merge now** and **No, wait** (recommended). Confirming covers that commit (or clean base merges ahead of it), cancels itself if CI gets worse, and still respects merge conflicts, unmet dependencies, and one merge at a time ([how the factory stays safe](factory.md#how-the-factory-stays-safe)).

### Stop, resume, new goal, reopen

Under the project's goal on `/factory`, the project bar controls its lifecycle:

- **Stop** (confirmed with **Stop the project**) stops the project and every agent run it started while keeping the plan and history intact.
- **Resume** restarts a stopped project with the same goal.
- **New goal** sends a fresh goal to the coordinator so it updates the plan while keeping your folder and settings.
- **Reopen with a new goal** starts a new goal on a finished project (as shown on the `recipes` project above).

By live voice, *"stop the factory"* stops running projects and *"start the factory"* only resumes a stopped project with its existing goal (it cannot set a new goal, reopen a finished project, or start the first plan of a project that is waiting for you: answer its card for that). From a terminal, use `sheepdog factory stop` and `sheepdog factory start` (passing the same `--goal` to resume or a new `--goal` to change direction; see [commands.md](commands.md#factory)).

### Settings and models on the board

Scroll down on a project's board to open **settings**. Everything here applies to **this project only**.

<p align="center">
  <img src="../assets/readme/factory/settings.png" alt="The per-project settings card on /factory showing role model lists, Tasks at once, and the all settings fold" width="680">
</p>

- **Models per role:** Click **Edit** on **Coordinator models**, **Worker models**, **Reviewer models**, **Second look models** (used when a task's reviews keep failing), or **Plan checker models** (checks new plans before workers start) to choose an ordered list of CLI, model, and effort (`low`, `medium`, `high`). Coordinator, worker, and reviewer roles support `claude`, `codex`, and `agy`; **Second look models** and **Plan checker models** support `claude` and `agy` (not `codex`). The factory uses the first candidate it can start, and enforces as a hard rule that reviewers (and retro reviewers) differ from the worker—it refuses to start if no distinct reviewer candidate exists.
- **Tasks at once:** Sets how many tasks run concurrently (`1–20`, default `5`; one extra slot beyond `max_running` is granted at the cap for an urgent task or one you just answered).
- **All settings:** Expand **all settings** for review counts, timeouts, size caps, and quota floors—every key, default, and range is documented in [config.md](config.md#factory-settings).

When you change a setting on `/factory`, sheepdog reads back the new and current values on a confirmation card (**Save** / **Keep current**). Confirming **Save** applies the change on the next pass without restarting running agents.

From a terminal in the project's folder, `sheepdog factory settings` prints every setting, and `sheepdog factory settings propose max_running 3 --why "small repo"` opens the same card; the reason goes in the project log, not on the card. The coordinator can propose a setting this way too, but only your **Save** changes it.

### Starting and safety, in full

Before a project's first plan, the coordinator talks with you in its terminal, in your language: it says what it understood, asks at most three short questions, and waits. Nothing is planned or built until you say **start**, however long that takes. Say it in the coordinator's terminal, on the **Start with this plan?** card, or by voice through sheepdog (*"tell notes to start"*). Once the first plan is applied, the card closes by itself; it is cancelled, not answered for you. To skip the talk, end the goal with *"Start now."* Once the factory runs, it does not stop because nobody replies. An agent in herdr can set one up for you: it runs `sheepdog factory --skill` to learn the commands, and still waits for your start.

The rules are in [How the factory stays safe](factory.md#how-the-factory-stays-safe).
The detail behind them:

- The commands run without prompts: `claude --permission-mode bypassPermissions`,
  `codex --dangerously-bypass-approvals-and-sandbox` and
  `agy --dangerously-skip-permissions`.
- The first start's `sheepdog factory start --set` may come from you or from an
  agent helping you set up. A project counts as existing even when stopped.
- Every factory run gets its own random token: a worker cannot start or stop a
  project, apply plans, submit reviews or answer your questions. A worker can ask
  you directly before a release, a paid key, a delete, an install or a reset.
  When open cards hold every place, the project shows once that its tasks wait
  for your answer and nothing else can start.
- An override card is filled from live git and GitHub state.
- The second look and the plan check run only on `claude` or `agy`.

### A Sheepdog update while it runs

A running factory carries on through a Sheepdog update. The daemon is away for a few seconds; agents keep working in their herdr-core terminals, and the new daemon reads its records and GitHub again and goes on where the old one stopped. A `sheepdog factory` report, start, stop or settings proposal sent in that gap waits up to 20 seconds for the daemon instead of failing; other factory commands, such as status, fail at once, so run them again. A GitHub call the restart cuts short is either made again, where repeating it is safe (a push, opening, updating or merging the pull request), or never sent twice (a CI re-run, a workflow dispatch), and the factory moves on without it.
