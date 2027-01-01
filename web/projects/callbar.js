// A voice call to an agent, seen from the projects page. This page is a document
// of its own: the call, its sound and its microphone stay in the tab of /voice
// that began it. Here stands its row, as on an agent's page, whose buttons press
// the ones over there, and the way back to that tab (voice/calltabs.js).

import { letterOf, newsOf, tapSays } from '../voice/call.js';
import { CALL_TAB, seeCall } from '../voice/calltabs.js';

const $ = (id) => document.getElementById(id);

/** front(): who asks in front here: '' nobody, 'project' a decision, or the pane of
 * an agent. shows(id): a question or decision that stands on this page already.
 * open(id): opens the project it belongs to, if it is one's. */
export function createCallBar({ front, shows, open, toast, tell, changed }) {
  let call = null;
  const asksOther = (c) => Boolean(front()) && front() !== c.pane;
  const tabs = seeCall({ asks: asksOther, paint(now, ended) {
    const was = call;
    call = now;
    if (!now && ended === '') tell('Back to Sheepdog.');
    else if (!now && was && ended) toast(ended);
    if (Boolean(was) !== Boolean(now) || was?.s !== now?.s) changed(); else paint();
  } });
  const news = () => newsOf(call.waits.filter((w) => !shows(w.id)).map((pending) => ({ phase: 'open', pending })));
  const set = (id, text) => { if ($(id).textContent !== text) $(id).textContent = text; };

  function paint() {
    $('vc').hidden = !call;
    if (!call) return;
    const { spoken, program, s, amber } = call, ringing = s === 'ringing', n = news();
    $('vc').dataset.s = s;
    $('vc').dataset.rings = call.rings ? '1' : '';
    $('vc').dataset.ask = amber ? 'row' : '';
    set('vc-letter', letterOf(spoken));
    set('vc-name', spoken);
    set('vc-asks', amber ? 'asks you' : '');
    set('vc-row', ringing ? 'Putting you through' : amber || s === 'recon' ? call.row : `${call.row} · ${call.time}`);
    $('vc-show').setAttribute('aria-label', `On a call with ${spoken}, ${program}. Go to the call`);
    set('vc-back-n', ringing ? 'Cancel' : 'Back');
    $('vc-back').setAttribute('aria-label', ringing ? 'Cancel' : 'Back to Sheepdog');
    $('vc-mute').hidden = ringing || s === 'paused';
    $('vc-paused').hidden = s !== 'paused';
    $('vc-mute').classList.toggle('off', call.muted);
    $('vc-mute').setAttribute('aria-label', call.muted ? 'Unmute' : 'Mute');
    $('vc-news').hidden = !n;
    if (n) { set('vc-news-name', n.name); set('vc-news-rest', n.rest); }
  }

  /** Brings the tab with the call to the front. A browser lets a page do that only
   * with a tab it was opened from; '' as the address loads nothing there. */
  function there() {
    let tab = null;
    if (window.opener) try { tab = window.open('', CALL_TAB); } catch (_) { /* not in this browser */ }
    if (!tab) return false;
    try { if (tab.location.href !== 'about:blank') return true; } catch (_) { return true; }
    tab.close(); // it was no longer there, and an empty one came
    return false;
  }
  function toCall() {
    if (!there()) toast('The call is in another tab of this browser. Open that tab to see it.');
  }

  $('vc').addEventListener('click', (e) => {
    const what = e.target.closest('button[data-vc]')?.dataset.vc;
    if (!what || !call) return;
    if (what === 'news') {
      const n = news();
      if (!n || open(n.id)) return;
      tabs.press('open', n.id);
      toCall();
    } else {
      tabs.press(what);
      if (what === 'show') toCall();
    }
  });
  document.addEventListener('visibilitychange', tabs.look);
  window.addEventListener('pagehide', tabs.bye);
  window.addEventListener('pageshow', tabs.look);

  return {
    paint: () => { tabs.tick(); paint(); },
    tick: tabs.tick,
    live: () => Boolean(call),
    there,
    /** What the card in front says of the microphone, '' when what is said answers it. */
    says: () => (call && call.s !== 'ringing' && asksOther(call) ? tapSays(call.s === 'paused' || call.s === 'recon' ? 'page' : 'list', call.it) : ''),
  };
}
