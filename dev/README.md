# Developer docs

How sheepdog's code works, how to change it and how changes are judged.
The user docs (installing, setting up, using) are in
[docs/](../docs/README.md); rules for agents are in
[AGENTS.md](../AGENTS.md), and for people in
[CONTRIBUTING.md](../CONTRIBUTING.md).

| Folder | Holds | Kept up to date? |
|---|---|---|
| [reference/](#reference) | how the code is built and the contracts it keeps | yes: change the page with the code |
| [guides/](#guides) | how to build, test, release and run things | yes |
| [design/](#design-records) | numbered decision records, one per decision | the record is frozen; only its status line changes |
| [eval/](#evaluation) | how changes are measured, and the dated reports | the README is; reports are frozen |
| [archive/](#archive) | finished plans, status logs and history | no: kept for the record |

Every page in `reference/` and `design/` starts with a line under its
title: **kind · status · when it was last checked**. "Not verified since
<date>" means nobody has compared the page with the code since that date;
"Partly stale" says what is known to be out of date.

Readers below: **contributor** (changes the code), **agent** (a coding
agent working in this repository), **maintainer** (cuts releases),
**research** (the owner's own records).

## Reference

| Page | Reader | Kind | Status |
|---|---|---|---|
| [architecture.md](reference/architecture.md) | contributor, agent | code map of the daemon: layers, request flow, packages, contracts, smallest tests | current; package names checked by a test |
| [app-architecture.md](reference/app-architecture.md) | contributor, agent | the iPhone, iPad and Mac app: where things are, and the rules and quirks the code does not show | current |
| [roles.md](reference/roles.md) | contributor, agent | behaviour contract for the voice, the orchestrator and the workers | current |
| [glossary.md](reference/glossary.md) | everyone | the words docs and code use | current |
| [ws-contract.md](reference/ws-contract.md) | contributor, agent | WebSocket and HTTP API contract, checked by a test | current |
| [term-contract.md](reference/term-contract.md) | contributor, agent | `/term` socket contract, checked by a test | current |
| [push.md](reference/push.md) | contributor, maintainer | phone notifications and the push relay | current |
| [update.md](reference/update.md) | contributor, maintainer | the update check, `sheepdog update` and the restart | current |
| [scorecard.md](reference/scorecard.md) | contributor, agent | the six jobs (J1 to J6) and the metrics `internal/scorecard` computes | current |
| [timelines.md](reference/timelines.md) | contributor, agent | timing invariants, code-verified up to 2026-10-03 | dated, partly stale |
| [bench.md](reference/bench.md) | contributor, agent | the voice bench, `sheepdog bench` | current |
| [brand.md](reference/brand.md) | everyone | brand language and the logo rule (kept exactly as written, so it has no status line) | current |
| [factory/](reference/factory/README.md) | contributor, agent | the factory engine: [design](reference/factory/design.md), [prompts](reference/factory/prompts.md), [knowledge base](reference/factory/knowledge-base.md), [transitions](reference/factory/transitions.html) | current |

Vendor notes, each recorded against one version of someone else's API:

| Page | Reader | Kind | Status |
|---|---|---|---|
| [vendors/gemini-live.md](reference/vendors/gemini-live.md) | contributor | Gemini Live API | partly stale |
| [vendors/gpt-live.md](reference/vendors/gpt-live.md) | contributor | GPT-Live API | dated |
| [vendors/anthropic-adapter.md](reference/vendors/anthropic-adapter.md) | contributor | the Anthropic orchestrator adapter | current |
| [vendors/herdr-protocol.md](reference/vendors/herdr-protocol.md) | contributor | herdr's socket protocol | partly stale |
| [vendors/cli-query-tools.md](reference/vendors/cli-query-tools.md) | contributor | the read-only CLI query tools | dated |

## Guides

| Page | Reader | Kind | Status |
|---|---|---|---|
| [development.md](guides/development.md) | contributor, agent | developer commands, daemon flags, protocol goldens, known limits | current |
| [platform-check.md](guides/platform-check.md) | contributor, agent | the platforms to check on every change, and how | current |
| [testing.md](guides/testing.md) | contributor, agent | running the Go, web, panel and app tests | current |
| [ci.md](guides/ci.md) | contributor, maintainer | the CI workflows and their rules | current |
| [release.md](guides/release.md) | maintainer | what a `v*` or `ios-v*` tag does, step by step | current |
| [signing.md](guides/signing.md) | maintainer | signing and notarizing the Mac binary and app | current |
| [xcode-cloud.md](guides/xcode-cloud.md) | maintainer | TestFlight builds on `ios-v*` tags | current |
| [testflight-metadata.md](guides/testflight-metadata.md) | maintainer | TestFlight test information (draft) | draft |
| [app-store-review.md](guides/app-store-review.md) | maintainer | App Store review audit and form drafts (audited 2026-10-25) | partly stale |
| [gateway-opening.md](guides/gateway-opening.md) | maintainer | opening the shared gateway for the AI personal assistants, step by step | opened with v0.2.26 |
| [gateway-emergency.md](guides/gateway-emergency.md) | maintainer | shutting the shared gateway in one minute | not tried yet |
| [site.md](guides/site.md) | contributor, maintainer | building and deploying the website | current |
| [e2e.md](guides/e2e.md) | agent, contributor | the private end-to-end environment | current |
| [e2e/checklists/panel.md](guides/e2e/checklists/panel.md) | agent | panel acceptance checklist | current |
| [readme-media.md](guides/readme-media.md) | maintainer | making the README's screenshots and videos | current |
| [screen-measurement.md](guides/screen-measurement.md) | contributor | measuring screen-sharing smoothness | current |
| [herdr-plugin.md](guides/herdr-plugin.md) | contributor, maintainer | sheepdog as a herdr plugin | current |

## Design records

One decision per record, numbered in the order the decisions were made.
A record is not rewritten when the code moves on; a later record supersedes
it. Status is one of Proposed, Accepted, Implemented, Decided against or
Superseded by NNNN.

| Record | Decision | Status |
|---|---|---|
| [0001](design/0001-voice-and-orchestrator.md) | two models: the voice and the orchestrator | Implemented |
| [0002](design/0002-rails-in-code.md) | the harness informs and prevents runaways; judgment stays with the models | Implemented |
| [0003](design/0003-gemini-live-resume.md) | never resume a resumed Gemini Live session | Implemented |
| [0004](design/0004-dual-brain.md) | dual-brain voice layer | Implemented |
| [0005](design/0005-language-preference.md) | language preference is a setting | Implemented |
| [0006](design/0006-phone-terminal.md) | a real agent window on the iPhone | Implemented |
| [0007](design/0007-app-redesign.md) | app redesign: several computers, iPhone and iPad | Implemented |
| [0008](design/0008-security.md) | pairing keys, encryption and device access | Implemented |
| [0009](design/0009-ios-state-architecture.md) | app state and runtime architecture | Implemented through phases 8 and 10 |
| [0010](design/0010-conversation-timeline.md) | what the conversation shows | Implemented (phases 1 to 3) |
| [0011](design/0011-herdr-core-backend.md) | the herdr-core backend | Implemented |
| [0012](design/0012-desktop-client.md) | the herdr-app panel and the menu-bar app | Implemented |
| [0013](design/0013-unread-pinned-mute.md) | unread, pinned and mute | Implemented (PRs 1 to 3) |
| [0014](design/0014-file-browser.md) | files on the phone | Implemented |
| [0015](design/0015-app-factory.md) | the factory in the app and in voice | Implemented (step 1 of 2) |
| [0016](design/0016-factory-ui.md) | the factory screens and Settings in the app | Implemented |
| [0017](design/0017-task-graph.md) | the task graph | Implemented |
| [0018](design/0018-herdr-app.md) | sheepdog in herdr-app | Implemented |
| [0019](design/0019-connect-assistants.md) | connect the assistants people already have (MCP) | Implemented |
| [0020](design/0020-setup-page.md) | the setup page: one question, then four rows | Implemented (PRs 1 to 3) |
| [0021](design/0021-waiting-banner.md) | the banner that appears when an agent waits | Implemented, except the Watch and CarPlay view |
| [0022](design/0022-ios-factory-pages.md) | the factory pages in the app, drawn again | Implemented |
| [0023](design/0023-pairing-page.md) | pairing does not go through a page on sheepdog.top | Decided against |
| [0025](design/0025-sessions-in-one-terminal.md) | a card for each Claude Code session that shares a terminal | Implemented; the app's part not yet built |
| [0026](design/0026-projects.md) | projects: one conversation with a lead and its threads | Proposed; contract, supervisor and routes built, no engine yet |
| [0027](design/0027-voice-transfer.md) | put a voice call through to an agent that has its own voice | Proposed |
| [0028](design/0028-cli-look.md) | the look of the command line: styled for a person, plain for everything else | Implemented for six screens |

The [design canvas](design/canvas/README.md) is a read-only export of the
boards the app and panel designs are drawn on, with the
[slice 14 wording table](design/canvas/slice14-wording.md).

## Evaluation

[eval/README.md](eval/README.md) is the place to start before proposing an
eval or a prompt change: how changes are evaluated, the standing lessons
and an index of every experiment. The dated reports are in
[eval/reports/](eval/README.md#experiments), named `YYYY-MM-DD-<topic>.md`;
[eval/harness-iteration-log.md](eval/harness-iteration-log.md) has one row
per harness iteration. `eval/calibration/` is the judge's calibration set
(the code reads it) and `eval/prompt-arms/` holds the prompt variants one
experiment compared.

Raw run output is not kept in the tree: `sheepdog bench run` writes to the
gitignored `bench-results/`, and the run folders recorded before 2026-12-17
are in git history ([bench.md](reference/bench.md#raw-run-data) says how to
get them back).

## Archive

Kept for the record and not kept up to date. Links into it are fine; do not
treat it as how things work today.

| Page | Reader | Kind |
|---|---|---|
| [status-2026-11-25.md](archive/status-2026-11-25.md) | research | the daemon status log, last written 2026-11-25 |
| [ios-status-2026-11-23.md](archive/ios-status-2026-11-23.md) | research | the app status log, last written 2026-11-23 |
| [ios-launch-review-2026-10-20.md](archive/ios-launch-review-2026-10-20.md) | research | launch review of app 0.1.7 |
| [iteration-2.md](archive/iteration-2.md) | research | the second iteration's plan (2026-09-23); its scorecard is now [reference/scorecard.md](reference/scorecard.md) |
| [ideas-backlog.md](archive/ideas-backlog.md) | research | a ranked ideas list; new ideas go in GitHub issues |
| [engine-v2/plan.md](archive/engine-v2/plan.md) | research | the factory engine's build plan and per-slice log |
| [engine-v2/critique.md](archive/engine-v2/critique.md) | research | what went wrong in the old engine |
| [engine-v2/review-1.md](archive/engine-v2/review-1.md), [review-2.md](archive/engine-v2/review-2.md) | research | the two reviews of the engine design |
| [engine-v2/notes/](archive/engine-v2/notes/table-audit.md) | research | working notes the engine documents cite |
| [history/](archive/history/sheepdog-v1-plan.md) | research | the v1 plan, the first issues list, the roles rollout, early bench and audio-e2e results |
