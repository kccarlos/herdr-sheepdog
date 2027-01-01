import { test } from 'node:test';
import assert from 'node:assert/strict';
import { openQuestions, waitingQuestions } from './approvals.js';
import { backAt, createLater, laterTimes, movable, movedFoot, movedPage, moveOf } from './later.js';
import { clock, findAgents, nowGroups, stepOrder } from './model.js';
import { nowList, questionCard, searchList } from './screens.js';
import { voiceKeyAction } from './shortcuts.js';

const hard = (t) => clock(t).replace(/\s/g, '\u00a0');
const day = (h, m = 0) => new Date(2027, 0, 1, h, m);
const q = (id, pane) => ({ id, pane_id: pane, agent: pane, kind: 'answer_prompt', question: 'Run it?', options: [{ index: 1, label: 'Yes' }] });
const agent = (pane, group, more = {}, rest = {}) => ({ pane_id: pane, alias: pane, state: group === 'done' ? 'done' : group === 'working' ? 'working' : 'blocked', attention: { group, turn: 3, ...more }, ...rest });
const app = {
  agents: [
    agent('asks', 'needs_you'),
    agent('off', 'needs_you', { later: { pending_id: 'q2', until: day(18).toISOString() } }),
    agent('off2', 'needs_you', { later: { pending_id: 'q3', until: day(32).toISOString() } }),
    agent('works', 'working'), agent('rests', 'done'), agent('gone', 'done', { put_away: true }),
  ],
  questions: [q('q1', 'asks'), q('q2', 'off'), q('q3', 'off2')],
};

test('the times: this evening only before 17:00, and after midnight the morning is today', () => {
  const labels = (now) => laterTimes(now).map((t) => t.label);
  assert.deepEqual(labels(day(10, 4)), ['In 1 hour', 'This evening', 'Tomorrow morning']);
  assert.deepEqual(labels(day(17)), ['In 1 hour', 'Tomorrow morning']);
  assert.deepEqual(labels(day(0, 30)), ['In 1 hour', 'This evening', 'This morning']);
  assert.equal(labels(day(8)).at(-1), 'Tomorrow morning', 'asked at 8:00 it is the next day, as attention.UntilTomorrowMorning');
  assert.deepEqual(laterTimes(day(10)).map((t) => +t.until), [+day(11), +day(18), +new Date(2027, 0, 2, 8)]);
  assert.equal(+laterTimes(day(0, 30)).at(-1).until, +day(8));
  for (const h of [0, 7, 8, 12, 16, 17, 23]) assert.ok(laterTimes(day(h)).every((t) => t.until > day(h)), 'never in the past');
});

test('when it is back, in words', () => {
  assert.equal(backAt(day(18), day(10)), hard(day(18)));
  assert.equal(backAt(day(18), day(10), true), 'today, ' + hard(day(18)));
  assert.equal(backAt(day(32), day(10)), 'tomorrow, ' + hard(day(8)));
});

test('only a row with a question can wait, and only a finished one is put away', () => {
  const how = (pane, change = {}) => moveOf({ ...app, ...change }, app.agents.find((a) => a.pane_id === pane));
  assert.deepEqual(['asks', 'works', 'rests', 'off', 'gone'].map((p) => how(p)), ['later', '', 'away', '', '']);
  const agy = { ...app, questions: [...app.questions, q('q9', 'rests')] };
  assert.equal(moveOf(agy, app.agents.find((a) => a.pane_id === 'rests')), 'later', 'agy says done at its questions');
  assert.equal(how('asks', { questions: [] }), '', 'a screen no parser knows has no pending id');
  const more = (rest) => moveOf(app, agent('rests', 'done', {}, rest));
  for (const rest of [{ view_only: true }, { project: { id: 'p' } }, { labels: { 'sheepdog.project': 'f' } }]) assert.equal(more(rest), '', JSON.stringify(rest));
  assert.equal(movable('<b>row</b>', { move: '', pane: 'p', name: 'n' }), '<b>row</b>');
});

test('what was put off counts nowhere, and its card is still there for its page', () => {
  assert.deepEqual(waitingQuestions(app).map((x) => x.id), ['q1']);
  assert.deepEqual(openQuestions(app).map((x) => x.id), ['q1', 'q2', 'q3']);
  const g = nowGroups(app, waitingQuestions(app));
  assert.deepEqual([g.needs_you, g.working, g.done].map((l) => l.map((a) => a.pane_id)), [[], ['works'], ['rests']]);
  assert.deepEqual(stepOrder(app, waitingQuestions(app)), ['asks', 'works', 'rests']);
});

test('the foot of the list names the next time, and a line only for what there is', () => {
  const words = (a) => movedFoot(a, day(10)).replace(/<svg.*?<\/svg>/gs, '').replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
  assert.equal(words(app), `Later (2) next at ${clock(day(18))} Put away (1)`);
  assert.equal(words({ ...app, agents: app.agents.filter((a) => a.pane_id === 'off2') }), `Later (1) tomorrow, ${clock(day(8))}`);
  assert.equal(movedFoot({ agents: [] }), '');
});

test('the pages have the rows, when they are back, and the way back', () => {
  const later = movedPage(app, 'later', '', +day(10));
  assert.match(later, /data-agent="off".*Run it\?.*Back today, .*data-back="off".*data-agent="off2".*Back tomorrow, /s);
  assert.match(movedPage(app, 'away'), /data-agent="gone".*data-back="gone" aria-label="Bring back gone"/s);
  assert.match(movedPage({ agents: [] }, 'later'), /No question is put off/);
});

