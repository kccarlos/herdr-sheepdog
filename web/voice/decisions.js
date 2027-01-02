// The open decisions of the projects, as cards beside the agents' questions
// while a voice call is on. Outside a call a decision stands in the list and is
// answered on the page of its project. It is never the called agent's own
// question, also when its lead is the one in the call: the daemon takes the
// answer on its own route only, so it needs a tap.

import { newIdempotencyKey } from './approvals.js';

const idOf = (project, n) => `decision:${project}/${n}`;
const full = (r) => [r.error, r.fix].filter(Boolean).join(' ');

/** act: app.js's. */
export function createDecisions({ act, refresh, changed, tell }) {
  const sent = new Map(); // by id: what was pressed here: { phase, option, error, body, key }

  async function post(project, n, body, option) {
    const id = idOf(project, n), was = sent.get(id);
    if (was && was.phase !== 'open') return;
    const words = JSON.stringify(body);
    // The same answer that got no reply goes with the same key: it counts once.
    const key = was?.lost && was.words === words ? was.key : newIdempotencyKey();
    sent.set(id, { phase: 'sending', option, words, key });
    changed();
    const r = await act(`/api/projects/${encodeURIComponent(project)}/decisions/${n}`, body, key);
    if (!r.error || r.code === 'unknown_item') { // or it was answered on another device
      sent.set(id, { phase: 'answered' });
      if (!r.error) tell(body.dismiss ? 'Dismissed.' : 'Your answer is with the lead.');
      refresh();
    } else if (r.code === 'unsure') sent.set(id, { phase: 'unsure', error: full(r) }); // it may have gone: not to be sent again
    else sent.set(id, { phase: 'open', lost: r.lost, words, key, error: `Not taken: ${full(r)}${r.lost ? ' Try again.' : ''}` });
    changed();
  }

  return {
    cards(app) {
      const open = (app?.projects || []).filter((p) => p.open_decision && !p.open_decision.answer && !p.archived);
      const cards = open.map(({ id: project, name, open_decision: d }) => {
        const id = idOf(project, d.n), { phase = 'open', option, error = '' } = sent.get(id) || {};
        const options = (d.options || []).map((label, i) => ({ index: i + 1, label }));
        return { phase, error, option: options[option], pending: { id, project, n: d.n, agent: name, question: d.text, reason: d.reason, created_at: d.at, options } };
      });
      for (const id of sent.keys()) if (!cards.some((c) => c.pending.id === id) && sent.get(id).phase !== 'sending') sent.delete(id);
      return cards.filter((c) => c.phase !== 'answered');
    },
    answer: (q, index) => post(q.project, q.n, { option: index - 1 }, index - 1),
    dismiss: (q) => post(q.project, q.n, { dismiss: true }),
    busy: () => [...sent.values()].some((x) => x.phase === 'sending'),
  };
}
