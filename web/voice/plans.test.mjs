// The plan page on /voice: what it sends, and when it lets a person press Start.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { playOnce } from '../static/plugged-in.js';
import { createPlans, planPage, planRows } from './plans.js';

/** The checksum is worked out on another thread, so a fixed number of turns is not enough. */
const until = async (is) => { while (!is()) await new Promise(setImmediate); await settle(); };
const settle = async () => { for (let i = 0; i < 20; i++) await new Promise(setImmediate); };
const PLAN = { id: 'p1', source: 'claude<b>.ai', folder: '/w/webapp', folder_name: 'webapp', title: 'Fix <the> cart', text: 'One.\n\nTwo & three.', done_when: ['tests <i>pass'], state: 'waiting', created_at: '2026-12-22T10:31:00Z', fingerprint: 'f1' };

/** The page in stand-in elements. answers: path → a body, a function, or { http, … } for a refusal. */
function page(answers = {}, { local = false, paired = true, app = {} } = {}) {
  const els = {}, sent = [], said = [], shown = [], focused = [];
  const el = () => ({ on: {}, clicks: 0, click() { this.clicks++; }, innerHTML: '', textContent: '', open: false, scrollHeight: 900, querySelector: (s) => ({ focus() { focused.push(s); } }), addEventListener(t, f) { this.on[t] = f; }, showModal() { this.open = true; }, close() { this.open = false; this.on.close(); } });
  const $ = (id) => (els[id] ||= el());
  const all = { plans: { plans: [PLAN] }, 'plans/p1': PLAN, 'plans/p1/check': { recommend: 'agent', reason: 'One small change.' }, spaces: { kinds: [{ kind: 'claude', name: 'Claude Code' }, { kind: 'codex', name: 'Codex' }] }, assistants: { code: 'off' }, ...answers };
  const net = { paired };
  const state = { host: 'studio', userDisconnected: true, appState: { mcp_invite: true, mcp_url: 'http://x/mcp', agents: [{ last_result: {} }], ...app } };
  const plans = createPlans({
    $, local, state, changed() {}, closed() {}, tell: (t) => said.push(t), showError: (t) => shown.push(t), tooSoon: (e, at) => e.timeStamp - at < 700, signIn: async () => net.paired,
    pair: async (code) => (net.paired = code === 'GOOD') ? { ok: true } : { ok: false, message: 'That code did not work.' },
    fetch: async (url, init) => {
      const path = url.slice('/api/'.length);
      if (init.method) sent.push({ path, method: init.method, file: init.body?.get?.('file'), body: typeof init.body === 'string' ? JSON.parse(init.body) : null, key: init.headers?.['Idempotency-Key'] });
      const a = typeof all[path] === 'function' ? await all[path](init) : all[path];
      if (!a) throw new TypeError('Failed to fetch');
      return { ok: !a.http, status: a.http || 200, json: async () => structuredClone(a) };
    },
  });
  const press = async (id, dataset, after = 1000) => { $(id).on.click({ timeStamp: performance.now() + after, preventDefault() {}, target: { closest: (s) => ((s === '#plan-bar' ? 'act' in dataset : Object.keys(dataset).some((k) => s.includes('data-' + k))) ? { dataset } : null) } }); await settle(); };
  return { $, all, sent, said, shown, focused, state, plans, net,
    open: async () => { await settle(); await press('rest', { plan: 'p1' }); },
    pick: (run) => press('plan-dialog', { run }), act: (act, after) => press('plan-dialog', { act }, after), invite: () => press('rest', { invite: '' }),
    file: async (file, n) => { await press('plan-dialog', { file, n: String(n) }); await until(() => !$('plan-body').innerHTML.includes('adding…')); },
    choose: async (...files) => { $('plan-file').on.change({ target: { files, value: 'x' } }); await until(() => !$('plan-body').innerHTML.includes('adding…')); },
    /** A file whose upload does not end. */
    chooseSlow: async (file) => { const before = sent.length; $('plan-file').on.change({ target: { files: [file], value: 'x' } }); await until(() => sent.length > before); },
    // Typed behind what the field holds, unless it is cleared first.
    type: async (text, { clear = false } = {}) => { const has = /name="code" value="([^"]*)"/.exec($('plan-bar').innerHTML)[1]; $('plan-dialog').on.submit({ preventDefault() {}, target: { elements: { code: { value: (clear ? '' : has) + text } } } }); await settle(); },
    body: () => $('plan-body').innerHTML, bar: () => $('plan-bar').innerHTML,
    canStart: () => /data-act="start">/.test($('plan-bar').innerHTML),
    did: (what) => sent.filter((s) => s.path === 'plans/p1/' + what) };
}

