# Opening the shared gateway

How the shared gateway opens, for Claude, ChatGPT, Grok, Gemini and Meta Muse together ([0019](../design/0019-connect-assistants.md)).
To shut it: [gateway-emergency.md](gateway-emergency.md).

**It opened with v0.2.26 on 2026-12-23.** The steps stay as the record of how, and for a later
deploy (step 7).

**Owner** buys, clicks in dashboards and approves. **Agent** does everything else and
never types a token. The gateway's host is `gateway.sheepdog.top`.
Do the steps in order. Only made-up data passes until the release in step 12.

**Decided by the owner on 2026-12-23:** all five open on the same day, with release v0.2.26 and with
the design as it is. Steps 9 and 11 are not repeated first. The new front page (#1151) is part of this release.

Clicks marked * come from Cloudflare's docs of 2026-12-22, not from our own try. If a
button has another name, stop and look; do not guess.

| # | Step | Who | Time |
|---|---|---|---|
| 1 | Domain | Owner; bought on 2026-12-22 | up to a day for the nameservers |
| 2 | Paid plan | Owner | 3 min |
| 3 | Spending limit and alert | Owner | 5 min |
| 4 | Domain's security settings | Owner | 10 min |
| 5 | Deploy token and environment | Owner | 10 min |
| 6 | The host in the code | Agent | done with #1213 |
| 7 | Deploy | Agent, Owner approves | 10 min |
| 8 | Health check, and a try of the emergency page | both | 20 min |
| 9 | Two-account test | not repeated (owner, 2026-12-23) | |
| 10 | One idle night | Agent | a night |
| 11 | Finish the security review | not repeated (owner, 2026-12-23) | |
| 12 | Merge docs and default; release | Agent, Owner approves | half a day with CI |
| 13 | First person | Agent watches | 1 day |
| 14 | First week | Agent, daily | 5 min a day |

## 1. Domain (Owner)

`sheepdog.top` was bought at Spaceship and stays registered there. Cloudflare runs its DNS, as a
zone on the free plan. The host is part of every connection: **changing it later makes everyone
connect again.** Use the domain for Sheepdog only.

1. Cloudflare, the account that has the push relay: add `sheepdog.top`, plan **Free**. It shows two nameservers.
2. Spaceship, the domain's nameserver settings: replace the ones there with these two. If DNSSEC
   is on there, turn it off first, or the domain stops answering.
3. Open the mail that asks you to confirm your address. Without it the domain can be put on hold.
4. Spaceship: auto-renew on. If the domain runs out, every connection ends.
5. Make no DNS record for `gateway`. The deploy makes it, and an old CNAME would stop it.

- **Check:** `dig +short NS sheepdog.top` shows Cloudflare's two; the dashboard says **Active**.
- **Undo:** put Spaceship's own nameservers back. The gateway is then unreachable.

## 2. Paid plan (Owner)

1. **Workers & Pages**, then the plan box: change **Free** to **Workers Paid**, $5 a month.
   Cloudflare's docs do not show this page. It covers the push relay too.

- **Check:** **Workers & Pages** says **Paid**.
- **Undo:** **Billing**, **Subscriptions**, cancel. Pause the gateway first.

## 3. Spending limit and alert (Owner)

1. **Billing**, **Spend limits*** (also called **Spend Management**).
2. In the row **Durable Objects**: limit **25** dollars a month, your mail address,
   **Block usage** on. Save.
3. **Leave the row Workers alone.** Its limit would stop the push relay too.
4. **Billing**, **Billable Usage***, **Create budget alert**: **10** dollars, your mail address. Save.

- **Check:** the Durable Objects limit says **On**. The alert is listed.
- **Know:** the limit counts use beyond what the plan includes. It reacts late, so a bill can
  go a little over. When it is reached, the gateway stops until the next billing month or a
  higher limit. Plain Worker requests are not under it.
- **If the page has no field for a mail address:** tell the agent. The `cf` tool can set one.
- **Undo:** remove both on the same pages.

## 4. The domain's security settings (Owner)

Open the domain in the dashboard first.

1. **Rules**, **Create rule**, **Configuration Rule***. Name: `gateway: no browser check`.
   Custom filter: **Hostname** equals `gateway.sheepdog.top`. Setting: **Browser Integrity Check**, off. **Deploy**.
   Without it, Cloudflare refuses programs with a plain user agent (error 1010).
2. **Security**, **Settings***, filter **Bot traffic**: **Bot fight mode** off. In **AI Crawler
   and Agent access policies**, **Agent** says **Allow**.
3. **Security**, **Security rules***, **Create rule**, **Custom rules**. Name: `Claude's servers`.
   **IP Source Address** is in `160.79.104.0/21`, `153.61.208.0/20`. Action **Skip**, option
   **All rate limiting rules**, nothing else. **Deploy**. Do this before the next rule.
   All people who use Claude reach us from these addresses, so a block on one could shut Claude out
   for everybody. They are in [Anthropic's list](https://platform.claude.com/docs/en/api/ip-addresses)
   (outbound, read on 2026-12-22). The gateway's own limits for each connection still count.
4. **Security**, **Security rules***, **Create rule**, **Rate limiting rules**. Name:
   `one address`. Field **URI Path**, **starts with**, `/`. Characteristic: **IP**.
   When the rate exceeds **100** requests in **10 seconds**: **Block**, for **10 seconds**. **Deploy**.
   The free plan has one such rule. It can name neither a host nor an address: it counts the whole
   domain, and the exception has to be the rule before.

- **Check:** the agent does, in steps 7 and 9.
- **If Skip does not offer rate limiting rules:** leave rule 4 off and tell the agent. Cloudflare's
  docs give the free plan five custom rules with Skip, but do not say it for this option.
- **Undo:** switch the rule off in its list. Never switch off rule 3 while rule 4 is on.
- **Grok and Muse:** we do not know which addresses they call from. **ChatGPT Dots and Gemini:** OpenAI
  publishes about 400 ranges and Google about 150, and they change, so rule 3 does not have them.
  Many people may share one address, as with Claude: look at the blocked addresses every day in the first week (step 14).

## 5. Deploy token and environment (Owner)

**Do this before anyone starts the deploy workflow.** GitHub makes a missing environment by
itself, without protection. It would hold no token, so nothing could be deployed.

1. Cloudflare: **Manage account**, **Account API tokens***, **Create Token**, permissions
   **Edit Cloudflare Workers**. Limit it to this account and this domain. Create, copy.
2. GitHub, the repository: **Settings**, **Environments**, **New environment**, name `gateway`.
3. **Required reviewers:** you. Leave **Prevent self-review** off, or you cannot approve.
   Save the protection rules.
4. **Deployment branches:** **Selected branches and tags**, add the branch `main`.
5. **Add environment secret:** `CLOUDFLARE_API_TOKEN`, paste the token.
6. **Add environment variable:** `CLOUDFLARE_ACCOUNT_ID`, the same value as in the environment `relay`.

- **Check (Agent):** `gh api repos/{owner}/{repo}/environments/gateway` shows
  `required_reviewers` and `branch_policy`; `gh secret list --env gateway` shows the name.
- **Undo:** delete the token in Cloudflare, then the environment.

## 6. The host in the code (Agent)

`gateway/wrangler.toml`, part `[env.shared]`, has the host in `routes` and in `PUBLIC_HOST`.
`DefaultGatewayURL` in `internal/config/push.go` says the same since step 12.

- **Check:** #1213 is merged, and `TestDefaultGatewayIsTheSharedOne` passes: both places say the same.
- **Undo:** revert it.

## 7. Deploy (Agent starts, Owner approves)

**Never deploy from a computer.** It skips the approval, and it can open a paused gateway again.

**Before the first deploy that lets assistants send files** (`/u/` in [gateway/README.md](../../gateway/README.md#files)),
the owner looks at step 3 again in the dashboard, because a file keeps a Durable Object awake for up to 2 minutes:

- the **Durable Objects** spending limit is **On**, 25 dollars, with **Block usage**;
- the budget alert at 10 dollars is listed, and both go to an address the owner reads;
- **Billable Usage** shows what a normal week of duration is, to compare in the week after.

Not looked at: do not deploy, or deploy with a sentence in `PAUSED_FILES`.

1. Agent: `gh workflow run gateway-deploy.yml -f host=gateway.sheepdog.top`.
2. Owner: GitHub, **Actions**, **Gateway deploy**, the run, **Review deployments**, tick
   `gateway`, **Approve and deploy**.
3. Agent checks. A new domain's certificate can take some minutes.

| Check | Right |
|---|---|
| `curl https://gateway.sheepdog.top/v1/health` | `{"ok":true,…}` |
| the same with `-A Python-urllib/3.12` | the same, no 403 and no 1010 |
| 150 quick requests to it from one address | some 429; fine again after 10 seconds |
| the push relay's `/v1/health` | as before |
| Cloudflare's list of Workers | `sheepdog-gateway-shared` has `gateway.sheepdog.top` and no workers.dev address |

- **Undo:** the emergency page. A later deploy can be taken back: the Worker,
  **Deployments**, the three dots at the older one, **Rollback**. The first one cannot. A rollback
  brings back that version's `PAUSED` and `BLOCKED`, mostly empty: set them again, then check `/v1/health`.

## 8. Health check, and a try of the emergency page (both)

1. Agent: `gh variable set GATEWAY_URL --body https://gateway.sheepdog.top`. From now on
   `gateway-health.yml` asks every 5 minutes. The first run that finds the gateway down fails, and
   GitHub mails the person who last changed the schedule. It costs nothing and needs no new account.
2. Owner: GitHub, your picture, **Settings**, **Notifications**, **Actions**: mail for failed
   workflows is on.
3. Agent: the trial Sheepdog of step 9 has a sign-in open, so its link to the gateway is up.
4. Owner: pause the gateway as the [emergency page](gateway-emergency.md) says, with a clock.
   Agent: `gh workflow run gateway-health.yml`; the run fails. A second run only warns.
5. Agent: **pausing does not cut links that are open already.** Note whether the trial's link stays
   up. Its sign-in page must show the sentence, so nothing gets through.
6. Owner: the mail is there. Open the gateway again: empty `PAUSED` in the same place, or approve
   one more deploy if the dashboard refuses an empty value. The agent's next run is green.

- **Know:** GitHub may start a run late or skip one, so "every 5 minutes" is a wish. One
  outage is one mail: later runs are green with a warning, and no mail says that it is up again. After 60 days without any activity in the
  repository GitHub stops the schedule.
- **Undo:** `gh variable delete GATEWAY_URL`. This also stops the mails.

## 9. Two-account test (Owner and a second person)

**Not repeated before the opening** (owner, 2026-12-23). The test gateway's results are in design 0019,
section 4. These steps stay for a later try.

It asks: can a stranger get into my computer by sending me **his** sign-in page? Made-up data
only. The agent runs a trial Sheepdog with `gateway_url = "https://gateway.sheepdog.top"` in its own config.

1. Second person, in their own Claude: add a custom connector with the trial computer's
   address (`https://gateway.sheepdog.top/c/…/mcp`, the agent gives it). Press **Connect**. Stop at the page
   that opens and send its address to the owner.
2. Owner, on the trial's setup page: **Continue**, **Open the sign-in page**, **Continue to
   Claude**. Do nothing in Claude's form.
3. Owner, in the same browser: open the second person's address. Press **Allow**.
4. Wait 4 minutes.

- **Pass:** the trial shows no connection, and the second person's Claude cannot use Sheepdog.
- **Fail:** **do not open.** Disconnect, pause the gateway, tell the owner.
- Then the owner connects their own Claude the normal way, asks "What are my agents doing?"
  and sends a plan. Leave it connected for step 10. In the domain's **Security**, **Analytics**, the
  calls to `/mcp` come from the two ranges of step 4, and none was blocked.
- Write the result into design 0019, section 4.

## 10. One idle night (Agent)

**First result: it sleeps.** Read in the dashboard on 2026-12-23 at 09:29 UTC. A trial on a Linux computer
had its line to the shared gateway open since 07:20 UTC, without a break, with Claude connected since 08:03.

| Seen | Value | If it had stayed awake |
|---|---|---|
| **Durable Objects**, **Usage**, Duration: the whole account since the billing period began that day | 6.92 seconds (about 0.9 GB-seconds) | about 7,700 seconds (about 980 GB-seconds) for the trial alone |
| Requests to the shared gateway's objects in 24 hours, with our other tries | 28 | |

That is two hours, not a night, and the owner decided to open on it. Whether a `ping` counts as a request
cannot be read from so few. Still to do: the look in the morning, and the question to Claude below.

The trial stays connected and nobody asks anything.

- **Check:** in the morning, the Worker's **Metrics** show almost no Durable Object duration for
  the night. A computer that stays awake uses about 11,000 GB-seconds a day.
- **Check:** **Billable Usage** shows almost no Durable Object requests for the night. Cloudflare says
  that our `ping` every 30 seconds "will not be charged", but in a note about duration only. If it does
  count, one computer makes about 144 requests a day.
- **If not:** do not open. Each connected computer would cost money all day.
- **Then, before you disconnect:** ask Claude "What are my agents doing?". Its token is over an hour old by
  now. **Pass:** it answers without a new sign-in. If it asks for one, do not open: the renewal is broken.
- **Grok and Muse** answered the same question over an hour after they last asked, on the test gateway
  on 2026-12-22, without a new sign-in. **ChatGPT Dots and Gemini** answered and sent
  a plan on 2026-12-23; the question an hour later comes in step 12.
- **After:** disconnect, remove the connector in Claude, stop the trial.

## 11. Finish the security review (Agent)

**Closed as it stands** (owner, 2026-12-23): no more security tests before the opening.

Design 0019, section 3, item 12. A reviewer who wrote none of the code did it on 2026-12-22, on main
at 8eeb8c25, and found no way to another person's computer. What was left then:

| From the review | State |
|---|---|
| limits for token requests and opened sign-ins (F1); our page when another website presses **Continue** (F5) | in the code since #1197 and #1198 |
| the rule for one address and the spending limit (F2) | steps 3 and 4 |
| the two-account test on the final domain (F3) | not repeated, step 9 |
| words: read a plan as if a stranger wrote it (F6); Cloudflare can see addresses | #1173 and #1200, before step 12 |
| what changed after 8eeb8c25: #1197, #1198, #1213 | read for Claude on 2026-12-22, at 049bea42: fine to open, with rule 3 of step 4. Later changes in `gateway/` or `internal/gateway` need a read of their own |
| #1226: the Worker answers more by itself, counters in one row, clean-up when a row ends, the name only encrypted | reviewed at 23a14c00 on 2026-12-22: no hole; its points are fixed in the same pull request. The question after the idle night is step 10 |
| a stranger's token address (F4) | decided by the owner on 2026-12-23: opens with the design as it is. ChatGPT Dots and Gemini: done after the opening, on 2026-12-23 on the test gateway; nobody got in (design 0019) |

- **If something is found later:** fix, review the fix, deploy again (step 7). For a safety problem, pause first.

## 12. Merge and release (Agent, Owner approves)

**The release is the opening.** The docs on the website come from the release tag, so
everything is merged before the tag. For v0.2.26: #1239, #1173 and #1237 (ChatGPT Dots and Gemini), then #1151 (the new
front page, with `DEPLOY_FLOOR` v0.2.26), then the gateway once more (step 7), then the hour below, then the tag.
**The gateway goes before the tag,** or a new Sheepdog offers an assistant that the gateway does not know. Also
before the tag: #1220 (the site at sheepdog.top) after #1151, once that address answers with a valid certificate.
#1239, #1173, #1240 (pictures in the docs) and #1218 (the relay at push.sheepdog.top) are merged.
The daemon, the Mac app and the iOS app share the number 0.2.26.

**The hour for ChatGPT and Gemini (Agent),** after the gateway is deployed and before the tag: connect both, with
real accounts, to a trial Sheepdog with made-up agents through `gateway.sheepdog.top`. Ask each "Ask Sheepdog how
my herdr agents are doing.", wait over an hour, ask again.

- **Pass:** both answer without a new sign-in.
- **If not:** no tag. The renewal is broken for that assistant.

What each part needs:

1. The app's words about the gateway (#1200) are in app 0.2.25. Check that people can get it.
2. **Docs, #1173:** Claude, ChatGPT, Grok, Gemini and Meta Muse.
   In `config.md`, the default of `assistants.gateway_url` is now "sheepdog's shared gateway".
   `config.md`, `gateway.md`, `data.md` and `privacy.md` say that `gateway_url = ""` turns it off. In
   `gateway.md`, taking the line out of the config now goes back to the shared gateway, not to off.
3. **Default address:** `DefaultGatewayURL = "https://gateway.sheepdog.top"` in `internal/config/push.go`,
   with a `changes/` file (`kind: new`, `weight: major`, `product: computer`, `docs: assistants`). In today's
   names: "Add Sheepdog to Claude.ai or Claude Duet, Grok or Grok Bot, or Meta Muse. It can check on your herdr
   agents and hand over the ideas you work out together; they start when you press Start."
   `offers` in `internal/gateway/link.go` has all five; ChatGPT and Gemini have a `changes/` file of their own.
4. Release `v*` as in [release.md](release.md). Owner approves the `release` environment.
   The docs on the website follow by themselves.

- **Check:** a new user with an empty config opens the setup page and sees **AI personal
  assistants** with Claude, ChatGPT, Grok, Gemini and Meta Muse. `sheepdog doctor` says that the gateway answers. The same row
  works in the web app. The iPhone app has no connect button; it shows and starts plans.
- **Check:** Google's page "Link your Google Account" and the label of a tool in Gemini show a name made from the
  gateway's host. On the test gateway it was "[Custom] Kccarlos An". Look what it is for `gateway.sheepdog.top`;
  there is nothing to set. In Gemini's list of connectors it is "Sheepdog".
- **People who update** get the row too. Nothing dials before they press Continue
  (`TestNothingDialsTheSharedGatewayBeforeContinue`); only `sheepdog doctor`, when they run it, asks whether
  the gateway answers. Whoever set their own gateway keeps it, and `gateway_url = ""` stays off.
- **Undo:** a release cannot be called back. Pause the gateway at once; then release again with
  `DefaultGatewayURL = ""`.

## 13. First person

Someone who has not seen it connects one of the five with the public docs alone. Real data from here on.

- **Watch:** where they stop or ask. The health check. `sheepdog doctor` on their computer.
- **Pass:** they connect, ask, hand over a plan and start it, without our help.
- **If they are stuck:** help, then fix the page or the docs the same day. Pause only for a
  safety problem.

## 14. First week (Agent, each day)

| Look at | Act when |
|---|---|
| mails and runs of the health check | red, or green with the warning "still down": emergency page |
| Durable Object requests, duration and rows | more than double the day before, without more people |
| **Billable Usage** | the alert at 10 dollars: find the reason the same day |
| the domain's **Security**, **Analytics**: blocked addresses | many calls to `/mcp` from one address are blocked, so another assistant's users may share it: switch rule 4 off and tell the owner. One of Claude's addresses is blocked: compare rule 3 of step 4 with Anthropic's list; until it is right, switch rule 4 off |
| issues and security mail | the same day |

After seven quiet days, write the numbers into design 0019, set its status, and end the daily look.
