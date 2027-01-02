import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chatOffered, chatRows, createChat, endFor, fold, fromLine, itemHTML, stillSent, trimmed, withoutPictures } from './chat.js';

const item = (line, kind, more = {}) => ({ id: line + '.0', line, kind, text: kind + ' ' + line, ...more });
const tool = (line, state = 'done', more = {}) => ({ id: line + '.0', line, kind: 'tool', tool: { name: 'Bash', what: 'run', title: 'go ' + line, state, ...more } });
const lines = (chat) => chat.items.map((it) => it.line);

test('nothing an agent wrote becomes markup, whatever field it is in', () => {
  const evil = '<img src=x onerror=alert(1)>"\'';
  const pics = [{ ref: evil, name: evil }, { ref: 'lost' + evil, name: evil }];
  const lost = new Map([['lost' + evil, evil]]);
  const items = ['user', 'assistant', 'thinking', 'notice', evil].flatMap((kind, i) => [
    { id: evil + i, line: i, at: evil, kind, text: evil, images: pics, cut: true }, { id: evil + i + 'l', line: i, kind, text: (evil + '\n').repeat(40) }]);
  for (const what of ['run', 'edit', evil]) for (const state of ['running', 'done', 'failed', evil]) items.push({ id: evil + what + state, line: 9, kind: 'tool', images: pics, tool: { name: evil, what, title: evil, input: '-' + evil + '\n+' + evil, output: evil, state } });
  const html = [];
  const all = (rows) => rows.forEach((r) => { html.push(r.rows ? r.head : r.html()); if (r.rows) all(r.rows); });
  all(chatRows({ items, sent: [{ id: 1, text: evil }], working: true, trouble: evil }, { lost, src: '/x?ref=' }));
  const out = html.join('');
  assert.ok(out.match(/&lt;img src=x/g).length > 100);
  assert.doesNotMatch(out, /<img src=x|<[a-z]+ [^>]*onerror=alert\(1\)>/);
  for (const [tag] of out.matchAll(/<[a-z][^>]*>/g)) assert.match(tag, /^<[a-z]+\d?( [\w-]+(="[^"<>]*")?)*\/?>$/i); // no value ends its attribute
});

test('news replaces what may have changed: from the oldest step that still ran, else from the last item', () => {
  const items = [item(1, 'user'), tool(2, 'running'), tool(3), item(4, 'assistant')];
  assert.equal(fromLine(items), 2);
  assert.equal(fromLine(items.filter((it) => it.line !== 2)), 4);
  assert.equal(fromLine([tool(0, 'running'), ...Array.from({ length: 150 }, (_, i) => item(i + 1, 'assistant'))]), 150); // too far up to wait for
  assert.equal(fromLine([]), undefined);
  const chat = fold({}, { rev: 'a', items, more: true });
  const next = fold(chat, { rev: 'b', items: [tool(2), tool(3), item(4, 'assistant'), item(5, 'user')] }, { from: 2 });
  assert.deepEqual([next.rev, lines(next), next.items[1].tool.state, next.more], ['b', [1, 2, 3, 4, 5], 'done', true]);
  // Too far back to say it all again: the daemon says from where on it did.
  assert.deepEqual(lines(fold(chat, { rev: 'b', from: 4, items: [item(4, 'assistant'), item(5, 'user')] }, { from: 2 })), [1, 2, 3, 4, 5]);
  assert.deepEqual(fold(chat, { rev: 'c', unchanged: true }, { from: 4 }), { ...chat, rev: 'c' });
});

test('an older page comes in front and does not hide what is new since; another conversation takes the place of all', () => {
  const chat = { rev: 'a', items: [item(5, 'user')], more: true };
  const up = fold(chat, { rev: 'z', items: [item(3, 'user'), item(4, 'assistant')] }, { before: 5 });
  assert.deepEqual([up.rev, lines(up), up.more], ['a', [3, 4, 5], false]);
  for (const asked of [{ from: 5 }, { before: 5 }]) assert.deepEqual(fold(chat, { rev: 'n', reset: true, more: true, items: [item(1, 'user')] }, asked), { rev: 'n', items: [item(1, 'user')], more: true });
});

test('steps in a row fold and the one that runs stays in sight; words in between keep them apart', () => {
  const rows = (items, more) => chatRows({ items, ...more });
  const shape = (list) => list.map((r) => (r.rows ? [r.key, r.rows.map((x) => x.key)] : r.key));
  const items = [item(1, 'user'), tool(2), item(3, 'thinking'), tool(4, 'failed'), tool(5, 'running'), item(6, 'assistant'), tool(7), item(8, 'thinking', { text: '' })];
  const list = rows(items);
  assert.deepEqual(shape(list), ['i1.0', ['r2.0', ['i2.0', 'i3.0', 'i4.0']], 'i5.0', 'i6.0', 'i7.0']);
  assert.match(list[1].head, /<b>2 steps<\/b>.*go 4.*1 failed/);
  assert.match(list[2].html(), /Running/);
  // A step that comes in above joins the fold, which stays the same one.
  assert.deepEqual(shape(chatRows({ items: [tool(0), ...items.slice(1)] }, { was: list }))[0], ['r2.0', ['i0.0', 'i2.0', 'i3.0', 'i4.0']]);
});

test('the time is shown once for a while, and again after a silence or on another day', () => {
  const at = (h, m, day = 5) => new Date(2026, 0, day, h, m).toISOString();
  const items = [item(1, 'user', { at: at(9, 0) }), item(2, 'assistant', { at: at(9, 20) }), item(3, 'user', { at: at(9, 40) }), item(4, 'user', { at: at(23, 50) }), item(5, 'user', { at: at(0, 10, 6) }), item(6, 'user')];
  const rows = chatRows({ items }, { now: new Date(2026, 0, 6, 12).getTime() });
  assert.deepEqual(rows.filter((r) => /^t/.test(r.key)).map((r) => [r.key, r.of.match(/>(\w+),/)[1]]), [['t1.0', 'Yesterday'], ['t4.0', 'Yesterday'], ['t5.0', 'Today']]);
});

test('a line that is only the path of a picture shown is left out, and nothing else', () => {
  const left = (words, names = ['total.png', 'my pic.png']) => withoutPictures(words, names);
  assert.equal(left('Here:\n/tmp/out/total.png\n`out/total.png`\n![the total](/tmp/total.png "T")\n![x](</tmp/my pic.png>)\n![x](my%20pic.png)\ndone'), 'Here:\ndone');
  for (const kept of ['see /tmp/total.png', '/tmp/other.png', '`rm total.png`', 'https://example.com/total.png', '![a](x.png) and ![b](total.png)', '```\n/tmp/total.png\n```', '/tmp/total.png.bak']) assert.equal(left(kept), kept);
  assert.equal(left('/tmp/total.png', []), '/tmp/total.png');
  const it = { kind: 'assistant', text: 'Done.\n\n/tmp/total.png', images: [{ ref: '1.0', name: 'total.png' }] };
  const html = itemHTML(it, { src: '/i?ref=' });
  assert.match(html, /<p>Done\.<\/p><\/div><button [^>]*data-ref="1\.0"[^>]*><img loading="lazy" alt="total\.png" src="\/i\?ref=1\.0">/);
  assert.doesNotMatch(html, /\/tmp/);
  const without = itemHTML(it, { lost: new Map([['1.0', 'total.png is no longer there.']]) });
  assert.doesNotMatch(without, /<img/);
  assert.match(without, /\/tmp\/total\.png.*total\.png is no longer there\./s); // then the path says where it was
});

test('sent words wait until the record has them, each message for its own', () => {
  const sent = [{ id: 1, text: 'go  on', at: 0, after: 4 }, { id: 2, text: 'go on', at: 0, after: 4 }];
  const ids = (list) => list.map((s) => s.id);
  assert.deepEqual(ids(stillSent(sent, [item(3, 'user', { text: 'go on' }), item(5, 'assistant', { text: 'go on' })], 1)), [1, 2]); // an older one, and not the user's
  const one = stillSent(sent, [item(5, 'user', { text: 'Go: go\non.' })], 1);
  assert.deepEqual(ids(one), [2]);
  assert.deepEqual(ids(stillSent(one, [item(5, 'user', { text: 'go on' })], 1)), [2]); // that one is taken
  assert.deepEqual(stillSent(one, [item(5, 'user', { text: 'go on' }), item(6, 'user', { text: 'go on' })], 1), []);
  assert.deepEqual(stillSent([{ id: 3, text: 'a long story', at: 0, after: 0 }], [item(1, 'user', { text: 'a long…', cut: true })], 1), []);
  assert.deepEqual([stillSent(sent, [], 59_999).length, stillSent(sent, [], 60_000).length, stillSent(sent, [], 60_000, 1).length], [2, 0, 2]);
  const secret = [{ id: 4, text: 'use sk-ant-abc for it', at: 0, after: 0 }, { id: 5, text: 'use it for that', at: 0, after: 0 }];
  assert.deepEqual(ids(stillSent(secret, [item(1, 'user', { text: 'use [REDACTED] for it' })], 1)), [5]); // the record does not say secrets
});

test('a long conversation lets its oldest items go, in whole lines', () => {
  const two = (n) => Array.from({ length: n }, (_, i) => [item(i, 'user'), { ...item(i, 'assistant'), id: i + '.1' }]).flat();
  const chat = { rev: 'a', items: two(300), more: false };
  assert.equal(trimmed(chat), chat);
  const less = trimmed({ ...chat, items: [...two(300), item(300, 'user')] });
  assert.deepEqual([less.items[0].id, less.items.length, less.more], ['100.0', 401, true]);
});

test('a step shows its whole command, an edit its lines, and long words of the user fold', () => {
  const long = 'go test ./... ' + '-run X '.repeat(20);
  assert.match(itemHTML(tool(1, 'done', { title: long })), /<pre>go test/);
  assert.match(itemHTML(tool(1)), /^<p class="step">/); // nothing to open
  assert.match(itemHTML(tool(1, 'failed', { what: 'edit', input: 'a\n-old\n+new', output: 'no' })), /Failed.*<span class="minus">.*-old<\/span><span class="plus">.*\+new<\/span><\/pre><pre>.*no<\/pre>/);
  assert.match(itemHTML(item(1, 'user', { text: 'x\n'.repeat(30) })), /Show more/);
  assert.doesNotMatch(itemHTML(item(1, 'user')), /Show more/);
  assert.match(itemHTML(item(1, 'assistant', { cut: true })), /It is longer/);
});

test('the tab is hidden only from a computer that is known not to have it', () => {
  assert.deepEqual([undefined, [], ['files'], ['files', 'chat']].map(chatOffered), [true, false, false, true]);
});

// ---- the page, with stand-in elements that keep their children

class El {
  constructor(tag) { Object.assign(this, { tagName: tag.toUpperCase(), kids: [], dataset: {}, on: {}, open: false, html: '', sets: 0, moves: 0, scrollTop: 0, clientHeight: 500, hidden: false }); }
  get innerHTML() { return this.html; }
  set innerHTML(v) { this.html = v; this.sets++; for (const k of this.kids) k.parentElement = null; this.kids = []; }
  get firstElementChild() { return this.kids[0] || null; }
  get nextElementSibling() { return this.parentElement?.kids[this.parentElement.kids.indexOf(this) + 1] || null; }
  get isConnected() { return this.root || Boolean(this.parentElement?.isConnected); }
  get scrollHeight() { return this.kids.length * 100; }
  append(...els) { for (const e of els) this.insertBefore(e, null); }
  remove() { const { parentElement: p } = this; if (this.contains(document.activeElement)) document.activeElement = null; if (p) p.kids.splice(p.kids.indexOf(this), 1); this.parentElement = null; }
  insertBefore(e, next) { e.remove(); e.moves++; e.parentElement = this; this.kids.splice(next ? this.kids.indexOf(next) : this.kids.length, 0, e); }
  addEventListener(type, f) { this.on[type] = f; }
  querySelector(s) { return s === 'details[open]' && this.opened ? {} : null; }
  querySelectorAll() { return []; }
  contains(e) { return e === this || this.kids.some((k) => k.contains(e)); }
  removeAttribute(k) { delete this[k]; } setAttribute(k, v) { this[k] = v; } focus() { document.activeElement = this; } showModal() { this.shown = true; }
  get text() { return this.html.replace(/<[^>]*>/g, ' ') + this.kids.map((k) => k.text).join(' '); }
}

const AGENT = { pane_id: 'm:pay', alias: 'payments', state: 'idle' };
/** A chat in sight. answer: what the computer says to the next request; its status and body, or an error. */
function page(t, answer) {
  const els = {}, was = ['document', 'window', 'ResizeObserver'].map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  t.after(() => was.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k])));
  globalThis.document = { getElementById: (id) => (els[id] ||= Object.assign(new El('div'), { root: true })), createElement: (tag) => new El(tag), activeElement: null, body: { getBoundingClientRect: () => ({ top: 0 }) } };
  globalThis.ResizeObserver = class { constructor(f) { p.resized = f; } observe() {} };
  globalThis.window = { ResizeObserver };
  const p = { els, now: 1e12, asked: [], said: [], answer, agent: { ...AGENT } };
  t.mock.method(Date, 'now', () => p.now);
  const paint = () => chat.paint(p.away ? null : p.agent);
  const authedFetch = async (url) => {
    p.asked.push(url);
    const got = await p.answer(url);
    return { ok: got[0] < 300, status: got[0], json: async () => { if (got[1] === undefined) throw new Error('not JSON'); return got[1]; } };
  };
  const chat = createChat({ state: { host: 'Studio' }, authedFetch, tell: (words) => p.said.push(words), changed: () => paint() });
  p.chat = chat;
  p.box = els['agent-chat-rows'];
  p.top = 100; // where the chat begins on the page
  p.box.getBoundingClientRect ||= () => ({ top: p.top });
  p.wait = async (ms) => { p.now += ms; chat.tick(!p.away); await new Promise(setImmediate); };
  p.scroll = (top) => { p.box.scrollTop = top; p.box.on.scroll(); };
  p.paint = paint;
  p.asks = () => p.asked.map((u) => u.replace('/api/agents/m%3Apay/chat', ''));
  chat.open('m:pay');
  paint();
  p.resized();
  return p;
}
const of = (...items) => [200, { rev: 'r', items }];