test('the page shows the whole plan as text, and the list only what still waits', () => {
  const html = planPage({ plan: PLAN, run: '', paired: true, kinds: [], uploads: [] }, 'studio');
  assert.match(html, /Fix &lt;the&gt; cart/);
  assert.match(html, /<p class="text">One\.\n\nTwo &amp; three\.<\/p>/);
  assert.match(html, /Plan from claude&lt;b&gt;\.ai.*Written by claude&lt;b&gt;\.ai.*<li>tests &lt;i&gt;pass<\/li>/s);
  assert.doesNotMatch(html + planRows([PLAN]), /<i>|<b>\.ai/);
  const rows = planRows([PLAN, { ...PLAN, id: 'p2', state: 'declined' }, { ...PLAN, id: 'p3', state: 'starting' }]);
  assert.deepEqual([...rows.matchAll(/data-plan="(\w+)"/g)].map((m) => m[1]), ['p1', 'p3']);
  assert.match(rows, /2 plans for you.*From claude&lt;b&gt;\.ai, for webapp: nothing runs yet.*was starting/);
});

test('Start turns on with a pick, and sends the words that were on the screen', async () => {
  const p = page();
  await p.open();
  assert.equal(p.canStart(), false, 'nothing is picked for the person');
  await p.pick('agent:codex');
  assert.equal(p.canStart(), true);
  p.all['plans/p1/start'] = { ...PLAN, state: 'started', pane_id: 'w1:p1' };
  await Promise.all([p.act('start'), p.act('start')]);
  assert.deepEqual(p.did('start').map((s) => s.body), [{ fingerprint: 'f1', as: 'agent', kind: 'codex' }], 'a second press while the first is on its way sends again');
  assert.deepEqual([p.$('plan-news').textContent, p.said], ['Started with one agent.', []], 'said outside the open dialog, a screen reader hears nothing');
  assert.match(p.body(), /Started with one agent/);
  assert.doesNotMatch(p.bar(), /data-act="(start|decline)"/);
  assert.equal(p.plans.rows(), '');
});

test('a repository that Start clones is shown outside the assistant’s words, and goes with Start', async () => {
  const p = page();
  p.all['plans/p1'] = { ...PLAN, repo: 'octocat/<i>hello', folder: '/w/<i>hello' };
  await p.open();
  const [, after] = p.body().split('</section>');
  assert.match(after, /Start clones a GitHub repository.*github\.com\/octocat\/&lt;i&gt;hello.*into <code>\/w\/&lt;i&gt;hello/s);
  await p.pick('factory');
  await p.act('start');
  assert.equal(p.did('start')[0].body.repo, 'octocat/<i>hello');
  assert.doesNotMatch(planPage({ plan: PLAN, run: '', paired: true, kinds: [], uploads: [] }, 'studio'), /clones/);
});

test('Start counts at once after a pick', async (t) => {
  const p = page(), now = performance.now;
  await p.open();
  performance.now = () => now.call(performance) + 1000; // the buttons have been there for a second
  t.after(() => { delete performance.now; });
  await p.pick('factory');
  await p.act('start', 100);
  assert.equal(p.did('start').length, 1);
});

test('no answer to Start: the second press has the same key, so the plan cannot start twice', async () => {
  const p = page();
  await p.open();
  await p.pick('factory');
  p.all['plans/p1'] = null; // away for the read after it too
  await p.act('start');
  assert.match(p.body(), /not known yet whether this plan started.*may have started\. Look there/s);
  await p.act('start');
  p.all['plans/p1/start'] = { http: 409, code: 'start_unclear', error: 'It may run already.' };
  p.all['plans/p1'] = PLAN;
  await p.act('start');
  await p.act('start');
  const [a, b, c, d] = p.did('start');
  assert.deepEqual([b.key, c.key, c.body.again, d.body.again], [a.key, a.key, undefined, true]);
  assert.notEqual(d.key, c.key, 'a new choice is a new press');
});

