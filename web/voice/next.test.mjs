import { test } from 'node:test';
import assert from 'node:assert/strict';
import { openQuestions } from './approvals.js';
import { choseText, createNext, waitingNext } from './next.js';

const q = (id, at, more) => ({ id, pane_id: 'p-' + id, agent: id, kind: 'answer_prompt', question: 'Go on?', created_at: `2027-01-01T10:${at}:00Z`, options: [{ index: 1, label: 'Yes' }], ...more });
const agent = (id, more) => ({ pane_id: 'p-' + id, alias: id, state: 'blocked', ...more });
const state = (...ids) => ({ agents: ['a', 'b', 'c'].map((id) => agent(id)), questions: ids.map((id, i) => q(id, 10 + i)) });
const answered = (id) => ({ phase: 'answered', option: { index: 1, label: 'Yes' }, outcome: 'You chose Yes', pending: q(id, 10) });

/** A line after the answer to `id` on `where`. */
function line({ id = 'a', where = 'agent/p-a', app = state('b', 'c'), host } = {}) {
  let clock = 1000;
  const next = createNext({ now: () => clock, later: () => {}, host: () => host || '' });
  next.drawn({ phase: 'sending', pending: q(id, 10) }, where);
  next.take([answered(id)], app, where);
  return { next, look: (to, at = where) => next.take([answered(id)], to, at), pass: (ms) => { clock += ms; } };
}

test('one order: the oldest question first, a factory’s among them; one without a time last', () => {
  const app = { questions: [q('b', 12), q('old', 10, { factory: {} }), q('x', 0, { created_at: undefined }), q('a', 11)] };
  assert.deepEqual(openQuestions(app).map((x) => x.id), ['old', 'a', 'b', 'x']);
});

test('Next leaves out what was put off, a factory’s and a project’s questions', () => {
  const app = {
    agents: [agent('off', { attention: { later: { pending_id: 'off', until: '2027-01-02T08:00:00Z' } } }), agent('again', { attention: { later: { pending_id: 'before' } } }),
      agent('thread', { project: { id: 'p' } }), agent('lead', { labels: { 'sheepdog.project': 'p' } }), agent('ok')],
    questions: [q('off', 10), q('fask', 11, { factory: {}, pane_id: 'factory:shop' }), q('thread', 12), q('lead', 13), q('again', 14), q('ok', 15)],
  };
  assert.deepEqual(waitingNext(app).map((x) => x.id), ['again', 'ok']);
});

test('the line says the whole answer, who is next, and how many wait when it is more than one', () => {
  const { next, look } = line();
  assert.match(next.html(), /You chose Yes<.*data-next="p-b".*Next: b<.*2 waiting/s);
  look(state('c'));
  assert.match(next.html(), /Next: c</);
  assert.doesNotMatch(next.html(), /waiting/);
  assert.equal(choseText({ option: { index: 2, label: 'Yes, and switch to `accept edits`' } }), 'You chose “Yes, and switch to accept edits”');
  assert.equal(choseText({ option: { index: 'run it' }, outcome: 'You answered: run it' }), 'You answered: run it');
});

test('only a taken answer that was given on this page makes a line', () => {
  for (const [phase, where, at] of [['gone', 'chat', 'chat'], ['open', 'chat', 'chat'], ['answered', '', ''], ['answered', 'chat', 'agent/p-a'], ['answered', undefined, 'chat']]) {
    const next = createNext({ later: () => {} });
    if (where !== undefined) next.drawn({ phase: 'sending', pending: q('a', 10) }, where);
    const cards = [{ ...answered('a'), phase }];
    assert.deepEqual(next.take(cards, state('b'), at), cards, phase);
    assert.equal(next.shown(), false, `${phase} ${where} ${at}`);
  }
});

test('the next one was answered elsewhere: the line names the one after and says why, unless the reason is another', () => {
  const says = (to) => { const { next, look } = line(); look(to); return next.html(); };
  const done = state('c');
  done.agents[1].last_block = { answered: true };
  assert.match(says(done), /b was answered on another device\..*Next: c</s);
  const replaced = state('c'); // it asks something else, or its prompt closed: nobody answered
  replaced.agents[1].last_block = { answered: false, question: 'Another?' };
  const unread = state('c');
  unread.agents[1].last_block = { answered: true, unread: true };
  const off = state('b', 'c');
  off.agents[1].attention = { later: { pending_id: 'b' } };
  const spoken = state('c');
  spoken.agents[1].last_block = { answered: true, via: 'voice' };
  const ended = state('c');
  ended.agents.splice(1, 1);
  for (const to of [off, spoken, ended, replaced, unread, state('c')]) {
    assert.match(says(to), /You chose Yes.*Next: c</s);
    assert.doesNotMatch(says(to), /another device/);
  }
});

test('it stays until the user goes; with nobody waiting it goes after 4 seconds', () => {
  const { next, look, pass } = line();
  pass(60_000);
  look(state('b'));
  assert.equal(next.pane(), 'p-b');
  look(state());
  assert.equal(next.pane(), '');
  pass(3999);
  look(state());
  assert.ok(next.shown());
  pass(1);
  assert.deepEqual(look(state()), [], 'and the old card does not come back');
  assert.ok(!next.shown());
  const left = line();
  left.look(state('b'), 'chat');
  assert.ok(!left.next.shown());
});

test('the same agent asks again: its card takes the place of the line', () => {
  const { next, look } = line();
  const app = state('b');
  app.questions.push(q('a2', 30, { pane_id: 'p-a' }));
  look(app);
  assert.ok(!next.shown());
});

test('the same agent waits at a screen nobody can read: the line goes, its page says so', () => {
  const { next, look } = line();
  const app = state('b');
  app.agents[0].last_block = { answered: true };
  look(app);
  assert.ok(next.shown());
  app.agents[0].last_block = { answered: false, unread: true };
  look(app);
  assert.ok(!next.shown());
});

test('an agent whose computer cannot be reached is not next', () => {
  const app = state('b', 'c');
  app.agents[1].unreachable = true;
  assert.deepEqual(waitingNext(app).map((x) => x.id), ['c']);
});

test('another computer is named, this one only after an agent on another', () => {
  const app = state('b');
  app.agents[1].computer = 'oci';
  assert.match(line({ app }).next.html(), /Next: b · oci/);
  app.agents[0].computer = 'oci';
  assert.match(line({ app }).next.html(), /Next: b</);
  app.agents[1].computer = '';
  assert.match(line({ app, host: 'Work Mac' }).next.html(), /Next: b · Work Mac/);
});

test('each other next one is another line to settle, and is read aloud once', () => {
  const { next, look } = line();
  const first = next.mark();
  assert.equal(next.news(), 'You chose Yes. Next: b. 2 waiting');
  assert.equal(next.news(), '');
  const done = state('c');
  done.agents[1].last_block = { answered: true };
  look(done);
  assert.notEqual(next.mark(), first);
  assert.equal(next.news(), 'b was answered on another device. Next: c');
});