test('it is read by the clock: faster while the agent works, slower after errors, never twice at once, not when out of sight', async (t) => {
  const p = page(t, () => of(item(1, 'user'), item(2, 'assistant')));
  await p.wait(0);
  assert.deepEqual(p.asks(), ['']);
  p.answer = () => [200, { rev: 'r', unchanged: true }];
  await p.wait(3999);
  assert.equal(p.asked.length, 1);
  await p.wait(1);
  assert.equal(p.asks()[1], '?rev=r&from=2');
  p.agent.state = 'working';
  p.paint();
  assert.match(p.box.text, /Working…/);
  // Nothing new came, and still its time goes on; after an answer it begins again.
  p.agent.state_since = new Date(Date.now() - 3 * 60_000).toISOString();
  p.paint();
  assert.match(p.box.text, /Working for 3 min/);
  p.agent.state_since = new Date(Date.now()).toISOString();
  p.paint();
  assert.match(p.box.text, /Working…/);
  await p.wait(1500);
  assert.equal(p.asked.length, 3);
  let come;
  p.answer = () => new Promise((resolve) => { come = resolve; });
  await p.wait(1500);
  await p.wait(9000);
  assert.equal(p.asked.length, 4); // the last one has not come back
  come([502, undefined]);
  await p.wait(0);
  assert.match(p.box.text, /user 1.*could not be read \(502\)/s); // what was there stays
  p.answer = () => { throw new Error('gone'); };
  await p.wait(3999);
  assert.equal(p.asked.length, 4);
  await p.wait(1);
  await p.wait(7999);
  assert.equal(p.asked.length, 5);
  p.away = true;
  await p.wait(60_000);
  assert.equal(p.asked.length, 5);
  p.away = false;
  assert.match(p.box.text, /Studio did not answer/);
  p.answer = () => [200, { rev: 'r', unchanged: true }];
  await p.wait(0);
  assert.doesNotMatch(p.box.text, /did not answer/);
  const { length } = p.asked;
  await p.wait(1500);
  assert.equal(p.asked.length, length + 1); // as fast as before
});

