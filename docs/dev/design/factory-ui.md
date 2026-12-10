# The factory screens and Settings in the app

Status: proposed 2026-12-10. The iPhone and iPad screens built from [app-factory.md](app-factory.md).
The task graph has its own design (`task-graph.md`, branch `feat/ios-graph-filter`); this one leaves it alone.

## 1. Who, why, and the smallest version

**Who:** the owner. They set the direction, are often away or on voice, and open the app for half a minute.

**If we skip it:** they scroll past four buttons and a text box to learn whether anything is wrong, and
Settings stays 44 code names that nobody dares to touch.

**Smallest version:** reorder the project page, cut a task row to two lines, give each setting a plain name and a
sentence, and show 22 of the 44. No new screen but one "More settings" page.

**Left out:** search, presets, settings for all projects, progress charts, changes to the Agents list, task page,
asks, coordinator window, New project and models editor. They are fine.

## 2. The project page

In the first screenful, top to bottom:

| # | Block | Answers | Rule |
|---|---|---|---|
| 1 | Title bar: the project name, and a **More** button (…) | | Its menu: **New goal**, **Coordinator's window**, **Settings**, **Stop** (red, confirms as today). An item shows when its button does today. |
| 2 | Status: the state chip and one sentence | Is it working? Does it need me? | First that fits: the alert and its fix; the stuck-coordinator card; the goal that was not delivered; "1 question for you"; when running, "Nothing needs you". |
| 3 | Counts | | From the task list, so they add up (the Agents list keeps its own short line): "5 working · 1 waiting on you · 1 blocked · 1 next · 152 of 160 done". Working includes CI. Next is queued and waiting on others. Zeros are left out. |
| 4 | The goal, 2 lines | | A tap shows all of it, and the folder and computer. |
| 5 | **Resume**, or **Reopen with a new goal** | | Only when stopped or finished: then it is the one thing to do. |
| 6 | The asks | What do you need from me? | Today's cards. Voice answers stay as they are. |
| 7 | One-line field: "Tell the notes factory" | | Its notes show while it has focus; errors and "sent" show always. |
| 8 | **Tasks** | What is it doing? | Section 3. On the "Tasks" line, at the right, is the graph design's **Graph** button. On iPad the list and the graph card stay side by side. |

Gone: two rows of buttons, the second project name, the path line, "Asks for you · 1 open", three lines of notes.
Estimate for iPhone at normal text: the first task at about 560 pt with one ask and 350 pt without, against 880 pt
and 640 pt today. Stop takes one more tap; it is rare and it confirms.

**Other states.** Loading, failed, empty and gone: as today. Offline: the failure text as today; More keeps its items.
**VoiceOver:** the status sentence is first, then as listed; More reads "More for notes". **Largest text:** the
same order; the goal stays a 2-line fold, so that the status comes first: nothing is lost, a tap opens it. **Dark:** `Theme` colours only.

## 3. Task rows

- Line 1: ref and title. Line 2: **one** reason: the waiting reason if the stage is waiting on you, blocked or waiting
  on others; else the step, with "worker, 18 min" when a run is live. An unknown stage: the reason, else the step.
- The last decision leaves the row. It is on the task page, one tap away.
- "blocked" turns gray: every rule behind it waits on the coordinator or a worker, and an open ask moves the task to
  "waiting on you" (`view.go`, `taskStageWhy`). Amber means *you*. The graph should color it the same.
- **next** (queued and waiting on others; the graph calls them "waiting") becomes a fold like **done**, closed, with its count. It starts open when
  no other task is active. **done** lists the newest first, by its last decision's time; tasks without one come last.

## 4. Settings

**Main page:** "For this project only. You confirm every change." Then three numbers, then **Models** (five rows), then
**More settings (14)**. Main holds standing choices about speed, quality and quota. Of the five the owner changed, two are
here; the other three fix one stuck task, and their defaults are being raised. The title is "notes settings".

**A row:** the name, its sentence, the control. Only when changed: "Changed. Default 3." and a small **Back to the
default**. Range text goes: the buttons already stop at the limits, VoiceOver still says the range, and a refusal still shows it.
Change, the read-back card and Save stay: confirming is a safety rule, in code.

**More settings:** three groups, in the order of the table.

