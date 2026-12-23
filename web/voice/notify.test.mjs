import test from 'node:test';
import assert from 'node:assert/strict';
import { createNotify, targetOf } from './notify.js';

const event = (payload = {}, pane_id = 'w1:p2', ts = Date.now()) => ({ type: 'push.notice', ts: new Date(ts).toISOString(), pane_id, payload: { id: 'n1', kind: 'approval', title: 'auth', text: 'auth asks to push.', pending_id: 'q1', ...payload } });
const question = { id: 'q1', kind: 'answer_prompt', options: [{ index: 1, label: 'Yes' }] };

// The browser's locks, which its tabs share.
function lockManager() {
  const held = new Set();
  return {
    async request(name, _, f) { const l = { name }; held.add(l); await f(l); held.delete(l); },
    query: async () => ({ held: [...held] }),
  };
}

// The module on a stand-in browser. answer: what the user says to the browser's question.
// ahead: how far its clock is before the computer's.
function browser(t, { permission = 'default', answer = 'granted', ua = 'X11; Linux', secure = true, stored = {}, focus = false, locks = lockManager(), ahead = 0 } = {}) {
  const page = { asked: 0, shown: [], went: [], on: {}, focus, stored, locks, state: { appState: { questions: [question] } }, refresh: async () => { page.state.seenAt = Date.now(); page.state.appState.now = new Date(Date.now() - ahead).toISOString(); } };
  const addEventListener = (type, f) => { page.on[type] = f; };
  class Notification {
    static permission = permission;
    static async requestPermission() { page.asked++; return Notification.permission = answer; }
    constructor(title, o) { Object.assign(this, o, { title }); page.shown.push(this); }
    close() { this.closed = true; }
  }
  const stand = { Notification, window: { isSecureContext: secure, Notification, addEventListener, focus() { page.front = true; } }, document: { addEventListener, get hidden() { return !page.focus && !page.beside; }, hasFocus: () => page.focus }, navigator: { userAgent: ua, maxTouchPoints: 0, locks },
    localStorage: { getItem: (k) => stored[k], setItem: (k, v) => { stored[k] = v; } } };
  for (const [k, value] of Object.entries(stand)) {
    const was = Object.getOwnPropertyDescriptor(globalThis, k);
    Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
    t.after(() => (was ? Object.defineProperty(globalThis, k, was) : delete globalThis[k]));
  }
  page.Notification = Notification;
  page.notify = createNotify({ state: page.state, refresh: () => page.refresh(), go: (to) => page.went.push(to) });
  return page;
}

test('the browser is asked only after a press, and the choice outlives a reload', async (t) => {
  const page = browser(t);
  await page.notify.hear(event());
  assert.deepEqual([page.asked, page.shown.length, page.notify.view().act], [0, 0, 'on']);
  await page.notify.turn(true);
  assert.deepEqual([page.asked, page.notify.view().act], [1, 'off']);
  const again = browser(t, { permission: 'granted', stored: page.stored });
  await again.notify.hear(event());
  assert.equal(again.shown.length, 1);
  await again.notify.turn(false);
  await again.notify.hear(event());
  assert.equal(again.shown.length, 1);
});

