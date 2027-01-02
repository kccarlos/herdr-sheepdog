import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { projectRows, story, weave, weaveCards } from './rows.js';

const sample = (name) => JSON.parse(readFileSync(new URL(`../../internal/projects/testdata/${name}.json`, import.meta.url), 'utf8'));
const view = sample('view');
const ev = (n, kind, run, say, more) => ({ n, at: `2027-01-02T10:00:${String(n).padStart(2, '0')}Z`, kind, run, say, ...more });
const html = (events, items = [], more = {}) => story({ ...view, events, ...more }, items, false).map((it) => it.html || it.text);

for (const c of sample('rows')) {
  test('the chat and the events in one order, as the app has them: ' + c.name, () => {
    assert.deepEqual(weave(c.chat, c.events, c.more).map((r) => (r.item ? { chat: r.item.id } : { event: r.event.n })), c.rows);
  });
}

/** What stands in the conversation, as cards.json has it: a thread for each live row. */
const drawn = (c) => {
  const cards = c.cards.map((card) => ({ ...sample('view-suggested').suggestions.find((x) => x.n === card.n), ...card }));
  const runs = [1, 2, 3, 4].map((n) => ({ ...view.runs[0], id: 't' + n }));
  return story({ ...view, leads: [{ run: 'l1' }], runs, events: c.events, suggestions: cards }, c.chat, false).flatMap((it) => (it.of ? it.of.map((r) => ({ thread: r.id })) : it.id.startsWith('card') ? { card: Number(it.id.slice(4)) } : it.id.startsWith('e') ? { event: Number(it.id.slice(1)) } : { chat: it.id }));
};
// Catches: a card above the words it belongs to or below an answer to it, and a thread that stands twice.
for (const c of sample('cards')) test('cards and threads in the conversation, as the app has them: ' + c.name, () => assert.deepEqual(drawn(c), c.rows));

test('a card that lies before what is loaded is not drawn, and a project without cards is drawn as before', () => {
  const [card] = sample('view-suggested').suggestions;
  const late = [{ id: 'u', kind: 'user', at: '2027-01-02T12:00:00Z', text: 'Next' }];
  assert.deepEqual(weaveCards(late, { events: [], suggestions: [card] }, true), [{ item: late[0] }]);
  assert.deepEqual(weaveCards(late, { events: [] }), [{ item: late[0] }]);
});

test('starts in a row are one row, also when the lead’s own commands stand between; words begin another', () => {
  const command = { id: 'c', line: 1, kind: 'tool', at: '2027-01-02T10:00:02Z', tool: { title: "'/opt/bin/sheepdog' project start", state: 'done' } };
  const words = { id: 'w', line: 2, kind: 'assistant', at: '2027-01-02T10:00:04Z', text: 'Words' };
  const got = html([ev(1, 'started', 't1', ''), ev(3, 'started', 't2', ''), ev(5, 'started', 't3', '')], [command, words]);
  assert.equal(got.length, 3);
  assert.equal(got[0].match(/class="lr"/g).length, 2);
  assert.match(got[2], /class="lr"[^]*New header/);
  // A command of the lead that failed is not hidden.
  assert.equal(html([], [{ ...command, tool: { ...command.tool, state: 'failed' } }]).length, 1);
});

test('a question of a thread and the lead’s answer are one row; an answer without one stays', () => {
  const asked = ev(1, 'asked', 't5', 'Try the contact form asked the lead: May I?');
  const got = html([asked, ev(2, 'told', 't5', 'The lead answered.'), ev(3, 'told', 't5', 'The lead wrote to it.')]);
  assert.equal(got.length, 2);
  assert.match(got[0], /asked, the lead answered[^]*<p>May I\?<\/p>/);
  assert.match(got[1], /The lead wrote to/);
  assert.doesNotMatch(html([asked])[0], /the lead answered/);
  // Its question is no longer kept: the words of the answer stay.
  assert.match(html([ev(9, 'told', 't5', 'The lead answered.', { text: 'Yes, <b>try</b> it.', answers: 4 })])[0], /The lead answered[^]*<p>Yes, &lt;b&gt;try&lt;\/b&gt; it\.<\/p>/);
});

