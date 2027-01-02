// The keys under an agent's terminal: in front what this agent can do now, then
// the keys that are always there. When a question comes, no key that was meant
// for the terminal may answer it: all but Esc are dead until the bar for it has
// stood for a moment. The app has the same rules (AgentKeys.swift, KeyClock.swift),
// and the tests of both read one table: agent-keys.json.

import { put } from './screens.js';
import { SETTLE_MS } from './ui.js';

/** Word, real key, bytes, spoken name. */
export const FRONT = {
  stop: ['Stop', 'esc', '\x1b', 'Stop, escape'],
  background: ['Background', '⌃B', '\x02', 'Background, Control B'],
  tasks: ['Tasks', '⌃T', '\x14', 'Tasks, Control T'],
  details: ['Details', '⌃O', '\x0f', 'Details, Control O'],
  rewind: ['Rewind', 'esc esc', '\x1b\x1b', 'Rewind, escape twice'],
};

/** Agent, state, and its keys, each with the version of the agent it was tried in. Not tried: null, and it is not shown. */
export const TABLE = [
  ['claude', 'works', [['stop', '2.1.358'], ['background', '2.1.358'], ['tasks', '2.1.358']]],
  ['claude', 'waits', [['details', '2.1.358'], ['esc'], ['rewind', '2.1.358']]],
  ['codex', 'works', [['stop', '0.154.0']]],
  ['agy', 'works', [['details', null]]],
  ['agy', 'waits', [['details', '1.6.4']]],
];

const PHASE = { working: 'works', idle: 'waits', done: 'waits' };
const LASTS_MS = 500; // so long a state lasts before the bar follows it
const REWIND_MS = 1000; // a second Esc after Stop must not become Rewind
const HOLD_MS = 400, EACH_MS = 45, LONGEST_MS = 10_000; // a held arrow
const REPEATS = ['left', 'up', 'down', 'right'];
const ESC = ['esc', 'stop'];
// What xterm.js answers by itself: no one typed it, and a program waits for it.
const REPORT = /^\x1b(?:\[(?:[?>][\d;]*\$?[a-z]|\d+(?:;\d+)?[Rn]|[IO]$)|[\]P].)/;

/** The front keys for an agent in this state; none at a question. */
export const frontOf = (kind, state, asks) => (asks ? [] : (TABLE.find(([k, s]) => k === kind && s === PHASE[state])?.[2] || []).filter(([, proved]) => proved !== null).map(([key]) => key));

/** What the agent waits for at a screen of its own: '' is nothing. Another question is another string. */
export function asksNow(a, questions) {
  if (!a) return '';
  const q = questions?.find((x) => x.pane_id === a.pane_id);
  if (q) return 'question ' + q.id;
  if (a.state === 'blocked' || (a.last_block?.unread && a.attention?.group === 'needs_you' && a.state !== 'working')) return 'blocked ' + (a.last_block?.seen_at || '');
  return PHASE[a.state] ? '' : 'unknown';
}

/** Whether Claude Code's own line is empty; null when the screen does not say. Esc twice would take the words in it. */
export function ownLineEmpty(lines) {
  const at = lines.findLastIndex((l) => l.startsWith('❯'));
  const rule = (l) => /^─{3}/.test(l || '');
  if (at < 1 || !rule(lines[at - 1])) return null;
  if (lines[at].slice(1).trim()) return false;
  return rule(lines[at + 1]) ? true : null;
}

const same = (a, b) => a?.join() === b?.join();

/** When a key counts. Times are ms on one clock; a press counts by when it came down. */
export function keyClock(settle = SETTLE_MS) {
  let ask = '', endedAt = -Infinity, escAt = -Infinity;
  let shown = null, wanted = null, since = 0, finger = false; // the front keys on the bar, and those for the state now
  let picture = 0, drawnAt = -Infinity; // what stands on the bar, and since when; null: not drawn yet
  const change = (front) => { shown = front; picture++; drawnAt = null; };
  const stood = (at) => drawnAt !== null && at - drawnAt >= settle;
  return {
    asks: () => ask, shown: () => shown || [], picture: () => picture,
    /** True: a question came, or another one. */
    learns(asked, front, at) {
      const came = Boolean(asked) && asked !== ask;
      if (!asked && ask) endedAt = at;
      ask = asked;
      if (!same(front, wanted)) since = at;
      wanted = front;
      if (came || (ask && !shown)) change(front);
      else if (!shown) shown = front; // the page has just opened: nothing stood there before
      return came;
    },
    /** True: the bar follows a state that has lasted. */
    turns(at) {
      if (ask || finger || !shown || same(wanted, shown) || at - since < LASTS_MS) return false;
      change(wanted);
      return true;
    },
    finger(down) { finger = down; },
    drawn(which, at) { if (which === picture && drawnAt === null) drawnAt = at; },
    /** The bar left the page. */
    gone() { shown = null; finger = false; drawnAt = -Infinity; },
    esc(at) { escAt = at; },
    types: (at) => (ask ? stood(at) : at >= endedAt),
    takes(key, at) {
      if (ask && ESC.includes(key)) return true;
      if (at < endedAt || !stood(at)) return false;
      return key !== 'rewind' || at - escAt >= REWIND_MS;
    },
  };
}

/** The bar in `box`. live: terminal.js's; isLive: it is shown, not the picture; base: today's keys;
 * lines: the screen's; send: a key of the daemon's short list; ready: keys can go out now;
 * reach: the computer answers. Without it nothing that is pressed or typed goes, now or later. */
