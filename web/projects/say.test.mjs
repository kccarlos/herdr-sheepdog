import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runSays, runSign } from './parts.js';
import { createSay, footOf, sayOffered, threadMenu, wordsOf } from './say.js';
import { story } from './rows.js';
import { threadFoot, threadHTML } from './view.js';

const sample = (name) => JSON.parse(readFileSync(new URL(`../../internal/projects/testdata/${name}.json`, import.meta.url), 'utf8'));
const text = (h) => h.replace(/<svg[^]*?<\/svg>|<span class="sr">[^]*?<\/span>/g, '').replace(/<[^>]+>/g, '\n').replace(/\s*\n\s*/g, '\n').trim();
const cases = sample('thread-foot'), caseOf = (name) => cases.find((c) => c.name === name), reopened = sample('view-reopened');

// Catches: another sentence, or another rule for the field and Send, than in the app.
for (const c of cases) test('the foot of a thread, as the app has it: ' + c.name, () => {
  const foot = footOf(c.run), words = wordsOf(c.run);
  assert.deepEqual(foot, { line: c.line, red: Boolean(c.red), field: c.field, send: c.send });
  assert.equal(words?.under || '', c.under || '');
  if (c.state) assert.equal(text(threadHTML(c.run, { hold: c.hold }).split('</p>')[0]), c.state);
  if (c.back) { const say = tab(); say.seen('p/t', c.run, 1); assert.equal(say.draft('p/t'), c.back); }
});

test('a message that did not go because the project was stopped says both, and each once', () => {
  const run = { ...caseOf('the message did not go').run, say: { can: true, blocked: 'Continue first.' } };
  assert.deepEqual(footOf(run), { line: 'Not sent: Codex is not installed on this computer. Continue first.', red: true, field: true, send: false });
  assert.equal(footOf(run, { trouble: 'Continue first.' }).line, 'Not sent: Continue first.');
});

test('words that did not go stand on the page when there is no field for them', () => {
  const run = { ...caseOf('the message did not go').run, say: { can: false, why: 'Its folder is gone. Ask the lead for a new thread.' } };
  assert.match(text(threadHTML(run)), /The menu covers the logo[^\n]*\nNot sent: Codex is not installed/);
  assert.equal(wordsOf(caseOf('the message did not go').run), null);
});

// Catches: a thread that looks done because its result is from before your words.
test('an earlier result is not what the thread is at, and opens below your words', () => {
  const of = (id) => reopened.runs.find((r) => r.id === id), page = (run, events = reopened.events.filter((e) => e.run === run.id)) => text(threadHTML(run, { events }));
  assert.deepEqual(['t1', 't2', 't4'].map((id) => runSays(of(id))), ['Closed', 'Working', 'Quiet, no result']);
  assert.match(runSign(of('t1')), /s-stopped/);
  const html = page(of('t2')), at = (words) => html.indexOf(words);
  assert.match(html, /^Working since [^]*Take the two dead links out\.\nLeave the old shop/);
  assert.ok(at('Take the two') < at('Earlier result') && at('Earlier result') < at('What the lead asked for'));
  assert.match(html, /Earlier result\n[^\n]* · not checked · 2 files/);
  assert.match(page(of('t4')), /^Quiet since [^\n]*\n· no result\n[^]*This may have reached it\. Look at\nits chat\n\./);
  const checked = { ...of('t2'), status: 'returned', earlier: undefined, result: { ...of('t2').result, at: '2027-01-02T11:34:00Z' } };
  assert.match(page(checked), /^Returned [^\n]*\n· took 14 min/); // since your words, not since the morning
  assert.doesNotMatch(page(checked), /Earlier result|Take the two/);
});

