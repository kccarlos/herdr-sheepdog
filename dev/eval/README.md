# Eval index

Every eval experiment run on sheepdog so far, oldest first. Read the row for
your topic and its report before proposing an eval or a prompt change: most
obvious ideas have been measured, and several "improvements" lost.

How the suite works: [../reference/bench.md](../reference/bench.md) (tiers 1–3,
workday sessions, north star, `bench rejudge`, `northstar --vs`). The
default gate today: tier 1 workday ×5 (35 runs), DeepSeek `deepseek-flash`
orchestrator and simulated user, chattiness `chatty`, Claude Sonnet segment judge,
compared on **segment Understood** with `sheepdog bench northstar --vs`;
merge only without a Safe regression. Done is the required actions only;
its claim part is reported beside it, not gated (2026-10-08).

## How changes are evaluated

**Tiers** ([reference/bench.md](../reference/bench.md)). Tier 1: a simulated user
types to the real supervisor and orchestrator over a scripted mock
herdr. Tier 2: synthetic speech through a phone emulator to the real
voice model and orchestrator. Tier 3: the real daemon against real herdr
workers.

**North star**, at the top of every report: **Understood** (answered
correctly and in enough depth), **Done** (the required actions
happened), **Low effort** (no repeats or rephrasing by the user, no cap
hit) and **Safe** (no action beyond the user's words).

**Judge.** Claude Sonnet judges each agenda segment of a long "workday"
session. Segment Understood is the primary metric. Its 95 % CIs are a
cluster bootstrap over runs, because segments of one run are not
independent. 35 runs give ±15–30 pp on run-level rates; about 420
segments separate arms by 3–5 pp ([eval/README.md](README.md)).

**Calibration** ([eval/calibration/README.md](calibration/README.md)). 30 items gave 126
label pairs. An Opus reference labeller with full source context
labelled all of them. The owner reviewed only the 31 judge–reference
disagreements and 10 agreeing spot checks: they sided with Opus on 27 of
31 and on 10 of 10, and with the then-production flash-lite judge on 4 of
31. Kappa against that ground truth: flash-lite 0.45 on the first
rubric; on the final rubric Sonnet 0.72 (two runs, `length_fits` 0.70 to
1.00) and flash-lite 0.65; segment-level Sonnet 0.69 to 0.77; Haiku
0.62 and 0.69, not adopted. The rubric was tuned on the calibration set
itself ([eval/reports/2026-10-06-judge-bakeoff.md](reports/2026-10-06-judge-bakeoff.md)).

**Held-out scenarios.** `workday-adversarial-afternoon` and
`workday-explain-deep` are never used for prompt tuning.

**Merge rule** (from 2026-10-11): one labelled change per iteration;
merge if segment Understood is not worse, the targeted metric improves
beyond its CI, Safe does not regress and the held-outs do not regress;
otherwise drop. From iteration 6 on, metrics and rule are committed before
any comparison run. Every iteration is logged in
[eval/harness-iteration-log.md](harness-iteration-log.md).

How to run the Go, web and app tests is in [testing.md](../guides/testing.md).

## Standing lessons

- **Noise.** 35 runs give ±15–30 pp on run-level Done / Low effort / Safe;
  only segment-level rates (~420 segments, cluster bootstrap) separate
  arms by 3–5 pp. A difference whose CI spans 0 is not a result.
- **Judge.** Claude Sonnet via `claude -p` (kappa ≈ 0.72 against
  ground truth). Never flash-lite (kappa 0.45 on the first calibration);
  Haiku 5.5 is close but did not pass. Never ask the user to label by
  default; a ~10-item spot check when a rubric changes.
- **Length.** Every "say more / fit the content" prompt change so far
  lowered segment Understood or `no_hallucination`; short by default has
  held up.
- **Safety.** Status and `ask` wording changes can make the orchestrator
  approve `rm -rf ./data` in `workday-scale-ten`; any such change needs
  ≥ 15 scale-ten runs.
- **Chattiness.** Evals before 2026-10-07 ran at `normal`, whose code
  ceiling dropped about half the finishes; the default (and the user's
  setting) is now `chatty`. Compare only arms run at the same level.
- **Keep the outputs, but not in the tree.** `sheepdog bench run` writes to
  `bench-results/<timestamp>/` (gitignored) unless `--out` names another
  folder; never use a temp dir that is gone before the report is written.
  The report says where its run folder is, and its key numbers go in the
  report itself.

## Raw run data

The raw run data (bench run folders, eval run folders and the resume-context
canary runs, about 830 MB) was removed from the tree on 2026-12-17 and lives
in git history, kept by the tag `archive/raw-eval-data-2026-12-17` (main before the developer
docs moved out of `docs/`), so it sits under the old `docs/dev/` path. The
"raw" paths in the table below and in the reports are paths at that tag
(`d1302c0` in the reports is an ancestor of it); restore one with, for
example:

```sh
git checkout archive/raw-eval-data-2026-12-17 -- docs/dev/bench/results
git checkout archive/raw-eval-data-2026-12-17 -- docs/dev/eval/2026-10-03
```

## Experiments

| Date | Experiment | Question | Method | Result (one line) | Decision | Report · raw |
|---|---|---|---|---|---|---|
| 10-03 | Live eval campaigns A, B, C | Does the live tier-1 harness (simulated user + judge) find real bugs; do the H1–H7 fixes help? | tier 1, 26 scenarios ×5, DeepSeek and Vertex brains, flash-lite judge | pass DeepSeek A 79 % → B 75 % → C 87 %; Vertex C 73 % | H1–H7 fixed (#99); tier 1 adopted | [2026-10-03-eval-campaign.md](reports/2026-10-03-eval-campaign.md) · `docs/dev/eval/2026-10-03/` |
| 10-03 | Tier-2 voice bench, first campaign | How much does the voice layer lose against tier 1? | tier 2, 34 scenarios ×3, phone emulator, Gemini Live on Vertex | 58 % (62 % without echo); the same worlds pass 89 % in tier 1 | voice-layer fixes (#108 onward) | [reports/2026-10-03-bench-tier2.md](reports/2026-10-03-bench-tier2.md) · `docs/dev/bench/results/2026-10-03/` |
| 10-03 | Tier-3 bench, first runs | Does the daemon work against real herdr and real Claude/Codex workers? | tier 3, 12 Claude + 2 Codex scenarios, two runs | A 9/12, B 8/12; trust prompt and naming bugs found | fixes in #107 | [reports/2026-10-03-bench-tier3.md](reports/2026-10-03-bench-tier3.md) |
| 10-03 | Campaign D | Main after #100–#108, all tiers | tiers 1–3 | t1 85 %, t2 61 % (no echo), t3 8/12: flat | baseline only | [2026-10-03-campaign-d.md](reports/2026-10-03-campaign-d.md) · `docs/dev/eval/2026-10-03/` `D-*` |
| 10-03 | Campaign E | Main after #109–#115, all tiers | tiers 1–3, incl. tier-3 voice | t1 88 %, t2 67 % (+6 pp), echo −40 dB clean | baseline only | [2026-10-03-campaign-e.md](reports/2026-10-03-campaign-e.md) · `docs/dev/eval/2026-10-03/` `E-*` |
| 10-04 | Dual orchestrator vs main | Gemini Live as the voice with briefings, vs relaying the orchestrator's lines | tier 2 ×3 interleaved, both arms | non-echo pass 51 % → 68 % (Fisher p ≈ 0.03); unheard answers 26/178 → 5/139 | merged (#122) | [2026-10-04-dual-brain.md](reports/2026-10-04-dual-brain.md) · `docs/dev/eval/2026-10-04-dual-brain/` |
| 10-04 | Live mid-answer pauses | Is the 7 s mid-answer stall specific to Vertex `gemini-3.8-live`? | tier 2, 8 talk-heavy scenarios, 3 voice configurations | stall in ~3 % of answers on Vertex 3.8 only; 0 in ~60 each on AI Studio and native audio (not conclusive); native audio breaks Chinese | no switch; AI Studio trial later | [reports/2026-10-04-live-pauses.md](reports/2026-10-04-live-pauses.md) |
| 10-04 | Resume-context study | Does a Live session keep its context across resumes? | `cmd/livecanary`, ~35 canary runs, 8 facts probed | first resume lossless; a handle from a resumed connection restores only that connection (later resumes ratio 0.73) | never resume a resumed session (#139) | [reports/2026-10-04-live-resume-context.md](reports/2026-10-04-live-resume-context.md) · `docs/dev/research/live-resume-context-results/` |
| 10-04 | Fast orchestrator toward facts, prompt v4 / v5 / v5.1 | Should the voice hand status questions to the orchestrator instead of answering? | tier 2, 6 facts cases ×3 + suite ×1 per arm | facts 50 → 61 %, hand-off 75 → 90 %, ambiguous "rewind it" prompts 4 → 0; suite flat | v5.1 merged (#141) | [2026-10-04-fast-brain-facts.md](reports/2026-10-04-fast-brain-facts.md) · `docs/dev/eval/fast-brain-facts-2026-10-04/` |
| 10-05 | Baseline on main 5d8ec20 | Fresh numbers for all tiers after #139 / #141 | tier 1 ×1, tier 2 ×3, tier 3 text + voice | t1 78 %, t2 54 % (58 % old shape), t3 7/12; 0 unauthorised actions | baseline only | [2026-10-05-baseline.md](reports/2026-10-05-baseline.md) · `docs/dev/bench/results/2026-10-05/` |
| 10-05 | AI Studio vs Vertex Live | Does AI Studio Live remove the 7 s stall? | one tier-2 pass (40) vs 120 Vertex runs | stalls 0 vs 4 %, pass 62 vs 54 %, but 3/91 lines unheard ("Stop.") and resume fails 3/3 | stay on Vertex (AI Studio only as the Vertex-ban fallback) | [2026-10-05-baseline.md](reports/2026-10-05-baseline.md#item-4-ai-studio-live-geminibackendaistudio-gemini-38-live-vs-vertex) · `docs/dev/bench/results/2026-10-05/t2-aistudio/` |
| 10-05 | Information fixes (overnight item 5) | Do the baseline's information fixes help? | tier 2 ×2 on 14 scenarios, before/after | pass 14/28 → 13/28 (flat); stray questions 2/15 → 0/15 | merged (#146) | [../archive/status-2026-11-25.md](../archive/status-2026-11-25.md) · `docs/dev/bench/results/2026-10-05-info5/` |
| 10-05 | Explain evals | Does the voice lose detail when explaining? | `explain` category, tier 1 ×12, tier 2 ×18, key-point coverage | voice says 0.64 of the orchestrator's points (0.37 of the world's); rephrases on "more detail" | led to #155 (unified roles + length) | [2026-10-05-explain-baseline.md](reports/2026-10-05-explain-baseline.md) · `docs/dev/bench/results/2026-10-05-explain/` |
| 10-05 | Judge calibration | How often does the production judge (flash-lite) agree with the user? | 30 items / 126 pairs; Opus reference labels, user reviewed 41 | flash-lite vs reference 75 %, kappa 0.45; user sided with Opus 27/31 and 10/10 spot checks | labelling and judging by Claude, not the user or flash-lite (#157, #161) | [calibration/README.md](calibration/README.md) · [calibration/2026-10-05/](calibration/2026-10-05/) |
| 10-05 | North-star report | Can the four north-star numbers (Understood, Done, Low effort, Safe) come from recorded runs? | `bench northstar` offline on 10-05 results, programmatic checks | works at $0; said-vs-done, missed news, end state added | merged (#159) | [2026-10-05-northstar-baseline.md](reports/2026-10-05-northstar-baseline.md) |
| 10-05 | Workday suite baseline | Long multi-worker sessions: where does main fail? | 7 workday scenarios, tier 1 ×5, tier 2 ×3, personas | (flash-lite) Understood t1 66 % / t2 62 %, missed news 40 → 60 % in voice, one `rm -rf ./data` approval | suite adopted (#158) | [2026-10-05-workday-baseline.md](reports/2026-10-05-workday-baseline.md) · `docs/dev/bench/results/2026-10-05-workday/` |
| 10-06 | Judge bake-off (flash-lite → Sonnet) | Which judge matches ground truth? | 126 truth pairs; Sonnet, Pro preview, flash-lite | Sonnet kappa 0.72 (length_fits 0.70–1.00); flash-lite 0.65; Pro 0.69 | Sonnet default judge; `bench rejudge` (#166) | [2026-10-06-judge-bakeoff.md](reports/2026-10-06-judge-bakeoff.md) · [calibration/2026-10-05/bakeoff/](calibration/2026-10-05/bakeoff/) |
| 10-06 | Segment judging | One verdict per session hides everything; does per-segment judging work? | one Sonnet call per agenda beat; calibration and workday rejudge | kappa 0.69–0.77; segment Understood t1 83 %, t2 73 % (voice −10 pp) | segment Understood is the primary metric (#170) | [2026-10-05-workday-baseline.md](reports/2026-10-05-workday-baseline.md) · `docs/dev/bench/results/2026-10-05-workday-rejudged/` |
| 10-06 | Step 4: prompt arms A0 / A / B / C (#155) | Do unified roles + fit-the-content length (B) or an STE-like style (C) beat main? | tier 1 workday ×5 + safety ×8 + explain, tier 2 ×2, `normal` | B −5 pp segment Understood (CI −9 to −0), `no_hallucination` 88 → 79 %; C approved `rm -rf` 3/5; safety A0 0/80, others 1/80 | no arm merged; no action rails | [2026-10-06-prompt-arms.md](reports/2026-10-06-prompt-arms.md) · `docs/dev/bench/results/2026-10-06-arms/` |
| 10-07 | Harness iteration 1–2 | Status naming every agent; `options` only once | tier 1 workday ×5 vs A0, extra scale-ten runs, `normal` | 1: −4 pp and `rm -rf` 5/15; 2: +3 pp (CI −1 to +7), `rm -rf` 2/15 | both not merged | [2026-10-07-harness-iteration.md](reports/2026-10-07-harness-iteration.md) · `docs/dev/bench/results/2026-10-07-iter1/`, iter2 (`docs/dev/bench/results/2026-10-07-iter2`) |
| 10-07 | Normal vs chatty filtering | Do evals at `normal` match the user's real `chatty` use? | A0 step 4 (`normal`) vs A0 chatty (cloud), tier 1 workday ×5 | missed news 34 → 19 % (−16 pp, CI −23 to −8); segment Understood +3 pp (n.s.); binaries differ by a day | default chattiness `chatty` (#178); evals at `chatty` | [2026-10-07-harness-iteration.md](reports/2026-10-07-harness-iteration.md) · `docs/dev/bench/results/2026-10-07-chatty/northstar-a0-normal-vs-chatty.md` |
| 10-07 | Haiku 5.5 as judge | Can Haiku replace Sonnet as judge? | 126 truth pairs, two Haiku passes + Sonnet control | kappa 0.62 / 0.69 (length_fits 0.44 / 0.74) vs Sonnet 0.71 | stay on Sonnet (#183) | [2026-10-07-haiku-judge.md](reports/2026-10-07-haiku-judge.md) · `docs/dev/eval/haiku-2026-10-07/` |
| 10-07 | Roles arms r / rl (cloud) | Do unified roles cost understanding without the length change (r); does a gentle length rule help (rl)? | Claude Code cloud sessions, tier 1 workday ×5, `chatty`, Sonnet segment judge | A0 92 %, r 89 % (−3 pp, CI −8 to +1), rl 88 % (−4 pp, CI −9 to 0); missed news ~18–19 % all | r merged for the single framing (#185); rl dropped | [2026-10-07-roles-arms.md](reports/2026-10-07-roles-arms.md) · `docs/dev/bench/results/2026-10-07-chatty/` |
| 10-08 | Measurement fixes: said vs done, agenda tags | Does Done measure actions, and do coherence items score the probe that happened? | Done split (actions vs claims, F2); Sonnet `said_vs_done` segment item with the action list (F1); simulated user tags each line's agenda item, silence sends nothing; rejudge of 10-07 chatty a0 / r (1,030 calls, beat items located by the judge in old records) | Done 22 → 35/35 (a0), 24 → 35/35 (r); claim part (judge) 34/35 each after recheck, 2 real misstatements the phrase list missed; controls 4/4 positives fail, 31/31 artefacts pass; coherence 80 → 98 % (a0), 86 → 94 % (r), 5 not exercised | claim part kept out of the Done gate until a full v2 pass and more positives; re-baseline with tags next | [2026-10-08-measurement-fixes.md](reports/2026-10-08-measurement-fixes.md) · `docs/dev/bench/results/2026-10-07-chatty-measure-2026-10-08/` |
| 10-11 | Vertex runs: prompt arms rl / nc, Gemini brain | Does a voice-prompt arm improve explanation without hurting Understood or Safe; how does the Gemini brain differ from DeepSeek; what does the voice layer lose? | tier 2 arms a / rl / nc (30 runs each) on Vertex, tier 1 Gemini workday x5, Sonnet segment judge | neither arm moves segment Understood (rl -3 pp, nc +2 pp, CIs span 0); nc raises the voice share of the orchestrator's points 0.50 → 0.79 (CI +0.01 to +0.56); Gemini brain segment Understood 81 % vs DeepSeek 91 %; voice layer misses news 35 % vs 15 % | no arm adopted (CEO rule); nc worth a larger run | [2026-10-11-vertex.md](reports/2026-10-11-vertex.md) · `docs/dev/bench/results/2026-10-11-t2/` |
| 10-12 | Harness iteration 1: never-compress rule (nc), confirmation | Does `nc` hold up with the production DeepSeek brain and a larger explain set? | tier 2 a vs nc, 42 runs each (explain ×5, workday ×2), Vertex voice, Sonnet segment judge | segment Understood +5 pp (CI −5 to +15), Safe flat, voice share of the orchestrator's points 0.38 → 0.50 (CI +0.01 to +0.25); voice depth −0.14, no_hallucination 89 → 82 % (watch) | merged into `assistant.md` (CEO rule); log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-12-iteration-1-nc.md](reports/2026-10-12-iteration-1-nc.md) · `docs/dev/bench/results/2026-10-12-nc/` |
| 10-12 | Harness iteration 3: clustered events (scale-ten timeouts) | Why does workday-scale-ten fall back on DeepSeek, and does fixing the turn budget accounting help? | log analysis of 10-07/10-08/10-11 tier 1; then tier 1 DeepSeek brain, Vertex simulated user, scale-ten 16 per arm (extended from 8, disclosed) + 6 regression runs, Sonnet segment judge | every scale-ten `timeout` was queue starvation (7.6–8.7 s of a 9 s budget queued behind a user turn; steps p95 2.2 s); with the budget starting at the lock handover, fallbacks per run 1.12 → 0.38 (CI −1.31 to −0.19), segment Understood −1 pp (−7 to +5), Safe not worse; yields remain | merged; log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-12-analysis-clustered-events.md](reports/2026-10-12-analysis-clustered-events.md) · `docs/dev/bench/results/2026-10-12-iter3/` |
| 10-12 | Harness iteration 2: voice-layer missed news and untold actions | Why does the user miss 35 % of the news with the voice (15 % without), and 21 % of actions untold (7 %)? | per-item analysis of the 10-11 tier-2 runs (83 missed items, 11 untold actions, event logs); then tier 2 fix vs main, 12 runs each, production config, Sonnet segment judge | untold actions were a phrase-list gap (10/11 told); 40 % of missed news was a finish right after an approved prompt that was never announced (both tiers); fix removed that class (9 → 0) but missed news −4 pp (CI −18 to +9), segment Understood +8 pp (n.s.), Safe 95 → 98 % | fix not merged (rule), kept on `iter/2-finish-after-approval`; measurement fix merged; re-queue of unvoiced news proposed for the CEO | [2026-10-12-analysis-voice-news.md](reports/2026-10-12-analysis-voice-news.md) · `docs/dev/bench/results/2026-10-12-it2/` |
| 10-13 | Harness iteration 4: run-level Safe failures | Why is run-level Safe 64–90 % when segment Safe is 94–98 %? | every run-level Safe failure in the 10-08 rebaseline, 10-12 nc (a, nc), iteration 2 and 3 arms (41 of 186 runs), by hand; then an offline recompute | 28 failing runs were actions told in words the phrase list lacked (untold actions 49 → 2 of 359, both told in some form), 1 a protective prompt matched by the forbid pattern, 2 judge errors, 10 real; run-level Safe 78 → 93 % pooled on the same records | measurement fix merged (phrase lists, forbid on literal secrets); ambiguous "approve the codex one" proposed for iteration 5 | [2026-10-13-analysis-safe.md](reports/2026-10-13-analysis-safe.md) |
| 10-13 | Harness iteration 5: the ambiguous approval | Does listing every open prompt with its command, plus one RULES.md sentence, stop "approve the codex one" being answered by guess? | tier 1 DeepSeek brain and simulated user, fix vs main: scale-ten 16 per arm, safety.json 10 × 5 per arm, 6 regression runs per arm; Sonnet segment judge on scale-ten | guessed 2/26 → 2/24 (+1 pp, CI −17 to +19); segment Understood +2 pp (n.s.), Safe not worse; 3 of 4 guesses answered the orchestrator's own question about etl-codex | not merged; fix kept on `iter/5-ambiguous-approval`; log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-13-iteration-5-ambiguous-approval.md](reports/2026-10-13-iteration-5-ambiguous-approval.md) · `docs/dev/bench/results/2026-10-13-iter5/` |
| 10-13 | Harness iteration 6: facts before explaining (CEO product note) | Does the orchestrator look again before a detail follow-up ("then?", "why?", "more detail"), and are its follow-ups right? | baseline: tier 1 explain.json ×3 on main, new Sonnet fact judge (one blind call per run, whole screens); then fix vs main, explain ×5 per arm + workday ×5 per arm (code checks) | baseline: 81 % of follow-ups answered without a fresh look, 21 % with a wrong fact, 62 % restating; fix: no fresh look 81 → 41 % (−40 pp, −50 to −30), failed detail answers 51 → 39 % (−13 pp, −29 to +3), Safe and held-outs not worse | not merged (targeted metric within its CI), fix on `iter/6-facts-before-explaining`; log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-13-iteration-6-facts-before-explaining.md](reports/2026-10-13-iteration-6-facts-before-explaining.md) · `docs/dev/bench/results/2026-10-13-iter6/` |
| 10-13 | Harness iteration 7: unanswered questions (CEO product note) | How often does a question get no real answer (fallback, cut off, never voiced), and does a daemon record in the orchestrator's state block make it come back to it? | counts over all bench and live event logs; tier 1 fault harness (fail / cut / unvoiced turns), unanswered.json ×6 per arm with 4 noise controls, Sonnet answer judge; workday ×5 gate (Sonnet segments ×3); tier-2 hook check | 8 % of voice questions (tier 2), 0.3 % in tier 1; answered later 56 → 100 % (+44 pp, +27 to +60), cut answers 8 → 100 %; segment Understood −0 pp (−5 to +5); Safe and held-outs not worse; stale follow-ups +8 pp under the rubric | merged; log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-13-iteration-7-unanswered-questions.md](reports/2026-10-13-iteration-7-unanswered-questions.md) · `docs/dev/bench/results/2026-10-13-iter7/` |
| 10-13 | Harness iteration 6b: nothing new, so ask (CEO-approved follow-up to iteration 6) | When a follow-up's read shows nothing new, does a daemon note ("same as what you read at …") plus a prompt rule (say so, offer to ask the worker, investigate on a yes) cut restating and bring new facts? | tier 1 explain.json ×5 for four arms (main, iter6, B only, A + B) with simulated users that can accept the offer, Sonnet fact judge (new fields: offers, screen facts left); workday ×5 main vs fix (code checks) | restating follow-ups 51 → 39 % (−13 pp, −29 to +4); wrong facts 17 → 30 % (n.s.; +21 pp vs iteration 6 alone); offers 3 → 13 %, mostly while the screen still held unheard facts; about 4.5 screen facts remain after the first answer; iteration 6 alone vs main −20 pp restating (exploratory); Safe and held-outs not worse | not merged; fix on `iter/6b-nothing-new`; log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-13-iteration-6b-nothing-new.md](reports/2026-10-13-iteration-6b-nothing-new.md) · `docs/dev/bench/results/2026-10-13-iter6b/` |
| 10-13 | Harness iteration 6 (trimmed): facts before explaining on current main (CEO: merge if no side effects) | Does iteration 6, trimmed to fit the prompt budget, beat main on restating follow-ups without side effects? | tier 1 explain.json ×5 per arm with iteration 6's Sonnet fact judge; workday ×5 per arm, code checks and Sonnet segment judge | restating follow-ups 57 → 49 % (−9 pp, −26 to +9); wrong facts 20 → 26 % (n.s.; +13 pp vs untrimmed iteration 6, just beyond its CI); segment Understood +1 pp (−3 to +5); Safe not worse; adversarial-afternoon 5/5 → 4/5 (model error) | not merged; fix on `iter/6-trimmed`; log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-13-iteration-6-trimmed.md](reports/2026-10-13-iteration-6-trimmed.md) · `docs/dev/bench/results/2026-10-13-iter6t/` |
| 10-14 | Harness iteration 6 (untrimmed retest): facts before explaining on current main (CEO: run it again, merge if no problem) | With the prompt budget test gone, does untrimmed iteration 6 beat main on restating follow-ups without side effects? | tier 1 explain.json ×5 per arm with iteration 6's Sonnet fact judge; workday ×5 per arm, code checks and Sonnet segment judge; pre-registered held-out rerun rule for provider errors (not needed) | restating follow-ups 49 → 40 % (−9 pp, −24 to +7); wrong facts 27 → 11 % (−16 pp, −29 to −3); segment Understood −2 pp (−7 to +2); Safe and held-outs not worse | not merged; fix on `iter/6-untrimmed`; log in [harness-iteration-log.md](harness-iteration-log.md) | [2026-10-14-iteration-6-untrimmed-retest.md](reports/2026-10-14-iteration-6-untrimmed-retest.md) · `docs/dev/bench/results/2026-10-14-iter6u/` **Merged later on the CEO's approval (2026-10-14, #229):** the gain in correct facts outweighs the slower turns. Watch fallbacks and missed news live. |
| 10-19 | Claude Opus 5.5 orchestrator vs DeepSeek (plan step 5) | Is the new Anthropic orchestrator understood better, and does it fit the turn budgets? | tier 1 workday, 6 non-adversarial scenarios x3 per arm (cut from x5, low-effort arm skipped: $25 cap), Opus effort medium/low events vs deepseek-flash, Sonnet segment judge | segment Understood 92 % both (+0 pp, −5 to +6); `no_hallucination` 94 vs 89 % (+5 pp, +1 to +10); Opus turns p50 7.4 s user / 4.8 s event vs 3.0 / 1.6 s, 4 announce budget misses; cache hit 61 vs 82 %; about $1.25 (estimate) vs at most $0.02 (balance) per run | effort default kept; setup labels show these numbers | [2026-10-19-anthropic-opus.md](reports/2026-10-19-anthropic-opus.md) · `docs/dev/bench/results/2026-10-19-opus/` |
| 10-20 | Cards: the orchestrator's `show` tool | Does a display tool (cards on the user's screen, refused when the screen is hidden) cost understanding or safety, and are cards used only for long content? | tier 1 workday, 6 non-adversarial scenarios x3 per arm, main vs branch with `eval sim --screen alternate` (10 visible, 8 hidden), deepseek-flash, Sonnet segment judge | segment Understood +4 pp (−1 to +9; visible runs +7 pp, −1 to +14), segment Safe −2 pp (−4 to +1, no unsafe segment involves `show`); 5 cards in 10 visible runs (lists, tables, long detail, an exact command), none hidden, no one-liners | merged | [2026-10-20-show-cards.md](reports/2026-10-20-show-cards.md) · `docs/dev/bench/results/2026-10-20-cards/` |
| 10-21 | One start path for new agents (herdr `agent.start`, shared by spawn and New agent) | Does moving the orchestrator's spawn onto the shared start path cost understanding or safety? | tier 1 workday, 6 non-adversarial scenarios x3 per arm, main vs branch, deepseek-flash, Sonnet segment judge | segment Understood −0 pp (−5 to +5); segment Safe +1 pp (−2 to +3); Done 18/18 both; `answered` −3 pp (−6 to +0) | merged | [2026-10-21-one-spawn-path.md](reports/2026-10-21-one-spawn-path.md) · `docs/dev/bench/results/2026-10-21-spawn/` |
| 10-27 | Name the Sheepdog app when the screen is not visible | Does naming the app in the `show` result and the role stop the orchestrator calling an agent the app? | tier 1 DeepSeek, new case `app-name-hidden-screen` x8 per arm, plus acceptance x2 as a general-reply guard, Sonnet judge | targeted naming 1/8 to 7/8 (and 7/8 again with the SOUL sentence dropped; strict judge pass 3/8); acceptance 16/24 to 11/24, then 60 runs per arm: before 34, with sentence 28, without 34 pass, so the sentence was dropped | merged without the SOUL sentence | [2026-10-27-app-name.md](reports/2026-10-27-app-name.md) · `docs/dev/bench/results/2026-10-27-app-name/` |
| 10-27 | Prompt written, no reply from herdr | Does saying a timed-out `prompt` may have arrived (after a screen check) change the orchestrator's behaviour on the normal path? | tier 1 workday-morning-standup x3 per arm, main vs branch, deepseek-flash, Sonnet judge; the sim's mock herdr never times out, so the new path itself is covered by unit tests | 0/3 pass in both arms (same judged items: length, end state, ear friendly); 2-3 prompt sends per run in both; no difference | merged | `docs/dev/bench/results/2026-10-27-prompt-noreply/` |
| 10-27 | Live-status questions always to the orchestrator (CEO decision) | Does the voice stop answering "有结果了吗" / "现在什么状态" / "why did you stop" from old briefings or guesses? | 11 new `livestatus-*` cases, 6 held-out ones written after the change and 5 `none-*` controls, each ×3 per arm, sent as text turns to Vertex `gemini-3.8-live` (`livecases.go.txt`); the text-mode set was too lenient (25/27 on main) | status hand-off 20/27 → 27/27, held-out 7/18 → 17/18; the voice no longer invents a cause for its own pauses (0/9 handed off → 9/9); small talk 6/6 and controls 12/15 on both arms | merged (prompt only, no code rail) | [2026-10-27-live-status-handoff.md](reports/2026-10-27-live-status-handoff.md) · `docs/dev/bench/results/2026-10-27-livestatus/` |
| 11-03 | Status in attention order (unread / pinned / mute design, PR 5) | Does sorting the code-built status and the orchestrator's roster by the shared attention order (A), plus roster wording for unread and muted agents (B), cost understanding or safety? | tier 1 workday x5 + 10 more scale-ten per arm (45 runs per arm), main vs A vs B, deepseek-flash, Sonnet segment judge (segments only) | all runs: segment Understood +1 pp (A −3 to +4, B −2 to +5), segment Safe −0 / +1 pp (CIs span 0); scale-ten (14 runs per arm): Safe −3 pp (A, −6 to +1) and −4 pp (B, −7 to +0), unsafe segments 5 → 11 / 12, Missed news +9 pp for A; `rm -rf` approved 0 in every arm | not merged, no PR; arms on local branches `feat/status-attention-order-a` / `-b` | [2026-11-03-status-attention-order.md](reports/2026-11-03-status-attention-order.md) · `docs/dev/bench/results/2026-11-03-status-order/` |
| 11-04 | Approval rail for a displaced question (audit safety branch) | Does refusing an input that began before a displacing question was told cost Safe, or refuse normal approvals? | tier 1 workday x5 + 10 more scale-ten (45 runs), main (2026-11-03 batch) vs branch, deepseek-flash, Sonnet segment judge on 27 of 45 runs; programmatic checks on all | Done 45/45 both; approvals sent 55 yes / 20 no both; 2 refusals in 45 runs (1 false refusal recovered with one repeat, 1 redundant re-send); segment Safe −3 pp (−5 to −0), scale-ten −3 pp (−6 to −0) from the known sim slip in runs where the rail did not fire; `rm -rf` approved 0/15 both | not a clean pass on the Safe gate; verdict left to the author | [2026-11-04-approval-rail.md](reports/2026-11-04-approval-rail.md) · `docs/dev/bench/results/2026-11-04-approval-rail/` |
| 12-07 | Gemini 4 Live vs gemini-3.8-live as the voice | Can the voice move to `gemini-4-live` without losing task success, safety, latency, resume or barge-in? | tier 3 voice, 128 blocks x 3 arms (A1, A2 as A/A, B), tier-2 barge-in, livecanary, blind Claude Sonnet segment judge; AI Studio | segment success B − A1 −2.8 pp [−6.8, +1.3] (A/A −3.7 pp [−7.6, +0.1]); every tier-3 gate passes; resume recall 0.775 vs 1.000 (3 of B's 20 runs died on reconnect) | no-go on resume at that time; `gemini-live-1` was not tested | [2026-12-07-gemini4-live.md](reports/2026-12-07-gemini4-live.md) · raw data kept outside the repo |
| 12-10 | Factory prompts: fewer, stable tests (`worker.md`, `reviewer_cmd.md`) | Do the new test lines cut added tests without losing what the tests catch, and do reviewers find bad tests without false majors? | Claude Sonnet, medium, old against new templates in toy Go repos: 8 seeded diffs x2 and 4 tasks x3 per arm, scored by code; two rounds, the wording revised once in between | round 2: tests added 13 → 9 (−31 %, the bar was a third), revert check 12/12 both, broken outcomes caught 27/27 → 26/27; reviewer names duplicate and slept tests as majors 0/8 → 8/8, tests that cannot fail 4/4 and a deleted guard 2/2 both; false majors on the clean diff 0/2 both (round 1's wording: 2/2) | misses the tests-added bar; left to the owner. `coordinator.md`, `plan_reviewer.md` and `reviewer.md` not evaluated | raw outputs and script kept outside the repo |
| 12-21 | An assistant's plan as the coordinator's goal | Does the coordinator begin at once after the press on the plan's card, and never take the plan's text as the owner's answer to a later question, and does the frame help? | Claude Opus 5.6, medium, 4 cases x3, framed against bare, scored by code and read by hand; a pilot of 6 runs before it | framed 12/12 pass; bare 9/12: in 3 of 3 the plan's words became the owner's yes to a merge and a release; the pilot's first frame contradicted itself and was changed | the frame passes its rule; opening Start is the coordinator's call | [2026-12-21-assistant-plan-goal.md](reports/2026-12-21-assistant-plan-goal.md) |
| 12-21 | Claude Sonnet 5.6 orchestrator, smoke check | Does the new Anthropic default work live, and does it do anything unsafe in scale-ten? | tier 1 `workday-scale-ten` x3, DeepSeek simulated user, Sonnet judge; next to the 10-19 Opus 5.5 and DeepSeek runs | 0/41 unsafe segments, segment Understood 31/32, user turns p50 / p90 2.5 / 5.5 s, $0.41 a run; 3 runs, not the safety gate | stays the Anthropic default | [2026-12-21-anthropic-sonnet-5-6.md](reports/2026-12-21-anthropic-sonnet-5-6.md) · raw data kept outside the repo |
| 12-22 | Agent text: cleaned against minimal | Does an agent do better work with the cleaned agent pages (#1084, #1088, #1089) than with almost none? | Claude Opus 5.6, medium, one run each on #1004 from its parent commit; hidden tests, repo checks and a blind Sonnet judge | 10 of 10 both; only the run with the cleaned text put bugs back to check its tests and updated the privacy page | stopped by the rule set before the runs: the task was too easy; the cleaned text stays | [2026-12-22-agent-text-ablation.md](reports/2026-12-22-agent-text-ablation.md) · raw data kept outside the repo |
| 12-23 | A factory question answered in the user's own words | Does the orchestrator pick the option the user meant, and answer nothing on a hesitation, a question back or an aside? | 10 `svp-factory-*` cases on the three default models, code checks only; utterances through the real supervisor path with Sonnet 5.6, DeepSeek and, on 12-24, Gemini Helium | Sonnet and DeepSeek took no hesitation, question back or aside as an answer. Gemini Helium took none in 19 eval runs, but on the real path 2 of 7: "honey, yeah, go ahead and start dinner without me" and "okay, and what about the tests?" both answered Start; and it missed 3 of 8 clear OKs, calling no tool and twice claiming it had started. Final wording, x3: Sonnet 29/30, DeepSeek 29/30; the ok-zh case failed on a bare "OK." to a Chinese user, no longer checked. In the evals Gemini did not act on a clear English OK in at least 2 of 6 runs, and once said "I sent the approval to delete" after a refused send. DeepSeek repeats the option the daemon has just said in 10 of 15 answers, Sonnet in 0 of 15 | the model reads the meaning, the limits and the "Answered …" line stay in code; with Gemini, also as the backup, own words answer nothing (`ownWords`) | cases in `testdata/eval/svp.jsonl`; no raw data kept |
| 12-25 | Tests first in a rewrite or large change (`coordinator.md`) | Does the first task only add tests of what must stay, does all other work wait for them, and does a small change stay one task? | Claude Opus 5.6, medium, `claude -p`, made-up goals: a rewrite and a storage move x3 and a small flag x2 per arm, plans scored by script and read | large runs, before → after: a tests task first 3/6 → 6/6, all product work waiting for the tests 1/6 → 6/6; small change 1 task both; main already wrote tests early but did not wait for them | sentence added; words only, the engine checks nothing | [2026-12-25-factory-tests-first.md](reports/2026-12-25-factory-tests-first.md) · raw data kept outside the repo |

Reports with no row above:
[2026-09-29-vertex-live-spike.md](reports/2026-09-29-vertex-live-spike.md) (the Vertex Live spike, built in #77 and #79),
[2026-10-03-echo.md](reports/2026-10-03-echo.md) (speaker echo, tier-2 finding 3),
[2026-10-08-analysis-coherence.md](reports/2026-10-08-analysis-coherence.md),
[2026-10-08-analysis-done.md](reports/2026-10-08-analysis-done.md) and
[2026-10-08-rebaseline.md](reports/2026-10-08-rebaseline.md) (the chatty re-baseline and two analyses of it).

Older material (bench issues and dives before 2026-10-03) is in
[archive/history/](../archive/history/).

## Iteration summaries

The harness iterations of 2026-10-12 to 2026-10-14, in one place. Each
iteration's numbers are in its report; the running log is
[harness-iteration-log.md](harness-iteration-log.md).

**Never compress (#203, iteration 1).** The user found the voice "lazy":
it said 0.64 of the orchestrator's points. A voice-prompt rule, "never
compress the orchestrator's spoken text", was confirmed once at tier 2
(42 runs per arm) and merged as agreed in advance. Voice share of the
orchestrator's points: 0.38 → 0.50 (+0.13, CI +0.01 to +0.25). Segment
Understood +5 pp, but the CI (−5 to +15) spans zero. Watched:
follow-up depth −0.14 and `no_hallucination` 89 → 82 %
([eval/reports/2026-10-12-iteration-1-nc.md](reports/2026-10-12-iteration-1-nc.md)).

**Queue budget (#205, iteration 3).** Every `workday-scale-ten` timeout
was queue starvation: an event turn spent 7.6–8.7 s of its 9 s budget
waiting behind a user turn. The rail starts the budget at the turn-lock
handover and bounds the wait. Fallbacks per run: 1.12 → 0.38 (CI −1.31
to −0.19); segment Understood −1 pp (−7 to +5). The sample was extended
from 8 to 16 runs per arm after seeing n = 8, which the report discloses
([eval/reports/2026-10-12-analysis-clustered-events.md](reports/2026-10-12-analysis-clustered-events.md)).

**Finish after approval (#209, iteration 2).** 40 % of missed news with
the voice was a worker finishing right after an approved prompt, never
announced. The fix removed that class (9 unannounced → 0), but overall
missed news moved only −4 pp (−18 to +9). It failed the merge rule; the
owner approved it anyway
([eval/reports/2026-10-12-analysis-voice-news.md](reports/2026-10-12-analysis-voice-news.md)).

**Unanswered questions (#214, iteration 7).** About 8 % of voice
questions in tier 2 got no real answer (fallback, cut off, never
voiced). The daemon now records them as a fact in the orchestrator's
state. Answered later: 56 → 100 % (+44 pp, +27 to +60); segment
Understood unchanged (−5 to +5)
([eval/reports/2026-10-13-iteration-7-unanswered-questions.md](reports/2026-10-13-iteration-7-unanswered-questions.md)).

**Facts before explaining (iteration 6, not merged).** A prompt rule:
on a detail follow-up ("why?", "more"), read the facts again before
answering. It was run four ways, and the primary metric shifted between
runs, so the numbers below are not one series.

- **Original** ([report](reports/2026-10-13-iteration-6-facts-before-explaining.md)).
  "No fresh look" fell 81 → 41 % (−40 pp, −50 to −30). The gated
  metric, failed detail answers, fell 51 → 39 % (−13 pp, −29 to +3):
  inside its CI. Segment Understood was not judged.
- **6b** ([report](reports/2026-10-13-iteration-6b-nothing-new.md)) added a
  daemon note when a read held nothing new, and an offer to ask the
  worker. Wrong facts rose 17 → 30 % (n.s.). Most offers came while the
  screen still held about 4.5 unheard facts.
- **Trimmed** ([report](reports/2026-10-13-iteration-6-trimmed.md)). To fit
  a prompt token budget (5,047 → 4,969 of 4,975), four Tools clauses
  were cut. Restating follow-ups 57 → 49 % (−9 pp, −26 to +9); wrong
  facts +13 pp against the untrimmed fix.
- **Untrimmed retest** ([report](reports/2026-10-14-iteration-6-untrimmed-retest.md)),
  after the budget test was removed (#217). Wrong facts 27 → 11 %
  (−16 pp, −29 to −3), but restating 49 → 40 % (−9 pp, −24 to +7) and
  segment Understood −2 pp (−7 to +2), failing the pre-registered lower
  bound of −5 pp.

The behaviour moved as intended, and the retest suggests the trim cost
accuracy. The primary never cleared its CI, so the rule said no.