test('a Start that fails after its page was closed is still shown', async () => {
  const p = page();
  await p.open();
  await p.pick('factory');
  let answer;
  p.all['plans/p1/start'] = () => new Promise((done) => { answer = done; });
  await p.act('start');
  p.$('plan-dialog').close();
  answer({ http: 500, error: 'the disk is full' });
  await settle();
  assert.deepEqual(p.shown, ['Plan “Fix <the> cart”: Not started: the disk is full']);
});

test('a plan that changed needs a new look and a new pick', async () => {
  const p = page();
  await p.open();
  await p.pick('factory');
  p.all['plans/p1/start'] = { http: 409, code: 'plan_changed', error: 'changed' };
  p.all['plans/p1'] = { ...PLAN, text: 'Other words.', fingerprint: 'f2' };
  await p.act('start');
  assert.match(p.body(), /The plan or its files changed\. Read it again.*Other words\./s);
  assert.equal(p.canStart(), false);
});

const LISTED = { ...PLAN, files: [{ name: 'lo<b>go.png', bytes: 1200000, note: 'See [here](http://x) <script>' }, { name: 'art/Data.zip' }] };
const sha = async (text) => Buffer.from(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text))).toString('hex');
const added = async (n, name, text, more) => ({ n, name, bytes: text.length, sha256: await sha(text), type: 'text/plain', by: 'person', ...more });
const rowsOf = (p) => [...p.body().split('</section>')[1].matchAll(/<b>([^<]*)<\/b>/g)].map((m) => m[1]);
/** The page of a plan with files whose daemon keeps what is sent to it. */
async function withFiles(more = {}) {
  const p = page({ 'plans/p1': LISTED, ...more });
  let now = LISTED, n = 0;
  const store = (next) => { now = { ...now, added: next, file_seq: n, fingerprint: 'f-' + next.map((f) => f.n) }; p.all['plans/p1'] = now; return now; };
  const take = (entry) => async (init) => { const f = init.body.get('file'); return store([...(now.added || []), await added(++n, f.name, await f.text(), entry && { for: entry })]); };
  p.all['plans/p1/files'] ||= take(0);
  for (const entry of [1, 2]) p.all['plans/p1/files?for=' + entry] ||= take(entry);
  await p.open();
  return Object.assign(p, { store, take, other: async (...a) => { n = 100; return store([...(now.added || []), await added(...a)]); } });
}

test('the list stands in the frame as plain text, what is there outside it by number', async () => {
  const p = await withFiles();
  const [inside, outside] = p.body().split('</section>');
  assert.match(inside, /This plan needs 2 files.*lo&lt;b&gt;go\.png, 1\.2 MB.*See \[here\]\(http:\/\/x\) &lt;script&gt;.*art\/Data\.zip/s);
  assert.doesNotMatch(outside, /go\.png|here|Data/);
  assert.match(outside, /File 1: missing.*data-file="add" data-n="1".*File 2: missing.*Add another file/s);
  assert.match(p.bar(), /2 files are missing\. You can start without them\./);
  await p.pick('factory');
  assert.equal(p.canStart(), true, 'a missing file stops Start');
});

test('a plan without a list takes files too, and one that is over takes none', async () => {
  const p = page();
  await p.open();
  assert.match(p.body(), /data-file="add" data-n="0"[^>]*>Add a file</);
  assert.doesNotMatch(p.body(), /This plan needs/);
  const q = page({ 'plans/p1': { ...LISTED, state: 'expired', added: [await added(1, 'a.txt', 'a')] } });
  await q.open();
  assert.doesNotMatch(q.body(), /data-file|a\.txt|missing/, 'its files are deleted');
});

test('files that were added leave the pick alone, and Start sends the print of the new card', async () => {
  const p = await withFiles();
  await p.pick('agent:codex');
  await p.file('add', 1);
  assert.deepEqual([p.$('plan-file').clicks, p.$('plan-file').multiple], [1, false]);
  await p.choose(new File(['one'], 'screenshot.png'));
  await p.file('add', 0);
  assert.equal(p.$('plan-file').multiple, true);
  await p.choose(new File(['two'], 'data.ZIP'), new File(['three'], 'more.txt'));
  assert.deepEqual(p.sent.filter((s) => s.file).map((s) => s.path), ['plans/p1/files?for=1', 'plans/p1/files?for=2', 'plans/p1/files'], 'a file is not matched to the entry with its name');
  assert.deepEqual(rowsOf(p), ['File 1: added by you', 'File 2: added by you', 'Another file: added by you']);
  assert.doesNotMatch(p.body() + p.bar(), /changed|missing/);
  assert.equal(p.canStart(), true);
  await p.act('start');
  assert.deepEqual([p.did('start')[0].body.fingerprint, p.did('start')[0].body.files], ['f-1,2,3', 3], 'the computer refuses Start from a page that shows no files');
});

