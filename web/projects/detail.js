// The detail of a project: one thread, or the brief of a suggested one
// (#p3k9/t2, #p3k9/s4), beside the conversation or in its place. This file finds
// it, draws it and marks its rows in the conversation; app.js says what it needs to
// know of the page, and has the address, the focus and the buttons.

import { esc } from '../static/markdown.js';
import { fitCommand } from '../voice/command.js';
import { fitEdit } from '../voice/edit.js';
import { keepWords } from '../voice/approvals.js';
import { put, questionCard } from '../voice/screens.js';
import { nameSign } from './links.js';
import { projectHref, sign } from './parts.js';
import { threadMenu } from './say.js';
import { briefFoot, briefHTML, suggestionOf } from './suggest.js';
import { threadFoot, threadHTML } from './view.js';

/** What an address of a project means: { run }, or { offer } while the suggestion has
 * not become a thread. Neither: this project has no such thread. */
export function threadAt(view, part) {
  const offer = part ? suggestionOf(view, part) : null, run = view?.runs.find((r) => r.id === (offer?.item.run || part));
  return run ? { run } : offer ? { offer } : {};
}
/** Which thread an address is about, whether it names it or the suggestion it came from. */
export const threadId = (view, part) => threadAt(view, part).run?.id || part;

/** The part of this project that a link of the page leads to, or ''. */
export function partOf(href, id) {
  const start = '#' + encodeURIComponent(id) + '/';
  if (!id || !href?.startsWith(start)) return '';
  try { return decodeURIComponent(href.slice(start.length)); } catch (_) { return ''; }
}

const READING = '<p class="mu">Reading the project…</p>';
const GONE = '<p class="mu">This thread is not here any more.</p><button class="pill" data-act="leave">Back to the project</button>';

/** Draws it. $: by id; read: the project was read since it was opened; mine: the
 * question of this thread, as the queue has it; beside: the conversation stands
 * beside it, and has the card; others: something else here needs you; alive(pane):
 * that agent still runs; shut: nothing can be answered from here; open: which list
 * of its result is open. */
export function paintDetail($, { v, name, read, run, offer, mine, beside, others, alive, approvals, shut, says, busy, start, open }) {
  const root = $('detail'), ask = $('detail-ask'), had = root.contains(document.activeElement);
  const title = run?.title || offer?.item.title || 'Thread';
  if ($('detail-title').textContent !== title) $('detail-title').textContent = title;
  $('detail-close').setAttribute('aria-label', offer ? 'Close this suggestion' : 'Close this thread');
  $('detail-back').setAttribute('href', projectHref(v?.id || ''));
  $('detail-back').setAttribute('aria-label', others ? `${name || 'The project'}, something needs you` : name || 'The project');
  if ($('detail-back-name').textContent !== (name || 'The project')) $('detail-back-name').textContent = name || 'The project';
  put($('detail-back-sign'), () => (others ? sign('needs_you') : ''));
  const was = ask.contains(document.activeElement) && document.activeElement?.dataset.words ? document.activeElement : null;
  put(ask, () => (mine && !beside ? questionCard(mine.card, { here: true, mark: sign('needs_you'), busy: shut, say: says }) : ''));
  keepWords(ask, approvals, was);
  fitCommand(ask);
  fitEdit(ask);
  put($('detail-body'), () => {
    if (offer) return briefHTML(offer);
    if (!run) return read ? GONE : READING;
    const files = [run.pane_id, run.branch ? '' : v.lead.pane_id].find(alive) || '';
    return threadHTML(run, { alive: alive(run.pane_id), files, events: v.events.filter((e) => e.run === run.id), open, hold: v.hold, question: mine && !mine.done ? { at: mine.card.pending.created_at, there: beside } : null });
  });
  put($('detail-foot'), () => (run ? threadFoot(run, { alive: alive(run.pane_id), busy, archived: v.archived }) : offer && !v.archived ? briefFoot(offer, start) : ''));
  const more = run ? threadMenu(run, { alive: alive(run.pane_id), busy, archived: v.archived }) : '';
  put($('detail-menu-body'), () => more);
  $('detail-menu').hidden = !more;
  if (had && !root.contains(document.activeElement)) $('detail-title').focus({ preventScroll: true }); // what had it is gone
}

