#!/usr/bin/env python3
"""Test-quality gates for pull requests (dev/guides/ci.md, Test gates).

  testgate.py touched <base>          the test funcs this branch adds or changes
                                      (Go dir.TestName, Swift Bundle/Class/method)
  testgate.py waits <base>            fails on a sleep added to test code
  testgate.py uitests <base>          fails on a new UI test func without "// ui-only: <reason>"
  testgate.py go <base> [count]       runs the changed Go tests count times (10)
                                      with -race; fails on a failure or a median
                                      over 1 s
  testgate.py pick <xcodebuild log>...  (env TOUCHED, IPHONE_TESTS, IPAD_TESTS)
                                      the -only-testing arguments of the changed tests
                                      to run again in this job, within its time budget
  testgate.py ios <artifacts> <ios/Tests>   (env MATRIX, TOUCHED: the plan job's)
                                      fails on an iOS retry pass, a pass only in a
                                      later attempt, and a changed test over budget

<base> is diffed as <base>...HEAD (committed changes only). An added line with a
sleep passes when it or the comment line above has "// sleep-ok: <reason>"; a test
over budget passes with "// slow: <reason>" above its func. A new test func in
SheepdogUITests (not in an opt-in screenshot or recording class) passes with
"// ui-only: <reason>" above it. Each marker added is listed. Tests: python3 -I -m unittest discover -s scripts -p 'testgate_test.py'
"""
import json, os, re, statistics, subprocess, sys

import testreport as tr

HUNK = re.compile(r"^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@")
GO_FUNC = re.compile(r"^func\s+(Test\w*)\s*\(")
SWIFT_FUNC = re.compile(r"^(\s*)(?:[@\w]+\s+)*func\s+(test\w*)\s*\(")
ADDED_MARK = re.compile(r"//\s*(slow|sleep-ok):\s*\S.*")
UI_ONLY = re.compile(r"//\s*ui-only:\s*\S.*")
UI_DIR = "ios/Tests/SheepdogUITests/"
OPT_IN = re.compile(r"Screenshots|Recording")  # opt-in classes: not tests of behaviour


def is_test_file(p):
    if any(d in p.split("/") for d in ("testdata", "Vendor", "vendor", "node_modules")):
        return False
    return p.endswith("_test.go") or (p.endswith(".swift") and p.startswith("ios/Tests/"))


def parse_diff(text):
    """path -> (added line numbers, lines after which lines were deleted), for test files."""
    out, path, prev = {}, None, ""
    for line in text.splitlines():
        header, prev = prev.startswith("--- "), line
        if header and line.startswith("+++ "):
            p = line[4:].removeprefix("b/")
            path = p if p != "/dev/null" and is_test_file(p) else None
            if path:
                out[path] = (set(), set())
        elif path and line.startswith("@@"):
            m = HUNK.match(line)
            start, count = int(m.group(1)), int(m.group(2) or 1)
            if count:
                out[path][0].update(range(start, start + count))
            else:
                out[path][1].add(start)
    return out


def funcs(path, lines):
    """(name, first line, last line), 1-based, for every test func; the first line
    takes in the comments and attributes right above it."""
    found, classes = [], []
    bundle = path.split("/")[2] if path.startswith("ios/Tests/") else ""
    for i, line in enumerate(lines):
        if path.endswith(".go"):
            m, indent = GO_FUNC.match(line), ""
            name = m and (os.path.dirname(path) or ".") + "." + m.group(1)
        else:
            c = re.match(r"^(\s*)(?:(?:@\w+|final|public|private|fileprivate|internal|open)\s+)*(?:class|extension)\s+(\w+)", line)
            if c:  # the enclosing class is the nearest one indented less
                classes = [k for k in classes if len(k[0]) < len(c.group(1))] + [c.groups()]
            m = SWIFT_FUNC.match(line)
            indent = m and m.group(1)
            # XCTest runs the methods of a top-level class, not of one nested in it.
            cls = m and next((k for k in reversed(classes) if len(k[0]) < len(indent)), ("?", ""))
            m = m if m and cls[0] == "" else None
            name = m and "%s/%s/%s" % (bundle, cls[1], m.group(2))
        if not m:
            continue
        end = next((j for j in range(i + 1, len(lines)) if lines[j].rstrip() == indent + "}"), len(lines) - 1)
        first = i
        while first > 0 and lines[first - 1].strip().startswith(("//", "@")):
            first -= 1
        found.append((name, first + 1, end + 1, i + 1))
    return found


def touched(changes, read):
    """The test funcs with an added line, or a deleted one inside them, in order."""
    names = []
    for path, (added, deleted) in sorted(changes.items()):
        for name, a, b, _ in funcs(path, read(path)):
            if any(a <= n <= b for n in added) or any(a <= n < b for n in deleted):
                names.append(name)
    return names


