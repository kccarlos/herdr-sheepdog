"""Unit tests for pr_check.py. Run: python3 -m unittest discover -s scripts/changelog"""
import json
import os
import subprocess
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


class TitleTest(unittest.TestCase):
    def test_conventional_titles_pass(self):
        types = "feat fix docs test refactor ci build perf chore style revert".split()
        for t in ["%s: x" % k for k in types] + ["docs: a typo", "feat(ios): x", "fix(web,panel)!: x", "build(deps): bump x", "chore!: x"]:
            self.assertIsNone(pr_check.title_problem(t), t)

    def test_other_titles_fail(self):
        for t in ["SDF-72: Test: x", "SDF-72: test: x", "Launch film on the site", "Feat: x", "feat(ios) x", "feat:x", "feature: x", "", None]:
            self.assertIn("Conventional Commit", pr_check.title_problem(t) or "", t)


class TrailerTest(unittest.TestCase):
    LINK = "https://claude.ai/code/" + "session_01abc"

    def test_the_description(self):
        for body in ["## Why\n\n" + self.LINK, "x\r\nCo-authored-by: A <a@b.c>\r\n", "Claude-Session: x", "claude-session: x"]:
            self.assertEqual(len(pr_check.trailer_problems(body, [])), 1, body)
        for body in [None, "", "Drops the `Co-authored-by:` line", "docs: https://claude.ai/code"]:
            self.assertEqual(pr_check.trailer_problems(body, []), [], body)

    def test_the_commits(self):
        co = "fix: x\n\nCo-authored-by: A <a@b.c>"
        self.assertEqual(len(pr_check.trailer_problems("", [("a" * 40, "A", co), ("b" * 40, "A", "fix: x")])), 1)
        self.assertEqual(len(pr_check.trailer_problems("", [("a" * 40, "A", "fix: x\n\nClaude-Session: " + self.LINK)])), 1)

    def test_githubs_own_co_author_line_passes_but_a_session_link_does_not(self):
        co = "fix: x (#1)\n\nCo-authored-by: A <a@users.noreply.github.com>"
        self.assertEqual(pr_check.trailer_problems("", [("a" * 40, "GitHub", co)]), [])
        self.assertEqual(len(pr_check.trailer_problems("", [("a" * 40, "GitHub", co + "\n" + self.LINK)])), 1)


class MergeCommitTest(unittest.TestCase):
    """main() on a real checkout like CI's: HEAD merges the PR's one commit into the base."""

    def run_on(self, message, count=1, committer="t"):
        def git(*a):
            return subprocess.run(["git", "-c", "user.name=" + committer, "-c", "user.email=t@example.com", *a], cwd=d,
                                  check=True, capture_output=True, text=True).stdout.strip()
        with tempfile.TemporaryDirectory() as d:
            git("init", "-q", "-b", "main")
            git("commit", "-q", "--allow-empty", "-m", "fix: old\n\nCo-authored-by: A <a@b.c>")
            git("switch", "-q", "-c", "pr")
            git("commit", "-q", "--allow-empty", "-m", message)
            sha = git("rev-parse", "HEAD")
            git("switch", "-q", "main")
            git("commit", "-q", "--allow-empty", "-m", "Newer on main\n\nCo-authored-by: A <a@b.c>")
            git("merge", "-q", "--no-ff", "-m", "Merge pr into main", "pr")
            event = os.path.join(d, "event.json")
            with open(event, "w") as f:
                json.dump({"pull_request": {"title": "docs: x", "body": "", "commits": count, "head": {"sha": sha}}}, f)
            cwd = os.getcwd()
            os.chdir(d)
            try:
                with mock.patch("sys.stdout") as out, self.assertRaises(SystemExit) as end:
                    pr_check.main(["--event", event])
            finally:
                os.chdir(cwd)
        return end.exception.code, "".join(c.args[0] for c in out.write.call_args_list)

    def test_only_the_prs_own_commits_count(self):
        self.assertEqual(self.run_on("docs: x")[0], 0)
        code, out = self.run_on("docs: x\n\nCo-authored-by: A <a@b.c>")
        self.assertEqual((code, out.count("::error")), (1, 1), out)
        self.assertEqual(self.run_on("docs: x\n\nCo-authored-by: A <a@b.c>", committer="GitHub")[0], 0)

    def test_the_subject_of_an_only_commit(self):
        code, out = self.run_on("Fix the thing")
        self.assertEqual(code, 1)
        self.assertIn("only commit is 'Fix the thing'", out)
        self.assertEqual(self.run_on("Fix the thing", count=2)[0], 0)


class MainTest(unittest.TestCase):
    def run_main(self, pr, files, commits=()):
        path = os.path.join(tempfile.mkdtemp(), "event.json")
        with open(path, "w") as f:
            json.dump({"pull_request": pr}, f)
        with mock.patch.object(pr_check, "changed_files", return_value=files) as diff, \
                mock.patch.object(pr_check, "pr_commits", return_value=commits), \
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

    def test_a_bad_title_or_commit_fails_beside_a_good_changelog(self):
        code, _, out = self.run_main({"title": "SDF-1: Engine"}, [])
        self.assertEqual(code, 1)
        self.assertIn("::error title=Pull request::title:", out)
        code, _, out = self.run_main({"title": "docs: x"}, [], [("abcdef0123", "A", "docs: x\n\nCo-Authored-By: A <a@b.c>")])
        self.assertEqual(code, 1)
        self.assertIn("commit abcdef01 ", out)

    def test_no_diff_for_a_title_that_needs_nothing(self):
        code, diffed, _ = self.run_main({"title": "docs: a typo"}, [])
        self.assertEqual((code, diffed), (0, False))


if __name__ == "__main__":
    unittest.main()
