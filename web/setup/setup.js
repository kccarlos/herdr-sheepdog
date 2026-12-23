// The setup page (/setup): the page `sheepdog setup` opens. It talks
// only to /api/setup/*, /api/pair and /api/devices (loopback only), claude-code.js and assistants.js; keys are posted once
// and never come back.
import { datalistOptions, modelsStatus, probeStatus } from './models.js';
import { voiceChoice, vertexFields, savedNote, validateBody, checkLine } from './vertex.js';
import { voiceCards, family, pickOf, talkLine, pickReady, modelsLine, modelOptions, changed, vertexModel } from './voice.js';
import { cardRadios, initialChoice, dataUse, summary } from './start.js';
import { presetById, savedPreset, orchValue, panel, keyLabel, keyLine, savedAs, autoFind, localLine, modelToFill, pickGroups, geminiStatus, anthropicModelsLine } from './presets.js';
import { phoneSaved, shellSwitch, shellSaved, wayOf, tsnetSwitch, tsnetSaved, countdown, deviceKind, lastSeen } from './phone.js';
import { mountClaudeCode } from '../static/claude-code.js';
import { title, showRows, talkNote, modelsRow, phoneRow, loginRow, checksRow, alertsInUse } from './running.js';
import { mountAssistants } from '../static/assistants.js';

const $ = (id) => document.getElementById(id);
let state = null;
const KEYS = { gemini: 'Gemini', openai: 'OpenAI', deepseek: 'DeepSeek', anthropic: 'Anthropic' }; // each has one field, moved into the choice that asks for it
const replacing = new Set(); // the saved keys whose field was opened
const opts = {}; // the four choices: { input, use, inside }
let demoTimer = null;
let renderedBoot = null; // the choices are set from the daemon once per boot, not on every poll
let vertexOK = false; // the Vertex block's last check passed for the voice
let shownPreset = null; // the preset whose fields are on screen
const modelBy = {}; // the model typed or filled per preset: { value, auto }
let compatKeyValid = false; // the typed compat key checked out
let geminiValid = false; // the typed Gemini key checked out
let openaiValid = false; // the typed OpenAI key checked out
let anthropicValid = false; // the typed Anthropic key checked out
const chosen = {}; // the model and voice picked per family (gemini, openai)
const voiceLists = {}; // the last model list per card and key
const FLOWS = ['models', 'phone', 'assistants']; // the rows with steps: an open one has the page for itself, and its name is the address's #
const asked = () => FLOWS.find((name) => location.hash === '#' + name) || '';
let shown = asked(); // the flow on screen; '': the list
let entered = false; // a flow that the address asked for got its first data
let checksOpen = false; // Checks has no steps: it opens in the list, by a press or a new problem
let saving = false; // a save runs: Models stays open, All settings is off
let probeSeq = 0; // the form was built anew or has another preset: an old test's answer is dropped
const stops = {}; // ends the running key check, per kind
let devices = 0; // paired devices
let claudeCode, claudeBoot; // the last part of the AI personal assistants row, and the daemon it was filled from
let assistants; // its first part, through a gateway
let checks; // the last /api/setup/checks, see checksRow
let checksAsked = false, loginFailed = null; // loginFailed: the login row after a failed Turn on

