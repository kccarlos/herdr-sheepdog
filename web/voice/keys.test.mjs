// The keys under an agent's terminal, with a clock of the test's own.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { asksNow, createKeys, FRONT, frontOf, keyClock, ownLineEmpty, TABLE } from './keys.js';
import { createLive, LIVE_KEYS } from './terminal.js';
import { SETTLE_MS } from './ui.js';

const ROOT = new URL('../../', import.meta.url);
const read = (path) => readFileSync(new URL(path, ROOT), 'utf8');
const SHARED = JSON.parse(read('ios/Tests/SheepdogKitTests/Terminal/agent-keys.json'));
const turn = () => new Promise((r) => setImmediate(r));

test('the page has the keys of the table it shares with the app', () => {
  assert.deepEqual(Object.fromEntries(Object.entries(FRONT).map(([k, [word, name, bytes, spoken]]) => [k, { word, name, bytes: [...Buffer.from(bytes)], spoken }])), SHARED.keys);
  const rows = SHARED.table.map((r) => [r.agent, r.state, r.front.map((f) => ('proved' in f ? [f.key, f.proved] : [f.key]))]);
  assert.deepEqual(TABLE, rows);
  for (const { kind, state, asks, front } of SHARED.fronts) {
    const asked = asks ? 'question 1' : asksNow({ pane_id: 'p', kind, state }, []);
    assert.deepEqual(frontOf(kind, state, asked), front, [kind, state, asks].join());
  }
  for (const { what, screen, empty } of SHARED.lines) assert.equal(ownLineEmpty(screen), empty, what);
});

