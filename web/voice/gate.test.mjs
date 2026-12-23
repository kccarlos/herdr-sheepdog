// gate.js and the scanner's dialog on stand-in elements: what a browser that is not
// paired can press, and what a scan does to it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createGate } from './gate.js';
import { MSG, parsePairing } from './pairing.js';
import { SAY } from './scan.js';

const LINK = 'https://192.168.1.20:7777/voice#pair=1&d=D1&n=Studio&e=c0de';
const el = () => {
  const on = {}, classes = new Set(), kids = {};
  return { on, kids, hidden: false, textContent: '', value: '', children: [], videoWidth: 1280, videoHeight: 720, srcObject: null,
    classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c), contains: (c) => classes.has(c) },
    addEventListener: (e, f) => { on[e] = f; }, removeEventListener: (e) => { delete on[e]; }, setAttribute() {}, append(...n) { this.children.push(...n); }, appendChild(n) { this.children.push(n); }, remove() { this.gone = true; },
    focus() { el.focused = this; }, querySelector: (s) => (kids[s] ||= el()), showModal() { this.open = true; }, close() { this.open = false; }, play: async () => {}, getContext: () => ({ drawImage() {} }) };
};

// page is /voice in a browser that is not paired; the camera sees text.
function page(t, { origin = 'https://192.168.1.20:7777', secure = true, standalone, text = LINK, enroll = [410, {}], refuse, devices = [{ kind: 'videoinput' }], hash = '', clock = 0 } = {}) {
  const els = { 'auth-start': el() }, dialogs = [], tracks = [], sent = [], timers = [];
  els['auth-start'].classList.add('hidden');
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body, headers: { get: () => new Date(Date.now() + clock).toUTCString() } });
  const doc = { ...el(), hidden: false, body: el(), createElement: (tag) => { const e = el(); if (tag === 'dialog') dialogs.push(e); return e; } };
  const fetch = async (url, init) => {
    if (init?.body) sent.push([url, JSON.parse(init.body)]);
    if (url === '/api/hello') return reply(200, { computer: { id: 'D1', name: 'Studio' } });
    if (url === '/api/devices/enroll') return reply(...enroll);
    if (url === '/api/auth/challenge') return reply(200, { daemon_id: 'D1', nonce: 'n' });
    return reply(200, {});
  };
  const mediaDevices = { enumerateDevices: async () => devices, getUserMedia: async () => {
    if (refuse) throw Object.assign(new Error('no'), { name: refuse });
    const track = { live: true, stop() { this.live = false; }, addEventListener() {} };
    tracks.push(track);
    return { getTracks: () => [track] };
  } };
  const stand = { document: doc, location: new URL(origin + '/voice' + hash), history: { replaceState: (_, __, url) => { location.href = new URL(url, location.href).href; } }, setInterval: (f) => { timers.push(f); return timers.length; }, clearInterval: (id) => { delete timers[id - 1]; }, isSecureContext: secure, navigator: { standalone, mediaDevices }, fetch, BarcodeDetector: class { static getSupportedFormats = async () => ['qr_code']; async detect() { return text ? [{ rawValue: text }] : []; } } };
  for (const [k, value] of Object.entries(stand)) {
    const was = Object.getOwnPropertyDescriptor(globalThis, k);
    Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
    t.after(() => (was ? Object.defineProperty(globalThis, k, was) : delete globalThis[k]));
  }
  const kept = {}, $ = (id) => (els[id] ||= el());
  const authDeps = () => ({ fetch, subtle: crypto.subtle, ua: 'iPhone', touch: 5, now: Date.now, load: async (id) => kept[id], save: async (id, rec) => { kept[id] = rec; }, forget: async () => {} });
  $('auth-choice').classList.add('hidden');
  const { show, choose } = createGate({ $, daemonId: () => 'D1', authDeps });
  if (hash) choose(parsePairing(hash));
  else show('Pair this browser', MSG.pair, true);
  const [button, trouble] = els['auth-scan'].children;
  return { els, doc, dialogs, tracks, sent, kept, button, trouble, timers, choosing: () => !els['auth-choice'].classList.contains('hidden'), seen: (id) => !els[id].hidden };
}

