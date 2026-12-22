// One agent in the /voice app: its last words, its terminal as a picture that
// is read again every two seconds, keys, and what its menu does. The question
// card, the field and the call stay ui.js's.

import { esc, renderMarkdown } from '../static/markdown.js';
import { ago, nameOf } from './model.js';
import { put } from './screens.js';

const $ = (id) => document.getElementById(id);
const READ_MS = 2000, FILES = 20; // how often the terminal is read; so many files are listed
const GROUPS = { needs_you: 'Needs you', working: 'Working', done: 'Done', not_running: 'Not running' };
// What the daemon lets through (WindowKeys), with what each is called.
const KEYS = [['esc', 'Esc'], ['tab', 'Tab'], ['up', '↑', 'Up'], ['down', '↓', 'Down'], ['enter', '↵', 'Enter'], ...'123456789'.split('').map((n) => [n, n]), ['ctrl+c', '⌃C', 'Control C, interrupts the agent']];

const group = (a) => (GROUPS[a.attention?.group] ? a.attention.group : a.state === 'blocked' ? 'needs_you' : a.state === 'working' ? 'working' : 'done');
const text = (s) => String(s ?? '').trim();

export function whereOf(a) {
  const kind = text(a.kind);
  const place = text(a.workspace_label) || text(a.cwd).split('/').filter(Boolean).at(-1);
  return [kind && kind[0].toUpperCase() + kind.slice(1), place && 'in ' + place].filter(Boolean).join(' ');
}

/** The Latest page: the task, the last words, the last question, the files. */
export function latestHTML(a, changes) {
  const last = (a.journal || []).at(-1);
  const words = text(last?.last_assistant) || text(a.last_result?.spoken);
  const part = (title, html) => (html ? '<h2>' + title + '</h2>' + html : '');
  const p = (s) => text(s) && '<p>' + esc(text(s)) + '</p>';
  const files = changes?.files || [];
  const line = (f) => '<li><span class="grow">' + esc(f.path) + '</span>' + (f.binary ? '' : '<span class="add">+' + Number(f.added) + '</span><span class="del">−' + Number(f.deleted) + '</span>') + '</li>';
  return part('Its task', p(a.current_task || a.last_task))
    + part('Its last words' + (last && text(last.last_assistant) ? ', ' + ago(last.at) : ''), words && '<div class="card-body words">' + renderMarkdown(words) + '</div>')
    + (text(last?.error) ? '<p class="bad">' + esc(last.error) + '</p>' : '')
    + part('It asked', a.last_block?.answer && p(a.last_block.question) + '<p class="mu">You answered: ' + esc(a.last_block.answer) + '</p>')
    + part('Changed in its folder, not committed', files.length ? '<ul class="files">' + files.slice(0, FILES).map(line).join('') + '</ul>' + (files.length > FILES ? '<p class="mu sm">and ' + (files.length - FILES) + ' more</p>' : '') : '')
    || '<p class="hero mu">It has not said anything yet. Its terminal shows what it does.</p>';
}

const CODES = /\x1b\[([0-9;:]*)m|\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])|[\x00-\x08\x0b-\x1f]/g;
const RULE = /([─━═▔▁])\1{7,}/g; // a line drawn across the terminal never wraps
/** A terminal's text with its colours as HTML. */
export function terminalHTML(screen) {
  const s = String(screen ?? '').replace(/\r\n/g, '\n');
  let look = {}; // as CSS
  let out = '';
  let from = 0;
  const add = (words) => {
    if (!words) return;
    const html = esc(words).replace(RULE, '<span class="rule">$&</span>');
    const css = Object.entries(look).map((pair) => pair.join(':')).join(';');
    out += css ? '<span style="' + css + '">' + html + '</span>' : html;
  };
  for (const m of s.matchAll(CODES)) {
    add(s.slice(from, m.index));
    from = m.index + m[0].length;
    if (m[1] !== undefined) look = styled(look, m[1].split(/[;:]/).map(Number));
  }
  add(s.slice(from));
  return out;
}

