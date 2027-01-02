// app.js in a page of stand-in elements: whose words go where, which the pure modules cannot see.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';

registerHooks({ resolve: (s, c, next) => next(s.startsWith('/static/') ? new URL('..' + s, import.meta.url).href : s, c) });

const sample = JSON.parse(readFileSync(new URL('../../internal/projects/testdata/view.json', import.meta.url), 'utf8'));
/** A project whose lead rests and nothing waits, with its own panes. */
const project = (id, more) => ({ ...sample, id, name: id, line: '1 working', line_kind: 'working', needs_you: 0, question_ids: [], decisions: [], open_decision: undefined, asks: undefined, lead: { ...sample.lead, pane_id: 'lead-' + id, state: 'idle' }, ...more });
const ASK = { n: 1, at: sample.last_at, text: 'Keep the blog?', options: ['Keep', 'Drop'] };
const key = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);

const el = () => {
  const on = {}, classes = new Set();
  return { on, dataset: {}, style: { setProperty() {}, removeProperty() {} }, value: '', textContent: '', innerHTML: '', hidden: false, options: [], selectedOptions: [], kids: [],
    classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c), toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)), contains: (c) => classes.has(c) },
    addEventListener: (e, f) => { const was = on[e]; on[e] = was ? (x) => { was(x); f(x); } : f; }, setAttribute() {}, removeAttribute() {}, append() {}, focus() {}, matches: () => false, contains: () => false, scrollIntoView() {},
    insertBefore(e, next) { e.remove(); e.in = this; this.kids.splice(next ? this.kids.indexOf(next) : this.kids.length, 0, e); }, remove() { const p = this.in; if (p) p.kids.splice(p.kids.indexOf(this), 1); this.in = null; },
    get firstElementChild() { return this.kids[0]; }, get nextElementSibling() { return this.in?.kids[this.in.kids.indexOf(this) + 1]; }, showModal() { this.open = true; }, show() { this.open = true; }, close() { this.open = false; }, querySelector: () => null, querySelectorAll: () => [] };
};
/** The address and the history of a tab: a new address is a step, and Back is heard a moment later. */
function past(url, win, earlier) { // earlier: the tab before a reload
  const all = earlier?.all || [{ url: new URL(url).href, state: null }];
  let i = all.length - 1;
  const to = (next) => new URL(next, all[i].url).href;
  const moved = (oldURL) => { if (new URL(oldURL).hash !== new URL(all[i].url).hash) setImmediate(() => win().on.hashchange?.({ oldURL })); };
  const step = (by) => { const old = all[i].url; if (all[i + by]) { i += by; moved(old); } };
  return {
    all, steps: () => all.slice(0, i + 1).map((e) => new URL(e.url).hash),
    location: { replace(next) { const old = all[i].url; all[i] = { url: to(next), state: null }; moved(old); },
      get href() { return all[i].url; }, set href(next) { const old = all[i].url; all.splice(++i, Infinity, { url: new URL(next, old).href, state: null }); moved(old); },
      get hash() { return new URL(all[i].url).hash; }, set hash(next) { this.href = '#' + next.replace(/^#/, ''); } },
    history: { get length() { return all.length; }, get state() { return all[i].state; }, replaceState(state, _, next) { all[i] = { url: next === undefined ? all[i].url : to(next), state }; }, go: (by) => setImmediate(step, by), back: () => setImmediate(step, -1) },
  };
}
const turns = async (n = 40) => { while (n--) await new Promise((r) => { setImmediate(r); }); };
let boots = 0;

/** net.views has the projects; net.answer(path, body) what an act gets: [status, body], or a promise of it. */
async function boot(t, net, hash, { width = 360, earlier } = {}) {
  const els = {}, kept = {}, ticks = [];
  let signedIn = false;
  net.posts = [];
  net.focused = []; // with whether the form was hidden then
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body });
  const way = past('http://127.0.0.1:7777/projects' + hash, () => win, earlier), at = way.location;
  const win = el(), doc = { ...el(), body: el(), documentElement: el(), getElementById: (id) => (els[id] ||= Object.assign(el(), { focus: () => net.focused.push([id, els.new?.hidden]) })), createElement: el };
  const fetch = async (url, init = {}) => {
    const path = String(url);
    if (path === '/api/auth/challenge') return reply(200, { daemon_id: 'D1', nonce: 'n' });
    if (path === '/api/auth/session') { signedIn = true; return reply(200, {}); }
    if (init.method) { net.posts.push([path, JSON.parse(init.body)]); return reply(...await net.answer(path)); }
    if (path === '/api/hello') return reply(200, { computer: { id: 'D1', name: net.host || 'Mac' }, features: net.features });
    if (path === '/api/state') return reply(200, { projects: net.views, agents: [], questions: net.questions || [] });
    if (path === '/api/projects') return reply(200, { projects: net.views, archived: [] });
    if (/^\/api\/pending\/.*\/edit$/.test(path)) return reply(200, net.full);
    const [, id, chat] = /^\/api\/projects\/(\w+)(\/chat)?/.exec(path) || [];
    if (chat) return reply(200, { rev: 'r', items: net.items || [], more: false });
    const found = net.views.find((v) => v.id === id); // as it was when it was asked for
    if (id && net.hold) await net.hold;
    return found ? reply(200, found) : reply(404, {});
  };
  const idb = { open() {
    const o = { result: { transaction() {
      const tx = { objectStore: () => ({ get: () => ({ result: { deviceId: 'd', key: key.privateKey } }) }) };
      setImmediate(() => tx.oncomplete());
      return tx;
    } } };
    queueMicrotask(() => o.onsuccess());
    return o;
  } };
  const storage = { getItem: (k) => kept[k] ?? null, setItem: (k, v) => { kept[k] = v; }, removeItem: (k) => { delete kept[k]; } };
  win.matchMedia = (query) => ({ matches: Number(/min-width: (\d+)/.exec(query)?.[1] ?? Infinity) <= width, addEventListener() {} });
  win.BroadcastChannel = net.Channel;
  const stand = { document: doc, window: win, matchMedia: win.matchMedia, location: at, history: way.history, fetch, indexedDB: idb, localStorage: storage, sessionStorage: storage, innerWidth: width, CSS: { supports: () => true }, navigator: { userAgent: '', maxTouchPoints: 0 },
    EventSource: class { addEventListener(e, f) { if (e === 'open') net.look = f; } close() {} }, setInterval: (f) => { ticks.push(f); return 0; }, setTimeout: (f, ms) => (ms > 5000 ? undefined : setImmediate(f)), // no test waits for a clock
    clearTimeout: (x) => clearImmediate(x) };
  const before = Object.keys(stand).map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]);
  t.after(async () => { await turns(); before.forEach(([k, d]) => (d ? Object.defineProperty(globalThis, k, d) : delete globalThis[k])); });
  for (const [k, value] of Object.entries(stand)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  await import('./app.js?boot=' + ++boots);
  while (!signedIn) await turns(1); // its key is a real one, so a busy computer takes any number of turns
  await turns();
  const event = { preventDefault() {}, timeStamp: 1e9 };
  return { els, field: els.words, settle: turns,
    chat: () => els['agent-chat-rows'].kids.map((k) => k.innerHTML).join('\n'),
    type(words) { els.words.value = words; els.words.on.input(event); },
    send: () => els.composer.on.submit(event),
    press(dataset, more) { const b = { dataset, tagName: 'BUTTON', closest: () => null, matches: () => false }; doc.on.click({ ...event, ...more, target: { closest: (s) => (s === 'button, a' ? b : null) } }); },
    touch() { doc.on.pointerdown(event); },
    async open(id) { at.hash = '#' + id; await turns(); },
    way,
    /** A click on a link of the page; the browser follows it when the page does not. */
    async follow(href, more) {
      let here = false;
      const b = { dataset: { k: href }, tagName: 'A', getAttribute: () => href, closest: () => null, matches: () => false };
      doc.on.click({ ...event, ...more, preventDefault() { here = true; }, target: { closest: (s) => (s === 'button, a' ? b : null) } });
      if (!here && !more) at.hash = href;
      await turns();
      return here;
    },
    /** The computer has news: the page reads again. */
    async news() { net.look(); await turns(); },
    async tick() { ticks.forEach((f) => f()); await turns(); } };
}

