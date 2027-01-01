// app.js in a page of stand-in elements: whose words go where, which the pure modules cannot see.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';

registerHooks({ resolve: (s, c, next) => next(s.startsWith('/static/') ? new URL('..' + s, import.meta.url).href : s, c) });

const sample = JSON.parse(readFileSync(new URL('../../internal/projects/testdata/view.json', import.meta.url), 'utf8'));
/** A project whose lead rests and nothing waits, with its own panes. */
const project = (id, more) => ({ ...sample, id, name: id, line: '1 working', line_kind: 'working', needs_you: 0, question_ids: [], decisions: [], open_decision: undefined, asks: undefined, lead: { ...sample.lead, pane_id: 'lead-' + id, state: 'idle' }, ...more });
const ASK = { n: 1, at: sample.last_at, text: 'Keep the blog?', options: ['Keep', 'Drop'] };
const key = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);

const el = () => {
  const on = {}, classes = new Set();
  return { on, dataset: {}, style: { setProperty() {}, removeProperty() {} }, value: '', textContent: '', innerHTML: '', hidden: false, options: [], selectedOptions: [], kids: [],
    classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c), toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)), contains: (c) => classes.has(c) },
    addEventListener: (e, f) => { const was = on[e]; on[e] = was ? (x) => { was(x); f(x); } : f; }, setAttribute() {}, removeAttribute() {}, append() {}, focus() {}, matches: () => false, contains: () => false, scrollIntoView() {},
    insertBefore(e, next) { e.remove(); e.in = this; this.kids.splice(next ? this.kids.indexOf(next) : this.kids.length, 0, e); }, remove() { const p = this.in; if (p) p.kids.splice(p.kids.indexOf(this), 1); this.in = null; },
    get firstElementChild() { return this.kids[0]; }, get nextElementSibling() { return this.in?.kids[this.in.kids.indexOf(this) + 1]; }, showModal() { this.open = true; }, show() { this.open = true; }, close() { this.open = false; }, querySelector: () => null, querySelectorAll: () => [] };
};
const turns = async (n = 40) => { while (n--) await new Promise((r) => { setImmediate(r); }); };
let boots = 0;

/** net.views has the projects; net.answer(path, body) what an act gets: [status, body], or a promise of it. */
async function boot(t, net, hash) {
  const els = {}, kept = {}, ticks = [];
  net.posts = [];
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body });
  const at = new URL('http://127.0.0.1:7777/projects' + hash);
  const win = el(), doc = { ...el(), body: el(), documentElement: el(), getElementById: (id) => (els[id] ||= el()), createElement: el };
  const fetch = async (url, init = {}) => {
    const path = String(url);
    if (path === '/api/auth/challenge') return reply(200, { daemon_id: 'D1', nonce: 'n' });
    if (path === '/api/auth/session') return reply(200, {});
    if (init.method) { net.posts.push([path, JSON.parse(init.body)]); return reply(...await net.answer(path)); }
    if (path === '/api/hello') return reply(200, { computer: { id: 'D1', name: 'Mac' } });
    if (path === '/api/state') return reply(200, { projects: net.views, agents: [], questions: net.questions || [] });
    if (path === '/api/projects') return reply(200, { projects: net.views, archived: [] });
    const [, id, chat] = /^\/api\/projects\/(\w+)(\/chat)?/.exec(path) || [];
    if (chat) return reply(200, { rev: 'r', items: net.items || [], more: false });
    const found = net.views.find((v) => v.id === id); // as it was when it was asked for
    if (id && net.hold) await net.hold;
    return found ? reply(200, found) : reply(404, {});
  };
  const idb = { open() {
    const o = { result: { transaction() {
      const tx = { objectStore: () => ({ get: () => ({ result: { deviceId: 'd', key: key.privateKey } }) }) };
      setImmediate(() => tx.oncomplete());
      return tx;
    } } };
    queueMicrotask(() => o.onsuccess());
    return o;
  } };
  const storage = { getItem: (k) => kept[k] ?? null, setItem: (k, v) => { kept[k] = v; }, removeItem: (k) => { delete kept[k]; } };
  win.matchMedia = () => ({ matches: false, addEventListener() {} });
  win.BroadcastChannel = net.Channel;
  const stand = { document: doc, window: win, matchMedia: win.matchMedia, location: at, history: { length: 1, replaceState() {} }, fetch, indexedDB: idb, localStorage: storage, sessionStorage: storage, innerWidth: 360, CSS: { supports: () => true }, navigator: { userAgent: '', maxTouchPoints: 0 },
    EventSource: class { addEventListener(e, f) { if (e === 'open') net.look = f; } close() {} }, setInterval: (f) => { ticks.push(f); return 0; }, setTimeout: (f, ms) => (ms > 5000 ? undefined : setImmediate(f)), // no test waits for a clock
    clearTimeout: (x) => clearImmediate(x) };
  const before = Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  t.after(async () => { await turns(); before.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k])); });
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  await import('./app.js?boot=' + ++boots);
  await turns();
  const event = { preventDefault() {}, timeStamp: 1e9 };
  return { els, field: els.words, settle: turns,
    chat: () => els['agent-chat-rows'].kids.map((k) => k.innerHTML).join('\n'),
    type(words) { els.words.value = words; els.words.on.input(event); },
    send: () => els.composer.on.submit(event),
    press(dataset) { const b = { dataset, tagName: 'BUTTON', closest: () => null, matches: () => false }; doc.on.click({ ...event, target: { closest: (s) => (s === 'button, a' ? b : null) } }); },
    async open(id) { const oldURL = at.href; at.hash = '#' + id; win.on.hashchange({ oldURL }); await turns(); },
    /** The computer has news: the page reads again. */
    async news() { net.look(); await turns(); },
    async tick() { ticks.forEach((f) => f()); await turns(); } };
}

