// The Settings screen of the app: the voice, the orchestrator, what Sheepdog
// tells you, notifications, spaces, the update and this browser. Keys and other devices are on
// /setup, which only the computer itself opens.

import { esc } from '../static/markdown.js';
import { bannerModel, startUpdate } from '../static/update-banner.js';
import { h2, icon, put } from './screens.js';
import { SETTLE_MS } from './ui.js';
import { createUsage } from './usage.js';

const $ = (id) => document.getElementById(id);
const READ_MS = 30000; // a model list comes from its maker
const CHANGE_MS = 60000; // the voice must say a sentence first

// The computer's own words for these are for its log.
const VOICE_WHY = { 409: 'the voice is connecting. Try again in a moment.', 502: 'this voice did not speak when Sheepdog tried it. The one you had stays. Pick another.' };

const LEVELS = { quiet: 'Quiet: only what needs you', normal: 'Normal: also agents you used lately', chatty: 'Chatty: every agent that finishes' };
const WAYS = { on: 'On', hour: 'Mute for 1 hour', morning: 'Mute until tomorrow morning', off: 'Mute until I turn them back on' };

/** When a mute ends that starts now: undefined is never. */
export function muteEnd(way, now = new Date()) {
  const end = new Date(now);
  if (way === 'hour') end.setTime(now.getTime() + 3600000);
  else if (way === 'morning') { // the next 8 o'clock on this clock
    end.setHours(8, 0, 0, 0);
    if (end <= now) end.setDate(end.getDate() + 1);
  } else return undefined;
  return end.toISOString();
}

const AWAKE = 'Keep the computer awake while agents work';

const option = (value, text, picked) => `<option value="${esc(value)}"${value === picked ? ' selected' : ''}>${esc(text)}</option>`;
const pick = (provider, model) => JSON.stringify([provider, model]);
const when = (iso) => new Date(iso).toLocaleString(undefined, { weekday: 'short', hour: 'numeric', minute: '2-digit' });

/** Every provider's models in one list; one that cannot run says why. */
function modelOptions(providers, now, picked) {
  return providers.map((p) => {
    const models = p.available && p.id === now.provider && now.model && !p.models.some((m) => m.id === now.model) ? [{ id: now.model }, ...p.models] : p.models;
    const rows = p.available && models.length ? models.map((m) => option(pick(p.id, m.id), (m.name || m.id) + (m.default ? ' (default)' : ''), picked)).join('') : `<option disabled>${esc((!p.available && p.reason) || (p.trouble ? 'The list could not be fetched' : 'No models found'))}</option>`;
    return `<optgroup label="${esc(p.label + (p.billing === 'per_minute' ? ', billed per minute' : ''))}">${rows}</optgroup>`;
  }).join('');
}

/** The models are there, but their maker did not answer just now. */
const old = (providers) => providers.filter((p) => p.available && p.trouble && p.models.length).map((p) => `The list of ${p.label} could not be fetched now. It may be old.`);
const lines = (texts) => texts.filter(Boolean).map(esc).join('<br>');

/** The switch of the voice calls to agents; nothing on a computer without them. It
 * names a device only when it is this one: the daemon tells no other names here. */
function callsPart({ awake, me }, want, line) {
  const now = awake?.voice_calls;
  if (!now) return '';
  const on = want.calls ?? now.on;
  const at = now.on && now.at ? new Date(now.at).toLocaleDateString(undefined, { day: 'numeric', month: 'long' }) : '';
  return `<div class="switch"><div class="grow"><p id="calls-name">Voice calls</p>${at ? `<p class="mu sm">Agreed ${me?.id && me.id === now.device ? 'in this browser' : 'on another device'}, ${esc(at)}</p>` : ''}</div>`
    + `<button role="switch" aria-checked="${Boolean(on)}" aria-labelledby="calls-name" aria-describedby="calls-about" data-act="calls"${want.calls !== undefined ? ' disabled' : ''}><i></i></button></div>${line('calls')}`
    + '<p id="calls-about" class="mu sm">You talk to an agent’s own voice, such as Antigravity’s. Your microphone then goes to its maker. Switching it off ends a call that is on.</p>';
}

/** The page. data: what each part read, {failed} when it could not.
 * want: a choice on its way. said: how the last one ended. */
