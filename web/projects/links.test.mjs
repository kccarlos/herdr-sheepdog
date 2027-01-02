import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { renderMarkdown } from '../static/markdown.js';
import { linkNames, nameSign } from './links.js';

const { names } = JSON.parse(readFileSync(new URL('../../internal/projects/testdata/links.json', import.meta.url), 'utf8'));
const how = { id: 'p3k9', item: '7.0', signs: () => ['<svg></svg>', 'done'] };
const link = (text, runs, more) => linkNames(renderMarkdown(text), runs, { ...how, ...more });
const CHARS = { '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&amp;': '&' };
const TAGS = /<\/?[a-z][a-z0-9]*(?:"[^"]*"|[^">])*>/gi;
const said = (html) => html.replace(TAGS, '').replace(/&(?:lt|gt|quot|#39|amp);/g, (e) => CHARS[e]);
const one = (s) => s.replace(/\s+/g, ' ');
const A = /<a class="tl"[^>]* data-run="([^"]*)"[^>]*>([^]*?)<\/a>/g;
/** The links as links.json has them: each with the words around it in its block. */
const linksIn = (html) => html.split(/<\/?(?:p|h\d|ul|ol|li|blockquote|div|table|thead|tbody|tr|th|td|pre|hr)\b[^>]*>/).flatMap((block) => [...block.matchAll(A)].map((m) => ({
  run: m[1], before: one(said(block.slice(0, m.index))), text: one(said(m[2])), after: one(said(block.slice(m.index + m[0].length))) })));

for (const c of names) test('names of threads, as the app has them: ' + c.name, () => {
  assert.deepEqual(linksIn(link(c.text, c.runs)), c.links.map((l) => ({ ...l, text: one(l.text) })));
});

test('a link has its own key in each message, leads to the thread and says its state', () => {
  const got = link('See New header & co.', [{ id: 't3', title: 'New header', status: 'waiting' }], { signs: undefined });
  assert.match(got, /^<p>See <a class="tl" href="#p3k9\/t3" data-k="tl-7\.0-t3" data-run="t3" aria-label="New header, needs you"><span class="tl-first"><svg class="sign s-needs_you"[^]*<\/svg>New<\/span> header<\/a> &amp; co\.<\/p>$/);
  // A long name without spaces is not one piece that cannot break.
  assert.match(link('把联系页翻译成中文', [{ id: 't4', title: '把联系页翻译成中文' }]), /<svg><\/svg>把<\/span>联系页翻译成中文<\/a>/);
});

test('the sign of a name never turns, and every state has its word', () => {
  const word = (run) => { const [svg, say] = nameSign(run); assert.doesNotMatch(svg, /turns/); return say; };
  const at = '2027-01-02T10:00:00Z';
  assert.deepEqual(['starting', 'working', 'waiting', 'asked', 'blocked', 'silent', 'failed', 'stopped', 'returned', 'closed', 'new one'].map((status) => word({ status })),
    ['starting', 'working', 'needs you', 'waits for the lead', 'waits for the lead', 'quiet, no result', 'stopped with an error', 'stopped', 'returned', 'closed', 'new one']);
  assert.deepEqual([word({ status: 'returned', checked: { at } }), word({ status: 'closed', checked: { at } }), word({ status: 'closed', result: { at } })], ['done', 'done', 'returned']);
});

