#!/usr/bin/env python3
"""Builds the sheepdog website from site/ into _site/ (standard library only).

  python3 -I scripts/site/build.py [--out _site] [--tag vX.Y.Z] [--preview]

The site follows releases: --tag (default: the newest v* tag) names the release whose
prompt and docs the site shows. A deploy refuses a tag older than DEPLOY_FLOOR;
--preview skips that floor, adds noindex and writes a PREVIEW file, so the output
is never deployed. Strings live in site/lang/<lang>/*.json and may use {{tag}}.

The changelog (/changelog/, /changelog.xml, /changelog.md) comes from changes/ in this
checkout (main), not from the tag, so an app-only change shows once its ios-v* tag exists."""
import argparse
import datetime
import glob
import hashlib
import html.parser
import json
import os
import posixpath
import re
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # python3 -I leaves the script's directory out
sys.path.insert(1, os.path.join(ROOT, "scripts", "changelog"))
import md  # noqa: E402
import changes  # noqa: E402

SITE = os.path.join(ROOT, "site")
REPO = "kccarlos/herdr-sheepdog"
BASE_URL = changes.SITE
# The oldest release a deploy may show: v0.2.26, the first with the shared gateway, which the
# front page shows as working. It follows v0.1.42: the daemon, Mac and iOS now share one number.
# PR builds use --preview from older tags.
DEPLOY_FLOOR = "v0.2.26"
# The four doors: one page each at /start/<machine>/, all from templates/start.html.
MACHINES = ["mac-app", "mac-terminal", "linux", "server"]
VARIANTS = MACHINES + ["support", "factory", "notfound"]  # the pages a "key.<page>" string may name
# "What it works with" on the front page: one row per label (a string), per name (name, tested, icon).
# Until tested is True the name is quiet and says "soon": to announce one, change only its flag here. The icon is a file in site/static/img/marks;
# "" shows the name alone, everywhere on the page. Some owners ask for approval: see README.txt there.
WORKS = [
    ("wk_idea", [("Claude Duet", True, "claude-duet.png"), ("OpenAI Dots", True, "chatgpt-dots.png"), ("Grok Bot", True, "GrokBot_Mark_Black.svg"),
                 ("Gemini", True, "gemini-platform.png"), ("Meta Muse", True, "muse-color.svg")]),
    ("wk_build", [("Claude Code", True, "claudecode-color.svg"), ("Codex", True, "codex.png"), ("Antigravity CLI", True, "antigravity-color.svg"),
                  ("Pi", True, "pi-mono.svg"), ("Grok Build", True, "GrokBuild_Mark_Black.svg"), ("OpenCode", True, "opencode-mono.svg")]),
    ("wk_key", [("Google AI Studio", True, "google-ai-studio.png"), ("Gemini platform (Vertex AI)", True, "gemini-platform.png"), ("OpenAI", True, "openai-mono.svg"),
                ("Anthropic", True, "anthropic-mono.svg"), ("DeepSeek", True, "deepseek-color.svg"), ("OpenRouter", True, "openrouter-mono.svg")]),
]
LANGS = ["en"]  # en is served at the root; zh-Hans comes later
MAX_PAGE_BYTES = 100_000
MAX_MONTH_BYTES = 200_000  # a changelog page: a busy month must not stop a release's site build
CHANGELOG_ENTRIES = 60  # about this many changes on /changelog/; older months get their own page
WARN_PAGE_BYTES = 60_000  # a warning, not a failure: time to split the page
HEX = re.compile(r"#[0-9A-Fa-f]{3,8}\b")


class BuildError(Exception):
    pass


