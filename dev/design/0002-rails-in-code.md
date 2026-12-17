# 0002. The harness informs and prevents runaways; judgment stays with the models

Design record · Implemented · Not verified since 2026-11-25 (split out of the old design overview on 2026-12-17)

Decided with the dual-brain layer (#122, 2026-10-04) and applied to every
harness change since. [0001](0001-voice-and-orchestrator.md) is the split this
rule protects.

## Decision

Every proposed change is labelled **rail** (stops a runaway or unsafe
action), **information** (a fact a model cannot see) or **judgment in
code** (word lists, regexes or thresholds deciding what someone meant).
No new judgment-in-code rules are added
([design/0004-dual-brain.md](0004-dual-brain.md)).

What the code does:

- **The one rail.** `send_keys` answers a worker's approval prompt only
  when the user's own recorded words in the current turn authorise it,
  and only with keys from that prompt's option set. The voice's
  `to_supervisor` argument never counts ([roles.md](../reference/roles.md), "The one
  rail").
- **Labelled facts.** Briefings and events carry who they come from, the
  time, and how they relate to earlier items.
- **Runaway limits.** The queue budget (#205; see the [iteration summaries](../eval/README.md#iteration-summaries)). The record of
  unanswered questions (#214) holds at most 3 entries and expires them
  after 10 minutes.

What the code does not do:

- The detectors from the guardrail wave (ack word lists, self-relay
  matching, heard-coverage thresholds, deferral and decline lists) were
  removed group by group, with an ablation run each
  ([design/0004-dual-brain.md](0004-dual-brain.md)).
- Chattiness: since the `chatty` default (#178), every event goes to the
  orchestrator, which decides whether to speak; code keeps only the
  interrupt ceiling.
- When information and a prompt change did not stop guessed approvals
  (iteration 5), an action rail for ambiguous approvals was deferred to
  the owner rather than added.

One labelled exception stays in code: two deterministic fast paths, a
bare "yes" / "no" / "option two" when exactly one prompt is open, and a
bare stop word ([roles.md](../reference/roles.md)).

## Follow-ups recorded on 2026-10-13

These were deferred in the 2026-10-13 handover and not started without the
owner. Their state on 2026-12-17 is noted where the repository shows it.

- Re-voice an unvoiced or cut-off news briefing once. 16 such briefings
  were never said in iteration 2. No later record of it was found.
- An action rail for ambiguous approvals: hold the approval and ask when
  several prompts are open and the user's words name none. Iteration 5
  ([report](../eval/reports/2026-10-13-iteration-5-ambiguous-approval.md))
  tried information and a prompt change first. A related code rail, which
  refuses an input that began before a displacing question was told, was
  measured on 2026-11-04
  ([report](../eval/reports/2026-11-04-approval-rail.md)) and is in
  `internal/supervisor/displaced.go`.
- From the iteration 6 retest: a pooled estimate across the four runs (CI
  near ±8 pp, exploratory because the arms differ); whether "restating", a
  coarse flag whose main-arm rate drifted 8 pp between days, is the right
  primary; and a look at the segments the fix lost. See the
  [eval index](../eval/README.md#iteration-summaries).
