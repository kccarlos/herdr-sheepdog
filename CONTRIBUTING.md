# Contributing

Thanks for helping. Bug reports, setup problems and ideas are as useful as code.

## Report a problem

Open an [issue](https://github.com/kccarlos/herdr-sheepdog/issues/new/choose) and pick a template. For a bug or a setup problem, attach the output of

```sh
sheepdog doctor --report
```

It redacts keys and tokens and shows your home directory as `~`; read it before you post it. For a security issue, do not open an issue: see [SECURITY.md](SECURITY.md).

## Set up a development checkout

You need Go (the version in `go.mod`), [golangci-lint](https://golangci-lint.run/) v2, and Node (only for the browser tests).

```sh
git clone https://github.com/kccarlos/herdr-sheepdog.git && cd herdr-sheepdog
make build        # bin/sheepdog
make run-dev      # a daemon with no voice, no herdr and no key; poke at /debug
make test         # go test -race ./... (includes the docs checks)
make test-web     # browser-side and herdr-app panel tests (needs node; the panel is in mods/sheepdog/)
make sync-layout  # write the gallery copies of the panel (sheepdog-layout/, gallery/factory/)
make vet lint
make eval         # offline eval sets, no network, no keys
```

Architecture first: [dev/reference/architecture.md](dev/reference/architecture.md). The developer guide is [dev/guides/development.md](dev/guides/development.md), running the tests is [dev/guides/testing.md](dev/guides/testing.md), and the vocabulary is [dev/reference/glossary.md](dev/reference/glossary.md).

Where the docs live: [docs/](docs/README.md) is for users only (installing, setting up and using sheepdog). [dev/](dev/README.md) is how the code works: reference pages, guides, numbered design records, eval reports and an archive of finished plans. [dev/README.md](dev/README.md) lists every page with its reader and status.

The herdr.dev listings are the repository root (the voice panel), `sheepdog-layout/`
and `gallery/factory/` (the Software factory mod). The last two hold mod folders
generated from `mods/sheepdog/` (spec in `gallery.go`); `make test` checks every
file, and its failure names `make sync-layout` as the fix.

Never commit a key, a token, a `.env` file or a log that has not been through `sheepdog doctor --report`. Tests must not touch your real `~/.config/sheepdog`; `cmd/sheepdog`'s tests already point `HOME` at a temp directory.

Tests clean up after themselves: use `t.TempDir()` (or `b.TempDir()`), which Go removes when the test ends. Use `os.MkdirTemp` only where a test needs a path short enough for a unix socket or a directory that outlives one test, and then remove it yourself: `t.Cleanup(func() { os.RemoveAll(dir) })` in a test, or `code := m.Run(); os.RemoveAll(dir); os.Exit(code)` in `TestMain`.

## Changes

- **Every change: check the platforms** (iPhone and iPad app, web, herdr mod and layout, Mac app, docs) listed in [dev/guides/platform-check.md](dev/guides/platform-check.md) before you say it is done.
- **One change per PR**, with a test that fails without it. Prompt and harness changes also need the eval evidence described in [dev/eval/README.md](dev/eval/README.md); several ideas that looked good lost there.
- **Tests are gated.** A sleep added to a test fails CI, a changed app test that passes only on a retry fails the PR (any other one warns, for now), and each test you add or change runs several more times and must stay within its time budget unless it says why ([test gates](dev/guides/ci.md#test-gates)). What makes a good test, and why: [test rules](dev/guides/testing.md#test-rules).
- **Docs travel with the code.** A user-visible change updates the matching page in [docs/](docs/README.md), and a change to how the code works updates its page in [dev/reference/](dev/README.md#reference); a new design decision gets the next numbered record in [dev/design/](dev/README.md#design-records); a new config key needs its entry in [docs/config.md](docs/config.md) (`go test` fails otherwise). Every relative link and every `sheepdog …` command in the user docs is checked by `go test ./internal/docscheck`.
- **Conventional Commits** for every commit and PR title: `feat(scope): …`, `fix(scope): …`, `docs: …`, `test:`, `refactor:`, `ci:`, `build:`, `perf:`, `chore:`. The commit list of each GitHub Release is generated from them.
- **A `changes/` file for every user-visible change.** A `feat` or `fix` PR with a product scope (ios, web, panel, mac, factory, setup and so on) adds `changes/<name>.md`: one or two sentences for people who use Sheepdog ([changes/README.md](changes/README.md)). They become the website's changelog, CHANGELOG.md, the release notes and the text for the TestFlight notes (pasted by hand). A PR with nothing a user would notice says `no-changelog` in its description.
- **Pull requests** target `main`, use the template, and merge by squash once CI is green. Describe what a user sees, with the exact output when it changed.
- **CI** runs vet, race tests, lint, web tests, the offline eval and cross-builds on Linux only ([dev/guides/ci.md](dev/guides/ci.md)). A PR that changes only `ios/` skips those steps; the iPhone app's tests run in `ios.yml` on a GitHub-hosted Mac (see below).

## The iPhone app (ios/)

The SwiftUI app lives in [ios/](ios/README.md). For an app problem, include the app version (Settings > About) and the iOS version in the issue, plus `sheepdog doctor --report` for a connection problem.

You need a Mac with Xcode 27 and [XcodeGen](https://github.com/yonaskolb/XcodeGen) 2.46 or newer:

```sh
cd ios
xcodegen generate
xcodebuild -scheme Sheepdog -destination 'platform=iOS Simulator,name=iPhone 17 Pro' -skipPackagePluginValidation test
```

To build onto a device under your own Apple team, see [ios/README.md](ios/README.md#build-it-yourself). The UI tests that need a daemon skip themselves without one; to run them, start the fixture daemons with `ios/scripts/fixture-daemons.sh` as described in [dev/guides/testing.md](dev/guides/testing.md#the-app-ios). Read [dev/reference/app-architecture.md](dev/reference/app-architecture.md) before you change the app.

- Logic goes in `ios/Sources/SheepdogKit` with a unit test. A flow the user sees gets an XCUITest, and it should run without a daemon when it can (see `ios/Tests/SheepdogUITests/StubDaemon.swift`).
- **Design the unhappy paths.** A new screen needs its empty state and its error states with a plain fix, and it must work in dark mode, at the largest Dynamic Type size and on a small iPhone.
- **iOS CI.** A PR that changes `ios/` runs the app's whole test suite on GitHub-hosted Macs (`.github/workflows/ios.yml`, no secrets), built once and split into a smoke job and seven shards; a draft PR runs smoke only, so open a PR with `gh pr create --draft` and mark it ready (`gh pr ready`) after its reviews and the local check, which runs the full suite once (the `ios-full` label runs it on a draft); a PR that changes only the daemon's API, or only the app's unit tests, runs smoke; the UI tests run against fixture daemons built from the same checkout ([tiers](dev/guides/ci.md)). A new UI test class must be added to `ios/scripts/ci-shards.txt`, or the `plan` job fails. Require the `ios-summary` check, not the per-job ones. The only other macOS job is `release.yml`'s signing job, in the approval-gated `release` environment ([dev/guides/signing.md](dev/guides/signing.md)); do not add macOS jobs anywhere else, the `policy` check fails if one does. Xcode Cloud runs no tests: it only archives TestFlight builds on `ios-v*` tags ([dev/guides/xcode-cloud.md](dev/guides/xcode-cloud.md)).
- App releases are `ios-v*` tags (`ios-v` + `MARKETING_VERSION`); plain `v*` tags are daemon releases: the tag builds the release, and after the maintainer approves the `release` environment, Actions signs and notarizes the macOS binary and publishes the Homebrew formula ([dev/guides/release.md](dev/guides/release.md), [dev/guides/signing.md](dev/guides/signing.md)).

## License

By contributing you agree that your work is released under the [MIT License](LICENSE).
