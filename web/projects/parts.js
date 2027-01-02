// The signs, and the addresses a project's page leads to.

import { esc } from '../static/markdown.js';
import { clock } from '../voice/model.js';

const PATHS = {
  plus: 'M12 5v14M5 12h14', send: 'M12 19V5M6 11l6-6 6 6', right: 'M9 6l6 6-6 6', down: 'M6 9l6 6 6-6', back: 'M15 5l-7 7 7 7', x: 'M7 7l10 10M17 7L7 17',
  folder: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
  doc: 'M6 3h8l4 4v14H6zM14 3v4h4', term: 'M4 5h16v14H4zM8 10l2.5 2L8 14M13 14h3', speech: 'M4 5h16v11H10l-5 4v-4H4z', stop: 'M7 7h10v10H7z',
  pin: 'M9 3h6l-1 6 3 3v2H7v-2l3-3zM12 14v6', box: 'M3 5h18v4H3zM5 9v10h14V9M10 13h4', restart: 'M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5',
  sliders: 'M4 7h9M17 7h3M13 7a2 2 0 1 0 4 0a2 2 0 1 0-4 0M4 17h3M11 17h9M7 17a2 2 0 1 0 4 0a2 2 0 1 0-4 0', branch: 'M7 4v16M7 9c0 4 10 2 10 7v4',
  threads: 'M9.5 5a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M3.5 18a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M15.5 18a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M12 7.5v4l-4.4 4.6M12 11.5l4.4 4.6', tick: 'M5 12.5l4.5 4.5L19 7.5',
  pull: 'M4.5 6a2 2 0 1 0 4 0a2 2 0 1 0-4 0M4.5 18a2 2 0 1 0 4 0a2 2 0 1 0-4 0M15.5 18a2 2 0 1 0 4 0a2 2 0 1 0-4 0M6.5 8v8M17.5 16v-6a4 4 0 0 0-4-4H11.5M14 3.5L11.5 6L14 8.5',
  out: 'M11 5H6a1 1 0 0 0-1 1v12a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-5M14.5 5H19v4.5M19 5l-7.5 7.5',
  clock: 'M4 12a8 8 0 1 0 2.3-5.7M4 4v5h5M12 8v4l3 2', list: 'M4 7l1.5 1.5L8 5.5M4 16l1.5 1.5L8 14.5M12 7h8M12 16h8',
};
export const glyph = (name) => `<svg class="g g-${name}" viewBox="0 0 24 24" aria-hidden="true"><path d="${PATHS[name]}"/></svg>`;

const ROUND = 47.1; // the ring's length
/** One sign for each state: its shape says it, its colour only underlines it. */
export function sign(kind, { done = 0, of = 0 } = {}) {
  const ring = '<circle class="o" cx="10" cy="10" r="8"/>';
  const drawn = {
    working: `<circle class="track" cx="10" cy="10" r="7.5"/><circle class="arc" cx="10" cy="10" r="7.5" stroke-dasharray="${(ROUND * Math.max(of ? done / of : 0.25, 0.06)).toFixed(1)} 60" transform="rotate(-90 10 10)"/>`,
    needs_you: '<circle class="f" cx="10" cy="10" r="9"/><path class="in" d="M7.6 7.8a2.4 2.4 0 1 1 3.5 2.2c-.8.4-1.1.9-1.1 1.6M10 14.4v.1"/>',
    returned: ring + '<path class="o" d="M6.7 10.3l2.3 2.3 4.3-4.8"/>',
    checked: '<circle class="f" cx="10" cy="10" r="9"/><path class="in" d="M6.5 10.3l2.4 2.4 4.6-5"/>',
    failed: ring + '<path class="o" d="M7.3 7.3l5.4 5.4M12.7 7.3l-5.4 5.4"/>',
    stopped: ring + '<path class="f" d="M7.6 7.6h4.8v4.8H7.6z"/>',
    quiet: '<circle class="o" cx="10" cy="10" r="8" stroke-dasharray="2.5 3.2"/>',
    idle: ring,
    pause: ring + '<path class="o" d="M8 7.3v5.4M12 7.3v5.4"/>',
    lead: '<path class="o" d="M3.5 4.5h13v9H9l-3.5 3v-3h-2z"/>',
    starting: '<circle class="track" cx="10" cy="10" r="7.5"/>',
  };
  drawn.gone = drawn.failed;
  drawn.still = drawn.working;
  return `<svg class="sign s-${drawn[kind] ? kind : 'working'}${kind === 'working' && !of ? ' turns' : ''}" viewBox="0 0 20 20" aria-hidden="true">${drawn[kind] || drawn.working}</svg>`;
}

/** The sign of a project's line (internal/projects/testdata/states.json), by its
 * look here. opened: you have seen that it is ready. */
