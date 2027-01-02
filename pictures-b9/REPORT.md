# The new project pages in a real browser

Base: `654c133` (tmp/b9-engine). Chromium (preinstalled) with Playwright, scale factor 2. 2027-01-02.

**Short:** the card "Suggested threads" was unusable: it had a heading and a button, but no rows. That is repaired, and so are two layout faults. After the repairs no state is broken. Eight smaller findings are left for a decision.

## How

- **Real daemon, fake agents** (pictures `real-*`): `serve --herdr=mock` cannot start an agent, so it shows only creating and refusing. For the rest the daemon ran over the fake herdr of `internal/app/projects_test.go`, whose agents start and take commands. That harness is not in the repository. Two browsers, each paired, were open at once.
- **Fixtures** (all others): the pages, pairing and sign-in of the same real daemon; the answers for projects came from `internal/projects/testdata`, with times moved to today and texts changed for the long and hostile cases.
- The pictures are of the build with the repairs, reduced to 200 colours. Motion was off for the fixture pictures and on for the double clicks, the keyboard walk and the real daemon.

## States

Each row has 8 pictures, `<state>-<360|768|900|1280>-<light|dark>.png`; one is linked. I looked at 360 light of every project state and at a sample of the other widths and of dark. The rest were only checked by script: sideways scrolling, text outside the window, cut text, console.

| State | What | Result |
|---|---|---|
| [new-first](new-first-360-light.png) | No project yet: the form is the page, focus in Name | ok |
| [new](new-360-light.png) | New project beside other projects | ok; see F5 |
| [new-goal](new-goal-360-light.png) | With words: the button says Start | ok |
| [new-agent](new-agent-360-light.png) | Another folder, agent and model open | ok |
| [new-creating](new-creating-360-light.png) | Create pressed (Enter in Name), no answer yet | ok, button locked |
| [new-starting](new-starting-360-light.png) | Start pressed, no answer yet | ok, button locked |
| [new-no-folder](new-no-folder-360-light.png) | No folder chosen | ok, focus goes to the folder |
| [new-refused](new-refused-360-light.png) | Refused: folder taken | ok; the link to the other project was not in this fixture |
| [new-refused-many](new-refused-many-360-light.png) | Refused: ten projects | ok; see F6 |
| [new-no-answer](new-no-answer-360-light.png) | The server did not answer | ok, the second press sends the same key; see F7 |
| [empty](empty-360-light.png) | Empty project: Pick up recent work, Make a plan | ok; see F4 |
| [empty-starting](empty-starting-360-light.png) | A starter pressed, no answer yet | ok |
| [empty-not-sent](empty-not-sent-360-light.png) | The first agent did not start | ok, Try again and Change |
| [card](card-360-light.png) | Suggested threads, two ticked | **was broken, repaired (R1)** |
| [card-room](card-room-360-light.png) | Room for one only, one row blocked | ok after R1 |
| [card-none-free](card-none-free-360-light.png) | No room | ok after R1 |
| [card-blocked](card-blocked-360-light.png) | The lead is not running | ok after R1 |
| [card-starting](card-starting-360-light.png) | Start pressed, no answer yet | ok after R1; see F3 |
| [card-no-answer](card-no-answer-360-light.png) | Start pressed, connection lost | ok, not sent again |
| [card-refused](card-refused-360-light.png) | Start refused | ok |
| [card-started](card-started-360-light.png) | Started from here: one starts, one failed, one blocked | ok; see F3 |
| [card-other-device](card-other-device-360-light.png) | Started on another device while open | ok |
| [offline](offline-360-light.png) | The computer does not answer | ok, Start off |
| [old-card](old-card-360-light.png) | Old card, opened | ok after R1 |
| [brief](brief-360-light.png) | Brief of a suggestion | ok |
| [brief-refused](brief-refused-360-light.png) | Start this one refused | ok |
| [brief-old](brief-old-360-light.png) | Brief on an old card | ok |
| [ask-again](ask-again-360-light.png) | After Ask for it again | ok, words in the field |
| [zh](zh-360-light.png) | Long Chinese texts, card | ok |
| [zh-brief](zh-brief-360-light.png) | Long Chinese texts, brief | ok |
| [en](en-360-light.png) | Long English texts and one very long word, card | ok |
| [en-brief](en-brief-360-light.png) | The same, brief | ok |
| [hostile](hostile-360-light.png) | HTML in title, line, reason, chat | ok, shown as text, nothing ran |
| [hostile-brief](hostile-brief-360-light.png) | HTML in the brief and model | ok, shown as text, nothing ran |
| [nothing](nothing-360-light.png) | Nothing suggested | ok |
| [live-rows](live-rows-360-light.png) | Five threads the lead started, "2 more" open | ok |
| [list](list-360-light.png) | Eight projects: order and words | ok: question, waits for you, working, rest by time |
| [list-long](list-long-360-light.png) | Long and hostile names in the list | **was broken, repaired (R2)** |
| [mark-you](mark-you-360-light.png) | Mark on Projects: one needs you | ok; 360 is /factory, wider is the ⋯ menu of /voice |
| [mark-waits](mark-waits-360-light.png) | Mark: one waits for you | ok; see F8 |
| [mark-new](mark-new-360-light.png) | Mark: one is new | ok |
| [mark-none](mark-none-360-light.png) | Mark: nothing for you | ok, no mark |
| [unpaired](unpaired-360-light.png) | This browser is not paired | ok, Start off, pairing under it |

