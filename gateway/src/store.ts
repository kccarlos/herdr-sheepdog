// What one computer keeps, in its own Durable Object, where a write counts at
// once. The OAuth library expects KV, where a change can take a minute to be
// seen: a renewal right after a sign-in fails, a one-time thing works twice.

interface Row {
  v: unknown;
  /** Unix seconds; a row past it does not exist. */
  exp: number;
  meta?: unknown;
}

const now = () => Date.now() / 1000;

export class Store {
  constructor(private kv: SyncKvStorage) {}

  row(key: string): Row | null {
    const r = this.kv.get<Row>(key);
    return r && r.exp > now() ? r : null;
  }

  put(key: string, v: unknown, exp: number, meta?: unknown) {
    this.kv.put<Row>(key, { v, exp, meta });
  }

  /** Counts one more in a fixed window, which survives hibernation. False: over the limit. */
  within(key: string, limit: number, per: number): boolean {
    if (this.full(key, limit)) return false;
    const r = this.row(key) ?? { v: 0, exp: now() + per };
    this.put(key, (r.v as number) + 1, r.exp);
    return true;
  }

  full(key: string, limit: number): boolean {
    return ((this.row(key)?.v as number) ?? 0) >= limit;
  }

  drop(key: string) {
    this.kv.delete(key);
  }

  /** Deletes the expired rows and says when the next one ends; 0: none is left. */
  sweep(): number {
    let next = Infinity;
    for (const [key, r] of [...this.kv.list<Row>()]) {
      if (r.exp > now()) next = Math.min(next, r.exp);
      else this.kv.delete(key);
    }
    return next === Infinity ? 0 : next;
  }

  /** The four KV methods the OAuth library uses, on this storage. */
  asKV(): KVNamespace {
    const P = "oauth:";
    const four = {
      get: async (key: string, how?: "json" | "text" | { type?: "json" | "text" }) => {
        const v = this.row(P + key)?.v as string | undefined;
        if (v === undefined) return null;
        return (typeof how === "string" ? how : how?.type) === "json" ? JSON.parse(v) : v;
      },
      put: async (key: string, value: string, o: { expiration?: number; expirationTtl?: number; metadata?: unknown } = {}) => {
        const exp = o.expiration ?? now() + (o.expirationTtl ?? NaN);
        // Nothing may stay for ever: a computer that is gone must empty itself.
        if (typeof value !== "string" || !(exp > 0)) throw new TypeError("the gateway stores text that expires");
        this.put(P + key, value, exp, o.metadata);
      },
      delete: async (key: string) => this.drop(P + key),
      list: async (o: { prefix?: string; limit?: number; cursor?: string } = {}) => {
        const limit = o.limit ?? 1000;
        // The cursor is the last key seen, so deleting while listing skips nothing.
        const rows = [...this.kv.list<Row>({ prefix: P + (o.prefix ?? ""), limit: limit + 1, ...(o.cursor && { startAfter: o.cursor }) })];
        const page = rows.slice(0, limit);
        const keys = page.filter(([, r]) => r.exp > now()).map(([k, r]) => ({ name: k.slice(P.length), expiration: Math.floor(r.exp), metadata: r.meta }));
        return rows.length > limit ? { keys, list_complete: false, cursor: page[limit - 1][0] } : { keys, list_complete: true };
      },
    };
    // Any other KV method is missing on purpose, so a new library version that needs one fails loudly.
    return four as unknown as KVNamespace;
  }
}
