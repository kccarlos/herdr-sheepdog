# The factory screens and Settings in the app

Status: proposed 2026-12-10. The iPhone and iPad screens built from [app-factory.md](app-factory.md).
The task graph has its own design, [task-graph.md](task-graph.md). Boards: `FactoryProject…`, `FactorySettings…` in Part 3.

## 1. Who, why, and the smallest version

**Who:** the owner. They set the direction, are often away or on voice, and open the app for half a minute.

**If we skip it:** they scroll past four buttons and a text box to learn whether anything is wrong, and
Settings stays 44 code names that nobody dares to touch.

**Smallest version:** reorder the project page, cut a task row to two lines, give each setting a plain name and a
sentence, and keep 8 of the 44 on the main page. No new screen but one "More settings" page.

**Left out:** search, presets, settings for all projects, progress charts, changes to the Agents list (but its counts), task page,
asks, coordinator window, New project and models editor. They are fine.

## 2. The project page

In the first screenful, top to bottom:

| # | Block | Answers | Rule |
|---|---|---|---|
| 1 | The project name (the title on iPhone, in the block on iPad) and the state chip | Is it working? | |
| 2 | One sentence | Does it need me? | First that fits: **(a)** offline: "Can't reach Work Mac. This may be out of date." **(b)** yours, amber: the coordinator stuck on a prompt (its card), or the project's alert with its fix. **(c)** "1 question for you". **(d)** the goal was not delivered. **(e)** gray: an alert the coordinator handles (`ci_stalled`, `main_red`, `github_unavailable`, `hc_unavailable`). **(f)** stopped or finished: today's line. **(g)** "No questions for you." |
| 3 | Counts | | "5 working · 1 waiting on you · 1 blocked · 1 not started · 152 of 160 done". Working includes CI. Zeros are left out. The Agents list shows the same line (`head.counts`). |
| 4 | The goal, 2 lines | | A tap shows all of it, with the folder and computer. |
| 5 | **Resume**, or **Reopen with a new goal** | | Only when stopped or finished. "Resuming…" and a failed Stop or Resume, with its checks, show under it, always. |
| 6 | Buttons: **Graph** (iPhone) · **Coordinator** · **Settings** · **…** | | One style, 44 pt. "…" holds New goal and Stop; a finished project with a live agent keeps Stop. If they do not fit one line, two: **Graph** (iPhone) and **More**. |
| 7 | The asks | What do you need from me? | Today's cards. |
| 8 | Field: "Tell the notes factory" | | Its notes show while it has focus; errors, "sent" and "It gets this when you resume it" show always. Finished: no field. |
| 9 | **Tasks** | What is it doing? | Section 3. On iPad the list and the graph card stay side by side. |

Gone: one row of buttons, the second project name, the path line, "Asks for you · 1 open", two notes under the field.
Stop takes one more tap; it is rare and it confirms. An alert kind the app does not know is amber.

**Other states.** Loading, failed, empty and gone: as today. **VoiceOver:** the sentence is first, then as listed; "…"
reads "More for notes". **Largest text:** the same order. The goal stays a 2-line fold so that the news comes first;
nothing is lost, a tap opens it. **Dark:** `Theme` colours only.

## 3. Task rows

- Line 1: ref and title. Line 2: **one** reason. With a live run: the step and "worker, 18 min". Without: the waiting
  reason (such as "waiting for quota until 3:04 PM"), else the step.
- The last decision leaves the row. It is on the task page, one tap away.
- "blocked" turns gray: every rule behind it waits on the coordinator or a worker, and an open ask moves the task to
  "waiting on you" (`taskStageWhy`). Amber means *you*. The graph's PR 3 must color it the same.
- **not started** (queued and waiting on others, without a review yet) becomes a fold like **done**, closed, with its
  count. It starts open when no other task is active. **done** is newest first, by last decision; undated tasks last.

## 4. Settings

**Main page:** "For this project only. You confirm every change." Then three numbers, then **Models** (five rows), then
**More settings**. Main holds standing choices about speed, quality and quota. Of the five the owner changed, two are
here; new defaults cover the other three. The title is "notes settings". Under **Models**: "In order: the first one that can start."

**A row:** the name, its sentence, the control. Only when changed: "Changed. Default 3." and a small **Back to the
default**. The range shows while the field has focus; VoiceOver always says it.
Change, the read-back card and Save stay: confirming is a safety rule, in code.

