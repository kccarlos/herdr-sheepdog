"""Unit tests for changes.py. Run: python3 -m unittest discover -s scripts/changelog"""
import os
import sys
import tempfile
import unittest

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
        return self._added.get(path)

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


if __name__ == "__main__":
    unittest.main()
