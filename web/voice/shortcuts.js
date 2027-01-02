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
    canNext = false, // the line that names the next agent is there
    callLarge = false, // a voice call over the whole page
    canMove = '', // what the row with the keyboard can do: 'later' or 'away'
    canUndo = false, // a row was just moved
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
    return callLarge ? { type: 'call-small', preventDefault: true } : canStop ? { type: 'stop' } : null;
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
  if (!inField && canUndo && !event.repeat && !event.altKey && !event.shiftKey && (event.metaKey || event.ctrlKey ? event.key === 'z' : /^u$/i.test(event.key))) return { type: 'move', how: 'undo', preventDefault: true };
  if (inField || modified) return null;
  if (!event.repeat && canMove && canMove === { l: 'later', p: 'away' }[event.key.toLowerCase()]) return { type: 'move', how: canMove, preventDefault: true };
  if (event.key === '/') return { type: 'type', preventDefault: true };
  if (event.key === 't' || event.key === 'T') return canTalk && !event.repeat ? { type: 'talk' } : null;
  if (canStep && !event.shiftKey && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
    if (event.repeat) return { type: 'ignore', preventDefault: true }; // one press, one agent
    return { type: 'step-agent', by: event.key === 'ArrowDown' ? 1 : -1, preventDefault: true };
  }
  if (event.key === 'n' || event.key === 'N') return canNext && !event.repeat ? { type: 'next-question' } : null;
  if (event.key === '?') return { type: 'open-shortcuts' };
  if (event.key === ' ') return { type: canStop ? 'stop' : 'ignore', preventDefault: true };
  if (event.key === 'm' || event.key === 'M') return canMute ? { type: 'toggle-mute' } : null;
  return null;
}

/** Opens the agent after or before the open one in `panes` (stepOrder), and
 * leaves the keyboard on its row, so a screen reader says which it is. */
export function stepAgent(list, panes, by, current, open) {
  if (!panes.length) return;
  const at = panes.indexOf(current);
  const pane = panes[at < 0 ? (by > 0 ? 0 : panes.length - 1) : (at + by + panes.length) % panes.length];
  open(pane);
  // Opening drew the rows anew.
  [...list.querySelectorAll('.q.min[data-pane], .row[data-agent]')].find((r) => (r.dataset.agent || r.dataset.pane) === pane)?.focus();
}