export function createKeys({ box, agent, questions, live, isLive, base, lines, send, ready, reach = () => true, now = () => performance.now(), clock = keyClock() }) {
  let downAt = null; // when the finger that is or was on the bar came down
  let hold = null; // the arrow that is held
  let repeated = false; // the press that ends now has sent its keys
  let settling = 0;

  function learn() {
    const a = agent(), asked = asksNow(a, questions());
    const came = clock.learns(asked, frontOf(a?.kind, a?.state, asked), now());
    if (hold && (came || a?.state !== hold.state)) release();
    if (!came) return;
    live().letGo();
    if (!box.hidden) draw(); // also while a finger holds the page still
  }

  /** The bar as it is now; `shows`: the terminal is on the page. */
  function paint(shows) {
    box.hidden = !shows;
    if (!shows) { release(); return clock.gone(); }
    learn();
    clock.turns(now());
    draw();
  }
  let pictured = 0, fitted = 0;
  /** A row that goes on past the edge ends in the middle of a key, or nobody would know that it does. */
  function fit() {
    fitted = box.clientWidth;
    const cut = () => {
      const edge = box.getBoundingClientRect().right;
      return box.scrollWidth <= box.clientWidth || [...box.children].some((b) => { const r = b.getBoundingClientRect(); return r.left + 14 <= edge && r.right - 10 >= edge; });
    };
    if (!box.children?.length || box.scrollLeft) return;
    for (const gap of ['', '9px', '11px', '13px', '5px', '15px']) {
      box.style.gap = gap;
      if (cut()) return;
    }
  }
  function draw() {
    const front = clock.shown(), inLive = isLive();
    const rest = base().filter(([k]) => !(k === 'esc' && front.some((f) => ESC.includes(f))));
    const button = ([k, label, , say]) => {
      const on = inLive ? live().on(k) : undefined;
      return '<button data-key="' + k + '"' + (on === 'locked' ? ' data-locked aria-label="Control, locked"' : say ? ' aria-label="' + say + '"' : '') + (on === undefined ? '' : ' aria-pressed="' + Boolean(on) + '"') + '>' + label + '</button>';
    };
    const other = put(box, () => front.map((k) => (FRONT[k] ? '<button data-key="' + k + '" class="does" aria-label="' + FRONT[k][3] + '">' + FRONT[k][0] + '<small>' + FRONT[k][1].replace(/esc/g, 'Esc') + '</small></button>' : button(['esc', 'Esc']))).join('') + rest.map(button).join(''));
    if (other || box.clientWidth !== fitted) fit();
    dim();
    const which = clock.picture();
    if (which === pictured) return;
    pictured = which;
    // Two frames on, it has been seen.
    requestAnimationFrame(() => requestAnimationFrame(() => {
      clock.drawn(which, now());
      clearTimeout(settling);
      settling = setTimeout(dim, SETTLE_MS);
    }));
  }
  /** Pale is what takes no press now. */
  function dim() {
    box.classList.toggle('asked', Boolean(clock.asks()) && !clock.types(now()));
    for (const b of box.querySelectorAll('button.does')) b.disabled = !can(b.dataset.key);
  }
  const can = (key) => (key === 'stop' || !FRONT[key] ? true : isLive() && (key !== 'rewind' || ownLineEmpty(lines()) === true));

  function press(key, e) {
    learn();
    const at = e?.detail && downAt !== null ? downAt : e?.timeStamp ?? now(); // detail 0: a key, not a finger
    const sent = repeated && e?.detail;
    repeated = false;
    if (sent || !reach() || !clock.takes(key, at) || !can(key)) return;
    if (ESC.includes(key)) clock.esc(now());
    if (!isLive()) return send(key === 'stop' ? 'esc' : key, clock.asks());
    if (ready()) return live().press(key, FRONT[key]?.[2]);
  }

  function release() {
    clearTimeout(hold?.timer);
    hold = null;
  }
  function beat() {
    learn();
    if (!hold) return;
    if (!reach() || !ready() || !isLive() || now() - hold.at >= LONGEST_MS) return release();
    if (live().sent()) { repeated = true; live().press(hold.key); } // else the line is slow: no late keys pile up
    hold.timer = setTimeout(beat, EACH_MS);
  }

  box.addEventListener('pointerdown', (e) => {
    learn();
    downAt = e.timeStamp;
    repeated = false;
    release();
    clock.finger(true);
    const b = e.target.closest?.('button'), key = b?.dataset.key;
    if (!REPEATS.includes(key) || e.button || !isLive() || !ready() || !clock.takes(key, downAt)) return;
    b.releasePointerCapture?.(e.pointerId); // or a finger never leaves it
    hold = { key, at: downAt, state: agent()?.state, timer: setTimeout(beat, HOLD_MS) };
    b.addEventListener('pointerleave', release, { once: true });
  });
  for (const end of ['pointerup', 'pointercancel']) window.addEventListener?.(end, () => { release(); clock.finger(false); });
  box.addEventListener('keydown', (e) => { if (e.repeat && /^(Enter| )$/.test(e.key)) e.preventDefault(); }); // a held key on a button presses it once
  box.addEventListener('contextmenu', (e) => e.preventDefault()); // a long press on a phone

  return {
    paint, press, learn, dim,
    asks: clock.asks,
    tick() {
      if (box.hidden) return learn();
      learn();
      if (clock.turns(now())) draw(); else dim();
    },
    /** For what is typed or pasted in the terminal; downAt: when the key came down, for one that repeats by itself. */
    lets(data, at = now()) {
      learn();
      if (!reach()) return REPORT.test(data);
      if (data === '\x1b') { clock.esc(now()); return true; }
      return REPORT.test(data) || clock.types(at);
    },
  };
}
