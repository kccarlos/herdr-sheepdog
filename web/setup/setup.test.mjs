// The page's script against a stand-in DOM (only the ids of index.html
// exist) and a fake daemon: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = (f) => readFileSync(new URL(f, import.meta.url), 'utf8');
let focused = '', scrolled = '';
const past = [{ hash: '', state: null }]; // the browser's history
class El {
  constructor(tag, id = '', cls = '') { Object.assign(this, { tag, id, value: '', kids: [], dataset: {}, style: {}, on: {}, classes: new Set(cls.split(' ')) }); }
  get classList() { const c = this.classes; return { contains: (n) => c.has(n), add: (n) => c.add(n), remove: (n) => c.delete(n), toggle: (n, on) => (on ? c.add(n) : c.delete(n)) }; }
  get textContent() { return this.text || ''; }
  set textContent(v) { this.text = v; this.kids = []; }
  get checked() { return !!this.on1; }
  set checked(v) { if (v && this.type === 'radio') for (const r of radios(this.name)) r.on1 = false; this.on1 = v; }
  addEventListener(type, f) { (this.on[type] ||= []).push(f); }
  dispatchEvent(e) { for (let el = this; el; el = e.bubbles && el.parentElement) for (const f of el.on[e.type] || []) f({ target: this, key: e.key }); }
  append(...kids) { for (const k of kids) if (k instanceof El) { if (k.parentElement) k.parentElement.kids = k.parentElement.kids.filter((x) => x !== k); k.parentElement = this; this.kids.push(k); } }
  appendChild(k) { this.append(k); }
  all() { return this.kids.flatMap((k) => [k, ...k.all()]); }
  contains(el) { return this.all().includes(el); }
  querySelectorAll(sel) { return this.all().filter((k) => sel.split(', ').some((s) => (s[0] === '.' ? k.classes.has(s.slice(1)) : s === 'input[id]' ? k.tag === 'input' && k.id : k.tag === s))); }
  focus() { focused = this.id; document.activeElement = this; }
  scrollIntoView() { scrolled = this.id; }
  click() { if (!this.disabled) this.dispatchEvent(new Event('click')); }
  setAttribute(name, v) { this[name] = v; }
  set innerHTML(html) { this.html = html; build(html, this); }
  replaceChildren() {} getAttribute() {}
}
const els = {};
function build(html, at) {
  for (const [tag, end, name] of html.matchAll(/<(\/?)(\w+)[^>]*>/g)) {
    const attr = (n) => (new RegExp(' ' + n + '="([^"]*)"').exec(tag) || ['', ''])[1];
    const el = end ? at.parentElement : new El(name, attr('id'), attr('class'));
    if (!end) at.append(el);
    if (el.id) els[el.id] = el;
    if (!/^(input|img|meta|link)$/.test(name) && !tag.endsWith('/>')) at = el;
  }
}
build(read('./index.html'), new El('page'));
const radios = (name) => els['models-form'].all().filter((r) => r.type === 'radio' && r.name === name);
const start = JSON.parse(read('./start.fixture.json'));
const presets = [
  { id: 'gemini', label: 'Gemini', kind: 'native', default_model: 'g' }, { id: 'anthropic', label: 'Anthropic', kind: 'native', default_model: 'claude-sonnet-5-6' },
  { id: 'openrouter', label: 'OpenRouter', kind: 'compat', base_url: 'https://openrouter.test/v1', key_needed: true },
  { id: 'openai', label: 'OpenAI', kind: 'compat', base_url: 'https://openai.test/v1', key_needed: true }, { id: 'vertex', label: 'Vertex AI', kind: 'native' }, { id: 'deepseek', label: 'DeepSeek', kind: 'native' }, { id: 'other', label: 'Other URL', kind: 'other' },
];
const state = {
  boot: '1', links: {}, start, alerts: [], presets, keys: { gemini: true }, vertex: { models: [], default_location: 'l', default_model: 'm' }, service: { supported: true }, herdr: { ok: true, agents: 3 },
  voice: { provider: 'gemini', status: 'connected' }, orchestrator: { on: true, provider: 'gemini', preset: 'gemini' }, phone: { enabled: true, addresses: [] },
};
const answers = { '/api/setup/state': state, '/api/setup/checks': { checks: [] }, '/api/devices': { devices: [] }, '/api/assistants': { http: 503, code: 'off' } };
const asked = [], sent = []; // the paths, and [path, body] of each POST
const ticks = {};
const later = new Set(); // the 600 ms key checks: run by typingEnds
const settle = async () => { for (let i = 0; i < 20; i++) await new Promise(setImmediate); };
Object.assign(globalThis, {
  document: {
    getElementById: (id) => els[id] || null, createElement: (tag) => new El(tag), activeElement: null,
    querySelector: (sel) => { const [, name, value] = /name=(\w+)\](?:\[value="(.*)"\])?/.exec(sel); return radios(name).find((r) => (value === undefined ? r.checked : r.value === value)) || null; },
  },
  window: Object.assign(new El('window'), { scrollTo() {} }), location: { get hash() { return past.at(-1).hash; }, pathname: '/setup' },
  history: {
    get state() { return past.at(-1).state; },
    pushState(state, _, hash) { past.push({ hash, state }); },
    replaceState(state, _, url) { past[past.length - 1] = { hash: url.includes('#') ? url : '', state }; },
    back() { past.pop(); window.dispatchEvent(new Event('popstate')); },
  },
  fetch: async (path, opts) => {
    asked.push(path);
    if (opts && opts.body) sent.push([path, JSON.parse(opts.body)]);
    const key = opts && opts.method === 'DELETE' ? 'DELETE ' + path : path;
    if (answers[key] === 'away') throw new TypeError('Failed to fetch');
    if (answers[path] === 'never') await new Promise((_, stop) => opts.signal && stop(Object.assign(new Error(), { name: 'TimeoutError' })));
    const data = await answers[key];
    return { ok: true, status: (data && data.http) || 200, json: async () => structuredClone(data || {}) };
  },
  setInterval: (f, ms) => { ticks[ms] = f; },
  setTimeout: (f, ms) => { if (ms !== 600) return setImmediate(f); later.add(f); return f; },
  clearTimeout: (f) => later.delete(f),
  AbortSignal: { timeout: (ms) => ms },
});
const typingEnds = async () => { for (const f of later) { later.delete(f); f(); } await settle(); };
const press = async (id) => { els[id].click(); await settle(); };
const type = async (id, value) => { els[id].value = value; els[id].dispatchEvent(new Event('input', { bubbles: true })); await settle(); };
const pick = async (name, value) => { const r = radios(name).find((x) => x.value === value); r.checked = true; r.dispatchEvent(new Event('change', { bubbles: true })); await settle(); };
const chosen = (name) => radios(name).find((r) => r.checked).value;
const refresh = async () => { ticks[3000](); await settle(); };
const hidden = (id) => els[id].classes.has('hidden');
const posts = (path) => sent.filter(([p]) => p === '/api/setup/' + path).map(([, body]) => body);
const key = 'made-up-key-0123456789';
// toggle opens the flow of a row, or goes back to the list from it.
const toggle = async (name) => { const open = !hidden(name + '-body'); if (els.main.classes.has('one')) await press('back'); if (!open) await press(name + '-show'); };
const change = async (more) => { Object.assign(state, { boot: state.boot + '+' }, more); await refresh(); await toggle('models'); }; // Change, with this saved
let firstAnswer;
answers['/api/setup/state'] = new Promise((done) => { firstAnswer = done; });
await import('./setup.js');
await settle();
const early = hidden('models-form'); // no field to paste into before the first answer
answers['/api/setup/state'] = state;
firstAnswer(state);
await settle();

