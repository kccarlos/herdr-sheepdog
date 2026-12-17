#!/usr/bin/env python3
"""Builds the sheepdog website from site/ into _site/ (standard library only).

  python3 -I scripts/site/build.py [--out _site] [--tag vX.Y.Z] [--preview]

The site follows releases: --tag (default: the newest v* tag) names the release whose
prompt and docs the site shows. A deploy refuses a tag older than DEPLOY_FLOOR;
--preview skips that floor, adds noindex and writes a PREVIEW file, so the output
is never deployed. Strings live in site/lang/<lang>/*.json and may use {{tag}}."""
import argparse
import glob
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
import urllib.parse
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # python3 -I leaves the script's directory out
import md  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SITE = os.path.join(ROOT, "site")
REPO = "kccarlos/herdr-sheepdog"
BASE_URL = "https://kccarlos.github.io/herdr-sheepdog/"
# The oldest release a deploy may show: v0.1.37, the first whose guide installs its own
# tag, never passes --phone-access and has Linux ARM64 builds. (On 2026-12-13 KC first
# chose v0.1.36; review of the install section showed its guide sets phone access for the
# person, so the site waits for v0.1.37.) PR builds use --preview from older tags.
DEPLOY_FLOOR = "v0.1.37"
LANGS = ["en"]  # en is served at the root; zh-Hans comes later
MAX_PAGE_BYTES = 100_000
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


def resolve(strings, context):
    return {k: inline(sub(v, context, "string " + k)) for k, v in strings.items()}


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


def page(lang, name, path, context, preview, extra=None):
    root = "./" + "../" * path.count("/")
    values = dict(context, lang=lang, root=root, canonical=BASE_URL + path, head_extra="")
    values.update(resolve(strings(lang), values))
    values.update(extra(root, values) if extra else {})
    content = values.pop("content", "")  # docs HTML goes in last, so its text is never a template
    values["prompt_mail"] = urllib.parse.quote(html.unescape(values.get("prompt", "")))
    values["robots"] = '<meta name="robots" content="noindex">' if preview else ""
    if name == "home":
        values["head_extra"] = json_ld(context["tag"], values["description"])
    values["body"] = sub(read(os.path.join(SITE, "templates", name + ".html")), dict(values, content="\x00"), name)
    return sub(read(os.path.join(SITE, "templates", "layout.html")), values, "layout").replace("\x00", content)


def git_show(tag, path):
    return subprocess.run(["git", "-C", ROOT, "show", "%s:%s" % (tag, path)], capture_output=True, check=True).stdout


def docs_list(tag):
    """The docs pages at the tag, in the order docs/README.md lists them."""
    index = git_show(tag, "docs/README.md").decode()
    names = [m for m in re.findall(r"\]\(([\w-]+)\.md\)", index)]
    return ["README"] + list(dict.fromkeys(names))


def doc_path(name):
    return {"README": "docs/", "privacy": "privacy/"}.get(name, "docs/%s/" % name)


def doc_page(tag, name, src, images):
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
        content, _ = md.render(src, link, image)
        h1 = re.search(r"<h1[^>]*>(.*?)</h1>", content, re.S)
        title = re.sub(r"<[^>]+>", "", h1.group(1)) if h1 else name
        lead = re.search(r"<p>(.*?)</p>", content, re.S)
        return {"content": content, "page_title": title, "title": "%s · sheepdog docs" % title,
                "description": html.escape(re.sub(r"<[^>]+>|\s+", " ", lead.group(1) if lead else title).strip()[:158], quote=True),
                "md_href": root + ("docs/README.md" if name == "README" else "docs/%s.md" % name),
                "edit_href": "https://github.com/%s/edit/main/docs/%s.md" % (REPO, name),
                "toc": "".join('<li><a href="#%s">%s</a></li>' % h for h in re.findall(r'<h2 id="([^"]+)">(.*?)</h2>', content)),
                "nav_items": "".join('<li><a href="%s%s"%s>%s</a></li>' % (root, doc_path(n), ' aria-current="page"' if n == name else "", values["doc_titles"][n])
                                     for n in values["doc_names"])}
    return extra


