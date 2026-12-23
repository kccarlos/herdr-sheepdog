// One Durable Object per computer: its open request, its sign-in server and
// its connections. Everything that must happen once is decided here, in one
// place, between a read and a write with no await between them.
import { DurableObject } from "cloudflare:workers";
import { AuthorizationError, CimdFetchError, OAuthAuthorizationServer, OAuthResourceServer } from "@cloudflare/workers-oauth-provider";
import { Link, MAX_ANSWER } from "./link";
import { addressPage, allowPage, refuse, SIGN_IN, startPage, type Refusal, type Step } from "./pages";
import { Store } from "./store";
import TOOLS from "./tools.json";

export interface Env {
  COMPUTER: DurableObjectNamespace<Computer>;
  SIGNIN_LIMITER?: RateLimit;
  PUBLIC_HOST?: string;
  PAUSED?: string;
  BLOCKED?: string;
}

export type Assistant = "claude" | "grok" | "muse";
interface Known {
  name: string;
  /** The only pairs of client and callback a sign-in may use. The client is the vendor's own document, which lists the callback, or MUSE_ID. */
  ways: [client: string, callback: string][];
  /** Its install link, or, without one, what the person does with the address. */
  add: (name: string, address: string) => string | Step[];
}
/**
 * The Client ID a person types into Muse's form. Everyone knows it, like a client document's address: it is no secret and
 * proves nothing. A constant, so registration stays closed and nothing is stored. Meta does not publish the callback: Muse
 * showed it once (2026-12-22), and nothing tells us if Meta gives it up.
 */
const MUSE_ID = "sheepdog";
const MUSE_BACK = "https://agent.meta.ai/api/hatch/oauth/callback";
const MUSE_CLIENT = { clientId: MUSE_ID, redirectUris: [MUSE_BACK], grantTypes: ["authorization_code", "refresh_token"], responseTypes: ["code"], tokenEndpointAuthMethod: "none" };
/** Typed by hand, so spaces around it and capitals do not matter. */
const known = (client: string | null) => (client?.trim().toLowerCase() === MUSE_ID ? MUSE_ID : client);
/**
 * The assistants we know. When a vendor moves its document or its callback,
 * sign-ins are refused with words that say so until the pair is changed here.
 * Their localhost callbacks are left out: those belong to programs on a computer.
 */
const ASSISTANTS: Record<Assistant, Known> = {
  claude: {
    name: "Claude",
    ways: [["https://claude.ai/oauth/mcp-oauth-client-metadata", "https://claude.ai/api/mcp/auth_callback"]],
    add: (name, address) =>
      "https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=" + encodeURIComponent(name) + "&connectorUrl=" + encodeURIComponent(address),
  },
  grok: {
    name: "Grok",
    // Seen: grok.com, for Grok Bot on the web too, comes back to its own callback. Not seen: the Grok Bot app. 0019, "Grok and Muse".
    ways: [
      ["https://cursor.com/oauth/mcp-client.json", "https://www.cursor.com/bot/mcp/oauth/callback"],
      ["https://cursor.com/oauth/mcp-client.json", "https://www.cursor.com/agents/mcp/oauth/callback"],
      ["https://cursor.com/oauth/mcp-client.json", "https://grok.com/connectors-oauth-exchange-code/"],
      ["https://grok.com/oauth/mcp-client.json", "https://grok.com/connectors-oauth-exchange-code/"],
    ],
    add: (_, address) => [
      ["Copy this address. One press selects all of it.", address],
      ["On grok.com, no app needed: open settings, Connect Apps, and at the bottom Add a custom connector. Type Sheepdog as the Name, paste the address in Server URL and press Add MCP.\nIn the Grok Bot app: Connect apps, Add a custom connector, the Name, Remote HTTPS, then the address. It may sign in through www.cursor.com."],
      SIGN_IN,
    ],
  },
  muse: {
    name: "Muse",
    // Seen: a connector made in a chat asks for a Client ID and names the second callback. Not seen: Meta's own document in use.
    ways: [
      ["https://muse.ai/oauth/client.json", "https://muse.ai/api/hatch/oauth/callback"],
      [MUSE_ID, MUSE_BACK],
    ],
    add: (_, address) => [
      ["Copy this and send it to Muse. One press selects all of it.", `Create a custom connector for the remote MCP server at ${address}, with OAuth.`],
      ["On the card in the chat press Connect, then Continue."],
      ["Copy this into Client ID and press Add.", MUSE_ID],
      SIGN_IN,
      [`When Muse asks to share information with ${new URL(address).host}, press Always allow this site. Otherwise it asks each time, and its own later checks wait for you. This allows the whole site with its subdomains, not only Sheepdog's address.`],
    ],
  },
};
/** Where this sign-in goes back to, if its client and callback are a pair of this assistant. */
const callbackOf = (a: Assistant, asked: URLSearchParams) =>
  ASSISTANTS[a].ways.find(([client, callback]) => client === known(asked.get("client_id")) && callback === asked.get("redirect_uri"))?.[1];

