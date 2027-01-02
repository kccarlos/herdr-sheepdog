import { test } from 'node:test';
import assert from 'node:assert/strict';
import { stepAgent, voiceKeyAction } from './shortcuts.js';

test('? opens the keyboard shortcuts dialog, and ? or Esc closes it', () => {
  assert.deepEqual(voiceKeyAction({ key: '?' }, {}), { type: 'open-shortcuts' });
  assert.deepEqual(voiceKeyAction({ key: '?' }, { shortcutsOpen: true }), { type: 'close-shortcuts' });
  assert.deepEqual(voiceKeyAction({ key: 'Escape' }, { shortcutsOpen: true, canStop: true }), { type: 'close-shortcuts' });
  assert.equal(voiceKeyAction({ key: 'm' }, { shortcutsOpen: true, canMute: true }), null, 'other keys do nothing while shortcuts dialog is open');
});

test('typing in an input field keeps ?, m, and Space as text, while Esc still stops playback', () => {
  assert.equal(voiceKeyAction({ key: '?' }, { inField: true }), null);
  assert.equal(voiceKeyAction({ key: 'm' }, { inField: true, canMute: true }), null);
  assert.equal(voiceKeyAction({ key: ' ' }, { inField: true, canStop: true }), null);
  assert.deepEqual(voiceKeyAction({ key: 'Escape' }, { inField: true, canStop: true }), { type: 'stop' });
});

test('Space stops, M toggles mute, modifiers and open cards leave keys alone', () => {
  assert.deepEqual(voiceKeyAction({ key: ' ' }, { canStop: true }), { type: 'stop', preventDefault: true });
  assert.deepEqual(voiceKeyAction({ key: ' ' }, { canStop: false }), { type: 'ignore', preventDefault: true });
  assert.deepEqual(voiceKeyAction({ key: 'm' }, { canMute: true }), { type: 'toggle-mute' });
  assert.deepEqual(voiceKeyAction({ key: 'M' }, { canMute: true }), { type: 'toggle-mute' });
  assert.equal(voiceKeyAction({ key: 'm' }, { canMute: false }), null);
  assert.equal(voiceKeyAction({ key: '?', metaKey: true }, {}), null);
  assert.equal(voiceKeyAction({ key: '?', ctrlKey: true }, {}), null);
  assert.equal(voiceKeyAction({ key: '?' }, { cardOpen: true }), null);
});

test('1-9 answers the primary open question unless hidden by shortcuts, card, auth gate, or a field', () => {
  const q = {
    id: 'ap-1',
    kind: 'answer_prompt',
    options: [
      { index: 1, label: 'Yes' },
      { index: 2, label: 'No' },
    ],
  };
  const cards = [{ pending: q, phase: 'open' }];

  assert.deepEqual(voiceKeyAction({ key: '2' }, { cards }), {
    type: 'answer-approval',
    question: q,
    option: q.options[1],
    preventDefault: true,
  });
  assert.equal(voiceKeyAction({ key: '2' }, { cards, shortcutsOpen: true }), null);
  assert.equal(voiceKeyAction({ key: '2' }, { cards, cardOpen: true }), null);
  assert.equal(voiceKeyAction({ key: '2' }, { cards, authOpen: true }), null);
  assert.equal(voiceKeyAction({ key: '2' }, { cards, inField: true }), null);
  assert.equal(voiceKeyAction({ key: '2', ctrlKey: true }, { cards }), null);
  assert.equal(voiceKeyAction({ key: '9' }, { cards }), null);
  assert.equal(voiceKeyAction({ key: '2', repeat: true }, { cards }), null, 'a key held down answers once');
});

test('/ types, T talks and the arrows step, but never while somebody types or a dialog is open', () => {
  const all = { canTalk: true, canStep: true };
  assert.deepEqual(voiceKeyAction({ key: '/' }, all), { type: 'type', preventDefault: true });
  assert.deepEqual(voiceKeyAction({ key: 't' }, all), { type: 'talk' });
  assert.deepEqual(voiceKeyAction({ key: 'ArrowDown' }, all), { type: 'step-agent', by: 1, preventDefault: true });
  assert.deepEqual(voiceKeyAction({ key: 'ArrowUp' }, all), { type: 'step-agent', by: -1, preventDefault: true });
  for (const key of ['/', 't', 'ArrowDown']) {
    for (const off of [{ inField: true }, { cardOpen: true }, { authOpen: true }, { shortcutsOpen: true }]) {
      assert.equal(voiceKeyAction({ key }, { ...all, ...off }), null, key + ' ' + JSON.stringify(off));
    }
    for (const mod of ['ctrlKey', 'metaKey', 'altKey', 'isComposing']) assert.equal(voiceKeyAction({ key, [mod]: true }, all), null, key + ' ' + mod);
  }
  assert.equal(voiceKeyAction({ key: 't', repeat: true }, all), null, 'a key held down starts one call');
  assert.equal(voiceKeyAction({ key: 't' }, {}), null, 'in a call T does nothing');
  assert.equal(voiceKeyAction({ key: 'ArrowDown' }, {}), null, 'elsewhere the arrows scroll');
  assert.equal(voiceKeyAction({ key: 'ArrowDown', shiftKey: true }, all), null);
});

test('a held arrow opens one agent, and scrolls nothing', () => {
  assert.deepEqual(voiceKeyAction({ key: 'ArrowDown', repeat: true }, { canStep: true }), { type: 'ignore', preventDefault: true });
});

test('the arrows open the next pane in the order given, wrap around, and leave the keyboard on its row', () => {
  let open = '';
  const seen = [];
  const rows = [{ pane: 'a' }, { agent: 'b' }, { agent: 'c' }].map((dataset) => ({ dataset, focus: () => seen.push(dataset.pane || dataset.agent) }));
  const list = { querySelectorAll: () => rows };
  const step = (by) => stepAgent(list, ['a', 'b', 'c'], by, open, (pane) => { open = pane; });
  for (const by of [1, 1, 1, 1]) step(by);
  assert.deepEqual(seen, ['a', 'b', 'c', 'a']);
  step(-1);
  assert.equal(open, 'c');
  open = '';
  step(-1);
  assert.equal(open, 'c', 'up with nothing open takes the last');
  stepAgent(list, [], 1, '', () => assert.fail('no agents: nothing opens'));
});

// Catches: Esc that ends or stops something while it should only make the call small.
test('Esc makes the large call small, and stops nothing in a call', () => {
  const esc = { key: 'Escape' };
  assert.equal(voiceKeyAction(esc, { callLarge: true, canStop: false }).type, 'call-small');
  assert.equal(voiceKeyAction(esc, { canStop: false }), null);
});

test('N goes to the next agent only while the line is there, and never from a field', () => {
  const n = (more, event) => voiceKeyAction({ key: 'n', ...event }, { canNext: true, ...more })?.type;
  assert.equal(n(), 'next-question');
  for (const [more, event] of [[{ canNext: false }], [{ inField: true }], [{ cardOpen: true }], [{}, { repeat: true }], [{}, { metaKey: true }]]) assert.equal(n(more, event), undefined);
});
