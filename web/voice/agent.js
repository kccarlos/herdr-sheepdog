// One agent in the /voice app: its last words, its terminal (terminal.js; where
// there is no live one, a picture that is read again every two seconds), keys,
// and what its menu does. Its conversation is chat.js, what it changed and its
// files are files.js; the question card, the field and the call ui.js's.

import { esc, renderMarkdown } from '../static/markdown.js';
import { newIdempotencyKey } from './approvals.js';
import { chatOffered } from './chat.js';
import { changeRow } from './files.js';
import { createFind } from './find.js';
import { ago, asOf, nameOf, stateFor } from './model.js';
import { unreadSays } from './misread.js';
import { createKeys } from './keys.js';
import { createBackground, offered, runShort } from './background.js';
import { limitLook } from './limit.js';
import { reveal } from './motion.js';
import { createPlan } from './plan.js';
import { misreadButton, put } from './screens.js';
import { createLive, LIVE_KEYS } from './terminal.js';

const $ = (id) => document.getElementById(id);
const READ_MS = 2000, FILES = 20; // how often the terminal is read; so many files are listed
const FRESH_MS = 5000; // so old a picture may be when a key goes out, and so long a key waits for its turn
const PAUSE_MS = 1000; // the keys stay off this long after an error, to be seen
const GROUPS = { needs_you: 'Needs you', working: 'Working', running: 'Running', done: 'Done', not_running: 'Not running' };
// What the daemon lets through (WindowKeys), with what each is called.
const KEYS = [...LIVE_KEYS.filter(([k]) => /^(esc|tab|up|down|enter)$/.test(k)), ...'123456789'.split('').map((n) => [n, n]), LIVE_KEYS.find(([k]) => k === 'ctrl+c')];

const LIVE_SAYS = { opening: 'Opening the terminal', lost: 'The connection is gone. Connecting again.', gone: 'Its terminal has closed.', many: 'Too many terminals are open on your devices. Close one there, then come back.', busy: 'Another device is using this terminal.' };

const group = (a) => (GROUPS[a.attention?.group] ? a.attention.group : a.state === 'blocked' ? 'needs_you' : a.state === 'working' ? 'working' : 'done');
const text = (s) => String(s ?? '').trim();

export function whereOf(a) {
  const kind = text(a.kind);
  const place = text(a.workspace_label) || text(a.cwd).split('/').filter(Boolean).at(-1);
  return [kind && kind[0].toUpperCase() + kind.slice(1), place && 'in ' + place].filter(Boolean).join(' ');
}

/** The menu's Model and Effort, from the commands the computer lists: a pick is typed to the agent. */
export function picksHTML(commands) {
  return commands.filter((c) => c.menu).map((c) => '<details><summary>' + esc(c.menu) + '</summary>' + (c.about ? '<p class="mu sm">' + esc(c.about) + '</p>' : '')
    + (c.args || []).map((arg) => '<button data-send="' + esc(c.name + ' ' + arg) + '" aria-label="' + esc(c.menu + ' ' + arg) + '">' + esc(arg) + '</button>').join('') + '</details>').join('');
}

/** The Latest page: the task, the last words, the last question, the files. at: its
 * address; whole: the last words as its own record has them, else the short copy. */
