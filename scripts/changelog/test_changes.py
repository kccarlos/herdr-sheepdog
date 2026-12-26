"""Unit tests for changes.py. Run: python3 -m unittest discover -s scripts/changelog"""
import contextlib
import io
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import changes  # noqa: E402


def entry(slug="x", body="A thing you can do. It does more.", **meta):
    fm = {"kind": "new", "weight": "minor", "product": "computer"}
    fm.update(meta)
    text = "---\n%s\n---\n%s\n" % ("\n".join("%s: %s" % kv for kv in fm.items() if kv[1] is not None), body)
    return changes.parse(slug, text)


class FakeGit(changes.Git):
    """A history: the commit that added each file, the tags that contain each commit, tag dates."""

    def __init__(self, added=None, contains=None, dates=None):
        super().__init__("/nowhere")
        self._added, self._tags, self._dates = added or {}, contains or {}, dates or {}

    def added(self, path):
        return (self._added[path],) if path in self._added else ()

    def run(self, *args):
        if args[:2] == ("tag", "--contains"):
            return "\n".join(self._tags.get(args[2], []))
        return ""


class ParseTest(unittest.TestCase):
    def test_front_matter_and_headline(self):
        e = entry(body="Linux on ARM. The installer has ARM64 builds.", version="v0.1.37", date="2026-12-13")
        self.assertEqual((e.kind, e.weight, e.product, e.version, e.date), ("new", "minor", "computer", "v0.1.37", "2026-12-13"))
        self.assertEqual(e.headline, "Linux on ARM.")
        self.assertEqual(e.detail, "The installer has ARM64 builds.")

    def test_a_version_inside_a_sentence_is_not_its_end(self):
        e = entry(body="Sheepdog 0.1.6 needs app 0.1.15 or later. Update both.")
        self.assertEqual(e.headline, "Sheepdog 0.1.6 needs app 0.1.15 or later.")

    def test_bad_front_matter_fails(self):
        with self.assertRaisesRegex(changes.ChangeError, "no front matter"):
            changes.parse("x", "Just text.")
        with self.assertRaisesRegex(changes.ChangeError, "no closing"):
            changes.parse("x", "---\nkind: new\nText.")
        with self.assertRaisesRegex(changes.ChangeError, "not key: value"):
            changes.parse("x", "---\nkind new\n---\nText.")


class CreditTest(unittest.TestCase):
    def test_every_place_prints_the_reporters_name(self):
        e = entry(product="both", credit="Zoë O'Quill", version="v0.1.37", app_version="0.2.1", date="2026-12-13")
        self.assertEqual(changes.lint(e), [])
        for text in (changes.changelog([e]), changes.release_notes([e], "v0.1.37"), changes.testflight([e], "ios-v0.2.1")):
            self.assertIn("It does more. Thanks to Zoë O'Quill.", text)
        self.assertEqual(entry(body="One sentence.", credit="Zoë").detail, "Thanks to Zoë.")
        self.assertNotIn("Thanks", changes.changelog([entry()]))

    def test_a_credit_is_a_plain_name(self):
        for bad in ("", "@zoe", "[Zoe](https://example.com)", "<b>Zoe</b>", "zoe@example.com", "a_b", "Zoe.", "www.example.com", "Zoe www.example.com", "example.com/zoe", "Zoe: hi", "Z" * 70):
            self.assertRegex("\n".join(changes.lint(entry(credit=bad))), "credit is", bad)


