import { env } from "cloudflare:workers";
import { evictDurableObject, runDurableObjectAlarm, runInDurableObject } from "cloudflare:test";
import { afterEach, beforeAll, beforeEach, expect, it, vi } from "vitest";
import type { Env } from "../src/computer";
import worker, * as entry from "../src/index";
import { MAX_ANSWER } from "../src/link";
import { REFUSED } from "../src/pages";
import WORDMARK from "../../web/static/wordmark.svg";
import { Store } from "../src/store";

// Fake data only. Nothing reaches an assistant: made-up client documents, in the shape of the real ones, are served here.
const HOST = "https://gateway.test";
const google = (hex: string) => {
  const user = "user_bound_custom-mcp-" + hex.repeat(12);
  return ["https://accountlinking.google.com/clientidmetadata/user_bound_provider/" + user, "https://oauth-redirect.googleusercontent.com/r/" + user];
};
/** Every pair a sign-in may use, as read in the vendors' documents on 2026-12-22. Gemini has one for each person: two of them. */
const WAYS = {
  claude: [["https://claude.ai/oauth/mcp-oauth-client-metadata", "https://claude.ai/api/mcp/auth_callback"]],
  grok: [
    ["https://cursor.com/oauth/mcp-client.json", "https://www.cursor.com/bot/mcp/oauth/callback"],
    ["https://cursor.com/oauth/mcp-client.json", "https://www.cursor.com/agents/mcp/oauth/callback"],
    ["https://cursor.com/oauth/mcp-client.json", "https://grok.com/connectors-oauth-exchange-code/"],
    ["https://grok.com/oauth/mcp-client.json", "https://grok.com/connectors-oauth-exchange-code/"],
  ],
  muse: [
    ["https://muse.ai/oauth/client.json", "https://muse.ai/api/hatch/oauth/callback"],
    ["sheepdog", "https://agent.meta.ai/api/hatch/oauth/callback"], // ours, typed into Muse's form: no document
  ],
  chatgpt: [["https://chatgpt.com/oauth/client.json", "https://chatgpt.com/connector_platform_oauth_redirect"]],
  gemini: [google("4a"), google("b7")],
};
const NAMES = { claude: "Claude", grok: "Grok", muse: "Meta Muse", chatgpt: "ChatGPT", gemini: "Gemini" };
type Who = keyof typeof WAYS;
const ALL = (Object.keys(WAYS) as Who[]).flatMap((w) => WAYS[w].map(([client, callback]) => ({ w, client, callback })));
/** Listed in the vendors' documents, but not ours to use. */
const OTHERS = ["https://claude.ai/other", "http://localhost:8787/callback"];
let who: Who, CLIENT: string, CALLBACK: string;
const use = (w: Who, way = 0) => ([who, CLIENT, CALLBACK] = [w, WAYS[w][way][0], WAYS[w][way][1]]);
/** Another client with this callback: for Muse's form that is a Client ID typed wrong. */
const why = (callback: string) => (who === "muse" && callback === WAYS.muse[1][1] ? "id" : "client");
/** A test for each assistant with its document. */
const byDocument = (what: string, test: () => Promise<void>) => {
  for (const w of Object.keys(WAYS) as Who[]) it(w + ": " + what, () => (use(w), test()));
};
/** The same, and for Muse's fixed client too. */
const each = (what: string, test: () => Promise<void>) => {
  byDocument(what, test);
  it("muse, Client ID: " + what, () => (use("muse", 1), test()));
};
/** ChatGPT and Gemini sign their token requests with a key they publish. */
const KEYS = "https://keys.test/jwks.json";
const SIGNED = { token_endpoint_auth_method: "private_key_jwt", token_endpoint_auth_signing_alg: "RS256", jwks_uri: KEYS };
const SHAPE: Partial<Record<Who, object>> = {
  chatgpt: { ...SIGNED, token_endpoint_auth_methods_supported: ["none", "private_key_jwt"], grant_types: ["authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:jwt-bearer"] },
  gemini: SIGNED,
};
const shape = (client: string) => SHAPE[ALL.find((x) => x.client === client)?.w ?? "claude"];
let rsa: CryptoKeyPair, published: object;
beforeAll(async () => {
  rsa = (await crypto.subtle.generateKey({ name: "RSASSA-PKCS1-v1_5", modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: "SHA-256" }, true, ["sign", "verify"])) as CryptoKeyPair;
  published = { keys: [{ ...((await crypto.subtle.exportKey("jwk", rsa.publicKey)) as object), kid: "k", use: "sig", key_ops: ["verify"] }] };
});
const doc = (client: string, callbacks: string[], more = {}) =>
  Response.json({ client_id: client, client_name: "Made up", redirect_uris: callbacks, grant_types: ["authorization_code", "refresh_token"], response_types: ["code"], token_endpoint_auth_method: "none", ...shape(client), ...more });
const addressOf = (input: unknown) => (input instanceof Request ? input.url : String(input));
/** What every vendor's address answers from now on. */
const serve = (answer: () => Response) => vi.mocked(globalThis.fetch).mockImplementation(async (input) => (addressOf(input) === KEYS ? Response.json(published) : answer()));
const NAME = "Studio <b>Mac</b>";

let logs: string[], secrets: string[], fetched: string[];
let [n, id] = [0, ""];
const computer = (which = id) => env.COMPUTER.getByName(which);
const newId = () => "test" + String(++n).padStart(16, "0");

