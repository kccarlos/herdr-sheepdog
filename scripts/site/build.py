#!/usr/bin/env python3
"""Builds the sheepdog website from site/ into _site/ (standard library only).

  python3 -I scripts/site/build.py [--out _site] [--tag vX.Y.Z] [--preview]

The site follows releases: --tag (default: the newest v* tag) names the release whose
prompt and docs the site shows. A deploy refuses a tag older than DEPLOY_FLOOR;
--preview skips that floor, adds noindex and writes a PREVIEW file, so the output
is never deployed. Strings live in site/lang/<lang>/*.json and may use {{tag}}."""
import argparse
import glob
import json
import os
import re
import shutil
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SITE = os.path.join(ROOT, "site")
REPO = "kccarlos/herdr-sheepdog"
BASE_URL = "https://kccarlos.github.io/herdr-sheepdog/"
# The oldest release a deploy may show. The design asked for v0.1.37; KC chose on
# 2026-12-13 to deploy now from v0.1.36, which has agent-guide, keys set,
# doctor --json and setup --non-interactive. The next release redeploys the site.
DEPLOY_FLOOR = "v0.1.36"
LANGS = ["en"]  # en is served at the root; zh-Hans comes later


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


def resolve(strings, context):
    return {k: sub(v, context, "string " + k) for k, v in strings.items()}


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


def page(lang, name, root, context, preview):
    values = dict(context, lang=lang, root=root)
    values.update(resolve(strings(lang), values))
    values["robots"] = '<meta name="robots" content="noindex">' if preview else ""
    values["body"] = sub(read(os.path.join(SITE, "templates", name + ".html")), values, name)
    return sub(read(os.path.join(SITE, "templates", "layout.html")), values, "layout")


def build(out, tag, preview):
    check_floor(tag, preview)
    context = {"tag": tag, "repo_url": "https://github.com/" + REPO,
               "tree_url": "https://github.com/%s/blob/%s/" % (REPO, tag)}
    if os.path.isdir(out):
        shutil.rmtree(out)
    shutil.copytree(os.path.join(SITE, "static"), os.path.join(out, "static"))
    for lang in LANGS:
        write(os.path.join(out, "index.html"), page(lang, "home", "./", context, preview))
    if preview:
        write(os.path.join(out, "PREVIEW"), "Built with --preview from %s: do not deploy.\n" % tag)


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=os.path.join(ROOT, "_site"))
    ap.add_argument("--tag", help="release tag to build (default: the newest v* tag)")
    ap.add_argument("--preview", action="store_true", help="skip the deploy floor; never deploy")
    args = ap.parse_args()
    try:
        tag = args.tag or latest_tag()
        build(args.out, tag, args.preview)
    except BuildError as e:
        sys.exit("site build failed: %s" % e)
    print("built %s from %s%s" % (args.out, tag, " (preview)" if args.preview else ""))


if __name__ == "__main__":
    main()
