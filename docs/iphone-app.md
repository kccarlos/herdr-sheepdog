# iPhone app

**Sheepdog puts the microphone, the speaker and the lock screen in your pocket.**

**Sheepdog** is the phone side of sheepdog: the microphone, the
speaker and the screen. The daemon on your computer owns the models and
the agents. The app talks only to your own daemon (and to Apple for
notifications, if you set up push). It needs iOS 26 or newer, and runs on
iPad too (iPadOS 26; see [On iPad](#on-ipad)).

Also on your Mac: [the herdr-app panel and Sheepdog.app](desktop.md).

## Install

- **TestFlight:** [join the beta](https://testflight.apple.com/join/bjCaFYgK). Install the TestFlight app first, then open the link. The App Store name is "Sheepdog: Voice for AI Agents"; the home-screen label is "Sheepdog".
- **Build it yourself:** the source is in [`ios/`](../ios/README.md) in this
  repository, with the steps (XcodeGen, Xcode, your own Apple team).

## Try it without a computer: the demo

Tap **Try the demo** on the first screen. Scripted agents run on the phone: one
finishes, one fails, one asks for an approval you can answer. The voice reads
the news aloud with on-device speech and you can tap a suggested question,
type one, or ask it aloud (the demo starts with the microphone off and
asks for the microphone and speech recognition when you first tap it). No daemon, no key, no network. **Leave** returns to
setup.

## Screenshots

Captured on an iPhone 18 Pro and an iPad Air 11-inch from the [offline demo](#try-it-without-a-computer-the-demo) and simulated factory projects. Redo them with `ios/scripts/readme-shots.sh` ([how](../dev/guides/development.md#readme-and-docs-images)).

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

<p align="center"><img src="../assets/readme/app/ipad.png" alt="On iPad the agents sit in a sidebar under their computer's name, with Pair your computer at the end in the demo, beside the detail" width="720"></p>

### Factory

When your computer runs sheepdog on `herdr-core`, the app shows your [factory](factory.md) projects alongside your agents: start a project after its start checks pass, talk to the coordinator in its terminal, watch tasks on the Board, and confirm setting changes read back to you.

<table>
  <tr>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-board.png" alt="A factory project board on iPhone: project state, Graph, Settings, New goal and Stop controls, and the working tasks with one line each on why they wait" width="240"><br><sub>Project board</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-coordinator.png" alt="The coordinator's terminal on iPhone, with a waiting question, the keys and the prompt box" width="240"><br><sub>The coordinator's terminal</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-new-project.png" alt="The New project sheet on iPhone: the folder list with one git repository picked and two folders greyed out as already projects, the goal, one failing start check with a copyable terminal fix, Check again, and a Start button that stays off" width="240"><br><sub>New project with start checks</sub></td>
  </tr>
</table>

<table>
  <tr>
    <td align="center" valign="top"><img src="../assets/readme/app/factory-settings.png" alt="Factory project settings on iPhone: per-role model rows and a read-back confirmation ask for max running with Save (Recommended) and Keep current" width="240"><br><sub>Settings with a read-back ask</sub></td>
    <td align="center" valign="top"><img src="../assets/readme/app/dark-factory-board.png" alt="The same factory project board in dark mode" width="240"><br><sub>Project board in dark mode</sub></td>
  </tr>
</table>

<p align="center"><img src="../assets/readme/app/ipad-factory.png" alt="On iPad a factory project shows the sidebar (the computer's header, the project, Add a computer and the voice capsule at its foot), the coordinator's terminal with its keys and prompt box on the left, and the Board with the open question and the tasks on the right" width="720"><br><sub>On iPad: the coordinator's terminal with the Board beside it</sub></p>

## Pair

1. On the computer, turn on phone access if it is off (it is off by
   default, so no phone can reach sheepdog): step 4 of `sheepdog setup`, or
   **Turn on phone access** in the Mac panel. See
   [remote-access.md](remote-access.md).
2. Open the setup page (`sheepdog setup`), or run `sheepdog pair`. It shows
   a pairing code. Each code works once, for 10 minutes.
3. In the app: **Scan the pairing code** on the first screen (later:
   ⋯ ▸ Settings, your computer's row, **Scan a new code**). The app asks
   for the camera first.
4. The app checks the computer's key against the code, makes this phone's
   own key and shows **Paired with <computer>**. Every other paired device
   is told that a new one was added.
5. Allow the microphone and notifications. Tap the orb to connect.
   Notifications reach you even with the app closed: see
   [Notifications](#notifications).

The connection is encrypted, and the app checks the computer's certificate
on every connection. There is no address to type and no password. Settings ▸
Connection shows the address in use, the date you paired and the start of the
certificate's fingerprint, with **Test connection**, **Scan a new code** and
**Remove** (the computer forgets this phone too).

**The app picks the address by itself.** It tries the computer's addresses
one after another, a third of a second apart, and uses the first that
answers with this computer's certificate. It remembers which one worked on
Wi-Fi and which on cellular, so at home it goes straight to the Wi-Fi
address and away from home to the Tailscale one. Leaving home or coming back
needs nothing from you.

**Addresses** lists the computer's addresses from the code. The one the app
uses now says why ("In use on Wi-Fi"); **Preferred** marks the one it tries
first. Tap another address to prefer it: the app moves there if it answers,
and stays where it is if not. An address where something answered with
another certificate says "Answered with another key": the app sends nothing
there and uses another address. Swipe left to remove an address that is
neither preferred nor in use.

If you reach the computer through a router's port forward, tap **Add
address** and type the router's address and port (for example
`100.101.1.1:7777`), or put it in `web.advertise` on the computer
([remote-access.md](remote-access.md#through-a-router)). The app keeps an
address only after it answers with this computer's certificate. Use an IP
address, not a `.ts.net` name.

The certificate renews itself every year. The app learns the next one in
advance, so nothing changes for you; only a phone that was not used for the
whole month before the renewal says the computer "renewed its security
certificate while this phone was away" and asks you to scan again.

If the app says **Please scan again**, the phone was removed on the
computer. Show a new code and scan it.

If it says **Not verified**, something on this network answered with a
different certificate, so the app sent nothing. That happens on some hotel
or office networks, and after sheepdog was reinstalled or **Reset pairing**
was used on the computer. Tap **Try again** on another network. If you
reset the computer, scan its new code. If you did neither, do not continue
on that network.

On the same Wi-Fi this just works. Away from home, see
[remote-access.md](remote-access.md) (Tailscale, then pair again).

### Several computers

Each computer runs its own sheepdog, with its own voice, orchestrator and
conversation. To add one, run `sheepdog pair` on it and tap ⋯ ▸ Settings ▸
**Add a computer**. Scanning a computer you already paired updates it
instead of adding it twice.

- The voice talks to one computer at a time, the one you picked last (at
  first, the one you paired first). The app never switches on its own.
  To switch, tap the capsule's name ▸ **Talk to**, or tap **Talk to Home
  Mac** on a question. On iPad, ⌘K moves to the next computer. The voice
  never talks about the other computers.
- The Agents page has one section per computer in the order you paired
  them. Tapping a computer's name expands or collapses its agents. A
  waveform after the name marks the computer the voice talks to; it turns
  grey while that computer is offline or after you end the voice session.
  A computer that does not answer shows one row with **Retry**.
- A question from another computer floats under the current one's,
  labelled "Home Mac · blog". Tapping an answer sends it to that computer.
- Notifications from another computer carry its name.
- Settings ▸ **Computers** lists them. A computer's page renames it on this
  phone, switches to it, and removes it.

With one computer there is no Talk to, and the capsule says "Sheepdog".
The Agents page, iPad sidebar and iPad All agents still name the computer
in a header, also while it connects, has no agents or is offline. With one
computer the name does not fold, and **Add a computer** ends the list (on iPad, in
the sidebar; in the demo, **Pair your computer**). Every header shows the computer's summary
("5 agents · 1 waiting") and, for a Mac whose Screen Sharing the app has
found, a **Show screen** button ([Show screen](#show-screen-mac)).

### Agents on other machines

If a Mac runs herdr-core with machines added via `hc machine add`, agents on
those machines appear in the conversation, the Agents list and the live agent
window alongside agents on that Mac. Features that use a local folder on that
Mac — Spaces, **Open shell here**, **Files**, **Changes** and **📎 Attach** —
are unavailable for remote agents because their folders live on the other
machine (remote-only spaces and **Open shell here** are omitted; tapping
**Files**, **Changes** or **📎 Attach** reports that there is no local folder).
See also [Agents on other machines](desktop.md#agents-on-other-machines) for the
Mac panel.

## What it does

- **The main screen.** At the top, **Conversation | Agents** (the badge
  counts the agents waiting on you), a flag button (**Mark this moment**),
  **+** (New agent, New factory project, New shell) and **⋯** (Spaces,
  Settings). Hands-free, you can also start a fresh conversation by saying
  *"new conversation"* or *"start over"* and confirming within 20 seconds
  with *"yes, start over"* or *"confirm reset"*.
- **Voice.** The capsule at the bottom holds the microphone, the orb, the
  voice's name and status, and the keyboard. Talk to the voice; the mic
  button turns off only the microphone. While the voice talks or thinks,
  the orb wears a small stop badge: tap it to stop. Tap the name for the
  voice menu: the connection (tap it for the details and Health), Manage
  computers…, **New conversation** (on iPad also ↺ above the
  conversation), **Stop** (stops the voice talking or thinking, whatever
  the orb shows) and **End voice session** (your agents keep working). After
  you end it the capsule says "Not talking": tap the orange orb to start
  again; agents, typing and answering keep working. "Hold to talk" is an
  option. The keyboard turns the capsule into a text field
  when you cannot talk; the orb on its left goes back to voice.
- **The conversation.** What you and the voice said, the questions agents
  ask and what agents did. Three or more agent updates in a row fold into
  one "N agent updates" row (it shows the newest two; tap to open it).
  - You are a bubble on the right (a "Typed" caption if you typed it), the
    voice a bubble on the left; nothing else in the list is a bubble. What
    agents did are full-width lines with a round icon: blue for news (the
    moon for what came while you were away), green for an answer you
    approved, grey for one you declined or that closed by itself. Lines in
    a row share one card. An open question is one line, "Codex asked —
    answer below"; you answer on the card above the voice bar. At the
    largest text sizes that card is a bar, "Codex asked" and **Answer**,
    that opens the question. Day headings mark the start of each day in the
    list.
  - Updates that came while no phone was listening read "While you were
    away · …" and fold into the same row ("6 updates while you were
    away"). That row has a **Catch me up** button: it asks the
    orchestrator what you missed, the same as typing it, and says
    "Asking…" until the voice starts to answer.
  - A question that has ended is one line, for example "Codex's question
    (allow Computer Use to use Finder) — closed", or the answer you gave.
    Tap the line for the whole question, how it ended and what the voice
    said about it. Until the computer says why, a closed question reads "It
    was closed on the computer."
  - The orchestrator's reply sits under the voice's bubble as **Details**.
    When it suggests next steps ("Yes, start the logging", "Not yet"), tap
    one to send it: it is the same as typing those words, and it shows as
    your typed line. Only the newest reply you have not answered has
    buttons. Once you reply, or the conversation moves on (a newer reply,
    a new conversation, a restart, another computer), its suggestions turn
    into plain text, with the one you chose ticked.
  - "Talking to Work Mac" marks where you switched computers. If a
    computer's own name looks like a machine ID ("M944QD4VY"), pairing
    suggests a name you can edit.
  - "Sheepdog restarted" marks a restart of the daemon. "Voice restarted —
    it may not remember the last minute" appears only when the voice
    reconnected within five minutes of something said; other reconnects
    stay out of the list.
  - Audio changes are not in the list either. A small glyph after the
    status in the voice bar shows where the sound goes (speaker,
    headphones, car); a banner appears for what needs your tap ("Tap the
    orb to resume", the voice being off, audio stopped).

  For a bug report, tap the flag button (**Mark this moment**) at the top
  right right after something goes wrong: it asks "What went wrong?" (optional)
  and records a 30-second diagnostic snapshot (`user.feedback`) in the
  daemon's event log (`sheepdog dev feedback` lists them). You can also turn on
  **Settings ▸ Health ▸ Show technical events**:
  every row comes back with its original text, the exact time and a
  three-letter code (DLG, ASK, UPD, CTX, SYS) in a gutter, plumbing in
  monospaced grey, a "Technical events shown" tag marks the page, and a long press on a row copies its
  raw JSON. The phone's own audio notices are also written to the system
  log.
- **Approvals.** A card shows who is asking, the command and one button per
  option. Tap an answer or say it.
- **Agents.** The cards sit under **Needs you**, **Working** and **Done**
  (an empty section is left out). Pinned agents come first in their
  section, and in Done the ones that finished something you have not looked
  at yet come before the rest, with a bold name (read names are regular). Opening an agent's
  window, or expanding its card, marks it seen; **Mark as unread** (on the
  card's buttons and its long-press menu) marks it unread again, and **Pin
  to top** keeps an agent first in its section. An expanded card has one
  row: **Pin to top · Mark as unread · Files**; a waiting card has the same
  in its long-press menu. They work on every computer's agents: each goes
  to that agent's own computer, and the voice stays where it is (on
  another computer, expanding the card marks it seen; its window does not
  yet). Seen state
  and pins are shared with Herdr on a core backend; on the original herdr
  they are kept on that computer only, and the card says so. A computer
  that predates this shows the same sections without unread state or pins,
  and its expanded cards say "These actions need a newer sheepdog on
  <computer>". The badge on the tab counts the
  agents that need you, never the unread ones. One compact card per agent: its state and for how long, and
  what it works on. Tap a card for the details (the last result, what the
  agent last wrote, the files it touched, the last question it was asked
  and your answer, its space). Every waiting agent shows its question and
  the agent's own answers as buttons, so you can answer any of them, not
  only the one the voice is on. The round button opens the agent's window
  (below). **+ ▸ New agent** takes two steps. **Where:** one of the
  spaces herdr has open (with the agents already in it), or a folder in
  `supervisor.project_roots`; a folder that already has a space adds the
  agent there, and only one with none opens a new space (a new worktree
  always does). **Choose another folder…** opens the folder picker (below).
  **Which agent:** the
  coding agents installed on your computer (Claude Code, Codex, agy and
  the others herdr knows), **New worktree** (off; it gives the agent its
  own branch and folder, and is hidden when the folder is not a git
  repository), and an optional first prompt. Start waits until the agent
  is ready, then opens its window. If it does not start, the sheet says
  why (not installed, not a git repository, the branch is checked out
  elsewhere, it took too long) and, when a pane was left open, offers
  **Open the pane**.
- **The folder picker** (New agent, New space and New shell, "Choose
  another folder…") starts at the project roots of your computer
  (`supervisor.project_roots`) and lists the folders inside, one level at a
  time, marked **repo** (a git checkout) or **space**; hidden folders are
  left out and Up never goes above a root. New agent and New space need a
  folder inside a root; a shell may open in a root itself. Paste or type a
  path to open that folder first: a path outside your project folders gets
  "That path is outside your project folders", whether it exists or not.
  **New folder here** (at a root or inside one) makes an empty folder: a
  name without / or \, not starting with a dot. If macOS has not let
  sheepdog read a folder, the picker says so with **Retry**. With a
  sheepdog older than the picker, New agent's Choose another folder… asks
  you to type the full path instead, and Spaces and New shell do not offer
  it.
- **Spaces.** ⋯ ▸ **Spaces** lists herdr's spaces on your computer (a
  folder with its agents and shells), each with its branch and how its
  agents are doing. Swipe one to **Rename** or **Close** it, or tap **+**
  to open a space in a project folder that has none, or **+ ▸ Choose
  another folder…** to pick one in the folder picker. Close asks first,
  names what will stop, and waits until no agent there is working or
  waiting on you. A space's page has **Files** (the read-only file browser
  for that folder) and **Changes** (its git diff), and lists its agents (tap
  one for its window), its **worktrees** (⋯ opens one as its own space; a
  worktree space can be removed, and a checkout with uncommitted changes
  asks a second time) and its **wrap-up commands**, such as "Run tests ·
  `npm test`": tap one to run it in a new tab of that space on your
  computer, swipe to **Edit** or **Delete**, **Run a command…** for a
  one-off command, or **Save a command…**. Commands are saved on your
  computer and need the phone shell to be on. An agent's space also opens
  from its expanded card (**Space · webapp ›**, or **Open space** in the
  card's long-press menu): Spaces opens on that space's page, and Back goes
  to the list. This works for the computer the voice is on; on another
  computer, or with a sheepdog too old for Spaces, the space is plain text.
- **Agent window.** "Open window" on an agent shows its live terminal,
  sized to the phone, in the agent's own colours. While the window is open
  the agent's pane on your computer takes the phone's size; it goes back
  when you leave the window or the app goes to the background.
  - **Pinch** to change the text size (⋯ ▸ Reset text size undoes it).
    **Drag** to scroll back through the output, and **Latest** returns to
    the bottom. A **tap** clicks, for programs that use the mouse. With
    herdr-core, dragging scrolls only programs that use the mouse (Codex,
    Claude Code's full-screen mode); herdr-core keeps no scrollback to
    scroll for the others.
    **Long-press** selects text to copy; ⋯ ▸ Copy screen copies all of it.
  - The keys under the terminal send esc, tab, the arrows and return
    straight to the agent. Control-C is at the top of **···** (More keys),
    under Interrupt, and goes at once; esc already stops Claude and Codex.
    In a shell window control-C sits on the bar. **⌨︎** types straight into
    the terminal with the phone's keyboard, dictation and input methods
    included, with **⌃**, which holds Control for the next key. **···** has
    the rest: Ctrl and Alt for the next key,
    shift-tab, the arrows, Home, End, Page up and down, y, n, the digits,
    F1–F12, and your **snippets** (saved text: a tap puts it in the field,
    or types it in typing mode; swipe to delete).
  - The field below sends a prompt, the same as saying it (up to 64 KB, so
    a pasted log arrives whole). With the field empty while the agent
    works, its button is **Stop**, which ends the current turn. When the
    agent asks for approval, the approval card is there too.
  - ⋯ ▸ **Rename**, **Stop current turn** and **Close agent** (it asks,
    naming the agent; the session ends and its pane closes on your
    computer). These, and New agent, need an up-to-date sheepdog.
  - **Another device has control** means another phone or iPad has this
    window open. You can watch; Take over (it asks first) moves control to
    this phone.
  - ⋯ ▸ Switch agent opens another agent's window in place. It lists the
    agents by name, so nothing moves while you pick.
  - **📎 Attach** (beside the prompt field) sends a photo, a camera shot,
    a file or a copied image to your computer, up to 20 MB (images, text
    and PDF). Its path on the computer goes into the prompt, and the agent
    reads it from there. The file stays on your computer and is deleted
    after 7 days ([privacy.md](privacy.md)).
  - **⋯ ▸ Changes** lists the files the agent changed in its folder, with
    lines added and removed; tap one for its diff. It only shows changes
    and never edits anything. "No repository" means the agent's folder is
    not a git repository.
  - Set `web.files = false` on the computer to hide Files; Changes stays available.
  - **⋯ ▸ Files** (and **Files** on a space's page) opens a read-only browser
    for the agent's or space's folder; it never changes a file. Folders come
    first, then files by name or modified date, with a path bar to step back
    up and a file-name search (which skips `.git`, `node_modules` and hidden
    names). Tap a file to read it: Markdown with a **Raw** toggle, text and
    code with line numbers, and images with pinch-to-zoom (SVG is shown as
    text so the app never runs active content; other binary files show only
    their size and date). On iPad the list and the file sit side by side.
    - **Hidden for safety.** Because a phone can be lost, a safety rail in the
      daemon hides common secret and key names, such as `.env`, `.ssh`,
      `.git` and key files: they aren't listed, searched or read, and the
      screen says how many are hidden. Only regular files inside a project
      folder can be read; symlinks that leave the folder are marked blocked,
      folders with a hidden name on their own path say "Hidden for safety",
      and your home folder and sheepdog's data folder say they cannot be
      opened.
    - **Limits.** A folder shows up to 2,000 entries (reading at most 20,000
      names), search returns up to 200 matches (across 20,000 entries or 2
      seconds), text files show the first 1 MiB before marking the rest
      truncated, and images are served up to 16 MiB. Needs a daemon with the
      file browser; an older daemon hides the button.
  - **⋯ ▸ Show screen** opens the screen of the Mac the agent runs on, the
    same way as that computer's own Show screen in Settings, and Done brings
    you back to the agent. It appears once Settings (with several
    computers, that computer's page) has found the Mac's Screen Sharing ([Show screen](#show-screen-mac)). An
    agent on a machine added to herdr-core, a Linux computer and the demo have
    no such item, and neither does an agent in its own iPad window.
  - **⋯ ▸ Open shell here** opens a plain shell in the agent's folder,
    titled "Shell · folder". It has the same terminal and keys, no prompt
    field, and starts in typing mode. **+ ▸ New shell** first asks where:
    your spaces, with the one you were last in first (marked Default), or
    **Choose another folder…** (the folder picker, where a project root
    itself is allowed). One tap opens the shell. It opens on the computer
    the voice is on. With a sheepdog too old for spaces it opens in your
    first project folder at once. Each folder has one shell, which the app
    reuses. On your computer it opens beside the work in that folder:
    [herdr-tui](https://github.com/herdrdev/herdr) puts it in its "phone
    shell" workspace, while herdr-core adds
    a tab to the folder's existing space or opens a new space. Leaving the
    window keeps the shell running, and ⋯ ▸ **Close shell** ends it (it
    asks first).
    - The shell is on unless **Shell from your phone** is turned off on
      your computer's setup page
      ([remote-access.md](remote-access.md#the-phone-shell)).
    - Where it is off, + ▸ New shell is greyed out, and Settings says
      why. The shell opens only in your project folders
      (`supervisor.project_roots`) or an agent's own folder.
  - The live window needs herdr-tui 0.9.2 or newer, or herdr-core, and an up-to-date sheepdog
    on your computer. Otherwise the window is a snapshot of the screen that
    refreshes every few seconds (in colour with an up-to-date sheepdog), and
    it says so. "herdr is not running"
    means sheepdog cannot reach the backend: start it on your computer, then
    tap Try again.
- **Factory projects.** Start a new project from **+ ▸ New factory project**:
  pick a git repository folder sheepdog knows on your computer (folders that
  are already a project cannot be picked again), say what you want in a
  sentence, and press **Start**. There is nothing to set up first: the project
  starts with your computer's default settings, and its coordinator talks the
  rest over with you. (To start with other models, use
  [the factory page](factory.md#start-a-project-from-factory) on your
  computer.) Sheepdog checks the folder by itself, and only what stops the
  project shows. Any failing start check shows its fix with **Copy** for
  terminal commands and keeps Start off until **Check again** passes; once
  started, the project opens in its coordinator's terminal, and the
  coordinator waits for you to
  [say start](factory.md#the-coordinator-asks-before-it-starts). Open a
  running project in **Agents** and you are in its coordinator's live
  terminal: type there to ask or tell it
  something. It keeps Esc, Control-C and raw typing, and leaves out the agent
  menu, **Stop** and **Attach**. On iPad the voice capsule moves to the
  foot of the sidebar beside it, or is hidden with the sidebar (the voice
  goes on). Words you have not sent stay until you leave the
  project's page. The line above the terminal shows the one
  thing to know: how many questions wait for you, a problem, or how the tasks
  are going. It is amber when there is something for you to do. Tap it to
  answer the questions; typing in the terminal does not answer them. Without
  a question it opens the **Board**, which is also one tap away at the top.
  The Board has the project's tasks, open questions, and the **Stop**,
  **Resume**, **New goal** or **Reopen with a new goal** controls. It is the
  page itself while there is no terminal: the project is stopped or finished,
  its coordinator is starting, or your computer cannot be reached.
  (A finished project needs a new goal to reopen;
  start-check failures on **Resume**, **New goal** and **Reopen** show each
  check and its fix, with **Copy** for terminal commands.) Each task has one
  line under its title: who works on it and for how long, or what it waits
  for. An amber heading means it waits for you; a blocked task is gray, because
  it waits for the coordinator or a worker. Tasks that have not started are
  folded under **not started**, which is open when no other task is under way,
  and finished ones under **done**, the newest first. Tap any task to open its
  read-only task view with its steps, live run, review rounds, last decision
  and brief (worker and reviewer terminals are not opened on the phone). With two or more tasks, tap **Graph** to see over the whole screen
  which task waits for which: choose **Not done**, **Working** or **All**,
  drag and pinch, tap **Fit** to see everything, and tap a task to follow its
  lines, then **Open task**. The voice goes on; tap **Close** to come back.
- **Factory settings.** Tap **Settings** on a project's Board (running,
  stopped or finished). The page shows the few settings that matter most,
  each with what it does under its name, then the models for each role.
  **More settings** has the rest, and its closed **Engine** fold the
  factory's own timers and retries, which you rarely need. A setting you
  changed says so, with its default and **Back to the default**. (A sheepdog
  too old to explain its settings shows a shorter list under their old names,
  with the rest under **All settings**.) Every change is read back to you
  first (**Save** or **Keep current**), never applied directly. When you propose a
  model list, the daemon checks that the role can launch each CLI and that
  it is installed and signed in (and keeps reviewers distinct from the
  worker when it starts them).
- **Cards.** Ask for a list or the details ("show me the failing tests",
  "show me what auth is asking") while the app is open on the conversation,
  and the orchestrator puts them on your screen: a card with a table, a
  list, an agent's screen or a way into its window. It opens once by
  itself and stays in the conversation, so a tap opens it again. A card
  only shows things; you still answer approvals on the approval card. With
  the phone locked or the app in the background, the voice says it
  instead. With another screen open (the Agents pane, an agent window), a
  small "Card: ..." label shows at the top for a few seconds without
  taking the keyboard; tap it to open the card, which stays in the
  conversation either way.
  Needs a daemon new enough to send cards; the demo's "Show me the agents"
  shows one.
- **Settings** (⋯ ▸ Settings) has three parts. **Computer:** your computer
  with how the phone reaches it (tap it for the connection), and what
  belongs to that computer: Models, Languages, and the shell's state.
  **This phone:** Voice (microphone mode, hold to talk, keep listening
  with the screen locked), Notifications, Privacy, and (when paired with
  more than one Mac) Computers. **Help:** Diagnostics and
  About. **Try the demo** is at the bottom.
- **Settings, Models.** Switch the voice and the orchestrator
  ([models.md](models.md)). **Settings, Languages** sets the languages you
  speak, most preferred first. **herdr** switches the computer between
  herdr-tui (`tui`) and herdr-core (`core`) when the other one is running,
  after confirming.
- **Update notice.** When the daemon knows of a newer sheepdog, the top of
  Settings and a banner on the main screen say so, with an **Update**
  button. It does what `sheepdog update` does on the computer: the daemon
  installs the release the way sheepdog was installed (Sheepdog.app too
  when Homebrew installed it) and restarts straight away
  ([quick-start.md](quick-start.md#update)). The notice says "Installing…"
  until the daemon is back on the new version; if the install fails, it
  shows the daemon's error and **Try again**. A daemon run from a source
  checkout shows the command to run instead. There is no notice when the
  daemon is up to date, has `update.check` off, or is too old to report
  updates.
- **Live Activity.** While a voice session runs, the lock screen shows what
  the voice is doing, up to three agents waiting for an answer with their
  questions, and how many agents are working and done. Tap an agent to open
  its window; **Mute** and **End** work without opening the app (ending the
  voice session leaves your agents working). With **Hold to talk** on, the
  lock screen cannot hold a button, so the mic button becomes tap to talk:
  the banner says "Tap to talk"; tap once to start talking ("Talking — tap
  to send"), tap again to send. A tap you forget closes and sends by itself
  after 60 seconds. The Dynamic Island works the same way. The banner starts and ends with the voice
  session. The app updates it while it runs; when the app has been away
  for half a minute (the phone locked with the voice paused, or the app
  closed), your computer keeps it current through the same push service as
  notifications, with the agents' names and questions encrypted for your
  phone. A banner nothing has updated for a while dims and says "May have
  ended". Turn it off in
  iOS Settings ▸ Sheepdog ▸ Live Activities.
- **Earbud remote.** Play/pause on earbuds or AirPods mutes and unmutes the
  microphone; next track stops what is in flight.
- **Siri, Shortcuts, Action Button, Control Center.** "Talk to Sheepdog"
  starts a session, and a Control Center or Lock Screen control opens the
  app to talk.

## On iPad

The same app, with the room an iPad has. In Slide Over or a narrow split
it looks exactly like the iPhone app.

- **Sidebar:** Conversation, All agents (with how many are waiting), active
  factory projects, then your agents under their spaces (on the computer the
  voice is on, tap a space's name to open its page in Spaces). A waiting agent shows
  a hand and "waiting"; the others show how long they have been in their state.
  Tapping a factory project opens it directly (even on another computer,
  without moving the voice).
- **Detail:** an agent's window (terminal, its question above the keys,
  the keys and a composer), a factory project (its coordinator's terminal with the Board beside it, or in a
  narrow window the Board one tap away; the Board has the dependency graph
  under its tasks, or beside them when there is room; in the graph, choose Not done, Working or
  All, tap a task to follow its lines, tap it again to open its details, and
  tap the arrows in the corner to see the graph over the whole screen),
  the Conversation in a centred column, or **All agents**: every factory
  project head and agent as a card in two columns (with **Stopped** and
  collapsed **Done** for finished projects), the filters All, Waiting and
  Working, and Expand all. Expanded cards also list up to three earlier
  messages.
- **The voice capsule** floats at the bottom centre of the detail, as on
  the iPhone, and moves aside when the sidebar shows. The keyboard button
  turns it into the text field. Beside an agent's terminal, or a page such
  as a task or a shell, it waits at the foot of the sidebar instead, so
  nothing covers the terminal's keys. The orb, mute and the name's menu
  (New conversation, Stop, End voice session) work as anywhere else.
  It has no keyboard button there (the keyboard is the terminal's). Hide
  the sidebar for a clean view without it.
- **Portrait:** the sidebar hides; tap the sidebar button to slide it
  over, and the capsule stays centred in what is left (beside a terminal
  it shows at the foot of the slid-over sidebar while that is open).
- **Two agents side by side:** tap the split button in an agent's header
  and pick another agent (listed by name), or drag an agent from the sidebar onto the
  window. In portrait the two stack. Each has its own question, keys and
  composer; the one you used last has a dark line on top. Drag the line
  between them to share the room; ✕ closes one. A new agent opens beside
  the one you are looking at.
- **Several windows:** an agent's ⋯ ▸ **Open in New Window** gives it a
  window of its own (Split View, Stage Manager). There is still one voice
  session: the first window holds the audio; another window's capsule says
  "In another window" and **Use here** moves the session to it.
- **Keyboard:** ⌘N new agent, ⌘1 to ⌘9 jump to the agents in sidebar
  order, ⌘K switches to the next computer, ⌘⇧M mute or unmute, and ⌘↩
  starts the agent in New agent. Hold ⌘ to see the list.

## Show screen (Mac)

For a Mac that sheepdog runs on, **Show
screen** on the computer's page, or the screen button in its header on the
Agents page, shows that Mac's screen on the phone and lets
you tap, type and scroll, for what a terminal cannot show (a macOS dialog, a
browser sign-in). It uses the Mac's built-in Screen Sharing, so the Mac needs no
sheepdog update. The screen goes straight from the Mac to the phone and never to
an AI service ([privacy.md](privacy.md#the-iphone-app)).

### What the Mac needs

- **Screen Sharing** is on: System Settings, General, Sharing, Screen Sharing.
  Allow the Mac account you will sign in with.
- **High Performance** is the only mode: a sharper picture and a screen sized to
  your phone. It needs an Apple silicon Mac with macOS 14 or later, and a direct
  path from the phone to the Mac that lets UDP 5900 to 5902 through (home Wi-Fi,
  or Tailscale when it connects directly, not through a relay).
- There is no lower-quality fallback. When High Performance cannot start, the
  app says why and how to fix it (see below).

### How the row appears

The app looks for Screen Sharing itself: when a computer's page opens, and when
a computer connects over your local network, it checks port 5900 of the
address the app reached it on, in the background (at most once a minute) and reads only the version
the Mac announces. A Mac reached only over Tailscale is checked from its page. **Show screen** appears once a Mac has
answered as Apple's Screen Sharing. A Linux computer, or a Mac with Screen
Sharing off, shows no row and no message. A Mac that is asleep or away keeps its
row, so you can still tap it and see why it does not answer. The demo has no
row.

### The first time

The first tap explains what the Mac needs. Then you enter the Mac account's name
and password (the ones you sign in to the Mac with).

- **Remember on this iPhone** is on by default. The password is saved only in
  this device's Keychain, never synced, and opened with Face ID or your
  passcode on every connection. The account name is shown only after Face ID
  too. **Forget password** on the computer's Screen sign-in page deletes it.
- With **Remember** off, or on a device with no passcode (Remember is then
  dimmed), the password stays in memory for one session and the app asks again
  next time.
- The password is saved once the Mac accepts it. If the Keychain cannot save it,
  the session's details say so, and the app asks for it next time.
- The password goes only to your Mac, encrypted, to sign in. The app requires
  Apple's secure sign-in, which also proves the Mac is the one you meant; a Mac
  that offers no such sign-in is refused, with no "connect anyway".

If someone else is signed in at the Mac, the app signs you in as yourself. It
does not yet ask to share their screen.

### In a session

The Mac's screen takes over the phone's screen. A toolbar over it has **Done**,
a badge that names the input (**Touch** or **Trackpad**), a keyboard button and
**More**. It hides after 4 seconds; tap the thin handle or swipe down to bring
it back. With VoiceOver on, it stays.

Tap the badge to switch between **Touch** and **Trackpad**, to turn **Fill
screen** on or off, or to show or hide the session details (High Performance,
the codec, the size and the encryption; they also show for a few seconds when a
session starts). Each Mac starts in Touch with Fill screen off: the Mac's screen
keeps clear of the camera and the home indicator, with black bands around it.
With Fill screen on, the Mac's screen is resized to the whole screen, under the
camera too; the toolbar stays where you can reach it. The app remembers both
choices for each Mac, on this device only, and forgets them when you remove the
computer. After a switch, a short note
says what the gestures do (VoiceOver reads it instead).

The Mac's screen is resized to the shape of your phone, so text is readable
without zooming. Rotating the phone or changing the window size asks the Mac for
a new size once, after the window has stopped moving. The keyboard never resizes
the screen: the picture moves up so the text cursor stays visible.

| Gesture | Touch | Trackpad |
|---|---|---|
| Tap | Click where your finger is | Click at the pointer |
| Double tap | Double click | Double click |
| Touch and hold, lift | Right-click | Right-click at the pointer |
| Two-finger tap | Right-click | Right-click at the pointer |
| Touch and hold, then move | Drag | Drag |
| Tap, then touch again at once and move | Moves the pointer, no drag | Drag (the tap has already clicked) |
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

When you leave the app, the session pauses (one still connecting, once it connects).
Back within 60 seconds, it carries on. After that, or if the connection dropped
meanwhile, it reconnects once, behind Face ID. Changing the iPhone's clock does
not change how long you were away. If the network drops during a session, the
app retries once, quietly, without asking for Face ID again.

**Mac sound.** To hear the Mac, turn on **Mac sound** in **More**. It is
off each time you connect, and stays on when the app reconnects by itself after
a short drop. It plays only while the voice is off: when you tap the orb, Mac
sound stops so the voice can hear you, and it comes back by itself when you end
the voice. It plays even with the silent switch on, so mind where you turn it
on, and it stops when you leave the app. If you hear nothing, check the Mac's
volume, and end any call on this device: Mac sound cannot play during one.

**Clipboard.** **More** ▸ **Clipboard, keys and shortcuts** has two rows for text.
**Paste to Mac** (the system Paste button) replaces the Mac's clipboard with the
text you copied on this device, then pastes it where the Mac's cursor is; iOS
asks no "Allow Paste" question. **Copy from Mac** copies the text on the Mac's
clipboard to this device only, not to your other devices: copy on the Mac first.
It is slow when the Mac's clipboard holds a large picture, and says so when the
Mac's clipboard has no text. Nothing moves between the two clipboards unless you
tap one of these rows.

### When it does not connect

Every failure is a page with the reason and the fix.

| The page says | Fix |
|---|---|
| Wrong password | Use the Mac account's own password, then **Try again**. |
| Screen Sharing is off | On the Mac: System Settings, General, Sharing, Screen Sharing. **Show me how** has the steps. |
| Can't reach the Mac | Put the phone and the Mac on the same Wi-Fi, or on Tailscale on both. A Mac that does not answer may be asleep: wake it, and allow Wake for network access in the Mac's settings. An address that does not answer at all can take up to 30 seconds to give up. |
| High Performance didn't start | The Mac needs Apple silicon and macOS 14 or later; if it has both, allow UDP 5900 to 5902 to the Mac. |
| The picture can't get through | Check the Mac's firewall for UDP 5900 to 5902. Over Tailscale the path must be direct: a relayed path is slow and can lose the picture. |
| Busy | Another viewer holds the Mac; try again when they are done. |
| Not a Mac's Screen Sharing | Show screen works for a Mac only. |
| The Mac turned the connection away | In the Mac's Screen Sharing options, allow the account you signed in with. |
| No safe sign-in offered, or the Mac might not be the one you meant | The app will not send your password to a Mac it cannot verify. Check you are on your own network. |
| Local Network is off | iOS Settings, Sheepdog, Local Network on. |
| Stopped halfway | Try again; if it repeats, restart Screen Sharing on the Mac. |
| Ended on the Mac | The person at the Mac ended the session. **Connect again**. |

## AI services and your consent

The first time you start a real voice session or send a typed line, the app asks
once: your voice and words go to your own computer, and from there to the AI
voice and answer services you set up on it (for example Google Gemini, DeepSeek
or OpenAI). The app's developer never sees your voice, text, photos or screens; the push relay only forwards notifications to Apple and cannot read them (see [Phone notifications](privacy.md#phone-notifications)). Tap **Agree** to go on, or
**Learn more** for the [privacy policy](privacy.md#ai-services). The demo never asks.

To take it back, open Settings, **Privacy**, and turn off **Send to AI
services**. A running voice session ends, and the app starts no voice session
and sends no typed line until you agree again (turn the switch on, or tap
**Turn it back on** on the screen the app shows). Your agents keep working.

## Notifications

**Mute a space.** ⋯ ▸ **Spaces**, then swipe a space right (or long-press it,
or open it and tap **Mute notifications**) and choose **For 1 hour**,
**Until tomorrow morning** (08:00 on your phone's clock) or **Until I turn
them back on**. Sheepdog then sends no alert and says nothing about that
space, but nothing is hidden: its agents, whether they are unread and their
questions still show (a question in a muted space is marked and answered by
tap), and the voice still answers when you ask. A muted space shows a
crossed bell. A computer without this feature does not show the controls.

When an agent needs you, the daemon sends a time-sensitive notification through
Apple's push service, even if the app is closed. **Approve** and **Decline**
work from it (both need your passcode); tapping it opens that agent. A factory
question has no Approve or Decline on the notification: tap it to open the card
and pick an option, or say the option.

Apple only delivers a notification sent with the push key of the team that
publishes the app, so there are three ways to set this up (`push.mode` in
[CONFIG.md](../CONFIG.md)):

1. **The shared relay (the default, nothing to set up).** The daemon sends
   each notification through sheepdog's push relay, which holds the App
   Store app's key. The content is end-to-end encrypted: the daemon gives
   your phone its own key when the phone registers, and encrypts every
   notification with it. The relay sees your phone's push token, when a
   notification is sent, its size and its kind (approval, blocked, done),
   never the agent, the text or the options
   ([privacy.md](privacy.md), "Phone notifications").
2. **Your own key, with an app you build yourself.** Build the app under
   your own Apple team, create an APNs key, put it in `[push.apns]` and the
   daemon talks to Apple directly; no relay is involved. With all four
   `[push.apns]` values set and `push.mode` unset, this is what the daemon
   uses.
3. **Your own relay.** Deploy `relay/` to your own Cloudflare account with
   your own Apple key and point `push.relay.url` at it
   ([relay/README.md](../relay/README.md)). This keeps a self-built app's
   key off your computer, or serves several computers from one key.

`sheepdog doctor`'s `push` line shows the mode and whether the relay
answers. `push.mode = "off"` turns notifications off. Without them the app
still works while it is open and connected, with the Live Activity and the
earbud remote, but nothing arrives while it is closed. The architecture is
in [dev/reference/push.md](../dev/reference/push.md).

## Troubleshooting

| Symptom | Fix |
|---|---|
| Camera refuses to scan | Allow Camera for Sheepdog in iOS Settings (the app has an **Open Settings** button). |
| This code has expired or was used | Show a new code on the computer and scan it. |
| Offline, Not verified, or Please scan again | [remote-access.md](remote-access.md). |
| No sound from the voice | Check the daemon: `sheepdog status` shows "NOT connected" with the reason ([troubleshooting.md](troubleshooting.md)). |
| Local network prompt dismissed | iOS Settings, Sheepdog, Local Network on. |
| Show screen is missing from a Mac's page | The app has not seen that Mac answer yet: turn Screen Sharing on, wake the Mac, and reopen the page ([Show screen](#show-screen-mac)). |
| App talks but agents are empty | herdr is not running or not reachable: `sheepdog doctor`. |
| New agent or Spaces says "Sheepdog needs access to Documents" (or "waiting for you to allow access") | macOS has not let sheepdog into that folder. On the computer, allow it in System Settings, Privacy & Security, Files and Folders (or answer the prompt on screen), then tap **Retry**. The spaces that did load stay usable. |

Everything the app collects is in [privacy.md](privacy.md).
