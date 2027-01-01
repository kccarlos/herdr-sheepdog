// The rules of a voice call (dev/design/0027-voice-transfer.md), with the
// daemon's own samples.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { cardInCall, clockOf, consentSheet, createCall, endButton, FEATURE, letterOf, newsOf, refusalSheet, tapSays } from './call.js';
import { GONE_MS, holdCall, seeCall } from './calltabs.js';
import { createDecisions } from './decisions.js';
import { clientReady } from './handshake.js';
import { PLAYBACK_POLICY } from './audio-util.js';

const read = (name) => JSON.parse(readFileSync(new URL(`../../internal/voicecall/testdata/voicecall/${name}.json`, import.meta.url), 'utf8'));
const messages = Object.fromEntries(read('messages').map((m) => [m.name, m.message.call || m.message]));
const { ringing, on, 'no call before': desk, 'the client was away': waiting } = messages;
const PANE = 'w3:p6';

/** A page whose clock the test turns, connected and with the desk's state read. */
function page() {
  let t = Date.parse('2027-01-02T09:02:00Z');
  const call = createCall({ now: () => t });
  call.ready(true);
  call.message(desk);
  return { call, later: (ms) => { t += ms; } };
}
function onCall() {
  const p = page();
  p.call.dial(PANE, 'blog');
  p.call.accepted(ringing);
  p.call.message(ringing);
  p.call.message(on);
  return p;
}

// Catches: words for Sheepdog, or for nobody, that reach an agent: sound goes out
// only once the agent answered, and again only once the front desk is back.
test('the microphone is heard at the desk and on the call, and at no moment between', () => {
  const { call } = page();
  const heard = [];
  const step = (what, fn) => { fn?.(); heard.push(`${what} ${call.hears()}`); };
  step('desk');
  step('dialing', () => call.dial(PANE, 'blog'));
  step('an old state', () => call.message(desk));
  step('ringing', () => call.message(ringing));
  step('on', () => call.message(on));
  step('back', () => assert.equal(call.leave(), on.id));
  step('its last state', () => assert.deepEqual(call.message(on), { leave: on.id }));
  step('the desk again', () => call.message(messages['ended: back']));
  assert.deepEqual(heard, ['desk true', 'dialing false', 'an old state false', 'ringing false', 'on true', 'back false', 'its last state false', 'the desk again true']);
});

// Catches: "yes" for the question on the screen said into the call with another agent.
test("another agent's question in front pauses the microphone, and only that", () => {
  const { call } = onCall();
  call.front(true);
  assert.deepEqual([call.hears(), call.paused(), call.live()], [false, true, true]);
  assert.equal(call.view().word, 'Paused. blog can’t hear you');
  assert.equal(call.view({ muted: true }).s, 'paused');
  call.front(false);
  assert.equal(call.hears(), true);
  // The person's own mute is not part of the pause: it is there again afterwards.
  assert.equal(call.view({ muted: true }).word, 'Muted. blog can’t hear you');
  assert.equal(call.view({ muted: false }).word, 'Listening to you');
});

// Catches: a page that reconnects and talks on to an agent that hung up meanwhile.
test('after a reconnect nothing goes out before the state was read', () => {
  const { call, later } = onCall();
  call.lost();
  assert.deepEqual([call.hears(), call.view().word, call.view().hint], [false, 'Reconnecting… blog can’t hear you', 'The call ends after 30 seconds.']);
  later(10_000);
  call.ready(true);
  assert.equal(call.hears(), false);
  call.message(on);
  assert.deepEqual([call.hears(), call.view().time], [true, '0:10']);
  call.lost();
  call.ready(true);
  call.message(messages['ended: hung_up']);
  assert.deepEqual([call.live(), call.end.text, call.hears()], [false, 'The blog agent hung up.', true]);
});

test('a call without a connection is over after 30 s, and one that a killed daemon forgot at once', () => {
  let { call, later } = onCall();
  call.lost();
  later(29_999);
  assert.deepEqual(call.tick(), {});
  later(1);
  assert.deepEqual([call.tick().ended, call.end.text], ['offline', messages['ended: offline'].text]);
  ({ call } = onCall());
  call.lost();
  call.ready(true);
  assert.equal(call.message(desk).ended, 'restarted');
  assert.equal(call.end.text, messages['ended: restarted'].text);
});

test('every end of the contract shows its own sentence, Back none', () => {
  const texts = read('messages').filter((m) => m.name.startsWith('ended')).map((m) => {
    const { call } = onCall();
    assert.equal(call.message(m.message.call).ended, m.message.call.reason);
    assert.equal(call.live(), false);
    return [call.end?.text, m.message.call.text];
  });
  assert.ok(texts.length >= 11);
  for (const [shown, sent] of texts) assert.equal(shown, sent);
  // "replaced" has no sentence of the daemon's: the closed socket says it.
  const { call } = onCall();
  call.replaced();
  assert.deepEqual([call.end.text, endButton(call.end.reason)], ['The voice is on another device now.', 'Use here']);
  assert.deepEqual(['no_answer', 'failed', 'hung_up', 'idle'].map(endButton), ['Try again', 'Try again', '', '']);
});

