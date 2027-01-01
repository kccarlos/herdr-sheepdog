// A voice call to an agent (dev/reference/ws-contract.md "Voice calls"): what
// this page knows of the one call, whether the microphone may be heard, and the
// words for it. Pure, no DOM, so node --test covers it (call.test.mjs);
// callui.js puts it on the page.

import { askerOf } from './approvals.js';

/** What this page lists in its client-ready. */
export const FEATURE = 'voice-call';
export const OFFLINE_MS = 30_000; // the daemon's WaitTimeout
const QUIET_MS = 9 * 60_000; // the tenth quiet minute begins
const LONG_NAME = 18; // longer ones are "it" in a sentence

// The sentences of the two ends that the daemon cannot tell.
const ENDS = {
  offline: 'The call ended while you were offline.',
  restarted: 'The call ended because Sheepdog restarted.',
  replaced: 'The voice is on another device now.',
};
const PROGRAMS = { agy: { name: 'Antigravity', maker: 'Google' } };
/** The program of an agent, as people know it. */
export const programOf = (agent) => PROGRAMS[agent?.kind] || PROGRAMS.agy;
/** The letter of its square; a Chinese name has its first character. */
export const letterOf = (name) => [...String(name ?? '').trim()][0]?.toUpperCase() || '?';

/** The one call, from the tap to its end. The states: 'dialing' (asked for here,
 * the daemon has not said yes), 'ringing' and 'on'.
 *
 * No sound of the microphone goes out (hears) before the daemon has said on this
 * very connection who listens, while it rings, after Back until the daemon says
 * that the front desk is back, and while another agent's question is in front. */