beforeEach(() => {
  use("claude");
  id = newId();
  [logs, secrets, fetched] = [[], [], []];
  for (const m of ["log", "warn", "error"] as const) vi.spyOn(console, m).mockImplementation((...a) => void logs.push(a.join(" ")));
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const url = addressOf(input);
    fetched.push(url);
    if (url === KEYS) return Response.json(published);
    const listed = ALL.filter((x) => x.client === url).map((x) => x.callback);
    return listed.length ? doc(url, [...listed, ...OTHERS]) : new Response(null, { status: 404 });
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
  const link = await computer().open(who, NAME);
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
/** The proof ChatGPT and Gemini add to a token request; nothing for the others. */
async function proof(which = id, key = rsa.privateKey, iss = CLIENT): Promise<Record<string, string>> {
  if (!shape(CLIENT)) return {};
  const now = Math.floor(Date.now() / 1000);
  const text = [{ alg: "RS256", kid: "k" }, { iss, sub: iss, aud: `${HOST}/c/${which}/oauth/token`, iat: now, exp: now + 300, jti: crypto.randomUUID() }].map((x) => b64(new TextEncoder().encode(JSON.stringify(x)))).join(".");
  const sig = await crypto.subtle.sign("RSASSA-PKCS1-v1_5", key, new TextEncoder().encode(text));
  return { client_assertion_type: "urn:ietf:params:oauth:client-assertion-type:jwt-bearer", client_assertion: `${text}.${b64(sig)}` };
}
const token = async (o: Record<string, string>, which = id) => send(`/c/${which}/oauth/token`, form({ client_id: CLIENT, resource: `${HOST}/c/${which}/mcp`, ...(await proof(which)), ...o }));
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
const call = (t?: string, which = id, body = '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"status","arguments":{"x":"private words"}}}') =>
  send(`/c/${which}/mcp`, { method: "POST", body, headers: { "Content-Type": "application/json", ...(t && { Authorization: "Bearer " + t }) } });

/** Stops the library's next use of one crypto call, in the middle of its work on a record it has read. */
function hold(call: "unwrapKey" | "decrypt" | "encrypt" | "verify") {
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

each("renews at once after the sign-in, again and again, also after the object was evicted", async () => {
  let t = await signIn();
  for (let i = 0; i < 5; i++) {
    t = tokens(await renew(t.refresh_token));
    expect((await call(t.access_token)).status).toBe(200);
  }
  await evictDurableObject(computer());
  tokens(await renew(t.refresh_token));
});

each("uses a code once when it comes twice at the same moment", async () => {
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

each("uses a start link once when Continue is pressed twice at the same moment, and for 15 minutes", async () => {
  const link = await computer().open(who, NAME);
  const both = await Promise.all([go(link), go(link)]);
  expect(both.map((r) => r.status).sort()).toEqual([who === "claude" || who === "gemini" ? 303 : 200, 403]);
  expect(cookies(both.find((r) => r.status === 403)!)).toEqual([]);
  const other = await computer().open(who, NAME);
  later(15 * 60 + 1);
  expect((await go(other)).status).toBe(403);
});

each("makes one connection when Allow is pressed twice at the same moment", async () => {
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
  const link = await computer().open(who, NAME);
  for (let i = 0; i < 3; i++) { // a link preview, or a second look: nothing is used up
    const seen = await send(link);
    expect([seen.status, cookies(seen), seen.headers.get("Location")]).toEqual([200, [], null]);
    expect(seen.body).toContain("Did someone else send you this link? Close this page.");
    expect([seen.body.includes("Continue to Claude"), seen.headers.get("Cache-Control")]).toEqual([true, "no-store"]);
    expect(seen.body).toContain("No form opens in Claude? Claude Free allows one custom connector.");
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
  expect(p.html).toContain(`alt="" src="data:image/webp`);
  expect(p.html).toContain(`${WORDMARK}</p>`); // the name as web/static/wordmark.svg draws it
  expect(WORDMARK).toContain('role="img" aria-label="sheepdog" fill="currentColor"');
  expect(p.headers.get("X-Frame-Options")).toBe("DENY");
  expect(p.headers.get("Cache-Control")).toBe("no-store");
  expect(p.headers.get("Content-Security-Policy")).toBe("default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'");
  const done = await answer(p);
  expect(done.headers.get("Location")).toContain(CALLBACK + "?");
  expect(await computer().connections()).toEqual([]); // nobody came back with the code yet
  const t = tokens(await exchange(p, done));
  expect(await computer().connections()).toMatchObject([{ assistant: who }]);
  expect((await call(t.access_token)).body).toContain("Studio <b>Mac</b> is not reachable. It may be asleep.");
  expect(await visit(p.jar)).toMatchObject({ status: 403 }); // the cookie works once
});

each("refuses a stranger with no open request, or without the cookie, and counts neither", async () => {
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

each("refuses another callback and another client without asking that client's site", async () => {
  const jar = await press();
  const wrong = [...OTHERS.map((o) => [CLIENT, o]), ["https://claude.example/client", CALLBACK], [CLIENT + "/other", CALLBACK], ...ALL.flatMap((a) => ALL.map((b) => [a.client, b.callback])).filter(([c, b]) => !WAYS[who].some(([client, callback]) => c === client && b === callback))];
  for (const [client_id, redirect_uri] of wrong) expect((await visit(jar, { client_id, redirect_uri })).html, client_id + redirect_uri).toContain(REFUSED[why(redirect_uri)]);
  expect(fetched).toEqual([]);
  // A page made for another callback, whatever let it through: Allow does not send a code there.
  const [handle, more] = await runInDurableObject(computer(), async (o) => {
    const c = o as unknown as { auth(h: string): { getOAuthApi(e: unknown): { beginConsent(r: unknown): Promise<{ handle: string; headers: Headers }> } }; library(): unknown };
    const consent = await c.auth(HOST).getOAuthApi(c.library()).beginConsent({ responseType: "code", clientId: CLIENT, redirectUri: OTHERS[0], scope: [], state: "s", codeChallenge: "x".repeat(43), codeChallengeMethod: "S256", resource: `${HOST}/c/${id}/mcp` });
    return [consent.handle, consent.headers.getSetCookie().map((c) => c.split(";")[0])] as const;
  });
  for (const redirect_uri of [CALLBACK, OTHERS[0]])
    expect((await send(`/c/${id}/authorize?${new URLSearchParams({ client_id: CLIENT, redirect_uri })}`, form({ handle, decision: "allow" }, [...jar, ...more]))).body).toContain(REFUSED.client);
  expect(await kept()).not.toContain("oauth:grant:");
});

byDocument("refuses a sign-in without PKCE, also when the client's document would allow it", async () => {
  const jwk = (await crypto.subtle.exportKey("jwk", ((await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, true, ["sign", "verify"])) as CryptoKeyPair).publicKey)) as JsonWebKey;
  serve(() => doc(CLIENT, [CALLBACK], { token_endpoint_auth_method: "private_key_jwt", token_endpoint_auth_signing_alg: "ES256", jwks_uri: undefined, jwks: { keys: [{ kty: jwk.kty, crv: jwk.crv, x: jwk.x, y: jwk.y }] } }));
  const jar = await press();
  expect((await visit(jar)).status).toBe(200); // the document itself is fine
  const bare = new URLSearchParams({ response_type: "code", client_id: CLIENT, redirect_uri: CALLBACK, state: "s", resource: `${HOST}/c/${id}/mcp` });
  expect((await send(`/c/${id}/authorize?${bare}`, { headers: { Cookie: jar[0] } })).body).toContain(REFUSED.invalid);
});

each("does not show the page of a request that was replaced while it loaded", async () => {
  const jar = await press();
  const held = hold("encrypt");
  const page = visit(jar);
  await held.reached;
  const newer = await press();
  await held.release();
  expect((await page).status).toBe(403);
  expect((await visit(newer)).status).toBe(200);
});

each("Not this one connects nobody and ends the request, also on a page older than the library's ten minutes", async () => {
  const p = await visit(await press());
  later(11 * 60);
  const back = new URL((await answer(p, "no")).headers.get("Location")!);
  expect([back.origin + back.pathname, Object.fromEntries(back.searchParams)]).toEqual([CALLBACK, { error: "access_denied", state: "s", iss: `${HOST}/c/${id}` }]);
  expect((await visit(p.jar)).html).toContain(REFUSED.declined);
});

for (const { w, client, callback } of ALL)
  it(`${w}: ${client} with ${callback}: the page, No and Allow all go there`, async () => {
    [who, CLIENT, CALLBACK] = [w, client, callback];
    const no = await visit(await press());
    expect(no.html).toContain(`<strong>${new URL(callback).host}</strong>`);
    expect(no.html).toContain("reads it in passing and stores no questions, answers, plans or files. Its code is open source.");
    expect(no.html).toContain("Go on only if you added this connector yourself, with the address from Sheepdog.");
    expect(no.html).toContain(`<h1>Connect ${NAMES[w]} to `);
    expect((await answer(no, "no")).headers.get("Location")).toContain(callback + "?error=access_denied");
    const p = await visit(await press());
    const done = await answer(p);
    expect(done.headers.get("Location")).toContain(callback + "?");
    expect((await call(tokens(await exchange(p, done)).access_token)).status).toBe(200);
    expect(await computer().connections()).toMatchObject([{ assistant: w }]);
  });

it("muse: the fixed client is public, needs PKCE, and is not looked up, stored or open to change", async () => {
  use("muse", 1);
  const jar = await press();
  for (const [what, value] of [["code_challenge", ""], ["code_challenge_method", "plain"], ["code_challenge_method", ""]]) expect((await visit(jar, { [what]: value })).status).toBe(403);
  const p = await visit(jar);
  const bare = new URL(HOST + p.path); // Muse may not name the resource: there is only one
  bare.searchParams.delete("resource");
  const q = { ...p, path: bare.pathname + bare.search };
  const page = await send(q.path, { headers: { Cookie: jar.join("; ") } });
  const t = tokens(await exchange(q, await answer({ ...q, html: page.body, jar: [...jar, ...cookies(page)] })));
  expect((await call(t.access_token)).status).toBe(200);
  expect([fetched, (await kept()).includes("oauth:client:")]).toEqual([[], false]);
  const meta = JSON.parse((await send(`/.well-known/oauth-authorization-server/c/${id}`)).body);
  expect([meta.registration_endpoint, meta.token_endpoint_auth_methods_supported.includes("none")]).toEqual([undefined, true]);
});

it("muse: a Client ID typed with capitals or spaces connects and renews, a wrong one is named", async () => {
  use("muse", 1);
  const jar = await press();
  expect((await visit(jar, { client_id: "sheepdogs" })).html).toContain(REFUSED.id);
  CLIENT = " Sheepdog ";
  const p = await visit(jar);
  const t = tokens(await exchange(p, await answer(p)));
  expect((await call(tokens(await renew(t.refresh_token)).access_token)).status).toBe(200);
});

it("grok: Allow does not answer for another of its own addresses or clients than the page showed", async () => {
  // The first two differ in the callback only, the last two in the client only.
  for (const [shown, sent] of [[0, 1], [2, 3]]) {
    use("grok", shown);
    const p = await visit(await press());
    const [client_id, redirect_uri] = WAYS.grok[sent];
    const other = new URL(HOST + p.path);
    other.searchParams.set("client_id", client_id);
    other.searchParams.set("redirect_uri", redirect_uri);
    expect((await answer({ ...p, path: other.pathname + other.search })).body).toContain(REFUSED.client);
  }
  expect(await kept()).not.toContain("oauth:grant:");
});

it("grok: connecting through one of its documents ends the connection made through the other", async () => {
  for (const [older, newer] of [[1, 3], [3, 1]]) {
    use("grok", older);
    const old = await signIn();
    use("grok", newer);
    const t = await signIn();
    expect([(await call(old.access_token)).status, (await call(t.access_token)).status, (await computer().connections()).length]).toEqual([401, 200, 1]);
    use("grok", older);
    expect((await renew(old.refresh_token)).status).toBe(400);
  }
});

for (const w of ["grok", "muse", "chatgpt"] as const)
  it(w + ": without an install link Continue sets the cookie and shows the address to copy", async () => {
    use(w);
    const link = await computer().open(w, NAME);
    for (const part of ["<button>Continue</button>", `Do this in the browser where you use ${NAMES[w]}. If you use the app, take your default browser.`]) expect((await send(link)).body).toContain(part);
    const r = await go(link);
    expect([r.status, r.headers.get("Location"), r.headers.get("Cache-Control"), r.headers.get("Referrer-Policy")]).toEqual([200, null, "no-store", "no-referrer"]);
    const address = `${HOST}/c/${id}/mcp`;
    expect([...r.body.matchAll(/<code>(.*?)<\/code>/g)].map((m) => m[1])).toEqual(w !== "muse" ? [address] : [`Create a custom connector for the remote MCP server at ${address}, with OAuth.`, "sheepdog"]);
    const last = r.body.split("<li>").at(-1)!;
    expect(last).toContain(w !== "muse" ? "Sign in from there within 15 minutes." : `with ${new URL(HOST).host}, press Always allow this site.`);
    expect(r.headers.get("Set-Cookie")).toMatch(/^__Host-.*; Path=\/; Secure; HttpOnly; SameSite=Lax; Max-Age=900$/);
    expect((await go(link)).body).toContain(REFUSED.link);
    const again = { headers: { Cookie: cookies(r)[0] } };
    for (const method of ["GET", "POST"]) { // a reload in this browser: the same page, and nothing new is given
      const shown = await send(link, { ...again, method });
      expect([shown.body, cookies(shown)]).toEqual([r.body, []]);
    }
    const p = await visit(cookies(r));
    expect((await answer(p, "no")).status).toBe(302);
    expect((await send(link, again)).body).toContain(REFUSED.link); // the request has ended
    const newer = await computer().open(w, NAME);
    expect((await send(newer, again)).body).toContain("<button>Continue</button>"); // the old cookie shows nothing of a new request
  });

it("gemini: Continue opens Google's box with the address, and only a pair with one id, in its exact form, may sign in", async () => {
  use("gemini");
  const r = await go(await computer().open(who, NAME));
  expect([r.status, r.headers.get("Location")]).toEqual([303, "https://gemini.google.com/customize/connectors?mcp_url=" + encodeURIComponent(`${HOST}/c/${id}/mcp`)]);
  const jar = cookies(r);
  const user = CALLBACK.split("/r/")[1];
  const wrong = [
    [CLIENT, WAYS.gemini[1][1]], // another person's
    [CLIENT, CALLBACK.replace("/r/", "/a/")],
    [CLIENT, CALLBACK.replace("redirect.", "redirect-sandbox.")],
    [CLIENT, CALLBACK + "/x"],
    [CLIENT + "0", CALLBACK + "0"],
    [CLIENT.replace(user, ""), CALLBACK.replace(user, "")],
    [CLIENT.toUpperCase(), CALLBACK.toUpperCase()],
    [CLIENT.replace("google.com", "google.com.example"), CALLBACK],
  ];
  for (const [client_id, redirect_uri] of wrong) expect((await visit(jar, { client_id, redirect_uri })).html, client_id + " " + redirect_uri).toContain(REFUSED.client);
  expect(fetched).toEqual([]);
  const page = await visit(jar);
  expect([page.status, page.html.includes("Press Connect there once more.")]).toEqual([200, true]);
});

for (const w of ["chatgpt", "gemini"] as const)
  it(w + ": signs its token requests: a wrong signature connects nobody, and it may name itself only in the signed part", async () => {
    use(w);
    const p = await visit(await press());
    const code = new URL((await answer(p)).headers.get("Location")!).searchParams.get("code")!;
    const other = (await crypto.subtle.generateKey({ name: "RSASSA-PKCS1-v1_5", modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: "SHA-256" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const ask = async (key?: CryptoKey, iss?: string) => send(`/c/${id}/oauth/token`, form({ grant_type: "authorization_code", code, redirect_uri: CALLBACK, code_verifier: p.verifier, resource: `${HOST}/c/${id}/mcp`, ...(await proof(id, key, iss)) }));
    fetched = [];
    expect([(await ask(undefined, "https://claude.ai/slow")).status, fetched]).toEqual([400, []]); // another client is refused before anything is fetched
    expect([(await ask(other.privateKey)).status, await computer().connections()]).toEqual([401, []]);
    expect((await call(tokens(await ask()).access_token)).status).toBe(200);
  });

byDocument("a callback the vendor drops between the page and Allow: refused in words, and nothing is connected", async () => {
  const p = await visit(await press());
  serve(() => doc(CLIENT, OTHERS));
  const r = await answer(p);
  expect([r.status, r.body.includes(REFUSED.client), JSON.parse(logs.at(-1)!).why]).toEqual([403, true, "client"]);
  expect(await kept()).not.toContain("oauth:grant:");
});

byDocument("a vendor that changes its document: a new sign-in is refused in words and logged, an old connection renews", async () => {
  const t = await signIn();
  const changed: [() => Response, "client" | "unreadable"][] = [
    [() => doc(CLIENT, OTHERS), "client"], // another callback
    [() => new Response(null, { status: 302, headers: { Location: "https://claude.example/client" } }), "unreadable"], // moved
    [() => doc("https://claude.example/client", [CALLBACK]), "unreadable"], // names another client
  ];
  for (const [now, why] of changed) {
    serve(now);
    const p = await visit(await press());
    expect([p.status, p.html.includes(REFUSED[why]), JSON.parse(logs.at(-1)!).why]).toEqual([403, true, why]);
  }
  expect([(await renew(t.refresh_token)).status, JSON.parse(logs.at(-1)!).why]).toEqual([401, "invalid_client"]); // the document cannot be read
  serve(() => doc(CLIENT, OTHERS));
  tokens(await renew(t.refresh_token));
});

// After the sign-in

each("a token or renewal of one computer fails at another", async () => {
  const t = await signIn();
  const other = newId();
  expect((await call(t.access_token, other)).status).toBe(401);
  expect((await renew(t.refresh_token, other)).status).toBe(400);
  // Asking for made-up computers stores nothing.
  expect(await runInDurableObject(computer(other), (_, s) => [...s.storage.kv.list()])).toEqual([]);
});

each("connecting again says so and replaces the old connection, also while that one renews", async () => {
  const old = await signIn();
  const p = await visit(await press());
  expect(p.html).toMatch(/(Claude|Grok|Meta Muse|ChatGPT|Gemini) is connected already\. This replaces that connection\./);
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

each("Allow on a page that was answered with Not this one does nothing, also with a newer request open", async () => {
  const p = await visit(await press());
  await answer(p, "no");
  const newer = await press();
  const late = await answer({ ...p, jar: [...newer, ...p.jar.slice(1)] });
  expect([late.status, late.body.includes(REFUSED.invalid)]).toEqual([403, true]);
  expect((await visit(newer)).status).toBe(200); // the newer request is still open
});

each("of two sign-ins at once the newer stays", async () => {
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

each("whoever names no grant is refused before the line and before any fetch", async () => {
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
  expect((await strangers).map((r) => r.status)).toEqual([400, 400, 400, 400]); // in the line they would wait for the release below, for ever
  expect(fetched).toEqual([]);
  await held.release();
  expect((await renewal).status).toBe(200);
});

each("Disconnect ends the tokens at once, also while a renewal is on its way", async () => {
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

it("wakes an idle computer once more, then only when its connection ends, and within a day of a renewal", async () => {
  const days = async () => Math.round(((await runInDurableObject(computer(), (_, s) => s.storage.getAlarm()))! - Date.now()) / 86_400_000);
  const t = await signIn();
  expect(await days()).toBe(1);
  later(86_401);
  await runDurableObjectAlarm(computer());
  expect([await days(), (await keys()).map((k) => k.split(":", 2).join(":"))]).toEqual([89, ["oauth:grant"]]);
  tokens(await renew(t.refresh_token)); // writes rows that end within the hour
  expect(await days()).toBe(1);
});

it("sweeps what ended and names the earliest end of the rest, in whatever order they lie", async () => {
  await runInDurableObject(computer(), (_, state) => {
    const store = new Store(state.storage.kv);
    const now = Math.floor(Date.now() / 1000);
    for (const [key, end] of [["a", 300], ["b", 100], ["c", 200], ["d", -1]] as const) store.put(key, 0, now + end);
    expect([store.sweep(), [...state.storage.kv.list()].map(([k]) => k)]).toEqual([now + 100, ["a", "b", "c"]]);
  });
});

it("Disconnect of one assistant leaves the other connected; after the last the object empties itself within a day, and the computer can connect again", async () => {
  await signIn();
  use("grok");
  const grok = await signIn();
  const { id: first } = (await computer().connections()).find((c) => c.assistant === "claude")!;
  expect(await computer().disconnect(first)).toBe(true);
  expect((await call(grok.access_token)).status).toBe(200);
  later(86_401);
  await runDurableObjectAlarm(computer());
  const [{ id: connection }] = await computer().connections();
  expect(await computer().disconnect(connection)).toBe(true);
  const alarm = () => runInDurableObject(computer(), (_, s) => s.storage.getAlarm());
  expect((await alarm())! - Date.now()).toBeLessThanOrEqual(86_400_000); // it was 89 days away
  later(86_401);
  await runDurableObjectAlarm(computer());
  expect([await kept(), await alarm()]).toEqual(["[]", null]);
  expect((await call((await signIn()).access_token)).status).toBe(200);
});

it("a call under way while the last assistant is disconnected leaves no row that nothing cleans up", async () => {
  use("muse", 1); // no client document is kept: only the connection and a token are left
  let t = await signIn();
  later(3000);
  t = tokens(await renew(t.refresh_token)); // near the end of the hour's count
  later(1000); // the count and the request are over, the token is not
  const held = hold("decrypt");
  const late = call(t.access_token);
  await held.reached; // its token was read, and nothing is counted yet
  const [{ id: connection }] = await computer().connections();
  expect(await computer().disconnect(connection)).toBe(true);
  await held.release();
  await late;
  expect(await keys()).toContain("minute:" + connection);
  later(86_401);
  expect(await runDurableObjectAlarm(computer())).toBe(true);
  expect(await kept()).toBe("[]");
});

each("a connection ends after 90 unused days, a renewal starts them again, and then nothing is left", async () => {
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

const LINE = /^\{"route":"[a-z]+","status":\d{3}(,"why":"[a-z_]+")?\}$/;

byDocument("logs one of our own words for a failed sign-in, never one from outside", async () => {
  const last = () => JSON.parse(logs.at(-1)!).why;
  const p = await visit(await press(), { client_id: "https://claude.ai/attacker-text" });
  expect([last(), p.headers.get("Sheepdog-Reason")]).toEqual(["client", null]);
  await visit([]);
  expect(last()).toBe("browser");
  await renew("x");
  expect(last()).toBe("invalid_grant");
  vi.spyOn(env.COMPUTER, "getByName").mockReturnValue({ fetch: async () => Response.json({ error: "attacker-text" }, { status: 400 }) } as never);
  await renew("x");
  expect(last()).toBe("other");
});

byDocument("stores no secret and logs only route, status and reason", async () => {
  const t = await signIn();
  await call(t.access_token);
  await put(`/u/${id}/${"0".repeat(64)}`, "private words");
  await renew("wrong:" + t.refresh_token);
  await visit([], { client_id: "x" });
  serve(() => new Response("private words", { status: 403 }));
  const unreadable = await visit(await press());
  expect(unreadable.html).toContain(REFUSED.unreadable);
  const stored = await runInDurableObject(computer(), (_, s) => JSON.stringify([...s.storage.kv.list()]));
  expect(secrets.length).toBe(7);
  for (const s of secrets) expect(stored).not.toContain(s);
  expect(stored).not.toContain("private words");
  expect(logs.length).toBeGreaterThan(6);
  for (const l of logs) expect(l).toMatch(LINE);
});

each("keeps the computer's name readable only while a sign-in is open, and nothing else of one that ended", async () => {
  const p = await visit(await press());
  expect(await kept()).toContain(NAME);
  const done = await answer(p);
  const t = tokens(await exchange(p, done));
  expect(await kept()).not.toContain(NAME);
  expect(await runInDurableObject(computer(), (_, s) => (s.storage.kv.get("open") as { v: object }).v)).toEqual({ ended: "used" });
  expect((await call(t.access_token)).body).toContain("Studio <b>Mac</b> is not reachable."); // the token opens it
});

// The Worker's door

each("answers without waking the computer's object what needs neither it nor a valid token, and nothing more", async () => {
  const t = await signIn();
  const objects = vi.spyOn(env.COMPUTER, "getByName");
  const [secret, other] = ["b".repeat(32), newId()];
  const made = `${id}:${"a".repeat(16)}:${secret}`; // the form of a token, and nothing behind it
  const documents = `resource_metadata="${HOST}/.well-known/oauth-protected-resource/c/${id}/mcp"`;
  for (const bad of [undefined, "x", made + "b", made.replace(id, other), made.replace(id, "x" + id)]) {
    const r = await call(bad, id, rpc("initialize"));
    expect([r.status, r.headers.get("WWW-Authenticate")]).toEqual([401, expect.stringContaining(documents)]);
  }
  const issuer = `${HOST}/c/${id}`;
  expect(JSON.parse((await send(`/.well-known/oauth-protected-resource/c/${id}/mcp`)).body)).toMatchObject({ resource: issuer + "/mcp", authorization_servers: [issuer] });
  expect(JSON.parse((await send(`/.well-known/oauth-authorization-server/c/${id}`)).body)).toMatchObject({ issuer, token_endpoint: issuer + "/oauth/token", code_challenge_methods_supported: ["S256"] });
  const auth = { headers: { Authorization: "Bearer " + t.access_token } };
  for (const method of ["GET", "DELETE"]) expect((await send(`/c/${id}/mcp`, { ...auth, method })).status).toBe(405);
  expect((await call(t.access_token, id, '{"jsonrpc":"2.0","method":"notifications/initialized"}')).status).toBe(202);
  for (const body of ["", "[]", "1", '{"private words']) expect((await call(t.access_token, id, body)).status).toBe(400);
  expect(objects).not.toHaveBeenCalled();
  // Every request asks the object what the token is worth: an ended one must get 401, or the assistant does not renew.
  later(3601);
  for (const [i, method] of ["server/discover", "initialize", "tools/list", "ping", "tools/call", "prompts/list"].entries()) {
    for (const ended of [made, t.access_token]) {
      const r = await call(ended, id, rpc(method, { name: "status" }));
      expect([r.status, r.headers.get("WWW-Authenticate")], method).toEqual([401, expect.stringContaining(documents)]);
    }
    expect(objects).toHaveBeenCalledTimes(2 * i + 2);
  }
  expect(JSON.parse((await call(tokens(await renew(t.refresh_token)).access_token, id, rpc("server/discover"))).body).error.code).toBe(-32601);
});

it("exports only what the runtime can start: more makes every deployed request fail", () => {
  expect(Object.keys(entry).sort()).toEqual(["Computer", "default"]);
});

it("closed by default: without a limiter, a host name or https nothing works and no link is used up", async () => {
  const link = await computer().open(who, NAME);
  const http = await worker.fetch(new Request(HOST.replace("https", "http") + link, { method: "POST", redirect: "manual" }) as Parameters<typeof worker.fetch>[0], env as Env);
  const refused = [{ status: http.status, body: await http.text() }, await go(link, { SIGNIN_LIMITER: undefined }), await go(link, { PUBLIC_HOST: "" })];
  for (const r of refused) expect([r.status, r.body]).toEqual([503, expect.stringContaining("This gateway is not set up, or was not asked over https.")]);
  expect((await go(link)).status).toBe(303);
});

each("bad input: half an emoji in a name, a form that is none, a wrong method", async () => {
  const jar = await press();
  await runInDurableObject(computer(), (o) => expect(o.open(who, "Mac " + String.fromCharCode(0xd83d))).rejects.toThrow("bad name"));
  const r = await send(`/c/${id}/authorize`, { method: "POST", body: "x", headers: { "Content-Type": "text/plain", Cookie: jar[0] } });
  expect([r.status, (await visit(jar)).status]).toEqual([400, 200]); // the request is still open
  expect((await send(`/c/${id}/authorize`, { method: "DELETE" })).status).toBe(405);
});

it("gives the dog icon to anyone, also while paused, and wakes no computer", async () => {
  // Claude and Grok look for a connector's picture at these two addresses, without a sign-in.
  const paused = { ...env, PAUSED: "See the note.", COMPUTER: undefined } as unknown as Env; // to reach for a computer would fail
  for (const path of ["/icon.png", "/favicon.ico"]) {
    const r = await worker.fetch(new Request(HOST + path) as Parameters<typeof worker.fetch>[0], paused);
    expect([r.status, r.headers.get("Content-Type"), r.headers.get("Cache-Control")]).toEqual([200, "image/png", "public, max-age=86400"]);
    const png = new Uint8Array(await r.arrayBuffer());
    expect([...png.slice(0, 8)]).toEqual([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
    expect([new DataView(png.buffer).getUint32(16), new DataView(png.buffer).getUint32(20)]).toEqual([180, 180]);
    expect(logs.at(-1)).toBe('{"route":"icon","status":200}');
  }
  for (const path of ["/icon.ico", "/favicon.png", "/icon.png/x", "/static/icon.png"]) expect((await send(path)).status).toBe(404);
});

it("off switch, host name, size and address limits", async () => {
  const health = "/v1/health";
  expect(JSON.parse((await send(health)).body)).toEqual({ ok: true, version: "0.1.0" });
  const link = await computer().open(who, NAME);
  const PAUSED = "See the <status> note."; // a page for a person, text for a program
  for (const [path, body] of [[link, /^<!doctype html>[^]*is paused\. See the &#60;status&#62; note\./], [`/c/${id}/mcp`, /^The shared gateway is paused\. See the <status> note\.\n$/]] as const)
    expect(await send(path, {}, { PAUSED })).toMatchObject({ status: 503, body: expect.stringMatching(body) });
  expect((await send(link, {}, { BLOCKED: id })).body).toContain("<h1>This computer is blocked</h1>");
  expect((await send(link, {}, { PUBLIC_HOST: "other.test" })).status).toBe(404);
  expect((await go(link, { PUBLIC_HOST: "gateway.test" })).status).toBe(303);
  expect((await call(undefined, id, "x".repeat(64 * 1024 + 1))).status).toBe(413);
  expect((await send("/c/" + id + "/register", { method: "POST" })).status).toBe(404);
  const limited = { SIGNIN_LIMITER: { limit: async () => ({ success: false }) } };
  expect((await send(link, {}, limited)).status).toBe(429);
  const keys: string[] = [];
  const counted = { SIGNIN_LIMITER: { limit: async ({ key }: { key: string }) => ({ success: keys.push(key) < 2 }) } };
  await send(link, {}, counted);
  expect((await send(`/v1/link/${id}`, { headers: { Upgrade: "websocket" } }, counted)).status).toBe(429);
  const from = async (ip: string) => {
    await worker.fetch(new Request(HOST + link, { headers: { "CF-Connecting-IP": ip } }) as Parameters<typeof worker.fetch>[0], { ...env, ...counted } as Env);
    return keys.at(-1);
  };
  // One IPv6 home counts once, however its addresses are written; the next home, and IPv4, apart.
  expect([await from("2001:db8:0:9::1"), await from("2001:db8:0:9:a:b:c:d"), await from("2001:db8:0:a::1"), await from("2001:db8::1"), await from("192.0.2.7")]).toEqual(["2001:db8:0:9", "2001:db8:0:9", "2001:db8:0:a", "2001:db8:0:0", "192.0.2.7"]);
  expect(keys[1]).toMatch(/^link /); // counted apart, so that a link that dials again blocks no sign-in page
  expect((await call(undefined, id)).status).toBe(401);
});

// The link to the computer

type Frame = Record<string, any>;
const bytes = (s: string) => new TextEncoder().encode(s);
/** A made-up computer: its id is the fingerprint of its key. */
async function newComputer() {
  const pair = (await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, true, ["sign", "verify"])) as CryptoKeyPair;
  const raw = (await crypto.subtle.exportKey("raw", pair.publicKey)) as ArrayBuffer;
  id = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", raw)), (x) => x.toString(16).padStart(2, "0")).join("").slice(0, 32);
  const own = id;
  const sign = async (nonce: string, host = "gateway.test", what = "sheepdog-link-1") =>
    b64((await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, pair.privateKey, bytes([what, host, own, nonce].join("\n")))) as ArrayBuffer);
  return { key: b64(raw), sign };
}
/** Dials in as the daemon will. next() gives the frames in order, and the close code as {closed}. */
async function dial() {
  const r = await worker.fetch(new Request(`${HOST}/v1/link/${id}`, { headers: { Upgrade: "websocket", "CF-Connecting-IP": crypto.randomUUID() } }) as Parameters<typeof worker.fetch>[0], env as Env);
  const ws = r.webSocket!;
  const got: Frame[] = [], waiting: ((f: Frame) => void)[] = [];
  let serve: (() => string) | undefined;
  const push = (f: Frame) => {
    if (serve && f.type === "call") ws.send(JSON.stringify({ type: "answer", id: f.id, body: serve() }));
    else if (waiting.length) waiting.shift()!(f);
    else got.push(f);
  };
  ws.addEventListener("message", (e) => push(e.data === "pong" ? { pong: true } : JSON.parse(e.data as string)));
  ws.addEventListener("close", (e) => push({ closed: e.code }));
  ws.accept();
  return { say: (f: Frame | string) => ws.send(typeof f === "string" ? f : JSON.stringify(f)), serve: (body: () => string) => (serve = body), close: () => ws.close(1000), next: () => (got.length ? Promise.resolve(got.shift()!) : new Promise<Frame>((r) => waiting.push(r))) };
}
type Computer = Awaited<ReturnType<typeof newComputer>>;
async function connect(c: Computer) {
  const d = await dial();
  const { nonce } = await d.next();
  d.say({ type: "hello", key: c.key, sig: await c.sign(nonce) });
  return { ...d, welcome: await d.next() };
}
/** A connected computer with one signed-in assistant. */
async function linked() {
  const c = await newComputer();
  const t = await signIn();
  return { c, t, d: await connect(c) };
}
const rpc = (method: string, params?: Frame) => JSON.stringify({ jsonrpc: "2.0", id: 7, method, params });
const ask = (t: Tokens, name = "status") => call(t.access_token, id, rpc("tools/call", { name }));
const AWAY = "is not reachable. It may be asleep.";
const SILENT = '"Your computer did not answer."';
/** Lets the ten seconds of a waiting call pass. */
const giveUp = () => runInDurableObject(computer(), () => vi.advanceTimersByTime(10_000));
const keys = () => runInDurableObject(computer(), (_, s) => [...s.storage.kv.list()].map(([k]) => k));
const kept = () => runInDurableObject(computer(), (_, s) => JSON.stringify([...s.storage.kv.list()]));

each("lets in only the computer whose key the address names, for this gateway and this challenge", async () => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }); // a socket without proof waits here longer than 3 seconds when the machine is busy
  const c = await newComputer();
  const other = { ...(await newComputer()) }; // now id is the other's
  const old = await dial();
  const { nonce: used } = await old.next();
  const wrong: [string, (nonce: string) => Promise<Frame>][] = [
    ["another key", async (n) => ({ key: c.key, sig: await c.sign(n) })],
    ["another gateway", async (n) => ({ key: other.key, sig: await other.sign(n, "evil.test") })],
    ["an old challenge", async () => ({ key: other.key, sig: await other.sign(used) })],
    ["no signature", async () => ({ key: other.key })],
  ];
  for (const [why, hello] of wrong) {
    const d = await dial();
    d.say({ type: "hello", ...(await hello((await d.next()).nonce)) });
    expect(await d.next(), why).toEqual({ closed: 4401 });
  }
  old.say({ do: "open", assistant: who, computer: NAME }); // asking without proof
  expect(await old.next()).toEqual({ closed: 4401 });
  expect(await kept()).toBe("[]");
  expect((await connect(other)).welcome).toEqual({ type: "welcome", connections: [], request: null });
  expect((await send(`/v1/link/${id}`)).status).toBe(426);
});

it("a socket that ends without proof keeps nothing awake", async () => {
  await newComputer();
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  for (const end of [(d: Awaited<ReturnType<typeof dial>>) => d.close(), (d: Awaited<ReturnType<typeof dial>>) => d.say("junk")]) {
    const d = await dial();
    await d.next();
    expect(vi.getTimerCount()).toBe(1);
    end(d);
    await d.next();
    expect(vi.getTimerCount()).toBe(0);
  }
});

it("closes a socket that proves nothing for 3 seconds", async () => {
  await newComputer();
  vi.useFakeTimers({ toFake: ["Date", "setTimeout"] });
  const d = await dial();
  await d.next();
  await runInDurableObject(computer(), () => vi.advanceTimersByTime(3_000));
  expect(await d.next()).toEqual({ closed: 4410 }); // not 4401: the daemon may dial again
});

each("connects over the link: open, sign in, then 'connected', then Disconnect", async () => {
  const d = await connect(await newComputer());
  d.say({ do: "open", id: 1, assistant: who, computer: NAME, tools: [{ name: "private words" }] });
  expect(await kept()).not.toContain("private words"); // of what a daemon says, only the computer's name is kept
  const { link } = await d.next();
  const p = await visit(cookies(await go(link.replace(HOST, ""))));
  const done = await answer(p);
  expect(await d.next()).toEqual({ type: "request", ended: "used" });
  expect(await d.next()).toEqual({ type: "connections", connections: [] }); // what it replaced is gone, and it is not connected yet
  const t = tokens(await exchange(p, done));
  const { type, connections } = await d.next(); // the assistant fetched its token
  expect([type, connections]).toEqual(["connections", [{ id: expect.any(String), assistant: who }]]);
  d.say({ do: "disconnect", id: 2, connection: connections[0].id });
  expect(await d.next()).toEqual({ type: "reply", id: 2, done: true });
  expect((await ask(t)).status).toBe(401);
  d.say({ do: "open", id: 3, assistant: "private words" });
  expect(await d.next()).toEqual({ type: "reply", id: 3, error: "refused" });
});

each("tells Sheepdog when the assistant ends the connection: gives its token back, or uses a code twice", async () => {
  const d = await connect(await newComputer());
  const p = await visit(await press());
  const done = await answer(p);
  await d.next(), await d.next(); // used, and what it replaced
  const t = tokens(await exchange(p, done));
  expect((await d.next()).connections.length).toBe(1);
  await token({ token: t.refresh_token });
  expect(await d.next()).toEqual({ type: "connections", connections: [] });
  const q = await visit(await press());
  const again = await answer(q);
  await d.next(), await d.next();
  await exchange(q, again);
  expect((await d.next()).connections.length).toBe(1);
  expect((await exchange(q, again)).status).toBe(400);
  expect(await d.next()).toEqual({ type: "connections", connections: [] });
});

each("forwards a call unread and forgets it: nothing in storage, logs or errors", async () => {
  const { t, d } = await linked();
  const body = rpc("tools/call", { name: "propose_plan", arguments: { plan: "private words" } });
  const asked = send(`/c/${id}/mcp`, { method: "POST", body, headers: { Authorization: "Bearer " + t.access_token, "MCP-Protocol-Version": "2026-07-28", Cookie: "private=words" } });
  const f = await d.next();
  expect(f).toEqual({ type: "call", id: f.id, connection: d.welcome.connections[0].id, headers: { "mcp-protocol-version": "2026-07-28" }, body });
  d.say({ type: "answer", id: f.id, status: 200, body: '{"answer":"private words"}' });
  const got = await asked;
  expect(got).toMatchObject({ status: 200, body: '{"answer":"private words"}' });
  expect(got.headers.get("Cache-Control")).toBe("no-store");
  expect((await call(t.access_token, id, '{"private words')).body).not.toContain("private");
  const late = ask(t);
  await d.next();
  d.say('{"private words'); // a broken frame, while a call waits
  expect((await late).body).toContain(SILENT);
  expect(await d.next()).toEqual({ closed: 1007 });
  expect(await kept()).not.toMatch(/private[ =]words/);
  for (const l of logs) expect(l).toMatch(LINE);
});

each("answers at once when the computer is away: gone during a call, not there, or silent", async () => {
  const { c, t, d } = await linked();
  const during = ask(t);
  await d.next();
  d.close();
  expect((await during).body).toContain(SILENT); // it was sent, so "not reachable" would be wrong
  // As a tool's result, so that the assistant reads it out; and the connector stays whole.
  expect(JSON.parse((await ask(t)).body).result).toMatchObject({ isError: true, content: [{ type: "text", text: expect.stringContaining(AWAY) }] });
  expect(JSON.parse((await call(t.access_token, id, rpc("initialize"))).body).result.serverInfo.name).toBe("sheepdog");
  const { tools } = JSON.parse((await call(t.access_token, id, rpc("tools/list"))).body).result;
  expect(tools.map((x: Frame) => [x.name, x.annotations.readOnlyHint])).toEqual([["status", true], ["propose_plan", false], ["read_plan", true]]);
  expect(JSON.parse((await call(t.access_token, id, rpc("server/discover"))).body).error.code).toBe(-32601);
  const asleep = await connect(c);
  later(76);
  expect((await ask(t)).body).toContain(AWAY);
  expect(await asleep.next()).toEqual({ closed: 4408 });
});

each("says itself what Sheepdog is and can do, and sends on only calls of the tools it names", async () => {
  const { t, d } = await linked();
  d.serve(() => "from the computer");
  const said = async (method: string, params?: Frame) => (await call(t.access_token, id, rpc(method, params))).body;
  const hello = async (protocolVersion?: string) => JSON.parse(await said("initialize", { protocolVersion })).result;
  expect((await hello("2025-06-18")).protocolVersion).toBe("2025-06-18"); // an assistant may hang up on a version it does not know
  expect((await hello("1999-01-01")).protocolVersion).toBe("2025-11-25");
  expect(JSON.parse(await said("tools/list")).result.tools.map((x: Frame) => x.name)).toEqual(["status", "propose_plan", "read_plan"]);
  expect(JSON.parse(await said("ping")).result).toEqual({});
  for (const name of ["another", "toString", ["status"], ""]) expect(JSON.parse(await said("tools/call", { name })).error.code).toBe(-32602);
  for (const method of ["server/discover", "prompts/list"]) expect(JSON.parse(await said(method)).error.code).toBe(-32601);
  expect(await said("tools/call", { name: "read_plan" })).toBe("from the computer");
});

each("names its icon from protocol 2025-11-25 on, at the configured host, and tells an older one nothing new", async () => {
  const { t } = await linked();
  const hello = async (protocolVersion: string) => (await call(t.access_token, id, rpc("initialize", { protocolVersion }))).body;
  // Word for word: an assistant of an older version gets the answer it got before there was an icon.
  const answer = (version: string, more = "") => `{"jsonrpc":"2.0","id":7,"result":{"protocolVersion":"${version}","capabilities":{"tools":{}},"serverInfo":{"name":"sheepdog","version":"gateway"${more}}}}`;
  const icon = (host: string) => `,"icons":[{"src":"https://${host}/icon.png","mimeType":"image/png","sizes":["180x180"]}]`;
  for (const version of ["2025-06-18", "2025-03-26", "2024-11-05"]) expect(await hello(version)).toBe(answer(version));
  for (const asked of ["2025-11-25", "1999-01-01"]) expect(await hello(asked)).toBe(answer("2025-11-25", icon("gateway.test")));
  // Never the host a request names: the object is set up with another one than it is asked at.
  await runInDurableObject(computer(), (o) => void Object.assign(o, { env: { ...env, PUBLIC_HOST: "configured.test" } }));
  expect(await hello("2025-11-25")).toBe(answer("2025-11-25", icon("configured.test")));
});

each("waits 10 seconds once for a computer that does not answer, then not again before its next ping or frame", async () => {
  const { t, d } = await linked();
  vi.useFakeTimers({ toFake: ["setTimeout"] });
  // The ping comes last: a timeout in the same millisecond as a ping would count as heard. In life they are ten seconds apart.
  for (const sign of [{ do: "connections" }, "ping"]) {
    const asked = ask(t);
    expect((await d.next()).type).toBe("call");
    await giveUp();
    expect((await asked).body).toContain(SILENT);
    expect((await ask(t)).body).toContain(AWAY); // at once, and nothing is sent: the next frame is not a call
    d.say(sign);
    expect((await d.next()).type).not.toBe("call");
  }
  d.serve(() => "{}");
  expect((await ask(t)).body).toBe("{}");
});

each("one slow call does not make a computer away that was heard of meanwhile", async () => {
  const { t, d } = await linked();
  vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
  for (const sign of ["ping", { do: "connections" }]) {
    const slow = ask(t);
    await d.next();
    d.say(sign);
    await d.next();
    await giveUp();
    expect((await slow).body).toContain(SILENT);
    const next = ask(t);
    d.say({ type: "answer", id: (await Promise.race([d.next(), next.then(() => ({ id: "none" }))])).id, body: "{}" });
    expect((await next).body).toBe("{}");
  }
});

each("counts a plan only when it went out, and says when it may have arrived", async () => {
  const { t, d, c } = await linked();
  d.close();
  expect(await d.next()).toEqual({ closed: 1005 });
  for (let i = 0; i < 11; i++) expect((await ask(t, "propose_plan")).body).toContain(AWAY);
  const e = await connect(c);
  const plan = ask(t, "propose_plan");
  await e.next();
  const f = await connect(c); // a newer link takes over while the plan is under way
  expect((await plan).body).toContain("The plan may have arrived: look in Sheepdog before you send it again.");
  f.serve(() => "{}");
  for (let i = 0; i < 9; i++) expect((await ask(t, "propose_plan")).body).toBe("{}");
  expect((await ask(t, "propose_plan")).body).toContain("Too many plans");
});

each("gives each call its own answer, whatever strangers' sockets do meanwhile", async () => {
  const { c, t, d } = await linked();
  const [one, two] = [ask(t), ask(t, "read_plan")];
  const [f, g] = [await d.next(), await d.next()];
  const [junk, gone, forger] = [await dial(), await dial(), await dial()];
  for (const s of [junk, gone, forger]) await s.next();
  junk.say("junk");
  gone.close();
  forger.say({ type: "answer", id: f.id, body: "forged" });
  expect([await junk.next(), await gone.next(), await forger.next()]).toEqual([{ closed: 1007 }, { closed: 1005 }, { closed: 4401 }]);
  const waiting = await dial();
  const { nonce } = await waiting.next();
  d.say({ type: "answer", id: "unknown", body: "nobody's" });
  for (const x of [g, f]) d.say({ type: "answer", id: x.id, status: 500, body: "for " + JSON.parse(x.body).params.name });
  expect([(await one).body, (await two).body, (await one).status]).toEqual(["for status", "for read_plan", 200]);
  await connect(c);
  waiting.say({ type: "hello", key: c.key, sig: await c.sign(nonce) }); // a new link ends the old one, not one that still has to prove itself
  expect((await waiting.next()).type).toBe("welcome");
});

each("closes a link that sends too much: 60 frames a minute that nobody asked for, 128 KB in one", async () => {
  const { c, t, d } = await linked();
  const before = await kept();
  for (let i = 1; i < 60; i++) d.say({ id: i, do: "connections" }); // the first of the 60 was hello
  for (let i = 1; i < 60; i++) expect((await d.next()).id).toBe(i);
  d.say({ id: 60, do: "connections" });
  expect(await d.next()).toEqual({ closed: 4429 });
  expect(await kept()).toBe(before);
  const e = await connect(c);
  e.serve(() => "{}");
  for (let i = 0; i < 3; i++) {
    const x = await signIn(); // a new connection may ask 30 times again
    const many = await Promise.all(Array.from({ length: 25 }, () => ask(x)));
    expect(many.every((r) => r.body === "{}")).toBe(true); // answers are not counted
  }
  e.say(JSON.stringify({ do: "connections", x: "\u{4e2d}".repeat(50_000) })); // 50,000 characters, 150,000 bytes
  let last = await e.next();
  while (last.type) last = await e.next(); // what the sign-ins told it
  expect(last).toEqual({ closed: 1007 });
});

each("sleeps while idle, keeps the computer present by its pings, and wakes for a call on the same socket", async () => {
  later(-140); // connected 140 seconds ago
  const { t, d } = await linked();
  vi.useRealTimers();
  await runInDurableObject(computer(), (o) => void ((o as unknown as Frame).awake = true));
  await evictDurableObject(computer(), { webSockets: "hibernate" }); // hangs if a timer still runs
  d.say("ping"); // the runtime answers and stamps this one with its own clock
  expect(await d.next()).toEqual({ pong: true });
  const asked = ask(t);
  const f = await d.next();
  expect(await runInDurableObject(computer(), (o) => (o as unknown as Frame).awake)).toBeUndefined();
  d.say({ type: "answer", id: f.id, status: 401, body: "{}" });
  expect((await asked).status).toBe(401);
  await evictDurableObject(computer(), { webSockets: "hibernate" }); // and may sleep again
});

each("a newer link of the same computer replaces the older", async () => {
  const { c, t, d } = await linked();
  const gone = await dial();
  const held = hold("verify");
  gone.say({ type: "hello", key: c.key, sig: await c.sign((await gone.next()).nonce) });
  await vi.waitFor(() => expect(crypto.subtle.verify).toHaveBeenCalled()); // not held.reached: what follows would run as the object, which may not touch this socket
  gone.close(); // while its proof is checked: it replaces nothing
  expect(await gone.next()).toEqual({ closed: 1005 });
  await held.release();
  const still = ask(t);
  d.say({ type: "answer", id: (await d.next()).id, body: "still here" });
  expect((await still).body).toBe("still here");
  const newer = await connect(c);
  expect(await d.next()).toEqual({ closed: 4409 });
  const asked = ask(t);
  newer.say({ type: "answer", id: (await newer.next()).id, status: 200, body: "{}" });
  expect((await asked).body).toBe("{}");
});

each("limits each connection: 30 calls a minute, 10 plans an hour, 120 requests a minute, 32 KB out; and blocks by id", async () => {
  const { t, d } = await linked();
  let answers = "{}";
  d.serve(() => answers);
  // All at the same moment, so that the counting is tested too.
  const passed = async (times: number, one: () => Promise<Answer>) => (await Promise.all(Array.from({ length: times }, one))).filter((r) => r.body === answers).length;
  expect(await passed(12, () => ask(t, "propose_plan"))).toBe(10);
  await evictDurableObject(computer(), { webSockets: "hibernate" }); // the counts survive
  expect((await ask(t, "propose_plan")).body).toContain("Too many plans");
  expect(await passed(20, () => ask(t))).toBe(17); // 13 calls came before
  later(61);
  expect(await passed(2, () => ask(t))).toBe(2);
  expect(await passed(1, () => ask(t, "propose_plan"))).toBe(0);
  const lists = await Promise.all(Array.from({ length: 125 }, () => call(t.access_token, id, rpc("tools/list"))));
  expect(lists.filter((r) => JSON.parse(r.body).result).length).toBe(117);
  const second = await signIn(); // a new connection has its own counts
  expect(await passed(1, () => ask(second))).toBe(1);
  answers = "x".repeat(MAX_ANSWER + 1);
  expect((await ask(second)).body).toContain("too long");
  expect((await send(`/c/${id}/mcp`, {}, { BLOCKED: "someone " + id })).status).toBe(403);
});

it("counts a minute from its first call, not from the last one", async () => {
  const { t, d } = await linked();
  d.serve(() => "{}");
  const many = async (n: number) => (await Promise.all(Array.from({ length: n }, () => ask(t)))).filter((r) => r.body === "{}").length;
  later(0); // the clock stands still from here
  expect(await many(1)).toBe(1);
  later(50);
  expect(await many(31)).toBe(29);
  later(11);
  expect(await many(1)).toBe(1);
});

it("counts a call and a request in one row", async () => {
  const { t, d } = await linked();
  d.serve(() => "{}");
  const before = await keys();
  await call(t.access_token, id, rpc("tools/list"));
  await ask(t);
  expect((await keys()).filter((k) => !before.includes(k))).toEqual(["minute:" + d.welcome.connections[0].id]);
});

each("limits token requests to 60 an hour for each connection, says so, and keeps the connection", async () => {
  let t = await signIn(); // the first of the 60
  for (let i = 0; i < 3; i++) expect((await renew(id + ":nobody:x")).status).toBe(400); // not counted: it names no grant
  for (let i = 1; i < 60; i++) t = tokens(await renew(t.refresh_token));
  const r = await renew(t.refresh_token);
  expect([r.status, JSON.parse(r.body).error_description, JSON.parse(logs.at(-1)!).why]).toEqual([429, expect.stringContaining("Wait an hour, then ask again."), "temporarily_unavailable"]);
  expect((await call(t.access_token)).status).toBe(200);
  later(+r.headers.get("Retry-After")! - 30);
  expect((await renew(t.refresh_token)).status).toBe(429);
  later(31);
  expect((await call(tokens(await renew(t.refresh_token)).access_token)).status).toBe(200);
});

it("a connection at its limit of token requests locks out no other assistant, and the person can connect it again", async () => {
  let t = await signIn();
  for (let i = 1; i < 60; i++) t = tokens(await renew(t.refresh_token));
  expect((await renew(t.refresh_token)).status).toBe(429);
  use("grok");
  tokens(await renew((await signIn()).refresh_token));
  use("claude");
  tokens(await renew((await signIn()).refresh_token));
});

it("a refused open is cleaned up too", async () => {
  const d = await connect(await newComputer());
  d.say({ do: "open", assistant: "nobody", computer: NAME });
  expect((await d.next()).error).toBe("refused");
  expect(await kept()).toContain("opens");
  later(86_401);
  expect(await runDurableObjectAlarm(computer())).toBe(true);
  expect(await kept()).toBe("[]");
});

it("limits opened sign-ins to 10 in 15 minutes for each computer, and the last one still works", async () => {
  const d = await connect(await newComputer());
  const open = async () => (d.say({ do: "open", assistant: who, computer: NAME }), await d.next());
  let link = "";
  for (let i = 0; i < 10; i++) link = (await open()).link as string;
  expect(await open()).toEqual({ type: "reply", error: "too many" });
  expect((await go(new URL(link).pathname)).status).toBe(303);
  later(15 * 60 + 1);
  expect((await open()).link).toContain("/start/");
});

each("a press that another website sent shows our page first, and uses nothing up", async () => {
  const link = await computer().open(who, NAME);
  const r = await send(link, { method: "POST", headers: { "Sec-Fetch-Site": "cross-site" } });
  expect([r.status, cookies(r), r.headers.get("Location"), r.body.includes("Did someone else send you this link? Close this page.")]).toEqual([200, [], null, true]);
  const own = await send(link, { method: "POST", headers: { "Sec-Fetch-Site": "same-origin" } });
  expect(cookies(own).length).toBe(1);
});

each("another browser is told to open Sheepdog's link there, changes nothing, and can then sign in", async () => {
  const p = await visit(await press());
  const other = await visit([]);
  expect([other.status, other.html]).toEqual([403, expect.stringContaining("Start again in Sheepdog, and open its link here, in the browser where you are signed in")]);
  for (const decision of ["allow", "no"]) expect((await answer({ ...p, jar: [] }, decision)).body).toContain(REFUSED.browser);
  expect((await answer(p)).status).toBe(302); // the first browser's sign-in still stands
  const here = await visit(await press()); // the link opened in the other browser
  tokens(await exchange(here, await answer(here)));
});

it("a request that an older version ended for a reason we no longer have says how to start", async () => {
  const jar = await press();
  await runInDurableObject(computer(), (_, s) => {
    const r = s.storage.kv.get("open") as { v: object };
    s.storage.kv.put("open", { ...r, v: { ...r.v, ended: "two" } });
  });
  expect((await visit(jar)).html).toContain(REFUSED.none);
});

each("Not this one ends the request, and a daemon that dials again learns how things stand", async () => {
  const c = await newComputer();
  const p = await visit(await press());
  const d = await connect(c);
  expect(d.welcome.request).toEqual({});
  expect((await answer(p, "no")).status).toBe(302);
  expect(await d.next()).toEqual({ type: "request", ended: "declined" });
  expect((await connect(c)).welcome.request).toEqual({ ended: "declined" });
  expect((await visit([])).html).toContain(REFUSED.declined);
});

// Files

const FILE = "private file \0 content";
type Dialed = Awaited<ReturnType<typeof connect>>;
/** What curl -T sends, or with length null what a pipe sends. */
function put(path: string, body: BodyInit, length: number | string | null = typeof body === "string" ? body.length : null, over: Partial<Env> = {}) {
  return send(path, { method: "PUT", body, headers: length === null ? {} : { "Content-Length": String(length) } }, over);
}
/** One link for each size, as the daemon asks for them. */
async function fileLinks(d: Dialed, ...sizes: unknown[]): Promise<string[]> {
  d.say({ do: "files", id: "l", sizes });
  const { links } = await d.next();
  secrets.push(...links.map((l: string) => l.split("/")[5]));
  return links.map((l: string) => l.replace(HOST, ""));
}
/** The daemon comes for the file it was offered. */
async function take(c: Computer, nonce: string, over: Record<string, string> = {}, which = id) {
  const headers = { "CF-Connecting-IP": crypto.randomUUID(), "Sheepdog-Key": c.key, "Sheepdog-Signature": await c.sign(nonce, "gateway.test", "sheepdog-file-1"), ...over };
  return worker.fetch(new Request(`${HOST}/v1/file/${which}/${nonce}`, { headers }) as Parameters<typeof worker.fetch>[0], env as Env);
}
const read = async (r: Response) => new TextDecoder().decode(await r.arrayBuffer());
const done = (d: Dialed, f: Frame, status = 200, body = "stored") => d.say({ type: "answer", id: f.id, status, body });
const filed = linked;

it("passes a file on to the computer that comes for it with its key, and keeps nothing of it", async () => {
  const { c, d } = await filed();
  const before = await keys();
  const [link] = await fileLinks(d, FILE.length);
  expect(link).toMatch(new RegExp(`^/u/${id}/[0-9a-f]{64}$`));
  const sending = put(link, FILE);
  const f = await d.next();
  expect(f).toEqual({ type: "file", id: f.id, link: expect.stringMatching(/^[0-9a-f]{64}$/), nonce: expect.any(String) });
  expect(link).not.toContain(f.link); // its hash: a computer's log or a stolen frame gives no link away
  const r = await take(c, f.nonce);
  expect([r.status, r.headers.get("Cache-Control")]).toEqual([200, "no-store, no-transform"]);
  expect(await read(r)).toBe(FILE);
  done(d, f);
  expect(await sending).toMatchObject({ status: 200, body: "stored\n" });
  const stored = await kept();
  for (const s of ["private", link.split("/")[3], f.nonce, f.link]) expect(stored).not.toContain(s);
  expect((await keys()).filter((k) => !before.includes(k))).toEqual(["links", "sent"]);
  for (const l of logs) expect(l).toMatch(LINE);
  expect(logs.filter((l) => l.includes('"file"') || l.includes('"take"')).length).toBe(2);
});

it("a link works once, for 15 minutes, at its own computer, and cannot be guessed", async () => {
  const { d } = await filed();
  const [link, late] = await fileLinks(d, FILE.length, FILE.length);
  const guess = `/u/${id}/${"0".repeat(64)}`;
  expect((await put(guess, FILE)).status).toBe(410);
  const mine = id;
  const other = await filed();
  expect((await put(link.replace(mine, id), FILE)).status).toBe(410); // the other computer's object does not know it
  id = mine;
  const first = put(link, FILE);
  const f = await d.next();
  done(d, f, 409, "The plan has started.");
  expect(await first).toMatchObject({ status: 409, body: "The plan has started.\n" }); // refused unread
  expect((await put(link, FILE)).status).toBe(410);
  later(15 * 60 + 1);
  expect((await put(late, FILE)).status).toBe(410);
  other.d.close();
});

it("of two sends at once one goes, on one link or on two, and the other link still works", async () => {
  const { c, d } = await filed();
  const [link, next] = await fileLinks(d, FILE.length, FILE.length);
  const [a, b] = [put(link, FILE), put(link, FILE)];
  const f = await d.next();
  const third = await put(next, FILE);
  expect([third.status, third.body]).toEqual([429, expect.stringContaining("the link still works")]);
  await read(await take(c, f.nonce));
  done(d, f);
  const both = (await Promise.all([a, b])).map((r) => r.status);
  expect(both.filter((s) => s === 200).length).toBe(1);
  expect(both.filter((s) => s === 410 || s === 429).length).toBe(1);
  const again = put(next, FILE);
  done(d, await d.next());
  expect((await again).status).toBe(200);
});

it("refuses a wrong or missing length before it reads or tells anyone, and a wrong one uses the link up", async () => {
  const { d } = await filed();
  const [link] = await fileLinks(d, FILE.length);
  let reads = 0;
  const unread = () => new ReadableStream({ pull: () => void reads++ }, { highWaterMark: 0 });
  const stream = (length: string | null) => put(link, unread(), length);
  expect((await stream(null)).status).toBe(411); // chunked
  expect((await stream("many")).status).toBe(411);
  expect((await stream("-1")).status).toBe(411);
  expect((await stream(String(20 * 1024 * 1024 + 1))).status).toBe(413);
  expect(reads).toBe(0);
  expect(await keys()).toContainEqual(expect.stringMatching(/^file:/));
  expect((await stream(String(FILE.length + 1))).status).toBe(400);
  expect((await put(link, FILE)).status).toBe(410);
  for (const sizes of [undefined, "5", [0], [-1], [1.5], ["5"], [20 * 1024 * 1024 + 1], Array(11).fill(5)]) {
    d.say({ do: "files", id: 9, sizes });
    expect(await d.next(), String(sizes)).toEqual({ type: "reply", id: 9, error: "refused" }); // and nobody was told of the sends above
  }
});

it("gives the file to nobody else, and to the computer once", async () => {
  const { c, d } = await filed();
  const [link] = await fileLinks(d, FILE.length);
  const mine = id;
  const thief = await newComputer();
  id = mine;
  const sending = put(link, FILE);
  const f = await d.next();
  const wrong: [string, Promise<Response>][] = [
    ["another key", take(thief, f.nonce)],
    ["no key", take(c, f.nonce, { "Sheepdog-Key": "", "Sheepdog-Signature": "" })],
    ["the proof for the link", take(c, f.nonce, { "Sheepdog-Signature": await c.sign(f.nonce) })],
    ["for another gateway", take(c, f.nonce, { "Sheepdog-Signature": await c.sign(f.nonce, "evil.test", "sheepdog-file-1") })],
    ["another offer", take(c, crypto.randomUUID())],
  ];
  for (const [why, r] of wrong) expect((await r).status, why).toBe(404);
  const proof = { "Sheepdog-Signature": await c.sign(f.nonce, "gateway.test", "sheepdog-file-1") };
  const two = await Promise.all([take(c, f.nonce, proof), take(c, f.nonce, proof)]);
  expect(two.map((r) => r.status).sort()).toEqual([200, 404]);
  for (const r of two) await read(r);
  expect((await take(c, f.nonce, proof)).status).toBe(404);
  done(d, f);
  expect((await sending).status).toBe(200);
  expect((await take(c, f.nonce, proof)).status).toBe(404); // over
});

it("ends a file that is slow after 2 minutes, one nobody comes for after 10 seconds, and then sleeps", async () => {
  const { c, d } = await filed();
  const [slow, unwanted] = await fileLinks(d, FILE.length, FILE.length);
  vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
  const pass = (ms: number) => runInDurableObject(computer(), () => vi.advanceTimersByTime(ms));
  const { readable, writable } = new TransformStream<Uint8Array, Uint8Array>();
  const sending = put(slow, readable, FILE.length);
  const f = await d.next();
  const r = await take(c, f.nonce);
  const w = writable.getWriter();
  w.write(bytes(FILE.slice(0, 5))).catch(() => {});
  const got = read(r).then(() => "whole", () => "broken");
  await pass(10_000);
  let over = false;
  void sending.then(() => (over = true));
  await pass(109_000);
  expect(over).toBe(false);
  await pass(1_000);
  expect((await sending).status).toBe(504);
  expect(await got).toBe("broken");
  expect(vi.getTimerCount()).toBe(0); // nothing keeps the object awake
  d.say({ do: "connections", id: 1 }); // heard of again
  await d.next();
  const other = put(unwanted, FILE);
  await d.next();
  await pass(10_000);
  expect((await other).status).toBe(504);
  expect(vi.getTimerCount()).toBe(0);
});

it("a file that breaks off reaches the computer broken, its link is used up, and the next one goes", async () => {
  const { c, d } = await filed();
  const [link, next] = await fileLinks(d, FILE.length, FILE.length);
  let n = 0;
  const half = new ReadableStream({ pull: (k) => (n++ ? k.error(new Error("gone")) : k.enqueue(bytes(FILE.slice(0, 5)))) }, { highWaterMark: 0 });
  const sending = put(link, half, FILE.length);
  const f = await d.next();
  const r = await take(c, f.nonce);
  await expect(read(r)).rejects.toThrow();
  done(d, f, 422, "not whole");
  expect((await sending).status).toBe(422);
  expect((await put(link, FILE)).status).toBe(410);
  const again = put(next, FILE);
  done(d, await d.next());
  expect((await again).status).toBe(200);
});

it("a computer that is away uses no link up; one that goes away during a file ends it at once", async () => {
  const { c, d } = await filed();
  const [link] = await fileLinks(d, FILE.length);
  d.close();
  await vi.waitFor(async () => expect((await put(link, FILE)).status).toBe(503));
  const back = await connect(c);
  const sending = put(link, FILE);
  await back.next();
  back.close();
  expect((await sending).status).toBe(504);
});

it("takes 200 MB a day for one computer, also after the object was evicted, and 60 wishes for links an hour", async () => {
  const { c, d } = await filed();
  const size = 20 * 1024 * 1024;
  const [refused, all, [over]] = [await fileLinks(d, ...Array(10).fill(size)), await fileLinks(d, ...Array(10).fill(size)), await fileLinks(d, FILE.length)];
  const nothing = () => new ReadableStream({}, { highWaterMark: 0 });
  for (const link of [...refused, ...all]) {
    const sending = put(link, nothing(), size);
    const f = await d.next();
    if (all.includes(link)) expect((await take(c, f.nonce)).status).toBe(200); // counted when the computer comes, whatever arrives
    done(d, f, 409, "no"); // costs nothing
    expect((await sending).status).toBe(409);
  }
  await evictDurableObject(computer());
  const full = await put(over, FILE);
  expect([full.status, full.body]).toEqual([429, expect.stringContaining("200 MB")]);
  for (let i = 3; i < 60; i++) await runInDurableObject(computer(), (o) => (o as unknown as { fileLinks(s: number[], h: string): Promise<unknown> }).fileLinks([1], "gateway.test"));
  d.say({ do: "files", id: 3, sizes: [1] });
  expect(await d.next()).toEqual({ type: "reply", id: 3, error: "too many" });
  later(86_400 + 1);
  const next = await connect(c); // the old link was silent for a day
  const [link] = await fileLinks(next, FILE.length);
  const sending = put(link, FILE);
  done(next, await next.next());
  expect((await sending).status).toBe(200);
});

it("PAUSED_FILES stops files and nothing else; BLOCKED and the address limit hold for them too", async () => {
  const { c, t, d } = await linked();
  const [link] = await fileLinks(d, FILE.length);
  const PAUSED_FILES = "See the note.";
  expect(await put(link, FILE, FILE.length, { PAUSED_FILES })).toMatchObject({ status: 503, body: expect.stringContaining("The person can add them to the plan in Sheepdog. See the note.") });
  const r = await send(`/v1/file/${id}/${crypto.randomUUID()}`, {}, { PAUSED_FILES });
  expect(r.status).toBe(503);
  await runInDurableObject(computer(), async (o) => {
    const x = o as unknown as { env: Env; fileLinks(s: number[], h: string): Promise<unknown> };
    const was = x.env;
    x.env = { ...was, PAUSED_FILES };
    expect(await x.fileLinks([5], "gateway.test")).toEqual({ error: "paused" });
    x.env = was;
  });
  d.serve(() => "fine");
  expect((await call(t.access_token, id, rpc("tools/call", { name: "propose_plan" }))).body).toBe("fine");
  expect((await put(link, FILE, FILE.length, { BLOCKED: id })).status).toBe(403);
  const asked: string[] = [];
  const SIGNIN_LIMITER = { limit: async ({ key }: { key: string }) => ({ success: asked.push(key) < 1 }) };
  expect((await put(link, FILE, FILE.length, { SIGNIN_LIMITER })).status).toBe(429);
  expect(asked[0]).toMatch(new RegExp(`^file ${id} `));
  expect((await send(link)).status).toBe(405); // a preview uses nothing up
  const sending = put(link, FILE);
  const f = await d.next();
  await read(await take(c, f.nonce));
  done(d, f);
  expect((await sending).status).toBe(200);
});

it("gives links only to a computer that has an assistant connected", async () => {
  const c = await newComputer();
  const d = await connect(c);
  d.say({ do: "files", id: 1, sizes: [5] });
  expect(await d.next()).toEqual({ type: "reply", id: 1, error: "refused" });
  expect(await keys()).toEqual([]);
});
