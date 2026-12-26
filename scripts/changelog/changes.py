#!/usr/bin/env python3
"""What's new in Sheepdog, from changes/*.md (standard library only).

  python3 -I scripts/changelog/changes.py changelog [--as-tag TAG [--date YYYY-MM-DD]] [--out CHANGELOG.md]
  python3 -I scripts/changelog/changes.py check-changelog [--tag TAG]
  python3 -I scripts/changelog/changes.py release-notes vX.Y.Z
  python3 -I scripts/changelog/changes.py testflight ios-vX.Y.Z
  python3 -I scripts/changelog/changes.py check

Each file in changes/ is one user-visible change (changes/README.md has the format).
Its version comes from git: the first v* tag and the first ios-v* tag that contain a
commit that added the file. A file may name them itself (version, app_version, date),
as the entries written after the fact do. A change no tag contains yet is unreleased:
CHANGELOG.md lists it under Unreleased, and the website and release notes leave it out.

  changelog      writes CHANGELOG.md (or prints it with no --out); with --as-tag, as it will be
                 once that tag is cut at HEAD (the release prep PR)
  check-changelog  fails when CHANGELOG.md is not what changelog writes (--tag: the release gate)
  release-notes  prints the What's new part of a daemon release's GitHub Release notes
  testflight     prints the What to Test text of an app build
  check          fails on a change file with a bad front matter or text"""
import argparse
import datetime
import difflib
import itertools
import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
CHANGES = os.path.join(ROOT, "changes")
SITE = "https://sheepdog.top/"

KINDS = {"breaking": "Upgrade note", "new": "New", "better": "Better", "fixed": "Fixed"}
WEIGHTS = ("major", "minor")
PRODUCTS = ("computer", "app", "both")
FIELDS = {"kind", "weight", "product", "docs", "credit", "version", "app_version", "date"}
TAG = re.compile(r"v(\d+)\.(\d+)\.(\d+)")
APP_TAG = re.compile(r"ios-v(\d+)\.(\d+)\.(\d+)")
APP_VERSION = re.compile(r"(\d+)\.(\d+)\.(\d+)")
DATE = re.compile(r"\d{4}-\d{2}-\d{2}")
DOCS = re.compile(r"([a-z0-9-]+)(?:#([a-z0-9-]+))?")
# Plan ids (N12, O25, (14.3)), file paths and API routes mean nothing to a reader.
JARGON = re.compile(r"\b[NOLJ]\d+\b|\(\d+\.\d+[a-z]?\)|\b\d+[a-z]\.\d+|\b(?:internal|cmd|ios/Sources)/|/api/")
# A name in letters: no @ (GitHub would tell a stranger), no Markdown, no address
# (GitHub makes a link of www.example.com): lint refuses a dot between letters.
CREDIT = re.compile(r"[^\W\d_](?:[\w .'’-]{0,58}\w)?")
MAX_BODY = 420


class ChangeError(Exception):
    pass


def version_key(text):
    """(0, 1, 38) for v0.1.38, ios-v0.1.38 or 0.1.38; None for anything else."""
    m = re.fullmatch(r"(?:ios-)?v?(\d+)\.(\d+)\.(\d+)", text or "")
    return tuple(int(n) for n in m.groups()) if m else None


def bare(version):
    """0.1.38 for v0.1.38 or ios-v0.1.38."""
    return re.sub(r"^(ios-)?v", "", version)


class Entry:
    def __init__(self, slug, meta, body):
        self.slug, self.meta, self.body = slug, meta, body
        self.kind, self.weight, self.product = meta.get("kind"), meta.get("weight"), meta.get("product")
        self.docs = meta.get("docs")
        self.version, self.app_version, self.date = meta.get("version"), meta.get("app_version"), meta.get("date")
        self.headline, self.detail = split(body)
        if meta.get("credit"):  # part of the text, so every place that prints the change has it
            self.detail = (self.detail + " Thanks to %s." % meta["credit"]).strip()

    @property
    def tagged(self):
        """Every release the change needs has a version."""
        need = {"computer": [self.version], "app": [self.app_version], "both": [self.version, self.app_version]}
        return all(need.get(self.product, [None]))

    @property
    def released(self):
        return bool(self.date) and self.tagged

    @property
    def anchor(self):
        return "c-" + self.slug

    def shipped(self):
        """Sheepdog 0.1.38 + app 0.2.19, or the part that applies."""
        parts = []
        if self.version and self.product != "app":
            parts.append("Sheepdog " + bare(self.version))
        if self.app_version and self.product != "computer":
            parts.append("app " + bare(self.app_version))
        return " + ".join(parts)

    def rank(self):
        """Upgrade notes first, then major before minor, then new, better, fixed, then newest."""
        kind = ["fixed", "better", "new", "breaking"].index(self.kind) if self.kind in KINDS else -1
        return (self.kind == "breaking", self.weight == "major", kind, self.date or "9999", self.slug)

    def __repr__(self):
        return "Entry(%s)" % self.slug


