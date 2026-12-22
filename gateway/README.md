# sheepdog gateway

A Cloudflare Worker between an assistant on the web, such as Claude, and a
person's own computer ([0019](../dev/design/0019-connect-assistants.md)).
**Not deployed and not usable yet:** this is the storage, and the sign-in in
the browser where the person pressed **Connect**. Signing in from another
browser and the link to the computer come next; until then every call is
answered "not reachable".

One Durable Object per computer keeps, until it expires: the open request (the
computer's name, the assistant, hashes of the one-time link and the cookie), a
count of today's sign-in pages, and the OAuth library's records (tokens and
codes as hashes, the computer's name, Claude's public client document). The log
is the kind of route and the status code. The settings are in `wrangler.toml`;
until `PUBLIC_HOST` is set, everything is refused.

`npm ci`, then `npm test` and `npm run typecheck`: made-up data in the
Workers runtime, and nothing reaches Claude. CI does the same and never deploys.
