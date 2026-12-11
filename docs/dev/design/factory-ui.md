# The factory screens and Settings in the app

Status: proposed 2026-12-10. The iPhone and iPad screens built from [app-factory.md](app-factory.md).
The task graph has its own design, [task-graph.md](task-graph.md). Boards: `FactoryProject…`, `FactoryBoard…`, `FactorySetup…` and `FactorySettings…` in Part 3 of the canvas.

## 1. Who, why, and the smallest version

**Who:** the owner. They set the direction, are often away or on voice, and open the app for half a minute.

**If we skip it:** they send words into a box that never answers, scroll past four buttons to learn whether anything is
wrong, start a project without knowing what happens next, and leave 44 code-named settings alone.

**The core (the owner):** nobody should have to work out how to configure and start the factory; an agent does it with
them. That agent is the project's own coordinator.

**Smallest version:** give a folder and one sentence, press Start. The coordinator opens in its terminal, says what it
understood, asks, proposes settings, and plans only when the owner says start. The engine gets no new state: a coordinator
without a plan already does no work. A project opens its terminal; everything else is on one **Board**.

**The app is a front end.** It shows engine state and sends the engine's own actions. Section 8 gives each element's source.

**Left out:** chat bubbles, a reply command, search, presets, settings for all projects, progress charts, changes to the
Agents list (but its counts), the task page and the models editor.

## 2. The project

**Terminal** (a coordinator runs). Like any other agent's window: its screen, the key bar, the input "Ask the notes
coordinator…". Two things are added:

- The header is the project's name and a **Board** button.
- One status line under it. First that fits: "Can't reach Work Mac. This may be out of date."; "1 question for you"
  (amber); "The coordinator is waiting at a prompt. Answer it with the keys." (amber); the project's alert (amber when it has a fix
  for the owner, else gray); "No plan yet" when there are no tasks; else the counts. A tap opens the ask's card in a sheet, else the Board. It
  replaces the strip above the keys.

