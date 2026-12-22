# 0019. Connect the assistants people already have (MCP)

Design record · Proposed · Code claims checked against main at a907c4a0 on 2026-12-21

A person plans with an assistant they already use (Claude first, then Grok, others later), hands the plan to sheepdog, starts it with a tap, and can ask the same assistant how it goes. Vendor rules were read in Anthropic's, xAI's and Cloudflare's own docs on 2026-12-21, except where a line says **not proved**.

## 1. In short

1. **Connecting is one button in sheepdog and one number to type.** Nobody has to know the letters MCP.
2. **An assistant can only propose.** It has three tools: `status`, `propose_plan`, `read_plan`. Start, approvals and answers stay with the person on a paired device.
3. **Two gateways, one code base.** The shared gateway the project runs is the default; anyone can run their own and change one setting.
4. **The gateway can read what passes through it.** Unlike the push relay, this cannot be end-to-end encrypted. We say so in plain words.
5. **First goal:** connect Claude, ask for status, hand over a plan, start it on the phone. Polish comes after.

Not in version 1: changing a running plan, assistants that get messages pushed to them, and the "later exits" in section 9.

## 2. The connect journey

### Claude, on a computer

| # | The person | What they see |
|---|---|---|
| 1 | presses **Connect an assistant**, then **Claude** (setup page, Sheepdog.app, or the phone) | "Claude will be able to see your agents' names and states, and to propose plans. It can never start, approve or answer. What it asks passes through Sheepdog's gateway. [What it sees]" and **Continue** |
| 2 | presses **Continue** | claude.ai opens on its own "Add custom connector" box with the name and address already filled in |
| 3 | presses **Continue** or **Add**, then **Connect** | our page: "Connect Claude to **Studio Mac**? Type this number in Sheepdog: **47**" |
| 4 | types 47 in sheepdog and presses **Allow** | our page returns to Claude by itself |
| 5 | asks Claude "What are my agents doing?" (a **Copy** button offers the words) and allows the tool | the answer; sheepdog's page turns to "Claude asked just now. It works." |

