#!/usr/bin/env python3
"""Screen smoothness numbers from an xctrace XML export (standard library only).

Reads the displayed-surfaces-interval, hitches and OSSignpostIntervals tables
that ios/scripts/measure-screen.sh exports, and prints one Markdown table row
per app: fps, p50/p95 frame time, hitch ratio and the app's own signpost
latencies. Recipe: ios/docs/dev/screen-measurement.md.

Usage: screen_metrics.py LABEL:PROCESS=EXPORT.xml[,EXPORT.xml...] [...]
(one file per table: xctrace exports only the first table an XPath matches)
"""
import math
import re
import sys
import xml.etree.ElementTree as ET
from collections import namedtuple

# Must match ios/Sources/Sheepdog/Signposts.swift (a test checks it).
SUBSYSTEM = "com.github.kccarlos.herdr-sheepdog-ios.screen"
TOUCH = "TouchToFrame"
DECODE = "FrameDecodeToPresent"

Cell = namedtuple("Cell", "text fmt")


def load(path):
    """Returns {schema: [row]}, each row a {column mnemonic: Cell or None}.

    Cells are matched to columns by position, because a row names its cells by
    type (two "process" cells in OSSignpostIntervals). A ref="n" cell repeats
    the earlier cell with id="n"; <sentinel/> is a missing value.
    """
    tables, ids, cols, rows = {}, {}, [], None
    for _, el in ET.iterparse(path, events=("end",)):
        if el.tag == "schema":
            cols = [c.findtext("mnemonic") for c in el.findall("col")]
            rows = tables.setdefault(el.get("name"), [])
        elif el.tag == "row" and rows is not None:
            for sub in el.iter():
                if sub.get("id") is not None:
                    text = (sub.text or "").strip() or None
                    ids[sub.get("id")] = Cell(text, sub.get("fmt"))
            cells = [None if c.tag == "sentinel" else ids.get(c.get("ref") or c.get("id")) for c in el]
            rows.append(dict(zip(cols, cells)))
            el.clear()
    return tables


def _num(cell):
    return int(cell.text) if cell and cell.text else 0


def _proc(cell):
    return re.sub(r" \(\d+\)$", "", cell.fmt or "") if cell else ""


def _pct(values, p):
    if not values:
        return None
    s = sorted(values)
    return s[max(0, math.ceil(p * len(s)) - 1)]


def metrics(tables, process):
    """Numbers for one app (its process name) in an export."""
    by_display = {}
    for r in tables.get("displayed-surfaces-interval", []):
        by_display.setdefault(r["display-name"].fmt if r["display-name"] else "", []).append(r)
    frames = max(by_display.values(), key=len, default=[])
    starts = [_num(r["start"]) for r in frames]
    durs = [_num(r["duration"]) / 1e6 for r in frames]
    span_s = (max(_num(r["start"]) + _num(r["duration"]) for r in frames) - min(starts)) / 1e9 if frames else 0
    hitch_ms = sum(_num(r["duration"]) / 1e6 for r in tables.get("hitches", []) if _proc(r.get("process")) == process)

    def latencies(name):
        return [_num(r["duration"]) / 1e6 for r in tables.get("OSSignpostIntervals", [])
                if r["subsystem"] and r["subsystem"].text == SUBSYSTEM and r["name"] and r["name"].text == name
                and _proc(r.get("process")) == process]

    touch, decode = latencies(TOUCH), latencies(DECODE)
    return {
        "frames": len(frames),
        "fps": len(frames) / span_s if span_s else None,
        "frame_p50_ms": _pct(durs, 0.5),
        "frame_p95_ms": _pct(durs, 0.95),
        "hitch_ms_per_s": hitch_ms / span_s if span_s and "hitches" in tables else None,
        "touch_p50_ms": _pct(touch, 0.5),
        "touch_p95_ms": _pct(touch, 0.95),
        "decode_p50_ms": _pct(decode, 0.5),
        "decode_p95_ms": _pct(decode, 0.95),
    }


COLUMNS = [("fps", "fps"), ("frame p50 ms", "frame_p50_ms"), ("frame p95 ms", "frame_p95_ms"),
           ("hitch ms/s", "hitch_ms_per_s"), ("touch→photon p50 ms", "touch_p50_ms"),
           ("touch→photon p95 ms", "touch_p95_ms"), ("decode→present p50 ms", "decode_p50_ms"),
           ("decode→present p95 ms", "decode_p95_ms")]


def table(results):
    """A Markdown table, one row per (label, metrics)."""
    lines = ["| App | " + " | ".join(h for h, _ in COLUMNS) + " |", "|---" * (len(COLUMNS) + 1) + "|"]
    for label, m in results:
        cells = ["n/a" if m[k] is None else "%.1f" % m[k] for _, k in COLUMNS]
        lines.append("| %s | %s |" % (label, " | ".join(cells)))
    return "\n".join(lines) + "\n"


def main(argv):
    if not argv:
        sys.exit(__doc__)
    results = []
    for arg in argv:
        spec, _, paths = arg.partition("=")
        label, _, process = spec.partition(":")
        tables = {}
        for path in paths.split(","):
            tables.update(load(path))
        results.append((label, metrics(tables, process or label)))
    sys.stdout.write(table(results))


if __name__ == "__main__":
    main(sys.argv[1:])
