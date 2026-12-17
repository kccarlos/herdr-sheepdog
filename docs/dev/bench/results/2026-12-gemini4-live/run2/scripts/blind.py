#!/usr/bin/env python3
"""Blind copy for judging (pre-registration, "Blinding").

Copies every <out>/<block>/<arm>/tier3.json into <blind>/<rid>/tier3.json,
where rid is a random id, with the arm and model fields removed:
record.voice_model, record.voice.tts? (kept, same for all arms),
voice.system_prompt events are not copied (events stay out of the blind dir;
the judge reads only tier3.json: transcript, facts, actions).
Writes the key (rid -> block, arm) to <key> (outside the blind dir).
Then greps every blind file for model ids and fails if any is found.

    blind.py OUT BLIND KEY [--seed N]
"""
import json, os, random, re, shutil, sys, glob, pathlib

MODEL_RE = re.compile(r"gemini-(3\.8|4)-live|gemini-4|3\.8-live|native-audio", re.I)
STRIP = ("voice_model", "usage")


def strip(obj):
    if isinstance(obj, dict):
        return {k: strip(v) for k, v in obj.items() if k not in STRIP}
    if isinstance(obj, list):
        return [strip(x) for x in obj]
    return obj


def main():
    out, blind, keyf = sys.argv[1:4]
    seed = int(sys.argv[5]) if len(sys.argv) > 5 and sys.argv[4] == "--seed" else 20261207
    rng = random.Random(seed)
    items = sorted(glob.glob(os.path.join(out, "*", "*", "tier3.json")))
    rng.shuffle(items)
    os.makedirs(blind, exist_ok=True)
    key = json.load(open(keyf)) if os.path.exists(keyf) else {}
    done = {v["src"] for v in key.values()}
    rng = random.Random(seed + len(key))
    added = 0
    for f in items:
        if f in done:
            continue
        if not os.path.exists(os.path.join(os.path.dirname(f), "DONE")):
            continue  # arm not finished
        arm = pathlib.Path(f).parent.name
        block = pathlib.Path(f).parent.parent.name
        rid = "%08x" % rng.getrandbits(32)
        while rid in key:
            rid = "%08x" % rng.getrandbits(32)
        recs = strip(json.load(open(f)))
        for r in recs:
            v = r.get("voice")
            if isinstance(v, dict):
                v.pop("spend", None)  # spend lines name the Live model
        d = pathlib.Path(blind, rid)
        d.mkdir(parents=True, exist_ok=True)
        (d / "tier3.json").write_text(json.dumps(recs, indent=1, ensure_ascii=False))
        key[rid] = {"block": block, "arm": arm, "src": f}
        added += 1
    json.dump(key, open(keyf, "w"), indent=1)
    bad = []
    for f in glob.glob(os.path.join(blind, "*", "tier3.json")):
        m = MODEL_RE.search(open(f).read())
        if m:
            bad.append((f, m.group(0)))
    if bad:
        print("model ids found in blind files:", bad[:10])
        return 1
    print(f"blinded {added} new, {len(key)} total runs; no model ids in blind files")
    return 0


if __name__ == "__main__":
    sys.exit(main())