More pictures:

| Pictures | What | Result |
|---|---|---|
| [real-empty](real-empty-360-light.png), [lead-works](real-lead-works-360-light.png), [card](real-card-360-light.png), [started](real-started-360-light.png), [progress](real-progress-360-light.png), [returned](real-returned-360-light.png), [daemon-off](real-daemon-off-360-light.png), [daemon-back](real-daemon-back-360-light.png) | The whole way on the real daemon; 360 light and 1280 dark are the two browsers | ok |
| `text200-<state>-360-light.png` | Every project state at 200 % text | ok after R2; see F2 |
| [focus-box](focus-box-360-light.png), [focus-row](focus-row-360-light.png), [focus-start](focus-start-360-light.png) | Keyboard focus, 360 and 1280 light | visible; see F1 |

## Behaviour

| Check | Result |
|---|---|
| Double click on Start 2, Start this one, Create, a starter | one request each |
| Start pressed in two browsers at the same moment (real daemon) | two requests, each thread started once |
| No answer to Create, pressed again | the same idempotency key |
| Tab, Space, Enter, Escape through card and brief | every control reached; Escape returns to the row; Enter twice on Start sends once |
| Hostile text | no dialog, no script, no picture loaded |
| Sideways scrolling | none, at any width or at 200 % text |
| Console | no error of the page itself. The browser logs each refused request (401, 403, 404, 409, 503); these were expected |
| Daemon stopped, then started | says so, and comes back by itself in about 3 s |

## Repairs

| | Severity | Fault | Commit |
|---|---|---|---|
| R1 | **high** | The rows of the card had the class `sr`, which `/voice`'s stylesheet, also on this page, uses to hide words for screen readers. So no title, box or brief could be seen or clicked; "Start 2" started threads nobody could read. Live rows would also have had a stray green dot (class `live`). | `0a6f98e` |
| R2 | medium | In the list a long name on a "Needs you" card covered the question. At 200 % text and 360 px: Voice and Factory were outside the window, a name of two lines was cut at the top, Cancel lay over the title. | `63b85ae` |

`1b22efd` is the `changes/` entry for R2. R1 has none, as the card was not released. Each repair has a test that I saw fail without it. The tests for R2 read the stylesheet; `node --test` has no layout.

## Findings, not repaired

| | Severity | Finding |
|---|---|---|
| F1 | low | The focus ring of a row in the card lies on the first letters of its title, as the row has no space at the left. |
| F2 | low | At 200 % text and 360 px the chosen folder is "~/b…" beside the button (the line below names it in full), and thread names in live rows are cut. |
| F3 | low | The sign of "Starting" is a ring in the line colour: hard to see, most of all in dark. The word beside it says it. |
| F4 | low | "What should be done first?" is grey like the text below it. It gets the colour from `/voice`'s `h2`, so perhaps not on purpose. |
| F5 | low | When `/projects#new` is loaded directly, the focus is not in Name, as it is when you come from the list: the form is still hidden then. |
| F6 | low | For "Ten projects are open." the box of the goal gets the red border, though the goal is not wrong. |
| F7 | low | The name of the computer gets a capital at the start of an error: "Vm did not answer." for `vm`. |
| F8 | low | On /voice the mark is only in the ⋯ menu, so a project that waits for you (not a question) shows no mark until the menu is open. |

## Tests

| Command | Result |
|---|---|
| `make test-web` | 1573 pass, 0 fail |
| `go test ./internal/projects ./internal/docscheck` | ok |
| `go test ./internal/web` | 3 fail as this container is set: `TestSessionIsBehindTheGateOfItsTerminal`, `TestEventsTellOfSessions`, `TestCountsAndGroupsWithSessions`. `git init` stops there on `GIT_CONFIG_COUNT` from the container's environment. With `env -u GIT_CONFIG_COUNT`: ok |

## Not checked

- Safari, Firefox, a real phone, its keyboard, and a screen reader. iPhone, iPad and Mac apps.
- The words of a real lead: the fake agents have no transcript, so `real-*` pictures say "Sheepdog does not know yet which conversation this agent has open".
- A thread that fails to start on the real daemon; `card-started` shows it from the fixture.
- A card that gets old after a day by the clock, and a browser on another computer (scan to pair).
- 200 % text in dark and at 768 and 900 for every state. At 1280 I looked at five states before R2; no pictures of it are here.
- The full Go test suite.
