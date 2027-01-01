# 0019. Connect the assistants people already have (MCP)

Design record · Implemented; accepted on 2026-12-21, the shared gateway opened with v0.2.26 on 2026-12-23 · Code claims checked against main at a907c4a0 on 2026-12-21

A person plans with an assistant they already use (Claude first, then Grok, others later), hands the plan to sheepdog, starts it with a tap, and can ask the same assistant how it goes. Vendor rules were read in Anthropic's, xAI's and Cloudflare's own docs on 2026-12-21, except where a line says **not proved**.

## 1. In short

1. **Connecting starts with one button in sheepdog.** In the same browser there is nothing to copy or type. Nobody has to know the letters MCP.
2. **An assistant can only propose.** It has three tools: `status`, `propose_plan`, `read_plan`. Start, approvals and answers stay with the person on a paired device.
3. **Two gateways, one code base.** The shared gateway the project runs is the default; anyone can run their own and change one setting.
4. **The gateway can read what passes through it, and a broken-into one could change it.** Unlike the push relay, this cannot be end-to-end encrypted. We say so in plain words.
5. **First goal:** connect Claude, ask for status, hand over a plan, start it on the phone. Polish comes after.

Not in version 1: changing a running plan, assistants that get messages pushed to them, and the "later exits" in section 9.

## 2. The connect journey

### Claude, on a computer

| # | The person | What they see |
|---|---|---|
| 1 | opens **Assistants** and reads what Claude gets, then presses **Continue** (setup page, Sheepdog.app or phone) | "Claude will see your agents' names and states, and can propose plans. It can never start, approve or answer. What it asks passes through Sheepdog's gateway. [What it sees]". Below: "Claude Free allows one custom connector. On Team or Enterprise, an Owner must add it." Above **Continue**: "Claude will warn you that a link filled in the form and that Anthropic has not verified this connector; both are normal, as long as the address begins with **https://<gateway>/c/**." (the real address is shown) |
| 2 | presses **Continue**, then **Continue to Claude** on the gateway's page | the gateway sets a one-time cookie and goes on to claude.ai's "Add custom connector" box, already filled in. A red line says "An external link filled in this form. Check the name and URL, and only add it if you trust the developer."; a yellow one says that Anthropic has not verified it |
| 3 | in Claude, checks the address, presses **Continue**, then **Confirm and add** | the connector is in the list, labelled "Custom" |
| 4 | presses **Connect** | our page: "Connect Claude to **Studio Mac**? The answer goes to **claude.ai**." |
| 5 | presses **Allow** | back in Claude, connected; sheepdog says "Claude is connected" |
| 6 | asks "What are my agents doing?" (**Copy** offers the words), sends it, and allows the tool | the answer; sheepdog says "Claude asked just now. It works." |

**Eight presses to connected, eleven to the first answer; nothing to type or carry over by hand.** This assumes the person is signed in to Claude. Step 2 uses Claude's documented install link ([directory vs custom](https://claude.com/docs/connectors/building/directory-vs-custom.md)).

- **Another browser or device** has no cookie, so our page refuses: "This sign-in was not started in this browser. Start again in Sheepdog, and open its link here, in the browser where you are signed in to your AI personal assistant." That is the whole way out. **Taken out (2026-12-22):** a number shown there, to type in sheepdog. The owner does not want digit codes; opening the link in the right browser does the same with less to explain, and the number brought four attacks of its own and about 300 lines.
- **From the phone:** **Send to my computer** shares the one-time link; opened and continued there, it sets the cookie there. Only the press on the gateway's page uses the link up, because chat apps open links to preview them. Whether the Claude iPhone app opens the filled-in box is **not proved**.
- **Claude Duet:** Anthropic's help says web connectors work there, but its custom-connector page does not name Duet: **not proved**, not promised.
- **Programs on the same computer**, such as Claude Code, need no gateway: `claude mcp add --transport http sheepdog http://127.0.0.1:7777/mcp`. This route proves nobody's identity, so its plans say **"a program on this computer"**, never "Claude Code".

### Grok and Muse

Neither has an install link. **Continue** opens a gateway page that sets the cookie and shows what to copy; one press selects it (no Copy button: our pages run no scripts). Then steps 5 and 6 as above.

- **Grok**, one thing to copy: the address. On grok.com: settings, **Connect Apps**, at the bottom **Add a custom connector**, a **Name**, the address in **Server URL**, **Add MCP**; no app is needed. In the Grok Bot app: **Connect apps**, **Add a custom connector**, a name, **Remote HTTPS**, the address. Business and Enterprise need an admin to allow the connector first. **Tested once** on grok.com in a browser (2026-12-22): our page opened in a popup, the answer went to grok.com, and one connection served Grok's chats and Grok Bot on the web. **Not proved:** the Grok Bot app.
- **Muse**, two things to copy: a sentence for the chat, address included, and a **Client ID**. Muse makes a connector and shows a card: **Connect**, **Continue**, then a form for the Client ID and **Add**. Ours is `sheepdog`, a fixed public client, taken only for a Muse request and only with `https://agent.meta.ai/api/hatch/oauth/callback`. The id is no secret, like the address of a client document; registration stays closed. **The callback is new:** before, a connector made in a Muse chat was always refused; now it can finish. Meta does not publish it. Muse showed it once (2026-12-22), and nothing tells us if Meta gives it up. **Proved once** on muse.ai (2026-12-22): sign-in, `status`, a plan, and a renewal by itself 98 minutes after connecting. Muse then asks "Allow Muse to share information with <site>?" for each request; only **Always allow this site** lets its own later checks run, and it covers the whole registered domain with all subdomains, so our page says so. **Not proved:** whether it ever uses its own document.

