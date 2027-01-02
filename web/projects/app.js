// The projects page (dev/design/0026-projects.md, 11): the address says what is
// open (#p3k9, #p3k9/t2, #p3k9/results, #new, #archived), so back, a reload and
// several tabs work. This file reads, sends and draws; the HTML is view.js's, the
// conversation rows.js's over the chat of /voice. A question of an agent goes
// through the card and the route /voice uses, and only from a paired browser.

import { browserAskDeps, createAskFlow } from '../factory/asks.js';
import { esc } from '../static/markdown.js';
import { createApprovals, keepWords, newIdempotencyKey, openQuestions, pageTitle, pressCard, summaryOf, withTicks } from '../voice/approvals.js';
import { createChat, itemHTML, stillSent } from '../voice/chat.js';
import { coalesce } from '../voice/model.js';
import { fitCommand, pressWhole } from '../voice/command.js';
import { createEditFull, fitEdit } from '../voice/edit.js';
import { createNotify } from '../voice/notify.js';
import { MSG, RELOAD, RESCAN, onThisComputer } from '../voice/pairing.js';
import { offerScan } from '../voice/scan.js';
import { onlySteadyTouches } from '../voice/steady.js';
import { put, questionCard } from '../voice/screens.js';
import { followKeyboard } from '../voice/ui.js';
import { createCallBar } from './callbar.js';
import { keepLine, markThread, paintDetail, partOf, signNames, threadAt, threadId } from './detail.js';
import { KEY, seen } from './mark.js';
import { lineSign, projectHref, sign, voiceHref } from './parts.js';
import { projectRows } from './rows.js';
import { createSay, footOf, sayOffered } from './say.js';
import * as suggest from './suggest.js';
import * as html from './view.js';

const $ = (id) => document.getElementById(id);
const enc = encodeURIComponent;
const READ_MS = 15_000, ACT_MS = 60_000, START_MS = 100_000;
const LOOK_MS = 10_000, HIDDEN_MS = 30_000, AGAIN_MS = 3000; // between two looks at a computer that is quiet, or does not answer
const MOVE_MS = 200, STILL_MS = 500; // a card comes in, then it stands still before it takes a tap
const FADE_MS = 150, GO_MS = 500; // the detail comes; a step back in the history has not come
const FIND_MS = 20_000; // so long the page looks what came of a start without an answer
const SLOW_MS = 1000, UNDO_MS = 5000, TOLD_MS = 8000;
const two = matchMedia('(min-width: 860px)'), wide = matchMedia('(min-width: 1100px)'), three = matchMedia('(min-width: 1140px)'); // conversation and detail; the list too; all three
const calm = matchMedia('(prefers-reduced-motion: reduce)');

const state = { appState: null, seenAt: 0, offline: false, host: '', features: [], heads: [], archived: [], listRead: false, off: false };
const views = new Map(), gone = new Map(); // by project: as last read; why it cannot be read
let paired = null; // whether this browser may act; null before it was asked
let route = { page: 'list', id: '', part: '' }, before = ''; // the address before this one
let steps = 0; // of the history, from here back to the project without a part; 0: not known
let picked = ''; // the question on the screen, until you turn to another
let own = 0; // the decision you answer in your own words
let busy = ''; // the act that is on its way
let fresh = ''; // the project whose ready sign stays green while you look at it
let failed = []; // words that did not go: { no, id, text, why, key }
let no = 0, fromForm = false, phones = 0;
const answers = new Map(); // by project/decision: what was pressed here
const stopping = new Set();
const ticked = new Map(), starts = new Map(); // by project/card: the rows ticked here; the start that is on its way, and what came of it
const trays = new Map(); // by project: files that go with the next message

const host = () => state.host || 'Your computer';
const head = (id = route.id) => state.heads.find((h) => h.id === id) || state.archived.find((h) => h.id === id);
const view = (id = route.id) => views.get(id);
const store = (kind, key, value) => { try { const s = globalThis[kind + 'Storage']; if (value === undefined) return s.getItem(key); if (value) s.setItem(key, value); else s.removeItem(key); } catch (_) { /* for this visit only */ } return null; };
const tell = (words) => { $('news').textContent = words + ($('news').textContent === words ? ' ' : ''); };

const SHEETS = { results: 'Results and notes', note: 'Add a note', settings: 'Project settings' };
/** A thread or a brief is open: beside the conversation, or over it where there is no room. */
const inDetail = () => route.page === 'project' && Boolean(route.part) && !SHEETS[route.part] && !state.off && !gone.has(route.id);
const covered = () => inDetail() && !two.matches;
const listBeside = () => wide.matches && (three.matches || !inDetail());

// ---------------------------------------------------------------- who may

let gate = null; // why this browser may not even look
const flow = createAskFlow(browserAskDeps((g) => { gate = g; paint(); }));
const soon = (url, init = {}, ms = READ_MS) => fetch(url, { ...init, signal: AbortSignal.timeout(ms) });
async function authedFetch(url, init, ms) {
  const r = await soon(url, init, ms);
  if (r.status !== 401 || !(await flow.reauth()).ok) return r;
  return soon(url, init, ms);
}

/** One act of yours. What came back, or { error, fix, code }; lost: no answer at
 * all, so the same key can be sent again. */
async function act(path, body, { key = newIdempotencyKey(), method = 'POST', ms = ACT_MS } = {}) {
  const send = () => authedFetch(path, { method, headers: { 'Content-Type': 'application/json', 'Idempotency-Key': key }, body: method === 'DELETE' ? undefined : JSON.stringify(body) }, ms);
  try {
    let r = await send(), got = await r.json().catch(() => ({}));
    if (r.status === 403 && got.code === 'proof_required') {
      paired = (await flow.reauth()).ok;
      if (!paired) { paint(); return { error: 'Pair this browser first.', needsPairing: true }; }
      r = await send();
      got = await r.json().catch(() => ({}));
    }
    return r.ok ? { got } : { status: r.status, code: got.code, fix: got.fix, error: got.error || `Sheepdog answered with an error (${r.status}).` };
  } catch (_) {
    return { error: `${host()} does not answer.`, lost: true };
  }
}
const why = (r) => [r.error, r.fix].filter(Boolean).map(html.sentence).join(' ');

/** Asks whether this browser is paired: on the computer itself it can look without. */
async function look() {
  const r = await flow.reauth().catch(() => ({ ok: false }));
  if (r.ok || !onThisComputer(location.href)) paired = r.ok || !gate;
  else if (!state.offline) paired = false;
  paint();
}

// ---------------------------------------------------------------- reading

const read = (url) => authedFetch(url, { cache: 'no-store' });

async function readState() {
  const r = await read('/api/state');
  if (!r.ok) { if (r.status !== 401) throw new Error(); return; }
  gate = null;
  const app = withTicks(await r.json());
  state.appState = app;
  state.seenAt = Date.now();
  state.off = !app.projects;
  state.heads = app.projects || [];
}

async function readList() {
  const r = await read('/api/projects');
  if (!r.ok) return;
  const got = await r.json();
  [state.heads, state.archived, state.listRead] = [got.projects, got.archived, true];
}

const acts = new Map(); // by project: how many acts were answered with the whole project
let reads = 0;
const readAs = new Map(); // by project: the number of the reading that it is from
async function readView(id) {
  const before = acts.get(id), no = ++reads;
  const r = await read('/api/projects/' + enc(id));
  const got = await r.json().catch(() => ({}));
  if (acts.get(id) !== before) return; // what an act answered meanwhile is newer
  if (r.ok) { views.set(id, got); readAs.set(id, no); gone.delete(id); if (id === route.id) newest = true; } else if (r.status === 404 || r.status === 500) gone.set(id, got);
}

/** Reads what the page shows again, at most once a second. */
const refresh = coalesce(async () => {
  const was = state.heads.map((h) => h.id).join();
  try {
    await Promise.all([readState(), route.id && readView(route.id)]);
    if (state.heads.map((h) => h.id).join() !== was || !state.listRead) await readList();
    if (state.offline) { state.offline = false; listen(); look(); }
    if (!gone.has(route.id)) foundStarts();
  } catch (_) {
    state.offline = true;
  }
  approvals.prune(state.appState);
  paint();
}, () => new Promise((resolve) => { setTimeout(resolve, 1000); }));

/** What an act answered is newer than what was read before it. */
function newer(id, got) {
  if (!got?.runs) return;
  acts.set(id, (acts.get(id) || 0) + 1);
  views.set(id, got);
}
function took(id, got) {
  newer(id, got);
  refresh();
}

let events = null, eventsAgain = 0;
/** A tab in the background holds no connection: a browser has few for one computer,
 * and several tabs would use them all. It looks now and then instead. */
function listen() {
  clearTimeout(eventsAgain);
  events?.close();
  events = null;
  if (gate || (document.hidden && notify.view().act !== 'off')) return;
  const es = events = new EventSource('/events?kinds=project,pending,agent,daemon,push');
  es.addEventListener('open', () => refresh());
  es.addEventListener('log', (e) => { let ev; try { ev = JSON.parse(e.data); } catch (_) { return; } notify.hear(ev); if (!ev.type?.startsWith('push.')) refresh(); });
  es.onerror = () => {
    refresh(); // says so when the computer does not answer
    if (es !== events || es.readyState !== EventSource.CLOSED) return;
    eventsAgain = setTimeout(listen, AGAIN_MS); // after a refusal it gives up by itself
  };
}

