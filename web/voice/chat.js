// The Chat tab of an agent in the /voice app: its conversation, read from the
// agent's own session record (GET /api/agents/{pane_id}/chat). Read only: words
// go out through the field, as on the other tabs. What an agent wrote becomes
// HTML only through esc and renderMarkdown.

import { esc, renderMarkdown } from '../static/markdown.js';
import { diffHTML } from './files.js';
import { clock, dayOf, nameOf, workingFor } from './model.js';
import { icon, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const READ_MS = 15000;
const FAST_MS = 1500, SLOW_MS = 4000, LONGEST_MS = 30000; // between two reads; the last after errors
const SENT_MS = 60000; // so long sent words wait for the record to have them, while the agent rests
const MOST = 600, KEPT = 400; // of a day-long conversation only the newest stay, while its end shows
const LOST = 2; // so many first reads without an answer, and there is no chat to show
const TRIES = 3; // for a picture the computer did not answer for
const RUNNING = 150; // a running step further up is not waited for
const PAUSE_MS = 30 * 60000; // after so long a silence the time is shown
const LONG = 1000, LINES = 14, PEEK = 400, PEEK_LINES = 6; // of the user's words
const CUT = 40; // a longer title may not fit its row
const NEAR = 60, TOP = 200; // px: still at the end; earlier messages are read
const SWIPE = 50; // px: so far sideways, and the next picture is wanted
const SAID = 300; // so much of a new message a screen reader is told

export const WHAT = { run: 'Run', read: 'Read', edit: 'Edit', search: 'Search', web: 'Web', agent: 'Agent', ask: 'Question' };
const LONGER = '<p class="mu sm">It is longer. <span class="in-term">Its terminal has all of it.</span></p>';
const TERMINAL = '<button class="pill2 quiet" data-tab="term">Open its terminal</button>';

const flat = (s) => String(s ?? '').replace(/\s+/g, ' ').trim();
export const text = (s) => String(s ?? '').replace(/\r\n?/g, '\n').trim();
const running = (it) => it.kind === 'tool' && it.tool?.state === 'running';

/** Whether the tab is there. Not known yet: it is, and says itself what is wrong. */
export const chatOffered = (features) => !Array.isArray(features) || features.includes('chat');

/** The line to ask news from: a step that still ran may have ended since. */
export function fromLine(items) {
  return (items.slice(-RUNNING).find(running) || items.at(-1))?.line;
}

/** The conversation after an answer. asked: what was asked for, { from } or { before }. */
export function fold(chat, got, { from, before } = {}) {
  const items = got.items || [], more = Boolean(got.more);
  const context = got.context_used === undefined ? {} : { context: got.context_used }; // without one the last stays
  if (got.reset || (from === undefined && before === undefined)) return { rev: got.rev, items, more, ...context };
  // The rev stays: what is new since then was not in this answer.
  if (before !== undefined) return { ...chat, items: [...items.filter((it) => it.line < before), ...chat.items], more };
  if (got.unchanged) return { ...chat, rev: got.rev };
  return { ...chat, ...context, rev: got.rev, items: [...chat.items.filter((it) => it.line < (got.from ?? from)), ...items] };
}

/** The conversation without its oldest items when there are many. A line stays whole: before names lines. */
export function trimmed(chat) {
  if (chat.items.length <= MOST) return chat;
  const { line } = chat.items.at(-KEPT);
  return { ...chat, items: chat.items.filter((it) => it.line >= line), more: true };
}

/** Up to where to read to show the line: its page and the one after it. marks: lines that pages
 * begin at; first: where what the chat holds begins. */
export function endFor(line, marks, first) {
  const after = [...new Set(marks)].filter((m) => m > line && m < first).sort((a, b) => a - b);
  return after[1] ?? first;
}

/** Whether the record's words are these, with a secret in them masked. */
function masked(has, words) {
  const parts = has.split('[REDACTED]');
  if (parts.length < 2 || !words.startsWith(parts[0]) || !words.endsWith(parts.at(-1))) return false;
  let at = 0;
  return parts.every((part) => { const i = words.indexOf(part, at); at = i + part.length; return i >= 0; });
}

/** The sent words that the record does not have yet. The same words said twice need two messages.
 * rested: since when the agent does not work; while it does, words can wait in its queue. */
export function stillSent(sent, items, now = Date.now(), rested = 0) {
  const taken = new Map(); // by words: the line that had them
  return sent.map((s) => {
    const words = flat(s.text), after = Math.max(s.after, taken.get(words) ?? -1);
    const it = items.find((it) => {
      if (it.kind !== 'user' || it.line <= after) return false;
      const has = flat(it.text);
      const start = it.cut && has.replace(/…$/, '').trim();
      return has.includes(words) || Boolean(start && words.startsWith(start)) || masked(has, words);
    });
    if (it) taken.set(words, it.line);
    return !it && now - Math.max(s.at, rested) < SENT_MS && (after > s.after ? { ...s, after } : s);
  }).filter(Boolean);
}

/** The words without the lines that are only the path of a picture shown under them. */
export function withoutPictures(words, names) {
  if (!names.length) return words;
  let code = false;
  return words.split('\n').filter((line) => {
    const l = line.trim();
    if (l.startsWith('```')) code = !code;
    if (code || l.length > LONG) return true;
    let path = /^!\[[^\]]*\]\((.+)\)$/.exec(l)?.[1];
    path = path ? path.replace(/\s"[^"]*"$/, '').replace(/^<|>$/g, '') : /^(`?)([^\s`]+)\1$/.exec(l)?.[2];
    if (!path || path.includes('](') || /^(?!file:)\w+:\/\//i.test(path)) return true;
    const name = path.split(/[\\/]/).at(-1);
    return !names.some((n) => n === name || encodeURIComponent(n) === name || encodeURI(n) === name);
  }).join('\n').trim();
}

const picturesHTML = (images, { src = '', lost = new Map() }) => images.map(({ ref, name }) => (lost.has(ref) ? '<p class="mu sm">' + esc(lost.get(ref)) + '</p>'
  : '<button class="picture" data-chat="picture" data-ref="' + esc(ref) + '" aria-label="Open ' + esc(name || 'the picture') + '"><img loading="lazy" alt="' + esc(name || 'Picture') + '" src="' + esc(src + encodeURIComponent(ref)) + '"></button>')).join('');

/** What a reply's inline code names as a file, without its line; or nothing. The computer says whether it is one. */
export function pathIn(words) {
  const path = String(words).replace(/(:\d+(:\d+)?|#L\d+(-L?\d+)?)$/, '');
  return path.length <= 300 && /[\p{L}\p{N}]/u.test(path) && !/\s|:\/\//.test(path) ? path : '';
}

/** One item as HTML. src: the address of its pictures up to the ref; lost: by ref, why one is not shown;
 * bare: its pictures are drawn elsewhere; words: { html, of } for an agent's prose: html(made, it) is
 * what stands there in place of the HTML made from it, of a string that says what that depends on. */
export function itemHTML(it, { src = '', lost = new Map(), bare = false, words: prose } = {}) {
  const images = it.images || [];
  const pictures = bare ? '' : picturesHTML(images, { src, lost });
  const words = withoutPictures(text(it.text), images.filter((i) => !lost.has(i.ref) && i.name).map((i) => i.name));
  if (it.kind === 'user') return (words && userHTML(words, it.cut)) + pictures;
  if (it.kind === 'assistant') return (words && '<div class="card-body words">' + (prose ? prose.html(renderMarkdown(words), it) : renderMarkdown(words)) + '</div>') + (it.cut ? LONGER : '') + pictures;
  if (it.kind === 'thinking') return step('Thinking', '', '', '<p class="plain mu">' + esc(words) + '</p>' + (it.cut ? LONGER : ''));
  if (it.kind === 'tool') return toolHTML(it.tool || {}) + pictures;
  return '<p class="day">' + esc(words) + '</p>' + pictures;
}

function userHTML(words, cut) {
  const lines = words.split('\n');
  const say = (inside) => '<div class="me"><span class="sr">You: </span>' + inside + (cut ? LONGER : '') + '</div>';
  if (words.length <= LONG && lines.length <= LINES) return say('<p class="plain">' + esc(words) + '</p>');
  const start = lines.slice(0, PEEK_LINES).join('\n').slice(0, PEEK).replace(/[\ud800-\udbff]$/, '');
  return say('<details class="long" data-d="o"><summary data-f="o"><span class="peek plain">' + esc(start) + '…</span><span class="more peek">Show more</span><span class="more less">Show less</span></summary><p class="plain">' + esc(words) + '</p></details>');
}

/** A row that opens, or a plain one when there is nothing inside. */
function step(what, title, state, inside) {
  const head = '<span class="grow cut"><b>' + esc(what) + '</b>' + (title && ' <span class="mono">' + esc(title) + '</span>') + '</span>' + state;
  return inside ? '<details class="step" data-d="o"><summary data-f="o">' + head + icon('chev') + '</summary>' + inside + '</details>' : '<p class="step">' + head + '</p>';
}

function toolHTML(tool) {
  const input = text(tool.input), output = text(tool.output), title = flat(tool.title), whole = input || title;
  const state = tool.state === 'running' ? '<span class="sm now">Running</span>' : tool.state === 'failed' ? '<span class="sm bad">Failed</span>' : '';
  return step(WHAT[tool.what] || tool.name || 'Tool', title, state,
    (input && tool.what === 'edit' ? '<pre class="diff">' + diffHTML(input, true) + '</pre>' : whole !== title || title.length > CUT ? '<pre>' + esc(whole) + '</pre>' : '')
    + (output && '<pre><span class="sr">Output: </span>' + esc(output) + '</pre>'));
}

/** What is on the page, from top to bottom: rows of { key, cls, of, html }, or
 * { key, head, rows } for steps in a row that fold. of: what the HTML is made
 * from, null when that alone does not say it. was: the rows before. An item
 * with its own html (and cls) is drawn as that. words: as itemHTML has it. calm: the time shows only when
 * the day is another one. */
export function chatRows({ items, more, sent = [], working, since, trouble }, { was = [], now = Date.now(), calm = false, ...how } = {}) {
  const rows = [], runs = new Map();
  for (const r of was) for (const inside of r.rows || []) runs.set(inside.key, r.key);
  const fixed = (key, cls, html) => rows.push({ key, cls, of: html, html: () => html });
  // An agent's prose is drawn again only for what is in this one string: an object would be new with each read.
  const proseOf = (it) => JSON.stringify([how.words.of, Boolean(it.cut), (it.images || []).map((i) => [i.ref, i.name, how.lost?.get(i.ref)])]) + it.text;
  const of = (it) => (how.words && it.kind === 'assistant' ? proseOf(it) : it.images?.some((i) => how.lost?.has(i.ref)) ? null : it);
  const row = (it, bare) => (it.html ? { key: 'i' + it.id, cls: it.cls, of: it.html, html: () => it.html } : { key: 'i' + it.id, cls: it.kind, of: of(it), html: () => itemHTML(it, { ...how, bare }) });
  const timed = (at, last) => (calm ? dayOf(at, now) !== dayOf(last || now, now) : !last || at - last > PAUSE_MS || dayOf(at, now) !== dayOf(last, now));
  // A step's pictures are a row of their own: it stays in sight, and as it is, when the step folds.
  const under = (it) => (it.images?.length ? [{ key: 'p' + it.id, cls: 'pics', of: of(it), html: () => picturesHTML(it.images, how) }] : []);
  const both = (it) => [row(it, true), ...under(it)];
  const shows = items.filter((it) => it.html || (it.kind === 'tool' ? it.tool : text(it.text) || it.images?.length)); // a thought can be kept secret
  if (more) fixed('more', 'mid', '<button class="pill2 quiet" data-chat="older">Show earlier</button>');
  let last = 0; // when the item before was
  for (let i = 0; i < shows.length; i++) {
    const it = shows[i], at = Date.parse(it.at);
    if (at > 0) {
      if (timed(at, last)) fixed('t' + it.id, 'mid', '<p class="day">' + esc(dayOf(at, now) + ', ' + clock(at)) + '</p>');
      last = at;
    }
    if (it.kind !== 'tool' && it.kind !== 'thinking') { rows.push(row(it)); continue; }
    const run = [it];
    while (/^(tool|thinking)$/.test(shows[i + 1]?.kind)) run.push(shows[++i]);
    last = Date.parse(run.findLast((x) => x.at)?.at) || last;
    const over = run.filter((x) => !running(x)), steps = over.filter((x) => x.kind === 'tool');
    if (steps.length > 1) {
      const inside = over.map((x) => row(x, true)), failed = steps.filter((x) => x.tool.state === 'failed').length;
      const known = inside.map((r) => runs.get(r.key)).find(Boolean); // earlier steps can come in above
      rows.push({ key: known || 'r' + over[0].id, cls: 'run', rows: inside,
        head: '<span class="grow cut"><b>' + steps.length + ' steps</b> <span class="mono">' + esc(flat(steps.at(-1).tool.title)) + '</span></span>' + (failed ? '<span class="sm bad">' + failed + ' failed</span>' : '') + icon('chev') });
      rows.push(...run.flatMap((x) => (running(x) ? both(x) : under(x))));
    } else rows.push(...[...over, ...run.filter(running)].flatMap(both));
  }
  for (const s of sent) fixed('s' + s.id, 'user sent', userHTML(text(s.text)) + '<p class="mu sm">' + (s.went ? 'Sent' : 'Sending') + '</p>');
  if (trouble) fixed('trouble', shows.length || sent.length ? 'mid' : 'hero mu', '<p class="sm mu">' + esc(trouble) + '</p>' + (shows.length ? '' : TERMINAL));
  else if (!shows.length && !sent.length && !working) fixed('none', 'hero mu', '<p>Nothing was said in this conversation yet.</p>' + TERMINAL);
  if (working) fixed('work', '', '<p class="ev">' + icon('work', 'spin') + workingFor(since, now) + '</p>');
  return rows;
}

const NONE = { rev: '', items: [], more: false };
const agentAt = (pane) => '/api/agents/' + encodeURIComponent(pane);

/** base: the address of a conversation by its id; folder: the agent in whose folder
 * the files are that it names; draw: makes the rows, also of what is beside the
 * conversation (around, compared as it is; false while there is nothing yet). */
export function createChat({ state, authedFetch, tell, changed, base: baseOf = (id) => agentAt(id) + '/chat', folder = (id) => id, fileAt = (pane) => 'agent/' + encodeURIComponent(pane), draw = chatRows, around = () => false }) {
  const box = $('agent-chat-rows');
  let pane = '', name = '';
  let chat = NONE, sent = [], no = 0;
  let known = false; // it was read once
  let trouble = '', fails = 0, refused = false; // refused: the computer said why it has none
  let on = false, working = false, rested = 0; // in sight; the agent works, or since when it does not
  let soon = false; // it is read now, not when the time is up
  let reading = null, readAt = 0; // the read under way; when the last one ended
  let older = false; // earlier messages are wanted
  let lost = new Map(), again = new Set(); // by ref: why a picture is not shown; those asked for twice
  let late = new Map(), tries = new Map(); // by ref: pictures the computer did not answer for; how often
  let rows = [], from = []; // what is drawn, and what from
  let drawn = new Map(); // by key: { el, of } and for steps in a row { head, inside }
  let end = true, top = 0, tall = 0; // it shows its end, and stays there; else how far down
  let viewing = null, way = -1; // the ref of the picture open large; which way it was turned to
  let finger = null; // where a swipe over that one began
  let high = 0; // all of it, when it was last looked at
  let born = ''; // the class of a row that comes in at the end, in sight
  let away = null; // a part further up that shows in place of the newest: { items, more, till }, till: the line it ends before
  let marks = []; // lines that pages begin at, so that the way down from there can be read
  let held = false; // someone was taken to a place here: news does not move them
  let age = 0; // one more when its lines mean something else
  let widening = false; // away is being read further
  let ways = 0; // one more with each way to a place: only the last one counts
  let drawnFor = () => {}, begun = () => {}; // find.js: the rows are drawn; the record is another one

  let found = new Map(); // by the words that name a file: its path from the agent's folder
  let looked = new WeakSet(); // the code in the replies that was asked about

  const base = () => baseOf(pane);
  const src = () => base() + '/image?ref=';

  function open(to) {
    if (to === pane) return;
    pane = to;
    chat = NONE;
    [sent, rows, from, lost, again, drawn] = [[], [], [], new Map(), new Set(), new Map()];
    [late, tries, viewing] = [new Map(), new Map(), null];
    [found, looked] = [new Map(), new WeakSet()];
    arrows();
    [known, trouble, fails, refused, reading, readAt, older, end, top, rested] = [false, '', 0, false, null, 0, false, true, 0, 0];
    renew();
    box.innerHTML = '';
  }

  function renew() {
    age++;
    [away, marks, held, widening] = [null, [], false, false];
  }

  /** The record is another one: its lines are others now. */
  function restart() {
    sent = sent.map((s) => ({ ...s, after: -1 }));
    end = true;
    viewing = null; // and so are the pictures' refs
    renew();
    begun();
  }

  const mark = (...items) => { for (const it of items) if (it && !marks.includes(it.line)) marks.push(it.line); };

  /** The page before a line, beside what the chat asks for itself. { items, more }, null when it did not
   * come, or { gone } when the chat is another one meanwhile. */
  async function page(before) {
    const of = age;
    let got = null;
    try {
      const r = await authedFetch(base() + '?' + new URLSearchParams({ rev: chat.rev, before }), { cache: 'no-store' }, READ_MS);
      got = r.ok ? await r.json() : null;
    } catch (_) { /* null says it */ }
    if (of !== age) return { gone: true };
    if (!got) return null;
    if (got.reset) {
      reading = null; // what is on its way is about the one before
      readAt = Date.now();
      chat = fold(chat, got, { before });
      restart();
      changed();
      return { gone: true };
    }
    const items = (got.items || []).filter((it) => it.line < before);
    mark({ line: before }, items[0]);
    return { items, more: Boolean(got.more) && items.length > 0 };
  }

  /** Every item from line `low` on to before line `high`, and what its first page has above. */
  async function between(low, high) {
    let items = [], more = true;
    for (let before = high; more && before > low; before = items[0].line) {
      const got = await page(before);
      if (!got || got.gone) return got;
      items = [...got.items, ...items];
      more = got.more;
      if (!got.items.length) break;
    }
    return { items, more };
  }

  const inView = () => (away ? { ...chat, items: away.items, more: away.more } : chat);
  /** The part further up has come down to what the chat holds: they are one again. */
  function join() {
    if (!away || away.till !== chat.items[0]?.line) return;
    chat = { ...chat, items: [...away.items, ...chat.items], more: away.more };
    away = null;
  }

  /** Reads the part further up on: up (-1) or down (1). */
  async function widen(by) {
    if (widening || !away || (by < 0 && !away.more)) return;
    widening = true;
    const was = away, first = chat.items[0].line;
    const high = by < 0 ? was.items[0].line : Math.min(first, ...marks.filter((m) => m > was.till));
    const got = by < 0 ? await page(high) : await between(was.till, high);
    widening = false;
    if (!got || got.gone || away !== was) return;
    away = by < 0 ? { ...was, items: [...got.items, ...was.items], more: got.more }
      : { ...was, items: [...was.items, ...got.items.filter((it) => it.line >= was.till)], till: high };
    join();
    changed();
  }

  /** Makes the chat show this line, and hold still there. False when it could not be read, undefined
   * when it is another chat meanwhile. */
  async function reveal(line) {
    const first = chat.items[0]?.line, mine = ++ways;
    if (line >= first) away = null;
    else if (!away || line < away.items[0].line || line >= away.till) {
      const till = endFor(line, marks, first), got = await between(line, till);
      if (mine !== ways) return undefined;
      if (!got) return false;
      if (got.gone || !got.items.length) return undefined;
      away = { items: got.items, more: got.more, till };
      join();
    }
    [held, end, older] = [true, false, false];
    changed();
    return true;
  }

  async function read() {
    const mine = reading = {}, { items } = chat;
    const asked = !items.length ? {} : older && chat.more ? { before: items[0].line } : { from: fromLine(items) };
    if (asked.before !== undefined) older = false;
    soon = false;
    let got = null, refusal = false, why = (state.host || 'Your computer') + ' did not answer. Trying again.';
    try {
      const r = await authedFetch(base() + (items.length ? '?' + new URLSearchParams({ rev: chat.rev, ...asked }) : ''), { cache: 'no-store' }, READ_MS);
      const body = await r.json().catch(() => null);
      if (r.ok && body) got = body;
      else {
        why = body?.error || 'The conversation could not be read (' + r.status + '). Trying again.';
        refusal = r.status >= 400 && r.status < 500 && r.status !== 401; // 401: the sign-in ran out
      }
    } catch (_) { /* why says it */ }
    if (mine !== reading) return;
    reading = null;
    readAt = Date.now();
    if (!got) {
      fails++;
      refused = refusal;
      trouble = why;
      if (asked.before !== undefined) older = true; // still wanted
      return changed();
    }
    const first = !known || fails; // or what went wrong still shows
    if (fails) { lost.clear(); again.clear(); tries.clear(); } // they may not have come for the same reason
    [fails, trouble] = [0, ''];
    const had = new Set(items.map((it) => it.id));
    chat = fold(chat, got, asked);
    if (got.reset) restart();
    mark(chat.items[0]);
    if (end) chat = trimmed(chat);
    mark(chat.items[0]);
    sent = stillSent(sent, chat.items, readAt, working ? readAt : rested);
    if (known && asked.before === undefined && !got.reset) say(chat.items.filter((it) => it.kind === 'assistant' && !had.has(it.id)));
    if (asked.before !== undefined && !got.reset) tell('Earlier messages shown.');
    known = true;
    if (first || !got.unchanged) changed();
    const wait = late;
    late = new Map();
    for (const [img, ref] of wait) if (wanted(img, ref)) img.src = src() + encodeURIComponent(ref);
  }

  /** Something happened that the record will have, or have a record for at last. */
  function wake() {
    soon = true;
    fails = Math.min(fails, 1);
  }

  const say = (fresh) => { const words = flat(fresh.at(-1)?.text); if (words) tell(name + ': ' + words.slice(0, SAID)); };

  /** Reads it again when it is time; seen: the tab is in front of the user. */
  function tick(seen) {
    if (!seen || !pane) return;
    const now = Date.now();
    if (!working && sent.some((s) => now - Math.max(s.at, rested) >= SENT_MS)) { sent = stillSent(sent, chat.items, now, rested); changed(); }
    const rest = soon ? 0 : fails ? Math.min(SLOW_MS * 2 ** (fails - 1), LONGEST_MS) : older && chat.more ? 0 : working || sent.length ? FAST_MS : SLOW_MS;
    if (!reading && now - readAt >= rest) read();
  }

  /** a: the agent while its chat is the tab that shows, else nothing. */
  function paint(a) {
    const back = !on;
    on = Boolean(a);
    if (!on) return;
    name = nameOf(a);
    const works = a.state === 'working';
    if (works && !working) wake();
    if (working && !works) rested = Date.now();
    working = works;
    const more = around(pane), now = [away || chat, sent, trouble, working, lost.size, known, more, works && workingFor(a.state_since)], { items } = inView();
    const fresh = now.some((x, i) => x !== from[i]) || !from.length;
    if (fresh) {
      const below = box.scrollHeight - box.scrollTop, first = from[0]?.items[0]?.id;
      const above = !end && first !== undefined && items.findIndex((it) => it.id === first) > 0;
      born = end && from[5] ? ' born' : ''; // not when it is read for the first time
      from = now;
      rows = away ? chatRows(inView(), { was: rows, src: src(), lost })
        : known || trouble || sent.length || more ? draw({ ...chat, sent, working, since: a.state_since, trouble, known }, { was: rows, src: src(), lost }, pane)
        : [{ key: 'wait', cls: 'hero mu', of: '', html: () => '<p>Reading the conversation</p>' }];
      const live = new Map(), held = document.activeElement, had = box.contains(held);
      sync(box, rows, live);
      drawn = live;
      arrows();
      files();
      if (had && !box.contains(document.activeElement)) (held.isConnected ? held : box).focus({ preventScroll: true });
      if (above) box.scrollTop = box.scrollHeight - below; // what is being read stays where it is
      if (box.scrollHeight <= box.clientHeight && !held && !away) end = true; // all of it shows
    }
    $('agent-chat-context').textContent = chat.context === undefined ? '' : 'Context ' + chat.context + '% used';
    $('agent-chat-context').hidden = chat.context === undefined;
    if (end) toEnd();
    else if (back) box.scrollTop = top; // Safari forgets it when it hides it
    $('agent-chat-end').hidden = end;
    high = box.scrollHeight;
    drawnFor(fresh);
  }

  /** Makes each file that a reply names in code a button that opens it. Only the
   * computer says which words are files, asked once for those that are new. */
  async function files() {
    const of = pane, ask = new Set();
    let linked = false;
    for (const code of box.querySelectorAll('.words code')) {
      if (code.closest('pre, button, a')) continue;
      const path = pathIn(code.textContent);
      if (found.has(path)) {
        const open = document.createElement('button');
        open.className = 'file-link';
        open.dataset.go = fileAt(folder(pane)) + '/file/' + found.get(path).split('/').map(encodeURIComponent).join('/');
        code.replaceWith(open);
        open.append(code);
        linked = true;
      } else if (path && !looked.has(code)) {
        looked.add(code);
        ask.add(path);
      }
    }
    if (linked) drawnFor(true); // what was marked in them is not any more
    if (!ask.size) return;
    const all = [...ask];
    let news = false;
    for (let i = 0; i < all.length; i += 50) { // as many as one request looks at
      const r = await authedFetch(agentAt(folder(pane)) + '/files?' + new URLSearchParams(all.slice(i, i + 50).map((p) => ['check', p])), { cache: 'no-store' }, READ_MS).catch(() => null);
      const got = r?.ok ? await r.json().catch(() => null) : null;
      if (of !== pane) return;
      for (const [words, path] of Object.entries(got?.found || {})) {
        found.set(words, path);
        news = true;
      }
    }
    if (news) files();
  }

  /** Makes the children of parent these rows. What did not change is not touched
   * or moved: a selection, an open step and a loaded picture stay. */
  function sync(parent, list, live) {
    const keep = new Set(list.map((r) => drawn.get(r.key)?.el));
    let next = parent.firstElementChild;
    for (const r of list) {
      while (next && !keep.has(next)) { const gone = next; next = next.nextElementSibling; gone.remove(); }
      const it = drawn.get(r.key) || make(r);
      live.set(r.key, it);
      if (it.el !== next) {
        if (parent !== box && it.el.querySelector('details[open]')) parent.parentElement.open = true; // it was open outside
        parent.insertBefore(it.el, next);
      }
      if (r.rows) {
        put(it.head, () => r.head);
        sync(it.inside, r.rows, live);
      } else if (r.of === null || it.of !== r.of) {
        it.of = r.of;
        put(it.el, r.html);
      }
      next = it.el.nextElementSibling;
    }
    while (next) { const gone = next; next = next.nextElementSibling; gone.remove(); }
  }

  function make(r) {
    const el = document.createElement(r.rows ? 'details' : 'div');
    el.className = 'it ' + r.cls + born;
    if (!r.rows) return { el };
    const head = document.createElement('summary'), inside = document.createElement('div');
    el.append(head, inside);
    return { el, head, inside };
  }

  const toEnd = () => { box.scrollTop = box.scrollHeight; };

  /** Whether img is still there for this picture: the large one goes on to others. */
  const wanted = (img, ref) => img !== $('chat-picture-img') || ref === viewing;

  /** A picture did not come: why, as the computer says it. img: its copy in the chat, or the large one. */
  async function gone(img, ref, name) {
    const of = pane;
    const r = await authedFetch(img.src, { cache: 'no-store' }, READ_MS).catch(() => null);
    if (of !== pane || !wanted(img, ref)) return;
    if (r?.ok && !again.has(ref)) { // the sign-in had run out, for one
      again.add(ref);
      r.body?.cancel();
      img.src = src() + encodeURIComponent(ref);
      return;
    }
    if (!r && (tries.get(ref) || 0) < TRIES) { // no answer at all: again when it answers
      tries.set(ref, (tries.get(ref) || 0) + 1);
      late.set(img, ref);
      return;
    }
    const body = r && !r.ok ? await r.json().catch(() => ({})) : {};
    if (of !== pane) return;
    const why = body.reason === 'gone' ? name + ' is no longer there.' : body.error ? name + ': ' + body.error : name + ' could not be shown.';
    lost.set(ref, why);
    if (ref === viewing) { // the large one is passed over
      const to = beside(way) || beside(-way);
      if (to) show(to);
      else $('chat-picture-title').textContent = why;
    }
    changed();
  }

  /** The picture before (-1) or after (1) the large one, of those the chat has and that are not lost. */
  function beside(by) {
    const all = inView().items.flatMap((it) => it.images || []);
    let i = all.findIndex((p) => p.ref === viewing);
    if (i < 0) return undefined;
    do i += by; while (all[i] && lost.has(all[i].ref));
    return all[i];
  }

  function arrows() {
    const [before, after] = [beside(-1), beside(1)];
    for (const [id, to] of [['chat-picture-prev', before], ['chat-picture-next', after]]) {
      $(id).hidden = !before && !after;
      $(id).setAttribute('aria-disabled', String(!to)); // not disabled: the keyboard stays on it
    }
    if (before || after) $('chat-picture').dataset.many = ''; // one size, so the buttons stay put
  }

  /** The picture large. at: the address it already has in the chat. */
  function show({ ref, name }, at = src() + encodeURIComponent(ref)) {
    viewing = ref;
    $('chat-picture-title').textContent = $('chat-picture-img').alt = name || 'Picture';
    $('chat-picture-img').src = at;
    arrows();
  }

  function turn(by) {
    const to = beside(by);
    if (!to) return;
    way = by;
    show(to);
  }

  function press(b) {
    if (b.dataset.chat === 'end') { toLatest(); box.focus({ preventScroll: true }); changed(); }
    else if (b.dataset.chat === 'older') { if (away) widen(-1); else [older, end] = [true, false]; }
    else {
      const img = b.querySelector('img');
      delete $('chat-picture').dataset.many;
      show({ ref: b.dataset.ref, name: img.alt }, img.src);
      $('chat-picture').showModal();
    }
  }

  function toLatest() {
    ways++; // a place on its way does not take the reader off again
    [away, held, end] = [null, false, true];
  }

  /** Shows words at once that go to the agent. The call it returns says whether they went. */
  function send(words) {
    const s = { id: ++no, text: words, at: Date.now(), after: chat.items.at(-1)?.line ?? -1 };
    sent = [...sent, s];
    toLatest();
    changed();
    return (went) => { if (went) wake(); sent = sent.flatMap((x) => (x.id !== s.id ? x : went ? { ...x, went } : [])); changed(); };
  }

  box.addEventListener('error', (e) => { if (e.target.tagName === 'IMG') gone(e.target, e.target.closest('button').dataset.ref, e.target.alt); }, true);
  /** Whether the end shows now. */
  function look() {
    const was = end;
    end = !held && !away && box.scrollHeight - box.scrollTop - box.clientHeight < NEAR;
    if (end !== was) $('agent-chat-end').hidden = end;
    high = box.scrollHeight;
  }
  box.addEventListener('load', (e) => {
    const more = box.scrollHeight - high;
    high = box.scrollHeight;
    if (end) return toEnd();
    // A picture above what is being read came in: Safari does not make up for it, others do.
    if (more > 0 && !window.CSS?.supports('overflow-anchor', 'auto') && e.target.getBoundingClientRect().bottom - more <= box.getBoundingClientRect().top) box.scrollTop += more;
  }, true);
  box.addEventListener('toggle', () => { if (on) look(); }, true); // what was opened stays in sight
  box.addEventListener('scroll', () => {
    if (!on || box.clientHeight !== tall) return; // a card or the keyboard made it shorter: not the reader
    top = box.scrollTop;
    look();
    if (away) {
      if (top < TOP) widen(-1);
      if (box.scrollHeight - top - box.clientHeight < TOP) widen(1);
    } else if (!end && top < TOP) older = true;
  });
  // The reader's own hand lets go of the place they were taken to.
  for (const type of ['wheel', 'touchmove', 'pointerdown', 'keydown']) box.addEventListener(type, (e) => { if (type !== 'keydown' || /^(Arrow|Page|Home|End| )/.test(e.key)) held = false; }, { passive: true });
  let begins = 0; // how far down the page it begins
  if (window.ResizeObserver) new ResizeObserver(() => {
    const was = tall, before = begins;
    tall = box.clientHeight;
    if (tall) begins = box.getBoundingClientRect().top - document.body.getBoundingClientRect().top;
    if (on && end) toEnd();
    else if (on && was && tall) box.scrollTop += begins - before; // the bar above it came, went or opened: what is being read stays where it is
  }).observe(box);
  const large = $('chat-picture'), shown = $('chat-picture-img');
  large.addEventListener('close', () => { viewing = null; shown.removeAttribute('src'); });
  shown.addEventListener('error', () => { if (viewing !== null) gone(shown, viewing, shown.alt); });
  $('chat-picture-prev').addEventListener('click', () => turn(-1));
  $('chat-picture-next').addEventListener('click', () => turn(1));
  large.addEventListener('keydown', (e) => {
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (!by || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    e.preventDefault();
    turn(by);
  });
  // A swipe, as in a phone's photos. A second finger pinches, and zoomed in one finger moves the picture.
  large.addEventListener('touchstart', (e) => { finger = e.touches.length === 1 && !(window.visualViewport?.scale > 1.01) ? e.touches[0] : null; }, { passive: true });
  large.addEventListener('touchcancel', () => { finger = null; });
  large.addEventListener('touchend', (e) => {
    if (!finger) return;
    const x = e.changedTouches[0].clientX - finger.clientX, y = e.changedTouches[0].clientY - finger.clientY;
    finger = null;
    if (Math.abs(x) > SWIPE && Math.abs(x) > 1.5 * Math.abs(y)) turn(x > 0 ? -1 : 1);
  });

  /** Whether it was never read and will hardly be: refused, or no answer twice. */
  const none = () => !known && (refused || fails >= LOST);

  /** What find.js needs: what the chat holds, its older pages, a way to a place and to end that, and the rows
   * there. Its first hook is told whether the rows are others. */
  const find = {
    box, page, reveal, known: () => known, held: () => chat, age: () => age, row: (id) => drawn.get('i' + id)?.el, rests: () => held, cancel: () => { ways++; }, item: (id) => inView().items.find((it) => it.id === id),
    hooks(draws, begins) { [drawnFor, begun] = [draws, begins]; },
  };

  return { open, paint, tick, press, send, none, find };
}
