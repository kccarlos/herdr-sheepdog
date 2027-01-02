// The detail of a project: one thread, or the brief of a suggested one
// (#p3k9/t2, #p3k9/s4). This file finds it and draws it; app.js says what it
// needs to know of the page, and has the address, the focus and the buttons.

import { fitCommand } from '../voice/command.js';
import { fitEdit } from '../voice/edit.js';
import { keepWords } from '../voice/approvals.js';
import { put, questionCard } from '../voice/screens.js';
import { projectHref, sign } from './parts.js';
import { briefFoot, briefHTML, suggestionOf } from './suggest.js';
import { lineParts, threadFoot, threadHTML } from './view.js';

/** What an address of a project means: { run }, or { offer } while the suggestion has
 * not become a thread. Neither: this project has no such thread. */
export function threadAt(view, part) {
  const offer = part ? suggestionOf(view, part) : null, run = view?.runs.find((r) => r.id === (offer?.item.run || part));
  return run ? { run } : offer ? { offer } : {};
}

/** Draws it into box (title, ask, body, foot). alive(pane): that agent still runs;
 * mine: its question, as the queue has it; shut: nothing can be answered from here. */
export function paintDetail(box, { v, run, offer, mine, alive, approvals, shut, says, busy, start }) {
  box.title.textContent = run?.title || offer?.item.title || (v ? 'That thread is not here' : '');
  const was = box.ask.contains(document.activeElement) && document.activeElement?.dataset.words ? document.activeElement : null;
  put(box.ask, () => (mine ? questionCard(mine.card, { here: true, mark: sign('needs_you'), busy: shut, say: says }) : ''));
  keepWords(box.ask, approvals, was);
  fitCommand(box.ask);
  fitEdit(box.ask);
  put(box.body, () => {
    if (!v) return '';
    if (!run && offer) return briefHTML(offer);
    if (!run) return '<p class="mu">It may belong to another project.</p>';
    const files = [run.pane_id, run.branch ? '' : v.lead.pane_id].find(alive) || '';
    const asks = v.events.filter((e) => e.run === run.id && (e.kind === 'asked' || e.kind === 'told'));
    const other = v.line_kind === 'needs_you' && !(mine && v.needs_you < 2) ? [lineParts(v)[0], projectHref(v.id)] : null;
    return threadHTML(run, { alive: alive(run.pane_id), files, asks, other });
  });
  put(box.foot, () => (run ? threadFoot(run, { alive: alive(run.pane_id), busy }) : offer ? briefFoot(offer, start) : ''));
}