def wait_hits(changes, read):
    """(path, line, text) of every unmarked sleep on an added line, and the markers added."""
    hits, marks = [], []
    for path, (added, _) in sorted(changes.items()):
        lines = read(path)
        for n in sorted(added):
            line = lines[n - 1]
            m = ADDED_MARK.search(line)
            if m:
                marks.append((path, n, m.group(0)))
            code = tr.STRING.sub('""', line).split("//")[0]
            if tr.WAITS[0][1].search(code) and not tr.exempt(lines, n - 1):
                hits.append((path, n, line.strip()))
    return hits, marks


def new_ui_tests(changes, read, read_base):
    """(name, line, marker or None) of every UI test func the head adds (its name is not in
    the base file), outside the opt-in screenshot and recording classes."""
    out = []
    for path, (added, _) in sorted(changes.items()):
        if not path.startswith(UI_DIR):
            continue
        lines = read(path)
        old = {f[0] for f in funcs(path, read_base(path))}
        for name, first, end, line in funcs(path, lines):
            if name in old or OPT_IN.search(name.split("/")[1]) or not any(first <= n <= end for n in added):
                continue
            mark = next((m.group(0) for s in lines[max(first - 2, 0):line] if (m := UI_ONLY.search(s))), None)
            out.append((path, line, name, mark))
    return out


def over_budget(tests, slow):
    """The changed tests run more than once whose median run is over budget, unmarked (a timed-out
    one's time is its allowance, and the retry gate has it)."""
    return sorted(n for n, r in tests.items() if len(r["runs"]) > 1 and n not in slow and not r.get("timed_out")
                  and statistics.median(r["runs"]) > tr.BUDGET[r["kind"]])


def git_changes(base):
    diff = subprocess.run(["git", "diff", "-U0", "--no-color", "--no-ext-diff", base + "...HEAD"],
                          check=True, capture_output=True, text=True).stdout
    return parse_diff(diff)


def read_head(path):
    return subprocess.run(["git", "show", "HEAD:" + path], check=True, capture_output=True,
                          text=True).stdout.splitlines()


def summary(md):
    path = os.environ.get("GITHUB_STEP_SUMMARY")
    with open(path, "a") if path else sys.stdout as f:
        f.write("\n".join(md) + "\n\n")


def list_marks(marks):
    for p, n, m in marks:
        print("::notice file=%s,line=%d,title=Marker added::%s" % (p, n, m))
    return ["**Markers added** (%d)" % len(marks), ""] + ["- `%s:%d` %s" % m for m in marks]


def read_at(base):
    def read(path):
        r = subprocess.run(["git", "show", base + ":" + path], capture_output=True, text=True)
        return r.stdout.splitlines() if r.returncode == 0 else []  # a new file: all its tests are new
    return read


def cmd_uitests(base):
    new = new_ui_tests(git_changes(base), read_head, read_at(base))
    missing = [t for t in new if not t[3]]
    for p, n, name, _ in missing:
        print("::error file=%s,line=%d,title=New UI test without a reason::%s: say why a unit test "
              "cannot catch it: // ui-only: <system, gesture, navigation or layout at a real size>" % (p, n, name))
    summary(["### New UI tests without a reason: %d" % len(missing), ""] + ["- `%s:%d` %s" % t[:3] for t in missing] + [""]
            + list_marks([(p, n, m) for p, n, _, m in new if m]))
    return 1 if missing else 0


def cmd_waits(base):
    hits, marks = wait_hits(git_changes(base), read_head)
    for p, n, t in hits:
        print("::error file=%s,line=%d,title=Sleep added to a test::%s: wait for a lasting state "
              "with a timeout (or a fake clock), or mark it // sleep-ok: <reason>" % (p, n, t))
    summary(["### Sleeps added to tests: %d" % len(hits), ""] + ["- `%s:%d` `%s`" % h for h in hits] + [""] + list_marks(marks))
    return 1 if hits else 0


def go_runs(lines):
    """(package, TestName) -> run times, from go test -json (top-level tests)."""
    tests = {}
    for raw in lines:
        try:
            e = json.loads(raw)
        except ValueError:
            continue
        if isinstance(e, dict) and e.get("Test") and "/" not in e["Test"] and e.get("Action") in ("pass", "fail"):
            tests.setdefault((e["Package"], e["Test"]), []).append(e.get("Elapsed", 0.0))
    return tests


