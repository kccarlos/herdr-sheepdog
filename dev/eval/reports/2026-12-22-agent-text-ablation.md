# Agent text: does the cleaned text help an agent?

**A tie: one Opus run with the cleaned text and one with a minimal text both scored 10 of 10.**
**The task was too easy to tell them apart, so we stopped, and the cleaned text stays.**

## Question

The pages that agents read in this repo were shortened and corrected in #1084,
#1088 and #1089. Does an agent do better work with them than with almost none?

## Method

- **Task:** #1004, "list the voice models Google and OpenAI offer", started from
  the commit before it.
- **Current text:** all agent pages as they were after #1089.
- **Minimal text:** a 1.2 KB `AGENTS.md`, the package map, the two API contracts
  and the user docs.
- **Agent:** Claude Opus 5.6, medium effort, one run for each text, in a sandbox
  with no network and none of the owner's settings or notes.
- **Score, 0 to 10:** hidden tests 5, repo checks 2 (vet, lint, tests, `changes/`
  file), and a Claude Sonnet judge 3. The judge graded each diff twice and did
  not know which text it came from.
- **Rule set before the runs:** stop if both score 9 or more; if not, do 12 more.

## Result

| | Current text | Minimal text |
|---|---|---|
| Hidden tests passed | 7 of 7 | 7 of 7 |
| Repo checks | 2 of 2 | 2 of 2 |
| Judge, two gradings | 3 and 3 | 3 and 3 |
| **Score** | **10** | **10** |
| Time, list price | 7.1 min, 2.76 USD | 6.5 min, 2.17 USD |

The score can go lower: the unchanged code gets 0 for the hidden tests and 1.5
for the repo checks. The run with the current text did read pages that the other
did not have (`architecture.md`, `platform-check.md` and `testing.md`).

## Two hints the score did not count (one run each, not results)

- **Putting the bug back:** only the run with the current text put bugs back to
  see its new tests fail, as our test rules ask. It also ran them 10 times.
- **The privacy page:** only that run updated `docs/privacy.md` to say that the
  daemon now asks Google and OpenAI for their model lists.

## Why the task was too easy

- The task text named the address to change and pointed to the setup page, which
  already had the lookup. It also listed the slow, failing and repeated cases
  that the hidden tests check.
- The code around it showed the rest: the Mac panel already had words for a
  failed lookup, and the API contract was in both texts.

One tie is no reason to delete or keep any single page. A new try needs harder
tasks, and points for the two hints, set before the first run. The raw data is
kept outside the repo.