def split(body):
    """The first sentence is the headline; the rest is the detail."""
    text = " ".join(body.split())
    m = re.search(r"[.!?](\s+|$)", text)
    if not m:
        return text, ""
    return text[:m.end()].strip(), text[m.end():].strip()


def parse(slug, text):
    if not text.startswith("---\n"):
        raise ChangeError("changes/%s.md: no front matter (start with ---)" % slug)
    head, sep, body = text[4:].partition("\n---\n")
    if not sep:
        raise ChangeError("changes/%s.md: the front matter has no closing ---" % slug)
    meta = {}
    for n, line in enumerate(head.split("\n"), 2):
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        key, colon, value = line.partition(":")
        if not colon:
            raise ChangeError("changes/%s.md:%d: %r is not key: value" % (slug, n, line))
        value = value.split(" #")[0].strip()
        meta[key.strip()] = value
    return Entry(slug, meta, body.strip())


def lint(entry, pages=None):
    """The problems with one change file, as strings; an empty list when it is fine."""
    e, where, errors = entry, "changes/%s.md" % entry.slug, []
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]*", e.slug):
        errors.append("%s: name it with lower-case letters, digits and -" % where)
    for key in sorted(set(e.meta) - FIELDS):
        errors.append("%s: unknown field %r (fields: %s)" % (where, key, ", ".join(sorted(FIELDS))))
    for key, allowed in (("kind", KINDS), ("weight", WEIGHTS), ("product", PRODUCTS)):
        if e.meta.get(key) not in allowed:
            errors.append("%s: %s must be one of %s" % (where, key, " | ".join(allowed)))
    if e.version is not None and not TAG.fullmatch(e.version):
        errors.append("%s: version %r is not a daemon tag like v0.1.38" % (where, e.version))
    if e.app_version is not None and not APP_VERSION.fullmatch(e.app_version):
        errors.append("%s: app_version %r is not an app version like 0.2.16" % (where, e.app_version))
    if e.date is not None:
        try:
            datetime.date.fromisoformat(e.date)
        except ValueError:
            errors.append("%s: date %r is not YYYY-MM-DD" % (where, e.date))
    if e.product == "computer" and e.app_version:
        errors.append("%s: a computer change has no app_version" % where)
    if e.product == "app" and e.version:
        errors.append("%s: an app change has no version" % where)
    if e.docs is not None:
        m = DOCS.fullmatch(e.docs)
        if not m:
            errors.append("%s: docs %r is not page or page#anchor" % (where, e.docs))
        elif pages is not None and m.group(1) not in pages:
            errors.append("%s: docs page %r is not a user doc (%s)" % (where, m.group(1), ", ".join(sorted(pages))))
    if "credit" in e.meta and (not CREDIT.fullmatch(e.meta["credit"]) or re.search(r"_|\w\.\w", e.meta["credit"])):
        errors.append("%s: credit is the reporter's name in plain letters, as they want it shown: no @, link, slash, colon, dot between letters or full stop at the end" % where)
    if not e.body:
        errors.append("%s: no text; write one or two sentences for users" % where)
    if len(e.body) > MAX_BODY:
        errors.append("%s: %d characters; keep it to about two sentences (%d)" % (where, len(e.body), MAX_BODY))
    if not re.search(r"[.!?]$", e.headline):
        errors.append("%s: the first sentence is the headline; end it with a full stop" % where)
    if re.search(r"<[a-zA-Z/]|\]\(|^#", e.body, re.M):
        errors.append("%s: plain text only: no HTML, links or headings (`code` and **bold** are fine)" % where)
    if JARGON.search(e.body):
        errors.append("%s: %r means nothing to a user (a plan id, a path or an API route)" % (where, JARGON.search(e.body).group()))
    return errors


