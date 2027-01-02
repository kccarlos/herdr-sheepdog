// The threads a lead suggests (dev/reference/ws-contract.md "Projects"): which
// are ticked, the card in the conversation, the brief of one, and the live rows
// of threads. Pure, so node --test covers it (suggest.test.mjs).

import { esc } from '../static/markdown.js';
import { clock, dayOf } from '../voice/model.js';
import { AGENT, glyph, isNew, isOpen, runSays, runSign, sentence, short, sign, threadHref } from './parts.js';

const count = (n, one, many) => `${n} ${n === 1 ? one : many}`;
export const NO_ANSWER = 'No answer. Looking again…';
export const STILL_NONE = 'Still no answer. You can press Start again: nothing starts twice.';

// ---------------------------------------------------------------- ticks

const free = (item) => !item.run && !item.blocked;
/** The ticked rows of a card, in the order they were ticked. kept: what was ticked
 * here; without it the lead's own choice. Never more than can start now. */
export function ticksOf(card, kept) {
  if (card.old || card.blocked) return [];
  const can = card.items.filter(free), ids = kept ? kept.filter((id) => can.some((i) => i.id === id)) : can.filter((i) => i.begin).map((i) => i.id);
  return ids.slice(0, card.room);
}
/** A tap on a box. Where no more fit, the tick that was first moves here. */
export function tick(card, kept, id) {
  const was = ticksOf(card, kept);
  if (was.includes(id)) return was.filter((x) => x !== id);
  if (!card.room || !card.items.some((i) => i.id === id && free(i))) return was;
  return [...was.slice(was.length < card.room ? 0 : 1), id];
}
/** The ticked rows as the card has them, which is the order they start in. */
export const inOrder = (card, ids) => card.items.filter((i) => ids.includes(i.id)).map((i) => i.id);

// ---------------------------------------------------------------- the card

const suggestionHref = threadHref; // the page shows the thread in its place once there is one

function cardRow(view, card, item, { ticks, busy, shut }) {
  const run = view.runs.find((r) => r.id === item.run), to = suggestionHref(view.id, item.id);
  const words = (lines, cls = '') => `<a class="sb${cls}" href="${to}" data-k="${to}"><span class="grow"><b>${esc(item.title)}</b>${lines}</span>${glyph('right')}</a>`;
  const line = item.line ? `<span class="sl">${esc(item.line)}</span>` : '';
  if (run) return `<div class="sgr going">${runSign(run)}${words(`<small${run.status === 'waiting' ? ' class="warn"' : ''}>${esc(runSays(run))}</small>`)}</div>`;
  if (item.run) return `<div class="sgr going">${sign('stopped')}<span class="sb"><span class="grow"><b>${esc(item.title)}</b><small>Closed</small></span></span></div>`; // too long ago to be in the record
  if (card.old) return `<div class="sgr">${words(line, ' bare')}</div>`;
  if (busy && ticks.includes(item.id)) return `<div class="sgr going">${sign('starting')}${words('<small>Starting</small>')}</div>`;
  const on = ticks.includes(item.id), none = Boolean(item.blocked || !card.room);
  const box = `<button class="tk${on ? ' on' : none || ticks.length >= card.room ? ' no' : ''}" role="checkbox" aria-checked="${on}" aria-label="${esc(item.title)}" data-act="tick" data-card="${Number(card.n)}" data-item="${esc(item.id)}" data-f="tick-${esc(item.id)}"${none || busy || shut ? ' disabled' : ''}><span>${on ? glyph('tick') : ''}</span></button>`;
  const more = item.blocked ? `<small>${esc(item.blocked)}</small>` : item.failed ? `<small class="bad">Did not start. ${esc(sentence(item.failed.why))}</small>` : '';
  return `<div class="sgr">${box}${words(line + more)}</div>`;
}

/** The card. ticks: what was ticked here, or undefined; busy: a start is on its
 * way; says: what became of it; shut: nothing can be sent from here now. */
export function cardHTML(view, card, { kept, busy = false, says = '', shut = false } = {}) {
  const ticks = busy || ticksOf(card, kept), begun = card.items.some((i) => i.run), open = card.items.some((i) => !i.run);
  const n = ticks.length, why = says || card.blocked || card.room_say;
  const foot = open && !card.old && (n || !begun || says) ? `<div class="sf"><button class="pill ink" data-act="start-ticked" data-card="${Number(card.n)}" data-f="start-${Number(card.n)}"${!n || busy || shut || card.blocked ? ' disabled' : ''}>Start${n ? ' ' + n : ''}</button>${why ? `<p role="status">${esc(why)}</p>` : ''}</div>` : '';
  return `<section class="sg" aria-label="Suggested threads">${card.old ? '' : '<h2>Suggested threads</h2>'}${card.items.map((i) => cardRow(view, card, i, { ticks, busy: Boolean(busy), shut })).join('')}${foot}</section>`;
}

