"""Unit tests for scripts/site/build.py. Run: python3 -m unittest discover -s scripts/site"""
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import build  # noqa: E402


class SubTest(unittest.TestCase):
    def test_fills_keys_and_fails_on_a_missing_one(self):
        self.assertEqual(build.sub("a {{x}} b", {"x": "1"}, "t"), "a 1 b")
        with self.assertRaisesRegex(build.BuildError, "t: no value for {{y}}"):
            build.sub("{{x}}{{y}}", {"x": "1"}, "t")

    def test_strings_may_use_the_build_values(self):
        strings = build.resolve({"lead": "at {{tag}}"}, {"tag": "v0.1.36"})
        self.assertEqual(strings["lead"], "at v0.1.36")


class StringsTest(unittest.TestCase):
    def test_strings_are_plain_text_for_translators(self):
        for key, value in build.strings("en").items():
            with self.subTest(key):
                self.assertNotRegex(value, "[<>]", "markup belongs in the templates")


class FloorTest(unittest.TestCase):
    def test_versions_compare_as_numbers(self):
        self.assertLess(build.version("v0.1.9"), build.version("v0.1.36"))

    def test_deploy_refuses_a_tag_older_than_the_floor(self):
        cases = [  # tag, preview, refused
            ("v0.1.35", False, True),
            (build.DEPLOY_FLOOR, False, False),
            ("v0.2.0", False, False),
            ("v0.1.35", True, False),
        ]
        for tag, preview, refused in cases:
            with self.subTest(tag=tag, preview=preview):
                if refused:
                    with self.assertRaisesRegex(build.BuildError, "older than"):
                        build.check_floor(tag, preview)
                else:
                    build.check_floor(tag, preview)

    def test_a_tag_that_is_not_a_release_is_refused(self):
        with self.assertRaises(build.BuildError):
            build.check_floor("main", True)


class BuildTest(unittest.TestCase):
    def build(self, preview):
        out = tempfile.mkdtemp()
        build.build(out, "v0.1.36", preview)
        with open(os.path.join(out, "index.html"), encoding="utf-8") as f:
            return out, f.read()

    def test_home_is_whole(self):
        out, html = self.build(False)
        self.assertIn('<html lang="en">', html)
        self.assertNotIn("{{", html)
        self.assertIn("/v0.1.36/", html)
        self.assertTrue(os.path.exists(os.path.join(out, "static", "site.css")))
        self.assertFalse(os.path.exists(os.path.join(out, "PREVIEW")))
        self.assertNotIn("noindex", html)

    def test_preview_is_marked_not_deployable(self):
        out, html = self.build(True)
        self.assertTrue(os.path.exists(os.path.join(out, "PREVIEW")))
        self.assertIn('content="noindex"', html)


if __name__ == "__main__":
    unittest.main()
