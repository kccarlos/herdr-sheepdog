// One Durable Object per computer: its open request, its sign-in server and
// its connections. Everything that must happen once is decided here, in one
// place, between a read and a write with no await between them.
import { DurableObject } from "cloudflare:workers";
import { AuthorizationError, CimdFetchError, OAuthAuthorizationServer, OAuthResourceServer } from "@cloudflare/workers-oauth-provider";
import { Link, MAX_ANSWER } from "./link";
import { addressPage, allowPage, refuse, REFUSED, SIGN_IN, startPage, text, type Refusal, type Step } from "./pages";
import { Store } from "./store";
import TOOLS from "./tools.json";

export interface Env {
  COMPUTER: DurableObjectNamespace<Computer>;
  SIGNIN_LIMITER?: RateLimit;
  PUBLIC_HOST?: string;
  PAUSED?: string;
  PAUSED_FILES?: string;
  BLOCKED?: string;
}

export type Assistant = "claude" | "grok" | "muse" | "chatgpt" | "gemini";
interface Known {
  name: string;
  /** The only pairs of client and callback a sign-in may use. The client is the vendor's own document, which lists the callback, or MUSE_ID. A pattern reads "client callback". */
  ways: [client: string, callback: string][] | RegExp;
  /** Its install link, or, without one, what the person does with the address. */
  add: (name: string, address: string) => string | Step[];
  /** What is left to do there after Allow. */
  after?: string;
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
    name: "Meta Muse",
    // Seen: a connector made in a chat asks for a Client ID and names the second callback. Not seen: Meta's own document in use.
    ways: [
      ["https://muse.ai/oauth/client.json", "https://muse.ai/api/hatch/oauth/callback"],
      [MUSE_ID, MUSE_BACK],
    ],
    add: (_, address) => [
      ["Copy this and send it to Muse. One press selects all of it.", `Create a custom connector for the remote MCP server at ${address}, with OAuth.`],
      ["On the card in the chat press Connect, then Continue."],
      ["Copy this into Client ID and press Add.", MUSE_ID],
      [SIGN_IN[0] + " Safari may block it the first time: then press Connect on the card again."],
      [`When Muse asks to share information with ${new URL(address).host}, press Always allow this site. Otherwise it asks each time, and its own later checks wait for you. This allows the whole site with its subdomains, not only Sheepdog's address.`],
    ],
  },
  chatgpt: {
    name: "ChatGPT",
    ways: [["https://chatgpt.com/oauth/client.json", "https://chatgpt.com/connector_platform_oauth_redirect"]],
    add: (_, address) => [
      ["Copy this address. One press selects all of it.", address],
      ["On chatgpt.com, open Plugins, press Add, then Add custom MCP server. Type Sheepdog as the Name and paste the address in Server URL. Leave Authentication on OAuth."],
      ["Tick “I understand and want to continue” and press Create as a plugin. In the box that opens, press Continue to Sheepdog."],
      SIGN_IN,
    ],
  },
  gemini: {
    name: "Gemini",
    // Google makes a client for each person's connector. Its id stands in both addresses and must be the same.
    ways: /^https:\/\/accountlinking\.google\.com\/clientidmetadata\/user_bound_provider\/(user_bound_custom-mcp-[0-9a-f]{24}) https:\/\/oauth-redirect\.googleusercontent\.com\/r\/\1$/,
    // Google does not document this link. It filled in the address on 2026-12-23.
    add: (_, address) => "https://gemini.google.com/customize/connectors?mcp_url=" + encodeURIComponent(address),
    after: "After you press Allow, Gemini says “Save your custom app”. Press Connect there once more.",
  },
};
/** Who a signed request says it is. Nothing is checked here: the library checks the signature. */
const issuerOf = (jwt: unknown): unknown => {
  try {
    return JSON.parse(atob(String(jwt).split(".")[1].replace(/-/g, "+").replace(/_/g, "/"))).iss;
  } catch {
    return null;
  }
};
/** Where this sign-in goes back to, if its client and callback are a pair of this assistant. */
const callbackOf = (a: Assistant, asked: URLSearchParams) => {
  const [client, callback, { ways }] = [known(asked.get("client_id")), asked.get("redirect_uri") ?? "", ASSISTANTS[a]];
  return (ways instanceof RegExp ? ways.test(`${client} ${callback}`) : ways.some(([c, b]) => c === client && b === callback)) ? callback : undefined;
};

/** The one open request. It holds hashes, never the link or the cookie. */
interface Opening {
  id: string;
  assistant: Assistant;
  computer: string;
  link?: string;
  cookie?: string;
}
/** What is left of it once it ended: why. The name and the hashes are gone. */
interface Ended {
  ended: Refusal;
}