# The user doc pages a change may point at: the docs index at this commit, and the pages
# the docs are moving to (a change file may name a page before the release that has it).
USER_PAGES = {"overview", "quick-start", "agent-setup", "install", "phone", "ipad", "show-screen", "mac", "browser",
              "factory", "remote-access", "app-screens", "commands", "config", "models", "faq", "troubleshooting",
              "safety", "privacy", "assistants"}


def user_pages(root=ROOT):
    pages = set(USER_PAGES)
    try:
        with open(os.path.join(root, "docs", "README.md"), encoding="utf-8") as f:
            pages |= set(re.findall(r"\]\(([\w-]+)\.md\)", f.read()))
    except OSError:
        pass
    return pages


class Git:
    """Versions and dates from git. Every call is cached; a missing tag or history gives None."""

    def __init__(self, root=ROOT):
        self.root, self._dates, self._contains, self._added_cache = root, None, {}, {}

    def run(self, *args):
        r = subprocess.run(["git", "-C", self.root] + list(args), capture_output=True, text=True)
        return r.stdout if r.returncode == 0 else ""

    def added(self, path):
        """Every commit that added path. A stacked branch with main merged in has two: its own
        and main's squash of it (--full-history: git log would follow only one side)."""
        if path not in self._added_cache:
            out = self.run("log", "--full-history", "--diff-filter=A", "--format=%H", "--", path)
            self._added_cache[path] = tuple(out.split())
        return self._added_cache[path]

    def first_tags(self, commits):
        """The first v* and ios-v* tag that contain any of commits (None for no such tag)."""
        if commits not in self._contains:
            tags = self.run("tag", *[arg for c in commits for arg in ("--contains", c)]).split()
            v = sorted((t for t in tags if TAG.fullmatch(t)), key=version_key)
            a = sorted((t for t in tags if APP_TAG.fullmatch(t)), key=version_key)
            self._contains[commits] = (v[0] if v else None, a[0] if a else None)
        return self._contains[commits]

    def tag_date(self, tag):
        """The tag's date in its own time zone (the maintainer's: Pacific)."""
        if self._dates is None:
            out = self.run("for-each-ref", "--format=%(refname:short) %(creatordate:short)", "refs/tags")
            self._dates = dict(line.split(" ", 1) for line in out.splitlines() if " " in line)
        return self._dates.get(tag)


class AsTag:
    """git as it will be once each tag in pending is cut at HEAD: it contains every commit (and
    every file not committed yet) that no tag of its kind contains. dates ({tag: YYYY-MM-DD})
    replace those tags' dates."""

    def __init__(self, git, pending=(), dates=None):
        self.git, self.pending, self.dates = git, sorted(pending, key=version_key), dates or {}

    def __getattr__(self, name):
        return getattr(self.git, name)

    def added(self, path):
        return self.git.added(path) or ("HEAD",)

    def first_tags(self, commits):
        v, a = self.git.first_tags(commits)
        v = v or next((t for t in self.pending if TAG.fullmatch(t)), None)
        a = a or next((t for t in self.pending if APP_TAG.fullmatch(t)), None)
        return v, a

    def tag_date(self, tag):
        return self.dates.get(tag) or self.git.tag_date(tag)


def resolve(entry, git):
    """Fills in the version, app_version and date a change file leaves out, from git."""
    if entry.released or entry.date:
        return entry
    commits = git.added(os.path.join("changes", entry.slug + ".md"))
    if not commits:
        return entry
    vtag, atag = git.first_tags(commits)
    if entry.product in ("computer", "both") and not entry.version:
        entry.version = vtag
    if entry.product in ("app", "both") and not entry.app_version and atag:
        entry.app_version = bare(atag)
    if entry.tagged:
        dates = []
        if entry.product != "app":
            dates.append(git.tag_date(entry.version))
        if entry.product != "computer":
            dates.append(git.tag_date("ios-v" + entry.app_version))
        dates = [d for d in dates if d]
        entry.date = max(dates) if dates else None
    return entry


