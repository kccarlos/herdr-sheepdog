// The search above the list of agents: by name at once, on this page, and in
// their chats, which the daemon reads (dev/reference/ws-contract.md "Search in
// the chats"). What is typed goes to that computer only and is not kept.

import { searchWords } from './model.js';

const $ = (id) => document.getElementById(id);
const TYPED_MS = 300; // the chats are searched this long after the last letter
const LEAST = 2; // characters
const SEARCH_MS = 10_000; // the daemon itself stops after four seconds

export function createSearch({ state, authedFetch, changed }) {
  let words = '', typing = 0, running = null;
  let found = {}; // what the chats have, and for which words

  const offered = () => Array.isArray(state.features) && state.features.includes('search');
  const reaches = () => offered() && !state.offline && [...words].length >= LEAST;

  async function look() {
    clearTimeout(typing);
    typing = 0;
    running?.abort();
    if (!reaches()) return;
    const mine = running = new AbortController(), of = words;
    const late = setTimeout(() => mine.abort(), SEARCH_MS);
    found = { of, busy: true };
    changed();
    let got = { failed: true };
    try {
      const r = await authedFetch('/api/agents/search', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ q: of }), signal: mine.signal });
      if (r.ok) got = await r.json();
    } catch (_) { /* no answer */ }
    clearTimeout(late);
    if (running !== mine || words !== of) return; // a newer one took its place
    found = { ...got, of };
    changed();
  }

  function typed(e) {
    if (e.isComposing) return; // letters on their way to a Chinese word
    const next = searchWords($('find').value);
    if (next === words) return;
    words = next;
    running?.abort();
    running = null;
    clearTimeout(typing);
    typing = setTimeout(look, TYPED_MS);
    changed();
  }
  $('find').addEventListener('input', typed);
  $('find').addEventListener('compositionend', () => typed({}));
  $('find').addEventListener('keydown', (e) => { if (e.key === 'Enter' && !e.isComposing) look(); });

  return {
    words: () => words,
    /** What the list shows of the chats, or null where they cannot be searched. */
    chats: () => (!reaches() ? null : found.of === words ? found : { busy: true }),
    paint() {
      $('find').hidden = !words && !state.appState?.agents?.length;
      if (reaches() && found.of !== words && !typing) look(); // the computer answers again
    },
  };
}