const STYLES = { 1: { 'font-weight': 700 }, 2: { opacity: .65 }, 4: { 'text-decoration': 'underline' }, 7: { color: 'var(--ink)', background: 'var(--cream)' } };
const ENDS = { 22: ['font-weight', 'opacity'], 24: ['text-decoration'], 27: ['color', 'background'], 39: ['color'], 49: ['background'] };
function styled(look, codes) {
  const l = { ...look };
  for (let i = 0; i < codes.length; i++) {
    const c = codes[i];
    const back = (c >= 40 && c < 50) || c >= 100;
    const paint = (color) => { l[back ? 'background' : 'color'] = color; };
    // The 16 named colours are the page's own (--t0 to --t7), darker behind words.
    const named = (n) => paint(back ? 'color-mix(in srgb,var(--t' + n % 8 + ') 45%,var(--ink))' : 'var(--t' + n % 8 + ')');
    if (c === 0) for (const k of Object.keys(l)) delete l[k];
    else if (STYLES[c]) Object.assign(l, STYLES[c]);
    else if (ENDS[c]) for (const k of ENDS[c]) delete l[k];
    else if (c === 38 || c === 48) {
      const n = codes[i + 2] || 0;
      if (codes[i + 1] === 2) paint('rgb(' + codes.slice(i + 2, i + 5).map((v) => v || 0).join() + ')');
      else if (n < 16) named(n);
      else paint('rgb(' + (n > 231 ? Array(3).fill(8 + 10 * (n - 232)) : [36, 6, 1].map((d) => { const v = Math.floor((n - 16) / d) % 6; return v && 55 + 40 * v; })).join() + ')');
      i += codes[i + 1] === 2 ? 4 : 2;
    } else if ((c >= 30 && c < 48) || (c >= 90 && c < 108)) named(c % 10);
  }
  return l;
}

const ASKS = {
  rename: { title: (n) => 'Rename ' + n, text: () => 'The name you and the voice use for it.', yes: () => 'Rename' },
  interrupt: { title: (n) => 'Stop what ' + n + ' is doing?', text: () => 'It ends the current turn. The agent stays open.', yes: () => 'Stop this turn' },
  close: { title: (n) => 'Close ' + n + '?', text: () => "Its session ends and its terminal closes on your computer. This can't be undone.", yes: (n) => 'Close ' + n },
};

