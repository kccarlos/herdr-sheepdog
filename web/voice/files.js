// What an agent changed, and the files in its folder: two pages beside its last
// words and its terminal. Read only; the comments on a diff's lines are
// comments.js's. The address says what is open (#agent/<pane>/changes/<path>,
// /files/<folder>, /file/<path>), so back and a reload work; ui.js reads it,
// agent.js shows and hides the pages.

import { esc, renderMarkdown } from '../static/markdown.js';
import { commentOn, createComments, diffLines } from './comments.js';
import { icon, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const READ_MS = 15000;
const TYPED_MS = 300; // the search starts this long after the last letter
const IMAGE_MAX = 16 * 1024 * 1024; // the daemon sends no larger one

const STATUS = { added: 'New file', untracked: 'New file', deleted: 'Deleted', renamed: 'Renamed', conflicted: 'In conflict' };
const NO_REPO = { no_cwd: 'Its folder is not known, or is on another computer.', no_git: 'git was not found on your computer.', not_repo: 'Its folder is not a git repository, so there are no changes to show.' };
const WHY = {
  no_agent: 'This agent has ended or was closed.',
  not_found: 'It is not there any more.',
  outside: 'It leads out of the folder. Sheepdog shows only what is inside.',
  sensitive: 'Hidden, because it may hold secrets. Open it on your computer.',
  home_root: 'Your home folder cannot be opened here, only a folder inside it.',
  private_root: "Sheepdog's own data cannot be opened here.",
  files_off: 'Files are turned off on your computer (web.files). Changes still work.',
  denied: 'Your computer does not let Sheepdog read it.',
};

const steps = (path) => String(path).split('/').map(encodeURIComponent).join('/');
const nameOf = (path) => path.split('/').at(-1);
const say = (text) => '<p class="mu sm">' + esc(text) + '</p>';
const empty = (text) => '<p class="hero mu">' + esc(text) + '</p>';
const button = (act, text) => '<p class="acts"><button class="pill2 quiet" data-files="' + act + '">' + text + '</button></p>';
const title = (text) => '<h2 class="name" tabindex="-1">' + esc(text) + '</h2>';
const secrets = (n) => (n ? n + ' hidden, because ' + (n === 1 ? 'it' : 'they') + ' may hold secrets.' : '');

export function sizeOf(bytes) {
  const n = Number(bytes) || 0;
  return n < 1000 ? n + ' B' : n < 999_500 ? Math.round(n / 1000) + ' KB' : (n / 1e6).toFixed(1) + ' MB';
}

/** One changed file; a tap opens its lines. at: the agent's address. viewed:
 * whether it is marked so; left out, the row takes no mark. */
export function changeRow(f, at, viewed) {
  const n = (cls, sign, count) => (count ? '<span class="' + cls + '">' + sign + Number(count) + '</span>' : '');
  const mark = viewed === undefined || !f.hash ? '' : '<button class="see" data-files="seen:' + esc(f.path) + '" aria-pressed="' + viewed + '" aria-label="Viewed: ' + esc(f.path) + '">' + (viewed ? '✓ Viewed' : 'Viewed') + '</button>';
  return '<li' + (mark ? ' class="viewable' + (viewed ? ' viewed' : '') + '"' : '') + '><button data-go="' + esc(at + '/changes/' + steps(f.path)) + '"><span class="grow">' + esc(f.path) + '</span>' + (f.binary ? '' : n('add', '+', f.added) + n('del', '−', f.deleted)) + '</button>' + mark + '</li>';
}

/** The list the choice shows. got: what is not committed, with got.since, this
 * branch's, where there is one. */
const shown = (got, view) => (view && got.since ? got.since : got);

/** Which of the two opens: this branch's only when nothing else has something;
 * path: the file that a diff's address names. */
export function viewFor(got, path = '') {
  const has = (list) => list?.files?.some((f) => !path || f.path === path);
  return !has(got) && has(got.since) ? 'branch' : '';
}

function choice(got, view) {
  if (!got.since) return '';
  const one = (to, name, list) => '<button data-files="view:' + to + '" aria-pressed="' + (view === to) + '">' + name + (list.files?.length ? ' ' + list.files.length : '') + '</button>';
  return '<div class="tabs" role="group" aria-label="Changes to show">' + one('', 'Not committed', got) + one('branch', 'This branch', got.since) + '</div>';
}

/** The words of a list with no file; each must be true of its case. */
function none(got, view) {
  const list = shown(got, view);
  const on = list.branch ? ' on ' + list.branch : '';
  if (!got.since) return 'Nothing has changed' + on + ' since the last commit. ' + secrets(list.hidden);
  if (list.hidden) return 'No file to show. ' + secrets(list.hidden);
  if (view) return 'Nothing' + (on || ' here') + ' differs from where it left ' + got.base + '.';
  const since = got.since;
  if (since.failed) return 'Nothing' + (on || ' here') + ' is waiting to be committed.';
  if (since.files.length) return 'Nothing' + (on || ' here') + ' is waiting to be committed. What changed since it left ' + got.base + ' is under This branch.';
  if (since.hidden) return 'Nothing' + (on || ' here') + ' is waiting to be committed. ' + secrets(since.hidden);
  return 'Nothing' + (on || ' here') + ' differs from where it left ' + got.base + ', and nothing is waiting to be committed.';
}

function changesList(got, at, view, viewed) {
  if (!got.repo) return empty(NO_REPO[got.reason] || NO_REPO.not_repo);
  const list = shown(got, view);
  if (list.failed) return choice(got, view) + empty(list.failed);
  if (!list.files.length) return choice(got, view) + empty(none(got, view).trim());
  const about = view ? 'Everything since ' + (list.branch || 'this checkout') + ' left ' + got.base + ', committed or not, in the whole repository.'
    : 'By any agent, in the whole repository' + (list.branch ? ', on ' + list.branch : '') + '.';
  return choice(got, view) + '<ul class="files">' + list.files.map((f) => changeRow(f, at, viewed(f))).join('') + '</ul>'
    + say([about, list.truncated && 'Not all are shown.', secrets(list.hidden)].filter(Boolean).join(' '));
}

/** A unified diff as HTML: what git says about the file is left out, and lines
 * of one kind stay together, so a screen reader hears "Added" once. bare: git
 * said nothing about it, it is only lines. comments: those on this file; each
 * line then takes one, with a press or with its button. */
export function diffHTML(diff, bare = false, comments = null) {
  const lines = String(diff || '').replace(/\n$/, '').split('\n');
  const from = bare ? 0 : lines.findIndex((l) => l.startsWith('@@'));
  const blocks = [], at = comments && diffLines(diff);
  let no = 0;
  const drawn = (line) => {
    if (!at?.[no] || !/^[ +-]/.test(line)) return esc(line) + (at ? '\n' : '');
    const i = no++, { number, deleted } = at[i], had = commentOn(comments, at[i]);
    return '<span class="ln" data-line="' + i + '">' + esc(line) + '<button data-comment="' + i + '" tabindex="' + (i ? -1 : 0) + '"' + (had ? ' class="on"' : '') + ' aria-label="' + (had ? 'Change the comment on ' : 'Comment on ') + (deleted ? 'deleted line ' : 'line ') + number + '"></button></span>';
  };
  for (const line of from < 0 ? [] : lines.slice(from)) {
    const part = /^@@ .*?\+(\d+)\S* @@ ?(.*)$/.exec(line);
    const kind = part ? 'part' : { '+': 'plus', '-': 'minus' }[line[0]] || '';
    if (kind === 'part' || blocks.at(-1)?.kind !== kind) blocks.push({ kind, lines: [] });
    blocks.at(-1).lines.push(part ? esc('Line ' + part[1] + (part[2] && ', ' + part[2])) : drawn(line));
  }
  const heard = { plus: 'Added:', minus: 'Removed:' };
  return blocks.map((b) => '<span class="' + b.kind + '">' + (heard[b.kind] ? '<span class="sr">' + heard[b.kind] + ' </span>' : '') + b.lines.join(at ? '' : '\n') + '</span>').join('');
}

function change(got, inFiles, comments, which) {
  const lines = diffHTML(got.diff, false, comments);
  const about = [which, STATUS[got.status], got.old_path && 'before: ' + got.old_path, !got.binary && (got.added || got.deleted) && got.added + ' added, ' + got.deleted + ' removed'].filter(Boolean).join(', ');
  return say([about, comments && lines && 'Press a line to comment on it.'].filter(Boolean).join('. '))
    + (lines ? '<pre class="diff">' + lines + '</pre>' : empty(got.binary ? 'This file is not text, or too large, so there are no lines to show.' : got.added || got.deleted ? 'Its lines could not be read.' : STATUS[got.status] === 'New file' ? 'This file is empty.' : 'No line of it changed.'))
    + (got.truncated ? say('The rest is too long to show here.') : '')
    + (inFiles && got.status !== 'deleted' ? '<p class="acts"><button class="pill2 quiet" data-go="' + esc(inFiles) + '">Open the file</button></p>' : '');
}

function filesList(got, at, asked) {
  const row = (f) => {
    const inside = icon(f.kind === 'dir' ? 'dir' : 'doc') + '<span class="grow">' + esc(asked ? f.path : f.name) + '</span>';
    return '<li>' + (f.blocked ? '<p class="mu">' + inside + '<span>Leads out of the folder</span></p>'
      : '<button data-go="' + esc(at + (f.kind === 'dir' ? '/files/' : '/file/') + steps(f.path)) + '">' + inside + (f.kind === 'file' ? '<span class="mu">' + sizeOf(f.size) + '</span>' : '') + '</button>') + '</li>';
  };
  const rest = [got.truncated && (asked ? 'Not all are shown. Type more of the name.' : 'Not all are shown. Search for the others.'), secrets(got.hidden)].filter(Boolean).join(' ');
  return (got.entries.length ? '<ul class="files">' + got.entries.map(row).join('') + '</ul>' : empty(asked ? 'No file here has “' + asked + '” in its name.' : 'This folder is empty.')) + (rest && say(rest));
}

/** A file's lines, with their numbers. In parts: the browser lays out only those in sight. */
function linesHTML(text) {
  const lines = String(text).replace(/\r?\n$/, '').split(/\r?\n/);
  let out = '';
  for (let i = 0; i < lines.length; i += 200) out += '<code style="--n:' + i + ';--h:' + Math.min(200, lines.length - i) + '">' + lines.slice(i, i + 200).map((l) => '<span>' + esc(l) + '</span>').join('') + '</code>';
  return '<pre class="lines">' + out + '</pre>';
}

function fileView(got, src, raw) {
  const markdown = got.kind === 'text' && got.text && /\.(md|markdown)$/i.test(got.path);
  const body = got.kind === 'image' ? (got.size > IMAGE_MAX ? empty('This picture is too large to show here.') : '<img class="shot" alt="Picture: ' + esc(nameOf(got.path)) + '" src="' + esc(src + '?raw=1&at=' + encodeURIComponent(got.modified)) + '">')
    : got.kind !== 'text' ? empty('This file is not text or a picture. Open it on your computer.')
      : !got.text ? empty('This file is empty.')
        : markdown && !raw ? '<div class="card-body words">' + renderMarkdown(got.text) + '</div>' : linesHTML(got.text);
  return say(sizeOf(got.size)) + (markdown ? button('raw', raw ? 'Show it formatted' : 'Show it as text') : '') + body + (got.truncated ? say('Only the first 1 MB is shown.') : '');
}

/** The page: where it is, and what was read; got: undefined until then. */
export function filesPage({ part, path = '', at, src = '', root = 'Files', cwd = '', got, asked = '', raw = false, comments = null, view = '', viewed = () => false }) {
  const up = (to, name) => '<button data-go="' + esc(to) + '">' + esc(name) + '</button>';
  const folders = path.split('/').filter(Boolean).slice(0, -1);
  const above = part === 'changes' ? (path ? [up(at + '/changes', 'All changes')] : [])
    : path ? [up(at + '/files', root), ...folders.map((name, i) => up(at + '/files/' + steps(folders.slice(0, i + 1).join('/')), name))] : [];
  const count = part === 'changes' && !path && got && shown(got, view).files?.length;
  const head = (above.length ? '<nav class="crumbs" aria-label="Up">' + above.join('<span aria-hidden="true">/</span>') + '</nav>' : '')
    + title(part !== 'changes' ? nameOf(path) || root : path || (count ? count + (count === 1 ? ' file' : ' files') + ' changed' + (view ? ' on this branch' : ', not committed') : 'Changes'));
  if (!got) return head + empty(asked ? 'Searching' : 'Reading');
  if (got.failed) return head + empty(got.failed) + button('again', 'Try again');
  if (part === 'changes' && path) {
    // Paths are from the top of the repository; the agent may work in a folder of it.
    const top = got.root && got.root + '/' + path;
    const which = got.base && (view ? 'Since it left ' + got.base : 'Not committed');
    return head + change(got, top && cwd && top.startsWith(cwd + '/') ? at + '/file/' + steps(top.slice(cwd.length + 1)) : '', comments?.filter((c) => c.path === path && (c.base || '') === (view ? got.base : '')), which);
  }
  return head + (part === 'changes' ? changesList(got, at, view, viewed) : got.entries ? filesList(got, at, asked) : fileView(got, src, raw)) + button('again', 'Read again');
}

/** send: gives the agent on the screen a message; whether it has it. */
export function createFiles({ state, authedFetch, tell, changed, send }) {
  const comments = createComments({ send, changed });
  let pane = '', part = '', path = '';
  let folder = '', asked = ''; // the folder that is searched, and for what
  let raw = false, typing;
  let view = null; // 'branch' or '' (not committed); not chosen before the lists are read
  const seen = new Map(); // the files marked as viewed, with their hash then
  let marks = 0; // counts the marks, so the page is drawn again
  let kept = {}; // by address, of this agent: back shows it at once
  let readFor = '', no = 0; // what the last reading was for; only the newest counts
  let drawn = []; // what the page was last made of, and the page: a long file is not made twice

  const base = () => '/api/agents/' + encodeURIComponent(pane);
  const list = () => base() + '/files?path=' + encodeURIComponent(path);
  const url = () => (part === 'files' ? list() + (asked ? '&q=' + encodeURIComponent(asked) : '') : base() + (part === 'file' ? '/files/' : '/changes') + (part === 'changes' && path ? '/' : '') + steps(path) + (part === 'changes' && path && view ? '?view=branch' : ''));
  const markKey = (got, f) => JSON.stringify([got.root, view ? got.base : '', f.path]);
  const viewed = (got) => (f) => seen.get(markKey(got, f)) === f.hash;

  function open(of, to = '', where = '') {
    if (of !== pane) { kept = {}; view = null; comments.close(); }
    if (of !== pane || (to === 'files' && where !== folder)) {
      folder = where;
      $('files-search').value = asked = '';
      clearTimeout(typing);
    }
    if ([of, to, where].join() !== [pane, part, path].join()) [raw, readFor] = [false, ''];
    [pane, part, path] = [of, to, where];
  }

  async function read(address) {
    const r = await authedFetch(address, { cache: 'no-store' }, READ_MS);
    const got = await r.json().catch(() => ({}));
    if (r.ok) return got;
    const why = WHY[got.reason] || (got.error ? got.error[0].toUpperCase() + got.error.slice(1) + '.' : 'Sheepdog answered with an error (' + r.status + ').');
    return { failed: why, reason: got.reason };
  }

  /** What is not committed, and where there is a base what the branch changed. */
  async function readChanges() {
    const got = await read(base() + '/changes');
    if (got.failed || !got.base) return got;
    got.since = await read(base() + '/changes?view=branch');
    return got;
  }

  async function load() {
    const mine = ++no, search = part === 'files' && asked;
    let to = url();
    let got;
    try {
      // The browser itself would follow these steps, to another address of the computer.
      if (path.split('/').some((s) => s === '.' || s === '..')) got = { failed: WHY.outside };
      else if (part === 'changes') {
        const all = base() + '/changes';
        const lists = (path && kept[all]) || await readChanges();
        if (mine !== no) return;
        if (!lists.failed) {
          kept[all] = lists;
          view = lists.since ? view ?? viewFor(lists, path) : view && '';
        }
        to = url();
        got = lists;
        if (path && !lists.failed) {
          got = await read(to);
          if (!got.failed) [got.root, got.base] = [lists.root, lists.since ? lists.base : ''];
        }
      } else {
        got = await read(to);
        if (part === 'file' && mine === no && got.reason === 'not_file') got = await read(list()); // a link to a folder
      }
    } catch (_) {
      got = { failed: (state.host || 'Your computer') + ' did not answer.' };
    }
    if (mine !== no) return;
    kept[to] = got;
    if (search) tell(got.failed || got.entries.length + ' found.');
    changed();
  }

  /** Draws the page of this agent, and reads it when it is new or a turn has passed. */
  function paint(agent) {
    const now = url() + ' ' + agent.state_since;
    if (state.offline) readFor = '';
    else if (now !== readFor && !document.hidden) { readFor = now; load(); }
    $('files-search').hidden = part !== 'files';
    comments.paint(agent);
    const got = kept[url()] || (state.offline ? { failed: (state.host || 'Your computer') + ' does not answer.' } : undefined);
    const cwd = String(agent.cwd || '').replace(/\/+$/, '');
    const from = [url(), got?.failed && state.offline ? got.failed : got, raw, cwd, comments.list(), view, marks];
    if (from.some((x, i) => x !== drawn[i])) drawn = [...from, filesPage({ part, path, at: 'agent/' + encodeURIComponent(pane), src: url(), root: nameOf(cwd) || undefined, cwd, got, asked: part === 'files' ? asked : '', raw, comments: comments.list(), view: view || '', viewed: got?.files && viewed(got) })];
    const box = $('agent-files'), top = box.scrollTop; // Safari starts again at the top
    if (put($('files-body'), () => drawn.at(-1)) && top) box.scrollTop = top;
  }

  function press(what) {
    if (what === 'raw') raw = !raw;
    else if (what.startsWith('view:')) view = what.slice(5);
    else if (what.startsWith('seen:')) {
      const got = kept[url()], f = shown(got, view).files.find((x) => x.path === what.slice(5));
      if (f && viewed(got)(f)) seen.delete(markKey(got, f));
      else if (f) seen.set(markKey(got, f), f.hash);
      marks++;
    }
    else { delete kept[url()]; readFor = ''; }
    changed();
  }

  $('files-search').addEventListener('input', () => {
    clearTimeout(typing);
    typing = setTimeout(() => { asked = $('files-search').value.trim(); changed(); }, TYPED_MS);
  });
  $('files-body').addEventListener('error', (e) => { // a picture that did not come
    if (e.target.tagName !== 'IMG') return;
    kept[url()] = { failed: 'This picture cannot be shown.' };
    changed();
  }, true);
  $('files-body').addEventListener('click', (e) => {
    const on = e.target.closest('[data-line]');
    // Words that were just marked, to copy them, are no press.
    const got = on && kept[url()];
    if (on && (e.target.closest('button') || getSelection().isCollapsed)) comments.edit({ path, base: view ? got?.base : '', ...diffLines(got?.diff)[on.dataset.line] });
  });
  $('files-body').addEventListener('keydown', (e) => { // one stop for Tab, the arrows go from line to line
    const by = { ArrowUp: -1, ArrowDown: 1 }[e.key], on = e.target.closest('[data-comment]');
    const next = by && on && $('files-body').querySelector('[data-comment="' + (Number(on.dataset.comment) + by) + '"]');
    if (!next) return;
    e.preventDefault();
    [on.tabIndex, next.tabIndex] = [-1, 0];
    next.focus();
  });

  return { open, paint, press, part: () => part, unsent: comments.any };
}
