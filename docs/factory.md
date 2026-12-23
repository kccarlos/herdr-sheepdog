# Factory

**Give a GitHub repository a goal. The factory plans, builds, reviews, tests and
merges it; you step in for decisions.**

<p align="center">
  <img src="../assets/docs/factory-board-web.webp" alt="A factory board with tasks grouped by state and a question for you" width="760">
</p>

A coordinator splits the goal into tasks, workers build each in its own git
worktree, reviewers check the diffs, and passing pull requests are squash-merged.
The factory is one way to lead a project: [who does what](how-it-works.md).

## What you need

- [Sheepdog](quick-start.md#2-install-sheepdog) running on
  [`herdr-core`](install.md#first-herdr) (`hc`), not `herdr-tui`, on a Mac or
  Linux.
- A git repository (Git 2.38+) with a GitHub remote you can push to, and
  [`gh`](https://cli.github.com) signed in.
- A pull-request CI workflow on the default branch, and no required approving or
  code-owner review there.
- Claude Code, Codex or Antigravity CLI (`agy`), signed in. Claude Code is the
  default.

With a fine-grained token or a tight quota, read
[the full list](factory-details.md#what-the-factory-needs-in-full). To check a
folder: `sheepdog factory doctor ~/repo`.

## Start a project from `/factory`

1. Open `http://127.0.0.1:7777/factory` on the computer running Sheepdog (from
   a phone, [pair its browser](browser.md#open-it) first).
2. Click **New project**, pick the folder and write the goal.
3. Fix any failed start check, then click **Start the project and its agents**.
   The first time, the page asks for a pairing code: choose **Pair browser…** in
   Sheepdog.app, or run `sheepdog pair --browser here` in a terminal and open the link it
   prints, or paste it. Phone access can stay off.

| Web | iPhone |
|---|---|
| ![Start checks of a new project on a phone, with one failing check, its fix and Start turned off](../assets/docs/factory-new-project-web-phone.webp) | ![The New project sheet on an iPhone: a folder, the goal and the Start button](../assets/docs/factory-new-project-iphone.webp) |

To stop a project, press **Stop** on its board (in the app, **⋯ ▸ Stop the project**) or run `sheepdog factory stop`.

### The coordinator asks before it starts

It tells you what it understood, asks up to three questions and waits. Nothing is
built until you say **start**: in its terminal, on the **Start with this plan?**
card or by voice. End the goal with *"Start now."* to skip this. An agent in
herdr can set a project up for you (`sheepdog factory --skill`); it still waits
for your start ([details](factory-details.md#starting-and-safety-in-full)).

## When it needs you

You hear from it only for a question that needs you, an override that finishes or
stops, or a coordinator stuck at a prompt. Answer in Sheepdog.app
(**Answer…**), on `/factory`, in the iPhone or iPad app, or by live voice
([details](factory-details.md#answering-a-factory-question)).

<p align="center">
  <img src="../assets/docs/factory-app-web-phone.webp" alt="A factory project in the web app on a phone, with its question and two answers" width="240"><br><sub>A question from the factory, in the web app.</sub>
</p>

### How the factory stays safe

Its agents run **without approval prompts** and merge into your base branch,
using your model accounts' quota. These rails apply instead:

- **Only you answer the questions that matter:** a gate, release, early merge,
  paid key, delete, install, reset or setting change. Only a tap on a paired
  phone or paired browser, or your live voice, can; agents, typed chat and local
  web requests cannot.
- **Settings change only on your Save.** One exception: the first start may set
  models and `max_running` with `--set`. Later starts with other values are
  refused. Only deleting Sheepdog's data resets that:
  `sheepdog data clear --all` deletes **everything** in its data folder, all
  projects included, not just this setting.
- **No Lock Screen Approve button.**
- **Each role has its own token** and does only its job. A worker's question says
  "the worker asks", one per task at a time; a bare "yes" never allows it (say
  "allow delete"). A waiting task keeps its place. All runs share your user
  account: this stops agent mistakes, not a hostile program; GitHub branch
  protection is the backstop.
- **An early merge covers one commit** (or clean base merges ahead of it). It
  needs your confirmation, recommends **No, wait**, stops if CI gets worse and
  respects conflicts, dependencies and one merge at a time.
- **Checks:** a start is refused on any failed check; workers report ready from a
  clean worktree with passing proofs; reviewers are read-only where the CLI
  allows (Claude Code, Codex), and a changed worktree voids the review.
- **Codex only** gets no plan check or second look: plans are accepted unchecked.

### Updates while it runs

A Sheepdog update does not stop the factory
([what waits and what fails](factory-details.md#a-sheepdog-update-while-it-runs)).

## If it does not work

| You see | Fix |
| --- | --- |
| A failed start check | Do the fix it shows, then **Check again**. |
| `herdr-core` unavailable | Run `hc server start` or open herdr-app. |
| No new tasks start | `sheepdog factory status` lists the alerts: quota, full disk, a macOS consent prompt or a signed-out coordinator. |

## More

- [The board, merging early, stop and resume, settings](factory-details.md)
- [Commands](commands.md#factory) and [settings](config.md#factory-settings)
- What is [stored](data.md) and [sent](privacy.md#what-is-stored-on-your-computer)
- [Safety](safety.md)
