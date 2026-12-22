// The page's script against a stand-in DOM (only the ids of index.html
// exist) and a fake daemon: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = (f) => readFileSync(new URL(f, import.meta.url), 'utf8');
let focused = '';
class El {
  constructor(tag, id = '', cls = '') { Object.assign(this, { tag, id, value: '', kids: [], dataset: {}, style: {}, on: {}, classes: new Set(cls.split(' ')) }); }
  get classList() { const c = this.classes; return { contains: (n) => c.has(n), add: (n) => c.add(n), remove: (n) => c.delete(n), toggle: (n, on) => (on ? c.add(n) : c.delete(n)) }; }
  get textContent() { return this.text || ''; }
  set textContent(v) { this.text = v; this.kids = []; }
  get checked() { return !!this.on1; }
  set checked(v) { if (v && this.type === 'radio') for (const r of radios(this.name)) r.on1 = false; this.on1 = v; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  dispatchEvent(e) { for (let el = this; el; el = e.bubbles && el.parentElement) for (const f of el.on[e.type] || []) f({ target: this }); }
  append(...kids) { for (const k of kids) if (k instanceof El) { k.parentElement = this; this.kids.push(k); } }
  appendChild(k) { this.append(k); }
  all() { return this.kids.flatMap((k) => [k, ...k.all()]); }
  contains(el) { return this.all().includes(el); }
  querySelectorAll(sel) { return this.all().filter((k) => sel.split(', ').some((s) => (s[0] === '.' ? k.classes.has(s.slice(1)) : s === 'input[id]' ? k.tag === 'input' && k.id : k.tag === s))); }
  focus() { focused = this.id; document.activeElement = this; }
  replaceChildren() {} setAttribute() {} getAttribute() {}
}
const page = read('./index.html');
const els = {};
for (const [tag, name] of page.matchAll(/<(\w+)[^>]*>/g)) {
  const id = / id="([^"]+)"/.exec(tag);
  if (id) els[id[1]] = new El(name, id[1], (/ class="([^"]+)"/.exec(tag) || ['', ''])[1]);
}
for (const m of page.split('id="models-form"')[1].split('</section>')[0].matchAll(/ id="([^"]+)"/g)) els['models-form'].append(els[m[1]]);
const radios = (name) => els['models-form'].all().filter((r) => r.type === 'radio' && r.name === name);
const start = JSON.parse(read('./start.fixture.json'));
const presets = [
  { id: 'gemini', label: 'Gemini', kind: 'native', default_model: 'g' }, { id: 'anthropic', label: 'Anthropic', kind: 'native', default_model: 'claude-sonnet-5-6' },
  { id: 'openrouter', label: 'OpenRouter', kind: 'compat', base_url: 'https://openrouter.test/v1', key_needed: true },
  { id: 'openai', label: 'OpenAI', kind: 'compat', base_url: 'https://openai.test/v1', key_needed: true }, { id: 'other', label: 'Other URL', kind: 'other' },
];
const state = {
  boot: '1', links: {}, start, alerts: [], presets, keys: { gemini: true }, vertex: { models: [], default_location: 'l', default_model: 'm' }, service: { supported: true }, herdr: { ok: true, agents: 3 },
  voice: { provider: 'gemini', status: 'connected' }, orchestrator: { on: true, provider: 'gemini', preset: 'gemini' }, phone: { enabled: true, addresses: [] },
};
const answers = { '/api/setup/state': state, '/api/setup/checks': { checks: [] }, '/api/devices': { devices: [] } };
const asked = [], sent = []; // the paths, and [path, body] of each POST
const ticks = {};
const later = new Set(); // the 600 ms key checks: run by typingEnds
const settle = async () => { for (let i = 0; i < 20; i++) await new Promise(setImmediate); };
Object.assign(globalThis, {
  document: {
    getElementById: (id) => els[id] || null, createElement: (tag) => new El(tag), activeElement: null,
    querySelector: (sel) => { const [, name, value] = /name=(\w+)\](?:\[value="(.*)"\])?/.exec(sel); return radios(name).find((r) => (value === undefined ? r.checked : r.value === value)) || null; },
  },
  window: new El('window'),
  fetch: async (path, opts) => {
    asked.push(path);
    if (opts && opts.body) sent.push([path, JSON.parse(opts.body)]);
    const data = await answers[path];
    return { ok: true, status: 200, json: async () => structuredClone(data || {}) };
  },
  setInterval: (f, ms) => { ticks[ms] = f; },
  setTimeout: (f, ms) => { if (ms !== 600) return setImmediate(f); later.add(f); return f; },
  clearTimeout: (f) => later.delete(f),
});
const typingEnds = async () => { for (const f of later) { later.delete(f); f(); } await settle(); };
const press = async (id) => { if (!els[id].disabled) els[id].dispatchEvent(new Event('click')); await settle(); };
const type = async (id, value) => { els[id].value = value; els[id].dispatchEvent(new Event('input', { bubbles: true })); await settle(); };
const pick = async (name, value) => { const r = radios(name).find((x) => x.value === value); r.checked = true; r.dispatchEvent(new Event('change', { bubbles: true })); await settle(); };
const chosen = (name) => radios(name).find((r) => r.checked).value;
const refresh = async () => { ticks[3000](); await settle(); };
const hidden = (id) => els[id].classes.has('hidden');
const posts = (path) => sent.filter(([p]) => p === '/api/setup/' + path).map(([, body]) => body);
const key = 'made-up-key-0123456789';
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
  await type('deepseek-key', key);
  await typingEnds();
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

