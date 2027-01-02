import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { markOf } from './mark.js';

const states = JSON.parse(readFileSync(new URL('../../internal/projects/testdata/states.json', import.meta.url), 'utf8'));
const heads = (...names) => names.map((name, i) => ({ ...states.find((c) => c.name === name).head, id: 'p' + i }));

test('the link to the projects says the one thing that matters most', () => {
  const ready = heads('ready with new results');
  assert.deepEqual(markOf(heads('ready', 'a restart', 'a question of the lead')), ['needs_you', 'one needs you']);
  assert.deepEqual(markOf(heads('ready', 'a restart', 'the lead is gone after a restart')), ['pause', '2 wait for you']);
  assert.deepEqual(markOf(ready), ['checked', 'one is new']);
  assert.equal(markOf(ready, { p0: ready[0].ready_at }), null); // opened
  assert.equal(markOf(heads('threads work', 'stopped', 'not started', 'at the usage limit for now')), null);
});
