// The commands offered while "/" is typed to an agent. The daemon has the list
// (dev/reference/ws-contract.md "Slash commands"); a tap only fills the field.

import { esc } from '../static/markdown.js';
import { put } from './screens.js';

const $ = (id) => document.getElementById(id);

/** What to offer for the words in the field: [{ fill, about }]. */
export function slashRows(commands, text) {
  if (!text.startsWith('/') || text.includes('\n')) return [];
  const typed = text.toLowerCase(), space = typed.indexOf(' ');
  if (space < 0) return commands.filter((c) => c.name.toLowerCase().startsWith(typed)).map((c) => ({ fill: c.name + ' ', about: c.about }));
  const command = commands.find((c) => c.name.toLowerCase() === typed.slice(0, space));
  return (command?.args || []).map((arg) => ({ fill: command.name + ' ' + arg })).filter((r) => r.fill.toLowerCase().startsWith(typed) && r.fill.toLowerCase() !== typed);
}

export function createSlash({ state, read, agent, tell, filled }) {
  const field = $('text-input');
  let of = ''; // whose commands: read anew each time a "/" starts the line
  let commands = [];
  let composing = false; // a Chinese word on its way: the list waits, so that no tap breaks it

  async function load(pane) {
    of = pane;
    commands = [];
    const got = await read('/api/agents/' + encodeURIComponent(pane) + '/commands').catch(() => null);
    if (of !== pane) return;
    commands = got?.commands || [];
    paint();
    if (!$('slash').hidden) tell('Commands are listed before the field.');
  }

  function paint() {
    const a = agent();
    const on = a && !a.view_only && field.value.startsWith('/') && Array.isArray(state.features) && state.features.includes('slash-commands');
    if (!on) of = '';
    else if (of !== a.pane_id) load(a.pane_id);
    const rows = on && !composing ? slashRows(commands, field.value) : [];
    $('slash').hidden = !rows.length;
    put($('slash'), () => rows.map((r) => '<button data-slash="' + esc(r.fill) + '"><b>' + esc(r.fill.trim()) + '</b>' + (r.about ? '<span class="mu sm">' + esc(r.about) + '</span>' : '') + '</button>').join(''));
  }

  field.addEventListener('compositionstart', () => { composing = true; paint(); });
  field.addEventListener('compositionend', () => { composing = false; paint(); });
  $('slash').addEventListener('mousedown', (e) => e.preventDefault()); // the keyboard stays

  return {
    paint,
    pick(fill) {
      field.value = fill;
      field.focus();
      filled();
    },
  };
}
