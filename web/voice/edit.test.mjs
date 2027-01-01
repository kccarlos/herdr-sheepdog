import { test } from 'node:test';
import assert from 'node:assert/strict';
import { approvalDigitOption, createApprovals } from './approvals.js';
import { editHTML, fitting, leftWords, linesHTML, rest } from './edit.js';
import { questionCard } from './screens.js';

const file = (more) => ({ path: 'src/webhook.ts', status: 'modified', state: 'shown', masked: false, added: 1, deleted: 1, ...more });
const shown = (hash = 'a', more) => ({ state: 'shown', hash, added: 1, deleted: 1, files: [file()], head: '@@ -2,1 +2,1 @@\n-const a = "<b>"\n+const a = 2\n', whole: true, ...more });
const ask = (id = 'ap-1', edit = shown()) => ({ id, kind: 'answer_prompt', pane_id: 'w1:p1', agent: 'payments', question: 'do you want to make this edit to webhook.ts', summary: 'payments wants to edit webhook.ts, 1 added, 1 removed.', options: [{ index: 1, label: 'Yes' }, { index: 2, label: 'No' }], edit });

// Regression: a change that is not shown reads as one that is, or its card says no reason.
test('the card says what it shows of a change, and why it shows none', () => {
  const html = questionCard({ phase: 'open', pending: ask() });
  assert.match(html, /Do you want to make this edit to webhook\.ts\?/);
  assert.match(html, /const a = &quot;&lt;b&gt;&quot;/);
  for (const [edit, says] of [
    [{ state: 'unknown' }, 'can’t see this change'],
    [shown('a', { state: 'partly', files: [file({ state: 'sensitive' })], head: undefined }), 'may hold passwords'],
    [shown('a', { state: 'partly', files: [file({ state: 'binary' })], head: undefined }), 'is not text'],
    [shown('a', { state: 'partly', files: [file({ state: 'a newer one' })], head: undefined }), 'not shown here'],
    [shown('a', { state: 'partly', files: [file({ masked: true })] }), 'looks like a key is hidden'],
    [shown('a', { files: [file(), file({ path: '.env', state: 'sensitive' })] }), 'not shown'],
  ]) assert.ok(editHTML(ask('ap-1', edit)).includes(says), says);
  assert.equal(rest({ diff: '@@ -1 +1 @@\n-a\n+b\n c\n', added: 9000, deleted: 800 }), 'The rest is too long to show here. 2 of 9,800 lines.');
  assert.doesNotMatch(linesHTML('@@ -0,0 +1,1 @@\n+a\n', true), /Line/);
});

// Regression: half a line stands in the card, or a heading with nothing under it.
test('only whole lines stand in the card', () => {
  const rows = [0, 1, 2, 1, 0, 3].map((lines) => ({ lines, changed: lines > 0 }));
  assert.equal(fitting(rows, 3), 3);
  assert.equal(fitting(rows, 4), 4);
  assert.equal(fitting(rows, 6), 4);
  assert.equal(fitting(rows, 7), 6);
  assert.equal(fitting(rows, 99, 2), 3);
  assert.equal(fitting([{ lines: 0 }, { lines: 30, changed: true }], 8), 0);
});

test('the row under the lines says "more" only when some stand above it', () => {
  assert.equal(leftWords(1959, 1963), '1,959 more changed lines');
  assert.equal(leftWords(1, 20, true), '1 more line');
  assert.equal(leftWords(31, 31), '31 changed lines');
  assert.equal(leftWords(31, 31, true), '31 lines');
  assert.equal(leftWords(1, 1), '1 changed line');
});

test('nothing is answered while the change is read', async () => {
  const sent = [], q = ask('ap-1', { state: 'reading' });
  const flow = createApprovals({ newKey: () => 'k', postAnswer: async (...a) => { sent.push(a); return { status: 200 }; } });
  assert.equal((questionCard({ phase: 'open', pending: q }).match(/data-option-index="\d" disabled/g) || []).length, 2);
  assert.equal(approvalDigitOption([{ phase: 'open', pending: q }], '1'), null);
  await flow.answer(q, q.options[0]);
  assert.deepEqual(sent, []);
});

// Regression: the page vouches for a change it has read but not drawn yet.
test('an answer names the change that stood on the screen', async () => {
  for (const [drawn, now, says] of [[shown('a'), shown('a'), { edit_hash: 'a' }], [shown('a'), { state: 'unknown' }, { edit_hash: 'a' }], [{ state: 'unknown' }, shown('b'), { edit_seen: 'unknown' }]]) {
    const sent = [], flow = createApprovals({ newKey: () => 'k', postAnswer: async (...a) => { sent.push(a[3]); return { status: 200 }; } });
    flow.saw({ pending: ask('ap-1', drawn) });
    await flow.answer(ask('ap-1', now), { index: 1, label: 'Yes' });
    assert.deepEqual(sent, [says]);
  }
});

// Regression (M1): the old change's answer is taken for the new one, or the page
// does not say that nothing was sent, or the new one can't be answered.
test('a read between the two changes does not take away that nothing was sent', async () => {
  let clock = 0;
  const flow = createApprovals({ now: () => clock, newKey: () => 'k', postAnswer: async () => ({ status: 409, body: { error: 'x', reason: 'edit_changed' } }) });
  const a = ask('ap-1', shown('a')), b = ask('ap-2', shown('b')), says = () => flow.cards({ questions: [b] })[0].notSent;
  await flow.answer(a, a.options[0]);
  flow.prune({ questions: [] });
  assert.equal(says(), 'changed');
  clock += 4000;
  flow.prune({ questions: [] });
  assert.equal(says(), undefined, 'a question much later is not about that answer');
});

test('an answer to a change that is another one now sends nothing, and says so on the new one', async () => {
  for (const [reason, id] of [['edit_changed', 'ap-2'], [undefined, 'ap-2'], ['edit_changed', 'ap-1']]) {
    const replies = [{ status: 409, body: { error: 'x', reason } }, { status: 200 }], sent = [];
    const flow = createApprovals({ newKey: () => 'k', postAnswer: async (...a) => { sent.push([a[0], a[3]]); return replies.shift(); } });
    const a = ask('ap-1', shown('a')), b = ask(id, shown('b'));
    await flow.answer(a, a.options[0]);
    const cards = flow.cards({ questions: [b] });
    assert.deepEqual(cards.map((c) => [c.pending.id, c.phase, c.notSent]), [[id, 'open', 'changed']]);
    assert.match(questionCard(cards[0]), /<b>Nothing was sent\.<\/b> The change is not the one you saw\. This is the new one\./);
    await flow.answer(b, b.options[0]);
    assert.deepEqual(sent, [['ap-1', { edit_hash: 'a' }], [id, { edit_hash: 'b' }]]);
  }
});
