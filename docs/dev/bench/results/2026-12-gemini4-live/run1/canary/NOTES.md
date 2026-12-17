# Livecanary results (S6), finished 2026-12-07 04:00

10 runs per arm per kind, rounds shuffled, `-backend aistudio -text-turns`.

| arm | resume recall | chain recall (4 resumes) |
|---|---|---|
| A1 (3.8) | 80/80 | 72/72 scored; 1 run fatal (8 probes unscored) |
| A2 (3.8) | 80/80 | 80/80 |
| B (4) | 75/80 (0.9375) | 77/80 (0.9625) |

- If A1's fatal run counts as 8 misses, A1's chain recall is 72/80 = 0.90.
- S6 red flag fires when B is more than 0.10 below A1. Resume: −0.0625. Chain: −0.0375 (or +0.0625 when A1's fatal run counts). No red flag.
- **The A1 fatal run** (chain, 2026-12-07T102926Z): every reconnect on connection 5 was refused with close 1008, "session is already connected to an existing client", 20 tries. A failed resume counts as a model/API outcome (pre-registration stop rules), so it is reported, not rerun.
- **All 8 B misses are cut-off answers**, for example "The library book is due", "The blue key is in drawer" and "Your sister's cat". `turn_complete.said` itself is cut, while response audio tokens look like a full sentence: 60 for the cut library answer against 70 for a full answer. So this looks like B's output transcription being cut at turn end, not lost memory. The grader scores the transcript, so these count as misses. The caveat goes in the report, and B's tier-3 transcripts should be checked for the same thing in the taxonomy (it affects what the orchestrator and the judge see).
