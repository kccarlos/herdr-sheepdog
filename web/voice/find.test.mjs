import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { around, createFind, Finder, hitsIn, placesIn, wanted } from './find.js';

// The same cases run in the app (ChatFindTests.swift).
const cases = JSON.parse(await readFile(new URL('../../ios/Tests/SheepdogKitTests/Terminal/chat-find.json', import.meta.url), 'utf8'));

// Catches: a mark that is a letter off behind an accent or an emoji, and a search that minds capitals.
test('capitals and accents do not matter, and what is marked is what was written', () => {
  for (const { words, typed, marks } of cases.matches) assert.deepEqual(placesIn(words, wanted(typed)).map(([from, to]) => words.slice(from, to)), marks, words + ' / ' + typed);
});

// Catches: a hit that no row shows (an address, an edit's lines, a thought), or one from two list items.
test('only what a person can see is looked in: messages, and names and commands of steps', () => {
  for (const { item, typed, hits } of cases.items) assert.equal(hitsIn(item, wanted(typed)), hits, JSON.stringify(item));
});

/** One user message on each line. */
const record = (has) => ([a, b] = []) => (a === undefined ? [] : Array.from({ length: b - a + 1 }, (_, i) => ({ id: a + i + '.0', line: a + i, kind: 'user', text: 'line' + ' cap'.repeat(has[a + i] || 0) })));

// Catches, case by case: a count without its "+", a hit lost with the 600 items, a place that moves with the news.
for (const { name, has, steps } of cases.walks) {
  test(name, () => {
    const finder = new Finder(), items = record(has);
    steps.forEach((s, i) => {
      if ('look' in s) finder.look(s.look, items(s.items), s.more);
      else if ('again' in s) finder.again(s.again, items(s.items), s.more);
      else if ('step' in s) finder.step(s.step);
      else if ('older' in s) finder.older(items(s.older), s.more, s.before ?? s.older[1] + 1);
      else finder.take(items(s.items), s.more);
      const is = { ...finder.count(), here: finder.count(true).said, at: finder.at?.line ?? null, nth: finder.at?.n, wants: finder.wants(), 'older?': finder.can(1), 'newer?': finder.can(-1) };
      for (const key of Object.keys(is)) if (key in s) assert.deepEqual(is[key], s[key], `step ${i + 1}: ${key}`);
    });
  });
}

// Catches: a place read aloud without the words around it, or with a whole page of them.
test('a place is read aloud with a few words around it', () => {
  const it = { kind: 'assistant', text: 'One cap.\n\n' + 'Then all three tries fail and the order waits. '.repeat(3) + 'The **cap** is 14 seconds in all, so the order is kept and sent later.' };
  assert.equal(around(it, 'cap', 0), 'One cap.');
  assert.equal(around(it, 'cap', 1), 'tries fail and the order waits. The cap is 14 seconds in all, so the order is');
  assert.equal(around(it, 'cap', 2), '');
});

// ---- the bar, with stand-in elements