export function createAgent({ state, read, act, note, showError, leave }) {
  let id = '';
  let tab = 'latest';
  let changes = null, changesOf = ''; // the turn they were read for
  let screen = null, trouble = ''; // the last one read
  let readAt = 0, reading = false;
  let end = true; // the terminal shows its end, and stays there
  let keys = Promise.resolve(); // one after the other, in the order pressed
  let seen = '', asks = []; // the turn last marked as seen; what the dialog asks

  const agent = () => state.appState?.agents?.find((a) => a.pane_id === id);
  const path = (what) => '/api/agents/' + encodeURIComponent(id) + '/' + what;
  const shows = () => id && !document.hidden && !state.offline;

  function open(pane) {
    if (pane === id) return;
    id = pane;
    changes = screen = null;
    changesOf = trouble = seen = '';
    [readAt, end] = [0, true];
    const a = agent();
    // It waits for something only its terminal can answer.
    tab = a?.state === 'blocked' && !state.appState.questions?.some((q) => q.pane_id === id) ? 'term' : 'latest';
  }

  async function readChanges(a) {
    const turn = [id, a.state_since].join();
    if (turn === changesOf) return;
    changesOf = turn;
    const of = id;
    const got = await read(path('changes')).catch(() => null);
    if (of === id) { changes = got; paint(); }
  }

  async function readScreen() {
    reading = true;
    readAt = Date.now();
    const of = id;
    const got = await read(path('screen?ansi=1' + (screen ? '&hash=' + encodeURIComponent(screen.hash) : ''))).catch(() => null);
    reading = false;
    if (of !== id) return;
    trouble = got ? '' : 'The terminal could not be read. Sheepdog tries again.';
    if (got && !got.unchanged) screen = got;
    paint();
  }

  function markSeen(a) {
    const at = a.attention;
    const turn = [id, at?.turn].join();
    if (at?.turn === undefined || at.seen >= at.turn || turn === seen) return;
    seen = turn;
    act(path('seen'), { turn: at.turn });
  }

  function paint() {
    const a = agent();
    const gone = Boolean(state.appState) && !a;
    const g = a && group(a);
    $('agent-title').textContent = a ? nameOf(a) : gone ? 'Agent closed' : '';
    $('agent-state').textContent = a ? GROUPS[g] : '';
    $('agent-state').className = 'st ' + (g || '');
    $('agent-where').textContent = a ? whereOf(a) + (a.state_since ? ', ' + ago(a.state_since) : '') : '';
    $('agent-menu').hidden = $('agent-tabs').hidden = !a;
    for (const t of ['latest', 'term']) $('tab-' + t).setAttribute('aria-pressed', String(tab === t));
    const term = Boolean(a) && tab === 'term';
    $('agent-latest').hidden = term;
    $('agent-term').hidden = $('agent-keys').hidden = !term;
    if (a) {
      $('act-pin').textContent = a.attention?.pinned ? 'Unpin' : 'Pin to the top';
      $('act-pin').hidden = !a.attention;
      $('act-unread').hidden = g !== 'done' || !a.attention?.turn || a.attention.unread;
      $('act-interrupt').hidden = g !== 'working';
    }
    put($('agent-latest'), () => (gone ? '<p class="hero mu">This agent has ended or was closed.</p>' : a ? latestHTML(a, changes) : ''));
    if (term) {
      put($('agent-term'), () => (trouble ? '<p class="bad">' + trouble + '</p>' : '') + (screen ? terminalHTML(screen.text) : trouble ? '' : 'Reading the terminal'));
      if (end) $('agent-term').scrollTop = $('agent-term').scrollHeight;
    }
    if (a && shows()) {
      markSeen(a);
      if (!term) readChanges(a);
    }
  }

  function tick() {
    if (!reading && shows() && tab === 'term' && agent() && Date.now() - readAt > READ_MS) readScreen();
  }

  function press(key) {
    end = true;
    const to = path('input'); // the user may be at another agent when its turn comes
    keys = keys.then(async () => {
      const r = await act(to, { keys: [key] });
      if (r.error) showError(r.error);
      readAt = 0; // shows what it did at once
    });
  }

  async function pinOrUnread(what) {
    const of = id;
    const r = await act(path(what === 'pin' ? 'pin' : 'seen'), what === 'pin' ? { pinned: !agent()?.attention?.pinned } : { unread: true });
    if (r.error) return showError(r.error);
    if (what === 'unread' && of === id) leave();
  }

  function ask(what) {
    const { title, text: why, yes } = ASKS[what];
    const n = nameOf(agent());
    asks = [what, path(what), n];
    $('agent-ask-title').textContent = title(n);
    $('agent-ask-text').textContent = why(n);
    $('agent-ask-yes').textContent = yes(n);
    $('agent-name').hidden = what !== 'rename';
    $('agent-name').value = what === 'rename' ? n : '';
    $('agent-ask').returnValue = '';
    $('agent-ask').showModal();
    (what === 'rename' ? $('agent-name') : $('agent-ask-no')).focus(); // Enter alone closes nothing
  }

  $('agent-ask').addEventListener('close', async () => {
    const [what, to, n] = asks;
    const name = $('agent-name').value.trim();
    if ($('agent-ask').returnValue !== 'yes' || (what === 'rename' && (!name || name === n))) return;
    const r = await act(to, what === 'rename' ? { name } : {});
    if (r.error) return showError(r.error);
    note(r.spoken || 'Done.');
    if (what === 'close' && to === path('close')) leave();
  });
  $('agent-term').addEventListener('scroll', () => { const t = $('agent-term'); end = t.scrollHeight - t.scrollTop - t.clientHeight < 40; });
  $('agent-keys').innerHTML = KEYS.map(([k, label, say]) => '<button data-key="' + k + '"' + (say ? ' aria-label="' + say + '"' : '') + '>' + label + '</button>').join('');

  function pressed(b) {
    const { key, tab: to, act: what } = b.dataset;
    if (key) press(key);
    else if (to) { tab = to; end = true; paint(); }
    else if (what === 'pin' || what === 'unread') pinOrUnread(what);
    else if (what) ask(what);
    else return false;
    return true;
  }

  return { open, paint, tick, pressed, agent, id: () => id, inputPath: () => path('input') };
}
