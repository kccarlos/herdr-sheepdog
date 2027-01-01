"""Unit tests for scripts/site/build.py. Run: python3 -m unittest discover -s scripts/site"""
import hashlib
import json
import os
import re
import struct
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


class PagesTest(unittest.TestCase):
    """The front page's four doors, /start/<machine>/ and /support/."""

    @classmethod
    def setUpClass(cls):
        cls.out = tempfile.mkdtemp()
        with AT_FLOOR:
            build.build(cls.out, "v0.1.36", False)
        cls.start = {m: cls.read("start/%s/" % m) for m in build.MACHINES}

    @classmethod
    def read(cls, path):
        return build.read(os.path.join(cls.out, path, "index.html"))

    def test_the_front_page_and_lost_open_all_four_doors(self):
        for page, root in (("", "./"), ("support/", "./../")):
            for m in build.MACHINES:
                self.assertIn('class="door" href="%sstart/%s/"' % (root, m), self.read(page))
        self.assertIn("%sstart/server/" % build.BASE_URL, build.read(os.path.join(self.out, "sitemap.xml")))

    def test_links_to_the_sections_of_the_old_front_page_still_land(self):
        for old in ["install", "how", "everywhere", "fits", "factory", "features", "faq", "open-source", "trust"]:
            self.assertEqual(self.read("").count('id="%s"' % old), 1, old)

    def test_each_start_page_shows_its_own_three_steps(self):
        own = {"mac-app": "kccarlos/tap/sheepdog-app;", "mac-terminal": "herdr plugin install", "linux": "In herdr-app? Press", "server": "ssh -N -L"}
        for m, html in self.start.items():
            with self.subTest(m):
                self.assertEqual(html.count('<li class="st">'), 3)
                self.assertEqual([k for k in own if own[k] in html], [m])
                self.assertIn('start/%s/" aria-current="page"' % m, html)
                self.assertEqual(html.count("aria-current"), 1)

    def test_the_mac_app_link_falls_back_to_the_release_until_the_file_is_there(self):
        # The file appears only after the signing approval; that must not stop a deploy.
        base = "https://github.com/kccarlos/herdr-sheepdog/releases/"
        for status, want in ((200, base + "download/v0.1.36/Sheepdog-0.1.36-macos.zip"), (404, base + "tag/v0.1.36")):
            with self.subTest(status), AT_FLOOR:
                out = tempfile.mkdtemp()
                build.build(out, "v0.1.36", False, fetch=lambda url: status if url.endswith(".zip") else 200)
                self.assertIn('href="%s"' % want, build.read(os.path.join(out, "start/mac-app/index.html")))

    def test_a_name_that_is_no_machine_fails_the_build(self):
        # Each of these would drop its words from every page without a sound.
        cases = [("block", lambda: build.only("{{#linux sever}}x{{/}}", "linux"), "no machine sever"),
                 ("string", lambda: build.for_variant({"s_h1.sever": "x"}, "server"), "s_h1.sever"),
                 ("page", lambda: build.only("{{#server}}x{{/}}", "sever"), "no machine 'sever'"),
                 ("page for no machine", lambda: build.only("{{#server}}x{{/}}", None), "for no machine")]
        for name, call, want in cases:
            with self.subTest(name), self.assertRaisesRegex(build.BuildError, want):
                call()

    def test_the_install_lines_are_pinned_to_the_tag(self):
        for m in ("mac-app", "linux", "server"):
            self.assertIn("v0.1.36/scripts/install.sh | SHEEPDOG_VERSION=v0.1.36 SHEEPDOG_NO_SETUP=1 sh &amp;&amp;", self.start[m])
        for html in self.start.values():
            self.assertIn("Set up Sheepdog on this computer for me: %sdocs/agent-setup.md</pre>" % build.BASE_URL, html)
            self.assertNotIn("herdr-sheepdog/main/", html)

    def test_the_lost_strip_is_under_every_page_but_lost_and_the_front_page(self):
        for path in ["start/linux/", "factory/", "docs/", "docs/phone/", "changelog/"]:
            self.assertIn('class="strip"', self.read(path), path)
        for path in ["", "support/"]:  # both show the four doors themselves
            self.assertNotIn('class="strip"', self.read(path), path)

    def test_the_factory_page_opens_from_the_front_page_and_shows_a_picture_per_step(self):
        self.assertIn('href="./factory/"', self.read(""))
        page = self.read("factory/")
        self.assertIn("<title>The factory", page)
        fr = page[page.index('class="fr"'):page.index('class="duo"')]
        self.assertEqual(page.count('type="radio"'), 5)
        self.assertEqual(re.findall(r'<img src="[^"]*/f-(\w+)\.webp"', fr), ["goal", "plan", "tasks", "prs", "merged"])  # the CSS pairs them by position
        self.assertIn("%sfactory/</loc>" % build.BASE_URL, build.read(os.path.join(self.out, "sitemap.xml")))

    def test_an_untested_name_says_soon_and_a_name_without_an_icon_stands_alone(self):
        with mock.patch.object(build, "WORKS", [("wk_build", [("A", True, "a-color.svg"), ("B C", False, "")])]):
            got = build.works({"root": "./", "soon": "soon", "wk_build": "Build"})
        icon = '<img class="ic" src="./static/img/marks/a-color.svg" alt="" width="20" height="20">'
        self.assertIn('<li style="--n:0">' + icon + 'A</li><li style="--n:1" class="mut">B C <small>soon</small></li>', got["works"])
        self.assertEqual((got["i_a"], got["i_b_c"]), (icon, ""))
        self.assertIn('id="wk_build"', self.read(""))

    def test_the_grok_marks_are_the_owners_files_unchanged(self):
        # Its brand terms allow the marks only as provided (site/static/img/marks/README.txt).
        for name, want in (("GrokBot_Mark_Black.svg", "01b6de3b57b8acad23503e64287b1d466ca0c10a05d35d8a55afaeba6e179a1b"),
                           ("GrokBot_Mark_White.svg", "a004b49c27ebb031cfd8fc248b870e69d33097e83271d4bd71cca1e25dd8b815"),
                           ("GrokBuild_Mark_Black.svg", "5daa182ce9aab81213e71f78df6cee212c8ee0d55d3038d7b17bb6c7f49bd467"),
                           ("GrokBuild_Mark_White.svg", "0a2ecd61e3bcc1ff59a13b5cb71d6003d0a1603260b5cbefb469622236599a9f")):
            with open(os.path.join(build.SITE, "static", "img", "marks", name), "rb") as f:
                self.assertEqual(hashlib.sha256(f.read()).hexdigest(), want, name)
        self.assertRegex(self.read(""), r'<source media="\(prefers-color-scheme: dark\)" srcset="\./static/img/marks/GrokBot_Mark_White\.svg">'
                                        r'<img class="ic pad" src="\./static/img/marks/GrokBot_Mark_Black\.svg"')

    def test_without_the_script_nothing_moves_and_nothing_is_missing(self):
        home = self.read("")
        self.assertNotIn("autoplay", home)
        self.assertRegex(home, r'<img [^>]*data-clip="[^"]+"><span class="pzw"><button class="pz"[^>]* hidden>')  # a still picture until the script plays the clip
        for start in ("t0", "g-1", "play", "pm-wait"):  # the states before the motion hide words; only the script sets them
            self.assertNotRegex(home, r'class="([^"]* )?%s[ "]' % start)
        self.assertRegex(home, r'<label class="pm-pz" hidden>')
        self.assertNotIn("herd-c", home)  # the dog and its flock come with herd.js
        script = build.read(os.path.join(build.SITE, "static", "app.js"))
        self.assertLess(script.index("prefers-reduced-motion:reduce)\").matches"), script.index("data-herd"))  # and not for less motion
        self.assertRegex(home, r'<a [^>]*href="[^"]+swarm-1280\.mp4" data-film>')  # a plain link without the script
        for html in self.start.values():
            self.assertRegex(html, r'<button [^>]*data-copy="c-install"[^>]* hidden>')  # the script shows what needs it
            self.assertRegex(html, r"<p [^>]*data-send hidden>")


