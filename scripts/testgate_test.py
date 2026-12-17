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


if __name__ == "__main__":
    unittest.main()
