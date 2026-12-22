"""Tests for testgate.py on small diffs (no git): which test funcs a diff
touches, which added sleeps fail, and the budget of a repeated test.
Run: python3 -I -m unittest discover -s scripts -p 'testgate_test.py'
"""
import unittest

import testgate as tg

SWIFT = """@MainActor final class AlphaTests: XCTestCase {
    private final class Fake {
        func testLooksLikeATest() {}
    }

    // slow: launches the app twice
    func testOne() {
        let a = 1
        Thread.sleep(forTimeInterval: 1) // sleep-ok: measures a real delay
    }

    func testTwo() async throws {
        try await Task.sleep(nanoseconds: 1_000)
        let text = "sleep(1) in a string"
        await clock.sleep(for: .seconds(1))
    }
}
""".splitlines()

GO = """package a

func TestA(t *testing.T) {
	time.Sleep(time.Second)
}

func helper() {
	time.Sleep(time.Second)
}

func TestB(t *testing.T) {
	x := 1
	_ = x
}
""".splitlines()

FILES = {"ios/Tests/SheepdogKitTests/AlphaTests.swift": SWIFT, "internal/a/a_test.go": GO, "root_test.go": GO}


def diff(path, *hunks):
    return "--- a/%s\n+++ b/%s\n" % (path, path) + "\n".join("@@ -1,1 +%s @@\n+++ an added line" % h for h in hunks)


class TouchedTests(unittest.TestCase):
    # Catches a change outside a test func (a helper, a deletion between funcs)
    # counted as a test, a nested class taken for the test class, a marker
    # added above a func not counted, and testdata or non-test files gated.
    def test_touched(self):
        text = "\n".join([
            diff("ios/Tests/SheepdogKitTests/AlphaTests.swift", "6", "3", "11,0"),
            diff("internal/a/a_test.go", "8", "12,0"),
            diff("internal/a/testdata/x_test.go", "1"),
            diff("internal/a/a.go", "1"),
            diff("root_test.go", "3"),
        ])
        changes = tg.parse_diff(text)
        self.assertEqual(sorted(changes), ["internal/a/a_test.go", "ios/Tests/SheepdogKitTests/AlphaTests.swift", "root_test.go"])
        self.assertEqual(tg.touched(changes, FILES.get), ["internal/a.TestB", "SheepdogKitTests/AlphaTests/testOne", "..TestA"])


class WaitTests(unittest.TestCase):
    # Catches an unmarked sleep on an added line let through, a marked one or
    # an old line (not added) or one in a string or a fake clock failed, and
    # an added marker not listed.
    def test_added_sleeps(self):
        changes = tg.parse_diff("\n".join([
            diff("ios/Tests/SheepdogKitTests/AlphaTests.swift", "9,7"),
            diff("internal/a/a_test.go", "8"),
        ]))
        hits, marks = tg.wait_hits(changes, FILES.get)
        self.assertEqual([(p.split("/")[-1], n) for p, n, _ in hits], [("a_test.go", 8), ("AlphaTests.swift", 13)])
        self.assertEqual([(n, m) for _, n, m in marks], [(9, "// sleep-ok: measures a real delay")])


    # Catches an added sleep that is the poll interval of a deadline loop failed
    # as an unmarked wait (a marker on every such helper), and an added sleep
    # that is no interval (a bare statement in the same func) let through.
    def test_added_poll_interval_passes(self):
        lines = """func waitFor(t *testing.T, cond func() bool) {
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(5 * time.Millisecond)
}
""".splitlines()
        changes = tg.parse_diff(diff("internal/a/b_test.go", "7", "9"))
        hits, _ = tg.wait_hits(changes, {"internal/a/b_test.go": lines}.get)
        self.assertEqual([n for _, n, _ in hits], [9])


UI_OLD = """final class BetaUITests: XCTestCase {
    func testOld() {
        let a = 1
    }
}
""".splitlines()

UI_NEW = """final class BetaUITests: XCTestCase {
    func testOld() {
        let a = 2
    }

    func testNoReason() {
    }

    // ui-only: a swipe at a real size
    func testMarked() {
    }

    /// Opens the menu.
    // ui-only:
    func testEmptyReason() {
    }
}

final class ShotScreenshotsUITests: XCTestCase {
    func testShot() {
    }
}
""".splitlines()


