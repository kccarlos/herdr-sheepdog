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
# expectation(for:evaluatedWith:) on an element's label or value: see element_text
ELEMENT_WAIT = re.compile(r"(?<!func )\bexpectation\(for:\s*(.+?),\s*evaluatedWith:")
TEXT_FORMAT = re.compile(r'NSPredicate\(format:\s*"[^"]*\b(?:label|value)\b')
ADVICE = {"element text": "use waitForText (WaitForText.swift): XCTest describes the whole element between two looks"}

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


def element_text(lines, i):
    """Whether line i waits for an element's label or value with expectation(for:evaluatedWith:),
    its predicate on the line or in a let above it."""
    m = ELEMENT_WAIT.search(lines[i])
    if not m or lines[i].lstrip().startswith("//"):
        return False
    made = re.compile(r"\blet %s\s*=" % re.escape(m.group(1)))
    above = next((l for l in reversed(lines[:i]) if made.search(l)), "")
    return bool(TEXT_FORMAT.search(m.group(1)) or TEXT_FORMAT.search(above))


LOOP = re.compile(r"^\s*(?:\w+:\s*)?(for|while|repeat)\b")
# blocks a wait may sit in between itself and its loop, and blocks an exit may sit in
CONTROL = re.compile(r"^\s*(?:else\s+if\b|if\b|else\b|switch\b|do\b|select\b)")
# a comparison of the clock: the word "timeout" or "deadline" alone does not count
CLOCK = re.compile(
    r"\.(?:Before|After)\(|\btime\.Since\(|\.timeIntervalSince|\bContinuousClock\b"
    r"|\bDate\(\)\s*[<>]|[<>]=?\s*Date\(\)|\btime\.Now\(\)\s*[<>]|[<>]=?\s*time\.Now\(\)|\.now\s*[<>]")
FAKE_STATE = re.compile(r"^\s*(?:!?\s*(?:true|false)|!?[\w.]*\bFailed\(\)|[\w.]*\bctx\.(?:Err|Done)\b.*)\s*$")
EXIT = re.compile(r"\b(?:break|return)\b")
FAIL = re.compile(r"Fatal|XCTFail|\bthrow\b|\bFail(?:Now)?\(|\bpanic\(|\bt\.Error|XCTAssert|\.Error(?:f)?\(")
ERROR_RETURN = re.compile(r"\berr\b|\w*Err\w*|\w*Error\w*|\bthrow\b|\bnil\s*,")
RUNE = re.compile(r"'(?:\\[^']*|[^'\\])'")


def code_of(line):
    return STRING.sub('""', line).split("//")[0]


def clean(lines):
    """The lines without comments and with every string, raw string, multi-line string and
    rune literal emptied, so the braces left are code (cached for the last file)."""
    if clean.last and clean.last[0] is lines:
        return clean.last[1]
    out, mode = [], None
    for line in lines:
        res, i = [], 0
        while i < len(line):
            if mode:
                end = {"block": "*/", "raw": "`", "triple": '"""'}[mode]
                j = line.find(end, i)
                i, mode = (len(line), mode) if j < 0 else (j + len(end), None)
            elif line.startswith("//", i):
                break
            elif line.startswith("/*", i):
                mode, i = "block", i + 2
            elif line.startswith('"""', i):
                mode, i = "triple", i + 3
                res.append('""')
            elif line[i] == "`":
                mode, i = "raw", i + 1
                res.append('""')
            elif line[i] in "\"'":
                m = (STRING if line[i] == '"' else RUNE).match(line, i)
                res.append(line[i] * 2 if m else line[i])
                i = m.end() if m else i + 1
            else:
                res.append(line[i])
                i += 1
        out.append("".join(res))
    clean.last = (lines, out)
    return out


clean.last = None


def block_end(code, j, p):
    """Index of the line that closes the "{" at column p of line j."""
    depth = 0
    for k in range(j, len(code)):
        for ch in code[k][p if k == j else 0:]:
            depth += (ch == "{") - (ch == "}")
            if depth == 0:
                return k
    return len(code) - 1


def enclosing(code, i, col):
    """The blocks around column col of line i, innermost first: (header, line, end line). The
    header is the text before the "{" (back to the previous brace unless it starts a loop)."""
    out, depth = [], 0
    for j in range(i, -1, -1):
        text = code[j][:col] if j == i else code[j]
        for p in range(len(text) - 1, -1, -1):
            if text[p] == "}":
                depth += 1
            elif text[p] == "{":
                if depth:
                    depth -= 1
                else:
                    head = text[:p]
                    if head.count("{") != head.count("}"):  # not a literal like []T{...}
                        head = head[max(head.rfind("{"), head.rfind("}")) + 1:]
                    out.append((head, j, block_end(code, j, p)))
    return out


