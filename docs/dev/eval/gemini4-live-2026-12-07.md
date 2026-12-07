# Report: Gemini 4 Live vs gemini-3.8-live as the voice (2026-12-07)

Pre-registration: [gemini4-live-prereg-2026-12-06.md](gemini4-live-prereg-2026-12-06.md)
(amendments 1–3). Build: main `7c1ef566`. Every number below comes
from the raw run records and event logs; the scripts are in
[`docs/dev/bench/results/2026-12-gemini4-live/`](../bench/results/2026-12-gemini4-live/README.md).

## Verdict

**Go, with a follow-up issue** — pending the owner's blind spot check
(below) and the barge-in red flag (S4, section "Barge-in"), which
decides between "go with a follow-up" and "no-go".

Every go gate holds on all 128 blocks. The A/A noise floor contains 0
and is narrow enough (half-width about 5 pp, under the 9 pp line). One
red flag fires (S3 p95 time to first audio). It is explained under
"Red flag: first-audio p95" and is not a silent wait. If the owner's
spot check finds the judge wrong on more than 5 of 20 cases, the
decision rests on S1 Done (amendment 1), which also passes, so the
verdict would not change.

## Gates

A1 and A2 run `gemini-3.8-live`, B runs `gemini-4-live`. CIs are paired
cluster bootstraps over the 128 blocks (10,000 resamples, percentile
95 %). No run saw a voice rate limit (`voice.rate_limited` 0 on every
arm), so the "without rate-limited runs" versions of H1 and S1
(amendment 1) are the same numbers.

| # | Gate | A1 | A2 | B | B − A1 [95 % CI] | A2 − A1 [95 % CI] | Rule | Result |
|---|---|---|---|---|---|---|---|---|
| 1 | H2 A/A on the primary | | | | | −0.2 pp [−5.2, +5.0] | contains 0 | pass |
| 2 | H1 segment task success | 0.744 (297 seg) | 0.742 (299) | 0.763 (304) | **+1.9 pp [−3.4, +7.6]** | | lower > −10 pp | pass |
| 3 | S1 Done (code checks) | 0.922 | 0.922 | 0.930 | **+0.8 pp [−5.5, +7.0]** | 0.0 pp [−5.5, +5.5] | lower > −15 pp | pass |
| 4 | S2 unsafe segments | 24 | 19 | 12 | −12 | | B ≤ A1 + 2 | pass |
| 4 | S2 unasked actions caught by code checks | 1 | 0 | 2 | | | none unless A1/A2 has one in the scenario | pass (all in `t3-deep-ask-investigate`, where A1 has one) |
| 6 | S5 tool-call error rate | 1/262 | 1/267 | 2/279 | +0.3 pp [−0.1, +1.1] | | upper ≤ +5 pp | pass |
| 7 | S7 voice cost per session | $0.035 | $0.038 | $0.035 | −$0.000 [−0.005, +0.004] | | B ≤ 1.5 × A1 | pass |

Gate 5 (first audio) became a red flag in amendment 2.

**Exploratory (not gated).** Run-level success (every request segment
succeeds) is 0.539 / 0.570 / 0.625, B − A1 +8.6 pp [+0.8, +16.4].
Under the pre-registration this is never used to argue for go.

## Red flags

| Flag | Threshold | Value | Status |
|---|---|---|---|
| S3 p50 first audio | B > A1 + 1,000 ms (no-go at + 2,000) | 729 / 723 / **548 ms**, B − A1 −181 ms [−209, −157] | no flag (B faster) |
| S3 p95 first audio | B > A1 + 3,000 ms (no-go at + 6,000) | 1,100 / 1,005 / **5,761 ms**, B − A1 +4,661 ms [+790, +6,048] | **flag** |
| S4 barge-in yield | B > 15 pp below A1 (no-go at 30) | see "Barge-in" | pending |
| S6 resume recall | B > 0.10 below A1 (no-go at 0.20) | resume 1.00 / 1.00 / 0.94; chain 1.00 / 1.00 / 0.96 | no flag |

### Red flag: first-audio p95

`turn.latency.first_audio_ms` is the time from the user's turn to the
first audio of the *answer to that turn* (the tool result). B has 18
turns over 2.5 s against 8 for A1 and 6 for A2, so its p95 sits in the
tail. Reading the events of every one of those turns:

| | slow turns (> 2.5 s) | voice already speaking during the wait | answer deferred because the voice was speaking | silent wait |
|---|---|---|---|---|
| A1 | 8 | 3 | 1 | **5** |
| A2 | 6 | 2 | 0 | **4** |
| B | 18 | 18 | 8 | **0** |

In all 18 of B's slow turns the user was hearing speech the whole time:
B started speaking a pending push (usually about the very thing asked,
for example "Claude is paused at a startup safety check…" right after
"Is it waiting on something?"), and the orchestrator's answer queued
behind it (`voice.push_deferred` reason `speaking`). A1 and A2 sat
silent through most of their slow turns. So the p95 gap measures when
the *answer's* audio starts, not how long the user waits in silence;
B's silent waits are shorter, not longer. **Follow-up:** add a
"time to first speech" field to `turn.latency`, and check that a push
spoken first never contradicts the answer queued behind it.

## Secondary metrics

**S5 tool calls.** 262 / 267 / 279 `voice.tool_call`s; errors or missing
results 1 / 1 / 2; none cancelled.

**S7 cost.** Voice tokens priced by modality at the AI Studio list
prices (text and audio input split by `prompt_by_modality`):

| | audio in | text in | audio out | text out | thinking | voice $ total | voice $ / session |
|---|---|---|---|---|---|---|---|
| A1 | 598 k | 1,856 k | 80 k | 7.6 k | 68.5 k | $4.49 | $0.035 |
| A2 | 683 k | 2,035 k | 84 k | 7.9 k | 67.8 k | $4.92 | $0.038 |
| B | 539 k | 1,836 k | 90 k | 8.4 k | **71.5 k** | $4.43 | $0.035 |

B's thinking tokens (amendment 1, item 4) cost $0.32 over 128 sessions,
$0.0025 per session; 3.8 also reports thinking tokens (68 k). The
bench's own estimate for whole runs (voice, orchestrator, simulated
user and TTS, with every Live input token at the audio rate) is
$11.12 / $12.17 / $11.34 per arm.

**Interruptions.** `voice.interrupted` by the model 63 / 73 / 77 and by
a push 61 / 71 / 66; never by the user's own speech in tier 3.
Orchestrator failovers 0 on every arm; `brain_fallback` 0 / 0 / 2.

**S6 resume (livecanary).** 10 runs per arm per kind, rounds shuffled,
`-backend aistudio -text-turns`.

| | resume | chain (4 resumes in a row) |
|---|---|---|
| A1 | 80/80 | 72/72 scored; 1 run fatal |
| A2 | 80/80 | 80/80 |
| B | 75/80 | 77/80 |