class LintTest(unittest.TestCase):
    def test_a_good_entry_passes(self):
        self.assertEqual(changes.lint(entry(docs="factory#what-you-need"), {"factory"}), [])

    def test_each_problem_is_named(self):
        cases = [  # entry, expected
            (entry(kind="feature"), "kind must be one of"),
            (entry(weight="huge"), "weight must be one of"),
            (entry(product="phone"), "product must be one of"),
            (entry(version="0.1.38"), "not a daemon tag"),
            (entry(product="app", app_version="v0.2.16"), "not an app version"),
            (entry(date="2026-13-01"), "not YYYY-MM-DD"),
            (entry(app_version="0.2.16"), "a computer change has no app_version"),
            (entry(product="app", version="v0.1.38"), "an app change has no version"),
            (entry(docs="Show Screen"), "not page or page#anchor"),
            (entry(docs="nowhere"), "not a user doc"),
            (entry(colour="blue"), "unknown field 'colour'"),
            (entry(body=""), "no text"),
            (entry(body="No full stop at the end"), "end it with a full stop"),
            (entry(body="See [the docs](x.md)."), "plain text only"),
            (entry(body="Faster asks (14.3)."), "means nothing to a user"),
            (entry(body="Adds /api/turn for the app."), "means nothing to a user"),
            (entry(body="Long. " + "word " * 100), "characters"),
            (entry(slug="Bad_Name"), "lower-case"),
        ]
        for e, expected in cases:
            with self.subTest(expected):
                errors = changes.lint(e, {"factory"})
                self.assertTrue(any(expected in x for x in errors), errors)

    def test_the_files_in_the_repository_pass(self):
        self.assertEqual(changes.check(), [])


class ResolveTest(unittest.TestCase):
    GIT = dict(added={"changes/a.md": "c1", "changes/b.md": "c2", "changes/c.md": "c3"},
               contains={"c1": ["v0.1.40", "v0.1.39", "ios-v0.2.22", "ios-v0.2.21", "v0.1.39-rc1"], "c2": ["ios-v0.2.21"], "c3": []},
               dates={"v0.1.39": "2026-12-20", "ios-v0.2.21": "2026-12-22"})

    def git(self):
        return FakeGit(**self.GIT)

    def test_versions_and_date_come_from_the_first_tags(self):
        e = changes.resolve(entry("a", product="both"), self.git())
        self.assertEqual((e.version, e.app_version, e.date), ("v0.1.39", "0.2.21", "2026-12-22"))
        self.assertTrue(e.released)

    def test_a_computer_change_takes_the_daemon_tag_only(self):
        e = changes.resolve(entry("a"), self.git())
        self.assertEqual((e.version, e.app_version, e.date), ("v0.1.39", None, "2026-12-20"))

    def test_a_change_waits_for_every_part_it_needs(self):
        e = changes.resolve(entry("b", product="both"), self.git())
        self.assertFalse(e.released)  # the app shipped, the daemon not yet
        self.assertEqual(e.app_version, "0.2.21")

    def test_untagged_and_uncommitted_changes_are_unreleased(self):
        for slug in ("c", "new"):
            with self.subTest(slug):
                self.assertFalse(changes.resolve(entry(slug), self.git()).released)

    def test_explicit_versions_win(self):
        e = changes.resolve(entry("a", version="v0.1.6", date="2026-10-24"), self.git())
        self.assertEqual((e.version, e.date), ("v0.1.6", "2026-10-24"))

    def test_load_reads_the_folder_and_skips_the_readme(self):
        d = tempfile.mkdtemp()
        for name, text in {"README.md": "# not an entry", "a.md": "---\nkind: new\nweight: major\nproduct: computer\n---\nA.\n",
                           "notes.txt": "x"}.items():
            with open(os.path.join(d, name), "w") as f:
                f.write(text)
        self.assertEqual([e.slug for e in changes.load(d, self.git())], ["a"])
        with open(os.path.join(d, "bad.md"), "w") as f:
            f.write("---\nkind: wrong\nweight: major\nproduct: computer\n---\nB.\n")
        with self.assertRaisesRegex(changes.ChangeError, "kind must be one of"):
            changes.load(d, self.git())


def released(slug, kind="new", weight="minor", product="computer", version="v0.1.38", app="0.2.19", date="2026-12-16", docs=None, body=None):
    return entry(slug, body=body or "%s headline. Detail." % slug.capitalize(), kind=kind, weight=weight, product=product,
                 version=version if product != "app" else None, app_version=app if product != "computer" else None, date=date, docs=docs)


