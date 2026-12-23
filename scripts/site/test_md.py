"""Tests for the Markdown subset renderer. Run: python3 -m unittest discover -s scripts/site"""
import os
import subprocess
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import md  # noqa: E402


def render(src, **kw):
    return md.render(src, **kw)[0]


class BlockTest(unittest.TestCase):
    def test_supported_blocks(self):
        cases = [  # name, markdown, html
            ("heading with GitHub's slug", "## Pair a phone (or a browser)", '<h2 id="pair-a-phone-or-a-browser">Pair a phone (or a browser)</h2>'),
            ("paragraph joins lines", "one\ntwo", "<p>one\ntwo</p>"),
            ("fenced code is escaped", "```sh\na <b> & c\n```", '<pre><code class="language-sh">a &lt;b&gt; &amp; c</code></pre>'),
            ("bullet list", "- a\n- b", "<ul>\n<li>a</li>\n<li>b</li>\n</ul>"),
            ("ordered list", "1. a\n2. b", "<ol>\n<li>a</li>\n<li>b</li>\n</ol>"),
            ("ordered list keeps its start", "3. a", '<ol start="3">\n<li>a</li>\n</ol>'),
            ("closing hashes", "## T ##", '<h2 id="t">T</h2>'),
            ("nested list", "- a\n  - b", "<ul>\n<li>a<ul>\n<li>b</li>\n</ul></li>\n</ul>"),
            ("item continues on the next line", "1. a\n   b", "<ol>\n<li>a\nb</li>\n</ol>"),
            ("code inside an item", "1. run:\n   ```sh\n   x\n   ```", "<ol>\n<li><p>run:</p>\n<pre><code class=\"language-sh\">x</code></pre></li>\n</ol>"),
            ("escaped pipe outside code", "| a |\n|---|\n| x \\| y |", "<table>\n<thead><tr><th>a</th></tr></thead>\n<tbody>\n<tr><td>x | y</td></tr>\n</tbody>\n</table>"),
            ("table", "| a | b |\n|---|:-:|\n| `x \\| y` | 2 |", "<table>\n<thead><tr><th>a</th><th>b</th></tr></thead>\n<tbody>\n<tr><td><code>x | y</code></td><td>2</td></tr>\n</tbody>\n</table>"),
            ("fold around markdown", "<details>\n<summary>S</summary>\n\n**x**\n\n</details>", "<details>\n<summary>S</summary>\n<p><strong>x</strong></p>\n</details>"),
            ("allowed html block", '<p align="center">\n  <img src="a.png" alt="A">\n</p>', '<p align="center">\n  <img src="a.png" alt="A">\n</p>'),
        ]
        for name, src, want in cases:
            with self.subTest(name):
                self.assertEqual(render(src), want)

    def test_duplicate_headings_get_numbered_ids(self):
        html, ids = md.render("# A\n\n# A")
        self.assertIn('id="a-1"', html)
        self.assertEqual(ids, {"a", "a-1"})

    def test_anything_else_fails_with_its_line(self):
        cases = [  # name, markdown, error
            ("blockquote", "x\n\n> quote", "line 3: blockquote"),
            ("rule", "x\n\n---", "line 3: horizontal rule"),
            ("indented code", "x\n\n    code", "line 3: indented code"),
            ("unknown html block", "<div>x</div>", "line 1: html <div>"),
            ("unknown inline html", "a <span>b</span>", "line 1: html <span>"),
            ("unclosed fold", "<details>\n<summary>S</summary>\n\nx", "line 1: unclosed <details>"),
            ("fold closed twice", "<details>\n</details>\n\n</details>", "line 4: </details> without"),
            ("unclosed fence", "```\nx", "line 1: unclosed"),
            ("setext heading", "Title\n=====", "line 2: setext"),
            ("ragged table row", "| a | b |\n|---|---|\n| 1 | 2 | 3 |", "line 3: table row has 3 cells, the header 2"),
            ("bullet next to ordered", "- a\n1. b", "line 2: a bullet list next to an ordered"),
            ("lazy continuation", "- a\nmore", "line 2: lazy continuation"),
            ("loose list", "- a\n\n- b", "line 3: a loose list"),
            ("link title", '[x](u "t")', "line 1: this link form"),
            ("reference link", "[x][r]", "line 1: this link form"),
            ("parenthesis in a url", "[x](a(b))", "line 1: this link form"),
            ("reference definition", "[r]: https://x.dev", "line 1: this link form"),
            ("strike", "~~a~~", "line 1: ~~strike~~"),
            ("task item", "- [ ] a", "line 1: task list"),
            ("table without a leading pipe", "a | b\n--|--", "line 2: a table needs a leading"),
            ("html comment", "a <!-- b -->", "line 1: html comment"),
            ("entity", "a &copy; b", "line 1: html entities"),
            ("odd fence info", "```c++\nx\n```", "line 1: fence"),
            ("tilde fence", "~~~\nx\n~~~", "line 1: fence"),
            ("javascript link", "[x](javascript:alert(1))", "line 1: this link form|javascript"),
            ("javascript link without parens", "[x](javascript:void)", "line 1: javascript"),
            ("event handler", '<img src="a.png" alt="" onerror="x">', "line 1: script in html"),
        ]
        for name, src, err in cases:
            with self.subTest(name):
                with self.assertRaisesRegex(md.MarkdownError, err):
                    render(src)


