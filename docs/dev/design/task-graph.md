# The task graph: filter, folding and full screen

Status: proposed 2026-12-10. It covers the graph of a factory project on the
iPhone and iPad. Strings: [slice14-wording.md](canvas/slice14-wording.md)
("The task graph in the app"). Boards: `FactoryGraph…` in Part 3 of the canvas.

## 1. Who, why, and the smallest version

**Who:** the owner of a running project. They want to see in five seconds what
is being worked on, what needs them, and what each task waits for.

**If we skip it:** the owner's real project has 160 tasks, 153 of them done. The
iPad draws all 160 in a column 73 boxes tall. The iPhone draws nothing.

**Smallest version:** one filter with three choices, one fold rule, one line
rule, one full-screen window, one button on the iPhone. The daemon does not
change: the app already has every field.

**Left out:** minimap, search, saved views, a switch per stage, vertical
layout, zoom in the iPad card, answering an ask inside the window (close it,
the ask is on the board), remembering zoom or open folds, the web page.

## 2. The filter

A control with three choices. One value is kept on the device for all projects
(`@AppStorage("factoryGraphFilter")`); the card and the window share it.
The default is **Not done**, and an unreadable stored value reads as that.

| Stage sent by the daemon | Not done | Working | All |
|---|---|---|---|
| any task with an open ask for you | shown | shown | shown |
| `owner_gate`, `owner_answer`, `blocked_or_failed` | shown | shown | shown |
| `working`, `ci` | shown | shown | shown |
| a stage the app does not know | shown | shown | shown |
| `queued`, `waiting_on_dep` | shown | folded | shown |
| `done` (also dropped, split and closed tasks) | folded | folded | shown |

Nothing disappears: a folded task is always counted in a fold on the screen.

## 3. Folding

A task is *kept* when the filter shows it. Every other task is folded. A folded
task is either done, or *waiting* (any other stage; only Working folds those).

| Rule | Condition | What happens |
|---|---|---|
| F1 | Two folded done tasks, and the same unfinished tasks (or the same waiting folds) wait for them directly | They are in one fold. Done tasks that nothing unfinished waits for make one fold with no line. |
| F2 | Two folded waiting tasks come after the same kept tasks and before the same kept tasks, over any number of steps | They are in one fold, so a chain through them stays one line on each side. |
| F3 | A fold is drawn | One box with a doubled edge: "12 done" or "2 waiting". One task can be a fold. Its id is what groups it: the refs of what waits for it (F1), or the kept refs around it (F2). So the id stays when a task joins. |
| F4 | A task in one box waits for a task in another | One line between the two boxes, however many tasks it stands for. No line inside a box. |
| F5 | A line would enter a fold of done tasks; or a filter is on and it would go from an unfinished task to a done one | No line: what is done waits for nothing. |
| F6 | A line touches a fold, and other lines already join its two boxes the long way | No line. A line between two tasks is never left out this way. |
| F7 | The owner taps a fold | Its tasks become *opened*: drawn as boxes. A task of F2 opens its whole fold. **Fold again** appears; it folds all of them. |
| F8 | A box is highlighted (section 4) | It counts as opened until the highlight ends, so nothing folds under the finger. |
| F9 | A live update finishes a task | All rules run again. The task slides into its fold, unless F7 or F8 holds it. An opened or highlighted task that leaves the project is forgotten. |
| F10 | The filter changes, or Fold again | Nothing is opened or highlighted, and the window goes back to its opening view (section 5). |
| F11 | No task is kept | The folds stay, with "Every task is done." above them, or "Nothing is being worked on." |

The rules cannot make a circle. A done fold has no line coming in. For the
rest, the set of kept tasks behind a box only grows along a line, so a circle
would need a kept task to come after itself. (A script ran 400 random graphs
with opened tasks: no circle.)

**Columns** are counted again from what is drawn: a box sits one column after
the last box it waits for, so no column is empty. **Order:** as today, boxes
follow the average place of what they wait for; a second pass does the same
from right to left, so first-column boxes sit near what waits for them. A box is
at, or just below, the average row of what it waits for; then boxes move down
towards what waits for them, and empty rows close up. This keeps lines flat.

**Boxes with no line** go under the columns in rows, as many per row as there
are columns and at least two, tasks before folds. This closes up the 73-box column.

**Motion:** a box keeps its id, so it slides (`Theme.ease`). A box that folds
fades into its fold. With Reduce Motion, boxes change place without sliding.

## 4. Lines

- All boxes are the same size: the tallest one sets the height. The gap between
  columns is 44 pt, between rows 14 pt.
- A line runs from the right edge of the earlier box to the left edge of the
  later one, with a small arrowhead there: from what comes first to what waits.
- Next column: one curve, which stays in the gap. Further: the line gets its own
  empty place in every column it passes, and the order pass moves that place like
  a box. So a line never runs through a box. Two lines may cross in a gap between columns. This replaces the five shared lanes of `edgePaths`.
- **Highlight:** tap a box. Its own lines and the boxes at their other ends stay
  strong; every other line and box is dimmed, except a box that needs you. A bar shows its ref, title and
  state, with **Open task**. Tap the background to end it. The pointer and the
  keyboard focus still highlight on the iPad, without the bar.
