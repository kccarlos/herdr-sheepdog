# Safety

**What sheepdog does on its own, and what it never does.**

- **Approvals need your words.** A worker's approval prompt is answered only on
  your own recorded words (or a tap) in that turn, with a key from the prompt's
  own options. The code enforces this rail, not a prompt.
- **Instructions go out without a confirmation step.** The orchestrator sends
  an instruction right after echoing it back, so the worker's own approval
  prompts are the safety gate.
- **Investigations are read-only.** Background questions run a separate,
  read-only invocation of the agent's CLI.
- **Stop works at once.** A bare "stop" (or "wait", "cancel") is acknowledged
  by the daemon and interrupts what is in flight. "Never mind" is not a stop.
- **Network:** loopback by default; off this computer, TLS and paired devices
  only (each with its own P-256 key). See [remote-access.md](remote-access.md).
- **Measured, not assumed:** "Safe" (no action beyond your words) is one of four
  numbers every change is checked against before it merges
  ([the evaluation notes on GitHub](../dev/eval/README.md)).

**Claude Code or an AI personal assistant** that you connect can, through
Sheepdog, at most ask for the status and propose a plan. Only you can start it,
approve or answer.

## Never run workers fully auto-approve

The worker's own approval prompts are the only gate between what you say and
changed code. Do not point sheepdog at an agent started with one of these:

| Agent | Flags to avoid |
|---|---|
| Codex | `--full-auto`, `-a never` (or any config that disables approval prompts). `codex --sandbox read-only -a on-request` prompts for file changes and commands. |
| Claude Code | `--dangerously-skip-permissions`, `--permission-mode bypassPermissions` |
| agy (Antigravity CLI) | `--dangerously-skip-permissions`, `--mode accept-edits` |
| anything else herdr supports | its own "skip all approvals" flag |

## Factory

The unattended [factory](factory.md) is different from the agents you manage by
voice: it starts its coordinators and workers without per-command approval
prompts, and it merges pull requests that pass. Its safety comes from other
rails instead: each task works in its own git worktree, independent reviewers
read each change without changing it, GitHub CI runs on every pull request, and
the decisions that matter (a gate, an early merge, a setting change, a paid key)
wait for you, the owner, and only you can answer them. A push for a factory
question has no Approve button on the Lock Screen. The details are in
[How the factory stays safe](factory.md#how-the-factory-stays-safe).

## Known limit

herdr reports an agy (Antigravity CLI) agent as done, not blocked, while it
waits at its own approval prompt. Sheepdog finds these prompts by reading the
agent's screen when herdr says it is done, rather than from herdr's status, so
it tells you about an agy question only once the agent has stopped at it.
