# Scorecard: the six jobs and their metrics

Reference · Current · Computed metrics checked against `internal/scorecard` 2026-12-23 (job targets are goals, baselines not re-measured) (moved out of [archive/iteration-2.md](../archive/iteration-2.md) on 2026-12-17)

The voice loop is judged on six jobs. `internal/scorecard` computes the
metrics below from the event log; eval cases in `testdata/eval/` carry a
`job` field (J1-J6) that points here.

## The product is six jobs

Nothing else gets investment until these hit their thresholds.

| # | Job | Success, measured from the event log |
|---|---|---|
| J1 | "What's going on?" | first word ≤ 2 s, answer ≤ 5 s, ≤ 20 words, the item that needs the user comes first, no repeat question within 60 s |
| J2 | Approve / deny a worker's prompt | keys sent within 3 s of the bare word; never without a recorded user input |
| J3 | Give an instruction | one confirmation line, ≤ 20 words, spoken once (not twice) |
| J4 | Hear a finish with its finding | the orchestrator's line is spoken (not "X finished." alone) whenever it has one; needs_user lines always spoken |
| J5 | "What does that mean?" | answered from `detail` (the plain explanation) without an orchestrator turn (≤ 1 s), or by an orchestrator turn that is *simpler* than the previous line, one concept at a time |
| J6 | "Stop" | stops what is in flight; never Ctrl-C on "never mind"; nothing killed without the user naming it |

## Scorecard metrics (computed from `<data_dir>/events/*.jsonl`)

Per session and per day: time to first word; time to answer; words,
sentences, dashes/semicolons, technical tokens (PR numbers, ms, versions)
and unfamiliar terms per spoken line; **repeat-ask rate** (same intent
re-asked within 60 s); **lost-utterance rate** (`voice.transcript.in`
final with no tool call and no spoken output within 5 s);
**brain-line drop rate** (`brain.push_late added:false`, split by
needs_user); Ctrl-C sends without a stop word; count of "what does that
mean"-class follow-ups; duplicate speech; Gemini resume retention;
orchestrator turn duration and prompt tokens. Print them with
`sheepdog scorecard` (`--session` splits per daemon run). Measured
baselines are indexed in [`eval/README.md`](../eval/README.md).

> **Superseded (2026-10-04):** the heard-coverage family (unheard-push rate, word and key-term coverage of a spoken push, re-queue counts) judged verbatim reading. Since the dual-brain layer (#122) the voice speaks briefings in its own words, so the judge asks whether the key facts reached the user correctly and in time: the fact-delivery rubric (`facts_current`, `no_hallucination`, unauthorised actions, ack-only, latency) in [`../eval/reports/2026-10-04-dual-brain.md`](../eval/reports/2026-10-04-dual-brain.md). `voice.push_unheard` is now a GPT-Live-only event.
