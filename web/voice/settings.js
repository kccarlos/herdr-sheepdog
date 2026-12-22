// The Settings screen of the app: the voice, the orchestrator, what Sheepdog
// tells you, spaces, the update and this browser. Keys and other devices are on
// /setup, which only the computer itself opens.

import { esc } from '../static/markdown.js';
import { bannerModel, startUpdate } from '../static/update-banner.js';
import { h2, put } from './screens.js';

const $ = (id) => document.getElementById(id);
const SETTLE_MS = 700; // a second tap this soon is not a yes; arrow keys pass over a choice this fast
const READ_MS = 30000; // a model list comes from its maker
const CHANGE_MS = 60000; // the voice must say a sentence first

const LEVELS = { quiet: 'Quiet: only what needs you', normal: 'Normal: also agents you used lately', chatty: 'Chatty: every agent that finishes' };
const WAYS = { on: 'On', hour: 'Off for 1 hour', morning: 'Off until tomorrow morning', off: 'Off until I turn it on' };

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

const option = (value, text, picked) => `<option value="${esc(value)}"${value === picked ? ' selected' : ''}>${esc(text)}</option>`;
const pick = (provider, model) => JSON.stringify([provider, model]);
const when = (iso) => new Date(iso).toLocaleString(undefined, { weekday: 'short', hour: 'numeric', minute: '2-digit' });

/** Every provider's models in one list; one that cannot run says why. */
function modelOptions(providers, now, picked) {
  return providers.map((p) => {
    const models = p.available && p.id === now.provider && now.model && !p.models.some((m) => m.id === now.model) ? [{ id: now.model }, ...p.models] : p.models;
    const rows = p.available && models.length ? models.map((m) => option(pick(p.id, m.id), (m.name || m.id) + (m.default ? ' (default)' : ''), picked)).join('') : `<option disabled>${esc((!p.available && p.reason) || 'No models found')}</option>`;
    return `<optgroup label="${esc(p.label + (p.billing === 'per_minute' ? ', billed per minute' : ''))}">${rows}</optgroup>`;
  }).join('');
}

/** The page. data: what each part read, {failed} when it could not.
 * want: a choice on its way. said: how the last one ended. */
