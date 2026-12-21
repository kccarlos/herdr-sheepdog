# 0018. Sheepdog in herdr-app

Design record · Implemented · Not verified since 2026-12-12

Proposed 2026-12-11 and revised after one review; the panel's factory board and task page shipped (`mods/sheepdog/model/factory.js`, `graph.js`). It replaces herdr-factory.md and, for herdr-app, the feature table of
[0012-desktop-client.md](0012-desktop-client.md). Boards: `HerdrApp…` in [canvas/](canvas/README.md), section "herdr app" of the canvas.
**T** = tried in a test VM on herdr-app 0.1.21, **C** = read in our code, **G** = herdr-app's guide, not tried.

## In five lines

1. **The window is yours, plus one panel** on the right, as wide as a phone, and one large window when something needs room.
2. A factory project is its coordinator's own terminal in the middle and its board in the panel.
3. **New for you:** an agent sets a factory up with you, a question is answered from this Mac, and nothing needs the web.
4. Not more, because herdr-app already draws terminals, agents, files and changes; a second copy would age, as our frozen layout did.
5. **You decide** the five questions in section 8. Building stops after PR 7, to try it on one new person.

## 1. What is wrong today

The window is a copy of an old herdr-app, the factory is invisible, setup ends in a browser, and a factory question shows buttons that always fail.
This is for someone who installed sheepdog today and for the owner at their Mac.

## 2. The window

**Decision: a Sheepdog layout, built on the person's computer from herdr-app's own `main.json`, plus our block.** A shipped copy never gets
herdr-app's updates (T: ours is still 0.1.10). Building it gave the new look and kept the panel's width (T).

| Who | What they see |
|---|---|
| Uses herdr-app's window, says yes in setup | that window with the panel added (`HerdrAppFirst`) |
| Says no, or has their own layout | their window, untouched. **Sheepdog** in the command palette (⇧⌘P) opens the panel as a floating window (`HerdrAppFloating`). Before 0.1.18 there is no palette entry: the shortcut, or Sheepdog.app's **Open panel** |
| On our old layout | rewritten from `main.json` if they never edited it |

**Rules**

1. First time: herdr-app copies `main` as `sheepdog` (`layout.clone`, which keeps theme and sizes, G). If the name is taken or herdr-app is closed, we write the file ourselves.
2. Our block goes into the row `work-body`, before its right margin; if that is missing, at the end of the top row; else we change nothing, and the panel says why.
3. We rebuild only when the file is exactly what we wrote (sizes ignored, as today) and `main.json` is newer than the one last used.
   Otherwise the panel says once: "herdr-app has a newer window. **Use it**". That keeps the old file as a backup.
   Someone whose other mods were docked there sees this line after a change of herdr-app's window; we never move other mods' blocks.
4. Opening the panel focuses one that is shown; only when none is does it call `mod.open`, which would close an open window (G).
5. `sheepdog uninstall` returns to the earlier layout and deletes ours. From an edited one it removes only our block.

**Not chosen:** a "Sheepdog" space, or the graph in a tab: if the mod goes, a red error tab stays (T).

## 3. The first ten minutes

1. **`sheepdog setup` ends with "The rest is in the panel" and opens no browser.** If herdr-app is closed, it says to open it and run setup again.
   Over SSH, or without the panel, setup is as today.
2. **Welcome** (`HerdrAppFirst`): build something, talk to your agents, use your iPhone, answer on this Mac (only where Sheepdog.app runs and is missing). It goes when there is a project, a key or a
   phone; then **Add a key** stays as one line on Conversation until there is one.
3. **Set up with an agent** (`HerdrAppNewProject`) opens a space on this Mac, in the focused terminal's folder, with this message: *"Help me set up a Sheepdog factory. Run
   `sheepdog factory --skill` and follow it. Ask me which folder, and what I want built. When it runs, tell me to press the project in the panel."* It offers to make the GitHub repository and tests if they are missing.
   - **Which agent:** one the factory can use (Claude Code, Codex, Antigravity CLI), found by the daemon; with two, "opens Claude Code · change". None: how to install one (`HerdrAppStates`).
   - "Claude Code is setting it up" shows while that terminal exists and no new project has appeared.
