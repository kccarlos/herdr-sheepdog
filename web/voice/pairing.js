// Browser pairing (dev/design/0008-security.md "Browser or Android
// phone"): the pairing QR is an https link to this page with everything in
// the fragment. The page enrolls a non-extractable WebCrypto P-256 key with
// the one-time code, keeps it in IndexedDB, and signs a challenge for a
// session cookie whenever the daemon asks. Pure helpers plus a flow with
// its effects passed in, so `make test-web` runs it in node.

// parsePairing reads a pairing fragment ("#pair=1&d=…&n=…&k=…&e=…&u=…"),
// or null when the fragment is not one.
export function parsePairing(hash) {
  const raw = String(hash || '').replace(/^#/, '');
  if (!raw) return null;
  const q = new URLSearchParams(raw);
  if (q.get('pair') !== '1') return null;
  const p = { daemonId: q.get('d') || '', name: q.get('n') || '', pin: q.get('k') || '', code: q.get('e') || '', addresses: q.getAll('u') };
  if (!p.daemonId || !p.code) return null;
  return p;
}

// pastedLink reads a pairing link the user pasted: {hash} to open, or {message}.
export function pastedLink(text, daemonId) {
  const hash = String(text).trim().replace(/^[^#]*/, ''), p = parsePairing(hash);
  if (!p) return { message: MSG.notLink };
  return daemonId && p.daemonId !== daemonId ? { message: MSG.other } : { hash };
}

// homeText is text for an app on the iOS Home Screen: the camera opens Safari, so
// there a scan alone does not help.
export const homeText = (text) => ({ [MSG.pair]: MSG.home, [MSG.revoked]: MSG.home, [MSG.used]: MSG.homeUsed }[text] || text);

// isAppleMobile reports an iPhone or iPad browser, where the page offers
// the app first (an iPad in desktop mode reports a Mac with touch).
export function isAppleMobile(ua, touchPoints) {
  const s = String(ua || '');
  if (/iPhone|iPad|iPod/.test(s)) return true;
  return /Macintosh/.test(s) && Number(touchPoints) > 1;
}

// deviceName is the name a browser pairs as: "Mac · Safari",
// "Android · Chrome". The setup page can rename it.
export function deviceName(ua, touchPoints) {
  const s = String(ua || '');
  let os = 'Computer';
  if (/Android/.test(s)) os = 'Android';
  else if (/iPhone/.test(s)) os = 'iPhone';
  else if (/iPad/.test(s) || (/Macintosh/.test(s) && Number(touchPoints) > 1)) os = 'iPad';
  else if (/Macintosh|Mac OS X/.test(s)) os = 'Mac';
  else if (/Windows/.test(s)) os = 'Windows';
  else if (/CrOS/.test(s)) os = 'Chromebook';
  else if (/Linux/.test(s)) os = 'Linux';
  let browser = 'Browser';
  if (/Edg\//.test(s)) browser = 'Edge';
  else if (/Firefox\/|FxiOS\//.test(s)) browser = 'Firefox';
  else if (/Chrome\/|CriOS\//.test(s)) browser = 'Chrome';
  else if (/Safari\//.test(s)) browser = 'Safari';
  return os + ' · ' + browser;
}

// onThisComputer reports a page opened on the computer sheepdog runs on. Only
// there does the typed short code work (pair.go) and /debug answer.
export const onThisComputer = (href) => /^(localhost|127(\.\d+){3}|\[::1\])$/.test(new URL(href).hostname);

// appLink is the link that hands the pairing to the Sheepdog app.
export function appLink(hash) {
  return 'sheepdog://pair#' + String(hash || '').replace(/^#/, '');
}

// signedText is what a device signs for a session; a browser signs an
// empty pin line (it cannot be sure of the certificate it accepted).
export function signedText(daemonId, deviceId, nonce, unix) {
  return ['sheepdog-auth-v1', daemonId, '', deviceId, nonce, String(unix), 'session'].join('\n');
}

export function b64url(bytes) {
  let s = '';
  const b = new Uint8Array(bytes);
  for (let i = 0; i < b.length; i++) s += String.fromCharCode(b[i]);
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

// Messages the page shows.
export const MSG = {
  used: 'This code was already used or has expired. Scan a new one: open the setup page on your computer, or run sheepdog pair.',
  pair: 'Show the pairing code on your computer (its setup page, or sheepdog pair) and scan it with this device\'s camera.',
  home: 'This app keeps its own pairing. Scan the pairing code with the camera, tap Copy the link for the Home Screen app, then come back and paste it here.',
  homeUsed: 'This link was already used or has expired. Scan a new code with the camera, tap Copy the link for the Home Screen app, then paste it here.',
  notLink: 'That is not a pairing link. Show a new code on your computer and copy its link.',
  other: 'That link is for another computer.',
  choose: 'How do you want to use Sheepdog on this device?',
  copied: 'Copied. Now open Sheepdog on the Home Screen, press Paste a link instead, and paste it there.',
  store: 'The browser did not open the storage where this page keeps its pairing.',
  revoked: 'This browser was removed on your computer. Scan the pairing code again to reconnect.',
};

// RELOAD is the gate when that storage fails; its text brings the button to load the page again.
export const RELOAD = { title: 'Reload this page', text: MSG.store };
// RESCAN is the same where a code was just scanned or opened: the reload drops it.
export const RESCAN = { title: RELOAD.title, text: MSG.store + ' Reload the page, then scan the code again.' };

// enroll makes a key, enrolls it with the code and saves it. deps:
// fetch, subtle (crypto.subtle), save(daemonId, record), ua, touch.
// Returns {ok:true} or {ok:false, message}.
export async function enroll(p, deps) {
  const pair = await deps.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);
  const pub = await deps.subtle.exportKey('raw', pair.publicKey);
  const r = await deps.fetch('/api/devices/enroll', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ code: p.code, public_key: b64url(pub), kind: 'browser', name: deviceName(deps.ua, deps.touch) }),
  });
  const body = await r.json().catch(() => ({}));
  if (r.status === 410) return { ok: false, message: MSG.used };
  if (!r.ok) return { ok: false, message: body.error || ('The computer refused (' + r.status + ').') };
  await deps.save(body.daemon_id || p.daemonId, { deviceId: body.device_id, key: pair.privateKey });
  return { ok: true, daemonId: body.daemon_id || p.daemonId };
}

// pairHere enrolls this browser and signs it in, then says so: Start loads
// the page, which is signed in now.
export async function pairHere(pairing, deps, gate, $) {
  // A second link must not make this browser a second device: its saved key still signs in.
  const saved = await signIn(pairing.daemonId, deps).catch(() => ({ ok: false }));
  if (saved.reason === 'no_store') return gate(RESCAN.title, RESCAN.text); // a new key could not be kept, and the code would be spent
  if (saved.ok) {
    const again = onThisComputer(location.href) ? 'sheepdog pair --browser here' : 'sheepdog pair';
    $('auth-start').classList.remove('hidden');
    $('auth-start').addEventListener('click', () => location.reload());
    return gate('Already paired', 'This browser is already paired with ' + (pairing.name || 'this computer') + '. To pair another one, run ' + again + ' on your computer and open the new link there.');
  }
  gate('Pairing…', 'Making this browser\'s key.');
  const r = await enroll(pairing, deps).catch((e) => ({ ok: false, message: String(e && e.message || e) }));
  if (!r.ok) return gate('Could not pair', r.message, true);
  const s = await signIn(r.daemonId, deps).catch(() => ({ ok: false }));
  if (!s.ok) return gate('Could not sign in', 'Paired, but the computer refused the sign-in. Reload the page to try again.');
  $('auth-start').classList.remove('hidden');
  $('auth-start').addEventListener('click', () => location.reload());
  return gate('Connected to ' + (pairing.name || 'this computer'), 'This browser is paired.');
}

// signIn signs a challenge with the saved key for daemonId; the daemon
// answers with the session cookie. Returns {ok, reason?}.
export async function signIn(daemonId, deps) {
  let rec;
  try { rec = await deps.load(daemonId); } catch (_) { return { ok: false, reason: 'no_store' }; }
  if (!rec) return { ok: false, reason: 'no_key' };
  const ch = await (await deps.fetch('/api/auth/challenge', { cache: 'no-store' })).json();
  const now = Math.floor(deps.now() / 1000);
  const sig = await deps.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, rec.key, new TextEncoder().encode(signedText(ch.daemon_id || daemonId, rec.deviceId, ch.nonce, now)));
  const r = await deps.fetch('/api/auth/session', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ device_id: rec.deviceId, nonce: ch.nonce, time: now, signature: b64url(sig), client: 'browser' }),
  });
  if (r.ok) return { ok: true };
  const body = await r.json().catch(() => ({}));
  if (body.reason === 'device_revoked' || body.reason === 'unknown_device') {
    try { await deps.forget(daemonId); } catch (_) { /* the refusal counts, not the storage */ }
  }
  return { ok: false, reason: body.reason || String(r.status) };
}

// renewSession refreshes computer.id from /api/hello and re-signs the session
// cookie with IndexedDB's key. When no key is stored for this daemon (or the storage fails) and
// /api/state answers 401 (a remote browser, or a rotated daemon id after
// `sheepdog data clear --all`), it returns the pairing gate so the page stops
// retrying; on loopback (/api/state 200) or while offline, gate is null.
export async function renewSession(cachedDaemonId, deps) {
  const hello = await deps.fetch('/api/hello', { cache: 'no-store' })
    .then((r) => (r && r.ok ? r.json() : {}))
    .catch(() => ({}));
  const id = (hello && hello.computer && hello.computer.id) || cachedDaemonId || '';
  if (!id) return { ok: false, daemonId: '', gate: null };
  const s = await signIn(id, deps).catch(() => ({ ok: false }));
  if (s.ok) return { ok: true, daemonId: id, gate: null };
  if (s.reason === 'device_revoked' || s.reason === 'unknown_device') {
    return { ok: false, daemonId: id, gate: { title: 'Scan the pairing code again', text: MSG.revoked } };
  }
  if (s.reason === 'no_key' || s.reason === 'no_store') {
    const check = await deps.fetch('/api/state', { cache: 'no-store' }).catch(() => null);
    if (check && check.status === 401) {
      return { ok: false, daemonId: id, gate: s.reason === 'no_store' ? RELOAD : { title: 'Pair this browser', text: MSG.pair } };
    }
  }
  return { ok: false, daemonId: id, gate: null };
}

// classifyWsClose maps a /ws CloseEvent onto the page's next step (4003 =
// device_revoked, 4004 = session_expired; internal/web/auth.go & ws.go).
export function classifyWsClose({ code, reason, opened, handshakeState, userDisconnected }) {
  if (handshakeState === 'rejected' || handshakeState === 'daemon_old') {
    return { action: 'stop' };
  }
  if (code === 4003 || reason === 'device_revoked') {
    return { action: 'revoked', gate: { title: 'Scan the pairing code again', text: MSG.revoked } };
  }
  if (reason === 'replaced') {
    return { action: 'replaced' };
  }
  if (userDisconnected) {
    return { action: 'none' };
  }
  if (!opened || code === 4004 || reason === 'session_expired') {
    return { action: 'resign_reconnect' };
  }
  return { action: 'reconnect' };
}

// keyStore is IndexedDB, keyed by daemon id (a CryptoKey is stored as
// itself; it stays non-extractable). A browser may leave it without any answer: then
// each call fails after STORE_MS.
const STORE_MS = 10_000; // the first open after the browser started took 3.3 s on a slow Mac
export function keyStore(idb) {
  const soon = (work) => {
    let timer;
    return Promise.race([work, new Promise((_, reject) => { timer = setTimeout(() => reject(new Error(MSG.store)), STORE_MS); })]).finally(() => clearTimeout(timer));
  };
  const open = () => new Promise((resolve, reject) => {
    const req = idb.open('sheepdog', 1);
    req.onupgradeneeded = () => req.result.createObjectStore('devices');
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
  const run = async (mode, fn) => {
    const db = await open();
    return new Promise((resolve, reject) => {
      const tx = db.transaction('devices', mode);
      const req = fn(tx.objectStore('devices'));
      tx.oncomplete = () => resolve(req && req.result);
      tx.onerror = () => reject(tx.error);
    });
  };
  return {
    save: (id, rec) => soon(run('readwrite', (s) => s.put(rec, id))),
    load: (id) => soon(run('readonly', (s) => s.get(id))),
    forget: (id) => soon(run('readwrite', (s) => s.delete(id))),
  };
}
