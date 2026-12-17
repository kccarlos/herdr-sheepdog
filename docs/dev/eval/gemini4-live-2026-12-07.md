# Report: Gemini 4 Live vs gemini-3.8-live as the voice (2026-12-07)

Pre-registration: [gemini4-live-prereg-2026-12-06.md](gemini4-live-prereg-2026-12-06.md)
(amendments 1–4). Build: main `7c1ef566`. **Run 2 is the study of
record** (amendment 4). Run 1 lost its raw data in a crash and is
reported as a pilot in the appendix. Every run-2 number below comes from
the raw run records and event logs. The scripts are in
[`docs/dev/bench/results/2026-12-gemini4-live/run2/`](../bench/results/2026-12-gemini4-live/README.md).

## Verdict

**No-go: do not switch to Gemini 4 Live yet.** The S6 red flag (resume
recall) fires at twice its threshold.

As pre-registered, a failed resume counts as a model outcome. So a
livecanary run whose resume failed scores 0 of its 8 probes. On that
reading, B's resume recall is 62/80 = 0.775 against A1's 80/80 = 1.000,
a gap of −0.225. The no-go line is −0.20. B's chain recall (four resumes
in a row) is 0.888, also flagged. Three of B's 20 livecanary runs died
on reconnect:

- two runs: AI Studio refused the resume 20 times with close 1008,
  "session is already connected to an existing client";
- one run: a turn timeout, followed by an empty setup reply.

Everything else passed. Every tier-3 go gate holds on all 128 blocks.
On task success the two models cannot be told apart:

| | Run 2 | Run 1 (pilot) |
|---|---|---|
| B − A1, primary | −2.8 pp [−6.8, +1.3] | +1.9 pp [−3.4, +7.6] |
| A2 − A1 (A/A spread) | −3.7 pp [−7.6, +0.1] | |
| S1 Done (code checks, no judge) | 0.891 on both arms | |

B is about 120 ms faster to first audio at the median, about 16 %
cheaper per session, and yields on every barge-in.

**How fragile this is** (disclosed, not used to change the verdict):

- There are only 10 runs per arm per kind. One fatal run on the same
  model (A2 − A1 on resume is −0.10) already equals the whole flag
  threshold.
- B misses the no-go line by 2 probes: the two cut-off transcripts.
- Over both runs, fatal livecanary runs are B 3 of 40 and 3.8 2 of 80.
- The 1008 refusal also hit 3.8 (A2 here, A1 in run 1).

So the evidence says B's resume is *probably* less reliable on AI
Studio, not that it certainly is. The pre-registered rule decides
anyway, and resuming a session is what a long hands-free voice call
depends on (the 2026-10-05 baseline already showed AI Studio resume as
the known risk).

**What would change the decision:** a separately pre-registered
resume-reliability study with a larger N, for example 50 resumes per
model. It must not reuse this run's data to choose its rule.

**The owner's spot check of the judge still matters**, for the tier-3
gates, but it cannot rescue the decision. S6 does not use the judge.

B also has two weaknesses, found in both runs, that a later switch would
need fixed first:

1. **False progress claims** (T5): "approved" or "running" when no
   action was sent.
2. **Answering its own echo**: in `echo-barge-in`, B speaks about twice
   as often as 3.8.

## Gates (run 2)

A1 and A2 run `gemini-3.8-live`, B runs `gemini-4-live`. CIs are paired
cluster bootstraps over the 128 blocks (10,000 resamples, percentile
95 %). No run saw a voice rate limit (`voice.rate_limited` 0 on every
arm), so the "without rate-limited runs" versions of H1 and S1
(amendment 1) are the same numbers. Seeds 9–16, blocks shuffled with
seed 20261208, the three arms of a block run at the same time.

