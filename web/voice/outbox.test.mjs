// What stands under each waiting message, and when one goes (outbox.js). The page
// around it, with its tabs and locks, is in app.test.mjs.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createOutbox, needs, nextOf, outboxRows, rowHTML, situation } from './outbox.js';

const NOW = 1_800_000_000_000, MIN = 60_000;
const m = (id, more = {}) => ({ id, text: 'words ' + id, written: NOW - MIN, state: 'waits', mine: true, ...more });
const rows = (list, more) => outboxRows(list, { now: NOW, host: 'Work Mac', ...more });
const lines = (list, more) => rows(list, more).map((r) => r.line);
const here = (more) => ({ s: { here: true, ...more } });

// Catches a wrong line, one line under each, and a promise that an old message goes by itself.
test('without an answer one line speaks for all that wait', () => {
  const offline = { offline: true };
  assert.deepEqual(lines([m('a')], offline), ['Goes when Work Mac is connected. Keep Sheepdog open.']);
  assert.deepEqual(lines([m('a'), m('b')], offline), ['', '2 messages go when Work Mac is connected. Keep Sheepdog open.']);
  assert.deepEqual(lines([m('a', { written: NOW - 11 * MIN }), m('b')], offline), ['', 'Not sent. Sheepdog asks you when Work Mac is connected.']);
  assert.deepEqual(rows([m('a', { state: 'unsure' })], offline)[0].can, false, 'a tap could only fail');
});

test('each state with an answer: its line and its buttons', () => {
  const one = (x, more) => { const r = rows([x], more)[0]; return [r.line, r.above, r.last]; };
  assert.deepEqual(one(m('a'), here({ asks: true })), ['Goes after your answer.', [], ['edit', 'delete']]);
  assert.deepEqual(one(m('a'), here({ holds: true })), ['Goes when the agent is done.', [], ['edit', 'delete']]);
  assert.deepEqual(one(m('a', { state: 'going' }), here()), ['Sending…', [], []]);
  assert.deepEqual(one(m('a', { written: NOW - 25 * MIN }), here()), ['Written 25 min ago. Send it now?', ['send'], ['edit', 'delete']]);
  assert.deepEqual(one(m('a', { state: 'unsure' }), here()), ['This may have arrived. Look in the chat first.', ['again'], ['delete']]);
  const refused = m('a', { state: 'refused', why: 'It waits at a prompt.', status: 409 });
  assert.deepEqual(one(refused, here()), ['Not sent. It waits at a prompt.', ['try'], ['edit', 'delete']]);
  assert.deepEqual(one(refused, here({ unread: true }))[1], ['term', 'try']);
  assert.deepEqual(one(m('a'), { s: { here: false } }), ['This agent closed.', [], ['copy', 'delete']]);
});

test('a later message waits for one that asks, or is edited', () => {
  const old = { written: NOW - 25 * MIN };
  assert.deepEqual(lines([m('a', old), m('b', old)], here()), ['Written 25 min ago. Send it now?', 'Goes after the one above.']);
  assert.deepEqual(lines([m('a'), m('b')], { ...here(), editing: 'a' }), ['', 'Goes after the one above.']);
});

// Catches one that goes late, twice, out of order, or from the tab that only has a copy.
test('only a fresh message of this page goes by itself, and only the first', () => {
  const next = (list, more = {}) => nextOf(list, { offline: false, s: { here: true }, now: NOW, ...more })?.id;
  assert.equal(next([m('a', { written: NOW - 9 * MIN }), m('b')]), 'a');
  for (const [what, list, more] of [
    ['old', [m('a', { written: NOW - 11 * MIN }), m('b')]], ['from the future: the clock went back', [m('a', { written: NOW + 5 * MIN })]], ['once too old', [m('a', { late: true })]],
    ['not this page’s', [m('a', { mine: false })]], ['its lock is not known yet', [m('a', { mine: undefined })]], ['on its way', [m('a', { state: 'going' }), m('b')]], ['unsure', [m('a', { state: 'unsure' }), m('b')]],
    ['offline', [m('a')], { offline: true }], ['a question', [m('a')], here({ asks: true })], ['one is held', [m('a')], here({ holds: true })], ['closed', [m('a')], { s: { here: false } }], ['edited', [m('a'), m('b')], { editing: 'a' }],
  ]) assert.equal(next(list, more), undefined, what);
});

