// What the /voice app shows, worked out from /api/state, /api/conversation and
// the call. Pure, no DOM, so node --test covers it (model.test.mjs).

const trimmed = (s) => String(s ?? '').trim();
const MIN = 60_000;

export const nameOf = (a) => trimmed(a.spoken) || trimmed(a.alias) || 'An agent';

/** "now", "6 min", "10:02" or "21 Sep": when something happened, in little room. */
export function ago(ts, now = Date.now()) {
  const t = Date.parse(ts);
  if (!(t > 0)) return '';
  if (now - t < MIN) return 'now';
  if (now - t < 60 * MIN) return `${Math.floor((now - t) / MIN)} min`;
  return sameDay(t, now) ? clock(t) : new Date(t).toLocaleDateString([], { day: 'numeric', month: 'short' });
}
const sameDay = (a, b) => new Date(a).toDateString() === new Date(b).toDateString();
export const clock = (t) => new Date(t).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

/** The agents of Now by group, in the daemon's order (attention.Compare). An
 * agent whose question is on a card, or that works for a listed factory
 * project, has no row of its own, unless it needs the user some other way. */
export function nowGroups(app, questions = []) {
  const asked = new Set(questions.map((q) => q.pane_id));
  const projects = new Set((app.factory || []).map((p) => p.id));
  const groups = { needs_you: [], working: [], done: [], not_running: [] };
  for (const a of app.agents || []) {
    const group = groups[a.attention?.group] ? a.attention.group : 'done';
    if (asked.has(a.pane_id)) continue;
    if (group !== 'needs_you' && projects.has(a.labels?.['sheepdog.project'])) continue;
    groups[group].push(a);
  }
  const key = (a) => [a.attention?.pinned ? 0 : 1, a.attention?.group === 'done' && a.attention.unread ? 0 : 1, nameOf(a).toLowerCase()];
  for (const list of Object.values(groups)) {
    list.sort((a, b) => { const [x, y] = [key(a), key(b)]; return x[0] - y[0] || x[1] - y[1] || (x[2] < y[2] ? -1 : x[2] > y[2] ? 1 : 0); });
  }
  return groups;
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
export function callView({ on, open, wasOpen, voice, muted, speaking, thinking, words, paused, elsewhere, client }) {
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
  if (muted) return { s: 'muted', title: 'Muted', cap: 'You are not heard' };
  if (thinking) return { s: 'thinking', title: 'Thinking', cap: 'Asking your agents' };
  return { s: 'listening', title: 'Listening', cap: words || 'Just talk' };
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

const NOTICES = { start: 'Sheepdog restarted', reset: 'New conversation' };

/** The rows of the conversation, oldest first: day, me, dog, card or event.
 * `open` has the ids of the questions still on a card: the log calls one
 * "replaced" when another agent asks, but it can still be answered. */
export function conversationRows(items, lines = [], now = Date.now(), open = []) {
  const joined = joinLive(items, lines);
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
      const name = sameDay(t, now) ? 'Today' : sameDay(t, now - 24 * 60 * MIN) ? 'Yesterday' : new Date(t).toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' });
      rows.push({ k: 'day', text: `${name}, ${clock(t)}` });
      day = t;
    }
    rows.push({ ...row, id: it.id, time: clock(t) });
  }
  for (const l of joined.lines) rows.push({ k: l.dir === 'in' ? 'me' : 'dog', text: trimmed(l.text), live: !l.final, failed: l.failed, line: l.no });
  return rows;
}

function itemRow(it, hasContent) {
  const text = trimmed(it.text);
  const who = trimmed(it.agent) || 'An agent';
  switch (it.kind) {
    case 'shepherd': return { k: 'me', text };
    case 'dog': return { k: 'dog', text };
    case 'push': return { k: 'ev', icon: 'check', text };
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
