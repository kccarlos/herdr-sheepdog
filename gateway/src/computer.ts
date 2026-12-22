// One Durable Object per computer: its open request, its sign-in server and
// its connections. Everything that must happen once is decided here, in one
// place, between a read and a write with no await between them.
import { DurableObject } from "cloudflare:workers";
import { AuthorizationError, CimdFetchError, OAuthAuthorizationServer, OAuthResourceServer } from "@cloudflare/workers-oauth-provider";
import { allowPage, refuse, startPage, type Refusal } from "./pages";
import { Store } from "./store";

export interface Env {
  COMPUTER: DurableObjectNamespace<Computer>;
  SIGNIN_LIMITER?: RateLimit;
  PUBLIC_HOST?: string;
  PAUSED?: string;
}

/** The assistants we know: who they are and the only address a sign-in may go back to. Grok waits until its address is known. */
const ASSISTANTS = {
  claude: {
    name: "Claude",
    client: "https://claude.ai/",
    callback: "https://claude.ai/api/mcp/auth_callback",
    add: (name: string, address: string) =>
      "https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=" + encodeURIComponent(name) + "&connectorUrl=" + encodeURIComponent(address),
  },
} as const;
export type Assistant = keyof typeof ASSISTANTS;

/** The one open request. It holds hashes, never the link or the cookie. */
interface Opening {
  id: string;
  assistant: Assistant;
  computer: string;
  link?: string;
  cookie?: string;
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

  // For the daemon, whose link comes later; until then only tests call these.

