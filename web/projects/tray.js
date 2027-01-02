// The files that go with the next message to the lead, by project.

import { esc } from '../static/markdown.js';
import { newIdempotencyKey } from '../voice/approvals.js';

/** at(): the open project, { id, pane: its lead's, can: whether it takes files }. */
export function createTray({ authedFetch, host, paint, ms, at }) {
  const trays = new Map();
  let no = 0;
  const all = () => trays.get(at().id) || [];
  return {
    all,
    async add(files) {
      const { id, pane, can } = at();
      if (!can) return;
      for (const file of files) {
        const it = { no: ++no, name: file.name || 'Picture', file };
        trays.set(id, [...(trays.get(id) || []), it]);
        paint();
        const body = new FormData();
        body.append('file', file, it.name);
        try {
          const r = await authedFetch(pane ? `/api/agents/${encodeURIComponent(pane)}/attachments` : '/api/attachments', { method: 'POST', headers: { 'Idempotency-Key': newIdempotencyKey() }, body }, ms);
          const got = await r.json().catch(() => ({}));
          if (r.ok) it.path = got.path; else it.error = got.error || 'not taken';
        } catch (_) { it.error = `${host()} does not answer`; }
        paint();
      }
    },
    drop(n) { trays.set(at().id, all().filter((f) => f.no !== n)); paint(); },
    /** The paths of those that are there, for the message that goes now. */
    take() { const paths = all().filter((f) => f.path).map((f) => f.path); trays.delete(at().id); return paths; },
    html: () => all().map((f) => `<span class="chip${f.error ? ' bad' : ''}"><span class="cut">${esc(f.name)}${f.error ? ': ' + esc(f.error) : f.path ? '' : ', on its way'}</span><button type="button" data-drop="${f.no}" aria-label="Remove ${esc(f.name)}">×</button></span>`).join(''),
  };
}
