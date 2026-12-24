# Factory details

**The factory board, answering questions, merging early and settings.**

What the factory is and how to start one is in [factory.md](factory.md).

## What the factory needs, in full

- **A Mac (or Linux machine) running sheepdog on `herdr-core` (`hc`).** The factory uses `herdr-core`, not `herdr-tui`. On a Mac, [herdr-app and Sheepdog.app](mac.md) let you pair your local browser to start projects, change settings, and answer asks right on `/factory`.
- **A local git repository (Git 2.38 or later) with a GitHub remote and push access.** Install the [GitHub CLI (`gh`)](https://cli.github.com) and sign in with an account that can push to the repo and read its CI. A fine-grained token needs, besides write access to **Contents** and **Pull requests**, read access to **Commit statuses** and **Actions** (it cannot be given Checks, so the factory reads only the checks' overall state and the workflow runs; without them it never sees CI finish and merges nothing). With such a token a red CI cannot name the failed check, so the worker is told to look with `gh run list`, and a flaky job is not re-run for it.
- **A pull-request CI workflow on the default branch** (under `.github/workflows/`), with **no required approving or code-owner review** on that branch—the factory merges passing PRs itself.
- **The coding CLIs you want to use, installed and signed in.** A new project defaults to Claude Code (`claude`) for the coordinator, workers, and reviewers; you can choose Codex (`codex`) or Antigravity CLI (`agy`) for coordinator, worker, and reviewer roles—and `claude` or `agy` (not `codex`) for retro and plan reviewer roles—when you start a project or later in settings.
- **`codexbar` (optional)** if you want the factory to hand off and pause before a provider quota window hits its floor.

To check a folder from the terminal before starting, run:

```sh
sheepdog factory doctor ~/repo
```

Every failing check prints a one-line fix (`--no-canary` skips the short test prompt so it spends no tokens).

## The New project form

Make sure the daemon is running (`sheepdog start`), then open the factory page in a browser on the computer running sheepdog:

```text
http://127.0.0.1:7777/factory
```

Use your configured `web.port` if you changed it from `7777`.

**From a phone or another computer:** turn on phone access and pair that browser once by scanning the code ([browser.md](browser.md#open-it)), then choose **Factory** in the menu of the conversation. Every button works there too. A browser that is not paired sees no project, only how to pair. To cut one off, press **Revoke** on the setup page.

Click **New project** to set up your repository:

1. **Pick the folder** (or choose one under **folders sheepdog knows**) and write the **goal** in plain words.
2. **Choose models** if you want anything other than the Claude defaults, and set **Tasks at once** (how many tasks run at once; default `5`).
3. **Check this folder.** The **start checks** card verifies git, your chosen coding CLIs, GitHub access, your PR workflow, branch review rules, and base protection. A warning does not stop you; every failure shows a fix, and terminal commands (`run:` fixes) include a **Copy** button. If a failure is for a CLI you do not use, change the models above and click **Check again**.
4. **Click Start the project and its agents** once no check fails. The first time you start a project or answer an ask from `/factory`, the page asks for a one-time browser pairing code ([remote-access.md](remote-access.md#pair-a-phone-or-a-browser)).

<p align="center">
  <img src="../assets/docs/factory-new-project-web.webp" alt="Start checks on the New project form: one failing check with a fix to copy, and the Start button off" width="760">
</p>

You can also start a project from the terminal (`sheepdog factory start ~/repo --goal "Add dark mode to the settings screen"`), which runs the same start checks first. See [commands.md](commands.md#factory) for all CLI flags.

## Watching a factory

`/factory` refreshes automatically every few seconds.

### Several projects at once

When you have two or more projects, `/factory` opens the **projects** overview—one card per project, ordered so projects that need you or are actively running come first. Click any card to open its board, or **+ New project** to add another repository.

<p align="center">
  <img src="../assets/docs/factory-overview-web.webp" alt="The factory page listing a running and a finished project" width="760">
</p>

### The task list and step bars

Inside a project, the **list** view groups tasks in attention order—**needs your approval**, **waiting on you**, **blocked**, **waiting on CI**, **working**, **waiting on others**, **queued**, and a collapsed **done** list. Each row shows a step progress bar (**plan review → planned → implementing → review → CI → merged** by default, plus **retro** if a retro round runs and an ended step—**closed**, **dropped**, or **split**—when a task ends without merging) and the active model. The sidebar shows open **asks for you** and currently running **agents** (one active worker or reviewer per task).

<p align="center">
  <img src="../assets/docs/factory-board-web.webp" alt="The task list, grouped by state, with asks for you and running agents" width="760">
</p>

### The task graph

Switch to **graph** to see how tasks depend on one another across layers. On a narrow window, the graph scrolls sideways (or you can switch back to **list**). Click any node to open that task.

<p align="center">
  <img src="../assets/docs/factory-graph-web.webp" alt="The task dependency graph of a project with twenty tasks and their states" width="760">
</p>

Every task state you will see on the graph and board:

| State | Meaning |
| --- | --- |
| **needs your approval** | Waiting on an owner gate you need to approve before it moves on. |
| **waiting on you** | Waiting on your answer to an open ask. |
| **blocked** | Paused or parked (for example waiting on the coordinator after a recap or failure). |
| **waiting on CI** | Reviews passed; waiting on GitHub CI checks and merge. |
| **working** | A worker is implementing (or fixing review findings), or a reviewer is checking the diff. |
| **waiting on others** | Depends on upstream tasks that are not done yet. |
| **queued** | Ready to run as soon as a concurrency slot opens. |
| **done** | Squash-merged into the base branch. On the **list**, **closed**, **dropped**, and **split** tasks also group under **done**; the **graph** shows them separately below. |
| **closed** *(graph)* | Ended without merging (for example its PR was closed or nothing needed changing). |
| **dropped** *(graph)* | Removed from the plan by the coordinator without merging. |
| **split** *(graph)* | Ended without merging after a recap split the task into smaller tasks. |

The iPhone and iPad app uses two more words: **not started** for a task that is queued or waits for others before any review, and **paused** for work that had begun when the project stopped or could not go on.

### Inside a task

Click any task in the list or graph to see its steps checklist, its **brief**, the engine's current status (with an expandable **details** fold), its dependencies, and the log filtered to that task.

<p align="center">
  <img src="../assets/docs/factory-task-web.webp" alt="One factory task with its steps, brief, agent and dependencies" width="760">
</p>

### The project log

At the bottom of the board, **log** records the story of the project—when you started it, what the coordinator planned, each PR opened, every review verdict, and each merge. Filter by a single task or tick **show routine checks** when you want the fuller trace.

<p align="center">
  <img src="../assets/docs/factory-log-web.webp" alt="A finished project with the Reopen with a new goal button and its log" width="760">
</p>

From a terminal, `sheepdog factory status` prints every task's state plus any active alerts, and `sheepdog factory log -n 30` shows the recent steps.

## Answering a factory question

While the factory runs, routine worker, reviewer, and coordinator updates stay quiet so they do not interrupt your voice session or spam phone notifications. You hear from it only when:

- **An ask needs the owner** (such as a gate, delete, install, release, setting change, or merge override; routine design choices stay between workers and the coordinator).
- **An override finishes or stops.**
- **The coordinator is stuck** on a terminal prompt.

Whenever any project has an open ask, the **needs you** button in the top right of `/factory` opens a list across all projects and jumps straight to the ask card.

<p align="center">
  <img src="../assets/docs/factory-needs-you-web.webp" alt="The needs you list of open questions across projects" width="760">
</p>

You can answer an open ask in four ways:

1. **In Sheepdog.app (Mac).** Press **Answer…** on the ask's card in the Sheepdog panel in herdr-app. Sheepdog.app shows the question and its options; **Not now** (also Return and Escape) sends nothing. The first answer adds this Mac to sheepdog's paired devices, with no code.
2. **On the card in `/factory`.** Click an option button on the card. A phone or another computer needs a browser you paired by scanning the code. On the computer itself, the first press asks for a pairing code ([remote-access.md](remote-access.md#pair-a-phone-or-a-browser)), then your answer sends automatically.
3. **On the card in the iPhone or iPad app.** Factory asks arrive as push notifications and appear as question cards. Tap the notification to open the card and choose an option—factory notifications deliberately have no lock-screen **Approve** or **Decline** buttons ([phone.md](phone.md#notifications)).
4. **By live voice.** While a voice session is live, sheepdog reads open asks with their options and recommendation. Say the option label, or *"option 1"* through *"option 3"* (*"first"* through *"third"*) to pick options 1–3 on any ask; bare numbers like *"1"* are not matched, and options 4 and above require the exact label. An ordinary question (starting a plan, merging a task, or another gate the coordinator asks about) also takes an answer in your own words, in any language: *"yeah, go ahead"*, *"可以"*, *"no, change it first"*. Sheepdog says which option it took. With Gemini as the [orchestrator](models.md), also when it steps in as the backup, say the option's name or *"option 1"* instead. It answers nothing if you hesitate, ask something back, or spoke before the question was read out. A release, paid key, delete, install, reset, early merge, setting change, or dropping a task always needs the words of its option. If more than one ask is open (for an answer in your own words, an agent's question counts too), name it too—a task ask is named by its task ID, and a project-wide ask by its project ID.

On Linux (or a Mac without `Sheepdog.app`), run `sheepdog pair --browser here` in a terminal and open the link it prints, or paste it into the page (phone access can stay off), or answer from a paired phone or by live voice. Typed chat messages and agents can never answer a gated ask ([how the factory stays safe](factory.md#how-the-factory-stays-safe)).

The Sheepdog panel in herdr-app shows an open ask too, but does not answer it itself: its card (behind **See question** when the panel is short) lists the options, and keys 1-9 do nothing while it is the first question. On a Mac with Sheepdog.app installed the card has **Answer…**, which opens the ask in Sheepdog.app; with an older Sheepdog.app it says "Get the latest Sheepdog.app (brew upgrade --cask kccarlos/tap/sheepdog-app) to answer here". Elsewhere the card says to answer in one of the other ways. While the coordinator's terminal runs, the **Start with this plan?** card also says to say start there, with **Show the coordinator**.

## Merging early (overrides)

If you want to merge a ready task without waiting for review or CI, tell the coordinator in its terminal (for example, *"merge T1 now"*). The coordinator opens an **override** card filled directly from live git and GitHub state (task, PR, commit, CI state, and whether the worktree has unreported work) with **Yes, merge now** and **No, wait** (recommended). Confirming covers that commit (or clean base merges ahead of it), cancels itself if CI gets worse, and still respects merge conflicts, unmet dependencies, and one merge at a time ([how the factory stays safe](factory.md#how-the-factory-stays-safe)).

## Stop, resume, new goal, reopen

Under the project's goal on `/factory`, the project bar controls its lifecycle:

- **Stop** (confirmed with **Stop the project**) stops the project and every agent run it started while keeping the plan and history intact.
- **Resume** restarts a stopped project with the same goal.
- **New goal** sends a fresh goal to the coordinator so it updates the plan while keeping your folder and settings.
- **Reopen with a new goal** starts a new goal on a finished project (as shown on the `recipes` project above).

By live voice, *"stop the factory"* stops running projects and *"start the factory"* only resumes a stopped project with its existing goal (it cannot set a new goal, reopen a finished project, or start the first plan of a project that is waiting for you: answer its card for that). From a terminal, use `sheepdog factory stop` and `sheepdog factory start` (passing the same `--goal` to resume or a new `--goal` to change direction; see [commands.md](commands.md#factory)).

## Settings and models on the board

Scroll down on a project's board to open **settings**. Everything here applies to **this project only**.

<p align="center">
  <img src="../assets/docs/factory-settings-web.webp" alt="Project settings: tasks at once, reviews before a merge, quota to keep and the models for each role" width="520">
</p>

- **Models per role:** Click **Edit** on **Coordinator models**, **Worker models**, **Reviewer models**, **Second look models** (used when a task's reviews keep failing), or **Plan checker models** (checks new plans before workers start) to choose an ordered list of CLI, model, and effort (`low`, `medium`, `high`). Coordinator, worker, and reviewer roles support `claude`, `codex`, and `agy`; **Second look models** and **Plan checker models** support `claude` and `agy` (not `codex`). The factory uses the first candidate it can start, and enforces as a hard rule that reviewers (and retro reviewers) differ from the worker—it refuses to start if no distinct reviewer candidate exists.
- **Tasks at once:** Sets how many tasks run concurrently (`1–20`, default `5`; one extra slot beyond `max_running` is granted at the cap for an urgent task or one you just answered).
- **Reviews before a merge** and **Quota to keep** are on the card too.
- **All settings:** Expand **all settings** for review counts, timeouts, size caps, and quota floors—every key, default, and range is documented in [config.md](config.md#factory-settings).

When you change a setting on `/factory`, sheepdog reads back the new and current values on a confirmation card (**Save** / **Keep current**). Confirming **Save** applies the change on the next pass without restarting running agents.

From a terminal in the project's folder, `sheepdog factory settings` prints every setting, and `sheepdog factory settings propose max_running 3 --why "small repo"` opens the same card; the reason goes in the project log, not on the card. The coordinator can propose a setting this way too, but only your **Save** changes it.

## Starting and safety, in full

Before a project's first plan, the coordinator talks with you in its terminal, in your language: it says what it understood, asks at most three short questions, and waits. Nothing is planned or built until you say **start**, however long that takes. Say it in the coordinator's terminal, on the **Start with this plan?** card, or by voice through sheepdog (*"tell notes to start"*). Once the first plan is applied, the card closes by itself; it is cancelled, not answered for you. To skip the talk, end the goal with *"Start now."* Once the factory runs, it does not stop because nobody replies. An agent in herdr can set one up for you: it runs `sheepdog factory --skill` to learn the commands, and still waits for your start.

The rules are in [How the factory stays safe](factory.md#how-the-factory-stays-safe).
The detail behind them:

- The commands run without prompts: `claude --permission-mode bypassPermissions`,
  `codex --dangerously-bypass-approvals-and-sandbox` and
  `agy --dangerously-skip-permissions`.
- The first start's `sheepdog factory start --set` may come from you or from an
  agent helping you set up. A project counts as existing even when stopped.
- Every factory run gets its own random token: a worker cannot start or stop a
  project, apply plans, submit reviews or answer your questions. A worker can ask
  you directly before a release, a paid key, a delete, an install or a reset.
  When open cards hold every place, the project shows once that its tasks wait
  for your answer and nothing else can start.
- An override card is filled from live git and GitHub state.
- The second look and the plan check run only on `claude` or `agy`.

## A Sheepdog update while it runs

A running factory carries on through a Sheepdog update. The daemon is away for a few seconds; agents keep working in their herdr-core terminals, and the new daemon reads its records and GitHub again and goes on where the old one stopped. A `sheepdog factory` report, start, stop or settings proposal sent in that gap waits up to 20 seconds for the daemon instead of failing; other factory commands, such as status, fail at once, so run them again. A GitHub call the restart cuts short is either made again, where repeating it is safe (a push, opening, updating or merging the pull request), or never sent twice (a CI re-run, a workflow dispatch), and the factory moves on without it.
