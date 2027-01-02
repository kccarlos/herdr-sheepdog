// app.js in a page of stand-in elements: the wiring the pure modules cannot see.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { registerHooks } from 'node:module';
import { setTimeout as wait } from 'node:timers/promises';
import { Terminal } from '../static/xterm/xterm.mjs';

registerHooks({ resolve: (s, c, next) => next(s.startsWith('/static/') ? new URL('..' + s, import.meta.url).href : s, c) });

let changed = () => {}; // called when the page writes what until() looks at
const el = () => {
  const on = {}, classes = new Set();
  let html = '';
  return { on, dataset: {}, style: {}, value: '', textContent: '', get innerHTML() { return html; }, set innerHTML(v) { html = v; changed(); }, hidden: true, children: [],
    classList: { add: (c) => classes.add(c), remove: (c) => { classes.delete(c); changed(); }, toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)), contains: (c) => classes.has(c) },
    addEventListener: (e, f) => { const before = on[e]; on[e] = before ? (x) => { before(x); f(x); } : f; }, setAttribute() {}, removeAttribute() {}, append() {}, appendChild() {},
    contains: () => false, kids: [], insertBefore(e, next) { e.remove(); e.in = this; this.kids.splice(next ? this.kids.indexOf(next) : this.kids.length, 0, e); }, remove() { const { in: p } = this; if (p) p.kids.splice(p.kids.indexOf(this), 1); this.in = null; },
    get firstElementChild() { return this.kids[0]; }, get nextElementSibling() { return this.in?.kids[this.in.kids.indexOf(this) + 1]; }, focus() {}, showModal() { this.open = true; }, close() { this.open = false; on.close?.({}); }, querySelector: () => null, querySelectorAll: () => [] };
};
const key = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);
// A signature takes as long as it takes. A page waits for its own before it goes: what
// comes after one would reach the next test's page.
const signs = new Set(), sign = crypto.subtle.sign.bind(crypto.subtle);
crypto.subtle.sign = (...a) => { const p = sign(...a); signs.add(p); return p; };
const turns = () => new Promise((resolve) => { let n = 20; const next = () => (n-- ? setImmediate(next) : resolve()); next(); });
let boots = 0;

async function boot(t, origin, { saved = true, questions = 1, turn = [200, { reply: 'Two agents work.' }], ua = '', stored = {}, hash = '', kept = {}, port, resized, wide = false, touch = 0, refuses = false, standalone, copied, iconOK = true, silent = false, named, locks } = {}) {
  const els = {}, calls = [], sent = [], answers = [], waits = [], asks = [], sockets = [], keys = [], net = { refuses, silent }, asked = Array.from({ length: questions }, (_, i) => ({ id: 'fask-' + i, kind: 'answer_prompt', question: 'Release?', options: [{ index: 1, label: 'Allow release' }] }));
  let session = false;
  (els['auth-gate'] = el()).classList.add('hidden');
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body });
  const icon = { href: '/static/apple-touch-icon.png' };
  const doc = { ...el(), hidden: false, hasFocus: () => false, getElementById: (id) => (els[id] ||= el()), createElement: el, body: el(), querySelector: (s) => (s.includes('apple-touch-icon') ? icon : el()) };
  const idb = { open() {
    if (net.silent) return {};
    const later = (o) => (queueMicrotask(() => o.onsuccess?.()), o);
    return later({ result: { transaction() {
      const tx = { objectStore: () => ({ delete() {}, get: () => ({ result: saved ? { deviceId: 'dev-1', key: key.privateKey } : undefined }) }) };
      setImmediate(() => tx.oncomplete());
      return tx;
    } } });
  } };
  const fetch = async (url, init) => {
    calls.push(url);
    if (net.hangs) { if (url === '/api/turn') keys.push(init.headers['Idempotency-Key']); if (url.startsWith('/api/factory') && init.method) net.lostKey = init.headers['Idempotency-Key']; return new Promise((_, reject) => { init.signal?.addEventListener('abort', () => reject(init.signal.reason)); }); }
    if (net.refuses && /^\/api\/(state|auth)/.test(url)) return url === '/api/auth/challenge' ? reply(200, { daemon_id: 'D1', nonce: 'n' }) : reply(401, { reason: 'device_revoked' });
    if (url === '/static/apple-touch-icon.png') return { ok: iconOK, blob: async () => 'the icon' };
    if (url === '/api/turn') return keys.push(init.headers['Idempotency-Key']), sent.push(JSON.parse(init.body).text), reply(...await (net.turn || turn));
    if (net.space && /^\/api\/(agents$|agents\/reopen$|spaces)/.test(url)) return init.method && (net.sent ||= []).push([init.method, url.slice(5), init.body && JSON.parse(init.body), init.headers['Idempotency-Key'], init.signal.ms]), net.space(url.slice(5), init.method, reply);
    if (url.startsWith('/api/usage/') && net.usage) return (net.usages ||= []).push([init.method, url, init.headers?.['Idempotency-Key']]), net.usage(reply);
    if (net.at && url in net.at) return (net.asked ||= []).push(url), net.at[url] ? reply(200, net.at[url]) : reply(404, { reason: 'not_found' });
    if (url.endsWith('/code-state')) return (net.looks ||= []).push(decodeURIComponent(url.slice(12))), reply(202, { ok: true });
    if (url.startsWith('/api/agents/') && init.method === 'POST') { (net.acts ||= []).push([decodeURIComponent(url.slice(12)), JSON.parse(init.body), init.headers['Idempotency-Key']]); return net.act ? net.act() : reply(200, { ok: true, spoken: 'Done.' }); }
    if (url.startsWith('/api/agents/') && net.slow) { const late = url.includes('/screen') ? net.screen : { files: net.files }; (net.reads ||= []).push(decodeURIComponent(url.slice(12))); return new Promise((resolve) => { net.slow.push(() => resolve(reply(200, late))); }); }
    if (url.startsWith('/api/agents/')) return (net.reads ||= []).push(decodeURIComponent(url.slice(12))), url.includes('/screen') ? reply(net.screen ? 200 : 502, net.screen) : reply(200, { files: net.files || [] });
    if (url.includes('&before=')) return net.older ? reply(200, net.older) : reply(500, {});
    if (url.startsWith('/api/conversation')) return reply(200, { items: net.items || [], next_before: net.before });
    if (url.startsWith('/api/events')) return reply(200, net.events || []);
    if (url === '/api/feedback') return (net.marks ||= []).push(JSON.parse(init.body)), reply(200, {});
    if (url.startsWith('/api/factory/projects/')) return (init.method === 'POST' ? ((net.posts ||= []).push([url.slice(22), JSON.parse(init.body), init.headers['Idempotency-Key']]), session || net.paired ? reply(...(net.factory || [200, { ok: true }])) : reply(403, { code: 'proof_required', error: 'proof_required' })) : net.graph ? net.graph(url).then((tasks) => reply(200, { tasks })) : reply(200, { tasks: net.tasks || [] }));
    if (url === '/api/state') return reply(200, { questions: [...asked], agents: net.agents, factory: net.projects, voice: { mode: 'gemini', client: { platform: 'ios' }, ...net.voice }, ...net.app });
    if (net.spaces && url === '/api/spaces') return reply(200, net.spaces);
    if (net.plans && url === '/api/plans') return reply(200, { plans: net.plans });
    if (url === '/api/assistants') return reply(503, { code: 'off' });
    if (url === '/api/hello') return reply(200, { computer: { id: 'D1' } });
    if (url === '/api/auth/challenge') return reply(200, { daemon_id: 'D1', nonce: 'n' });
    if (url === '/api/auth/session') return session = true, reply(200, {});
    if (url === '/api/pending/answer') answers.push(JSON.parse(init.body).id);
    if (url === '/api/pending/answer' && net.answer) return reply(...net.answer);
    if (url === '/api/pending/answer') return session ? reply(200, { ok: true }) : reply(403, { error: 'proof_required: owner asks require a paired device session' });
    return reply(404, {});
  };
  const FileReader = class { readAsDataURL(b) { this.result = 'data:image/png,' + b; this.onload(); } };
  const node = () => ({ port: { postMessage() {} }, connect: (to) => to, disconnect() {}, gain: {} });
  class AudioContext { state = 'running'; audioWorklet = { addModule: async () => {} }; resume = async () => {}; suspend = async () => {}; createGain = node; createMediaStreamSource = node; }
  class WebSocket { static OPEN = 1; readyState = 1; sent = []; constructor() { sockets.push(this); } send(m) { this.sent.push(JSON.parse(m)); } close() {} }
  const getUserMedia = () => new Promise((resolve) => { asks.push(() => { // the user allows it
    const track = { live: true, stop() { this.live = false; }, addEventListener(_, f) { this.ended = f; }, getSettings: () => ({}) };
    resolve({ track, getTracks: () => [track], getAudioTracks: () => [track] });
    return track;
  }); });
  let handle;
  const win = Object.defineProperty(el(), 'sheepdogVoice', { get: () => handle, set: (v) => { handle = v; changed(); } });
  const at = new URL(origin + '/voice' + hash), move = (state, _, url) => { at.href = new URL(url, at).href; return [state, at.href]; };
  const pages = [[null, at.href]], past = { n: 0, get state() { return pages[this.n][0]; }, pushState(...a) { pages.splice(++this.n, pages.length, move(...a)); }, replaceState(...a) { pages[this.n] = move(...a); }, back() { this.go(-1); }, forward() { this.go(1); }, go(by) { this.n += by; at.href = pages[this.n][1]; win.on.popstate({}); } };
  const stand = { requestAnimationFrame: (f) => setImmediate(f), clearTimeout: (id) => { if (net.later?.[id - 1]) net.later[id - 1].cleared = true; else clearImmediate(id); }, document: doc, window: win, location: at, history: past, indexedDB: idb, sessionStorage: { getItem: (k) => kept[k], setItem: (k, v) => { kept[k] = v; }, removeItem: (k) => { delete kept[k]; } }, localStorage: { getItem: (k) => stored[k], setItem: (k, v) => { stored[k] = v; } }, fetch, EventSource: class { constructor(url) { this.url = url; this.on = {}; net.EventSource = this; } addEventListener(e, f) { this.on[e] = f; } close() {} }, FileReader, WebSocket, AudioWorkletNode: class { constructor() { Object.assign(this, node()); } },
    navigator: { userAgent: ua, standalone, locks, clipboard: { writeText: async (s) => { copied.push(s); } }, maxTouchPoints: touch, mediaDevices: { getUserMedia } }, setInterval: (f, ms) => { if (ms === 100) net.tick = f; return 0; }, setTimeout: (f, ms) => (ms > 1000 && !(net.silent && ms === 10_000) ? (net.later ||= []).push([ms, f]) : setImmediate(f)), // no test waits for a clock
    AbortSignal: { timeout(ms) { const c = new AbortController(); c.signal.ms = ms; waits.push(() => c.abort(new DOMException('late', 'TimeoutError'))); return c.signal; } } };
  win.AudioContext = AudioContext;
  win.name = named;
  win.matchMedia = () => ({ matches: wide });
  win.visualViewport = port;
  if (resized) stand.ResizeObserver = win.ResizeObserver = class { constructor(f) { resized.f = f; } observe() {} };
  doc.documentElement = { style: { setProperty: (k, v) => { net[k] = v; } } };
  const before = Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  t.after(async () => {
    for (const p of signs) await p;
    signs.clear();
    await turns();
    before.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k]));
  });
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  await import('./app.js?boot=' + ++boots);
  const until = (done) => new Promise((resolve) => { changed = () => { if (done()) resolve(); }; changed(); });
  await until(() => window.sheepdogVoice || !els['auth-gate'].classList.contains('hidden')); // the app, or the way to pair
  const tap = (timeStamp) => els.approvals.on.click({ timeStamp, target: { closest: () => ({ dataset: { pendingId: 'fask-0', optionIndex: '1' } }) } });
  const press = (k, more) => doc.on.keydown({ key: k, target: { tagName: 'BODY' }, preventDefault() {}, ...more });
  const click = (dataset) => els['app-main'].on.click({ target: { closest: (s) => (s === 'button' ? { dataset, closest: () => null } : null) } });
  const look = () => { win.sheepdogVoice.state.lookedAt = 0; net.tick(); }; // time to read the state again
  const settled = turns;
  return { els, icon, calls, sent, keys, answers, asked, waits, asks, sockets, net, doc, tap, until, press, click, look, settled, state: win.sheepdogVoice?.state };
}
const HERE = 'http://127.0.0.1:7777';
const said = (text, kind = 'shepherd', later = 0) => ({ id: (Date.now() + later) * 1000, ts: new Date(Date.now() + later).toISOString(), kind, text });
// A page in a call: the user allowed the microphone and the voice is on.
async function inCall(t, more) {
  const page = await boot(t, HERE, { questions: 0, ...more });
  page.els['btn-connect'].on.click({});
  await page.settled();
  page.track = page.asks.pop()();
  await page.settled();
  page.ws = page.sockets.at(-1);
  page.ws.onopen();
  page.says = (m) => page.ws.onmessage({ data: JSON.stringify(m) });
  page.says({ type: 'status', voice: 'connected' });
  return page;
}

test('the debug link shows only on this computer, and the page never asks for /debug', async (t) => {
  for (const [origin, hidden] of [['http://127.0.0.1:7777', false], ['https://192.168.1.20:7777', true]]) {
    const page = await boot(t, origin);
    assert.equal(page.els['debug-link'].hidden, hidden, origin);
    assert.ok(!page.calls.some((u) => u.startsWith('/debug')));
  }
});

// The answer ends in an outcome or an error; the timeout only ends a page that shows neither.
test('a tap on a factory answer signs in with the saved key; with none it says what to say, if that is clear', { timeout: 60000 }, async (t) => {
  const ended = (page) => page.until(() => /approval-(outcome|error)/.test(page.els.approvals.innerHTML));
  let page = await boot(t, 'http://127.0.0.1:7777');
  page.tap();
  await ended(page);
  assert.match(page.els.approvals.innerHTML, /You chose Allow release/);
  assert.equal(page.calls.filter((u) => u === '/api/pending/answer').length, 2);
  for (const questions of [1, 2]) {
    page = await boot(t, 'http://127.0.0.1:7777', { saved: false, questions });
    page.tap();
    await ended(page);
    assert.match(page.els.approvals.innerHTML, /not paired/);
    assert.equal(/say &quot;option 1&quot;/.test(page.els.approvals.innerHTML), questions === 1);
  }
});

const card = (page) => page.els.approvals.innerHTML;

test('a number key answers only the question on the screen, once', async (t) => {
  const page = await boot(t, HERE, { questions: 3 });
  page.click({ pick: 'fask-1' });
  page.press('1', { repeat: true });
  assert.deepEqual(page.answers, []);
  page.press('1');
  await page.until(() => /approval-outcome/.test(card(page)));
  assert.deepEqual([...new Set(page.answers)], ['fask-1']);
  page.asked.splice(1, 1);
  page.look();
  await page.settled();
  assert.match(card(page), /You chose/); // still there; the next has no options on the screen
  page.press('1');
  await page.settled();
  assert.deepEqual([...new Set(page.answers)], ['fask-1']);
});

// Catches: a 1 meant for the words looked for, pressed on an arrow or on Done, that answers the open question.
test('no key pressed in the find bar of a chat answers a question', async (t) => {
  const page = await boot(t, HERE, { questions: 1 }), bar = page.els['find-bar'];
  for (const [id, tagName] of [['find-text', 'INPUT'], ['find-older', 'BUTTON'], ['find-newer', 'BUTTON'], ['find-done', 'BUTTON']]) for (const key of ['1', '2', 'Enter', 'Escape']) for (const shiftKey of [false, true]) {
    let goesOn = true;
    const e = { key, shiftKey, target: id === 'find-text' ? page.els[id] : { tagName }, preventDefault() {}, stopPropagation() { goesOn = false; } };
    bar.on.keydown(e);
    if (goesOn) page.press(key, e);
  }
  await page.settled();
  assert.deepEqual(page.answers, []);
  page.press('1'); // elsewhere it still does
  await page.until(() => /approval-outcome/.test(card(page)));
  assert.equal(page.answers.length > 0, true);
});

test('a question answered elsewhere stays a moment without options: the next is not under the finger', async (t) => {
  const page = await boot(t, HERE, { questions: 2 });
  assert.match(card(page), /class="o approval-opt" data-pending-id="fask-0"/);
  page.asked.shift();
  page.look();
  await page.settled();
  assert.match(card(page), /already answered or has gone/);
  assert.match(card(page), /data-pending-id="fask-0" data-option-index="1" disabled/);
  assert.doesNotMatch(card(page), /data-pending-id="fask-1"/);
  page.press('1');
  await page.settled();
  assert.deepEqual(page.answers, []);
});

test('a tap or a key that comes right after the question changed is not an answer to it', async (t) => {
  const page = await boot(t, HERE, { questions: 2 });
  page.click({ pick: 'fask-1' });
  const now = performance.now();
  page.press('1', { timeStamp: now });
  page.tap(now);
  await page.settled();
  assert.deepEqual(page.answers, []);
  page.press('1', { timeStamp: now + 1000 });
  await page.settled();
  assert.equal(page.answers[0], 'fask-1');
});

test('another change under the same question starts to settle again: no tap and no key meant for the one before answers it', async (t) => {
  let clock = 1000;
  t.mock.method(performance, 'now', () => clock);
  const page = await boot(t, HERE);
  for (const edit of [{ state: 'reading' }, { state: 'shown', hash: 'a' }, { state: 'shown', hash: 'b' }, { state: 'unknown' }]) {
    clock += 10_000; // what stood before has long settled
    page.asked[0] = { ...page.asked[0], edit };
    page.look();
    await page.settled();
    page.press('1', { timeStamp: clock + 699 });
    page.tap(clock + 699);
    await page.settled();
    assert.deepEqual(page.answers, [], JSON.stringify(edit));
  }
  page.press('1', { timeStamp: clock + 700 });
  await page.settled();
  assert.equal(page.answers[0], 'fask-0');
});

// Agents a, b and c ask, in this order; the page of a is open.
async function asking(t, more = {}) {
  let clock = 1000;
  t.mock.method(performance, 'now', () => clock);
  const page = await boot(t, HERE, { questions: 0, hash: '#agent/p-a', ...more });
  page.net.agents = ['a', 'b', 'c'].map((n) => ({ pane_id: 'p-' + n, alias: n, state: 'blocked' }));
  page.asked.push(...['a', 'b', 'c'].map((n, i) => ({ id: 'q-' + n, pane_id: 'p-' + n, agent: n, kind: 'answer_prompt', question: 'Go on?', created_at: `2027-01-01T10:0${i}:00Z`, options: [{ index: 1, label: 'Yes' }] })));
  page.read = async () => { page.look(); await page.settled(); };
  page.pass = (ms) => { clock += ms; };
  page.at = () => clock;
  page.option = (id) => page.els.approvals.on.click({ timeStamp: clock, target: { closest: () => ({ dataset: { pendingId: id, optionIndex: '1' } }) } });
  page.next = () => page.els['app-main'].on.click({ timeStamp: clock, target: { closest: (x) => (x === 'button' ? { dataset: { next: 'p-b' }, closest: () => null } : null) } });
  page.given = () => [...new Set(page.answers)];
  page.answer = async (id) => { page.option(id); await page.until(() => /approval-outcome/.test(card(page))); await page.settled(); page.asked.splice(page.asked.findIndex((q) => q.id === id), 1); await page.read(); };
  await page.read();
  page.pass(5000);
  return page;
}

test('two quick taps where the last answer stood answer nothing, nor does a key after N', async (t) => {
  const page = await asking(t);
  await page.answer('q-a');
  assert.match(card(page), /You chose Yes.*Next: b.*2 waiting/s);
  assert.equal(location.hash, '#agent/p-a', 'nothing opens by itself');
  page.pass(699);
  page.next(); // the second tap, on the line
  page.press('n', { timeStamp: page.at() });
  page.press('1', { timeStamp: page.at() });
  await page.settled();
  assert.equal(location.hash, '#agent/p-a');
  page.pass(1);
  page.press('n', { timeStamp: page.at(), target: { tagName: 'INPUT' } });
  assert.equal(location.hash, '#agent/p-a', 'N is a letter in a field');
  page.press('n', { timeStamp: page.at() });
  await page.settled();
  assert.equal(location.hash, '#agent/p-b');
  assert.match(card(page), /data-pending-id="q-b"/);
  page.pass(699);
  page.option('q-b'); // the third, on the card that came there
  page.press('1', { timeStamp: page.at() });
  await page.settled();
  assert.deepEqual(page.given(), ['q-a']);
  page.pass(1);
  page.press('1', { timeStamp: page.at() });
  await page.until(() => /approval-outcome/.test(card(page)));
  assert.deepEqual(page.given(), ['q-a', 'q-b']);
});

// The page of a, whose question is about an edit, with the whole change open over it.
async function wholeChange(t) {
  const page = await asking(t);
  const file = { path: 'src/webhook.ts', status: 'modified', state: 'shown', added: 1, deleted: 0 };
  page.asked[0].edit = { state: 'shown', hash: 'h1', added: 1, deleted: 0, files: [file], head: '', whole: false };
  page.net.at = { '/api/pending/q-a/edit': { hash: 'h1', files: [{ ...file, diff: '@@ -1 +1,2 @@\n+const a = 1\n' }] } };
  await page.read();
  page.pass(5000);
  page.click({ edit: 'q-a' });
  await page.settled();
  assert.equal(page.els['edit-full'].hidden, false);
  assert.match(page.els['edit-full-body'].innerHTML, /const a = 1/);
  page.pass(5000);
  page.yes = () => page.els['edit-full'].on.click({ timeStamp: page.at(), target: { closest: () => ({ dataset: { pendingId: 'q-a', optionIndex: '1' } }) } });
  return page;
}

test('an answer under the whole change closes it, and the line with the next agent stands on the page', async (t) => {
  const page = await wholeChange(t);
  page.yes();
  await page.until(() => /approval-outcome/.test(card(page)));
  await page.settled();
  assert.equal(page.els['edit-full'].hidden, true);
  assert.match(card(page), /You chose Yes.*Next: b.*2 waiting/s);
  assert.equal(location.hash, '#agent/p-a');
  page.pass(699);
  page.next();
  assert.equal(location.hash, '#agent/p-a', 'the answer stood there a moment ago');
});

