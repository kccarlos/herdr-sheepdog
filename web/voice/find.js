// Find in a chat (/voice): the words, the places that have them, and the bar
// under the tabs. It looks in messages, and in titles and commands of steps.
// The chat keeps only its newest items, so a place is a line of the record and
// not its words: chat.js reads that page again to go there. Nothing that is
// typed here leaves the page, and nothing here sends anything to an agent.

import { renderMarkdown } from '../static/markdown.js';
import { text, WHAT, withoutPictures } from './chat.js';

const $ = (id) => document.getElementById(id);
const TYPED_MS = 300; // older messages are read this long after the last letter

// ---- what matches

const QUOTES = { '‘': "'", '’': "'", '“': '"', '”': '"', 'ς': 'σ' }; // a phone types the round ones
// A letter with the accents behind it. The dots of a Japanese letter and the parts of a Korean one are no
// accents: が is not か, and 한 is not 하, however it was written.
const LETTERS = /[\u1100-\u115f][\u1160-\u11ff]*|[^][\u0300-\u036f\u3099\u309a]*/gu;
const plain = (c) => c.replace(/[‘’“”ς]/g, (q) => QUOTES[q]).toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').normalize('NFC');

/** Words as they are compared: no capitals, no accents, one space for any run of
 * them. at: for each letter, where it stands in the words as written. */
export function folded(words) {
  let out = '', from = 0;
  const at = [];
  for (const [c] of words.matchAll(LETTERS)) {
    const f = /^\s/.test(c) ? (out.endsWith(' ') ? '' : ' ') : c.length === 1 && c < '\x80' ? c.toLowerCase() : plain(c);
    for (let i = 0; i < f.length; i++) at.push(from);
    out += f;
    from += c.length;
  }
  at.push(from);
  return { text: out, at };
}

/** What is looked for, as it is compared. */
export const wanted = (typed) => folded(String(typed ?? '').trim()).text;

/** Where `want` (from wanted) stands in the words: [from, to] of each, as written. */
export function placesIn(words, want) {
  const { text, at } = folded(words), out = [];
  if (!want) return out;
  for (let i = text.indexOf(want); i >= 0; i = text.indexOf(want, i + want.length)) {
    let end = i + want.length;
    while (at[end] === at[end - 1]) end++; // a letter is marked whole
    out.push([at[i], at[end]]);
  }
  return out;
}