test('news changes only what is new: what is open or selected above is not drawn again or moved', async (t) => {
  const p = page(t, () => of(item(1, 'assistant'), tool(2), tool(3, 'running')));
  await p.wait(0);
  const [first, two, three] = p.box.kids;
  two.opened = true; // the reader opened this step, and the keyboard is on it
  two.focus();
  const was = [first, two].map((el) => [el.sets, el.moves]);
  p.answer = () => of(tool(3), item(4, 'assistant', { text: 'All **done**' }));
  await p.wait(4000);
  const [, run, four] = p.box.kids;
  assert.deepEqual([p.box.kids[0], run.kids[1].kids[0], run.kids[1].kids[1], p.box.kids.length], [first, two, three, 3]); // both steps are in the fold now
  assert.deepEqual([run.open, document.activeElement], [true, two]); // and so is it
  assert.deepEqual([[first.sets, first.moves], two.sets], [was[0], was[1][0]]);
  assert.match(four.innerHTML, /<strong>done/);
  assert.deepEqual(p.said, ['payments: All **done**']); // once, and nothing when the page was opened
  await p.wait(4000);
  assert.deepEqual([p.said.length, four.sets], [1, 1]);
});

test('a bar that comes above the chat moves nothing that is being read', async (t) => {
  const p = page(t, () => [200, { rev: '1', items: Array.from({ length: 30 }, (_, i) => ({ id: 'i' + i, kind: 'assistant', text: 'Words ' + i })) }]);
  await p.wait(5000);
  Object.defineProperty(p.box, 'scrollHeight', { value: 2000 });
  Object.defineProperty(p.box, 'clientHeight', { value: 500, writable: true });
  p.resized();
  p.scroll(700);
  Object.assign(p, { top: 145 });
  p.box.clientHeight = 455;
  p.resized();
  assert.equal(p.box.scrollTop, 745);
});

