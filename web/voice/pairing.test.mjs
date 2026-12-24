// Unit tests for browser pairing: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { webcrypto } from 'node:crypto';
import { onThisComputer, parsePairing, isAppleMobile, deviceName, appLink, signedText, enroll, homeText, pastedLink, signIn, renewSession, classifyWsClose, keyStore, MSG, RELOAD } from './pairing.js';

const hash = '#pair=1&d=DAEMONID&e=c0de&k=PIN&n=Studio+Mac+%26+co&u=100.101.102.103%3A7777&u=192.168.1.20%3A7777';

test('the fragment is read, and anything else is not a pairing link', () => {
  const p = parsePairing(hash);
  assert.deepEqual(p, { daemonId: 'DAEMONID', name: 'Studio Mac & co', pin: 'PIN', code: 'c0de', addresses: ['100.101.102.103:7777', '192.168.1.20:7777'] });
  assert.equal(parsePairing(''), null);
  assert.equal(parsePairing('#foo=1'), null);
  assert.equal(parsePairing('#pair=1&d=x'), null);
});

test('the link the daemon makes now is read, as the app reads it', () => {
  const link = readFileSync(new URL('../../testdata/pair/link.txt', import.meta.url), 'utf8');
  assert.deepEqual(parsePairing(pastedLink(link, 'AAAAAAAAAAAAAAAAAAAAAA').hash), { daemonId: 'AAAAAAAAAAAAAAAAAAAAAA', name: 'Studio Mac & co', pin: 'pin_-x', code: 'c0de', addresses: ['100.101.102.103:7777', '192.168.1.20:7777'] });
});

test('iPhone and iPad are offered the app first; the name comes from the browser', () => {
  const iphone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1';
  const ipadDesktop = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15';
  const android = 'Mozilla/5.0 (Linux; Android 16; Pixel 10) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36';
  assert.equal(isAppleMobile(iphone, 5), true);
  assert.equal(isAppleMobile(ipadDesktop, 5), true);
  assert.equal(isAppleMobile(ipadDesktop, 0), false);
  assert.equal(isAppleMobile(android, 5), false);
  assert.equal(deviceName(android, 5), 'Android · Chrome');
  assert.equal(deviceName(ipadDesktop, 0), 'Mac · Safari');
  assert.equal(deviceName(iphone, 5), 'iPhone · Safari');
  assert.equal(appLink(hash), 'sheepdog://pair#' + hash.slice(1));
});

// fakeDaemon answers enroll, challenge and session like the daemon, and
// checks the signature with the enrolled key.
function fakeDaemon({ codeStatus = 200 } = {}) {
  const calls = [];
  let pub = null;
  const fetch = async (path, init = {}) => {
    calls.push(path);
    const body = init.body ? JSON.parse(init.body) : null;
    const reply = (status, obj) => ({ ok: status < 300, status, json: async () => obj });
    if (path === '/api/devices/enroll') {
      if (codeStatus === 410) return reply(410, { reason: 'code_used' });
      const raw = Uint8Array.from(atob(body.public_key.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0));
      pub = await webcrypto.subtle.importKey('raw', raw, { name: 'ECDSA', namedCurve: 'P-256' }, true, ['verify']);
      assert.equal(body.kind, 'browser');
      assert.equal(body.code, 'c0de');
      return reply(200, { device_id: 'dev1', daemon_id: 'DAEMONID', name: body.name });
    }
    if (path === '/api/auth/challenge') return reply(200, { nonce: 'N1', daemon_id: 'DAEMONID', expires_in: 60 });
    if (path === '/api/auth/session') {
      const sig = Uint8Array.from(atob(body.signature.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0));
      const ok = await webcrypto.subtle.verify({ name: 'ECDSA', hash: 'SHA-256' }, pub, sig, new TextEncoder().encode(signedText('DAEMONID', body.device_id, body.nonce, body.time)));
      return ok && body.client === 'browser' ? reply(200, { ticket: 't' }) : reply(401, { reason: 'bad_signature' });
    }
    return reply(404, {});
  };
  return { fetch, calls };
}

function memStore() {
  const m = new Map();
  return { save: async (k, v) => m.set(k, v), load: async (k) => m.get(k), forget: async (k) => m.delete(k), m };
}

test('a browser enrolls a non-extractable key and signs in with it', async () => {
  const d = fakeDaemon();
  const store = memStore();
  const deps = { fetch: d.fetch, subtle: webcrypto.subtle, ua: 'Mozilla/5.0 (Linux; Android 16) Chrome/140.0', touch: 5, now: () => 1_700_000_000_000, ...store };
  const r = await enroll(parsePairing(hash), deps);
  assert.equal(r.ok, true);
  const rec = store.m.get('DAEMONID');
  assert.equal(rec.deviceId, 'dev1');
  assert.equal(rec.key.extractable, false);
  const s = await signIn('DAEMONID', deps);
  assert.deepEqual(s, { ok: true });
  assert.deepEqual(d.calls, ['/api/devices/enroll', '/api/auth/challenge', '/api/auth/session']);
});

test('a used or expired code says so', async () => {
  const d = fakeDaemon({ codeStatus: 410 });
  const store = memStore();
  const r = await enroll(parsePairing(hash), { fetch: d.fetch, subtle: webcrypto.subtle, ua: '', touch: 0, ...store });
  assert.deepEqual(r, { ok: false, message: MSG.used });
  assert.match(homeText(MSG.used), /used or has expired.*tap Copy the link for the Home Screen app.*paste it here/); // a scan opens Safari
  assert.equal(homeText(MSG.other), MSG.other);
  assert.equal(store.m.size, 0);
});