4. **The project appears; pressing it shows its coordinator**, which takes over and asks to start. The person presses **Answer…** or types *start*.

**A typed start must close the start card.** Today it stays open until the project ends (C). Change in the engine: when the first plan is applied, open `gate` questions without a task close, with "work has started" in the log.
Any other question without a task asked before the plan closes too, so the log keeps each one's text.
They are cancelled, never answered, and applying a plan needs no proof today, so no rail moves.

## 4. The screens

**Panel, top line:** name, voice state, the one voice button that works now, and ⋯. **Conversation** (`HerdrAppDay`): today's panel, with less on top; an ordinary agent question keeps its buttons and keys 1 to 9.

**Factory** (`HerdrAppProject`): the projects and **New project**. Pressing one shows its coordinator (`agent.focus`, across spaces, T) and its board: the open question
first, then counts, goal, **Graph · Project settings · History · ⋯**, and the tasks. Pressing a task shows its worker's terminal, later its page first (steps, brief, log). The words are the phone's ([0016-factory-ui.md](0016-factory-ui.md)).

| On the phone | Here |
|---|---|
| Conversation, typing, replies, "Catch me up", cards | panel |
| Questions | panel; a factory question is answered in Sheepdog.app (section 5) |
| Factory: projects, board, tasks, New project, new goal, stop, resume, reopen | panel |
| Factory: graph; settings and models; the log (web only today) | large window |
| Voice and model settings, languages, devices, pairing, phone access, use and cost, updates, health | Sheepdog settings (`HerdrAppSettings`). **Keys and checks** opens `sheepdog init` or `doctor` in a tab: no key enters the mod |
| Agents, terminals, spaces, worktrees, Files, Changes, attaching a file | herdr-app's own |
| Microphone, notifications, herdr-tui or core | Sheepdog.app |
| Unread marks, muting a space, marking a bad moment, earbuds, lock screen, several computers | left out: phone matters, or herdr-app does it |

**By voice, hands free:** ask how a project is doing, answer its questions, stop and resume it, tell its coordinator anything (*"tell notes to start"*). Not by voice: a new project, showing a screen.

| When | What they see |
|---|---|
| Sheepdog is not running (`HerdrAppDown`) | **Start Sheepdog**, and, if an agent is installed, **Fix it with an agent**. "If yours runs on another computer, don't start it here" |
| Coordinator starting, stopped or stuck; a failed list | the phone's words and fix |
| The agent is signed out | its login screen; the panel keeps the message with **Copy** |
| herdr-app is too old for something | that button is missing |

**herdr-app features used:** docked block, `agent.focus`, floating window, drawing (T: 100 boxes), new space with an agent, palette, badge, toast. Left out: our own terminal, drawer, menus and sounds.
One missing import stops a whole mod (T), so anything newer than 0.1.12 is read from `import * as herdr`.

## 5. The owner's answer

Today only a paired device or live voice may answer. The panel must not become one: any program can command a mod or replace its code (T).

| Option | An agent that answers itself | A program that attacks on purpose | Lines |
|---|---|---|---|
| **1. Sheepdog.app asks** (`HerdrAppAnswer`): **Answer…** opens it; it loads the question from the daemon and sends your click as a paired device | stopped | not stopped: it can pair as a Mac with no code (C) | ~230 |
| 2. Also Touch ID, and a paired device approves a new Mac | stopped | mostly stopped | +300; someone without a phone can lock themselves out |
| 3. The panel answers | **not stopped** | not stopped | ~20 |

**Recommended: 1.** The link carries only the question's number; no answer is the default button. The app enrols itself at the first answer, as at Pair browser… today.
**After its device is removed it must ask "This Mac was removed. Pair it again?"**; today it enrols again silently (C).

