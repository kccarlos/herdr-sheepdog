#!/usr/bin/env python3
"""Throwaway: seconds from the app's start to testmanagerd's news of it."""
import datetime, re, sys
f, *rest = sys.argv[1:]
ran = late = None
def ts(l): return datetime.datetime.strptime(l[:23], "%Y-%m-%d %H:%M:%S.%f")
for l in open(f, errors="replace"):
    m = re.search(r"\[app<com\.github\.kccarlos\.herdr-sheepdog-ios\(.*?:(\d+)\] reported to RB as running", l)
    if m and ran is None: ran, pid = ts(l), m[1]
    if ran and late is None and "testmanagerd" in l and "passing update" in l and re.search(rf"Sheepdog\.app .*pid: {pid} state: running", l):
        late = (ts(l) - ran).total_seconds()
i, cond, status, took, nopid = rest
print(f"LATE\t{i}\t{cond}\t{late if late is not None else 'none'}\texit {status}\ttook {took}\tno-pid {nopid}", flush=True)
