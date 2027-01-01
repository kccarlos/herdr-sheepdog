import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRest, onlySteadyTouches } from './steady.js';

/** The clicks that reach a button after a touch along these points. */
function touch(points, { matches = true, pointerType = 'touch', detail = 1 } = {}) {
  const on = {};
  onlySteadyTouches({ addEventListener: (type, f) => { on[type] = f; } });
  const at = ([clientX, clientY]) => ({ pointerId: 1, isPrimary: true, pointerType, clientX, clientY });
  on.pointerdown(at(points[0]));
  for (const p of points.slice(1, -1)) on.pointermove(at(p));
  on.pointerup(at(points.at(-1)));
  let stopped = false;
  const click = () => { on.click({ detail, target: { closest: () => (matches ? {} : null) }, stopPropagation() { stopped = true; }, preventDefault() {} }); return !stopped; };
  const first = click();
  stopped = false;
  on.pointerdown(at([0, 0])); // the next touch is its own
  on.pointerup(at([0, 0]));
  assert.equal(click(), true);
  return first;
}

test('a touch that moved more than 10 px answers nothing, also back on the button', () => {
  assert.equal(touch([[100, 100], [107, 107]]), true);
  assert.equal(touch([[100, 100], [120, 100], [100, 100]]), false);
  assert.equal(touch([[100, 100], [100, 89]]), false, 'up');
  assert.equal(touch([[100, 100], [160, 100], [100, 100]], { matches: false }), true, 'other buttons are not its matter');
  assert.equal(touch([[100, 100], [160, 100]], { pointerType: 'mouse' }), true, 'a mouse says itself where it lets go');
  assert.equal(touch([[100, 100], [160, 100]], { detail: 0 }), true, 'a key');
});

test('for a moment after the page changed a click does nothing; a key and a later click do', () => {
  let on;
  const rest = createRest({ addEventListener: (_, f) => { on = f; } }, 700);
  const arrives = (timeStamp, detail = 1) => {
    let stopped = false;
    on({ timeStamp, detail, stopPropagation() { stopped = true; }, preventDefault() {} });
    return !stopped;
  };
  assert.equal(arrives(900), true, 'nothing has changed yet');
  rest(1000);
  assert.equal(arrives(1001), false);
  assert.equal(arrives(1699, 2), false, 'the second click of two');
  assert.equal(arrives(1200, 0), true, 'a key');
  assert.equal(arrives(1700), true);
});
