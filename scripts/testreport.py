#!/usr/bin/env python3
"""Report-only test timings and test waits for CI (docs/dev/development.md, CI/CD).

  testreport.py xcresult <tests.json>... [--tests DIR] [--timings FILE] [--out JSON]
      each tests.json from: xcrun xcresulttool get test-results tests --path X.xcresult
  testreport.py go <go-test.json> [--root DIR] [--out JSON]
      from: go test -json ./...; prints the package lines and the failed tests' output
  testreport.py lint <dir>...
      sleeps and yield waits in *_test.go and */Tests/*.swift

The Markdown goes to $GITHUB_STEP_SUMMARY (stdout when unset). A test over its
budget (unit and Go 1 s, UI 60 s) is listed unless the line above its func
(attributes aside) has "// slow: <reason>"; a lint hit is a warning unless it
or the line above has "// slow:" or "// sleep-ok: <reason>". Nothing fails here;
scripts/testgate.py fails pull requests on part of it.
Tests: python3 -I -m unittest discover -s scripts -p 'testreport_test.py'
"""
import json, os, re, sys

BUDGET = {"unit": 1.0, "ui": 60.0, "go": 1.0}
STRING = re.compile(r'"(?:\\.|[^"\\])*"')
MARK = re.compile(r"//\s*(slow|sleep-ok):\s*\S")
WAITS = [
    ("sleep", re.compile(r"\bTask\.sleep\b|\busleep\(|\bThread\.sleep\b|(?<![\w.])(?<!func )sleep\(|\btime\.Sleep\(|\bRunLoop\.(current|main)\.run\b")),
    ("yield", re.compile(r"\bTask\.yield\(|\bruntime\.Gosched\(")),
]


def marked(lines, i, kinds=("slow",)):
    """Whether line i, or the line above it (attributes aside), carries a marker of one of kinds."""
    def has(line):
        m = MARK.search(line)
        return bool(m) and m.group(1) in kinds
    j = i - 1
    while j >= 0 and lines[j].strip().startswith("@"):
        j -= 1
    return has(lines[i]) or (j >= 0 and lines[j].lstrip().startswith("//") and has(lines[j]))


def source_files(roots, want):
    for root in roots:
        for d, dirs, files in os.walk(root):
            dirs[:] = [x for x in dirs if x not in (".git", "testdata", "Vendor", "vendor", "node_modules")]
            for f in files:
                p = os.path.join(d, f)
                if want(p):
                    yield p


def read_lines(path):
    with open(path, encoding="utf-8", errors="replace") as f:
        return f.read().splitlines()


def slow_funcs(roots, want, pattern, key):
    """The test funcs whose declaration has "// slow:" above it, as key(path, name)."""
    slow = set()
    for p in source_files(roots, want):
        lines = read_lines(p)
        for i, line in enumerate(lines):
            m = pattern.search(line)
            if m and marked(lines, i):
                slow.add(key(p, m.group(1)))
    return slow


def xcresult_tests(doc):
    """name -> record for every test case in one xcresulttool tests document."""
    tests = {}
    def walk(node, bundle, kind):
        t = node.get("nodeType")
        if t in ("Unit test bundle", "UI test bundle"):
            bundle, kind = node.get("name", ""), "ui" if t.startswith("UI") else "unit"
        if t == "Test Case":
            reps = [c for c in node.get("children", []) if c.get("nodeType") == "Repetition"]
            # A case's own duration is the mean of its runs; keep each run.
            runs = [r.get("durationInSeconds", 0.0) for r in reps] or [node.get("durationInSeconds", 0.0)]
            outcome = node.get("result", "").lower()
            name = bundle + "/" + node.get("nodeIdentifier", node.get("name", "")).removesuffix("()")
            tests[name] = {"kind": kind, "outcome": outcome, "runs": runs, "duration": round(sum(runs), 3),
                           "retried": outcome == "passed" and any(r.get("result") == "Failed" for r in reps)}
            return
        for c in node.get("children", []):
            walk(c, bundle, kind)
    for n in doc.get("testNodes", []):
        walk(n, "", "unit")
    return tests


def merge(tests, more):
    """Adds a result bundle's tests; a test run in two (the changed tests' repeat) keeps all its runs."""
    for n, r in more.items():
        old = tests.get(n)
        if old and old["outcome"] != "skipped":
            r = dict(r, runs=old["runs"] + r["runs"], duration=round(old["duration"] + r["duration"], 3),
                     outcome="failed" if "failed" in (old["outcome"], r["outcome"]) else r["outcome"],
                     retried=old["retried"] or r["retried"])
        tests[n] = r


