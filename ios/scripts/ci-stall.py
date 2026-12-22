#!/usr/bin/env python3
"""Throwaway. "bg": how late a thread of background priority runs (started with
taskpolicy -b, the priority of testmanagerd's thread). "who": CPU per process every 5 s."""
import collections, importlib.util, os, sys, time
mode, out = sys.argv[1:]
f = open(out, "a", buffering=1)
if mode == "bg":
    while True:
        t = time.time(); time.sleep(0.1)
        late = time.time() - t - 0.1
        x = sum(range(20000))
        f.write(f"{t:.2f} {late:.2f} {time.time() - t - 0.1 - late:.2f}\n")
spec = importlib.util.spec_from_file_location("cpu", os.path.join(os.path.dirname(__file__), "ci-snap.py"))
cpu = importlib.util.module_from_spec(spec); spec.loader.exec_module(cpu)
a, t = cpu.snap(), time.time()
while True:
    time.sleep(5)
    b, now = cpu.snap(), time.time()
    c = collections.Counter()
    for pid, (v, n) in b.items():
        old = a.get(pid); c[n] += v - (old[0] if old and old[1] == n else 0)
    f.write(f"{t:.1f} {now:.1f} {os.getloadavg()[0]:.0f} | " + "; ".join(f"{n}={v:.2f}" for n, v in c.most_common(25) if v > 0.02) + "\n")
    a, t = b, now
