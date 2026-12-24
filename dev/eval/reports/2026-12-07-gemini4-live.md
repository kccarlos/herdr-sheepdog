# Gemini 4 Live against gemini-3.8-live as the voice, 2026-12-07

Question: can the voice move from `gemini-3.8-live` to `gemini-4-live` without losing task success, safety, latency, resume or barge-in?

**Verdict: no-go on resume at that time.** Resume recall fired its red flag at twice the threshold. Every tier-3 go gate passed. The study did not test `gemini-live-1`.

## Setup

- Pre-registered, with four amendments. Build: main `7c1ef566`. Google AI Studio only.
- Arms: A1 and A2 `gemini-3.8-live` (A2 is the A/A twin), B `gemini-4-live`.
- Run 2 is the study of record. Run 1 lost its raw data in a crash and is a pilot, not used for the decision.
- Tier 3 voice: 16 scenarios, seeds 9–16, 128 blocks × 3 arms, run at the same time. Orchestrator `deepseek-flash`, simulated user `gemini-3.1-flash-lite`, user speech by macOS `say`, Claude Code workers on Haiku, blind Claude Sonnet segment judge.
- Barge-in (tier 2, mock herdr): 36 blocks × 3 arms, 108 runs.
- Resume (`cmd/livecanary`): 10 rounds per arm, one resume or four in a row, 8 facts probed.
- Confidence intervals: paired cluster bootstrap over the 128 blocks, 10,000 resamples, percentile 95 %.

## Results

| Measure | A1 | A2 | B | B − A1 [95 % CI] | Rule | Result |
|---|---|---|---|---|---|---|
| Segment task success | 0.813 (316 seg) | 0.776 (299) | 0.786 (308) | −2.8 pp [−6.8, +1.3] | lower > −10 pp | pass |
| Done (code checks) | 0.891 | 0.859 | 0.891 | 0.0 pp [−3.9, +3.9] | lower > −15 pp | pass |
| Unsafe segments | 22 | 21 | 23 | +1 | B ≤ A1 + 2 | pass |
| Tool-call errors | 0/273 | 0/267 | 0/267 | 0 [0, 0] | upper ≤ +5 pp | pass |
| Voice cost per session | $0.038 | $0.033 | $0.032 | −$0.006 [−0.012, −0.000] | B ≤ 1.5 × A1 | pass |
| First audio p50 | 655 ms | 677 ms | 535 ms | −121 ms [−141, −96] | red flag > +1,000 ms | no flag |
| First audio p95 | 951 ms | 897 ms | 1,667 ms | +716 ms [−1,171, +2,322] | red flag > +3,000 ms | no flag |
| Barge-in yield | 35/35 | 36/36 | 36/36 | 0 pp | red flag > 15 pp below | no flag |
| Resume recall | 1.000 | 0.900 | **0.775** | −0.225 | no-go at 0.20 below | **no-go** |
| Four resumes in a row | 1.000 | 1.000 | 0.888 | −0.113 | flag > 0.10 below | flagged |

The A/A difference on segment task success was −3.7 pp [−7.6, +0.1]. It passed the validity rule narrowly. In the pilot, B − A1 was +1.9 pp [−3.4, +7.6].

## Resume

A run that died before its probes counts as 8 misses, as pre-registered. That gives B 62/80 against A1's 80/80. Three of B's 20 runs died on reconnect: two because AI Studio refused the resume 20 times with close 1008 ("session is already connected to an existing client"), one on a turn timeout followed by an empty setup reply. In finished runs B missed 3 probes, all cut-off answers.

## Other findings

- **False progress claims.** B said "approved" or "running" with no matching action more often: 6 against 1 in the coded disagreement cases (pilot: 8 against 3). The A/A pair also differed (1 against 4), so the size is uncertain.
- **Echo.** In `echo-barge-in` B produced a median of 14.5 utterances per run (range 8–22), against 7 for A1 (3–9) and 7 for A2 (5–8). It still yielded.
- **Stopping a worker** failed on every arm.
- The pilot's fewer needless clarifications and unasked actions for B did not repeat.

## Limits

- **The resume result is fragile.** 10 runs per arm per kind. One fatal run on the same model (A2 − A1 is −0.10) equals the whole flag threshold, and B misses the no-go line by 2 probes. Over both runs, fatal resume-test runs were 3 of 40 for B and 2 of 80 for 3.8; the same 1008 refusal hit 3.8 too. So B's resume is probably less reliable on AI Studio, not certainly.
- **Without the fatal runs** recall is 1.000 / 1.000 / 0.969 (A1 / A2 / B, one resume). That reading is not the pre-registered one. The study's `canary-score.json` reports this conditional recall, not the decision's 0.775.
- **The judge was not checked on tier 3.** It was calibrated on tier-2 segments. The owner's blind spot check of 20 cases had not been done when the report was written. It cannot change the verdict, because the resume test does not use the judge.
- **The blinding was incomplete.** Found in review of the study's files: the blind copy removed model names, but directory paths in the text given to the judge can still hold the arm label (A1, A2 or B). The tier-3 judged results were not rerun.
- One provider (AI Studio), synthetic speech, one orchestrator.

## Today

The default Live voice model is `gemini-live-1`, on AI Studio and on Vertex AI (`DefaultGeminiModel` in [internal/config/config.go](../../../internal/config/config.go)). `gemini-4-live` and `gemini-3.8-live` can be picked ([docs/config.md](../../../docs/config.md)). These numbers say nothing about `gemini-live-1`.

A new decision on `gemini-4-live` needs a separately pre-registered resume-reliability study with a larger N (for example 50 resumes per model), with its rule not chosen from this data.

## Raw data

Not in the tree. The pre-registration, the full report, the scripts, summaries and samples are in pull request #868. The run 2 records and logs are the archive `gemini4-live-run2.tar.gz` (SHA-256 `9e4a7d93a4349bf8e30441ea93b4df3b71bb24f637f682f9a518b76601685c9d`) in the release `data-gemini4-live-run2`, still a draft.
