"""A small Markdown renderer for sheepdog's docs (standard library only).

It renders what the docs use: ATX headings with GitHub's ids, paragraphs, fenced code,
bullet and ordered lists (nested, with code inside), pipe tables, links, images,
autolinks, code spans, bold and italic, and a short list of HTML tags the docs carry
(centered pictures, image tables, <br> and <sub>). Anything else raises MarkdownError
with its line, so nothing renders wrong silently."""
import html
import re

BLOCK_TAGS = {"p", "picture", "source", "img", "table", "tr", "td", "th", "thead", "tbody", "br", "sub", "details", "summary"}
INLINE_TAGS = {"br", "sub", "img", "picture", "source"}
LIST = re.compile(r"( *)([-*]|\d+\.) +")
FENCE = re.compile(r" *(```+|~~~+)(.*)$")
TAG = re.compile(r"</?([a-zA-Z][\w-]*)[^>]*>")
# Real HTML elements outside the lists above fail; <placeholders> like <tag> stay text.
HTML = set("""a abbr article aside audio b blockquote body button center code dd del details div dl dt em
embed font footer form h1 h2 h3 h4 h5 h6 head header hr html i iframe input ins kbd label li main mark
nav object ol pre q s script section select small span strong style summary sup svg textarea u ul video""".split())


class MarkdownError(Exception):
    pass


def slug(text, ids):
    base = re.sub(r"[^\w\- ]", "", re.sub(r"<[^>]+>", "", text).lower()).replace(" ", "-")
    s, n = base, 0
    while s in ids:
        n += 1
        s = "%s-%d" % (base, n)
    ids.add(s)
    return s