test('it stays at its end only while the reader is there; earlier messages move nothing that is being read', async (t) => {
  const some = (from, n) => Array.from({ length: n }, (_, i) => item(from + i, 'assistant'));
  const p = page(t, () => [200, { rev: 'r', items: some(50, 10), more: true }]);
  const latest = p.els['agent-chat-end'];
  await p.wait(0);
  assert.deepEqual([p.box.scrollTop, latest.hidden], [p.box.scrollHeight, true]);
  p.scroll(300);
  assert.equal(latest.hidden, false);
  p.answer = () => of(item(59, 'assistant'), item(60, 'assistant'));
  await p.wait(4000);
  assert.equal(p.box.scrollTop, 300);
  p.scroll(150); // near the top
  p.answer = () => [200, { rev: 'later', items: some(40, 10) }];
  await p.wait(100);
  assert.equal(p.asks().at(-1), '?rev=r&before=50');
  assert.equal(p.box.scrollTop, 150 + 1000 - 100); // ten came in above, and "Show earlier" went
  p.answer = () => [200, { rev: 'r', unchanged: true }];
  await p.wait(4000);
  assert.equal(p.asks().at(-1), '?rev=r&from=60'); // not later: that answer did not have what was new
  const many = some(60, 700), rows = p.box.kids.length;
  p.answer = () => of(...many);
  await p.wait(4000);
  assert.equal(p.box.kids.length, rows + 699); // nothing goes while the reader is further up
  p.chat.press({ dataset: { chat: 'end' } });
  await p.wait(4000);
  assert.equal(p.box.kids.length, 401); // with "Show earlier"
  p.scroll(100);
  p.answer = () => [200, { rev: 'n', reset: true, items: some(1, 9) }]; // another conversation
  await p.wait(4000);
  assert.equal(p.box.scrollTop, p.box.scrollHeight);
  p.scroll(100);
  p.box.clientHeight = 200; // the keyboard comes up, and the browser scrolls
  p.scroll(p.box.scrollHeight - 200);
  assert.equal(latest.hidden, false);
  p.chat.press({ dataset: { chat: 'end' } });
  assert.deepEqual([p.box.scrollTop, latest.hidden], [p.box.scrollHeight, true]);
});

test('sent words are there at once, and go when the record has them or they did not go out', async (t) => {
  const p = page(t, () => of(item(1, 'user', { text: 'fix it' })));
  await p.wait(0);
  const says = () => p.box.kids.map((k) => k.text.replace(/\s+/g, ' ').trim());
  const went = p.chat.send('fix it');
  assert.deepEqual(says(), ['You: fix it', 'You: fix it Sending']);
  went(true);
  assert.match(says()[1], /Sent$/);
  p.answer = () => of(item(1, 'user', { text: 'fix it' }), item(2, 'user', { text: 'fix it' }));
  await p.wait(1500); // soon, though the agent does not work yet
  assert.deepEqual(says(), ['You: fix it', 'You: fix it']);
  p.chat.send('and that')(false);
  assert.equal(p.box.kids.length, 2);
  p.chat.send('and that')(true);
  p.away = true;
  await p.wait(61_000);
  p.away = false;
  p.answer = () => [200, { rev: 'r', unchanged: true }];
  await p.wait(0);
  assert.equal(p.box.kids.length, 2);
});

test('words sent to a busy agent stay until it takes them up; a command goes a minute after its turn', async (t) => {
  const p = page(t, () => of(item(1, 'user')));
  p.agent.state = 'working';
  p.paint();
  await p.wait(0);
  p.answer = () => [200, { rev: 'r', unchanged: true }];
  p.chat.send('then the docs')(true);
  await p.wait(600_000);
  await p.wait(0);
  assert.match(p.box.text, /then the docs/);
  p.agent.state = 'idle';
  p.paint();
  await p.wait(59_000);
  assert.match(p.box.text, /then the docs/);
  await p.wait(1000);
  assert.doesNotMatch(p.box.text, /then the docs/);
});

test('a new agent has its record with its first words: they are asked for at once, whatever failed before', async (t) => {
  const p = page(t, () => [404, { error: 'No record yet.', reason: 'not_found' }]);
  for (const ms of [0, 4000, 8000, 16_000, 30_000]) await p.wait(ms);
  assert.equal(p.asked.length, 5);
  const went = p.chat.send('hello');
  await p.wait(100);
  assert.equal(p.asked.length, 5); // not before they are there
  p.answer = () => of(item(1, 'user', { text: 'hello' }));
  went(true);
  await p.wait(100);
  assert.equal(p.asked.length, 6);
  assert.doesNotMatch(p.box.text, /No record yet|Sent/);
  p.answer = () => [200, { rev: 'r', unchanged: true }];
  p.agent.state = 'working'; // words from another screen
  p.paint();
  await p.wait(100);
  assert.equal(p.asked.length, 7);
});

