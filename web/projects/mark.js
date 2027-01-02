// The sign at a link to the projects page: whether one needs you, waits for your
// tap, or has something new. Also what you have opened, which the projects page writes.

import { sign } from './parts.js';

export const KEY = 'sheepdog.projects.opened';
/** By project: when it was ready as you last saw it. */
export const seen = () => { try { return JSON.parse(localStorage.getItem(KEY)) || {}; } catch (_) { return {}; } };

const words = (n, one, many) => (n === 1 ? 'one ' + one : `${n} ${many}`);
/** The sign and its words for a list of projects, or null when nothing is for you. */
export function markOf(heads, was = {}) {
  const asks = heads.filter((h) => h.line_kind === 'needs_you').length, waits = heads.filter((h) => h.group === 'you').length - asks;
  const fresh = heads.filter((h) => h.line_kind === 'ready' && h.ready_at && !h.opened && was[h.id] !== h.ready_at).length;
  return asks ? ['needs_you', words(asks, 'needs you', 'need you')] : waits > 0 ? ['pause', words(waits, 'waits for you', 'wait for you')] : fresh ? ['checked', words(fresh, 'is new', 'are new')] : null;
}

/** Puts the sign before the words of a link. heads: nothing when this computer has no projects.
 * corner: a place on the button of the menu that hides the link; what waits for you shows there too. */
export function showMark(link, heads, corner) {
  link.hidden = !heads;
  const mark = markOf(heads || [], seen()), key = String(mark);
  if (link.dataset.mark === key) return;
  link.dataset.words ||= link.textContent;
  link.dataset.mark = key;
  link.innerHTML = (mark ? sign(mark[0]) : '') + link.dataset.words;
  if (mark) link.setAttribute('aria-label', 'Projects, ' + mark[1]); else link.removeAttribute('aria-label');
  if (!corner) return;
  const waits = mark && mark[0] !== 'checked'; // news can wait until the menu is open
  corner.innerHTML = waits ? sign(mark[0]) + `<span class="sr">, projects: ${mark[1]}</span>` : ''; // after the button's own "More"
}