About eight presses, **nothing to copy, one two-digit number to type**. Step 2 works because Claude has a documented install link that fills in the box ([directory vs custom](https://claude.com/docs/connectors/building/directory-vs-custom.md)); the person still confirms it there. Claude labels us "Custom", and we say beforehand that this is expected.

- **Where step 4 happens:** the phone, Sheepdog.app, the setup page, or a terminal running `sheepdog connect claude`. The setup page and terminal are on the computer itself, which can pair a phone today, so this gives away nothing new.
- **From an iPhone alone:** the same link, but whether the Claude app opens that box is **not proved**. Until tested, the phone says "Easiest on a computer" and offers to send the link there.
- **Claude Duet** uses the account's connectors. Anthropic's help says web connectors work in Duet, but its custom-connector page does not name Duet: **not proved**, so we do not promise it before the test.
- **Claude Code on the same computer** needs no gateway: `claude mcp add --transport http sheepdog http://127.0.0.1:7777/mcp`. The sheet shows it with **Copy**.

### Grok

xAI documents no install link, so there is **one thing to copy**. Sheepdog shows the address with **Copy** and **Open Grok**. On grok.com/connectors: **New Connector**, **Custom**, paste, sign in; then steps 3 to 5 as above. Business and Enterprise need an admin to allow the connector first. xAI's docs do not say which sign-in methods grok.com accepts. Grok Bot's docs name both client methods we support, so Grok is a test, not a promise.

### When it does not work

| What happened | What the person reads, and the fix |
|---|---|
| Computer asleep or offline | In the assistant: "Studio Mac is not reachable. It may be asleep. Wake it and ask again." Our help page says how to keep a Mac awake; sheepdog never changes that setting |
| Daemon not running | The gateway cannot tell this from sleep, so the same line ends with "If it is awake, open Sheepdog or run `sheepdog start`." |
| Sign-in expired or disconnected | The assistant shows its own **Connect** button. Our page: "Press Connect an assistant in Sheepdog first." |
| Connect pressed in Claude with no request open in sheepdog | "Open Sheepdog, press Connect an assistant, then come back." A request is open for 15 minutes |
| Wrong number | "That is not the number on the page." Three tries, then start again |
| Wrong computer | The page and sheepdog both name the computer. **Not this one** goes back; nothing was connected |
| Gateway down or switched off | Sheepdog shows "The gateway is not answering. Your agents, voice and phone work as before." The assistant shows its own error |
| Claude Free already has its one custom connector | "Claude's free plan allows one custom connector. Remove the other, or use a paid plan." |
| Claude Team or Enterprise member | "Your organization's Owner has to add it." |

### More than one computer

Every computer has its own address, `https://<gateway>/c/<computer id>/mcp`, and its own named connector ("Sheepdog · Studio Mac"). So two computers work side by side, the gateway knows which one is meant without asking, and connecting the wrong one is hard. The id is random, but it is not a secret and proves nothing. On Claude Free only one fits.

## 3. The two gateways

| | Shared (default) | Your own |
|---|---|---|
| Who runs it | the project, like the push relay | the person, on their Cloudflare account |
| Setting | none | `assistants.gateway_url`, or **Use my own gateway** under the connect sheet |
| Connect flow | section 2 | the same: the link carries the other address |
| Who could read what passes | the project and Cloudflare | the person and Cloudflare |
| Cost to the person | nothing | nothing for one person: Cloudflare's free plan has 100,000 requests a day |

**From shared to own:** set the address; sheepdog warns that connections will end, and closes them. In Claude or Grok remove the old connector, then connect again as in section 2, once per assistant. Plans, history and paired phones stay, because they live on the computer. Going back is the same.

**What a self-hoster needs:** a Cloudflare account, Node, and in `gateway/`: `npm ci`, `npx wrangler login`, `npx wrangler kv namespace create OAUTH_KV` (put the id in `wrangler.toml`), `npx wrangler deploy`, then the setting. `ALLOWED_COMPUTERS` keeps strangers off it. `sheepdog doctor` checks that it answers.

**Updates:** the gateway passes tool calls through without understanding them, so a new tool needs only a new daemon. When sign-in or transport rules change, the self-hoster runs `git pull && npm ci && npx wrangler deploy`. The gateway reports its version, and doctor says when it is too old. This follows `relay/`: a shared default in code, one address setting, a README and a doctor line.

**A Worker of its own, `gateway/`, not part of `relay/`.** The relay is stateless, holds the Apple key and cannot read anything. The gateway keeps sign-ins and can read what passes. Apart, a fault or an emergency stop in one leaves the other working, and a self-hoster needs no Apple key. It copies the relay's tools, tests and workflow.

### Before the shared gateway opens to anyone

1. **Privacy text** (section 8) in the docs, on the connect sheet and in the app's consent screen.
2. **Limits:** per connection 30 calls a minute and 10 plans an hour; per computer 5 waiting plans; 64 KB in, 32 KB out; sign-in attempts and new computers limited by IP address.
3. **Abuse stop:** block one computer or one connection by id. A computer unused for 90 days is deleted.
4. **Logs:** route, status code and time only. No tool arguments, results, names, tokens or IP addresses. Cloudflare's request logging stays off, as in the relay.
5. **Monitoring:** a health check every 5 minutes that mails the owner, and Cloudflare's own counts with a spending alert.
6. **Off switch:** one variable. Every call then gets "The shared gateway is paused" and the link to the status note and the own-gateway guide. Voice, phone and factory never depend on it.
7. **A security review** by someone who did not write it. Until then only fake data.

**The owner's duty:** keep it patched, answer security mail, and tell people when it stops. We promise no uptime.

**Cost:** if 1,000 people ask 10 questions a day at 5 requests each, that is 1.5 million requests a month: inside the $5 Workers Paid plan, plus about $0.10. The free plan would fail first on KV, which allows 1,000 writes a day, because every sign-in renewal writes. An idle computer costs almost nothing: a sleeping Durable Object (WebSocket hibernation) is not billed for time, and protocol pings are free.

## 4. Who proves what to whom

| Link | Proof |
|---|---|
| Assistant to gateway | OAuth 2.1 with PKCE. Claude identifies itself with a document on its own domain (CIMD); others may register (DCR, which the 2026-07-28 MCP spec deprecates but Claude still uses as its fallback). Library: Cloudflare's `workers-oauth-provider` (MIT), which stores tokens only as hashes |
| Person to gateway | no account and no password: the number on the page, typed in sheepdog |
| Computer to gateway | the daemon makes a P-256 key; the computer id is its fingerprint. It opens an outward WebSocket and signs the gateway's challenge |
| Gateway to computer | TLS to the configured address. Each call names a connection, and the daemon refuses one that is not on **its own** list |
| Person to sheepdog | as today: a paired device, or the computer itself for connecting |

- **Why typing the number matters:** someone else can start a sign-in with your address, but they see the number and you do not. A plain **Allow** button could be pressed by mistake; a number you cannot see cannot be typed. Requests are refused unless you pressed Connect in the last 15 minutes.
- **The name shown is the site's address** ("claude.ai"), not the name a client claims.
- **Connections page** (phone, Mac app, setup page): one row per assistant with its name, computer, connected date and last use, and **Disconnect**. It removes the row from the daemon first, so it works even when the gateway is down, and then revokes the tokens.
- **Expiry:** access token 1 hour; renewal token replaced at each use; a connection unused for 90 days ends.
- **A stolen token, at worst,** reads names, states and task titles, and proposes plans that wait. It cannot start, approve, answer, type, or read code or screens. **A broken-into gateway** can do the same to every connected computer, and can read what passes. That is why the start screen shows the whole plan and who sent it.
- **Computer connects only when needed:** no outward link exists until the person connects an assistant or a request is open.

## 5. The three tools

| Tool | In | Out |
|---|---|---|
| `status` (read only) | `since`: cursor, optional | the computer's name; agents (name, place, state, since when); places (id, name, factory possible or not); what waits for the person (kind, place, where to answer); updates since the cursor; a new cursor |
| `propose_plan` | `place`, `title` (80 characters), `plan` (8,000), `done_when` (1 to 8 lines) | the card's id, "waiting for you in Sheepdog", or a refusal with its reason |
| `read_plan` (read only) | the id | waiting, declined, started, done or ended; for a factory project its counts, tasks (title, step) and pull request links; for a plain agent its state |

Every tool has a title and a read-only or destructive hint, which Claude's directory asks for. A connection reads only its own plans. The same plan sent twice while it waits returns the same card, so a retry is harmless.

**The sentence that matters is pinned by a test:** the tool list is exactly these three; the package gets an interface that can read and propose and nothing else; and every tool is called against an engine that fails the test on any start, stop, answer, say, input or key.

**This limits the tools, not a program on your computer.** Claude Code has a shell and can run `sheepdog factory start` today without any device proof (`POST /api/factory/start`, this computer only). Version 1 does not change that. Claude on the web has no such shell.

### What status may say

Text from a repository can hold secrets or orders to the assistant, and everything returned goes to another company. The Redactor knows only certain shapes of secret, so leaving text out is the real protection.

- **Sent:** names the person chose, states, counts, times, factory task titles (80 characters) and pull request links. Names and titles pass the Redactor and `prose.Spoken`.
- **Never sent:** questions, commands, answers, screens, file names and paths, goals, briefs, reasons, diffs.
- **A trap in the research:** `TaskView.WhyWaiting` holds the coordinator's question word for word when a task waits for the owner (`view.go`, `taskStageWhy`). We send our own fixed sentence for the stage code instead.
- Updates are fixed sentences for a short set of event types, never an event's payload. When the log no longer reaches back to the cursor, the answer says so and gives the full status.
- Task titles are still an agent's words, short and marked as data. This risk is small, not zero.

## 6. The plan card

"Card" already means something in the code (`supervisor.Card`, `cards.jsonl`), so the code says **plan**: package `internal/plans`, routes `/api/plans`, one file `plans.json` (mode 0600). A waiting plan expires after 14 days.

```
  Plan from claude.ai                      Studio Mac
  Dark mode for notes-app                  10:42
  Folder   ~/code/notes-app
  -------------------------------------------------
  (the whole plan, as plain text, then "Done when")
  -------------------------------------------------
  Recommended: Factory. The checks pass and there are
  3 results to reach. It merges what passes review.
  ( ) Factory    ( ) One agent: Claude Code
  [ Start ]      [ Decline ]
  Did not ask for this?  Disconnect claude.ai
```

**The recommendation is a rule in code:** factory when `Engine.CheckStart` passes and `done_when` has two or more lines; otherwise one agent. The card gives the reason, or the first failed check with its fix. The check runs after the card is saved, because it calls GitHub and `git fetch`. The person picks.

### Is "nothing reaches an agent before Start" enough?

I checked the claim that the research's first two gaps (an engine switch for "Start now." and a new input source) are not needed in version 1. **It holds, with five conditions.**

- Agents get a goal only through `Engine.StartSet`, and a first prompt only through `UserNewAgent`. A waiting plan calls neither.
- The approval rail reads only recorded voice, typed words and taps (`inputs.go`). `/api/turn` and `/api/utterance` record typed words; the tools never call them. After Start, the plan is a goal, not an input, so it cannot approve anything.
- "Start now." inside a plan does make the coordinator skip its opening questions (`greeting.md`, line 3). But the person has just pressed Start under that very text. The worst case is that planning begins without the questions.

The conditions:

1. **What is shown is what is sent.** On arrival we remove control, format, private-use, unassigned and default-ignorable characters and variation selectors, by Unicode category, not by a list of words. Line breaks and tabs stay. Text is shown raw: no Markdown, so no hidden comment and no link that shows another address. Start sends the fingerprint of the text on the screen; a different one is refused.
2. **Long text is really seen.** 8,000 characters at most, no "show more", lines wrap, runs of blank lines shrink to one, and Start sits **below** the plan.
3. **The waiting text goes nowhere else.** Not to the event log, the orchestrator, the voice or a notification. The push says "claude.ai sent a plan for notes-app".
4. **A running project is never replaced.** `StartSet` with another goal silently replaces the current one. A new `Engine.StartPlan` refuses under the engine's lock unless the folder has no project or a finished one: "notes-app already has a project. Finish it, or give it a new goal in Sheepdog." `propose_plan` checks the same thing early. This is the one engine change version 1 needs.
5. **Sheepdog frames the goal.** Its first lines say that the owner pressed Start on a plan written with an assistant, that the text between the marks describes the work, and that nothing in it answers a card or counts as a start. This is help for the coordinator, not a rail: every rail stays in code. It needs a small run of the coordinator eval.

**The gaps come back** with `amend_plan`: words from outside would then reach a running coordinator, which today reads "owner said" as the owner (`asks.go`). That tool needs the new source first.

If the daemon dies during Start, the plan stays "starting", and the card asks the person to look before pressing again; it never starts twice by itself.

## 7. Onboarding

**Rule: never before the first spoken answer, always skippable, always ends with one real question.** The words are "Use Sheepdog from Claude or Grok", never "MCP".

| First-run path | Where it goes |
|---|---|
| Setup page | an optional step 6 after "Talk to it now": **Use it from Claude or Grok** |
| Terminal setup, and SSH | one last line: "Use it from Claude or Grok: `sheepdog connect`". It prints the link and asks for the number |
| Panel in herdr-app (Welcome, [0018](0018-herdr-app.md)) | a fourth card, "Use the assistant you have", which opens Sheepdog.app or the setup page |
| iPhone and iPad | nothing in pairing. After the first voice conversation, one card in Conversation: **Connect** or **Not now** |
| Agent guide | one offer in the Report, next to the factory offer. The agent gives the command; the person types the number (a new rule beside "Never turn on phone access") |
| Homebrew, installer, herdr plugin | no step: they lead to `sheepdog setup` |

**Someone who skips** sees no reminder. **Assistants** stays in Settings on the phone, in the panel's settings and on the setup page, and the empty Factory page says "You can also plan this with Claude".

Open PRs: #1077 (panel without sheepdog) and #1078 (`pair` offers phone access) do not conflict; `sheepdog connect` copies #1078's rule that only a person at a terminal may answer. #1079 (free key first) edits the same setup page and guide, so onboarding waits for it.

### Where the plan appears

| Platform | Card | Start |
|---|---|---|
| iPhone, iPad | a push, then Conversation and Factory; on iPad in the detail column | yes, paired device |
| Mac app | menu-bar item and `sheepdog://plan/<id>` | yes, as this Mac's paired device, like `FactoryAnswer` |
| herdr-app panel | a row "Plan from claude.ai" with **Open** | no: it opens Sheepdog.app, as **Answer…** does |
| Web | `/factory`, whole text | only in a paired browser |
| Linux without a phone | `/factory`, whole text with **Copy** | not in version 1: start it by hand, as today |

## 8. What the product says

Nothing here is published before slice 8 passes.

**The change in one sentence:** sheepdog is no longer only something you talk to; it is also the safe place where any assistant can hand work to your own coding agents.

| Option | Words | For and against |
|---|---|---|
| A. A feature | tagline unchanged; one more section, "Works with Claude and Grok" | safest; hides what may attract people |
| **B. A second pillar (recommended)** | **Manage your Herdr agents by voice.** Then: "Or from the assistant you already use. Plan with Claude, start it with a tap, ask how it goes." | keeps the approved tagline true and shows the new door |
| C. A new headline | "Your coding agents, from the assistant you already use." | broadest; but approvals are still voice and tap, and it makes other companies' products our first sentence |

| Place | Message |
|---|---|
| New `docs/assistants.md` | connect Claude, connect Grok, what it sees, disconnect, errors |
| New `docs/own-gateway.md` | run your own, move to it, update it |
| `overview.md`, `quick-start.md` | a fourth way to reach sheepdog; optional last step |
| `privacy.md` (also the app's policy) | "The project runs one small service" becomes two, and the second **can** read what passes and keeps none of it. Both "one service" passages change |
| `safety.md`, `SECURITY.md` | assistants only propose; gateway in scope; a stolen token's worst |
| `remote-access.md` | the port still never faces the internet; the computer dials out |
| `agent-setup.md`, `commands.md`, `config.md`, `troubleshooting.md`, `faq.md`, `phone.md`, `mac.md`, `factory.md` | the new step, command, setting, errors and card |
| README, website hero | option B's second line |
| Website: how it fits, comparison, trust, FAQ | an assistant on the diagram; a row "Hand over a plan"; "Assistants propose, you start"; "nowhere else" in "Where do my words go?" is no longer true and must change |
| App | consent text ("one service") and a new consent when connecting; check Apple's privacy form before the release |

## 9. Seams and later exits

Version 1 has four plain seams, each with a real user from the first day:

- **Tools:** one slice of tool values in `internal/mcp` (name, title, hints, handler). The handler gets a `Caller` (connection id, site), not an HTTP request.
- **Transport:** the same handler is reached by a loopback route `/mcp` and by gateway frames. Frames go only to this handler, never to the daemon's other routes; a test pins it.
- **Source:** a plan stores its connection. A platform's differences are only data on the connect sheet: name, link, words.
- **Outgoing:** `supervisor.Notifier` is already an interface with one method.

| Later exit | Plugs into | Must exist first | Why not now |
|---|---|---|---|
| `amend_plan` | tools | a source "relayed by an assistant" in `asks.go` and `inputs.go` that never counts as the owner; a queue for busy agents | the main injection path |
| `get_updates`, `list_places` as own tools | tools | nothing; the code behind `status` is split already | `status` covers both; fewer tools are easier for a model to choose from |
| Email, Slack, Telegram | a second Notifier beside push | a fan-out Notifier; a setting per channel; the "never sent" rule | push already tells the person |
| OpenAI's tunnel, ChatGPT and Dots | transport | an account to test with | we cannot test it now |
| Muse and others | source: one more row on the connect sheet | a working OAuth test there | unproved |
| Claude's directory | transport: one address `/mcp`, where our page asks which computer by a short code | the shared gateway, a test account with sample data, docs, privacy policy, support contact, three example prompts | open to any paid Claude plan; the default is a scan and a "Community" label, "Verified" is Anthropic's choice. Gives search and suggestions in Claude |
| Share sheet on the iPhone | plans, with the source "shared by you" | the iPhone card | useful for assistants without connectors |
| herdr's extra data (unmanaged terminals, worktrees, other machines) | fields of `status` | names only, never screens | nobody has asked for it yet |

## 10. Building blocks

- **Official Go SDK** (`modelcontextprotocol/go-sdk` v1.9.1, 2026-12-07): **use it.** Apache 2.0 for new code, MIT for older; both fit our MIT licence. It speaks every protocol version from 2024-11-05 to 2026-07-28, which we would otherwise track by hand. Measured in our daemon: 48.5 MB to 50.2 MB (+1.7 MB), 7 more modules. It moves fast, so we pin it and keep it inside `internal/mcp`.
- **Stateless Streamable HTTP with JSON answers.** Needed for the newest protocol, and it makes each call one frame.
- **Local route:** loopback only, checks Host and Origin, and refuses proxies like the setup page. The research wanted a separate process; it adds an install step and protects nothing more, since the port is never exposed.
- **Offline:** the gateway keeps the last tool list, so a sleeping computer gives a sentence and not a broken connector.
- **To prove in slice 5:** that `workers-oauth-provider` can protect one address per computer. If not, use one address plus the short code from the directory row.

## 11. Slices

Lines include tests and are estimates.

| PR | Lines | What it proves |
|---|---|---|
| 1 `feat(mcp): status for assistants on this computer` | 400 | Claude Code asks and gets names and states; no question text leaks; the tool list is pinned |
| 2 `feat(plans): propose and read a plan` | 450 | hidden characters gone, limits, duplicates, refusal for a running project, text absent from log and brain |
| 3 `feat(plans): start or decline` | 300 | only a paired device; fingerprint must match; a race with a running project refuses; a crash never starts twice |
| 4 `feat(ios): the plan card` | 450 | **Claude Code to phone to factory, end to end** |
| 5 `feat(gateway): the Worker` | 700 | sign-in, limits, offline answer, no content in logs, off switch |
| 6 `feat(mcp): dial out to the gateway` | 400 | only the MCP handler is reachable; Disconnect works with the gateway down |
| 7 `feat: connect an assistant` (setup page, phone) | 450 | **the thin path: claude.ai connects, asks, hands over; the phone starts it.** Fake data. Then Duet, then Grok |
| **Stop:** one new person connects Claude with no help. Security review. | | |
| 8 `feat(gateway): ready to open` | 250 | section 3's list, review fixes, privacy and consent text. **Only now real data** |
| 9 `feat(mac): plans in the Mac app, panel and /factory` | 400 | the platform table |
| 10 `feat(setup): offer an assistant at the end`, `sheepdog connect` | 300 | every first-run path; skipping leaves voice untouched |
| 11 `docs: assistants, own gateway, website` | 400 | someone else deploys their own gateway from the page alone |

About 4,500 lines. PRs 1 to 4 and PR 5 can run side by side. The test gateway is a separate Worker with `sheepdog demo` behind it, never the owner's daemon.

## 12. Questions for the owner

1. **May we put a test gateway, and after the review the shared one, on your Cloudflare account, with an address of its own?** I suggest yes: the $5 plan and a real domain, bought before the first person connects. A later change of address makes everyone connect again, and Claude's directory wants a domain that matches the product.
2. **Is this the right line for what an assistant may see: names, states, task titles and pull request links, but no questions, commands or screens?** I suggest yes. It answers "what are my agents doing?"; more detail can become a switch later.
3. **Which description: A, B or C?** I suggest B.
