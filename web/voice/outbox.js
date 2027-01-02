// Messages to an agent that wait until its computer answers again, under its
// chat. They are in this tab's sessionStorage, each with an id of its own that is
// also its Idempotency-Key, and go by themselves only from the page that holds the
// Web Lock of that id: a duplicated tab has the same messages and not the lock.
// The daemon forgets its keys when it restarts, so nothing is ever sent twice here:
// without an answer the user looks and decides. The app has the same table
// (ios/Sources/SheepdogKit/AgentOutbox.swift).

import { esc } from '../static/markdown.js';
import { newIdempotencyKey } from './approvals.js';
import { chatOffered, chatRows, stillSent } from './chat.js';
import { nameOf } from './model.js';
import { SETTLE_MS } from './ui.js';

const KEPT = 'sheepdog.outbox';
const MIN = 60_000;
export const FRESH_MS = 10 * MIN; // so long a message may go by itself
const ANSWER_MS = 5000, CHAT_MS = 3000;
const CLOCK_MS = MIN; // a clock that is so far back was set back
const LIMIT = 20; // messages for one agent
const MINUTE_MS = 10_000; // how often the lines look at the clock

const TITLES = { send: 'Send', again: 'Send again', try: 'Try again', term: 'Look in the terminal', edit: 'Edit', copy: 'Copy', delete: 'Delete' };
const old = (m, now) => m.late || now < m.written || now - m.written >= FRESH_MS;

/** "25 min", "3 h", "2 days". A clock that went back says 0 min. */
function age(ms) {
  const min = Math.max(0, Math.floor(ms / MIN));
  if (min < 60) return min + ' min';
  if (min < 24 * 60) return Math.floor(min / 60) + ' h';
  const days = Math.floor(min / (24 * 60));
  return days === 1 ? '1 day' : days + ' days';
}

/** What a fresh answer of the computer says about the agent a message is for. */
export function situation(m, app) {
  const a = app?.agents?.find((x) => x.pane_id === m.pane && (x.first_seen || '') === m.seen);
  if (!a || a.state === 'exited') return { here: false };
  const card = Boolean(app.questions?.some((q) => q.pane_id === m.pane && q.kind === 'answer_prompt' && q.options?.length)); // one that can be answered here
  const answered = a.state === 'blocked' && Boolean(a.last_block?.answered && !a.last_block.unread); // its answer is on the way into the terminal
  return { here: true, asks: card || answered, unread: a.state === 'blocked' && !card && !answered, holds: Boolean(a.held_message) };
}

/** The messages of one agent as rows: the line under each, what sends (above), and the last row, in
 * which Delete is always the outermost. list: in the order they were written; s: their situation. */
export function outboxRows(list, { offline, s = { here: true }, editing = '', now = Date.now(), host = 'your computer' }) {
  let stopped = false, going = false; // an earlier one asks or is edited; one is on its way
  const late = offline && list.some((m) => m.state === 'waits' && m.id !== editing && old(m, now));
  const rows = list.map((m) => {
    const row = { id: m.id, text: m.text, line: '', quiet: true, above: [], last: [], can: !offline };
    const asks = (line, above, last = ['edit', 'delete']) => Object.assign(row, { line, above, last, quiet: false });
    if (m.id === editing) stopped = true;
    else if (m.state === 'going') { row.line = 'Sending…'; going = true; }
    else if (!offline && !s.here) asks('This agent closed.', [], ['copy', 'delete']);
    else if (m.state === 'unsure') { asks('This may have arrived. Look in the chat first.', ['again'], ['delete']); stopped = true; }
    else if (m.state === 'refused') { asks('Not sent. ' + m.why, m.status === 409 && s.unread && !offline ? ['term', 'try'] : ['try']); stopped = true; }
    else if (offline) Object.assign(row, { line: late ? `Not sent. Sheepdog asks you when ${host} is connected.` : 'goes', last: ['edit', 'delete'] });
    else if (stopped || s.asks || s.holds) Object.assign(row, { line: stopped ? 'Goes after the one above.' : s.asks ? 'Goes after your answer.' : 'Goes when the agent is done.', last: ['edit', 'delete'] });
    else if (!going && old(m, now)) { asks(`Written ${age(now - m.written)} ago. Send it now?`, ['send']); stopped = true; }
    else row.line = 'Sending…'; // next, or right behind one on its way
    return row;
  });
  let same = 1; // one line, under the last that it is true for
  rows.forEach((row, i) => {
    const more = row.quiet && row.line && rows[i + 1]?.quiet && rows[i + 1].line === row.line;
    if (row.line === 'goes') row.line = (same === 1 ? 'Goes' : same + ' messages go') + ` when ${host} is connected. Keep Sheepdog open.`;
    if (more) { row.line = ''; same++; if (rows[i + 1].line !== 'goes') same = 1; } else same = 1;
  });
  return rows;
}