test('an end from before this page was opened is shown once', () => {
  const { call } = page();
  call.message(messages['ended: idle']);
  assert.equal(call.end.text, messages['ended: idle'].text);
  call.read();
  assert.equal(call.end, null);
});

// Catches: Cancel while the request is on its way, and a call that rings all the same.
test('a call that was cancelled before the daemon answered is ended, whichever answer comes first', () => {
  for (const first of ['message', 'accepted']) {
    const { call } = page();
    call.dial(PANE, 'blog');
    call.request();
    assert.equal(call.leave(), '');
    assert.deepEqual(call[first](ringing), { leave: ringing.id });
    assert.deepEqual([call.live(), call.hears()], [false, false]);
    call.message(messages['ended: back']);
    assert.deepEqual([call.hears(), call.end], [true, null]);
  }
  // And an answer that comes after the end brings nothing back.
  const { call } = page();
  call.dial(PANE, 'blog');
  call.message(ringing);
  call.message(messages['ended: no_answer']);
  assert.deepEqual(call.accepted(ringing), {});
  assert.deepEqual([call.live(), call.hears()], [false, true]);
});

test('a call that moves here begins here, with its own time, and a wish by voice shows the sheet', () => {
  const { call, later } = page();
  later(134_000);
  assert.deepEqual(call.message(waiting), { began: true, through: false });
  assert.deepEqual([call.view().time, call.view().s], ['2:14', 'listening']);
  const other = page().call;
  assert.deepEqual(other.message(messages['asked by voice before the agreement']), { agree: { pane: PANE, spoken: 'blog' } });
  assert.deepEqual([other.live(), other.hears()], [false, true]);
});

test('the words of the call, by who speaks and who asks', () => {
  const { call, later } = onCall();
  const says = (o) => { const v = call.view(o); return [v.word, v.say, v.row]; };
  assert.deepEqual(says({ speaking: true }), ['Speaking', '', 'Speaking']);
  assert.deepEqual(says({ muted: true, speaking: true })[0], 'Muted. blog can’t hear you');
  assert.ok(call.view({ muted: true, speaking: true }).rings);
  assert.deepEqual(says({ asks: true }), ['Listening to you', 'Say it, or tap', 'Say it, or tap']);
  // Catches: "say it" to an agent that does not listen yet.
  assert.deepEqual(says({ asks: true, speaking: true }), ['Speaking', 'Tap, or say it when blog has finished', 'Tap to answer']);
  const open = page().call;
  open.message(messages['on, can interrupt']);
  assert.equal(open.view({ asks: true, speaking: true }).row, 'Say it, or tap');
  assert.deepEqual(says({ asks: true, muted: true }), ['Muted. blog can’t hear you', 'Tap. blog can’t hear you', 'Tap to answer']);
  assert.deepEqual(says({ asks: true, other: true }).slice(0, 2), ['blog asks you too', '']);
  later(9 * 60_000);
  assert.equal(call.view().hint, 'Ends in 1 minute if nobody speaks.');
  call.spoke();
  assert.equal(call.view().hint, '');
  const long = page().call;
  long.message({ ...on, spoken: 'Invoice import for the shop' });
  assert.equal(long.view({ muted: true }).word, 'Muted. It can’t hear you');
});

test('the hint about interrupting shows the first time the agent speaks, and never when it can be interrupted', () => {
  const { call } = onCall(), HINT = 'It listens when it has finished speaking.';
  const hints = [true, true, false, true].map((speaking) => call.view({ speaking }).hint);
  assert.deepEqual(hints, [HINT, HINT, '', '']);
  const duplex = page().call;
  duplex.message(messages['on, can interrupt']);
  assert.equal(duplex.view({ speaking: true }).hint, '');
});

const q = (id, pane, agent, phase = 'open') => ({ phase, pending: { id, pane_id: pane, agent, options: [{ index: 1, label: 'Yes' }] } });
const shop = q('q1', 'w1:p1', 'Shop tests'), pay = q('q2', 'w2:p1', 'payments'), blog = q('q3', PANE, 'blog');
const where = (o) => { const r = cardInCall({ cards: [shop, pay, blog], pane: PANE, size: 'row', ...o }); return [r.place, r.card?.pending.id, r.deaf]; };