test('a refresh keeps an open flow and a typed key; the code is made when Phone opens', async () => {
  assert.deepEqual([early, hidden('models-form'), els.title.textContent], [true, false, 'Sheepdog is running']);
  assert.equal(els.custom.parentElement.className, 'inside', 'Custom shows outside its choice');
  await refresh();
  assert.ok(!asked.some((p) => p.startsWith('/api/pair')), 'a code for a closed row');
  await toggle('phone');
  await refresh();
  assert.deepEqual([hidden('phone-body'), asked.filter((p) => p === '/api/pair').length, focused], [false, 1, 'title']);
  await toggle('models');
  els['gemini-key'].value = 'typed';
  await refresh();
  assert.deepEqual([hidden('phone-body'), hidden('models-body'), els['gemini-key'].value], [true, false, 'typed']);
  await press('back');
  assert.equal(els['gemini-key'].value, '', 'All settings keeps the pasted key');
});

test('a key with a warning is not called accepted', async () => {
  answers['/api/setup/validate'] = { status: 'warn', detail: 'could not read the balance' };
  await type('deepseek-key', key);
  await typingEnds();
  assert.equal(els['deepseek-result'].textContent, '! could not read the balance');
});

const page = () => ['back', 'title-bad'].filter((id) => !hidden(id) && els[id].textContent !== '').concat(['models', 'phone', 'assistants'].filter((n) => els['row-' + n].classes.has('on')), els.title.textContent);
for (const [id, text] of [['back', 'All settings'], ['h-models', 'Models'], ['h-phone', 'Phone']]) els[id].textContent = text; // the stand-in DOM keeps no text of the page

test('one flow has the page for itself; All settings, Back and a save bring the list back, with the focus on its row', async () => {
  assert.deepEqual([page(), els.main.classes.has('one')], [['Sheepdog is running'], false]);
  await press('phone-show');
  assert.deepEqual([page(), els.main.classes.has('one'), location.hash, focused], [['back', 'phone', 'Phone'], true, '#phone', 'title']);
  history.back();
  assert.deepEqual([page(), hidden('phone-body'), focused], [['Sheepdog is running'], true, 'phone-show']);
  await press('models-show');
  await press('back');
  assert.deepEqual([page(), focused, past.length], [['Sheepdog is running'], 'models-show', 1], 'All settings leaves a step behind');
  await press('models-show');
  answers['/api/setup/keys'] = { ok: true };
  state.boot = '1b';
  await press('save-models');
  assert.deepEqual([page(), hidden('models-body'), focused], [['Sheepdog is running'], true, 'models-show']);
});

test('a voice problem opens nothing by itself: the list says it and offers Change, and the open Models flow says it too', async () => {
  state.voice.problem = 'Google rejected the key.';
  await press('phone-show');
  await refresh();
  assert.deepEqual(page(), ['back', 'phone', 'Phone'], 'it is about another flow');
  await press('back');
  assert.deepEqual([page(), hidden('talk-box'), els['models-show'].classes.has('primary')], [['title-bad', 'The voice is not connected'], true, true]);
  await press('models-show');
  assert.deepEqual([page(), els['title-bad'].textContent], [['back', 'title-bad', 'models', 'Models'], state.voice.problem]);
  Object.assign(state, { boot: '2' });
  await press('save-models');
  assert.deepEqual([page(), focused], [['title-bad', 'The voice is not connected'], 'title'], 'a save that did not help');
  state.voice = { provider: 'gemini', status: 'connected' };
  await refresh();
  assert.deepEqual([hidden('talk-box'), els['models-show'].classes.has('primary')], [false, false]);
});

test('All settings puts every choice and field back to what is saved', async () => {
  Object.assign(state, { boot: '3', keys: { gemini: true, anthropic: true }, orchestrator: { on: true, provider: 'anthropic', preset: 'anthropic', model: 'claude-opus-5-6' } });
  await refresh();
  const form = () => JSON.stringify([chosen('voice'), chosen('orch'), chosen('start'), ...els['models-form'].querySelectorAll('input[id], select').map((e) => [e.id, e.value, e.checked])]);
  await toggle('models');
  const saved = form();
  await pick('start', 'opus');
  await pick('start', 'custom');
  await pick('orch', 'other');
  for (const el of els['models-form'].querySelectorAll('input[id]')) await type(el.id, key);
  els['openai-reuse'].checked = true;
  await pick('voice', 'openai');
  await toggle('models');
  await toggle('models');
  assert.equal(form(), saved);
  await typingEnds();
  assert.ok(!posts('validate').some((b) => b.kind === 'openai'), 'a cancelled key was sent');
  answers['/api/setup/keys'] = { error: 'not now' }; // no restart to wait for
  await press('save-models');
  const body = posts('keys').at(-1);
  assert.deepEqual([body.orchestrator, body.anthropic_model, body.voice, body.anthropic_key], ['anthropic', 'claude-opus-5-6', 'gemini', '']);
  await toggle('models');
});

test('there is no way out of Models while a save runs, and its error shows in the open form', async () => {
  let answer;
  answers['/api/setup/keys'] = new Promise((done) => { answer = done; });
  await toggle('models');
  await press('save-models');
  assert.equal(els.back.disabled, true);
  history.back();
  assert.deepEqual([hidden('models-body'), location.hash], [false, '#models']);
  answer({ error: 'Nothing was saved.' });
  await settle();
  assert.deepEqual([hidden('models-body'), els.back.disabled, els['models-msg'].textContent], [false, false, 'Nothing was saved.']);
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
  await toggle('models');
});

test('Phone and Start at login send what their button says', async () => {
  answers['/api/setup/phone'] = { error: 'not now' };
  await toggle('phone');
  await press('phone-disable');
  state.phone.enabled = false;
  await refresh();
  assert.deepEqual([page().at(-1), location.hash], ['Sheepdog is running', ''], 'a flow with nothing left to show');
  await press('phone-enable');
  await press('save-service');
  assert.deepEqual([posts('phone'), posts('service')], [[{ enable: false }, { enable: true }], [{ install: true }]]);
});

test('a first visit asks one question, with the free trial chosen; a pasted key stays when you look at another choice', async () => {
  Object.assign(state, { boot: '5', alerts: [], keys: {}, voice: { provider: 'gemini', setup_needed: true, problem: 'no key' }, orchestrator: { provider: 'gemini', preset: 'gemini' } });
  await refresh();
  assert.deepEqual([els.title.textContent, chosen('start'), els['save-models'].textContent], ['How do you want to use Sheepdog?', 'free', 'Start']);
  await type('gemini-key', key);
  await pick('start', 'recommended');
  await type('deepseek-key', key);
  await refresh();
  assert.deepEqual([els['gemini-key'].value, hidden('deepseek-field'), hidden('anthropic-field')], [key, false, true]);
  els['deepseek-key'].dispatchEvent(Object.assign(new Event('keydown', { bubbles: true }), { key: 'Enter' }));
  await settle();
  const body = posts('keys').at(-1);
  assert.deepEqual([body.voice, body.orchestrator, body.gemini_key, body.deepseek_key], ['gemini', 'deepseek', key, key]);
});