test('a refusal, a question that was closed, a phone and plain http each say what to do', async (t) => {
  let page = browser(t, { answer: 'denied' });
  await page.notify.turn(true);
  assert.match(page.notify.view().text, /blocks them.*Allow/);
  page.Notification.permission = 'granted'; // allowed beside the address: no second press
  assert.equal(page.notify.view().act, 'off');
  assert.match(browser(t, { permission: 'denied', ua: 'Version/26.0 Safari/605.1.15' }).notify.view().text, /Safari's Settings, under Websites/);
  assert.match(browser(t, { permission: 'denied', ua: 'Chrome/140.0 Safari/537.36' }).notify.view().text, /beside the address/);
  page = browser(t, { answer: 'default' });
  await page.notify.turn(true);
  assert.match(page.notify.view().text, /got no answer/);
  assert.equal(page.notify.view().act, 'on');
  assert.match(browser(t, { secure: false, permission: 'denied' }).notify.view().text, /https/);
  assert.match(browser(t, { ua: 'iPhone' }).notify.view().text, /Sheepdog app/);
  const android = browser(t, { ua: 'Linux; Android 16' }).notify.view();
  assert.equal(android.act, undefined);
  assert.doesNotMatch(android.text, /Sheepdog app/);
});

test('nothing pops up over the page in front, nor for a question answered meanwhile', async (t) => {
  const page = browser(t, { permission: 'granted', stored: { 'sheepdog.notify': '1' } });
  page.focus = true;
  await page.notify.hear(event());
  assert.equal(page.shown.length, 0);
  page.focus = false;
  page.refresh = async () => { page.state.seenAt = Date.now(); page.state.appState = { questions: [], now: new Date().toISOString() }; };
  await page.notify.hear(event());
  assert.equal(page.shown.length, 0);
  await page.notify.hear(event({ pending_id: '', kind: 'blocked' })); // no card: nothing to compare with
  page.state.seenAt = Date.now() - 1000;
  page.refresh = async () => {}; // the computer answered with an error: it cannot be known
  await page.notify.hear(event());
  assert.equal(page.shown.length, 2);
  page.beside = true; // in sight, but the user works in another app
  await page.notify.hear(event());
  assert.equal(page.shown.length, 3);
});

test('of two tabs none pops up while the other is in front, both name the notice alike, and off is off in both', async (t) => {
  const one = browser(t, { permission: 'granted', stored: { 'sheepdog.notify': '1' }, focus: true });
  const two = browser(t, { permission: 'granted', stored: one.stored, locks: one.locks });
  await two.notify.hear(event());
  assert.equal(two.shown.length, 0);
  one.focus = false;
  one.on.blur(); // to another app
  await two.notify.hear(event());
  await one.notify.hear(event());
  assert.deepEqual(two.shown.map((n) => n.tag), ['n1', 'n1']); // both tabs' are in the browser made last; it shows one for a tag
  await one.notify.turn(false);
  await two.notify.hear(event());
  assert.equal(two.shown.length, 2);
});

test('after a sleep an old finish is no news, and a question that is still open is', async (t) => {
  const page = browser(t, { permission: 'granted', stored: { 'sheepdog.notify': '1' } });
  const hour = Date.now() - 3600_000, finish = { kind: 'done', pending_id: '' };
  await page.notify.hear(event(finish, 'w1:p2', hour));
  assert.equal(page.shown.length, 0);
  await page.notify.hear(event(finish));
  await page.notify.hear(event({}, 'w1:p2', hour));
  assert.deepEqual(page.shown.map((n) => n.body), ['auth asks to push.', 'auth asks to push.']);
  for (const kind of ['blocked', 'device_paired', 'assistant_connected']) await page.notify.hear(event({ kind, pending_id: '', needs_you: true }, 'w1:p2', hour));
  assert.equal(page.shown.length, 5);
});

test('a browser clock that is ahead hides no finish', async (t) => {
  const page = browser(t, { permission: 'granted', stored: { 'sheepdog.notify': '1' }, ahead: 600_000 });
  await page.notify.hear(event({ kind: 'done', pending_id: '' }, 'w1:p2', Date.now() - 600_000)); // now, on the computer
  assert.equal(page.shown.length, 1);
});

test('a browser that refuses its locks, or a missed blur, silences nothing', async (t) => {
  const on = { permission: 'granted', stored: { 'sheepdog.notify': '1' } };
  const refused = browser(t, { ...on, locks: { request: async () => {}, query: () => Promise.reject(new Error('refused')) } });
  await refused.notify.hear(event());
  assert.equal(refused.shown.length, 1);
  const page = browser(t, { ...on, focus: true });
  page.focus = false; // and no event says so
  await page.notify.hear(event());
  assert.equal(page.shown.length, 1);
});

test('a click brings the page to the front, at the agent, the project or the devices', async (t) => {
  const page = browser(t, { permission: 'granted', stored: { 'sheepdog.notify': '1' } });
  await page.notify.hear(event());
  page.shown[0].onclick();
  assert.deepEqual([page.front, page.shown[0].closed, page.went], [true, true, ['agent/w1%3Ap2']]);
  assert.equal(targetOf(event({}, 'factory:shop')), 'factory/shop');
  assert.equal(targetOf(event({ kind: 'device_paired' }, undefined)), 'settings');
  assert.equal(targetOf({ payload: { kind: 'assistant_connected' } }), 'now');
});