- A tap used to open the task at once. It now takes two taps, because touch has
  no other way to follow a line. VoiceOver and the Return key open the task.

## 5. The full-screen window

| What | Rule |
|---|---|
| Opens | iPad: the full-screen button in the graph card. iPhone: the **Graph** button on the "Tasks" line. It covers the whole screen. |
| Closes | The Close button, or Escape. The board is as it was. |
| iPhone entry | One button; moving it later is a one-line change. It shows whenever the card is not drawn (compact width). With fewer than 2 tasks there is no button and no card. |
| Opening view | The scale that fits everything, between 0.6 and 1; never under 1 at accessibility text sizes. If it does not fit, the first task that needs you is centred, else the first working one, else the top left. |
| iPad card | No zoom. It grows to the graph's full height and the page scrolls; wider than the card, it scrolls sideways. For All in a large project, use full screen. |
| Pan and pinch | Any direction. From the scale that fits (or 0.6 if smaller) up to 2. |
| Double tap, Fit | Double tap: 1 at that point, or fit if already at 1 or more. **Fit** shows everything. |
| Open task | Pushes `FactoryTaskView` inside the window. Back returns to the same place, scale and highlight. |
| Live update, unfold, rotation | The scale stays. One box keeps its place on the screen: the highlighted one, else the one nearest the middle that is still drawn. When a fold opens, its first task takes the fold's place. If no box is left, the opening view. |
| Computer not reachable | The graph stays, with "Can't reach Work Mac. This graph may be out of date." |
| Project gone | The window closes; the board says so, as today. |
| Fewer than 2 tasks left | "Nothing to draw yet. The graph needs two tasks." |

**VoiceOver order:** Close, filter, Fold again, Fit, the message, tasks that
need you, the other tasks column by column, folds, the bar. A task reads "T8, Tags, working, after
T12, before T11": real refs, so it does not depend on folds; after three refs,
"and 4 more". A fold reads "5 done tasks, folded, before T7"; hint "Shows them".
**Largest text:** the filter becomes a menu, boxes are at most 250 pt wide and
wrap, the bar stacks. **Dark:** only `Theme` colours; a state is always a word too.

## 6. Worked examples

1. **The real shape** (a script with the same counts, four random graphs):
   *Not done* draws 12 boxes in 2 columns and 4 rows, plus 2 rows without lines:
   7 tasks and 5 folds, the largest about 148. *Working* draws 10 boxes. *All*
   draws 160 boxes in 11 columns and about 47 rows, plus 4 rows without lines.
2. **Nine tasks, one ask.** T1, T2 done; T3 done after T1; T4 done after T2; T5
   working after T3; T6 waiting on you after T3 and T4; T7 waits for T5; T8
   queued after T6; T9 dropped. *Not done:* "1 done" (T3) → T5 and T6; "1 done"
   (T4) → T6; T5 → T7; T6 → T8; "3 done" (T1, T2, T9) without a line.
   *Working:* T7 and T8 become a "1 waiting" each, after T5 and after T6.
3. **A diamond with a hidden middle.** D, blocked, waits for B and C, queued,
   which wait for A, working. *Working:* A → "2 waiting" → D. If C is
   in CI, C is shown: A → "1 waiting" → D, and A → C → D.
4. **All, 160 tasks:** on an iPhone it opens at 0.6 on the first task that needs
   you; Fit shows the whole shape, and a double tap reads one part.

## 7. Pull requests

| PR | What | Production lines |
|---|---|---|
| 1 `feat(ios): fold the task graph` | `SheepdogKit/FactoryGraphFilter.swift` (`keeps(task:asks:)`); `FactoryTaskGraph.init(tasks:filter:asks:opened:held:)`: `Box`, folds, columns, slots, loose boxes, labels. The view still passes All. | ~250 |
| 2 `feat(ios): lay out the task graph` | `SheepdogKit/FactoryGraphLayout.swift`, pure: `frames`, `lines`, `openingView`, `anchorShift`. | ~150 |
| 3 `feat(ios): filter the graph on iPad` | `FactoryTaskGraphView` on both: filter, folds, arrows, highlight bar. | ~220 |
| 4 `feat(ios): the task graph in full screen` | `FactoryGraphWindow.swift`; `FactoryGraphScroll.swift` (a `UIScrollView`, as `ZoomableImage`); the entry in `FactoryProjectView`. | ~270 |

Red tests first. Pure, in `FactoryGraphFilterTests` and `FactoryGraphLayoutTests`:
each row of the filter table and a bad stored value; F1 and F4 the nine tasks;
F2 the diamond; F1–F7 400 random graphs without a circle; F3 words, and the id
when a task joins; F5 both cases; F6, and two tasks keep their line; F7 opened
done and waiting folds; F8 and F9 a held task that finishes or leaves; F11 both
messages; columns without gaps; boxes without lines; the real shape draws at
most 15 boxes; a line of 160 tasks never crosses a box; opening view; what
stays in place; VoiceOver order. F10 is a view test.

UI tests: the iPhone button opens the window, opens a task and comes back to the
same place; no button with one task; filter, unfold, Fold again; Reduce Motion.
`IPadFactoryUITests` changes: it expects T6, T9 and the `graph.layer.N` ids
in the default view and one tap to open (choose All, then Open task), and
`FactoryIPadGraphTests` expects daemon layers.
