// The names of threads in the lead's words, as links to them. The rules and
// their cases: internal/projects/testdata/links.json and its type in
// types_test.go; the app has the same ones. Pure, so node --test covers it
// (links.test.mjs). The words and the titles are an agent's: what is put in
// comes from the page's own HTML or through esc.

import { esc } from '../static/markdown.js';
import { runSign, threadHref } from './parts.js';

// Chinese, Japanese and Korean, as types_test.go lists it: written without spaces, so a name in it has no borders.
const CJK = '\\u1100-\\u11ff\\u2e80-\\u2fdf\\u3005-\\u3007\\u3021-\\u3029\\u3031-\\u3035\\u3040-\\u30ff\\u3105-\\u312f\\u3131-\\u318e\\u31a0-\\u31bf\\u31f0-\\u31ff\\u3400-\\u4dbf\\u4e00-\\u9fff\\ua960-\\ua97f\\uac00-\\ud7ff\\uf900-\\ufaff\\uff66-\\uffdc\\u{20000}-\\u{3ffff}';
const re = (pattern) => new RegExp(pattern, 'u');
const HAS_CJK = re(`[${CJK}]`), BEGINS = re(`^(?![${CJK}])[\\p{L}\\p{N}]`), ENDS = re(`(?![${CJK}])[\\p{L}\\p{N}]\\p{M}*$`);
const JOINS = re(`^(?![${CJK}])[\\p{L}\\p{N}\\p{M}_-]`), JOINED = re(`(?![${CJK}])[\\p{L}\\p{N}_-]\\p{M}*$`);
// Most letters are ASCII, where a look at a table does.
const ASCII = Uint8Array.from({ length: 128 }, (_, c) => /[\w-]/.test(String.fromCharCode(c)));
const joins = (words, at) => { const c = words.charCodeAt(at); return c < 128 ? ASCII[c] : JOINS.test(words.slice(at, at + 2)); };
const joined = (words, at) => { const c = at ? words.charCodeAt(at - 1) : 0; return c < 128 ? ASCII[c] : JOINED.test(words.slice(Math.max(0, at - 8), at)); };
const FIRST = re(`^(?:[${CJK}]|[^\\s${CJK}]{1,20})\\p{M}*`); // what stays on one line with the sign
const WORD = /[\p{L}\p{N}]/u;
const QUOTES = { '"': '"', '“': '”', '「': '」', '『': '』', '《': '》' };
const NUMBER = /t(\d{1,9})(?:\s?[:：])?\s?$/, NUMBER_COLON = /t(\d{1,9})\s?[:：]\s?$/; // before a quote; before the title itself