export interface Connection {
  id: string;
  assistant: Assistant;
}

const OPEN_SECONDS = 15 * 60;
const DAY = 86_400;
const UNUSED_SECONDS = 90 * DAY;
/** For one connection, which needs about one an hour. */
const TOKENS_PER_HOUR = 60;
/** For one computer: one for each press of Continue. */
const OPENS_PER_REQUEST = 10;
/** The computer checks these again. One plan's 50 MB only the computer can count. */
const MAX_FILE = 20 * 1024 * 1024;
const FILES_A_DAY = 200 * 1024 * 1024;
/** From the first byte we are offered to the computer's answer. An object at work is billed by the second. */
const FILE_MS = 2 * 60_000;
/** For one computer: a request for up to ten links comes with each plan, and a connection may send 10 plans an hour. */
const LINKS_PER_HOUR = 60;

const seconds = () => Date.now() / 1000;
const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
const secret = () => hex(crypto.getRandomValues(new Uint8Array(32)));
const sha = async (s: string) => hex(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s))));

/** The address assistants call, as OAuth describes it. */
export const resource = (issuer: string) => ({ resource: issuer + "/mcp", authorization_servers: [issuer], resource_name: "Sheepdog" });

/** Built for each request: the address in it names the sign-in server. */
export const signInServer = (issuer: string) =>
  new OAuthAuthorizationServer<Env>({
    issuer,
    resources: [issuer + "/mcp"],
    clientIdMetadataDocumentEnabled: true,
    // The first is for a connection that never renews, the second for each renewal.
    refreshTokenTTL: UNUSED_SECONDS,
    refreshTokenIdleTTL: UNUSED_SECONDS,
  });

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
    if (m.do === "files") return this.fileLinks(m.sizes, host);
    if (m.do === "disconnect") return { done: await this.disconnect(String(m.connection)) };
    if (m.do === "connections") return { connections: await this.connections() };
    return { error: "unknown" };
  }

  /** The request as Sheepdog may show it. */
  private request() {
    const o = this.store.row("open")?.v as Partial<Ended> | undefined;
    return o ? { ended: o.ended } : null;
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

  /** A one-time link for each size. Only the computer knows which files they are, and for which plan. */
  private async fileLinks(sizes: unknown, host: string) {
    if (this.env.PAUSED_FILES) return { error: "paused" };
    if (!Array.isArray(sizes) || sizes.length > 10 || !sizes.every((n) => Number.isInteger(n) && n > 0 && n <= MAX_FILE)) return { error: "refused" };
    if (!(await this.connections()).length) return { error: "refused" }; // only an assistant sends files
    await this.cleanUpLater();
    if (!this.store.within("links", LINKS_PER_HOUR, 3600)) return { error: "too many" };
    const links: string[] = [];
    for (const size of sizes) {
      const key = secret();
      this.store.put("file:" + (await sha(key)), size, seconds() + OPEN_SECONDS);
      links.push(`https://${host}/u/${this.ctx.id.name}/${key}`);
    }
    return { links };
  }

  async connections(): Promise<Connection[]> {
    // A code nobody came back for has no expiry yet: that is not a connection.
    return (await this.grants()).items.filter((g) => g.expiresAt).map((g) => g.metadata as Connection);
  }

  /** Revokes a connection's tokens. The daemon has already cut it on its side. */
  async disconnect(connection: string): Promise<boolean> {
    return this.inLine(async () => {
      const { oauth, items } = await this.grants();
      const grant = items.find((g) => (g.metadata as Connection).id === connection);
      if (grant) await oauth.revokeGrant(grant.id, this.ctx.id.name!);
      await this.cleanUpLater(); // not at once: a call under way may still write a row
      return !!grant;
    });
  }

  private async grants() {
    const oauth = this.auth("https://gateway.invalid").getOAuthApi(this.library());
    return { oauth, items: (await oauth.listUserGrants(this.ctx.id.name!)).items };
  }

  /** Within a day of anything written that ends soon. */
  private async cleanUpLater() {
    const at = await this.ctx.storage.getAlarm();
    const day = Date.now() + DAY * 1000;
    if (at === null || at > day) await this.ctx.storage.setAlarm(day);
  }

  /**
   * Forgets what expired, then sleeps until the next row ends, at least a day: a computer nobody asks is not woken.
   * One unused for 90 days has nothing left and disappears.
   */
  async alarm() {
    const next = this.store.sweep();
    if (next) await this.ctx.storage.setAlarm(Math.max(Date.now() + DAY * 1000, Math.ceil(next * 1000)));
    else await this.ctx.storage.deleteAll();
  }

  // For the Worker.

  async fetch(req: Request): Promise<Response> {
    const url = new URL(req.url);
    const id = this.ctx.id.name!;
    if (url.pathname.startsWith("/start/")) return this.start(req, url);
    if (url.pathname.startsWith("/v1/link/")) return this.link.accept(url.host);
    if (url.pathname.startsWith("/u/")) return this.upload(req, url);
    if (url.pathname.startsWith("/v1/file/")) return this.take(req, url);
    const auth = this.auth(url.origin);
    const env = this.library();
    if (url.pathname === `/c/${id}/authorize`) {
      try {
        return await (req.method === "POST" ? this.decide(req, auth) : this.ask(req, auth));
      } catch (e) {
        if (e instanceof AuthorizationError) return refuse("invalid");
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
      await this.cleanUpLater();
      return this.inLine(async () => {
        const res = await auth.fetch(req, env, this.context());
        // The assistant came back for its token: only now is it connected. Or it gave one back, or used a code twice, which ends the connection.
        if (form.get("grant_type") !== "refresh_token") await this.tellConnections();
        return res;
      });
    }
    return new OAuthResourceServer<Env, Who>({
      resourceMetadata: resource(`${url.origin}/c/${id}`),
      validateToken: () => (r, token) => auth.validateToken(r, token, env),
      handler: { fetch: (r, _e, ctx) => this.mcp(r, ctx.props) },
    }).fetch(req, this.env, this.context());
  }

  /** One call of an assistant, let in by the Worker (door): counted, forwarded, forgotten. */
  private async mcp(req: Request, who: Who): Promise<Response> {
    const body = await req.text();
    const m = JSON.parse(body) as Call;
    const tool = m.method === "tools/call" && TOOLS.find((t) => t.name === m.params?.name)?.name;
    // One row for both limits: a call counts as a request too.
    const minute = this.store.row("minute:" + who.connection) ?? { v: [0, 0], exp: seconds() + 60 };
    const [requests, calls] = minute.v as [number, number];
    if (requests >= 120 || (tool && calls >= 30)) return say(m, "Too many questions in a short time. Wait a minute and ask again.");
    this.store.put("minute:" + who.connection, [requests + 1, calls + (tool ? 1 : 0)], minute.exp);
    // Ours, so that every assistant gets the same words, whatever answers at the other end.
    if (m.method === "initialize") return result(m, this.hello(m.params?.protocolVersion));
    if (m.method === "tools/list") return result(m, { tools: TOOLS });
    if (m.method === "ping") return result(m, {});
    if (!tool) return fail(m, m.method === "tools/call" ? -32602 : -32601, "Sheepdog does not have this.");
    const plan = tool === "propose_plan";
    if (plan && this.store.full("plans:" + who.connection, 10)) return say(m, "Too many plans in an hour. Wait before you send another one.");
    const headers = Object.fromEntries([...req.headers].filter(([k]) => k.startsWith("mcp-")));
    const sent = this.link.call({ connection: who.connection, headers, body });
    if (sent && plan) this.store.within("plans:" + who.connection, 10, 3600); // counted only when it went out, and before anything waits
    const a = await sent;
    if (a && new TextEncoder().encode(a.body).length > MAX_ANSWER) return say(m, "The answer was too long to pass on.");
    if (a) return new Response(a.body, { status: a.status, headers: { "Content-Type": "application/json", "Cache-Control": "no-store" } });

    if (sent) return say(m, "Your computer did not answer." + (plan ? " The plan may have arrived: look in Sheepdog before you send it again." : ""));
    return say(m, `${who.computer} is not reachable. It may be asleep. Wake it and ask again. If it is awake, open Sheepdog or run \`sheepdog start\`.`);
  }

  /** The one file on its way. It is only ever in the pipe: the computer reads as fast as the sender sends, or the sender waits. */
  private file: { nonce: string; taken: boolean; body: () => ReadableStream } | null = null;

  /**
   * An assistant sends a file to its one-time link. The computer is told, and comes for it with its key (take), or refuses;
   * its answer is ours. Whatever happens after the link is used up, it stays used up.
   */
  private async upload(req: Request, url: URL): Promise<Response> {
    const key = "file:" + (await sha(url.pathname.split("/")[3]));
    // Nothing waits from here until the link is gone, so of two at once one finds it.
    const size = this.store.row(key)?.v as number | undefined;
    if (!size) return text(410, "This link was used, or its 15 minutes are over. For a new one, send the same plan again.");
    if (this.file) return text(429, "Another file is on its way to this computer. Send this one after it: the link still works.");
    if (Number(req.headers.get("Content-Length")) !== size) {
      this.store.drop(key);
      return text(400, "This is not the file on the plan's list: its size is different. For a new link, send the same plan again.");
    }
    const day = this.store.row("sent") ?? { v: 0, exp: seconds() + DAY };
    const sum = (day.v as number) + size;
    if (sum > FILES_A_DAY) return text(429, "This computer takes at most 200 MB of files a day. The person can add the file in Sheepdog.");
    const { readable, writable } = new FixedLengthStream(size);
    const [stop, until] = [new AbortController(), Date.now() + FILE_MS];
    const file = {
      nonce: crypto.randomUUID(),
      taken: false,
      body: () => {
        this.store.put("sent", sum, day.exp); // counted now, whatever arrives: an offer that is refused costs nothing
        req.body!.pipeTo(writable, { signal: stop.signal }).catch(() => {}); // the computer sees that it ends early
        return readable;
      },
    };
    const sent = this.link.call({ type: "file", link: key.slice(5), nonce: file.nonce }, () => (file.taken ? until - Date.now() : 0));
    if (!sent) return text(503, "The computer is not reachable. It may be asleep. Once it is awake, the link still works until its 15 minutes are over.");
    this.store.drop(key);
    this.file = file;
    try {
      const a = await sent;
      return a ? text(a.status, a.body.slice(0, 1000)) : text(504, "The file did not arrive within 2 minutes, or the computer did not answer. For a new link, send the same plan again.");
    } finally {
      this.file = null;
      stop.abort();
    }
  }

  /** The computer comes for the file it was told of: once, with its own key. */
  private async take(req: Request, url: URL): Promise<Response> {
    const nonce = url.pathname.split("/")[4];
    const file = this.file;
    if (file?.nonce !== nonce) return text(404, "Not found");
    const mine = await this.link.signed(["sheepdog-file-1", url.host, this.ctx.id.name!, nonce], req.headers.get("Sheepdog-Key"), req.headers.get("Sheepdog-Signature"));
    if (!mine || this.file !== file || file.taken) return text(404, "Not found");
    file.taken = true;
    return new Response(file.body(), { headers: { "Content-Type": "application/octet-stream", "Cache-Control": "no-store, no-transform" } });
  }

  /** What initialize answers. The icon's address is the configured host's, never one the request names. */
  private hello(asked: unknown) {
    const protocolVersion = VERSIONS.find((v) => v === asked) ?? VERSIONS[0];
    // serverInfo has icons from 2025-11-25 on; an older version's answer stays as it was.
    const icons = protocolVersion >= "2025-11-25" ? [{ src: `https://${this.env.PUBLIC_HOST}/icon.png`, mimeType: "image/png", sizes: ["180x180"] }] : undefined;
    return { protocolVersion, capabilities: { tools: {} }, serverInfo: { name: "sheepdog", version: "gateway", icons } };
  }

  /** The grant a code or token names, if it exists, for the client that asks. The library checks the secret in it. */
  private namesGrant(form: FormData): string | null {
    const [id, grant] = String(form.get("code") ?? form.get("refresh_token") ?? form.get("token")).split(":");
    const row = this.store.row(`oauth:grant:${id}:${grant}`);
    if (!row) return null;
    const { clientId } = JSON.parse(row.v as string) as { clientId: string };
    // A client that signs its requests may name itself only there.
    return clientId === (form.get("client_id") ?? issuerOf(form.get("client_assertion"))) ? grant : null;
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
    // Refused before anything is fetched, stored or counted.
    if (!callback) return refuse(first.assistant === "muse" && new URL(req.url).searchParams.get("redirect_uri") === MUSE_BACK ? "id" : "client");
    if ((await this.cookie(req)) !== first.cookie) return refuse("browser");
    const oauth = auth.getOAuthApi(this.library());
    const request = await oauth.parseAuthRequest(req).catch((e) => {
      if (e instanceof AuthorizationError && !e.redirectUri) return null; // the vendor's document no longer lists this callback
      throw e;
    });
    if (request?.redirectUri !== callback) return refuse("client");
    if (!request.codeChallenge) return refuse("invalid"); // the library lets a client that signs its requests leave it out
    const replaces = (await this.connections()).some((c) => c.assistant === first.assistant);
    const consent = await oauth.beginConsent(request);
    const o = this.opening();
    if (o?.id !== first.id) return refuse(this.whyClosed());
    const { name, after } = ASSISTANTS[o.assistant];
    return allowPage(name, o.computer, new URL(callback).host, consent.handle, consent.headers, replaces, after);
  }

  /** The person pressed a button on the sign-in page. */
  private async decide(req: Request, auth: OAuthAuthorizationServer<Env>): Promise<Response> {
    const form = await req.formData().catch(() => null);
    if (!form) return refuse("invalid", 400);
    const handle = String(form.get("handle"));
    const mine = await this.cookie(req);
    const o = this.opening();
    if (!o) return refuse(this.whyClosed());
    if (mine !== o.cookie) return refuse("browser");
    const oauth = auth.getOAuthApi(this.library());
    const url = new URL(req.url);
    const callback = callbackOf(o.assistant, url.searchParams);
    if (form.get("decision") !== "allow") {
      this.end("declined");
      // Uses the page up, so that Allow on it does nothing later. The answer is our own: the library refuses a page older than ten minutes, and No must always hold.
      await oauth.denyConsent(req, handle).catch(() => {});
      if (!callback) return refuse("declined");
      const back = new URLSearchParams({ error: "access_denied", state: url.searchParams.get("state") ?? "", iss: `${url.origin}/c/${this.ctx.id.name}` });
      return new Response(null, { status: 302, headers: { Location: `${callback}?${back}` } });
    }
    if (!callback) return refuse("client");
    // The vendor may have dropped the callback since the page was shown. The library would throw, with the request used up.
    if (!(await oauth.lookupClient(url.searchParams.get("client_id")!))?.redirectUris.includes(callback)) return refuse("client");
    const ok = await oauth.approveConsent(req, handle, {});
    // Used up before the code is made, so that two presses make one connection.
    if (this.opening()?.id !== o.id) return refuse(this.whyClosed());
    if (ok.request.redirectUri !== callback || ok.request.clientId !== url.searchParams.get("client_id")) return refuse("client"); // not what the page showed
    this.end("used");
    const connection = crypto.randomUUID();
    // It replaces the assistant's older connection, whose tokens end here. All in line: of two sign-ins at once the newer stays.
    const { redirectTo } = await this.inLine(async () => {
      const made = await oauth.completeAuthorization({
        request: ok.request,
        userId: this.ctx.id.name!,
        metadata: { id: connection, assistant: o.assistant } satisfies Connection, // stored as it is; the name only in props, which are encrypted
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
    const o = this.store.row("open")?.v as Opening | Ended | undefined;
    return o && !("ended" in o) ? o : null;
  }

  private whyClosed(): Refusal {
    const why = this.request()?.ended;
    return why && Object.hasOwn(REFUSED, why) ? why : "none"; // an older version may have stored a reason that is gone
  }

  private save(o: Opening | Ended) {
    this.store.put("open", o, this.store.row("open")!.exp);
  }

  private end(why: Refusal) {
    this.save({ ended: why });
    this.link.tell({ type: "request", ended: why });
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

  private auth(origin: string) {
    return signInServer(`${origin}/c/${this.ctx.id.name}`);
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

  private cookieName() {
    return "__Host-sheepdog-" + this.ctx.id.name;
  }

  private setCookie(value: string): string {
    return `${this.cookieName()}=${value}; Path=/; Secure; HttpOnly; SameSite=Lax; Max-Age=${OPEN_SECONDS}`;
  }

  /** The hash of this browser's cookie; "none" never equals a stored hash or a missing one. */
  private async cookie(req: Request): Promise<string> {
    const start = this.cookieName() + "=";
    const c = (req.headers.get("Cookie") ?? "").split(/;\s*/).find((x) => x.startsWith(start));
    return c ? sha(c.slice(start.length)) : "none";
  }
}

/** What a token stands for. */
interface Who {
  connection: string;
  computer: string;
}

export interface Call {
  id?: unknown;
  method?: unknown;
  params?: { name?: unknown; protocolVersion?: unknown };
}

/** What initialize may agree on, newest first: those the daemon answers too (its MCP library's list). */
const VERSIONS = ["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"];

const result = (m: Call, r: unknown) => Response.json({ jsonrpc: "2.0", id: m.id, result: r });
const fail = (m: Call, code: number, message: string) => Response.json({ jsonrpc: "2.0", id: m.id, error: { code, message } });
/** A sentence for the person. As a tool's result the assistant reads it out; as a protocol error it would show its own. */
const say = (m: Call, text: string) =>
  m.method === "tools/call"
    ? result(m, { content: [{ type: "text", text }], isError: true })
    : fail(m, -32000, text);
