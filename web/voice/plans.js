// Plans that an AI personal assistant or Claude Code handed over (dev/reference/ws-contract.md
// "Plans"): their rows on Now and the page of one, with the rules of the iPhone app's card
// (Plans.swift). Also the invitation to connect one, and the way to the setup page's row.

import { esc } from '../static/markdown.js';
import { such } from '../static/assistants.js';
import { PLUGGED_IN, playOnce } from '../static/plugged-in.js';
import { PAIR_HINT } from '../factory/asks.js';
import { newIdempotencyKey, waitingQuestions } from './approvals.js';
import { adding, createPlanFiles, filesPart, listedFiles, missingNote, onlyOwnFiles } from './planfiles.js';
import { avatar, h2, icon, put } from './screens.js';

const CHANGED = 'The plan or its files changed. Read it again before you press Start.';
const isOpen = (p) => p.state === 'waiting' || p.state === 'starting';
const STATUS = {
  waiting: () => 'Nothing runs yet. It starts only when you press Start.',
  starting: () => 'Sheepdog began to start this plan. Look whether it runs before you press Start.',
  started: (p) => (p.project ? 'Started as a factory project.' : 'Started with one agent.'),
  declined: () => 'Declined. Nothing was started.',
  expired: (p) => `This plan expired. Nothing was started. Ask ${p.source} to send it again.`,
};
const fixOf = (fix) => (fix ? `<pre>${esc(fix)}</pre>` : '');

export function planRows(plans) {
  const open = plans.filter(isOpen);
  return (open.length ? h2(open.length === 1 ? 'A plan for you' : `${open.length} plans for you`, 'you') : '')
    + open.map((p) => `<button class="q min" data-plan="${esc(p.id)}">${avatar('b', 'doc')}<span class="grow"><b class="cut">${esc(p.title)}</b><span class="mu sm">From ${esc(p.source)}, for ${esc(p.folder_name)}: ${p.state === 'starting' ? 'was starting' : 'nothing runs yet'}</span></span>${icon('right')}</button>`).join('');
}

