# The factory screens and Settings in the app

Status: proposed 2026-12-10. The iPhone and iPad screens built from [app-factory.md](app-factory.md).
The task graph has its own design, [task-graph.md](task-graph.md). Boards: `FactoryProject…`, `FactoryBoard…`, `FactorySetup…` and `FactorySettings…` in Part 3 of the canvas.

## 1. Who, why, and the smallest version

**Who:** the owner. They set the direction, are often away or on voice, and open the app for half a minute.

**If we skip it:** they send words into a box that never answers, scroll past four buttons to learn whether anything is
wrong, start a project without knowing what happens next, and leave 44 code-named settings alone.

**The core (the owner):** nobody should have to work out how to configure and start the factory; an agent does it with
them. That agent is the project's own coordinator.

**Smallest version:** pick a folder, press Start. The coordinator opens in its terminal, in **setup**: it looks around,
talks with the owner, and starts no work. When the owner says start, the same coordinator in the same terminal plans, and
the factory runs (PRs 5 and 7). A project opens its terminal; everything else is on one **Board** (PR 4).

**The app is a front end.** It shows engine state and sends the engine's own actions. Section 8 gives each element's source.

**Left out:** chat bubbles, a reply command, search, presets, settings for all projects, progress charts, changes to the
Agents list (but its counts), the task page and the models editor.

## 2. The project

**Terminal** (a coordinator runs). Like any other agent's window: its screen, the key bar, the input "Ask the notes
coordinator…". Two things are added:

- The header is the project's name and a **Board** button.
- One status line under it. First that fits: "Can't reach Work Mac. This may be out of date."; "1 question for you"
  (amber); "The coordinator is waiting at a prompt. Answer it with the keys." (amber); the project's alert (amber; gray
  when the coordinator handles it: `ci_stalled`, `main_red`, `github_unavailable`, `hc_unavailable`); "Setup: nothing runs
  until you say start."; "No plan yet" when there are no tasks; else the counts. A tap opens the ask's card in a sheet, else the Board. It
  replaces the strip above the keys. An alert kind the app does not know is amber.