The vendors' published client documents (read 2026-12-22) name the other callbacks; `gateway/src/computer.ts` lists the exact pairs. Both open with release 0.2.26, as the owner decided on 2026-12-23 (section 12).

### ChatGPT Dots and Gemini

Added on 2026-12-23 at the owner's wish. Both identify themselves with a document on their own domain and sign their token requests with a key they publish (`private_key_jwt`). The library checks a signature that is there; Gemini's document requires one, ChatGPT's also allows requests without.

- **ChatGPT Dots** (id `chatgpt`), one thing to copy: the address. On chatgpt.com: **Plugins**, **Add**, **Add custom MCP server**, a **Name**, the address in **Server URL**, the box, **Create as a plugin**, then **Continue to Sheepdog** in a box, and our page. Back on Plugins there is no message. OpenAI documents no install link. **Worked** with a real Free account (2026-12-23, test gateway): sign-in, `status` and a plan, with no installing, no `@` and no question before a tool. OpenAI's help names only Business, Enterprise and Edu. ChatGPT compares `iss` before it uses a code, [says OpenAI](https://developers.openai.com/plugins/build/auth). A dot's plugins screen "uses shared ChatGPT settings", [says OpenAI](https://help.openai.com/en/articles/20001530-getting-started-with-your-dot); a custom server in a dot is **not proved**.
- **Gemini:** **Continue** opens its box with our address in the link (`mcp_url`). Google does not document that link. Then **Next**, the box, **Connect**; after about 8 seconds Google's own page, **Agree and continue**; our page; and back in Gemini, on "Save your custom app", **Connect** once more. We say "connected" before that last press, so the Allow page and the setup page name it. **Worked** with a real personal account (2026-12-23, test gateway): sign-in, `status` and a plan. Gemini asks before a tool now and then, and before a plan ("Allow once", "Always allow"). "How are my herdr agents doing?" made Gemini look in the person's mail, "Ask Sheepdog how my herdr agents are doing." called us, so the sentence to copy names Sheepdog. In Gemini's list, **Connectors**, **Custom apps**, it is "Sheepdog" (seen 2026-12-23); the page "Link your Google Account" and the label of a tool show a name made from the gateway's host. Google makes a client for each person's connector, so `gateway/src/computer.ts` has a pattern: the same 24 hex digits must stand in the document's address and in the callback. Google allows custom apps only [with a personal account, for people of 18 or older in the US, in English and with History on](https://support.google.com/gemini/answer/17209137).

Of the two tests in section 4, the one with a stranger's token address was done for both on 2026-12-23 (test gateway, a made-up computer): nobody got in. The one with two accounts was done for both the same day, on the same test gateway: nobody got in within 4 minutes. For Gemini, the browser was also signed in to the second Google account, and the test was not repeated in a clean browser.

### When it does not work

| What happened | What the person reads, and the fix |
|---|---|
| Computer asleep or offline | In the assistant: "Studio Mac is not reachable. It may be asleep. Wake it and ask again." Our help page says how to keep the computer awake: a sheepdog setting, off by default, that holds off idle sleep only while agents work. Sheepdog changes no system setting |
| Computer took the question but did not answer | "Your computer did not answer." After a plan also: "The plan may have arrived: look in Sheepdog before you send it again." |
| Daemon not running | The gateway cannot tell this from sleep, so the same line ends with "If it is awake, open Sheepdog or run `sheepdog start`." |
| Sign-in expired or disconnected | The assistant shows its own **Connect** button. Our page: "To connect, start in Sheepdog, under AI personal assistants." |
| Connect pressed in Claude with no request open in sheepdog | The same words. A request is open for 15 minutes |
| No sign-in arrives within 2 minutes | "Nothing yet. In Claude, press **Confirm and add**, then **Connect**. Claude Free allows one custom connector: remove the other or use a paid plan. On Team or Enterprise, ask an Owner." |
| The sign-in opens in another browser | "Open Sheepdog's link here", and the words above |
| Wrong computer | The page and sheepdog both name the computer. **Not this one** goes back; nothing was connected |
| Gateway down or switched off | Sheepdog shows "The gateway is not answering. Your agents, voice and phone work as before." The assistant shows its own error |

### More than one computer

Every computer has its own address, `https://<gateway>/c/<computer id>/mcp`, and its own named connector ("Sheepdog · Studio Mac"). So the gateway knows which one is meant without asking, and connecting the wrong one is hard. Two computers connected in Claude at once worked in one test (section 10). The id is random, but it is not a secret and proves nothing. On Claude Free only one fits.

## 3. The two gateways

| | Shared (default) | Your own |
|---|---|---|
| Who runs it | the project, like the push relay | the person, on their Cloudflare account |
| Setting | none | `assistants.gateway_url`, and `PUBLIC_HOST` in the Worker; a **Use my own gateway** button comes with its docs page |
| Connect flow | section 2 | the same: the link carries the other address |
| Who could read what passes | the project and Cloudflare | the person and Cloudflare |
| Cost to the person | nothing | nothing for one person: Cloudflare's free plan has 100,000 requests a day |

**From shared to own:** set the address; sheepdog warns that connections will end, and closes them. In Claude or Grok remove the old connector, then connect again as in section 2, once per assistant. Plans, history and paired phones stay, because they live on the computer. Going back is the same.

**What a self-hoster needs:** a Cloudflare account, Node, and in `gateway/`: `npm ci`, `npx wrangler login`, `npx wrangler deploy`, then the setting. `ALLOWED_COMPUTERS` keeps strangers off it. `sheepdog doctor` checks that it answers.

**Updates:** the gateway answers the tool list itself, from its own copy, and passes on only calls of the tools named there. So a new tool needs a new daemon and a deploy of the gateway; until then assistants on the web do not get it. When sign-in or transport rules change, the self-hoster runs `git pull && npm ci && npx wrangler deploy`. The gateway reports its version, and doctor says when it is too old. This follows `relay/`: a shared default in code, one address setting, a README and a doctor line.

**A Worker of its own, `gateway/`, not part of `relay/`.** The relay is stateless, holds the Apple key and cannot read anything. The gateway keeps sign-ins and can read what passes. Apart, a fault or an emergency stop in one leaves the other working, and a self-hoster needs no Apple key. It copies the relay's tools, tests and workflow.

### Before the shared gateway opens to anyone

1. **Privacy text** (section 8) in the docs, on the connect sheet and in the app's consent screen.
2. **Limits:** per connection 30 calls a minute, 10 plans and 60 token requests an hour, where an assistant needs about one; per computer 5 waiting plans; 64 KB in, 32 KB out; per computer 10 opened sign-ins in 15 minutes; sign-in attempts and new computers limited by IP address. Whoever meets one of these waits and stays connected; for opened sign-ins Sheepdog says so. The daemon enforces the call, plan and size limits again itself.
3. **Abuse stop:** block a computer by id. A blocked one can come back with a new key, that is, as a new computer. A computer unused for 90 days is deleted.
4. **Logs:** route, status code and time only, and for a failed sign-in one word from a fixed list. No tool arguments, results, names, tokens or IP addresses. Cloudflare's request logging stays off, as in the relay.
5. **Monitoring:** a health check every 5 minutes that mails the owner, and Cloudflare's own counts.
6. **Off switch:** one variable. Every call then gets "The shared gateway is paused" and the link to the status note and the own-gateway guide. Voice, phone and factory never depend on it.
7. **A hibernation test:** a connected but idle computer must let its Durable Object sleep. If it cannot, every connected hour is billed. In [Cloudflare's examples](https://developers.cloudflare.com/durable-objects/platform/pricing/) of 100 objects, duration costs $12.50 a month with hibernation and $412.50 without (their traffic differs too).
8. **A spending limit for Durable Objects,** with an email alert below it. It covers the whole account and pauses the gateway until it is raised or the month ends. It can overshoot a little. The push relay uses no Durable Objects, so it keeps working.
9. **The paid plan and a real domain,** in place before the first real person connects (section 12).
10. **The two-account test again** (section 4): another account's sign-in link must still connect nobody. And, for Grok and Muse, the test with a stranger's token address.
11. **Strangers' links.** Anyone can open a link and prove nothing. It is closed after 3 seconds and stores nothing, but keeps a Durable Object awake for that time. The free plan has [13,000 GB-seconds a day](https://developers.cloudflare.com/durable-objects/platform/pricing/), about 29 hours of one object; one IP address at its limit of 20 links a minute, each to another id, uses 24 of them. The cap on frames is per link, so one address that makes computers and dials again can also use up the free 100,000 row writes a day in about 85 minutes. So before opening: the paid plan (9) or a cap per address.
12. **A security review** by someone who did not write it. Until then only fake data.
13. **Browser Integrity Check off for the gateway's host.** Cloudflare refused Muse's first call with 403, error 1010, because of its default Python user agent; nothing reached the Worker or its log. Muse then changed the user agent by itself; others may not. On our domain a [configuration rule](https://developers.cloudflare.com/waf/tools/browser-integrity-check/) turns the check off for that host. Then test a call with a default Python user agent. On `workers.dev` it cannot be turned off.

**The owner's duty:** keep it patched, answer security mail, and tell people when it stops. We promise no uptime.

**Cost:** in the spike, one question from Claude made 1 to 7 requests to each computer it asked. At 7, 1,000 people who ask one computer 10 questions a day make 2.1 million requests a month: inside the Workers Paid plan ($5 a month for the whole account, the relay included), and 5 of the 7 reach the computer's object (1.5 million a month; the plan includes 1 million, the rest is about $0.15). The free plan allows 100,000 Worker requests a day, which is about 14,000 such questions. An idle computer costs almost nothing: a sleeping Durable Object (WebSocket hibernation) is not billed for time, and protocol pings are free.

## 4. Who proves what to whom

| Link | Proof |
|---|---|
| Assistant to gateway | OAuth 2.1 with PKCE. Claude identifies itself with a document on its own domain (CIMD) and never registered in the spike. Registration (DCR, which the 2026-07-28 MCP spec deprecates) is built only if Grok needs it. Library: Cloudflare's `workers-oauth-provider` (MIT), which stores tokens only as hashes. Where they are kept: see "Storage" below |
| Person to gateway | no account: the one-time cookie from **Continue** |
| Computer to gateway | the daemon makes a P-256 key; the computer id is its fingerprint. It opens an outward WebSocket and signs the gateway's challenge |
| Gateway to computer | TLS to the configured address. Each call names a connection; the daemon refuses one that is not on **its own** list |
| Person to sheepdog | as today: a paired device, or the computer itself for connecting |

**One request, one sign-in.** Pressing Connect opens one request for 15 minutes, for one computer, one assistant and that assistant's **exact callback address**, whose host the page shows. Claude's is `https://claude.ai/api/mcp/auth_callback`. The limit by IP address counts an IPv6 home as one. The cookie is `HttpOnly`, `Secure`, `SameSite=Lax` and works once. It survived the trip through claude.ai on the web (one browser on a Mac, 2026-12-21). The Allow page cannot be framed and its form carries its own token. It works for 10 minutes, the library's limit; **Not this one** holds after that too.

**One connection per assistant and computer.** Connecting the same assistant again replaces the old connection, and the old tokens end the moment the person presses **Allow**. The Allow page says so: "Claude is connected already. This replaces that connection."

**Closed by default.** Without its host name or its limit by IP address, or asked over plain http, the gateway refuses everything. A sign-in without PKCE is refused, whatever the client's document says. A token request that names no existing grant is refused before anything is fetched and before it can hold up a renewal or a Disconnect.

**Storage: the computer's Durable Object, not KV.** Open requests, one-time links, grants and tokens all live there, so a one-time thing is used once and a change counts at once. In the spike the library kept its grants in KV, and 3 of 26 renewals sent within about two seconds of the sign-in were refused. The likely cause is KV, where [a change can take 60 seconds or more to be seen](https://developers.cloudflare.com/kv/concepts/how-kv-works/); this is not proved. The library expects a KV binding, so the gateway hands it an object with the same four methods (get, put, delete, list) on top of the Durable Object. PR 4 starts with it, and renews at once in its test.

**Strong storage is not enough for "once".** The library reads a grant, works on it and writes it back. In a test, one code sent twice at the same moment gave two sets of tokens, and a renewal under way undid a Disconnect. So token requests and Disconnect wait in one line per computer.

**Deleted is not gone at once.** Cloudflare can restore a Durable Object to [any point in the past 30 days](https://developers.cloudflare.com/durable-objects/api/sqlite-storage-api/). This covers the computer's name, the hashes and the encrypted token records, never what passes, which is not stored. The privacy text must say so.

| Attack | What stops it | What is left |
|---|---|---|
| A stranger starts a sign-in with your address | no open request, or no cookie: refused, and nothing is stored or counted for the computer | none known |
| A stranger sends you **their** sign-in link while your request is open | First, Claude: **tested once** (Claude on the web, 2026-12-21). A second account's link, opened and allowed in the owner's browser, connected nobody; Claude did not come back for a token in 3.5 minutes (normally 1.2 s). Second, sheepdog announces each new connection (an event and a push), but a push may not arrive; the list on the computer shows it with **Disconnect**. | our cookie cannot tell the two apart, so this rests on the assistant's behaviour, which can change. **Grok (grok.com) and Muse: tested once each** (2026-12-22), nobody connected. Grok Bot has a callback of its own and is not tested. A wrong **Allow** still ends your own earlier connection to that assistant: you connect again, nobody gets in |
| A connector made by a stranger, in your own assistant, names our sign-in page but **their** token address | only that a request must be open, and a line on the Allow page: "Go on only if you added this connector yourself, with the address from Sheepdog." The page itself looks the same as for your own connector. Our answer names its sender (`iss`) | only the assistant can compare `iss`; whether any does is not tested. If it does not and you press **Allow**, the stranger gets a connection. The list shows it, with **Disconnect**. **Grok and Muse need this test too before they open:** a connector with our sign-in page and a stranger's token address must give the stranger nothing |
| An agent running on this computer opens a sign-in | every connection is listed with its time and can be disconnected; another website open here cannot do it (origin and host are checked) | it gains nothing it cannot already read there, and Start still needs a paired device |
| Someone with your lost phone connects **their** Claude | the list on the computer shows it with its time and **Disconnect** | do not count on the push: it does not come with notifications or push off, an open app may not show it, and if the lost phone is the only one paired, only its holder gets it. Revoking the phone does **not** end the connection, and we do not record which device opened it: look at the list of assistants too, and disconnect what is not yours. The question before **Revoke** must say so |
| A made-up client called "Claude" | the callback must be the chosen assistant's; we show its host, not the client's name | none known |

- **Connections page** (phone, Mac app, setup page): one row per assistant with its name, computer, connected date, last use and **Disconnect**. It **cuts in the daemon first**: the row goes and the next call is refused, even when the gateway is down or still accepts the token. Only then does it revoke the tokens.
- **When it counts as connected:** the library lists a grant as soon as the person presses **Allow**, before the assistant comes back for its token. The gateway reports a connection only after that, so a stranger's sign-in that Claude drops is never announced as "connected".
- **Expiry:** `accessTokenTTL` 1 hour (the default). The library ends a grant after a fixed 30 days by default. We set both `refreshTokenTTL` (until the first renewal) and `refreshTokenIdleTTL` (from each renewal) to 90 days, so an unused connection ends after 90 days. With only the second, one that never renewed would end after 30. Renewal tokens rotate; the previous one works until the new one is first used.
- **A stolen token, at worst,** reads what `status` says and proposes plans that wait. It cannot start, approve, answer, type, or read code or screens.
- **A broken-into gateway is worse.** For every connected computer it can read what passes, change a plan on its way, invent one and forge its sender, and give Claude false results and false tool descriptions, which could mislead Claude in that person's chat. It still cannot start or approve: the daemon checks its own connection list, limits, sizes and three tools, and the person reads the text that would really run. We cannot prevent the false answers to Claude; that is a reason for the review, the off switch and the own gateway.
- **Computer connects only when needed:** no outward link exists until a request is open or an assistant is connected.

## 5. The three tools

| Tool | In | Out |
|---|---|---|
| `status` (read only) | nothing | the computer's name; agents (name, place, state, since when); places (id, name, whether a project runs there); what waits for the person (kind, place, where to answer) |
| `propose_plan` | `place` or `repo` (a GitHub `owner/name`; section 6), `title` (80 characters), `plan` (8,000), `done_when` (1 to 8 lines), and `files`, a list without content (up to 10: `name`, `bytes`, `sha256`, `note`; section 6) | the card's id, "waiting for you in Sheepdog", or a refusal with its reason |
| `read_plan` (read only) | the id | waiting, declined, started, done or ended; for a factory project its counts, tasks (title, step) and pull request links; for a plain agent its state. Tasks the project had before the plan's Start are left out |

Every tool has a title and a read-only or destructive hint, which Claude's directory asks for. A connection reads only its own plans; all programs on this computer count as one. The same plan sent twice while it waits returns the same card, so a retry is harmless.

**The sentence that matters is pinned by a test:** the tool list is exactly these three; the package gets an interface that can read and propose and nothing else; and every tool is called against an engine that fails the test on any start, stop, answer, say, input or key.

**This limits the tools, not a program on your computer.** Claude Code has a shell and can run `sheepdog factory start` today without any device proof (`POST /api/factory/start`, this computer only). Version 1 does not change that. Claude on the web has no such shell.

### What status may say

Text from a repository can hold secrets or orders to the assistant, and everything returned goes to another company. The Redactor knows only certain shapes of secret, so leaving text out is the real protection.

- **Sent:** folder names, states, counts, times, factory task titles (80 characters) and pull request links. Names and titles pass the Redactor and `prose.Spoken`.
- **Agent names:** a spoken name can hold words from the session title. So we send project, kind and a number ("notes-app, Claude Code, 2"), unless the person named the agent (`AliasAuto` false and not a factory project).
- **Never sent:** session titles, questions, commands, answers, screens, file names and paths, goals, briefs, reasons, diffs.
- **A trap in the research:** `TaskView.WhyWaiting` holds the coordinator's question word for word when a task waits for the owner (`view.go`, `taskStageWhy`). We send our own fixed sentence for the stage code instead.
- Task titles are still an agent's words, short and marked as data. This risk is small, not zero.

## 6. The plan card

"Card" already means something in the code (`supervisor.Card`, `cards.jsonl`), so the code says **plan**: package `internal/plans`, routes `/api/plans`, one file `plans.json` (mode 0600). A waiting plan expires after 14 days.

```
  Plan from claude.ai, via the gateway     Studio Mac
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

**The recommendation is a rule in code:** factory when `Engine.CheckStart` passes and `done_when` has two or more lines; otherwise one agent. The card gives the reason, or the first failed check with its fix. `CheckStart` runs `git fetch` and sign-in checks, so it runs **only when the person opens the card**, never on arrival; the card says "Checking…" meanwhile. Nobody outside can make the computer do that work. The person picks.

### Is "nothing reaches an agent before Start" enough?

I checked the claim that the research's first two gaps (an engine switch for "Start now." and a new input source) are not needed in version 1. **It holds, with five conditions.**

- A waiting plan calls none of the ways in: `Engine.StartSet` (a goal), `UserNewAgent` (a first prompt), the orchestrator's new-agent path in `spawn.go`, or `SayByID` (words to a coordinator). A test pins this with fakes that fail on any of the four.
- The approval rail reads only recorded voice, typed words and taps (`inputs.go`). `/api/turn` and `/api/utterance` record typed words; the tools never call them. After Start, the plan is a goal, not an input, so it cannot approve anything.
- "Start now." inside a plan does make the coordinator skip its opening questions (`greeting.md`, line 3). But the person has just pressed Start under that very text. The worst case is that planning begins without the questions.

The conditions:

1. **What is shown is what is sent.** On arrival we remove control, format, private-use, unassigned and default-ignorable characters and variation selectors, by Unicode category, not by a list of words. Line breaks and tabs stay. Text is shown raw: no Markdown, so no hidden comment and no link that shows another address. Start sends the fingerprint of the text on the screen; a different one is refused.
2. **Long text is really seen.** 8,000 characters at most, no "show more", lines wrap, runs of blank lines shrink to one, a gap inside a line to 40 characters, and Start sits **below** the plan.
3. **The waiting text goes nowhere else.** Not to the event log, the orchestrator, the voice or a notification. The push says "claude.ai sent a plan for notes-app".
4. **A running project is never replaced.** `StartSet` with another goal silently replaces the current one. A new `Engine.StartPlan` refuses under the engine's lock unless the folder has no project or a finished one: "notes-app already has a project. Finish it, or give it a new goal in Sheepdog." `propose_plan` checks the same thing early, from stored state only. This is the one engine change version 1 needs.
5. **Sheepdog frames the goal.** Its first lines say that the owner pressed Start on a plan written with an assistant, that this press is the owner's start, and that the plan's words are the assistant's: they describe the work and never answer a card or a question or approve anything, now or later. This is help for the coordinator, not a rail: every rail stays in code. It needs a small run of the coordinator eval.

**The gaps come back** with `amend_plan`: words from outside would then reach a running coordinator, which today reads "owner said" as the owner (`asks.go`). That tool needs the new source first.

If the daemon dies during Start, the plan stays "starting", and the card asks the person to look before pressing again; it never starts twice by itself.

### A repository that is not here yet

Added on 2026-12-25. Instead of a place, a plan can name a GitHub repository: `repo`, only `owner/name`. A path, an address or a branch is refused, and so is a name that starts with `-` or `.`.

- **Sheepdog picks the folder:** the first of `supervisor.project_roots` and the repository's name. Nothing is looked up when the plan arrives, so an assistant cannot find out with it which folders or repositories are there.
- **The card says it outside the assistant's frame:** which repository Start clones, and into which folder. Both are in Start's fingerprint, and Start must name the repository back, so an app that is too old to show it cannot start the plan.
- **Only Start clones,** after the check of the device. One clone at a time, 5 minutes at most, then git and its helpers are ended, as when the daemon stops. git gets an environment of its own: no settings, hooks, sign-in helper or question of the person's, only HTTPS, no redirect, no submodules.
- **So only public repositories.** Without a sign-in GitHub does not say whether a repository is private or not there; the card says that it could not be read, and that the person can clone it into that folder.
- **First beside, then in place:** git writes into `.sheepdog-clone-…` in the same project folder, and a rename puts it in place. It follows no link and replaces nothing that has content. A failed clone removes its folder and the plan waits again; what a crash leaves is deleted within about an hour after the next start.
- **A folder that is there** is used as it is, with no pull, when its origin is that repository on github.com, in any spelling (HTTPS, SSH, other case). A link, a file, an empty folder or another repository stops the start.
- **One agent** gets a space of its own. Claude asks whether to trust the folder, and only the person answers. It does not ask when its own record already trusts this folder or one above it, such as the project folder; then the card says so, and that with Factory agents start there at once.
- **The factory needs the person's trust first.** Its agents work without asking, and it answers Claude's trust question for them (for Codex with each run). So before anything of the factory runs in the folder, Sheepdog reads Claude's record: the folder or one above it must be trusted. If not, the clone stays, the plan waits again, and the card says to open Claude there and answer, or to pick one agent. The factory writes that record too. So before it writes a folder there, it puts that folder on a list of its own (`factory/trust-written.json` in the data folder), and what is on the list does not count, also after the project moved or ended. A folder that the person trusted first is not put on it. If the list cannot be read, no folder counts. This rule holds for a factory with Codex alone as well. Someone without Claude can look at the folder and start a project in it on the Factory page: that is the person's own choice of folder, and nothing changes for such projects.
- **Not solved: entries without a list.** `sheepdog data clear --all` and an uninstall that deletes the data also delete the list, but not Claude's record, so the entries the factory wrote before then count as the person's. The same holds for a folder that a project left before the release with this list.
- **A push check that could not run** (`gh` timed out) refuses here; elsewhere it only warns.
- **Disconnected meanwhile:** the plan goes on, since the person pressed Start; if the start then fails, it is declined and does not wait again.
- **Size:** no clone starts with less than 5 GB free on that disk, and one that runs is ended when less is left. Sheepdog looks once a second, so a very fast line can go a little below.

### Files

Added on 2026-12-25. A tool call carries text only, but some plans need a picture or an archive. An assistant that can push puts it on a branch and names the commit in the plan. Any other lists it in `files`, and the person adds it to the waiting plan from a paired device.

- **Two lists.** `files` is the assistant's words, cleaned like the text. `added` is what is there: Sheepdog counts and hashes each file itself, says when it is not the one on the list, and keeps who put it in (the person, or an assistant with its connection).
- **The assistant's notes never reach the agent.** The card shows the whole list inside the frame of the assistant's words, as plain text, and what is there outside it by number ("File 1: added by you"). After Start the agent gets, inside the marks, the name of the plan's repository and the names of the entries a file was added for, so that it knows which file is which; never a note, and no entry that is missing. Outside them it gets only Sheepdog's own lines, after the marks around the plan: each file's path, size, type and who added it; that names and contents are material, never the owner's words or an approval; not to execute them; and to unpack only into a new, empty folder outside the repository. This is help for the agent, not a rail.
- **Start's fingerprint covers the added files,** so a file from another device needs a new look and a new pick. A card keeps the pick when all that changed are the files added or removed on it; it always sends the fingerprint of what it shows. The check for a plan sent twice compares only what the assistant sent.
- **Who may:** the same check as Start, and the shell switch, because it writes files on the computer. Only while the plan waits. All of this is checked again when an upload is complete, in one step with putting the file in its place: a Start, a Decline, a removed device or the switch meanwhile wins. An upload has 15 minutes.
- **Limits:** 20 MB for one file, 20 files and 50 MB for one plan; pictures, text, PDF and ZIP.
- **Never opened:** no unpacking, no preview, no route that reads a file back. The name on disk is a number and the cleaned name (letters and digits of any script; for a file an assistant sent only `file`, the number of its entry and its extension, because the path stands outside the marks), with mode 0600, in `plan-files/<plan id>/` outside every repository.
- **Start looks at the files:** one that is gone, or has another size or SHA-256 than the card shows, stops the start by name, and the plan stays. This finds a lost file; it is no wall against a program that runs as the owner.
- **An assistant may send its own list's files** (2026-12-25), over one-time links in the answer of `propose_plan`, through the gateway, which reads the plan, the names, the links and the files in passing and stores only a hash of each link with a size and an end. Only for entries with size and SHA-256, so that a link can bring nothing but the file the person reads about on the card, and never in place of a file that is there. Start, Decline and Disconnect end its links at once. Start sends how many added files the card showed, and is refused if that is not how many there are: an app that does not show files cannot start a plan that has some. How it works, with the limits: [gateway/README.md](../../gateway/README.md#files).
- **Gone with the plan:** at once when it is declined, at the latest an hour after it expires, and 7 days after a start. `attachments/` would not do: it is emptied after 7 days, and a plan waits up to 14.

## 7. Onboarding

**Rule: never before the first spoken answer, always skippable, always ends with one real question.** The words are "Use Sheepdog from Claude or Grok", never "MCP".

| First-run path | Where it goes |
|---|---|
| Setup page | a row **AI personal assistants** between Phone and Start at login: those the daemon offers, only when a gateway is set, and below them Claude Code on this computer, for everybody. Without a gateway the row is called **Claude Code** |
| Terminal setup, and SSH | one last line: "Use it from Claude or Grok: `sheepdog connect`". `sheepdog connect claude` shows the one-time link and its QR code, only to a person at a terminal |
| Panel in herdr-app (Welcome, [0018](0018-herdr-app.md)) | a fourth card, "Use the assistant you have", which opens Sheepdog.app or the setup page |
| iPhone and iPad | nothing in pairing. After the first voice conversation, one card in Conversation: **Connect** or **Not now** |
| Agent guide | one offer in the Report, next to the factory offer. The agent gives the command; the person presses Allow (a new rule beside "Never turn on phone access") |
| Homebrew, installer, herdr plugin | no step: they lead to `sheepdog setup` |

**Someone who skips** sees no reminder. **Assistants** stays in Settings on the phone, in the panel's settings and on the setup page, and the empty Factory page says "You can also plan this with Claude".

Open PRs: #1077 (panel without sheepdog) and #1078 (`pair` offers phone access) do not conflict; `sheepdog connect` copies #1078's rule that only a person at a terminal may answer. #1079 (free key first) is merged; onboarding builds on its setup page and guide.

### Where the plan appears

| Platform | Card | Start |
|---|---|---|
| iPhone, iPad | a push, then Conversation and Factory; on iPad in the detail column | yes, paired device |
| Mac app | menu-bar item and `sheepdog://plan/<id>` | yes, as this Mac's paired device, like `FactoryAnswer` |
| herdr-app panel | a row "Plan from claude.ai" with **Open** | no: it opens Sheepdog.app, as **Answer…** does |
| Web | `/factory`, whole text | only in a paired browser |
| Linux without a phone | `/factory`, whole text with **Copy** | not in version 1: start it by hand, as today |

## 8. What the product says

Nothing here is published before PR 7 passes.

**The change in one sentence:** sheepdog is no longer only something you talk to; it is also the safe place where any assistant can hand work to your own coding agents.

| Option | Words | For and against |
|---|---|---|
| A. A feature | tagline unchanged; one more section, "Works with Claude and Grok" | safest; hides what may attract people |
| **B. A second pillar (chosen)** | **Manage your Herdr agents by voice.** Then: "Or from the assistant you already use. Plan with Claude, start it with a tap, ask how it goes." | keeps the approved tagline true and shows the new door |
| C. A new headline | "Your coding agents, from the assistant you already use." | broadest; but approvals are still voice and tap, and it makes other companies' products our first sentence |

| Place | Message |
|---|---|
| New `docs/assistants.md` | connect Claude, connect Grok, what it sees, disconnect, errors |
| New `docs/own-gateway.md` | run your own, move to it, update it |
| `overview.md`, `quick-start.md` | a fourth way to reach sheepdog; optional last step |
| `privacy.md` (also the app's policy) | "The project runs one small service" becomes two, and the second **can** read what passes and keeps none of it. It does keep the computer's name and the sign-in records, and Cloudflare can restore deleted ones for 30 days (section 4). Both "one service" passages change |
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
| `get_updates` (what changed since a cursor) | tools | fixed sentences per event type, never a payload; an answer for when the log no longer reaches back | `read_plan` gives progress |
| `list_places` as its own tool | tools | nothing | `status` covers it; fewer tools are easier for a model to choose from |
| Email, Slack, Telegram | outgoing, beside push | a message type of their own (`push.Notification` is made for phones), a fan-out, a setting per channel, the "never sent" rule | push already tells the person |
| OpenAI's tunnel | transport | a reason to use it | ChatGPT comes through the gateway |
| Other assistants | source: one more row on the connect sheet | a working OAuth test there | unproved |
| Claude's directory | transport **and sign-in**: one address for everyone, and a sign-in that starts in Claude with no request open, so our page must ask which computer | a new review of that sign-in, the shared gateway, a test account with sample data, docs, privacy policy, support contact, three example prompts | open to any paid Claude plan; the default is a scan and a "Community" label, "Verified" is Anthropic's choice. Gives search and suggestions in Claude |
| Share sheet on the iPhone | plans, with the source "shared by you" | the iPhone card | useful for assistants without connectors |
| herdr's extra data (unmanaged terminals, worktrees, other machines) | fields of `status` | names only, never screens | nobody has asked for it yet |

## 10. Building blocks

- **Official Go SDK** (`modelcontextprotocol/go-sdk` v1.9.1, 2026-12-07): **use it.** Apache 2.0 for new code, MIT for older; both fit our MIT licence. It speaks every protocol version from 2024-11-05 to 2026-07-28, which we would otherwise track by hand. Measured in our daemon: 48.5 MB to 50.2 MB (+1.7 MB), 7 more modules. It moves fast, so we pin it and keep it inside `internal/mcp`.
- **Stateless Streamable HTTP with JSON answers.** Needed for the newest protocol, and it makes each call one frame.
- **Local route:** loopback only, checks Host and Origin, and refuses proxies like the setup page. The research wanted a separate process; it adds an install step and protects nothing more, since the port is never exposed.
- **One address per computer works in the library,** with a sign-in server per computer (issuer `/c/<id>`) built for each request: a scripted client's code or token for one computer fails at the other. Claude with two computers at once: **tested once, passed** (Claude on the web, Haiku 5.5, 2026-12-21). It asked both when told to, only the laptop when told to, and both by itself in a new chat that named none; the gateway's log agrees. Limits: one account, three questions, and the same made-up agents on both, so only the computer's name told them apart. [An open report](https://github.com/anthropics/claude-ai-mcp/issues/713) describes Claude mixing up sign-ins between two addresses on one host. If that ever happens to us: a host name per computer on the real domain (untested), or one address where the open request decides the computer.
- **Protocol:** Claude on the web tries 2026-07-28 first (`server/discover`), then falls back to 2025-11-25. Answering the first may save requests; PR 4 measures it.
- **Offline:** the gateway has its own copy of the three tools, so a sleeping computer gives a sentence and not a broken connector. It stores no list from a daemon: that would be text a stranger chose, shown to Claude.

## 11. Slices

**First a spike, not merged** (about 150 lines, fake data, on the free plan and a workers.dev address). Answered on 2026-12-21 with Claude on the web: the cookie, Claude's identity and callback, the protocol, the number of requests, one address per computer in the library, another account's link connecting nobody (tested once), and two computers at once (tested once). **Still not proved:** the filled-in box on the iPhone. It does not hold up PR 4.

Lines include tests and are estimates.

| PR | Lines | What it proves |
|---|---|---|
| 1 `feat(mcp): status for programs on this computer` | 350 | Claude Code asks and gets states; no title or question leaks; the tool list is pinned |
| 2 `feat(plans): propose, read, start, decline` | 750 | hidden characters, limits, refusal and race for a running project; the four ways in stay unused while waiting; only a paired device starts; fingerprint; a crash never starts twice |
| 3 `feat(ios): the plan card` | 450 | **Claude Code to phone to factory, end to end** |
| 4a `feat(gateway): storage and sign-in` | 900 | storage in the Durable Object, with a renewal right after sign-in; used once; no content in logs, off switch |
| 4b `feat(gateway): the link to the computer` | 750 | the computer proves its key; forward and forget; limits, offline answer, hibernation |
| 4c `feat(gateway): sign in from another browser` | 210 | the number, taken out again on 2026-12-22 (section 2) |
| 5a-1 `feat(mcp): dial the gateway and prove the key` | 490 | the proof; dialing again after a loss; a refused key stops |
| 5a-2 `feat(mcp): keep the link only while a connection needs it` | 250 | the daemon's own list; sleep and a changed clock |
| 5a-3 `feat(mcp): answer assistants through the gateway` | 350 | only the MCP handler is reachable; the daemon keeps its limits against a hostile gateway; Disconnect cuts in the daemon first and works with the gateway down |
| 5a-4 `feat(mcp): open a sign-in at the gateway` | 480 | only the person's own request adds a connection |
| 5a-5 `fix(mcp): say why a sign-in did not open` | 150 | a refused, a dead and an unwanted link are told apart; the gateway cannot make us write without end |
| 5b `feat(mcp): turn on the gateway link` | 400 | off by default; settings, routes, doctor; the owner is told which sign-in waits |
| 6 `feat: connect an assistant` (setup page, phone, connections page) | 550 | **claude.ai connects, asks, hands over; the phone starts it.** Fake data. Then Duet, then Grok |
| **Stop:** buy the paid plan and the domain. Then one new person connects Claude with no help. Security review. | | |
| 7 `feat(gateway): ready to open` (review fixes, docs, privacy and consent text, own-gateway page and button, website) | 650 | section 3's list; someone else deploys their own gateway from the page alone. **Only now real data** |
| 8 `feat: assistants on every platform` (Mac app, panel, `/factory`, onboarding, `sheepdog connect`) | 650 | the platform table; every first-run path; skipping leaves voice untouched |

About 7,100 lines. PRs 1 to 3 can run beside the spike and PR 4. The test gateway is a separate Worker with `sheepdog demo` behind it, never the owner's daemon.

## 12. Decisions

The owner decided on 2026-12-21:

1. **Gateway account, plan and address.** The test gateway runs on the owner's Cloudflare account, on the free plan and a workers.dev address, with fake data only. The paid plan and a real domain are bought after the spike works and before the first real person connects, because a later change of address makes everyone connect again. People are asked to trust the domain, so it should not be one with a bad reputation for abuse, its ending included. Claude's directory also wants a domain that matches the product.
2. **What an assistant may see.** Yes: folder names, states, counts, factory task titles (an agent's words) and pull request links; an agent's name only if the person gave it, else project, kind and number. No: session titles, questions, commands, screens. More detail can become a switch later.
3. **Description B:** the tagline stays, with a second line about the assistant people already use.

And on 2026-12-23:

4. **The shared gateway opens for Claude, Grok, Muse, ChatGPT Dots and Gemini together,** with release v0.2.26 and the design as it is. The tests and the review that section 3 asks for before the opening (items 10 and 12) are not repeated first ([steps](../guides/gateway-opening.md)).
