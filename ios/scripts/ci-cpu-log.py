#!/usr/bin/env python3
"""Who uses the runner's CPU while the iOS tests run (ios.yml): every 10 s one line
with the time (UTC), the load and the busiest processes, in percent of one CPU.
"sim:" is a process inside the simulator. XCTest's own spindump comes a minute
after a launch got stuck, and uses a third of the Mac itself.
    ci-cpu-log.py <seconds between lines> >> cpu.log"""
import collections
import os
import subprocess
import sys
import time


def snapshot():
    out = subprocess.run(["ps", "-Ao", "pid=,time=,comm="], capture_output=True, text=True).stdout
    procs = {}
    for line in out.splitlines():
        pid, cpu, path = line.split(None, 2)
        seconds = 0.0
        for part in cpu.split(":"):
            seconds = seconds * 60 + float(part)
        sim = "sim:" if "simruntime" in path or "CoreSimulator/Devices" in path else ""
        procs[pid, sim + os.path.basename(path)] = seconds
    return time.time(), procs


then, before = snapshot()
while True:
    time.sleep(float(sys.argv[1]))
    now, after = snapshot()
    used = collections.Counter()
    for key, seconds in after.items():
        used[key[1]] += seconds - before.get(key, 0)
    top = ", ".join(f"{name} {100 * s / (now - then):.0f}" for name, s in used.most_common(12))
    print(time.strftime("%H:%M:%S", time.gmtime(now)), f"load {os.getloadavg()[0]:.0f}:", top, flush=True)
    then, before = now, after
