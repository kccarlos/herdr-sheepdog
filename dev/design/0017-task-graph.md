# 0017. The task graph: filter, folding and full screen

Design record · Implemented · Not verified since 2026-12-11

Proposed 2026-12-10; shipped in #911 (`ios/Sources/Sheepdog/FactoryTaskGraphView.swift`, `FactoryGraphWindow.swift`). It covers the graph of a factory project on the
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
layout, zoom in the iPad card, opening one fold, answering an ask inside the window (close it,
the ask is on the board), remembering zoom, the web page.

## 2. The filter

A control with three choices. One value is kept on the device for all projects
(`@AppStorage("factoryGraphFilter")`); the card and the window share it.
The default is **Not done**, and an unreadable stored value reads as that.

| Task | Not done | Working | All |
|---|---|---|---|
| with an open ask for you, at any stage | shown | shown | shown |
| `owner_gate`, `owner_answer`, `blocked_or_failed` | shown | shown | shown |
| `working`, `ci`, a stage the app does not know | shown | shown | shown |
| `queued`, `waiting_on_dep` | shown | folded | shown |
| dropped or split, and an unfinished task still waits for it | shown | shown | shown |
| any other `done` task (also closed ones) | folded | folded | shown |

The daemon sends stage `done` for a dropped or split task, but the engine does
not count it as finished (`flow.UnmetDeps`). So it holds up what waits for it,
and it shows with its own word and dashed edge. The app reads the name of its
`ended` step. A closed task does count as finished.

**Needs you** means `owner_gate`, `owner_answer` or an open ask.
Nothing disappears: a folded task is always counted in a fold on the screen.

## 3. Folding

A task is *kept* when the filter shows it. Every other task is folded.

| Rule | Condition | What happens |
|---|---|---|
| F1 | Done tasks are folded | All of them are one fold, "9 done", with one line to each box that waits for any of them. If it would hold exactly one task, that task is drawn instead. |
| F2 | Working folds unfinished tasks | Those that come after the same kept tasks and before the same kept tasks, over any number of steps, are one fold: "2 not started". A chain through them stays one line on each side. |
| F3 | A fold is drawn | One box with a doubled edge. The done fold's id is always `fold:done`; a fold of F2 is named by the kept refs around it, so it may fade and come back when one of those finishes. |
| F4 | A task in one box waits for a task in another | One line between the two boxes, however many tasks it stands for. No line inside a box. A ref with no task draws nothing. |
| F5 | Not done or Working, and a line would enter a done task or the done fold | No line: what is done waits for nothing. |
| F6 | A line touches a fold, and other lines already join its two boxes the long way | No line. A line between two tasks is never left out this way. |
| F7 | The owner taps a fold | The filter moves one step: "9 done" → All, "2 not started" → Not done. |
| F8 | A box is highlighted (section 4) | That one task counts as kept until the highlight ends, so it does not fold under the finger. |
| F9 | A live update | All rules run again. A finished task slides into the fold, unless F8 holds it. A highlighted task that left the project is forgotten. |
| F10 | The filter changes | The highlight ends and the opening view returns (section 5). |
| F11 | No task is kept | The folds stay, with "Every task is done." above them, or "Nothing is being worked on." |

The rules cannot make a circle. No line enters the done fold. For the rest, the
set of kept tasks behind a box only grows along a line, so a circle would need a
kept task to come after itself. (A script: 400 random graphs, no circle.)

**Columns** are counted again from what is drawn: a box sits one column after
the last box it waits for, so no column is empty. **Order:** as today, boxes
follow the average place of what they wait for; a second pass does the same
from right to left. A box is at, or just below, the average row of what it waits
for; then boxes move down towards what waits for them, and empty rows close up.

**Boxes with no line** go under the columns in rows, as many per row as fit the
width and at least as many as there are columns, tasks before folds.

**Motion:** a box keeps its id, so it slides (`Theme.ease`). A box that folds
fades into its fold. With Reduce Motion, boxes change place without sliding.

## 4. Boxes and lines

- **A box** has the ref, the title (two lines, then cut) and the state word. It
  is 132 pt wide, up to 250 pt at larger text; the tallest one sets the height of all.
  The gap between columns is 44 pt, between rows 14 pt.
- A line runs from the right edge of the earlier box to the left edge of the
  later one, with a small arrowhead there: from what comes first to what waits.
- Next column: one curve, which stays in the gap. Further: the line gets its own
  empty place in every column it passes, and the order pass moves that place like
  a box. So a line never runs through a box. This replaces the five lanes of
  `edgePaths`. Lines may still cross in a gap; in a large All, the highlight is
  how you follow one.
- **Highlight:** tap a box. Its own lines and the boxes at their other ends stay
  strong; the rest is dimmed, except a box that needs you. A bar shows its ref,
  title and state, with **Open task**. A second tap on the box opens it too. Tap
  the background to end it.
- A pointer highlights on hover and a click opens at once. With Full Keyboard
  Access on, keyboard focus highlights and Return opens. VoiceOver opens at once.

## 5. The full-screen window