def load(directory=CHANGES, git=None, strict=True):
    """Every change in directory, with its versions resolved, newest first. strict: fail on
    the first file with a problem (the website and the release notes must not guess)."""
    git = git or Git()
    entries = []
    for name in sorted(os.listdir(directory)) if os.path.isdir(directory) else []:
        if not name.endswith(".md") or name == "README.md":
            continue
        with open(os.path.join(directory, name), encoding="utf-8") as f:
            entry = parse(name[:-3], f.read())
        if strict:
            errors = lint(entry)
            if errors:
                raise ChangeError("\n".join(errors))
        entries.append(resolve(entry, git))
    return order(entries)


def order(entries):
    """Unreleased first, then by month, newest first; inside a month by rank()."""
    return sorted(entries, key=lambda e: ((e.date or "9999")[:7] if e.released else "9999", e.rank()), reverse=True)


FIRST_RELEASE = "2026-10-15"  # v0.1.0: what was there on that day is one group of its own


def months(entries):
    """[(key, entries)] for the released entries, newest first: a key is YYYY-MM, or
    "first-release" for what the first release had."""
    out = {}
    for e in entries:
        if e.released:
            out.setdefault((e.date[:7], e.date > FIRST_RELEASE), []).append(e)
    return [("first-release" if not later else month, order(v)) for (month, later), v in sorted(out.items(), reverse=True)]


def month_name(key):
    if key == "first-release":
        d = datetime.date.fromisoformat(FIRST_RELEASE)
        return "%s %d, %d: the first release" % (d.strftime("%B"), d.day, d.year)
    return datetime.date(int(key[:4]), int(key[5:]), 1).strftime("%B %Y")


def span(entries):
    """Sheepdog 0.1.33 to 0.1.38 · app 0.2.14 to 0.2.20, for the releases a month's entries name."""
    parts = []
    for name, versions in (("Sheepdog", [e.version for e in entries if e.version and e.product != "app"]),
                           ("app", [e.app_version for e in entries if e.app_version and e.product != "computer"])):
        versions = sorted({bare(v) for v in versions}, key=version_key)
        if versions:
            parts.append(name + " " + (versions[0] if len(versions) == 1 else "%s to %s" % (versions[0], versions[-1])))
    return " · ".join(parts)


# Where a doc page lived before the docs were regrouped (late 2026). A release's docs come
# from its tag, so a link to a new page falls back to the old page, or the old page's
# section, until a release has the new one. Tried in order; README is the docs index.
FALLBACKS = {
    "phone": ["iphone-app"],
    "ipad": ["iphone-app#on-ipad", "phone", "iphone-app"],
    "show-screen": ["iphone-app#show-screen-mac", "phone", "iphone-app"],
    "app-screens": ["iphone-app#what-it-does", "phone", "iphone-app"],
    "mac": ["desktop"],
    "install": ["quick-start#install"],
    "browser": ["remote-access"],
    "overview": ["README"],
}


def heading_ids(markdown):
    """The ids of a doc's headings, as scripts/site/md.py makes them (fences skipped)."""
    ids, fenced = set(), False
    for line in markdown.split("\n"):
        if line.lstrip().startswith("```"):
            fenced = not fenced
        m = None if fenced else re.match(r"#{1,6} +(.*?)\s*#*$", line.strip())
        if m:
            base = re.sub(r"[^\w\- ]", "", re.sub(r"<[^>]+>", "", m.group(1)).lower()).replace(" ", "-")
            s, n = base, 0
            while s in ids:
                n += 1
                s = "%s-%d" % (base, n)
            ids.add(s)
    return ids


def resolve_docs(target, pages):
    """(page, anchor) for a docs target like show-screen or factory#needs, falling back as
    FALLBACKS says; None when no page in pages ({page: heading ids}) fits. An anchor the
    page lacks is dropped rather than linked broken."""
    page, _, anchor = target.partition("#")
    for cand in [target] + FALLBACKS.get(page, []):
        p, _, a = cand.partition("#")
        a = a or (anchor if p == page else "")
        if p in pages:
            return p, a if a in pages[p] else ""
    return None


def published_pages(git, ref):
    """{page: heading ids} of the docs the website shows for ref (docs/README.md's links)."""
    index = git.run("show", "%s:docs/README.md" % ref)
    if not index:
        return {}
    pages = {"README": heading_ids(index)}
    for name in dict.fromkeys(re.findall(r"\]\(([\w-]+)\.md\)", index)):
        pages[name] = heading_ids(git.run("show", "%s:docs/%s.md" % (ref, name)))
    return pages


