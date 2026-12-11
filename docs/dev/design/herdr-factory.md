# The factory in herdr-app

Status: proposed 2026-12-11, revised after a review the same day. The Mac half of [factory-ui.md](factory-ui.md), inside the
Sheepdog panel of [desktop-client.md](desktop-client.md). Nothing here was tried in herdr-app: facts about it are from the guide it
writes itself (0.1.21), and section 6 lists what to check first.

## 1. Who, why, and the smallest version

**Who:** someone who installed sheepdog today, and the owner at their Mac.

**If we skip it:** the factory stays behind a web address or a command that one has to know about. Nothing in the window says it exists.

**The core (the owner):** nobody should have to work out how to configure and start the factory; an agent does it with them.

**Smallest version:** one line in the panel. Press it and a coding agent opens, already told to help set up a factory. When the
project exists, its name and state are in the panel. Press that and the coordinator's terminal comes forward, with the board beside
it in the panel. The engine keeps no new state; one command gets one new flag (section 3).

**Why a mod and not a layout.** herdr-app's own layouts cannot be changed, and a changed copy stops getting herdr-app's updates (ours is still of 0.1.10).
The Sheepdog panel is already a mod, which works in any layout and which our layout already shows, so the factory goes there.

## 2. From install to a running factory

| Step | The person | What happens | New? |
|---|---|---|---|
| 1 | Runs the installer, then `sheepdog setup` | The panel is docked on the right. Setup's last lines add: "Factory: in herdr-app's Sheepdog panel, press Set up with an agent." | PR 3 |
| 2 | Sees **Factory** · Set up with an agent | No voice key is needed for this | PR 3 |
| 3 | Presses it | A new space on this Mac opens with a coding agent and one message (below) | PR 3 |
| 4 | Answers: which folder, what to build | The agent runs the checks, explains each failure, fixes what they agree to, chooses models they have, and starts the project | PR 2 |
| 5 | Presses the project's line, now in the panel | The coordinator's terminal. It says what it understood and asks | PR 4 |
| 6 | Types "start" | It plans, and work begins. No pairing needed: a typed start counts | no |

The message: *"Help me set up a sheepdog factory. Run `<path>/sheepdog factory --skill` and follow it. Ask me which folder, and what I
want built."* The path is the one the panel already finds for **Run setup**.

**Which agent:** the first installed one in herdr-app's list. It need not be one the factory uses. **Where:** `space.new` with
`machine: ""` and the home folder. A new tab would open in the selected space, which can be on another computer or a project's own.

```
 No project yet                            A project runs, its line pressed
+----------------------+                  +----------------------------+----------------------+
| Sheepdog         ... |                  |  notes   (its space's tab) | Sheepdog         ... |
| Voice off            |                  |                            | Voice off            |
|----------------------|                  |  > I understood: a search  |----------------------|
| Factory              |                  |    box for your notes.     | Factory  New project |
|  Set up with an agent|                  |    Shall I start?          |  notes  2 working    |
|----------------------|                  |                            |----------------------|
| Message Sheepdog...  |                  |                            | Message Sheepdog...  |
|----------------------|                  |                            |----------------------|
| (conversation)       |                  |  the coordinator's         | notes board    Close |
|                      |                  |  own terminal              | T7 search box        |
|                      |                  |                            |    review, 18 min    |
+----------------------+                  +----------------------------+----------------------+
```

## 3. Someone without Claude Code

A new project's coordinator, worker and reviewer are all Claude. With only Codex or Antigravity CLI the checks fail and say "install Claude
Code", and the agent cannot choose other models. The engine can (`StartSet`), but only the page's start, which needs pairing, reaches it.

**The change:** `sheepdog factory start` takes `--set name=value`, as often as needed, and the local start route passes it to
`StartSet`, as it already does for `--max-running`:

```
sheepdog factory start <folder> --goal "…" --set models.coordinator=codex/<model>/medium \
  --set models.worker=codex/<model>/medium --set models.reviewer=codex/<another model>/medium
```

`StartSet` takes only the models and the number of tasks at once, only on a first start, and runs the same checks before it
writes anything. Changing a running project still needs the owner's Save.

**The skill adds:** a FAIL about Claude Code only concerns the default models; when the owner uses another, start with `--set`, tell them which
models, and give the reviewer a different model from the worker, or no task can start. Also: with no GitHub repository, or no tests
on its pull requests, offer to make them.

**Limit:** Codex cannot check plans or take the second look, so with Codex alone those two steps are skipped, as the engine does today.

## 4. What the panel shows

**The factory lines** sit under the voice controls, above the question: a heading with **New project** (step 3 again), then one line per
running or stopped project, those that need the owner first, at most three, then "2 more". While a question is open only the first
line shows, with "+2". Their height counts in the panel's budget (`resolvePanelLayout`). The rail does not change.

**A project's line** is its name and the first of these that is true:

| State | Words | From `/api/state` |
|---|---|---|
| Open question | "1 question for you" (amber), then the counts | `questions` whose `factory.project` is this one |
| Coordinator at a prompt of its own | "The coordinator is waiting at a prompt" (amber) | `agents`: `coordinator_pane` is blocked |
| Alert | its cause (amber when it has a fix, else gray) | `alert` |
| Stopped | "Stopped" | `state` |
| Running, no coordinator | "The coordinator is starting" | `coordinator_pane` is empty |
| No tasks | "No plan yet" | `counts` is empty |
| Else | "2 working · 9 of 14 done" | `counts` |

