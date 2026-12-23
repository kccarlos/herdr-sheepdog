// Connect an assistant on the web, see it, disconnect it (dev/design/0019-connect-assistants.md): the state, steps and
// words, for any page. It asks only /api/assistants, which a paired device may use too, so its words
// name the computer. The page gives it an element, its style and, if it must sign in again, its fetch.
import { PLUGGED_IN, playOnce } from './plugged-in.js';

const $ = (id) => document.getElementById(id);
const say = (id, text) => { if ($(id).textContent !== text) $(id).textContent = text; }; // a screen reader hears only a change
const show = (id, on) => $(id).classList.toggle('hidden', !on);
const time = (t) => new Date(t).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
const sentence = (t) => t[0].toUpperCase() + t.slice(1).replace(/\.$/, '') + '.';
const MIN = 60000;
const LOOK = 'Check that the page names <b class="a-computer"></b>, then press <b>Allow</b>.';
// By the daemon's names. An install link fills Claude's and Gemini's form; for the others the gateway's page shows an address to copy.
const KNOWN = {
  claude: {
    name: 'Claude', full: 'Claude.ai or Claude Duet',
    plan: 'Claude Free allows one custom connector. On Team or Enterprise, an Owner must add it.',
    steps: ['Press <b>Continue to Claude</b>.', 'Claude warns about a filled-in form and an unverified connector. Both are normal if the address begins with <b class="a-address"></b>.', 'Press <b>Continue</b>, <b>Confirm and add</b>, then <b>Connect</b>.', LOOK],
    late: 'In Claude, press Confirm and add, then Connect',
  },
  chatgpt: {
    name: 'ChatGPT', full: 'ChatGPT or OpenAI Dots', app: true,
    plan: 'A Free account worked in our test. On Business, Enterprise or Edu, an admin must add it or allow you to.',
    steps: ['Press <b>Continue</b>, then copy the address.', 'On chatgpt.com, open <b>Plugins</b>, press <b>Add</b>, then <b>Add custom MCP server</b>. Type Sheepdog as the <b>Name</b> and paste the address in <b>Server URL</b>.', 'Tick <b>I understand and want to continue</b> and press <b>Create as a plugin</b>. In the box that opens, press <b>Continue to Sheepdog</b>.', 'A sign-in page opens. ' + LOOK],
    late: 'In ChatGPT, press Create as a plugin, then Continue to Sheepdog',
  },
  grok: {
    name: 'Grok', full: 'Grok or Grok Bot', app: true,
    plan: 'A free account is enough on grok.com. Grok Bot needs an X Subscription: Premium, Super or Ultra. On Business or Enterprise, an admin must allow it first.',
    steps: ['Press <b>Continue</b>, then copy the address.', 'On grok.com, open settings, <b>Connect Apps</b>, <b>Add a custom connector</b>. Type Sheepdog as the <b>Name</b>, paste the address in <b>Server URL</b> and press <b>Add MCP</b>. You need no app; if you use the Grok Bot app, the page says where.', 'A sign-in page opens. ' + LOOK],
    late: 'Add the address in Grok, then sign in from there',
  },
  gemini: {
    name: 'Gemini', note: 'gemini.google.com',
    plan: 'Google allows this only with a personal account, for people of 18 or older in the US, in English and with History on.',
    steps: ['Press <b>Continue to Gemini</b>.', 'Check that the address begins with <b class="a-address"></b> and press <b>Next</b>. Tick the box and press <b>Connect</b>.', 'Wait some seconds for Google’s page. Scroll down and press <b>Agree and continue</b>.', LOOK, 'Back in Gemini, on “Save your custom app”, press <b>Connect</b> once more. When Gemini asks before it uses Sheepdog, press <b>Allow once</b> or <b>Always allow</b>.'],
    after: 'In Gemini, on “Save your custom app”, press Connect once more.',
    late: 'In Gemini, press Next, then Connect, then Agree and continue',
  },
  muse: {
    name: 'Meta Muse', note: 'muse.ai', app: true,
    plan: '',
    steps: ['Press <b>Continue</b>, then copy the words for Muse and send them in a chat.', 'On the card in the chat press <b>Connect</b>, then <b>Continue</b>. Copy the <b>Client ID</b> from the page and press <b>Add</b>.', 'A sign-in page opens. ' + LOOK, 'When Muse asks to share information, press <b>Always allow this site</b>, or its own later checks wait for you. The page says what this covers.'],
    late: 'In Meta Muse, press Connect, then add the Client ID',
  },
};
const IDS = Object.keys(KNOWN);
const name = (id) => (KNOWN[id] ? KNOWN[id].name : id);
const names = (a) => IDS.filter((id) => a.connections.some((c) => c.assistant === id)).map(name).join(', ');
const QUESTION = 'Ask Sheepdog how my herdr agents are doing.'; // with its name, or Gemini may look in the person's mail instead
// list: "a", "a or b", "a, b, or c"; two get a comma too when one holds an "or" of its own.
const list = (w) => (w.length < 2 ? w.join('') : w.slice(0, -1).join(', ') + (w.length > 2 || w.join().includes(' or ') ? ', or ' : ' or ') + w.at(-1));
// such: "Claude", or "Claude, Grok, or Meta Muse": the short names of those that can be connected now.
export const such = (a) => list(a.offers.map(name));
const ENDED = new Map([
  ['declined', 'You pressed “Not this one”. Nothing was connected.'],
]);