const TAG = /<(\/?)([a-z][a-z0-9]*)(?:"[^"]*"|[^">])*>/iy; // an address can have a tag in its quotes
const WITHIN = /^(strong|em|a|code)$/i, CLOSED = /^(a|code|pre)$/i; // tags inside a line; where no name is looked for
const ODD = /&(?:amp|lt|gt|quot|#39);|\s{2,}|[^\S ]/g;
const CHARS = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'" };

/** The words that the HTML of renderMarkdown shows, blocks apart by \0. For each
 * letter: where it is in the HTML (from, to), and in which piece of one style
 * (0: in code or a link). Null for HTML that it does not know. */
function read(html) {
  const size = html.length + 1, from = new Uint32Array(size), to = new Uint32Array(size), piece = new Uint32Array(size);
  const out = [], open = { a: 0, code: 0, pre: 0 };
  let n = 0, pieces = 0;
  const put = (s, at, end, one) => { // one: a single letter for all of it
    out.push(s);
    for (let i = 0; i < s.length; i++, n++) { from[n] = at + i; to[n] = one ? end : at + i + 1; piece[n] = pieces * !(open.a || open.code || open.pre); }
  };
  for (let i = 0; i < html.length;) {
    const tag = html.indexOf('<', i), end = tag < 0 ? html.length : tag;
    if (end > i) {
      pieces++;
      const words = html.slice(i, end);
      let last = 0;
      for (const m of words.matchAll(ODD)) {
        put(words.slice(last, m.index), i + last);
        last = m.index + m[0].length;
        put(CHARS[m[0]] || ' ', i + m.index, i + last, true);
      }
      put(words.slice(last), i + last);
    }
    if (tag < 0) break;
    TAG.lastIndex = tag;
    const m = TAG.exec(html);
    if (!m) return null;
    i = TAG.lastIndex;
    if (CLOSED.test(m[2])) open[m[2].toLowerCase()] += m[1] ? -1 : 1;
    if (!WITHIN.test(m[2])) put('\0', tag, tag, true);
  }
  return { words: out.join(''), from, to, piece };
}

/** The titles that count, the longest first: { run, title, quoted }. quoted: only
 * in quotes. run is null for a title of two threads, which only takes its place. */
function titlesOf(runs) {
  const all = runs.map((run) => ({ run, title: String(run.title ?? '').trim().replace(/\s+/g, ' ') })), times = new Map();
  for (const t of all) { t.key = t.title.toLowerCase(); times.set(t.key, (times.get(t.key) || 0) + 1); }
  return all.map(({ run, title, key }) => {
    const size = [...title].length, letters = [...title.replace(/ /g, '')].length;
    const long = HAS_CJK.test(title) ? letters >= 6 : title.split(' ').filter((w) => WORD.test(w)).length >= 2;
    return { run: times.get(key) > 1 ? null : run, title, size, quoted: !long, right: ENDS.test(title), none: letters < 2 };
  }).filter((t) => !t.none).sort((a, b) => b.size - a.size);
}

/** Where the names stand in the words: [from, to, run, first, last], the title
 * from first to last, and from and to around what the link takes the place of.
 * One way through the words for all titles, which share their first letters in
 * a tree: one way for each title is slow when they begin alike. */
function placesIn({ words, piece }, runs) {
  const titles = titlesOf(runs), tree = new Map(); // by first letter: { n: the title that ends here, c and next: the letter after it, more: others by letter }
  const after = (node, c) => (node.c === c ? node.next : node.more?.get(c));
  titles.forEach(({ title }, n) => {
    let node = tree.get(title.charCodeAt(0));
    if (!node) tree.set(title.charCodeAt(0), node = { n: -1, c: -1, next: null, more: null });
    for (let i = 1; i < title.length; i++) {
      const c = title.charCodeAt(i);
      let to = after(node, c);
      if (!to) {
        to = { n: -1, c: -1, next: null, more: null };
        if (node.c < 0) { node.c = c; node.next = to; } else (node.more ||= new Map()).set(c, to);
      }
      node = to;
    }
    if (node.n < 0) node.n = n;
  });
  const inQuotes = (i, end) => i > 0 && words[end] !== undefined && QUOTES[words[i - 1]] === words[end];
  /** The longest title that stands at i within its borders, shorter than `most`, or -1. */
  const longest = (i, most) => {
    let n = -1;
    for (let node = tree.get(words.charCodeAt(i)), at = i + 1; node && at - i < most && piece[at - 1] === piece[i]; node = after(node, words.charCodeAt(at++))) {
      if (node.n >= 0 && !(titles[node.n].right && joins(words, at)) && (!titles[node.n].quoted || inQuotes(i, at))) n = node.n;
    }
    return n;
  };
  const at = titles.map(() => []), look = (i, most) => { const n = longest(i, most); if (n >= 0) at[n].push(i); };
  for (let i = 0; i < words.length; i++) if (piece[i] && tree.has(words.charCodeAt(i)) && !(BEGINS.test(words.slice(i, i + 2)) && joined(words, i))) look(i, Infinity);

  const taken = new Uint8Array(words.length + 1), found = [];
  titles.forEach(({ run, title }, n) => {
    let linked = !run;
    for (const i of at[n].sort((a, b) => a - b)) {
      const end = i + title.length;
      if (taken[i]) continue;
      if (taken[end - 1]) { look(i, title.length); continue; } // what was taken before is no shorter, so it covers an end
      // "t2" before it: of that thread it goes into the link, of another one there is none.
      const quotes = Number(inQuotes(i, end)), before = words.slice(Math.max(0, i - 24), i - quotes), no = (quotes ? NUMBER : NUMBER_COLON).exec(before);
      const own = no && !joined(before, no.index) ? 't' + no[1] : '';
      let a = i, b = end;
      if (!linked && (!own || own === run.id)) {
        const start = i - quotes - (own && no[0].length), stop = end + quotes;
        if (own && piece[start] === piece[i] && piece[stop - 1] === piece[i] && !taken.subarray(start, i).includes(1)) [a, b] = [start, stop];
        found.push([a, b, run, i, end]);
        linked = true;
      }
      taken.fill(1, a, b);
    }
  });
  return found.sort((a, b) => a[0] - b[0]);
}

const STATES = { starting: 'starting', working: 'working', waiting: 'needs you', asked: 'waits for the lead', blocked: 'waits for the lead', silent: 'quiet, no result', failed: 'stopped with an error', stopped: 'stopped', returned: 'returned' };
/** The sign of a name, which stands still, and the word for it: [svg, word]. */
export const nameSign = (run) => [runSign(run).replace(' turns"', '"'),
  /^(returned|closed)$/.test(run.status) && run.checked ? 'done' : run.status === 'closed' ? (run.result ? 'returned' : 'closed') : STATES[run.status] || String(run.status ?? '')];

/** A message of the lead, as renderMarkdown has it, with the names of threads as
 * links. runs: the threads of the project `id`; item: the id of the message.
 *   <a class="tl" … aria-label="New header, done"><span class="tl-first">sign New</span> header</a>
 * .tl-first needs white-space: nowrap; the gap is the sign's margin, so that the
 * words on the page stay the lead's. A new state changes the sign and the label. */
export function linkNames(html, runs, { id, item, signs = nameSign }) {
  const shown = runs.length ? read(html) : null, places = shown ? placesIn(shown, runs) : [];
  const { words, from, to } = shown || {};
  let out = '', last = 0;
  for (const [a, b, run, first, end] of places) {
    const [sign, state] = signs(run), cut = to[first + FIRST.exec(words.slice(first, end))[0].length - 1];
    out += html.slice(last, from[a]) + `<a class="tl" href="${threadHref(id, run.id)}" data-k="tl-${esc(item)}-${esc(run.id)}" data-run="${esc(run.id)}" aria-label="${esc(words.slice(first, end) + ', ' + state)}">`
      + `<span class="tl-first">${sign}${html.slice(from[first], cut)}</span>${html.slice(cut, to[end - 1])}</a>`;
    last = to[b - 1];
  }
  return out + html.slice(last);
}