// ---------------------------------------------------------------- the address

const parse = () => {
  const [id = '', part = ''] = location.hash.slice(1).split('/').map((s) => { try { return decodeURIComponent(s); } catch (_) { return s; } });
  return { page: id === 'new' || id === 'archived' ? id : id ? 'project' : 'list', id: id === 'new' || id === 'archived' ? '' : id, part };
};

function go() {
  const was = route;
  route = parse();
  stamp(was);
  closeMenus();
  there = true;
  if (was.id !== route.id) {
    store('session', 'projects.draft.' + was.id, was.id ? $('words').value : undefined);
    came.clear();
    [picked, own, busy, fresh, landing, arrived, newest] = ['', 0, '', '', null, true, false];
    $('words').value = (route.id && store('session', 'projects.draft.' + route.id)) || '';
    if (route.id) {
      chat.open(route.id);
      const to = route.id;
      readView(to).then(() => {
        paint();
        if (newest && to === route.id && view()?.not_started && document.activeElement === $('title')) $('words').focus({ preventScroll: true }); // there is nothing to read yet
      }, () => refresh());
    }
  }
  if (route.page === 'new' && was.page !== 'new') openForm();
  if (route.part !== was.part || route.id !== was.id) bring = inDetail();
  paint();
  if (route.part !== was.part || route.id !== was.id) openPart(was);
  if (was.page !== route.page || was.id !== route.id) {
    if (route.page === 'project') $(inDetail() ? 'detail-title' : 'title').focus({ preventScroll: true });
    else if (route.page === 'new') $('name').focus({ preventScroll: true });
    else if (was.page !== route.page && !started()) $('list-title').focus({ preventScroll: true });
  }
}
let begun = false;
const started = () => { const first = !begun; begun = true; return first; };

/** Notes in the history how many steps lead from here back to the project itself: a
 * reload, and a thread that came in the place of another one, keep it. */
function stamp(was) {
  const from = was.page === 'project' && was.id === route.id;
  steps = !route.part ? 0 : history.state?.steps ?? (!from ? 0 : !was.part ? 1 : steps && steps + 1);
  if (route.part && history.state?.steps !== steps) history.replaceState({ steps }, '');
}
/** Another thread in the place of the one that is open: Back leads out, not through all of them. */
function instead(part) {
  history.replaceState(history.state, '', projectHref(route.id) + '/' + enc(part));
  go();
}

let leaving = 0, toField = false; // a step back is on its way; then to the field
/** Closes what lies over the page or beside it: back, when it was opened from there. */
function leave() {
  if (leaving) return;
  const to = route.id ? '#' + enc(route.id) : '#', out = () => { leaving = 0; if (route.part) location.replace(to); };
  if (!steps) return out();
  leaving = setTimeout(out, GO_MS);
  history.go(-steps);
}

// ---------------------------------------------------------------- ready, and seen

/** On this browser, or on any of your devices. */
const opened = (h) => !h.ready_at || (fresh !== h.id && (Boolean(h.opened) || seen()[h.id] === h.ready_at));
let there = false; // you did something since the page shows what it shows: a tab that was left open has read nothing
let shown = {}, sentOpened = '';
function markOpened(h) {
  if (shown.id === h.id && shown.at !== h.ready_at) there = false;
  shown = { id: h.id, at: h.ready_at };
  const all = seen();
  if (!there) return;
  if (paired && h.ready_at && h.line_kind === 'ready' && !h.opened && !document.hidden && sentOpened !== h.id + h.ready_at) {
    const sent = sentOpened = h.id + h.ready_at;
    // An older Sheepdog has no such route: then only this browser knows. Anything else may go better with the next news.
    act(`/api/projects/${enc(h.id)}/opened`, { ready_at: h.ready_at }).then((r) => { if (r.error && r.status !== 404 && r.status !== 405 && sentOpened === sent) sentOpened = ''; });
  }
  if (h.opened && fresh !== h.id) return;
  if (!h.ready_at || h.line_kind !== 'ready' || all[h.id] === h.ready_at || document.hidden) return;
  fresh = h.id;
  store('local', KEY, JSON.stringify({ ...Object.fromEntries(Object.entries(all).filter(([id]) => head(id))), [h.id]: h.ready_at }));
}

// ---------------------------------------------------------------- what asks

const askedIn = new Map(); // by question: the project on whose page it was shown
const draft = (id) => store('session', 'projects.draft.' + id) || '';
const setDraft = (id, words) => store('session', 'projects.draft.' + id, words);
/** Takes words that went out of the field of their project; what was typed since stays. */
function sentDraft(id, words) {
  if (draft(id).trim() === words) setDraft(id, '');
  if (id === route.id && $('words').value.trim() === words) $('words').value = '';
}

/** Who asks is known here by what it works on. */
const named = (a) => { const v = view(), run = v?.runs.find((r) => r.pane_id === a.pane_id); return run ? { ...a, spoken: run.title } : a.pane_id === v?.lead.pane_id ? { ...a, spoken: 'The lead' } : a; };
/** The state with only the questions of this project, for the card of /voice. */
const questionsOf = () => ({ ...state.appState, pending_action: null, agents: (state.appState?.agents || []).map(named), questions: (state.appState?.questions || []).filter((q) => view()?.question_ids.includes(q.id)) });

