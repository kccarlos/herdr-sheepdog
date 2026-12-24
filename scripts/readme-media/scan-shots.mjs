// scan-shots.mjs pairs a headless Chromium with the private daemon of scan.sh by its
// camera, on both decoder paths (the browser's own BarcodeDetector, and web/static/qr),
// and saves a picture of each screen: light on the first path, dark on the second.
import { spawn } from 'node:child_process';
import { readFileSync, renameSync, writeFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import encodeQR from '../../web/static/qr/index.js';

const [, , browser, port, work, out] = process.argv, cam = work + '/cam.y4m';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// The camera: a desk, and on it a white card with a QR code of text ('' = the desk alone).
function show(text) {
  const W = 1280, H = 720, y = Buffer.alloc(W * H, 70), uv = Buffer.alloc(W * H / 2, 128);
  if (text) {
    const m = encodeQR(text, 'raw', { ecc: 'low', border: 3 }), px = Math.floor(560 / m.length), x0 = (W - px * m.length) >> 1, y0 = (H - px * m.length) >> 1;
    m.forEach((row, r) => row.forEach((dark, c) => { for (let i = 0; i < px; i++) y.fill(dark ? 25 : 225, (y0 + r * px + i) * W + x0 + c * px, (y0 + r * px + i) * W + x0 + (c + 1) * px); }));
  }
  const frame = Buffer.concat([Buffer.from('FRAME\n'), y, uv]);
  writeFileSync(cam + '.new', Buffer.concat([Buffer.from('YUV4MPEG2 W1280 H720 F10:1 Ip A1:1 C420jpeg\n'), frame, frame, frame]));
  renameSync(cam + '.new', cam);
}
show('');
const chrome = spawn(browser, ['--headless=new', '--user-data-dir=' + work + '/profile', '--remote-debugging-port=9377', '--no-first-run', '--no-default-browser-check', '--use-mock-keychain',
  '--ignore-certificate-errors', '--hide-scrollbars', '--mute-audio', '--use-fake-device-for-media-stream', '--use-file-for-fake-video-capture=' + cam, 'about:blank'], { stdio: 'ignore' });
process.on('exit', () => chrome.kill());
setTimeout(() => { console.error('not done after 5 minutes'); process.exit(1); }, 300_000);
let target;
for (let i = 0; i < 150 && !target; i++) { await sleep(200); target = (await fetch('http://127.0.0.1:9377/json/list').then((r) => r.json()).catch(() => [])).find((t) => t.type === 'page'); }
const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((r) => { ws.onopen = r; });
let id = 0; const waits = new Map(), requests = [];
ws.onmessage = (e) => { const m = JSON.parse(e.data); if (m.id) { waits.get(m.id)(m); waits.delete(m.id); } else if (m.method === 'Network.requestWillBeSent') requests.push(m.params.request); };
const cdp = (method, params = {}) => new Promise((ok, no) => { waits.set(++id, (m) => (m.error ? no(new Error(method + ': ' + m.error.message)) : ok(m.result))); ws.send(JSON.stringify({ id, method, params })); });
const js = async (expression) => { const r = await cdp('Runtime.evaluate', { expression, awaitPromise: true, userGesture: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(expression + ': ' + (r.exceptionDetails.exception?.description || r.exceptionDetails.text)); return r.result.value; };
const T = (s) => `(document.querySelector(${JSON.stringify(s)})?.textContent||'')`;
// A page that still loads has not all its elements: that is "not yet".
const until = async (expr, what) => { for (let i = 0; i < 150; i++) { if (await js(`(()=>{try{return ${expr}}catch{return false}})()`)) return; await sleep(100); } await shot('failed'); throw new Error('never: ' + what + '; the page says: ' + await js('document.body.innerText.slice(0,600)') + '\nlast requests: ' + requests.slice(-12).map((r) => r.method + ' ' + new URL(r.url).pathname).join(', ') + '\nkey store: ' + await js("Promise.race([new Promise((r)=>{const q=indexedDB.open('sheepdog');q.onsuccess=()=>{q.result.close();r('opens')};q.onerror=()=>r('error')}),new Promise((r)=>setTimeout(()=>r('hangs'),2000))])")); };
async function shot(name, format = 'png') { const { data } = await cdp('Page.captureScreenshot', { format, ...(format === 'webp' && { quality: 85 }) }); writeFileSync(out + '/' + name + '.' + format, Buffer.from(data, 'base64')); }
const api = (p) => fetch('http://127.0.0.1:' + port + p).then((r) => r.json());
const code = async () => { const r = await api('/api/pair?new=1'); assert.ok(r.link, r.error); return r.link; };
const devices = async () => (await api('/api/devices')).devices.length;
const ok = (what) => console.log('ok ' + what);

for (const d of ['Page', 'Runtime', 'Network', 'DOM', 'CSS']) await cdp(d + '.enable');
const origin = new URL(await code()).origin, IOS = 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1';
const UA = await js('navigator.userAgent');
await cdp('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
await cdp('Page.addScriptToEvaluateOnNewDocument', { source: "{const g=navigator.mediaDevices?.getUserMedia.bind(navigator.mediaDevices);window.cams=[];if(g)navigator.mediaDevices.getUserMedia=async(c)=>{const s=await g(c);cams.push({audio:c.audio,tracks:s.getTracks()});return s;};const N=window.BarcodeDetector;if(N){window.native=0;const d=N.prototype.detect;N.prototype.detect=function(x){window.native++;return d.call(this,x);};}}" });
const allow = (setting) => cdp('Browser.setPermission', { origin, permission: { name: 'camera' }, setting });
const open = async (url, ua = UA) => { await cdp('Emulation.setUserAgentOverride', { userAgent: ua }); await cdp('Page.navigate', { url: 'about:blank' }); await sleep(200); await cdp('Page.navigate', { url }); };
// Leaves the page first: one that still runs signs in again, and holds its key's database.
const forget = async () => { await cdp('Page.navigate', { url: 'about:blank' }); await cdp('Storage.clearDataForOrigin', { origin, storageTypes: 'all' }); };
const off = async (n) => assert.deepEqual(await js('cams.map(c=>[c.audio,c.tracks.map(t=>t.kind+t.readyState).join()])'), Array(n).fill([false, 'videoended']), 'a camera still runs, or the microphone was asked for');
const press = (sel) => js(`document.querySelector(${JSON.stringify(sel)}).click()`);
const scanning = async (text, says) => { show(text); await press('.scan-btn'); await until(T('#scan-say') + '.includes(' + JSON.stringify(says) + ')', says); };
// Whether sel has a ring with :focus-visible, which Safari gives the title and Chromium only after a key.
const ringed = async (sel) => {
  const { root } = await cdp('DOM.getDocument'), { nodeId } = await cdp('DOM.querySelector', { nodeId: root.nodeId, selector: sel });
  await cdp('CSS.forcePseudoState', { nodeId, forcedPseudoClasses: ['focus-visible'] });
  const ring = await js(`(()=>{const s=getComputedStyle(document.querySelector('${sel}'));return s.outlineStyle!=='none'||s.boxShadow!=='none'})()`);
  await cdp('CSS.forcePseudoState', { nodeId, forcedPseudoClasses: [] });
  return ring;
};
const cancel = async () => { await press('#scan-cancel'); await until("!document.querySelector('dialog.scan')", 'the scanner closes'); };

for (const [path, theme] of [['native', 'light'], ['vendored', 'dark']]) {
  const gone = path === 'vendored' && await cdp('Page.addScriptToEvaluateOnNewDocument', { source: 'delete window.BarcodeDetector' });
  await cdp('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: theme }] });
  await forget(); await allow('granted');
  await open(origin + '/voice');
  await until(T('#auth-title') + "==='Pair this browser'&&document.querySelector('.scan-btn')?.hidden===false", 'the scan button');
  await sleep(400); await shot(theme + '-1-not-paired');
  if (theme === 'dark') await shot('pairing-web-phone', 'webp');
  await scanning('', 'The camera is on'); await sleep(700); await shot(theme + '-2-scanning');
  assert.equal(await js('document.activeElement.id'), 'scan-title');
  assert.deepEqual([await ringed('#scan-title'), await ringed('#scan-cancel')], [false, true], 'a keyboard ring on the title, or none on the button');
  await cancel(); await off(1);
  await scanning('https://example.com/menu', 'not a Sheepdog code'); await sleep(300); await shot(theme + '-3-foreign-code'); await cancel(); await off(2);
  const link = await code(), other = link.replace(/([#&]d=)[^&]+/, '$1AAAAAAAAAAAAAAAAAAAAAA').replace(/([#&]n=)[^&]+/, '$1Studio+Mac');
  await scanning(other, 'This code is for Studio Mac'); await sleep(300); await shot(theme + '-4-other-computer'); await cancel(); await off(3);
  assert.equal(await js('location.pathname+location.hash'), '/voice'); ok(path + ': foreign and other codes are refused, the camera is off after Cancel');
  await allow('denied'); await press('.scan-btn');
  await until("document.querySelector('.scan-trouble').textContent.includes('blocks the camera')&&!document.querySelector('#auth-paste').hidden", 'refused'); await shot(theme + '-5-refused'); ok(path + ': refused, and the paste way');
  await allow('granted');
  const before = await devices(); requests.length = 0;
  show(link); await press('.scan-btn');
  await until(T('#auth-title') + ".startsWith('Connected to')", 'paired by scanning');
  await off(4); await sleep(400); await shot(theme + '-6-paired');
  assert.equal(await devices(), before + 1);
  const secret = new URLSearchParams(link.split('#')[1]).get('e'), kept = await js("JSON.stringify([location.href,history.state,{...localStorage},{...sessionStorage}])");
  assert.deepEqual([requests.filter((r) => r.url.includes(secret)).length, requests.filter((r) => r.postData?.includes(secret)).map((r) => new URL(r.url).pathname), kept.includes(secret)], [0, ['/api/devices/enroll'], false], 'the code went elsewhere');
  const [native, loaded] = await js("[window.BarcodeDetector?window.native:-1, performance.getEntriesByName(location.origin+'/static/qr/decode.js').length]");
  console.log('decoder on the ' + path + ' path: native looks ' + native + ', vendored loaded ' + loaded);
  assert.ok(path === 'native' ? native > 0 && !loaded : native < 0 && loaded, 'not the decoder of this path');
  ok(path + ': a real code scanned in the page pairs, sent only to enroll');
  await press('#auth-start'); await until("document.querySelector('#auth-gate').classList.contains('hidden')", 'Start opens the app'); ok(path + ': Start opens the app');
  // used up
  await forget(); await open(origin + '/voice'); await until("document.querySelector('.scan-btn')?.hidden===false&&" + T('#auth-title') + "==='Pair this browser'", 'again');
  show(link); await press('.scan-btn'); await until(T('#auth-text') + ".includes('already used')", 'used code'); await shot(theme + '-7-used'); ok(path + ': a used code says so');
  // factory
  await forget(); await open(origin + '/factory'); await until("document.querySelector('#gate-scan .scan-btn')&&!document.querySelector('#gate').hidden", 'the factory gate');
  await shot(theme + '-8-factory-not-paired'); show(await code()); await press('#gate-scan .scan-btn'); await until("document.querySelector('#gate').hidden", 'the factory opens'); await off(1); ok(path + ': /factory pairs by scanning');
  // the choice page
  await forget(); const l2 = await code(); await open(l2, IOS); await until("!document.querySelector('#auth-choice').classList.contains('hidden')", 'the choice');
  await sleep(400); await shot(theme + '-9-choice'); assert.equal(await js('location.hash'), '');
  assert.equal(await js('document.documentElement.scrollWidth<=innerWidth'), true);
  await js('window.old=1'); await cdp('Page.reload'); await until("!window.old&&!document.querySelector('#auth-choice').classList.contains('hidden')", 'the choice after a reload');
  await press('#auth-browser'); await until(T('#auth-title') + ".startsWith('Connected to')", 'paired by the choice'); assert.equal(await js('location.hash'), ''); ok(path + ': the choice page survives a reload and pairs');
  // meanwhile the code was used up: here a second one replaced it
  await forget(); await open(await code(), IOS); await until("!document.querySelector('#auth-choice').classList.contains('hidden')", 'the choice'); await code();
  await press('#auth-browser'); await until(T('#auth-text') + ".includes('already used')", 'used up'); await sleep(300); await shot(theme + '-10-used-choice'); ok(path + ': a used code from the choice says so');
  if (gone) await cdp('Page.removeScriptToEvaluateOnNewDocument', gone);
  await cdp('Emulation.setDeviceMetricsOverride', { width: 760, height: 1000, deviceScaleFactor: 1, mobile: false });
  await open('http://127.0.0.1:' + port + '/setup#phone'); await until("document.querySelector('#code-opens')?.textContent.startsWith('The browser opens')", 'the Phone row'); await sleep(500); await shot(theme + '-11-setup-phone');
  assert.deepEqual(await js("['way-lan','way-tailscale'].map((id)=>document.getElementById(id).checked)"), [true, false], 'the Wi-Fi is the choice shown first');
  await cdp('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
}
await open('about:blank');
await js("document.body.style.cssText='margin:0;padding:24px;background:#111;color:#eee;width:max-content';document.body.append(Object.assign(document.createElement('pre'),{id:'pair',style:'margin:0;font:14px/1.2 Menlo,monospace'}))");
await cdp('Emulation.setDeviceMetricsOverride', { width: 860, height: 1000, deviceScaleFactor: 1, mobile: false });
for (const [file, name] of [['pair', 'terminal'], ['compact', 'terminal-compact']]) {
  await js(`document.querySelector('#pair').textContent = ${JSON.stringify(readFileSync(work + '/' + file + '.txt', 'utf8'))}`);
  await shot(name);
}
const gone = new Promise((r) => chrome.on('exit', r));
cdp('Browser.close').catch(() => {}); // and wait: scan.sh removes its profile, which it still writes
await gone;
console.log('all passed');
process.exit(0);