test('an answer under the whole change that was not taken names no next agent', async (t) => {
  for (const [reason, says] of [['edit_changed', /Nothing was sent/], ['edit_reading', /still being read/], [undefined, /already answered or has gone/]]) {
    const page = await wholeChange(t);
    page.net.answer = [409, { reason, error: 'The change is still being read.' }];
    if (reason === 'edit_changed') page.asked[0] = { ...page.asked[0], edit: { ...page.asked[0].edit, hash: 'h2' } };
    if (!reason) page.asked.shift();
    page.yes();
    await page.settled();
    await page.read();
    assert.deepEqual(page.given(), ['q-a']);
    assert.match(card(page), says, reason);
    assert.doesNotMatch(card(page), /Next:|You chose/, reason);
    assert.equal(page.els['edit-full'].hidden, reason !== 'edit_reading', reason);
  }
});

test('after "Nothing was sent" the whole new change can be opened and answered', async (t) => {
  const page = await wholeChange(t);
  page.net.answer = [409, { reason: 'edit_changed', error: 'The change is not the one you saw.' }];
  page.asked[0] = { ...page.asked[0], edit: { ...page.asked[0].edit, hash: 'h2' } };
  page.net.at['/api/pending/q-a/edit'] = { ...page.net.at['/api/pending/q-a/edit'], hash: 'h2' };
  page.yes();
  await page.settled();
  await page.read();
  assert.equal(page.els['edit-full'].hidden, true);
  page.pass(5000);
  page.click({ edit: 'q-a' });
  await page.settled();
  await page.read();
  assert.equal(page.els['edit-full'].hidden, false);
  delete page.net.answer;
  page.pass(5000);
  page.yes();
  await page.until(() => /approval-outcome/.test(card(page)));
  assert.equal(page.els['edit-full'].hidden, true);
});

test('when another agent becomes the next one under the finger, the line settles again', async (t) => {
  const page = await asking(t);
  await page.answer('q-a');
  page.pass(5000);
  page.asked.shift(); // b is answered at its computer
  page.net.agents[1].last_block = { answered: true };
  await page.read();
  assert.match(card(page), /b was answered on another device.*Next: c/s);
  page.pass(699);
  page.next();
  assert.equal(location.hash, '#agent/p-a');
  page.pass(1);
  page.next();
  assert.equal(location.hash, '#agent/p-c');
});

test('back from the next agent goes to where the first was opened, not through the agents before', async (t) => {
  const page = await asking(t, { hash: '' });
  page.click({ agent: 'p-a' });
  await page.settled();
  page.pass(5000);
  await page.answer('q-a');
  page.pass(5000);
  page.next();
  await page.settled();
  assert.equal(location.hash, '#agent/p-b');
  history.back();
  assert.equal(location.hash, '');
});

test('in the conversation no other card comes by itself after an answer; writing ends the line', async (t) => {
  const page = await asking(t, { hash: '#chat' });
  await page.answer('q-a');
  assert.match(card(page), /Next: b/);
  page.pass(60_000);
  await page.read();
  assert.match(card(page), /Next: b/);
  assert.doesNotMatch(card(page), /data-option-index/);
  page.els['text-input'].value = 'h';
  page.els['text-input'].on.input({});
  await page.settled();
  assert.doesNotMatch(card(page), /Next: b|Answered/);
  assert.match(card(page), /data-pending-id="q-b"/);
});

test('no line after an answer in the list', async (t) => {
  const list = await asking(t, { hash: '' });
  await list.answer('q-a');
  assert.match(card(list), /You chose Yes/);
  assert.doesNotMatch(card(list), /Next:/);
});

test('typed words go to the orchestrator unless the voice is on, and stay when they were not sent', async (t) => {
  const page = await inCall(t);
  const type = (text) => { page.els['text-input'].value = text; page.els['btn-text'].on.click(); };
  type('one');
  assert.deepEqual(page.ws.sent.filter((m) => m.type === 'text').map((m) => m.text), ['one']);
  page.says({ type: 'status', voice: 'closed', reason: 'setup_needed' });
  page.says({ type: 'error', message: 'audio: voice: not started' }); // for each piece of sound
  page.net.turn = [503, { error: 'the orchestrator is off' }];
  type('two');
  page.els['text-input'].value = 'three'; // already typing the next
  await page.until(() => /Not sent\. the orchestrator is off/.test(page.els.msgs.innerHTML));
  assert.deepEqual(page.sent, ['two']);
  assert.match(page.els.msgs.innerHTML, /two/);
  assert.equal(page.els['text-input'].value, 'three');
  assert.match(page.els.error.textContent, /There is no voice key yet/);
  assert.equal(page.els.error.classList.contains('hidden'), false);
  page.net.turn = [409, {}]; // a spoken turn took them
  page.click({ retry: page.els.msgs.innerHTML.match(/data-retry="(\d+)"/)[1] });
  await page.until(() => page.state.asking === 0);
  assert.deepEqual(page.sent, ['two', 'two']);
  assert.doesNotMatch(page.els.msgs.innerHTML, /Not sent/);
});

test('words sent to a computer that fell silent can be sent again, and are not taken twice', async (t) => {
  const page = await boot(t, HERE, { questions: 0, turn: [409, {}] });
  page.net.hangs = true;
  page.els['text-input'].value = 'start it';
  page.els['btn-text'].on.click();
  await page.settled();
  page.waits.forEach((over) => over());
  await page.until(() => /Not sent\. Sheepdog does not answer/.test(page.els.msgs.innerHTML));
  page.net.hangs = false;
  page.click({ retry: page.els.msgs.innerHTML.match(/data-retry="(\d+)"/)[1] });
  await page.until(() => page.state.asking === 0);
  assert.deepEqual([page.keys.length, new Set(page.keys).size], [2, 1]);
});

test('what the daemon tells the phone is a notification here, until its question is closed', async (t) => {
  const page = await boot(t, HERE, { questions: 1, stored: { 'sheepdog.notify': '1' } });
  const shown = [];
  globalThis.Notification = window.Notification = class { static permission = 'granted'; constructor(title) { this.title = title; shown.push(this); } close() { this.closed = true; } };
  t.after(() => delete globalThis.Notification);
  window.isSecureContext = true;
  page.doc.hidden = true;
  assert.match(page.net.EventSource.url, /[=,]push\b/);
  page.net.EventSource.on.log({ data: JSON.stringify({ type: 'push.notice', pane_id: 'factory:shop', payload: { id: 'fask-0', title: 'shop', text: 'Release?', pending_id: 'fask-0' } }) });
  await page.settled();
  assert.deepEqual(shown.map((n) => [n.title, n.closed]), [['shop', undefined]]);
  shown[0].onclick();
  assert.equal(location.hash, '#factory/shop');
  shown[0].closed = false;
  page.asked.length = 0;
  page.net.EventSource.on.log({ data: JSON.stringify({ type: 'pending.confirmed' }) });
  await page.settled();
  assert.equal(shown[0].closed, true);
});

test('a plan that arrives is read at once', async (t) => {
  const page = await boot(t, HERE);
  await page.settled();
  const reads = () => page.calls.filter((u) => u === '/api/plans').length;
  const before = reads();
  page.net.EventSource.on.log({ data: JSON.stringify({ type: 'web.plan', payload: { action: 'propose' } }) });
  await page.settled();
  assert.equal(reads(), before + 1);
});

test('after the first answer only the voice line asks; the invitation waits until it is answered', async (t) => {
  const page = await boot(t, HERE, { questions: 0, stored: { 'sheepdog.addVoice': 'show' } });
  page.net.app = { mcp_invite: true, agents: [{ name: 'a', state: 'idle', last_result: {} }] };
  page.net.voice = { mode: 'off', no_voice: true };
  page.net.plans = [];
  page.look();
  page.net.EventSource.on.open();
  await page.settled();
  const offers = () => [/Add a voice/, /Add Sheepdog to/].map((x) => x.test(page.els.rest.innerHTML));
  assert.deepEqual(offers(), [true, false]);
  page.els.rest.on.click({ target: { closest: (s) => (s === '[data-addvoice]' ? {} : null) } });
  await page.settled();
  assert.deepEqual(offers(), [false, true]);
});

test('waiting plans and the invitation are on the first screen; an open plan ends with the pairing and holds back a reload', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  const again = async () => { page.look(); page.net.EventSource.on.open(); await page.settled(); };
  const rest = () => page.els.rest.innerHTML;
  page.net.app = { version: 'v1', mcp_invite: true, agents: [{ name: 'a', state: 'idle', last_result: {} }] };
  page.net.plans = [];
  await again();
  assert.match(rest(), /Add Sheepdog to Claude Code/);
  const picture = new Set();
  page.els.rest.querySelector = () => ({ classList: picture });
  page.els.rest.on.animationstart({ target: { closest: () => true } });
  page.net.plans = [{ id: 'p1', title: 'Dark theme', source: 'claude.ai', folder_name: 'webapp', state: 'waiting' }];
  await again();
  assert.match(rest(), /data-plan="p1".*Dark theme/);
  assert.doesNotMatch(rest(), /Add Sheepdog/);
  assert.ok(picture.has('pm-still'), 'a redraw plays the picture again');

  let reloads = 0;
  location.reload = () => { reloads++; };
  const dialog = page.els['plan-dialog'];
  const closed = new Promise((done) => { dialog.close = () => { dialog.open = false; dialog.on.close(); done(); }; });
  dialog.open = true;
  page.net.app = { ...page.net.app, version: 'v2' };
  await again();
  page.net.tick();
  assert.equal(reloads, 0, 'the page reloads under the plan being read');
  page.net.refuses = true;
  page.look();
  const limit = new AbortController();
  t.after(() => limit.abort());
  await Promise.race([closed, wait(5000, null, { signal: limit.signal })]); // the limit only ends a page that never closes it
  assert.equal(dialog.open, false, 'the plan stays in sight after this browser was removed');
});

test('a microphone that comes after its call ended is closed at once', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.els['btn-connect'].on.click({});
  await page.settled();
  page.els['btn-end'].on.click({});
  page.els['btn-connect'].on.click({});
  await page.settled();
  const [first, second] = page.asks.map((allow) => allow());
  await page.settled();
  assert.deepEqual([first.live, second.live, page.sockets.length], [false, true, 1]);
  page.els['btn-end'].on.click({});
  assert.equal(second.live, false);
});

test('a second tap on Go on does not reach the button that came there', async (t) => {
  const page = await inCall(t);
  let stopped = 0;
  const tap = (after) => page.els.call.on.click({ timeStamp: page.state.calledAt + after, stopPropagation: () => { stopped++; } });
  tap(300);
  assert.equal(stopped, 1);
  tap(5000);
  assert.equal(stopped, 1);
});

test('a phone that is locked pauses the call; another device that takes it is named', async (t) => {
  const page = await inCall(t, { ua: 'Mozilla/5.0 (Linux; Android 16) Mobile' });
  page.doc.hidden = true;
  page.doc.on.visibilitychange({});
  assert.deepEqual([page.els['call-title'].textContent, page.els['call-act'].textContent, page.track.live], ['Call paused', 'Go on', false]);
  const other = await inCall(t);
  other.ws.onclose({ code: 1000, reason: 'replaced' });
  await other.settled();
  assert.deepEqual([other.els['call-title'].textContent, other.els['call-act'].textContent, other.track.live], ['Talking on the Sheepdog app', 'Talk here', false]);
});

test('a computer that says nothing is called unreachable, and is read again when it is back', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  assert.equal(page.els.offline.hidden, true);
  page.net.hangs = true;
  page.look(); // nobody pressed anything
  await page.settled();
  page.waits.forEach((over) => over());
  await page.settled();
  assert.equal(page.els.offline.hidden, false);
  assert.equal(page.els.link.textContent, 'Offline');
  page.net.hangs = false;
  page.asked.push({ id: 'late', kind: 'answer_prompt', question: 'Late?', options: [{ index: 1, label: 'Yes' }] });
  page.look();
  await page.settled();
  assert.equal(page.els.offline.hidden, true);
  assert.match(card(page), /data-pending-id="late"/);
});

test('a browser that was removed shows nothing of the agents', { timeout: 60000 }, async (t) => {
  const page = await boot(t, HERE);
  let closed = 0;
  page.els['card-dialog'].close = () => { closed++; };
  assert.equal(page.doc.title, '(1) Sheepdog');
  page.net.refuses = true;
  page.look();
  await page.until(() => !page.els['auth-gate'].classList.contains('hidden'));
  assert.deepEqual([page.doc.title, closed, page.els['app-main'].classList.contains('hidden')], ['Sheepdog', 1, true]);
});

test('a screen reader hears a new question once, and a reply only when the voice does not say it', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  const said = [];
  page.els.news = Object.defineProperty(el(), 'textContent', { get: () => said.at(-1) || '', set: (v) => { said.push(v); } });
  page.asked.push({ id: 'q', agent: 'auth', kind: 'answer_prompt', question: 'Run it?', options: [{ index: 1, label: 'Yes' }] });
  page.look();
  await page.settled();
  page.look();
  await page.settled();
  assert.deepEqual(said, ['auth asks: Run it?']);
});

// A call with Hold to talk on. mic() tells the daemon's view: is it open?
async function holding(t) {
  const page = await inCall(t);
  const { 'btn-hold': hold, 'btn-stop': circle } = page.els;
  const captured = [];
  circle.setPointerCapture = (id) => captured.push(id);
  hold.on.click({});
  const key = (more) => ({ key: ' ', target: { tagName: 'BUTTON' }, preventDefault() {}, ...more });
  const mic = () => page.ws.sent.filter((m) => m.type === 'mute').at(-1)?.on === false;
  return { ...page, circle, hold, captured, key, mic, muted: () => page.ws.sent.filter((m) => m.type === 'mute').map((m) => m.on) };
}

test('hold to talk: the microphone is open only while the circle is held, however short', async (t) => {
  const { circle, doc, captured, key, mic, muted, ws } = await holding(t);
  assert.equal(mic(), false);
  for (const end of ['pointerup', 'pointercancel']) {
    circle.on.pointerdown({ pointerId: 4, timeStamp: 1000 });
    assert.equal(mic(), true);
    doc.on[end]({ timeStamp: 1100 });
    assert.equal(mic(), false, end);
  }
  assert.deepEqual(captured, [4, 4]); // a release outside the window comes too
  circle.on.click({ timeStamp: 1101 }); // the browser's click after the release
  assert.equal(mic(), false);
  circle.on.keydown(key());
  circle.on.keydown(key({ repeat: true }));
  doc.on.keyup(key({ key: 'a' }));
  assert.equal(mic(), true);
  doc.on.keyup(key());
  assert.deepEqual(muted(), [true, false, true, false, true, false, true]);
  assert.ok(!ws.sent.some((m) => m.type === 'cancel'));
});

test('hold to talk: whatever takes the circle away closes the microphone', async (t) => {
  const { circle, doc, key, says, state, ws, sockets, settled } = await holding(t);
  const away = {
    'the page is hidden': () => { doc.hidden = true; doc.on.visibilitychange(); doc.hidden = false; },
    'another window comes to front': () => window.on.blur(),
    'Tab leaves the circle': () => circle.on.blur({}),
    'a card opens': () => says({ type: 'card', card: { card_id: 'c1', title: 'Tests', kind: 'text', body: 'x' } }),
    'the connection drops': () => ws.onclose({ code: 1006, reason: '' }),
  };
  for (const [why, happens] of Object.entries(away)) {
    circle.on.keydown(key());
    assert.equal(state.muted, false, why);
    happens();
    assert.equal(state.muted, true, why);
  }
  await settled();
  assert.notEqual(sockets.at(-1), ws);
  sockets.at(-1).onopen(); // the call goes on, the microphone does not
  assert.deepEqual(sockets.at(-1).sent.filter((m) => m.type === 'mute').map((m) => m.on), [true]);
});

test('hold to talk: a press nobody can hold (screen reader, voice control) opens and closes', async (t) => {
  const { circle, doc, mic, els } = await holding(t);
  circle.on.pointerdown({ pointerType: 'mouse', pressure: 0, timeStamp: 4999 }); // TalkBack and VoiceOver send these too
  doc.on.pointerup({ timeStamp: 4999 });
  assert.equal(mic(), false);
  circle.on.click({ timeStamp: 5000 });
  assert.equal(mic(), true);
  assert.equal(els['call-cap'].textContent, 'Tap the circle to send to Sheepdog');
  circle.on.click({ timeStamp: 6000 });
  assert.equal(mic(), false);
});

test('a call starts with the microphone closed when it has to be held, and open once that is off', async (t) => {
  const page = await boot(t, HERE, { questions: 0, stored: { 'sheepdog.hold': '1' } }); // since the last visit
  const call = async () => {
    page.els['btn-connect'].on.click({});
    await page.settled();
    page.asks.pop()();
    await page.settled();
    page.sockets.at(-1).onopen();
    return page.sockets.at(-1).sent.filter((m) => m.type === 'mute').map((m) => m.on);
  };
  assert.deepEqual(await call(), [true]);
  page.els['btn-end'].on.click({});
  page.els['btn-hold'].on.click({});
  assert.deepEqual([await call(), page.state.muted], [[], false]);
});

test('Mark this moment saves what was picked, or the note by Enter; Cancel saves nothing', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  const { 'mark-dialog': dialog, 'mark-note': note, 'btn-mark': mark } = page.els;
  dialog.showModal = () => {};
  dialog.close = (value) => { if (value !== undefined) dialog.returnValue = value; dialog.on.close(); };
  const enter = { key: 'Enter', preventDefault() {} };
  mark.on.click({});
  dialog.close();
  mark.on.click({});
  note.on.keydown(enter); // no note yet: nothing to save
  await page.settled();
  assert.equal(page.net.marks, undefined);
  note.value = 'the wrong agent';
  note.on.keydown(enter);
  await page.settled();
  mark.on.click({});
  dialog.close('too_long');
  await page.settled();
  assert.deepEqual(page.net.marks.map((m) => [m.tag, m.note, m.client_ts > '2020']), [['other', 'the wrong agent', true], ['too_long', '', true]]);
});

const HOUR = 3600_000;
test('Show earlier: none twice, the line being read stays, and a failure is said', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  const { chat, msgs } = page.els;
  const [a, b, c] = [-3, -2, -1].map((n) => said('line ' + n, 'dog', n * HOUR));
  Object.assign(page.net, { items: [b, c], before: b.id });
  page.net.EventSource.on.open();
  await page.settled();
  Object.defineProperty(chat, 'scrollHeight', { get: () => msgs.innerHTML.length });
  chat.scrollTop = 0;
  const below = chat.scrollHeight;
  page.click({ older: '' });
  await page.settled();
  assert.match(page.els.error.textContent, /earlier messages did not come/);
  page.net.older = { items: [a, b], next_before: 0 };
  page.click({ older: '' });
  await page.settled();
  assert.deepEqual(page.state.items.map((it) => it.text), ['line -3', 'line -2', 'line -1']);
  assert.doesNotMatch(msgs.innerHTML, /data-older/);
  assert.equal(chat.scrollHeight - chat.scrollTop, below);
});

test('a suggestion is sent with one tap, and stays when the daemon no longer has its event', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.net.items = [said('What now?', 'shepherd', -HOUR)];
  page.net.events = [{ id: Date.now() * 1000, ts: new Date().toISOString(), type: 'voice.tool_result', payload: { name: 'to_supervisor', spoken: 'Two wait.', options: ['Start it'] } }];
  const again = async () => { page.net.EventSource.on.open(); await page.settled(); };
  await again();
  page.net.events = [];
  await again();
  assert.match(page.els.msgs.innerHTML, /data-say="Start it"/);
  page.click({ say: 'Start it' });
  await page.settled();
  assert.deepEqual(page.sent, ['Start it']);
});

test('a question that one read missed can be answered again', async (t) => {
  const page = await boot(t, HERE);
  const [q] = page.asked.splice(0, 1);
  page.look();
  await page.settled();
  assert.match(card(page), /already answered or has gone/);
  page.asked.push(q);
  page.look();
  await page.settled();
  assert.doesNotMatch(card(page), /already answered/);
  page.press('1');
  await page.settled();
  assert.equal(page.answers[0], 'fask-0');
});

test('words that arrived although their reply was lost are not called unsent, and an update can reload the page', async (t) => {
  const page = await boot(t, HERE, { questions: 0, turn: [500, { error: 'The model gave up.' }] });
  page.els['text-input'].value = 'start it';
  page.els['btn-text'].on.click();
  await page.until(() => page.state.asking === 0);
  page.net.items = [said('start it')];
  page.net.EventSource.on.open(); // reads the history again
  await page.settled();
  assert.deepEqual(page.state.transcript.map((l) => l.failed), ['']);
  assert.match(page.els.error.textContent, /has your words, but no answer came yet\. The model gave up/);
});

test('words typed into a call that was dead are called unsent, unless the history has them', async (t) => {
  const page = await inCall(t);
  const type = (text) => { page.els['text-input'].value = text; page.els['btn-text'].on.click(); };
  type('arrived');
  type('lost');
  page.net.items = [said('arrived'), said('Fine.', 'dog', 1)];
  page.ws.onclose({ code: 1006, reason: '' });
  await page.settled();
  assert.deepEqual(page.state.transcript.map((l) => [l.text, l.failed]), [['arrived', ''], ['lost', 'The call ended before they arrived.']]);
  assert.match(page.els.msgs.innerHTML, /lost<\/p><div class="unsent">.*Try again/);
  assert.deepEqual(page.sent, []);
});

test('a call whose microphone the system took says so', async (t) => {
  const page = await inCall(t);
  page.track.ended();
  assert.deepEqual([page.els['call-title'].textContent, /microphone stopped/.test(page.els['call-cap'].textContent)], ['Call paused', true]);
});

// A page with the project "notes" open. press opens its dialog, send sends it.
async function inProject(t, more) {
  const page = await boot(t, HERE, { questions: 0, ...more });
  page.net.projects = [{ id: 'notes', name: 'notes', state: 'running', folder: '/r/notes', goal: 'Search' }, { id: 'shop', name: 'shop', state: 'running', folder: '/r/shop', goal: 'Pay' }];
  page.look();
  await page.settled();
  page.click({ project: 'notes' });
  await page.settled();
  const at = (timeStamp) => ({ timeStamp, submitter: page.els['factory-yes'], preventDefault() {} });
  const send = async (words, after = 5000) => {
    if (words !== undefined) { page.els['factory-words'].value = words; page.els['factory-words'].on.input(); }
    page.els['factory-ask'].on.submit(at(1000 + after));
    await page.settled();
  };
  const press = (what) => page.els['app-main'].on.click({ timeStamp: 1000, target: { closest: (s) => (s === 'button' ? { dataset: { factory: what }, closest: () => null } : null) } });
  return { ...page, act: press, submit: send, body: () => page.els['factory-body'].innerHTML, out: () => page.els['factory-out'].innerHTML };
}

