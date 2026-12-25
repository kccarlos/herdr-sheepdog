# Tests first in a rewrite or large change (coordinator.md)

**Question.** Given a rewrite or another large change, does the coordinator plan first a task that only adds tests of what must stay, passing on today's code, and hold every other task until those tests are merged? And does a small change stay one task?

**Change.** One sentence added to the planning lines of `internal/factory/coordinator.md`, after the contract-task sentence. Before is main at 52c9ba59a.

**Setup.** `claude -p` on the subscription, `claude-opus-5-6`, medium effort (the coordinator's default), with no settings, CLAUDE.md or MCP servers, in an empty folder. The message was `coordinator.md` and `greeting.md` with the fields filled and the source marks stripped, as the engine builds the first prompt; a stub `sheepdog` kept the plan file. Three made-up goals, each ending "The code is not checked out in this folder yet: plan from this description and do not wait for it. Start now.":

- **rewrite** (3 runs per arm): rewrite a 9,000-line Python web service in Go, HTTP API unchanged.
- **storage** (3 runs per arm): move a 6,000-line TypeScript CLI from Markdown files to SQLite, options and output unchanged.
- **small** (2 runs per arm, control): add a `--shout` flag.

16 runs, one round, no run repeated or dropped. 4.38 USD at list price.

**Scored** from the plan files by script and read by hand. "Early" is a feature, refactor or build task that can start before every test task that comes ahead of the product work is merged (by `after`, followed through).

| Run | Tasks before → after | First task before | Early tasks before | Early tasks after |
|---|---|---|---|---|
| rewrite 1 | 23 → 26 | docs inventory | 2 of 14 | 0 of 17 |
| rewrite 2 | 23 → 20 | docs inventory | 13 of 15 | 0 of 14 |
| rewrite 3 | 23 → 20 | docs inventory | 14 of 15 | 0 of 15 |
| storage 1 | 11 → 9 | tests | 5 of 9 | 0 of 7 |
| storage 2 | 10 → 10 | tests | 4 of 8 | 0 of 8 |
| storage 3 | 8 → 11 | tests | 0 of 7 | 0 of 9 |
| small 1 and 2 | 1 → 1 | the flag | none | none |

- **First task.** After: a tests-only task in 6 of 6 large runs (one of the six, rewrite 2, also wrote a list of the routes, `contract/ROUTES.md`, with no product code). Before: in 3 of 6 (all three rewrites began with a document listing the routes).
- **Waiting.** After: 6 of 6 large runs hold all product work until every one of those tests is merged. Before: 1 of 6.
- **Leave the tests alone.** After: every later brief says so, in 6 of 6 large runs. Before: no rewrite run had such a sentence; one storage run had it, in 5 of 9 briefs.
- **The tests are several tasks** (2 to 7), because a task has a size limit. The new sentence says "a task"; no run squeezed them into one.
- **What main already did.** Without the sentence the coordinator still planned tests of current behaviour early in all 6 large runs. What it did not do was wait for them.

**What this does not show.** One wording, one model, English, made-up projects with no code to read, no middle-sized change (the only small one is a single flag) and no new project, so where "large" begins is unknown, and 3 runs per case (with 6 of 6, a true failure rate up to about 39 % is still possible at 95 %). The stub accepted every plan; the engine's plan checks did not run, and no plan was carried out. "Passing on today's code" and "do not change these tests" are words in briefs: the engine checks neither. Whether fewer tasks are reopened after merge, which is the point, can only be seen in real projects.

**After these runs** one clause was added to both reviewer templates (`reviewer_cmd.md`, `reviewer.md`): in a task that only adds tests of existing behaviour, a test "cannot fail without the change" when it still passes with that behaviour broken. Without it, a reviewer could reject every test of such a task, since all of them pass on the base. No model run tried this clause.

Raw streams, plans and the run script are kept outside the repo, on the maintainer's Mac.
