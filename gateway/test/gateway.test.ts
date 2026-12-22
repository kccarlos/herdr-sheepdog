import { env } from "cloudflare:workers";
import { evictDurableObject, runDurableObjectAlarm, runInDurableObject } from "cloudflare:test";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Env } from "../src/computer";
import worker, * as entry from "../src/index";
import { REFUSED } from "../src/pages";
import { Store } from "../src/store";

// Fake data only. Nothing reaches Claude: its client document is served here.
const HOST = "https://gateway.test";
const CALLBACK = "https://claude.ai/api/mcp/auth_callback";
const CLIENT = "https://claude.ai/oauth/mcp-oauth-client-metadata";
const NAME = "Studio <b>Mac</b>";

let logs: string[], secrets: string[], fetched: string[];
let [n, id] = [0, ""];
const computer = (which = id) => env.COMPUTER.getByName(which);
const newId = () => "test" + String(++n).padStart(16, "0");

beforeEach(() => {
  id = newId();
  [logs, secrets, fetched] = [[], [], []];
  for (const m of ["log", "warn", "error"] as const) vi.spyOn(console, m).mockImplementation((...a) => void logs.push(a.join(" ")));
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const url = input instanceof Request ? input.url : String(input);
    fetched.push(url);
    return url === CLIENT
      ? Response.json({ client_id: CLIENT, client_name: "Claude", redirect_uris: [CALLBACK, "https://claude.ai/other"], grant_types: ["authorization_code", "refresh_token"], response_types: ["code"], token_endpoint_auth_method: "none" })
      : new Response(null, { status: 404 });
  });
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const b64 = (b: ArrayBuffer | Uint8Array) => btoa(String.fromCharCode(...new Uint8Array(b as ArrayBuffer))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const later = (seconds: number) => vi.useFakeTimers({ now: Date.now() + seconds * 1000, toFake: ["Date"] });

/** Read to the end: an object with an open answer cannot be evicted, and a stream belongs to the object that made it. */
interface Answer { status: number; headers: Headers; body: string }
async function send(path: string, init: RequestInit = {}, over: Partial<Env> = {}): Promise<Answer> {
  const headers = new Headers(init.headers);
  headers.set("CF-Connecting-IP", crypto.randomUUID()); // the address limit has its own test
  const req = new Request(HOST + path, { redirect: "manual", ...init, headers });
  const r = await worker.fetch(req as Parameters<typeof worker.fetch>[0], { ...env, ...over } as Env);
  return { status: r.status, headers: r.headers, body: await r.text() };
}
const cookies = (r: Answer) => r.headers.getSetCookie().map((c) => c.split(";")[0]).filter((c) => !c.endsWith("="));
const form = (o: Record<string, string>, jar: string[] = []) => ({ method: "POST", body: new URLSearchParams(o), headers: { Cookie: jar.join("; ") } });

const go = (link: string, over: Partial<Env> = {}) => send(link, { method: "POST" }, over);
/** Presses Connect in Sheepdog, opens the one-time link and presses Continue. */
async function press(): Promise<string[]> {
  const link = await computer().open("claude", NAME);
  const jar = cookies(await go(link));
  secrets.push(link.split("/")[3], jar[0].split("=")[1]);
  return jar;
}
interface Page { status: number; html: string; path: string; jar: string[]; verifier: string; headers: Headers }
/** The assistant sends the browser to the sign-in page. */
async function visit(jar: string[], over: Record<string, string> = {}): Promise<Page> {
  const verifier = b64(crypto.getRandomValues(new Uint8Array(32)));
  const challenge = b64(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier)));
  const path = `/c/${id}/authorize?` + new URLSearchParams({ response_type: "code", client_id: CLIENT, redirect_uri: CALLBACK, state: "s", code_challenge: challenge, code_challenge_method: "S256", resource: `${HOST}/c/${id}/mcp`, ...over });
  const r = await send(path, { headers: { Cookie: jar.join("; ") } });
  return { status: r.status, html: r.body, path, jar: [...jar, ...cookies(r)], verifier, headers: r.headers };
}
const answer = (p: Page, decision = "allow") => send(p.path, form({ handle: p.html.match(/name="handle" value="([^"]+)"/)?.[1] ?? "", decision }, p.jar));
const token = (o: Record<string, string>, which = id) => send(`/c/${which}/oauth/token`, form({ client_id: CLIENT, resource: `${HOST}/c/${which}/mcp`, ...o }));
const renew = (refresh_token: string, which = id) => token({ grant_type: "refresh_token", refresh_token }, which);
interface Tokens { access_token: string; refresh_token: string }
function tokens(r: Answer): Tokens {
  expect(r.status).toBe(200);
  const t = JSON.parse(r.body) as Tokens;
  secrets.push(t.access_token, t.refresh_token);
  return t;
}
function exchange(p: Page, done: Answer) {
  const code = new URL(done.headers.get("Location")!).searchParams.get("code")!;
  secrets.push(code);
  return token({ grant_type: "authorization_code", code, redirect_uri: CALLBACK, code_verifier: p.verifier });
}
async function signIn(): Promise<Tokens> {
  const p = await visit(await press());
  return tokens(await exchange(p, await answer(p)));
}
const call = (t?: string, which = id, body = '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"private words"}}') =>
  send(`/c/${which}/mcp`, { method: "POST", body, headers: { "Content-Type": "application/json", ...(t && { Authorization: "Bearer " + t }) } });

/** Stops the library's next use of one crypto call, in the middle of its work on a record it has read. */
function hold(call: "unwrapKey" | "decrypt" | "encrypt") {
  const real = (crypto.subtle[call] as (...a: unknown[]) => Promise<unknown>).bind(crypto.subtle);
  let release!: () => void, arrive!: () => void;
  const reached = new Promise<void>((r) => (arrive = r));
  vi.spyOn(crypto.subtle, call).mockImplementationOnce(async (...a: unknown[]) => {
    const go = new Promise<void>((r) => (release = r));
    arrive();
    await go;
    return (await real(...a)) as never;
  });
  // Released from inside the object, because the runtime ties what follows to whoever resolves the promise.
  return { reached, release: () => runInDurableObject(computer(), () => release()) };
}
/** Gives the second request the time to overtake. Where it must wait its turn, it cannot, however long this is. */
const chance = (second: Promise<unknown>) => Promise.race([second, new Promise((r) => setTimeout(r, 100))]);

// Storage

it("keeps the library's records like KV: expiry, metadata, pages, deleting while listing", async () => {
  await runInDurableObject(computer(), async (_, state) => {
    const store = new Store(state.storage.kv);
    const kv = store.asKV();
    for (const k of ["a:1", "a:2", "a:3", "b:1"]) await kv.put(k, '{"k":1}', { expirationTtl: 60, metadata: { k } });
    expect(await kv.get("a:1", { type: "json" })).toEqual({ k: 1 });
    expect(await kv.get("a:1")).toBe('{"k":1}');
    const first = await kv.list({ prefix: "a:", limit: 2 });
    expect(first.keys.map((k) => [k.name, k.metadata])).toEqual([["a:1", { k: "a:1" }], ["a:2", { k: "a:2" }]]);
    for (const k of first.keys) await kv.delete(k.name);
    const second = await kv.list({ prefix: "a:", limit: 2, cursor: (first as { cursor: string }).cursor });
    expect(second).toMatchObject({ list_complete: true, keys: [{ name: "a:3" }] });
    await expect(kv.put("for ever", "x")).rejects.toThrow("expires");
    later(61);
    expect(await kv.get("a:3")).toBeNull();
    expect((await kv.list({ prefix: "a:" })).keys).toEqual([]);
    expect(store.sweep()).toBe(0);
    expect([...state.storage.kv.list()]).toEqual([]);
  });
});

it("renews at once after the sign-in, again and again, also after the object was evicted", async () => {
  let t = await signIn();
  for (let i = 0; i < 5; i++) {
    t = tokens(await renew(t.refresh_token));
    expect((await call(t.access_token)).status).toBe(200);
  }
  await evictDurableObject(computer());
  tokens(await renew(t.refresh_token));
});

it("uses a code once when it comes twice at the same moment", async () => {
  const p = await visit(await press());
  const done = await answer(p);
  const held = hold("unwrapKey");
  const first = exchange(p, done);
  await held.reached;
  const second = exchange(p, done);
  await chance(second);
  await held.release();
  expect([(await first).status, (await second).status]).toEqual([200, 400]);
});

it("uses a start link once when Continue is pressed twice at the same moment, and for 15 minutes", async () => {
  const link = await computer().open("claude", NAME);
  const both = await Promise.all([go(link), go(link)]);
  expect(both.map((r) => r.status).sort()).toEqual([303, 403]);
  expect(cookies(both.find((r) => r.status === 403)!)).toEqual([]);
  const other = await computer().open("claude", NAME);
  later(15 * 60 + 1);
  expect((await go(other)).status).toBe(403);
});

it("makes one connection when Allow is pressed twice at the same moment", async () => {
  const p = await visit(await press());
  const held = hold("decrypt");
  const first = answer(p);
  await held.reached;
  expect((await answer(p)).status).toBe(302);
  await held.release();
  expect((await first).status).toBe(403);
});

// Sign-in

it("connects: Claude's box, a page that names computer and site, one named connection", async () => {
  const link = await computer().open("claude", NAME);
  for (let i = 0; i < 3; i++) { // a link preview, or a second look: nothing is used up
    const seen = await send(link);
    expect([seen.status, cookies(seen), seen.headers.get("Location")]).toEqual([200, [], null]);
    expect([seen.body.includes("Continue to Claude"), seen.headers.get("Cache-Control")]).toEqual([true, "no-store"]);
  }
  const r = await go(link);
  expect([r.headers.get("Cache-Control"), r.headers.get("Referrer-Policy")]).toEqual(["no-store", "no-referrer"]);
  const to = new URL(r.headers.get("Location")!);
  expect(to.origin + to.pathname).toBe("https://claude.ai/customize/connectors");
  expect(to.searchParams.get("connectorUrl")).toBe(`${HOST}/c/${id}/mcp`);
  expect(r.headers.get("Set-Cookie")).toMatch(/^__Host-.*; Path=\/; Secure; HttpOnly; SameSite=Lax; Max-Age=900$/);
  const p = await visit(cookies(r));
  expect(p.html).toContain("Connect Claude to Studio &#60;b&#62;Mac");
  expect(p.html).not.toContain("<b>Mac");
  expect(p.html).toContain("<strong>claude.ai</strong>");
  expect(p.html).not.toContain("connected already");
  expect(p.headers.get("X-Frame-Options")).toBe("DENY");
  expect(p.headers.get("Cache-Control")).toBe("no-store");
  expect(p.headers.get("Content-Security-Policy")).toContain("frame-ancestors 'none'");
  const done = await answer(p);
  expect(done.headers.get("Location")).toContain(CALLBACK + "?");
  expect(await computer().connections()).toEqual([]); // nobody came back with the code yet
  const t = tokens(await exchange(p, done));
  expect(await computer().connections()).toMatchObject([{ assistant: "claude", computer: NAME }]);
  expect((await call(t.access_token)).body).toContain("Studio <b>Mac</b> is not reachable. It may be asleep.");
  expect(await visit(p.jar)).toMatchObject({ status: 403 }); // the cookie works once
});

it("refuses a stranger with no open request, or without the cookie, and counts neither", async () => {
  expect((await visit([])).html).toContain(REFUSED.none);
  const jar = await press();
  for (let i = 0; i < 12; i++) expect((await visit([])).html).toContain(REFUSED.browser);
  expect((await call()).status).toBe(401);
  expect((await send(`/.well-known/oauth-authorization-server/c/${id}`)).status).toBe(200);
  const old = await visit(jar);
  expect(old.status).toBe(200);
  await press(); // elsewhere: the old page's Allow must not answer for the new request
  expect((await answer(old)).body).toContain(REFUSED.browser);
});

it("refuses another callback and another client without asking that client's site", async () => {
  const jar = await press();
  expect((await visit(jar, { redirect_uri: "https://claude.ai/other" })).html).toContain(REFUSED.client);
  fetched = [];
  expect((await visit(jar, { client_id: "https://claude.example/client", redirect_uri: CALLBACK })).html).toContain(REFUSED.client);
  expect(fetched).toEqual([]);
  // A page made for another callback, whatever let it through: Allow does not send a code there.
  const [handle, more] = await runInDurableObject(computer(), async (o) => {
    const c = o as unknown as { auth(h: string): { getOAuthApi(e: unknown): { beginConsent(r: unknown): Promise<{ handle: string; headers: Headers }> } }; library(): unknown };
    const consent = await c.auth(HOST).getOAuthApi(c.library()).beginConsent({ responseType: "code", clientId: CLIENT, redirectUri: "https://claude.ai/other", scope: [], state: "s", codeChallenge: "x".repeat(43), codeChallengeMethod: "S256", resource: `${HOST}/c/${id}/mcp` });
    return [consent.handle, consent.headers.getSetCookie().map((c) => c.split(";")[0])] as const;
  });
  expect((await send(`/c/${id}/authorize`, form({ handle, decision: "allow" }, [...jar, ...more]))).status).toBe(403);
});

it("refuses a sign-in without PKCE, also when the client's document would allow it", async () => {
  const signed = "https://claude.ai/signed";
  const jwk = (await crypto.subtle.exportKey("jwk", ((await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, true, ["sign", "verify"])) as CryptoKeyPair).publicKey)) as JsonWebKey;
  vi.mocked(globalThis.fetch).mockImplementation(async () => Response.json({ client_id: signed, client_name: "Claude", redirect_uris: [CALLBACK], grant_types: ["authorization_code", "refresh_token"], response_types: ["code"], token_endpoint_auth_method: "private_key_jwt", jwks: { keys: [{ kty: jwk.kty, crv: jwk.crv, x: jwk.x, y: jwk.y }] } }));
  const jar = await press();
  expect((await visit(jar, { client_id: signed })).status).toBe(200); // the document itself is fine
  const bare = new URLSearchParams({ response_type: "code", client_id: signed, redirect_uri: CALLBACK, state: "s", resource: `${HOST}/c/${id}/mcp` });
  expect((await send(`/c/${id}/authorize?${bare}`, { headers: { Cookie: jar[0] } })).body).toContain(REFUSED.invalid);
});

it("does not show the page of a request that was replaced while it loaded", async () => {
  const jar = await press();
  const held = hold("encrypt");
  const page = visit(jar);
  await held.reached;
  const newer = await press();
  await held.release();
  expect((await page).status).toBe(403);
  expect((await visit(newer)).status).toBe(200);
});

it("shows 10 sign-in pages a day for a computer", async () => {
  const jar = await press();
  for (let i = 0; i < 10; i++) expect((await visit(jar)).status).toBe(200);
  expect((await visit(jar)).html).toContain(REFUSED.pages);
  expect((await visit(await press())).html).toContain(REFUSED.pages);
  later(86_401);
  expect((await visit(await press())).status).toBe(200);
});

it("Not this one connects nobody and ends the request, also on a page older than the library's ten minutes", async () => {
  const p = await visit(await press());
  later(11 * 60);
  const back = new URL((await answer(p, "no")).headers.get("Location")!);
  expect([back.origin + back.pathname, Object.fromEntries(back.searchParams)]).toEqual([CALLBACK, { error: "access_denied", state: "s", iss: `${HOST}/c/${id}` }]);
  expect((await visit(p.jar)).html).toContain(REFUSED.declined);
});

// After the sign-in

it("a token or renewal of one computer fails at another", async () => {
  const t = await signIn();
  const other = newId();
  expect((await call(t.access_token, other)).status).toBe(401);
  expect((await renew(t.refresh_token, other)).status).toBe(400);
  // Asking for made-up computers stores nothing.
  expect(await runInDurableObject(computer(other), (_, s) => [...s.storage.kv.list()])).toEqual([]);
});

it("connecting again says so and replaces the old connection, also while that one renews", async () => {
  const old = await signIn();
  const p = await visit(await press());
  expect(p.html).toContain("Claude is connected already. This replaces that connection.");
  const held = hold("unwrapKey");
  const renewal = renew(old.refresh_token);
  await held.reached;
  const allowed = answer(p);
  await chance(allowed);
  await held.release();
  const late = tokens(await renewal);
  const t = tokens(await exchange(p, await allowed));
  for (const x of [old, late]) expect([(await call(x.access_token)).status, (await renew(x.refresh_token)).status]).toEqual([401, 400]);
  expect((await call(t.access_token)).status).toBe(200);
  expect((await computer().connections()).length).toBe(1);
});

it("Allow on a page that was answered with Not this one does nothing, also with a newer request open", async () => {
  const p = await visit(await press());
  await answer(p, "no");
  const newer = await press();
  const late = await answer({ ...p, jar: [...newer, ...p.jar.slice(1)] });
  expect([late.status, late.body.includes(REFUSED.invalid)]).toEqual([403, true]);
  expect((await visit(newer)).status).toBe(200); // the newer request is still open
});

it("of two sign-ins at once the newer stays", async () => {
  const p = await visit(await press());
  const held = hold("encrypt");
  const first = answer(p);
  await held.reached; // the older one is being written
  const q = await visit(await press());
  const second = answer(q);
  await chance(second);
  await held.release();
  expect((await exchange(p, await first)).status).toBe(400);
  const t = tokens(await exchange(q, await second));
  expect((await call(t.access_token)).status).toBe(200);
});

it("whoever names no grant is refused before the line and before any fetch", async () => {
  const t = await signIn();
  const held = hold("unwrapKey"); // the line is busy
  const renewal = renew(t.refresh_token);
  await held.reached;
  fetched = [];
  const grant = t.refresh_token.split(":")[1];
  const strangers = Promise.all([
    token({ grant_type: "refresh_token", refresh_token: "x", client_id: "https://claude.ai/slow" }),
    token({ grant_type: "refresh_token", refresh_token: `${id}:nobody:x` }),
    token({ grant_type: "authorization_code", code: `${id}:${grant}:x`, client_id: "https://claude.ai/slow" }),
    send(`/c/${id}/oauth/token`, { method: "POST", body: "x" }),
  ]);
  expect(((await chance(strangers)) as Answer[] | undefined)?.map((r) => r.status)).toEqual([400, 400, 400, 400]);
  expect(fetched).toEqual([]);
  await held.release();
  expect((await renewal).status).toBe(200);
});

it("Disconnect ends the tokens at once, also while a renewal is on its way", async () => {
  const t = await signIn();
  const [{ id: connection }] = await computer().connections();
  const held = hold("unwrapKey");
  const renewal = renew(t.refresh_token);
  await held.reached;
  const cut = computer().disconnect(connection);
  await chance(cut);
  await held.release();
  const late = tokens(await renewal);
  expect(await cut).toBe(true);
  for (const x of [t, late]) {
    expect((await call(x.access_token)).status).toBe(401);
    expect((await renew(x.refresh_token)).status).toBe(400);
  }
  expect(await computer().connections()).toEqual([]);
});

it("a connection ends after 90 unused days, a renewal starts them again, and then nothing is left", async () => {
  let t = await signIn();
  later(89 * 86_400);
  t = tokens(await renew(t.refresh_token));
  later(89 * 86_400);
  await runDurableObjectAlarm(computer());
  t = tokens(await renew(t.refresh_token));
  later(91 * 86_400);
  expect((await renew(t.refresh_token)).status).toBe(400);
  await runDurableObjectAlarm(computer());
  expect(await runInDurableObject(computer(), async (_, s) => [[...s.storage.kv.list()].length, await s.storage.getAlarm()])).toEqual([0, null]);
});

it("stores no secret and logs only route and status", async () => {
  const t = await signIn();
  await call(t.access_token);
  await renew("wrong:" + t.refresh_token);
  await visit([], { client_id: "x" });
  const unreadable = await visit(await press(), { client_id: "https://claude.ai/attacker-text" }); // its document is a 404
  expect(unreadable.html).toContain(REFUSED.unreadable);
  const stored = await runInDurableObject(computer(), (_, s) => JSON.stringify([...s.storage.kv.list()]));
  expect(secrets.length).toBe(7);
  for (const s of secrets) expect(stored).not.toContain(s);
  expect(stored).not.toContain("private words");
  expect(logs.length).toBeGreaterThan(6);
  for (const l of logs) expect(l).toMatch(/^\{"route":"[a-z]+","status":\d{3}\}$/);
});

// The Worker's door

it("exports only what the runtime can start: more makes every deployed request fail", () => {
  expect(Object.keys(entry).sort()).toEqual(["Computer", "default"]);
});

it("closed by default: without a limiter, a host name or https nothing works and no link is used up", async () => {
  const link = await computer().open("claude", NAME);
  const http = await worker.fetch(new Request(HOST.replace("https", "http") + link, { method: "POST", redirect: "manual" }) as Parameters<typeof worker.fetch>[0], env as Env);
  const refused = [{ status: http.status, body: await http.text() }, await go(link, { SIGNIN_LIMITER: undefined }), await go(link, { PUBLIC_HOST: "" })];
  for (const r of refused) expect([r.status, r.body]).toEqual([503, "This gateway is not set up, or was not asked over https.\n"]);
  expect((await go(link)).status).toBe(303);
});

it("bad input: half an emoji in a name, a form that is none, a wrong method", async () => {
  const jar = await press();
  await runInDurableObject(computer(), (o) => expect(o.open("claude", "Mac " + String.fromCharCode(0xd83d))).rejects.toThrow("bad name"));
  const r = await send(`/c/${id}/authorize`, { method: "POST", body: "x", headers: { "Content-Type": "text/plain", Cookie: jar[0] } });
  expect([r.status, (await visit(jar)).status]).toEqual([400, 200]); // the request is still open
  expect((await send(`/c/${id}/authorize`, { method: "DELETE" })).status).toBe(405);
});

it("off switch, host name, size and address limits", async () => {
  const health = "/v1/health";
  expect(JSON.parse((await send(health)).body)).toEqual({ ok: true, version: "0.1.0" });
  const link = await computer().open("claude", NAME);
  const paused = await send(link, {}, { PAUSED: "See the status note." });
  expect([paused.status, paused.body]).toEqual([503, "The shared gateway is paused. See the status note.\n"]);
  expect((await send(link, {}, { PUBLIC_HOST: "other.test" })).status).toBe(404);
  expect((await go(link, { PUBLIC_HOST: "gateway.test" })).status).toBe(303);
  expect((await call(undefined, id, "x".repeat(64 * 1024 + 1))).status).toBe(413);
  expect((await send("/c/" + id + "/register", { method: "POST" })).status).toBe(404);
  const limited = { SIGNIN_LIMITER: { limit: async () => ({ success: false }) } };
  expect((await send(link, {}, limited)).status).toBe(429);
  expect((await call(undefined, id)).status).toBe(401);
});