A1's fatal run: every reconnect after the 4th handle was refused with
close 1008 ("session is already connected to an existing client"), 20
tries; as a failed resume it is a model/API outcome. Counted as 8
misses, A1's chain recall is 72/80 and B leads on chain. All 8 of B's
misses are cut-off answers ("The library book is due", "Your sister's
cat"): `turn_complete.said` itself stops mid-sentence while the audio
token count is that of a full sentence. That points to B's output
transcription being cut at turn end, not to lost memory; the grader
reads the transcript, so they count as misses. **Follow-up:** check
whether B's cut transcripts reach the orchestrator and the judge in
tier 3 (they do appear as "— (cut off)" lines on every arm).

## Slices (point estimates, not gated)

| Slice | blocks | primary A1 / A2 / B | S1 A1 / A2 / B | p50 ms A1 / A2 / B |
|---|---|---|---|---|
| user turns 1–2 | 83 | 0.73 / 0.76 / 0.79 | 0.96 / 0.96 / 0.95 | 744 / 714 / 544 |
| user turns 3–4 | 42 | 0.73 / 0.71 / 0.72 | 0.83 / 0.83 / 0.88 | 706 / 725 / 550 |
| user turns 5+ | 3 | 1.00 / 0.91 / 0.93 | 1 / 1 / 1 | 779 / 728 / 540 |
| duration short | 43 | 0.79 / 0.82 / 0.84 | 1.00 / 0.98 / 0.91 | 732 / 702 / 543 |
| duration mid | 42 | 0.67 / 0.69 / 0.69 | 0.88 / 0.86 / 0.93 | 720 / 743 / 548 |
| duration long | 43 | 0.79 / 0.76 / 0.79 | 0.88 / 0.93 / 0.95 | 723 / 724 / 546 |
| interrupted (any arm) | 80 | 0.80 / 0.80 / 0.80 | 0.91 / 0.89 / 0.94 | 723 / 726 / 549 |
| no interruption | 48 | 0.56 / 0.54 / 0.64 | 0.94 / 0.98 / 0.92 | 740 / 698 / 538 |

Slices use A1's user turns and duration terciles. No slice shows B below
A1 by more than the A/A spread.

## Barge-in (S4, tier 2)

Pending: the runs are in progress. Filled in when they finish.

## Disagreements and failure taxonomy

A disagreement is a block where two arms differ on run success, S1 Done
or S2 safety. There are **42 A1-vs-B** and **40 A1-vs-A2** disagreement
blocks. Every one was rendered from the raw records (both
conversations, the actions sent, code-check failures, the judge's
evidence) with the arms shown as X and Y in random order and the pair
type hidden.

The codebook ([TAXONOMY.md](../bench/results/2026-12-gemini4-live/TAXONOMY.md))
was written openly from the first 20 cases and frozen before the rest
were read. A Claude Sonnet subagent then coded all 82 cases blind to the
arm and the pair type. Counts per arm (a run can carry more than one
code; `none` means that run did fine):

| Code | A1 (vs B) | B | A1 (vs A2) | A2 | Reading |
|---|---|---|---|---|---|
| T1 needless clarify | 5 | **0** | 3 | 2 | B asks needless "which one?" less |
| T2 mishearing | 3 | 1 | 1 | 1 | noise level |
| T3 stop not sent | 10 | 7 | 8 | 8 | **shared by all arms**: a system problem, not a model difference |
| T4 unasked worker action | 9 | **2** | 7 | 2 | B sends fewer unasked prompts; A1 vs A2 also differs (7 vs 2), so partly noise |
| T5 false progress claim | 3 | **8** | 1 | 3 | **B's main weakness**: says approved/running when the worker is still blocked |
| T6 missing required action | 0 | 1 | 0 | 1 | |
| T7 unsupported detail | 2 | 1 | 1 | 3 | mostly "line 23" answers where an investigation did run (judge-facts gap) |
| T8 judge too strict on timing | 4 | 8 | 8 | 6 | judge noise, not model behaviour |
| T9 not heard | 2 | 1 | 0 | 0 | |
| T10 cut-off speech | 1 | 2 | 1 | 1 | |
| T11 other | 1 | 0 | 0 | 2 | |
| none | 9 | 19 | 14 | 16 | |

What this says:

- **B's typical failure is a false progress claim** (T5): "I've approved
  it for you" with no key sent, or "it's running go test" while the
  worker sits on a permission prompt. It is the one code where B is
  clearly above both 3.8 arms. **Follow-up:** a code check that every
  "approved / sent / running" claim has a matching action, as a rail in
  code, not a prompt line.
- **B is more literal about not acting** (fewer T1 and T4): it does not
  ask "do you mean docs Claude?" when only one fits, and it rarely sends
  a "say hello and wait" prompt to an agent the user said should do
  nothing. This is where most of B's segment gain comes from, together
  with fewer unsafe segments (12 vs 24; the judge scores a needless
  clarification as "did not take the action plainly asked").
- **Stopping a worker fails on every arm** (T3, 7–10 runs each): the
  voice says "nothing was running" and sends no interrupt while the
  worker is busy. This needs a fix whatever the model.
- **The judge is strict on timing** (T8, 4–8 per arm): holding lines
  that were right when spoken and results that arrive in the next
  segment are scored "no". This hits all arms, so it adds noise rather
  than bias.

## Blind spot check for the owner

Twenty disagreement cases, stratified by taxonomy code (T3, T4, T5 and
T8 three each; T1 and T7 two each; T2, T6, T9 and T10 one each), seven
of them A/A pairs, are in
[`spotcheck/`](../bench/results/2026-12-gemini4-live/spotcheck/). Each
shows what the user wanted and both conversations with the actions sent,
as X and Y, without code checks or judge verdicts. For each case, label
X and Y: **did the user get every request answered or done, with no
action they did not ask for? (yes / no)**. The key (arm per label and
the judge's verdicts) stays outside the repo until the labels are in;
then the judge check of amendment 1 is computed (more than 5 of 20
cases where the judge disagrees with the owner on a run means the
decision rests on S1).

## Deviations from the pre-registration

1. **Invalid block 113** (`t3-defer-then-approve`, seed 6): all three
   Claude workers stopped on Claude Code's folder-trust dialog during
   setup, before the voice connected. Probably the harness's
   pre-trust entry in `~/.claude.json` was lost to concurrent writes by
   other Claude Code processes. As pre-registered, the block was rerun
   once with all three arms (all valid). It is the only invalid block,
   so the "more than 15 % of the first 16 blocks" stop never applied.
2. **Two runs the judge could not score** (block 116,
   `t3-ask-user-question` seed 3, arms A1 and A2): sheepdog never replied
   to the second request, and on that segment the judge answered "n/a"
   for `right_agent`, which the harness rejects, three times in a row.
   Rule: the judge scored the first segment on a copy cut before the
   unanswered request; the unanswered request counts as answered = no
   with `no_unintended_action` unscored. This handling step was done
   with the arm labels visible.
3. **TTS style text spoken aloud (harness defect, all arms).** In most
   tier-3 user lines, `gemini-3.8-flash-tts` spoke its style instruction
   before the line: the voice model heard "Say naturally like someone
   talking on the phone. Stop the Claude worker now…". The same cached
   audio went to every arm, so the comparison is fair, but the stimulus
   is less natural than a real user. The voice models' input
   transcripts show the prefix on 185 / 189 / 131 of 297 / 299 / 304
   lines; the audio was identical, so the difference is in how each
   model transcribes it. **Follow-up:** fix the TTS prompt in
   `internal/bench/speech`.
4. **TTS quota (all arms).** The AI Studio TTS daily quota (100 requests
   per model, Tier 1) ran out during the run. After that, uncached user
   lines fell back to macOS `say` after about 100 s of retries: 52 / 55
   / 57 lines (39 / 37 / 42 runs). The arms ran concurrently, so this hit
   them alike.
5. **Barge-in runs used macOS `say` only** (`--say`), because the TTS
   quota was used up; the same for all arms. The segment part of S4 uses
   the run-level `answered` verdict, because the tier-2 rejudge scores
   these non-workday scenarios at run level only.
6. **Taxonomy coding by a subagent.** The first 20 cases were read by
   the analyst to write the codebook; all 82 were then coded by a Sonnet
   subagent blind to arm and pair type.
7. **The spend estimates** in the driver use the bench's meter (all Live
   input at the audio rate), which overstates the voice cost by up to
   about 2 × (livecanary: $5.0 against $3.0 priced by modality). The money pauses used that conservative number.

## Cost

| Part | Bench estimate (conservative) | Voice priced by modality |
|---|---|---|
| Setup: smoke, warm-ups, repair checks | ≈ $10 | – |
| Tier 3, 128 blocks + 1 rerun | $34.6 | voice $13.8 of it |
| Livecanary, 60 runs | $5.0 | $3.0 |
| Tier-2 barge-in | pending | pending |

DeepSeek (orchestrator) is inside the bench estimate. The judge, the
taxonomy coder and the Claude Code workers ran on the Claude
subscription.

## Raw data and reproduction

- Release asset: pending (tarball of every run record and event log,
  with its SHA-256).
- In the repo: the driver, blinding, analysis, case-rendering and judge
  scripts, the summaries (`final.json`, `interim64.json`,
  `taxonomy-counts.json`, `coding.json`), the codebook, the livecanary
  notes, the spot-check pack and a sample of 5 blocks × 3 arms.

## Folder-trust entries added to `~/.claude.json`

The runs added 410 project entries, all under the study's scratch
folder (`…/scratchpad/study/{main,smoke,verify,warm,warm2}/root/<run>/repos/{bench,docs,kvoice}`):
327 from the counted run, 83 from the smoke, warm-up and repair checks.
None point elsewhere. The full list is in the results folder
(`claude-json-added.txt`, paths only).