ENTRIES = [
    released("fold", product="app", app="0.2.14", date="2026-12-11"),
    released("picker", kind="better", product="both"),
    released("screen", weight="major", product="app", app="0.2.16", date="2026-12-14", docs="show-screen"),
    released("upgrade", kind="breaking", weight="major", product="both", version="v0.1.6", app="0.1.15", date="2026-10-24"),
    released("first", weight="major", version="v0.1.0", date="2026-10-15"),
    released("arm", version="v0.1.37", date="2026-12-13", docs="install"),
    entry("soon", body="Not shipped yet."),
]


class RenderTest(unittest.TestCase):
    def test_order_unreleased_then_months_breaking_and_major_first(self):
        self.assertEqual([e.slug for e in changes.order(ENTRIES)], ["soon", "screen", "arm", "fold", "picker", "upgrade", "first"])

    def test_months_and_the_first_release(self):
        groups = changes.months(ENTRIES)
        self.assertEqual([k for k, _ in groups], ["2026-12", "2026-10", "first-release"])
        self.assertEqual(changes.month_name("2026-12"), "December 2026")
        self.assertEqual(changes.month_name("first-release"), "October 15, 2026: the first release")
        self.assertEqual(changes.span(groups[0][1]), "Sheepdog 0.1.37 to 0.1.38 · app 0.2.14 to 0.2.19")

    def test_changelog_markdown(self):
        md = changes.changelog(ENTRIES, site="https://s/")
        self.assertTrue(md.startswith("# Changelog\n"))
        self.assertIn("do not edit it", md)
        self.assertLess(md.index("## Unreleased"), md.index("## December 2026"))
        self.assertLess(md.index("## October 2026"), md.index("## October 15, 2026: the first release"))
        self.assertIn("- **New: Screen headline.** Detail. *(app 0.2.16, 2026-12-14)* [Docs](https://s/docs/show-screen/)", md)
        self.assertIn("- **Better: Picker headline.** Detail. *(Sheepdog 0.1.38 + app 0.2.19, 2026-12-16)*", md)
        self.assertIn("- **Upgrade note: Upgrade headline.**", md)
        self.assertIn("- **New: Not shipped yet.**", md)

    def test_docs_links_fall_back_to_the_pages_the_site_has(self):
        old = {"README": set(), "iphone-app": {"show-screen-mac", "on-ipad"}, "quick-start": {"install"}, "desktop": set()}
        new = {"README": set(), "show-screen": {"needs"}, "phone": set(), "install": set(), "mac": set()}
        cases = [  # target, pages, want
            ("show-screen", old, ("iphone-app", "show-screen-mac")),
            ("show-screen", new, ("show-screen", "")),
            ("show-screen#needs", new, ("show-screen", "needs")),
            ("show-screen#gone", new, ("show-screen", "")),
            ("ipad", old, ("iphone-app", "on-ipad")),
            ("install", old, ("quick-start", "install")),
            ("mac", old, ("desktop", "")),
            ("overview", old, ("README", "")),
            ("config", old, None),
        ]
        for target, pages, want in cases:
            with self.subTest(target):
                self.assertEqual(changes.resolve_docs(target, pages), want)
        md = changes.changelog(ENTRIES, site="https://s/", pages=old)
        self.assertIn("[Docs](https://s/docs/iphone-app/#show-screen-mac)", md)
        self.assertIn("[Docs](https://s/docs/quick-start/#install)", md)

    def test_heading_ids_match_the_site_renderer(self):
        ids = changes.heading_ids("# T\n\n## Show screen (Mac)\n\n```\n## not a heading\n```\n\n## What `it` does\n\n## Show screen (Mac)\n")
        self.assertEqual(ids, {"t", "show-screen-mac", "what-it-does", "show-screen-mac-1"})

    def test_release_notes_list_the_tag_only(self):
        notes = changes.release_notes(ENTRIES, "v0.1.38", site="https://s/")
        self.assertTrue(notes.startswith("## What's new in v0.1.38\n\n"))
        self.assertIn("- **Better: Picker headline.** Detail. *(needs app 0.2.19 or later)*", notes)
        self.assertNotIn("Screen", notes)  # app only
        self.assertNotIn("Arm", notes)  # another release
        self.assertEqual(changes.release_notes(ENTRIES, "v0.1.35"), "")

    def test_testflight_text(self):
        text = changes.testflight(ENTRIES, "ios-v0.2.19")
        self.assertIn("New in Sheepdog 0.2.19:", text)
        self.assertIn("- Better: Picker headline. Detail. Needs Sheepdog 0.1.38 or later on your computer.", text)
        self.assertNotIn("`", text)
        self.assertIn("nothing new to try", changes.testflight(ENTRIES, "ios-v0.2.20"))
        with self.assertRaises(changes.ChangeError):
            changes.testflight(ENTRIES, "v0.1.38")

    def test_a_change_for_both_parts_is_in_each_sides_notes_when_that_side_ships(self):
        daemon_first = entry("pair", body="Pair headline. Detail.", product="both", version="v0.1.40")
        app_first = entry("sheet", body="Sheet headline. Detail.", product="both", app_version="0.2.30")
        self.assertFalse(daemon_first.released or app_first.released)
        self.assertIn("Pair headline.", changes.release_notes([daemon_first, app_first], "v0.1.40"))
        self.assertNotIn("Sheet", changes.release_notes([daemon_first, app_first], "v0.1.40"))
        text = changes.testflight([daemon_first, app_first], "ios-v0.2.30")
        self.assertIn("Sheet headline.", text)
        self.assertNotIn("Pair", text)

    def test_testflight_text_stays_under_the_limit(self):
        many = [released("e%d" % i, product="app", app="0.3.0", body="A long headline. " + "x" * 300) for i in range(30)]
        self.assertLess(len(changes.testflight(many, "ios-v0.3.0")), 4000)


