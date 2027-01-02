// The conversation of a project: the lead's chat with what happened between, by
// time (dev/reference/ws-contract.md "Projects", internal/projects/testdata/rows.json).
// Pure, so node --test covers it; the chat itself is web/voice/chat.js.

import { esc } from '../static/markdown.js';
import { chatRows } from '../voice/chat.js';
import { clock } from '../voice/model.js';
import { linkNames } from './links.js';
import { glyph, sign, threadHref, voiceHref } from './parts.js';
import { cardHTML, liveRows, oldCardHTML } from './suggest.js';

const second = (t) => Math.floor(Date.parse(t) / 1000);

/** The chat's items and the events in one order, each as { item } or { event }.
 * The chat keeps its order: an item without a time, or with an earlier one than
 * the one before, counts as having that one's. */
export function weave(items, events, more = false) {
  const first = second(items.find((it) => it.at)?.at);
  const wait = events.filter((e) => !(more && second(e.at) < first)).sort((a, b) => second(a.at) - second(b.at) || a.n - b.n);
  const out = [];
  let time = -Infinity;
  for (const item of items) {
    time = Math.max(time, second(item.at) || -Infinity);
    while (wait.length && second(wait[0].at) < time) out.push({ event: wait.shift() });
    out.push({ item });
  }
  return [...out, ...wait.map((event) => ({ event }))];
}

/** The conversation with the cards of suggestions in it, as weave has it and each
 * card as { card }. A card stands where it was closed, but before the first words
 * of yours that are newer than it: they can be on their way before the card is
 * there. What a card shows is no row of its own. */
export function weaveCards(items, view, more = false) {
  const cards = view.suggestions || [], known = new Set(cards.map((c) => c.n)), ids = new Set(cards.flatMap((c) => c.items.map((i) => i.id)));
  const shown = (e) => (e.kind === 'suggested' ? known.has(e.card) : e.suggestion && /^(started|unstarted)$/.test(e.kind) && ids.has(e.suggestion));
  const rows = weave(items, [...view.events.filter((e) => !shown(e)), ...cards.map((card) => ({ kind: 'card', card, at: card.closed, n: view.events.find((e) => e.card === card.n)?.n ?? Infinity }))], more)
    .map((r) => (r.event?.kind === 'card' ? { card: r.event.card } : r));
  for (const card of cards) {
    const now = rows.findIndex((r) => r.card === card), to = rows.findIndex((r) => r.item?.kind === 'user' && Date.parse(r.item.at) > Date.parse(card.at));
    if (to >= 0 && to < now) rows.splice(to, 0, ...rows.splice(now, 1));
  }
  return rows;
}