test('a key is shown only with a recording that says so, and none is an answer or a mode', () => {
  const says = { stop: /esc to interrupt/, background: /ctrl\+b.* to run in background/, tasks: /ctrl\+t to hide tasks/, details: /ctrl\+o to (expand|toggle)/, rewind: /Restore the code and\/or conversation/ };
  for (const { agent, front } of SHARED.table) for (const { key, proved, proof } of front) {
    if (!proved) { assert.ok(!proof?.length, key); continue; }
    assert.match(proof.map(read).join('\n'), says[key], agent + ' ' + key);
    if (agent === 'claude') assert.match(read('testdata/herdr/claude-keys/README.md'), new RegExp('Claude Code ' + proved.replaceAll('.', '\\.')));
  }
  for (const { bytes } of Object.values(SHARED.keys)) assert.doesNotMatch(String.fromCharCode(...bytes), /[\r\n\t ]|[0-9a-z]|\x1b\[/i);
});

/** An agent's live terminal with its keys: what goes to the program, and when. */
async function page(t, agent = { state: 'working' }) {
  let now = 0, asked = [];
  const a = { pane_id: 'p1', kind: 'claude', ...agent };
  const typed = [], later = [], frames = [], dom = {}, ends = {};
  let term, socket, away = false, holds = false; // holds: nothing is drawn for now
  const listen = (on) => (e, f) => { on[e] = f; };
  const classes = new Set();
  const button = (key) => ({ dataset: { key }, closest() { return this; }, addEventListener: listen((dom.button = {})) });
  const box = { hidden: false, innerHTML: '', addEventListener: listen(dom), contains: () => false, querySelector: () => null, querySelectorAll: () => (box.does = [...box.innerHTML.matchAll(/data-key="(\w+)" class="does"/g)].map(([, key]) => ({ dataset: { key }, disabled: false }))),
    classList: { toggle: (c, on) => (on ? classes.add(c) : classes.delete(c)) } };
  const screen = { offsetWidth: 640, offsetHeight: 384, getBoundingClientRect: () => ({ left: 0, top: 0 }) }, on = {};
  const stand = {
    location: { origin: 'https://sheepdog.test' },
    window: { innerWidth: 1440, innerHeight: 900, addEventListener: listen(ends) },
    localStorage: { getItem: () => null, setItem() {} },
    getComputedStyle: () => ({ fontFamily: 'mono', color: 'red' }),
    document: { createElement: () => ({ style: {}, remove() {}, getContext: () => ({ fillRect() {}, getImageData: () => ({ data: [1, 2, 3, 255] }) }) }) },
    requestAnimationFrame: (f) => frames.push(f),
    setTimeout: (f, ms) => { const it = { f, at: now + ms }; later.push(it); return it; },
    clearTimeout: (it) => { if (it) it.f = null; },
    WebSocket: class { readyState = 1; bufferedAmount = 0; constructor() { socket = this; } send(m) { if (typeof m !== 'string') typed.push([now, new TextDecoder().decode(m.slice(3))]); else (this.said ||= []).push(JSON.parse(m)); } close() {} },
  };
  const was = Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  t.after(() => was.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k])));
  const Terminal = class {
    constructor(options) { term = this; Object.assign(this, { options, cols: 80, rows: 24, modes: {}, lines: [], unicode: { register() {} } }); this.buffer = { active: { cursorX: 0, cursorY: 0, baseY: 0, getLine: (i) => ({ translateToString: () => this.lines[i] || '' }) } }; }
    open() {} reset() {} write() {} resize() {} hasSelection() { return false; }
    onData(f) { this.type = f; } attachCustomKeyEventHandler(f) { this.key = f; } paste(s) { this.type(s); }
  };
  const live = createLive({
    box: { offsetWidth: 644, offsetHeight: 388, clientWidth: 644, clientHeight: 388, classList: { toggle() {} }, querySelector: () => screen, appendChild: (x) => x, addEventListener: listen(on) },
    core: () => false, changed() { if (live && !box.hidden) keys.paint(true); }, leave() {},
    keys: { lets: (...x) => keys.lets(...x), asks: () => keys.asks() }, load: async () => ({ Terminal, Unicode11Addon: class { activate() {} } }),
  });
  const keys = createKeys({ box, agent: () => a, questions: () => asked, live: () => live, isLive: () => true, base: () => LIVE_KEYS, lines: () => live.lines(), send() {}, ready: () => live.status() === 'live', reach: () => !away, now: () => now });
  live.show('p1');
  await turn();
  const open = (ch = 1) => { socket.onopen(); for (const m of [{ type: 'term-ready' }, { type: 'term-opened', ch, cols: 80, rows: 24 }]) socket.onmessage({ data: JSON.stringify(m) }); };
  open();
  keys.paint(true);
  const draw = () => { while (!holds && frames.length) frames.shift()(); };
  draw();
  /** Time passes; the page looks around each 100 ms, as app.js does. */
  function to(ms) {
    while (now < ms) {
      const next = Math.min(ms, now - now % 100 + 100, ...later.filter((x) => x.f && x.at > now).map((x) => x.at));
      now = next;
      for (const x of [...later]) if (x.f && x.at <= now) { const { f } = x; x.f = null; f(); }
      if (now % 100 === 0) keys.tick();
      draw();
    }
  }
  const down = (key) => dom.pointerdown({ timeStamp: now, pointerId: 1, button: 0, target: button(key) });
  const up = (key) => { ends.pointerup(); if (key) keys.press(key, { detail: 1, timeStamp: now }); };
  const at = (ms, f) => { to(ms); f(); };
  return {
    a, live, keys, typed, to, at, down, up, draw, ends, dom, on, classes,
    socket: () => socket, term: () => term, box,
    tap: (key) => { down(key); up(key); },
    /** A key of a real keyboard. */
    type: (data) => { if (term.key({ type: 'keydown', key: data, timeStamp: now, preventDefault() {} })) term.type(data); },
    repeats: (data) => { if (term.key({ type: 'keydown', key: data, repeat: true, timeStamp: now, preventDefault() {} })) term.type(data); },
    asks: (id) => { asked = id ? [{ id, pane_id: 'p1' }] : []; a.state = id ? 'blocked' : a.state; keys.learn(); },
    holds: (on) => { holds = on; draw(); },
    away: (on) => { away = on; },
    reconnect: () => { socket.onclose({ code: 1006 }); },
    bar: () => [...box.innerHTML.matchAll(/data-key="([^"]+)"/g)].map((m) => m[1]),
    went: () => typed.map(([, d]) => d),
  };
}

