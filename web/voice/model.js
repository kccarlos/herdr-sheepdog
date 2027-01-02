// What the /voice app shows, worked out from /api/state, /api/conversation and
// the call. Pure, no DOM, so node --test covers it (model.test.mjs).

const trimmed = (s) => String(s ?? '').trim();
const MIN = 60_000;

/** A session that waits for an answer only the place it was started in takes. */
export const waitsElsewhere = (a) => Boolean(a?.view_only) && a.attention?.group === 'needs_you';
export const WAITS_SAYS = 'Waits for you. Answer it where you started it.';

export const nameOf = (a) => trimmed(a.spoken) || trimmed(a.alias) || 'An agent';

/** Where the user moved the agent's row: 'later', 'put_away' or ''. */
export const movedTo = (a) => (a?.attention?.later ? 'later' : a?.attention?.put_away ? 'put_away' : '');

/** Its turn is over, but something it started still runs: it is listed under Working. At a usage
 * limit it is not: that says more. Only a daemon with agent-running sends these. */
export const stillRuns = (a) => Boolean(a?.attention?.still_running && a.running && !a.usage_limit && !a.view_only);

/** "now", "6 min", "10:02" or "21 Sep": when something happened, in little room. */
export function ago(ts, now = Date.now()) {
  const t = Date.parse(ts);
  if (!(t > 0)) return '';
  if (now - t < MIN) return 'now';
  if (now - t < 60 * MIN) return `${Math.floor((now - t) / MIN)} min`;
  return sameDay(t, now) ? clock(t) : new Date(t).toLocaleDateString([], { day: 'numeric', month: 'short' });
}
/** How long something lasts, as the app says it: "3 min", "1 h 5 min", "3 days"; "" in the first minute. */
function lasted(since, now) {
  const min = Math.floor((now - Date.parse(since)) / MIN), hours = Math.floor(min / 60);
  return !(min >= 1) ? '' : min < 60 ? min + ' min' : hours >= 48 ? Math.floor(hours / 24) + ' days' : hours + ' h' + (min % 60 ? ' ' + (min % 60) + ' min' : '');
}
/** Beside an agent, how long it has been so: the same time as in its chat. */
export const stateFor = (since, now = Date.now()) => (Date.parse(since) > 0 ? lasted(since, now) || 'now' : '');
/** The last line of a chat: "Working…" in the first minute, then "Working for
 * 3 min" and "Working for 1 h 5 min". since: the agent's state_since. */
