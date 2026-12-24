// The words of the setup page's title, Talk line and rows (no DOM):
// `make test-web`. s is /api/setup/state. A row is { line, bad, note, code }:
// its state, a problem in red, the small print and a command.
import { orchCost, voiceCost } from './start.js';
import { voiceChoice } from './vertex.js';
import { presetById } from './presets.js';

const many = (n, one) => n + ' ' + one + (n === 1 ? '' : 's');
const sentence = (t) => t[0].toUpperCase() + t.slice(1).replace(/\.$/, '') + '.';

// title is the page's heading and why the voice is not connected: the
// daemon's reason, or a problem of the voice's account.
export function title(s) {
  const v = s.voice;
  if (v.setup_needed) return { line: 'How do you want to use Sheepdog?' };
  const a = alertsInUse(s).find((x) => x.role === 'voice');
  if (v.problem || a) return { line: 'The voice is not connected', bad: v.problem || a.message };
  return { line: /connecting$/.test(v.status) ? 'Connecting…' : 'Sheepdog is running' };
}

// showRows: a new computer has no rows; they never vanish once something
// is on, so phone access and devices can always be turned off here.
export function showRows(s, devices) {
  return !s.voice.setup_needed || s.phone.enabled || devices > 0 || !!s.service.installed;
}

// talkNote is the line under Talk to it; offer: the demo link follows.
export function talkNote(h, canDemo, noVoice) {
  if (h.ok && h.agents && noVoice) return { line: many(h.agents, 'agent') + '. Their questions show there.', offer: false };
  if (h.ok && h.agents) return { line: many(h.agents, 'agent') + '. Press Talk, then ask “what\'s going on?”', offer: false };
  if (noVoice) canDemo = false; // this page's demo is one to talk to
  const line = h.ok ? 'No agents in herdr yet. Start one there' : 'herdr is not reachable: ' + h.detail + (h.fix ? '. Fix: ' + h.fix : '');
  return { line: line + (canDemo ? ', or ' : '.'), offer: canDemo };
}

// alertsInUse are the account problems of the voice and the orchestrator
// in use: the daemon also keeps those of a backup provider.
export function alertsInUse(s) {
  return s.alerts.filter((a) => a.provider === (a.role === 'voice' ? s.voice : s.orchestrator).provider);
}

function alertFix(a) {
  if (a.role === 'voice' && a.problem !== 'invalid_key') return sentence(a.fix);
  if (a.problem === 'invalid_key') return 'Press Change and paste a new key.';
  return a.problem === 'quota' && a.provider === 'gemini' ? 'Turn on billing, or choose DeepSeek or Claude.' : sentence(a.fix);
}

export function modelsRow(s) {
  const o = s.orchestrator;
  if (s.voice.no_voice && !o.on) return { line: 'No voice for now', note: 'You answer your agents with a click. Press Change to add a voice.' };
  const p = presetById(s.presets, o.preset) || {};
  const voice = voiceChoice(s.voice);
  const card = s.start.cards.find((c) => c.orch === p.id && c.model && c.model === o.model);
  const usual = !o.model || o.model === p.default_model;
  const name = card ? card.label : (p.kind === 'other' ? o.provider : p.label) + (usual ? '' : ' (' + o.model + ')');
  if (s.voice.setup_needed) return { line: name + '. The voice has no key.', note: 'Paste it above.' };
  const trial = voice === 'gemini' && p.id === 'gemini';
  const line = name + (trial ? ', for voice and agents' : ', ' + { gemini: 'Gemini voice', vertex: 'Gemini voice on Vertex AI', openai: 'GPT-Live voice', none: 'no voice' }[voice]);
  const alerts = alertsInUse(s).sort((a, b) => (b.role === 'voice') - (a.role === 'voice'));
  const all = (f) => [...new Set(alerts.map(f))].join(' ');
  if (alerts.length) return { line, bad: '✗ ' + all((a) => sentence(a.message)), note: all(alertFix) };
  if (!o.on && o.off_reason) return { line, bad: '✗ The orchestrator is off: ' + sentence(o.off_reason) };
  if (trial) return { line, note: 'With a free key this is a trial. For daily use, turn on billing, or choose DeepSeek or Claude.' };
  const price = usual && /(about|under) \$\S+ per 100 questions/.exec(p.note);
  return { line, note: sentence(price ? price[0] : orchCost(s.start, p, o.model)) + (voice === 'none' ? ' Press Change to add a voice.' : voice === 'gemini' ? ' The voice is free with a free key.' : ' The voice: ' + voiceCost(s.start, voice) + '.') };
}

export function phoneRow(p, devices) {
  return {
    line: (p.enabled ? '✓ On' : 'Off') + (devices ? ', ' + many(devices, 'device') : ''),
    note: 'Paired devices can see your agents' + (p.shell ? ' and open a shell here' : '') + '. Encrypted.',
  };
}

export function loginRow(svc) {
  if (!svc.supported) return { line: 'Start it yourself', code: 'sheepdog start' };
  return svc.installed ? { line: '✓ On', note: 'To undo:', code: 'sheepdog service uninstall' } : { line: 'Off', note: 'Also restarts it after a crash.' };
}

// checksRow is the Checks row and its list. r: /api/setup/checks, undefined
// before the first answer, null when sheepdog did not answer. open: a check
// failed that the page does not already show above. The voice is not tried by
// the checks: what the daemon says about its own connection counts.
export function checksRow(r, s) {
  if (r === undefined) return { line: 'Checking…', fail: [], warn: [], ok: [], open: false };
  const alerts = alertsInUse(s);
  const of = (status) => ((r && r.checks) || []).filter((c) => c.status === status);
  const voice = s.voice.problem && !s.voice.setup_needed && !alerts.some((a) => a.role === 'voice');
  const found = of('fail').filter((c) => !(voice && c.name === 'voice') && !alerts.some((a) => c.name.toLowerCase().includes(a.provider)));
  if (!r || !r.checks) found.push({ name: 'Checks', detail: (r && r.error) || 'sheepdog did not answer', fix: 'run sheepdog start, then check again' });
  const fail = [...alerts.map((a) => ({ name: 'Models', detail: a.message, fix: a.fix })), ...(voice ? [{ name: 'Voice', detail: s.voice.problem }] : []), ...found];
  const warn = of('warn');
  const line = fail.length ? '✗ ' + fail.length + ' to fix' : warn.length ? '✓ Works, ' + many(warn.length, 'warning') : '✓ No problems found';
  return { line, fail, warn, ok: of('ok').filter((c) => !(voice && c.name === 'voice')), open: found.length > 0 && !s.voice.setup_needed };
}