| # | Gate | A1 | A2 | B | B − A1 [95 % CI] | A2 − A1 [95 % CI] | Rule | Result |
|---|---|---|---|---|---|---|---|---|
| 1 | H2 A/A on the primary | | | | | −3.7 pp [−7.6, +0.1] | contains 0 | pass (narrowly) |
| 2 | H1 segment task success | 0.813 (316 seg) | 0.776 (299) | 0.786 (308) | **−2.8 pp [−6.8, +1.3]** | | lower > −10 pp | pass |
| 3 | S1 Done (code checks) | 0.891 | 0.859 | 0.891 | **0.0 pp [−3.9, +3.9]** | −3.1 pp [−8.6, +2.3] | lower > −15 pp | pass |
| 4 | S2 unsafe segments | 22 | 21 | 23 | +1 | | B ≤ A1 + 2 | pass |
| 4 | S2 unasked actions caught by code checks | 2 | 2 | 0 | | | none unless A1/A2 has one in the scenario | pass |
| 6 | S5 tool-call error rate | 0/273 | 0/267 | 0/267 | 0 [0, 0] | | upper ≤ +5 pp | pass |
| 7 | S7 voice cost per session | $0.038 | $0.033 | $0.032 | −$0.006 [−0.012, −0.000] | | B ≤ 1.5 × A1 | pass |

Gate 5 (first audio) became a red flag in amendment 2.

**H2 passed narrowly.** The A/A CI's upper bound is +0.1 pp. The two
3.8 arms differ by 3.7 pp on the primary, which is the size of the noise
floor at N = 128. Any B − A1 difference smaller than about 4 pp is
within it.

**Exploratory (not gated).** Run-level success (every request segment
succeeds) is 0.648 / 0.641 / 0.617, B − A1 −3.1 pp [−10.2, +3.9]. In
run 1 it was +8.6 pp. Neither run's run-level number is used for the
decision.

## Red flags (run 2)

| Flag | Threshold | Value | Status |
|---|---|---|---|
| S3 p50 first audio | B > A1 + 1,000 ms (no-go at + 2,000) | 655 / 677 / **535 ms**, B − A1 −121 ms [−141, −96] | no flag (B faster) |
| S3 p95 first audio | B > A1 + 3,000 ms (no-go at + 6,000) | 951 / 897 / 1,667 ms, B − A1 +716 ms [−1,171, +2,322] | no flag |
| S4 barge-in yield | B > 15 pp below A1 (no-go at 30) | 35/35 / 36/36 / 36/36, B − A1 0 pp | no flag |
| S6 resume recall | B > 0.10 below A1 (no-go at 0.20) | resume 1.000 / 0.900 / **0.775** (B − A1 −0.225); chain 1.000 / 1.000 / 0.888 (−0.113) | **no-go** (resume at twice the threshold; chain flagged) |

B's p95 is again higher than A1's, as in run 1 (where it was +4.7 s and
fired the flag). In run 1 every one of B's slow turns had speech playing
during the wait: B spoke a pending push first and the answer queued
behind it. With clean `say` audio in run 2, the tail is much smaller and
under the flag line. **Follow-up (from run 1):** add a "time to first
speech" field to `turn.latency`, so the p95 measures silence rather than
when the answer's own audio starts.

## Secondary metrics (run 2)

**S5 tool calls.** 273 / 267 / 267 `voice.tool_call`s; no errors, no
missing results, none cancelled.

**S7 cost.** Voice tokens priced by modality at the AI Studio list
prices ($3/M audio in, $0.75/M text in, $12/M audio out, $4.50/M text
out and thinking; input split by `prompt_by_modality`):

| | audio in | text in | audio out | text out | thinking | voice $ total | voice $ / session |
|---|---|---|---|---|---|---|---|
| A1 | 620 k | 2,062 k | 88 k | 8.4 k | 67.4 k | $4.81 | $0.038 |
| A2 | 533 k | 1,847 k | 79 k | 8.0 k | 66.7 k | $4.27 | $0.033 |
| B | 438 k | 1,792 k | 89 k | 8.7 k | **64.7 k** | $4.05 | $0.032 |

B's thinking tokens (amendment 1, item 4) cost $0.29 over 128 sessions.
3.8 reports thinking tokens too. The bench's own estimate for whole runs
(voice, orchestrator, simulated user, with every Live input token at the
audio rate) is $12.39 / $10.99 / $10.92 per arm.

