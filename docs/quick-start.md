# Quick start

**From nothing to answering your agents, by click or by voice, in about ten minutes.**

Needs: a Mac with Apple silicon, or Linux on x86-64 or ARM64; herdr, with a
coding agent running in it
([which agents work](#which-agents-work)). No key is needed to see your agents and
answer them with a click. To talk to them, now or later, you also need a microphone (in a
browser, the iPhone app or Sheepdog.app) and an API key. A free Gemini key from
<https://aistudio.google.com/apikey> is enough to try the voice; for daily use, add a DeepSeek or Anthropic key
([Models](models.md#starting-points-on-the-setup-page)).

There are two ways in. Both end in the same place: you see what your agents are
doing and answer them, and with a voice you can just ask.

| | How | Best when |
|---|---|---|
| **With your coding agent** (recommended) | Paste one line into Claude Code, Codex or another agent | You already use a coding agent on this computer |
| **Yourself** | Run the installer, then a setup page in your browser | You prefer to do each step |

## With your coding agent

Paste this line into a coding agent running on the computer where your agents
run:

```text
Set up Sheepdog on this computer for me: https://sheepdog.top/docs/agent-setup.md
```

The agent looks at what is installed and asks you only what it cannot tell,
such as where you want to talk (a browser, the iPhone app or your Mac). Then it:

1. installs Sheepdog, and herdr if you have none;
2. has you type each API key in your own terminal with `sheepdog keys set`,
   where the key is checked and never shown, so the agent never sees it;
3. runs the checks until everything you need passes;
4. if you want the iPhone app, gives you the commands to turn on phone access
   and show a pairing code. You run them yourself: the agent never opens
   Sheepdog to your network.

When it is done, go to [Talk to your agents](#talk-to-your-agents). What the
agent follows is in [agent-setup.md](agent-setup.md).

## Yourself

### 1. Have herdr running

If you do not have herdr yet, install it and start it where your work lives:
[First: herdr](install.md#first-herdr) has the lines for herdr-tui, herdr-app
and herdr-core.

### 2. Install Sheepdog

On herdr-tui (0.9.4 or later), install the plugin:

```sh
herdr plugin install kccarlos/herdr-sheepdog
sheepdog setup
```

On herdr-app or herdr-core, use the installer:

```sh
curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh
```

The installer checks the download, puts `sheepdog` in `~/.local/bin`, and asks
whether to run `sheepdog setup` now: say yes. On a Mac with herdr-app, also
install Sheepdog.app, which gives the Mac the microphone and speaker:

```sh
brew install --cask kccarlos/tap/sheepdog-app
```

Homebrew, a server over SSH and the other ways are in [install.md](install.md).

### 3. Set up in your browser

`sheepdog setup` starts Sheepdog, tells you which herdr it found, and opens
the setup page at `http://127.0.0.1:7777/setup`. The first time it asks one
question, "How do you want to use Sheepdog?" To start without a key, keep
**No voice for now** and press **Start**. To try the voice with one free Gemini
key, choose **Free trial** (Google may use what you send:
[what that means](privacy.md#what-goes-to-which-provider)). Paste the key: it
is checked on the spot ("key accepted"). Then press **Start**; nothing is saved
if a key fails.

After that the page says "Sheepdog is running". **Talk to it** (**Open Sheepdog**
without a voice) opens the voice page in your browser, and five rows hold the rest:

- **Models.** What you use and what it costs. **Change** opens the choices again:
  this is where you add a voice later.
- **Phone.** Optional. **Turn on**, then scan the code with the iPhone app
  ([phone.md](phone.md#pair)) or an Android phone's camera
  ([browser.md](browser.md#on-android)).
- **AI personal assistants.** Optional. **Show** says how to add Sheepdog to
  Claude.ai or Claude Duet, ChatGPT or OpenAI Dots, Grok or Grok Bot, Gemini, or
  Meta Muse.
- **Start at login.** Off until you turn it on. Installs a background service for
  your user, no admin rights; Sheepdog then comes back after a restart or a crash.
- **Checks.** The same checks as `sheepdog doctor`, with the fix next to each
  problem.

<p align="center">
  <img src="../assets/docs/setup-web.webp" alt="The setup page saying Sheepdog is running, with rows for models, phone, AI personal assistants, start at login and checks" width="640">
</p>

On a Mac with herdr-app, setup also installs the Sheepdog panel and switches
herdr-app to the Sheepdog layout. It then ends with "The rest is in the panel"
instead of opening the page: the panel's Welcome offers **Add a key** for a voice
and pairing a phone. Without a voice, press **Skip**: your agents' questions show in
the panel ([mac.md](mac.md#welcome)).

### Add a voice later

On the setup page, press **Change** next to **Models**. In a terminal, run
`sheepdog setup --terminal`; in herdr-app's panel, press **Add a key** in
Settings. Choose
**Free trial** or one of the choices for daily use, and paste the key.

## Talk to your agents

In herdr, start a coding agent in a pane (`claude`, `codex` or `agy`), never
with a flag that approves everything ([safety.md](safety.md)). Sheepdog follows
it by itself.

Without a voice, open the page (`sheepdog open`) or the iPhone app: when an agent asks
something, its question shows there, and you click the answer.

With a voice, connect: press **Talk** on the web page (`sheepdog open`) and allow the microphone, tap
the orb in the iPhone app, or press **Talk** in the Mac panel. Then say "What are my agents doing?"

| iPhone | Web |
|---|---|
| ![The Conversation view on an iPhone: you approve a command, ask what is going on, and Sheepdog answers](../assets/docs/conversation-iphone.webp) | ![The conversation in the web app on a phone](../assets/docs/conversation-web-phone.webp) |

It names who needs you first, then who finished. That is the whole setup. Try
these next:

- "Approve." It answers the approval you were just told about, only because you
  said so in your own words, within 30 seconds of the question.
- "Why did the migration fail?" It reads the agent's screen and, if that is not
  enough, asks the agent itself.
- "Tell me when the auth agent is done." It remembers, and tells you.

## No agents yet? Use the demo

```sh
sheepdog demo
```

It opens a page with three scripted agents: one finishes, one asks to run the
test suite, one finishes later. You need no key: about 15 seconds
after the page opens, a card says "tests asks". Tap **Yes, proceed** on it.

With a saved voice key, press **Talk** on the page and speak instead. The setup
page then has the same demo, under **try three demo agents**.

The demo never touches herdr or real agents, runs on its own port (7778 or the
next free one), and is safe next to a running Sheepdog. Ctrl-C ends it.

## If something stalls

| You see | Do |
|---|---|
| The setup page does not open | Open the address `sheepdog setup` printed. |
| "rejected the key" | Copy the whole key again from AI Studio. Nothing was saved. |
| The voice page says "There is no voice key yet" | Run `sheepdog setup` and save a key, or choose **No voice for now**. |
| No microphone prompt, or "blocked" | Allow your browser under System Settings, Privacy & Security, Microphone ([browser.md](browser.md#if-it-does-not-work)). |
| Your agents do not show up | Check that herdr is running, then run `sheepdog doctor`. |
| Anything else | `sheepdog doctor`, then [troubleshooting.md](troubleshooting.md). |

## Next

- [Learn who does what](how-it-works.md): you, Sheepdog, a lead agent, the factory.
- [Pair your iPhone](phone.md) and get notifications when an agent needs you.
- [Open it on an Android phone](browser.md#on-android), in the browser.
- [Use it away from home](remote-access.md) with Tailscale.
- [Choose other models](models.md).
- [Hand bigger work to the factory](factory.md).

## Which agents work

Claude Code, Codex and agy (Antigravity CLI), also in the
[factory](factory.md). Sheepdog answers an omp (oh-my-pi) question only when it
has a single choice, Yes or No included; checkboxes, typed answers and several
questions wait for you in the terminal. On herdr-core it also recognises
`opencode`, `pi` and `grok` (Grok Build), but cannot yet rename or
close a space, use worktrees or rename an agent. With OpenCode 2.5.1 and
herdr-core 0.1.23 it tells you when OpenCode is done and when it asks for
permission; answer that in the terminal.

No agents yet? `sheepdog demo` or the iPhone app's demo.