test('a plan with a repository and files shows both, and Start names the repository with the print of the files', async () => {
  const p = await withFiles({ 'plans/p1/files?for=1': async (init) => { const f = init.body.get('file'); return p.store([await added(1, f.name, await f.text(), { for: 1 })]); } });
  const store = p.store;
  p.store = (next) => (p.all['plans/p1'] = { ...store(next), repo: 'octocat/hello' });
  p.store([]);
  await p.open();
  await p.pick('factory');
  await p.file('add', 1);
  await p.choose(new File(['one'], 'one.png'));
  const [inside, outside] = p.body().split('</section>');
  assert.match(inside, /This plan needs 2 files/);
  assert.doesNotMatch(inside, /octocat/);
  assert.match(outside, /File 1: added by you.*github\.com\/octocat\/hello/s);
  assert.equal(p.canStart(), true, 'an own file took the pick away');
  await p.act('start');
  assert.deepEqual(p.did('start')[0].body, { fingerprint: 'f-1', repo: 'octocat/hello', files: 1, as: 'factory' });
});

test('a file of another device needs a new look, also when it comes with one of mine', async () => {
  const p = await withFiles();
  await p.pick('factory');
  const mine = p.all['plans/p1/files'];
  p.all['plans/p1/files'] = async (init) => { await p.other(7, 'theirs.txt', 'theirs', { by: 'assistant' }); return mine(init); };
  await p.file('add', 0);
  await p.choose(new File(['mine'], 'mine.txt'));
  assert.match(p.body(), /The plan or its files changed\..*Another file: added by claude&lt;b&gt;\.ai.*theirs\.txt.*added by you.*mine\.txt/s);
  assert.equal(p.canStart(), false, 'Start would run a file nobody looked at');
});

test('Start waits for files on their way, and a cancelled one is not added', async (t) => {
  const p = await withFiles({ 'plans/p1/files': (init) => new Promise((_, no) => { init.signal.addEventListener('abort', () => no(init.signal.reason)); }) });
  t.after(() => p.$('plan-dialog').close()); // else a failure waits for the upload's limit
  await p.pick('factory');
  await p.file('add', 0);
  await p.chooseSlow(new File(['slow'], 'slow.bin'));
  assert.equal(p.canStart(), false);
  assert.match(p.bar(), /Adding files\. Start turns on when that is done/);
  await p.act('start');
  assert.equal(p.did('start').length, 0);
  await p.file('drop', /data-file="drop" data-n="(\d+)"/.exec(p.body())[1]);
  assert.doesNotMatch(p.body(), /slow\.bin/);
  assert.equal(p.canStart(), true);
  await p.file('add', 0);
  await p.chooseSlow(new File(['slow'], 'slow2.bin'));
  p.$('plan-dialog').close();
  await settle();
  assert.deepEqual(p.shown, ['Not added to the plan “Fix <the> cart”, because it was closed: slow2.bin']);
});

test('a file that fails says why, can be tried again, and leaves the others alone', async () => {
  const cases = [
    [{ http: 408, error: 'x' }, /took too long\./, true], [{ http: 413, error: 'x' }, /at most 20 MB\./, false], [{ http: 415, error: 'x' }, /Only pictures, text, PDF and ZIP/, false],
    [{ http: 403, error: 'x' }, /Files are off on studio, like the shell\. Turn on Shell from your phone on its setup page/, true],
    [{ http: 413, code: 'too_large', error: 'The files of a plan have at most 50 MB together.' }, /at most 50 MB together\./, true], [null, /studio did not answer\. Try again\./, true],
  ];
  for (const [answer, why, again] of cases) {
    const p = await withFiles({ 'plans/p1/files?for=1': () => answer });
    await p.pick('factory');
    await p.file('add', 1);
    await p.choose(new File(['one'], 'one.png'));
    await p.file('add', 2);
    await p.choose(new File(['two'], 'two.zip'));
    assert.deepEqual(rowsOf(p), ['File 1: not added', 'File 2: added by you']);
    assert.match(p.body(), why);
    assert.match(p.bar(), /1 file is missing\. You can start without it\./);
    assert.equal(p.canStart(), true);
    const id = /data-file="again" data-n="(\d+)"/.exec(p.body())?.[1];
    assert.equal(!!id, again, String(why));
    if (!id) continue;
    p.all['plans/p1/files?for=1'] = p.take(1);
    await p.file('again', id);
    assert.deepEqual(rowsOf(p), ['File 1: added by you', 'File 2: added by you']);
  }
});

