// Notifications of this browser, while the page is open. The daemon decides
// what is worth one, as for the phone: each is a push.notice event.

import { isMobile } from './aec.js';
import { openQuestions } from './approvals.js';
import { isAppleMobile } from './pairing.js';

const KEY = 'sheepdog.notify';
const FACTORY = 'factory:'; // a project's questions have this in place of an agent's pane

/** The page a notification opens. */
export function targetOf({ pane_id: pane = '', payload: n }) {
  if (n.kind === 'device_paired') return 'settings'; // it says where devices are removed
  if (pane.startsWith(FACTORY)) return 'factory/' + encodeURIComponent(pane.slice(FACTORY.length));
  return pane ? 'agent/' + encodeURIComponent(pane) : 'now';
}

export function createNotify({ state, refresh, go }) {
  const shown = new Map(); // by question
  let want = false, asking = false, unanswered = false;
  try { want = localStorage.getItem(KEY) === '1'; } catch (_) { /* no storage: for this visit only */ }
  const mobile = isMobile(navigator.userAgent, navigator.maxTouchPoints || 0);

  const can = () => window.isSecureContext && 'Notification' in window;
  const on = () => can() && want && Notification.permission === 'granted';
  const looking = () => !document.hidden && document.hasFocus();

  /** What Settings says, and what its button does: 'on', 'off' or nothing. */
  function view() {
    if (mobile) return { text: 'Not on a phone or tablet: its browser stops this page when you leave it.' + (isAppleMobile(navigator.userAgent, navigator.maxTouchPoints) ? ' The Sheepdog app can notify you.' : '') };
    if (!window.isSecureContext) return { text: 'Browsers allow them only at an https address, or on the computer itself.' };
    if (!can()) return { text: 'This browser has none.' };
    if (asking) return { text: 'The browser asks you now, beside the address. Press Allow.' };
    if (Notification.permission === 'denied') return { text: 'The browser blocks them. Allow notifications for this page under the icon beside the address, then come back here.' };
    if (on()) return { text: 'On, when something needs you and you look elsewhere. Keep this page open; a background tab is enough.', act: 'off' };
    return { text: unanswered ? 'Still off: the browser got no answer. Press the button again.' : 'Know when an agent needs you while you look elsewhere. This page must stay open; a background tab is enough.', act: 'on' };
  }

  async function turn(to) {
    want = to;
    try { localStorage.setItem(KEY, to ? '1' : ''); } catch (_) { /* as above */ }
    if (!to || Notification.permission !== 'default') return;
    asking = true;
    unanswered = await Notification.requestPermission().catch(() => 'default') === 'default';
    asking = false;
  }

  const open = (id) => openQuestions(state.appState).some((q) => q.id === id);

  /** An event of the daemon. The state is read first: after a sleep a notice comes
   * late, and its question may be answered. What was answered elsewhere goes away. */
  async function hear(event) {
    const n = event.payload, news = event.type === 'push.notice' && on();
    if (!news && !(shown.size && event.type.startsWith('pending.'))) return;
    await refresh();
    if (!state.offline) for (const [id, note] of shown) if (!open(id)) { note.close(); shown.delete(id); }
    if (!news || looking() || (n.pending_id && !state.offline && !open(n.pending_id))) return;
    const note = new Notification(n.title, { body: n.text, tag: n.id, icon: '/static/apple-touch-icon.png' }); // the tag: two tabs show it once
    note.onclick = () => { window.focus(); note.close(); go(targetOf(event), { focus: true }); };
    if (n.pending_id) shown.set(n.pending_id, note);
  }

  return { view, turn, hear };
}
