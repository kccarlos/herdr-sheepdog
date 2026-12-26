# Shut the shared gateway

When to do it: someone sees another person's data, starts something they should not, or costs
run away. **If in doubt, shut it.** Voice, phone, push and factory go on without it.

## In one minute (Owner)

1. <https://dash.cloudflare.com>, **Workers & Pages**, `sheepdog-gateway-shared`.
2. **Settings**, **Variables and Secrets**, `PAUSED`, edit.
3. Type a sentence for people, such as `We are looking into a problem. Your agents are not affected.`
4. **Deploy**.

**Check:** `https://gateway.sheepdog.top/v1/health` says `"ok":false`.

Every question, sign-in and new link is refused from then on. People read your sentence on our
pages; in Claude they see Claude's own error. Connections are kept, not deleted.
**Pausing does not cut links that are open already.** They may stay up, but no question reaches them.

**If that does not work:** the same Worker, **Settings**, **Domains & Routes**, remove the
domain. The gateway is then gone from the internet.

## Right after (Agent)

1. Put the same sentence in `PAUSED` under `[env.shared.vars]` in `gateway/wrangler.toml` and merge.
   **Otherwise the next deploy opens the gateway again:** a deploy replaces what was typed in the dashboard.
2. The health check mails once, then only warns while the gateway is shut.
3. Write down what was seen and when, in Pacific Time. Tell the people affected.

## Smaller steps

| Problem | Do |
|---|---|
| one computer | its id in `BLOCKED`, same page as `PAUSED`, **Deploy**; the same in `wrangler.toml` |
| one address sends too much | the domain, **Security**, **Security rules**, a custom rule: **IP Source Address** equals it, **Block**. **Never one in `160.79.104.0/21` or `153.61.208.0/20`:** all people who use Claude reach us from these, so it could shut Claude out for everybody. Block the computer instead |
| files of assistants: cost, or a file that should not have come | a sentence in `PAUSED_FILES`, same page as `PAUSED`, **Deploy**; the same in `wrangler.toml`. Plans go on, and people can add files in Sheepdog |
| a leaked deploy token | Cloudflare, **Account API tokens**, delete it. Then look at the Worker's **Deployments** for one we did not make |
| a bad deploy | the Worker, **Deployments**, the three dots at the last good one, **Rollback**. It brings back that version's `PAUSED` and `BLOCKED`, mostly empty: **set them again, then check `/v1/health`** |
| one person wants out | on their setup page: **Disconnect**. It works with the gateway down too |

## Open again

1. Find the cause and fix it. For a safety problem, someone who did not write the fix reviews it.
2. Empty `PAUSED` in `wrangler.toml`, merge, deploy ([step 7](gateway-opening.md#7-deploy-agent-starts-owner-approves)).
3. Check `/v1/health`.

Computers dial again by themselves within about 5 minutes. Nobody has to connect again.
