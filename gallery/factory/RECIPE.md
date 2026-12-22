# Sheepdog: software factory

Got a goal too big for one coding agent? Describe it once. A coordinator splits it into tasks and a second model checks the plan; agents build in parallel, a different model reviews every change, CI tests it, and it merges what passes. You only answer the questions that are yours to decide. Needs the Sheepdog daemon, a GitHub repo with CI, and Claude Code, Codex or Antigravity.

![Sheepdog: software factory](preview.png)

This is the board of [Sheepdog](https://github.com/kccarlos/herdr-sheepdog)'s software factory ([docs/factory.md](https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/factory.md)) as a mod of its own. It docks nowhere: open it from the command palette (**Software factory**) and it is a tab beside your agents' tabs, as wide as the window.

## What you see

One pane on the `chrome` background, the whole tab.

1. **The header**, 12 px padding, a 1 px `border` under it: the logo (20 px), "Software factory" (13 px semibold), a `blocked` pill ("1 needs you") when agents or projects need you, **?** (keyboard shortcuts), and **⋯** (Settings, Pair a phone, New conversation). "Needs you" is the phone's amber, `#D98718` on a light theme and `#F39C1F` on a dark one.
2. **Questions waiting on you**, under the header, as cards with a button per option (the same cards as the voice panel). A factory question that only the project's owner may answer has **Answer…**, which opens it in Sheepdog.app on a Mac with a current app; elsewhere the card says to answer on the phone, by voice or in the coordinator's terminal.
3. **Projects**: a card each (10 px radius, 1 px `border`): a dot (amber needs you, blue running, gray stopped, green finished), the name (13 px semibold), the state, one status line ("2 working · 1 in review", or the alert in amber with its fix) and the goal. With no projects: "New project", the coding agents found on this computer with **Set up with an agent** (an agent sets the project up in a new tab), and `sheepdog factory start . --goal "What you want built"` to run by hand.
4. **A project's board**, after pressing its card: **‹** back, the name and its state pill, the status line, the goal, then the buttons **Graph** (two tasks or more, on a herdr-app that can draw lines), **Project settings**, **History**, **Show the coordinator**, and **Resume**, **New goal** or **Stop** as the state allows. Under them one card with the tasks grouped by stage (building, in review, waiting on CI, needs you in amber), then **not started** and **done**, each folded with a count. A task row is its id, its title and why it is where it is.
5. **A task's page**, after pressing a row: **‹**, its id and title, its stage, what it waits on and its review rounds, **Show the worker** while one runs, then cards for its steps, the last decision, the brief and the log for this task.

The daemon down: "The Sheepdog daemon isn't running" with `sheepdog start`, **Start Sheepdog** and **Run setup**; with no `sheepdog` program, "Sheepdog isn't installed on this computer" with **Set up with an agent** and **Install Sheepdog**.

## How it behaves

- It reads the daemon's `/api/state` (the `factory` projects, the questions) live over `/events` with a 3 s poll, and each open board's tasks through `GET /api/factory/projects/<id>/graph` (its log through `…/log`). A blocked agent or a factory question shows within about a second.
- **Stop**, **Resume** and **New goal** run `sheepdog factory stop|start <folder>` (asking first for Stop); the board follows the engine's state. Nothing is built before the coordinator asks to start.
- **Graph**, **History** and **Project settings** open as windows over the layout (920 × 620, 620 × 640, 560 × 680). **Show the coordinator** and **Show the worker** focus that agent's terminal.
- The Dock badge and the toasts for questions are shared with the voice panel, so the two never count twice.
- Agent statuses come from the daemon: working agents are counted in the status line, a blocked one adds to the amber pill and the card, done tasks move to **done**.

## Built from

- `mods/sheepdog-factory/`, generated from the voice panel's `mods/sheepdog/` by `make sync-layout` (`internal/modcopy`): the same files, with its own `mod.js` (`MOD = "sheepdog-factory"`, `ROLE = "factory"`) and `mod.json` (`"place": "none"`, a 720 × 680 overlay, and a palette entry running `tab.new {mod: "sheepdog-factory", name: "Factory"}`). The panel's build brief is [the panel recipe](https://github.com/kccarlos/herdr-sheepdog/blob/main/RECIPE.md); this mod is that view in its `factory` role: the panel without the tabs, the voice bar and the composer.
- `main.js` opens its windows and names its logo through `MOD`, so the two mods never open each other's.
- Network and programs, to say before adding it: `fetch` and one raw TCP socket to the daemon address only (default `127.0.0.1:7777`, or the shared key `sheepdog.url`); `exec` of `sheepdog` (factory start, stop, doctor, setup in a new tab), `open sheepdog://answer/<id>` for **Answer…**, and read-only looks (`test`) for Sheepdog.app and the `sheepdog` program. It reads no files outside its folder and writes none.

## Watch out

- **Adding it: `sheepdog` comes first.** Without it the mod says "Sheepdog isn't installed on this computer" and offers to set it up. Run `sheepdog status`; if there is no such program, have the person install it in their own terminal: `curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh`.
- **A taken `mods/sheepdog-factory/` is this same mod**, from `sheepdog setup` or an earlier copy; keep the name. After copying, have the person run `sheepdog setup`: it brings the folder to the daemon's version and records it, and the daemon then keeps it current. A renamed copy is never updated.
- **With the voice panel installed too**, the panel's Factory tab becomes **Factory ↗** and opens this tab instead of drawing the board twice.
- The factory itself needs a GitHub repo with a pull-request CI workflow and an agent CLI (Claude Code, Codex or Antigravity) signed in; `sheepdog factory doctor <folder>` checks them.
- Lines in the graph need a recent herdr-app (`canDraw()`); on an older one the board shows without **Graph**.

## Done when

1. `herdr-app check mods/sheepdog-factory` passes, and the first start docks nothing.
2. The palette lists **Software factory**; choosing it opens a tab titled Factory with "Software factory" in its header.
3. With no projects it shows "New project" and the start command; with one, the card, then its board with the stages and the buttons the state allows.
4. Stopping the daemon shows the daemon-down state; starting it brings the board back within about 3 seconds.
5. With the voice panel there too, its tab reads **Factory ↗**; pressing it shows this tab, and pressing it again does not open a second one.
