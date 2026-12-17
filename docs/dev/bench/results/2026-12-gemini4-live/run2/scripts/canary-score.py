#!/usr/bin/env python3
"""Score livecanary runs (S6): probe recall per arm and kind, fatal runs, misses.

    canary-score.py CANARY_OUT_DIR
"""
import glob, json, os, sys
root = sys.argv[1]
res = {}
for arm in ("A1", "A2", "B"):
    for kind in ("resume", "chain"):
        hit = n = fatal = 0
        misses = []
        for f in sorted(glob.glob(os.path.join(root, arm, kind, "*.jsonl"))):
            recs = [json.loads(l) for l in open(f) if l.strip()]
            probes = [r for r in recs if r.get("kind") == "probe_result"]
            if not any(r.get("kind") == "done" for r in recs):
                fatal += 1
            for p in probes:
                n += 1
                if p.get("hit"):
                    hit += 1
                else:
                    misses.append((os.path.basename(f), p.get("fact"), (p.get("said") or "")[:80]))
        res[f"{arm}/{kind}"] = {"hit": hit, "n": n, "recall": round(hit / n, 4) if n else None, "fatal_runs": fatal, "misses": misses}
for k, v in res.items():
    print(f"{k:10s} {v['hit']}/{v['n']} recall {v['recall']} fatal {v['fatal_runs']}")
    for m in v["misses"]:
        print("    miss", m)
json.dump(res, open(os.path.join(root, "..", "canary-score.json"), "w"), indent=1)