class CommittedChangelogTest(unittest.TestCase):
    def test_changelog_md_is_generated(self):
        with open(os.path.join(changes.ROOT, "CHANGELOG.md"), encoding="utf-8") as f:
            text = f.read()
        self.assertIn("generated from", text)
        self.assertIn("## October 15, 2026: the first release", text)


def change(kind="new", product="computer", docs=None, text="A thing you can do."):
    return "---\nkind: %s\nweight: minor\nproduct: %s\n%s---\n%s\n" % (kind, product, "docs: %s\n" % docs if docs else "", text)


class ReleaseTest(unittest.TestCase):
    """A real git history in a temporary folder: v0.1.0 ships a.md; b.md (with a docs anchor
    only HEAD has) and the app's c.md are not released yet. The release prep writes
    CHANGELOG.md with --as-tag, then the tag is cut and the gate checks it."""

    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root)
        for p in (mock.patch.dict(os.environ, {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
                                               "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
                                               "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"}),
                  mock.patch.object(changes, "ROOT", self.root)):
            p.start()
            self.addCleanup(p.stop)
        self.git("init", "-q")
        self.commit("2026-12-01", {"changes/a.md": change(), "docs/README.md": "[X](x.md)\n", "docs/x.md": "# X\n"})
        self.git("tag", "v0.1.0")
        self.base = self.commit("2026-12-10", {"changes/b.md": change("better", docs="x#new", text="Better b."),
                                               "changes/c.md": change(product="app", text="App c."),
                                               "docs/x.md": "# X\n\n## New\n"})

    def git(self, *args):
        return subprocess.run(["git", "-C", self.root] + list(args), check=True, capture_output=True, text=True).stdout

    def commit(self, date, files):
        for name, text in files.items():
            os.makedirs(os.path.dirname(os.path.join(self.root, name)), exist_ok=True)
            with open(os.path.join(self.root, name), "w") as f:
                f.write(text)
        self.git("add", "-A")
        when = date + "T12:00:00+00:00"
        with mock.patch.dict(os.environ, {"GIT_AUTHOR_DATE": when, "GIT_COMMITTER_DATE": when}):
            self.git("commit", "-q", "--allow-empty", "-m", "c " + date)
        return self.git("rev-parse", "HEAD").strip()

    def untag(self, tag):
        """Each row starts with no tag left by the row before, even a failed one."""
        subprocess.run(["git", "-C", self.root, "tag", "-d", tag], capture_output=True)

    def main(self, *argv):
        """(stdout, the error it exits with or None)."""
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            try:
                changes.main(list(argv))
            except SystemExit as e:
                return out.getvalue(), str(e.code)
        return out.getvalue(), None

    def test_as_tag_writes_what_the_tag_will_have(self):
        cases = [  # tag, released lines, still unreleased
            ("v0.1.1", ["- **Better: Better b.** *(Sheepdog 0.1.1, 2026-12-11)* [Docs](%sdocs/x/#new)" % changes.SITE],
             "App c."),
            ("ios-v0.2.0", ["- **New: App c.** *(app 0.2.0, 2026-12-11)*"], "Better b."),
        ]
        for tag, lines, unreleased in cases:
            with self.subTest(tag):
                self.untag("v0.1.1"), self.untag("ios-v0.2.0")
                self.git("checkout", "-q", "-B", "prep-" + tag, self.base)
                prep, err = self.main("changelog", "--as-tag", tag, "--date", "2026-12-11")
                self.assertIsNone(err)
                for line in lines:
                    self.assertIn(line, prep)
                self.assertIn(unreleased, prep.split("## Unreleased")[1].split("\n## ")[0])
                self.commit("2026-12-11", {"CHANGELOG.md": prep})
                self.git("tag", tag)
                self.assertEqual(self.main("changelog"), (prep, None))  # the same once the tag exists

    def test_the_gate(self):
        late = {"changes/d.md": change(text="Merged after the prep.")}
        cases = [  # name, prep date, CHANGELOG.md edit, commit date, merged after the prep, main before the tag, gate
            ("tagged the day of the prep", "2026-12-11", None, "2026-12-11", None, True, True),
            ("tagged two days after the prep", "2026-12-11", None, "2026-12-13", None, True, True),
            ("no prep: make changelog without TAG", None, None, "2026-12-11", None, True, False),
            ("a prep three weeks before the tag", "2026-11-20", None, "2026-12-11", None, True, False),
            # Not on the PR check: an unrelated PR must not fail between a prep and its tag.
            ("a change merged after the prep", "2026-12-11", None, "2026-12-11", late, True, False),
            ("an edit by hand to the coming release", "2026-12-11", ("Better b.", "Better b, by hand."), "2026-12-11", None, True, False),
            ("an edit by hand to an older release", "2026-12-11", ("A thing you can do.", "A thing, by hand."), "2026-12-11", None, False, False),
        ]
        for name, prep_date, hand, date, after, main_ok, passes in cases:
            with self.subTest(name):
                self.untag("v0.1.1")
                self.git("checkout", "-q", "-B", "row", self.base)
                prep = self.main("changelog", *(["--as-tag", "v0.1.1", "--date", prep_date] if prep_date else []))[0]
                if hand:
                    prep = prep.replace(*hand)
                self.commit(date, {"CHANGELOG.md": prep})
                if after:
                    self.commit(date, after)
                self.assertEqual(self.main("check-changelog")[1] is None, main_ok)  # the prep, merged, before the tag
                self.git("tag", "v0.1.1")
                out, err = self.main("check-changelog", "--tag", "v0.1.1")
                if passes:
                    self.assertIsNone(err, err)
                    self.assertIsNone(self.main("check-changelog")[1])  # and on main after the tag
                else:
                    self.assertIn("not current for v0.1.1", err or "")
                    self.assertIn('make changelog TAG="v0.1.1 ios-v0.1.1"', err)
                    self.assertIn("git push --delete origin v0.1.1 ios-v0.1.1", err)
                    self.assertIn("not what make changelog writes", self.main("check-changelog")[1] or "")

    def test_a_prep_keeps_a_waiting_prep_of_the_other_kind(self):
        self.untag("v0.1.1"), self.untag("ios-v0.2.0")
        self.git("checkout", "-q", "-B", "two-preps", self.base)
        self.commit("2026-12-11", {"CHANGELOG.md": self.main("changelog", "--as-tag", "ios-v0.2.0", "--date", "2026-12-11")[0]})
        app, daemon = "*(app 0.2.0, 2026-12-11)*", "*(Sheepdog 0.1.1, 2026-12-12)*"
        cases = [  # args, in the output, not in it
            (["--as-tag", "v0.1.1", "--date", "2026-12-12"], [app, daemon], []),
            ([], [app], ["Sheepdog 0.1.1"]),
            (["--as-tag", "ios-v0.2.1", "--date", "2026-12-12"], ["*(app 0.2.1, 2026-12-12)*"], ["app 0.2.0"]),  # a new version replaces it
        ]
        for args, present, absent in cases:
            with self.subTest(args):
                out, err = self.main("changelog", *args)
                self.assertIsNone(err)
                for text in present:
                    self.assertIn(text, out)
                for text in absent:
                    self.assertNotIn(text, out)
        self.commit("2026-12-12", {"CHANGELOG.md": self.main("changelog", "--as-tag", "v0.1.1", "--date", "2026-12-12")[0]})
        for tag in ("v0.1.1", "ios-v0.2.0"):
            self.git("tag", tag)
            self.assertIsNone(self.main("check-changelog", "--tag", tag)[1])

    def test_a_prep_may_move_the_docs_links_of_older_releases(self):
        """The coming release takes a page off the website: the prep's links already go to the
        page that has its words now, and neither the PR check nor the gate may refuse that."""
        self.untag("v0.1.1"), self.untag("v0.1.2")
        self.git("checkout", "-q", "-B", "moved", self.base)
        self.commit("2026-12-11", {"changes/e.md": change(docs="ipad", text="On the iPad."), "docs/ipad.md": "# iPad\n",
                                   "docs/phone.md": "# Phone\n", "docs/README.md": "[X](x.md) [P](phone.md) [I](ipad.md)\n"})
        self.git("tag", "v0.1.1")
        self.addCleanup(self.untag, "v0.1.1")
        self.commit("2026-12-12", {"docs/README.md": "[X](x.md) [P](phone.md)\n", "changes/f.md": change(text="New f.")})
        prep = self.main("changelog", "--as-tag", "v0.1.2", "--date", "2026-12-12")[0]
        self.assertIn("docs/phone/", prep)
        self.commit("2026-12-12", {"CHANGELOG.md": prep})
        self.assertIsNone(self.main("check-changelog")[1])
        self.git("tag", "v0.1.2")
        self.addCleanup(self.untag, "v0.1.2")
        self.assertIsNone(self.main("check-changelog", "--tag", "v0.1.2")[1])
        self.commit("2026-12-12", {"CHANGELOG.md": prep.replace("docs/phone/", "docs/ipad/")})
        self.assertIsNotNone(self.main("check-changelog")[1])  # no prep waits: links count again

    def test_a_squash_merged_file_on_a_stacked_branch_is_released(self):
        """The branch keeps its own commit of d.md, main has the tagged squash of it, and main
        is merged into the branch: d.md was added twice, and only main's commit is in a tag."""
        self.untag("v0.1.1")
        self.git("checkout", "-q", "-B", "stacked", self.base)
        self.commit("2026-12-11", {"changes/d.md": change(text="Squashed d."), "stacked.txt": "more work"})
        self.git("checkout", "-q", "-B", "squashed", self.base)
        self.commit("2026-12-12", {"changes/d.md": change(text="Squashed d.")})
        self.git("tag", "v0.1.1")
        self.addCleanup(self.untag, "v0.1.1")
        current = self.main("changelog")[0]
        self.assertIn("Squashed d.** *(Sheepdog 0.1.1, 2026-12-12)*", current)
        self.git("checkout", "-q", "stacked")
        self.git("merge", "-q", "--no-edit", "squashed")
        self.assertEqual(self.main("changelog"), (current, None))

    def test_a_file_deleted_and_added_again_keeps_its_first_release(self):
        self.untag("v0.1.1")
        self.git("checkout", "-q", "-B", "again", self.base)
        os.remove(os.path.join(self.root, "changes", "a.md"))
        self.commit("2026-12-11", {})
        self.commit("2026-12-12", {"changes/a.md": change()})
        self.git("tag", "v0.1.1")
        self.addCleanup(self.untag, "v0.1.1")
        self.assertIn("A thing you can do.** *(Sheepdog 0.1.0, 2026-12-01)*", self.main("changelog")[0])

    def test_the_gate_needs_the_tag_and_the_whole_history(self):
        self.untag("v0.1.1")
        self.git("checkout", "-q", "-B", "history", self.base)
        self.commit("2026-12-11", {"CHANGELOG.md": self.main("changelog")[0]})
        self.assertIn("no tag v0.1.1 here", self.main("check-changelog", "--tag", "v0.1.1")[1] or "")
        shallow = os.path.join(self.root, "..", os.path.basename(self.root) + "-shallow")
        self.addCleanup(shutil.rmtree, shallow, True)
        subprocess.run(["git", "clone", "-q", "--depth", "1", "file://" + self.root, shallow], check=True, capture_output=True)
        with mock.patch.object(changes, "ROOT", shallow):
            self.assertIn("this clone is shallow", self.main("check-changelog")[1] or "")