def go_tests(lines, module, emit=print):
    """(tests, packages) from go test -json lines; emits the usual go test output."""
    tests, pkgs, out, done = {}, {}, {}, set()
    for raw in lines:
        try:
            e = json.loads(raw)
        except ValueError:
            emit(raw.rstrip("\n"))
            continue
        if not isinstance(e, dict):
            continue
        act, pkg, test = e.get("Action"), e.get("Package") or e.get("ImportPath", ""), e.get("Test")
        rel = pkg.removeprefix(module).lstrip("/") or "."
        if act in ("output", "build-output"):
            if test:
                out.setdefault((pkg, test.split("/")[0]), []).append(e.get("Output", ""))
            else:
                emit(e.get("Output", "").rstrip("\n"))
        elif act in ("pass", "fail", "skip"):
            rec = {"kind": "go", "outcome": {"pass": "passed", "fail": "failed", "skip": "skipped"}[act],
                   "duration": e.get("Elapsed", 0.0), "retried": False}
            rec["runs"] = [rec["duration"]]
            if not test:
                pkgs[rel] = rec
                # A test the binary never finished (killed, timed out): its output.
                for (p, t), lines_ in out.items():
                    if p == pkg and act == "fail" and (p, t) not in done:
                        emit("".join(lines_).rstrip("\n"))
            elif "/" not in test:
                tests[rel + "." + test] = rec
                done.add((pkg, test))
                if act == "fail":
                    emit("".join(out.get((pkg, test), [])).rstrip("\n"))
    return tests, pkgs


def table(rows, head):
    return [head, "|" + "---|" * (head.count("|") - 1)] + rows


def over_budget(tests, slow):
    """The passed tests whose slowest run is over their budget and that have no // slow: marker, slowest first."""
    over = [n for n, r in tests.items() if r["outcome"] == "passed" and max(r["runs"]) > BUDGET[r["kind"]] and n not in slow]
    return sorted(over, key=lambda n: -max(tests[n]["runs"]))


def swift_slow(tests_dir, names):
    """The names (Bundle/Class/testMethod) marked // slow: above their func in their class, or in
    any class for an inherited test (one its own class does not declare)."""
    decl, slow = set(), set()
    class_rx = re.compile(r"^\s*(?:(?:final|public|private|internal|open)\s+)*(?:class|extension)\s+(\w+)")
    func_rx = re.compile(r"\bfunc\s+(test\w*)\s*\(")
    for p in source_files([tests_dir] if tests_dir else [], lambda p: p.endswith(".swift")):
        lines, cls = read_lines(p), ""
        for i, line in enumerate(lines):
            c, f = class_rx.search(line), func_rx.search(line)
            cls = c.group(1) if c else cls
            if f:
                decl.add((cls, f.group(1)))
                if marked(lines, i):
                    slow.add((cls, f.group(1)))
    def is_slow(name):
        key = tuple(name.split("/")[-2:])
        return key in slow if key in decl else any(m == key[1] for _, m in slow)
    return {n for n in names if is_slow(n)}


def go_slow(root):
    """dir.TestName for every Go test marked // slow:, dir relative to root."""
    return slow_funcs([root], lambda p: p.endswith("_test.go"), re.compile(r"^func\s+(Test\w*)\s*\("),
                      lambda p, n: os.path.relpath(os.path.dirname(p), root) + "." + n)


def report(title, tests, slow, extra=(), retries=True):
    ran = {n: r for n, r in tests.items() if r["outcome"] != "skipped"}
    md = ["### " + title, "", "%d tests ran, %.0f s in tests." % (len(ran), sum(r["duration"] for r in ran.values()))]
    md += list(extra)
    top = sorted(ran.items(), key=lambda kv: -kv[1]["duration"])[:20]
    md += ["", "**Slowest 20**", ""] + table(["| %.1f s | %s | %s |" % (r["duration"], r["outcome"], n) for n, r in top],
                                            "| time (all runs) | outcome | test |")
    retried = sorted(n for n, r in ran.items() if r["retried"])
    if retries:
        md += ["", "**Passed only on a retry** (%d)" % len(retried), ""] + ["- `%s`" % n for n in retried]
    over = over_budget(ran, slow)
    md += ["", "**Over budget** (%d; unit and Go 1 s, UI 60 s; a `// slow: <reason>` line above the func exempts it)" % len(over), ""]
    md += ["- %.1f s `%s`" % (max(ran[n]["runs"]), n) for n in over]
    return md


