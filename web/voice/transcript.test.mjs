import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

// app.js touches the DOM on import, so only addTranscript's source is loaded.
const src = readFileSync(new URL('./app.js', import.meta.url), 'utf8');
const source = src.slice(src.indexOf('function addTranscript'), src.indexOf('function closeTranscript'));

test('a final transcript without text adds nothing to the line', () => {
  const state = { transcript: [] };
  const add = new Function('state', 'closeTranscript', 'trimTranscript', `${source}; return addTranscript;`)(state, () => {}, () => {});
  add('out', 'Done.', false);
  add('out', undefined, true); // the daemon leaves out empty text
  assert.deepEqual(state.transcript, [{ dir: 'out', text: 'Done.', final: true }]);
});