test('a project shows its own question, and a key answers no other', async (t) => {
  const page = await inProject(t);
  const ask = (id, project) => page.asked.push({ id, kind: 'answer_prompt', question: id + '?', factory: { project }, options: [{ index: 1, label: 'Yes' }] });
  ask('of-shop', 'shop');
  page.look();
  await page.settled();
  assert.doesNotMatch(card(page), /of-shop/);
  page.press('1', { timeStamp: performance.now() + 5000 });
  await page.settled();
  assert.deepEqual(page.answers, []);
  ask('of-notes', 'notes');
  page.look();
  await page.settled();
  assert.match(card(page), /of-notes/);
  page.press('1', { timeStamp: performance.now() + 5000 });
  await page.until(() => /approval-outcome/.test(card(page)));
  assert.deepEqual([...new Set(page.answers)], ['of-notes']);
});

test('a second tap on Stop does not confirm it', async (t) => {
  const page = await inProject(t);
  page.net.paired = true;
  page.act('stop');
  await page.submit(undefined, 200);
  assert.equal(page.net.posts, undefined);
  await page.submit();
  assert.deepEqual(page.net.posts.map(([path, body]) => [path, body]), [['stop', { project: 'notes' }]]);
  assert.match(page.body(), /Stopped\./);
});

test('words that were refused stay, and the same words after no answer are not sent as new ones', async (t) => {
  const page = await inProject(t);
  page.net.paired = true;
  page.net.factory = [400, { error: 'the disk is full' }];
  page.act('goal');
  await page.submit('Add tags');
  assert.match(page.out(), /the disk is full/);
  assert.deepEqual([page.els['factory-words'].value, page.els['factory-ask'].open], ['Add tags', true]);
  page.net.hangs = true;
  await page.submit();
  page.waits.forEach((over) => over());
  await page.settled();
  assert.match(page.out(), /did not answer/);
  page.net.hangs = false;
  page.net.factory = null;
  page.look();
  await page.settled();
  await page.submit();
  assert.equal(page.els['factory-ask'].open, false);
  const [refused, sent] = page.net.posts;
  assert.deepEqual(sent.slice(0, 2), ['start', { folder: '/r/notes', goal: 'Add tags' }]);
  assert.notEqual(refused[2], sent[2]);
  assert.equal(page.net.lostKey, sent[2]);
});

test('on the computer itself the saved key signs in; with none the page asks for a code and keeps the words', async (t) => {
  const page = await inProject(t);
  page.act('say');
  page.submit('start');
  await page.until(() => /Sent to the coordinator/.test(page.body())); // signing takes as long as it takes
  assert.deepEqual(page.net.posts.map(([path]) => path), ['notes/say', 'notes/say']);
  const other = await inProject(t, { saved: false });
  other.act('say');
  other.submit('start');
  await other.until(() => /paired browser/.test(other.out()));
  assert.deepEqual([other.els['factory-code-row'].hidden, other.els['factory-words'].value, other.els['factory-ask'].open], [false, 'start', true]);
});

test('failed start checks show with their fix, and nothing else of them', async (t) => {
  const page = await inProject(t);
  page.net.paired = true;
  page.net.factory = [400, { error: 'x', results: [{ name: 'gh', status: 'fail', detail: 'signed out', fix: 'gh auth login' }, { name: 'git', status: 'ok' }] }];
  page.act('start');
  page.els['factory-folder'].value = '/r/new';
  await page.submit('Build it');
  assert.match(page.out(), /start check failed.*gh<\/b> signed out.*gh auth login/);
  assert.doesNotMatch(page.out(), /git<\/b>/);
});

test('a request whose dialog was closed says on the page how it ended, and its words are there again', async (t) => {
  const page = await inProject(t);
  page.net.hangs = true;
  page.act('goal');
  await page.submit('Add tags');
  page.els['factory-ask'].close();
  page.click({ go: 'now' });
  page.waits.forEach((over) => over());
  await page.settled();
  page.click({ project: 'notes' });
  assert.match(page.body(), /did not answer/);
  page.act('say');
  assert.equal(page.els['factory-words'].value, '');
  page.act('goal');
  assert.equal(page.els['factory-words'].value, 'Add tags');
});

test('the late close event of one dialog does not disarm the next', async (t) => {
  const page = await inProject(t);
  page.net.paired = true;
  page.act('goal');
  page.els['factory-ask'].open = false; // Cancel; a browser fires close in a later task
  page.act('stop');
  page.els['factory-ask'].on.close({});
  await page.submit();
  assert.deepEqual(page.net.posts.map(([path]) => path), ['stop']);
});

test('nothing is drawn anew under a finger: its tap would be lost', async (t) => {
  const page = await inProject(t);
  page.els['app-main'].on.pointerdown({ target: { closest: () => ({}) } });
  page.net.projects = [{ ...page.net.projects[0], goal: 'Tags' }];
  page.look();
  await page.settled();
  assert.match(page.body(), /Search/);
  window.on.pointerup({});
  await page.settled();
  assert.match(page.body(), /Tags/);
});

test('Settings opens as a screen of the app, and back leads to the list', async (t) => {
  const page = await boot(t, HERE);
  page.click({ go: 'settings' });
  await page.settled();
  page.press('1', { timeStamp: performance.now() + 5000 });
  await page.settled();
  assert.deepEqual([card(page), page.answers], ['', []]); // a phone has no room for the question
  assert.deepEqual([page.els['app-main'].dataset.v, location.hash], ['settings', '#settings']);
  assert.ok(page.calls.includes('/api/devices/self'));
  page.click({ act: 'read' }); // an agent's menu has such buttons too: this one is not its
  page.click({ go: 'now' });
  assert.equal(page.els['app-main'].dataset.v, 'now');
});

test('a reload keeps Settings open', async (t) => {
  const page = await boot(t, HERE, { questions: 0, hash: '#settings' });
  await page.settled();
  assert.match(page.els['settings-body'].innerHTML, /Orchestrator/);
});

test('a press in Settings is not lost to what is drawn meanwhile', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.click({ go: 'settings' });
  await page.settled();
  const body = page.els['settings-body'];
  page.els['app-main'].on.pointerdown({ target: { closest: (s) => (s.includes('#settings-body') ? {} : null) } });
  page.state.appState = { ...page.state.appState, version: 'v9.9' };
  body.on.focusout({}); // the press took the keyboard out of a list
  await page.settled();
  assert.doesNotMatch(body.innerHTML, /v9\.9/);
  window.on.pointerup({});
  await page.settled();
  assert.match(body.innerHTML, /v9\.9/);
});

test('a press whose end never comes does not hold the page: a menu took it, or a few seconds went by', async (t) => {
  for (const end of [() => window.on.contextmenu({}), (page) => page.net.later.findLast(([ms]) => ms === 3000)[1]()]) {
    const page = await inProject(t);
    page.els['app-main'].on.pointerdown({ target: { closest: () => ({}) } });
    page.net.projects = [{ ...page.net.projects[0], goal: 'Tags' }];
    page.look();
    await page.settled();
    assert.match(page.body(), /Search/);
    end(page);
    await page.settled();
    assert.match(page.body(), /Tags/);
  }
});

test('beside an open project, a tap on another question leaves the project and shows it', async (t) => {
  const page = await inProject(t, { wide: true });
  const ask = (id, project) => page.asked.push({ id, kind: 'answer_prompt', question: id + '?', factory: { project }, options: [{ index: 1, label: 'Yes' }] });
  ['notes', 'shop', 'notes'].forEach((p, i) => ask('q' + i, p));
  page.look();
  await page.settled();
  assert.match(card(page), /q0\?/);
  page.click({ pick: 'q2' }); // its own second question: the project stays
  assert.match(card(page), /q2\?/);
  assert.equal(location.hash, '#factory/notes');
  page.click({ pick: 'q1' });
  assert.match(card(page), /q1\?/);
  assert.equal(location.hash, '');
  page.press('1', { timeStamp: performance.now() + 5000 });
  await page.until(() => /approval-outcome/.test(card(page)));
  assert.deepEqual([...new Set(page.answers)], ['q1']);
});

test('Back from a project goes to the screen it was opened from', async (t) => {
  const page = await inProject(t);
  const back = () => page.els['app-main'].on.click({ target: { closest: (s) => (s === 'button' ? { id: 'factory-back', dataset: { go: 'now' }, closest: () => null } : null) } });
  const seen = [];
  back(); seen.push(location.hash);
  page.click({ go: 'factory' });
  page.click({ project: 'shop' });
  back(); seen.push(location.hash);
  back(); seen.push(location.hash);
  page.click({ go: 'factory' });
  page.click({ project: 'shop' });
  page.click({ go: 'now' }); seen.push(location.hash, history.state); // past the list, not onto it
  assert.deepEqual(seen, ['', '#factory', '', '', null]);
});

test('a request that failed after its page was left is shown where the person is', async (t) => {
  const page = await inProject(t);
  page.net.paired = page.net.hangs = true;
  page.act('goal');
  await page.submit('Add tags');
  page.els['factory-ask'].close();
  page.click({ go: 'now' });
  page.waits.forEach((over) => over());
  await page.settled();
  assert.match(page.els.error.textContent, /^notes: .*did not answer/);
  assert.equal(page.els.error.classList.contains('hidden'), false);
});

test('one press sends once, and its answer closes no later dialog', async (t) => {
  const page = await inProject(t);
  page.net.paired = true;
  let answer;
  page.net.factory = null;
  page.act('goal');
  page.els['factory-words'].value = 'Add tags';
  page.net.graph = () => new Promise((resolve) => { answer = resolve; });
  page.submit();
  page.submit();
  page.els['factory-ask'].open = false;
  page.act('stop');
  await page.settled();
  assert.deepEqual(page.net.posts.map(([path]) => path), ['start']);
  assert.equal(page.els['factory-ask'].open, true);
  answer?.([]);
});

test('the tasks of one project never show under another', async (t) => {
  const page = await inProject(t);
  const reads = {};
  page.net.graph = (url) => new Promise((resolve) => { reads[url.split('/')[4]] = resolve; });
  page.look();
  await page.settled();
  page.click({ project: 'shop' });
  reads.notes([{ ref: 'A', title: 'Of notes', stage: 'working' }]);
  await page.settled();
  assert.doesNotMatch(page.body(), /Of notes/);
  reads.shop([{ ref: 'B', title: 'Of shop', stage: 'working' }]);
  await page.settled();
  assert.match(page.body(), /Of shop/);
});

test('a folder that already is a project is named before its goal is replaced, and a done start leaves the fields empty', async (t) => {
  const page = await inProject(t);
  page.net.paired = true;
  page.act('start');
  page.els['factory-folder'].value = '/';
  page.els['factory-path'].value = '/r/shop/';
  await page.submit('Sell');
  assert.match(page.out(), /already is the project shop/);
  await page.submit(undefined, 5200); // the second tap of a double tap
  assert.equal(page.net.posts, undefined);
  await page.submit(undefined, 9000);
  assert.deepEqual(page.net.posts.map(([, body]) => body), [{ folder: '/r/shop/', goal: 'Sell' }]);
  assert.deepEqual([page.els['factory-path'].value, page.els['factory-folder'].value], ['', '']);
});

test('a folder that does not exist is said in one line', async (t) => {
  const page = await inProject(t);
  page.net.paired = true;
  page.net.factory = [400, { error: 'x', results: [{ name: 'start folder', status: 'fail', detail: 'This folder does not exist' }] }];
  page.act('start');
  page.els['factory-folder'].value = '/r/gone';
  await page.submit('Build it');
  assert.equal(page.out(), '<p class="bad">This folder does not exist</p>');
  page.net.factory = [400, { error: 'x', results: [{ name: 'disk', status: 'fail', detail: 'It is full' }] }]; // any other check keeps its name, with or without a fix
  await page.submit();
  assert.match(page.out(), /Not started.*disk<\/b> It is full.*href="\/factory/);
});

test('words on their way with no computer in reach say so after seconds, and Try again cannot send them twice', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  const looks = (ms) => page.net.later.filter(([after]) => after === ms).at(-1)[1]();
  const row = () => page.els.msgs.innerHTML;
  page.net.hangs = true;
  page.els['text-input'].value = 'are you there';
  page.els['btn-text'].on.click();
  await page.settled();
  assert.doesNotMatch(row(), /Not sent/); // an answer takes a while
  looks(3000);
  page.waits.at(-1)();
  await page.settled();
  assert.match(row(), /Not sent yet\./);
  assert.deepEqual([page.els['send-off'].hidden, page.els['btn-text'].disabled], [false, true]);
  assert.match(page.els.news.textContent, /^Not sent yet\./); // for the screen reader
  const first = page.waits.at(-2);
  page.net.hangs = false;
  page.net.items = [said('are you there', 'shepherd', 1000), said('Yes.', 'dog', 2000)];
  page.click({ retry: row().match(/data-retry="(\d+)"/)[1] });
  await page.settled();
  assert.equal(page.keys.length, 2);
  assert.equal(page.keys[0], page.keys[1]);
  assert.equal(page.state.asking, 0);
  first(); // the first gives up long after
  await page.settled();
  assert.doesNotMatch(row(), /Not sent/);
  assert.equal(row().match(/are you there/g).length, 1);
  assert.deepEqual([page.state.asking, page.els['send-off'].hidden, page.els['btn-text'].disabled], [0, true, false]);
});

test('words that are late stay "Not sent yet" when the computer is back, until they are answered', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  const row = () => page.els.msgs.innerHTML;
  page.net.hangs = true;
  page.els['text-input'].value = 'are you there';
  page.els['btn-text'].on.click();
  await page.settled();
  page.net.later.filter(([ms]) => ms === 3000).at(-1)[1]();
  page.waits.at(-1)();
  await page.settled();
  page.net.hangs = false; // Wi-Fi is back, the first request hangs on
  page.look();
  await page.settled();
  assert.equal(page.state.offline, false);
  assert.match(row(), /Not sent yet\..*data-retry/);
  assert.doesNotMatch(row(), /Thinking/);
  page.net.turn = [400, { error: 'Too long.' }];
  page.click({ retry: row().match(/data-retry="(\d+)"/)[1] });
  await page.settled();
  assert.match(row(), /Not sent\. Too long\./);
  assert.doesNotMatch(row(), /Not sent yet/);
});

test('a refusal of the first try does not end the second', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  let refuse;
  page.net.turn = new Promise((resolve) => { refuse = resolve; });
  page.els['text-input'].value = 'are you there';
  page.els['btn-text'].on.click();
  await page.settled();
  page.net.hangs = true;
  page.net.later.filter(([ms]) => ms === 3000).at(-1)[1]();
  page.waits.at(-1)();
  await page.settled();
  page.click({ retry: page.els.msgs.innerHTML.match(/data-retry="(\d+)"/)[1] });
  await page.settled();
  refuse([503, { error: 'Restarting.' }]);
  await page.settled();
  assert.match(page.els.msgs.innerHTML, /Not sent yet\./);
  assert.equal(page.keys[0], page.keys[1]);
});

test('no look for the computer once the words are answered', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.els['text-input'].value = 'are you there';
  page.els['btn-text'].on.click();
  await page.settled();
  assert.equal(page.net.later.filter(([ms]) => ms === 3000).at(-1).cleared, true);
});

test('Now links to Setup only on the computer itself', async (t) => {
  for (const [origin, there] of [[HERE, true], ['https://192.168.1.20:7777', false]]) await t.test(origin, async (t) => {
    const page = await boot(t, origin, { questions: 0 });
    page.net.app = { herdr: 'socket', herdr_backends: ['hc'], herdr_backend: 'hc' };
    page.net.voice = { setup_needed: true };
    page.look();
    await page.settled();
    assert.match(page.els.rest.innerHTML, /The voice has no key/);
    assert.equal(/href="\/setup"/.test(page.els.rest.innerHTML), there);
  });
});

test('while words are sent again, the end of the first try says nothing', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  const look = () => page.net.later.filter(([ms]) => ms === 3000).at(-1)[1]();
  page.net.hangs = true;
  page.els['text-input'].value = 'are you there';
  page.els['btn-text'].on.click();
  await page.settled();
  const first = page.waits.at(-1);
  look();
  page.waits.at(-1)();
  await page.settled();
  page.click({ retry: page.els.msgs.innerHTML.match(/data-retry="(\d+)"/)[1] });
  first();
  await page.settled();
  assert.match(page.els.msgs.innerHTML, /Not sent yet\./); // the second is still on its way
});

test('a look for the computer that ends after the answer says nothing', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.els['text-input'].value = 'are you there';
  page.els['btn-text'].on.click();
  await page.settled();
  page.net.hangs = true;
  page.net.later.filter(([ms]) => ms === 3000).at(-1)[1]();
  page.waits.at(-1)();
  await page.settled();
  assert.deepEqual([page.state.offline, page.els['send-off'].hidden], [false, true]);
});

test('the keyboard does not take the conversation off its end', async (t) => {
  const resized = {};
  const page = await boot(t, HERE, { questions: 0, resized });
  const chat = Object.assign(page.els.chat, { scrollHeight: 2000, clientHeight: 600, scrollTop: 1400 });
  resized.f();
  chat.scrollTop = 1400; // as far as a browser goes
  chat.clientHeight = 200; // the keyboard comes while the last scroll is still told
  chat.on.scroll();
  resized.f();
  assert.equal(chat.scrollTop, 2000);
  chat.scrollTop = 500; // the reader
  chat.on.scroll();
  resized.f();
  assert.equal(chat.scrollTop, 500);
});

test('an answer that takes long is not called unsent while the computer is there', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.net.hangs = true;
  page.els['text-input'].value = 'a hard one';
  page.els['btn-text'].on.click();
  await page.settled();
  page.net.hangs = false;
  page.net.later.filter(([ms]) => ms === 3000).at(-1)[1]();
  await page.settled();
  assert.doesNotMatch(page.els.msgs.innerHTML, /Not sent/);
  assert.match(page.els.msgs.innerHTML, /Thinking/);
});

test('the page follows what Safari shows above the keyboard, and stays when the user zooms in', async (t) => {
  const port = Object.assign(new EventTarget(), { height: 664, offsetTop: 0, scale: 1 });
  const page = await boot(t, HERE, { port });
  const at = (type, more) => { Object.assign(port, more).dispatchEvent(new Event(type)); return [page.net['--h'], page.net['--y']]; };
  assert.deepEqual(at('resize', { height: 380 }), ['380px', '0px']);
  assert.deepEqual(at('scroll', { offsetTop: 284 }), ['380px', '284px']); // while typing
  assert.deepEqual(at('resize', { height: 664, offsetTop: 0 }), ['664px', '0px']);
  assert.deepEqual(at('scroll', { height: 332, offsetTop: 100, scale: 2 }), ['664px', '0px']);
});

// The page of an agent; the others are payments and docs.
async function agentPage(t, agent = {}, more = {}) {
  const page = await boot(t, HERE, { questions: 0, ...more });
  const [pay, docs] = [['m:pay', 'payments'], ['m:docs', 'docs']].map(([pane_id, alias]) => ({ pane_id, alias, state: 'working', attention: { group: 'working', turn: 0, seen: 0 } }));
  page.net.agents = [Object.assign(pay, agent), docs];
  page.look();
  await page.settled();
  page.open = (pane = 'm:pay') => page.click({ agent: pane });
  page.type = (text) => { page.els['text-input'].value = text; page.els['btn-text'].on.click(); };
  page.open();
  await page.settled();
  return page;
}

test("an agent's page says where its code stands, and asks for one look each time it is opened", async (t) => {
  const page = await agentPage(t, { state: 'done', attention: { group: 'done' }, code_state: '3 files not committed' });
  const line = () => [page.els['agent-code'].hidden, page.els['agent-code'].textContent];
  assert.deepEqual(line(), [false, '3 files not committed']);
  delete page.net.agents[0].code_state;
  page.look(); // the page paints again
  await page.settled();
  assert.deepEqual(line(), [true, '']);
  assert.deepEqual(page.net.looks, ['m:pay/code-state']);
  page.open('m:docs');
  await page.settled();
  page.open();
  await page.settled();
  assert.deepEqual(page.net.looks, ['m:pay', 'm:docs', 'm:pay'].map((pane) => pane + '/code-state'));
});

test("an agent's own plan is a line on its page that opens the steps, and goes with your next message", async (t) => {
  const page = await agentPage(t, { plan: { step: 2, total: 3, text: 'Write the tests' } });
  const at = '/api/agents/m%3Apay/plan', steps = (now) => [{ text: 'Read the code', state: 'done' }, { text: 'Write the <b>tests', state: now }, { text: 'Update the docs', state: 'open' }];
  page.net.at = { [at]: { state: 'live', steps: steps('now') } };
  const again = async (change) => { Object.assign(page.net.agents[0], change); page.look(); await page.settled(); };
  const line = () => !page.els['agent-plan'].hidden && page.els['plan-words'].textContent;
  const asked = () => (page.net.asked || []).length;
  await again({});
  assert.equal(line(), false, 'a computer without the feature');
  page.state.features = ['agent-plan'];
  await again({});
  assert.deepEqual([line(), asked()], ['2 of 3 · Write the tests', 0], 'the steps are read once somebody looks at them');
  page.els['plan-line'].on.click({});
  await page.settled();
  const html = page.els['plan-steps'].innerHTML;
  assert.deepEqual([page.els['plan-steps'].hidden, asked()], [false, 1]);
  assert.match(html, /class="done".*Read the code.*class="now" aria-current="step".*Write the &lt;b&gt;tests.*class="open".*Update the docs/s);
  await again({ plan: { step: 3, total: 3, text: 'Update the docs' } });
  assert.deepEqual([line(), asked()], ['3 of 3 · Update the docs', 2], 'an open list follows the agent');
  await again({});
  assert.equal(asked(), 2, 'nothing changed');
  page.click({ tab: 'term' });
  assert.equal(line(), false, 'the terminal keeps its place');
  page.click({ tab: 'latest' });
  page.net.at[at] = { state: 'stopped', steps: steps('open') };
  await again({ plan: undefined, state: 'idle' });
  assert.equal(line(), 'Stopped at step 2 of 3');
  await again({ state: 'working' });
  assert.equal(line(), false, 'your message made the list old');
  page.net.at[at] = { state: 'none', steps: [] };
  await again({ state: 'done' });
  assert.equal(line(), false, 'all done');
});