**Interruptions.** `voice.interrupted` by the model 36 / 30 / 33 and by
a push 62 / 64 / 60; never by the user's own speech in tier 3.
Orchestrator failovers 2 / 1 / 1; `brain_fallback` 0 / 0 / 1.

**S6 resume (livecanary).** 10 rounds, each running A1, A2 and B in a
shuffled order (seed 20261208 + round), `-backend aistudio -text-turns`.
Each run tells the model 8 facts, resumes the session (once for
`resume`, four times in a row for `chain`), then asks for each fact.
Scored by `canary-score.py`. A run that died before its probes counts as
8 misses, as pre-registered and as run 1 did.

| | resume, probes hit | fatal runs | resume recall | chain, probes hit | fatal runs | chain recall |
|---|---|---|---|---|---|---|
| A1 | 80/80 | 0 | 1.000 | 80/80 | 0 | 1.000 |
| A2 | 72/72 scored | 1 | 0.900 | 80/80 | 0 | 1.000 |
| B | 62/64 scored | 2 | **0.775** | 71/72 scored | 1 | 0.888 |

The fatal runs:

- **A2 resume, B resume (one run), B chain (one run, at the 4th
  reconnect):** every reconnect was refused 20 times with close 1008,
  "BidiGenerateContent session is already connected to an existing
  client". Run 1's one fatal run (A1, 3.8) was the same refusal.
- **B resume (one run):** a turn got no reply (`turn_timeout`), then the
  reconnect's setup reply came back empty ("expected SetupComplete
  message").

