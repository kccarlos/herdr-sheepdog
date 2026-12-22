#!/usr/bin/env python3
"""The title, trailer and changelog checks on a pull request (standard library only).

  python3 -I scripts/changelog/pr_check.py [--event $GITHUB_EVENT_PATH] [--base REV] [--head REV]

Fails when
- the PR title is not a Conventional Commit, or the PR has one commit and its subject
  is not (GitHub gives the squash that subject, not the title);
- the description or a commit of the PR has a Claude session link or a co-author
  trailer (the squash merge copies the commit messages to main). GitHub writes
  co-author lines into the commits it makes itself; those pass;
- the title is a feat(...) or fix(...) with a product scope, the PR adds or edits no
  changes/*.md file, and its description does not say no-changelog.
The title and the description come from the event file GitHub writes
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
CONVENTIONAL = re.compile(r"(feat|fix|docs|test|refactor|ci|build|perf|chore|style|revert)(\([^()\s]+\))?!?: \S")
SESSION = re.compile(r"claude\.ai/code/session_\w|^\s*Claude-Session:", re.I | re.M)
CO_AUTHOR = re.compile(r"^\s*Co-authored-by:", re.I | re.M)
GITHUB = "GitHub"  # the committer name of merges and edits made on github.com
TITLE = re.compile(r"(feat|fix)\(([a-z0-9-]+(?:,[a-z0-9-]+)*)\)!?:\s*\S")
OPT_OUT = re.compile(r"(?<![\w-])no-changelog(?![\w-])", re.I)
COMMENT = re.compile(r"<!--.*?(?:-->|$)", re.S)


def title_problem(title):
    if CONVENTIONAL.match(title or ""):
        return None
    return ("title: %r is not a Conventional Commit. Write type(scope): what changed, for example "
            "fix(web): keep the draft (CONTRIBUTING.md)." % (title or ""))


def subject_problem(pr, commits):
    """The squash of a one-commit PR takes the commit's subject, whatever the PR title says."""
    if pr.get("commits") != 1:
        return None
    subject = next((m.split("\n", 1)[0] for sha, _, m in commits if sha == pr["head"]["sha"]), "")
    if CONVENTIONAL.match(subject):
        return None
    return ("title: the PR's only commit is %r, and the squash merge would use that as its title. Put the change on "
            "a new branch with a Conventional Commit subject, or add a second commit." % subject)


def trailer_problems(body, commits):
    """What is wrong with the description and the commits, (sha, committer name, message) each."""
    out = []
    if SESSION.search(body or "") or CO_AUTHOR.search(body or ""):
        out.append("trailers: the description has a session link or a co-author trailer. Remove it.")
    for sha, committer, message in commits:
        if SESSION.search(message) or (committer != GITHUB and CO_AUTHOR.search(message)):
            out.append("trailers: commit %s has a session link or a co-author trailer, and the squash merge would "
                       "copy it to main. Put the change on a new branch with a clean commit." % sha[:8])
    return out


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


def annotation(message, title="Changelog"):
    """message as one ::error line: % and line breaks escaped as GitHub's workflow commands
    want, so a title can never start a command of its own."""
    text = re.sub(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]", "", message)
    return "::error title=%s::" % title + text.replace("%", "%25").replace("\r", "%0D").replace("\n", "%0A")


def changed_files(base, head):
    out = subprocess.run(["git", "diff", "--name-only", "--diff-filter=AMR", base, head],
                         capture_output=True, text=True, check=True).stdout
    return out.split()


def pr_commits(base, head):
    """(sha, committer name, message) of the commits in head that the base lacks."""
    out = subprocess.run(["git", "log", "--format=%H%x1f%cn%x1f%B%x1e", "%s..%s" % (base, head)],
                         capture_output=True, text=True, check=True).stdout
    return [tuple(c.strip().split("\x1f", 2)) for c in out.split("\x1e") if c.strip()]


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
    commits = pr_commits(args.base, args.head)
    problems = [p for p in [title_problem(title), subject_problem(pr, commits)] + trailer_problems(body, commits) if p]
    for p in problems:
        print(annotation(p, "Pull request"))
    sys.exit(0 if ok and not problems else 1)


if __name__ == "__main__":
    main()
