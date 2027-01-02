// The /voice app: which screen shows, and what is on it. It reads the page's
// state and draws; the call, the sign-in and the answers stay in app.js, so
// the test page (?dev=1) uses the same ones.

import { createAddVoice } from './addvoice.js';
import { createAgent } from './agent.js';
import { askerOf, keepWords, openQuestions, pageTitle, standing, summaryOf, waitingQuestions } from './approvals.js';
import { createEditFull, fitEdit } from './edit.js';
import { createHeld } from './held.js';
import { needs } from './outbox.js';
import { createLimit, nextReset } from './limit.js';
import { createLater, movable, movedFoot, movedPage } from './later.js';
import { createNext } from './next.js';
import { createRest, onlySteadyTouches } from './steady.js';
import { asOf, callView, conversationRows, nameOf, nextSteps, nobodyAnswers, WAITS_SAYS, waitsElsewhere } from './model.js';
import { onThisComputer } from './pairing.js';
import { conversationList, demoNote, keptList, nowList, otherQuestions, put, questionCard, searchList } from './screens.js';
import { fitCommand, pressWhole } from './command.js';
import { createSlash } from './slash.js';
import { showMark } from '../projects/mark.js';

const $ = (id) => document.getElementById(id);
export const SETTLE_MS = 700; // a tap or key this soon was meant for what was there before; one value for every page
const CALL_SETTLE_MS = 500, SLID_MS = 500;
const LIFT_MS = 100; // the click of a tap comes within this after the finger left
const HELD_MS = 3000; // a press whose end never came holds the screen no longer
const REDRAW_TICKS = 300; // of 100 ms: "6 min" becomes "7 min"

const decoded = (s) => { try { return decodeURIComponent(s); } catch (_) { return s; } };

// noVoice is why a call cannot work, known before the browser asks for the
// microphone. The setup page opens only on the computer itself.
export function noVoice(state, told = false) { // told: the daemon said so just now, before the state did
  const v = state.appState?.voice, on = state.host || 'your computer';
  const setup = () => (onThisComputer(location.href) ? `Add one at ${location.origin}/setup` : `Open Setup on ${on} to add one`);
  if (v?.no_voice) return `You chose no voice for now. ${setup()}.`;
  if (v?.mode === 'off') return `The voice is off on ${on}. Typing works.`;
  if (!told && !(v ? v.setup_needed : state.voiceReason === 'setup_needed')) return '';
  return `There is no voice key yet. ${setup()}. Typing works.`;
}

/** Safari does not shrink the page for the on-screen keyboard, but moves what
 * is seen, also while typing: the page follows. Zooming in changes nothing. */
export function followKeyboard() {
  const port = window.visualViewport;
  for (const type of ['resize', 'scroll']) {
    port?.addEventListener(type, () => {
      const { style } = document.documentElement;
      // Turned upright again, the Home Screen app stays scrolled by the height of the status bar.
      if (window.scrollY && port.height === window.innerHeight) window.scrollTo(0, 0);
      style.setProperty('--h', port.height * port.scale + 'px');
      style.setProperty('--y', (port.scale === 1 ? port.offsetTop : 0) + 'px');
    });
  }
}

// iOS fetches the Home Screen icon by itself and refuses our own certificate,
// so the icon is put into the page.
export async function homeIcon() {
  const link = document.querySelector('link[rel=apple-touch-icon]');
  const png = await fetch(link.href).then((r) => (r.ok ? r.blob() : null)).catch(() => null);
  if (!png) return;
  const file = new FileReader();
  file.onload = () => { link.href = file.result; };
  file.readAsDataURL(png);
}

