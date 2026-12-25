// The gateway of dev/design/0019-connect-assistants.md. This file only lets
// requests in and answers what needs no computer, which costs least; each
// computer's Durable Object does the rest.
import { OAuthResourceServer } from "@cloudflare/workers-oauth-provider";
import ICON from "../../web/static/apple-touch-icon.png";
import { resource, signInServer, type Call, type Env } from "./computer";
import { esc, page, REASON, REFUSED, text } from "./pages";

export { Computer } from "./computer";

// Not exported: the runtime refuses to start an entry file that exports anything but handlers and classes.
const VERSION = "0.1.0";
const MAX_BODY = 64 * 1024; // bytes
const MAX_FILE = 20 * 1024 * 1024;

const ID = "[a-z0-9]{16,64}";
/** Why a sign-in failed: the only words the log may add. */
const REASONS = new Set([...Object.keys(REFUSED), "invalid_request", "invalid_client", "invalid_grant", "invalid_target", "unauthorized_client", "unsupported_grant_type", "temporarily_unavailable"]);
/** The name is what the log says. */
const ROUTES: [name: string, methods: string, path: RegExp][] = [
  ["icon", "GET HEAD", /^\/(?:icon\.png|favicon\.ico)$/], // for an assistant's list of connections: no sign-in
  ["start", "GET POST", new RegExp(`^/start/${ID}/[0-9a-f]{64}$`)],
  ["link", "GET", new RegExp(`^/v1/link/${ID}$`)],
  ["file", "PUT", new RegExp(`^/u/${ID}/[0-9a-f]{64}$`)],
  ["take", "GET", new RegExp(`^/v1/file/${ID}/[0-9a-f-]{36}$`)],
  ["authorize", "GET POST", new RegExp(`^/c/${ID}/authorize$`)],
  ["token", "POST OPTIONS", new RegExp(`^/c/${ID}/oauth/token$`)],
  ["mcp", "GET POST DELETE OPTIONS", new RegExp(`^/c/${ID}/mcp$`)],
  ["metadata", "GET OPTIONS", new RegExp(`^/\\.well-known/oauth-(?:authorization-server/c/${ID}|protected-resource/c/${ID}/mcp)$`)],
];

export default {
  async fetch(req, env): Promise<Response> {
    const url = new URL(req.url);
    const [name, methods, path] = ROUTES.find(([, , p]) => p.test(url.pathname)) ?? [url.pathname === "/v1/health" ? "health" : "other"];
    let res: Response;
    try {
      // Closed by default: a gateway that is not set up may not half work.
      if (!env.SIGNIN_LIMITER || !env.PUBLIC_HOST || url.protocol !== "https:") res = tell(name, 503, "Not set up yet", "This gateway is not set up, or was not asked over https.");
      else if (url.host !== env.PUBLIC_HOST) res = text(404, "Not found");
      else if (name === "health") res = Response.json({ ok: !env.PAUSED, version: VERSION });
      else if (name === "icon" && methods!.split(" ").includes(req.method)) res = new Response(ICON, { headers: { "Content-Type": "image/png", "Cache-Control": "public, max-age=86400" } });
      else if (env.PAUSED) res = tell(name, 503, "Paused for now", "The shared gateway is paused. " + env.PAUSED);
      else if (!path) res = text(404, "Not found");
      else if (!methods!.split(" ").includes(req.method)) res = text(405, "Method not allowed");
      else res = await pass(req, env, name, url.pathname.match(/\/(?:c|start|link|u|file)\/([a-z0-9]+)/)![1]);
    } catch {
      res = tell(name, 500, "That did not work", "Something went wrong in the gateway. Start again in Sheepdog.");
    }
    let why = res.headers.get(REASON);
    if (why) (res = new Response(res.body, res)).headers.delete(REASON);
    if (name === "token" && !res.ok) why = ((await res.clone().json().catch(() => null)) as { error?: string } | null)?.error ?? null;
    // The whole log: never an id, a name, an address, a token or what was said. A reason is one of our own words.
    console.log(JSON.stringify({ route: name, status: res.status, ...(why && { why: REASONS.has(why) ? why : "other" }) }));
    return res;
  },
} satisfies ExportedHandler<Env>;

