#!/usr/bin/env python3
"""Report-only test timings and test waits for CI (dev/guides/ci.md).

  testreport.py xcresult <tests.json>... [--tests DIR] [--timings FILE] [--out JSON]
      each tests.json from: xcrun xcresulttool get test-results tests --path X.xcresult
  testreport.py go <go-test.json> [--root DIR] [--out JSON]
      from: go test -json ./...; prints the package lines and the failed tests' output
  testreport.py lint <dir>...
      sleeps and yield waits in *_test.go and */Tests/*.swift
  testreport.py timeouts <xcodebuild log> [<rerun log> <rerun exit status>]
      for ios/scripts/ci-xctest.sh: prints the -only-testing arguments of the tests
      stopped at their time allowance that may run once more (none: the failure
      stands); with the rerun's log, exits 0 only if each of them passed. Says what
      happened in a warning and the job summary.

The Markdown goes to $GITHUB_STEP_SUMMARY (stdout when unset). A test over its
budget (unit and Go 1 s, UI 60 s) is listed unless the line above its func
(attributes aside) has "// slow: <reason>"; a lint hit is a warning unless it
or the line above has "// slow:" or "// sleep-ok: <reason>", or it is the poll interval of a loop that
already ends on a state or a deadline (bounded_poll). Only timeouts can fail;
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


RERUN_MAX = 2  # more tests than this stopped in one run: a sick runner, not a stray hang
CASE_END = re.compile(r"^Test Case '-\[(\w+)\.(\w+) (\w+)\]' (passed|failed|skipped) \((\d+\.\d+) seconds\)")
CASE_START = re.compile(r"^Test Case '-\[\w+\.(\w+) (\w+)\]' started")
SUITE = re.compile(r"^Test Suite '(?:All|Selected) tests' (started|passed|failed) at ")
KILLED = re.compile(r"^Test Case '-\[(\w+)\.(\w+) (\w+)\]' exceeded execution time allowance of (\d+) minute")


def marked(lines, i, kinds=("slow",)):
    """Whether line i, or the line above it (attributes aside), carries a marker of one of kinds."""
    def has(line):
        m = MARK.search(line)
        return bool(m) and m.group(1) in kinds
    j = i - 1
    while j >= 0 and lines[j].strip().startswith("@"):
        j -= 1
    return has(lines[i]) or (j >= 0 and lines[j].lstrip().startswith("//") and has(lines[j]))


LOOP = re.compile(r"^\s*(?:\w+:\s*)?(for|while|repeat)\b")
# a func or closure between the wait and a loop: the loop does not poll with that wait
SCOPE = re.compile(r"\bfunc\b|\bin\s*$|\bTask(\.detached)?\s*[({<]|\bgo\s+func\b|\bDispatchQueue\b")
DEADLINE = re.compile(
    r"(?i)deadline|timeout|timedout|expire"
    r"|\b(?:Date\(\)|time\.Now\(\))\s*[<>]"
    r"|\btime\.Now\(\)\.(?:Before|After)\(|\btime\.Since\(|\.timeIntervalSince|\bContinuousClock\b")
STATE = re.compile(r"&&|\|\||!(?!=)|\bwhere\b")  # a condition besides the deadline
EXIT = re.compile(r"\b(?:break|return)\b")
FAIL = re.compile(r"Fatal|XCTFail|\bthrow\b|\bFail(?:Now)?\(|\bpanic\(")
OPEN_LOOP = re.compile(r"\bfor\s*$|\brepeat\b|\bwhile\s+true\b")


def code_of(line):
    return STRING.sub('""', line).split("//")[0]


def top_comma(text):
    depth = 0
    for ch in text:
        depth += (ch in "([") - (ch in ")]")
        if ch == "," and depth == 0:
            return True
    return False


def block_end(lines, j, p):
    """Index of the line that closes the "{" at column p of line j."""
    depth = 0
    for k in range(j, len(lines)):
        for ch in code_of(lines[k])[p if k == j else 0:]:
            depth += (ch == "{") - (ch == "}")
            if depth == 0:
                return k
    return len(lines) - 1


def enclosing(lines, i):
    """Innermost first: (header, first line, last line) of the blocks around line i, where
    header is the text before the block's "{" (back to the previous brace on that line)."""
    out, depth = [], 0
    for j in range(i - 1, -1, -1):
        code = code_of(lines[j])
        for p in range(len(code) - 1, -1, -1):
            if code[p] == "}":
                depth += 1
            elif code[p] == "{":
                if depth:
                    depth -= 1
                else:
                    head = code[:p]
                    if not LOOP.match(head):  # "} else {", "if x { for y {": the text since the last brace
                        head = head[max(head.rfind("{"), head.rfind("}")) + 1:]
                    out.append((head, j, block_end(lines, j, p)))
    return out


