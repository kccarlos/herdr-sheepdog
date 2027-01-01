# The website

The website at <https://sheepdog.top/> is built from
`site/` by `scripts/site/build.py`, with the Python standard library only.
The user docs in `docs/` are its docs pages; nothing in `dev/` is published
there.

## What a build reads

- `site/templates/` (the page layouts; `notfound.html` becomes `/404.html`,
  which GitHub Pages shows for any unknown address), `site/favicon.ico` (copied to the root), `site/static/` (CSS,
  fonts, images) and `site/lang/<lang>/*.json` (every string; `en` is served at the root).
- The pages: the front page (`home.html`), one page per machine at
  `/start/<machine>/` (all from `start.html`; `MACHINES` in `build.py`
  names them), `/factory/`, `/support/`, the docs and the changelog: `/changelog/` shows the newest
  months and each older one has a page, `/changelog/<month>/`; an old
  `/changelog/#…` link is sent there by `anchors.json`.
  `strip.html` is the Lost strip under every page but the front page and
  `/support/`, which show the four doors themselves.
- The front page says why first and ends in the doors. Its motion (the phone
  clip, the agent list, the picture with Sheepdog plugged in, the diagrams, the
  task graph) is started by `app.js`, never in the HTML: without the script, or for people who ask for less
  motion, the page shows how each one ends. The plugged-in picture is CSS only
  (`pm-` in `site.css`); its words are the `pm_` strings, and they name only AI
  personal assistants tested with a release.
- The dog that rounds up the agents on the front page is `herd.js` and
  `dog.wasm`, which `app.js` fetches after the page is done, and never for
  people who ask for less motion or to save data. It stands in front of the
  first screen and moves none of it, and it stops drawing once it sleeps. If
  it cannot run, nothing of it shows. One Pause button (`.pz`, run by
  `app.js`) holds the phone clip and the dog; it stays as long as the dog
  does, also on narrow screens, which have no clip. `herd.test.mjs` tests
  both files together, with `test_herd.py`. The sheep
  are agents: the face is a terminal in the colour of the agent's state (at
  work, waiting for you, done), and no product's icon. `site/dog/` is the
  source of `dog.wasm` and says how to build it; the site build does not
  need Rust.
- "Brainstorm with", "Build with" and "Bring a key for" come from `WORKS` in `build.py`,
  per name a flag and an icon. Set the flag to `True` after testing: its "soon"
  goes. Set the icon to `""` and the name stands alone, also in the plugged-in
  picture and in How it works. A product shows its own icon, never its
  company's. A `-mono` file is black and turns white in the dark; a
  `_Black` file has a `_White` twin for that and is never recoloured.
- The icons are other companies' marks, and some owners ask for approval first.
  `static/img/marks/README.txt` has the source, the licence and each owner's rule.
- In a template, `{{#linux server}}…{{/}}` stays only on the pages it names.
  A string `s_h1.server` replaces `s_h1` on that page only. A string whose
  key starts with `cmd_` is a command box. Commands live only in the
  strings, where `TestDocCommandsExist` checks them against `--help`.
- The web app is in `talk-web.webp` (also on the front page and `/support/`), in
  `wa-now.webp`, `wa-factory.webp` and `wa-settings.webp` (Linux and server
  pages) and in one string (`s3_say`); a waiting question with no voice is in
  `ask-web.webp` (step 2 of the start pages); the setup page is in `key-web.webp`
  and `s3_setup`. Replace them when those pages change: shots of a private daemon with
  `--herdr=mock`, made-up names only.
- The start pages describe the newest release. When setup, a prompt or a
  default answer changes, follow each page on a clean home and correct it.
- The docs come from a release tag, not from the working tree:
  `docs/README.md` at that tag lists the pages and their order, and each
  `docs/<name>.md` becomes a page. The docs menu is built from that file too:
  its `##` headings are the groups, the longest group is folded, and a page's
  short name is its file name. `/docs/` is not a render of the README: it is
  cards made from the same headings and tables (the second cell is the card's
  sentence). Links to `site.css` and `app.js` carry a hash of the file, so a
  browser never shows a new page with an old cached file. A `docs/` page in no group's table fails the build. A link from a doc to anything outside
  `docs/` (such as a page in `dev/`) becomes a GitHub link at that tag, so
  it is not checked by the build: link only to paths that exist at the tag.
- `--tag` names the release (default: the newest `v*` tag). A deploy refuses
  a tag older than `DEPLOY_FLOOR` in `build.py`.

## Build and check it locally

```sh
python3 -m unittest discover -s scripts/site
python3 -I scripts/site/build.py --out /tmp/site --tag v0.2.26 --preview --docs-ref HEAD --offline
```

`--preview` skips the deploy floor, adds `noindex` and writes a `PREVIEW`
file so the output is never deployed. `--docs-ref HEAD` takes the docs from
your commit instead of the tag. `--offline` skips the check that the guide
URL answers. The build fails on a broken link or anchor, a missing `alt`,
`lang` or title, a page of 100 KB or more (200 KB for a changelog page), and a prompt or install line
pinned to another tag than the docs.

## When it deploys

`.github/workflows/site.yml`:

- on a pull request that touches `site/`, `scripts/site/` or the workflow:
  unit tests and a `--preview` build of the PR's own docs, never deployed;
- after the Release workflow succeeds on a `v*` tag, or on a manual dispatch
  (which may name a tag): a real build, deployed to GitHub Pages;
- not on an `ios-v*` tag push: it comes with the `v*` tag of the same number,
  whose downloads do not exist until its Release run is done;
- on a release published by hand: that run is on the
  tag, and the `github-pages` environment deploys only from `main`, so it only
  dispatches the workflow on `main` (`actions: write`, no repository setting).
  The deploy is in that second run.

The address is the custom domain in Settings, Pages (a workflow deploy ignores a
`CNAME` file) and `SITE` in `scripts/changelog/changes.py`. Its DNS is at
Cloudflare: GitHub's A and AAAA records on `sheepdog.top` and a CNAME from
`www` to `kccarlos.github.io`, all **DNS only**, because GitHub must see its own
addresses to renew the certificate. **Enforce HTTPS** is on in Settings, Pages.
Never add a wildcard record. GitHub
redirects the old `kccarlos.github.io/herdr-sheepdog/` links, so they stay valid.

A push to `main` never deploys. The site code comes from `main`; the prompt
and docs come from the tag. The release steps around it are in
[release.md](release.md).
