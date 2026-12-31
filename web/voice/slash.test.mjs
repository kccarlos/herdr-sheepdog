import { test } from 'node:test';
import assert from 'node:assert/strict';
import { slashRows } from './slash.js';

const list = [{ name: '/model', about: 'Switch', args: ['opus', 'haiku'] }, { name: '/mcp:Fix' }, { name: '/compact' }];
const fills = (text) => slashRows(list, text).map((r) => r.fill);

// Catches: the list over ordinary words or a path, a filter that does not
// follow the letters, and a choice that stays after it was made.
test('what is offered follows what is typed', () => {
  assert.deepEqual(fills('/'), ['/model ', '/mcp:Fix ', '/compact ']);
  assert.deepEqual(fills('/M'), ['/model ', '/mcp:Fix ']);
  assert.deepEqual(fills('/mcp:f'), ['/mcp:Fix ']);
  assert.deepEqual(fills('/model '), ['/model opus', '/model haiku']);
  assert.deepEqual(fills('/model O'), ['/model opus']);
  for (const none of ['', 'use /model', ' /', '/Users/me', '/model opus', '/model opus ', '/compact ', '/\n']) assert.deepEqual(fills(none), [], none);
});
