// Connect an assistant on the web, see it, disconnect it (dev/design/0019-connect-assistants.md): the state, steps and
// words, for any page. It asks only /api/assistants, which a paired device may use too, so its words
// name the computer. The page gives it an element, its style and, if it must sign in again, its fetch.
const $ = (id) => document.getElementById(id);
const say = (id, text) => { if ($(id).textContent !== text) $(id).textContent = text; }; // a screen reader hears only a change
const show = (id, on) => $(id).classList.toggle('hidden', !on);
const time = (t) => new Date(t).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
const sentence = (t) => t[0].toUpperCase() + t.slice(1).replace(/\.$/, '') + '.';
const MIN = 60000;
const NAMES = { claude: 'Claude' };
const name = (id) => NAMES[id] || id;
const QUESTION = 'What are my agents doing?';
const ENDED = new Map([
  ['declined', 'You pressed “Not this one”. Nothing was connected.'],
  ['pages', 'The sign-in page was opened 10 times today. Wait a day, or start again and use the browser that opened the link.'],
]);

const STEPS = `
<h4>Claude on the web</h4>
<div id="assistants-ask" class="hidden">
  <p><b>Claude gets</b> the names of this computer, your folders, agents and factory projects, their state and since when, what kind of thing waits for you, and whether a factory project runs in a folder. For a plan it sent, also how far it is: after you start it, the agent’s state, or each task’s title, step and pull request link. Never your screens, commands or questions.</p>
  <p><b>It can</b> send you a plan. The plan waits in the iPhone or iPad app until you press Start or Decline.</p>
  <p><b>It cannot</b> start, approve or answer anything.</p>
  <p><b>On the way</b> it passes through <b id="assistants-host"></b>. Whoever runs that gateway can read it.</p>
  <p id="assistants-replaces">Claude is connected already. When you press Allow, the old connection ends.</p>
  <p class="small muted">Claude Free allows one custom connector. On Team or Enterprise, an Owner must add it.</p>
  <button id="assistants-go" class="actions">Continue</button>
</div>
<div id="assistants-link" class="hidden">
  <div id="assistants-links">
    <p>Open this in the browser where you use Claude. It works once, for 15 minutes.</p>
    <div class="row"><a class="button" id="assistants-open" href="#" target="_blank" rel="noopener">Open the sign-in page</a><button id="assistants-copy-link">Copy link</button></div>
    <p class="small muted">Only for you: whoever opens it can connect their own Claude.</p>
    <ol>
      <li>Press <b>Continue to Claude</b>.</li>
      <li>Claude warns about a filled-in form and an unverified connector. Both are normal if the address begins with <b id="assistants-address"></b>.</li>
      <li>Press <b>Continue</b>, <b>Confirm and add</b>, then <b>Connect</b>.</li>
      <li>Check that the page names <b id="assistants-page"></b>, then press <b>Allow</b>.</li>
    </ol>
  </div>
</div>
<div id="assistants-on" class="hidden">
  <p><span id="assistants-who"></span> is connected to <b id="assistants-name"></b>. Not you? Disconnect it.</p>
  <p>Ask there: “What are my agents doing?”</p>
  <div class="row"><button id="assistants-copy">Copy the question</button><button id="assistants-again">Connect again</button><button id="assistants-off">Disconnect</button></div>
</div>
<p id="assistants-msg" class="result" aria-live="polite"></p>
<button id="assistants-retry" class="hidden">Start again</button>
`;
const FIRST = { ask: 'assistants-go', link: 'assistants-open', on: 'assistants-copy' }; // where the focus goes

// row is how things stand, as the rows of the setup page: { line, bad, note, code }. a: the answer of GET /api/assistants.
export function row(a) {
  if (a.code) return { bad: '✗ The list cannot be read.', note: 'On the computer, run:', code: 'sheepdog doctor' };
  const [c] = a.connections;
  const other = a.request && !a.request.ended;
  return {
    line: c ? '✓ ' + name(c.assistant) + ' on the web' : '',
    bad: a.problem || '',
    note: other ? 'A sign-in from ' + time(a.request.opened_at) + ' is still open. A new one ends it.'
      : c ? 'Connected ' + time(c.since) + '.' : '',
  };
}

// progress is how the sign-in opened here stands: connected, or its line; over: only a new one helps.
export function progress(s, a, now) {
  const ids = a.connections.map((c) => c.id);
  if (ids.some((id) => !s.before.includes(id))) return { connected: true };
  const r = a.request || {};
  s.opened ||= r.opened_at;
  if (r.ended === 'used' && r.opened_at === s.opened) {
    s.used ??= now;
    if (now - s.used < MIN) return { text: 'Allowed. Waiting for ' + name(r.assistant) + '…' };
    return { over: true, text: name(r.assistant) + ' did not finish' + (s.before.length && !ids.length ? ', and the old connection has ended.' : '.') };
  }
  if (r.ended || !r.opened_at || r.opened_at !== s.opened) return { over: true, text: ENDED.get(r.ended) || 'The sign-in ended.' };
  if (now - s.at >= 15 * MIN) return { over: true, text: 'The link is too old.' };
  return { text: now - s.at < 2 * MIN ? 'Waiting for you to press Allow…' : 'Nothing yet. In Claude, press Confirm and add, then Connect, in the browser where you opened the link.' };
}