test('without an answer of the computer no key goes, also Esc, and none goes later', async (t) => {
  const p = await page(t);
  p.to(1000);
  p.down('down');
  p.to(1450);
  const sent = p.went().length;
  assert.ok(sent > 0, 'it repeats');
  p.away(true); // its state does not come, and the terminal's own line still stands
  p.to(2000);
  p.up();
  for (const key of ['esc', 'enter', 'stop', 'background']) p.tap(key);
  for (const data of ['1', '\r', '\x1b']) p.type(data);
  p.term().type('\x1b[1;1R'); // the terminal's own answer to the program
  p.away(false);
  p.to(4000);
  assert.deepEqual(p.went().slice(sent), ['\x1b[1;1R']);
  p.tap('enter');
  assert.equal(p.went().at(-1), '\r');
});

// The rule that keeps a key meant for the terminal from answering a question.
// The times are the app's too (KeyClockTests.swift); settle is 700 here.
for (const by of ['tap', 'type']) {
  const enter = (p) => (by === 'tap' ? p.tap('enter') : p.type('\r'));
  test('a question comes: Return answers nothing before the bar was drawn and has stood, ' + by, async (t) => {
    for (const [drawn, late] of [[0, ['\r']], [200, ['\r']], [1000, []]]) {
      const p = await page(t);
      p.to(1000);
      p.holds(true);
      p.asks('q1');
      enter(p);
      const from = 1000;
      let shown = false;
      for (const ms of [100, 200, 400, 900]) {
        if (!shown && ms >= drawn) { p.to(from + drawn); p.holds(false); shown = true; }
        p.to(from + ms);
        if (ms !== 200) enter(p);
        if (ms < 900) assert.deepEqual(p.went(), [], 'at ' + ms);
      }
      assert.deepEqual(p.went(), late, 'drawn at ' + drawn);
    }
  });
}

test('at a question Esc always goes, once, and every other key is dead and pale', async (t) => {
  const p = await page(t);
  p.to(1000);
  p.holds(true);
  p.asks('q1');
  assert.deepEqual(p.bar(), LIVE_KEYS.map(([k]) => k), 'today’s bar, at once');
  assert.ok(p.classes.has('asked'));
  for (const [k] of LIVE_KEYS) if (k !== 'esc') p.tap(k);
  for (const k of Object.keys(FRONT)) if (k !== 'stop') p.tap(k);
  p.type('y'); p.type('\x1b[B'); p.type('\x1b[200~1\r\x1b[201~');
  p.on.click({ clientX: 20, clientY: 20, timeStamp: 1000 });
  assert.deepEqual([p.went(), p.live.on('ctrl'), p.live.on('own'), p.socket().said.filter((m) => m.type === 'term-mouse')], [[], '', false, []]);
  p.type('\x1b[?1;2c'); // xterm.js answers the program; no one typed it
  p.tap('esc');
  p.type('\x1b');
  assert.deepEqual(p.went(), ['\x1b[?1;2c', '\x1b', '\x1b']);
  p.holds(false);
  p.to(1000 + SETTLE_MS);
  assert.ok(!p.classes.has('asked'));
  p.tap('enter');
  assert.deepEqual(p.went().slice(3), ['\r']);
});

test('another question starts the time again, and what came down before it does not count', async (t) => {
  const p = await page(t);
  p.at(1000, () => p.asks('q1'));
  p.at(1600, () => p.asks('q2'));
  p.at(1900, () => p.tap('enter'));
  p.at(2299, () => p.down('enter'));
  p.at(2400, () => p.up('enter')); // lifted in time, down too soon
  assert.deepEqual(p.went(), []);
  p.at(2500, () => p.down('enter'));
  p.at(2600, () => { p.asks('q3'); p.up('enter'); });
  p.at(3500, () => p.down('enter'));
  p.at(3550, () => { p.a.state = 'working'; p.asks(''); p.up('enter'); }); // gone before it was lifted
  assert.deepEqual(p.went(), []);
});