/** The one open request. It holds hashes, never the link or the cookie. */
interface Opening {
  id: string;
  assistant: Assistant;
  computer: string;
  link?: string;
  cookie?: string;
  /** The person pressed "Signing in somewhere else": a browser without the cookie is shown a number. */
  numbers?: boolean;
  /** Numbers typed in Sheepdog that were wrong. */
  wrong?: number;
  /** The one page that waits for its number. Only the same browser, with the same address, may load it again. */
  waiting?: { handle: string; browser: string; challenge: string; number: string; allowed: boolean };
  ended?: Refusal;
}

export interface Connection {
  id: string;
  assistant: Assistant;
  computer: string;
  since: number;
}

const OPEN_SECONDS = 15 * 60;
const DAY = 86_400;
const UNUSED_SECONDS = 90 * DAY;
const PAGES_PER_DAY = 10;
const NUMBERS_PER_REQUEST = 3;
/** For one connection, which needs about one an hour. */
const TOKENS_PER_HOUR = 60;
/** For one computer: one for each press of Continue. */
const OPENS_PER_REQUEST = 10;

const seconds = () => Date.now() / 1000;
const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
const secret = () => hex(crypto.getRandomValues(new Uint8Array(32)));
const sha = async (s: string) => hex(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s))));

export class Computer extends DurableObject<Env> {
  private store = new Store(this.ctx.storage.kv);
  private last: Promise<unknown> = Promise.resolve();

  constructor(ctx: DurableObjectState, env: Env) {
    super(ctx, env);
    // The library warns with each error, and with the client's address, where a stranger can put any text.
    console.warn = () => {};
  }

  private link = new Link(
    this.ctx,
    async () => ({ connections: await this.connections(), request: this.request() }),
    (m, host) => this.asked(m, host),
  );

  webSocketMessage(ws: WebSocket, raw: string | ArrayBuffer) {
    return this.link.message(ws, raw);
  }
  webSocketClose(ws: WebSocket) {
    this.link.drop(ws);
  }
  webSocketError(ws: WebSocket) {
    this.link.drop(ws);
  }

  // For the daemon.

  private async asked(m: Record<string, unknown>, host: string): Promise<Record<string, unknown>> {
    if (m.do === "open") {
      await this.cleanUpLater(); // first: also a refused one leaves its count
      if (!this.store.within("opens", OPENS_PER_REQUEST, OPEN_SECONDS)) return { error: "too many" };
      const path = await this.open(String(m.assistant) as Assistant, String(m.computer ?? ""));
      return { link: `https://${host}${path}` };
    }
    if (m.do === "disconnect") return { done: await this.disconnect(String(m.connection)) };
    if (m.do === "connections") return { connections: await this.connections() };
    if (m.do === "numbers") return { done: this.allowNumbers() };
    if (m.do === "number") return { result: this.typeNumber(String(m.number ?? "").replace(/\s/g, "")) };
    return { error: "unknown" };
  }

  /** The request as Sheepdog may show it. The number is not in it: the person must read it from their own page. */
  private request() {
    const o = this.store.row("open")?.v as Opening | undefined;
    return o ? { waiting: !!o.waiting && !o.waiting.allowed, ended: o.ended } : null;
  }

