"""Unit tests for pr_check.py. Run: python3 -m unittest discover -s scripts/changelog"""
import json
import os
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pr_check  # noqa: E402


class DecideTest(unittest.TestCase):
    def test_which_titles_need_a_changes_file(self):
        cases = [  # title, scope that needs a file (None: no file needed)
            ("feat(ios): fill screen for screen sharing (#971)", "ios"),
            ("fix(web): folder picker lists hidden folders", "web"),
            ("feat(factory)!: a new board", "factory"),
            ("feat(eval,panel): both", "panel"),
            ("fix(eval): a calibration bug", None),
            ("feat(site): a new website section", None),
            ("feat: no scope", None),
            ("docs(ios): the iPhone guide", None),
            ("refactor(web): split the handler", None),
            ("Feat(ios): capitalised is not a Conventional Commit", None),
            ("feat(ios) missing colon", None),
            ("", None),
        ]
        for title, scope in cases:
            with self.subTest(title):
                self.assertEqual(pr_check.needs_entry(title), scope)

    def test_the_decision(self):
        cases = [  # title, body, files, ok
            ("feat(ios): x", "", ["ios/A.swift", "changes/x.md"], True),
            ("feat(ios): x", "", ["ios/A.swift"], False),
            ("feat(ios): x", None, [], False),
            ("feat(ios): x", "", ["changes/README.md"], False),
            ("feat(ios): x", "", ["changes/deep/x.md"], False),
            ("feat(ios): x", "", ["changes/x.txt"], False),
            ("feat(ios): x", "Internal only.\n\nno-changelog", ["ios/A.swift"], True),
            ("feat(ios): x", "NO-CHANGELOG: a refactor", ["ios/A.swift"], True),
            ("feat(ios): x", "see no-changelogs-here", ["ios/A.swift"], False),
            # the template's own hint mentions no-changelog inside a comment
            ("feat(ios): x", "## User-facing change\n\n<!-- The changes file, or `no-changelog` and why. -->\n", ["ios/A.swift"], False),
            ("feat(ios): x", "<!-- hint -->\nno-changelog: refactor", ["ios/A.swift"], True),
            ("feat(ios): x", "<!-- unclosed no-changelog", ["ios/A.swift"], False),
            ("test(ios): x", "", ["ios/A.swift"], True),
            ("fix(bench): x", "", [], True),
        ]
        for title, body, files, ok in cases:
            with self.subTest(title=title, body=body, files=files):
                self.assertEqual(pr_check.decide(title, body, files)[0], ok)

    def test_the_failure_says_what_to_do(self):
        ok, message = pr_check.decide("feat(mac): a thing", "", [])
        self.assertFalse(ok)
        self.assertIn("scope mac", message)
        self.assertIn("changes/README.md", message)
        self.assertIn("no-changelog", message)

    def test_an_annotation_cannot_start_a_command(self):
        line = pr_check.annotation("feat(ios): 100%\n::add-mask::x\r")
        self.assertEqual(line.count("\n"), 0)
        self.assertEqual(line, "::error title=Changelog::feat(ios): 100%25%0A::add-mask::x%0D")


class MainTest(unittest.TestCase):
    def run_main(self, pr, files):
        path = os.path.join(tempfile.mkdtemp(), "event.json")
        with open(path, "w") as f:
            json.dump({"pull_request": pr}, f)
        with mock.patch.object(pr_check, "changed_files", return_value=files) as diff, \
                mock.patch("sys.stdout") as out, self.assertRaises(SystemExit) as end:
            pr_check.main(["--event", path])
        return end.exception.code, diff.called, "".join(c.args[0] for c in out.write.call_args_list)

    def test_reads_the_title_and_body_from_the_event_file(self):
        code, diffed, out = self.run_main({"title": "feat(ios): $(touch /tmp/pwned)", "body": None}, [])
        self.assertEqual(code, 1)
        self.assertTrue(diffed)
        self.assertIn("::error title=Changelog::", out)
        code, _, _ = self.run_main({"title": "feat(ios): x", "body": "no-changelog"}, [])
        self.assertEqual(code, 0)
        code, _, _ = self.run_main({"title": "feat(ios): x", "body": ""}, ["changes/x.md"])
        self.assertEqual(code, 0)

    def test_no_git_for_a_title_that_needs_nothing(self):
        code, diffed, _ = self.run_main({"title": "docs: a typo"}, [])
        self.assertEqual((code, diffed), (0, False))


if __name__ == "__main__":
    unittest.main()
