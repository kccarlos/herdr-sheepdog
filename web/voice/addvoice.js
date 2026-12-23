// One line that offers a voice to someone who chose none in setup: it comes
// after the first answer given on this page, and goes for good once it was used.

import { esc } from '../static/markdown.js';

const KEY = 'sheepdog.addVoice'; // '' → 'show' (a question was answered) → 'done'

export function createAddVoice(storage = globalThis.localStorage) {
  let step = '';
  try { step = storage.getItem(KEY) || ''; } catch (_) { /* no storage: for this visit only */ }
  const to = (next) => {
    step = next;
    try { storage.setItem(KEY, next); } catch (_) { /* as above */ }
  };
  return {
    /** cards: the question cards on the screen. local: this is the computer itself, the only place that opens Setup. */
    line(app, cards, { local, host }) {
      if (!app?.voice?.no_voice || app.demo) return '';
      if (!step && cards.some((c) => c.phase === 'answered')) to('show');
      if (step !== 'show') return '';
      return `<p class="addvoice"><span class="grow">${local ? 'You can also talk to Sheepdog.' : `You can also talk to Sheepdog. To add a voice, open Setup on ${esc(host)}.`}</span>${local ? '<a class="pill2 quiet" href="/setup" target="_blank" rel="noopener" data-addvoice>Add a voice</a>' : ''}<button class="pill2 quiet" data-addvoice>Not now</button></p>`;
    },
    end: () => to('done'),
  };
}
