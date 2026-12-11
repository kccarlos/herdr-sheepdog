# The factory in herdr-app

Status: proposed 2026-12-11. The Mac half of [factory-ui.md](factory-ui.md), inside the Sheepdog panel of
[desktop-client.md](desktop-client.md). Facts about herdr-app are from the guide it writes itself (version 0.1.21) and were not
tried; "To check first" lists them.

## 1. Who, why, and the smallest version

**Who:** someone who installed sheepdog today, and the owner at their Mac.

**If we skip it:** the factory stays behind a web address or a command that one has to know about. Nothing in the window says it exists.

**The core (the owner):** nobody should have to work out how to configure and start the factory; an agent does it with them.

**Smallest version:** one line in the panel. Press it and a coding agent opens, already told to help set up a factory. When the
project exists, the line becomes the project's name and its state. Press that and the coordinator's terminal comes forward, with
the board beside it in the panel. **No new mod, layout, route, setting or engine state.**

## 2. From install to a running factory

| Step | The person | What happens | New? |
|---|---|---|---|
| 1 | Runs the installer, says yes twice in `sheepdog setup` | The panel is docked on the right | no |
| 2 | Sees **Factory** · Set up with an agent | No voice key is needed for this | PR 2 |
| 3 | Presses it | A tab opens with their coding agent and one message (below) | PR 2 |
| 4 | Answers: which folder, what to build | The agent runs the checks, explains each failure, fixes what they agree to, and starts the project | no: `sheepdog factory --skill` |
| 5 | Presses the project's line, now in the panel | The coordinator's terminal. It says what it understood and asks | PR 3 |
| 6 | Types "start" | It plans, and work begins. No pairing needed: a typed start counts | no |

The message: *"Help me set up a sheepdog factory. Run `<path>/sheepdog factory --skill` and follow it. Ask me which folder, and what I
want built."* The path is the one the panel already finds for **Run setup**.

Which agent: the first installed one in herdr-app's own list, which puts the most used first. It does not have to be one the factory
uses. It runs like any agent, with its normal permission prompts.

```
 No project yet                            A project runs, its line pressed
+----------------------+                  +----------------------------+----------------------+
| Sheepdog         ... |                  |  notes   (its space's tab) | Sheepdog         ... |
| Voice off            |                  |                            | Voice off            |
|----------------------|                  |  > I understood: a search  |----------------------|
| Factory              |                  |    box for your notes.     | notes                |
|  Set up with an agent|                  |    Three questions: ...    |  1 question for you  |
|----------------------|                  |                            |----------------------|
| Message Sheepdog...  |                  |  the coordinator's         | notes board    Close |
|                      |                  |  own terminal              | 2 working, 9/14 done |
| (conversation)       |                  |                            | T7 search box        |
|                      |                  |                            |    review, 18 min    |
+----------------------+                  +----------------------------+----------------------+
```

## 3. What the panel shows

**The factory lines** sit under the voice controls, above the question. One line when there is no unfinished project; else one
per project that is running or stopped, those that need the owner first, at most three, then "2 more on the factory page".
With projects, **Set up with an agent** moves to the ⋯ menu as **New factory project**. The rail does not change.

**A project's line** is its name and the first of these that is true, in the phone's order. A question does not hide the counts: "1 question for you · 2 working".

| State | Words | From |
|---|---|---|
| Open question | "1 question for you" (amber), then the counts | `questions` whose `factory.project` is this one |
| Coordinator at a prompt of its own | "The coordinator is waiting at a prompt" (amber) | `agents`: `coordinator_pane` is blocked |
| Alert | its cause, and its fix on the board (amber when it has a fix, else gray) | `alert` |
| Stopped | "Stopped" | `state` |
| Running, no coordinator | "The coordinator is starting" | `coordinator_pane` is empty |
| No tasks | "No plan yet" | `counts` is empty |
| Else | "2 working · 9 of 14 done" | `counts` |

**Pressing it** runs `agent.focus` on `coordinator_pane` and opens the board over the conversation, the way a card opens today. With
no coordinator only the board opens. **Close** or Esc returns to the conversation.

**The board:** the state and the goal; the alert's fix; this project's questions, in full; the tasks (ref, title, one reason), those
that need the owner first, done ones as a count. One button, **Open the factory page**, for the graph, log, settings and Stop. When the project is stopped, also **Resume with an
agent**: the same tab as in step 3, with a message that names the folder.

**A factory question has no answer buttons here,** and the number keys skip it. Its card says: "Answer on your phone, by voice, or on
the factory page", with **Open the factory page**. For the start question it adds "or tell the coordinator in its terminal". Today
it shows buttons that always fail, because the daemon takes an owner's answer only from a paired device. That rule stays: any
program on the Mac can call the daemon, agents included.

**Found without the panel:** one entry in herdr-app's command palette, "Sheepdog: factory", opens the panel as a dialog. Someone who
kept herdr-app's own layout gets in that way.

## 4. When something is wrong