**Sheepdog.app needs macOS 14 and Apple silicon.** What each person sees (`HerdrAppQuestion`):

| Question | With Sheepdog.app | Intel Mac, Linux or no app: a phone or voice key | None of these |
|---|---|---|---|
| Start with this plan? | **Answer…**, or type *start* | "Answer on your phone or by voice", or type *start* | type *start*; the card closes |
| A step kept for you: merge, release, delete, install, paid key, reset | **Answer…** | phone or voice | that step waits; other tasks go on |
| Merge anyway? | **Answer…** | phone or voice | it waits; passing tests merge it without you |
| Save a setting? | **Answer…** | phone or voice | the old value stays |
| An agent's choice between options | the coordinator answers; no card | the same | the same |

Without the app the card has **Pair a phone** and **Add a voice key** (and **Get Sheepdog.app** where it runs) in place of **Answer…**. Except for *start*, saying it in the terminal does not count.

**Stop** confirms, as on the phone. Stop, Resume and New goal use the `sheepdog factory` commands; Resume sends the stored goal unchanged. Saving a setting is a question.

## 6. What still needs the web

On a Mac with Sheepdog.app: nothing but the debug page, for sheepdog's developers. On Linux and Intel: talking, and so **answering by voice**, is on `/voice`. The pages stay.

## 7. Pull requests

**First, in a clean VM** (if it fails): copying `main`, adding our block, a herdr-app update (write the file ourselves); a new space with real agents, signed in and out (show the message with **Copy**); uninstall after a restart
(print the step); `sheepdog://` bringing Sheepdog.app forward (its notification); palette, badge, toast; the panel on 0.1.12.

| PR | Lines | Its test, and what it catches |
|---|---|---|
| 1 `fix(panel): say where to answer a factory question` | ~60 | no answer is sent, by button or key. Fails today |
| 2 `fix(factory): close the start question when work starts` | ~30 | the first plan cancels it, never answers it; a task's question stays open |
| 3 `feat(mac): answer a factory question in Sheepdog.app` | ~230 | the question comes from the daemon, not the link; a closed one sends nothing; a removed Mac stays removed |
| 4 `feat(factory): choose models at the first start` (`--set`) | ~50 | refused once the project exists, else it is a way round Save |
| 5 `feat(panel): welcome, set up with an agent, no browser` | ~270 | always on this Mac; never an agent the factory cannot use |
| 6 `feat(panel): factory projects and the board` | ~260 | which words win when two states are true; Resume keeps the goal |
| 7 `feat(panel): build the layout; palette` (beside 5 and 6) | ~200 | table of layout files: our block once, an edited file untouched and kept at uninstall |
| **Stop: one new person, on a clean Mac, starts a project and answers its first question** | **~1,100** | |
| 8 `feat(panel): the task graph` | ~280 | the phone's graph cases, as shared data |
| 9 `feat(panel): devices, use and updates` | ~190 | a refused change shows the reason and the old value |
| 10 `feat(panel): project settings and models` (with Keys and checks) | ~350 | a proposed value never shows as saved |
| 11 `feat(panel): task page, history, badge and toast` | ~200 | one toast per question, not one per copy of the panel |

About 2,100 lines. **History and project settings stay in the plan, after the trial:** without them something is left for the web. Each PR updates its docs and ends with a look in the VM.
PR 4: a new project's models are all Claude, so someone with only Codex cannot start.

## 8. Questions for the owner

The owner answered yes to all five on 2026-12-11.

1. **Is your window plus one panel the redesign you want?** I suggest yes.
2. **Answer on the Mac through Sheepdog.app (option 1)?** It stops an agent, not an attacker. A Mac owner without a phone or voice key then needs the app; Intel and Linux need a phone or a key. I suggest yes.
3. **May people on our old layout get the new window unasked?** Only if they never edited it. I suggest yes.
4. **May the setup agent choose models at a first start, without your Save?** Later changes still need it. I suggest yes.
5. **May we take our frozen layout out of herdr-app's gallery?** The panel stays listed. I suggest yes.