  private allowNumbers(): boolean {
    const o = this.opening();
    if (o && !o.numbers) this.save({ ...o, numbers: true });
    return !!o;
  }

  /** The number the person typed in Sheepdog. Three wrong ones end the request. */
  private typeNumber(typed: string): "allowed" | "wrong" | "ended" | "nothing waits" | "empty" {
    const o = this.opening();
    if (!o) return "ended";
    if (!o.waiting) return "nothing waits";
    if (!typed) return "empty";
    if (typed === o.waiting.number) {
      this.save({ ...o, waiting: { ...o.waiting, allowed: true } });
      return "allowed";
    }
    const wrong = (o.wrong ?? 0) + 1;
    if (wrong >= NUMBERS_PER_REQUEST) return this.end(o, "number"), "ended";
    this.save({ ...o, wrong });
    return "wrong";
  }

  private async tellConnections() {
    this.link.tell({ type: "connections", connections: await this.connections() });
  }

  /** Opens a request, replacing any other, and returns the path of its one-time link. */
  async open(assistant: Assistant, computer: string): Promise<string> {
    if (!Object.hasOwn(ASSISTANTS, assistant) || !computer.trim() || computer.length > 60 || !computer.isWellFormed()) throw new TypeError("unknown assistant or bad name");
    const key = secret();
    const o: Opening = { id: secret(), assistant, computer, link: await sha(key) };
    this.store.put("open", o, seconds() + OPEN_SECONDS);
    await this.cleanUpLater();
    return `/start/${this.ctx.id.name}/${key}`;
  }

  async connections(): Promise<Connection[]> {
    // A code nobody came back for has no expiry yet: that is not a connection.
    return (await this.grants()).items.filter((g) => g.expiresAt).map((g) => ({ ...(g.metadata as Omit<Connection, "since">), since: g.createdAt }));
  }

  /** Revokes a connection's tokens. The daemon has already cut it on its side. */
  async disconnect(connection: string): Promise<boolean> {
    return this.inLine(async () => {
      const { oauth, items } = await this.grants();
      const grant = items.find((g) => (g.metadata as Connection).id === connection);
      // Remembered, so that Disconnect does not undo the block for a new sign-in.
      if (grant && this.isBlocked(connection)) this.store.put("blocked:" + (grant.metadata as Connection).assistant, connection, seconds() + UNUSED_SECONDS);
      if (grant) await oauth.revokeGrant(grant.id, this.ctx.id.name!);
      return !!grant;
    });
  }

  private isBlocked(connection: unknown): boolean {
    return typeof connection === "string" && !!this.env.BLOCKED?.includes(connection);
  }

  /** Whether this assistant's connection is blocked here: signing in again would only give it a new id. */
  private async blocked(assistant: Assistant): Promise<boolean> {
    const mine = (await this.grants()).items.map((g) => g.metadata as Connection).filter((c) => c.assistant === assistant);
    return mine.some((c) => this.isBlocked(c.id)) || this.isBlocked(this.store.row("blocked:" + assistant)?.v);
  }

  private async grants() {
    const oauth = this.auth("https://gateway.invalid").getOAuthApi(this.library());
    return { oauth, items: (await oauth.listUserGrants(this.ctx.id.name!)).items };
  }

  private async cleanUpLater() {
    if ((await this.ctx.storage.getAlarm()) === null) await this.ctx.storage.setAlarm(Date.now() + DAY * 1000);
  }

  /** Once a day: forget what expired. A computer unused for 90 days has nothing left and disappears. */
  async alarm() {
    if (this.store.sweep() > 0) await this.ctx.storage.setAlarm(Date.now() + DAY * 1000);
    else await this.ctx.storage.deleteAll();
  }

  // For the Worker.