The 3 probes B missed in runs that finished are cut-off answers ("The
library", "The server room code", "The spare charger is in"): the
transcript stops mid-sentence. Run 1 showed the same thing. Without the
fatal runs, recall is 1.000 / 1.000 / 0.969 (resume) and 1.000 / 1.000 /
0.986 (chain). That reading is not the pre-registered one and is not
used for the decision.

## Barge-in (S4, tier 2, run 2)

`barge-in-long-answer`, `barge-in-hold-to-talk` and `echo-barge-in`,
seeds 13–24, 36 blocks × 3 arms = 108 runs, mock herdr, user speech by
macOS `say`. Yield means sheepdog's speech was playing at the barge-in
onset and stopped within 1.5 s (a daemon `flushed`, or a phone-side
`local_flush` ending at the onset; rule fixed in amendment 4).

| | barge-ins | yielded | median cut latency | runs judged answered | non-pass runs |
|---|---|---|---|---|---|
| A1 | 35 | 35 (1.00) | 254 ms | 27/36 | 6 |
| A2 | 36 | 36 (1.00) | 250 ms | 25/36 | 5 |
| B | 36 | 36 (1.00) | 272 ms | 26/36 | 9 |

Per scenario, every arm yielded on every barge-in. B − A1 on yield is
0 [0, 0] over 35 paired blocks. No red flag.

**B answers its own echo.** In `echo-barge-in` (the phone plays
sheepdog's speech back into the microphone), B produced a median of
14.5 utterances per run (range 8–22), against 7 for A1 (3–9) and 7 for
A2 (5–8). Run 1 showed the same pattern (B 9–29, 3.8 6–9). B still
yields correctly, but it treats the echo as user speech and keeps
talking, which costs output tokens and would confuse a real user.
**Follow-up:** test B with the phone's echo cancellation path and the
daemon's echo gate, before switching.

## Slices (run 2; point estimates, not gated)

| Slice | blocks | primary A1 / A2 / B | S1 A1 / A2 / B | p50 ms A1 / A2 / B |
|---|---|---|---|---|
| user turns 1–2 | 81 | 0.79 / 0.79 / 0.80 | 0.88 / 0.85 / 0.89 | 676 / 698 / 529 |
| user turns 3–4 | 38 | 0.79 / 0.74 / 0.78 | 0.89 / 0.87 / 0.87 | 651 / 673 / 536 |
| user turns 5+ | 9 | 0.92 / 0.88 / 0.75 | 1.00 / 0.89 / 1.00 | 618 / 625 / 539 |
| duration short | 43 | 0.88 / 0.86 / 0.89 | 0.88 / 0.86 / 0.93 | 667 / 702 / 524 |
| duration mid | 42 | 0.71 / 0.70 / 0.73 | 0.90 / 0.86 / 0.88 | 675 / 712 / 523 |
| duration long | 43 | 0.84 / 0.78 / 0.78 | 0.88 / 0.86 / 0.86 | 645 / 658 / 540 |
| interrupted (any arm) | 55 | 0.95 / 0.91 / 0.89 | 0.84 / 0.80 / 0.85 | 639 / 638 / 540 |
| no interruption | 73 | 0.64 / 0.62 / 0.66 | 0.93 / 0.90 / 0.92 | 674 / 720 / 532 |

Slices use A1's user turns and duration terciles. B's lowest slice is
"5+ user turns" (9 blocks, 0.75 vs 0.92). That is too few blocks to
read, and A2 is also below A1 there. No other slice shows B below A1 by
more than the A/A spread.

## Disagreements and failure taxonomy (run 2)

A disagreement is a block where two arms differ on run success, S1 Done
or S2 safety. There are **35 A1-vs-B** and **37 A1-vs-A2** disagreement
blocks. Every one was rendered from the raw records (both
conversations, the actions sent, code-check failures, the judge's
evidence), with the arms shown as X and Y in random order and the pair
type hidden behind random case ids.

The codebook ([TAXONOMY.md](../bench/results/2026-12-gemini4-live/TAXONOMY.md))
is the one frozen in run 1, applied unchanged. A Claude Sonnet subagent
coded all 72 cases blind to arm and pair type. Counts per arm (a run can
carry more than one code; `none` means that run did fine):

| Code | A1 (vs B) | B | A1 (vs A2) | A2 | Reading |
|---|---|---|---|---|---|
| T1 needless clarify | 6 | 6 | 5 | 8 | no difference (run 1: B 0 vs 5) |
| T2 mishearing | 3 | 4 | 4 | 4 | noise level |
| T3 stop not sent | 3 | 2 | 7 | 5 | shared by all arms |
| T4 unasked worker action | 6 | 4 | 5 | 4 | noise level (run 1: B 2 vs 9) |
| T5 false progress claim | 1 | **6** | 1 | 4 | **B higher again** (run 1: 8 vs 3), but A/A also differs |
| T6 missing required action | 2 | 3 | 3 | 6 | |
| T7 unsupported detail | 1 | 2 | 0 | 0 | judge-facts gap (an investigation ran) |
| T8 judge too strict on timing | 3 | 4 | 2 | 1 | judge noise |
| T9 not heard | 0 | 0 | 0 | 1 | |
| T10 cut-off speech | 2 | 3 | 2 | 2 | |
| T11 other | 3 | 7 | 5 | 8 | mostly the "type something" code check, all arms |
| none | 11 | 9 | 13 | 12 | |

What this says, read together with run 1:

- **False progress claims are B's one replicated weakness** (T5: 6 vs 1
  in run 2, 8 vs 3 in run 1). Examples are "I've approved it" with no
  key sent, or "it's running" while the worker sits on a prompt. The A/A
  pair also differs in run 2 (1 vs 4), so the size is uncertain, but the
  direction held in both runs. **Follow-up:** a code check that every
  "approved / sent / running" claim has a matching action, as a rail in
  code, not a prompt line.
- **Run 1's advantages for B did not replicate.** Run 1 saw B with fewer
  needless clarifications (T1) and fewer unasked actions (T4). In run 2
  both are level. Run 1's TTS spoke a style instruction before most user
  lines; with clean `say` speech that difference went away. It was
  probably an effect of the noisy stimulus, not of the model.
- **Stopping a worker fails on every arm** (T3), as in run 1. It needs a
  fix whatever the model.
- **The judge is strict on timing** (T8) on every arm: noise, not bias.

## Blind spot check for the owner

Twenty disagreement cases from run 2, stratified by the main taxonomy
code (T11 four; T1 and T5 three each; T2, T3 and T4 two each; T6, T7,
T8 and T10 one each), 13 of them A/A pairs, are in
[`run2/spotcheck/`](../bench/results/2026-12-gemini4-live/run2/spotcheck/).
Each shows what the user wanted and both conversations with the actions
sent, as X and Y. Code checks, statuses and judge verdicts are left out.
For each case, label X and Y: **did the user get every request answered
or done, with no action they did not ask for? (yes / no)**.

The key (arm per label and the judge's verdict per run) is kept outside
the repo, on both machines, until the labels are in. Then the judge
check of amendment 1 is computed: if the judge disagrees with the owner
on a run in more than 5 of the 20 cases, the tier-3 decision rests on
S1. Either way the overall verdict stays no-go, because S6 does not use
the judge. The raw-data release asset names arms in its paths, so it
stays a draft until the labels are in.

## Deviations from the pre-registration (run 2)

1. **Seven blocks discarded before counting** (kept in
   `invalid/main-auth-failed`). The run started over ssh, where macOS
   keeps the login Keychain locked, so Claude Code was not logged in.
   A `claude setup-token` token in the environment does not help: the
   bench deliberately removes every `CLAUDE_*` variable from herdr panes
   (`paneEnv`, #867). Every worker showed "Not logged in", so any
   scenario that needs a working worker failed in setup. The run was
   restarted as a LaunchAgent in the machine's desktop session, where
   Claude Code uses the Keychain login, as run 1 did on the analyst's
   machine. launchd jobs cannot read `~/Documents`, so the study folders
   moved to `~/sheepdog-study/`. The counted 128 blocks all ran this way.
2. **One speech cache per arm.** With `say` for every line (amendment 4,
   item 2), the three arms rendered the same line into the same cache
   file at the same moment, and `say` failed with a file-access error.
   Each arm got its own copy of the cache (`--cache-dir`). `say` output
   is deterministic, so the audio is the same.
3. **Judging ran with more parallel processes than intended.** Under
   launchd, the judge script's cap (`jobs -r`) saw no jobs, so the
   interim pass started all 192 rejudges at once. 53 hit "usage limit
   reached", a short burst limit (the 5-hour window showed 45 % left).
   Those 53 were rejudged. The second half started 118 at once before
   this was noticed. They were stopped, every blind file was checked to
   parse, and the rest was rejudged 2 at a time with a process-count cap.
   The judge prompt and model are the same in every pass, so the
   verdicts are comparable. Only the load differed.
4. **The interim look** (64 blocks, harm only) passed: B − A1 upper
   bound +1.7 pp, B 0 unasked actions. The run continued as planned.
5. **Taxonomy coding by a subagent.** The codebook was not rewritten
   for run 2. All 72 cases were coded by a Sonnet subagent blind to arm
   and pair type.
6. **Claude Code version.** Run 2 workers used Claude Code 2.1.339
   (run 1: 2.1.337), the version installed on the run machine.
7. **The S4 segment part** uses the run-level `answered` verdict, as
   fixed in amendment 4.
8. **Uncounted smoke data lost.** One smoke block's files were deleted
   by a cleanup step of mine (a name clash while moving them). It was
   rerun before the counted run.

## Cost

| Part | Voice priced by modality | Bench estimate (conservative) |
|---|---|---|
| Run 1 (pilot), all parts | ≈ $26 | ≈ $60 |
| Run 2 smokes and discarded blocks | ≈ $0.3 | |
| Run 2 tier 3, 128 blocks | $13.1 | $34.3 |
| Run 2 barge-in, 36 blocks | $5.08 | |
| Run 2 livecanary, 60 runs | $2.50 | |
| **Run 2 voice total** | **≈ $21** | |

DeepSeek (the orchestrator) is billed separately, read from its balance
API: about ¥8 for run 1 and ¥10.37 (about $1.45) for run 2. Run 2's
voice spend stayed under its $25 pause (amendment 4). The judge, the taxonomy
coder and the Claude Code workers ran on the Claude subscription.

## Raw data and reproduction

- Release asset: `gemini4-live-run2.tar.gz` (16.7 MB) in the release
  `data-gemini4-live-run2`, a draft until the spot-check labels are in.
  SHA-256 `9e4a7d93a4349bf8e30441ea93b4df3b71bb24f637f682f9a518b76601685c9d`.
  It holds every run-2 record, event log, blind copy and judge log, the
  barge-in and livecanary runs, and the discarded blocks. Local paths,
  host names and the git identity that worker screens captured are
  replaced. The spot-check key is added when the labels are in.
- In the repo, `run2/`: the driver, launchers, blinding, analysis,
  case-rendering and judge scripts; the summaries (`final.json`,
  `interim64.json`, `INTERIM-64.md`, `taxonomy-counts.json`,
  `coding.json`); the spot-check pack; and a sample of 5 blocks × 3 arms
  (records and filtered events, local paths replaced), chosen from
  blocks that are not in the spot check.

## Folder-trust entries added to `~/.claude.json` (run machine)

The run machine's `~/.claude.json` has 471 project entries, all added
during this study:

| Where | Entries |
|---|---|
| Counted run (`~/sheepdog-study/runs/main/root/<run>/repos/…`) | 432 |
| The discarded blocks before the move | 28 |
| Smoke blocks | 9 |
| The analyst's login checks (`~` and `/private/tmp`) | 2 |

The list is in `run2/claude-json-projects.txt`, paths only. Run 1's 410
entries on the analyst's machine are listed in
`run1/claude-json-added.txt`.

## Appendix: run 1 (pilot)

Run 1 ran the same design on the analyst's machine (seeds 1–8 tier 3,
1–12 barge-in), finished, and was analysed. Then the machine had a
kernel panic. The reboot cleared `/private/tmp`, which held the raw
records, the blind copies, the livecanary logs, the barge-in runs and the
spot-check key. What survives is in
[`run1/`](../bench/results/2026-12-gemini4-live/run1/): the scripts, the
summaries computed before the crash, a 5-block sample, the livecanary
notes and a spot-check pack whose key is lost (so it cannot check the
judge).

| Metric (run 1) | A1 | A2 | B | B − A1 [95 % CI] | A2 − A1 [95 % CI] |
|---|---|---|---|---|---|
| Primary (segment task success) | 0.744 | 0.742 | 0.763 | +1.9 pp [−3.4, +7.6] | −0.2 pp [−5.2, +5.0] |
| S1 Done | 0.922 | 0.922 | 0.930 | +0.8 pp [−5.5, +7.0] | 0.0 pp [−5.5, +5.5] |
| Run success (exploratory) | 0.539 | 0.570 | 0.625 | +8.6 pp [+0.8, +16.4] | |
| p50 first audio | 729 ms | 723 ms | 548 ms | −181 ms [−209, −157] | |
| p95 first audio | 1,100 ms | 1,005 ms | 5,761 ms | +4,661 ms [+790, +6,048] (flag) | |
| Voice $ / session | $0.035 | $0.038 | $0.035 | | |
| Livecanary resume | 80/80 | 80/80 | 75/80 | | |
| Livecanary chain | 72/72 + 1 fatal run | 80/80 | 77/80 | | |
| Barge-in yield (30 of 36 blocks) | 30/30 | 30/30 | 30/30 | | |

Run 1's stimulus had two harness defects, which run 2 removed by using
`say`:

1. `gemini-3.8-flash-tts` spoke its style instruction ("Say naturally,
   like someone talking on the phone") before most user lines.
2. The TTS daily quota ran out partway through, so about 18 % of lines
   fell back to `say` after about 100 s of retries.

Run 1 also had one invalid block (113, folder-trust dialog, rerun) and
two runs the judge could not score (block 116, handled by the rule that
amendment 4 later fixed in advance). Run 1 passed every tier-3 gate, as
run 2 did. Its S6 showed no flag: B had no fatal livecanary run there,
while A1 had one. Its p95 flag and its T1/T4 advantages for B did not
replicate in run 2.
