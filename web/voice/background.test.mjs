import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { failedWords, follow, jobBody, jobState, orderOf, outputHTML, runList, runLook, runShort, runWords } from './background.js';
import { limitLook, nextReset } from './limit.js';
import { movedPage, moveOf } from './later.js';
import { clock, nowGroups } from './model.js';
import { keptList, nowList } from './screens.js';

const sample = (name) => JSON.parse(readFileSync(new URL(`../../internal/web/testdata/agentrunning/${name}.json`, import.meta.url), 'utf8'));
const app = sample('state'), { items } = sample('running'), alone = sample('running-one').items, now = Date.parse('2027-01-02T00:02:00Z');
const agent = (name) => app.agents.find((a) => a.alias === name);
const text = (html) => html.replace(/<svg.*?<\/svg>/gs, '').replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
const row = (html, pane) => html.match(new RegExp(`<button class="row[^>]*data-agent="${pane}".*?</button>`, 's'))[0];

test('the words: commands, sub-agents, both, and "still" once the turn is over', () => {
  const n = (commands, agents) => ({ commands, agents });
  assert.deepEqual([n(1, 0), n(0, 2), n(1, 2)].map((x) => runWords(x, false)), ['1 command runs', '2 sub-agents run', '3 things run']);
  assert.deepEqual([n(1, 0), n(0, 2), n(1, 2)].map((x) => runWords(x, true)), ['1 command still runs', '2 sub-agents still run', '3 things still run']);
  assert.deepEqual([runShort(n(1, 0), true), runShort(n(0, 2), false), runShort(undefined, true), runWords(n(0, 0), true)], ['1 still runs', '2 run', '', '']);
  assert.equal(runLook(agent('garden')).words, '1 command still runs');
  assert.equal(runLook(agent('garden'), { offline: true }), null);
  assert.equal(runLook(agent('rain')), null);
});