export function settingsPage({ data, want = {}, said = {}, app, host, local = false, asking = false, alerts, usage = false }) {
  const line = (key) => (want[key] !== undefined ? '<p class="mu sm">Changing</p>' : said[key] ? `<p class="bad sm">${esc(said[key])}</p>` : '');
  const select = (key, label, options, note = '') => `<label class="set"><span${key.startsWith('space') ? '' : ' class="sr"'}>${esc(label)}</span><select data-set="${esc(key)}">${options}</select></label>${line(key)}${note ? `<p class="mu sm">${note}</p>` : ''}`;
  const part = (name, title, draw) => {
    const d = data[name];
    return h2(title) + (!d ? '<p class="mu">Reading</p>' : d.failed ? `<p class="bad">${esc(d.failed)}</p><p class="acts"><button class="pill2 quiet" data-act="read" data-part="${name}">Try again</button></p>` : draw(d));
  };
  // Off is a normal state, not a failure. add: Setup can turn it on. The demo has no Setup.
  const off = (add) => `<p class="mu">Off ${app?.demo ? 'in the demo' : 'on this computer'}.${add && !app?.demo ? ` To add one, open Setup${local ? '' : ' on ' + esc(host)}.` : ''}</p>`;
  const model = (key, label, note) => (d) => (d.providers.length ? select(key, label, modelOptions(d.providers, d, want[key] ?? pick(d.provider, d.model)), note(d)) : off(key === 'voice' ? app?.voice?.no_voice : d.key));
  const u = app?.update, news = bannerModel(u && want.update ? { ...u, state: 'installing' } : u);
  return (usage ? `<button class="row" data-go="usage"><span class="grow"><b>Usage</b></span>${icon('right')}</button>` : '')
    + part('voice', 'Voice', model('voice', 'Voice', (d) => lines(['Sheepdog tries it before it changes. A call goes on with the new voice.', ...old(d.providers)])))
    + callsPart(data, want, line)
    + part('brain', 'Orchestrator', model('brain', 'Orchestrator', (d) => {
      const down = d.providers.find((p) => p.id === d.provider)?.down;
      return lines(['It thinks, and manages your agents.', down && `It does not work now: ${down}`, d.notice, ...old(d.providers)]);
    }))
    + part('level', 'What Sheepdog tells you', (d) => select('level', 'What Sheepdog tells you', d.levels.map((l) => option(l, LEVELS[l] || l, want.level ?? d.chattiness)).join('')))
    + (typeof data.awake?.keep_awake !== 'boolean' ? '' : part('awake', AWAKE, (d) => {
      const now = d.keep_awake ? 'on' : 'off', cannot = d.keep_awake_problem;
      return (cannot ? `<p class="mu">This computer cannot do it: ${esc(cannot)}</p>` : '')
        + (cannot && !d.keep_awake ? '' : select('awake', AWAKE, option('off', 'Off', want.awake ?? now) + option('on', 'On', want.awake ?? now), 'It does not fall asleep on its own until about 2 minutes after the last agent stops. The screen may turn off. A laptop still sleeps when you close the lid. It uses more battery.'));
    }))
    + (alerts ? `${h2('Notifications in this browser')}<p class="mu">${esc(alerts.text)}</p>${alerts.act ? `<p class="acts"><button class="pill2${alerts.act === 'off' ? ' quiet' : ''}" data-act="notify-${alerts.act}" aria-label="Turn ${alerts.act} notifications">Turn ${alerts.act}</button></p>` : ''}` : '')
    + (app?.demo ? '' : part('spaces', 'Notifications by space', (d) => (d.spaces.length ? d.spaces.map((s) => {
      const key = 'space:' + s.id, now = s.muted ? 'now' : 'on';
      return select(key, s.name + (s.worktree && s.branch ? ', ' + s.branch : ''), (s.muted ? option('now', s.until ? 'Muted until ' + when(s.until) : 'Muted until you turn it back on', want[key] ?? now) : '') + Object.entries(WAYS).filter(([way]) => !(way === 'off' && s.muted && !s.until)).map(([way, text]) => option(way, text, want[key] ?? now)).join(''));
    }).join('') + '<p class="mu sm">Muted: no alert, and the voice does not bring it up. Its questions still show.</p>' : '<p class="mu">No spaces yet.</p>')))
    + h2('Version') + (app ? `<p>${esc(app.version || '')}${u?.latest && !news ? ', the newest' : ''}</p>` : `<p class="bad">${esc(host)} does not answer.</p>`)
    + (news ? `<p>${esc(news.text)}${news.code ? `<code>${esc(news.code)}</code>` : ''}${news.link ? `<a class="more" href="${esc(news.link.href)}" target="_blank" rel="noopener">${esc(news.link.label)}</a>` : ''}</p>${want.update ? '' : line('update')}${news.action ? `<p class="acts"><button class="pill2" data-act="update">${esc(news.action)}</button></p>` : ''}` : '')
    + part('me', 'This browser', (d) => (d.kind === 'local' ? '<p class="mu">It runs on the computer itself and needs no pairing.</p>'
      : `<p>Paired with ${esc(host)} as ${esc(d.name)}.</p>${line('me')}` + (want.me ? '' : asking ? `<p class="acts"><button class="pill2" data-act="unpair-yes">Unpair it</button><button class="pill2 quiet" data-act="unpair-no">Keep it</button></p><p class="mu sm">To come back you need a new pairing code.</p>`
        : '<p class="acts"><button class="pill2 quiet" data-act="unpair">Unpair this browser</button></p>')))
    + (app?.demo ? '' : h2('Keys and other devices') + (local ? '' : `<p class="mu">Open Setup on ${esc(host)}.</p>`));
}

