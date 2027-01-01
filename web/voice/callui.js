// A voice call to an agent on the page: the way in, the sheets, the call as a
// whole screen, as a row or beside the page, and its end, here and in the other
// tabs of this browser (calltabs.js). What may be heard and
// every word is call.js's; the socket, the microphone and the sound are app.js's.

import { esc } from '../static/markdown.js';
import { cardInCall, consentSheet, createCall, endButton, letterOf, newsOf, programOf, refusalSheet, tapSays } from './call.js';
import { CALL_TAB, holdCall } from './calltabs.js';
import { createDecisions } from './decisions.js';
import { nameOf } from './model.js';
import { put } from './screens.js';

const $ = (id) => document.getElementById(id);
const ANSWER_MS = 20_000; // the daemon's own checks take at most 15 s
const CONNECT_MS = 15_000, END_MS = 8000;
const LEARN = 'https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/privacy.md#voice-calls';
const QUIET_LEVEL = 0.02; // below it nobody speaks into the microphone

const PATHS = {
  mic: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5.500 11.500a6.500 6.500 0 0013 0M12 18v3"/>',
  micoff: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5.500 11.500a6.500 6.500 0 0013 0M12 18v3M4 4l16 16"/>',
  bars: '<path d="M4 9v6M9 5v14M14 8v8M19 4v16"/>',
  check: '<path d="M5 12.500l4.500 4.500L19 7.500"/>',
  chat: '<path d="M21 12a8 8 0 01-11.600 7.100L4 20l1-4.600A8 8 0 1121 12z"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  ask: '<circle cx="12" cy="12" r="11" fill="currentColor" stroke="none"/><path class="in" d="M9.200 9.600a2.900 2.900 0 114.200 2.600c-1 .5-1.400 1.100-1.400 1.900M12 17.300v.1"/>',
};
const svg = (name) => `<svg class="i ${name}" viewBox="0 0 24 24" aria-hidden="true">${PATHS[name]}</svg>`;
const STATE_ICON = { listening: 'mic', speaking: 'bars', muted: 'micoff', paused: 'micoff' };

/** deps: what app.js does for the call. audio() is called inside the tap, for
 * the browser lets sound start only there. */
