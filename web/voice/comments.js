// Comments on the lines of an agent's diff: written one by one, sent to it as
// one message, the way the words in the field go. They live in this page only,
// each agent's own. The message is word for word the iPhone app's
// (DiffComments.swift): ios/Tests/Fixtures/diff-comments.json holds both to it.

import { esc } from '../static/markdown.js';
import { nameOf } from './model.js';

const $ = (id) => document.getElementById(id);
const TEXT_MAX = 80;
const INTRO = 'Comments on the changes that are not committed. Paths start at the top of the repository.';
// base: the branch of "This branch"; its old lines are another version's.
const introOf = (base) => (base ? 'Comments on the changes of this branch since it left ' + base + ', committed or not. Paths start at the top of the repository. Old line numbers are those of the file where the branch left ' + base + '.' : INTRO);

/** The lines of a diff a comment can be on. number: the new side's, or the old
 * side's of a deleted line; place: where it is on the new side, for the order. */
export function diffLines(diff) {
  const out = [];
  let old = 0, now = 0, inside = false;
  for (const line of String(diff || '').split('\n')) {
    const part = /^@@ -(\d+)\S* \+(\d+)/.exec(line);
    if (part) [old, now, inside] = [Number(part[1]), Number(part[2]), true];
    else if (inside && /^[ +-]/.test(line)) {
      const deleted = line[0] === '-';
      out.push({ number: deleted ? old : now, place: now, deleted, text: line.slice(1).replace(/\r$/, '') });
      if (line[0] !== '+') old++;
      if (!deleted) now++;
    }
  }
  return out;
}

/** The text of a line on one line of the message, shortened. */
function short(text) {
  const all = [...text.split(/[\p{Cc}\p{White_Space}]+/u).filter(Boolean).join(' ')];
  return all.length > TEXT_MAX ? all.slice(0, TEXT_MAX).join('') + '…' : all.join('') || '(blank line)';
}
const whereOf = (c) => c.path + (c.deleted ? ', old line ' + c.number + ' (deleted)' : ', line ' + c.number) + ': ' + short(c.text);
const inOrder = (list) => [...list].sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : a.place - b.place || b.deleted - a.deleted || a.number - b.number));

/** All comments as the one message the agent gets, those of each view under
 * their own first line. */
export function commentsText(list, general = '') {
  const parts = [...new Set(list.map((c) => c.base || ''))].sort().flatMap((base) =>
    [introOf(base), ...inOrder(list.filter((c) => (c.base || '') === base)).map((c) => whereOf(c) + '\n' + c.comment.trim())]);
  if (general.trim()) parts.push('In general:\n' + general.trim());
  return parts.join('\n\n');
}

/** The comment on this line, of those on its file. A line that changed is another one. */
export const commentOn = (list, line) => list.find((c) => c.number === line.number && c.deleted === line.deleted && c.text === line.text);
const count = (n) => n + (n === 1 ? ' comment' : ' comments');

/** send: gives the agent on the screen a message; whether it has it. */
export function createComments({ send, changed }) {
  const kept = {}; // by pane, with the agent they are for: pane ids are used again
  let now = null; // those of the agent on the screen; null: it takes no words
  let line = null; // what the dialog writes on, and the comment it had

  function paint(agent) {
    const at = kept[agent.pane_id];
    now = agent.view_only ? null : at && at.since === agent.first_seen ? at : (kept[agent.pane_id] = { since: agent.first_seen, list: [], general: '', sending: false });
    const n = now?.list.length;
    $('comments-open').hidden = !n;
    $('comments-open').disabled = Boolean(now?.sending);
    $('comments-open').textContent = n ? (now.sending ? 'Sending ' : '') + count(n) : '';
    $('comments-send').textContent = 'Send to ' + nameOf(agent);
  }

  function edit(on) {
    if (!now || !on) return;
    line = { ...on, had: commentOn(now.list.filter((c) => c.path === on.path && (c.base || '') === (on.base || '')), on) };
    $('comment-title').textContent = 'Comment on ' + (on.deleted ? 'deleted line ' : 'line ') + on.number;
    $('comment-path').textContent = on.path;
    $('comment-line').textContent = on.text.trim() || '(blank line)';
    $('comment-words').value = line.had?.comment || '';
    $('comment-delete').hidden = !line.had;
    $('comment-ask').returnValue = '';
    $('comment-ask').showModal();
    $('comment-words').focus();
  }

  function list() {
    $('comments-title').textContent = now.list.length ? count(now.list.length) : 'No comments';
    $('comments-list').innerHTML = inOrder(now.list).map((c) => '<li><button type="button" data-edit="' + now.list.indexOf(c) + '"><span class="grow"><span class="mu">' + esc((c.base ? 'This branch: ' : '') + whereOf(c)) + '</span><span class="words">' + esc(c.comment) + '</span></span></button></li>').join('');
    $('comments-send').disabled = !now.list.length;
  }

  function open() {
    if (!now) return;
    list();
    $('comments-general').value = now.general;
    $('comments-dialog').returnValue = '';
    $('comments-dialog').showModal();
  }

  async function submit() {
    const at = now;
    if (!at?.list.length || at.sending) return;
    const { list: sent, general } = at;
    at.sending = true;
    changed();
    const arrived = await send(commentsText(sent, general));
    at.sending = false;
    if (arrived) { // what was written meanwhile stays
      at.list = at.list.filter((c) => !sent.includes(c));
      if (at.general === general) at.general = '';
    }
    changed();
  }

  $('comment-ask').addEventListener('close', () => {
    const what = $('comment-ask').returnValue, comment = $('comment-words').value.trim();
    if (!now || !line || !(what === 'delete' || (what === 'save' && comment))) return;
    const { had, ...on } = line;
    line = null;
    // A new list each time: files.js draws the page again when it is another one.
    now.list = now.list.filter((c) => c !== had).concat(what === 'save' ? { ...on, comment } : []);
    if ($('comments-dialog').open) list();
    changed();
  });
  $('comments-open').addEventListener('click', open);
  $('comments-list').addEventListener('click', (e) => { const b = e.target.closest('[data-edit]'); if (b) edit(now?.list[b.dataset.edit]); });
  $('comments-general').addEventListener('input', () => { if (now) now.general = $('comments-general').value; });
  $('comments-dialog').addEventListener('close', () => { if ($('comments-dialog').returnValue === 'send') submit(); });

  return {
    paint, edit,
    list: () => now?.list,
    /** Another agent comes on the screen: nothing open may reach it. */
    close() { for (const id of ['comment-ask', 'comments-dialog']) if ($(id).open) $(id).close(''); },
    any: () => Object.values(kept).some((k) => k.list.length || k.general.trim()),
  };
}
