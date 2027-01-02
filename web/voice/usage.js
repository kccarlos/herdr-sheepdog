// What is left of the user's own plans: the page Usage, and the line on New
// agent. The computer reads the numbers only when it is asked, each program once
// in 5 minutes at most; this page asks when it opens, and never by a timer.

import { esc } from '../static/markdown.js';
import { clock } from './model.js';
import { h2, icon, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const DAY = 86_400_000;
const LIST_MS = 10_000, READ_MS = 20_000; // a program has 15 s on the computer
const LIMITS = { 300: '5 hours', 10080: 'Week' }; // by their minutes; another length has no word

const weekday = (t) => new Date(t).toLocaleDateString([], { weekday: 'long' });
/** A time beside now: "16:10" within a day, "Monday, 9:00" within a week, else the day. */
export function moment(t, now) {
  const away = Math.abs(t - now);
  return away < DAY ? clock(t) : away < 7 * DAY ? weekday(t) + ', ' + clock(t) : new Date(t).toLocaleDateString([], { day: 'numeric', month: 'long' });
}

const nameOf = (w) => [LIMITS[w.minutes], w.model, w.group].filter(Boolean).join(', ');
const named = (plan) => (plan?.windows || []).filter((w) => LIMITS[w.minutes]);

/** What one limit says. After its time the number is about a limit that is over, so there is none. */
export function limit(w, now) {
  const at = w.resets_at ? Date.parse(w.resets_at) : NaN;
  const name = nameOf(w), again = at - now < DAY ? 'at ' + moment(at, now) : 'on ' + moment(at, now);
  if (at <= now) return { name, over: true, text: `Full again since ${moment(at, now)}, not read yet.` };
  if (w.left <= 0) return { name, left: 0, low: true, text: 'Nothing left' + (at ? ' until ' + moment(at, now) : '') };
  return { name, left: w.left, low: w.left < 10, text: w.left >= 100 ? 'Nothing used yet' : at ? 'Full again ' + again : '' };
}

/** "11:20" when the numbers are an hour old or more, else "". */
export function asOf(plan, now) {
  const at = Date.parse(named(plan).find((w) => w.as_of)?.as_of ?? '') || plan?.at;
  return at && now - at >= 3_600_000 ? moment(at, now) : '';
}

const small = (s) => s[0].toLowerCase() + s.slice(1);
/** "5 hours: 62% left, full again at 16:10 · as of 11:20", for New agent. A limit of one model shows only when that model is picked, and one that has begun again never. */
export function usageLine(got, model, now) {
  const line = named(got).filter((w) => !w.model || model.toLowerCase().includes(w.model.toLowerCase())).map((w) => limit(w, now)).filter((l) => !l.over)
    .map((l) => l.name + ': ' + (l.left > 0 && l.left < 100 ? [l.left + '% left', l.text && small(l.text)].filter(Boolean).join(', ') : small(l.text))).join(' · ');
  const old = line && asOf(got, now);
  return line + (old && ' · as of ' + old);
}

const row = (l) => `<li><p class="of"><span>${esc(l.name)}</span>${l.left > 0 ? `<b${l.low ? ' class="bad"' : ''}>${l.left}% left</b>` : ''}</p>`
  + (l.over ? '' : `<i class="bar${l.low ? ' low' : ''}" aria-hidden="true"><i style="width:${l.left}%"></i></i>`)
  + (l.text ? `<p class="sm ${l.left === 0 ? 'bad' : 'mu'}">${esc(l.text)}</p>` : '') + '</li>';
const say = (text, cls = 'mu') => `<li class="${cls}">${esc(text)}</li>`;
const READING = `<li class="reading mu">${icon('work', 'spin')}<span>Reading…</span></li>`;
const failed = (kind) => `<li class="failed"><span>Could not read this.</span><button data-usage="${esc(kind)}">Try again</button></li>`;
const block = (title, aside, rows) => `<div class="limits-top">${h2(title)}${aside ? `<span class="mu sm">As of ${esc(aside)}</span>` : ''}</div><ul class="limits">${rows}</ul>`;

/** The page. kinds: the programs, {failed}, or null while they are read. plans, by
 * kind: { windows, at, reading, failed }; the numbers from before stay while new ones are read. */
export function usagePage({ kinds, plans, host, offline, now }) {
  const line = offline ? '<div class="toast away" role="status"><b>Offline</b><button class="pill2 quiet" data-usage="now">Try now</button></div>' : '';
  const draw = (k) => {
    const plan = plans[k.kind] || {}, rows = named(plan).map((w) => row(limit(w, now))).join('');
    const none = () => (offline ? say(`Loads when ${host} is connected.`) : plan.reading || (!plan.windows && !plan.failed) ? READING : plan.failed ? failed(k.kind)
      : say(k.kind === 'agy' ? `Not known. To see it here, install CodexBar on ${host}.` : `${k.name} does not say what is left.`));
    return block(esc(k.name), rows && asOf(plan, now), rows || none());
  };
  const all = Array.isArray(kinds) ? kinds.map(draw).join('') || `<ul class="limits">${say(`Claude Code, Codex and Antigravity were not found on ${host}.`)}</ul>`
    : `<ul class="limits">${offline ? say(`Loads when ${host} is connected.`) : kinds?.failed ? failed('all') : READING}</ul>`;
  return line + all + '<p class="mu sm foot">Your own plans’ limits. Sheepdog only reads them.</p>';
}

export function createUsage({ state, authedFetch, refresh, held }) {
  let on = false, away = false, kinds = null, plans = {};
  const host = () => state.host || 'your computer';
  // Without an Idempotency-Key: the computer would keep the answer for it.
  const ask = (path, ms, init) => authedFetch('/api/usage/' + path, init || { cache: 'no-store' }, ms).then((r) => (r.ok ? r.json() : null)).catch(() => null);

  async function read(kind) {
    const was = plans[kind] || {};
    if (was.reading) return;
    plans[kind] = { ...was, reading: true };
    paint();
    const got = await ask(encodeURIComponent(kind), READ_MS, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
    const fine = got && !got.failed && Array.isArray(got.windows);
    plans[kind] = fine ? { windows: got.windows, at: Date.now() } : { ...was, reading: false, failed: true };
    paint();
  }
  async function readAll() {
    if (!Array.isArray(kinds)) { kinds = null; paint(); }
    const got = await ask('kinds', LIST_MS);
    if (got?.kinds) kinds = got.kinds;
    else if (!Array.isArray(kinds)) kinds = { failed: true };
    paint();
    if (got?.kinds) for (const k of kinds) read(k.kind);
  }

  function paint() {
    if (!on) return;
    if (away !== Boolean(state.offline)) {
      away = Boolean(state.offline);
      if (!away) readAll();
    }
    if (held()) return; // ui.js paints when the finger is up
    $('usage-state').textContent = host();
    put($('usage-body'), () => usagePage({ kinds, plans, host: host(), offline: away, now: Date.now() }));
  }

  $('usage-body').addEventListener('click', (e) => {
    const what = e.target.closest('button')?.dataset.usage;
    if (!what) return;
    if (what === 'now') refresh();
    else if (what === 'all') readAll();
    else read(what);
    if (!$('usage-body').contains(document.activeElement)) $('usage-title').focus({ preventScroll: true }); // the button went away
  });
  return {
    open(to) {
      if (to === on) return;
      on = to;
      if (!on) return;
      away = Boolean(state.offline);
      if (!away) readAll();
    },
    paint,
  };
}