class NewUiTests(unittest.TestCase):
    # Catches a new UI test without a reason let through, a marked one or a
    # marker with no reason accepted, a changed (not new) test or an opt-in
    # screenshot class checked, and a marker not listed.
    def test_new_ui_tests(self):
        path = "ios/Tests/SheepdogUITests/BetaUITests.swift"
        changes = tg.parse_diff(diff(path, "3", "6,22"))
        out = tg.new_ui_tests(changes, lambda p: UI_NEW, lambda p: UI_OLD)
        self.assertEqual([(n, m) for _, _, n, m in out], [
            ("SheepdogUITests/BetaUITests/testNoReason", None),
            ("SheepdogUITests/BetaUITests/testMarked", "// ui-only: a swipe at a real size"),
            ("SheepdogUITests/BetaUITests/testEmptyReason", None)])

    def test_new_file_and_other_dirs(self):
        path = "ios/Tests/SheepdogUITests/BetaUITests.swift"
        changes = tg.parse_diff(diff(path, "1,20") + "\n" + diff("ios/Tests/SheepdogKitTests/AlphaTests.swift", "1,20"))
        out = tg.new_ui_tests(changes, lambda p: UI_NEW if "UITests" in p else SWIFT, lambda p: [])
        self.assertEqual([n.split("/")[-1] for _, _, n, _ in out], ["testOld", "testNoReason", "testMarked", "testEmptyReason"])


class BudgetTests(unittest.TestCase):
    # Catches the slowest run (one slow runner) failing a test instead of the
    # median, a test run only once (not repeated) gated, and a marker ignored.
    def test_median_over_budget(self):
        tests = {
            "SheepdogUITests/C/testSlowOnce": {"kind": "ui", "runs": [20, 25, 200, 30, 22]},
            "SheepdogUITests/C/testSlow": {"kind": "ui", "runs": [61, 70, 65]},
            "SheepdogUITests/C/testMarked": {"kind": "ui", "runs": [61, 70, 65]},
            "SheepdogUITests/C/testNotRepeated": {"kind": "ui", "runs": [300]},
            "a.TestUnit": {"kind": "go", "runs": [1.2, 1.1, 0.2]},
        }
        self.assertEqual(tg.over_budget(tests, {"SheepdogUITests/C/testMarked"}),
                         ["SheepdogUITests/C/testSlow", "a.TestUnit"])

    # Catches -count runs folded into one, subtests counted, or a failed run lost.
    def test_go_runs(self):
        lines = ['{"Action":"pass","Package":"m/a","Test":"TestA","Elapsed":0.5}',
                 '{"Action":"fail","Package":"m/a","Test":"TestA","Elapsed":2}',
                 '{"Action":"pass","Package":"m/a","Test":"TestA/sub","Elapsed":9}',
                 'not json', '{"Action":"pass","Package":"m/a","Elapsed":3}']
        self.assertEqual(tg.go_runs(lines), {("m/a", "TestA"): [0.5, 2]})
        # The names match go_slow's and touched's (dir.TestName, "." for the root package).
        self.assertEqual(sorted(tg.go_names({("m/a", "TestA"): [1], ("m", "TestR"): [1]}, "m")), ["..TestR", "a.TestA"])