**More settings:** three groups, in the order of the table, then **Engine (22)**, a closed fold with the engine's own
timers and retries. Nothing is out of reach: there is no command for settings, and `/factory` opens only on the computer itself.

| Setting | Name | Sentence | Where |
|---|---|---|---|
| `max_running` | Tasks at once | How many tasks run at the same time. More is faster and uses quota faster. | main |
| `review_rounds` | Reviews before a merge | How many passing reviews a change needs before it merges. | main |
| `pool_floor_percent` | Quota to keep | When an account has this percent left or less, no new agent starts on it and its workers hand over. | main |
| `models.coordinator` | Coordinator models | Plan the project and run it. | main |
| `models.worker` | Worker models | Write the code. | main |
| `models.reviewer` | Reviewer models | Check every change. Never the model that wrote it. | main |
| `models.plan_reviewer` | Plan checker models | Check a plan before work starts. Not set: a reviewer model, if possible not the coordinator's. | main |
| `models.retro` | Second look models | Look at a task whose reviews keep failing. | main |
| `task_size_limit` | Largest task | A planned task estimated above this many lines must be split first. | Task size |
| `size_cap_factor` | Growth limit | A task that grows past this many times its estimate stops, and the coordinator decides. For tasks that start later. | Task size |
| `continues_per_task` | Extra chances | How many times the coordinator may let a task go on after it stopped for size, time or CI. Counts from its next stop. | Task size |
| `continue_lines` | Extra lines | How many more lines a task gets when it goes on after stopping for size, and a second look's fix. | Task size |
| `max_rounds` | Most reviews per task | After this many reviews on one try, a task that still fails stops, and the coordinator decides. | Reviews |
| `plan_review_rounds` | Check the plan | 1: new tasks are checked before work starts, if a plan checker can run. 0: no check. | Reviews |
| `retros_per_task` | Second looks per task | How many times a task whose reviews keep failing gets a second look. The check of its fix counts too. 0: never. | Reviews |
| `build_hours` | Hours per try | When a worker has worked this many hours on one try, the task stops, and the coordinator decides. | Time, CI and disk |
| `ci_fails_per_hour` | CI failures per hour | When this many commits fail CI within an hour, the task stops, and the coordinator decides. | Time, CI and disk |
| `flake_reruns` | CI re-runs | How many times failed CI runs again before the worker is told. | Time, CI and disk |
| `dispatch_workflow` | CI workflow to start | The workflow file to start when a change shows no CI. Not set: none. | Time, CI and disk |
| `ci_stalled_minutes` | Slow CI | The coordinator is told when CI has not finished after this many minutes. | Time, CI and disk |
| `main_red_minutes` | Broken main | When CI on the base branch stays red this many minutes, a waiting worker is told to fix or update. | Time, CI and disk |
| `disk_full_percent` | Full disk | When the disk is this many percent full, no new agent starts and you are told. | Time, CI and disk |
| `second_reviewer` | Old second reviewer | Picks the second default reviewer model. Not used once Reviewer models are set. | Engine |
| `design_gate` | Design approval | Only for tasks planned as design; the coordinator does not plan those today. | Engine |
| `retro_after_rounds_with_majors` | Failing reviews in a row | After this many reviews with serious problems, the task gets a second look, or the coordinator decides. | Engine |
| `retro_from_round` | Earliest second look | The first review that can lead to one. | Engine |
| `checks_grace_minutes` | Wait for GitHub | How many minutes to wait for GitHub before acting. | Engine |
| `start_minutes` | Agent start | How many minutes an agent may take to start before it is ended. | Engine |
| `idle_grace_seconds` | Idle wait | How many seconds an agent must be idle before the engine counts it as idle. | Engine |
| `quiet_minutes` | Silent agent | After this many minutes without activity, an agent is interrupted, and an idle worker is reminded. | Engine |
| `interrupt_seconds` | Interrupt wait | After an interrupt, an agent that stays silent this many seconds is ended. | Engine |
| `review_minutes` | Review time | How many minutes one review or plan check may take before it is ended. | Engine |
| `blocked_minutes` | Stuck at a question | How many minutes an agent may sit at its own prompt before it is ended. | Engine |
| `worker_restarts` | Worker restarts | How many times a worker that ended too early is started again on one try. | Engine |
| `reviewer_retries` | Reviewer retries | How many times a review that ends without a result is tried again. | Engine |
| `ensure_failures` | Step failures | After this many failures in a row of one step, the coordinator is told. | Engine |
| `ensure_backoff_minutes` | Retry wait | How many minutes to wait before a retry or a worker restart. It doubles each time. | Engine |
| `coordinator_starts_per_hour` | Coordinator starts per hour | The most times the coordinator is started in an hour. | Engine |
| `coordinator_gap_minutes` | Coordinator start gap | The least minutes between two starts. | Engine |
| `coordinator_silent_minutes` | Silent coordinator | A coordinator that does nothing for this many minutes after it was woken is restarted. | Engine |
| `handoff_minutes` | Handoff time | How many minutes a worker has to hand over when quota runs low. | Engine |
| `heartbeat_minutes` | Coordinator check-in | After this many minutes without news, an idle coordinator is woken to look around. | Engine |
| `sweep_minutes` | Cleanup | How many minutes between two looks for leftover terminals and branches. | Engine |
| `pool_minutes` | Quota check | How many minutes a quota reading stays good. | Engine |