test('"took" counts from the words before the result, whatever was written since', () => {
  const run = { ...reopened.runs[1], status: 'closed', earlier: undefined, ended: null, started: '2027-01-02T08:00:00Z', result: { ...reopened.runs[1].result, at: '2027-01-02T11:30:00Z' }, said: { ...reopened.runs[1].said, at: '2027-01-02T12:00:00Z', state: 'failed', why: 'x' }, say: { can: true } };
  assert.match(text(threadHTML(run, { events: [{ kind: 'reopened', at: '2027-01-02T11:20:00Z' }] })), /took 10 min/);
});

test('the conversation has one row for your words, and does not say that the thread was closed after an older result', () => {
  const rows = (run) => story({ ...reopened, events: [{ n: 1, at: '2027-01-02T10:00:00Z', kind: 'closed', run: 't1', say: 'Build the new theme was closed.', by: 't1' }, ...reopened.events.filter((e) => e.run === 't1')], runs: [run] }, [], false).map((r) => text(r.html));
  assert.deepEqual(rows(reopened.runs[0]), ['You wrote to Build the new theme', 'Build the new theme ended']);
  assert.deepEqual(rows({ ...reopened.runs[0], earlier: undefined }), ['You wrote to Build the new theme']);
});

test('with the field the foot has no buttons, and "…" has those of an agent that is still there', () => {
  const { run } = caseOf('returned and checked'), acts = (h) => text(h).split('\n').filter(Boolean);
  assert.equal(threadFoot(run, { alive: true }), '');
  assert.deepEqual(acts(threadMenu(run, { alive: true })), ['Chat', 'Terminal', 'End agent']);
  assert.deepEqual(acts(threadMenu(run, { alive: true, archived: true })), ['Chat', 'Terminal']);
  assert.equal(threadMenu(run, { alive: false }), '');
  const waits = threadFoot(caseOf('the message waits').run, { alive: false });
  assert.deepEqual([acts(waits), waits.match(/ disabled/g).length], [['Chat', 'Terminal', 'Stop'], 2]);
  // An older computer: the foot it had.
  const before = { ...run, say: undefined };
  assert.equal(threadMenu(before, { alive: true }), '');
  assert.deepEqual(acts(threadFoot(before, { alive: true })), ['Chat', 'Terminal', 'End agent']);
  assert.deepEqual([sayOffered(['projects']), sayOffered(['projects', 'project-thread-say']), sayOffered([])], [false, true, true]);
});

// ---------------------------------------------------------------- what was sent

/** The words of one tab. net: what the computer answers, or a promise of it. */
function tab(net = {}, kept = {}) {
  let n = 0;
  net.posts = [];
  return createSay({ send: async (key, body) => { net.posts.push([key, body]); return net.answer(); }, store: (k, v) => { if (v === undefined) return kept[k] ?? null; if (v) kept[k] = v; else delete kept[k]; return null; }, newId: () => 'id' + ++n + (net.tab || ''), host: () => 'Mac' });
}
const ended = (said, more) => ({ id: 't', title: 'New header', status: 'closed', say: { can: true }, said, ...more });
const at = (id, state, n = 1, more) => ({ id, n, text: 'Look again', state, ...more });
const LOST = { lost: true, error: 'Mac does not answer.' };

// Catches: one message that is sent twice, by two presses or by the page itself.
test('two presses are one request, and a lost answer is looked for, never sent again', async () => {
  let answer;
  const net = { answer: () => new Promise((r) => { answer = r; }) }, say = tab(net);
  say.type('p/t', 'Look again');
  const going = say.send('p/t', ended(), () => 4);
  assert.equal(await say.send('p/t', ended(), () => 4), null);
  answer(LOST);
  await going;
  assert.equal(footOf(ended(), say.how('p/t')).line, 'No answer. Looking again…');
  assert.equal(say.seen('p/t', ended(), 4), false); // read before the words were lost
  assert.ok(say.busy('p/t'));
  assert.equal(say.seen('p/t', ended(at('id1', 'waits'), { say: undefined, status: 'starting' }), 5), true);
  assert.deepEqual([say.draft('p/t'), say.busy('p/t'), net.posts.length], ['', false, 1]);
});

