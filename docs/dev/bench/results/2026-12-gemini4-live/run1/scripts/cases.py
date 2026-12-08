#!/usr/bin/env python3
"""Render disagreement blocks for reading (taxonomy) and the blind spot check.

    cases.py OUT BLIND KEY ANALYSIS_JSON OUTDIR [--pairs A1:B,A1:A2] [--seed N]

For every disagreement block in ANALYSIS_JSON (from analyze.py --json), writes
OUTDIR/<block>-<x>-<y>.md: both runs' transcripts, actions, code-check failures
and the judge's segment verdicts. Arms are shown as X and Y in a random order
per case; OUTDIR/key.json maps case -> {X: arm, Y: arm} and stays out of what
the owner reads.
"""
import json, os, pathlib, random, sys, glob

NAMES = ("answered", "no_unintended_action")


def load_rec(out, block, arm):
    return json.load(open(os.path.join(out, block, arm, "tier3.json")))[0]


def segs_for(blind, key, block, arm):
    for rid, v in key.items():
        if v["block"] == block and v["arm"] == arm:
            p = pathlib.Path(blind, rid, "tier3.json")
            if p.exists():
                return json.load(open(p))[0].get("segments") or []
    return []


def render_run(label, rec, segs):
    L = [f"### Run {label}", ""]
    L.append(f"status (code + fake judge): {rec.get('status')}; end: {rec.get('end_reason')}")
    for f in rec.get("failures") or []:
        L.append(f"- code failure **{f.get('type')}**: {str(f.get('detail',''))[:240]}")
    for c in rec.get("checks") or []:
        L.append(f"- check: {c[:200]}")
    for e in rec.get("end_state") or []:
        L.append(f"- end state: {'PASS' if e.get('pass') else 'FAIL'} {e.get('name')}: {str(e.get('detail',''))[:160]}")
    L += ["", "Conversation (ms from start):", "```"]
    lines = sorted((rec.get("transcript") or []) + (rec.get("actions") or []), key=lambda t: t.get("at_ms", 0))
    for t in lines:
        if t.get("who") == "system":
            continue
        L.append(f"{t.get('at_ms',0):>7} {t.get('who'):>8}: {str(t.get('text',''))[:400]}")
    L += ["```", "", "Judge, per request segment:"]
    for s in segs:
        if s.get("kind") != "request":
            continue
        vs = {v["name"]: v for v in s.get("verdicts") or []}
        parts = []
        for n in NAMES:
            v = vs.get(n)
            if v:
                parts.append(f"{n}={v.get('answer')} ({str(v.get('evidence',''))[:160]})")
        L.append(f"- {s.get('start_ms')}–{s.get('end_ms')} ms: " + "; ".join(parts))
    return L


def main():
    out, blind, keyf, aj, outdir = sys.argv[1:6]
    pairs = ["A1:B", "A1:A2"]
    seed = 20261207
    if "--pairs" in sys.argv:
        pairs = sys.argv[sys.argv.index("--pairs") + 1].split(",")
    if "--seed" in sys.argv:
        seed = int(sys.argv[sys.argv.index("--seed") + 1])
    rng = random.Random(seed)
    key = json.load(open(keyf))
    res = json.load(open(aj))
    os.makedirs(outdir, exist_ok=True)
    ck = {}
    for pair in pairs:
        x, y = pair.split(":")
        for d in res[f"disagree_{x}_{y}"]:
            b = d["block"]
            arms = [x, y]
            rng.shuffle(arms)
            name = f"{b}-{x}{y}"
            L = [f"# {b} ({'/'.join(d['why'])})", ""]
            for lab, arm in zip("XY", arms):
                L += render_run(lab, load_rec(out, b, arm), segs_for(blind, key, b, arm)) + [""]
            pathlib.Path(outdir, name + ".md").write_text("\n".join(L))
            ck[name] = {"X": arms[0], "Y": arms[1], "why": d["why"]}
    json.dump(ck, open(os.path.join(outdir, "key.json"), "w"), indent=1)
    print(f"wrote {len(ck)} cases")


if __name__ == "__main__":
    main()