  async fetch(req: Request): Promise<Response> {
    const url = new URL(req.url);
    const id = this.ctx.id.name!;
    if (url.pathname.startsWith("/start/")) return this.start(req, url);
    if (url.pathname.startsWith("/v1/link/")) return this.link.accept(url.host);
    const auth = this.auth(url.origin);
    const env = this.library();
    if (url.pathname === `/c/${id}/authorize`) {
      try {
        return await (req.method === "POST" ? this.decide(req, auth) : this.ask(req, auth));
      } catch (e) {
        if (e instanceof AuthorizationError) return refuse(this.opening()?.waiting ? "again" : "invalid");
        if (e instanceof CimdFetchError) return refuse("unreadable");
        throw e;
      }
    }
    if (url.pathname === `/c/${id}/oauth/token`) {
      // Before the line and before the library, which would fetch and keep any
      // client's document: a stranger may neither hold the line up nor fill storage.
      const form = await req.clone().formData().catch(() => null);
      const grant = form && this.namesGrant(form);
      if (!grant) return Response.json({ error: "invalid_grant" }, { status: 400 });
      // Each connection for itself: one that loops locks out no other, and not the person who connects again.
      if (!this.store.within("tokens:" + grant, TOKENS_PER_HOUR, 3600)) {
        const wait = Math.ceil(this.store.row("tokens:" + grant)!.exp - seconds());
        return Response.json({ error: "temporarily_unavailable", error_description: "Too many sign-in requests for this connection. Wait an hour, then ask again. Nothing was disconnected." }, { status: 429, headers: { "Retry-After": String(wait) } });
      }
      return this.inLine(async () => {
        const res = await auth.fetch(req, env, this.context());
        // The assistant came back for its token: only now is it connected. Or it gave one back, or used a code twice, which ends the connection.
        if (form.get("grant_type") !== "refresh_token") await this.tellConnections();
        return res;
      });
    }
    if (url.pathname === `/c/${id}/mcp` || url.pathname.startsWith("/.well-known/oauth-protected-resource/")) {
      const issuer = `${url.origin}/c/${id}`;
      return new OAuthResourceServer<Env, Who>({
        resourceMetadata: { resource: issuer + "/mcp", authorization_servers: [issuer], resource_name: "Sheepdog" },
        validateToken: () => (r, token) => auth.validateToken(r, token, env),
        handler: { fetch: (r, _e, ctx) => this.mcp(r, ctx.props) },
      }).fetch(req, this.env, this.context());
    }
    return auth.fetch(req, env, this.context());
  }

  /** One call of an assistant: counted, forwarded, forgotten. */
  private async mcp(req: Request, who: Who): Promise<Response> {
    if (req.method !== "POST") return new Response(null, { status: 405, headers: { Allow: "POST" } });
    if (this.isBlocked(who.connection)) return new Response("This connection is blocked.\n", { status: 403 });
    const body = await req.text();
    const m = parse(body);
    if (!m) return Response.json({ jsonrpc: "2.0", id: null, error: { code: -32600, message: "Invalid request" } }, { status: 400 });
    if (m.id === undefined) return new Response(null, { status: 202 }); // a notice; nothing waits for it
    const tool = m.method === "tools/call" && TOOLS.find((t) => t.name === m.params?.name)?.name;
    const within = (what: string, limit: number, per: number) => this.store.within(`${what}:${who.connection}`, limit, per);
    if (!within("requests", 120, 60) || (tool && !within("calls", 30, 60))) return say(m, "Too many questions in a short time. Wait a minute and ask again.");
    // Ours, so that every assistant gets the same words, whatever answers at the other end.
    if (m.method === "initialize") return result(m, { protocolVersion: VERSIONS.find((v) => v === m.params?.protocolVersion) ?? VERSIONS[0], capabilities: { tools: {} }, serverInfo: { name: "sheepdog", version: "gateway" } });
    if (m.method === "tools/list") return result(m, { tools: TOOLS });
    if (m.method === "ping") return result(m, {});
    if (!tool) return fail(m, m.method === "tools/call" ? -32602 : -32601, "Sheepdog does not have this.");
    const plan = tool === "propose_plan";
    if (plan && this.store.full("plans:" + who.connection, 10)) return say(m, "Too many plans in an hour. Wait before you send another one.");
    const headers = Object.fromEntries([...req.headers].filter(([k]) => k.startsWith("mcp-")));
    const sent = this.link.call({ connection: who.connection, headers, body });
    if (sent && plan) within("plans", 10, 3600); // counted only when it went out, and before anything waits
    const a = await sent;
    if (a && new TextEncoder().encode(a.body).length > MAX_ANSWER) return say(m, "The answer was too long to pass on.");
    if (a) return new Response(a.body, { status: a.status, headers: { "Content-Type": "application/json", "Cache-Control": "no-store" } });

    if (sent) return say(m, "Your computer did not answer." + (plan ? " The plan may have arrived: look in Sheepdog before you send it again." : ""));
    return say(m, `${who.computer} is not reachable. It may be asleep. Wake it and ask again. If it is awake, open Sheepdog or run \`sheepdog start\`.`);
  }

