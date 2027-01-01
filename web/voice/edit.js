// The change a question is about (feature pending-edit): in its card, between the
// question and the answers, and whole, over the columns beside the list. What is
// approved is what was shown: the daemon takes an answer only with the hash of
// the change that stands here, or with the word that it could not be shown.

import { esc } from '../static/markdown.js';
import { askerOf, optionsHTML } from './approvals.js';
import { icon, put } from './screens.js';

const DRAWN = 8, DRAWN_WIDE = 14; // lines at most, a wrapped one counts as what it takes
const GAP = 4; // between the last answer and the edge
const NARROW = 375, NARROW_CHANGED = 4; // on a page this small, changed lines

const SAYS = {
  reading: 'Reading the change…',
  unknown: 'Sheepdog can’t see this change here.',
  sensitive: 'This file may hold passwords, so its lines are not shown here.',
  binary: 'This file is not text, so there are no lines to show.',
  masked: 'Something that looks like a key is hidden.',
  lost: 'The change did not come. Close this and open it again.',
};
const NOT_SENT = { changed: 'The change is not the one you saw. This is the new one.', unread: 'The change could not be read just now. Answer again.' };

/** Nothing can be answered while it is read. */
export const isReading = (q) => q?.edit?.state === 'reading';

/** What an answer says of the change that was on the screen. */
export const seenOf = (edit) => (!edit ? {} : edit.hash ? { edit_hash: edit.hash } : { edit_seen: 'unknown' });

/** The file that the question names, until its path is known. */
const nameOf = (q) => /(?:this edit to|create|overwrite) (.+?)\??$/.exec(q.question || '')?.[1] || '';
const base = (path) => String(path).split('/').at(-1);
const count = (n) => n.toLocaleString('en-US');
const counts = ({ added, deleted, status }) => `<span class="counts">${status === 'added' ? '<span class="mu">New file</span>' : ''}${added ? `<span class="plus"><span class="sr">${added} added</span><span aria-hidden="true">+${count(added)}</span></span>` : ''}${deleted ? `<span class="minus"><span class="sr">${deleted} removed</span><span aria-hidden="true">−${count(deleted)}</span></span>` : ''}</span>`;
const look = (q) => (q.pane_id ? `<button class="to-term" data-agent="${esc(q.pane_id)}" data-tab="term">Look in the terminal</button>` : '');

/** A diff, each line an element of its own, so that whole lines can go.
 * A new file has no heading: it begins at its first line. */
export function linesHTML(diff, isNew = false) {
  let was = '';
  return String(diff || '').replace(/\n$/, '').split('\n').map((line) => {
    const part = /^@@ -(\d+)\S* \+(\d+)\S* @@/.exec(line);
    const kind = part ? 'part' : { '+': 'plus', '-': 'minus', '\\': 'note' }[line[0]] || 'same';
    const said = kind !== was && { plus: 'Added: ', minus: 'Removed: ' }[kind];
    was = kind;
    if (part) return isNew ? '' : `<span class="part">Line ${Number(part[2]) || part[1]}</span>`;
    if (kind === 'note') return '<span class="part">No line break at the end</span>';
    return `<span class="${kind}">${said ? `<span class="sr">${said}</span>` : ''}<span class="sign" aria-hidden="true">${{ plus: '+', minus: '−' }[kind] || ' '}</span>${esc(line.slice(1)) || ' '}</span>`;
  }).join('');
}

/** The change in the card of question q. */
export function editHTML(q) {
  const v = q.edit, files = v.files || [], f = files[0];
  const head = (name, more = '') => `<p class="file">${icon('doc')}<span class="fn">${esc(name)}</span>${more}</p>`;
  if (v.state === 'reading') return `<div class="edit">${nameOf(q) ? head(nameOf(q)) : ''}<p class="says">${SAYS.reading}</p></div>`;
  if (v.state === 'unknown' || !f) return `<div class="edit cannot">${icon('doc')}<p>${SAYS.unknown}</p>${look(q)}</div>`;
  if (files.length > 1) {
    return `<div class="edit">${files.map((x, i) => `<button class="file" data-edit="${esc(q.id)}" data-file="${i}">${icon('doc')}<span class="fn">${esc(x.path)}</span>${x.state === 'shown' ? '' : '<span class="mu">not shown</span>'}${counts(x)}${icon('right')}</button>`).join('')}</div>`;
  }
  if (f.state !== 'shown') return `<div class="edit">${head(f.path, counts(f))}<p class="says">${SAYS[f.state] || SAYS.sensitive}</p>${look(q)}</div>`;
  return `<div class="edit" data-changed="${v.added + v.deleted}" data-new="${f.status === 'added' ? 1 : ''}">${head(f.path, counts(f))}<pre class="diff">${v.head ? linesHTML(v.head, f.status === 'added') : ''}</pre>`
    + `<button class="file all" data-edit="${esc(q.id)}"${v.whole ? ' hidden' : ''}><span class="fn"></span><span class="see">See all</span>${icon('right')}</button>`
    + (f.masked ? `<p class="says">${SAYS.masked}</p>` : '') + '</div>';
}

export const notSentHTML = (card) => (card.notSent ? `<p class="not-sent"><b>Nothing was sent.</b> ${NOT_SENT[card.notSent]}</p>` : '');

/** How many of the rows stand in the card: whole lines only. rows: how many lines
 * each takes, and whether it is a changed one; 0 lines: a heading. */
export function fitting(rows, most, mostChanged = Infinity) {
  let lines = 0, changed = 0, n = 0, end = 0;
  for (const r of rows) {
    lines += r.lines;
    changed += r.changed ? 1 : 0;
    if (lines > most || changed > mostChanged) break;
    n++;
    if (r.lines) end = n; // a heading with nothing under it goes too
  }
  return end;
}

