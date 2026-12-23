# Contributing

Thanks for helping. Bug reports, setup problems and ideas are as useful as code.

Everyone here follows the [code of conduct](CODE_OF_CONDUCT.md).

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

Start with the map: [architecture.md](dev/reference/architecture.md) for the daemon, the web pages and the panel, [app-architecture.md](dev/reference/app-architecture.md) for the app. Each says where things are and the smallest test to run. [dev/README.md](dev/README.md) lists every developer page; [docs/](docs/README.md) is for users only.

Never commit a key, a token, a `.env` file or a log that has not been through `sheepdog doctor --report`. Tests must not touch your real `~/.config/sheepdog`; `cmd/sheepdog`'s tests already point `HOME` at a temp directory. They clean up after themselves: use `t.TempDir()`, and `os.MkdirTemp` with your own cleanup only where a unix socket needs a short path or a directory outlives one test.

## Changes

- **One change per PR**, against `main`, with a test that fails without it ([test rules](dev/guides/testing.md#test-rules)). Use the template and describe what a user sees. PRs are merged by squash once CI is green; whoever merges writes the squash message by hand, because GitHub adds co-author lines to the one it offers.
- **Check the other platforms** ([the list](dev/guides/platform-check.md)): most missed bugs were a change made for one client only.
- **Conventional Commits** for the PR title and your commits: `feat(scope): …`, `fix(scope): …`, `docs: …`, `test:`, `refactor:`, `ci:`, `build:`, `perf:`, `chore:`. No session links and no co-author trailers. CI checks the title, the trailers, and the subject of a PR's only commit, which becomes the title on `main`.
- **A `changes/` file** for what a user would notice: one or two sentences ([changes/README.md](changes/README.md)), or `no-changelog` in the description.
- **Docs travel with the code:** the page in [docs/](docs/README.md) for a user, in [dev/reference/](dev/README.md#reference) for how it works, a numbered record in [dev/design/](dev/README.md#design-records) for a decision.
- **Prompt and harness changes** need the eval evidence described in [dev/eval/README.md](dev/eval/README.md); several ideas that looked good lost there.
- **What CI runs** and what its test gates want is in [ci.md](dev/guides/ci.md).

## The iPhone app (ios/)

The SwiftUI app lives in [ios/](ios/README.md). For an app problem, include the app version (Settings > About) and the iOS version in the issue, plus `sheepdog doctor --report` for a connection problem.

You need a Mac with Xcode 27 and [XcodeGen](https://github.com/yonaskolb/XcodeGen) 2.46 or newer:

```sh
cd ios
xcodegen generate
xcodebuild -scheme Sheepdog -destination 'platform=iOS Simulator,name=iPhone 17 Pro' -skipPackagePluginValidation test
```

To build onto a device under your own Apple team, see [ios/README.md](ios/README.md#build-it-yourself). The UI tests that need a daemon skip themselves without one ([how to start it](dev/guides/testing.md#the-app-ios)).

- Logic goes in `ios/Sources/SheepdogKit` with a unit test. A flow the user sees gets an XCUITest, without a daemon when it can (`ios/Tests/SheepdogUITests/StubDaemon.swift`).
- **Design the unhappy paths.** A new screen needs its empty state and its error states with a plain fix, and it must work in dark mode, at the largest Dynamic Type size and on a small iPhone.
- **Open the PR as a draft** (`gh pr create --draft`) and mark it ready after its reviews: a draft runs only the smoke tests, and the full suite needs nine of GitHub's scarce Macs ([tiers](dev/guides/ci.md#the-apps-tiers)).
- A release is two tags with one version number: `ios-v*` for the iPhone and iPad app, `v*` for the daemon and the Mac app ([release.md](dev/guides/release.md)).

## License

By contributing you agree that your work is released under the [MIT License](LICENSE).
