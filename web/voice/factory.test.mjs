import test from 'node:test';
import assert from 'node:assert/strict';
import { listPage, projectPage } from './factory.js';

const evil = '<img src=x onerror=alert(1)>';
const task = (ref, stage, more) => ({ ref, title: 'Task ' + ref, stage, steps: [], ...more });

test('nothing a project or its agents wrote becomes HTML', () => {
  const p = { id: evil, name: evil, state: 'running', goal: evil + '\n' + evil, alert: { cause: evil, fix: evil }, counts: { done: 1 } };
  const tasks = ['working', 'queued', 'done', evil].map((stage) => task(evil, stage, { title: evil, why_waiting: evil, brief: evil, steps: [{ name: evil, state: evil, text: evil }] }));
  assert.ok(!(listPage([p]) + projectPage(p, { tasks, trouble: evil, coordinator: { journal: [{ last_assistant: evil }] } })).includes('<img'));
});

test('what needs you comes first, and no task is lost, also at a stage this page does not know', () => {
  const html = projectPage({ id: 'n', state: 'running', goal: 'g' }, { tasks: [task('A', 'working'), task('B', 'brand_new'), task('C', 'owner_answer'), task('D', 'queued'), task('E', 'waiting_on_dep'), task('F', 'done')] });
  assert.deepEqual([...html.matchAll(/<b>Task (\w)<\/b>/g)].map((m) => m[1]), ['C', 'A', 'B', 'D', 'E', 'F']);
  assert.match(html, /<b>2<\/b> more wait for these/);
});

test('a project offers only what its state allows', () => {
  const acts = (state) => [...projectPage({ id: 'n', state, goal: 'g' }, { tasks: [] }).matchAll(/data-factory="(\w+)"/g)].map((m) => m[1]);
  assert.doesNotMatch(projectPage({ id: 'n', state: 'stopped', goal: 'g' }, { tasks: [task('A', 'working')] }), /spin/); // nobody works on it
  assert.deepEqual([acts('running'), acts('stopped'), acts('finished')], [['say', 'goal', 'stop'], ['goal', 'resume'], ['goal']]);
  assert.match(projectPage({ id: 'n', state: 'finished', live: true, goal: 'g' }), /data-factory="stop"/); // an agent of it still runs
});
