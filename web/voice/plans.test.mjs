// The plan page on /voice: what it sends, and when it lets a person press Start.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { playOnce } from '../static/plugged-in.js';
import { createPlans, planPage, planRows } from './plans.js';

const settle = async () => { for (let i = 0; i < 20; i++) await new Promise(setImmediate); };
const PLAN = { id: 'p1', source: 'claude<b>.ai', folder: '/w/webapp', folder_name: 'webapp', title: 'Fix <the> cart', text: 'One.\n\nTwo & three.', done_when: ['tests <i>pass'], state: 'waiting', created_at: '2026-12-22T10:31:00Z', fingerprint: 'f1' };

/** The page in stand-in elements. answers: path → a body, a function, or { http, … } for a refusal. */
function page(answers = {}, { local = false, paired = true, app = {} } = {}) {
  const els = {}, sent = [], said = [], shown = [], focused = [];
  const el = () => ({ on: {}, innerHTML: '', textContent: '', open: false, scrollHeight: 900, querySelector: (s) => ({ focus() { focused.push(s); } }), addEventListener(t, f) { this.on[t] = f; }, showModal() { this.open = true; }, close() { this.open = false; this.on.close(); } });
  const $ = (id) => (els[id] ||= el());
  const all = { plans: { plans: [PLAN] }, 'plans/p1': PLAN, 'plans/p1/check': { recommend: 'agent', reason: 'One small change.' }, spaces: { kinds: [{ kind: 'claude', name: 'Claude Code' }, { kind: 'codex', name: 'Codex' }] }, assistants: { code: 'off' }, ...answers };
  const net = { paired };
  const state = { host: 'studio', userDisconnected: true, appState: { mcp_invite: true, mcp_url: 'http://x/mcp', agents: [{ last_result: {} }], ...app } };
  const plans = createPlans({
    $, local, state, changed() {}, closed() {}, tell: (t) => said.push(t), showError: (t) => shown.push(t), tooSoon: (e, at) => e.timeStamp - at < 700, signIn: async () => net.paired,
    pair: async (code) => (net.paired = code === 'GOOD') ? { ok: true } : { ok: false, message: 'That code did not work.' },
    fetch: async (url, init) => {
      const path = url.slice('/api/'.length);
      if (init.method) sent.push({ path, body: JSON.parse(init.body), key: init.headers['Idempotency-Key'] });
      const a = typeof all[path] === 'function' ? await all[path]() : all[path];
      if (!a) throw new TypeError('Failed to fetch');
      return { ok: !a.http, status: a.http || 200, json: async () => structuredClone(a) };
    },
  });
  const press = async (id, dataset, after = 1000) => { $(id).on.click({ timeStamp: performance.now() + after, preventDefault() {}, target: { closest: (s) => ((s === '#plan-bar' ? 'act' in dataset : Object.keys(dataset).some((k) => s.includes('data-' + k))) ? { dataset } : null) } }); await settle(); };
  return { $, all, sent, said, shown, focused, state, plans, net,
    open: async () => { await settle(); await press('rest', { plan: 'p1' }); },
    pick: (run) => press('plan-dialog', { run }), act: (act, after) => press('plan-dialog', { act }, after), invite: () => press('rest', { invite: '' }),
    // Typed behind what the field holds, unless it is cleared first.
    type: async (text, { clear = false } = {}) => { const has = /name="code" value="([^"]*)"/.exec($('plan-bar').innerHTML)[1]; $('plan-dialog').on.submit({ preventDefault() {}, target: { elements: { code: { value: (clear ? '' : has) + text } } } }); await settle(); },
    body: () => $('plan-body').innerHTML, bar: () => $('plan-bar').innerHTML,
    canStart: () => /data-act="start">/.test($('plan-bar').innerHTML),
    did: (what) => sent.filter((s) => s.path === 'plans/p1/' + what) };
}

test('the page shows the whole plan as text, and the list only what still waits', () => {
  const html = planPage({ plan: PLAN, run: '', paired: true, kinds: [] }, 'studio');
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
  assert.doesNotMatch(planPage({ plan: PLAN, run: '', paired: true, kinds: [] }, 'studio'), /clones/);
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
  assert.match(p.body(), /The plan changed\. Read it again.*Other words\./s);
  assert.equal(p.canStart(), false);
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
