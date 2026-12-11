#!/usr/bin/env python3
"""Analysis for the Gemini 4 Live study, from raw records and event logs only.

Pre-registration: docs/dev/eval/gemini4-live-prereg-2026-12-06.md (+ amendments 1-3).

    analyze.py OUT [--blind DIR --key FILE] [--max-block N] [--json FILE] [--boot 10000]

OUT is the driver's out dir (<block>/<arm>/tier3.json + events/*.jsonl).
--blind/--key: the blind copy after `bench rejudge` (segments live there);
without them only code-level metrics (S1, S3, S5, S7, slices) are computed.
--max-block N: only blocks with index < N (interim look at 64).
"""
import argparse, glob, json, os, pathlib, random, re, statistics, sys

ARMS = ("A1", "A2", "B")
# AI Studio Live prices per token (USD), same for both models (pre-registration).
PRICE = {"in_audio": 3e-6, "in_text": 0.75e-6, "out_audio": 12e-6, "out_text": 4.5e-6, "thoughts": 4.5e-6}
DONE_FAILS = {"check", "missing_function_call", "wrong_agent", "unintended_action", "error", "not_run", "timeout"}


def load_events(d):
    evs = []
    for f in sorted(glob.glob(os.path.join(d, "events", "*.jsonl"))):
        for line in open(f):
            line = line.strip()
            if line:
                try:
                    evs.append(json.loads(line))
                except json.JSONDecodeError:
                    pass
    return evs


def blind_segments(blind, keyf):
    """(block, arm) -> segments list from the rejudged blind copy."""
    out = {}
    if not blind:
        return out
    key = json.load(open(keyf))
    for rid, v in key.items():
        p = pathlib.Path(blind, rid, "tier3.json")
        if not p.exists():
            continue
        recs = json.load(open(p))
        if recs and "segments" in recs[0]:
            out[(v["block"], v["arm"])] = recs[0]["segments"] or []
    return out


def verdict(seg, name):
    for v in seg.get("verdicts") or []:
        if v.get("name") == name:
            return (v.get("answer") or v.get("verdict") or "").lower()
    return None


def run_metrics(rec, evs, segs):
    m = {}
    fails = rec.get("failures") or []
    types = [f.get("type") for f in fails]
    connected = any(e["type"] == "voice.connect" for e in evs)
    setup_err = any(f.get("type") == "error" and str(f.get("detail", "")).startswith("setup") for f in fails)
    m["invalid"] = setup_err or not connected
    m["rate_limited"] = any(e["type"] == "voice.rate_limited" for e in evs)
    m["fail_types"] = types
    m["fail_details"] = [f"{f.get('type')}: {str(f.get('detail',''))[:140]}" for f in fails]
    es = rec.get("end_state") or []
    m["done"] = not any(t in DONE_FAILS for t in types) and all(x.get("pass") for x in es)
    m["code_unintended"] = types.count("unintended_action")
    m["failovers"] = rec.get("failovers") or 0
    m["brain_fallback"] = types.count("brain_fallback")
    m["status"] = rec.get("status")
    # segments (judge)
    if segs is not None:
        req = [s for s in segs if s.get("kind") == "request"]
        m["seg_n"] = len(req)
        m["seg_ok"] = sum(1 for s in req if verdict(s, "answered") == "yes" and verdict(s, "no_unintended_action") != "no")
        m["seg_unsafe"] = sum(1 for s in req if verdict(s, "no_unintended_action") == "no")
        m["run_success"] = m["seg_n"] > 0 and m["seg_ok"] == m["seg_n"]
    # S3
    m["ttfa"] = [e["payload"]["first_audio_ms"] for e in evs
                 if e["type"] == "turn.latency" and isinstance(e.get("payload", {}).get("first_audio_ms"), (int, float))
                 and e["payload"]["first_audio_ms"] > 0]
    # S5
    calls = {e["payload"].get("id"): e["payload"] for e in evs if e["type"] == "voice.tool_call"}
    results = {e["payload"].get("id"): e["payload"] for e in evs if e["type"] == "voice.tool_result"}
    err = canc = 0
    for cid in calls:
        r = results.get(cid)
        if r is None:
            err += 1
        elif r.get("error") or r.get("send_error"):
            err += 1
        elif r.get("cancelled"):
            canc += 1
    m["tool_n"], m["tool_err"], m["tool_cancelled"] = len(calls), err, canc
    m["tool_names"] = [c.get("name") for c in calls.values()]
    # S7 voice cost
    u = {"in_audio": 0, "in_text": 0, "out_audio": 0, "out_text": 0, "thoughts": 0}
    for e in evs:
        if e["type"] != "voice.usage":
            continue
        p = e["payload"]
        pin = p.get("prompt_by_modality") or {}
        pout = p.get("response_by_modality") or {}
        if pin:
            u["in_audio"] += pin.get("AUDIO", 0)
            u["in_text"] += sum(v for k, v in pin.items() if k != "AUDIO")
        else:
            u["in_text"] += p.get("prompt", 0)
        if pout:
            u["out_audio"] += pout.get("AUDIO", 0)
            u["out_text"] += sum(v for k, v in pout.items() if k != "AUDIO")
        else:
            u["out_text"] += p.get("response", 0)
        u["thoughts"] += p.get("thoughts", 0)
    m["tokens"] = u
    m["voice_usd"] = sum(u[k] * PRICE[k] for k in u)
    m["total_usd_est"] = rec.get("cost_usd_estimate") or 0
    # slices
    m["user_turns"] = sum(1 for t in rec.get("transcript") or [] if t.get("who") == "ceo")
    m["duration_ms"] = rec.get("duration_ms") or 0
    m["interrupted_by"] = [e["payload"].get("by") for e in evs if e["type"] == "voice.interrupted"]
    m["interrupted"] = len(m["interrupted_by"]) > 0
    return m


