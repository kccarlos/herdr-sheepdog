import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { markOf, showMark } from './mark.js';

const states = JSON.parse(readFileSync(new URL('../../internal/projects/testdata/states.json', import.meta.url), 'utf8'));
const heads = (...names) => names.map((name, i) => ({ ...states.find((c) => c.name === name).head, id: 'p' + i }));

test('the link to the projects says the one thing that matters most', () => {
  const ready = heads('ready with new results');
  assert.deepEqual(markOf(heads('ready', 'a restart', 'a question of the lead')), ['needs_you', 'one needs you']);
  assert.deepEqual(markOf(heads('ready', 'a restart', 'the lead is gone after a restart')), ['pause', '2 wait for you']);
  assert.deepEqual(markOf(ready), ['checked', 'one is new']);
  assert.equal(markOf(ready, { p0: ready[0].ready_at }), null); // opened
  assert.equal(markOf(heads('threads work', 'stopped', 'not started', 'at the usage limit for now')), null);
});

test('the button of the menu that hides the link says what waits for you, and no news', () => {
  const page = readFileSync(new URL('../voice/index.html', import.meta.url), 'utf8');
  assert.match(page, /<details id="menu"[^>]*>\s*<summary class="ib"><span class="sr">More<\/span>(?:(?!<\/summary>)[^])*<span id="menu-mark">/);
  const el = () => ({ dataset: {}, textContent: 'Projects', innerHTML: '', said: {}, setAttribute(k, v) { this.said[k] = v; }, removeAttribute(k) { delete this.said[k]; } });
  const link = el(), corner = el();
  const at = (...names) => { showMark(link, heads(...names), corner); return [/s-\w+/.exec(corner.innerHTML)?.[0], corner.innerHTML.replace(/<[^>]*>/g, '')]; };
  const had = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true });
  assert.deepEqual(at('a restart'), ['s-pause', ', projects: one waits for you']);
  assert.deepEqual(at('a question of the lead', 'a restart'), ['s-needs_you', ', projects: one needs you']);
  assert.deepEqual(at('ready with new results'), [undefined, '']);
  assert.match(link.innerHTML, /s-checked/);
  if (had) Object.defineProperty(globalThis, 'localStorage', had); else delete globalThis.localStorage;
});