test('a thread that returned twice has one card, and the lead’s check changes it in place', () => {
  const events = [ev(1, 'returned', 't1', ''), ev(2, 'returned', 't1', ''), ev(3, 'checked', 't1', 'Checked by the lead: opened both pages.')];
  const got = html(events);
  assert.equal(got.length, 2);
  assert.doesNotMatch(got[0], /class="result"/);
  assert.match(got[1], /class="result"[^]*Checked by the lead: opened both pages/);
});

test('"2 results went with it" stands under your words, also when the record has them a moment later', () => {
  const mine = { id: 'u', line: 1, kind: 'user', at: '2027-01-02T10:00:05Z', text: 'How far?' };
  for (const n of [4, 5, 6]) assert.deepEqual(html([ev(n, 'included', 'l1', '', { count: 2 })], [mine]).map((h) => h.replace(/<[^>]+>/g, '')), ['How far?', '2 results went with it']);
});

test('an unknown kind shows its own sentence, and the first lead draws no line', () => {
  const got = html([ev(1, 'lead', 'l1', 'The lead started.'), ev(2, 'lead', 'l2', 'New lead from here.'), ev(3, 'later', '', 'Something else.')]);
  assert.equal(got.length, 2);
  assert.match(got[0], /A fresh lead from here/);
  assert.match(got[1], /Something else/);
});

test('your goal is the first bubble only where the conversation begins', () => {
  const keys = (more) => projectRows({ items: [{ id: 'a', line: 1, kind: 'assistant', text: 'x' }], more, known: true, sent: [] }, { view }).map((r) => r.key);
  assert.ok(keys(false).includes('igoal'));
  assert.ok(!keys(true).includes('igoal'));
});

// Catches a fact the daemon knows and the page leaves out, and one it makes up for an older daemon.
for (const c of sample('events')) {
  test('the row says what the daemon knows, in the words of the app: ' + c.name, () => {
    const last = story({ ...view, events: c.events }, [], false).at(-1).html;
    const text = (h) => h.replace(/<svg[^]*?<\/svg>/g, '').replace(/<[^>]+>/g, '').replaceAll('&quot;', '"').trim();
    const [, under = ''] = /<(?:small|span class="two")>([^]*?)<\//.exec(last) || [];
    const line = (/<summary[^]*?<\/summary>/.exec(last)?.[0] || last).replace(/<small>[^]*?<\/small>|<span class="two">[^]*?<\/span>/, '');
    assert.deepEqual([text(line), text(under)], [c.words, c.under || '']);
  });
}

// Catches: names that are not links, and a whole message that is put in again because a thread took a step.
test('the names of threads in the lead’s words lead to them, and a new state does not draw the words again', () => {
  const rows = (runs) => projectRows({ items: [{ id: 'a', line: 1, kind: 'assistant', text: 'New header is at it.' }, { id: 'u', line: 2, kind: 'user', text: 'New header?' }], known: true, sent: [] }, { view: { ...view, events: [], runs } });
  const [now, later, named] = [view.runs, view.runs.map((r) => ({ ...r, status: 'failed' })), view.runs.map((r) => ({ ...r, title: r.title + ' again' }))].map(rows), at = (list, key) => list.find((r) => r.key === key);
  assert.match(at(now, 'ia').html(), /<a class="tl" href="#p3k9\/t3" data-k="tl-a-t3"/);
  assert.doesNotMatch(at(now, 'iu').html(), /class="tl"/);
  assert.equal(at(later, 'ia').of, at(now, 'ia').of);
  assert.notEqual(at(named, 'ia').of, at(now, 'ia').of);
});