// Catches: a card that changes under the finger, and a question in front without a pause.
test('which card shows in a call, and whether it pauses the microphone', () => {
  assert.deepEqual(where({ size: 'large' }), ['own', 'q3', false]);
  assert.deepEqual(where({ size: 'large', opened: 'q2' }), ['over', 'q2', true]);
  assert.deepEqual(where({ size: 'large', opened: 'gone' }), ['own', 'q3', false]);
  assert.deepEqual(where({ list: true }), ['list', 'q1', false]);
  const ofShop = (c) => c.pending.pane_id === 'w1:p1', ofBlog = (c) => c.pending.pane_id === PANE;
  for (const size of ['row', 'panel']) assert.deepEqual(where({ size, page: ofShop }), ['page', 'q1', true]);
  assert.deepEqual(where({ size: 'large', page: ofShop }), ['own', 'q3', false], 'the large call covers the page');
  assert.deepEqual(where({ page: ofBlog }), ['', undefined, false], 'the row itself says that it asks');
  assert.deepEqual(where({ size: 'panel', page: ofBlog }), ['own', 'q3', false]);
  assert.deepEqual(where({}), ['', undefined, false]);
  // Answered: the opened card closes, and the microphone is open again.
  const done = { ...pay, phase: 'answered' };
  assert.deepEqual(where({ cards: [shop, done], size: 'large', opened: 'q2' }), ['', undefined, false]);
  assert.deepEqual(where({ cards: [{ ...shop, phase: 'answered' }], page: ofShop }), ['page', 'q1', false]);
});

test('the line about the others, and what a card says of the microphone', () => {
  assert.deepEqual(newsOf([shop]), { id: 'q1', name: 'Shop tests', rest: 'needs you' });
  assert.equal(newsOf([shop, pay]).rest, 'and 1 more need you');
  assert.equal(newsOf([{ ...shop, phase: 'answered' }]), null);
  assert.equal(tapSays('over', 'blog'), 'Tap to answer. blog can’t hear you now.');
  assert.equal(tapSays('page', 'it'), 'Tap to answer. It can’t hear you now.');
  assert.equal(tapSays('list', 'blog'), 'Tap to answer. What you say goes to blog.');
});

test('a refusal keeps the sentence of the daemon, also one this page does not know', () => {
  for (const { body } of read('refusals').filter((r) => !['agree_first', 'no_voice'].includes(r.body.reason))) {
    assert.equal(refusalSheet(body.reason, body.error, { name: 'blog' }).text, body.error);
  }
  assert.deepEqual(refusalSheet('something_new', 'Not today.', { name: 'blog' }), { title: '', text: 'Not today.', yes: null, no: 'OK' });
  // The button that is dimmed shows the same words, with the button that helps.
  for (const { call } of read('offers').filter((o) => o.call?.can === false)) {
    const sheet = refusalSheet(call.reason, call.why, { name: 'blog' });
    assert.deepEqual([sheet.text, sheet.yes?.[0]], [call.why, { no_line: 'new', question_open: 'question' }[call.reason]]);
  }
  assert.match(refusalSheet('no_line', 'x', { name: 'blog', agreed: true }).title, /^Calls are on\./);
  assert.match(consentSheet({ name: 'blog', host: 'Work Mac' }).points[0].join(), /Google.*Antigravity account on Work Mac/);
});

test('the page says that it knows calls in the words of the contract, and its buffer is the contract’s', () => {
  assert.deepEqual(clientReady([FEATURE]).features, messages['a client that knows calls'].features);
  assert.equal('features' in clientReady(), false);
  const go = readFileSync(new URL('../../internal/voicecall/types.go', import.meta.url), 'utf8');
  const ms = (name) => Number(go.match(new RegExp(name + '\\s*= (\\d+) \\* time.Millisecond'))[1]);
  assert.deepEqual({ ...PLAYBACK_POLICY.call }, { startMs: ms('PlaybackStart'), capMs: ms('PlaybackCap') });
});

test('a time and a letter', () => {
  assert.deepEqual([0, 134_000, 3_734_000, -5].map(clockOf), ['0:00', '2:14', '1:02:14', '0:00']);
  assert.deepEqual(['blog', ' 家庭相册', '', '👩‍🚀 x'].map(letterOf).slice(0, 3), ['B', '家', '?']);
});