const BLOCK = 'p|div|ul|ol|li|pre|table|thead|tbody|tr|td|th|h[1-6]|blockquote|br|hr';
const BLOCKS = BLOCK.replace('h[1-6]', 'h1|h2|h3|h4|h5|h6').split('|').join();
const ENTITIES = { '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&amp;': '&' };
/** The words that HTML shows, block by block: no match runs from one into the next. */
const shownIn = (html) => html.replace(new RegExp('</?(?:' + BLOCK + ')\\b[^>]*>', 'gi'), '\0').replace(/<[^>]*>/g, '')
  .replace(/&(?:lt|gt|quot|#39|amp);/g, (e) => ENTITIES[e]).split('\0').filter((s) => s.trim());

/** The words of an item that are looked in: a step's name only where its row shows that (chat.js). */
function wordsIn(it) {
  const names = (it.images || []).map((i) => i.name).filter(Boolean), tool = it.tool || {};
  if (it.kind === 'tool') return [!WHAT[tool.what] && tool.name, tool.title, tool.what === 'run' && tool.input].filter(Boolean);
  if (it.kind === 'thinking') return [];
  const words = withoutPictures(text(it.text), names);
  return it.kind === 'assistant' ? shownIn(renderMarkdown(words)) : [words];
}

const PIECE = 40; // letters before and after the words
/** What an item says around the nth place in it, for who cannot see it. */
export function around(it, want, n) {
  for (const words of wordsIn(it)) {
    const places = placesIn(words, want);
    if (n >= places.length) { n -= places.length; continue; }
    const [from, to] = places[n];
    const before = words.slice(0, from), after = words.slice(to);
    return ((before.length > PIECE ? before.slice(-PIECE).replace(/^\S*\s/, '') : before) + words.slice(from, to)
      + (after.length > PIECE ? after.slice(0, PIECE).replace(/\s\S*$/, '') : after)).replace(/\s+/g, ' ').trim();
  }
  return '';
}

const readings = new WeakMap(); // by item: its words, as they are compared
function readingOf(it) {
  let of = readings.get(it);
  if (of) return of;
  of = wordsIn(it).map((s) => folded(s).text);
  readings.set(it, of);
  return of;
}

/** How often an item has the words. A step has them once or not at all: its title
 * and its command, which its row shows cut. A thought is not looked in. */
export function hitsIn(it, want) {
  if (!want) return 0;
  const n = readingOf(it).reduce((sum, s) => sum + s.split(want).length - 1, 0);
  return it.kind === 'tool' ? Math.min(n, 1) : n;
}

/** The places, newest last, and how far back the chat was read for them. */
export class Finder {
  want = '';
  hits = []; // { line, id, n }: the nth in its item
  at = null; // the one the user is at
  low = Infinity; // everything from this line on was looked through
  all = false; // and there is nothing before it
  reaching = false; // the user asked for one older than the oldest known
  #first = Infinity; // the first line of what the chat holds
  #pages = []; // looked through before that: { before, has }

  /** Other words, or the same chat from its start again. items: what the chat holds. */
  look(typed, items, more) {
    const want = wanted(typed), was = this.want;
    // More letters can only be where the fewer were: pages without them stay read.
    const dirty = was && want.startsWith(was) ? this.#pages.findIndex((p) => p.has) : 0;
    const kept = was && want.startsWith(was) ? (dirty < 0 ? this.#pages : this.#pages.slice(0, dirty)) : [];
    const low = dirty < 0 || !kept.length ? null : this.#pages[dirty].before;
    Object.assign(this, { want, hits: [], at: null, reaching: false });
    if (!kept.length) [this.low, this.all, this.#first] = [Infinity, false, Infinity];
    else if (low !== null) [this.low, this.all] = [low, false];
    this.#pages = kept;
    this.take(items, more);
    this.at = this.hits.at(-1) || null;
  }

  /** The record is another one now: its lines mean nothing any more. */
  again(typed, items, more) {
    this.want = '';
    this.look(typed, items, more);
  }

  /** What the chat holds now. Its oldest items may be gone from it; their places stay. */
  take(items, more) {
    const first = items[0]?.line ?? Infinity;
    if (first < this.low) {
      [this.low, this.all, this.hits, this.#pages] = [first, !more, [], []];
    } else if (first > this.#first) {
      this.#pages.unshift({ before: first, has: this.hits.some((h) => h.line >= this.#first && h.line < first) });
    }
    if (first === this.low && !more) this.all = true;
    this.#first = first;
    this.hits = [...this.hits.filter((h) => h.line < first), ...this.#in(items)];
    this.#settle();
  }

  /** The page before line `before` was read. */
  older(items, more, before) {
    if (before !== this.low) return;
    const page = items.filter((it) => it.line < before), hits = this.#in(page);
    this.#pages.push({ before, has: hits.length > 0 });
    this.hits = [...hits, ...this.hits];
    if (page.length) this.low = page[0].line;
    this.all = !more || !page.length;
    this.#settle();
    if (this.reaching && hits.length) this.step(1);
    if (this.all) this.reaching = false;
  }

  /** The line before which to read next, or null: there is a hit, or nothing is left. */
  wants() {
    return this.want && !this.all && this.low !== Infinity && (!this.hits.length || this.reaching) ? this.low : null;
  }

  /** To the next older one (1) or newer one (-1). True when the place is another one now. */
  step(by) {
    const i = this.#index() - by;
    if (i < 0 && this.hits.length && !this.all) this.reaching = true;
    if (!this.hits[i]) return false;
    this.at = this.hits[i];
    this.reaching = false;
    return true;
  }
  /** Whether there is one, or may be one. */
  can(by) {
    const i = this.#index() - by;
    return this.hits.length > 0 && (Boolean(this.hits[i]) || (by > 0 && !this.all));
  }

  /** What stands in the field, and what is read aloud. here: without the computer only what is on the page counts. */
  count(here = false) {
    if (!this.want) return { shown: '', said: '' };
    if (!this.hits.length) { const none = this.all && !here ? 'No match' : ''; return { shown: none, said: here ? 'No match here' : none }; } // the line over the field says what was looked through
    const at = this.hits.length - this.#index(), of = this.hits.length;
    return this.all ? { shown: `${at} of ${of}`, said: `${at} of ${of}` } : { shown: `${at} of ${of}+`, said: `${at} of at least ${of}` };
  }

  #in(items) { return items.flatMap((it) => Array.from({ length: hitsIn(it, this.want) }, (_, n) => ({ line: it.line, id: it.id, n }))); }
  #index() { return this.hits.indexOf(this.at); }
  /** The place stays when the list around it is another one; if it is gone, the nearest older one. */
  #settle() {
    const at = this.at;
    if (!at) { this.at = this.hits.at(-1) || null; return; }
    this.at = this.hits.find((h) => h.id === at.id && h.n === at.n) || this.hits.findLast((h) => h.line <= at.line) || this.hits[0] || null;
  }
}

// ---- the bar

const LOOKING_MS = 300; // reading is mostly over before this; the line would only blink
const GO_MS = 200, EDGE = 24, FOOT = 72; // the way to a place; px over and under it that stay free, for Latest too
const MARKS = ['found', 'found-at'];
const ROWS = ['found-row', 'found-step']; // in an older browser all of its row; a step's title whole, not cut
const LINES = { looking: 'Looking in older messages…', failed: 'Could not load older messages.', offline: 'Only what is on this page.' };
const same = (a, b) => a === b || Boolean(a && b && a.id === b.id && a.n === b.n);

/** The places of the words under el, block by block as shownIn has them. here: the range of the nth, if it
 * is wanted; others: those in blocks that are near, which change with each letter typed and so are cheap ones. */
function rangesIn(el, want, { nth = -1, near = () => true } = {}) {
  const blocks = [], walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  let last = null; // the block of the text before
  for (let node = walk.nextNode(); node; node = walk.nextNode()) {
    if (node.nodeType === Node.ELEMENT_NODE) { if (/^[BH]R$/.test(node.tagName)) last = null; continue; }
    const block = node.parentElement.closest(BLOCKS) || el;
    if (block !== last) blocks.push({ block, nodes: [] });
    last = block;
    blocks.at(-1).nodes.push(node);
  }
  const others = [];
  let here = null, n = 0;
  for (const { block, nodes } of blocks) {
    const isNear = near(block);
    if (!isNear && (here || nth < n)) continue; // neither seen nor counted
    for (const [from, to] of placesIn(nodes.map((x) => x.data).join(''), want)) {
      const isHere = n++ === nth;
      if (!isHere && !isNear) continue;
      const ends = {};
      let at = 0;
      for (const x of nodes) {
        if (from >= at && from < at + x.length) Object.assign(ends, { startContainer: x, startOffset: from - at });
        if (to > at && to <= at + x.length) Object.assign(ends, { endContainer: x, endOffset: to - at });
        at += x.length;
        if (at >= to) break;
      }
      if (!isHere) { others.push(new StaticRange(ends)); continue; }
      here = document.createRange();
      here.setStart(ends.startContainer, ends.startOffset);
      here.setEnd(ends.endContainer, ends.endOffset);
    }
  }
  return { here, others };
}

/** Where a step shows that it has the words: in its title, else in what opens under it, else in its name. */
function rangeOfStep(el, want) {
  const row = el.querySelector('.grow'), title = el.querySelector('.mono') || row;
  const inside = [...el.querySelectorAll('pre')].filter((p) => !p.querySelector('.sr'));
  for (const x of [title, ...inside, row]) { const { here } = rangesIn(x, want, { nth: 0, near: () => false }); if (here) return here; }
  const all = document.createRange();
  all.selectNodeContents(title);
  return all;
}

/** chat: what chat.js has for this (its `find`). */
export function createFind({ state, chat }) {
  const bar = $('find-bar'), field = $('find-text'), { box } = chat;
  const calm = window.matchMedia?.('(prefers-reduced-motion: reduce)') || { matches: false };
  const finder = new Finder();
  let pane = '', back = null; // open in the chat of this agent; what had the keyboard before
  let of = null; // the items it last looked at
  let aim = null, shownAt = null, went = 0; // the place to go to; where it went last; one more with each way
  let reading = false, typing = 0, slow = 0, failed = false; // the timers: of the last letter, of the line
  let moving = 0;
  let told = '', toldAt = null; // the count that was read aloud last, and its place
  let markedFor = '', markedAt = 0, later = 0; // what the marks are for, and how far down; the next ones
  let here = null; // the range of the place

  const isOpen = () => pane !== '';
  /** The bar comes or goes over the chat, whose words stay where they are. */
  function hide(yes) {
    const top = () => box.getBoundingClientRect().top, was = top();
    bar.hidden = yes;
    box.scrollTop += top() - was;
  }

  function open(to) {
    if (!isOpen()) {
      const had = document.activeElement;
      back = had?.closest?.('#agent-menu') ? $('agent-menu').querySelector('summary') : had;
      pane = to;
      field.value = '';
      look();
      hide(false);
    }
    field.focus();
    field.select();
  }

  /** The chat stays at the place, and Latest leads to its end. */
  function close({ focus = true } = {}) {
    if (!isOpen()) return;
    const inBar = bar.contains(document.activeElement) || box.contains(document.activeElement);
    pane = '';
    stay();
    clearTimeout(typing);
    typing = 0;
    [shownAt, failed, told, toldAt] = [null, false, '', null];
    finder.look('', [], false);
    hide(true);
    mark();
    if (focus && inBar) (back?.isConnected ? back : box).focus({ preventScroll: true });
  }

  function look(again = false) {
    const { items, more } = chat.held();
    of = items;
    shownAt = null;
    finder[again ? 'again' : 'look'](field.value, items, more);
    failed = false;
    if (!finder.at) stay();
    moved();
  }

  /** The chat is not taken to the place it was on its way to. */
  function stay() {
    went++;
    aim = null;
    chat.cancel();
  }

  /** The place may be another one: goes there, and reads on when there is none yet. */
  function moved() {
    if (!same(finder.at, shownAt)) go();
    if (!typing) read();
    paint();
  }

  async function go() {
    const at = shownAt = finder.at, mine = ++went;
    aim = at;
    if (!at) return stay();
    const there = await chat.reveal(at.line);
    if (mine !== went) return;
    if (there === undefined) aim = null; // Latest, or words sent, took the reader elsewhere
    if (there !== false) return paint();
    [failed, shownAt] = [true, null]; // Try again goes there
    paint();
  }

  /** Reads older pages until there is a place, or none are left. One at a time. */
  async function read() {
    if (reading) return;
    reading = true;
    while (isOpen() && !typing && !failed && !state.offline) {
      const before = finder.wants(), { want } = finder, age = chat.age();
      if (before === null) break;
      slow ||= setTimeout(() => { slow = -1; paint(); }, LOOKING_MS);
      const got = await chat.page(before);
      if (age !== chat.age() || want !== finder.want) continue;
      if (got) finder.older(got.items, got.more, before);
      else failed = true;
      if (!same(finder.at, shownAt)) go();
    }
    reading = false;
    if (slow > 0) clearTimeout(slow);
    slow = 0;
    if (isOpen()) paint();
  }

  function step(by) {
    if (!finder.can(by)) return;
    failed = false;
    finder.step(by);
    if (by > 0 && state.offline && finder.reaching) finder.reaching = false;
    moved();
  }

  function paint() {
    if (!isOpen()) return;
    const { shown, said } = finder.count(Boolean(state.offline)), line = state.offline ? 'offline' : failed ? 'failed' : slow < 0 ? 'looking' : '';
    const put = (id, words) => { if ($(id).textContent !== words) $(id).textContent = words; };
    put('find-count', shown);
    if (!typing && !aim && (said !== told || !same(finder.at, toldAt))) { // not at each letter, and once it is there
      const it = finder.at && !same(finder.at, toldAt) && chat.item(finder.at.id), piece = it ? around(it, finder.want, finder.at.n) : '';
      [told, toldAt] = [said, finder.at];
      put('find-said', said + (piece && ': ' + piece));
    }
    put('find-line-text', LINES[line] || '');
    $('find-line').hidden = !line;
    $('find-spin').toggleAttribute('hidden', line !== 'looking');
    $('find-again').hidden = line !== 'failed';
    // Not disabled: the keyboard stays on it.
    for (const [id, by] of [['find-older', 1], ['find-newer', -1]]) $(id).setAttribute('aria-disabled', String(!can(by)));
  }
  const can = (by) => finder.can(by) && (by < 0 || !state.offline || finder.hits[0] !== finder.at);

  /** Marks the places in the rows near the view, and the one the user is at; goes there if that is wanted.
   * again: the rows, or what is in sight of them, are others. */
  function mark(again = true) {
    const { want, at } = finder, key = isOpen() && want ? [want, at?.id, at?.n].join('\n') : '', marks = window.CSS?.highlights;
    if (!again && !aim && key === markedFor) return;
    if (again || key !== markedFor || !here?.startContainer.isConnected) here = null;
    [markedFor, markedAt] = [key, box.scrollTop];
    for (const name of ROWS) for (const el of box.querySelectorAll('.' + name)) if (!key || el !== chat.row(at?.id)) el.classList.remove(name);
    for (const name of MARKS) marks?.delete(name);
    if (!key) return;
    const view = box.getBoundingClientRect(), near = (el) => { const r = el.getBoundingClientRect(); return r.height > 0 && r.bottom > view.top - view.height && r.top < view.bottom + view.height; };
    const others = [];
    for (const id of new Set(finder.hits.map((h) => h.id))) {
      const el = chat.row(id), isAt = id === at?.id;
      if (!el?.isConnected || !(isAt || near(el))) continue;
      const isStep = el.classList.contains('tool');
      if (isAt && isStep) el.classList.add('found-step');
      if (isAt && !marks) el.classList.add('found-row');
      if (isStep) {
        if (isAt) here ||= rangeOfStep(el, want); else others.push(rangeOfStep(el, want));
        continue;
      }
      const got = rangesIn(wordsOf(el), want, { nth: isAt ? at.n : -1, near });
      if (isAt) here = got.here;
      for (const range of got.others) others.push(range);
    }
    if (marks) {
      const grey = new window.Highlight();
      for (const range of others) grey.add(range);
      marks.set(MARKS[0], grey);
      if (here) marks.set(MARKS[1], new window.Highlight(here));
    }
    const row = at && chat.row(at.id);
    if (aim && row) { aim = null; goTo(here, row); }
  }
  /** The marks go with the view: new ones when it has moved by half of it. */
  function markSoon(always) {
    if (later || !isOpen() || (always !== true && Math.abs(box.scrollTop - markedAt) < box.clientHeight / 2)) return;
    later = requestAnimationFrame(() => { later = 0; if (isOpen()) mark(); });
  }
  box.addEventListener('scroll', markSoon, { passive: true });
  box.addEventListener('toggle', () => markSoon(true), true); // what opened can have some
  /** A message's own words, without what stands around them. Long ones of the user are there twice: whole at the end. */
  const wordsOf = (el) => [...el.querySelectorAll(':scope .words, :scope .plain:not(.peek), :scope > .day')].at(-1) || el;

  function goTo(range, el) {
    for (let d = (range?.startContainer.parentElement || el).closest('details'); d && box.contains(d); d = d.parentElement.closest('details')) {
      if (!d.querySelector(':scope > summary').contains(range?.startContainer || null)) d.open = true;
    }
    const wide = range?.startContainer.parentElement.closest('pre, .table-wrap'), rect = () => (range || el).getBoundingClientRect();
    if (wide && wide.scrollWidth > wide.clientWidth) wide.scrollLeft += rect().left - wide.getBoundingClientRect().left - wide.clientWidth / 3;
    const at = rect(), view = box.getBoundingClientRect();
    cancelAnimationFrame(moving);
    if (at.top >= view.top + EDGE && at.bottom <= view.bottom - FOOT) return;
    const by = at.top + at.height / 2 - view.top - view.height / 2;
    if (calm.matches || Math.abs(by) > 2 * view.height) { box.scrollTop += by; return; }
    const began = performance.now();
    let gone = 0; // step by step from where it is: older messages can come in above meanwhile
    const frame = (now) => {
      const part = Math.min(1, Math.max(0, (now - began) / GO_MS)), to = Math.round(by * (1 - (1 - part) ** 4));
      box.scrollTop += to - gone;
      gone = to;
      if (part < 1) moving = requestAnimationFrame(frame);
    };
    moving = requestAnimationFrame(frame);
  }

  chat.hooks((fresh) => {
    if (!isOpen()) return;
    const { items, more } = chat.held();
    if (items !== of) {
      of = items;
      finder.take(items, more);
      if (!same(finder.at, shownAt)) go();
      read();
    }
    mark(fresh);
    paint();
  }, () => { if (isOpen()) look(true); });

  // A question's card or the keyboard makes the chat lower: the place stays in sight, unless the reader went on.
  if (window.ResizeObserver) new ResizeObserver(() => { if (isOpen() && finder.at && same(finder.at, shownAt) && chat.rests()) { aim = finder.at; mark(); } else markSoon(true); }).observe(box);

  function typed(e) {
    if (e.isComposing || wanted(field.value) === finder.want) return; // letters on their way to a Chinese word
    clearTimeout(typing);
    typing = setTimeout(() => { typing = 0; read(); paint(); }, TYPED_MS);
    look();
    mark(false);
  }
  field.addEventListener('input', typed);
  field.addEventListener('compositionend', () => typed({}));
  // The field keeps the keyboard while the arrows are pressed.
  for (const [id, by] of [['find-older', 1], ['find-newer', -1]]) {
    $(id).addEventListener('mousedown', (e) => e.preventDefault());
    $(id).addEventListener('click', () => step(by));
  }
  $('find-done').addEventListener('click', () => close());
  $('find-again').addEventListener('click', () => { failed = false; field.focus(); moved(); });
  bar.addEventListener('keydown', (e) => {
    // The page's letters and numbers, which answer a question too, are not meant here. Enter and Space still press a button.
    if (!e.metaKey && !e.ctrlKey && !e.altKey) e.stopPropagation();
    if (e.isComposing || e.target !== field || e.key !== 'Enter') return;
    e.preventDefault();
    step(e.shiftKey ? -1 : 1);
  });
  for (const el of [bar, $('agent-chat')]) el.addEventListener('keydown', (e) => {
    if (!isOpen() || e.isComposing || e.key !== 'Escape') return;
    e.preventDefault();
    e.stopPropagation(); // elsewhere it stops the voice
    close();
  });

  return {
    open, close,
    /** pane: the agent whose chat is in sight, else nothing. */
    paint(to) {
      if (isOpen() && to !== pane) close({ focus: false });
      if (!isOpen()) return;
      if (state.offline) failed = false;
      else if (!failed && !same(finder.at, shownAt)) go(); // the computer answers again
      paint();
      read();
    },
    /** ⌘F and Ctrl+F are this only while the chat has the keyboard; else the browser's own find opens. */
    key(e, to) {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 'f') return;
      if (!to || !(bar.contains(document.activeElement) || $('agent-chat').contains(document.activeElement))) return;
      e.preventDefault();
      open(to);
    },
  };
}
