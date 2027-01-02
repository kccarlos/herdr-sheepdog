// The live terminal: what goes over /term, and what a screen looks like after it.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { Terminal } from '../static/xterm/xterm.mjs';
import { Unicode11Addon } from '../static/xterm/addon-unicode11.mjs';
import { createLive, newTerminal, withCtrl } from './terminal.js';

const FIXTURES = new URL('../../ios/Tests/SheepdogKitTests/Terminal/', import.meta.url);
const turn = () => new Promise((r) => setImmediate(r));

// Bytes a real herdr sent, and the screen herdr says they make: a wrong width
// shifts the rest of the line.
for (const name of ['width', 'width-diff', 'width-narrow', 'burst', 'colour']) {
  test('a screen of herdr is drawn as herdr sees it: ' + name, async () => {
    const frames = readFileSync(new URL(name + '.jsonl', FIXTURES), 'utf8').trim().split('\n').map((l) => JSON.parse(l));
    const { width, height } = frames.at(-1);
    const term = newTerminal({ Terminal, Unicode11Addon }, { cols: width, rows: height });
    for (const f of frames) await new Promise((r) => { term.write(Buffer.from(f.bytes, 'base64'), r); });
    const lines = Array.from({ length: height }, (_, i) => term.buffer.active.getLine(i).translateToString(true).trimEnd());
    assert.equal(lines.join('\n').trimEnd(), readFileSync(new URL(name + '.visible.txt', FIXTURES), 'utf8').trimEnd());
  });
}

function clipboard(t, readText) {
  const was = Object.getOwnPropertyDescriptor(globalThis, 'navigator');
  Object.defineProperty(globalThis, 'navigator', { value: { clipboard: { readText } }, configurable: true });
  t.after(() => Object.defineProperty(globalThis, 'navigator', was));
}

