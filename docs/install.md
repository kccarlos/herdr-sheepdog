# Install, update and uninstall

**Let your coding agent install Sheepdog. Update and remove it with one command.**

Needs: a Mac with Apple silicon, or Linux on x86-64 or ARM64 (no Windows), and
[herdr](#first-herdr). Sheepdog.app needs macOS 14 or later. First time? Follow
[Quick start](quick-start.md).

## Ask your coding agent

Paste this line into Claude Code, Codex or another coding agent on the
computer:

```text
Set up Sheepdog on this computer for me: https://sheepdog.top/docs/agent-setup.md
```

It installs Sheepdog and asks you a few questions. If you want a voice, you type
each API key in your own terminal, so it never sees them ([what it follows](agent-setup.md)).
If herdr is missing, it offers to install it too.

## First: herdr

Sheepdog looks after the coding agents that herdr runs:
[herdr-tui](https://github.com/herdrdev/herdr) (the terminal) or herdr-app (the
desktop app, on herdr-core). If both run, `sheepdog setup` asks which to use
([`herdr.backend`](config.md#herdr)). [Which agents work](quick-start.md#which-agents-work).

By hand: herdr-app from [herdr.dev/download](https://herdr.dev/download/), or
herdr-tui:

```sh
curl -fsSL https://herdr.dev/install.sh | sh
herdr
```

<details>
<summary>Homebrew, the herdr-app install line and herdr-core</summary>

herdr-tui with Homebrew: `brew install herdr`.

herdr-app, which sets up herdr-core if you do not have it:

```sh
curl -fsSL https://releases.herdr.dev/app/install.sh | sh
```

herdr-core alone, for a server ([herdr.dev/core](https://herdr.dev/core/)):

```sh
curl -fsSL https://releases.herdr.dev/core/install.sh | sh
```

</details>

## Install by hand

The one-line installer, for Mac and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh
```

It checks the download's sha256, puts `sheepdog` in `~/.local/bin` and, on a
first install, offers `sheepdog setup`. Run again, it upgrades and restarts the
daemon.

<details>
<summary>Installer variables, the herdr plugin and Homebrew</summary>

You can set these before `sh`:

| Variable | Does |
|---|---|
| `SHEEPDOG_VERSION=v0.2.26` | Install that release instead of the newest |
| `SHEEPDOG_INSTALL_DIR=/some/dir` | Install there instead of `~/.local/bin` |
| `SHEEPDOG_NO_SETUP=1` | Do not offer to run setup |

With herdr-tui 0.9.4 or later, the plugin:

```sh
herdr plugin install kccarlos/herdr-sheepdog
sheepdog setup
```

It downloads and checks the same program (or, where there is no release for your
computer, builds it with [Go](https://go.dev/dl/)).

Homebrew (the Mac program is signed and notarized):

```sh
brew install kccarlos/tap/sheepdog
sheepdog setup
```

Homebrew asks once whether to trust it; answer `y`.

If `sheepdog` is not found, add `export PATH="$HOME/.local/bin:$PATH"` to your
shell profile and open a new terminal.

</details>

## Sheepdog.app (Mac)

The menu-bar app gives a Mac the microphone, the speaker, notifications and a
global shortcut ([mac.md](mac.md)). It needs the `sheepdog` program too.

```sh
brew install --cask kccarlos/tap/sheepdog-app
```

Open **Sheepdog** from Applications; the microphone prompt comes the first time
you press **Talk** or hold Option+Space.

## The herdr-app panel

`sheepdog setup` adds the panel to herdr-app's sidebar, offers the Sheepdog
layout and can add a shortcut (`Cmd+Shift+S`, on Linux `Ctrl+Shift+S`).
[Details](mac-details.md#adding-and-updating-the-panel).

### Updating the panel

It updates with the program, unless you changed its files or added it another
way ([when it does not](mac-details.md#adding-and-updating-the-panel)).

### Other ways to add the panel

From [herdr.dev/mods](https://herdr.dev/mods/), through a coding agent or
[by hand](mac-details.md#adding-the-panel-without-setup).

If Sheepdog isn't installed yet, the panel says so and helps:
[Adding the panel without setup](mac-details.md#adding-the-panel-without-setup).

## Other ways

- **Release download:** each [GitHub release](https://github.com/kccarlos/herdr-sheepdog/releases)
  has `sheepdog_<tag>_darwin_arm64.tar.gz`, `sheepdog_<tag>_linux_amd64.tar.gz`
  and `sheepdog_<tag>_linux_arm64.tar.gz` with `checksums.txt`. Check the
  sha256, unpack, and put `sheepdog` on your PATH.
- **From source,** with Go (the version is in `go.mod`):
  `git clone https://github.com/kccarlos/herdr-sheepdog.git`, then
  `make install`.

Then run `sheepdog setup`.

## On a server over SSH

```sh
sheepdog setup --terminal
```

It asks for a starting point: Enter keeps **No voice for now**, which needs no
key. The other choices ask for their [models](models.md) and keys (typed without
echo and checked). Then it offers phone access and, where this login can have
one, the login service. For scripts:
[`sheepdog init --non-interactive`](commands.md#flags-of-sheepdog-init).

The voice and setup pages open only on the server itself, so to use them from your
computer forward the port (your `web.port`):

```sh
ssh -N -L 7777:127.0.0.1:7777 you@the-server    # on your computer
```

Then open `http://127.0.0.1:7777/voice` there ([browser.md](browser.md)). Setup
prints this line when voice is on. Without voice, an AI assistant connects from
the terminal: `sheepdog connect claude`. To change things on `/factory` too, run
`sheepdog pair --browser here` on the server and open its link in that browser. The demo uses 7778 or the next free port.

With the default answers, Sheepdog runs at the end, as a login service. Without a
systemd user session (a container, an `su` shell) setup does not offer one and
starts Sheepdog in the background.
On Linux such a service stops when you log out, and after a restart it waits
until you log in, unless lingering is on. Setup asks before it turns that on
(`loginctl enable-linger $USER`); undo it with `loginctl disable-linger $USER`.
Where it cannot, setup says so and names the command. `sheepdog doctor` warns
when lingering is off.

## Update

```sh
sheepdog update
```

Or the **Update** button on the setup and voice pages, the iPhone app and the Mac
menu bar. It updates the way you installed (and Sheepdog.app when Homebrew
installed it), then restarts; from a source checkout it prints the steps. A
running [factory](factory.md#updates-while-it-runs) carries on. The iPhone app
updates through TestFlight. `brew upgrade --cask kccarlos/tap/sheepdog-app` updates only
Sheepdog.app. From a source checkout: `git pull`, then `make install`. What changed: [CHANGELOG](../CHANGELOG.md).

Sheepdog checks once a day ([what it sends](privacy.md#the-daily-update-check));
`update.check = false` stops that. If you upgrade another way, the daemon
restarts itself within a minute, unless `update.auto_restart = false`
([config.md](config.md#update)).

## Uninstall

```sh
sheepdog uninstall
```

It stops the daemon and removes the login service, the link and the herdr-app
panel, layout and shortcut that setup added (files you changed stay), then asks
before deleting your config, keys and data. `--yes` deletes them without asking,
`--keep-data` keeps them, and `--dry-run` only shows what would go. Its last lines say how to remove the program itself (for example
`brew uninstall kccarlos/tap/sheepdog` or `herdr plugin uninstall kccarlos.sheepdog`). Then:

- Sheepdog.app: `brew uninstall --cask kccarlos/tap/sheepdog-app` (`--zap` for its
  preferences too).
- The phone: Settings, your computer's row, **Connection**, **Remove**. This also
  deletes the Mac password [Show screen](show-screen.md) saved.

To delete only the data: [privacy.md](privacy.md#delete-your-data).