**Where the words live: in the daemon.** `SettingRow` already feeds the web, the app and the read-back question.
`label` becomes the Name, so voice also reads "This project: Tasks at once 6 (now 5). Save?". Two new optional fields:
`help` and `group` (`main`, or the group's name; empty: Engine). A test fails when a setting has no words, a name holds a unit, or a group is unknown.

| Versions | Result |
|---|---|
| New app, older daemon (no row has `help`) | Today's layout and labels, with the old fold. |
| Older app, newer daemon | Today's layout with the new names. `top` does not change (the web's New project form uses it too). |
| New app, a setting or group it does not know | Shown under the group the daemon names. |

The facts sent to the coordinator keep the code names (`Changed()`), so no prompt changes.

## 5. For the owner to decide (nothing here is changed)

1. **Out of Claude quota, everything waits.** Quota is per account, so a second Claude model is no fallback (`pool.go`,
   `poolProvider`). A model from another CLI in Worker and Reviewer models is.
2. **A plan may start unchecked:** when no plan checker can run, the plan is accepted (`acceptPlanLocked`).
3. **`design_gate` looks like a safety and is not:** the coordinator's prompt never mentions design tasks.

## 6. Pull requests

| PR | Files | Production lines | Tests first |
|---|---|---|---|
| 1 `feat(factory): say what each setting changes` | `flow/settings.go`, new `flow/settings_words.go`, `flow/asks.go`, `web/factory/settings.js` | ~170 | every row has a label and help; 22 have a group; no unit in a name; read-back and refusals use the label; `Changed()` is unchanged; web draws help and groups |
| 2 `feat(ios): settings in plain words` | kit `Factory.swift`, `FactorySettingsView`, `FactoryTaskView` (white bands, the second ref) | ~190 | decode with and without the new fields; old daemon looks as today; the Engine fold; UI: More, change, confirm |
| 3 `feat(ios): short task rows` | kit `FactoryProjectBoard.swift`, `FactoryProjectView` | ~100 | the reason for each stage, and for a `working` task that waits for quota; gray blocked; the folds; done order |
| 4 `feat(ios): the project page says what needs you` | kit `FactoryProjectBoard.swift` (the counts), `FactoryProjectView`, `FactoryAgentsList.swift`, `FlockView` (head card) | ~270 | the sentence for each state, the stuck coordinator too; one counts line that adds up; buttons and menu per state; UI: the row, Stop confirms, a refused Resume shows |

1 → 2 and 3 → 4; the pairs are independent. PR 4 owns the button row; the graph's PR 3 adds **Graph** and lands first.
UI tests to update: `FactorySettingsUITests` and its two extensions, `FactoryProjectBoardUITests`, `IPadFactoryUITests`,
`FactoryTaskAndGoalUITests`, `FactorySayKeyboardUITests`. PR 1 updates the labels in Go and web tests, CONFIG.md,
`docs/factory.md`, engine-v2 `design.md` and [slice14-wording.md](canvas/slice14-wording.md); 2 and 4, `docs/iphone-app.md` and [app-factory.md](app-factory.md).
