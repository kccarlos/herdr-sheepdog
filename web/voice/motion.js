// The few things that move on an agent's page: one curve, 200 ms, and only how
// high something is and how clear. With Reduce Motion it is simply there.

const EASE = 'cubic-bezier(.2, .8, .2, 1)';
const calm = () => Boolean(globalThis.window?.matchMedia?.('(prefers-reduced-motion: reduce)').matches);
const going = new WeakMap(); // what opens or closes now

/** Words or a sign that changed in their place. */
export const fade = (el) => { el?.animate?.([{ opacity: 0 }, { opacity: 1 }], { duration: 150, easing: EASE }); };

/** Shows or hides el; moves: it opens and closes in its height. was: how high it was, when what is in it has gone already. */
export function reveal(el, show, moves = false, was = 0) {
  const now = going.get(el);
  if (now ? now.show === show : el.hidden === !show) return;
  now?.motion.cancel();
  going.delete(el);
  el.hidden = false;
  const high = [{ height: '0px', overflow: 'clip' }, { height: (show ? el.offsetHeight : was || el.offsetHeight) + 'px', overflow: 'clip' }];
  if (!moves || !el.animate || calm()) { el.hidden = !show; return; }
  const motion = el.animate(show ? high : high.reverse(), { duration: 200, easing: EASE });
  going.set(el, { show, motion });
  motion.onfinish = () => { going.delete(el); el.hidden = !show; };
}
