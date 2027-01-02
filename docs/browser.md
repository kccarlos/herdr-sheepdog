# Sheepdog in a browser

**See your agents, answer them and talk to them from a web page, on any computer or phone with a browser.**

Needs: Sheepdog running, and to talk, a voice key saved
([quick-start.md](quick-start.md)), a browser with a microphone, and, from
another device, phone access turned on and the browser paired.

The web app at `/voice` is the way in on [Android](#on-android) and Linux, where
there is no Sheepdog app. It works on a Mac and an iPhone too.

<p align="center">
  <img src="../assets/docs/conversation-web.webp" alt="The Sheepdog web app: the agent list, a conversation, and the auth agent waiting with its question" width="760">
</p>

## Open it

- **On the computer Sheepdog runs on:** run `sheepdog open`, or open
  `http://127.0.0.1:7777/voice` (your port is 7777 unless you changed
  `web.port`). The page needs no pairing there.
- **On a phone or another computer:**
  1. Turn on phone access and show a code: the Phone row of `sheepdog setup`, or
     `sheepdog pair`.
  2. If you are asked, choose the address the browser opens: on this Wi-Fi, or
     anywhere with Tailscale.
  3. Point the phone's camera at the code and open the link.
  4. The browser warns you, because the certificate is Sheepdog's own. In
     Chrome: Advanced, then Proceed. In Safari: Show Details, then visit this
     website, then **Visit Website**. In Firefox: Advanced, then Accept the Risk
     and Continue. On an iPhone or iPad, then tap **Use in this browser**.
  5. The page says **Connected to** and your computer's name. Press **Start**.

  Each code works once, for 10 minutes. How the two ways differ, and how to
  avoid the warning: [remote-access.md](remote-access.md#pair-a-phone-or-a-browser).
- **From a server over SSH:** forward the port to your own computer and open
  the page there ([install.md](install.md#on-a-server-over-ssh)).

<p align="center">
  <img src="../assets/docs/pairing-web-phone.webp" alt="The Pair this browser screen on a phone, with the button Scan the code" width="240">
</p>

On an iPhone or iPad, the page asks where you want to use Sheepdog: **Use in this
browser**, or **Open in the Sheepdog app**. Without the app, tap **Get it from
TestFlight**, then come back to the page and open it.

**On the iPhone's Home Screen:** add the page with Safari's **Share**, **Add to
Home Screen**. iOS keeps that app apart from Safari, so it needs its own pairing:
show a new code and press **Scan the code** in the app.

**Scan the code** is there whenever a browser on another device is not paired, or
was removed. It opens the camera in the page and takes only this computer's code.
The pictures stay in the page. If the camera does not work, press **Paste a link
instead**: on an iPhone, open the code with the camera, tap **Copy the link for the
Home Screen app**, then paste it in the app and press **Pair**.

A browser asks for the microphone only on `http://localhost`,
`http://127.0.0.1` or an https address. It asks per address, so
`127.0.0.1:7777` and `localhost:7777` are two separate permissions.

### On Android

There is no Android app yet. In your phone's browser you can talk to Sheepdog,
answer your agents, read their chats and changes, and type in their terminals.

1. To use it away from home too, first put [Tailscale](remote-access.md) on the
   computer and the phone.
2. On the computer, run `sheepdog pair`. If it asks what to pair, choose a phone.
   If it asks to turn on phone access, answer `y`. If it asks for the address,
   choose **On this Wi-Fi**, or **Anywhere** to use Tailscale.
3. Scan the code with the phone's camera and open the link. Chrome warns you about
   the certificate, which is Sheepdog's own: tap **Advanced**, then **Proceed**.
4. Press **Start**. To talk, press **Talk** and allow the microphone.

To find it again, use **Add to Home screen** in Chrome's menu.

Two things work in the iPhone app but not in a phone's browser: a notification when
an agent needs you, and a call that goes on while the phone is locked. So open the
page to see who waits, and press **Go on** after you unlock the phone.

## Use it

The first screen shows what matters now: questions for you on top, then the
conversation, the agents at work, your [factory projects](factory.md) and what
is done. On a wide window the conversation is beside it, and on a wider one an
open agent or project is a third column, with the field under it. An agent's
**Terminal**, **Changes** and **Files** get most of the width; in a window too
narrow for that, the conversation makes room until you go back or press
**Latest** or **Chat**.

- **Answer a question:** press one of its buttons, or say it. Several questions
  wait one behind the other, the oldest first. After an answer on an agent's page or in the
  conversation, one line names [the next agent that needs you](app-screens.md#approvals);
  press it, or N. A [factory](factory.md#when-it-needs-you) question
  needs a paired browser, also on this computer. An agent under **Needs you**
  waits for something only its terminal can answer: tap it and use the keys.
  When Claude Code takes several answers, tick them on the card and press **Next**
  or **Submit**, or say them together ("cheese and ham"). You can also
  [answer Claude Code in your own words](app-screens.md#agents) on the card.
  <br><img src="../assets/docs/approval-web-phone.webp" alt="A question card on a phone: an agent asks to run npm install, with three answers" width="240">
- **Open an agent:** tap it. It opens on **Chat**, or on **Terminal** when it has no
  chat to show or waits for something only its terminal can answer; switch as you
  like. **Latest** has its task, its last message in full and the
  files changed in its project. In **Chat**, a file in the agent's folder that a reply
  names as `code` is a link that opens it. **Terminal** is live: tap it and type,
  paste or scroll, with the keys a phone lacks under it. They begin with what the agent
  can do now, [as in the iPhone app](app-screens.md#agent-window): **Stop**, **Details**
  and so on. Hold an arrow and it repeats. **Ctrl** is for the next key; press it
  again and it stays on, a third time ends it. When the agent asks something, every key
  but Esc is off for a moment, so that none you meant for the terminal answers it. It fills your window and follows it, as in the iPhone app: while you
  look, the agent on the computer has that size too; a browser that falls asleep
  gives it back within about two minutes. **Computer's size** keeps
  the size it has there, in this browser, until you press it again. What you
  write in the field goes to that agent. The menu pins,
  renames, stops or closes it, and opens its space. For Claude Code it also
  has **Model** and **Effort**, which [type the command for you](app-screens.md#agent-window).
- **Send when done:** while the agent works, this button above the field keeps your
  message on the computer and sends it when the agent is done. Until then it stands above
  the field, with **Send now**, **Edit** and **Delete**. Enter and the arrow still send at
  once. The field here has one line, so **Edit** puts a longer message on one line.
  [The app's page](app-screens.md#send-when-done) says when it goes and when not.
- **Commands:** type **/** as the first character in an agent's field to see its
  commands, and tap one to put it in the field.
  [The app's page](app-screens.md#agent-window) says what is listed.
- **Find an agent:** type in **Search agents**, above the list. It finds agents by
  name, title, space or folder at once, and from two characters on **In chats**
  lists those whose chat has the words, with a line of it; tap one to open the
  chat. [The app's page](app-screens.md#agents) says what is searched.
- **Read it as a chat:** **Chat** has what you and the agent wrote, with the steps
  in between folded and the pictures it made or names by their path, under the
  folded steps; open one large and swipe, or use the arrows, to see the next. It works for
  Claude Code, Codex, agy and Grok Build; what you write in the field goes to the
  agent as before. While the agent works the last line says for how long:
  "Working for 3 min". For Codex it also says how full the agent's context is.
- **Start an agent:** press **+** at the top, then **New agent**. Pick a folder,
  the agent and, if you like, a model, an effort level, a new branch and what it should do. Its
  page opens when it runs. With Claude Code or Codex picked it also says
  [what is left of your subscription](app-screens.md#new-agent).
- **See what is left of your plans:** **Settings**, then **Usage**: Claude Code, Codex
  and Antigravity, each limit with a bar. [What it shows](app-screens.md#usage).
- **Open an agent again:** **Ended**, at the end of the list, holds the agents that
  ended or whose window was closed. **Open again** goes on with the same conversation.
  [Which ones it holds](app-screens.md#open-an-agent-again).
- **Go on with a conversation from before:** **Earlier conversations**, below that, lists
  the Claude Code and Codex conversations you had on the computer without Sheepdog.
  **Open again** goes on with one in herdr.
  [What it lists and leaves out](app-screens.md#earlier-conversations).
- **Spaces**, also under **+**: every folder that is open in herdr, with its
  agents. In a space you can start an agent, run or save a command, open another
  worktree of the repository, and rename or close the space. Commands need
  **Shell from your phone** turned on in Setup. A space with an agent at work
  cannot be closed, and a repository's main space closes after its worktrees.
  A new branch, and opening another worktree, work only from the main space.
  With herdr-core you can start agents and open spaces; the rest of this, and a
  new branch for an agent, needs herdr-tui.
- **See where the code of a stopped agent stands**, in its row and on its page: files not
  committed, commits not on main yet, or all on main. With GitHub's `gh` signed in on that computer, also
  how its pull request is doing; on its page, press that to open it. [When it says nothing](app-screens.md#agents).
- **See what an agent changed:** **Changes** lists the files that are not
  committed in the whole repository its folder is in, also those another agent
  changed. On a branch, **This branch** lists everything since the branch left
  the main branch, committed or not; it opens by itself when nothing is left to
  commit. Press a file to see its lines. Press **Viewed** to grey a file out until
  its diff changes or you reload the page. **Files** has everything in that folder,
  with a search by name; it shows text, Markdown and pictures. You cannot edit
  files here. Files that may hold secrets, such as `.env`, are counted but not shown.
  <br><img src="../assets/docs/changes-web-phone.webp" alt="Reading the diff of one file on a phone" width="240">
- **Comment on what it changed:** press a line in **Changes** and write; with the
  keyboard, press Tab to reach the lines, then the arrows and Enter. The button under
  the lines says how many comments there are and sends them to the agent
  as one message. They stay until they are sent or the page is closed or reloaded.
  [The app's page](app-screens.md#changes) says more.
- **Start a plan** that [Claude Code or your AI personal assistant](commands.md#hand-over-a-plan)
  handed over: open it under **A plan for you**, read it, add the files it needs, pick how to run it and
  press **Start**, or **Decline**. A browser on this computer must be paired for
  that: the page says where to get the code. To connect one, choose **Claude
  Code** or **AI personal assistants** in the menu of the conversation (only on
  this computer).
- **Talk:** press **Talk** and allow the microphone. Then ask: "what's going
  on?" The call goes on while you look at other screens. Its strip at the
  bottom has mute and end; tap the circle to stop the voice talking.
- **Talk to an agent itself:** Antigravity (agy) has a voice of its own.
  [Talk to it](#talk-to-an-agent-itself) says how.
- **Type:** write in the field at the bottom and press Enter. It works with or
  without a call.
- **Hold to talk**, in the menu of the conversation: the microphone is open only
  while you hold the circle, or its button with Space. With a screen reader or
  voice control, press it once to talk and again to send.
- **Projects:** give a goal to one agent, which splits the work, on a
  [page of its own](#projects). One that needs you stands under **Needs you**.
- **Factory projects:** press a project to see what it works on, answer its
  question, tell its coordinator something, give it a new goal, stop or resume
  it. **All projects** has the finished ones and **New project**. Its graph, log
  and settings open on [`/factory`](factory.md). Starting and stopping need a
  paired browser, also on this computer.
- **Notifications**, on a computer: open **Settings**, press **Turn on** under
  **Notifications in this browser**, then **Allow**. While you look at another
  tab or app, the browser tells you what the
  [iPhone app](phone.md#notifications) would, but not of every finish; press a notification to open its
  agent (a [handed-over plan](commands.md#hand-over-a-plan) opens the first screen). Keep the page open: a closed page gets none. Phones and tablets get
  none, because their browser stops the page when you leave it.
- **Settings**, the sliders at the top: the voice, the orchestrator's model, how
  much Sheepdog tells you on its own, whether the computer
  [stays awake while agents work](config.md#keep-the-computer-awake), notifications, spaces that stay silent, the
  update, and unpairing this browser. Keys and other devices are in Setup, which opens only
  on the computer itself.
- **Catch up:** updates you missed are one line that opens, and **Catch me up**
  asks for a summary. **Show earlier** brings older words.
- **Mark this moment**, in the same menu, notes what went wrong for
  `sheepdog feedback`. It saves the last 30 seconds, with what was said, on the
  computer Sheepdog runs on.
- **New conversation**, in the menu of the conversation, starts over after you
  confirm. Your agents and their open questions are kept.

On a phone, the call pauses when you lock the phone or open another app, because
the browser stops the microphone. Your agents keep working. Press **Go on** when
you are back. One device talks at a time: when another one takes the call, press
**Talk here** to take it back.

When Sheepdog is updated, the page reloads itself once no call is on, and keeps
anything you were typing.

### Projects

At `/projects` you give a goal to one agent, the **lead**. It splits the work, starts up
to three other agents, its **threads**, reads what they bring back and tells you what
matters. All of them run on your own Claude Code or Codex subscription. It is a
conversation with one agent; the [factory](factory.md) plans, reviews and merges
without one.

- **Open it** from the **Projects** part of the list, or from the menu of the
  conversation. The address names the project, so you can keep several open in tabs.
- **Create one:** choose the folder and press **Create**. Everything else is optional: a name,
  and what you want to work on. With those words the button says **Start**: the lead starts at
  once, and you can close the page, the work goes on. Without them nothing runs, and the
  project says **Not started** until your first message, which is the goal and starts the lead.
  **Pick up recent work** and **Make a plan** send one for you. When the lead cannot be
  started, the message stays there to be sent again. A folder where a project or a factory
  runs cannot be chosen. When none fits, **New folder** makes one with the
  project's name ([how](projects.md)). **Change agent** has the rest.
- **The line** under the name says the most important thing: who needs you, what stopped,
  how much works, or **Ready**. Press it in a narrow window to see every thread with its
  step; a wide window has them beside the conversation.
- **Answer:** a question stands above the field. Its answers can be pressed half a second
  after it came, so that no tap meant for something else answers it. **Say something
  else** takes your own words. A permission that an agent asks for is the same card as
  everywhere in Sheepdog.
- **Suggested threads:** for work you did not ask for, the lead can show a card with up to
  three threads. Tick what you want and press **Start 2**, or answer in your own words. Press a
  row for what the thread would be told, to start only that one or to ask for a change. Nothing
  starts before you say so. An older card is one line, with **Ask for it again** on its rows.
- **Threads** the lead has started stand below its message and show how far they are. Once all have
  ended and you have written again, they are one line.
- **Results:** a thread's result is a card. **Returned** changes to **Done** only when the
  lead has looked at it. Press it for what was left out, the files it
  named and whether they are there. **Results and notes** in the menu has them all, and the
  facts that every thread gets.
- **The list** has first what waits for you, then what works, then the rest. On the Voice and
  Factory pages the link **Projects** has a sign when one needs you, waits for you or is new. On
  the Voice page the **⋯** button that hides the link has it too when one needs you or waits for you.
- **Short lines** between the messages say what the lead answered a thread (press for all of
  it), what you chose and on which device, and who stopped a thread. A project that is ready
  has a green tick until you open it, here or on your phone.
- **Write to the lead** at any time. While it works, your message waits until it is done;
  **Change** or **Take back** until then.
- **Stop all**, in the menu, asks nothing and says what has really stopped. Nothing starts
  again until you press **Continue**, also after a restart of the computer.
- **Archive** puts a project away; **Undo** or **Archived** brings it back.

A browser on the computer itself can look at once. To start, write or answer it must be
paired once: the page says where you get the code.

### What still runs

A Claude Code agent can be done while a command or a sub-agent it started still works. It then
stands under **Working** and says **Done, 1 still runs**. On its page a line under the tabs says what
runs, beside the agent's plan if it has one. Press it for the list, and a row for the last output of
a command or the answer of a sub-agent. When one failed after the agent was done, its row and that line
say **1 command failed** until the agent works again. Without a line, **Background work** in the **⋯** of the page opens the same list. You can
only look: nothing there stops or starts anything. **Put away** works on such an agent too; what it
started goes on.

"State not known" means that Claude Code wrote down no end.

### At a usage limit

An agent that stopped at the usage limit of its plan says **Limit until 16:10**, and a card above its
message field says which limit it is, when the program said so. **Usage** on the card shows what is left of your plans. After that
time it says **Limit is over**. The agent does not go on by itself: write to it. Without a
time Sheepdog does not know when the limit ends. **Out of credit** has none: add credit, then write to the agent.

### Later and Put away

The round button at the end of a row moves it out of the way; on a touch screen it is
**⋯**. **Put away** is for an agent that is done, **Later** for one that asks you
something: pick when it comes back. Nothing is answered and no agent is closed.
**Undo** stands at the bottom for 5 seconds. **Later (2)** and **Put away (5)** under the
list open the agents that are not in it, each with **Bring back**. The same is in the
**⋯** of an agent's page and of a question.
[In the app](app-screens.md#later-and-put-away) says when an agent comes back by itself.

### Without an answer

When the computer does not answer, the page keeps what it showed, in grey, with its time.
You can still write to an agent: the message waits under its chat and goes when the computer
answers. Keep the page open. After 10 minutes it asks you first. Commands and pictures do not
wait, and neither do words to Sheepdog itself.
[In the app](app-screens.md#without-a-connection) says more; it is the same here.

- Waiting messages are in this tab only. They stay when you reload it and go when you close it.
- In a duplicated tab, only the first tab sends by itself. The other one says "This may have
  arrived" and asks.

### Talk to an agent itself

With Antigravity (agy) you can talk to the agent's own program instead of Sheepdog. The browser must be
paired, also on this computer.

1. Open the agent and press **Talk to it** in its message field, or press the wave beside it in
   the list.
2. The first time, the page says where your microphone goes and who takes your approvals. Press
   **Agree**. Only agents you start after that can take calls, so it may offer **New agent**.
3. It says **Putting you through to**, then you hear a short sound and the agent listens.

**Who hears you** is always on the screen: a square with the agent's letter on brown is the agent, the
round orange circle is Sheepdog. During a call Sheepdog is on hold and hears nothing. You can still write to it.

- **Back to Sheepdog** ends the call at once. The agent goes on working.
- In a narrow window the call fills the page. The arrow at the top, Esc or a swipe down makes it a row above the
  message field; press the agent's name to make it large again. None of them ends the call.
- **The agent asks something:** say your answer, or press it on the card.
- **Another agent or a project asks something:** a line, or the list, says so. While you have its
  question open, the microphone is paused, so that your words do not reach the wrong agent. Press the
  answer. Afterwards the call is as it was before: if you had muted it, it stays muted.
- **A project** opens in a tab of its own, and the call goes on in the first one. The project's page shows
  the call above its message field, with **Mute** and **Back**. Press the agent's name there to go to the tab
  that has the call. On a phone, a browser may stop the microphone of a tab that is not in front.
- **The connection is lost:** the call waits 30 seconds for you. On a phone it waits as long when you lock it.
- It ends after 10 minutes in which nobody speaks. A line says why a call ended.

To switch calls off, open **Settings** and turn off **Voice calls**.
[What is sent where](privacy.md#voice-calls).

### Keyboard shortcuts

In an agent's terminal every key goes to the agent, except Ctrl+Shift+Enter,
which moves to the keys under it.

| Key | Does |
|---|---|
| / | Type to Sheepdog, or to the open agent |
| T | Start a call (not on an agent's Terminal tab) |
| Up or Down arrow | Previous or next agent in the list, one that asks included (wide window; with the keyboard in the list or on a heading) |
| 1 to 9 | Pick an option of the open question |
| N | After an answer: go to the next agent that needs you |
| M | Mute or unmute the microphone |
| Space or Esc | Stop the voice and cancel the current turn |
| Esc, in a call with an agent | Make the large call small; the call goes on |
| Enter | Send what you typed (in the text box) |
| L, P | Later, or Put away, for the row with the keyboard |
| U or ⌘Z | Undo that, for 5 seconds |
| ? | Show or hide the shortcuts |

### A quiet microphone

The page has a noise gate that ignores sound below room noise. If it cuts off a
quiet microphone, open `/voice?gate=off` to turn it off, or
`/voice?gate_floor=0.008` to lower its floor.

## If it does not work

| You see | Fix |
|---|---|
| No microphone prompt, or the microphone is blocked | On a Mac: System Settings, Privacy & Security, Microphone, then turn on your browser. In the browser, allow the microphone for this address. |
| "There is no voice key yet" | Run `sheepdog setup` and save a voice key, or choose **No voice for now**. |
| "The browser blocks the microphone" | Allow it under the icon beside the address, then press **Talk** again. |
| "Another device is using this terminal" | Press **Use it here** to take it over. |
| No notifications | **Settings** says what this browser needs. If the browser blocks them, allow them under the icon beside the address, or in Safari under **Safari**, **Settings**, **Websites**, **Notifications**. If it says **On**, allow the browser in your computer's own notification settings. |
| "Not sent" under your words | Press **Try again** beside them. The reason is there too. |
| **Talk to it** is crossed out | Press it: it says why. An agent takes calls only if Sheepdog started it after you agreed to voice calls, and on the computer you are connected to. |
| "Only a paired device can do this" | Voice calls need a paired browser, also on this computer. Run `sheepdog pair --browser here` on this computer and open the link it shows. |
| "… does not answer" | Wake the computer. From another network, turn on Tailscale. The page keeps trying. |
| "Pair this browser" | Show the pairing code on your computer and press **Scan the code**. |
| "Scan the pairing code again" | This browser was removed on your computer. Press **Scan the code** and scan a new one. |
| "The browser blocks the camera" | Press **Scan the code** again and allow it. If the browser does not ask, allow the camera for this address in its settings, or paste a link. |
| "This code is for …" | You scanned another computer's code. Show the code on the computer whose page this is. |
| "This code was already used or has expired" | Show a new code on the computer and scan it. |
| The browser warns about the certificate | Expected: the certificate is Sheepdog's own. Check you opened the address from the code. |

<p align="center">
  <img src="../assets/docs/offline-web-phone.webp" alt="The web app saying the computer does not answer, with a Try now button" width="240">
</p>

More in [troubleshooting.md](troubleshooting.md).