def bounded_poll(lines, i):
    """Whether the wait on line i is the poll interval of a loop that already ends on a state
    or a deadline, so it needs no "// sleep-ok". Conservative: the wait is the last statement
    of the innermost loop around it (no func or closure in between), or sits in the loop's
    own line; and the loop has a deadline or a timeout in its condition (with another
    condition, or a break or return in the body), or is open-ended ("for {", "repeat") with a
    deadline test and a break or return in the body, or counts up with a "where" state."""
    code = code_of(lines[i])
    first = min((m.start() for _, rx in WAITS for m in [rx.search(code)] if m), default=0)
    if SCOPE.search(code[:first]) and "{" in code[:first]:
        return False  # "go func() { time.Sleep(...) }": a closure of its own
    if LOOP.match(code):  # "while x, Date() < d { usleep }", or a Go for post statement
        head, body = code.split("{")[0], []
        if code.count("{") > code.count("}"):  # the body is on the next lines
            body = [code_of(l) for l in lines[i + 1:block_end(lines, i, code.rindex("{"))]]
    else:
        for head, a, z in enclosing(lines, i):
            if LOOP.match(head):
                break
            if SCOPE.search(code_of(lines[a])):
                return False
        else:
            return False
        if any(code_of(l).strip().strip("})") and not any(rx.search(code_of(l)) for _, rx in WAITS) for l in lines[i + 1:z]):
            return False  # more statements follow: a pause between steps, not a poll interval
        body = [code_of(l) for l in lines[a + 1:z]]
        if head.lstrip().startswith("repeat"):
            head += " " + code_of(lines[z])  # "} while cond"
    state = bool(STATE.search(head)) or top_comma(head)
    exits = any(EXIT.search(l) for l in body)
    if DEADLINE.search(head):
        return state or exits
    if re.search(r"\bin\s+[\w.]+\s*\.\.[<.]|;\s*\w+\s*<=?\s*\w+\s*;", head):  # a count cap
        return bool(re.search(r"\bwhere\b", head)) or exits
    deadline_in_body = any(DEADLINE.search(l) for l in body)
    if OPEN_LOOP.search(head.rstrip() + " "):
        return exits and deadline_in_body
    return deadline_in_body and (exits or any(FAIL.search(l) for l in body))  # "for !cond() { if past deadline { fail } ...


def exempt(lines, i, kinds=("slow", "sleep-ok")):
    """A marker on the line (or above), or a sleep that polls a loop which already ends."""
    return marked(lines, i, kinds) or bounded_poll(lines, i)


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
            notes = [c for n in [node] + reps for c in n.get("children", [])]
            name = bundle + "/" + node.get("nodeIdentifier", node.get("name", "")).removesuffix("()")
            tests[name] = {"kind": kind, "outcome": outcome, "runs": runs, "duration": round(sum(runs), 3),
                           "retried": outcome == "passed" and any(r.get("result") == "Failed" for r in reps),
                           "timed_out": any(c.get("name", "").startswith("Test exceeded execution time allowance") for c in notes)}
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
                     retried=old["retried"] or r["retried"], timed_out=old["timed_out"] or r["timed_out"])
        tests[n] = r