test("what still runs is read only while its list is open, closes the plan's, and a late answer opens nothing", async (t) => {
  const page = await agentPage(t, { kind: 'claude', plan: { step: 2, total: 3, text: 'Write the tests' }, running: { commands: 1, agents: 1 } });
  const at = '/api/agents/m%3Apay/running', job = (id, state) => ({ id, kind: 'command', title: 'Build ' + id, state, began: '2027-01-01T10:00:00Z' });
  page.net.at = { [at]: { items: [job('a', 'running'), job('b', 'done')] }, [at + '?id=b']: { items: [{ ...job('b', 'done'), command: 'make b', output: 'all built' }] }, '/api/agents/m%3Apay/plan': { state: 'live', steps: [{ text: 'Read', state: 'now' }] } };
  const asked = () => (page.net.asked || []).filter((u) => u === at).length, el = (id) => page.els[id];
  const again = async (change = {}) => { Object.assign(page.net.agents[0], change); page.look(); await page.settled(); };
  await again();
  assert.equal(el('run-line').hidden, true, 'a computer without the feature');
  page.state.features = ['agent-plan', 'agent-running'];
  await again();
  assert.deepEqual([el('run-line').hidden, el('run-words').textContent, asked()], [false, '2 run', 0]);
  el('plan-line').on.click({});
  await page.settled();
  assert.equal(el('plan-steps').hidden, false);
  el('run-line').on.click({});
  await page.settled();
  assert.deepEqual([el('plan-steps').hidden, el('run-list').hidden, asked()], [true, false, 1]);
  assert.match(el('run-list').innerHTML, /Build a.*<h3>Ended<\/h3>.*Build b/s);
  page.click({ run: 'a' });
  assert.deepEqual([el('run-one').hidden, el('agent-chat').hidden, el('agent-plan').hidden, el('run-title').textContent], [false, true, true, 'Build a']);
  page.press('Escape');
  page.click({ run: 'b' });
  assert.equal(el('run-note').textContent + el('run-note').innerHTML, '', 'not that there is no output: it was not asked for yet');
  await page.settled();
  assert.deepEqual([el('run-command').hidden, el('run-command').innerHTML, el('run-out').hidden, el('run-out').innerHTML], [false, 'make b', false, 'all built']);
  page.press('Escape');
  page.click({ run: 'a' });
  await page.settled();
  assert.match(el('run-note').innerHTML, /Could not read this/);
  await again({ state: 'done', plan: undefined, running: undefined });
  page.press('Escape');
  assert.deepEqual([el('run-one').hidden, el('run-list').hidden, el('run-words').textContent], [true, false, 'Background work'], 'the open list stays when nothing runs any more');
  page.press('Escape');
  assert.equal(el('agent-plan').hidden, true);
  const n = asked();
  await again({ running: { commands: 1, agents: 0 } });
  assert.deepEqual([asked(), el('run-words').textContent], [n, '1 command still runs']);
  el('run-line').on.click({});
  el('run-line').on.click({});
  await page.settled();
  assert.equal(el('run-list').hidden, true);
});

test('the words of a usage limit change at its time without a new state, and never without a connection', async (t) => {
  t.mock.timers.enable({ apis: ['Date'], now: Date.parse('2027-01-08T14:20:00Z') });
  const page = await agentPage(t, { kind: 'claude', state: 'done', attention: { group: 'done' }, usage_limit: { which: 'session', resets_at: '2027-01-08T14:30:00Z' } });
  const says = () => page.els['limit-title'].textContent;
  page.look();
  await page.settled();
  assert.match(says(), /^Usage limit until/);
  page.state.offline = true;
  page.state.lookedAt = Date.parse('2027-01-08T15:00:00Z'); // no read comes between
  t.mock.timers.setTime(Date.parse('2027-01-08T14:31:00Z'));
  page.net.tick();
  page.open('m:docs');
  page.open();
  assert.match(says(), /^Usage limit until/);
  page.state.offline = false;
  page.net.tick();
  assert.equal(says(), 'The limit is over');
});

test('the steps of a stopped agent are asked for once more when the request is lost, and not for ever', async (t) => {
  const page = await agentPage(t, { state: 'working' });
  const at = '/api/agents/m%3Apay/plan', found = { state: 'stopped', steps: [{ text: 'Read the code', state: 'done' }, { text: 'Write the tests', state: 'open' }] };
  const line = () => !page.els['agent-plan'].hidden && page.els['plan-words'].textContent;
  const waits = () => (page.net.later || []).filter(([ms]) => ms === 3000);
  const stop = async (since) => { Object.assign(page.net.agents[0], { state: 'idle', state_since: since }); page.look(); await page.settled(); };
  const again = async () => { waits().at(-1)[1](); await page.settled(); };
  page.state.features = ['agent-plan'];
  page.net.at = { [at]: null }; // no answer
  await stop('2027-01-01T10:00:00Z');
  assert.deepEqual([line(), page.net.asked.length, waits().length], [false, 1, 1]);
  page.net.at[at] = found;
  await again();
  assert.deepEqual([line(), page.net.asked.length], ['Stopped at step 2 of 2', 2]);
  page.net.at[at] = null;
  await stop('2027-01-01T11:00:00Z');
  await again();
  assert.deepEqual([line(), page.net.asked.length, waits().length], [false, 4, 2], 'twice is enough');
  await stop('2027-01-01T12:00:00Z');
  page.open('m:docs');
  await page.settled();
  await again();
  assert.equal(page.net.asked.filter((u) => u === at).length, 5, 'nobody looks at it any more');
});

test("an agent's page links its pull request, and only to an https address", async (t) => {
  const pull_request = { line: 'PR #12: checks running', url: 'https://github.com/acme/demo/pull/12' };
  const page = await agentPage(t, { state: 'done', attention: { group: 'done' }, pull_request });
  const link = () => [page.els['agent-pr'].hidden, page.els['agent-pr'].textContent, page.els['agent-pr'].href];
  assert.deepEqual(link(), [false, pull_request.line, pull_request.url]);
  for (const other of [{ ...pull_request, url: 'javascript:alert(1)' }, undefined]) {
    page.net.agents[0].pull_request = other;
    page.look();
    await page.settled();
    assert.deepEqual(link(), [true, '', '']);
  }
});

test("an agent's page shows its own question and no other, and the number keys answer that one", async (t) => {
  const page = await agentPage(t, {}, { questions: 2 });
  const [first, second] = page.asked;
  Object.assign(first, { pane_id: 'm:docs' });
  Object.assign(second, { pane_id: 'm:pay', question: 'Push it?' });
  page.look();
  await page.settled();
  assert.match(card(page), /Push it/);
  page.press('1');
  await page.settled();
  assert.equal(page.answers.at(-1), 'fask-1');
  page.asked.pop();
  page.look();
  await page.settled();
  assert.doesNotMatch(card(page), /Release/);
});

test("beside an agent's page, a tap on another's question leaves the page and shows it", async (t) => {
  const page = await agentPage(t, {}, { questions: 2, wide: true });
  Object.assign(page.asked[0], { pane_id: 'm:docs' });
  Object.assign(page.asked[1], { pane_id: 'm:pay', question: 'Push it?' });
  page.look();
  await page.settled();
  assert.match(card(page), /Push it/);
  page.click({ pick: 'fask-0' });
  assert.match(card(page), /Release/);
  assert.equal(location.hash, '');
});

test('the back arrow of an agent leads to the page it was opened from', async (t) => {
  const page = await agentPage(t);
  const arrow = () => page.els['app-main'].on.click({ target: { closest: (s) => (s === 'button' ? { id: 'agent-back', dataset: { go: 'now' }, closest: () => null } : null) } });
  arrow();
  assert.equal(location.hash, ''); // opened from Now
  for (const from of ['chat', 'spaces/w1']) {
    page.click({ go: from });
    page.open();
    page.click({ tab: 'changes' });
    page.open('m:docs'); // the next one, over this one
    arrow();
    assert.equal(location.hash, '#' + from);
    page.click({ go: 'now' });
  }
});

test('an agent opened beside a project goes back to Now, and the project shows no agent', async (t) => {
  const page = await inProject(t, { wide: true });
  page.net.agents = [{ pane_id: 'm:pay', alias: 'payments', state: 'working' }];
  page.look();
  await page.settled();
  page.click({ go: 'factory' });
  page.click({ project: 'shop' });
  page.click({ agent: 'm:pay' });
  assert.deepEqual([location.hash, page.els['agent-title'].textContent], ['#agent/m%3Apay', 'payments']);
  page.click({ project: 'notes' });
  assert.deepEqual([page.els['app-main'].dataset.v, page.els['factory-title'].textContent, page.els['text-input'].placeholder], ['factory', 'notes', 'Ask Sheepdog']);
  page.click({ agent: 'm:pay' });
  page.click({ go: 'now' });
  assert.deepEqual([location.hash, history.state], ['', null]);
});

test('words begun for Sheepdog do not reach an agent, nor its words Sheepdog', async (t) => {
  const page = await agentPage(t);
  const input = page.els['text-input'];
  input.value = 'for payments';
  page.open('m:docs');
  assert.equal(input.value, '');
  page.type('for docs');
  await page.settled();
  assert.deepEqual(page.net.acts.map((a) => a.slice(0, 2)).filter((a) => /input/.test(a[0])), [['m:docs/input', { text: 'for docs' }]]);
  page.click({ go: 'now' });
  assert.equal(input.value, '');
  page.open();
  assert.equal(input.value, 'for payments');
  assert.deepEqual(page.sent, []);
});

test('words an agent did not take stay, and are not typed twice when only the reply was lost', async (t) => {
  const page = await agentPage(t);
  const input = page.els['text-input'];
  const replies = [() => { throw new Error('gone'); }, () => ({ ok: false, status: 409, json: async () => ({ error: 'payments waits at a prompt.' }) }), undefined];
  for (const reply of replies) {
    page.net.act = reply;
    page.type('add retries');
    page.els['btn-text'].on.click(); // a second tap meanwhile
    await page.settled();
    assert.equal(input.value, reply ? 'add retries' : '');
  }
  // The same after another agent got words in between.
  page.net.act = replies[0];
  page.type('pay it');
  await page.settled();
  page.net.act = undefined;
  page.open('m:docs');
  page.type('hi');
  await page.settled();
  page.open();
  page.type(input.value);
  await page.settled();
  const [lost, again] = page.net.acts.filter((a) => a[1].text === 'pay it').map((a) => a[2]);
  assert.ok(lost && lost === again);
  const keys = page.net.acts.filter((a) => a[1].text === 'add retries').map((a) => a[2]);
  assert.equal(keys.length, 3);
  assert.ok(keys[0] === keys[1] && keys[1] !== keys[2]);
});

test('the terminal is read again while it is looked at, and its keys go out in the order pressed', async (t) => {
  let now = 1e12;
  t.mock.method(Date, 'now', () => now);
  const page = await agentPage(t);
  const term = () => page.net.reads.filter((r) => /screen/.test(r));
  page.net.screen = { text: 'Running', hash: 'h1' };
  page.net.tick();
  await page.settled();
  assert.deepEqual(term(), []);
  page.click({ tab: 'term' });
  for (const [wait, hidden, reads] of [[0, false, 1], [500, false, 1], [2500, true, 1], [0, false, 2]]) {
    now += wait;
    page.doc.hidden = hidden;
    page.net.tick();
    await page.settled();
    assert.equal(term().length, reads);
  }
  assert.deepEqual(term(), ['m:pay/screen?ansi=1', 'm:pay/screen?ansi=1&hash=h1']);
  assert.match(page.els['agent-term'].innerHTML, /Running/);
  // The computer may be gone, or slow: the next read waits for this one.
  page.net.reads = [];
  page.net.slow = [];
  for (const wait of [2500, 2500, 2500]) { now += wait; page.net.tick(); }
  assert.equal(term().length, 1);
  page.net.slow.pop()();
  await page.settled();
  page.state.offline = true;
  now += 2500;
  page.net.tick();
  assert.equal(term().length, 1);
});

// An agent's terminal in sight, and a clock.
async function atTerminal(t) {
  const clock = { now: 1e12 };
  t.mock.method(Date, 'now', () => clock.now);
  const page = await agentPage(t);
  page.net.screen = { text: 'Which one?', hash: 'h1' };
  page.wait = async (ms) => { clock.now += ms; page.net.tick(); await page.settled(); };
  page.inputs = () => (page.net.acts || []).filter((a) => /input/.test(a[0])).map(([to, body]) => [to.split('/')[0], body.text || body.keys[0]].join(' '));
  page.hold = () => { const free = []; page.net.act = () => new Promise((resolve) => { free.push((ok = true) => resolve(ok ? { ok: true, status: 200, json: async () => ({}) } : { ok: false, status: 409, json: async () => ({ error: 'Someone types there.' }) })); }); return free; };
  page.click({ tab: 'term' });
  await page.wait(0);
  return page;
}

test('keys and words go to an agent one after the other, and nothing goes after one that failed', async (t) => {
  const page = await atTerminal(t);
  let free = page.hold();
  page.click({ key: 'esc' });
  page.type('then this');
  await page.settled();
  assert.deepEqual(page.inputs(), ['m:pay esc']);
  free.pop()();
  await page.settled();
  assert.deepEqual(page.inputs(), ['m:pay esc', 'm:pay then this']);
  free.pop()();
  await page.settled();
  page.net.acts = [];
  for (const key of ['down', 'down', 'enter']) page.click({ key });
  await page.settled();
  free.pop()(false);
  await page.settled();
  assert.deepEqual(page.inputs(), ['m:pay down']);
  assert.match(page.els.error.textContent, /Someone types there.*not sent either/);
});

// The same with a real herdr-core, whose terminal can be live; open stands for the browser's part of xterm.js.
async function atLive(t, open) {
  t.mock.method(Terminal.prototype, 'open', open);
  const page = await agentPage(t), was = globalThis.getComputedStyle;
  globalThis.getComputedStyle = () => ({ color: 'red', fontFamily: 'mono' });
  t.after(() => { globalThis.getComputedStyle = was; });
  page.doc.createElement = () => ({ ...el(), getContext: () => ({ fillRect() {}, getImageData: () => ({ data: [1, 2, 3, 255] }) }) });
  page.els['agent-live'].appendChild = (x) => x;
  page.els['agent-live'].querySelector = () => ({ offsetWidth: 640, offsetHeight: 384 });
  page.net.screen = { text: 'Which one?', hash: 'h1' };
  page.net.app = { herdr: 'socket', herdr_backend: 'hc' };
  page.look();
  await page.settled();
  page.click({ tab: 'term' });
  await page.settled();
  page.net.tick();
  await page.settled();
  return page;
}

test('with a real herdr the terminal is live: keys go into it, and it is let go when nobody looks', async (t) => {
  let onKey, focused;
  t.mock.method(Terminal.prototype, 'attachCustomKeyEventHandler', (f) => { onKey = f; });
  const page = await atLive(t, () => {});
  const s = page.sockets.at(-1), told = (type, m) => s.onmessage({ data: JSON.stringify({ type, ch: 1, ...m }) });
  s.onopen();
  told('term-ready');
  assert.deepEqual([s.sent.at(-1).type, s.sent.at(-1).target.pane_id], ['term-open', 'm:pay']);
  assert.equal(page.els['agent-keys'].disabled, true, 'nothing is there to press keys in yet');
  told('term-opened', { cols: 80, rows: 24 });
  page.net.tick();
  assert.deepEqual([page.els['agent-keys'].disabled, page.els['agent-term'].hidden, page.els['agent-live'].hidden, page.els['agent-trouble'].hidden], [false, true, false, true]);
  page.els['agent-keys'].querySelector = () => ({ focus() { focused = 'keys'; } });
  onKey({ type: 'keydown', key: 'Enter', ctrlKey: true, shiftKey: true, preventDefault() {} });
  assert.equal(focused, 'keys', 'a keyboard alone could not leave');
  s.send = (m) => { s.last = m; };
  page.click({ key: 'esc' });
  assert.deepEqual([...s.last], [2, 0, 1, 27]);
  assert.deepEqual([page.net.acts, page.net.reads.filter((r) => /screen/.test(r))], [undefined, []], 'one way to the terminal, not two');
  page.doc.hidden = true;
  page.net.tick();
  assert.equal(JSON.parse(s.last).type, 'term-close', 'a page nobody sees would keep it from others');
});

test('the terminal opens when its place has stopped moving: one size for the program, not two', async (t) => {
  const page = await atLive(t, () => {}), s = page.sockets.at(-1), told = (type) => s.onmessage({ data: JSON.stringify({ type, ch: 1, reason: 'released' }) });
  s.onopen();
  told('term-ready');
  page.click({ tab: 'latest' });
  page.net.tick();
  told('term-closed');
  let moving = [{}];
  page.els['app-main'].getAnimations = () => moving;
  const before = page.sockets.length;
  page.click({ tab: 'term' });
  page.net.tick();
  await page.settled();
  assert.equal(page.sockets.length, before);
  moving = [];
  page.net.tick();
  await page.settled();
  assert.equal(page.sockets.length, before + 1);
});

test('without a live terminal the page shows the picture and its keys', async (t) => {
  const page = await atLive(t, () => { throw new Error('no canvas'); });
  await page.until(() => page.els['agent-live'].hidden);
  page.net.tick();
  await page.settled();
  page.net.tick();
  assert.match(page.els['agent-term'].innerHTML, /Which one/);
  assert.deepEqual([page.els['agent-term'].hidden, page.els['agent-live'].hidden, page.els['agent-keys'].disabled], [false, true, false]);
});

test('after a lost key the next tap waits for a picture asked for after the loss', async (t) => {
  const page = await atTerminal(t);
  const tap = async () => { page.click({ key: 'enter' }); await page.settled(); return page.inputs().length; };
  const free = page.hold();
  page.net.slow = [];
  await page.wait(2001); // this read was asked for before the loss
  const early = page.net.slow;
  page.click({ key: 'down' });
  await page.settled();
  free.pop()(false);
  await page.settled();
  assert.deepEqual([page.els['agent-keys'].disabled, await tap()], [true, 1]);
  await page.wait(1000);
  page.net.slow = null;
  for (const go of early) go();
  await page.settled();
  assert.equal(await tap(), 1); // the picture from before shows too little
  await page.wait(0);
  page.net.tick();
  assert.deepEqual([page.els['agent-keys'].disabled, await tap()], [false, 2]);
  free.pop()(false);
  await page.settled();
  await page.wait(999); // the new picture is here, the finger is still in its rhythm
  assert.equal(await tap(), 2);
  await page.wait(1);
  assert.equal(await tap(), 3);
});

test('an update does not reload the page under an open question or form', async (t) => {
  const page = await agentPage(t);
  let reloads = 0;
  location.reload = () => { reloads++; };
  const look = async (version) => { page.net.app = { version }; page.look(); page.net.EventSource.on.open(); await page.settled(); page.net.tick(); };
  await look('v1');
  for (const id of ['agent-ask', 'space-ask', 'comment-ask']) {
    page.els[id].open = true;
    await look('v2');
    assert.equal(reloads, 0, id);
    page.els[id].open = false;
  }
  await look('v2');
  assert.equal(reloads, 1);
});

test('what waits for its turn is not sent after the page was left, or after seconds', async (t) => {
  const page = await atTerminal(t);
  const free = page.hold();
  page.click({ key: 'down' });
  page.click({ key: 'enter' });
  page.click({ go: 'now' });
  assert.match(page.els.error.textContent, /not/);
  page.open();
  free.pop()();
  await page.settled();
  assert.deepEqual(page.inputs(), ['m:pay down']);
  page.click({ tab: 'term' });
  await page.wait(0);
  page.click({ key: 'down' });
  page.click({ key: 'enter' });
  await page.wait(5001);
  assert.match(page.els.error.textContent, /takes too long/);
  page.click({ key: 'enter' }); // chosen on a picture without the key that was dropped
  free.pop()();
  await page.settled();
  assert.deepEqual(page.inputs(), ['m:pay down', 'm:pay down']);
});

test('a key that still waits for its turn when a question comes is not sent; Esc is', async (t) => {
  const page = await atTerminal(t);
  const free = page.hold();
  for (const key of ['down', 'enter', 'esc']) page.click({ key });
  page.net.agents[0].state = 'blocked';
  page.asked.push({ id: 'ap-1', kind: 'answer_prompt', pane_id: 'm:pay', question: 'Go?', options: [{ index: 1, label: 'Yes' }] });
  page.look();
  await page.settled();
  page.click({ key: 'enter' });
  free.pop()();
  await page.settled();
  await page.wait(0); // a fresh picture
  free.pop()?.();
  await page.settled();
  assert.deepEqual(page.inputs(), ['m:pay down', 'm:pay esc']);
});

test('a finger that holds the page still does not hold back what a question does to the keys', async (t) => {
  const page = await agentPage(t, { kind: 'claude' });
  page.click({ tab: 'term' });
  assert.match(page.els['agent-keys'].innerHTML, /^<button data-key="stop"/);
  page.els['app-main'].on.pointerdown({ target: { closest: () => ({}) } });
  page.net.agents = [{ ...page.net.agents[0], state: 'blocked' }, page.net.agents[1]];
  page.look();
  await page.settled();
  assert.match(page.els['agent-keys'].innerHTML, /^<button data-key="esc"/);
});

test('keys are off without a fresh picture of the terminal, and the page says why', async (t) => {
  const page = await atTerminal(t);
  const off = async () => { page.net.tick(); page.net.acts = []; page.click({ key: 'enter' }); page.type('words'); await page.settled(); return [page.els['agent-keys'].disabled, page.inputs().length]; };
  page.net.tick();
  assert.equal(page.els['agent-keys'].disabled, false);
  page.net.slow = []; // the next read hangs
  await page.wait(5001);
  assert.deepEqual(await off(), [true, 0]);
  page.net.slow = null;
  page.net.screen = null; // it cannot be read
  page.open('m:docs');
  page.click({ tab: 'term' });
  assert.deepEqual(await off(), [true, 0]);
  await page.wait(2500);
  assert.match(page.els['agent-trouble'].textContent, /could not be read/);
  assert.equal(page.els['agent-trouble'].hidden, false);
});

