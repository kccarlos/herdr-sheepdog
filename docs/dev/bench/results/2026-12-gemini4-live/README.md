# Gemini 4 Live study (2026-12-07): scripts, summaries, sample

Report: [gemini4-live-2026-12-07.md](../../../eval/gemini4-live-2026-12-07.md).
Pre-registration: [gemini4-live-prereg-2026-12-06.md](../../../eval/gemini4-live-prereg-2026-12-06.md).

The raw run records and event logs are not in the repo (amendment 1).
They are a release asset; the report gives the link and the SHA-256.

| Path | What |
|---|---|
| `scripts/driver.py` | Block driver: three arms at once per block on ports 7793–7795, blocks shuffled (seed 20261207), quota and money pauses. `--tier 2 --say` runs the barge-in blocks. |
| `scripts/blind.py` | Blind copy for the judge: random ids, model and spend fields stripped, grep for model ids. |
| `scripts/judge.sh` | Blinds new runs and runs `sheepdog bench rejudge --judge claude` on them, 4 at a time. |
| `scripts/analyze.py` | Every tier-3 metric from the raw records: paired cluster bootstrap over blocks, slices, disagreement listing. |
| `scripts/cases.py` | Renders disagreement blocks as X/Y cases. |
| `scripts/s4.py` | Barge-in (tier 2): blinding and yield analysis. |
| `scripts/livecanary-run.sh` | The livecanary rounds (S6). |
| `scripts/sim.py`, `joint*.py`, `ttfa.json` | The power simulations of the pre-registration and amendment 1. |
| `summaries/final.json` | Output of `analyze.py` on all 128 blocks. |
| `summaries/interim64.json`, `INTERIM-64.md` | The harm-only interim look at 64 blocks, and the run log of handling decisions. |
| `summaries/judge-blind-key.json` | Blind id → block and arm, for the segment judge. |
| `summaries/coding.json`, `taxonomy-counts.json` | The blind taxonomy coding of all 82 disagreement cases, and its counts per arm. |
| `TAXONOMY.md` | The frozen codebook. |
| `canary/NOTES.md` | Livecanary results and notes. |
| `spotcheck/` | Twenty blind cases for the owner's spot check. The key stays outside the repo until the labels are in. |
| `sample/` | 5 blocks × 3 arms: records and filtered events (`voice.*`, `turn.latency`, `brain.step`, `herdr.send`), local paths replaced. |
| `claude-json-added.txt` | Folder-trust entries the runs added to `~/.claude.json` (paths only). |

Re-run the analysis on the raw tarball:

```sh
python3 scripts/analyze.py main/out --blind main/blind --key summaries/judge-blind-key.json --json final.json
```
