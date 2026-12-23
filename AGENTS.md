# Instructions for AI agents

You are working on **sheepdog**, a Go daemon that lets a person manage coding agents running in herdr by voice and run unattended factory workflows, plus its iPhone, iPad and Mac app in `ios/`.

Find your row in [architecture.md](dev/reference/architecture.md) (daemon, web, panel) or [app-architecture.md](dev/reference/app-architecture.md) (`ios/`) and read only that. CI checks what a script can check and says how to fix it; the rules here are the rest.

- **Every change:** check the platforms in [platform-check.md](dev/guides/platform-check.md) before you say it is done.
- **Run the tests** before you say a change works, and show the output. The smallest test for your row is in the map; the full set (`make test`, `make test-web`, `make vet lint`) is in [testing.md](dev/guides/testing.md). In `ios/`, run `xcodegen generate` first; the project is not committed. On the maintainer's Mac, use the two fixed simulators named in `.claude/skills/verify-sheepdog/SKILL.md`.
- **Tests: quality, not number.** Say which regression a new test catches and see it fail with the bug put back. A pass only on a retry is a bug: find it, never hide it behind a longer wait, a retry or a skip. Reviewers hold tests to the [same rules](dev/guides/testing.md#test-rules).
- **Words:** use the terms in the [glossary](dev/reference/glossary.md).
- **PRs:** Conventional Commits for commits and PR titles (a PR with one commit lands that commit's subject on main); no session links or co-author trailers. Open them as drafts; `gh pr ready` only after the reviews and the local check, since it starts the full suite on scarce Macs. A change users notice adds a `changes/` file ([how](changes/README.md)); otherwise the description says `no-changelog`.
- **Docs:** `docs/` is for users, [dev/](dev/README.md) for how the code works. Each fact lives in one place. A change in what the app or daemon sends updates [docs/privacy.md](docs/privacy.md).
- **Never commit secrets.** No API keys, tokens, `.env` files, push keys or unredacted logs. Do not print them either. Tests must not read or write the real `~/.config/sheepdog` or `~/.local/share/sheepdog`, and must not touch a running daemon.
- **Releases:** the daemon, the Mac app and the iPhone and iPad app share one version number; a release is `v<number>` and `ios-v<number>` on the same commit. The last PR before them sets `MARKETING_VERSION`, runs `make changelog TAG="v<number> ios-v<number>"` and commits CHANGELOG.md; the build fails otherwise ([dev/guides/release.md](dev/guides/release.md#before-the-tag-the-release-prep-pr)).
- **Prompt and harness changes** need eval evidence: read [dev/eval/README.md](dev/eval/README.md) first, because most obvious ideas were already measured.
- **Safety rails stay in code.** Do not move the approval rule or any other rail into a prompt.
- Do not use real names, phone numbers or private addresses in code, docs or fixtures.

## The iPhone app (ios/)

- **iOS CI is GitHub Actions; TestFlight is Xcode Cloud.** `ios.yml` runs the unit and UI tests on a GitHub-hosted Mac, secret-free, against fixture daemons built in the same job. macOS jobs are allowed only there and in `release.yml`'s signing job (daemon and Mac app) in the `release` environment; the `policy` check enforces it ([dev/guides/ci.md](dev/guides/ci.md), [dev/guides/signing.md](dev/guides/signing.md)). Xcode Cloud only archives and uploads TestFlight builds on `ios-v*` tags and runs no tests ([dev/guides/xcode-cloud.md](dev/guides/xcode-cloud.md)). `ios-v*` tags release the iPhone and iPad app, `v*` tags the daemon and the Mac app, always both with one number.
- **First-time users come first.** Every screen needs its empty and error states with a plain fix, VoiceOver labels, Dynamic Type without truncation and a dark-mode check. Do not promise what a self-hosted daemon cannot do.