async function pass(req: Request, env: Env, route: string, id: string): Promise<Response> {
  if (env.BLOCKED?.includes(id)) return tell(route, 403, "This computer is blocked", "This computer was blocked by whoever runs this gateway.");
  if (route === "link" && req.headers.get("Upgrade") !== "websocket") return text(426, "Expected a WebSocket");
  if (route === "start" || route === "authorize" || route === "link") {
    const key = home(req.headers.get("CF-Connecting-IP") ?? "unknown");
    if (!(await env.SIGNIN_LIMITER!.limit({ key: route === "link" ? "link " + key : key })).success) return page(429, "Too many tries", '<p class="c">Wait a minute, then try again.</p>');
  }
  if (route === "file" || route === "take") return file(req, env, route, id);
  const body = req.body && (await read(req.body));
  if (body === "too large") return text(413, "Too large");
  const goOn = () => env.COMPUTER.getByName(id).fetch(new Request(req.url, { method: req.method, headers: req.headers, body, redirect: "manual" }));
  if (route !== "mcp" && route !== "metadata") return goOn();
  const { origin, pathname } = new URL(req.url);
  const [issuer, ctx] = [`${origin}/c/${id}`, {} as ExecutionContext<any>];
  if (pathname.startsWith("/.well-known/oauth-authorization-server/")) return signInServer(issuer).fetch(req, env, ctx);
  // Only the token's form, as the library makes it, for this computer. What it is worth, the computer's object checks, for every request with an id.
  const form = new RegExp(`^${id}:[\\w-]{16}:[\\w-]{32}$`);
  return new OAuthResourceServer<Env>({
    resourceMetadata: resource(issuer),
    validateToken: () => async (audience, token) => (form.test(token) ? { audience, props: {} } : null),
    handler: { fetch: async () => door(req.method, body ? await body.text() : "", goOn) },
  }).fetch(req, env, ctx);
}

/**
 * What is no request, and notices, which nothing waits for: they change nothing, whoever sends them, so the computer's object sleeps on.
 * A request goes on, also one we refuse: with a token that ended it must get 401, or the assistant does not renew.
 */
function door(method: string, body: string, goOn: () => Promise<Response>): Response | Promise<Response> {
  if (method !== "POST") return new Response(null, { status: 405, headers: { Allow: "POST" } });
  let m: Call | undefined;
  try {
    m = JSON.parse(body);
  } catch {} // the parser's own error would quote the text
  if (!m || typeof m !== "object" || Array.isArray(m)) return Response.json({ jsonrpc: "2.0", id: null, error: { code: -32600, message: "Invalid request" } }, { status: 400 });
  if (m.id === undefined) return new Response(null, { status: 202 });
  return goOn();
}

/** A file on its way, or the computer that comes for it: nothing of it is read here, and what is wrong with its length is refused before anything is. */
async function file(req: Request, env: Env, route: string, id: string): Promise<Response> {
  if (env.PAUSED_FILES) return text(503, "Files cannot be sent through this gateway for now. The person can add them to the plan in Sheepdog. " + env.PAUSED_FILES);
  // For each address and computer: many people's assistants send from the same few addresses.
  if (!(await env.SIGNIN_LIMITER!.limit({ key: `file ${id} ${home(req.headers.get("CF-Connecting-IP") ?? "unknown")}` })).success) return text(429, "Too many tries. Wait a minute.");
  const length = req.headers.get("Content-Length");
  if (route === "file" && !/^\d+$/.test(length ?? "")) return text(411, "Send the file with its length, as curl -T does.");
  if (route === "file" && Number(length) > MAX_FILE) return text(413, "A file has at most 20 MB.");
  return env.COMPUTER.getByName(id).fetch(req);
}

/** One home has 2^64 IPv6 addresses, so the first four groups count as one. */
function home(ip: string): string {
  if (!ip.includes(":")) return ip;
  const [head, tail] = ip.split("::").map((s) => s.split(":"));
  return (tail ? [...head, ...Array(8 - head.length - tail.length).fill("0"), ...tail] : head).slice(0, 4).join(":");
}

async function read(stream: ReadableStream<Uint8Array>): Promise<Blob | "too large"> {
  const chunks: Uint8Array[] = [];
  let n = 0;
  for await (const c of stream) {
    n += c.length;
    if (n > MAX_BODY) return "too large"; // leaving the loop cancels the stream
    chunks.push(c);
  }
  return new Blob(chunks);
}

/** A page on the routes a person opens, plain text for programs. */
const tell = (route: string, status: number, title: string, s: string) =>
  route === "start" || route === "authorize" ? page(status, title, `<p class="c">${esc(s)}</p>`) : text(status, s);
