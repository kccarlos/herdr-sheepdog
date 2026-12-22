# Changelog

What changed for people who use Sheepdog, newest first. This file is generated from
[changes/](changes/) by `scripts/changelog/changes.py` (`make changelog`); do not edit it
by hand. Every commit of a release is listed in its
[GitHub Release](https://github.com/kccarlos/herdr-sheepdog/releases), and the website
shows the same list at https://kccarlos.github.io/herdr-sheepdog/changelog/.

## Unreleased

- **Better: On Linux, `sheepdog doctor` now warns when the daemon would stop at logout because systemd lingering is off, and prints the one command that fixes it.**
- **Fixed: The Sheepdog panel in herdr-app no longer shows your last spoken line twice after it reconnects.**
- **Fixed: Fewer mix-ups with questions from muted spaces.** A status reply no longer reads out a question that is being held back, unmuting no longer skips one as not worth mentioning, and looking at a finished agent no longer makes its open question disappear.
- **Fixed: A failed Codex investigation now says why it failed, such as an expired sign-in.** Before, it only repeated "Reading additional input from stdin".
- **Fixed: A status update no longer counts as asking you a question.** If an agent is waiting for approval and you have only heard its work mentioned, a yes you give to another agent's question is not sent to it; you are asked first. [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/safety/)

## December 2026

Sheepdog 0.1.33 to 0.1.39 · app 0.2.14 to 0.2.23

- **New: See and control your Mac from your iPhone or iPad.** Show screen opens your Mac's own Screen Sharing in high quality, with touch or trackpad control, the Mac's sound and copy and paste between the two; Fill screen came in app 0.2.20. *(app 0.2.16, 2026-12-14)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/show-screen/)
- **New: Your coding agent can set Sheepdog up for you.** Paste one line into Claude Code, Codex or another agent: it installs Sheepdog, asks you a few questions and fixes what `sheepdog doctor` finds, while you type your API keys yourself. *(Sheepdog 0.1.36, 2026-12-13)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/agent-setup/)
- **New: Run the factory from your Mac.** The Sheepdog panel in herdr-app shows factory projects, the board, the task graph and each task, and Sheepdog.app answers a factory question. Since 0.1.38 the board is also its own herdr.dev mod, in a tab as wide as the window. *(Sheepdog 0.1.34, 2026-12-12)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/mac/)
- **Better: Show screen works where High Performance can't.** When the Mac or the network can't do High Performance, the app switches to Standard by itself: the Mac's own screen, slower and with no Mac sound, and people at the Mac can see it. *(app 0.2.23, 2026-12-21)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/show-screen/)
- **New: Pick the voice model in the app.** Settings ▸ Models ▸ Voice model lists the models your computer gets from Google or OpenAI, remembers a choice for each provider, and shows a plain reason when a model cannot run. *(app 0.2.22, 2026-12-20)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/app-screens/)
- **New: Pick the voice model in the Mac panel.** Settings lists the models of the voice provider in use, and a model that cannot run is refused with the reason. *(Sheepdog 0.1.39, 2026-12-19)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/mac/)
- **New: You can now answer an omp (oh-my-pi) agent's question by voice or with a tap when it asks a single-choice question, including Yes or No.** Forms with several questions, checkboxes or a typed answer still wait for you in the terminal. *(Sheepdog 0.1.39, 2026-12-19)*
- **New: A new website.** It has both ways to install, the launch film and the docs of each release. *(Sheepdog 0.1.37, 2026-12-13)*
- **New: Linux on ARM.** The installer and `sheepdog update` now have Linux ARM64 builds. *(Sheepdog 0.1.37, 2026-12-13)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/install/)
- **Better: The voice model list now comes from Google and OpenAI.** Sheepdog asks Google AI Studio and OpenAI which Live models your key can use, so a new model shows up without an update. Vertex AI keeps its fixed list. *(Sheepdog 0.1.39, 2026-12-19)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/models/)
- **Better: The daemon now remembers a voice model for each provider: AI Studio, Vertex AI and GPT-Live each keep their own, and the voice switch takes an optional model, which must be on that provider's list.** Gemini Live on Vertex AI now also defaults to gemini-live-1. *(Sheepdog 0.1.39, 2026-12-19)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/models/)
- **Better: A voice model is checked when you save it.** Sheepdog opens one short session and has the model say one sentence, so a model that cannot run is refused right away instead of failing at your next voice session. *(Sheepdog 0.1.39, 2026-12-19)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/models/)
- **Better: The Gemini Live voice now defaults to gemini-live-1.** Set `gemini.model` to keep the old one. The setup page voice picker now also lists gemini-live-1 and other Live models that the model list gives no methods for. *(Sheepdog 0.1.39, 2026-12-19)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/models/)
- **Better: Gemini 4 Live is on the voice model lists.** You can pick gemini-4-live for Gemini Live on Google AI Studio or on Vertex AI, next to gemini-live-1 and gemini-3.8-live. *(Sheepdog 0.1.39, 2026-12-19)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/models/)
- **Better: Quicker controls in the app.** The voice capsule's menu holds the voice controls, the clipboard, keys and shortcuts; every computer's agent cards have pins, unread and Files; and a space's name opens that space. *(app 0.2.19, 2026-12-16)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/app-screens/)
- **Better: Pick or create a folder when you start a space, agent or shell from the phone.** Browse your project folders, or make a new one, instead of typing a path. *(Sheepdog 0.1.38 + app 0.2.19, 2026-12-16)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **Better: The factory is easier to start and to read.** The coordinator greets you and waits for your start, you choose models at the first start, every setting is explained in plain words and the defaults are roomier. An idle worker now gets a nudge, and `sheepdog factory --skill` prints a skill for your own agent. *(Sheepdog 0.1.33, 2026-12-11)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/factory/)
- **Better: A clearer factory on iPhone and iPad.** The task graph folds and opens full screen, a project opens on its coordinator's terminal, the iPad shows the terminal and the board side by side, and settings and the New project sheet are shorter. *(app 0.2.14, 2026-12-11)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **Fixed: An agent's or shell's ⋯ menu on iPhone no longer dims while it is open and the session updates.** *(app 0.2.23, 2026-12-21)*
- **Fixed: Tap, then touch again and move, drags in Trackpad mode, so it moves a window by its title bar.** The Mac used to see a double click there; a single tap now clicks a third of a second after you lift your finger. *(app 0.2.23, 2026-12-21)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/show-screen/)
- **Fixed: The + menu in Spaces no longer dims or redraws while it is open and the session updates.** *(app 0.2.23, 2026-12-21)*
- **Fixed: Show screen now types Chinese, Japanese and other input-method text, and emoji, on your Mac.** The word you are spelling stays on your iPhone or iPad until you pick it; then it is pasted on the Mac, which replaces the Mac's clipboard. Plain English typing still goes as keys. *(app 0.2.23, 2026-12-21)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/show-screen/)
- **Fixed: Menus no longer dim while open on iPhone and iPad.** The + and ⋯ menus, and an iPad pane's ⋯ menu, stay bright while your agents work. *(app 0.2.23, 2026-12-21)*
- **Fixed: The demo no longer freezes when the phone's speech voices are slow to answer.** It shows the demo at once and starts talking when the voice is ready. *(app 0.2.23, 2026-12-21)*
- **Fixed: The factory Settings page opens at once while a project is working.** It no longer waits for the factory's current pass to finish. *(Sheepdog 0.1.39 + app 0.2.22, 2026-12-20)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/factory/)