test('a rejected save marks each bad key and puts the cursor in the first', async () => {
  const bad = (name, problem) => ({ name, status: 'fail', problem, detail: 'HTTP 401' });
  answers['/api/setup/keys'] = { error: 'nothing was saved', checks: [bad('gemini key', 'other'), bad('deepseek key', 'rejected')] };
  await press('save-models');
  assert.deepEqual([focused, els['deepseek-key']['aria-invalid'], els['deepseek-result'].textContent], ['deepseek-key', 'true', '✗ DeepSeek rejected this key. Copy the whole key again, or make a new one.']);
  assert.deepEqual([els['gemini-result'].textContent, els['models-msg'].textContent], ['✗ HTTP 401', 'Nothing was saved.']);
});

test('Save and All settings come back when the daemon never answers', async () => {
  Object.assign(state, { keys: { gemini: true, deepseek: true, anthropic: true, vertex: true }, voice: { provider: 'gemini', status: 'connected' } });
  await change({});
  answers['/api/setup/keys'] = 'never';
  await press('save-models');
  assert.deepEqual([els['save-models'].disabled, els.back.disabled, els['models-msg'].textContent], [false, false, 'sheepdog did not answer. Try again.']);
  await toggle('models');
});

test('a new key keeps the saved model; a choice about one model sends that model', async () => {
  answers['/api/setup/keys'] = { error: 'not now' };
  state.vertex.project = 'p';
  const orch = (id, model) => ({ orchestrator: { on: true, provider: id, preset: id, model } });
  for (const [id, card, model, sent] of [['anthropic', 'custom', 'claude-opus-5-6', (b) => b.anthropic_model], ['gemini', 'free', 'gemini-other', (b) => b.gemini_model], ['vertex', 'custom', 'gemini-old', (b) => b.vertex.model]]) {
    await change(orch(id, model));
    assert.deepEqual([chosen('start'), hidden('gemini-key'), els['gemini-saved'].textContent, els['save-models'].textContent], [card, true, '✓ saved', 'Save']);
    if (id !== 'vertex') await press(id + '-replace');
    assert.equal(hidden(id + '-key'), false);
    await type(id + '-key', key);
    await press('save-models');
    const body = posts('keys').at(-1);
    assert.deepEqual([body.orchestrator, sent(body), id === 'vertex' ? body.vertex.key : body[id + '_key']], [id, model, key]);
    if (id === 'anthropic') {
      await pick('start', 'opus');
      await press('save-models');
      assert.equal(posts('keys').at(-1).anthropic_model, 'claude-sonnet-5-6');
    }
    await toggle('models');
  }
});

const failed = (...checks) => ({ error: 'nothing was saved', checks: checks.map((c) => ({ status: 'fail', ...c })) });
const orch = (id, model) => ({ alerts: [], orchestrator: { on: true, provider: id, preset: id, model } });

test('a failed voice test leaves the saved key alone; a bad OpenAI key for the agents shows at its own field', async () => {
  answers['/api/setup/keys'] = failed({ name: 'gemini voice model', detail: 'live-1 did not say a test sentence: connect to wss://voice.test/ws?x=1 failed', fix: 'pick another voice model' });
  state.keys.openai = true;
  await change({ ...orch('gemini'), voice: { provider: 'openai', status: 'connected' } });
  await pick('start', 'free');
  await press('save-models');
  assert.deepEqual([hidden('gemini-key'), els['gemini-saved'].textContent, els['gemini-result'].textContent], [true, '✓ saved', '']);
  assert.equal(els['models-msg'].textContent, 'Nothing was saved. live-1 did not say a test sentence: connect to the voice service failed. Try again, or pick another voice model in Custom.');
  await pick('start', 'custom');
  await press('save-models');
  assert.match(els['models-msg'].textContent, /failed\. Pick another voice model\.$/);
  await pick('voice', 'gemini');
  await pick('orch', 'openai');
  await type('compat-key', key);
  answers['/api/setup/keys'] = failed({ name: 'openai key', problem: 'rejected' });
  await press('save-models');
  assert.deepEqual([els['openai-result'].textContent, focused], ['', 'compat-key']);
  assert.match(els['compat-result'].textContent, /^✗ OpenAI rejected this key/);
  await toggle('models');
  state.voice = { provider: 'gemini', status: 'connected' };
});

test('a slow key check stays with its company when you look at another choice', async () => {
  await change(orch('gemini'));
  await pick('start', 'custom');
  await pick('orch', 'openrouter');
  for (const [answer, want] of [[{ status: 'fail', problem: 'rejected' }, /^✗ OpenRouter rejected/], [{ status: 'ok' }, /accepted/]]) {
    let done;
    answers['/api/setup/validate'] = new Promise((f) => { done = f; });
    await type('compat-key', key);
    await typingEnds();
    await pick('start', 'recommended');
    sent.length = 0;
    done(answer);
    await settle();
    assert.match(els['compat-result'].textContent, want);
    await pick('start', 'custom');
  }
  assert.deepEqual(posts('models').map((b) => b.preset), ['openrouter'], 'its models are not looked for');
  await toggle('models');
});

test('a save while the daemon is away says so in plain words, until it is back', async () => {
  await change(orch('deepseek'));
  answers['/api/setup/keys'] = answers['/api/setup/state'] = 'away';
  await refresh(); // a poll fails before the save
  assert.equal(hidden('offline'), false);
  await press('save-models');
  assert.equal(els['models-msg'].textContent, 'sheepdog is not answering. Try again when it is back.');
  await pick('start', 'opus');
  assert.deepEqual([hidden('anthropic-field'), hidden('deepseek-field')], [false, true]);
  answers['/api/setup/state'] = state;
  await refresh();
  assert.deepEqual([hidden('offline'), els['models-msg'].textContent, chosen('start')], [true, 'Restarts Sheepdog.', 'opus']);
  await toggle('models');
});

test('a model typed in Custom, or saved for OpenRouter, is the one that is sent', async () => {
  answers['/api/setup/keys'] = { error: 'not now' };
  await change(orch('openrouter', 'router/two'));
  await type('compat-key', key);
  await press('save-models');
  assert.deepEqual([els['compat-model'].value, posts('keys').at(-1).compat.model], ['router/two', 'router/two']);
  await toggle('models');
  await change(orch('gemini'));
  await pick('start', 'custom');
  await type('gemini-model', 'gemini-typed');
  await press('save-models');
  assert.equal(posts('keys').at(-1).gemini_model, 'gemini-typed');
  await toggle('models');
});

test('a refused key is asked for again, under what its company may do with your words', async () => {
  await change({ ...orch('deepseek'), alerts: [{ role: 'orchestrator', provider: 'deepseek', problem: 'invalid_key', message: 'Refused.' }] });
  assert.deepEqual([hidden('deepseek-key'), els['deepseek-saved'].textContent, els['deepseek-key']['aria-invalid']], [false, '', 'true']);
  assert.match(els['data-use'].textContent, /^DeepSeek may train/);
  await toggle('models');
});

test('two presses save once, and a saved key does not stay in the page', async () => {
  let done;
  answers['/api/setup/keys'] = new Promise((f) => { done = f; });
  await change(orch('deepseek'));
  await press('deepseek-replace');
  await type('deepseek-key', key);
  const before = posts('keys').length;
  await press('save-models');
  await press('save-models');
  done({ ok: true });
  await settle(); // the daemon is not back yet
  assert.deepEqual([posts('keys').length - before, els['deepseek-key'].value], [1, '']);
  state.boot += '+';
  await settle();
  assert.equal(focused, 'models-show');
});

