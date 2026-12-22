// The /voice app: which screen shows, and what is on it. It reads the page's
// state and draws; the call, the sign-in and the answers stay in app.js, so
// the test page (?dev=1) uses the same ones.

import { openQuestions } from './approvals.js';
import { callView, clock, conversationRows, nextSteps } from './model.js';
import { conversationList, nowList, otherQuestions, put, questionCard } from './screens.js';

const $ = (id) => document.getElementById(id);
const REDRAW_TICKS = 300; // of 100 ms: "6 min" becomes "7 min"

export function createUI({ state, approvals, openCard, say, loadOlder }) {
  const wide = window.matchMedia?.('(min-width: 720px)') || { matches: false };
  const born = new WeakMap(); // a live line → the newest item when it began
  let picked = '';
  let ticks = 0;
  let atEnd = true; // the conversation shows its end, and stays there
  let view = 'now';

  function go(to, { focus = false } = {}) {
    if (view !== to) {
      if (to === 'now' && history.state?.in) history.back();
      else history[to === 'now' ? 'replaceState' : 'pushState']({ in: to !== 'now' }, '', location.pathname + location.search + (to === 'now' ? '' : '#' + to));
    }
    show(to);
    if (focus) $(to + '-title').focus();
  }
  function show(to = location.hash === '#chat' ? 'chat' : 'now') {
    view = to;
    atEnd = true;
    $('app-main').dataset.v = to;
    paint();
  }

  /** The questions, and which of them is on the screen. */
  function questions() {
    const all = approvals.cards(state.appState);
    const busy = all.findIndex((c) => c.phase !== 'open');
    return { all, at: busy >= 0 ? busy : Math.max(all.findIndex((c) => c.pending.id === picked), 0) };
  }

  /** The question cards, the one on screen first: number keys answer it. */
  function cards() {
    const { all, at } = questions();
    return [...all.slice(at), ...all.slice(0, at)];
  }

  function step(by) {
    const { all, at } = questions();
    picked = all[(at + by + all.length) % all.length]?.pending.id || '';
    paint();
  }

  function heard() {
    const newest = state.items.at(-1)?.id || 0;
    return state.transcript.filter((l) => !l.card).map((l) => {
      if (!born.has(l)) born.set(l, newest);
      return { ...l, after: born.get(l) };
    });
  }
  const rows = () => conversationRows(state.items, heard(), Date.now(), (state.appState?.questions || []).map((q) => q.id), state.activity);

  /** Older rows come in above: what is being read stays where it is. */
  async function earlier(button) {
    button.disabled = true;
    const c = $('chat');
    const below = () => c.scrollHeight - c.scrollTop;
    await loadOlder(() => {
      const was = below();
      atEnd = false;
      paint();
      c.scrollTop += below() - was;
    });
    button.disabled = false;
  }

  function toEnd() {
    if (atEnd) $('chat').scrollTop = $('chat').scrollHeight;
  }

  const speaking = () => state.playback.speaking;
  const waiting = () => state.asking > 0 || state.thinking;

  /** Draws every screen that changed. */
  function paint() {
    paintCall();
    const app = state.appState;
    const chat = wide.matches || view === 'chat';
    const list = cards();
    const { all, at } = questions();
    const place = $(chat ? 'ask-chat' : 'ask-now');
    if ($('approvals').parentElement !== place) place.prepend?.($('approvals'));
    put($('approvals'), () => {
      if (!list.length || (state.offline && !chat)) return '';
      const n = openQuestions(app).length;
      const head = !chat && n ? `<h2 class="you">${n > 1 ? `${n} questions` : '1 question'} for you</h2>` : '';
      const pager = chat ? { at, of: all.length } : {};
      return head + questionCard(list[0], { busy: approvals.busy(), ...pager }) + (chat ? '' : otherQuestions(list.slice(1)));
    });
    let shown = [];
    put($('msgs'), () => conversationList(shown = rows(), { thinking: waiting() && !speaking(), older: Boolean(state.older), steps: state.offline ? [] : nextSteps(state.items, heard(), state.activity) }));
    toEnd();
    put($('rest'), () => {
      shown = shown.length ? shown : rows();
      return state.offline && !app ? '' : nowList({ app, asked: all.map((c) => c.pending), last: shown.filter((r) => r.k !== 'day').at(-1), others: wide.matches ? otherQuestions(list.filter((c) => c.phase === 'open')) : '' });
    });
    paintLink();
  }

  function paintLink() {
    const host = state.host || 'your computer';
    const cls = state.offline ? 'off' : state.appState ? '' : 'wait';
    $('link').className = 'live ' + cls;
    $('link').textContent = state.offline ? 'No answer' : state.appState ? host : 'Connecting to ' + host;
    $('offline').hidden = !state.offline;
    $('offline-title').textContent = host + ' does not answer';
    $('offline-seen').textContent = state.seenAt ? `What you saw at ${clock(state.seenAt)}:` : '';
    $('rest').classList.toggle('stale', state.offline);
    const n = openQuestions(state.appState).length;
    $('back-n').textContent = n || '';
    $('back').setAttribute('aria-label', n ? `Back, ${n === 1 ? '1 question waits' : n + ' questions wait'}` : 'Back');
    const typed = $('text-input').value.trim() !== '';
    $('text-input').placeholder = state.offline ? 'Waiting for ' + host : 'Ask Sheepdog';
    $('btn-connect').hidden = !state.userDisconnected || typed || strip() !== null;
    $('btn-connect').disabled = $('btn-text').disabled = state.offline;
    $('btn-text').hidden = !$('btn-connect').hidden;
    $('btn-text').classList.toggle('idle', !typed);
  }

  function strip() {
    const line = state.transcript.at(-1);
    const words = line && !line.final && !wide.matches && view !== 'chat' ? line.text.trim().split(/\s+/).slice(-7).join(' ') : '';
    const voice = state.appState?.voice;
    return callView({
      on: !state.userDisconnected, open: state.wsState === 'open', wasOpen: state.wasOpen, voice: state.voice, muted: state.muted, hold: state.hold,
      speaking: speaking(), thinking: waiting(), words, paused: state.paused,
      elsewhere: state.elsewhere && voice?.client_connected !== false, client: voice?.client,
    });
  }

  /** The call strip. Its buttons stay the same elements, so a tap never lands on
   * one that was just replaced. */
  function paintCall() {
    const v = strip();
    $('call').hidden = !v;
    if (!v) return;
    $('call').dataset.s = v.s;
    for (const [id, text] of [['call-title', v.title], ['call-cap', v.cap], ['call-act', v.act || '']]) {
      if ($(id).textContent !== text) $(id).textContent = text;
    }
    $('call-act').hidden = !v.act;
    $('btn-end').hidden = Boolean(v.act);
    $('btn-mute').hidden = Boolean(v.act) || state.hold;
    $('btn-mute').setAttribute('aria-pressed', String(state.muted));
    $('btn-stop').disabled = v.s !== 'speaking' && !(state.hold && state.wsState === 'open');
    $('btn-stop').setAttribute('aria-label', state.hold ? (state.muted ? 'Hold to talk' : 'Send') : 'Stop speaking');
    const loud = v.s === 'speaking' ? 0.8 : v.s === 'listening' ? Math.min(1, 0.15 + state.level.rms * 6) : 0;
    [...$('btn-stop').children].forEach((bar, i) => { bar.style.height = 6 + Math.round(loud * 20 * Math.abs(Math.sin(ticks * 0.9 + i * 1.7))) + 'px'; });
  }

  function tick() {
    if (++ticks % REDRAW_TICKS === 0) paint();
    else paintCall();
  }

  window.addEventListener('popstate', () => show());
  window.addEventListener('hashchange', () => show());
  wide.addEventListener?.('change', () => show());
  // Safari does not shrink the page for the on-screen keyboard, but scrolls it:
  // shrink it here, so the field stays above the keyboard and the top in sight.
  const seen = window.visualViewport;
  seen?.addEventListener('resize', () => {
    document.documentElement.style.setProperty('--h', seen.height * seen.scale + 'px'); // zooming in changes nothing
    if (seen.scale === 1) window.scrollTo(0, 0);
  });
  $('chat').addEventListener('scroll', () => { const c = $('chat'); atEnd = c.scrollHeight - c.scrollTop - c.clientHeight < 60; });
  if (window.ResizeObserver) new ResizeObserver(toEnd).observe($('chat')); // a question card or the keyboard makes it shorter
  $('text-input').addEventListener('input', paintLink);
  $('btn-connect').addEventListener('click', () => go('chat'));
  $('app-main').addEventListener('click', (e) => {
    const b = e.target.closest('button');
    if (b || !e.target.closest('#menu')) $('menu').removeAttribute('open');
    if (!b) return;
    if (b.dataset.go) go(b.dataset.go, { focus: true });
    else if (b.dataset.q) step(Number(b.dataset.q));
    else if (b.dataset.pick) { picked = b.dataset.pick; paint(); }
    else if (b.dataset.say) say(b.dataset.say);
    else if ('older' in b.dataset) earlier(b);
    else if (b.dataset.card) openCard(state.items.find((it) => it.id === Number(b.dataset.card)).card);
  });
  show();
  return { paint, tick, go, cards };
}
