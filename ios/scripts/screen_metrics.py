#!/usr/bin/env python3
"""Screen smoothness numbers from an xctrace XML export (standard library only).

Reads the displayed-surfaces-interval, hitches and OSSignpostIntervals tables
that ios/scripts/measure-screen.sh exports, and prints one Markdown table row
per app: fps, p50/p95 frame time, hitch ratio and the app's own signpost
latencies. Recipe: ios/docs/dev/screen-measurement.md.

Usage: screen_metrics.py [--phases] LABEL:PROCESS=EXPORT.xml[,EXPORT.xml...] [...]
(--phases: one row per phase of the scene, cut by the UI test's signposts)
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
# End messages Signposts.swift writes: the presented time and when the handler
# ran (both CACurrentMediaTime seconds), or DROPPED for an interval no present
# answered (drawing suspended).
PRESENTED = re.compile(r"presented (-?[\d.]+) now (-?[\d.]+)")
DROPPED = "dropped"
# Longer intervals are left out: no frame answered them for so long that they
# ended at an unrelated later frame (a tap that changed nothing).
CAP_MS = 1000
# The scene's phases: ScreenSceneUITests runs each in an XCTest activity named
# "SCENE phase <name>", which XCTest records as a signpost interval. (Signposts
# of the runner's own were lost in some all-process recordings; these were not.)
ACTIVITY = ("com.apple.dt.XCTest", "XCTestCaseActivity")
PHASE = re.compile(r"^SCENE phase (\w+)$")

Cell = namedtuple("Cell", "text fmt")


def load(path):
    """Returns {schema: [row]}, each row a {column mnemonic: Cell or None}.

    Cells are matched to columns by position, because a row names its cells by
    type (two "process" cells in OSSignpostIntervals). A ref="n" cell repeats
    the earlier cell with id="n"; <sentinel/> is a missing value. A signpost
    message (os-log-metadata) reads as the text of its parts, whose fmt may
    round and group the numbers.
    """
    tables, ids, raw, cols, rows = {}, {}, {}, [], None
    for _, el in ET.iterparse(path, events=("end",)):
        if el.tag == "schema":
            cols = [c.findtext("mnemonic") for c in el.findall("col")]
            rows = tables.setdefault(el.get("name"), [])
        elif el.tag == "row" and rows is not None:
            for sub in el.iter():
                if sub.get("id") is not None:
                    text = (sub.text or "").strip() or None
                    ids[sub.get("id")] = Cell(text, sub.get("fmt"))
                    raw[sub.get("id")] = sub.text or ""
            for sub in el.iter("os-log-metadata"):
                if sub.get("id") is not None and len(sub):
                    text = "".join(raw.get(p.get("ref") or p.get("id"), "") for p in sub)
                    ids[sub.get("id")] = Cell(text.strip() or None, sub.get("fmt"))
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


def phases(tables):
    """[(phase, (start ns, end ns))] of the scene, in the order they ran."""
    found = set()
    for r in tables.get("OSSignpostIntervals", []):
        if not (r.get("subsystem") and r.get("name") and (r["subsystem"].text, r["name"].text) == ACTIVITY):
            continue
        m = PHASE.match((r.get("start-message") or Cell(None, None)).text or "")
        if m:
            start = _num(r["start"])
            found.add((m.group(1), (start, start + _num(r["duration"]))))
    return sorted(found, key=lambda p: p[1][0])


def metrics(tables, process, window=None):
    """Numbers for one app (its process name) in an export, or in a window
    (start ns, end ns) of it: then only rows that start inside count, and
    rates are per second of the window."""
    def inside(r):
        return window is None or window[0] <= _num(r["start"]) < window[1]

    by_display = {}
    for r in tables.get("displayed-surfaces-interval", []):
        by_display.setdefault(r["display-name"].fmt if r["display-name"] else "", []).append(r)
    frames = [r for r in max(by_display.values(), key=len, default=[]) if inside(r)]
    starts = [_num(r["start"]) for r in frames]
    durs = [_num(r["duration"]) / 1e6 for r in frames]
    if window is not None:
        span_s = (window[1] - window[0]) / 1e9
    else:
        span_s = (max(_num(r["start"]) + _num(r["duration"]) for r in frames) - min(starts)) / 1e9 if frames else 0
    hitch_ms = sum(_num(r["duration"]) / 1e6 for r in tables.get("hitches", [])
                   if _proc(r.get("process")) == process and inside(r))

    def latencies(name):
        """(kept ms, count over CAP_MS, count dropped) for one interval name."""
        kept, capped, dropped = [], 0, 0
        for r in tables.get("OSSignpostIntervals", []):
            if not (r["subsystem"] and r["subsystem"].text == SUBSYSTEM and r["name"] and r["name"].text == name
                    and _proc(r.get("process")) == process and inside(r)):
                continue
            message = r.get("end-message")
            text = message.text if message and message.text else ""
            if text == DROPPED:
                dropped += 1
                continue
            ms = _num(r["duration"]) / 1e6
            m = PRESENTED.search(text)
            if m:
                # The signpost ended when the handler ran; the frame was on screen earlier.
                ms -= max(0.0, float(m.group(2)) - float(m.group(1))) * 1e3
            if ms > CAP_MS:
                capped += 1
            else:
                kept.append(ms)
        return kept, capped, dropped

    (touch, touch_capped, touch_dropped), (decode, decode_capped, decode_dropped) = latencies(TOUCH), latencies(DECODE)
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
        "touch_capped": touch_capped,
        "touch_dropped": touch_dropped,
        "decode_capped": decode_capped,
        "decode_dropped": decode_dropped,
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


def phase_rows(label, tables, process):
    """One (label, metrics) per scene phase, or one for the whole export."""
    found = phases(tables)
    if not found:
        return [(label, metrics(tables, process))]
    return [("%s %s" % (label, name), metrics(tables, process, window)) for name, window in found]


def main(argv):
    by_phase = bool(argv) and argv[0] == "--phases"
    argv = argv[1:] if by_phase else argv
    if not argv:
        sys.exit(__doc__)
    results = []
    for arg in argv:
        spec, _, paths = arg.partition("=")
        label, _, process = spec.partition(":")
        tables = {}
        for path in paths.split(","):
            tables.update(load(path))
        if by_phase:
            results.extend(phase_rows(label, tables, process or label))
        else:
            results.append((label, metrics(tables, process or label)))
    sys.stdout.write(table(results))
    for label, m in results:
        sys.stderr.write(left_out(label, m))


def left_out(label, m):
    """A note of the intervals left out of the latencies, or "" if none."""
    if not any(m[k] for k in ("touch_capped", "touch_dropped", "decode_capped", "decode_dropped")):
        return ""
    return "%s: left out %s: %d over %d ms, %d dropped; %s: %d over %d ms, %d dropped\n" % (
        label, TOUCH, m["touch_capped"], CAP_MS, m["touch_dropped"],
        DECODE, m["decode_capped"], CAP_MS, m["decode_dropped"])


if __name__ == "__main__":
    main(sys.argv[1:])
