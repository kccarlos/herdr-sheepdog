#!/usr/bin/env python3
"""Block driver for the Gemini 4 Live study (pre-registration:
docs/dev/eval/gemini4-live-prereg-2026-12-06.md, amendments 1-2).

One block = one tier-3 scenario at one seed (repeat index). The three arms
(A1, A2 = gemini-3.8-live, B = gemini-4-live) start together on ports
7793-7795 with the arm-to-port mapping randomised per block. Blocks run in
a shuffled order fixed by --seed. Resumable: a finished arm writes
<out>/<block>/<arm>/DONE.

Secrets: the caller runs this under `op run`, which puts
BENCH_GEMINI_API_KEY and DEEPSEEK_API_KEY in the environment. The driver
writes them to a 0600 env file in --root for the scratch daemons and
deletes it on exit. Values are never printed.

Pauses (never exits on its own except at the end or a stop rule):
- Claude 5-hour window at <= 5 % left: sleep in 10-minute steps until it is
  above the floor again.
- estimated spend >= $60: write STOP-SPEND and exit (owner decides).
"""
import argparse, json, os, random, re, subprocess, sys, time, glob, pathlib

ARMS = {"A1": "gemini-3.8-live", "A2": "gemini-3.8-live", "B": "gemini-4-live"}
PORTS = [7793, 7794, 7795]


def log(*a):
    print(time.strftime("%H:%M:%S"), *a, flush=True)


def claude_left():
    try:
        out = subprocess.run(["codexbar", "usage", "--provider", "claude", "--no-color"],
                             capture_output=True, text=True, timeout=60).stdout
    except Exception:
        return None
    m = re.search(r"Session:\s+(\d+)% left", out)
    return int(m.group(1)) if m else None


def wait_quota(floor=5):
    while True:
        left = claude_left()
        if left is None or left > floor:
            return left
        log(f"claude 5h window {left}% left; sleeping 10 min")
        time.sleep(600)


def spend_so_far(out):
    total = 0.0
    for f in glob.glob(os.path.join(out, "*", "*", "report.json")):
        try:
            d = json.load(open(f))
        except Exception:
            continue
        total += float(d.get("spend_usd_estimate") or (d.get("spend") or {}).get("total_usd_estimate") or 0)
    return total


def write_env(root):
    p = pathlib.Path(root) / "bench.env"
    keys = ["BENCH_GEMINI_API_KEY", "DEEPSEEK_API_KEY"]
    missing = [k for k in keys if not os.environ.get(k)]
    if missing:
        sys.exit(f"missing env: {missing} (run under op run)")
    old = os.umask(0o077)
    try:
        p.write_text("".join(f"{k}={os.environ[k]}\n" for k in keys))
    finally:
        os.umask(old)
    return p


def run_arm(a, block, scenario, seed, port, args, envf):
    d = pathlib.Path(args.out) / block / a
    if (d / "DONE").exists():
        return None
    d.mkdir(parents=True, exist_ok=True)
    root = pathlib.Path(args.root) / block / a
    root.mkdir(parents=True, exist_ok=True)
    if args.tier == 2:
        cmd = [args.bin, "bench", "run", "--tier", "2", "--config", args.config,
               "--filter", scenario, "--parallel", "1",
               "--repeat", "1", "--repeat-start", str(seed),
               "--ports", str(port), "--out", str(d), "--env-file", str(envf),
               "--voice-backend", "aistudio", "--voice-model", ARMS[a],
               "--brain-provider", "deepseek", "--brain-model", "deepseek-flash",
               "--simuser", "aistudio", "--judge", "fake"] + (["--say"] if args.say else ["--tts-backend", "aistudio"])
        f = open(d / "stdout.log", "w")
        return subprocess.Popen(cmd, stdout=f, stderr=subprocess.STDOUT, cwd=args.repo)
    cmd = [args.bin, "bench", "run", "--tier", "3", "--voice",
           "--files", args.files, "--filter", scenario,
           "--repeat", "1", "--repeat-start", str(seed),
           "--ports", str(port), "--root", str(root),
           "--out", str(d), "--events", str(d / "events"),
           "--env-file", str(envf),
           "--voice-backend", "aistudio", "--voice-model", ARMS[a],
           "--brain-provider", "deepseek", "--brain-model", "deepseek-flash",
           "--simuser", "aistudio", "--tts-backend", "aistudio",
           "--judge", "fake"]
    f = open(d / "stdout.log", "w")
    return subprocess.Popen(cmd, stdout=f, stderr=subprocess.STDOUT, cwd=args.repo)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", required=True)
    ap.add_argument("--repo", required=True, help="checkout to run from (scenario files)")
    ap.add_argument("--files", default="testdata/bench/tier3/*.json")
    ap.add_argument("--arms", default="A1,A2,B")
    ap.add_argument("--parallel-blocks", type=int, default=1, help="warm-up only: blocks at once when one arm per block")
    ap.add_argument("--scenarios", required=True, help="comma-separated scenario ids")
    ap.add_argument("--seeds", default="1-8")
    ap.add_argument("--seed", type=int, default=20261207)
    ap.add_argument("--out", required=True)
    ap.add_argument("--root", required=True)
    ap.add_argument("--max-blocks", type=int, default=0)
    ap.add_argument("--anchored", action="store_true")
    ap.add_argument("--tier", type=int, default=3)
    ap.add_argument("--say", action="store_true", help="tier 2: macOS say only (Gemini TTS quota)")
    ap.add_argument("--config", default="", help="tier 2: clean config file")
    ap.add_argument("--spend-pause", type=float, default=60.0)
    args = ap.parse_args()
    lo, hi = map(int, args.seeds.split("-"))
    blocks = [(s, k) for s in args.scenarios.split(",") for k in range(lo, hi + 1)]
    rng = random.Random(args.seed)
    rng.shuffle(blocks)
    os.makedirs(args.out, exist_ok=True)
    os.makedirs(args.root, exist_ok=True)
    arms = args.arms.split(",")
    envf = write_env(args.root)
    plan = []
    try:
        for i, (sc, k) in enumerate(blocks):
            if args.max_blocks and i >= args.max_blocks:
                break
            block = f"{i:03d}-{sc}-s{k}"
            ports = PORTS[:]
            rng.shuffle(ports)
            mapping = dict(zip(ARMS, ports))
            plan.append({"block": block, "scenario": sc, "seed": k, "ports": mapping})
            json.dump(plan, open(os.path.join(args.out, "plan.json"), "w"), indent=1)
            if all((pathlib.Path(args.out) / block / a / "DONE").exists() for a in arms):
                continue
            left = wait_quota()
            sp = spend_so_far(args.out)
            if sp >= args.spend_pause:
                pathlib.Path(args.out, "STOP-SPEND").write_text(f"{sp:.2f}\n")
                log(f"spend ${sp:.2f} >= ${args.spend_pause}; stopping for the owner")
                return 3
            log(f"block {block} claude={left}% spend=${sp:.2f}")
            procs = {a: run_arm(a, block, sc, k, mapping[a], args, envf) for a in arms}
            for a, p in procs.items():
                if p is None:
                    continue
                rc = p.wait()
                d = pathlib.Path(args.out) / block / a
                (d / "EXIT").write_text(str(rc))
                if rc == 0 and (glob.glob(str(d / "tier3.json")) or glob.glob(str(d / "report.json"))):
                    (d / "DONE").write_text("ok\n")
                log(f"  {a} rc={rc}")
    finally:
        try:
            envf.unlink()
        except FileNotFoundError:
            pass
    return 0


if __name__ == "__main__":
    sys.exit(main())