async function api(path, body) {
  const req = { signal: AbortSignal.timeout(path === 'state' ? 10000 : 120000) }; // a save may test two keys and a voice
  if (body !== undefined) Object.assign(req, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  let r;
  try { r = await fetch('/api/setup/' + path, req); } catch (e) {
    return { status: 'fail', detail: 'sheepdog did not answer', error: e.name === 'TimeoutError' ? 'sheepdog did not answer. Try again.' : AWAY };
  }
  let data = {};
  try { data = await r.json(); } catch (_) { /* not JSON */ }
  if (!r.ok && !data.checks && !data.error) data.error = r.status + ' ' + r.statusText;
  data.httpStatus = r.status;
  return data;
}

function setResult(el, status, text) {
  el.className = 'result ' + status;
  el.textContent = text;
  const input = $(el.id.replace(/-result$/, '-key'));
  if (input && input !== el) input.setAttribute('aria-invalid', String(status === 'fail'));
}

const AWAY = 'sheepdog is not answering. Try again when it is back.';
const saveNote = () => { $('models-msg').textContent = state.voice.setup_needed ? '' : 'Restarts Sheepdog.'; };

async function loadState() {
  try {
    const s = await api('state');
    if (s.httpStatus !== 200) throw new Error(s.error);
    state = s; // only a good answer: the page goes on with the last one
    $('offline').classList.add('hidden');
    if ($('models-msg').textContent === AWAY) saveNote();
  } catch (e) {
    $('offline').classList.remove('hidden');
    return null;
  }
  render();
  return state;
}

// waitForReload resolves once the daemon answers with another boot id
// (it reloaded its settings) or after the timeout.
async function waitForReload(oldBoot, timeoutMs) {
  const end = Date.now() + (timeoutMs || 20000);
  while (Date.now() < end) {
    await new Promise((r) => setTimeout(r, 500));
    try {
      const s = await api('state');
      if (s.httpStatus === 200 && s.boot !== oldBoot) { state = s; render(); return true; }
    } catch (_) { /* restarting */ }
  }
  return false;
}

function render() {
  const s = state;
  $('env-file').textContent = s.env_file;
  $('models-doc').href = s.links.models_doc;
  $('which-doc').href = s.start.compare_url;
  $('gemini-get').href = s.links.get_key;
  $('vertex-doc').href = s.links.models_doc + '#vertex-ai';
  $('get-app').href = s.links.testflight;
  $('remote-doc').href = s.links.remote_doc;

  const note = savedNote(s);
  $('vertex-saved').textContent = note;
  $('vertex-saved').classList.toggle('hidden', !note);
  // A form on screen stays as it is when the daemon restarts.
  const inUse = shown === 'models' || $('models-form').parentElement === $('form-first');
  if (renderedBoot === null || (renderedBoot !== s.boot && !saving && !inUse)) buildForm(s);
  for (const kind of Object.keys(KEYS)) showKey(kind);

  $('data-note').textContent = s.start.data_note;

  const p = s.phone;
  $('phone-on').classList.toggle('hidden', !p.enabled);
  $('phone-disable').classList.toggle('hidden', !p.enabled);
  $('phone-enable').classList.toggle('hidden', p.enabled);
  $('addresses').textContent = p.addresses.map((a) => (a.kind === 'lan' ? 'Same Wi-Fi: ' : a.kind === 'tailscale' ? 'Tailscale: ' : 'Address: ') + a.url.replace('https://', '')).join(' · ');
  const sh = shellSwitch(p);
  $('shell-box').classList.toggle('hidden', !sh.show);
  $('shell-on').checked = sh.checked;
  if (!$('shell-on').disabled) $('shell-note').textContent = sh.note;
  renderPair();
  Promise.all([loadDevices(), loadClaudeCode(s.boot), assistants.load(s.boot)]).then(settled);

  $('save-service').classList.toggle('hidden', !s.service.supported || s.service.installed);
  if (s.demo) renderDemo(s.demo);
  renderRows();
}

async function loadClaudeCode(boot) {
  if (claudeBoot === boot || !(await claudeCode.load())) return;
  claudeBoot = boot;
  renderRows();
}

// settled runs when all of the page's data is there: a flow with nothing to show goes back to the list.
function settled() {
  if (!entered) {
    entered = true;
    if (shown === 'assistants') enterAssistants();
    renderRows();
  }
  const can = { models: !state.voice.setup_needed, phone: state.phone.enabled || devices, assistants: !$('row-assistants').classList.contains('hidden') };
  if (shown && !saving && !can[shown]) go('');
}

function enterAssistants() {
  assistants.enter();
  $('cc-box').open = $('claude-web').classList.contains('hidden'); // alone in the row
}

// go shows one flow alone, or the list. A flow is one step in the browser's history, so Back ends it too.
function go(name) {
  if (name === shown) return;
  if (name) history.pushState({ flow: true }, '', '#' + name);
  else if (history.state && history.state.flow) history.back();
  else history.replaceState(null, '', location.pathname);
  view(name);
}

function view(name) {
  const was = shown;
  if (name === was) return;
  shown = name;
  if (!state) return;
  if (was === 'models') buildForm(state); // not saved: back to what is
  if (was === 'assistants') assistants.leave();
  if (name === 'assistants') enterAssistants();
  if (name === 'phone') codeDrawn = '';
  render();
  if (name) {
    $('title').focus({ preventScroll: true });
    window.scrollTo(0, 0);
  } else $([was + '-show', was + '-enable'].find((id) => !$('rows').classList.contains('hidden') && $(id) && !$(id).classList.contains('hidden')) || 'title').focus();
}

// buildForm makes the Models form anew from what is saved: every choice and
// field, no typed key, and no answer to a question the old form asked.
function buildForm(s) {
  renderedBoot = s.boot;
  const form = $('models-form');
  form.classList.remove('hidden'); // hidden until the first answer, so nothing pasted is lost
  replacing.clear();
  for (const el of form.querySelectorAll('input[id], select')) { el.value = ''; el.checked = false; }
  for (const el of form.querySelectorAll('.result')) setResult(el, '', '');
  for (const el of form.querySelectorAll('button')) el.disabled = false;
  for (const el of form.querySelectorAll('datalist')) el.textContent = '';
  for (const id of ['anthropic-model-pick', 'gemini-model-pick', 'compat-model-pick']) fillPick($(id), [], '', '');
  for (const known of [chosen, voiceLists, modelBy]) for (const k of Object.keys(known)) delete known[k];
  for (const kind of Object.keys(stops)) stops[kind]();
  clearTimeout(vertexTimer);
  geminiSeq++; anthropicSeq++; voiceSeq++; vertexSeq++; findSeq++;
  geminiValid = openaiValid = anthropicValid = compatKeyValid = false;
  shownPreset = null;
  $('compat-model').dataset.auto = '';
  saveNote();

  const { card, voice, orch } = initialChoice(s.start, voiceChoice(s.voice), savedPreset(s), s.orchestrator.model);
  renderVoiceGrid(s, voice === 'none' ? 'gemini' : voice);
  renderGrid(s.presets, orch);
  rememberSaved(s, orch);
  renderVertex(s, voice, orch);
  renderStartGrid(s, card);
}

function setText(el, text) {
  if (el.textContent !== text) el.textContent = text; // a screen reader hears only a change
}

function setRow(name, r) {
  for (const k of ['line', 'bad', 'note', 'code']) if ($(name + '-' + k)) setText($(name + '-' + k), r[k] || '');
}

// renderRows is the title, Talk to it and the rows. It moves no focus.
function renderRows() {
  const s = state;
  const first = s.voice.setup_needed;
  const t = title(s);
  const running = !first && !t.bad;
  // Talk to it stays for an account problem: the next session shows that it is over.
  $('talk-box').classList.toggle('hidden', first || !!s.voice.problem);
  $('talk').classList.toggle('primary', running);
  $('models-show').classList.toggle('primary', !!t.bad);
  setText($('talk'), s.voice.no_voice ? 'Open Sheepdog' : 'Talk to it');
  const n = talkNote(s.herdr, !!s.demo && !s.demo.running && (s.voice.status === 'connected' || s.keys.gemini), s.voice.no_voice);
  setText($('talk-note'), n.line);
  $('demo-start').classList.toggle('hidden', !n.offer);
  // One Models form: first on the page, or in its row. Moved only when that changes.
  const home = $(first ? 'form-first' : 'models-body');
  if ($('models-form').parentElement !== home) home.append($('models-form'));

  const a = assistants.row();
  const rows = assistants.inUse() || !!(a && a.waits) || showRows(s, devices); // also on a first visit: the way back to a sign-in
  $('rows').classList.toggle('hidden', !rows && !shown);
  if (rows && !checksAsked) runChecks();
  setRow('models', { ...modelsRow(s), ...(shown === 'models' && { note: '' }) }); // open: the choices say it
  setRow('phone', phoneRow(s.phone, devices));
  if (!$('save-service').disabled) setRow('login', (!s.service.installed && loginFailed) || loginRow(s.service));
  renderChecks();
  $('row-assistants').classList.toggle('hidden', !claudeBoot && !a);
  $('claude-code').classList.toggle('hidden', !claudeBoot || (!!a && !!a.waits)); // away while another one is being connected
  $('claude-web').classList.toggle('hidden', !a || !!a.code); // no gateway, or its list is damaged
  setText($('h-assistants'), a || !entered ? 'AI personal assistants' : 'Claude Code');
  setText($('assistants-what'), a || !entered ? (a && a.what) || '' : 'Add Sheepdog to Claude Code. It can check on your herdr agents, and hand over the ideas you work out together.');
  setRow('assistants', { ...a, ...(shown && a && !a.code && { line: '', note: '' }) }); // open: the steps say it, unless the list is damaged
  setText($('assistants-show'), a && a.waits ? 'Continue' : 'Show');
  for (const name of FLOWS) {
    $(name + '-body').classList.toggle('hidden', shown !== name);
    $('row-' + name).classList.toggle('on', shown === name);
  }
  setText($('checks-show'), checksOpen ? 'Close' : 'Show');
  $('checks-show').setAttribute('aria-expanded', String(checksOpen));
  $('checks-body').classList.toggle('hidden', !checksOpen);
  // An open flow has the title, and of the voice's problem only what stops it.
  $('main').classList.toggle('one', !!shown);
  $('back').classList.toggle('hidden', !shown);
  $('back').disabled = saving && shown === 'models'; // as Back
  setText($('title'), shown === 'assistants' && a && a.waits ? 'Connect ' + a.waits : shown ? $('h-' + shown).textContent : t.line);
  setText($('title-bad'), (!shown || shown === 'models') && t.bad ? t.bad : '');
  $('models-show').classList.toggle('hidden', first);
  setText($('save-models'), first ? 'Start' : 'Save');
  $('phone-show').classList.toggle('hidden', !s.phone.enabled && !devices);
  // A pairing code is made only for an open Phone row, and drawn again when
  // the computer's addresses change.
  const drawn = JSON.stringify([s.boot, s.phone.addresses, s.phone.tailscale_name]);
  if (shown === 'phone' && s.phone.enabled && codeDrawn !== drawn) {
    codeDrawn = drawn;
    showCode(false);
  }
}

function clearKeys() {
  for (const id of ['gemini-key', 'openai-key', 'deepseek-key', 'anthropic-key', 'compat-key', 'vertex-key']) {
    $(id).value = '';
    $(id).dispatchEvent(new Event('input')); // its result and "checked" flag go too
  }
}

function renderDemo(d) {
  $('demo-open').classList.toggle('hidden', !d.running);
  $('demo-stop').classList.toggle('hidden', !d.running);
  if (d.running) {
    $('demo-open').href = d.url + '/voice';
    $('demo-msg').textContent = 'The demo runs until you stop it, close this page, or for 20 minutes.';
    if (!demoTimer) demoTimer = setInterval(() => api('demo', { action: 'ping' }).then((r) => r.demo && renderDemo(r.demo)), 10000);
  } else {
    if (demoTimer) { clearInterval(demoTimer); demoTimer = null; }
    $('demo-msg').textContent = d.stopped ? 'The demo ended (' + d.stopped + ').' : '';
  }
}

// renderVertex fills the Vertex block from the saved settings (once per boot).
function renderVertex(s, voice, orch) {
  const v = s.vertex;
  if (!$('vertex-project').value) $('vertex-project').value = v.project || '';
  if (!$('vertex-location').value) $('vertex-location').value = v.location || v.default_location;
  const list = $('vertex-models');
  list.textContent = '';
  for (const m of v.models) {
    const opt = document.createElement('option');
    opt.value = m;
    list.appendChild(opt);
  }
  if (!$('vertex-model').value) $('vertex-model').value = orch === 'vertex' && s.orchestrator.model ? s.orchestrator.model : v.default_model;
  // Saved and in use: the voice line shows without a new check.
  vertexOK = voice === 'vertex' && s.voice.backend === 'vertex' && s.keys.vertex && !s.voice.problem;
}

// renderStartGrid makes the four choices (once: the fields live in them)
// and picks one. A choice opens under its label; Start or Save is what saves.
function renderStartGrid(s, selected) {
  for (const c of s.start.cards) {
    if (!opts[c.id]) {
      const make = (tag, cls, text) => Object.assign(document.createElement(tag), { className: cls, textContent: text });
      const input = Object.assign(document.createElement('input'), { type: 'radio', name: 'start', value: c.id });
      input.addEventListener('change', () => { applyCard(); if (choices().voice === 'vertex') checkVertex(); });
      const name = make('span', 'p-label', c.label), use = make('span', 'muted small', ''), inside = make('div', 'inside', '');
      const label = make('label', '', ''), box = make('div', 'opt', '');
      name.append(use);
      label.append(input, name, make('span', 'p-price', c.price), make('span', 'p-note', c.short));
      box.append(label, inside);
      $('start-grid').append(box);
      opts[c.id] = { input, use, inside };
    }
    opts[c.id].input.checked = c.id === selected;
    opts[c.id].use.textContent = c.id === selected && !s.voice.setup_needed ? ' in use' : '';
  }
  opts.custom.inside.append($('custom'));
  applyCard();
}

function card() {
  return Object.keys(opts).find((id) => opts[id].input.checked) || 'custom';
}

// applyCard moves the key fields and Start into the chosen choice. A pasted
// key moves along, and Custom keeps its own voice and orchestrator.
function applyCard() {
  const { inside } = opts[card()];
  const custom = card() === 'custom';
  (custom ? $('orch-keys') : inside).append($('deepseek-field'), $('anthropic-field'));
  (custom ? $('voice-keys') : inside).append($('gemini-field'));
  inside.append($('data-use'), $('save-row'));
  showFields();
}

// showKey shows a key's field, or one line with Replace when it is saved
// and works.
function showKey(kind) {
  const refused = alertsInUse(state).some((a) => a.provider === kind && a.problem === 'invalid_key');
  const ask = !state.keys[kind] || refused || replacing.has(kind) || !!$(kind + '-key').value;
  for (const part of ['key', 'get']) $(kind + '-' + part).classList.toggle('hidden', !ask);
  $(kind + '-replace').classList.toggle('hidden', ask);
  $(kind + '-saved').textContent = ask ? '' : '✓ saved';
  if (refused && !$(kind + '-key').value) $(kind + '-key').setAttribute('aria-invalid', 'true');
}

function openKey(kind) {
  replacing.add(kind);
  showKey(kind);
  $(kind + '-key').focus();
}

// orchModelShown is the model the chosen orchestrator will run, as the
// page shows it.
function orchModelShown(p) {
  if (!p) return '';
  if (p.id === 'anthropic') return $('anthropic-model').value.trim() || p.default_model || '';
  if (p.id === 'gemini') return $('gemini-model').value.trim() || p.default_model || '';
  if (p.id === 'vertex') return $('vertex-model').value.trim();
  if (p.kind === 'native') return (state.orchestrator.provider === p.id && state.orchestrator.model) || p.default_model || '';
  return $('compat-model').value.trim();
}

// renderSummary updates the bar above Save.
function renderSummary() {
  if (!state) return;
  const { voice } = choices();
  const p = currentPreset();
  const c = chosen[family(voice)];
  const shown = !$('voice-pick').classList.contains('hidden') && c;
  $('summary').textContent = summary(state.start, {
    voice, voiceModel: shown ? c.model : pickOf(state, voice).model,
    preset: p, orchModel: orchModelShown(p), otherName: $('compat-name').value.trim(),
  });
}

// renderVoiceGrid builds the three voice cards: native radios in one
// group (arrow keys move between them), styled like the presets.
function renderVoiceGrid(s, selected) {
  const grid = $('voice-grid');
  grid.textContent = '';
  for (const c of voiceCards(s.voice.openai_price)) {
    const label = document.createElement('label');
    label.className = 'preset';
    const input = document.createElement('input');
    input.type = 'radio'; input.name = 'voice'; input.value = c.value;
    input.checked = c.value === selected;
    input.addEventListener('change', () => {
      // The two Gemini cards share the pick, but Vertex serves fewer models.
      if (c.value === 'vertex' && chosen.gemini) chosen.gemini.model = vertexModel(s.vertex, chosen.gemini.model);
      showFields();
      if (c.value === 'vertex' || $('vertex-result').textContent) checkVertex();
    });
    const name = document.createElement('span');
    name.className = 'p-label'; name.textContent = c.label;
    const note = document.createElement('span');
    note.className = 'p-note'; note.textContent = c.note;
    label.append(input, name, note);
    grid.append(label);
  }
}

// renderGrid builds the orchestrator preset radios from the daemon's
// table: native radios in one group, so arrow keys move between them.
function renderGrid(presets, selected) {
  const grid = $('preset-grid');
  grid.textContent = '';
  for (const p of presets || []) {
    const label = document.createElement('label');
    label.className = 'preset';
    const input = document.createElement('input');
    input.type = 'radio'; input.name = 'orch'; input.value = p.id;
    input.checked = p.id === selected;
    input.addEventListener('change', showFields);
    const name = document.createElement('span');
    name.className = 'p-label'; name.textContent = p.label;
    const note = document.createElement('span');
    note.className = 'p-note'; note.textContent = p.note;
    label.append(input, name, note);
    grid.append(label);
  }
}

// rememberSaved fills the model inputs from the saved orchestrator (once
// per boot), so switching presets and back keeps them.
function rememberSaved(s, orch) {
  const p = presetById(s.presets, orch);
  if (p && p.kind !== 'native' && s.orchestrator.model && !modelBy[orch]) modelBy[orch] = { value: s.orchestrator.model, auto: false };
  if (orch === 'other' && !$('compat-name').value) {
    $('compat-name').value = s.orchestrator.provider;
    $('compat-base').value = s.orchestrator.base_url || '';
  }
  const g = presetById(s.presets, 'gemini');
  const a = presetById(s.presets, 'anthropic');
  if (a && !$('anthropic-model').value) $('anthropic-model').value = orch === 'anthropic' && s.orchestrator.model ? s.orchestrator.model : a.default_model || '';
  if (!$('gemini-model').value) $('gemini-model').value = orch === 'gemini' && s.orchestrator.model ? s.orchestrator.model : (g && g.default_model) || '';
  if (p && p.reuse_offered && p.reuse_active) $('openai-reuse').checked = true;
}

// choices are the voice and the orchestrator of the chosen choice, with its
// model; in Custom, those of the radios.
function choices() {
  const r = state && cardRadios(state.start, card());
  if (r) return r;
  const o = document.querySelector('input[name=orch]:checked');
  const v = document.querySelector('input[name=voice]:checked');
  return { voice: v ? v.value : 'gemini', orch: o ? o.value : 'gemini' };
}

function currentPreset() {
  return state ? presetById(state.presets, choices().orch) : null;
}

function showFields() {
  const { voice, orch } = choices();
  const f = vertexFields(voice, orch);
  const pn = voice === 'none' ? {} : panel(currentPreset(), $('openai-reuse').checked);
  $('openai-field').classList.toggle('hidden', voice !== 'openai');
  $('gemini-field').classList.toggle('hidden', !f.geminiNeeded);
  $('gemini-role').textContent = voice !== 'gemini' ? 'for agents' : orch !== 'gemini' ? 'for voice' : '';
  $('data-use').textContent = dataUse(state.start, voice, orch);
  $('vertex-voice-wait').classList.toggle('hidden', voice !== 'vertex' || vertexOK);
  $('gemini-orch-field').classList.toggle('hidden', pn.field !== 'gemini');
  $('deepseek-field').classList.toggle('hidden', pn.field !== 'deepseek');
  for (const part of ['field', 'model-field']) $('anthropic-' + part).classList.toggle('hidden', pn.field !== 'anthropic');
  $('compat-field').classList.toggle('hidden', pn.field !== 'compat');
  $('vertex-orch-field').classList.toggle('hidden', !f.orchModel);
  $('vertex-block').classList.toggle('hidden', !f.block);
  $('vertex-location-field').classList.toggle('hidden', !f.location);
  refreshVoicePick();
  if (card() === 'custom' && orch !== shownPreset) switchPreset(orch);
  renderSummary();
}

// switchPreset shows the fields of the newly selected preset: its model
// comes back from modelBy, and its models are listed when they can be.
function switchPreset(orch) {
  // A key goes only to the provider it was typed for.
  $('compat-key').value = '';
  stops.compat();
  findSeq++; probeSeq++;
  $('find-models').disabled = false;
  const prev = shownPreset;
  shownPreset = orch;
  const pp = state && presetById(state.presets, prev);
  if (pp && pp.kind !== 'native') modelBy[prev] = { value: $('compat-model').value, auto: $('compat-model').dataset.auto === '1' };
  const p = currentPreset();
  if (!p) return;
  if (p.id === 'gemini') { loadGeminiModels(); return; }
  if (p.id === 'anthropic') { if (state.keys.anthropic || anthropicValid) loadAnthropicModels(); return; }
  if (p.kind === 'native') return;
  const m = modelBy[orch] || { value: '', auto: false };
  $('compat-model').value = m.value;
  $('compat-model').dataset.auto = m.auto ? '1' : '';
  compatKeyValid = false;
  fillModels([], false);
  for (const id of ['compat-models-status', 'probe-result', 'compat-result', 'local-status']) setResult($(id), '', '');
  $('probe-tools').disabled = !m.value;
  renderCompatPanel();
  if (autoFind(p, { reuse: $('openai-reuse').checked })) findModels();
}

// renderCompatPanel shows only what the selected OpenAI-compatible
// preset needs: a key or nothing, the base URL read-only under Details.
function renderCompatPanel() {
  const p = currentPreset();
  if (!p || p.kind === 'native') return;
  const reuse = $('openai-reuse').checked;
  const pn = panel(p, reuse);
  const intro = $('preset-intro');
  intro.textContent = '';
  if (!pn.other) {
    intro.append(p.label + ': ' + p.note + (p.local ? '. Small local models may not handle tool calling well: use Test tool calling. ' : '. '));
    if (p.docs_url) {
      const a = document.createElement('a');
      a.href = p.docs_url; a.target = '_blank'; a.rel = 'noopener';
      a.textContent = p.local ? 'Get ' + p.label + ' →' : 'Get a key →';
      intro.append(a);
    }
  } else {
    intro.append('Any endpoint that speaks the OpenAI chat completions API. Pick a model that supports tool calling.');
  }
  $('reuse-field').classList.toggle('hidden', !pn.reuseOffered);
  $('compat-other').classList.toggle('hidden', !pn.other);
  $('compat-key-field').classList.toggle('hidden', !pn.askKey);
  $('compat-key-label').textContent = keyLabel(p);
  $('compat-key-saved').classList.toggle('hidden', !pn.keySaved);
  $('compat-details').classList.toggle('hidden', !pn.details);
  $('compat-base-shown').textContent = p.base_url || '';
  $('compat-saved-as').textContent = savedAs(p, reuse);
  $('find-models').textContent = pn.findLabel;
  $('local-status').classList.toggle('hidden', !pn.local);
}

// Gemini orchestrator: the models the Gemini key can run.
let geminiSeq = 0;
async function loadGeminiModels() {
  if (!state || (!state.keys.gemini && !$('gemini-key').value.trim())) {
    setResult($('gemini-models-status'), '', '');
    return;
  }
  const mine = ++geminiSeq;
  setResult($('gemini-models-status'), 'wait', 'Listing the models this key can use…');
  const r = await api('gemini-models', { key: $('gemini-key').value.trim() }).catch(() => null);
  if (mine !== geminiSeq) return;
  const st = geminiStatus(r);
  setResult($('gemini-models-status'), st.kind, st.text);
  const ids = (r && r.models) || [];
  fillPick($('gemini-model-pick'), [{ label: '', ids }], $('gemini-model').value, 'Choose from this key\'s models');
  const list = $('gemini-models');
  list.textContent = '';
  for (const id of ids) { const o = document.createElement('option'); o.value = id; list.appendChild(o); }
}

// Anthropic orchestrator: the models the key can use (free), and the
// tool-calling test (one small billed request, only on a click).
let anthropicSeq = 0;
async function loadAnthropicModels() {
  const status = $('anthropic-models-status');
  if (!state || (!state.keys.anthropic && !$('anthropic-key').value.trim())) {
    setResult(status, 'fail', 'Paste the Anthropic key above first. You can still type the model name.');
    return;
  }
  const mine = ++anthropicSeq;
  $('anthropic-find').disabled = true;
  setResult(status, 'wait', 'Listing the models this key can use…');
  const r = await api('anthropic-models', { key: $('anthropic-key').value.trim() }).catch(() => null);
  if (mine !== anthropicSeq) return;
  $('anthropic-find').disabled = false;
  const st = anthropicModelsLine(r);
  setResult(status, st.kind, st.text);
  const ids = (r && !r.error && r.models ? r.models : []).map((m) => m.id);
  const list = $('anthropic-models');
  list.textContent = '';
  for (const id of ids) { const o = document.createElement('option'); o.value = id; list.appendChild(o); }
  if (!$('anthropic-model').value.trim() && r && r.suggested) $('anthropic-model').value = r.suggested;
  fillPick($('anthropic-model-pick'), [{ label: '', ids }], $('anthropic-model').value, 'Choose from this key\'s models');
  $('anthropic-probe').disabled = !$('anthropic-model').value.trim();
  renderSummary();
}

async function probeAnthropic() {
  const btn = $('anthropic-probe');
  const out = $('anthropic-probe-result');
  btn.disabled = true;
  setResult(out, 'wait', 'Asking the model to call a tool…');
  const mine = ++probeSeq;
  const r = await api('anthropic-probe', { key: $('anthropic-key').value.trim(), model: $('anthropic-model').value.trim() }).catch(() => null);
  if (mine !== probeSeq) { btn.disabled = false; return; }
  const st = probeStatus(r);
  setResult(out, st.kind, st.text);
  btn.disabled = !$('anthropic-model').value.trim();
}

// fillPick fills a model <select> (hidden when empty); picking one puts
// it in the text input, which stays editable.
function fillPick(sel, groups, current, prompt) {
  sel.textContent = '';
  const n = groups.reduce((k, g) => k + g.ids.length, 0);
  sel.classList.toggle('hidden', n === 0);
  if (!n) return;
  const first = document.createElement('option');
  first.value = ''; first.textContent = prompt + ' (' + n + ')';
  sel.appendChild(first);
  for (const g of groups) {
    const parent = g.label ? document.createElement('optgroup') : sel;
    if (g.label) { parent.label = g.label; sel.appendChild(parent); }
    for (const id of g.ids) {
      const o = document.createElement('option');
      o.value = id; o.textContent = id;
      parent.appendChild(o);
    }
  }
  sel.value = groups.some((g) => g.ids.includes(current)) ? current : '';
}

// The voice pickers: once the chosen card's key checks out, "You'll
// talk to …" with the model (from the key's Live models) and the voice.
let voiceSeq = 0;
function voiceCtx() {
  return {
    vertexOK, geminiValid, openaiValid,
    geminiSaved: !!(state && state.keys.gemini), geminiTyped: !!$('gemini-key').value.trim(),
    openaiSaved: !!(state && state.keys.openai), openaiTyped: !!$('openai-key').value.trim(),
  };
}

async function refreshVoicePick() {
  const voice = choices().voice;
  const box = $('voice-pick');
  $('vertex-voice-wait').classList.toggle('hidden', voice !== 'vertex' || vertexOK);
  if (!state || card() !== 'custom' || !pickReady(voice, voiceCtx())) { box.classList.add('hidden'); voiceSeq++; return; }
  const fam = family(voice);
  const pick = pickOf(state, voice);
  if (!chosen[fam]) chosen[fam] = { model: pick.model, voice: pick.voice };
  fillVoiceNames(pick.voices, chosen[fam].voice);
  box.classList.remove('hidden');
  showTalkLine();
  const key = voice === 'gemini' ? $('gemini-key').value.trim() : voice === 'openai' ? $('openai-key').value.trim() : '';
  const cacheKey = voice + '|' + key;
  let r = voiceLists[cacheKey];
  if (!r) {
    const mine = ++voiceSeq;
    fillVoiceModels([chosen[fam].model], chosen[fam].model);
    setResult($('voice-models-status'), 'wait', 'Listing the Live models…');
    r = await api('voice-models', { provider: voice, key }).catch(() => null);
    if (mine !== voiceSeq || choices().voice !== voice) return;
    if (r && !r.error) voiceLists[cacheKey] = r;
  }
  fillVoiceModels(modelOptions(r, chosen[fam].model), chosen[fam].model);
  const st = modelsLine(r);
  setResult($('voice-models-status'), st.kind, st.text);
}

function fillVoiceModels(ids, current) {
  const sel = $('voice-model');
  sel.textContent = '';
  for (const id of ids) {
    const o = document.createElement('option');
    o.value = id; o.textContent = id;
    sel.appendChild(o);
  }
  sel.value = current;
}

function fillVoiceNames(names, current) {
  const sel = $('voice-name');
  sel.textContent = '';
  for (const n of names) {
    const o = document.createElement('option');
    o.value = n; o.textContent = n;
    sel.appendChild(o);
  }
  sel.value = current;
}

function showTalkLine() {
  const voice = choices().voice;
  const c = chosen[family(voice)];
  if (c) $('voice-line').textContent = talkLine(voice, c.model, c.voice);
  renderSummary();
}

// Live check of the Vertex block: the key (or the saved one, for its own
// project), the project and, for the voice, the location.
let vertexTimer = null;
let vertexSeq = 0;
function checkVertex(keepPick) {
  clearTimeout(vertexTimer);
  const out = $('vertex-result');
  const voice = choices().voice === 'vertex';
  const c = chosen.gemini;
  const body = validateBody({ key: $('vertex-key').value, project: $('vertex-project').value, location: $('vertex-location').value, voice, model: c && c.model }, state);
  const mine = ++vertexSeq;
  // A new model is checked with the pickers left in place.
  if (!keepPick) { vertexOK = false; refreshVoicePick(); }
  if (!body) { setResult(out, '', ''); return; }
  if (body.wait) { setResult(out, 'wait', body.wait); return; }
  setResult(out, 'wait', voice ? 'Checking the key, the project and the location…' : 'Checking the key and the project…');
  vertexTimer = setTimeout(async () => {
    const r = await api('validate', body).catch(() => null);
    if (mine !== vertexSeq) return;
    const st = checkLine(r);
    setResult(out, st.kind, st.text);
    const ok = voice && r && r.status !== 'fail';
    if (keepPick && !ok) {
      // The picked model failed at this location: the pickers stay, so
      // another model can be picked.
      setResult($('voice-models-status'), 'fail', st.text);
      return;
    }
    vertexOK = ok;
    refreshVoicePick();
  }, 600);
}

// Live validation: a pasted key is checked (debounced) before saving.
function liveValidate(input, result, kind, extra, onOk) {
  let timer = null;
  let seq = 0;
  const stop = stops[kind] = () => { clearTimeout(timer); seq++; };
  input.addEventListener('input', () => {
    stop();
    const key = input.value.trim();
    if (!key) { setResult(result, '', ''); return; }
    if (key.length < 20 && kind !== 'compat') { setResult(result, 'wait', 'Keep pasting…'); return; }
    setResult(result, 'wait', 'Checking the key…');
    const mine = seq;
    const body = Object.assign({ kind, key }, extra ? extra() : {});
    timer = setTimeout(async () => {
      const r = await api('validate', body).catch(() => ({ status: 'fail', detail: 'sheepdog did not answer' }));
      if (mine !== seq) return;
      setResult(result, r.status, keyLine(r, KEYS[kind] || presetById(state.presets, shownPreset).label));
      if (r.status !== 'fail' && onOk) onOk();
    }, 600);
  });
}

async function saveModels() {
  const btn = $('save-models');
  const { voice, orch, model } = choices();
  // An empty model means the default, so a saved one is sent again.
  const savedGemini = state.orchestrator.preset === 'gemini' ? state.orchestrator.model || '' : '';
  const fam = family(voice);
  const pickBody = chosen[fam] && !$('voice-pick').classList.contains('hidden') ? changed(pickOf(state, voice), chosen[fam].model, chosen[fam].voice) : {};
  const body = {
    ...pickBody,
    gemini_key: $('gemini-key').value.trim(), voice, openai_key: $('openai-key').value.trim(),
    orchestrator: orchValue(orch), deepseek_key: $('deepseek-key').value.trim(),
    anthropic_key: $('anthropic-key').value.trim(), anthropic_model: model || $('anthropic-model').value.trim(), gemini_model: card() === 'custom' ? $('gemini-model').value.trim() : savedGemini,
    compat: { name: $('compat-name').value.trim(), base_url: $('compat-base').value.trim(), model: $('compat-model').value.trim(), key: $('compat-key').value.trim(), reuse_key: $('openai-reuse').checked },
    vertex: { key: $('vertex-key').value.trim(), project: $('vertex-project').value.trim(), location: $('vertex-location').value.trim(), model: $('vertex-model').value.trim() },
  };
  btn.disabled = saving = true;
  renderRows();
  $('models-msg').textContent = voice === 'none' ? 'Saving…' : 'Checking the keys…';
  const old = state.boot;
  const r = await api('keys', body).catch((e) => ({ error: String(e) }));
  if (!r.ok) {
    btn.disabled = saving = false;
    renderRows();
    $('models-msg').textContent = r.checks ? 'Nothing was saved.' : r.error || 'Not saved.';
    // A check is named by the key's variable, or "<company> …"; what is no company here is the agents' own server.
    const fields = { GEMINI_API_KEY: 'gemini', gemini: 'gemini', DEEPSEEK_API_KEY: 'deepseek', deepseek: 'deepseek', ANTHROPIC_API_KEY: 'anthropic', anthropic: 'anthropic', VERTEX_API_KEY: 'vertex', OPENAI_API_KEY: voice === 'openai' ? 'openai' : 'compat', 'openai voice key': 'openai' };
    const p = currentPreset();
    const bad = [];
    for (const c of (r.checks || []).filter((x) => x.status === 'fail')) {
      if (/ voice model$/.test(c.name)) { // the key is good
        $('models-msg').textContent += ' ' + c.detail.replace(/wss?:\/\/\S+/, 'the voice service') + (card() === 'custom' ? '. Pick another voice model.' : '. Try again, or pick another voice model in Custom.');
        continue;
      }
      const kind = fields[c.name] || fields[c.name.split(' ')[0]] || 'compat';
      const id = kind + '-result';
      const empty = KEYS[kind] && !state.keys[kind] && !$(kind + '-key').value;
      setResult($(id), 'fail', empty ? '✗ Paste your ' + KEYS[kind] + ' key.' : keyLine(c, KEYS[kind] || (kind === 'compat' && p ? p.label : '')));
      bad.push(kind + '-key');
    }
    const first = [...$('models-form').querySelectorAll('input[id]')].find((i) => bad.includes(i.id)); // in the order of the page
    if (first && KEYS[first.id.replace('-key', '')]) openKey(first.id.replace('-key', ''));
    else if (first) first.focus();
    return;
  }
  clearKeys();
  $('models-msg').textContent = voice === 'none' ? 'Saved. Restarting Sheepdog…' : 'Saved. Restarting sheepdog with your keys…';
  const reloaded = await waitForReload(old, 20000);
  if (!reloaded) { btn.disabled = saving = false; renderRows(); $('models-msg').textContent = 'Saved, but sheepdog did not come back yet. Run `sheepdog status` in a terminal.'; return; }
  // The voice connects in the background: give it a few seconds.
  for (let i = 0; i < 16 && state.voice.status !== 'connected' && !state.voice.problem && !state.voice.no_voice; i++) {
    await new Promise((res) => setTimeout(res, 500));
    await loadState();
  }
  saving = false;
  const changedHere = shown === 'models';
  if (changedHere) go(''); // to its row
  else { renderedBoot = null; render(); }
  if (!changedHere || title(state).bad) $('title').focus();
  runChecks();
}

async function runChecks() {
  checksAsked = true;
  checks = undefined;
  renderRows();
  checks = await api('checks').catch(() => null);
  if (checksRow(checks, state).open) checksOpen = true;
  renderRows();
}

// renderChecks lists what fails first and folds what passed; rebuilt only when it changes.
function renderChecks() {
  const c = checksRow(checks, state);
  setRow('checks', c);
  const key = JSON.stringify(c);
  if ($('checks').dataset.key === key) return;
  $('checks').dataset.key = key;
  $('checks').replaceChildren(...c.fail.map((x) => checkItem(x, 'fail', '✗')), ...c.warn.map((x) => checkItem(x, 'warn', '!')));
  $('checks-list').replaceChildren(...c.ok.map((x) => checkItem(x, 'ok', '✓')));
  $('checks-ok').classList.toggle('hidden', !c.ok.length);
  $('checks-passed').textContent = c.ok.length + (c.ok.length === 1 ? ' check' : ' checks') + ' passed';
}

function checkItem(c, status, mark) {
  const li = document.createElement('li');
  li.className = status;
  const icon = document.createElement('span');
  icon.className = 'icon'; icon.setAttribute('aria-label', status);
  icon.textContent = mark;
  const text = document.createElement('span');
  text.textContent = c.name + ': ' + c.detail;
  li.append(icon, text);
  if (c.fix && status !== 'ok') {
    const fix = document.createElement('span');
    fix.className = 'fix'; fix.textContent = 'Fix: ' + c.fix;
    li.append(fix);
  }
  return li;
}

async function saveService() {
  $('save-service').disabled = true;
  setRow('login', { line: 'Turning on…', note: 'Installs a background service for your user, no admin rights (about 10 seconds).' });
  const old = state.boot;
  const r = await api('service', { install: true }).catch((e) => ({ error: String(e) }));
  if (r.handoff) await waitForReload(old, 30000);
  loginFailed = r.error ? { line: 'Off', note: r.error } : { line: 'Off', note: 'The service did not install: see', code: 'sheepdog logs' };
  $('save-service').disabled = false;
  await loadState();
  if (state.service.installed) $('h-login').focus();
}

// setShell saves the "Shell from your phone" switch (web.shell); it
// applies at once, with no restart.
async function setShell(on) {
  const box = $('shell-on');
  box.disabled = true;
  const r = await api('shell', { enable: on }).catch((e) => ({ error: String(e) }));
  box.disabled = false;
  if (r.error) { box.checked = !on; $('shell-note').textContent = shellSaved(r); return; }
  await loadState();
}

// setTsnet saves the Tailscale certificate switch (web.tailscale_https);
// turning it on fetches the certificate first, which can take a while.
let tsnetFailed = ''; // why the last try failed: it stays until the next one
async function setTsnet(on) {
  const box = $('tsnet-on');
  box.disabled = true;
  tsnetFailed = '';
  if (on) $('tsnet-note').textContent = 'Asking Tailscale for a certificate…';
  const r = await api('tailscale_https', { enable: on }).catch((e) => ({ error: String(e) }));
  box.disabled = false;
  if (r.error) { tsnetFailed = tsnetSaved(r, on); renderPair(); return; }
  await loadState();
}

async function setPhone(enable) {
  const msgEl = $('phone-msg');
  msgEl.textContent = enable ? 'Turning phone access on…' : 'Saving…';
  const old = state.boot;
  const r = await api('phone', { enable }).catch((e) => ({ error: String(e) }));
  if (r.error) { msgEl.textContent = r.error; return; }
  const back = await waitForReload(old, 20000);
  const text = phoneSaved(enable, back, state.phone);
  msgEl.textContent = text;
  render();
  if (!state.phone.enabled) { if (shown === 'phone') go(''); } else if (!shown) go('phone'); else if (shown === 'phone') $('title').focus();
}

// The one-time pairing code: GET /api/pair says when it expires, the QR
// shows the same code; fresh asks for a new one.
// A phone's browser stays at the address it opens, so the code is asked for
// with the way picked (via); the code itself stays the same.
let codeExpires = '', codeDrawn = '', codeSeq = 0;
let code = {}, picked = ''; // the last answer; the way picked by hand
let listed = []; // the devices
const pairVia = (ways) => ($('use-app').checked ? '' : wayOf(picked, ways || []));
const cameIn = () => listed.find((d) => d.id === code.by) || null; // code.by: the device that used the code shown

async function showCode(fresh) {
  const mine = ++codeSeq;
  const ask = (q) => fetch('/api/pair' + q, { cache: 'no-store', signal: AbortSignal.timeout(8000) }).then((x) => x.json()).catch(() => ({ error: 'Sheepdog did not answer.' }));
  let got = await ask(fresh ? '?new=1' : '');
  const via = pairVia(got.via);
  if (via && got.link) got = await ask('?via=' + via);
  if (mine !== codeSeq) return; // another choice since
  code = { via: code.via, ...got, fresh };
  codeExpires = code.expires || '';
  $('qr').src = '/api/pair/qr.svg?' + (via ? 'via=' + via + '&' : '') + 't=' + Date.now();
  tickCode();
  renderPair();
}

function renderPair() {
  const app = $('use-app').checked, ways = code.via || [], way = pairVia(code.via), came = cameIn();
  const show = (id, on) => $(id).classList.toggle('hidden', !on);
  show('ways', !app && way);
  for (const w of ['lan', 'tailscale']) { show('way-' + w + '-box', ways.includes(w)); $('way-' + w).checked = way === w; }
  show('get-tailscale', ways.length && !ways.includes('tailscale'));
  show('steps-browser', !app);
  show('steps-app', app);
  show('step-warning', !code.trusted);
  const name = new URLSearchParams((code.link || '').split('#')[1]).get('n');
  setText($('step-done'), 'The phone says “Connected to ' + (name || 'this computer') + '”');
  setText($('code-opens'), !app && code.opens ? 'Opens ' + code.opens.replace(/:\d+$/, '') : '');
  show('code-box', !came && code.link);
  setText($('phone-connected'), came ? '✓ ' + came.name + ' is connected' : '');
  show('not-yours', came);
  if (!came) setText($('remove-msg'), '');
  show('code-failed', !came && code.error);
  setText($('code-error'), 'No code: ' + code.error);
  const ts = tsnetSwitch(state.phone);
  show('tsnet-box', ts.show);
  $('tsnet-on').checked = ts.checked;
  setText($('tsnet-title'), ts.title);
  if (!$('tsnet-on').disabled) setText($('tsnet-note'), tsnetFailed || ts.note);
}

async function another() {
  await showCode(true);
  $('new-code').focus();
}

function tickCode() {
  const left = countdown(codeExpires, Date.now());
  const el = $('code-expiry');
  if (!el) return;
  el.textContent = left ? 'Works once, for ' + left + '.' : 'This code has expired.';
  $('qr').classList.toggle('expired', !left);
}

// Devices: the paired phones, Macs and browsers, each with rename and revoke.
async function loadDevices() {
  const r = await fetch('/api/devices', { cache: 'no-store' }).then((x) => x.json()).catch(() => null);
  if (!r || !Array.isArray(r.devices)) return;
  if (code.code_id && r.paired && r.paired.code_id === code.code_id) code.by = r.paired.device_id; // kept: the daemon tells only the last code used
  listed = r.devices;
  if (shown === 'phone' && code.by && !cameIn()) await showCode(false); // it was removed, and its code is spent
  renderPair();
  if (devices !== r.devices.length) { devices = r.devices.length; renderRows(); }
  const list = $('devices');
  const key = JSON.stringify(r.devices.map((d) => [d.id, d.name, d.kind, d.last_seen]));
  if (list.dataset.key === key) return;
  list.dataset.key = key;
  list.textContent = '';
  for (const d of r.devices) {
    const li = document.createElement('li');
    const name = document.createElement('span');
    name.className = 'name'; name.textContent = d.name;
    const meta = document.createElement('span');
    meta.className = 'meta'; meta.textContent = deviceKind(d) + ' · ' + lastSeen(d, Date.now());
    const rename = document.createElement('button');
    rename.textContent = 'Rename'; rename.setAttribute('aria-label', 'Rename ' + d.name);
    rename.addEventListener('click', async () => {
      const n = prompt('Name for this device', d.name);
      if (!n || !n.trim()) return;
      await deviceCall('PATCH', '/api/devices/' + encodeURIComponent(d.id), { name: n.trim() });
    });
    const revoke = document.createElement('button');
    revoke.textContent = 'Revoke'; revoke.setAttribute('aria-label', 'Revoke ' + d.name);
    revoke.addEventListener('click', async () => {
      if (!confirm('Revoke ' + d.name + '? It disconnects now and must scan a new code to come back.' + (assistants.inUse() ? ' An AI personal assistant it connected stays: look at AI personal assistants.' : ''))) return;
      await deviceCall('DELETE', '/api/devices/' + encodeURIComponent(d.id), {});
    });
    li.append(name, meta, rename, revoke);
    list.append(li);
  }
}

async function deviceCall(method, path, body) {
  const r = await fetch(path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).then((x) => x.json()).catch((e) => ({ error: String(e) }));
  $('devices-msg').textContent = r.error || '';
  $('devices').dataset.key = '';
  await loadDevices();
  return r;
}

function stopDemoOnClose() {
  if (state && state.demo && state.demo.running) {
    fetch('/api/setup/demo', { method: 'POST', keepalive: true, headers: { 'Content-Type': 'application/json' }, body: '{"action":"stop"}' });
  }
}

// Find models: GET {base}/models through the daemon, and fill the Model
// input's datalist. Free; it also runs once after the compat key checks out.
// It is about the preset whose fields are shown, also after a look at another choice.
let findSeq = 0;
// compatBody is the preset, name, base URL, key and reuse choice of a
// models, probe or validate request.
function compatBody() {
  const p = presetById(state.presets, shownPreset);
  const other = !p || p.kind === 'other';
  return {
    preset: other ? '' : p.id, name: other ? $('compat-name').value.trim() : p.id,
    base_url: other ? $('compat-base').value.trim() : p.base_url,
    key: $('compat-key').value.trim(), reuse: !other && !!p.reuse_offered && $('openai-reuse').checked,
  };
}

async function findModels() {
  const status = $('compat-models-status');
  const p = presetById(state.presets, shownPreset);
  const body = compatBody();
  if (!body.base_url) { setResult(status, 'fail', 'Type the Base URL first (it usually ends in /v1). You can still type the model name.'); return; }
  const mine = ++findSeq;
  $('find-models').disabled = true;
  setResult(status, 'wait', p && p.local ? 'Checking whether ' + p.label + ' is running…' : 'Looking for models…');
  const r = await api('models', body).catch(() => null);
  if (mine !== findSeq) return;
  $('find-models').disabled = false;
  if (p && p.local) {
    const ll = localLine(p, r);
    setResult($('local-status'), ll.kind, ll.text);
  }
  const st = modelsStatus(r);
  const ok = st.kind === 'ok';
  fillModels(ok ? r.models : [], ok && r.tool_info);
  if (p && p.local && !ok) setResult(status, '', '');
  else setResult(status, st.kind, st.text);
  const fill = ok ? modelToFill($('compat-model').value, $('compat-model').dataset.auto === '1', r) : null;
  if (fill) {
    $('compat-model').value = fill;
    $('compat-model').dataset.auto = '1';
    $('compat-model-pick').value = fill;
    $('probe-tools').disabled = false;
  }
  renderSummary();
}

function fillModels(models, toolInfo) {
  const list = $('compat-models');
  list.textContent = '';
  for (const o of datalistOptions(models)) {
    const opt = document.createElement('option');
    opt.value = o.value;
    if (o.label) opt.label = o.label;
    list.appendChild(opt);
  }
  fillPick($('compat-model-pick'), pickGroups(models, toolInfo), $('compat-model').value, 'Choose from the models found');
}

// Test tool calling: one small request, only on this click.
async function probeTools() {
  const btn = $('probe-tools');
  const out = $('probe-result');
  btn.disabled = true;
  setResult(out, 'wait', 'Asking the model to call a tool…');
  const mine = ++probeSeq;
  const r = await api('probe', Object.assign(compatBody(), { model: $('compat-model').value.trim() })).catch(() => null);
  if (mine !== probeSeq) return;
  const st = probeStatus(r);
  setResult(out, st.kind, st.text);
  btn.disabled = !$('compat-model').value.trim();
}

function init() {
  for (const id of ['anthropic-model', 'gemini-model', 'vertex-model', 'compat-model', 'compat-name']) $(id).addEventListener('input', renderSummary);
  for (const id of ['anthropic-model-pick', 'gemini-model-pick', 'compat-model-pick']) $(id).addEventListener('change', renderSummary);
  $('find-models').addEventListener('click', findModels);
  $('probe-tools').addEventListener('click', probeTools);
  $('compat-model').addEventListener('input', () => {
    $('compat-model').dataset.auto = '';
    $('probe-tools').disabled = !$('compat-model').value.trim();
    setResult($('probe-result'), '', '');
  });
  $('compat-model-pick').addEventListener('change', () => {
    const v = $('compat-model-pick').value;
    if (!v) return;
    $('compat-model').value = v;
    $('compat-model').dataset.auto = '';
    $('probe-tools').disabled = false;
    setResult($('probe-result'), '', '');
  });
  $('gemini-model-pick').addEventListener('change', () => {
    if ($('gemini-model-pick').value) $('gemini-model').value = $('gemini-model-pick').value;
  });
  $('openai-reuse').addEventListener('change', () => {
    renderCompatPanel();
    findSeq++;
    fillModels([], false);
    setResult($('compat-models-status'), '', '');
    if (autoFind(currentPreset(), { reuse: $('openai-reuse').checked, keyValid: compatKeyValid })) findModels();
  });
  for (const id of ['compat-base', 'compat-name']) {
    $(id).addEventListener('input', () => {
      findSeq++;
      stops.compat();
      compatKeyValid = false;
      $('find-models').disabled = false;
      fillModels([], false);
      for (const res of ['compat-result', 'compat-models-status', 'probe-result']) setResult($(res), '', '');
    });
  }
  liveValidate($('gemini-key'), $('gemini-result'), 'gemini', null, () => { geminiValid = true; refreshVoicePick(); if (card() === 'custom' && choices().orch === 'gemini') loadGeminiModels(); });
  liveValidate($('openai-key'), $('openai-result'), 'openai', null, () => { openaiValid = true; refreshVoicePick(); });
  $('gemini-key').addEventListener('input', () => { geminiValid = false; refreshVoicePick(); });
  $('openai-key').addEventListener('input', () => { openaiValid = false; refreshVoicePick(); });
  $('voice-model').addEventListener('change', () => {
    const voice = choices().voice;
    chosen[family(voice)].model = $('voice-model').value;
    showTalkLine();
    if (voice === 'vertex') checkVertex(true);
  });
  $('voice-name').addEventListener('change', () => {
    chosen[family(choices().voice)].voice = $('voice-name').value;
    showTalkLine();
  });
  liveValidate($('deepseek-key'), $('deepseek-result'), 'deepseek');
  liveValidate($('anthropic-key'), $('anthropic-result'), 'anthropic', null, () => { anthropicValid = true; if (card() === 'custom') loadAnthropicModels(); });
  $('anthropic-key').addEventListener('input', () => { anthropicValid = false; });
  $('anthropic-find').addEventListener('click', loadAnthropicModels);
  $('anthropic-probe').addEventListener('click', probeAnthropic);
  $('anthropic-model').addEventListener('input', () => {
    $('anthropic-probe').disabled = !$('anthropic-model').value.trim();
    setResult($('anthropic-probe-result'), '', '');
  });
  $('anthropic-model-pick').addEventListener('change', () => {
    const v = $('anthropic-model-pick').value;
    if (!v) return;
    $('anthropic-model').value = v;
    $('anthropic-probe').disabled = false;
    setResult($('anthropic-probe-result'), '', '');
  });
  liveValidate($('compat-key'), $('compat-result'), 'compat', () => { const b = compatBody(); return { base_url: b.base_url, name: b.name, preset: b.preset }; }, () => { compatKeyValid = true; findModels(); });
  $('compat-key').addEventListener('input', () => { compatKeyValid = false; });
  for (const id of ['vertex-key', 'vertex-project', 'vertex-location']) $(id).addEventListener('input', () => checkVertex(false));
  $('save-models').addEventListener('click', saveModels);
  $('models-form').addEventListener('keydown', (e) => { if (e.key === 'Enter' && /-key$/.test(e.target.id)) $('save-models').click(); });
  for (const kind of Object.keys(KEYS)) $(kind + '-replace').addEventListener('click', () => openKey(kind));
  $('run-checks').addEventListener('click', runChecks);
  claudeCode = mountClaudeCode($('claude-code'));
  for (const name of FLOWS) $(name + '-show').addEventListener('click', () => go(name));
  $('checks-show').addEventListener('click', () => { checksOpen = !checksOpen; renderRows(); });
  $('back').addEventListener('click', () => go(''));
  window.addEventListener('popstate', () => {
    if (saving && shown === 'models') history.pushState({ flow: true }, '', '#models'); // as All settings: off until the save is over
    else view(asked());
  });
  $('save-service').addEventListener('click', saveService);
  assistants = mountAssistants($('claude-web'), { changed: renderRows });
  $('phone-enable').addEventListener('click', () => setPhone(true));
  $('phone-disable').addEventListener('click', () => setPhone(false));
  $('shell-on').addEventListener('change', (e) => setShell(e.target.checked));
  $('tsnet-on').addEventListener('change', (e) => setTsnet(e.target.checked));
  $('new-code').addEventListener('click', () => showCode(true));
  for (const id of ['use-browser', 'use-app']) $(id).addEventListener('change', () => showCode(false));
  for (const w of ['lan', 'tailscale']) $('way-' + w).addEventListener('change', () => { picked = w; showCode(false); });
  $('remove-new').addEventListener('click', async () => {
    await deviceCall('DELETE', '/api/devices/' + encodeURIComponent(cameIn().id), {});
    if (!cameIn()) { $('new-code').focus(); return; }
    $('devices-msg').textContent = '';
    $('remove-msg').textContent = 'Not removed: it is still connected. Try again.';
  });
  $('code-again').addEventListener('click', () => showCode(code.fresh));
  $('another').addEventListener('click', another);
  $('disconnect-all').addEventListener('click', async () => {
    if (!confirm('Disconnect all devices? Every phone and browser will need to scan the code again.')) return;
    const r = await deviceCall('POST', '/api/devices/disconnect-all', {});
    if (!r.error) $('devices-msg').textContent = 'Disconnected ' + r.count + '.';
  });
  $('reset-pairing').addEventListener('click', async () => {
    if (!confirm('Reset pairing? Every phone and browser will need to scan the code again, and each will show a security warning until it does.')) return;
    const r = await deviceCall('POST', '/api/devices/reset-pairing', {});
    if (!r.error) {
      const phoneOn = !!(state && state.phone && state.phone.enabled);
      $('devices-msg').textContent = phoneOn ? 'Pairing reset: new certificate, new code.' : 'Pairing reset: new certificate.';
      if (phoneOn) showCode(false);
    }
  });
  setInterval(tickCode, 1000);
  $('demo-start').addEventListener('click', async () => {
    $('demo-start').disabled = true;
    $('demo-msg').textContent = 'Starting the demo…';
    const r = await api('demo', { action: 'start' }).catch((e) => ({ error: String(e) }));
    $('demo-start').disabled = false;
    if (r.error) { $('demo-msg').textContent = r.error; return; }
    state.demo = r.demo;
    render();
    window.open(r.demo.url + '/voice', '_blank', 'noopener');
  });
  $('demo-stop').addEventListener('click', async () => {
    const r = await api('demo', { action: 'stop' });
    if (r.demo) { state.demo = r.demo; render(); }
  });
  window.addEventListener('pagehide', stopDemoOnClose);
  loadState();
  // Keep the page current (the phone connecting, the voice coming up).
  setInterval(loadState, 3000);
}

init();
