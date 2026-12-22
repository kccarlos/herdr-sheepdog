// The scripted OAuth client: node check.mjs <base url>, with `wrangler` on the
// PATH. It prints results only, never a token, code, cookie or link.
import { makeLink, readLog } from "./open-request.mjs";
const base = process.argv[2], local = new URL(base).hostname === "127.0.0.1";
const A = "studio-7f3a", B = "laptop-2c9e", CALLBACK = "https://claude.ai/api/mcp/auth_callback";
const secrets = [];
let failed = 0;
const check = (name, ok, got = "") => { if (!ok) failed++; console.log((ok ? "PASS  " : "FAIL  ") + name + (got === "" ? "" : "  [" + got + "]")); };
const b64 = (b) => Buffer.from(b).toString("base64url");
const form = (o) => ({ method: "POST", body: new URLSearchParams(o), redirect: "manual" });
const cookies = (r) => r.headers.getSetCookie().map((c) => c.split(";")[0]).filter((c) => !c.endsWith("="));

const make = async (fields = { computer: A, assistant: "claude" }, options) => { const l = await makeLink(base, "start", fields, options); secrets.push(l.split("/").pop()); return l; };
const visitLink = (l) => fetch(l, { redirect: "manual" });
async function open(id, assistant = "claude") {
  const r = await visitLink(await make({ computer: id, assistant }));
  const jar = cookies(r); secrets.push(...jar.map((c) => c.split("=")[1]));
  return { r, jar };
}
async function register(id, redirect = CALLBACK) {
  const r = await fetch(`${base}/c/${id}/register`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ client_name: "check", redirect_uris: [redirect], token_endpoint_auth_method: "none" }) });
  return r.ok ? (await r.json()).client_id : null;
}
async function visit(id, client, jar, { redirect = CALLBACK, resource = `${base}/c/${id}/mcp` } = {}) {
  const verifier = b64(crypto.getRandomValues(new Uint8Array(32))), state = b64(crypto.getRandomValues(new Uint8Array(16)));
  secrets.push(verifier, state);
  const challenge = b64(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier)));
  const url = `${base}/c/${id}/authorize?` + new URLSearchParams({ response_type: "code", client_id: client, redirect_uri: redirect, state, code_challenge: challenge, code_challenge_method: "S256", resource });
  const r = await fetch(url, { headers: { Cookie: jar.join("; ") }, redirect: "manual" });
  return { r, url, verifier, state, html: await r.text() };
}
async function allow(v, jar) {
  const handle = v.html.match(/name="handle" value="([^"]+)"/)?.[1] ?? "none";
  secrets.push(handle);
  const all = [...jar, ...cookies(v.r)];
  return fetch(v.url, { ...form({ handle, decision: "allow" }), headers: { Cookie: all.join("; ") } });
}
const token = (id, o) => fetch(`${base}/c/${id}/oauth/token`, form(o));
async function signIn(id, client) {
  const { jar } = await open(id);
  client ??= await register(id);
  const v = await visit(id, client, jar), done = await allow(v, jar);
  const to = new URL(done.headers.get("Location") ?? "http://none/"), code = to.searchParams.get("code");
  if (code) secrets.push(code);
  return { client, v, jar, code, to, exchange: { grant_type: "authorization_code", client_id: client, code, redirect_uri: CALLBACK, code_verifier: v.verifier, resource: `${base}/c/${id}/mcp` } };
}
const call = (id, bearer, method = "tools/call", params = { name: "status", arguments: {} }) => fetch(`${base}/c/${id}/mcp`, { method: "POST", headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", ...(bearer && { Authorization: "Bearer " + bearer }) }, body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }) });

// Discovery
for (const id of [A, B]) {
  const r = await call(id), www = r.headers.get("WWW-Authenticate") ?? "";
  const meta = await (await fetch(www.match(/resource_metadata="([^"]+)"/)?.[1])).json();
  check(`${id}: 401 names its own resource`, r.status === 401 && meta.resource === `${base}/c/${id}/mcp`, meta.resource);
  const as = await (await fetch(`${base}/.well-known/oauth-authorization-server/c/${id}`)).json();
  check(`${id}: sign-in server is its own; CIMD, "none" and S256 are offered`, as.issuer === meta.authorization_servers[0] && as.issuer === `${base}/c/${id}` && as.client_id_metadata_document_supported === true && as.token_endpoint_auth_methods_supported.includes("none") && as.code_challenge_methods_supported.includes("S256"));
}
// Who may start
check("wrong test password refused", (await fetch(base + "/connect", form({ password: "x", computer: A, assistant: "claude" }))).status === 403);
if (local && process.env.TEST_PASSWORD) check("the password page still works (throwaway local password)", (await fetch(base + "/connect", form({ password: process.env.TEST_PASSWORD, computer: A, assistant: "claude" }))).status === 303);
const o = await open(A), loc = new URL(o.r.headers.get("Location"));
check("Continue goes to Claude's filled-in box", loc.origin + loc.pathname === "https://claude.ai/customize/connectors" && loc.searchParams.get("connectorUrl") === `${base}/c/${A}/mcp`);
const client = await register(A);
let v = await visit(A, client, []);
check("no cookie: refused", v.r.status === 403 && !v.html.includes("Allow</button>"), v.r.status);
v = await visit(A, client, o.jar);
check("same browser: Allow page names computer and claude.ai, cannot be framed", v.r.status === 200 && v.html.includes("Studio Mac") && v.html.includes("claude.ai") && v.r.headers.get("X-Frame-Options") === "DENY", v.r.status);
const other = await register(A, "https://example.com/cb");
check("another callback: refused", (await visit(A, other, o.jar, { redirect: "https://example.com/cb" })).r.status === 403);
check("A's sign-in page asked for B's address: refused", (await visit(A, client, o.jar, { resource: `${base}/c/${B}/mcp` })).r.status === 403);
// The one-time start link
check("start link: the password route is gone", (await fetch(base + "/new", form({ computer: A }))).status === 404);
const link = await make(), first = await visitLink(link), jar = cookies(first);
secrets.push(...jar.map((c) => c.split("=")[1]));
check("start link: goes to Claude's box with a cookie", first.status === 303 && first.headers.get("Location").startsWith("https://claude.ai/customize/connectors?") && jar.length === 1, first.status);
check("start link: its cookie opens the Allow page", (await visit(A, client, jar)).r.status === 200);
const second = await visitLink(link);
check("start link used twice: refused, no cookie", second.status === 403 && !cookies(second).length, second.status);
check("the refused second use leaves the first request alone", (await visit(A, client, jar)).r.status === 200);
const old = await visitLink(await make(undefined, { minutes: 0 }));
check("start link expired: refused, no cookie", old.status === 403 && !cookies(old).length, old.status);
const id = Buffer.from(crypto.getRandomValues(new Uint8Array(32))).toString("hex"), unknown = await visitLink(base + "/start/" + id);
check("start link unknown: not ready, no cookie", unknown.status === 404 && (await unknown.text()).includes("Try again in a minute") && !cookies(unknown).length, unknown.status);
// Live, KV may remember for a minute that the id was missing, so only here:
if (local) check("start link opened too early is not used up", (await visitLink(await make(undefined, { id }))).status === 303);
const race = await make(), both = await Promise.all([visitLink(race), visitLink(race)]);
secrets.push(...both.flatMap(cookies).map((c) => c.split("=")[1]));
check("start link opened twice at once: one wins", both.filter((r) => r.status === 303).length === 1);
// Question 1
const a = await signIn(A), b = await signIn(B);
check("Allow sends a code to Claude's callback, naming A's issuer", !!a.code && a.to.origin + a.to.pathname === CALLBACK && a.to.searchParams.get("iss") === `${base}/c/${A}` && a.to.searchParams.get("state") === a.v.state);
check("the cookie works once", (await visit(A, a.client, a.jar)).r.status === 403);
const wrong = await token(B, { ...a.exchange, resource: `${base}/c/${B}/mcp` });
check("A's code at B: refused", wrong.status >= 400, wrong.status + " " + (await wrong.json()).error);
const ta = await (await token(A, a.exchange)).json(), tb = await (await token(B, b.exchange)).json();
secrets.push(ta.access_token, ta.refresh_token, tb.access_token, tb.refresh_token);
const status = async (id, t) => { const r = await call(id, t); return [r.status, r.ok ? JSON.parse((await r.json()).result.content[0].text).computer : ""]; };
let s = await status(A, ta.access_token); check("A's token at A works", s[0] === 200 && s[1].startsWith("Studio Mac"), s.join(" "));
s = await status(B, tb.access_token); check("B's token at B works", s[0] === 200 && s[1].startsWith("Travel Laptop"), s.join(" "));
s = await status(B, ta.access_token); check("A's token at B FAILS", s[0] === 401, s[0]);
s = await status(A, tb.access_token); check("B's token at A FAILS", s[0] === 401, s[0]);
for (const resource of [A, B]) {
  const r = await token(B, { grant_type: "refresh_token", client_id: a.client, refresh_token: ta.refresh_token, resource: `${base}/c/${resource}/mcp` });
  check(`A's renewal token at B, asking for ${resource}: refused`, r.status >= 400, r.status + " " + (await r.json()).error);
}
const again = await (await token(A, { grant_type: "refresh_token", client_id: a.client, refresh_token: ta.refresh_token })).json();
secrets.push(again.access_token, again.refresh_token);
s = await status(A, again.access_token); check("A's renewal at A works", s[0] === 200, s[0]);
s = await status(B, again.access_token); check("the renewed A token at B FAILS", s[0] === 401, s[0]);
// Claude's own client document
if (process.env.CLAUDE_CLIENT) {
  const c = await signIn(A, process.env.CLAUDE_CLIENT), r = c.code ? await token(A, c.exchange) : null, t = r && (await r.json());
  if (t?.access_token) { secrets.push(t.access_token, t.refresh_token); s = await status(A, t.access_token); } else s = [c.v.r.status];
  check("Claude's published client document is accepted, no registration", s[0] === 200, s[0]);
}
// The log
const lines = await readLog(base);
check("the log has the steps", lines.includes("Allow page shown") && lines.includes("person pressed Allow"));
const real = secrets.filter(Boolean); // a refused token is already a failure above
check(`the log holds none of ${real.length} secret values`, real.length > 30 && real.every((x) => !lines.includes(x)));
console.log(failed ? failed + " FAILED" : "all passed");
process.exit(failed ? 1 : 0);