export function settingsPage({ data, want = {}, said = {}, app, host, local = false, asking = false }) {
  const line = (key) => (want[key] !== undefined ? '<p class="mu sm">Changing</p>' : said[key] ? `<p class="bad sm">${esc(said[key])}</p>` : '');
  const select = (key, label, options, note = '') => `<label class="set"><span${key.startsWith('space') ? '' : ' class="sr"'}>${esc(label)}</span><select data-set="${esc(key)}">${options}</select></label>${line(key)}${note ? `<p class="mu sm">${note}</p>` : ''}`;
  const part = (name, title, draw) => {
    const d = data[name];
    return h2(title) + (!d ? '<p class="mu">Reading</p>' : d.failed ? `<p class="bad">${esc(d.failed)}</p><p class="acts"><button class="pill2 quiet" data-act="read" data-part="${name}">Try again</button></p>` : draw(d));
  };
  const model = (key, label, note) => (d) => (d.providers.length ? select(key, label, modelOptions(d.providers, d, want[key] ?? pick(d.provider, d.model)), note(d)) : '<p class="mu">Off on this computer.</p>');
  const u = app?.update, news = bannerModel(u);
  return part('voice', 'Voice', model('voice', 'Voice', () => 'Sheepdog tries it before it changes. A call goes on with the new voice.'))
    + part('brain', 'Orchestrator', model('brain', 'Orchestrator', (d) => {
      const down = d.providers.find((p) => p.id === d.provider)?.down;
      return ['It thinks, and manages your agents.', down && `It does not work now: ${down}`, d.notice].filter(Boolean).map(esc).join('<br>');
    }))
    + part('level', 'What Sheepdog tells you', (d) => select('level', 'What Sheepdog tells you', d.levels.map((l) => option(l, LEVELS[l] || l, want.level ?? d.chattiness)).join('')))
    + part('spaces', 'Notifications by space', (d) => (d.spaces.length ? d.spaces.map((s) => {
      const key = 'space:' + s.id, now = s.muted ? 'now' : 'on';
      return select(key, s.name + (s.worktree && s.branch ? ', ' + s.branch : ''), (s.muted ? option('now', s.until ? 'Off until ' + when(s.until) : WAYS.off, want[key] ?? now) : '') + Object.entries(WAYS).filter(([way]) => !(way === 'off' && s.muted && !s.until)).map(([way, text]) => option(way, text, want[key] ?? now)).join(''));
    }).join('') + '<p class="mu sm">Off: no alert, and the voice does not bring it up. Its questions still show.</p>' : '<p class="mu">No spaces yet.</p>'))
    + h2('Version') + `<p>${esc(app?.version || '')}${u?.latest && !news ? ', the newest' : ''}</p>`
    + (news ? `<p>${esc(news.text)}${news.code ? `<code>${esc(news.code)}</code>` : ''}${news.link ? `<a class="more" href="${esc(news.link.href)}" target="_blank" rel="noopener">${esc(news.link.label)}</a>` : ''}</p>${want.update ? '<p class="mu sm">Starting the update</p>' : line('update')}${news.action && !want.update ? `<p class="acts"><button class="pill2" data-act="update">${esc(news.action)}</button></p>` : ''}` : '')
    + part('me', 'This browser', (d) => (d.kind === 'local' ? '<p class="mu">It runs on the computer itself and needs no pairing.</p>'
      : `<p>Paired with ${esc(host)} as ${esc(d.name)}.</p>${line('me')}` + (asking ? `<p class="acts"><button class="pill2" data-act="unpair-yes">Unpair it</button><button class="pill2 quiet" data-act="unpair-no">Keep it</button></p><p class="mu sm">To come back you need a new pairing code.</p>`
        : '<p class="acts"><button class="pill2 quiet" data-act="unpair">Unpair this browser</button></p>')))
    + h2('Keys and other devices') + (local ? '' : `<p class="mu">Open Setup on ${esc(host)}.</p>`);
}