test('what the reader opens stays in sight, and a page too short to scroll is at its end', async (t) => {
  const steps = (from, n) => Array.from({ length: n }, (_, i) => tool(from + i));
  const p = page(t, () => [200, { rev: 'r', items: steps(50, 9), more: true }]);
  const latest = p.els['agent-chat-end'];
  await p.wait(0);
  p.chat.press({ dataset: { chat: 'older' } });
  p.answer = () => [502, undefined];
  await p.wait(0);
  p.answer = () => [200, { rev: 'r', items: steps(40, 9), more: false }];
  await p.wait(4000);
  assert.deepEqual(p.asks().slice(1), ['?rev=r&before=50', '?rev=r&before=50']); // still wanted after the miss
  assert.equal(latest.hidden, true);
  p.answer = () => of(tool(58), ...Array.from({ length: 9 }, (_, i) => item(60 + i, 'assistant')));
  await p.wait(4000);
  assert.equal(p.box.scrollTop, p.box.scrollHeight);
  p.box.scrollTop = p.box.scrollHeight - 500; // as a browser has it
  Object.defineProperty(p.box, 'scrollHeight', { get: () => 3000, configurable: true });
  p.box.on.toggle();
  assert.equal(latest.hidden, false);
  const { scrollTop } = p.box;
  p.agent.state = 'working';
  p.paint();
  assert.equal(p.box.scrollTop, scrollTop);
  // A picture above comes in: only a browser that does not make up for it is helped.
  const above = { target: { getBoundingClientRect: () => ({ bottom: 200 }) } };
  p.box.getBoundingClientRect = () => ({ top: 0 });
  Object.defineProperty(p.box, 'scrollHeight', { get: () => 3200, configurable: true });
  p.box.on.load(above);
  assert.equal(p.box.scrollTop, scrollTop + 200);
  Object.defineProperty(p.box, 'scrollHeight', { get: () => 3400, configurable: true });
  p.box.on.load({ target: { getBoundingClientRect: () => ({ bottom: 700 }) } }); // in sight: it grows down
  assert.equal(p.box.scrollTop, scrollTop + 200);
});

test('an agent without a record says why and points to its terminal; another agent starts anew', async (t) => {
  const p = page(t, () => [404, { error: 'Sheepdog cannot read what this agent says.', reason: 'unsupported_kind' }]);
  assert.match(p.box.text, /Reading the conversation/);
  await p.wait(0);
  assert.match(p.box.innerHTML + p.box.kids[0].innerHTML, /cannot read what this agent says\..*data-tab="term"/);
  let late;
  p.answer = () => new Promise((resolve) => { late = resolve; });
  await p.wait(4000);
  p.chat.open('m:docs');
  p.answer = () => of();
  await p.wait(0);
  late(of(item(1, 'user', { text: 'for payments' })));
  await p.wait(0);
  assert.match(p.box.text, /Nothing was said in this conversation yet/);
  assert.equal(p.asked.at(-1), '/api/agents/m%3Adocs/chat');
});

// Catches: a sign-in that ran out, or an error on the way, was taken for an agent without a chat.
test('there is no chat when the computer refuses the first read, or twice does not answer it', async (t) => {
  const p = page(t, () => [404, { error: 'No.' }]);
  const after = async (...answers) => {
    p.chat.open('');
    p.chat.open('m:pay');
    for (const answer of answers) { p.answer = () => answer; await p.wait(30_000); }
    return p.chat.none();
  };
  const no = [404, { error: 'No.' }], empty = of();
  assert.deepEqual([await after(), await after(no), await after([401, {}]), await after([502]), await after([502], [502])], [false, true, false, false, true]);
  assert.deepEqual([await after(empty), await after(empty, no), await after([502], empty, [502], [502])], [false, false, false]);
});

test('a picture that does not come is asked for once more, then says why; it opens large', async (t) => {
  const p = page(t, () => of(item(1, 'assistant', { images: [{ ref: '1.0', name: 'total.png' }, { ref: '1.1', name: 'odd.png' }] })));
  await p.wait(0);
  const img = { tagName: 'IMG', alt: 'total.png', src: '/there', closest: () => ({ dataset: { ref: '1.0' } }) };
  const fails = async (more) => { p.box.on.error({ target: { ...img, ...more } }); await new Promise(setImmediate); };
  p.chat.press({ dataset: { chat: 'picture' }, querySelector: () => img });
  assert.deepEqual([p.els['chat-picture'].shown, p.els['chat-picture-img'].src, p.els['chat-picture-title'].textContent], [true, '/there', 'total.png']);
  p.answer = () => [200, {}];
  let src;
  const odd = { alt: 'odd.png', closest: () => ({ dataset: { ref: '1.1' } }), set src(v) { src = v; }, get src() { return src; } };
  p.box.on.error({ target: Object.defineProperties({ tagName: 'IMG' }, Object.getOwnPropertyDescriptors(odd)) });
  await new Promise(setImmediate);
  assert.equal(src, '/api/agents/m%3Apay/chat/image?ref=1.1');
  assert.doesNotMatch(p.box.text, /could not/);
  await fails(odd); // the computer has it, the browser cannot show it
  assert.match(p.box.text, /odd\.png could not be shown\./);
  p.answer = () => [404, { error: 'The file is gone.', reason: 'gone' }];
  await fails();
  assert.match(p.box.text, /total\.png is no longer there\./);
  assert.doesNotMatch(p.box.kids[0].innerHTML, /<img/); // neither is asked for again
});

test('a picture the computer did not answer for is asked for again when it answers, not for ever', async (t) => {
  const p = page(t, () => of(item(1, 'assistant', { images: [{ ref: '1.0', name: 'total.png' }] })));
  await p.wait(0);
  const img = { tagName: 'IMG', alt: 'total.png', src: '/there', closest: () => ({ dataset: { ref: '1.0' } }) };
  for (let i = 0; i < 4; i++) {
    p.answer = () => { throw new Error('no network'); };
    img.src = '/there';
    p.box.on.error({ target: img });
    await new Promise(setImmediate);
    p.answer = () => [200, { rev: 'r', unchanged: true }];
    await p.wait(4000);
    assert.equal(img.src, i < 3 ? '/api/agents/m%3Apay/chat/image?ref=1.0' : '/there');
  }
  assert.match(p.box.text, /total\.png could not be shown\./);
});