class ReleaseWorkflowTest(unittest.TestCase):
    def jobs(self):
        with open(os.path.join(changes.ROOT, ".github", "workflows", "release.yml"), encoding="utf-8") as f:
            jobs_text = f.read().split("\njobs:\n", 1)[1]
        jobs = dict(re.findall(r"(?m)^  ([\w-]+):\n((?:(?:    .*)?\n)*)", jobs_text))
        needs = {name: set(re.findall(r"[\w-]+", (re.search(r"(?m)^    needs:(.*)$", body) or [None, ""])[1]))
                 for name, body in jobs.items()}
        return jobs, needs

    def test_the_github_release_waits_for_a_newcomers_path(self):
        jobs, needs = self.jobs()
        self.assertIn("sh scripts/newcomer.sh release", jobs.get("newcomer", ""))
        # Its failure must fail the job: nothing after the command, no continue-on-error.
        self.assertNotRegex(jobs["newcomer"], r"continue-on-error|newcomer\.sh release *[^ \n]")
        publishing = [name for name, body in jobs.items() if "action-gh-release" in body]
        self.assertTrue(publishing)
        for name in publishing:
            with self.subTest(name):
                self.assertIn("newcomer", needs[name])
                # A status function would run it after a failure; a build of its own would publish other files.
                self.assertNotRegex(jobs[name], r"always\(|cancelled\(|failure\(|release-build")

    def test_every_release_job_waits_for_the_changelog_gate(self):
        jobs, needs = self.jobs()
        self.assertIn("check-changelog --tag", jobs["changelog"])
        for name in jobs:
            seen, todo = set(), [name]
            while todo:
                job = todo.pop()
                seen.add(job)
                todo += needs[job] - seen
            with self.subTest(name):
                self.assertIn("changelog", seen)


if __name__ == "__main__":
    unittest.main()