export const workingFor = (since, now = Date.now()) => { const time = lasted(since, now); return time ? 'Working for ' + time : 'Working…'; };
const sameDay = (a, b) => new Date(a).toDateString() === new Date(b).toDateString();
export const clock = (t) => new Date(t).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
/** "14:32", on another day "Dec 30, 14:32". */
export const asOf = (t, now = Date.now()) => (sameDay(t, now) ? clock(t) : new Date(t).toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }));
export const dayOf = (t, now) => (sameDay(t, now) ? 'Today' : sameDay(t, now - 24 * 60 * MIN) ? 'Yesterday' : new Date(t).toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' }));

/** The agents of Now by group, in the daemon's order (attention.Compare). An
 * agent whose question is on a card, or that works for a listed factory
 * project or for a project with a lead, has no row of its own, unless it needs the user some other way. Nor
 * has one whose terminal only carries sessions: they are listed themselves.
 * What the user put off or put away is in its own two groups, and in no list. */
export function nowGroups(app, questions = []) {
  const asked = new Set(questions.map((q) => q.pane_id));
  const projects = new Set((app.factory || []).map((p) => p.id));
  const groups = { needs_you: [], working: [], running: [], done: [], not_running: [], later: [], put_away: [] };
  for (const a of app.agents || []) {
    if (movedTo(a)) { groups[movedTo(a)].push(a); continue; }
    const group = stillRuns(a) ? 'working' : groups[a.attention?.group] ? a.attention.group : 'done';
    if (asked.has(a.pane_id)) continue;
    if (group !== 'needs_you' && (a.sessions || a.project || projects.has(a.labels?.['sheepdog.project']))) continue;
    groups[group].push(a);
  }
  const key = (a) => [a.attention?.pinned ? 0 : 1, a.attention?.group === 'done' && a.attention.unread && !stillRuns(a) ? 0 : 1, nameOf(a).toLowerCase()];
  for (const list of Object.values(groups)) {
    list.sort((a, b) => { const [x, y] = [key(a), key(b)]; return x[0] - y[0] || x[1] - y[1] || (x[2] < y[2] ? -1 : x[2] > y[2] ? 1 : 0); });
  }
  return groups;
}

/** Words as the search compares them, like the daemon's workerlog.SearchWords. */
export const searchWords = (s) => String(s ?? '').trim().replace(/\s+/g, ' ').toLowerCase();

/** The agents of the list, as [agent, group], whose name, title, space or
 * folder has the words. One whose question is on a card is among them. */
export function findAgents(app, words) {
  const listed = Object.entries(nowGroups(app)).flatMap(([group, list]) => list.map((a) => [a, group]));
  const folder = (a) => String(a.cwd || '').split('/').filter(Boolean).at(-1);
  return listed.filter(([a]) => [a.spoken, a.alias, a.title, a.workspace_label, folder(a)].some((s) => searchWords(s).includes(words)));
}

/** The panes the arrows step through: who asks, in the state's order, then the
 * list's groups. Opening an agent changes nothing here: the question rows put
 * the open agent's first, and a finished agent moves once it is read. */
export function stepOrder(app, questions = []) {
  const asking = questions.filter((q) => q.pane_id && !q.factory).map((q) => q.pane_id);
  const agents = (app?.agents || []).map((a) => ({ ...a, attention: { ...a.attention, unread: false } }));
  const { later, put_away: away, ...listed } = nowGroups({ ...app, agents }, questions);
  const rest = Object.values(listed).flat().map((a) => a.pane_id);
  return [...new Set([...asking, ...rest])];
}

/** "8 of 20 done" of a factory project. */
export function progress(project) {
  const counts = project.counts || {};
  const total = Object.values(counts).reduce((n, c) => n + c, 0);
  return { done: counts.done || 0, total };
}

const DEVICES = { ios: 'the Sheepdog app', macos: 'the Mac', web: 'another browser' };

/** The call strip: { s (its look), title, cap, act (its one button) }, or null
 * when there is no call. */
export function callView({ on, open, wasOpen, voice, muted, hold, held, speaking, thinking, words, paused, elsewhere, client }) {
  if (!on) {
    if (paused) return { s: 'paused', title: 'Call paused', cap: paused === 'mic' ? 'The microphone stopped. Your agents kept working.' : 'The phone was locked or showed another app. Your agents kept working.', act: 'Go on' };
    if (elsewhere) return { s: 'else', title: `Talking on ${DEVICES[client?.platform] || 'another device'}`, cap: 'One device talks at a time', act: 'Talk here' };
    return null;
  }
  if (!open) {
    return wasOpen
      ? { s: 'wait', title: 'Reconnecting', cap: 'The call goes on by itself' }
      : { s: 'wait', title: 'Connecting', cap: 'Allow the microphone if asked' };
  }
  if (voice === 'closed') return { s: 'paused', title: 'The voice is off', cap: 'Typing works' };
  if (voice === 'reconnecting') return { s: 'wait', title: 'Reconnecting', cap: 'The call goes on by itself' };
  if (voice === 'connecting' || voice === '…') return { s: 'wait', title: 'Connecting', cap: 'The voice is starting' };
  if (speaking) return { s: 'speaking', title: 'Speaking', cap: words || 'Tap the circle to stop' };
  if (hold && !muted) return { s: 'listening', title: 'You talk', cap: words || (held ? 'Let go to send to Sheepdog' : 'Tap the circle to send to Sheepdog') };
  if (hold && !thinking) return { s: 'hold', title: 'Hold to talk', cap: 'Hold the circle and talk to Sheepdog' };
  if (muted && !hold) return { s: 'muted', title: 'Muted', cap: 'You are not heard' };
  if (thinking) return { s: 'thinking', title: 'Thinking', cap: 'Asking your agents' };
  return { s: 'listening', title: 'Sheepdog', cap: words || 'Listening', said: 'Sheepdog is listening' };
}

/** What to do about a microphone the browser did not give, or null. */
export function micProblem(err) {
  switch (err && err.name) {
    case 'NotAllowedError': return { title: 'The browser blocks the microphone', text: 'Allow it under the icon beside the address, then try again. Typing works without it.' };
    case 'NotFoundError': return { title: 'No microphone found', text: 'Connect one, then try again. Typing works without it.' };
    case 'NoMediaDevices': return { title: 'No microphone at this address', text: 'Browsers give it only to https pages and to this computer itself. Typing works without it.' };
    default: return null;
  }
}

const SIDE = { in: 'shepherd', out: 'dog' };
// The page hears a line a little before or after the log has it: how much
// older than the newest item (in event ids, µs) a line's own item may be.
const SLACK = 3_000_000;

/** Joins the history with the lines heard on this page. The history wins: a
 * line leaves once its item is there, and while a line is still open its
 * item, which is shorter, waits. `after` is the newest item when it began;
 * `arrived` has each line's item. */
export function joinLive(items, lines) {
  const used = new Set();
  const hidden = new Set();
  let settled = -1;
  const arrived = [];
  const found = lines.map((line, i) => {
    const words = trimmed(line.text);
    const item = words && items.find((it) => !used.has(it.id) && it.kind === SIDE[line.dir] && it.id > line.after - SLACK
      && (it.text.startsWith(words) || words.startsWith(it.text)));
    if (!item) return false;
    used.add(item.id);
    arrived[i] = item;
    if (line.final) settled = i;
    else hidden.add(item.id);
    return line.final;
  });
  return {
    arrived,
    items: items.filter((it) => !hidden.has(it.id)),
    lines: lines.filter((line, i) => SIDE[line.dir] && trimmed(line.text) && !found[i] && !(line.final && !line.failed && i < settled)),
  };
}

const KEEP = 2000;
/** The voice events this page has read, by id: the daemon hands out only its
 * newest ones, and busy agents push the rest out within minutes. */
export function keepEvents(kept, fresh, most = KEEP) {
  return [...new Map([...kept, ...fresh].map((e) => [e.id, e])).values()].sort((a, b) => a.id - b.id).slice(-most);
}

/** What the conversation's own list leaves out, from the daemon's voice
 * events, oldest first: the orchestrator's replies, with details and next
 * steps, and the updates the voice kept because nobody listened. */
export function readActivity(events) {
  const replies = [];
  const held = new Map();
  for (const { id, ts, type, payload: p = {} } of events) {
    const key = p.push_id || p.text;
    if (type === 'voice.push_released') held.delete(key); // spoken: an ordinary update now
    else if (type === 'voice.push_held' && p.urgency !== 'silent' && trimmed(p.text)) held.set(key, { id, ts, kind: 'push', text: p.text, missed: true, urgent: p.urgency === 'interrupt' });
    else if (type === 'voice.tool_result' && p.name === 'to_supervisor' && !p.cancelled && (p.pending || trimmed(p.spoken))) {
      replies.push({ id, detail: trimmed(p.detail), options: p.pending ? [] : (p.options || []).map(trimmed).filter(Boolean) });
    }
  }
  return { replies, held: [...held.values()] };
}
/** Neither a voice nor an orchestrator is on: words typed to Sheepdog reach nobody. */
export const nobodyAnswers = (app) => app?.voice?.mode === 'off' && !app.brain;

const NONE = { replies: [], held: [] };

const FORGETS = ['start', 'reset', 'context_lost', 'fresh'];
/** What one tap can say now. The daemon treats it as typed words. */
export function nextSteps(items, lines, { replies, held }) {
  if (joinLive(items, lines).lines.some((l) => l.dir === 'in')) return [];
  const said = items.findLast((it) => it.kind === 'shepherd')?.id || 0;
  const over = items.findLast((it) => it.kind === 'notice' && FORGETS.includes(it.subkind))?.id || 0;
  const steps = replies.length && replies.at(-1).id > Math.max(said, over) ? replies.at(-1).options : [];
  return [
    ...(held.some((h) => h.id > said) ? [{ label: 'Catch me up', text: 'Catch me up on what I missed.' }] : []),
    ...steps.map((text) => ({ label: text, text })),
  ];
}

const REPLY_WINDOW = 120_000_000; // µs, as event ids
/** The details of each reply, by the id of the words the voice made of it. */
function detailsOf(items, replies) {
  const by = new Map();
  const shown = items.filter((it) => it.kind !== 'notice');
  for (const r of replies) {
    if (!r.detail) continue;
    const near = [shown.find((it) => it.id >= r.id), shown.findLast((it) => it.id < r.id)];
    const dog = near.find((it) => it?.kind === 'dog' && Math.abs(it.id - r.id) <= REPLY_WINDOW);
    if (dog) by.set(dog.id, [by.get(dog.id), r.detail].filter(Boolean).join('\n\n'));
  }
  return by;
}

/** Joins the newest page with the older ones on the screen. After a sleep so
 * long that they do not meet, the newest page stands alone. */
export function joinPage({ items, older }, page) {
  const first = page.items[0]?.id;
  const kept = items.filter((it) => it.id < first);
  return kept.length && items.at(-1).id >= first
    ? { items: [...kept, ...page.items], older }
    : { items: page.items, older: page.next_before };
}

const NOTICES = { start: 'Sheepdog restarted', reset: 'New conversation' };

/** The rows of the conversation, oldest first: day, me, dog, card or event.
 * `open` has the ids of the questions still on a card: the log calls one
 * "replaced" when another agent asks, but it can still be answered. */
export function conversationRows(items, lines = [], now = Date.now(), open = [], { replies, held } = NONE) {
  const said = (h) => items.some((it) => it.kind === 'push' && it.id > h.id && trimmed(it.text) === trimmed(h.text)); // the event that says so can be missed
  const missed = held.filter((h) => h.id > (items[0]?.id || 0) && !said(h));
  const joined = joinLive([...items, ...missed].sort((a, b) => a.id - b.id), lines);
  const details = detailsOf(joined.items, replies);
  const rows = [];
  let day = 0;
  let asked = '';
  for (const it of joined.items) {
    // A new question is announced in its own words: the question says it.
    const announced = it.kind === 'push' && trimmed(it.text) === asked;
    asked = it.kind === 'approval' ? trimmed(it.text) : '';
    const row = itemRow(it, rows.length > 0);
    if (!row || announced || open.includes(it.pending_id)) continue;
    const t = Date.parse(it.ts);
    if (!day || !sameDay(day, t)) {
      rows.push({ k: 'day', text: `${dayOf(t, now)}, ${clock(t)}` });
      day = t;
    }
    rows.push({ ...row, id: it.id, time: clock(Date.parse(it.answered_at) || t), detail: details.get(it.id) });
  }
  for (const l of joined.lines) rows.push({ k: l.dir === 'in' ? 'me' : 'dog', text: trimmed(l.text), live: !l.final, failed: l.failed, late: l.late, line: l.no });
  return foldUpdates(rows);
}

/** Three or more updates in a row become one row that opens. Closed, it shows
 * two of them: urgent ones before newer ones. */
function foldUpdates(rows) {
  const out = [];
  let run = [];
  const close = () => {
    const away = run.filter((r) => r.icon === 'moon').length;
    const text = away === run.length ? `${away} updates while you were away` : `${run.length} agent updates${away ? `, ${away} while you were away` : ''}`;
    const urgent = (a, b) => Boolean(b.urgent) - Boolean(a.urgent);
    const peek = [...run].sort((a, b) => urgent(a, b) || b.id - a.id).slice(0, 2).sort((a, b) => urgent(a, b) || a.id - b.id).map((r) => r.text);
    out.push(...(run.length < 3 ? run : [{ k: 'fold', id: run[0].id, peek, icon: away ? 'moon' : 'check', text, time: run.at(-1).time, rows: run }]));
    run = [];
  };
  for (const r of rows) {
    if (r.update) { run.push(r); continue; }
    close();
    out.push(r);
  }
  close();
  return out;
}

function itemRow(it, hasContent) {
  const text = trimmed(it.text);
  const who = trimmed(it.agent) || 'An agent';
  switch (it.kind) {
    case 'shepherd': return { k: 'me', text };
    case 'dog': return { k: 'dog', text };
    case 'push': return it.urgency === 'interrupt' ? { k: 'ev', icon: 'ask', text } : { k: 'ev', icon: it.missed ? 'moon' : 'check', text, update: true, urgent: it.urgent };
    case 'card': return it.card ? { k: 'card', text, card: it.card } : { k: 'ev', icon: 'doc', text };
    case 'approval':
      if (it.resolution === 'open') return null; // its card is on the screen
      if (it.resolution === 'confirmed') return { k: 'ev', icon: 'check', text: it.answer ? `You answered ${who}: ${it.answer}` : `You answered ${who}` };
      return { k: 'ev', icon: 'ask', text: `Closed without your answer: ${text}` };
    default: return hasContent && NOTICES[it.subkind] ? { k: 'ev', icon: 're', text: NOTICES[it.subkind] } : null;
  }
}

/** Runs fn one at a time, with a pause between runs. Calls meanwhile share one
 * more run after it, so the last thing that happened is always read. Each
 * promise ends with the run that began after its call. */
export function coalesce(fn, pause = () => {}) {
  let free = Promise.resolve();
  let next = null;
  return function run() {
    next ||= free.then(() => {
      next = null;
      const read = Promise.resolve(fn());
      free = read.catch(() => {}).then(pause);
      return read;
    });
    return next;
  };
}
