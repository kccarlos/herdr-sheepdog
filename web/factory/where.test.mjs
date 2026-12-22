// What /factory offers depends on the daemon's computer and this browser.
import test from 'node:test';
import assert from 'node:assert/strict';
import { renderAskCardsHTML, pairBoxHTML } from './asks.js';

const ask = { id: 'a1', kind: 'gate', question: 'Tag it?', options: ['Yes', 'No'], recommend: 'Yes' };

test('an unpaired browser on Linux gets no button, only how to answer', () => {
  const html = renderAskCardsHTML([ask], { os: 'linux', paired: false, voice: true });
  assert.doesNotMatch(html, /<button/);
  assert.match(html, /Answer by speaking: on the <a href="\/voice">voice page/);
  assert.match(renderAskCardsHTML([ask], { os: 'linux', paired: false, voice: false }), /Answer on your phone, or set up the voice/);
  for (const state of [{ os: 'linux', paired: true, voice: true }, { os: 'darwin', paired: false, voice: true }]) {
    const other = renderAskCardsHTML([ask], state);
    assert.match(other, /<button/);
    assert.match(other, /Or say your answer/);
  }
  assert.doesNotMatch(renderAskCardsHTML([ask], { os: 'darwin', voice: false }), /say your answer/);
});

test('pairing on Linux names no Mac to sit at and asks for no code', () => {
  const linux = pairBoxHTML({ os: 'linux' });
  assert.doesNotMatch(linux, /On this Mac|<input|Download/);
  assert.match(linux, /cannot be paired with a Linux computer/);
  assert.match(pairBoxHTML({ os: 'darwin' }), /On this Mac[\s\S]*<input/);
});