**Not in the app (22):** the engine's own timers and retries. There is **no command for settings**, so they stay on the
`/factory` page, which opens only on the computer itself. The page says "22 engine settings are on the factory page on
Work Mac." Safety rule: one that is changed, not allowed, or has an open ask always shows, under **Engine**.

| Setting | Name | Sentence | Where |
|---|---|---|---|
| `max_running` | Tasks at once | How many tasks run at the same time. More is faster and uses quota faster. | main |
| `review_rounds` | Reviews before a merge | How many passing reviews the final version of a change needs. | main |
| `pool_floor_percent` | Quota to keep (%) | When an account has this much quota left or less, its agents stop until it resets. | main |
| `models.coordinator` | Coordinator models | Plan the project and run it. | main |
| `models.worker` | Worker models | Write the code. | main |
| `models.reviewer` | Reviewer models | Check every change. Never the model that wrote it. | main |
| `models.plan_reviewer` | Plan checker models | Check a plan before work starts. Not set: the reviewer models do it. | main |
| `models.retro` | Second look models | Look at a task whose reviews keep failing. | main |
| `task_size_limit` | Largest task (lines) | A planned task with a larger estimate must be split first. | Task size |
| `size_cap_factor` | Growth allowed (times) | A task that grows past this many times its estimate stops, and the coordinator decides. | Task size |
| `continues_per_task` | Extra chances | How often the coordinator may let a task go on after it stopped for size, time or CI. | Task size |
| `continue_lines` | Extra lines | How many more lines a task gets when it goes on after stopping for size. | Task size |
| `max_rounds` | Most reviews per task | After this many reviews without passing, the task stops and the coordinator decides. | Reviews |
| `plan_review_rounds` | Check the plan | 1: another model checks a new plan before work starts. 0: no check. | Reviews |
| `retros_per_task` | Second looks per task | How often a task whose reviews keep failing gets a second look. 0: never. | Reviews |
| `build_hours` | Hours per try | A worker that works longer than this on one try stops, and the coordinator decides. | Time, CI and disk |
| `ci_fails_per_hour` | CI failures per hour | After this many failing commits in an hour the task stops, and the coordinator decides. | Time, CI and disk |
| `flake_reruns` | CI re-runs | How often failed CI runs again before the worker is told. | Time, CI and disk |
| `dispatch_workflow` | CI workflow to start | The workflow file to start when a change shows no CI. Not set: none. | Time, CI and disk |
| `ci_stalled_minutes` | Slow CI (minutes) | The coordinator is told when CI has not finished after this long. | Time, CI and disk |
| `main_red_minutes` | Broken main (minutes) | When CI on the base branch stays red this long, a worker that waits for it is told to fix or update. | Time, CI and disk |
| `disk_full_percent` | Full disk (%) | The project stops and tells you when the disk is this full. | Time, CI and disk |
| `second_reviewer` | Old second reviewer | Picks the second default reviewer. Not used once Reviewer models are set. | not shown |
| `design_gate` | Design approval | owner: a design task waits for your approval. review: the same as not set. | not shown |
| `retro_after_rounds_with_majors` | Failing reviews before a second look | How many reviews in a row must find serious problems. | not shown |
| `retro_from_round` | Earliest second look | The first review round that can lead to one. | not shown |
| `checks_grace_minutes` | Wait for CI (minutes) | How long to wait for CI to appear. | not shown |
| `start_minutes` | Agent start (minutes) | How long an agent may take to start. | not shown |
| `idle_grace_seconds` | Idle wait (seconds) | How long an agent must be idle before the engine acts. | not shown |
| `quiet_minutes` | Silent agent (minutes) | When a silent agent is interrupted and an idle worker is reminded. | not shown |
| `interrupt_seconds` | Interrupt wait (seconds) | How long an interrupted agent has to stop. | not shown |
| `review_minutes` | Review time (minutes) | How long one review, or plan check, may take. | not shown |
| `blocked_minutes` | Stuck at a question (minutes) | How long an agent may sit at its own prompt before it is stopped. | not shown |
| `worker_restarts` | Worker restarts | How often a worker that died is started again. | not shown |
| `reviewer_retries` | Reviewer retries | How often a review that failed to run is tried again. | not shown |
| `ensure_failures` | Step retries | How often a failed engine step is tried. | not shown |
| `ensure_backoff_minutes` | Retry wait (minutes) | How long to wait before a retry or a worker restart. | not shown |
| `coordinator_starts_per_hour` | Coordinator starts per hour | The most times the coordinator is started in an hour. | not shown |
| `coordinator_gap_minutes` | Coordinator start gap (minutes) | The least time between two starts. | not shown |
| `coordinator_silent_minutes` | Silent coordinator (minutes) | How long it may say nothing before the engine acts. | not shown |
| `handoff_minutes` | Handoff time (minutes) | How long an agent has to hand off when quota runs out. | not shown |
| `heartbeat_minutes` | Coordinator check-in (minutes) | How often the coordinator is woken to look around. | not shown |
| `sweep_minutes` | Sweep (minutes) | How often the engine re-checks and cleans up. | not shown |
| `pool_minutes` | Quota check (minutes) | How old a quota reading may get. | not shown |

