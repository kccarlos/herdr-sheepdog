// The plan page on /voice: what it sends, and when it lets a person press Start.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createPlans, planPage, planRows } from './plans.js';

const settle = async () => { for (let i = 0; i < 20; i++) await new Promise(setImmediate); };
const PLAN = { id: 'p1', source: 'claude.ai', folder: '/w/webapp', folder_name: 'webapp', title: 'Fix <the> cart', text: 'One.\n\nTwo & three.', done_when: ['tests pass'], state: 'waiting', created_at: '2026-12-22T10:31:00Z', fingerprint: 'f1' };

/** The page in stand-in elements. answers: path → a body, a function, or { http, … } for a refusal. */
function page(answers = {}, { local = false, paired = true, app = {} } = {}) {
  const els = {}, sent = [], said = [];
  const el = () => ({ on: {}, innerHTML: '', textContent: '', open: false, scrollHeight: 900, addEventListener(t, f) { this.on[t] = f; }, showModal() { this.open = true; }, close() { this.open = false; this.on.close(); } });
  const $ = (id) => (els[id] ||= el());
  const all = { plans: { plans: [PLAN] }, 'plans/p1': PLAN, 'plans/p1/check': { recommend: 'agent', reason: 'One small change.' }, spaces: { kinds: [{ kind: 'claude', name: 'Claude Code' }, { kind: 'codex', name: 'Codex' }] }, assistants: { code: 'off' }, ...answers };
  const net = { paired };
  const state = { host: 'studio', userDisconnected: true, appState: { mcp_invite: true, mcp_url: 'http://x/mcp', agents: [{ last_result: {} }], ...app } };
  const plans = createPlans({
    $, local, state, changed() {}, closed() {}, tell: (t) => said.push(t), signIn: async () => net.paired,
    pair: async (code) => (net.paired = code === 'GOOD') ? { ok: true } : { ok: false, message: 'That code did not work.' },
    fetch: async (url, init) => {
      const path = url.slice('/api/'.length);
      if (init.method) sent.push({ path, body: JSON.parse(init.body), key: init.headers['Idempotency-Key'] });
      const a = typeof all[path] === 'function' ? await all[path]() : all[path];
      if (!a) throw new TypeError('Failed to fetch');
      return { ok: !a.http, status: a.http || 200, json: async () => structuredClone(a) };
    },
  });
  const press = async (id, dataset) => { $(id).on.click({ target: { closest: (s) => (Object.keys(dataset).some((k) => s.includes('data-' + k)) ? { dataset } : null) } }); await settle(); };
  return { $, all, sent, said, state, plans, net,
    open: async () => { await settle(); await press('rest', { plan: 'p1' }); },
    pick: (run) => press('plan-dialog', { run }), act: (act) => press('plan-dialog', { act }), invite: () => press('rest', { invite: '' }),
    type: async (value) => { $('plan-dialog').on.submit({ preventDefault() {}, target: { elements: { code: { value } } } }); await settle(); },
    body: () => $('plan-body').innerHTML, bar: () => $('plan-bar').innerHTML,
    canStart: () => /data-act="start">/.test($('plan-bar').innerHTML),
    did: (what) => sent.filter((s) => s.path === 'plans/p1/' + what) };
}

test('the page shows the whole plan as text, and the list only what still waits', () => {
  const html = planPage({ plan: PLAN, run: '', paired: true, kinds: [] }, 'studio');
  assert.match(html, /Fix &lt;the&gt; cart/);
  assert.match(html, /<p class="text">One\.\n\nTwo &amp; three\.<\/p>/);
  const rows = planRows([PLAN, { ...PLAN, id: 'p2', state: 'declined' }, { ...PLAN, id: 'p3', state: 'starting' }]);
  assert.deepEqual([...rows.matchAll(/data-plan="(\w+)"/g)].map((m) => m[1]), ['p1', 'p3']);
  assert.match(rows, /2 plans for you.*nothing runs yet.*was starting/);
});

test('Start turns on with a pick, and sends the words that were on the screen', async () => {
  const p = page();
  await p.open();
  assert.equal(p.canStart(), false, 'nothing is picked for the person');
  await p.pick('agent:codex');
  assert.equal(p.canStart(), true);
  p.all['plans/p1/start'] = { ...PLAN, state: 'started', pane_id: 'w1:p1' };
  await p.act('start');
  assert.deepEqual(p.did('start').map((s) => s.body), [{ fingerprint: 'f1', as: 'agent', kind: 'codex' }]);
  assert.match(p.body(), /Started with one agent/);
  assert.doesNotMatch(p.bar(), /data-act="(start|decline)"/);
  assert.equal(p.plans.rows(), '');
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
});

test('an unpaired browser reads the plan and pairs here: no start check runs before that', async () => {
  const p = page({}, { local: true, paired: false });
  await p.open();
  assert.match(p.body(), /Two &amp; three/);
  assert.match(p.bar(), /Pair this browser to start it/);
  assert.doesNotMatch(p.bar(), /data-act="(start|decline)"/);
  assert.equal(p.did('check').length, 0);
  await p.type('BAD');
  assert.match(p.bar(), /That code did not work/);
  await p.type('GOOD');
  assert.equal(p.did('check').length, 1);
  assert.match(p.bar(), /data-act="decline"/);
  // Removed on the computer meanwhile: the form comes back, and pairing brings the buttons back.
  Object.assign(p.all, { 'plans/p1/decline': { http: 403, code: 'proof_required', error: 'proof_required' } });
  await p.act('decline');
  assert.match(p.bar(), /Pair this browser/);
  await p.type('GOOD');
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
  assert.match(q.plans.invite(), /Add Sheepdog to your AI personal assistant.*Ask Claude Duet or Grok Bot how/);
  await p.invite();
  assert.deepEqual([p.plans.invite(), p.sent.map((s) => s.path)], ['', ['assistants/not-now']]);
});