// Catches: a tool's pictures went out of sight with the folded steps, or showed twice in an open one.
test("the pictures of folded steps stand under the fold, in order, and not again inside it", () => {
  const pic = (line, state) => ({ ...tool(line, state), images: [{ ref: line + '.0', name: line + '.png' }] });
  const refs = (html) => [...html.matchAll(/data-ref="([^"]+)"/g)].map((m) => m[1]);
  const list = chatRows({ items: [pic(1), tool(2), pic(3, 'running'), pic(4)] });
  assert.deepEqual(list.map((r) => r.key), ['r1.0', 'p1.0', 'i3.0', 'p3.0', 'p4.0']);
  assert.deepEqual(list[0].rows.flatMap((r) => refs(r.html())), []);
  assert.deepEqual(list.slice(1).flatMap((r) => refs(r.html())), ['1.0', '3.0', '4.0']);
  assert.deepEqual(chatRows({ items: [pic(1)] }).map((r) => r.key), ['i1.0', 'p1.0']); // one step: the same two rows
});

// Catches: a picture drawn anew, and so loaded anew, when its step joined a fold; or the open fold shut.
test('a step and a picture that join an open fold leave the pictures there as they are', async (t) => {
  const pic = (line, state) => ({ ...tool(line, state), images: [{ ref: line + '.0', name: line + '.png' }] });
  const p = page(t, () => of(pic(1), tool(2, 'running')));
  await p.wait(0);
  const [one, first] = p.box.kids;
  p.answer = () => of(tool(2)); // from the line that ran
  await p.wait(4000);
  const [run] = p.box.kids;
  run.open = true;
  assert.deepEqual([p.box.kids[1], run.kids[1].kids[0]], [first, one]);
  const was = [first.sets, first.moves];
  p.answer = () => of(tool(2), pic(3));
  await p.wait(4000);
  assert.deepEqual([p.box.kids[0], run.open, p.box.kids.length], [run, true, 3]);
  assert.deepEqual([p.box.kids[1], first.sets, first.moves], [first, ...was]);
  assert.match(p.box.kids[2].innerHTML, /data-ref="3\.0"/);
});

// A chat with pictures 1.0, 2.0 and 3.0, the middle one open large.
async function large(t, items) {
  const pics = (line, ...refs) => item(line, 'assistant', { images: refs.map((ref) => ({ ref, name: ref + '.png' })) });
  const p = page(t, () => of(...(items || [pics(1, '1.0'), pics(2, '2.0'), pics(3, '3.0')])));
  p.pics = pics;
  await p.wait(0);
  p.chat.press({ dataset: { chat: 'picture', ref: '2.0' }, querySelector: () => ({ alt: '2.0.png', src: '/two' }) });
  const [dialog, img, prev, next] = ['', '-img', '-prev', '-next'].map((id) => p.els['chat-picture' + id] || (p.els['chat-picture' + id] = new El('div')));
  Object.assign(p, { dialog, img, prev, next });
  p.shown = () => decodeURIComponent(img.src.split('ref=')[1] || img.src);
  p.key = (key, more) => dialog.on.keydown({ key, preventDefault() {}, ...more });
  p.swipe = (dx, dy = 0, fingers = 1) => {
    const at = (x, y) => ({ clientX: x, clientY: y });
    dialog.on.touchstart({ touches: Array.from({ length: fingers }, () => at(100, 100)) });
    dialog.on.touchend({ changedTouches: [at(100 + dx, 100 + dy)] });
  };
  p.ends = () => [prev['aria-disabled'], next['aria-disabled']];
  return p;
}

test('a picture open large goes to the one before and after: keys, buttons and a swipe', async (t) => {
  const p = await large(t);
  assert.deepEqual([p.prev.hidden, p.next.hidden, ...p.ends()], [false, false, 'false', 'false']);
  p.key('ArrowRight');
  assert.deepEqual([p.shown(), p.els['chat-picture-title'].textContent, ...p.ends()], ['3.0', '3.0.png', 'false', 'true']);
  p.key('ArrowRight'); // the end
  assert.equal(p.shown(), '3.0');
  p.key('ArrowLeft', { altKey: true }); // the browser's Back
  assert.equal(p.shown(), '3.0');
  p.prev.on.click();
  assert.equal(p.shown(), '2.0');
  p.swipe(80); // the finger to the right: older
  assert.deepEqual([p.shown(), ...p.ends()], ['1.0', 'true', 'false']);
  p.swipe(80);
  p.swipe(-20); // too short
  p.swipe(-80, 90); // a scroll
  p.swipe(-80, 0, 2); // a pinch
  globalThis.window.visualViewport = { scale: 2 }; // zoomed: the finger moves the picture
  p.swipe(-80);
  assert.equal(p.shown(), '1.0');
  globalThis.window.visualViewport = { scale: 1 };
  p.swipe(-80);
  assert.equal(p.shown(), '2.0');
  p.next.on.click();
  assert.equal(p.shown(), '3.0');
});

test('pictures that come meanwhile leave the one looked at, and lost ones are passed over', async (t) => {
  const p = await large(t);
  p.key('ArrowRight');
  p.answer = () => of(p.pics(3, '3.0'), p.pics(4, '4.0', '4.1'));
  await p.wait(4000);
  assert.deepEqual([p.shown(), ...p.ends()], ['3.0', 'false', 'false']);
  // 4.0 is gone, and that comes out only when it is looked at.
  p.key('ArrowRight');
  assert.equal(p.shown(), '4.0');
  p.answer = () => [404, { error: 'The file is gone.', reason: 'gone' }];
  p.img.on.error({ target: p.img });
  await new Promise(setImmediate);
  await new Promise(setImmediate);
  assert.equal(p.shown(), '4.1'); // on the same way
  p.key('ArrowLeft');
  assert.equal(p.shown(), '3.0');
  p.dialog.on.close();
  p.key('ArrowLeft');
  assert.equal(p.img.src, undefined);
});