## November 2026

Sheepdog 0.1.24 to 0.1.31 · app 0.2.6 to 0.2.13

- **New: The factory on iPhone and iPad.** Projects and their questions appear in Agents; open a project's board, its coordinator's live window and each task, start a project from the + menu, stop and resume it, and choose models per role. *(app 0.2.13, 2026-11-28)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **New: The software factory.** Give a GitHub repository a goal: Sheepdog plans tasks, runs agents on them, has each change reviewed and merges what passes CI, and asks you only for decisions. Watch and steer it at /factory in your browser or with `sheepdog factory`; it needs herdr-core. *(Sheepdog 0.1.31, 2026-11-25)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/factory/)
- **New: One-button updates.** `sheepdog update` installs the new release and restarts the daemon, and an Update button appears on the web page, in the iPhone app and in the Mac menu bar. The herdr-app panel and layout update themselves after an upgrade. *(Sheepdog 0.1.30 + app 0.2.11, 2026-11-07)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/commands/)
- **New: Browse an agent's files from the phone.** A read-only Files browser sits beside Changes; `web.files` in the config turns it off. *(Sheepdog 0.1.25 + app 0.2.7, 2026-11-04)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/app-screens/)
- **Better: The phone does what the desktop does.** Type to the orchestrator, use voice commands, see which device holds the voice, and open another computer's agent window without moving the voice; the browser's voice page caught up too. *(Sheepdog 0.1.26 + app 0.2.12, 2026-11-11)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **Better: Choose between herdr and herdr-core.** Setup says which one Sheepdog uses and asks when both are installed, and you can switch from the iPhone app or the Mac menu bar. Since 0.1.31 agents on machines added with `hc machine add` are watched too. *(Sheepdog 0.1.29 + app 0.2.10, 2026-11-07)*
- **Better: Safer by default.** Secrets stay out of cloud models and saved logs, agents no longer inherit your API keys, the voice no longer types over what you are typing, and a yes can no longer answer a question you never heard. *(Sheepdog 0.1.26, 2026-11-05)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/safety/)
- **Better: Keep track of many agents.** Agents are grouped by space, unread ones stand out, and you can pin agents and mute a space; since 0.1.25 the herdr-app panel's status line counts what needs you. *(Sheepdog 0.1.24 + app 0.2.6, 2026-11-03)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **Fixed: You now hear when an agent stopped on an API error.** Before, such an agent looked idle. *(Sheepdog 0.1.26, 2026-11-05)*

