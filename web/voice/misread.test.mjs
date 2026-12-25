import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createMisread, SAYS } from './misread.js';
import { nowList, questionCard } from './screens.js';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');

test('the page and the app say the same, and the link to GitHub carries nothing', () => {
  const swift = read('../../ios/Sources/Sheepdog/MisreadSheet.swift');
  const { byHand, ...both } = SAYS; // iOS can always copy
  assert.deepEqual(Object.fromEntries([...swift.matchAll(/static let (\w+) = "(.*)"/g)].map((m) => [m[1], m[2]])), both);
  const page = read('index.html').match(/<dialog id="misread-dialog"[^]*?<\/dialog>/)[0];
  for (const k of ['title', 'what', 'check', 'copy', 'again', 'issue']) assert.ok(page.includes('>' + SAYS[k] + '<'), SAYS[k]);
  const link = 'https://github.com/kccarlos/herdr-sheepdog/issues/new/choose';
  assert.deepEqual(page.match(/https?:[^"]*/g), [link]);
  assert.deepEqual(swift.match(/https?:[^"]*/g), [link]);
});

function dialog(read) {
  const els = {};
  const $ = (id) => (els[id] ||= { on: {}, textContent: '', addEventListener(e, f) { this.on[e] = f; }, showModal() {} });
  return { $, page: createMisread({ $, read }) };
}

test('a report that comes after the page closed, or after another was opened, is not shown', async () => {
  const waits = {};
  const { $, page } = dialog((url) => new Promise((resolve) => { waits[url] = (text) => resolve({ text }); }));
  const first = page.open('w1:p1');
  const second = page.open('w1:p2');
  waits['/api/agents/w1%3Ap2/misread']('two');
  await second;
  waits['/api/agents/w1%3Ap1/misread']('one');
  await first;
  assert.equal($('misread-text').textContent, 'two');
  const third = page.open('w1:p3');
  $('misread-dialog').on.close();
  waits['/api/agents/w1%3Ap3/misread']('three');
  await third;
  assert.equal($('misread-text').textContent, '');
});

test('a report that cannot be read says so and can be asked for again', async () => {
  let answer = null;
  const { $, page } = dialog(async () => answer);
  await page.open('p');
  assert.deepEqual([$('misread-news').textContent, $('misread-again').hidden, $('misread-acts').hidden], [SAYS.failed, false, true]);
  answer = { text: 'the screen' };
  await $('misread-again').on.click();
  assert.deepEqual([$('misread-news').hidden, $('misread-again').hidden, $('misread-acts').hidden, $('misread-text').textContent], [true, true, false, 'the screen']);
});

test("the button is on an agent's own question, not on the factory's or in the demo", () => {
  const card = (q, opts = { report: true }) => questionCard({ phase: 'open', pending: { id: 'q', agent: 'auth', summary: 'Run it?', options: [], pane_id: '"p', ...q } }, opts);
  assert.match(card({}), /data-misread="&quot;p">Sheepdog read this wrong</);
  assert.doesNotMatch(card({ factory: { project: 'x' } }), /data-misread/);
  assert.doesNotMatch(card({ pane_id: '' }), /data-misread/);
  assert.doesNotMatch(card({}, {}), /data-misread/);
});

test('the list says which agent waits at a screen Sheepdog cannot read', () => {
  const row = (last_block, group = 'done') => nowList({ app: { agents: [{ pane_id: 'p', alias: 'agy', state: 'done', current_task: 'Fix it', attention: { group }, last_block }] } });
  assert.match(row({ question: '', answered: true, unread: true }), /Sheepdog can&#39;t read this screen|Sheepdog can't read this screen/);
  assert.match(row({ question: '', answered: true }), /Fix it/);
});