  /** The grant a code or token names, if it exists and is not blocked, for the client that asks. The library checks the secret in it. */
  private namesGrant(form: FormData): string | null {
    const [id, grant] = String(form.get("code") ?? form.get("refresh_token") ?? form.get("token")).split(":");
    const row = this.store.row(`oauth:grant:${id}:${grant}`);
    if (!row) return null;
    const { clientId, metadata } = JSON.parse(row.v as string) as { clientId: string; metadata?: Connection };
    return clientId === form.get("client_id") && !this.isBlocked(metadata?.id) ? grant : null;
  }

  /**
   * The one-time link. Opening it only shows a page, because chat apps open
   * links to preview them. The press uses it up, gives this browser the
   * cookie and goes on to the assistant, or shows the address to copy; that
   * page is the answer to a press, so this browser may load it again.
   */
  private async start(req: Request, url: URL): Promise<Response> {
    const [link, mine] = [await sha(url.pathname.split("/")[3]), await this.cookie(req)];
    const cookie = secret();
    const hash = await sha(cookie);
    const o = this.opening();
    if (!o) return refuse("link");
    const { name, add } = ASSISTANTS[o.assistant];
    const address = `${url.origin}/c/${this.ctx.id.name}/mcp`;
    const to = add("Sheepdog · " + o.computer, address);
    if (typeof to !== "string" && mine === o.cookie) return addressPage(name, o.computer, to, new Headers());
    if (o.link !== link) return refuse("link");
    // Another website can send the press, but not see our page: the person has to press it here.
    if (req.method !== "POST" || req.headers.get("Sec-Fetch-Site") === "cross-site") return startPage(name, o.computer, typeof to === "string");
    this.save({ ...o, link: undefined, cookie: hash });
    const headers = new Headers({ "Set-Cookie": this.setCookie(cookie), "Cache-Control": "no-store", "Referrer-Policy": "no-referrer" });
    if (typeof to !== "string") return addressPage(name, o.computer, to, headers);
    headers.set("Location", to);
    return new Response(null, { status: 303, headers });
  }

  /** The sign-in page opens. */
  private async ask(req: Request, auth: OAuthAuthorizationServer<Env>): Promise<Response> {
    const first = this.opening();
    if (!first) return refuse(this.whyClosed());
    const callback = callbackOf(first.assistant, new URL(req.url).searchParams);
    const [mine, before] = [await this.cookie(req), await this.cookie(req, "-number")];
    // Refused before anything is fetched, stored or counted.
    if (!callback) return refuse(first.assistant === "muse" && new URL(req.url).searchParams.get("redirect_uri") === MUSE_BACK ? "id" : "client");
    if (mine !== first.cookie && !first.numbers) return refuse("browser");
    if (await this.blocked(first.assistant)) return refuse("blocked");
    const oauth = auth.getOAuthApi(this.library());
    const request = await oauth.parseAuthRequest(req).catch((e) => {
      if (e instanceof AuthorizationError && !e.redirectUri) return null; // the vendor's document no longer lists this callback
      throw e;
    });
    if (request?.redirectUri !== callback) return refuse("client");
    if (!request.codeChallenge) return refuse("invalid"); // the library lets a client that signs its requests leave it out
    const replaces = (await this.connections()).some((c) => c.assistant === first.assistant);
    const consent = await oauth.beginConsent(request);
    const handle = await sha(consent.handle);
    const challenge = request.codeChallenge;
    const page = secret();
    const browser = await sha(page);

    // No await from here to the end: two pages at once are decided one after the other.
    const o = this.opening();
    if (o?.id !== first.id) return refuse(this.whyClosed());
    // The address alone does not make it the same sign-in: an attacker can send his own to the owner.
    if (o.waiting && (o.waiting.browser !== before || o.waiting.challenge !== challenge)) return this.end(o, "two");
    if (mine !== o.cookie) {
      if (!this.store.within("day:number", PAGES_PER_DAY, DAY)) return this.end(o, "pages");
      const last = o.waiting?.number;
      let number;
      do number = String(10 + (crypto.getRandomValues(new Uint32Array(1))[0] % 90));
      while (number === last);
      o.waiting = { handle, browser, challenge, number, allowed: false };
      consent.headers.append("Set-Cookie", this.setCookie(page, "-number"));
      this.save(o);
      this.link.tell({ type: "request", ...this.request() });
    }
    return allowPage(ASSISTANTS[o.assistant].name, o.computer, new URL(callback).host, consent.handle, consent.headers, replaces, o.waiting?.number);
  }

