# Commands

**Every sheepdog command, grouped by what you want to do.**

`sheepdog help` lists these; `--help` after a command (`sheepdog doctor --help`) gives its flags. Commands for people working on Sheepdog itself are under `sheepdog dev --help`.

At a terminal the most used commands show you what is wrong first, with signs, a little colour and the next command to type. In a pipe, a file or a script, and for a coding agent, they print plain text. `SHEEPDOG_PLAIN=1` gives you the plain text in your terminal too, for example with a screen reader; `NO_COLOR=1` only takes the colours away. Scripts should use `--json` where a command has it.

## Set up

| Command | What it does |
|---|---|
| `sheepdog setup` | Starts the daemon if needed. With herdr-app it installs the Sheepdog panel and ends there ("The rest is in the panel"); otherwise the browser wizard: key, checks, start at login, phone, talk. Run it again any time. `--terminal` asks in the terminal, as it does by itself over SSH or on Linux without a display (with no terminal to ask in, it then stops and names `--non-interactive`), then starts the daemon and says whether it comes back after a restart of the computer; `--no-open` prints the URL only; `--non-interactive` asks nothing, for an agent or a script: it takes `sheepdog init`'s model flags (`--card` …; keys only from the environment or the env file), `--herdr auto\|herdr\|hc`, `--phone-access on\|off`, `--service on\|off` and `--start=false`, then starts or restarts the daemon ([agent-setup.md](agent-setup.md)); `--layout` only builds the Sheepdog layout for herdr-app again from herdr-app's window (an edited one is kept as a backup). |
| `sheepdog init` | The Models step in the terminal (also `sheepdog setup --terminal`): starting point, voice, orchestrator, keys checked live, a summary, then saved like the setup page. `--non-interactive` for scripts: [flags](#flags-of-sheepdog-init). |
| `sheepdog doctor` | Checks the setup, and shows what is wrong first, with its fix: herdr, the herdr-app panel and `Sheepdog.app` on macOS, login service `PATH`, `HERDR_APP_HOME` / `HC_SESSION` shell overrides, every key, one free connection to the Gemini Live voice (GPT-Live is not tried: it bills open sessions), the orchestrator's tool calling, the web port, bind, project folders, push, config and env file permissions, a `plans.json` that cannot be read, and a warning when your keys live in a `./.env` instead of `~/.config/sheepdog/.env`. Exit 1 on any FAIL. `--no-probe` spends no tokens. A check that fails only because another did says which to fix first. `--json` prints the checks for an agent as one JSON object, `ok` plus `checks`: each has `name` (stable: agents may match on it), `status` (`ok`, `warn`, `fail`, `skip`), `detail`, and for `warn` and `fail` the `fix`, the `command` that fixes it and whether only a `person` can (a key, a sign-in), plus `caused_by`, the failed check to fix first. When a check fails, the output ends with one link to its [troubleshooting](troubleshooting.md) heading, `help` in the JSON. Not with `--report`. |
| `sheepdog doctor --report` | A redacted diagnostic bundle for a bug report. `--out FILE` writes it (mode 0600); `--lines N` sets the log lines (default 200). |
| `sheepdog keys set` | Type one API key, `<provider>` = `gemini`, `deepseek`, `anthropic`, `openai` or `openrouter`: hidden as you type, checked with the provider, saved in the env file (0600) only when it works, then a running daemon is restarted. Needs a terminal; `--stdin` reads it from a pipe for a script. `--skip-validate`, `--no-restart`. |
| `sheepdog agent-guide` | Prints the guide an AI agent follows to set sheepdog up for you ([agent-setup.md](agent-setup.md)), the one that matches this version. |
| `sheepdog pair` | The QR code your phone scans. Scan it in the Sheepdog app, or with the phone's camera, whose page offers the browser or the app. With Wi-Fi and Tailscale it asks in a terminal which address the browser opens. Then it says which phone connected. `--browser lan` or `--browser tailscale` skips the question. While phone access is off it asks what to pair: the browser on this computer (`--browser here`), which gets a link and needs no phone access, or a phone, and then whether to turn phone access on. A window too narrow for the code gets the link alone. `--compact` for a small window, `--plain` for no colour. |
| `sheepdog connect` | Connects an [AI personal assistant](assistants.md#connect) from the terminal, also on a computer with no browser. Alone it lists those you can connect and those that are connected. `sheepdog connect claude` shows a link and its QR code to open in the browser where you are signed in to Claude, then says when it is connected. The link works once, for 15 minutes. `--remove claude` disconnects it and declines its waiting plans. Only at a terminal: the link never goes into a pipe, a file or a log. |
| `sheepdog demo` | Three scripted agents, no herdr and no key needed: open the page and answer the question on its card. With a voice key (the one `sheepdog setup` saved, or `GEMINI_API_KEY`) you can also talk to it. `--port N`, `--no-open`. |

## Run

| Command | What it does |
|---|---|
| `sheepdog start` | Start the daemon in the background (through the login service if installed). Does nothing if it already runs. |
| `sheepdog stop` | Stop it. With the login service, it stays stopped until the next login or `sheepdog start`. |
| `sheepdog restart` | Stop, then start; with the login service, one restart through launchd or systemd (nothing is unloaded). Reads the env file the last run loaded (not the `./.env` of the directory you are in); `--env-file PATH` overrides it. |
| `sheepdog status` | Running or not: pid, version, URL, models, herdr, phones, whether it [keeps the computer awake](config.md#keep-the-computer-awake) now (when that setting is on), last error, and which env file the keys came from (with a warning when it is not `~/.config/sheepdog/.env`). `--json` for scripts. Exit 0 running, 3 not running, 1 error. |
| `sheepdog logs` | The runtime log. `-f` follows, `-n N` sets the lines (default 100). |
| `sheepdog agents` | Which agent needs you, and what the others do: needs you, works, done, idle, state not known, put off and put away. An agent that is done while something it started goes on says so ("Done, 1 command still runs") and stands with those that work; one that stopped at its plan's limit says "Usage limit until 14:30". It [only reads](#agents-and-usage-in-scripts). `sheepdog agents shop` shows one, by a part of its name or its id: its whole question with the command and the answers, or its last words. You answer on its page, on your phone or in its terminal; `sheepdog agents open shop` opens its page. `--watch` draws it again on every change until Ctrl+C. `--plain` and `--json` for scripts. Exit 0 shown, 1 error, 2 wrong flag, 3 not running. |
| `sheepdog usage` | What is left of your Claude Code, Codex and Antigravity plans, and when each limit is full again, as the page [Usage](app-screens.md#usage) shows it. `sheepdog usage claude`, `codex` or `agy` shows one. `--plain` and `--json` [for scripts](#agents-and-usage-in-scripts). Exit 0 shown, 1 error, 2 wrong flag, 3 not running. |
| `sheepdog projects` | Which of your projects needs you, and where each stands: first those that wait for you, then those that work, then the rest. `sheepdog projects garden` shows one, by a part of its name: its open question with the answers, its threads, the threads its lead suggests (up to three that you have not started; one whose start failed says why) and its folder. It starts none: you read and start them on its page. You answer on its page, on your phone or in the lead's terminal; `sheepdog projects open garden` opens its page. In a pipe or with `--plain`: one line for each project, with tabs between the kind (`needs_you`, `gone`, `failed`, `stopped`, `held`, `working`, `ready`; a project that waits for its first message is `ready` with the line `Not started`), the name, the line, and the question or sentence; with a name, each suggested thread is also a line `suggested`, the title and its line. `--json` for the whole record. Exit 0 shown, 3 not running, 1 error. (The command `project`, without the s, is for the agents of a project.) |
| `sheepdog open` | Open the voice page; `sheepdog open setup`, `sheepdog open factory` and `sheepdog open debug` open the others. Over SSH it opens nothing and prints the `ssh -N -L` line that reaches the page. The factory board is served directly at `http://127.0.0.1:7777/factory`. |
| `sheepdog serve` | Run the daemon in this terminal; Ctrl-C stops it. |

### Agents and usage in scripts

Neither command can answer a question, send a message or stop an agent: an agent in a
shell could use that to approve its own question. In a pipe or with `--plain` they print
one line each, without colour, with a tab between the fields. An empty field stays, so the
columns do not move. Times are RFC 3339.

- `sheepdog agents`: state (`needs_you`, `working`, `done`, `idle`, `unknown`, `later`,
  `put_away`), name, program, folder, since when (empty when the state is not known), the
  question or the step, how many things it started still run (empty for none), and until when its
  usage limit holds (`unknown` without a time, empty for no limit). For one agent, lines that begin with `command` and `answer` follow.
- `sheepdog usage`: program, limit, per cent left, when it is full again, as of when the
  number is (only when that is an hour ago or more). A limit that is full again since then
  has no per cent. A program without numbers has one line: its name, three empty fields,
  then `unknown` or `failed`.

`sheepdog agents --json` prints `{"agents": […]}`, for one agent the record alone:
`state`, `name`, `id`, `kind` (`claude`, `codex`, `agy`, …), `program`, `folder`, `path`,
`since` (or null), and, when there are any, `question`, `command`, `answers`, `step`,
`last_words`, `running` and `failed` (each `commands`, `agents`) and `usage_limit` (`which`, `resets`, `resets_at`). `sheepdog usage --json` prints `{"programs": […]}`, each with `kind`, `name`,
`state` (`read`, `unknown` or `failed`) and `limits`: `limit`, `left` (null once it is full
again), `full_again` (or null) and, when the number is old, `as_of`.

## Factory

Run and inspect the unattended factory over `herdr-core` ([factory.md](factory.md)). The factory web board is served at `http://127.0.0.1:7777/factory` (use your `web.port` if changed), and to a paired browser on another device.

| Command | What it does |
|---|---|
| `sheepdog factory doctor` | Check unattended factory prerequisites for `[folder]` (default `.`) with one-line fixes: `herdr-core`, a timed project-volume probe, logged-in agent CLIs plus a canary start, `codexbar`, leftover sweep checks (terminals, worktrees, branches, local base, scoped Codex home), and all start checks ([factory.md](factory.md#what-you-need)). Exit 1 on any FAIL. `--no-canary` spends no tokens; `--json` prints the checks as `sheepdog doctor --json` does (sign-ins are marked for the `person`); `--folder PATH`, `--config PATH`, `--hc-socket PATH`. |
| `sheepdog factory start` | Start the factory coordinator for `<folder>` with `--goal "<sentence>"` (needs the running daemon and `herdr-core`). Runs the start checks first and refuses on any FAIL, printing each failing line with its fix. Before a project's first plan, the coordinator [waits for you to say start](factory.md#the-coordinator-asks-before-it-starts); end the goal with `Start now.` to skip that. `--max-running N` (1–20, default 5) and `--set NAME=VALUE` (repeatable; `models.<role>=cli/model/effort, …` or `max_running=N`) apply at a project's first start ([factory.md](factory.md#how-the-factory-stays-safe)). `--config PATH`. |
| `sheepdog factory status` | Print a factory project's tasks (id, title, stage, last logged rule, age, and why line matching `/factory`) plus any active project alerts or outages, even with zero tasks. Queries the running daemon (including in-memory alerts), or falls back to stored `state.json` and `log.jsonl` when stopped. `[folder]` (repo root or any subfolder) is optional when only one project is started or stored; `--config PATH`. |
| `sheepdog factory log` | Print a factory project's step log (`log.jsonl`) and its first-look pass rate once any task has a reviewed round. `[folder]` is optional when only one project is started or stored; `-n N` shows the last N lines; `--config PATH`. |
| `sheepdog factory settings` | Print a project's settings from the running daemon, one per line: name, value, default, allowed values, and what it changes. `[project]` is a project id or folder; without it, the project of the folder you are in. |
| `sheepdog factory settings propose` | Ask to change a setting: `<name> <value> --why "<why>"` (`""` means the default). Opens the same card as the app's **Change** and saves nothing until you answer **Save**. The reason is kept in the project log (`sheepdog factory log`), not shown on the card. Run it in the project's folder; the project's coordinator can run it too, but a worker's or reviewer's terminal is refused. |
| `sheepdog factory --skill` | Print a short page for an agent (what the factory is; set one up, start it, look after it; ask the owner, never answer for them), then the factory's own help text. Nothing is installed. Any agent in herdr can run it to start a factory for its user. |
| `sheepdog factory stop` | Stop a started factory project (`[folder]`, optional when only one is running) and its runs. `--config PATH`. |

The factory's own coordinator, worker and reviewer runs use more `sheepdog factory` subcommands, such as `plan apply` and `report ready`. They work only inside a factory run and are refused from your own terminal; `sheepdog factory --help` lists them.

## Ask from Claude Code

Claude Code on the same computer can tell you what your agents are doing. (To ask Claude Duet or another assistant, see [AI personal assistants](assistants.md).) Add Sheepdog to it once, with the daemon running (use your `web.port` if changed; the setup page has the command to copy, under **Claude Code**):

```sh
claude mcp add --scope user --transport http sheepdog http://127.0.0.1:7777/mcp
```

Then ask it "How are my herdr agents doing?". It gets this computer's name (on a Mac often your first name), each agent's name, state and since when, the folder names of every open space and every factory project, also those without an agent, and whether a factory project runs there. Each folder has an id made from its path: it does not show the path, but someone who guesses the path can check the guess. It also gets what kind of thing waits for you (an agent's question or approval, a factory decision or a factory approval), in which folder, and where to answer it. An agent goes by its folder, its kind and a number, or by the name you gave it under `[aliases]` in [config.md](config.md). It never gets session titles, questions, commands, screens or full paths, and through these tools it cannot start, approve or answer anything. What it gets goes to Claude Code's AI provider, like the rest of that conversation. To take it out again: `claude mcp remove --scope user sheepdog`.

### Hand over a plan

Plan the work with Claude Code, then say "Send this plan to Sheepdog". The plan names one of the folders above and holds a title (up to 80 characters), the text (up to 8,000) and one to eight lines that say when it is done. It then waits in the [web app](browser.md) and in the Sheepdog app on your iPhone or iPad, above the agents, as "Plan from a program on this computer". Instead of a folder it can name a public GitHub repository, as `owner/name`: the card then says which repository **Start** clones and into which folder, the first of your [project folders](config.md#supervisor). A folder that holds the repository already is used as it is, without a pull. Sheepdog clones without signing in, so clone a private one yourself first, and only while 5 GB stay free on that disk. The factory starts in such a repository only after you opened Claude Code in the folder and answered its trust question. Nothing runs yet. Read it there, choose the factory or one agent, and press **Start**, or press **Decline**. Only a paired device can do that; a browser on this computer asks for a pairing code the first time. A [paired iPhone or iPad with notifications on](phone.md#notifications) gets one that names the folder, not the plan's words.

A plan can list files it needs, such as a logo or an archive, because Claude Code or an assistant can send only text. The plan's page says which are missing. Press **Add** next to one, or **Add another file**, on any paired device: pictures, text, PDF and ZIP, up to 20 MB each, 20 files and 50 MB for a plan. You can also start without them. The agent gets the files when you press **Start**. An AI personal assistant on the web can [send its files itself](assistants.md#try-it) if it can run commands. All of this needs **Shell from your phone** to be on, on the computer's setup page; it is unless you turned it off.

A plan that nobody starts ends after 14 days. At most five plans wait on a computer in all, whoever sent them, and programs on this computer can send ten an hour together. A folder where a factory project is not finished takes no plan. After you start one, ask Claude Code "How is that plan going?": it gets whether the plan waits, was declined, started, is done or ended. For a factory project it also gets how many of the tasks added since you pressed Start are at each step, each one's title and step, and its pull request link; for a single agent, only its state.

An AI personal assistant, such as Claude Duet, hands over a plan in the same way once you [connected it](assistants.md). The plan waits in the same places as "Plan from claude.ai", with the same notification. It can send ten an hour, and sees only the plans it sent over its present connection: after **Connect again** it no longer sees the older ones, but those that wait stay there for you. **Disconnect** declines the plans that still wait; one you started goes on.

This limits what these tools can do, not Claude Code itself: it also has a shell on your computer, with the rights you gave it.

The address answers only programs on this computer, but for any user of it: whoever is signed in there can ask. Any program that speaks MCP over HTTP can use it.

## Manage

| Command | What it does |
|---|---|
| `sheepdog devices` | Lists the paired phones, tablets and browsers, with when each was last seen. `--remove DEVICE` (its name, or its id from the list) takes one off: it asks first, only at a terminal, and the device must scan a new code to come back. |
| `sheepdog update` | Check for a new release now; if there is one, install it the way you installed sheepdog (installer, Homebrew, herdr plugin; on a Mac also Sheepdog.app when Homebrew installed it) and restart the running daemon. Asks nothing. A source checkout gets the steps instead. The daemon also checks once a day and shows the result in `sheepdog status` ([install.md](install.md#update)). |
| `sheepdog uninstall` | Stop, remove the login service, the `~/.local/bin/sheepdog` link, and unchanged `herdr-app` panel/layout/shortcut files (restoring your previous layout if `sheepdog` was active), ask before deleting config and data, then print the herdr-tui command that finishes the job. `--dry-run` previews every step without changing anything; `--yes` deletes without asking; `--keep-data` keeps config and data. |
| `sheepdog service install` | Start at login (launchd on macOS, `systemd --user` on Linux). Also `uninstall`, `start`, `status`, `logs`; `install --dry-run` prints the unit. |
| `sheepdog data clear` | Delete the event log and transcripts (`--events`, the default) or everything under the data directory (`--all`). Asks first; `--yes` skips. Stop the daemon first. |
| `sheepdog redact-logs` | Mask API keys, tokens and private keys in existing `brain/*.jsonl` and `*.requests.jsonl` logs atomically, keeping each JSON line valid. `--config PATH`, `--env-file PATH`. Stop the daemon first. |
| `sheepdog config show` | Print the effective config (the file, the env file and `SHEEPDOG_*` variables, as the daemon loads them), secrets redacted; `--env-file PATH`. `sheepdog config init` writes a commented `config.toml`. Keys: [config.md](config.md). |
| `sheepdog version` | Version, commit and build date. |

## [herdr-tui](https://github.com/herdrdev/herdr) plugin actions

The plugin adds four actions to herdr-tui (`herdr plugin action list --plugin kccarlos.sheepdog`): **Set up sheepdog**, **Pair your phone**, **Check setup** (`sheepdog doctor`) and **Logs** (`sheepdog logs -f`).

## Flags of `sheepdog init`

Non-interactive (`--non-interactive`) asks nothing: each choice is a flag, each
key comes from the environment or is kept from the env file, and with no choice
at all it is the free trial, or no voice when no key is found either and no Sheepdog runs with one. Every key is still checked live (unless
`--skip-validate`), and nothing is written if one fails.

| Flag | Meaning |
|---|---|
| `--card ID` | Starting point: `none` (no voice, no key), `free`, `recommended` (DeepSeek), `opus` (Claude, now Sonnet 5.6) or `custom`. |
| `--voice ID` | `gemini` (AI Studio), `vertex` or `openai` (GPT-Live). |
| `--voice-model ID`, `--voice-name NAME` | The voice's Live model and voice; the configured ones by default. |
| `--orchestrator ID` | `anthropic`, `gemini`, `deepseek`, `vertex`, `openrouter`, `openai`, `ollama`, `lmstudio` or `other` (`compat` is the same). |
| `--model ID` | The orchestrator's model (`--compat-model` is the same). A local preset takes the first model that calls tools. |
| `--vertex-project ID`, `--vertex-location LOC` | Vertex AI (also `VERTEX_PROJECT`); the location defaults to `us-central1`. |
| `--reuse-openai-key` | The OpenAI orchestrator uses the voice's `OPENAI_API_KEY`. |
| `--test-tools` | Also run the tool-calling test (a few tokens; a paid endpoint may bill them). |
| `--compat-name`, `--compat-base-url`, `--compat-key-env` | For `other`: the provider name, the API root, and the key's variable. |
| `--config PATH`, `--env-file PATH`, `--skip-validate` | As in `sheepdog doctor`; the last makes no API call. |

Keys are read from `GEMINI_API_KEY`, `ANTHROPIC_API_KEY`, `DEEPSEEK_API_KEY`,
`OPENAI_API_KEY` (GPT-Live), `VERTEX_API_KEY`, `OPENROUTER_API_KEY`,
`OPENAI_ORCH_API_KEY` and the `--compat-key-env` variable.
