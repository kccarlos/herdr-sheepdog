"""Tests for testreport.py on saved CI output (testdata/testreport):
a real xcresulttool tests document cut down to nine cases, and the go test
-json of a small module (testdata/testreport/gomod).
Run: python3 -I -m unittest discover -s scripts -p 'testreport_test.py'
"""
import json, os, tempfile, unittest

import testreport as tr

DATA = os.path.join(os.path.dirname(os.path.abspath(__file__)), "testdata", "testreport")


def load_xcresult():
    with open(os.path.join(DATA, "xcresult-tests.json")) as f:
        return tr.xcresult_tests(json.load(f))


class XcresultTests(unittest.TestCase):
    # Catches reading a case's own duration (the mean of its runs) and calling
    # a test that failed both runs a retry pass.
    def test_runs_and_retry_passes(self):
        tests = load_xcresult()
        probe = tests["SheepdogKitTests/ScreenSharingProbeTests/testAShortBannerThenCloseIsNotFound"]
        self.assertEqual((probe["outcome"], probe["retried"]), ("passed", True))
        self.assertEqual([round(r, 3) for r in probe["runs"]], [0.05, 0.008])
        twice = tests["SheepdogUITests/PairingLinkUITests/testPairingLinkOverSettingsIsQueuedNotDropped"]
        self.assertEqual((twice["outcome"], twice["retried"], twice["kind"]), ("failed", False, "ui"))
        self.assertEqual(round(twice["duration"]), 303)
        self.assertEqual(sorted(n for n, r in tests.items() if r["retried"]),
                         ["SheepdogKitTests/ScreenSharingProbeTests/testAShortBannerThenCloseIsNotFound"])

    # Catches one budget for both bundles (UI tests get 60 s, unit tests 1 s),
    # a marker missed when an attribute sits between it and the func, a marker
    # in another class that exempts a test of the same name, and failed tests
    # (their time is a timeout, reported as a failure) listed as slow.
    def test_budget_by_bundle_and_marker(self):
        tests = load_xcresult()
        over = tr.over_budget(tests, tr.swift_slow(os.path.join(DATA, "Tests"), tests))
        self.assertEqual(over, ["SheepdogKitTests/VoiceActivityDetectorTests/testNoiseAloneKeepsTheGateClosed"])

    # Catches the changed tests' repeat bundle overwriting the test's first
    # runs (the gate would see one run and skip the budget) or its retry.
    def test_two_bundles_keep_all_runs(self):
        name = "SheepdogKitTests/ScreenSharingProbeTests/testAShortBannerThenCloseIsNotFound"
        tests, again = load_xcresult(), load_xcresult()
        again[name]["retried"] = False
        tr.merge(tests, again)
        self.assertEqual((len(tests[name]["runs"]), tests[name]["retried"]), (4, True))


def log(name):
    return tr.read_lines(os.path.join(DATA, "timeouts", name))


class TimeoutTests(unittest.TestCase):
    """On the test lines of real CI logs of 2026-12-18 and 19 (testdata/testreport/timeouts)."""
    KILLED = "SheepdogUITests/IPadUITests/testAllAgentsEmptyFilterShowsAll"

    def refusal(self, lines):
        return tr.rerun_refusal(lines, tr.killed_tests(lines))

    # Catches a kill missed because the test still reached its end ("passed (218.529 seconds)"
    # after the stop), the next test's error counted as a failure, and the activity lost.
    def test_a_kill_runs_again(self):
        kills = tr.killed_tests(log("killed.log"))
        self.assertEqual([(n, k["minutes"]) for n, k in kills.items()], [(self.KILLED, 3)])
        self.assertEqual((len(kills[self.KILLED]["activity"]), kills[self.KILLED]["activity"][-1]),
                         (6, "t =    31.27s         Wait for com.apple.springboard to idle"))
        self.assertEqual(self.refusal(log("killed.log")), "")

    # Catches a third try for a test whose second try was killed, one for a test that failed an
    # assertion before the stop, a rerun that hides another test's failure, one after a run that
    # broke (no list of failing tests), and one on a sick runner (2 kills may run again, 3 not).
    def test_every_other_failure_stands(self):
        for name in ("failed-then-killed.log", "asserted-and-killed.log"):
            self.assertIn("failures besides the timeouts", self.refusal(log(name)), name)
        lines = log("failed-then-killed.log")
        del lines[lines.index("Failing tests:") + 1]  # known by its tries too, not only by the count
        self.assertIn("failures besides the timeouts", self.refusal(lines))
        lines = log("killed.log")
        at = lines.index("Failing tests:") + 1
        self.assertIn("BUITests.testOther", self.refusal(lines[:at] + ["\tBUITests.testOther()"] + lines[at:]))
        self.assertIn("the run itself failed", self.refusal(lines[:at - 1]))
        five = log("five-killed.log")
        self.assertIn("5 tests timed out", self.refusal(five))
        kills = list(tr.killed_tests(five).items())
        at = five.index("Failing tests:") + 1
        self.assertEqual(tr.rerun_refusal(five[:at + 2], dict(kills[:2])), "")
        self.assertIn("3 tests timed out", tr.rerun_refusal(five[:at + 3], dict(kills[:3])))

    # Catches a green rerun in which a test was skipped, never ran, timed out again (it can log
    # "passed" after the stop) or passed while xcodebuild failed.
    def test_only_a_pass_is_a_pass(self):
        line = "Test Case '-[SheepdogUITests.IPadUITests testAllAgentsEmptyFilterShowsAll]' "
        for lines, status, want in (([line + "passed (57.204 seconds)."], 0, (True, "passed in 57 s")),
                                    ([line + "failed (57.204 seconds)."], 65, (False, "failed in 57 s")),
                                    ([line + "skipped (0.100 seconds)."], 0, (False, "skipped in 0 s")),
                                    ([], 0, (False, "did not run")),
                                    (log("killed.log"), 65, (False, "timed out again (3 min)")),
                                    ([line + "passed (57.204 seconds)."], 65,
                                     (False, "passed in 57 s, but xcodebuild failed (exit 65)"))):
            self.assertEqual(tr.second_tries({self.KILLED: {}}, lines, status), {self.KILLED: want})