/** The message that goes now without a tap. */
export function nextOf(list, { offline, s, editing, now }) {
  const m = list[0];
  return !offline && s.here && !s.asks && !s.holds && m?.state === 'waits' && m.mine && m.id !== editing && !old(m, now) ? m : null;
}

/** Words that cannot wait: nobody would know what they do by then. */
export function needs(words) {
  const first = words.trim().split(/\s/)[0];
  if (/^\/[^/]*$/.test(first)) return 'Commands need a connection.';
  return words.includes('/attachments/') ? 'Pictures need a connection.' : '';
}

export function rowHTML(r) {
  const button = (b, cls) => `<button class="${cls}" data-outbox="${b}" data-id="${esc(r.id)}"${r.can || cls !== 'pill2 quiet' || b === 'term' ? '' : ' disabled'}>${TITLES[b]}</button>`;
  const line = r.line.startsWith('Not sent. ') && !r.quiet ? '<span class="bad">Not sent.</span> ' + esc(r.line.slice(10))
    : esc(r.line).replace(/^(Written )(.*)( ago\.)/, '$1<span aria-live="off"><time>$2</time></span>$3'); // put() turns the minutes alone, and nothing says them again
  return `<div class="me"><span class="sr">You, not sent yet: </span><span class="plain">${esc(r.text)}</span></div>`
    + (line && `<p class="sm ${r.quiet ? 'mu' : ''}" role="status">${line}</p>`)
    + (r.above.length ? '<div class="out-send">' + r.above.map((b) => button(b, 'pill2 quiet')).join('') + '</div>' : '')
    + (r.last.length ? '<div class="out-last">' + r.last.map((b) => button(b, 'out-link')).join('') + '</div>' : '');
}

/** storage, locks: the tab's own; act, read: one request; field: the words in the field, to get and to set;
 * shows: shows words that arrived in the chat in sight; terminal: shows the agent's terminal. */
