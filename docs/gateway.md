# Run your own gateway

**The gateway is the small program between your AI personal assistant and your
computer. Sheepdog uses the project's shared one, and you need nothing on this page
for that. You can also run it in your own Cloudflare account.**

A gateway reads what passes and stores no question, answer, plan or file. With your own, it
passes through your account at Cloudflare instead of ours.
[What it stores](privacy.md#ai-personal-assistants) is the same.

## What you need

- A Cloudflare account. The free plan was enough for our tests: one person, with
  Claude, Claude Duet, ChatGPT, Grok, Gemini and Meta Muse, on December 22 and 23, 2026.
  We have not tried more.
- `git`, and Node.js 22 or later.

## Set it up

1. Get the code and sign in to Cloudflare:
   ```sh
   git clone https://github.com/kccarlos/herdr-sheepdog
   cd herdr-sheepdog/gateway
   npm ci
   npx wrangler login
   ```
2. Deploy it once to learn its address:
   ```sh
   npx wrangler deploy --env=""
   ```
   It prints `https://sheepdog-gateway.<your-subdomain>.workers.dev`. The gateway
   refuses everything until the next step.
3. In `wrangler.toml`, near the top, set `PUBLIC_HOST` to that address without
   `https://`, then run the same deploy command again. Choose the address for good:
   with another one, everyone has to connect again.
4. Tell Sheepdog, in `~/.config/sheepdog/config.toml`, then run
   `sheepdog restart`:
   ```toml
   [assistants]
   gateway_url = "https://sheepdog-gateway.<your-subdomain>.workers.dev"
   ```
5. Check it: `sheepdog doctor` shows an `assistants` line that says the gateway
   answers. Then [connect your AI personal assistant](assistants.md#connect).

## Look after it

- **Update** it before you update Sheepdog: an older gateway cannot connect an AI
  personal assistant that is new in Sheepdog. In the same folder: `git pull`,
  `npm ci`, then the deploy command. If `git pull` stops because of
  `wrangler.toml`, run `git checkout wrangler.toml`, pull again and set your
  `PUBLIC_HOST` again before you deploy.
- **Error 403 with code 1010** comes from Cloudflare's Browser Integrity Check. It
  refuses programs that call with a default user agent, such as Python's, as Meta
  Muse first did. The gateway's log shows nothing. On workers.dev
  [you cannot turn the check off](https://developers.cloudflare.com/waf/tools/browser-integrity-check/),
  so the AI personal assistant must
  [send another user agent](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1010/).
  On a domain of your own in Cloudflare, you can turn it off for the gateway's host
  only, with a configuration rule. We have not tried that yet.
- **Stop files only:** write a sentence in `PAUSED_FILES` in `wrangler.toml` and deploy. AI personal
  assistants can then send plans but no files; you can still add files in Sheepdog.
- **Pause** it: write a sentence in `PAUSED` in `wrangler.toml` and deploy. Every
  request but the health check and the icon is refused, and people read your sentence. Empty it and deploy to go on.
- **Remove** it: first [disconnect](assistants.md#disconnect) each AI personal
  assistant. Then take the `gateway_url` line out of the config, which goes back to
  the shared gateway, or set `gateway_url = ""` to turn AI personal assistants off.
  Run `sheepdog restart`, then `npx wrangler delete --env=""` in the `gateway` folder.

**What we tried:** we run a test gateway from this code. For this page we ran
`npm ci` and the deploy without uploading (`--dry-run`). We did not run the sign-in
to Cloudflare again, and have not paused or deleted a running gateway.

How it works inside: [gateway/README.md](../gateway/README.md).