class El {
  constructor(id = '') { Object.assign(this, { id, on: {}, kids: [], hidden: false, value: '', textContent: '', scrollTop: 0, clientHeight: 500, attrs: {}, top: 0, isConnected: true }); const c = this.cls = new Set(); this.classList = { add: (x) => c.add(x), remove: (x) => c.delete(x), contains: (x) => c.has(x) }; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  contains(e) { return e === this || this.kids.includes(e); }
  setAttribute(k, v) { this.attrs[k] = v; } toggleAttribute(k, v) { this.attrs[k] = v; }
  focus() { document.activeElement = this; } select() { this.selected = true; }
  closest() { return null; } querySelector() { return null; } querySelectorAll() { return []; }
  getBoundingClientRect() { return { top: this.top, bottom: this.top + 20, height: 20, left: 0 }; }
}
const turns = async (n = 8) => { for (let i = 0; i < n; i++) await new Promise(setImmediate); };

/** An open bar over a chat that holds these items. rows: their elements, by id. */
function bar(t, items, { more = false, rows = {}, state = {} } = {}) {
  const els = {}, $ = (id) => (els[id] ||= new El(id)), ranges = [];
  const stand = {
    document: { getElementById: $, activeElement: null, createRange: () => { const r = { setStart(n, o) { Object.assign(r, { startContainer: n, startOffset: o }); }, setEnd(n, o) { Object.assign(r, { endContainer: n, endOffset: o }); }, selectNodeContents(n) { r.startContainer = n.texts[0]; r.whole = true; }, getBoundingClientRect: () => ({ top: 100, bottom: 120, height: 20, left: 0 }) }; ranges.push(r); return r; },
      createTreeWalker: (el) => { const all = [...(el.texts || [])]; return { nextNode: () => all.shift() }; } },
    window: { CSS: { highlights: new Map() }, Highlight: class extends Set { constructor(...r) { super(r); } } },
    StaticRange: class { constructor(ends) { Object.assign(this, ends); ranges.push(this); } },
    NodeFilter: { SHOW_TEXT: 4, SHOW_ELEMENT: 1 }, Node: { ELEMENT_NODE: 1 }, requestAnimationFrame: (f) => { f(0); return 1; }, cancelAnimationFrame() {},
    setTimeout: (f) => setImmediate(f), clearTimeout: (id) => clearImmediate(id), // no test waits for a clock
  };
  const was = Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  t.after(() => was.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k])));
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  $('find-bar').kids = ['find-text', 'find-older', 'find-newer', 'find-done'].map($);
  const box = $('agent-chat-rows');
  $('agent-chat').kids = [box];
  const p = { els, ranges, went: [], cancels: 0, items, state, marks: stand.window.CSS.highlights };
  const chat = { box, page: async () => null, reveal: async (line) => { p.went.push(line); p.drawn(false); return true; }, cancel: () => { p.cancels++; }, rests: () => false, age: () => 0,
    held: () => ({ items: p.items, more }), item: (id) => p.items.find((it) => it.id === id), row: (id) => rows[id], hooks: (drawn) => { p.drawn = drawn; } };
  p.find = createFind({ state, chat });
  /** A key in an element of the bar; whether the page beyond it heard of it. */
  p.key = (id, key, mods = {}) => {
    let heard = true, prevented = false;
    const e = { key, target: $(id), preventDefault() { prevented = true; }, stopPropagation() { heard = false; }, ...mods };
    for (const f of $('find-bar').on.keydown) f(e);
    return { heard, prevented };
  };
  p.type = async (words, mods = {}) => { $('find-text').value = words; for (const f of $('find-text').on.input) f(mods); await turns(); };
  return p;
}
const says = (...texts) => texts.map((text, i) => ({ id: i + 1 + '.0', line: i + 1, kind: 'user', text }));

// Catches: a question answered, or the voice stopped, by a key that was meant for find.
test('no key in the bar reaches the page; Return goes on, Esc closes', async (t) => {
  const p = bar(t, says('a cap', 'the cap', 'cap'));
  p.find.open('a');
  await p.type('cap');
  for (const id of ['find-text', 'find-older', 'find-newer', 'find-done']) for (const key of ['1', '2', 'Enter', ' ', 'n', 't', 'm', 'ArrowDown']) assert.equal(p.key(id, key, { shiftKey: false }).heard, false, id + ' ' + key);
  assert.equal(p.key('find-older', 'Enter').prevented, false); // it presses the button
  assert.equal(p.key('find-text', 'f', { metaKey: true }).heard, true); // ⌘F is the page's
  await p.type('ca');
  p.key('find-text', 'Enter');
  p.key('find-text', 'Enter');
  p.key('find-text', 'Enter', { shiftKey: true });
  await turns();
  assert.equal(p.els['find-count'].textContent, '2 of 3');
  assert.deepEqual(p.key('find-older', 'Escape'), { heard: false, prevented: true });
  assert.equal(p.els['find-bar'].hidden, true);
});

// Catches: the keyboard left nowhere after Done, and ⌘F taken from the browser outside the chat.
test('the keyboard goes back to where it was; ⌘F is find only in the chat', (t) => {
  const p = bar(t, says('a cap')), { els } = p, press = (to = 'a') => { let taken = false; p.find.key({ key: 'f', metaKey: true, preventDefault() { taken = true; } }, to); return taken; };
  els['text-input'] = new El('text-input');
  els['text-input'].focus();
  assert.equal(press(), false);
  els['agent-chat-rows'].focus();
  assert.equal(press(''), false); // another tab shows
  assert.equal(press(), true);
  assert.deepEqual([document.activeElement.id, els['find-bar'].hidden], ['find-text', false]);
  els['find-done'].focus();
  assert.equal(press(), true); // again: back into the field
  assert.equal(document.activeElement.id, 'find-text');
  els['find-done'].on.click[0]();
  assert.equal(document.activeElement.id, 'agent-chat-rows');
});

// Catches: letters on their way to a Chinese word that are looked for, or whose Return goes to the next place.
test('a word that is being composed is left alone', async (t) => {
  const p = bar(t, says('付款失败', 'shi'));
  p.find.open('a');
  await p.type('shi', { isComposing: true });
  assert.equal(p.els['find-count'].textContent, '');
  assert.equal(p.key('find-text', 'Enter', { isComposing: true }).prevented, false);
  p.key('find-text', 'Escape', { isComposing: true });
  assert.equal(p.els['find-bar'].hidden, false);
  p.els['find-text'].value = '失败';
  p.els['find-text'].on.compositionend[0]();
  assert.equal(p.els['find-count'].textContent, '1 of 1');
});

