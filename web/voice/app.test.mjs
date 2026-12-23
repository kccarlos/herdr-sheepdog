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
    classList: { add: (c) => classes.add(c), remove: (c) => { classes.delete(c); changed(); }, toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)), contains: (c) => classes.has(c) },
    addEventListener: (e, f) => { const before = on[e]; on[e] = before ? (x) => { before(x); f(x); } : f; }, setAttribute() {}, removeAttribute() {}, append() {}, appendChild() {}, remove() {}, focus() {}, showModal() { this.open = true; }, close() { this.open = false; on.close?.({}); }, querySelector: () => null, querySelectorAll: () => [] };
};
const key = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);
// A signature takes as long as it takes. A page waits for its own before it goes: what
// comes after one would reach the next test's page.
const signs = new Set(), sign = crypto.subtle.sign.bind(crypto.subtle);
crypto.subtle.sign = (...a) => { const p = sign(...a); signs.add(p); return p; };
const turns = () => new Promise((resolve) => { let n = 20; const next = () => (n-- ? setImmediate(next) : resolve()); next(); });
let boots = 0;

async function boot(t, origin, { saved = true, questions = 1, turn = [200, { reply: 'Two agents work.' }], ua = '', stored = {}, wide = false, hash = '' } = {}) {
  const els = {}, calls = [], sent = [], answers = [], waits = [], asks = [], sockets = [], keys = [], net = {}, asked = Array.from({ length: questions }, (_, i) => ({ id: 'fask-' + i, kind: 'answer_prompt', question: 'Release?', options: [{ index: 1, label: 'Allow release' }] }));
  let session = false;
  (els['auth-gate'] = el()).classList.add('hidden');
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body });
  const doc = { ...el(), hidden: false, getElementById: (id) => (els[id] ||= el()), createElement: el, body: el(), querySelector: el };
  const idb = { open() {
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
    if (url === '/api/turn') return keys.push(init.headers['Idempotency-Key']), sent.push(JSON.parse(init.body).text), reply(...(net.turn || turn));
    if (url.includes('&before=')) return net.older ? reply(200, net.older) : reply(500, {});
    if (url.startsWith('/api/conversation')) return reply(200, { items: net.items || [], next_before: net.before });
    if (url.startsWith('/api/events')) return reply(200, net.events || []);
    if (url === '/api/feedback') return (net.marks ||= []).push(JSON.parse(init.body)), reply(200, {});
    if (url.startsWith('/api/factory/projects/')) return (init.method === 'POST' ? ((net.posts ||= []).push([url.slice(22), JSON.parse(init.body), init.headers['Idempotency-Key']]), session || net.paired ? reply(...(net.factory || [200, { ok: true }])) : reply(403, { code: 'proof_required', error: 'proof_required' })) : net.graph ? net.graph(url).then((tasks) => reply(200, { tasks })) : reply(200, { tasks: net.tasks || [] }));
    if (url === '/api/state') return reply(200, { factory: net.projects, questions: [...asked], voice: { mode: 'gemini', client: { platform: 'ios' } } });
    if (url === '/api/hello') return reply(200, { computer: { id: 'D1' } });
    if (url === '/api/auth/challenge') return reply(200, { daemon_id: 'D1', nonce: 'n' });
    if (url === '/api/auth/session') return session = true, reply(200, {});
    if (url === '/api/pending/answer') answers.push(JSON.parse(init.body).id);
    if (url === '/api/pending/answer') return session ? reply(200, { ok: true }) : reply(403, { error: 'proof_required: owner asks require a paired device session' });
    return reply(404, {});
  };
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
  const pages = [[null, at.href]], past = { get state() { return pages.at(-1)[0]; }, pushState: (...a) => { pages.push(move(...a)); }, replaceState: (...a) => { pages[pages.length - 1] = move(...a); }, back() { this.go(-1); }, go(by) { pages.length += by; at.href = pages.at(-1)[1]; win.on.popstate({}); } };
  const stand = { document: doc, window: win, location: at, history: past, indexedDB: idb, localStorage: { getItem: (k) => stored[k], setItem: (k, v) => { stored[k] = v; } }, fetch, EventSource: class { constructor() { this.on = {}; net.EventSource = this; } addEventListener(e, f) { this.on[e] = f; } close() {} }, WebSocket, AudioWorkletNode: class { constructor() { Object.assign(this, node()); } },
    navigator: { userAgent: ua, maxTouchPoints: 0, mediaDevices: { getUserMedia } }, setInterval: (f, ms) => { if (ms === 100) net.tick = f; return 0; }, setTimeout: (f, ms) => (ms > 1000 ? (ms === 3000 && (net.held = f), 0) : setImmediate(f)), // no test waits for a clock
    AbortSignal: { timeout() { const c = new AbortController(); waits.push(() => c.abort(new DOMException('late', 'TimeoutError'))); return c.signal; } } };
  win.AudioContext = AudioContext;
  win.matchMedia = () => ({ matches: wide });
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
  await until(() => window.sheepdogVoice);
  const tap = (timeStamp) => els.approvals.on.click({ timeStamp, target: { closest: () => ({ dataset: { pendingId: 'fask-0', optionIndex: '1' } }) } });
  const press = (k, more) => doc.on.keydown({ key: k, target: { tagName: 'BODY' }, preventDefault() {}, ...more });
  const click = (dataset) => els['app-main'].on.click({ target: { closest: (s) => (s === 'button' ? { dataset, closest: () => null } : null) } });
  const look = () => { win.sheepdogVoice.state.lookedAt = 0; net.tick(); }; // time to read the state again
  const settled = turns;
  return { els, calls, sent, keys, answers, asked, waits, asks, sockets, net, doc, tap, until, press, click, look, settled, state: win.sheepdogVoice.state };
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
  assert.match(page.els.error.textContent, /Setup needed/);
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
  assert.equal(page.els.link.textContent, 'No answer');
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
  assert.equal(els['call-cap'].textContent, 'Tap the circle to send');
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
  const kept = new Map(), was = Object.getOwnPropertyDescriptor(globalThis, 'sessionStorage');
  Object.defineProperty(globalThis, 'sessionStorage', { value: { getItem: (k) => kept.get(k), setItem: (k, v) => kept.set(k, v), removeItem: (k) => kept.delete(k) }, configurable: true });
  t.after(() => (was ? Object.defineProperty(globalThis, 'sessionStorage', was) : delete globalThis.sessionStorage));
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
  for (const end of [() => window.on.contextmenu({}), (page) => page.net.held()]) {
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
});