test('the agent as the state describes it; a later one in the pane is another', () => {
  const x = { pane: 'p', seen: 't1' }, a = { pane_id: 'p', first_seen: 't1', state: 'blocked' };
  assert.deepEqual(situation(x, { agents: [a], questions: [{ pane_id: 'p', kind: 'answer_prompt', options: [{}] }] }), { here: true, asks: true, unread: false, holds: false });
  assert.equal(situation(x, { agents: [a] }).unread, true);
  assert.equal(situation(x, { agents: [a], questions: [{ pane_id: 'p', kind: 'answer_prompt' }] }).unread, true, 'nothing to press here');
  assert.equal(situation(x, { agents: [{ ...a, last_block: { answered: true } }] }).asks, true, 'its answer is on the way');
  assert.deepEqual([situation(x, { agents: [{ ...a, last_block: { answered: true, unread: true } }] })].map((s) => [s.asks, s.unread]), [[false, true]], 'the answer was to an earlier one');
  assert.equal(situation(x, { agents: [{ ...a, held_message: {} }] }).holds, true);
  assert.equal(situation(x, { agents: [{ ...a, first_seen: 't2' }] }).here, false);
});

test('commands and pictures cannot wait; a path is no command', () => {
  assert.equal(needs(' /compact'), 'Commands need a connection.');
  assert.equal(needs('look at /data/attachments/p/a.png'), 'Pictures need a connection.');
  assert.equal(needs('/Users/me/notes.txt is empty') + needs('use 1/2'), '');
});

test('words and reasons are text, not HTML', () => {
  // The minutes turn in place (put), and a reader does not say the line again with each.
  assert.match(rowHTML({ id: 'a', text: 'x', line: 'Written 25 min ago. Send it now?', above: [], last: [], can: true }), /Written <span aria-live="off"><time>25 min<\/time><\/span> ago\. Send/);
  const html = rowHTML(rows([m('a', { text: '<img src=x>', state: 'refused', why: '<b>no</b>' })], here())[0]);
  assert.ok(!html.includes('<img') && !html.includes('<b>no'), html);
});

/** An outbox on a stand-in daemon. act answers with what `answer` gives; on: what the chat's box hears. */
function make({ kept = {}, full = false, answer = () => ({}), chat = [] } = {}) {
  const t = { now: NOW, sent: [], keys: [], field: '', kept, full, answer, chat, disk: [], on: {} };
  t.state = { host: 'Work Mac', offline: true, appState: { agents: [{ pane_id: 'p', first_seen: 't1', state: 'idle', alias: 'payments' }] } };
  t.box = createOutbox({
    state: t.state, clock: () => t.now, box: { addEventListener: (e, f) => { t.on[e] = f; } }, locks: undefined, changed() { t.told = true; },
    storage: { getItem: (k) => t.kept[k] ?? null, setItem(k, v) { if (t.full) throw new Error('full'); t.kept[k] = v; }, removeItem(k) { delete t.kept[k]; } },
    act: async (_, body, key) => { t.sent.push(body.text); t.seen = body.first_seen; t.keys.push(key); t.disk.push(t.kept['sheepdog.outbox']); return t.answer(body); },
    read: async () => { t.meanwhile?.(); return { items: t.chat.slice() }; }, field: (v) => (v === undefined ? t.field : (t.field = v)),
  });
  t.rest = () => new Promise((resolve) => { setImmediate(() => setImmediate(() => setImmediate(resolve))); });
  t.back = async () => { t.state.offline = false; t.box.look(); await t.rest(); };
  t.lines = () => t.box.draw('p', { items: [{ id: 1, line: 1, kind: 'user', text: 'x' }], known: true }, {}).filter((r) => r.key[0] === 'o').map((r) => r.html());
  t.ids = () => JSON.parse(t.kept['sheepdog.outbox'] || '{"list":[]}').list.map((x) => x.id);
  return t;
}