class DocsTest(unittest.TestCase):
    def test_links_are_rewritten_for_the_page(self):
        values = {"doc_names": ["README", "quick-start", "privacy"], "doc_titles": {"README": "d"}, "docs_overview": "All",
                  "doc_groups": [("Start", ["quick-start"]), ("Trust", ["privacy"])]}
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

    def test_every_picture_in_a_docs_page_links_to_its_file(self):
        values = {"doc_names": ["README", "a"], "doc_titles": {"README": "d"}, "docs_overview": "All",
                  "doc_groups": [("Start", ["a"])]}
        src = ('# T\n\n![one](x.png)\n\n<picture><source media="m" srcset="d.svg"><img src="l.svg" alt="two"></picture>\n\n'
               '<table><tr><td><img src="y.png" alt="three" width="240"></td></tr></table>\n\n[![four](z.png)](https://a.dev/)')
        html = build.doc_page("v0.1.37", "a", src, set())("../", values)["content"]
        for file, rest in (("x.png", '<img src="../static/docs/docs/x.png"'), ("l.svg", "<picture>"), ("y.png", '<img src="../static/docs/docs/y.png"')):
            self.assertIn('<a href="../static/docs/docs/%s">%s' % (file, rest), html)
        self.assertIn('<a href="https://a.dev/"><img src="../static/docs/docs/z.png"', html)
        self.assertEqual(html.count("<a "), 4)

    def test_the_menu_shows_the_readme_groups_with_the_longest_one_folded(self):
        groups = [("Start", ["quick-start"]), ("Reference", ["app-screens", "config"])]
        menu = build.docs_menu(groups, "quick-start", "../", "All")
        self.assertIn('<h2 id="dg0">Start</h2><ul aria-labelledby="dg0"><li><a href="../docs/quick-start/" aria-current="page">Quick start</a>', menu)
        self.assertIn('<details class="dg"><summary id="dg1">Reference</summary>', menu)
        self.assertIn('<a href="../docs/app-screens/">App screens</a>', menu)
        self.assertIn('<details class="dg" open>', build.docs_menu(groups, "config", "../", "All"))

    def test_the_docs_index_is_cards_made_from_the_readme(self):
        readme = ("# D\n## Start\n| Page | Read it to |\n|---|---|\n| [Front page](https://a.dev/) | x |\n"
                  "| [quick-start.md](quick-start.md) | Begin with `sheepdog` (the guide) |\n| [a.md](a.md) | Do a |\n"
                  "## Reference\n| [b.md](b.md) | B |\n| [c.md](c.md) | C |\n| [d.md](d.md) | D |\n## Trust\n| [privacy.md](privacy.md) | P |\n")
        with mock.patch.object(build, "git_show", lambda tag, path: readme.encode()):
            sentences = build.docs_sentences("x")
        groups = [("Start", ["quick-start", "a"]), ("Reference", ["b", "c", "d"]), ("Trust", ["privacy"])]
        page = build.docs_index(groups, sentences, "../")
        self.assertTrue(page.startswith('<a class="first" href="../docs/quick-start/"><b>Quick start</b>'
                                        '<span>Begin with <code>sheepdog</code></span><svg'), page)
        self.assertEqual(page.count('href="../docs/quick-start/"'), 1)
        self.assertIn('<section class="dlist" style="--n:3"><h2 id="reference">', page)
        self.assertIn('<div class="dsmall"><section class="dsec" style="--n:1"><h2 id="trust">Trust</h2>', page)
        self.assertIn('<a href="../privacy/"><b>Privacy</b><span>P</span></a>', page)
        for gone in ("<table", ".md", "Front page"):
            self.assertNotIn(gone, page)

    def test_css_and_script_links_change_when_the_file_does(self):
        out = tempfile.mkdtemp()
        with AT_FLOOR:
            build.build(out, "v0.1.36", False)
        for path in ("index.html", "docs/index.html"):
            page = build.read(os.path.join(out, path))
            for name in ("site.css", "app.js"):
                with open(os.path.join(out, "static", name), "rb") as f:
                    self.assertIn('static/%s?v=%s"' % (name, hashlib.sha256(f.read()).hexdigest()[:10]), page, path)
        for name in ("herd.js", "dog.wasm"):  # an old dog.wasm under a new herd.js would draw nothing
            self.assertIn('static/%s?v=%s"' % (name, build.file_hash(name)), build.read(os.path.join(out, "index.html")))

    def test_a_docs_page_in_no_group_fails_the_build(self):
        readme = "# D\n## Start\n| [a](a.md) | [faq](faq.md) |\n"
        for listing, missing in (("a.md\nfaq.md\nprivacy.md", None), ("a.md\nlost.md", "lost")):
            files = {"docs/README.md": readme, "docs": "tree x:docs\n\nREADME.md\ndesktop.md\n" + listing.replace("privacy.md", "")}
            with self.subTest(listing=listing), mock.patch.object(build, "git_show", lambda tag, path: files[path].encode()):
                if missing:
                    with self.assertRaisesRegex(build.BuildError, "in no group of docs/README.md at x: " + missing):
                        build.docs_groups("x")
                else:
                    self.assertEqual(build.docs_groups("x"), [("Start", ["a", "faq"])])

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
            ("v0.1.41", False, True),
            ("v0.1.42", False, True),
            ("v0.2.9", False, True),
            ("v0.2.25", False, True),
            ("v0.2.26", False, False),
            ("v0.10.0", False, False),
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
        self.assertIn("/v0.1.36/LICENSE", html)
        self.assertTrue(os.path.exists(os.path.join(out, "static", "site.css")))
        self.assertFalse(os.path.exists(os.path.join(out, "PREVIEW")))
        self.assertNotIn("noindex", html)

    def test_the_root_holds_the_dog_as_an_icon(self):
        # Claude asks Google for the icon of sheepdog.top, which reads /favicon.ico.
        out, _ = self.build(False)
        with open(os.path.join(out, "favicon.ico"), "rb") as f:
            ico = f.read()
        self.assertEqual(struct.unpack_from("<HHH", ico), (0, 1, 2))  # an icon file with two pictures
        for i, side in enumerate((32, 48)):
            width, height, _, _, _, _, size, offset = struct.unpack_from("<BBBBHHII", ico, 6 + 16 * i)
            png = ico[offset:offset + size]
            self.assertEqual((width, height, png[:8]), (side, side, b"\x89PNG\r\n\x1a\n"))
            self.assertEqual(struct.unpack_from(">II", png, 16), (side, side))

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
        return build.check(out, "v0.1.36", fetch=lambda url: status)

    def test_a_good_site_passes(self):
        self.site({}, css=":root{--fg:#1F1F22}\n@media (x){:root{--fg:#FFF}}\n#add:hover{color:var(--fg)}")

    def test_a_link_from_the_root_means_the_root_on_every_page(self):
        deep = GOOD.replace('"b/#x"', '"/b/#x"').replace('"i.png"', '"/i.png"').replace("<body>", '<body id="x">')
        self.assertEqual(self.site({"b/index.html": deep}), [])

    def test_each_broken_input_fails(self):
        cases = [  # name, pages, css, status, expected error
            ("missing page", {"index.html": GOOD.replace("b/#x", "c/")}, None, 200, "no page"),
            ("missing clip", {"index.html": GOOD.replace(' alt=""', ' alt="" data-clip="c.mp4"')}, None, 200, "no page c.mp4"),
            ("missing dog", {"index.html": GOOD.replace(' alt=""', ' alt="" data-dog="dog.wasm?v=1"')}, None, 200, "no page dog.wasm"),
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
            ("guide missing at the tag", {}, None, 404, "agent-setup.md answers 404"),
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


class NotFoundTest(unittest.TestCase):
    def test_the_404_page_works_at_any_depth_and_stays_out_of_the_index(self):
        out = tempfile.mkdtemp()
        with AT_FLOOR:
            build.build(out, "v0.1.36", False)  # check() follows its links to files that exist
        html = build.read(os.path.join(out, "404.html"))
        page = build.Parse()
        page.feed(html)
        for link in page.links:
            self.assertRegex(link, r"^(/|#|https://)")  # GitHub Pages shows it at /docs/nope/ too
        for want in ("/", "/docs/", "/static/media/dog-asks.webp"):
            self.assertIn(want, page.links)
        self.assertIn('name="robots" content="noindex"', html)
        self.assertNotIn("404", build.read(os.path.join(out, "sitemap.xml")))


class WarnTest(unittest.TestCase):
    def test_a_big_page_is_a_warning_not_a_failure(self):
        self.site = CheckTest().site
        warnings = self.site({"index.html": GOOD + "x" * build.WARN_PAGE_BYTES})
        self.assertEqual(len(warnings), 1)
        self.assertIn("index.html", warnings[0])
        self.assertIn("KB of the 100 KB limit", warnings[0])
        self.assertEqual(self.site({}), [])

    def test_a_busy_changelog_month_warns_and_does_not_fail(self):
        warnings = CheckTest().site({"index.html": GOOD, "changelog/2026-12/index.html":
                                            '<html lang="en"><title>m</title>' + "x" * build.MAX_PAGE_BYTES})
        self.assertIn("KB of the 200 KB limit", warnings[0])


class RedirectsTest(unittest.TestCase):
    def build(self):
        out = tempfile.mkdtemp()
        with AT_FLOOR:
            build.build(out, "v0.1.36", False)
        return out

    def test_the_old_doc_pages_redirect_to_the_new(self):
        out = self.build()
        for old, new in build.REDIRECTS.items():
            page = build.read(os.path.join(out, "docs", old, "index.html"))
            self.assertIn('content="0; url=../%s/"' % new, page)
            self.assertIn('name="robots" content="noindex"', page)
            self.assertIn('rel="canonical" href="%sdocs/%s/"' % (build.BASE_URL, new), page)
            self.assertIn("docs/%s.md" % new, build.read(os.path.join(out, "docs", "%s.md" % old)))
            self.assertNotIn("docs/%s/" % old, build.read(os.path.join(out, "sitemap.xml")))

    def test_old_anchors_redirect_to_headings_that_exist(self):
        out = self.build()
        for old, anchors in build.REDIRECT_ANCHORS.items():
            page = build.read(os.path.join(out, "docs", old, "index.html"))
            self.assertIn({"iphone-app": '"show-screen-mac": "../show-screen/"', "desktop": '"requirements": "../mac/#requirements"'}[old], page)
            for anchor, target in anchors.items():
                with self.subTest(old=old, anchor=anchor):
                    name, _, frag = target[len("../"):].partition("/#")
                    name = name.rstrip("/")
                    self.assertTrue(os.path.exists(os.path.join(out, "docs", name, "index.html")), target)
                    if frag:
                        self.assertIn('id="%s"' % frag, build.read(os.path.join(out, "docs", name, "index.html")))

    def test_every_doc_page_a_template_names_is_in_the_docs(self):
        names = build.load_docs("v0.1.36", "HEAD")[0]
        build.check_slugs(names)
        self.assertIn("install", build.template_slugs())
        with self.assertRaisesRegex(build.BuildError, "do not have: .*install"):
            build.check_slugs([n for n in names if n != "install"])


class ChangelogTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.out = tempfile.mkdtemp()
        with AT_FLOOR:
            build.build(cls.out, "v0.1.36", False)

    def read(self, path):
        return build.read(os.path.join(self.out, path))

    def test_the_page_has_a_section_per_month_and_an_anchor_per_change(self):
        self.assertIn('<h1 id="whats-new">', self.read("changelog/index.html"))
        page = self.read("changelog/first-release/index.html")
        self.assertIn('<h2 id="m-first-release">', page)
        self.assertIn('<li id="c-voice">', page)
        self.assertEqual(page.count('<span id="v0-1-0"></span>'), 1)
        self.assertIn('href="./../../changelog.xml"', page)

    def test_every_change_is_on_one_page_and_an_old_link_finds_it(self):
        import changes
        newest, older = build.changelog_split([e for e in changes.load() if e.released])
        main, moved = self.read("changelog/index.html"), json.loads(self.read("changelog/anchors.json"))
        for key, group in newest:
            self.assertIn('href="#m-%s"' % key, main)
            for e in group:
                self.assertEqual(main.count('<li id="%s">' % e.anchor), 1)
                self.assertNotIn(e.anchor, moved)
        self.assertTrue(older)
        for key, group in older:
            page = self.read("changelog/%s/index.html" % key)
            self.assertIn('href="./../changelog/%s/"' % key, main)
            self.assertIn("%schangelog/%s/" % (build.BASE_URL, key), self.read("sitemap.xml"))
            for e in group:
                self.assertEqual(page.count('<li id="%s">' % e.anchor), 1)
                self.assertNotIn('<li id="%s">' % e.anchor, main)
                self.assertEqual(moved[e.anchor], key)
        for anchor, key in moved.items():
            self.assertIn('id="%s"' % anchor, self.read("changelog/%s/index.html" % key))

    def test_the_newest_month_stays_on_the_main_page_however_long(self):
        groups = [("c", [1] * 500), ("b", [1]), ("a", [1])]
        with mock.patch.object(build.changes, "months", return_value=groups):
            self.assertEqual(build.changelog_split([]), (groups[:1], groups[1:]))
        groups = [("c", [1] * 20), ("b", [1] * 40), ("a", [1])]
        with mock.patch.object(build.changes, "months", return_value=groups):
            self.assertEqual(build.changelog_split([]), (groups[:2], groups[2:]))

    def test_the_feed_is_atom_and_links_each_change(self):
        feed = self.read("changelog.xml")
        self.assertTrue(feed.startswith('<?xml version="1.0" encoding="utf-8"?>'))
        self.assertIn('<feed xmlns="http://www.w3.org/2005/Atom">', feed)
        # Not one named change: the feed keeps the 50 newest, so any of them drops out one day.
        entries = feed.split("<entry>")[1:]
        self.assertTrue(entries)
        for e in entries:
            anchor = e.split("<id>%schangelog/#" % build.BASE_URL)[1].split("</id>")[0]
            link = e.split('href="%s' % build.BASE_URL)[1].split('"')[0]
            self.assertTrue(link.endswith("/#" + anchor))
            self.assertIn('<li id="%s">' % anchor, self.read(link.split("#")[0] + "index.html"))
        import xml.dom.minidom
        xml.dom.minidom.parseString(feed.encode())

    def test_the_home_links_the_changelog_and_the_agent_file(self):
        html = self.read("index.html")
        self.assertIn('<a href="./changelog/">Changelog</a>', html)
        self.assertIn('href="./llms.txt"', html)
        self.assertIn('href="./changelog.xml"', html)
        self.assertIn("%schangelog/" % build.BASE_URL, self.read("sitemap.xml"))

    def test_llms_txt_opens_with_the_setup_line_for_agents(self):
        lines = self.read("llms.txt").splitlines()
        self.assertEqual(lines[0], "# sheepdog")
        self.assertTrue(lines[2].startswith("> To set up Sheepdog, follow %sdocs/agent-setup.md" % build.BASE_URL))
        self.assertIn("%schangelog.md" % build.BASE_URL, self.read("llms.txt"))
        self.assertNotIn("Unreleased", self.read("changelog.md"))
        self.assertNotIn("](changes/)", self.read("changelog.md"))

    def test_an_app_release_has_its_own_anchor(self):
        import changes
        a = changes.Entry("y", {"kind": "new", "weight": "minor", "product": "app", "app_version": "0.2.16",
                                "date": "2026-12-10"}, "A thing.")
        self.assertEqual(build.version_ids(a), ["app-0-2-16"])


class PrivacyTest(unittest.TestCase):
    def test_the_browser_never_calls_the_github_api(self):
        self.assertNotIn("api.github.com", build.read(os.path.join(build.SITE, "static", "app.js")))


if __name__ == "__main__":
    unittest.main()
