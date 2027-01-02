import test from 'node:test';
import assert from 'node:assert/strict';
import { clock, findAgents, nowGroups, searchWords, callView, joinLive, conversationRows, micProblem, coalesce, progress, keepEvents, joinPage, nextSteps, readActivity, stateFor, stepOrder, workingFor } from './model.js';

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

test('sessions in one terminal are listed in place of the terminal, unless that needs the user', () => {
  const app = (group) => ({ agents: [{ ...agent('terminal', group), sessions: 2 }, agent('one', 'working'), agent('two', 'done')] });
  assert.deepEqual(stepOrder(app('not_running')), ['p-one', 'p-two']);
  const g = nowGroups({ agents: [agent('three', 'running')] });
  assert.deepEqual([names(g.running), names(g.not_running)], [['three'], []]);
  assert.deepEqual(stepOrder(app('needs_you')), ['p-terminal', 'p-one', 'p-two']);
});

test('a working agent says for how long, by whole minutes from its state_since', () => {
  const after = (s) => workingFor(new Date(T).toISOString(), T + s * 1000);
  assert.deepEqual([0, 59.9, 60, 3 * 60 + 59, 60 * 60, 65 * 60, 49 * 3600].map(after),
    ['Working…', 'Working…', 'Working for 1 min', 'Working for 3 min', 'Working for 1 h', 'Working for 1 h 5 min', 'Working for 2 days']);
  const said = (s) => stateFor(new Date(T).toISOString(), T + s * 1000);
  assert.deepEqual([59, 60, 3900, 190_000].map(said), ['now', '1 min', '1 h 5 min', '2 days'], 'the list and the header say the same time');
  assert.equal(stateFor(undefined, T), '');
  assert.deepEqual([after(-30), workingFor(undefined, T), workingFor('', T)], ['Working…', 'Working…', 'Working…']); // a clock that is ahead, and an old daemon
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

const event = (n, type, payload) => ({ id: item(n, 'x', '').id, ts: item(n, 'x', '').ts, type: 'voice.' + type, payload });
const reply = (n, more) => event(n, 'tool_result', { name: 'to_supervisor', spoken: 'Two agents work.', ...more });

test('three updates in a row become one row; a question, words or an urgent one do not join', () => {
  const push = (n, more) => item(n, 'push', 'Update ' + n, more);
  const rows = conversationRows([push(1), push(2), item(3, 'dog', 'Hello'), push(4), push(5), push(6), push(7, { urgency: 'interrupt' })], [], T).slice(1);
  assert.deepEqual(rows.map((r) => r.text), ['Update 1', 'Update 2', 'Hello', '3 agent updates', 'Update 7']);
  assert.deepEqual(rows[3].rows.map((r) => r.text), ['Update 4', 'Update 5', 'Update 6']);
});

test('an update nobody heard says so until it is spoken', () => {
  const held = (n) => event(n, 'push_held', { push_id: 'p' + n, text: 'Update ' + n, urgency: 'idle' });
  const items = [item(0, 'shepherd', 'Bye')];
  const away = readActivity([held(1), held(2), held(3), event(4, 'push_dropped', { push_id: 'p1' }), event(5, 'push_held', { text: 'x', urgency: 'silent' })]);
  assert.equal(conversationRows(items, [], T, [], away).at(-1).text, '3 updates while you were away');
  assert.deepEqual(nextSteps(items, [], away).map((s) => s.label), ['Catch me up']);
  assert.deepEqual(nextSteps([...items, item(6, 'shepherd', 'Hi')], [], away), []);
  const spoken = readActivity([held(1), event(2, 'push_released', { push_id: 'p1' })]);
  assert.equal(conversationRows(items, [], T, [], spoken).length, 2);
});

test('suggested replies are gone once the user speaks, a newer reply comes or the voice forgets', () => {
  const steps = (items, events, lines) => nextSteps(items, lines || [], readActivity(events)).map((s) => s.text);
  const asked = item(0, 'shepherd', 'What now?');
  const first = reply(1, { options: ['Start it', 'Not yet'] });
  assert.deepEqual(steps([asked], [first]), ['Start it', 'Not yet']);
  assert.deepEqual(steps([asked, item(2, 'dog', 'Two agents work.'), item(3, 'push', 'Done')], [first]), ['Start it', 'Not yet']);
  assert.deepEqual(steps([asked, item(2, 'shepherd', 'Not yet')], [first]), []);
  assert.deepEqual(steps([asked], [first], [{ dir: 'in', text: 'Start it', final: true, after: first.id }]), []);
  assert.deepEqual(steps([asked], [first, reply(2, { pending: true, spoken: '' })]), []);
  assert.deepEqual(steps([asked, item(2, 'notice', 'New conversation', { subkind: 'reset' })], [first]), []);
});

test('details go with the words the voice made of them, and to nobody else', () => {
  const rows = (items) => conversationRows(items, [], T, [], readActivity([reply(2, { detail: 'All 118 checks pass.' })])).map((r) => r.detail).filter(Boolean);
  assert.deepEqual(rows([item(1, 'shepherd', 'How is it?'), item(3, 'dog', 'It is done.')]), ['All 118 checks pass.']);
  assert.deepEqual(rows([item(1, 'shepherd', 'How is it?'), item(9, 'dog', 'Much later.')]), []);
  assert.deepEqual(rows([item(1, 'dog', 'Before.'), item(3, 'shepherd', 'And?')]).length, 1);
});

test('a refresh keeps the older pages, and leaves no hole after a long sleep', () => {
  const [a, b, c, d] = [1, 2, 3, 4].map((n) => item(n, 'dog', 'n' + n));
  const have = { items: [a, b, c], older: 7 };
  assert.deepEqual(joinPage(have, { items: [c, d], next_before: c.id }), { items: [a, b, c, d], older: 7 });
  assert.deepEqual(joinPage({ items: [a, b], older: 7 }, { items: [d], next_before: d.id }), { items: [d], older: d.id });
});

test('what this page has read of the voice stays when the daemon no longer has it, once and not without end', () => {
  const [a, b, c] = [1, 2, 3].map((n) => event(n, 'push_held', { push_id: 'p' + n, text: 'Done ' + n }));
  const kept = keepEvents(keepEvents([], [b, a]), [c, b]);
  assert.deepEqual(kept, [a, b, c]);
  assert.deepEqual(keepEvents(kept, [], 2), [b, c]);
});

test('a closed row of updates shows the newest two, urgent ones first', () => {
  const pushes = [['docs finished.', 'idle'], ['payments has exited.', 'interrupt'], ['search finished.', 'idle'], ['auth finished.', 'idle']];
  const peek = (list) => conversationRows([item(0, 'dog', 'Hi')], [], T, [], readActivity(list.map(([text, urgency], i) => event(i + 1, 'push_held', { push_id: 'p' + i, text, urgency })))).at(-1).peek;
  assert.deepEqual(peek(pushes), ['payments has exited.', 'auth finished.']);
  assert.deepEqual(peek(pushes.filter((p) => p[1] === 'idle')), ['search finished.', 'auth finished.']);
});

test('a microphone that nobody holds says how to close it', () => {
  const cap = (held) => callView({ on: true, open: true, voice: 'connected', hold: true, muted: false, held }).cap;
  assert.deepEqual([cap(true), cap(false)], ['Let go to send to Sheepdog', 'Tap the circle to send to Sheepdog']);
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

test('an answered question has the time of the answer', () => {
  const at = new Date(T + 4 * 60_000);
  const [, , row] = conversationRows([item(-1, 'dog', 'Hi'), item(0, 'approval', 'Run it?', { agent: 'a', resolution: 'confirmed', answer: 'Yes', answered_at: at.toISOString() })], [], T);
  assert.deepEqual([row.text, row.time], ['You answered a: Yes', clock(at.getTime())]);
});

test('an update that was kept and then spoken is one row, also when the event that says so is missing', () => {
  const held = readActivity([event(1, 'push_held', { push_id: 'p1', text: 'Docs are done.' })]);
  const rows = (items) => conversationRows([item(0, 'dog', 'Hi'), ...items], [], T, [], held).filter((r) => r.text === 'Docs are done.').length;
  assert.deepEqual([rows([]), rows([item(5, 'push', 'Docs are done.')])], [1, 1]);
  assert.equal(rows([item(0.5, 'push', 'Docs are done.')]), 2); // the same words about an earlier turn
});

test('the call strip says that speech goes to Sheepdog, also beside an agent', () => {
  const live = { on: true, open: true, voice: 'connected', muted: false };
  assert.deepEqual([callView(live).title, callView(live).cap], ['Sheepdog', 'Listening']);
  assert.equal(callView({ ...live, hold: true, muted: true }).cap, 'Hold the circle and talk to Sheepdog');
});

test('the order of the arrows: who asks, then the groups, the same whether a finished agent was read or not', () => {
  const agent = (pane_id, group, unread) => ({ pane_id, alias: pane_id, attention: { group, unread } });
  const app = (unread) => ({ agents: [agent('a', 'done', false), agent('b', 'done', unread), agent('w', 'working'), agent('q', 'working')] });
  const asked = [{ pane_id: 'q' }, { pane_id: 'f', factory: { project: 'notes' } }];
  assert.deepEqual(stepOrder(app(true), asked), ['q', 'w', 'a', 'b']);
  assert.deepEqual(stepOrder(app(false), asked), ['q', 'w', 'a', 'b']);
  assert.deepEqual(stepOrder(null), []);
});

// Catches: a field left out, the letters' case or a Chinese name not found, an
// agent hidden because its question is on a card, a factory worker let in.
test('the search finds the listed agents by name, title, space and folder', () => {
  const app = {
    agents: [
      { pane_id: 'a', alias: 'auth', title: 'Fix the  Login', workspace_label: 'Shop', cwd: '/Users/me/work/web-client/', attention: { group: 'needs_you' } },
      { pane_id: 'b', alias: 'b2', spoken: '退款 流程', cwd: '/Users/me/work', attention: { group: 'done' } },
      { pane_id: 'w', alias: 'auth-worker', labels: { 'sheepdog.project': 'p1' }, attention: { group: 'working' } },
    ],
    factory: [{ id: 'p1' }],
  };
  const find = (typed) => findAgents(app, searchWords(typed)).map(([a, group]) => a.pane_id + ' ' + group);
  for (const typed of ['AUTH', ' fix the login ', 'shop', 'web-cl']) assert.deepEqual(find(typed), ['a needs_you'], typed);
  assert.deepEqual(find('退款'), ['b done']);
  assert.deepEqual(find('users'), [], 'only the folder itself, not what it is in');
});
