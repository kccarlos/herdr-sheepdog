# What sheepdog stores

Every file Sheepdog keeps, what it holds and for how long.

Everything is under two directories (and `data_dir` moves the second).
What leaves this computer, and for whom: [privacy.md](privacy.md#what-goes-to-which-provider).

| Path | What it holds | Kept |
|---|---|---|
| `~/.config/sheepdog/config.toml` | Your settings (mode 0600). | Until you delete it (`sheepdog uninstall` asks). |
| `~/.config/sheepdog/.env` | Your API keys (mode 0600). | Until you delete it. |
| `~/.config/sheepdog/prompts/` | Your prompt overrides, if you made any (`prompts.dir`). | Until you delete it. |
| `~/.local/share/sheepdog/events/YYYY-MM-DD.jsonl` | The event log: every event of the daemon, including **transcripts of what you said**, the voice's and the orchestrator's answers, and agent screen excerpts. | `events.retention_days` (14 days). `sheepdog data clear --events` deletes it now. |
| `~/.local/share/sheepdog/brain/<run>.jsonl`, `<run>.requests.jsonl` | The orchestrator's transcripts and the requests it sent to its model, one pair per daemon run: they include what you said. | `events.retention_days`, counted from the run's start and its last write. Deleted with the event log. |
| `~/.local/share/sheepdog/cards.jsonl` | Cards the orchestrator showed on your screen (`show` tool): markdown notes, agent cards, terminal excerpts and approval prompt snapshots (mode 0600, capped at the newest 500 cards). | `events.retention_days`. Deleted with the event log (`sheepdog data clear --events`). |
| `~/.local/share/sheepdog/notes.jsonl` | The notes the orchestrator wrote down about your agents (its `note` tool). | Until you delete it. |
| `~/.local/share/sheepdog/state.json` | The agent table, aliases, pending questions and your runtime settings (`state.path`). | Overwritten as it changes. |
| `~/.local/share/sheepdog/edit.key` | 32 random bytes that key the names of the changes agents ask about, so that an open question is known again after a restart (mode 0600). | Until you delete it: the daemon then makes a new one, and open questions about a change ask again. |
| `~/.local/share/sheepdog/agent_marks.json` | With the original herdr, which has no labels: for each terminal, how many turns it finished, the last one you looked at, and whether you pinned it (mode 0600). herdr-core keeps these in terminal labels instead. No text from your sessions. | Each terminal's entry is removed when the terminal closes. |
| `~/.local/share/sheepdog/space_mutes.json` | Which spaces you muted notifications for, by folder path, when, until when and from where (mode 0600). No text from your sessions. | A mute is removed when it ends, when you turn it off, or at start when its folder no longer exists. |
| `~/.local/share/sheepdog/agent_rows.json` | Which agents you put away or put off, by terminal: the turn or question it was about, and when it comes back (mode 0600). No text from your sessions. | An entry is removed when the agent is back in its list, or its terminal closes. |
| `~/.local/share/sheepdog/ended_agents.json` | The Claude Code and Codex agents that ended, for **Open again**: session id, program, name, folder, when, and whether in a phone shell (mode 0600). | The last 20, for 14 days; one goes when you open it again. |
| `~/.local/share/sheepdog/wrapups.json` | Wrap-up commands you saved per project folder from the iPhone app: label, shell command and folder path (mode 0600). | Until you delete a command in the app or run `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/attachments/<pane>/` | Photos and files you attached from the iPhone app for an agent (mode 0600). `new/` holds those attached to the first prompt of a new agent. | 7 days. |
| `~/.local/share/sheepdog/plans.json` | Plans that Claude Code or an AI personal assistant [handed over](commands.md#hand-over-a-plan): title, text, "done when" lines, folder, who sent it, and what became of it (mode 0600). | 90 days after a plan ended or you started or declined it; one nobody starts ends after 14 days. |
| `~/.local/share/sheepdog/plan-files/<plan>/` | Files that a paired device added to such a plan, as they are (mode 0600). `plans.json` keeps their names, sizes and SHA-256. | Until the plan is declined or expires, or for 7 days after you started it. |
| `~/.local/share/sheepdog/push_devices.json` | The phones registered for notifications: device tokens, relay tokens, each phone's notification content key and choices, and the ids of the questions it still has to hear of. | Until a phone unregisters. |
| `~/.local/share/sheepdog/push_activities.json`, `push_activity_starts.json` | For the Live Activity: each phone's token for the banner now on its Lock Screen, and the token that lets Sheepdog start one (mode 0600). | The first at most 8 hours, the second until the app withdraws it; both go when the phone's registration ends. |
| `~/.local/share/sheepdog/logs/sheepdog.log` | The runtime log (`[log]`), secrets redacted. | Rotated at `log.max_size_mb`, `log.max_files` old files. |
| `~/.local/share/sheepdog/logs/stdio.log` | What a background daemon printed outside its log: an error before the log opened, or a crash. Normally empty. | Until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/env-file.json` | The path of the env file the last daemon loaded its keys from, and whether it had them. No path if they came from the environment, and never a value. | Until you delete it. |
| `~/.local/share/sheepdog/tls/` | This computer's id for the apps (`daemon_id`, 16 random bytes), its TLS key and self-signed certificate (`key.pem`, `cert.pem`; during a renewal also `next_key.pem`, `next_cert.pem`), and when `web.tailscale_https = true` the cached Tailscale certificate and key (`tsnet.crt`, `tsnet.key`). Directory 0700, files 0600. No personal data. | Until you delete it; Reset pairing replaces the self-signed key and certificate. |
| `~/.local/share/sheepdog/assistants.json`, `tls/gateway_key` | The AI personal assistants you connected (a name, an id and since when), the open sign-in, how many bytes of files they sent in a day, and the key that proves this computer to the gateway (both mode 0600). The key is made at the first start and never leaves this computer. With `assistants.gateway_url = ""` Sheepdog makes neither. | Until you delete them. |
| `~/.local/share/sheepdog/assistant-invite-ended` | Empty. It exists once you answered the web app's invitation to connect Claude Code or an AI personal assistant, so that you are not invited again. | Until you delete it. |
| `~/.local/share/sheepdog/browser-code` | A one-time code `sheepdog pair` made for a browser on this computer (mode 0600). | Until it is used; it stops working after 5 minutes. |
| `~/.local/share/sheepdog/devices.json` | The paired phones and browsers: a name, a kind, each one's public key, when it paired and was last seen, and whether it was revoked (mode 0600). No secret: the private keys stay on the devices. | Until you delete it. |
| `~/.local/share/sheepdog/sheepdog.pid` | The running daemon's pid, URL and version (empty when it is stopped). | While it runs. |
| `~/.local/share/sheepdog/update-check.json`, `update-notice.json`, `update-restart.json` | The last answer of the daily update check, when a command last printed the update notice, and the last automatic restart after an upgrade. No personal data. | Until you delete them. |
| `~/.local/share/sheepdog/factory/projects/<id>/state.json`, `log.jsonl` | For each project started with `sheepdog factory start`: the project record, settings, tasks and commits (`state.json`), and the pass log (`log.jsonl`), both mode 0600. `state.json` also keeps a hash of each run's random token, which tells the daemon which run a report comes from ([factory.md](factory.md#how-the-factory-stays-safe)). | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/trust-written.json` | The project folders that the factory itself marked as trusted in Claude Code's record, so that it does not take them for your own answer (mode 0600). | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/worktrees/<task>-<attempt>/` | Git worktrees created from the fresh remote base for each factory task attempt (`task/<id>-<slug>`), where workers edit and commit. | Until task cleanup removes a clean worktree, `sheepdog data clear --all`, or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/briefs/<task>.md` | Task brief and outcomes markdown written for a worker handoff (mode 0600), passed by path so resumed/handoff runs read the full specification. | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/projects/<id>/reports/<task>-r<n>.md` | Findings and notes read from each accepted review round's terminal report (mode 0600), passed to the worker as a file path when changes are needed. | Until `sheepdog data clear --all` or you delete it. |
| `~/.local/share/sheepdog/factory/proofs.json` | Verified owner `AnswerProof` records minted for paired-device taps and live voice answers to gated factory asks (`proof_id`, `ask_id`, `option`, `input_kind`, `device_id`, `answered_at`; mode 0600, never spoken words). | 24 hours (pruned on the next mint/check), or until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/factory/pool-cooldowns.json` | Per-candidate quota cooldown reset timestamps recorded when a factory run hits a provider usage limit (mode 0600). | Pruned once expired, or until `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/factory/codex-home/` | Shared `CODEX_HOME` directory for factory Codex runs: sheepdog creates only a symlink to your `~/.codex/auth.json` (`$CODEX_HOME` if set) so Codex reads none of your global `AGENTS.md`, config or skills, while Codex writes its own session and log files there (inspected by the sweep and `sheepdog factory doctor`). | Until you delete it or run `sheepdog data clear --all`. |
| `~/.local/share/sheepdog/projects/<id>/project.json` | For each project (one goal, a lead and its threads): your goal and messages (also a first message whose agent could not be started), its folder, the threads with their tasks, steps and results, notes, questions, your answers and the name of the device you gave them on, the last five cards of threads the lead suggested, what the lead wrote to a thread, when you opened the result, and a random key for each agent, which tells the daemon who reports (mode 0600). The lead's chat is not copied: it stays in Claude Code's or Codex's own session files. | Until `sheepdog data clear --all` or you delete it. An archived project is kept too. |
| `~/.local/share/sheepdog/projects/<id>/mail/<run>/` | For a Codex agent of a project, whose sandbox cannot reach the daemon: the commands it sent and their answers. | Until that agent is closed. |
| `<repo>/.git/config` (`sheepdog.projectId`) | The project id written to local git config by `sheepdog factory start`, so renaming or moving the checkout keeps the same project. | Until you unset `sheepdog.projectId` in the repo. |
| `<git-dir>/sheepdog-proofs/<head>-<n>.log` | Command output logs written in the worktree's git directory (`git rev-parse --absolute-git-dir`, e.g. `<repo>/.git/worktrees/<wt>/sheepdog-proofs/`) when `sheepdog factory report ready` runs `--proof` commands (mode 0600). | Until the worktree's git directory is pruned or deleted. |

`sheepdog data clear --events` deletes the event log, `--all` everything
under `data_dir`; both ask first. `sheepdog uninstall` removes the
service and asks before deleting either directory.

## Who can reach Sheepdog

- **Everything off this computer is encrypted.** sheepdog serves TLS on its
  usual port with its own certificate, made on first start and valid for
  a year.
  Plain HTTP answers only this computer itself (`127.0.0.1`): the local
  setup, voice, debug and factory pages.
- **Each device has its own key.** The iPhone keeps it in the Secure
  Enclave, a browser in its own storage; it never leaves the device. There
  is no shared password: a photo of an old pairing code is worthless.
- **The setup page lists every paired device** with its last contact.
  **Revoke** cuts one off at once. **Disconnect all devices** cuts off every
  device; each scans a new code to come back. **Reset pairing** does that
  and also replaces the certificate, for when you suspect someone copied
  this computer's files.
- **Setup, debug and internal pages answer only this computer:** the setup
  page, `/debug`, the endpoints behind `sheepdog factory`, pairing codes and
  the herdr hooks. From a phone they answer `403`.
- **`/voice` and `/factory` open on any device that reaches the port, but show
  nothing until its browser is paired.** A paired browser can do there what the
  iPhone app can: answer asks, start and stop projects. A setting still changes
  only when you answer its **Save** card.
- **Never expose the port to the open internet:** no port forwarding to
  the internet, no public tunnel, no `0.0.0.0` on a machine with a public
  address.
- **A browser on a hostile network** cannot check the certificate the way
  the app does. On public Wi-Fi, pair browsers over Tailscale.

To turn phone access off, press **Turn phone access off** on the setup page, or
run `sheepdog setup --non-interactive --phone-access off`: the daemon returns to
loopback. Both ask the running daemon afterwards. If it still listens on your
network, they say so and why, usually a `SHEEPDOG_WEB_BIND` set where sheepdog is
started: remove it there and run `sheepdog restart`.

A reverse proxy on the computer itself (such as `tailscale serve` or `caddy`
forwarding to `127.0.0.1`) still requires a paired device: loopback requests
carrying `X-Forwarded-*` or `Forwarded` headers do not get automatic local
access, and `/setup`, `/debug`, the endpoints behind `sheepdog factory`
and pairing codes stay reachable only directly
at `http://127.0.0.1:7777` on the computer. Paired devices (`sds_` session
tickets and paired browsers) keep working through private proxies. Public
tunnels such as Tailscale Funnel are refused (`tailscale funnel reset`); never
put a public tunnel in front of sheepdog.

Every code holds the computer's Tailscale address first (when Tailscale is
running), then its Wi-Fi/LAN address (a private 192.168.x, 10.x or
172.16-31.x address; VPN, proxy and container addresses are left out), and
the fingerprint of its certificate. With no Tailscale it holds the Wi-Fi
address only, so the phone must be on the same Wi-Fi.