test('Cancel puts every choice and field back to what is saved', async () => {
  Object.assign(state, { boot: '3', keys: { gemini: true, anthropic: true }, orchestrator: { on: true, provider: 'anthropic', preset: 'anthropic', model: 'claude-opus-5-6' } });
  await refresh();
  const form = () => JSON.stringify([chosen('voice'), chosen('orch'), chosen('start'), ...els['models-form'].querySelectorAll('input[id], select').map((e) => [e.id, e.value, e.checked])]);
  await press('models-show');
  const saved = form();
  await pick('start', 'opus');
  await pick('orch', 'other');
  for (const el of els['models-form'].querySelectorAll('input[id]')) await type(el.id, key);
  els['openai-reuse'].checked = true;
  await pick('voice', 'openai');
  await press('models-show');
  await press('models-show');
  assert.equal(form(), saved);
  await typingEnds();
  assert.ok(!posts('validate').some((b) => b.kind === 'openai'), 'a cancelled key was sent');
  answers['/api/setup/keys'] = { error: 'not now' }; // no restart to wait for
  await press('save-models');
  const body = posts('keys').at(-1);
  assert.deepEqual([body.orchestrator, body.anthropic_model, body.voice, body.anthropic_key], ['anthropic', 'claude-opus-5-6', 'gemini', '']);
  await press('models-show');
});

test('Cancel is off while a save runs, and its error shows in the open form', async () => {
  let answer;
  answers['/api/setup/keys'] = new Promise((done) => { answer = done; });
  await press('models-show');
  await press('save-models');
  assert.equal(els['models-show'].disabled, true);
  await press('models-show');
  answer({ error: 'Nothing was saved.' });
  await settle();
  assert.deepEqual([hidden('models-body'), els['models-show'].disabled, els['models-msg'].textContent], [false, false, 'Nothing was saved.']);
});

test('a restart of the daemon leaves the open form as it is', async () => {
  await pick('orch', 'openrouter');
  await type('compat-key', key);
  state.boot = '4';
  await refresh();
  assert.deepEqual([chosen('orch'), els['compat-key'].value, hidden('compat-field')], ['openrouter', key, false]);
});

test('a key is checked only with the provider it was typed for', async () => {
  await pick('orch', 'openai');
  await typingEnds();
  assert.deepEqual([posts('validate').filter((b) => b.kind === 'compat'), els['compat-key'].value], [[], '']);
  await type('compat-key', key);
  await pick('orch', 'anthropic');
  assert.equal(els['compat-key'].value, '');
  await pick('orch', 'openrouter');
  await type('compat-key', key);
  await typingEnds();
  assert.deepEqual(posts('validate').filter((b) => b.kind === 'compat').map((b) => b.base_url), ['https://openrouter.test/v1']);
  await press('models-show');
});

test('a voice account problem opens Models, and its end closes a form nobody used', async () => {
  const problem = async (on) => { state.alerts = on ? [{ role: 'voice', provider: 'gemini', problem: 'quota', message: 'Quota used up.', fix: 'wait' }] : []; await refresh(); };
  const now = () => [hidden('models-body'), els['title-bad'].textContent, els.talk.classes.has('primary')];
  els.title.focus();
  await problem(true);
  assert.deepEqual(now(), [false, 'Quota used up.', false]);
  await problem(false);
  assert.deepEqual(now(), [true, '', true]);
  await problem(true);
  await type('gemini-key', key);
  await problem(false);
  assert.deepEqual([hidden('models-body'), els['gemini-key'].value], [false, key]);
  await press('models-show');
  await problem(true);
  await press('models-show');
  assert.deepEqual(now(), [true, 'Quota used up.', false]);
});

test('Phone and Start at login send what their button says', async () => {
  answers['/api/setup/phone'] = { error: 'not now' };
  await press('phone-disable');
  state.phone.enabled = false;
  await refresh();
  await press('phone-enable');
  await press('save-service');
  assert.deepEqual([posts('phone'), posts('service')], [[{ enable: false }, { enable: true }], [{ install: true }]]);
});
