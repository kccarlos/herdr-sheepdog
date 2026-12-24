// scan.js with a camera and a decoder made here: which codes it takes, and that the
// camera never stays on.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import encodeQR from '../static/qr/index.js';
import * as vendored from '../static/qr/decode.js';
import { SAY, decoder, readCode, scan } from './scan.js';

const HERE = { id: 'D1', name: 'Studio' };
const link = (id, name) => `https://192.168.1.20:7777/voice#pair=1&d=${id}&n=${name}&k=pin&e=c0de&u=192.168.1.20:7777`;

// run scans what sees holds, one text a look, and then nothing; each look may do something.
function run({ sees = [], refuse, hello = async () => HERE, early } = {}) {
  const off = new AbortController(), said = [], asked = [], tracks = [], video = { srcObject: null, play: async () => {} };
  const media = { getUserMedia: async (want) => {
    asked.push(want);
    if (refuse) throw Object.assign(new Error('no'), { name: refuse });
    early?.(off);
    const track = { live: true, stop() { this.live = false; }, addEventListener(_, f) { this.ended = f; } };
    tracks.push(track);
    return { getTracks: () => [track] };
  } };
  const look = async () => {
    if (!sees.length) off.abort(); // a code that is not taken ends the test, not only the scan
    const s = sees.shift(); return typeof s === 'function' ? s({ off, tracks }) || '' : s || ''; };
  const done = scan({ media, video, look, hello, say: (t) => said.push(t), signal: off.signal, pause: 0 });
  return { done, said, asked, tracks, video };
}
const isOff = (r) => { assert.deepEqual([r.tracks.map((t) => t.live), r.video.srcObject], [r.tracks.map(() => false), null]); };

test('this computer\'s code is read, the camera stops, and only the rear camera was asked for', async () => {
  const r = run({ sees: ['', link('D1', 'Studio')] });
  const got = await r.done;
  assert.deepEqual([got.pairing.code, got.pairing.daemonId], ['c0de', 'D1']);
  assert.equal(r.tracks.length, 1);
  isOff(r);
  assert.equal(r.asked[0].audio, false); // the microphone belongs to the call
  assert.equal(r.asked[0].video.facingMode.ideal, 'environment');
  assert.deepEqual(r.said, [SAY.wait, SAY.on]);
});

test('another computer\'s code is named and not taken, and the camera looks on', async () => {
  const r = run({ sees: [link('D2', 'Laptop'), link('D1', 'Studio')] });
  assert.equal((await r.done).pairing.daemonId, 'D1');
  assert.equal(r.said[2], 'This code is for Laptop. Show the code on Studio.');
});

test('any other QR code is called foreign, and the camera looks on', async () => {
  for (const text of ['WIFI:S:home;;', 'https://example.com/#pair', 'https://example.com/voice#pair=1&d=D1', 'c0de']) {
    const r = run({ sees: [text, link('D1', 'Studio')] });
    assert.equal((await r.done).pairing.daemonId, 'D1', text);
    assert.equal(r.said[2], SAY.foreign, text);
  }
});

test('a code is not taken while the computer does not say which one it is', async () => {
  let asks = 0;
  const r = run({ sees: [link('D1', 'Studio'), link('D1', 'Studio')], hello: async () => { if (++asks < 3) throw new Error('away'); return HERE; } });
  assert.equal((await r.done).pairing.code, 'c0de');
  assert.equal(r.said[2], SAY.silent);
  assert.deepEqual(readCode(link('D1', 'Studio'), null), { say: SAY.silent });
});

test('each camera trouble has its own sentence', async () => {
  const words = [];
  for (const [refuse, want] of [['NotAllowedError', /blocks the camera/], ['NotFoundError', /no camera/], ['NotReadableError', /Another app/], ['OddError', /did not start/]]) {
    const { error } = await run({ refuse }).done;
    assert.match(error, want);
    words.push(error);
  }
  assert.equal(new Set(words).size, 4);
});

test('cancel stops the camera at once, also when the browser was still asking', async () => {
  let liveAfterCancel;
  const r = run({ sees: ['', ({ off, tracks }) => { off.abort(); liveAfterCancel = tracks[0].live; return link('D1', 'Studio'); }] });
  assert.equal(await r.done, null); // what was read as the user left is dropped
  assert.equal(liveAfterCancel, false);
  isOff(r);
  const early = run({ early: (off) => off.abort() });
  assert.equal(await early.done, null);
  assert.equal(early.tracks.length, 1);
  isOff(early);
});

test('a camera another app takes, or a decoder that fails, ends the scan with the camera off', async () => {
  const taken = run({ sees: [({ tracks }) => { tracks[0].ended(); }] });
  assert.match((await taken.done).error, /Another app/);
  isOff(taken);
  const broken = run({ sees: [() => { throw new Error('no decoder'); }] });
  assert.match((await broken.done).error, /could not load what reads the code/);
  isOff(broken);
});

test('the browser\'s own decoder is used where it reads QR codes, else ours, which is loaded only then', async () => {
  let loads = 0;
  const kind = (text, formats, fails) => class { static getSupportedFormats = async () => formats; async detect() { if (fails) throw new Error('unavailable'); return text ? [{ rawValue: text }] : []; } };
  const load = async () => (loads++, { BarcodeDetector: kind('ours', ['qr_code']) });
  const read = async (Native) => (await decoder(Native, load))({});
  assert.deepEqual([await read(kind('native', ['qr_code'])), await read(kind('', ['qr_code'])), loads], ['native', '', 0]);
  assert.deepEqual([await read(undefined), loads], ['ours', 1]);
  assert.deepEqual([await read(kind('native', ['ean_13'])), loads], ['ours', 2]);
  assert.deepEqual([await read(kind('native', ['qr_code'], true)), loads], ['ours', 3]);
});

test('our copy of the decoder reads a pairing link', () => {
  const text = link('0123456789abcdef0123456789abcdef', 'Studio') + '&u=100.101.1.1:7777', rows = encodeQR(text, 'raw', { ecc: 'medium', border: 4 });
  const by = 4, side = rows.length * by, data = new Uint8ClampedArray(side * side * 4).fill(255);
  for (let y = 0; y < side; y++) for (let x = 0; x < side; x++) if (rows[Math.floor(y / by)][Math.floor(x / by)]) data.fill(0, (y * side + x) * 4, (y * side + x) * 4 + 3);
  assert.equal(vendored.decodeQR({ width: side, height: side, data }), text);
});