def add_rerun(tests, rerun):
    """Adds the one more run of the timed-out tests to their first run's tests: both runs stay,
    the second decides. A test the rerun has no pass for stays failed."""
    for n, r in rerun.items():
        old = tests.get(n, {"runs": [], "duration": 0.0})
        passed = r["outcome"] == "passed"
        tests[n] = dict(r, runs=old["runs"] + r["runs"], duration=round(old["duration"] + r["duration"], 3),
                        outcome="passed" if passed else "failed", retried=passed, timed_out=True)


def load_bundles(paths):
    """The tests of every <name>.tests.json, with <name>.rerun.tests.json folded into <name>'s first."""
    bundles, tests = {}, {}
    for p in paths:
        if not os.path.exists(p):
            continue
        try:
            with open(p) as f:
                bundles[p.removesuffix(".tests.json")] = xcresult_tests(json.load(f))
        except (OSError, ValueError) as e:
            print("::warning title=Test report::%s: %s" % (p, e))
    for b in [b for b in bundles if b.endswith(".rerun")]:
        add_rerun(bundles.setdefault(b.removesuffix(".rerun"), {}), bundles.pop(b))
    for b in bundles.values():
        merge(tests, b)
    return tests


def killed_tests(lines):
    """Bundle/Class/method -> {minutes, activity} of every test stopped at its time allowance;
    activity is the last lines before it and the error XCTest adds right after it. A test that still
    reached its end after the stop also has its measured time (seconds)."""
    kills, recent, last = {}, [], None
    for line in lines:
        m = KILLED.match(line)
        if m:
            last = "/".join(m.groups()[:3])
            kills[last] = {"minutes": int(m.group(4)), "activity": recent[-6:]}
        elif line.startswith("Test Case "):
            recent, m = [], CASE_END.match(line)
            if m and "/".join(m.groups()[:3]) == last:
                kills[last]["seconds"] = float(m.group(5))
        elif last and " error: -[%s.%s %s]" % tuple(last.split("/")) in line:
            kills[last]["activity"].append(line.strip()[:200])
        elif re.match(r"\s+t = +\d", line) or " error: -[" in line:
            recent.append(line.strip()[:200])
    return kills


def rerun_refusal(lines, kills):
    """Why the killed tests do not run again, or "". A test that started more than once had its retry
    (after a runner restart the second try says "Iteration 1" again). The log must show that the run
    went on to its end after the last stop, or tests that never ran would go unnoticed. xcodebuild's "Failing tests:" lists a test once for each different failure, so one that is there
    twice also failed by itself before the stop."""
    failing = []
    if "Failing tests:" in lines:
        for line in lines[len(lines) - lines[::-1].index("Failing tests:"):]:
            if not line.startswith("\t"):
                break
            failing.append(line.strip().removesuffix("()"))
    if not failing:
        return "xcodebuild lists no failing tests, so the run itself failed"
    killed = [".".join(n.split("/")[1:]) for n in kills]
    starts = [".".join(m.groups()) for m in map(CASE_START.match, lines) if m]
    suites = [m.group(1) for m in map(SUITE.match, lines[max(i for i, l in enumerate(lines) if KILLED.match(l)):]) if m]
    if not suites or suites[-1] == "started":
        return "the run did not reach its end after the timeout, so some tests may not have run"
    others = sorted({f for f in failing if f not in killed or starts.count(f) > 1 or failing.count(f) > 1})
    if others or len(failing) != len(killed):
        return "the run has failures besides the timeouts: " + (", ".join(others) or "see its log")
    if len(killed) > RERUN_MAX:
        return "%d tests timed out, more than %d, which points at a sick runner" % (len(killed), RERUN_MAX)
    return ""


