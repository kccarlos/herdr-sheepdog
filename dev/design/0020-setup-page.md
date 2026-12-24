# 0020. The setup page: one question, then four rows

Design record · Implemented (PRs 1 to 3; PR 4, the two lists in Custom, not built); accepted on 2026-12-22 · Code claims checked on 2026-12-22 against #1097, before it merged

The owner agreed to it on 2026-12-22, after a second reviewer had read the code against it; the [answers](#answers-of-the-owner) are at the end.
All twelve boards are on the [design canvas](canvas/README.md), page "Website & first install", section D. They are not in its export yet; three of them are here.

| First visit | A wrong key |
|---|---|
| ![First visit: four choices, Free trial open with one key field and Start](setup-page/first.jpg) | ![DeepSeek open: the message sits under the rejected key, the other key is accepted](setup-page/wrong-key.jpg) |

![The running page: Talk to it, then the rows Models, Phone, Start at login and Checks](setup-page/running.jpg)

## The idea

1. One question: "How do you want to use Sheepdog?" Free trial, DeepSeek, Claude, Custom.
2. The choice you pick opens and asks only for the keys it needs. Then **Start**. A new computer shows nothing else.
3. After that the page is **Talk to it** and four rows: Models, Phone, Start at login, Checks. A row with steps opens [alone on the page](#one-flow-at-a-time); Checks opens in place.

Everything else is still there: in a row, under **More**, or in **Custom**.

## 1. Words and controls

Counted in headless Chrome at 1280 px, on the real page with made-up data. A control is a visible input, list, button, link or fold.
Today's numbers leave out the page header (4 words). Mine include it (2 words).

| Today, by step | First visit: words / controls / height | Set up (Claude, phone on, 1 device) |
|---|---|---|
| 1 Models | 255 / 22 / 1321 px | 337 / 29 / 1848 px |
| 2 Checks | 9 / 1 / 114 | 50 / 1 / 326 |
| 3 Start at login | 37 / 2 / 196 | 46 / 2 / 196 |
| 4 Phone | 50 / 2 / 220 | 158 / 12 / 769 |
| 5 Talk | 42 / 1 / 211 | 47 / 1 / 235 |
| **Whole page, with the lead line** | **411 / 28 / 2221** | **656 / 45 / 3533** |

| Proposal | Words / controls / height |
|---|---|
| First visit, Free trial open | **114 / 8 / 710 px** |
| DeepSeek open, two keys | 131 / 10 / 818 |
| One key wrong | 146 / 9 / 866 |
| Running, phone off | **70 / 5 / 591** |
| Running on the trial, no agents | 80 / 6 / 619 |
| Changing the models, phone on | 166 / 13 / 1193 |
| Phone open, More open | 146 / 16 / 1223 |
| A check failed, phone on | 80 / 7 / 801 |
| Custom, OpenRouter, Details open | 158 / 16 / 1326 |
| Custom, Vertex AI voice and Ollama | 146 / 18 / 1282 |
| Voice not connected | 166 / 12 / 1126 |
| Free quota used up | 74 / 5 / 613 |
| No voice key, phone on: question and rows | 170 / 11 / 1094 |
| Phone off, one device paired | 68 / 5 / 613 |
| 390 px wide: first / DeepSeek / running | 114 / 8 / 871, 131 / 10 / 979, 70 / 5 / 766 |

A first visit has 16 radio choices today, and 4 here. Revision 1 had 100 words on the first visit; the 14 more are where your words go, when billing changes that, the model's name and a truer line for Custom.

## 2. Flow and boards

| # | Board | What it shows |
|---|---|---|
| 1 | SetupPageFirst | First visit. Free trial is selected, with one key field and Start. |
| 2 | SetupPageDaily | DeepSeek chosen. Two keys, each with what it is for, and what the companies may do with your data. |
| 3 | SetupPageWrongKey | The message sits under the wrong key. The good key says "key accepted". Nothing was saved. |
| 4 | SetupPageRunning | Running with 3 agents; and running on the trial with no agents yet. |
| 5 | SetupPageChange | Change opens the same four choices. A saved key is one line with Replace. |
| 6 | SetupPageOpened | Phone with More open; and Checks, which opens by itself when something fails. |
| 7 | SetupPageCustom | Two lists (voice, orchestrator) instead of twelve cards. |
| 8 | SetupPagePhone | 390 px wide: first visit, DeepSeek, running. |
| 9 | SetupPageDark | Dark: wrong key, running. |
| 10 | SetupPageLargest | 200 % text, one column. |
| 11 | SetupPageTrouble | The voice is not connected; and the free quota used up while running. |
| 12 | SetupPageRows | No voice key but phone access on: the rows show under the question. And phone access off with one device paired. |

Rules that the boards do not show:

- **Which page you see.** `setup_needed` picks it: true shows the question, false the running page. It follows the voice provider in use, so it can turn true on a computer that is already set up. With **No voice for now** (`voice.enabled = false`; the first choice, preselected when nothing is chosen and no key is found) it is false: the running page shows, and the Models row says how to add a voice.
- **The rows never vanish.** They also show under the question when phone access is on, a device is paired or the login service is installed. So you can always turn phone access off or revoke a device.
- **The title.** `voice.problem` gives "The voice is not connected", with the reason and the fix under it, and Change is the orange button. While the voice starts: "Connecting…". Otherwise "Sheepdog is running".
- **Pasting** checks a key at once, as today. A pasted key stays when you look at another choice. **Start**, or Enter in a key field, checks again, saves, restarts Sheepdog in place and shows the running page.
- **"Key accepted", not "works".** The check only lists models, so a used-up account passes it. The page never says that the account has quota.
- **A used-up account** shows in the Models row, in the daemon's own words, with the reset time when it knows it (#1090). Checks counts it too. The setup state does not carry this alert today; PR 1 adds it.
- **A used-up balance** is found when you paste the key. Today `ValidateKey` takes only `CheckCompat(...)[0]` and drops it, for DeepSeek and for OpenRouter's credit. A key with no balance then saves nothing, like a wrong key; a balance that cannot be read is only a warning.
- **Checks** says "No problems found", "Works, 1 warning" or "1 to fix". It opens by itself on a failure, unless the same problem is already shown above.
- **The shell is said before you turn phone access on**, because `web.shell` is on by default. With the shell off, the row says "Paired devices can see your agents. Encrypted."
- **The 3-second refresh** never moves the focus, closes a row or clears a field. The pairing code is fetched only when the Phone row opens.
- **Cost and country.** DeepSeek and Claude get the same line in the same form: price, daily use, country. Neither is marked as better.
- **The Models row names the real model.** With Claude Opus or another voice saved, Change opens Custom, with that choice selected.
- **Billing is not guessed.** Sheepdog cannot see if a Gemini key is free or paid, so the text says "with a free key" or "unless billing is on for this key".
- **One orange button on screen.** Talk to it turns grey while Save is open.
- **Screen readers.** The choices are one radio group. Each key message belongs to its field and is announced. Focus moves to the title after Start.
- **Not redrawn:** the "Sheepdog is not answering" line, the update banner, and the texts while something is loading. They stay as they are.

### One flow at a time

Changed on 2026-12-23 at the owner's wish: after he had started to connect Claude, the page still showed the models and everything else. The boards above are older than this.

- **An open flow has the page for itself**: Models, Phone or AI personal assistants, with its title, its steps, its state and one way back, **All settings**. The other rows, Talk to it, the question of a first visit and the offer of an update are away; an update that runs shows, because it loads the page anew. While another assistant is being connected, "Claude Code on this computer" is away too, and the title names the assistant: "Connect Claude".
- **The address says which** (`/setup#models`, `#phone`, `#assistants`), so Back, reload and a link do what a person expects. A flow with nothing to show goes back to the list.
- **The focus** goes to the flow's title, and on the way back to the button of its row. A save of the models goes back by itself; a connected phone or assistant says so first.
- **Nothing opens a flow by itself**, a voice problem neither: it would take the page away from whatever the person is doing. The open Models flow shows that problem too.
- **A sign-in that waits goes on** when the person leaves or reloads: the row says how far it is and offers **Continue**. After a reload the link itself is gone, because the page never stores it; **Start again** makes a new one.
- **How far it is** comes only from what the daemon knows: the link was made, Allow was pressed (`request.ended` is `used`), the assistant fetched its token (a new connection). What happens in the assistant before Allow is an instruction, never a tick. Another company's buttons are named in one table, `KNOWN` in `web/static/assistants.js`; its screens are not drawn, because they change.

## 3. Every setting of today and its new place

"Choice" is the opened choice on the first visit, or the Models row after Change.

| Today | New place |
|---|---|
| Lead line "Five short steps…" | Removed: there are no steps. That checks and the push relay use the network goes into docs/privacy.md in PR 2. |
| Header badge "voice connected" / "setup needed" | The page title: the question, "Connecting…", "Sheepdog is running" or "The voice is not connected". |
| "Sheepdog is not answering" line, update banner | Same place. |
| **Models** | |
| Four starting-point cards | The four choices. The third is still called "Claude Sonnet 5.6". |
| "Some companies may use what you send", Compare link | One exact line in each choice, and in Custom with a Gemini key; under the list, where your words go, and "Compare the choices". |
| Voice: Gemini Live, Gemini on Vertex AI, GPT-Live | Custom, Voice list. |
| Gemini key, Get a free key | Choice, and Custom. |
| OpenAI key for the voice, price per minute, "closes after 45 s of quiet" | Custom, when GPT-Live is chosen; price and the 45 s in the cost line. |
| Voice model, voice name, "2 Live models this key can use" | Custom, Model and Voice lists. The count shows only when the list is empty or fails. |
| Orchestrator: Anthropic, Gemini, DeepSeek, Vertex AI, OpenRouter, OpenAI, Ollama, LM Studio, Other URL | Custom, Orchestrator list, all nine. |
| Anthropic key, Get a key | Claude choice, and Custom. |
| Anthropic model, Find models, Test tool calling, "billed" note | Custom. Find models becomes "Refresh list"; the list loads when the key works. |
| Gemini orchestrator model, "Google's list does not say which models call tools" | Custom, "must call tools" beside Model. You can still type a name. |
| DeepSeek key | DeepSeek choice, and Custom. |
| Vertex AI key, project id, How to create it, "saved for project…" | Custom, asked once if both parts use Vertex AI. |
| Vertex AI location, "for the voice only" | Custom, "Location of the voice"; only when the voice uses Vertex AI. |
| Vertex AI orchestrator model, "these are the ones we checked" | Custom, Model under Orchestrator, with that list. No tool test, as today. |
| Get a key, Get Ollama, Get LM Studio links | Custom, beside the key or status, until it is accepted or the server answers. |
| Other providers: key, name, base URL, model, Find models, Check again, Test tool calling | Custom. Name and base URL show for Other URL; for the rest, the base URL is under Details. |
| "Ollama is running, 3 models" | Custom, under the list. |
| "Use the same OpenAI key" | Custom, shown when both parts use OpenAI. |
| Details: base URL, where the key is saved | Custom, Details. |
| Link to docs/models.md | "Compare the choices". |
| Summary: "You talk to… Cost…" | Models row on the running page; cost line above Start in Custom. |
| Save and start the voice | Start (first visit), Save (Change). |
| "A key is saved. Paste a new one only to replace it" | "✓ saved" and Replace. |
| "Keys are saved only in…" | Under the choices: "Keys are saved only on this computer." The path is in Custom, Details, and in the docs. The file mode is in docs/privacy.md; "never shown again" goes there in PR 3. |
| **Checks** | |
| Results list | Checks row, Show. Opens by itself on a failure, failures first, the rest under "5 checks passed". |
| Run the checks again | Checks row, "Check again". |
| **Start at login** | |
| Checkbox and Apply | One button, Turn on. |
| "Installs a background service…, no admin rights" | Shown after Turn on, while it works; and in docs/quick-start.md (PR 2 adds it). |
| Undo command; "Start it yourself" where it is not supported | Start at login row. |
| **Phone** | |
| Turn on phone access | Phone row, Turn on. |
| QR code, time left, New code, "Waiting for the phone", "Connected" after a scan | Phone row, opened. |
| "No network address found: is this computer on Wi-Fi?" | Phone row, opened, under the code, outside More. |
| Get the app on TestFlight | "Get the app". |
| "or build the app yourself" | Removed here; already in docs/phone.md. |
| Address on the same Wi-Fi, Tailscale hint, docs/remote-access.md | Phone, More: the address and "Use it away from home". |
| Shell from your phone | Phone row, opened, outside More. The row itself says what it allows. |
| Tailscale certificate and its public-name warning | Phone, More, with the warning. |
| Devices: Rename, Revoke | Phone row, opened. With phone access off and a device paired: "Off, 1 device", Show and Turn on. |
| Disconnect all devices, Reset pairing | Phone, More. Both ask first, as today. |
| Turn phone access off | Phone row, at the bottom, outside More. |
| Notifications note, How notifications work | Phone, More: the link. The rest is in docs/phone.md. |
| **Talk** | |
| Talk to it now, "Press Connect" | Talk to it, at the top, and "Press Connect, then ask…". |
| "sees 3 agents in herdr…", herdr not running, no agents | The line beside or under Talk to it. |
| Trial reminder | Models row. |
| Try it with demo agents (when herdr has no agents) | "try three demo agents", under Talk to it, in the same cases. |
| Open the demo, Stop the demo, "20 minutes" note | The same line, while the demo runs. |
| "The iOS app also has an offline demo" | Removed here; already in docs/phone.md. |

Only sentences leave the page, never a setting: the lead line, the iOS demo line and the "build it yourself" link.

**Board replaced:** board 10, SetupWebFirstRun (web /setup first run). The other old boards on that page stay.

## 4. Two other ways, and why not

**A wizard: one question per screen, Next and Back.** Each screen would be short, and it feels familiar. But most people need one choice and one or two keys, which fit on one screen. A wizard adds clicks, hides the price while you paste the key, and needs a second page anyway for coming back to change one thing.

**Keep the five steps, shorten the text and fold the closed ones.** This is the cheapest change, perhaps 150 lines. But the starting point, the voice and the orchestrator would still ask the same thing three times, and five numbered steps still look like work when only the first is needed. The words would come back with the next feature.

## 5. Smallest build plan

#1097 (the "Free trial" words) and #1095 (one Gemini key) are merged. The page works after every PR. Lines are added plus changed, with tests; removed lines are not counted. These are estimates.

| PR | Content | Lines |
|---|---|---|
| 1 | Go only. A short `problem` code for a failed key (rejected, quota, balance, unreachable, other). A used-up DeepSeek balance or OpenRouter credit fails the key check. The setup state carries the daemon's account alerts. | 150 |
| 2 | Running page: title, Talk to it, four rows with their texts, "Off, 1 device", warnings, alerts, refresh rules. A first visit shows today's Models form under "Set up Sheepdog", with no rows on a new computer; otherwise the rows show under it, as in board 12. Change opens the same form. "Step 1" to "step 5" leave the code (`pair.go`, `setup_demo.go`, `setup.js`, `start.js`) and the docs that say them. `setup-shots.go` and `launch/setup-page.js` follow. | 360 |
| 3 | First visit and Change: four choices with keys inside, Start and Save, wrong-key messages, saved models kept. Card words change here; the terminal keeps naming the keys each choice needs (`TestCardWords`). Custom opens today's voice and orchestrator cards. docs/quick-start.md, models.md and privacy.md for the choices; `setup-shots.go` and `launch/setup-page.js` again. | 360 |
| 4 | Optional, last. Custom: two lists instead of twelve cards, cost line, Details; its part of docs/models.md. | 220 |

About 870 lines in three PRs, and 220 more for the lists. The page works and its docs are true after each PR. PRs 2 to 4 share the same files, so they go one after another. Each adds a `changes/` file; PR 1 too, for the balance check.

What can go wrong:

- **A saved model can reset without a word.** An empty model in a save means "the default" (`ResolveModels`), and a choice matches by company, not model. So the page must send the saved model. PR 3 needs a test for Anthropic, Gemini and Vertex AI: with another model saved, replacing only the key keeps it.
- **The save stays one step.** If one key is wrong, nothing is saved, as today. No change to the save API is planned.
- **A changed voice still opens one short voice session** to test it; on GPT-Live that is a few billed seconds, as today.
- **Card ids stay** (`free`, `recommended`, `opus`, `custom`), because `sheepdog init --card` and scripts use them.
- **The terminal setup shares the card words.** It has no key field beside the choice, so its text must still name the keys; the page takes its short form from separate fields.

Platforms: the change is in the web page. The herdr panel, the Mac app, the iPhone and iPad apps and the terminal only open it or name it, so check their texts, not their layout. Test at 390 px, dark, 200 % text, keyboard only and VoiceOver.

## Answers of the owner

Given on 2026-12-22.

1. **Free trial stays the preselected choice.** It needs one free key and says it is a trial.
2. **Start does not turn on Start at login.** That installs a background service, so it stays its own row and button.
3. **The two lists in Custom (PR 4) are decided after PR 3.** Until then Custom holds today's cards, which work.

## How this was checked

- All twelve boards were rendered in headless Chrome and looked at. A script found no text running out of its box.
- Nothing was tried with a real person or a screen reader. Drawings cannot show that.
