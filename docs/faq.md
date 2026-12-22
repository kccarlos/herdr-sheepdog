# FAQ

**Short answers to what people ask first, each with the page that has the details.**

## Getting started

**What is Sheepdog?** It lets you check on your AI coding agents and answer them
by voice, from your phone, your Mac or a browser. See [Overview](overview.md).

**Do I need herdr?** Yes for real use, because Sheepdog watches the agents that
herdr runs. It works with herdr-tui or herdr-core, and finds whichever is
running ([install.md](install.md#first-herdr)). On herdr-core some things are
not there yet: renaming or closing a space, worktrees and renaming an agent. To
try Sheepdog with no agents, run `sheepdog demo` or open the iPhone app's demo.

**Which coding agents does it work with?** Claude Code, Codex and agy
(Antigravity CLI). It also answers omp (oh-my-pi) questions, but only a
single-choice question with one answer to pick, Yes or No included; omp forms with
checkboxes, a typed answer or several questions wait for you in the terminal.
On herdr-core it also recognises `gemini`, `opencode` and
`pi`. The [factory](factory.md) runs Claude Code, Codex and agy.

**Do I need an iPhone?** No. On a Mac, the herdr-app panel and Sheepdog.app give
you the conversation and the voice ([mac.md](mac.md)). On any computer, the
voice page works in a browser ([browser.md](browser.md)). The iPhone and iPad
app adds notifications, the Lock Screen and use away from your desk
([phone.md](phone.md)). There is no Android app; Android can use the browser
page.

**What does it cost?** Sheepdog is free and open source (MIT). You pay the
model providers you choose, with your own keys, and one free Gemini key is
enough to try it. For daily use, add a DeepSeek or Anthropic key.
[Models](models.md) has the choices and what they cost.

**Can my coding agent set it up for me?** Yes. Paste the line from
[Quick start](quick-start.md#with-your-coding-agent) into Claude Code, Codex or
another agent. It installs Sheepdog and checks that it works. You type your API
keys yourself, in your own terminal, so the agent never sees them.

## Phone and pairing

**Why does pairing say to turn on phone access first?** By default Sheepdog
listens only on the computer itself, so no phone can reach it. Turn on phone
access in the Phone row of `sheepdog setup` (or in the Mac panel), then scan the code
([phone.md](phone.md#pair)).

**The pairing code stopped working.** Each code works once, for 10 minutes. Show
a new one on the setup page or with `sheepdog pair`.

**Can I use it away from home?** Yes, with Tailscale on the computer and the
phone, signed in to the same account. Then pair again
([remote-access.md](remote-access.md)).

**Can I pair more than one computer?** Yes. Each computer shows up in the app on
its own, and the voice talks to one at a time
([phone.md](phone.md#several-computers)).

## Show screen

**What is Show screen?** It shows your Mac's screen on your iPhone or iPad and
lets you tap, type and scroll, for what a terminal cannot show, like a macOS
dialog or a browser sign-in. The picture goes straight from the Mac to your
phone, never to an AI service ([show-screen.md](show-screen.md)).

**What does my Mac need for it?** Screen Sharing turned on, an Apple silicon Mac
with macOS 14 or later, and a direct connection: the same Wi-Fi, or Tailscale
when it connects directly rather than through a relay
([show-screen.md](show-screen.md#what-the-mac-needs)).

**Show screen does not appear for my computer.** It appears only for a Mac with
Screen Sharing on, once the app has seen the Mac answer. A Linux computer has no
Show screen.

**Where is my Mac password kept?** Only in your iPhone's or iPad's Keychain,
behind Face ID or your passcode, and never synced. **Forget password**, or
removing the computer from the app, deletes it.

## Using it

**Is it safe to let it approve things?** It answers an agent's approval prompt
only when you said so in that turn, in your own words or with a tap, and code
enforces that, not the AI model. [Safety](safety.md) lists what you should still
not leave to it.

**Where do my words go?** Your voice goes to the voice model you picked, and
agents' text goes to the orchestrator model that reads it. There is no
telemetry ([privacy.md](privacy.md)).

**Can I use my AI personal assistant with it?** Yes: ask Claude on the web about
your agents, and have it send plans that you start ([assistants.md](assistants.md)).

**It talks too much, or too little.** Choose Quiet, Normal or Chatty: in the
iPhone app under Settings ▸ Diagnostics ▸ Health, or as "reply style" in the
Mac panel's settings. Chatty is the default
([config.md](config.md#supervisor) says what each level announces).

**Which language does it speak?** The one you speak to it. Set your languages,
most preferred first, in the app's Settings ▸ Languages or the Mac panel's
settings.

**What is the factory?** A way to hand Sheepdog a bigger goal for a GitHub
repository. It splits the goal into tasks, runs agents on them, has each change
reviewed and merges what passes, and asks you only for decisions
([factory.md](factory.md)).

## Updates and help

**What changed in the latest version?** See
[CHANGELOG.md](../CHANGELOG.md) and the
[releases](https://github.com/kccarlos/herdr-sheepdog/releases).

**How do I update?** Sheepdog tells you when a new version is out. Tap
**Update** in the app, the setup page or the Mac menu bar, or run
`sheepdog update`. The iPhone app updates through TestFlight
([install.md](install.md#update)).

**How do I remove it completely?** Run `sheepdog uninstall`, remove Sheepdog.app
with Homebrew if you installed it, and remove the computer in the app, which
also deletes the saved Show screen password ([install.md](install.md#uninstall)).

**It broke. What do I send?** Check [Troubleshooting](troubleshooting.md) first.
Then open an issue with the output of `sheepdog doctor --report`
([how](troubleshooting.md#report-a-bug)).
