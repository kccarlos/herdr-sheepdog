#!/bin/sh
# Tests the command scripts/e2e/real-agent.sh starts each agent with (no CLI,
# daemon or network). Run: sh scripts/e2e/real-agent_test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
fails=0

check() { # check <name> <argument list> <grep -E pattern of one argument>
	if printf '%s\n' "$2" | grep -Eq -- "$3"; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails + 1)); fi
}

codex=$(NIGHTLY_CODEX_MODEL='' bash "$here/real-agent.sh" codex --print-command)
check "codex: writing needs an approval" "$codex" '^read-only$'
# Without this the model may never ask, and no prompt is shown.
check "codex: the task says to ask for escalation" "$codex" 'touch nightly-ok\.txt.*require_escalated'
# Without this a user's auto_review answers the prompt inside Codex.
check "codex: the approval comes to the screen" "$codex" '^approvals_reviewer="user"$'

model=$(NIGHTLY_CODEX_MODEL=some-model bash "$here/real-agent.sh" codex --print-command)
check "codex: the model can be chosen" "$model" '^some-model$'
check "codex: still asks with a chosen model" "$model" '^approvals_reviewer="user"$'

claude=$(bash "$here/real-agent.sh" claude --print-command)
check "claude: asks before every tool" "$claude" '^manual$'

[ "$fails" -eq 0 ] || exit 1
