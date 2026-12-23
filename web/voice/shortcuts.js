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
    return { type: 'step-agent', by: event.key === 'ArrowDown' ? 1 : -1, preventDefault: true };
  }
  if (event.key === '?') return { type: 'open-shortcuts' };
  if (event.key === ' ') return { type: canStop ? 'stop' : 'ignore', preventDefault: true };
  if (event.key === 'm' || event.key === 'M') return canMute ? { type: 'toggle-mute' } : null;
  return null;
}

/** Opens the agent below or above the open one, as a click on its row does, and
 * leaves the keyboard on that row, so a screen reader says which it is. */
export function stepAgent(list, by) {
  const rows = () => [...list.querySelectorAll('.row[data-agent]')];
  const all = rows();
  if (!all.length) return;
  const at = all.findIndex((r) => r.getAttribute('aria-current'));
  const next = all[at < 0 ? (by > 0 ? 0 : all.length - 1) : (at + by + all.length) % all.length];
  const pane = next.dataset.agent;
  next.click();
  rows().find((r) => r.dataset.agent === pane)?.focus(); // the click drew them anew
}
