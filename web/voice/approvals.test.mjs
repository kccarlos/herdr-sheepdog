import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  LINGER_MS,
  GONE,
  openQuestions,
  pageTitle,
  approvalDigitOption,
  createApprovals,
  renderApprovalCardsHTML,
  newIdempotencyKey,
  withTicks,
} from './approvals.js';
import { questionCard } from './screens.js';

const sampleQuestion = (id = 'ap-1', agent = 'auth') => ({
  id,
  kind: 'answer_prompt',
  pane_id: 'w1:p1',
  agent,
  summary: 'auth wants to run the migration',
  question: 'Run migration?',
  command: 'make migrate && echo <done>',
  options: [
    { index: 1, label: 'Yes, proceed (Recommended)', title: 'Yes, proceed', recommended: true, keys: ['y'], default: true },
    { index: 2, label: 'No, skip', keys: ['n'], default: false, description: 'Leave database untouched' },
  ],
});

test('a question names its agent as the list and the agent page do, not by alias', () => {
  const q = { ...sampleQuestion('ap-1', 'claude-2'), summary: 'claude-2 asks to run the migration' };
  const factory = { ...sampleQuestion('ap-2', 'shop'), factory: { project: 'shop' }, pane_id: 'w1:p1' };
  const app = { questions: [q, factory], agents: [{ pane_id: 'w1:p1', alias: 'claude-2', spoken: 'Claude' }] };
  assert.deepEqual(openQuestions(app).map((o) => [o.agent, o.summary]), [['Claude', 'Claude asks to run the migration'], ['shop', factory.summary]]);
  assert.equal(openQuestions({ questions: [q] })[0], q); // no row for it: as it came
});

test('openQuestions reads questions first and falls back to pending_action', () => {
  const q1 = sampleQuestion('ap-1', 'auth');
  const q2 = sampleQuestion('ap-2', 'docs');
  assert.deepEqual(openQuestions({ questions: [q1, q2], pending_action: q1 }).map((q) => q.id), ['ap-1', 'ap-2']);
  assert.deepEqual(openQuestions({ questions: [], pending_action: q1 }).map((q) => q.id), ['ap-1']);
  assert.deepEqual(openQuestions({ questions: [{ id: 'x', kind: 'other', options: [] }] }), []);
});

test('tap answers 200 -> answered, lingers 4s after state drops it, then prunes', async () => {
  let t = 1000;
  const calls = [];
  let refreshed = 0;
  const q = sampleQuestion();
  let appState = { questions: [q] };

  const flow = createApprovals({
    now: () => t,
    newKey: () => 'idem-key-1',
    postAnswer: async (id, option, key) => {
      calls.push({ id, option, key });
      appState = { questions: [] };
      return { status: 200, body: { ok: true, spoken: 'Told auth yes.' } };
    },
    refresh: async () => { refreshed++; },
  });

  await flow.answer(q, q.options[0]);
  assert.deepEqual(calls, [{ id: 'ap-1', option: 1, key: 'idem-key-1' }]);
  assert.equal(refreshed, 1);

  const lingered = flow.cards(appState);
  assert.equal(lingered.length, 1);
  assert.equal(lingered[0].phase, 'answered');
  assert.equal(lingered[0].outcome, 'You chose Yes, proceed');
  assert.equal(lingered[0].spoken, 'Told auth yes.');

  // Before LINGER_MS: kept. At LINGER_MS: pruned.
  t += LINGER_MS - 1;
  flow.prune(appState);
  assert.equal(flow.cards(appState).length, 1);
  t += 2;
  flow.prune(appState);
  assert.equal(flow.cards(appState).length, 0);
});

