# Install, update and uninstall

**Every way to install Sheepdog, keep it up to date, and remove it completely.**

Needs: a Mac with Apple silicon, or Linux on x86-64 or ARM64 (Windows is not
supported), and [herdr](#first-herdr). The Mac app, Sheepdog.app, needs
macOS 14 or later.

Most people should follow [Quick start](quick-start.md), which uses the first
two ways below. This page lists them all.

## First: herdr

Sheepdog looks after the coding agents that herdr runs, so install herdr first.
Use one of these:

- **[herdr-tui](https://github.com/herdrdev/herdr)**, the terminal herdr:

  ```sh
  curl -fsSL https://herdr.dev/install.sh | sh
  herdr
  ```

  `brew install herdr` works too.
- **herdr-app**, the desktop app, which runs on herdr-core. Download it from
  [herdr.dev/download](https://herdr.dev/download/), or run its install line,
  which sets up herdr-core if you do not have it:

  ```sh
  curl -fsSL https://releases.herdr.dev/app/install.sh | sh
  ```
- **herdr-core** on its own, for a server or without the app
  ([herdr.dev/core](https://herdr.dev/core/)):

  ```sh
  curl -fsSL https://releases.herdr.dev/core/install.sh | sh
  ```

If both herdr-tui and herdr-core are running, `sheepdog setup` asks which one
to use. The setting is [`herdr.backend`](config.md#herdr).

## Ask your coding agent

Paste this line into Claude Code, Codex or another coding agent on the
computer:

```text
Set up Sheepdog on this computer for me: https://kccarlos.github.io/herdr-sheepdog/docs/agent-setup.md
```

It installs Sheepdog with the installer below, asks you a few questions, and
has you type each API key in your own terminal, so it never sees them. What it
follows is [agent-setup.md](agent-setup.md).

## The one-line installer

```sh
curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh
```

It downloads the newest release for your computer, checks its sha256, and puts
`sheepdog` in `~/.local/bin`. On a first install, with a terminal, it asks
whether to run `sheepdog setup` now; otherwise it prints the next step. Run
again over an install that is set up, it upgrades without asking and restarts
a running daemon. If `~/.local/bin` is not on your PATH, it prints the line to
add to your shell profile.

You can set these before `sh`:

| Variable | Does |
|---|---|
| `SHEEPDOG_VERSION=v0.1.38` | Install that release instead of the newest |
| `SHEEPDOG_INSTALL_DIR=/some/dir` | Install there instead of `~/.local/bin` |
| `SHEEPDOG_NO_SETUP=1` | Do not offer to run setup |

## The herdr-tui plugin

With herdr-tui 0.9.4 or later:

```sh
herdr plugin install kccarlos/herdr-sheepdog
sheepdog setup
```

herdr-tui shows the build step before it runs it. The build step downloads the
`sheepdog` program for your computer, checks its sha256 and links it into
`~/.local/bin`; herdr-tui then prints:

```text
Installed kccarlos.sheepdog from kccarlos/herdr-sheepdog.
```

If `sheepdog` is then not found, `~/.local/bin` is not on your PATH: add
`export PATH="$HOME/.local/bin:$PATH"` to your shell profile and open a new
terminal. If there is no release for your computer, the plugin builds from
source and needs [Go](https://go.dev/dl/); without Go it stops and says so.

## Homebrew

```sh
brew install kccarlos/tap/sheepdog
sheepdog setup
```

For Apple silicon Macs and Linux on x86-64 or ARM64. The macOS program is signed
and notarized.

## Sheepdog.app (Mac)

Sheepdog.app is the menu-bar app that gives a Mac the microphone, the speaker,
notifications and a global shortcut ([mac.md](mac.md)). It talks to the
`sheepdog` program, so install that too.

```sh
brew install --cask kccarlos/tap/sheepdog-app
```

It is signed and notarized, and needs an Apple silicon Mac with macOS 14 or
later. Open **Sheepdog** from Applications. The microphone prompt appears the
first time you press **Talk** or hold Option+Space.

## The herdr-app panel

The panel puts Sheepdog's conversation in herdr-app's sidebar
([mac.md](mac.md)). Run `sheepdog setup` after herdr-app is installed. It
installs or updates the panel, offers the Sheepdog layout and switches herdr-app
to it, and can add a keyboard shortcut (`Cmd+Shift+S` on macOS, `Ctrl+Shift+S`
on Linux) that focuses the panel. It never replaces a shortcut you already have
unless you confirm.

The layout is herdr-app's usual window with the panel docked on the right.
Setup builds it from herdr-app's own window, so it keeps herdr-app's current
look. If you say no, or keep your own layout, choose **Sheepdog** in herdr-app's
command palette (herdr-app 0.1.18 or later) to open the panel as a window. The
panel is checked on herdr-app 0.1.21; 0.1.12 cannot load it.

When herdr-app is running and shows the panel, setup ends with "Done. The rest
is in the panel." and opens no browser. The panel's Welcome then helps you add
a voice key, pair a phone and start a factory project
([mac.md](mac.md#welcome)).

### Updating the panel

The panel comes with the `sheepdog` program. After an update, the
daemon swaps in the new panel and layout, and herdr-app reloads the panel
without a restart. It does this only for a panel that setup installed and that
you have not changed. Turn it off with `panel.auto_update = false`
([config.md](config.md#panel)). If you changed a panel file, or installed the
panel another way, Sheepdog leaves it alone: the panel then says "A newer panel
is available", with a button that runs `sheepdog setup`.

### Other ways to add the panel

The panel is listed on
[herdr.dev/mods](https://herdr.dev/mods/), and you can ask a coding agent to
add it:

```text
Read ~/.config/herdr-app/AGENTS.md, then add this mod: https://github.com/kccarlos/herdr-sheepdog
```

If Sheepdog isn't installed on the computer yet, the panel says so. **Set up
with an agent** opens Claude Code, Codex or Antigravity CLI in a new space (press
**change** to pick another one you have) with the line from
[Ask your coding agent](#ask-your-coding-agent). **Install Sheepdog** runs the
one-line installer in a new space instead. Without a coding agent it offers to install
Claude Code. Nothing is installed until you press a button.

Or copy it by hand from a copy of this repository, then let setup build the
layout:

```sh
HERDR_APP_HOME="${HERDR_APP_HOME:-$HOME/.config/herdr-app}"
mkdir -p "$HERDR_APP_HOME/mods"
cp -R mods/sheepdog "$HERDR_APP_HOME/mods/"
herdr-app check "$HERDR_APP_HOME/mods/sheepdog"
sheepdog setup
```

A panel added these ways is not updated by the daemon until you run
`sheepdog setup`, which hands its updates, and the layout, to Sheepdog.

## Other ways

- **Release download:** each [GitHub release](https://github.com/kccarlos/herdr-sheepdog/releases)
  has `sheepdog_<tag>_darwin_arm64.tar.gz`, `sheepdog_<tag>_linux_amd64.tar.gz`
  and `sheepdog_<tag>_linux_arm64.tar.gz` with `checksums.txt`. Check the
  sha256, unpack, and put `sheepdog` on your PATH.
- **From source,** with Go (the version is in `go.mod`):
  `git clone https://github.com/kccarlos/herdr-sheepdog.git`, then
  `make install` builds it and copies it to `~/.local/bin/`.

Then run `sheepdog setup`.

## On a server over SSH

The setup page and the voice page open only on the computer Sheepdog runs on.
On a server with no browser, set up in the terminal:

```sh
sheepdog setup --terminal
```

It asks the same questions as the setup page: a starting point, the voice, then
the orchestrator ([models.md](models.md)). Keys are typed without echo, checked
on the spot, and nothing is written until they pass. Then it offers phone access
and the login service. For scripts, `sheepdog init --non-interactive` takes each
choice as a flag and each key from the environment
([commands.md](commands.md#flags-of-sheepdog-init)).

To talk, forward the port to your own computer with an SSH tunnel:

```sh
ssh -N -L 7777:127.0.0.1:7777 you@the-server    # on your computer; use your web.port
```

Then open `http://127.0.0.1:7777/voice` in your own browser
([browser.md](browser.md)). `sheepdog open` and the end of
`sheepdog setup --terminal` print this line for your port. The demo listens on
7778 or the next free port, so forward that one too if you use it.

On Linux, the login service (`systemd --user`) may stop when your last session
ends unless lingering is on (`loginctl enable-linger $USER`). Sheepdog does not
change this setting; `sheepdog doctor` warns when it is off.

## Update

Sheepdog checks for a new release once a day: one request to `api.github.com`,
with nothing personal sent ([privacy.md](privacy.md#the-daily-update-check)).
When there is one, `sheepdog status` says so, and the setup and voice pages, the
iPhone app and the Mac menu bar show an **Update** button. The voice never
speaks it. The button does the same as:

```sh
sheepdog update
```

It installs the new release the way you installed Sheepdog (the installer's
program with its sha256 checked, Homebrew, or the herdr plugin), upgrades
Sheepdog.app too when Homebrew installed it, and restarts the daemon straight
away. It asks nothing. From a source checkout it prints the steps instead:
`git pull` in your copy, then `make install`.

If you upgrade another way (`brew upgrade sheepdog`, the installer again), the
daemon notices within a minute that its program was replaced and restarts into
it; a voice session drops for a few seconds and reconnects. Turn that off with
`update.auto_restart = false` ([config.md](config.md#update)); `update.check =
false` turns the daily check and its notices off.

`brew upgrade --cask sheepdog-app` updates Sheepdog.app on its own. The iPhone
app updates through TestFlight. A running [factory](factory.md) carries on
through an update ([how](factory.md#updates-while-it-runs)).

## Uninstall

1. **Remove Sheepdog from the computer:**

   ```sh
   sheepdog uninstall
   ```

   It stops the daemon, removes the login service, the `~/.local/bin/sheepdog`
   link and the herdr-app panel, layout and shortcut that setup added (files
   you changed are kept), then asks before deleting your config and keys
   (`~/.config/sheepdog`) and your data (`~/.local/share/sheepdog`).
   `--dry-run` shows what it would remove, `--keep-data` keeps your config and
   data, and `--yes` deletes them without asking. Its last lines say how to
   remove the program itself, for example `brew uninstall sheepdog`, and, for
   the plugin, `herdr plugin uninstall kccarlos.sheepdog`. Run those yourself.
2. **Remove Sheepdog.app,** if you installed it:

   ```sh
   brew uninstall --cask sheepdog-app
   ```

   Add `--zap` to remove its preferences too.
3. **Remove the computer** from the iPhone or iPad app: Settings, your
   computer's row, **Connection**, **Remove**. This also deletes the Mac
   password that [Show screen](show-screen.md) saved for it. To delete only that
   password and stay paired, use **Forget password** on the computer's Screen
   sign-in page. Then delete the app if you no longer want it.

To delete only what Sheepdog stored, and keep it installed, see
[privacy.md](privacy.md#delete-your-data).