def build_docs(out, tag, context, preview, ref):
    """/docs/ from the release tag: one page per doc listed in docs/README.md, a .md twin of
    each, the images they use, and /llms.txt. Returns the page paths for the sitemap."""
    names, images, paths = docs_list(ref), set(), []
    sources = {n: git_show(ref, "docs/%s.md" % n).decode() for n in names}
    if "agent-setup" in sources:
        sources["agent-setup"] = stamp_guide(sources["agent-setup"], tag)
    titles = {n: html.escape(re.search(r"^# (.+)$", s, re.M).group(1).strip("*`")) for n, s in sources.items()}
    ctx = dict(context, doc_names=names, doc_titles=titles)
    for n in names:
        path = doc_path(n)
        try:
            text = page("en", "docs", path, ctx, preview, doc_page(tag, n, sources[n], images))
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
    write(os.path.join(out, "llms.txt"), "# sheepdog\n\n> Manage your Herdr agents by voice. Docs for %s, as Markdown.\n\n## Docs\n\n%s"
          % (tag, "".join("- [%s](%sdocs/%s.md)\n" % (html.unescape(titles[n]), BASE_URL, n) for n in names)))
    return paths


def build(out, tag, preview, fetch=None, docs_ref=None):
    """docs_ref: where the docs come from, the tag unless a PR previews its own docs."""
    if docs_ref and not preview:
        raise BuildError("--docs-ref is for previews; a release shows the docs at its tag")
    check_floor(tag, preview)
    context = {"tag": tag, "base_url": BASE_URL, "guide_url": guide_url(tag), "raw_url": RAW % tag, "repo_url": "https://github.com/" + REPO,
               "tree_url": "https://github.com/%s/blob/%s/" % (REPO, tag)}
    if os.path.isdir(out):
        shutil.rmtree(out)
    shutil.copytree(os.path.join(SITE, "static"), os.path.join(out, "static"))
    paths = [""]
    for lang in LANGS:
        write(os.path.join(out, "index.html"), page(lang, "home", "", context, preview))
    paths += build_docs(out, tag, context, preview, docs_ref or tag)
    write(os.path.join(out, "sitemap.xml"), '<?xml version="1.0" encoding="UTF-8"?>\n'
          '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n%s</urlset>\n'
          % "".join("<url><loc>%s%s</loc></url>\n" % (BASE_URL, p) for p in paths))
    write(os.path.join(out, "robots.txt"), "User-agent: *\n%s\nSitemap: %ssitemap.xml\n"
          % ("Disallow: /" if preview else "Allow: /", BASE_URL))
    if preview:
        write(os.path.join(out, "PREVIEW"), "Built with --preview from %s: do not deploy.\n" % tag)
    check(out, tag, fetch)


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
        self.links += [a[key] for key in ("href", "src", "srcset") if a.get(key)]

    def handle_endtag(self, tag):
        self.in_title = False

    def handle_data(self, data):
        if self.in_title:
            self.title += data.strip()


def check(out, tag, fetch=None):
    """Fails the build on a broken link or anchor, a missing alt, lang or title, a {{ left over,
    a page of 100 KB or more, a prompt or install line pinned to another tag than the docs, keyframes that move anything but opacity and transform, raw hex outside the CSS token blocks, or a guide URL that does not answer."""
    errors, pages = [], {}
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
        if len(text.encode()) >= MAX_PAGE_BYTES:
            errors.append("%s: %d KB, the limit is 100 KB" % (rel, len(text.encode()) // 1000))
    for path, p in pages.items():
        for link in p.links:
            if re.match(r"[a-z]+:", link):
                continue
            target, _, frag = link.partition("#")
            dest = os.path.normpath(os.path.join(os.path.dirname(path), target)) if target else path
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
    ap.add_argument("--offline", action="store_true", help="skip the check that the guide URL answers")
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
