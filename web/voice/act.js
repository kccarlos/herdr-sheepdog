// One thing done to an agent: the daemon's answer, or { error } in words, with
// its status and whether they are its own (said). With no answer at all it is
// `lost`: the same key can be sent again.

import { newIdempotencyKey } from './approvals.js';

export const createAct = (authedFetch, usual) => async (path, body, key = newIdempotencyKey(), method = 'POST', ms = usual) => {
  try {
    const r = await authedFetch(path, { method, headers: { 'Content-Type': 'application/json', 'Idempotency-Key': key }, body: JSON.stringify(body) }, ms);
    const m = await r.json().catch(() => ({}));
    return r.ok ? m : { status: r.status, said: Boolean(m.error), pane_id: m.pane_id, reason: m.reason, code: m.code, fix: m.fix, error: m.error || `Sheepdog answered with an error (${r.status}).` };
  } catch (_) {
    return { error: 'Sheepdog does not answer.', lost: true };
  }
};