def page_path(page):
    return {"README": "docs/", "privacy": "privacy/"}.get(page, "docs/%s/" % page)


def docs_url(entry, site=SITE, pages=None):
    """The website address of the entry's docs; with pages, only one that exists there."""
    if not entry.docs:
        return None
    if pages is None:
        page, _, anchor = entry.docs.partition("#")
    else:
        found = resolve_docs(entry.docs, pages)
        if not found:
            return None
        page, anchor = found
    return "%s%s%s" % (site, page_path(page), "#" + anchor if anchor else "")


def bullet(entry, site=SITE, when=True, pages=None):
    """One Markdown bullet: **Kind: headline.** detail *(shipped, date)* [Docs](url)."""
    line = "- **%s: %s**" % (KINDS[entry.kind], entry.headline)
    if entry.detail:
        line += " " + entry.detail
    if when and entry.released:
        line += " *(%s, %s)*" % (entry.shipped(), entry.date)
    elif not when and entry.product == "both" and entry.app_version:
        line += " *(needs app %s or later)*" % bare(entry.app_version)
    url = docs_url(entry, site, pages)
    if url:
        line += " [Docs](%s)" % url
    return line


def changelog(entries, site=SITE, pages=None):
    """CHANGELOG.md: unreleased changes, then each month newest first. pages: the docs on
    the website ({page: heading ids}), so every Docs link works when it is written."""
    out = ["# Changelog", "",
           "What changed for people who use Sheepdog, newest first. This file is generated from",
           "[changes/](changes/) by `scripts/changelog/changes.py` (`make changelog`); do not edit it",
           "by hand. Every commit of a release is listed in its",
           "[GitHub Release](https://github.com/kccarlos/herdr-sheepdog/releases), and the website",
           "shows the same list at %schangelog/." % site, ""]
    unreleased = [e for e in entries if not e.released]
    if unreleased:
        out += ["## Unreleased", ""] + [bullet(e, site, pages=pages) for e in unreleased] + [""]
    for key, group in months(entries):
        out += ["## %s" % month_name(key), "", span(group), ""] + [bullet(e, site, pages=pages) for e in group] + [""]
    return "\n".join(out).rstrip() + "\n"


def release_notes(entries, tag, site=SITE, pages=None):
    """The What's new part of the GitHub Release for daemon tag vX.Y.Z (empty when it has none)."""
    # Selected by this side's own tag: a change for both parts belongs in the daemon's notes as
    # soon as the daemon ships it, even while the app side is still waiting for its tag.
    mine = order([e for e in entries if e.product != "app" and e.version == tag])
    if not mine:
        return ""
    out = ["## What's new in %s" % tag, ""] + [bullet(e, site, when=False, pages=pages) for e in mine]
    return "\n".join(out) + "\n\n"


def testflight(entries, tag):
    """The TestFlight What to Test text for app tag ios-vX.Y.Z: plain text, under 4000 characters."""
    if not APP_TAG.fullmatch(tag):
        raise ChangeError("%r is not an app tag like ios-v0.2.20" % tag)
    version = bare(tag)
    mine = order([e for e in entries if e.product != "computer" and e.app_version == version])
    if not mine:
        return ("Sheepdog %s has fixes and small changes and nothing new to try. Please use the app as you "
                "usually do and report anything that looks wrong.\n" % version)
    out = ["New in Sheepdog %s:" % version, ""]
    for e in mine:
        text = (e.headline + " " + e.detail).strip().replace("`", "").replace("**", "")
        if e.product == "both" and e.version:
            text += " Needs Sheepdog %s or later on your computer." % bare(e.version)
        out.append("- %s%s" % ("" if e.kind == "new" else KINDS[e.kind] + ": ", text))
    text = "\n".join(out) + "\n"
    return text if len(text) < 4000 else text[:3990].rsplit("\n", 1)[0] + "\n…\n"


def expected(git, pending=(), directory=None):
    """CHANGELOG.md as changelog writes it. Docs links follow the newest v* tag's docs, or
    HEAD's when that tag is one in pending (not cut yet)."""
    vtags = [t for t in git.run("tag", "-l", "v*").split() if TAG.fullmatch(t)]
    newest = max(vtags + [t for t in pending if TAG.fullmatch(t)], key=version_key, default=None)
    ref = "HEAD" if newest in pending else newest
    return changelog(load(directory or os.path.join(ROOT, "changes"), git),
                     pages=(published_pages(git, ref) or None) if ref else None)


