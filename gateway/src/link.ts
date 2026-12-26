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
  /** When it left a call unanswered and was not heard of meanwhile: away until its next ping or frame. */
  quiet?: number;
}
export interface Answer {
  status: number;
  body: string;
}
type Frame = Record<string, unknown>;

const PROVE_MS = 3_000; // one round trip, with room for a lost packet; the daemon dials again
const ANSWER_MS = 10_000;
/** The daemon sends "ping" every 30 seconds. Two missed: it sleeps, whatever TCP still believes. */
const SILENT_MS = 75_000;
export const MAX_ANSWER = 32 * 1024;
const MAX_FRAME = 4 * MAX_ANSWER; // bytes; JSON in JSON grows
/** Frames a minute that nobody asked for. Answers to waiting calls are free: the calls have limits. */
const MAX_FRAMES = 60;

const b64 = (s: unknown) => Uint8Array.from(atob(String(s).replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
const hex = (b: ArrayBuffer) => Array.from(new Uint8Array(b), (x) => x.toString(16).padStart(2, "0")).join("");

export class Link {
  private calls = new Map<string, { ws: WebSocket; heard: boolean; done: (a: Answer | null) => void }>();
  private unproven = new Map<string, ReturnType<typeof setTimeout>>();
  private frames = new WeakMap<WebSocket, { n: number; until: number }>();

  constructor(
    private ctx: DurableObjectState,
    private proven: () => Promise<Frame>,
    private asked: (m: Frame, host: string) => Promise<Frame>,
  ) {}

  /** A stranger may get this far: nothing is stored, and after 3 seconds without proof the socket is closed. */
  accept(host: string): Response {
    const [client, ws] = Object.values(new WebSocketPair());
    this.ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong")); // without waking the object
    this.ctx.acceptWebSocket(ws);
    const nonce = crypto.randomUUID();
    ws.serializeAttachment({ host, at: Date.now(), nonce } satisfies Seat);
    ws.send(JSON.stringify({ type: "challenge", nonce }));
    this.unproven.set(nonce, setTimeout(() => this.drop(ws, 4410, "too slow"), PROVE_MS));
    return new Response(null, { status: 101, webSocket: client });
  }

  async message(ws: WebSocket, raw: string | ArrayBuffer): Promise<void> {
    let m: Frame;
    try {
      if (typeof raw !== "string" || raw.length > MAX_FRAME || new TextEncoder().encode(raw).length > MAX_FRAME) throw 0;
      m = Object(JSON.parse(raw)) as Frame;
    } catch {
      return this.drop(ws, 1007, "bad frame"); // the parser's own error would quote the text
    }
    const call = m.type === "answer" ? this.calls.get(String(m.id)) : undefined;
    if (!call && this.tooMany(ws)) return this.drop(ws, 4429, "too many frames");
    const seat = ws.deserializeAttachment() as Seat;
    if (seat.nonce) {
      clearTimeout(this.unproven.get(seat.nonce) ?? null); // a waiting timer would keep the object awake
      // One try for each socket. While it is checked, the socket may have closed.
      if (!this.unproven.delete(seat.nonce) || !(await this.proves(m, seat)) || ws.readyState !== WebSocket.OPEN) return this.drop(ws, 4401, "no proof");
      ws.serializeAttachment({ host: seat.host, at: Date.now() } satisfies Seat);
      for (const other of this.ctx.getWebSockets()) if (other !== ws && !(other.deserializeAttachment() as Seat).nonce) this.drop(other, 4409, "replaced");
      ws.send(JSON.stringify({ type: "welcome", ...(await this.proven()) }));
      return;
    }
    for (const c of this.calls.values()) c.heard = true;
    if (seat.quiet) ws.serializeAttachment({ host: seat.host, at: Date.now() } satisfies Seat);
    if (m.type === "answer") {
      const status = Number(m.status);
      call?.done({ status: status >= 400 && status < 500 ? status : 200, body: String(m.body) });
    } else {
      const reply = await this.asked(m, seat.host).catch(() => ({ error: "refused" }));
      if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: "reply", id: m.id, ...reply }));
    }
  }

  private tooMany(ws: WebSocket): boolean {
    let f = this.frames.get(ws);
    if (!f || f.until <= Date.now()) this.frames.set(ws, (f = { n: 0, until: Date.now() + 60_000 }));
    return ++f.n > MAX_FRAMES;
  }

  /** The key's fingerprint is the computer's id, and the signature names this gateway, so that another one cannot pass it on. */
  private async proves(m: Frame, seat: Seat): Promise<boolean> {
    return m.type === "hello" && (await this.signed(["sheepdog-link-1", seat.host, this.ctx.id.name!, seat.nonce!], m.key, m.sig));
  }

  /** Whether this computer's own key signed the lines. */
  async signed(lines: string[], publicKey: unknown, sig: unknown): Promise<boolean> {
    try {
      const id = this.ctx.id.name!;
      const raw = b64(publicKey);
      if (hex(await crypto.subtle.digest("SHA-256", raw)).slice(0, 32) !== id) return false;
      const key = await crypto.subtle.importKey("raw", raw, { name: "ECDSA", namedCurve: "P-256" }, false, ["verify"]);
      return await crypto.subtle.verify({ name: "ECDSA", hash: "SHA-256" }, key, b64(sig), new TextEncoder().encode(lines.join("\n")));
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

  /**
   * Forwards one call. Null: nothing was sent, the computer is away. A promise of null: it was sent, and no answer came.
   * more says, when the time is up, how much longer the answer may take.
   */
  call(m: Frame, more = () => 0): Promise<Answer | null> | null {
    const ws = this.daemon();
    if (!ws) return null;
    const seat = ws.deserializeAttachment() as Seat;
    if (seat.quiet && (this.ctx.getWebSocketAutoResponseTimestamp(ws)?.getTime() ?? 0) < seat.quiet) return null;
    const id = crypto.randomUUID();
    return new Promise((resolve) => {
      const done = (a: Answer | null) => {
        clearTimeout(timer);
        this.calls.delete(id);
        resolve(a);
      };
      const sentAt = Date.now();
      const over = () => {
        const left = more();
        if (left > 0) return void (timer = setTimeout(over, left));
        // Heard of since: then only this call is slow, and the computer is there.
        const ping = this.ctx.getWebSocketAutoResponseTimestamp(ws)?.getTime() ?? 0;
        if (!call.heard && ping < sentAt) ws.serializeAttachment({ ...(ws.deserializeAttachment() as Seat), quiet: Date.now() } satisfies Seat);
        done(null);
      };
      let timer = setTimeout(over, ANSWER_MS);
      const call = { ws, heard: false, done };
      this.calls.set(id, call);
      ws.send(JSON.stringify({ type: "call", id, ...m }));
    });
  }

  /** Whoever waits for this socket hears at once that no answer comes. */
  drop(ws: WebSocket, code?: number, reason?: string) {
    for (const c of [...this.calls.values()]) if (c.ws === ws) c.done(null);
    const { nonce = "" } = ws.deserializeAttachment() as Seat;
    clearTimeout(this.unproven.get(nonce) ?? null); // whoever hung up without proof keeps nothing awake
    this.unproven.delete(nonce);
    try {
      ws.close(code, reason);
    } catch {} // closed already
  }
}