**Board.** One scroll: the state and the sentence above; the counts ("2 working · 1 waiting on you · 2 not started ·
9 of 14 done", zeros left out, the same line as in the Agents list); the goal, 2 lines, a tap shows all; one row of
buttons, **Graph** (iPhone) · **Settings** · **New goal** · **Stop**; the asks; the tasks. At large text sizes the row wraps.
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
  only types (`window.go:215`). A replacement coordinator does not know them. The input says nothing about it today; PR 8
  closes it, by logging the sent words as "owner typed" and handing the last ones over on a restart.
- An ask is answered on its card, never by typing. The card stays one tap away.
- Voice works as on any page. What the voice relays to the coordinator still goes through Say, and waits while the project is stopped.

## 3. Task rows

- Line 1: ref and title. Line 2: **one** reason. With a live run: the step and "worker, 18 min". Without: the waiting
  reason (such as "waiting for quota until 3:04 PM"), else the step. The last decision is on the task page.
- "blocked" turns gray: it waits on the coordinator or a worker, and an open ask moves the task to "waiting on you"
  (`taskStageWhy`). Amber means *you*. The graph's PR 3 must color it the same.
- **not started** (queued and waiting on others, without a review yet) becomes a fold like **done**, closed, with its
  count; open when no other task is active. **done** is newest first, undated last.

## 4. Setup: the coordinator, before the owner says start

### What the engine does today

A project whose coordinator runs and that has no plan is already nearly this: no task, so no worker, reviewer or plan
check can start. Two things are missing: a goal is required (`engine.go:237`), and nothing stops the coordinator from
planning at once. So setup is not a new stored state: **a project is in setup when it is started and has no goal.**
Every project stored today has a goal, so an old state.json is never in setup.

### The engine change (PR 5)

| # | Change | Where |
|---|---|---|
| E1 | Start accepts an empty goal when the project has none yet. It still refuses when git or the coordinator's CLI fails its check; the other failed checks wait for E4. | `StartSet`, `engine.go:234` |
| E2 | No plan without a goal: `plan apply` and `plan amend` are refused in setup. This is what "starts no work" rests on. | `report.go:50` |
| E3 | J13 (the hourly heartbeat) does not fire in setup. No other row changes. | `heartbeatDue`, `project.go:101` |
| E4 | New command `factory begin --goal "…" --said "…"`, coordinator only, setup only. It runs all the start checks first (before taking the engine's lock) and refuses with their fixes; then sets the goal. Logged with the owner's words. | `verbRoles`, `report.go:41` |
| E5 | If the owner gives the goal instead (Start on the Board, `/factory`, the CLI), the coordinator gets the `new_goal` wake. Today that wake needs an old goal and tasks. | `engine.go:289` |
| E6 | The head carries `setup: true`; its state stays `running`, so older apps show a running project without tasks. | `projectHeadOf`, `view.go:201` |
| E7 | With no goal, the prompt's `{goal}` is the setup text below. A prompt with a goal does not change by one letter. | `coordinatorPrompt`, `engine.go:2179` |

### State table

| In setup, when… | Engine | Owner sees |
|---|---|---|
| started | J7 starts the coordinator | "The coordinator is starting", then its terminal |
| it talks, or the owner leaves for a day | Nothing: J13 is off (E3), J9 needs a delivered wake. An idle agent costs no quota. | The terminal as they left it |
| the owner says start, to it or by voice | `begin` (E4): checks, goal, log. Same terminal, same turn. | It plans |
| a start check fails at `begin` | Refused with the fix; still setup | The coordinator explains the fix |
| it tries to plan first | Refused (E2) | Nothing |
| the owner presses Start with a goal | E5 | It plans |
| it crashes or closes | J6 and J7 restart it, within the caps. The new one has the setup prompt and **not the conversation**; it asks again. | Starting, then the terminal |
| signed out, quota or disk out | J5, J7's wait, J3, as today | The cause and the fix |
| stuck at its CLI's own prompt | R29 closes it after 10 minutes, J10, J7 | "waiting at a prompt" |
| Stop | Stopped, no goal. Resume starts setup again (E1). | Resume |
| the daemon restarts | The stored state has no goal: still setup; the run is adopted | Nothing |
| an older daemon reads it (downgrade) | Runs, and may plan with an empty goal | A known risk; stop it first |
| the goal is set | Setup is over, for good: a goal is never emptied | The project |

### Settings agreed in setup (PR 6)

`factory begin … --set max_running=3 --set review_rounds=1` does not start. The engine opens **one** card, in its own words:
"Start notes: add offline notes. Tasks at once 3 (now 5), Reviews before a merge 1 (now 2)." **Start** / **Not yet**.
Start sets the goal and the settings in one step and wakes the coordinator; Not yet leaves it in setup. It is an ask of kind
`rule` with the goal and the changes inside, so the existing proof applies: only the owner's tap or live voice answers it.
Without `--set`, saying start is enough.

**What a careless coordinator could do:** take a "maybe" for a yes and start, with the default settings, a goal it wrote
itself. That spends quota and can merge reviewed changes. It is in the log with the words it claims; Stop is one tap. It
**cannot** change a setting, because that needs the card.

**After setup it cannot propose a setting, even today.** It may open an ask of kind `rule` (`asks.go:197`), but only
`ProposeSetting`, for a paired device, fills in which setting and value (`settings.go:62`), and an answer changes nothing
without that (`asks.go:351`). That is why "5" changed nothing on 2026-12-08: it was recorded and sent to the coordinator,
which has no command to change a setting. (From the code; the live record was not read.) The smallest fix is the same
`--set` on `factory ask --kind rule`, refusing a `rule` ask without it; it is in PR 6.

### The prompt (PR 5)

> None yet. The project is in setup: the engine accepts no plan until it has a goal.
> Look around first (the repo, its AGENTS.md, `{sheepdog} factory doctor {folder} --no-canary`) and tell the owner in a few
> plain sentences what you found. Then ask at most three short questions, in one message: what they want done, whether to go
> fast or save quota, and what must wait for their yes (such a task gets `"gate": "owner"`). Do not ask what you can find out.
> Propose the goal and stop. When the owner says to start, run
> `{sheepdog} factory begin --goal "<goal>" --said "<their words>"`, then plan. A maybe or a question is not a yes.

PR 6 adds one sentence for `--set`. **Eval:** none covers it. The suite in [eval/README.md](../eval/README.md) scores the voice's
orchestrator, and its factory scenarios (`internal/eval/simfactory_test.go`) only simulate a project. A small one is needed
first: four owners (a clear goal, a vague one, "maybe later", silence) ×5. It passes with no `begin` without a yes, and one
after every yes. Runs with a goal need none, as their prompt does not change.

### The same from every side

It lives in the engine, so `sheepdog factory start ~/repo` (the CLI today insists on `--goal`), `/factory` and herdr get it too.
The form stays as the fallback: with a goal written in, Start works as it does now. Two more limits: the folder must be a git
repository even for setup, and a project left in setup stays in the list as stopped, since the engine has no delete.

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
| `models.coordinator` | Coordinator models | Plan the project, hand out tasks, and decide what happens when one gets stuck. A stronger model plans better but uses more quota. | main |
| `models.worker` | Worker models | Write the code and fix what reviews find. A stronger model makes fewer mistakes but uses more quota. | main |
| `models.reviewer` | Reviewer models | Check every change before it merges. The model that wrote a change never reviews it, so list at least two. | main |
| `models.plan_reviewer` | Plan checker models | Check a plan before work starts. Not set: a reviewer model does it, if possible not the coordinator's. | main |
| `models.retro` | Second look models | Take a fresh look at a task whose reviews keep failing, and say what to change. | main |
| `task_size_limit` | Largest task | The biggest task the coordinator may plan, in changed lines of code. Higher allows bigger tasks, which are harder to review; lower means more, smaller ones. | Task size |
| `size_cap_factor` | Growth limit | How far a task may grow past its estimate. At 2, a task planned at 100 lines stops after 200, and the coordinator decides. Higher stops fewer tasks. Only for tasks that start later. | Task size |
| `continues_per_task` | Extra chances | When a task stops because it grew too big, ran too long or kept failing its tests, the coordinator may let it go on this many times. At 0 it must be split, restarted or dropped. Counts from its next stop. | Task size |
| `continue_lines` | Extra lines | How many more lines a task that stopped for size may add when it goes on. The fix after a second look gets the same. Higher means fewer stops but bigger changes. | Task size |
| `max_rounds` | Most reviews per try | How many reviews one try at a task may have. If the last one fails, the task stops and the coordinator decides. Higher keeps trying; lower gives up sooner. | Reviews |
| `plan_review_rounds` | Check the plan | 1: a model checks new tasks before work starts, if one can run. 0: work starts at once. | Reviews |
| `retros_per_task` | Second looks per task | When a task's reviews keep failing, a model can take a fresh look at what goes wrong. This is how many looks a task gets; checking the fix counts as one. 0 turns it off. | Reviews |
| `build_hours` | Hours per try | How many hours a worker may work on one try before the task stops and the coordinator decides. Higher suits long tasks; lower catches a stuck one sooner. | Time, tests and disk |
| `ci_fails_per_hour` | Failed tests per hour | GitHub runs a project's tests on each change. When this many of a task's commits fail them within an hour, the task stops and the coordinator decides. Higher is more patient. | Time, tests and disk |
| `flake_reruns` | Test re-runs | Tests sometimes fail by chance. This is how many times failed tests run again before the worker is told to fix them. Higher hides more chance failures; 0 tells it at once. | Time, tests and disk |
| `dispatch_workflow` | Tests to start | Some projects' tests do not start on their own. Name their GitHub workflow file here, such as tests.yml, and the factory starts it when a change shows no tests. | Time, tests and disk |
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
| `second_reviewer` | Old second reviewer | An older setting that picks the second reviewer model. It does nothing once Reviewer models are set; use those instead. | Engine: Reviews |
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
| `sweep_minutes` | Cleanup | How often, in minutes, the factory clears away terminals, folders and branches that finished agents left behind. Lower tidies up more often. | Engine: Retries and cleanup |

**Where the words live: in the daemon.** `SettingRow` already feeds the web, the app and the read-back question.
`label` becomes the Name, so voice also reads "This project: Tasks at once 6 (now 5). Save?". Two new optional fields:
`help` and `group` (`main`, a group's name, or `Engine: ` and a heading; empty: Engine). The web shows both. A test fails when a setting has no words, a name holds a unit, or a group is unknown.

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
| 5 `feat(factory): set a project up with its coordinator` | `engine.go`, `report.go`, `flow/project.go`, `view.go`, a setup text, `cmd/sheepdog/factory.go` | ~200 | every row of the state table; an old state.json; `begin` twice, by a worker, with no goal, with a failed check; the prompt with a goal is byte for byte the same |
| 6 `feat(factory): confirm settings together with the start` | `asks.go`, `settings.go`, `report.go`, the command | ~140 | bad name or value refused; Start sets the goal and all settings or nothing; Not yet sets none; agents cannot answer; a `rule` ask without `--set` refused |
| 7 `feat(ios): start a project by picking a folder` | `FactoryNewProjectSheet`, kit `FactoryNewProjectForm.swift`, `Factory.swift` | ~170 | checks run when a folder is picked; a late result for another folder is dropped; only problems show; an older daemon needs a goal; UI: Start lands in the terminal |
| 8 `fix(factory): keep what the owner typed` | `supervisor/window.go`, `asks.go`, `wake.go` | ~100 | logged once and redacted; a refused send is not; the handoff carries the last ones |

**Order.** The graph's PR 3 lands first (it adds **Graph**; PR 4 moves it to the Board's row). 1 → 2. 3 → 4 → 4b. 5 → 7, and 7
after 4. 5 → 6. 8 any time; it also softens a crash in setup. **First version: 4, 5 and 7.** Without 5, 4 still works for a
project started with a goal.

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
| "Setup: nothing runs until you say start." | `setup` on the head, E6 | PR 5 |
| "No plan yet", the counts | `counts`, `view.go:214` | yes |
| Task rows | `GET …/graph`, `taskStageWhy`, `view.go:480`; "worker, 18 min": `view.go:313` | yes |
| Settings | `GET` and `POST …/settings`, `server.go:585` | yes; words PR 1 |
| New goal, Reopen, Resume | `POST …/projects/start`, `server.go:579` | yes; with no goal PR 5 |
| Stop | `POST …/projects/stop`, `server.go:580` | yes |
| Folder list | `GET /api/spaces`, `server.go:530` | yes |
| Failed check and its fix | `POST …/projects/check`, `server.go:578` | yes |
| Start, in the sheet | `POST …/projects/start` with no goal, E1 | PR 5 |
| The start card: Start, Not yet | an ask of kind `rule` | PR 6 |