const approvals = createApprovals({
  postAnswer: async (id, option, key, seen) => {
    if (!paired) return { status: 403, body: { error: 'Pair this browser first.' } };
    const r = await authedFetch('/api/pending/answer', { method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': key }, body: JSON.stringify({ id, [typeof option === 'string' ? 'text' : Array.isArray(option) ? 'options' : 'option']: option, ...seen }) }, ACT_MS);
    return { status: r.status, body: await r.json().catch(() => ({})) };
  },
  signIn: async () => (await flow.reauth()).ok,
  refresh: () => refresh(),
  onChange: () => paint(),
  left: (q, words) => { // to the lead it was about, whichever project is open now
    const id = askedIn.get(q.id);
    if (!id) return;
    const all = [words, id === route.id ? $('words').value : draft(id)].filter(Boolean).join('\n');
    setDraft(id, all);
    if (id === route.id) $('words').value = all;
  },
});

let front = null; // the card on the screen
/** The whole change a question is about, over the page beside the list. */
const full = createEditFull({ $, read: async (url) => { const r = await read(url); return r.ok ? r.json() : null; }, busy: () => approvals.busy() || paired === false, tell,
  closed: () => ($(covered() ? 'detail-ask' : 'cards').querySelector('[data-edit]:not([hidden])') || $(covered() ? 'detail-title' : 'title')).focus({ preventScroll: true }) });
/** What a card shows: another question, or another change under it, and its answers settle again. */
const marked = (q) => (q.card?.pending.edit ? [q.key, ...['state', 'hash', 'head'].map((k) => q.card.pending.edit[k])].join() : q.key);

/** Everything that waits for you here, the oldest first. */
function queue() {
  const v = view();
  if (!v || v.archived || !state.appState) return []; // both are read before the first one is shown
  return [...approvals.cards(questionsOf()).filter((card) => (askedIn.get(card.pending.id) ?? v.id) === v.id).map((card) => ({ key: card.pending.id, at: Date.parse(card.pending.created_at) || 0, card, done: card.phase === 'answered' || card.phase === 'gone', age: Date.now() - (card.at || 0) })),
    ...v.decisions.filter((d) => !d.answer).map((d) => ({ key: 'd' + d.n, at: Date.parse(d.at), decision: d }))].sort((a, b) => a.at - b.at);
}

// ---------------------------------------------------------------- a voice call in another tab

let asker = ''; // who asks in front: 'project', an agent's pane, or nobody
const ofProject = (id) => state.heads.find((h) => h.question_ids?.includes(id) || (h.open_decision && id === `decision:${h.id}/${h.open_decision.n}`));
const bar = createCallBar({
  front: () => (route.page === 'project' && !$('page').hidden ? asker : ''),
  shows(id) { // on a card, or in the list beside or in front
    if (covered()) return id === front?.pending.id;
    const v = view(), here = route.page === 'project' && (v?.question_ids.includes(id) || v?.decisions.some((d) => id === `decision:${v.id}/${d.n}`));
    return here || (listBeside() || route.page === 'list' ? Boolean(ofProject(id)) : false);
  },
  open(id) { const h = ofProject(id); if (h && h.id === route.id && route.part) leave(); else if (h) location.hash = enc(h.id); return Boolean(h); },
  toast: (words) => toast(words), tell, changed: () => paint(),
});

async function decide(id, n, body, option) {
  const key = id + '/' + n, was = answers.get(key);
  if (was && !was.error) return false;
  const now = { option, body: JSON.stringify(body), key: was?.lost && was.body === JSON.stringify(body) ? was.key : newIdempotencyKey() };
  answers.set(key, now);
  paint();
  const slow = setTimeout(() => { now.slow = true; paint(); }, SLOW_MS);
  const r = await act(`/api/projects/${enc(id)}/decisions/${n}`, body, { key: now.key });
  clearTimeout(slow);
  if (r.got) {
    answers.delete(key);
    if (id === route.id && own === n) own = 0;
    tell(body.dismiss ? 'Dismissed.' : 'Your answer is with the lead.');
    took(id, r.got);
  } else if (r.code === 'unknown_item') { // answered on another device
    answers.delete(key);
    if (id === route.id && own === n) own = 0;
    await refresh();
  } else if (r.needsPairing) answers.delete(key);
  else if (r.code === 'unsure') { // it may have gone: the words are not left to be sent again
    answers.set(key, { ...now, error: why(r), terminal: views.get(id)?.lead.pane_id, text: body.text });
    if (id === route.id && own === n) own = 0;
    paint();
    return true;
  }
  else answers.set(key, { ...now, lost: r.lost, error: `Not taken: ${why(r)}${r.lost ? ' Try again.' : ''}` });
  paint();
  return Boolean(r.got);
}

/** When a card has come, and for so long its answers take no tap. */
function settling(box, key) {
  if (box.cameWith !== key) {
    box.cameWith = key;
    box.cameAt = performance.now();
    box.classList.toggle('came', Boolean(key));
    clearTimeout(box.settles);
    if (key) box.settles = setTimeout(() => box.classList.remove('came'), (calm.matches ? 0 : MOVE_MS) + STILL_MS);
  }
}
const tooSoon = (box, e) => e.timeStamp - (box.cameAt ?? -1e9) < (calm.matches ? 0 : MOVE_MS) + STILL_MS;

// ---------------------------------------------------------------- the conversation

let landing = null, arrived = false, newest = false; // arrived: you have just come, newest: and it was read since; landing 'top': the lead's last message goes right under the line
let lastLine = -1; // of the record, as the page last drew it
let beside = false; // what the rows are made from, beside the chat
const chat = createChat({
  state, authedFetch, tell, changed: () => paint(),
  base: (id) => '/api/projects/' + enc(id) + '/chat',
  folder: () => view()?.lead.pane_id || '',
  draw: (got, how) => projectRows(got, { ...how, view: view(), after: below(got), cards: cardHow }),
  around: () => beside,
});

// ---------------------------------------------------------------- the threads the lead suggests

const cardKey = (card) => route.id + '/' + card.n;
const came = new Map(); // by card: since when its button means what it means, on the page that is open
const meaning = (card, key) => JSON.stringify([starts.get(key)?.items || suggest.ticksOf(card, ticked.get(key)), Boolean(starts.get(key)?.items)]);
/** What a card shows of this page: the ticks, and a start from here. */
function cardHow(card) {
  const now = starts.get(cardKey(card)), means = meaning(card, cardKey(card));
  if (came.get(cardKey(card))?.means !== means) came.set(cardKey(card), { means, cameAt: performance.now() }); // also "Start 1" where "Start 2" was
  return { kept: ticked.get(cardKey(card)), busy: now?.items, says: now?.says, shut: state.offline || paired === false };
}
const cardOf = (n) => view()?.suggestions?.find((c) => c.n === Number(n));

/** One tap, one request: without an answer the page looks what came of it, and never sends it again. */
async function startThreads(card, ids) {
  const id = route.id, key = cardKey(card), items = suggest.inOrder(card, ids), before = new Map(card.items.map((i) => [i.id, i.failed?.at]));
  if (!items.length || starts.get(key)?.items || state.offline) return false;
  starts.set(key, { items });
  paint();
  const r = await act(`/api/projects/${enc(id)}/suggestions/${card.n}/start`, { items }, { ms: START_MS });
  starts.delete(key);
  if (r.got) took(id, r.got);
  else if (r.lost) {
    starts.set(key, { items, says: suggest.NO_ANSWER, lost: { before, until: Date.now() + FIND_MS } });
    tell(suggest.NO_ANSWER);
    refresh();
  } else if (r.needsPairing) $('pair-code').focus();
  else {
    starts.set(key, { says: why(r) });
    tell(why(r));
    refresh();
  }
  paint();
  return Boolean(r.got);
}
/** What came of a start without an answer: it stays locked until each row has its
 * thread or a new reason why not, or for so long. */
function foundStarts() {
  for (const [key, { items, lost }] of starts) {
    const [id, n] = key.split('/');
    if (!lost || id !== route.id || !view()) continue;
    const card = cardOf(n), known = (i) => i.run || (i.failed && i.failed.at !== lost.before.get(i.id));
    if (!card || card.old || card.items.filter((i) => items.includes(i.id)).every(known)) starts.delete(key);
    else if (Date.now() > lost.until) { starts.set(key, { says: suggest.STILL_NONE }); tell(suggest.STILL_NONE); }
  }
}
const looking = () => [...starts].some(([key, { lost }]) => lost && key.startsWith(route.id + '/'));
/** The words about a suggestion go into the field, over the page of it. */
function begin(words) {
  const away = Boolean(route.part) && !(inDetail() && two.matches); // beside the field it can stay open
  toField = away;
  if (away) leave();
  $('words').value = words + $('words').value;
  store('session', 'projects.draft.' + route.id, $('words').value);
  grow();
  paint();
  $('words').setSelectionRange?.(words.length, words.length);
  if (!away) $('words').focus();
}

const held = () => state.appState?.agents?.find((a) => a.pane_id === view()?.lead.pane_id)?.held_message;

const drafts = new Map(); // by project: the first message that was taken from the computer already
/** A first message whose lead could not be started is on the computer: what this page does not have itself stands as not sent. */
function keepDraft(v) {
  if (!v.not_started || !v.draft || drafts.get(v.id) === v.draft) return;
  drafts.set(v.id, v.draft);
  if (firstGoes.has(v.id) || failed.some((f) => f.id === v.id) || $('words').value.trim() === v.draft) return;
  failed.push({ no: ++no, id: v.id, text: v.draft, why: 'The agent did not start.', key: '', unsure: false, after: -1, at: Infinity });
}

/** The page's own rows under the conversation. */
function below(got) {
  const v = view(), rows = [], h = held(), works = v.lead.state === 'working' && !v.archived;
  lastLine = got.items.at(-1)?.line ?? -1;
  failed = failed.filter((f) => !(f.unsure && f.id === v.id && !stillSent([f], got.items).length)); // it did reach the lead
  keepDraft(v);
  if (!v.not_started && drafts.delete(v.id)) failed = failed.filter((f) => f.id !== v.id || f.text !== v.goal); // it began, from here or elsewhere
  for (const f of failed.filter((x) => x.id === v.id)) {
    if (f.unsure) {
      rows.push(['f' + f.no, 'user unsent-row', `${itemHTML({ kind: 'user', text: f.text })}<p class="foot-row"><span role="alert">${esc(f.why)}</span><a class="act" href="${voiceHref(v.lead.pane_id, 'term')}" data-k="f${f.no}">Open its terminal</a></p>`]);
      continue;
    }
    rows.push(['f' + f.no, 'user unsent-row', `${itemHTML({ kind: 'user', text: f.text })}<p class="foot-row"><span class="bad" role="alert">Not sent. ${esc(f.why)}</span><button class="act" data-act="again" data-n="${f.no}">Try again</button><button class="act" data-act="edit" data-n="${f.no}">Change</button></p>`]);
  }
  if (h) {
    rows.push(['held' + h.id, 'user held-row', `${itemHTML({ kind: 'user', text: h.text })}<p class="mu sm">${esc(works ? 'Waits until the lead is done' : h.line)}</p><p class="foot-row">${works ? '' : '<button class="act" data-act="held-send">Send now</button>'}<button class="act" data-act="held-edit">Change</button><button class="act" data-act="held-take">Take back</button></p>`]);
  }
  if (v.not_started && !v.archived && !rows.length && !got.sent?.length) rows.push(['empty', 'begin', html.emptyHTML(v, host())]);
  const silent = !got.items.some((it) => it.kind === 'assistant') && !got.more;
  if (silent && v.line_kind === 'working' && !v.runs.length) {
    const can = phones ? 'off' : notify.view().act;
    rows.push(['leave', 'hint', `<p>You can leave. ${can === 'off' ? 'Sheepdog tells you when it needs you or is ready.' : can === 'on' ? 'Turn on notifications to be told when it needs you or is ready.' : 'The work goes on without this page.'}</p>${can === 'on' ? '<button class="act" data-act="notify">Turn on notifications</button>' : ''}`]);
  } else if (works) rows.push(['works', 'works', '<p><i></i>The lead is working</p>']);
  if (v.line_kind === 'ready' && v.results) {
    const notes = v.notes.length;
    rows.push(['ready', 'ready-row', `<a class="pill" href="${projectHref(v.id)}/results" data-k="results"><svg class="g" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 3h8l4 4v14H6zM14 3v4h4"/></svg>${v.results} result${v.results === 1 ? '' : 's'}${notes ? `, ${notes} note${notes === 1 ? '' : 's'}` : ''}</a>`]);
  }
  return rows;
}

/** Opened for the first time since it is ready: what the lead says last stands on top. */
function land() {
  const box = $('agent-chat-rows'), to = [...box.querySelectorAll('.it.assistant')].at(-1);
  if (landing !== 'top' || !to) return;
  to.classList.add('landed');
  box.style.setProperty('--tail', '0px');
  const room = box.clientHeight - (box.scrollHeight - to.offsetTop) - 8;
  box.style.setProperty('--tail', Math.max(0, room) + 'px');
  box.scrollTop = to.offsetTop - 24;
}

const firstGoes = new Set(); // the projects whose first message is on its way from here
async function say(text, files = [], key) {
  const id = route.id, all = [text, ...files].filter(Boolean).join('\n');
  landing = null;
  const first = Boolean(view()?.not_started); // it waits for the lead to start
  if (first) firstGoes.add(id);
  const went = chat.send(all), after = lastLine, k = key || newIdempotencyKey();
  const r = await act(`/api/projects/${enc(id)}/say`, { text: all }, { key: k, ms: first ? START_MS : ACT_MS });
  firstGoes.delete(id);
  if (r.got?.kind === 'held') await refresh(); // it stands below as what waits
  if (id === route.id) went(r.got?.kind === 'sent');
  if (r.error) {
    const unsure = r.code === 'unsure';
    failed.push({ no: ++no, id, text: all, why: why(r), key: r.lost ? k : '', unsure, after, at: Infinity });
    tell((unsure ? '' : 'Not sent. ') + why(r));
    paint();
    return;
  }
  refresh();
}

// ---------------------------------------------------------------- files that go with a message

const tray = () => trays.get(route.id) || [];
async function addFiles(files) {
  const id = route.id, pane = view()?.lead.pane_id;
  if (!pane && !view()?.not_started) return;
  for (const file of files) {
    const it = { no: ++no, name: file.name || 'Picture', file };
    trays.set(id, [...(trays.get(id) || []), it]);
    paint();
    const body = new FormData();
    body.append('file', file, it.name);
    try {
      const r = await authedFetch(pane ? `/api/agents/${enc(pane)}/attachments` : '/api/attachments', { method: 'POST', headers: { 'Idempotency-Key': newIdempotencyKey() }, body }, START_MS);
      const got = await r.json().catch(() => ({}));
      if (r.ok) it.path = got.path; else it.error = got.error || 'not taken';
    } catch (_) { it.error = `${host()} does not answer`; }
    paint();
  }
}
const trayHTML = () => tray().map((f) => `<span class="chip${f.error ? ' bad' : ''}"><span class="cut">${esc(f.name)}${f.error ? ': ' + esc(f.error) : f.path ? '' : ', on its way'}</span><button type="button" data-drop="${f.no}" aria-label="Remove ${esc(f.name)}">×</button></span>`).join('');

// ---------------------------------------------------------------- drawing

let told = '', lineNow = '', drawnAt = 0;

function paint() {
  drawnAt = Date.now();
  $('gate').hidden = !gate;
  $('main').hidden = Boolean(gate);
  $('offline').hidden = !state.offline || Boolean(gate);
  $('offline').textContent = state.offline ? `${host()} does not answer. ${state.appState ? 'You see what was there last. ' : ''}Sheepdog keeps trying.` : '';
  if (gate) {
    [$('gate-title').textContent, $('gate-text').textContent] = [gate.title, gate.text];
    $('gate-reload').hidden = !gate.text.startsWith(MSG.store);
    return;
  }
  const known = state.appState && (state.listRead || state.off), any = state.heads.length + state.archived.length > 0;
  let page = state.off ? 'off' : route.page;
  if (page === 'list' && known && !any) page = 'new';
  $('main').dataset.v = !known && page !== 'project' ? 'wait' : page;
  $('main').classList.toggle('alone', known && !any);
  const open = page === 'project' && inDetail();
  if (open) $('main').dataset.detail = ''; else delete $('main').dataset.detail;
  $('detail').hidden = !open;
  paintList();
  $('new').hidden = page !== 'new' || !known;
  $('new-cancel').hidden = !any;
  if (!$('new').hidden) paintForm();
  $('page').hidden = page !== 'project' || gone.has(route.id);
  const none = page === 'off' ? '<h1>Projects are not on this computer yet</h1><p class="mu">Update Sheepdog there to use them.</p><a class="pill" href="/voice">Open your agents</a>'
    : page === 'project' && gone.has(route.id) ? (gone.get(route.id).code === 'record' ? '<h1>This project’s record could not be read</h1><p class="mu">Its agents still run.</p><a class="pill" href="/voice">Open your agents</a>' : '<h1>That project is not here any more</h1><a class="pill" href="/projects" data-act="home">Show the projects</a>') : '';
  $('none').hidden = !none;
  put($('none'), () => none);
  if (!$('page').hidden) paintPage();
  else { put($('aside'), () => ''); beside = false; chat.paint(null); full.close(false); }
  if (open) paintThread(); else { detailOf = ''; paintSheet(); }
  paintPair(page);
  const place = $($('page').hidden || covered() ? 'call-else' : 'call-page');
  if ($('vc').parentElement !== place) place.append($('vc'));
  bar.paint();
  fit();
  const n = state.heads.reduce((sum, h) => sum + (h.needs_you || 0), 0);
  document.title = pageTitle(n, (route.id && head()?.name ? head().name + ' · ' : 'Projects · ') + 'Sheepdog');
}

function paintList() {
  const narrow = !listBeside(), all = route.page === 'archived';
  const heads = all ? state.archived : state.heads;
  $('list-title').textContent = all ? 'Archived' : 'Projects';
  put($('heads'), () => {
    if (!state.listRead) return '<div class="wait"><i></i><i></i><i></i></div>';
    return html.listHTML(heads, { on: route.id, opened, cards: narrow && !all, answer: (h) => answers.get(h.id + '/' + h.open_decision?.n) }) || (all ? '<p class="mu none">Nothing is archived.</p>' : '');
  });
  settling($('heads'), narrow && !all && route.page === 'list' ? state.heads.filter((h) => h.line_kind === 'needs_you').map((h) => [h.id, h.open_decision?.n, h.asks?.question_id].join()).join() : '');
  $('heads').classList.toggle('locked', paired === false);
  const n = state.archived.length;
  $('archived-link').hidden = !n && !all;
  $('archived-link').href = all ? '/projects' : '#archived';
  $('archived-words').textContent = all ? 'Back to the projects' : `Archived (${n})`;
}

/** The line: the words fade over, the ring grows on, nothing moves. */
function paintLine(h, v) {
  const looks = lineSign(h, { opened: opened(h), runs: v?.runs }), words = html.lineHTML({ ...h, stop: v?.stop }, stopping.has(h.id));
  const ring = $('line-sign').querySelector('.arc'), next = / 60"/.test(looks) && /stroke-dasharray="([^"]+)"/.exec(looks)?.[1];
  if (ring && next && looks.includes('s-working')) ring.setAttribute('stroke-dasharray', next);
  else put($('line-sign'), () => looks);
  if (ring && next) $('line-sign').shown = looks;
  const changed = put($('line-words'), () => words);
  if (changed && lineNow.startsWith(h.id + ' ')) {
    $('line-words').getAnimations?.().forEach((a) => a.cancel());
    if (!calm.matches) $('line-words').animate?.([{ opacity: 0 }, { opacity: 1 }], { duration: MOVE_MS, easing: 'cubic-bezier(.2,.8,.2,1)' });
  }
  const line = h.id + ' ' + $('line-words').textContent;
  if (line !== lineNow && lineNow.startsWith(h.id + ' ') && h.line_kind !== 'needs_you') tell(`${h.name}: ${$('line-words').textContent}`); // the card says the question
  lineNow = line;
}

function paintPage() {
  const v = view(), h = v || head();
  asker = '';
  if (!h) { $('title').textContent = ''; beside = false; paintDock(null); chat.paint(null); return; }
  if (v && arrived && newest) {
    arrived = false;
    if (v.line_kind === 'ready' && !opened(v)) landing = 'top';
  }
  if (v) markOpened(v);
  $('title').textContent = h.name;
  paintLine(h, v);
  $('line-open').hidden = wide.matches || inDetail();
  if ($('line-open').hidden) drop(false);
  $('menu').hidden = !v;
  if (v) {
    put($('menu-body'), () => html.menuHTML(v));
    put($('drop'), () => html.dropHTML(v));
    put($('aside'), () => html.asideHTML(v));
    beside = JSON.stringify([state.host, v.goal, v.not_started, v.draft, v.events.at(-1)?.n, v.runs.map((r) => [r.status, r.title, r.result?.at, r.checked]), v.lead, v.line_kind, v.results, v.notes.length, v.archived, v.runs.map((r) => [r.done, r.of, r.now, r.ended_by, r.said, r.say, r.earlier]), v.suggestions, [...ticked], [...starts], state.offline, paired, held(), failed.length, phones, notify.view().act]);
  } else { beside = false; put($('aside'), () => ''); }
  paintDock(v);
  const box = $('agent-chat-rows');
  chat.paint({ spoken: 'The lead', state: v?.lead.state === 'working' ? 'working' : 'idle' });
  box.classList.toggle('from-top', Boolean(landing) || !box.querySelector('.assistant'));
  if (landing) land(); else box.style.removeProperty('--tail');
  if (v) { signNames(box, v); markThread(box, v, inDetail() ? route.part : ''); }
}
/** The open question of a thread, or the answer it has just got. */
const askOf = (run) => run && queue().find((q) => q.card && q.card.pending.pane_id === run.pane_id && (!q.done || q.age < 2 * MOVE_MS + SLOW_MS));
const openRun = (v) => (inDetail() ? threadAt(v, route.part).run : null);
let bring = false; // a thread was opened: its question comes to the front once it is known
function bringFront(v) {
  if (!bring || !v || !newest || !state.appState) return;
  bring = false;
  const q = askOf(openRun(v)), writes = own || [...$('cards').querySelectorAll('textarea')].some((t) => t.value.trim());
  if (q && !q.done && !writes) picked = q.key;
}

function paintDock(v) {
  const box = $('cards'), had = box.contains(document.activeElement) ? document.activeElement : null, was = had?.dataset.words ? had : null;
  bringFront(v);
  const all = v ? queue() : [], open = all.filter((q) => !q.done);
  if (own && !v?.decisions.some((d) => d.n === own && !d.answer)) own = 0;
  const now = (own && open.find((q) => q.decision?.n === own)) || all.find((q) => q.done && q.age < 2 * MOVE_MS + SLOW_MS) || open.find((q) => q.key === picked) || open[0];
  if (now && !now.done) picked = now.key;
  if (now?.card) askedIn.set(now.key, v.id);
  const place = { at: open.indexOf(now), of: now?.done ? 1 : open.length }, locked = paired === false;
  const over = covered(), shows = over ? askOf(openRun(v)) : now; // under a thread that stands alone no card can be seen
  asker = !shows || shows.done ? '' : shows.decision ? 'project' : shows.card.pending.pane_id || 'project';
  const hears = bar.says();
  put(box, () => (!now ? '' : now.decision ? html.decisionCard(v.id, now.decision, { ...place, answer: answers.get(v.id + '/' + now.decision.n), own: own === now.decision.n, locked, hears })
    : questionCard(now.card, { ...place, mark: sign('needs_you'), busy: approvals.busy() || locked, say: hears })));
  keepWords(box, approvals, was);
  front = shows?.card || null;
  if (front) approvals.saw(front);
  settling(box, now && !now.done ? marked(now) : '');
  full.paint(front);
  settling($('edit-full-answers'), full.on() ? marked(shows) : '');
  if (had && !box.contains(document.activeElement) && document.activeElement !== $('words')) (box.querySelector('[tabindex="-1"]') || $('title')).focus({ preventScroll: true });
  const news = now && !now.done && !own ? now.key : '';
  if (news && news !== told) tell(now.decision ? `The lead asks you: ${now.decision.text}` : summaryOf(now.card.pending));
  told = news || told;
  put($('notice'), () => (v && (!now || v.hold === 'stopped' || v.lead.state === 'gone') ? html.noticeHTML(v, { busy }) : ''));
  const field = v ? html.fieldOf(v, { asksLead: openQuestions(questionsOf()).some((q) => q.pane_id === v.lead.pane_id) }) : { words: 'Message the lead', shut: false };
  const shut = field.shut && !own;
  $('composer').hidden = shut || locked;
  $('shut').hidden = !shut || locked;
  $('shut').textContent = field.words;
  $('words').placeholder = own ? 'Your answer' : field.words;
  $('words').setAttribute('aria-label', own ? 'Your answer' : 'Message the lead');
  $('attach').hidden = Boolean(own);
  $('tray').hidden = !tray().length || shut || locked || Boolean(own);
  put($('tray'), trayHTML);
  $('send').classList.toggle('on', ready());
}
/** Whether there is something to send, and a lead that is known to send it to. */
const ready = () => Boolean(view()) && Boolean($('words').value.trim() || (!own && tray().some((f) => f.path))) && !(!own && tray().some((f) => !f.path && !f.error));

/** A question longer than its place scrolls there, and has no room for a shadow. */
function fit() {
  for (const id of ['cards', 'detail-ask']) { fitCommand($(id)); fitEdit($(id)); }
  const box = $('asks');
  box.classList.remove('long');
  box.classList.toggle('long', box.scrollHeight > box.clientHeight + 1);
}

/** Whether the thread that stands alone has anything that only a paired browser may press. */
const needsPair = () => Boolean(foot.field || $('detail-foot').querySelector('button') || $('detail-ask').querySelector('button'));
/** The box that pairs this browser stands where you would act: under the question, or under the form. */
function paintPair(page) {
  const show = paired === false && (page === 'project' ? !$('page').hidden && (!covered() || needsPair()) : page === 'new' && fromForm);
  const over = covered(), place = $(page === 'new' ? 'new-pair' : over ? 'detail-pair' : 'dock-pair');
  if (show && $('pair').parentElement !== place) place.append($('pair'));
  $('pair').hidden = !show;
  $('asks').classList.toggle('locked', show && page === 'project' && !over);
  const mac = /Mac/.test(navigator.userAgent), other = $('pair').dataset.other || !mac;
  put($('pair-words'), () => (page === 'new' ? 'Creating a project needs a paired browser, once. ' : 'Changes from this page need a paired browser, once. ')
    + (other ? 'In a terminal on this computer, run <code>sheepdog pair --browser here</code> and paste the link it prints.' : 'On this Mac, open the Sheepdog menu-bar app, choose <b>Pair browser…</b>, and type the code it shows.')
    + (page === 'new' ? ' What you wrote is kept.' : ''));
  $('pair-other').hidden = Boolean(other);
  const wants = other ? 'Pairing link' : 'Pairing code'; // as the words above it say
  $('pair-code').placeholder = wants;
  $('pair-code').setAttribute('aria-label', wants);
}

// ---------------------------------------------------------------- what is open: a thread or a brief, or the sheet with results, a note, settings

const sees = (el) => Boolean(el?.isConnected && el.offsetParent);
let opener = null; // the row, link or button that the open part came from
function from(b) {
  const key = ['k', 'agent'].find((x) => b.dataset[x]);
  opener = { el: b, key, value: b.dataset[key], drop: Boolean(b.closest('#drop')) };
}
/** Gives the focus back to where the open part came from, else to the project. */
function back() {
  const { el, key, value, drop: under } = opener || {};
  const to = sees(el) ? el : key && [...document.querySelectorAll(`[data-${key}]`)].find((x) => x.dataset[key] === value && sees(x));
  (to || (under && !$('line-open').hidden ? $('line-open') : $('title'))).focus({ preventScroll: true });
  opener = null;
}
const fade = (el) => { if (!calm.matches) el.animate?.([{ opacity: 0 }, { opacity: 1 }], { duration: FADE_MS }); };

function openPart(was) {
  const sheet = $('sheet'), part = route.page === 'project' ? route.part : '', same = was.id === route.id;
  const had = same && was.part && !SHEETS[was.part]; // a thread was open
  clearTimeout(leaving);
  leaving = 0;
  $('sheet-error').textContent = $('detail-error').textContent = '';
  if (sheet.open && (!part || inDetail())) sheet.close();
  if (inDetail()) {
    if (!had) fade($('detail'));
    return $('detail-title').focus({ preventScroll: true });
  }
  if (!part) {
    if (!same || !was.part) return;
    if (had) fade($(two.matches ? 'aside' : 'page'));
    if (toField) { toField = false; $('words').focus(); } // and not where it came from
    else if (!had || !$('page').contains(document.activeElement)) back(); // who writes goes on writing
    return;
  }
  if (part === 'settings') { settingsOf = ''; fillSettings(); }
  showSheet();
  $('sheet-scroll').scrollTop = 0;
  (part === 'note' ? $('note-words') : $('sheet-title')).focus({ preventScroll: true });
}
let settingsOf = ''; // the project whose settings the form has
/** Fills the form once, when the project is known: what is typed after that stays. */
function fillSettings() {
  const v = view();
  if (!v || settingsOf === v.id) return;
  settingsOf = v.id;
  $('set-name').value = v.name;
  $('set-atonce').innerHTML = Array.from({ length: v.limits.at_once_max }, (_, i) => `<option>${i + 1}</option>`).join('');
  $('set-atonce').value = String(v.at_once);
}
/** Beside the conversation in a wide window, over it in a narrow one. */
function showSheet() {
  const sheet = $('sheet'), over = !wide.matches;
  if (sheet.open && sheet.matches(':modal') === over) return;
  if (sheet.open) sheet.close();
  if (over) sheet.showModal(); else sheet.show();
}

const alive = (pane) => Boolean(pane && state.appState?.agents?.some((a) => a.pane_id === pane));

function paintSheet() {
  const v = view(), part = route.page === 'project' ? route.part : '';
  $('note-form').hidden = part !== 'note';
  $('set-form').hidden = part !== 'settings' || !v;
  if (!SHEETS[part]) return;
  if (part === 'settings') fillSettings();
  $('sheet-title').textContent = SHEETS[part];
  put($('sheet-body'), () => (v && part === 'results' ? html.resultsHTML(v) : ''));
  if (v) $('set-note').textContent = `${v.limits.today} of ${v.limits.per_day} threads were started in the last 24 hours.`;
}

let detailOf = '', unfolded = ''; // the thread that is drawn; which list under its state is open
function paintThread() {
  const v = view(), { run, offer } = threadAt(v, route.part), mine = askOf(run), open = mine && !mine.done ? mine : null;
  const others = Boolean(v) && (queue().some((q) => !q.done && q.key !== mine?.key) || (v.line_kind === 'needs_you' && !(open && v.needs_you < 2)));
  const is = [route.id, run?.id || offer?.item.id || route.part].join('/');
  if (is !== detailOf) unfolded = '';
  paintDetail($, { v, name: (v || head())?.name, read: Boolean(v) && newest, run, offer, mine, beside: two.matches, others, alive, approvals, shut: approvals.busy() || paired === false, says: bar.says(), busy, open: unfolded, start: offer && { ...cardHow(offer.card), busy: Boolean(starts.get(cardKey(offer.card))?.items) } });
  if (is !== detailOf) {
    if (detailOf) for (const id of ['detail-title', 'detail-scroll', 'detail-foot']) fade($(id));
    $('detail-scroll').scrollTop = 0;
    detailOf = is;
    lineOfDetail.forget();
  }
  paintSay(v, run, is);
  if (!two.matches && open) { askedIn.set(open.key, v.id); approvals.saw(open.card); }
  settling($('detail-ask'), !two.matches && open ? marked(open) : '');
}

// ---------------------------------------------------------------- your words to a thread that ended

const words = createSay({ newId: newIdempotencyKey, host, changed: () => paint(), slowly: SLOW_MS, store: (name, value) => store('session', name, value),
  send: (key, body) => { const [id, run] = key.split('/'); return act(`/api/projects/${enc(id)}/threads/${enc(run)}/say`, body); } }); // act makes a new Idempotency-Key for each press
const sayKey = (run) => route.id + '/' + run.id;
let foot = { field: false, send: false }, footLine = '', pressable = { key: '', at: -1e9 }; // pressable: since when the foot means what it means

function paintSay(v, run, is) {
  const box = $('thread-words'), here = document.activeElement === box, offered = run && sayOffered(state.features);
  foot = { field: false, send: false, line: '', red: false };
  if (offered) {
    const key = sayKey(run), had = words.seen(key, run, readAs.get(v.id) || 0);
    if (had) tell('It opens again with your words.');
    foot = footOf(run, { ...words.how(key), ...(here && !had && box.of === key && { writing: true }) });
    if (box.of !== key || box.value !== words.draft(key)) { [box.of, box.value] = [key, words.draft(key)]; growField(box); }
    box.readOnly = words.busy(key);
    box.placeholder = 'Message ' + run.title;
    box.setAttribute('aria-label', 'Message ' + run.title);
  }
  const field = foot.field && paired !== false;
  $('detail-say').hidden = !field && !foot.line;
  $('thread-field').hidden = !field;
  $('detail-line').textContent = foot.line;
  $('detail-line').hidden = !foot.line;
  $('detail-line').classList.toggle('bad', foot.red);
  paintThreadSend();
  if (here && !field) $('detail-title').focus({ preventScroll: true });
  const line = is + ' ' + foot.line;
  if (foot.red && line !== footLine) tell(foot.line);
  footLine = line;
  const means = [is, field, $('detail-foot').shown].join('\n');
  if (pressable.key !== means) pressable = { key: means, at: performance.now() };
}
const threadReady = () => foot.field && foot.send && !state.offline && Boolean($('thread-words').value.trim());
function paintThreadSend() {
  const on = threadReady();
  $('thread-send').classList.toggle('on', on);
  $('thread-send').setAttribute('aria-disabled', String(!on));
}
async function sayToThread() {
  const v = view(), { run } = threadAt(v, route.part);
  if (!run || !threadReady()) return;
  const id = v.id, r = await words.send(sayKey(run), run, () => reads);
  if (!r) return;
  if (r.got) took(id, r.got); else if (r.needsPairing) $('pair-code').focus(); else refresh(); // what stands there may be old, or the words are there
  paint();
}

// ---------------------------------------------------------------- a new project

let places = null, chosen = false, startKey = { sent: '', key: '' };
async function openForm() {
  for (const at of ['goal', 'folder', 'more']) $(at + '-error').innerHTML = '';
  if (!$('goal').value) $('goal').value = store('session', 'projects.goal') || '';
  const r = await read('/api/spaces').catch(() => null), got = r?.ok ? await r.json().catch(() => null) : null;
  if (!state.listRead || !state.appState) await Promise.all([readState(), readList()]).catch(() => {}); // which folders are taken
  const was = $('folder').value, all = html.foldersOf(got, state.heads, state.appState?.factory);
  places = got && { ...got, all };
  $('folder').innerHTML = html.folderOptions(all);
  chosen = chosen && (was === '/' || all.some((f) => f.path === was && !f.why));
  $('folder').value = chosen ? was : '';
  guess();
  const kinds = (got?.kinds || []).filter((k) => k.kind === 'claude' || k.kind === 'codex');
  $('kind').innerHTML = (kinds.length ? kinds : [{ kind: 'claude', name: 'Claude Code' }]).map((k) => `<option value="${esc(k.kind)}">${esc(k.name)}</option>`).join('');
  models();
  paint();
}
function models() {
  const list = places?.kinds?.find((k) => k.kind === $('kind').value)?.models || [];
  $('model-row').hidden = !list.length;
  $('model').innerHTML = '<option value="">Default</option>' + list.map((m) => `<option>${esc(m)}</option>`).join('');
}
/** Until you choose a folder, a free one is proposed; the line below names it. */
function guess() {
  if (!chosen && places) $('folder').value = html.guessFolder(places.all.filter((f) => !state.appState?.agents?.some((a) => a.cwd === f.path && a.state === 'working')), $('name').value, store('local', 'sheepdog.projects.folder'));
}
const folder = () => ($('folder').value === '/' ? $('folder-path').value.trim() : $('folder').value);

function paintForm() {
  const typed = $('folder').value === '/', agent = $('kind').selectedOptions[0]?.textContent || 'Claude Code';
  $('folder-path').hidden = !typed;
  const name = html.nameFor(folder());
  $('name').placeholder = name;
  put($('more-words'), () => (innerWidth >= 600 ? 'Change agent' : `<span class="set-to">${esc(agent)} · </span>Change`));
  const goal = $('goal').value.trim(), at = name && ` in ${name}`;
  $('new-note').textContent = !goal ? `No agent starts yet. Your first message starts one${at}.` : `An agent starts${at}. Up to 3 agents, called threads, work side by side on your own ${agent} subscription. Anything that needs a permission still asks you.`;
  $('start').disabled = busy === 'start';
  $('start').textContent = busy === 'start' ? (goal ? 'Starting…' : 'Creating…') : startWord();
}

const startWord = () => ($('goal').value.trim() ? 'Start' : 'Create'); // with words an agent really starts

const refuse = (at, r) => {
  for (const x of ['goal', 'folder', 'more']) $(x + '-error').innerHTML = x === at ? html.refusalHTML(r, folder(), state.heads) : '';
  $('goalbox').classList.toggle('wrong', at === 'goal' && r.code === 'bad_input'); // ten open projects are not its fault
  $('folderbox').classList.toggle('wrong', at === 'folder');
  if (at === 'more') $('more').open = true;
  if (at) $(at + '-error').scrollIntoView({ block: 'nearest' });
};

async function start() {
  if (busy) return;
  refuse('');
  const goal = $('goal').value.trim();
  if (!folder()) { refuse('folder', { error: 'Choose a folder first.' }); return ($('folder').value === '/' ? $('folder-path') : $('folder')).focus(); }
  const body = { folder: folder(), ...(goal && { goal }), kind: $('kind').value, ...($('name').value.trim() && { name: $('name').value.trim() }), ...($('model').value && { model: $('model').value }) };
  const sent = JSON.stringify(body);
  if (startKey.sent !== sent) startKey = { sent, key: newIdempotencyKey() };
  busy = 'start';
  paint();
  const r = await act('/api/projects', body, { key: startKey.key, ms: START_MS });
  busy = '';
  if (!r.lost) startKey = { sent: '', key: '' };
  if (r.needsPairing) { fromForm = true; paint(); return $('pair-code').focus(); }
  if (r.error) { refuse(html.fieldOfRefusal(r.code), r.lost ? { lost: true, error: `${host()} did not answer.`, fix: `Press ${startWord()} again: it never makes the same project twice.` } : r); return paint(); }
  fromForm = false;
  store('local', 'sheepdog.projects.folder', body.folder);
  store('session', 'projects.goal', '');
  $('goal').value = $('name').value = '';
  chosen = false;
  state.heads = [r.got, ...state.heads.filter((h) => h.id !== r.got.id)];
  location.replace('#' + enc(r.got.id)); // back goes to the list, not to an empty form
  refresh();
}

// ---------------------------------------------------------------- what buttons do

let toastEnds = 0, toastDoes = null;
function toast(words, label = '', does = null, ms = TOLD_MS) {
  clearTimeout(toastEnds);
  toastDoes = does;
  $('toast-words').textContent = words;
  $('toast-act').textContent = label || 'Close';
  $('toast').hidden = false;
  const end = () => { if ($('toast').matches(':hover, :focus-within')) toastEnds = setTimeout(end, 1000); else $('toast').hidden = true; }; // not from under a finger
  toastEnds = setTimeout(end, ms);
}

/** One act on the open project; its answer is the whole project. */
async function project(name, path, body, options) {
  if (busy && name !== 'stop') return null; // Stop all waits for nothing
  const id = route.id, ofThread = name.startsWith('thread-');
  busy = name;
  if (ofThread) $('detail-error').textContent = '';
  paint();
  const r = await act(`/api/projects/${enc(id)}${path}`, body, options);
  busy = '';
  if (r.got) took(id, r.got);
  else if (r.needsPairing) $('pair-code').focus();
  else if (ofThread && inDetail()) $('detail-error').textContent = why(r);
  else if (route.part && $('sheet').open) $('sheet-error').textContent = why(r);
  else toast(why(r));
  paint();
  return r.got || null;
}

async function archive(on, id = route.id) {
  const r = await act(`/api/projects/${enc(id)}/archive`, { on });
  if (r.needsPairing) return;
  if (r.error) return toast(why(r));
  newer(id, r.got);
  await Promise.all([readState(), readList()]).catch(() => {});
  if (on) {
    if (route.id === id) location.replace('#');
    toast('Archived', 'Undo', () => archive(false, id), UNDO_MS);
  } else {
    if (route.id !== id) location.hash = enc(id);
    tell('It is among your projects again.');
  }
  paint();
}

/** The words of the lead's held message, out of it. */
async function takeHeld() {
  const h = held(), pane = view()?.lead.pane_id;
  if (!h) return null;
  const r = await act(`/api/agents/${enc(pane)}/held/take`, { id: h.id });
  refresh();
  if (r.error) { toast(why(r)); return null; }
  return r.got.text;
}
function write(words) {
  $('words').value = [words, $('words').value].filter((x) => x?.trim()).join('\n');
  grow();
  $('words').focus();
  paint();
}

const DOES = {
  starter: (b) => { if (!firstGoes.has(route.id)) say(html.STARTERS[b.dataset.n][2]); },
  continue: () => project('continue', '/continue', {}),
  reopen: () => project('reopen', '/lead', { how: 'reopen' }, { ms: START_MS }),
  fresh: () => project('fresh', '/lead', { how: 'fresh' }, { ms: START_MS }),
  async stop() {
    const id = route.id;
    stopping.add(id);
    tell('Stopping…');
    await project('stop', '/stop', {});
    stopping.delete(id);
    paint();
  },
  archive: () => archive(true),
  unarchive: () => archive(false),
  own() {
    own = Number(picked.slice(1));
    paint();
    $('words').focus();
  },
  options() {
    own = 0;
    paint();
    $('cards').querySelector('[tabindex="-1"]')?.focus({ preventScroll: true });
  },
  dismiss: (b) => decide(route.id, Number(b.dataset.n), { dismiss: true }),
  'thread-stop': (b) => project('thread-stop', `/threads/${enc(b.dataset.run)}/stop`, {}),
  'thread-close': (b) => project('thread-close', `/threads/${enc(b.dataset.run)}/close`, {}),
  tick(b) {
    const card = cardOf(b.dataset.card);
    if (!card) return;
    ticked.set(cardKey(card), suggest.tick(card, ticked.get(cardKey(card)), b.dataset.item));
    if (starts.get(cardKey(card))?.says) starts.delete(cardKey(card));
    if (came.has(cardKey(card))) came.get(cardKey(card)).means = meaning(card, cardKey(card)); // you changed it yourself
    paint();
  },
  'start-ticked'(b) { const card = cardOf(b.dataset.card); if (card) startThreads(card, suggest.ticksOf(card, ticked.get(cardKey(card)))); },
  'start-one'(b) { const card = cardOf(b.dataset.card); if (card) startThreads(card, [b.dataset.item]); },
  about: (b) => { const of = suggest.suggestionOf(view(), b.dataset.item); if (of) begin(suggest.aboutWords(of.item)); },
  'again-suggest': (b) => { const of = suggest.suggestionOf(view(), b.dataset.item); if (of) begin(suggest.againWords(of.item)); },
  pin: (b) => project('note', '/notes/' + b.dataset.n, { pinned: true }),
  unpin: (b) => project('note', '/notes/' + b.dataset.n, { pinned: false }),
  forget: (b) => project('note', '/notes/' + b.dataset.n, undefined, { method: 'DELETE' }),
  again(b) {
    const f = failed.find((x) => x.no === Number(b.dataset.n));
    failed = failed.filter((x) => x !== f);
    if (f) say(f.text, [], f.key);
  },
  edit(b) {
    const f = failed.find((x) => x.no === Number(b.dataset.n));
    failed = failed.filter((x) => x !== f);
    if (f) write(f.text);
  },
  'held-take': async () => { if (await takeHeld() !== null) tell('Taken back.'); },
  'held-edit': async () => { const words = await takeHeld(); if (words !== null) write(words); },
  async 'held-send'() {
    const r = await act(`/api/agents/${enc(view().lead.pane_id)}/held/send`, { id: held()?.id });
    if (r.error) toast('Not sent. ' + why(r));
    refresh();
  },
  async notify() { await notify.turn(true); paint(); },
  home: () => { location.hash = ''; },
  leave: () => leave(),
  unfold(b) { unfolded = unfolded === b.dataset.of ? '' : b.dataset.of; paint(); },
  'to-question'() {
    const q = askOf(openRun(view()));
    if (q) [picked, own] = [q.key, 0];
    paint();
    $('cards').querySelector('[tabindex="-1"]')?.focus({ preventScroll: true });
  },
};

const notify = createNotify({ state, refresh, go(to) { // the page of a project for its lead's and its threads' agents
  const pane = to.startsWith('agent/') ? decodeURIComponent(to.slice(6)) : '';
  const id = (pane && state.heads.find((h) => h.lead.pane_id === pane)?.id) || state.appState?.agents?.find((a) => a.pane_id === pane)?.project?.id;
  location.href = id ? '#' + enc(id) : '/voice#' + to;
} });

function closeMenus(but) {
  for (const id of ['menu', 'detail-menu']) if (but !== id) $(id).removeAttribute('open');
  if (but !== 'drop' && !$('drop').hidden) drop(false);
}
function drop(open) {
  $('drop').hidden = !open;
  $('line-open').setAttribute('aria-expanded', String(open));
}
const grow = () => growField($('words'));
function growField(t) {
  if (CSS.supports('field-sizing', 'content')) return;
  t.style.height = 'auto';
  t.style.height = t.scrollHeight + 'px';
}

/** Opens a thread: a step of the history, or in the place of the one that is open. */
function openThread(part) {
  if (!inDetail()) location.hash = enc(route.id) + '/' + enc(part);
  else if (threadId(view(), part) !== threadId(view(), route.part)) instead(part);
  else $('detail-title').focus({ preventScroll: true });
}

onlySteadyTouches(document);
document.addEventListener('click', (e) => {
  const b = e.target.closest('button, a'), inMenu = e.target.closest('#menu, #detail-menu'), inDrop = e.target.closest('#drop, #line-open');
  closeMenus(inMenu && !e.target.closest('#menu-body, #detail-menu-body') ? inMenu.id : inDrop ? 'drop' : '');
  if (!b || b.disabled) return;
  const card = b.closest('#cards, #heads, #edit-full-answers, #detail-ask');
  if (card && b.matches('[data-decide], [data-pending-id], [data-act="dismiss"]') && tooSoon(card, e)) return e.preventDefault();
  if (b.closest('#detail-foot, #detail-say') && e.timeStamp - pressable.at < STILL_MS) return e.preventDefault(); // an impatient second tap was for what stood there before
  const d = b.dataset;
  if (d.act === 'start-ticked' && tooSoon(came.get(route.id + '/' + d.card) || {}, e)) return e.preventDefault(); // it comes with its rows ticked
  const part = !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && partOf(b.getAttribute?.('href'), route.id);
  if (part) {
    if (!inDetail() || threadId(view(), part) !== threadId(view(), route.part)) from(b);
    if (!SHEETS[part] && inDetail()) { e.preventDefault(); openThread(part); }
    return;
  }
  if (bar.live() && b.getAttribute?.('href') === '/voice' && bar.there()) return e.preventDefault(); // the page that has the call, and no second one
  if (d.act) { if (b.tagName === 'A') e.preventDefault(); DOES[d.act]?.(b); }
  else if (d.decide) {
    const [id, n] = d.decide.split('/');
    if (paired === false) { location.hash = enc(id); return; } // where it can be paired
    decide(id, Number(n), { option: Number(d.option) }, Number(d.option));
  } else if (d.whole) { pressWhole(b.closest('#detail-ask') || $('cards'), d.whole); fit(); }
  else if (d.pendingId) { if (paired) pressCard(approvals, questionsOf(), d); }
  else if (d.q) {
    const open = queue().filter((q) => !q.done), i = open.findIndex((q) => q.key === picked);
    picked = open[(i + Number(d.q) + open.length) % open.length]?.key || '';
    paint();
  } else if (b.id === 'edit-full-close') full.close();
  else if (d.edit) {
    if (front?.pending.id !== d.edit) return;
    full.open(front.pending, Number(d.file) || 0);
    paint();
  } else if (d.agent && d.tab) location.href = voiceHref(d.agent, d.tab); // the change is in its terminal
  else if (d.agent) { // who asks: its thread, or the lead's own page
    const run = view()?.runs.find((r) => r.pane_id === d.agent);
    if (!run) location.href = '/voice#agent/' + enc(d.agent);
    else if (!inDetail() || threadId(view(), route.part) !== run.id) { from(b); openThread(run.id); }
  } else if (d.chat) { if (d.chat === 'older') landing = null; chat.press(b); }
  else if (d.go) location.href = '/voice#' + d.go; // a file the lead names
  else if (d.tab) location.href = `/voice#agent/${enc(view()?.lead.pane_id || '')}/term`;
  else if (d.drop) { trays.set(route.id, tray().filter((f) => f.no !== Number(d.drop))); paint(); }
});
for (const id of ['to-list', 'new-cancel', 'archived-link']) {
  $(id).addEventListener('click', (e) => { // the list is this page without an address
    if (e.metaKey || e.ctrlKey || e.shiftKey || (id === 'archived-link' && route.page !== 'archived')) return;
    e.preventDefault();
    if (id === 'to-list' && wide.matches && inDetail()) return leave(); // the list stood aside for the thread
    if (before === '' && history.length > 1 && begun) history.back(); else location.hash = '';
  });
}
document.addEventListener('keydown', (e) => {
  if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing || $('chat-picture').open) return;
  if (full.on()) full.close();
  else if ($('menu').open || $('detail-menu').open) { const m = $($('menu').open ? 'menu' : 'detail-menu'); closeMenus(); m.querySelector('summary').focus(); }
  else if (!$('drop').hidden) { drop(false); $('line-open').focus(); }
  else if (own && inDetail() && two.matches && !$('detail').contains(document.activeElement)) DOES.options(); // one thing at a time, the nearer one first
  else if (route.part && !$('sheet').matches(':modal')) leave();
  else if (own) DOES.options();
  else return;
  e.preventDefault();
});
$('sheet').addEventListener('cancel', (e) => { e.preventDefault(); leave(); });
$('sheet').addEventListener('click', (e) => { if (e.target === $('sheet') && $('sheet').matches(':modal')) leave(); }); // beside it
$('sheet-close').addEventListener('click', leave);
$('detail-close').addEventListener('click', leave);
$('detail-back').addEventListener('click', (e) => { if (e.metaKey || e.ctrlKey || e.shiftKey) return; e.preventDefault(); leave(); });
$('line-open').addEventListener('click', () => drop($('drop').hidden));
$('toast-act').addEventListener('click', () => { $('toast').hidden = true; toastDoes?.(); });
for (const id of ['cards', 'detail-ask']) {
  $(id).addEventListener('input', (e) => {
    const q = openQuestions(questionsOf()).find((x) => x.id === e.target.dataset?.words);
    if (q) approvals.write(q, e.target.value);
  });
}

$('composer').addEventListener('submit', async (e) => {
  e.preventDefault();
  const text = $('words').value.trim();
  if (!ready()) return;
  if (own) {
    const id = route.id;
    if (await decide(id, own, { text })) { sentDraft(id, text); grow(); paint(); }
    return;
  }
  const files = tray().filter((f) => f.path).map((f) => f.path);
  trays.delete(route.id);
  $('words').value = '';
  store('session', 'projects.draft.' + route.id, '');
  grow();
  say(text, files);
  $('words').focus();
});
for (const [field, form] of [['words', 'composer'], ['thread-words', 'detail-say']]) {
  $(field).addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return; // Enter also picks a word of an input method
    e.preventDefault();
    $(form).requestSubmit();
  });
}
$('detail-say').addEventListener('submit', (e) => { e.preventDefault(); sayToThread(); });
$('thread-words').addEventListener('input', () => { const t = $('thread-words'); growField(t); words.type(t.of, t.value); paint(); });
$('words').addEventListener('input', () => { grow(); store('session', 'projects.draft.' + route.id, $('words').value); $('send').classList.toggle('on', ready()); });
$('words').addEventListener('paste', (e) => { if (e.clipboardData?.files.length && !own) { e.preventDefault(); addFiles([...e.clipboardData.files]); } });
$('attach').addEventListener('click', () => $('file').click());
$('file').addEventListener('change', () => { addFiles([...$('file').files]); $('file').value = ''; });

$('new').addEventListener('submit', (e) => { e.preventDefault(); start(); });
$('goal').addEventListener('input', () => { store('session', 'projects.goal', $('goal').value); paint(); });
$('goal').addEventListener('keydown', (e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); start(); } });
$('folder').addEventListener('change', () => { chosen = Boolean($('folder').value); refuse(''); paint(); if ($('folder').value === '/') $('folder-path').focus(); });
$('kind').addEventListener('change', () => { models(); paint(); });
$('name').addEventListener('input', guess);
for (const id of ['name', 'folder-path']) $(id).addEventListener('input', () => paint());