The iPhone app tries every address and uses the first that answers with the
computer's certificate, and it remembers the winner separately for Wi-Fi and
for cellular. So with Tailscale on both, the phone uses the Wi-Fi address at
home and the Tailscale address away from home, and switches by itself
([how the app picks](app-screens.md#connection-and-addresses)).

The app checks the computer by its certificate's fingerprint, never by its
address, so any path to the computer works. A browser's certificate from
Tailscale is for the name `<machine>.<tailnet>.ts.net`
([remote-access.md](remote-access.md#a-real-certificate-for-browsers)).

## How the parts fit

The app, the Mac panel and a browser talk to the same Sheepdog on your computer,
so the conversation is the same everywhere. Only one device holds the voice at a
time.

An AI personal assistant is optional. It reaches Sheepdog through a gateway your
computer dials out to, asks how your agents are doing and proposes plans. It never
starts, approves or answers anything. The app and a browser do not use the gateway.

![How Sheepdog fits together: you talk to the iPhone or iPad app, the Mac panel and Sheepdog.app, or a browser; they reach Sheepdog on your computer over your home network or Tailscale. Optionally, an AI personal assistant such as Claude Duet, OpenAI Dots, Grok Bot, Gemini or Meta Muse reaches Sheepdog through the Sheepdog gateway, which your computer dials out to; it asks for status and proposes plans, and only you start, approve and answer. Sheepdog talks to the voice and orchestrator models with your own keys, and to herdr, which runs your coding agents](../site/static/img/overview.svg)