const link = 'https://x/voice#pair=1&n=home-server';
const pairing = (opens, more) => ({ link, opens: opens + ':7777', via: ['lan', 'tailscale'], expires: '2999-01-01T00:00:00Z', ...more });
const choose = async (group, id) => { for (const el of ['way-lan', 'way-tailscale']) if (el.startsWith(group)) els[el].checked = el === id; els[id].dispatchEvent(new Event('change')); await settle(); };
const pairShown = () => ({ qr: (/via=\w+/.exec(els.qr.src) || [''])[0], opens: els['code-opens'].textContent, warned: !hidden('step-warning'), cert: !hidden('tsnet-box'), ways: !hidden('ways') });

test('one code for the app and the browser: the way picked is the address it opens, and never makes a new code', async () => {
  Object.assign(answers, { '/api/pair': pairing('100.101.102.103'), '/api/pair?via=lan': pairing('192.168.1.20'), '/api/pair?via=tailscale': pairing('100.101.102.103') });
  await change({ phone: { enabled: true, tailscale: true, addresses: [{ kind: 'lan', url: 'https://192.168.1.20:7777' }] } });
  await toggle('phone');
  asked.length = 0;
  assert.deepEqual(pairShown(), { qr: 'via=lan', opens: 'The browser opens 192.168.1.20', warned: true, cert: true, ways: true });
  assert.equal(els['step-done'].textContent, 'The phone says “Connected to home-server”');
  await choose('way', 'way-tailscale');
  assert.deepEqual(pairShown(), { qr: 'via=tailscale', opens: 'The browser opens 100.101.102.103', warned: true, cert: true, ways: true });
  answers['/api/pair?new=1'] = pairing('192.168.1.20');
  await press('new-code');
  assert.equal(pairShown().qr, 'via=tailscale', 'the way picked is forgotten');
  asked.length = 0;
  answers['/api/pair?via=tailscale'] = pairing('home-server.tail1234.ts.net', { trusted: true });
  await choose('way', 'way-tailscale');
  assert.deepEqual(pairShown(), { qr: 'via=tailscale', opens: 'The browser opens home-server.tail1234.ts.net', warned: false, cert: true, ways: true });
  assert.ok(!asked.some((p) => p.includes('new=1')), 'a choice made a new code');
  assert.ok(hidden('get-tailscale'));
});

test('without Tailscale only the Wi-Fi is offered, with how to get it', async () => {
  const wifi = pairing('192.168.1.20', { via: ['lan'] });
  Object.assign(answers, { '/api/pair': wifi, '/api/pair?via=lan': wifi });
  Object.assign(state.phone, { addresses: [], tailscale: false }); // the computer's addresses changed: drawn again without a press
  await refresh();
  assert.deepEqual([pairShown().qr, pairShown().ways, hidden('get-tailscale'), pairShown().cert], ['via=lan', false, false, false]);
});

const boxes = () => [els['phone-connected'].textContent, hidden('code-box'), hidden('not-yours')];
const usedBy = (code_id, device_id, ...devices) => ({ devices, paired: { code_id, device_id } });

test('only the phone that used this code is named, also one paired before; Remove it shows a new code', async () => {
  const [old, laptop] = [{ id: 'a', name: 'Old phone' }, { id: 'b', name: 'Laptop' }];
  const now = (code_id) => { for (const q of ['', '?via=lan', '?new=1']) answers['/api/pair' + q] = pairing('192.168.1.20', { via: ['lan'], code_id }); };
  now('c1');
  answers['/api/devices'] = usedBy('c0', 'a', old);
  await toggle('phone');
  await toggle('phone');
  answers['/api/devices'] = usedBy('c0', 'b', old, laptop); // it came in by another code
  await refresh();
  assert.deepEqual(boxes(), ['', false, true]);
  answers['/api/devices'] = usedBy('c1', 'a', old, laptop); // paired before: it keeps its id
  await refresh();
  assert.deepEqual(boxes(), ['✓ Old phone is connected', true, false]);
  answers['/api/devices'] = usedBy('c9', 'b', old, laptop); // then another pairs, with another code
  await refresh();
  assert.deepEqual(boxes(), ['✓ Old phone is connected', true, false], 'forgotten, and its spent code shown again');
  answers['/api/devices/a'] = 'away';
  await press('remove-new');
  assert.deepEqual([...boxes(), els['remove-msg'].textContent], ['✓ Old phone is connected', true, false, 'Not removed: it is still connected. Try again.']);
  asked.length = 0;
  answers['/api/devices/a'] = {};
  now('c2');
  const removed = press('remove-new');
  answers['/api/devices'] = usedBy('c1', 'a', laptop);
  await removed;
  assert.equal(asked.filter((p) => p === '/api/pair').length, 1, 'the spent code stays');
  assert.deepEqual([asked.includes('/api/devices/a'), asked.includes('/api/devices/b'), ...boxes(), els['remove-msg'].textContent, focused], [true, false, '', false, true, '', 'new-code']);
});

test('no code says why and can be tried again', async () => {
  answers['/api/pair?new=1'] = 'away';
  await press('new-code');
  assert.deepEqual([hidden('code-box'), hidden('code-failed'), els['code-error'].textContent], [true, false, 'No code: Sheepdog did not answer.']);
  answers['/api/pair?new=1'] = { via: ['lan'], error: 'this computer has no such address' };
  await press('code-again');
  assert.deepEqual([hidden('code-failed'), els['code-error'].textContent], [false, 'No code: this computer has no such address']);
  answers['/api/pair?new=1'] = 'never'; // it takes the request and never answers
  await press('code-again');
  assert.deepEqual([hidden('code-failed'), els['code-error'].textContent], [false, 'No code: Sheepdog did not answer.']);
  answers['/api/pair?new=1'] = answers['/api/pair'];
  await press('code-again');
  assert.deepEqual([hidden('code-box'), hidden('code-failed')], [false, true]);
});

test('a late answer does not replace the newer choice', async () => {
  Object.assign(answers, { '/api/pair': pairing('100.101.102.103'), '/api/pair?via=tailscale': pairing('100.101.102.103') });
  await choose('way', 'way-tailscale');
  let late;
  answers['/api/pair'] = new Promise((done) => { late = done; });
  await choose('way', 'way-lan');
  answers['/api/pair'] = pairing('100.101.102.103');
  await choose('way', 'way-tailscale');
  late(pairing('192.168.1.20', { via: ['lan'] }));
  await settle();
  await refresh(); // drawn again from what the page holds
  els['tsnet-on'].dispatchEvent(new Event('change'));
  await settle();
  assert.deepEqual([pairShown().qr, pairShown().opens, hidden('way-tailscale-box')], ['via=tailscale', 'The browser opens 100.101.102.103', false]);
});

test('why there is no certificate stays on the page', async () => {
  Object.assign(answers, { '/api/pair': pairing('100.101.102.103'), '/api/setup/tailscale_https': { error: 'HTTPS is off for your tailnet' } });
  await choose('way', 'way-tailscale');
  els['tsnet-on'].checked = true;
  els['tsnet-on'].dispatchEvent(new Event('change'));
  await settle();
  await refresh();
  assert.deepEqual([els['tsnet-note'].textContent, els['tsnet-on'].checked], ['Not turned on: HTTPS is off for your tailnet', false]);
});

