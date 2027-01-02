# App screens

**Every screen of the iPhone and iPad app, and what each control does.**

Needs: the Sheepdog app on iOS or iPadOS 26 or later, paired with a computer
([phone.md](phone.md#pair)). Some controls need an up-to-date Sheepdog on that
computer; the app says so where one is missing.

For the everyday tasks, start with [phone.md](phone.md). Below the screens:
[connecting](#setting-up-and-connecting), [notifications](#notifications), the
[iPad layout](#ipad) and [Show screen](#show-screen) in detail.

## Screenshots

Taken on an iPhone 18 Pro and an iPad Air 11-inch, from the app's offline demo
and simulated factory projects.

<table>
  <tr>
    <td align="center" valign="top"><img src="../assets/docs/conversation-iphone.webp" alt="The Conversation view: you approve a command, ask what is going on, and Sheepdog answers" width="240"><br><sub>The conversation</sub></td>
    <td align="center" valign="top"><img src="../assets/docs/agents-iphone.webp" alt="Agents grouped as Needs you, Working and Done" width="240"><br><sub>Agents</sub></td>
    <td align="center" valign="top"><img src="../assets/docs/approval-iphone.webp" alt="An approval card with the command and the two answers" width="240"><br><sub>An approval</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top"><img src="../assets/docs/live-terminal-iphone.webp" alt="An agent's terminal with the keys and the message box" width="240"><br><sub>An agent's window</sub></td>
    <td align="center" valign="top"><img src="../assets/docs/files-iphone.webp" alt="The Files browser for an agent's folder" width="240"><br><sub>Files</sub></td>
    <td align="center" valign="top"><img src="../assets/docs/changes-iphone.webp" alt="A diff, with added and removed lines" width="240"><br><sub>Changes: a diff</sub></td>
  </tr>
</table>

### Factory

<table>
  <tr>
    <td align="center" valign="top"><img src="../assets/docs/factory-overview-iphone.webp" alt="Factory projects beside the agents, each with its goal and progress" width="240"><br><sub>Projects</sub></td>
    <td align="center" valign="top"><img src="../assets/docs/factory-board-iphone.webp" alt="A factory project's board: its progress, the question waiting for you and the working tasks" width="240"><br><sub>Project board</sub></td>
    <td align="center" valign="top"><img src="../assets/docs/factory-task-iphone.webp" alt="One factory task with its steps, the last decision and the brief" width="240"><br><sub>One task</sub></td>
  </tr>
</table>

<p align="center">
  <img src="../assets/docs/factory-board-ipad.webp" alt="On an iPad, the coordinator's terminal with the project's Board beside it" width="720"><br><sub>On iPad: the coordinator's terminal with the Board beside it</sub>
</p>

## The main screen

At the top: **Conversation | Agents** (the badge counts the agents waiting on
you), **+** (New agent, New factory project, New shell) and **⋯** (Spaces,
[Usage](#usage), Settings). A flag button (**Mark this moment**) sits over the top right of the
conversation.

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

**Mark this moment.** Right after something goes wrong, tap the flag button.
Under "What happened?" type a note first if you like, then tap **Paused**,
**Wrong answer** or another tag: the tap saves the mark and closes the sheet
(closing it yourself saves nothing). Your computer records the
mark and a snapshot of the last 30 seconds in its event log, so a bug report
can point to it.

**Technical events.** Settings ▸ Diagnostics ▸ Health ▸ **Show technical events** shows every
row with its original text, the exact time and a three-letter code (DLG, ASK,
UPD, CTX, SYS) in a gutter. A "Technical events shown" tag marks the page, and a
long press on a row copies its raw JSON.

## Approvals

A card shows who is asking, the command and one button per option. Tap an
answer or say it. A card that has just come, or whose content changed, takes no
touch for half a second.

**A change to a file** stands in the card, between the question and the answers, when
Claude Code asks to make it: the file, how many lines come and go, and the first lines.
**See all** opens the whole change with the same answers under it; ✕ closes it and
answers nothing. The web page shows the same.

- **You approve what you saw.** When the agent asks for another change meanwhile, your
  answer sends nothing. The card says so and shows the new change.
- **A file that may hold passwords**, such as `.env`, shows its name and its counts, never
  its lines. In other files, what looks like a key is hidden.
- **"Sheepdog can't see this change here"** stands there for other agents, such as Codex and
  Antigravity, for a file outside the agent's folder, and when two waiting changes look
  alike. Tap **Look in the terminal** to read it there. You answer it as any other
  question: on the card, by voice or with the buttons of the notification.
- **Where something is hidden on purpose**, only a tap on the card approves: in a file that
  may hold passwords, one that is not text, and a change with what looks like a key or with
  characters that cannot be seen. Saying yes does not count then, and the notification has
  no answer buttons.

The question that has waited longest comes first, over all your computers.

**The next one.** When your answer has arrived, the card closes and one line says what
you chose and who needs you next, for example "Next: Shop tests" and "2 waiting". Tap it
to go to that agent and its question. Nothing opens by itself. The line is on the agent's
page, also when you answered under the whole change, and in the conversation, and stays until you tap it, write something or leave the
page; if nobody else waits, it goes after 4 seconds. If the next question is answered on
another device meanwhile, the line names the one after it. It takes no touch for half a
second, so a quick second tap does nothing. Back then leads to where you opened the first
agent, not through the agents before. In a voice call there is no such line.

## Agents

The cards sit under **Needs you**, **Working** and **Done** (an empty section is
left out). One compact card per agent shows its state, for how long, and what it
works on.

- **Order:** pinned agents come first in their section. In Done, the ones that
  finished something you have not looked at yet come first, with a bold name.
- **It stands still under your finger.** While you touch or scroll the list, and for a moment
  after, every card keeps its place and its height; only the words inside go on. New agents and
  questions wait, and one that closed stays there in gray, **Closed**. Then all move at once. When a
  question came meanwhile and its card is not on your screen, **1 needs you** shows at the top:
  tap it to go to the card.
- **Seen and unread:** opening an agent's window, or expanding its card, marks
  it seen. **Mark as unread** marks it unread again. The badge on the tab counts
  the agents that need you, never the unread ones.
- **Where the code stands:** the card and the window of an agent that stopped say it in one
  line: "3 files not committed", "2 commits not on main yet" or "all on main".
  Sheepdog looks when the agent stops and when you open it, only on your computer:
  it compares with what git there fetched last, so a merge on GitHub shows after the
  next fetch. When it cannot be sure it says nothing, for example outside a git
  repository or for an agent on another computer reached through herdr.
- **How far it is:** a working Claude Code agent that keeps a list of steps for itself says
  which one it is at: "3 of 7 · Write the tests". The words are the agent's own. In its chat the
  same line stands under the title; tap it for all steps. An agent that stopped before the end says
  "Stopped at step 5 of 7" there. Your next message makes the list old, so the line goes until the
  agent takes the list up again. There is no line when the agent keeps no list, for other kinds of
  agent, and for a long session that was already running when Sheepdog started, until the agent
  looks at its whole list again. The steps of its sub-agents do not count.
- **Something it started still runs:** a Claude Code agent can be done while a command or a
  sub-agent it started goes on. It then stays under **Working** with an empty blue ring and says
  "Done, 1 still runs". When one failed after the agent was done, the card says "1 command failed"
  until the agent works again. While it works without a list of steps, its card says "2 sub-agents run".
  [Background work](#background-work) on its page shows what it is.
- **At a usage limit** the card says "Limit until 16:10", and "Limit is over" after that time.
  [More on this](#at-a-usage-limit).
- **Its pull request on GitHub** is named beside that: "PR #12: checks running", "2 checks
  failed", "checks passed", "draft" or "merged". In the agent's window, tap it to open it in
  the browser. Sheepdog asks through GitHub's own program `gh`, so install it and sign in with
  `gh auth login` on the computer where the agent runs. It asks when the agent stops and when you
  open it, so open the agent again for news. It can only look, and when it does not know, it
  says nothing: also when the repository's `origin` is not on github.com, or the pull request comes
  from a fork.
- **An expanded card** shows the last result, what the agent last wrote, the
  files it touched, the last question it was asked and your answer, and its
  space, with one row of buttons: **Pin to top · Mark as unread · Files** (**Mark
  as unread** only on a finished agent you have seen). A
  waiting card has the same in its long-press menu. **Read the whole message**
  opens what the agent last wrote in full, with its file paths, for Claude Code,
  Codex, agy and Grok Build on this computer; it shows when that computer's
  Sheepdog is up to date. These work on every computer's agents, and the voice
  stays where it is.
- On herdr-core, seen state and pins are shared with herdr. On herdr-tui they
  are kept on that computer only, and the card says so.
- **Every waiting agent** shows its question and the agent's own answers as
  buttons, so you can answer any of them, not only the one the voice is on.
  When Claude Code takes several answers, each has a box: tick what you want, then
  tap the last button, **Next** or **Submit**. To type an answer of your own there,
  use the agent's terminal.
- **Answer Claude Code in your own words** in the field under the buttons.
  **Your own answer** is there when its question has a row to type on: tap **Send**.
  It is sent as one line of at most 800 characters, and not on herdr-core.
  **Say what to do instead** is there when it asks for permission: **Decline and
  send** answers No, and your words then go as its next message, once it has stopped.
  Until then they wait on [the agent's page](#send-when-done). If something does not
  fit, the card says so and keeps your words; look at the terminal then. When the
  question has gone, they are in the agent's message field. Other agents have no such
  field.
- **The round button** opens the agent's window ([Agent window](#agent-window)).
- **Search agents**, above the cards, finds an agent by its name, title, space or
  folder as you type. From two characters on, **In chats** below lists the agents
  whose chat has the words just as you typed them, big or small letters alike, with a line
  of the newest message that has them; tap one to open its chat. It looks in what
  you and the agent wrote, not in the steps in between, and in a very long chat
  only in the newer part (the last 8 MB of its record). It covers all your
  computers that answer. **In chats** needs an up-to-date Sheepdog on the
  computer; without it only the names are searched.

### Later and Put away

Swipe a card to the left to move it out of the way. Nothing is answered, and no
agent is stopped or closed.

- **Put away** is for a card under **Done**, and for one that says "Done, 1 still runs": what
  runs goes on. The agent is marked as seen. It comes
  back by itself when it works again, needs you or finishes another turn, and with
  **Mark as unread**. A long swipe puts it away at once.
- **Later** is for an agent that waits with a question. Pick **In 1 hour**, **This
  evening** (until 17:00) or **Tomorrow morning**. Until then the question is in no
  count, no reminder and not on the Lock Screen, and the voice does not bring it
  up. At its time it is back under **Needs you** with one notification, marked
  **Back from Later**. It is back earlier when the agent goes on or asks something
  else, such as another change to the same file.
- **Undo** stands at the bottom for 5 seconds, and until your next step with
  VoiceOver.
- The foot of the list has **Later (2)** and **Put away (5)**. Each opens its agents
  with **Bring back**. Tap one to open the agent; you can answer there at any time.
  The search finds them too.
- Other ways: a long press on the card, VoiceOver's actions, ⋯ in the agent's window
  and ⋯ on a question in the conversation.

A touch that moved does not answer a question, also when it ends on a button, here
and under the whole change. A row
that waits at a screen Sheepdog cannot read has no Later, and projects have neither.
Each computer keeps its own list; both need an up-to-date Sheepdog on the computer.

### Open an agent again

**Ended**, below the cards, holds the agents that ended or whose window was closed,
also after a restart of the computer. **Open again** starts the same program in the
same folder and goes on with the same conversation.

- It works for Claude Code and Codex, on the computer that the voice is on, and for
  agents that Sheepdog saw itself: the last 20, for 14 days. One in which nothing was
  said yet is not listed.
- The agent starts with the program's usual settings: a model or other option you
  started it with is not repeated, unless the program remembers it itself.
- If it cannot be opened, the card says why: the folder is gone, the program is not
  installed, or the agent is open already. The folder rule of [New agent](#new-agent)
  holds here too. Sheepdog does not notice a Codex that you opened again yourself
  outside herdr; close that one first.
- **Ended** shows only when the computer runs a Sheepdog that supports it.

### Earlier conversations

**Earlier conversations**, below **Ended**, lists the Claude Code and Codex
conversations on that computer that Sheepdog did not see: from a terminal, or from a
day it did not run. Each row says what it was about, the program, the folder and when
something was last written in it. **Open again** goes on with it in a new herdr window,
as it does for an agent that ended.

- **What it lists:** the newest 30, in your project folders or a folder that is open in
  herdr. What it was about is the title that the program gave it, or the first line you
  wrote, with secrets masked.
- **One that is still open is left out,** so that two programs never write to the same
  conversation: one that an agent in herdr has, one that a Claude Code in another terminal
  has, and any in which something was written in the last 5 minutes. Sheepdog cannot
  see a Codex that is open in another terminal and has done nothing for longer: close
  that one first.
- **Also left out:** sub-agents' conversations, those that another program ran
  (`claude -p`, `codex exec`, a `claude remote-control` session), the factory's in its
  own worktrees, those in which nothing was said, records that are links to another
  place, and other computers.
- It shows only when the computer runs a Sheepdog that supports it.

### Several Claude Code sessions in one terminal

`claude remote-control` runs its sessions below one terminal. Each session has its
own card, in the app and in the [browser](browser.md), with its name, whether it works,
its chat and what it changed.

- **Its name** is the one Claude Code gave it, else the first line of what you first
  wrote in it, else its folder with a few characters of its id.
- **You can look, not type.** Write to a session where you started it. Sheepdog does
  not announce it either: no notification comes when it finishes or asks something,
  and the voice does not know it.
- **Needs you** holds a session that waits for your answer, such as to a permission
  question, and counts it. Its card says: "Waits for you. Answer it where you started
  it."
- **The terminal** has no card of its own then. In a session, **⋯ ▸ Open the terminal
  it runs in** shows it.
- **Running** holds the sessions that Claude Code does not say more about.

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
   not a git repository), **Model**, **Effort**, and an optional first prompt.
   The paper clip beside the prompt adds photos or a file, as in an agent's
   window ([Attach](#agent-window)). It needs an up-to-date Sheepdog on the
   computer. A first prompt you have not sent stays, one for each computer, also
   after you quit the app.

**Model** starts at **Default**, the program's own choice. Claude Code and Codex
also offer a few names, and **Another name** lets you type one for any agent. A
name the program does not know makes the program say so in its window. Your last
choice for each agent is kept on this device. The row shows only when the
computer runs a Sheepdog that supports it.

**Effort** is how hard the model thinks, for Claude Code and Codex. It starts at
**As set on the computer**, which changes nothing. Pick a level to start the
agent with it. Claude Code uses the next lower level when the model does not
have the one you picked. The row shows only when the computer runs a Sheepdog
that supports it.

With Claude Code picked, a line below the agents says what is left of your Claude
subscription and when it is full again: "5 hours: 62% left, full again at 16:10 ·
Week: 81% left, full again on Monday, 9:00". It comes a few seconds after the rest and
can be some minutes old. A limit for one model shows when you pick that model. There is no line when
Claude Code cannot say: it is signed in with an API key, or it is an older version.

With Codex picked, the line says the same of your Codex plan, as of the last answer
Codex got on this computer: "Week: 81% left, full again on Monday, 9:00 · as of 11:20"
when that was an hour ago or more. A limit that is full again since is left out. There is
no line when you have not used Codex lately or it is signed in with an API key.
[Usage](#usage) shows all of them on one page.

A folder outside your project folders works too once it is open in herdr: when
you type one that is not, the answer names the command that opens it.

Start waits until the agent is ready, then opens its window. If it does not
start, the sheet says why (not installed, not a git repository, the branch is
checked out elsewhere, it took too long) and, when a pane was left open, offers
**Open the pane**.

<p align="center">
  <img src="../assets/docs/new-agent-iphone.webp" alt="New agent, step 2: pick the agent, a new worktree and a first prompt" width="240">
</p>

### The folder picker

New agent, New project, New space and New shell use it ("Choose another folder…"). It starts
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
- To mute a space's notifications, see [Notifications](#notifications).

## Agent window

**Open window** on an agent shows its live terminal, sized to the phone, in the
agent's own colours. While the window is open, the agent's pane on your computer
takes the phone's size; it goes back when you leave the window or the app goes
to the background.

- **Pinch** to change the text size (⋯ ▸ Reset text size undoes it). **Drag** to
  scroll back through the output, and **Latest** returns to the bottom. A
  **tap** clicks, for programs that use the mouse. On herdr-core, a program that
  does not use the mouse (Claude Code's classic screen, a shell) is scrolled in
  the app: up to 300 lines from before the window opened, and what came since
  (5,000 lines in all). Turning the phone returns to the bottom and starts from
  the last 300 lines again, and so does coming back to the app.
  Page Up on a hardware keyboard and VoiceOver's three-finger scroll move
  through the same lines. **Long-press** selects
  text to copy; ⋯ ▸ Copy screen copies what is on screen. A **tap on a web
  address** (http or https) shows all of it, with **Open** and **Copy link**.
  Nothing opens before that. An address such as `localhost` is on the computer,
  not on your phone, and the app says so.
- **The keys** under the terminal go straight to the agent. First comes what it can
  do now, each word over the key it presses. While Claude Code works: **Stop**,
  **Background** (the running command goes on behind it) and **Tasks** (shows or hides
  its list). While it waits for you: **Details** (the full transcript, and back), esc
  and **Rewind** (go back to an earlier message; off while there are words in its
  line, which it would delete). Codex has **Stop** while it works, Antigravity
  **Details** when it is done. Then tab, the arrows and return: push the row sideways
  to reach them. Hold an arrow and it repeats. Control-C is at the top of **···**
  (More keys), under Interrupt, and goes at once. In a shell window control-C sits
  on the bar.
- **When the agent asks something**, every key but esc is off until the keys have
  stood still for half a second, also on a keyboard. So a key you meant for the
  terminal never answers a question that has just come.
- **⌨︎** types straight into the terminal with the phone's keyboard, dictation
  and input methods included. **⌃** is Control for the next key; tap it again and it
  stays on, with a line under it, and a third time ends it. It also ends when you stop
  typing or leave the terminal.
- **···** has the rest: Ctrl and Alt, which work the same way, shift-tab, the arrows,
  Home, End, Page up and down, y, n, the digits, F1–F12, and your **snippets**
  (saved text: a tap puts it in the field, or types it in typing mode; swipe to
  delete).
- **The prompt field** sends a prompt, the same as saying it (up to 64 KB, so a
  pasted log arrives whole). What you typed and did not send is still there when
  you come back to that agent, until you quit the app. With the field empty while the agent works, its
  button in the chat is **Stop**, which ends the current turn; over the terminal the
  keys have it. When the agent asks for
  approval, the approval card is there too.
- **Send when done** shows above the field while the agent works and you have typed
  something. Nothing is typed in the terminal yet: your computer keeps the message and
  sends it when the agent is done. [More on this](#send-when-done). The arrow still sends at once.
- **Commands:** type **/** as the first character and the agent's commands show
  above the field, fewer as you type. A tap puts one in the field; you send it
  yourself. After **/model** come a few model names. The list has some useful
  commands of Claude Code and Codex, and your own Claude Code commands and skills
  from your home folder and the agent's folder (not those that are links). Any
  other command works too: type it in full. In Claude Code, `/model` with a name also
  sets the model of new sessions. A command that opens a menu, such as `/usage`, shows
  it in the terminal. The list needs an up-to-date Sheepdog on the computer.
- **⋯ ▸ Model** and **⋯ ▸ Effort**, for Claude Code: pick one and the app types
  `/model` or `/effort` with it, as if you wrote it. It is not sent while the
  agent asks something. The menu does not show what is set now, because Sheepdog
  does not know it. A pick also becomes the setting for new sessions (the effort
  level **max** is for this session only). **auto** goes back to the model's own
  level. Claude Code may ask you to confirm a change; answer in its terminal.
- **Attach** (the paper clip beside the prompt field) sends up to 10 photos, a
  camera shot, a file or a copied image to the agent's computer, up to 20 MB each
  (images, text and PDF). The paths on that computer go into the prompt, and the
  agent reads the files from there. Photos go one by one, in the order you picked
  them. If one fails, the app says which and why; the others stay, and you can
  try again. The files stay on that computer and are deleted after 7 days
  ([privacy.md](privacy.md)).
- **Words you have not sent** stay in the field, also after you quit the app or
  iOS ends it. They are deleted when you send or empty them, when you remove the
  computer, and after 14 days.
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

### Send when done

A message that waits for the agent stands above the field, on all your devices, with a
line that says when it goes. **Edit** puts the words back in the field and nothing
waits any more. **Delete** drops them. **Send now** sends them at once.

- Each agent has one such message. Hold more words and they are added at the end.
- It goes about 3 seconds after the agent is done, as if you had typed it then.
- If the agent stops at a question or an approval, the message waits until you have
  answered and the agent is done. A question that the agent only writes in its answer is
  not seen as one: the message goes.
- It is sent at most once. When nothing could be typed, for example because other words
  stand in the agent's terminal, Sheepdog says so and tries again.
- It no longer goes by itself when you stop the agent, when the agent stops on an error or
  begins another conversation, when Sheepdog was started again (an update does that too),
  after 12 hours, or when it is not sure that the message arrived. The line then says why,
  and you choose **Send now**, **Edit** or **Delete**.
- When the agent ends, the message is deleted with it.
- A photo or file you attached goes along, since the message has its path.
- You need an up-to-date Sheepdog on the computer. The app's demo and a factory coordinator do not have it.

### Background work

What a Claude Code agent started in the background, commands and sub-agents, stands under the
title of its chat: "1 command still runs". When the agent also has a list of steps, both share
the line. Tap it for the list: what runs first, then what ended, with the time. ⋯ ▸ **Background
work** opens it too, also when nothing runs.

- **Tap a command** for the last lines of its output, and a sub-agent for its answer. What runs
  and is on the screen is read again every 5 seconds, and no row changes its place. Nothing is read
  while the list is closed.
- **State not known** means that nobody wrote how it ended, for example because Claude Code was
  closed meanwhile, or that it began 12 hours ago.
- You can only look: to stop something, tell the agent.
- At the largest text sizes the open list has the whole page, and the lines under the title scroll
  away with it.
- It needs an up-to-date Sheepdog on the computer. Other kinds of agent show nothing of it.

### At a usage limit

When the usage limit of your plan stops an agent, a card above the field says so: "Usage limit
until 16:10", and which limit it is when the program said it. The agent does not go on by itself,
also not after that time: write to it. The field stays on, so you can also write earlier, for example
after you changed your plan. Without a time Sheepdog does not know when the limit ends, and **Out of
credit** has none. **Usage** opens [what is left](#usage) on that computer.

### Without a connection

When your computer cannot be reached, you can still read and write.

- **Read.** The Agents page shows the agents as they were last seen, in grey, and a tap opens
  the chat. The line **Offline · as of 14:32** says when that was; **Try now** tries again at
  once. Nothing there can be answered, and the keys and **Stop** are
  off. What you press then is not sent later.
- **Write.** The field stays on. A message you send waits under the chat, pale, with a line
  that says when it goes. **Edit** puts it back in the field, and **Delete** drops it.
- **Keep Sheepdog open.** Messages go only while the app is open, in the order you wrote them,
  as soon as the computer is connected and has said how the agent is. When the agent asks you
  something, they go after your answer.
- **After 10 minutes** a message no longer goes by itself. Sheepdog asks: "Written 25 min ago.
  Send it now?" One tap sends one message.
- **"This may have arrived"** means that no answer came. Look in the chat first. Sheepdog never
  sends a message a second time by itself.
- The buttons under a message take no tap for half a second after they change, so that you
  cannot press the wrong one.
- Commands such as `/compact` and pictures need a connection. So do answers.
- 20 messages can wait for one agent. If the agent closes, you can only copy or delete them,
  on the page that is open.

The phone keeps the last 100 messages of the 20 agents you opened last, without pictures, for
14 days ([privacy.md](privacy.md#the-iphone-app)). If the computer has removed this phone,
nothing of it is shown until you scan the code again.

### View as chat

An agent opens on its conversation, as a chat, for Claude Code, Codex, agy and Grok
Build. **⋯ ▸ View terminal** shows its terminal, and **⋯ ▸ View as chat** goes back.
The app opens the next agent on the one you last chose in this menu.

It opens on the terminal by itself when the agent has no chat, when the chat cannot be
read, or when the agent waits for something that only its terminal can answer.

- What you and the agent wrote is in full, with code, tables and lists. The steps
  in between, such as commands and edits, fold into one line; tap it to see each,
  and tap a step for its command, diff or output. Scroll up for older messages.
- **Pictures** show under the message: those in the conversation, and picture
  files on your computer that the agent names by their path. Tap one to see it
  full screen, and swipe sideways for the one before or after it.
- **Files.** A file the agent names in a reply, as `code` or a link, is a link when
  it is in the agent's folder. Tap it to read it, as in [Files](#files); with a line
  number (`src/app.go:42`) it opens at that line. A name stays plain text when there
  is no such file, when Files does not show it (outside the folder, or hidden for
  safety), or when Files is off.
- **Quote.** Long-press a message and tap **Quote**. It goes into the prompt field
  as `>` lines, after what you already typed, and you write under it. A long
  message is cut to its first 12 lines or 600 characters.
- **Find in chat.** **⋯ ▸ Find in chat** looks in everything you and the agent wrote, and in
  the commands and titles of the steps. Capital letters and accents do not matter. The newest
  place is 1: **∧** goes to older ones, **∨** to newer. "2 of 12+" means that older messages
  are not read yet. They load by themselves, up to the first message of the chat. Your words in the
  prompt field are kept, and a question can be answered meanwhile. **Done** stays at the
  place, and **Latest** goes back to the end. Without a connection it looks only in what is on
  the phone. With a keyboard: ⌘F, Return for an older place, ⇧Return for a newer one, Esc to close.
  What you look for stays on the phone. In the browser the same is under the tabs: ⋯ ▸ **Find in
  chat**, or ⌘F or Ctrl+F after a click in the chat.
- The prompt field, attachments, approvals and **Stop** work as in the terminal.
  When the agent waits for something that only its terminal can answer, a line
  above the field opens it. While it works, the last line says for how long, as its card does:
  "Working for 3 min". After an answer that begins again. What you send a busy agent shows as sent until the
  agent takes it up.
- For Codex, a line at the top says how full the agent's context is, as Codex counts
  it: "Context 62% used". Claude Code's record does not say how much fits, so there
  is no line for it.
- After a rewind in Claude Code, the messages you went back over stay in the chat.
- The chat needs an up-to-date Sheepdog on your computer; without it
  **View as chat** is not in the menu. An agent on another computer that you reach through herdr has
  only its terminal, and so has any other kind of agent: **View as chat** then says why.
- What looks like a secret is masked in the text, not in pictures. The chat goes
  from your computer to your paired devices and to no AI service.

### Changes

**⋯ ▸ Changes** lists the files the agent changed in its folder, with lines
added and removed; tap one for its diff. It only shows changes and never edits
anything. "No repository" means the agent's folder is not a git repository.

- **Pick what to see.** On a branch, you get two lists. **Not committed** is what
  changed since the last commit. **This branch** is everything since the branch
  left the main branch, committed or not. The screen opens on **Not committed**.
  If nothing is there, it opens on **This branch**. There is no choice on the main
  branch itself, or when Sheepdog cannot tell where the branch started. An older
  Sheepdog on the computer shows only the first list.
- **Mark a file as viewed.** Tap the circle beside it. The row turns grey. The mark
  goes when the file's diff changes, and when you quit the app.
- **Comment on a line.** Tap a line of a diff, write, and tap **Save**. Do the same
  for other lines and files; a line with a comment has a small bubble.
- **Send them together.** The button at the bottom says how many comments there are. Tap
  it to read them, tap one to change or delete it, add a line about everything,
  then **Send**. The agent gets one message with each file, line number, the line
  and your comment, as if you had typed it. If the agent waits at a question, the
  message is not sent and your comments stay.
- A comment stays in the list where you wrote it, because an old line number is
  different in the other list. The message says which list each line is from.
- Comments stay when you close the screen and when you quit the app, until you send or
  delete them (or for 14 days after your last change). They keep the line
  they were written on, also when the agent has changed it since. Each agent has its own.
- There are no comments in a space's **Changes**, which is not about one agent, or for a
  session you can only look at.

### Files

In the app, with a second computer paired, the header of Files and Changes names the computer.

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

## Projects

Give a goal to one agent, the **lead**. It splits the work, starts up to three
other agents at once, called **threads**, and brings the results back into one
conversation with you. The lead and the threads run on your computer with your
own Claude Code or Codex subscription. Projects show when that computer's
Sheepdog is up to date. They are not [factory projects](#factory-projects),
which take tasks from a plan to merged pull requests.

**Start one:** **New project** in **Agents**. Say what should be done, choose a
folder and tap **Start**. **Change** has the agent, the project's name, the model
and the effort. Two projects cannot work in one folder: the sheet says so, offers
the project that has it, and keeps your words. You can leave at once; the work
goes on without the app.

**In Agents** the projects stand over your agents. One that needs you is under
**Needs you**, with the question and its answers on the card. The lead and the
threads are not listed again as agents.

**A project's page** is the conversation with the lead. What a thread brought back
is a card between the messages: tap it for the whole result, its files, what it
did not do, and whether the lead checked it. Between them stand short lines: what the
lead answered a thread (tap for the question and the whole answer), what you chose and
on which device, and whether you or the lead stopped a thread. A project that is
ready has a green tick until you open it on one of your devices.

- **The line under the title** says how the project stands. Tap it for the
  threads. A thread's page has what it was asked, its steps, its **Chat** and
  **Terminal**, and **Stop**.
- **What needs you** stands over the message field, one question at a time; tap
  "1 of 2" for the next. The lead's own question has its answers as buttons, and
  **Say something else** and **Dismiss**. A permission is the same
  [approval](#approvals) as everywhere. A card that has just come takes no touch
  for half a second.
- **Write to the lead** whenever you want. If the lead is busy, your words wait
  on the computer, and until they go you can **Change** or **Take back** them. Words
  that did not reach the computer stay on the page with **Try again**. If it is not
  sure that the lead has them, the page says so and has a button to its terminal, where you can look.
- **Results and notes** has every result and the notes that all threads get. Add a
  note for a fact that every thread must know.
- **⋯** has **Stop all**, the lead's terminal, **Start a fresh lead** (a new one
  reads the goal, the results and the notes, and goes on), **Project settings**
  (the name, and how many threads work at once) and **Archive**. An archived
  project keeps everything and runs nothing; **Undo** stands for five seconds, and
  **Archived** under the projects has it later.
- **When it does not go on** a card says why, such as a stop, a restart of the
  computer or a used-up subscription, and has the button that continues it.

The voice button on the page opens the voice as anywhere else. It is not tied to
the project you are looking at.

On iPad the projects are in the sidebar. In a wide window the threads, results and
notes stand beside the conversation; the button at the top right hides them.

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

**In Agents** each project is a card with a bar: green is done, amber waits for
you, blue is being worked on and grey is the rest. The line under it counts the
tasks in words, and the questions for you: one about the whole project belongs to
no task, so only the line has it. In a stopped project, work that had begun says
**paused**. A stopped
project has **Resume** on its card. When two projects have one name, each shows
its folder.

**A running project:** open it in **Agents** and you are in its coordinator's
live terminal. Type there to ask or tell it something. It keeps Esc, Control-C
and raw typing, and leaves out the agent menu, **Stop** and **Attach**. Words you
have not sent stay until you leave the project's page. On iPad the voice capsule
moves to the foot of the sidebar beside it.

The line above the terminal shows the one thing to know: how many questions wait
for you, a problem, or how the tasks are going. It is amber when there is
something for you to do. Tap it to answer the questions; typing in the terminal
does not answer them. Without a question it opens the **Board**.

**The Board** is one tap away at the top. It has the project's goal, how far it
is, open questions and its tasks. **⋯** has **New goal**, **Settings** and **Stop
the project**; a stopped project has **Resume** on the page, and a finished one
**Reopen with a new goal**. The Board is the whole page while there is no
terminal: the project is stopped or finished, its coordinator is starting, or
your computer cannot be reached.

- Each task shows its steps as small bars and one line: the step it is at, with
  how long its agent has worked at the right, or what it waits for. Tasks under
  **Needs you** wait for you; a blocked task waits for the coordinator or a
  worker.
- Tasks that have not started are folded under **Not started**, and finished
  ones under **Done**, the newest first.
- Tap a task for its read-only view: its question, if it has one, its steps, who
  works on it now, the last decision and the brief. Worker and reviewer terminals
  are not opened on the phone.
- With two or more tasks, tap **Graph** to see which task waits for which:
  choose **Not done**, **Working** or **All**, drag and pinch, tap **Fit** to see
  everything, and tap a task to follow its lines, then **Open task**. The voice
  goes on; tap **Close** to come back.

<p align="center">
  <img src="../assets/docs/factory-new-project-iphone.webp" alt="The New project sheet: a folder, the goal and the Start button" width="240">
</p>

### Factory settings

Tap **⋯ ▸ Settings** on a project's Board (running, stopped or finished). The page
shows the settings that matter most, each with what it does, then the models for
each role. **More settings** has the rest, and its folded **Engine** section has
the factory's own timers and retries, which you rarely need. A setting you
changed says so, with its default and **Back to the default**; a value that is
not allowed says why and has **Back to the default** too. Tap a role to change
its models.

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
  connection), and what belongs to that computer: **Models**, [**Usage**](#usage),
  **Languages**, **herdr** and the shell's state.
- **This phone:** Voice (microphone mode, hold to talk, keep listening with the
  screen locked), Notifications, Privacy, and (with more than one computer)
  Computers.
- **Help:** Diagnostics and About. **Try the demo** is at the bottom.

**Models** switches the voice and the orchestrator ([models.md](models.md)).
Under the voice provider, **Voice model** picks that provider's model from
the list your computer gets from Google or OpenAI (Vertex AI has a fixed
list); the default is gemini-live-1. Each provider keeps its own choice. A new
model first says one test sentence on your computer: if it cannot run, the
choice stays as it was and the reason shows in red under the list.
**Languages** sets the languages you speak, most preferred first; the voice and
the orchestrator answer in the language you use. **herdr** switches the computer
between herdr-tui (`tui`) and herdr-core (`core`) when the other one is running,
after confirming. **Diagnostics ▸ Health ▸ Chattiness** chooses Quiet, Normal or Chatty
([config.md](config.md#supervisor)), and the switch below it
[keeps the computer awake while agents work](config.md#keep-the-computer-awake).

<p align="center">
  <img src="../assets/docs/settings-iphone.webp" alt="The app's Settings: the computer, its models, and the settings of this phone" width="240">
</p>

### Usage

What is left of your plans, in one place: **Settings** ▸ **Usage**, with several
computers on each computer's own page, or ⋯ ▸ **Usage** for the computer the voice is on.
On the web page it is the first row of **Settings**. The computer's name stands under the
title.

There is a block for each of Claude Code, Codex and Antigravity that is on that computer,
and in it a bar for each limit: always what is left, never what you used. Under 10 % it is
red. Below the bar stands when the limit is full again, or "Nothing used yet", or "Nothing
left until 16:10".

- **How old the numbers are:** "As of 11:20" stands beside a program when its numbers are
  an hour old or more. For Codex they are of the last answer it got on that computer. Old
  numbers stay while new ones are read.
- **A limit that is full again** shows no number until it was read again: "Full again since
  11:45, not read yet."
- **Codex does not say what is left:** it is signed in with an API key, or was not used
  lately. The same goes for Claude Code.
- **Antigravity** does not say it itself. Install CodexBar with its command
  `codexbar` on that computer, and the page shows each group of models, such as Gemini.
- **Could not read this** is for one program only; the others keep their numbers. Claude
  Code and CodexBar are asked once in 5 minutes at most, so **Try again** can take that
  long to help.

Nothing is read while the page is closed. In a terminal, `sheepdog usage` shows the same
([commands.md](commands.md#run)).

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
During a [voice call](phone.md#talk-to-an-agent-directly) both show the agent
instead, with **Mute** and **Back**.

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
  Siri's other phrases are "Start Sheepdog" and "Open Sheepdog and listen". You
  can also try it in Chinese: "跟 Sheepdog 说话", "打开 Sheepdog 语音",
  "跟 Sheepdog 聊聊" or "让 Sheepdog 听我说" (Traditional characters too).
- **Control Center and the Lock Screen:** a control opens the app to talk.

## Setting up and connecting

The app is the microphone, the speaker and the screen. Sheepdog on your computer
holds the models, your keys and the connection to your agents. The app talks to
your computer, to Apple for notifications, and, if you use
[Show screen](show-screen.md), straight to your Mac's Screen Sharing.

### The demo

Tap **Try the demo** on the first screen. Scripted agents run on the phone: one
finishes, one fails, one asks for an approval you can answer. The voice reads
the news aloud with on-device speech, and you can tap a suggested question,
type one, or ask it aloud. The demo starts with the microphone off and asks for
the microphone and speech recognition when you first tap it. It needs no
computer, no key and no network. **Leave** returns to setup.

### Pairing

Showing a new code replaces the old one. To scan again later, open ⋯ ▸
Settings, your computer's row, **Scan a new code**; the app asks for the camera
first. The app checks the computer's key against the code, makes this phone's own
key and shows **Paired with <computer>**. Every other paired device is told that
a new one was added.

When a link opens the app, it asks first and lists every address in the link; one
that the app cannot place on your network or Tailscale says **May be on the
internet**. A link cannot change the security key of a computer you already
paired: after a reinstall, a pairing reset or a certificate renewed while the
phone was away, tap **Scan again** and scan the code in the app.

### Connection and addresses

<p align="center">
  <img src="../assets/docs/offline-iphone.webp" alt="The app saying it cannot reach your computer, with Try now and How to fix this" width="240">
</p>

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

### Computers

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
- A question from another computer floats among the others, the oldest first, labelled
  with that computer's name. Tapping an answer sends it to that computer.
- Notifications from another computer carry its name.
- Settings ▸ **Computers** lists them. A computer's page renames it on this
  phone, switches to it, and removes it.

### Agents on added machines

If a Mac runs herdr-core with machines added through `hc machine add`, agents on
those machines appear in the conversation, the Agents list and the agent window
like the Mac's own. Anything that uses a folder on the Mac (Spaces, **Open shell
here**, **Files**, **Changes** and **Attach**) is not available for them,
because their folders are on the other machine.

### Consent for AI services

The first time you start a real voice session or send a typed line, the app asks
once: your voice and words go to your own computer, and from there to the AI
voice and answer services you set up on it (for example Google Gemini, DeepSeek
or OpenAI). The app's developer never sees your voice, typed lines, photos or screens;
the push relay only forwards notifications to Apple and cannot read them. It also
says what an [AI personal assistant](privacy.md) you connect gets, never gets
and passes through. Tap
**Agree** to go on, or **Learn more** for the
[privacy policy](privacy.md#ai-services). The demo never asks.

To take it back, open Settings, **Privacy**, and turn off **Send to AI
services**. A running voice session ends, and the app starts no voice session
and sends no typed line until you agree again (turn the switch on, or tap
**Turn it back on** on the screen the app shows). Your agents keep working.

## Notifications

A notification goes through Apple's push service. One about an agent that waits
for you is time-sensitive, and tapping it opens that agent.

**What you hear about.** **Settings ▸ Notifications ▸ Notify me** has two choices, for this
phone and all its computers:

- **When an agent needs me or fails** (the default): a question, or an agent that stopped on
  an error, hit its usage limit or exited while it was busy. The text says why and, when your
  computer knows it, when the limit resets. An agent that you stopped or closed sends nothing.
- **Also when an agent finishes:** a finish comes once the agent was quiet for 10 seconds.
  Several close together come as one, such as "3 agents finished." An agent that ran for only
  a few seconds sends none. When a Claude Code agent is done but a command or a sub-agent it
  started still runs, the notification waits for that. It waits 15 minutes at most, for a server
  never ends, and then says what still runs.

With both, you hear when the work you asked for yourself is done: what you told Sheepdog to
pass on, what you typed to an agent in the app, and what you said to tell you about. The choice
shows only when your computer's Sheepdog knows it; update Sheepdog there if it is missing.

**When I'm at the computer.** The next group on that page says what happens while you sit at
the computer an agent runs on:

- **Notify me anyway** (the default): every notification comes at once.
- **Wait a little, or until I leave:** while that computer's screen is unlocked and was used in the
  last 3 minutes, a question waits for up to 2 minutes and a finish for up to 15. Answer at the
  computer and the phone stays quiet. Lock the screen or walk away and what waits comes at
  once. A new device, and a new AI assistant, are always told at once. The banner on the Lock Screen
  waits too. On Linux the computer goes by your desktop's own idle time.

A line under the choice names a computer that cannot tell whether you are there, or that
needs a newer Sheepdog. It notifies you at once, as before.

**The number on the app's icon** is how many agents need you, on all your computers
together. What you put off does not count. With the app closed the number changes with the next
notification, and it is right when you open the app. A computer that said nothing for a day does not count.

A [project](#projects) notifies you when it needs an answer, cannot go on or is ready.
Tap the notification to open the project.

A factory question has no Approve or Decline on the
notification: tap it to open the card and pick an option, or say the option.

**Mute a space.** ⋯ ▸ **Spaces**, then swipe a space right (or long-press it, or
open it and tap **Mute notifications**) and choose **For 1 hour**, **Until
tomorrow morning** (08:00 on your phone's clock) or **Until I turn them back
on**. Sheepdog then sends no alert and says nothing about that space, but
nothing is hidden: its agents and their questions still show (a question in a
muted space is marked and answered by tap), and the voice still answers when you
ask. A muted space shows a crossed bell.

Apple delivers a notification only when it is sent with the push key of the
team that publishes the app, so there are three ways to set this up
(`push.mode` in [config.md](config.md#push)):

1. **The shared relay (the default, nothing to set up).** Your computer sends
   each notification through Sheepdog's push relay, which holds the App Store
   app's key. The content is end-to-end encrypted: your computer gives the
   phone its own key when the phone registers, and encrypts every notification
   with it. The relay sees your phone's push token, when a notification is
   sent, its size and its kind (approval, blocked, failed, done), never the agent, the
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

## iPad

On an iPad with iPadOS 26 or later you install and pair the same way
([phone.md](phone.md#pair)).

<p align="center">
  <img src="../assets/docs/conversation-ipad.webp" alt="The conversation on an iPad, with the computer and its agents in a sidebar" width="720">
</p>

In Slide Over or a narrow split, the iPad app looks exactly like the iPhone app.
Everything else here is for a wider window.

### Sidebar and detail

- **Sidebar:** Conversation, All agents (with how many are waiting), your
  [projects](#projects), active factory projects, then your agents under their spaces. On the computer the
  voice is on, tap a space's name to open its page in Spaces. A waiting agent
  shows a hand and "waiting"; the others show how long they have been in their
  state, and "3 of 7" before it when they work on a list of steps. In place of the time stands
  "Done, 1 still runs" or "Limit until 16:10" where that is so. Tapping a factory project opens it directly, even on another computer,
  without moving the voice. Its rows, and the cards of All agents, stand still under your finger
  as on the iPhone; a new question is counted beside All agents.
- **Detail:** what you picked in the sidebar.
  - An agent's window: its terminal, its question above the keys, the keys and
    a box to send it a prompt.
  - A project: its conversation, with the threads, results and notes beside it in
    a wide window.
  - A factory project: its coordinator's terminal with the Board beside it, or
    in a narrow window the Board one tap away. The Board shows the task graph
    under its tasks, or beside them when there is room. In the graph, choose
    **Not done**, **Working** or **All**, tap a task to follow its lines, tap it
    again to open its details, and tap the arrows in the corner to see the graph
    over the whole screen.
  - The Conversation, in a centred column.
  - **All agents:** every factory project and agent as a card in two columns
    (with **Stopped** and a folded **Done** for finished projects), the filters
    All, Waiting and Working, **Search agents** as on the iPhone (within the
    filter you chose), and **Expand all**. Expanded cards also list up to
    three earlier messages.
- **Portrait:** the sidebar hides. Tap the sidebar button to slide it over.

### The voice capsule

The capsule floats at the bottom centre of the detail, as on the iPhone, and
moves aside when the sidebar shows. The keyboard button turns it into a text
field.

Beside an agent's terminal, or a page such as a task or a shell, the capsule
waits at the foot of the sidebar instead, so nothing covers the terminal's keys.
It has no keyboard button there, because the keyboard is the terminal's. The
orb, mute and the name's menu (New conversation, Stop, End voice session) work
as anywhere else. Hide the sidebar for a clean view without it.

### Two agents side by side

Tap the split button in an agent's header and pick another agent, or drag an
agent from the sidebar onto the window. In portrait the two stack.

- Each has its own question, keys and prompt box; the one you used last has a
  dark line on top.
- Drag the line between them to share the room; ✕ closes one.
- A new agent opens beside the one you are looking at.

### Several windows

An agent's ⋯ ▸ **Open in New Window** gives it a window of its own, for Split
View or Stage Manager. There is still one voice session: the first window holds
the audio. Another window's capsule says "In another window", and **Use here**
moves the session to it.

### Keyboard shortcuts

| Keys | Does |
|---|---|
| ⌘N | New agent |
| ⌘1 to ⌘9 | Jump to the agents in sidebar order |
| ⌘K | Switch the voice to the next computer |
| ⌘⇧M | Mute or unmute |
| ⌘↩ | Start the agent in New agent |

Hold ⌘ to see the list.

A mouse or a Magic Keyboard's trackpad also works in
[Show screen](#touch-and-trackpad), as on a Mac.

## Show screen

The everyday page is [show-screen.md](show-screen.md). These are the details.

### Picture modes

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

### The screen button

The button appears once the app has found the Mac's Screen Sharing. The app
looks for it by itself when a computer's page opens and when a computer
connects over your local network: it checks port 5900 at the address it
reached the computer on, in the background and at most once a minute, and
reads only the version the Mac announces. A Mac reached only over Tailscale
is checked from its page. A Mac with Screen Sharing off shows no button and no
message. A Mac that is asleep or away keeps its button, so you can tap it and
see why it does not answer. The demo has no Show screen, and neither does an
agent on a machine added to herdr-core or an agent in its own iPad window.

### Signing in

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

### The toolbar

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

### Touch and trackpad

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

### Keys on the Mac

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

### Leaving a session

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

### Other connection errors

| The page says | Fix |
|---|---|
| This isn't a Mac's Screen Sharing | Show screen works for a Mac only. |
| (the Mac) turned the connection away | Allow your account in the Mac's Screen Sharing options. |
| (the Mac) didn't offer a safe sign-in, or This might not be (the Mac) | The password is not sent. Check you are on your own network. |
| Sheepdog can't use the local network | iOS Settings, Privacy & Security, Local Network, turn on Sheepdog. |
| Screen sharing stopped halfway | Wake the Mac and retry; if it repeats, restart Screen Sharing. |
| (the Mac) ended screen sharing | **Connect again**. |
