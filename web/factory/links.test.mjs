import { test } from 'node:test';
import assert from 'node:assert/strict';

// Catches: a browser nobody paired that asks every few seconds for as long as the page is open.
test('without a pairing the sign is asked for less and less, and after it as usual', async (t) => {
  const link = { dataset: {}, textContent: 'Projects', innerHTML: '', hidden: true, setAttribute() {}, removeAttribute() {} };
  let next, wait, status = 401;
  const stand = { document: { hidden: false, getElementById: () => link }, localStorage: { getItem: () => null }, setTimeout: (f, ms) => { [next, wait] = [f, ms]; },
    fetch: async (url) => ({ ok: url === '/api/hello' || status === 200, status, json: async () => (url === '/api/hello' ? { features: ['projects'] } : { projects: [] }) }) };
  const before = Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  t.after(() => before.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k])));
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  await import('./links.js');
  const settle = () => new Promise((r) => { setImmediate(r); });
  await settle();
  const waits = [wait];
  const again = async () => { await next(); waits.push(wait); };
  for (let i = 0; i < 7; i++) await again();
  status = 200;
  await again();
  status = 401;
  await again();
  assert.deepEqual(waits.map((ms) => ms / 1000), [5, 10, 20, 40, 80, 160, 300, 300, 30, 5]);
});