// Catches: a line for an agent whose record does not say it, one that goes away with news that do not, and the last conversation's under another one.
test('how full the context is stays until the record says another, and goes with its conversation', async (t) => {
  const p = page(t, () => [200, { rev: 'a', items: [item(1, 'user')], context_used: 0 }]);
  const shown = async (got) => { p.answer = () => [200, got]; await p.wait(4000); const el = p.els['agent-chat-context']; return el.hidden ? '' : el.textContent; };
  await p.wait(0);
  assert.equal(p.els['agent-chat-context'].textContent, 'Context 0% used');
  assert.equal(await shown({ rev: 'b', items: [item(1, 'user'), item(2, 'assistant')], context_used: 62 }), 'Context 62% used');
  assert.equal(await shown({ rev: 'c', items: [item(2, 'assistant')] }), 'Context 62% used');
  assert.equal(await shown({ rev: 'c', unchanged: true }), 'Context 62% used');
  assert.equal(await shown({ rev: 'd', reset: true, items: [item(1, 'user')] }), '');
});

test('one picture alone has no arrows', async (t) => {
  const p = await large(t, [item(1, 'assistant', { images: [{ ref: '2.0', name: '2.0.png' }] })]);
  assert.deepEqual([p.prev.hidden, p.next.hidden], [true, true]);
});

test("the page that the daemon really sends reads as a chat", async () => {
  const page = JSON.parse(await readFile(new URL('../../testdata/protocol/rest/chat.json', import.meta.url), 'utf8'));
  const chat = fold({}, page);
  assert.equal(fromLine(chat.items), page.items[1].line); // the line of the step that still runs
  const html = [];
  const all = (rows) => rows.forEach((r) => { html.push(r.rows ? r.head : r.html()); if (r.rows) all(r.rows); });
  all(chatRows({ items: chat.items }, { src: '/p?ref=' }));
  for (const part of [/Fix the total\./, /src="\/p\?ref=file\.0\.0"/, /<strong>Looking<\/strong>/, /\/w\/shop\/total\.go/, /go test/, /FAIL/, /Running/, /Usage limit reached/]) assert.match(html.join('\n'), part);
});

test('a page can put rows of its own between the words, and then only another day is said', () => {
  const now = new Date(2027, 0, 2, 12).getTime(), at = (day, hour) => new Date(2027, 0, day, hour).toISOString();
  const own = { id: 'x', cls: 'mine', html: '<p>between</p>', at: at(2, 9) };
  const shape = (items) => chatRows({ items, sent: [], working: true }, { now, calm: true }).map((r) => [r.key, r.cls]);
  // Steps before and after it do not fold over it, and three hours of silence are not said.
  assert.deepEqual(shape([tool(1), own, tool(2, 'done', {}), item(3, 'assistant', { at: at(2, 12) })]), [['i1.0', 'tool'], ['ix', 'mine'], ['i2.0', 'tool'], ['i3.0', 'assistant'], ['work', '']]);
  assert.equal(chatRows({ items: [item(1, 'user', { at: at(1, 9) }), own], sent: [], working: true }, { now, calm: true }).filter((r) => r.cls === 'mid').length, 2);
});

// ---- find in a chat (find.js) takes the reader to a line the chat does not hold

/** A record of user messages on lines 1 to `last.n`, in pages of 40 as the computer gives them. */
const recordTo = (last) => (url) => {
  const q = new URL('http://x' + url).searchParams, all = Array.from({ length: last.n }, (_, i) => item(i + 1, 'user'));
  if (last.rev && q.get('rev') !== last.rev) return [200, { rev: last.rev, reset: true, more: false, items: [item(1, 'user')] }];
  if (q.has('from')) return of(...all.filter((it) => it.line >= Number(q.get('from'))));
  const upTo = all.filter((it) => !q.has('before') || it.line < Number(q.get('before')));
  return [200, { rev: 'r', items: upTo.slice(-40), more: upTo.length > 40 }];
};
const keysOf = (p) => p.box.kids.map((k) => Number(k.text.match(/user (\d+)/)?.[1])).filter(Boolean);
const spans = (p) => { const k = keysOf(p); return [k[0], k.at(-1), k.length]; };
const settled = () => new Promise(setImmediate).then(() => new Promise(setImmediate));

test('a place is shown with its page and the one after it', () => {
  assert.deepEqual([endFor(50, [41, 121, 81], 161), endFor(100, [41, 121, 81], 161), endFor(130, [41, 121, 81], 161), endFor(5, [], 161)], [121, 161, 161, 161]);
});

// Catches: a jump that reads the whole way up, a hole between what is shown and the newest, and a Latest that leads nowhere.
test('a line far up shows with what is around it; reading on down closes up with the newest, and Latest leads there', async (t) => {
  const last = { n: 400 }, p = page(t, recordTo(last)), { find } = p.chat;
  await p.wait(0);
  for (let before = 361; before > 1; before -= 40) await find.page(before); // as the finder does
  assert.deepEqual(spans(p), [361, 400, 40]); // what find reads is not put into the chat
  const asked = p.asked.length;
  assert.equal(await find.reveal(50), true);
  assert.deepEqual([spans(p), p.asked.length - asked, p.els['agent-chat-end'].hidden], [[41, 120, 80], 2, false]);
  last.n = 401;
  await p.wait(5000); // news comes, and nothing here moves
  assert.deepEqual(spans(p), [41, 120, 80]);
  for (let i = 0; i < 6; i++) { p.scroll(p.box.scrollHeight - 500); await settled(); }
  assert.deepEqual(spans(p), [41, 401, 361]); // no line twice, none left out
  p.scroll(0);
  await p.wait(5000);
  assert.equal(spans(p)[0], 1);
  assert.equal(await find.reveal(2), true);
  p.chat.press({ dataset: { chat: 'end' } });
  assert.deepEqual([p.box.scrollTop, p.els['agent-chat-end'].hidden], [p.box.scrollHeight, true]);
});