| What | Rule |
|---|---|
| Opens | iPad: the full-screen button in the graph card. iPhone: the **Graph** button, in the row with Coordinator and Settings. It covers the whole screen. |
| iPhone entry | One button, easy to move. It shows whenever the card is not drawn (compact width). With fewer than 2 tasks there is no button and no card. |
| Closes | The Close button, or Escape. The board is as it was. |
| Opening view | Full size, from the top left, moved only as far as it takes to show the first task that needs you, else the first working one. A graph that fits is centred. |
| iPad card | Full size, no zoom. It grows to the graph's height and the page scrolls; wider than the card, it scrolls sideways. For All in a large project, use full screen. |
| Pan, pinch, Fit | Any direction, from the scale that fits (at most 1) up to 2. **Fit** shows everything. |
| Open task | Pushes `FactoryTaskView` inside the window. Back returns to the same place, scale and highlight. |
| Live update | The scale stays. One box keeps its place on the screen: the highlighted one, else the one nearest the middle that is still drawn. If no box is left, the opening view. |
| iPad rotation | The window closes for now (a later change): the split view has a style per orientation, so a rotation makes the detail anew. |
| Voice | It goes on. The window has no voice capsule; close it to mute. |
| Computer not reachable | The graph stays, with "Can't reach Work Mac. This graph may be out of date." |
| Project gone | The window closes; the board says so, as today. |
| Fewer than 2 tasks left | "Nothing to draw yet. The graph needs two tasks." |

**VoiceOver:** the graph is "Task graph, 5 tasks shown, 9 folded". Order: Close,
Fit, filter, the message, tasks that need you, the other tasks column by column,
folds, the bar. A task reads "T8, Tags, working, after T12, before T11": real
refs, whatever is folded; after three refs, "and 4 more". A fold reads "9 done
tasks, folded, before T7, T8 and T10"; hint "Shows all tasks".
**Largest text:** the filter becomes a menu and the bar stacks. **Dark:** only
`Theme` colours; a state is always a word too.

## 6. Worked examples

1. **The real shape** (a script with its counts and made-up lines, four times):
   *Not done* draws 8 boxes and 4 lines: 7 tasks and "153 done". *Working* draws 7
   boxes. *All* draws 160 boxes in 11 columns and about 47 rows, plus the loose ones;
   an iPhone opens it at full size and Fit shows the whole shape.
2. **Nine tasks, one ask.** T1, T2 done; T3 done after T1; T4 done after T2; T5
   working after T3; T6 waiting on you after T3 and T4; T7 waits for T5; T8
   queued after T6; T9 dropped. *Not done:* "5 done" → T5 and T6; T5 → T7; T6 → T8.
   *Working:* T7 and T8 become a "1 not started" each. If T7 also waits for T9:
   "4 done", and T9 "dropped" → T7.
3. **A diamond with a hidden middle.** D, blocked, waits for B and C, queued,
   which wait for A, working. *Working:* A → "2 not started" → D. If C is in CI:
   A → "1 not started" → D, and A → C → D.

## 7. Pull requests (about 700 production lines)

| PR | What | Lines |
|---|---|---|
| 1 `feat(ios): fold and lay out the task graph` | New, pure, not used yet: `SheepdogKit/FactoryGraph.swift` (`FactoryGraphFilter.keeps`, `FactoryGraph.init(tasks:filter:asks:held:)`) and `FactoryGraphLayout.swift` (`frames`, `lines`, `openingOffset`, `anchorShift`). The old types and tests stay. | ~290 |
| 2 `feat(ios): filter the graph on iPad` | `FactoryTaskGraphView` on the new types: filter, folds, boxes, arrows, highlight bar. The old graph goes (`BoardLayout` stays); `FactoryIPadGraphTests` and `IPadFactoryUITests` move to the new labels, ids and default in the same PR. | ~210 |
| 3 `feat(ios): the task graph in full screen` | `FactoryGraphWindow.swift`, `FactoryGraphScroll.swift` (a `UIScrollView`, as `ZoomableImage`), the entry in `FactoryProjectView`. First try 160 tasks at the largest text on a device; if it blurs or runs out of memory, cap zoom at 1 and draw only what is on screen. Tried on the iPhone 18 Pro and iPad Air simulators: no blank boxes and at most 191 MB, so nothing is culled and 2 stays; not tried on a device. | ~200 |

Red tests first. PR 1: each filter row, a bad stored value, an ask on a done
task, dropped, split and closed; F1 with many, one and none; F2 the diamond; F3
the done id; F4 a missing and a repeated ref; F5; F6; F8 and F9 a held task that
finishes or leaves; F11; 400 random graphs, no circle and no task lost; no empty
column; 30 loose tasks; 160 tasks where no line crosses a box; opening view;
anchor; VoiceOver labels and order. PR 2 (view tests): F7, F10, dimming, second tap, hover
click, the menu at accessibility sizes, Reduce Motion. PR 3 (UI tests): the entry,
open a task and come back to the same place, no button with one task, the stale
message, project gone, rotation, muting after Close.