/** An earlier card: one line that opens, and below it its threads that still run. */
export function oldCardHTML(view, card) {
  const n = card.items.length, started = card.items.filter((i) => i.run).length, key = 'card' + Number(card.n);
  const open = card.items.map((i) => view.runs.find((r) => r.id === i.run)).filter((r) => r && isOpen(r));
  return `<details class="quiet" data-d="${key}"><summary data-f="${key}">${glyph('threads')}<span class="grow">${count(n, 'thread', 'threads')} suggested${started ? `, ${started} started` : ''}</span>${glyph('right')}</summary>${cardHTML(view, { ...card, old: true })}</details>`
    + open.map((r) => liveRow(view.id, r)).join('');
}

// ---------------------------------------------------------------- live rows

/** Where a thread is, in one or two words. */
export function runShort(run) {
  if (run.status === 'working') return run.of ? `${run.done} of ${run.of}` : 'Working';
  if (run.status === 'returned' && !run.checked) return 'Returned';
  return runSays(run);
}
const liveRow = (id, run) => { const to = threadHref(id, run.id); return `<a class="lr" href="${to}" data-k="${to}">${runSign(run)}<b class="grow cut">${esc(run.title)}</b><span${run.status === 'waiting' ? ' class="warn"' : ''}>${esc(runShort(run))}</span>${glyph('right')}</a>`; };

const MOST = 3; // rows before "2 more"
/** The threads the lead started under its words. wrote: you have written since. */
export function liveRows(view, key, runs, wrote) {
  const rows = (list) => list.map((r) => liveRow(view.id, r)).join('');
  if (wrote && runs.length > 1 && !runs.some(isOpen)) {
    const bad = runs.filter((r) => !isNew(r) && /^(silent|failed|stopped|closed)$/.test(r.status)).length, checked = runs.every((r) => r.checked);
    return `<details class="quiet" data-d="${esc(key)}"><summary data-f="${esc(key)}">${sign(bad ? 'failed' : checked ? 'checked' : 'returned')}<span class="grow">${runs.length} threads, ${bad ? bad + ' did not finish' : checked ? 'all done' : 'all returned'}</span>${glyph('right')}</summary>${rows(runs)}</details>`;
  }
  if (runs.length <= MOST + 1) return rows(runs);
  return rows(runs.slice(0, MOST)) + `<details class="lmore" data-d="${esc(key)}"><summary class="lr" data-f="${esc(key)}"><span class="grow">${runs.length - MOST} more</span>${glyph('down')}</summary>${rows(runs.slice(MOST))}</details>`;
}

// ---------------------------------------------------------------- the brief of one

/** The suggestion with this id, and its card; or nothing. */
export function suggestionOf(view, id) {
  for (const card of view?.suggestions || []) {
    const item = card.items.find((i) => i.id === id);
    if (item) return { card, item };
  }
  return null;
}

const part = (title, body) => (body ? `<section class="part"><h2>${title}</h2>${body}</section>` : '');
export function briefHTML({ card, item }, now = Date.now()) {
  const day = dayOf(Date.parse(card.at), now), when = (day === 'Today' ? '' : (day === 'Yesterday' ? 'yesterday' : new Date(card.at).toLocaleDateString([], { day: 'numeric', month: 'short' })) + ', ') + clock(Date.parse(card.at));
  return `<p class="state">${sign('idle')}<span>Suggested ${esc(when)}<span class="mu"> · ${esc(AGENT[item.kind] || item.kind)}${item.model ? ' · ' + esc(item.model) : ''}</span></span></p>`
    + part('What the lead asks for', item.brief.split(/\n+/).filter((p) => p.trim()).map((p) => `<p class="big">${esc(p)}</p>`).join(''))
    + part('Keep in mind', item.points.length && `<ul class="dots">${item.points.map((p) => `<li>${esc(p)}</li>`).join('')}</ul>`)
    + part(item.write ? 'Changes these files' : 'Files to look at', item.files.length && item.files.map((f) => `<p class="file mono">${glyph('doc')}<span class="grow">${esc(short(f))}</span></p>`).join(''))
    + (item.write && item.copy ? '<p class="mu sm copy">In its own copy of the folder. The lead brings it together after a check. Changes that are not committed are not in it.</p>' : '');
}

/** Its buttons. busy: a start is on its way; shut: nothing can be sent from here. */
export function briefFoot({ card, item }, { busy = false, says = '', shut = false } = {}) {
  const act = (name, words, cls, off) => `<button class="pill${cls}" data-act="${name}" data-card="${Number(card.n)}" data-item="${esc(item.id)}"${off ? ' disabled' : ''}>${words}</button>`;
  if (card.old) return act('again-suggest', 'Ask for it again', '');
  const why = says || card.blocked || item.blocked || (card.room ? '' : card.room_say) || (item.failed ? 'Did not start. ' + sentence(item.failed.why) : '');
  return (why ? `<p role="status">${esc(why)}</p>` : '') + act('about', 'Ask for a change', '') + act('start-one', busy ? 'Starting…' : 'Start this one', ' ink', busy || shut || card.blocked || item.blocked || !card.room);
}

/** What the field begins with. */
export const aboutWords = (item) => `About “${item.title}”: `;
export const againWords = (item) => `Suggest “${item.title}” again. `;
