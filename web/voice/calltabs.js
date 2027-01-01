// The call of this browser, for its other tabs: the projects page is a document
// of its own and cannot hold a call, so it shows the one this tab holds, and its
// buttons press the ones here. Nothing but words and presses goes between them;
// the sound stays where the call is.

const CHANNEL = 'sheepdog.call';
/** The name of the tab that holds the call, so that another one can bring it to the front. */
export const CALL_TAB = 'sheepdog-call';
const BEAT_MS = 1000; // a tab in front says so this often
export const GONE_MS = 3500; // without a word for so long, a tab is gone

/** The tab with the call. news(): what the others show now, null without a call.
 * press(what, id): a button there. changed(): another tab began or ceased to ask. */
export function holdCall({ Channel = window.BroadcastChannel, news, press, changed, now = Date.now }) {
  const channel = Channel ? new Channel(CHANNEL) : null;
  const asks = new Map(); // by tab: when it last said that it has a question in front
  let last = 'null';
  const say = () => channel?.postMessage({ call: news() });
  if (channel) {
    channel.onmessage = ({ data }) => {
      if (data.press) return void (news() && press(data.press, data.id));
      if (!data.tab) return;
      const was = asks.size;
      if (data.asks) asks.set(data.tab, now()); else asks.delete(data.tab);
      if (asks.size !== was) changed();
      // Answered here and not by the clock: a browser slows the clock of a tab behind.
      if (!data.bye && news()) say();
    };
  }
  return {
    /** What the others show has changed, or not. */
    tell() {
      if (!channel) return;
      const is = JSON.stringify(news());
      if (is !== last) { last = is; say(); }
    },
    /** How the call ended, for the tab where the person is. */
    ended(text) { last = 'null'; asks.clear(); channel?.postMessage({ call: null, ended: text || '' }); },
    /** Another tab is in front with a question of somebody who is not in the call. */
    asked() {
      for (const [tab, at] of asks) if (now() - at > GONE_MS) asks.delete(tab);
      return asks.size > 0;
    },
  };
}

/** A tab that shows the call of another one. asks(call): a question of somebody
 * who is not in the call is in front here. paint(call, ended): call is null without one. */
export function seeCall({ Channel = window.BroadcastChannel, asks, paint, hidden = () => document.hidden, now = Date.now }) {
  const channel = Channel ? new Channel(CHANNEL) : null;
  const tab = Math.random().toString(36).slice(2);
  let call = null, said = false, saidAt = 0;
  let waitsSince = 0; // for a word of the tab with the call
  const inFront = () => Boolean(call) && !hidden() && asks(call);
  function say(more) {
    said = inFront();
    saidAt = now();
    waitsSince ||= saidAt;
    channel?.postMessage({ tab, asks: said, ...more });
  }
  if (channel) {
    channel.onmessage = ({ data }) => {
      if (!('call' in data)) return; // of a tab like this one
      waitsSince = 0;
      if (!call && !data.call && data.ended === undefined) return;
      call = data.call;
      paint(call, data.ended);
      if (said !== inFront()) say();
    };
    say();
  }
  return {
    press: (what, id) => channel?.postMessage({ press: what, id }),
    /** Often, and when something here changed. */
    tick() {
      if (!call) return;
      if (!hidden() && waitsSince && now() - waitsSince > GONE_MS) { call = null; paint(null); return; }
      if (said !== inFront() || (!hidden() && now() - saidAt >= BEAT_MS)) say();
    },
    /** This tab came to the front, or went away. */
    look: () => say(),
    bye: () => channel?.postMessage({ tab, asks: false, bye: true }),
  };
}
