"""Unit tests for scripts/site/build.py. Run: python3 -m unittest discover -s scripts/site"""
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import build  # noqa: E402
from unittest import mock  # noqa: E402

AT_FLOOR = mock.patch.object(build, "DEPLOY_FLOOR", "v0.1.36")  # these tests build v0.1.36's site
_git_show = build.git_show
# ... with the docs in this commit, which the next tag ships (v0.1.36's commands.md has a ragged table).
DOCS_AT_HEAD = mock.patch.object(build, "git_show", lambda tag, path: _git_show("HEAD", path))


def setUpModule():
    DOCS_AT_HEAD.start()


def tearDownModule():
    DOCS_AT_HEAD.stop()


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


class InlineTest(unittest.TestCase):
    def test_strings_are_escaped_and_carry_only_code_and_bold(self):
        self.assertEqual(build.inline('run `a <b>` & **c**'), "run <code>a &lt;b&gt;</code> &amp; <b>c</b>")


class InstallTest(unittest.TestCase):
    def test_the_prompt_and_install_lines_are_pinned_to_the_tag(self):
        out = tempfile.mkdtemp()
        AT_FLOOR.start()
        self.addCleanup(AT_FLOOR.stop)
        build.build(out, "v0.1.36", False)
        html = build.read(os.path.join(out, "index.html"))
        self.assertIn("Read https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/v0.1.36/docs/agent-setup.md and follow it.", html)
        self.assertIn("v0.1.36/scripts/install.sh | SHEEPDOG_VERSION=v0.1.36 SHEEPDOG_NO_SETUP=1 sh &amp;&amp;", html)
        self.assertNotIn("/main/", html)


class DocsTest(unittest.TestCase):
    def test_links_are_rewritten_for_the_page(self):
        values = {"doc_names": ["README", "quick-start", "privacy"], "doc_titles": {"README": "d", "quick-start": "q", "privacy": "p"}}
        src = "# T\n\n" + " ".join("[x](%s)" % u for u in [
            "quick-start.md#pair", "privacy.md", "README.md", "dev/architecture.md", "../CONFIG.md#web", "dev/", "#here", "https://a.dev/"])
        src += "\n\n![shot](../assets/a.png)"
        images = set()
        html = build.doc_page("v0.1.37", "faq", src, images)("../../", values)["content"]
        for want in ['href="../../docs/quick-start/#pair"', 'href="../../privacy/"', 'href="../../docs/"',
                     'href="https://github.com/kccarlos/herdr-sheepdog/blob/v0.1.37/docs/dev/architecture.md"',
                     'href="https://github.com/kccarlos/herdr-sheepdog/blob/v0.1.37/CONFIG.md#web"',
                     'href="https://github.com/kccarlos/herdr-sheepdog/tree/v0.1.37/docs/dev"',
                     'href="#here"', 'href="https://a.dev/"', 'src="../../static/docs/assets/a.png"']:
            self.assertIn(want, html)
        self.assertEqual(images, {"assets/a.png"})

    def test_docs_are_built_from_the_tag(self):
        out = tempfile.mkdtemp()
        with AT_FLOOR:
            build.build(out, "v0.1.36", False)
        page = build.read(os.path.join(out, "docs", "quick-start", "index.html"))
        self.assertIn("<title>", page)
        self.assertIn('aria-current="page"', page)
        self.assertIn("You are reading v0.1.36", page)
        self.assertTrue(os.path.exists(os.path.join(out, "privacy", "index.html")))
        twin = build.read(os.path.join(out, "docs", "quick-start.md"))
        self.assertEqual(twin, build.git_show("v0.1.36", "docs/quick-start.md").decode())
        self.assertIn("%sdocs/quick-start.md" % build.BASE_URL, build.read(os.path.join(out, "llms.txt")))
        self.assertIn("%sdocs/quick-start/" % build.BASE_URL, build.read(os.path.join(out, "sitemap.xml")))

    def test_the_guide_names_its_release_under_the_title(self):
        # The README prompt points at the website's copy, so the copy has to say which release
        # it belongs to; the source and every other twin stay as they are.
        out = tempfile.mkdtemp()
        with AT_FLOOR:
            build.build(out, "v0.1.36", False)
        src = build.git_show("v0.1.36", "docs/agent-setup.md").decode()
        title, _, rest = src.partition("\n")
        twin = build.read(os.path.join(out, "docs", "agent-setup.md"))
        self.assertEqual(twin, "%s\n\nThis copy is for sheepdog **v0.1.36**, the newest release when this website was built.\n%s" % (title, rest))
        self.assertIn("This copy is for sheepdog <strong>v0.1.36</strong>", build.read(os.path.join(out, "docs", "agent-setup", "index.html")))
        with self.assertRaisesRegex(build.BuildError, "does not start with a # title"):
            build.stamp_guide("no title\n", "v0.1.36")

    def test_docs_ref_is_for_previews_only(self):
        with self.assertRaisesRegex(build.BuildError, "--docs-ref is for previews"):
            build.build(tempfile.mkdtemp(), "v0.1.37", False, docs_ref="HEAD")

    def test_a_broken_anchor_in_the_docs_fails(self):
        with self.assertRaisesRegex(build.BuildError, "no #nowhere"):
            CheckTest().site({"docs/a/index.html": '<html lang="en"><title>a</title><a href="../../b/#nowhere">x</a>'})