test('Claude Code: the command names the daemon\'s port and computer, and Copy says how it went', async () => {
  const how = async (more) => { Object.assign(answers, more); state.boot += '+'; await refresh(); };
  await how({ '/api/state': 'away' });
  assert.equal(hidden('row-assistants'), true, 'a command without an address');
  answers['/api/state'] = { mcp_url: 'http://127.0.0.1:7801/mcp' };
  answers['/api/hello'] = { computer: { name: 'Studio' } };
  await refresh();
  const loads = asked.filter((p) => p === '/api/state').length;
  await refresh();
  assert.equal(asked.filter((p) => p === '/api/state').length, loads, 'asked again in vain');
  assert.deepEqual([hidden('row-assistants'), els['h-assistants'].textContent, hidden('assistants-body'), els['assistants-show'].textContent, els['cc-computer'].textContent], [false, 'Claude Code', true, 'Show', 'Studio']);
  await toggle('assistants');
  assert.deepEqual([hidden('assistants-body'), els['cc-box'].open], [false, true]);

  const copied = [];
  Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { clipboard: { writeText: async (t) => { copied.push(t); } } } });
  const said = () => ['ask', 'add', 'remove'].map((x) => els['cc-said-' + x].textContent);
  await press('cc-copy-ask');
  await press('cc-copy-add');
  assert.deepEqual([copied[1], said()], ['claude mcp add --scope user --transport http sheepdog http://127.0.0.1:7801/mcp', ['', 'Copied.', '']]);
  navigator.clipboard = undefined; // a page without https
  await press('cc-copy-remove');
  assert.deepEqual(said(), ['', '', 'Could not copy.']);
  await toggle('assistants');
});

test('a link in the open page lands in the flow; All settings then stays on the page', async () => {
  past.push({ hash: '#assistants', state: null });
  window.dispatchEvent(new Event('popstate'));
  await settle();
  assert.deepEqual([page(), hidden('assistants-body'), els['cc-box'].open], [['back', 'assistants', 'Claude Code'], false, true]);
  await press('back');
  await refresh();
  assert.deepEqual([page().at(-1), hidden('assistants-body'), location.hash, past.length], ['Sheepdog is running', true, '', 2]);
  past.pop();
});

test('Assistants: with no gateway the row is for Claude Code; the daemon is not asked again', async () => {
  answers['/api/assistants'] = { http: 503, code: 'files_damaged' };
  state.boot += '+';
  await refresh();
  assert.deepEqual([hidden('claude-web'), hidden('claude-code'), els['h-assistants'].textContent, els['assistants-code'].textContent], [true, false, 'AI personal assistants', 'sheepdog doctor'], 'a damaged list');
  answers['/api/assistants'] = { http: 503, code: 'off' };
  state.boot += '+';
  await refresh();
  const before = asked.filter((p) => p === '/api/assistants').length;
  await refresh();
  assert.deepEqual([els['h-assistants'].textContent, els['assistants-what'].textContent, hidden('claude-code'), hidden('claude-web'), els['assistants-code'].textContent, asked.filter((p) => p === '/api/assistants').length], ['Claude Code', 'Add Sheepdog to Claude Code. It can check on your herdr agents, and hand over the ideas you work out together.', false, true, '', before]);
});

test('Assistants: consent, link, connected, and Disconnect; a refresh changes no open step', async () => {
  const link = 'https://gateway.test/start/k/one';
  const list = (request, ...ids) => { answers['/api/assistants'] = { computer: 'Studio', host: 'gateway.test', offers: ['claude'], request, connections: ids.map((id) => ({ id, assistant: 'claude', since: '2026-12-22T10:42:00Z' })) }; };
  const steps = () => ['ask', 'link', 'on'].filter((s) => !hidden('assistants-' + s)).join();
  const stages = () => ['link', 'allow'].map((s) => els['assistants-stage-' + s].textContent);
  const opened = () => asked.filter((p) => p === '/api/assistants/open').length;
  list();
  state.boot += '+';
  await refresh();
  assert.deepEqual([hidden('claude-web'), hidden('claude-code'), els['assistants-show'].textContent, els['assistants-what'].textContent], [false, false, 'Show', 'Add Sheepdog to Claude.ai or Claude Duet. It can check on your herdr agents, and hand over the ideas you work out together.']);
  await toggle('assistants');
  assert.deepEqual([steps(), els['assistants-host'].textContent, opened(), els['cc-box'].open, hidden('assistants-pick'), hidden('assistants-choice-grok')], ['ask', 'gateway.test', 0, false, true, true], 'nothing opens before the consent');
  assert.match(els['claude-web'].html, /The gateway reads it in passing and stores no questions, answers, plans or files; its code is open source\./);
  answers['/api/assistants/open'] = { http: 503, error: 'the gateway is not answering' };
  await press('assistants-go');
  await refresh();
  assert.deepEqual([steps(), els['assistants-msg'].textContent, els['assistants-go'].disabled], ['ask', 'The gateway is not answering. Try again.', false]);
  answers['/api/assistants/open'] = { link };
  list({ opened_at: 'now' });
  assert.equal(hidden('claude-code'), false);
  await press('assistants-go');
  await refresh();
  const next = 'Not finished yet. In Claude, press Connect, then Allow on the page that opens.';
  assert.deepEqual([steps(), els['assistants-open'].href, els['assistants-msg'].textContent, focused], ['link', link, next, 'assistants-open']);
  assert.equal(els.title.textContent, 'Connect Claude');
  // Claude Free at its limit shows no form and no reason, and the pressed link is used up.
  assert.match(els['claude-web'].html, /<li class="for-claude">Press <b>Continue to Claude<\/b>\.<p[^>]*>No form opens\? Claude Free allows one custom connector\.[^<]*<b>Plugins<\/b>[^]*?new link[^]*?<b>Choose another<\/b>/);
  assert.deepEqual([stages(), hidden('claude-code')], [['✓ Link ready', 'Not allowed yet'], true]);
  await press('back'); // leaving does not cancel it
  await refresh();
  assert.deepEqual([els['assistants-note'].textContent, els['assistants-show'].textContent, els['assistants-what'].textContent], [next, 'Continue', '']);
  await press('assistants-show');
  assert.deepEqual([steps(), els['assistants-open'].href, hidden('assistants-step-open'), els['assistants-note'].textContent], ['link', link, false, '']);
  els['assistants-open'].focus();
  for (const [cls, want] of [['computer', 'Studio'], ['address', 'https://gateway.test/c/']]) assert.deepEqual([...new Set(els['claude-web'].querySelectorAll('.a-' + cls).map((e) => e.textContent))], [want]);
  assert.equal(hidden('assistants-app'), true);
  list({ opened_at: 'now', ended: 'declined' });
  await refresh();
  assert.deepEqual([hidden('assistants-links'), hidden('assistants-retry'), focused], [true, false, 'assistants-retry'], 'a dead link is still offered, or has the focus');
  list({ opened_at: 'then' });
  await press('assistants-retry');
  assert.deepEqual([hidden('assistants-links'), hidden('assistants-retry'), opened()], [false, true, 3]);
  list(undefined, 'c1');
  await refresh();
  assert.deepEqual([steps(), els['assistants-after'].textContent, els['assistants-again'].textContent, hidden('assistants-item-claude'), hidden('assistants-item-grok')], ['on', '✓ Claude is connected.', 'Connect again', false, true]);
  assert.equal(els.title.textContent, 'AI personal assistants');
  await press('back');
  assert.deepEqual([els['assistants-line'].textContent, els['assistants-show'].textContent, focused], ['✓ Claude', 'Show', 'assistants-show']);
  await press('assistants-show');
  await press('assistants-again');
  assert.deepEqual([steps(), hidden('assistants-replaces')], ['ask', false]);
  list({ opened_at: 'now' }, 'c1');
  await press('assistants-go');
  assert.equal(steps(), 'link', 'the old connection is no success');
  list({ assistant: 'claude', opened_at: 'now', ended: 'used' });
  await refresh();
  assert.deepEqual([stages(), els['assistants-msg'].textContent], [['✓ Link ready', '✓ Allowed'], 'Not finished yet: waiting for Claude. Leave its page open.']);
  const now = Date.now;
  Date.now = () => now() + 61000;
  await refresh();
  assert.equal(els['assistants-msg'].textContent, 'You pressed Allow, but Claude did not finish, and the old connection has ended. Start again for a new link.');
  list(undefined, 'c1');
  await toggle('assistants');
  await toggle('assistants');
  assert.deepEqual([steps(), hidden('assistants-retry')], ['link', false], 'Continue does not lead to what the list says');
  await press('assistants-other');
  assert.equal(steps(), 'on', 'Disconnect is out of reach while a sign-in is open');
  Date.now = now;

  let question = '';
  globalThis.confirm = (q) => { question = q; return true; };
  for (const [answer, left, step, want] of [
    ['away', ['c1'], 'on', /^Sheepdog did not answer, so Claude may still be connected/],
    [{}, [], 'ask', /^Disconnected\.$/],
    [{ http: 500, error: 'x' }, [], 'ask', /^Disconnected, but not saved yet/],
  ]) {
    list(undefined, 'c1');
    await refresh();
    answers['DELETE /api/assistants/c1'] = answer;
    list(undefined, ...left);
    await press('assistants-off-claude');
    assert.match(question, /^Disconnect Claude from Studio\?.*waiting plans are declined/);
    assert.match(els['assistants-msg'].textContent, want);
    assert.equal(steps(), step);
  }
});

