// The page's script against a stand-in DOM (only the ids of index.html
// exist) and a fake daemon: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = (f) => readFileSync(new URL(f, import.meta.url), 'utf8');
let focused = '';
class El {
  constructor(id) { Object.assign(this, { id, value: '', textContent: '', dataset: {}, style: {}, on: {} }); this.classes = new Set(); }
  get classList() { const c = this.classes; return { contains: (n) => c.has(n), add: (n) => c.add(n), remove: (n) => c.delete(n), toggle: (n, on) => (on ? c.add(n) : c.delete(n)) }; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  dispatchEvent(e) { for (const f of this.on[e.type] || []) f({ target: this }); }
  append(...kids) { for (const k of kids) if (k instanceof El) k.parentElement = this; }
  appendChild(k) { this.append(k); }
  focus() { focused = this.id; }
  replaceChildren() {} setAttribute() {} getAttribute() {} querySelectorAll() { return []; }
}
const els = Object.fromEntries([...read('./index.html').matchAll(/ id="([^"]+)"/g)].map((m) => [m[1], new El(m[1])]));
const start = JSON.parse(read('./start.fixture.json'));
const state = {
  boot: '1', links: {}, start, alerts: [], presets: [{ id: 'gemini', label: 'Gemini', kind: 'native' }], keys: { gemini: true }, vertex: { models: [], default_location: 'l', default_model: 'm' }, service: {}, herdr: { ok: true, agents: 3 },
  voice: { provider: 'gemini', status: 'connected' }, orchestrator: { on: true, provider: 'gemini', preset: 'gemini' }, phone: { enabled: true, addresses: [] },
};
const answers = { '/api/setup/state': state, '/api/setup/checks': { checks: [] }, '/api/devices': { devices: [] } };
const asked = [];
const ticks = {};
const settle = async () => { for (let i = 0; i < 20; i++) await new Promise(setImmediate); };
Object.assign(globalThis, {
  document: { getElementById: (id) => els[id] || null, createElement: () => new El(''), querySelector: () => null, querySelectorAll: () => [] },
  window: new El('window'),
  fetch: async (path) => { asked.push(path); return { ok: true, status: 200, json: async () => structuredClone(answers[path] || {}) }; },
  setInterval: (f, ms) => { ticks[ms] = f; },
  setTimeout: (f) => setImmediate(f),
});
const press = async (id) => { els[id].dispatchEvent(new Event('click')); await settle(); };
const refresh = async () => { ticks[3000](); await settle(); };
const hidden = (id) => els[id].classes.has('hidden');
await import('./setup.js');
await settle();

test('a refresh keeps an open row, a typed key and the focus; the code is made when Phone opens', async () => {
  assert.equal(els.title.textContent, 'Sheepdog is running');
  await refresh();
  assert.ok(!asked.some((p) => p.startsWith('/api/pair')), 'a code for a closed row');
  await press('phone-show');
  await press('models-show');
  els['gemini-key'].value = 'typed';
  await refresh();
  assert.deepEqual([hidden('phone-body'), hidden('models-body'), els['gemini-key'].value, focused], [false, false, 'typed', '']);
  assert.equal(asked.filter((p) => p === '/api/pair').length, 1);
  assert.ok(!els.talk.classes.has('primary'), 'two orange buttons');
  await press('models-show');
  assert.equal(els['gemini-key'].value, '', 'Cancel keeps the pasted key');
});

test('a key with a warning is not called valid', async () => {
  answers['/api/setup/validate'] = { status: 'warn', detail: 'could not read the balance' };
  els['deepseek-key'].value = 'sk-0123456789012345678';
  els['deepseek-key'].dispatchEvent(new Event('input'));
  await settle();
  assert.equal(els['deepseek-result'].textContent, '! could not read the balance');
});

test('Models opens once for a voice problem, and a save closes it and goes to the title', async () => {
  state.voice.problem = 'Google rejected the key.';
  await refresh();
  assert.deepEqual([hidden('models-body'), hidden('talk-box'), els['title-bad'].textContent], [false, true, state.voice.problem]);
  await press('models-show');
  await refresh();
  assert.ok(hidden('models-body'), 'it opened again');
  await press('models-show');
  answers['/api/setup/keys'] = { ok: true };
  Object.assign(state, { boot: '2', voice: { provider: 'gemini', status: 'connected' } });
  await press('save-models');
  assert.deepEqual([hidden('models-body'), hidden('talk-box'), focused], [true, false, 'title']);
});
