// Pure keyboard shortcut mapping for /voice. Tested under node via
// shortcuts.test.mjs; imported by app.js.

import { approvalDigitOption } from './approvals.js';

export function voiceKeyAction(
  event,
  {
    inField = false,
    cardOpen = false,
    shortcutsOpen = false,
    authOpen = false,
    canStop = false,
    canMute = false,
    canTalk = false,
    canStep = false,
    cards = [],
  } = {},
) {
  const modified = Boolean(event.metaKey || event.ctrlKey || event.altKey);
  if (authOpen || cardOpen || event.isComposing) return null;
  if (shortcutsOpen) {
    if (!modified && (event.key === '?' || event.key === 'Escape')) return { type: 'close-shortcuts' };
    return null;
  }
  if (event.key === 'Escape') {
    return canStop ? { type: 'stop' } : null;
  }
  const pick = !event.repeat && approvalDigitOption(cards, event.key, {
    inField,
    metaKey: Boolean(event.metaKey),
    ctrlKey: Boolean(event.ctrlKey),
    altKey: Boolean(event.altKey),
    dialogOpen: false,
  });
  if (pick) {
    return { type: 'answer-approval', question: pick.question, option: pick.option, preventDefault: true };
  }
  if (inField || modified) return null;
  if (event.key === '/') return { type: 'type', preventDefault: true };
  if (event.key === 't' || event.key === 'T') return canTalk && !event.repeat ? { type: 'talk' } : null;
  if (canStep && !event.shiftKey && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
    if (event.repeat) return { type: 'ignore', preventDefault: true }; // one press, one agent
    return { type: 'step-agent', by: event.key === 'ArrowDown' ? 1 : -1, preventDefault: true };
  }
  if (event.key === '?') return { type: 'open-shortcuts' };
  if (event.key === ' ') return { type: canStop ? 'stop' : 'ignore', preventDefault: true };
  if (event.key === 'm' || event.key === 'M') return canMute ? { type: 'toggle-mute' } : null;
  return null;
}

/** Opens the agent below or above the open one, in the order of the list, an
 * agent that asks included, and leaves the keyboard on its row, so a screen
 * reader says which it is. */
export function stepAgent(list, by, current, open) {
  const rows = () => [...list.querySelectorAll('.q.min[data-pane], .row[data-agent]')];
  const paneOf = (r) => r.dataset.agent || r.dataset.pane;
  const panes = [...new Set(rows().map(paneOf))];
  if (!panes.length) return;
  const at = panes.indexOf(current);
  const pane = panes[at < 0 ? (by > 0 ? 0 : panes.length - 1) : (at + by + panes.length) % panes.length];
  open(pane);
  rows().find((r) => paneOf(r) === pane)?.focus(); // opening drew them anew
}