  /** Opens a request, replacing any other, and returns the path of its one-time link. */
  async open(assistant: Assistant, computer: string): Promise<string> {
    if (!Object.hasOwn(ASSISTANTS, assistant) || !computer.trim() || computer.length > 60 || !computer.isWellFormed()) throw new TypeError("unknown assistant or bad name");
    const key = secret();
    const o: Opening = { id: secret(), assistant, computer, link: await sha(key) };
    this.store.put("open", o, seconds() + OPEN_SECONDS);
    if ((await this.ctx.storage.getAlarm()) === null) await this.ctx.storage.setAlarm(Date.now() + DAY * 1000);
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
      if (grant) await oauth.revokeGrant(grant.id, this.ctx.id.name!);
      return !!grant;
    });
  }

  private async grants() {
    const oauth = this.auth("https://gateway.invalid").getOAuthApi(this.library());
    return { oauth, items: (await oauth.listUserGrants(this.ctx.id.name!)).items };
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
      if (!form || !this.namesGrant(form)) return Response.json({ error: "invalid_grant" }, { status: 400 });
      return this.inLine(() => auth.fetch(req, env, this.context()));
    }
    if (url.pathname === `/c/${id}/mcp` || url.pathname.startsWith("/.well-known/oauth-protected-resource/")) {
      const issuer = `${url.origin}/c/${id}`;
      return new OAuthResourceServer<Env, { computer: string }>({
        resourceMetadata: { resource: issuer + "/mcp", authorization_servers: [issuer], resource_name: "Sheepdog" },
        validateToken: () => (r, token) => auth.validateToken(r, token, env),
        handler: { fetch: (r, _e, ctx) => unreachable(r, ctx.props.computer) },
      }).fetch(req, this.env, this.context());
    }
    return auth.fetch(req, env, this.context());
  }

  /** Whether a code or token names a grant that exists, for the client that asks. The library checks the secret in it. */
  private namesGrant(form: FormData): boolean {
    const [id, grant] = String(form.get("code") ?? form.get("refresh_token") ?? form.get("token")).split(":");
    const row = this.store.row(`oauth:grant:${id}:${grant}`);
    return !!row && (JSON.parse(row.v as string) as { clientId: string }).clientId === form.get("client_id");
  }

  /**
   * The one-time link. Opening it only shows a page, because chat apps open
   * links to preview them. The press uses it up, gives this browser the
   * cookie and goes on to the assistant.
   */
  private async start(req: Request, url: URL): Promise<Response> {
    const link = await sha(url.pathname.split("/")[3]);
    const cookie = secret();
    const hash = await sha(cookie);
    const o = this.opening();
    if (!o || o.link !== link) return refuse("link");
    if (req.method !== "POST") return startPage(ASSISTANTS[o.assistant].name, o.computer);
    this.save({ ...o, link: undefined, cookie: hash });
    const name = "Sheepdog · " + o.computer;
    return new Response(null, {
      status: 303,
      headers: {
        Location: ASSISTANTS[o.assistant].add(name, `${url.origin}/c/${this.ctx.id.name}/mcp`),
        "Set-Cookie": `${this.cookieName()}=${cookie}; Path=/; Secure; HttpOnly; SameSite=Lax; Max-Age=${OPEN_SECONDS}`,
        "Cache-Control": "no-store",
        "Referrer-Policy": "no-referrer",
      },
    });
  }

  /** The sign-in page opens. */
  private async ask(req: Request, auth: OAuthAuthorizationServer<Env>): Promise<Response> {
    const first = this.opening();
    if (!first) return refuse(this.whyClosed());
    const a = ASSISTANTS[first.assistant];
    const mine = await this.cookie(req);
    // Refused before anything is fetched, stored or counted.
    if (!new URL(req.url).searchParams.get("client_id")?.startsWith(a.client)) return refuse("client");
    if (mine !== first.cookie) return refuse("browser");
    const oauth = auth.getOAuthApi(this.library());
    const request = await oauth.parseAuthRequest(req);
    if (request.redirectUri !== a.callback) return refuse("client");
    if (!request.codeChallenge) return refuse("invalid"); // the library lets a client that signs its requests leave it out
    const replaces = (await this.connections()).some((c) => c.assistant === first.assistant);
    const consent = await oauth.beginConsent(request);

    // No await from here to the end: two pages at once are decided one after the other.
    const o = this.opening();
    if (o?.id !== first.id) return refuse(this.whyClosed());
    const day = this.store.row("day") ?? { v: 0, exp: seconds() + DAY };
    const today = (day.v as number) + 1;
    if (today > PAGES_PER_DAY) return this.end(o, "pages");
    this.store.put("day", today, day.exp);
    return allowPage(a.name, o.computer, new URL(a.callback).host, consent.handle, consent.headers, replaces);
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
    const { callback } = ASSISTANTS[o.assistant];
    if (form.get("decision") !== "allow") {
      this.end(o, "declined");
      // Uses the page up, so that Allow on it does nothing later. The answer is our own: the library refuses a page older than ten minutes, and No must always hold.
      await oauth.denyConsent(req, handle).catch(() => {});
      const url = new URL(req.url);
      const back = new URLSearchParams({ error: "access_denied", state: url.searchParams.get("state") ?? "", iss: `${url.origin}/c/${this.ctx.id.name}` });
      return new Response(null, { status: 302, headers: { Location: `${callback}?${back}` } });
    }
    const ok = await oauth.approveConsent(req, handle, {});
    // Used up before the code is made, so that two presses make one connection.
    if (this.opening()?.id !== o.id || ok.request.redirectUri !== callback) return refuse(this.whyClosed());
    this.end(o, "used");
    const connection = crypto.randomUUID();
    // It replaces the assistant's older connection, whose tokens end here. All in line: of two sign-ins at once the newer stays.
    const { redirectTo } = await this.inLine(async () => {
      const made = await oauth.completeAuthorization({
        request: ok.request,
        userId: this.ctx.id.name!,
        metadata: { id: connection, assistant: o.assistant, computer: o.computer } satisfies Omit<Connection, "since">,
        scope: [],
        props: { computer: o.computer },
      });
      for (const g of (await this.grants()).items) {
        const old = g.metadata as Connection;
        if (old.assistant === o.assistant && old.id !== connection) await oauth.revokeGrant(g.id, this.ctx.id.name!);
      }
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
    this.save({ ...o, ended: why });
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
    return { ...this.env, OAUTH_KV: this.store.asKV() };
  }

  private context(): ExecutionContext<any> {
    return { waitUntil: (p: Promise<unknown>) => this.ctx.waitUntil(p), passThroughOnException() {}, props: {} } as unknown as ExecutionContext<any>;
  }

  private cookieName() {
    return "__Host-sheepdog-" + this.ctx.id.name;
  }

  /** The hash of this browser's cookie; "none" never equals a stored hash or a missing one. */
  private async cookie(req: Request): Promise<string> {
    const start = this.cookieName() + "=";
    const c = (req.headers.get("Cookie") ?? "").split(/;\s*/).find((x) => x.startsWith(start));
    return c ? sha(c.slice(start.length)) : "none";
  }
}

/** Every call, until the daemon's link exists: the sentence for a computer that sleeps. */
async function unreachable(req: Request, computer: string): Promise<Response> {
  if (req.method !== "POST") return new Response(null, { status: 405, headers: { Allow: "POST" } });
  const m = (await req.json().catch(() => null)) as { id?: unknown } | null;
  if (m?.id === undefined) return new Response(null, { status: 202 });
  const message = `${computer} is not reachable. It may be asleep. Wake it and ask again. If it is awake, open Sheepdog or run \`sheepdog start\`.`;
  return Response.json({ jsonrpc: "2.0", id: m.id, error: { code: -32000, message } });
}
