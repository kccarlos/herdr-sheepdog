# The factory screens and Settings in the app

Status: proposed 2026-12-10. The iPhone and iPad screens built from [app-factory.md](app-factory.md).
The task graph has its own design, [task-graph.md](task-graph.md). Boards: `FactorySettings…` in Part 3 of the canvas.

## 1. Who, why, and the smallest version

**Who:** the owner. They set the direction, are often away or on voice, and open the app for half a minute.

**If we skip it:** they scroll past four buttons and a text box to learn whether anything is wrong, and
Settings stays 44 code names that nobody dares to touch.

**Smallest version:** reorder the project page, cut a task row to two lines, give each setting a plain name and a
sentence, and keep 8 of the 44 on the main page. No new screen but one "More settings" page.

**Left out:** search, presets, settings for all projects, progress charts, changes to the Agents list (but its counts), task page,
asks, coordinator window, New project and models editor. They are fine.

## 2. The project page (being reconsidered)

**On hold, with section 3 and PRs 3 and 4:** the owner is rethinking this page.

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

## 5. For the owner to decide (nothing here is changed)

1. **Out of Claude quota, everything waits.** Quota is per account, so a second Claude model is no fallback (`pool.go`,
   `poolProvider`). A model from another CLI in Worker and Reviewer models is.
2. **A plan may start unchecked:** when no plan checker can run, the plan is accepted (`acceptPlanLocked`).
3. **`design_gate` looks like a safety and is not:** the coordinator's prompt never mentions design tasks.

## 6. Pull requests

| PR | Files | Production lines | Tests first |
|---|---|---|---|
| 1 `feat(factory): say what each setting changes` | `flow/settings.go`, new `flow/settings_words.go`, `flow/asks.go`, `web/factory/settings.js` | ~210 | every row has a label and help; 22 have a group; no unit in a name; read-back and refusals use the label; `Changed()` is unchanged; web draws help and groups |
| 2 `feat(ios): settings in plain words` | kit `Factory.swift`, `FactorySettingsView`, `FactoryTaskView` (white bands, the second ref) | ~190 | decode with and without the new fields; old daemon looks as today; the Engine fold; UI: More, change, confirm |
| 3 `feat(ios): short task rows` | kit `FactoryProjectBoard.swift`, `FactoryProjectView` | ~100 | the reason for each stage, and for a `working` task that waits for quota; gray blocked; the folds; done order |
| 4 `feat(ios): the project page says what needs you` | kit `FactoryProjectBoard.swift` (the counts), `FactoryProjectView`, `FactoryAgentsList.swift`, `FlockView` (head card) | ~270 | the sentence for each state, the stuck coordinator too; one counts line that adds up; buttons and menu per state; UI: the row, Stop confirms, a refused Resume shows |

1 → 2 and 3 → 4; the pairs are independent. PR 4 owns the button row; the graph's PR 3 adds **Graph** and lands first.
UI tests to update: `FactorySettingsUITests` and its two extensions, `FactoryProjectBoardUITests`, `IPadFactoryUITests`,
`FactoryTaskAndGoalUITests`, `FactorySayKeyboardUITests`. PR 1 updates the labels in Go and web tests, CONFIG.md,
`docs/factory.md`, engine-v2 `design.md` and [slice14-wording.md](canvas/slice14-wording.md); 2 and 4, `docs/iphone-app.md` and [app-factory.md](app-factory.md).