export function createOutbox({ state, storage, locks, act, read, changed: say, field, shows = () => {}, terminal = () => {}, box, clock = Date.now, copy = (s) => navigator.clipboard?.writeText(s) }) {
  let list = [], latest = clock(), looked = 0;
  let editing = null; // { id, pane, aside }: the message in the field, and what was there before
  let trouble = ''; // the words that could not be kept
  const sending = new Set(); // by pane: one at a time
  const known = {}; // the agents, by pane: one can close while words for it wait
  let drawn = '', drawnAt = Infinity, down = null; // what the buttons are on the screen, since when, and what they were under the finger

  const changed = () => { queueMicrotask(say); }; // it is also called while the page is drawn
  const host = () => state.host || 'your computer';
  const seenOf = (a) => a?.first_seen || '';
  const agentOf = (pane) => state.appState?.agents?.find((a) => a.pane_id === pane);
  const online = () => !state.offline && Boolean(state.appState);

  function save() {
    try {
      if (list.length) storage.setItem(KEPT, JSON.stringify({ at: clock(), list: list.map(({ mine, ...m }) => m) }));
      else storage.removeItem(KEPT);
      return true;
    } catch (_) { return false; }
  }

  /** Whether this page is the only one that may send it. Held until the page closes. */
  const claim = (id) => new Promise((resolve) => {
    locks.request('sheepdog.outbox.' + id, { ifAvailable: true }, (lock) => {
      resolve(Boolean(lock));
      return lock ? new Promise(() => {}) : undefined;
    }).catch(() => resolve(false));
  });

  function load() {
    let kept = null;
    try { kept = JSON.parse(storage.getItem(KEPT)); } catch (_) { /* nothing that can be read */ }
    if (!Array.isArray(kept?.list)) return;
    latest = Math.max(latest, kept.at || 0);
    list = kept.list.map((m) => (m.state === 'going' ? { ...m, state: 'unsure' } : m)); // the page closed between the request and its answer
    for (const m of list) {
      // Without the lock another tab has it, or nobody can say so: decided here, once.
      (locks ? claim(m.id) : Promise.resolve(false)).then((mine) => {
        m.mine = mine;
        if (!mine && m.state === 'waits') m.state = 'unsure';
        save();
        look();
        changed();
      });
    }
  }

  const ofPane = (pane) => {
    const seen = seenOf(agentOf(pane) || known[pane]);
    const all = list.filter((m) => m.pane === pane);
    return { mine: all.filter((m) => m.seen === seen), others: all.filter((m) => m.seen !== seen) }; // others: for an earlier agent in the pane
  };
  const how = (mine) => ({ offline: !online(), s: mine.length && online() ? situation(mine[0], state.appState) : { here: true }, editing: editing?.id, now: clock(), host: host() });

  function rows(pane) {
    const { mine, others } = ofPane(pane);
    return [...outboxRows(others, { offline: false, s: { here: false }, now: clock() }), ...outboxRows(mine, how(mine))];
  }
  /** What the buttons are and do. The minutes in a line are no change. */
  const mark = (pane) => rows(pane).map((r) => [r.id, r.line.replace(/^Written .* ago/, 'Written'), r.above, r.can, r.last].join('|')).join('\n');

  /** Time went by: a message can have become too old to go by itself, and stays so. */
  function tick() {
    const now = clock();
    if (list.length && Math.abs(now - looked) >= MINUTE_MS) { looked = now; look(); changed(); }
  }

  function look() {
    const now = clock(), back = now < latest - CLOCK_MS;
    latest = now;
    for (const a of state.appState?.agents || []) known[a.pane_id] = a;
    let older = false;
    for (const m of list) if (m.state === 'waits' && !m.late && (back || old(m, now))) older = m.late = true;
    if (older) save();
    for (const pane of new Set(list.map((m) => m.pane))) {
      if (sending.has(pane)) continue;
      const { mine } = ofPane(pane), m = nextOf(mine, how(mine));
      if (m) carry(m);
    }
  }

  const chatOf = (pane) => read('/api/agents/' + encodeURIComponent(pane) + '/chat', CHAT_MS).catch(() => null);

  /** One try. It is written down as going before anything leaves the page; what cannot be written does not go. */
  async function carry(m, tapped = false) {
    const was = m.state;
    m.state = 'going';
    if (!save()) { m.state = was; return; }
    sending.add(m.pane);
    changed();
    const before = await chatOf(m.pane);
    // That took a moment: the connection can have gone, or the agent, and another one can be in its pane.
    const s = online() ? situation(m, state.appState) : { here: false };
    if (!s.here || (!tapped && (s.asks || s.holds))) m.state = was;
    else {
      const r = await act('/api/agents/' + encodeURIComponent(m.pane) + '/input', { text: m.text, first_seen: m.seen }, m.id, 'POST', ANSWER_MS);
      if (!r.error) done(m);
      else if (r.status === 401) m.state = was; // it was not let in, and typed nothing
      else if (r.said && r.status < 500) Object.assign(m, { state: 'refused', why: r.error, status: r.status });
      else if (before?.items && await arrived(m, before)) done(m);
      else m.state = 'unsure';
    }
    save();
    sending.delete(m.pane);
    if (m.state !== was || was !== 'waits') look(); // else when the computer says something new
    changed();
  }
  /** Try again after a refusal: the computer remembers the answer to the old id, and typed nothing. */
  async function renew(m) {
    m.id = newIdempotencyKey();
    save();
    m.mine = locks ? await claim(m.id) : true;
  }
  /** The chat has the words, after its last line from before the try. */
  async function arrived(m, before) {
    const now = await chatOf(m.pane);
    return Boolean(now?.items) && !stillSent([{ text: m.text, at: clock(), after: before.items.at(-1)?.line ?? -1 }], now.items, clock()).length;
  }
  function done(m) {
    list = list.filter((x) => x !== m);
    shows(m.pane, m.text);
  }

  /** Whether the field's words wait here in place of going at once. */
  function takes(pane) {
    const a = agentOf(pane);
    if (!a || !seenOf(a) || a.view_only || !chatOffered(state.features)) return false;
    return !online() || editing?.pane === pane || ofPane(pane).mine.length > 0;
  }

  /** Keeps the words, and sends them as soon as it may; false when they stay in the field. */
  async function write(pane, text) {
    const a = agentOf(pane);
    if (!a || !seenOf(a) || off(pane, text)) return false;
    const m = { id: newIdempotencyKey(), pane, seen: seenOf(a), name: nameOf(a), text, written: clock(), state: 'waits' };
    const before = list, at = editing?.pane === pane ? list.findIndex((x) => x.id === editing.id) : -1;
    list = at < 0 ? [...list, m] : list.map((x, i) => (i === at ? m : x));
    if (!save()) {
      list = before;
      trouble = text;
      changed();
      return false;
    }
    trouble = '';
    const aside = at < 0 ? '' : editing.aside;
    editing = null;
    field(aside);
    changed();
    m.mine = locks ? await claim(m.id) : true;
    look();
    changed();
    return true;
  }

  const full = (pane) => editing?.pane !== pane && ofPane(pane).mine.length >= LIMIT;
  /** Why Send is off for these words. */
  const off = (pane, text) => (!online() && needs(text)) || (full(pane) ? LIMIT + ' messages wait already. Send is off until one has gone.' : '');
  /** The line over the field. */
  const note = (pane, text) => (trouble && trouble === text.trim() ? { bad: true, text: 'Could not keep this message. It is still in the field.' } : { text: takes(pane) ? off(pane, text) : '' });

  /** The message that was in the field is as it was, and so is the field. */
  function leave() {
    if (!editing) return;
    const { aside } = editing;
    editing = null;
    field(aside);
    look();
    changed(); // its line and its buttons are back
  }

  function press(what, id) {
    const m = list.find((x) => x.id === id);
    const r = m && rows(m.pane).find((x) => x.id === id);
    if (!r || ![...r.above, ...r.last].includes(what)) return;
    if (what === 'term') return terminal(m.pane);
    if (what === 'copy') return void copy(m.text);
    if (what === 'edit') {
      editing = { id, pane: m.pane, aside: editing ? editing.aside : field() };
      field(m.text);
    } else if (what === 'delete') {
      const before = list;
      list = list.filter((x) => x !== m);
      if (!save()) list = before; // it would be back after a reload, and go
      look();
    } else if (r.can && !sending.has(m.pane)) {
      if (m.state === 'refused') renew(m);
      carry(m, true);
    }
    changed();
  }

  // ---- what a finger means (the buttons can change under it)
  const time = () => performance.now();
  const stands = (pane) => drawn === mark(pane) && time() - drawnAt >= SETTLE_MS;
  let shown = ''; // the pane on the screen
  box?.addEventListener('pointerdown', () => { down = { counts: stands(shown), mark: mark(shown) }; }, true);
  box?.addEventListener('click', (e) => {
    const b = e.target.closest?.('[data-outbox]');
    if (!b) return;
    const meant = e.detail === 0 || !down ? stands(shown) : down.counts && down.mark === mark(shown); // detail 0: a key
    if (meant) press(b.dataset.outbox, b.dataset.id);
  });

  /** For chat.js: what it compares, and the rows under the conversation. */
  const around = (pane) => (ofPane(pane).mine.length || ofPane(pane).others.length || state.offline ? [state.offline, ...rows(pane).map(rowHTML)].join('\n') : false);
  function draw(pane, chat, more) {
    shown = pane;
    const now = mark(pane);
    if (now !== drawn) {
      [drawn, drawnAt] = [now, Infinity];
      const on = () => { if (drawn === now) drawnAt = time(); };
      if (globalThis.requestAnimationFrame) requestAnimationFrame(on); else on();
    }
    const waiting = rows(pane).map((r) => { const html = rowHTML(r); return { key: 'o' + r.id, cls: 'user waits', of: html, html: () => html }; });
    const nothing = state.offline && !chat.known && !chat.items.length;
    const said = nothing ? [{ key: 'none', cls: 'hero mu', of: host(), html: () => `<p class="big">No chat on this page yet</p><p>It loads when ${esc(host())} is connected.</p>` }]
      : chatRows(state.offline ? { ...chat, trouble: '', working: false } : chat, more);
    return [...said.filter((r) => !waiting.length || r.key !== 'none'), ...waiting];
  }

  load();
  return {
    takes, write, note, off, leave, press, look, tick, draw,
    inChat: { around, draw: (chat, more, pane) => draw(pane, chat, more) }, // for createChat
    editing: (pane) => editing?.pane === pane,
    /** An agent that closed while words for it wait. */
    left: (pane) => (online() && !agentOf(pane) && list.find((m) => m.pane === pane) ? known[pane] || { pane_id: pane, alias: list.find((m) => m.pane === pane).name, first_seen: list.find((m) => m.pane === pane).seen } : null),
    /** A reload now could cost the answer, or the right to send. */
    busy: () => sending.size > 0 || Boolean(editing) || (!locks && list.length > 0),
  };
}

/** The outbox of this page. ui: the page, once it is there. */
export const wireOutbox = ({ state, authedFetch, act, changed, ui }) => createOutbox({
  state, act, changed, storage: sessionStorage, locks: navigator.locks, box: document.getElementById('agent-chat-rows'),
  read: (url, ms) => authedFetch(url, { cache: 'no-store' }, ms).then((r) => (r.ok ? r.json() : null)),
  field: (words) => ui().words(words), terminal: () => ui().agent.terminal(),
  shows: (pane, text) => { if (ui().agent.id() === pane) ui().agent.sending(text)?.(true); },
});