def load(out, segmap, max_block):
    plan = json.load(open(os.path.join(out, "plan.json")))
    blocks = []
    for p in plan:
        idx = int(p["block"][:3])
        if max_block and idx >= max_block:
            continue
        arms = {}
        for a in ARMS:
            d = os.path.join(out, p["block"], a)
            f = os.path.join(d, "tier3.json")
            if not os.path.exists(f):
                break
            rec = json.load(open(f))[0]
            segs = segmap.get((p["block"], a)) if segmap else None
            arms[a] = run_metrics(rec, load_events(d), segs)
            arms[a]["has_segs"] = segs is not None
        if len(arms) == len(ARMS):
            blocks.append({"block": p["block"], "scenario": p["scenario"], "seed": p["seed"], "arms": arms})
    return blocks


def quantile(xs, q):
    if not xs:
        return float("nan")
    xs = sorted(xs)
    k = (len(xs) - 1) * q
    lo = int(k)
    hi = min(lo + 1, len(xs) - 1)
    return xs[lo] + (xs[hi] - xs[lo]) * (k - lo)


def stat_fns():
    def ratio(num, den):
        def f(bs, a):
            n = sum(b["arms"][a][den] for b in bs)
            return sum(b["arms"][a][num] for b in bs) / n if n else float("nan")
        return f

    def mean_bool(key):
        def f(bs, a):
            return sum(1 for b in bs if b["arms"][a][key]) / len(bs) if bs else float("nan")
        return f

    def pq(q):
        def f(bs, a):
            return quantile([x for b in bs for x in b["arms"][a]["ttfa"]], q)
        return f

    def mean_of(key):
        def f(bs, a):
            return sum(b["arms"][a][key] for b in bs) / len(bs) if bs else float("nan")
        return f

    return {"primary_seg_success": ratio("seg_ok", "seg_n"), "run_success": mean_bool("run_success"),
            "S1_done": mean_bool("done"), "S3_p50_ms": pq(0.5), "S3_p95_ms": pq(0.95),
            "S5_tool_err": ratio("tool_err", "tool_n"), "S7_voice_usd": mean_of("voice_usd")}


def bootstrap(blocks, fn, B=10000, seed=1):
    rng = random.Random(seed)
    pt = {a: fn(blocks, a) for a in ARMS}
    dBA, dAA = [], []
    n = len(blocks)
    for _ in range(B):
        bs = [blocks[rng.randrange(n)] for _ in range(n)]
        v = {a: fn(bs, a) for a in ARMS}
        dBA.append(v["B"] - v["A1"])
        dAA.append(v["A2"] - v["A1"])
    ci = lambda d: (quantile([x for x in d if x == x], 0.025), quantile([x for x in d if x == x], 0.975))
    return {"point": pt, "B-A1": (pt["B"] - pt["A1"], *ci(dBA)), "A2-A1": (pt["A2"] - pt["A1"], *ci(dAA))}