test('a late answer about one agent is not shown for the next', async (t) => {
  const page = await atTerminal(t);
  page.net.slow = [];
  page.net.files = [{ path: 'secret.txt', added: 1, deleted: 0 }];
  page.click({ go: 'now' });
  page.open();
  page.click({ tab: 'latest' });
  page.click({ tab: 'term' });
  await page.wait(2500);
  const late = page.net.slow.splice(0);
  assert.equal(late.length, 2);
  page.net.files = page.net.slow = null;
  page.open('m:docs');
  page.click({ tab: 'latest' });
  page.net.screen = { text: 'Docs here', hash: 'h2' };
  await page.settled();
  for (const answer of late) answer();
  await page.settled();
  assert.doesNotMatch(page.els['agent-latest'].innerHTML, /secret/);
  page.click({ tab: 'term' });
  assert.doesNotMatch(page.els['agent-term'].innerHTML, /Which one/);
});

// Two spaces, shop in git and notes not, and a folder beside them.
async function inSpaces(t, more = {}) {
  const page = await boot(t, HERE, { questions: 0 });
  const { net, els } = page;
  net.agents = [];
  net.got = { worktrees: true, kinds: [{ kind: 'claude', name: 'Claude Code' }], folders: [{ path: '/r/new', name: 'new', git: true }], spaces: [
    { id: 'w1', name: 'shop', path: '/r/shop', git: true, branch: 'main', shells: [], commands: [{ id: 'c1', name: 'Test', command: 'make test' }], agents: [{ pane_id: 'm:pay', name: 'pay', state: 'idle' }] },
    { id: 'w2', name: 'notes', path: '/r/notes', shells: [], commands: [], agents: [] }], ...more };
  net.answer = [200, { ok: true }];
  net.space = (url, method, reply) => (method ? reply(...net.answer) : url === 'spaces' ? reply(net.got ? 200 : 500, structuredClone(net.got)) : reply(200, { worktrees: [] }));
  page.look();
  await page.settled();
  let now = performance.now() - 5000; // the tests press as if it were a while ago
  const press = async (dataset) => { els['app-main'].on.click({ timeStamp: now, target: { closest: (s) => (s === 'button' ? { dataset, closest: () => null } : null) } }); await page.settled(); };
  const submit = async (after = 1000, by = 'space-yes', timeStamp = now += after) => { els['space-ask'].on.submit({ timeStamp, submitter: els[by], preventDefault() {} }); await page.settled(); };
  const pick = (value) => { els['space-where'].value = value; els['space-where'].on.change({}); };
  return { ...page, press, submit, pick, body: () => els['spaces-body'].innerHTML, out: () => els['space-out'].innerHTML, sentTo: () => net.sent?.map((s) => s.slice(0, 3)) };
}

test('a new agent: the folder, the branch and the words go along, and its page opens', async (t) => {
  const page = await inSpaces(t);
  await page.press({ space: 'agent' });
  await page.submit();
  assert.match(page.out(), /Pick a folder/);
  page.pick('s:w2');
  assert.equal(page.els['space-branch-row'].hidden, true); // not in git
  page.pick('s:w1');
  assert.equal(page.els['space-branch-row'].hidden, false);
  page.els['space-kind'].value = 'claude';
  page.els['space-branch'].value = 'fix-login ';
  page.els['space-words'].value = 'Fix the login';
  page.net.answer = [200, { ok: true, pane_id: 'm:new', spoken: 'Started.' }];
  page.net.agents = [{ pane_id: 'm:new', state: 'working' }];
  await page.submit();
  assert.deepEqual(page.sentTo(), [['POST', 'agents', { kind: 'claude', dir: '/r/shop', worktree: { branch: 'fix-login' }, text: 'Fix the login' }]]); // a branch gets a space of its own
  assert.deepEqual([location.hash, page.els['space-ask'].open, page.els['space-words'].value], ['#agent/m%3Anew', false, '']);
});

test('a new agent starts with the model picked or typed, and the last one of its kind is offered again', async (t) => {
  const page = await inSpaces(t, { kinds: [{ kind: 'claude', name: 'Claude Code', models: ['opus', 'haiku'] }, { kind: 'grok', name: 'Grok Build' }] });
  const { els } = page;
  const open = async (kind) => {
    await page.press({ space: 'agent' });
    page.pick('s:w1');
    els['space-kind'].value = kind;
    els['space-kind'].on.change({});
  };
  const model = (value, name) => { els['space-model'].value = value; els['space-model'].on.change({}); if (name) els['space-model-name'].value = name; };
  const start = async () => { await page.submit(); return page.net.sent.at(-1)[2].model; };
  await open('claude');
  assert.equal(els['space-model-row'].hidden, true); // a computer that does not say agent-model
  els['space-ask'].close();
  page.state.features = ['agent-model'];
  await open('claude');
  assert.deepEqual([els['space-model-row'].hidden, els['space-model'].value, els['space-model-name'].hidden], [false, '', true]);
  assert.match(els['space-model'].innerHTML, />Default<.*>opus<.*>haiku<.*>Another name</);
  model('haiku');
  assert.equal(await start(), 'haiku');
  await open('claude');
  assert.equal(els['space-model'].value, 'haiku');
  els['space-ask'].close();
  await open('grok');
  assert.doesNotMatch(els['space-model'].innerHTML, />opus</);
  model('/', ' my-model ');
  assert.equal(els['space-model-name'].hidden, false);
  assert.equal(await start(), 'my-model');
  await open('grok');
  assert.deepEqual([els['space-model'].value, els['space-model-name'].value], ['/', 'my-model']);
  model('');
  assert.equal(await start(), undefined);
});

// Catches: a program asked before the page is open or again by a look at the computer's state, the
// old numbers gone while new ones are read, and a Back that does not lead to Settings.
test('Usage reads when it opens, keeps the old numbers meanwhile, and goes back to Settings', async (t) => {
  const page = await boot(t, HERE, { questions: 0 }), { net, els } = page;
  const soon = new Date(Date.now() + 2 * 3_600_000).toISOString();
  net.at = { '/api/usage/kinds': { kinds: [{ kind: 'claude', name: 'Claude Code' }, { kind: 'agy', name: 'Antigravity' }] } };
  const answers = {};
  net.usage = (reply) => (net.usages.at(-1)[1] in net.at ? reply(200, net.at[net.usages.at(-1)[1]]) : new Promise((resolve) => { answers[net.usages.at(-1)[1]] = (body, status = 200) => resolve(reply(status, body)); }));
  const asked = () => (net.usages || []).filter((u) => u[0] === 'POST').map((u) => u[1].slice(11));
  const shown = () => els['usage-body'].innerHTML;
  page.click({ go: 'settings' });
  page.look();
  await page.settled();
  assert.deepEqual(asked(), []);
  page.click({ go: 'usage' });
  await page.settled();
  assert.deepEqual([els['app-main'].dataset.v, location.hash, asked().join()], ['usage', '#usage', 'claude,agy']);
  assert.equal(shown().split('Reading…').length, 3);
  page.click({ go: 'settings' });
  page.click({ go: 'usage' });
  await page.settled();
  assert.equal(asked().length, 2); // both are still being read
  answers['/api/usage/claude']({ windows: [{ minutes: 300, left: 62, resets_at: soon }] });
  answers['/api/usage/agy']({}, 500);
  await page.settled();
  assert.match(shown(), /62% left.*Could not read this\..*Try again/s);
  page.look();
  await page.settled();
  assert.equal(asked().length, 2);
  page.click({ go: 'settings' });
  assert.equal(location.hash, '#settings');
  page.click({ go: 'usage' });
  await page.settled();
  assert.equal(asked().length, 4);
  assert.match(shown(), /62% left/);
});

// Catches: one agent's line under another, for a model that is not picked, asked of an older computer or twice, one that Start waits for, and an error shown.
test('a new agent shows what is left of the subscription with the agent picked, once it is known', async (t) => {
  const page = await inSpaces(t, { kinds: [{ kind: 'claude', name: 'Claude Code', models: ['opus', 'fable'] }, { kind: 'codex', name: 'Codex' }, { kind: 'grok', name: 'Grok' }] });
  const { els, net } = page;
  const set = (id, value) => { els[id].value = value; els[id].on.change({}); };
  const shown = () => (els['space-usage'].hidden ? '' : els['space-usage'].textContent);
  const open = async () => { els['space-kind'].value = 'claude'; await page.press({ space: 'agent' }); page.pick('s:w1'); set('space-kind', 'claude'); await page.settled(); };
  const week = new Date(Date.now() + 3 * 86_400_000).toISOString();
  let answer;
  net.usage = (reply) => new Promise((resolve) => { answer = (status, body) => resolve(reply(status, body)); });
  page.state.features = ['agent-model'];
  await open();
  assert.equal(net.usages, undefined);
  els['space-ask'].close();
  page.state.features = ['agent-model', 'plan-usage'];
  await open();
  assert.equal(shown(), '');
  answer(200, { windows: [{ minutes: 10080, left: 81, resets_at: week }, { minutes: 10080, model: 'Fable', left: 7, resets_at: week }] });
  await page.settled();
  assert.match(shown(), /^Week: 81% left, full again on \S+, \S.*$/);
  set('space-model', 'fable');
  assert.match(shown(), / · Week, Fable: 7% left/);
  set('space-kind', 'codex');
  assert.equal(shown(), '');
  set('space-kind', 'claude');
  answer(200, { windows: [{ minutes: 10080, left: 55, resets_at: week }] }); // Codex's comes late
  await page.settled();
  assert.match(shown(), /81%/);
  set('space-kind', 'codex');
  assert.match(shown(), /55%/);
  set('space-kind', 'grok');
  assert.equal(shown(), '');
  assert.deepEqual(net.usages, [['POST', '/api/usage/claude', undefined], ['POST', '/api/usage/codex', undefined]]);
  els['space-ask'].close();
  await open();
  assert.equal(shown(), ''); // the last dialog's numbers are not kept
  await page.submit(); // starts without the answer
  assert.equal(net.sent.length, 1);
  await open();
  answer(500, {});
  await page.settled();
  assert.deepEqual([shown(), page.out()], ['', '']);
});

test('an agent that did not start keeps the words and says why; after no answer the same request is not done twice', async (t) => {
  const page = await inSpaces(t);
  await page.press({ space: 'agent' });
  page.pick('/');
  page.els['space-path'].value = '/r/typed';
  page.els['space-kind'].value = 'claude';
  page.els['space-words'].value = 'Go';
  page.net.answer = [403, { error: 'that folder is outside your projects' }];
  await page.submit();
  assert.match(page.out(), /That folder is outside your projects/);
  assert.deepEqual([page.els['space-ask'].open, page.els['space-words'].value, page.els['space-yes'].textContent], [true, 'Go', 'Start']);
  const { space } = page.net;
  page.net.space = async (url, method, reply) => { if (method) throw new Error('lost'); return space(url, method, reply); };
  await page.submit();
  assert.match(page.out(), /did not answer\. Look whether/);
  page.net.space = space;
  await page.submit();
  const keys = page.net.sent.map((s) => s[3]);
  assert.deepEqual([page.net.sent[0][2].dir, keys[0] === keys[1], keys[1] === keys[2]], ['/r/typed', false, true]);
  assert.ok(page.net.sent[0][4] > 90000); // the computer itself takes up to 90 s, and then says why
  page.net.answer = [502, { error: 'claude did not start', pane_id: 'm:shell' }];
  await page.submit();
  assert.deepEqual([location.hash, page.els['space-words'].value], ['#agent/m%3Ashell', 'Go']); // its terminal says why
});

// Catches: a tap that opens two, one tried again after no answer that opens a second, and a refusal nobody reads.
test('open again: one tap opens one agent, and a refusal says why', async (t) => {
  const page = await inSpaces(t);
  const tap = () => page.press({ space: 'reopen', id: 'a-1' });
  page.net.answer = [400, { error: 'bad request: the folder of Login fix is gone: /r/shop', reason: 'folder_gone' }];
  await tap();
  assert.match(page.els.error.textContent, /^The folder of Login fix is gone/);
  const { space } = page.net;
  page.net.space = async (url, method, reply) => { if (method) throw new Error('lost'); return space(url, method, reply); };
  await tap();
  page.net.space = space;
  page.net.answer = [200, { ok: true, pane_id: 'm:new', spoken: 'Claude is ready in shop.' }];
  page.net.agents = [{ pane_id: 'm:new', state: 'idle' }];
  await Promise.all([tap(), tap()]);
  assert.deepEqual(page.sentTo().map((s) => s.slice(0, 3)), Array(3).fill(['POST', 'agents/reopen', { id: 'a-1' }]));
  const keys = page.net.sent.map((s) => s[3]);
  assert.deepEqual([keys[0] === keys[1], keys[1] === keys[2]], [false, true]);
  assert.equal(location.hash, '#agent/m%3Anew');
});

// Catches: an offer on a computer that has none, conversations read before anyone asks, a failure that
// stays, and one that can still be opened a second time.
test('earlier conversations: read when the fold opens, and one goes on as Open again', async (t) => {
  const page = await inSpaces(t);
  const { net, els } = page, rest = () => els.rest.innerHTML;
  assert.doesNotMatch(rest(), /Earlier/);
  page.state.features = ['agent-earlier'];
  page.look();
  await page.settled();
  net.at = { '/api/agents/earlier': null };
  const unfold = () => els['app-main'].on.click({ target: { closest: (s) => (s === 'summary[data-space]' ? { dataset: { space: 'earlier' } } : null) } });
  assert.match(rest(), /data-space="earlier"><b class="grow">Earlier conversations.*Reading/);
  assert.equal(net.asked, undefined);
  unfold();
  await page.settled();
  assert.match(rest(), /could not be read.*<button[^>]* data-space="earlier">Try again/);
  net.at = { '/api/agents/earlier': { earlier_agents: [{ id: 'e-1', kind: 'codex', name: 'Mend the moon', cwd: '/r/shop', ended_at: '2026-12-01T10:00:00Z' }] } };
  await page.press({ space: 'earlier' });
  assert.match(rest(), /Mend the moon.*Codex, shop.*data-space="reopen" data-id="e-1"/);
  net.answer = [200, { ok: true, pane_id: 'm:new', spoken: 'Codex is ready in shop.' }];
  await page.press({ space: 'reopen', id: 'e-1' });
  assert.deepEqual(page.sentTo(), [['POST', 'agents/reopen', { id: 'e-1' }]]);
  assert.doesNotMatch(rest(), /Mend the moon/);
});

// Catches: an agent that never started was shown as closed, and the reason went away after some seconds.
test('an agent that did not start: its page keeps the reason and says what to do, until it runs after all', async (t) => {
  const page = await inSpaces(t);
  const shows = () => [page.els['agent-title'].textContent, page.els['agent-latest'].innerHTML];
  await page.press({ space: 'agent' });
  page.pick('s:w1');
  page.els['space-kind'].value = 'claude';
  page.net.answer = [502, { error: 'claude did not start in shop: <timeout>', pane_id: 'm:shell', reason: 'timeout' }];
  await page.submit();
  const [title, text] = shows();
  assert.equal(title, 'Did not start');
  assert.match(text, /Claude did not start in shop: &lt;timeout&gt;.*Look in its terminal on .*if it is still open/);
  assert.doesNotMatch(text, /ended|was closed/);
  assert.match(page.els.error.textContent, /^Claude did not start in shop/);
  page.els['text-input'].value = 'go on';
  page.els['btn-text'].on.click();
  await page.settled();
  assert.equal(page.els.error.textContent, 'Not sent. This agent did not start.');
  const at = async (agents) => { page.net.agents = agents; page.look(); await page.settled(); };
  await page.press({ go: 'now' });
  await at([{ pane_id: 'm:shell', alias: 'late', state: 'working' }]);
  await at([]);
  await page.press({ go: 'agent/m%3Ashell' });
  assert.match(shows().join(), /^Agent closed,.*has ended or was closed/); // now it did
});

test('without an agent program on the computer it says what to install', async (t) => {
  const page = await inSpaces(t, { kinds: [] });
  await page.press({ space: 'agent' });
  page.pick('s:w1');
  await page.submit();
  assert.match(page.out(), /No agent to start was found/);
  assert.equal(page.net.sent, undefined);
});

test('spaces: back leads from one to all, and closing it asks first and not under a second tap', async (t) => {
  const page = await inSpaces(t);
  await page.press({ go: 'spaces' });
  assert.match(page.body(), /shop.*1 agent, on main.*notes.*No agents/);
  await page.press({ go: 'spaces/w1' });
  assert.deepEqual([page.els['spaces-title'].textContent, history.state.up], ['shop', 'spaces']);
  await page.press({ go: 'agent/m%3Apay' });
  history.back();
  assert.equal(location.hash, '#spaces/w1');
  await page.press({ space: 'close' });
  assert.match(page.els['space-ask-text'].textContent, /stops pay/);
  await page.submit(100);
  await page.submit(1000, 'space-no');
  assert.equal(page.net.sent, undefined);
  await page.submit();
  assert.deepEqual([page.sentTo(), location.hash], [[['POST', 'spaces/w1/close', {}]], '#spaces']);
});

test('a space with a busy agent is not closed; a worktree with changes is removed only after a second yes', async (t) => {
  const page = await inSpaces(t);
  await page.press({ go: 'spaces/w1' });
  const [shop] = page.net.got.spaces;
  shop.worktree = true;
  shop.agents[0].state = 'working';
  page.net.agents = [{ pane_id: 'm:pay', state: 'working' }]; // a turn: the spaces are read again
  page.look();
  await page.settled();
  await page.press({ space: 'close' });
  assert.match(page.els.error.textContent, /First stop or answer pay\. Then you can close shop/);
  assert.notEqual(page.els['space-ask'].open, true);
  shop.agents[0].state = 'idle';
  page.net.agents = [];
  page.look();
  await page.settled();
  await page.press({ space: 'remove' });
  assert.match(page.els['space-ask-text'].textContent, /stops pay.*folder is deleted/);
  page.net.answer = [409, { error: 'uncommitted changes: shop has 1 file', reason: 'dirty' }];
  await page.submit();
  assert.match(page.out(), /They would be lost/);
  await page.submit(0, 'space-yes', performance.now()); // the second tap of a double tap
  page.net.answer = [200, { ok: true }];
  await page.submit(0, 'space-yes', performance.now() + 1000);
  assert.deepEqual(page.sentTo(), [['POST', 'spaces/w1/worktree/remove', {}], ['POST', 'spaces/w1/worktree/remove', { force: true }]]);
});