$('pair-other').addEventListener('click', () => { $('pair').dataset.other = '1'; paint(); $('pair-code').focus(); });
$('pair').addEventListener('submit', async (e) => {
  e.preventDefault();
  $('pair-go').disabled = true;
  const r = await flow.pairWithCode($('pair-code').value).catch(() => ({ ok: false, message: `${host()} did not answer.` }));
  $('pair-go').disabled = false;
  $('pair-error').textContent = r.ok ? '' : r.message;
  if (!r.ok) return $('pair-code').focus();
  paired = true;
  $('pair-code').value = '';
  store('local', 'sheepdog.projects.paired', String(Date.now())); // the other tabs look again
  tell('This browser is paired.');
  paint();
  if (fromForm && route.page !== 'project') return start();
  for (const id of ['cards', 'detail-ask']) settling($(id), '');
  paint(); // the card takes no tap at once
  (covered() ? $('detail-ask').querySelector('[tabindex="-1"]') || $('detail-title') : $('cards').querySelector('[tabindex="-1"]') || $('words')).focus({ preventScroll: true });
});

$('note-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const text = $('note-words').value.trim();
  if (!text) return $('note-words').focus();
  if (!await project('note', '/notes', { text, pinned: $('note-pin').checked })) return;
  $('note-words').value = '';
  $('note-pin').checked = false;
  tell('The note is added.');
  leave();
});
$('set-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (await project('settings', '/settings', { name: $('set-name').value.trim(), at_once: Number($('set-atonce').value) })) leave();
});