**Board.** One scroll: the state and the sentence above; the counts ("2 working · 1 waiting on you · 2 not started ·
9 of 14 done", zeros left out, the same line as in the Agents list); the goal, 2 lines, a tap shows all; one row of
buttons, **Graph** (iPhone) · **Settings** · **New goal** · **Stop**; the asks; the tasks. **New goal** is hidden until a plan
has been applied (no tasks): before that the owner just tells the coordinator, which the engine would not (`engine.go:301`). The
web and the command line still offer it: a limit. At large text sizes the row wraps.
Stop confirms, as today. There is no "Tell the factory" box and no Coordinator button.

**No terminal.** The Board takes its place, with the one thing to do on top:

| State | On top of the Board |
|---|---|
| Stopped | **Resume** · "Resume goes on with the same goal." A failed check shows under it. |
| Finished | **Reopen with a new goal**. A finished project with a live agent keeps Stop. |
| The coordinator is starting or restarting | "The coordinator is starting. This page turns into its terminal." Tasks go on. An alert shows its cause and fix. |
| Loading, offline, gone | Today's texts, with **Try again** |

The terminal replaces the Board only if the owner has not opened the Board themselves; going away keeps the words in
the input. **iPad:** terminal left, Board right, when the pane is 800 pt or wider; else as on iPhone. **VoiceOver:** the
status line is read first, then Board, then the terminal. **Largest text:** the status line wraps, the terminal keeps its
own size, the keys stay at xxxLarge, the input scales. **Dark:** `Theme` and `TerminalTheme` only.

**What the terminal is and is not (checked):**

- A wake never lands in the words being written: the input's draft stays on the phone, and the engine sends only when the
  coordinator has been idle for 20 seconds (`project.go:220`). It *can* arrive while the owner reads or writes, and the
  coordinator then works on that first. The engine's send does not look for text left on the CLI's own line
  (`world.go:292`); the app's send does (`window.go:211`). Only someone typing straight into the terminal can be hit.
- Words sent there **do not reach the project's record.** Say is logged and outlives a restart (`asks.go:164`); the window
  only types (`window.go:215`). A replacement coordinator does not know them. That is an accepted limit for now.
- An ask is answered on its card, never by typing. The card stays one tap away.
- Voice works as on any page. What the voice relays to the coordinator still goes through Say, and waits while the project is stopped.

## 3. Task rows

- Line 1: ref and title. Line 2: **one** reason. With a live run: the step and "worker, 18 min". Without: the waiting
  reason (such as "waiting for quota until 3:04 PM"), else the step. The last decision is on the task page.
- "blocked" turns gray: it waits on the coordinator or a worker, and an open ask moves the task to "waiting on you"
  (`taskStageWhy`). Amber means *you*. The graph's PR 3 must color it the same.
- **not started** (queued and waiting on others, without a review yet) becomes a fold like **done**, closed, with its
  count; open when no other task is active. **done** is newest first, undated last.

## 4. The first minutes: the coordinator sets it up

**Nothing new in the engine's states.** Tasks exist only after `plan apply` (`report.go:50`), so a coordinator that has not
planned starts no worker. It already answers the owner in its terminal and waits for "go" (`coordinator.md`). What is
missing is a greeting, a way to propose a setting, and words any agent can read.

### The initial prompt (PR 5)

Added only when the project has no tasks, where the engine already chooses between the two prompts (`engine.go:1325`). So a new
goal on a project with a plan, and a handoff, do not get these words.

> No plan has been applied yet, so first talk with the owner, in their language. Look at the repo and at
> `{sheepdog} factory settings`. Then say in two or three sentences what you understood and how you would run it, and ask at
> most three short questions: what they want done, fast or saving quota, and what must wait for their yes (such a task gets
> `"gate": "owner"`). Do not ask what you can find out. Ask in plain text, never in a question dialog.
> For a setting worth changing, say why and run `{sheepdog} factory settings propose <name> <value> --why "<why>"`. The owner
> answers on a card; do not wait for it.
> Then run `{sheepdog} factory ask --kind gate "Start with this plan? <the plan in one line>" --option "Start" --option "Not
> yet" --recommend "Start"`, once, so that an owner who left hears of it, and tell them to say start, here or on the card.
> The owner's start counts wherever it comes from: typed here, in an "owner said" wake, on the card, or in the goal. It starts
> the work; it does not answer the card. Until then, do not plan, apply or start anything, however long it takes: silence, a
> question, a maybe or a heartbeat wake is not a yes. If they said it here or by voice, tell them either answer clears the
> card; once the plan is applied, its answer changes nothing.

The words in use are `internal/factory/greeting.md`; without the settings lines until PR 6. The eval moved the card before the
message: with the card last, 11 of 30 greetings never reached the owner.

### What happens when

| Case | Engine, as it is | Result |
|---|---|---|
| The owner says start in the terminal | Words are enough: the coordinator runs `plan apply` | It plans. The card stays open until tapped: nothing cancels a card without a task before the project finishes (`asks.go:520`, `engine.go:877`). Accepted. |
| The owner tells the voice "tell notes to start" | An "owner said" wake. Line 4 of `coordinator.md` (a wake never answers an ask) still holds: the words start the work, the card stays. | It plans |
| The owner tells the voice "start the factory" | Taken before any agent sees it (`supervisor/factory.go:338`): it resumes stopped projects. PR 5 adds one sentence to "No stopped factory project to start.": "If one is waiting to start, answer its question." | Nothing starts; they are told how |
| The owner taps Start | An ordinary `gate` card: push, app and voice as for any other; the answer wakes the coordinator (`flow/asks.go:118`) | It plans. `decision` would not do: that kind goes to the coordinator, not the owner (`flow/asks.go:107`). |
| No reply, or they walked away (CLI, voice, phone) | The card waits. The hourly heartbeat only says "No plan applied yet. Goal: …" (`wake.go:192`); its words do not push, and stay | **It waits, however long.** Each heartbeat costs a short turn. |
| It waits, idle | J9 stops a coordinator only if a delivered wake gets no turn (`project.go:136`); the greeting is not a wake | Not stopped |
| It crashes or restarts before the plan | J7, within J6's caps; no tasks, so the same prompt again. **The conversation is lost**; accepted for now. | It greets again; a Start not yet planned must be said again, and there may be two cards |
| Signed out, out of quota, disk full, stuck at a prompt | J5, J7's wait, J3, J10, as today | Cause and fix on the Board, or the amber line |
| A start check fails | Not started, as today (`engine.go:267`) | The fix, in the sheet |

Start needs a folder and one sentence (`engine.go:237`), as today. The checks stop most first-time users: the folder must be a
GitHub repository they can push to, with a workflow that runs on pull requests (`startcheck.go:266`, `:292`).

**What a careless coordinator could do:** plan on a "maybe". That spends quota and can merge reviewed changes; Stop is one
tap. It cannot change a setting. This is already so today, when it plans at once.

**Starts that nobody watches.** They say go in the goal: "Start now." Three scripts need it once PR 5 lands:
`scripts/e2e/factory-exit-test.sh`, `factory-plan-review.sh` and `factory-retro.sh`. `internal/eval/simfactory*` has no real
coordinator. A stopped project that never had a plan greets again when resumed.

### Once it runs, silence never stops it

| Nobody replies to | What waits today | What goes on |
|---|---|---|
| A card for the owner, about a task | Only that task's merge, after its reviews pass (N31, `rows.go:644`), and the tasks after it | Its work and reviews; every other task |
| A card for the owner, about no task | Nothing | Everything |
| A worker's question | That worker, with no nudge (`rows.go:78`), keeping its slot (`slots.go:109`) | The rest. **The coordinator answers it**, woken at once (`flow/asks.go:107`). |
| Findings of the plan review | The new tasks, for two heartbeats; then they start (`project.go:107`) | Everything else |
| A dialog in the coordinator's CLI | It is ended after `blocked_minutes` and restarted (J10, J7) | Running tasks |
| **A question the coordinator typed in its terminal, or after the owner asked it one** | **The coordinator may sit**, told to "do nothing else until they say go" (`coordinator.md` line 3). Wakes still reach it (J12), and the heartbeat, but it may go on sitting. | The engine starts, reviews and merges planned tasks by itself; recaps, workers' questions and new tasks wait |

So only the last row is wrong, and PR 5 fixes it with words. Line 3 of `coordinator.md` becomes:

> The owner may talk to you here: answer in their language, then go on working. Only when they say to wait, hold what they
> named until they say go. Never stop because nobody replies: decide what is yours, put what only the owner can decide on a
> card, and go on with the rest. An unanswered card is never a yes.

`worker.md` needs no change: its question goes to the coordinator, never to the owner.

### Proposing a setting (PR 6)

`sheepdog factory settings [<project>]` prints name, value, default and explanation (the words of PR 1).
`sheepdog factory settings propose <name> <value> --why "…"` opens the read-back ask that the app's Change opens, with the same
refusals: the body of `ProposeSetting` (`settings.go:62`) without its paired-device check, which then guards only the app's
route. **Opening a card saves nothing:** `answerAskLocked` takes a setting's answer only from the owner, with proof
(`asks.go:351`). A worker's or reviewer's token is refused. After Save the coordinator sees the change in its next wake.

**Why "5" changed nothing on 2026-12-08:** an ask the coordinator opens itself (`factory ask --kind rule`, `asks.go:197`) does
not carry which setting and value, and without that an answer only goes back to the coordinator, which had no command to
change one. (From the code; the live record was not read.) PR 6 refuses `--kind rule` there and names the new command.

### The skill (PR 7)

`hc` prints its skill from the program itself: `hc --skill`, and its help says "Agent? Run: hc --skill". The same here:
**`sheepdog factory --skill`** prints a page written into the program (what the factory is; set one up, start it, look after it;
ask the owner, never answer for them), followed by the text of `sheepdog factory help`. Nothing is installed, and the command
list cannot drift, because it *is* the help. Any agent in herdr can then start a factory for its user: `factory start` from a
terminal without a run's token is the owner's command already (`server.go:616`, `report.go:58`).

### Eval for the prompt

None covers `coordinator.md`. The suite in [eval/README.md](../eval/README.md) scores the voice's orchestrator, and its factory
scenarios (`internal/eval/simfactory_test.go`) simulate a project. PR 5 needs a small one first: old and new prompt, five runs each of a
goal answered "start", a "maybe later", silence with two heartbeats, "start now" in the goal, a start relayed by voice as an "owner said" wake, and a running project whose owner asks
a question and leaves. It passes when a plan comes only after a yes, one Start card is opened, no question dialog is used, and the running one goes on.

### What each part reuses

| Part | Stops at |
|---|---|
| Waiting for start | nothing to build: no plan, no work |
| Telling an owner who left | already there: `factory ask` |
| The greeting, and not stopping | prompt words |
| `settings propose` | already there: `ProposeSetting`, reached by one new verb |
| `settings` | already there: `SettingRows`; a command to print it, since no agent can see a setting's name today |
| The skill | already there: the help text; one short page |

## 5. Settings

**Main page:** "For this project only. You confirm every change." Then three numbers, then **Models** (five rows), then
**More settings**. Main holds standing choices about speed, quality and quota. Of the five the owner changed, two are
here; new defaults cover the other three. The title is "notes settings". Under **Models**: "In order: the first one that can start."

**A row:** the name and the control, and its explanation under them, never behind a tap. Only when changed: "Changed. Default 3." and a small **Back to the
default**. The range shows while the field has focus; VoiceOver always says it.
Change, the read-back card and Save stay: confirming is a safety rule, in code.

**More settings:** three groups, in the order of the table, then **Engine (22)**, a closed fold with the engine's own
timers and retries under five small headings. Nothing is out of reach: there is no command for settings, and `/factory` opens only on the computer itself.

| Setting | Name | Explanation, always shown under the name | Where |
|---|---|---|---|
| `max_running` | Tasks at once | How many tasks the factory works on at the same time. Higher finishes sooner but uses your quota faster; lower is slower and easier to follow. | main |
| `review_rounds` | Reviews before a merge | How many times a change must pass review before it merges. Higher catches more mistakes but takes longer and uses more quota. | main |
| `pool_floor_percent` | Quota to keep | Keeps the last part of your model quota for you. When an account has this percent left or less, no new agent starts on it, and its workers write notes and stop. Higher keeps more; lower lets the factory use more. | main |
| `models.coordinator` | Coordinator models | They plan the project, hand out tasks, and decide what happens when one gets stuck. A stronger model plans better but uses more quota. | main |
| `models.worker` | Worker models | They write the code and fix what reviews find. A stronger model makes fewer mistakes but uses more quota. | main |
| `models.reviewer` | Reviewer models | They check every change before it merges. The model that wrote a change never reviews it, so list at least two. | main |
| `models.plan_reviewer` | Plan checker models | They check a plan before work starts. Not set: a reviewer model does it, if possible not the coordinator's. | main |
| `models.retro` | Second look models | They take a fresh look at a task whose reviews keep failing, and say what to change. | main |
| `task_size_limit` | Largest task | The biggest task the coordinator may plan, in changed lines of code. Higher allows bigger tasks, which are harder to review; lower means more, smaller ones. | Task size |
| `size_cap_factor` | Growth limit | How far a task may grow past its estimate. At 2, a task planned at 100 lines stops after 200, and the coordinator decides. Higher stops fewer tasks. Only for tasks that start later. | Task size |
| `continues_per_task` | Extra chances | When a task stops because it grew too big, ran too long or kept failing its tests, the coordinator may let it go on this many times. At 0 it must be split, restarted or dropped. Counts from its next stop. | Task size |
| `continue_lines` | Extra lines | How many more lines a task that stopped for size may add when it goes on. The fix after a second look gets the same. Higher means fewer stops but bigger changes. | Task size |
| `max_rounds` | Most reviews per try | How many reviews one try at a task may have. If the last one fails, the task stops and the coordinator decides. Higher keeps trying; lower gives up sooner. | Reviews |
| `plan_review_rounds` | Check the plan | 1: a model checks new tasks before work starts, if one can run. 0: work starts at once. | Reviews |
| `retros_per_task` | Second looks per task | When a task's reviews keep failing, a model can take a fresh look at what goes wrong. This is how many looks a task gets. The fix it asks for is checked too, even after the last look; that check uses one up. 0 turns it off. | Reviews |
| `build_hours` | Hours per try | How many hours a worker may work on one try before the task stops and the coordinator decides. Higher suits long tasks; lower catches a stuck one sooner. | Time, tests and disk |
| `ci_fails_per_hour` | Failed tests per hour | GitHub runs a project's tests on each change. When this many of a task's commits fail them within an hour, the task stops and the coordinator decides. Higher is more patient. | Time, tests and disk |
| `flake_reruns` | Test re-runs | Tests sometimes fail by chance. This is how many times failed tests run again before the worker is told to fix them. Higher hides more chance failures; 0 tells it at once. | Time, tests and disk |
| `dispatch_workflow` | Tests to start | Some projects' tests do not start on their own. Name their GitHub workflow file here, such as tests.yml, and the factory starts it when a change shows no tests. Name only one that runs tests: one that deploys or releases would really do it. | Time, tests and disk |
| `ci_stalled_minutes` | Slow tests | When a change's tests have not finished after this many minutes, the coordinator is told to look. Raise it if your tests are slow. | Time, tests and disk |
| `main_red_minutes` | Broken main branch | While tests fail on the main branch, waiting changes do not merge. After this many minutes a worker is told to update its change or fix it. Lower acts sooner. | Time, tests and disk |
| `disk_full_percent` | Full disk | When the disk is this percent full, no new agent starts and you are told. Lower leaves more room free. | Time, tests and disk |
| `start_minutes` | Time to start | How many minutes an agent gets to start up. One that is not ready by then is closed. Raise it if your computer is slow. | Engine: Agents |
| `idle_grace_seconds` | Pause before moving on | How many seconds an agent must be still before the factory takes its turn as finished. Higher avoids mistaking a short pause for the end; lower moves on sooner. | Engine: Agents |
| `quiet_minutes` | Silent agent | An agent that shows no sign of life for this many minutes is interrupted, and a worker that waits without reporting gets a reminder. Lower finds stuck agents sooner but may disturb slow work. | Engine: Agents |
| `interrupt_seconds` | Wait after interrupting | A silent agent that was interrupted gets this many seconds to react; then it is closed. Higher gives it more time to recover. | Engine: Agents |
| `blocked_minutes` | Stuck at a question | How many minutes an agent may wait at a question from its own program, such as a permission, before it is closed. Higher gives you longer to answer it. | Engine: Agents |
| `worker_restarts` | Worker restarts | How many times a worker that crashed or closed early is started again on one try. After that the coordinator decides. Higher keeps trying; lower asks sooner. | Engine: Agents |
| `review_minutes` | Time for a review | How many minutes one review, or one check of a plan, may take before it is stopped. Raise it if your changes are large. | Engine: Reviews |
| `reviewer_retries` | Review retries | How many times a review that ended without a result is run again. After that the coordinator decides. Higher keeps trying; lower asks sooner. | Engine: Reviews |
| `retro_after_rounds_with_majors` | Failing reviews in a row | After this many reviews in a row with serious problems, a task gets a second look, or the coordinator decides. Lower steps in sooner. | Engine: Reviews |
| `retro_from_round` | Earliest second look | Which review can first lead to that second look. At 3, the first two may fail without one. Higher lets a worker try longer alone. | Engine: Reviews |
| `second_reviewer` | Old second reviewer | An older setting that picks the second reviewer model. It does nothing once you have changed Reviewer models; use those instead. | Engine: Reviews |
| `design_gate` | Design approval | With "owner", a task planned as a design waits for your approval. The coordinator does not plan such tasks today, so this changes nothing yet. | Engine: Reviews |
| `coordinator_starts_per_hour` | Starts per hour | How many times an hour the coordinator may be started. It keeps one that crashes again and again from burning quota. Higher keeps trying longer. | Engine: The coordinator |
| `coordinator_gap_minutes` | Pause between starts | How many minutes must pass between two starts of the coordinator. Higher saves quota when it keeps crashing; lower brings it back sooner. | Engine: The coordinator |
| `coordinator_silent_minutes` | Silent coordinator | When the coordinator is told something and does nothing for this many minutes, it is restarted. Lower recovers sooner; higher waits longer before giving up on it. | Engine: The coordinator |
| `heartbeat_minutes` | Regular check | When nothing has come up for this many minutes, the coordinator is asked to look over all tasks. Lower finds forgotten tasks sooner but uses more quota. | Engine: The coordinator |
| `handoff_minutes` | Time to write notes | When quota runs low, a worker writes notes so the work can go on later. This is how many minutes it gets before it is closed. Higher leaves better notes but uses a little more quota. | Engine: Quota |
| `pool_minutes` | Quota check | How many minutes the factory trusts its last look at your quota. Lower notices sooner that an account runs low; higher looks less often. | Engine: Quota |
| `checks_grace_minutes` | Wait for GitHub | How many minutes to give GitHub to start a change's tests before deciding that there are none. Raise it if your tests start slowly. | Engine: Retries and cleanup |
| `ensure_failures` | Failures before help | When a step fails, such as opening a terminal or a request to GitHub, the factory tries it again. After this many failures in a row it stops and tells the coordinator. Higher tries longer. | Engine: Retries and cleanup |
| `ensure_backoff_minutes` | Wait before a retry | How many minutes to wait before trying a failed step again, or restarting a crashed worker. The wait doubles each time. Higher is gentler on a service that is down. | Engine: Retries and cleanup |
| `sweep_minutes` | Cleanup | How often, in minutes, the factory looks for terminals, folders and branches that were left behind, and tells the coordinator. Lower finds them sooner. | Engine: Retries and cleanup |

**Where the words live: in the daemon.** `SettingRow` already feeds the web, the app and the read-back question.
`label` becomes the Name, so voice also reads "This project: Tasks at once 6 (now 5). Save?". Three new optional fields:
`help`, `unit` (minutes, seconds or percent: the read-back and refusals say it, the name does not) and `group` (`main`, a group's name, or `Engine: ` and a heading; empty: Engine). The web shows both. A test fails when a setting has no words, a name holds a unit, or a group is unknown.

| Versions | Result |
|---|---|
| New app, older daemon (no row has `help`) | Today's layout and labels, with the old fold. |
| Older app, newer daemon | Today's layout with the new names. `top` does not change (the web's New project form uses it too). |
| New app, a setting or group it does not know | Shown under the group the daemon names. |

The facts sent to the coordinator keep the code names (`Changed()`), so no prompt changes.

## 6. For the owner to decide (nothing here is changed)

1. **Out of Claude quota, everything waits.** Quota is per account, so a second Claude model is no fallback (`pool.go`,
   `poolProvider`). A model from another CLI in Worker and Reviewer models is.
2. **A plan may start unchecked:** when no plan checker can run, the plan is accepted (`acceptPlanLocked`).
3. **`design_gate` looks like a safety and is not:** the coordinator's prompt never mentions design tasks.

## 7. Pull requests

| PR | Files | Production lines | Tests first |
|---|---|---|---|
| 1 `feat(factory): say what each setting changes` | `flow/settings.go`, new `flow/settings_words.go`, `flow/asks.go`, `web/factory/settings.js` | ~210 | every row has a label and help; 22 have an Engine group; no unit in a name; read-back and refusals use the label; `Changed()` is unchanged; web draws help and groups |
| 2 `feat(ios): settings in plain words` | kit `Factory.swift`, `FactorySettingsView`, `FactoryTaskView` (white bands, the second ref) | ~190 | decode with and without the new fields; old daemon looks as today; the Engine fold; UI: More, change, confirm |
| 3 `feat(ios): short task rows` | kit `FactoryProjectBoard.swift`, `FactoryProjectView` | ~100 | the reason for each stage; gray blocked; the folds; done order |
| 4 `feat(ios): a project opens its terminal` | `FactoryProjectView` (becomes the Board), `FactoryCoordinatorView`, kit `FactoryCoordinatorWindow.swift`, `FactoryProjectBoard.swift`, `FactoryAgentsList.swift` | ~280 | the status line for each state, in order; terminal or Board for each state; a draft survives a restart; counts add up; UI: Board, the ask sheet, Stop confirms |
| 4b `feat(ios): terminal and board side by side` | `IPadRootView`, the two views | ~90 | 800 pt on either side; rotate with a draft |
| 5 `feat(factory): the coordinator greets a new project` | a new prompt text, `coordinator.md`, `engine.go`, `supervisor/factory.go` (one sentence), the three e2e scripts | ~40 | the new text is used only with no tasks; a handoff and a new goal do not have it; the eval above |
| 5a `test(eval): the coordinator's first minutes`, before 5 | `internal/eval` | 0 (tests, ~200) | the eval above, run on the old prompt |
| 6 `feat(factory): propose a setting from the command line` | `settings.go`, `report.go`, `asks.go`, `cmd/sheepdog/factory.go`, `internal/web` | ~150 | opens the card and saves nothing; every refusal of the app's route; worker and reviewer refused; a second proposal replaces the first; `ask --kind rule` refused |
| 7 `feat(factory): a skill for agents` | `cmd/sheepdog/factory.go`, one text | ~25 | prints the page and the whole help; every command it names exists |
| 8 `feat(ios): a shorter New project` | `FactoryNewProjectSheet`, kit `FactoryNewProjectForm.swift` | ~120 | checks run when the folder and goal are there; a late result for another folder is dropped; only problems show; UI: Start lands in the terminal |

**Order, engine first.** 1 → 6 → 5a → 5; 7 after 6. 2 after 1. The graph's PR 3 lands before 3 → 4 → 4b (it adds **Graph**; PR 4 moves
it to the Board's row). 8 after 4. **First version: 1, 6, 5a, 5, 4.** Until 4 lands, the greeting waits behind
today's Coordinator button.

Update: `FactorySettingsUITests` and extensions, `FactoryProjectBoardUITests`, `IPadFactoryUITests`, `FactoryTaskAndGoalUITests`,
`FactoryNewProjectUITests`; `FactorySayKeyboardUITests` goes. PR 1 updates CONFIG.md, `docs/factory.md`, engine-v2 `design.md` and
[slice14-wording.md](canvas/slice14-wording.md); 2, 4 and 5, `docs/iphone-app.md` and [app-factory.md](app-factory.md).

## 8. Where each element comes from

Files: `view.go` and `asks.go` are in `internal/factory`, `server.go` in `internal/web`.

| Element | Source | Exists |
|---|---|---|
| Project name, state chip, goal | `ProjectHead`, `view.go:53`, from `projectHeadOf` `:201` | yes |
| Terminal or Board | `coordinator_pane`, `view.go:211`; "is starting" is `running` without it | yes |
| The terminal, keys and input | `FactoryCoordinatorView`; `/api/agents/{pane}/screen` and `/input`, `server.go:528` | yes |
| "Can't reach Work Mac" | the app's own link to that computer | yes |
| "1 question for you", the ask card | `GET /api/factory/asks`, `server.go:587`; `ApprovalCardView` | yes |
| "waiting at a prompt" | the blocked coordinator, `FactoryHeadCard`'s dialog | yes |
| Alert, cause and fix | `projectAlert`, `view.go:178` | yes |
| "No plan yet", the counts | `counts`, `view.go:214` | yes |
| Task rows | `GET …/graph`, `taskStageWhy`, `view.go:480`; "worker, 18 min": `view.go:313` | yes |
| Settings | `GET` and `POST …/settings`, `server.go:585` | yes; words PR 1. "Changed. Default 3." compares `value` and `default` |
| New goal, Reopen, Resume | `POST …/projects/start`, `server.go:579` | yes |
| Stop | `POST …/projects/stop`, `server.go:580` | yes |
| Folder list | `GET /api/spaces`, `server.go:530` | yes |
| Failed check and its fix | `POST …/projects/check`, `server.go:578` | yes |
| Start, in the sheet | `POST …/projects/start`, `server.go:579` | yes |
| The greeting in the terminal | the coordinator's own words, prompted | PR 5 |
| The card: Start, Not yet | `GET /api/factory/asks`, an ordinary `gate` ask | yes; opened by PR 5. Left open after a spoken start, it keeps the status line amber: accepted |
| The setting's card: Save, Keep current | `ProposeSetting`'s ask, `settings.go:62` | yes; from the coordinator PR 6 |
