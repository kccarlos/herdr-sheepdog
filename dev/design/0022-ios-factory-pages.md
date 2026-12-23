# 0022. The factory pages, drawn again

Design record · Implemented on 2026-12-23 in #1243, #1246 and #1247 · Code claims checked before the build, against main at 1b2d7631e

The screens of [0016-factory-ui.md](0016-factory-ui.md) keep what they do. This record changes how they look: what needs the owner comes first, progress can be seen without reading, and the rare actions leave the page.
Boards: `Fp…` on the [design canvas](https://claude.ai/artifact/1EmnSHAtmBAxcnkENsjwMP#artboard-FpBoard), at the end of its UI page. The export in [canvas/](canvas/README.md) follows when the design is accepted.

## 1. What a person wants

1. Agents list: does any project need me, and which one?
2. Agents list: is each project moving or standing still?
3. Board: what do I have to answer?
4. Board: how far is it?
5. Board: what is being worked on, at which step, for how long?
6. Board: is something wrong, and what do I do about it?
7. Task: where is it, who has it, why did it come back?
8. Needs-you card: what is asked, by which project, what is recommended?
9. New project: pick a folder, say one sentence, press Start.
10. Settings: what does this do, and what did I change?

## 2. What is wrong today

- Graph, Settings, New goal and Stop are four large grey buttons in the best place of the Board. They are rare; Stop is the loudest.
- State and progress are one line of small grey text. Nothing shows them at a glance.
- A task row spends its small text on the role and the program, and says the step last.
- A factory question has its own amber card, unlike every other question in the app.
- Each setting is a card of its own, so the page is a stack of boxes.

## 3. The screens

| Screen | Boards | What changes |
|---|---|---|
| Agents list | `FpOverview` | A project card has the shape of an agent card: dot, name, state on the right, goal. Under them the progress bar and "3 of 7 done · 1 waiting on you · 2 working". The folder leaves the card, except when two projects on one computer have the same name: then each shows its path under the goal. A stopped project has one small Resume. |
| Board | `FpBoard` | No card on top and no button row. State, goal as the title, bar, one line with a quiet Graph link; then the groups of section 4. New goal, Settings and Stop are in the native ••• menu. Stop still asks first; the page shows that alert, not the menu, which has closed by then. |
| Task | `FpTask` | Steps as a vertical rail. The current step is bold and says its round and who has it: role, program, model, time. Then the last decision with its reason, and the brief. A task that waits for the owner shows its question on top (`FpTaskStates`). |
| Needs-you card | `FpAsks` | The approval card every other agent uses: plain card, amber border, project on the left, task and age on the right. |
| New project | `FpNewProject` | The colour logo beside the introduction, folder names large, the sentence, Start. The path shows only when two folders have the same name. "not a git repository" stands on its folder's row. A check shows only when it fails, with the command that fixes it. |
| Settings | `FpSettings` | Rows in two cards, numbers and models. Explanations stay visible. A whole model row opens the editor. The project's folder is at the foot. `FpSettingRows`: after + or −, the row gains its range and Change; "not used" stays as it is. "not allowed" keeps its chip and its problem text, never shows "Changed. Default 5.", and has "Back to the default", which is new there. |
| Terminal | `FpStates2` | No change: a running project opens its coordinator's terminal, with today's line above it and no bar. |
| States | `FpStates`, `FpStates3` | Stopped, finished, no tasks yet, something is wrong, no connection, tasks not loaded; coordinator stuck at a prompt, an alert on a card, a new goal that did not arrive, coordinator starting, a failed Stop or Resume, finished with an agent still running (Stop stays in the menu). The texts are those the app has. New is one button under the goal note, "Give it the goal again": it opens the goal sheet with the goal filled in. |
| iPad | `FpIPad`, `FpIPadStopped`, `FpIPadPrompt` | Terminal and Board side by side, the line over both. Stopped: list and graph side by side. |

Dark boards end in `Dark`. `FpBoardLargest` and `FpTaskLargest` are at accessibility size 3.

## 4. Rules

- **Colour:** green is done, amber waits for the owner and nothing else, blue is worked on now (CI too), grey is everything else: not started, blocked, paused, waiting on others.
- **Blue needs a running project.** After Stop the daemon keeps the stage `working` (and says "Project is stopped"), so the app decides: when the project is stopped, or running but `blocked` ("can't start"), its `working` and `ci` tasks are grey and called "paused". Everywhere: bar, words, marks, heading, task page and graph.
- **One function for a task's word and colour**, from the task's `stage` and the project's `state` and `blocked`. The Board, the task page and the graph (box, its dot and its VoiceOver label, on the page and in full screen) all use it; none keeps its own list of stages:

| Stage | Word | Colour |
|---|---|---|
| `done` | done | green |
| `owner_answer`, `owner_gate` | waiting on you | amber |
| `blocked_or_failed` | blocked | grey |
| `working` | working, or paused | blue, or grey when paused |
| `ci` | waiting on CI, or paused | blue, or grey when paused |
| `queued`, `waiting_on_dep` | not started; "waiting on others" when already reviewed (today's check on `steps`) | grey |
| unknown | as today, the daemon's word | grey |

  A task that was split, dropped or closed keeps that word in the graph, as today. The graph's filter still goes by stage.
- **The bar** has one part per colour, in the order green, amber, blue, grey, as wide as its share of the tasks but at least 6 pt. Without tasks it is not shown.
- **The words say what the colours say**, and only what is not zero: "3 of 7 done · 1 waiting on you · 1 blocked · 2 working · 1 waiting on CI", or "paused". "waiting on you" is amber and semibold. The line wraps.
- **Groups on the Board**, in this order, each only when it has tasks (`FpStates2`, "Every group at once"):

| Group | Tasks |
|---|---|
| Needs you | the open questions, and below them a normal row for each task in stage `owner_answer` or `owner_gate` |
| Blocked | `blocked_or_failed`: the coordinator has it, so grey |
| Working | `working` and `ci`; the group is called Paused when the project is stopped or can't start |
| Waiting on others | `waiting_on_dep` or `queued`, but already reviewed |
| Not started (fold) | `waiting_on_dep` or `queued`, not reviewed yet |
| Done (fold) | `done` |

- **What a row says**, the first that fits:
  1. Done: the text of the last step, such as "PR #41", also when the project is stopped.
  2. Stage `owner_answer` or `owner_gate`: "Waiting on you". The question itself is in the card.
  3. Stage `blocked_or_failed`: `why_waiting`.
  4. Begun, but the project is stopped or can't start: "Paused".
  5. Not begun and the project is stopped: "After T3", the tasks in `after` that are not merged; else "Next". The app makes these two, because the daemon then says only "Project is stopped".
  6. An agent works on it (`run_role` is set): the current step's text, up to its first ";".
  7. No agent on it: `why_waiting`, such as "Waiting on T3", "Queued to start" or "Waiting on CI and merge".
- **Step marks:** one small view turns a step into a colour and a shape. Rows draw it as short marks, the task page as icons. A row has one mark per step the daemon sends, none when it is done or not begun; the current mark is larger.

| Step | Task page icon | Colour |
|---|---|---|
| done | filled circle with a check | green |
| now, an agent or CI works | ring | blue |
| now, waits for the owner | filled circle with "?" | amber |
| now, blocked or paused | filled circle with a pause sign | grey |
| skipped | dashed ring with a line | grey |
| ended (split, dropped, closed) | filled circle with a cross | grey |
| to come | empty circle | light grey |

- **No connection:** text keeps its full colour. Bar and marks are grey, and rows show no times.
- **Titles wrap** and are never cut, in rows and on the task page.
- **Large text:** from accessibility size 1, whatever stands on the right goes below, and the track gets a line of its own. Nothing is cut.
- **Movement:** the bar changes width with the app's usual animation, and at once with Reduce Motion.

## 5. New parts

Three: the progress bar, the step mark (one view for the marks in a row and the icons on the task page) and the project header (state, goal, bar, line). Everything else exists: `AgentSectionHeader`, `SectionFoldRow`, `ApprovalCardView`, `StableMenu`, `PillButtonStyle`, `FactoryFixView`, `MascotSleeping`, `LogoColor`.

## 6. VoiceOver

- **Project card:** one stop, with every count in words: "notes factory, A notes page with search, running, 3 of 7 done, 1 waiting on you, 2 working, 1 not started", then the alert and its fix. Then Resume. When names clash, the path follows the name.
- **Board:** Back, name, More, state and computer, goal (heading), counts, Graph, what is wrong and its fix, Needs you (heading) with the question, its answers and its task, then each group (heading) with one stop per task, the folds.
- **Task row:** "T7, Search box and filters, review round 2, 12 minutes". The track and the bar are silent.
- **Task:** state and project, title (heading), the question, each step with its state in words, the last decision, the brief.
- **New project:** Cancel, title, folders with "selected", the sentence, a failed check with its fix and Copy, Start and why it is off.
- **Settings:** name, value and range, then the explanation; after + or −, Change.

## 7. Where each fact comes from

All of it is in the daemon's answers today: `internal/factory/view.go`, and `internal/state/table.go` for a question's age.

| Shown | Field |
|---|---|
| bar, counts | `counts` |
| state, goal, folder | `state`, `goal`, `folder` |
| what is wrong, the fix | `alert.cause`, `alert.fix` |
| step marks, step text, PR number | `steps` |
| group and colour of a task | `stage`, with the project's `state` and `blocked` |
| why a task waits | `why_waiting`; `after` when the project is stopped |
| time in a row | `run_started_at`, `ended_at` |
| who has it | `run_role`, `run_cli`, `model` |
| the new goal did not arrive | `goal_undelivered` |
| an agent still runs in a finished project | `live` of the project list |
| last decision | `last_actor_decision` |
| a question's age | `created_at` |

**Later wishes, not drawn because the daemon does not send them:** when a project will be finished, the quota or money it used, one sentence on what a finished task changed, a link to its PR, and a count of held tasks. A held task (its agent is alive but may not go on) counts as `working` in `counts`; only its row can say why it stands still.

## 8. Files and size

**Cap: 850 changed lines in `ios/Sources`.** Above it, stop and ask. Tests, docs and pictures come on top.

| PR | What | Files in `ios/Sources` | Lines |
|---|---|---|---|
| 1 | bar, step mark, header, counts line, groups, row text, a task's word and colour | new `Sheepdog/FactoryProgress.swift`; `SheepdogKit/FactoryAgentsList.swift`, `SheepdogKit/FactoryProjectBoard.swift` | 190 |
| 1 | Agents list on iPhone and iPad: a card of its own, taken out of `FactoryHeadCard`; the path when names clash | `Sheepdog/FlockView.swift`, `Sheepdog/AllAgentsView.swift` | 170 |
| 1 | needs-you card | `Sheepdog/ApprovalCard.swift` | 40 |
| 2 | Board: header, menu, Stop alert on the page, failed Stop and Resume; `FactoryHeadCard` goes | `Sheepdog/FactoryProjectView.swift`, `Sheepdog/FlockView.swift` | 150 |
| 2 | task page | `Sheepdog/FactoryTaskView.swift` | 100 |
| 2 | graph: the shared word and colour, so the project's state reaches it | `SheepdogKit/FactoryGraph.swift`, `SheepdogKit/FactoryGraphWindowRules.swift`, `Sheepdog/FactoryTaskGraphView.swift`, `Sheepdog/FactoryGraphWindow.swift` | 35 |
| 3 | New project | `Sheepdog/FactoryNewProjectSheet.swift`, `SheepdogKit/FactoryNewProjectForm.swift` | 60 |
| 3 | Settings | `Sheepdog/FactorySettingsView.swift` | 100 |

About 845 lines, so there is no room left under the cap.

`FactoryHeadCard` serves the list and the Board today through seven optional parameters. PR 1 gives the list its own card, PR 2 gives the Board its header. The calls to Stop and Resume, with their errors and failed checks, move to one place that both use.

**Tests**, about 250 lines. Kit tests for the counts line, the groups, the row text and the paused rule, one case per line of section 4. Among them: a done task in a stopped project says its PR, not "Paused"; a `working` task in a stopped project is grey and "paused" in the graph too; two projects with one name show their paths; a value that is not allowed has "Back to the default" and no "Changed" line. Accessibility identifiers stay, but New goal, Settings and Stop are now in a menu, so PR 2 changes eight UI test files to open it through `tapMenuItem(until:)`: `FactoryProjectBoardUITests`, `FactorySettingsUITests`, `FactorySettingsUITests+Editing`, `FactorySettingsUITests+Models`, `FactorySettingsWordsUITests`, `FactoryTaskAndGoalUITests`, `IPadFactoryUITests`, `RedesignShotsUITests`.

**Docs:** each PR retakes the pictures it changes in `assets/docs`: `factory-overview-iphone` (PR 1), `factory-board-iphone`, `factory-board-ipad` and `factory-task-iphone` (PR 2), `factory-new-project-iphone` (PR 3), and checks the words around them in [docs/app-screens.md](../../docs/app-screens.md) and [docs/factory.md](../../docs/factory.md). PR 1 adds `changes/factory-pages.md`; PRs 2 and 3 extend it.

## 9. What this replaces

When the owner accepts it: the Board, New project and Settings layouts in 0016 (their behaviour stays), its "no progress charts", and these canvas boards, which leave the canvas only after the owner has seen this list: `FactoryAgents`, `FactoryAgentsDark`, `FactoryHead`, `FactoryHeadStates`, `FactoryAskCard`, `FactoryAskCardStates`, `FactoryProject`, `FactoryProjectDark`, `FactoryProjectActions`, `FactoryProjectAX`, `FactoryBoard`, `FactoryTask`, `FactoryIPad`, `FactoryIPadBoard`, `FactoryIPadBoardDark`, `FactoryNewProject`, `FactoryNewProjectChecks`, `FactorySetupStart`, `FactorySettings`, `FactorySettingsDark`, `FactorySettingsAX`, `FactorySettingsStates`, `FactoryStates`.
