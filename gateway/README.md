# sheepdog gateway

A Cloudflare Worker between an AI personal assistant on the web, such as Claude,
and a person's own computer ([0019](../dev/design/0019-connect-assistants.md)).
The project runs a shared one at `gateway.sheepdog.top`. Sheepdog uses it by
itself from release 0.2.26 on ([how it opens](../dev/guides/gateway-opening.md)).

One Durable Object per computer keeps, until it expires: the open request (the
computer's name, the assistant, hashes of the one-time link and the cookie; once
it ended, only why), the OAuth library's records (tokens and codes as hashes, the
computer's name encrypted with a key that only a token opens, the assistant's
public client document) and counts for the limits. A connection made before
#1226 keeps the name unencrypted too, until it is made again. Of what a daemon says, only
the computer's name is kept. Questions and answers pass through memory only. The
log is the kind of route, the status code and, for a failed sign-in, one word
from a fixed list. The settings are in `wrangler.toml`; until `PUBLIC_HOST` is
set, everything is refused.

The Worker answers alone what needs neither the computer nor a valid token: a call
without a token of the right form, the two OAuth documents, notices, GET and DELETE.
That wakes no Durable Object. Nor does the dog icon at `/icon.png` and `/favicon.ico`, which anyone
may read, also while the gateway is paused. Every request with an id goes to the object, which
checks the token first, so that an ended one gets 401 and the assistant renews. An idle computer's object wakes only when a row
ends: once within a day, then when the connection does.

The gateway answers `initialize`, `tools/list` and `ping` itself, and sends on
only calls of the tools in `src/tools.json`: a new tool needs a deploy here too.
That list must say the same as the daemon's own list (`internal/mcp`):
`TestToolsArePinned` there compares the two. A new field of a tool goes out in the daemon's
release first and is deployed here after it: a daemon refuses a call with a field it does not know,
so with the gateway first, plans that use the field would be refused whole. From protocol
2025-11-25 on, `initialize` also names `https://<PUBLIC_HOST>/icon.png` as Sheepdog's icon; an
older version's answer has none.

`BLOCKED` stops computers, by id. An id of a connection, which it took before
2026-12-22, does nothing now. The computer's address stops, but not the person. A new key
makes a new computer, and only the limit by IP address slows that down. A link
that is already open stays open and gets no calls.

## Deploying

Your own gateway, step by step: [docs/gateway.md](../docs/gateway.md). A plain
`wrangler deploy` puts it on workers.dev: your own gateway, or our test Worker.
Set `PUBLIC_HOST` in `wrangler.toml` first. The shared gateway is
`wrangler deploy --env shared`: its own domain and no workers.dev address,
deployed only as [gateway-opening.md](../dev/guides/gateway-opening.md) says. `/v1/health` is
then watched by `gateway-health.yml` ([ci.md](../dev/guides/ci.md)).

## The link

The daemon opens `wss://<host>/v1/link/<id>` and keeps it open. `<id>` is the
first 32 hex digits of the SHA-256 of its public key (P-256, the 65 raw bytes).
Every frame is JSON text; `key` and `sig` are base64url, and `sig` is the raw
64 bytes, not ASN.1.

| Gateway | Daemon |
|---|---|
| `{type:"challenge", nonce}` | `{type:"hello", key, sig}` within 3 seconds, one try for each link. `sig` signs `sheepdog-link-1`, host, id and nonce, joined by newlines |
| `{type:"welcome", connections, request}`; `request` is `{ended}` or null | `ping` every 30 seconds, as plain text; the answer is `pong`. After 75 seconds without one the computer counts as away, and so it does after a call without an answer, `ping` or frame in 10 seconds, until the next one |
| `{type:"call", id, connection, headers, body}` | `{type:"answer", id, status, body}` within 10 seconds, body up to 32 KB; a status outside 400 to 499 becomes 200 |
| `{type:"reply", id, …}`: `link`, `done`, `connections` or `error` | `{id, do:"open", assistant, computer}`, `{id, do:"disconnect", connection}`, `{id, do:"connections"}` |
| `{type:"request", ended}` and `{type:"connections", connections}`, unasked | |

Close codes: 4401 wrong proof, 4410 no proof in time (dial again), 4408 silent,
4409 replaced by a newer link, 4429 more than 60 frames a minute besides answers, 1007 not JSON or over 128 KB.
Limits for each connection: 30 calls and 120 requests a minute, 10 plans and
60 token requests an hour. An assistant needs about one of those; after 60 it gets 429 with
`Retry-After`, and the log says `temporarily_unavailable`. It stays connected, and connecting
again works at once. For each computer: 10 `open` in 15 minutes; `error` is then `too many`.

`npm ci`, then `npm test` and `npm run typecheck`: made-up data in the
Workers runtime, and nothing reaches Claude. CI does the same and never deploys.

## When an assistant changes how it signs in

`ASSISTANTS` in `src/computer.ts` lists the exact client documents and callbacks
we take, read on 2026-12-22. If a vendor uses another one, or drops ours from
its document, new sign-ins are refused, the page says why, and the log says
`client` (`unreadable` if the document moved or is broken). Read the new
document, then change the list and its copy in the tests. Gemini has a pattern
instead of a list: Google makes a client for each person's connector, with the same id in
its document's address and in its callback. ChatGPT and Gemini sign their token
requests; the library reads their public keys from the address in the document.
A new assistant needs the gateway first, then Sheepdog: an older gateway cannot
open a sign-in for one it does not know. Muse's connectors made
in a chat have no document we could read: there we answer for one fixed client,
`sheepdog`, with the callback Muse showed once (`MUSE_BACK`). Meta does not publish
it, so nothing tells us if it is given up. A mistyped Client ID is logged as `id`. Connections made
before renew as long as the document can be read. While the vendor's site is
down or answers 404, the library's copy serves for up to a day; if the document
redirects or is broken, renewals fail at once (`invalid_client` in the log) until it is back or the
person connects again.
