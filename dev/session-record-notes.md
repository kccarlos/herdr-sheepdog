# agy and Grok session records on the owner's Mac (structure only, 2026-12-26)

Checked against commit 0ff3f984. For the branch feat/project-thread-mfse2j.

## agy 1.6.4 (5 conversations): the parser matches
- Real `ERROR_MESSAGE` steps also have `error_code` (int); `agy.go` calls `ClassifyError(0, ...)` and drops it.
- No record had `truncated_fields` or a truncation marker, so the recovery from `transcript_full.jsonl` is unverified.
- `presence/<uuid>.lock` exists for only 1 of the 5; live discovery is not checked with a running agy.

## Grok 2.0.25: the parser does not match
- No `chat_history.jsonl` under `~/.grok`. `~/.grok/sessions/<encoded cwd>/` holds only `prompt_history.jsonl`.
- Those session ids are in `~/.grok/agent-host/sessions/<id>/`: `meta.json` (`origin: host-native`, `latestRootBlobIdHex`) and `session.sqlite`.
- SQLite table `cursorDiskKV`, keys `agentKv...`; some values are JSON with `role` system/user/assistant/tool and
  `content[].type` text/reasoning/tool-call/tool-result (`toolName`, `args`; file arguments are `path`). Message order not worked out.
- `active_sessions.json` was an empty list; `agent-host/session-leases/<id>.lock` may hold the pid.
- Not checked: which of the two stores a `grok` in a herdr pane writes. Old 1.0.4 records do match the parser.
