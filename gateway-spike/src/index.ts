// SPIKE, never merged. A test MCP gateway with fake data: one address per
// computer, a same-browser cookie, an Allow page, and a log without secrets.
import { DurableObject } from "cloudflare:workers";
import {
  AuthorizationError, CimdFetchError, OAuthAuthorizationServer, OAuthResourceServer,
} from "@cloudflare/workers-oauth-provider";

interface Env { OAUTH_KV: KVNamespace; GATE: DurableObjectNamespace<Gate>; TEST_PASSWORD?: string; PAUSED?: string }
type Open = { assistant: string; cookieHash: string; expires: number };
type Fields = Record<string, string | number | boolean | undefined>;

const COMPUTERS: Record<string, string> = { "studio-7f3a": "Studio Mac (fake)", "laptop-2c9e": "Travel Laptop (fake)" };
const CLAUDE_CALLBACK = "https://claude.ai/api/mcp/auth_callback";
const MINUTES_OPEN = 15;

/** The open requests and the last 400 log lines. One object for the whole spike. */
export class Gate extends DurableObject<Env> {
  async open(computer: string, assistant: string, cookieHash: string) {
    await this.ctx.storage.put<Open>("open:" + computer, { assistant, cookieHash, expires: Date.now() + MINUTES_OPEN * 60_000 });
  }
  async current(computer: string): Promise<Open | null> {
    const o = await this.ctx.storage.get<Open>("open:" + computer);
    return o && o.expires > Date.now() ? o : null;
  }
  /** Uses the request up: true once, for the browser that opened it. */
  async take(computer: string, cookieHash: string): Promise<boolean> {
    const o = await this.current(computer);
    if (!o || o.cookieHash !== cookieHash) return false;
    await this.ctx.storage.delete("open:" + computer);
    return true;
  }
  async addStart(idHash: string, start: { computer: string; assistant: string; expires: number }) { await this.ctx.storage.put("start:" + idHash, start); }
  /** Uses a start link up: an answer once, then null. */
  async takeStart(idHash: string) {
    const s = await this.ctx.storage.get<{ computer: string; assistant: string; expires: number }>("start:" + idHash);
    await this.ctx.storage.delete("start:" + idHash);
    return s && s.expires > Date.now() ? s : null;
  }
  async note(line: string) {
    const lines = (await this.ctx.storage.get<string[]>("log")) ?? [];
    await this.ctx.storage.put("log", [...lines, line].slice(-400));
  }
  async lines(): Promise<string[]> { return (await this.ctx.storage.get<string[]>("log")) ?? []; }
}

const gate = (env: Env) => env.GATE.get(env.GATE.idFromName("spike"));

/** One line per step. Callers pass only fixed words, hosts, paths and statuses: never a token, code, cookie, state or password. */
async function log(env: Env, req: Request, step: string, fields: Fields = {}) {
  const ua = req.headers.get("User-Agent") ?? "";
  const from = /iPhone/.test(ua) ? "iPhone" : /iPad/.test(ua) ? "iPad" : /Macintosh/.test(ua) ? "Mac browser" : ua.split(/[\s/]/)[0].slice(0, 30);
  const line = JSON.stringify({ at: new Date().toISOString(), step, ...fields, from });
  console.log(line);
  await gate(env).note(line);
}

const sha = async (s: string) => {
  const d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s));
  return [...new Uint8Array(d)].map((b) => b.toString(16).padStart(2, "0")).join("");
};
const passwordOK = async (env: Env, given: unknown) =>
  !!env.TEST_PASSWORD && typeof given === "string" && (await sha(given)) === (await sha(env.TEST_PASSWORD));