def split_top(text, seps):
    """text cut at the separators that are not inside brackets."""
    parts, depth, cur, i = [], 0, "", 0
    while i < len(text):
        for s in seps:
            if depth == 0 and text.startswith(s, i):
                parts.append(cur)
                cur, i = "", i + len(s)
                break
        else:
            depth += (text[i] in "([{") - (text[i] in ")]}")
            cur += text[i]
            i += 1
    return parts + [cur]


def loop_condition(head, tail):
    """(terms, counted) of a loop: its conditions that all must hold, and whether it counts
    up; None for a loop over a collection or a range of numbers without a state."""
    m = re.match(r"\s*(?:\w+:\s*)?(for|while|repeat)\b(.*)", head)
    word, rest = m.group(1), m.group(2).strip()
    if word == "repeat":
        rest = re.sub(r"^\s*\}?\s*while\b", "", tail).strip()
    elif word == "for":
        if re.search(r"\brange\b", rest):
            return None
        swift = re.match(r"\S+\s+in\s+(.*)$", rest)
        if swift and ";" not in rest:
            seq = split_top(swift.group(1), [" where "])
            if not re.search(r"\.\.[<.]", seq[0]):
                return None
            return split_top(seq[1], ["&&", ","]) if len(seq) > 1 else [], True
        parts = split_top(rest, [";"])
        if len(parts) == 3:
            rest = parts[1].strip()
            if not CLOCK.search(rest) and re.search(r"\+\+|\+=", parts[2]):
                counts = [t for t in split_top(rest, ["&&"]) if re.match(r"\s*\w+\s*<=?\s*[\w.()]+\s*$", t)]
                if counts:
                    return [t for t in split_top(rest, ["&&"]) if t not in counts], True
    rest = rest.rstrip("{ ").strip()
    alts = split_top(rest, ["||"])
    if len(alts) > 1:  # "a || b": no deadline can end it
        return None if any(CLOCK.search(a) for a in alts) else ([rest], False)
    return [t for t in split_top(rest, ["&&", ","]) if t.strip()], False


def exits(code, a, z):
    """(frames, text, failed) of every statement in the body of the loop that opens on line
    a and closes on line z: the headers of the blocks it sits in (below the loop), the
    statement, and whether a failing call came before it in its block."""
    stack, failed, out = [], [False], []

    def statement(seg):
        out.append((tuple(h for h in stack), seg, failed[-1] or bool(FAIL.search(seg.split("return")[0].split("break")[0]))))
        if FAIL.search(seg):
            failed[-1] = True

    for k in range(a + 1, z):
        start = 0
        for p, ch in enumerate(code[k] + "\n"):
            if ch in "{}\n":
                seg = code[k][start:p]
                if seg.strip() and ch != "{":
                    statement(seg)
                if ch == "{":
                    stack.append(seg)
                    failed.append(False)
                elif ch == "}" and stack:
                    stack.pop()
                    failed.pop()
                start = p + 1
    return out


def state_exit(body):
    """A break or return, at the loop's own level, in an if that tests something other than
    the clock, with no failing call before it and not an error return."""
    for frames, text, failed in body:
        m = EXIT.search(text)
        if not m or failed or not frames:
            continue
        if m.group() == "return" and ERROR_RETURN.search(text[m.end():]):
            continue
        ifs = [f for f in frames if re.match(r"\s*(?:else\s+)?if\b", f)]
        if ifs and all(CONTROL.match(f) for f in frames) and not any(re.match(r"\s*else\b(?!\s+if)", f) for f in frames) \
                and not any(CLOCK.search(f) for f in frames):
            return True
    return False


def deadline_test(body):
    """An if (or guard) on the clock that leaves or fails."""
    for frames, text, _ in body:
        if frames and (EXIT.search(text) or FAIL.search(text)) and any(CLOCK.search(f) for f in frames) \
                and all(CONTROL.match(f) or re.match(r"\s*guard\b", f) for f in frames):
            return True
    return False