test('Assistants: with more than one offered the person chooses first; each has its own line and Disconnect', async () => {
  const list = (request, ...who) => { answers['/api/assistants'] = { computer: 'Studio', host: 'gateway.test', offers: ['claude', 'grok', 'muse'], request, connections: who.map((assistant) => ({ id: assistant + '1', assistant, since: '2026-12-22T10:42:00Z' })) }; };
  const steps = () => ['ask', 'link', 'on'].filter((s) => !hidden('assistants-' + s)).join();
  const words = () => [...new Set(els['claude-web'].querySelectorAll('.a-name').map((e) => e.textContent))].join();
  const last = () => sent.filter(([p]) => p === '/api/assistants/open').at(-1)[1];
  const choose = async (id) => { els['assistants-is-' + id].dispatchEvent(new Event('change')); await settle(); };
  const lines = () => ['claude', 'grok', 'muse'].filter((id) => els['assistants-links'].querySelectorAll('.for-' + id).some((li) => !li.classes.has('hidden'))).join();
  answers['/api/assistants/open'] = { link: 'https://gateway.test/start/k/two' };
  list();
  state.boot += '+';
  await refresh();
  if (hidden('assistants-body')) await toggle('assistants');
  assert.match(els['assistants-what'].textContent, /^Add Sheepdog to Claude\.ai or Claude Duet, Grok or Grok Bot, or Meta Muse\./);
  list(undefined, 'claude');
  await refresh();
  assert.deepEqual([steps(), els['assistants-what'].textContent, els['assistants-again'].textContent, hidden('assistants-item-grok')], ['on', '', 'Connect another', true]);
  await press('assistants-again');
  assert.deepEqual([steps(), hidden('assistants-pick'), hidden('assistants-replaces'), words()], ['ask', false, true, 'Grok'], 'not the first that is missing');
  assert.deepEqual([focused, scrolled], ['assistants-is-grok', 'assistants-pick'], 'the choice is out of sight, and Continue would take it');
  list(undefined, 'claude', 'grok'); // on another device
  await refresh();
  assert.deepEqual([words(), hidden('assistants-replaces')], ['Grok', false], 'the choice changed by itself');
  list(undefined, 'claude');
  await refresh();
  await choose('claude');
  assert.deepEqual([hidden('assistants-replaces'), words()], [false, 'Claude']);
  await choose('muse');
  await refresh();
  assert.equal(words(), 'Meta Muse', 'a refresh changes the choice');
  await choose('grok');
  assert.match(els['assistants-plan'].textContent, /Premium/);
  list({ assistant: 'grok', opened_at: 'now' }, 'claude');
  await press('assistants-go');
  assert.deepEqual([steps(), last(), words(), lines()], ['link', { assistant: 'grok' }, 'Grok', 'grok']);
  assert.equal(hidden('assistants-app'), false);
  await press('assistants-retry');
  assert.deepEqual(last(), { assistant: 'grok' }, 'Start again connects another one');
  list(undefined, 'grok', 'claude');
  await refresh();
  assert.deepEqual([steps(), els['assistants-after'].textContent, hidden('assistants-item-grok'), hidden('assistants-item-muse')], ['on', '✓ Grok is connected.', false, true]);
  await press('assistants-again');
  assert.equal(words(), 'Meta Muse', 'the last choice stays after it connected');
  list(undefined, 'grok', 'claude', 'muse');
  await toggle('assistants');
  await toggle('assistants');
  assert.equal(els['assistants-again'].textContent, 'Replace one');
  let question = '';
  globalThis.confirm = (q) => { question = q; return true; };
  answers['DELETE /api/assistants/grok1'] = {};
  list(undefined, 'claude');
  await press('assistants-off-grok');
  assert.match(question, /^Disconnect Grok from/);
  assert.deepEqual([steps(), els['assistants-msg'].textContent, focused, asked.filter((p) => /assistants\/\w+1$/.test(p)).at(-1)], ['on', 'Disconnected.', 'assistants-copy', '/api/assistants/grok1']);
});

