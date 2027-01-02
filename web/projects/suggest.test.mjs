import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { briefFoot, briefHTML, cardHTML, inOrder, liveRows, oldCardHTML, suggestionOf, tick, ticksOf } from './suggest.js';

const sample = (name) => JSON.parse(readFileSync(new URL(`../../internal/projects/testdata/${name}.json`, import.meta.url), 'utf8'));
const view = sample('view-suggested'), started = sample('view-suggested-started');
const [old, card] = view.suggestions;
const text = (h) => h.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
const start = (h) => /<button class="pill ink"[^>]*>/.exec(h)?.[0];

test('ticked at first is what the lead would begin with, never more than can start', () => {
  assert.deepEqual(ticksOf(card), ['s4', 's5']);
  assert.deepEqual(ticksOf({ ...card, room: 1 }), ['s4']);
  assert.deepEqual(ticksOf({ ...card, items: card.items.map((i) => ({ ...i, blocked: i.id === 's4' ? 'New header works on the same files.' : '' })) }), ['s5']);
  assert.deepEqual(ticksOf({ ...card, items: card.items.map((i) => ({ ...i, begin: false })) }), []);
  for (const no of [{ room: 0 }, { blocked: 'Continue first.' }, { old: true }]) assert.deepEqual(ticksOf({ ...card, ...no }, ['s4']), []);
});

test('where no more fit a tap moves the first tick, and a row that started is not ticked any more', () => {
  const tight = { ...card, room: 2 };
  assert.deepEqual(tick(tight, undefined, 's6'), ['s5', 's6']);
  assert.deepEqual(tick(tight, ['s5', 's6'], 's5'), ['s6']);
  assert.deepEqual(tick({ ...card, room: 1 }, ['s4'], 's6'), ['s6']);
  assert.deepEqual(tick({ ...card, room: 0 }, undefined, 's6'), []);
  assert.deepEqual(ticksOf(started.suggestions[1], ['s4', 's5']), ['s5']);
  assert.deepEqual(inOrder(card, ['s6', 's4']), ['s4', 's6']); // as they stand on the card
});

test('the button says how many start, and is off while nothing can', () => {
  assert.match(text(cardHTML(view, card)), /Start 2$/);
  assert.doesNotMatch(start(cardHTML(view, card)), / disabled/);
  for (const [how, c] of [[{ kept: [] }, card], [{ shut: true }, card], [{}, { ...card, blocked: 'The lead is not running. Open it again first.' }]]) assert.match(start(cardHTML(view, c, how)), / disabled/);
  assert.match(text(cardHTML(view, { ...card, room: 1, room_say: 'Only 1 more can run now.' })), /Start 1 Only 1 more can run now\.$/);
});

test('after the tap the rows start and the button is locked', () => {
  const html = cardHTML(view, card, { busy: ['s4', 's5'] });
  assert.equal(text(html).match(/Starting/g).length, 2);
  assert.match(start(html), / disabled/);
  assert.equal(html.match(/data-act="tick"[^>]* disabled/g).length, 1);
});

test('a started row is its thread, one that did not start says why, and the foot goes when nothing is ticked', () => {
  const now = started.suggestions[1], html = cardHTML(started, now, { kept: ['s5'] });
  assert.match(text(html), /Redirect the old addresses Starting/);
  assert.match(text(html), /Did not start\. The terminal did not open\./);
  assert.match(text(html), /Start 1/);
  assert.equal(start(cardHTML(started, now, { kept: [] })), undefined);
  // The thread is not in the record any more.
  assert.match(text(cardHTML({ ...started, runs: [] }, now)), /Redirect the old addresses Closed/);
});

test('an old card is one line that starts nothing, with its threads that still run below it', () => {
  const html = oldCardHTML(started, started.suggestions[0]);
  assert.match(text(html), /^3 threads suggested, 2 started/);
  assert.doesNotMatch(html, /data-act/);
  assert.equal(html.split('</details>')[1].match(/class="lr"/g).length, 1); // t2 returned, t3 works
  const foot = briefFoot({ card: old, item: old.items[1] });
  assert.equal(text(foot), 'Ask for it again');
  assert.equal(text(briefFoot({ card, item: card.items[0] })), 'Ask for a change Start this one');
});

test('the brief has the words of the record, and says what a copy of the folder leaves out', () => {
  const of = suggestionOf(view, 's4');
  for (const words of [of.item.brief, ...of.item.points, ...of.item.files, 'Changes that are not committed are not in it.']) assert.ok(text(briefHTML(of)).includes(words), words);
  assert.doesNotMatch(briefHTML({ ...of, item: { ...of.item, copy: false } }), /its own copy/);
  const reads = text(briefHTML({ ...of, item: { ...of.item, write: false, copy: false } }));
  assert.match(text(briefHTML(of)), /Changes these files/);
  assert.match(reads, /Files to look at/); // it is told to change none
  assert.doesNotMatch(reads, /Changes these files/);
  assert.equal(suggestionOf(view, 't1'), null);
  assert.equal(suggestionOf({}, 's4'), null); // a project without cards
});

test('threads that all ended fold once you wrote again, and say done only after the check', () => {
  const run = (id, more) => ({ ...started.runs[0], id, ...more }), says = (runs, wrote = true) => text(liveRows(view, 'e1', runs, wrote));
  assert.match(says([run('a'), run('b')]), /^2 threads, all done/);
  assert.match(says([run('a'), run('b', { checked: null })]), /^2 threads, all returned/);
  assert.match(says([run('a'), run('b', { status: 'failed', result: null, checked: null })]), /^2 threads, 1 did not finish/);
  assert.doesNotMatch(says([run('a'), run('b')], false), /2 threads/);
  assert.doesNotMatch(says([run('a'), run('b', { status: 'working' })]), /2 threads/);
  assert.match(says(['a', 'b', 'c', 'd', 'e'].map((id) => run(id)), false), /2 more/);
  assert.doesNotMatch(says(['a', 'b', 'c', 'd'].map((id) => run(id)), false), /more/); // one more row is no longer than the line
});

test('a row takes no class that /voice hides or marks, as its stylesheet is on this page too', () => {
  const css = readFileSync(new URL('../voice/app.css', import.meta.url), 'utf8');
  const taken = new Set([...css.matchAll(/(?:^|[,}]\s*)\.([\w-]+)(?:::before)?(?=\s*[{,])/gm)].map((m) => m[1]));
  for (const cls of ['sr', 'live']) assert.ok(taken.has(cls), cls); // or this test sees nothing
  const rows = [cardHTML(view, card), cardHTML(view, card, { busy: ['s4'] }), cardHTML({ ...started, runs: [] }, started.suggestions[1]), oldCardHTML(started, started.suggestions[0])].join('').match(/<div class="[^"]+"/g);
  assert.ok(rows.length > 9);
  for (const row of rows) assert.deepEqual(row.slice(12, -1).split(' ').filter((c) => taken.has(c)), [], row);
});