def read(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


def sub(template, values, where):
    def one(m):
        if m.group(1) not in values:
            raise BuildError("%s: no value for {{%s}}" % (where, m.group(1)))
        return values[m.group(1)]
    return re.sub(r"\{\{(\w+)\}\}", one, template)


def inline(text):
    """A string is plain text; `code` and **bold** are the only markup it may carry."""
    text = html.escape(text)
    text = re.sub(r"`([^`]+)`", r"<code>\1</code>", text)
    return re.sub(r"\*\*([^*]+)\*\*", r"<b>\1</b>", text)


def command(text):
    """A cmd_ string is shell for a copy box: no markup, and no line break inside a --flag."""
    return re.sub(r"(--[a-z-]+)", r'<span class="nw">\1</span>', html.escape(text))


def resolve(strings, context):
    return {k: (command if k.startswith("cmd_") else inline)(sub(v, context, "string " + k)) for k, v in strings.items()}


def for_variant(texts, variant):
    """The strings of one page: "s_h1.server" stands in for "s_h1" on the server's page only."""
    unknown = sorted(k for k in texts if "." in k and k.partition(".")[2] not in VARIANTS)
    if unknown:
        raise BuildError("no page takes the strings %s; the pages are %s" % (", ".join(unknown), ", ".join(VARIANTS)))
    own = {k.partition(".")[0]: v for k, v in texts.items() if variant and k.endswith("." + variant)}
    return dict({k: v for k, v in texts.items() if "." not in k}, **own)


def only(template, variant):
    """Keeps {{#linux server}}...{{/}} on the pages it names and drops it from the others."""
    if variant is not None and variant not in MACHINES:
        raise BuildError("no machine %r; the machines are %s" % (variant, ", ".join(MACHINES)))

    def block(m):
        unknown = [n for n in m.group(1).split() if n not in MACHINES]
        if unknown or variant is None:
            raise BuildError("{{#%s}}: %s" % (m.group(1), "no machine " + ", ".join(unknown) if unknown else "this page is for no machine"))
        return m.group(2) if variant in m.group(1).split() else ""
    return re.sub(r"\{\{#([^{}]*)\}\}(.*?)\{\{/\}\}", block, template, flags=re.S)


def version(tag):
    m = re.fullmatch(r"v(\d+)\.(\d+)\.(\d+)", tag)
    if not m:
        raise BuildError("%r is not a release tag (vX.Y.Z)" % tag)
    return tuple(int(n) for n in m.groups())


def check_floor(tag, preview):
    if version(tag) < version(DEPLOY_FLOOR) and not preview:
        raise BuildError("%s is older than %s; use --preview to build it anyway" % (tag, DEPLOY_FLOOR))


def latest_tag():
    out = subprocess.run(["git", "-C", ROOT, "tag", "-l", "v*", "--sort=-v:refname"],
                         capture_output=True, text=True, check=True).stdout.split()
    tags = [t for t in out if re.fullmatch(r"v\d+\.\d+\.\d+", t)]
    if not tags:
        raise BuildError("no v* tag found; fetch the tags (fetch-depth: 0)")
    return tags[0]


def strings(lang):
    merged = {}
    for path in sorted(glob.glob(os.path.join(SITE, "lang", lang, "*.json"))):
        merged.update(json.loads(read(path)))
    return merged


RAW = "https://raw.githubusercontent.com/" + REPO + "/%s/"
PINS = re.compile(r"raw\.githubusercontent\.com/" + REPO + r"/([^/\s\"<]+)/|SHEEPDOG_VERSION=([^\s<\"]+)")


def guide_url(tag):
    return RAW % tag + "docs/agent-setup.md"


def app_url(tag):
    """Sheepdog.app's own file in the release. It appears only after the signing approval, so
    build() links the release page while it does not answer."""
    return "https://github.com/%s/releases/download/%s/Sheepdog-%s-macos.zip" % (REPO, tag, tag.lstrip("v"))


STAMP = "This copy is for sheepdog **%s**, the newest release when this website was built."


def stamp_guide(source, tag):
    """The website's copy of the agent guide names its release under the title. The README
    prompt points at this copy, so it needs no edit after a release, and the agent still
    installs the release the page belongs to (the guide's "Which version")."""
    title, sep, rest = source.partition("\n")
    if not title.startswith("# ") or not sep:
        raise BuildError("docs/agent-setup.md does not start with a # title")
    return "%s\n\n%s\n%s" % (title, STAMP % tag, rest)


def json_ld(tag, description):
    return '<script type="application/ld+json">%s</script>' % json.dumps({
        "@context": "https://schema.org", "@type": "SoftwareApplication", "name": "sheepdog",
        "applicationCategory": "DeveloperApplication", "operatingSystem": "macOS on Apple silicon, Linux",
        "softwareVersion": tag.lstrip("v"), "url": BASE_URL, "description": description,
        "downloadUrl": "https://github.com/%s/releases/tag/%s" % (REPO, tag),
        "license": "https://opensource.org/licenses/MIT",
        "offers": {"@type": "Offer", "price": "0", "priceCurrency": "USD"}}, indent=1)


def works(values):
    """The three rows, and each name's icon alone as {{i_claude_code}} for the pictures."""
    def icon(file):  # site.css turns a -mono file white in the dark; a _Black file has a _White twin for that
        if not file:
            return ""
        src, black = values["root"] + "static/img/marks/" + file, "_Black" in file
        img = '<img class="ic%s" src="%s" alt="" width="20" height="20">' % (" mono" if "-mono" in file else " pad" if black else "", src)
        return '<picture><source media="(prefers-color-scheme: dark)" srcset="%s">%s</picture>' % (src.replace("_Black", "_White"), img) if black else img
    rows = []
    for label, names in WORKS:
        items = "".join('<li style="--n:%d"%s>%s%s%s</li>' % (
            n, "" if ready else ' class="mut"', icon(file), name, "" if ready else " <small>%s</small>" % values["soon"])
            for n, (name, ready, file) in enumerate(names))
        rows.append('<p id="%s">%s</p><ul aria-labelledby="%s">%s</ul>' % (label, values[label], label, items))
    icons = {"i_" + name.lower().replace(" ", "_"): icon(file) for _, names in WORKS for name, _, file in names}
    return dict(icons, works="".join(rows))


def page(lang, name, path, context, preview, extra=None, variant=None):
    # GitHub Pages answers any unknown address, at any depth, with /404.html: its links start at the root.
    root = "/" if name == "notfound" else "./" + "../" * path.count("/")
    values = dict(context, lang=lang, root=root, canonical=BASE_URL + path, head_extra="",
                  css_v=file_hash("site.css"), js_v=file_hash("app.js"), herd_v=file_hash("herd.js"), dog_v=file_hash("dog.wasm"))
    texts = for_variant(strings(lang), variant or name)
    values["on"] = texts.pop("on", "")  # "on this Mac", for the strings that say where
    values.update(resolve(texts, values))
    values.update(extra(root, values) if extra else {})
    content = values.pop("content", "")  # docs HTML goes in last, so its text is never a template
    values["robots"] = '<meta name="robots" content="noindex">' if preview or name == "notfound" else ""
    if name == "home":
        values["head_extra"] = json_ld(context["tag"], values["description"])
        values.update(works(values))
    values["strip"] = "" if name in ("home", "support") else sub(read(os.path.join(SITE, "templates", "strip.html")), values, "strip")
    values["body"] = sub(only(read(os.path.join(SITE, "templates", name + ".html")), variant), dict(values, content="\x00"), name)
    return sub(read(os.path.join(SITE, "templates", "layout.html")), values, "layout").replace("\x00", content)


def file_hash(name):
    """Goes after ?v= so a browser never shows a new page with the old cached file."""
    with open(os.path.join(SITE, "static", name), "rb") as f:
        return hashlib.sha256(f.read()).hexdigest()[:10]


def git_show(tag, path):
    return subprocess.run(["git", "-C", ROOT, "show", "%s:%s" % (tag, path)], capture_output=True, check=True).stdout


def docs_groups(tag):
    """[(heading, names)]: the docs pages at the tag, as the tables under docs/README.md's
    "## " headings list them. A page in no group fails the build, so the menu cannot miss
    one; a moved page (REDIRECTS) needs none."""
    groups, heading, seen = {}, "", set()
    for line in git_show(tag, "docs/README.md").decode().splitlines():
        if line.startswith("## "):
            heading = line[3:].strip()
        elif line.startswith("|"):
            for name in re.findall(r"\]\(([\w-]+)\.md\)", line):
                if heading and name not in seen:
                    groups.setdefault(heading, []).append(name)
                    seen.add(name)
    files = re.findall(r"^([\w-]+)\.md$", git_show(tag, "docs").decode(), re.M)
    missing = sorted(set(files) - seen - set(REDIRECTS) - {"README"})
    if missing:
        raise BuildError("docs pages in no group of docs/README.md at %s: %s" % (tag, ", ".join(missing)))
    return list(groups.items())


def docs_sentences(tag):
    """{name: the sentence beside it} from docs/README.md's tables, for the cards of /docs/.
    A closing "(…)" is for readers of the table and is left off."""
    index = git_show(tag, "docs/README.md").decode()
    return {name: re.sub(r"\s*\([^()]*\)$", "", text) for name, text in
            re.findall(r"^\|\s*\[[^\]]*\]\(([\w-]+)\.md\)\s*\|\s*(.*?)\s*\|\s*$", index, re.M)}


def short_name(name):
    """A page's name in the menu and on its card: its file name in words."""
    return name.replace("-", " ").capitalize()


def docs_list(tag):
    """The docs pages at the tag, in the order docs/README.md lists them."""
    return ["README"] + [n for _, names in docs_groups(tag) for n in names]


def docs_menu(groups, current, root, overview):
    """The menu beside a docs page: the overview, then each group. The longest group is
    folded, and open when it holds the current page."""
    def item(name, label):
        mark = ' aria-current="page"' if name == current else ""
        return '<li><a href="%s%s"%s>%s</a></li>' % (root, doc_path(name), mark, label)
    longest = max((names for _, names in groups), key=len)
    out = ["<ul>%s</ul>" % item("README", overview)]
    for n, (heading, names) in enumerate(groups):
        items = "".join(item(name, short_name(name)) for name in names)
        title = 'id="dg%d">%s' % (n, html.escape(heading))
        if names is longest:
            out.append('<details class="dg"%s><summary %s</summary><ul aria-labelledby="dg%d">%s</ul></details>'
                       % (" open" if current in names else "", title, n, items))
        else:
            out.append('<div class="dg"><h2 %s</h2><ul aria-labelledby="dg%d">%s</ul></div>' % (title, n, items))
    return "".join(out)


def docs_index(groups, sentences, root):
    """The body of /docs/: the first page as one wide card, then a section of cards per
    group. The longest group is looked up, not read, so it is a list; the groups after it
    are small and share a row."""
    ids = set()
    arrow = '<svg width="18" height="18" aria-hidden="true"><use href="#i-arr"/></svg>'

    def link(name, cls=""):
        text = md.render(sentences.get(name, ""))[0]
        return '<a%s href="%s%s"><b>%s</b><span>%s</span>%s</a>' % (
            cls, root, doc_path(name), short_name(name), re.sub(r"</?(a|p)\b[^>]*>", "", text), arrow if cls else "")

    def section(heading, names, cls):
        hid = md.slug(heading, ids)
        return '<section class="%s" style="--n:%d"><h2 id="%s">%s</h2><ul aria-labelledby="%s">%s</ul></section>' % (
            cls, len(names), hid, html.escape(heading), hid, "".join("<li>%s</li>" % link(n) for n in names))
    first = groups[0][1][0]
    longest = max((names for _, names in groups), key=len)
    out, small, after = [link(first, ' class="first"')], [], False
    for heading, names in groups:
        if names is longest:
            out.append(section(heading, names, "dlist"))
            after = True
        else:
            (small if after else out).append(section(heading, [n for n in names if n != first], "dsec"))
    if small:
        out.append('<div class="dsmall">%s</div>' % "".join(small))
    return "".join(out)


def doc_path(name):
    return {"README": "docs/", "privacy": "privacy/"}.get(name, "docs/%s/" % name)


def link_pictures(content):
    """Every picture in a docs page opens its full-size file; one that is a link already stays."""
    def one(m):
        if m.group(1):
            return m.group(1)
        return '<a href="%s">%s</a>' % (re.search(r'<img\b[^>]*?\bsrc="([^"]+)"', m.group(2)).group(1), m.group(2))
    return re.sub(r"(<a[\s>].*?</a>)|(<picture\b.*?</picture>|<img\b[^>]*>)", one, content, flags=re.S)


def doc_page(tag, name, src, images, sentences=None):
    """extra() for page(): renders docs/<name>.md with links rewritten for where the page lives."""
    def extra(root, values):
        def link(url):
            if re.match(r"[a-z]+:|#", url):
                return url
            path, _, frag = url.partition("#")
            target = posixpath.normpath(posixpath.join("docs", path))
            frag = "#" + frag if frag else ""
            m = re.fullmatch(r"docs/([\w-]+)\.md", target)
            if m and m.group(1) in values["doc_names"]:
                return root + doc_path(m.group(1)) + frag
            kind = "blob" if posixpath.splitext(target)[1] else "tree"
            return "https://github.com/%s/%s/%s/%s%s" % (REPO, kind, tag, target, frag)

        def image(url):
            if re.match(r"[a-z]+:", url):
                return url
            images.add(posixpath.normpath(posixpath.join("docs", url)))
            return root + "static/docs/" + posixpath.normpath(posixpath.join("docs", url))
        menu = docs_menu(values["doc_groups"], name, root, values["docs_overview"])
        if name == "README":
            title = values["doc_titles"]["README"]
            return {"content": docs_index(values["doc_groups"], sentences, root), "page_title": title,
                    "title": "%s · sheepdog docs" % title, "description": values["docs_lead"],
                    "menu": menu, "here": values["docs_overview"]}
        content = link_pictures(md.render(src, link, image)[0])
        h1 = re.search(r"<h1[^>]*>(.*?)</h1>", content, re.S)
        title = re.sub(r"<[^>]+>", "", h1.group(1)) if h1 else name
        lead = re.search(r"<p>(.*?)</p>", content, re.S)
        return {"content": content, "page_title": title, "title": "%s · sheepdog docs" % title,
                "description": html.escape(re.sub(r"<[^>]+>|\s+", " ", lead.group(1) if lead else title).strip()[:158], quote=True),
                "md_href": root + ("docs/README.md" if name == "README" else "docs/%s.md" % name),
                "edit_href": "https://github.com/%s/edit/main/docs/%s.md" % (REPO, name),
                "toc": "".join('<li><a href="#%s">%s</a></li>' % h for h in re.findall(r'<h2 id="([^"]+)">(.*?)</h2>', content)),
                "menu": menu, "here": short_name(name)}
    return extra


# Doc pages that moved. Once the docs have the new page and not the old one, the old
# address gets a page that sends the reader on (GitHub Pages has no server redirects).
REDIRECTS = {"iphone-app": "phone", "desktop": "mac", "ipad": "phone", "overview": "quick-start", "faq": "troubleshooting"}
# Where each heading of an old page went, so an old link with an anchor (in a release's notes,
# a bookmark, CHANGELOG.md) lands on the right page. Anchors not listed go to the page above.
REDIRECT_ANCHORS = {
    "iphone-app": {
        "install": "../phone/#install",
        "try-it-without-a-computer-the-demo": "../phone/#try-it-without-a-computer-the-demo",
        "screenshots": "../app-screens/#screenshots",
        "factory": "../app-screens/#factory",
        "pair": "../phone/#pair",
        "several-computers": "../phone/#several-computers",
        "agents-on-other-machines": "../phone/#agents-on-other-machines",
        "what-it-does": "../app-screens/",
        "on-ipad": "../app-screens/#ipad",
        "show-screen-mac": "../show-screen/",
        "what-the-mac-needs": "../show-screen/#what-the-mac-needs",
        "how-the-row-appears": "../show-screen/#open-it",
        "the-first-time": "../show-screen/#the-first-time",
        "in-a-session": "../show-screen/#in-a-session",
        "when-it-does-not-connect": "../show-screen/#when-it-does-not-connect",
        "ai-services-and-your-consent": "../phone/#ai-services-and-your-consent",
        "notifications": "../phone/#notifications",
        "troubleshooting": "../troubleshooting/#iphone-and-ipad-app",
    },
    "desktop": {
        "requirements": "../mac/#requirements",
        "install": "../install/#the-herdr-app-panel",
        "1-install-sheepdog": "../install/",
        "2-choose-herdr-core-if-both-backends-are-running": "../install/#first-herdr",
        "3-install-the-panel-and-layout": "../install/#the-herdr-app-panel",
        "4-install-sheepdog-app": "../install/#sheepdogapp-mac",
    },
}
REDIRECT = """<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>%(title)s · sheepdog docs</title>
<meta name="robots" content="noindex">
<link rel="canonical" href="%(canonical)s">
<meta http-equiv="refresh" content="0; url=%(target)s">
<script>var to = %(anchors)s[location.hash.slice(1)]; location.replace(to || "%(target)s" + location.hash)</script>
</head>
<body>
<p>This page moved: <a href="%(target)s">%(title)s</a>.</p>
</body>
</html>
"""


def load_docs(tag, ref):
    """(names, sources, ids): the docs pages at ref in docs/README.md's order, their Markdown
    (the agent guide stamped with the tag) and each page's heading ids."""
    names = docs_list(ref)
    sources = {n: git_show(ref, "docs/%s.md" % n).decode() for n in names}
    if "agent-setup" in sources:
        sources["agent-setup"] = stamp_guide(sources["agent-setup"], tag)
    ids = {}
    for n in names:
        try:
            ids[n] = md.render(sources[n])[1]
        except md.MarkdownError as e:
            raise BuildError("docs/%s.md at %s: %s" % (n, ref, e))
    return names, sources, ids


def template_slugs():
    """The doc pages the templates and strings link by name ({{root}}docs/<name>/)."""
    found = set()
    for path in glob.glob(os.path.join(SITE, "templates", "*.html")) + glob.glob(os.path.join(SITE, "lang", "*", "*.json")):
        text = read(path)
        found |= set(re.findall(r"\{\{root\}\}docs/([\w-]+)/", text))
        if "{{root}}privacy/" in text:
            found.add("privacy")
    return found


def check_slugs(names):
    """Templates come from main and docs from the tag: a page a template names must be in
    the docs of every tag the site may show (DEPLOY_FLOOR)."""
    missing = sorted(template_slugs() - set(names))
    if missing:
        raise BuildError("the templates link doc pages these docs do not have: %s"
                         % ", ".join(missing))


def build_docs(out, tag, context, preview, ref, docs):
    """/docs/ from the release tag: one page per doc listed in docs/README.md, a .md twin of
    each, the images they use and the moved pages' redirects. Returns the page paths for
    the sitemap and the pages' titles."""
    names, sources, _ = docs
    images, paths = set(), []
    titles = {n: html.escape(re.search(r"^# (.+)$", s, re.M).group(1).strip("*`")) for n, s in sources.items()}
    ctx = dict(context, doc_names=names, doc_titles=titles, doc_groups=docs_groups(ref))
    sentences = docs_sentences(ref)
    for n in names:
        path = doc_path(n)
        try:
            text = page("en", "docsindex" if n == "README" else "docs", path, ctx, preview,
                        doc_page(tag, n, sources[n], images, sentences))
        except md.MarkdownError as e:
            raise BuildError("docs/%s.md at %s: %s" % (n, ref, e))
        write(os.path.join(out, path, "index.html"), text)
        write(os.path.join(out, "docs", "%s.md" % n), sources[n])
        paths.append(path)
    for img in sorted(images):
        dest = os.path.join(out, "static", "docs", img)
        os.makedirs(os.path.dirname(dest), exist_ok=True)
        with open(dest, "wb") as f:
            f.write(git_show(ref, img))
    for old, new in REDIRECTS.items():
        if new in names and old not in names:
            write(os.path.join(out, "docs", old, "index.html"), REDIRECT % {
                "title": titles[new], "target": "../%s/" % new, "canonical": BASE_URL + doc_path(new),
                "anchors": json.dumps(REDIRECT_ANCHORS.get(old, {}), sort_keys=True)})
            write(os.path.join(out, "docs", "%s.md" % old), "# %s\n\nThis page moved to %sdocs/%s.md\n"
                  % (html.unescape(titles[new]), BASE_URL, new))
    return paths, titles


def nice_date(iso):
    d = datetime.date.fromisoformat(iso)
    return "%s %d, %d" % (d.strftime("%b"), d.day, d.year)


def version_ids(entry):
    """The anchors an entry can carry: v0-1-38 for a daemon release, app-0-2-16 for the app."""
    ids = []
    if entry.version and entry.product != "app":
        ids.append(re.sub(r"\W+", "-", entry.version))
    if entry.app_version and entry.product != "computer":
        ids.append("app-" + re.sub(r"\W+", "-", changes.bare(entry.app_version)))
    return ids


def plain(text):
    return re.sub(r"\*\*|`", "", text)


def changelog_split(entries):
    """(newest, older): the months /changelog/ shows itself, as many as fit in
    CHANGELOG_ENTRIES and at least the newest, and the months with a page of their own."""
    months, count, n = list(changes.months(entries)), 0, 0
    for _, group in months:
        count += len(group)
        if n and count > CHANGELOG_ENTRIES:
            break
        n += 1
    return months[:n], months[n:]


def changelog_path(key):
    return "changelog/%s/" % key


# An old link (/changelog/#v0-2-10) whose change has moved to its month's page goes there.
# anchors.json is fetched only then, so the page does not grow with every change.
MOVED = """<script>
(function () {
  function go() {
    var id = location.hash.slice(1);
    if (!id || document.getElementById(id)) return;
    fetch("anchors.json").then(function (r) { return r.json() }).then(function (moved) {
      if (Object.prototype.hasOwnProperty.call(moved, id)) location.replace(moved[id] + "/#" + id);
    }).catch(function () {});
  }
  go();
  addEventListener("hashchange", go);
})();
</script>"""


def changelog_anchors(older):
    """{anchor: month} for the changes that have left /changelog/."""
    found = {}
    for key, group in older:
        for a in ["m-" + key] + [a for e in group for a in [e.anchor] + version_ids(e)]:
            found.setdefault(a, key)
    return found


def changelog_page(shown, newest, older, ids):
    """extra() for page(): the months in shown, a section each, each release's anchor on its
    first entry. The menu lists every month: those on /changelog/ and those with their own page."""
    main = shown is newest

    def extra(root, values):
        parts, seen = [], set()
        nav = ['<li><a href="%s#m-%s">%s</a></li>' % ("" if main else root + "changelog/", key, html.escape(changes.month_name(key)))
               for key, _ in newest]
        nav += ['<li><a href="%s%s"%s>%s</a></li>' % (root, changelog_path(key), ' aria-current="page"' if not main and key == shown[0][0] else "",
                                                      html.escape(changes.month_name(key))) for key, _ in older]
        for key, group in shown:
            hid = "m-" + key
            name = html.escape(changes.month_name(key))
            parts.append('<h2 id="%s">%s</h2>\n<p class="sm mut">%s</p>\n<ul class="cl">' % (hid, name, html.escape(changes.span(group))))
            for e in group:
                marks = "".join('<span id="%s"></span>' % v for v in version_ids(e) if not (v in seen or seen.add(v)))
                found = changes.resolve_docs(e.docs, ids) if e.docs else None
                more = ' <a href="%s%s%s">%s</a>' % (root, changes.page_path(found[0]), "#" + found[1] if found[1] else "", values["cl_docs"]) if found else ""
                shipped = e.shipped().replace("Sheepdog ", values["cl_daemon"] + " ").replace("app ", values["cl_app"] + " ")
                parts.append('<li id="%s">%s<span class="chip">%s</span> <b>%s</b> %s <span class="xs mut">%s · %s</span>%s</li>' % (
                    e.anchor, marks, values["cl_" + e.kind], inline(e.headline), inline(e.detail), html.escape(shipped), nice_date(e.date), more))
            parts.append("</ul>")
        if main and older:
            parts.append("<p>%s %s</p>" % (values["cl_earlier"], " · ".join(
                '<a href="%s%s">%s</a>' % (root, changelog_path(key), html.escape(changes.month_name(key))) for key, _ in older)))
            parts.append(MOVED)
        title = values["cl_title"] if main else "%s: %s" % (values["cl_title"], html.escape(changes.month_name(shown[0][0])))
        return {"content": "\n".join(parts), "nav_items": "".join(nav), "cl_title": title, "title": "%s · sheepdog" % title,
                "description": values["cl_lead"] if main else "%s. %s" % (title, values["cl_lead"])}
    return extra


def atom(entries, title, subtitle):
    """/changelog.xml: the 50 newest released changes as an Atom feed."""
    rel = sorted((e for e in entries if e.released), key=lambda e: (e.date, e.rank()), reverse=True)[:50]
    moved = changelog_anchors(changelog_split([e for e in entries if e.released])[1])
    esc = lambda t: html.escape(t, quote=True)  # noqa: E731
    items = []
    for e in rel:
        # The id never changes, or feed readers would show the change again; the link follows it.
        uid = "%schangelog/#%s" % (BASE_URL, e.anchor)
        url = "%s%s#%s" % (BASE_URL, changelog_path(moved[e.anchor]), e.anchor) if e.anchor in moved else uid
        items.append("<entry>\n<title>%s: %s</title>\n<id>%s</id>\n<link rel=\"alternate\" type=\"text/html\" href=\"%s\"/>\n"
                     "<updated>%sT12:00:00-08:00</updated>\n<summary>%s</summary>\n</entry>\n" % (
                         esc(changes.KINDS[e.kind]), esc(plain(e.headline)), uid, url, e.date,
                         esc(("%s (%s)" % (plain(e.detail), e.shipped())).strip())))
    updated = rel[0].date if rel else "2026-10-15"
    return ('<?xml version="1.0" encoding="utf-8"?>\n<feed xmlns="http://www.w3.org/2005/Atom">\n'
            "<title>%s</title>\n<subtitle>%s</subtitle>\n<id>%schangelog/</id>\n"
            '<link rel="self" type="application/atom+xml" href="%schangelog.xml"/>\n'
            '<link rel="alternate" type="text/html" href="%schangelog/"/>\n'
            "<updated>%sT12:00:00-08:00</updated>\n<author><name>sheepdog</name></author>\n%s</feed>\n"
            % (esc(title), esc(subtitle), BASE_URL, BASE_URL, BASE_URL, updated, "".join(items)))


LLMS = """# sheepdog

> To set up Sheepdog, follow %(base)sdocs/agent-setup.md (the guide for %(tag)s). Sheepdog lets you manage your Herdr agent swarm by voice. These are the docs of %(tag)s, as Markdown.

## Docs

%(docs)s
## Changelog

- [What's new](%(base)schangelog.md): every user-visible change, newest first
"""


def build(out, tag, preview, fetch=None, docs_ref=None):
    """docs_ref: where the docs come from, the tag unless a PR previews its own docs."""
    if docs_ref and not preview:
        raise BuildError("--docs-ref is for previews; a release shows the docs at its tag")
    check_floor(tag, preview)
    ref = docs_ref or tag
    docs = load_docs(tag, ref)
    names, _, ids = docs
    check_slugs(names)
    try:
        entries = changes.load()
    except changes.ChangeError as e:
        raise BuildError("changes/: %s" % e)
    released = [e for e in entries if e.released]
    context = {"tag": tag, "base_url": BASE_URL, "guide_url": guide_url(tag), "app_url": app_url(tag), "raw_url": RAW % tag, "repo_url": "https://github.com/" + REPO,
               "tree_url": "https://github.com/%s/blob/%s/" % (REPO, tag)}
    app_status = fetch(app_url(tag)) if fetch else 200
    if app_status != 200:
        context["app_url"] = "%s/releases/tag/%s" % (context["repo_url"], tag)
        print("site build warning: %s answers %s; the page links the release instead" % (app_url(tag), app_status), file=sys.stderr)
    if os.path.isdir(out):
        shutil.rmtree(out)
    shutil.copytree(os.path.join(SITE, "static"), os.path.join(out, "static"))
    shutil.copy(os.path.join(SITE, "favicon.ico"), out)  # icon services ask for /favicon.ico
    paths = [""]
    for lang in LANGS:
        write(os.path.join(out, "index.html"), page(lang, "home", "", context, preview))
        for m in MACHINES:
            paths.append("start/%s/" % m)
            write(os.path.join(out, paths[-1], "index.html"), page(lang, "start", paths[-1], context, preview, variant=m))
        for name in ("factory", "support"):
            paths.append(name + "/")
            write(os.path.join(out, name, "index.html"), page(lang, name, paths[-1], context, preview))
    write(os.path.join(out, "404.html"), page("en", "notfound", "404.html", context, preview))  # not in paths: no sitemap
    doc_paths, titles = build_docs(out, tag, context, preview, ref, docs)
    paths += doc_paths
    newest, older = changelog_split(released)
    write(os.path.join(out, "changelog", "index.html"), page("en", "changelog", "changelog/", context, preview, changelog_page(newest, newest, older, ids)))
    write(os.path.join(out, "changelog", "anchors.json"), json.dumps(changelog_anchors(older), sort_keys=True))
    for month in older:
        write(os.path.join(out, changelog_path(month[0]), "index.html"),
              page("en", "changelog", changelog_path(month[0]), context, preview, changelog_page([month], newest, older, ids)))
    raw = strings("en")
    write(os.path.join(out, "changelog.xml"), atom(released, raw["cl_feed_title"], raw["cl_lead"]))
    # The site's copy of CHANGELOG.md: its one relative link (to changes/) points at GitHub.
    write(os.path.join(out, "changelog.md"), changes.changelog(released, BASE_URL, pages=ids)
          .replace("](changes/)", "](https://github.com/%s/tree/main/changes)" % REPO))
    paths += ["changelog/"] + [changelog_path(key) for key, _ in older]
    write(os.path.join(out, "llms.txt"), LLMS % {"base": BASE_URL, "tag": tag, "docs": "".join(
        "- [%s](%sdocs/%s.md)\n" % (html.unescape(titles[n]), BASE_URL, n) for n in names)})
    write(os.path.join(out, "sitemap.xml"), '<?xml version="1.0" encoding="UTF-8"?>\n'
          '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n%s</urlset>\n'
          % "".join("<url><loc>%s%s</loc></url>\n" % (BASE_URL, p) for p in paths))
    write(os.path.join(out, "robots.txt"), "User-agent: *\n%s\nSitemap: %ssitemap.xml\n"
          % ("Disallow: /" if preview else "Allow: /", BASE_URL))
    if preview:
        write(os.path.join(out, "PREVIEW"), "Built with --preview from %s: do not deploy.\n" % tag)
    for warning in check(out, tag, fetch):
        print("site build warning: " + warning, file=sys.stderr)


class Parse(html.parser.HTMLParser):
    def __init__(self):
        super().__init__()
        self.ids, self.links, self.errors, self.lang, self.title, self.in_title = set(), [], [], "", "", False

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if "id" in a:
            self.ids.add(a["id"])
        if tag == "html":
            self.lang = a.get("lang") or ""
        self.in_title = tag == "title"
        if tag == "img" and "alt" not in a:
            self.errors.append("<img src=%s> has no alt" % a.get("src"))
        if HEX.search(a.get("style") or ""):
            self.errors.append("raw hex %s in a style; use a token" % HEX.search(a["style"]).group())
        self.links += [a[key] for key in ("href", "src", "srcset", "data-src", "data-clip", "data-herd", "data-dog") if a.get(key)]

    def handle_endtag(self, tag):
        self.in_title = False

    def handle_data(self, data):
        if self.in_title:
            self.title += data.strip()


def check(out, tag, fetch=None):
    """Fails the build on a broken link or anchor, a missing alt, lang or title, a {{ left over,
    a page of 100 KB or more (a changelog month: 200 KB), a prompt or install line pinned to another tag than the docs, keyframes that move anything but opacity and transform, raw hex outside the CSS token blocks, or a guide URL that does not answer.
    Returns the warnings: a page of 60 KB or more, which should be split before it fails."""
    errors, warnings, pages = [], [], {}
    for path in glob.glob(os.path.join(out, "**", "*.html"), recursive=True):
        text, rel = read(path), os.path.relpath(path, out)
        p = pages[os.path.normpath(path)] = Parse()
        p.feed(text)
        errors += ["%s: %s" % (rel, e) for e in p.errors]
        if not p.lang:
            errors.append("%s: <html> has no lang" % rel)
        if not p.title:
            errors.append("%s: empty <title>" % rel)
        if not rel.startswith(("docs/", "privacy/")):  # the docs quote other tags; the site's own lines must not
            errors += ["%s: pins %s, but the docs are from %s" % (rel, pin, tag)
                       for pin in {a or b for a, b in PINS.findall(text)} if pin != tag]
        if "{{" in text:
            errors.append("%s: a {{ was left in the output" % rel)
        limit = MAX_MONTH_BYTES if rel.startswith("changelog/") else MAX_PAGE_BYTES
        if len(text.encode()) >= limit:
            errors.append("%s: %d KB, the limit is %d KB" % (rel, len(text.encode()) // 1000, limit // 1000))
        elif len(text.encode()) >= WARN_PAGE_BYTES:
            warnings.append("%s: %d KB of the %d KB limit; split it before it fails the build" % (rel, len(text.encode()) // 1000, limit // 1000))
    for path, p in pages.items():
        for link in p.links:
            if re.match(r"[a-z]+:", link):
                continue
            target, _, frag = link.partition("#")
            target = target.partition("?")[0]
            base = out if target.startswith("/") else os.path.dirname(path)
            dest = os.path.normpath(os.path.join(base, target.lstrip("/"))) if target else path
            if os.path.isdir(dest):
                dest = os.path.join(dest, "index.html")
            if not os.path.exists(dest):
                errors.append("%s: no page %s" % (os.path.relpath(path, out), link))
            elif frag and dest in pages and frag not in pages[dest].ids:
                errors.append("%s: no #%s in %s" % (os.path.relpath(path, out), frag, target or "this page"))
    for path in glob.glob(os.path.join(out, "static", "*.css")):
        for name, body in re.findall(r"@keyframes\s+([\w-]+)\s*\{((?:[^{}]*\{[^}]*\})*)\s*\}", read(path)):
            errors += ["@keyframes %s animates %s; only opacity and transform keep 60 fps" % (name, p)
                       for p in re.findall(r"([a-z-]+)\s*:", body) if p not in ("opacity", "transform")]
        values = re.findall(r":([^;{}]*)", re.sub(r":root\{[^}]*\}", "", read(path)))  # not selectors like #how
        errors += ["%s: raw hex %s outside the token blocks" % (os.path.basename(path), h)
                   for v in values for h in HEX.findall(v)]
    if fetch:
        status = fetch(guide_url(tag))
        if status != 200:
            errors.append("%s answers %s" % (guide_url(tag), status))
    if errors:
        raise BuildError("\n  ".join(["%d problem(s):" % len(errors)] + errors))
    return sorted(warnings)


def head_status(url, tries=3):
    """The HTTP status of url, or a description when it never answers (three tries)."""
    for attempt in range(tries):
        try:
            return urllib.request.urlopen(urllib.request.Request(url, method="HEAD"), timeout=15).status
        except urllib.error.HTTPError as e:
            return e.code
        except OSError as e:  # URLError, timeouts, DNS and connection errors
            reason = getattr(e, "reason", e)
            if attempt < tries - 1:
                time.sleep(2 * (attempt + 1))
    return "nothing after %d tries (%s)" % (tries, reason)


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=os.path.join(ROOT, "_site"))
    ap.add_argument("--tag", help="release tag to build (default: the newest v* tag)")
    ap.add_argument("--preview", action="store_true", help="skip the deploy floor; never deploy")
    ap.add_argument("--offline", action="store_true", help="skip the check that the guide and Mac app URLs answer")
    ap.add_argument("--docs-ref", help="with --preview: take the docs from this git ref (a PR previews its own docs)")
    args = ap.parse_args()
    try:
        tag = args.tag or latest_tag()
        build(args.out, tag, args.preview, None if args.offline else head_status, args.docs_ref)
    except BuildError as e:
        sys.exit("site build failed: %s" % e)
    print("built %s from %s%s" % (args.out, tag, " (preview)" if args.preview else ""))


if __name__ == "__main__":
    main()
