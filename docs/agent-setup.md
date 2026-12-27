# Set up Sheepdog (instructions for an AI agent)

You are an AI coding agent. A person sent you this page because they want
[Sheepdog](https://github.com/kccarlos/herdr-sheepdog) set up on this computer.
Sheepdog is a daemon that watches the coding agents running in **herdr** and
lets the person answer them with a click or talk to them by voice: in a browser,
in the iPhone app, or on a Mac in herdr-app's Sheepdog panel with Sheepdog.app.
A voice needs an API key; the rest needs none.

Do the steps below yourself. Talk to the person in their own language. Ask
only the questions in step 2, and only those step 1 did not answer. Once
sheepdog is installed, `sheepdog agent-guide` prints this page as it matches
the installed version: prefer that copy.

**Which version.** Install the release this page belongs to, so the program
and this page agree. That release, the tag used in step 3, is:
- the line under the title, on the website's copy
  (`https://sheepdog.top/docs/agent-setup.md`, rebuilt
  from the newest release); or
- the tag in the address you read this page from,
  `…/herdr-sheepdog/TAG/docs/agent-setup.md`, for example `v0.2.26`.

If neither names one (a branch such as `main`), install the latest release.
(The herdr-tui plugin and the Sheepdog.app cask are not pinned: they install
the latest release.)

There are two parts. **Part 1** (steps 1-7) sets up Sheepdog, with or without a voice. **Part 2**, the
factory, is separate: offer it once, after part 1 (see Report), and start it
only if the person says yes.

## Rules

1. **Never see a key.** Do not ask for an API key in chat, never print one,
   never read the env file, and never pipe a key into a command. A key in
   your context goes to your model provider's logs. The person types each key
   in their own terminal with `sheepdog keys set` (step 5). Never export a
   key into your shell, nor ask the person to. Never run
   `sheepdog keys set` with `--stdin`: that flag is for the person's own
   scripts, not for you.
2. **Do not hand-edit `~/.config/sheepdog/`.** Every choice below is a
   `sheepdog` command: they check what they save and keep files at mode 0600.
3. **Do not touch the person's running agents.** Never start an agent with an
   "approve everything" flag (`--dangerously-skip-permissions`, `--yolo`, …).
4. **Hand over** what only the person can do: typing a key, signing in to a
   CLI or GitHub, allowing the microphone, installing an iPhone app, scanning
   a QR code, signing in to Tailscale, answering a factory question. Say
   exactly what to do, then wait until they tell you it is done.
5. Supported: macOS on Apple silicon (`Darwin arm64`), Linux x86-64
   (`x86_64`) and Linux ARM64 (`aarch64`, from v0.1.37). Intel Macs
   (`Darwin x86_64`) and Windows are not: say so and stop. A terminal running
   under Rosetta on Apple silicon reports `x86_64`: on a Mac, if
   `sysctl -n sysctl.proc_translated` prints `1`, it is Apple silicon.
6. When a command fails, read its output: every failed check of
   `sheepdog doctor --json` has a `fix`, often a `command`. Do not invent
   fixes.
7. **Never turn on phone access.** Never pass `--phone-access` and never answer
   a prompt that offers it: it opens sheepdog to the network and restarts it,
   so only the person decides. They turn it on when they pair a phone (step 6).
   Doctor may name `--phone-access on` as a `person` fix: give it to them,
   never run it.
8. **Never connect an AI personal assistant.** Give the person the command
   `sheepdog connect claude` (or the assistant they use) to run in their own
   terminal; never run it, and never ask for, read or repeat its link: whoever
   has the link can connect their own assistant to this computer.

## Step 1. Look before you ask

Run these and keep the results (each changes nothing):

```sh
uname -sm
command -v sheepdog herdr hc herdr-app brew git gh tailscale 2>/dev/null
ls -d /Applications/Sheepdog.app ~/Applications/Sheepdog.app /Applications/Herdr.app ~/Applications/Herdr.app 2>/dev/null
sheepdog version 2>/dev/null && sheepdog status --json 2>/dev/null
```

Do not try to detect whether the person sits at this computer or reaches it
over SSH: your shell is often not their session, so `$SSH_CONNECTION` and
`$DISPLAY` mislead. Ask (question B).

| You found | It means |
|---|---|
| `herdr` on PATH | herdr-tui (the terminal herdr) is installed. |
| `hc` on PATH | herdr-core is installed. |
| `herdr-app` on PATH, or `Herdr.app` in `/Applications` or `~/Applications` (macOS) | herdr-app, the desktop app on herdr-core (Mac or Linux). It runs on herdr-core, so `hc` next to it is the same install: do not ask. |
| neither `herdr`, `hc` nor `herdr-app` | No herdr yet: Sheepdog has nothing to watch. Ask question A. |
| `sheepdog status --json` exits 3 | Installed but not running: normal. |
| `sheepdog status --json` shows `"running": true` | Set up before: go to step 6 and fix only what doctor reports. |

Sheepdog must run on the **same computer and user account as herdr**. If the
person uses herdr but you found none, ask whether it runs on another machine
or under another user before you install anything here.

## Step 2. Ask (only what step 1 did not answer)

One question at a time, in this order. Offer the choices as a short list.

**A. Which herdr do your agents run in?** (skip if one was found; herdr-app with `hc` is one, herdr-app)
- herdr-app, the desktop app on herdr-core (Mac or Linux desktop)
- herdr-core (`hc`) without the app, for example on a server
- herdr-tui, the terminal herdr
- "I don't use herdr yet": recommend herdr-app if this computer has a screen
  (<https://herdr.dev/download/>), else herdr-core
  (<https://herdr.dev/core/>). herdr-tui (`brew install herdr`, or the
  installer at <https://herdr.dev>) only if they ask for a terminal herdr.
  Install it only if they say yes.

If `herdr` (herdr-tui) is installed next to herdr-app or `hc`, ask which one:
Sheepdog follows one.

**B. Are you sitting at this computer, or reaching it over SSH?**

| herdr | at this computer | over SSH |
|---|---|---|
| herdr-app on a Mac | **path M** | **path S** |
| herdr-app on a Linux desktop | **path L** | **path S** |
| herdr-tui | **path T** | **path S** |
| herdr-core, no herdr-app | **path S** | **path S** |

**C. Do you want to talk to Sheepdog now, and with which models?** One line each;
let them pick. The default is the first; to try the voice suggest the free trial,
for daily use the next two equally:
- **No voice for now** (card `none`, the default): no key. They see their agents
  and answer them with a click, and can add a voice later.
- **Free trial** (card `free`): one free Google Gemini key.
  To try Sheepdog, not for daily or confidential work: Google may use what they
  send, including their agents' screens, and people may read it.
- **DeepSeek** (card `recommended`): for daily use. Under $1 per
  100 questions. Company in China. A paid DeepSeek key and a Gemini key.
- **Claude Sonnet 5.6** (card `opus`, its older name): for daily use.
  About $3 per 100 questions. Company in the US. A paid Anthropic key and a
  Gemini key.
- **Something else** (GPT-Live voice, OpenRouter, OpenAI, Ollama, Vertex AI):
  they choose it themselves with `sheepdog setup` (step 5).

Some of these companies may use what they send:
[the comparison](models.md#starting-points-on-the-setup-page) has the details.
If unsure, use **No voice for now**: they can switch later.

**D. Where do you want to use Sheepdog?** (one or more)
- in a browser: on this computer, or over SSH in the browser of their own computer
- on an iPhone or iPad (the TestFlight app; the person turns phone access on
  when they pair, step 6)
- on an Android phone, in its browser (there is no app; the person turns phone
  access on when they pair, step 6)
- on this Mac in herdr-app (path M only: Sheepdog.app, or the panel)

On a Linux desktop, herdr-app's panel cannot start the voice yet: talking
is a phone or the voice page in a browser.

**E. Only if they chose a phone:** will you use it away from home? Yes
means Tailscale on the computer and the phone (step 6).

Do not ask about the factory, prompts, voices or any other setting here.

## Step 3. Install

Skip if `sheepdog version` worked.

- **herdr-tui:** `herdr plugin install kccarlos/herdr-sheepdog` (not pinned: it
  installs the latest release; then prefer `sheepdog agent-guide`)
- **herdr-app or herdr-core (Mac or Linux):** set `TAG` to the tag from
  "Which version" (`v0.2.26` below is an example):
  ```sh
  TAG=v0.2.26
  curl -fsSL https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/$TAG/scripts/install.sh | SHEEPDOG_VERSION=$TAG SHEEPDOG_NO_SETUP=1 sh
  ```
  With no tag (see "Which version"), use `main` for `$TAG` in the path only and leave
  out `SHEEPDOG_VERSION=$TAG`: the installer then takes the latest release.
  `SHEEPDOG_NO_SETUP=1` stops the installer from asking to run an interactive
  `sheepdog setup`. Do not redirect its input (`</dev/null` after `sh` empties
  the pipe). On an architecture without a build it stops and says so (Rules, 5).
  **Check it worked:** a tag that does not exist makes `curl` fetch a 404 page
  and `sh` run it, which exits 0 and installs nothing. Run
  `~/.local/bin/sheepdog version`: it must print the tag's number
  (`0.2.26` for `v0.2.26`). If it fails or prints another version, stop
  and tell the person (that tag may not exist).
- **Path M:** also `brew install --cask kccarlos/tap/sheepdog-app`
  (Sheepdog.app: the Mac's microphone, and the place to answer factory
  questions on this Mac).

Both install to `~/.local/bin`. Check that a fresh login shell finds
`sheepdog` (the person runs commands in their own shell, not yours):
`env -i HOME="$HOME" bash -lc 'command -v sheepdog'` (`zsh -lc` for zsh).
If it prints nothing, ask before adding
`export PATH="$HOME/.local/bin:$PATH"` to the profile their login shell reads
(`~/.zprofile` for zsh, `~/.profile` for bash). Use `~/.local/bin/sheepdog`
meanwhile.

## Step 4. herdr running

Sheepdog follows herdr once it is **running**. If it is not, ask the person to
start it where their work lives: herdr-app or `hc server start` (paths M and L),
`herdr` (path T), `hc server start` or `herdr` in a tmux session (path S).
You can go on meanwhile: the daemon connects when herdr starts.

## Step 5. Keys: the person types them

Ask the person to run, in **their own terminal** (not through you), one
command per key of the card from question C:

| Card | Keys |
|---|---|
| `none` | no key: go to step 6 |
| `free` | `sheepdog keys set gemini` |
| `recommended` | `sheepdog keys set gemini`, then `sheepdog keys set deepseek` |
| `opus` | `sheepdog keys set gemini`, then `sheepdog keys set anthropic` |

Each prints where to get the key, takes it without showing it, checks it with
the provider and saves it only when it works. Wait until they tell you each one
said it was saved.

On **path M** they can instead press **Add a key** on Welcome in herdr-app's
Sheepdog panel: it opens a tab that asks for the key.

For **Something else**, ask them to run `sheepdog setup` themselves (it opens
the setup page; over SSH it asks in the terminal) and choose there. Then run
step 6 without `--card`: it keeps their models.

Do not run `sheepdog keys set` yourself, nor `sheepdog setup` or
`sheepdog init` without `--non-interactive`. With no terminal for the person,
`keys set` and `init` stop and save nothing, and so does `setup` over SSH, on
Linux without a display or with `--terminal`; elsewhere `setup` starts the
daemon and opens the setup page.

## Step 6. Set up, then check

Run, with the answers from step 2:

```sh
sheepdog setup --non-interactive --card none --herdr hc --service on
```

- `--card`: `none`, `free`, `recommended` or `opus` (question C). Leave it out to keep
  the models already saved; with nothing saved and no key yet, it picks `none`.
  If Sheepdog already runs with a voice, `none` turns that voice off: ask first.
  To add a voice later: step 5 for the key, then this command with its card.
- `--herdr`: `hc` for herdr-core and herdr-app, `herdr` for herdr-tui (question A).
- `--service on`: start at login. On Linux it needs a systemd user session;
  without one (a container, an `su` shell) it says so, installs nothing,
  starts the daemon anyway and exits 1: tell the person the daemon then runs
  until the computer restarts. Over SSH, a user service stops at logout unless
  `loginctl enable-linger $USER` is on (it may need an administrator).

If the person saved a test key on purpose with `--skip-validate` (a test
machine), add `--skip-validate` here too, or a rejected key stops the
models it writes; it changes no model.

It writes the models from the saved keys (or keeps them), installs the
herdr-app panel when herdr-app is there, and starts the daemon. A missing key
it needs stops it, even with models kept, and names the
`sheepdog keys set` command: back to step 5 (doctor reports a rejected key). Rerunning it restarts a running
daemon, which ends a voice conversation in progress: tell the person first.
Leave out `--service` to keep it as it is. Phone access is not part of this
command: it stays as it was (off on a new install).

Then check:

```sh
sheepdog doctor --json
```

It prints `{"ok": …, "checks": [...]}` and exits 1 when a check failed. Each
check has `name`, `status` (`ok`, `warn`, `fail`, `skip`) and `detail`;
a `warn` or `fail` also has `fix`, `command` (what fixes it, when one
command does), `person` (true when only the person can: a key, a sign-in,
starting herdr) and `caused_by` (another failed check; fix that one first).
Work through the failures:

- `caused_by` set: skip it and fix the check it names.
- `person` true: ask the person to run `command` in their own terminal (or
  follow `fix`), then run doctor again.
- otherwise run `command` yourself, or follow `fix`.

Read the `warn` checks too. Run doctor again until no `fail` matters for
their choices and `sheepdog status --json` shows `"running": true`.

If they chose a phone, when they are ready:
1. iPhone or iPad: they install the app from TestFlight: <https://testflight.apple.com/join/bjCaFYgK>.
   Android: nothing to install.
2. The person, not you, turns on phone access and shows the code. On path M
   they press **Show a code** in herdr-app's Sheepdog panel, which first asks
   them to turn phone access on (it opens sheepdog to the network and restarts
   it). Everywhere else (a Linux desktop, SSH, herdr-tui) they run, in their
   own terminal, `sheepdog pair`: while phone access is off they choose a phone
   (2; Enter is this computer's browser), then it asks whether to turn phone
   access on, restarts sheepdog on a yes and shows the code. Give them this command;
   never run it or answer its question. They scan the code in the app (the phone's camera works too: its page has the app's link). On Android they scan it
   with the camera, open the link and accept the browser's warning about Sheepdog's own
   certificate. The code
   works once, for 10 minutes; never print or copy it yourself.
3. Away from home: Tailscale on the computer and the phone, signed in to the
   same account, then pair again.

## Step 7. First words

- **Path M:** in herdr-app's Sheepdog panel, or Sheepdog.app in the menu bar.
- **Path L (Linux desktop):** the panel cannot start the voice. Use a browser
  (next) or the iPhone.
- **A browser on this computer:** `sheepdog open` opens the voice page. They
  press **Talk**, allow the microphone and say "what's going on?".
- **Over SSH:** on *their own* computer they run
  `ssh -N -L 7777:127.0.0.1:7777 user@server` (their own user and server) and open
  `http://127.0.0.1:7777/voice` there. (Use the daemon's port if it is not 7777:
  `sheepdog status --json` shows its URL.)
- **iPhone:** tap the orb.
- **Android:** in the page they paired, press **Talk** and allow the microphone.
- **No agents yet:** `sheepdog demo` starts three scripted agents and opens
  a page, with or without a key; Ctrl-C ends it.

With card `none` there is nothing to say yet: they open the same page or app, and
click the answer when an agent's question shows there.

Things to say: "what's going on?", "why did the tests fail?", "tell me when
it is done".

## Report

End with a short summary: what you installed, what they chose, the doctor
checks that are still not `ok` and why that is fine (or what they still need
to do), and where to look next:
[troubleshooting](https://sheepdog.top/docs/troubleshooting/).
If they ask who does what or who approves, answer from
[How it works](https://sheepdog.top/docs/how-it-works/).

If they chose the iPhone or iPad and this computer is a Mac with Apple silicon
and macOS 14 or later, tell them about **Show screen**: the app can show and
control this Mac's screen once they turn on Screen Sharing (System Settings,
General, Sharing, Screen Sharing). They turn it on themselves; do not change
the Mac's sharing settings. Details:
[Show screen](https://sheepdog.top/docs/show-screen/).

Then say once that Claude, ChatGPT, Grok, Gemini or Meta Muse can check on their
agents and hand over plans, which wait for their Start: they run
`sheepdog connect` in their own terminal (rule 8). Details:
[AI personal assistants](https://sheepdog.top/docs/assistants/).

Then offer the factory once: if they work in a git repository with a GitHub
remote, say that it (Part 2) can build work there unattended and ask whether
they want it. Do not start it unless they say yes.

## Part 2: the factory (when they say yes)

The factory plans, builds, reviews and merges work on a GitHub repository
while the person is away. It needs:

- herdr-core (`hc`) or herdr-app, not herdr-tui;
- a local git repository with a GitHub remote, `gh` signed in with push
  access, and a pull-request CI workflow on the default branch;
- a coding agent CLI the factory can start (Claude Code, Codex or Antigravity
  CLI), installed and signed in.

Run `sheepdog factory --skill` and follow it. In short: check the folder
with `sheepdog factory doctor --json` in the repository (the same fields as
above; do only the fixes the person agrees to), ask the person for the goal in one sentence, and start
it with `sheepdog factory start`. Details:
[factory](https://sheepdog.top/docs/factory/).

On path M, the panel's Welcome has **Build something**, **Set up with an
agent**: it opens an agent in a new space with this same skill.

**Questions and settings need the person.** A factory question (a gate, a
merge, a setting change proposed with `sheepdog factory settings propose`)
is answered only by the person, never by you and never from a terminal:

- on a Mac: Sheepdog.app (**Answer…** on the panel's card), or `/factory`
  in a browser paired with a code from Sheepdog.app's **Pair browser…**;
- on an iPhone or iPad: the question card in the app;
- anywhere, by live voice: while a voice session is live, Sheepdog reads
  open questions and the person says the option (or, for an ordinary question
  such as starting the plan and with an orchestrator other than Gemini, an OK
  in their own words).

On Linux with no phone, that means live voice: over SSH, the voice page
through the tunnel of step 7. They can watch `/factory` through the same
tunnel, but a browser cannot be paired there today, so they answer by voice.
Tell the person which of these they will use before the factory starts.