export function headSign(head, opened = false) {
  if (head.not_started) return 'quiet'; // no agent yet
  switch (head.line_kind) {
    case 'ready': return opened ? 'idle' : 'checked';
    case 'held': return head.group === 'you' ? 'pause' : 'quiet';
    case 'needs_you': case 'stopped': case 'gone': case 'failed': return head.line_kind;
  }
  const { working = 0, waiting = 0 } = head.threads || {};
  return waiting && !working && !/^(working|starting)$/.test(head.lead?.state) ? 'still' : 'working'; // what waits for the lead does not turn
}
export const lineSign = (head, { opened = false } = {}) => sign(headSign(head, opened), head.steps);

const place = (h) => (h.line_kind === 'needs_you' ? 0 : { you: 1, working: 2 }[h.group] ?? 3);
/** What waits for you, a question first, then what works, then the rest. What works
 * keeps its place: its last event is always a moment ago. */
export const sorted = (heads) => [...heads].sort((a, b) => place(a) - place(b) || (place(a) === 2 ? 0 : Date.parse(b.last_at) - Date.parse(a.last_at)));

const enc = encodeURIComponent;
export const projectHref = (id) => '#' + esc(enc(id));
export const threadHref = (id, run) => projectHref(id) + '/' + esc(enc(run));
/** An agent's page on /voice; part 'term' is its terminal. */
export const voiceHref = (pane, part = '') => '/voice#agent/' + esc(enc(pane)) + (part && '/' + part);

// ---------------------------------------------------------------- a thread in a few words

const upper = (s) => String(s).replace(/^\p{Ll}/u, (c) => c.toUpperCase());
/** Words of the computer or an agent as a sentence. */
export const sentence = (s) => { const t = upper(String(s || '').trim()); return t && (/[.!?。！？…]$/.test(t) ? t : t + '.'); };
/** A folder as a person writes it. */
export const short = (path) => String(path || '').replace(/^\/(Users|home)\/[^/]+(?=\/|$)/, '~');

const DONE = ['returned', 'silent', 'stopped', 'failed', 'closed'];
export const AGENT = { claude: 'Claude Code', codex: 'Codex' };
export const isOpen = (run) => !DONE.includes(run.status);

/** Its result is from after your last words to it. An earlier one is not what it is at. */
export const isNew = (run) => Boolean(run.result) && !run.earlier;

export function runSign(run) {
  const look = { working: 'working', starting: 'starting', waiting: 'needs_you', asked: 'lead', blocked: 'lead', silent: 'quiet', returned: 'returned', failed: 'failed', stopped: 'stopped', closed: 'stopped' }[run.status];
  const over = !run.earlier && /^(returned|closed)$/.test(run.status);
  return sign(over && run.checked ? 'checked' : over && run.result ? 'returned' : look || 'working', run);
}

/** Who ended it, as far as Sheepdog knows. */
const ender = (run) => ({ owner: ' by you', lead: ' by the lead' }[run.ended_by] || '');
/** Where a thread is, in a few words. */
export function runSays(run) {
  switch (run.status) {
    case 'starting': return 'Starting';
    case 'working': return run.of ? `${run.done} of ${run.of}${run.now ? ' · ' + run.now : ''}` : 'Working';
    case 'waiting': return 'Needs you';
    case 'asked': case 'blocked': return 'Waits for the lead';
    case 'silent': return 'Quiet, no result';
    case 'failed': return 'Stopped with an error';
    case 'stopped': return 'Stopped' + ender(run);
    case 'returned': case 'closed':
      if (run.checked && !run.earlier) return 'Done';
      return isNew(run) ? 'Returned ' + clock(Date.parse(run.result.at)) : 'Closed' + ender(run);
    default: return run.status;
  }
}

// ---------------------------------------------------------------- pull requests

const HOSTS = ['github.com', 'gitlab.com'];
const NAME = /^[\w.-]+$/;
/** The pull request an address leads to, or null (internal/projects/testdata/links.json).
 * An agent wrote it, so it is parsed, and a host nobody expects is said. */
export function pullOf(link) {
  let u;
  try { u = new URL(link); } catch (_) { return null; }
  if (u.protocol !== 'https:' || u.username || u.password) return null;
  const path = u.pathname.slice(1).split('/'), at = path.findIndex((p, i) => i > 1 && (p === 'pull' || p === 'merge_requests') && /^\d+$/.test(path[i + 1] || ''));
  if (at < 0) return null;
  const git = path[at] === 'pull', repo = path.slice(0, !git && path[at - 1] === '-' ? at - 1 : at);
  if (repo.length < 2 || (git && repo.length > 2) || !repo.every((p) => NAME.test(p))) return null;
  const number = path[at + 1], words = `PR #${number}` + (HOSTS.includes(u.host) ? '' : ` · ${u.host}`);
  return { number, repo: repo.join('/'), host: u.host, words, address: link };
}
/** The links of a result: its pull requests, each once, and what is none. */
export function pullsOf(links) {
  const pulls = new Map(), rest = [];
  for (const link of links) {
    const pull = pullOf(link), key = pull && [pull.host, pull.repo, pull.number].join(' ');
    if (!pull) rest.push(link); else if (!pulls.has(key)) pulls.set(key, pull);
  }
  return { pulls: [...pulls.values()], rest };
}
