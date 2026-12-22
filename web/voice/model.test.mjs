import test from 'node:test';
import assert from 'node:assert/strict';
import { nowGroups, callView, joinLive, conversationRows, micProblem, coalesce, progress } from './model.js';

const agent = (alias, group, more = {}) => ({ pane_id: 'p-' + alias, alias, attention: { group, ...more.attention }, ...(more.labels ? { labels: more.labels } : {}) });
const names = (list) => list.map((a) => a.alias);
const T = Date.parse('2026-12-22T10:00:00Z');
const item = (n, kind, text, more = {}) => ({ id: (T + n * 60_000) * 1000, ts: new Date(T + n * 60_000).toISOString(), kind, text, ...more });

test('Now lists each agent once: a question card or a factory project stands for its agents', () => {
  const app = {
    factory: [{ id: 'notes' }],
    agents: [
      agent('zeta', 'working'), agent('alpha', 'working'), agent('pinned', 'working', { attention: { pinned: true } }),
      agent('asks', 'needs_you'), agent('stuck', 'needs_you'),
      agent('builder', 'working', { labels: { 'sheepdog.project': 'notes' } }),
      agent('read', 'done'), agent('unread', 'done', { attention: { unread: true } }),
    ],
  };
  const g = nowGroups(app, [{ pane_id: 'p-asks' }]);
  assert.deepEqual(names(g.working), ['pinned', 'alpha', 'zeta']);
  assert.deepEqual(names(g.needs_you), ['stuck']);
  assert.deepEqual(names(g.done), ['unread', 'read']);
});

test('the call strip never says it listens when nobody is heard', () => {
  const live = { on: true, open: true, wasOpen: true, voice: 'connected' };
  const s = (more) => callView({ ...live, ...more })?.s;
  assert.equal(s({}), 'listening');
  assert.equal(s({ muted: true }), 'muted');
  assert.equal(s({ open: false }), 'wait');
  assert.equal(s({ voice: 'reconnecting' }), 'wait');
  assert.equal(s({ voice: 'closed' }), 'paused');
  assert.equal(s({ thinking: true, speaking: true }), 'speaking');
  assert.equal(callView({ on: false }), null);
  assert.equal(callView({ on: false, paused: true }).act, 'Go on');
  const other = callView({ on: false, elsewhere: true, client: { platform: 'ios' } });
  assert.deepEqual([other.act, other.title], ['Talk here', 'Talking on the Sheepdog app']);
});

test('a spoken line shows once, from its first word to the history', () => {
  const old = item(0, 'dog', 'Yes');
  const line = { dir: 'out', text: 'Yes, two agents work', final: false, after: old.id + 60e6 };
  const part = item(2, 'dog', 'Yes, two');
  // While it is spoken the longer line shows, not the history's part.
  let j = joinLive([old, part], [line]);
  assert.deepEqual([j.items, j.lines], [[old], [line]]);
  // Once final the history has it. An older answer that starts alike is not its item.
  const done = { ...line, final: true };
  j = joinLive([old], [done]);
  assert.deepEqual(j.lines, [done]);
  const full = item(2, 'dog', 'Yes, two agents work');
  j = joinLive([old, full], [done]);
  assert.deepEqual([j.items, j.lines], [[old, full], []]);
});

test('the same words said twice stay two lines', () => {
  const first = item(1, 'shepherd', 'yes');
  const lines = [{ dir: 'in', text: 'yes', final: true, after: 0 }, { dir: 'in', text: 'yes', final: true, after: first.id }];
  assert.equal(joinLive([first], lines).lines.length, 1);
});

test('conversation rows: one day head, a question once, plumbing left out', () => {
  const rows = conversationRows([
    item(0, 'notice', 'Sheepdog started.', { subkind: 'start' }),
    item(1, 'shepherd', 'What is going on?'),
    item(2, 'notice', 'Voice session closed.', { subkind: 'closed' }),
    item(3, 'approval', 'Run the tests?', { agent: 'auth-fix', resolution: 'confirmed', answer: 'Yes' }),
    item(4, 'push', 'Run the tests?', { agent: 'auth-fix' }),
    item(5, 'notice', 'Sheepdog started.', { subkind: 'start' }),
  ], [], T);
  assert.deepEqual(rows.map((r) => r.k === 'day' ? 'day' : r.text), ['day', 'What is going on?', 'You answered auth-fix: Yes', 'Sheepdog restarted']);
});

test('a question that still waits is not called closed when another agent asks', () => {
  const asked = [item(1, 'approval', 'Run the tests?', { pending_id: 'a', resolution: 'replaced' })];
  assert.equal(conversationRows(asked, [], T, ['a']).length, 0);
  assert.equal(conversationRows(asked, [], T, []).at(-1).text, 'Closed without your answer: Run the tests?');
});

test('a refused microphone says what to do; another failure is not called one', () => {
  assert.match(micProblem({ name: 'NotAllowedError' }).title, /blocks the microphone/);
  assert.equal(micProblem(new Error('worklet')), null);
});

test('progress counts every stage of a project', () => {
  assert.deepEqual(progress({ counts: { done: 8, working: 2, queued: 10 } }), { done: 8, total: 20 });
  assert.deepEqual(progress({}), { done: 0, total: 0 });
});

test('coalesce reads again when something happened during a read', async () => {
  let reads = 0;
  let again;
  const run = coalesce(async () => {
    await null; // the read is under way
    if (++reads === 1) { run(); again = run(); }
  });
  await run();
  await again;
  assert.equal(reads, 2);
});

test('coalesce rests between reads, and what happens meanwhile is read once after', async () => {
  let reads = 0;
  let rested;
  const run = coalesce(async () => { reads++; }, () => new Promise((resolve) => { rested = resolve; }));
  await run();
  const later = run();
  run();
  await new Promise(setImmediate);
  assert.equal(reads, 1);
  rested();
  await later;
  assert.equal(reads, 2);
});

test('words that were not sent stay, also when later ones arrived', () => {
  const lines = [{ dir: 'in', text: 'one', final: true, failed: 'No answer.', no: 1, after: 0 }, { dir: 'in', text: 'two', final: true, no: 2, after: 0 }];
  assert.deepEqual(conversationRows([item(1, 'shepherd', 'two')], lines, T).slice(1).map((r) => [r.text, r.failed || '']), [['two', ''], ['one', 'No answer.']]);
});
