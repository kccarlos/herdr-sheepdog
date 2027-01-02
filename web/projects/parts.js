// The signs, and the addresses a project's page leads to.

import { esc } from '../static/markdown.js';

const PATHS = {
  plus: 'M12 5v14M5 12h14', send: 'M12 19V5M6 11l6-6 6 6', right: 'M9 6l6 6-6 6', down: 'M6 9l6 6 6-6', back: 'M15 5l-7 7 7 7', x: 'M7 7l10 10M17 7L7 17',
  folder: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
  doc: 'M6 3h8l4 4v14H6zM14 3v4h4', term: 'M4 5h16v14H4zM8 10l2.5 2L8 14M13 14h3', speech: 'M4 5h16v11H10l-5 4v-4H4z', stop: 'M7 7h10v10H7z',
  pin: 'M9 3h6l-1 6 3 3v2H7v-2l3-3zM12 14v6', box: 'M3 5h18v4H3zM5 9v10h14V9M10 13h4', restart: 'M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5',
  sliders: 'M4 7h9M17 7h3M13 7a2 2 0 1 0 4 0a2 2 0 1 0-4 0M4 17h3M11 17h9M7 17a2 2 0 1 0 4 0a2 2 0 1 0-4 0', branch: 'M7 4v16M7 9c0 4 10 2 10 7v4',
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
  };
  drawn.gone = drawn.failed;
  return `<svg class="sign s-${drawn[kind] ? kind : 'working'}" viewBox="0 0 20 20" aria-hidden="true">${drawn[kind] || drawn.working}</svg>`;
}

/** The sign beside the line of a project. opened: you have seen that it is ready. */
export function lineSign(head, { opened = false, runs = [] } = {}) {
  if (head.not_started) return sign('quiet'); // no agent yet
  switch (head.line_kind) {
    case 'ready': return sign(opened ? 'idle' : 'checked');
    case 'held': return sign(head.hold === 'quota' ? 'quiet' : 'stopped');
    case 'failed': return sign(head.unreadable || !(runs.find((r) => r.id === head.line_run)?.status === 'silent' || / went quiet( ·|$)/.test(head.line)) ? 'failed' : 'quiet');
    case 'needs_you': case 'stopped': case 'gone': return sign(head.line_kind);
    default: return sign('working', head.steps);
  }
}

const enc = encodeURIComponent;
export const projectHref = (id) => '#' + esc(enc(id));
export const threadHref = (id, run) => projectHref(id) + '/' + esc(enc(run));
/** An agent's page on /voice; part 'term' is its terminal. */
export const voiceHref = (pane, part = '') => '/voice#agent/' + esc(enc(pane)) + (part && '/' + part);
