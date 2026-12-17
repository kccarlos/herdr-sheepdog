<p align="center">
  <img src="assets/brand/logo/sheepdog-logo-color.svg" alt="sheepdog logo" width="120" height="120">
</p>

<p align="center"><strong>sheepdog</strong></p>

<p align="center">
  <a href="#try-it-in-three-minutes">install</a> · <a href="docs/quick-start.md">quick start</a> · <a href="docs/README.md">docs</a> · <a href="docs/iphone-app.md">iPhone app</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-8E929A?labelColor=1F1F22" alt="MIT license" /></a>
  <a href="https://github.com/kccarlos/herdr-sheepdog/releases/latest"><img src="https://img.shields.io/github/v/release/kccarlos/herdr-sheepdog?label=release&labelColor=1F1F22&color=F39C1F" alt="latest release" /></a>
  <a href="https://github.com/kccarlos/herdr-sheepdog/stargazers"><img src="https://img.shields.io/github/stars/kccarlos/herdr-sheepdog?labelColor=1F1F22&color=8E929A&logo=github" alt="GitHub stars" /></a>
  <a href="https://github.com/kccarlos/herdr-sheepdog/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/kccarlos/herdr-sheepdog/ci.yml?branch=main&label=CI&labelColor=1F1F22&color=8E929A" alt="CI status" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux-8E929A?labelColor=1F1F22" alt="platform: macOS and Linux" />
  <a href="https://herdr.dev/plugins/"><img src="https://img.shields.io/badge/herdr-plugin-F39C1F?labelColor=1F1F22" alt="herdr plugin" /></a>
  <a href="https://testflight.apple.com/join/bjCaFYgK"><img src="https://img.shields.io/badge/iOS-TestFlight-F39C1F?logo=apple&logoColor=white&labelColor=1F1F22" alt="iOS app on TestFlight" /></a>
</p>

---

# Manage your Herdr agents by voice.

**Hands-free, from anywhere. Hear who's stuck, approve with a word, ask what broke.**

https://github.com/user-attachments/assets/4d0834e2-9d1a-453b-a88b-ff4b75428a5a

<p align="center">
  <img src="assets/readme/app/conversation.png" alt="The iPhone app's conversation: the voice tells you what each agent did and suggests what to ask next" width="190">
  <img src="assets/readme/app/agents.png" alt="The Agents page groups your agents as Needs you, Working and Done" width="190">
  <img src="assets/readme/app/approval.png" alt="An approval card: an agent asks to run a command and you answer with a tap or a word" width="190">
  <img src="assets/readme/app/files.png" alt="The Files browser: the agent's folder, with its changed files marked" width="190">
</p>
<p align="center"><sub>The iPhone app in its offline demo: the conversation, who needs you, an approval, the agent's files. <a href="docs/iphone-app.md#screenshots">More screenshots →</a></sub></p>