test('words sent before the project was read stay in the field, and go once it was', async (t) => {
  let read;
  const net = { views: [project('pa')], hold: new Promise((r) => { read = r; }), answer: () => [200, { kind: 'sent', included: 0 }] };
  const page = await boot(t, net, '#pa');
  page.type('The map has moved');
  page.send();
  await page.settle();
  assert.deepEqual([page.field.value, net.posts], ['The map has moved', []]);
  read();
  await page.settle();
  page.send();
  await page.settle();
  assert.deepEqual([page.field.value, net.posts], ['', [['/api/projects/pa/say', { text: 'The map has moved' }]]]);
});

test('words begun on a card of one project never come into the field of another', async (t) => {
  const question = { id: 'q1', kind: 'answer_prompt', pane_id: 'lead-pa', summary: 'May I?', own_words: 'answer', options: [{ index: 1, label: 'Yes' }] };
  const net = { views: [project('pa', { question_ids: ['q1'], needs_you: 1, line_kind: 'needs_you' }), project('pb')], questions: [question] };
  const page = await boot(t, net, '#pa');
  page.els.cards.on.input({ target: { dataset: { words: 'q1' }, value: 'Only the tests' } });
  await page.open('pb');
  page.type('For B');
  await page.tick();
  assert.equal(page.field.value, 'For B');
  await page.news();
  await page.open('pa');
  assert.equal(page.field.value, ''); // the question is still open: they are still on its card
  await page.open('pb');
  // The question ends while B is open: the words wait in the draft of A.
  [net.questions, net.views[0]] = [[], project('pa')];
  await page.news();
  assert.equal(page.field.value, 'For B');
  await page.open('pa');
  assert.equal(page.field.value, 'Only the tests');
});