class RerunBundleTests(unittest.TestCase):
    def times(self, rerun, repeat=None):
        def bundle(result, seconds, *messages):
            notes = [{"nodeType": "Failure Message", "name": m} for m in messages]
            return {"testNodes": [{"nodeType": "UI test bundle", "name": "U", "children": [
                {"nodeType": "Test Case", "name": "testX()", "nodeIdentifier": "A/testX()", "result": result,
                 "durationInSeconds": seconds, "children": notes}]}]}
        docs = {"ipad": bundle("Failed", 180, "Test exceeded execution time allowance of 3 minutes"),
                "ipad.rerun": rerun and bundle(*rerun), "repeat": repeat and bundle(*repeat)}
        with tempfile.TemporaryDirectory() as d:
            for name, doc in docs.items():
                if doc:
                    with open(os.path.join(d, name + ".tests.json"), "w") as f:
                        json.dump(doc, f)
            r = tr.load_bundles(sorted(os.path.join(d, f) for f in os.listdir(d)))["U/A/testX"]
        return r["runs"], r["outcome"], r["retried"], r["timed_out"]

    # Catches a stop in one of a changed test's repeats (a Repetition's message) not marked.
    def test_a_stop_in_a_repetition_is_marked(self):
        stop = {"nodeType": "Failure Message", "name": "Test exceeded execution time allowance of 3 minutes"}
        case = {"nodeType": "Test Case", "name": "testX()", "result": "Failed", "children": [
            {"nodeType": "Repetition", "result": "Passed", "durationInSeconds": 55.1},
            {"nodeType": "Repetition", "result": "Failed", "durationInSeconds": 185.2, "children": [stop]}]}
        (r,) = tr.xcresult_tests({"testNodes": [case]}).values()
        self.assertEqual((r["runs"], r["outcome"], r["timed_out"]), ([55.1, 185.2], "failed", True))

    # Catches the rerun merged before its first try (its file sorts first), a passed rerun reported
    # as failed, a failed or skipped one as passed, the first try or the timeout lost, and a later
    # failure in the changed tests' repeat hidden by the rerun's pass.
    def test_both_tries_are_kept_and_the_second_decides(self):
        self.assertEqual(self.times(("Passed", 57)), ([180, 57], "passed", True, True))
        self.assertEqual(self.times(("Failed", 20, "XCTAssertTrue failed")), ([180, 20], "failed", False, True))
        self.assertEqual(self.times(("Skipped", 1)), ([180, 1], "failed", False, True))
        self.assertEqual(self.times(None), ([180], "failed", False, True))
        _, outcome, _, timed_out = self.times(("Passed", 57), repeat=("Failed", 9, "XCTAssertTrue failed"))
        self.assertEqual((outcome, timed_out), ("failed", True))


class GoTests(unittest.TestCase):
    # Catches subtests counted as tests, a lost marker, and a log that drops a
    # failure's detail, a build error, a non-JSON line or the output of a test
    # the binary never finished (os.Exit), or that shows passing output.
    def test_go_json(self):
        printed = []
        with open(os.path.join(DATA, "go.json")) as f:
            tests, pkgs = tr.go_tests(f, "example.com/m", printed.append)
        self.assertEqual(sorted(tests), ["a.TestFails", "a.TestFast", "a.TestMarkedSlow",
                                         "a.TestPassesWithOutput", "a.TestUnmarkedSlow"])
        self.assertGreater(pkgs["a"]["duration"], 2.2)
        self.assertEqual(pkgs["b"]["outcome"], "failed")
        self.assertEqual(tr.over_budget(tests, tr.go_slow(os.path.join(DATA, "gomod"))), ["a.TestUnmarkedSlow"])
        log = "\n".join(printed)
        for want in ("the failure detail", "undefined: undefined", "go: a non-JSON line", "FAIL\texample.com/m/a",
                     "the detail before the exit"):
            self.assertIn(want, log)
        self.assertNotIn("hidden on pass", log)


class LintTests(unittest.TestCase):
    # Catches a missed sleep or yield, a hit reported despite its marker (same
    # line or a comment line above) or for a comment, a string or a fake
    # clock's func sleep, and a trailing marker that leaks to the next line.
    def test_waits(self):
        hits = tr.lint([os.path.join(DATA, "lint")])
        self.assertEqual([(k, n) for k, _, n, _ in hits], [("sleep", 3), ("yield", 9), ("sleep", 11)])


if __name__ == "__main__":
    unittest.main()