def bounded_poll(lines, i):
    """Whether the wait on line i is the poll interval of a loop that already ends on a state
    or a deadline, so it needs no "// sleep-ok". Conservative: the wait is the last statement
    of the innermost loop around it (only if and else blocks in between, no closure, func or
    defer) or sits in the loop's own line, and the loop is a poll:
      - a clock comparison in its condition plus a real state in the condition, or a break or
        return in an if on a state (see state_exit), or
      - a state in its condition and, in the body, an if on the clock that leaves or fails, or
      - no condition, with both of those in the body, or
      - a count (0..<N, i < N) with a state after "where" or a break or return on a state.
    Never a loop over a collection, a condition that is true while either of two clocks
    is, a condition made of only the clock (a pure wait), "t.Failed()" or a context."""
    code = clean(lines)
    text = code[i]
    col = min((m.start() for _, rx in WAITS for m in [rx.search(text)] if m), default=0)
    inner = enclosing(code, i, col)
    own = LOOP.match(text) and "{" in text[col:] and not any(j == i for _, j, _ in inner)
    if own:  # "for ...; time.Sleep() {": the wait is in the loop's own header
        head, a = text, i
        z = block_end(code, i, text.rindex("{")) if text.count("{") > text.count("}") else i
    else:
        for head, a, z in inner:
            if LOOP.match(head):
                break
            if not CONTROL.match(head):
                return False  # a closure, func, defer or Task of its own
        else:
            return False
        if a != i and any(code[k].strip().strip("})") and not any(rx.search(code[k]) for _, rx in WAITS)
                          for k in range(i + 1, z)):
            return False  # more statements follow: a pause between steps, not an interval
    tail = code[z] if z > a else ""
    cond = loop_condition(head, tail)
    if cond is None:
        return False
    terms, counted = cond
    clock = [t for t in terms if CLOCK.search(t)]
    states = [t for t in terms if t not in clock and t.strip() and not FAKE_STATE.match(t)]
    body = exits(code, a, z) if z > a else []
    if counted:
        return bool(states) or state_exit(body)
    if clock:
        return bool(states) or state_exit(body)
    if states:
        return deadline_test(body)
    return state_exit(body) and deadline_test(body)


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


def failure_messages(node):
    """The text of every "Failure Message" in node."""
    own = [node.get("name", "")] if node.get("nodeType") == "Failure Message" else []
    return own + [m for c in node.get("children", []) for m in failure_messages(c)]


def failed_tries(case, reps):
    """The failure messages of each failed run of a test case (a run with none: an empty list);
    messages outside the repetitions count as one more."""
    if not reps:
        return [failure_messages(case)] if case.get("result") == "Failed" else []
    outside = [m for c in case.get("children", []) if c.get("nodeType") != "Repetition" for m in failure_messages(c)]
    return [failure_messages(r) for r in reps if r.get("result") == "Failed"] + ([outside] if outside else [])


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
                           "failures": failed_tries(node, reps),  # why, for testgate.py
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
                     failures=old["failures"] + r["failures"],
                     retried=old["retried"] or r["retried"], timed_out=old["timed_out"] or r["timed_out"])
        tests[n] = r


def add_rerun(tests, rerun):
    """Adds the one more run of the timed-out tests to their first run's tests: both runs stay,
    the second decides. A test the rerun has no pass for stays failed."""
    for n, r in rerun.items():
        old = tests.get(n, {"runs": [], "duration": 0.0, "failures": []})
        passed = r["outcome"] == "passed"
        tests[n] = dict(r, runs=old["runs"] + r["runs"], duration=round(old["duration"] + r["duration"], 3),
                        failures=old["failures"] + r["failures"], outcome="passed" if passed else "failed", retried=passed, timed_out=True)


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


def stops(tests, paths):
    """Errors that name what a failing-tests list and the times table hide: a test stopped at its
    time allowance and not passed on a second try, and a test runner that crashed (XCTest files
    it under "System Failures", not under any test, and the tests after it did not run)."""
    errors = ["::error title=Test timed out::%s was stopped at its time allowance: it hung" % n
              for n, r in sorted(tests.items()) if r["outcome"] == "failed" and r.get("timed_out")]
    def walk(node, suite):
        if node.get("nodeType") == "Test Suite":
            suite = node.get("name", "")
        if suite == "System Failures" and node.get("nodeType") == "Test Case":
            notes = [c.get("name", "") for c in node.get("children", []) if c.get("nodeType") == "Failure Message"]
            errors.append("::error title=Test runner crashed::%s: %s" % (node.get("name", ""), " ".join(notes)[:300]))
            return
        for c in node.get("children", []):
            walk(c, suite)
    for p in paths:
        try:
            with open(p) as f:
                for n in json.load(f).get("testNodes", []):
                    walk(n, "")
        except (OSError, ValueError):
            pass  # load_bundles has warned
    return errors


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
            if element_text(lines, i):
                hits.append(("element text", p.removeprefix("./"), i + 1, line.strip()))
    return hits


def lint_report(hits):
    """Annotations (GitHub shows the first few) and the full list for the job summary."""
    for kind, p, n, _ in hits:
        print("::warning file=%s,line=%d,title=Test wait (%s)::%s" % (p, n, kind, ADVICE.get(kind, "wait for a lasting state with a timeout, or mark it // sleep-ok: <reason>")))
    md = ["### Waits in tests (report only)", ""]
    for kind in [k for k, _ in WAITS] + list(ADVICE):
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
        errors = stops(tests, args)
        for e in errors:
            print(e)
        md = report("Test times", tests, swift_slow(tests_dir, tests), timings(timing_file))
        md[1:1] = ["", "**Stopped, not an assertion** (%d)" % len(errors), ""] + ["- " + e.split("::", 2)[2] for e in errors]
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
