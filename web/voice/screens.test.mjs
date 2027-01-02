import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { between, fitCommand, pressWhole } from './command.js';
import { conversationList, demoNote, nowList, otherQuestions, put, questionCard, searchList } from './screens.js';

const evil = '<img src=x onerror=alert(1)>';
const question = { id: evil, agent: evil, summary: evil, command: evil, options: [{ index: 1, label: evil, description: evil, recommended: true }, { index: 2, label: 'No' }] };

test('nothing an agent wrote becomes HTML', () => {
  const app = {
    agents: [{ pane_id: 'p', alias: evil, current_task: evil, attention: { group: 'working' } }],
    factory: [{ id: evil, name: evil, state: 'running', alert: { cause: evil } }],
    ended_agents: [{ id: evil, name: evil, cwd: '/r/' + evil }],
  };
  const earlier = { list: [{ id: evil, kind: evil, name: evil, cwd: '/r/' + evil }] };
  const all = questionCard({ pending: question, phase: 'open', error: evil })
    + questionCard({ pending: question, phase: 'answered', outcome: evil, spoken: evil })
    + questionCard({ pending: question, phase: 'gone', message: evil })
    + nowList({ app, earlier, last: { text: evil, time: evil } })
    + searchList({ app, words: 'img', chats: { hits: [{ pane_id: 'p', text: evil }] } })
    + conversationList(['day', 'me', 'dog', 'ev', 'card', 'fold'].map((k) => ({ k, id: 1, failed: evil, icon: 'check', text: evil, time: evil, detail: evil, peek: [evil], rows: [{ k: 'ev', icon: 'check', text: evil, time: evil }] })), { steps: [{ text: evil, label: evil }] });
  assert.ok(!all.includes('<img'));
});

test('an agent that ended can be opened again, also when none runs', () => {
  const html = nowList({ app: { agents: [], ended_agents: [{ id: 'a-1', name: 'Login fix', cwd: '/r/shop' }] } });
  assert.match(html, /No agents yet.*Ended \(1\).*Login fix.*shop.*data-space="reopen" data-id="a-1" aria-label="Open Login fix again"/s);
  assert.doesNotMatch(nowList({ app: { agents: [] } }), /Ended/); // none, or an older computer
});

test('while an answer goes out no other can be tapped', () => {
  const html = questionCard({ pending: question, phase: 'sending', option: question.options[1] });
  assert.equal(html.match(/<button[^>]* disabled>/g).length, 2);
  assert.match(html, /data-option-index="2" disabled><span class="grow">No<\/span><span class="sm">Sending/);
});

test('a screen that breaks says so and throws nothing, so the call goes on', (t) => {
  t.mock.method(console, 'error', () => {});
  const el = { innerHTML: 'old' };
  assert.doesNotThrow(() => put(el, () => { throw new Error('bad data'); }));
  assert.match(el.innerHTML, /could not be shown/);
  put(el, () => 'fine');
  assert.equal(el.innerHTML, 'fine');
});

