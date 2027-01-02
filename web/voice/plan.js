// The agent's own plan: the steps it wrote down for itself, as one line on its
// row and on its page, where the line opens the list
// (dev/reference/ws-contract.md "An agent's plan"). Not the documents of
// plans.js. It is only read here.

import { sign } from '../projects/parts.js';
import { esc } from '../static/markdown.js';
import { put } from './screens.js';

const AGAIN_MS = 3000; // a lost request is made once more, so much later
const $ = (id) => document.getElementById(id);
const TICK = '<svg class="sign s-checked" viewBox="0 0 20 20" aria-hidden="true"><path class="o" d="M4 10.500l4 4 8-9"/></svg>';
const SIGNS = { done: TICK, now: sign('working'), open: sign('idle') };
const SAYS = { done: 'Done', now: 'Now', open: 'Not started' };

/** The line of a working agent, "" without a plan. */
export const planWords = (plan) => (plan ? `${plan.step} of ${plan.total} · ${plan.text}` : '');

/** What the page shows of a plan, null for no line. plan: the agent's own in the
 * state, while it works; full: the steps as they were read last. */
export function planLook(plan, full) {
  if (plan) return { sign: 'working', words: planWords(plan), says: `Step ${plan.step} of ${plan.total}, ${plan.text}. Show the plan` };
  if (full?.state !== 'stopped' || !full.steps?.length) return null;
  const words = `Stopped at step ${Math.min(full.steps.filter((s) => s.state === 'done').length + 1, full.steps.length)} of ${full.steps.length}`;
  return { sign: 'stopped', words, says: words + '. Show the plan' };
}

export const stepsHTML = (steps) => steps.map((s) => {
  const look = SIGNS[s.state] ? s.state : 'open';
  return `<li class="${look}"${look === 'now' ? ' aria-current="step"' : ''}>${SIGNS[look]}<span><span class="sr">${SAYS[look]}: </span>${esc(s.text)}</span></li>`;
}).join('');

/** state: the page's; read: gets an address as JSON; repaint: paints the page again. */
/** opened: its list has opened, so the other one closes. */
export function createPlan({ state, read, repaint, opened = () => {} }) {
  let pane = '', open = false;
  let full = null, asked = ''; // the steps, and the moment they were asked for

  async function ask(a, moment, again = false) {
    asked = moment;
    const got = await read('/api/agents/' + encodeURIComponent(a.pane_id) + '/plan').catch(() => null);
    if (asked !== moment) return;
    if (!got && !again) return void setTimeout(() => { if (asked === moment) ask(a, moment, true); }, AGAIN_MS);
    full = got; // null: asked again with the agent's next change
    repaint();
  }

  /** a: the agent whose chat or last words are on the page, else null. */
  function paint(a) {
    if (a && a.pane_id !== pane) { pane = a.pane_id; open = false; full = null; asked = ''; }
    const rests = a?.state === 'done' || a?.state === 'idle';
    const can = a && !a.view_only && state.features?.includes?.('agent-plan');
    const moment = can && (rests || a.plan) ? JSON.stringify([pane, a.state, a.state_since, a.plan]) : '';
    // A working agent says its step itself: the list is read when it is looked at.
    if (moment && moment !== asked && (rests || open)) ask(a, moment);
    if (!moment && can) { full = null; asked = ''; }
    const look = can ? planLook(a.plan, rests ? full : null) : null;
    $('plan-line').hidden = !look;
    if (!look) { $('plan-steps').hidden = true; return; }
    const steps = full?.steps || [];
    put($('plan-sign'), () => sign(look.sign));
    $('plan-words').textContent = look.words;
    $('plan-line').className = look.sign;
    $('plan-line').setAttribute('aria-label', look.says);
    $('plan-line').setAttribute('aria-expanded', String(open));
    put($('plan-steps'), () => stepsHTML(steps));
    const list = $('plan-steps'), opens = list.hidden && open && steps.length > 0;
    list.hidden = !open || !steps.length;
    const at = opens && (list.querySelector('.now') || list.querySelector('.open'));
    if (at) list.scrollTop = at.offsetTop - list.firstElementChild.offsetTop - (list.clientHeight - at.offsetHeight) / 2;
  }

  $('plan-line').addEventListener('click', () => { open = !open; if (open) opened(); repaint(); });

  return { paint, close: () => { open = false; }, escape() {
    if ($('plan-steps').hidden) return false;
    open = false;
    repaint();
    $('plan-line').focus({ preventScroll: true });
    return true;
  } };
}
