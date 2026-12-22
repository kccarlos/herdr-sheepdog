# Gateway spike

Never merged. A test MCP gateway with made-up data for section 11 of `dev/design/0019-connect-assistants.md`. `node check.mjs <base url>` is the scripted OAuth client (`TEST_PASSWORD` in the environment). Off switch: `wrangler deploy --var PAUSED:1`.

## Measured with Claude on the web, 2026-12-21

One person, one computer address ("Studio Mac"), one browser on a Mac. Source: the gateway's step log, 23:37:11 to 23:38:00 Pacific, one day's code.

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

**Still open:** two computers connected in Claude at once; another account's callback; the filled-in box on the iPhone; Grok; a token renewal by Claude (after an hour).

## What 0019 must change

1. **Sections 2 and 4, cookie:** proved for Claude on the web in one Mac browser.
2. **Section 4, identity:** Claude uses CIMD and the callback above. Registration (DCR) is not needed for Claude; keep it only if Grok needs it.
3. **Section 4, counters:** discovery runs when the connector is added and again on Connect. Count a try only when the sign-in page opens, never on a 401 or a metadata request.
4. **Section 10, one address per computer:** works in the library, with a sign-in server per computer (issuer `/c/<id>`). Not yet shown with two computers in Claude.
5. **Section 10, protocol:** Claude asks for 2026-07-28 first. Answering `server/discover` may save calls; measure it with the Go SDK.
6. **Section 3, cost:** one question is at least 7 requests, not 5. For 1,000 people with 10 questions a day that is at least 2.1 million requests a month, not 1.5 million. Work the price out again.
