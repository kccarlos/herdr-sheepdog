# 0022. The factory pages, drawn again

Design record · Proposed on 2026-12-23, not built · Code claims checked against main at 1b2d7631e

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
| Agents list | `FpOverview` | A project card has the shape of an agent card: dot, name, state on the right, goal. Under them the progress bar and "3 of 7 done · 2 working". The folder leaves the card. A stopped project has one small Resume. |
| Board | `FpBoard` | No card on top and no button row. State, goal as the title, bar, one line with a quiet Graph link; then Needs you, Working, and the folds Not started and Done. New goal, Settings and Stop are in the native ••• menu; Stop still asks first. |
| Task | `FpTask` | Steps as a vertical rail. The current step is bold and says its round and who has it. Then the last decision with its reason, and the brief. A task that waits for the owner shows its question on top. |
| Needs-you card | `FpAsks` | The approval card every other agent uses: plain card, amber border, project on the left, task and age on the right. |
| New project | `FpNewProject` | The colour logo beside the introduction, folder names large with the path below, the sentence, Start. A check shows only when it fails, with the command that fixes it. |
| Settings | `FpSettings` | Rows in two cards, numbers and models. Explanations stay visible. A whole model row opens the editor. The project's folder is at the foot. |
| Terminal | `FpStates2` | A running project still opens its coordinator's terminal. The line above it gains the bar. |
| States | `FpStates` | Stopped, finished, no tasks yet, something is wrong, no connection, tasks not loaded. The texts are those the app has. |
| iPad | `FpIPad`, `FpIPadStopped` | Terminal and Board side by side. Stopped: list and graph side by side. |

Dark boards end in `Dark`. `FpBoardLargest` and `FpTaskLargest` are at accessibility size 3.

## 4. Rules

- **Colour:** green is done, amber waits for the owner and nothing else, blue is worked on now (CI too), grey is not started or blocked with the coordinator. The words beside the bar carry the same facts.
- **The bar** has one part per colour, in that order, as wide as its share of the tasks. Without a connection it is grey; without tasks it is not shown.
- **The step track** has one mark per step the daemon sends, so five to seven, and none for a finished or not started task.
- **One line of text in a row.** The step's text ends at its first ";". The task page shows all of it.
- **Large text:** from accessibility size 1, whatever stands on the right goes below, and the track gets a line of its own. Nothing is cut.
- **Movement:** the bar changes width with the app's usual animation, and at once with Reduce Motion.

## 5. New parts

Three: the progress bar, the step track and the project header (state, goal, bar, line). The step rail belongs to the task page. Everything else exists: `AgentSectionHeader`, `SectionFoldRow`, `ApprovalCardView`, `StableMenu`, `PillButtonStyle`, `FactoryFixView`, `MascotSleeping`, `LogoColor`.

## 6. VoiceOver

- **Project card:** one stop, with every count in words, as today: "notes factory, A notes page with search, running, 2 working, 1 waiting on you, 1 not started, 3 of 7 done". Then Resume.
- **Board:** Back, name, More, state and computer, goal (heading), counts, Graph, what is wrong and its fix, Needs you (heading) with the question and its answers, Working (heading) with one stop per task, the folds.
- **Task row:** "T7, Search box and filters, review round 2, 12 minutes". The track and the bar are silent.
- **Task:** state and project, title (heading), the question, each step with its state in words, the last decision, the brief.
- **New project:** Cancel, title, folders with "selected", the sentence, a failed check with its fix and Copy, Start and why it is off.
- **Settings:** name, value and range, then the explanation.

## 7. Where each fact comes from

All of it is in the daemon's answers today (`internal/factory/view.go`).

| Shown | Field |
|---|---|
| bar, counts | `counts` |
| state, goal, folder | `state`, `goal`, `folder` |
| what is wrong, the fix | `alert.cause`, `alert.fix` |
| track, rail, step text, PR number | `steps` |
| time in a row | `run_started_at`, `ended_at` |
| who has it | `run_role`, `run_cli` |
| last decision | `last_actor_decision` |
| a question's age | `created_at` |

**Later wishes, not drawn because the daemon does not send them:** when a project will be finished, the quota or money it used, one sentence on what a finished task changed, a link to its PR.

## 8. Files and size

Changed lines, estimated, without tests.

| Screen | Files in `ios/Sources` | Lines |
|---|---|---|
| Bar, track, project header | new `Sheepdog/FactoryProgress.swift`; `SheepdogKit/FactoryAgentsList.swift`, `SheepdogKit/FactoryProjectBoard.swift` | 170 |
| Agents list | `Sheepdog/FlockView.swift` (`FactoryHeadCard`) | 130 |
| Board, iPad | `Sheepdog/FactoryProjectView.swift` | 150 |
| Task | `Sheepdog/FactoryTaskView.swift` | 130 |
| Needs-you card | `Sheepdog/ApprovalCard.swift` | 50 |
| Terminal line | `Sheepdog/FactoryCoordinatorView.swift` | 25 |
| New project | `Sheepdog/FactoryNewProjectSheet.swift` | 70 |
| Settings | `Sheepdog/FactorySettingsView.swift` | 130 |

About 850 lines, and 200 more in tests. Accessibility identifiers stay, so most UI tests do; those that tap New goal, Settings or Stop go through the menu.

Three PRs: the parts with the Agents list and the needs-you card; the Board, the terminal line and the task; New project and Settings.

## 9. What this replaces

When the owner accepts it: the Terminal status line, Board, New project and Settings layouts in 0016 (their behaviour stays), its "no progress charts", and these canvas boards, which leave the canvas only after the owner has seen this list: `FactoryAgents`, `FactoryAgentsDark`, `FactoryHead`, `FactoryHeadStates`, `FactoryAskCard`, `FactoryAskCardStates`, `FactoryProject`, `FactoryProjectDark`, `FactoryProjectActions`, `FactoryProjectAX`, `FactoryBoard`, `FactoryTask`, `FactoryIPad`, `FactoryIPadBoard`, `FactoryIPadBoardDark`, `FactoryNewProject`, `FactoryNewProjectChecks`, `FactorySetupStart`, `FactorySettings`, `FactorySettingsDark`, `FactorySettingsAX`, `FactorySettingsStates`, `FactoryStates`.