test('an upload whose answer was lost is not sent twice', async () => {
  const p = await withFiles();
  const real = p.all['plans/p1/files'];
  p.all['plans/p1/files'] = async (init) => { await real(init); return null; };
  await p.pick('factory');
  await p.file('add', 0);
  await p.choose(new File(['one'], 'one.txt'));
  assert.match(p.body(), /Another file: added by you/);
  assert.doesNotMatch(p.body(), /not added|changed/);
  assert.equal(p.canStart(), true);
});

test('Try again looks before it sends: the answer and the read after it were both lost', async () => {
  const p = await withFiles();
  const real = p.all['plans/p1/files'];
  let there;
  p.all['plans/p1/files'] = async (init) => { await real(init); there = p.all['plans/p1']; p.all['plans/p1'] = null; return null; };
  await p.pick('factory');
  await p.file('add', 0);
  await p.choose(new File(['one'], 'one.txt'));
  assert.match(p.body(), /Another file: not added/);
  const again = () => p.file('again', /data-file="again" data-n="(\d+)"/.exec(p.body())[1]);
  await again();
  assert.match(p.body(), /Another file: not added/, 'sent without knowing whether it is there');
  p.all['plans/p1'] = there;
  await again();
  assert.deepEqual(rowsOf(p), ['File 1: missing', 'File 2: missing', 'Another file: added by you']);
  assert.equal(p.sent.filter((s) => s.file).length, 1);
  assert.equal(p.canStart(), true);
});

test('a file another device removes during my upload needs a new look', async () => {
  const p = await withFiles();
  await p.other(1, 'theirs.txt', 'theirs');
  await p.act('close');
  await p.open();
  await p.pick('factory');
  p.all['plans/p1/files'] = async (init) => { const f = init.body.get('file'); return p.store([await added(2, f.name, await f.text())]); };
  await p.file('add', 0);
  await p.choose(new File(['mine'], 'mine.txt'));
  assert.deepEqual(rowsOf(p).slice(2), ['Another file: added by you']);
  assert.match(p.body(), /The plan or its files changed\./);
  assert.equal(p.canStart(), false, 'Start would run without a file nobody saw go');
});

test('a JPEG goes without its time and place, unless the list has its checksum', async (t) => {
  t.after(() => { delete globalThis.createImageBitmap; delete globalThis.OffscreenCanvas; });
  globalThis.createImageBitmap = async () => ({ width: 1, height: 1, close() {} });
  globalThis.OffscreenCanvas = class { getContext() { return { drawImage() {} }; } async convertToBlob() { return new Blob(['drawn anew'], { type: 'image/jpeg' }); } };
  const p = await withFiles({ 'plans/p1': { ...LISTED, files: [{ name: 'a.jpg', sha256: await sha('as taken') }, { name: 'b.jpg' }] } });
  assert.equal(p.body().match(/If you pick a photo, it keeps its time and place, because the list names the exact file\./g).length, 1);
  for (const n of [1, 2, 0]) { await p.file('add', n); await p.choose(new File(['as taken'], 'photo.jpg', { type: 'image/jpeg' })); }
  await p.file('add', 0);
  await p.choose(new File(['a drawing'], 'c.png', { type: 'image/png' }));
  assert.deepEqual(await Promise.all(p.sent.filter((s) => s.file).map((s) => s.file.text())), ['as taken', 'drawn anew', 'drawn anew', 'a drawing']);
});

test('a plan takes twenty files, and says how many of a choice it took', async () => {
  const p = await withFiles();
  await p.file('add', 0);
  await p.choose(...Array.from({ length: 21 }, (_, i) => new File(['x' + i], i + '.txt')));
  assert.match(p.body(), /Only 20 of 21 were taken\. A plan takes at most 20 files\./);
  assert.equal(p.sent.filter((s) => s.file).length, 20);
  assert.doesNotMatch(p.body(), /Add another file/);
});

