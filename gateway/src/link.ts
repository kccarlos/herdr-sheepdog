// The link to one computer: a WebSocket the daemon opens outward. It forwards
// a call and forgets it: what passes is only ever in these few variables,
// never in storage, in a log line or in an error.
//
// The daemon speaks JSON text frames (README.md). Nothing here may keep the
// object awake while the link is idle, so all it must remember between two
// messages is in the socket's attachment.

/** A socket. While it has a nonce, whoever opened it has not proven to be the computer. */
interface Seat {
  host: string;
  at: number;
  nonce?: string;
}
export interface Answer {
  status: number;
  body: string;
}
type Frame = Record<string, unknown>;

const PROVE_MS = 10_000;
const ANSWER_MS = 10_000;
/** The daemon sends "ping" every 30 seconds. Two missed: it sleeps, whatever TCP still believes. */
const SILENT_MS = 75_000;
export const MAX_ANSWER = 32 * 1024;
const MAX_FRAME = 4 * MAX_ANSWER; // JSON in JSON grows

const b64 = (s: unknown) => Uint8Array.from(atob(String(s).replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
const hex = (b: ArrayBuffer) => Array.from(new Uint8Array(b), (x) => x.toString(16).padStart(2, "0")).join("");

export class Link {
  private calls = new Map<string, { ws: WebSocket; done: (a: Answer | null) => void }>();
  private unproven = new Map<string, ReturnType<typeof setTimeout>>();

  constructor(
    private ctx: DurableObjectState,
    private proven: (hello: Frame) => Promise<Frame>,
    private asked: (m: Frame, host: string) => Promise<Frame>,
  ) {}

  /** A stranger may get this far: nothing is stored, and after 10 seconds without proof the socket is closed. */
  accept(host: string): Response {
    const [client, ws] = Object.values(new WebSocketPair());
    this.ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong")); // without waking the object
    this.ctx.acceptWebSocket(ws);
    const nonce = crypto.randomUUID();
    ws.serializeAttachment({ host, at: Date.now(), nonce } satisfies Seat);
    ws.send(JSON.stringify({ type: "challenge", nonce }));
    this.unproven.set(nonce, setTimeout(() => this.drop(ws, 4401, "no proof"), PROVE_MS));
    return new Response(null, { status: 101, webSocket: client });
  }

  async message(ws: WebSocket, raw: string | ArrayBuffer): Promise<void> {
    let m: Frame;
    try {
      if (typeof raw !== "string" || raw.length > MAX_FRAME) throw 0;
      m = Object(JSON.parse(raw)) as Frame;
    } catch {
      return this.drop(ws, 1007, "bad frame"); // the parser's own error would quote the text
    }
    const seat = ws.deserializeAttachment() as Seat;
    if (seat.nonce) {
      const proof = await this.proves(m, seat);
      clearTimeout(this.unproven.get(seat.nonce) ?? null); // a waiting timer would keep the object awake
      this.unproven.delete(seat.nonce);
      if (!proof) return this.drop(ws, 4401, "no proof");
      ws.serializeAttachment({ host: seat.host, at: Date.now() } satisfies Seat);
      for (const other of this.ctx.getWebSockets()) if (other !== ws && !(other.deserializeAttachment() as Seat).nonce) this.drop(other, 4409, "replaced");
      ws.send(JSON.stringify({ type: "welcome", ...(await this.proven(m)) }));
    } else if (m.type === "answer") {
      const call = this.calls.get(String(m.id));
      if (call?.ws !== ws) return;
      const status = Number(m.status);
      call.done({ status: status >= 400 && status < 500 ? status : 200, body: String(m.body) });
    } else {
      const reply = await this.asked(m, seat.host).catch(() => ({ error: "refused" }));
      ws.send(JSON.stringify({ type: "reply", id: m.id, ...reply }));
    }
  }

  /** The key's fingerprint is the computer's id, and the signature names this gateway, so that another one cannot pass it on. */
  private async proves(m: Frame, seat: Seat): Promise<boolean> {
    try {
      const id = this.ctx.id.name!;
      const raw = b64(m.key);
      if (m.type !== "hello" || hex(await crypto.subtle.digest("SHA-256", raw)).slice(0, 32) !== id) return false;
      const key = await crypto.subtle.importKey("raw", raw, { name: "ECDSA", namedCurve: "P-256" }, false, ["verify"]);
      const text = new TextEncoder().encode(["sheepdog-link-1", seat.host, id, seat.nonce].join("\n"));
      return await crypto.subtle.verify({ name: "ECDSA", hash: "SHA-256" }, key, b64(m.sig), text);
    } catch {
      return false;
    }
  }

  /** The computer's socket, if it was heard of lately. */
  private daemon(): WebSocket | null {
    for (const ws of this.ctx.getWebSockets()) {
      const seat = ws.deserializeAttachment() as Seat;
      if (seat.nonce || ws.readyState !== WebSocket.OPEN) continue;
      if (Date.now() - Math.max(seat.at, this.ctx.getWebSocketAutoResponseTimestamp(ws)?.getTime() ?? 0) < SILENT_MS) return ws;
      this.drop(ws, 4408, "silent");
    }
    return null;
  }

  tell(m: Frame) {
    this.daemon()?.send(JSON.stringify(m));
  }

  /** Forwards one call. Null: the computer is away, went away meanwhile, or did not answer in time. */
  call(m: Frame): Promise<Answer | null> {
    const ws = this.daemon();
    if (!ws) return Promise.resolve(null);
    const id = crypto.randomUUID();
    return new Promise((resolve) => {
      const done = (a: Answer | null) => {
        clearTimeout(timer);
        this.calls.delete(id);
        resolve(a);
      };
      const timer = setTimeout(() => done(null), ANSWER_MS);
      this.calls.set(id, { ws, done });
      ws.send(JSON.stringify({ type: "call", id, ...m }));
    });
  }

  /** Whoever waits for this socket hears at once that the computer is away. */
  drop(ws: WebSocket, code?: number, reason?: string) {
    for (const c of [...this.calls.values()]) if (c.ws === ws) c.done(null);
    try {
      ws.close(code, reason);
    } catch {} // closed already
  }
}
