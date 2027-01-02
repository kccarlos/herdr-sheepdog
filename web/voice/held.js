// A message that waits in Sheepdog until the agent is done: the second way to
// send while an agent works, and the message above the field until it goes. The
// daemon keeps and sends it (dev/reference/ws-contract.md "Held message").

import { newIdempotencyKey } from './approvals.js';

const $ = (id) => document.getElementById(id);

/** agent: the one on the screen; put: gives an agent's field words to go on with;
 * arrived: takes words out of it; shows: shows words on their way in its chat. */
export function createHeld({ state, agent, waits = () => false, act, note, showError, refresh, put, arrived, shows }) {
  let busy = false;
  let last = {}; // what got no answer: the same again is not done twice

  function paint() {
    const a = agent(), held = a?.held_message;
    $('held').hidden = !held;
    $('held-text').textContent = held?.text || '';
    if ($('held-line').textContent !== (held?.line || '')) $('held-line').textContent = held?.line || ''; // said once
    $('held-buttons').disabled = busy;
    $('held-buttons').hidden = Boolean(state.offline); // it can only be read
    $('held').classList.toggle('pale', Boolean(state.offline));
    $('btn-when-done').hidden = !(a?.state === 'working' && !a.view_only && !state.offline && !waits(a.pane_id) && $('text-input').value.trim() && state.features?.includes?.('held-message'));
    $('btn-when-done').disabled = busy;
  }

  async function post(a, what, body) {
    const to = '/api/agents/' + encodeURIComponent(a.pane_id) + what, same = to + JSON.stringify(body);
    if (last.same !== same) last = { same, key: newIdempotencyKey() };
    busy = true;
    paint();
    const r = await act(to, body, last.key);
    if (!r.lost) last = {};
    busy = false;
    refresh();
    paint();
    return r;
  }

  async function hold() {
    const a = agent(), text = $('text-input').value.trim();
    if (!a || !text) return;
    const r = await post(a, '/held', { text });
    if (r.error) return showError('Not held. ' + r.error);
    arrived(a.pane_id, text);
  }

  async function take(edit) {
    const a = agent(), held = a?.held_message;
    if (!held) return;
    const r = await post(a, '/held/take', { id: held.id });
    if (r.error) return showError(r.error);
    if (edit) put(a.pane_id, r.text);
  }

  async function sendNow() {
    const a = agent(), held = a?.held_message;
    if (!held) return;
    const went = shows(held.text);
    const r = await post(a, '/held/send', { id: held.id });
    if (went) went(!r.error);
    if (r.error) return showError('Not sent. ' + r.error);
    note(r.spoken || 'Sent.');
  }

  for (const [id, does] of [['btn-when-done', hold], ['held-edit', () => take(true)], ['held-delete', () => take(false)], ['held-send', sendNow]]) {
    $(id).addEventListener('click', () => { if (!busy) does(); });
  }
  return { paint };
}
