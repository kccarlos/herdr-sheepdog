# changes/: what's new, one file per change

Every change that someone using Sheepdog would notice gets one small file here, in the
same pull request as the code. The first three of these come from the files with no
other step; the last is a command you run and paste:

- the website's changelog at /changelog/ and its Atom feed, /changelog.xml;
- [CHANGELOG.md](../CHANGELOG.md) (`make changelog` rewrites it; don't edit it by hand;
  the release prep PR runs it with the two new tags, see below);
- the "What's new" part of each daemon release on GitHub, above the commit list;
- the "What to Test" text of an app build on TestFlight: Xcode Cloud doesn't fill it in
  yet, so run `changes.py testflight ios-vX.Y.Z` (below) and paste the output into App
  Store Connect.

## The file

`changes/<name>.md`, where the name is a few lower-case words joined by `-`
(`show-screen.md`, `folder-picker.md`):

```markdown
---
kind: new
weight: major
product: app
docs: show-screen
---
See and control your Mac from your iPhone or iPad. Show screen opens your Mac's own Screen Sharing, with touch or trackpad control and copy and paste between the two.
```

| Field | Values | Meaning |
| --- | --- | --- |
| `kind` | `new`, `better`, `fixed`, `breaking` | A new thing you can do, an improvement, a fix, or an upgrade note (something people must do when they update; shown first) |
| `weight` | `major`, `minor` | Major is a headline; minor is listed after the major ones |
| `product` | `computer`, `app`, `both` | Where it ships: the `sheepdog` release (daemon, web page, herdr-app panel, Sheepdog.app), the iPhone and iPad app, or both, which needs both updated |
| `docs` | a page, or `page#anchor` | Optional. The user doc that explains it, by its name in docs/ (`show-screen`, `factory#what-you-need`) |
| `credit` | a name | Optional. Who reported it, as they want to be named (ask them): the text then ends with "Thanks to …" everywhere. Plain letters: no `@`, link, slash, colon or dot between letters |

The text is one or two sentences for a person, not a developer. **The first sentence is the
headline**, so it stands on its own: "Linux on ARM." or "You now hear when an agent stopped on
an API error." The rest says what you can do now. Plain text: `code` and **bold** are fine; no
links, HTML, file paths, API routes or plan ids.

## Versions and dates come from git

Leave them out. The first `v*` tag and the first `ios-v*` tag that contain a commit that added
the file say which release ships it, and the tag's date is the entry's date. Until a tag
contains it, the change is unreleased: CHANGELOG.md lists it under Unreleased, and the website
and the release notes leave it out. So a change file needs nothing at release time, and a squash
merge loses nothing. Only CHANGELOG.md is written before the tag, by the release prep PR:
`make changelog TAG="v0.2.26 ios-v0.2.26"` writes it as it will be once those tags exist
([release.md](../dev/guides/release.md#before-the-tag-the-release-prep-pr)).

The files written after the fact for October to December 2026 name their release instead,
because they were added after the tags: `version: v0.1.38` (daemon), `app_version: 0.2.16`
(app) and `date: 2026-12-14`. Use these only for a change that has already shipped.

## Checks

- `python3 -I scripts/changelog/changes.py check` reads every file here and names each problem.
- A pull request whose title is `feat(scope): …` or `fix(scope): …` with a product scope (ios,
  web, panel, mac, factory, setup, voice and the others in `scripts/changelog/pr_check.py`)
  fails the changelog check unless it adds or edits a file here, or its description says
  `no-changelog` (a fix nobody would notice, an internal refactor under a product scope).
- `changes.py check-changelog` fails when CHANGELOG.md is not what `make changelog` writes for the
  tags that exist (every PR); with `--tag` it is the release gate.
- The unit tests: `python3 -m unittest discover -s scripts/changelog`.

## By hand

```sh
python3 -I scripts/changelog/changes.py changelog --out CHANGELOG.md   # make changelog
python3 -I scripts/changelog/changes.py changelog --as-tag v0.2.26 --as-tag ios-v0.2.26 --out CHANGELOG.md  # make changelog TAG="v0.2.26 ios-v0.2.26"
python3 -I scripts/changelog/changes.py release-notes v0.1.38          # What's new for a release
python3 -I scripts/changelog/changes.py testflight ios-v0.2.20         # What to Test for an app build
```