def timings(path):
    t = {}
    for line in read_lines(path) if path and os.path.exists(path) else []:
        *label, ts = line.split() or ["?"]
        if ts.isdigit():
            t.setdefault(" ".join(label), int(ts))
    start = t.get("first test") or t.get("fixture daemons up") or t.get("simulator booted")
    parts = []
    if "build done" in t:
        parts.append("build (this job) %d s" % (t["build done"] - t["job start"]))
    if "build unpacked" in t:
        parts.append("build unpacked after %d s (simulator boot included)" % (t["build unpacked"] - t["job start"]))
    if start and "tests done" in t:
        parts.append("tests %d s" % (t["tests done"] - start))
    return ["Job time: " + ", ".join(parts) + "."] if parts else []


def lint(roots):
    want = lambda p: p.endswith("_test.go") or (p.endswith(".swift") and "/Tests/" in p)
    hits = []
    for p in sorted(source_files(roots, want)):
        lines = read_lines(p)
        for i, line in enumerate(lines):
            code = STRING.sub('""', line).split("//")[0]
            for kind, rx in WAITS:
                if rx.search(code) and not marked(lines, i, ("slow", "sleep-ok")):
                    hits.append((kind, p.removeprefix("./"), i + 1, line.strip()))
    return hits


def lint_report(hits):
    """Annotations (GitHub shows the first few) and the full list for the job summary."""
    for kind, p, n, _ in hits:
        print("::warning file=%s,line=%d,title=Test wait (%s)::wait for a lasting state with a timeout, or mark it // sleep-ok: <reason>" % (p, n, kind))
    md = ["### Waits in tests (report only)", ""]
    for kind, _ in WAITS:
        md.append("- %s: %d" % (kind, sum(1 for h in hits if h[0] == kind)))
    per = {}
    for h in hits:
        per[h[1]] = per.get(h[1], 0) + 1
    md += ["", "<details><summary>%d hits in %d files</summary>" % (len(hits), len(per)), ""]
    md += ["- %d `%s`" % (c, f) for f, c in sorted(per.items(), key=lambda kv: -kv[1])]
    md += [""] + ["- `%s:%d` %s: `%s`" % (p, n, k, t[:100]) for k, p, n, t in hits] + ["", "</details>"]
    return md


def option(args, name, default=None):
    if name in args:
        i = args.index(name)
        value = args[i + 1]
        del args[i:i + 2]
        return value
    return default


def main(argv):
    cmd, args = argv[0], argv[1:]
    out, root = option(args, "--out"), option(args, "--root", ".")
    tests_dir, timing_file = option(args, "--tests"), option(args, "--timings")
    if cmd == "xcresult":
        tests = {}
        for p in args:
            if not os.path.exists(p):
                continue
            try:
                with open(p) as f:
                    merge(tests, xcresult_tests(json.load(f)))
            except (OSError, ValueError) as e:
                print("::warning title=Test report::%s: %s" % (p, e))
        md = report("Test times", tests, swift_slow(tests_dir, tests), timings(timing_file))
    elif cmd == "go":
        gomod = os.path.join(root, "go.mod")
        module = next((l.split()[1] for l in read_lines(gomod) if l.startswith("module ")), "") if os.path.exists(gomod) else ""
        with open(args[0], encoding="utf-8", errors="replace") as f:
            tests, pkgs = go_tests(f, module)
        md = report("Go test times (-race)", tests, go_slow(root), retries=False)
        top = sorted(pkgs.items(), key=lambda kv: -kv[1]["duration"])[:20]
        md += ["", "**Slowest 20 packages**", ""] + table(["| %.1f s | %s |" % (r["duration"], n) for n, r in top], "| time | package |")
    elif cmd == "lint":
        md = lint_report(lint(args or ["."]))
    else:
        sys.exit(__doc__)
    if out and tests:
        with open(out, "w") as f:
            json.dump(tests, f, indent=1, sort_keys=True)
    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    with open(summary, "a") if summary else sys.stdout as f:
        f.write("\n".join(md) + "\n\n")


if __name__ == "__main__":
    main(sys.argv[1:] or ["help"])