test('only the names change: without the links it is the same HTML', () => {
  const bare = (html) => html.replace(/<a class="tl"[^>]*><span class="tl-first"><svg><\/svg>([^]*?)<\/span>([^]*?)<\/a>/g, '$1$2');
  const more = ['a &amp; b &lt;New header&gt;', 'two  spaces\tand New header', '**bold *New** header* [x **y](https://e.example/a) New header**', '[New header](https://e.example/**b**) and New header', '> - New header\n> ```js\n> New header', '']
    .map((text) => ({ text, runs: [{ id: 't3', title: 'New header' }] }));
  for (const c of [...names, ...more]) {
    if (/\bt\d+\W*[:"“「]/.test(c.text)) continue; // the number goes into the link
    assert.equal(bare(link(c.text, c.runs)), renderMarkdown(c.text), c.name);
  }
  // Words that look like a character's name are not that character.
  assert.equal(linksIn(link('Shop &amp; map is done.', [{ id: 't3', title: 'Shop & map' }])).length, 0);
});

test('nothing an agent wrote becomes markup: titles, ids and words', () => {
  const evil = ['<img src=x onerror=alert(1)>', '"><script>alert(1)</script> x', "' onclick='alert(1) x", '</a><b>x y</b>', '&lt;b&gt; x y', '&quot; onfocus=alert(1) x', '$& $1 $` x', 'javascript:alert(1) x y', '\0 a b', '\u202e a b', '<!-- x y'];
  const runs = evil.flatMap((title, i) => [{ id: 't' + i, title }, { id: title, title: title + ' again' }]);
  const text = evil.map((t) => `${t} and ${t} again, "${t}"`).join('\n\n') + '\n\n' + evil.map((t) => `- **${t}**\n- [${t}](https://e.example/${t})\n- t1 "${t}"`).join('\n');
  const got = link(text, runs, { id: evil[1], item: evil[1] });
  assert.ok((got.match(/class="tl"/g) || []).length > 15);
  for (const [tag] of got.replace(/<svg><\/svg>/g, '').matchAll(/<[^]*?>/g)) assert.match(tag, /^<\/?(p|ul|li|strong|em|code|a|span)( [\w-]+="[^"<>]*")*>$/);
  for (const [, href] of got.matchAll(/ href="([^"]*)"/g)) assert.match(href, /^(#|https:\/\/e\.example\/)/);
  // HTML that is not from renderMarkdown is left as it is.
  assert.equal(linkNames('New header < 3', [{ id: 't3', title: 'New header' }], how), 'New header < 3');
});

// Catches: a search that starts again at each letter or for each title, which takes seconds. Not in
// milliseconds on the wall, which a busy machine takes more of: in time of the processor, and how it
// grows. Four runs over a quarter of the words take as long as one over all of them, where a search that
// starts again needs a quarter of it; with a quarter of the threads a run is hardly shorter.
test('the time grows with the words and not with the threads, also when they are made to be slow', () => {
  const fill = (s) => s.repeat(Math.ceil(100 * 1024 / Buffer.byteLength(s)));
  const many = (title) => Array.from({ length: 200 }, (_, i) => ({ id: 't' + i, title: title(i) }));
  const cases = [
    ['words', fill('The lead writes about Check page 7 and **Check** page 12, `code` and Check pages.\n\n'), many((i) => 'Check page ' + i)],
    ['one line of names', fill('Check page 1 '), many((i) => 'Check page ' + '1 '.repeat(i % 30) + i)],
    ['no borders', fill('aa '), many((i) => 'a a' + 'a a'.repeat(i % 25) + ' a'.repeat(i >> 5))],
    ['Chinese', fill('哈'), many((i) => '哈'.repeat(6 + (i % 74)))],
    ['quotes', fill('t1 "a" '), many((i) => 'a" t1 "'.repeat(i % 11) + 'a')],
    ['characters', fill('& < '), many((i) => '& < '.repeat(1 + (i % 19)) + 'a b')],
    ['marks', fill('e\u0301'), many((i) => 'e\u0301 e' + i)],
  ];
  const spent = () => { const { user, system } = (process.threadCpuUsage || process.cpuUsage).call(process); return (user + system) / 1000; };
  /** How much longer b takes than `times` runs of a: in turn, until both are far longer than the steps of that clock. */
  const growth = (a, b, times) => {
    const sum = [0, 0], run = ([html, runs], n, count) => { const at = spent(); for (let i = 0; i < count; i++) linkNames(html, runs, how); sum[n] += spent() - at; };
    for (const [n, one] of [a, b].entries()) { // the short one first: not minutes for the rest when one run takes seconds; it is 30 ms at most
      run(one, n, 1);
      assert.ok(sum[n] < 1000, `one run takes ${Math.round(sum[n])} ms`);
    }
    run(a, 0, 8 * times); // warm
    run(b, 1, 8);
    sum.fill(0);
    while (sum[1] < 120) { run(a, 0, 4 * times); run(b, 1, 4); }
    if (process.env.SHOW_MS) console.log(sum.map((ms) => ms.toFixed(0)).join(' > '), (sum[1] / sum[0]).toFixed(2));
    return sum[1] / sum[0];
  };
  for (const [name, text, runs] of cases) {
    const all = renderMarkdown(text), words = growth([renderMarkdown(text.slice(0, text.length / 4)), runs], [all, runs], 4);
    assert.ok(words < 2.2, `${name}: ${words.toFixed(1)} times as long as the same words in four parts`);
    if (name !== 'words') continue;
    const threads = growth([all, runs.slice(0, 50)], [all, runs], 1);
    assert.ok(threads < 2.2, `${name}: ${threads.toFixed(1)} times as long with four times the threads`);
  }
});