test('a plan above what runs has all its words, on more lines', () => {
  const css = readFileSync(new URL('./app.css', import.meta.url), 'utf8');
  const rule = css.match(/^@container \(min-width: 15\.01rem\) \{ \.stack #plan-words \{(.*?)\}/m)?.[1] || '';
  assert.match(rule, /white-space: normal;/);
  assert.match(rule, /overflow-wrap: anywhere;/);
});

test('an agent that is done with something running is under Working, is new in bold, and can be put away', () => {
  const groups = nowGroups(app);
  assert.deepEqual(groups.working.map((a) => a.alias), ['birds', 'garden'], 'sorted by name, as the others there');
  const html = nowList({ app, asked: [], now });
  assert.match(row(html, 'w1:p1'), /class="row new".*Done, 1 still runs.*Done, 1 command still runs/s);
  assert.doesNotMatch(row(html, 'w1:p1'), /spin/);
  assert.match(text(row(html, 'w1:p2')), /2 sub-agents run$/);
  assert.doesNotMatch(text(row(html, 'w2:p1')), /runs/, 'a question comes first');
  assert.equal(moveOf(app, agent('garden')), 'away');
  assert.match(text(movedPage(app, 'away', '', now)), /hedge Done, 2 still run Bring back/);
});

test('what failed after the turn is a line in the list and on the page, and stays behind what runs and a question', () => {
  const path = agent('path'), runs = { ...path, running: { commands: 1, agents: 0 } };
  assert.match(text(row(nowList({ app, asked: [], now }), 'w3:p4')), /1 command failed/);
  assert.match(row(nowList({ app, asked: [], now }), 'w3:p4'), /<span class="sm cut">1 command failed/, 'in ink, not grey');
  assert.deepEqual([runLook(path).words, runLook(path).short, runLook(path).sign], ['1 command failed', '1 failed', 'failed']);
  assert.equal(failedWords({ ...path, failed: { commands: 1, agents: 1 } }), '2 things failed');
  assert.equal(runLook(runs).words, '1 command still runs');
  assert.equal(failedWords({ ...path, state: 'working' }), '');
  assert.equal(failedWords({ ...path, state: 'blocked' }), '');
  assert.equal(runLook(path, { offline: true }), null);
});

test('no credit is a limit without a time, and a project at its limit is said in the same words', () => {
  const look = limitLook(agent('rain'), now);
  assert.deepEqual([look.short, look.title, look.text, look.usage], ['Out of credit', 'Out of credit', 'Add credit to your Claude account, then write to rain.', true]);
  assert.match(text(row(nowList({ app, asked: [], now }), 'w3:p3')), /^rain Out of credit/);
  assert.equal(nextReset({ agents: [{ ...agent('rain'), usage_limit: { which: 'credit', resets_at: '2027-01-09T00:00:00Z' } }] }, now), Infinity);
  const head = JSON.parse(readFileSync(new URL('../../internal/projects/testdata/head-quota.json', import.meta.url), 'utf8'));
  for (const line of [head.line, 'The lead is out of quota until 3pm']) assert.match(text(nowList({ app: { ...app, projects: [{ ...head, line }] }, asked: [], now })), /Usage limit until (3pm|15:00)/);
});

test('a usage limit has the place of the time, with its time only when it is known', () => {
  const html = nowList({ app, asked: [], now }), at = Date.parse('2027-01-02T23:00:00Z');
  assert.match(text(row(html, 'w3:p1')), /plums New\. Limit until/);
  assert.match(text(row(html, 'w3:p2')), /^seeds Usage limit Usage limit/);
  assert.match(text(row(nowList({ app, asked: [], now: at }), 'w3:p1')), /Limit is over/);
  assert.match(text(keptList(app, '', now)), /Limit until/);
  assert.equal(nextReset(app, now), at);
  assert.equal(nextReset(app, at), Infinity);
  const both = { ...agent('garden'), usage_limit: { which: 'week' } };
  assert.deepEqual(nowGroups({ agents: [both] }).done.length, 1, 'the limit has the state');
  assert.match(text(row(nowList({ app: { agents: [both] }, asked: [], now }), 'w1:p1')), /1 command still runs/);
  assert.equal(limitLook({ ...both, state: 'working' }, now), null);
  assert.equal(limitLook({ ...both, view_only: true }, now), null);
});

test('the card says which limit, until when, and never that it goes on by itself', () => {
  const day = (d, h, m = 0) => new Date(2027, 0, d, h, m), look = (limit, kind = 'claude') => limitLook({ alias: 'pay', kind, state: 'done', usage_limit: limit }, +day(8, 14));
  const time = (d) => clock(d).replace(/\s/g, '\u00a0'), name = (d, weekday) => d.toLocaleDateString([], { weekday });
  const five = look({ which: 'session', resets_at: day(8, 16, 10).toISOString() });
  assert.deepEqual([five.short, five.title, five.text], ['Limit until ' + time(day(8, 16, 10)), 'Usage limit until ' + time(day(8, 16, 10)), 'The 5-hour limit is used up. pay will not go on by itself.']);
  const monday = day(11, 9), week = look({ which: 'week', resets_at: monday.toISOString() });
  assert.deepEqual([week.short, week.title], [`Limit until ${name(monday, 'short')} ${time(monday)}`, `Usage limit until ${name(monday, 'long')}, ${time(monday)}`]);
  assert.doesNotMatch(look({ which: 'week', resets_at: day(15, 15).toISOString() }).title, new RegExp(name(day(15, 15), 'long')), 'a week from now has the same name of the day');
  assert.match(look({ resets_at: monday.toISOString() }).text, /^A limit is used up/);
  assert.deepEqual([look({}).title, look({}).text], ['Usage limit', 'A limit is used up. pay will not go on by itself.'], 'nobody is said to be silent about the time');
  assert.equal(look({}, 'pi').usage, false, 'Usage does not know it');
});

test('the order: the longest first, then what ended last, and last what nobody knows', () => {
  const order = orderOf(items);
  assert.deepEqual(order, { run: ['b1qfxv8dm', 'a8093478000fff630'], ended: ['bfaei6yfh', 'af5484a9374c25016', 'bhc8zsxwi', 'bq1o22o4z'] });
  const html = runList({ items, order, now });
  assert.match(text(html), /Water the beds Command · 12 min .* Ended Weed the path Command · failed/);
  assert.match(text(html), /Command Command · state not known$/, 'one without a title');
  assert.doesNotMatch(runList({ items: items.slice(2), order: orderOf(items.slice(2)), now }), /Ended/);
  assert.match(text(runList({ items, order, now, offline: true })), /^Name the birds|^Water the beds Command Name the birds Sub-agent Ended/);
});

test('an open list moves no row: an end stays where it was, a new one comes after what ran', () => {
  const list = { items, order: orderOf(items) };
  const ended = items.map((j) => (j.id === 'b1qfxv8dm' ? { ...j, state: 'done', ended: '2027-01-02T00:01:00Z' } : j)).reverse();
  const next = follow(list, [{ id: 'new', kind: 'agent', title: 'New', state: 'running' }, ...ended]);
  assert.deepEqual(next.order, { run: [...list.order.run, 'new'], ended: list.order.ended });
  assert.equal(next.items.find((j) => j.id === 'b1qfxv8dm').state, 'done');
  assert.ok(follow(list, []).items.every((j) => j.state !== 'running'), 'one that is not named any more does not run for ever');
});

test('one entry read alone takes its own place, and nothing else of the list changes', () => {
  const list = { items, order: orderOf(items) }, id = alone[0].id;
  const next = follow(list, alone, id);
  assert.equal(next.items.find((j) => j.id === id).command, './slow.sh 6');
  assert.deepEqual([next.order, next.items.filter((j) => j.id !== id)], [list.order, items.filter((j) => j.id !== id)]);
  assert.equal(follow(list, [], id).items.find((j) => j.id === id).state, 'unknown', 'it is not named any more');
});

test('one entry: its state as a sentence, and what there is to show', () => {
  const [water, birds, weed, seeds, slow, lost] = items;
  assert.equal(jobState(water, now), 'Running for 12 min');
  assert.equal(jobState(water, now, true), 'Command');
  assert.match(jobState(slow, now), /^Stopped (at|on) /);
  assert.equal(jobState(lost, now), 'State not known');
  assert.deepEqual([birds, water, weed, seeds, slow].map((j) => jobBody(j, now)).map((b) => b.note || b.title), ['No answer yet.', 'Last output', 'Last output', 'Answer', 'No output to show.']);
  assert.match(jobBody(seeds, now).answer, /12 seeds/);
  assert.equal(jobBody({ ...seeds, answer: undefined }, now).note, 'Its answer is in the chat.', 'an older computer');
  assert.ok(jobBody(slow, now, false).waits, 'the list leaves out its output: it is not said that there is none');
  assert.equal(jobBody(lost, now).note, 'Its end was not recorded.');
});

test('nothing an agent wrote becomes markup', () => {
  const evil = '<img src=x onerror=alert(1)>"', bad = [{ id: evil, kind: evil, title: evil, state: evil, output: evil }];
  const html = runList({ items: bad, order: orderOf(bad), now }) + jobBody(bad[0], now).html + outputHTML('a-b ' + evil) + runList({ items: null, offline: true, host: evil });
  assert.doesNotMatch(html, /<img/);
  assert.match(html, /<span class="w">a-b<\/span>/);
});
