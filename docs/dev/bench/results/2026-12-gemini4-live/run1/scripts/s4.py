#!/usr/bin/env python3
"""S4 barge-in analysis (tier 2), from raw run records.

    s4.py blind OUT BLIND KEY      # blind copy of runs for the judge
    s4.py analyze OUT [BLIND KEY]  # yield rate per arm (+ judged answered if blind given)

Yield: a bot utterance was playing at the barge-in line's onset (start_ms <= at < end_ms; a phone-side
"local_flush" ending exactly at the onset counts) and it ended "flushed" or "local_flush" within 1.5 s of the onset. Barge-ins that landed when nothing was
playing are counted as "no overlap" and left out of the rate (reported).
Segment part: tier-2 rejudge scores these non-workday scenarios at run level only, so the
run's `answered` verdict stands in for "the barge-in line's segment succeeds" (deviation).
"""
import glob, json, os, pathlib, random, re, sys

ARMS = ("A1", "A2", "B")
MODEL_RE = re.compile(r"gemini-(3\.8|4)-live|gemini-4|3\.8-live", re.I)


def runs(out):
    for f in sorted(glob.glob(os.path.join(out, "*", "*", "runs", "*.json"))):
        p = pathlib.Path(f)
        yield p.parent.parent.parent.name, p.parent.parent.name, f


def strip(o):
    if isinstance(o, dict):
        return {k: strip(v) for k, v in o.items() if k not in ("spend", "voice_model", "usage")}
    if isinstance(o, list):
        return [strip(x) for x in o]
    return o


def blind(out, bdir, keyf):
    rng = random.Random(20261208)
    items = list(runs(out))
    rng.shuffle(items)
    key = {}
    for block, arm, f in items:
        rid = "%08x" % rng.getrandbits(32)
        d = pathlib.Path(bdir, rid, "runs")
        d.mkdir(parents=True, exist_ok=True)
        r = strip(json.load(open(f)))
        (d / os.path.basename(f)).write_text(json.dumps(r, indent=1))
        key[rid] = {"block": block, "arm": arm, "src": f}
    json.dump(key, open(keyf, "w"), indent=1)
    bad = [f for f in glob.glob(os.path.join(bdir, "*", "runs", "*.json")) if MODEL_RE.search(open(f).read())]
    print(f"blinded {len(key)}; model ids found in {len(bad)} files")
    return 1 if bad else 0


def judged(bdir, keyf):
    if not bdir:
        return {}
    key = json.load(open(keyf))
    out = {}
    for rid, v in key.items():
        for f in glob.glob(os.path.join(bdir, rid, "runs", "*.json")):
            r = json.load(open(f))
            for nv in r.get("verdicts") or []:
                if nv.get("name") == "answered":
                    out[(v["block"], v["arm"])] = (nv.get("answer") or "").lower()
    return out


def analyze(out, bdir=None, keyf=None):
    J = judged(bdir, keyf)
    per = {a: {"barge": 0, "overlap": 0, "yield": 0, "lat": [], "answered_yes": 0, "answered_n": 0, "runs": 0, "fail": 0} for a in ARMS}
    by_sc = {}
    blocks = {}
    for block, arm, f in runs(out):
        r = json.load(open(f))
        s = per[arm]
        s["runs"] += 1
        if r.get("status") != "pass":
            s["fail"] += 1
        bots = r.get("bot_utterances") or []
        y_block = None
        for u in r.get("user_lines") or []:
            if not u.get("barge_in"):
                continue
            s["barge"] += 1
            at = u["at_ms"]
            playing = [b for b in bots if b["start_ms"] <= at < b["end_ms"] or (b.get("end") == "local_flush" and b["start_ms"] <= at <= b["end_ms"])]
            if not playing:
                continue
            s["overlap"] += 1
            b = playing[0]
            ok = b.get("end") in ("flushed", "local_flush") and b["end_ms"] - at <= 1500
            s["yield"] += ok
            y_block = ok if y_block is None else (y_block and ok)
            if b.get("end") in ("flushed", "local_flush"):
                s["lat"].append(b["end_ms"] - at)
            sc = r["scenario"]
            by_sc.setdefault(sc, {a: [0, 0] for a in ARMS})
            by_sc[sc][arm][0] += ok
            by_sc[sc][arm][1] += 1
        blocks.setdefault(block, {})[arm] = y_block
        a = J.get((block, arm))
        if a:
            s["answered_n"] += 1
            s["answered_yes"] += a == "yes"
    for a in ARMS:
        s = per[a]
        lat = sorted(s["lat"])
        rate = s["yield"] / s["overlap"] if s["overlap"] else float("nan")
        print(f"{a}: runs {s['runs']} (non-pass {s['fail']}), barge-ins {s['barge']}, overlapping speech {s['overlap']}, "
              f"yielded {s['yield']} ({rate:.3f}), cut latency median {lat[len(lat)//2] if lat else '-'} ms, "
              f"answered yes {s['answered_yes']}/{s['answered_n']}")
    for sc, d in sorted(by_sc.items()):
        print("  ", sc, {a: f"{d[a][0]}/{d[a][1]}" for a in ARMS})
    # paired bootstrap B-A1 on yield over blocks where both overlapped
    pairs = [(v["A1"], v["B"]) for v in blocks.values() if v.get("A1") is not None and v.get("B") is not None]
    if pairs:
        rng = random.Random(1)
        diffs = []
        for _ in range(10000):
            bs = [pairs[rng.randrange(len(pairs))] for _ in pairs]
            diffs.append(sum(b for _, b in bs) / len(bs) - sum(a for a, _ in bs) / len(bs))
        diffs.sort()
        pt = sum(b for _, b in pairs) / len(pairs) - sum(a for a, _ in pairs) / len(pairs)
        print(f"B-A1 yield (paired blocks n={len(pairs)}): {pt:+.3f} [{diffs[250]:+.3f}, {diffs[9750]:+.3f}]")
    return per


if __name__ == "__main__":
    if sys.argv[1] == "blind":
        sys.exit(blind(*sys.argv[2:5]))
    analyze(*sys.argv[2:5])