class InlineTest(unittest.TestCase):
    def test_inline(self):
        cases = [
            ("code", "run `a <b>`", "run <code>a &lt;b&gt;</code>"),
            ("bold and italic", "**a** and *b* and _c_", "<strong>a</strong> and <em>b</em> and <em>c</em>"),
            ("link", "[docs](x.md#y)", '<a href="x.md#y">docs</a>'),
            ("image", "![a cat](c.png)", '<img src="c.png" alt="a cat">'),
            ("autolink", "<https://x.dev/a>", '<a href="https://x.dev/a">https://x.dev/a</a>'),
            ("allowed inline html", "a<br>b <sub>c</sub>", "a<br>b <sub>c</sub>"),
            ("text is escaped", "a & b < c", "a &amp; b &lt; c"),
            ("snake_case stays", "keep_this_name", "keep_this_name"),
            ("an & in a url is escaped once", "[a](https://a.dev/?a=1&b=2)", '<a href="https://a.dev/?a=1&amp;b=2">a</a>'),
            ("bold across a line break", "**a\nb**", "<strong>a\nb</strong>"),
        ]
        for name, src, want in cases:
            with self.subTest(name):
                self.assertEqual(render(src), "<p>%s</p>" % want)

    def test_links_and_images_go_through_the_hooks(self):
        html = render('[a](x.md) ![b](i.png)\n\n<img src="j.png" alt="">', link=lambda u: "L:" + u, image=lambda u: "I:" + u)
        self.assertIn('href="L:x.md"', html)
        self.assertIn('src="I:i.png"', html)
        self.assertIn('src="I:j.png"', html)


class RealDocsTest(unittest.TestCase):
    def test_every_doc_the_next_release_ships_renders(self):
        root = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
        ref = "HEAD"  # the docs in this commit are what the next tag ships
        names = subprocess.run(["git", "-C", root, "ls-tree", "--name-only", ref, "docs/", "CONFIG.md"], capture_output=True, text=True, check=True).stdout.split()
        self.assertIn("docs/quick-start.md", names)
        for name in [n for n in names if n.endswith(".md")]:
            with self.subTest(name):
                src = subprocess.run(["git", "-C", root, "show", "%s:%s" % (ref, name)], capture_output=True, text=True, check=True).stdout
                md.render(src)


if __name__ == "__main__":
    unittest.main()
