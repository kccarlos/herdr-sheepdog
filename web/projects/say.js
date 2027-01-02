// Words of yours to a thread that ended (dev/reference/ws-contract.md "Words to
// a thread that ended"): what stands at the foot of its page, and what became of
// the words that were sent from here. No DOM: app.js draws it. The cases, which
// the app shares, are internal/projects/testdata/thread-foot.json.

import { glyph, isOpen, sentence, voiceHref } from './parts.js';
import { esc } from '../static/markdown.js';

/** An older computer has no such route. Nothing is known of it until it answered. */
export const sayOffered = (features) => !features?.length || features.includes('project-thread-say');

// ---------------------------------------------------------------- what stands there

/** How a thread ended, in one short sentence. */
function endWords(run) {
  if (run.result && !run.earlier && /^(returned|closed)$/.test(run.status)) return run.checked ? 'Done.' : 'Returned, not checked yet.';
  if (run.status === 'failed') return 'It stopped with an error.';
  if (/^(stopped|closed)$/.test(run.status) && run.ended_by) return run.ended_by === 'owner' ? 'You stopped it.' : 'The lead stopped it.';
  return run.status === 'stopped' ? 'It was stopped.' : 'No result.';
}

/** The foot of a thread's page: { line, red, field, send }. trouble: why words from
 * here did not go; looking: nobody knows yet; slow: they take a while; writing:
 * words stand in the field, which stays under them also when the thread works. */
export function footOf(run, { trouble = '', looking = false, slow = false, writing = false } = {}) {
  const { say, said } = run, why = trouble || (say && said?.state === 'failed' ? sentence(said.why || 'It did not go') : ''); // trouble keeps the name of the computer as it is written
  if (say && !say.can) return { line: say.why || '', red: false, field: false, send: false };
  const field = say ? true : isOpen(run) && Boolean(writing || trouble || looking || slow);
  const now = looking ? 'No answer. Looking again…' : slow ? 'Sending…' : '';
  if (now || !field) return { line: now, red: false, field, send: false };
  const red = why ? 'Not sent: ' + why : '', shut = say ? say.blocked || '' : `${run.title} works already. Write to it in its chat.`;
  return { line: [red, red.includes(shut) ? '' : shut].filter(Boolean).join(' ') || endWords(run), red: Boolean(red), field, send: !shut };
}

/** Your last words to a thread as its page shows them: until a result has come after
 * them. What did not go is back in the field, or here when there is none. */
export function wordsOf(run) {
  const { said, say } = run;
  if (!said || (said.state === 'failed' ? !say || say.can : said.state !== 'waits' && run.result && !run.earlier)) return null;
  const under = { waits: 'Waits until it is ready', unsure: 'This may have reached it. Look at its chat.', failed: 'Not sent: ' + sentence(said.why) }[said.state] || '';
  return { text: said.text, under, red: said.state === 'failed' };
}
/** That it may have arrived, with the way to look. */
export const underHTML = (run, { under, red }, alive) => (!under ? '' : `<p class="under${red ? ' bad' : ''}">${run.said.state === 'unsure' && alive ? esc(under).replace('its chat', `<a href="${voiceHref(run.pane_id)}" data-k="look">its chat</a>`) : esc(under)}</p>`);

/** "…" of a thread that ended and whose agent is still there: the foot has the field. */
export function threadMenu(run, { alive = false, busy = '', archived = false } = {}) {
  if (!run.say || !alive) return '';
  const to = (part, icon, words) => `<a href="${voiceHref(run.pane_id, part)}" data-k="m-${part}">${glyph(icon)}<span class="grow">${words}</span></a>`;
  return `<div>${to('', 'speech', 'Chat')}${to('term', 'term', 'Terminal')}</div>`
    + (archived || run.status === 'closed' ? '' : `<div><button data-act="thread-close" data-run="${esc(run.id)}"${busy ? ' disabled' : ''} title="Its work and its files stay.">${glyph('stop')}<span class="grow">End agent</span></button></div>`);
}

// ---------------------------------------------------------------- what was sent

/** The words written to threads on this page. A message keeps its id until the
 * computer has it, and is never sent again by itself. key: project/thread.
 * send(key, body): one request, as act() answers; store(name, value): what this tab keeps. */
export function createSay({ send, store, newId, host, changed = () => {}, slowly = 1000 }) {
  const drafts = new Map(), on = new Map(); // by key: what is in the field; { state: 'going' | 'looking' | 'refused', … }
  const draft = (key) => { if (!drafts.has(key)) drafts.set(key, store('projects.draft.' + key) || ''); return drafts.get(key); };
  const write = (key, words) => { drafts.set(key, words); store('projects.draft.' + key, words); };
  const sent = (key) => { try { return JSON.parse(store('projects.sent.' + key)) || null; } catch (_) { return null; } };
  const busy = (key) => /^(going|looking)$/.test(on.get(key)?.state);

  return {
    draft, busy,
    /** You typed: why the last words did not go is not about these. */
    type(key, words) { write(key, words); if (on.get(key)?.state === 'refused') on.delete(key); },
    /** For footOf. */
    how(key) {
      const p = on.get(key);
      return { trouble: p?.state === 'refused' ? p.why : '', looking: p?.state === 'looking', slow: p?.state === 'going' && p.slow, writing: Boolean(draft(key)) };
    },

    /** The thread as it was read. read: the number of that reading, which began after
     * the words were lost when it is higher than theirs. True when the computer has the
     * words that stood in the field. */
    seen(key, run, read) {
      const p = on.get(key), mine = p || sent(key), { said, say } = run;
      if (mine && said?.id === mine.id && said.state !== 'failed') {
        const whole = draft(key).trim() === mine.text;
        if (whole) write(key, '');
        on.delete(key);
        store('projects.sent.' + key, '');
        return whole;
      }
      if (said?.state === 'failed' && store('projects.back.' + key) !== String(said.n)) { // once: then they are yours to change
        store('projects.back.' + key, String(said.n));
        if (!draft(key)) write(key, said.text);
      }
      if (p?.state === 'looking' && read > p.read) {
        if (said?.id === p.id && said.n !== p.n) on.delete(key); // it came, and failed: said has why
        else Object.assign(p, { state: 'refused', why: `${host()} did not answer.` });
      } else if (p?.state === 'refused') { // what it was about has gone
        const shut = !say || Boolean(say.blocked);
        if (shut) p.shut = true; else if (p.shut) on.delete(key);
      }
      return false;
    },

    /** One press, one request. reads(): the number of the last reading that has begun. */
    async send(key, run, reads) {
      const text = draft(key).trim(), was = sent(key), { said } = run;
      if (!text || busy(key)) return null;
      const id = said?.state === 'failed' && said.text === text ? said.id : was?.text === text ? was.id : newId();
      const p = { state: 'going', id, text, n: said?.id === id ? said.n : undefined };
      on.set(key, p);
      store('projects.sent.' + key, JSON.stringify({ id, text }));
      const wait = setTimeout(() => { p.slow = true; changed(); }, slowly);
      changed();
      const r = await send(key, { id, text });
      clearTimeout(wait);
      if (on.get(key) !== p) return r; // the page read meanwhile that it is there
      // Without a code it is no answer of the engine: a request that still waits, or something between.
      if (r.lost || (r.error && !r.code && !r.needsPairing && (r.status === 409 || r.status >= 500))) Object.assign(p, { state: 'looking', read: reads() });
      else if (r.error && !r.needsPairing) Object.assign(p, { state: 'refused', why: [r.error, r.fix].filter(Boolean).map(sentence).join(' ') });
      else on.delete(key);
      return r;
    },
  };
}
