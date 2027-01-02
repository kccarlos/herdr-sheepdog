// An agent that stopped at the usage limit of its plan (dev/reference/ws-contract.md
// "Stopped at a usage limit"): the words where its state stands, and the card above
// the field. Nothing goes on by itself after the reset, and no word here says so.

import { clock, nameOf } from './model.js';
import { fade, reveal } from './motion.js';

const DAY = 86_400_000;
const $ = (id) => document.getElementById(id);
const WHICH = { session: 'The 5-hour limit', week: 'The weekly limit' };
const ACCOUNT = { claude: 'your Claude account' };
const PROGRAMS = new Set(['claude', 'codex', 'agy']); // which the page Usage knows

const whole = (s) => s.replace(/\s/g, '\u00a0'); // no line ends inside "4:10 PM"
/** "16:10"; on another day "Mon 9:00", or "Monday, 9:00" where there is room. */
function until(t, now, long) {
  const day = (x) => new Date(x).toDateString();
  if (day(t) === day(now)) return whole(clock(t));
  const week = t - now < 7 * DAY && new Date(t).getDay() !== new Date(now).getDay();
  const name = new Date(t).toLocaleDateString([], week ? { weekday: long ? 'long' : 'short' } : { day: 'numeric', month: long ? 'long' : 'short' });
  // The long form wraps before the day, never between the day and its time.
  return name + (long ? ',\u00a0' : week ? ' ' : ', ') + whole(clock(t));
}

/** What an agent at its limit says, null for any other. now: without a connection
 * the time of the last answer, so that nothing changes by the clock. */
export function limitLook(a, now = Date.now()) {
  const limit = a?.usage_limit;
  if (!limit || a.view_only || !/^(done|idle)$/.test(a.state)) return null;
  const at = Date.parse(limit.resets_at ?? ''), name = nameOf(a);
  const usage = PROGRAMS.has(a.kind) && !a.computer, text = `${WHICH[limit.which] || 'A limit'} is used up. ${name} will not go on by itself.`, credit = 'Out of credit';
  if (limit.which === 'credit') return { over: false, short: credit, full: credit, title: credit, text: `Add credit to ${ACCOUNT[a.kind] || 'its account'}, then write to ${name}.`, usage };
  if (at <= now) return { over: true, short: 'Limit is over', full: 'Its usage limit is over', title: 'The limit is over', text: `Write to ${name} to go on.`, usage: false };
  if (!at) return { over: false, short: 'Usage limit', full: 'Usage limit', title: 'Usage limit', text, usage };
  return { over: false, at, short: 'Limit until ' + until(at, now), full: 'Usage limit until ' + until(at, now), title: 'Usage limit until ' + until(at, now, true), text, usage };
}

/** The next moment at which a limit of the list is over, else Infinity. */
export const nextReset = (app, now = Date.now()) => Math.min(Infinity, ...(app?.agents || []).map((a) => limitLook(a, now)?.at || Infinity));

/** The card. agent: the one whose page is open; now: as limitLook has it; tell: to a screen reader. */
export function createLimit({ state, agent, now, tell }) {
  let pane = '', said = '';
  return { paint() {
    const a = agent(), look = limitLook(a, now()), same = Boolean(a) && a.pane_id === pane;
    pane = a?.pane_id || '';
    if (look) {
      const words = look.title + '. ' + look.text, changed = same && said !== words;
      for (const [id, text] of [['limit-title', look.title], ['limit-text', look.text]]) {
        if ($(id).textContent === text) continue;
        $(id).textContent = text;
        if (said && same) fade($(id));
      }
      $('limit-usage').hidden = !look.usage || !state.features?.includes?.('usage-page');
      if (changed) tell(words); // not when its page is opened: it is read there like the rest
      said = words;
    } else said = '';
    reveal($('limit'), Boolean(look), same);
  } };
}
