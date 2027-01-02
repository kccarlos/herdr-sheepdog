# Privacy

**What stays on your computer, what leaves it, and what the project never collects.**

sheepdog is open-source software that runs on your computer, and the Sheepdog
iPhone app is its remote control. **The app collects nothing.**
There is no account, no analytics, no advertising and no tracking, in the app
or in the daemon. The project's optional **push relay** forwards phone
notifications to Apple (see "Phone notifications"). It cannot read them.
Nothing else is sent to the project or its author, unless you connect an
AI personal assistant, such as Claude Duet: what it asks and gets passes
through a gateway that reads it in passing and stores no questions, answers, plans or files.
Its code is [open source](../gateway/README.md); it is not end-to-end encrypted.
This page is the privacy policy of the Sheepdog iPhone and iPad app and of the
sheepdog daemon. Questions: kccarlos.opensource@gmail.com.

**In short.** Your voice, what you say, your agents' screens and the photos you
attach go from the app to *your own* computer, over TLS. Your computer passes
your voice, words and screens to the AI services you set up there with your own
API keys, and the coding agent you send a photo to passes it to its own AI
service. The developer never sees them.

The checks on the setup page and in `sheepdog doctor` also use the network: they
test your keys with their providers, and whether the push relay answers.
`sheepdog doctor` also opens the Gemini Live voice once, without sound or words,
and asks the gateway for AI personal assistants whether it answers, without an id
or a name; the setup page does that only for a gateway of your own.

## What goes to which provider

