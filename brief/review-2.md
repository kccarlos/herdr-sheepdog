# Review of release 2 (links, pills, two columns, terminal), 2027-01-02

Independent, by reading: contract-2, decisions, all 16 pictures, cli.txt, and the code at `tmp/b9-engine` 734abc01 and `tmp/b9-ios` b32ad38b. Nothing was built, run or opened in a browser. Repairs in `contract-2.md` carry "review:".

**Verdict:** the direction is right and close to Claude's Projects: one line for each thread, names with a live sign, the thread beside the chat. Better than Claude: pills at the top, no panel over the chat at middle widths, separate words for states. One decision is open (M1). The other MUST items are repaired in the contract.

## MUST
| # | What | Fact | State |
|---|---|---|---|
| M1 | **iPad 11″ across never shows two columns with the sidebar open.** The boards draw the sidebar 320 wide; it is 390 | `IPadRootView.swift`: `navigationSplitViewColumnWidth(390)`. 1194 − 390 = 804, under 860. 13″: 986, fits | **Open.** Proposal: iPad from 780, conversation ≥ 400, detail 380 to 520. Also gives two columns upright at 834 |
| M2 | Thread names on iOS would get no data: the page's environment does not reach the rows | `AgentChatList.swift:219` `UIHostingConfiguration`; comment at `ProjectRowActions` says so | Repaired: read `chat.story`, tap through `chat.projectActions` |
| M3 | An English title in Chinese text without spaces was never found ("no letter" before or after; Chinese characters are letters). The owner writes like this, see claude-thread.webp | contract section 2, rule 4 | Repaired, two fixture cases |
| M4 | "PR #42" hid the host: `https://other.example/x/pull/42` and `https://github.com@other.example/…` looked like GitHub | `result.links` is free text of an agent (`commands.go` cmdResult) | Repaired: parsed address, no user part, strict path, host shown unless github.com or gitlab.com |
| M5 | Replacing the history step broke closing: after t1 → t2, x leaves the project twice in the history and Back does nothing once | `app.js` `leave()` compares `before`, which `hashchange` sets to t1 | Repaired, test added |
| M6 | `links.json` alone makes the Go tests fail | `types_test.go` `TestSamplesAreTheTypes` counts the files in `testdata/` | Repaired: in part L-web |
| M7 | The interface between L-web and P+W was not enough: no project id, no id of the message, and a new state would redraw the whole message (selection lost) | `chat.js` `sync` compares `of` with `!==` | Repaired: option, arguments and who changes the sign |
| M8 | "Answer it in the conversation." could stand beside the card of **another** question | One card for a queue: `paintDock` `picked`, iOS `front` | Repaired: opening brings its question in front; the sentence is a button |

## SHOULD
1. Terminal: the rule for the row `threads` was wrong. `one()` shows it only when something needs you, and there the line is not printed, so the numbers would be lost. Repaired: no change there.
2. Terminal: with two of three started, the third is still open and must be listed. `cli.txt` and the board leave it out. Words "Did not start. …" as on the card. Contract repaired, board not.
3. Loading: after a reload or from the iPad's memory the thread says "not here any more" before the project was read. Repaired: "Reading the project…".
4. Web 1100 to 1139 with a thread: the list is hidden, but the call bar, the list's cards, `#to-list` and the change view still think it is there. Repaired.
5. Web in one column: pairing box, errors and the question card need a place in the detail, or an unpaired browser meets dead buttons. Repaired.
6. Files: iOS reads only through the thread's agent, the web also through the lead's. The same on iOS makes plain names much rarer. Repaired.
7. Text size: "the 3 largest" against `isAccessibilitySize` (five) in the page. Repaired: five.
8. Contrast: grey words (`--muted`) on the marked row have 3.8:1. Use `--muted-deep` (4.8:1). Computed from `tokens.css`. Other pairs I computed are above 4.5.
9. iPad in one column with the sidebar hidden: keep "Show sidebar" before "‹ Garden site". Repaired; the board lacks it.
10. Short Chinese titles (four or five characters, `修复链接`) and titles of one word never become links. Allow any length when the title stands in quotes (“…”, 「…」), or after `t2`. Not changed: a design choice.
11. Older, not of this release: a link in the lead's prose can say one address and lead to another (`[github.com/x](https://other…)`), in every chat. Claude shows the host behind such a link. Worth a task of its own.

## Links: what holds
- Web: `renderMarkdown` escapes first and links only http(s). iOS: `ChatFiles.linked` takes off every other scheme, and `ThreadLinks` runs after it, so an agent cannot write `sheepdog-thread:` itself.
- A name leads only to a thread of this project, and `t2 "Other name"` gives no link.
- Terminal: `style.Clean` cleans plain rows (`tabs`); new rows must use `tabs` and `Rows`, never print directly.

## Boards: changes to draw
| Board | Change |
|---|---|
| BesideIPad, Dark, Brief, Question, IPad11 | Sidebar 390, not 320; then 11″ with the numbers that M1 decides |
| All with an open thread | The name in the lead's words is marked too, as the contract says; now only the row is |
| BesideIPadOne | "Show sidebar" before "‹ Garden site" |
| BesideQuestion | "Answer it in the conversation" as a button, 44 pt |
| ThreadPage, fourth | Pill and row for a pull request on another host |
| Cli, `cli.txt` | After two were started: the third row; "Did not start." with a full stop |
| Missing | Reading, offline, "not here any more", ended without a result, a project in the archive with a thread open; web with "End agent". Words are enough for the builders, but take real pictures of them |
| Missing in dark | One column, question, brief, 360. Same tokens, so real pictures are enough |

Good as they are: order on the thread's page, one filled button at most, pills 32 to see and 44 to touch, largest text (nothing cut), 360 wide, dark.

## States
| State | Drawn | Described |
|---|---|---|
| Nothing (no files, no pull request) | no | yes |
| Loading | no | now |
| Error, offline | no | now, in part |
| Needs you | yes, two columns | yes |
| Ended | done and returned | yes; stopped, failed, quiet as in release 1 |
| Archived | no | no: the page of today; no Start, no Stop, files and links open |

## The open questions
- **Card only in the conversation (two columns): yes.** Two equal cards side by side ask twice. With M8 it is always the right card. In one column and on iPhone it is in both places, as the owner asked.
- **Plain file names when no agent can read them: yes**, with SHOULD 6. No excuse is needed; "Its terminal is closed." is on the page already.
- **A second thread replaces the history step: yes.** Back means "out of the thread". With M5.

## Do the five parts share a file?
As written, no file was listed twice, but needed files were missing: `types_test.go`, `ChatFindBar.swift`, `suggest.js`, `parts.js`, `callbar.js`, `docs/commands.md`. They are added, and still none is in two parts. All parts must start from b9-engine and b9-ios together: b9-ios has older web files.

| Part | Now? | Why |
|---|---|---|
| L-web | yes | Interface and Go test are fixed. Write `links.json` first |
| L-ios | yes, after `links.json` | Data and tap exist in `AgentChatController`; needs nothing from P+I |
| P+W web | yes | Widths hold on the web. The biggest part; history, focus and covered page need the listed tests |
| P+I iOS | **no, until M1 is decided** | The numbers of `ProjectColumns` and their tests depend on it. Pills and the split of sheet and page can begin |
| C terminal | yes | `View.suggestions` is there; one file and its test |
