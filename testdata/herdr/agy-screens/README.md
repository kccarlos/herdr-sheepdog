# Screens of the Antigravity CLI (agy) from alma

From `desktop-native/internal/herdr/testdata/agy-screens/` of
[yetone/alma](https://github.com/yetone/alma) at commit 714e666c, under the MIT license in
[LICENSE](LICENSE). Changed here: the file names, and the error id in `quota-limit` is
zeros. The banner on top is left out and rules wider than 80 columns are cut to 80. All
are what a pane shows (`pane.read`, source visible). Our own captures of agy 1.6.4 are the
`agy-1.6.4-*` files one folder up.

| file | agy | date | what |
|---|---|---|---|
| `approval` | 1.5.25 | 2026-12-08 | "Run this command?", four numbered options |
| `question` | 1.5.25 | 2026-12-08 | `ask_question`, one single choice |
| `idle-list` | 1.5.25 | 2026-12-08 | idle, the last answer ends in a numbered list |
| `idle-list-60col` | not given | 2026-12-08 | the same in 60 columns, modelled on a report, not captured |
| `multi-question` | 1.5.26 | 2026-12-10 | two questions, the first with boxes to tick |
| `subagent-approval` | 1.5.27 | 2026-12-10 | a subagent's command waits in a panel over the input box |
| `file-permission` | 1.5.27 | not given | a new file outside the workspace |
| `question-wrapped` | 1.5.30 | 2026-12-13 | long options in 100 columns, wrapped back to the first column |
| `question-cjk` | 1.5.30 | 2026-12-13 | the same in Chinese in 80 columns, options below their numbers |
| `startup-box`, `startup-ready` | 1.5.30 | 2026-12-14 | just started, before and after the hint in the input box |
| `quota-limit` | 1.6 | 2026-12-18 | three options without numbers, each with a line that says what it does |
| `trust-folder` | 1.6.1 | 2026-12-21 | the folder trust question in 120 columns |
| `skills-panel` | not given | 2026-12-23 | `/skills` open under the input box, modelled on a screenshot, not captured |