## October 2026

Sheepdog 0.1.1 to 0.1.19 · app 0.1.14 to 0.2.3

- **Upgrade note: Sheepdog 0.1.6 needs app 0.1.15 or later.** Update the iPhone or iPad app along with the computer, because an older app cannot connect; the old `brain.propose_timeout_s` and `brain.enrich_timeout_s` settings, renamed in 0.1.0, no longer work. *(Sheepdog 0.1.6 + app 0.1.15, 2026-10-24)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **New: One-line installer.** One command installs Sheepdog on macOS or Linux and checks the download's checksum. *(Sheepdog 0.1.19, 2026-10-31)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/install/)
- **New: Sheepdog on your Mac.** A Sheepdog panel in herdr-app holds the conversation, questions and voice controls, and Sheepdog.app in the menu bar holds the microphone with a hold-to-talk shortcut. Sheepdog.app installs with Homebrew, and since 0.1.19 `sheepdog setup` installs the panel and its layout. *(Sheepdog 0.1.14, 2026-10-30)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/mac/)
- **New: Works with herdr-core.** Sheepdog runs on herdr-core as well as herdr; agents it starts show up in herdr-app grouped by space, and the phone's terminal and shell work there too. *(Sheepdog 0.1.13, 2026-10-30)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/quick-start/)
- **New: Spaces and worktrees.** Start agents in a folder or a fresh git worktree, group them as a space, and run saved wrap-up commands when the space is done. *(Sheepdog 0.1.6 + app 0.1.15, 2026-10-24)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **New: Secure pairing and several computers.** Pair with a one-time code that gives the phone its own device key over an encrypted connection pinned to your computer; keep several computers paired and reach each one over Wi-Fi or Tailscale. *(Sheepdog 0.1.6 + app 0.1.15, 2026-10-24)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **New: The iPad app.** It has a sidebar and detail split view, two agents side by side, drag and drop, several windows, an All agents grid, keyboard shortcuts and pointer hover. *(app 0.1.15, 2026-10-22)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/ipad/)
- **New: A live terminal for every agent in the app.** Watch and type into an agent's real terminal with a key bar, see its attachments and changes, open a plain shell, and start a new agent from the phone. *(Sheepdog 0.1.5 + app 0.1.14, 2026-10-20)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/app-screens/)
- **New: More voice and orchestrator choices in setup.** Vertex AI, Claude Opus and presets for OpenRouter, OpenAI, Ollama and LM Studio, with a check that a custom endpoint can call tools and the measured speed and quality next to each choice. Since 0.1.5 the terminal setup offers the same choices. *(Sheepdog 0.1.3, 2026-10-16)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/models/)
- **New: Waiting agents on the Lock Screen.** A Live Activity lists the agents that need you and their questions, and stays current while the app is closed. *(Sheepdog 0.1.6 + app 0.1.15, 2026-10-24)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **New: Update notices.** Sheepdog tells you when a new version is out, also in the app's Settings, and restarts itself when idle after an update. *(Sheepdog 0.1.4, 2026-10-19)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/commands/)
- **New: Homebrew.** `brew install` gets you the signed and notarized Sheepdog for your Mac. *(Sheepdog 0.1.1, 2026-10-16)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/install/)
- **Better: A redesigned app.** An iOS 26 look with a floating voice capsule, agent cards, every open question above the capsule, a cleaner conversation, tappable suggested replies and cards the orchestrator puts on screen. *(app 0.2.3, 2026-10-28)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/app-screens/)
- **Better: A richer demo.** The app's demo, which needs no computer, starts agents, answers a few shell commands and lets you approve by voice. *(app 0.1.21, 2026-10-26)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **Better: Clear privacy choices in the app.** The app asks before your voice or screens go to an AI service, and shows the privacy policy and licences. *(app 0.1.22, 2026-10-26)* [Docs](https://kccarlos.github.io/herdr-sheepdog/privacy/)