def go_test(names, count):
    """Runs the named tests count times with -race: (exit status, dir.TestName -> run times)."""
    dirs = sorted({"./" + n.rsplit(".", 1)[0] for n in names})
    run = "^(%s)$" % "|".join(sorted({n.rsplit(".", 1)[1] for n in names}))
    p = subprocess.run(["go", "test", "-race", "-json", "-timeout=15m", "-count=%d" % count, "-run", run] + dirs,
                       capture_output=True, text=True)
    module = subprocess.run(["go", "list", "-m"], capture_output=True, text=True).stdout.strip()
    if p.returncode:
        tr.go_tests(p.stdout.splitlines(), module)
    return p.returncode, go_names(go_runs(p.stdout.splitlines()), module)


def go_names(runs, module):
    return {(pkg.removeprefix(module).lstrip("/") or ".") + "." + t: r for (pkg, t), r in runs.items()}


def cmd_go(base, count):
    """One run of each changed test for its time, then count-1 more of those under
    the budget and 2 more of the slower ones (their runs could reach the timeout)."""
    names = touched({p: c for p, c in git_changes(base).items() if p.endswith(".go")}, read_head)
    if not names:
        print("No Go test changed.")
        return 0
    print("Running %d changed Go tests: %s" % (len(names), " ".join(names)), flush=True)
    status, runs = go_test(names, 1)
    fast = [n for n in names if max(runs.get(n, [0])) <= tr.BUDGET["go"]]
    for group, more in ((fast, count - 1), ([n for n in names if n not in fast], 2)):
        if group and not status:
            status, again = go_test(group, more)
            for n, r in again.items():
                runs.setdefault(n, []).extend(r)
    tests = {n: {"kind": "go", "runs": runs[n]} for n in names if n in runs}
    over = over_budget(tests, tr.go_slow("."))
    if status:
        print("::error title=Changed Go tests::a changed test failed in one of its runs")
    for n in over:
        print("::error title=Test over budget::%s: median %.1f s over %d runs, budget 1 s; make it faster or "
              "mark it // slow: <reason>" % (n, statistics.median(tests[n]["runs"]), len(tests[n]["runs"])))
    summary(["### Changed Go tests (%d runs, 3 when over 1 s)" % count, ""] +
            ["- %s: median %.2f s over %d runs" % (n, statistics.median(r["runs"]), len(r["runs"])) for n, r in sorted(tests.items())])
    return 1 if status or over else 0


# The one failure that is the hosted Mac's and not the test's: the app never started, so no
# test code ran. The whole message must be this.
LAUNCH_TIMEOUT = re.compile(r"(?:(?:<unknown>|[\w+.-]+\.swift):\d+: )?Failed to launch <XCUIApplicationImpl: [^<>]*> "
                            r"via Xcode: Timed out while launching application via Xcode\.?")


def launch_timeout_only(r):
    """Whether every failed run of a times record says why, and only with the launch timeout."""
    tries = r.get("failures")
    return bool(tries) and not r.get("timed_out") and all(
        t and all(LAUNCH_TIMEOUT.fullmatch(m) for m in t) for t in tries)


def ios_gate(times, tests_dir, jobs, touched_ids, retry_gate="changed"):
    """Errors, notes, flaky tests and warnings from the ios-test-times artifacts of a run:
    a retry pass or a test that failed in one attempt and passed in a later one (an error
    for a changed test, or for any test when retry_gate is "all"; else a warning), a test
    job with no artifact, and a changed test over budget in its job's last attempt. A failed
    run that was only the app's launch timing out is a warning for any test."""
    runs, errors, notes, flaky, warnings = {}, [], [], [], []
    strict = lambda n: retry_gate == "all" or n in touched_ids

    def retry(n, msg):
        if strict(n):
            flaky.append(n)
            errors.append(msg)
        else:
            warnings.append(msg + "; not changed in this PR, so it only warns")
    # test-times-<job>-<attempt>.json, in a folder per artifact or not (a lone
    # artifact is unpacked straight into times).
    for d, _, files in os.walk(times):
        for f in files:
            m = re.match(r"test-times-(.+)-(\d+)\.json$", f)
            if m:
                with open(os.path.join(d, f)) as fh:
                    runs.setdefault(m.group(1), {})[int(m.group(2))] = json.load(fh)
    errors += ["tests (%s) left no test times, so its tests cannot be checked" % j for j in jobs if j not in runs]
    last = {}
    for job, attempts in sorted(runs.items()):
        failed, machine = set(), set()  # failed earlier: by the test; only at launch
        for a in sorted(attempts):
            for n, r in sorted(attempts[a].items()):
                where = "tests (%s), attempt %d" % (job, a)
                fault = launch_timeout_only(r)
                if r["retried"] and r.get("timed_out"):
                    retry(n, "%s timed out and passed only when run once more (%s; the job summary has the first try)" % (n, where))
                elif r["retried"] and not fault:
                    retry(n, "%s passed only on a retry (%s; its log has both runs)" % (n, where))
                elif r["outcome"] == "passed" and n in failed:
                    retry(n, "%s failed in an earlier attempt and passed in %s" % (n, where))
                elif r["outcome"] == "passed" and (r["retried"] or n in machine):
                    warnings.append("%s: passed in %s after a run where only the app launch timed out; a fault "
                                    "of the Mac, not of the test" % (n, where))
                if r["outcome"] == "failed":
                    (machine if fault else failed).add(n)
        last.update(attempts[max(attempts)])
    slow = set()
    for p in tr.source_files([tests_dir], lambda p: p.endswith(".swift")):
        lines = tr.read_lines(p)
        slow |= {n for n, _, _, i in funcs(p, lines) if tr.marked(lines, i - 1)}
    changed = {n: last[n] for n in touched_ids if n in last}
    for n in over_budget(changed, slow):
        errors.append("%s: median %.1f s over %d runs, budget %d s; make it faster or mark it // slow: <reason>"
                      % (n, statistics.median(last[n]["runs"]), len(last[n]["runs"]), tr.BUDGET[last[n]["kind"]]))
    notes += ["%s changed but was not run again (time budget, tier or its own step)" % n
              for n in touched_ids if len(last.get(n, {}).get("runs", [])) < 2]
    return errors, notes, flaky, warnings


