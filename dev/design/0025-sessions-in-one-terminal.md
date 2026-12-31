# 0025. Several sessions in one terminal

Design record · Implemented in the daemon and the web app; the app's part is written but not yet built on a Mac · Checked on Linux with Claude Code 2.1.358 on 2026-12-27

`claude remote-control` runs in one terminal and starts one process per session below it. Sheepdog showed one card for all of them: state Unknown, with the first session's chat. Now **each session has its own card, to look at only**.

## 1. Which terminals

Claude Code writes `~/.claude/sessions/<pid>.json` for every session. One rule reads it:

> The terminal's foreground process is `claude remote-control`, and every topmost session below it says `entrypoint: "sdk-cli"`. Those are the terminal's sessions.

- **Remote-control:** the program is called `claude` and its first argument is the subcommand or one of its other names (`rc`, `remote`, `sync`, `bridge`; tried with 2.1.358). An option before it is not looked through.
- **Topmost:** nothing below a session is looked at. A `claude -p` that a session runs in its shell is that session's work.
- **Live:** the file's `procStart` is the process's own start, so a file left behind under a reused pid does not count. A half-written file keeps the card of the look before.
- **One session is no special case.** One child gives one card. Two processes with one session are one card.
- **It fails to the old behaviour.** Should Claude Code rename the subcommand or `sdk-cli`, the terminal shows as before this record.
- **Why the files alone are not enough.** Two files can be a `claude` put aside with Ctrl-Z and a second one. And `sdk-cli` is inherited: Claude Code gives `CLAUDE_CODE_ENTRYPOINT` to the shells it runs, so a herdr started there passes it on, and a `claude` behind `npx` or `op run` would look like a carrier. An ordinary terminal would lose its keys. The arguments of the foreground process rule both out.

## 2. A card

| | |
|---|---|
| Id | `<pane id>.<session id>`. Looked up whole, never taken apart |
| State | `busy` is working, `idle` is idle, anything else unknown, listed under **Running**: it is alive, and no more is known. No transcript or screen is read for it |
| Waiting | `waiting` is listed under **Needs you** and counted there, with "Waits for you. Answer it where you started it." Its state stays unknown, so that no client takes it for a prompt it can answer: there is no question, button, notification or voice. The app shows it as Blocked. The word was seen on 2026-12-31 with 2.1.358 while an **ordinary terminal session** showed a permission question; not yet under remote-control |
| Name | the file's `name`, unless `nameSource` is `derived`; else the first line of what the user first said, secrets masked, at most 40 characters; else the folder and the first four characters of the session id. Two equal names get those characters too |
| First words | what the chat shows first of the user, by the chat's own reading: no rule of their own, but that a line beginning with `/` or `!` is a command. Only the first 256 KiB of the record are read, until there are words, then never again for that session |
| Works | chat and its pictures, last message, changes, files, all from the session's own id and folder |
| Refused | every other `/api/agents/{pane_id}/…` route: `403`, `reason: "view_only"`, one sentence. The list names what is allowed, so a new route is refused until somebody adds it. In a phone shell, chat and last message also need the shell switch; changes and files stay without it, as for an agent there |
| `/clear` | gives the session another id: its card is replaced, and an open page says that this one is not running any more |

**The cards are not in the state table.** `GET /api/state` adds them when it answers. So nothing that acts on agents can meet one: the voice does not know them, no notification or banner speaks of them, and the factory, which finds its workers by their labels in herdr, cannot take one. Announcing them would need a transition, a question and a voice name for each; none of that is free, so it is left out.

**The terminal** stays in `agents`, marked `sessions: n`, and out of the counts. Clients leave it out of their lists, unless it needs the user, and reach it by the card's `terminal`. It has no chat of its own any more, so it opens on its terminal.

## 3. When it is read

Every 5 seconds while a client listens to `/events`, and after a `GET /api/state`, which answers with the look before and does not wait. Only when that look is more than 30 seconds old, as after a time with nobody listening, or there is none, is the next one waited for. One look at a time, at most one in 2 seconds, at most 1 second long, with one reading of the processes for all terminals. When no session file says `sdk-cli`, nothing else is asked, so most people pay for one look into a folder. A change is told as `agent.attention`, which every client already answers by reading the state again. A herdr that does not answer leaves the cards as they were.

## 4. Older apps

App 0.2.32 ignores the new fields and escapes the id as any other. It shows the cards, with a composer that the daemon refuses in a sentence, and the terminal's card beside them under Not running. A session with no known state is there too: that app does not know the group. An app from before the waiting state lists such a session under Needs you, with the state Unknown.