export function latestHTML(a, changes, at = '', whole = null) {
  const last = (a.journal || []).at(-1);
  const words = text(whole?.text) || text(last?.last_assistant) || text(a.last_result?.spoken);
  const part = (title, html) => (html ? '<h2>' + title + '</h2>' + html : '');
  const p = (s) => text(s) && '<p>' + esc(text(s)) + '</p>';
  const files = changes?.files || [];
  return part('Its task', p(a.current_task || a.last_task))
    + part('Its last words' + (last && text(last.last_assistant) ? ', ' + ago(last.at) : ''), words && '<div class="card-body words">' + renderMarkdown(words) + '</div>' + (whole?.cut ? '<p class="mu sm">It is longer. <span class="in-term">Its terminal has all of it.</span></p>' : ''))
    + (text(last?.error) ? '<p class="bad">' + esc(last.error) + '</p>' : '')
    + part('It asked', a.last_block?.answer && p(a.last_block.question) + '<p class="mu">You answered: ' + esc(a.last_block.answer) + '</p>')
    + part('Changed in its project, not committed', files.length ? '<ul class="files">' + files.slice(0, FILES).map((f) => changeRow(f, at)).join('') + '</ul>' + (files.length > FILES ? '<p class="mu sm">and ' + (files.length - FILES) + ' more</p>' : '') : '')
    || '<p class="hero mu">It has not said anything yet. <span class="in-term">Its terminal shows what it does.</span></p>';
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

export function createAgent({ state, read, act, note, showError, files, chat, outbox, go, leave, arrived, repaint }) {
  let id = '';
  let tab = ''; // Latest, the chat or the terminal; not decided before the agent is known
  let picked = false; // the user pressed a tab: the page moves none by itself
  const term = () => tab === 'term' && !files.part(); // over both: what files.js shows
  const inChat = () => tab === 'chat' && !files.part();
  let changes = null, changesOf = ''; // the turn they were read for
  let whole = null, wholeOf = ''; // its last words, and the journal entry they were read for
  let screen = null, trouble = ''; // the last one read
  let readAt = 0, reading = ''; // whose terminal is being read
  let goodAt = 0; // when the picture on the screen was asked for
  let lost = 0; // how often input did not go: a picture asked for before that shows too little
  let offTill = 0; // taps that were on their way to the finger when it failed are not meant for what comes next
  let end = true; // the terminal shows its end, and stays there
  const find = createFind({ state, chat: chat.find });
  const plan = createPlan({ state, read, repaint: () => repaint(), opened: () => background.close() });
  const background = createBackground({ state, read, repaint: () => repaint(), opened: () => plan.close() });
  let barAt = ''; // where the bar stood: it opens in its height only while one looks at the same page
  const keys = createKeys({ box: $('agent-keys'), agent: () => agent(), questions: () => state.appState?.questions, live: () => live, isLive: () => isLive(), base: () => (isLive() ? LIVE_KEYS.filter(([k]) => k !== 'paste' || navigator.clipboard?.readText) : KEYS),
    lines: () => live.lines(), send: (key, asked) => pressPicture(key, asked), ready: () => fresh(), reach: () => !state.offline });
  const live = createLive({ box: $('agent-live'), keys, core: () => state.appState?.herdr_backend === 'hc', changed: () => repaint(), covered: () => { const card = $('ask-chat').offsetHeight; return card ? card + 9 : 0; }, // and the gap (.dock)
    leave: () => ($('agent-keys').querySelector('button:enabled') || $('tab-term')).focus() });
  const isLive = () => state.appState?.herdr === 'socket' && live.status() !== 'off'; // else the picture
  const queues = {}; // by agent: keys and words go out one after the other
  const told = {}; // by agent: the last words, until it has them
  let seen = '', asks = []; // the turn last marked as seen; what the dialog asks
  let looked = false; // the daemon was asked where its code stands, once each time it is opened

  const agent = () => state.appState?.agents?.find((a) => a.pane_id === id);
  const path = (what) => '/api/agents/' + encodeURIComponent(id) + '/' + what;
  const here = () => 'agent/' + encodeURIComponent(id);
  const shows = () => id && !document.hidden && !state.offline;

  // A key goes only where the user sees what it will do.
  const fresh = () => Boolean(shows() && agent() && term() && (isLive() ? live.status() === 'live' : !trouble && Date.now() >= offTill && Date.now() - goodAt < FRESH_MS));

  /** Sends one input when its turn comes; the daemon's answer, or { error }. */
  function send(body, key, asked) {
    const queue = queues[id] ||= [];
    return new Promise((resolve) => {
      queue.push({ body, key, asked, resolve, at: Date.now() });
      if (!queue.busy) run(queue, id, path('input'));
    });
  }
  async function run(queue, of, to) {
    queue.busy = true;
    for (let it; (it = queue.shift());) {
      keys.learn();
      if (it.body.keys && it.body.keys[0] !== 'esc' && it.asked !== keys.asks()) { it.resolve({ error: 'dropped', dropped: true }); continue; } // pressed before this question
      const blind = of !== id || (term() || it.body.keys ? !fresh() : false);
      const r = blind ? { error: 'Its terminal is not in sight.' } : await act(to, it.body, it.key);
      readAt = 0; // shows what it did at once
      if (r.error && !blind) distrust(of);
      if (r.error && empty(queue)) r.error += ' What came after it was not sent either.';
      it.resolve(r);
    }
    queue.busy = false;
  }
  /** Input did not go: no key before a picture asked for after that. */
  function distrust(of) {
    if (of !== id) return;
    lost++;
    goodAt = 0;
    offTill = Date.now() + PAUSE_MS;
    $('agent-keys').disabled = true;
  }
  /** What still waits is not sent; how much that was. */
  const empty = (queue = []) => queue.splice(0).map((it) => it.resolve({ error: 'dropped', dropped: true })).length;

  /** Tells the agent the words in the field, or comments on its changes; true when
   * it has them. They stay until then; the same words again are not typed twice. */
  async function tell(text) {
    if (!agent()) return showError('Not sent. ' + (state.notStarted?.[id] ? 'This agent did not start.' : 'This agent has ended or was closed.'));
    const of = id;
    if (told[of]?.text !== text) told[of] = { text, key: newIdempotencyKey() };
    const line = told[of];
    if (line.busy) return;
    line.busy = true;
    const went = inChat() && chat.send(text);
    const r = await send({ text }, line.key);
    line.busy = false;
    if (went) went(!r.error);
    if (r.dropped) return;
    if (r.error) {
      if (!r.lost) line.key = newIdempotencyKey();
      return showError('Not sent. ' + r.error);
    }
    if (told[of] === line) delete told[of];
    arrived(of, text);
    note(r.spoken || 'Sent.');
    return true;
  }

  /** Read anew each time the menu opens; an older computer names nothing to pick. */
  async function readPicks() {
    const a = agent(), of = id;
    if (!$('agent-menu').open || !a || a.view_only || !state.features?.includes('slash-commands')) return;
    const got = await read(path('commands')).catch(() => null);
    if (of === id) put($('act-picks'), () => picksHTML(got?.commands || []));
  }

  /** part and where: what files.js shows of it, if anything; 'term' is its terminal. */
  function open(pane, part, where) {
    const term = part === 'term';
    files.open(pane, term ? undefined : part, where);
    if (pane !== id) start(pane);
    if (term) [tab, picked] = ['term', true];
  }
  function start(pane) {
    if (empty(queues[id])) showError('You left before everything was sent. The last keys or words were not.');
    id = pane;
    put($('act-picks'), () => '');
    chat.open(pane);
    changes = whole = screen = null;
    changesOf = wholeOf = trouble = seen = '';
    [readAt, goodAt, end, tab, picked, looked] = [0, 0, true, '', false, false];
  }

  async function readChanges(a) {
    const turn = [id, a.state_since].join();
    if (turn === changesOf) return;
    changesOf = turn;
    const of = id;
    const got = await read(path('changes')).catch(() => null);
    if (of === id) { changes = got; repaint(); }
  }

  /** What tells one of its last words from the next: a session has no journal. */
  const wordsOf = (a) => [id, a.view_only ? a.state_since : (a.journal || []).at(-1)?.at].join();

  /** Its last words whole. While it works they may be newer than the journal's,
   * so they are read when a turn has ended. */
  async function readWhole(a) {
    if (!(a.view_only || text((a.journal || []).at(-1)?.last_assistant)) || a.state === 'working') return;
    const entry = wordsOf(a);
    if (entry === wholeOf) return;
    wholeOf = entry;
    whole = null;
    const of = id;
    const got = await read(path('message')).catch(() => null);
    if (of === id && entry === wholeOf) { whole = got; repaint(); }
  }

  async function readScreen() {
    const of = reading = id;
    const at = readAt = Date.now(), before = lost;
    const got = await read(path('screen?ansi=1' + (screen ? '&hash=' + encodeURIComponent(screen.hash) : ''))).catch(() => null);
    if (reading === of) reading = '';
    if (of !== id) return;
    trouble = got ? '' : 'The terminal could not be read. The keys are off until it can.';
    if (got && !got.unchanged) screen = got;
    if (got && screen && before === lost) goodAt = at;
    paint();
  }

  function markSeen(a) {
    const at = a.attention;
    const turn = [id, at?.turn].join();
    if (turn === seen) return;
    seen = turn; // once: another page may mark it as unread
    if (at?.turn === undefined || at.seen >= at.turn) return;
    act(path('seen'), { turn: at.turn });
  }

  function paint() {
    const left = outbox.left(id); // it closed, and words for it wait: its chat shows them
    const a = agent() || left;
    const gone = Boolean(state.appState) && !agent();
    const g = a && group(a);
    const why = gone && state.notStarted?.[id];
    // It opens on its chat, or on its terminal when it waits for something only that can answer.
    if (left) tab = 'chat';
    if (a && !tab) tab = !state.offline && (a.state === 'blocked' || a.last_block?.unread) && !state.appState.questions?.some((q) => q.pane_id === id) ? 'term' : 'chat';
    if (tab === 'chat' && !chatOffered(state.features)) tab = 'latest';
    // It has no chat to show: its terminal, once words on their way have gone, which go there only in sight.
    if (a && !a.view_only && tab === 'chat' && !picked && !left && !state.offline && chat.none() && !queues[id]?.busy) {
      if ($('agent-chat').contains(document.activeElement)) $('tab-term').focus();
      tab = 'term';
    }
    $('tab-chat').hidden = !chatOffered(state.features);
    $('agent-title').textContent = a ? nameOf(a) : why ? 'Did not start' : gone ? 'Agent closed' : '';
    // Without an answer nobody knows what it does now: an empty dot.
    const limit = a && !left && g === 'done' && limitLook(a, state.offline ? state.seenAt : undefined);
    $('agent-state').textContent = limit ? limit.short : a && !left && !state.offline ? GROUPS[g] : '';
    $('agent-state').className = 'st ' + (limit ? (limit.over ? 'limited over' : 'limited') : state.offline && a ? 'unknown' : g || '');
    $('agent-offline').hidden = !state.offline || !a;
    $('agent-offline-text').textContent = 'Offline' + (state.seenAt ? ' · as of ' + asOf(state.seenAt) : '');
    const part = a && files.part();
    // Files and Changes say whose computer they read, once a second one is known.
    const computer = part && state.appState.agents.some((x) => x.computer) ? a.computer || state.host : '';
    $('agent-where').textContent = a ? [computer, whereOf(a)].filter(Boolean).join(' · ') + (a.state_since ? ', ' + stateFor(a.state_since) : '') : '';
    $('agent-code').textContent = a?.code_state || '';
    $('agent-code').hidden = !a?.code_state;
    const pr = /^https:\/\//.test(a?.pull_request?.url) && a.pull_request;
    $('agent-pr').textContent = pr ? pr.line : '';
    $('agent-pr').href = pr ? pr.url : '';
    $('agent-pr').hidden = !pr;
    $('agent-menu').hidden = $('agent-tabs').hidden = !a || Boolean(left);
    const on = part ? (part === 'changes' ? part : 'files') : tab;
    for (const t of ['latest', 'chat', 'term', 'changes', 'files']) $('tab-' + t).setAttribute('aria-pressed', String(on === t));
    const inTerm = Boolean(a) && term(), inLive = inTerm && isLive();
    const says = inLive ? LIVE_SAYS[live.status()] || '' : trouble;
    $('agent-trouble').textContent = says;
    $('agent-take').hidden = !inLive || live.status() !== 'busy';
    $('agent-trouble').className = 'sm ' + (live.status() === 'opening' ? 'mu' : 'bad');
    $('agent-trouble').hidden = !says || !inTerm;
    const unread = a?.last_block?.unread && !part;
    $('agent-unread').hidden = !unread;
    put($('agent-unread'), () => (unread ? '<p>' + esc(unreadSays(a.last_block)) + '</p>' + (state.appState.demo ? '' : misreadButton(id)) : ''));
    const tall = $('agent-plan').offsetHeight;
    const withBar = !(inTerm || part || left) && a;
    plan.paint(withBar || null); // first: what runs has the place it leaves
    background.paint(withBar || null, shows());
    const entry = background.entry() && Boolean(withBar), stands = [id, on, entry].join();
    reveal($('agent-plan'), !entry && !($('plan-line').hidden && $('run-line').hidden), stands === barAt, tall);
    barAt = stands;
    const talk = Boolean(a) && inChat() && !entry;
    $('agent-latest').hidden = inTerm || talk || entry || Boolean(part);
    $('agent-chat').hidden = !talk;
    $('agent-files').hidden = !part;
    $('agent-term').hidden = !inTerm || inLive;
    $('agent-live').hidden = !inLive;
    keys.paint(inTerm);
    if (a) {
      $('act-pin').textContent = a.attention?.pinned ? 'Unpin' : 'Pin to the top';
      $('act-pin').hidden = !a.attention;
      $('act-unread').hidden = g !== 'done' || !a.attention?.turn || a.attention.unread;
      $('act-running').hidden = !offered(state, a);
      $('act-running-n').textContent = state.offline ? '' : runShort(a.running, a.state === 'done' || a.state === 'idle');
      $('act-interrupt').hidden = g !== 'working';
      $('act-space').hidden = !a.workspace || Boolean(a.computer) || Boolean(state.appState?.demo);
      $('act-terminal').hidden = !a.terminal;
      $('act-terminal').dataset.go = 'agent/' + encodeURIComponent(a.terminal || '');
      $('act-space').dataset.go = 'spaces/' + encodeURIComponent(a.workspace);
    }
    put($('agent-latest'), () => (why ? '<div class="hero mu"><p>' + esc(why) + '</p><p>Look in its terminal on ' + esc(state.host || 'your computer') + ', if it is still open.</p></div>' : gone ? '<p class="hero mu">This agent has ended or was closed.</p>' : a ? latestHTML(a, changes, here(), wordsOf(a) === wholeOf ? whole : null) : ''));
    if (part) files.paint(a);
    $('act-find').hidden = !talk || !chat.find.known();
    find.paint(talk ? id : '');
    chat.paint(talk ? a : null);
    if (inTerm && !inLive) {
      put($('agent-term'), () => screen ? terminalHTML(screen.text) : trouble ? '' : 'Reading the terminal');
      if (end) $('agent-term').scrollTop = $('agent-term').scrollHeight;
    }
    if (a && shows()) {
      markSeen(a);
      if (!looked && !a.view_only) { looked = true; act(path('code-state'), {}); } // the answer comes with the next state
      if (on === 'latest') { readChanges(a); readWhole(a); }
    }
  }

  // A terminal opens once its place has stopped moving: each size it is given is one for the program too.
  const still = () => live.status() || !$('app-main').getAnimations?.().length;

  function tick() {
    outbox.tick();
    live.show(shows() && term() && agent() && state.appState.herdr === 'socket' && still() ? id : '');
    background.tick(agent(), shows());
    chat.tick(shows() && Boolean(agent()) && inChat() && !background.entry());
    if (!isLive() && reading !== id && shows() && term() && agent() && Date.now() - readAt > READ_MS) readScreen();
    $('agent-keys').disabled = !fresh();
    keys.tick();
    const next = queues[id]?.[0];
    if (next && Date.now() - next.at > FRESH_MS && empty(queues[id])) {
      distrust(id);
      showError('The agent takes too long. The last keys or words were not sent.');
    }
  }

  function press(key, e) {
    keys.press(key, e)?.catch(() => showError('The browser does not let this page read what you copied.'));
  }
  async function pressPicture(key, asked) {
    end = true;
    const r = await send({ keys: [key] }, newIdempotencyKey(), asked);
    if (r.error && !r.dropped) showError((r.lost ? 'Look at the terminal: the key may have arrived. ' : 'Not sent. ') + r.error);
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
  $('agent-menu').addEventListener('toggle', readPicks);
  document.addEventListener('keydown', (e) => find.key(e, inChat() && !background.entry() && agent() && chat.find.known() ? id : ''));
  // A key beside the keyboard leaves the keyboard open.
  $('agent-keys').addEventListener('mousedown', (e) => { if (isLive()) e.preventDefault(); });

  function pressed(b, e) {
    const { key, tab: to, act: what } = b.dataset;
    if (to) { picked = true; background.leaveOne(); }
    if (b.dataset.send) tell(b.dataset.send); // as typed: refused at a question, like any words
    else if (key) press(key, e);
    else if (b.dataset.take) live.take();
    else if (b.dataset.files) files.press(b.dataset.files);
    else if (b.dataset.chat) chat.press(b);
    else if (b.dataset.find) find.open(id);
    else if (what === 'running') { if (!inChat() && tab !== 'latest' || files.part()) turn('chat'); background.show($('agent-menu').querySelector('summary')); }
    else if (background.press(b)) return true;
    else if (to === 'changes' || to === 'files') go(here() + '/' + to);
    else if (to) { tab = to; end = true; if (files.part()) go(here()); else paint(); }
    else if (what === 'pin' || what === 'unread') pinOrUnread(what);
    else if (what) ask(what);
    else return false;
    return true;
  }

  /** Shows words in its chat that go to it some other way; undefined while that is not in sight. */
  const sending = (text) => (inChat() ? chat.send(text) : undefined);

  /** The chat is where words wait; the terminal is where a prompt is that only it can answer. */
  const turn = (to) => { [tab, picked] = [to, true]; if (files.part()) go(here()); else paint(); };

  /** Esc on its page: the entry, or the open list under the title, closes. */
  const escape = () => !$('agent-plan').closest?.('[hidden]') && plan.escape() || background.escape();

  return { open, paint, tick, escape, heard: keys.learn, pressed, tell, sending, agent, chat: () => { if (!inChat()) turn('chat'); }, terminal: () => turn('term'), id: () => id, busy: () => Object.values(queues).some((q) => q.busy) };
}
