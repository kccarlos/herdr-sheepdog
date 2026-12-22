import test from 'node:test';
import assert from 'node:assert/strict';
import { showDebugLink, isUnpaired } from './whocan.js';
import { renderApprovalCardsHTML, approvalDigitOption } from './approvals.js';

test('the debug link shows only where the daemon answers /debug', async () => {
  for (const [ok, hidden] of [[true, false], [false, true]]) {
    const link = { hidden: true };
    await showDebugLink(async () => ({ ok }), link);
    assert.equal(link.hidden, hidden);
  }
});

test('only the unpaired browser of this computer counts as unpaired', async () => {
  const as = (kind) => isUnpaired(async () => ({ ok: true, json: async () => ({ kind }) }));
  assert.equal(await as('local'), true);
  assert.equal(await as('browser'), false);
  assert.equal(await isUnpaired(async () => ({ ok: false })), false);
});

test('a factory question has no tap for an unpaired browser', () => {
  const pending = { id: 'fask-1', kind: 'answer_prompt', factory: { kind: 'gate' }, question: 'Tag it?', options: [{ index: 1, label: 'Yes' }] };
  const cards = [{ pending, phase: 'open' }];
  const html = renderApprovalCardsHTML(cards, false, { unpaired: true });
  assert.doesNotMatch(html, /<button/);
  assert.match(html, /Say your answer/);
  assert.equal(approvalDigitOption(cards, '1', { unpaired: true }), null);
  assert.match(renderApprovalCardsHTML(cards, false), /<button/);
  assert.match(renderApprovalCardsHTML([{ pending: { ...pending, factory: undefined }, phase: 'open' }], false, { unpaired: true }), /<button/);
});