export function createCallUI({ reopen, state, act, authedFetch, connect, elsewhere, audio, sound, flush, mute, toggleMute, hold, tell, showError, note, go, newAgent, refresh, noVoice, repaint }) {
  const call = createCall();
  const wide = window.matchMedia?.('(min-width: 1100px)') || { matches: false }; // the call stands beside the page
  const two = window.matchMedia?.('(min-width: 720px)') || { matches: false };
  let big = false; // the whole screen, where there is no panel
  let opened = ''; // the question of another agent that is opened over the call
  let fromRow = false; // it was opened from the row, and goes back there
  let asks = false, other = false, listed = false; // as ui.js last drew it
  let sheet = null; // what the dialog asks: { act, pane, name }
  let waits = []; // for the state of the call on a new connection
  let calling = 0; // counts calls asked for here: an older one stops
  let busy = false;
  let size0 = '', news0 = new Set(), pending = null; // news not said yet
  let quietSince = 0;
  let deaf = false; // the card in front here pauses the microphone

  const decisions = createDecisions({ act, refresh, changed: () => repaint(), tell });
  // The projects page is a tab of its own: what it shows of the call, and what is pressed there.
  const tabs = holdCall({
    news: () => {
      if (!call.live()) return null;
      const { spoken, pane } = call.call, v = look();
      return { pane, spoken, program: programOf(agent(pane)).name, it: call.it(), s: v.s, row: v.row, rings: Boolean(v.rings), time: v.time || '', amber: Boolean(v.amber), muted: state.muted,
        waits: v.s === 'ringing' ? [] : others().filter((c) => c.phase === 'open').map(({ pending: q }) => ({ id: q.id, agent: q.agent })) };
    },
    press: (what, id) => {
      if (what === 'open') show(id); else if (/^(back|mute|show)$/.test(what)) press(what);
    },
    changed: () => { front(); repaint(); },
  });
  /** What the call shows now. */
  const speaks = () => Boolean(state.playback.speaking && call.on());
  const look = () => call.view({ muted: state.muted, speaking: speaks(), deskSpeaks: state.playback.speaking, asks, other });
  /** Another agent's question is in front, here or in another tab, where you are then. */
  function front() {
    const is = call.live() && (deaf || (tabs.asked() && !(document.visibilityState === 'visible' && document.hasFocus?.())));
    if (call.live() && is !== call.fronted()) { call.front(is); mute(); }
  }

  const agent = (pane) => state.appState?.agents?.find((a) => a.pane_id === pane);
  const named = (pane, spoken) => (agent(pane) ? nameOf(agent(pane)) : spoken || 'the agent');
  const host = () => state.host || 'your computer';
  const size = () => (wide.matches ? 'panel' : big ? 'large' : 'row');

  // ------------------------------------------------------------- the way in

  /** Asks the person: the sheet, and what its button does. */
  function ask(what, s) {
    sheet = { ...what, yes: s.yes?.[0] };
    const d = $('call-sheet');
    $('call-sheet-title').textContent = s.title || s.text;
    $('call-sheet-title').className = s.title ? '' : 'plain';
    $('call-sheet-text').textContent = s.title ? s.text || '' : '';
    $('call-sheet-text').hidden = !s.title || !s.text;
    put($('call-sheet-points'), () => (s.points || []).map(([icon, title, text]) => `<li>${svg(icon)}<div><b>${esc(title)}</b><p>${esc(text)}</p></div></li>`).join(''));
    $('call-sheet-points').hidden = !s.points;
    $('call-sheet-foot').textContent = s.foot || '';
    $('call-sheet-foot').hidden = !s.foot;
    $('call-sheet-yes').textContent = s.yes?.[1] || '';
    $('call-sheet-yes').hidden = !s.yes;
    $('call-sheet-no').textContent = s.no;
    $('call-sheet-no').className = s.yes ? 'plain-button' : 'call-button quiet';
    $('call-sheet-learn').hidden = !s.learn;
    $('call-sheet-learn').href = LEARN;
    d.returnValue = '';
    if (!d.open) d.showModal();
  }
  const refuse = (reason, text, pane, spoken, agreed = false) => (reason === 'agree_first' ? consent(pane, spoken)
    : ask({ pane, name: spoken }, refusalSheet(reason, text, { name: named(pane, spoken), agreed })));
  const consent = (pane, spoken) => ask({ pane, name: spoken }, consentSheet({ name: named(pane, spoken), program: programOf(agent(pane)), host: host() }));

  /** Talk to it: everything that can be known before the microphone is asked for. */
  async function talk(pane) {
    const a = agent(pane);
    if (call.live()) return refuse('in_call', 'You are already on a call.', pane);
    if (a?.call && !a.call.can) return refuse(a.call.reason, a.call.why, pane);
    const why = noVoice();
    if (why) return showError(why);
    if (busy) return;
    busy = true;
    audio();
    try {
      const r = await authedFetch('/api/settings', { cache: 'no-store' }).then((x) => (x.ok ? x.json() : null), () => null);
      if (r && !r.voice_calls?.on) return consent(pane);
      if (await elsewhere()) return refuse('no_voice', '', pane);
    } finally { busy = false; }
    return dial(pane);
  }

  /** The state of the call is known: false after too long. */
  const known = () => call.told || new Promise((resolve) => {
    waits.push(resolve);
    setTimeout(() => resolve(false), CONNECT_MS);
  });
  function settle() {
    if (!call.told) return;
    waits.splice(0).forEach((done) => done(true));
  }

  /** The voice is off: it is connected first, inside "Putting you through". */
  async function dial(pane, spoken, agreed = false) {
    if (call.live()) return;
    const mine = ++calling;
    call.dial(pane, named(pane, spoken));
    big = true;
    opened = '';
    mute();
    repaint();
    $('vc-back').focus({ preventScroll: true });
    if (state.userDisconnected) await connect();
    if (mine !== calling) return;
    const up = !state.userDisconnected && await known();
    if (mine !== calling) return;
    // No microphone says so itself (app.js).
    if (!up) { stopped(); if (!state.userDisconnected) showError('Sheepdog does not answer.'); return; }
    if (call.call?.state !== 'dialing') return; // a call came here meanwhile
    call.request();
    const r = await act('/api/agents/' + encodeURIComponent(pane) + '/call', {}, undefined, 'POST', ANSWER_MS);
    if (!r.error) {
      const { leave } = call.accepted(r);
      if (leave) hangUp(leave);
      mute();
      return repaint();
    }
    call.refused();
    if (mine !== calling) return mute();
    stopped();
    if (r.reason && r.reason !== 'proof_required') refuse(r.reason, r.error, pane, spoken, agreed);
    else showError(r.error);
  }
  /** It did not begin: the page is as before. */
  function stopped() {
    call.refused();
    big = false;
    mute();
    repaint();
  }

  async function agree({ pane, name, done }) {
    busy = true;
    const r = await act('/api/settings', { voice_calls: true }, undefined, 'PUT');
    busy = false;
    if (r.error) return showError(r.error);
    if (done) { refresh(); return done(); }
    await refresh();
    const a = agent(pane);
    if (a?.call && !a.call.can) return refuse(a.call.reason, a.call.why, pane, name, true);
    if (await elsewhere()) return refuse('no_voice', '', pane, name);
    return dial(pane, name, true);
  }

  $('call-sheet').addEventListener('close', () => {
    const was = sheet;
    sheet = null;
    if ($('call-sheet').returnValue !== 'yes' || !was) return;
    audio();
    if (was.yes === 'agree') agree(was);
    else if (was.yes === 'here') dial(was.pane, was.name);
    else if (was.yes === 'new') newAgent(agent(was.pane));
    else if (was.yes === 'question') go('agent/' + encodeURIComponent(was.pane), { focus: true });
  });

  // ------------------------------------------------------------- the call

  /** Ends it at the computer. When that fails the agent may speak on: the state is read
   * again on a new connection, where the call that is still on is ended once more
   * (call.js). When that fails too, the call is shown again, with its button. */
  let failed = 0;
  async function hangUp(id) {
    const r = await act('/api/call/end', { id }, undefined, 'POST', END_MS);
    if (!r.error) { failed = 0; return; }
    showError(r.error);
    if (!call.leaving) return; // the connection said meanwhile that it is over
    if (++failed > 1) { failed = 0; call.notEnded(); }
    mute();
    reopen();
    repaint();
  }

  /** Back to Sheepdog, or Cancel, which stands in the same place. */
  function back() {
    if (!call.live()) return;
    calling++;
    const id = call.leave();
    flush();
    if (id) hangUp(id);
    ended(!id); // with an id it is over when the daemon says so
  }
  function isOver(line) {
    tabs.ended(line);
    sound('back');
    tell(line || 'Back to Sheepdog. Listening.');
  }

  function ended(known = true) {
    big = false;
    opened = '';
    asks = other = deaf = false;
    if (window.name === CALL_TAB) window.name = '';
    hold(false);
    mute();
    const line = call.end?.text;
    if (!two.matches) go('chat');
    repaint();
    if (!document.activeElement || document.activeElement === document.body) (line ? $('vc-end-x') : two.matches ? $('btn-mute') : $('chat-title')).focus({ preventScroll: true });
    if (known) isOver(line); else tabs.tell();
  }

  /** What came of a message, or of the time. */
  function happened(r) {
    if (r.leave) hangUp(r.leave);
    if (r.agree) consent(r.agree.pane, r.agree.spoken);
    if (call.live()) window.name = CALL_TAB;
    if (r.began) { big = true; opened = ''; hold(true); }
    if (r.through) { hold(true); sound('on'); }
    if (r.ended) return ended();
    if (r.back) isOver();
    mute();
    settle();
    if (r.through || r.began) {
      const { spoken, state: s, pane } = call.call;
      if (s === 'on') tell(`On a call with ${spoken}, ${programOf(agent(pane)).name}.`);
    }
    repaint();
  }

  function press(what) {
    switch (what) {
      case 'back': return back();
      case 'mute': return toggleMute();
      case 'small': return shrink();
      case 'show': big = true; opened = ''; break;
      case 'chat': {
        const to = 'agent/' + encodeURIComponent(call.call.pane);
        shrink();
        return go(to, { focus: true });
      }
      case 'news': {
        const n = newsOf(others().filter(said));
        if (!n) return;
        if (wide.matches) return projectTab(n.id); // there only a project has the line
        fromRow = !big;
        big = true;
        opened = n.id;
        break;
      }
      case 'next': {
        const open = others().filter((c) => c.phase === 'open'), at = open.findIndex((c) => c.pending.id === opened);
        opened = open[(at + 1) % open.length]?.pending.id || '';
        break;
      }
      case 'close': close(); break;
      case 'read': call.read(); break;
      case 'again': {
        const { reason, pane } = call.end;
        if (reason === 'replaced') { call.read(); connect(); } else talk(pane);
        break;
      }
      default: return;
    }
    repaint();
    if (what === 'show') $('vc-back').focus({ preventScroll: true });
    if (what === 'close') $(big ? 'vc-back' : 'vc-show').focus({ preventScroll: true });
  }
  /** The large call becomes the row. It goes on. */
  function shrink() {
    if (size() !== 'large' || call.call?.state !== 'on') return;
    big = false;
    opened = '';
    ghost();
    repaint();
    $('vc-show').focus({ preventScroll: true });
  }
  /** The card of another agent closes; the call is again as it was before. */
  function close() {
    opened = '';
    if (fromRow) { big = false; ghost(); }
    fromRow = false;
  }
  /** The brown ground leaves while the page below is there already. */
  function ghost() {
    const calm = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    $('vc-ghost').animate?.([{ opacity: 1, transform: 'none' }, { opacity: 0, transform: calm ? 'none' : 'translateY(32px)' }], { duration: 200, easing: 'cubic-bezier(.2,.8,.2,1)' });
  }

  /** A question that was tapped in another tab: over the call, or on its agent's page beside it. */
  function show(id) {
    const q = others().find((c) => c.pending.id === id)?.pending;
    if (!q) return;
    if (wide.matches) return go(q.factory ? 'factory/' + encodeURIComponent(q.factory.project) : 'agent/' + encodeURIComponent(q.pane_id), { focus: true });
    [opened, fromRow, big] = [id, !big, true];
    repaint();
  }

  /** Whether the line about the others says it. The list beside the call, or in front, has the
   * agents' questions as cards; a project's decision is only a word there. */
  const said = (c) => Boolean(c.pending.project) || !(size() === 'panel' || (listed && size() === 'row'));
  /** The page of a project, in the tab that the links to it use. */
  function projectTab(id) {
    const q = others().find((c) => c.pending.id === id)?.pending;
    if (q) window.open('/projects#' + encodeURIComponent(q.project), 'projects');
  }

  let all = [];
  const others = () => cardInCall({ cards: [...all, ...decisions.cards(state.appState)], pane: call.call.pane, size: 'row' }).others;

  /** Which card shows while a call is on, and where; null without one. */
  function card(cards, { page, picked, list }) {
    all = cards;
    if (!call.live()) return null;
    cards = [...cards, ...decisions.cards(state.appState)];
    const it = call.it();
    let r = cardInCall({ cards, pane: call.call.pane, size: size(), opened, picked, page, list });
    if (opened && r.place !== 'over') { // answered, or gone
      close();
      r = cardInCall({ cards, pane: call.call.pane, size: size(), picked, page, list });
    }
    asks = r.own?.phase === 'open' || r.own?.phase === 'sending';
    other = r.place === 'over' || r.place === 'page';
    listed = r.place === 'list'; // it stands there: no line about it
    deaf = r.deaf;
    front();
    const waiting = r.others.filter((c) => c.phase === 'open');
    const fresh = waiting.filter((c) => !news0.has(c.pending.id));
    if (fresh.length) pending = newsOf(fresh);
    news0 = new Set(waiting.map((c) => c.pending.id));
    const calls = r.card?.pending && r.card.pending.pane_id !== call.call.pane;
    return { ...r, others: r.others.filter((c) => !c.pending.project), say: calls && (r.card.phase === 'open' || r.card.phase === 'sending') ? tapSays(r.place, it) : '',
      over: r.place === 'over' ? { at: Math.max(0, waiting.indexOf(r.card)), of: waiting.length } : null };
  }

  const set = (id, text) => { if ($(id).textContent !== text) $(id).textContent = text; };

  /** Ten times a second. The elements stay the same ones, so that a tap never
   * lands on one that was just replaced. */
  function paint() {
    const late = call.tick();
    if (late.ended) ended();
    front();
    tabs.tell();
    const live = call.live(), { end } = call;
    const screen = [$('agent-live'), $('agent-term')].find((el) => el.offsetHeight);
    $('app-main').classList.toggle('short-page', live && size() === 'panel' && Boolean(screen) && screen.offsetHeight < 120);
    for (const el of [$('vc-ask'), $('ask-chat')]) {
      const no = live && el.querySelector('.o.no'); // while it is held at the lower edge, that edge is clean
      const held = no && el.getBoundingClientRect().bottom - no.getBoundingClientRect().bottom < 10;
      el.classList.toggle('goes-on', live && !held && el.scrollHeight - el.scrollTop - el.clientHeight > 4);
    }
    $('vc').hidden = !live;
    $('vc-end').hidden = live || !end;
    if (end && !live) {
      set('vc-end-letter', letterOf(end.spoken));
      set('vc-end-text', end.text);
      const act = endButton(end.reason);
      set('vc-end-act', act);
      $('vc-end-act').hidden = !act;
    }
    const at = live ? size() : '';
    if (at !== size0) {
      size0 = at;
      $('vc').dataset.l = at;
      $('vc').classList.toggle('on-call', at === 'large');
      $('vc-box').classList.toggle('on-call', at === 'row' || at === 'panel');
      cover(at === 'large');
    }
    if (!live) return;
    const talks = state.level.rms > QUIET_LEVEL && !state.level.gated;
    const speaking = speaks();
    if (speaking || (talks && !state.muted && call.hears())) call.spoke();
    const v = look();
    const { spoken, state: s, pane } = call.call, ringing = v.s === 'ringing', program = programOf(agent(pane)).name;
    const box = $('vc');
    box.dataset.s = v.s;
    box.dataset.rings = v.rings ? '1' : '';
    box.dataset.ask = at === 'row' ? (v.amber ? 'row' : '') : other && at === 'large' ? 'over' : asks && !other ? 'own' : v.amber ? 'too' : '';
    set('vc-letter', letterOf(spoken));
    set('vc-top', ringing ? 'Putting you through to' : 'You are talking to');
    set('vc-name', spoken);
    $('vc-name').classList.toggle('long', [...spoken].length > 18);
    set('vc-asks', at === 'row' && v.amber ? 'asks you' : '');
    set('vc-sub', ringing ? program : `${program} · ${v.time || ''}`);
    put($('vc-state-icon'), () => (asks && other ? svg('ask') : STATE_ICON[v.s] ? svg(STATE_ICON[v.s]) : ''));
    set('vc-state', ringing ? '' : v.word);
    set('vc-row', ringing ? 'Putting you through' : v.amber || v.s === 'recon' ? v.row : `${v.row} · ${v.time}`);
    const foot = ringing ? 'You will hear a short sound when it is on.' : 'Sheepdog is on hold and hears nothing.';
    set('vc-hint', v.hint || (at === 'panel' ? foot : '')); // there one line has both, so nothing moves
    set('vc-say', asks && !other ? v.say : '');
    set('vc-said', ringing ? `Putting you through to ${spoken}, ${program}.` : `You are talking to ${spoken}, ${program}. ${v.word}`);
    $('vc-show').hidden = at !== 'row';
    $('vc-show').setAttribute('aria-label', `On a call with ${spoken}, ${program}. Show the call`);
    set('vc-back-n', ringing ? 'Cancel' : at === 'row' ? 'Back' : 'Back to Sheepdog');
    $('vc-back').setAttribute('aria-label', ringing ? 'Cancel' : 'Back to Sheepdog');
    set('vc-foot', foot);
    const paused = v.s === 'paused';
    $('vc-mute').hidden = ringing || paused;
    $('vc-paused').hidden = !paused || at !== 'row';
    $('vc-mute').classList.toggle('off', state.muted);
    $('vc-mute').setAttribute('aria-label', state.muted ? 'Unmute' : 'Mute');
    put($('vc-mute-icon'), () => svg(state.muted ? 'micoff' : 'mic'));
    set('vc-mute-n', state.muted ? 'Unmute' : 'Mute');
    $('vc-chat').hidden = ringing || at !== 'large' || other;
    $('vc-small').hidden = s !== 'on' || at !== 'large' || other;
    const news = ringing || other ? null : newsOf(others().filter(said));
    $('vc-news').hidden = !news;
    if (news) { set('vc-news-name', news.name); set('vc-news-rest', news.rest); }
    box.style.setProperty?.('--loud', speaking ? Math.min(1, (state.loud || 0) * 5).toFixed(2) : v.s === 'listening' ? Math.min(1, state.level.rms * 8).toFixed(2) : 0);
    // Said once, when nobody speaks.
    quietSince = speaking || talks ? 0 : quietSince || performance.now();
    if (pending && quietSince && performance.now() - quietSince > 700) {
      if (!other) tell(`${pending.name} ${pending.rest}.`);
      pending = null;
    }
  }

  /** Nothing under the large call can be reached, by the keyboard or a screen reader. */
  function cover(on) {
    for (const el of document.querySelectorAll?.('#app-main > .pane, .dock > :not(#vc, #error)') || []) el.inert = on;
  }

  for (const id of ['vc', 'vc-end']) $(id).addEventListener('click', (e) => {
    const b = e.target.closest('button[data-vc]');
    if (b) press(b.dataset.vc);
  });
  // A swipe down makes the large call small, as the arrow does.
  let from = null;
  $('vc').addEventListener('pointerdown', (e) => { from = e.pointerType === 'touch' && size() === 'large' && !e.target.closest?.('#vc-ask') ? [e.clientX, e.clientY] : null; });
  $('vc').addEventListener('pointerup', (e) => {
    if (from && call.on() && e.clientY - from[1] > 80 && Math.abs(e.clientX - from[0]) < 60) shrink();
    from = null;
  });
  $('vc').addEventListener('pointercancel', () => { from = null; });
  wide.addEventListener?.('change', () => repaint());

  return {
    call, paint, card, talk, press, happened, back, shrink, decisions,
    /** The switch in Settings, with no agent in mind. done: the person agreed. */
    askAgreement: (done) => ask({ done }, { ...consentSheet({ name: 'your agent', host: host() }), foot: '' }),
    live: () => call.live(), leaving: () => call.leaving, pane: () => call.call?.pane || '', size: () => (call.live() ? size() : ''),
    /** The line of an end that says who has the voice now: the strip need not. */
    tellsEnd: () => call.end?.reason === 'replaced',
  };
}
