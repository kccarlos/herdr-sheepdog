// The live terminal of one agent: xterm.js on the /term socket, the one the
// iPhone app uses (dev/reference/term-contract.md). It draws what the daemon
// sends and sends what the user types. agent.js says whose, and when.

const RETRY_MS = [500, 1000, 2000, 5000, 10000]; // after a lost connection, until one works
const SMALL = 11, LARGE = 13; // px: a phone has the small ones, as in the app; at the computer's size they shrink to show the whole width, no further
const OWN = 'sheepdog.terminal-computer-size';
const PASTE = 60000; // bytes in one message; the daemon takes 64 KB

/** The keys a phone's keyboard lacks: name, label, bytes (or the letter of an arrow), spoken name. */
export const LIVE_KEYS = [['esc', 'Esc', '\x1b'], ['tab', 'Tab', '\t'], ['ctrl', 'Ctrl', '', 'Control, for the next key'], ['left', '←', 'D', 'Left'], ['up', '↑', 'A', 'Up'], ['down', '↓', 'B', 'Down'], ['right', '→', 'C', 'Right'], ['enter', '↵', '\r', 'Enter'], ['ctrl+c', '⌃C', '\x03', 'Control C, interrupts the agent'], ['paste', 'Paste', ''], ['own', 'Computer’s size', '', 'Computer’s size, not the size of this window']];

/** What Ctrl makes of a typed letter. */
export const withCtrl = (s) => (/^[@-_a-z]$/.test(s) ? String.fromCharCode(s.toUpperCase().charCodeAt(0) & 31) : s === ' ' ? '\0' : s);

/** Widths as herdr counts them: `base` (Unicode 11) one code point at a time,
 * and joined emoji, flags and a sign shown as an emoji as one character. */
export function graphemes(base) {
  const PLAIN = 0, JOINER = 1, FLAG = 2; // what came before
  const pack = (kind, width, join) => (kind << 3) | (width << 1) | (join ? 1 : 0);
  return {
    version: 'graphemes',
    wcwidth: (c) => base.wcwidth(c),
    charProperties(c, before) {
      const width = base.wcwidth(c), had = (before >> 1) & 3, kind = before >> 3;
      const flag = c >= 0x1f1e6 && c <= 0x1f1ff;
      if (had && c === 0xfe0f) return pack(PLAIN, 2, true);
      if (had && (width === 0 || (kind === JOINER && width === 2) || (kind === FLAG && flag) || (c >= 0x1f3fb && c <= 0x1f3ff))) return pack(c === 0x200d ? JOINER : PLAIN, flag ? 2 : Math.max(had, width), true);
      return pack(flag ? FLAG : PLAIN, width, false);
    },
  };
}

export async function loadXterm() {
  const [{ Terminal }, { Unicode11Addon }] = await Promise.all([import('../static/xterm/xterm.mjs'), import('../static/xterm/addon-unicode11.mjs')]);
  return { Terminal, Unicode11Addon };
}

/** A terminal that counts widths as herdr does. */
export function newTerminal({ Terminal, Unicode11Addon }, options) {
  const term = new Terminal({ allowProposedApi: true, ...options });
  new Unicode11Addon().activate({ unicode: { register: (base) => term.unicode.register(graphemes(base)) } });
  term.unicode.activeVersion = 'graphemes';
  return term;
}

/** The page's colours as xterm.js reads them. */
function theme(box) {
  const pen = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
  const probe = box.appendChild(document.createElement('i'));
  const rgb = (css) => {
    probe.style.color = css;
    pen.fillStyle = getComputedStyle(probe).color;
    pen.fillRect(0, 0, 1, 1);
    return 'rgb(' + pen.getImageData(0, 0, 1, 1).data.slice(0, 3).join() + ')';
  };
  const colors = { background: rgb('var(--ink)'), foreground: rgb('var(--cream)'), cursor: rgb('var(--orange)'), cursorAccent: rgb('var(--ink)'), selectionBackground: rgb('color-mix(in srgb,var(--cream) 35%,var(--ink))') };
  ['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'].forEach((name, i) => { colors[name] = colors['bright' + name[0].toUpperCase() + name.slice(1)] = rgb('var(--t' + i + ')'); });
  probe.remove();
  return colors;
}

/** box: the element it is drawn in. core: whether the agent runs in herdr-core,
 * which sends the program's own output; herdr-tui sends the drawn screen.
 * covered: px of its height that a question card takes now.
 * leave: moves the keyboard out of the terminal, which gets every other key.
 * keys: what may be typed now, and the question it would answer (keys.js). */