/** createLive over a socket and a terminal that note what they are given. */
async function page(t, { hc = true, kept = {}, touch = false, real = false, ...more } = {}) {
  const sockets = [], on = {}, timers = [];
  let changed;
  let term;
  class FakeTerminal {
    constructor(options) { term = this; Object.assign(this, { options, cols: 80, rows: 24, wrote: [], scrolled: 0, modes: { applicationCursorKeysMode: false, mouseTrackingMode: 'none' }, buffer: { active: { type: 'normal', cursorX: 0, cursorY: 0 } }, unicode: { register() {} } }); }
    open() {}
    onData(f) { this.type = f; }
    attachCustomKeyEventHandler(f) { this.key = f; }
    paste(s) { this.type(s); }
    reset() { this.wrote = []; }
    resize(cols, rows) { Object.assign(this, { cols, rows }); }
    write(data) { this.wrote.push(typeof data === 'string' ? data : new TextDecoder().decode(data)); }
    scrollLines(n) { this.scrolled += n; }
    hasSelection() { return false; }
  }
  class RealTerminal extends Terminal {
    constructor(options) { super(options); term = this; }
    open() {}
  }
  class FakeSocket {
    readyState = 1; said = []; typed = [];
    constructor(url) { this.url = url; sockets.push(this); }
    send(m) { if (typeof m === 'string') this.said.push(JSON.parse(m)); else this.typed.push([m[0], m[1] << 8 | m[2], new TextDecoder().decode(m.slice(3))]); }
    close() { this.closed = true; }
    tell(type, m) { this.onmessage({ data: JSON.stringify({ type, ...m }) }); }
    open(m) { this.onopen(); this.tell('term-ready', {}); this.tell('term-opened', { ch: 1, cols: 80, rows: 24, ...m }); }
    frame(seq, text, { full = false, ch = 1, cols = 80, rows = 24 } = {}) {
      const body = new TextEncoder().encode(text), v = new DataView(new ArrayBuffer(12 + body.length));
      v.setUint8(0, 1); v.setUint16(1, ch); v.setUint32(3, seq); v.setUint16(7, cols); v.setUint16(9, rows); v.setUint8(11, full ? 1 : 0);
      new Uint8Array(v.buffer, 12).set(body);
      this.onmessage({ data: v.buffer });
    }
  }
  const drawn = { get offsetWidth() { return term.cols * 8; }, get offsetHeight() { return term.rows * 16; }, getBoundingClientRect: () => ({ left: 0, top: 0 }) };
  const box = { offsetWidth: 644, offsetHeight: 388, // 80 by 24, and the edge
    get clientWidth() { return this.offsetWidth - (this.bar ? 15 : 0); }, get clientHeight() { return this.offsetHeight; }, classList: { toggle() {} },
    scrollLeft: 0, scrollTop: 0, querySelector: () => drawn, appendChild: (x) => x, addEventListener: (e, f) => { on[e] = f; } };
  const stand = {
    location: { origin: 'https://sheepdog.test' }, window: { innerWidth: 1440, innerHeight: 900, ResizeObserver: true, matchMedia: () => ({ matches: touch }) }, WebSocket: FakeSocket,
    ResizeObserver: class { constructor(f) { changed = f; } observe() {} },
    localStorage: { getItem: (k) => kept[k] ?? null, setItem: (k, v) => { kept[k] = v; } },
    getComputedStyle: () => ({ fontFamily: 'mono', color: 'red' }),
    document: { createElement: () => ({ style: {}, remove() {}, getContext: () => ({ fillRect() {}, getImageData: () => ({ data: [1, 2, 3, 255] }) }) }) },
    setTimeout: (f, ms) => timers.push({ f, ms }), clearTimeout: (id) => { if (timers[id - 1]) timers[id - 1].f = null; },
  };
  const was = Object.fromEntries(Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  t.after(() => { for (const k of Object.keys(was)) { if (was[k]) Object.defineProperty(globalThis, k, was[k]); else delete globalThis[k]; } });
  const live = createLive({ box, core: () => hc, changed() {}, load: async () => (real ? { Terminal: RealTerminal, Unicode11Addon } : { Terminal: FakeTerminal, Unicode11Addon: class { activate() {} } }), ...more });
  live.show('p1');
  await turn();
  /** The box gets this size in a few steps, and comes to rest. */
  const size = (w, h) => { for (const part of [.9, .95, 1]) { Object.assign(box, { offsetWidth: w * part, offsetHeight: h * part }); changed(); } for (const x of timers) { const f = x.ms === 150 && x.f; if (f) { x.f = null; f(); } } };
  return { live, sockets, on, timers, box, size, term: () => term, wheel: (deltaY) => { const e = { deltaY, deltaX: 0, deltaMode: 0, clientX: 20, clientY: 40, preventDefault() {}, stopPropagation() { this.kept = true; } }; on.wheel(e); return e; } };
}

test('an agent is opened at the size of the window, as in the app', async (t) => {
  const { live, sockets: [s], term } = await page(t);
  s.open();
  const { cols, rows, keep_size } = s.said[1];
  assert.deepEqual({ cols, rows, keep_size }, { cols: 80, rows: 24, keep_size: undefined });
  assert.deepEqual([live.on('own'), term().options.fontSize, s.said.length], [false, 13, 2], 'and is not resized again');
});

test('the terminal follows the window, once when it comes to rest', async (t) => {
  for (const [hc, times] of [[true, 2], [false, 1]]) { // herdr-core repaints when it is asked for the same size
    const { sockets: [s], size, term } = await page(t, { hc });
    s.open();
    const to = (cols, rows) => Array(times).fill({ type: 'term-resize', ch: 1, cols, rows });
    size(484, 324);
    assert.deepEqual(s.said.slice(2), to(60, 20));
    size(644, 388); // back before the answer came
    assert.deepEqual(s.said.slice(2 + times), to(80, 24));
    size(646, 389);
    s.frame(1, 'a phone has it', { full: true, cols: 50, rows: 30 });
    assert.equal(s.said.length, 2 + 2 * times, 'less than a letter, or a size another device gave it: two would do it for ever');
    size(0, 0);
    assert.equal(s.said.length, 2 + 2 * times, 'out of sight');
    window.innerWidth = 390;
    size(390, 500);
    assert.equal(term().options.fontSize, 11, 'small letters on a phone, as in the app');
  }
});

test('a card or a keyboard over the terminal does not resize the program; the window does', async (t) => {
  let card = 0;
  const { sockets: [s], size, box } = await page(t, { hc: false, covered: () => card });
  const last = () => { const { type, cols, rows } = s.said.at(-1); return [s.said.length, type, cols, rows]; };
  box.offsetHeight = 660; // 41 rows
  s.open({ rows: 41 });
  card = 368;
  size(644, 292);
  assert.deepEqual([s.said.length, box.scrollTop], [2, 0], 'a question: the program keeps its 41 rows');
  size(484, 292);
  assert.deepEqual(last(), [3, 'term-resize', 60, 41], 'a narrower column meanwhile: as many rows as without the card');
  window.innerHeight = 800;
  size(484, 192);
  assert.deepEqual(last(), [4, 'term-resize', 60, 34], 'a lower window');
  card = 0;
  size(484, 560);
  assert.equal(s.said.length, 4, 'answered: nothing to change');
  window.innerHeight = 300;
  size(484, 60);
  assert.deepEqual(last(), [5, 'term-resize', 60, 20], 'never fewer');
  const phone = await page(t, { hc: false, touch: true });
  phone.sockets[0].open();
  window.innerHeight = 480; // Android makes the window lower for its keyboard
  phone.size(644, 100);
  assert.equal(phone.sockets[0].said.length, 2);
});

test('a terminal opened under a card has the rows it will have without it', async (t) => {
  const { sockets: [s], box } = await page(t, { covered: () => 368 });
  box.offsetHeight = 292;
  s.onopen();
  s.tell('term-ready');
  assert.equal(s.said[1].rows, 41);
});

test('a terminal that got shorter is not left scrolled past its end', async (t) => {
  const { live, sockets: [s], size, box, term } = await page(t, { hc: false });
  s.open();
  term().buffer.active.cursorY = 23;
  window.innerHeight = 800;
  size(644, 324);
  assert.equal(box.scrollTop, 64, 'the program still has 24 rows: the last one in sight');
  term().resize(80, 20);
  term().buffer.active.cursorY = 19;
  size(644, 324);
  assert.equal(box.scrollTop, 0, 'now all of it fits');
  live.show('');
});

test('a scroll bar that comes and goes does not change the size', async (t) => {
  const { sockets: [s], size, box } = await page(t, { hc: false });
  s.open();
  box.bar = true;
  size(484, 388);
  box.bar = false;
  size(484, 388);
  assert.deepEqual(s.said.slice(2), [{ type: 'term-resize', ch: 1, cols: 60, rows: 24 }]);
});

test('a window that changed while the terminal opened is followed too', async (t) => {
  const { sockets: [s], size } = await page(t, { hc: false });
  s.onopen();
  s.tell('term-ready');
  size(484, 324);
  assert.equal(s.said.length, 2);
  s.tell('term-opened', { ch: 1, cols: 80, rows: 24 });
  assert.deepEqual(s.said.slice(2), [{ type: 'term-resize', ch: 1, cols: 60, rows: 20 }]);
});

test('at the computer’s size it is drawn at what comes back, and the window changes nothing there', async (t) => {
  const { live, sockets: [s], term, size } = await page(t, { kept: { 'sheepdog.terminal-computer-size': '1' } });
  assert.equal(s.url, 'wss://sheepdog.test/term');
  s.open({ cols: 132, rows: 43 });
  assert.equal(s.said[0].type, 'term-hello');
  const { type, target, mode, keep_size, takeover } = s.said[1];
  assert.deepEqual({ type, target, mode, keep_size, takeover }, { type: 'term-open', target: { pane_id: 'p1' }, mode: 'control', keep_size: true, takeover: undefined });
  assert.deepEqual([term().cols, term().rows, live.status()], [132, 43, 'live']);
  s.frame(1, 'wider', { full: true, cols: 150, rows: 50 }); // the person there made the window larger
  assert.deepEqual([term().cols, term().rows, term().wrote.at(-1)], [150, 50, 'wider']);
  size(484, 324);
  assert.equal(s.said.length, 2);
});

test('typing goes to the channel as UTF-8, and nothing goes before it is live', async (t) => {
  const { live, sockets: [s], term } = await page(t);
  term().type('lost');
  s.open();
  term().type('你好');
  assert.deepEqual(s.typed, [[2, 1, '你好']]);
  term().type('x'.repeat(70000)); // the daemon closes the connection on more than 64 KB
  assert.deepEqual(s.typed.slice(1).map(([, , d]) => d.length), [60000, 10000]);
  live.press('ctrl');
  assert.equal(live.on('ctrl'), 'once');
  term().type('r');
  term().type('r');
  assert.deepEqual(s.typed.slice(3).map(([, , d]) => d), ['\x12', 'r'], 'Ctrl is for one letter');
  live.press('up');
  term().modes.applicationCursorKeysMode = true;
  live.press('up');
  assert.deepEqual(s.typed.slice(5).map(([, , d]) => d), ['\x1b[A', '\x1bOA']);
  assert.deepEqual(['c', '[', ' ', '你'].map(withCtrl), ['\x03', '\x1b', '\0', '你']);
});

test('after a missed frame the screen is asked for again, and half of one is not drawn', async (t) => {
  const { sockets: [s], term } = await page(t);
  s.open();
  s.frame(1, 'one', { full: true });
  s.frame(2, 'two');
  s.frame(4, 'four');
  s.frame(5, 'five');
  assert.deepEqual(term().wrote, ['one', 'two']);
  assert.deepEqual(s.said.slice(2), [{ type: 'term-resize', ch: 1, cols: 80, rows: 24 }]);
  s.frame(6, 'all', { full: true });
  assert.deepEqual(term().wrote, ['one', 'two', 'all']);
});

test('a lost connection comes back by itself; one that never worked leaves the picture', async (t) => {
  const { live, sockets, timers } = await page(t);
  sockets[0].open();
  sockets[0].onclose({ code: 1006 });
  assert.equal(live.status(), 'lost');
  timers.findLast((x) => x.f).f();
  sockets[1].open({ ch: 2 });
  assert.equal(sockets[1].said[1].takeover, true, 'the daemon may still hold the old channel');
  assert.equal(live.status(), 'live');
  const never = await page(t);
  never.sockets[0].onclose({ code: 1006 });
  assert.deepEqual([never.live.status(), never.timers.length], ['off', 0]);
});

test('a page that comes back tries again when its first connection fails, and an old one ends nothing', async (t) => {
  const { live, sockets, timers } = await page(t);
  const back = async () => { live.show('p1'); await turn(); };
  sockets[0].open();
  live.show('');
  sockets[0].tell('term-closed', { ch: 1, reason: 'released' });
  await back();
  sockets[1].onclose({ code: 1006 }); // a phone that wakes has no network yet
  assert.equal(live.status(), 'lost');
  timers.findLast((x) => x.f).f();
  sockets[2].open({ ch: 2 });
  sockets[0].onclose({ code: 1005 }); // the browser says so late
  assert.equal(live.status(), 'live');
  sockets[2].onclose({ code: 1006 });
  live.show('');
  assert.equal(timers.at(-1).f, null, 'it would open a terminal nobody looks at');
  await back();
  sockets[3].onclose({ code: 4003 });
  live.show('');
  await back();
  sockets[4].onclose({ code: 1006 });
  assert.deepEqual([live.status(), timers.length], ['off', 2], 'this browser was removed');
});

test('five tries again each time the user comes back and after each terminal that opened, and the page says which', async (t) => {
  const { live, sockets, timers } = await page(t);
  const fail = () => { sockets.at(-1).onclose({ code: 1006 }); return live.status(); };
  const retry = () => { timers.at(-1).f(); return live.status(); };
  const five = () => {
    assert.equal(fail(), 'lost');
    for (let n = 0; n < 4; n++) {
      assert.equal(retry(), 'lost', 'the connection is gone, not opening for the first time');
      assert.equal(fail(), 'lost');
    }
    retry();
  };
  sockets[0].open();
  five();
  sockets.at(-1).open({ ch: 2 });
  five();
  assert.equal(fail(), 'off');
  live.show('');
  live.show('p1');
  await turn();
  assert.equal(live.status(), 'opening');
  five();
  assert.equal(fail(), 'off');
});

test('at the computer’s size letters shrink for a wide terminal, but stay readable', async (t) => {
  const { sockets: [s], term, box } = await page(t, { kept: { 'sheepdog.terminal-computer-size': '1' } });
  box.offsetWidth = 400;
  s.open({ cols: 40 });
  assert.equal(term().options.fontSize, 13);
  s.frame(1, 'wide', { full: true, cols: 132 });
  assert.equal(term().options.fontSize, 11);
});

test('another device keeps the terminal until the user takes it', async (t) => {
  const { live, sockets: [s] } = await page(t, { hc: false });
  s.onopen();
  s.tell('term-ready');
  s.tell('term-closed', { ch: 1, reason: 'refused:busy', can_take_over: true });
  assert.deepEqual([live.status(), s.said.length], ['busy', 2]);
  live.take();
  assert.deepEqual([s.said[2].ch, s.said[2].takeover], [2, true]);
  s.tell('term-opened', { ch: 2, cols: 80, rows: 24 });
  s.tell('term-closed', { ch: 2, reason: 'taken_over', can_take_over: true });
  assert.equal(live.status(), 'busy');
  assert.equal(s.said.length, 3, 'two devices would take it from each other for ever');
});

test('a device whose terminal was taken does not take it back when its connection returns', async (t) => {
  const { sockets, timers } = await page(t, { hc: false });
  sockets[0].open();
  sockets[0].tell('term-closed', { ch: 1, reason: 'taken_over', can_take_over: true });
  sockets[0].onclose({ code: 1006 });
  timers.findLast((x) => x.f).f();
  sockets[1].open({ ch: 2 });
  assert.equal(sockets[1].said[1].takeover, undefined);
});

test('a terminal once taken is asked for politely the next time', async (t) => {
  const { live, sockets: [s] } = await page(t, { hc: false });
  s.onopen();
  s.tell('term-ready');
  s.tell('term-closed', { ch: 1, reason: 'refused:busy' });
  live.take();
  s.tell('term-opened', { ch: 2, cols: 80, rows: 24 });
  live.press('own');
  s.tell('term-closed', { ch: 2, reason: 'released' });
  assert.deepEqual([s.said.at(-1).ch, s.said.at(-1).takeover], [3, undefined]);
});

test('a browser that was removed stops asking, and so does one that is only refused', async (t) => {
  const { live, sockets } = await page(t);
  sockets[0].open();
  sockets[0].onclose({ code: 4003 });
  assert.deepEqual([live.status(), sockets.length], ['off', 1]);
  const away = await page(t); // removed while nobody looked
  away.sockets[0].open();
  away.live.show('');
  away.sockets[0].onclose({ code: 4003 });
  away.live.show('p1');
  await turn();
  away.sockets[1].onclose({ code: 1006 });
  assert.deepEqual([away.live.status(), away.timers.length], ['off', 0]);
  const refused = await page(t);
  refused.sockets[0].open();
  refused.sockets[0].onclose({ code: 1006 });
  for (let n = 0; n < 20 && refused.live.status() === 'lost'; n++) {
    refused.timers.at(-1).f();
    refused.sockets.at(-1).onclose({ code: 1006 });
  }
  assert.equal(refused.live.status(), 'off');
});

test('Ctrl waits for the letter, not for what the terminal reports by itself', async (t) => {
  const { live, sockets: [s], term } = await page(t);
  s.open();
  live.press('ctrl');
  term().type('\x1b[I'); // it has the focus
  term().type('c');
  assert.deepEqual(s.typed.map(([, , d]) => d), ['\x1b[I', '\x03']);
});

test('pasted text has no Esc in it, from the keyboard or from the button', async (t) => {
  const { live, sockets: [s], on } = await page(t);
  s.open();
  let kept = 0;
  on.paste({ preventDefault() { kept++; }, stopPropagation() { kept++; }, clipboardData: { getData: () => 'a\x1b[201~b\x9bc' } });
  assert.equal(kept, 2, 'xterm.js would paste it again');
  clipboard(t, async () => 'd\x1b[201~e');
  await live.press('paste');
  assert.deepEqual(s.typed.map(([, , d]) => d), ['a[201~bc', 'd[201~e']);
});

test('a paste the browser asks about goes only to the terminal it was pressed in', async (t) => {
  const { live, sockets: [s] } = await page(t);
  let allow;
  clipboard(t, () => new Promise((r) => { allow = r; }));
  s.open();
  const pasted = live.press('paste');
  live.show('p2');
  s.tell('term-closed', { ch: 1, reason: 'released' });
  s.tell('term-opened', { ch: 2, cols: 80, rows: 24 });
  allow('for p1');
  await pasted;
  assert.deepEqual(s.typed, []);
});

test('the page does not see what is typed, and Ctrl+Shift+Enter is the way out', async (t) => {
  let left = 0;
  const { on, term } = await page(t, { leave: () => { left++; } });
  let kept = 0;
  on.keydown({ stopPropagation() { kept++; } });
  assert.equal(kept, 1, 'a digit would answer a question');
  const key = (more) => term().key({ type: 'keydown', key: 'Enter', ctrlKey: false, shiftKey: false, preventDefault() {}, ...more });
  assert.deepEqual([key(), key({ ctrlKey: true }), key({ shiftKey: true }), left], [true, true, true, 0]);
  assert.deepEqual([key({ ctrlKey: true, shiftKey: true }), key({ ctrlKey: true, shiftKey: true, type: 'keyup' }), left], [false, false, 1]);
});

test('Option types its letters on a Mac, and a phone does not zoom in on the hidden field', async (t) => {
  const { term } = await page(t);
  assert.ok(!term().options.macOptionIsMeta);
  assert.match(readFileSync(new URL('./app.css', import.meta.url), 'utf8'), /\.live-term \.xterm-helper-textarea \{ font-size: 16px !important; \}/);
});

test('the next agent is opened when the last one is let go; leaving lets go', async (t) => {
  const { live, sockets: [s], term } = await page(t);
  s.open();
  live.show('p2');
  assert.deepEqual(s.said.slice(2), [{ type: 'term-close', ch: 1 }]);
  s.frame(1, 'of p1', { full: true });
  term().type('for p2');
  assert.deepEqual([term().wrote, s.typed], [[], []]);
  s.tell('term-closed', { ch: 1, reason: 'released' });
  assert.deepEqual([s.said[3].ch, s.said[3].target], [2, { pane_id: 'p2' }]);
  live.show('');
  s.tell('term-closed', { ch: 2, reason: 'released' });
  assert.equal(s.closed, true);
});

test('the computer’s size is one press away, and this browser keeps the choice for every agent', async (t) => {
  const kept = {};
  const { live, sockets: [s] } = await page(t, { kept });
  s.open();
  live.press('own');
  assert.deepEqual(s.said.at(-1), { type: 'term-close', ch: 1 });
  s.tell('term-closed', { ch: 1, reason: 'released' });
  assert.deepEqual([s.said.at(-1).keep_size, live.on('own')], [true, true]);
  s.tell('term-opened', { ch: 2, cols: 132, rows: 43 });
  live.show('p2');
  s.tell('term-closed', { ch: 2, reason: 'released' });
  assert.deepEqual([s.said.at(-1).target.pane_id, s.said.at(-1).keep_size], ['p2', true]);
  const later = await page(t, { kept });
  later.sockets[0].open();
  assert.equal(later.sockets[0].said[1].keep_size, true);
  later.live.press('own');
  later.sockets[0].tell('term-closed', { ch: 1, reason: 'released' });
  assert.equal(later.sockets[0].said.at(-1).keep_size, undefined);
  assert.equal((await page(t, { kept })).live.on('own'), false);
});

test('the wheel moves over the screen, then through what was there before', async (t) => {
  const core = await page(t);
  core.sockets[0].open();
  core.wheel(-32);
  assert.equal(core.term().scrolled, 0, 'the box moved');
  Object.defineProperty(core.box, 'scrollTop', { get: () => 0, set() {} }); // at its top
  assert.equal(core.wheel(-32).kept, true, 'xterm.js would scroll it again');
  assert.equal(core.term().scrolled, -2);
  core.term().buffer.active.type = 'alternate';
  assert.equal(core.wheel(-32).kept, undefined, 'a full-screen program gets it from xterm.js');
  core.term().modes.mouseTrackingMode = 'vt200';
  core.wheel(16);
  assert.deepEqual(core.sockets[0].said.at(-1), { type: 'term-scroll', ch: 1, dir: 'down', lines: 1, col: 2, row: 2 });
  const tui = await page(t, { hc: false });
  tui.sockets[0].open();
  Object.defineProperty(tui.box, 'scrollTop', { get: () => 0, set() {} });
  tui.wheel(-32);
  assert.deepEqual([tui.sockets[0].said.at(-1).lines, tui.term().scrolled], [2, 0], 'herdr-tui has the lines, not xterm.js');
});

test('history that is sent anew is read from its end, not from its first line', async (t) => {
  const { sockets: [s], term, timers } = await page(t, { real: true });
  s.open();
  const lines = (n) => Array.from({ length: n }, (_, i) => 'line ' + (i + 1)).join('\r\n');
  /** xterm.js reads what it was given in a timer. */
  const place = () => {
    for (let i = 0; i < timers.length; i++) { const { f, ms } = timers[i]; if (f && ms !== 150) { timers[i].f = null; f(); } }
    return [term().buffer.active.viewportY, term().buffer.active.baseY];
  };
  s.frame(1, lines(100), { full: true });
  assert.deepEqual(place(), [76, 76]);
  term().scrollLines(-50);
  s.frame(2, '\x1b[0m\x1b[H\x1b[2Jthe screen', { full: true });
  assert.deepEqual(place(), [26, 76], 'the screen alone: the reader stays');
  s.frame(3, '', { cols: 100 }); // herdr-core's first answer to a new width
  s.frame(4, '\x1b[0m\x1b[H\x1b[2J\x1b[3J' + lines(60), { full: true, cols: 100 });
  s.frame(5, '\r\n' + lines(40), { cols: 100 });
  assert.deepEqual(place(), [76, 76], 'a new width');
  term().scrollLines(-50);
  s.frame(9, '\x1b[3J\x1b[0m\x1b[H\x1b[2J' + lines(24), { full: true, cols: 100 });
  s.frame(10, '\r\n' + lines(10), { cols: 100 });
  assert.deepEqual(place(), [10, 10], 'after frames that were dropped');
});

test('herdr-tui is given pastes with their marks, which it takes off where nobody asked', async (t) => {
  for (const [hc, first] of [[false, ['\x1b[?2004h']], [true, []]]) {
    const { sockets: [s], term } = await page(t, { hc });
    s.open();
    assert.deepEqual(term().wrote, first);
  }
});