// Catches: the chat following its end again because the place happens to be near it.
test('at a place near the end news does not move the reader, until they scroll or press Latest', async (t) => {
  const last = { n: 20 }, p = page(t, recordTo(last));
  await p.wait(0);
  await p.chat.find.reveal(19);
  p.scroll(p.box.scrollHeight - 500);
  const top = p.box.scrollTop;
  last.n = 21;
  await p.wait(5000);
  assert.deepEqual([p.box.scrollTop, p.els['agent-chat-end'].hidden], [top, false]);
  p.box.on.wheel({});
  p.scroll(p.box.scrollHeight - 500);
  last.n = 22;
  await p.wait(5000);
  assert.deepEqual([p.box.scrollTop, p.els['agent-chat-end'].hidden], [p.box.scrollHeight, true]);
});

// Catches: pages of the record before shown, or counted, after /clear made another one.
test('a record that begins again while an older page is read takes the place of all, and find is told', async (t) => {
  const last = { n: 400 }, p = page(t, recordTo(last)), { find } = p.chat;
  let told = 0;
  find.hooks(() => {}, () => { told++; });
  await p.wait(0);
  await find.page(361);
  await find.reveal(330);
  last.rev = 's';
  assert.deepEqual(await find.page(321), { gone: true });
  assert.deepEqual([spans(p), told], [[1, 1, 1], 1]);
});

// Catches: two quick presses, where the answer about the first one comes last and wins.
test('of two ways to a place only the last one counts', async (t) => {
  const p = page(t, recordTo({ n: 400 })), now = p.answer;
  await p.wait(0);
  for (const before of [361, 321, 281]) await p.chat.find.page(before);
  let late;
  p.answer = (url) => new Promise((f) => { late = () => f(now(url)); });
  const first = p.chat.find.reveal(290);
  await settled();
  p.answer = now;
  assert.equal(await p.chat.find.reveal(390), true);
  late();
  assert.equal(await first, undefined);
  assert.deepEqual(spans(p), [361, 400, 40]);
});

// Catches: the chat that jumps far up after Done, Latest or Send, when the page for a place comes late.
for (const [what, act] of [['find was closed', (p) => p.chat.find.cancel()], ['Latest was pressed', (p) => p.chat.press({ dataset: { chat: 'end' } })], ['words were sent', (p) => p.chat.send('go on')]]) {
  test('a place whose page comes after ' + what + ' does not move the chat', async (t) => {
    const p = page(t, recordTo({ n: 400 })), now = p.answer;
    await p.wait(0);
    for (const before of [361, 321, 281]) await p.chat.find.page(before);
    let late;
    p.answer = (url) => new Promise((f) => { late = () => f(now(url)); });
    const way = p.chat.find.reveal(250);
    await settled();
    p.answer = now;
    act(p);
    const was = [keysOf(p), p.box.scrollTop];
    late();
    assert.equal(await way, undefined);
    assert.deepEqual([keysOf(p), p.box.scrollTop, p.els['agent-chat-end'].hidden], [...was, true]);
  });
}

test('words sent from a place further up show at the end', async (t) => {
  const p = page(t, recordTo({ n: 400 }));
  await p.wait(0);
  for (const before of [361, 321, 281]) await p.chat.find.page(before);
  await p.chat.find.reveal(250);
  assert.deepEqual(spans(p), [241, 320, 80]);
  p.chat.send('go on');
  assert.deepEqual([spans(p)[0], p.box.kids.at(-1).className.includes('sent'), p.box.scrollTop], [361, true, p.box.scrollHeight]);
});

test('an older page that does not come leaves the chat as it is', async (t) => {
  const p = page(t, recordTo({ n: 400 }));
  await p.wait(0);
  p.answer = () => { throw new Error('gone'); };
  assert.equal(await p.chat.find.reveal(5), false);
  assert.deepEqual(spans(p), [361, 400, 40]);
});

// Catches: names as links in your words or in a step, and a message that is drawn again, with the
// selection in it lost, each time the record is read or a thread has another state.
test('the words of an agent can be changed as they are drawn, and are drawn again only for what they are made from', () => {
  const pic = { ref: 'r1', name: 'a.png' }, items = [item(1, 'user'), item(2, 'thinking'), tool(3), item(4, 'notice'), item(5, 'assistant', { text: '**Hi**', images: [pic] })];
  const seen = [], words = { html: (made, it) => { seen.push(it.id); return '[' + made + ']'; }, of: 'a' };
  const rows = (list, how) => chatRows({ items: list }, { words, lost: new Map(), ...how });
  const flat = (list) => list.flatMap((r) => r.rows || [r]), last = (list, how) => rows(list, how).at(-1).of;
  const list = flat(rows(items));
  assert.deepEqual(seen, []); // only when a row is drawn
  const html = list.map((r) => r.html());
  assert.deepEqual(seen, ['5.0']);
  assert.match(html.at(-1), /^<div class="card-body words">\[<p><strong>Hi<\/strong><\/p>\]<\/div><button class="picture"/);
  assert.equal(itemHTML({ kind: 'assistant', text: '' }, { words }), '');

  const [it] = items.slice(-1), was = last(items);
  assert.equal(typeof was, 'string');
  assert.equal(last([{ ...it, images: [{ ...pic }] }], { words: { ...words } }), was);
  for (const other of [last([{ ...it, text: 'Hi' }]), last([{ ...it, cut: true }]), last([{ ...it, images: [] }]), last([it], { lost: new Map([['r1', 'It is gone.']]) }), last([it], { words: { ...words, of: 'b' } })]) assert.notEqual(other, was);
  // The other rows, and a chat without the option, are compared as before.
  assert.equal(rows(items)[0].of, items[0]);
  assert.equal(chatRows({ items: [it] }, {}).at(-1).of, it);
  assert.equal(chatRows({ items: [it] }, { lost: new Map([['r1', 'It is gone.']]) }).at(-1).of, null);
});
