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

