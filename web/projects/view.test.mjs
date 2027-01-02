import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { projectRows } from './rows.js';
import { headSign, pullsOf } from './parts.js';
import * as suggest from './suggest.js';
import * as v from './view.js';

const sample = (name) => JSON.parse(readFileSync(new URL(`../../internal/projects/testdata/${name}.json`, import.meta.url), 'utf8'));
const view = sample('view'), now = Date.parse('2027-01-02T10:45:00Z');

test('nothing an agent wrote becomes markup, whatever field it is in', () => {
  const evil = '<img src=x onerror=alert(1)>"\'';
  const bad = (x, key) => (Array.isArray(x) ? x.map((y) => bad(y, key)) : x && typeof x === 'object' ? Object.fromEntries(Object.entries(x).map(([k, y]) => [k, bad(y, k)]))
    : typeof x === 'string' && !/^(at|started|ended|last_at|kind|status|run|id|by|line_kind|state|hold)$/.test(key) ? x + evil : x);
  const offered = bad(sample('view-suggested')), begun = bad(sample('view-suggested-started'));
  const all = bad(view), stopped = bad(sample('view-stopped'));
  const heads = [all, { ...bad(sample('head-ready')), id: evil }, { ...all, open_decision: { ...all.open_decision, options: [evil] }, asks: undefined }];
  const rows = [];
  for (const kind of new Set(view.events.map((e) => e.kind).concat('failed', 'silent', 'blocked', 'stopped', 'closed', 'told', 'decided', evil))) {
    const events = ['t1', 'none'].map((run, i) => ({ n: i + 1, at: view.last_at, kind, run, say: 'You chose ' + evil + ' asked the lead: ' + evil }));
    rows.push(...projectRows({ items: [], known: true, sent: [] }, { view: { ...all, events } }));
  }
  const out = [v.listHTML(heads, { cards: true, now }), v.listHTML(heads, { now }), v.lineHTML(all), v.menuHTML(all), v.dropHTML(all), v.asideHTML(all), v.resultsHTML(all), v.noticeHTML(stopped),
    ...all.runs.flatMap((r) => [v.threadHTML(r, { files: evil, open: 'files', events: [{ kind: 'asked', say: evil }] }), v.threadHTML(r.result ? { ...r, result: { ...r.result, links: [evil, `https://github.com/a/b/pull/1/${evil}`, `https://${evil}/a/b/pull/1`] } } : r, { open: 'pulls' }), v.threadFoot({ ...r, id: evil })]),
    ...[{}, { own: true }, { locked: true }, { answer: { option: 0, error: evil } }].map((how) => v.decisionCard(evil, all.decisions[0], how)),
    v.folderOptions(v.foldersOf({ folders: [{ path: evil }, { path: '/x' }] }, [{ name: evil, folder: '/x' }])), v.emptyHTML({ folder: evil }, evil), v.refusalHTML({ code: 'folder_taken', error: evil, fix: evil }, '/x', [{ id: evil, name: evil, folder: '/x' }]),
    ...[offered, begun].flatMap((x) => x.suggestions.flatMap((card) => [suggest.cardHTML(x, { ...card, blocked: evil }), suggest.cardHTML(x, card, { says: evil }), suggest.oldCardHTML(x, card), ...card.items.flatMap((item) => [suggest.briefHTML({ card, item: { ...item, kind: evil, model: evil } }), suggest.briefFoot({ card, item: { ...item, failed: { why: evil } } })])])),
    suggest.liveRows(begun, evil, [...begun.runs, ...begun.runs], false), suggest.liveRows(begun, evil, begun.runs.slice(0, 2), true),
    ...rows.map((r) => r.head || r.html())].join('');
  assert.ok(out.match(/&lt;img src=x/g).length > 60);
  assert.doesNotMatch(out, /<img src=x/);
  for (const [tag] of out.matchAll(/<[a-z][^>]*>/g)) assert.match(tag, /^<[a-z]+\d?( [\w-]+(="[^"<>]*")?)*\/?>$/i); // no value ends its attribute
});

test('the list never shows a part of the answers', () => {
  const head = { ...view, asks: undefined, open_decision: { n: 1, at: view.last_at, text: 'Which?', options: ['a', 'b', 'c'] } };
  const list = (options) => v.listHTML([{ ...head, open_decision: { ...head.open_decision, options } }], { cards: true, now });
  assert.equal(list(['a', 'b', 'c']).match(/data-decide/g).length, 3);
  assert.doesNotMatch(list(['a', 'b', 'c', 'd']), /data-decide/);
  assert.match(list(['a', 'b', 'c', 'd']), /See 4 answers/);
  // A permission is the older one: the open decision is not put in its place.
  assert.doesNotMatch(v.listHTML([view], { cards: true, now }), /data-decide/);
});

// Catches: a sign that says another thing here than in the app and the command line.
const LOOK = { question: 'needs_you', pause: 'pause', gone: 'gone', dashed: 'quiet', working: 'working', still: 'still', failed: 'failed', new: 'checked', stopped: 'stopped' };
for (const c of sample('states')) test('the sign of a project: ' + c.name, () => assert.equal(headSign(c.head), LOOK[c.sign]));

test('a list has first what waits for you, a question before the rest, then what works in its place, then the latest', () => {
  const h = (id, group, line_kind, last_at) => ({ id, group, line_kind, last_at: `2027-01-02T10:${last_at}:00Z` });
  const all = [h('rest', 'rest', 'ready', 10), h('w2', 'working', 'working', 20), h('late', 'rest', 'failed', 30), h('w1', 'working', 'working', 50), h('held', 'you', 'held', 59), h('asks', 'you', 'needs_you', 10)];
  assert.deepEqual(v.sorted(all).map((x) => x.id), ['asks', 'held', 'w2', 'w1', 'late', 'rest']);
});

test('the sentence of a project is the one `sheepdog projects` prints', () => {
  for (const { name, sentence, ...head } of sample('sentences')) {
    const html = v.listHTML([{ id: 'p1', name: 'Garden site', line: '', ...head }], { cards: true, now });
    const said = /<p class="t">(.*?)<\/p>/.exec(html) || /<span class="cut stands">(.*?)<\/span>/.exec(html);
    assert.equal(said?.[1] || '', sentence, name);
  }
});

test('an answer that is on its way takes no second tap, and a refused one can be given again', () => {
  const card = (answer) => v.decisionCard('p3k9', view.decisions[0], { answer, now });
  assert.equal(card({ option: 0 }).match(/<button/g).length, card({ option: 0 }).match(/ disabled>/g).length);
  assert.match(card({ option: 0, error: 'Not taken: Work Mac does not answer. Try again.' }), /role="alert">Not taken/);
  assert.doesNotMatch(card({ option: 0, error: 'x' }), / disabled/);
});

test('Stop all says what was seen to stop, names what was not, and nothing before it is over', () => {
  const stopped = sample('view-stopped');
  const words = v.noticeHTML(stopped, { now }).replace(/<[^>]+>/g, ' ');
  for (const r of stopped.stop.not_stopped) assert.ok(words.includes(r.say.replace(/\.$/, '')));
  assert.match(words, /Continue/);
  assert.equal(v.noticeHTML({ ...stopped, stop: { ...stopped.stop, done: 0, of: 2 } }, { now }), '');
  assert.match(v.lineHTML({ ...stopped, stop: { ...stopped.stop, done: 1, of: 3 } }), /Stopping…[^]*1 of 3/);
});

test('after a quota Continue comes only when the time has passed', () => {
  const held = { ...view, ...sample('head-quota') }, until = Date.parse(held.hold_until);
  assert.doesNotMatch(v.noticeHTML(held, { now: until - 1000 }), /data-act="continue"/);
  assert.match(v.noticeHTML(held, { now: until + 1000 }), /data-act="continue"/);
  assert.match(v.noticeHTML({ ...held, hold_until: undefined }, { now }), /data-act="continue"/); // no time is known
});

test('the field offers only what the computer would take', () => {
  const field = (more, how) => v.fieldOf({ ...view, ...more }, how);
  assert.equal(field({}).shut, false);
  assert.equal(field({ hold: 'restart' }).shut, false); // words lift this hold
  assert.equal(field({ hold: 'stopped' }).words, 'Continue first, then write');
  assert.equal(field({ lead: { ...view.lead, state: 'gone' } }).words, 'Open the lead first, then write');
  assert.equal(field({}, { asksLead: true }).words, 'Answer the question first');
});

// Catches: a project without a goal that looks at work or done, or offers what has nothing to act on.
test('a project that has not started is calm, takes words and offers no lead to stop or renew', () => {
  const empty = sample('view-not-started');
  assert.deepEqual(v.fieldOf(empty), { words: 'Message', shut: false });
  assert.equal(v.fieldOf({ ...empty, archived: true }).shut, true);
  assert.doesNotMatch(v.menuHTML(empty), /data-act="(stop|fresh)"|terminal/);
  assert.match(v.menuHTML(empty), /data-act="archive"/);
  assert.equal(v.noticeHTML(empty, { now }), '');
  const row = v.listHTML([empty], { cards: true, now, opened: (h) => !h.ready_at });
  assert.match(row, /s-quiet[^]*Not started/);
  const rows = projectRows({ items: [], known: true, sent: [] }, { view: empty });
  assert.deepEqual(rows, []);
});

// Catches: a folder that is proposed or can be chosen although a project or a factory has it.
test('only a free folder is proposed: the one with the typed name, else the one used last', () => {
  const places = v.foldersOf({ spaces: [{ path: '/g/garden' }], folders: [{ path: '/g/docs-site' }, { path: '/g/shop' }, { path: '/g/old' }, { path: '/g/garden' }] },
    [{ name: 'Garden site', folder: '/g/garden' }], [{ state: 'running', folder: '/g/shop' }, { state: 'finished', folder: '/g/old' }]);
  const guess = (name, used) => v.guessFolder(places, name, used);
  assert.deepEqual([guess('Docs Site', '/g/old'), guess('', '/g/old'), guess('garden', '/g/shop'), guess('', null)], ['/g/docs-site', '/g/old', '', '']);
  const options = v.folderOptions(places);
  assert.match(options, /^<option value="">Choose a folder/);
  assert.match(options, /"\/g\/garden" disabled>[^<]*\(Garden site works here\)/);
  assert.match(options, /"\/g\/shop" disabled>[^<]*\(Already a factory project\)/);
  assert.equal(options.match(/disabled/g).length, 2);
});

test('the first message stands once while it is on its way', () => {
  const rows = projectRows({ items: [], known: true, sent: [{ id: 1, text: 'Move it', at: now, after: -1 }] }, { view: { ...sample('view-not-started'), not_started: undefined, goal: 'Move it' } });
  assert.equal(rows.map((r) => r.html()).join('').match(/Move it/g).length, 1);
});

test('a result leads only to a web address and to a file in the folder', () => {
  const run = (paths, links) => ({ ...view.runs[0], result: { ...view.runs[0].result, paths, links, facts: { paths: paths.map((path) => ({ path, found: true })), git: null } } });
  const html = v.threadHTML(run(['a b/ü.md', '../../.ssh/id', '/etc/passwd'], ['https://example.com/x', 'javascript:alert(1)']), { files: 'w1:p1', open: 'files' });
  assert.deepEqual([...html.matchAll(/href="([^"]+)"/g)].map((m) => m[1]), ['/voice#agent/w1%3Ap1/file/a%20b/%C3%BC.md', 'https://example.com/x']);
  assert.doesNotMatch(v.threadHTML(run(['a.md'], []), { open: 'files' }), /href=/); // no agent is there to read it
});

// The same cases as the app has: an agent wrote the address, so what looks like GitHub and is not says so.
for (const c of sample('links').pulls) test('pull requests of a result: ' + c.name, () => assert.deepEqual(pullsOf(c.links), { pulls: c.pulls, rest: c.rest }));

// Catches: a file counted twice, a list that hides what is not there, and a pill that opens nothing.
test('the files of a result are one pill, whose list says what is not there', () => {
  const thread = (paths, links, how, facts = []) => v.threadHTML({ ...view.runs[0], result: { ...view.runs[0].result, paths, links, facts: { paths: facts, git: null } } }, how);
  const pills = (html) => [...html.matchAll(/class="tag"[^]*?<b>(.*?)<\/b>/g)].map((m) => m[1]), rows = (html) => html.match(/class="file/g)?.length || 0;
  const many = Array.from({ length: 12 }, (_, i) => `a${i}.md`);
  assert.deepEqual([pills(thread([], [])), pills(thread(['a.md'], [])), pills(thread([...many, ...many], []))], [[], ['1 file'], ['12 files']]);
  assert.doesNotMatch(thread([], ['https://example.com']), /class="tags"|tag-list/);
  assert.equal(rows(thread(many, [])), 0);
  assert.equal(rows(thread([...many, 'a1.md'], [], { open: 'files' })), 12);
  const gone = thread(['a.md', 'b.md'], [], { open: 'files', files: 'w1:p1' }, [{ path: 'a.md', found: true }, { path: 'b.md', found: false }]);
  assert.match(gone, /<a class="file"[^]*a\.md[^]*<p class="file mu">[^]*b\.md<\/span><span class="bad">not found/);
  const pr = (n) => `https://github.com/garden/site/pull/${n}`;
  assert.match(thread([], [pr(42)]), /<a class="tag" href="https:\/\/github\.com\/garden\/site\/pull\/42" target="_blank" rel="noopener noreferrer"[^>]*aria-label="PR #42, garden\/site, github\.com"/);
  const two = thread([], [pr(42), 'https://git.example.com/garden/forms/pull/8', 'https://example.com/board'], { open: 'pulls' });
  assert.deepEqual(pills(two), ['2 pull requests']);
  assert.match(two, /PR #42 in garden\/site<[^]*PR #8 in garden\/forms · git\.example\.com</);
  assert.equal(two.match(/href="https:\/\/github/g).length, 1); // and not once more among the links
  assert.match(two, /<h2>Links<\/h2>[^]*example\.com\/board/);
});

test('a usage limit is said once in the line and once with the program in the card, also for an older computer, and the list keeps the first words', () => {
  const text = (h) => h.replace(/<[^>]+>/g, '');
  for (const says of ['is out of quota', 'is at its usage limit']) {
    const held = { ...view, ...sample('head-quota'), line: `The lead ${says} until 3pm` }, thread = { ...held, line: `Links ${says} until 14:10` };
    assert.equal(text(v.lineHTML(held)), 'Usage limit until 3pm');
    assert.match(text(v.noticeHTML(held, { now })), /^Claude Code is at its usage limit until 3pm\./);
    assert.equal(text(v.lineHTML(thread)), 'Links is at its usage limit until 14:10');
    assert.match(text(v.noticeHTML(held, { now: Date.parse(held.hold_until) + 1000 })), /^The limit is over\. ?You can let the project go on\./);
  }
  const row = (line, line_kind) => text(v.listHTML([{ ...view, name: '', say: '', line, line_kind }]));
  assert.equal(row('New header went quiet · 1 working', 'failed'), 'New header went quiet');
  assert.equal(row('2 working · 1 returned', 'working'), '2 working · 1 returned');
});

test('a thread that ended says when, by whom and what is missing', () => {
  const text = (h) => h.replace(/<[^>]+>/g, ''), run = { ...view.runs[0], say: undefined, status: 'stopped', started: '2027-01-02T10:00:00Z', ended: '2027-01-02T10:30:00Z', result: null, checked: null };
  const says = (more) => text(v.threadHTML({ ...run, ...more }).split('</p>')[0]), foot = (more) => text(v.threadFoot({ ...run, ...more }, { alive: false }));
  assert.match(says({ ended_by: 'owner' }), /^Stopped by you .* · worked 30 min$/);
  assert.match(says({ ended_by: 'lead' }), /^Stopped by the lead /);
  assert.match(says({}), /^Stopped \d/); // nobody knows
  assert.match(says({ status: 'silent' }), /^Quiet since /);
  const result = { ...view.runs[0].result || { points: [], paths: [], links: [], not_done: [], text: '' }, at: run.ended };
  assert.match(says({ status: 'returned', result }), /^Returned .* · took 30 min$/);
  assert.match(says({ status: 'returned', result, checked: { text: '' } }), /^Done /);
  assert.deepEqual([foot({}), foot({ status: 'silent' }), foot({ status: 'returned', result }), foot({ status: 'returned', result, checked: { text: '' } })],
    ['It has no result.', 'It ended its turn and said nothing.', 'The lead has not checked this yet.', '']);
});

const css = readFileSync(new URL('./style.css', import.meta.url), 'utf8');
const ruleOf = (sel) => css.split('\n').filter((l) => l.trim().startsWith(sel + ' {')).join('\n');

test('a long name on a card of the list stays one line, so it covers no question', () => {
  const html = v.listHTML([{ ...view, name: '把花园网站的全部旧地址逐一重定向到新的页面并检查每一个外部链接' }], { cards: true, now });
  assert.match(html, /<a class="who"[^>]*><b class="cut">/);
  assert.match(ruleOf('.ask :is(.who, .who b)'), /min-width: 0/); // or it grows out of the card
});

test('at the largest text nothing above a page lies over something else or outside the window', () => {
  assert.doesNotMatch(ruleOf('.site'), /nowrap/); // Voice and Factory go to a second line
  const rows = ruleOf('.phead').match(/"back title menu" [^"]+|grid-template-rows: [^;]+/g);
  assert.equal(rows.length, 2);
  for (const row of rows) assert.match(row, /minmax\(52px, auto\)/, row); // a name of two lines
  assert.doesNotMatch(ruleOf('.newbar'), /[^-]height: 52px/);
  assert.doesNotMatch(ruleOf('.newbar .act'), /[^-]width: 84px/); // "Cancel" ran into the title
});