test('the card of a stopped agent says where its code stands, and nothing when that is not certain', () => {
  const agent = (more) => nowList({ app: { agents: [{ pane_id: 'p', alias: 'billing', state: 'done', last_task: 'Fix it', attention: { group: 'done' }, ...more }] } });
  assert.match(agent({ code_state: '3 files <b>not committed' }), /Fix it<\/span><span class="mu sm cut">3 files &lt;b&gt;not committed<\/span>/);
  assert.match(agent({ code_state: 'all on main', pull_request: { line: 'PR #12: <b>merged' } }), /<span class="mu sm cut">all on main<\/span><span class="mu sm cut">PR #12: &lt;b&gt;merged<\/span>/);
  assert.doesNotMatch(agent({}), /class="mu sm cut"/);
});

test('the card of a working agent says which step of its own plan it is at, and nothing without one', () => {
  const agent = (more) => nowList({ app: { agents: [{ pane_id: 'p', alias: 'billing', state: 'working', current_task: 'Fix it', attention: { group: 'working' }, ...more }] } });
  const plan = { step: 3, total: 7, text: 'Write the <b>tests' };
  for (const group of ['needs_you', 'done', undefined]) assert.doesNotMatch(agent({ plan, attention: { group } }), /3 of 7/, 'not under Working');
  assert.match(agent({ plan }), /Fix it<\/span><span class="mu sm cut">3 of 7 · Write the &lt;b&gt;tests<\/span>/);
  assert.doesNotMatch(agent({}), /class="mu sm cut"/);
});

test('an agent that waits without a card says where to answer, not only what it asked', () => {
  const agent = (more) => nowList({ app: { agents: [{ pane_id: 'p', alias: 'billing', attention: { group: 'needs_you' }, ...more }] } });
  assert.match(agent({ state: 'blocked', last_block: { question: 'Run it?' } }), /Needs you.*data-agent="p".*Answer in its terminal: Run it\?/);
  assert.doesNotMatch(agent({ state: 'blocked', last_block: { question: 'Run it?', answered: true } }), /Run it/);
  // herdr calls agy done at its prompts.
  const agy = (last_block) => agent({ state: 'done', last_task: 'Fix it', last_block: { unread: true, ...last_block } });
  assert.match(agy({ question: 'a question Sheepdog cannot answer', answered: false }), /Needs you.*Answer in its terminal: a question Sheepdog cannot answer/);
  assert.match(agy({ question: '', answered: true }), /Needs you.*Sheepdog can.*t read this screen\. Look at its terminal\./);
  assert.doesNotMatch(agent({ state: 'idle', last_task: 'Fix it' }), /Answer in its terminal/); // its terminal shows an error
});

test('a session that waits says to answer it where it was started', () => {
  const session = (group) => nowList({ app: { agents: [{ pane_id: 't1.a', alias: 'login', state: 'unknown', view_only: true, last_task: 'Fix it', attention: { group } }] } });
  assert.match(session('needs_you'), /Needs you.*data-agent="t1\.a".*Waits for you\. Answer it where you started it\./);
  assert.doesNotMatch(session('running'), /Waits for you/);
});

test('an agent on a computer that cannot be reached says so, not what it did last', () => {
  const agent = (more) => nowList({ app: { agents: [{ pane_id: 'studio~t1', spoken: 'Claude on studio', computer: 'studio', current_task: 'Fix it', attention: { group: 'working' }, ...more }] } });
  assert.match(agent({ unreachable: true }), /reach studio right now/);
  assert.match(agent({}), /Fix it/);
});

test('a new minute changes the times only: nothing is built again under a finger or a screen reader', () => {
  const times = [{ innerHTML: '1 min' }];
  let built = 0;
  const el = { set innerHTML(v) { built++; }, querySelectorAll: (s) => (s === 'time' ? times : []) };
  put(el, () => '<b>auth asks</b><time>1 min</time>');
  put(el, () => '<b>auth asks</b><time>2 min</time>');
  assert.deepEqual([built, times[0].innerHTML], [1, '2 min']);
  put(el, () => '<b>docs asks</b><time>2 min</time>');
  assert.equal(built, 2);
});

test('a list that had the keyboard has it again when it is drawn anew', (t) => {
  const was = globalThis.document, old = { dataset: { set: 'level' } };
  t.after(() => { globalThis.document = was; });
  globalThis.document = { activeElement: old };
  const focused = [], drawn = { SELECT: 'level', BUTTON: 'x' };
  const el = { contains: (e) => e === old, querySelector: () => null, querySelectorAll: (sel) => Object.keys(drawn).filter((tag) => sel.split(', ').includes(tag.toLowerCase())).map((tag) => ({ dataset: { set: drawn[tag] }, focus: () => focused.push(tag) })) };
  put(el, () => 'new');
  assert.deepEqual(focused, ['SELECT']);
});

test('Details that are open stay open when something else changes', () => {
  const opened = [];
  const el = { innerHTML: '', querySelectorAll: (s) => (s === 'details[open]' ? [{ dataset: { d: 'd7' } }] : []), querySelector: (s) => ({ setAttribute: (name) => opened.push(s + ' ' + name) }) };
  put(el, () => '<p>new</p>');
  assert.deepEqual(opened, ['details[data-d="d7"] open']);
});

test('Safari on a phone does not zoom into a field: its text is 16 px or more on every page', () => {
  const read = (path) => readFileSync(new URL('../' + path, import.meta.url), 'utf8');
  assert.match(read('static/shared.css'), /@media \(pointer: coarse\) \{ input, select, textarea \{ font-size: max\(16px, 1em\) !important; \} \}/);
  for (const page of ['voice', 'factory', 'setup']) assert.match(read(page + '/index.html'), /href="\/static\/shared\.css"/, page);
});

test('without agents it says what is missing first, with one next step', () => {
  const now = (app, more) => nowList({ app: { herdr: 'socket', herdr_backends: ['hc'], ...app }, host: '<mini>', ...more });
  const title = (html) => html.match(/<h1>(.*?)<\/h1>/)?.[1];
  const none = { voice: { mode: 'gemini', setup_needed: true } };
  const bare = now({ ...none, herdr_backends: undefined }, { local: true });
  assert.equal(title(bare), 'herdr is not running'); // before the key: nothing works without it
  assert.equal(bare.match(/<a /g).length, 1);
  assert.match(bare, /start it on &lt;mini&gt;/);
  assert.equal(title(now(none)), 'The voice has no key');
  assert.match(now(none, { local: true }), /href="\/setup"/);
  assert.doesNotMatch(now(none), /href="\/setup"/); // Setup opens only on the computer itself
  assert.equal(title(now({ voice: { mode: 'gemini', problem: 'dial tcp <x>' } })), 'The voice is not connected');
  for (const app of [{ voice: { mode: 'off', problem: 'x' } }, { voice: { mode: 'gemini' } }, { herdr: 'mock', herdr_backends: undefined }]) assert.equal(title(now(app)), 'No agents yet');
  const chosen = now({ voice: { mode: 'off', no_voice: true } });
  assert.equal(title(chosen), 'No agents yet');
  assert.doesNotMatch(chosen + conversationList([], { nobody: true }), /Say or|voice|Ask what|say what/, 'nobody answers: nothing asks for words');
  assert.match(now({ voice: { mode: 'off', no_voice: true }, brain: {} }), /Ask what is going on.*>Type what you want done/s, 'the orchestrator reads what is typed');
  assert.equal(title(now({ ...none, herdr_backends: undefined, agents: [{ pane_id: 'p', alias: 'a' }] })), undefined);
});

test('the herdr it looks after is down while the other one answers: said above the list', () => {
  const now = (herdr_backend, herdr_backends, agents) => nowList({ app: { herdr: 'socket', herdr_backend, herdr_backends, agents }, host: '<mini>' });
  const html = now('hc', ['herdr'], [{ pane_id: 'p', alias: 'a' }]);
  assert.match(html, /^<p class="bad sm">herdr-core is not running on &lt;mini&gt;\./);
  assert.match(now('herdr', ['hc']), /^<p class="bad sm">herdr-tui is not running/);
  assert.doesNotMatch(now('herdr', ['hc']), /No agents yet/);
  for (const same of [now('hc', ['hc', 'herdr'])]) assert.doesNotMatch(same, /not running/);
});

test('what is drawn anew stays as far down as it was read', () => {
  let html = '';
  const el = { scrollTop: 240, get innerHTML() { return html; }, set innerHTML(v) { html = v; this.scrollTop = 0; } }; // as Safari does
  put(el, () => '<p>picked</p>');
  assert.deepEqual([html, el.scrollTop], ['<p>picked</p>', 240]);
});

test('a question says who asks once, and its answers show no marks of code', () => {
  const q = { id: 'q', agent: 'auth-fix', summary: 'auth-fix asks to run npm test.', options: [{ index: 1, label: 'Yes, and allow `npm test`' }] };
  const html = questionCard({ pending: q, phase: 'open' });
  assert.match(html, /<p class="t">Run npm test\.<\/p>/);
  assert.match(html, /Yes, and allow npm test</);
  assert.match(questionCard({ pending: { ...q, summary: 'Merge it?' }, phase: 'open' }), /<p class="t">Merge it\?<\/p>/);
});

test("a waiting question's row names its agent's pane, so the arrows reach it; a factory question does not", () => {
  const card = (more) => ({ pending: { id: 'q', agent: 'auth-fix', summary: 's', ...more } });
  assert.match(otherQuestions([card({ pane_id: 'm:auth' })]), /data-pane="m:auth"/);
  assert.doesNotMatch(otherQuestions([card({ pane_id: 'm:auth', factory: { project: 'notes' } })]), /data-pane/);
});

test('the demo without a key says what to tap, then what comes next', () => {
  const agent = { pane_id: 'p', alias: 'tests' };
  const q = { id: 'q', kind: 'answer_prompt', pane_id: 'p', agent: 'tests', options: [{ index: 1, label: 'Yes, proceed' }] };
  assert.equal(demoNote({ agents: [agent] }), ''); // not the demo
  assert.match(demoNote({ demo: true, agents: [agent] }), /asks you something, on a card/);
  assert.match(demoNote({ demo: true, agents: [agent], questions: [q] }), /tests asks you something.*Tap “Yes, proceed” on its card/);
  assert.match(demoNote({ demo: true, agents: [{ ...agent, last_block: { answered: true } }] }), /tests has your answer.*sheepdog setup/);
  assert.match(nowList({ app: {} }) + conversationList([]), /Ask what is going on<.*Ask what is going on, or say/);
  assert.ok(!demoNote({ demo: true, agents: [], questions: [{ ...q, agent: evil, options: [{ index: 1, label: evil }] }] }).includes('<img'));
});

// Catches: an empty or failed search that says nothing, or "No chat has these
// words" where the chats were not read.
test('the search says what it could not find or not search', () => {
  const app = { agents: [{ pane_id: 'p', alias: 'billing', attention: { group: 'working' } }] };
  const says = (chats, words = 'zebra') => searchList({ app, words, chats }).replace(/<[^>]+>/g, ' ').replace(/ +/g, ' ').trim();
  const none = 'Agents No agent has this in its name, title, space or folder.';
  assert.equal(says(null), none);
  assert.equal(says({ busy: true }), none + ' In chats Searching');
  assert.equal(says({ hits: [] }), none + ' In chats No chat has these words.');
  assert.match(says({ hits: [], partial: true }), /No chat has these words\. Not everything was searched/);
  assert.match(says({ failed: true }), /could not be searched.*Enter/);
  assert.equal(says({ hits: [{ pane_id: 'p', text: 'a zebra' }, { pane_id: 'gone', text: 'zebra too' }] }), none + ' In chats billing a zebra');
});

test('a project with a lead is one row for its agents, and stands under Needs you when its lead asks', () => {
  const head = (id, line_kind, more) => ({ id, name: 'Project ' + id, line: id + ' says', line_kind, ...more });
  const agents = [{ pane_id: 'lead', alias: 'the-lead', state: 'working', attention: { group: 'working' }, project: { id: 'p1', role: 'lead' } }, { pane_id: 'own', alias: 'mine', attention: { group: 'working' } },
    { pane_id: 'stuck', alias: 'a-thread', attention: { group: 'needs_you' }, project: { id: 'p1', role: 'thread' } }];
  const list = (projects, more) => nowList({ app: { agents, projects, ...more } });
  const html = list([head('p1', 'working'), head('p2', 'needs_you', { open_decision: { n: 1 } }), head('p3', 'needs_you', { question_ids: ['q'] }), head(evil, 'ready')]);
  assert.doesNotMatch(html, /the-lead|<img src=x/);
  assert.match(html, /a-thread/); // it needs the user some other way
  const at = (words) => html.indexOf(words);
  assert.ok(at('Needs you') < at('p2 says') && at('p2 says') < at('Conversation') && at('Conversation') < at('p3 says'), 'a question that has its card here is not said twice on top');
  assert.equal(html.match(/p2 says/g).length, 1);
  const look = (p) => /class="av[^"]*"|<span class="[^"]*"/.exec(list([p]).split('data-lead="p4"')[1])[0];
  assert.notEqual(look(head('p4', 'ready', { not_started: true })), look(head('p4', 'ready'))); // nothing is done yet
  assert.match(list([]), /href="\/projects#new"/);
  assert.doesNotMatch(list(undefined), /Projects/); // a computer without them
});

test('with a sign the card names who asks in the question itself', () => {
  const pending = { id: 'q', pane_id: 'p', agent: 'New header', summary: 'New header asks to run npm test', options: [{ index: 1, label: 'Yes' }] };
  const words = (how) => /<p class="t">([^<]*)/.exec(questionCard({ pending, phase: 'open' }, how))[1];
  assert.deepEqual([words({ mark: '<svg></svg>' }), words({})], ['New header asks to run npm test', 'Run npm test']);
});

// Catches: an agent's name as markup in the call's row, and a second way into a call while one is on.
test('an agent with a voice has its button in the list, and none while a call is on', () => {
  const evil = '<img src=x>';
  const app = { agents: [{ pane_id: 'p1', spoken: evil, last_task: evil, attention: { group: 'done' }, call: { can: true } }, { pane_id: 'p2', spoken: 'photos', attention: { group: 'working' }, call: { can: true } }, { pane_id: 'p3', spoken: 'old', attention: { group: 'working' }, call: { can: false, why: 'x' } }] };
  assert.deepEqual([...nowList({ app, asked: [], talks: true }).matchAll(/data-talk="(\w+)"/g)].map((m) => m[1]), ['p2', 'p1']);
  const html = nowList({ app, asked: [], call: 'p1' });
  assert.doesNotMatch(html, /data-talk|<img/);
  assert.match(html, /On a call<\/h2><button class="row on-call" data-agent="p1"/);
  assert.equal(html.match(/data-agent="p1"/g).length, 1);
});

test('a card of another agent says who hears you, and one opened over the call has the next one and a way to close it', () => {
  const card = { phase: 'open', pending: { id: 'q', agent: 'Shop tests', pane_id: 'p1', options: [{ index: 1, label: 'Yes' }] } };
  const html = questionCard(card, { say: 'Tap. <b>', over: { at: 0, of: 2 } });
  assert.match(html, /class="hears">Tap\. &lt;b&gt;</);
  assert.match(html, /data-vc="next"[^>]*>1 of 2.*data-vc="close"/);
  assert.doesNotMatch(questionCard(card, { over: { at: 0, of: 1 } }), /data-vc="next"/);
});

// Catches: a call with a project's lead or thread that stands nowhere, for these have no row of their own.
test('a call with the lead of a project has its row, and the project keeps its own', () => {
  const app = { agents: [{ pane_id: 'lead', spoken: 'The garden', attention: { group: 'working' }, project: { id: 'p1', role: 'lead' }, call: { can: true } }], projects: [{ id: 'p1', name: 'Garden site', line: '1 working', line_kind: 'working' }] };
  assert.doesNotMatch(nowList({ app, asked: [] }), /data-agent="lead"/);
  const html = nowList({ app, asked: [], call: 'lead' });
  assert.match(html, /On a call<\/h2><button class="row on-call" data-agent="lead"/);
  assert.match(html, /data-lead="p1"[^]*Garden site/);
});

// Catches: a command whose harmful end stands below the fold, or that is cut without a word.
test('a long command shows its beginning and its end, and says how much is between', (t) => {
  const HEIGHT = 20, command = 'echo one\n'.repeat(30) + 'rm -f notes.txt', id = 'q-long';
  assert.match(questionCard({ phase: 'open', pending: { id, agent: 'blog', command, options: [{ index: 1, label: 'Yes' }] } }), /rm -f notes\.txt<\/pre><button type="button" class="whole" data-whole="q-long" hidden>/);
  const was = globalThis.getComputedStyle;
  globalThis.getComputedStyle = () => ({ lineHeight: HEIGHT + 'px', getPropertyValue: () => '' });
  t.after(() => { globalThis.getComputedStyle = was; });
  const card = (lines) => {
    const classes = new Set(), all = { scrollHeight: lines * HEIGHT, textContent: command }, button = { dataset: { whole: id }, hidden: true, textContent: '' }, end = { textContent: '' };
    const box = { offsetWidth: 300, children: [all, button, end], classList: { toggle: (c, on) => (on ? classes.add(c) : classes.delete(c)) } };
    return { button, end, cut: () => classes.has('cut'), querySelector: () => box };
  };
  const long = card(31);
  fitCommand(long);
  assert.deepEqual([long.cut(), long.button.hidden, long.button.textContent, long.end.textContent], [true, false, 'Show all, 25 more lines', command]);
  pressWhole(long, id);
  assert.deepEqual([long.cut(), long.button.textContent, long.end.textContent], [false, 'Show less', '']);
  const again = card(31); // the card was drawn anew
  fitCommand(again);
  assert.equal(again.cut(), false);
  pressWhole(again, id);
  const short = card(8);
  fitCommand(short);
  assert.deepEqual([short.cut(), short.button.hidden, between(8), between(9)], [false, true, 0, 3]);
});

test('a question under the name of who asks it does not say the name again, and a cut stays one', () => {
  const words = (q) => /<p class="t">([^<]*)/.exec(questionCard({ phase: 'open', pending: { id: 'q', agent: 'shop tests', options: [{ index: 1, label: 'Yes' }], ...q } }))[1];
  assert.equal(words({ question: 'do you want to create claude.txt', summary: 'shop tests is asking do you want to create claude.txt.' }), 'Do you want to create claude.txt?');
  assert.equal(words({ question: 'run it', summary: 'shop tests asks to run echo a b…' }), 'Run echo a b…');
  assert.equal(words({ summary: 'shop tests is asking for a decision.' }), 'shop tests is asking for a decision.');
});

test('only the answer that says no is marked as the one that stays in sight', () => {
  const html = questionCard({ phase: 'open', pending: { id: 'q', agent: 'a', options: ['Yes', 'Yes, and allow note01', 'No, cancel', 'Nothing to do'].map((label, i) => ({ index: i + 1, label })) } });
  assert.deepEqual([...html.matchAll(/class="o approval-opt no"[^>]*data-option-index="(\d)"/g)].map((m) => m[1]), ['3']);
});

test('in a call, a card whose asker does not hear you says write, not say', () => {
  const card = { phase: 'open', pending: { id: 'q', agent: 'a', own_words: 'decline', options: [{ index: 1, label: 'Yes' }] } };
  assert.match(questionCard(card, { say: 'Tap to answer.' }), /Write what to do instead/);
  assert.match(questionCard(card), /Say what to do instead/);
});

// Catches: a card that breaks from the press of Dismiss until its answer comes.
test('a decision that is being dismissed keeps its card', () => {
  const html = questionCard({ phase: 'sending', option: undefined, pending: { id: 'decision:p1/1', project: 'p1', agent: 'Garden site', question: 'Keep it?', options: [{ index: 1, label: 'Keep' }] } });
  assert.match(html, /Keep it\?.*data-option-index="1" disabled.*data-dismiss="decision:p1\/1" disabled/);
});
