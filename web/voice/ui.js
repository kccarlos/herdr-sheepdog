// The /voice app: which screen shows, and what is on it. It reads the page's
// state and draws; the call, the sign-in and the answers stay in app.js, so
// the test page (?dev=1) uses the same ones.

import { askerOf, openQuestions, summaryOf } from './approvals.js';
import { callView, clock, conversationRows, nextSteps } from './model.js';
import { conversationList, nowList, otherQuestions, put, questionCard } from './screens.js';

const $ = (id) => document.getElementById(id);
const SETTLE_MS = 700; // a tap or key this soon was meant for what was there before
const LIFT_MS = 100; // the click of a tap comes within this after the finger left
const HELD_MS = 3000; // a press whose end never came holds the screen no longer
const REDRAW_TICKS = 300; // of 100 ms: "6 min" becomes "7 min"

const decoded = (s) => { try { return decodeURIComponent(s); } catch (_) { return s; } };

export function createUI({ state, approvals, openCard, say, loadOlder, retry, factory, settings }) {
  const wide = window.matchMedia?.('(min-width: 720px)') || { matches: false };
  let picked = ''; // the question on the screen stays there until the user turns to another
  let shown = null; // that question, while its options can be pressed
  let told = ''; // the card last announced
  let seen = ''; // the card as it was last drawn, and where
  let seenAt = -SETTLE_MS;
  let heard; // the reply last announced
  let ticks = 0;
  let atEnd = true; // the conversation shows its end, and stays there
  let view = 'now';
  let loading = false; // older rows
  let down = false; // a finger is on a screen: drawn anew under it, its tap would be lost
  let late = false; // and something changed meanwhile
  let lifting; // the timer that ends it

  function go(to, { focus = false } = {}) {
    const from = location.hash.slice(1) || 'now', { in: deep = 0, up } = history.state || {};
    if (from !== to) {
      const push = from === 'now' || (from === 'factory' && to.startsWith('factory/'));
      if (up === to) history.back(); // the screen it was opened from
      else if (to === 'now' && deep) history.go(-deep);
      else history[push ? 'pushState' : 'replaceState']({ in: push ? deep + 1 : deep, up: push ? from : up }, '', location.pathname + location.search + (to === 'now' ? '' : '#' + to));
    }
    show(to);
    if (focus) $(view + '-title').focus();
  }
  function show(to = location.hash.slice(1) || 'now') {
    view = /^factory(\/|$)/.test(to) ? 'factory' : /^(chat|settings)$/.test(to) ? to : 'now';
    factory.open(view === 'factory' ? decoded(to.slice(8)) : null);
    settings.open(view === 'settings');
    atEnd = true;
    $('app-main').dataset.v = view;
    paint();
  }

  /** The questions, and which of them is on the screen. */
  function questions() {
    if (shown && !openQuestions(state.appState).some((q) => q.id === shown.id)) approvals.settle(shown);
    const all = approvals.cards(state.appState);
    if (view === 'settings' && !wide.matches) return { all, at: -1 }; // the back button counts them
    // A project's page has its own question, and no other.
    const own = (c) => c.pending.factory?.project === factory.id();
    if (factory.id()) return { all, at: all.findIndex((c) => c.pending.id === (all.find((o) => own(o) && o.pending.id === picked) || all.find(own))?.pending.id) };
    return { all, at: Math.max(all.findIndex((c) => c.pending.id === picked), 0) };
  }

  /** What the number keys answer: the card on the screen, if it has options. */
  const cards = () => approvals.cards(state.appState).filter((c) => c.pending.id === shown?.id);

  /** The question on the screen has just changed under the finger. */
  const tooSoon = (e) => e.timeStamp - seenAt < SETTLE_MS;

  /** Whether a finger is on the screen; what changed is drawn when it is up. */
  const held = () => down && (late = true);

  /** Says something to a screen reader, when it is free. */
  function tell(text) {
    $('news').textContent = text + ($('news').textContent === text ? ' ' : '');
  }

  function tellNews(card) {
    const news = [];
    const mark = card && card.phase !== 'sending' ? card.pending.id + card.phase : told;
    if (mark !== told) news.push(card.phase === 'open' ? `${askerOf(card.pending)} asks: ${summaryOf(card.pending)}` : card.outcome || card.message);
    told = mark;
    if (state.itemsRead) {
      const reply = state.items.filter((it) => it?.kind === 'dog').at(-1);
      // In a call the voice says it.
      if (reply && heard !== undefined && reply.id !== heard && state.userDisconnected) news.push('Sheepdog: ' + reply.text);
      heard = reply?.id || 0;
    }
    if (news.length) tell(news.join('. '));
  }

  /** A button that was pressed and went away hands the keyboard to the next. */
  function keepFocus(had) {
    if (!had?.closest?.('[hidden]')) return;
    ['btn-mute', 'call-act', 'btn-stop', 'btn-connect', 'btn-text'].map($).find((b) => !b.closest('[hidden]'))?.focus({ preventScroll: true });
  }

  function step(by) {
    const { all, at } = questions();
    picked = all[(at + by + all.length) % all.length]?.pending.id || '';
    paint();
  }

  /** Shows the question that was tapped; beside another project's page, that page closes. */
  function pick(id) {
    picked = id;
    const of = approvals.cards(state.appState).find((c) => c.pending.id === id)?.pending.factory?.project;
    if (factory.id() && of !== factory.id()) go('now');
    else paint();
  }

  function liveLines() {
    const newest = state.items.at(-1)?.id || 0;
    const lines = state.transcript.filter((l) => !l.card);
    for (const l of lines) l.after ??= newest;
    return lines;
  }
  const rows = () => conversationRows(state.items, liveLines(), Date.now(), (state.appState?.questions || []).map((q) => q.id), state.activity);

  /** Older rows come in above: what is being read stays where it is. */
  async function earlier(button) {
    if (loading) return;
    loading = true;
    const had = document.activeElement === button;
    const c = $('chat');
    const below = () => c.scrollHeight - c.scrollTop;
    await loadOlder(() => {
      const was = below();
      atEnd = false;
      paint();
      c.scrollTop += below() - was;
      if (had && !$('msgs').contains(document.activeElement)) $('chat-title').focus({ preventScroll: true }); // that was the oldest
      tell('Earlier messages shown.');
    });
    loading = false;
  }

  function toEnd() {
    if (atEnd) $('chat').scrollTop = $('chat').scrollHeight;
  }

  const speaking = () => state.playback.speaking;
  const waiting = () => state.asking > 0 || state.thinking;

  /** Draws every screen that changed. */
  function paint() {
    if (held()) return;
    const had = document.activeElement; // hiding it takes the keyboard away at once
    paintCall();
    const app = state.appState;
    const here = Boolean(factory.id());
    const chat = wide.matches || view !== 'now';
    const { all, at } = questions();
    const list = [...all.slice(Math.max(at, 0)), ...all.slice(0, Math.max(at, 0))];
    const card = (state.offline && !chat) || at < 0 ? null : list[0];
    if (card) picked = card.pending.id;
    shown = card?.phase === 'open' ? card.pending : null;
    const place = $(chat ? 'ask-chat' : 'ask-now');
    if ($('approvals').parentElement !== place) place.prepend?.($('approvals'));
    const inCard = $('approvals').contains?.(document.activeElement);
    put($('approvals'), () => {
      if (!card) return '';
      const n = openQuestions(app).length;
      const head = !chat && n ? `<h2 class="you">${n > 1 ? `${n} questions` : '1 question'} for you</h2>` : '';
      const pager = chat && !here ? { at, of: all.length } : {};
      return head + questionCard(card, { busy: approvals.busy(), ...pager }) + (chat ? '' : otherQuestions(list.slice(1)));
    });
    const drawn = card ? [card.pending.id, card.phase, place.id].join() : '';
    if (drawn !== seen) { seen = drawn; seenAt = performance.now(); }
    if (inCard && !$('approvals').contains(document.activeElement)) $(view + '-title').focus({ preventScroll: true });
    let read = [];
    put($('msgs'), () => conversationList(read = rows(), { thinking: waiting() && !speaking() && !state.offline, older: Boolean(state.older), steps: state.offline ? [] : nextSteps(state.items, liveLines(), state.activity) }));
    toEnd();
    put($('rest'), () => {
      read = read.length ? read : rows();
      return state.offline && !app ? '' : nowList({ app, asked: all.map((c) => c.pending), last: read.filter((r) => r.k !== 'day').at(-1), others: wide.matches ? otherQuestions(list.filter((c) => c.phase === 'open')) : '' });
    });
    factory.paint();
    settings.paint();
    paintLink();
    keepFocus(had);
    tellNews(card);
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
    for (const id of ['back', 'factory-back', 'settings-back']) {
      $(id + '-n').textContent = n || '';
      $(id).setAttribute('aria-label', n ? `Back, ${n === 1 ? '1 question waits' : n + ' questions wait'}` : 'Back');
    }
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
      on: !state.userDisconnected, open: state.wsState === 'open', wasOpen: state.wasOpen, voice: state.voice, muted: state.muted, hold: state.hold, held: Boolean(state.holdBy),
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

  function lift(ms) {
    clearTimeout(lifting);
    lifting = setTimeout(() => { down = false; if (late) { late = false; paint(); } }, ms);
  }
  $('app-main').addEventListener('pointerdown', (e) => {
    down = Boolean(e.target.closest('#approvals, #rest, #msgs, #factory-body, #settings-body'));
    lift(down ? HELD_MS : LIFT_MS);
  });
  window.addEventListener('click', () => { down = false; }, true);
  for (const type of ['pointerup', 'pointercancel', 'contextmenu']) window.addEventListener(type, () => lift(LIFT_MS)); // a menu can take the pointerup
  window.addEventListener('popstate', () => show());
  window.addEventListener('hashchange', () => show());
  wide.addEventListener?.('change', () => show());
  // Safari does not shrink the page for the on-screen keyboard, but scrolls it:
  // shrink it here, so the field stays above the keyboard and the top in sight.
  const port = window.visualViewport;
  port?.addEventListener('resize', () => {
    document.documentElement.style.setProperty('--h', port.height * port.scale + 'px'); // zooming in changes nothing
    if (port.scale === 1) window.scrollTo(0, 0);
  });
  $('chat').addEventListener('scroll', () => { const c = $('chat'); atEnd = c.scrollHeight - c.scrollTop - c.clientHeight < 60; });
  if (window.ResizeObserver) new ResizeObserver(toEnd).observe($('chat')); // a question card or the keyboard makes it shorter
  $('text-input').addEventListener('input', paintLink);
  $('btn-connect').addEventListener('click', () => { if (view !== 'factory') go('chat'); });
  $('app-main').addEventListener('click', (e) => {
    const b = e.target.closest('button');
    if (b || !e.target.closest('#menu')) $('menu').removeAttribute('open');
    if (!b) return;
    if (b.id === 'factory-back' && history.state?.up === 'factory') go('factory', { focus: true });
    else if (b.dataset.go) go(b.dataset.go, { focus: true });
    else if (b.dataset.project) go('factory/' + encodeURIComponent(b.dataset.project), { focus: true });
    else if (b.dataset.factory) factory.press(b.dataset.factory, e.timeStamp);
    else if (b.dataset.q) step(Number(b.dataset.q));
    else if (b.dataset.pick && !tooSoon(e)) pick(b.dataset.pick);
    else if (b.dataset.retry) retry(Number(b.dataset.retry));
    else if (b.dataset.say) say(b.dataset.say);
    else if ('older' in b.dataset) earlier(b);
    else if (b.dataset.card) openCard(state.items.find((it) => it.id === Number(b.dataset.card)).card);
  });
  show();
  return { paint, tick, go, cards, tooSoon, tell, held };
}
