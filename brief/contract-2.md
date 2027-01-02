# Contract of the second release: links, pills, the thread beside the project, suggestions in the terminal

Checked against `tmp/b9-engine` (734abc01) and `tmp/b9-ios` (b32ad38b). Pictures: `release-2/png/`. Base: `decisions.md`, `review.md`.
**The engine does not change.** (review: true for the daemon; but `internal/projects/types_test.go` demands one Go type for each file in `testdata/`, so `links.json` needs its entry there, part L-web.) No new route, field or feature; it works with every computer that has release 1, and mostly with older ones.

Not in it: anything that writes to an ended thread, and its foot (release 3); state of a pull request; fuzzy names; swipe or slide between threads; a second thread beside the first.

## 1. Data: what is there, what is missing

| Needed | Today | Do |
|---|---|---|
| Titles and states of threads | `View.runs[].title`, `.status`, `.checked`, `.done/.of` | nothing |
| Files of a result | `result.paths`, `result.facts.paths[].found` | nothing |
| Pull request of a result | only as an address in `result.links` (the thread's `--link`) | read it from there. A pull request the thread did not name has no pill. `internal/web/pull_request.go` knows that of a **stopped agent's folder**, not of a thread: not used |
| Open a file when the agent is gone | not possible: files are read through a live agent (`/voice#agent/<pane>/file/…`, iOS `BrowserServices(.agent)`). Most finished threads have none after a while (review: the web also reads through the **lead's** agent when the thread had no copy of its own, `paintSheet`: `files`. iOS only asks the thread's agent, `ProjectSheets.swift` `agent`. iOS does as the web: then names are plain only for threads with their own copy, or when the lead is gone) | show the name as plain text, no chevron, no excuse. To read them later needs a route of its own: not in this release |
| Open suggestions in the terminal | `View.suggestions` (`old`, `items[].run`, `.blocked`, `.failed`) | read it |
| What else needs you, for "‹ Garden site" | web: `other` in `paintSheet` (`app.js`); iOS: the queue of `ProjectPageModel` | use those |
| Which columns fit | web `matchMedia` at 1100; iOS `size.width >= 960` | section 4 |

## 2. Names as links (part L)
One pure function in each client, one fixture **`internal/projects/testdata/links.json`** (written first, by part L).

Input: one prose message of the lead (after Markdown), `runs` with id and title. Output: ranges with a run id.
1. Titles that count: trimmed; with a Chinese, Japanese or Korean character at least 6 characters (spaces not counted); otherwise at least 2 words. Decided: a shorter title (at least 2 characters) counts only where it stands in quotes ("…", “…”, 「…」, 『…』, 《…》), and the quotes stay outside the link. The same title at two threads (upper and lower case ignored): none of them counts.
2. Longest title first. A place that is taken is not looked at again.
3. Exact: same letters, upper and lower case as in the title, a run of white space counts as one space. No other likeness.
4. Borders, for each end of the title by itself: where it begins or ends with a letter or digit that is not CJK, the character beside it must not be a letter or digit **that is not CJK**, `_` or `-`. An end that is CJK needs no border. (review: with "no letter" an English title in Chinese text without spaces, `让New header继续`, was never found: Chinese characters are letters. That is how the owner writes. Also right for mixed titles.)
5. Only in plain text: not in code, code blocks, links, pictures, or the address of a link. Inside bold, italic, headings, lists, quotes and table cells yes. A title that crosses a border of styles is not found.
6. First time in each message only.
7. `t2 "New header"`, `t2 “New header”` and `t2: New header` become the link alone when t2 is that thread. With another number: no link for it. A bare `t2` stays text.
8. Only the lead's prose. Not your words, not thinking, tools, results, cards, notes.
9. Ended, closed and working threads alike. A void run is not in `runs`.

Look: sign of now, 15 px (Dynamic Type scaled), one narrow space, title in ink, medium, underline 1 px `--mut`. Sign and first word stay on one line. **The sign stands still**, also of a working thread (arc with its steps; starting: empty ring). Spoken: "New header, done, link".
A tap opens the thread as a row does. A changed state redraws the sign only, never moves the text or the scroll place.

Fixture cases: each rule yes and no; `让New header继续`; a title that begins Chinese and ends English (both review); title in title ("Links", "Check the links", "Check the links again"); `New header’s`; `New headers`; end of sentence; Chinese in Chinese text without spaces; emoji before; `&` and `<` in a title; 200 runs in a long message.

Web: **new** `web/projects/links.js`, `linkNames(html, runs, { id, item, signs })` (review: project id for the address, id of the chat item for a unique `data-k`, `runSign` and the spoken word) works on the HTML of `renderMarkdown`, walks tags and text (never a pattern over the whole), escapes the title first. Called from `chat.js` by one new option of `itemHTML`/`chatRows`. review: the option is `words: { html: (html, it) => html, of: string }`; `html` runs only when a row is drawn, `of` is made from ids and **titles** of the threads. `sync` compares `of` with `!==`, so for these rows it is one string (words of the item, `cut`, lost pictures, `words.of`), never a new object at each paint. States are not in it: a new state would put the whole message in again and drop a selection. `app.js` (P+W) changes sign and spoken word in place after `chat.paint`, at each `a.tl` whose state is another one. Sign: `runSign(run)` without the class `turns`. `<a class="tl" href="#p/t2" data-k="tl-<item>-t2" data-run="t2">` (review: unique, or the focus goes back to the first message that has the name).
iOS: **new** Kit `ThreadLinks.swift` (pure, on `AttributedString`), run **after** `ChatFiles.linked`, which takes strange links off. Address `sheepdog-thread:t2`; `OpenURLAction` in `AgentChatRows.prose` opens it. review, wrong before: the rows are cells (`UIHostingConfiguration`) and **do not get the page's environment** (`ProjectRowView.swift`, comment at `ProjectRowActions`). The row itself reads `chat.story?.detail.threads` (only a project has a `story`) and sets the environment value in `prose`, where `chatFiles` is set; the tap calls `chat.projectActions?.openThread`. Both exist, nothing is needed from P+I. Only an id that is in `threads` opens. The sign is an `Image` in the `Text` (`Text("\(Image…)\u{2060}…")`), drawn once per state, size and light/dark (review). "First time in each message": a message is drawn block by block, in several rows (`pieces`), and tables in `MarkdownTableView.inline`; so what was linked in the blocks and pieces before is counted first, the way `ChatFound.after` does it (review). Find in chat counts letters of the text: its ranges must be made before the signs go in: `Text(_:finding:)` in `ChatFindBar.swift` puts them in (review).

## 3. The page of a thread: pills (part P)
Under the state line, 44 px to touch, 32 to see:
- **"3 files"** / "1 file" (`result.paths`, without doubles). A tap opens the list under the pills, in place; again closes it. There is no other list of files. Each row: name in mono; `found:false` → "not found"; can be opened → chevron. Spoken: "3 files, closed".
- **"PR #42"** from an `https` address whose path ends in `/pull/N` or `/merge_requests/N` (with or without `/files`, `?…`, `#…`). review, because an agent wrote it: parse it with `URL`, never with a pattern over the text. No user name or password in it (`https://github.com@other.example/…`), N only digits, path `/<owner>/<repo>/pull/N` or `/<group…>/<repo>/merge_requests/N` with or without `/-` before the last two, then nothing or `/…`. On `github.com` and `gitlab.com` the pill says "PR #42"; on any other host it says the host too, "PR #42 · git.example.com". What does not pass stays in "Links" with its whole address. Spoken and as a tooltip: number, repository, host. In the list: "PR #8 in garden/forms". Two with the same address count once. One opens it in the browser; several: "2 pull requests", which opens a list like the files. Nothing is said about its state.
- Other links stay in "Links" as today; what is a pill is not repeated there.
- No files and no pull request: no row of pills.
- "In its copy" (commits, not committed) stays below.
- Foot: as built in release 1: one line, Chat, Terminal, Stop while open. review: the web also has "End agent" for an ended thread whose agent still runs (`threadFoot`); it stays.
- All of it at the largest text: nothing left out, pills below each other.

## 4. Beside the project (parts W and I)
The **thread** and the **brief of a suggestion** share one place, "the detail". Results, notes, settings stay what they are today (web: dialog under 1100, column from 1100; iOS: sheet).

### Widths
Measured is the place of the project page, not the screen.

| | Nothing open | Detail open |
|---|---|---|
| iPad ≥ 960 (review: see below the table) | conversation + "Where it stands" (320) | conversation + detail |
| iPad 860–959 | conversation | conversation + detail |
| iPad < 860 | conversation | detail alone |
| iPad, accessibility text sizes (review: `isAccessibilitySize`, all five, as the page does today: there its line and its question are rows of the text) | conversation | detail alone, any width |
| iPhone | conversation | sheet, as today |
| Web ≥ 1140 | list 280 (300 from 1500) + conversation + aside | list + conversation + detail |
| Web 1100–1139 | list + conversation + aside | conversation + detail; the list goes |
| Web 860–1099 | conversation | conversation + detail |
| Web < 860 | conversation | detail alone |

**Decided 2027-01-02: take the numbers proposed here for the iPad (they replace 860 in the table, the iPad rows only).** the sidebar of the iPad is 390 wide (`IPadRootView.swift`, `navigationSplitViewColumnWidth(390)`), not 320 as on the boards. So across with the sidebar an iPad 11″ has 804 to 820, an iPad 13″ 986. With 860 the 11″ **never** shows both unless the sidebar is hidden, and board BesideIPad11 cannot happen. Proposed for iPad: from **780**, conversation at least 400, detail 380 to 520 (both wider than an iPhone's page). Then 11″ across gives 424 + 380, and upright (834) 454 + 380. A call's column (`CallColumn`) takes its width from the same place. The web keeps its numbers.

Detail = 42 % of conversation + detail, at least 400, at most 520; the conversation never under 460. With text enlarged in the browser: media queries in `em` are not used; under 460 px × zoom the browser itself gives the smaller layout.

"Where it stands, Threads, Notes" is replaced by the detail and comes back when it closes. iPad: the button that hides the side column hides only that; it is not shown while a detail is open.

### What stays
- Opening, closing, changing the thread: 150 ms fade of the detail, none with Reduce Motion. No slide. The conversation keeps its first visible line (not the scroll number: the width changes), the draft, and a question card above the field.
- The row and the link of the open thread are marked (`--chosen`, grey words on it `--muted-deep`; review: `--sel` is only the boards' name, and `--muted` on it has 3.8:1; `aria-current="true"` / selected trait), in the conversation and nowhere twice in one row. review: compared by the thread, not by the address: the row of a started suggestion leads to `#p/s4`, its name to `#p/t5`. Set on the elements after drawing, not in the HTML.
- Turning, Split View, resizing, hiding the sidebar: columns change, what is open stays open, also where you were in it. Sheepdog never hides the sidebar itself.
- A suggestion that starts while its brief is open: the detail becomes the thread (as today).
- Not read yet (reload, a link, the iPad's remembered place): title "Thread", body "Reading the project…". Never "not here" before the project was read (review: `ProjectThreadSheet` says it at once today). No answer: what was there last, and the offline line of the page on top when the detail stands alone.
- The thread is gone from the record: "This thread is not here any more." and the way back.
- The iPad remembers the open detail per window only (`@SceneStorage`), until another project is opened.

### Back and keyboard

| | Web | iPad |
|---|---|---|
| Open | `#p3k9/t2` as today, one step of history. Another thread while one is open: **replace**, so Back leaves the detail and does not walk through all threads (review: the click handler does it with `location.replace`, not for ⌘, Ctrl, Shift or the middle button; also in `d.agent`. A replaced step must leave `before` alone: `hashchange` sets it to the last thread, then `leave()` takes its other way and leaves the project twice in the history, so Back does nothing once) | state of the page |
| Close | x, Escape, Back | x, Escape, ⌘. ; alone: also "‹ Garden site" and the swipe from the left edge |
| Alone | no x, at the top left "‹ Garden site" | the same |
| Reload, a link | opens both; x then goes to the project (`leave()` today) | |
| Focus after opening | title of the detail | VoiceOver: title |
| Focus after closing | the row or link the **last** one came from (review: `opener` is only set when nothing was open), else the title of the project | the same |
| Tab order | list, conversation, field, detail | the same |
| Enter on a row | opens | opens |
| Typing | the field keeps the focus when a thread changes by itself; a new question never takes it | |

Escape closes one thing at a time: picture, change, menu, drop, **own answer**, detail. (Today `route.part` comes before `own`; in one column that is right, beside it the nearer one is the field with the focus: when the focus is in the field, `own` first.)

"‹ Garden site" has the orange sign when something else in this project needs you; spoken "Garden site, something needs you". Then the `other` line in the thread goes away in one column (it says the same) and is not needed in two (the card is visible).

A question of the open thread: in two columns the card stands over the field of the conversation **and not** in the detail; there "Needs you" with "Answer it in the conversation.". review: the card shows one question of a queue, and that can be another one. So opening a thread that asks puts its question in front (`picked`, `front`), not while you write an answer; and the sentence is a button that does the same and moves the focus to the card. One column and iPhone: the card in the detail as today. One question never has two cards on the screen.

### Web (part W)
- `two = matchMedia('(min-width: 860px)')` (review: `beside` is taken in `app.js`), `three = (min-width: 1140px)`; `wide` (1100) stays for list and aside. review: between 1100 and 1139 with a detail the list is hidden, so everything that asks "is the list there" needs `wide && !(detail && !three)`: `paintList` (cards in the list), `shows` of the call bar, `#to-list` (hidden from 1100 today), the left edge of `.edit-full` (280 from 1100).
- The detail is a **new** `<section id="detail" aria-labelledby="detail-title">` in `.pj`, not `#sheet`: a dialog that is sometimes one and sometimes a column is where the focus got lost before. `paintSheet` gives its thread and brief part to **new** `detail.js`; the dialog keeps results, note, settings. review: the detail needs its own place for the question card (all rules for `#sheet-ask` in `style.css` and `app.js`), for an error (`project()` writes to `#sheet-error` only when the dialog is open) and, standing alone, for the pairing box (`#dock-pair` is on the covered page).
- `.pj[data-detail]` sets the grid: `860: minmax(460px,1fr) clamp(400px,42%,520px)`; `1140: 280px minmax(460px,1fr) clamp(400px,42% of the rest,520px)`. Under 860 the page is `display:none`, so `paintPage` must keep the scroll place itself (review: `chat.paint(null)` while covered does it, the chat puts its place back when it comes again; for another width `app.js` keeps the first visible row and its offset, `chat.js` does not), and the call bar moves to `#call-else` (`paint`: `$('page').hidden` is not enough, add "covered").
- `#line-open`/`#drop` in 860–1099: as today while nothing is open.
- From 600 to 859 the site header stays; under 600 it is hidden in a project, as today and on the board (review). "‹ Garden site" is the header of the detail.

### iOS (part I)
- `ProjectPageView.Sheet.thread` and `.suggestion` are a sheet only when `detail == nil` (iPhone). On iPad `@State detailItem`. review: rows are cells and see no `@State` of the page; which thread is open reaches them through `ProjectPageModel` (`@Observable`), for each window by its scene, as two windows share that model. **New** `ProjectColumns.swift`: pure `ProjectColumns.of(width:textSize:open:)` in the Kit with the table above, and the view that lays them out.
- `ProjectThreadSheet` and `ProjectBriefSheet` are split: content (**new** `ProjectThreadPage`, `ProjectBriefPage`) + today's `ProjectSheetFrame` on iPhone or **new** `ProjectDetailFrame` (x or "‹ Garden site") on iPad. review: the button "Show sidebar" (`detail.leading`) stays before "‹ Garden site" when the sidebar is hidden; it is the only way to it. `afterSheet` only matters for the sheet.
- Chat and Terminal push over the whole page as today; coming back shows the same detail.
- The conversation view keeps its identity when the columns change (same place in the tree, only widths differ), or it loses its place and the keyboard.

## 5. Terminal (part C)
`sheepdog projects garden`, `release-2/cli.txt`:
- Cards that are not `old`, rows without `run`, newest card first: sign `-`, title, second line `Line`; a row that did not start: "Did not start. " and its `failed.why` instead (review: `why` is a whole sentence; the same words as on the card). At most 3 rows, the card's most. review: also when two of three were started, the third is listed; `cli.txt` and the board leave it out. Also below a question (the branch `need`).
- Then "Read and start them on its page:" and the command, whenever rows were listed (review: today only with `Suggested > 0`, which is 0 while threads work). It starts none.
- `--plain`: after the other rows `suggested<TAB>title<TAB>line`. `--json` unchanged.
- The row `threads`: nothing to do (review: `one()` already shows it only when something needs you, and there the line with the numbers is not printed, so it must stay).
- Older daemon: no `suggestions`, nothing changes.

## 6. Parts that run at the same time
No file is in two parts. Whoever needs a line in another part's file asks that part.

| Part | Files | Needs |
|---|---|---|
| **L-web** links | new `web/projects/links.js` + test, `web/voice/chat.js` (the option) + test, `testdata/links.json`, `internal/projects/types_test.go` (review) | – |
| **L-ios** links | new Kit `ThreadLinks.swift` + test, `Sheepdog/AgentChatRows.swift`, `Sheepdog/CardViews.swift` (`MarkdownBlocksView.inline`, `MarkdownTableView.inline`), `Sheepdog/ChatFindBar.swift` (review) | `links.json` |
| **P+W web** pills and columns | `web/projects/{app,view,rows,suggest,parts,callbar}.js` (review: live rows and the brief are in `suggest.js`, glyphs in `parts.js`), new `detail.js`, `style.css`, `index.html`, their tests | calls `linkNames` in one line of `rows.js`; until it is there `(h) => h` |
| **P+I iOS** pills and columns | `Sheepdog/{ProjectPageView,ProjectSheets,ProjectSuggestionViews,ProjectRowView,ProjectPageModel}.swift`, new `ProjectThreadPage`, `ProjectBriefPage`, `ProjectColumns` (Kit and app), Kit `ProjectWords.swift` (pill words, pull request from an address), `ProjectsUITests` | `links.json` for the pull requests; nothing else (review) |
| **C** terminal | `cmd/sheepdog/projects.go`, `projects_test.go`, `docs/commands.md` (review) | – |

Pills and columns are one part in each client because both rebuild the same view of a thread. `style.css` for links (`.tl`, 4 lines) is written by P+W from the picture.
Order of merging: C and both L at any time; then the web; then iOS. New Swift files: the project file is made by the generator, no part edits it by hand.
review: paths of the app are `ios/Sources/Sheepdog/`, of the Kit `ios/Sources/SheepdogKit/`. Start all parts from one branch with b9-engine **and** b9-ios: b9-ios has the web of before the last repairs. Each part adds its own `changes/<name>.md`. A new UI test class also goes into `ios/scripts/ci-shards.txt` (P+I only). `links.json` is `{ "names": […], "pulls": […] }`: the cases for pull requests are in it too, so web and iOS agree.

## 7. Tests
- `links.json` in Go (is the file well formed), web, iOS with the same cases; a 100 KB message in under 20 ms.
- Pull request from an address: GitHub, GitLab with groups, `/pull/42/files`, `/pulls`, `http`, `javascript:`, a title "PR" in the address of another page.
- Pills: 0, 1, 12 files, doubles, not found, agent gone.
- Web widths 359, 859, 860, 1099, 1100, 1139, 1140, 1499, 1500: which columns, conversation ≥ 460, nothing wider than the window. Resize through all of them with a thread open and a draft: both still there, same first line.
- Web history: list → project → t1 → t2 → Back = project, and t1 → t2 → x → Back = list (review); reload on `#p/t2`, x = project; unknown `t99`; the same before the project was read (review); brief that becomes a thread.
- Focus: table of section 4, each row. Escape with an own answer and a thread open.
- A question of the open thread and one of another: one card, no double.
- The call bar with a thread alone; the change view over two columns.
- iPad UI test: 13 inch wide and upright, 11 inch, Split View half; sidebar on and off; turn with a thread open; largest text; hardware keyboard Escape; VoiceOver order; coming back from the terminal.
- iPhone: unchanged, except links and pills.
- Terminal: suggestions, one failed, an old card, `--plain`, without colours, 80 columns with Chinese titles, an older daemon.
- Pictures in the pull request: iPad wide with a thread, web 1280 and 900, light and dark.
