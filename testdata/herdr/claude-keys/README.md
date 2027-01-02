# The keys of Claude Code, tried in a terminal

What the keys in front of the key bar do in Claude Code 2.1.358, each before and after
its bytes went in (2027-01-01, Linux, 100 by 40 in tmux, not in herdr; a made-up folder
name). The model was a local stand-in that only sends the same few words, a `sleep` and
two tasks: no account, no key and no network.

| file | bytes | what it shows |
|---|---|---|
| `stop-*` | `1b` | "esc to interrupt" under the line; then "Interrupted" and an empty line |
| `background-*` | `02`, once | "(ctrl+b to run in background)"; then "command moved to the background". With `TMUX` set the hint says "twice", and once still does it: the second is for tmux itself. While only words stream, it does nothing |
| `tasks-*` | `14` | "ctrl+t to hide tasks"; then the list is one line, "ctrl+t to show tasks". The task tools were switched on for this (`CLAUDE_CODE_ENABLE_TASKS=1`, `CLAUDE_CODE_ENABLE_TODO_TOOLS=1`). Without tasks it does nothing |
| `details-*` | `0f` | "Showing detailed transcript · ctrl+o to toggle"; it has no line to write in |
| `rewind-*` | `1b 1b` in one write | the page "Rewind"; 150 ms apart does the same |
| `rewind-draft-*` | `1b 1b` | with words in the line there is no page: the words are gone |