test('Ctrl that stays on ends at a question: the first letter goes without it', async (t) => {
  const p = await page(t);
  p.at(1000, () => { p.tap('ctrl'); p.tap('ctrl'); });
  assert.equal(p.live.on('ctrl'), 'locked');
  p.asks('q1');
  p.draw();
  p.at(1000 + SETTLE_MS, () => p.type('c'));
  assert.deepEqual(p.went(), ['c']);
});

test('a held arrow stops when a question comes, and so does a held key of a keyboard', async (t) => {
  const p = await page(t);
  p.at(1000, () => p.down('down'));
  p.at(1500, () => p.asks('q1'));
  const before = p.went().length;
  assert.ok(before > 1);
  p.at(3000, () => p.up('down'));
  assert.equal(p.went().length, before);
  const k = await page(t);
  k.at(1000, () => { k.type('\x1b[B'); k.repeats('\x1b[B'); k.asks('q1'); });
  for (const ms of [1100, 1700, 1800, 2500]) k.at(ms, () => k.repeats('\x1b[B'));
  assert.deepEqual(k.went(), ['\x1b[B', '\x1b[B']);
  k.type('\x1b[B');
  k.repeats('\x1b[B');
  assert.equal(k.went().length, 4, 'pressed anew');
});

test('what is pasted after a question came is not for it', async (t) => {
  const p = await page(t);
  let allow;
  Object.defineProperty(globalThis, 'navigator', { value: { clipboard: { readText: () => new Promise((r) => { allow = r; }) } }, configurable: true });
  p.at(1000, () => p.tap('paste'));
  p.asks('q1');
  p.to(3000); // the browser asked first
  allow('1');
  await turn();
  assert.deepEqual(p.went(), []);
});

test('a held arrow repeats after 400 ms, each 45 ms, and a tap is one key', async (t) => {
  const p = await page(t);
  p.at(1000, () => p.down('down'));
  p.to(1399);
  assert.deepEqual(p.went(), []);
  p.to(1490);
  assert.deepEqual(p.typed.map(([at]) => at), [1400, 1445, 1490]);
  p.up('down');
  p.to(2000);
  assert.equal(p.went().length, 3, 'the lift is no key more');
  p.tap('down');
  p.at(2100, () => p.down('tab'));
  p.at(3000, () => p.up('tab'));
  p.at(3000, () => p.down('enter'));
  p.at(4000, () => p.up('enter'));
  assert.deepEqual(p.went().slice(3), ['\x1b[B', '\t', '\r'], 'nothing else repeats');
});

test('a held arrow ends when the finger leaves, with the state, the connection, and after 10 s; a slow line piles up none', async (t) => {
  for (const [how, end] of Object.entries({
    leaves: (p) => p.dom.button.pointerleave(), scrolls: (p) => p.ends.pointercancel(),
    state: (p) => { p.a.state = 'idle'; p.keys.learn(); }, connection: (p) => p.reconnect(),
  })) {
    const p = await page(t);
    p.at(1000, () => p.down('up'));
    p.at(1500, () => end(p));
    const n = p.went().length;
    p.to(2500);
    assert.deepEqual([n, p.went().length], [3, 3], how);
  }
  const long = await page(t);
  long.at(1000, () => long.down('up'));
  long.to(20_000);
  assert.ok(long.typed.at(-1)[0] < 11_000 && long.typed.at(-1)[0] > 10_900);
  const slow = await page(t);
  slow.at(1000, () => slow.down('up'));
  slow.to(1400);
  slow.socket().bufferedAmount = 6;
  slow.to(3000);
  assert.equal(slow.went().length, 1);
  slow.socket().bufferedAmount = 0;
  slow.to(3050);
  assert.ok(slow.went().length <= 3);
});

test('Ctrl: once, stays, off; and it ends with the terminal, the agent and the connection', async (t) => {
  const p = await page(t);
  const press = () => { p.tap('ctrl'); return p.live.on('ctrl'); };
  p.to(1000);
  assert.deepEqual([press(), press(), press()], ['once', 'locked', '']);
  press(); p.type('c'); p.type('c');
  press(); press(); p.type('c'); p.type('d');
  assert.deepEqual(p.went(), ['\x03', 'c', '\x03', '\x04']);
  assert.match(p.box.innerHTML, /data-key="ctrl" data-locked aria-label="Control, locked" aria-pressed="true"/);
  p.reconnect();
  assert.equal(p.live.on('ctrl'), '');
  for (const to of ['p2', '']) { // another agent; the page is hidden, or shows something else
    const q = await page(t);
    q.tap('ctrl'); q.tap('ctrl');
    q.live.show(to);
    assert.equal(q.live.on('ctrl'), '');
  }
});