test('words sent before the project was read stay in the field, and go once it was', async (t) => {
  let read;
  const net = { views: [project('pa')], hold: new Promise((r) => { read = r; }), answer: () => [200, { kind: 'sent', included: 0 }] };
  const page = await boot(t, net, '#pa');
  page.type('The map has moved');
  page.send();
  await page.settle();
  assert.deepEqual([page.field.value, net.posts], ['The map has moved', []]);
  read();
  await page.settle();
  page.send();
  await page.settle();
  assert.deepEqual([page.field.value, net.posts], ['', [['/api/projects/pa/say', { text: 'The map has moved' }]]]);
});

test('words begun on a card of one project never come into the field of another', async (t) => {
  const question = { id: 'q1', kind: 'answer_prompt', pane_id: 'lead-pa', summary: 'May I?', own_words: 'answer', options: [{ index: 1, label: 'Yes' }] };
  const net = { views: [project('pa', { question_ids: ['q1'], needs_you: 1, line_kind: 'needs_you' }), project('pb')], questions: [question] };
  const page = await boot(t, net, '#pa');
  page.els.cards.on.input({ target: { dataset: { words: 'q1' }, value: 'Only the tests' } });
  await page.open('pb');
  page.type('For B');
  await page.tick();
  assert.equal(page.field.value, 'For B');
  await page.news();
  await page.open('pa');
  assert.equal(page.field.value, ''); // the question is still open: they are still on its card
  await page.open('pb');
  // The question ends while B is open: the words wait in the draft of A.
  [net.questions, net.views[0]] = [[], project('pa')];
  await page.news();
  assert.equal(page.field.value, 'For B');
  await page.open('pa');
  assert.equal(page.field.value, 'Only the tests');
});

