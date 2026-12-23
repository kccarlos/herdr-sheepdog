# Releasing sheepdog

A map of what happens when a release is cut, and where each step is
written down. This page holds no commands of its own: each step has one
home, linked below.

## Two kinds of tag

| Tag | What it releases | Built by |
|---|---|---|
| `v*` (for example `v0.1.38`) | the daemon binaries, the signed `Sheepdog.app` for the Mac, the Homebrew formula and cask, and the website | `.github/workflows/release.yml`, then `.github/workflows/site.yml` |
| `ios-v*` | the iPhone and iPad app, uploaded to TestFlight | Xcode Cloud |

## Before the tag: the release prep PR

`CHANGELOG.md` must be current at the tag, or the release stops before
anything is built: `release.yml`'s `changelog` job for `v*` and
`ios/ci_scripts/ci_post_clone.sh` for `ios-v*` (through
`scripts/changelog/release-gate.sh`) run `changes.py check-changelog --tag
<tag>`. On Xcode Cloud a check that cannot run (no python3, or no history
and tags) only warns, and the changelog check on every PR is the backstop.
So the last PR merged before the
tag writes it as it will be once the tag exists:

```sh
git fetch --tags
make changelog TAG=v0.1.40       # a daemon release: a small PR of its own
make changelog TAG=ios-v0.2.23   # an app release: in the version bump PR
```

Then merge the PR and tag its merge commit. A prep of the other kind that
is merged and not tagged yet stays as it is; a prep for a new version
replaces an untagged one of its kind. The entries take today's date;
`TAG_DATE=YYYY-MM-DD` sets another. A date up to 7 days from the tag's own is
accepted, and the next prep writes the tag's own.

A change merged after the prep is shipped by the tag but missing from
CHANGELOG.md. The PR check lets it through (it leaves releases with no tag
yet out, like Unreleased), so other PRs are not blocked while a prep waits;
the gate stops the tag. Before you tag, run `make changelog TAG=<tag>` again
in a PR if anything was merged after the prep. If the gate fails, the error
says what differs: delete the tag (`git push --delete origin <tag>`), run
the prep again in a PR, merge it and tag the new merge commit.

Before a `v*` tag, connect once for real with every voice provider, on the commit you tag: `op run --env-file=<file with the op:// references of GEMINI_API_KEY and OPENAI_API_KEY> -- bin/sheepdog voice-test --check` must print `ok` for both.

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
`changes/` files ([changes/README.md](../../changes/README.md)) and written
by the prep PR above; the changelog check on every PR fails when it is not
what `make changelog` writes for the tags that exist. The short "What's new" in the root README is
written by hand: update it when a major change ships.

## An app release (`ios-v*`)

1. The version bump PR also runs `make changelog TAG=ios-vX.Y.Z` (above).
2. The tests run on GitHub Actions, not on Xcode Cloud ([ci.md](ci.md),
   [testing.md](testing.md#the-app-ios)).
3. An `ios-v*` tag makes Xcode Cloud archive the app and upload it to
   TestFlight ([xcode-cloud.md](xcode-cloud.md)).
4. The TestFlight test information is drafted in
   [testflight-metadata.md](testflight-metadata.md). Its "What to Test" text
   for the build comes from `python3 -I scripts/changelog/changes.py testflight
   ios-vX.Y.Z` ([changes/README.md](../../changes/README.md)); paste it into
   App Store Connect, since Xcode Cloud doesn't fill it in.
5. Before an App Store submission, read the review audit,
   [app-store-review.md](app-store-review.md), and the review notes that are
   pasted into App Store Connect, [ios/docs/app-review-notes.md](../../ios/docs/app-review-notes.md).