export function createCall({ now = Date.now } = {}) {
  let call = null; // { id, pane, spoken, state, since, interrupt }
  let end = null; // { pane, spoken, reason, text }: the line that stays until it is read
  let told = false; // the call's state was read on this connection
  let lostAt = 0; // since when there is no connection
  let leaving = ''; // the call the person left, until the daemon says so too
  let over = ''; // the last one that ended: a late answer does not bring it back
  let dropped = ''; // the pane of a request that was cancelled before its answer
  let unsure = false; // it could not be ended: who listens is asked again
  let requested = false; // the request for this call went out
  let front = false; // another agent's question is opened, or its page is in front with one
  let spokeAt = 0; // somebody spoke
  let hinted = ''; // the call whose hint was shown, '' before; '…' while it shows

  function finish(reason, text) {
    end = text ? { pane: call.pane, spoken: call.spoken, reason, text } : null;
    over = call.id || over;
    call = null;
    front = false;
    lostAt = 0;
    return { ended: reason };
  }

  return {
    get call() { return call; },
    get end() { return end; },
    get told() { return told; },
    /** The person left the call, and the daemon has not said that it is over. */
    get leaving() { return Boolean(leaving) || unsure; },
    live: () => Boolean(call),
    with: (pane) => Boolean(call) && call.pane === pane,
    /** The call is through: its playback has a buffer of its own. */
    on: () => call?.state === 'on',
    /** The app sends no sound, and the agent cannot hear the person. */
    paused: () => call?.state === 'on' && front,
    /** Whether sound of the microphone may go out; the person's own mute is apart. */
    hears: () => told && !leaving && (!call || (call.state === 'on' && !front)),

    dial(pane, spoken) {
      end = null;
      hinted = dropped = '';
      requested = false;
      call = { id: '', pane, spoken, state: 'dialing', since: now() };
    },
    /** Its request goes out now: from here on the daemon may ring. */
    request() { requested = true; },
    /** The daemon said no. */
    refused() { dropped = ''; if (call?.state === 'dialing') call = null; },
    /** The answer to the request. Cancelled meanwhile: it must be ended. */
    accepted(c) {
      dropped = '';
      if (c.id === over || c.id === leaving || call?.id === c.id) return {};
      if (call?.state !== 'dialing' || call.pane !== c.pane_id) { leaving = c.id; return { leave: c.id }; }
      call = { id: c.id, pane: c.pane_id, spoken: c.spoken, state: 'ringing', since: now() };
      return {};
    },

    /** bot-ready. A daemon without calls says nothing more about them. */
    ready(knows) { if (!knows) { told = true; leaving = ''; unsure = false; } },
    /** The connection is gone: who listens is read anew on the next one. */
    lost() {
      told = false;
      if (call && call.state !== 'dialing') lostAt ||= now();
    },
    /** Another device took the voice. */
    replaced() { return call ? finish('replaced', ENDS.replaced) : {}; },

    /** A call message. What came of it: began (not asked for here), through (just
     * now), ended (why), agree (the sheet is to be shown), leave (end it again). */
    message(c) {
      if (c.state === 'agree') return { agree: { pane: c.pane_id, spoken: c.spoken } };
      const back = Boolean(leaving) || unsure;
      told = true;
      unsure = false;
      if (c.state === 'desk') {
        leaving = '';
        if (call?.state === 'dialing') return {}; // the state from before
        if (!call) {
          if (back) return { back };
          if (c.id && c.id !== over && c.text) end = { pane: c.pane_id, spoken: c.spoken, reason: c.reason, text: c.text }; // of a page before this one
          return {};
        }
        if (c.id) return finish(c.reason, c.text);
        return finish('restarted', ENDS.restarted);
      }
      if (c.id === leaving || c.pane_id === dropped) { leaving = c.id; return { leave: c.id }; }
      const was = call, here = was && (was.id === c.id || (was.state === 'dialing' && was.pane === c.pane_id));
      const state = c.state === 'ringing' ? 'ringing' : 'on';
      const through = state === 'on' && Boolean(here) && was.state !== 'on';
      // Clocks differ between devices: what began before these eyes counts from here.
      const since = here && was.state === state ? was.since : through || state === 'ringing' ? now() : Math.min(Date.parse(c.since) || now(), now());
      call = { id: c.id, pane: c.pane_id, spoken: c.spoken, state, since, interrupt: Boolean(c.can_interrupt) };
      end = null;
      leaving = '';
      if (!here) { front = false; hinted = ''; }
      if (!here || through || lostAt) spokeAt = now();
      lostAt = 0;
      return { began: !here, through };
    },

    /** Back to Sheepdog, or Cancel: the id to end, '' when the daemon knows none. */
    leave() {
      const id = call?.id || '';
      if (call?.state === 'dialing' && requested) dropped = call.pane;
      if (call) finish('back');
      leaving = id;
      return id;
    },
    /** It could not be ended, and the agent may speak on: whatever the daemon says next
     * is shown, and until then nothing is sent. */
    notEnded() { leaving = over = ''; told = false; unsure = true; },
    /** The end was read. */
    read() { end = null; },
    front(is) { front = is; },
    fronted: () => front,
    /** Somebody speaks, here or there. */
    spoke() { spokeAt = now(); },
    /** Once in a while: a call without a connection is over after 30 s. */
    tick() { return call && lostAt && now() - lostAt >= OFFLINE_MS ? finish('offline', ENDS.offline) : {}; },

    /** Its name in a sentence; a long one is "it". */
    it: () => ([...call.spoken].length > LONG_NAME ? 'it' : call.spoken),
    /** What the call shows now. asks: its own question is open. other: another
     * agent's card is opened over it. */
    view({ muted = false, speaking = false, deskSpeaks = false, asks = false, other = false } = {}) {
      const { spoken, state, since, interrupt } = call;
      const [it, It] = [...spoken].length > LONG_NAME ? ['it', 'It'] : [spoken, spoken];
      const deaf = `${It} can’t hear you`;
      if (state !== 'on' && !lostAt) return { s: 'ringing', word: '', row: '', hint: deskSpeaks ? 'Sheepdog finishes its sentence first.' : '', say: '', it };
      const s = lostAt ? 'recon' : front ? 'paused' : muted ? 'muted' : speaking ? 'speaking' : 'listening';
      const word = { recon: `Reconnecting… ${deaf}`, paused: `Paused. ${deaf}`, muted: `Muted. ${deaf}`, speaking: 'Speaking', listening: 'Listening to you' }[s];
      const row = { recon: 'Reconnecting…', paused: 'Paused', muted: 'Muted', speaking: 'Speaking', listening: 'Listening' }[s];
      const quiet = now() - spokeAt >= QUIET_MS;
      // Once in a call, as long as the agent speaks the first time.
      if (s === 'speaking' && !interrupt && !hinted) hinted = '…';
      if (hinted === '…' && !speaking) hinted = call.id;
      const hint = lostAt ? 'The call ends after 30 seconds.' : quiet && !speaking ? 'Ends in 1 minute if nobody speaks.' : hinted === '…' && s === 'speaking' ? 'It listens when it has finished speaking.' : '';
      // Out of the box an agent does not listen while it speaks.
      const hears = s === 'listening' || (s === 'speaking' && interrupt);
      const say = !asks || other ? '' : hears ? 'Say it, or tap' : s === 'speaking' ? `Tap, or say it when ${it} has finished` : `Tap. ${deaf}`;
      return { s, rings: speaking && !lostAt, word: asks && other ? `${It} asks you too` : word, row: asks && !lostAt ? (hears ? 'Say it, or tap' : 'Tap to answer') : row, time: clockOf(now() - since), hint, say, it, amber: asks };
    },
  };
}