**Pressing it** runs `agent.focus` on `coordinator_pane` and opens the board over the conversation, the way a card opens today. With
no coordinator only the board opens. **Close** or Esc goes back.

**The board:** the state and goal, the alert's fix, the tasks (title and one reason; those that need the owner first, done ones as
a count), and **Open the factory page** for everything else, Resume included.

**A factory question has no answer buttons here.** Today it has buttons that always fail, because the daemon takes an owner's answer only from a
paired device. That rule stays: any program on the Mac can call the daemon, agents included. Its card says "Answer on your phone, by voice, or on
the factory page", with **Open the factory page**; the start question adds "or tell the coordinator in its terminal". Folded, its bar says
"Open", not "Answer". While it is the first question, keys 1 to 9 do nothing: they neither answer the next one nor send a suggested reply.

## 5. When something is wrong

| What | What they see |
|---|---|
| Daemon not running | Today's screen with **Start Sheepdog**; no factory lines |
| No coding agent installed | "No coding agent found. Install Claude Code, Codex or Antigravity CLI, then press again." |
| The agent is signed out, or asks to trust the folder | Its own screen, in front of them. The message may be lost; then they close the space and press again |
| herdr-app cannot look for agents, is too old to, or cannot open the space | "herdr-app could not open an agent." The rest of the panel works |
| A check fails, or the models are refused | The agent says which and what to do. There is no project yet, so no line |
| They typed "start" and the start card stays | Question 2. Until then it clears from the phone, by voice or on the factory page |
| A Mac with no phone, no voice and no Sheepdog.app | Work goes on, but nobody can answer cards. The card adds: "Install Sheepdog.app, then choose Pair browser in its menu." |
| `agent.focus` fails | "herdr-app could not show that agent." (today's words) |
| The task list does not load | "Sheepdog did not answer. Try again." with a button; the line stays |

**Left out:** answering, Resume, Stop, settings, graph and log in the panel (the page and the phone have them); a palette entry; a board in a split pane
(a restarted coordinator gets a new tab, and the old one would keep a lone board); herdr-tui, which has no mods; projects on other computers.

## 6. Pull requests

**First, in a clean test VM, before PR 3:**

1. Does the panel dock itself in herdr-app's standard layout the first time? If so, our old layout copy and setup's switch question may go.
2. Does `space.new` with `task` deliver the message to each of the three agents, also when signed out?
3. Does `agent.focus` show a coordinator in another space?
4. Which herdr-app first had `knownAgents`? The panel imports by name, so a missing one must not break the whole panel.

| PR | Files | Lines | Test, and what it catches |
|---|---|---|---|
| 1 `fix(panel): a factory question says where to answer it` | in `model/`: `questions.js` (the refusal, in `createAnswers.answer`), `keys.js`, `presentation.js` (the card's height without buttons), `setup-link.js`; `ui/questions.js`, `main.js` | ~70 | a factory question sends no answer; a digit does nothing while it is first. Both fail today |
| 2 `feat(factory): choose models at the first start` | `cmd/sheepdog/factory.go`, `factory_skill.go`, `internal/web/factory.go` | ~40 | a start through the local route with only Codex signed in is refused without `--set` and works with it; a run's token is still refused |
| 3 `feat(panel): set up a factory with an agent` | new `model/factory.js` and `ui/factory.js`; `model/layout.js`, `ui/panel.js`, `main.js`; setup's last lines | ~100 | not the first agent but the first *installed* one, always on this computer; none gives the fix |
| 4 `feat(panel): factory projects in the panel` | `model/factory.js`, `ui/factory.js`, `model/events.js` (`factory.changed`), `main.js` | ~100 | one table: which words win when two states are true; finished projects are not listed |
| 5 `feat(panel): a project's board` | `net/http.js` (the graph route, already open to this computer), `model/factory.js`, new `ui/board.js`, `main.js` | ~110 | a late answer for another project is dropped; the needy task is first |

Panel files are in `mods/sheepdog`. About 420 lines, without the copy that `make sync-layout` makes. PRs 1 and 2 stand alone and can go now. After 4 a first-time user
can go all the way: one new person does, without help, with and without Claude Code. PR 5 comes after that. Each PR updates its docs.

## 7. Questions for the owner

1. **Should we refresh or drop our Sheepdog layout?** It copies an old herdr-app window (0.1.10), and it is the first thing a new user
   sees. I suggest: drop it if check 1 says the panel docks itself, else refresh it. Either changes the window of people who use it now.
2. **May the start card close by itself once the work has started?** Today it stays after you type "start", and someone with only a Mac
   cannot easily clear it. A small engine change; I suggest yes.
3. **May the agent choose the models at a first start, without your Save?** It tells you which. Later changes still need your Save. I suggest yes: otherwise
   someone without Claude Code cannot start from here.
4. **May the Factory line always be there, also for people who never use the factory?** I suggest yes: it is one line.
