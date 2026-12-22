# Gateway spike

Never merged. A test MCP gateway with made-up data for section 11 of `dev/design/0019-connect-assistants.md`. `node check.mjs <base url>` is the scripted OAuth client, and `open-request.mjs` makes a one-time start link or prints the step log. Both use your Wrangler login (`wrangler` on the PATH), never the test password. Off switch: `wrangler deploy --var PAUSED:1`.

## Measured with Claude on the web, 2026-12-21

One person, one computer address ("Studio Mac"), one browser on a Mac. Source: the gateway's step log, 22:37:11 to 22:38:00 Pacific.

| Question | Fact |
|---|---|
| Does the cookie survive the trip through claude.ai? | **Yes.** The Allow page is shown only when the cookie's hash matches the open request, and Allow checks it again. The browser arrived with `Sec-Fetch-Site: cross-site`; `SameSite=Lax` let the cookie through. There is no other way in |
| Callback | `https://claude.ai/api/mcp/auth_callback`, as documented |
| How Claude identifies itself | CIMD: `https://claude.ai/oauth/mcp-oauth-client-metadata`. It never called `/register` |
| Protocol | first `server/discover` with 2026-07-28; we answer "method not found" (HTTP 200), and Claude falls back to `initialize` and uses 2025-11-25 |
| User agent (we log only the first word) | `python-httpx` for discovery and the token, `Claude-User` for MCP calls |
| Sign-in | one Allow, one code exchange, no second sign-in, no refresh yet. Allow to token: 1.2 s |
| Discovery | runs twice: when the connector is added, and again on Connect (each time a 401, then the two metadata documents) |
| Calls after connecting | 8 MCP requests: discover, initialize, initialized and tools/list, all done twice |
| Calls for one question | 7 MCP requests logged, one of them `tools/call`, in 1.6 s |
| Errors | none, apart from the expected 401s before sign-in |
| Secrets in the log | none found: it has a fixed set of fields, no value looks like a token, code or cookie, and `check.mjs` found none of its own 35 secret values |

**Not explained:** in the question's calls, one `notifications/initialized` has no `initialize` before it in the log. Either Claude did not send one or the log missed it, so read 7 as "at least 7".

**Proved by the scripted client, not by Claude:** a token, code or renewal token for one computer fails at the other, with a sign-in server per computer (issuer `/c/<id>`) built for each request.

**Still open:** two computers connected in Claude at once; what Claude shows when another account's callback arrives; the filled-in box on the iPhone; Grok; a token renewal by Claude (after an hour).

## A stranger's sign-in, allowed by the owner, 2026-12-21

A second, free Claude account (the stranger, in Safari) pressed Connect for "Travel Laptop". The owner had an open request for it in the main browser, signed in to their own Claude account.

| Pacific | What happened |
|---|---|
| 22:51:41 | Safari: our page refused, no cookie |
| 22:51:51 | the stranger's address, opened in the main browser: the Allow page appeared. **Our cookie does not stop this attack,** as 0019 says |
| 22:52:08 | the owner pressed Allow; the code went to claude.ai |
| until 22:55:40 | no token request (the owner's own sign-in took 1.2 s), and no call |
| afterwards | the owner saw "Not connected" in both accounts |

**Result: nobody was connected.** This is what we want from Claude.

**Limits:** one run, Claude on the web only, a free account as the stranger. The log cannot show why Claude did not come back, and nobody recorded what Claude showed right after Allow. The same stranger was not then connected the normal way as a control, so another cause is possible.

## What Claude's add box shows, seen by the owner on 2026-12-21

- The page is `claude.ai/plugins`; the documented install link leads there.
- A red line: "An external link filled in this form. Check the name and URL, and only add it if you trust the developer."
- A yellow line says that Anthropic has not verified the connector.
- The button is **Confirm and add**.

## A renewal right after the sign-in can fail, 2026-12-22

On the live Worker, 3 of 26 renewals sent within about two seconds of the code exchange got `400 invalid_grant`. In the one case where we tried the same renewal token again, about 6 seconds later, it worked. It never failed locally. The likely cause is KV, which the library uses for grants and which may show an old value for up to a minute; this is not proved. `check.mjs` renews at once, so it can go red on the live Worker for this reason. We left the test as it is. Claude renews close to the one-hour expiry, so it should not meet this, but a renewal by Claude has not been seen yet.

## What 0019 must change

1. **Sections 2 and 4, cookie:** proved for Claude on the web in one Mac browser.
2. **Section 4, identity:** Claude uses CIMD and the callback above. Registration (DCR) is not needed for Claude; keep it only if Grok needs it.
3. **Section 4, counters:** discovery runs when the connector is added and again on Connect. Count a try only when the sign-in page opens, never on a 401 or a metadata request.
4. **Section 10, one address per computer:** works in the library, with a sign-in server per computer (issuer `/c/<id>`). Not yet shown with two computers in Claude.
5. **Section 10, protocol:** Claude asks for 2026-07-28 first. Answering `server/discover` may save calls; measure it with the Go SDK.
6. **Section 3, cost:** one question is at least 7 requests, not 5. For 1,000 people with 10 questions a day that is at least 2.1 million requests a month, not 1.5 million. Work the price out again.
7. **Section 4, attack table:** for the stranger's sign-in link, replace "not proved" with "one test on Claude web: nobody was connected", with the limits above. Keep the announcement of each new connection and **Disconnect**, because this protection is Claude's, not ours. Test it again for each other assistant.
8. **Section 2, step 3:** the button is **Confirm and add**. Say beforehand that Claude shows a red and a yellow warning and that this is expected, and show the exact name and address to compare. Count the presses again.
9. **Section 4, expiry and Disconnect:** the library's store is KV, so a change can take up to a minute to be seen. Removing the row in the daemon first is therefore the real cut; revoking the tokens is the slower second step.
