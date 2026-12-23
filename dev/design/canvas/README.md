# Design canvas export (read-only)

This folder is a read-only export of the sheepdog design canvas, the
Claude Design artifact "Sheepdog iOS — UI refresh"
(https://claude.ai/artifact/1EmnSHAtmBAxcnkENsjwMP). Do not edit these
files by hand: visual design changes only in the artifact, and this folder
is re-exported after every change.

- `canvas.json` is the canvas index: every board's frame, title, page and
  section notes. The canvas has two pages: **UI** (the iPhone and iPad app,
  with Part 3, the factory) and **Engine** (the boards of the new factory
  engine in [the engine design](../../reference/factory/design.md)).
- Each `*.dc.html` file is one board's full source. Boards whose names
  start with `Factory` are the factory's UI; boards whose names start with
  `Engine` are the engine's rule tables.
- Boards import shared components by name (`TopBar`, `AgentCard`,
  `AgentSection`, `Dock`, `ChatRow`) and rely on the canvas runtime
  (`support.js`), so they do not render as plain HTML. Read the source,
  or open the artifact.
- `png/` holds a PNG of a board, exported from the canvas (1×), and
  `boards.json` maps each board id to its title, source file and PNG.
  Workers check the UI against these pictures. A board whose `png` is
  `null` changed after the last PNG export; open the artifact for it until
  the PNGs are exported again.
- Images referenced as `/_blob/…` live in the artifact and are not
  exported.
- **Part 4b** (slice 14 of [../../archive/engine-v2/plan.md](../../archive/engine-v2/plan.md),
  PR 14.0) is the factory page's whole life cycle: eleven `FactoryWeb…`
  boards (`LifeHome`, `NewProject`, `StartChecks`, `Pairing`,
  `ProjectActions`, `Settings`, `ReadBack`, `Models`, `TaskLife`, `Log`,
  `Graph`), each with a `…Dark` and a `…360` copy.
  [slice14-wording.md](slice14-wording.md) is their wording table, with the
  tab order, the screen-reader labels and the open questions. Their PNGs
  were rendered from the board sources in headless Chrome, not exported
  from the canvas; the logo in them is the repository's.
- The older Part 4 boards `FactoryWebMain`, `FactoryWebHomeDark`,
  `FactoryWebPhone`, `FactoryWebEmpty` and `FactoryWebTask` were removed
  from the canvas on 2026-11-24: `FactoryWebLifeHome` (with its dark and
  360 px copies), `FactoryWebNewProject` and `FactoryWebTaskLife` replace
  them. `FactoryWebLoading` stays, and `FactoryWebOffline` was redrawn on
  the Part 4b page.
- `FactoryWebOverview` (with its dark and 360 px copies) was added to
  Part 4b on 2026-11-24 for PR 14.10: the project overview that `/factory`
  opens with two or more projects, and the "needs you" button in the
  header. Its strings are the last wording section of
  [slice14-wording.md](slice14-wording.md).
- **Part 3** (the factory in the iPhone and iPad app, and in voice) was
  redrawn in place on 2026-11-25 from the accepted integration design
  `dev/design/0015-app-factory.md` (branch `docs/app-factory-design`), then
  revised after design review 1. Boards: the project head and its states
  (`FactoryHead`, `FactoryHeadStates`), the ask card and its four kinds
  (`FactoryAskCard`, `FactoryAskCardStates`), Agents (`FactoryAgents…`), the project board (`FactoryProject…`,
  `FactoryProjectActions`), the task view (`FactoryTask`), the coordinator's
  live window that the owner can type in (`FactoryWindow`, decision D10)
  with its not-running states (`FactoryWindowStates`), the iPad list and graph (`FactoryIPad`,
  `FactoryIPadBoard…`), Settings and models (`FactorySettings`,
  `FactoryModels`, `FactorySettingsStates`), new project
  (`FactoryNewProject…`), voice (`FactoryVoice`, `FactoryVoiceWhy`) and the
  empty and error states (`FactoryStates…`). Removed: `FactoryPage` (with
  its dark and AX copies), `FactoryWorker`, `FactoryIPadSpace` (with its
  dark copy), `FactoryIPadEntry`, `FactoryStartEntry`, `FactoryStartShell`
  (each with its dark copy), `FactoryStartStates`, `FactoryArch`, and
  after review 1 `FactoryAgentsTie`, `FactoryAgentsDone`, `FactoryReadBack`,
  `FactoryOverrideCard` (now a kind of `FactoryAskCard`) and the dark
  copies `FactoryAskDark`, `FactoryWindowDark`, `FactoryTaskDark`,
  `FactoryNewProjectDark`, `FactoryIPadDark`; after review 2 `FactoryAsk`
  and `FactoryStatesDark`. On 2026-11-25 `FactoryWindow` was redrawn
  from a read-only snapshot to the live window (D10), `FactoryWindowStates`
  was added, the unused `gone` state left `FactoryProject`, and the window's
  strings in [slice14-wording.md](slice14-wording.md) were replaced. After
  design review D10-1 the window got a largest-text cell and a finished
  state, and `FactoryWindowStates` has a second, dark PNG
  (`png_dark` in `boards.json`). On 2026-12-10 the task graph
  ([../0017-task-graph.md](../0017-task-graph.md)) got `FactoryGraph` (the iPhone
  window), `FactoryGraphDark`, `FactoryGraphStates` and `FactoryGraphIPad`;
  the graph card of `FactoryIPadBoard` was redrawn, and `FactoryProject` got
  one **Graph** button. The same day Settings
  ([../0016-factory-ui.md](../0016-factory-ui.md)) was redrawn: `FactorySettings`,
  `FactorySettingsMore`, `FactorySettingsDark` and `FactorySettingsAX`; and a project now opens its
  coordinator's terminal (`FactoryProject`), with everything else on `FactoryBoard`
  and the first minutes in `FactorySetup`, `FactorySetupStates` and
  `FactorySetupStart`. They replace `FactoryWindow` and `FactoryWindowStates`; `FactoryNewProject`
  and `FactoryNewProjectChecks` are old too: they draw the form before the shorter New project
  (`FactorySetupStart`) and go with the next canvas export. Their PNGs
  were rendered from
  the board sources in headless Chrome with the canvas runtime, not
  exported from the canvas.
- The `HerdrApp…` boards are Sheepdog inside herdr-app on the Mac
  ([../0018-herdr-app.md](../0018-herdr-app.md)): `First`, `Day`, `Project`, `GraphDark`,
  `NewProject`, `Settings`, `Answer`, `Down`, `Question`, `States` and
  `Floating`. They are on the UI page of the canvas since 2026-12-11, in the
  section **herdr app** at the bottom. They are plain HTML at 1280×800; the PNGs
  were rendered in headless Chrome, not exported from the canvas. herdr-app's own parts follow pictures and the layout file of
  0.1.21 (light) and its release-note pictures (dark).
