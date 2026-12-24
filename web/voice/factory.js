// The factory in the /voice app: every project, one project, and the dialog
// that starts, stops and tells. The question card, the call and the field stay
// ui.js's; the graph, the log and the settings stay on /factory.

import { createAskFlow } from '../factory/asks.js';
import { goalTitle } from '../factory/goal.js';
import { canStop } from '../factory/project.js';
import { esc, renderMarkdown } from '../static/markdown.js';
import { newIdempotencyKey } from './approvals.js';
import { progress } from './model.js';
import { avatar, h2, icon, projectRow, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const ACT_MS = 60_000; // the start checks run on the computer
const SETTLE_MS = 700; // a second tap on the button that opened the dialog
const STATES = { running: 'Working', stopped: 'Stopped', finished: 'Finished' };
const STAGES = { owner_gate: 'Needs your approval', owner_answer: 'Waits for you', blocked_or_failed: 'Blocked', ci: 'Waits for its checks', working: 'Working', waiting_on_dep: 'Waits for others', queued: 'Queued', done: 'Done' };
const YOURS = ['owner_gate', 'owner_answer', 'blocked_or_failed'];
const STEPS = { done: 'done', now: 'now', todo: 'to come', skipped: 'skipped', ended: 'ended' };
const QUOTA = 'This runs agents on your model accounts and uses their quota.';
const button = (act, text, quiet = ' quiet') => `<button class="pill2${quiet}" data-factory="${act}">${text}</button>`;

function taskRow(t, running) {
  const look = t.stage === 'done' ? ['d', 'check'] : YOURS.includes(t.stage) ? ['b', 'ask'] : running && ['working', 'ci'].includes(t.stage) ? ['w', 'work'] : ['', 'off'];
  const steps = (t.steps || []).map((s) => `<li${s.state === 'now' ? ' aria-current="step"' : ''}>${esc(s.name)}<span class="mu">, ${esc(s.text || STEPS[s.state] || s.state)}</span></li>`).join('');
  return `<details class="task" data-d="t-${esc(encodeURIComponent(t.ref))}"><summary class="row" data-f="${esc(t.ref)}">${avatar(...look)}<span class="grow"><b>${esc(t.title || t.ref)}</b><span class="mu sm">${esc(t.why_waiting || STAGES[t.stage] || t.stage || '')}</span></span>${icon('chev')}</summary>`
    + `<div class="card-body">${steps ? `<ol>${steps}</ol>` : ''}${t.brief ? renderMarkdown(t.brief) : ''}${steps || t.brief ? '' : '<p class="mu">Nothing to show yet.</p>'}</div></details>`;
}

function fold(name, tasks, text) {
  return tasks.length ? `<details class="tasks" data-d="${name}"><summary class="row" data-f="${name}"><span class="grow">${text}</span>${icon('chev')}</summary>${tasks.map((t) => taskRow(t)).join('')}</details>` : '';
}

/** Every project: what works first, what is finished last. */
export function listPage(projects, demo = false) {
  const last = (p) => ['running', 'stopped', 'finished'].indexOf(p.state);
  return (projects.length ? [...projects].sort((a, b) => last(a) - last(b)).map(projectRow).join('')
    : '<p class="hero mu">Say what you want built, and in which folder. A coordinator plans the tasks, other agents build and check them, and you decide.</p>')
    + (demo ? '' : `<p class="acts">${button('start', 'New project', '')}</p>`);
}

/** One project. tasks: null until they were read. coordinator: its agent, when it runs. */
export function projectPage(p, { tasks = null, trouble = '', coordinator } = {}) {
  const { done, total } = progress(p);
  const by = (...stages) => (tasks || []).filter((t) => stages.includes(t.stage));
  const next = by('queued', 'waiting_on_dep'), ended = by('done');
  const now = (tasks || []).filter((t) => !next.includes(t) && !ended.includes(t)).sort((a, b) => YOURS.includes(b.stage) - YOURS.includes(a.stage));
  const words = String((coordinator?.journal || []).at(-1)?.last_assistant || coordinator?.last_result?.spoken || '').trim();
  const running = p.state === 'running';
  const title = goalTitle(p.goal, p.id);
  return `<p class="goal">${esc(title)}</p>${String(p.goal || '').trim() === title ? '' : `<details data-d="goal"><summary class="more" data-f="goal">The whole goal</summary><div class="card-body">${renderMarkdown(p.goal || '')}</div></details>`}`
    + (total ? `<p class="mu sm">${done} of ${total} tasks done</p><div class="bar"><i style="width:${Math.round(done / total * 100)}%"></i></div>` : '')
    + (p.alert?.cause ? `<p class="warn">${p.blocked ? '<b>No agent can start.</b> ' : ''}${esc(p.alert.cause)}${p.alert.fix ? `<br>${esc(p.alert.fix)}` : ''}</p>` : '')
    + (p.goal_undelivered ? '<p class="warn">The coordinator did not get the new goal. Give it the goal again.</p>' : '')
    + `<p class="acts">${running ? button('say', 'Tell the coordinator') : ''}${button('goal', p.state === 'finished' ? 'Reopen with a new goal' : 'New goal')}${canStop(p) ? button('stop', 'Stop') : p.state === 'stopped' ? button('resume', 'Resume') : ''}</p>`
    + (words ? h2('The coordinator said') + `<div class="card-body words">${renderMarkdown(words)}</div>` : '')
    + (trouble ? `<p class="bad">${esc(trouble)}</p>` : tasks ? '' : '<p class="hero mu">Reading the tasks</p>')
    + (tasks && !tasks.length ? `<p class="hero mu">No tasks yet. ${p.blocked ? 'Nothing can start until this is solved.' : !running ? '' : p.plan ? 'The coordinator plans from your plan.' : 'The coordinator talks it over with you, and plans when you tell it to start.'}</p>` : '')
    + (now.length ? h2(running ? 'In work' : 'Begun') + now.map((t) => taskRow(t, running)).join('') : '')
    + fold('next', next, `<b>${next.length}</b> ${now.length ? 'more wait for these' : 'not started'}`) + fold('done', ended, `<b>${ended.length} done</b>, last: ${esc(ended.at(-1)?.title || '')}`)
    + (p.folder ? `<p class="mu sm folder">${esc(p.folder)}</p>` : '')
    + `<p><a class="more" href="/factory#${esc(encodeURIComponent(p.id))}" target="_blank" rel="noopener">Graph, log and settings</a></p>`;
}

// What the dialog asks: the words it needs, and where they go.
const ASKS = {
  start: { title: () => 'New project', text: 'Pick a git repository that is on GitHub. ' + QUOTA, label: 'What do you want?', yes: () => 'Start', done: 'Started. The coordinator asks you before it plans.', to: (p, words, folder) => ['start', { folder, goal: words }] },
  goal: { title: (p) => (p.state === 'finished' ? 'Reopen with a new goal' : 'New goal'), text: 'The folder and the settings stay as they are. ' + QUOTA, label: 'New goal', yes: (p) => (p.state === 'running' ? 'Give it this goal' : 'Start with this goal'), done: 'The coordinator has the new goal.', to: (p, words) => ['start', { folder: p.folder, goal: words }] },
  say: { title: () => 'Tell the coordinator', text: 'It reads this in its terminal.', label: 'Your words', yes: () => 'Send', done: 'Sent to the coordinator.', to: (p, words) => [encodeURIComponent(p.id) + '/say', { text: words }] },
  resume: { title: (p) => `Resume ${p.name}?`, text: 'It goes on with the same goal. ' + QUOTA, yes: () => 'Resume', done: 'Resumed.', to: (p) => ['start', { folder: p.folder, goal: p.goal }] },
  stop: { title: (p) => `Stop ${p.name}?`, text: (p) => (p.state === 'finished' ? 'Its last running agent ends now. The project stays finished.' : 'Its running agents end now. Resume goes on with the same goal.'), yes: () => 'Stop the project', done: 'Stopped.', to: (p) => ['stop', { project: p.id }] },
};

const store = { get: (k) => { try { return sessionStorage.getItem('factory.' + k) || ''; } catch (_) { return ''; } }, set: (k, v) => { try { sessionStorage.setItem('factory.' + k, v); } catch (_) { /* for this dialog only */ } } };

export function createFactory({ state, read, authedFetch, authDeps, tell, fail, changed }) {
  let id = null; // null: another screen; '': every project
  let tasks = null, trouble = '', readFor = null, reading = false;
  let notice = '', fresh = false; // how the last request ended; fresh until a page has shown it
  let ask = null; // what the open dialog is about
  let last = { sent: '', key: '' }; // kept while no answer came: the same request again is not done twice
  const deps = authDeps();
  const flow = createAskFlow({ ...deps, fetch: (url, init) => (url.startsWith('/api/factory/') ? authedFetch(url, { ...init, headers: { ...init.headers, 'Idempotency-Key': last.key } }, ACT_MS) : deps.fetch(url, init)) });
  const host = () => state.host || 'Your computer';
  const projects = () => state.appState?.factory || [];
  const project = () => projects().find((p) => p.id === id);

  function open(to) {
    if (to === id) return;
    [id, tasks, trouble, readFor] = [to, null, '', null];
    if (!fresh) notice = '';
  }

  /** Reads the tasks again whenever the state was read again. */
  async function load() {
    if (reading || readFor === state.appState || state.offline) return;
    reading = true;
    readFor = state.appState;
    const of = id;
    const got = await read(`/api/factory/projects/${encodeURIComponent(of)}/graph`).catch(() => null);
    reading = false;
    if (of !== id) return void (id && changed());
    if (got) tasks = got.tasks || [];
    trouble = got ? '' : 'The tasks could not be read. Sheepdog tries again.';
    changed();
  }

  function paint() {
    if (id === null) return;
    fresh = false;
    const p = project();
    const gone = id && state.appState && !p;
    $('factory-title').textContent = id ? p?.name || p?.id || (gone ? 'Project gone' : '') : 'Factory';
    $('factory-state').textContent = p ? [p.blocked ? "Can't start" : STATES[p.state] || p.state, p.folder?.split('/').slice(-2).join('/')].filter(Boolean).join(', ') : '';
    put($('factory-body'), () => (notice && !p?.blocked ? `<p class="notice">${esc(notice)}</p>` : '')
      + (!state.appState ? '' : gone ? '<p class="hero mu">This project is not in the factory any more.</p>' : p ? projectPage(p, { tasks, trouble, coordinator: state.appState.agents?.find((a) => a.pane_id === p.coordinator_pane) }) : listPage(projects(), state.appState.demo)));
    if (p) load();
  }

  const failed = (checks) => checks.filter((c) => c.status === 'fail');
  /** What the dialog says under the fields: why it was not done, and the checks that failed. */
  function out(message, checks = []) {
    $('factory-out').innerHTML = (message ? `<p class="bad">${esc(message)}</p>` : '')
      + failed(checks).map((c) => `<p class="sm"><b>${esc(c.name)}</b> ${esc(c.detail || '')}</p>${c.fix ? `<pre>${esc(c.fix)}</pre>` : ''}`).join('')
      + (failed(checks).length ? '<p class="sm"><a class="more" href="/factory' + (ask?.p ? '#' + esc(encodeURIComponent(ask.p.id)) : '') + '" target="_blank" rel="noopener">Use other models, on the factory page</a></p>' : '');
  }
  const draft = (a) => a.what + (a.p?.id || '');
  const folder = () => ($('factory-folder').value === '/' ? $('factory-path').value.trim() : $('factory-folder').value);
  /** The project a new one in this folder would replace the goal of. */
  const taken = (path) => projects().find((p) => p.folder && (path.replace(/\/+$/, '') + '/').startsWith(p.folder + '/'));
  const typing = () => { $('factory-path').hidden = ask?.what !== 'start' || $('factory-folder').value !== '/'; };

  function press(what, at) {
    const q = ASKS[what], p = project();
    if (!q || (what !== 'start' && !p)) return;
    ask = { what, p, at };
    $('factory-ask-title').textContent = q.title(p);
    $('factory-ask-text').textContent = typeof q.text === 'function' ? q.text(p) : q.text;
    $('factory-yes').textContent = q.yes(p);
    $('factory-words-label').textContent = q.label || '';
    $('factory-words-row').hidden = !q.label;
    $('factory-words').value = q.label ? store.get(draft(ask)) : '';
    $('factory-folder-row').hidden = what !== 'start';
    $('factory-code-row').hidden = true;
    out('');
    typing();
    if (what === 'start') folders(ask);
    $('factory-ask').showModal();
    $(what === 'start' ? 'factory-folder' : q.label ? 'factory-words' : 'factory-no').focus(); // Enter alone stops nothing
  }

  async function folders(a) {
    const got = await read('/api/spaces').catch(() => null);
    if (a !== ask) return;
    const paths = [...new Set([...(got?.spaces || []), ...(got?.folders || [])].filter((f) => f.git && f.path && !taken(f.path)).map((f) => f.path))];
    const was = $('factory-folder').value;
    $('factory-folder').innerHTML = '<option value="">Pick a folder</option>' + paths.map((f) => `<option value="${esc(f)}">${esc(f.replace(/^(.*)\/(.+)$/, '$2, in $1'))}</option>`).join('') + '<option value="/">Type its path</option>';
    $('factory-folder').value = was;
    typing();
  }

  async function submit(e) {
    if (e.submitter === $('factory-no')) return; // closes it
    e.preventDefault();
    const a = ask;
    if (!a || a.busy || e.timeStamp - a.at < SETTLE_MS) return;
    const q = ASKS[a.what], words = $('factory-words').value.trim(), yes = q.yes(a.p);
    if (a.what === 'start' && !folder()) return out('Pick a folder first.');
    if (q.label && !words) return out('Write it first.');
    const there = a.what === 'start' && taken(folder());
    if (there && a.known !== folder()) {
      [a.known, a.at] = [folder(), e.timeStamp];
      return out(`This folder already is the project ${there.name}. Press Start again to replace its goal.`);
    }
    const [path, body] = q.to(a.p, words, folder());
    const sent = path + JSON.stringify(body);
    if (last.sent !== sent) last = { sent, key: newIdempotencyKey() };
    a.busy = true;
    out('');
    $('factory-yes').textContent = 'Sending';
    const code = $('factory-code-row').hidden ? '' : $('factory-code').value;
    const paired = $('factory-code-row').hidden ? { ok: true } : await flow.pairWithCode(code).catch(() => ({ message: host() + ' did not answer.' }));
    const r = paired.ok ? await flow.send('/api/factory/projects/' + path, body).catch(() => ({ lost: true })) : paired;
    a.busy = false;
    if (!r.lost && last.sent === sent) last = { sent: '', key: '' };
    if (r.ok && q.label && store.get(draft(a)).trim() === words) store.set(draft(a), '');
    if (r.ok && a.what === 'start') $('factory-folder').value = $('factory-path').value = '';
    const bad = failed(r.results || []), plain = bad.length === 1 && bad[0].name === 'start folder' && bad[0].detail; // it says it all
    const why = plain || (r.ok ? q.done : r.lost ? `${host()} did not answer. Look whether it arrived before you press ${yes} again.` : r.results ? 'Not started: a start check failed. Fix it, then press ' + yes + ' again.' : r.message);
    if (r.ok || a !== ask) { // the dialog may have been closed meanwhile
      if (a === ask) $('factory-ask').close();
      notice = (a.p && a.p.id !== id ? a.p.name + ': ' : '') + why;
      fresh = true;
      if (r.ok || id !== null) tell(notice);
      else fail(notice); // no page of the factory is open to say it
      return changed();
    }
    $('factory-yes').textContent = yes;
    if (paired.ok) $('factory-code-row').hidden = !r.needsPairing;
    out(why, plain ? [] : r.results);
    if (r.needsPairing) $('factory-code').focus();
  }

  $('factory-ask').addEventListener('submit', submit);
  $('factory-ask').addEventListener('close', () => { if (!$('factory-ask').open) ask = null; }); // it comes late: the next may be open already
  $('factory-folder').addEventListener('change', typing);
  $('factory-words').addEventListener('input', () => { if (ask) store.set(draft(ask), $('factory-words').value); });
  return { open, paint, press, id: () => id };
}
