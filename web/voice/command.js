// The command on a question card. A long one shows how it begins and how it ends,
// for the end can be the harmful part, and says how much is between; the answers
// stay in sight below it. How many lines it has only the page knows, so it is
// fitted there; until then all of it stands there.

import { esc } from '../static/markdown.js';

const FIRST = 4, LAST = 2; // lines, as in app.css; where there is little height --first is less
const SPARE = 2; // as many more are shown before a button that would save no room
const open = new Set(); // by question: all of it was asked for

export const commandHTML = (id, command) => `<div class="cmd"><pre>${esc(String(command).trim())}</pre><button type="button" class="whole" data-whole="${esc(id)}" hidden></button><pre class="end" aria-hidden="true"></pre></div>`;

/** What is not shown of a command of so many lines. */
export const between = (lines, first = FIRST) => (lines > first + LAST + SPARE ? lines - first - LAST : 0);

/** After the card in root was drawn, or its width has changed. */
export function fitCommand(root) {
  const box = root?.querySelector?.('.cmd');
  if (!box?.offsetWidth) return;
  const [all, button, end] = box.children, id = button.dataset.whole;
  const style = getComputedStyle(all), hidden = between(Math.round(all.scrollHeight / parseFloat(style.lineHeight)), Number(style.getPropertyValue('--first')) || FIRST), cut = hidden > 0 && !open.has(id);
  box.classList.toggle('cut', cut);
  button.hidden = !hidden;
  const says = cut ? `Show all, ${hidden} more lines` : 'Show less';
  if (button.textContent !== says) button.textContent = says;
  const last = cut ? all.textContent : '';
  if (end.textContent !== last) end.textContent = last;
}

/** Show all, and Show less. */
export function pressWhole(root, id) {
  if (!open.delete(id)) open.add(id);
  fitCommand(root);
}