test('a plan that ended during an upload says so and takes no more', async () => {
  const p = await withFiles({ 'plans/p1/files': async () => { p.all['plans/p1'] = { ...LISTED, state: 'declined' }; return { http: 409, code: 'already_closed', error: 'This plan is already declined.' }; } });
  await p.file('add', 0);
  await p.choose(new File(['one'], 'one.txt'));
  assert.match(p.body(), /Declined\. Nothing was started\..*one\.txt.*This plan is already declined\./s);
  assert.doesNotMatch(p.body(), /data-file/);
});

test('files over the limit and empty ones are not sent', async () => {
  const p = await withFiles();
  await p.file('add', 0);
  await p.choose({ name: 'big.zip', size: 20 * 1024 * 1024 + 1 }, new File([], 'empty.txt'));
  assert.match(p.bar(), /2 files are missing/, 'only entries of the list are missing');
  assert.match(p.body(), /big\.zip.*A file has at most 20 MB\..*empty\.txt.*The file is empty\./s);
  assert.equal(p.sent.filter((s) => s.method === 'POST' && s.path.includes('/files')).length, 0);
});

test('a removed file leaves the pick; a wrong one says what to do; file_changed keeps the card', async () => {
  const wrong = await added(5, 'wrong.png', 'x', { for: 1, problem: 'This is not the file on the list: its size is different.' });
  const q = page({ 'plans/p1': { ...LISTED, fingerprint: 'f8', added: [wrong] } });
  await q.open();
  assert.match(q.body(), /its size is different\. You can remove it and add the right one\./);
  await q.pick('factory');
  q.all['plans/p1/start'] = { http: 409, code: 'file_changed', error: 'wrong.png is gone from this computer, or was changed.' };
  await q.act('start');
  assert.match(q.body(), /wrong\.png is gone from this computer/);
  q.all['plans/p1/files/5'] = { ...LISTED, fingerprint: 'f9', added: [] };
  q.all['plans/p1'] = q.all['plans/p1/files/5'];
  await q.file('remove', 5);
  assert.deepEqual(q.sent.at(-1).method, 'DELETE');
  assert.deepEqual(rowsOf(q), ['File 1: missing', 'File 2: missing']);
  assert.doesNotMatch(q.body(), /is gone|files changed/);
  assert.equal(q.canStart(), true);
});

test('an unpaired browser sees the files and cannot change them', async () => {
  const p = page({ 'plans/p1': LISTED }, { local: true, paired: false });
  await p.open();
  assert.match(p.body(), /File 1: missing/);
  assert.doesNotMatch(p.body(), /data-file/);
});

test('a failed start check names what failed and its fix', async () => {
  const p = page();
  await p.open();
  await p.pick('factory');
  p.all['plans/p1/start'] = { http: 400, error: 'checks', results: [{ name: 'git', status: 'ok', detail: 'fine' }, { name: 'gh', status: 'fail', detail: 'signed out', fix: 'gh auth login' }] };
  await p.act('start');
  assert.match(p.body(), /a start check failed.*gh<\/b> signed out.*<pre>gh auth login/s);
  assert.doesNotMatch(p.body(), /fine/);
  await p.act('start'); // it is fixed
  const [a, b] = p.did('start');
  assert.notEqual(b.key, a.key, 'the daemon answers the old key with the old refusal');
});

test('an unpaired browser reads the plan and pairs here: no start check runs before that', async () => {
  const p = page({}, { local: true, paired: false });
  await p.open();
  assert.match(p.body(), /Two &amp; three/);
  assert.match(p.bar(), /Pair this browser to start it/);
  assert.doesNotMatch(p.bar(), /data-act="(start|decline)"/);
  assert.equal(p.did('check').length, 0);
  const q = page({}, { local: true, paired: false });
  await q.open();
  await q.type('GOOD');
  assert.equal(q.net.paired, true, 'the field was not empty');
  await p.type('BAD');
  assert.match(p.bar(), /That code did not work/);
  assert.deepEqual(p.focused, ['[name=code]'], 'the next code is typed into nothing');
  await p.type('GOOD', { clear: true });
  assert.equal(p.did('check').length, 1);
  assert.match(p.bar(), /data-act="decline"/);
  await p.act('decline', 300);
  assert.equal(p.did('decline').length, 0, 'a second press on Pair declines: that button is at the same place');
  // Removed on the computer meanwhile: the form comes back, and pairing brings the buttons back.
  Object.assign(p.all, { 'plans/p1/decline': { http: 403, code: 'proof_required', error: 'proof_required' } });
  await p.act('decline');
  assert.match(p.bar(), /Pair this browser/);
  await p.type('GOOD'); // the used code is gone from the field
  assert.match(p.bar(), /data-act="decline"/);
});

