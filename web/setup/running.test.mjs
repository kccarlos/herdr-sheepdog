// Unit tests for the setup page's title and rows: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { title, showRows, talkNote, modelsRow, phoneRow, checksRow } from './running.js';

const start = JSON.parse(readFileSync(new URL('./start.fixture.json', import.meta.url), 'utf8'));
const presets = [
  { id: 'gemini', label: 'Gemini', kind: 'native', default_model: 'g' },
  { id: 'anthropic', label: 'Anthropic', kind: 'native', default_model: start.cards.find((c) => c.id === 'opus').model, note: 'for daily use · about $3 per 100 questions' },
];
const state = (preset, model, more) => ({ start, presets, alerts: [], phone: {}, service: {}, voice: { provider: 'gemini' }, orchestrator: { on: true, preset, provider: preset, model }, ...more });
const alert = { role: 'orchestrator', provider: 'gemini', problem: 'quota', message: 'Quota used up until midnight.', fix: 'wait' };

test('the title says whether you can talk, and the rows stay once something is on', () => {
  const voice = (v, more) => title(state('gemini', 'g', { voice: { provider: 'gemini', ...v }, ...more }));
  assert.deepEqual(voice({ status: 'connected' }), { line: 'Sheepdog is running' });
  assert.equal(voice({ status: 'reconnecting' }).line, 'Connecting…');
  assert.deepEqual(voice({ status: 'closed', problem: 'No.' }), { line: 'The voice is not connected', bad: 'No.' });
  assert.deepEqual(voice({ status: 'reconnecting' }, { alerts: [alert, { ...alert, role: 'voice', message: 'No voice.' }] }), { line: 'The voice is not connected', bad: 'No voice.' });
  const first = state('gemini', 'g', { voice: { setup_needed: true, problem: 'Setup needed' } });
  assert.equal(title(first).line, 'How do you want to use Sheepdog?');
  assert.deepEqual([showRows(first, 0), showRows(first, 1), showRows({ ...first, phone: { enabled: true } }, 0)], [false, true, true]);
  assert.equal(phoneRow({}, 1).line, 'Off, 1 device');
  assert.match(phoneRow({ enabled: true, shell: true }, 0).note, /open a shell here/);
  assert.deepEqual(talkNote({ ok: true, agents: 0 }, true), { line: 'No agents in herdr yet. Start one there, or ', offer: true });
});

test('with no voice chosen everything else is there, and one press adds a voice', () => {
  const none = (orchestrator) => state('gemini', 'g', { voice: { provider: 'gemini', no_voice: true, status: 'closed' }, orchestrator });
  const off = none({ on: false, preset: 'gemini', provider: 'gemini', model: 'g', off_reason: 'no key' });
  assert.deepEqual(title(off), { line: 'Sheepdog is running' });
  assert.equal(showRows(off, 0), true);
  assert.equal(modelsRow(off).line, 'No voice for now');
  assert.match(modelsRow(off).note, /Press Change to add a voice/);
  // A saved orchestrator key still works without a voice.
  const on = modelsRow(none({ on: true, preset: 'anthropic', provider: 'anthropic', model: presets[1].default_model }));
  assert.equal(on.line, 'Claude Sonnet 5.6, no voice');
  assert.match(on.note, /Press Change to add a voice\.$/);
  assert.doesNotMatch(talkNote({ ok: true, agents: 2 }, false, true).line, /Talk/);
  assert.deepEqual(talkNote({ ok: true, agents: 0 }, true, true), { line: 'No agents in herdr yet. Start one there.', offer: false }); // a key is saved, but its demo needs a voice
});

test('the Models row names the real model and only the account in use', () => {
  const claude = state('anthropic', presets[1].default_model, { alerts: [alert] });
  assert.deepEqual(modelsRow(claude), { line: 'Claude Sonnet 5.6, Gemini voice', note: 'About $3 per 100 questions. The voice is free with a free key.' });
  assert.match(modelsRow(state('anthropic', 'claude-opus-5-6')).line, /^Anthropic \(claude-opus-5-6\), /);
  assert.match(modelsRow(state('gemini', 'g')).note, /this is a trial/);
  assert.equal(modelsRow(state('gemini', 'g', { alerts: [alert] })).bad, '✗ ' + alert.message);
  const both = modelsRow(state('gemini', 'g', { alerts: [alert, { ...alert, role: 'voice', message: 'No voice.', fix: 'wait' }] }));
  assert.deepEqual([both.bad, both.note], ['✗ No voice. ' + alert.message, 'Wait. Turn on billing, or choose DeepSeek or Claude.']);
});

test('Checks counts an alert once and opens only for a problem not shown above', () => {
  const s = state('gemini', 'g', { alerts: [alert] });
  const fail = (name) => ({ name, status: 'fail' });
  const row = (checks, st) => { const r = checksRow(checks, st); return [r.line, r.open]; };
  assert.deepEqual(row({ checks: [fail('gemini key')] }, s), ['✗ 1 to fix', false]);
  assert.deepEqual(row({ checks: [fail('web port')] }, s), ['✗ 2 to fix', true]);
  assert.deepEqual(row({ checks: [{ status: 'warn' }] }, state('gemini', 'g')), ['✓ Works, 1 warning', false]);
  assert.deepEqual(row(null, state('gemini', 'g')), ['✗ 1 to fix', true]);
  // 0.1.41 said "No problems found" under "The voice is not connected".
  const down = state('gemini', 'g', { voice: { provider: 'gemini', problem: 'HTTP 404.' } });
  const voice = { name: 'voice', status: 'ok' };
  assert.deepEqual(row({ checks: [voice] }, down), ['✗ 1 to fix', false]);
  assert.deepEqual(checksRow({ checks: [voice] }, down).ok, []);
  assert.deepEqual(row({ checks: [{ ...voice, status: 'fail' }] }, down), ['✗ 1 to fix', false]);
  assert.deepEqual(row({ checks: [] }, { ...down, alerts: [{ ...alert, role: 'voice' }] }), ['✗ 1 to fix', false]);
});
