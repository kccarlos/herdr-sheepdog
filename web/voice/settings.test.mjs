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
async function open(t, more = {}, notify) {
  const on = {}, sent = [], told = [], later = [];
  const body = { innerHTML: '', addEventListener: (type, f) => { on[type] = f; }, contains: () => true, querySelector: (sel) => ({ focus: () => { page.focused = sel; } }), querySelectorAll: () => [] };
  // The computer: what is sent changes what it says the next time.
  const has = { voice: { provider: 'gemini', model: 'g-1' }, brain: { provider: 'gemini', model: 'b-1' }, level: { chattiness: 'chatty' }, spaces: [{ id: 'w:1', name: 'notes', muted: false }, { id: 'w:2', name: 'shop', muted: true }] };
  const mute = (id) => ({ muted, until }) => { Object.assign(has.spaces.find((x) => x.id === id), { muted, until }); return [200, { ok: true }]; };
  const answers = {
    'PUT /api/voice/provider': (b) => { has.voice = b; return [200, {}]; }, 'PUT /api/brain/model': (b) => { has.brain = b; return [200, {}]; }, 'PUT /api/settings': (b) => { has.level = b; return [200, {}]; },
    'POST /api/spaces/w%3A1/mute': mute('w:1'), 'POST /api/spaces/w%3A2/mute': mute('w:2'),
    'GET /api/voice/providers?refresh=1': () => [200, { ...has.voice, providers: PROVIDERS }],
    'GET /api/brain/models': () => [200, { ...has.brain, models_provider: 'gemini', providers: [{ id: 'gemini', label: 'Gemini', available: true, down: has.down }, { id: 'deepseek', label: 'DeepSeek', available: true }], models: [{ name: 'b-1', recommended: true }, { name: 'b-tts' }], error: has.error }],
    'GET /api/brain/models?provider=deepseek': () => [200, { models: has.deepseek || [{ name: 'd-1' }], error: has.error }],
    'GET /api/settings': () => [200, { ...has.level, levels: ['quiet', 'normal', 'chatty'] }],
    'GET /api/spaces': () => [200, { spaces: has.spaces }],
    'GET /api/devices/self': [200, { id: 'd', name: 'Pixel' }], ...more };
  const doc = { getElementById: (id) => ({ 'settings-body': body, 'update-banner': null }[id] === undefined ? { hidden: true, addEventListener() {} } : id === 'settings-body' ? body : null), activeElement: null, addEventListener: (type, f) => { on[type] = f; }, querySelector: () => null, createElement: () => ({ dataset: {}, setAttribute() {}, append() {}, addEventListener() {} }) };
  for (const [k, value] of Object.entries({ document: doc, window: { addEventListener: (type, f) => { on[type] = f; } }, setTimeout: (f) => { later.push(f); } })) {
    const was = Object.getOwnPropertyDescriptor(globalThis, k);
    Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
    t.after(() => (was ? Object.defineProperty(globalThis, k, was) : delete globalThis[k]));
  }
  const page = { on, has, sent, told, answers, body, doc, refreshed: 0 };
  page.settled = async () => { for (let i = 0; i < 20; i++) { later.splice(0).forEach((f) => f()); await new Promise((go) => { setImmediate(go); }); } };
  page.state = { host: 'home', appState: { version: 'v1' } };
  page.ui = createSettings({ state: page.state, tell: (text) => told.push(text), refresh: async () => { page.refreshed++; await page.refresh?.(); }, held: () => page.held, notify, authedFetch: async (url, init = {}) => {
    const method = init.method || 'GET', a = answers[method + ' ' + url];
    if (method !== 'GET') sent.push([url, init.body && JSON.parse(init.body)]);
    if (page.gone) throw new TypeError('gone');
    const [status, got] = typeof a === 'function' ? await a(init.body && JSON.parse(init.body)) : a;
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
  const page = await open(t);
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
  assert.match(page.body.innerHTML, /Not changed: this voice did not speak/);
});

test('what was read before a choice does not undo it', async (t) => {
  const page = await open(t);
  let slow;
  const reads = page.answers['GET /api/settings'];
  page.answers['GET /api/settings'] = () => new Promise((go) => { slow = go; });
  page.ui.open(false);
  page.ui.open(true);
  page.answers['GET /api/settings'] = reads;
  page.choose('level', 'quiet');
  await page.settled();
  slow([200, { chattiness: 'chatty', levels: ['quiet', 'chatty'] }]);
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'quiet');
});

test('a space is muted by its own id, and turned on again', async (t) => {
  const page = await open(t);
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
  page.doc.activeElement = { tagName: 'SELECT', dataset: { set: 'level' } };
  page.choose('level', 'quiet');
  page.held = true;
  await page.settled();
  assert.doesNotMatch(page.body.innerHTML, /the disk is full/);
  page.held = false;
  page.ui.paint();
  assert.match(page.body.innerHTML, /Not changed: the disk is full/);
});

test('the notifications button asks the browser at the press, and says how it ended', async (t) => {
  let on = false, answer;
  const page = await open(t, {}, { view: () => (on ? { text: 'On.', act: 'off' } : { text: 'Off.', act: 'on' }), turn: (to) => new Promise((go) => { answer = () => { on = to; go(); }; }) });
  page.press('notify-on');
  assert.ok(answer, 'the browser must be asked within the press');
  answer();
  await page.settled();
  assert.match(page.body.innerHTML, /On\..*data-act="notify-off"/);
  assert.equal(page.told.at(-1), 'On.');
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
  assert.match(page.body.innerHTML, /Installing sheepdog v2/);
  assert.doesNotMatch(page.body.innerHTML, /data-act="update"/);
  await page.settled();
  assert.match(page.body.innerHTML, /Not updated: the disk is full/);
  assert.match(page.body.innerHTML, /data-act="update"/);
});

test('each choice goes to its own address, and the page shows what the computer says afterwards', async (t) => {
  const page = await open(t);
  page.choose('voice', '["gemini","g-2"]');
  page.choose('brain', '["deepseek","d-1"]');
  page.choose('level', 'normal');
  page.choose('space:w:1', 'off');
  await page.settled();
  assert.deepEqual(page.sent, [['/api/voice/provider', { provider: 'gemini', model: 'g-2' }], ['/api/brain/model', { provider: 'deepseek', model: 'd-1' }], ['/api/settings', { chattiness: 'normal' }], ['/api/spaces/w%3A1/mute', { muted: true }]]);
  assert.deepEqual(['voice', 'brain', 'level', 'space:w:1'].map((key) => picked(page.body.innerHTML, key)), ['["gemini","g-2"]', '["deepseek","d-1"]', 'normal', 'now']);
  assert.doesNotMatch(page.body.innerHTML, /Changing/);
});

test('what a choice changed beside itself is shown too: a second space of the folder, a provider that works again', async (t) => {
  const page = await open(t);
  page.has.down = 'key refused';
  page.on.focus();
  await page.settled();
  assert.match(page.body.innerHTML, /does not work now: key refused/);
  page.answers['PUT /api/brain/model'] = (b) => { Object.assign(page.has, { brain: b, down: '' }); return [200, {}]; };
  page.answers['POST /api/spaces/w%3A1/mute'] = () => { page.has.spaces = page.has.spaces.map((x) => ({ ...x, muted: true })); return [200, {}]; };
  page.has.spaces[1].muted = false;
  page.choose('brain', '["gemini","b-1"]');
  page.choose('space:w:1', 'off');
  await page.settled();
  assert.doesNotMatch(page.body.innerHTML, /does not work now/);
  assert.equal(picked(page.body.innerHTML, 'space:w:2'), 'now');
});

test('after a change without an answer the page shows how it stands, though the list has the keyboard', async (t) => {
  const page = await open(t);
  page.answers['PUT /api/settings'] = (b) => { page.has.level = b; throw new TypeError('lost'); };
  page.doc.activeElement = { tagName: 'SELECT', dataset: { set: 'level' } };
  page.choose('level', 'quiet');
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'quiet');
  assert.match(page.body.innerHTML, /home did not answer\. This is how it stands now/);
  page.answers['PUT /api/settings'] = () => { page.has.level = { chattiness: 'normal' }; return [409, { error: 'busy' }]; };
  page.choose('level', 'chatty');
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'normal'); // somebody else's choice
  assert.match(page.body.innerHTML, /Not changed: busy/);
});