class IosGateTests(unittest.TestCase):
    # Catches a retry pass or a pass only in a later attempt (re-run) let
    # through for a changed test, an unchanged one failing the PR (default) or
    # not failing it (IOS_RETRY_GATE=all), a test job with no times passing
    # silently, a changed test's budget missed, a // slow: marker ignored, and
    # an unchanged or a not-repeated slow test failed.
    def gate(self, touched, retry_gate="changed", more=None):
        import json, os, tempfile
        ui = lambda runs, outcome="passed", retried=False: {"kind": "ui", "runs": runs, "outcome": outcome, "retried": retried}
        arts = {
            "ios-test-times-smoke-1": {"U/A/testFlaky": ui([5, 6], retried=True), "U/A/testRerun": ui([200], "failed"),
                                       "U/A/testSlow": ui([61, 70, 65]), "U/A/testMarked": ui([90, 90]),
                                       "U/A/testOld": ui([300]), "U/A/testOnce": ui([300])},            "ios-test-times-smoke-2": {"U/A/testRerun": ui([10]), "U/A/testSlow": ui([61, 70, 65]),
                                       "U/A/testMarked": ui([90, 90]), "U/A/testOnce": ui([300]),
                                       "U/A/testOld": ui([300, 300])},
        }
        arts.update(more or {})
        with tempfile.TemporaryDirectory() as d:
            for name, tests in arts.items():  # one in a folder, one unpacked straight into d
                job = name.removeprefix("ios-test-times-")
                folder = os.path.join(d, name) if job.endswith("-1") else d
                os.makedirs(folder, exist_ok=True)
                with open(os.path.join(folder, "test-times-%s.json" % job), "w") as f:
                    json.dump(tests, f)
            src = os.path.join(d, "ios", "Tests", "U")
            os.makedirs(src)
            with open(os.path.join(src, "A.swift"), "w") as f:
                f.write("class A: XCTestCase {\n    // slow: two launches\n    func testMarked() {\n    }\n}\n")
            cwd = os.getcwd()
            os.chdir(d)
            try:
                return tg.ios_gate(os.path.join(d), "ios/Tests", ["smoke", "shard-1"], touched, retry_gate)
            finally:
                os.chdir(cwd)

    def test_ios_gate(self):
        errors, notes, flaky, warnings = self.gate(["U/A/testFlaky", "U/A/testSlow", "U/A/testMarked", "U/A/testOnce"])
        # testRerun (not changed) only warns; the budget applies to changed tests only.
        self.assertEqual([e.split(" ")[0] for e in errors], ["tests", "U/A/testFlaky", "U/A/testSlow:"])
        self.assertEqual([n.split(" ")[0] for n in notes], ["U/A/testFlaky", "U/A/testOnce"])
        self.assertEqual([w.split(" ")[0] for w in warnings], ["U/A/testRerun"])
        # Only a changed test's flake is kept for the commit.
        self.assertEqual(flaky, ["U/A/testFlaky"])

    # Catches a timed-out test's pass on its one more run let through for a changed test, failing
    # the PR for another one, or also reported as over budget (the stop is not its speed).
    def test_timed_out_then_passed(self):
        hung = {"ios-test-times-shard-2-1": {"U/A/testHung": {"kind": "ui", "runs": [180, 57], "outcome": "passed",
                                                              "retried": True, "timed_out": True}}}
        errors, _, flaky, _ = self.gate(["U/A/testHung"], more=hung)
        self.assertEqual([e for e in errors if "testHung" in e],
                         ["U/A/testHung timed out and passed only when run once more (tests (shard-2), attempt 1; "
                          "the job summary has the first try)"])
        self.assertEqual(flaky, ["U/A/testHung"])
        errors, _, flaky, warnings = self.gate([], more=hung)
        self.assertEqual(([e for e in errors if "testHung" in e], flaky), ([], []))
        self.assertEqual(len([w for w in warnings if "testHung timed out" in w]), 1)

    def test_unchanged_retry_pass_warns_only(self):
        errors, _, flaky, warnings = self.gate([])
        self.assertEqual([e.split(" ")[0] for e in errors], ["tests"])  # only the missing smoke-times job
        self.assertEqual([w.split(" ")[0] for w in warnings], ["U/A/testFlaky", "U/A/testRerun"])
        self.assertEqual(flaky, [])  # the per-commit memory ignores it

    def test_strict_switch_fails_all(self):
        errors, _, flaky, warnings = self.gate([], "all")
        self.assertEqual([e.split(" ")[0] for e in errors], ["tests", "U/A/testFlaky", "U/A/testRerun"])
        self.assertEqual((flaky, warnings), (["U/A/testFlaky", "U/A/testRerun"], []))


# The message of CI run 50922113175 (shard 3, attempt 1): the hosted Mac never started the app.
LAUNCH = ("Failed to launch <XCUIApplicationImpl: 0x1099d2f00 com.github.kccarlos.herdr-sheepdog-ios at "
          "/Users/runner/work/herdr-sheepdog/herdr-sheepdog/Products/Debug-iphonesimulator/Sheepdog.app> "
          "via Xcode: Timed out while launching application via Xcode.")
ASSERT = "XCTAssertTrue failed - the saved command is not listed"
NAME = "U/A/testX"


def attempt(*bundles):
    """The times record of one job attempt: each bundle (in the order run) is a list of tries,
    each the failure messages of that try (an empty list: it passed)."""
    import json, os, tempfile
    notes = lambda msgs: [{"nodeType": "Failure Message", "name": m} for m in msgs]
    with tempfile.TemporaryDirectory() as d:
        paths = []
        for i, tries in enumerate(bundles):
            reps = [{"nodeType": "Repetition", "result": "Failed" if t else "Passed",
                     "durationInSeconds": 5, "children": notes(t)} for t in tries]
            case = {"nodeType": "Test Case", "name": "testX()", "nodeIdentifier": "A/testX()",
                    "result": "Failed" if tries[-1] else "Passed", "durationInSeconds": 5,
                    "children": reps if len(tries) > 1 else notes(tries[0])}
            paths.append(os.path.join(d, "%d.tests.json" % i))
            with open(paths[-1], "w") as f:
                json.dump({"testNodes": [{"nodeType": "UI test bundle", "name": "U", "children": [case]}]}, f)
        return tg.tr.load_bundles(paths)


