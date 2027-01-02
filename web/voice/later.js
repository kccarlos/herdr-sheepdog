// Later and Put away (dev/reference/ws-contract.md "Later and Put away"): a row
// leaves the list for a while. It moves a row, never an agent: nothing here
// answers, stops or closes one. The daemon decides when a row is back.

import { esc } from '../static/markdown.js';
import { openQuestions } from './approvals.js';
import { runShort } from './background.js';
import { limitLook } from './limit.js';
import { clock, movedTo, nameOf, stateFor } from './model.js';
import { avatar, icon, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const UNDO_MS = 5000;
const TAKEN_MS = 4000; // a computer that takes longer did not save it

const at = (day, hour) => new Date(day.getFullYear(), day.getMonth(), day.getDate() + (hour < 24 ? 0 : 1), hour % 24);
const sameDay = (a, b) => a.toDateString() === b.toDateString();

/** The times a question can be put off to, in this browser's own zone. */
export function laterTimes(now = new Date()) {
  const today = at(now, 8);
  const morning = today > now ? today : at(now, 24 + 8);
  return [
    { label: 'In 1 hour', until: new Date(now.getTime() + 3600_000) },
    ...(now.getHours() < 17 ? [{ label: 'This evening', until: at(now, 18) }] : []),
    { label: sameDay(morning, now) ? 'This morning' : 'Tomorrow morning', until: morning },
  ];
}

/** "18:00", "tomorrow, 8:00" or "Monday, 8:00"; day names today too. */
export function backAt(until, now = new Date(), day = false) {
  const t = new Date(until), time = clock(t).replace(/\s/g, '\u00a0'); // no line ends inside "8:00 AM"
  if (sameDay(t, now)) return (day ? 'today, ' : '') + time;
  return (sameDay(t, at(now, 24)) ? 'tomorrow' : t.toLocaleDateString([], { weekday: 'long' })) + ', ' + time;
}

/** What can be done with the row of a: 'later' while it has an open question, also
 * when its state says done (agy's do), 'away' while it is done, '' for any other.
 * Not for projects, and not for what can only be looked at. */
export function moveOf(app, a) {
  if (!a?.attention || a.view_only || a.project || a.labels?.['sheepdog.project'] || movedTo(a)) return '';
  if (openQuestions(app).some((q) => q.pane_id === a.pane_id && !q.factory)) return 'later';
  return a.attention.group === 'done' ? 'away' : '';
}

/** The agents put off, the next one first, and those put away. */
export function movedAgents(app) {
  const list = (app?.agents || []).filter((a) => movedTo(a));
  const name = (a) => nameOf(a).toLowerCase();
  return {
    later: list.filter((a) => movedTo(a) === 'later').sort((a, b) => Date.parse(a.attention.later.until) - Date.parse(b.attention.later.until)),
    away: list.filter((a) => movedTo(a) === 'put_away').sort((a, b) => (name(a) < name(b) ? -1 : 1)),
  };
}

/** A row with its button, from outside: what is in the row is its own matter. */
export function movable(row, { move, pane, name }) {
  if (!move) return row;
  const label = (move === 'later' ? 'Later: ' : 'Put away ') + name;
  return `<div class="moves">${row}<button class="ib move" data-move="${move}" data-pane="${esc(pane)}" aria-label="${esc(label)}"${move === 'later' ? ' aria-haspopup="menu"' : ''}>${icon(move)}${icon('dots')}</button></div>`;
}

/** The foot of the list: each line only when it has agents. */
export function movedFoot(app, now = new Date()) {
  const { later, away } = movedAgents(app);
  if (!later.length && !away.length) return '';
  const line = (what, text, next = '') => `<button class="ev" data-list="${what}">${icon(what)}<b class="grow">${text}</b>${next ? `<span>${esc(next)}</span>` : ''}${icon('right')}</button>`;
  const until = later.length && new Date(later[0].attention.later.until);
  const next = later.length < 2 ? until && backAt(until, now) : 'next ' + (sameDay(until, now) ? 'at ' : '') + backAt(until, now);
  return '<div class="moved-foot">' + (later.length ? line('later', `Later (${later.length})`, next) : '') + (away.length ? line('away', `Put away (${away.length})`) : '') + '</div>';
}

const PAGES = {
  later: { title: 'Later', none: 'No question is put off.', foot: 'A row comes back at its time, or earlier when the agent goes on or asks something else. Tap a row to open the agent; you can answer there at any time.' },
  away: { title: 'Put away', none: 'No agent is put away.', foot: 'An agent comes back by itself when it works again or needs you. Put away does not close it.' },
};

/** The page of one of the two, in the place of the list. */
export function movedPage(app, what, on = '', now = Date.now()) {
  const { title, none, foot } = PAGES[what];
  const since = (a) => {
    const limit = limitLook(a, now);
    if (limit) return limit.short;
    if (runShort(a.running, true)) return 'Done, ' + runShort(a.running, true);
    const word = a.state === 'done' ? 'Done' : 'Idle', when = stateFor(a.state_since, now);
    return !when ? word : when === 'now' ? word + ' just now' : / min$/.test(when) ? `${word} ${when} ago` : `${word} since ${when}`;
  };
  const row = (a) => {
    const said = what === 'later'
      ? [openQuestions(app).find((q) => q.pane_id === a.pane_id)?.question || a.last_block?.question, 'Back ' + backAt(a.attention.later.until, new Date(now), true)]
      : [a.last_task || a.last_result?.spoken, since(a)];
    return `<div class="row"><button class="row" data-agent="${esc(a.pane_id)}"${a.pane_id === on ? ' aria-current="page"' : ''}>${avatar(...(what === 'later' ? ['b', 'ask'] : ['d', 'check']))}<span class="grow"><b class="cut">${esc(nameOf(a))}</b>${said[0] ? `<span class="mu sm cut">${esc(said[0])}</span>` : ''}<span class="mu sm">${esc(said[1])}</span></span></button>`
      + `<button class="pill2 quiet" data-back="${esc(a.pane_id)}" aria-label="${esc('Bring back ' + nameOf(a))}">Bring back</button></div>`;
  };
  const list = movedAgents(app)[what];
  return `<div class="list-top"><button class="ib" data-list="" aria-label="Back to all agents">${icon('left')}</button><h2 id="moved-title" tabindex="-1">${title}</h2></div>`
    + (list.length ? list.map(row).join('') + `<p class="mu sm">${foot}</p>` : `<p class="hero mu">${none}</p>`);
}

/** Moves rows on the page: at once, and back when the computer did not save it.
 * heading() is where the keyboard goes when no row is left; slid(): rows have moved under
 * the finger, so no answer takes a tap for a while. */
export function createLater({ state, act, tell, refresh, repaint, heading, agent, toList, slid }) {
  const over = new Map(); // pane: { attention, own }, what was just done and by which move, until the daemon's state has it
  let bar = null; // { text, act, run }, the line above the field
  let ends;
  let list = ''; // 'later' or 'away' while that page is open
  let menu = null; // { pane, id, from }

  const on = () => Boolean(state.features?.includes?.('agent-later'));
  const find = (pane) => state.appState?.agents?.find((a) => a.pane_id === pane);
  const host = () => state.host || 'Your computer';

  /** The daemon's state with the moves it does not know yet. */
  const apply = (app) => (over.size && app.agents ? { ...app, agents: app.agents.map((a) => (over.has(a.pane_id) ? { ...a, attention: over.get(a.pane_id).attention } : a)) } : app);
  function show(pane, attention, own) {
    over.set(pane, { attention, own });
    state.appState = apply(state.appState);
    repaint();
  }

  function say(next, ms = UNDO_MS) {
    clearTimeout(ends);
    bar = next;
    if (next) {
      tell(next.text);
      ends = setTimeout(function end() {
        if ($('moved').matches(window.matchMedia('(hover: hover)').matches ? ':hover, :focus-within' : ':focus-within')) ends = setTimeout(end, 1000); // somebody is about to press it
        else say(null);
      }, ms);
    }
    paint();
  }

  /** The rows one can land on, as they stand. */
  const rows = () => [...$('rest').querySelectorAll('.row[data-agent], .q.min[data-pane]')].filter((r) => r.offsetParent);
  const paneOf = (r) => r.dataset.agent || r.dataset.pane;
  /** Who gets the keyboard when the row of pane has gone: the next, else the one before. */
  function neighbour(pane) {
    const all = rows().map(paneOf), i = all.indexOf(pane);
    return all[i + 1] || all[i - 1] || '';
  }
  const focus = (pane) => (rows().find((r) => paneOf(r) === pane) || heading()).focus({ preventScroll: true });
  const inRow = (pane) => { const f = document.activeElement; return f?.dataset?.agent === pane || f?.dataset?.pane === pane || f?.dataset?.back === pane || $('move-menu').contains(f); };

  /** Sends one move. body: also a promise of it, or of null when there is nothing to send. look: how the row's attention is from
   * now on; done: the line that says so. Another move of the same row takes over from it. */
  async function move(pane, path, body, look, done, land) {
    const a = find(pane);
    if (!a) return;
    const was = a.attention, here = inRow(pane) || land, next = here && !land ? neighbour(pane) : pane;
    const own = {}, mine = () => over.get(pane)?.own === own;
    close(false);
    show(pane, look, own);
    slid();
    if (here) focus(next);
    const sent = (async () => {
      const what = await body;
      return what ? act('/api/agents/' + encodeURIComponent(pane) + '/' + path, what, undefined, 'POST', TAKEN_MS) : { attention: look };
    })();
    if (!done && bar?.pane === pane) say(null);
    if (done) say({ pane, text: done, act: 'Undo', run: () => undo(pane, path, was, sent, body) });
    const r = await sent;
    if (!mine()) return r;
    if (r.error) {
      over.delete(pane);
      if (find(pane)) state.appState = { ...state.appState, agents: state.appState.agents.map((x) => (x.pane_id === pane ? { ...x, attention: was } : x)) };
      say(r.lost ? { text: `Not saved. ${host()} did not answer.`, act: 'Try again', run: () => move(pane, path, body, look, done, land) } : { text: 'Not saved. ' + sentence(r.error) }, 2 * UNDO_MS);
      repaint();
      slid();
      refresh();
      return r;
    }
    show(pane, r.attention, own);
    await refresh(); // the read that began after it was saved
    if (mine()) over.delete(pane);
    return r;
  }
  const sentence = (s) => s[0].toUpperCase() + s.slice(1).replace(/\.?$/, '.');

  /** The row is back at once; the request waits for the answer to the first. Without
   * one it may have been saved all the same, so the contrary goes out; refused, nothing was. */
  function undo(pane, path, was, sent, body) {
    say(null);
    const contrary = body.pending_id ? { pending_id: body.pending_id, off: true } : { on: false, turn: body.turn };
    return move(pane, path, sent.then((r) => r.undo || (r.lost ? contrary : null)), was, '', true);
  }

  function away(pane) {
    const a = find(pane);
    if (moveOf(state.appState, a) !== 'away') return;
    const { later, ...rest } = a.attention;
    return move(pane, 'put-away', { on: true, turn: a.attention.turn || 0 }, { ...rest, unread: false, put_away: true }, nameOf(a) + ' is put away');
  }

  function until(pane, id, t) {
    const a = find(pane);
    if (!a) return;
    const at = t.toISOString(), { back_from_later, ...rest } = a.attention;
    const same = sameDay(t, new Date());
    return move(pane, 'later', { pending_id: id, until: at }, { ...rest, later: { pending_id: id, until: at } }, `${nameOf(a)} is back ${same ? 'at ' : ''}${backAt(t)}`);
  }

  function back(pane) {
    const a = find(pane), what = movedTo(a);
    if (!what) return;
    const { later, put_away, ...rest } = a.attention;
    return what === 'later' ? move(pane, 'later', { pending_id: later.pending_id, off: true }, rest) : move(pane, 'put-away', { on: false }, rest);
  }

  /** The times, beside what was pressed. dots: the row's, which put nothing away by themselves. */
  function open(pane, from, dots = false) {
    const app = state.appState, a = find(pane), how = moveOf(app, a);
    if (how === 'away' && !dots) return away(pane);
    if (!how) return;
    const id = how === 'later' ? openQuestions(app).find((q) => q.pane_id === pane).id : '';
    menu = { pane, id, from };
    const item = (text, attrs, time = '') => `<button role="menuitem" ${attrs}>${icon(how)}<span class="grow">${text}</span>${time ? `<time>${esc(time)}</time>` : ''}</button>`;
    const box = $('move-menu');
    box.innerHTML = how === 'away' ? item('Put away', 'data-away')
      : `<p class="mu sm">${esc(nameOf(a))} keeps waiting. Nothing is answered.</p>` + laterTimes().map((t) => item(t.label, `data-until="${t.until.toISOString()}"`, clock(t.until))).join('');
    box.setAttribute('aria-label', (how === 'away' ? '' : 'Later: ') + nameOf(a));
    box.hidden = false;
    const r = from.getBoundingClientRect(), w = box.offsetWidth, h = box.offsetHeight;
    const page = document.body.getBoundingClientRect();
    box.style.left = Math.max(8, Math.min(r.right - w, page.width - w - 8)) + 'px';
    box.style.top = Math.max(8, r.bottom + 6 + h > page.height ? r.top - h - 6 - page.top : r.bottom + 6 - page.top) + 'px';
    box.querySelector('button').focus({ preventScroll: true });
  }
  function close(focusBack = true) {
    if (!menu) return;
    const { from } = menu;
    menu = null;
    if (focusBack && $('move-menu').contains(document.activeElement)) from.focus?.({ preventScroll: true });
    $('move-menu').hidden = true;
  }

  function openList(what) {
    list = what;
    repaint();
    toList(what);
    (what ? $('moved-title') : $('rest').querySelector('[data-list]') || heading())?.focus();
  }

  function paint() {
    $('moved').hidden = !bar;
    put($('moved'), () => (bar ? `<span class="grow">${esc(bar.text)}</span>${bar.act ? `<button>${esc(bar.act)}</button>` : ''}` : ''));
    if (menu && !(menu.id ? openQuestions(state.appState).some((q) => q.id === menu.id) : moveOf(state.appState, find(menu.pane)) === 'away')) close(); // it went on
    const a = agent(), what = on() ? movedTo(a) || moveOf(state.appState, a) : '';
    $('act-move').hidden = !what;
    $('act-move').textContent = { later: movedTo(a) ? 'Bring back' : 'Later ›', away: 'Put away' }[what] || 'Bring back';
    $('act-move').dataset.pane = a?.pane_id || '';
  }

  $('moved').addEventListener('click', (e) => { if (e.target.closest('button')) bar?.run(); });
  $('move-menu').addEventListener('click', (e) => {
    const b = e.target.closest('button');
    if (!b || !menu) return;
    if (b.dataset.until) until(menu.pane, menu.id, new Date(b.dataset.until));
    else away(menu.pane);
  });
  $('move-menu').addEventListener('keydown', (e) => {
    e.stopPropagation(); // its keys are its own: no 1 to 3, no Esc that stops the voice
    const items = [...$('move-menu').querySelectorAll('button')], i = items.indexOf(document.activeElement);
    const to = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: items.length - 1 }[e.key];
    if (to !== undefined) { e.preventDefault(); items.at(to % items.length).focus(); }
    else if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); close(); }
  });
  document.addEventListener('pointerdown', (e) => { if (menu && !e.target.closest('#move-menu, .move')) close(false); }, true);

  /** A pressed button of the page, if it is one of these. */
  function pressed(b) {
    if (b.id === 'act-move') {
      const a = agent();
      if (movedTo(a)) back(a.pane_id);
      else open(a.pane_id, $('agent-menu').querySelector('summary'));
    } else if (b.dataset.move) menu ? close() : open(b.dataset.pane, b, window.matchMedia('(hover: none)').matches); // as app.css shows it; not every browser names a click's pointer
    else if (b.dataset.back) back(b.dataset.back);
    else if ('list' in b.dataset) openList(b.dataset.list);
    else return false;
    return true;
  }

  /** The row of the list that has the keyboard, when el does. */
  const rowAt = (el) => el?.closest?.('#rest .row[data-agent], #rest .q.min[data-pane]');

  /** L, P and U or ⌘Z, pressed at el. */
  function key(how, el) {
    if (how === 'undo') { if (bar?.act === 'Undo') bar.run(); return; }
    const row = rowAt(el), pane = row && paneOf(row);
    if (pane && moveOf(state.appState, find(pane)) === how) open(pane, row);
  }

  return {
    on, apply, paint, pressed, key, list: () => (on() ? list : ''), setList: (what) => { list = what; },
    canUndo: () => bar?.act === 'Undo',
    moveOf: (pane) => (on() ? moveOf(state.appState, find(pane)) : ''),
    moveAt: (el) => { const row = rowAt(el); return on() && row ? moveOf(state.appState, find(paneOf(row))) : ''; },
  };
}
