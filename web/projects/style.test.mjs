// The page loads /voice's stylesheets before its own, so a class both use is one
// class. `sr` once hid every row of a card that way, and no other test saw it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
/** The selectors of a stylesheet, each alone. */
function selectors(css) {
  const out = [];
  for (const [, list] of css.replace(/\/\*[^]*?\*\//g, '').matchAll(/([^{};]+)\{/g)) {
    if (!list.trim().startsWith('@')) out.push(...list.split(/,(?![^(]*\))/).map((s) => s.trim()));
  }
  return out;
}
const others = [...read('./index.html').matchAll(/<link rel="stylesheet" href="([^"]+)"/g)].map((m) => m[1]).filter((href) => href !== '/projects/style.css');
/** The classes that another stylesheet styles wherever they stand. */
const taken = new Set(others.flatMap((href) => selectors(read('..' + href))).map((s) => /^\.([\w-]+)(::?[\w-]+(\([^)]*\))?)*$/.exec(s)?.[1]).filter(Boolean));

// Looked at, but for the one span that is hidden on purpose: here they are meant to look as on /voice, or style.css sets what differs.
const SHARED = new Set('bad card-body cut day diff edit-full field file folder grow ib it logo me menu mono more mu o opts pg q s-checked s-failed scroll sign slash sm top two warn words'.split(' '));

test('no class of this page is one that another of its stylesheets styles by chance', () => {
  for (const cls of ['sr', 'live', 'cut']) assert.ok(taken.has(cls), cls + ' is not found: this test sees nothing');
  const own = selectors(read('./style.css')).flatMap((s) => [...s.matchAll(/\.([a-zA-Z][\w-]*)/g)].map((m) => m[1]));
  const drawn = readdirSync(new URL('.', import.meta.url)).filter((f) => /^\w+\.js$/.test(f)).flatMap((f) => [...read('./' + f).replaceAll('<span class="sr">', '').matchAll(/class="((?:\$\{(?:[^{}]|\{[^{}]*\})*\}|[^"$])*)/g)].flatMap((m) => m[1].replace(/\$\{(?:[^{}]|\{[^{}]*\})*\}/g, ' ').split(/\s+/)));
  assert.ok(own.length > 300 && drawn.length > 100);
  const found = [...new Set([...own, ...drawn])].filter((c) => taken.has(c));
  assert.deepEqual(found.filter((c) => !SHARED.has(c)), [], 'take another name, or add it to SHARED when it is meant');
  assert.deepEqual([...SHARED].filter((c) => !found.includes(c)), [], 'not shared any more');
});

test('with large text in a narrow window names take the whole line, and the focus has room', () => {
  const css = read('./style.css'), large = css.slice(css.lastIndexOf('@container (max-width: 15rem)'));
  assert.match(large, /\.lr b \{[^}]*white-space: normal/);
  assert.match(large, /\.where \.folder \{ flex: 1 0 100%/);
  assert.match(css, /^\.sb \{[^}]*padding: 11px 12px 11px 6px/m);
  assert.match(css, /^\.s-starting \.track \{ stroke: var\(--muted\)/m);
  assert.match(css, /^\.begin h2 \{ color: var\(--fg\)/m);
});

// Catches: a row whose focus is one line under it, as the box of the list cuts the rest.
test('the ring of the focus is inside a row, wherever the box around the rows cuts', () => {
  const css = read('./style.css');
  for (const [box, row] of [['#heads > .rows', '.prow'], ['.sg', '.sb'], ['#tag-list:not([hidden])', '#tag-list .file']]) {
    assert.ok(css.split('\n').some((l) => l.startsWith(box + ' {') && l.includes('overflow: hidden')), box + ' does not cut any more');
    const rule = css.split('\n').find((l) => l.split('{')[0].split(',').some((s) => s.trim() === row + ':focus-visible'));
    assert.match(rule || '', /outline-offset: -\dpx/, row);
  }
});

// Catches: a long text that pushes Send out of a low window.
test('the field of a thread grows only as far as a low window allows', () => {
  assert.match(read('./style.css'), /^#thread-words \{ max-height: clamp\(44px, \d+cqh, [\d.]+rem\)/m);
});
