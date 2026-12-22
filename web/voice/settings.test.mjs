import test from 'node:test';
import assert from 'node:assert/strict';
import { createSettings, muteEnd, settingsPage } from './settings.js';

const evil = '<img src=x onerror=alert(1)>"';
const PROVIDERS = [
  { id: 'gemini', label: 'Gemini Live', available: true, models: [{ id: 'g-1', default: true }, { id: 'g-2' }] },
  { id: 'openai', label: 'GPT-Live', available: false, reason: 'no OPENAI_API_KEY', models: [{ id: 'o-1' }] },
];
const picked = (html, key) => html.split(`data-set="${key}"`)[1].split('</select>')[0].match(/<option value="([^"]*)" selected/)?.[1].replaceAll('&quot;', '"');

test('nothing the computer or a model maker wrote becomes HTML', () => {
  const p = { id: evil, label: evil, available: true, down: evil, models: [{ id: evil, name: evil }] };
  const data = { voice: { provider: evil, model: evil, providers: [p, { ...p, available: false, reason: evil }] }, brain: { provider: evil, model: evil, notice: evil, providers: [p] }, level: { chattiness: evil, levels: [evil] },
    spaces: { spaces: [{ id: evil, name: evil, worktree: true, branch: evil, muted: true, until: '2026-01-02T08:00:00Z' }] }, me: { name: evil } };
  const said = { voice: evil, me: evil, update: evil };
  const html = settingsPage({ data, said, host: evil, app: { version: evil, update: { available: true, latest: evil, how: evil } } })
    + settingsPage({ data: { voice: { failed: evil } }, host: evil });
  assert.ok(!html.includes('<img'));
  assert.ok(!html.includes('&gt;""')); // the quote would end the attribute
});

test('a provider that cannot run says why and offers no model; a model no list has is still the chosen one', () => {
  const html = settingsPage({ data: { voice: { provider: 'gemini', model: 'old', providers: PROVIDERS } }, host: 'h' });
  assert.equal(picked(html, 'voice'), '["gemini","old"]');
  assert.match(html, /<option disabled>no OPENAI_API_KEY/);
  assert.doesNotMatch(html, /o-1/);
});

test('a mute until the morning ends at the next eight on this clock', () => {
  const at = (h) => new Date(2026, 0, 31, h);
  assert.equal(muteEnd('morning', at(7)), at(8).toISOString());
  assert.equal(muteEnd('morning', at(8)), new Date(2026, 1, 1, 8).toISOString());
  assert.equal(muteEnd('hour', at(7)), at(8).toISOString());
  assert.equal(muteEnd('off', at(7)), undefined);
});

// The page on stand-ins. answers: by "METHOD path", a [status, body] or a function that gives one.
async function open(t, more = {}) {
  const on = {}, sent = [], told = [], later = [];
  const body = { innerHTML: '', addEventListener: (type, f) => { on[type] = f; }, contains: () => true, querySelector: () => null, querySelectorAll: () => [] };
  const answers = {
    'GET /api/voice/providers?refresh=1': [200, { provider: 'gemini', model: 'g-1', providers: PROVIDERS }],
    'GET /api/brain/models': [200, { provider: 'gemini', model: 'b-1', models_provider: 'gemini', providers: [{ id: 'gemini', label: 'Gemini', available: true }], models: [{ name: 'b-1', recommended: true }, { name: 'b-tts' }] }],
    'GET /api/settings': [200, { chattiness: 'chatty', levels: ['quiet', 'normal', 'chatty'] }],
    'GET /api/spaces': [200, { spaces: [{ id: 'w:1', name: 'notes', muted: false }, { id: 'w:2', name: 'shop', muted: true }] }],
    'GET /api/devices/self': [200, { id: 'd', name: 'Pixel' }], ...more };
  const doc = { getElementById: (id) => ({ 'settings-body': body, 'update-banner': null }[id] === undefined ? { hidden: true } : id === 'settings-body' ? body : null), activeElement: null, querySelector: () => null, createElement: () => ({ dataset: {}, setAttribute() {}, append() {}, addEventListener() {} }) };
  for (const [k, value] of Object.entries({ document: doc, setTimeout: (f) => { later.push(f); } })) {
    const was = Object.getOwnPropertyDescriptor(globalThis, k);
    Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
    t.after(() => (was ? Object.defineProperty(globalThis, k, was) : delete globalThis[k]));
  }
  const page = { on, sent, told, answers, body, doc, refreshed: 0 };
  page.settled = async () => { for (let i = 0; i < 20; i++) { later.splice(0).forEach((f) => f()); await new Promise((go) => { setImmediate(go); }); } };
  page.state = { host: 'home', appState: { version: 'v1' } };
  page.ui = createSettings({ state: page.state, tell: (text) => told.push(text), refresh: () => { page.refreshed++; }, held: () => page.held, authedFetch: async (url, init = {}) => {
    const method = init.method || 'GET', a = answers[method + ' ' + url];
    if (method !== 'GET') sent.push([url, init.body && JSON.parse(init.body)]);
    const [status, got] = typeof a === 'function' ? await a() : a;
    const r = { ok: status < 300, status, json: async () => got, clone: () => r };
    return r;
  } });
  page.choose = (key, value) => on.change({ target: { dataset: { set: key }, value } });
  page.press = (act, timeStamp = 0, part) => on.click({ timeStamp, target: { closest: () => ({ dataset: { act, part } }) } });
  page.ui.open(true);
  await page.settled();
  return page;
}

