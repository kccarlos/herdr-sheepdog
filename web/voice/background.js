// Background work: what an agent started that still runs after its turn, a command or a
// sub-agent (dev/reference/ws-contract.md "What still runs"). The words of the list, the
// right part of the bar under the agent's title, the list it opens, and one entry of it.
// It is only looked at here: nothing stops, starts or answers anything.

import { sign } from '../projects/parts.js';
import { esc, renderMarkdown } from '../static/markdown.js';
import { asOf, clock, stateFor } from './model.js';
import { fade } from './motion.js';
import { icon, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const SLOW_MS = 300; // only a read that takes longer says so
const AGAIN_MS = 5000; // how often an entry that runs is read while it is looked at
const MOST = 0.6; // of the page's height, for the list
const KINDS = { command: 'Command', agent: 'Sub-agent' };
const TICK = '<svg class="sign s-checked" viewBox="0 0 20 20" aria-hidden="true"><path class="o" d="M4 10.500l4 4 8-9"/></svg>';
const SIGNS = { running: sign('working'), done: TICK, failed: sign('failed'), stopped: sign('stopped'), unknown: sign('quiet') };
const ENDS = { done: 'done', failed: 'failed', stopped: 'stopped' };

const kindOf = (job) => KINDS[job.kind] || KINDS.command;
const titleOf = (job) => String(job.title || '').trim() || kindOf(job);
const upper = (s) => s[0].toUpperCase() + s.slice(1);
const rests = (a) => a?.state === 'done' || a?.state === 'idle';
const sum = (n) => (n?.commands || 0) + (n?.agents || 0);

/** "1 command", "2 sub-agents", "3 things". */
function things({ commands = 0, agents = 0 }) {
  const n = commands + agents, what = commands && agents ? 'thing' : agents ? 'sub-agent' : 'command';
  return `${n} ${what}${n === 1 ? '' : 's'}`;
}
const verb = (n, still) => (still ? 'still ' : '') + (sum(n) === 1 ? 'runs' : 'run');
/** "2 sub-agents run", and "1 command still runs" when the agent's own turn is over; "" for nothing. */
export const runWords = (n, still) => (sum(n) ? `${things(n)} ${verb(n, still)}` : '');
/** The same in little room: "2 run", "1 still runs". */
export const runShort = (n, still) => (sum(n) ? `${sum(n)} ${verb(n, still)}` : '');
/** What failed after the agent's turn, once nothing of it runs any more: "1 command failed", "" for none. */
export const failedWords = (a) => (rests(a) && !sum(a.running) && sum(a.failed) ? things(a.failed) + ' failed' : '');

/** Whether this agent's background work can be known: only Claude Code's is read, on the computer itself. */
export const offered = (state, a) => Boolean(a) && !a.view_only && Boolean(state.features?.includes?.('agent-running')) && (sum(a.running) > 0 || (a.kind === 'claude' && !a.computer));

/** What the bar says of it, null for nothing. open: its list is; items: what was read. */
export function runLook(a, { open = false, items = null, offline = false } = {}) {
  const none = { sign: 'idle', words: 'Background work', short: 'Background work', says: 'Show background work' };
  if (offline) {
    const left = { commands: 0, agents: 0 };
    for (const job of items || []) if (job.state === 'running') left[job.kind === 'agent' ? 'agents' : 'commands']++;
    return !open ? null : sum(left) ? { sign: 'idle', words: things(left), short: things(left), says: things(left) + '. Show background work' } : none;
  }
  const words = runWords(a.running, rests(a)), failed = failedWords(a);
  if (failed) return { sign: 'failed', words: failed, short: sum(a.failed) + ' failed', says: failed + '. Show background work' };
  return words ? { sign: 'working', words, short: runShort(a.running, rests(a)), says: words + '. Show background work' } : open ? none : null;
}

const time = (s) => Date.parse(s ?? '');
const byTime = (a, b) => (a || 0) - (b || 0);
/** The order at an opening: what runs, the longest first; then what ended, the newest first, and last what nobody knows. */
export function orderOf(items) {
  const ids = (list) => list.map((job) => job.id);
  const ended = items.filter((job) => job.state !== 'running');
  return {
    run: ids(items.filter((job) => job.state === 'running').sort((a, b) => byTime(time(a.began), time(b.began)))),
    ended: ids([...ended.filter((job) => job.state !== 'unknown').sort((a, b) => byTime(time(b.ended), time(a.ended))), ...ended.filter((job) => job.state === 'unknown')]),
  };
}

const gone = (job) => (job.state === 'running' ? { ...job, state: 'unknown' } : job);
/** A newer read, while the list is open: no row changes its place, and a new one comes at
 * the end of what runs. One that is not named any more keeps what it said, but runs no longer.
 * only: the one entry that was asked for alone. */
export function follow({ items, order }, fresh, only = '') {
  if (only) return { items: items.map((job) => (job.id === only ? fresh.find((j) => j.id === only) || gone(job) : job)), order };

  const now = new Map(fresh.map((job) => [job.id, job])), had = new Set([...order.run, ...order.ended]);
  return {
    items: [...items.map((job) => now.get(job.id) || gone(job)), ...fresh.filter((job) => !had.has(job.id))],
    order: { run: [...order.run, ...fresh.filter((job) => !had.has(job.id)).map((job) => job.id)], ended: order.ended },
  };
}

const at = (t, now) => (new Date(t).toDateString() === new Date(now).toDateString() ? clock(t) : asOf(t, now));
/** The state in a row: "12 min", "failed 14:12", "state not known"; "" when nobody can say now. */
function rowState(job, now, offline) {
  if (job.state === 'running') return offline ? '' : stateFor(job.began, now);
  const end = ENDS[job.state];
  return !end ? 'state not known' : time(job.ended) ? `${end} ${at(time(job.ended), now)}` : end;
}
/** The same as a sentence: "Running for 12 min", "Failed at 14:12, after 2 min". */
export function jobState(job, now = Date.now(), offline = false) {
  const lasted = (to) => { const s = stateFor(job.began, to); return s === 'now' ? '' : s; };
  if (job.state === 'running') return offline ? kindOf(job) : lasted(now) ? 'Running for ' + lasted(now) : 'Running…';
  const end = ENDS[job.state], t = time(job.ended);
  if (!end) return 'State not known';
  if (!t) return upper(end);
  return `${upper(end)} ${new Date(t).toDateString() === new Date(now).toDateString() ? 'at' : 'on'} ${at(t, now)}` + (lasted(t) ? ', after ' + lasted(t) : '');
}
const signOf = (job, offline) => (offline && job.state === 'running' ? sign('idle') : SIGNS[job.state] || SIGNS.unknown);

function rowHTML(job, now, offline) {
  const state = rowState(job, now, offline), said = jobState(job, now, offline);
  const label = [titleOf(job), kindOf(job).toLowerCase(), said !== kindOf(job) && said[0].toLowerCase() + said.slice(1)].filter(Boolean).join(', ');
  return `<button data-run="${esc(job.id)}" class="${esc(job.state)}" aria-label="${esc(label)}">${signOf(job, offline)}<span class="grow"><b class="cut">${esc(titleOf(job))}</b><span class="says cut">${esc([kindOf(job), state].filter(Boolean).join(' · '))}</span></span>${icon('right')}</button>`;
}

/** The list. items: null while nothing was read; slow: that takes its time; trouble: it failed. */
export function runList({ items, order, slow = false, trouble = false, offline = false, host = 'your computer', now = Date.now() }) {
  const note = (text) => `<p class="mu">${esc(text)}</p>`;
  if (!items) return offline ? note(`Loads when ${host} is connected.`) : trouble ? '<p class="failed"><span>Could not read this.</span><button data-run-again>Try again</button></p>' : note(slow ? 'Reading…' : '');
  if (!items.length) return note('Nothing runs.');
  const of = new Map(items.map((job) => [job.id, job])), rows = (ids) => ids.map((id) => rowHTML(of.get(id), now, offline)).join('');
  return rows(order.run) + (order.run.length && order.ended.length ? '<h3>Ended</h3>' : '') + rows(order.ended);
}

/** What one entry has to show: { title, html } for lines, { title, answer } for a sub-agent's words as HTML,
 * { title, note } for a sentence. whole: it was read alone; the list leaves out some outputs. */
export function jobBody(job, now = Date.now(), whole = true) {
  const agent = job.kind === 'agent', out = !agent && String(job.output || '').trimEnd(), answer = agent && String(job.answer || '').trim();
  if (out) return { title: 'Last output', html: outputHTML(out) };
  if (answer) return { title: 'Answer', answer: renderMarkdown(answer) };
  if (!agent && !whole && job.state !== 'unknown') return { title: 'Last output', waits: true };
  if (job.state === 'unknown') return { title: '', note: (time(job.began) ? `Started ${at(time(job.began), now) === clock(time(job.began)) ? 'at' : 'on'} ${at(time(job.began), now)}. ` : '') + 'Its end was not recorded.' };
  if (job.kind !== 'agent') return { title: 'Last output', note: 'No output to show.' };
  return job.state === 'running' ? { title: 'Answer', note: 'No answer yet.' } : job.state === 'done' ? { title: 'Answer', note: 'Its answer is in the chat.' } : { title: '', note: '' };
}
/** Lines end only at spaces, never after a "-" or "/": each such word is a box of its own. */
export const outputHTML = (text) => text.split(/(\s+)/).map((word) => (/[^\w\s.,:;]/.test(word) ? `<span class="w">${esc(word)}</span>` : esc(word))).join('');

/** state: the page's; read: gets an address as JSON; repaint: paints the page again;
 * opened: its list has opened, so the other one closes. */
export function createBackground({ state, read, repaint, opened }) {
  let pane = '', open = false, one = ''; // whose it is, whether the list is open, and which entry is
  let got = null; // { items, order } as the list shows them
  let asked = '', call = null, slow = false, trouble = false, readAt = 0;
  let from = null; // what opened the list gets the keyboard back
  let shown = false; // it is in sight
  let drawn = new Map(); // the states as they were drawn last
  let outEnd = true; // the output shows its end, and stays there
  let whole = ''; // the entry that was read alone

  async function ask(a, moment) {
    const only = one;
    const mine = call = {};
    [asked, slow, readAt] = [moment, false, Date.now()];
    setTimeout(() => { if (call === mine && (!got || only !== whole)) { slow = true; repaint(); } }, SLOW_MS);
    const body = await read('/api/agents/' + encodeURIComponent(a.pane_id) + '/running' + (only ? '?id=' + encodeURIComponent(only) : '')).catch(() => null);
    if (call !== mine) return; // closed, or asked again
    call = null;
    trouble = !Array.isArray(body?.items);
    if (!trouble && only) whole = only;
    if (!trouble) got = got ? follow(got, body.items, only) : { items: body.items, order: orderOf(body.items) };
    repaint();
  }

  /** Reads what is looked at: when the agent's numbers or its state changed, and an entry that runs every 5 s. */
  function look(a, seen) {
    if (state.offline) { asked = ''; call = null; return; }
    if (!open || !seen) return;
    const moment = JSON.stringify([a.pane_id, a.state, a.state_since, a.running, a.failed, one]);
    const again = !call && Date.now() - readAt >= AGAIN_MS && got && (trouble || (one && jobOf(one)?.state === 'running'));
    if (moment !== asked || again) ask(a, moment);
  }
  const jobOf = (id) => got?.items.find((job) => job.id === id);

  function shut() {
    [open, one, whole, got, asked, call, slow, trouble] = [false, '', '', null, '', null, false, false];
    drawn = new Map();
  }
  /** Opens the list anew: its order is made again. */
  function start(el) {
    shut();
    open = true;
    from = el;
    opened();
  }

  /** In its height whole rows look like all of them: the cut goes through the middle of one. */
  function fitList() {
    const box = $('run-list'), most = (document.body?.clientHeight || 0) * MOST;
    if (!most || box.hidden || !box.style) return;
    const at = box.scrollTop; // without its height it scrolls nowhere
    box.style.maxHeight = '';
    if (!(box.scrollHeight > most)) return;
    const top = box.getBoundingClientRect().top - box.scrollTop;
    const middles = [...box.querySelectorAll('[data-run]')].map((r) => { const b = r.getBoundingClientRect(); return b.top + b.height / 2 - top; }).filter((m) => m <= most);
    box.style.maxHeight = (middles.at(-1) || most) + 'px';
    if (box.scrollTop !== at) box.scrollTop = at;
  }

  /** Beside a plan it has the few words, and a line of its own when the plan's do not fit. */
  function fitBar(bar) {
    const parts = $('bar-parts'), both = !$('plan-line').hidden && !$('run-line').hidden;
    parts.classList.toggle('both', both);
    parts.classList.toggle('stack', false);
    $('run-words').textContent = both ? bar.short : bar.words;
    const letters = parseFloat(globalThis.getComputedStyle?.(document.body).fontSize) || 16;
    if (!both || !($('plan-words').scrollWidth > $('plan-words').clientWidth || parts.clientWidth <= 15 * letters)) return;
    parts.classList.toggle('stack', true);
    $('run-words').textContent = bar.words;
  }

  function paintOne(job, now) {
    const off = Boolean(state.offline), body = jobBody(job, now, whole === job.id || off), out = $('run-out'), words = String(job.command || '').trim();
    $('run-title').textContent = titleOf(job);
    const changed = put($('run-state'), () => signOf(job, off) + `<span>${esc(jobState(job, now, off))}</span>`);
    if (changed && drawn.get(job.id) && drawn.get(job.id) !== job.state) fade($('run-state'));
    if (words || whole === job.id) $('run-command').hidden = !words || words === titleOf(job);
    if (words) put($('run-command'), () => outputHTML(words));
    $('run-out-title').hidden = !body.title;
    $('run-out-title').textContent = body.title;
    $('run-answer').hidden = !body.answer;
    if (body.answer) put($('run-answer'), () => body.answer);
    const failed = body.waits && trouble;
    $('run-note').hidden = !body.note && !body.waits;
    put($('run-note'), () => (failed ? '<span>Could not read this.</span> <button data-run-again>Try again</button>' : esc(body.note || (slow ? 'Reading…' : ''))));
    $('run-note').className = failed ? 'failed' : body.title ? 'mu' : '';
    out.hidden = !body.html;
    const marked = globalThis.getSelection?.();
    if (body.html && !(marked && !marked.isCollapsed && out.contains(marked.anchorNode))) put(out, () => body.html); // selected words stay until they are copied
    if (outEnd) out.scrollTop = out.scrollHeight;
  }

  let bar = null;
  /** a: the agent whose chat or last words are on the page, else null. seen: somebody looks at it. */
  function paint(a, seen) {
    if (a && a.pane_id !== pane) { pane = a.pane_id; shut(); }
    const can = a && (offered(state, a) || (open && state.offline)), now = Date.now();
    if (a && !can) shut();
    shown = Boolean(can);
    if (can) look(a, seen);
    const was = !$('run-line').hidden;
    bar = can ? runLook(a, { open, items: got?.items, offline: Boolean(state.offline) }) : null;
    const job = can && one && jobOf(one);
    $('run-one').hidden = !job;
    $('run-line').hidden = !bar;
    $('run-list').hidden = !bar || !open;
    if (!bar) return;
    put($('run-sign'), () => sign(bar.sign));
    $('run-line').setAttribute('aria-label', bar.says);
    $('run-line').setAttribute('aria-expanded', String(open));
    fitBar(bar);
    if (!was && !$('plan-line').hidden) fade($('run-line'));
    if (!open) return;
    $('run-list').classList.toggle('away', Boolean(state.offline));
    const changed = put($('run-list'), () => runList({ ...got, items: got?.items || null, slow, trouble, offline: Boolean(state.offline), host: state.host || undefined, now }));
    if (job) paintOne(job, now);
    for (const { id, state: to } of got?.items || []) {
      if (changed && drawn.has(id) && drawn.get(id) !== to) for (const el of $('run-list').querySelectorAll(`[data-run="${globalThis.CSS?.escape?.(id) ?? id}"] :is(.sign, .says)`)) fade(el);
      drawn.set(id, to);
    }
    if (!job) fitList();
  }

  /** What is open closes: the entry first, which leads back to its row in the list. */
  function back() {
    const id = one;
    one = whole = '';
    repaint();
    ([...$('run-list').querySelectorAll('[data-run]')].find((r) => r.dataset.run === id) || $('run-line')).focus();
  }
  function escape() {
    if (!shown || !open) return false;
    if (one) { back(); return true; }
    shut();
    repaint();
    const to = [from, $('run-line')].find((el) => el && !el.closest?.('[hidden]'));
    (to || $('agent-title')).focus({ preventScroll: true });
    return true;
  }

  $('run-line').addEventListener('click', () => { if (open) shut(); else start($('run-line')); repaint(); });
  $('run-out').addEventListener('scroll', () => { const o = $('run-out'); if (o.clientHeight) outEnd = o.scrollHeight - o.scrollTop - o.clientHeight < 24; });
  if (globalThis.window?.ResizeObserver) new window.ResizeObserver(() => { if (bar) { fitBar(bar); fitList(); } }).observe($('agent-plan'));

  return {
    paint, escape,
    /** The list, or an entry, is open. */
    on: () => open,
    entry: () => Boolean(one && jobOf(one)),
    close: () => { shut(); },
    /** Another tab was pressed: the list stays open behind it. */
    leaveOne: () => { one = whole = ''; },
    tick: (a, seen) => { if (shown && a) look(a, seen); },
    /** From the menu of the page. */
    show(el) { if (!open) start(el); one = whole = ''; repaint(); $('run-line').focus({ preventScroll: true }); },
    /** One of its buttons was pressed. */
    press(b) {
      if ('runAgain' in b.dataset) { asked = ''; trouble = false; repaint(); $(one ? 'run-title' : 'run-line').focus({ preventScroll: true }); return true; }
      if (!('run' in b.dataset)) return false;
      if (!b.dataset.run) { back(); return true; }
      one = b.dataset.run;
      whole = '';
      outEnd = true;
      $('run-command').hidden = true;
      repaint();
      $('run-title').focus({ preventScroll: true });
      return true;
    },
  };
}
