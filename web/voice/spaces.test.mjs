import test from 'node:test';
import assert from 'node:assert/strict';
import { closeText, lineOf, listPage, spacePage, usageLine } from './spaces.js';
import { clock } from './model.js';

const space = (more) => ({ id: 'w1', name: 'shop', path: '/r/shop', git: true, branch: 'main', agents: [], shells: [], commands: [], ...more });
const agent = (name, state = 'idle') => ({ pane_id: 'p:' + name, name, state });

test('no name, path, title or command becomes HTML', () => {
  const evil = '<img src=x onerror=alert(1)>"';
  const s = space({ id: evil, name: evil, path: evil, branch: evil, worktree: true, agents: [{ pane_id: evil, name: evil, state: evil, title: evil }], commands: [{ id: evil, name: evil, command: evil }] });
  const html = listPage({ spaces: [s], needs_access: [{ path: evil }] }) + spacePage(s, { failed: evil }) + spacePage(s, { worktrees: [{ path: '/x/' + evil, branch: evil }, { path: 'y', open_workspace_id: evil }] }, [s]);
  assert.ok(!html.includes('<img'));
  assert.ok(!/&gt;""/.test(html)); // the quote would end the attribute
});

test('a space says how many agents it has and who waits; closing it says what ends', () => {
  assert.deepEqual([space(), space({ branch: '', agents: [agent('a')] }), space({ agents: [agent('a', 'blocked'), agent('b')] }), space({ branch: '', agents: [agent('a', 'blocked'), agent('b', 'blocked')] })].map(lineOf),
    ['No agents, on main', '1 agent', '2 agents, 1 waits for you, on main', '2 agents, 2 wait for you']);
  assert.deepEqual([space(), space({ shells: ['x'] }), space({ agents: [agent('a'), agent('b'), agent('c')], shells: ['x', 'y'] })].map((s) => closeText(s).split('. ')[0]),
    ['This closes the space', 'This closes its shell', 'This stops a, b and c and closes its 2 shells']);
});

test('the other worktrees: one that is open leads there, the rest can be opened, and what cannot is left out', () => {
  const trees = { worktrees: [{ path: '/r/shop', branch: 'main' }, { path: '/r/a', branch: 'fix-a', open_workspace_id: 'w2' }, { path: '/r/b', is_detached: true }, { path: '/r/c', is_bare: true }, { path: '/r/d', is_prunable: true }] };
  const html = spacePage(space(), trees, [space({ id: 'w2', name: 'shop-a' })]);
  assert.deepEqual([...html.matchAll(/data-path="([^"]*)"|data-go="([^"]*)"/g)].map((m) => m[1] || m[2]), ['spaces/w2', '/r/b']);
  assert.doesNotMatch(html, /Remove this worktree/);
  assert.match(spacePage(space({ worktree: true }), trees), /Remove this worktree/);
  assert.doesNotMatch(spacePage(space({ git: false }), null), /Worktrees/);
});

// Catches: used shown as left, a window that has started again, one of a length we have no word for, a day where the time is meant, and old numbers shown as today's.
test('what is left of a subscription: the time within a day, else the day', () => {
  const now = Date.parse('2026-12-30T12:00:00Z'), at = (hours) => new Date(now + hours * 3_600_000);
  const w = (minutes, left, hours, model) => ({ minutes, left, resets_at: at(hours).toISOString(), ...(model && { model }) });
  const day = at(100).toLocaleDateString([], { weekday: 'short' });
  const got = { windows: [w(300, 62, 2), w(10080, 81, 100), w(10080, 40, 100, 'Fable')] };
  assert.equal(usageLine(got, '', now), `5 hours: 62% left, resets ${clock(at(2))} · Week: 81% left, resets ${day}`);
  assert.match(usageLine(got, 'claude-fable-5-2', now), / · Week, Fable: 40% left, resets/);
  assert.equal(usageLine({ windows: [w(300, 62, 0), w(60, 5, 2)] }, '', now), '');
  const old = (hours) => usageLine({ windows: [{ ...w(10080, 81, 100), as_of: at(-hours).toISOString() }] }, '', now).split('resets ' + day)[1];
  assert.deepEqual([0.9, 1, 3.9, 24, 50].map(old), ['', ' · as of 1 hour ago', ' · as of 3 hours ago', ' · as of 1 day ago', ' · as of 2 days ago']);
  for (const none of [undefined, null, {}, { windows: [] }]) assert.equal(usageLine(none, '', now), '');
});
