#!/usr/bin/env python3
"""The changelog check on a pull request (standard library only).

  python3 -I scripts/changelog/pr_check.py [--event $GITHUB_EVENT_PATH] [--base REV] [--head REV]

Fails when the PR title is a Conventional Commit feat(...) or fix(...) with a product
scope, the PR adds or edits no changes/*.md file, and its description does not say
no-changelog. The title and the description come from the event file GitHub writes
(GITHUB_EVENT_PATH), never from the command line, so no shell ever expands them. The
files come from git: the PR's merge commit against its first parent (the base)."""
import argparse
import json
import os
import re
import subprocess
import sys

# Scopes whose feat and fix change what a person using Sheepdog sees or does. Internal
# scopes (eval, bench, e2e, site, brand, ci, deps, prompts, plan, design, dev, test ...)
# need no changes/ file. From `git log --format=%s | grep -oE '^(feat|fix)\([a-z-]+\)'`.
PRODUCT_SCOPES = frozenset("""
api app audio brain cask cli config daemon demo desktop doctor factory hc herdr herdrcore install ios
ipad keys mac onboarding pair pairing panel phone plugin push redact relay security settings setup
show-screen spawn status supervisor update voice voice-web web window
""".split())
TITLE = re.compile(r"(feat|fix)\(([a-z0-9-]+(?:,[a-z0-9-]+)*)\)!?:\s*\S")
OPT_OUT = re.compile(r"(?<![\w-])no-changelog(?![\w-])", re.I)
COMMENT = re.compile(r"<!--.*?(?:-->|$)", re.S)


def needs_entry(title):
    """The product scope that makes a title need a changes/ file, or None."""
    m = TITLE.match((title or "").strip())
    if not m:
        return None
    return next((s for s in m.group(2).split(",") if s in PRODUCT_SCOPES), None)


def is_entry(path):
    return path.startswith("changes/") and path.endswith(".md") and path != "changes/README.md" and path.count("/") == 1


def decide(title, body, files):
    """(ok, message) for a PR with this title, description and changed files."""
    scope = needs_entry(title)
    if not scope:
        return True, "changelog: not a product feat or fix; no changes/ file needed"
    entries = [f for f in files if is_entry(f)]
    if entries:
        return True, "changelog: %s" % ", ".join(sorted(entries))
    # The PR template's own hint names no-changelog inside an HTML comment, so comments don't count.
    if OPT_OUT.search(COMMENT.sub("", body or "")):
        return True, "changelog: the description says no-changelog"
    return False, ("changelog: %r is a product change (scope %s) and adds no changes/*.md file. Add one, "
                   "one or two sentences for users (changes/README.md), or write no-changelog in the PR "
                   "description if nobody using Sheepdog would notice it." % (title.strip(), scope))


def annotation(message):
    """message as one ::error line: % and line breaks escaped as GitHub's workflow commands
    want, so a title can never start a command of its own."""
    text = re.sub(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]", "", message)
    return "::error title=Changelog::" + text.replace("%", "%25").replace("\r", "%0D").replace("\n", "%0A")


def changed_files(base, head):
    out = subprocess.run(["git", "diff", "--name-only", "--diff-filter=AMR", base, head],
                         capture_output=True, text=True, check=True).stdout
    return out.split()


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--event", default=os.environ.get("GITHUB_EVENT_PATH"), help="the event JSON (default: $GITHUB_EVENT_PATH)")
    ap.add_argument("--base", default="HEAD^1", help="the base revision (default: the merge commit's first parent)")
    ap.add_argument("--head", default="HEAD")
    args = ap.parse_args(argv)
    if not args.event:
        sys.exit("pr_check: no event file (set GITHUB_EVENT_PATH or pass --event)")
    with open(args.event, encoding="utf-8") as f:
        pr = json.load(f).get("pull_request") or {}
    title, body = pr.get("title") or "", pr.get("body") or ""
    files = changed_files(args.base, args.head) if needs_entry(title) else []
    ok, message = decide(title, body, files)
    print(message if ok else annotation(message))
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