SHIPPED = re.compile(r"\*\(((?:Sheepdog|app) [^)]*), (\d{4}-\d{2}-\d{2})\)\*")
DATE_SLACK = 7  # days a release's date in CHANGELOG.md may differ from its tag's


def named(text):
    """{tag: dates} for every release CHANGELOG.md text names, with the dates it gives it."""
    out = {}
    for shipped, date in SHIPPED.findall(text):
        for part in shipped.split(" + "):
            who, _, version = part.partition(" ")
            out.setdefault(("v" if who == "Sheepdog" else "ios-v") + version, set()).add(date)
    return out


def released_part(text):
    return re.sub(r"(?ms)^## Unreleased\n.*?(?=^## |\Z)", "", text)


def without(text, drop):
    """text with no span lines, no entries of the releases in drop and no month left empty."""
    out = []
    for line in text.split("\n"):
        m = SHIPPED.search(line)
        if not re.match(r"(?:Sheepdog|app) \d", line) and not (m and set(named(m.group(0))) & set(drop)):
            out.append(line)
    text = re.sub(r"(?m)^## [^\n]*\n\s*(?=^## |\Z)", "", "\n".join(out))
    return re.sub(r"\n{3,}", "\n\n", text).strip() + "\n"


def pending_tags(text, tags, given=()):
    """The releases text names that have no tag yet, plus given; a given tag replaces a named
    one of its kind (a prep for ios-v0.2.24 replaces one for ios-v0.2.23 that was not tagged)."""
    kinds = [k for k in (TAG, APP_TAG) if any(k.fullmatch(t) for t in given)]
    kept = [t for t in named(text) if t not in tags and not any(k.fullmatch(t) for k in kinds)]
    return kept + [t for t in given if t not in kept]


def stale(text, git, tag=None, directory=None):
    """None when the released part of text (a committed CHANGELOG.md) is what changelog writes
    for the tags that exist, else a diff. A release the text names that has no tag yet is a
    merged release prep: with tag (the release gate) it counts as cut at HEAD; without (the PR
    check) its entries are left out like Unreleased ones, so a change merged before that tag does
    not fail an unrelated PR (the gate still does). The newest release of each kind may keep the
    date the text gives it when that is within DATE_SLACK days of its tag's, because the prep PR
    is written before the tag."""
    if git.run("rev-parse", "--is-shallow-repository").strip() == "true":
        raise ChangeError("this clone is shallow; fetch the whole history and the tags first")
    tags = set(git.run("tag", "-l").split())
    if tag and tag not in tags:
        raise ChangeError("no tag %s here (git fetch --tags)" % tag)
    releases = named(text)
    pending = [t for t in releases if t not in tags]
    drop, pending = (pending, []) if not tag else ([], pending)
    # Only the newest release of each kind, and one not tagged yet, can still have its prep's date.
    newest = {max((t for t in tags if kind.fullmatch(t)), key=version_key, default=None) for kind in (TAG, APP_TAG)}
    choices = []
    for t, dates in sorted(releases.items()):
        if t in drop:
            continue
        real = git.tag_date(t)
        ok = [d for d in sorted(dates) if t in newest and d != real and abs(
            (datetime.date.fromisoformat(d) - datetime.date.fromisoformat(real)).days) <= DATE_SLACK]
        choices.append([(t, d) for d in ([real] if real else []) + (ok if real else sorted(dates))])
    def part(s):
        # A merged prep of a v* release already links to the docs of that release, so while it waits
        # for its tag the PR check leaves the Docs links out; the gate compares them.
        if any(TAG.fullmatch(t) for t in drop):
            s = re.sub(r" \[Docs\]\([^)\n]*\)$", "", s, flags=re.M)
        return without(released_part(s), drop) if drop else released_part(s)
    want = None
    for combo in itertools.product(*choices):
        out = expected(AsTag(git, pending, dict(combo)), pending, directory)
        if part(out) == part(text):
            return None
        want = want or out
    want = want or expected(AsTag(git, pending), pending, directory)
    diff = difflib.unified_diff(part(text).splitlines(), part(want).splitlines(),
                                "CHANGELOG.md", "expected", lineterm="")
    return "\n".join(list(diff)[:40])