$('gate-reload').addEventListener('click', () => location.reload());
offerScan($('gate-scan'), { without: () => { $('gate-paste').hidden = false; }, paired: async (p) => {
  const says = (title, text) => { gate = { title, text }; paint(); };
  $('gate-scan').hidden = true;
  says('Pairing…', 'Making this browser\'s key.');
  const r = await flow.pairWithCode(p.code).catch((x) => ({ ok: false, message: String(x?.message || x) }));
  $('gate-scan').hidden = r.ok || r.message === MSG.store;
  if (r.message === MSG.store) return says(RESCAN.title, RESCAN.text);
  if (!r.ok) return says('Could not pair', r.status === 410 ? MSG.used : r.message);
  [gate, paired] = [null, true];
  listen();
  refresh();
} });
if (gate === RELOAD) $('gate-scan').hidden = true;

window.addEventListener('hashchange', (e) => { before = new URL(e.oldURL).hash; go(); });
window.addEventListener('storage', (e) => { if (e.key === 'sheepdog.projects.paired') look(); else if (e.key === KEY) paint(); });
for (const type of ['pointerdown', 'keydown', 'wheel']) document.addEventListener(type, () => { if (!there) { there = true; paint(); } }, { passive: true });
document.addEventListener('visibilitychange', () => { there ||= !document.hidden; listen(); if (!document.hidden) { refresh(); if (paired === false) look(); } });
wide.addEventListener('change', () => { paint(); if ($('sheet').open) showSheet(); });
three.addEventListener('change', () => paint());
let under = null; // what had the focus in the conversation when the thread went over it
two.addEventListener('change', () => {
  const at = document.activeElement, was = under;
  under = null;
  paint();
  if (covered() && $('page').contains(at)) { under = at; $('detail-title').focus({ preventScroll: true }); }
  else if (!covered() && was && (!at || at === document.body || $('detail').contains(at))) was.focus({ preventScroll: true });
});
const lineOfChat = keepLine($('agent-chat-rows'), { rows: () => $('agent-chat-rows').children, free: () => !landing && !$('agent-chat-end').hidden }); // at the end the chat stays there by itself
const lineOfDetail = keepLine($('detail-scroll'), { rows: () => [...$('detail-ask').children, ...$('detail-body').children] });
if (window.ResizeObserver) new ResizeObserver(() => { lineOfDetail.sized(); fit(); }).observe($('detail-scroll'));
if (window.ResizeObserver) new ResizeObserver(() => {
  const box = $('agent-chat-rows');
  box.style.setProperty('--bar', (box.offsetWidth - box.clientWidth) / 2 + 'px'); // the words stay over the field's
  if (landing) land();
  lineOfChat.sized();
  fit();
}).observe($('agent-chat-rows'));
for (const type of ['wheel', 'touchmove', 'keydown']) $('agent-chat-rows').addEventListener(type, () => { landing = null; }, { passive: true }); // you read on your own from here
followKeyboard();

