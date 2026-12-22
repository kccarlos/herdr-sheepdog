// app.js in a page of stand-in elements: the wiring the pure modules cannot see.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';

registerHooks({ resolve: (s, c, next) => next(s.startsWith('/static/') ? new URL('..' + s, import.meta.url).href : s, c) });

let changed = () => {}; // called when the page writes what until() looks at
const el = () => {
  const on = {}, classes = new Set();
  let html = '';
  return { on, dataset: {}, style: {}, value: '', textContent: '', get innerHTML() { return html; }, set innerHTML(v) { html = v; changed(); }, hidden: true, children: [],
    classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c), toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)), contains: (c) => classes.has(c) },
    addEventListener: (e, f) => { on[e] = f; }, setAttribute() {}, removeAttribute() {}, append() {}, appendChild() {}, remove() {}, querySelector: () => null, querySelectorAll: () => [] };
};
const key = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);
let boots = 0;

async function boot(t, origin, { saved = true, questions = 1, turn = [200, { reply: 'Two agents work.' }] } = {}) {
  const els = {}, calls = [], sent = [], asked = Array.from({ length: questions }, (_, i) => ({ id: 'fask-' + i, kind: 'answer_prompt', question: 'Release?', options: [{ index: 1, label: 'Allow release' }] }));
  let session = false;
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body });
  const doc = { ...el(), getElementById: (id) => (els[id] ||= el()), createElement: el, body: el(), querySelector: el };
  const idb = { open() {
    const later = (o) => (queueMicrotask(() => o.onsuccess?.()), o);
    return later({ result: { transaction() {
      const tx = { objectStore: () => ({ get: () => ({ result: saved ? { deviceId: 'dev-1', key: key.privateKey } : undefined }) }) };
      setImmediate(() => tx.oncomplete());
      return tx;
    } } });
  } };
  const fetch = async (url, init) => {
    calls.push(url);
    if (url === '/api/turn') return sent.push(JSON.parse(init.body).text), reply(...turn);
    if (url.startsWith('/api/conversation')) return reply(200, { items: [] });
    if (url === '/api/state') return reply(200, { questions: asked, voice: { mode: 'gemini' } });
    if (url === '/api/hello') return reply(200, { computer: { id: 'D1' } });
    if (url === '/api/auth/challenge') return reply(200, { daemon_id: 'D1', nonce: 'n' });
    if (url === '/api/auth/session') return session = true, reply(200, {});
    if (url === '/api/pending/answer') return session ? reply(200, { ok: true }) : reply(403, { error: 'proof_required: owner asks require a paired device session' });
    return reply(404, {});
  };
  let handle;
  const win = Object.defineProperty(el(), 'sheepdogVoice', { get: () => handle, set: (v) => { handle = v; changed(); } });
  const stand = { document: doc, window: win, location: new URL(origin + '/voice'), history: { pushState() {} }, indexedDB: idb, fetch, setInterval: () => 0, EventSource: undefined };
  const before = Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  t.after(() => before.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k])));
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  await import('./app.js?boot=' + ++boots);
  const until = (done) => new Promise((resolve) => { changed = () => { if (done()) resolve(); }; changed(); });
  await until(() => window.sheepdogVoice);
  const tap = () => els.approvals.on.click({ target: { closest: () => ({ dataset: { pendingId: 'fask-0', optionIndex: '1' } }) } });
  return { els, calls, sent, tap, until };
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

test('typing works without a call, and words that did not go out come back to the field', async (t) => {
  for (const [turn, left] of [[[200, { reply: 'Two agents work.' }], ''], [[409, {}], ''], [[503, { error: 'the orchestrator is off' }], 'what is going on']]) {
    const page = await boot(t, 'http://127.0.0.1:7777', { questions: 0, turn });
    page.els['text-input'].value = 'what is going on';
    page.els['btn-text'].on.click();
    assert.equal(page.els['text-input'].value, '');
    await page.until(() => page.sent.length === 1 && window.sheepdogVoice?.state.asking === 0);
    assert.deepEqual(page.sent, ['what is going on']);
    assert.equal(page.els['text-input'].value, left);
    assert.equal(/orchestrator is off/.test(page.els.error?.textContent || ''), left !== '');
  }
});