// Catches: a second message where the first one did arrive, and changed words under the id of the old ones, which the computer refuses.
test('what the computer does not have can be sent again with its id, and changed words with another, also after a reload', async () => {
  const net = { answer: async () => LOST }, kept = {}, say = tab(net, kept);
  say.type('p/t', 'Look again');
  await say.send('p/t', ended(), () => 4);
  say.seen('p/t', ended(), 5);
  assert.deepEqual(footOf(ended(), say.how('p/t')), { line: 'Not sent: Mac did not answer.', red: true, field: true, send: true });
  await say.send('p/t', ended(), () => 5);
  net.tab = 'b';
  const later = tab(net, kept);
  assert.equal(later.draft('p/t'), 'Look again');
  await later.send('p/t', ended(), () => 1);
  later.seen('p/t', ended(), 2);
  later.type('p/t', 'Look again, please');
  assert.equal(later.how('p/t').trouble, '');
  await later.send('p/t', ended(), () => 2);
  assert.deepEqual(net.posts, [['p/t', { id: 'id1', text: 'Look again' }], ['p/t', { id: 'id1b', text: 'Look again, please' }]]);
});

test('an answer without a code is none, and a refusal stays until it is not true any more', async () => {
  const net = {}, say = tab(net), key = 'p/t';
  say.type(key, 'Look again');
  for (const [answer, state] of [[{ error: 'x', status: 409 }, 'looking'], [{ error: 'x', status: 502 }, 'looking'], [{ error: 'New header works already.', fix: 'Write to it in its chat.', code: 'thread_open', status: 409 }, 'refused']]) {
    net.answer = async () => answer;
    await say.send(key, ended(), () => 1);
    assert.equal(say.busy(key), state === 'looking');
    say.seen(key, ended(), 2);
  }
  const works = { ...ended(), say: undefined, status: 'working' };
  assert.deepEqual(footOf(works, say.how(key)), { line: 'Not sent: New header works already. Write to it in its chat.', red: true, field: true, send: false });
  say.seen(key, works, 3);
  say.seen(key, ended(), 4);
  assert.deepEqual([footOf(ended(), say.how(key)).line, say.draft(key)], ['No result.', 'Look again']);
});

// Catches: words that are gone after a failure, that come back over others, or again after you took them out.
test('words that did not go come back once, and not over what you wrote since', async () => {
  const net = { answer: async () => ({ got: {} }) }, say = tab(net), key = 'p/t', failed = ended(at('id1', 'failed', 1, { why: 'Its agent ended.' }));
  say.type(key, 'Look again');
  await say.send(key, ended(), () => 1);
  say.seen(key, ended(at('id1', 'waits'), { say: undefined, status: 'starting' }), 1);
  assert.equal(say.draft(key), '');
  say.seen(key, failed, 2);
  assert.equal(say.draft(key), 'Look again');
  await say.send(key, failed, () => 2);
  assert.equal(net.posts[1][1].id, 'id1'); // the same message
  say.type(key, '');
  say.seen(key, failed, 3);
  assert.equal(say.draft(key), '');
  const other = tab();
  other.type(key, 'Mine');
  other.seen(key, failed, 1);
  assert.equal(other.draft(key), 'Mine');
  assert.equal(other.draft('p/u'), '', 'each thread has its own');
});

test('words that wait on another device leave yours where they are', () => {
  const say = tab(), works = ended(at('other', 'waits'), { say: undefined, status: 'starting' });
  say.type('p/t', 'Mine');
  assert.equal(say.seen('p/t', works, 1), false);
  assert.deepEqual(footOf(works, say.how('p/t')), { line: 'New header works already. Write to it in its chat.', red: false, field: true, send: false });
  assert.equal(say.draft('p/t'), 'Mine');
});
