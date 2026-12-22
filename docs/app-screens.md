# App screens

**Every screen of the iPhone and iPad app, and what each control does.**

Needs: the Sheepdog app on iOS or iPadOS 26 or later, paired with a computer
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
- **Without a voice session**, the banner also appears when an agent waits and
  the app is closed, and goes when nobody waits any more. It has no buttons; tap
  an agent to open it. Swiped away, it does not come back for the same question.
  Your computer needs a Sheepdog version that can start it. Turn it off in
  **Settings ▸ Notifications**, **Show on the Lock Screen when an agent waits**.
- With a voice session, the banner starts and ends with it. When the app has been away
  for half a minute, your computer keeps it current through the same push
  service as notifications, with the agents' names and questions encrypted for
  your phone. A banner nothing has updated for a while dims and says "May have
  ended", or "May be out of date" without a voice session. That happens when the
  phone cannot reach your computer, for example away from home without Tailscale.
- Turn it off in iOS Settings ▸ Sheepdog ▸ Live Activities.

## Earbuds, Siri and Control Center

- **Earbuds:** play/pause on earbuds or AirPods mutes and unmutes the
  microphone; next track stops what is in flight.
- **Siri, Shortcuts and the Action Button:** "Talk to Sheepdog" starts a session.
- **Control Center and the Lock Screen:** a control opens the app to talk.
