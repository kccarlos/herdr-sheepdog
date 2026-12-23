// Unit tests for the Assistants row's words: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { row, progress } from './assistants.js';

const MIN = 60000;
const old = { id: 'c1', assistant: 'claude', since: '2026-12-22T10:42:00Z' };
const answer = (request, ...connections) => ({ computer: 'Studio', offers: ['claude'], connections, request });

test('the row says what is connected, and what is wrong in the words of the daemon', () => {
  assert.equal(row(answer()).line, '');
  assert.match(row(answer(undefined, old)).line + row(answer(undefined, old)).note, /^✓ ClaudeConnected .*22/);
  assert.equal(row({ ...answer(undefined, old), problem: 'The gateway is not answering.' }).bad, 'The gateway is not answering.');
  assert.deepEqual([row(answer(undefined, old, { ...old, assistant: 'muse' })).line, row(answer(undefined, old, old)).note], ['✓ Claude, Meta Muse', ''], 'one time for two');
  assert.match(row(answer({ opened_at: old.since })).note, /^A sign-in from .* is still open/);
  assert.doesNotMatch(row(answer({ opened_at: old.since, ended: 'used' })).note, /still open/);
  assert.deepEqual([row({ code: 'files_damaged' }).bad, row({ code: 'files_damaged' }).code], ['✗ The list cannot be read.', 'sheepdog doctor']);
});

test('a sign-in ends with its reason, and only a new connection is a success', () => {
  const at = 1000 * MIN;
  const signIn = (...before) => ({ at, before, old: before[0] });
  const open = { opened_at: 'now' };
  const ended = (word) => progress(signIn(), answer({ ...open, ended: word }), at);
  assert.equal(progress(signIn('c1'), answer(open, old), at).text, 'Waiting for you to press Allow…', 'the old connection is no success');
  assert.ok(progress(signIn('c1'), answer(undefined, { ...old, id: 'c2' }), at).connected);
  for (const [assistant, want] of [['claude', /^Nothing yet\. In Claude, press Confirm and add/], ['muse', /^Nothing yet\. In Meta Muse, press Connect, then add the Client ID/], ['chatgpt', /^Nothing yet\. In ChatGPT, press Create as a plugin/], ['gemini', /^Nothing yet\. In Gemini, press Next, then Connect/]]) assert.match(progress(signIn(), answer({ ...open, assistant }), at + 2 * MIN).text, want);
  assert.deepEqual(progress(signIn(), answer(open), at + 15 * MIN), { over: true, text: 'The link is too old.' });
  assert.equal(ended('declined').text, 'You pressed “Not this one”. Nothing was connected.');
  for (const word of ['two', 'constructor']) assert.deepEqual(ended(word), { over: true, text: 'The sign-in ended.' });
  assert.ok(progress(signIn(), answer(), at).over, 'the daemon forgot it');
  const s = signIn();
  progress(s, answer(open), at);
  assert.ok(progress(s, answer({ opened_at: 'later' }), at).over, 'another device opened its own');
});

test('Allowed but not finished: it says so after a minute, and whether the old connection is gone', () => {
  const used = { assistant: 'claude', opened_at: 'now', ended: 'used' };
  for (const [left, want] of [[[old], 'Claude did not finish.'], [[{ ...old, id: 'g1', assistant: 'grok' }], 'Claude did not finish, and the old connection has ended.']]) {
    const s = { at: 0, before: ['c1', 'g1'], old: 'c1' };
    assert.deepEqual(progress(s, answer(used, ...left), 20 * MIN), { text: 'Allowed. Waiting for Claude…' });
    assert.deepEqual(progress(s, answer(used, ...left), 21 * MIN), { over: true, text: want });
  }
});