LOG_CASE = re.compile(r"^Test Case '-\[(\w+)\.(\w+) (\w+)\]' (?:passed|failed) \((\d+\.\d+) seconds\)")


def pick(ids, job_tests, seconds, runs=4, budget=720):
    """The changed tests (ids) this job runs (job_tests: its -only-testing list)
    whose runs more fit in the budget, by first-run time (seconds), in order;
    and notes for the ones left out."""
    chosen, notes, total = [], [], 0.0
    for n in ids:
        b, c, _ = n.split("/")
        if not {"-only-testing:" + x for x in (b, b + "/" + c, n)} & set(job_tests):
            continue
        cost = runs * seconds.get(n, budget)
        if n not in seconds or total + cost > budget:
            notes.append("%s is not run again here: %s" % (n, "it did not run" if n not in seconds else
                         "its %d runs would pass the job's %d-minute budget" % (runs, budget // 60)))
            continue
        chosen.append(n)
        total += cost
    return chosen, notes


def cmd_pick(logs):
    seconds = {}
    for p in logs:
        for line in tr.read_lines(p) if os.path.exists(p) else []:
            m = LOG_CASE.match(line)
            if m:
                seconds["%s/%s/%s" % m.groups()[:3]] = float(m.group(4))
    jobs = (os.environ.get("IPHONE_TESTS", "") + " " + os.environ.get("IPAD_TESTS", "")).split()
    chosen, notes = pick(os.environ.get("TOUCHED", "").split(), jobs, seconds)
    for n in notes:
        print("::notice title=Test gate::" + n, file=sys.stderr)
    print(" ".join("-only-testing:" + n for n in chosen))
    return 0


def cmd_ios(times, tests_dir):
    jobs = [j["name"] for j in json.loads(os.environ.get("MATRIX") or '{"include": []}')["include"]]
    # IOS_RETRY_GATE: changed (default, only the PR's own tests fail) or all (strict).
    errors, notes, flaky, warnings = ios_gate(times, tests_dir, jobs, os.environ.get("TOUCHED", "").split(),
                                              os.environ.get("IOS_RETRY_GATE") or "changed")
    if flaky and os.environ.get("FLAKE_MARK"):  # kept for the commit by ios.yml; a budget miss is not
        with open(os.environ["FLAKE_MARK"], "w") as f:
            f.write("\n".join(flaky) + "\n")
    for e in errors:
        print("::error title=Test gate::" + e)
    for w in warnings:
        print("::warning title=Test gate::" + w)
    for n in notes:
        print("::notice title=Test gate::" + n)
    summary(["### Test gates: %d failures, %d warnings" % (len(errors), len(warnings)), ""] +
            ["- " + e for e in errors] + ["- warning: " + w for w in warnings] + ["- " + n for n in notes])
    return 1 if errors else 0


def main(argv):
    cmd, args = (argv or ["help"])[0], argv[1:]
    if cmd == "touched" and args:
        print("\n".join(touched(git_changes(args[0]), read_head)))
    elif cmd == "waits" and args:
        sys.exit(cmd_waits(args[0]))
    elif cmd == "uitests" and args:
        sys.exit(cmd_uitests(args[0]))
    elif cmd == "pick":
        sys.exit(cmd_pick(args))
    elif cmd == "ios" and len(args) == 2:
        sys.exit(cmd_ios(*args))
    elif cmd == "go" and args:
        sys.exit(cmd_go(args[0], int(args[1]) if len(args) > 1 else 10))
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main(sys.argv[1:])