setInterval(() => {
  const shown = !document.hidden && !gate;
  bar.tick();
  chat.tick(shown && !state.offline && route.page === 'project' && !$('page').hidden && Boolean(view()));
  const rest = document.hidden ? HIDDEN_MS : state.offline ? AGAIN_MS : LOOK_MS;
  if (!gate && (Date.now() - drawnAt > rest || (shown && !state.offline && looking()))) refresh();
  if (shown && $('cards').querySelector('.ok, .gone')) paint(); // a card that was answered makes room
  approvals.prune(state.appState); // of every project: another one being open ends no question
}, 300);

soon('/api/hello').then((r) => r.json()).then((h) => { state.host = h.computer?.name || ''; state.features = h.features || []; paint(); }).catch(() => {});
listen();
look();
refresh().then(() => {
  // A wide window has room for a project beside the list: the one that needs you, or the newest.
  const first = html.sorted(state.heads)[0];
  if (route.page === 'list' && wide.matches && first) { history.replaceState(null, '', '#' + enc(first.id)); go(); there = false; }
  if (route.page === 'list' && state.listRead && !state.heads.length && !state.archived.length) openForm().then(() => $('name').focus({ preventScroll: true }));
  if (!$('new').hidden && route.page === 'new' && (document.activeElement || document.body) === document.body) $('name').focus({ preventScroll: true }); // it was hidden when the page came
  read('/api/push/status').then((r) => r.json()).then((p) => { phones = p.enabled ? p.devices : 0; paint(); }).catch(() => {});
});
go();
