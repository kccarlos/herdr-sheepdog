// After an answer that was taken, one line names the next agent that needs you,
// and one tap (or N) goes there. Nothing opens by itself. It stands in the place
// of the card: on the agent's page and in the conversation, not in the list.
// The order is the one of every card, oldest first, without what was put off
// (approvals.js waitingQuestions).

import { askerOf, labelOf, LINGER_MS, openQuestions, waitingQuestions } from './approvals.js';
import { esc } from '../static/markdown.js';
import { icon } from './screens.js';

// The sign of a voice call's line about the others (callui.js).
const ASK = '<svg class="i ask" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="11" fill="currentColor" stroke="none"/><path class="in" d="M9.200 9.600a2.900 2.900 0 114.200 2.600c-1 .5-1.400 1.100-1.400 1.900M12 17.300v.1"/></svg>';

/** The questions that Next can name, oldest first: an agent's own, which has a page
 * here. Not put off, not a factory's or a project's, not on a computer that does not answer. */
export const waitingNext = (app) => waitingQuestions(app).filter((q) => {
  const a = !q.factory && app.agents?.find((x) => x.pane_id === q.pane_id);
  return a && !a.unreachable && !a.project && !a.labels?.['sheepdog.project'];
});

/** "You chose Yes", "You chose “Yes, and do not ask again”"; for the user's own words, the outcome. */
export function choseText({ option, outcome }) {
  if (typeof option?.index === 'string') return outcome;
  const label = labelOf(option).trim();
  return `You chose ${/\s/.test(label) ? `“${label}”` : label}`;
}

/** host: the name of this computer; other computers' agents name theirs. */
export function createNext({ host = () => '', now = Date.now, later = (f, ms) => setTimeout(f, ms), repaint = () => {} } = {}) {
  let line = null; // { where, id, pane, text, q, count, note, place, over: when it goes }
  const from = new Map(); // where each answer was given that is on its way
  const here = new Set(), closed = new Set(); // the questions answered in this page; those whose card the line closed
  let told = '';

  const computerOf = (app, pane) => app?.agents?.find((a) => a.pane_id === pane)?.computer || '';

  /** The card on the screen: an answer that leaves it comes back to this place. */
  function drawn(card, where) {
    if (card?.phase === 'sending') from.set(card.pending.id, where);
  }

  /** Takes the answered cards whose place the line has, and gives back the rest. where:
   * 'chat', 'agent/<pane>', or '' where there is no line (the list, a call, a project). */
  function take(cards, app, where) {
    for (const c of cards) {
      if (c.phase !== 'answered' || here.has(c.pending.id)) continue;
      const { id, pane_id: pane } = c.pending, at = from.get(id);
      here.add(id);
      from.delete(id);
      if (!at || at !== where) continue; // given in the list, or the user is on another page by now
      closed.add(id);
      line = { where, id, pane, text: choseText(c), q: null, count: 0, note: '', place: '', over: 0 };
    }
    if (line && line.where !== where) line = null;
    if (line) follow(app);
    return cards.filter((c) => !closed.has(c.pending.id));
  }

  /** Who is next can change while the line stands. */
  function follow(app) {
    const waiting = waitingNext(app).filter((q) => !here.has(q.id)), q = waiting[0] || null, was = line.q;
    if (line.where !== 'chat' && waiting.some((x) => x.pane_id === line.pane)) { line = null; return; } // it asks again: its card takes the place
    const own = line.where !== 'chat' && app?.agents?.find((a) => a.pane_id === line.pane)?.last_block;
    if (own?.unread && !own.answered) { line = null; return; } // it waits at a screen with no card: the page says so
    if (was && was.id !== q?.id) line.note = whyGone(was, app) || line.note;
    line.q = q;
    line.count = waiting.length;
    line.place = q && computerOf(app, q.pane_id) !== computerOf(app, line.pane) ? computerOf(app, q.pane_id) || host() : '';
    if (q) { line.over = 0; return; }
    if (!line.over) { line.over = now() + LINGER_MS; later(repaint, LINGER_MS + 50); }
    if (now() >= line.over) line = null;
  }

  /** Why the one that was next is not any more, when it is known: the computer marks it answered.
   * Nothing when another question took its place, it is still open (put off), its agent ended, or
   * the user answered it here, by a tap or aloud. */
  function whyGone(was, app) {
    const a = app?.agents?.find((x) => x.pane_id === was.pane_id);
    const block = a?.last_block; // a screen nobody can read counts as answered too
    if (!block?.answered || block.unread || block.via === 'voice' || here.has(was.id) || openQuestions(app).some((q) => q.id === was.id)) return '';
    return `${askerOf(was)} was answered on another device.`;
  }

  const nextWords = () => (line?.q ? `Next: ${askerOf(line.q)}${line.place ? ' · ' + line.place : ''}` : '');

  return {
    drawn,
    take,
    /** The line is there. */
    shown: () => Boolean(line),
    /** What stands on the screen: another of it, and it takes no touch for a moment (approvals.js standing). */
    mark: () => (line ? ['next', line.id, line.q?.id || '', line.note].join() : ''),
    /** The agent a tap goes to, or ''. */
    pane: () => line?.q?.pane_id || '',
    /** The user writes, or went to the next one. */
    end: () => { line = null; },
    /** For a screen reader, once. */
    news() {
      const text = line ? [line.note || line.text, nextWords(), line.q && line.count > 1 && `${line.count} waiting`].filter(Boolean).join('. ').replaceAll('.. ', '. ') : '';
      const fresh = text !== told && text;
      told = text;
      return fresh || '';
    },
    html() {
      if (!line) return '';
      const said = line.note ? `<p class="mu sm">${esc(line.note)}</p>` : `<p class="chose approval-outcome">${icon('check')}<span>${esc(line.text)}</span></p>`;
      return `<section class="after" tabindex="-1">${said}${line.q
        ? `<button class="next-up" data-next="${esc(line.q.pane_id)}">${ASK}<b class="grow">${esc(nextWords())}</b>${line.count > 1 ? `<span class="n">${line.count} waiting</span>` : ''}${icon('right')}</button>` : ''}</section>`;
    },
  };
}