/** Marks the rows and links of the open thread in the conversation, after it was
 * drawn: in the HTML they would put a whole message in again. part: '' for none. */
export function markThread(box, view, part) {
  const open = part && threadId(view, part);
  for (const a of box.querySelectorAll('a[href^="#"]:not(.quiet > div > a)')) { // a row that is open names it twice
    const on = Boolean(open) && threadId(view, partOf(a.getAttribute('href'), view.id)) === open;
    if (on !== a.hasAttribute('aria-current')) { if (on) a.setAttribute('aria-current', 'true'); else a.removeAttribute('aria-current'); }
  }
}

/** Gives the names in the lead's words the sign of now: only the sign changes, no word
 * moves, and what you have selected stays. */
export function signNames(box, view) {
  for (const a of box.querySelectorAll('a.tl')) {
    const run = view.runs.find((r) => r.id === a.dataset.run), [svg, word] = run ? nameSign(run) : [];
    if (!run || a.signed === svg + word) continue;
    a.signed = svg + word;
    a.querySelector('.sign').outerHTML = svg;
    a.setAttribute('aria-label', `${a.textContent}, ${word}`);
  }
}

// ---------------------------------------------------------------- the line you are at

/** The letter that stands at a place of the window: { node, at }, or nothing. */
function letterAt(x, y) {
  const p = document.caretPositionFromPoint?.(x, y);
  if (p) return { node: p.offsetNode, at: p.offset };
  const r = document.caretRangeFromPoint?.(x, y);
  return r && { node: r.startContainer, at: r.startOffset };
}
const topOf = ({ node, at }) => { const r = document.createRange(); r.setStart(node, Math.min(at, node.length)); r.setEnd(node, Math.min(at + 1, node.length)); return r.getBoundingClientRect().top; };

/** Keeps the first visible line of a box where it is when the box gets another
 * width: its scroll number means another line then. rows(): what it holds. free():
 * nobody else has a place for it, such as the end of the conversation. */
export function keepLine(box, { rows, free = () => true }) {
  let line = null, set = -1, width = box.clientWidth, asked = 0;
  function look() {
    asked = 0;
    if (box.clientWidth !== width) return; // it is being resized: what it was before counts
    line = null;
    const top = box.getBoundingClientRect().top, row = [...rows()].find((r) => r.getBoundingClientRect().bottom > top + 1);
    if (!row || box.scrollTop <= 0) return;
    const r = row.getBoundingClientRect(), style = getComputedStyle(row), x = r.left + parseFloat(style.paddingLeft) + 2;
    for (let y = top + 4; y < top + 60 && !line; y += 8) {
      const letter = letterAt(x, y);
      if (letter?.node.nodeType === 3 && row.contains(letter.node)) line = { ...letter, off: topOf(letter) - top };
    }
    line = { ...line, row, part: (r.top - top) / (r.height || 1) };
  }
  box.addEventListener('scroll', () => { if (Math.abs(box.scrollTop - set) >= 1 && !asked) asked = requestAnimationFrame(look); }, { passive: true });
  return {
    /** The box has a new size. */
    sized() {
      if (box.clientWidth === width || !box.clientWidth) return;
      width = box.clientWidth;
      if (!line || !free() || !line.row.isConnected) return;
      const top = box.getBoundingClientRect().top, r = line.row.getBoundingClientRect();
      box.scrollTop += line.node?.isConnected ? topOf(line) - top - line.off : r.top - top - line.part * r.height;
      set = box.scrollTop;
    },
    forget() { line = null; },
  };
}