test('of choices made quickly after one another only the last is sent', async (t) => {
  const page = await open(t, { 'PUT /api/settings': [200, { chattiness: 'quiet', levels: ['quiet', 'normal', 'chatty'] }] });
  page.choose('level', 'normal');
  page.choose('level', 'quiet');
  assert.equal(picked(page.body.innerHTML, 'level'), 'quiet');
  await page.settled();
  assert.deepEqual(page.sent, [['/api/settings', { chattiness: 'quiet' }]]);
  assert.equal(picked(page.body.innerHTML, 'level'), 'quiet');
  assert.deepEqual(page.told, ['Changed.']);
});

test('a voice that cannot run is not shown as chosen, and the reason stays', async (t) => {
  const page = await open(t, { 'PUT /api/voice/provider': [502, { error: 'no sound came' }] });
  page.choose('voice', '["gemini","g-2"]');
  await page.settled();
  assert.deepEqual(page.sent, [['/api/voice/provider', { provider: 'gemini', model: 'g-2' }]]);
  assert.equal(picked(page.body.innerHTML, 'voice'), '["gemini","g-1"]');
  assert.match(page.body.innerHTML, /Not changed: no sound came/);
});

test('what was read before a choice does not undo it', async (t) => {
  const page = await open(t);
  let slow;
  page.answers['GET /api/settings'] = () => new Promise((go) => { slow = go; });
  page.answers['PUT /api/settings'] = [200, { chattiness: 'quiet', levels: ['quiet', 'chatty'] }];
  page.ui.open(false);
  page.ui.open(true);
  page.choose('level', 'quiet');
  await page.settled();
  slow([200, { chattiness: 'chatty', levels: ['quiet', 'chatty'] }]);
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'quiet');
});

test('a space is muted by its own id, and turned on again', async (t) => {
  const page = await open(t, { 'POST /api/spaces/w%3A1/mute': [200, { space: { id: 'w:1', muted: true, until: '2099-01-02T08:00:00Z' } }], 'POST /api/spaces/w%3A2/mute': [200, { space: { id: 'w:2', muted: false } }] });
  assert.equal(picked(page.body.innerHTML, 'space:w:2'), 'now');
  page.choose('space:w:1', 'hour');
  page.choose('space:w:2', 'on');
  await page.settled();
  assert.deepEqual(page.sent.map(([url, b]) => [url, b.muted, Boolean(b.until)]), [['/api/spaces/w%3A1/mute', true, true], ['/api/spaces/w%3A2/mute', false, false]]);
  assert.deepEqual(['space:w:1', 'space:w:2'].map((key) => picked(page.body.innerHTML, key)), ['now', 'on']);
});

test('the orchestrator offers the models it is known to run', async (t) => {
  const page = await open(t);
  assert.equal(picked(page.body.innerHTML, 'brain'), '["gemini","b-1"]');
  assert.doesNotMatch(page.body.innerHTML, /b-tts/);
});

test('a list that is open is not drawn anew under the finger', async (t) => {
  const page = await open(t);
  page.doc.activeElement = { tagName: 'SELECT', dataset: {} };
  page.state.appState = { version: 'v2' };
  page.ui.paint();
  assert.match(page.body.innerHTML, /v1/);
  page.doc.activeElement = null;
  page.on.focusout();
  await page.settled();
  assert.match(page.body.innerHTML, /v2/);
});

test('how a choice ended shows once the finger is up, though its list still has the keyboard', async (t) => {
  const page = await open(t, { 'PUT /api/settings': [500, { error: 'the disk is full' }] });
  page.doc.activeElement = { tagName: 'SELECT', dataset: {} };
  page.choose('level', 'quiet');
  page.held = true;
  await page.settled();
  assert.doesNotMatch(page.body.innerHTML, /the disk is full/);
  page.held = false;
  page.ui.paint();
  assert.match(page.body.innerHTML, /Not changed: the disk is full/);
});

test('a second tap on Unpair does not confirm it', async (t) => {
  const page = await open(t, { 'DELETE /api/devices/self': [200, { ok: true }] });
  page.press('unpair', 1000);
  page.press('unpair-yes', 1300);
  await page.settled();
  assert.deepEqual(page.sent, []);
  page.press('unpair-yes', 3000);
  await page.settled();
  assert.equal(page.sent.length, 1);
  assert.equal(page.refreshed, 1); // the page finds out that it is signed out
});

test('a part that could not be read says so and can be read again', async (t) => {
  const page = await open(t, { 'GET /api/settings': [503, { error: 'no supervisor' }] });
  assert.match(page.body.innerHTML, /no supervisor/);
  page.answers['GET /api/settings'] = [200, { chattiness: 'chatty', levels: ['chatty'] }];
  page.press('read', 0, 'level');
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'chatty');
});

test('an update that is refused says why, and can be tried again', async (t) => {
  const page = await open(t, { 'POST /api/update': [409, { error: 'the disk is full' }] });
  page.state.appState = { version: 'v1', update: { current: 'v1', latest: 'v2', available: true, can_install: true } };
  page.press('update');
  assert.match(page.body.innerHTML, /Starting the update/);
  await page.settled();
  assert.match(page.body.innerHTML, /Not updated: the disk is full/);
  assert.match(page.body.innerHTML, /data-act="update"/);
});