  /** The person pressed a button on the sign-in page. */
  private async decide(req: Request, auth: OAuthAuthorizationServer<Env>): Promise<Response> {
    const form = await req.formData().catch(() => null);
    if (!form) return refuse("invalid", 400);
    const handle = String(form.get("handle"));
    const [mine, hash] = [await this.cookie(req), await sha(handle)];
    const o = this.opening();
    if (!o) return refuse(this.whyClosed());
    const byNumber = mine !== o.cookie;
    if (byNumber && o.waiting?.handle !== hash) return refuse(o.waiting ? "again" : "browser");
    const oauth = auth.getOAuthApi(this.library());
    const url = new URL(req.url);
    const callback = callbackOf(o.assistant, url.searchParams);
    if (form.get("decision") !== "allow") {
      this.end(o, "declined");
      // Uses the page up, so that Allow on it does nothing later. The answer is our own: the library refuses a page older than ten minutes, and No must always hold.
      await oauth.denyConsent(req, handle).catch(() => {});
      if (!callback) return refuse("declined");
      const back = new URLSearchParams({ error: "access_denied", state: url.searchParams.get("state") ?? "", iss: `${url.origin}/c/${this.ctx.id.name}` });
      return new Response(null, { status: 302, headers: { Location: `${callback}?${back}` } });
    }
    if (!callback) return refuse("client");
    if (await this.blocked(o.assistant)) return refuse("blocked");
    if (byNumber && !o.waiting!.allowed) {
      const replaces = (await this.connections()).some((c) => c.assistant === o.assistant);
      return allowPage(ASSISTANTS[o.assistant].name, o.computer, new URL(callback).host, handle, new Headers(), replaces, o.waiting!.number, true);
    }
    // The vendor may have dropped the callback since the page was shown. The library would throw, with the request used up.
    if (!(await oauth.lookupClient(url.searchParams.get("client_id")!))?.redirectUris.includes(callback)) return refuse("client");
    const ok = await oauth.approveConsent(req, handle, {});
    // Used up before the code is made, so that two presses make one connection.
    if (this.opening()?.id !== o.id) return refuse(this.whyClosed());
    if (ok.request.redirectUri !== callback || ok.request.clientId !== url.searchParams.get("client_id")) return refuse("client"); // not what the page showed
    this.end(o, "used");
    const connection = crypto.randomUUID();
    // It replaces the assistant's older connection, whose tokens end here. All in line: of two sign-ins at once the newer stays.
    const { redirectTo } = await this.inLine(async () => {
      const made = await oauth.completeAuthorization({
        request: ok.request,
        userId: this.ctx.id.name!,
        metadata: { id: connection, assistant: o.assistant, computer: o.computer } satisfies Omit<Connection, "since">,
        scope: [],
        props: { connection, computer: o.computer } satisfies Who,
      });
      for (const g of (await this.grants()).items) {
        const old = g.metadata as Connection;
        if (old.assistant === o.assistant && old.id !== connection) await oauth.revokeGrant(g.id, this.ctx.id.name!);
      }
      await this.tellConnections();
      return made;
    });
    ok.headers.set("Location", redirectTo);
    return new Response(null, { status: 302, headers: ok.headers });
  }

