# Set up Sheepdog (instructions for an AI agent)

You are an AI coding agent. A person sent you this page because they want
[Sheepdog](https://github.com/kccarlos/herdr-sheepdog) set up on this computer.
Sheepdog is a daemon that watches the coding agents running in **herdr** and
lets the person talk to them by voice, from a browser, the iPhone app or a Mac
menu-bar app.

Work through the steps below yourself. Talk to the person in their own
language. Ask only the questions in step 2 (and the one follow-up step 1
names), and only when detection in step 1 did not already answer them.
Once sheepdog is installed, `sheepdog agent-guide` prints this page as it
matches the installed version: prefer that copy.

## Rules

1. **Never ask for an API key in chat, and never print one.** A key typed into
   chat goes to your model provider's logs. The person types each key in their
   own terminal with `sheepdog keys set <provider>` (step 5). You may check
   that a key *exists* and works (`sheepdog doctor --json`), never read its
   value.
2. **Do not hand-edit `~/.config/sheepdog/`.** Every choice below is a
   `sheepdog` command: they validate and keep files at mode 0600.
3. **Do not touch the person's running agents.** Never start an agent with an
   "approve everything" flag (`--dangerously-skip-permissions`, `--yolo`, …).
4. **Stop and hand over** at these steps, which only the person can do:
   typing a key, signing in to a CLI or GitHub, allowing the microphone,
   installing an iPhone app, scanning a QR code, signing in to Tailscale.
   Say exactly what to do, then wait for them to tell you it is done.
5. Supported: macOS on Apple silicon, Linux on x86-64. Windows is not: say so
   and stop.
6. When a command fails, read its output: every failed check of
   `sheepdog doctor --json` has a `fix`, often a `command`. Do not invent
   fixes.

## Step 1. Look before you ask

Run these and keep the results (each is safe and changes nothing):

```sh
uname -sm
command -v sheepdog herdr hc herdr-app brew go git gh tailscale 2>/dev/null
herdr --version 2>/dev/null
ls /Applications/Sheepdog.app ~/Applications/Sheepdog.app 2>/dev/null
sheepdog version 2>/dev/null && sheepdog status --json 2>/dev/null
```

Do not try to detect whether the person is at this computer or reaches it
over SSH: your shell is often not their session, so `$SSH_CONNECTION` and
`$DISPLAY` lie. Ask (question B).

From this decide:

| You found | It means |
|---|---|
| `herdr` on PATH | herdr-tui (the terminal herdr) is installed. |
| `hc` on PATH | herdr-core is installed. |
| `herdr-app` on PATH (macOS) | herdr-app, the Mac app on herdr-core. |
| neither `herdr` nor `hc` | No herdr yet: Sheepdog has nothing to watch. Ask question A. |
| `sheepdog status --json` exits 3 | Installed but not running: normal. |
| `sheepdog status --json` shows `"running": true` | Already set up once: skip to step 6 and only fix what doctor reports. |

Sheepdog must run on the **same computer and user account as herdr**. If the
person says they use herdr but you found none, ask whether herdr runs on
another machine or under another user before you install anything here.

## Step 2. Ask (only what step 1 did not answer)

Ask these one at a time, in this order, skipping any that step 1 answered.
Offer the choices as a short list.

**A. Which herdr do your agents run in?** (skip if exactly one was found)
- herdr-tui, the terminal herdr
- herdr-core (`hc`), with or without herdr-app on a Mac
- "I don't use herdr yet" → recommend herdr-tui (`curl -fsSL https://herdr.dev/install.sh | sh`, or `brew install herdr`; releases at <https://github.com/herdrdev/herdr/releases>), install it only if they say yes. They can also try Sheepdog with no herdr at all: `sheepdog demo` (step 7).

If both are installed, ask which one: Sheepdog follows only one.

**B. Are you sitting at this computer, or reaching it over SSH?**
- at this computer, with a screen and a browser → **desktop**
- over SSH from another computer → **remote**

The two answers give the path used below:

| herdr | desktop | remote |
|---|---|---|
| herdr-tui | **path T** | **path S** |
| herdr-core, Mac with herdr-app | **path M** | **path S** |
| herdr-core, no herdr-app | **path S** (it uses the terminal setup) | **path S** |

**C. Which models?** Explain in one line each and let them pick:
- **Free quick start** — one free Google Gemini key for everything. Good to
  try; can be slow when busy. (card `free`)
- **Recommended** — Gemini voice plus DeepSeek for the thinking: faster and
  better, costs a little; needs a free Gemini key and a paid DeepSeek key.
  (card `recommended`)
- **Claude Opus 5.5** — Gemini voice plus Anthropic: fewest wrong statements,
  slower, costs much more; needs a Gemini key and an Anthropic key. (card `opus`)
- **Something else** (GPT-Live voice, OpenRouter, OpenAI, Ollama, LM Studio,
  Vertex AI) → they choose it on the setup page's **Custom** card in step 5.

If unsure, recommend **Free quick start**: they can switch later with
`sheepdog setup`.

**D. How do you want to talk?** (one or more)
- in a browser (path S: the browser on their own computer, through an SSH tunnel; nothing to install)
- on an iPhone or iPad (TestFlight app; needs phone access, step 5)
- on this Mac with a menu-bar app (only path M: Sheepdog.app)

"Later" for the iPhone counts as yes: phone access is easiest to turn on
during the key step, and it lets nobody in until a phone is paired.

**E. Only if they chose iPhone:** will you use it away from home?
Yes → Tailscale on the computer and the phone (step 6).

Do not ask about the factory, prompts, voices, languages, aliases or any other
setting. Those come later, if the person asks.

## Step 3. Install the sheepdog program

Skip if `sheepdog version` already worked.

- **herdr-tui 0.9.4 or newer (path T, and path S with herdr-tui):**
  ```sh
  herdr plugin install kccarlos/herdr-sheepdog
  ```
- **herdr-core (path M, and path S with herdr-core):**
  ```sh
  curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh | sh
  ```
  Run it with no terminal input (as you will): it installs, verifies the
  sha256 and prints `Next: sheepdog setup`. It does not run setup for you
  (you will, in step 6).
- **Path M, if they want Sheepdog.app:**
  `brew install --cask kccarlos/tap/sheepdog-app`

Both install to `~/.local/bin`. If `sheepdog` is then not found, ask before
adding `export PATH="$HOME/.local/bin:$PATH"` to the profile their login shell
reads: `~/.zprofile` for zsh (macOS default), `~/.profile` for bash
(`~/.bash_profile` instead if that file exists). On Ubuntu and Debian an
existing `~/.profile` already adds `~/.local/bin` when that folder exists, so
a new login is enough; if there is no `~/.profile`, create it with the line. Use `~/.local/bin/sheepdog` in the meantime.

Check: `sheepdog version` prints a version, and a fresh login shell finds it
too (the person runs commands in their own shell, not yours):
`env -i HOME="$HOME" bash -lc 'command -v sheepdog'` (use `zsh -lc` for zsh).
If that prints nothing, `~/.local/bin` is not on their PATH even if your
shell finds it. Always check it: a `curl … | sh`
that fails half-way can still exit 0. Do not redirect the installer's input
(`</dev/null` after `sh` empties the pipe).

## Step 4. Start herdr

Sheepdog follows herdr once it is **running**. Ask the person to start it
where their work lives if it is not running: `herdr` (path T), herdr-app or
`hc server start` (path M), `hc server start` or `herdr` in a tmux/screen
session (path S). You can go on while it is not running: setup still saves
everything, and the daemon connects when herdr starts.

## Step 5. Keys: the person types them

You do not type keys. For the models from question C, ask the person to run,
in **their own terminal** (not through you), one command per key:

| Card | Keys |
|---|---|
| `free` | `sheepdog keys set gemini` |
| `recommended` | `sheepdog keys set gemini`, then `sheepdog keys set deepseek` |
| `opus` | `sheepdog keys set gemini`, then `sheepdog keys set anthropic` |

Each prints where to get the key, takes it without showing it, checks it
with the provider and saves it only if it works. Where to get keys: Gemini
<https://aistudio.google.com/apikey> (free), DeepSeek
<https://platform.deepseek.com/api_keys>, Anthropic
<https://console.anthropic.com/settings/keys>. Wait until they tell you each
one said `Saved`.

If they chose **Something else** in question C, or simply prefer a page, ask
them instead to run `sheepdog setup` (desktop: it opens the setup page) or
`sheepdog setup --terminal` (over SSH) and to choose there. Then run step 6's
command without `--card`: it keeps their models and applies the rest.

Do not run `sheepdog keys set` or `sheepdog setup` without
`--non-interactive` yourself: with no terminal for the person they stop with
`no terminal`, having saved nothing.

## Step 6. Run setup yourself, then check

Run, with the answers from step 2:

```sh
sheepdog setup --non-interactive --card <free|recommended|opus> \
  --herdr <herdr|hc> --phone-access <on|off> --service on
```

- `--herdr`: `herdr` for herdr-tui, `hc` for herdr-core (question A). Pin it
  even when only one is installed: with neither running, `auto` looks for
  herdr-tui first.
- `--phone-access on` if they chose the iPhone (now or later), else `off`.
  It lets nobody in until a phone is paired.
- `--service on`: start at login. On Linux it needs a `systemd --user`
  session; where there is none (containers, `su`/`sudo` shells, no logind)
  setup says start at login is not available, leaves nothing half-installed,
  starts the daemon anyway and exits 1. Tell the person the daemon then runs
  until the computer restarts. On path S, tell them a user service stops when
  they log out unless they run `loginctl enable-linger $USER` (a systemd
  setting that may need an administrator).

It writes the models from the saved keys, installs the herdr-app panel when
herdr-app is there (path M), and starts or restarts the daemon. A missing key
stops it with `sheepdog keys set …`: back to step 5. Run it again any time;
without `--card` it keeps the models.

Then check:

```sh
sheepdog doctor --json
```

It prints `{"ok": …, "checks": [...]}` and exits 1 when anything failed.
Each check has `name`, `status` (`ok`, `warn`, `fail`, `skip`), `detail`,
and when not ok: `fix`, often `command` (the command that fixes it),
`person` (true when only the person can do it: a key, a sign-in, starting
herdr) and `caused_by` (another failed check: fix that one first, this one
follows). Work through the `fail` checks:

- `caused_by` set: skip it, fix the check it names.
- `person` true: ask the person to run `command` (for a key:
  `sheepdog keys set …` in their terminal), then run doctor again.
- otherwise run `command` yourself, or follow `fix`.
- `herdr-tui` / `herdr-core` not reachable: herdr is not running (step 4).
- `push` relay unreachable: only iPhone notifications; not a blocker.

Read `warn` too: `bind` warns when phones were paired but phone access is
off, with the command that turns it on.

Then, if they chose the iPhone, when they are ready for it:
1. They install TestFlight, then the app: <https://testflight.apple.com/join/bjCaFYgK>.
2. They run `sheepdog pair` in their own terminal (the QR code must be seen
   by them, and the code works once for 10 minutes; do not print or copy
   the pairing link yourself) and scan it in the app.
3. Away from home: they install Tailscale on the computer and the phone,
   sign in to the same account on both, then run `sheepdog pair` again.

Run `sheepdog doctor --json` again until no `fail` matters for their
choices, and `sheepdog status --json` shows `"running": true` and no
`voice.problem`.

## Step 7. First words

- **Browser on this computer:** `sheepdog open` opens the voice page. They
  press **Connect**, allow the microphone, and say "what's going on?".
- **Over SSH:** on *their own* computer they run
  `ssh -N -L 7777:127.0.0.1:7777 <user>@<server>` and open
  `http://127.0.0.1:7777/voice`. `sheepdog open` on the server prints this line.
- **iPhone:** tap the orb.
- **No agents yet:** `sheepdog demo` starts three scripted agents on port 7778
  (or the next free port; it needs the saved Gemini key) and opens the page;
  Ctrl-C ends it. Over SSH it cannot open a page: the person also forwards
  that port (`-L 7778:127.0.0.1:7778`) and opens `http://127.0.0.1:7778`.

Tell them what they can say: "what's going on?", "approve" (only after they
were told about the question), "why did the tests fail?", "tell me when X is
done".

## Report

End with a short summary: what you installed, what they chose, the
`sheepdog doctor --json` checks that are still not `ok` and why that is fine (or what
they still need to do), and where to look next:
[troubleshooting](https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/troubleshooting.md).

## Not part of first-time setup

The **factory** (unattended plan, build, review and merge on a GitHub repo) is
a separate setup. Offer it only if the person asks; then follow
[factory.md](https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/factory.md):
it needs herdr-core, `gh` signed in, a signed-in agent CLI and a PR CI
workflow, and `sheepdog factory doctor <repo>` checks all of it.
