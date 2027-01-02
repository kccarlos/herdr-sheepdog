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
const turns = async (n = 40) => { while (n--) await new Promise((r) => { setImmediate(r); }); };
let boots = 0;
const at2 = (path) => new URL(path, 'http://x').searchParams;

/** net.views has the projects; net.answer(path, body) what an act gets: [status, body], or a promise of it. */
async function boot(t, net, hash) {
  const els = {}, kept = { ...net.kept }, ticks = [];
  let signedIn = false;
  net.posts = [];
  net.focused = []; // with whether the form was hidden then
  const reply = (status, body) => ({ ok: status < 300, status, json: async () => body });
  const at = new URL('http://127.0.0.1:7777/projects' + hash);
  const win = el(), doc = { ...el(), body: el(), documentElement: el(), getElementById: (id) => (els[id] ||= Object.assign(el(), { focus: () => net.focused.push([id, els.new?.hidden]) })), createElement: el };
  const fetch = async (url, init = {}) => {
    const path = String(url);
    if (path === '/api/auth/challenge') return reply(200, { daemon_id: 'D1', nonce: 'n' });
    if (path === '/api/auth/session') { signedIn = true; return reply(200, {}); }
    if (init.method) { net.posts.push([path, JSON.parse(init.body)]); return reply(...await net.answer(path)); }
    if (path === '/api/hello') return reply(200, { computer: { id: 'D1', name: net.host || 'Mac' } });
    if (path === '/api/state') return reply(200, { projects: net.views, agents: [], questions: net.questions || [] });
    if (path === '/api/projects') return reply(200, { projects: net.views, archived: [] });
    if (path.startsWith('/api/folders/new') && net.spot) { net.spots = (net.spots || 0) + 1; return reply(...net.spot(at2(path))); }
    if (path === '/api/spaces' && net.folders) return reply(200, { spaces: [], folders: net.folders.map((p) => ({ path: p })), kinds: [] });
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
  win.matchMedia = () => ({ matches: false, addEventListener() {} });
  win.BroadcastChannel = net.Channel;
  const stand = { document: doc, window: win, matchMedia: win.matchMedia, location: at, history: { length: 1, replaceState() {} }, fetch, indexedDB: idb, localStorage: storage, sessionStorage: storage, innerWidth: 360, CSS: { supports: () => true }, navigator: { userAgent: '', maxTouchPoints: 0 },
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
    async open(id) { const oldURL = at.href; at.hash = '#' + id; win.on.hashchange({ oldURL }); await turns(); },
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

/** A computer with one place for new folders, where the names in taken are not free. */
const spotOf = (taken) => (q) => {
  const parents = [{ path: '/g', display: '~/g' }], name = q.get('name');
  if (!name) return [200, { parents, parent: '/g' }];
  if (name === '..') return [400, { error: 'a folder cannot be called that', reason: 'bad_name' }];
  const free = taken.includes(name) ? name + ' 2' : name;
  return [200, { parent: q.get('parent'), name: free, path: '/g/' + free, display: '~/g/' + free }];
};
const form = (page) => ({
  async name(words) { page.els.name.value = words; page.els.name.on.input({}); await page.settle(); },
  async create() { page.els.new.on.submit({ preventDefault() {} }); await page.settle(); },
});

// Catches: a project "pricing" that lands in "garden" because that was used last.
test('the folder used last is the guess only while there is no name, or nowhere to make a new one', async (t) => {
  for (const spot of [spotOf([]), undefined]) {
    const net = { views: [project('pb')], folders: ['/g/garden', '/g/docs-site'], kept: { 'sheepdog.projects.folder': '/g/garden' }, spot };
    const page = await boot(t, net, '#new'), f = form(page), at = [page.els.folder.value];
    for (const name of ['pricing', 'docs site', '']) { await f.name(name); at.push(page.els.folder.value); }
    assert.deepEqual(at, ['/g/garden', spot ? '+' : '/g/garden', '/g/docs-site', '/g/garden']);
  }
});

// Catches: New folder that is gone without a word, or a name that asks for one where none can be made; "makes" for a folder that is there.
test('without a place New folder says why, and an empty folder is used', async (t) => {
  const net = { views: [project('pb')], folders: [], spot: () => [200, { parents: [], why: 'No project folder is set' }] };
  let page = await boot(t, net, '#new');
  await form(page).name('Garden');
  assert.match(page.els.folder.innerHTML, /value="\+" disabled>New folder \(No project folder is set\)</);
  assert.equal(page.els.folder.value, '');
  net.spot = (q) => [200, q.get('name') ? { parent: '/g', name: 'Garden', path: '/g/Garden', display: '~/g/Garden', exists: true } : { parents: [{ path: '/g', display: '~/g' }], parent: '/g' }];
  page = await boot(t, net, '#new');
  await form(page).name('Garden');
  assert.equal(page.els['folder-made'].textContent, 'Sheepdog uses the folder ~/g/Garden, which is empty.');
});

// Catches: a name alone that is not enough; a folder that is made without having been shown; a free folder that is passed over.
test('a name is enough: the page shows the new folder and asks for exactly that', async (t) => {
  const net = { views: [project('pb')], folders: ['/g/docs-site'], spot: spotOf(['Garden']), answer: () => [201, empty()] };
  const page = await boot(t, net, '#new'), f = form(page);
  location.replace = () => {};
  assert.deepEqual([page.els.folder.value, page.els['folder-new'].hidden], ['', true]);
  await f.name('Docs Site');
  assert.equal(page.els.folder.value, '/g/docs-site');
  await f.name('Garden');
  assert.equal(page.els.folder.value, '+');
  assert.equal(page.els['folder-made'].textContent, 'Sheepdog makes the folder ~/g/Garden 2.');
  assert.match(page.els['new-note'].textContent, /starts one in Garden 2\.$/);
  await f.create();
  assert.deepEqual(net.posts.map(([path, b]) => [path, b.new_folder, b.folder, b.name]), [['/api/projects', { parent: '/g', name: 'Garden 2' }, undefined, 'Garden']]);
});

test('a name that no folder can have is said at once, and nothing is sent', async (t) => {
  const net = { views: [project('pb')], spot: spotOf([]), answer: () => [201, empty()] };
  const page = await boot(t, net, '#new'), f = form(page);
  await f.name('..');
  assert.equal(page.els['folder-made'].textContent, 'A folder cannot be called that.');
  await f.create();
  assert.match(page.els['folder-error'].innerHTML, /A folder cannot be called that\./);
  await f.name('');
  page.els.folder.value = '+';
  page.els.folder.on.change({});
  await f.create();
  assert.match(page.els['folder-error'].innerHTML, /A new folder needs a name\./);
  assert.deepEqual(net.posts, []);
});

// Catches: a second folder after an answer that was lost; a start that failed and leaves its folder behind for another one.
test('pressed again it is the same folder, also after a failed start', async (t) => {
  const taken = [], net = { views: [project('pb')], folders: [], spot: spotOf(taken), answer: () => Promise.reject(new Error('gone')) };
  const page = await boot(t, net, '#new'), f = form(page);
  await f.name('Garden');
  await f.create();
  assert.match(page.els['goal-error'].innerHTML, /never makes the same project twice/);
  taken.push('Garden'); // it was made all the same
  net.answer = () => [502, { code: 'start_failed', error: 'claude did not start.', folder: '/g/Garden' }];
  await f.create();
  net.answer = () => [409, { code: 'folder_exists', error: 'The name Garden is taken now in ~/g.', fix: 'Sheepdog proposes Garden 2 instead.' }];
  await f.create();
  assert.deepEqual(net.posts.map(([, b]) => b.new_folder?.name || b.folder), ['Garden', 'Garden', '/g/Garden']);
  page.els.folder.value = '+';
  page.els.folder.on.change({});
  await f.create();
  assert.match(page.els['folder-error'].innerHTML, /Sheepdog proposes Garden 2 instead/);
  assert.equal(page.els['folder-made'].textContent, 'Sheepdog makes the folder ~/g/Garden 2.');
});

// Catches: a second project when the form was left, or the name typed anew, before the second press.
test('a press without an answer is asked for again under the same folder, however the form came back', async (t) => {
  for (const back of [async (page) => { await page.open(''); await page.open('new'); }, async (page, f) => { await f.name('Garde'); await f.name('Garden'); }]) {
    const taken = [], keys = [], net = { views: [project('pb')], folders: [], spot: spotOf(taken), answer: () => Promise.reject(new Error('gone')) };
    const page = await boot(t, net, '#new'), f = form(page), sends = globalThis.fetch;
    location.replace = () => {};
    globalThis.fetch = (url, init) => { if (url === '/api/projects' && init.method) keys.push(init.headers['Idempotency-Key']); return sends(url, init); };
    await f.name('Garden');
    await f.create();
    taken.push('Garden'); // it was made all the same
    await back(page, f);
    assert.equal(page.els['folder-made'].textContent, 'Sheepdog makes the folder ~/g/Garden.');
    net.answer = () => [201, empty()];
    await f.create();
    assert.deepEqual(net.posts.map(([, b]) => b.new_folder?.name), ['Garden', 'Garden']);
    assert.equal(keys[0], keys[1]);
  }
});

// Catches: the question of the typing that overtakes the one of the press, on a slow network.
test('Create pressed before the typing paused asks once and goes on', async (t) => {
  const net = { views: [project('pb')], folders: [], spot: spotOf([]), answer: () => [201, empty()] };
  const page = await boot(t, net, '#new'), f = form(page), sends = globalThis.fetch;
  location.replace = () => {};
  globalThis.fetch = async (url, init) => { if (String(url).includes('name=')) await turns(5); return sends(url, init); };
  page.els.name.value = 'Garden';
  page.els.name.on.input({});
  await f.create();
  assert.deepEqual([net.spots, net.posts.map(([, b]) => b.new_folder?.name), page.els['folder-error'].innerHTML], [2, ['Garden'], '']); // one of them for the places
});

// Catches: a keyboard that stands nowhere after a refusal, so that Enter does nothing.
test('a refused start gives the focus back', async (t) => {
  const net = { views: [project('pb')], folders: [], spot: spotOf([]), answer: () => Promise.reject(new Error('gone')) };
  const page = await boot(t, net, '#new'), f = form(page);
  await f.name('Garden');
  document.activeElement = page.els.start;
  await f.create();
  assert.equal(net.focused.at(-1)[0], 'start');
  await f.name('..');
  await f.create();
  assert.equal(net.focused.at(-1)[0], 'name');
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
  let read;
  net.hold = new Promise((r) => { read = r; });
  lose(new Error('gone'));
  await page.settle();
  await page.tick();
  assert.match(page.chat(), /No answer\. Looking again…/);
  net.hold = null;
  read();
  await page.news();
  await page.tick();
  assert.doesNotMatch(page.chat(), /No answer/);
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
