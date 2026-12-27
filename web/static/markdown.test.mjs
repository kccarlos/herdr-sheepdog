// Unit tests for shared safe markdown renderer in web/static/markdown.js: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { esc, inline, renderMarkdown } from './markdown.js';

test('esc escapes HTML special characters', () => {
  assert.equal(esc(`<a href="x" title='y'>&`), '&lt;a href=&quot;x&quot; title=&#39;y&#39;&gt;&amp;');
});

test('renderMarkdown renders ## and ### headings as h4 and h5', () => {
  const html = renderMarkdown('## Scope\n\n### Details');
  assert.match(html, /<h4>Scope<\/h4>/);
  assert.match(html, /<h5>Details<\/h5>/);
});

test('renderMarkdown renders bullet and numbered lists', () => {
  const html = renderMarkdown('- alpha\n- **beta**\n\n1. first\n2. `second`');
  assert.match(html, /<ul><li>alpha<\/li><li><strong>beta<\/strong><\/li><\/ul>/);
  assert.match(html, /<ol><li>first<\/li><li><code>second<\/code><\/li><\/ol>/);
});

test('renderMarkdown keeps raw HTML escaped', () => {
  const html = renderMarkdown('<script>alert(1)</script>\n\n- <img src=x onerror=alert(1)>\n- <b>bold</b>');
  assert.ok(!html.includes('<script'), 'raw <script tag must not appear');
  assert.ok(!html.includes('<img'), 'raw <img tag must not appear');
  assert.ok(!html.includes('<b>'), 'raw <b> tag must not appear');
  assert.ok(html.includes('&lt;script&gt;alert(1)&lt;/script&gt;'));
  assert.ok(html.includes('&lt;img src=x onerror=alert(1)&gt;'));
  assert.ok(html.includes('&lt;b&gt;bold&lt;/b&gt;'));
});

test('links reject javascript: URLs and add rel="noopener noreferrer" to https:// links', () => {
  assert.ok(!inline('[x](javascript:alert(1))').includes('<a'));
  assert.ok(!renderMarkdown('[x](javascript:alert(1))').includes('<a'));

  const linkHtml = inline('[docs](https://example.com/a)');
  assert.match(linkHtml, /<a href="https:\/\/example\.com\/a"[^>]*rel="noopener noreferrer"[^>]*>docs<\/a>/);
  assert.match(
    renderMarkdown('See [docs](https://example.com/a).'),
    /<a href="https:\/\/example\.com\/a"[^>]*rel="noopener noreferrer"[^>]*>docs<\/a>/,
  );
});

/** What renderMarkdown makes of each text, from a process of its own: a loop
 * that never ends fails the test instead of holding up the run. */
function rendered(texts) {
  const js = "import { renderMarkdown } from '" + new URL('./markdown.js', import.meta.url) + "'; let s = ''; for await (const c of process.stdin) s += c; process.stdout.write(JSON.stringify((0, eval)(s).map((x) => renderMarkdown(x))));";
  return JSON.parse(execFileSync(process.execPath, ['--max-old-space-size=512', '--input-type=module', '-e', js], { input: texts, timeout: 20000, maxBuffer: 1 << 26, stdio: ['pipe', 'pipe', 'ignore'] }));
}

test('every kind of line ends, wherever it stands, and none of its words are lost', () => {
  const starts = ['', ' ', '   ', '    ', '\t', '\u{a0}'];
  const marks = ['# ', '#### ', '##### ', '#', '- ', '* ', '1. ', '1) ', '> ', '>', '| ', '--- ', '**', ''];
  const texts = starts.flatMap((s) => marks.flatMap((m) => ['\n', '\n\n', '\r', '\r\n', '\u{2028}', '\u{2029}'].flatMap((end) => [s + m + 'one' + end + 'two', 'zero' + end + s + m + 'one' + end + s + m + 'two'])));
  rendered(JSON.stringify(texts)).forEach((html, i) => {
    assert.ok(html.includes('one') && html.includes('two') && html.includes('zero') === texts[i].startsWith('zero'), JSON.stringify([texts[i], html]));
  });
});

test('an indented shell comment is text, a slightly indented heading is a heading', () => {
  assert.deepEqual(rendered(JSON.stringify(['1. Run\n\n    # install\n    npm i', 'text\n   ## Scope'])), ['<ol><li>Run</li></ol>\n<p>    # install     npm i</p>', '<p>text</p>\n<h4>Scope</h4>']);
});

test('long lines take no longer than their length', () => {
  for (const long of ["'['.repeat(n)", "'[a](https://x'.repeat(n / 13)", "'a|b\\n' + ' '.repeat(n) + 'x'"]) assert.equal(rendered('const n = 1e6; [' + long + ']').length, 1, long);
});

test('a rule under a table header may have pipes at its ends or not', () => {
  for (const rule of ['|---|---|', '--|--', ' | :-- | --: | ', '| -- | -- ']) assert.match(renderMarkdown('a|b\n' + rule + '\nc|d'), /<th>a<\/th><th>b<\/th>.*<td>c<\/td><td>d<\/td>/);
  assert.doesNotMatch(renderMarkdown('a|b\n|--|x'), /<table>/);
});

test('a quote keeps its paragraphs, its inline marks and what stands in it', () => {
  assert.equal(renderMarkdown('He said:\n> one **bold**\n>\n> two `x`\n> - item\n>> inner\n\nafter'),
    '<p>He said:</p>\n<blockquote><p>one <strong>bold</strong></p>\n<p>two <code>x</code></p>\n<ul><li>item</li></ul>\n<blockquote><p>inner</p></blockquote></blockquote>\n<p>after</p>');
  assert.equal(renderMarkdown('> <img src=x>'), '<blockquote><p>&lt;img src=x&gt;</p></blockquote>');
});

test('thousands of quotes in each other do not use up the stack', () => {
  assert.match(renderMarkdown('>'.repeat(50000) + 'end'), /&gt;end<\/p>(<\/blockquote>){5}$/);
});

test('a rule is drawn, and what only looks like one is not', () => {
  const hr = '<hr aria-hidden="true">';
  for (const rule of ['---', '***', '___', '- - -', '* * *', '  -----  ']) assert.equal(renderMarkdown('a\n\n' + rule + '\n\nb'), '<p>a</p>\n' + hr + '\n<p>b</p>', rule);
  assert.equal(renderMarkdown('a\n***\nb'), '<p>a</p>\n' + hr + '\n<p>b</p>');
  assert.equal(renderMarkdown('- a\n* * *\n- b'), '<ul><li>a</li></ul>\n' + hr + '\n<ul><li>b</li></ul>');
  for (const not of ['a|b\n---|---\n1|2', '| a |\n|---|\n| 1 |', '```yaml\n---\nname: x\n---\n```', 'Title\n---', '--', '**bold**', '--- a']) assert.doesNotMatch(renderMarkdown(not), /<hr/, not);
});