def check(directory=CHANGES):
    errors = []
    pages = user_pages()
    for name in sorted(os.listdir(directory)) if os.path.isdir(directory) else []:
        if not name.endswith(".md") or name == "README.md":
            continue
        with open(os.path.join(directory, name), encoding="utf-8") as f:
            try:
                errors += lint(parse(name[:-3], f.read()), pages)
            except ChangeError as e:
                errors.append(str(e))
    return errors


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    c = sub.add_parser("changelog", help="write CHANGELOG.md")
    c.add_argument("--out", help="the file to write (default: print it)")
    c.add_argument("--as-tag", action="append", default=[],
                   help="as it will be once this v* or ios-v* tag is cut at HEAD; a release that\n"
                        "CHANGELOG.md names and that has no tag yet stays, unless this replaces it")
    c.add_argument("--date", type=datetime.date.fromisoformat, help="that tag's date (default: today, or the tag's own if it exists)")
    g = sub.add_parser("check-changelog", help="fail when CHANGELOG.md is not generated")
    g.add_argument("--tag", help="the v* or ios-v* tag being released (the release gate)")
    sub.add_parser("release-notes", help="What's new for a daemon release").add_argument("tag")
    sub.add_parser("testflight", help="What to Test for an app build").add_argument("tag")
    sub.add_parser("check", help="lint changes/*.md")
    args = ap.parse_args(argv)
    try:
        if args.cmd == "check":
            errors = check()
            if errors:
                sys.exit("changes: %d problem(s):\n  %s" % (len(errors), "\n  ".join(errors)))
            print("changes: ok")
            return
        git = Git(ROOT)
        if args.cmd == "check-changelog":
            tag = args.tag
            if tag and not (TAG.fullmatch(tag) or APP_TAG.fullmatch(tag)):
                raise ChangeError("%r is not a tag like v0.1.40 or ios-v0.2.23" % tag)
            with open(os.path.join(ROOT, "CHANGELOG.md"), encoding="utf-8") as f:
                diff = stale(f.read(), git, tag)
            if diff is None:
                print("changelog: CHANGELOG.md is current")
                return
            if tag:
                v, a = "v" + bare(tag), "ios-v" + bare(tag)  # a release is both, on one commit
                both = v + " " + a
                sys.exit("changelog: CHANGELOG.md is not current for %s, so the release stops here.\n%s\n\n"
                         "To fix it:\n  1. Delete both tags: git push --delete origin %s && git tag -d %s\n"
                         "  2. On main, run make changelog TAG=\"%s\" and merge CHANGELOG.md in a PR.\n"
                         "  3. Tag the merge commit again: git tag %s <commit> && git tag %s <commit> && "
                         "git push --atomic origin %s"
                         % (tag, diff, both, both, both, v, a, both))
            sys.exit("changelog: CHANGELOG.md is not what make changelog writes; run it (with TAG=<tag> for a release\n"
                     "being prepared) and commit the result.\n" + diff)
        entries = load(os.path.join(ROOT, "changes"), git)
        if args.cmd == "changelog":
            tags = args.as_tag
            for tag in tags:
                if not (TAG.fullmatch(tag) or APP_TAG.fullmatch(tag)):
                    raise ChangeError("%r is not a tag like v0.1.40 or ios-v0.2.23" % tag)
            date = (args.date or datetime.date.today()).isoformat()
            try:
                with open(os.path.join(ROOT, "CHANGELOG.md"), encoding="utf-8") as f:
                    committed = f.read()
            except OSError:
                committed = ""
            pending = pending_tags(committed, set(git.run("tag", "-l").split()), tags)
            dates = {t: min(named(committed)[t]) for t in pending if t not in tags}
            dates.update({t: date for t in tags if not git.tag_date(t)})
            text = expected(AsTag(git, pending, dates), pending)
            if args.out:
                with open(args.out, "w", encoding="utf-8") as f:
                    f.write(text)
            else:
                sys.stdout.write(text)
        elif args.cmd == "release-notes":
            if not TAG.fullmatch(args.tag):
                raise ChangeError("%r is not a daemon tag like v0.1.38" % args.tag)
            sys.stdout.write(release_notes(entries, args.tag, pages=published_pages(git, args.tag) or None))
        else:
            sys.stdout.write(testflight(entries, args.tag))
    except ChangeError as e:
        sys.exit("changes: %s" % e)


if __name__ == "__main__":
    main()