// Catches: the chat moved twice for one bar, here and by what watches its size (chat.js).
test('the bar that comes and goes leaves the place of the chat to the chat', (t) => {
  const p = bar(t, says('a cap')), box = p.els['agent-chat-rows'];
  box.getBoundingClientRect = () => ({ top: p.els['find-bar'].hidden ? 100 : 160, bottom: 600, height: 440, left: 0 });
  p.els['find-bar'].hidden = true;
  box.scrollTop = 300;
  p.find.open('a');
  assert.equal(box.scrollTop, 300);
  p.find.close();
  assert.equal(box.scrollTop, 300);
});

// Catches: find that stays open over another agent, and a place on its way that arrives after Done.
test('another agent or another tab closes it, and ends the way to a place', async (t) => {
  const p = bar(t, says('a cap'));
  for (const to of ['b', '']) {
    p.find.open('a');
    await p.type('cap');
    const before = p.cancels;
    p.find.paint('a');
    assert.equal(p.els['find-bar'].hidden, false);
    p.find.paint(to);
    assert.deepEqual([p.els['find-bar'].hidden, p.cancels > before], [true, true]);
  }
});

// Catches: the chat going to the old place after the words were changed to some that are nowhere.
test('words that are nowhere end the way to the place before', async (t) => {
  const p = bar(t, says('a cap'));
  p.find.open('a');
  await p.type('cap');
  const before = p.cancels;
  await p.type('cape');
  assert.ok(p.cancels > before);
});

// Catches: "Could not load" that stays after a step to a place that is known; no word at all without the computer.
test('a step takes the old error away; without the computer it says that nothing is here', async (t) => {
  const p = bar(t, says('a cap', 'the cap'), { more: true });
  p.find.open('a');
  await p.type('cap');
  p.key('find-text', 'Enter');
  p.key('find-text', 'Enter');
  await turns();
  assert.equal(p.els['find-line-text'].textContent, 'Could not load older messages.');
  p.key('find-text', 'Enter', { shiftKey: true });
  await turns();
  assert.deepEqual([p.els['find-count'].textContent, p.els['find-line'].hidden], ['1 of 2+', true]);
  p.state.offline = true;
  await p.type('invoice');
  assert.deepEqual([p.els['find-count'].textContent, p.els['find-line-text'].textContent], ['', 'Only what is on this page.']);
});

const node = (data, parent) => ({ nodeType: 3, data, length: data.length, isConnected: true, parentElement: parent });
/** A row of the chat with its words at this height. */
function rowOf(words, top, cls = 'user') {
  const el = new El();
  el.top = top;
  el.cls.add(cls);
  el.texts = [node(words, el)];
  return el;
}

// Catches: marks for a whole long chat at each letter and each paint.
test('only rows near the view are marked, and not again while nothing changed', async (t) => {
  const items = says(...Array.from({ length: 50 }, () => 'eee')), rows = Object.fromEntries(items.map((it, i) => [it.id, rowOf('eee', i * 200)]));
  const p = bar(t, items, { rows });
  p.els['agent-chat-rows'].getBoundingClientRect = () => ({ top: 0, bottom: 600, height: 600, left: 0 });
  p.find.open('a');
  await p.type('e');
  assert.equal(p.marks.get('found').size, 18); // the six rows nearest, of 50; the place is in the last one
  assert.equal(p.marks.get('found-at').size, 1);
  const made = p.ranges.length;
  for (let i = 0; i < 5; i++) { p.drawn(false); p.find.paint('a'); }
  assert.equal(p.ranges.length, made);
  p.drawn(true);
  assert.ok(p.ranges.length > made);
});

// Catches: a place in the part of a file's name that is cut, with nothing to open that has it.
test("the title of the step you are at is shown whole, and the word in it is the one marked", async (t) => {
  const title = new El(), head = new El(), el = new El(), other = rowOf('the cap', 0);
  title.texts = [node('ios/Sources/Sheepdog/Find.swift', title)];
  head.texts = [node('Edit', head), ...title.texts];
  el.cls.add('tool');
  el.querySelector = (s) => (s === '.mono' ? title : s === '.grow' ? head : null);
  const items = [{ id: '1.0', line: 1, kind: 'tool', tool: { name: 'Edit', what: 'edit', title: 'ios/Sources/Sheepdog/Find.swift', input: '+ x' } }, ...says('', 'the cap').slice(1)];
  const p = bar(t, items, { rows: { '1.0': el, '2.0': other } });
  p.els['agent-chat-rows'].querySelectorAll = (s) => [el, other].filter((x) => x.cls.has(s.slice(1)));
  p.find.open('a');
  await p.type('sheepdog');
  const [range] = p.marks.get('found-at');
  assert.deepEqual([el.cls.has('found-step'), range.startContainer.data.slice(range.startOffset, range.endOffset)], [true, 'Sheepdog']);
  await p.type('cap');
  assert.equal(el.cls.has('found-step'), false);
});