test('Assistants: ChatGPT gets an address to copy, Gemini a link that fills its form, each with its own steps', async () => {
  const { mountAssistants } = await import('../static/assistants.js');
  const saved = { ...els }, el = new El('div');
  const state = { computer: 'Studio', host: 'g.test', offers: ['chatgpt', 'gemini'], connections: [] };
  const flow = mountAssistants(el, { fetch: async (path) => ({ status: 200, json: async () => (path.endsWith('/open') ? { link: 'https://g.test/start/k/two' } : state) }) });
  await flow.load();
  assert.match(flow.row().what, /^Add Sheepdog to ChatGPT or OpenAI Dots, or Gemini\./);
  for (const [id, app] of [['chatgpt', true], ['gemini', false]]) {
    state.request = { assistant: id, opened_at: id };
    flow.enter();
    els['assistants-is-' + id].dispatchEvent(new Event('change'));
    els['assistants-go'].dispatchEvent(new Event('click'));
    await settle();
    const shown = ['chatgpt', 'gemini'].filter((x) => el.querySelectorAll('.for-' + x).some((li) => !li.classes.has('hidden')));
    assert.deepEqual([shown, !hidden('assistants-app'), els['assistants-msg'].textContent], [[id], app, `Not finished yet. In ${id === 'gemini' ? 'Gemini, press Agree and continue' : 'ChatGPT, press Continue to Sheepdog'}, then Allow on the page that opens.`]);
    state.connections = [{ id: id + '1', assistant: id, since: '2026-12-23T10:42:00Z' }];
    await flow.load();
    const left = () => /press Connect once more/.test(els['assistants-after'].textContent);
    assert.deepEqual([hidden('assistants-on'), left(), els['assistants-first'].textContent], [false, id === 'gemini', id === 'gemini' ? 'Gemini' : 'ChatGPT'], 'what is left to do in Gemini');
    els['assistants-copy'].dispatchEvent(new Event('click'));
    await settle();
    assert.deepEqual([els['assistants-msg'].textContent !== '', left()], [true, id === 'gemini'], 'Copy took the last step away');
    await flow.load();
    assert.equal(left(), id === 'gemini', 'the next refresh took the last step away');
    state.connections = [];
    await flow.load();
  }
  Object.assign(els, saved);
});

// waiting opens the flow, chooses id and presses Continue; the daemon then has its sign-in, and these connections.
const conn = (id, assistant) => ({ id, assistant, since: '2026-12-22T10:42:00Z' });
const daemon = (request, ...connections) => { answers['/api/assistants'] = { computer: 'Studio', host: 'g.test', offers: ['claude', 'grok', 'gemini'], request, connections }; };
const waiting = async (id, ...connections) => {
  answers['/api/assistants/open'] = { link: 'https://g.test/start/k/one' };
  daemon(undefined, ...connections);
  await refresh();
  if (!els.main.classes.has('one')) await press('assistants-show');
  if (!hidden('assistants-on')) await press('assistants-again');
  els['assistants-is-' + id].dispatchEvent(new Event('change'));
  daemon({ assistant: id, opened_at: new Date().toISOString() }, ...connections);
  await press('assistants-go');
  assert.equal(els.title.textContent, 'Connect ' + { claude: 'Claude', gemini: 'Gemini' }[id]);
};

test('Assistants: one that expires while the list shows is still there behind Continue, with Start again', async () => {
  if (els.main.classes.has('one')) await press('back');
  state.boot += '+';
  await waiting('claude', conn('g1', 'grok'));
  await press('back');
  const now = Date.now;
  Date.now = () => now() + 16 * 60000;
  await refresh();
  assert.deepEqual([els['assistants-show'].textContent, /^Not finished: /.test(els['assistants-note'].textContent)], ['Continue', true]);
  await press('assistants-show');
  assert.deepEqual([els.title.textContent, hidden('assistants-link'), hidden('assistants-retry'), /^Not finished: /.test(els['assistants-msg'].textContent)], ['Connect Claude', false, false, true]);
  await press('assistants-other');
  Date.now = now;
  daemon();
  await refresh();
  await press('back');
});

test('Assistants: Gemini\'s last step is not lost when it connects while the list shows', async () => {
  await waiting('gemini');
  await press('back');
  daemon(undefined, conn('m1', 'gemini'));
  await refresh();
  const left = 'One step is left. Back in Gemini, on “Save your custom app”, press Connect once more.';
  assert.deepEqual([els['assistants-line'].textContent, els['assistants-note'].textContent], ['✓ Gemini', left]);
  await press('assistants-show');
  assert.equal(els['assistants-after'].textContent, '✓ Gemini is connected. ' + left);
  await press('back');
  await press('assistants-show');
  assert.equal(els['assistants-after'].textContent, '', 'it is said once');
  await press('back');
});

test('Assistants: a damaged list says what to run in the open flow too', async () => {
  answers['/api/assistants'] = { http: 503, code: 'files_damaged' };
  state.boot += '+';
  await refresh();
  await press('assistants-show');
  assert.deepEqual(['bad', 'note', 'code'].map((x) => els['assistants-' + x].textContent), ['✗ The list cannot be read.', 'On the computer, run:', 'sheepdog doctor']);
  await press('back');
});

test('a first visit has a way back to a sign-in that waits, and All settings works in Phone while Start saves', async () => {
  const saved = { phone: state.phone, service: state.service, voice: state.voice };
  answers['/api/devices'] = { devices: [] };
  daemon();
  Object.assign(state, { boot: state.boot + '+', phone: { enabled: false, addresses: [] }, service: { supported: true }, voice: { provider: 'gemini', setup_needed: true } });
  await refresh();
  assert.equal(hidden('rows'), true);
  const link = async () => { past.push({ hash: '#assistants', state: null }); window.dispatchEvent(new Event('popstate')); await settle(); };
  await link();
  await press('back');
  assert.equal(focused, 'title', 'the focus is on a button that nobody sees');
  await link();
  await waiting('claude');
  await press('back');
  await refresh();
  assert.deepEqual([hidden('rows'), els['assistants-show'].textContent, focused], [false, 'Continue', 'assistants-show']);

  state.phone = { enabled: true, addresses: [] };
  await refresh();
  let answer;
  answers['/api/setup/keys'] = new Promise((done) => { answer = done; });
  await press('save-models');
  await press('phone-show');
  assert.equal(els.back.disabled, false);
  await press('back');
  assert.equal(els.main.classes.has('one'), false);
  answer({ error: 'Nothing was saved.' });
  await settle();
  Object.assign(state, saved, { boot: state.boot + '+' });
  daemon();
  await refresh();
});

