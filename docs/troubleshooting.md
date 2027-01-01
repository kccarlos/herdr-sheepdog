# Troubleshooting

**Find the fix for what went wrong, by what you see, and gather what a bug report needs.**

Start with `sheepdog doctor`: what is wrong comes first, each with its fix. Then
`sheepdog status` and `sheepdog logs`. For a bug report, run
`sheepdog doctor --report` (see the end of this page).

A failed check has ✗ before it in a terminal and a warning has `!`; in a pipe
and in a report they begin with `FAIL` and `WARN`, and a good one with `ok`.

Paths below use `~`; sheepdog prints absolute ones. The port is 7777 unless
you changed `web.port`.

## Install and setup

| You see | Cause | Fix |
|---|---|---|
| `plugin-fetch: no release found at …` | No published release for your machine yet. | Install Go and run the install again (it builds from source), or build from a checkout: `make install`. |
| `plugin-fetch: no release to download and go is not on PATH. Install Go (…) and reinstall, or install a release by hand: …` | No release for your machine (Intel Mac, 32-bit ARM Linux) or none published, and no Go. | Install Go from <https://go.dev/dl/> and run the install again, or download a release by hand ([install.md](install.md#other-ways)). |
| `plugin-fetch: warning: … is not on your PATH` | `~/.local/bin` is not on PATH. | Add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile, or run the linked path it prints. |
| `plugin-fetch: … exists and is not a link; left it alone` | You already have a `sheepdog` file there. | Run `<plugin dir>/bin/sheepdog` directly, or remove the file and reinstall. |
| `port 7777 is in use by another program, so sheepdog cannot listen on http://127.0.0.1:7777.` followed by `Find it with: lsof -nP -iTCP:7777 -sTCP:LISTEN` | Another program has the port. | Stop it, or give Sheepdog another port as the message says. `sheepdog setup` then ends with `The setup page needs the daemon. Fix the above, or set up in the terminal: sheepdog setup --terminal`. |
| After a restart sheepdog asks for setup again (`no Gemini API key`), or `sheepdog status` says `keys came from … last time; that file is gone or unreadable` | The keys were in a `.env` in some working directory (or exported in a shell) and the restart did not find them. `sheepdog restart` and the restart after an upgrade now reuse the env file the last run loaded, but a file that was moved or deleted cannot be found. | Put the keys where every start finds them: `cp /path/to/.env ~/.config/sheepdog/.env && chmod 600 ~/.config/sheepdog/.env` (or `sheepdog setup`), then `sheepdog restart`. Keys only exported in a shell are not remembered: put them in that file. `sheepdog doctor` warns about keys outside it. |
| `sheepdog is already running (pid N, http://127.0.0.1:7777)` | Not an error: one daemon at a time. | Use it: `sheepdog open`. `sheepdog restart` restarts it. |
| `sheepdog is already running (http://…; no pid file here: started with another --data-dir or --config, or by another user)` | A sheepdog started with another `--data-dir` or `--config`, or by another user, holds the port. | `sheepdog status` shows that the `pid` is `unknown`. `sheepdog stop` will not guess the pid (`a sheepdog is running at … but left no pid file here`): Ctrl-C it where it was started, or find it with `lsof -nP -iTCP:7777 -sTCP:LISTEN`, then `sheepdog start`. |
| `No browser here (SSH?): …` from `sheepdog open` | You are on SSH. | Run the printed `ssh -N -L …` on your own computer and open the URL there ([install.md](install.md#on-a-server-over-ssh)). |
| `Setup opens on your computer` in a browser, or `The setup page only opens on the computer sheepdog runs on.` in a program (HTTP 403) | You opened `/setup` from the LAN or Tailscale. | Run `sheepdog setup` on the computer, or open `http://127.0.0.1:7777/setup` there. On the phone, `Open Sheepdog` leads to the web app. |
| `sheepdog start: config: ~/.config/sheepdog/config.toml line 6, key brain.enabled: expected value but found "flase" instead` | A typo in the config. | Fix that line. Errors name the file, the line and the key; wrong types and invalid values read like `key web.port: wrong type: want an integer, got a string (in quotes)` and `key supervisor.chattiness: "loud" is not valid (want one of quiet, normal, chatty)`. |

## Keys and models

| You see | Fix |
|---|---|
| `Gemini (AI Studio) rejected the key (HTTP 400: API key not valid. Please pass a valid API key.)`; the setup page adds `nothing was saved: fix the key marked above` | Copy the whole key again, or create a new one at <https://aistudio.google.com/apikey>. |
| `Gemini (AI Studio) says the quota is used up (HTTP 429: …) — wait for the quota to reset or raise it` | Wait for the reset (Google's daily quota resets at midnight Pacific time), turn on billing for the key's project, or use another voice ([models.md](models.md)). |
| `The orchestrator's Gemini quota is used up until …` | The daily quota resets at that time. Until then sheepdog asks Gemini at most every 30 minutes, so turning on billing works within half an hour. To go on now, add a DeepSeek or Anthropic key with `sheepdog setup`, pick another Gemini model (the daily quota is per model), or turn on billing. |
| `Gemini (AI Studio) unreachable: … — check the network` | No route to Google. Check the connection or proxy. |
| `setup  no voice key yet, so the voice is off: run \`sheepdog setup\`` (from `sheepdog start`) and the voice page says "There is no voice key yet" | Save a key in `sheepdog setup`, or choose **No voice for now**. |
| `sheepdog status` shows `NOT connected: The voice cannot connect: …. Retrying in 5s.` | The daemon stays up and retries (5 s, doubling to 5 min). Read the reason in the line; fix the key or network. |
| `orchestrator` is `off` in `sheepdog status` | `brain.enabled = false`, or no key for the chosen orchestrator. The daemon answers with its own short sentences only. |
| `! … model … answered without calling the probe tool`, or a ✗ that says to check the model supports tool calling | That model cannot call tools reliably. Pick one that can ([models.md](models.md)). |

## herdr

| You see | Fix |
|---|---|
| `✗ herdr-tui … no herdr-tui on PATH and no socket at ~/.config/herdr/herdr.sock`, with the fix `install herdr-tui from https://github.com/herdrdev/herdr/releases and start it with herdr, then run sheepdog doctor again` | Run `herdr` to start [herdr-tui](https://github.com/herdrdev/herdr). Meanwhile `sheepdog demo` works. |
| `✗ herdr-core … herdr-core's socket … does not answer` | `herdr.backend` is `hc` but herdr-core is not running: start it (`hc server start`), or point `herdr.hc_socket` at its socket. |
| Agents never show up | `sheepdog status` shows whether the herdr backend is reachable (`herdr` line). Start it, then run `sheepdog doctor`. |

## Running it

| You see | Fix |
|---|---|
| `sheepdog is not running` from `sheepdog status`, exit 3 | `sheepdog start`. |
| `No log yet: … does not exist, so sheepdog has not run here yet.` | `sheepdog start`, then `sheepdog logs -f`. |
| `sheepdog did not start: it exited (exit status 1)` followed by `It printed:` | The lines after it say why (for example an invalid key). The log: `~/.local/share/sheepdog/logs/sheepdog.log`. |
| `sheepdog stop` says `sheepdog is not running` | Fine, nothing to stop. |
| `! env file … is readable by other users (0644)`, with the fix `chmod 600 ~/.config/sheepdog/.env` | Run the `chmod`. |
| The daemon keeps coming back after `kill` | The login service restarts it. Use `sheepdog stop`; it unloads the service. |
| `sheepdog doctor` says `project folders` needs access, or the phone lists no project folders | macOS has not let sheepdog into a folder such as Documents. Allow sheepdog in System Settings, Privacy & Security, Files and Folders (or Full Disk Access), then retry. Until you answer macOS's prompt the daemon skips that folder instead of waiting. |

## Browser voice page

| You see | Fix |
|---|---|
| No microphone prompt, or the browser blocks the microphone | On a Mac: System Settings, Privacy & Security, Microphone, then turn on your browser. Browsers ask per address, so `127.0.0.1:7777` and `localhost:7777` are separate. The microphone works only on `localhost`, `127.0.0.1` or an https address. |
| A quiet microphone is cut off | The page has a room-noise gate. Open `/voice?gate=off` to turn it off, or `/voice?gate_floor=0.008` to lower its floor. |
| The voice page says "There is no voice key yet" | Run `sheepdog setup` and save a key, or choose **No voice for now**. |
| "Pair this browser" or "Scan the pairing code again" | Show a new pairing code on the computer and press **Scan the code** ([browser.md](browser.md#open-it)). |

## iPhone and iPad app

| You see | Fix |
|---|---|
| `sheepdog pair: the daemon listens on 127.0.0.1 only, so a phone cannot reach it: …` | Phone access is off (the default). Run `sheepdog pair` in your own terminal, choose a phone and answer `y` when it asks, or turn on phone access in the Phone row of `sheepdog setup` or with **Turn on phone access** in the Mac panel ([phone.md](phone.md#pair)). |
| `sheepdog status` shows `0 registered` phones | Normal until a phone has connected and allowed notifications. |
| `403` opening `/setup` from the phone | By design. Open `http://127.0.0.1:7777/setup` on the computer. |
| The camera refuses to scan | Allow Camera for Sheepdog in iOS Settings (the app has an **Open Settings** button). |
| "This code was already used or has expired" | Each code works once, for 10 minutes. Show a new code on the computer and scan it. |
| The setup page never says the phone is connected, or `sheepdog pair` stays on "Waiting for the phone…" | The phone cannot reach the address the code opens. Put it on the same Wi-Fi, or choose **Anywhere, with Tailscale** with Tailscale running on both ([remote-access.md](remote-access.md#pair-a-phone-or-a-browser)). |
| Safari stays blank after you scan the code for **Anywhere, with Tailscale** | With an iOS Wi-Fi setting on, Safari does not show the certificate warning there. Choose **Same Wi-Fi** and scan again, or on the iPhone turn off **Settings ▸ Wi-Fi ▸ ⓘ ▸ Use Connectivity Assist**. The phone also needs the Tailscale app, switched on. |
| **Please scan again** | This phone was removed on the computer. Show a new code and scan it. |
| **Not verified** | Something on this network answered with a different certificate, so the app sent nothing. That happens on some hotel or office networks, and after Sheepdog was reinstalled or **Reset pairing** was used on the computer. Tap **Try again** on another network. If you reset the computer, scan its new code. If you did neither, do not continue on that network. |
| The computer "renewed its security certificate while this phone was away" | The phone was not used for the whole month before the yearly renewal. Scan a new code. |
| Offline, or works at home but not away | [remote-access.md](remote-access.md#troubleshooting). |
| The Local Network prompt was dismissed | iOS Settings, Sheepdog, Local Network on. |
| No sound from the voice | Check the computer: `sheepdog status` shows "NOT connected" with the reason ([Keys and models](#keys-and-models)). |
| The app talks, but the agents are empty | herdr is not running or not reachable: run `sheepdog doctor` ([herdr](#herdr)). |
| No notifications | Allow notifications for Sheepdog in iOS Settings, and check the `push` line of `sheepdog doctor` ([phone.md](phone.md#notifications)). |
| An agent's window is a snapshot, not live | The live window needs herdr-tui 0.9.2 or later, or herdr-core, and an up-to-date Sheepdog on the computer. |

## Show screen

Every failure opens a page in the app with the reason and the fix:
[When it does not connect](show-screen.md#when-it-does-not-connect).

| You see | Fix |
|---|---|
| No Show screen button for a Mac | The app has not seen that Mac answer yet: turn on Screen Sharing (System Settings, General, Sharing), wake the Mac, and reopen its page. A Linux computer has no Show screen. |
| Can't reach the Mac, or the picture can't get through | Show screen needs UDP 5900 to 5902 to the Mac and, over Tailscale, a direct path ([remote-access.md](remote-access.md#show-screen-away-from-home)). |

## Mac panel and Sheepdog.app

See [mac.md](mac.md#if-it-does-not-work) for the panel, the menu-bar app, the
microphone and notifications on the Mac.

## Update, uninstall, data

| You see | Meaning |
|---|---|
| `No published release found for kccarlos/herdr-sheepdog: the repository is private or has no release yet.` then `Nothing to update to; check again later.` | `sheepdog update`, exit 0: there is nothing newer. |
| `Could not check for a new release: …` then `Check your internet connection and try again.` | `sheepdog update`, exit 1: offline or rate-limited. |
| `Delete the event log (…) and the orchestrator's transcripts (…)? [y/N]` | `sheepdog data clear` asks first; `n` deletes nothing. Stop the daemon before running it. |
| `To remove the program: rm …` and `herdr plugin uninstall kccarlos.sheepdog` | The last lines of `sheepdog uninstall`: it never touches herdr-tui's plugin registry, so run that command yourself. |

## Report a bug

```sh
sheepdog doctor --report --out sheepdog-report.md
```

The report holds versions, OS, the config (secrets masked), the names (never the
values) of the env file's keys, the doctor results, `status` and the last 200
log lines. Every key and token is replaced by `[REDACTED]` and your home
directory shows as `~`. Read it, then attach it to a
[GitHub issue](https://github.com/kccarlos/herdr-sheepdog/issues/new/choose).
Agent screen text can appear in logs, so look before you post.

When Sheepdog shows a question wrong, or says that it can't read an agent's
screen, click or tap **Sheepdog read this wrong** next to it (browser, iPhone
and iPad). A page shows the agent's screen as Sheepdog read it, what it made of
it, and the versions. Sheepdog hides what looks like keys, passwords and
addresses, but can miss some. Names, code, paths and passwords without a label
can still be in it, so read every line before you **Copy** it into an issue: an
issue is public. Sheepdog sends it nowhere.

In the iPhone app, tap the flag button (**Mark this moment**) at the top right
right after something goes wrong, and pick what happened. Your computer records
the mark and a snapshot of the last 30 seconds in its event log. Say in your
issue when you tapped it.
