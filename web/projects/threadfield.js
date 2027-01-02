// The field at the foot of a thread that ended: draws what say.js knows, and
// sends. app.js has the page around it.

import { newIdempotencyKey } from '../voice/approvals.js';
import { createSay, footOf, sayOffered } from './say.js';

const SLOW_MS = 1000;
const STILL_MS = 500; // what has changed its meaning takes no press for so long
const enc = encodeURIComponent;

/** at(): the project and the thread that are open; here(): what this browser may and can;
 * read(id): the number of the reading the project is from, reads(): of the last one that has begun. */
export function createThreadField({ $, act, store, tell, paint, host, grow, refresh, took, at, here, read, reads }) {
  const words = createSay({ newId: newIdempotencyKey, host, changed: paint, slowly: SLOW_MS, store: (name, value) => store('session', name, value),
    send: (key, body) => { const [id, run] = key.split('/'); return act(`/api/projects/${enc(id)}/threads/${enc(run)}/say`, body); } }); // act makes a new Idempotency-Key for each press
  const keyOf = (v, run) => v.id + '/' + run.id;
  let foot = { field: false, send: false }, lineWas = '', means = { key: '', at: -1e9 }; // since when the foot means what it means

  const ready = () => foot.field && foot.send && !here().offline && Boolean($('thread-words').value.trim());
  function draw(v, run, is) {
    const box = $('thread-words'), writes = document.activeElement === box;
    foot = { field: false, send: false, line: '', red: false };
    if (run && sayOffered(here().features)) {
      const key = keyOf(v, run), went = words.seen(key, run, read(v.id));
      if (went) tell('It opens again with your words.');
      foot = footOf(run, { ...words.how(key), ...(writes && !went && box.of === key && { writing: true }) });
      if (box.of !== key || box.value !== words.draft(key)) { [box.of, box.value] = [key, words.draft(key)]; grow(box); }
      box.readOnly = words.busy(key);
      box.placeholder = 'Message ' + run.title;
      box.setAttribute('aria-label', 'Message ' + run.title);
    }
    const field = foot.field && here().paired, on = ready();
    $('detail-say').hidden = !field && !foot.line;
    $('thread-field').hidden = !field;
    $('detail-line').textContent = foot.line;
    $('detail-line').hidden = !foot.line;
    $('detail-line').classList.toggle('bad', foot.red);
    $('thread-send').classList.toggle('on', on);
    $('thread-send').setAttribute('aria-disabled', String(!on));
    if (writes && !field) $('detail-title').focus({ preventScroll: true });
    const line = is + ' ' + foot.line;
    if (foot.red && line !== lineWas) tell(foot.line);
    lineWas = line;
    const now = [is, field, $('detail-foot').shown].join('\n');
    if (means.key !== now) means = { key: now, at: performance.now() };
  }

  async function send() {
    const { v, run } = at();
    if (!run || !ready()) return;
    const r = await words.send(keyOf(v, run), run, reads);
    if (!r) return;
    if (r.got) took(v.id, r.got); else if (r.needsPairing) $('pair-code').focus(); else refresh(); // what stands there may be old, or the words are there
    paint();
  }
  $('detail-say').addEventListener('submit', (e) => { e.preventDefault(); send(); });
  $('thread-words').addEventListener('input', () => { const t = $('thread-words'); grow(t); words.type(t.of, t.value); paint(); });

  return {
    paint: draw,
    shown: () => foot.field,
    /** An impatient second press was for what stood there before. */
    justTurned: (e) => e.timeStamp - means.at < STILL_MS,
  };
}