test('an open flow hides the offer of an update, not one that runs and will load the page anew', async () => {
  const { bannerModel } = await import('../static/update-banner.js');
  const [, only] = /body:has\(> \.one\) \.update-banner(.*) \{ display: none; \}/.exec(read('./style.css'));
  const away = [...only.matchAll(/\[data-key\^="([^"]*)"\]/g)].map((m) => m[1]);
  const hides = (u) => !away.length || away.some((x) => bannerModel(u).key.startsWith(x));
  assert.deepEqual([{ available: true, latest: 'v2' }, { restart_pending: true, restart_to: 'v2' }, { state: 'installing', latest: 'v2' }, { state: 'failed', latest: 'v2' }].map(hides), [true, true, false, false]);
});

test('Assistants: every one of them keeps its safety texts', async () => {
  const { mountAssistants } = await import('../static/assistants.js');
  const saved = { ...els };
  for (const [id, name, address] of [['claude', 'Claude', true], ['chatgpt', 'ChatGPT', false], ['grok', 'Grok', false], ['gemini', 'Gemini', true], ['muse', 'Meta Muse', false]]) {
    const el = new El('div'), state = { computer: 'Studio', host: 'g.test', offers: [id], connections: [] };
    const flow = mountAssistants(el, { fetch: async (path) => ({ status: 200, json: async () => (path.endsWith('/open') ? { link: 'https://g.test/start/k/two' } : state) }) });
    await flow.load();
    state.request = { assistant: id, opened_at: 'now' };
    await press('assistants-go');
    assert.deepEqual([hidden('assistants-link'), hidden('assistants-links'), hidden('assistants-step-open')], [false, false, false]);
    const said = (cls) => [...new Set(el.querySelectorAll('.a-' + cls).map((e) => e.textContent))].join();
    const text = el.html.replaceAll('<span class="a-name"></span>', said('name')).replaceAll('<b class="a-computer"></b>', said('computer')).replaceAll('<b class="a-address"></b>', said('address')).replace(/<\/?b>/g, '');
    assert.ok(text.includes('Only for you: whoever opens it can connect their own ' + name + '.'), id + ': only for you');
    assert.ok(el.querySelectorAll('.for-' + id).every((li) => !li.classes.has('hidden')), id + ': a step is hidden');
    const steps = [...text.matchAll(new RegExp('<li class="for-' + id + '">(.*)</li>', 'g'))].map((m) => m[1]);
    assert.ok(steps.some((s) => s === 'Check that the page names Studio, then press Allow.'), id + ': the computer name');
    // A link fills the form of these two. In the others the person pastes the address that our own page shows.
    assert.equal(steps.some((s) => s.includes('address begins with https://g.test/c/')), address, id + ': the address');
  }
  Object.assign(els, saved);
});

test('Assistants: a reload goes on where the sign-in stands, also after its 15 minutes; Disconnect stays in reach', async () => {
  const { mountAssistants } = await import('../static/assistants.js');
  const saved = { ...els };
  const look = async (request, ...connections) => {
    const flow = mountAssistants(new El('div'), { fetch: async () => ({ status: 200, json: async () => ({ computer: 'Studio', host: 'g.test', offers: ['claude', 'grok'], request, connections }) }) });
    await flow.load();
    const listed = flow.row().waits; // what the list says, before anybody opens it
    flow.enter();
    await settle();
    return { flow, listed, step: ['ask', 'link', 'on'].find((s) => !hidden('assistants-' + s)), stages: ['link', 'allow'].map((s) => els['assistants-stage-' + s].textContent), msg: els['assistants-msg'].textContent, steps: !hidden('assistants-links'), link: !hidden('assistants-step-open'), renew: !hidden('assistants-retry') };
  };
  const ago = (min, more) => ({ assistant: 'grok', opened_at: new Date(Date.now() - min * 60000).toISOString(), ...more });
  const old = { id: 'c1', assistant: 'claude', since: '2026-12-22T10:42:00Z' };
  const part = ({ flow, ...rest }) => rest;
  const waits = await look(ago(1));
  assert.deepEqual(part(waits), { listed: 'Grok', step: 'link', stages: ['✓ Link ready', 'Not allowed yet'], msg: 'Not finished yet. In Grok, press Add MCP, then Allow on the page that opens.', steps: true, link: false, renew: true });
  assert.deepEqual([waits.flow.row().waits, waits.flow.row().note], ['Grok', waits.msg]);
  await press('assistants-other');
  assert.deepEqual([hidden('assistants-ask'), waits.flow.row().waits, focused], [false, '', 'assistants-is-claude']);
  assert.deepEqual(part(await look(ago(16))), { listed: 'Grok', step: 'link', stages: ['Link ended', 'Not allowed yet'], msg: 'Not finished: you did not get to Allow, and the link is too old. Start again for a new one.', steps: false, link: false, renew: true });
  assert.deepEqual((await look(ago(2, { ended: 'used' }))).stages, ['✓ Link ready', '✓ Allowed']);
  assert.equal((await look(ago(2, { ended: 'declined' }))).step, 'ask');
  assert.equal((await look(ago(1), old)).step, 'link');
  assert.equal((await look(ago(16), old)).step, 'on', 'Disconnect is out of reach');
  Object.assign(els, saved);
});

test('Assistants: once connected, the plan to try names a folder of this computer', async () => {
  const { mountAssistants } = await import('../static/assistants.js');
  const saved = { ...els };
  const idea = async (spaces) => {
    const flow = mountAssistants(new El('div'), { fetch: async (path) => ({ status: 200, json: async () => (path === '/api/spaces' ? spaces : { computer: 'Studio', host: 'g.test', offers: ['claude'], connections: [{ id: 'c1', assistant: 'claude', since: '2026-12-22T10:42:00Z' }] }) }) });
    await flow.load();
    await settle();
    return els['assistants-idea'].textContent;
  };
  assert.match(await idea({ spaces: [{ path: '/w/notes-app' }] }), /an idea for notes-app\./);
  assert.match(await idea({ spaces: [], folders: [] }), /an idea for my project\./);
  assert.equal(els['assistants-first'].textContent, 'Claude');
  Object.assign(els, saved);
});

test('Assistants: another page may show the same steps, with its own fetch', async () => {
  const { mountAssistants } = await import('../static/assistants.js');
  const mine = new El('div'), saved = { ...els }, calls = [];
  const flow = mountAssistants(mine, { fetch: async (path) => { calls.push(path); return { status: 200, json: async () => ({ computer: 'Studio', host: 'gateway.test', offers: ['claude'], connections: [] }) }; } });
  assert.equal(flow.row(), null, 'a row before the first answer');
  await flow.load();
  assert.deepEqual([calls, flow.row().line, flow.inUse(), hidden('assistants-ask')], [['/api/assistants'], '', false, false]);
  assert.match(mine.html, /<div class="pic"><style>[^<]*<\/style>\s*<div class="pm pm-s" role="img" aria-label="Sheepdog plugs into your AI personal assistant\./, 'the picture, with its words for a screen reader');
  assert.deepEqual([...mine.html.matchAll(/<span class="p-label">([^<]*)<\/span><span class="p-note">([^<]*)<\/span>/g)].map((m) => `${m[1]}: ${m[2]}`), [
    'Claude: Claude.ai or Claude Duet', 'ChatGPT: ChatGPT or OpenAI Dots', 'Grok: Grok or Grok Bot', 'Gemini: gemini.google.com', 'Meta Muse: muse.ai',
  ], 'the cards, in the order and words of README.md');
  assert.deepEqual(Object.keys(mine.on).filter((t) => t.startsWith('animation')), ['animationstart', 'animationend'], 'closing and opening the row plays it again');
  Object.assign(els, saved);
});

test('a reload lands in the flow its address names', async () => {
  past.push({ hash: '#assistants', state: { flow: true } });
  answers['/api/assistants'] = { http: 503, code: 'off' };
  els['cc-box'].open = false;
  let late;
  answers['/api/setup/state'] = new Promise((done) => { late = done; });
  await import('./setup.js?again'); // the page's script anew, on the same elements
  late(state);
  await settle();
  answers['/api/setup/state'] = state;
  assert.deepEqual([page(), hidden('assistants-body'), els['cc-box'].open], [['back', 'assistants', 'Claude Code'], false, true]);
});

test('Assistants: a first visit shows the rows once one is connected, and Revoke points to it', async () => {
  answers['/api/assistants'] = { computer: 'Studio', offers: ['claude'], connections: [{ id: 'c1', assistant: 'claude', since: '2026-12-22T10:42:00Z' }] };
  answers['/api/devices'] = { devices: [] };
  Object.assign(state, { boot: state.boot + '+', phone: { enabled: false, addresses: [] }, service: { supported: true }, voice: { provider: 'gemini', setup_needed: true } });
  await refresh();
  assert.equal(hidden('rows'), false);
  answers['/api/devices'] = { devices: [{ id: 'd1', name: 'Pixel' }] };
  await refresh();
  let question = '';
  globalThis.confirm = (q) => { question = q; };
  els.devices.all().find((e) => e.textContent === 'Revoke').click();
  assert.match(question, /AI personal assistant it connected stays/);
});