class FloorTest(unittest.TestCase):
    def test_versions_compare_as_numbers(self):
        self.assertLess(build.version("v0.1.9"), build.version("v0.1.36"))

    def test_deploy_refuses_a_tag_older_than_the_floor(self):
        cases = [  # tag, preview, refused
            ("v0.1.36", False, True),
            ("v0.1.37", False, False),
            ("v0.2.0", False, False),
            ("v0.1.36", True, False),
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
        with AT_FLOOR:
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


GOOD = ('<!doctype html><html lang="en"><head><title>t</title></head><body>'
        '<a href="b/#x">b</a><img src="i.png" alt=""></body></html>')


class CheckTest(unittest.TestCase):
    """Each check passes on a good site and fails on one broken input."""

    def site(self, pages, css="a{color:var(--fg)}", status=200):
        out = tempfile.mkdtemp()
        files = {"index.html": GOOD, "b/index.html": '<html lang="en"><title>b</title><p id="x">',
                 "i.png": "", "static/site.css": css}
        files.update(pages)
        for name, text in files.items():
            build.write(os.path.join(out, name), text)
        build.check(out, "v0.1.36", fetch=lambda url: status)

    def test_a_good_site_passes(self):
        self.site({}, css=":root{--fg:#1F1F22}\n@media (x){:root{--fg:#FFF}}\n#add:hover{color:var(--fg)}")

    def test_each_broken_input_fails(self):
        cases = [  # name, pages, css, status, expected error
            ("missing page", {"index.html": GOOD.replace("b/#x", "c/")}, None, 200, "no page"),
            ("missing anchor", {"index.html": GOOD.replace("#x", "#y")}, None, 200, "no #y"),
            ("image without alt", {"index.html": GOOD.replace(' alt=""', "")}, None, 200, "alt"),
            ("no lang", {"index.html": GOOD.replace(' lang="en"', "")}, None, 200, "lang"),
            ("empty title", {"index.html": GOOD.replace("<title>t</title>", "<title> </title>")}, None, 200, "title"),
            ("template left", {"index.html": GOOD.replace("b</a>", "{{b}}</a>")}, None, 200, "{{"),
            ("too big", {"index.html": GOOD + "x" * build.MAX_PAGE_BYTES}, None, 200, "KB"),
            ("hex in css", {}, ":root{--fg:#111}\na{color:#222}", 200, "#222"),
            ("hex in a page", {"index.html": GOOD.replace("<a ", '<a style="color:#333" ')}, None, 200, "#333"),
            ("keyframes move layout", {}, "@keyframes grow{from{width:0}to{opacity:1}}", 200, "grow animates width"),
            ("prompt at another tag", {"index.html": GOOD.replace("b</a>", "https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/v0.1.35/docs/agent-setup.md</a>")}, None, 200, "pins v0.1.35"),
            ("installer at another tag", {"index.html": GOOD.replace("b</a>", "SHEEPDOG_VERSION=main sh</a>")}, None, 200, "pins main"),
            ("guide missing at the tag", {}, None, 404, "answers 404"),
        ]
        for name, pages, css, status, expected in cases:
            with self.subTest(name):
                with self.assertRaises(build.BuildError) as err:
                    self.site(pages, **({"css": css} if css else {}), status=status)
                self.assertIn(expected, str(err.exception))


class HeadStatusTest(unittest.TestCase):
    def test_an_unreachable_url_is_retried_then_reported(self):
        from unittest import mock
        err = build.urllib.error.URLError("no route")
        with mock.patch.object(build.urllib.request, "urlopen", side_effect=err) as urlopen, \
                mock.patch.object(build.time, "sleep"):
            status = build.head_status("https://example.invalid/x")
        self.assertEqual(urlopen.call_count, 3)
        self.assertIn("nothing after 3 tries (no route)", status)
        with self.assertRaisesRegex(build.BuildError, "answers nothing after 3 tries"):
            CheckTest().site({}, status=status)

    def test_a_timeout_is_reported_too(self):
        from unittest import mock
        with mock.patch.object(build.urllib.request, "urlopen", side_effect=TimeoutError("timed out")), \
                mock.patch.object(build.time, "sleep"):
            self.assertIn("timed out", build.head_status("https://example.invalid/x"))


class SeoTest(unittest.TestCase):
    def test_home_has_the_seo_block_sitemap_and_robots(self):
        out = tempfile.mkdtemp()
        AT_FLOOR.start()
        self.addCleanup(AT_FLOOR.stop)
        build.build(out, "v0.1.36", False)
        html = build.read(os.path.join(out, "index.html"))
        for want in ['rel="canonical" href="%s"' % build.BASE_URL, 'hreflang="x-default"',
                     'property="og:image" content="%sstatic/og.png"' % build.BASE_URL,
                     'name="twitter:card"', '"@type": "SoftwareApplication"']:
            self.assertIn(want, html)
        self.assertIn("<loc>%s</loc>" % build.BASE_URL, build.read(os.path.join(out, "sitemap.xml")))
        self.assertIn("Allow: /", build.read(os.path.join(out, "robots.txt")))

    def test_preview_robots_disallow_all(self):
        out = tempfile.mkdtemp()
        build.build(out, "v0.1.36", True)
        self.assertIn("Disallow: /", build.read(os.path.join(out, "robots.txt")))


if __name__ == "__main__":
    unittest.main()