// Rule 1.9 for the page: one try, the message's own id as its key, going on the disk before it leaves.
test('no answer: one request, then the user decides, with the same key', async () => {
  const t = make({ answer: () => ({ error: 'Sheepdog does not answer.', lost: true }) });
  await t.box.write('p', 'one');
  await t.box.write('p', 'two');
  const [id] = t.ids();
  await t.back();
  await t.back();
  assert.deepEqual([t.sent, t.keys], [['one'], [id]]);
  assert.match(t.disk[0], /"going"/);
  assert.match(t.lines()[0], /This may have arrived/);
  t.answer = () => ({});
  t.box.press('again', id);
  await t.rest();
  assert.deepEqual([t.sent, t.keys.slice(0, 2)], [['one', 'one', 'two'], [id, id]]);
});

// Catches words typed to another agent: the chat is read before they go, and that takes up to 3 s.
test('what changes while the chat is read stops the message, also a tapped one', async () => {
  const t = make(), one = () => t.state.appState.agents[0];
  await t.box.write('p', 'one');
  t.meanwhile = () => { t.state.appState.questions = [{ pane_id: 'p', kind: 'answer_prompt', options: [{}] }]; };
  await t.back();
  assert.deepEqual([t.sent, /Goes after your answer/.test(t.lines()[0])], [[], true]);
  t.meanwhile = () => { one().held_message = {}; };
  t.state.appState.questions = [];
  await t.back();
  assert.deepEqual(t.sent, []);
  delete one().held_message;
  t.now += 11 * 60_000;
  t.meanwhile = null;
  await t.back();
  const [id] = t.ids();
  t.meanwhile = () => { t.state.appState.agents = [{ ...one(), first_seen: 't2' }]; };
  t.box.press('send', id);
  await t.rest();
  assert.deepEqual([t.sent, /This agent closed/.test(t.lines()[0])], [[], true]);
  t.meanwhile = null;
  await t.box.write('p', 'two');
  await t.rest();
  assert.deepEqual([t.sent, t.seen], [['two'], 't2'], 'the daemon hears whom it is for');
});

test('an agent without an identity of its own gets nothing that waited', async () => {
  const t = make();
  delete t.state.appState.agents[0].first_seen;
  assert.equal(t.box.takes('p'), false);
  assert.equal(await t.box.write('p', 'one'), false);
  await t.back();
  assert.deepEqual(t.sent, []);
});

// Catches "Not sent." for words that may be in the terminal, and the old refusal again for Try again.
test('a 5xx may have arrived and keeps its id; after a refusal Try again is a new request', async () => {
  const t = make({ answer: () => ({ error: 'herdr: request written, no reply', said: true, status: 502 }) });
  await t.box.write('p', 'one');
  const [id] = t.ids();
  await t.back();
  assert.match(t.lines()[0], /This may have arrived/);
  t.answer = () => ({ error: 'It waits at a prompt.', said: true, status: 409 });
  t.box.press('again', id);
  await t.rest();
  assert.match(t.lines()[0], /It waits at a prompt/);
  t.box.press('try', id);
  await t.rest();
  assert.deepEqual([t.keys.length, t.keys[1], new Set(t.keys).size], [3, id, 2]);
});

