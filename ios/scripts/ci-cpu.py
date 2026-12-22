#!/usr/bin/env python3
"""Throwaway: CPU seconds per process over a window, from two ps snapshots."""
import collections, os, subprocess, sys, time

def snap():
    out = subprocess.run(["ps", "-Ao", "pid=,time=,comm="], capture_output=True, text=True).stdout
    p = {}
    for line in out.splitlines():
        a = line.split(None, 2)
        if len(a) < 3: continue
        m, s = a[1].rsplit(":", 1)
        h = 0
        if ":" in m: h, m = m.split(":")
        sim = "sim:" if "simruntime" in a[2] or "CoreSimulator/Devices" in a[2] else ""
        p[a[0]] = (int(h) * 3600 + int(m) * 60 + float(s), sim + os.path.basename(a[2]))
    return p

def idle():
    out = subprocess.run(["top", "-l", "2", "-n", "0", "-s", "3"], capture_output=True, text=True).stdout
    return [l for l in out.splitlines() if l.startswith("CPU usage")][-1]

label, secs = sys.argv[1], int(sys.argv[2])
a, t = snap(), time.time()
time.sleep(secs)
b, dt = snap(), time.time() - t
c = collections.Counter()
for pid, (cpu, name) in b.items():
    old = a.get(pid)
    c[name] += cpu - (old[0] if old and old[1] == name else 0)
print(f"## {label}: {dt:.0f} s, all {100*sum(c.values())/dt:.0f}% of 300%, load {os.getloadavg()[0]:.0f}, {idle()}")
print("   " + ", ".join(f"{n} {100*v/dt:.0f}%" for n, v in c.most_common(16)), flush=True)
