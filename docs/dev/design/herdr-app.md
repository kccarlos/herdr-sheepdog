# Sheepdog in herdr-app

Status: proposed 2026-12-11. It replaces the earlier small design (herdr-factory.md) and, for herdr-app, the feature table of
[desktop-client.md](desktop-client.md). Boards: `HerdrApp…` in [canvas/](canvas/README.md); not on the canvas yet.
Facts are marked **T** (tried in a test VM on herdr-app 0.1.21), **C** (read in our code), **G** (herdr-app's guide, not tried).

## 1. Who, why, and the smallest version

**Who:** someone who installed sheepdog today, and the owner at their Mac.

**If we skip it:** the window is a copy of an old herdr-app, the factory is invisible, and a factory question shows buttons that always fail.

**The idea:** herdr-app already has terminals, agents, spaces and files. Sheepdog adds **one panel on the right**, as
wide as a phone, so a phone screen fits in it. There are only three places:

1. **The panel**, always there, with two tabs: **Conversation** and **Factory**.
2. **One large window**, when something needs room: the graph, the history, settings.
3. **herdr-app's own terminals**, in the middle. A project is already a herdr-app space with the coordinator and the workers as tabs (C).

So a project's page is the coordinator's terminal in the middle and its status and board in the panel.

**Smallest version:** PRs 1 to 6 in section 7. The engine does not change.

## 2. The window

**Decision: a Sheepdog layout, built on the person's computer from the layout they use, plus our block.** A shipped copy never gets
herdr-app's updates (T: ours is still 0.1.10). Building it from the installed `main.json` gave the new look and kept the panel's width (T).

| Who | What they see |
|---|---|
| New, says yes in setup | Their own window with the panel added; the panel says Welcome (`HerdrAppFirst`) |
| New, says no | Their window as it was. "Sheepdog" in the command palette (⇧⌘P) opens the panel as a floating window that comes back after a restart (T). Its top line offers **Dock it on the right** |
| Has their own layout | The same, from theirs. If herdr-app already docked our panel in it (T: sometimes), we build nothing |
| On our old layout | The same name, rewritten from `main.json` when the daemon is updated. Nothing to press |

**Rejected:** a "Sheepdog" space with our tab. It works on every layout (T), but it is not beside the work, and if the mod goes
it leaves a tab with a red error (T). And a board pane beside the coordinator: a restarted coordinator gets a new tab,
and the old one would keep a lone board.

**How it is built**

- New: herdr-app duplicates the shown layout as `sheepdog` (`layout.clone`), which also copies the person's theme, sizes and
  options (G). Then we add our block.
- The block goes in the row `work-body`, before its right margin; if that is missing, at the end of the top row. If that is not a row either, we build
  nothing and use the floating window.
- The daemon compares the original layout file with the one it built from, at its start and when the panel connects. If it changed, it rebuilds.
- **"Our file is unchanged" is no longer a safe test**, because herdr-app writes other mods' blocks into it (T). So a rebuild first sets aside
  every block of a mod that is neither ours nor in the original. If the rest is what we wrote (sizes ignored, as today), it rebuilds and adds those blocks
  again at the end of the top row. If not, the person edited it: we leave it alone, and the panel says so once.

**Removal:** `sheepdog uninstall` closes our window, switches back to the layout they had, then deletes the layout and the mod.

## 3. The screens

**Panel, top line:** name, voice state, the one voice button that works now, and ⋯ (settings, pair a phone, new conversation). An open question is always above the tab's content.

**Conversation** (`HerdrAppDay`): today's panel, with less on top. An ordinary agent question keeps its buttons and keys 1 to 9.

**Factory** (`HerdrAppProject`): the projects and **New project**. Pressing a project brings
its coordinator's terminal forward (`agent.focus`, works across spaces, T) and shows its board: state, "1 question for you", counts, goal, **Graph · Settings ·
History · ⋯** (new goal, stop), the question, the tasks. The words and their order are the phone's ([factory-ui.md](factory-ui.md), sections 2 and 3). Choosing its space on
the left shows its board if the Factory tab is open.

**Welcome** (`HerdrAppFirst`) shows until there is a project, a voice key or a paired phone; then the two tabs.

**New project** (`HerdrAppNewProject`): opens a new space on this Mac with the first installed agent and one message: *"Help me set up a Sheepdog factory. Run
`sheepdog factory --skill` and follow it. Ask me which folder, and what I want built."* Nothing is built until the owner says start. No agent: "Install Claude Code, Codex or Antigravity CLI, then press again."

**Every phone screen:**

| Phone | Here | Where, or why not |
|---|---|---|
| Conversation, typing, replies, voice buttons | ours | panel; Sheepdog.app has the microphone |
| Questions | ours | panel; a factory question is confirmed in Sheepdog.app (section 5) |
| Agents by state, pin | herdr-app's | Agents, in its sidebar |
| Agent terminal, shell, two side by side | herdr-app's | tabs and split panes |
| New, rename, stop, close an agent; worktrees | herdr-app's | its + menu, tab menu, the terminal |
| Attach a file | herdr-app's | drag it into the terminal |
| Spaces | herdr-app's | Spaces, in its sidebar |
| Files, Changes | herdr-app's | top right |
| Factory: projects, board, task, New project | ours | panel |
| Factory: graph, settings | ours | large window |
| Factory log (only the web has it) | ours | large window, **History** |
| Voice and model settings, languages, replies, devices, pairing, updates | ours | settings window |
| Voice minutes and cost | ours | settings; agents' account quota has no screen anywhere, and none is added |
| Unread marks, muting a space, wrap-up commands | left out | about the phone's notifications, or one command in a terminal |
| Several computers | left out | the panel serves this Mac; herdr-app already lists other machines |
| Mark a bad moment, AI consent, earbuds, lock screen, push | left out | phone matters; here Sheepdog.app notifies |

**Settings** (`HerdrAppSettings`): folds with their current value. Devices can be renamed, removed or reset, and the switches for phones (access, shell, Tailscale certificate) and start at login set, with the setup page's routes (C: open to this computer).
**Keys and checks** opens `sheepdog init` or `sheepdog doctor` in a tab: no form for a key is drawn again, and no key enters the mod.

**When something is wrong**

| What | What they see |
|---|---|
| Sheepdog is not running (`HerdrAppDown`) | What goes on, what waits, **Start Sheepdog** and **Fix it with an agent** (the same as New project, with `sheepdog doctor`) |
| Coordinator starting, stopped or stuck; a failed list | the phone's words and fix ([factory-ui.md](factory-ui.md)) |
| The agent is signed out | its own login screen; the panel keeps the message with **Copy** |
| herdr-app is too old for something | that button is missing; the rest works |
| No Sheepdog.app | the question says "Answer on your phone or by voice" and how to get the app |

## 4. Which herdr-app features earn their place

| Feature | Use | Since |
|---|---|---|
| Built layout, docked block (T) | the panel | 0.1.12 |
| `agent.focus` (T) | every "show" | 0.1.12 |
| New space with an agent and a first message (T, with a fake agent) | New project, Fix it | 0.1.12 |
| Graph drawing: 100 boxes with curved lines drew and took clicks (T) | the graph | 0.1.21 tried |
| Floating window (T) | graph, history, settings; the panel when not docked | 0.1.12 |
| Command palette (G) | Sheepdog, New project | 0.1.18 |
| Dock badge, toast (G) | the number of questions; a new question while the window is in front | 0.1.16 |
| One key, opt-in, to reach the panel | as today | 0.1.12 |

**Left out:** a terminal inside our window (the real one is one press away); a drawer; our own toast, terminal menu and link handling (they replace
herdr-app's); layout options (the panel's edge can be dragged); sounds; herdr-app's live agent states (its sidebar shows them).

**A rule for the code:** one missing import stops the whole mod (T), and the daemon updates the panel by itself. So anything newer than 0.1.12 is
read from `import * as herdr`, and its button is left out when missing.

## 5. The owner's answer on the Mac

Today the daemon takes a factory answer only from a paired device or live voice. The panel is neither, and must not become one: any program can command a mod or
replace its code (T). On a Mac, only the web page helps.

| Option | An agent's mistake, or one that answers itself | A program that attacks on purpose | Cost |
|---|---|---|---|
| **1. Sheepdog.app asks** (`HerdrAppAnswer`). **Answer…** opens it; it loads the question from the daemon itself and sends your click as the paired device it already is | stopped | not stopped: it can pair itself as a Mac today (C: no code is asked), or click for you if you allowed it Accessibility | ~220 lines; no new rule in the daemon |
| 2. Option 1, plus Touch ID, and a new Mac must be approved by a paired device | stopped | mostly stopped | ~300 more; someone without a phone can lock themselves out |
| 3. Let the panel answer | **not stopped**: one short command answers any question | not stopped | ~20 |

**Recommended: 1.** Option 3 is not "the limit we already have": today an agent must pair a fake device on purpose, and your other devices are told (C).Option 2 can come later without changing 1.

Rules: the link carries the question's number and nothing else; no answer is the default button; if the question closed meanwhile, the app says so; a click never counts twice.
**Stop**, **Resume** and **New goal** need no confirmation: the panel runs the `sheepdog factory` commands anyone can type. Resume sends the stored goal unchanged; one changed word is a new goal. Saving a
setting is a question, so it goes through 1.

## 6. What still needs the web

| Only on the web | Who misses it |
|---|---|
| The debug page (prompts, context, event lanes) | developers of sheepdog |
| Talking without Sheepdog.app (`/voice`) | people on Linux |

For a Mac owner the list is empty. The pages stay.

## 7. Pull requests

**First, in a clean test VM:**

| Try | If it fails |
|---|---|
| `layout.clone`, then adding our block: are theme, sizes and options kept? A rebuild across an app update? | build from `main.json`; the options start at their defaults |
| A new space with a real Claude Code, Codex and Antigravity CLI, signed in and out: does the message arrive? | open the agent; show the message with **Copy** |
| Uninstall after a restart: does our window close, with no red tab? | print the one step |
| A project's space: is it named after its folder? | leave the name; the board says it |
| `sheepdog://` from the panel: does Sheepdog.app come in front? | its notification, pressed |
| Badge, toast, palette on screen; the panel on 0.1.12 | drop the one that fails |

| PR | Lines | Its test, and what it catches |
|---|---|---|
| 1 `fix(panel): say where to answer a factory question` | ~60 | a factory question sends no answer, by button or key. Fails today |
| 2 `feat(panel): build the Sheepdog layout from the installed one`; the frozen copy and its mirror go | ~270 | one table of layout files: new look, our block once, another mod's block kept, edited file untouched, no known row |
| 3 `feat(factory): choose models at the first start` (`factory start --set`) | ~40 | with only Codex signed in, start is refused without it and works with it |
| 4 `feat(panel): welcome, and set up with an agent` | ~210 | the first *installed* agent, always on this Mac; Welcome goes when any of the three is there |
| 5 `feat(panel): factory projects and the board` | ~260 | which words win when two states are true; Resume sends the goal unchanged |
| 6 `feat(mac): answer a factory question in Sheepdog.app` | ~220 | the question comes from the daemon, not the link; a closed question sends nothing |
| *Stop here: one new person sets up a factory without help* | | |
| 7 `feat(panel): the task graph` | ~280 | no task is lost by folding; no line runs into a done task |
| 8 `feat(panel): devices, use and updates in settings` | ~190 | a refused change shows the daemon's reason and the old value |
| 9 `feat(panel): task, history and project settings` | ~300 | a proposed setting never shows as saved before the answer |
| 10 `feat(panel): palette, badge and toast` | ~60 | a question gives one toast, not one per copy of the panel |

About 1,900 lines. Tests are on plain-JS models, Go or Swift units. Each PR ends with a look in the VM.
PR 3: a new project's models are all Claude, so someone with only Codex cannot start.

## 8. Questions for the owner

1. **May we rebuild the Sheepdog layout from each person's own window, and keep it current?** People on our old one get the new look unasked. I suggest yes.
2. **How should you answer factory questions on the Mac?** I suggest Sheepdog.app asks you (option 1). It stops an agent, not a program built to attack you.
3. **May the setup agent choose the models at a first start, without your Save?** It tells you which. Later changes still need your Save. I suggest yes: otherwise someone without Claude Code cannot start.
4. **May we take our frozen layout out of herdr-app's public gallery?** The panel stays listed, and setup builds the layout. I suggest yes: the copy there is the old window.