test('words that the chat has after no answer have arrived', async () => {
  const t = make({ chat: [{ id: 1, line: 1, kind: 'user', text: 'one' }] }); // said once before
  t.answer = () => { t.chat.push({ id: 2, line: 2, kind: 'user', text: 'one' }); return { error: 'x', lost: true }; };
  await t.box.write('p', 'one');
  await t.back();
  assert.deepEqual([t.sent, t.lines()], [['one'], []]);
});

test('a refusal says why; an edited message is another one in the same place', async () => {
  const t = make({ answer: () => ({ error: 'It waits at a prompt.', said: true, status: 409 }) });
  await t.box.write('p', 'one');
  await t.box.write('p', 'two');
  const [id] = t.ids();
  await t.back();
  await t.back();
  assert.deepEqual(t.sent, ['one']);
  t.field = 'later';
  t.box.press('edit', id);
  assert.equal(t.field, 'one');
  t.answer = () => ({});
  await t.box.write('p', 'ONE');
  await t.rest();
  assert.deepEqual([t.sent, t.field], [['one', 'ONE', 'two'], 'later']);
  assert.notEqual(t.keys[1], id);
});

test('what cannot be written down does not go, and stays in the field', async () => {
  const t = make();
  await t.box.write('p', 'one');
  t.full = true;
  await t.back();
  assert.deepEqual(t.sent, []);
  assert.equal(await t.box.write('p', 'two'), false);
  assert.deepEqual(t.box.note('p', 'two'), { bad: true, text: 'Could not keep this message. It is still in the field.' });
  t.box.press('delete', t.ids()[0]);
  t.full = false;
  await t.back();
  assert.deepEqual(t.sent, ['one'], 'it could not be deleted for good, so it was not');
});

test('twenty wait for one agent; the twenty-first stays in the field', async () => {
  const t = make();
  for (let i = 0; i < 20; i++) await t.box.write('p', String(i));
  assert.equal(await t.box.write('p', 'more'), false);
  assert.equal(t.box.note('p', 'more').text, '20 messages wait already. Send is off until one has gone.');
});

test('a clock set back makes no old message young', async () => {
  const t = make();
  await t.box.write('p', 'one');
  t.now += 8 * MIN;
  t.box.look();
  t.now -= 5 * MIN;
  await t.back();
  assert.deepEqual(t.sent, []);
});

// Catches a bubble that stays without its buttons until something else draws the page.
test('an edit that is left is drawn at once, as it was', async () => {
  const t = make();
  await t.box.write('p', 'one');
  const before = t.lines();
  t.field = 'later';
  t.box.press('edit', t.ids()[0]);
  await t.rest();
  t.told = false;
  t.box.leave();
  await t.rest();
  assert.deepEqual([t.told, t.field, t.lines()], [true, 'later', before]);
});

// Rule 1.5. Catches a button that turns into another under a finger, and a tap that was meant for the one before.
test('a button takes no finger that came down before it had stood still', async (t) => {
  let time = 0;
  t.mock.method(performance, 'now', () => time);
  const page = async () => {
    const p = make();
    await p.box.write('p', 'old one');
    p.now += 25 * MIN;
    p.lines(); // it is drawn: offline, with Edit and Delete
    p.down = () => p.on.pointerdown();
    p.click = (what) => p.on.click({ detail: 1, target: { closest: () => ({ dataset: { outbox: what, id: p.ids()[0] } }) } });
    return p;
  };
  const held = await page();
  time += 5000;
  held.down(); // on Delete
  await held.back();
  held.lines();
  time += 5000;
  held.click('delete');
  held.click('send');
  await held.rest();
  assert.deepEqual([held.sent, held.ids().length], [[], 1], 'the finger was there through the change');
  for (const [after, sends] of [[0, 0], [100, 0], [600, 0], [800, 1]]) {
    const p = await page();
    await p.back();
    p.lines();
    time += after;
    p.down();
    time += 3000; // however late it is lifted
    p.click('send');
    await p.rest();
    assert.equal(p.sent.length, sends, after + ' ms');
  }
});