// What Sheepdog typed to the lead, and the lead's own `sheepdog project`: the
// rows say what came of both.
const TOLD = /^Sheepdog (told|gave|sent) the lead\b/;
const COMMAND = /(^|\/)sheepdog["']? project\b/;
const ours = (it) => (it.kind === 'notice' && TOLD.test(it.text || '')) || (it.kind === 'tool' && it.tool?.state !== 'failed' && COMMAND.test(it.tool?.title || ''));

const plain = (say) => String(say || '').replace(/\.$/, '');
/** A sentence after other words; a name in capitals stays. */
const inside = (s) => (/^\p{Lu}\p{Ll}/u.test(s) ? s[0].toLowerCase() + s.slice(1) : s);
const count = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const row = (id, at, cls, html) => ({ id, at, cls, html });
const quiet = (to, lead, words) => `<a class="quiet" href="${to}" data-k="${to}">${lead}<span class="grow">${words}</span>${glyph('right')}</a>`;
const opens = (key, lead, words, inside) => `<details class="quiet" data-d="${key}"><summary data-f="${key}">${lead}<span class="grow">${words}</span>${glyph('right')}</summary><div>${inside}</div></details>`;
const small = (words) => `<p class="small-row">${esc(words)}</p>`;

/** At most two lines; the rest comes when the row opens. */
const two = (words) => `<span class="two">${esc(words)}</span>`;
/** Who ended a thread, where the daemon knows it. */
const endedBy = (ev, name, did) => (ev.by === 'owner' ? `You ${did} ${name}` : !ev.by ? `${name} was ${did}` : ev.by === ev.run ? `${name} ended` : `The lead ${did} ${name}`);

/** The result of a thread, the one card in the text. */
export function resultCard(id, run) {
  const { result, checked } = run, to = threadHref(id, run.id);
  const left = result.not_done?.length ? (result.not_done.length === 1 ? 'left out: ' + inside(plain(result.not_done[0])) : result.not_done.length + ' things were left out') : '';
  const foot = checked ? 'Checked by the lead' + (checked.text ? ': ' + inside(plain(checked.text)) : '') : ['Not checked yet', left].filter(Boolean).join(' · ');
  return `<a class="result" href="${to}" data-k="${to}"><span class="rh">${sign(checked ? 'checked' : 'returned')}<b class="grow">${esc(run.title)}</b><time>${esc(clock(Date.parse(result.at)))}</time></span>`
    + `<span class="rt">${esc(result.text)}</span><span class="rf">${esc(foot)}</span></a>`;
}

/** The items of the conversation with the rows between, as chatRows takes them.
 * cards: by card, what cardHTML needs to know of this page. */
export function story(view, items, more, cards = () => ({})) {
  const runs = new Map(view.runs.map((r) => [r.id, r])), id = view.id;
  const title = (ev) => runs.get(ev.run)?.title || '';
  const newest = (kind) => new Map(view.events.filter((e) => e.kind === kind).map((e) => [e.run, e.n])), last = newest('returned'), wrote = newest('reopened');
  const out = [];
  let started = null, under = ''; // the threads that were started there, still growing; what waits for your words
  const asks = new Map(); // by thread: its question without an answer; also every question by its number
  const questions = new Map(view.events.filter((e) => e.kind === 'decision' && e.decision).map((e) => [e.decision, e.say]));
  const add = (it) => { started = null; out.push(it); };
  const included = (words) => `<p class="under">${esc(words)}</p>`;
  for (const { item, card, event: ev } of weaveCards(items, view, more)) {
    if (card) {
      add(card.old || view.archived ? row('card' + card.n, card.closed, 'ev-row', oldCardHTML(view, card)) : row('card' + card.n, card.closed, 'ev-card', cardHTML(view, card, cards(card))));
      continue;
    }
    if (item) {
      if (ours(item)) continue;
      add(item);
      if (under && item.kind === 'user') { add(row('under' + item.id, item.at, 'under-row', included(under))); under = ''; }
      continue;
    }
    const key = 'e' + ev.n, run = runs.get(ev.run), name = esc(title(ev)), to = run && threadHref(id, run.id);
    const say = (cls, html) => add(row(key, ev.at, cls, html));
    switch (ev.kind) {
      case 'started': {
        if (!run) { say('ev-small', small(plain(ev.say))); break; }
        if (!started) {
          started = row(key, ev.at, 'ev-row', '');
          started.of = [];
          out.push(started);
        }
        started.of.push(run);
        break;
      }
      case 'returned':
        if (run?.result && last.get(ev.run) === ev.n) say('ev-card', resultCard(id, run));
        else say('ev-row', run ? quiet(to, glyph('speech'), name + ' returned') : small(plain(ev.say)));
        break;
      case 'checked': break; // it changes the card in its place
      case 'asked': {
        const words = ev.say.slice(ev.say.indexOf(' asked the lead: ') + 17);
        const it = row(key, ev.at, 'ev-row', '');
        it.draw = (answered, answer = '') => { it.html = opens(key, glyph('speech'), `${name} asked${answered ? ', the lead answered' : ' the lead'}${answer && two(answer)}`, `<p${answer && ' class="mu"'}>${esc(words)}</p>${answer && `<p>${esc(answer)}</p>`}<a href="${to}" data-k="in-${key}">Open ${name}</a>`); };
        it.draw(false);
        if (run) { asks.set(ev.run, it).set(ev.n, it); add(it); } else say('ev-small', small(plain(ev.say)));
        break;
      }
      case 'told': {
        const it = asks.get(ev.text ? ev.answers : ev.run); // an older daemon does not say what is answered
        if (it) { it.draw(true, ev.text); if (asks.get(ev.run) === it) asks.delete(ev.run); } else if (run && ev.text && ev.answers) say('ev-row', opens(key, glyph('speech'), `The lead answered ${name}${two(ev.text)}`, `<p>${esc(ev.text)}</p><a href="${to}" data-k="in-${key}">Open ${name}</a>`)); else say('ev-row', run ? quiet(to, glyph('speech'), 'The lead wrote to ' + name) : small(plain(ev.say)));
        break;
      }
      case 'blocked':
        say('ev-row', run ? opens(key, glyph('speech'), name + ' is stuck and told the lead', `<p>${esc(ev.say.slice(ev.say.indexOf(' is blocked: ') + 13))}</p><a href="${to}" data-k="in-${key}">Open ${name}</a>`) : small(plain(ev.say)));
        break;
      case 'failed': case 'silent': {
        if (!run) { say('ev-small', small(plain(ev.say))); break; }
        const at = ev.say.indexOf(' failed: '), why = ev.kind === 'failed' && at >= 0 ? ev.say.slice(at + 9) : '';
        say('ev-row', `<div class="trouble">${sign(ev.kind === 'failed' ? 'failed' : 'quiet')}<div><p>${name} ${ev.kind === 'failed' ? 'stopped with an error.' : 'went quiet without a result.'}</p>${why ? `<p class="mu">${esc(why)}</p>` : ''}<a class="act" href="${voiceHref(run.pane_id, 'term')}" data-k="t-${key}">Open its terminal</a></div></div>`);
        break;
      }
      case 'stopped':
        say('ev-row', run ? quiet(to, sign('stopped'), endedBy(ev, name, 'stopped')) : small(plain(ev.say)));
        break;
      case 'reopened': // your words to a thread that had ended
        say('ev-row', run ? quiet(to, glyph('speech'), 'You wrote to ' + name) : small(plain(ev.say)));
        break;
      case 'closed':
        if (!run?.result || (run.earlier && ev.n > wrote.get(ev.run))) say('ev-small', small(run && ev.by ? endedBy(ev, run.title, 'closed') : plain(ev.say)));
        break;
      case 'decision': break; // it is on the card until it is answered
      case 'decided': {
        const [, did, words] = /^(You chose|You answered:|You dismissed the question:) ([^]*)$/.exec(ev.say) || [];
        const gone = did === 'You dismissed the question:', on = ev.device ? `, on ${esc(ev.device)}` : '', of = gone ? words : questions.get(ev.decision);
        const what = !did ? esc(plain(ev.say)) : gone ? 'You dismissed the question' + on : did === 'You chose' ? `You chose <b>${esc(plain(words))}</b>${on}` : `You answered${on}: <b>${esc(plain(words))}</b>`;
        say('ev-row', `<p class="quiet${of ? ' had-of' : ''}">${sign(gone ? 'idle' : 'checked')}<span class="grow">${what}${of ? `<small>${esc(of)}</small>` : ''}</span></p>`);
        break;
      }
      case 'lead':
        if (ev.run !== view.leads[0]?.run) say('ev-line', '<p class="fresh"><span>A fresh lead from here</span></p>');
        break;
      case 'included': {
        const words = ev.count ? count(ev.count, 'result', 'results') + ' went with it' : plain(ev.say);
        if (out.at(-1)?.kind === 'user') say('under-row', included(words));
        else under = words;
        break;
      }
      default: say('ev-small', small(plain(ev.say) || 'Something new happened here.'));
    }
  }
  let since = false; // whether you have written since
  for (const it of [...out].reverse()) {
    if (it.kind === 'user') since = true;
    else if (it.of) it.html = liveRows(view, it.id, it.of, since);
  }
  return out;
}

/** The rows of the page. got: the chat as createChat has it; after: rows of the
 * page itself below it, as [key, class, html]. */
export function projectRows(got, { view, after = [], cards, ...how }) {
  const begun = got.known && got.items.length;
  const sending = got.sent?.some((s) => s.text.trim() === view.goal); // the first message, until its answer
  const goal = view.goal && !sending && !(begun && got.more) ? [{ id: 'goal', kind: 'user', text: view.goal, line: -1 }] : [];
  const items = [...goal, ...story(view, got.items, got.more, cards)];
  const trouble = begun || (got.trouble && view.lead.state !== 'starting' && view.lead.state !== 'gone') ? got.trouble : '';
  const words = { html: (made, it) => linkNames(made, view.runs, { id: view.id, item: it.id }), of: JSON.stringify(view.runs.map((r) => [r.id, r.title])) };
  return [...chatRows({ items, more: got.more, sent: got.sent, working: true, trouble }, { ...how, words, calm: true }).filter((r) => r.key !== 'work'),
    ...after.map(([key, cls, html]) => ({ key, cls, of: html, html: () => html }))];
}
