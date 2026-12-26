# Transcripts for the tests

All are written by hand, small, in the shape each program writes; none is a real session.

| folder | shape taken from |
|---|---|
| `claude`, `codex` | our own `~/.claude` and `~/.codex` (dates in `parse.go`) |
| `agy` | [yetone/alma](https://github.com/yetone/alma) at 75c9290d2, which reads agy 1.5 to 1.6 (`server-go/internal/herdrtranscript/parse_agy.go`, `agysession.go`) and agentgrep's notes on agy 1.5.30. No line is copied. Compared with five sessions of agy 1.6.4 (2026-12-26); none of them had a step cut short |
| `grok` | the source of Grok Build, [xai-org/grok-build](https://github.com/xai-org/grok-build): `xai-grok-active-sessions` and `xai-grok-sampling-types/src/conversation.rs`. Compared with sessions of Grok 1.0.4 |
| `grokstore` | Grok Build 2, made by `grokstore.py`: the tables, keys and message parts of a Grok 2.0.25 session of our own (2026-12-26), and the root blob as [xurl](https://docs.rs/xurl-core/0.0.27/src/xurl_core/provider/cursor.rs.html) reads it in the same store of Cursor's command line. The order of the messages is not yet compared with a session of our own |