/** The page of one plan. What the assistant wrote is inside .words, and nothing of Sheepdog's is. */
export function planPage(c, host) {
  const p = c.plan;
  if (!p) return c.error ? `<div class="hero"><p role="alert">The plan did not load. ${esc(c.error)}</p><button class="pill2 quiet" data-act="again">Try again</button></div>` : '<p class="hero mu" role="status">Loading the plan…</p>';
  const when = new Date(p.created_at).toLocaleString([], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
  const status = c.unanswered ? 'It is not known yet whether this plan started.' : STATUS[p.state]?.(p) || p.state;
  return (c.changed && isOpen(p) ? `<p class="bad" role="alert">${CHANGED}</p>` : '')
    + `<p class="mu sm"><b>Plan from ${esc(p.source)}</b><br>${esc(host)}, ${esc(when)}<br><code>${esc(p.folder)}</code></p><p>${esc(status)}</p>`
    + `<section class="words" aria-label="The plan’s own words"><p class="mu sm">Written by ${esc(p.source)}</p><h3>${esc(p.title)}</h3><p class="text">${esc(p.text)}</p>${p.done_when?.length ? `<h4>Done when</h4><ul>${p.done_when.map((d) => `<li>${esc(d)}</li>`).join('')}</ul>` : ''}${listedFiles(p)}</section>`
    + filesPart(c)
    + (isOpen(p) && c.paired !== false ? choices(c, host) : '');
}

/** What Start does first for a plan that names a repository, in Sheepdog's words. */
const cloneNote = (p) => (p.repo ? `<p><b>Start clones a GitHub repository.</b><br><code>github.com/${esc(p.repo)}</code><br>into <code>${esc(p.folder)}</code><br><span class="mu sm">If that folder holds this repository already, it is used as it is. Cloning can take up to 5 minutes.</span></p>` : '');

function choices(c, host) {
  return cloneNote(c.plan) + runners(c, host);
}

function runners(c, host) {
  if (!c.kinds) return `<p class="mu" role="status">Checking ${esc(host)}…</p>`;
  const a = c.advice;
  const option = (run, title, note) => `<button class="o${c.run === run ? ' go' : ''}" data-run="${esc(run)}" aria-pressed="${c.run === run}"${c.busy ? ' disabled' : ''}><span class="grow">${esc(title)}<small>${note}</small></span>${c.run === run ? icon('check') : ''}</button>`;
  return h2('How to run it')
    + (a ? `<p>Recommended: ${a.recommend === 'factory' ? 'Factory' : 'One agent'}. ${esc(a.reason)}</p>${fixOf(a.fix)}` : '<p>The start checks did not answer. Sheepdog checks again when you press Start.</p>')
    + `<div class="opts">${option('factory', 'Factory', 'Plans tasks, reviews them and merges what passes')}${c.kinds.map((k) => option('agent:' + k.kind, 'One agent: ' + k.name, 'Works alone in the folder')).join('')}</div>`
    + (c.kinds.length ? '' : `<p class="mu sm">The agents on ${esc(host)} could not be listed, so only Factory is offered.</p>`)
    + (c.message ? `<p class="bad" role="alert">${esc(c.message)}</p>` : '') + (c.checks || []).map((r) => `<p class="sm"><b class="bad">${esc(r.name)}</b> ${esc(r.detail)}</p>${fixOf(r.fix)}`).join('');
}

/** The buttons, fixed below the page: nothing that arrives late moves them under a finger. */
export function planBar(c) {
  const p = c.plan;
  if (!p || (isOpen(p) && c.paired === undefined)) return '';
  const button = (act, text, quiet, off) => `<button class="pill2${quiet ? ' quiet' : ''}" data-act="${act}"${off || c.busy ? ' disabled' : ''}>${text}</button>`;
  if (!isOpen(p)) return button('close', 'Done', p.project) + (p.project ? `<a class="pill2" href="/factory#${esc(encodeURIComponent(p.project))}" target="_blank" rel="noopener">Open</a>` : '');
  if (!c.paired) return `<form><p class="sm"><b>Pair this browser to start it.</b> ${PAIR_HINT}</p><input name="code" value="${esc(c.code || '')}" aria-label="Pairing code or link" placeholder="XXXX-XXXX" autocomplete="one-time-code">${button('pair', 'Pair')}${c.message ? `<p class="bad sm" role="alert">${esc(c.message)}</p>` : ''}</form>`;
  return `<p class="mu sm" tabindex="-1">${adding(c) ? 'Adding files. Start turns on when that is done.' : (c.run ? 'This uses your model quota.' : 'Pick how to run it, then Start turns on.') + (missingNote(c) && ' ' + missingNote(c))}</p>`
    + button('start', c.busy === 'start' ? 'Starting…' : 'Start', false, !c.run || adding(c)) + button('decline', 'Decline', true);
}

/** $: element by id. local: the page is on the computer itself, where the setup page answers.
 * signIn: true when this browser is paired. pair: pairs it with a typed code.
 * tell: says something outside the dialog, where a screen reader hears nothing while the dialog is open. */
export function createPlans({ $, fetch, local, signIn, pair, state, changed, tell, closed, tooSoon, showError }) {
  let list = null, web = null, inviteEnded = false; // web: GET /api/assistants
  let card = null; // the plan on the screen, what was picked and what the daemon said
  let barAt = 0; // when its buttons last changed
  let picking = 0; // the entry of the plan's list a file is picked for, 0 for none
  const host = () => state.host || 'your computer';

  async function call(path, body, { ms, key, method, form, signal } = {}) {
    const r = await fetch('/api/' + path, form ? { method: 'POST', body: form, signal } : method ? { method } : body ? { method: 'POST', headers: { 'Content-Type': 'application/json', ...(key && { 'Idempotency-Key': key }) }, body: JSON.stringify(body) } : { cache: 'no-store', signal }, ms);
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(data.error || `Sheepdog refused (${r.status}).`), { status: r.status, code: data.code, results: data.results });
    return data;
  }

  function paint(c) {
    if (c !== card) return;
    put($('plan-body'), () => planPage(c, host()));
    if (put($('plan-bar'), () => planBar(c))) barAt = performance.now();
  }

  /** Reads the plan. Other words need a new look and a new pick. */
  async function read(c, removed) {
    try {
      take(c, await call('plans/' + encodeURIComponent(c.id)), removed);
    } catch (e) {
      c.error = e.status ? e.message : `${host()} does not answer.`;
      paint(c);
    }
  }

  /** removed: the number of the file this page took out. */
  function take(c, p, removed) {
    const own = c.plan && onlyOwnFiles(c, p, removed);
    if (c.plan && c.plan.fingerprint !== p.fingerprint && !own) Object.assign(c, { changed: true, run: '', again: false, message: '', checks: [] });
    else if (!isOpen(p) || own) Object.assign(c, { message: '', checks: [] });
    else if (c.unanswered) c.message = p.state === 'waiting' ? 'Not started. Press Start again.' : '';
    show(c, p);
  }

  const files = createPlanFiles({ call, paint, take, read, host, tell: (c, text) => { if (c === card) $('plan-news').textContent = text; } });

  function show(c, p) {
    if (c === card && c.plan && c.plan.state !== p.state) $('plan-news').textContent = STATUS[p.state]?.(p) || p.state;
    Object.assign(c, { plan: p, unanswered: false });
    if (c === card) $('plan-folder').textContent = p.folder_name;
    list = (list || []).map((x) => (x.id === p.id ? { ...x, state: p.state } : x));
    paint(c);
    changed();
  }

  /** The start checks run on the computer, so only for a card a person has open, once. */
  async function prepare(c) {
    if (!c.plan || !isOpen(c.plan)) return;
    c.paired = !local || await signIn();
    paint(c);
    if (!c.paired || c.kinds) return;
    const [advice, spaces] = await Promise.all([
      call(`plans/${encodeURIComponent(c.id)}/check`, {}, { ms: 45000 }).catch(() => null),
      call('spaces').catch(() => ({})),
    ]);
    Object.assign(c, { advice, kinds: spaces.kinds || [] });
    paint(c);
  }

  async function open(id) {
    const c = card = { id, run: '', uploads: [] };
    $('plan-folder').textContent = $('plan-news').textContent = '';
    paint(c);
    if (!$('plan-dialog').open) $('plan-dialog').showModal();
    await read(c);
    await prepare(c);
  }

  async function act(c, action) {
    if (c.busy || (action === 'start' && adding(c))) return;
    const [as, kind] = c.run.split(':');
    const body = action === 'start' ? { fingerprint: c.plan.fingerprint, repo: c.plan.repo, files: c.plan.added?.length || undefined, as, kind, again: c.again || undefined } : {};
    // Kept after no answer came: a second press must not start the plan twice.
    if (action === 'start' && c.sent !== JSON.stringify(body)) Object.assign(c, { sent: JSON.stringify(body), key: newIdempotencyKey() });
    Object.assign(c, { busy: action, changed: false, message: '', checks: [] });
    paint(c);
    try {
      const p = await call(`plans/${encodeURIComponent(c.id)}/${action}`, body, { ms: action !== 'start' ? 15000 : c.plan.repo ? 420000 : 60000, key: action === 'start' ? c.key : '' });
      c.busy = '';
      show(c, p);
      if (action === 'decline' && c === card) $('plan-dialog').close();
      if (c !== card) tell(STATUS[p.state](p));
    } catch (e) {
      c.busy = '';
      failed(c, action, e);
      if (c !== card) showError(`Plan “${c.plan.title}”: ${c.message || 'Not done: this browser is not paired any more.'}`);
      await read(c);
    }
    if (c === card) $('plan-body').scrollTop = c.message ? $('plan-body').scrollHeight : 0;
  }

  function failed(c, action, e) {
    const not = action === 'start' ? 'Not started: ' : 'Not declined: ';
    if (e.status) c.sent = '';
    if (e.code === 'proof_required') c.paired = false;
    else if (e.results) Object.assign(c, { checks: e.results.filter((r) => r.status === 'fail'), message: 'Not started: a start check failed. Fix it, then press Start again.' });
    else if (e.code) Object.assign(c, { again: e.code === 'start_unclear', message: e.code === 'plan_changed' ? CHANGED : e.message });
    else if (e.status) c.message = not + e.message;
    else if (action === 'start') Object.assign(c, { unanswered: true, message: `${host()} did not answer, so the plan may have started. Look there before you press Start again.` });
    else c.message = `${not}${host()} did not answer. Press Decline again.`;
  }

  async function pairHere(c, code) {
    if (c.busy) return;
    Object.assign(c, { busy: 'pair', message: '', code });
    paint(c);
    const r = await pair(code).catch((e) => ({ message: 'Not paired: ' + e.message }));
    Object.assign(c, { busy: '', message: r.ok ? '' : r.message, code: r.ok ? '' : code });
    if (r.ok) await prepare(c);
    paint(c);
    if (!r.ok && c === card) $('plan-bar').querySelector('[name=code]')?.focus();
  }

  /** Reads the list, and the open card when another device started or declined it.
   * Also what is connected: the person may come back from the setup page. */
  async function load() {
    if (local) readWeb();
    try { list = (await call('plans')).plans || []; } catch (_) { return; }
    changed();
    const c = card;
    if (c?.plan && !c.busy && list.find((p) => p.id === c.id)?.state !== c.plan.state) await read(c);
  }

  function invite() {
    const app = state.appState;
    if (!web || web.connections?.length || inviteEnded || !app?.mcp_invite || !list || list.length || state.offline || !state.userDisconnected || waitingQuestions(app).length || !app.agents?.some((a) => a.last_result)) return '';
    const [title, whom] = web.offers ? ['Add Sheepdog to your AI personal assistant', `Ask ${such(web)} how your herdr agents are doing, wherever you are`] : ['Add Sheepdog to Claude Code', 'Ask it how your herdr agents are doing'];
    return `<section class="q gone invite" aria-label="${title}"><p class="t">${title}</p>${web.offers ? `<div class="pic">${PLUGGED_IN}</div>` : ''}<p class="mu">${esc(whom)}. Work out an idea with it, and Sheepdog gets your herdr agents to build it, once you press Start.</p><div class="acts"><a class="pill2" href="/setup#assistants" target="_blank" rel="noopener" data-invite>${web.offers ? 'Connect' : 'Show how'}</a><button class="pill2 quiet" data-invite>Not now</button></div></section>`;
  }

  $('rest').addEventListener('click', (e) => {
    const row = e.target.closest('[data-plan]');
    if (row) open(row.dataset.plan);
    if (!e.target.closest('[data-invite]')) return;
    inviteEnded = true;
    call('assistants/not-now', {}).catch(() => {}); // not saved: it comes back with the next visit
    setTimeout(changed, 0); // after the link has opened
  });
  $('plan-dialog').addEventListener('click', (e) => {
    if (tooSoon(e, barAt) && e.target.closest('#plan-bar')) return e.preventDefault(); // Decline comes where Pair was
    const { act: action, run, file, n } = e.target.closest('[data-act], [data-run], [data-file]')?.dataset || {};
    if (file === 'add') {
      picking = Number(n);
      $('plan-file').multiple = !picking;
      $('plan-file').click();
    } else if (file) files.pressed(card, file, Number(n));
    else if (run) {
      const at = barAt;
      card.run = run;
      paint(card);
      barAt = at; // Start turned on where it was: the next press means it
    } else if (action === 'again') open(card.id);
    else if (action === 'close') $('plan-dialog').close();
    else if (action === 'start' || action === 'decline') act(card, action);
  });
  $('plan-dialog').addEventListener('submit', (e) => {
    if (!e.target.elements.code) return; // the back button's form closes it
    e.preventDefault();
    pairHere(card, e.target.elements.code.value);
  });
  $('plan-file').addEventListener('change', (e) => {
    const picked = [...e.target.files];
    e.target.value = ''; // the same file can be picked again
    files.add(card, picked, picking);
  });
  $('plan-dialog').addEventListener('close', () => {
    const cut = card ? files.close(card) : [];
    if (cut.length && card.plan.state === 'waiting') showError(`Not added to the plan “${card.plan.title}”, because it was closed: ${cut.join(', ')}`);
    card = null;
    closed();
  });

  function readWeb() {
    fetch('/api/assistants', { cache: 'no-store' }).then((r) => r.json()).then((a) => {
      web = a;
      $('assistants-link').textContent = a.code === 'off' ? 'Claude Code' : 'AI personal assistants';
      $('assistants-link').hidden = a.code === 'off' && !state.appState?.mcp_url;
      changed();
    }).catch(() => {});
  }
  load();
  return { load, invite, drawn: playOnce($('rest')), rows: () => planRows(list || []) };
}