def second_tries(kills, lines, status):
    """name -> (passed, what happened) for each killed test in the rerun's log. A skip is no pass
    (xcodebuild exits 0 for it), and neither is a pass in a run that failed."""
    again = killed_tests(lines)
    ends = {"/".join(m.groups()[:3]): m.groups()[3:] for m in map(CASE_END.match, lines) if m}
    out = {}
    for n in kills:
        word, seconds = ends.get(n, ("did not run", None))
        what = word + (" in %.0f s" % float(seconds) if seconds else "")
        if n in again:
            word, what = "killed", "timed out again (%d min)" % again[n]["minutes"]
        elif word == "passed" and status:
            word, what = "failed", what + ", but xcodebuild failed (exit %d)" % status
        out[n] = (word == "passed", what)
    return out


def timeout_report(kills, log, refusal="", tries=None, rerun_log=""):
    """(warnings, Markdown) on the killed tests of one run."""
    where = lambda p: "`results/%s` and `%s.xcresult`" % (os.path.basename(p), os.path.basename(p).removesuffix(".log"))
    artifact = "ios-test-results-" + os.environ.get("JOB_NAME", "<job>")
    second = lambda n: tries[n][1] if tries else "not run again"
    warnings = ["%s was stopped at its %d-minute time allowance; second try: %s. First try: results/%s in the artifact %s"
                % (n, k["minutes"], second(n), os.path.basename(log), artifact) for n, k in kills.items()]
    if refusal:
        warnings = ["%s: stopped at the time allowance and not run again: %s" % (", ".join(kills), refusal)]
    md = ["### Timed-out tests (%s)" % os.path.basename(log).removesuffix(".log"), ""]
    first = lambda k: "timed out" + (" (ended after %.0f s)" % k["seconds"] if "seconds" in k else "")
    md += table(["| %s | %d min | %s | %s |" % (n, k["minutes"], first(k), second(n)) for n, k in kills.items()],
                "| test | allowance | first try | second try |")
    md += ["", "Not run again: %s." % refusal] if refusal else []
    md += ["", "First try: %s in the artifact `%s`." % (where(log), artifact) + (" Second try: %s." % where(rerun_log) if tries else "")]
    for n, k in kills.items():
        md += ["", "Last activity of `%s` before it was stopped:" % n, "", "```"] + (k["activity"] or ["(none logged)"]) + ["```"]
    return warnings, md


def cmd_timeouts(log, rerun_log=None, status="0"):
    lines = read_lines(log)
    kills = killed_tests(lines)
    if not kills:
        return 1
    refusal, tries = rerun_refusal(lines, kills), None
    if not refusal and not rerun_log:
        print(" ".join("-only-testing:" + n for n in kills))
        return 0
    if not refusal:
        tries = second_tries(kills, read_lines(rerun_log) if os.path.exists(rerun_log) else [], int(status))
    warnings, md = timeout_report(kills, log, refusal, tries, rerun_log)
    for w in warnings:  # stdout is the arguments
        print("::warning title=Timed-out test::" + w, file=sys.stderr)
    with open(os.environ.get("GITHUB_STEP_SUMMARY") or "/dev/stderr", "a") as f:
        f.write("\n".join(md) + "\n\n")
    return 0 if tries and all(ok for ok, _ in tries.values()) else 1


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
    """The passed tests whose slowest run is over their budget and that have no // slow: marker, slowest
    first; not a timed-out one, whose time is its allowance."""
    over = [n for n, r in tests.items() if r["outcome"] == "passed" and not r.get("timed_out") and max(r["runs"]) > BUDGET[r["kind"]] and n not in slow]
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
        md += ["", "**Passed only on a retry** (%d)" % len(retried), ""] + ["- `%s`%s" % (n, " (timed out first)" if ran[n].get("timed_out") else "") for n in retried]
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
                if rx.search(code) and not exempt(lines, i):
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
    if cmd == "timeouts" and len(args) in (1, 3):
        sys.exit(cmd_timeouts(*args))
    out, root = option(args, "--out"), option(args, "--root", ".")
    tests_dir, timing_file = option(args, "--tests"), option(args, "--timings")
    if cmd == "xcresult":
        tests = load_bundles(args)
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