test('an answer that arrives late empties only the field it was written in', async (t) => {
  let answer;
  const net = { views: [project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' }), project('pb')], answer: () => new Promise((r) => { answer = r; }) };
  const page = await boot(t, net, '#pa');
  page.press({ act: 'own' });
  page.type('Until summer');
  page.send();
  await page.settle();
  await page.open('pb');
  page.type('For B');
  net.views[0] = project('pa');
  answer([200, net.views[0]]);
  await page.settle();
  assert.deepEqual(net.posts, [['/api/projects/pa/decisions/1', { text: 'Until summer' }]]);
  assert.equal(page.field.value, 'For B');
  await page.open('pa');
  assert.equal(page.field.value, ''); // it went: it is no draft any more
});

const UNSURE = [409, { code: 'unsure', error: 'This may have reached the lead.', fix: 'Look at its terminal before you send it again.' }];
test('a message that may have arrived is not offered to be sent again, and goes once the record has it', async (t) => {
  const net = { views: [project('pa')], answer: () => UNSURE };
  const page = await boot(t, net, '#pa');
  page.type('Delete the old pages');
  page.send();
  await page.settle();
  assert.match(page.chat(), /This may have reached the lead\.[^]*\/voice#agent\/lead-pa\/term"[^>]*>Open its terminal/);
  assert.doesNotMatch(page.chat(), /Not sent|Try again|data-act="edit"/);
  assert.equal(page.field.value, '');
  net.items = [{ id: '1', line: 1, kind: 'user', text: 'Delete the old pages' }];
  await page.open('');
  await page.open('pa');
  await page.tick();
  assert.match(page.chat(), /Delete the old pages/);
  assert.doesNotMatch(page.chat(), /This may have reached/);
});

test('an answer that may have arrived says so, with the way to look', async (t) => {
  const net = { views: [project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' })], answer: () => UNSURE };
  const page = await boot(t, net, '#pa');
  page.press({ act: 'own' });
  page.type('Until summer');
  page.send();
  await page.settle();
  assert.match(page.els.cards.innerHTML, /This may have reached the lead\.[^]*You wrote: Until summer[^]*Open its terminal/);
  assert.doesNotMatch(page.els.cards.innerHTML, /Not taken/);
  assert.equal(page.field.value, '');
});

test('a read that began before an act was answered does not bring the old project back', async (t) => {
  let read;
  const old = project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' });
  const net = { views: [old, project('pb')], answer: () => { net.views = [project('pa'), project('pb')]; return [200, net.views[0]]; } };
  const page = await boot(t, net, '#pa');
  await page.open('pb');
  net.hold = new Promise((r) => { read = r; });
  await page.open('pa'); // from what is known, while it is read again
  net.hold = null;
  page.press({ decide: 'pa/1', option: '0' });
  await page.settle();
  assert.equal(page.els.cards.innerHTML, '');
  read();
  await page.settle();
  assert.equal(page.els.cards.innerHTML, '');
});

test('the settings fill when the project was read, and keep what is typed after that', async (t) => {
  let read;
  const net = { views: [project('pa')], hold: new Promise((r) => { read = r; }) };
  const page = await boot(t, net, '#pa/settings');
  assert.equal(page.els['set-name']?.value || '', '');
  read();
  await page.settle();
  assert.deepEqual([page.els['set-name'].value, page.els['set-atonce'].value], ['pa', '3']);
  page.els['set-name'].value = 'Another name';
  await page.tick();
  assert.equal(page.els['set-name'].value, 'Another name');
});

// Catches: a yes to the lead that the agent in the call hears, and a page that lets the call go unseen.
test('a call in another tab has its row here, and pauses while the lead asks', async (t) => {
  const said = [], call = { pane: 'w3:p6', spoken: 'blog', program: 'Antigravity', it: 'blog', s: 'listening', row: 'Listening', time: '2:14', amber: false, muted: false, waits: [] };
  let hears;
  class Channel { constructor() { hears = (data) => this.onmessage({ data }); } postMessage(m) { said.push(m); } }
  const net = { Channel, views: [project('pa', { decisions: [ASK], open_decision: ASK, needs_you: 1, line_kind: 'needs_you' }), project('pb')], answer: () => { net.views[0] = project('pa'); return [200, net.views[0]]; } };
  const page = await boot(t, net, '#pa');
  assert.ok(page.els.vc.hidden);
  hears({ call: { ...call, waits: [{ id: 'decision:pa/1', agent: 'pa' }, { id: 'q9', agent: 'Shop tests' }] } });
  assert.deepEqual([page.els.vc.hidden, page.els['vc-name'].textContent, page.els['vc-row'].textContent, page.els['vc-news-name'].textContent], [false, 'blog', 'Listening · 2:14', 'Shop tests']);
  assert.equal(said.at(-1).asks, true);
  hears({ call: { ...call, s: 'paused', row: 'Paused' } });
  assert.match(page.els.cards.innerHTML, /Tap to answer\. blog can’t hear you now\./);
  page.press({ decide: 'pa/1', option: '0' });
  await page.settle();
  assert.equal(said.at(-1).asks, false);
  page.els.vc.on.click({ target: { closest: () => ({ dataset: { vc: 'back' } }) } });
  assert.equal(said.at(-1).press, 'back');
  hears({ call: null, ended: '' });
  assert.equal(page.els.vc.hidden, true);
});

// Catches: a yes that says nothing of the change it is about, so that the daemon takes the page for an old one; See all and the terminal that lead nowhere.
test('a question about a change names it, and shows all of it', async (t) => {
  const file = { path: 'src/map.ts', status: 'modified', state: 'shown', masked: false, added: 2, deleted: 1 };
  const edit = (hash) => ({ state: 'shown', hash, added: 2, deleted: 1, files: [file], head: '@@ -1,1 +1,2 @@\n-old\n', head_lines: 1, whole: false });
  const question = (hash) => ({ id: 'q1', kind: 'answer_prompt', pane_id: 'lead-pa', question: 'do you want to make this edit to map.ts', summary: 'lead wants to edit map.ts.', options: [{ index: 1, label: 'Yes' }, { index: 2, label: 'No' }], edit: edit(hash) });
  const net = { views: [project('pa', { question_ids: ['q1'], needs_you: 1, line_kind: 'needs_you' })], questions: [question('h1')], full: { hash: 'h1', files: [{ ...file, diff: '@@ -1,1 +1,2 @@\n-old\n+new\n+last\n' }] },
    answer: () => [409, { error: 'The change is not the one you saw.', reason: 'edit_changed' }] };
  const page = await boot(t, net, '#pa');
  assert.match(page.els.cards.innerHTML, /data-edit="q1"/);
  page.press({ edit: 'q1' });
  await page.settle();
  assert.equal(page.els['edit-full'].hidden, false);
  assert.match(page.els['edit-full-body'].innerHTML, /last/);
  assert.match(page.els['edit-full-answers'].innerHTML, /data-pending-id="q1" data-option-index="1"/);
  net.questions = [question('h2')]; // another change under it: it closes, and the answer names what stands on the card
  await page.news();
  assert.equal(page.els['edit-full'].hidden, true);
  page.press({ pendingId: 'q1', optionIndex: '1' });
  await page.settle();
  assert.deepEqual(net.posts, [['/api/pending/answer', { id: 'q1', option: 1, edit_hash: 'h2' }]]);
  assert.match(page.els.cards.innerHTML, /Nothing was sent\./);
  let to = '';
  Object.defineProperty(location, 'href', { get: () => '', set: (v) => { to = v; } });
  page.press({ agent: 'lead-pa', tab: 'term' });
  assert.equal(to, '/voice#agent/lead-pa/term');
});

const empty = (more) => ({ ...JSON.parse(readFileSync(new URL('../../internal/projects/testdata/view-not-started.json', import.meta.url), 'utf8')), id: 'pa', draft: undefined, ...more });

// Catches: a form that still wants a goal, or sends an empty one, which an older daemon would refuse in other words.
test('a folder is enough to create a project, and a goal goes along when there is one', async (t) => {
  const net = { views: [project('pb')], answer: () => [201, empty()] };
  const page = await boot(t, net, '#new');
  location.replace = () => {};
  page.els.folder.value = '/g';
  const create = async () => { page.els.new.on.submit({ preventDefault() {} }); await page.settle(); };
  await create();
  assert.equal(page.els.start.textContent, 'Create');
  page.els.goal.value = 'Move it';
  page.els.goal.on.input({});
  assert.equal(page.els.start.textContent, 'Start');
  page.els.kind.value = 'claude';
  await create();
  assert.deepEqual(net.posts.map(([path, { folder, goal }]) => [path, folder, goal]), [['/api/projects', '/g', undefined], ['/api/projects', '/g', 'Move it']]);
});

test('the form that is opened by its address has the focus in Name once it can be seen', async (t) => {
  const net = { views: [project('pb')] };
  await boot(t, net, '#new');
  assert.deepEqual(net.focused.at(-1), ['name', false]);
});

test('a refusal is red at the goal only when the goal is wrong, and keeps the name of the computer', async (t) => {
  const net = { views: [project('pb')], host: 'vm', answer: () => [409, { code: 'too_many_projects', error: 'Ten projects are open.' }] };
  const page = await boot(t, net, '#new'), create = async () => { page.els.new.on.submit({ preventDefault() {} }); await page.settle(); };
  page.els.folder.value = '/g';
  const red = () => page.els.goalbox.classList.contains('wrong'), says = () => page.els['goal-error'].innerHTML;
  await create();
  assert.match(says(), /Ten projects are open\./);
  assert.equal(red(), false);
  net.answer = () => [400, { code: 'bad_input', error: 'A goal has at most 4000 characters.' }];
  await create();
  assert.equal(red(), true);
  net.answer = () => Promise.reject(new Error('gone'));
  await create();
  assert.match(says(), />vm did not answer\./);
  assert.equal(red(), false);
});

// Catches: a starter that sends other words than the app, or twice.
test('a starter goes once, as an ordinary first message', async (t) => {
  let done;
  const net = { views: [empty()], answer: () => new Promise((r) => { done = r; }) };
  const page = await boot(t, net, '#pa');
  await page.tick();
  const ns = [...page.chat().matchAll(/data-act="starter" data-n="(\d)"/g)].map((m) => m[1]);
  assert.match(page.chat(), /Pick up recent work[^]*Make a plan/);
  page.press({ act: 'starter', n: ns[1] });
  page.press({ act: 'starter', n: ns[0] });
  await page.settle();
  assert.deepEqual(net.posts, [['/api/projects/pa/say', { text: 'Help me plan this project. Look at the folder and change nothing, then ask me what you need to know, one question at a time.' }]]);
  assert.doesNotMatch(page.chat(), /data-act="starter"/);
  done([200, { kind: 'held', included: 0, started: true }]);
});

// Catches: a first message that is gone after its lead did not start, here or on a page that is opened later.
test('a first message whose lead did not start can be sent again, also from a page that did not write it', async (t) => {
  const net = { views: [empty()], answer: () => { net.views = [empty({ draft: 'Move it' })]; return [502, { code: 'start_failed', error: 'The terminal did not open.' }]; } };
  const page = await boot(t, net, '#pa');
  await page.tick();
  assert.match(page.chat(), /Your first message starts an agent in garden on Mac\./);
  page.type('Move it');
  page.send();
  await page.settle();
  await page.news();
  await page.tick();
  assert.equal(page.chat().match(/Move it/g).length, 1);
  assert.match(page.chat(), /Not sent\. The terminal did not open\.[^]*Try again/);

  const began = empty({ not_started: undefined, goal: 'Move it', line: 'The lead is starting', line_kind: 'working', lead: { ...sample.lead, state: 'starting' } });
  const waits = net.views;
  net.views = [began]; // sent again from the phone
  await page.news();
  await page.tick();
  assert.equal(page.chat().match(/Move it/g).length, 1);
  assert.doesNotMatch(page.chat(), /Not sent/);
  net.views = waits;

  const later = await boot(t, net, '#pa');
  await later.tick();
  assert.equal(later.chat().match(/Move it/g).length, 1);
  net.answer = () => { net.views = [began]; return [200, { kind: 'held', included: 0, started: true }]; };
  const n = /data-act="again" data-n="(\d+)"/.exec(later.chat())[1];
  later.press({ act: 'again', n });
  await later.settle();
  await later.tick();
  assert.deepEqual(net.posts, [['/api/projects/pa/say', { text: 'Move it' }]]);
  assert.equal(later.chat().match(/Move it/g).length, 1);
  assert.doesNotMatch(later.chat(), /Not sent/);
});

// Catches a result that looks read on every device because a tab stood open, and one that stays new after you read it.
test('a result counts as opened once somebody is there, and only the one that was on the screen', async (t) => {
  const ready = (at, more) => project('pa', { line: 'Ready · 1 result', line_kind: 'ready', ready_at: at, ...more });
  const net = { views: [ready('2027-01-02T10:00:00Z')], answer: () => [404, {}] };
  const page = await boot(t, net, '#pa');
  const sent = () => net.posts.splice(0);
  assert.deepEqual(sent(), [['/api/projects/pa/opened', { ready_at: '2027-01-02T10:00:00Z' }]]);
  await page.news();
  assert.deepEqual(sent(), [], 'an older Sheepdog is asked once');
  net.views = [project('pa')];
  await page.news();
  net.views = [ready('2027-01-02T11:00:00Z')];
  await page.news();
  assert.deepEqual(sent(), [], 'nobody is there');
  assert.match(page.els['line-sign'].innerHTML, /s-checked/);
  page.touch();
  await page.settle();
  assert.deepEqual(sent(), [['/api/projects/pa/opened', { ready_at: '2027-01-02T11:00:00Z' }]]);
  net.views = [ready('2027-01-02T12:00:00Z', { opened: true })];
  await page.news();
  page.touch();
  assert.deepEqual(sent(), [], 'it was opened on the phone');
});

// Catches one lost request that leaves the result new on the other devices until a reload.
test('a result that could not be told as opened is told again with the next news', async (t) => {
  const answers = [[503, {}], [429, {}], [200, {}]];
  const net = { views: [project('pa', { line: 'Ready · 1 result', line_kind: 'ready', ready_at: '2027-01-02T10:00:00Z' })], answer: () => answers.shift() };
  const page = await boot(t, net, '#pa');
  for (const sent of [2, 3, 3]) {
    await page.news();
    assert.equal(net.posts.length, sent);
  }
});

test('a project that was opened on another device is not new here', async (t) => {
  const at = '2027-01-02T10:00:00Z';
  const net = { views: [project('pa'), project('pb', { line_kind: 'ready', ready_at: at, opened: true }), project('pc', { line_kind: 'ready', ready_at: at })], answer: () => [200, {}] };
  const page = await boot(t, net, '#pa');
  const row = (id) => new RegExp(`data-k="${id}"[^]*?class="sign s-(\\w+)`).exec(page.els.heads.innerHTML)[1];
  assert.deepEqual([row('pb'), row('pc')], ['idle', 'checked']);
});

const offer = (more) => ({ ...JSON.parse(readFileSync(new URL('../../internal/projects/testdata/view-suggested.json', import.meta.url), 'utf8')), id: 'pa', ...more });
// Catches: a start that the page sends again by itself, or a second one while the first is on its way.
test('one tap is one request, and without an answer the page only looks', async (t) => {
  let lose;
  const net = { views: [offer()], answer: () => new Promise((_, no) => { lose = no; }) };
  const page = await boot(t, net, '#pa');
  await page.tick();
  assert.match(page.chat(), /Start 2/);
  page.press({ act: 'start-ticked', card: '2' });
  page.press({ act: 'start-ticked', card: '2' });
  page.press({ act: 'start-one', card: '2', item: 's6' });
  await page.settle();
  await page.tick();
  assert.match(page.chat(), /Starting/);
  lose(new Error('gone'));
  await page.settle();
  // It is read at once, and the start may still be at work there: the button stays locked.
  for (let n = 0; n < 3; n++) {
    await page.news();
    await page.tick();
    assert.match(page.chat(), /data-act="start-ticked"[^>]* disabled>Start 2[^]*No answer\. Looking again…/);
  }
  page.press({ act: 'start-ticked', card: '2' });
  const half = offer(), rows = half.suggestions.find((c) => c.n === 2).items;
  rows[0].run = half.runs[0].id;
  net.views = [half];
  await page.news();
  await page.tick();
  assert.match(page.chat(), /No answer/, 'one of two is not all');
  rows[1].failed = { at: '2027-01-02T10:50:00Z', code: 'start_failed', why: 'The terminal did not open.' };
  net.views = [structuredClone(half)];
  await page.news();
  await page.tick();
  assert.doesNotMatch(page.chat(), /No answer/);
  assert.match(page.chat(), /Did not start\. The terminal did not open\./);
  assert.deepEqual(net.posts.filter(([to]) => !to.endsWith('/opened')), [['/api/projects/pa/suggestions/2/start', { items: ['s4', 's5'] }]]);
});

// Catches: a tap meant for what stood there before, which starts two agents.
test('a card that has just come takes no start', async (t) => {
  const net = { views: [project('pa')], answer: () => [200, net.views[0]] }, starts = () => net.posts.filter(([to]) => to.endsWith('/start')).length;
  const page = await boot(t, net, '#pa');
  net.views = [offer()];
  await page.news();
  await page.tick();
  assert.match(page.chat(), /Start 2/);
  page.press({ act: 'start-ticked', card: '2' }, { timeStamp: performance.now() });
  await page.settle();
  assert.equal(starts(), 0);
  page.press({ act: 'start-ticked', card: '2' }, { timeStamp: performance.now() + 1000 });
  await page.settle();
  assert.equal(starts(), 1);
});

test('a tick stays on its card, and its words go into the field before a draft', async (t) => {
  const net = { views: [offer()], answer: () => [200, net.views[0]] };
  const page = await boot(t, net, '#pa');
  page.press({ act: 'tick', card: '2', item: 's4' });
  page.type('and the map');
  page.press({ act: 'about', item: 's6' });
  assert.equal(page.field.value, 'About “Make the pictures smaller”: and the map');
  page.press({ act: 'start-ticked', card: '2' });
  await page.settle();
  assert.deepEqual(net.posts.filter(([to]) => !to.endsWith('/opened')), [['/api/projects/pa/suggestions/2/start', { items: ['s5'] }]]);
});

const back = async (page) => { history.back(); await page.settle(); };
// Catches: Back that walks through every thread, and x that leaves the project in the history twice, so that Back does nothing once.
test('threads take one step of the history together, and x takes it back', async (t) => {
  const net = { views: [project('pa')] }, page = await boot(t, net, '', { width: 900 }), steps = page.way.steps;
  await page.open('pa');
  await page.follow('#pa/t1');
  assert.ok(await page.follow('#pa/t2'));
  assert.deepEqual(steps(), ['', '#pa', '#pa/t2']);
  assert.equal(page.els['detail-title'].textContent, 'Check the links');
  await back(page);
  assert.deepEqual(steps(), ['', '#pa']);
  await page.follow('#pa/t1');
  await page.follow('#pa/t2');
  page.els['detail-close'].on.click({});
  page.els['detail-close'].on.click({}); // twice is once
  await page.settle();
  assert.deepEqual([steps(), page.els.detail.hidden], [['', '#pa'], true]);
  await back(page);
  assert.deepEqual(steps(), ['']);
});

test('a reload and the results on the way change nothing: x is the project, and then Back is the list', async (t) => {
  const net = { views: [project('pa')] }, page = await boot(t, net, '', { width: 900 }), steps = page.way.steps, close = async () => { page.els['detail-close'].on.click({}); await page.settle(); };
  await page.open('pa');
  await page.follow('#pa/results');
  await page.follow('#pa/t2'); // a row of the results: Back leads to them
  assert.deepEqual(steps(), ['', '#pa', '#pa/results', '#pa/t2']);
  await close();
  assert.deepEqual(steps(), ['', '#pa']);
  await page.follow('#pa/t2');
  for (const [earlier, left] of [[page.way, ['', '#pa']], [undefined, ['#pa']]]) { // a reload; a link, which has nothing to go back to
    const later = await boot(t, net, '#pa/t2', { width: 900, earlier });
    later.els['detail-close'].on.click({});
    await later.settle();
    assert.deepEqual(later.way.steps(), left);
  }
});

// Catches: a click that is meant for a new tab and also changes this one.
test('a click with a key held is the browser’s', async (t) => {
  const page = await boot(t, { views: [project('pa')] }, '#pa/t1', { width: 900 });
  for (const held of ['metaKey', 'ctrlKey', 'shiftKey']) assert.equal(await page.follow('#pa/t2', { [held]: true }), false);
  assert.equal(page.els['detail-title'].textContent, 'Build the new theme');
});

test('a thread is not called gone before the project was read', async (t) => {
  let read;
  const page = await boot(t, { views: [project('pa')], hold: new Promise((r) => { read = r; }) }, '#pa/t99');
  const says = () => [page.els['detail-title'].textContent, page.els['detail-body'].innerHTML.replace(/<[^>]+>/g, '')];
  assert.deepEqual(says(), ['Thread', 'Reading the project…']);
  read();
  await page.settle();
  assert.deepEqual(says(), ['Thread', 'This thread is not here any more.Back to the project']);
});

const asks = (id, pane_id, command) => ({ id, kind: 'answer_prompt', pane_id, question: 'run ' + command, summary: 'asks to run ' + command, command, options: [{ index: 1, label: 'Yes' }], created_at: sample.last_at });
const waiting = () => ({ views: [project('pa', { question_ids: ['q1', 'q2'], needs_you: 2, line_kind: 'needs_you', runs: sample.runs.map((r) => (/t[34]/.test(r.id) ? { ...r, status: 'waiting' } : r)) })], questions: [asks('q1', 'w3:p7', 'one'), asks('q2', 'w6:p1', 'two')] });
// Catches: two cards for one question side by side, and "Answer it in the conversation" beside the card of another thread.
test('beside the conversation a thread has no card, and its question comes to the front', async (t) => {
  const page = await boot(t, waiting(), '#pa', { width: 900 }), card = () => /class="t">([^<]+)/.exec(page.els.cards.innerHTML)?.[1];
  assert.equal(card(), 'asks to run one');
  await page.follow('#pa/t3');
  assert.equal(card(), 'asks to run two');
  assert.equal(page.els['detail-ask'].innerHTML, '');
  assert.match(page.els['detail-body'].innerHTML, /data-act="to-question"/);
  page.press({ q: '1' });
  assert.equal(card(), 'asks to run one');
  page.press({ act: 'to-question' });
  assert.equal(card(), 'asks to run two');
});

test('alone a thread has its card, the way back says that something else needs you, and the call hears who asks', async (t) => {
  const said = [], call = { pane: 'w3:p7', spoken: 'pictures', program: 'Codex', it: 'pictures', s: 'listening', row: '', time: '', amber: false, muted: false, waits: [] };
  let hears;
  class Channel { constructor() { hears = (data) => this.onmessage({ data }); } postMessage(m) { said.push(m); } }
  const net = { ...waiting(), Channel }, page = await boot(t, net, '#pa');
  hears({ call });
  assert.equal(said.at(-1).asks, false, 'the one in the call asks in front');
  await page.follow('#pa/t3');
  assert.equal(said.at(-1).asks, true);
  hears({ call: { ...call, waits: [{ id: 'q1', agent: 'pictures' }, { id: 'q2', agent: 'header' }] } });
  assert.equal(page.els['vc-news-name'].textContent, 'pictures'); // its card is under the thread, out of sight
  assert.match(page.els['detail-ask'].innerHTML, /asks to run two/);
  assert.match(page.els['detail-back-sign'].innerHTML, /s-needs_you/);
  await page.follow('#pa/t1');
  assert.equal(said.at(-1).asks, false, 'no card can be seen now');
  await page.follow('#pa/t3');
  [net.questions, net.views] = [[net.questions[1]], [{ ...net.views[0], question_ids: ['q2'], needs_you: 1 }]];
  await page.news();
  assert.equal(page.els['detail-back-sign'].innerHTML, '');
});

test('an answer that is being written is not turned away by opening a thread', async (t) => {
  const net = waiting(), ask = { ...ASK, at: '2026-01-01T00:00:00Z' };
  net.views[0] = { ...net.views[0], decisions: [ask], open_decision: ask };
  const page = await boot(t, net, '#pa', { width: 900 });
  page.press({ act: 'own' });
  page.type('Until summer');
  await page.follow('#pa/t3');
  assert.match(page.els.cards.innerHTML, /Your answer to[^]*Keep the blog/);
  assert.equal(page.field.value, 'Until summer');
});

test('what a thread refuses stands in the thread', async (t) => {
  const page = await boot(t, { views: [project('pa')], answer: () => [409, { code: 'x', error: 'It has just ended.' }] }, '#pa/t4');
  page.press({ act: 'thread-stop', run: 't4' });
  await page.settle();
  assert.equal(page.els['detail-error'].textContent, 'It has just ended.');
});

const reopen = JSON.parse(readFileSync(new URL('../../internal/projects/testdata/view-reopened.json', import.meta.url), 'utf8'));
const ID = /^[\w-]{22}$/;
/** A thread t1 that ended, and one t2, beside what the computer answers. */
const closed = (more, more2) => project('pa', { runs: [{ ...reopen.runs[0], said: undefined, earlier: undefined, ...more }, { ...reopen.runs[0], id: 't2', title: 'Check the links', said: undefined, earlier: undefined, ...more2 }] });
const opens = (body) => closed({ status: 'starting', say: undefined, pane_id: '', ended: null, said: { id: body.id, n: 1, at: sample.last_at, text: body.text, state: 'waits' } });
const typeIn = (page, words) => { page.els['thread-words'].value = words; page.els['thread-words'].on.input({}); };
const sendIt = async (page) => { page.els['detail-say'].on.submit({ preventDefault() {} }); await page.settle(); };
const says = (net) => net.posts.filter(([to]) => to.endsWith('/threads/t1/say'));

// Catches: words that are taken over from one thread into another, sent twice, or still in the field once they went.
test('words to a thread that ended go once, each thread has its own, and the page shows that they wait', async (t) => {
  let answer;
  const net = { views: [closed()], answer: () => new Promise((r) => { answer = r; }) }, page = await boot(t, net, '#pa/t1', { width: 900 }), { els } = page;
  assert.deepEqual([els['detail-say'].hidden, els['detail-line'].textContent, els['thread-words'].placeholder, els['detail-foot'].innerHTML], [false, 'Done.', 'Message Build the new theme', '']);
  typeIn(page, 'Look again');
  await page.follow('#pa/t2');
  assert.deepEqual([els['thread-words'].value, els['thread-words'].placeholder], ['', 'Message Check the links']);
  await page.follow('#pa/t1');
  assert.equal(els['thread-words'].value, 'Look again');
  assert.equal(page.field.value, '', 'the lead’s field has its own');
  await sendIt(page);
  await sendIt(page);
  assert.equal(els['thread-words'].readOnly, true);
  assert.equal(says(net).length, 1);
  const [[, body]] = says(net);
  assert.match(body.id, ID);
  net.views = [opens(body)];
  answer([200, net.views[0]]);
  await page.settle();
  assert.deepEqual([els['detail-say'].hidden, els['thread-words'].value], [true, '']);
  assert.match(els['detail-body'].innerHTML, /Opening it again[^]*Look again[^]*Waits until it is ready[^]*Earlier result/);
  assert.match(els['detail-foot'].innerHTML, /data-act="thread-stop"/);
  // It does not go: the words are back, and can be sent again as the same message.
  net.views = [closed({ said: { ...net.views[0].runs[0].said, state: 'failed', why: 'Codex is not installed on this computer.' } })];
  await page.news();
  assert.deepEqual([els['thread-words'].value, els['detail-line'].textContent], ['Look again', 'Not sent: Codex is not installed on this computer.']);
  await sendIt(page);
  assert.equal(says(net)[1][1].id, body.id);
});

test('a lost answer: the words stay, the page looks, and nothing is sent by itself', async (t) => {
  const net = { views: [closed()], answer: () => Promise.reject(new Error('gone')) }, page = await boot(t, net, '#pa/t1', { width: 900 }), { els } = page;
  let read;
  typeIn(page, 'Look again');
  net.hold = new Promise((r) => { read = r; });
  await sendIt(page);
  assert.deepEqual([els['detail-line'].textContent, els['thread-words'].value, els['thread-words'].readOnly], ['No answer. Looking again…', 'Look again', true]);
  net.hold = null;
  read();
  await page.news();
  assert.deepEqual([els['detail-line'].textContent, els['thread-words'].readOnly, says(net).length], ['Not sent: Mac did not answer.', false, 1]);
  net.views = [opens(says(net)[0][1])]; // it had arrived after all
  await page.news();
  assert.deepEqual([els['detail-say'].hidden, els['thread-words'].value], [true, '']);
});

test('an older computer has no field at a thread', async (t) => {
  const net = { views: [closed({ say: undefined })] }, page = await boot(t, net, '#pa/t1', { width: 900 });
  assert.equal(page.els['detail-say'].hidden, true);
  const other = await boot(t, { views: [closed()], features: ['projects'] }, '#pa/t1', { width: 900 });
  assert.equal(other.els['detail-say'].hidden, true);
});

// Catches: an impatient second tap that hits Stop where "Start this one" was, or Stop where Send was.
test('what has just taken the place of a button takes no press', async (t) => {
  const begun = { ...JSON.parse(readFileSync(new URL('../../internal/projects/testdata/view-suggested-started.json', import.meta.url), 'utf8')), id: 'pa' };
  const net = { views: [offer()], answer: (path) => { if (path.endsWith('/start')) net.views = [begun]; return [200, net.views[0]]; } }, page = await boot(t, net, '#pa/s4', { width: 900 });
  const inFoot = (dataset, timeStamp) => { const b = { dataset, tagName: 'BUTTON', closest: (s) => s.includes('#detail-foot') || null, matches: () => false }; document.on.click({ timeStamp, preventDefault() {}, target: { closest: (s) => (s === 'button, a' ? b : null) } }); return page.settle(); };
  const stops = () => net.posts.filter(([to]) => to.endsWith('/stop')).length;
  await inFoot({ act: 'start-one', card: '2', item: 's4' }, performance.now() + 1000);
  assert.match(page.els['detail-foot'].innerHTML, /data-act="thread-stop"/);
  const run = /data-run="(\w+)"/.exec(page.els['detail-foot'].innerHTML)[1];
  await inFoot({ act: 'thread-stop', run }, performance.now());
  assert.equal(stops(), 0);
  await inFoot({ act: 'thread-stop', run }, performance.now() + 1000);
  assert.equal(stops(), 1);
});

// Catches: a second tap on "Start 2" that starts what has just failed, as it is "Start 1" then.
test('a card whose button changed under the finger takes no start, but one you ticked yourself does', async (t) => {
  const partly = offer(), item = partly.suggestions.find((c) => c.n === 2).items[1];
  item.failed = { at: '2027-01-02T10:50:00Z', code: 'start_failed', why: 'The terminal did not open.' };
  partly.suggestions.find((c) => c.n === 2).items[0].run = partly.runs[0].id;
  const net = { views: [offer()], answer: () => { net.views = [partly]; return [200, partly]; } }, page = await boot(t, net, '#pa'), starts = () => net.posts.filter(([to]) => to.endsWith('/start')).length;
  const press = async () => { page.press({ act: 'start-ticked', card: '2' }, { timeStamp: performance.now() }); await page.settle(); await page.tick(); };
  const real = performance.now.bind(performance);
  let ahead = 0;
  t.mock.method(performance, 'now', () => real() + ahead);
  await page.tick();
  ahead = 1000; // the card has stood still
  await press();
  assert.match(page.chat(), /Start 1/);
  await press();
  assert.equal(starts(), 1);
  ahead = 2000;
  page.press({ act: 'tick', card: '2', item: 's6' });
  await page.tick();
  await press();
  assert.equal(starts(), 2);
});

test('a start without an answer is given up after a while, and the page says so', async (t) => {
  const net = { views: [offer()], answer: () => Promise.reject(new Error('gone')) }, page = await boot(t, net, '#pa'), real = Date.now;
  await page.tick();
  page.press({ act: 'start-ticked', card: '2' });
  await page.settle();
  await page.news();
  await page.tick();
  assert.match(page.chat(), /Looking again…/);
  t.mock.method(Date, 'now', () => real() + 21_000);
  await page.news();
  await page.tick();
  assert.match(page.chat(), /data-act="start-ticked"[^>]*>Start 2<[^]*Still no answer\./);
  assert.doesNotMatch(page.chat(), /data-act="start-ticked"[^>]* disabled/);
});