test('the bar follows a state that lasts, never under a finger, and a new key waits', async (t) => {
  const p = await page(t);
  const front = () => p.bar().slice(0, 3);
  const works = ['stop', 'background', 'tasks'], waits = ['details', 'esc', 'rewind'];
  p.at(1000, () => { p.a.state = 'idle'; });
  p.at(1400, () => { p.a.state = 'working'; });
  p.to(3000);
  assert.deepEqual(front(), works);
  p.a.state = 'idle';
  p.to(3100);
  p.down('tab');
  p.to(5000);
  assert.deepEqual(front(), works, 'a finger is on it');
  p.up();
  p.to(5100);
  assert.deepEqual(front(), waits);
  p.tap('details');
  p.at(5700, () => p.tap('details'));
  assert.deepEqual(p.went(), []);
  p.at(5800, () => p.tap('details'));
  assert.deepEqual(p.went(), ['\x0f']);
});

test('Rewind needs an empty line on the screen, and a second after Stop', async (t) => {
  const p = await page(t, { state: 'idle' });
  const line = (words) => { p.term().lines = ['─'.repeat(40), '❯ ' + words, '─'.repeat(40)]; };
  p.at(1000, () => p.tap('rewind'));
  line('my draft');
  p.at(1100, () => p.tap('rewind'));
  assert.ok(p.box.does.find((b) => b.dataset.key === 'rewind').disabled);
  assert.deepEqual(p.went(), [], 'esc twice would take the words');
  line('');
  p.at(2000, () => p.tap('esc'));
  p.at(2900, () => p.tap('rewind'));
  assert.deepEqual(p.went(), ['\x1b']);
  p.at(3100, () => p.tap('rewind'));
  assert.deepEqual(p.went(), ['\x1b', '\x1b\x1b']);
});

test('a key that is on is not orange', () => {
  const css = read('web/voice/app.css');
  for (const [, rule] of css.matchAll(/\.keys[^{,]*\{([^}]*)\}/g)) assert.doesNotMatch(rule, /orange/);
});

// Catches a row at 360 px whose last key ends at the edge: nothing shows that it goes on.
test('a row that goes on ends in the middle of a key', () => {
  const ui = { box: { hidden: false, innerHTML: '', clientWidth: 360, scrollWidth: 600, scrollLeft: 0, style: {}, classList: { toggle() {} }, querySelectorAll: () => [], addEventListener() {}, getBoundingClientRect: () => ({ right: 360 }) } };
  const was = [globalThis.window, globalThis.requestAnimationFrame];
  Object.assign(globalThis, { window: { addEventListener() {} }, requestAnimationFrame() {} });
  const keys = [0, 1, 2, 3, 4, 5, 6].map((n) => ({ getBoundingClientRect() { const left = 12 + n * (80 + parseInt(ui.box.style.gap || 7)); return { left, right: left + 80 }; } }));
  ui.box.children = keys;
  ui.box.style.gap = '';
  keys.forEach((k) => { const at = k.getBoundingClientRect; k.getBoundingClientRect = () => { const r = at(); return { left: r.left + 3, right: r.right + 3 }; }; }); // the fourth ends at 356
  createKeys({ box: ui.box, agent: () => ({ pane_id: 'p', state: 'idle' }), questions: () => [], live: () => ({ on() {} }), isLive: () => false, base: () => [['tab', 'Tab']], lines: () => [], send() {}, ready: () => true, now: () => 0 }).paint(true);
  [globalThis.window, globalThis.requestAnimationFrame] = was;
  assert.ok(keys.some((k) => { const r = k.getBoundingClientRect(); return r.left + 14 <= 360 && r.right > 360; }), ui.box.style.gap);
  assert.notEqual(ui.box.style.gap, '');
});
