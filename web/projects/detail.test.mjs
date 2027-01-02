import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';

registerHooks({ resolve: (s, c, next) => next(s.startsWith('/static/') ? new URL('..' + s, import.meta.url).href : s, c) });
const { markThread, partOf, signNames, threadAt, threadId } = await import('./detail.js');
const sample = (name) => JSON.parse(readFileSync(new URL(`../../internal/projects/testdata/${name}.json`, import.meta.url), 'utf8'));
const begun = sample('view-suggested-started');

test('an address leads to its thread, also by the suggestion the thread came from', () => {
  const { item, card } = begun.suggestions.flatMap((c) => c.items.map((i) => ({ card: c, item: i }))).find((x) => x.item.run);
  assert.equal(threadId(begun, item.id), item.run);
  assert.equal(threadAt(begun, item.id).run.id, item.run);
  assert.equal(threadAt({ ...begun, runs: [] }, item.id).offer.card, card);
  assert.deepEqual(threadAt(begun, 't99'), {});
  assert.deepEqual(threadAt(undefined, 't1'), {});
});

test('only an address of this project is one of its parts', () => {
  assert.deepEqual(['#p3k9/t2', '#p3k9', '#p3k/t2', '#p3k9/a%2Fb', '/voice#agent/x', null, '#p3k9/%'].map((h) => partOf(h, 'p3k9')), ['t2', '', '', 'a/b', '', '', '']);
  assert.equal(partOf('#/t2', ''), '');
});

// Catches: a mark that goes by the address, so that the name of a started suggestion is marked and its row is not.
test('every row of the open thread is marked, and no other', () => {
  const { item } = begun.suggestions.flatMap((c) => c.items.map((i) => ({ item: i }))).find((x) => x.item.run), id = begun.id;
  const a = (part) => { const has = new Map([['href', `#${id}/${part}`]]); return { getAttribute: (k) => has.get(k), hasAttribute: (k) => has.has(k), setAttribute: (k, v) => has.set(k, v), removeAttribute: (k) => has.delete(k) }; };
  const rows = [a(item.id), a(item.run), a('results'), a('t99')], box = { querySelectorAll: () => rows }, marked = () => rows.map((r) => r.getAttribute('aria-current') || '');
  for (const open of [item.id, item.run]) { markThread(box, begun, open); assert.deepEqual(marked(), ['true', 'true', '', '']); }
  markThread(box, begun, '');
  assert.deepEqual(marked(), ['', '', '', '']);
});

// Catches: a name whose sign is that of the minute it was written, and a sign that is put in again with each look.
test('a name in the lead’s words has the sign of now, and is touched only when that is another one', () => {
  let signs = 0;
  const label = {}, sign = { set outerHTML(svg) { signs++; label.svg = svg; } };
  const a = { dataset: { run: 't1' }, textContent: 'New header', querySelector: () => sign, setAttribute: (k, v) => { label[k] = v; } }, box = { querySelectorAll: () => [a] };
  const at = (status, more) => signNames(box, { runs: [{ id: 't1', status, done: 1, of: 2, ...more }] });
  at('working');
  at('working');
  assert.deepEqual([signs, label['aria-label']], [1, 'New header, working']);
  at('returned', { checked: {} });
  assert.deepEqual([signs, label['aria-label']], [2, 'New header, done']);
  assert.match(label.svg, /s-checked/);
  signNames(box, { runs: [] });
  assert.equal(signs, 2);
});
