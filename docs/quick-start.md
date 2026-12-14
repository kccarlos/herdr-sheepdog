# Quick start

**From install to your first spoken answer, in about three minutes.**

| You use | Install | Then |
|---|---|---|
| [herdr-tui](https://github.com/herdrdev/herdr) | the herdr plugin | `sheepdog setup` |
| [herdr-app (Mac) on herdr-core](#herdr-app-on-herdr-core) | the one-line installer | `sheepdog setup` (installs the panel and switches to the Sheepdog layout), then Sheepdog.app |
| [herdr-core without herdr-app, or a Linux server](#herdr-core-without-herdr-app-or-on-a-linux-server) | the one-line installer | `sheepdog setup` (over SSH: `sheepdog setup --terminal`) |

You need macOS on Apple silicon or Linux on x86-64 or ARM64, a microphone in a
browser, the iPhone app or Sheepdog.app, and one free Gemini API key ([other
model choices](models.md)). Windows is not supported.

## herdr-tui

herdr-tui is the original terminal herdr. If it is not installed, install it,
then start it where your work lives and leave it running:

```sh
curl -fsSL https://herdr.dev/install.sh | sh
herdr
```

You can also use `brew install herdr` instead of the curl line. Other ways,
including mise and binaries, are on
[herdr-tui's releases page](https://github.com/herdrdev/herdr/releases).

Install the sheepdog plugin:

```sh
herdr plugin install kccarlos/herdr-sheepdog
sheepdog setup
```

The plugin needs herdr-tui 0.9.4 or newer (`herdr --version`; update herdr-tui
the way you installed it). herdr-tui shows the build step before it runs it.
The build step downloads the `sheepdog` binary for your machine, checks its
sha256 and links it into `~/.local/bin`; herdr-tui then prints:

```text
Installed kccarlos.sheepdog from kccarlos/herdr-sheepdog.
```

herdr-tui does not show the build step's own messages when it succeeds. If
`sheepdog` is then not found, `~/.local/bin` is not on your PATH: add
`export PATH="$HOME/.local/bin:$PATH"` to your shell profile and open a new
terminal, or run `~/.local/bin/sheepdog` directly.

If the plugin has no release for your machine, it builds from source and
needs [Go](https://go.dev/dl/); without Go it stops and says so
([troubleshooting.md](troubleshooting.md)).

## herdr-app on herdr-core

If you do not have herdr-app yet, install it as [herdr.dev/download](https://herdr.dev/download/)
says: download Herdr.dmg there, or run its install line. It sets up herdr-core
if you do not have it:

```sh
curl -fsSL https://releases.herdr.dev/app/install.sh | sh
```

herdr-core on its own (for a server, or without the app) has its own line on
[herdr.dev/core](https://herdr.dev/core/):

```sh
curl -fsSL https://releases.herdr.dev/core/install.sh | sh
```

Install the sheepdog daemon on the same Mac as herdr-app:

```sh
curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh
brew install --cask kccarlos/tap/sheepdog-app
```

The installer downloads the latest release, verifies its sha256, puts
`sheepdog` in `~/.local/bin`, and offers to run `sheepdog setup` (which
installs the panel and offers to switch herdr-app to the Sheepdog layout).
With the panel shown, setup ends with "The rest is in the panel" and opens no
browser: the panel's Welcome sets up a factory with a coding agent, adds a
voice key and pairs a phone ([desktop.md](desktop.md#welcome)). A factory
project needs a GitHub repository with CI; see [what it needs](factory.md#what-you-need).
Sheepdog.app provides the microphone, speaker, notifications and global
shortcut on the Mac. Keep the conversation in herdr-app's sidebar and use
Sheepdog.app for voice: [Sheepdog on your Mac](desktop.md).

## herdr-core without herdr-app, or on a Linux server

Install herdr-core first if you do not have it (the line above, from
[herdr.dev/core](https://herdr.dev/core/)). Then install the sheepdog daemon:

```sh
curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh
```

On a Linux server over SSH, run `sheepdog setup --terminal` instead. Talk from
a browser through the SSH tunnel described in
[Over SSH, with no browser](#over-ssh-with-no-browser).

The installer supports Apple silicon macOS and Linux on x86-64 or ARM64. It
offers to run `sheepdog setup` when a terminal is available; otherwise it
prints the next step. Run again over a set-up install, it upgrades without asking and
restarts a running daemon. For another platform, [build from source](#other-ways-to-install).

## Set up in your browser

`sheepdog setup` prints which herdr program (`herdr-tui` or `herdr-core`)
Sheepdog will use, and asks which one to use only when both are running
(agents in the other one will not appear in Sheepdog); the setting is
[`herdr.backend`](../CONFIG.md#herdr). Setup starts the daemon if needed,
confirms the herdr backend it connected to, and opens this page:

```text
Starting sheepdog…
sheepdog started in the background (pid 57577)
  voice page  http://127.0.0.1:7777/voice
  logs        sheepdog logs -f
Daemon herdr: herdr-tui reachable (~/.config/herdr/herdr.sock)

Set up sheepdog in your browser:

    http://127.0.0.1:7777/setup

The page opened in your browser. It works on its own: you can close this terminal.
```

Your port is 7777 unless you changed `web.port`. The last line appears only
when a browser could be opened; over SSH use the URL above, see
[Over SSH](#over-ssh-with-no-browser). The page has five steps:

1. **Models.** On a fresh install **Recommended** (Gemini Live + DeepSeek) is
   selected first; if you are starting with only a free Gemini key from
   <https://aistudio.google.com/apikey>, click **Free quick start** first, then
   paste the key. It is checked on the spot ("Valid key"), then **Save and
   start the voice**. Nothing is saved until the key passes.
2. **Checks.** The same checks as `sheepdog doctor`, with the fix next to
   each problem.
3. **Start at login.** On by default. It installs a login service (a launchd
   agent on macOS, a `systemd --user` unit on Linux) that runs the daemon, so
   sheepdog comes back after a restart or a crash. `sheepdog service uninstall`
   removes it.
4. **Pair your phone.** Optional; see [iphone-app.md](iphone-app.md).
5. **Talk to it now.** Opens the voice page. Press Connect, allow the
   microphone, and ask "what's going on?".

Over SSH, with no display, `sheepdog setup` asks the same questions in the
terminal (`sheepdog setup --terminal`); see
[Over SSH, with no browser](#over-ssh-with-no-browser) for how to talk.

## Talk

In herdr, open a pane and start an agent in it (`claude`, `codex` or `agy`;
never with an "approve everything" flag, see [safety.md](safety.md)). herdr
detects it and sheepdog follows. Then say:

- "What's going on?" It names who needs you first, then who finished.
- "Approve." It answers the approval prompt you were just told about, once
  you have said so in your own words within 30 seconds of its question
  (`supervisor.authorise_window_s`).
- "Why did the migration fail?" It reads the agent's screen and, if that is
  not enough, asks the agent itself.
- "Tell me when claude-auth is done." It remembers, and tells you.

## No agents yet? Use the demo

On step 5 of the setup page, **Try it with demo agents** starts three
scripted agents in the browser: one finishes, one asks to run the test suite
and then fails, one finishes later. It needs the key from step 1 saved
first. Or from a terminal, once setup has saved the key:

```sh
sheepdog demo
```

(Without setup: `GEMINI_API_KEY=your-key sheepdog demo`.)

It never touches herdr or real agents, runs on its own port (7778 or the next
free one) and is safe next to a running daemon. Press Connect on the page it
opens and talk. Ctrl-C ends it.

## Over SSH, with no browser

The setup page and the voice page only open on the computer sheepdog runs
on, and the voice needs a browser with a microphone, so from a server use an
SSH tunnel to your own computer:

```sh
ssh -N -L 7777:127.0.0.1:7777 you@the-server    # on your computer; use your web.port
```

Then open `http://127.0.0.1:7777/voice` (or `/setup`) in your own browser.
The tunnel may use another local port. The demo listens on 7778 or the next
free port, so forward that one too. `sheepdog open` and the end of
`sheepdog setup --terminal` print this line for your port. On Linux, the
login service (`systemd --user`) may stop when your last session ends unless
lingering is on (`loginctl enable-linger $USER`); this is a systemd setting
that sheepdog does not change.

### Setting up in the terminal

`sheepdog setup --terminal` (or `sheepdog init`) asks the same questions as the
setup page's Models step: a starting point, the voice, then the orchestrator.
The starting points are the page's cards: **Recommended** (Gemini Live and
DeepSeek), **Claude Opus 5.5** (Gemini Live and Anthropic), **Free quick
start** (Gemini for both) and **Custom**, where you pick the voice (Gemini Live
on AI Studio or Vertex AI, or GPT-Live) and the orchestrator preset yourself.
On a fresh install Enter takes Recommended; otherwise it takes the card that
matches what you saved. Keys are typed without echo, checked live, and
nothing is written until they pass. Enter keeps the default at every model and
voice question. A short run, with the key lines as you would see them (the key
you type is not shown):

```text
$ sheepdog setup --terminal
Step 1 of 3. Starting point:
  1) Recommended: DeepSeek: 92 % understood in our tests, replies in about 3 s, and costs little. Needs a DeepSeek API key (paid).
  2) Claude Opus 5.5: 92 % understood in our tests, like DeepSeek, with fewer unsupported statements. Slower (about 7 s) and costs much more. Needs an Anthropic API key (paid).
  3) Free quick start: One free key for both. Good for trying; can be slow or busy. Upgrade any time.
  4) Custom: Pick each part yourself.
choice [1]:
Starting point: Recommended (voice: Gemini Live on AI Studio, orchestrator: DeepSeek)
Gemini API key (https://aistudio.google.com/apikey):
  ok    gemini key  valid (14 models); AI Studio does not expose the quota left
Live model:
  1) gemini-3.8-live (default)
Live model [gemini-3.8-live] (Enter keeps it; a number or a name picks another):
Voices: Puck, Kore, Charon, Aoede
Voice (Enter keeps the default) [Puck]:
DeepSeek API key (https://platform.deepseek.com/api_keys):
  ok    deepseek key  valid (2 models)

Summary: You talk to gemini-3.8-live (Google AI Studio). Your agents are handled by deepseek-flash (DeepSeek). Cost: free with daily limits · pay per use
sheepdog init: wrote ~/.config/sheepdog/config.toml (0600)
sheepdog init: wrote ~/.config/sheepdog/.env (0600): DEEPSEEK_API_KEY, GEMINI_API_KEY, SHEEPDOG_BRAIN_PROVIDER, ...
```

Choose **Custom** to pick an orchestrator preset: OpenRouter, OpenAI, Ollama and
LM Studio (found on this computer; the terminal says when the server is not
running) or any OpenAI-compatible URL. The model comes from a numbered list of
what the endpoint offers, with the models that call tools first. The summary
line is the page's, and the save is the page's too, so either one can change
what the other saved. Then it offers phone access and the login service, as
before.

For scripts, `sheepdog init --non-interactive` takes each choice as a flag and
each key from the environment; see [commands.md](commands.md#flags-of-sheepdog-init).

## If something stalls

| You see | Do |
|---|---|
| The setup page does not open | Open the URL `sheepdog setup` printed, or `sheepdog setup --no-open` to print it only. |
| "rejected the key" | Copy the whole key again from AI Studio. Nothing was saved. |
| Voice page says "Setup needed" | Run `sheepdog setup` and finish step 1. |
| No microphone prompt, or "blocked" | Allow your browser under System Settings, Privacy & Security, Microphone; permission is per address ([faq.md](faq.md)). |
| Anything else | `sheepdog doctor`, then [troubleshooting.md](troubleshooting.md). |

## Update

sheepdog checks for a new release once a day (one request to
`api.github.com`, nothing personal sent; [privacy.md](privacy.md)). When there
is one, `sheepdog status` says so, and the setup and voice pages, the iPhone
app and the Mac menu bar app show an **Update** button that does the same as
`sheepdog update` below. The voice never speaks it. To update from a terminal,
run:

```sh
sheepdog update
```

It installs the new release the way you installed sheepdog (the installer's
binary, with its sha256 checked; Homebrew; or the herdr plugin), upgrades
Sheepdog.app too when Homebrew installed it, and restarts the running daemon
straight away. It asks nothing. From a source checkout it prints the steps
instead: `git pull` in your clone, then `make install`.

If you upgrade another way (`brew upgrade`, rerunning the installer), the
daemon notices within a minute that its program was replaced and restarts
into it right away; a voice session drops for a few seconds and reconnects.
Turn that off with `update.auto_restart = false` ([CONFIG.md](../CONFIG.md));
`sheepdog update` then restarts it.

`update.check = false` turns the daily check and its notices off.

A running [factory](factory.md) carries on through an update. The daemon is
away for a few seconds; agents keep working in their herdr-core terminals, and
the new daemon reads its records and GitHub again and goes on where the old one
stopped. A `sheepdog factory` report, start, stop or settings propose sent in
that gap waits up to 20 seconds for the daemon instead of failing (other
factory commands, such as status or settings, fail at once; run them again). A GitHub call the restart cuts short is either asked
for again, where repeating it is safe (a push, opening, updating or merging the
PR), or never sent twice (a CI re-run, a workflow dispatch), and the factory
moves on without it.

## Other ways to install

The installer above is the supported path. The daemon is also a plain binary:

- **Homebrew:** `brew install kccarlos/tap/sheepdog` (Apple silicon macOS
  and Linux on x86-64 or ARM64; the macOS binary is signed and notarized).
  `brew upgrade sheepdog` updates it.
- **From source** (Go, see `go.mod`): `git clone https://github.com/kccarlos/herdr-sheepdog.git`,
  then `make install` builds it and copies it to `~/.local/bin/`.
- **Release download:** each GitHub release carries
  `sheepdog_<tag>_darwin_arm64.tar.gz`, `sheepdog_<tag>_linux_amd64.tar.gz`
  and `sheepdog_<tag>_linux_arm64.tar.gz` with `checksums.txt`. Check the
  sha256, unpack, and put `sheepdog` on your PATH. The macOS binary is signed
  and notarized.
- **Sheepdog.app (Mac only):** the menu-bar app that holds the microphone,
  `brew install --cask kccarlos/tap/sheepdog-app` (signed, notarized, arm64,
  macOS 14 or newer). It talks to the daemon above, so install that too.
  `brew upgrade --cask sheepdog-app` updates it and restarts it if it was running.

Then run `sheepdog setup`. `sheepdog update` upgrades any of these in place.

Next: [pair your iPhone](iphone-app.md), [choose other models](models.md),
[use it away from home](remote-access.md).
