# Releasing sheepdog

A map of what happens when a release is cut, and where each step is
written down. This page holds no commands of its own: each step has one
home, linked below.

## Two kinds of tag

| Tag | What it releases | Built by |
|---|---|---|
| `v*` (for example `v0.1.38`) | the daemon binaries, the signed `Sheepdog.app` for the Mac, the Homebrew formula and cask, and the website | `.github/workflows/release.yml`, then `.github/workflows/site.yml` |
| `ios-v*` | the iPhone and iPad app, uploaded to TestFlight | Xcode Cloud |

## A daemon release (`v*`)

1. **Build.** The `release` job builds the darwin and linux tarballs with
   `scripts/release-build.sh`, writes the release notes (the tag's
   `changes/` files as "What's new", then the Conventional Commits since the
   previous tag from `scripts/changelog.sh`) and creates the GitHub Release.
2. **Sign.** The `sign-macos` job waits for a maintainer to approve the
   `release` environment, then signs and notarizes the darwin binary and
   `Sheepdog.app`. How, the one-time setup, re-signing an existing release
   and the local fallback: [signing.md](signing.md).
3. **Publish to Homebrew.** The `homebrew` job updates the tap's formula
   and cask once signing succeeded ([signing.md](signing.md#the-cask)).
4. **Update the website.** `site.yml` follows a successful Release run on a
   `v*` tag and deploys the site for that tag ([site.md](site.md)).
5. **Installed copies update themselves.** The daemon's update check,
   `sheepdog update` and the restart after an upgrade are in
   [../reference/update.md](../reference/update.md).

`CHANGELOG.md` at the root is the user-facing history, made from the
`changes/` files ([changes/README.md](../../changes/README.md)). After a
release, run `make changelog` and commit the result, so the new entries move
from Unreleased to their month. The short "What's new" in the root README is
written by hand: update it when a major change ships.

## An app release (`ios-v*`)

1. The tests run on GitHub Actions, not on Xcode Cloud ([ci.md](ci.md),
   [testing.md](testing.md#the-app-ios)).
2. An `ios-v*` tag makes Xcode Cloud archive the app and upload it to
   TestFlight ([xcode-cloud.md](xcode-cloud.md)).
3. The TestFlight test information is drafted in
   [testflight-metadata.md](testflight-metadata.md). Its "What to Test" text
   for the build comes from `python3 -I scripts/changelog/changes.py testflight
   ios-vX.Y.Z` ([changes/README.md](../../changes/README.md)); paste it into
   App Store Connect, since Xcode Cloud doesn't fill it in.
4. Before an App Store submission, read the review audit,
   [app-store-review.md](app-store-review.md), and the review notes that are
   pasted into App Store Connect, [ios/docs/app-review-notes.md](../../ios/docs/app-review-notes.md).