export function createSettings({ state, authedFetch, tell, refresh, held }) {
  const body = $('settings-body');
  let on = false, asking = 0, due = false; // due: draw it even while a list has the keyboard
  let data = {}, want = {}, said = {};
  const turn = {}, queue = {}, writes = {}; // by what is chosen; writes by part
  const host = () => state.host || 'your computer';
  const Host = () => state.host || 'Your computer';

  async function ask(url, init = { cache: 'no-store' }, ms = READ_MS) {
    try {
      const r = await authedFetch(url, init, ms);
      const got = await r.json().catch(() => ({}));
      return r.ok ? got : { failed: got.error || `${Host()} answered with error ${r.status}.` };
    } catch (_) { return { failed: Host() + ' did not answer.' }; }
  }

  const READ = {
    voice: () => ask('/api/voice/providers?refresh=1'),
    brain: async () => {
      const now = await ask('/api/brain/models');
      if (now.failed) return now;
      const of = (got, id) => (got.models || []).filter((m, _, all) => m.recommended || !all.some((x) => x.recommended) || (id === now.provider && m.name === now.model)).map((m) => ({ id: m.name, name: m.display_name }));
      const lists = await Promise.all(now.providers.map((p) => (!p.available ? {} : p.id === now.models_provider ? now : ask('/api/brain/models?provider=' + encodeURIComponent(p.id)))));
      return { ...now, providers: now.providers.map((p, i) => ({ ...p, models: of(lists[i], p.id) })) };
    },
    level: () => ask('/api/settings'),
    spaces: () => ask('/api/spaces'),
    me: () => ask('/api/devices/self'),
  };

  /** Reads a part. A choice made meanwhile is newer than what was read. */
  async function read(part) {
    const before = writes[part];
    const got = await READ[part]();
    if (before !== writes[part]) return;
    if (!got.failed || !data[part] || data[part].failed) data[part] = got;
    paint();
  }

  // How each choice is sent, and what its answer changes on the page.
  const SEND = {
    voice: ([provider, model]) => ['/api/voice/provider', 'PUT', { provider, model }, (r) => { data.voice = r; }],
    brain: ([provider, model]) => ['/api/brain/model', 'PUT', { provider, model }, (r) => { data.brain = { ...data.brain, provider: r.provider, model: r.model, notice: r.notice }; }],
    level: (chattiness) => ['/api/settings', 'PUT', { chattiness }, (r) => { data.level = r; }],
    space: (way, id) => [`/api/spaces/${encodeURIComponent(id)}/mute`, 'POST', { muted: way !== 'on', until: muteEnd(way) }, (r) => { Object.assign(data.spaces.spaces.find((s) => s.id === id) || {}, { until: undefined }, r.space, { id }); }],
  };

  /** One at a time for each setting, and the last choice wins. */
  async function change(key, value) {
    const [kind, id] = [key.split(':')[0], key.slice(key.indexOf(':') + 1)];
    const part = kind === 'space' ? 'spaces' : kind;
    const mine = turn[key] = (turn[key] || 0) + 1;
    want[key] = value;
    paint(true);
    await new Promise((go) => { setTimeout(go, SETTLE_MS); });
    await queue[key];
    if (mine !== turn[key]) return;
    const [url, method, sent, done] = SEND[kind](/^(voice|brain)$/.test(kind) ? JSON.parse(value) : value, id);
    writes[part] = (writes[part] || 0) + 1;
    const r = await (queue[key] = ask(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(sent) }, CHANGE_MS));
    writes[part] += 1;
    if (!r.failed) done(r);
    if (mine !== turn[key]) return paint(true);
    delete want[key];
    said[key] = r.failed ? 'Not changed: ' + r.failed : '';
    tell(said[key] || 'Changed.');
    paint(true);
    if (r.failed) read(part); // it may have arrived all the same
  }

  function paint(own = false) {
    if (!on) return;
    due ||= own;
    if (held()) return; // ui.js paints when the finger is up
    // An open list closes when it is drawn anew.
    if (!due && document.activeElement?.tagName === 'SELECT' && body.contains(document.activeElement)) return;
    due = false;
    put(body, () => settingsPage({ data, want, said, app: state.appState, host: host(), local: !$('settings-link').hidden, asking: Boolean(asking) }));
  }

  async function unpair() {
    const r = await ask('/api/devices/self', { method: 'DELETE' });
    said.me = r.failed ? 'Not unpaired: ' + r.failed : '';
    if (r.failed) tell(said.me);
    else { delete data.me; read('me'); refresh(); } // the page asks for a code, except on the computer itself
    paint(true);
  }

  /** The update's own requests (update-banner.js): what they hear is shown here too. */
  async function updates(url, init) {
    const r = await authedFetch(url, init).catch(() => null);
    if (init.method) {
      delete want.update;
      const failed = r ? !r.ok && (await r.clone().json().catch(() => ({}))).error : Host() + ' did not answer.';
      said.update = failed ? 'Not updated: ' + failed : '';
      if (failed) tell(said.update);
      paint(true);
    }
    refresh();
    return r || Promise.reject(new Error(Host() + ' did not answer.'));
  }

  body.addEventListener('change', (e) => { if (e.target.dataset.set) change(e.target.dataset.set, e.target.value); });
  body.addEventListener('focusout', () => setTimeout(paint));
  body.addEventListener('click', (e) => {
    const { act, part } = e.target.closest('button')?.dataset || {};
    if (act === 'read') { delete data[part]; read(part); }
    if (act === 'update') {
      want.update = true;
      startUpdate(document, state.appState?.update?.current, { fetchFn: updates });
    }
    if (act === 'unpair-yes' && e.timeStamp - asking < SETTLE_MS) return;
    if (act === 'unpair-yes') unpair();
    if (act?.startsWith('unpair')) asking = act === 'unpair' ? e.timeStamp : 0;
    if (act) paint(true);
    if (act === 'unpair') body.querySelector('[data-act=unpair-no]')?.focus();
  });

  return {
    open(to) {
      if (to === on) return;
      on = to;
      if (!on) return;
      [said, asking] = [{}, 0];
      Object.keys(READ).forEach(read);
    },
    paint: () => paint(),
  };
}