test('a scanned code pairs the browser and is sent only to be enrolled', async (t) => {
  const p = page(t, { enroll: [200, { daemon_id: 'D1', device_id: 'dev-1' }] });
  assert.deepEqual([p.button.hidden, p.seen('auth-other'), p.seen('auth-paste')], [false, true, false]);
  await p.button.on.click();
  assert.deepEqual([p.els['auth-title'].textContent, p.els['auth-start'].classList.contains('hidden'), p.seen('auth-scan')], ['Connected to Studio', false, false]);
  assert.equal(p.kept.D1.deviceId, 'dev-1');
  assert.deepEqual([p.tracks[0].live, p.dialogs[0].open, p.dialogs[0].gone], [false, false, true]);
  assert.equal(el.focused, p.els['auth-start']);
  assert.deepEqual(p.sent.filter(([, body]) => JSON.stringify(body).includes('c0de')).map(([url]) => url), ['/api/devices/enroll']);
  assert.equal(location.hash, '');
});

test('a used or expired code says so as a link does, and another can be scanned', async (t) => {
  const p = page(t);
  await p.button.on.click();
  assert.deepEqual([p.els['auth-title'].textContent, p.els['auth-text'].textContent], ['Could not pair', MSG.used]);
  assert.deepEqual([p.seen('auth-scan'), p.button.hidden, p.tracks[0].live], [true, false, false]);
});

test('without the camera\'s permission the page says why and shows the way to paste', async (t) => {
  const p = page(t, { refuse: 'NotAllowedError', standalone: true });
  assert.equal(p.els['auth-text'].textContent, MSG.pair);
  await p.button.on.click();
  assert.match(p.trouble.textContent, /blocks the camera/);
  assert.deepEqual([p.seen('auth-paste'), p.els['auth-text'].textContent, p.button.hidden], [true, MSG.home, false]);
});

test('Cancel, and leaving the page, stop the camera and close the scanner', async (t) => {
  for (const stop of [(p) => p.dialogs[0].kids['#scan-cancel'].on.click(), (p) => { p.doc.hidden = true; p.doc.on.visibilitychange(); }]) {
    const p = page(t, { text: '' }), done = p.button.on.click();
    while (!p.dialogs[0].kids.video?.srcObject) await new Promise(setImmediate); // the picture is there
    stop(p);
    assert.equal(p.tracks[0].live, false);
    await done;
    assert.deepEqual([p.dialogs[0].gone, p.els['auth-title'].textContent, p.trouble.textContent], [true, 'Pair this browser', '']);
  }
});

test('where no camera can be used there is no button, but the way to paste', async (t) => {
  for (const [how, why] of [[{ secure: false }, SAY.https], [{ origin: 'http://127.0.0.1:7777' }, ''], [{ devices: [{ kind: 'audioinput' }] }, '']]) {
    const p = page(t, how);
    await new Promise(setImmediate);
    assert.deepEqual([p.button.hidden, p.trouble.textContent, p.seen('auth-paste'), p.seen('auth-other')], [true, why, true, false], JSON.stringify(how));
  }
});

// A link opened on an iPhone, whose code works for left minutes by the computer's clock.
const opened = (left, more) => ({ hash: '#pair=1&d=D1&n=Studio&e=c0de&x=' + Math.floor((Date.now() + left * 60_000) / 1000), ...more });
const settled = () => new Promise((r) => { setTimeout(r, 5); });

test('an opened link offers the browser and the app, and uses the code for neither until one is chosen', async (t) => {
  const link = opened(7.5), p = page(t, { ...link, enroll: [200, { daemon_id: 'D1', device_id: 'dev-1' }] });
  await settled();
  assert.deepEqual([p.choosing(), p.els['auth-app'].href, p.els['auth-left'].textContent], [true, 'sheepdog://pair' + link.hash, 'This code works for 8 more minutes.']);
  assert.deepEqual([p.sent, location.hash], [[], link.hash]); // iOS can load the page again after TestFlight
  await p.els['auth-browser'].onclick();
  assert.deepEqual([p.choosing(), location.hash, p.els['auth-title'].textContent], [false, '', 'Connected to Studio']);
  assert.equal(p.timers.filter(Boolean).length, 0);
});

test('a code that ran out while the person was away is taken off the page, which offers a new scan', async (t) => {
  const p = page(t, opened(5)), now = Date.now;
  await settled();
  t.after(() => { Date.now = now; });
  Date.now = () => now() + 6 * 60_000;
  p.doc.on.visibilitychange(); // back from TestFlight
  assert.deepEqual([p.choosing(), location.hash, p.els['auth-title'].textContent, p.els['auth-text'].textContent], [false, '', 'This code has run out', MSG.over]);
  assert.deepEqual([p.seen('auth-scan'), p.els['auth-scan'].children[0].hidden, p.sent], [true, false, []]);
});

test('how long the code works is told by the computer\'s clock, not the phone\'s', async (t) => {
  const p = page(t, opened(65, { clock: 60 * 60_000 })); // the phone is an hour behind
  await settled();
  assert.equal(p.els['auth-left'].textContent, 'This code works for 5 more minutes.');
});