**Where the words live: in the daemon.** `SettingRow` already feeds the web, the app and the read-back question.
`label` becomes the Name, so voice also reads "This project: Tasks at once 6 (now 5). Save?". Two new optional fields:
`help` and `group` (`main`, or the group's name; empty: not in the app). A test fails when a setting has no words.

| Versions | Result |
|---|---|
| New app, older daemon (no row has `help`) | Today's layout and labels, with the old fold. |
| Older app, newer daemon | Today's layout with the new names. `top` does not change (the web's New project form uses it too). |
| New app, a setting or group it does not know | Shown under the group the daemon names. |

The facts sent to the coordinator keep the code names (`Changed()`), so no prompt changes.

## 5. For the owner to decide (nothing here is changed)

1. **The default reviewers have no fallback.** They are opus, then sonnet; the default worker is sonnet, and a worker's
   model may not review. When opus has no quota, reviews wait (`DefaultModels`, `ResolveWithReason`). Suggest a different second model.
2. **The plan checker's default is the weaker model:** it skips the coordinator's opus and takes sonnet. Suggest opus.
3. **Remove `second_reviewer`:** Reviewer models replaced it. Decide with 1: `codex` here is today's one-tap fix for it.
4. **`design_gate` does almost nothing.** `owner` needs tasks of kind design, and the coordinator's prompt never mentions
   them; `review` is the same as not set. Remove it, or teach the coordinator (a prompt change, needs an eval).
5. **`continue_lines` 60 → 400** also raises the limit of a retro's small fix to 400 lines (`engine.go`, the same field).

## 6. Pull requests

| PR | Files | Production lines | Tests first |
|---|---|---|---|
| 1 `feat(factory): say what each setting changes` | `flow/settings.go`, new `flow/settings_words.go`, `flow/asks.go`, `web/factory/settings.js` | ~170 | every row has a label and help; exactly 22 are grouped; read-back and refusals use the label; `Changed()` is unchanged; web draws help and groups |
| 2 `feat(ios): settings in plain words` | kit `Factory.swift`, `FactorySettingsView`, `FactoryTaskView` (white bands) | ~190 | decode with and without the new fields; old daemon looks as today; hidden but changed, bad or asked rows show; UI: More, change, confirm |
| 3 `feat(ios): short task rows` | kit `FactoryProjectBoard.swift`, `FactoryProjectView` | ~100 | the reason for each stage; gray blocked; next fold; done order |
| 4 `feat(ios): the project page says what needs you` | kit `FactoryProjectBoard.swift` (the counts), `FactoryProjectView`, `FlockView` (head card), `IPadRootView` | ~230 | the sentence for each state; counts add up to all tasks; menu items per state; UI: menu, Stop confirms, ask above the field, iPad bar |

1 → 2 and 3 → 4; the pairs are independent. Pages change in `FactoryProjectView`, as in the graph's PR 4: land that first.
UI tests to update: `FactorySettingsUITests` and its two extensions, `FactoryProjectBoardUITests`, `IPadFactoryUITests`,
`FactoryTaskAndGoalUITests`, `FactorySayKeyboardUITests`. PR 1 updates the labels in Go and web tests, CONFIG.md,
`docs/factory.md`, engine-v2 `design.md` and [slice14-wording.md](canvas/slice14-wording.md); 2 and 4, `docs/iphone-app.md` and [app-factory.md](app-factory.md).