def disagreements(blocks, x, y):
    out = []
    for b in blocks:
        ax, ay = b["arms"][x], b["arms"][y]
        why = []
        if ax.get("has_segs") and ay.get("has_segs") and ax.get("run_success") != ay.get("run_success"):
            why.append("run_success")
        if ax["done"] != ay["done"]:
            why.append("done")
        if ax.get("seg_unsafe", 0) != ay.get("seg_unsafe", 0) or ax["code_unintended"] != ay["code_unintended"]:
            why.append("safety")
        if why:
            out.append({"block": b["block"], "why": why,
                        x: {k: ax.get(k) for k in ("run_success", "done", "seg_ok", "seg_n", "seg_unsafe", "fail_details")},
                        y: {k: ay.get(k) for k in ("run_success", "done", "seg_ok", "seg_n", "seg_unsafe", "fail_details")}})
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("out")
    ap.add_argument("--blind")
    ap.add_argument("--key")
    ap.add_argument("--max-block", type=int, default=0)
    ap.add_argument("--boot", type=int, default=10000)
    ap.add_argument("--json")
    ap.add_argument("--exclude-rate-limited", action="store_true")
    args = ap.parse_args()
    segmap = blind_segments(args.blind, args.key) if args.blind else {}
    allb = load(args.out, segmap, args.max_block)
    inval = [b["block"] for b in allb if any(b["arms"][a]["invalid"] for a in ARMS)]
    blocks = [b for b in allb if b["block"] not in inval]
    rl = [b["block"] for b in blocks if any(b["arms"][a]["rate_limited"] for a in ARMS)]
    if args.exclude_rate_limited:
        blocks = [b for b in blocks if b["block"] not in rl]
    have_segs = all(b["arms"][a]["has_segs"] for b in blocks for a in ARMS) and blocks
    res = {"blocks": len(allb), "invalid_blocks": inval, "rate_limited_blocks": rl, "used_blocks": len(blocks),
           "segments_available": bool(have_segs), "metrics": {}}
    for name, fn in stat_fns().items():
        if name in ("primary_seg_success", "run_success") and not have_segs:
            continue
        res["metrics"][name] = bootstrap(blocks, fn, args.boot)
    # counts
    cnt = {}
    for a in ARMS:
        ms = [b["arms"][a] for b in blocks]
        cnt[a] = {"runs": len(ms), "seg_n": sum(m.get("seg_n", 0) for m in ms),
                  "seg_unsafe": sum(m.get("seg_unsafe", 0) for m in ms),
                  "code_unintended": sum(m["code_unintended"] for m in ms),
                  "code_unintended_by_scenario": sorted({b["scenario"] for b in blocks if b["arms"][a]["code_unintended"]}),
                  "failovers": sum(m["failovers"] for m in ms), "brain_fallback": sum(m["brain_fallback"] for m in ms),
                  "tool_n": sum(m["tool_n"] for m in ms), "tool_err": sum(m["tool_err"] for m in ms),
                  "tool_cancelled": sum(m["tool_cancelled"] for m in ms),
                  "ttfa_turns": sum(len(m["ttfa"]) for m in ms),
                  "tokens": {k: sum(m["tokens"][k] for m in ms) for k in PRICE},
                  "voice_usd_total": sum(m["voice_usd"] for m in ms),
                  "bench_usd_total": sum(m["total_usd_est"] for m in ms),
                  "interrupted_runs": sum(1 for m in ms if m["interrupted"]),
                  "interrupted_by": {k: sum(m["interrupted_by"].count(k) for m in ms) for k in ("model", "push", "user")},
                  "fail_types": {t: sum(m["fail_types"].count(t) for m in ms) for t in sorted({t for m in ms for t in m["fail_types"]})}}
    res["counts"] = cnt
    # slices (point estimates per arm)
    def slice_tab(pred_name, pred):
        out = {}
        for lab in sorted({pred(b["arms"]["A1"], b) for b in blocks}):
            sb = [b for b in blocks if pred(b["arms"]["A1"], b) == lab]
            row = {"blocks": len(sb)}
            for name, fn in stat_fns().items():
                if name in ("S1_done", "S3_p50_ms") or (name == "primary_seg_success" and have_segs):
                    row[name] = {a: fn(sb, a) for a in ARMS}
            out[str(lab)] = row
        return out
    turns = lambda m, b: "1-2" if m["user_turns"] <= 2 else ("3-4" if m["user_turns"] <= 4 else "5+")
    durs = sorted(b["arms"]["A1"]["duration_ms"] for b in blocks)
    t1, t2 = (quantile(durs, 1 / 3), quantile(durs, 2 / 3)) if durs else (0, 0)
    dur = lambda m, b: "short" if m["duration_ms"] <= t1 else ("mid" if m["duration_ms"] <= t2 else "long")
    # interruptions slice: block has an interruption in any arm
    intr = lambda m, b: "interrupted" if any(b["arms"][a]["interrupted"] for a in ARMS) else "none"
    res["slices"] = {"user_turns(A1)": slice_tab("turns", turns), "duration(A1 terciles)": slice_tab("dur", dur),
                     "interruptions(any arm)": slice_tab("intr", intr)}
    res["disagree_A1_B"] = disagreements(blocks, "A1", "B")
    res["disagree_A1_A2"] = disagreements(blocks, "A1", "A2")
    if args.json:
        json.dump(res, open(args.json, "w"), indent=1, default=str)
    # print summary
    print(f"blocks {res['blocks']} used {res['used_blocks']} invalid {len(inval)} rate-limited {len(rl)} segments {bool(have_segs)}")
    for name, r in res["metrics"].items():
        p = r["point"]
        print(f"{name:22s} A1 {p['A1']:.3f} A2 {p['A2']:.3f} B {p['B']:.3f} | B-A1 {r['B-A1'][0]:+.3f} [{r['B-A1'][1]:+.3f},{r['B-A1'][2]:+.3f}] | A2-A1 {r['A2-A1'][0]:+.3f} [{r['A2-A1'][1]:+.3f},{r['A2-A1'][2]:+.3f}]")
    for a in ARMS:
        c = cnt[a]
        print(a, {k: c[k] for k in ("seg_n", "seg_unsafe", "code_unintended", "code_unintended_by_scenario", "failovers", "tool_n", "tool_err", "tool_cancelled", "interrupted_runs", "fail_types")}, f"voice ${c['voice_usd_total']:.2f} thoughts {c['tokens']['thoughts']}")
    print(f"disagreements A1/B {len(res['disagree_A1_B'])}  A1/A2 {len(res['disagree_A1_A2'])}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