test('409 Conflict settles as gone; network or 502 error reopens with retryable message', async () => {
  const q = sampleQuestion();
  let nextResp = { status: 502, body: { error: 'herdr could not send keys' } };

  const flow = createApprovals({
    now: () => 5000,
    newKey: () => 'idem-key-2',
    postAnswer: async () => nextResp,
    refresh: async () => {},
  });

  await flow.answer(q, q.options[1]);
  let cards = flow.cards({ questions: [q] });
  assert.equal(cards[0].phase, 'open');
  assert.equal(cards[0].error, 'herdr could not send keys');

  // Retry succeeds -> Wait: test 409 when answered elsewhere meanwhile!
  nextResp = { status: 409, body: { error: 'that question is no longer open' } };
  await flow.answer(q, q.options[1]);
  cards = flow.cards({ questions: [] });
  assert.equal(cards.length, 1);
  assert.equal(cards[0].phase, 'gone');
  assert.equal(cards[0].message, GONE);
});

test('renderApprovalCardsHTML escapes HTML, marks buttons with data attributes, and formats pageTitle', () => {
  const q = sampleQuestion('ap-xss', '<script>bad</script>');
  const flow = createApprovals({ postAnswer: async () => ({ status: 200, body: {} }) });
  const html = renderApprovalCardsHTML(flow.cards({ questions: [q] }), false);
  assert.ok(!html.includes('<script>'));
  assert.ok(!html.includes('<done>'));
  assert.ok(html.includes('&lt;script&gt;bad&lt;/script&gt;'));
  assert.ok(html.includes('&lt;done&gt;'));
  assert.match(html, /data-pending-id="ap-xss"/);
  assert.match(html, /data-option-index="1"/);
  assert.match(html, /aria-label="[^"]*: option 1, Yes, proceed/, 'a screen reader hears the number shown');
  assert.match(html, /Recommended/);
  assert.match(html, /Leave database untouched/);

  assert.equal(pageTitle(0), 'sheepdog voice');
  assert.equal(pageTitle(2), '(2) sheepdog voice');
  assert.match(newIdempotencyKey(), /^[A-Za-z0-9_-]{16,}$/);
});

test('approvalDigitOption maps 1-9 to primary open card only outside text fields and dialogs', () => {
  const q = sampleQuestion();
  const cards = [{ pending: q, phase: 'open', error: null }];
  const hit = approvalDigitOption(cards, '2', { inField: false, metaKey: false, ctrlKey: false, altKey: false, dialogOpen: false });
  assert.equal(hit.question.id, 'ap-1');
  assert.equal(hit.option.index, 2);

  assert.equal(approvalDigitOption(cards, '2', { inField: true, metaKey: false, ctrlKey: false, altKey: false, dialogOpen: false }), null);
  assert.equal(approvalDigitOption(cards, '2', { inField: false, metaKey: true, ctrlKey: false, altKey: false, dialogOpen: false }), null);
  assert.equal(approvalDigitOption(cards, '2', { inField: false, metaKey: false, ctrlKey: false, altKey: false, dialogOpen: true }), null);
  assert.equal(approvalDigitOption(cards, '9', { inField: false, metaKey: false, ctrlKey: false, altKey: false, dialogOpen: false }), null);
});

