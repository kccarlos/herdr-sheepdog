"""Tests for testreport.py on saved CI output (testdata/testreport):
a real xcresulttool tests document cut down to nine cases, and the go test
-json of a small module (testdata/testreport/gomod).
Run: python3 -I -m unittest discover -s scripts -p 'testreport_test.py'
"""
import json, os, unittest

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