test('a second choice waits for the answer to the first, and the first one\'s end is not shown', async (t) => {
  const page = await open(t);
  const answer = [];
  page.answers['PUT /api/settings'] = (b) => new Promise((go) => { answer.push((r) => { if (r[0] === 200) page.has.level = b; go(r); }); });
  page.choose('level', 'normal');
  await page.settled();
  page.choose('level', 'quiet');
  await page.settled();
  assert.equal(page.sent.length, 1);
  answer[0]([500, { error: 'no' }]);
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'quiet');
  assert.doesNotMatch(page.body.innerHTML, /Not changed/);
  answer[1]([200, {}]);
  await page.settled();
  assert.deepEqual([page.sent.map(([, b]) => b.chattiness), page.has.level.chattiness, picked(page.body.innerHTML, 'level')], [['normal', 'quiet'], 'quiet', 'quiet']);
});

test('back in front, and when the computer is back, the page is read again; while it is away it shows no old values', async (t) => {
  const page = await open(t);
  page.has.level = { chattiness: 'normal' };
  page.on.visibilitychange();
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'normal');
  page.gone = page.state.offline = true;
  page.ui.paint();
  assert.doesNotMatch(page.body.innerHTML, /<select|v1/);
  page.ui.open(false);
  page.ui.open(true);
  page.ui.paint();
  await page.settled();
  assert.doesNotMatch(page.body.innerHTML, /<select|v1/);
  assert.match(page.body.innerHTML, /home does not answer\..*Try again/);
  page.has.level = { chattiness: 'quiet' };
  page.gone = page.state.offline = false;
  page.ui.paint();
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'level'), 'quiet');
});