// Catches: a decision that stands behind a younger question, that the called lead seems to hear, or that is asked again after its answer.
test("a project's decision waits in line with the agents' questions, and pauses the microphone once it is opened", async () => {
  const sent = [], answers = [{ error: 'Sheepdog does not answer.', lost: true }, { runs: [] }];
  const decisions = createDecisions({ act: async (...a) => { sent.push(a); return answers.shift(); }, refresh() {}, changed() {}, tell() {} });
  const d = { n: 1, at: '2027-01-02T10:07:00Z', text: 'Keep the blog?', options: ['Keep', 'Drop'] };
  const project = { id: 'p3k9', name: 'Garden site', lead: { pane_id: PANE }, open_decision: d };
  const app = { projects: [project, { id: 'p2', name: 'Done', open_decision: { ...d, answer: 'Keep' } }, { id: 'p4', name: 'Rests' }] };
  const at = (c, created_at) => ({ ...c, pending: { ...c.pending, created_at } });
  const cards = [at(shop, '2027-01-02T10:08:00Z'), at(pay, '2027-01-02T10:06:00Z'), ...decisions.cards(app)];
  const ID = 'decision:p3k9/1', r = cardInCall({ cards, pane: PANE, size: 'large', opened: ID });
  assert.deepEqual([r.place, r.card.pending.id, r.deaf, r.own], ['over', ID, true, undefined]);
  assert.deepEqual(r.others.map((c) => c.pending.agent), ['payments', 'Garden site', 'Shop tests']);
  assert.deepEqual(newsOf(decisions.cards(app)), { id: ID, name: 'Garden site', rest: 'needs you' });
  assert.equal(cardInCall({ cards: decisions.cards(app), pane: PANE, size: 'row', list: true }).place, '', 'it has its row in the list');
  // An answer that got no reply goes again with the same key, and counts once.
  await decisions.answer(r.card.pending, 2);
  assert.match(decisions.cards(app)[0].error, /^Not taken: .* Try again\.$/);
  await decisions.answer(r.card.pending, 2);
  assert.deepEqual(sent.map(([path, body]) => [path, body]), Array(2).fill(['/api/projects/p3k9/decisions/1', { option: 1 }]));
  assert.equal(sent[0][2], sent[1][2]);
  assert.deepEqual(decisions.cards(app), []);
});

/** A channel between tabs, whose clock the test turns. */
function tabsOf() {
  const all = [];
  class Channel { constructor() { all.push(this); } postMessage(data) { for (const c of all) if (c !== this) c.onmessage?.({ data: structuredClone(data) }); } }
  let t = 1000;
  return { Channel, now: () => t, later: (ms) => { t += ms; } };
}

// Catches: an open microphone while another tab shows somebody else's question, and one that stays shut when that tab is gone.
test('a page in another tab shows the call, presses its buttons, and pauses it while it asks', () => {
  const { Channel, now, later } = tabsOf(), pressed = [], shown = [];
  let call = null, asks = false, hidden = false;
  const here = holdCall({ Channel, now, news: () => call, press: (...a) => pressed.push(a), changed() {} });
  const there = seeCall({ Channel, now, asks: () => asks, hidden: () => hidden, paint: (c, ended) => shown.push(c ? c.s : ended) });
  there.press('back');
  assert.deepEqual(pressed, [], 'there is no call');
  call = { s: 'listening' };
  here.tell();
  there.press('mute');
  assert.deepEqual([shown.at(-1), pressed, here.asked()], ['listening', [['mute', undefined]], false]);
  asks = true;
  there.tick();
  assert.equal(here.asked(), true);
  for (let i = 0; i < 9; i++) { later(1000); there.tick(); }
  assert.equal(here.asked(), true, 'it goes on for as long as the question is in front');
  hidden = true;
  there.look();
  assert.equal(here.asked(), false, 'another tab is in front');
  hidden = false;
  there.look();
  assert.equal(here.asked(), true);
  later(GONE_MS + 1);
  assert.equal(here.asked(), false, 'that tab was closed without a word');
  there.tick();
  call = null;
  here.ended('The blog agent hung up.');
  assert.equal(shown.at(-1), 'The blog agent hung up.');
});

test('a tab shows no call whose own tab is gone', () => {
  const { Channel, now, later } = tabsOf(), shown = [];
  const here = holdCall({ Channel, now, news: () => ({ s: 'listening' }), press() {}, changed() {} });
  const there = seeCall({ Channel, now, asks: () => false, hidden: () => false, paint: (c) => shown.push(c && c.s) });
  // Back after an hour behind: not gone before it could answer.
  later(3_600_000);
  there.tick();
  assert.equal(shown.at(-1), 'listening');
  here.tell = null;
  Channel.prototype.postMessage = () => {};
  for (let i = 0; i < 5; i++) { later(1000); there.tick(); }
  assert.equal(shown.at(-1), null);
});

// Catches: a Cancel before the request went out, after which every later call to that agent ended at once.
test('a call that was cancelled while the voice connected does not end the next one', () => {
  const { call } = page();
  call.dial(PANE, 'blog');
  assert.equal(call.leave(), '');
  assert.equal(call.hears(), true);
  assert.deepEqual(call.message({ ...on, id: 'c2' }), { began: true, through: false });
  assert.equal(call.live(), true);
});