const cookieName = (computer: string) => "__Host-spike-" + computer;
const cookieHash = async (req: Request, computer: string) => {
  const m = (req.headers.get("Cookie") ?? "").split(/;\s*/).find((c) => c.startsWith(cookieName(computer) + "="));
  return m ? sha(m.slice(cookieName(computer).length + 1)) : "";
};

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => "&#" + c.charCodeAt(0) + ";");
function page(status: number, body: string, headers = new Headers()): Response {
  headers.set("Content-Type", "text/html; charset=utf-8");
  headers.set("Cache-Control", "no-store");
  headers.set("Referrer-Policy", "no-referrer");
  headers.set("X-Frame-Options", "DENY");
  // No form-action: Chrome would apply it to the redirect back to the assistant too.
  headers.set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'");
  return new Response(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Sheepdog gateway test</title>
<style>:root{color-scheme:light dark}body{font:18px system-ui;max-width:34em;margin:2em auto;padding:0 1em}button,select,input{font:inherit;margin:.3em 0}code{overflow-wrap:anywhere}</style>
<p><small>Sheepdog gateway TEST: made-up data only</small></p>${body}`, { status, headers });
}

/** Built for each request, for the one computer in its address: the question this spike asks of the library. */
function forComputer(origin: string, id: string, env: Env, req: Request) {
  const issuer = `${origin}/c/${id}`;
  const resource = `${issuer}/mcp`;
  const auth = new OAuthAuthorizationServer<Env>({
    issuer, resources: [resource], clientRegistrationEndpoint: issuer + "/register",
    clientIdMetadataDocumentEnabled: true, refreshTokenIdleTTL: 90 * 86_400,
  });
  const mcp = new OAuthResourceServer<Env, { connection: string }>({
    resourceMetadata: { resource, authorization_servers: [issuer], resource_name: COMPUTERS[id] },
    validateToken: (e) => (r, token) => auth.validateToken(r, token, e),
    handler: { fetch: (r, e, ctx) => answer(r, e, id, ctx.props.connection) },
  });
  return { auth, mcp, issuer };
}

async function answer(req: Request, env: Env, id: string, connection: string): Promise<Response> {
  if (req.method !== "POST") return new Response(null, { status: 405, headers: { Allow: "POST" } });
  const m = (await req.json().catch(() => null)) as { id?: unknown; method?: string; params?: { protocolVersion?: string; name?: string } } | null;
  const method = String(m?.method ?? "").replace(/[^\w/]/g, "").slice(0, 40);
  await log(env, req, "mcp call", { computer: id, connection, method, version: (req.headers.get("MCP-Protocol-Version") ?? "").slice(0, 12) });
  if (!m || m.id === undefined) return new Response(null, { status: 202 });
  const reply = (result: unknown) => Response.json({ jsonrpc: "2.0", id: m.id, result });
  const asked = m.params?.protocolVersion ?? "";
  if (method === "initialize") return reply({
    protocolVersion: ["2025-03-26", "2025-06-18", "2025-11-25"].includes(asked) ? asked : "2025-11-25",
    capabilities: { tools: {} }, serverInfo: { name: "sheepdog-gateway-spike", version: "0.0.1" },
  });
  if (method === "ping") return reply({});
  if (method === "tools/list") return reply({ tools: [{
    name: "status", title: "What are my agents doing?", description: "The state of the coding agents on this computer (test data).",
    inputSchema: { type: "object", properties: {}, additionalProperties: false }, annotations: { readOnlyHint: true },
  }] });
  if (method === "tools/call" && m.params?.name === "status") return reply({ content: [{ type: "text", text: JSON.stringify({
    computer: COMPUTERS[id], connection, note: "made-up test data",
    agents: [{ name: "notes-app, Claude Code, 1", state: "working", since: "10:42" }, { name: "website, Claude Code, 1", state: "waiting for you", since: "10:55" }],
  }) }] });
  return Response.json({ jsonrpc: "2.0", id: m.id, error: { code: -32601, message: "Method not found" } });
}

/** Sheepdog's "Connect an assistant" button, played by a form with a test password. */
async function connect(req: Request, env: Env, origin: string): Promise<Response> {
  if (req.method !== "POST") return page(200, `<h1>Connect an assistant</h1><form method="post">
<p><label>Test password<br><input type="password" name="password" autocomplete="off" required></label>
<p><label>Computer<br><select name="computer">${Object.entries(COMPUTERS).map(([k, v]) => `<option value="${k}">${v}</option>`).join("")}</select></label>
<p><label>Assistant<br><select name="assistant"><option value="claude">Claude</option><option value="claude-link">Claude, show the link first</option><option value="grok">Grok</option></select></label>
<p><button>Continue</button></form>`);
  const form = await req.formData();
  const id = String(form.get("computer")), assistant = String(form.get("assistant"));
  if (!(await passwordOK(env, form.get("password")))) { await log(env, req, "connect refused: password"); return page(403, "<h1>Wrong test password</h1>"); }
  if (!Object.hasOwn(COMPUTERS, id) || !["claude", "claude-link", "grok"].includes(assistant)) return page(400, "<h1>Unknown choice</h1>");
  if (new URL(req.url).pathname === "/new") { // open-request.mjs: a one-time link instead of a typed password
    const start = [...crypto.getRandomValues(new Uint8Array(32))].map((b) => b.toString(16).padStart(2, "0")).join("");
    const minutes = Math.min(MINUTES_OPEN, Math.max(0, Number(form.get("minutes") ?? MINUTES_OPEN) || 0));
    await gate(env).addStart(await sha(start), { computer: id, assistant, expires: Date.now() + minutes * 60_000 });
    await log(env, req, "start link made", { computer: id, assistant });
    return new Response(`${origin}/start/${start}\n`, { headers: { "Cache-Control": "no-store" } });
  }
  return begin(req, env, origin, id, assistant);
}

async function start(req: Request, env: Env, origin: string, link: string): Promise<Response> {
  const s = await gate(env).takeStart(await sha(link));
  if (s) return begin(req, env, origin, s.computer, s.assistant);
  await log(env, req, "start link refused: used, expired or unknown");
  return page(403, "<h1>This link does not work any more</h1><p>It works once, for 15 minutes. Make a new one.</p>");
}

/** Opens the request, sets the cookie and goes on to the assistant. */
async function begin(req: Request, env: Env, origin: string, id: string, assistant: string): Promise<Response> {
  const nonce = crypto.randomUUID() + crypto.randomUUID();
  await gate(env).open(id, assistant, await sha(nonce));
  await log(env, req, "request opened, cookie set", { computer: id, assistant });
  const headers = new Headers({ "Set-Cookie": `${cookieName(id)}=${nonce}; Path=/; Secure; HttpOnly; SameSite=Lax; Max-Age=${MINUTES_OPEN * 60}` });
  const address = `${origin}/c/${id}/mcp`;
  const link = "https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=" + encodeURIComponent("Sheepdog test · " + COMPUTERS[id].replace(" (fake)", "")) + "&connectorUrl=" + encodeURIComponent(address);
  if (assistant === "claude") { headers.set("Location", link); return new Response(null, { status: 303, headers }); }
  const [url, name] = assistant === "grok" ? ["https://grok.com/connectors", "Grok"] : [link, "Claude"];
  return page(200, `<h1>Next: ${name}</h1><p>Address: <code>${esc(address)}</code></p><p><a href="${esc(url)}">Open ${name}</a></p><p>This request is open for ${MINUTES_OPEN} minutes.</p>`, headers);
}

async function authorize(req: Request, env: Env, id: string, auth: OAuthAuthorizationServer<Env>): Promise<Response> {
  const oauth = auth.getOAuthApi(env);
  const mine = await cookieHash(req, id);
  const open = await gate(env).current(id);
  const refuse = async (why: string, text: string, extra: Fields = {}) => {
    await log(env, req, "sign-in refused: " + why, { computer: id, ...extra });
    return page(403, `<h1>Not connected</h1><p>${text}</p>`);
  };
  try {
    if (req.method === "POST") {
      const form = await req.formData();
      const handle = String(form.get("handle"));
      if (form.get("decision") !== "allow") {
        const denied = await oauth.denyConsent(req, handle);
        await log(env, req, "person pressed Not this one", { computer: id });
        return new Response(null, { status: 302, headers: denied.headers });
      }
      const ok = await oauth.approveConsent(req, handle, {});
      if (!(await gate(env).take(id, mine))) return refuse("request used, replaced or expired", "Open the test page and start again.");
      const connection = crypto.randomUUID().slice(0, 8);
      const { redirectTo } = await oauth.completeAuthorization({ request: ok.request, userId: id, metadata: { connection }, scope: [], props: { connection } });
      await log(env, req, "person pressed Allow", { computer: id, connection, to: new URL(redirectTo).host });
      ok.headers.set("Location", redirectTo);
      return new Response(null, { status: 302, headers: ok.headers });
    }
    const request = await oauth.parseAuthRequest(req);
    const back = new URL(request.redirectUri);
    const seen: Fields = {
      callback: back.origin + back.pathname, client: /^https:/.test(request.clientId) ? request.clientId.split("?")[0] : "registered by itself (DCR)",
      cookie: mine ? "present" : "missing", came: req.headers.get("Sec-Fetch-Site") ?? "",
    };
    if (!open) return refuse("no open request", "Open the test page, press Continue, then press Connect again.", seen);
    if (open.assistant !== "grok" && request.redirectUri !== CLAUDE_CALLBACK) return refuse("other callback", "This sign-in does not go back to Claude.", seen);
    if (mine !== open.cookieHash) return refuse("not the browser that started", "This sign-in was not started in this browser. Start it on the test page here, or, for the two-account test, copy this page's address into the other browser.", seen);
    const details = await oauth.describeConsent(request);
    const consent = await oauth.beginConsent(request);
    await log(env, req, "Allow page shown", { computer: id, ...seen });
    return page(200, `<h1>Connect ${open.assistant === "grok" ? "Grok" : "Claude"} to <strong>${COMPUTERS[id]}</strong>?</h1>
<p>The answer goes to <strong>${esc(details.redirectHost)}</strong>.</p>
<form method="post"><input type="hidden" name="handle" value="${esc(consent.handle)}">
<button name="decision" value="allow">Allow</button> <button name="decision" value="no">Not this one</button></form>`, consent.headers);
  } catch (e) {
    if (e instanceof AuthorizationError) return refuse("invalid request (" + e.code + ")", "The sign-in request is not valid, or this page was already used.");
    if (e instanceof CimdFetchError) return refuse("client document not readable", "The assistant could not be checked.");
    throw e;
  }
}

export default {
  async fetch(req, env, ctx): Promise<Response> {
    if (env.PAUSED) return new Response("The test gateway is switched off.\n", { status: 503 });
    const url = new URL(req.url);
    if (url.pathname === "/connect" || (url.pathname === "/new" && req.method === "POST")) return connect(req, env, url.origin);
    if (/^\/start\/[0-9a-f]{64}$/.test(url.pathname) && req.method === "GET") return start(req, env, url.origin, url.pathname.slice(7));
    if (url.pathname === "/log" && req.method === "POST") {
      if (!(await passwordOK(env, (await req.formData()).get("password")))) return new Response("no\n", { status: 403 });
      return new Response((await gate(env).lines()).join("\n") + "\n");
    }
    const m = url.pathname.match(/^(\/\.well-known\/oauth-(?:authorization-server|protected-resource))?\/c\/([a-z0-9-]{1,40})(\/.*)?$/);
    if (!m || !Object.hasOwn(COMPUTERS, m[2])) return new Response("Not found\n", { status: 404 });
    const [, wellKnown, id, rest = ""] = m;
    const { auth, mcp, issuer } = forComputer(url.origin, id, env, req);
    if (!wellKnown && rest === "/authorize") return authorize(req, env, id, auth);
    // Strangers must not fill the store: registering needs an open request.
    if (!wellKnown && rest === "/register" && !(await gate(env).current(id))) {
      await log(env, req, "registration refused: no open request", { computer: id });
      return Response.json({ error: "access_denied" }, { status: 403 });
    }
    const forMcp = rest === "/mcp" || !!wellKnown?.endsWith("protected-resource");
    const grant = rest === "/oauth/token" ? String((await req.clone().formData().catch(() => null))?.get("grant_type") ?? "").replace(/[^a-z_]/g, "").slice(0, 30) : undefined;
    const res = await (forMcp ? mcp : auth).fetch(req, env, ctx as ExecutionContext<any>);
    const known = [issuer + "/mcp", issuer + "/oauth/token", issuer + "/register"].includes(url.origin + url.pathname) || !!wellKnown;
    await log(env, req, "answered", { computer: id, path: (wellKnown ?? "") + (known ? rest : "/(other)"), method: req.method, status: res.status, grant });
    return res;
  },
} satisfies ExportedHandler<Env>;