export function createUI({ calls, state, approvals, openCard, misread, say, loadOlder, retry, plans, read, act, note, showError, factory, settings, files, chat, outbox, spaces, search, refresh }) {
  const wide = window.matchMedia?.('(min-width: 720px)') || { matches: false };
  let picked = ''; // the question on the screen stays there until the user turns to another
  let shown = null; // that question, while its options can be pressed
  let told = ''; // the card last announced
  let seen = ''; // the card as it was last drawn, and where
  let seenAt = -SETTLE_MS;
  let settling; // the timer that ends its first moment
  let heard; // the reply last announced
  let ticks = 0;
  let atEnd = true; // the conversation shows its end, and stays there
  let view = 'now';
  let loading = false; // older rows
  let down = false; // a finger is on a screen: drawn anew under it, its tap would be lost
  let late = false; // and something changed meanwhile
  let lifting; // the timer that ends it
  let aim = ''; // whose words the field holds: an agent's pane, or '' for Sheepdog
  const places = {}; // how far down the lists were read: Safari forgets it when it hides them
  let page = 'now';
  const drafts = {}; // and the others', so that none reach the wrong one
  const agent = createAgent({ state, read, act, note, showError, files, chat, outbox, go, repaint: () => paint(), leave: () => go('now', { focus: true }), arrived });

  const slash = createSlash({ state, read, agent: () => agent.agent(), tell, filled: () => { state.lastTypedAt = Date.now(); paintLink(); } });
  const heldMessage = createHeld({ state, agent: () => agent.agent(), waits: outbox.takes, act, note, showError, refresh, put: fill, arrived, shows: agent.sending });
  const later = createLater({ state, act, tell, refresh, repaint: () => { document.title = pageTitle(waitingQuestions(state.appState).length, 'Sheepdog'); paint(); }, heading: () => $(wide.matches || view === 'now' ? 'now-title' : view + '-title'), agent: () => (view === 'agent' ? agent.agent() : null), toList, slid });
  let slidAt = -SLID_MS;
  /** A row has left the list or is back: what is now under the finger takes no second tap. */
  function slid() {
    settle(calls.live());
    slidAt = seenAt;
  }
  const addVoice = createAddVoice();
  // Without a connection no word changes by the clock.
  const clockNow = () => (state.offline ? state.seenAt : Date.now());
  const limitCard = createLimit({ state, agent: () => agent.agent(), now: clockNow, tell });
  let resetAt = Infinity; // when the next usage limit on the screen is over
  const full = createEditFull({ $, read, busy: approvals.busy, tell, closed: () => ($('approvals').querySelector?.('[data-edit]:not([hidden])') || $(view + '-title'))?.focus?.({ preventScroll: true }) });
  /** Later or Put away took the list's place. On a phone it is a page that the browser's Back leaves. */
  function toList(what) {
    if (!wide.matches) go(what || 'now');
    $('rest').parentElement.scrollTop = 0;
  }
  const framed = (row, pane) => movable(row, { move: later.moveOf(pane), pane, name: nameOf(state.appState?.agents?.find((a) => a.pane_id === pane) || {}) });
  const next = createNext({ host: () => state.host || '', repaint: () => paint() });
  let instead = ''; // the page that takes the place of the one the browser goes back to
  /** trail: the pages back leads to, the first one first. */
  const keep = (to, trail, push) => history[push ? 'pushState' : 'replaceState']({ trail, up: trail.at(-1) }, '', location.pathname + location.search + (to === 'now' ? '' : '#' + to));
  function go(to, { focus = false } = {}) {
    const from = location.hash.slice(1) || 'now', trail = history.state?.trail || [];
    if (from !== to) {
      const [a, b] = [from, to].map((x) => x.split('/'));
      const push = from === 'now' || to === 'usage' || (b[0] === 'agent' && a[0] !== 'agent') || (a[0] === b[0] && (a[1] ?? b[1]) === b[1] && (a.length < b.length || (b[2] === 'file' && a[2] !== 'file'))); // into an agent, deeper into the same, or from the changes to the file
      const was = trail.findIndex((x) => x === to || x.startsWith(to + '/'));
      if (was < 0) keep(to, push ? [...trail, from] : trail, push);
      else { // back to where it was opened, or to what is below it, whose place it takes. After Forward the trail can name another page than the browser has there.
        instead = to;
        history.go(was - trail.length);
      }
    }
    show(to);
    if (focus) ((files.part() && $('files-body').querySelector('.name')) || $(view + '-title')).focus();
  }
  function show(to = location.hash.slice(1) || 'now') {
    full.close(false);
    const box = () => ({ now: !wide.matches && $('rest').parentElement, factory: $('factory-body'), agent: $(files.part() ? 'agent-files' : 'agent-latest') })[view];
    if (/^(now|factory)$|\/(changes|files)\b/.test(page) && box()) places[page] = box().scrollTop;
    view = /^(factory|spaces)(\/|$)/.test(to) ? to.split('/')[0] : to.startsWith('agent/') ? 'agent' : /^(chat|settings|usage)$/.test(to) ? to : 'now';
    if (!wide.matches && view === 'now') later.setList(/^(later|away)$/.test(to) ? to : '');
    factory.open(view === 'factory' ? decoded(to.slice(8)) : null);
    settings.open(view === 'settings');
    settings.usage.open(view === 'usage');
    spaces.open(view === 'spaces' ? decoded(to.slice(7)) : null);
    const [pane = '', part, ...where] = view === 'agent' ? to.slice(6).split('/').map(decoded) : [];
    agent.open(pane, part, where.join('/'));
    if (aim !== agent.id()) {
      outbox.leave(); // a message that was in the field goes back as it was
      drafts[aim] = $('text-input').value;
      aim = agent.id();
      $('text-input').value = drafts[aim] || '';
    }
    atEnd = true;
    $('app-main').dataset.v = view;
    paint();
    if (to !== page && box()) box().scrollTop = places[to] || 0;
    page = to;
  }

  /** The page of an agent or a project has its own questions, and no others: which are they? */
  const ownOf = () => (view === 'agent' ? (c) => c.pending.pane_id === agent.id() : factory.id() ? (c) => c.pending.factory?.project === factory.id() : null);

  /** Where the line after an answer stands: on an agent's page and in the conversation. */
  const lineAt = () => (calls.live() ? '' : view === 'agent' ? 'agent/' + agent.id() : view === 'chat' || (view === 'now' && wide.matches) ? 'chat' : '');

  /** The questions, and which of them is on the screen. */
  function questions() {
    if (shown && !shown.project && !openQuestions(state.appState).some((q) => q.id === shown.id)) approvals.settle(shown);
    const mine = ownOf(), here = (c) => !c.pending.put_off || mine?.(c);
    const cards = approvals.cards(state.appState), every = cards.filter(here), all = next.take(cards, state.appState, lineAt()).filter(here);
    if (next.shown()) return { all, at: -1, every }; // no card comes by itself in its place
    if (/^(settings|usage)$/.test(view) && !wide.matches && !calls.live()) return { all, at: -1, every }; // the back button counts them
    const own = mine, now = calls.card(all, { page: own, picked, list: !wide.matches && view === 'now' });
    if (now) return { all: now.place === 'own' ? all : now.others, at: now.card ? 0 : -1, now, every };
    if (own) return { all, at: all.indexOf(all.find((c) => own(c) && c.pending.id === picked) || all.find(own)), every };
    return { all, at: Math.max(all.findIndex((c) => c.pending.id === picked), 0), every };
  }

  /** What the number keys answer: the card on the screen, if it has options. */
  const cards = () => [...approvals.cards(state.appState), ...(shown?.project ? calls.decisions.cards(state.appState) : [])].filter((c) => c.pending.id === shown?.id);

  /** The answers that have just come look so, and take no touch and no key yet. */
  function settle(inCall) {
    seenAt = performance.now();
    clearTimeout(settling);
    for (const id of ['approvals', 'edit-full']) $(id).classList.add('fresh');
    settling = setTimeout(() => { for (const id of ['approvals', 'edit-full']) $(id).classList.remove('fresh'); }, inCall ? CALL_SETTLE_MS : SETTLE_MS);
  }

  /** The question on the screen, or what changed at another time, has just changed under the finger. */
  const tooSoon = (e, at = seenAt) => e.timeStamp - at < (calls.live() ? CALL_SETTLE_MS : SETTLE_MS);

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
    const line = next.news();
    if (line) news.push(line);
    if (news.length) tell(news.join('. '));
  }

  /** A button that was pressed and went away hands the keyboard to the next. */
  function keepFocus(had) {
    const now = document.activeElement;
    if (!had?.closest?.('[hidden]') || (now && now !== had && now !== document.body)) return; // or it has it already
    ['btn-mute', 'call-act', 'btn-stop', 'btn-connect', 'btn-text'].map($).find((b) => !b.closest('[hidden]'))?.focus({ preventScroll: true });
  }

  function step(by) {
    const { all, at } = questions();
    picked = all[(at + by + all.length) % all.length]?.pending.id || '';
    paint();
  }

  /** Shows the question that was tapped; beside a page it is not from, that page closes. */
  function pick(id) {
    picked = id;
    next.end();
    const own = ownOf(), card = approvals.cards(state.appState).find((c) => c.pending.id === id);
    if (calls.live() && wide.matches && card) { // in a call it is not beside the conversation: its page has it
      const { pane_id: pane, factory: f } = card.pending;
      return go(f ? 'factory/' + encodeURIComponent(f.project) : 'agent/' + encodeURIComponent(pane), { focus: true });
    }
    if (own && !(card && own(card))) go('now');
    else paint();
  }

  /** The next agent's page, with its card, which takes no answer at first. */
  function goNext() {
    const pane = next.pane();
    if (!pane) return;
    next.end();
    rest(); // a second click on the line was not meant for what stands there now
    go('agent/' + encodeURIComponent(pane), { focus: true });
  }

  function liveLines() {
    const newest = state.items.at(-1)?.id || 0;
    const lines = state.transcript.filter((l) => !l.card);
    for (const l of lines) { l.after ??= newest; l.late = Boolean(l.turn && (l.late || state.offline)); } // late until they are answered or refused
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
    for (const a of state.appState?.agents || []) delete state.notStarted?.[a.pane_id]; // it runs after all
    agent.heard(); // a question: no key may answer it, also while a finger holds the page still
    if (held()) return;
    resetAt = nextReset(state.appState, clockNow());
    const had = document.activeElement; // hiding it takes the keyboard away at once
    paintCall();
    const app = state.appState;
    const here = Boolean(ownOf());
    const chat = wide.matches || view !== 'now';
    const { all, at, now, every } = questions();
    const list = now ? [...new Set([now.card, ...all])].filter(Boolean) : [...all.slice(Math.max(at, 0)), ...all.slice(0, Math.max(at, 0))];
    const inCall = Boolean(now);
    const card = (state.offline && !chat && !inCall) || at < 0 ? null : list[0];
    if (card && !/^(own|over)$/.test(now?.place)) picked = card.pending.id;
    shown = card?.phase === 'open' ? card.pending : null;
    next.drawn(card, lineAt());
    const place = $(/^(own|over)$/.test(now?.place) ? 'vc-ask' : chat ? 'ask-chat' : 'ask-now');
    if ($('approvals').parentElement !== place) place.prepend?.($('approvals'));
    const inCard = $('approvals').contains?.(document.activeElement);
    const was = inCard && document.activeElement.dataset.words ? document.activeElement : null;
    put($('approvals'), () => {
      if (!card) return next.html();
      const n = now ? now.others.filter((c) => c.phase === 'open').length : waitingQuestions(app).length;
      const head = place.id === 'ask-now' && n ? `<h2 class="you">${n > 1 ? `${n} questions` : '1 question'} for you</h2>` : '';
      const pager = now ? { here: here || now.place === 'own', say: now.say, over: now.over } : here ? { here } : chat ? { at, of: all.length } : {};
      return head + questionCard(card, { busy: approvals.busy(), report: !app?.demo, later: !now && !here && !card.pending.factory && later.moveOf(card.pending.pane_id) === 'later', ...pager }) + (chat || place.id === 'vc-ask' ? '' : otherQuestions(list.slice(1), framed));
    });
    keepWords($('approvals'), approvals, was);
    fitCommand($('approvals'));
    fitEdit($('approvals'));
    if (card) approvals.saw(card);
    full.paint(card);
    const drawn = standing(card, place.id) || next.mark();
    if (drawn !== seen) {
      seen = drawn;
      seenAt = performance.now();
      if (drawn) settle(inCall); // it takes no touch and no key yet, and looks so
    }
    if (inCall) calls.paint(); // what it says follows the card at once
    if (inCard && !$('approvals').contains(document.activeElement)) $(calls.size() === 'large' ? 'vc-back' : view + '-title').focus({ preventScroll: true });
    $('demo').hidden = !app?.demo;
    put($('demo'), () => demoNote(app));
    let read = [];
    put($('msgs'), () => conversationList(read = rows(), { thinking: waiting() && !speaking() && !state.offline && !read.some((r) => r.late), older: Boolean(state.older), hold: inCall, steps: state.offline || nobodyAnswers(app) ? [] : nextSteps(state.items, liveLines(), state.activity), nobody: nobodyAnswers(app) }));
    toEnd();
    const moved = Boolean(later.list());
    $('app-main').classList.toggle('moved-page', moved && !search.words());
    const fresh = put($('rest'), () => {
      if (search.words()) return searchList({ app: app || {}, words: search.words(), chats: search.chats(), on: agent.id() });
      if (later.list()) return movedPage(app || {}, later.list(), agent.id(), clockNow());
      read = read.length ? read : rows();
      if (state.offline) return app ? keptList(app, agent.id(), state.seenAt) : '';
      return nowList({ app, earlier: spaces.earlier(), host: state.host || undefined, local: !$('settings-link').hidden, asked: (now ? now.others : all).map((c) => c.pending), last: read.filter((r) => r.k !== 'day').at(-1), wrap: framed, foot: later.on() ? movedFoot(app) : '', call: calls.pane(), talks: !inCall && !app?.demo, others: (wide.matches ? otherQuestions(list.filter((c) => c.phase === 'open' && c.pending.pane_id !== calls.pane() && !c.pending.put_off), framed) : '') + (plans()?.rows() || ''), on: agent.id() }) + (addVoice.line(app, every, { local: !$('settings-link').hidden, host: state.host || 'your computer' }) || plans()?.invite() || ''); // one offer at a time
    });
    factory.paint();
    settings.paint();
    settings.usage.paint();
    spaces.paint();
    if (view === 'agent') agent.paint();
    search.paint();
    if (fresh) plans()?.drawn();
    paintLink();
    keepFocus(had);
    tellNews(card);
  }

  function paintLink() {
    const host = state.host || 'your computer';
    const cls = state.offline ? 'off' : state.appState ? '' : 'wait';
    $('link').className = 'live ' + cls;
    $('link').textContent = state.offline ? 'Offline' : state.appState ? host : 'Connecting to ' + host;
    $('offline').hidden = !state.offline;
    $('offline-title').textContent = host + ' does not answer';
    $('offline-seen').hidden = !state.offline || !state.seenAt;
    $('offline-seen').textContent = state.seenAt ? `As of ${asOf(state.seenAt)}` : '';
    const n = waitingQuestions(state.appState).length;
    for (const id of ['back', 'agent-back', 'factory-back', 'settings-back', 'usage-back', 'spaces-back']) {
      $(id + '-n').textContent = n || '';
      $(id).setAttribute('aria-label', n ? `Back, ${n === 1 ? '1 question waits' : n + ' questions wait'}` : 'Back');
    }
    const typed = $('text-input').value.trim() !== '', noVoice = state.appState?.voice?.mode === 'off';
    const to = agent.agent();
    const closed = aim && !to && Boolean(state.appState);
    const waits = Boolean(aim) && outbox.takes(aim), about = aim ? outbox.note(aim, $('text-input').value) : {};
    const name = to ? nameOf(to) : 'the agent';
    const asks = aim ? 'Message ' + ([...name].length > 18 ? 'it' : name) : calls.live() ? 'Write to Sheepdog' : 'Ask Sheepdog';
    $('text-input').placeholder = closed ? 'This agent closed' : state.offline && !waits ? 'Waiting for ' + host : aim ? asks + '…' : asks;
    $('text-input').setAttribute('aria-label', asks);
    // Beside "Talk to it" the other button says with the dog whom it calls; on a phone there is room for one.
    const offer = aim && !state.offline && !calls.live() && !to?.view_only && !state.appState?.demo && to?.call;
    $('btn-talk-to').hidden = !offer || typed;
    $('btn-talk-to').disabled = state.offline;
    $('btn-talk-to').classList.toggle('cannot', Boolean(offer) && !offer.can);
    $('btn-talk-to').dataset.talk = aim;
    $('app-main').classList.toggle('two-voices', Boolean(offer));
    $('btn-connect').hidden = !state.userDisconnected || typed || strip() !== null || noVoice || Boolean(offer && !wide.matches);
    $('btn-connect').setAttribute('aria-label', offer ? 'Talk to Sheepdog' : 'Talk');
    $('btn-hold').hidden = noVoice;
    showMark($('projects-link'), state.appState?.projects, $('menu-mark'));
    if (state.appState?.demo) for (const id of ['settings-link', 'assistants-link', 'add-menu', 'factory-link']) $(id).hidden = true; // the demo has neither Setup nor herdr
    $('app-main').classList.toggle('voiceless', noVoice); // no T and M among the keys
    $('app-main').classList.toggle('nobody', (!aim || Boolean(state.appState?.demo)) && nobodyAnswers(state.appState)); // a real agent still takes words
    $('app-main').classList.toggle('view-only', view === 'agent' && Boolean(to?.view_only));
    $('look-note').textContent = waitsElsewhere(to) ? WAITS_SAYS : 'You can only look at this session here. Write to it where you started it.';
    $('btn-connect').disabled = state.offline;
    $('btn-text').disabled = waits ? Boolean(outbox.off(aim, $('text-input').value)) : state.offline || Boolean(aim && !to); // or it is gone
    $('text-input').disabled = Boolean(closed);
    $('send-off').hidden = waits ? !about.text : !state.offline;
    $('send-off').textContent = waits ? about.text : `You can send again when ${host} answers.`;
    $('send-off').classList.toggle('bad', Boolean(about.bad));
    $('btn-text').hidden = !$('btn-connect').hidden || !$('btn-talk-to').hidden;
    $('btn-text').classList.toggle('idle', !typed);
    slash.paint();
    limitCard.paint();
    heldMessage.paint();
    later.paint();
  }

  function strip() {
    const line = state.transcript.at(-1);
    const words = line && !line.final && !wide.matches && view !== 'chat' ? line.text.trim().split(/\s+/).slice(-7).join(' ') : '';
    const voice = state.appState?.voice;
    if (calls.leaving() && state.wsState === 'open') return { s: 'wait', title: 'Ending the call', cap: 'Nobody hears you until it is over' };
    return callView({
      on: !state.userDisconnected, open: state.wsState === 'open', wasOpen: state.wasOpen, voice: state.voice, muted: state.muted, hold: state.hold, held: Boolean(state.holdBy),
      speaking: speaking(), thinking: waiting(), words, paused: state.paused,
      elsewhere: state.elsewhere && voice?.client_connected !== false, client: voice?.client,
    });
  }

  /** The call strip. Its buttons stay the same elements, so a tap never lands on
   * one that was just replaced. */
  function paintCall() {
    calls.paint();
    const v = calls.live() || calls.tellsEnd() ? null : strip();
    $('call').hidden = !v;
    if (!v) return;
    $('call').dataset.s = v.s;
    for (const [id, text] of [['call-title', v.title], ['call-cap', v.cap], ['call-act', v.act || ''], ['call-said', v.said || v.title]]) {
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
    if (++ticks % REDRAW_TICKS === 0 || (!state.offline && Date.now() >= resetAt)) paint(); // also when the page slept over it
    else paintCall();
    agent.tick();
  }

  $('rest').addEventListener('click', (e) => {
    if (!e.target.closest('[data-addvoice]')) return;
    addVoice.end();
    setTimeout(paint, 0); // after the link has opened
  });
  function lift(ms) {
    clearTimeout(lifting);
    lifting = setTimeout(() => { down = false; if (late) { late = false; paint(); } }, ms);
  }
  $('app-main').addEventListener('pointerdown', (e) => {
    down = Boolean(e.target.closest('#approvals, #edit-full, #rest, #msgs, #factory-body, #settings-body, #usage-body, #spaces-body, #agent-latest, #agent-chat, #agent-files, #run-list, #run-one'));
    lift(down ? HELD_MS : LIFT_MS);
  });
  window.addEventListener('click', () => { down = false; }, true);
  for (const type of ['pointerup', 'pointercancel', 'contextmenu']) window.addEventListener(type, () => lift(LIFT_MS)); // a menu can take the pointerup
  window.addEventListener('popstate', () => {
    if (instead && instead !== (location.hash.slice(1) || 'now')) keep(instead, history.state?.trail || []);
    instead = '';
    show();
  });
  window.addEventListener('hashchange', () => show());
  wide.addEventListener?.('change', () => show());
  window.addEventListener('resize', () => { fitCommand($('approvals')); fitEdit($('approvals')); });
  followKeyboard();
  onlySteadyTouches(document);
  const rest = createRest(document, SETTLE_MS);
  // A question card or the keyboard makes it shorter: that is not the reader scrolling up.
  let tall = 0;
  $('chat').addEventListener('scroll', () => { const c = $('chat'); if (c.clientHeight === tall) atEnd = c.scrollHeight - c.scrollTop - c.clientHeight < 60; });
  if (window.ResizeObserver) {
    new ResizeObserver(() => fitEdit($('approvals'))).observe($('ask-chat')); // a tab, or the keyboard, gives it another height
    new ResizeObserver(() => { tall = $('chat').clientHeight; toEnd(); }).observe($('chat'));
  }
  $('text-input').addEventListener('input', () => { if (!$('text-input').value && outbox.editing(aim)) outbox.leave(); }); // emptied: it stays as it was
  $('text-input').addEventListener('input', () => { if (next.shown()) { next.end(); paint(); } else paintLink(); });
  $('btn-connect').addEventListener('click', () => { if (view !== 'agent' && view !== 'factory') go('chat'); });
  $('app-main').addEventListener('click', (e) => {
    const b = e.target.closest('button') || e.target.closest('summary[data-space]');
    for (const id of ['menu', 'agent-menu', 'add-menu']) if (b || !e.target.closest('#' + id)) $(id).removeAttribute('open');
    if (!b) return;
    if (e.detail && b.closest('#rest, #approvals') && e.timeStamp - slidAt < SLID_MS) return; // detail 0: a key
    if (later.pressed(b)) return;
    const up = history.state?.up;
    // From an agent, to the page it was opened from.
    if (b.id === 'agent-back') go((history.state?.trail || []).findLast((x) => !x.startsWith('agent/')) || 'now', { focus: true });
    else if (up && (b.id === up + '-back' || (b.id === 'usage-back' && up.startsWith('agent/')))) go(up, { focus: true }); // from one project or space to all of them
    else if (b.dataset.go) go(b.dataset.go, { focus: true });
    else if (b.dataset.agent) {
      go('agent/' + encodeURIComponent(b.dataset.agent), { focus: true });
      if (b.dataset.tab) agent.pressed(b); // found in its chat
    }
    else if (b.dataset.project) go('factory/' + encodeURIComponent(b.dataset.project), { focus: true });
    else if (b.dataset.factory) factory.press(b.dataset.factory, e.timeStamp);
    else if (b.dataset.space) spaces.press(b.dataset.space, e.timeStamp, b.dataset);
    else if (b.dataset.misread) { if (!tooSoon(e)) misread(b.dataset.misread); } // a tap that was on its way opens no dialog
    else if (b.dataset.talk) calls.talk(b.dataset.talk);
    else if (b.dataset.edit && shown?.id === b.dataset.edit) { full.open(shown, Number(b.dataset.file) || 0); full.paint(cards()[0]); settle(calls.live()); }
    else if (b.id === 'edit-full-close') full.close();
    else if (b.dataset.whole) pressWhole($('approvals'), b.dataset.whole);
    else if (b.dataset.q) step(Number(b.dataset.q));
    else if (b.dataset.pick && !tooSoon(e)) pick(b.dataset.pick);
    else if (b.dataset.next) { if (!tooSoon(e)) goNext(); }
    else if (b.dataset.retry) retry(Number(b.dataset.retry));
    else if (b.dataset.say) say(b.dataset.say);
    else if (b.dataset.slash) slash.pick(b.dataset.slash);
    else if ('older' in b.dataset) earlier(b);
    else if (view === 'agent' && agent.pressed(b, e)) return; // the buttons of Settings are its own
    else if (b.dataset.card) openCard(state.items.find((it) => it.id === Number(b.dataset.card)).card);
  });
  show();
  /** Empties the field of the words that arrived at an agent. */
  function arrived(pane, words) {
    if (aim !== pane) { if (drafts[pane]?.trim() === words) drafts[pane] = ''; return; }
    if ($('text-input').value.trim() === words) $('text-input').value = '';
    paintLink();
  }
  /** Words from the field to the agent it is for: at once, or to wait for the computer. */
  async function write(words) {
    if (!outbox.takes(aim) || (!state.offline && needs(words))) return agent.tell(words); // a command does not wait behind others
    if (await outbox.write(aim, words)) agent.chat();
  }
  /** The words in the field; with words, puts them there. */
  function words(next) {
    if (next === undefined) return $('text-input').value;
    $('text-input').value = next;
    if (next) { state.lastTypedAt = Date.now(); $('text-input').focus(); }
    paintLink();
    return next;
  }
  /** Puts words back in an agent's field, before what is typed there. It has one line. */
  function fill(pane, words) {
    const had = aim === pane ? $('text-input').value : drafts[pane] || '';
    const all = [words, had].filter((x) => x.trim()).join(' ').replace(/\s*\n\s*/g, ' ');
    if (aim !== pane) { drafts[pane] = all; return; }
    $('text-input').value = all;
    state.lastTypedAt = Date.now();
    $('text-input').focus();
    paintLink();
  }
  /** What the letters can do now (shortcuts.js): L, P and U, and N. */
  const keys = (e) => ({ canMove: later.moveAt(e.target), canUndo: later.canUndo(), canNext: Boolean(next.pane()) && !tooSoon(e) });

  return { paint, tick, fill, write, words, outbox, go, goNext, keys, cards, full, tooSoon, tell, held, agent, later, drafts: () => Object.entries(drafts).some(([to, words]) => to !== aim && words.trim()) || files.unsent() };
}