- **a voice-first agent harness** — a realtime voice model and a stateful orchestrator that reads your agents, wired together with rails in code (approvals only on your words) and tuned by evals, not prompt tricks. [how it works →](docs/dev/design-overview.md)
- **hands-free voice** — talk to your agents on your phone and earbuds, no screen needed. Real-time voice by the latest Gemini 3.8 Live or GPT-Live. [quick start →](docs/quick-start.md)
- **who's stuck, first** — "what's going on?" covers the whole fleet and names who needs you before anyone else. [commands →](docs/commands.md)
- **approve by voice** — an approval is answered only on your own words, enforced in code, not a prompt. [safety →](docs/safety.md)
- **ask why** — it reads screens and session records, and asks a read-only fork of the agent when a screen is not enough. [faq →](docs/faq.md)
- **it remembers** — "tell me when claude-auth is done", and it comes back to a question it could not answer. [faq →](docs/faq.md)
- **iPhone app** — QR pairing, Live Activity, earbud remote, and lock-screen notifications through an end-to-end encrypted relay. [iPhone app →](docs/iphone-app.md)
- **Show screen** — see and control your Mac's screen from your iPhone or iPad, through the Mac's own Screen Sharing; the picture never goes to an AI service. [Show screen →](docs/iphone-app.md#show-screen-mac)
- **Mac panel and menu bar** — read the conversation, type, answer and talk in herdr-app; Sheepdog.app supplies the microphone, notifications and a global shortcut. [Mac →](docs/desktop.md)
- **herdr-app panel and layout** — on herdr.dev's [mods](https://herdr.dev/mods/) and [layouts](https://herdr.dev/layouts/) pages (community). `sheepdog setup` installs both.
- **unattended factory** — give a repo a goal and let sheepdog plan, build, review, and merge it ([factory mode below](#new-factory-mode), [guide →](docs/factory.md)).
- **bring your own models** — one free Gemini key is enough; Gemini Live or GPT-Live for the voice, Gemini, DeepSeek or any OpenAI-compatible endpoint for the brain. [models →](docs/models.md)
- **measured** — every prompt and harness change merges only past an eval suite with confidence intervals; the losses are published. [evals →](docs/dev/eval/README.md)

## New: factory mode

Point sheepdog at a GitHub repository and give it a goal: a **coordinator** plans the work into small tasks, **workers** build each task in its own worktree, independent **reviewers** check the diffs, CI runs on every pull request, and finished PRs squash-merge into your base branch. Watch progress at `/factory`—on a live task list or dependency graph—and step in only when an ask needs the owner, on the card, on your phone, or by voice. [Factory guide →](docs/factory.md)

A factory project needs a GitHub repository with CI (a workflow that runs tests on each pull request); [what it needs →](docs/factory.md#what-you-need)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme/factory/graph-dark.png">
    <img src="assets/readme/factory/graph-light.png" alt="The /factory task dependency graph showing twenty tasks across five layers, their states, and live progress" width="720">
  </picture>
</p>

<p align="center">
  <img src="assets/readme/app/factory-board.png" alt="A factory project board on iPhone: project controls and active tasks" width="190">
  <img src="assets/readme/app/factory-settings.png" alt="Factory project settings on iPhone: per-role model rows and an inline read-back confirmation ask to save a setting change" width="190">
</p>
<p align="center"><sub>Factory projects in the iPhone app: the project board with its tasks, and project settings with a read-back confirmation ask. <a href="docs/iphone-app.md#factory">More iPhone and iPad factory screenshots →</a></sub></p>

---

<a id="install"></a>

## try it in three minutes

**You need:**

- [herdr-tui](https://github.com/herdrdev/herdr), or herdr-core (`hc`) and optionally herdr-app ([how to install them](docs/quick-start.md#herdr-app-on-herdr-core))
- macOS (Apple silicon) or Linux (x86-64 or ARM64); Windows is not supported
- a microphone, in a browser, the iPhone app, or Sheepdog.app
- one free Gemini key from <https://aistudio.google.com/apikey>, or [another model](docs/models.md)

### On herdr-tui

```bash
herdr plugin install kccarlos/herdr-sheepdog
sheepdog setup
```

This needs herdr-tui 0.9.4 or newer. [Quick start →](docs/quick-start.md#herdr-tui)

<p align="center"><img src="assets/readme/setup.gif" alt="The setup page that sheepdog setup opens: pick a starting point, paste a key and see it checked, then scan the pairing QR code with the phone" width="560"></p>

### On herdr-app (herdr-core)

```bash
curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh   # installs sheepdog, then runs sheepdog setup
brew install --cask kccarlos/tap/sheepdog-app                                                      # Sheepdog.app: the Mac's microphone
```

`sheepdog setup` installs the panel and switches herdr-app to the Sheepdog layout. [Quick start →](docs/quick-start.md#herdr-app-on-herdr-core)

<p align="center"><img src="assets/readme/herdr-app.gif" alt="The one-line installer, sheepdog setup finding herdr-core and herdr-app, and herdr-app switching to the Sheepdog layout" width="800"></p>

### Or let your coding agent set it up

Paste this to Claude Code, Codex or another agent running on the computer:

```text
Set up Sheepdog on this computer for me: https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/v0.1.38/docs/agent-setup.md
```

It looks at what is installed, asks you a few questions and does the rest. It never sees your API keys: you type each one in your own terminal with `sheepdog keys set`, where it is checked and not shown. [What the agent follows →](docs/agent-setup.md)

`sheepdog setup` detects which herdr program is installed and running. It opens a page, checks your key on the spot, and ends with a button that starts talking. No agents yet? The last step's **Try it with demo agents** runs three scripted ones you can talk to (also `sheepdog demo`, once the key is saved). Over SSH with no browser, see [quick start →](docs/quick-start.md#over-ssh-with-no-browser).

**iPhone app:** [join the TestFlight beta](https://testflight.apple.com/join/bjCaFYgK) (install the TestFlight app first), or [build it yourself](ios/README.md). To pair it, turn on phone access in the setup wizard (step 4), then run `sheepdog pair`. It has an offline demo mode that needs no computer. [iPhone app →](docs/iphone-app.md)

**Away from home:** install [Tailscale](https://tailscale.com) on the computer and the phone, sign into the same account, then pair again. [remote access →](docs/remote-access.md)

Something wrong? Run `sheepdog doctor`; every problem prints its fix. [troubleshooting →](docs/troubleshooting.md)

## docs

[quick start](docs/quick-start.md) · [factory](docs/factory.md) · [Mac](docs/desktop.md) · [iPhone app](docs/iphone-app.md) · [remote access](docs/remote-access.md) · [models](docs/models.md) · [commands](docs/commands.md) · [configuration](CONFIG.md) · [troubleshooting](docs/troubleshooting.md) · [safety](docs/safety.md) · [privacy](docs/privacy.md) · [faq](docs/faq.md) · [developer docs](docs/dev/architecture.md)

## thanks

If sheepdog helps you, a ⭐ helps others find it.

## contributing

Bug reports and ideas are welcome: [open an issue](https://github.com/kccarlos/herdr-sheepdog/issues/new/choose) (attach `sheepdog doctor --report`). Code changes: read [CONTRIBUTING.md](CONTRIBUTING.md).

## agent instructions

If you are an AI agent working on this repository, read [`AGENTS.md`](AGENTS.md) first.

## license

sheepdog is licensed under the [MIT License](LICENSE). Security reports: [SECURITY.md](SECURITY.md).

## why a sheepdog

sheepdog is a border collie wearing a headset: it sits between you and your flock of coding agents, listens to them and talks to you. The whole look comes from that one picture; see [docs/dev/brand.md](docs/dev/brand.md).