test('a search finds them, and says where they are', () => {
  assert.deepEqual(findAgents(app, 'o').map(([a, group]) => [a.pane_id, group]), [['works', 'working'], ['off', 'later'], ['off2', 'later'], ['gone', 'put_away']]);
  assert.match(searchList({ app, words: 'gone', chats: null }), /<time>Put away<\/time>/);
  assert.match(searchList({ app, words: 'off2', chats: null }), /<time>Later<\/time>/);
  const plan = { step: 3, total: 7, text: 'Write' }, planned = { ...app, agents: app.agents.map((a) => ({ ...a, plan })) };
  assert.doesNotMatch(searchList({ app: planned, words: 'off', chats: null }) + searchList({ app: planned, words: 'gone', chats: null }) + movedPage(planned, 'later') + movedPage(planned, 'away'), /3 of 7/, 'a plan stands only on a row under Working');
});

test('a name an agent has does not become HTML', () => {
  const evil = '<img src=x>';
  const bad = { agents: [agent(evil, 'done', { put_away: true }), agent(evil, 'needs_you', { later: { pending_id: 'x', until: day(18) } })] };
  const all = movedPage(bad, 'away') + movedPage(bad, 'later') + movable('', { move: 'later', pane: evil, name: evil });
  assert.ok(!all.includes('<img'));
});

test('a question whose time came says so', () => {
  const back = openQuestions({ agents: [agent('asks', 'needs_you', { back_from_later: true })], questions: [q('q1', 'asks')] })[0];
  assert.match(questionCard({ pending: back, phase: 'open' }), /<time>Back from Later, /);
  assert.match(questionCard({ pending: back, phase: 'open' }, { of: 2 }), /Back from Later/);
  assert.doesNotMatch(questionCard({ pending: waitingQuestions(app)[0], phase: 'open' }), /Back from Later/);
});

test('the list wraps its rows from outside and ends with what was moved', () => {
  const html = nowList({ app, asked: waitingQuestions(app), wrap: (row, pane) => `[${pane}]${row}`, foot: 'FOOT' });
  assert.match(html, /\[works\]<button.*\[rests\]<button.*FOOT/s);
});

test('L, P, U and ⌘Z move the row with the keyboard, and are letters in a text field', () => {
  const key = (k, more = {}, e = {}) => voiceKeyAction({ key: k, ...e }, more);
  assert.deepEqual(key('l', { canMove: 'later' }), { type: 'move', how: 'later', preventDefault: true });
  assert.deepEqual(key('P', { canMove: 'away' }), { type: 'move', how: 'away', preventDefault: true });
  assert.equal(key('p', { canMove: 'later' }), null, 'P puts no question away');
  assert.equal(key('l'), null);
  assert.equal(key('u', { canUndo: true }).how, 'undo');
  assert.equal(key('z', { canUndo: true }, { metaKey: true }).how, 'undo');
  assert.equal(key('z', {}, { metaKey: true }), null);
  for (const [k, e] of [['l'], ['p'], ['u'], ['z', { metaKey: true }]]) for (const canMove of ['later', 'away']) assert.equal(key(k, { canMove, canUndo: true, inField: true }, e), null, k);
});

/** A page of one agent that is done. answer() settles the request that waits longest. */
function page(t) {
  const el = () => ({ dataset: {}, addEventListener() {}, querySelectorAll: () => [], querySelector: el, contains: () => false, matches: () => false, focus() {} });
  const els = {}, was = globalThis.document;
  globalThis.document = { getElementById: (id) => (els[id] ||= el()), addEventListener() {}, activeElement: null };
  t.after(() => { globalThis.document = was; });
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const daemon = { agents: [agent('p', 'done', { unread: true })] }, state = { appState: daemon }, sent = [];
  let slides = 0;
  const later = createLater({ state, act: (path, body) => new Promise((done) => sent.push({ body, done })), tell() {}, refresh: async () => { state.appState = later.apply(daemon); }, repaint() {}, slid() { slides++; }, heading: el, agent: () => state.appState.agents[0], toList() {} });
  const settle = () => new Promise(setImmediate);
  return {
    sent, settle, slides: () => slides, away: () => Boolean(state.appState.agents[0].attention.put_away), undo: () => later.key('undo'),
    start: () => later.pressed({ id: 'act-move' }) };
}

// Regression: Undo waited for the answer to the first request before the row moved,
// and the first request's end then took the row away again.
test('an early Undo moves the row back at once, and only the last move speaks for it', async (t) => {
  for (const [answer, second] of [
    [{ attention: { group: 'done', turn: 3, put_away: true }, undo: { on: false, turn: 3, mark: 1 } }, { on: false, turn: 3, mark: 1 }],
    [{ error: 'x', lost: true }, { on: false, turn: 3 }], // it may have been saved
    [{ error: 'the agent has gone on since' }, undefined],
  ]) {
    await t.test(JSON.stringify(answer), async (t) => {
      const p = page(t);
      p.start();
      assert.equal(p.away(), true);
      p.undo();
      assert.equal(p.away(), false, 'at once');
      assert.equal(p.slides(), 2, 'the answers are held after the move and after Undo');
      await p.settle();
      assert.equal(p.sent.length, 1, 'the second request waits for the first');
      p.sent[0].done(answer);
      await p.settle();
      assert.equal(p.away(), false);
      assert.deepEqual(p.sent[1]?.body, second);
    });
  }
});