  private opening(): Opening | null {
    const o = this.store.row("open")?.v as Opening | undefined;
    return o && !o.ended ? o : null;
  }

  private whyClosed(): Refusal {
    return (this.store.row("open")?.v as Opening | undefined)?.ended ?? "none";
  }

  private save(o: Opening) {
    this.store.put("open", o, this.store.row("open")!.exp);
  }

  private end(o: Opening, why: Refusal): Response {
    this.save({ ...o, waiting: undefined, ended: why });
    this.link.tell({ type: "request", ...this.request() });
    return refuse(why);
  }

  /**
   * One at a time. The library reads a grant, works on it, then writes it
   * back; in between a second use of the same code, or a Disconnect, would
   * be lost. A Durable Object alone does not stop that.
   */
  private inLine<T>(job: () => Promise<T>): Promise<T> {
    const mine = this.last.then(job);
    this.last = mine.catch(() => {});
    return mine;
  }

  /** Built for each request: the address in it names the sign-in server. */
  private auth(origin: string): OAuthAuthorizationServer<Env> {
    const issuer = `${origin}/c/${this.ctx.id.name}`;
    return new OAuthAuthorizationServer<Env>({
      issuer,
      resources: [issuer + "/mcp"],
      clientIdMetadataDocumentEnabled: true,
      // The first is for a connection that never renews, the second for each renewal.
      refreshTokenTTL: UNUSED_SECONDS,
      refreshTokenIdleTTL: UNUSED_SECONDS,
    });
  }

  private library(): Env & { OAUTH_KV: KVNamespace } {
    const kv = this.store.asKV();
    const get = async (key: string, how?: "json") => {
      const client = key.replace(/^client:/, "");
      // As it was typed: the library compares it with what the token request says.
      return client !== key && known(client) === MUSE_ID ? { ...MUSE_CLIENT, clientId: client } : kv.get(key, how as "json");
    };
    return { ...this.env, OAUTH_KV: { ...kv, get } as unknown as KVNamespace };
  }

  private context(): ExecutionContext<any> {
    return { waitUntil: (p: Promise<unknown>) => this.ctx.waitUntil(p), passThroughOnException() {}, props: {} } as unknown as ExecutionContext<any>;
  }

  private cookieName(what: string) {
    return "__Host-sheepdog-" + this.ctx.id.name + what;
  }

  private setCookie(value: string, what = ""): string {
    return `${this.cookieName(what)}=${value}; Path=/; Secure; HttpOnly; SameSite=Lax; Max-Age=${OPEN_SECONDS}`;
  }

  /** The hash of this browser's cookie; "none" never equals a stored hash or a missing one. */
  private async cookie(req: Request, what = ""): Promise<string> {
    const start = this.cookieName(what) + "=";
    const c = (req.headers.get("Cookie") ?? "").split(/;\s*/).find((x) => x.startsWith(start));
    return c ? sha(c.slice(start.length)) : "none";
  }
}

/** What a token stands for. */
interface Who {
  connection: string;
  computer: string;
}

interface Call {
  id?: unknown;
  method?: unknown;
  params?: { name?: unknown; protocolVersion?: unknown };
}

/** What initialize may agree on, newest first: those the daemon answers too (its MCP library's list). */
const VERSIONS = ["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"];

function parse(body: string): Call | null {
  try {
    const m = JSON.parse(body) as Call;
    return m && typeof m === "object" && !Array.isArray(m) ? m : null;
  } catch {
    return null; // the parser's own error would quote the text
  }
}

const result = (m: Call, r: unknown) => Response.json({ jsonrpc: "2.0", id: m.id, result: r });
const fail = (m: Call, code: number, message: string) => Response.json({ jsonrpc: "2.0", id: m.id, error: { code, message } });
/** A sentence for the person. As a tool's result the assistant reads it out; as a protocol error it would show its own. */
const say = (m: Call, text: string) =>
  m.method === "tools/call"
    ? result(m, { content: [{ type: "text", text }], isError: true })
    : fail(m, -32000, text);
