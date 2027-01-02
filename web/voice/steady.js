// A touch that has moved never answers (a swipe of a row, a scroll that began on
// an answer), also when it returns to the button. The browser makes a click of some
// such touches; this takes it away from the answers, and from the rows that open the
// whole change and the next agent, which stand where an answer was or will be.

const MOVED = 10;
const ANSWERS = '[data-pending-id], [data-decide], [data-edit], [data-next]';

export function onlySteadyTouches(root) {
  let from = null, moved = false;
  const look = (e) => {
    if (from && e.pointerId === from.id && Math.hypot(e.clientX - from.x, e.clientY - from.y) > MOVED) moved = true;
  };
  root.addEventListener('pointerdown', (e) => {
    if (from && e.isPrimary === false) return; // a second finger makes no click
    from = e.pointerType === 'touch' ? { id: e.pointerId, x: e.clientX, y: e.clientY } : null;
    moved = false;
  }, true);
  root.addEventListener('pointermove', look, true);
  root.addEventListener('pointerup', look, true);
  root.addEventListener('click', (e) => {
    if (!moved || e.detail === 0 || !e.target.closest?.(ANSWERS)) return; // detail 0: a key
    e.stopPropagation();
    e.preventDefault();
  }, true);
}

/** After `rest()` no touch or click by a finger or a mouse that comes down within `ms` does
 *  anything: the page has changed under it. Not when it is lifted later either, and no key of the
 *  terminal is held by it. The keyboard goes on. */
export function createRest(root, ms) {
  let until = -Infinity, early = false; // early: the last press came down too soon
  const stop = (e) => { e.stopPropagation(); e.preventDefault(); };
  root.addEventListener('pointerdown', (e) => {
    early = e.timeStamp < until;
    if (early) e.stopPropagation(); // it can still scroll
  }, true);
  root.addEventListener('click', (e) => {
    if (e.detail !== 0 && (early || e.timeStamp < until)) stop(e); // detail 0: a key
  }, true);
  return (now = performance.now()) => { until = now + ms; };
}