test('opened again, Settings shows no value and no failure of the last time', async (t) => {
  const page = await open(t, { 'PUT /api/settings': [500, { error: 'the disk is full' }] });
  page.choose('level', 'quiet');
  await page.settled();
  page.ui.open(false);
  page.ui.open(true);
  page.ui.paint();
  assert.doesNotMatch(page.body.innerHTML, /<select|the disk is full/);
  await page.settled();
  assert.doesNotMatch(page.body.innerHTML, /the disk is full/);
});

test('a list of models that could not be fetched says so', async (t) => {
  const page = await open(t);
  Object.assign(page.has, { error: 'timeout', deepseek: [] });
  page.on.focus();
  await page.settled();
  assert.match(page.body.innerHTML, /The list of Gemini could not be fetched now\. It may be old/);
  assert.match(page.body.innerHTML, /label="DeepSeek"><option disabled>The list could not be fetched/);
});

test('Keep it unpairs nothing and gives the keyboard back; Unpair it asks once, and a refusal is shown', async (t) => {
  const page = await open(t, { 'DELETE /api/devices/self': [500, { error: 'the disk is full' }] });
  page.press('unpair', 1000);
  assert.match(page.focused, /unpair-no/);
  page.press('unpair-no', 3000);
  await page.settled();
  assert.deepEqual([page.sent, page.focused], [[], '[data-act=unpair]']);
  page.press('unpair', 5000);
  page.press('unpair-yes', 7000);
  assert.doesNotMatch(page.body.innerHTML, /data-act="unpair/); // no second press while it is on its way
  await page.settled();
  assert.match(page.body.innerHTML, /Not unpaired: the disk is full/);
  assert.match(page.body.innerHTML, /data-act="unpair"/);
});

test('the computer itself has nothing to unpair and is not sent to itself for Setup', () => {
  const page = (local) => settingsPage({ data: { me: { kind: local ? 'local' : 'browser', name: 'Pixel' } }, host: 'home', local });
  assert.doesNotMatch(page(true), /data-act="unpair"|Open Setup on/);
  assert.match(page(false), /data-act="unpair".*Open Setup on home/);
});

test('a voice and an orchestrator that are off are no failure: a quiet line, and Setup only when it can add one', async (t) => {
  const page = await open(t, { 'GET /api/voice/providers?refresh=1': [200, { provider: 'off', providers: [] }], 'GET /api/brain/models': [503, { error: 'the orchestrator is off (no Gemini key)', key: 'GEMINI_API_KEY' }] });
  const says = (voice, more) => { page.state.appState = { version: 'v1', voice, ...more }; page.ui.paint(); return [...page.body.innerHTML.matchAll(/Off (?:on|in)[^<]*/g)].map((m) => m[0]); };
  const add = 'Off on this computer. To add one, open Setup on home.';
  assert.deepEqual(says({ mode: 'off', no_voice: true }), [add, add]);
  assert.doesNotMatch(page.body.innerHTML, /class="bad|Try again|orchestrator is off/);
  assert.deepEqual(says({ mode: 'off' }), ['Off on this computer.', add], 'off for this run only');
  assert.deepEqual(says({ mode: 'off' }, { demo: true }), ['Off in the demo.', 'Off in the demo.']);
  page.answers['GET /api/brain/models'] = [500, { error: 'broken' }];
  page.press('read', 0, 'brain');
  await page.settled();
  assert.match(page.body.innerHTML, /class="bad">broken.*Try again/, 'a failure still says so');
});

test('the demo shows no part of Settings that needs herdr or Setup', async (t) => {
  const page = await open(t, { 'GET /api/spaces': [502, { error: 'herdr: cannot start agents here' }] });
  assert.match(page.body.innerHTML, /Notifications by space.*cannot start agents here.*Keys and other devices/);
  page.state.appState = { version: 'v1', demo: true };
  page.ui.paint();
  assert.doesNotMatch(page.body.innerHTML, /by space|cannot start|Keys and other|Setup/);
});

test('an update is started once, and says Installing until the computer says how it stands', async (t) => {
  const page = await open(t, { 'POST /api/update': [202, { state: 'installing' }] });
  const update = { current: 'v1', latest: 'v2', available: true, can_install: true };
  page.state.appState = { version: 'v1', update };
  let read;
  page.refresh = () => new Promise((go) => { read = go; });
  page.press('update');
  page.press('update');
  await page.settled();
  assert.equal(page.sent.length, 1);
  assert.match(page.body.innerHTML, /Installing sheepdog v2/); // the state read last still offers it
  assert.doesNotMatch(page.body.innerHTML, /data-act="update"/);
  page.state.appState = { version: 'v1', update: { ...update, state: 'installing' } };
  read();
  await page.settled();
  assert.match(page.body.innerHTML, /Installing sheepdog v2/);
});

test('a list opened while the voices are still being read stays open', async (t) => {
  const page = await open(t);
  let voices;
  page.answers['GET /api/voice/providers?refresh=1'] = () => new Promise((go) => { voices = go; });
  page.ui.open(false);
  page.ui.open(true);
  await page.settled();
  assert.match(page.body.innerHTML, /Reading/);
  page.doc.activeElement = { tagName: 'SELECT', dataset: { set: 'level' } };
  const was = page.body.innerHTML;
  voices([200, { provider: 'gemini', model: 'g-2', providers: PROVIDERS }]);
  await page.settled();
  assert.equal(page.body.innerHTML, was);
  page.doc.activeElement = null;
  page.on.focusout();
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'voice'), '["gemini","g-2"]');
});