test('a factory answer the daemon wants proof for signs in with the saved key, else says how to answer', async () => {
  const q = { ...sampleQuestion('fask-1'), factory: { kind: 'release' } };
  q.options.push({ index: 4, label: 'Ask me later' });
  for (const [saved, voice, opt = 1, said = voice] of [[true, true], [false, true], [false, true, 2, false], [false, false]]) {
    let session = false, posts = 0;
    const flow = createApprovals({
      postAnswer: async () => (posts++, session ? { status: 200, body: {} } : { status: 403, body: { error: 'proof_required: owner asks require a paired device session' } }),
      signIn: async () => (session = saved),
      canSay: () => voice,
    });
    await flow.answer(q, q.options[opt]);
    const [card] = flow.cards({ questions: [q] });
    assert.equal(card.phase, saved ? 'answered' : 'open');
    assert.equal(posts, saved ? 2 : 1);
    if (!saved) {
      assert.match(card.error, /not paired.*factory page/);
      assert.equal(/say "/.test(card.error), said);
      if (said) assert.match(card.error, /say "option 2"/);
      assert.doesNotMatch(card.error, /proof_required/);
    }
  }
});

// Several answers used to be a card of single choices: a tap ticked a box in the terminal and went nowhere.
test('a question with several answers ticks here and sends every tick with one button', async () => {
  const q = { ...sampleQuestion('ap-9'), button: 'Next', options: ['Cheese', 'Ham', '<b>'].map((label, i) => ({ index: i + 1, label, keys: [`${i + 1}`], ticked: i === 1 })) };
  const app = withTicks({ questions: [sampleQuestion()], tick_questions: [q] });
  const sent = [];
  const flow = createApprovals({ newKey: () => 'k', postAnswer: async (id, option) => { sent.push([id, option]); return { status: 502, body: { error: 'Answer it in the terminal.' } }; } });
  const card = () => flow.cards(app).find((c) => c.pending.id === 'ap-9');
  for (const draw of [(c) => questionCard(c), (c) => renderApprovalCardsHTML([c], false)]) {
    const html = draw(card());
    assert.equal(html.match(/role="checkbox"/g).length, 3);
    assert.match(html, /aria-checked="true" data-pending-id="ap-9" data-tick="2"/);
    assert.match(html, /data-go="1"><span class="grow">Next</);
    assert.ok(!html.includes('data-option-index') && !html.includes('<b>&') && !html.includes('grow"><b>'));
  }
  assert.equal(approvalDigitOption([card()], '1'), null, 'a number key is no whole answer');
  flow.toggle(q, 3);
  flow.toggle(q, 1);
  flow.toggle(q, 2);
  assert.deepEqual(sent, []);
  await flow.answer(q, flow.chosen(q));
  assert.deepEqual(sent, [['ap-9', [1, 3]]]);
  assert.deepEqual([card().error, card().ticks], ['Answer it in the terminal.', [1, 3]]);
  flow.toggle(q, 1);
  flow.toggle(q, 3);
  assert.equal(flow.chosen(q), null);
  assert.match(questionCard(card()), /data-go="1" disabled/);
});

// The words of a refused answer were the only copy: they stay on the card, and when
// the card goes they go on in the agent's message field.
test('own words are sent for the question on the card and are never lost', async () => {
  const q = { ...sampleQuestion('ap-7'), own_words: 'decline' };
  const app = { questions: [q] }, sent = [], left = [], replies = [502, 409, 200];
  const flow = createApprovals({ newKey: () => 'k', left: (of, text) => left.push([of.pane_id, text]), postAnswer: async (id, index) => { sent.push([id, index]); return { status: replies.shift(), body: { error: 'Answer it in the terminal.' } }; } });
  const card = (app_ = app) => flow.cards(app_)[0];
  assert.match(questionCard(card()), /Say what to do instead<textarea[^>]* data-words="ap-7">.*Decline and send/s);
  assert.doesNotMatch(questionCard({ phase: 'open', pending: sampleQuestion() }), /textarea/, 'an older daemon');
  assert.doesNotMatch(questionCard({ phase: 'open', pending: { ...q, own_words: 'later' } }), /textarea/, 'a newer daemon');
  await flow.send(q);
  assert.deepEqual(sent, [], 'no words');
  flow.write(q, ' 2 use make\n');
  await flow.send(q);
  assert.deepEqual([sent, card().error, flow.written('ap-7')], [[['ap-7', '2 use make']], 'Answer it in the terminal.', ' 2 use make\n']);
  await flow.send(q);
  flow.prune({ questions: [] });
  assert.match(card({ questions: [] }).message, /in the agent's message field/);
  assert.deepEqual([left, flow.written('ap-7')], [[['w1:p1', '2 use make']], '']);
  const q2 = { ...q, id: 'ap-8' };
  flow.write(q2, 'use make');
  await flow.send(q2);
  flow.prune({ questions: [] });
  assert.equal(left.length, 1, 'sent words do not come back');
});
