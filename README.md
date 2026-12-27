<p align="center">
  <img src="assets/brand/logo/sheepdog-logo-color.svg" alt="sheepdog logo" width="120" height="120">
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/logo/sheepdog-wordmark-cream.svg">
    <img src="assets/brand/logo/sheepdog-wordmark-ink.svg" alt="sheepdog" height="36">
  </picture>
</p>

<p align="center">
  <a href="#start">start</a> · <a href="https://sheepdog.top/">overview</a> · <a href="https://sheepdog.top/docs/quick-start/">quick start</a> · <a href="https://sheepdog.top/docs/">docs</a> · <a href="https://sheepdog.top/docs/phone/">iPhone app</a> · <a href="https://sheepdog.top/docs/browser/#on-android">Android</a>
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

# Manage your Herdr agent swarm by voice.

### Brainstorm with your AI personal assistant. Your swarm builds it.

**Sheepdog is a Herdr plugin. Herdr runs your coding agents. Sheepdog tells you which one needs you and what finished. You set goals and answer by speaking or with a tap, from your iPhone, your Mac or a browser.**

https://github.com/user-attachments/assets/7a42877c-050e-4bf9-b7df-a80baada50b7

<p align="center"><sub>1:55, with sound. Not playing? <a href="https://sheepdog.top/static/media/swarm-1280.mp4">Watch it on the website</a>.</sub></p>

<p align="center">
  <img src="assets/readme/app/conversation.png" alt="The iPhone app's conversation: the voice tells you what each agent did and suggests what to ask next" width="190">
  <img src="assets/readme/app/agents.png" alt="The Agents page groups your agents as Needs you, Working and Done" width="190">
  <img src="assets/readme/app/approval.png" alt="An approval card: an agent asks to run a command and you answer with a tap or a word" width="190">
  <img src="assets/readme/app/files.png" alt="The Files browser: the agent's folder, with its changed files marked" width="190">
</p>
<p align="center"><sub>The iPhone app in its offline demo. <a href="https://sheepdog.top/docs/app-screens/#screenshots">More screenshots</a></sub></p>

**On Android?** Use Sheepdog in your phone's browser: talk to it, answer your agents, read their chats and type in their terminals. There is no Android app yet. [How to open it](https://sheepdog.top/docs/browser/#on-android)

## What you can do

- **Brainstorm, then hand it over.** Talk an idea through with your [personal AI assistant](https://sheepdog.top/docs/assistants/). It hands the plan to Sheepdog, you press Start, and your herdr agents build it. Works with Claude.ai or Claude Duet, ChatGPT or OpenAI Dots, Grok or Grok Bot, Gemini, and Meta Muse.
- **Stay in the loop without watching.** Sheepdog says who is waiting, who is done and what changed.
- **Answer from anywhere.** Approve a command or answer a question by voice or with a tap.
- **Run a whole project in Sheepdog factory mode.** One agent plans the tasks, others build and review them, and you decide what only you can. [Sheepdog factory mode](https://sheepdog.top/docs/factory/)

## Start

Paste this into Claude Code, Codex or another coding agent on your computer. It sets Sheepdog up. If you want a voice, you type the API key yourself, so it never sees it:

```text
Set up Sheepdog on this computer for me: https://sheepdog.top/docs/agent-setup.md
```

Or install it yourself on a Mac with Apple silicon or on Linux, then follow the setup page it opens:

```bash
curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh
```

You need [herdr](https://sheepdog.top/docs/install/#first-herdr), and no AI key: setup starts with **No voice for now**. When an agent waits for you, you see it and answer with one tap or click. `sheepdog demo` shows this with scripted agents.

Then add a voice for hands-free use, whenever you like: a free Gemini key starts the free trial, and for daily use we recommend a DeepSeek or Anthropic key. In `sheepdog setup`, choose one and paste the key. [Quick start](https://sheepdog.top/docs/quick-start/) has both paths, step by step.

## What's new

December 2026:

- **Start without an AI key:** see which agent waits for you and answer with one tap or click. Add a voice later, whenever you like. [Quick start](https://sheepdog.top/docs/quick-start/)
- **Brainstorm with your personal AI assistant:** Claude.ai or Claude Duet, ChatGPT or OpenAI Dots, Grok or Grok Bot, Gemini, or Meta Muse. It can hand the idea over to Sheepdog, and your herdr agents build it once you press Start. [How to connect it](https://sheepdog.top/docs/assistants/)
- **The web app:** your agents, their questions, the conversation and Sheepdog factory mode in a browser, on your computer or your phone, on Linux too. [Browser](https://sheepdog.top/docs/browser/)
- **Show screen:** see and control your Mac's screen from your iPhone or iPad. [Show screen](https://sheepdog.top/docs/show-screen/)
- **Sheepdog factory mode on your Mac:** the herdr-app panel shows your factory projects, their board and task graph, and Sheepdog.app answers their questions. [Mac](https://sheepdog.top/docs/mac-details/)
- **Your coding agent can set Sheepdog up:** paste one line. If you want a voice, you type the key yourself. [Quick start](https://sheepdog.top/docs/quick-start/#with-your-coding-agent)
- **Ask Claude Code about your other agents:** which are working, which are done and what waits for you. It can only look. [Commands](https://sheepdog.top/docs/commands/#ask-from-claude-code)

Every change is in the [changelog](https://sheepdog.top/changelog/).

## Learn more

[Overview](https://sheepdog.top/) · [Quick start](https://sheepdog.top/docs/quick-start/) · [All docs](https://sheepdog.top/docs/) · [Changelog](https://sheepdog.top/changelog/) · [iPhone app on TestFlight](https://testflight.apple.com/join/bjCaFYgK)

Something wrong? Run `sheepdog doctor`; every problem prints its fix. Then see [troubleshooting](https://sheepdog.top/docs/troubleshooting/), or [open an issue](https://github.com/kccarlos/herdr-sheepdog/issues/new/choose) with `sheepdog doctor --report`.

## Contributing

Code changes: read [CONTRIBUTING.md](CONTRIBUTING.md) and the developer docs in [dev/README.md](dev/README.md). AI agents working on this repository: read [AGENTS.md](AGENTS.md) first.

## License

Sheepdog is licensed under the [MIT License](LICENSE). Security reports: [SECURITY.md](SECURITY.md).