/** The row under the lines: "59 more changed lines", "19 more lines" of a new file;
 * without "more" when no line of it stands above. */
export const leftWords = (left, all, isNew) => `${count(left)} ${left < all ? 'more ' : ''}${isNew ? '' : 'changed '}line${left === 1 ? '' : 's'}`;

/** After the card in root was drawn, or its width has changed: as much of the
 * change as leaves the answers on the screen. */
export function fitEdit(root) {
  const box = root?.querySelector?.('.edit[data-changed]');
  if (!box?.offsetWidth) return;
  const pre = box.querySelector('pre'), all = box.querySelector('.all'), rows = [...pre.children];
  for (const r of rows) r.hidden = false;
  const high = parseFloat(getComputedStyle(pre).lineHeight) || 19;
  const narrow = window.innerWidth <= NARROW;
  const sizes = rows.map((r) => ({ lines: r.className === 'part' ? 0 : Math.max(1, Math.round(r.offsetHeight / high)), changed: /plus|minus/.test(r.className) }));
  const show = (n) => {
    const there = sizes.slice(0, n).filter((s) => s.changed).length, every = Number(box.dataset.changed), left = every - there;
    if (!there) n = 0; // only what stands around it says nothing
    rows.forEach((r, i) => { r.hidden = i >= n; });
    all.hidden = !left;
    const says = leftWords(left, every, Boolean(box.dataset.new));
    if (all.firstElementChild.textContent !== says) all.firstElementChild.textContent = says;
    pre.hidden = n === 0;
  };
  let n = fitting(sizes, window.innerWidth >= 720 ? DRAWN_WIDE : DRAWN, narrow ? NARROW_CHANGED : Infinity);
  show(n);
  const card = box.closest('.q'), place = scroller(card), last = [...card.querySelectorAll('[data-option-index]')].at(-1);
  while (n > 0 && place && last && last.getBoundingClientRect().bottom - card.getBoundingClientRect().top + GAP > place.clientHeight) {
    n = fitting(sizes.slice(0, n - 1), Infinity);
    show(n);
  }
}

function scroller(el) {
  for (let p = el?.parentElement; p; p = p.parentElement) if (/auto|scroll/.test(getComputedStyle(p).overflowY)) return p;
  return null;
}

/** The whole change, over the columns beside the list, with the same answers. It
 * is about the question in the card: when that goes, or another change stands in
 * it, this closes. closed: the keyboard goes back to the card. */
export function createEditFull({ $, read, busy, tell, closed }) {
  let of = null, got = null, file = 0; // the question, its change, and the file to begin with
  let said = false; // the card said "Nothing was sent" before this was opened
  const root = () => $('edit-full');

  async function open(q, i = 0) {
    of = q;
    got = null;
    file = i;
    said = true;
    paintBody();
    root().hidden = false;
    $('edit-full-title').focus({ preventScroll: true });
    const full = await read('/api/pending/' + encodeURIComponent(q.id) + '/edit').catch(() => null);
    if (of !== q) return;
    got = full?.hash === q.edit.hash && full.files ? full : { files: null };
    paintBody();
    root().querySelector(`[data-part="${file}"]`)?.scrollIntoView?.();
    if (!got.files) tell(SAYS.lost);
  }

  function close(focus = true) {
    if (!of) return;
    const id = of.id;
    of = got = null;
    root().hidden = true;
    if (focus) closed(id);
  }

  function paintBody() {
    const files = of.edit.files, one = files.length === 1 && files[0];
    const ask = one ? (one.status === 'added' ? `Create ${base(one.path)}?` : `Make this edit to ${base(one.path)}?`) : `Make these edits to ${files.length} files?`;
    put($('edit-full-head'), () => `<h1 id="edit-full-title" tabindex="-1">${esc(one ? one.path : `${files.length} files`)} <span class="mu sm">${esc(askerOf(of))}</span></h1>${counts({ ...of.edit, status: one?.status })}`);
    const part = (f, i) => `<section data-part="${i}">${one ? '' : `<h2 class="file">${icon('doc')}<span class="fn">${esc(f.path)}</span>${counts(f)}</h2>`}`
      + (f.state !== 'shown' ? `<p class="says">${SAYS[f.state] || SAYS.sensitive}</p>${look(of)}` : `${f.masked ? `<p class="says">${SAYS.masked}</p>` : ''}<pre class="diff">${linesHTML(f.diff, f.status === 'added')}</pre>${f.truncated ? `<p class="says">${rest(f)}</p>${look(of)}` : ''}`) + '</section>';
    put($('edit-full-body'), () => (!got ? `<p class="says">${SAYS.reading}</p>` : !got.files ? `<p class="says">${SAYS.lost}</p>` : got.files.map(part).join('')));
    put($('edit-full-ask'), () => `<p class="t">${icon('ask')}${esc(ask)}</p>`);
  }

  /** card: what stands in the card now. */
  function paint(card) {
    if (!of) return;
    said &&= Boolean(card?.notSent);
    if (!card || card.pending.id !== of.id || card.phase === 'answered' || card.phase === 'gone' || (card.notSent && !said) || card.pending.edit?.hash !== of.edit.hash) return close();
    put($('edit-full-answers'), () => `<div class="opts">${optionsHTML(card, busy())}</div>${card.error ? `<p class="bad" role="alert">${esc(card.error)}</p>` : ''}`);
  }

  return { open, close, paint, on: () => Boolean(of) };
}

/** What a change that is too long leaves out. */
export function rest(f) {
  const there = String(f.diff).split('\n').filter((l) => /^[+-]/.test(l)).length;
  return `The rest is too long to show here. ${count(there)} of ${count(f.added + f.deleted)} lines.`;
}