test('changes that are not committed are deleted only right after the page said so', async (t) => {
  const page = await inSpaces(t);
  page.net.got.spaces[0].worktree = true;
  await page.press({ go: 'spaces/w1' });
  await page.press({ space: 'remove' });
  const busy = [409, { error: 'an agent is busy there: pay is still working', reason: 'busy' }];
  const dirty = [409, { error: 'uncommitted changes: shop has 1 file', reason: 'dirty' }];
  const { space } = page.net;
  let later = performance.now();
  for (const [answer, said, button] of [[busy, /">Pay is still working/, 'Remove it'], [dirty, /They would be lost/, 'Remove it anyway'], [busy, /Pay is still working/, 'Remove it'], [dirty, /They would be lost/, 'Remove it anyway'], [null, /did not answer/, 'Remove it'], [dirty, /They would be lost/, 'Remove it anyway']]) {
    page.net.answer = answer;
    page.net.space = answer ? space : async (url, method, reply) => { if (method) throw new Error('lost'); return space(url, method, reply); };
    await page.submit(0, 'space-yes', later += 1000);
    assert.match(page.out(), said);
    assert.equal(page.els['space-yes'].textContent, button);
  }
  assert.deepEqual(page.sentTo().map((s) => Boolean(s[2].force)), [false, false, true, false, true, false]);
});

test('on herdr-core a space offers only what works there', async (t) => {
  const page = await inSpaces(t);
  page.net.got.spaces[0].worktree = true;
  page.net.app = { herdr_backend: 'hc' };
  page.look();
  await page.settled();
  await page.press({ go: 'spaces/w1' });
  assert.deepEqual([...page.body().matchAll(/data-space="(\w+)"/g)].map((m) => m[1]), ['agent']);
  assert.doesNotMatch(page.body(), /Commands|Worktrees/);
  await page.press({ space: 'agent' });
  page.pick('/');
  assert.equal(page.els['space-branch-row'].hidden, true);
});

test('a space that is a worktree offers no new branch and opens no other worktree: herdr does both only from the main one', async (t) => {
  const page = await inSpaces(t);
  const { space, got } = page.net;
  got.spaces[1] = { ...got.spaces[1], git: true, worktree: true };
  page.net.space = (url, method, reply) => (url.endsWith('/worktrees') ? reply(200, { worktrees: [{ path: '/r/fix', branch: 'fix' }] }) : space(url, method, reply));
  for (const [id, may] of [['w1', true], ['w2', false]]) {
    await page.press({ go: 'spaces/' + id });
    assert.match(page.body(), /<b class="cut">fix</);
    assert.equal(/data-space="open"/.test(page.body()), may);
    await page.press({ space: 'agent' });
    assert.equal(page.els['space-branch-row'].hidden, !may);
  }
});

test('commands run, are saved and deleted; a refusal is said', async (t) => {
  const page = await inSpaces(t);
  await page.press({ go: 'spaces/w1' });
  await page.press({ space: 'start', cid: 'c1' });
  assert.match(page.els.error.textContent, /Test runs in a new tab/);
  await page.press({ space: 'save' });
  assert.equal(page.els['space-name'].maxLength, 40);
  page.els['space-name'].value = 'Lint';
  await page.submit();
  assert.match(page.out(), /Write the command/);
  page.els['space-line'].value = 'make lint';
  await page.submit();
  await page.press({ space: 'forget', cid: 'c1' });
  await page.submit();
  page.net.answer = [403, { error: 'running commands is off on this computer' }];
  await page.press({ space: 'start', cid: 'c1' });
  assert.match(page.els.error.textContent, /^Running commands is off/);
  assert.deepEqual(page.sentTo().slice(0, 3), [['POST', 'spaces/w1/commands/c1/run', {}], ['POST', 'spaces/w1/commands', { name: 'Lint', command: 'make lint' }], ['DELETE', 'spaces/w1/commands/c1', undefined]]);
});

test('spaces that could not be read say so, and Try again reads them', async (t) => {
  const page = await inSpaces(t);
  const { got } = page.net;
  page.net.got = null;
  await page.press({ go: 'spaces' });
  assert.match(page.body(), /could not be read.*Try again/);
  page.net.got = got;
  await page.press({ space: 'again' });
  assert.match(page.body(), /notes/);
});

// The agent's folder: two changed files, and docs/a.md.
const PAY = '/api/agents/m%3Apay';
const FOLDER = () => ({
  [PAY + '/changes']: { repo: true, root: '/r/shop', files: [{ path: 'docs/a.md', added: 2, deleted: 0 }, { path: 'b.js', added: 1, deleted: 1 }] },
  [PAY + '/changes/docs/a.md']: { path: 'docs/a.md', status: 'modified', added: 2, deleted: 0, diff: '@@ -1 +1 @@\n+first' },
  [PAY + '/files?path=']: { entries: [{ kind: 'dir', name: 'docs', path: 'docs' }] },
  [PAY + '/files?path=docs']: { entries: [{ kind: 'file', name: 'a.md', path: 'docs/a.md', size: 5 }] },
  [PAY + '/files/docs/a.md']: { path: 'docs/a.md', kind: 'text', text: '# Hello', size: 7 },
});
async function inFolder(t, more = {}, agent = {}) {
  const page = await agentPage(t, { cwd: '/r/shop', ...agent }, more);
  page.net.at = FOLDER();
  page.go = async (dataset) => { page.click(dataset); await page.settled(); };
  page.shows = () => page.els['files-body'].innerHTML;
  return page;
}
const AT = 'agent/m%3Apay';

// What a person does with the dialogs of comments.js; line: which one of the diff.
async function comment(page, line, words, how = 'save') {
  page.els['files-body'].on.click({ target: { closest: (s) => ({ '[data-line]': { dataset: { line } }, button: {} })[s] } });
  page.els['comment-words'].value = words;
  page.els['comment-ask'].returnValue = how;
  page.els['comment-ask'].close();
  await page.settled();
}
async function sendComments(page) {
  page.els['comments-open'].on.click({});
  page.els['comments-dialog'].returnValue = 'send';
  page.els['comments-dialog'].close();
  await page.settled();
}

test('comments on a diff go to the agent as one message; they stay when it does not go, when the page is left, and when their line is gone', async (t) => {
  const page = await inFolder(t);
  const bar = () => (page.els['comments-open'].hidden ? '' : page.els['comments-open'].textContent);
  page.net.at[PAY + '/changes/docs/a.md'].diff = '@@ -4,2 +4,2 @@\n-old\n+new\n same';
  await page.go({ tab: 'changes' });
  await page.go({ go: AT + '/changes/docs/a.md' });
  await comment(page, 1, 'Why new?');
  await comment(page, 0, 'Keep it.');
  await comment(page, 2, 'Not meant.');
  await comment(page, 2, '', 'delete');
  assert.match(page.shows(), /aria-label="Change the comment on deleted line 4"/);
  assert.match(page.shows(), /aria-label="Comment on line 5"/);
  page.net.at[PAY + '/changes/docs/a.md'] = { ...page.net.at[PAY + '/changes/docs/a.md'], diff: '@@ -4,2 +4,2 @@\n same' };
  await page.go({ files: 'again' });
  await page.go({ go: 'now' });
  await page.go({ go: AT + '/changes' });
  assert.equal(bar(), '2 comments');

  page.net.act = async () => ({ ok: false, status: 409, json: async () => ({ error: 'pay waits at a prompt' }) });
  await sendComments(page);
  assert.match(page.els.error.textContent, /Not sent\. pay waits/);
  assert.equal(bar(), '2 comments');

  page.net.act = null;
  page.els['comments-general'].value = 'Be brief.';
  page.els['comments-general'].on.input({});
  const before = page.net.acts.length;
  await sendComments(page);
  const sent = page.net.acts.slice(before).filter(([to]) => to.endsWith('/input'));
  assert.equal(sent.length, 1);
  assert.match(sent[0][1].text, /docs\/a\.md, old line 4 \(deleted\): old\nKeep it\.\n\ndocs\/a\.md, line 4: new\nWhy new\?\n\nIn general:\nBe brief\.$/);
  assert.equal(bar(), '');
});

test('a session that can only be looked at offers no comments', async (t) => {
  const page = await inFolder(t, {}, { view_only: true });
  await page.go({ tab: 'changes' });
  await page.go({ go: AT + '/changes/docs/a.md' });
  assert.match(page.shows(), /\+first/);
  assert.doesNotMatch(page.shows(), /data-line|[Cc]omment/);
});

test("an agent's changes: a file opens, and back leads up one step at a time", async (t) => {
  const page = await inFolder(t);
  await page.go({ tab: 'changes' });
  assert.match(page.shows(), /2 files changed, not committed.*docs\/a\.md/);
  assert.deepEqual(['agent-latest', 'agent-term', 'agent-files', 'files-search'].map((id) => page.els[id].hidden), [true, true, false, true]);
  await page.go({ go: AT + '/changes/docs/a.md' });
  assert.match(page.shows(), /\+first/);
  assert.equal(location.hash, '#' + AT + '/changes/docs/a.md');
  history.back();
  assert.match(page.shows(), /2 files changed/); // at once, without reading
  await page.go({ go: AT + '/changes/docs/a.md' });
  await page.go({ go: AT + '/file/docs/a.md' });
  history.back();
  assert.match(page.shows(), /\+first/);
  await page.go({ go: AT + '/changes' });
  assert.deepEqual(history.state.trail, ['now', AT]); // it went back, not on
  history.back();
  assert.deepEqual([location.hash, page.els['agent-chat'].hidden, page.els['agent-files'].hidden], ['#' + AT, false, true]);
  await page.go({ go: 'now' });
  assert.deepEqual([location.hash, history.state], ['', null]);
});

test('after Forward a link still opens its own page, also when the one before is another now', async (t) => {
  const page = await inFolder(t);
  await page.go({ tab: 'changes' });
  await page.go({ go: AT + '/changes/docs/a.md' });
  history.back();
  await page.go({ tab: 'files' }); // in the place of Changes
  history.forward();
  assert.equal(location.hash, '#' + AT + '/changes/docs/a.md');
  await page.go({ go: AT + '/changes' });
  assert.equal(location.hash, '#' + AT + '/changes');
  assert.match(page.shows(), /2 files changed/);
});

test('a reload keeps the file that is open, and Files leads up to its folder', async (t) => {
  const page = await inFolder(t, { hash: '#' + AT + '/file/docs/a.md' });
  history.replaceState(null, '', '#' + AT + '/file/docs/a.md');
  window.on.popstate({});
  await page.settled();
  assert.match(page.shows(), /<h3>Hello<\/h3>/);
  await page.go({ files: 'raw' });
  assert.match(page.shows(), /<span># Hello<\/span>/);
  await page.go({ go: AT + '/files/docs' });
  assert.match(page.shows(), /a\.md.*5 B/);
  assert.equal(page.els['files-search'].hidden, false);
});

test('from a folder higher up, back does not lead down again', async (t) => {
  const page = await inFolder(t);
  await page.go({ tab: 'files' });
  for (const to of ['/files/docs', '/files/docs/in', '/file/docs/in/x.md', '/files/docs']) await page.go({ go: AT + to }); // the last is a step of the way up
  assert.deepEqual([location.hash, history.state.trail], ['#' + AT + '/files/docs', ['now', AT, AT + '/files']]);
  for (const to of ['/files/up/down', '/file/up/down/x.md', '/files/up']) await page.go({ go: AT + to }); // here it was never opened
  assert.deepEqual([location.hash, history.state.trail.filter((x) => x.includes('/up'))], ['#' + AT + '/files/up', []]);
  history.back();
  assert.doesNotMatch(location.hash, /up/);
});

test('back leads to the line that was read, and the next file shows formatted again', async (t) => {
  const page = await inFolder(t);
  page.net.at[PAY + '/files/b.md'] = { path: 'b.md', kind: 'text', text: '# Bye', size: 5 };
  const box = page.els['agent-files'];
  await page.go({ tab: 'files' });
  box.scrollTop = 500;
  await page.go({ go: AT + '/file/docs/a.md' });
  assert.equal(box.scrollTop, 0);
  await page.go({ files: 'raw' });
  history.back();
  assert.equal(box.scrollTop, 500);
  await page.go({ go: AT + '/file/b.md' });
  assert.match(page.shows(), /<h3>Bye/);
});

test('words reach the agent from Changes also when it was opened from the terminal; its keys do not', async (t) => {
  const page = await inFolder(t);
  page.net.screen = { text: 'x', hash: '1' };
  await page.go({ tab: 'term' });
  await page.go({ tab: 'changes' });
  assert.equal(page.els['agent-keys'].hidden, true);
  const reads = page.calls.length;
  page.net.tick();
  assert.equal(page.calls.length, reads); // nobody looks at the terminal
  page.click({ key: 'enter' });
  page.type('go on');
  await page.settled();
  assert.deepEqual(page.net.acts.filter((a) => /input/.test(a[0])).map((a) => a[1]), [{ text: 'go on' }]);
  await page.go({ tab: 'term' });
  assert.deepEqual([page.els['agent-term'].hidden, page.els['agent-files'].hidden, location.hash], [false, true, '#' + AT]);
});

test('a late list of one folder is not shown for the next, nor for the next agent', async (t) => {
  const page = await inFolder(t);
  await page.go({ tab: 'files' });
  page.net.at = null; // what is asked now is answered when the test says so
  page.net.slow = [];
  page.net.files = [];
  await page.go({ go: AT + '/files/docs' });
  assert.match(page.shows(), /Reading/);
  await page.go({ agent: 'm:docs' });
  await page.go({ tab: 'files' });
  page.net.slow.shift()();
  await page.settled();
  assert.match(page.shows(), /Reading/);
});

test('the search asks for the name that was typed, says what it found, and ends in another folder', async (t) => {
  const page = await inFolder(t);
  await page.go({ tab: 'files' });
  const find = PAY + '/files?path=&q=a%20b';
  page.net.at[find] = { entries: [{ kind: 'file', name: 'a b', path: 'x/a b', size: 1 }] };
  page.els['files-search'].value = 'a';
  page.els['files-search'].on.input();
  page.els['files-search'].value = 'a b ';
  page.els['files-search'].on.input();
  await page.settled();
  assert.deepEqual(page.net.asked.filter((u) => u.includes('&q=')), [find]);
  assert.match(page.shows(), /x\/a b/);
  assert.match(page.els.news.textContent, /1 found/);
  await page.go({ go: AT + '/files/docs' });
  assert.deepEqual([page.els['files-search'].value, /a\.md/.test(page.shows())], ['', true]);
});

test('what could not be read says why, and Try again reads it again; a new turn does too', async (t) => {
  const page = await inFolder(t);
  page.net.at[PAY + '/changes'] = null;
  await page.go({ tab: 'changes' });
  assert.match(page.shows(), /not there any more.*Try again/);
  page.net.at = FOLDER();
  await page.go({ files: 'again' });
  assert.match(page.shows(), /2 files changed/);
  page.net.at[PAY + '/changes'] = { repo: true, files: [{ path: 'b.js', added: 1, deleted: 1 }] };
  page.net.agents[0].state_since = '2026-01-02T08:00:00Z';
  page.look();
  await page.settled();
  assert.match(page.shows(), /1 file changed/);
});

test('a link to a folder opens the folder', async (t) => {
  const page = await inFolder(t);
  const usual = fetch;
  globalThis.fetch = async (url, init) => (url === PAY + '/files/docs' ? { ok: false, status: 403, json: async () => ({ reason: 'not_file' }) } : usual(url, init));
  await page.go({ go: AT + '/file/docs' });
  assert.match(page.shows(), /a\.md/);
});

test('a folder found by the search opens with all that is in it', async (t) => {
  const page = await inFolder(t);
  await page.go({ tab: 'files' });
  page.net.at[PAY + '/files?path=&q=lin'] = { entries: [{ kind: 'link', name: 'link', path: 'link' }] };
  page.net.at[PAY + '/files?path=link'] = page.net.at[PAY + '/files?path=docs'];
  page.net.at[PAY + '/files?path=link&q=lin'] = { entries: [] };
  page.els['files-search'].value = 'lin';
  page.els['files-search'].on.input();
  await page.settled();
  const usual = fetch;
  globalThis.fetch = async (url, init) => (url === PAY + '/files/link' ? { ok: false, status: 403, json: async () => ({ reason: 'not_file' }) } : usual(url, init));
  await page.go({ go: AT + '/file/link' });
  assert.match(page.shows(), /a\.md/);
});

test('an address with steps up in it asks the computer for nothing', async (t) => {
  const page = await inFolder(t);
  for (const where of ['/file/../../state', '/file/docs/%2e%2e/%2E%2e', '/changes/./x', '/files/..']) {
    const before = page.calls.length;
    await page.go({ go: AT + where });
    assert.match(page.shows(), /leads out of the folder/, where);
    assert.deepEqual(page.calls.slice(before), [], where);
  }
});

test('no answer, and a picture that does not come, are said and can be tried again', async (t) => {
  const page = await inFolder(t);
  const usual = fetch;
  globalThis.fetch = async (url, init) => { if (url === PAY + '/changes') throw new Error('lost'); return usual(url, init); };
  await page.go({ tab: 'changes' });
  assert.match(page.shows(), /did not answer.*Try again/);
  globalThis.fetch = usual;
  await page.go({ files: 'again' });
  assert.match(page.shows(), /2 files changed/);
  page.net.at[PAY + '/files/logo.png'] = { path: 'logo.png', kind: 'image', size: 9, modified: 'm1' };
  await page.go({ go: AT + '/file/logo.png' });
  assert.match(page.shows(), /<img /);
  page.els['files-body'].on.error({ target: { tagName: 'IMG' } });
  assert.match(page.shows(), /cannot be shown.*Try again/);
  await page.go({ files: 'again' });
  assert.match(page.shows(), /<img /);
});

test('while the computer is away what was read stays, and it is read again when it is back', async (t) => {
  const page = await inFolder(t);
  const away = async () => { page.net.hangs = true; page.look(); await page.settled(); page.waits.forEach((over) => over()); await page.settled(); };
  await page.go({ tab: 'changes' });
  await away();
  assert.match(page.shows(), /2 files changed/);
  page.net.hangs = false;
  page.net.at[PAY + '/changes'] = { repo: true, files: [{ path: 'b.js', added: 1, deleted: 1 }] };
  page.look();
  await page.settled();
  assert.match(page.shows(), /1 file changed/);
  await away();
  await page.go({ tab: 'files' });
  assert.match(page.shows(), /does not answer/);
});

test("a changed file opens where the agent's own folder is, and the keyboard goes to its name", async (t) => {
  const page = await inFolder(t, {}, { cwd: '/r/shop/docs' });
  let focused = 0;
  page.els['files-body'].querySelector = (s) => (s === '.name' ? { focus: () => { focused++; } } : null);
  await page.go({ tab: 'changes' });
  assert.equal(focused, 0); // it stays on the tab
  await page.go({ go: AT + '/changes/docs/a.md' });
  assert.equal(focused, 1);
  assert.match(page.shows(), /data-go="agent\/m%3Apay\/file\/a\.md"/);
});

test("an agent's Chat tab reads its conversation only while it shows, and has the words just sent until they fail", async (t) => {
  const page = await inFolder(t, { questions: 1 }), hidden = (...ids) => ids.map((id) => page.els[id].hidden);
  page.asked[0].pane_id = 'm:pay';
  page.net.at[PAY + '/chat'] = { rev: 'r1', items: [{ id: '7.0', line: 7, kind: 'assistant', text: 'It is **fixed**.' }] };
  const reads = () => (page.net.asked || []).filter((u) => u.includes('/chat')), rows = () => page.els['agent-chat-rows'].kids.map((k) => k.innerHTML);
  await page.go({ tab: 'latest' });
  page.net.tick();
  await page.settled();
  assert.deepEqual([hidden('agent-latest', 'agent-chat', 'tab-chat'), reads()], [[false, true, false], []]);
  await page.go({ tab: 'chat' });
  page.net.tick();
  await page.settled();
  assert.deepEqual([hidden('agent-latest', 'agent-term', 'agent-chat'), reads()], [[true, true, false], [PAY + '/chat']]);
  assert.match(rows().join(), /It is <strong>fixed/);
  page.look();
  await page.settled();
  assert.match(card(page), /Release/); // its question can be answered here too
  let refuse;
  page.net.act = () => new Promise((resolve) => { refuse = () => resolve({ ok: false, status: 409, json: async () => ({ error: 'payments waits at a prompt.' }) }); });
  page.type('add retries');
  assert.match(rows()[1], /add retries.*Sending/);
  assert.match(rows()[2], /Working/);
  await page.settled();
  refuse();
  await page.settled();
  assert.deepEqual([/add retries/.test(rows().join()), page.els['text-input'].value], [false, 'add retries']);
  await page.go({ tab: 'changes' });
  assert.deepEqual(hidden('agent-chat', 'agent-files'), [true, false]);
  await page.go({ tab: 'chat' });
  page.state.features = ['files']; // a computer that does not have it
  page.look();
  await page.settled();
  assert.deepEqual(hidden('agent-latest', 'agent-chat', 'tab-chat'), [false, true, true]);
});

// Catches: the large picture's dialog not in the page, or not wired to the chat it was opened from.
test('a picture of the chat opens large and goes on to the next one, and Done forgets it', async (t) => {
  const page = await inFolder(t), html = await readFile(new URL('./index.html', import.meta.url), 'utf8');
  for (const id of ['chat-picture-prev', 'chat-picture-next']) assert.match(html, new RegExp('<button type="button" id="' + id + '" [^>]*aria-label="[^"]+"'));
  page.net.at[PAY + '/chat'] = { rev: 'r1', items: [{ id: '7.0', line: 7, kind: 'assistant', text: 'Two', images: [{ ref: '7.0', name: 'a.png' }, { ref: '7.1', name: 'b.png' }] }] };
  await page.go({ tab: 'chat' });
  page.net.tick();
  await page.settled();
  const button = { dataset: { chat: 'picture', ref: '7.0' }, closest: () => null, querySelector: () => ({ alt: 'a.png', src: '/a' }) };
  page.els['app-main'].on.click({ target: { closest: (s) => (s === 'button' ? button : null) } });
  const dialog = page.els['chat-picture'], img = page.els['chat-picture-img'];
  assert.deepEqual([dialog.open, img.src], [true, '/a']);
  dialog.on.keydown({ key: 'ArrowRight', preventDefault() {} });
  assert.deepEqual([img.src, page.els['chat-picture-title'].textContent], [PAY + '/chat/image?ref=7.1', 'b.png']);
  page.els['chat-picture-prev'].on.click({});
  assert.equal(img.src, PAY + '/chat/image?ref=7.0');
  dialog.close();
  dialog.on.keydown({ key: 'ArrowRight', preventDefault() {} });
  assert.equal(img.src, PAY + '/chat/image?ref=7.0');
});

// Which of the three shows.
const tabOf = (page) => ['latest', 'chat', 'term'].filter((x) => !page.els['agent-' + x].hidden).join();
const NO_CHAT = { ok: false, status: 404, json: async () => ({ error: 'Sheepdog cannot read what this agent says.', reason: 'unsupported_kind' }) };
// An agent that was just opened, and a clock. answer: what the computer says about its chat.
async function opened(t, answer, agent) {
  const clock = { now: 1e12 };
  t.mock.method(Date, 'now', () => clock.now);
  const page = await agentPage(t, agent), usual = fetch;
  page.answer = answer;
  page.reads = 0;
  page.net.screen = { text: 'Which one?', hash: 'h1' };
  globalThis.fetch = async (url, init) => (url === PAY + '/chat' ? (page.reads++, page.answer()) : usual(url, init));
  page.wait = async (ms) => { clock.now += ms; page.net.tick(); await page.settled(); };
  return page;
}
const chatHas = (...items) => ({ ok: true, status: 200, json: async () => ({ rev: 'r', items }) });
const lostAnswer = () => { throw new Error('lost'); };

// Catches: an agent opened on Latest although it has a chat, or an empty chat was taken for none.
test('an agent opens on its chat, also an empty one; from a computer without chats on Latest', async (t) => {
  const page = await opened(t, () => chatHas());
  assert.equal(tabOf(page), 'chat');
  await page.wait(0);
  await page.wait(4000);
  assert.deepEqual([page.reads, tabOf(page)], [2, 'chat']);
  page.click({ go: 'now' });
  page.state.features = ['files'];
  page.open();
  assert.equal(tabOf(page), 'latest');
});

// Catches: an agent without a chat opened on an error; and the page went back to the chat under the reader.
test('an agent without a chat goes to its terminal by itself, once; opened again it decides anew', async (t) => {
  const page = await opened(t, () => NO_CHAT);
  await page.wait(0);
  assert.equal(tabOf(page), 'term');
  await page.wait(0);
  assert.match(page.els['agent-term'].innerHTML, /Which one/);
  page.answer = () => chatHas();
  await page.wait(60_000);
  page.look();
  await page.settled();
  assert.deepEqual([page.reads, tabOf(page)], [1, 'term']);
  page.click({ go: 'now' });
  page.open();
  await page.wait(0);
  assert.equal(tabOf(page), 'chat');
});

// Catches: one lost answer flipped the page, or a dead chat stayed for ever; and a chat that was read was left.
test('one lost answer does not end the chat, two do, unless it was read before', async (t) => {
  const page = await opened(t, lostAnswer);
  await page.wait(0);
  assert.equal(tabOf(page), 'chat');
  await page.wait(4000);
  assert.deepEqual([page.reads, tabOf(page)], [2, 'term']);
  page.click({ go: 'now' });
  page.answer = () => chatHas();
  page.open();
  await page.wait(0);
  for (const answer of [lostAnswer, lostAnswer, () => NO_CHAT]) { page.answer = answer; await page.wait(30_000); }
  assert.deepEqual([page.reads, tabOf(page)], [6, 'chat']);
});

// Catches: the page took the user away from the tab they had pressed.
test('after the user pressed a tab the page moves none, and Chat says why there is none', async (t) => {
  for (const [tab, shows] of [['chat', 'chat'], ['latest', 'latest'], ['changes', '']]) {
    let refuse;
    const page = await opened(t, () => new Promise((resolve) => { refuse = () => resolve(NO_CHAT); }));
    await page.wait(0);
    page.click({ tab });
    refuse();
    await page.settled();
    assert.equal(tabOf(page), shows, tab);
    if (tab === 'chat') assert.match(page.els['agent-chat-rows'].kids.map((k) => k.innerHTML).join(), /cannot read what this agent says.*data-tab="term"/);
    t.mock.restoreAll();
  }
});

// Catches: words sent from the chat were refused because the page itself had gone to a terminal not yet in sight.
test('the move to the terminal loses no words, neither sent nor begun, and keeps the keyboard in the page', async (t) => {
  let refuse;
  const page = await opened(t, () => new Promise((resolve) => { refuse = () => resolve(NO_CHAT); }));
  const free = [], input = page.els['text-input'], sent = () => page.net.acts.filter((a) => /input/.test(a[0])).map((a) => a[1].text);
  page.net.act = () => new Promise((resolve) => { free.push(() => resolve({ ok: true, status: 200, json: async () => ({}) })); });
  await page.wait(0);
  page.type('first');
  page.type('second');
  input.value = 'begun';
  refuse();
  await page.settled();
  assert.equal(tabOf(page), 'chat');
  const { doc } = page, button = { closest: (s) => s === '[hidden]' && page.els['agent-chat'].hidden };
  page.els['agent-chat'].contains = (e) => e === button;
  for (const id of ['tab-term', 'btn-mute', 'call-act', 'btn-stop', 'btn-connect', 'btn-text']) Object.assign(doc.getElementById(id), { closest: () => null, focus() { doc.activeElement = this; } });
  doc.activeElement = button; // the keyboard is on it
  for (let i = 0; i < 2; i++) { free.pop()(); await page.settled(); }
  assert.deepEqual([sent(), input.value, tabOf(page), doc.activeElement === page.els['tab-term']], [['first', 'second'], 'begun', 'term', true]);
});

test('an agent that is gone says so and gets nothing more', async (t) => {
  const page = await agentPage(t);
  page.net.agents = [];
  page.look();
  await page.settled();
  assert.match(page.els['agent-latest'].innerHTML, /ended or was closed/);
  page.els['text-input'].value = 'hello';
  page.els['text-input'].on.keydown({ key: 'Enter', preventDefault() {} });
  await page.settled();
  assert.match(page.els.error.textContent, /has ended/);
  assert.equal((page.net.acts || []).filter((a) => /input/.test(a[0])).length, 0);
  assert.deepEqual([page.els['text-input'].value, page.els['btn-text'].disabled], ['hello', true]);
});

test('words kept over a reload stay with the agent they were begun for', async (t) => {
  const draft = JSON.stringify({ draft: 'for payments', at: Date.now() });
  const page = await boot(t, HERE, { questions: 0, hash: '#agent/m%3Apay', kept: { 'sheepdog.voice.reload': draft } });
  assert.equal(page.els['text-input'].value, 'for payments');
  page.click({ go: 'now' });
  assert.equal(page.els['text-input'].value, '');
});

for (const waits of [{ state: 'blocked' }, { state: 'done', last_block: { unread: true } }]) {
  test('an agent that waits for something only its terminal can answer opens there: ' + waits.state, async (t) => {
    const page = await agentPage(t, waits);
    assert.equal(tabOf(page), 'term');
  });
}

test('an agent at an unread screen says what to do there, with a question and without', async (t) => {
  const page = await agentPage(t, { state: 'done', attention: { group: 'needs_you' }, last_block: { unread: true, question: 'a question Sheepdog cannot answer' } });
  assert.equal(page.els['agent-state'].textContent, 'Needs you');
  assert.match(page.els['agent-unread'].innerHTML, /Answer in its terminal: a question Sheepdog cannot answer/);
  page.net.agents[0].last_block = { unread: true, question: '', answered: true };
  page.look();
  await page.settled();
  assert.match(page.els['agent-unread'].innerHTML, /read this screen\. Look at its terminal/);
});

test('a page that is loaded on an agent waits for the list before it picks Chat or Terminal', async (t) => {
  const page = await boot(t, HERE, { questions: 0, hash: '#agent/m%3Apay' });
  page.net.agents = [{ pane_id: 'm:pay', alias: 'payments', state: 'blocked' }];
  page.look();
  await page.settled();
  assert.equal(page.els['agent-term'].hidden, false);
});

test('closing an agent asks first, and then the list is back', async (t) => {
  const page = await agentPage(t);
  page.net.acts = [];
  const ask = page.els['agent-ask'];
  const closed = () => page.net.acts.filter((a) => /close/.test(a[0])).length;
  page.click({ act: 'close' });
  assert.match(page.els['agent-ask-text'].textContent, /can't be undone/);
  ask.open = true;
  page.asked.push({ id: 'fask-9', kind: 'answer_prompt', pane_id: 'm:pay', question: 'Go?', options: [{ index: 1, label: 'Yes' }] });
  page.look();
  await page.settled();
  page.press('1'); // a number behind the dialog answers nothing
  await page.settled();
  assert.deepEqual(page.answers, []);
  ask.open = false;
  ask.on.close();
  await page.settled();
  assert.deepEqual([closed(), page.els['app-main'].dataset.v], [0, 'agent']);
  page.click({ act: 'close' });
  ask.returnValue = 'yes';
  page.open('m:docs'); // it still means the agent it named
  ask.on.close();
  await page.settled();
  assert.deepEqual(page.net.acts.at(-1).slice(0, 1).concat(page.els['app-main'].dataset.v), ['m:pay/close', 'agent']);
  page.open();
  page.click({ act: 'close' });
  ask.returnValue = 'yes';
  ask.on.close();
  await page.settled();
  assert.deepEqual([closed(), page.els['app-main'].dataset.v], [2, 'now']);
});

test('what an agent finished is marked as seen once, and stays unread when the user says so', async (t) => {
  const page = await agentPage(t, { state: 'done', attention: { group: 'done', unread: true, turn: 7, seen: 6 } });
  const marks = () => page.net.acts.filter((a) => /seen/.test(a[0])).map((a) => a[1]);
  page.look();
  await page.settled();
  assert.deepEqual(marks(), [{ turn: 7 }]);
  page.click({ act: 'unread' });
  await page.settled();
  page.look();
  await page.settled();
  assert.deepEqual(marks(), [{ turn: 7 }, { unread: true }]);
  assert.equal(page.els['app-main'].dataset.v, 'now');
  page.open();
  assert.deepEqual(marks().at(-1), { turn: 7 }); // looked at again
  const mark = async (seen) => { page.net.agents[0].attention = { group: 'done', unread: seen < 7, turn: 7, seen }; page.look(); await page.settled(); };
  await mark(7);
  page.click({ go: 'now' });
  page.open();
  await mark(6); // another page says unread while this one shows it
  assert.equal(marks().length, 3);
});

test('a new pairing link in the tab that is open loads the page again; another address part does not', async (t) => {
  await boot(t, HERE);
  let loads = 0;
  location.reload = () => { loads++; };
  location.hash = '#settings';
  window.on.hashchange({});
  assert.equal(loads, 0);
  location.hash = '#pair=1&d=D1&e=ABCD-EFGH';
  window.on.hashchange({});
  assert.equal(loads, 1);
});

test('without a voice, Talk says so before it asks for the microphone, and sends only the computer itself to Setup', async (t) => {
  for (const [origin, voice, says] of [
    [HERE, { setup_needed: true }, /Add one at http:\/\/127\.0\.0\.1:7777\/setup/],
    ['https://192.168.1.20:7777', { setup_needed: true }, /no voice key yet\. Open Setup on your computer/],
    ['https://192.168.1.20:7777', { mode: 'off' }, /^The voice is off on your computer/],
  ]) await t.test(origin + JSON.stringify(voice), async (t) => {
    const page = await boot(t, origin, { questions: 0 });
    page.net.voice = voice;
    page.look();
    await page.settled();
    page.els['btn-connect'].on.click({});
    await page.settled();
    assert.match(page.els.error.textContent, says);
    assert.deepEqual([page.asks.length, page.state.userDisconnected], [0, true]);
  });
});

test('the field shows only while someone answers it: the orchestrator, or the agent whose page is open; Talk needs a voice', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.net.agents = [{ pane_id: 'p', alias: 'billing' }];
  for (const [voice, app, field, talk] of [
    [{}, {}, true, true],
    [{ mode: 'off', no_voice: true }, { brain: { provider: 'deepseek' } }, true, false],
    [{ mode: 'off', no_voice: true }, {}, false, false],
  ]) {
    page.net.voice = voice;
    page.net.app = app;
    page.look();
    await page.settled();
    assert.deepEqual([!page.els['app-main'].classList.contains('nobody'), !page.els['btn-connect'].hidden, !page.els['btn-hold'].hidden, !page.els['app-main'].classList.contains('voiceless')], [field, talk, talk, talk], JSON.stringify([voice, app]));
  }
  page.click({ agent: 'p' });
  assert.equal(page.els['app-main'].classList.contains('nobody'), false);
});

test('Now comes back where it was read, and another page starts at its top', async (t) => {
  const page = await inProject(t);
  const list = page.els.rest.parentElement = { scrollTop: 0 }, body = page.els['factory-body'];
  page.click({ go: 'now' });
  list.scrollTop = 320;
  body.scrollTop = 90;
  page.click({ go: 'factory' });
  list.scrollTop = 0; // Safari, for what is hidden
  assert.equal(body.scrollTop, 0);
  page.click({ go: 'now' });
  assert.equal(list.scrollTop, 320);
});

test('turned upright again the page is not left scrolled; the keyboard still moves it', async (t) => {
  const port = Object.assign(new EventTarget(), { height: 797, offsetTop: 47, scale: 1 }), scrolls = [];
  await boot(t, HERE, { port });
  Object.assign(window, { innerHeight: 797, scrollY: 47, scrollTo: (...a) => scrolls.push(a) });
  port.dispatchEvent(new Event('resize'));
  assert.deepEqual(scrolls, [[0, 0]]);
  port.height = 420; // the keyboard is up
  port.dispatchEvent(new Event('scroll'));
  assert.equal(scrolls.length, 1);
});

test('on a phone the Home Screen icon is in the page itself', async (t) => {
  const page = await boot(t, HERE, { touch: 5 });
  await page.settled();
  assert.equal(page.icon.href, 'data:image/png,the icon');
  const old = await boot(t, HERE, { touch: 5, iconOK: false }); // an error page is no icon
  await old.settled();
  assert.equal(old.icon.href, '/static/apple-touch-icon.png');
});

test('a long folder path is not cut before its name', async (t) => {
  const page = await inProject(t);
  page.net.projects = [{ ...page.net.projects[0], folder: '/Users/demo/some/long/code/notes' }];
  page.net.spaces = { folders: [{ path: '/Users/demo/some/long/code/shop', git: true }] };
  page.look();
  await page.settled();
  assert.match(page.els['factory-state'].textContent, /, code\/notes$/);
  page.act('start');
  await page.settled();
  assert.match(page.els['factory-folder'].innerHTML, /<option value="\/Users\/demo\/some\/long\/code\/shop">shop, in \/Users\/demo\/some\/long\/code</);
});

test('a voice key saved after a call failed for want of one: Talk works without a reload', async (t) => {
  const page = await inCall(t);
  page.says({ type: 'status', voice: 'closed', reason: 'setup_needed' });
  assert.match(page.els.error.textContent, /no voice key yet/);
  page.els['btn-connect'].on.click({}); // End
  await page.settled();
  page.look(); // the state has a voice that needs nothing
  await page.settled();
  page.els['btn-connect'].on.click({});
  await page.settled();
  assert.equal(page.asks.length, 1);
});

test('the Home Screen app without a pairing says how to get one, and takes a pasted link like an opened one', async (t) => {
  const page = await boot(t, 'https://192.168.1.20:7777', { questions: 0, saved: false, refuses: true, standalone: true });
  assert.deepEqual([page.els['auth-title'].textContent, page.els['auth-paste'].hidden], ['Pair this browser', false]);
  assert.match(page.els['auth-text'].textContent, /tap Copy the link for the Home Screen app/);
  const paste = (link) => { document.getElementById('auth-link').value = link; page.els['auth-paste'].onsubmit({ preventDefault() {} }); };
  paste('https://192.168.1.20:7777/voice#pair=1&d=OTHER&e=c0de');
  assert.match(page.els['auth-text'].textContent, /another computer/);
  assert.equal(location.hash, '');
  paste(' https://192.168.1.20:7777/voice#pair=1&d=D1&e=c0de\n');
  assert.equal(location.hash, '#pair=1&d=D1&e=c0de');
});

test('/voice says so when the browser does not open its storage, instead of Connecting for ever', { timeout: 10_000 }, async (t) => {
  const page = await boot(t, 'https://192.168.1.20:7777', { questions: 0, silent: true, refuses: true });
  assert.deepEqual([page.els['auth-title'].textContent, page.els['auth-reload'].hidden, page.els['auth-scan'].hidden], ['Reload this page', false, true]);
});

test('a session that ends while the storage does not open asks for a reload, not a scan', { timeout: 10_000 }, async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  Object.assign(page.net, { silent: true, refuses: true });
  page.look();
  await page.until(() => !page.els['auth-gate'].classList.contains('hidden'));
  assert.deepEqual([page.els['auth-title'].textContent, page.els['auth-reload'].hidden, page.els['auth-scan'].hidden], ['Reload this page', false, true]);
});

test('Safari copies the link it was opened with, for the Home Screen app; that app pairs itself at once', async (t) => {
  const hash = '#pair=1&d=D1&n=Mac&e=c0de', copied = [], ua = 'iPhone', kept = {};
  const page = await boot(t, 'https://192.168.1.20:7777', { questions: 0, saved: false, ua, touch: 5, hash, copied, kept });
  assert.equal(location.hash, ''); // a Home Screen icon keeps the address for ever
  await page.els['auth-copy'].onclick();
  assert.deepEqual(copied, ['https://192.168.1.20:7777/voice' + hash]);
  assert.equal(page.calls.includes('/api/devices/enroll'), false); // the code is still good
  const again = await boot(t, 'https://192.168.1.20:7777', { questions: 0, saved: false, ua, touch: 5, kept });
  assert.equal(again.els['auth-app']?.href, 'sheepdog://pair' + hash); // iOS loaded the page again: the same choice
  const app = await boot(t, 'https://192.168.1.20:7777', { questions: 0, saved: false, ua, touch: 5, hash, standalone: true });
  const enrolled = () => app.calls.includes('/api/devices/enroll');
  await app.until(() => enrolled() || app.els['auth-choice']?.classList.contains('hidden') === false); // making the key takes a while
  assert.equal(enrolled(), true);
});

test('a second pairing link in a paired browser says so, and makes no second device', async (t) => {
  const page = await boot(t, HERE, { questions: 0, hash: '#pair=1&d=D1&n=Studio&e=c0de' });
  const title = () => page.els['auth-title']?.textContent;
  await page.until(() => title() === 'Already paired' || title() === 'Could not pair');
  assert.match(page.els['auth-text'].textContent, /already paired with Studio\. .*run sheepdog pair --browser here/);
  assert.equal(page.calls.includes('/api/devices/enroll'), false);
});

test('a browser the computer removed enrolls again with a new pairing link', async (t) => {
  const page = await boot(t, HERE, { questions: 0, hash: '#pair=1&d=D1&n=Studio&e=c0de', refuses: true }); // a saved key, and device_revoked for it
  await page.until(() => ['Already paired', 'Could not pair'].includes(page.els['auth-title']?.textContent));
  assert.equal(page.calls.includes('/api/devices/enroll'), true);
});

test("Files and Changes of an agent name its computer only once a second computer is known", async (t) => {
  const page = await agentPage(t);
  page.state.host = 'Studio';
  const where = async (tab) => { page.click({ tab }); await page.settled(); return page.els['agent-where'].textContent; };
  for (const tab of ['files', 'changes']) assert.doesNotMatch(await where(tab), /Studio/, tab); // one computer
  page.net.agents[1].computer = 'Work Mac';
  page.look();
  await page.settled();
  for (const tab of ['files', 'changes']) assert.match(await where(tab), /^Studio/, tab);
  assert.doesNotMatch(await where('latest'), /Studio/);
  page.open('m:docs');
  for (const tab of ['files', 'changes']) assert.match(await where(tab), /^Work Mac/, tab);
});

// Something in the list, and plain words that a click left the keyboard on.
const inList = { tagName: 'BUTTON', closest: (s) => (s.includes('#rest') ? {} : null) };
const plain = { tagName: 'BODY', closest: () => null };

test('/ goes to the field, T presses Talk, and the arrows step through the list only from the list', async (t) => {
  const page = await boot(t, HERE, { questions: 0, wide: true });
  let focused = 0, talked = 0;
  page.els['text-input'].focus = () => focused++;
  page.els['btn-connect'].click = () => talked++;
  page.net.agents = [{ pane_id: 'm:docs', alias: 'docs', attention: { group: 'working' } }];
  page.look();
  await page.settled();
  page.press('/');
  page.press('t');
  assert.deepEqual([focused, talked], [1, 1]);
  page.press('ArrowDown', { target: plain }); // it scrolls what was clicked
  page.press('ArrowDown', { target: page.doc.body });
  assert.notEqual(page.els['app-main'].dataset.v, 'agent');
  page.press('ArrowDown', { target: inList });
  assert.equal(page.els['app-main'].dataset.v, 'agent');
  page.els['btn-connect'].hidden = true;
  page.press('t');
  assert.equal(talked, 1, 'no call starts where the button is not there');
});

test("T starts no call while an agent's Terminal tab has the page", async (t) => {
  const page = await agentPage(t, {}, { wide: true });
  let talked = 0;
  page.els['btn-connect'].hidden = false;
  page.els['btn-connect'].click = () => talked++;
  page.click({ tab: 'term' });
  page.press('t');
  assert.equal(talked, 0);
  page.click({ tab: 'latest' });
  page.press('t');
  assert.equal(talked, 1);
  page.click({ tab: 'term' });
  page.click({ go: 'now' }); // the tab is left with the page
  page.press('t');
  assert.equal(talked, 2);
});

test('on a narrow window the arrows are left alone', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.net.agents = [{ pane_id: 'm:docs', alias: 'docs', attention: { group: 'working' } }];
  page.look();
  await page.settled();
  page.press('ArrowDown', { target: inList });
  assert.notEqual(page.els['app-main'].dataset.v, 'agent');
});

test('the arrows get past two agents that ask, whose rows are drawn anew with the open one first', async (t) => {
  const page = await agentPage(t, {}, { wide: true, questions: 2 });
  Object.assign(page.asked[0], { pane_id: 'm:bill' });
  Object.assign(page.asked[1], { pane_id: 'm:auth' });
  page.net.agents = [['m:auth', 'auth'], ['m:bill', 'bill'], ['m:pay', 'payments'], ['m:docs', 'docs']]
    .map(([pane_id, alias]) => ({ pane_id, alias, state: 'working', attention: { group: 'working' } }));
  page.look();
  await page.settled();
  const openPane = () => (location.hash.startsWith('#agent/') ? decodeURIComponent(location.hash.slice(7)) : '');
  // As the page draws them: the questions first, the open agent's in front, then the working agents.
  page.els.rest.querySelectorAll = () => {
    const asking = openPane() === 'm:auth' ? ['m:auth', 'm:bill'] : ['m:bill', 'm:auth'];
    return [...asking.map((pane) => ({ dataset: { pane }, focus() {} })), ...['m:docs', 'm:pay'].map((agent) => ({ dataset: { agent }, focus() {} }))];
  };
  page.click({ go: 'now' });
  const seen = [];
  for (let i = 0; i < 5; i++) {
    page.press('ArrowDown', { target: { tagName: 'BUTTON', closest: (s) => (s.includes('#rest') ? {} : null) } });
    seen.push(openPane());
  }
  assert.deepEqual(seen, ['m:bill', 'm:auth', 'm:docs', 'm:pay', 'm:bill']);
});

test('the demo without a key says what to do and offers no call', async (t) => {
  const page = await boot(t, HERE, { questions: 0 });
  page.net.agents = [{ pane_id: 'p', alias: 'docs', workspace: 'w' }];
  page.look();
  await page.settled();
  assert.deepEqual([page.els['btn-connect'].hidden, page.els.demo.hidden, page.els['settings-link'].hidden], [false, true, false]);
  const openings = () => { // of the agent's space and of a new project
    page.click({ agent: 'p' });
    const space = !page.els['act-space'].hidden;
    page.click({ go: 'factory' });
    const start = /New project/.test(page.els['factory-body'].innerHTML);
    page.click({ go: 'now' });
    return [space, start, /Start a project/.test(page.els.rest.innerHTML)];
  };
  assert.deepEqual(openings(), [true, true, true]);
  for (const id of ['assistants-link', 'add-menu', 'factory-link']) page.doc.getElementById(id).hidden = false; // as in the browser
  page.net.app = { demo: true };
  page.net.voice = { mode: 'off' };
  page.look();
  await page.settled();
  assert.deepEqual([page.els['btn-connect'].hidden, page.els.demo.hidden], [true, false]);
  assert.deepEqual(['settings-link', 'assistants-link', 'add-menu', 'factory-link'].map((id) => page.els[id].hidden), [true, true, true, true], 'the demo has neither Setup nor herdr');
  assert.deepEqual(openings(), [false, false, false]);
  assert.match(page.els.demo.innerHTML, /This is a demo/);
  assert.equal(page.els['app-main'].classList.contains('nobody'), true);
  page.click({ agent: 'p' });
  assert.equal(page.els['app-main'].classList.contains('nobody'), true, 'nor does a scripted agent take words');
  assert.match(page.els.msgs.innerHTML, /What your agents did shows here/);
});

async function searching(t, features) {
  const page = await agentPage(t), usual = fetch;
  page.click({ go: 'now' });
  page.state.features = features;
  page.asked = [];
  page.answers = [];
  globalThis.fetch = (url, init) => (url !== '/api/agents/search' ? usual(url, init) : new Promise((resolve) => {
    page.asked.push(JSON.parse(init.body).q);
    page.answers.push((...hits) => resolve({ ok: true, status: 200, json: async () => ({ hits }) }));
  }));
  page.find = async (text, more = {}) => { page.els.find.value = text; page.els.find.on.input(more); await page.settled(); };
  page.list = () => page.els.rest.innerHTML;
  return page;
}

// Catches: words sent while a Chinese word is still being typed or after one
// letter; the answer to older words shown for newer ones; a tap that does not
// open the chat; the list that does not come back.
test('the search shows the agents at once and then the chats that have the words', async (t) => {
  const page = await searching(t, ['chat', 'search']);
  assert.match(page.list(), /Conversation/);
  await page.find('p');
  assert.match(page.list(), /data-agent="m:pay"/);
  assert.doesNotMatch(page.list(), /m:docs|In chats|Conversation/);
  await page.find('tuikuan', { isComposing: true });
  assert.deepEqual(page.asked, []);
  await page.find('refund');
  assert.match(page.list(), /No agent has this.*In chats.*Searching/);
  await page.find('refund bug');
  assert.deepEqual(page.asked, ['refund', 'refund bug']);
  page.answers[0]({ pane_id: 'm:pay', text: 'an old refund' });
  await page.settled();
  assert.doesNotMatch(page.list(), /an old refund/);
  assert.equal(page.asked.length, 2, 'and it starts no search of its own');
  page.answers[1]({ pane_id: 'm:docs', text: 'the refund bug' });
  await page.settled();
  assert.match(page.list(), /In chats.*data-agent="m:docs" data-tab="chat".*the refund bug/);
  page.click({ agent: 'm:docs', tab: 'chat' });
  assert.equal(page.els['agent-chat'].hidden, false);
  page.click({ go: 'now' });
  await page.find('');
  assert.match(page.list(), /Conversation/);
});

// Catches: a route that an older Sheepdog does not have was asked for; and words
// typed while the computer was away that are never searched.
test('without the feature only the names are searched, and a lost computer is asked when it is back', async (t) => {
  const page = await searching(t, ['chat']);
  await page.find('docs');
  assert.match(page.list(), /m:docs/);
  assert.doesNotMatch(page.list(), /In chats/);
  assert.deepEqual(page.asked, []);
  page.state.offline = true;
  page.state.features = ['search'];
  await page.find('docs x');
  assert.deepEqual(page.asked, []);
  page.look(); // the state is read again
  await page.settled();
  assert.deepEqual(page.asked, ['docs x']);
});

async function slashing(t, features = ['slash-commands'], agent = {}) {
  const page = await agentPage(t, agent);
  page.state.features = features;
  page.net.at = { '/api/agents/m%3Apay/commands': { commands: [{ name: '/model', about: 'Switch <it>', args: ['opus'] }, { name: '/compact' }] } };
  page.write = async (text) => { page.els['text-input'].value = text; page.els['text-input'].on.input({}); await page.settled(); };
  page.rows = () => (page.els.slash.hidden ? null : [...page.els.slash.innerHTML.matchAll(/data-slash="([^"]*)"/g)].map((m) => m[1]));
  return page;
}

// Catches: a tap that sends; the list that does not open, follow or close; and
// one that is asked for again with every letter.
test('a "/" to an agent lists its commands, and a tap only fills the field', async (t) => {
  const page = await slashing(t);
  await page.write('fix /');
  assert.equal(page.rows(), null);
  await page.write('/');
  assert.deepEqual(page.rows(), ['/model ', '/compact ']);
  assert.match(page.els.slash.innerHTML, /Switch &lt;it&gt;/);
  await page.write('/m');
  assert.deepEqual(page.rows(), ['/model ']);
  page.click({ slash: '/model ' });
  assert.equal(page.els['text-input'].value, '/model ');
  assert.deepEqual(page.rows(), ['/model opus']);
  page.click({ slash: '/model opus' });
  assert.equal(page.rows(), null);
  assert.equal(page.net.asked.length, 1);
  assert.ok(!(page.net.acts || []).some(([to]) => to.endsWith('/input')));
  page.els['btn-text'].on.click();
  await page.settled();
  assert.deepEqual(page.net.acts.at(-1).slice(0, 2), ['m:pay/input', { text: '/model opus' }]);
});

// Catches: a list that a tap could reach while a Chinese word is being typed,
// or that does not come back after it.
test('the list waits while a word is being composed', async (t) => {
  const page = await slashing(t), field = page.els['text-input'];
  await page.write('/');
  field.on.compositionstart({});
  await page.write('/m');
  assert.equal(page.rows(), null);
  field.on.compositionend({});
  assert.deepEqual(page.rows(), ['/model ']);
});

// Catches: a route asked of an older Sheepdog or for a session that takes no
// words, and an agent's commands offered to Sheepdog itself.
test('without the feature, for a session and for Sheepdog there is no list', async (t) => {
  for (const [features, agent, go] of [[['chat'], {}], [undefined, {}], [['slash-commands'], { view_only: true }], [['slash-commands'], {}, 'now']]) {
    const page = await slashing(t, features, agent);
    if (features === undefined) page.state.features = undefined;
    if (go) page.click({ go });
    await page.write('/');
    assert.equal(page.rows(), null);
    assert.equal(page.net.asked, undefined);
  }
});

async function atWork(t, features = ['held-message'], agent = {}) {
  const page = await agentPage(t, agent);
  page.state.features = features;
  page.write = (text) => { page.els['text-input'].value = text; page.els['text-input'].on.input({}); };
  page.tap2 = async (id) => { page.els[id].on.click({}); await page.settled(); };
  page.now = async (more) => { Object.assign(page.net.agents[0], more); page.look(); await page.settled(); };
  page.offered = () => !page.els['btn-when-done'].hidden;
  return page;
}

// Catches: words lost when they could not be held or when the message is taken
// back while others are typed, and words typed to the agent instead of held.
test('words for a working agent can wait until it is done, and come back to the field', async (t) => {
  const page = await atWork(t), field = page.els['text-input'];
  page.write('run the tests');
  assert.ok(page.offered());
  page.net.act = async () => ({ ok: false, status: 409, json: async () => ({ error: 'It is on its way.' }) });
  await page.tap2('btn-when-done');
  assert.match(page.els.error.textContent, /Not held\. It is on its way/);
  assert.equal(field.value, 'run the tests');
  page.net.act = null;
  await page.tap2('btn-when-done');
  assert.deepEqual(page.net.acts.at(-1).slice(0, 2), ['m:pay/held', { text: 'run the tests' }]);
  assert.equal(field.value, '');

  await page.now({ held_message: { id: 'h1', text: 'run the tests\n\nthen stop', line: 'Goes when the agent is done.' } });
  assert.deepEqual([page.els.held.hidden, page.els['held-text'].textContent, page.els['held-line'].textContent], [false, 'run the tests\n\nthen stop', 'Goes when the agent is done.']);
  page.write('more');
  page.net.act = async () => ({ ok: true, status: 200, json: async () => ({ ok: true, text: 'run the tests\n\nthen stop' }) });
  await page.tap2('held-edit');
  assert.deepEqual(page.net.acts.at(-1).slice(0, 2), ['m:pay/held/take', { id: 'h1' }]);
  assert.equal(field.value, 'run the tests then stop more');
  await page.tap2('held-delete');
  assert.equal(field.value, 'run the tests then stop more');
  await page.tap2('held-send');
  assert.deepEqual(page.net.acts.at(-1).slice(0, 2), ['m:pay/held/send', { id: 'h1' }]);
  page.click({ go: 'now' });
  assert.ok(page.els.held.hidden);
  assert.ok(!page.net.acts.some(([to]) => to.endsWith('/input')));
});

// Catches: the choice offered where the daemon refuses it or it says nothing.
test('holding is offered only for words to a working agent, by a Sheepdog that can', async (t) => {
  for (const [features, agent] of [[['chat'], {}], [['held-message'], { state: 'done' }], [['held-message'], { view_only: true }]]) {
    const page = await atWork(t, features, agent);
    page.write('run the tests');
    assert.ok(!page.offered(), JSON.stringify([features, agent]));
  }
});

test('an address can open the terminal of an agent, as the projects page does', async (t) => {
  const page = await boot(t, HERE, { questions: 0, hash: '#agent/m%3Apay/term' });
  page.net.agents = [{ pane_id: 'm:pay', alias: 'payments', state: 'working' }];
  page.look();
  await page.settled();
  assert.deepEqual([page.els['agent-title'].textContent, page.els['agent-keys'].hidden, page.els['agent-files'].hidden], ['payments', false, true]);
});

test('a tab opened for the projects loses that name here, or the next project would open in it and end the call', async (t) => {
  await boot(t, HERE, { named: 'projects' });
  assert.equal(window.name, '');
});

// A page on a call with the agent in BLOG. frames() is what of five pieces of sound goes out.
const BLOG = 'w3:p6', CALL = { id: 'c1', pane_id: BLOG, spoken: 'blog', since: '2027-01-02T09:02:00Z', can_interrupt: false };
async function onCall(t, { agents = [], ...more } = {}) {
  const page = await inCall(t, more);
  page.net.agents = [{ pane_id: BLOG, spoken: 'blog', kind: 'agy', call: { can: true } }, ...agents];
  const voice = page.says;
  page.ready = (...features) => voice({ type: 'bot-ready', protocol: 1, features });
  page.call = (state, x) => voice({ type: 'call', call: { ...CALL, state, ...x } });
  page.frames = () => {
    let n = 0;
    const ws = page.sockets.at(-1), was = ws.send;
    ws.send = (m) => { if (m instanceof ArrayBuffer) n++; else was.call(ws, m); };
    for (let i = 0; i < 5; i++) page.state.captureNode.port.onmessage({ data: { type: 'frame', data: new ArrayBuffer(2) } });
    ws.send = was;
    return n;
  };
  page.mutes = () => page.sockets.at(-1).sent.filter((m) => m.type === 'mute').map((m) => m.on);
  page.vc = (what) => page.els.vc.on.click({ target: { closest: () => ({ dataset: { vc: what } }) } });
  return page;
}

// Catches: sound to an agent that hung up while the page was away.
test('no sound goes out on a connection before the daemon said who listens', async (t) => {
  const page = await onCall(t);
  assert.deepEqual(page.ws.sent[0].features, ['voice-call']);
  assert.equal(page.frames(), 0);
  page.ready('voice-call');
  assert.equal(page.frames(), 0);
  page.call('on');
  assert.equal(page.frames(), 5);
  page.ws.onclose({ code: 1006 });
  await page.settled();
  const ws = page.sockets.at(-1);
  assert.notEqual(ws, page.ws);
  ws.onopen();
  const says = (m) => ws.onmessage({ data: JSON.stringify(m) });
  says({ type: 'bot-ready', protocol: 1, features: ['voice-call'] });
  assert.equal(page.frames(), 0);
  says({ type: 'call', call: { state: 'desk', can_interrupt: false } });
  assert.equal(page.frames(), 5);
  page.net.tick();
  assert.match(page.els['vc-end-text'].textContent, /because Sheepdog restarted/);
});

// Catches: a page without the feature on the daemon's side that is never heard.
// Catches also: a browser that is not paired and is never heard, for the daemon sends it no call.
test('where no calls are named the page is heard at once, paired or not', async (t) => {
  for (const saved of [true, false]) {
    const page = await onCall(t, { saved });
    page.ready('projects', 'feedback');
    assert.equal(page.frames(), 5);
  }
});

// Catches: the yes to one agent that another one hears; and a mute that the pause took away.
test("another agent's question in front pauses the call, and the mute is afterwards what it was", async (t) => {
  for (const muted of [false, true]) {
    const page = await onCall(t, { agents: [{ pane_id: 'p9', spoken: 'Shop tests', kind: 'claude' }] });
    page.ready('voice-call');
    page.call('on');
    if (muted) page.vc('mute');
    page.asked.push({ id: 'q9', pane_id: 'p9', agent: 'Shop tests', kind: 'answer_prompt', question: 'Run it?', options: [{ index: 1, label: 'Yes' }] });
    page.look();
    await page.settled();
    assert.equal(page.frames(), muted ? 0 : 5, 'a question that only waits');
    page.net.tick();
    page.vc('news');
    assert.equal(page.frames(), 0);
    assert.match(page.els['vc-state'].textContent, /^Paused\./);
    assert.match(page.els.approvals.innerHTML, /blog can’t hear you now/);
    page.vc('mute'); // the button is away; the headset's is not
    page.vc('close');
    page.net.tick();
    assert.equal(page.frames(), muted ? 0 : 5);
    assert.match(page.els['vc-state'].textContent, muted ? /^Muted\./ : /^Listening/);
    assert.deepEqual(page.mutes(), muted ? [true] : [true, false]);
  }
});

test('Back is at once: nothing goes out until the front desk is back, and the call is ended by its id', async (t) => {
  const page = await onCall(t), posts = [];
  const real = globalThis.fetch;
  globalThis.fetch = async (url, init) => { if (url === '/api/call/end') { posts.push(JSON.parse(init.body).id); return { ok: true, status: 200, json: async () => ({ ok: true }) }; } return real(url, init); };
  page.ready('voice-call');
  page.call('on');
  page.vc('back');
  assert.equal(page.els.vc.hidden, true);
  assert.equal(page.frames(), 0);
  await page.settled();
  assert.deepEqual(posts, ['c1']);
  page.call('desk', { reason: 'back' });
  assert.equal(page.frames(), 5);
  assert.equal(page.els['vc-end'].hidden, true);
  globalThis.fetch = real;
});

// Catches: a project's decision that no call shows, or that is answered with the microphone open; and a page that the next project would take the place of.
test("a project's decision is opened over the call, pauses it, and is answered there", async (t) => {
  const page = await onCall(t), project = { id: 'p3k9', name: 'Garden site', line: 'The lead needs you', line_kind: 'needs_you', question_ids: [], open_decision: { n: 1, at: '2027-01-02T10:07:00Z', text: 'Keep the blog?', options: ['Keep', 'Drop'] } };
  const posts = [], real = globalThis.fetch;
  globalThis.fetch = async (url, init) => { if (/decisions/.test(url)) { posts.push([url, JSON.parse(init.body)]); return { ok: true, status: 200, json: async () => ({}) }; } return real(url, init); };
  page.ready('voice-call');
  page.call('on');
  assert.equal(window.name, 'sheepdog-call');
  page.net.app = { projects: [project] };
  page.look();
  await page.settled();
  page.net.tick();
  assert.deepEqual([page.els['vc-news-name'].textContent, page.els['vc-news-rest'].textContent, page.frames()], ['Garden site', 'needs you', 5]);
  page.vc('news');
  assert.equal(page.frames(), 0);
  assert.match(page.els.approvals.innerHTML, /Keep the blog\?[^]*Tap to answer\. blog can’t hear you now\.[^]*href="\/projects#p3k9" target="projects"/);
  page.els.approvals.on.click({ timeStamp: 1e9, target: { closest: () => ({ dataset: { pendingId: 'decision:p3k9/1', optionIndex: '2' } }) } });
  await page.settled();
  page.net.tick();
  assert.deepEqual(posts, [['/api/projects/p3k9/decisions/1', { option: 1 }]]);
  assert.equal(page.frames(), 5);
  page.call('desk', { reason: 'hung_up', text: 'The blog agent hung up.' });
  assert.equal(window.name, '');
  globalThis.fetch = real;
});

// Catches: "Back to Sheepdog" while the agent still speaks, for the request to end the call got lost.
test('a call that could not be ended is not called over: it is ended again, and then shown again', async (t) => {
  const page = await onCall(t), real = globalThis.fetch, posts = [];
  let works = false;
  globalThis.fetch = async (url, init) => { if (url !== '/api/call/end') return real(url, init); posts.push(JSON.parse(init.body).id); return works ? { ok: true, status: 200, json: async () => ({ ok: true }) } : { ok: false, status: 502, json: async () => ({ error: 'No.' }) }; };
  const again = () => { const ws = page.sockets.at(-1); ws.onopen(); const says = (m) => ws.onmessage({ data: JSON.stringify(m) }); says({ type: 'bot-ready', protocol: 1, features: ['voice-call'] }); says({ type: 'call', call: { ...CALL, state: 'on' } }); return says; };
  page.ready('voice-call');
  page.call('on');
  page.vc('back');
  assert.doesNotMatch(page.els.news.textContent, /Back to Sheepdog/);
  page.net.tick();
  assert.equal(page.els['call-title'].textContent, 'Ending the call');
  await page.settled();
  assert.equal(page.sockets.length, 2, 'the state is read again');
  let says = again();
  assert.equal(page.frames(), 0);
  await page.settled();
  assert.deepEqual(posts, ['c1', 'c1']);
  page.sockets.at(-1).onopen();
  page.net.tick();
  assert.equal(page.els['call-title'].textContent, 'Ending the call', 'not that Sheepdog listens');
  says = again(); // it failed twice: the call has its button again
  assert.deepEqual([page.els.vc.hidden, page.sockets.length], [false, 3]);
  works = true;
  page.vc('back');
  await page.settled();
  says({ type: 'call', call: { ...CALL, state: 'desk', reason: 'back' } });
  assert.match(page.els.news.textContent, /Back to Sheepdog\. Listening\./);
  assert.equal(page.frames(), 5);
  globalThis.fetch = real;
});

// Catches: a microphone that pauses, or an agent that asks, with nothing on the screen that says so.
test('Settings on a phone has the line about the others, and the question of the called agent', async (t) => {
  const page = await onCall(t, { agents: [{ pane_id: 'p9', spoken: 'Shop tests', kind: 'claude' }] });
  page.click({ go: 'settings' });
  assert.equal(page.els['app-main'].dataset.v, 'settings');
  page.ready('voice-call');
  page.call('on');
  page.asked.push({ id: 'q1', kind: 'answer_prompt', pane_id: BLOG, agent: 'blog', question: 'Run it?', options: [{ index: 1, label: 'Yes' }] }, { id: 'q9', kind: 'answer_prompt', pane_id: 'p9', agent: 'Shop tests', question: 'Go on?', options: [{ index: 1, label: 'Yes' }] });
  page.look();
  await page.settled();
  page.net.tick();
  assert.match(page.els.approvals.innerHTML, /Run it\?/);
  assert.deepEqual([page.els['vc-news'].hidden, page.els['vc-news-name'].textContent], [false, 'Shop tests']);
});

test('an account problem is shown in a call, and not read aloud over the agent', async (t) => {
  const page = await onCall(t), spoken = [];
  window.speechSynthesis = { speak: (u) => spoken.push(u.text) };
  globalThis.SpeechSynthesisUtterance = class { constructor(text) { this.text = text; } };
  page.ready('voice-call');
  page.call('on');
  const problem = { type: 'error', role: 'voice', provider: 'gemini', problem: 'quota', message: 'No quota is left.' };
  page.says(problem);
  assert.deepEqual(spoken, []);
  assert.match(page.els.error.textContent + page.els.error.innerHTML, /No quota/);
  page.call('desk', { reason: 'hung_up', text: 'x' });
  page.says(problem);
  assert.deepEqual(spoken, ['No quota is left.']);
  delete globalThis.SpeechSynthesisUtterance;
});

// Two tabs of one browser: each has its own sessionStorage, and they share the Web Locks.
function webLocks() {
  const held = new Map();
  return { as: (tab) => ({ request: async (name, { ifAvailable }, f) => {
    assert.ok(ifAvailable, 'a page never waits for another tab');
    if (held.has(name)) return f(null);
    held.set(name, tab);
    f({ name });
  } }), close: (tab) => { for (const [name, by] of held) if (by === tab) held.delete(name); } };
}
const WAITS_AT = { pane_id: 'p', alias: 'payments', kind: 'claude', state: 'idle', first_seen: '2026-10-21T09:00:00Z', attention: { group: 'done' } };
const inputs = (page) => (page.net.acts || []).filter(([to]) => to === 'p/input').map(([, body, id]) => [body.text, id]);
/** A page on the agent while its computer does not answer, with words written there. */
async function writtenOffline(t, more, ...words) {
  const page = await boot(t, HERE, { questions: 0, hash: '#agent/p', ...more });
  page.net.agents = [WAITS_AT];
  page.look();
  await page.settled();
  page.state.offline = true;
  for (const w of words) { page.els['text-input'].value = w; page.els['btn-text'].on.click({}); await page.settled(); }
  return page;
}

// Rule 1.10. Catches a duplicated tab that sends the same words a second time.
test('a duplicated tab asks, and the first tab sends each message once', async (t) => {
  const locks = webLocks(), kept = {};
  const first = await writtenOffline(t, { kept, locks: locks.as('first') }, 'one', 'two');
  assert.equal(first.els['text-input'].value, '', 'they left the field');
  assert.deepEqual(inputs(first), []);
  const ids = JSON.parse(kept['sheepdog.outbox']).list.map((m) => m.id);
  const copied = { ...kept };
  first.look();
  await first.settled();
  await first.settled();
  assert.deepEqual(inputs(first), [['one', ids[0]], ['two', ids[1]]], 'once each, in order, each with its own id as the key');
  assert.equal(kept['sheepdog.outbox'], undefined);
  const second = await writtenOffline(t, { kept: copied, locks: locks.as('second') }); // copied before they went
  second.look();
  await second.settled();
  await second.settled();
  assert.deepEqual(inputs(second), []);
  const shown = second.els['agent-chat-rows'].kids.map((k) => k.innerHTML).join();
  assert.equal(shown.split('This may have arrived. Look in the chat first.').length, 3, shown);
});

// Catches a reload that takes the right to send, and a browser without locks that sends from two tabs.
test('after a reload the page sends by itself; without Web Locks it asks', async (t) => {
  for (const has of [true, false]) {
    const locks = webLocks(), kept = {};
    await writtenOffline(t, { kept, locks: has ? locks.as('old') : undefined }, 'one');
    locks.close('old'); // the page is gone
    const page = await writtenOffline(t, { kept, locks: has ? locks.as('new') : undefined });
    page.look();
    await page.settled();
    await page.settled();
    assert.equal(inputs(page).length, has ? 1 : 0, 'locks: ' + has);
  }
});

test('without an answer a command stays in the field, and says why', async (t) => {
  const page = await writtenOffline(t, {}, '/compact');
  assert.equal(page.els['text-input'].value, '/compact');
  page.els['text-input'].on.input({});
  assert.deepEqual([page.els['btn-text'].disabled, page.els['send-off'].textContent], [true, 'Commands need a connection.']);
  page.els['text-input'].value = 'words';
  page.els['text-input'].on.input({});
  assert.deepEqual([page.els['btn-text'].disabled, page.els['send-off'].hidden], [false, true]);
});