test('without a saved key there is nothing to sign', async () => {
  const d = fakeDaemon();
  const r = await signIn('DAEMONID', { fetch: d.fetch, subtle: webcrypto.subtle, now: Date.now, ...memStore() });
  assert.deepEqual(r, { ok: false, reason: 'no_key' });
  assert.deepEqual(d.calls, []);
});

test('renewSession refreshes rotated daemon id, gates remote 401 on no_key, and leaves loopback 200 open', async () => {
  const store = memStore();
  // Save a key for OLD_DAEMON only, simulating `sheepdog data clear --all` rotating computer.id to NEW_DAEMON.
  await store.save('OLD_DAEMON', { deviceId: 'dev-old', key: {} });

  let stateStatus = 401;
  const calls = [];
  const deps = {
    subtle: webcrypto.subtle,
    now: Date.now,
    ...store,
    fetch: async (path) => {
      calls.push(path);
      if (path === '/api/hello') return { ok: true, status: 200, json: async () => ({ computer: { id: 'NEW_DAEMON' } }) };
      if (path === '/api/state') return { ok: stateStatus === 200, status: stateStatus, json: async () => ({}) };
      return { ok: false, status: 404, json: async () => ({}) };
    },
  };

  // Remote browser gets 401 on /api/state and has no key for NEW_DAEMON -> shows Pair gate instead of looping.
  const remote = await renewSession('OLD_DAEMON', deps);
  assert.deepEqual(remote, {
    ok: false,
    daemonId: 'NEW_DAEMON',
    gate: { title: 'Pair this browser', text: MSG.pair },
  });
  assert.ok(calls.includes('/api/hello'), 'always refreshes /api/hello even when cachedDaemonId was set');

  // Loopback browser has no key in IndexedDB either, but /api/state returns 200 -> no auth gate!
  stateStatus = 200;
  const local = await renewSession('', deps);
  assert.deepEqual(local, { ok: false, daemonId: 'NEW_DAEMON', gate: null });
});

test('classifyWsClose stops on 4003 device_revoked and re-signs on 4004 session_expired even after onopen', () => {
  assert.deepEqual(
    classifyWsClose({ code: 4003, reason: 'device_revoked', opened: true, handshakeState: 'ready', userDisconnected: false }),
    { action: 'revoked', gate: { title: 'Scan the pairing code again', text: MSG.revoked } },
  );
  assert.deepEqual(
    classifyWsClose({ code: 4004, reason: 'session_expired', opened: true, handshakeState: 'ready', userDisconnected: false }),
    { action: 'resign_reconnect' },
  );
  assert.deepEqual(
    classifyWsClose({ code: 1006, reason: '', opened: false, handshakeState: null, userDisconnected: false }),
    { action: 'resign_reconnect' },
  );
  assert.deepEqual(
    classifyWsClose({ code: 1006, reason: '', opened: true, handshakeState: 'ready', userDisconnected: false }),
    { action: 'reconnect' },
  );
});

test('onThisComputer is true for loopback names only', () => {
  for (const h of ['127.0.0.1:7777', 'localhost:7777', '[::1]:7777']) assert.ok(onThisComputer('http://' + h + '/voice'), h);
  for (const h of ['192.168.1.20:7777', 'studio.example.ts.net', '127.0.0.1.example.com', 'localhost.example.com']) assert.ok(!onThisComputer('https://' + h + '/voice'), h);
});

test('a pasted link counts only when it is a pairing link', () => {
  assert.deepEqual(pastedLink(' https://a:7777/voice#pair=1&d=D&e=c \n', 'D'), { hash: '#pair=1&d=D&e=c' });
  for (const text of ['', 'c0de', 'https://a:7777/voice', 'https://a:7777/voice#agent/x']) assert.deepEqual(pastedLink(text, ''), { message: MSG.notLink });
  assert.deepEqual(pastedLink('https://a:7777/voice#pair=1&d=E&e=c', 'D'), { message: MSG.other });
});

test('a storage that never answers ends after a while, as a page to load again', { timeout: 10_000 }, async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const store = keyStore({ open: () => ({}) }), calls = [];
  const fetch = async (path) => { calls.push(path); return { ok: path === '/api/hello', status: path === '/api/hello' ? 200 : 401, json: async () => ({ computer: { id: 'D1' } }) }; };
  const got = renewSession('D1', { fetch, ...store });
  await new Promise(setImmediate); // it asked for the key
  t.mock.timers.tick(10_000);
  assert.deepEqual(await got, { ok: false, daemonId: 'D1', gate: RELOAD });
  const saved = store.save('D1', {});
  t.mock.timers.tick(10_000);
  await assert.rejects(saved, { message: MSG.store });
  assert.deepEqual(calls, ['/api/hello', '/api/state']);
});

test('a storage that fails locks out only a browser the computer refuses, and hides no removal', async () => {
  const deps = (status) => ({
    now: Date.now, subtle: { sign: async () => new ArrayBuffer(64) },
    load: async () => { throw new Error(MSG.store); }, forget: async () => { throw new Error(MSG.store); },
    fetch: async (path) => {
      if (path === '/api/state' && !status) throw new TypeError('offline');
      if (path === '/api/state') return { ok: status === 200, status };
      if (path === '/api/auth/session') return { ok: false, status: 401, json: async () => ({ reason: 'device_revoked' }) };
      return { ok: true, status: 200, json: async () => ({ computer: { id: 'D1' }, nonce: 'n' }) };
    },
  });
  for (const [status, gate] of [[200, null], [0, null], [401, RELOAD]]) assert.deepEqual(await renewSession('D1', deps(status)), { ok: false, daemonId: 'D1', gate });
  const removed = await renewSession('D1', { ...deps(401), load: async () => ({ deviceId: 'dev-1' }) });
  assert.equal(removed.gate?.text, MSG.revoked);
});