const each = (f) => IDS.map((id) => f(id, KNOWN[id])).join('');
const STEPS = `
<div id="assistants-ask" class="hidden">
  <fieldset id="assistants-pick" class="pick"><legend>Which AI personal assistant?</legend>
    <div class="preset-grid">${each((id, k) => `
      <label id="assistants-choice-${id}" class="preset"><input type="radio" name="assistant" id="assistants-is-${id}"><span class="p-label">${k.name}</span><span class="p-note">${k.note || k.full}</span></label>`)}
    </div>
  </fieldset>
  <div class="pic">${PLUGGED_IN}</div>
  <p>You start every plan yourself, in Sheepdog’s web app or its iPhone and iPad app.</p>
  <dl class="gives">
    <div><dt>Gets</dt><dd>The names of this computer, your folders, agents and factory projects, their state and since when, what kind of thing waits for you, and whether a factory project runs in a folder. For a plan it sent, also how far it is: after you start it, the agent’s state, or each task’s title, step and pull request link.</dd></div>
    <div><dt>Can</dt><dd>Send you a plan. It waits in Sheepdog until you press Start or Decline.</dd></div>
    <div><dt>Never</dt><dd>Your screens, commands or questions.</dd></div>
    <div><dt>Cannot</dt><dd>Start, approve or answer anything.</dd></div>
    <div><dt>On the way</dt><dd>It passes through <b id="assistants-host"></b>, a Cloudflare gateway, yours or the Sheepdog project’s shared one. The gateway reads it in passing and stores no questions, answers or plans; its code is open source. Cloudflare also sees IP addresses. This computer’s name and sign-in records are kept until you disconnect or 90 days unused, and Cloudflare can restore them for 30 more.</dd></div>
  </dl>
  <p id="assistants-replaces"><span class="a-name"></span> is connected already. When you press Allow, the old connection ends.</p>
  <p id="assistants-plan" class="small muted"></p>
  <button id="assistants-go" class="wide">Continue</button>
</div>
<div id="assistants-link" class="hidden">
  <ol id="assistants-links" class="guide">
    <li>Open this in the browser where you use <span class="a-name"></span>.<span id="assistants-app"> If you use the app, take your default browser.</span> It works once, for 15 minutes.
      <div class="row"><a class="button" id="assistants-open" href="#" target="_blank" rel="noopener">Open the sign-in page</a><button id="assistants-copy-link">Copy link</button></div>
      <p class="small muted">Only for you: whoever opens it can connect their own <span class="a-name"></span>.</p></li>${each((id, k) => k.steps.map((t) => `
    <li class="for-${id}">${t}</li>`).join(''))}
  </ol>
</div>
<div id="assistants-on" class="hidden">
  <p id="assistants-after" role="status"></p>
  <p>Try saying in <span id="assistants-first"></span>:</p><div class="copy"><span>${QUESTION}</span><button id="assistants-copy">Copy</button></div>
  <div class="copy"><span id="assistants-idea"></span><button id="assistants-copy-idea">Copy</button></div>
  <p>Not you? Disconnect it.</p>
  <ul class="devices" aria-label="Connected AI personal assistants">${each((id, k) => `
    <li id="assistants-item-${id}"><span class="name" id="assistants-name-${id}">${k.name}</span><span class="meta" id="assistants-since-${id}"></span><button id="assistants-off-${id}" aria-describedby="assistants-name-${id}">Disconnect</button></li>`)}
  </ul>
  <button id="assistants-again"></button>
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
    what: c ? '' : `Add Sheepdog to ${list(a.offers.map((id) => KNOWN[id]?.full || name(id)))}. It can check on your herdr agents, and hand over the ideas you work out together.`,
    line: c ? '✓ ' + names(a) : '',
    bad: a.problem || '',
    note: other ? 'A sign-in from ' + time(a.request.opened_at) + ' is still open. A new one ends it.'
      : a.connections.length === 1 ? 'Connected ' + time(c.since) + '.' : '',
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
    return { over: true, text: name(r.assistant) + ' did not finish' + (s.old && !ids.includes(s.old) ? ', and the old connection has ended.' : '.') };
  }
  if (r.ended || !r.opened_at || r.opened_at !== s.opened) return { over: true, text: ENDED.get(r.ended) || 'The sign-in ended.' };
  if (now - s.at >= 15 * MIN) return { over: true, text: 'The link is too old.' };
  return { text: now - s.at < 2 * MIN ? 'Waiting for you to press Allow…' : 'Nothing yet. ' + KNOWN[r.assistant].late + ', in the browser where you opened the link.' };
}

// mountAssistants puts the steps into el. changed runs after every answer and press.
export function mountAssistants(el, { fetch = globalThis.fetch, changed = () => {} } = {}) {
  let last = null; // the last answer; null: none yet, or assistants are off
  let offBoot; // off, until the daemon restarts
  let presses = 0; // an answer asked for before the last press is old
  let chosen = ''; // the one to connect, from when its step opens
  let again = false; // Connect another was pressed
  let signIn = null; // the one opened here: { at, before: the ids connected then, old: this assistant's }
  let just = ''; // the one that connected here
  let msg = '';
  let folder = ''; // of this computer, for the words to try
  el.innerHTML = STEPS;
  playOnce(el);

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

  const fill = (cls, text) => { for (const e of el.querySelectorAll('.a-' + cls)) if (e.textContent !== text) e.textContent = text; };
  const pick = () => chosen || last.offers.find((id) => !of(id)) || last.offers[0];
  const of = (id) => last.connections.find((c) => c.assistant === id);

  function draw(pressed) {
    if (last && !last.code) {
      const p = signIn && progress(signIn, last, Date.now());
      if (p) msg = p.connected ? '' : p.text;
      if (p && p.connected) signIn = null, again = false, just = chosen;
      const step = signIn ? 'link' : last.connections.length && !again ? 'on' : 'ask';
      if (step === 'on') chosen = '', example();
      const id = pick(), many = last.offers.length > 1, over = p && p.over;
      if (step !== 'on') chosen = id;
      const first = over ? 'assistants-retry' : FIRST[step];
      const focus = pressed || (el.contains(document.activeElement) && $(over ? first : 'assistants-' + step).classList.contains('hidden'));
      for (const x of ['ask', 'link', 'on']) show('assistants-' + x, x === step);
      show('assistants-pick', many);
      for (const x of IDS) {
        show('assistants-choice-' + x, last.offers.includes(x));
        $('assistants-is-' + x).checked = x === id;
        for (const li of el.querySelectorAll('.for-' + x)) li.classList.toggle('hidden', x !== id);
        const c = of(x);
        show('assistants-item-' + x, c);
        say('assistants-since-' + x, c ? 'Connected ' + time(c.since) + '.' : '');
      }
      fill('name', name(id));
      fill('computer', last.computer);
      fill('address', 'https://' + last.host + '/c/');
      say('assistants-host', last.host);
      show('assistants-app', KNOWN[id].app);
      say('assistants-plan', KNOWN[id].plan);
      say('assistants-again', !many ? 'Connect again' : last.offers.every(of) ? 'Replace one' : 'Connect another');
      show('assistants-replaces', of(id));
      show('assistants-links', !over);
      show('assistants-retry', over);
      say('assistants-after', (of(just) && KNOWN[just].after) || ''); // stays when msg changes
      say('assistants-msg', msg);
      if (focus) $(first).focus();
    }
    changed();
  }

  async function example() {
    const id = last.connections[0].assistant;
    say('assistants-first', name(id));
    say('assistants-idea', `Let’s work out an idea for ${folder || 'my project'}. Then send the plan to Sheepdog.`);
    if (folder) return;
    folder = 'my project';
    const s = await fetch('/api/spaces', { cache: 'no-store' }).then((r) => r.json()).catch(() => ({}));
    folder = [...(s.spaces || []), ...(s.folders || [])].map((x) => x.path.split('/').pop()).find(Boolean) || folder;
    if (last.connections?.length) example();
  }

  async function connect() {
    const id = pick(), old = of(id);
    const before = last.connections.map((c) => c.id);
    $('assistants-go').disabled = $('assistants-retry').disabled = true;
    msg = 'Opening a sign-in…';
    say('assistants-msg', msg);
    const r = await call('POST', '/open', { assistant: id });
    const a = r.link ? await call('GET', '') : r;
    presses++;
    $('assistants-go').disabled = $('assistants-retry').disabled = false;
    const ok = a.status === 200;
    msg = ok ? '' : sentence(a.error) + ' Try again.';
    signIn = ok ? { at: Date.now(), before, old: old && old.id } : null;
    if (ok) {
      last = a;
      $('assistants-open').href = r.link;
    }
    draw(true);
  }

  async function disconnect(id) {
    const c = of(id), who = name(id);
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
    chosen = just = '';
    again = false;
    signIn = null;
    msg = '';
    draw();
  }

  const on = (id, f) => $('assistants-' + id).addEventListener('click', f);
  on('go', connect);
  on('retry', connect);
  on('again', () => {
    again = true;
    msg = '';
    draw(true);
    if (last.offers.length < 2) return;
    $('assistants-is-' + pick()).focus({ preventScroll: true }); // the choice, not Continue far below it
    $('assistants-pick').scrollIntoView();
  });
  for (const id of IDS) {
    $('assistants-is-' + id).addEventListener('change', () => { chosen = id; msg = ''; draw(); });
    on('off-' + id, () => disconnect(id));
  }
  on('copy-link', () => copy($('assistants-open').href));
  on('copy', () => copy(QUESTION));
  on('copy-idea', () => copy($('assistants-idea').textContent));
  return {
    load, reset,
    row: () => last && { ...row(last), ...(signIn && { note: '' }) }, // null: nothing to show
    inUse: () => !!last && (!!last.code || last.connections.length > 0), // one is connected, or the list is damaged
  };
}