test('an answer that arrives late empties only the field it was written in', async (t) => {
  let answer;
  const net = { views: [project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' }), project('pb')], answer: () => new Promise((r) => { answer = r; }) };
  const page = await boot(t, net, '#pa');
  page.press({ act: 'own' });
  page.type('Until summer');
  page.send();
  await page.settle();
  await page.open('pb');
  page.type('For B');
  net.views[0] = project('pa');
  answer([200, net.views[0]]);
  await page.settle();
  assert.deepEqual(net.posts, [['/api/projects/pa/decisions/1', { text: 'Until summer' }]]);
  assert.equal(page.field.value, 'For B');
  await page.open('pa');
  assert.equal(page.field.value, ''); // it went: it is no draft any more
});

const UNSURE = [409, { code: 'unsure', error: 'This may have reached the lead.', fix: 'Look at its terminal before you send it again.' }];
test('a message that may have arrived is not offered to be sent again, and goes once the record has it', async (t) => {
  const net = { views: [project('pa')], answer: () => UNSURE };
  const page = await boot(t, net, '#pa');
  page.type('Delete the old pages');
  page.send();
  await page.settle();
  assert.match(page.chat(), /This may have reached the lead\.[^]*\/voice#agent\/lead-pa\/term"[^>]*>Open its terminal/);
  assert.doesNotMatch(page.chat(), /Not sent|Try again|data-act="edit"/);
  assert.equal(page.field.value, '');
  net.items = [{ id: '1', line: 1, kind: 'user', text: 'Delete the old pages' }];
  await page.open('');
  await page.open('pa');
  await page.tick();
  assert.match(page.chat(), /Delete the old pages/);
  assert.doesNotMatch(page.chat(), /This may have reached/);
});

test('an answer that may have arrived says so, with the way to look', async (t) => {
  const net = { views: [project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' })], answer: () => UNSURE };
  const page = await boot(t, net, '#pa');
  page.press({ act: 'own' });
  page.type('Until summer');
  page.send();
  await page.settle();
  assert.match(page.els.cards.innerHTML, /This may have reached the lead\.[^]*You wrote: Until summer[^]*Open its terminal/);
  assert.doesNotMatch(page.els.cards.innerHTML, /Not taken/);
  assert.equal(page.field.value, '');
});

test('a read that began before an act was answered does not bring the old project back', async (t) => {
  let read;
  const old = project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' });
  const net = { views: [old, project('pb')], answer: () => { net.views = [project('pa'), project('pb')]; return [200, net.views[0]]; } };
  const page = await boot(t, net, '#pa');
  await page.open('pb');
  net.hold = new Promise((r) => { read = r; });
  await page.open('pa'); // from what is known, while it is read again
  net.hold = null;
  page.press({ decide: 'pa/1', option: '0' });
  await page.settle();
  assert.equal(page.els.cards.innerHTML, '');
  read();
  await page.settle();
  assert.equal(page.els.cards.innerHTML, '');
});

test('the settings fill when the project was read, and keep what is typed after that', async (t) => {
  let read;
  const net = { views: [project('pa')], hold: new Promise((r) => { read = r; }) };
  const page = await boot(t, net, '#pa/settings');
  assert.equal(page.els['set-name']?.value || '', '');
  read();
  await page.settle();
  assert.deepEqual([page.els['set-name'].value, page.els['set-atonce'].value], ['pa', '3']);
  page.els['set-name'].value = 'Another name';
  await page.tick();
  assert.equal(page.els['set-name'].value, 'Another name');
});

// Catches: a yes to the lead that the agent in the call hears, and a page that lets the call go unseen.
test('a call in another tab has its row here, and pauses while the lead asks', async (t) => {
  const said = [], call = { pane: 'w3:p6', spoken: 'blog', program: 'Antigravity', it: 'blog', s: 'listening', row: 'Listening', time: '2:14', amber: false, muted: false, waits: [] };
  let hears;
  class Channel { constructor() { hears = (data) => this.onmessage({ data }); } postMessage(m) { said.push(m); } }
  const net = { Channel, views: [project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' }), project('pb')], answer: () => { net.views[0] = project('pa'); return [200, net.views[0]]; } };
  const page = await boot(t, net, '#pa');
  assert.ok(page.els.vc.hidden);
  hears({ call: { ...call, waits: [{ id: 'decision:pa/1', agent: 'pa' }, { id: 'q9', agent: 'Shop tests' }] } });
  assert.deepEqual([page.els.vc.hidden, page.els['vc-name'].textContent, page.els['vc-row'].textContent, page.els['vc-news-name'].textContent], [false, 'blog', 'Listening · 2:14', 'Shop tests']);
  assert.equal(said.at(-1).asks, true);
  hears({ call: { ...call, s: 'paused', row: 'Paused' } });
  assert.match(page.els.cards.innerHTML, /Tap to answer\. blog can’t hear you now\./);
  page.press({ decide: 'pa/1', option: '0' });
  await page.settle();
  assert.equal(said.at(-1).asks, false);
  page.els.vc.on.click({ target: { closest: () => ({ dataset: { vc: 'back' } }) } });
  assert.equal(said.at(-1).press, 'back');
  hears({ call: null, ended: '' });
  assert.equal(page.els.vc.hidden, true);
});