export function createSettings({ state, authedFetch, tell, refresh, held, notify, agree = () => {} }) {
  const body = $('settings-body');
  let on = false, asking = 0;
  const due = new Set(); // the lists to draw though they have the keyboard; '*': all
  let away = false;
  let data = {}, want = {}, said = {}, ended = {}; // ended: answered, and shown once the part was read again
  const turn = {}, queue = {}, stamp = {}; // by what is chosen; stamp by part
  const host = () => state.host || 'your computer';
  const Host = () => state.host || 'Your computer';

  async function ask(url, init = { cache: 'no-store' }, ms = READ_MS) {
    try {
      const r = await authedFetch(url, init, ms);
      const got = await r.json().catch(() => ({}));
      return r.ok ? got : { status: r.status, key: got.key, failed: got.error || `${Host()} answered with error ${r.status}.` };
    } catch (_) { return { failed: Host() + ' did not answer.' }; }
  }

  const READ = {
    voice: async () => {
      const got = await ask('/api/voice/providers?refresh=1');
      return got.failed ? got : { ...got, providers: got.providers.map((p) => ({ ...p, trouble: p.models_error })) };
    },
    brain: async () => {
      const now = await ask('/api/brain/models');
      if (now.status === 503) return { providers: [], key: now.key }; // it is off; key: for want of this one
      if (now.failed) return now;
      const of = (got, id) => (got.models || []).filter((m, _, all) => m.recommended || !all.some((x) => x.recommended) || (id === now.provider && m.name === now.model)).map((m) => ({ id: m.name, name: m.display_name }));
      const lists = await Promise.all(now.providers.map((p) => (!p.available ? {} : p.id === now.models_provider ? now : ask('/api/brain/models?provider=' + encodeURIComponent(p.id)))));
      return { ...now, providers: now.providers.map((p, i) => ({ ...p, models: of(lists[i], p.id), trouble: lists[i].failed || lists[i].error })) };
    },
    level: () => ask('/api/settings'),
    awake: () => ask('/api/settings'),
    spaces: () => ask('/api/spaces'),
    me: () => ask('/api/devices/self'),
  };

  const partOf = (key) => (key.startsWith('space:') ? 'spaces' : key === 'calls' ? 'awake' : key);

  /** Reads a part and draws what the computer says. Only the newest reading counts,
   * and none that began before a change. */
  async function read(part) {
    const mine = stamp[part] = (stamp[part] || 0) + 1;
    const got = await READ[part]();
    if (mine !== stamp[part]) return;
    data[part] = got;
    const now = Object.keys(ended).filter((k) => partOf(k) === part);
    for (const key of now) {
      said[key] = ended[key];
      delete want[key];
      delete ended[key];
      tell(said[key] || 'Changed.');
    }
    paint(...now);
  }
  const readAll = () => Object.keys(READ).forEach(read);
  /** Back in front: something may have changed elsewhere. */
  function look() {
    if (on && !document.hidden) readAll();
  }

  // How each choice is sent. What it changed is read again.
  const SEND = {
    voice: ([provider, model]) => ['/api/voice/provider', 'PUT', { provider, model }],
    brain: ([provider, model]) => ['/api/brain/model', 'PUT', { provider, model }],
    level: (chattiness) => ['/api/settings', 'PUT', { chattiness }],
    awake: (to) => ['/api/settings', 'PUT', { keep_awake: to === 'on' }],
    calls: (on) => ['/api/settings', 'PUT', { voice_calls: on }],
    space: (way, id) => [`/api/spaces/${encodeURIComponent(id)}/mute`, 'POST', { muted: way !== 'on', until: muteEnd(way) }],
  };

  /** One at a time for each setting, and the last choice wins. */
  async function change(key, value) {
    const [kind, id] = [key.split(':')[0], key.slice(key.indexOf(':') + 1)], part = partOf(key);
    const mine = turn[key] = (turn[key] || 0) + 1;
    want[key] = value;
    delete ended[key];
    body.shown = null; // the list shows the choice already: draw it in any case
    paint(key);
    await new Promise((go) => { setTimeout(go, SETTLE_MS); });
    await queue[key];
    if (mine !== turn[key]) return;
    const [url, method, sent] = SEND[kind](/^(voice|brain)$/.test(kind) ? JSON.parse(value) : value, id);
    const r = await (queue[key] = ask(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(sent) }, CHANGE_MS));
    if (kind === 'voice' && r.failed) console.warn('[voice] settings:', r.failed);
    const why = (kind === 'voice' && VOICE_WHY[r.status]) || r.failed;
    if (mine === turn[key]) ended[key] = !why ? '' : r.status ? 'Not changed: ' + why : why + ' This is how it stands now.';
    read(part); // also after a failure: it may have arrived all the same
  }

  function paint(...own) {
    if (!on) return;
    if (away !== Boolean(state.offline)) {
      away = Boolean(state.offline);
      if (!away) readAll();
      else for (const part of Object.keys(READ)) { stamp[part] = (stamp[part] || 0) + 1; data[part] = { failed: Host() + ' does not answer.' }; }
      own = ['*'];
    }
    own.forEach((key) => due.add(key));
    if (held()) return; // ui.js paints when the finger is up
    // An open list closes when it is drawn anew: it waits until the keyboard leaves it.
    const list = document.activeElement;
    const open = list?.tagName === 'SELECT' && body.contains(list) && !due.has('*') && !due.has(list.dataset.set);
    due.clear();
    if (open) return;
    put(body, () => settingsPage({ data, want, said, app: away ? null : state.appState, host: host(), local: !$('settings-link').hidden, asking: Boolean(asking), alerts: notify?.view(), usage: state.features?.includes('usage-page') }));
  }

  async function unpair() {
    want.me = true;
    paint('*');
    const r = await ask('/api/devices/self', { method: 'DELETE' });
    delete want.me;
    said.me = r.failed ? 'Not unpaired: ' + r.failed : '';
    if (r.failed) tell(said.me);
    read('me');
    refresh(); // the page asks for a code, except on the computer itself
    paint();
  }

  /** The update's own requests (update-banner.js): what they hear is shown here too. */
  async function updates(url, init) {
    const r = await authedFetch(url, init).catch(() => null);
    if (init.method) {
      said.update = !r ? Host() + ' did not answer.' : r.ok ? '' : 'Not updated: ' + ((await r.clone().json().catch(() => ({}))).error || 'error ' + r.status);
      if (said.update) tell(said.update);
      // No second press until the computer says how it stands.
      refresh().then(() => { delete want.update; paint(); });
    } else refresh();
    return r || Promise.reject(new Error(Host() + ' did not answer.'));
  }

  async function alerts(to) {
    await notify.turn(to);
    if (!on) return;
    paint('*');
    body.querySelector('[data-act^=notify]')?.focus();
    tell(notify.view().text);
  }

  body.addEventListener('change', (e) => { if (e.target.dataset.set) change(e.target.dataset.set, e.target.value); });
  body.addEventListener('focusout', () => setTimeout(paint));
  body.addEventListener('click', (e) => {
    const { act, part } = e.target.closest('button')?.dataset || {};
    if (act === 'read') { delete data[part]; read(part); if (away) refresh(); }
    if (act === 'calls') return data.awake.voice_calls.on ? change('calls', false) : agree(() => read('awake')); // on only after the sheet
    if (act?.startsWith('notify')) alerts(act === 'notify-on');
    if (act === 'update' && !want.update) {
      want.update = true;
      said.update = '';
      startUpdate(document, state.appState?.update?.current, { fetchFn: updates });
    }
    if (act === 'unpair-yes' && e.timeStamp - asking < SETTLE_MS) return;
    if (act === 'unpair-yes') unpair();
    if (act?.startsWith('unpair')) asking = act === 'unpair' ? e.timeStamp : 0;
    if (act) paint('*');
    const next = act?.startsWith('unpair') && body.querySelector(`[data-act=${act === 'unpair' ? 'unpair-no' : 'unpair'}]`);
    if (next) next.focus();
    else if (act && !body.contains(document.activeElement)) $('settings-title').focus({ preventScroll: true }); // the button went away
  });

  document.addEventListener('visibilitychange', look);
  window.addEventListener('focus', look);
  return {
    open(to) {
      if (to === on) return;
      on = to;
      if (!on) return;
      [data, said, asking, away] = [{}, {}, 0, false]; // a paint follows, and says so when the computer is away
      readAll();
    },
    paint: () => paint(),
    usage: createUsage({ state, authedFetch, refresh, held }), // the page that its first row opens
  };
}