test('Decline closes the page; another device\'s decline shows on it', async () => {
  const p = page({ 'plans/p1/decline': { ...PLAN, state: 'declined' } });
  await p.open();
  await p.act('decline');
  assert.deepEqual([p.$('plan-dialog').open, p.said], [false, ['Declined. Nothing was started.']]);

  const q = page();
  await q.open();
  q.all.plans = { plans: [{ ...PLAN, state: 'declined' }] };
  q.all['plans/p1'] = { ...PLAN, state: 'declined' };
  await q.plans.load();
  assert.match(q.body(), /Declined\. Nothing was started/);
  assert.doesNotMatch(q.bar(), /data-act="start"/);
});

test('the invitation comes when nothing else wants the person, and either button ends it', async () => {
  const shown = async (answers, more, then = () => {}) => { const p = page({ plans: { plans: [] }, ...answers }, { local: true, ...more }); await settle(); then(p); return p.plans.invite() !== ''; };
  assert.equal(await shown(), true);
  const no = {
    'on another computer': [{}, { local: false }], 'answered before': [{}, { app: { mcp_invite: undefined } }], 'a plan came already': [{ plans: { plans: [{ ...PLAN, state: 'started' }] } }],
    'one is connected': [{ assistants: { connections: [{ id: 'c1' }] } }], 'no agent finished anything': [{}, { app: { agents: [{}] } }],
    'a question waits': [{}, { app: { questions: [{ kind: 'answer_prompt', options: [{}] }] } }], 'in a call': [{}, {}, (p) => { p.state.userDisconnected = false; }],
  };
  for (const [why, args] of Object.entries(no)) assert.equal(await shown(...args), false, why);

  const p = page({ plans: { plans: [] } }, { local: true });
  await settle();
  assert.match(p.plans.invite(), /Claude Code/);
  assert.doesNotMatch(p.plans.invite(), /personal assistant/, 'no gateway is set');
  const q = page({ plans: { plans: [] }, assistants: { offers: ['claude', 'grok'], connections: [] } }, { local: true });
  await settle();
  assert.match(q.plans.invite(), /Add Sheepdog to your AI personal assistant.*<div class="pic"><style>[^]*<div class="pm pm-s" role="img" aria-label="Sheepdog plugs into[^]*Ask Claude or Grok how/);
  assert.doesNotMatch(p.plans.invite(), /class="pm/, 'the picture is not about Claude Code');
  q.all.assistants = { offers: ['claude'], connections: [{ id: 'c1' }] };
  await q.plans.load(); // the page is in front again
  await settle();
  assert.equal(q.plans.invite(), '', 'connected on the setup page meanwhile');
  await p.invite();
  assert.deepEqual([p.plans.invite(), p.sent.map((s) => s.path)], ['', ['assistants/not-now']]);
});

test('the picture of the invitation plays once, also when Now is drawn again or its place was hidden', () => {
  const on = {}, playing = [{ playState: 'running' }];
  const picture = () => { const c = new Set(); return { classList: c, still: () => c.has('pm-still'), getAnimations: () => playing }; };
  let pm = picture();
  const drawn = playOnce({ addEventListener: (t, f) => { on[t] = f; }, querySelector: () => pm });
  const tell = (type, of = pm) => on[type]({ target: { closest: () => of } });
  drawn();
  tell('animationstart', null);
  drawn();
  assert.equal(pm.still(), false, 'nobody saw it yet');
  tell('animationstart');
  tell('animationend');
  assert.equal(pm.still(), false, 'it stops in the middle');
  playing[0].playState = 'finished';
  tell('animationend');
  assert.equal(pm.still(), true, 'shown again after it was hidden, it plays again');
  pm = picture();
  drawn();
  assert.equal(pm.still(), true, 'drawn again, it plays again');
});
