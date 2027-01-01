# Safety

**What Sheepdog does on its own, and what it never does.**

- **Approvals need your words.** A worker's approval prompt is answered only on
  your own recorded words (or a tap) in that turn, with a key from the prompt's
  own options. Code enforces this, not a prompt.
- **In a voice call the agent's own program hears you.** An approval counts there when
  you tap it, or say it to that program; Sheepdog does not check what you say. Another
  agent's question takes only a tap, and the call's microphone is shut while it is open.
- **Words typed on a card never approve a permission.** **Decline and send** presses
  No and nothing else; the words go later, as a message, and never into a question.
  An answer you type goes only into the question on the card: Sheepdog reads the
  screen before and after each step, and stops when something does not fit. Only
  your own app and web page can send them, not the voice and not an assistant.
- **Instructions go out without a confirmation step**, right after being echoed
  back. The worker's approval prompts are the safety gate.
- **Investigations are read-only:** a separate run of the agent's CLI.
- **Stop works at once.** The daemon acknowledges a bare "stop", "wait" or
  "cancel" and interrupts what is in flight. "Never mind" is not a stop.
- **Network:** this computer only by default. From elsewhere,
  TLS and paired devices only, each with its own P-256 key
  ([remote access](remote-access.md), [what protects it](data.md#who-can-reach-sheepdog)).
- **Measured:** every change is checked, before it merges, for actions beyond
  your words
  ([evaluation](../dev/eval/README.md)).

**Claude Code or an AI personal assistant** that you connect can, through
Sheepdog, at most ask for the status and propose a plan. Only you can start it,
approve or answer.

**Read the plan as if a stranger wrote it.** It may hold an instruction that was
picked up from a web page, and once you press Start, an agent follows it.

## Never run workers fully auto-approve

The worker's prompts are the only gate between what you say and changed code.
Do not point Sheepdog at an agent started with these:

| Agent | Flags to avoid |
|---|---|
| Codex | `--full-auto`, `-a never` or any config that turns prompts off |
| Claude Code | `--dangerously-skip-permissions`, `--permission-mode bypassPermissions` |
| agy (Antigravity CLI) | `--dangerously-skip-permissions`, `--mode accept-edits` |
| Any other | its "skip all approvals" flag |

For Codex, `codex --sandbox read-only -a on-request` prompts for file changes
and commands.

## Factory

The [factory](factory.md) is different: its agents run **without approval
prompts** and it merges pull requests that pass. Instead, each task has its own
git worktree, independent reviewers read every change without changing it,
GitHub CI runs on every pull request, and the decisions that matter (a gate, an
early merge, a setting change, a paid key) wait for you, and only you can answer.
Those questions have no Approve button on the Lock Screen.
[How the factory stays safe](factory.md#how-the-factory-stays-safe).

## Known limit

herdr reports an agy agent waiting at its own approval prompt as done, not
blocked. Sheepdog reads the screen to find the prompt, so it tells you only once
the agent has stopped there. A subagent's approval, a question with boxes to tick
and a prompt whose options Sheepdog cannot tell apart have to be answered in agy's
terminal; Sheepdog says so and gives no buttons. Of a command with many lines agy
shows only the first ones: a card then says that it can't read the command. When
agy stops at a screen Sheepdog does not know, it asks you to look at the terminal.
The exception is a screen agy draws under its input box: if Sheepdog does not know
that one, it can still say the agent finished.
