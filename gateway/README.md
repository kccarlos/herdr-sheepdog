# sheepdog gateway

A Cloudflare Worker between an AI personal assistant on the web, such as Claude,
and a person's own computer ([0019](../dev/design/0019-connect-assistants.md)).
The project runs a shared one at `gateway.sheepdog.top`. Sheepdog uses it by
itself from release 0.2.26 on ([how it opens](../dev/guides/gateway-opening.md)).

One Durable Object per computer keeps, until it expires: the open request (the
computer's name, the assistant, hashes of the one-time link and the cookie; once
it ended, only why), the OAuth library's records (tokens and codes as hashes, the
computer's name encrypted with a key that only a token opens, the assistant's
public client document), for each unused file link its hash and the file's size, and counts for the limits. A connection made before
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
| `{type:"reply", id, links}` | `{id, do:"files", sizes}`: a one-time link for each size, at most 10; `error` is `refused`, `too many` or `paused`, and `unknown` from a gateway before this |
| `{type:"file", id, link, nonce}`: a sender is at the link with this SHA-256 | `{type:"answer", id, status, body}`: refused within 10 seconds, or taken (below) and then answered within 2 minutes |
| `{type:"request", ended}` and `{type:"connections", connections}`, unasked | |

Close codes: 4401 wrong proof, 4410 no proof in time (dial again), 4408 silent,
4409 replaced by a newer link, 4429 more than 60 frames a minute besides answers, 1007 not JSON or over 128 KB.
Limits for each connection: 30 calls and 120 requests a minute, 10 plans and
60 token requests an hour. An assistant needs about one of those; after 60 it gets 429 with
`Retry-After`, and the log says `temporarily_unavailable`. It stays connected, and connecting
again works at once. For each computer: 10 `open` in 15 minutes; `error` is then `too many`.

## Files

An assistant that can run commands may send the files that its waiting plan lists with size and SHA-256.

1. The plan arrives. The daemon asks for links (`files`) and puts them in the plan's answer:
   `https://<host>/u/<id>/<64 hex digits>`. The gateway stores the SHA-256 of the digits, the size and the end, 15 minutes later; the row of an unused
   link goes with the next clean-up, up to about a day after. The plan, the files' names and the answer with the links
   pass through it and are not stored, so it does not look up which plan a link is for. The daemon does, in memory: a restart
   ends all links. A computer with no assistant connected gets no links (`refused`).
2. The assistant runs `curl -T <file> <link>`. A length that is missing gets 411, over 20 MB 413, both unread;
   another one than the link's gets 400. The link is used up as soon as the computer is told, whatever
   comes of it. It stays good when the computer is away (503) or another file is on its way (429).
3. The daemon looks whether the plan still waits, its connection still stands and the entry is still
   empty. If not it refuses, and nothing of the file was read. So Start, Decline and Disconnect end a
   plan's links at once, though the gateway does not follow that. A refusal does not count for the day.
4. It gets `/v1/file/<id>/<nonce>` with `Sheepdog-Key` and `Sheepdog-Signature`, a signature over
   `sheepdog-file-1`, host, id and nonce, joined by newlines. A nonce works once, and only while its
   sender waits. The gateway pipes the one request into the other: a slow reader makes the sender wait, and
   nothing is stored or collected.
5. The daemon counts and hashes what arrives, looks at the plan and the connection again, and moves the file into place, as `<n>-file-<entry>.<ext>`: no word of an assistant stands in what Sheepdog tells the agent.

| Limit | Here | In the daemon |
|---|---|---|
| one file | 20 MB, exactly the size of its link | 20 MB, size and SHA-256 of the list |
| one plan | | 50 MB, 20 files |
| one computer | 200 MB in 24 hours, counted when the computer comes for a file, one file at a time, 60 `files` an hour, 20 tries a minute from one address | 200 MB in 24 hours, one at a time |
| time | 10 seconds until the daemon comes, 2 minutes in all | 2 minutes |

A stolen link can only be used up, or bring exactly the file that the plan lists. The object is awake,
and Cloudflare counts its duration, while a file is on its way: that is why the 2 minutes are a hard end.
`PAUSED_FILES` in `wrangler.toml` stops files and nothing else. The log says `file` or `take` and the status.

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
