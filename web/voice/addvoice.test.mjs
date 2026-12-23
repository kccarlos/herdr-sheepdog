// Unit tests for the line that offers a voice: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createAddVoice } from './addvoice.js';

const memory = () => { const m = {}; return { getItem: (k) => m[k] ?? null, setItem: (k, v) => { m[k] = v; } }; };
const app = { voice: { mode: 'off', no_voice: true } };
const open = [{ phase: 'open' }], answered = [{ phase: 'answered' }];
const here = { local: true, host: 'studio' };

test('the offer comes after the first answer, stays over a reload, and ends for good', () => {
  const store = memory();
  const line = createAddVoice(store);
  assert.equal(line.line(app, open, here), '');
  assert.match(line.line(app, answered, here), /href="\/setup"[^]*Not now/);
  assert.match(line.line(app, [], here), /Add a voice/, 'the answered card is gone');
  assert.match(createAddVoice(store).line(app, [], here), /Add a voice/);
  line.end();
  assert.equal(line.line(app, answered, here), '');
  assert.equal(createAddVoice(store).line(app, answered, here), '');
});

test('only for someone who chose no voice, and Setup opens only on the computer itself', () => {
  for (const voice of [undefined, { mode: 'off' }, { mode: 'gemini' }, { mode: 'gemini', setup_needed: true }]) assert.equal(createAddVoice(memory()).line({ voice }, answered, here), '');
  assert.equal(createAddVoice(memory()).line({ ...app, demo: true }, answered, here), '', 'the demo has no setup of its own');
  const phone = createAddVoice(memory()).line(app, answered, { local: false, host: '<mini>' });
  assert.match(phone, /open Setup on &lt;mini&gt;/);
  assert.doesNotMatch(phone, /href/);
  const throws = { getItem() { throw new Error('blocked'); }, setItem() { throw new Error('blocked'); } };
  assert.match(createAddVoice(throws).line(app, answered, here), /Add a voice/);
});