/** "2:14", or "1:02:14" after an hour. */
export function clockOf(ms) {
  const s = Math.max(0, Math.floor(ms / 1000)), two = (n) => String(n).padStart(2, '0');
  return s < 3600 ? `${Math.floor(s / 60)}:${two(s % 60)}` : `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
}

/** Which question card shows during a call, and where: 'over' (another agent's,
 * opened over the call), 'page' (in front on the page it belongs to), 'own' (the
 * called agent's, part of the call) or 'list' (it only stands there). An opened
 * card belongs to one question: a new one never takes its place. Among the cards
 * are the decisions of projects (decisions.js), and others has the oldest first.
 * size: 'large', 'row' or 'panel'. page: whose questions the page in front shows.
 * deaf: the microphone is paused for it. */
export function cardInCall({ cards, pane, size, opened = '', picked = '', page = null, list = false }) {
  const mine = (c) => c.pending.pane_id === pane && !c.pending.factory;
  const others = cards.filter((c) => !mine(c)).sort((a, b) => age(a) - age(b)), own = cards.find(mine);
  const listed = others.filter((c) => !c.pending.project); // a project's decision has its row there
  const open = (c) => /^(open|sending)$/.test(c.phase);
  const at = (place, card) => ({ place, card, others, own, deaf: /^(over|page)$/.test(place) && open(card) });
  const over = size === 'large' && others.find((c) => c.pending.id === opened && c.phase !== 'answered');
  if (over) return at('over', over);
  const here = size !== 'large' && page && (others.find((c) => page(c) && c.pending.id === picked) || others.find(page));
  if (here) return at('page', here);
  if (own && size !== 'row') return at('own', own);
  if (size !== 'large' && list && listed.length) return at('list', listed.find((c) => c.pending.id === picked) || listed[0]);
  return at('', null);
}
const age = (c) => Date.parse(c.pending.created_at) || 8e15;

/** What a card of another agent says about the microphone. */
export const tapSays = (place, it) => (place === 'list' ? `Tap to answer. What you say goes to ${it}.` : `Tap to answer. ${it === 'it' ? 'It' : it} can’t hear you now.`);

/** "Shop tests needs you", "Shop tests and 1 more need you": the name can be cut,
 * the rest not. */
export function newsOf(cards) {
  const open = cards.filter((c) => c.phase === 'open');
  return open.length ? { id: open[0].pending.id, name: askerOf(open[0].pending), rest: open.length > 1 ? `and ${open.length - 1} more need you` : 'needs you' } : null;
}

/** The button of an end, by its reason. */
export const endButton = (reason) => ({ no_answer: 'Try again', failed: 'Try again', replaced: 'Use here' }[reason] || '');

/** The sheet before the first call. */
export const consentSheet = ({ name, program = PROGRAMS.agy, host }) => ({
  title: `Talk to ${name} directly?`,
  points: [
    ['mic', `Your microphone goes to ${program.maker}`, `Through your own ${program.name} account on ${host}, not to Sheepdog’s voice service.`],
    ['check', `${program.name} takes your approvals by voice`, 'If you say yes, it may run a command. Sheepdog does not check it.'],
    ['chat', 'Sheepdog does not record the call', `${program.name} keeps it in its own chat.`],
    ['plus', 'New agents can take calls', 'Agents that run already cannot. On a Mac, new ones no longer use the Mac’s own microphone.'],
  ],
  foot: 'You can switch this off in Settings.',
  yes: ['agree', 'Agree'], no: 'Not now', learn: true,
});

/** The sheet of a call that cannot begin. The daemon's sentence stays as it is;
 * the reason only chooses the title and the buttons. agreed: right after Agree. */
export function refusalSheet(reason, text, { name, agreed = false }) {
  const ok = { title: '', text, yes: null, no: 'OK' };
  switch (reason) {
    case 'no_line':
      return agreed ? { title: 'Calls are on. Start a new agent to talk.', text: `${name} was started before, so it can’t take calls. It goes on working as it is.`, yes: ['new', 'New agent'], no: 'Later' }
        : { title: `${name} can’t take calls`, text, yes: ['new', 'New agent'], no: 'Not now' };
    case 'other_computer': return { ...ok, title: `${name} is on another computer` };
    case 'question_open': return { title: `${name} needs an answer first`, text, yes: ['question', 'Show the question'], no: 'Not now' };
    case 'no_voice': return { title: 'The voice is on another device', text: 'Use it here?', yes: ['here', 'Use here'], no: 'Not now' };
    default: return ok;
  }
}