export function createLive({ box, core, changed, leave, covered = () => 0, keys = { lets: () => true, asks: () => '' }, load = loadXterm }) {
  let pane = '', ws = null, term = null, making = null;
  let ch = 0, seq = 0, whole = false; // the newest channel; its last frame; whether the screen is complete
  let ready = false, held = false, leaving = false; // the socket's channel: there can be one, it is there, it was asked to end
  let status = '', tries = 0, timer = 0, worked = false; // worked: a terminal was live on this page
  let ctrl = '', follow = true, takeover = false, sized = 0, rest = 0;
  let own = false; // the terminal keeps the size it has on the computer, instead of filling the box
  try { own = localStorage.getItem(OWN) === '1'; } catch (_) { /* no storage: it fills the box */ }
  let asked = ''; // the size the daemon was last asked for

  const set = (s) => { if (s !== status) { status = s; if (s !== 'live') ctrl = ''; changed(); } };
  const say = (type, more) => ws?.readyState === 1 && ws.send(JSON.stringify({ type, ...more }));
  const live = () => status === 'live';

  function send(data) {
    if (!live()) return;
    follow = true;
    const bytes = new TextEncoder().encode(data);
    for (let i = 0; i < bytes.length; i += PASTE) {
      const part = bytes.subarray(i, i + PASTE), out = new Uint8Array(3 + part.length);
      out.set([2, ch >> 8, ch & 255]);
      out.set(part, 3);
      ws.send(out);
    }
  }
  function typed(data) {
    if (!keys.lets(data)) return;
    if (ctrl && data[0] !== '\x1b') { // what xterm.js reports by itself starts with Esc
      if (ctrl === 'once') ctrl = '';
      data = withCtrl(data);
      changed();
    }
    send(data);
  }
  /** Without Esc, or copied text could end its own marks and go on as typed keys. */
  let downAt; // when the key that is held, or was last pressed, came down
  const paste = (s) => term.paste(s.replace(/[\x1b\x9b]/g, ''));

  async function make() {
    const xterm = await load();
    term = newTerminal(xterm, { fontFamily: getComputedStyle(box).fontFamily, fontSize: LARGE, theme: theme(box), cursorBlink: true, scrollback: 5000 });
    term.open(box);
    term.onData(typed);
    term.attachCustomKeyEventHandler((e) => {
      if (e.type === 'keydown') {
        if (!e.repeat) downAt = e.timeStamp;
        else if (!keys.lets('', downAt)) { e.preventDefault(); return false; } // held since before the question
      }
      if (e.key !== 'Enter' || !e.ctrlKey || !e.shiftKey) return true;
      e.preventDefault();
      if (e.type === 'keydown') leave();
      return false;
    });
    box.addEventListener('paste', (e) => { e.preventDefault(); e.stopPropagation(); paste(e.clipboardData.getData('text/plain')); }, { capture: true });
    // The page's own keys (Esc, digits, /) are not for what is typed here.
    box.addEventListener('keydown', (e) => e.stopPropagation());
    // Before xterm.js, whose own scroll bar takes a wheel that starts at a finger for its opposite.
    box.addEventListener('wheel', (e) => { if (!wheel(e)) { e.preventDefault(); e.stopPropagation(); } }, { capture: true, passive: false });
    box.addEventListener('click', click);
    box.addEventListener('touchstart', (e) => { finger = e.touches.length === 1 ? e.touches[0] : null; }, { passive: true });
    box.addEventListener('touchmove', drag, { passive: false });
    if (window.ResizeObserver) new ResizeObserver(() => { clearTimeout(sized); sized = setTimeout(resized, 150); }).observe(box);
  }

  // The size.
  const cell = () => { const s = box.querySelector('.xterm-screen'); return { w: s.offsetWidth / term.cols || 8, h: s.offsetHeight / term.rows || 15 }; };
  const EDGE = 4; // px left and above (.live-term)
  let place = {}; // what the size was last made for: the box's width, its height without what covers it for a while, the window's height
  /** The size for the window and the column. A card, a call or a keyboard only covers a part of it: the box scrolls. */
  function room() {
    const { w, h } = cell(), wide = box.offsetWidth, all = box.offsetHeight + covered(), win = window.innerHeight; // offset: a scroll bar changes nothing
    const same = wide === place.wide && (win === place.win || window.matchMedia?.('(pointer: coarse)').matches); // there only a keyboard changes the height alone
    place = { wide, win, tall: same ? Math.max(place.tall, all) : all };
    return { cols: Math.max(20, Math.floor((wide - EDGE) / w)), rows: Math.max(20, Math.floor((place.tall - EDGE) / h)) };
  }
  /** At the computer's size, letters as large as the width allows. */
  function letters() {
    box.classList.toggle('fills', !own);
    const size = !own ? (window.innerWidth < 720 ? SMALL : LARGE) : Math.min(LARGE, Math.max(SMALL, Math.floor(term.options.fontSize * box.clientWidth / (cell().w * term.cols))));
    if (size !== term.options.fontSize) term.options.fontSize = size;
  }
  function resized() {
    if (!term || !box.offsetWidth) return;
    letters();
    if (!own && live()) {
      const to = room(), size = to.cols + 'x' + to.rows;
      if (size !== asked) {
        asked = size;
        say('term-resize', { ch, ...to });
        // herdr-core sends only what the program prints next, and wraps old lines in its own way: the same size again is a full repaint.
        if (core()) say('term-resize', { ch, ...to });
      }
    }
    toCursor();
  }
  /** Keeps the cursor in sight, unless the user looks elsewhere. */
  function toCursor() {
    if (!follow || !term) return;
    const { w, h } = cell(), x = term.buffer.active.cursorX * w, y = term.buffer.active.cursorY * h;
    const right = x + 2 * w - box.clientWidth, low = y + 1.5 * h - box.clientHeight;
    if (right <= 0) box.scrollLeft = 0;
    else if (x < box.scrollLeft || right > box.scrollLeft) box.scrollLeft = right;
    if (y < box.scrollTop) box.scrollTop = y;
    else if (low > box.scrollTop) box.scrollTop = low;
    box.scrollTop = Math.min(box.scrollTop, Math.max(0, term.rows * h + EDGE - box.clientHeight)); // a terminal that got shorter: nothing empty below it
  }

  // The finger, the wheel and the click.
  let finger = null;
  function drag(e) {
    const to = e.touches[0];
    if (!finger || e.touches.length > 1) return;
    e.preventDefault();
    box.scrollLeft += finger.clientX - to.clientX;
    e.target.dispatchEvent(new WheelEvent('wheel', { deltaY: finger.clientY - to.clientY, clientX: to.clientX, clientY: to.clientY, bubbles: true, cancelable: true }));
    follow = false;
    finger = to;
  }
  /** First over the drawn screen, then in what the program showed before. True: xterm.js's to handle. */
  function wheel(e) {
    const { w, h } = cell(), at = box.scrollTop, by = e.deltaY * (e.deltaMode ? h : 1);
    box.scrollTop += by;
    box.scrollLeft += e.deltaX;
    if (box.scrollTop !== at || !by) { follow = false; return false; }
    rest += by / h;
    const lines = Math.trunc(rest), r = box.querySelector('.xterm-screen').getBoundingClientRect();
    rest -= lines;
    if (!lines) return false;
    if (core() && term.modes.mouseTrackingMode === 'none') {
      if (term.buffer.active.type === 'alternate') return true; // xterm.js makes arrow keys of it
      term.scrollLines(lines);
    } else say('term-scroll', { ch, dir: lines < 0 ? 'up' : 'down', lines: Math.abs(lines), col: Math.max(0, Math.floor((e.clientX - r.left) / w)), row: Math.max(0, Math.floor((e.clientY - r.top) / h)) });
    return false;
  }
  function click(e) {
    if (core() || !live() || term.hasSelection() || !keys.lets('', e.timeStamp)) return;
    const { w, h } = cell(), r = box.querySelector('.xterm-screen').getBoundingClientRect();
    const col = Math.floor((e.clientX - r.left) / w), row = Math.floor((e.clientY - r.top) / h);
    if (col < 0 || row < 0 || col >= term.cols || row >= term.rows) return;
    for (const action of ['down', 'up']) say('term-mouse', { ch, action, col, row });
  }

  // The connection.
  function connect() {
    set(tries ? 'lost' : 'opening');
    const s = ws = new WebSocket(location.origin.replace(/^http/, 'ws') + '/term');
    s.binaryType = 'arraybuffer';
    s.onopen = () => say('term-hello', { protocol: 1, client: { name: 'Sheepdog web', version: '1', platform: 'browser' } });
    s.onmessage = (e) => { if (s === ws) (typeof e.data === 'string' ? control(JSON.parse(e.data)) : frame(e.data)); };
    s.onclose = (e) => {
      if (s !== ws) return;
      ws = null;
      ready = held = false;
      if (e.code === 4003) worked = false; // this browser was removed, also while nobody looked
      if (!pane) return;
      // No herdr that can do it, or this browser was removed. The picture says more.
      if (!worked || tries === RETRY_MS.length) return set('off');
      if (live()) takeover = true; // the computer may still hold the channel that was lost
      set('lost');
      timer = setTimeout(connect, RETRY_MS[Math.min(tries++, RETRY_MS.length - 1)]);
    };
  }
  /** The channel for what is looked at now, or none. herdr-tui lets one in at a time. */
  function next() {
    if (held) {
      leaving = true;
      say('term-close', { ch });
    } else if (pane) openPane();
    else if (ws) {
      const s = ws;
      ws = null;
      ready = false;
      s.close();
    }
  }
  function openPane() {
    held = true;
    leaving = false;
    letters();
    say('term-open', { ch: ++ch, target: { pane_id: pane }, mode: 'control', ...room(), ...(own ? { keep_size: true } : {}), ...(takeover ? { takeover } : {}) });
    takeover = false;
  }
  function control(m) {
    if (m.type === 'term-ready') { ready = true; return next(); }
    if (m.ch !== ch) return;
    if (m.type === 'term-opened' && !leaving) {
      worked = true;
      tries = seq = rest = 0;
      whole = false;
      follow = true;
      term.reset();
      term.resize(m.cols, m.rows);
      // herdr-tui knows whether the program wants pasted text marked, and unmarks it if not.
      if (!core()) term.write('\x1b[?2004h');
      asked = m.cols + 'x' + m.rows;
      set('live');
      resized(); // the window may have changed while it opened
    } else if (m.type === 'term-closed') {
      held = false;
      if (leaving) next();
      else set({ gone: 'gone', taken_over: 'busy', 'refused:busy': 'busy', 'refused:too_many': 'many' }[m.reason] || 'off');
    }
  }
  function frame(data) {
    const v = new DataView(data);
    if (v.getUint8(0) !== 1 || v.getUint16(1) !== ch || leaving) return;
    const full = v.getUint8(11) & 1, n = v.getUint32(3), missed = n !== seq + 1;
    seq = n;
    if (full) whole = true;
    else if (whole && missed) {
      whole = false; // frames say what changed: one is missing
      say('term-resize', { ch, cols: term.cols, rows: term.rows });
    }
    if (!whole) return;
    const cols = v.getUint16(7), rows = v.getUint16(9);
    if (cols !== term.cols || rows !== term.rows) { term.resize(cols, rows); letters(); }
    // The history goes, and may come anew (another width): the reader's place in it is gone, and xterm.js would stay at its first line.
    if (full && new TextDecoder().decode(new Uint8Array(data, 12).subarray(0, 16)).includes('\x1b[3J')) term.scrollToBottom();
    term.write(new Uint8Array(data, 12), toCursor);
  }

  async function start() {
    const to = pane;
    try { await (making ||= make()); } catch (_) { making = null; if (to === pane) set('off'); return; }
    if (to === pane && !ws && status === 'opening') connect();
  }

  return {
    /** Whose terminal is looked at, '' for none: then the computer has its size back. */
    show(to) {
      if (to === pane) return;
      pane = to;
      clearTimeout(timer);
      ctrl = '';
      takeover = false;
      tries = 0;
      status = to && 'opening';
      if (to) term?.reset();
      if (ready) next();
      else if (to) start();
    },
    status: () => status,
    on: (key) => (key === 'ctrl' ? ctrl : key === 'own' ? own : undefined),
    take() { takeover = true; set('opening'); openPane(); },
    /** Ctrl ends. */
    letGo() { if (ctrl) { ctrl = ''; changed(); } },
    /** What went out before has left the browser. */
    sent: () => !ws?.bufferedAmount,
    /** The screen's lines, without what the program showed before. */
    lines: () => (term ? Array.from({ length: term.rows }, (_, i) => term.buffer.active.getLine(term.buffer.active.baseY + i)?.translateToString(true) || '') : []),
    /** bytes: for a key that is not one of LIVE_KEYS. */
    async press(key, bytes) {
      if (bytes) return send(bytes);
      if (key === 'own') {
        own = !own;
        try { localStorage.setItem(OWN, own ? '1' : ''); } catch (_) { /* for this visit only */ }
        set('opening');
        next();
      } else if (key === 'ctrl') { ctrl = { '': 'once', once: 'locked', locked: '' }[ctrl]; changed(); }
      else if (key === 'paste') {
        const at = ch, asked = keys.asks(), text = await navigator.clipboard.readText(); // the browser may ask first
        if (ch === at && keys.asks() === asked) paste(text);
      }
      else {
        const [, , code] = LIVE_KEYS.find(([k]) => k === key);
        send(/[A-D]/.test(code) ? '\x1b' + (term.modes.applicationCursorKeysMode ? 'O' : '[') + code : code);
      }
    },
  };
}