test('a level picked, then the orchestrator list opened: the end of the first does not close the second', async (t) => {
  const page = await open(t);
  page.doc.activeElement = { tagName: 'SELECT', dataset: { set: 'level' } };
  page.choose('level', 'quiet');
  assert.match(page.body.innerHTML, /Changing/);
  page.doc.activeElement = { tagName: 'SELECT', dataset: { set: 'brain' } };
  const was = page.body.innerHTML;
  await page.settled();
  assert.deepEqual([page.has.level.chattiness, page.body.innerHTML === was], ['quiet', true]);
  page.doc.activeElement = { tagName: 'SELECT', dataset: { set: 'level' } }; // straight to the first again: open too
  page.on.focusout();
  await page.settled();
  assert.equal(page.body.innerHTML, was);
  page.state.offline = true; // this is drawn in any case
  page.ui.paint();
  assert.doesNotMatch(page.body.innerHTML, /<select/);
});

test('how the last choice ended does not stay after a new one', async (t) => {
  const page = await open(t);
  const works = page.answers['PUT /api/settings'];
  page.answers['PUT /api/settings'] = [500, { error: 'the disk is full' }];
  page.choose('level', 'quiet');
  await page.settled();
  assert.match(page.body.innerHTML, /the disk is full/);
  page.answers['PUT /api/settings'] = works;
  page.choose('level', 'normal');
  assert.doesNotMatch(page.body.innerHTML, /the disk is full/);
  await page.settled();
  assert.doesNotMatch(page.body.innerHTML, /the disk is full/);
});

test('keeping the computer awake is sent as on or off, and a computer that cannot do it says why', async (t) => {
  const page = await open(t);
  assert.doesNotMatch(page.body.innerHTML, /awake/, 'a daemon that does not offer it');
  page.has.level = { chattiness: 'chatty', keep_awake: false };
  page.ui.open(false);
  page.ui.open(true);
  await page.settled();
  assert.equal(picked(page.body.innerHTML, 'awake'), 'off');
  page.choose('awake', 'on');
  await page.settled();
  assert.deepEqual(page.sent, [['/api/settings', { keep_awake: true }]]);
  assert.equal(picked(page.body.innerHTML, 'awake'), 'on');
  page.has.level = { chattiness: 'chatty', keep_awake: false, keep_awake_problem: 'systemd-inhibit is not there' };
  page.ui.open(false);
  page.ui.open(true);
  await page.settled();
  assert.match(page.body.innerHTML, /This computer cannot do it: systemd-inhibit is not there/);
  assert.doesNotMatch(page.body.innerHTML, /data-set="awake"/);
});

// Catches: calls switched on without the sheet, and a name for a device that the computer did not tell.
test('the switch of voice calls is there only with them, and says where it was agreed', () => {
  const page = (voice_calls) => settingsPage({ data: { awake: { voice_calls }, me: { id: 'd1', name: 'Pixel' } }, host: 'h' });
  assert.doesNotMatch(page(undefined), /Voice calls/);
  assert.match(page({ on: false }), /aria-checked="false"/);
  assert.match(page({ on: true, at: '2027-01-01T12:00:00Z', device: 'd1' }), /Agreed in this browser.*aria-checked="true"/);
  assert.match(page({ on: true, at: '2027-01-01T12:00:00Z', device: '<d2>' }), /Agreed on another device/);
});