// mountAssistants puts the steps into el. changed runs after every answer and press.
export function mountAssistants(el, { fetch = globalThis.fetch, changed = () => {} } = {}) {
  let last = null; // the last answer; null: none yet, or assistants are off
  let offBoot; // off, until the daemon restarts
  let presses = 0; // an answer asked for before the last press is old
  let again = false; // Connect again was pressed
  let signIn = null; // the one opened here: { at, before: the ids connected then }
  let msg = '';
  el.innerHTML = STEPS;

  async function call(method, path, body) {
    const req = { method, cache: 'no-store', signal: AbortSignal.timeout(30000) };
    if (method !== 'GET') Object.assign(req, { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    try {
      const r = await fetch('/api/assistants' + path, req);
      return { ...(await r.json()), status: r.status };
    } catch (_) {
      return { status: 0, error: 'sheepdog did not answer' };
    }
  }

  // load asks again. boot: the daemon's boot id, if the page knows it.
  async function load(boot = '') {
    const asked = presses;
    if (offBoot === boot) return;
    const a = await call('GET', '');
    if (asked !== presses || (a.status !== 200 && !a.code)) return;
    if (a.code === 'off') offBoot = boot;
    last = a.code === 'off' ? null : a;
    draw();
  }

  function draw(pressed) {
    if (last && !last.code) {
      const p = signIn && progress(signIn, last, Date.now());
      if (p) msg = p.connected ? '' : p.text;
      if (p && p.connected) signIn = null, again = false;
      const step = signIn ? 'link' : last.connections.length && !again ? 'on' : 'ask';
      const focus = pressed || (el.contains(document.activeElement) && $('assistants-' + step).classList.contains('hidden'));
      for (const s of ['ask', 'link', 'on']) show('assistants-' + s, s === step);
      show('assistants-replaces', again);
      show('assistants-links', !(p && p.over));
      show('assistants-retry', p && p.over);
      say('assistants-host', last.host);
      say('assistants-address', 'https://' + last.host + '/c/');
      for (const id of ['assistants-page', 'assistants-name']) say(id, last.computer);
      if (last.connections[0]) say('assistants-who', name(last.connections[0].assistant));
      say('assistants-msg', msg);
      if (focus) $(FIRST[step]).focus();
    }
    changed();
  }

  async function connect() {
    const before = last.connections.map((c) => c.id);
    $('assistants-go').disabled = $('assistants-retry').disabled = true;
    msg = 'Opening a sign-in…';
    say('assistants-msg', msg);
    const r = await call('POST', '/open', { assistant: 'claude' });
    const a = r.link ? await call('GET', '') : r;
    presses++;
    $('assistants-go').disabled = $('assistants-retry').disabled = false;
    const ok = a.status === 200;
    msg = ok ? '' : sentence(a.error) + ' Try again.';
    signIn = ok ? { at: Date.now(), before } : null;
    if (ok) {
      last = a;
      $('assistants-open').href = r.link;
    }
    draw(true);
  }

  async function disconnect() {
    const c = last.connections[0], who = name(c.assistant);
    if (!confirm('Disconnect ' + who + ' from ' + last.computer + '? It can no longer ask about your agents, and its waiting plans are declined. You can then remove the connector in ' + who + '.')) return;
    const r = await call('DELETE', '/' + encodeURIComponent(c.id), {});
    const a = await call('GET', '');
    presses++;
    msg = r.status === 200 || r.status === 404 ? 'Disconnected.'
      : r.status === 500 ? 'Disconnected, but not saved yet: is the disk full? Sheepdog keeps trying.'
        : 'Sheepdog did not answer, so ' + who + ' may still be connected. Try again.';
    if (a.status === 200) last = a;
    draw(true);
  }

  async function copy(text) {
    try { await navigator.clipboard.writeText(text); msg = 'Copied.'; } catch (_) { msg = 'Could not copy.'; }
    say('assistants-msg', msg);
  }

  // reset forgets a sign-in opened here: the next look starts at the first step, or at Disconnect.
  function reset() {
    again = false;
    signIn = null;
    msg = '';
    draw();
  }

  const on = (id, f) => $('assistants-' + id).addEventListener('click', f);
  on('go', connect);
  on('retry', connect);
  on('again', () => { again = true; msg = ''; draw(true); });
  on('off', disconnect);
  on('copy-link', () => copy($('assistants-open').href));
  on('copy', () => copy(QUESTION));
  return {
    load, reset,
    row: () => last && { ...row(last), ...(signIn && { note: '' }) }, // null: nothing to show
    inUse: () => !!last && (!!last.code || last.connections.length > 0), // one is connected, or the list is damaged
  };
}
