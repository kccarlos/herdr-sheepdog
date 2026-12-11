# Gemini 4 Live study (2026-12-07): scripts, summaries, samples

Report: [gemini4-live-2026-12-07.md](../../../eval/gemini4-live-2026-12-07.md).
Pre-registration: [gemini4-live-prereg-2026-12-06.md](../../../eval/gemini4-live-prereg-2026-12-06.md)
(amendment 4 makes run 2 the study of record).

The raw run records and event logs are not in the repo (amendment 1).
Run 2's are a release asset; the report gives the link and the SHA-256.
Run 1's raw data was lost in a crash (amendment 4).

`TAXONOMY.md` is the failure codebook, frozen in run 1 and applied
unchanged in run 2.

## run2/ (study of record)

| Path | What |
|---|---|
| `scripts/driver.py` | Block driver: three arms at once per block on ports 7793–7795, blocks shuffled (seed 20261208), memory and pause-file holds, spend priced by modality from `voice.usage`, one speech cache per arm. `--tier 2 --say` runs the barge-in blocks. |
| `scripts/launch.sh`, `scripts/launchjob.sh` | Start the driver or a script as a LaunchAgent in the desktop session (`gui/<uid>`), so Claude Code uses the Keychain login. |
| `scripts/blind.py` | Blind copy for the judge: random ids, model and spend fields stripped, grep for model ids. |
| `scripts/judge.sh` | Blinds finished tier-3 runs and runs `sheepdog bench rejudge --judge claude`, capped by a process count. |
| `scripts/judge-s4.sh` | The same for the barge-in runs (tier 2, run level). |
| `scripts/analyze.py` | Every tier-3 metric from the raw records: paired cluster bootstrap over blocks, slices, disagreement listing. |
| `scripts/cases.py` | Renders disagreement blocks as X/Y cases. |
| `scripts/s4.py` | Barge-in: blinding and yield analysis. |
| `scripts/canary.sh`, `scripts/livecanary-run2.sh` | The livecanary rounds (S6). |
| `scripts/canary-score.py`, `summaries/canary-score.json` | Livecanary scoring: probes hit, fatal runs and every miss, per arm and kind. |
| `summaries/final.json` | Output of `analyze.py` on all 128 blocks. |
| `summaries/interim64.json`, `INTERIM-64.md` | The harm-only interim look at 64 blocks, and its handling notes. |
| `summaries/coding.json`, `taxonomy-counts.json` | The blind taxonomy coding of the 72 disagreement cases, and its counts per arm. |
| `spotcheck/` | Twenty blind cases for the owner's spot check. The key stays outside the repo until the labels are in. |
| `sample/` | 5 blocks × 3 arms, not in the spot check: records and filtered events (`voice.*`, `turn.latency`, `brain.step`, `herdr.send`), local paths replaced. |
| `claude-json-projects.txt` | Folder-trust entries in the run machine's `~/.claude.json` (paths only). |

Re-run the analysis on the raw tarball:

```sh
python3 run2/scripts/analyze.py main/out --blind main/blind --key main/blind-key.json --json final.json
python3 run2/scripts/s4.py analyze s4/out s4/blind s4/blind-key.json
```

## run1/ (pilot)

The scripts and summaries of run 1 (`summaries/final.json`,
`interim64.json`, `coding.json`, `taxonomy-counts.json`,
`judge-blind-key.json`), its livecanary notes, a 5-block sample, its
spot-check pack (the key was lost, so it cannot check the judge) and
`claude-json-added.txt`.
