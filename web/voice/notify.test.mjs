import test from 'node:test';
import assert from 'node:assert/strict';
import { createNotify, targetOf } from './notify.js';

const event = (payload = {}, pane_id = 'w1:p2') => ({ type: 'push.notice', pane_id, payload: { id: 'n1', kind: 'approval', title: 'auth', text: 'auth asks to push.', pending_id: 'q1', ...payload } });
const question = { id: 'q1', kind: 'answer_prompt', options: [{ index: 1, label: 'Yes' }] };

// The module on a stand-in browser. answer: what the user says to the browser's question.
function browser(t, { permission = 'default', answer = 'granted', ua = 'X11; Linux', secure = true, stored = {} } = {}) {
  const page = { asked: 0, shown: [], went: [], focus: false, stored, state: { appState: { questions: [question] } }, refresh: async () => {} };
  class Notification {
    static permission = permission;
    static async requestPermission() { page.asked++; return Notification.permission = answer; }
    constructor(title, o) { Object.assign(this, o, { title }); page.shown.push(this); }
    close() { this.closed = true; }
  }
  const stand = { Notification, window: { isSecureContext: secure, Notification, focus() { page.front = true; } }, document: { get hidden() { return !page.focus; }, hasFocus: () => page.focus }, navigator: { userAgent: ua, maxTouchPoints: 0 },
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
  page.refresh = async () => { page.state.appState = { questions: [] }; };
  await page.notify.hear(event());
  assert.equal(page.shown.length, 0);
  await page.notify.hear(event({ pending_id: '', kind: 'blocked' })); // no card: nothing to compare with
  page.refresh = async () => { page.state.offline = true; }; // it cannot be known
  await page.notify.hear(event());
  assert.equal(page.shown.length, 2);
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