| What | What they see |
|---|---|
| Daemon not running | Today's screen with **Start Sheepdog**; no factory lines |
| No voice key | Today's "Setup needed" banner, and the factory lines under it |
| No coding agent installed | "No coding agent found. Install Claude Code, Codex or Antigravity CLI, then press again." |
| herdr-app cannot look for agents, or open the tab | "herdr-app could not open an agent. Try again." |
| Folder is not on GitHub, no tests on pull requests, not signed in | The agent says which and what to do. The panel shows nothing: there is no project yet |
| They press **Set up** twice | Two tabs. Accepted |
| They typed "start", so the start card stays open | The line stays amber until the card is answered on the phone, by voice or on the factory page (which needs Sheepdog.app to pair the browser). A limit the phone already has ([factory-ui.md](factory-ui.md), section 4); without a phone it lasts until the project ends. Question 4 |
| A Mac with no phone, no voice and no Sheepdog.app | Work goes on, but nobody can answer the owner's cards there. The card adds: "Install Sheepdog.app, then choose Pair browser in its menu." `sheepdog factory stop` in a terminal needs no pairing |
| They close the coordinator's tab | The engine starts a new one; the line says "is starting" meanwhile |
| `agent.focus` fails | "herdr-app could not show that agent." (today's words, for cards) |
| The task list does not load | "Sheepdog did not answer. Try again." with a button; the line stays |
| Live updates stopped | Today's dashed line; the panel asks every 3 seconds |

## 5. Where each element comes from

| Element | Source | Exists |
|---|---|---|
| Projects, states, counts, alerts | `GET /api/state`, `factory`: `ProjectHead` in `internal/factory/view.go` | yes, already fetched |
| Noticing a change at once | the `factory.changed` event on `/events`, sent on every engine log line or changed project; add its name to `model/events.js` | yes |
| Questions | `GET /api/state`, `questions` with a `factory` object | yes |
| Task list | `GET /api/factory/projects/{id}/graph`, allowed from this computer | yes; new call in `net/http.js` |
| Terminal forward | `agent.focus`, as `focusCommand` in `model/cards.js` | yes |
| The agent tab | herdr-app `knownAgents()` and `tab.new {argv, task}` | yes; new call |
| What the agent knows | `cmd/sheepdog/factory_skill.go` | yes |
| Path of the program | `sheepdogProgram` in `model/host-app.js` | yes |
| Opening the factory page | `model/setup-link.js`, made to take a path | yes |
| Board over the conversation | the panel's `sheet`, as for cards | yes |
| Install, update, uninstall | `internal/panelsync` | yes, unchanged |

## 6. Left out

Answering, Stop, settings, the graph and the log in the panel (the factory page and phone have them); a form for new projects; switching
the panel by itself when a project's space is shown; a Dock badge; toasts; a new or changed layout; herdr-tui (it has no mods, and the factory needs
herdr-core); projects on another computer.

**Not chosen: a board pane split beside the terminal.** Every restart of a coordinator is a new terminal in a new tab, so the old tab would keep a board
with nothing beside it.

## 7. Pull requests

Lines are production lines, without the copy that `make sync-layout` makes.

| PR | Files in `mods/sheepdog` | Lines | Test, and what it catches |
|---|---|---|---|
| 1 `fix(panel): a factory question says where to answer it` | `model/questions.js`, `model/keys.js`, `model/setup-link.js`, `ui/questions.js`, `main.js` | ~60 | a factory question never sends an answer, by button or by key (fails today) |
| 2 `feat(panel): set up a factory with an agent` | new `model/factory.js` and `ui/factory.js`, `ui/panel.js`, `ui/menu.js`, `mod.json`, `main.js` | ~110 | the first *installed* agent is chosen and its message names the right program; none installed gives the fix |
| 3 `feat(panel): factory projects in the panel` | `model/factory.js`, `ui/factory.js`, `model/events.js`, `main.js` | ~110 | one table: each state's words, and which wins when two are true; finished projects are not listed |
| 4 `feat(panel): a project's board` | `net/http.js`, `model/factory.js`, new `ui/board.js`, `main.js` | ~140 | a late answer for another project is dropped; task order |

About 420 lines, in this order. 1 stands alone and can go now. After 3 the factory is usable from a first install; 4 completes the page. Each PR updates `RECIPE.md`;
2 also [desktop.md](../../desktop.md) and [factory.md](../../factory.md). If 2 passes 150 lines, the palette entry goes first.

**To check first (PR 2, in the test VM):** a `tab.new` from a mod delivers `task` to each of the three agents, also with no space open (a fresh install); the palette entry shows;
`agent.focus` shows a coordinator; all of it with no voice key. Then a person new to it goes from installer to a typed "start" with no help.

## 8. Questions for the owner

1. **May the Factory line always be there, also for people who never use the factory?** It is one line. I suggest yes: hiding it needs a
   setting, and a hidden feature is today's problem.
2. **Should a press on the Mac's panel ever count as your answer?** Today it cannot, so that an agent on the Mac cannot answer for you. I
   suggest keeping that.
3. **The Sheepdog layout is a copy of an old herdr-app window (0.1.10).** A new user who says yes in setup misses herdr-app's newer look.
   Should I refresh it, as separate work? It would change the window of everyone who uses it now.
4. **May the start card close by itself once the work has started?** Today it stays open after you type "start", and someone with only a
   Mac cannot easily clear it. It needs a small engine change. I suggest yes.
