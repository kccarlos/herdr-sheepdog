# Releasing sheepdog

A map of what happens when a release is cut, and where each step is
written down. This page holds no commands of its own: each step has one
home, linked below.

## One version number, two tags

The daemon, the Mac app and the iPhone and iPad app carry one version number,
since 0.2.26 (before it the daemon was at 0.1.42 and the app at 0.2.25). A
release is two tags with that number **on the same commit**, because two
pipelines listen to them:

| Tag | What it releases | Built by |
|---|---|---|
| `v*` (for example `v0.2.26`) | the daemon binaries, the signed `Sheepdog.app` for the Mac, the Homebrew formula and cask, and the website | `.github/workflows/release.yml`, then `.github/workflows/site.yml` |
| `ios-v*` (for example `ios-v0.2.26`) | the iPhone and iPad app, uploaded to TestFlight | Xcode Cloud |

**When only one side changed, release both anyway**, with the next number. The
TestFlight text then says that there is nothing new to try, or the GitHub Release
lists only commits.

Push the two tags together, so neither release goes out alone:

```sh
git tag v0.2.26 <commit> && git tag ios-v0.2.26 <commit>
git push --atomic origin v0.2.26 ios-v0.2.26
```

`release.yml` stops before it builds anything when `ios-v<number>` is not on
the same commit or `MARKETING_VERSION` in `ios/project.yml` is another number;
Xcode Cloud makes the same two checks from the `ios-v*` side. When one tag was
pushed first, push the other on the same commit and run the stopped job again.

## Before the tag: the release prep PR

`CHANGELOG.md` must be current at the tag, or the release stops before
anything is built: `release.yml`'s `changelog` job for `v*` and
`ios/ci_scripts/ci_post_clone.sh` for `ios-v*` (through
`scripts/changelog/release-gate.sh`) run `changes.py check-changelog --tag
<tag>`. On Xcode Cloud a check that cannot run (no python3, or no history
and tags) only warns, and the changelog check on every PR is the backstop.
So the last PR merged before the
tags sets `MARKETING_VERSION` in `ios/project.yml` to the new number (the
daemon and the Mac app take theirs from the `v*` tag) and writes the changelog
as it will be once both tags exist:

```sh
git fetch --tags
make changelog TAG="v0.2.26 ios-v0.2.26"
```

Then merge the PR and tag its merge commit. A prep for a new version
replaces an untagged one. The entries take today's date;
`TAG_DATE=YYYY-MM-DD` sets another. A date up to 7 days from the tag's own is
accepted, and the next prep writes the tag's own.

A change merged after the prep is shipped by the tag but missing from
CHANGELOG.md. The PR check lets it through (it leaves releases with no tag
yet out, like Unreleased), so other PRs are not blocked while a prep waits;
the gate stops the tag. Before you tag, run the same `make changelog` again
in a PR if anything was merged after the prep. If the gate fails, the error
says what differs: delete both tags (`git push --delete origin <tag> <tag>`), run
the prep again in a PR, merge it and tag the new merge commit with both.

Before the tags, run the `mac` job of `ios/scripts/grok-test.sh` on the commit you tag: it also builds the iOS app for release, which no other test does ([testing.md](testing.md)). App 0.2.27 never reached TestFlight because a line that only compiles in Debug had passed every test.

Before a `v*` tag, connect once for real with every voice provider, on the commit you tag: `op run --env-file=<file with the op:// references of GEMINI_API_KEY and OPENAI_API_KEY> -- bin/sheepdog voice-test --check` must print `ok` for both.

## What the `v*` tag does

1. **Build.** The `build` job builds the darwin and linux tarballs with
   `scripts/release-build.sh` and writes the release notes (the tag's
   `changes/` files as "What's new", then the Conventional Commits since the
   previous tag from `scripts/changelog.sh`). The `newcomer` job installs that
   linux/amd64 package into an empty `HOME` and answers the demo's question
   without any key (`scripts/newcomer.sh`). Only then does the `release` job
   create the GitHub Release; a failure or timeout holds back steps 2 to 5.
   When `newcomer` fails for a fault of the runner, use "Re-run failed jobs",
   which checks the files already built. For a real bug a rerun cannot help:
   fix it and release with new tags. The iOS build of the old tags may
   already be out.
2. **Sign.** The `sign-macos` job waits for a maintainer to approve the
   `release` environment, then signs and notarizes the darwin binary and
   `Sheepdog.app`. How, the one-time setup, re-signing an existing release
   and the local fallback: [signing.md](signing.md).
3. **Publish to Homebrew.** The `homebrew` job updates the tap's formula
   and cask once signing succeeded ([signing.md](signing.md#the-cask)).
4. **Update the website.** `site.yml` follows a successful Release run on a
   `v*` tag and deploys the site for that tag ([site.md](site.md)). When signing or Homebrew
   stops that run, deploy by hand: `gh workflow run site.yml -f tag=v0.2.26`.
5. **Installed copies update themselves.** The daemon's update check,
   `sheepdog update` and the restart after an upgrade are in
   [../reference/update.md](../reference/update.md).

`CHANGELOG.md` at the root is the user-facing history, made from the
`changes/` files ([changes/README.md](../../changes/README.md)) and written
by the prep PR above; the changelog check on every PR fails when it is not
what `make changelog` writes for the tags that exist. The short "What's new" in the root README is
written by hand: update it when a major change ships.

## What the `ios-v*` tag does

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