| Data | Goes to | Why |
|---|---|---|
| Your microphone audio | The **voice provider** you chose (Google Gemini Live or OpenAI GPT-Live), through the daemon with your own API key | So the voice can hear you |
| Your microphone audio in a [voice call](#voice-calls) to an agent, only after you agreed to voice calls | The maker of that agent's program (Google, for Antigravity), through the program on your computer and your own account with it. Not the voice provider | So you can talk to the agent itself |
| What you said (text), agent screens, session records, command output | The **orchestrator provider** you chose (Google Gemini, DeepSeek, Anthropic, or your OpenAI-compatible endpoint) | So it can answer and act |
| The daemon's briefings to the voice (short summaries of agent events, with the name of another computer when the agent runs there) | The voice provider | So the voice can tell you the news |
| A phone notification: which agent needs you and what it asks (of a change to a file its name and how many lines, never the lines), which one failed and why, or which one finished and with what result; or who sent a plan and for which folder's name, never the plan's words; or what a project needs, or that it is ready | Encrypted, through sheepdog's push relay to Apple's push service (APNs); or straight to APNs with your own key (`push.mode = "apns"`) | The lock-screen notification |
| This computer's name (on a Mac often your first name); each agent's name (its folder and kind, or your name for it from `[aliases]`), its state and since when; the folder names of every open space and every factory project, also those without an agent, whether a factory project runs there, and an id made from the folder's path (it does not show the path, but someone who guesses the path can check the guess); and what kind of thing waits for you (an agent's question or approval, a factory decision or a factory approval), in which folder, and where to answer it. Only if you [add Sheepdog to Claude Code](commands.md#ask-from-claude-code) or a program like it, and only when it asks. Any user of this computer can ask | That program, and its AI provider under your own account | So it can tell you what your agents are doing |
| The same as in the row above, for an AI personal assistant that you connected. Only after you connect it yourself, through the gateway in [`assistants.gateway_url`](config.md#assistants) | The gateway at that address, which reads what passes through it in passing and stores no questions, answers, plans or files, and then the company of the AI personal assistant under your own account | So it can tell you what your agents are doing |
| How a plan is going that such a program [handed over](commands.md#hand-over-a-plan): whether it waits, was declined, started, is done or ended; for a factory project the number of tasks at each step, each task's title and step, and its pull request link; for a single agent its state. Only when it asks. An AI personal assistant that you connected gets the same for its own plans | The same program, and its AI provider; for an AI personal assistant the gateway, which also reads the plan itself in passing on its way to you, and the company of the AI personal assistant | So it can tell you how far the plan is |
| The words of a plan you started: its title, text and "done when" lines | The coding agent or factory you chose, and its AI provider under your own account | So it can do the work. Before you press **Start**, Sheepdog does not pass the waiting plan on. The screen of the agent that wrote it can still show the plan, and agent screens go to your orchestrator provider (above) |
| The name of a GitHub repository, when you press **Start** on a plan that names one which is not on this computer | GitHub (`github.com`), through `git` over HTTPS without signing in | To clone it into your project folder |
| Factory task briefs, repository code, and diffs (when you run the [factory](factory.md)) | Your installed coding CLIs (`claude`, `codex`, `agy`) and their AI providers, under your own accounts | To plan, implement, and review tasks |
| The name of a GitHub repository and of the branch an agent is on, when the agent stops and when you open it, if `gh` is signed in on that computer | GitHub (`github.com`), through your own `gh` under your own account | To show how its pull request is doing |
| Factory branches, pull requests, CI queries, and squash merges (when you run the [factory](factory.md)) | GitHub (`github.com`), through `git` and `gh` under your own account | To open, test, and merge pull requests |

Each provider handles that data under its own terms; read them. A local Ollama
orchestrator keeps screens and text on your machine.

**With a free Gemini key,** Google may use what you send and the answers to
improve its products, and people may read it. Google asks you not to send
sensitive, confidential or personal information on the free quota. With the
**Free trial** that covers your voice and your agents' screens. With
another orchestrator and a free Gemini key it still covers what the Gemini
voice hears and is told. [Google's Gemini API terms](https://aistudio.google.com/docs/terms)
say what changes with billing turned on, and in the EEA, Switzerland and the UK.

With the **Anthropic** orchestrator, each call sends Anthropic the
orchestrator's instructions, its tool list, the recent conversation (your
words as text, what the assistant said, agent events) and the screen excerpts,
session records and command output it read, plus your API key in the
`x-api-key` header. When Anthropic's safety classifiers decline a request,
Anthropic's server-side fallback (on by default, `anthropic.fallbacks`) sends
the same request to another Claude model inside Anthropic. Nothing else goes
to Anthropic: the voice audio never does. Your API keys are used only to call those providers. They are never
logged, and the setup page never shows a saved key again.

## AI services

The app itself talks to no AI service. In real use, the sheepdog daemon on
your computer does, with the API keys you put in its configuration. **The app
asks you first.** Before the first real voice session or typed line, a screen
names the services your computer uses (read from the daemon, with a generic list
when it has not said). It says that the developer of sheepdog never sees your
voice, typed lines, photos or screens, that a push relay forwards notifications it
cannot read (what it does see is under "Phone notifications" below), and what an
AI personal assistant gets if you connect one, who runs the gateway in between and
what that gateway keeps ([AI personal assistants](#ai-personal-assistants)). It
has **Agree** and **Learn more** (this page). Nothing is sent until you tap
Agree. The answer is kept on the phone and asked again if the text changes in
a way that matters. The demo uses no AI service and never asks.

| Service | What it receives | Chosen by |
|---|---|---|
| The **voice service**: Google Gemini Live or OpenAI GPT-Live | Your microphone audio, and short briefings about agent events | You, in the daemon's config |
| The **orchestrator**: DeepSeek, Google Gemini, Anthropic, an OpenAI-compatible service, or a local model (Ollama) | What you said as text, the agents' screens, session records and command output the orchestrator reads | You, in the daemon's config |

A photo you attach in the app goes to your computer and is stored there (see
"What is stored on your computer"); the coding agent you send it to receives
the file path, reads the photo and passes it to its own AI service. The demo uses no AI service and sends nothing.

These services act under your own account and your own terms with them; the
developer of sheepdog is not a party and cannot see the data. Choose providers
whose terms you accept; a local model keeps the text on your machine. Each
provider is expected to give the data the protection its own policy
promises: read it, especially for free-tier keys.

## Voice calls

You can talk to an agent whose program has a voice of its own, such as Antigravity. The app and
the web page ask you before the first call, and nobody is called before you press **Agree**.
Your daemon keeps that you agreed, when, and the id of the device. During a call:

- Your microphone goes to your computer as always, from there to the agent's own program instead of
  the voice service, and through your own Antigravity account to Google, under that account's terms
  and limits. Your voice provider gets nothing of it.
- Antigravity takes your approvals by voice. If you say yes, it may run a command, and Sheepdog does not
  check it.
- Sheepdog stores no sound and no words of the call. Its event log notes when a call began and ended and
  why, how much sound passed, and which device asked. Antigravity keeps the conversation in its own chat
  on your computer, which Sheepdog shows you, and which your orchestrator reads when you ask about that agent.

Turning off **Voice calls** in Settings ends a call that is on and allows no new one.

## Withdraw your consent

- **Stop the AI sharing:** disconnect the app (Settings, remove the computer)
  or stop the daemon (`sheepdog stop`); nothing is sent while either is off.
  To cut a provider off, remove its key from `~/.config/sheepdog/.env`.
- **Remove the phone:** delete the computer in the app's Settings (this
  deletes its keys from the keychain, the banner's file and the Secure Enclave), or delete the
  app. Delete the phone from the daemon with the device list on the setup page
  or `sheepdog data clear --all`.
- **Withdraw inside the app:** Settings, Privacy, turn off **Send to AI
  services**. A running voice session ends, and while the switch is off the app
  starts no voice session and sends no typed line. Turning it back on, or Agree
  on the screen the app then shows, is the way back.

## The daily update check

Once a day (and shortly after the daemon starts, if the last check is older
than a day) the daemon sends one request to `api.github.com` asking for the
latest release of sheepdog, to tell you when a new version exists. The
request carries nothing about you, your agents or your setup beyond what any
web request carries (your IP address, and a generic user agent). The answer
is cached in `~/.local/share/sheepdog/update-check.json`. Turn it off with
`update.check = false` ([config.md](config.md)); `sheepdog update` makes
the same request when you run it, then downloads the release from github.com
(or runs Homebrew or herdr, which download it).

## What is stored on your computer

Everything is in two directories you own; `data_dir` moves the second.

| Path | What it holds | Kept |
|---|---|---|
| `~/.config/sheepdog/config.toml` | Your settings (mode 0600). | Until you delete it. |
| `~/.config/sheepdog/.env` | Your API keys (mode 0600). | Until you delete it. |
| `~/.config/sheepdog/prompts/` | Your prompt overrides, if any. | Until you delete it. |
| `~/.local/share/sheepdog/events/YYYY-MM-DD.jsonl` | The event log: every event of the daemon, including **transcripts of what you said**, the voice's and the orchestrator's answers, and agent screen excerpts. | 14 days (`events.retention_days`). |
| `~/.local/share/sheepdog/brain/` | The orchestrator's transcripts and the requests it sent to its model; they include what you said, with secrets masked (`sheepdog redact-logs` masks older files in place). | `events.retention_days`, deleted with the event log. |
| `~/.local/share/sheepdog/cards.jsonl` | Cards the orchestrator showed on your screen (`show` tool): markdown notes, agent cards, terminal excerpts and approval prompt snapshots. | `events.retention_days`, deleted with the event log. |
| `~/.local/share/sheepdog/notes.jsonl` | Notes the orchestrator wrote about your agents. | Until you delete it. |
| `~/.local/share/sheepdog/state.json` | The agent table, aliases, pending questions, your runtime settings, and the messages that wait for an agent with **Send when done**, word for word (mode 0600). | Overwritten as it changes; a message that waits goes when it is sent or deleted, or its agent ends. |
| `~/.local/share/sheepdog/edit.key` | 32 random bytes that key the names of the changes agents ask about, so that an open question is known again after a restart (mode 0600). | Until you delete it: the daemon then makes a new one, and open questions about a change ask again. |
| `~/.local/share/sheepdog/agent_marks.json` | With the original herdr: per terminal, how many turns it finished, the last one you looked at, and whether you pinned it. No text from your sessions. | Each terminal's entry goes when the terminal closes. |
| `~/.local/share/sheepdog/space_mutes.json` | The spaces you muted notifications for: the folder path, when, until when, and from which of your devices. No text from your sessions. | Until the mute ends, you turn it off, or the folder is gone. |
| `~/.local/share/sheepdog/agent_rows.json` | The agents you put away or put off: the terminal, the turn or question it was about, and when it comes back. No text from your sessions. | Until the agent is back in its list, or its terminal closes. |
| `~/.local/share/sheepdog/projects/<id>/project.json` | Your [projects](data.md): what you and the agents wrote in them, with the name of the device that each answer and each message to a thread came from, and when a result was ready that you opened, which the app and the web page tell your daemon (mode 0600). Over the network only your paired devices get it. Programs on this computer, your agents too, can read it from the daemon without pairing. The project's own agents are sent it without the device names. | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/ended_agents.json` | The Claude Code and Codex agents that ended, so that you can open them again: the program's session id, which program, the agent's name (which can come from the title the program gave its session), its folder, when it ended and whether it ran in a phone shell (mode 0600). Nothing of the conversation. It goes to your paired devices only. | The last 20, for 14 days; one goes when you open it again. |
| `~/.local/share/sheepdog/wrapups.json` | Wrap-up commands you saved per project folder from the iPhone app: label, shell command and folder path. | Until you delete a command in the app or run `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/attachments/` | Photos and files you attach in the iPhone app. They are stored on your computer; the agent gets their path in your prompt and reads the file. | 7 days. |
| `~/.local/share/sheepdog/devices.json` | Your paired phones and browsers: their names, kinds, public keys and when each was last seen. No secret. | Until you delete it or revoke a device on the setup page. |
| `~/.local/share/sheepdog/tls/` | This computer's id, its own TLS certificate and key, and when `web.tailscale_https = true` the cached Tailscale certificate and key (`tsnet.crt`, `tsnet.key`). | Until you delete it. |
| `~/.local/share/sheepdog/plans.json` | Plans that Claude Code or an AI personal assistant handed over: title, text, "done when" lines, the list of files it needs, folder, who sent it, and what became of it (mode 0600). | 90 days after a plan ended or you started or declined it; one nobody starts ends after 14 days. |
| `~/.local/share/sheepdog/plan-files/` | Files that a paired device added to such a plan, or that the AI personal assistant sent for its own plan (mode 0600; stored under a neutral name such as `1-file-1.md`). They stay on this computer; after you press **Start**, the agent gets their paths, and the names your assistant gave them, and passes what it reads to its own AI service. A photo can hold when and where it was taken; the "Photos and files" row under ["The iPhone app"](#the-iphone-app) says when that is kept. `plans.json` keeps their names, sizes and SHA-256. | Until the plan is declined or expires, or for 7 days after you started it. |
| `~/.local/share/sheepdog/assistants.json`, `tls/gateway_key` | The AI personal assistants you connected (a name, an id and since when) and the open sign-in, and the key that proves this computer to the gateway (both mode 0600). | Until you delete them. |
| `~/.local/share/sheepdog/push_devices.json` | Your phones' notification tokens, each phone's notification encryption key and choices, and the ids of the questions it still has to hear of. No text. | Until a phone unregisters. |
| `~/.local/share/sheepdog/push_activities.json`, `push_activity_starts.json` | For the Live Activity: each phone's token for the banner now on its Lock Screen, and the token that lets Sheepdog start one (mode 0600). | The first at most 8 hours, the second until the app withdraws it; both go when the phone's registration ends. |
| `~/.local/share/sheepdog/logs/sheepdog.log` | The runtime log, with secrets redacted. | Rotated at 10 MB, 3 old files. |
| `~/.local/share/sheepdog/logs/stdio.log` | What a background daemon printed outside its log; normally empty. | Until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/env-file.json` | The path of the env file the last daemon loaded its keys from, and whether it had them. No path if they came from the environment, and never a value. | Until you delete it. |
| `~/.local/share/sheepdog/sheepdog.pid` | The running daemon's pid, URL and version. | While it runs. |
| `~/.local/share/sheepdog/update-check.json`, `update-notice.json`, `update-restart.json` | The last answer of the daily update check, when a command last printed the update notice, and the last automatic restart after an upgrade. No personal data. | Until you delete them. |
| `~/.local/share/sheepdog/factory/projects/<id>/state.json`, `log.jsonl` | For each started [factory](factory.md) project: the project record, settings, tasks, commit sequence, SHA-256 hashes of per-run tokens (`state.json`, mode 0600), and the append-only engine step log (`log.jsonl`, mode 0600). Plain run tokens stay only in each run's environment. | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/trust-written.json` | The project folders that the factory itself marked as trusted in Claude Code's record (mode 0600). | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/worktrees/<task>-<attempt>/` | Git worktrees created from the fresh remote base for each factory task attempt, where workers edit and commit. | Until task cleanup removes a clean worktree, `sheepdog data clear --all`, or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/briefs/<task>.md` | Task brief and outcomes markdown written for worker handoffs (mode 0600). | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/reports/<task>-r<n>.md` | Findings and notes from each accepted review round (mode 0600, in a mode 0700 directory; reviewer CLIs may also leave `*.draft.md` scratch files under your umask). | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/proofs.json` | Verified owner proof records minted for paired-device taps and live voice answers to gated factory asks (`proof_id`, `ask_id`, `option`, `input_kind`, `device_id`, `answered_at`; mode 0600, never spoken words). | 24 hours (expired entries are ignored in memory and pruned on disk on the next proof mint), or until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/factory/pool-cooldowns.json` | Per-candidate quota cooldown reset timestamps recorded when a factory run hits a provider usage limit (mode 0600). | Pruned on disk on the next quota-limit write after expiry, or until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/factory/codex-home/` | Shared `CODEX_HOME` directory for factory Codex runs (symlink to your `~/.codex/auth.json` plus Codex's own session and log files). | Until you delete it or run `sheepdog data clear --all`. |
| `<repo>/.git/config` (`sheepdog.projectId`) | The project id written to local git config by `sheepdog factory start` so moving or renaming the checkout keeps the same project. | Until you unset `sheepdog.projectId` in the repo. |
| `<git-dir>/sheepdog-proofs/<head>-<n>.log` | Combined proof-command output logs written inside the worktree's git directory when a factory worker runs `sheepdog factory report ready` (mode 0600). | Until the worktree's git directory is pruned or deleted. |

(Source of truth: [data.md](data.md), "What sheepdog stores".)

## Phone notifications

Apple delivers a notification only when it is sent with the Apple key of
the team that published the app, and that key cannot be shared. So by
default (`push.mode = "relay"`) your daemon sends notifications through
sheepdog's push relay, a small stateless service on Cloudflare
([relay/README.md](../relay/README.md)) that holds the key and passes
each notification on to Apple.

Before a notification leaves your computer, the daemon encrypts its
content (the agent's name, the sentence, the question's options) with a
key that only your phone has: the daemon makes a fresh 32-byte key for
each phone when it registers and hands it over on the authenticated
connection to your daemon. The phone decrypts it.

| The relay sees | The relay never sees |
|---|---|
| Your phone's push token (sealed into a relay token the daemon keeps), your daemon's IP address, when a notification is sent, its size, and its kind (approval, blocked, failed, done, idle, a paired device, a connected assistant, a plan, with the plan's random id, a project). For the lock-screen Live Activity while the app is away: its push token, the token that lets your daemon start it, that the voice is not listening, whether a voice session stands behind it, and how many agents are waiting, working and done | The title, the agent's name, the text, the options, a waiting agent's question, your screens or anything you said |

The relay keeps no database and logs only how many requests it answered
and with which status. Apple sees what any push service sees: the token,
the timing and the encrypted payload.

Each notification also says, encrypted, how many agents need you, for the number
on the app's icon. The phone keeps one number, a time and the computer's id for each
computer, with no names.

If you choose **Wait a little, or until I leave** in the app, the daemon asks your
computer, only while a notification waits, whether its screen is unlocked and was
used in the last minutes. The answer stays in memory on your computer: it is not
logged, not kept and not sent to anyone.

You can avoid the shared relay: run your own copy of it on your own
Cloudflare account, or build the app under your own Apple team and set
`push.mode = "apns"` so the daemon talks to Apple directly
([Notifications](phone.md#notifications)). `push.mode = "off"`
sends nothing.

The web app's notifications are made by your browser from the open page. They use
no push service and no relay.

The web app opens the camera only when you press **Scan the code**, to read the
pairing code. The pictures stay in the page: none is sent or kept.

## AI personal assistants

An AI personal assistant, such as Claude Duet, reaches your
computer through a gateway on Cloudflare. The Sheepdog project operates the
shared one. Your computer opens a link to it only while you connect an AI
personal assistant or have one connected. To turn this off altogether, set
[`assistants.gateway_url = ""`](config.md#assistants).

**Unlike the push relay, this is not end-to-end encrypted: whoever runs the
gateway, and Cloudflare, can read what passes through it for the moment it
passes.** That is what the AI personal assistant asks, the plans it sends, the files it
sends for its own plan, and what your computer answers, with a plan's task titles and pull request links
([the rows about AI personal assistants](#what-goes-to-which-provider)). The gateway
passes them on and stores or logs none of them. Its
[code is open source](https://github.com/kccarlos/herdr-sheepdog/tree/main/gateway),
so anyone can check. What it does store is small:

| The gateway stores | Until |
|---|---|
| This computer's name (on a Mac often your first name) and its id, which AI personal assistant you connected and when, and the sign-in records, with tokens only as hashes | You disconnect, or the connection is unused for 90 days |
| An open sign-in, and counts for its limits | They expire: minutes to a day, then deleted within about a day |
| For each file that may be sent: its size, a hash of its one-time link and when that ends. Not its name, and not the plan | At once when the link is used. An unused link works for 15 minutes; this is deleted within about a day after |

**Deleted is not gone at once:** Cloudflare can restore these records for
another 30 days. They never held a question, a plan, an answer or a file.

When an AI personal assistant may send files for its plan, the plan with the files' names, the answer
with a one-time link for each, and then the files themselves pass through the gateway. It can read them
in passing and stores none of them.

If the gateway is down when you disconnect, your computer refuses it
at once, and the gateway deletes the records when it answers again. Its log
holds the kind of request, the result and, for a failed sign-in, a fixed reason:
no name, id or address. It uses your IP address to limit tries and does not
store it. Cloudflare, which runs the gateway's servers, can see the IP addresses
that call it and the web addresses they ask for, which hold your computer's id.
What the AI personal assistant keeps is up to its company and your account there.

## Delete your data

| To delete | Run |
|---|---|
| The event log and transcripts now | `sheepdog stop`, then `sheepdog data clear --events` |
| Mask secrets in existing orchestrator transcripts and request logs (without deleting them) | `sheepdog stop`, then `sheepdog redact-logs` |
| Everything under the data directory (config and keys stay) | `sheepdog stop`, then `sheepdog data clear --all` |
| Everything, including config and keys | `sheepdog uninstall` (asks before each directory) |

`data clear` and `uninstall` ask first. For
[herdr-tui](https://github.com/herdrdev/herdr), deleting the plugin is
`herdr plugin uninstall kccarlos.sheepdog`.

## The Mac client

The herdr-app panel and Sheepdog.app are local clients of the daemon on the
same Mac. They use its loopback address and do not connect to another
computer. The panel reads the conversation and sends the text and answers you
choose; it never opens the microphone. Sheepdog.app sends your microphone
audio to the daemon and plays the voice's audio from it, so the same rows in
"What goes to which provider" apply. Its notifications are made locally by
macOS; they do not use Apple's push service or the sheepdog relay.

## The iPhone app

The app has no server of its own and collects nothing. It talks to the
sheepdog daemon you pair it with, and to Apple for push notifications (these
reach it through the push relay above unless you chose otherwise). No
analytics or tracking code is in it, and it loads no web content.

**The connection.** Pairing scans a code from `sheepdog pair` that holds your
computer's address and the fingerprint of its self-signed TLS certificate. The
app then connects over TLS and accepts only a certificate with that
fingerprint, and it signs in with a key held in the phone's Secure Enclave
([SECURITY.md](../SECURITY.md)). It refuses plain HTTP to any
address except the phone itself (used in development). Because iOS cannot
check a pinned self-signed certificate on a home or Tailscale IP address, the
app turns off iOS's own certificate check (`NSAllowsArbitraryLoads`) and
relies on that pin.

| Permission | Why | When asked |
|---|---|---|
| Microphone | Your voice goes to your daemon, which passes it to the voice service you chose ("AI services"), or in a call to the agent's own program ("Voice calls"). | When a voice session starts |
| Speech recognition | Demo only: your spoken questions are recognised on the phone, on-device; nothing is sent anywhere. | When the demo starts, on devices that support it |
| Camera | To scan the pairing QR code, and to take a photo you attach for an agent. A photo goes to the sheepdog daemon on your own computer, and the coding agent you send it to passes it to its own AI service. Nothing is recorded in the background. | When you tap Scan pairing code or the camera in the attach menu |
| Photos and files | You pick photos or a file to attach, or to add to a plan, through the system picker; the app sees only what you pick, and has no access to your library. It goes to your computer (for an agent on another paired computer, to that one), and the coding agent you send it to passes it to its own AI service. A picked photo is made into a new JPEG first, without the time and place it was taken. One exception: when a plan's list names the exact file by its checksum, a JPEG, PNG, GIF or WebP photo goes unchanged, with its time and place; the plan's page says so next to **Add**. What you pick with **File** goes unchanged. The web page cannot tell a photo from a file, so on a plan it makes every JPEG new, with the same exception, and sends every other file, other pictures too, unchanged. | When you tap attach, or **Add** on a plan |
| Local network | To reach the daemon on your Wi-Fi or Tailscale, and to show your Mac's screen. | On the first connection |
| Face ID | To open the Mac password you saved for Show screen. | When you start Show screen with a saved password |
| Notifications | Alerts that an agent needs you, failed or finished, sent by your daemon. The app gives your daemon its **push token** and receives the key that encrypts the alerts' content; the daemon keeps both in `push_devices.json`. | Once, after the app connects to a daemon that can send notifications (never in the demo, never for a daemon that cannot send them) |

**Words not sent yet.** What you type to an agent, your comments on its changes
and New agent's first prompt are kept on the phone, so that they are still there
when iOS has ended the app. They are in one small file that iOS keeps unreadable
while the phone is locked with a passcode, and they are left out of backups.
Words are deleted when you send or empty them, when you remove their computer,
and 14 days after you last changed them (at the app's next start or save). The
demo keeps nothing.

**Without a connection.** So that you can read and write while your computer cannot be
reached, the app keeps three things on the phone:

- messages to an agent that have not gone yet, until they have gone or you delete them;
- the last 100 messages of the chats of the 20 agents you opened last, without pictures and
  at most 5 MB in all;
- each computer's list of agents as it was last seen, with what each was working on.

Chats and lists are deleted after 14 days. All three are unreadable while the phone is locked
with a passcode, are left out of backups, and are deleted when you remove the computer.
Messages go only to your computer, and only while the app is open. In a browser, waiting
messages are in the tab's own storage until they have gone or you close the tab.

**Live Activity.** While a voice session runs, the lock screen and Dynamic
Island show whether the voice is listening and how many agents are waiting,
working and done. Your daemon updates it, through the push relay when the
app is away (the relay sees the counts and the Live Activity's push token, as
the table in "Phone notifications" says). It ends with the session. Without a
session, your daemon can start it when an agent waits and the app is closed: the
app gives your current computer a token for that, unless you turn off **Show on
the Lock Screen when an agent waits** in Settings, Notifications. The agents'
names and questions are encrypted for your phone here too. Once the phone has
been unlocked after a restart, the banner shows up to three agents' names and
their questions on the Lock Screen, also while the phone is locked and the app
is closed: anyone who sees the screen can read them. Turn that switch off to
keep them away.

**New agent's model.** The model you pick or type on **New agent** goes to your
daemon, which starts the agent with it and notes it in its event log. The app
and the web page remember the last one for each kind of agent, on that device only.

**What is left of your Claude subscription.** When **New agent** is open with Claude
Code picked, when you open **Usage**, or when you run `sheepdog usage`, your daemon starts the Claude Code on your computer for a few seconds,
and Claude Code itself asks Anthropic, with its own sign-in, how much of your
subscription is left. Sheepdog never reads that sign-in and asks Anthropic nothing
itself. No model runs, and it uses none of your subscription. The numbers go to your
phone or web page only: the daemon keeps them in memory for 5 minutes and does not
write them to its log or give them to the voice or the orchestrator. It never asks
while none of these is open. (A project asks too before it starts an agent, so as not to
use up what is left.)

**What is left of your Codex plan.** For the same places your daemon does not run
Codex and asks nobody. It reads the end of the newest session records that Codex keeps
on your computer (`~/.codex/sessions`, or below `CODEX_HOME`) and takes only the limits
that Codex noted there and when. The numbers go to your phone or web page only;
nothing of the records is kept or logged.

**What is left of your Antigravity plan.** Only when you open **Usage** or run
`sheepdog usage`, and only when CodexBar is installed on your computer: your daemon runs
`codexbar usage --provider antigravity --json` for a few seconds, and CodexBar itself asks
with Antigravity's own sign-in. Sheepdog takes only the limits from its answer, not the
account it names, and treats the numbers as Claude's.

**Earlier conversations.** When you open that list, and when you open a conversation from
it, your daemon looks through the session records that Claude Code and Codex keep on your
computer (`~/.claude/projects` and `~/.codex/sessions`, or where you moved them). Your phone
or web page gets, for at most 30 of them, the title or the first line you wrote, masked for
secrets, with the folder, the program, its session id and the time. It goes to your paired
devices only, never to the voice, the orchestrator or an assistant, and nothing of it is
kept or logged.

The live agent window and the phone shell send your keystrokes to the daemon
and show the pane's screen. The daemon passes them through without storing
them: its event log records only that a window or shell opened and closed
(which pane, which folder, how long, how many bytes), never what was typed or
shown. The **Chat** of an agent and its last message are read from the agent's own
session record when you look, masked for secrets, and sent only to your paired
device; so are the pictures it holds or names by their path, unmasked, and how full the agent's
context is. What a Claude Code agent left running comes from the same record: what each command or
sub-agent is for, the last lines a command printed and the answer a sub-agent gave, masked for
secrets. Nothing of it is kept or logged. Programs on that computer itself can ask the daemon for all
of this without pairing. To make links of the files that a reply
names, the app and the web page send those names back to that computer, which says which
are files in the agent's folder; nothing of this is kept or logged. What you type in **Search agents** is looked for on
your device and in the same records on your paired computers, never by an AI
service; a line of each chat that has the words comes back, masked, and neither
is kept or logged. When you type **/** to a Claude Code agent, your computer reads the names and
descriptions of your own commands and skills in `~/.claude` and in the `.claude` folder of the agent's
project, and sends them only to your paired device; nothing of it is kept or logged. The read-only **Changes** and **Files** views let a paired phone browse
an agent's or space's working directory and git diffs, also the diff of everything its branch changed; secret filenames
(`.env`, `.ssh`, `.aws`, `.gnupg`, `.netrc`, private keys and certificates) are
hidden in code (`403 hidden for safety`), and the event log records only the
path, size and line count read (`files.read`), never file contents. The change that an agent asks you to
approve comes from its own record and the file, and goes only to your paired devices: for a secret filename just
the name and how many lines, and in any other file without what looks like a key. The log has only how many lines
and files (`pending.edit`). Comments you write on a diff stay in the app's
or the browser page's memory until you send them. They then go to the agent like any prompt you type, each with the
line of code it is on, and the start of the message is noted for the orchestrator as with any prompt. A message
you hold with **Send when done** stays on the computer, in `state.json`, and shows on your paired devices. While it waits
it is in no log and goes to no AI service; the event log records only its length. Once sent, it is like any prompt you type. The steps
an agent lists for itself ("3 of 7 · Write the tests") are read from its own session record, masked for secrets, and
go only to your paired devices; they are not stored, not logged and go to no AI service. The line on where a stopped
agent's code stands ("3 files not committed") is worked out by git on your computer, without
the network, when the agent stops and when you open it. It is a count and the name of
the main branch, goes only to your paired devices, and is not stored or logged.
Beside it can be the state of the branch's pull request. For that, Sheepdog asks GitHub through your
own `gh`, under your account, when the agent stops and when you open it: it sends the names of the
repository and the branch, only for a branch that is not the main one and an `origin` on github.com, and only
reads. Sheepdog does not read, store or log `gh`'s sign-in. Without `gh`, or signed out of it, nothing is asked.

**Show screen (Mac).** With **Show screen**, the
app shows your Mac's screen through the Mac's built-in Screen Sharing and sends
your touches and keys back. The screen and your input go only between your phone
and your Mac, over your Wi-Fi or Tailscale. Screen content never goes to an AI
service, and never to the daemon or the push relay. The app does not record or
store it. Clipboard text moves only when you tap Paste to Mac or Copy from Mac,
with one exception: text you type beyond plain English letters (an input
method's characters, emoji) is pasted the same way, and none of it is sent to
the Mac's lock screen or while the Mac has secure typing on (a password field
or Secure Keyboard Entry). Only text moves: Paste to Mac puts it
on the Mac's clipboard, and the text then stays on the Mac's clipboard as any
copy made on the Mac would. Copy from Mac
keeps the Mac's text on this device, not on your other devices. It plays the Mac's sound only when you turn it on
in the session, straight from the Mac and encrypted, never while the voice is on
and never in the background. When High Performance can't be used, the app shows
the screen in Standard mode: the Mac's own display, which
people at the Mac can see, with no sound; still straight between your device
and your Mac and encrypted, also through a system proxy. When you leave the app, it covers
the screen first, so the app switcher's picture never shows your Mac. Keys you
type to the Mac go through your keyboard app. When the app can tell the Mac is
locked it asks iOS for secure entry, which allows only Apple's own keyboard; in
High Performance it usually can't tell, so type the Mac's password on Apple's
own keyboard. To know whether to offer the
feature, the app checks port 5900 of your own computer in the background (at
most once a minute, when its page opens or when it connects over your local
network) and reads only the version the Mac announces; it sends
nothing and keeps only the answer, on the phone. The Mac account's name and
password you enter are kept, if you choose Remember, in the iOS Keychain on this
phone only (never synced), readable only after Face ID or your passcode. Face ID
runs on the phone; the app never receives your face data. They are never sent to
the daemon, the push relay, an AI service or any log, only to your Mac to sign
in. Forget password, or removing the computer, deletes them.

**Files.** Set `web.files = false` to disable the Files browser; Changes remains available.
A paired phone can read the files in an agent's or a space's
folder through your daemon ([Files](app-screens.md#files)). Those reads go
only between your phone and your computer, never to an AI service or the push
relay. Each read is logged in the daemon's event log (`files.read`) by path
and size (or the reason it was refused) and never logs the file's content;
listing or searching a folder logs nothing. Nothing you open in Files is
stored on the phone. Hiding sensitive names (`.env`, `.ssh`, key files and
the rest) is a safety rail against common accidents, not a guarantee: a
secret in a file with an ordinary name can still be read, and **Changes**
follows the git repository root, which can sit above the agent's folder.

**What the app stores on the phone:** the daemon's address, your settings, a
cache of the conversation and what it keeps to work without a connection (above). Each paired computer's entry (its id, addresses
and certificate fingerprint) is in the iOS keychain, not synced to iCloud,
and the phone's key for it is in the Secure Enclave: it cannot be copied
off the phone and is not in backups. The key that opens your notifications is
in the keychain and, for the Lock Screen banner, in a file only the app and its
extensions can read; neither is in backups. The demo runs entirely on the phone, with
no network and a throwaway store. Removing the app deletes its data. To
delete a phone from the daemon, revoke it on the setup page, remove its entry
in `push_devices.json`, or run `sheepdog data clear --all`.

Contact: kccarlos.opensource@gmail.com
