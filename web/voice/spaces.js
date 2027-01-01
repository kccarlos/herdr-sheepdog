// Spaces in the /voice app: every space, one space, and the dialog that starts
// an agent, opens a space, names, closes and runs. A space is a folder that is
// open on the computer, with its agents and shells. ui.js says which one shows.

import { esc } from '../static/markdown.js';
import { newIdempotencyKey } from './approvals.js';
import { clock } from './model.js';
import { avatar, h2, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const SETTLE_MS = 700; // a second tap this soon is not a yes
const WAIT_MS = 100_000; // the computer gives an agent 60 s to start, and all of it 90 s
const TYPED = '/'; // the Model option for a name of your own; no model name is only a slash
const remembered = (kind) => 'newAgent.model.' + kind;

const last = (path) => String(path || '').split('/').filter(Boolean).at(-1) || '';
const button = (what, text, more = '', cls = 'quiet') => '<button class="pill2 ' + cls + '" data-space="' + what + '"' + more + '>' + esc(text) + '</button>';
const hero = (text) => '<p class="hero mu">' + esc(text) + '</p>';
const and = (names) => (names.length < 2 ? names.join('') : names.slice(0, -1).join(', ') + ' and ' + names.at(-1));
const LOOK = { working: ['w', 'work'], blocked: ['b', 'ask'], done: ['d', 'check'] };
const STATE = { working: 'Working', blocked: 'Waits for an answer', done: 'Done', idle: 'Idle' };

/** "2 agents, 1 waits for you, on main" */
export function lineOf(s) {
  const n = s.agents.length, waits = s.agents.filter((a) => a.state === 'blocked').length;
  return [n ? n + (n === 1 ? ' agent' : ' agents') : 'No agents', waits && waits + (waits === 1 ? ' waits for you' : ' wait for you'), s.branch && 'on ' + s.branch].filter(Boolean).join(', ');
}

/** What closing a space ends, and with it its worktree; the computer refuses while an agent is busy. */
export function closeText(s, removed = false) {
  const n = s.shells.length;
  const ends = [s.agents.length && 'stops ' + and(s.agents.map((a) => a.name)), n && 'closes ' + (n === 1 ? 'its shell' : 'its ' + n + ' shells')].filter(Boolean);
  return 'This ' + (ends.join(' and ') || 'closes the space') + (removed ? '. Its folder is deleted. The branch stays.' : '. The folder and its files stay.');
}
/** The computer's own words, without the name of the error before them. */
const plain = (error) => { const t = error.replace(/^(bad request|not permitted|an agent is busy there): /, ''); return t[0].toUpperCase() + t.slice(1); };
const busyIn = (s) => s.agents.filter((a) => /^(working|blocked)$/.test(a.state)).map((a) => a.name);

const WINDOWS = { 300: '5 hours', 10080: 'Week' }; // by their minutes
/** " · as of 3 hours ago" for numbers of an hour ago or more, else "". */
function asOf(at, now) {
  const hours = Math.floor((now - Date.parse(at)) / 3_600_000), days = Math.floor(hours / 24);
  const ago = (n, unit) => ' · as of ' + n + ' ' + unit + (n === 1 ? '' : 's') + ' ago';
  return days > 0 ? ago(days, 'day') : hours > 0 ? ago(hours, 'hour') : '';
}
/** "5 hours: 62% left, resets 3:45 PM · Week: 81% left, resets Mon": what the computer says is left of a subscription. A limit of one model shows only when that model is picked. */
export function usageLine(got, model, now) {
  const line = (got?.windows || []).filter((w) => WINDOWS[w.minutes] && Date.parse(w.resets_at) > now && (!w.model || model.toLowerCase().includes(w.model.toLowerCase()))).map((w) => {
    const at = Date.parse(w.resets_at);
    return WINDOWS[w.minutes] + (w.model ? ', ' + w.model : '') + ': ' + w.left + '% left, resets ' + (at - now < 86_400_000 ? clock(at) : new Date(at).toLocaleDateString([], { weekday: 'short' }));
  }).join(' · ');
  return line && line + asOf(got.windows[0].as_of, now);
}

const noAccess = (list = []) => {
  const denied = list.filter((b) => b.reason !== 'slow').map((b) => b.path);
  return denied.length ? '<p class="warn sm">Your computer does not let Sheepdog read ' + esc(and(denied)) + '. Allow it there.</p>' : '';
};
const row = (s, note) => '<button class="row" data-go="spaces/' + esc(encodeURIComponent(s.id)) + '">' + avatar('', 'dir') + '<span class="grow"><b class="cut">' + esc(s.name) + '</b><span class="mu cut">' + esc(note) + '</span></span></button>';

export function listPage(got) {
  return '<p class="acts">' + button('agent', 'New agent', '', '') + button('space', 'New space') + '</p>' + noAccess(got.needs_access)
    + (got.spaces.map((s) => row(s, lineOf(s))).join('') || hero('No spaces yet. A space is a folder that is open on your computer, with its agents.'));
}

/** One space. trees: the checkouts of its repository, {failed}, or null while they are read. core: herdr-core can only start agents in it. */
export function spacePage(s, trees, spaces = [], core = false) {
  const others = (trees?.worktrees || []).filter((w) => w.path !== s.path && !w.is_bare && !w.is_prunable);
  const tree = (w) => {
    const open = spaces.find((x) => x.id === w.open_workspace_id);
    const name = w.branch || w.label || last(w.path);
    return open ? row(open, 'Open, on ' + name) : '<div class="row"><span class="grow"><b class="cut">' + esc(name) + '</b><span class="mu cut">' + esc(last(w.path)) + '</span></span>' + (s.worktree ? '' : button('open', 'Open', ' data-path="' + esc(w.path) + '" aria-label="' + esc('Open ' + name) + '"')) + '</div>';
  };
  return '<p class="mu sm path">' + esc(s.path) + '</p><p class="acts">' + button('agent', 'New agent here', '', '') + (core ? '' : button('rename', 'Rename') + button('close', 'Close')) + '</p>'
    + h2('Agents') + (s.agents.map((a) => '<button class="row" data-agent="' + esc(a.pane_id) + '">' + avatar(...(LOOK[a.state] || ['', 'off'])) + '<span class="grow"><b class="cut">' + esc(a.name) + '</b><span class="mu cut">' + esc([STATE[a.state], a.title].filter(Boolean).join(', ')) + '</span></span></button>').join('') || '<p class="mu">None here now.</p>')
    + (core ? '' : h2('Commands') + s.commands.map((c) => '<div class="row"><span class="grow"><b class="cut">' + esc(c.name) + '</b><code class="mu cut">' + esc(c.command) + '</code></span>' + button('forget', 'Delete', ' data-cid="' + esc(c.id) + '" aria-label="' + esc('Delete ' + c.name) + '"') + button('start', 'Run', ' data-cid="' + esc(c.id) + '" aria-label="' + esc('Run ' + c.name) + '"') + '</div>').join('')
    + '<p class="acts">' + button('run', 'Run a command') + button('save', 'Save a command') + '</p>'
    + (!s.git ? '' : h2('Worktrees') + (!trees ? '<p class="mu">Reading</p>' : trees.failed ? '<p class="bad">' + esc(trees.failed) + '</p>' : others.map(tree).join('') || '<p class="mu">No others of this repository.</p>')
      + (s.worktree ? '<p class="acts">' + button('remove', 'Remove this worktree') + '</p>' : '')));
}

// What the dialog asks: its fields, and where they go. done: what is said after it.
const ASKS = {
  agent: { title: () => 'New agent', rows: ['where', 'kind', 'model', 'effort', 'branch', 'words'], yes: 'Start', doing: 'Starting', to: (f) => ['/api/agents', { kind: f.kind, ...(f.model && { model: f.model }), ...(f.effort && { effort: f.effort }), [f.space && !f.branch ? 'space' : 'dir']: f.branch ? f.path || f.dir : f.space || f.dir, ...(f.branch && { worktree: { branch: f.branch } }), ...(f.words && { text: f.words }) }] },
  space: { title: () => 'New space', text: () => 'It opens the folder, without an agent yet.', rows: ['where'], yes: 'Open', doing: 'Opening', to: (f) => ['/api/spaces', { dir: f.dir }] },
  rename: { title: (s) => 'Rename ' + s.name, rows: ['name'], yes: 'Rename', to: (f, at) => [at + '/rename', { name: f.name }] },
  close: { title: (s) => 'Close ' + s.name + '?', text: closeText, yes: 'Close it', to: (f, at) => [at + '/close', {}], leaves: true },
  remove: { title: (s) => 'Remove the worktree ' + s.name + '?', text: (s) => closeText(s, true), yes: 'Remove it', to: (f, at, a) => [at + '/worktree/remove', a.force ? { force: true } : {}], leaves: true },
  forget: { title: (s, c) => 'Delete the command ' + c.name + '?', yes: 'Delete it', to: (f, at, a) => [at + '/commands/' + encodeURIComponent(a.command.id), undefined, 'DELETE'], done: 'Deleted.' },
  run: { title: () => 'Run a command', text: (s) => 'It runs in a new tab of ' + s.name + ' on your computer.', rows: ['line'], yes: 'Run', to: (f, at) => [at + '/run', { command: f.line }], done: 'It runs in a new tab.' },
  save: { title: () => 'Save a command', rows: ['name', 'line'], yes: 'Save', to: (f, at) => [at + '/commands', { name: f.name, command: f.line }], done: 'Saved.' },
};
const NEEDS = { where: 'Pick a folder first.', kind: 'No agent to start was found on your computer. Install Claude Code, Codex or another one first.', name: 'Give it a name first.', line: 'Write the command first.' };

export function createSpaces({ state, read, act, authedFetch, go, note, fail, tell, refresh, changed }) {
  let id = null; // null: another screen; '': every space
  let got = null, trouble = '', trees = null, readFor = null, no = 0; // only the newest reading counts
  let ask = null, busy = false; // what the open dialog is about; a button of the page is at work
  let modelFor = ''; // the kind and names the Model row is filled for: what is picked stays while they do
  let earlier = {}; // the conversations from before, as earlierList (screens.js) takes them
  let sent = '', key = ''; // kept while no answer came: the same request again is not done twice
  const host = () => state.host || 'Your computer';
  const space = (of = id) => got?.spaces.find((s) => s.id === of);
  const core = () => state.appState?.herdr_backend === 'hc';
  const at = (s) => '/api/spaces/' + encodeURIComponent(s.id);
  const lost = () => host() + ' did not answer. Look whether it happened before you try again.';

  function open(to) {
    if (to === id) return;
    [id, trees, readFor] = [to, null, null];
  }

  async function load() {
    const mine = ++no, of = id;
    const next = await read('/api/spaces').catch(() => null);
    if (mine !== no) return;
    if (next) got = next;
    trouble = next ? '' : 'The spaces could not be read.';
    const s = space(of);
    changed();
    if (!s?.git || core()) return;
    const list = await read(at(s) + '/worktrees').catch(() => null);
    if (mine !== no) return;
    trees = list || { failed: 'The worktrees could not be read.' };
    changed();
  }

  function paint() {
    if (id === null) return;
    const now = state.offline ? null : JSON.stringify((state.appState?.agents || []).map((a) => [a.pane_id, a.state])); // an agent came, went or turned
    if (now && now !== readFor && !document.hidden) load();
    readFor = now;
    const s = id && space();
    $('spaces-title').textContent = id ? s?.name || 'Space' : 'Spaces';
    $('spaces-state').textContent = s ? lineOf(s) : '';
    put($('spaces-body'), () => (!got ? (state.offline || trouble ? hero(state.offline ? host() + ' does not answer.' : trouble) + (state.offline ? '' : '<p class="acts">' + button('again', 'Try again') + '</p>') : hero('Reading'))
      : !id ? listPage(got) : s ? spacePage(s, trees, got.spaces, core()) : hero('This space is closed.')));
  }

  const out = (text) => { $('space-out').innerHTML = text && '<p class="bad">' + esc(text) + '</p>'; };
  const hasModels = () => Boolean(state.features?.includes('agent-model')); // an older computer takes no model
  const model = () => (!hasModels() ? '' : $('space-model').value === TYPED ? $('space-model-name').value.trim() : $('space-model').value);
  const option = (value, text) => '<option value="' + esc(value) + '">' + esc(text) + '</option>';
  const effort = () => ($('space-effort-row').hidden ? '' : $('space-effort').value);
  /** The choices of the picked kind: the model at what was last started with it, the effort as set on the computer. */
  function models() {
    const kind = $('space-kind').value, { models: names = [], efforts = [] } = got?.kinds.find((k) => k.kind === kind) || {};
    $('space-effort-row').hidden = ask?.what !== 'agent' || !efforts.length; // an older computer lists none
    if (modelFor === kind + ' ' + names + ' ' + efforts) return;
    modelFor = kind + ' ' + names + ' ' + efforts;
    $('space-effort').innerHTML = option('', 'As set on the computer') + efforts.map((x) => option(x, x)).join('');
    const last = localStorage.getItem(remembered(kind)) || '';
    $('space-model').innerHTML = option('', 'Default') + names.map((m) => option(m, m)).join('') + option(TYPED, 'Another name');
    $('space-model').value = !last || names.includes(last) ? last : TYPED;
    $('space-model-name').value = $('space-model').value === TYPED ? last : '';
    typedModel();
  }
  const typedModel = () => { $('space-model-name').hidden = $('space-model').value !== TYPED; };
  /** What is left of the subscription with the agent picked, asked once per dialog; nothing waits for it, and without it there is no line. */
  function usage() {
    const mine = ask, kind = $('space-kind').value;
    const has = mine?.what === 'agent' && /^(claude|codex)$/.test(kind);
    const text = has ? usageLine(mine.usage?.[kind], model(), Date.now()) : '';
    $('space-usage').textContent = text;
    $('space-usage').hidden = !text;
    if (!has || (mine.usage && kind in mine.usage) || !state.features?.includes('plan-usage')) return;
    (mine.usage ||= {})[kind] = null;
    // Without an Idempotency-Key: the computer would keep the answer for it.
    authedFetch('/api/usage/' + kind, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }, 20_000).then((r) => (r.ok ? r.json() : null)).then((got) => { mine.usage[kind] = got; if (mine === ask) usage(); }).catch(() => {});
  }
  const fields = () => {
    const where = $('space-where').value, typed = where === '/';
    return { space: where.startsWith('s:') ? where.slice(2) : '', path: where.startsWith('s:') ? space(where.slice(2))?.path : '', dir: typed ? $('space-path').value.trim() : where.startsWith('d:') ? where.slice(2) : '', kind: $('space-kind').value, model: model(), effort: effort(), branch: $('space-branch-row').hidden ? '' : $('space-branch').value.trim(), name: $('space-name').value.trim(), line: $('space-line').value.trim(), words: $('space-words').value.trim() };
  };
  /** The fields that go with the folder that is picked: its path, and a branch only of a git one. */
  function picked() {
    const f = fields(), typed = $('space-where').value === '/';
    const git = typed || space(f.space)?.git || got?.folders.find((d) => d.path === f.dir)?.git;
    $('space-path').hidden = !typed;
    $('space-branch-row').hidden = ask?.what !== 'agent' || !got?.worktrees || core() || !git || Boolean(space(f.space)?.worktree); // herdr makes worktrees only from the main one
  }
  function fill() {
    const group = (name, rows) => (rows.length ? '<optgroup label="' + name + '">' + rows.join('') + '</optgroup>' : '');
    const was = [$('space-where').value, $('space-kind').value];
    $('space-where').innerHTML = option('', got ? 'Pick a folder' : 'Reading') + (ask.what === 'agent' ? group('Spaces', (got?.spaces || []).map((s) => option('s:' + s.id, s.name + (s.branch ? ', on ' + s.branch : '')))) : '')
      + group('Folders', (got?.folders || []).map((d) => option('d:' + d.path, d.path.replace(/^(.*)\/(.+)$/, '$2, in $1')))) + option('/', 'Type its path');
    $('space-kind').innerHTML = (got?.kinds || []).map((k) => option(k.kind, k.name)).join('');
    const like = ask.like && got ? ask.like : null; // the first time the lists are there
    if (like) ask.like = null;
    $('space-where').value = ask.space && ask.what === 'agent' ? 's:' + ask.space.id : was[0] || (got?.spaces.some((s) => s.id === like?.workspace) ? 's:' + like.workspace : '');
    const kind = like?.kind || was[1];
    if (got?.kinds.some((k) => k.kind === kind)) $('space-kind').value = kind;
    models();
    usage();
    picked();
  }

  /** like: an agent; a new one begins as another of its kind, in its space. */
  async function press(what, timeStamp, { path, cid, id: ended, like } = {}) {
    const s = space() || null, command = s?.commands.find((c) => c.id === cid);
    if (what === 'again') { [trouble, readFor] = ['', null]; return changed(); }
    if (what === 'start' && command) return direct(at(s) + '/commands/' + encodeURIComponent(cid) + '/run', {}, () => note(command.name + ' runs in a new tab.'));
    if (what === 'reopen') return reopen(ended);
    if (what === 'earlier') return readEarlier();
    if (what === 'open' && s) return direct(at(s) + '/worktrees/open', { path }, () => note('Opened.'));
    const q = ASKS[what];
    if (!q || (!/^(agent|space)$/.test(what) && !s)) return;
    if (/^(close|remove)$/.test(what) && busyIn(s).length) return fail('First stop or answer ' + and(busyIn(s)) + '. Then you can ' + what + ' ' + s.name + '.');
    ask = { what, space: s, command, at: timeStamp, like };
    $('space-ask-title').textContent = q.title(s, command);
    $('space-ask-text').textContent = q.text?.(s) || '';
    $('space-yes').textContent = q.yes;
    for (const r of ['where', 'kind', 'model', 'effort', 'branch', 'name', 'line', 'words']) $('space-' + r + '-row').hidden = !q.rows?.includes(r) || (r === 'model' && !hasModels()) || r === 'effort'; // models() shows it
    $('space-name').value = what === 'rename' ? s.name : '';
    $('space-name').maxLength = what === 'save' ? 40 : 60; // as the computer takes them
    $('space-line').value = '';
    out('');
    modelFor = '';
    if (q.rows?.includes('where')) fill();
    $('space-ask').showModal();
    $(what === 'agent' && s ? 'space-words' : q.rows ? 'space-' + q.rows[0] : 'space-no').focus(); // Enter alone closes nothing
    if (!q.rows?.includes('where')) return;
    const mine = ask;
    await load();
    if (mine !== ask) return;
    if (trouble) out(trouble);
    const where = $('space-where').value;
    if (where) mine.space = where.startsWith('s:') ? space(where.slice(2)) : null; // what was picked meanwhile stays
    fill();
  }

  /** What a button of the page does at once. */
  async function direct(path, body, done) {
    if (busy) return;
    busy = true;
    const r = await act(path, body, undefined, undefined, WAIT_MS);
    busy = false;
    if (r.error) return fail(r.lost ? lost() : plain(r.error));
    done(r);
    load();
  }

  /** Reads the conversations from before. The tap that asks for them also opens
   * their fold, so nothing is drawn before it has. */
  async function readEarlier() {
    if (earlier.failed) { earlier = {}; setTimeout(changed, 0); }
    const got = await read('/api/agents/earlier').catch(() => null);
    earlier = got ? { list: got.earlier_agents } : { failed: true };
    changed();
  }

  /** Opens an agent that ended, or a conversation from before, again; only a tap on its row does. */
  async function reopen(id) {
    if (busy) return;
    busy = true;
    const now = '/api/agents/reopen ' + id;
    if (sent !== now) [sent, key] = [now, newIdempotencyKey()];
    note('Opening it again. This can take a minute.');
    const r = await act('/api/agents/reopen', { id }, key, undefined, WAIT_MS);
    busy = false;
    if (!r.lost) sent = '';
    if (r.pane_id && r.error) state.notStarted = { ...state.notStarted, [r.pane_id]: plain(r.error) };
    if (r.error) fail(r.lost ? lost() : plain(r.error));
    else if (r.spoken) { note(r.spoken); tell(r.spoken); }
    if (!r.error) earlier = { ...earlier, list: earlier.list?.filter((e) => e.id !== id) };
    await refresh();
    if (r.pane_id) go('agent/' + encodeURIComponent(r.pane_id));
  }

  async function submit(e) {
    if (e.submitter === $('space-no')) return; // closes it
    e.preventDefault();
    const a = ask;
    if (!a || a.busy || e.timeStamp - a.at < SETTLE_MS) return;
    const q = ASKS[a.what], f = fields();
    const missing = q.rows?.find((r) => NEEDS[r] && !(r === 'where' ? f.space || f.dir : f[r]));
    if (missing) return out(NEEDS[missing]);
    const [path, body, method] = q.to(f, a.space && at(a.space), a);
    const now = JSON.stringify([path, body]);
    if (sent !== now) [sent, key] = [now, newIdempotencyKey()];
    a.busy = true;
    if (a.what === 'agent' && hasModels()) localStorage.setItem(remembered(f.kind), f.model);
    out('');
    $('space-yes').textContent = q.doing || 'Sending';
    const r = await act(path, body, key, method, WAIT_MS);
    a.busy = false;
    if (!r.lost) sent = '';
    const here = a === ask; // the dialog may have been closed meanwhile
    if (here) $('space-yes').textContent = q.yes;
    a.force = false; // a yes to losing changes holds for one try
    if (r.reason === 'dirty' && here) {
      [a.force, a.at] = [true, performance.now()];
      $('space-yes').textContent = 'Remove it anyway';
      return out('It has changes that are not committed. They would be lost.');
    }
    if (r.error && !r.pane_id) {
      const why = r.lost ? lost() : plain(r.error);
      return here ? out(why) : fail(why);
    }
    if (here) $('space-ask').close();
    if (r.error) { // it did not start; its page keeps the reason
      state.notStarted = { ...state.notStarted, [r.pane_id]: plain(r.error) };
      fail(plain(r.error));
    } else if (a.what === 'agent') $('space-words').value = $('space-branch').value = '';
    const said = r.spoken || q.done;
    if (said && !r.error) { note(said); tell(said); }
    await Promise.all([load(), refresh()]);
    if (here && a.what === 'agent' && r.pane_id) go('agent/' + encodeURIComponent(r.pane_id));
    else if (here && r.space) go('spaces/' + encodeURIComponent(r.space));
    else if (q.leaves && id === a.space.id) go('spaces');
  }

  $('space-ask').addEventListener('submit', submit);
  $('space-ask').addEventListener('close', () => { if (!$('space-ask').open) ask = null; }); // it comes late: the next may be open already
  $('space-where').addEventListener('change', picked);
  $('space-kind').addEventListener('change', () => { models(); usage(); });
  $('space-model').addEventListener('change', () => { typedModel(); usage(); });
  $('space-model-name').addEventListener('input', usage);
  return { open, paint, press, earlier: () => (state.features?.includes('agent-earlier') ? earlier : null) };
}
