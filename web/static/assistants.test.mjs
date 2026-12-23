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
  const signIn = (...before) => ({ assistant: 'claude', at, before, old: before[0] });
  const open = { opened_at: 'now' };
  const ended = (word) => progress(signIn(), answer({ ...open, ended: word }), at);
  assert.equal(progress(signIn('c1'), answer(open, old), at).text, 'Not finished yet. In Claude, press Connect, then Allow on the page that opens.', 'the old connection is no success');
  assert.ok(progress(signIn('c1'), answer(undefined, { ...old, id: 'c2' }), at).connected);
  assert.equal(progress(signIn('c1'), answer(open, old, { ...old, id: 'g1', assistant: 'grok' }), at).connected, undefined, 'another one connected elsewhere');
  for (const [assistant, want] of [['claude', 'Claude, press Connect'], ['muse', 'Meta Muse, press Add'], ['chatgpt', 'ChatGPT, press Continue to Sheepdog'], ['grok', 'Grok, press Add MCP'], ['gemini', 'Gemini, press Agree and continue']]) assert.equal(progress({ ...signIn(), assistant }, answer(open), at + 2 * MIN).text, `Not finished yet. In ${want}, then Allow on the page that opens, in the browser where you opened the link.`);
  for (const left of [open, undefined]) assert.deepEqual(progress({ ...signIn(), opened: 'now' }, answer(left), at + 15 * MIN), { over: true, text: 'Not finished: you did not get to Allow, and the link is too old. Start again for a new one.' });
  assert.equal(ended('declined').text, 'You pressed “Not this one”. Nothing was connected.');
  for (const word of ['two', 'constructor']) assert.deepEqual(ended(word), { over: true, text: 'The sign-in ended.' });
  assert.ok(progress(signIn(), answer(), at).over, 'the daemon forgot it');
  const s = signIn();
  progress(s, answer(open), at);
  assert.ok(progress(s, answer({ opened_at: 'later' }), at).over, 'another device opened its own');
});

test('Allowed but not finished: it says so after a minute, and whether the old connection is gone', () => {
  const used = { assistant: 'claude', opened_at: 'now', ended: 'used' };
  for (const [left, want] of [[[old], 'You pressed Allow, but Claude did not finish. Start again for a new link.'], [[{ ...old, id: 'g1', assistant: 'grok' }], 'You pressed Allow, but Claude did not finish, and the old connection has ended. Start again for a new link.']]) {
    const s = { assistant: 'claude', at: 0, before: ['c1', 'g1'], old: 'c1' };
    assert.deepEqual(progress(s, answer(used, ...left), 20 * MIN), { allowed: true, text: 'Not finished yet: waiting for Claude. Leave its page open.' });
    assert.deepEqual(progress(s, answer(used, ...left), 21 * MIN), { allowed: true, over: true, text: want });
    assert.equal(progress(s, answer(undefined, ...left), 30 * MIN).text, want, 'forgotten once the daemon forgot the request');
  }
});
