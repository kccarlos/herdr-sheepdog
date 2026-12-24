// gate.js and the scanner's dialog on stand-in elements: what a browser that is not
// paired can press, and what a scan does to it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createGate, keptLink } from './gate.js';
import { MSG, RELOAD, parsePairing } from './pairing.js';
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
function page(t, { origin = 'https://192.168.1.20:7777', secure = true, standalone, text = LINK, enroll = [410, {}], refuse, devices = [{ kind: 'videoinput' }], hash = '', tab = {}, load } = {}) {
  const els = { 'auth-start': el() }, dialogs = [], tracks = [], sent = [];
  let looks = 0;
  t.after(() => dialogs.forEach((d) => d.kids['#scan-cancel']?.on.click())); // a test that fails must not leave a scan running
  els['auth-start'].classList.add('hidden');
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body });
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
  const stand = { document: doc, location: new URL(origin + '/voice'), sessionStorage: { getItem: (k) => tab[k] ?? null, setItem: (k, v) => { tab[k] = v; }, removeItem: (k) => { delete tab[k]; } }, isSecureContext: secure, navigator: { standalone, mediaDevices }, fetch, BarcodeDetector: class { static getSupportedFormats = async () => ['qr_code']; async detect() { if (++looks > 20) throw new Error('the scan does not end'); return text ? [{ rawValue: text }] : []; } } };
  for (const [k, value] of Object.entries(stand)) {
    const was = Object.getOwnPropertyDescriptor(globalThis, k);
    Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
    t.after(() => (was ? Object.defineProperty(globalThis, k, was) : delete globalThis[k]));
  }
  const kept = {}, $ = (id) => (els[id] ||= el());
  const authDeps = () => ({ fetch, subtle: crypto.subtle, ua: 'iPhone', touch: 5, now: Date.now, load: load || (async (id) => kept[id]), save: async (id, rec) => { kept[id] = rec; }, forget: async () => {} });
  $('auth-choice').classList.add('hidden');
  const { show, choose } = createGate({ $, daemonId: () => 'D1', authDeps });
  if (hash) choose(parsePairing(hash), hash);
  else show('Pair this browser', MSG.pair, true);
  const [button, trouble] = els['auth-scan'].children;
  return { els, doc, dialogs, tracks, sent, kept, button, trouble, choosing: () => !els['auth-choice'].classList.contains('hidden'), seen: (id) => !els[id].hidden };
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
  assert.match(p.trouble.textContent, /blocks the camera\. Press the button again.*settings/);
  assert.deepEqual([p.seen('auth-paste'), p.els['auth-text'].textContent, p.button.hidden], [true, MSG.home, false]);
});

test('Cancel, Esc or Back, and leaving the page stop the camera and close the scanner', async (t) => {
  for (const stop of [(p) => p.dialogs[0].kids['#scan-cancel'].on.click(), (p) => p.dialogs[0].on.cancel(), (p) => { p.doc.hidden = true; p.doc.on.visibilitychange(); }]) {
    const p = page(t, { text: '' }), done = p.button.on.click();
    for (let i = 0; !p.dialogs[0].kids.video?.srcObject; i++) { assert.ok(i < 1e4, 'no picture'); await new Promise(setImmediate); }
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

const HASH = '#pair=1&d=D1&n=Studio&e=c0de';

test('an opened link offers the browser and the app, and uses the code for neither until one is chosen', async (t) => {
  const p = page(t, { hash: HASH, enroll: [200, { daemon_id: 'D1', device_id: 'dev-1' }] });
  assert.deepEqual([p.choosing(), p.els['auth-app'].href, keptLink(), p.sent], [true, 'sheepdog://pair' + HASH, HASH, []]); // kept: iOS may load the page again after TestFlight
  await p.els['auth-browser'].onclick();
  assert.deepEqual([p.choosing(), keptLink(), p.els['auth-title'].textContent], [false, '', 'Connected to Studio']);
});

test('the app used the code: the browser says so and offers a new scan, and the link is gone', async (t) => {
  const p = page(t, { hash: HASH });
  await p.els['auth-browser'].onclick();
  assert.deepEqual([p.choosing(), keptLink(), p.els['auth-text'].textContent, p.seen('auth-scan'), p.els['auth-scan'].children[0].hidden], [false, '', MSG.used, true, false]);
});

test('a kept link is forgotten 10 minutes after it was opened, also when the page was loaded again', (t) => {
  const tab = {}, now = Date.now;
  t.after(() => { Date.now = now; });
  page(t, { hash: HASH, tab });
  Date.now = () => now() + 6 * 60_000;
  page(t, { hash: HASH, tab });
  assert.equal(keptLink(), HASH);
  Date.now = () => now() + 11 * 60_000;
  assert.equal(keptLink(), '');
});

test('while the browser does not open its storage a code is not spent, and a button loads the page again', async (t) => {
  let loads = 0;
  const p = page(t, { load: async () => { throw new Error(MSG.store); } });
  location.reload = () => { loads++; };
  assert.equal(p.seen('auth-reload'), false);
  await p.button.on.click();
  assert.deepEqual([p.els['auth-title'].textContent, p.els['auth-text'].textContent, p.seen('auth-reload'), p.seen('auth-scan'), p.sent], [RELOAD.title, RELOAD.text, true, false, []]);
  p.els['auth-reload'].on.click();
  assert.equal(loads, 1);
});