class Renderer:
    def __init__(self, link, image):
        self.link, self.image, self.ids = link, image, set()
        self.folds = []  # line of each <details> not yet closed

    def fail(self, n, what):
        raise MarkdownError("line %d: %s" % (n, what))

    def check_tags(self, text, n, allowed):
        if "<!--" in text:
            self.fail(n, "html comment is not supported")
        for m in TAG.finditer(text):
            if m.group(1).lower() in HTML - allowed:
                self.fail(n, "html <%s> is not supported" % m.group(1))
            if re.search(r"\son\w+\s*=|javascript:", m.group(0), re.I):
                self.fail(n, "script in html is not allowed")

    def url(self, hook, url, n):
        if re.match(r"\s*javascript:", url, re.I):
            self.fail(n, "javascript: links are not allowed")
        return html.escape(hook(url))

    def raw(self, text):
        return re.sub(r'((?:src|srcset)=")([^"]+)"', lambda m: '%s%s"' % (m.group(1), html.escape(self.image(m.group(2)))), text)

    def inline(self, text, n):
        stash = []

        def keep(s):
            stash.append(s)
            return "\x00%d\x00" % (len(stash) - 1)
        text = re.sub(r"\\([\\`*_\[\]()#|<>!-])", lambda m: keep(html.escape(m.group(1))), text)
        text = re.sub(r"(`+)(.+?)\1", lambda m: keep("<code>%s</code>" % html.escape(m.group(2).strip().replace("\\|", "|"))), text)
        text = re.sub(r"<(https?://[^>\s]+)>", lambda m: keep('<a href="%s">%s</a>' % ((html.escape(m.group(1)),) * 2)), text)
        self.check_tags(text, n, INLINE_TAGS)
        text = TAG.sub(lambda m: keep(self.raw(m.group(0))) if m.group(1).lower() in INLINE_TAGS else m.group(0), text)
        # Links and images come out before escaping, so a URL's & is escaped once.
        text = re.sub(r"!\[([^\]]*)\]\(([^()\s]+)\)", lambda m: keep('<img src="%s" alt="%s">' % (self.url(self.image, m.group(2), n), html.escape(m.group(1)))), text)
        text = re.sub(r"\[([^\]]+)\]\(([^()\s]+)\)", lambda m: keep('<a href="%s">' % self.url(self.link, m.group(2), n)) + m.group(1) + keep("</a>"), text)
        for pattern, what in [(r"\]\(|\]\[|^\[[^\]]+\]:", "this link form (title, reference or a ( in the URL)"),
                              (r"~~", "~~strike~~"), (r"&(#\d+|#x[0-9a-f]+|[a-z]+\d*);", "html entities")]:
            if re.search(pattern, text, re.I | re.M):
                self.fail(n, "%s is not supported" % what)
        text = html.escape(text, quote=False)
        text = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", text, flags=re.S)
        text = re.sub(r"(?<![\w*])\*(?!\s)(.+?)(?<!\s)\*(?![\w*])", r"<em>\1</em>", text)
        text = re.sub(r"(?<![\w])_(?!\s)(.+?)(?<!\s)_(?![\w])", r"<em>\1</em>", text)
        while "\x00" in text:
            text = re.sub(r"\x00(\d+)\x00", lambda m: stash[int(m.group(1))], text)
        return text

    def blocks(self, lines, start):
        out, i = [], 0
        while i < len(lines):
            line, n = lines[i], start + i
            s = line.strip()
            if not s:
                i += 1
            elif FENCE.match(line):
                fence, lang = FENCE.match(line).groups()
                lang = lang.strip()
                if fence.startswith("~") or not re.fullmatch(r"\w*", lang):
                    self.fail(n, "fence %r is not supported; use ``` with a plain language name" % (fence + lang))
                end = next((j for j in range(i + 1, len(lines)) if lines[j].strip() == fence), None)
                if end is None:
                    self.fail(n, "unclosed code fence")
                cls = ' class="language-%s"' % lang if lang else ""
                out.append("<pre><code%s>%s</code></pre>" % (cls, html.escape("\n".join(lines[i + 1:end]), quote=False)))
                i = end + 1
            elif re.match(r"#{1,6} ", s):
                level, text = len(s.split()[0]), re.sub(r"\s+#+$", "", s.lstrip("#")).strip()
                out.append('<h%d id="%s">%s</h%d>' % (level, slug(text, self.ids), self.inline(text, n), level))
                i += 1
            elif s.startswith(">"):
                self.fail(n, "blockquote is not supported")
            elif re.fullmatch(r"(-{3,}|\*{3,}|_{3,})", s):
                self.fail(n, "horizontal rule is not supported")
            elif line.startswith("    ") and not LIST.match(line):
                self.fail(n, "indented code is not supported; use a fence")
            elif re.match(r"</?([a-zA-Z][\w-]*)", s) and re.match(r"</?([a-zA-Z][\w-]*)", s).group(1).lower() in HTML | BLOCK_TAGS:
                j = next((j for j in range(i, len(lines)) if not lines[j].strip()), len(lines))
                block = "\n".join(lines[i:j])
                self.check_tags(block, n, BLOCK_TAGS)
                for k, raw in enumerate(lines[i:j]):
                    for tag in re.findall(r"<(/?)details\b", raw, re.I):
                        if not tag:
                            self.folds.append(n + k)
                        elif self.folds:
                            self.folds.pop()
                        else:
                            self.fail(n + k, "</details> without <details>")
                out.append(self.raw(block))
                i = j
            elif s.startswith("|") and i + 1 < len(lines) and re.fullmatch(r"\|?[ :|-]+\|?", lines[i + 1].strip()):
                j = next((j for j in range(i, len(lines)) if not lines[j].strip().startswith("|")), len(lines))
                out.append(self.table(lines[i:j], n))
                i = j
            elif LIST.match(line):
                i = self.list(lines, i, start, out)
            else:
                j = i + 1
                while j < len(lines) and lines[j].strip() and not self.starts_block(lines[j]):
                    if re.fullmatch(r"=+|-+", lines[j].strip()):
                        self.fail(start + j, "setext heading is not supported; use #")
                    if "|" in lines[j] and re.fullmatch(r"[ :|-]+", lines[j].strip()):
                        self.fail(start + j, "a table needs a leading |")
                    j += 1
                out.append("<p>%s</p>" % self.inline("\n".join(x.strip() for x in lines[i:j]), n))
                i = j
        return out

    def starts_block(self, line):
        s = line.strip()
        return bool(FENCE.match(line) or re.match(r"#{1,6} ", s) or LIST.match(line) or s.startswith(("|", ">")))

    def cells(self, row):
        return [c.strip() for c in re.split(r"(?<!\\)\|", row.strip().strip("|"))]

    def table(self, rows, n):
        width = len(self.cells(rows[0]))
        for k, r in enumerate(rows[2:]):
            if len(self.cells(r)) != width:
                self.fail(n + k + 2, "table row has %d cells, the header %d (escape a | inside a cell as \\|)" % (len(self.cells(r)), width))
        head = "".join("<th>%s</th>" % self.inline(c, n) for c in self.cells(rows[0]))
        body = "\n".join("<tr>%s</tr>" % "".join("<td>%s</td>" % self.inline(c, n + k + 2) for c in self.cells(r))
                         for k, r in enumerate(rows[2:]))
        return "<table>\n<thead><tr>%s</tr></thead>\n<tbody>\n%s\n</tbody>\n</table>" % (head, body)

    def list(self, lines, i, start, out):
        indent, marker = len(LIST.match(lines[i]).group(1)), LIST.match(lines[i]).group(2)
        tag = "ul" if marker in "-*" else "ol"
        first_n = int(marker[:-1]) if tag == "ol" else 1
        items = []
        while i < len(lines):
            m = LIST.match(lines[i])
            if not m or len(m.group(1)) != indent:
                if lines[i].strip() and len(lines[i]) - len(lines[i].lstrip()) <= indent:
                    self.fail(start + i, "lazy continuation is not supported; indent the line or add a blank line")
                break
            if (m.group(2) in "-*") != (tag == "ul"):
                self.fail(start + i, "a bullet list next to an ordered list is not supported; add text between")
            if re.match(r"\[[ xX]\] ", lines[i][len(m.group(0)):]):
                self.fail(start + i, "task list items are not supported")
            width, body, first = len(m.group(0)), [lines[i][len(m.group(0)):]], start + i
            i += 1
            while i < len(lines):
                nxt = lines[i]
                if nxt.strip() and len(nxt) - len(nxt.lstrip()) <= indent:
                    break
                if not nxt.strip() and not (i + 1 < len(lines) and len(lines[i + 1]) - len(lines[i + 1].lstrip()) > indent and lines[i + 1].strip()):
                    break
                body.append(nxt[width:] if nxt[:width].strip() == "" else nxt.lstrip())
                i += 1
            parts = self.blocks(body, first)
            if parts and parts[0].startswith("<p>") and (len(parts) == 1 or parts[1].startswith(("<ul>", "<ol>"))):
                parts[0] = parts[0][3:-4]
            sep = "" if len(parts) > 1 and parts[1].startswith(("<ul>", "<ol>")) else "\n"
            items.append("<li>%s</li>" % sep.join(parts))
        j = next((j for j in range(i, len(lines)) if lines[j].strip()), len(lines))
        m = LIST.match(lines[j]) if j < len(lines) else None
        if j > i and m and len(m.group(1)) == indent:
            self.fail(start + j, "a loose list (blank line between items) is not supported")
        start_attr = ' start="%d"' % first_n if first_n != 1 else ""
        out.append("<%s%s>\n%s\n</%s>" % (tag, start_attr, "\n".join(items), tag))
        return i


def render(src, link=lambda u: u, image=lambda u: u):
    """Returns (html, ids): the HTML and the heading ids, for anchor checks."""
    r = Renderer(link, image)
    out = "\n".join(r.blocks(src.replace("\t", "    ").split("\n"), 1))
    if r.folds:
        r.fail(r.folds[-1], "unclosed <details>")
    return out, r.ids
