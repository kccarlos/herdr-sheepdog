// Unit tests for the starting-point cards and the summary bar: `make test-web`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { cardRadios, cardFor, initialChoice, dataUse, voiceCost, orchCost, summary } from './start.js';

// The table the daemon serves (internal/onboard/start.go; a Go test keeps
// the fixture in step) and the golden summaries Go checks too.
const here = (f) => new URL(f, import.meta.url);
const info = JSON.parse(readFileSync(here('./start.fixture.json'), 'utf8'));
const cases = JSON.parse(readFileSync(here('./summary.cases.json'), 'utf8'));

const presets = [
  { id: 'anthropic', label: 'Anthropic', kind: 'native' },
  { id: 'gemini', label: 'Gemini', kind: 'native' },
  { id: 'deepseek', label: 'DeepSeek', kind: 'native' },
  { id: 'openrouter', label: 'OpenRouter', kind: 'compat' },
  { id: 'ollama', label: 'Ollama', kind: 'compat', local: true },
  { id: 'other', label: 'Other URL', kind: 'other' },
];
const byId = (id) => presets.find((p) => p.id === id);

test('five cards in order: the one without a key first, Custom last', () => {
  assert.deepEqual(info.cards.map((c) => c.id), ['none', 'free', 'recommended', 'opus', 'custom']);
  assert.deepEqual(cardRadios(info, 'none'), { voice: 'none', orch: '' });
  assert.deepEqual([dataUse(info, 'none', ''), summary(info, { voice: 'none' })], ['', '']);
  assert.match(info.cards.find((c) => c.id === 'recommended').need, /Paid DeepSeek key/);
  assert.match(info.cards.find((c) => c.id === 'opus').need, /Paid Anthropic key/);
});

test('a card maps to the voice and orchestrator radios; Custom to none', () => {
  assert.deepEqual(cardRadios(info, 'recommended'), { voice: 'gemini', orch: 'deepseek' });
  assert.deepEqual(cardRadios(info, 'opus'), { voice: 'gemini', orch: 'anthropic', model: 'claude-sonnet-5-6' });
  assert.deepEqual(cardRadios(info, 'free'), { voice: 'gemini', orch: 'gemini' });
  assert.equal(cardRadios(info, 'custom'), null);
  assert.equal(cardRadios(info, 'nope'), null);
});

test('the matching card for a saved setup, else Custom', () => {
  assert.equal(cardFor(info, 'none', 'gemini'), 'none');
  assert.equal(cardFor(info, 'gemini', 'deepseek'), 'recommended');
  assert.equal(cardFor(info, 'gemini', 'anthropic'), 'opus');
  assert.equal(cardFor(info, 'gemini', 'gemini'), 'free');
  assert.equal(cardFor(info, 'openai', 'anthropic'), 'custom');
  assert.equal(cardFor(info, 'vertex', 'vertex'), 'custom');
  assert.equal(cardFor(info, 'gemini', 'ollama'), 'custom');
});

test('nothing saved selects the free trial; a saved setup selects its card', () => {
  // A fresh daemon reports its defaults: Gemini for both.
  assert.deepEqual(initialChoice(info, 'gemini', 'gemini'), { card: 'free', voice: 'gemini', orch: 'gemini' });
  assert.deepEqual(initialChoice(info, 'gemini', 'deepseek'), { card: 'recommended', voice: 'gemini', orch: 'deepseek' });
  assert.deepEqual(initialChoice(info, 'openai', 'ollama'), { card: 'custom', voice: 'openai', orch: 'ollama' });
});

test('a card about one model is not selected over another', () => {
  const sonnet = info.cards.find((c) => c.id === 'opus').model;
  assert.equal(initialChoice(info, 'gemini', 'anthropic', sonnet).card, 'opus');
  assert.equal(initialChoice(info, 'gemini', 'anthropic', 'claude-opus-5-5').card, 'custom');
});

test('what the companies may do with your words follows the voice and the orchestrator', () => {
  assert.match(dataUse(info, 'gemini', 'gemini'), /what your agents show/);
  assert.match(dataUse(info, 'gemini', 'deepseek'), /^DeepSeek may train/);
  assert.match(dataUse(info, 'gemini', 'ollama'), /^With a free Gemini key/);
  assert.equal(dataUse(info, 'openai', 'gemini'), dataUse(info, 'gemini', 'gemini'));
  assert.equal(dataUse(info, 'openai', 'ollama'), '');
  for (const voice of ['openai', 'vertex']) assert.equal(dataUse(info, voice, 'deepseek'), 'DeepSeek may train on what it reads, unless you opt out by email.');
});

test('cost lines', () => {
  assert.equal(voiceCost(info, 'gemini'), 'free with daily limits');
  assert.equal(voiceCost(info, 'vertex'), 'billed to your Google Cloud project');
  assert.equal(voiceCost(info, 'openai'), '$0.05/min of open session');
  assert.equal(orchCost(info, byId('anthropic'), 'claude-opus-5-5'), '$4/$20 per million tokens');
  assert.equal(orchCost(info, byId('anthropic'), 'claude-sonnet-5-5'), '$2/$10 per million tokens');
  assert.equal(orchCost(info, byId('anthropic'), 'claude-future'), 'pay per use');
  assert.equal(orchCost(info, byId('deepseek'), 'deepseek-flash'), 'pay per use');
  assert.equal(orchCost(info, byId('openrouter'), 'x'), 'pay per use');
  assert.equal(orchCost(info, byId('ollama'), 'x'), 'free on this computer');
  assert.equal(orchCost(info, byId('gemini'), 'x'), 'free with daily limits');
  assert.equal(orchCost(info, { id: 'vertex', label: 'Vertex AI', kind: 'native' }, 'x'), 'billed to your Google Cloud project');
});

test('the golden summaries (Go checks the same file)', () => {
  const all = [...presets, { id: 'vertex', label: 'Vertex AI', kind: 'native' }];
  for (const c of cases) {
    const preset = all.find((p) => p.id === c.preset);
    assert.equal(summary(info, { voice: c.voice, voiceModel: c.voice_model, preset, orchModel: c.orch_model, otherName: c.other_name }), c.want);
  }
});