class LaunchFaultTests(unittest.TestCase):
    def gate(self, *attempts):
        import json, os, tempfile
        with tempfile.TemporaryDirectory() as d:
            for i, tests in enumerate(attempts, 1):
                with open(os.path.join(d, "test-times-shard-3-%d.json" % i), "w") as f:
                    json.dump(tests, f)
            errors, _, flaky, warnings = tg.ios_gate(d, d, ["shard-3"], [NAME])
        return errors, flaky, warnings

    def assert_warns(self, *attempts):
        errors, flaky, warnings = self.gate(*attempts)
        self.assertEqual((errors, flaky), ([], []))
        self.assertEqual([w.split(" ")[0] for w in warnings], [NAME + ":"])
        self.assertIn("launch timed out", warnings[0])

    def assert_fails(self, *attempts):
        errors, flaky, warnings = self.gate(*attempts)
        self.assertTrue(errors)
        self.assertEqual((set(flaky), warnings), ({NAME}, []))

    # Catches the hosted Mac's launch timeout failing the PR as a flaky test: in a later attempt
    # (that run: passed, then timed out in the 4 more runs) or on the retry in the same step.
    def test_launch_timeout_then_pass_warns(self):
        self.assert_warns(attempt([[]], [[LAUNCH]]), attempt([[]]))
        self.assert_warns(attempt([[LAUNCH]]), attempt([[]]))
        self.assert_warns(attempt([[LAUNCH], []]))
        self.assert_warns(attempt([["A.swift:12: " + LAUNCH], []]))

    # Catches the rule loosened: any message of a try, any try or any result bundle deciding.
    def test_any_other_failure_is_an_error(self):
        others = [ASSERT, "Test exceeded execution time allowance of 3 minutes",
                  "Application 'com.github.kccarlos.herdr-sheepdog-ios' does not have a process ID",
                  LAUNCH.split(": Timed out")[0] + ": Application failed preflight checks.",
                  "XCTAssertEqual failed: " + LAUNCH, LAUNCH + " The app then crashed."]
        for other in others:
            with self.subTest(other=other):
                self.assert_fails(attempt([[other]]), attempt([[]]))
                self.assert_fails(attempt([[other], []]))
        self.assert_fails(attempt([[LAUNCH, ASSERT]]), attempt([[]]))
        self.assert_fails(attempt([[LAUNCH], [ASSERT]]), attempt([[]]))
        self.assert_fails(attempt([[ASSERT], []], [[LAUNCH]]), attempt([[]]))
        self.assert_fails(attempt([[ASSERT]]), attempt([[LAUNCH], []]))

    # Catches data that does not say why a try failed taken for a launch timeout: times written
    # before the reasons were recorded, and a failed try with no message.
    def test_no_reason_is_a_real_failure(self):
        old = {NAME: {"kind": "ui", "runs": [149], "outcome": "failed", "retried": False}}
        self.assert_fails(old, attempt([[]]))
        self.assert_fails({NAME: dict(old[NAME], outcome="passed", retried=True)})
        silent = attempt([[LAUNCH], []])
        silent[NAME]["failures"].append([])
        self.assert_fails(silent)

    # Catches a test that only ever timed out at launch turned into a pass or a warning.
    def test_never_passed_stays_failed(self):
        first, again = attempt([[LAUNCH], [LAUNCH]]), attempt([[LAUNCH]])
        for tests in (first, again):
            self.assertEqual((tests[NAME]["outcome"], tests[NAME]["retried"]), ("failed", False))
        self.assertEqual(self.gate(first, again), ([], [], []))  # the red test job fails the run


class PickTests(unittest.TestCase):
    # Catches a test of another job run here (its class or bundle not in this
    # job's list), the time budget ignored, a test that did not run picked, and
    # the log's time format misread.
    def test_pick(self):
        line = "Test Case '-[SheepdogUITests.B testSlow]' passed (200.500 seconds)."
        self.assertEqual(tg.LOG_CASE.match(line).groups(), ("SheepdogUITests", "B", "testSlow", "200.500"))
        ids = ["U/A/testOne", "U/B/testSlow", "U/B/testFast", "U/C/testOther", "K/X/testUnit", "U/B/testSkipped"]
        seconds = {"U/A/testOne": 50, "U/B/testSlow": 200.5, "U/B/testFast": 40, "U/C/testOther": 1, "K/X/testUnit": 0.1}
        chosen, notes = tg.pick(ids, ["-only-testing:K", "-only-testing:U/A/testOne", "-only-testing:U/B"], seconds)
        self.assertEqual(chosen, ["U/A/testOne", "U/B/testFast", "K/X/testUnit"])
        self.assertEqual([n.split(" ")[0] for n in notes], ["U/B/testSlow", "U/B/testSkipped"])


if __name__ == "__main__":
    unittest.main()