## October 15, 2026: the first release

Sheepdog 0.1.0 · app 0.1.11

- **New: Manage your herdr coding agents by voice.** Talk through Gemini Live or GPT-Live; an orchestrator behind the voice follows every agent, tells you what they did, answers approvals only on your words, relays your instructions and starts new Claude Code or Codex agents. *(Sheepdog 0.1.0, 2026-10-15)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/overview/)
- **New: Setup and everyday commands.** `sheepdog setup` is a web wizard with a terminal fallback, and `doctor`, `start`, `stop`, `status`, `logs`, `pair`, `demo`, `update` and `uninstall` cover the rest; Sheepdog also installs as a herdr plugin. *(Sheepdog 0.1.0, 2026-10-15)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/commands/)
- **New: Notifications when an agent needs you.** They are end-to-end encrypted and go through a shared relay, or your own. *(Sheepdog 0.1.0 + app 0.1.11, 2026-10-15)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **New: The iPhone app.** Talk to Sheepdog from your phone, approve with a tap, read the conversation, see each agent's live screen, and use a Live Activity and the earbud remote with the phone in your pocket. *(app 0.1.11, 2026-10-15)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/phone/)
- **New: Try it without herdr.** `sheepdog demo` runs Sheepdog with pretend agents, and the app has an offline demo that needs no computer at all. *(Sheepdog 0.1.0 + app 0.1.11, 2026-10-15)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/quick-start/)
- **New: Many orchestrator models.** Use Gemini, DeepSeek or any OpenAI-compatible endpoint, with failover, and hear account or quota problems once, in plain words. *(Sheepdog 0.1.0, 2026-10-15)* [Docs](https://kccarlos.github.io/herdr-sheepdog/docs/models/)
- **New: Data you control.** The event log and transcripts are deleted after 14 days by default, and `sheepdog data clear` deletes them now. *(Sheepdog 0.1.0, 2026-10-15)* [Docs](https://kccarlos.github.io/herdr-sheepdog/privacy/)
