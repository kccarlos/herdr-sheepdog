// The files on a plan's card (dev/reference/ws-contract.md "Plans"), with the rules and the
// words of the iPhone app's card (PlanFiles.swift). The assistant's list is its words and stands
// inside their frame; what is really there is Sheepdog's and stands outside, by number.

import { esc } from '../static/markdown.js';
import { sizeOf } from './files.js';

const MAX_BYTES = 20 * 1024 * 1024; // the daemon's limit for one file
const MAX_FILES = 20; // for one plan
const UPLOAD_MS = 15 * 60 * 1000; // the daemon waits as long

const count = (n) => (n === 1 ? '1 file' : n + ' files');
const there = (c, entry) => (c.plan.added || []).some((f) => f.for === entry);
const room = (c) => Math.max(0, MAX_FILES - (c.plan.added || []).length - c.uploads.length);
const waiting = (c, entry) => c.uploads.some((u) => u.entry === entry);
/** Whether a file is on its way: Start waits for it. */
export const adding = (c) => c.uploads.some((u) => !u.why);

/** The assistant's list, for inside the frame of its words. */
export function listedFiles(p) {
  return p.files?.length ? `<h4>This plan needs ${count(p.files.length)}</h4><ol>${p.files.map((f) => `<li>${esc(f.name)}${f.bytes ? ', ' + sizeOf(f.bytes) : ''}${f.note ? `<br><span class="mu sm">${esc(f.note)}</span>` : ''}</li>`).join('')}</ol>` : '';
}

/** Next to Start: what it would start without. */
export function missingNote(c) {
  const n = (c.plan.files || []).filter((_, i) => !there(c, i + 1)).length;
  return n ? `${count(n)} ${n === 1 ? 'is' : 'are'} missing. You can start without ${n === 1 ? 'it' : 'them'}.` : '';
}

/** What is there and what is not. */
export function filesPart(c) {
  const p = c.plan, open = p.state === 'waiting' || p.state === 'starting', may = p.state === 'waiting' && c.paired;
  const button = (act, n, text, label) => (may ? `<button class="pill2 quiet" data-file="${act}" data-n="${n}" aria-label="${esc(label)}"${c.busy || (act === 'add' && !room(c)) ? ' disabled' : ''}>${text}</button>` : '');
  const row = (entry, state, f, problem, buttons, note) => `<div class="pf"><p class="grow"><b>${entry ? 'File ' + entry : 'Another file'}: ${state}</b>${f ? `<br><span class="mu sm">${esc(f.name)}, ${sizeOf(f.bytes)}</span>` : ''}${problem ? `<br><span class="bad sm">${esc(problem)}</span>` : ''}${note ? `<br><span class="mu sm">${note}</span>` : ''}</p>${buttons}</div>`;
  const added = (f) => row(f.for, 'added by ' + (f.by === 'person' ? 'you' : esc(p.source)), f, f.problem && f.problem + (may ? ' You can remove it and add the right one.' : ''), button('remove', f.n, 'Remove', 'Remove ' + f.name));
  const upload = (u) => (u.why ? row(u.entry, 'not added', u, u.why, (u.again ? button('again', u.id, 'Try again', 'Try again to add ' + u.name) : '') + button('drop', u.id, 'Remove', 'Remove ' + u.name))
    : row(u.entry, 'adding…', u, '', button('drop', u.id, 'Cancel', 'Cancel adding ' + u.name)));
  const all = open || p.state === 'started' ? p.added || [] : []; // a plan that is over has none
  const rows = (open || p.state === 'started' ? p.files || [] : []).map((_, i) => {
    const n = i + 1;
    return all.filter((f) => f.for === n).map(added).join('') + c.uploads.filter((u) => u.entry === n).map(upload).join('')
      || row(n, 'missing', null, '', button('add', n, 'Add', 'Add file ' + n), may && p.files[i].sha256 ? 'If you pick a photo, it keeps its time and place, because the list names the exact file.' : '');
  }).join('') + all.filter((f) => !f.for).map(added).join('') + c.uploads.filter((u) => !u.entry || !open).map(upload).join('');
  const more = may && !room(c) ? `<p class="mu sm">A plan takes at most ${MAX_FILES} files.</p>` : button('add', 0, p.files?.length ? 'Add another file' : 'Add a file', p.files?.length ? 'Add another file' : 'Add a file');
  return rows || more ? '<h2 tabindex="-1">Files</h2>' + rows + (c.fileProblem ? `<p class="bad" role="alert">${esc(c.fileProblem)}</p>` : '') + more : '';
}

/** Takes a fresh read of the plan: an upload whose file is there now is done. True when the person's own
 * files are all that changed since the card was drawn; anything else needs a new look. */
export function onlyOwnFiles(c, p, removed) {
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  const others = ({ added, file_seq, fingerprint, ...rest }) => rest;
  const was = c.plan.added || [], before = was.filter((f) => f.n !== removed), now = p.added || [];
  const fresh = now.filter((f) => !was.some((w) => w.n === f.n));
  const strange = fresh.filter((f) => {
    const i = c.uploads.findIndex((u) => u.sha && u.sha === f.sha256 && (u.entry || 0) === (f.for || 0));
    if (i < 0) return true;
    c.uploads = c.uploads.filter((_, k) => k !== i);
    return false;
  });
  return !strange.length && !same(now, was) && same(others(p), others(c.plan)) && same(now.slice(0, before.length), before);
}

function reason(e, host) {
  if (e.code === 'proof_required' || e.status === 401) return 'This browser is not paired any more. Pair it, then try again.';
  if (e.status && e.code) return e.message; // a browser's own error has a code too
  switch (e.status) {
    case undefined: return e.name === 'NotReadableError' || e.name === 'NotFoundError' ? 'This file could not be read.' : `${host} did not answer. Try again.`;
    case 400: return 'The file did not arrive whole. Try again.';
    case 403: return `Files are off on ${host}, like the shell. Turn on Shell from your phone on its setup page, then try again.`;
    case 408: return 'The upload took too long. Try again with a faster connection.';
    case 413: return 'A file has at most 20 MB.';
    case 415: return 'Only pictures, text, PDF and ZIP files can be added.';
    default: return e.message;
  }
}

/** A JPEG drawn anew, as the iPhone app does with a photo: the time and place it was taken are not in it. */
async function withoutPlace(file) {
  try {
    const picture = await createImageBitmap(file);
    const canvas = new OffscreenCanvas(picture.width, picture.height);
    canvas.getContext('2d').drawImage(picture, 0, 0);
    picture.close();
    return await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.85 });
  } catch {
    throw Object.assign(new Error('not a picture'), { name: 'NotReadableError' });
  }
}

/** Adds and removes files. call: a request of the plan page. take: shows a plan the daemon sent.
 * read: reads the plan again. tell: says something to a screen reader. */
export function createPlanFiles({ call, paint, take, read, tell, host }) {
  let ids = 0;
  const path = (c, rest) => `plans/${encodeURIComponent(c.id)}/files${rest}`;

  /** entry: the one a person pressed Add for, counted from 1; 0 finds the entry by the file's name. */
  function add(c, files, entry) {
    if (!c || c.busy) return;
    const known = c.uploads.length, fit = files.slice(0, room(c));
    c.fileProblem = fit.length < files.length ? `Only ${fit.length} of ${files.length} were taken. A plan takes at most ${MAX_FILES} files.` : '';
    for (const file of fit) {
      const named = (c.plan.files || []).findIndex((f, i) => f.name.split('/').at(-1).toLowerCase() === file.name.toLowerCase() && !there(c, i + 1) && !waiting(c, i + 1)) + 1;
      c.uploads.push({ id: ++ids, name: file.name, bytes: file.size, file, entry: entry || named, why: file.size > MAX_BYTES ? 'A file has at most 20 MB.' : file.size ? '' : 'The file is empty.' });
    }
    paint(c);
    const bad = c.uploads.slice(known).find((u) => u.why);
    if (bad) tell(c, `${bad.name} was not added. ${bad.why}`);
    send(c);
  }

  /** One at a time, so that one that fails leaves the others alone. */
  async function send(c) {
    if (c.sending) return;
    c.sending = true;
    for (let u; (u = c.uploads.find((x) => !x.why));) {
      u.stop = new AbortController();
      const timer = setTimeout(() => u.stop.abort(), UPLOAD_MS);
      try {
        if (!u.sha && u.file.type === 'image/jpeg' && !c.plan.files?.[u.entry - 1]?.sha256) {
          u.file = await withoutPlace(u.file);
          u.bytes = u.file.size;
        }
        u.sha ||= [...new Uint8Array(await crypto.subtle.digest('SHA-256', await u.file.arrayBuffer()))].map((b) => b.toString(16).padStart(2, '0')).join('');
        if (!c.uploads.includes(u)) continue; // cancelled meanwhile
        // Sent before: it may have arrived although no answer came.
        const now = u.tried && await call('plans/' + encodeURIComponent(c.id), null, { signal: u.stop.signal });
        const form = new FormData();
        form.append('file', u.file, u.name);
        const p = now?.added?.some((f) => f.sha256 === u.sha && (f.for || 0) === (u.entry || 0)) ? now
          : await call(path(c, u.entry ? '?for=' + u.entry : ''), null, { form, signal: u.stop.signal });
        if (!c.uploads.includes(u)) { await read(c); continue; } // cancelled too late: it is there, and the card says so
        take(c, p);
        c.uploads = c.uploads.filter((x) => x !== u);
        tell(c, u.name + ' was added.');
      } catch (e) {
        if (!c.uploads.includes(u)) continue;
        u.why = reason(e, host());
        u.again = e.status !== 415 && (e.status !== 413 || !!e.code);
        u.tried = true;
        if (!u.again) u.file = null;
        if (e.code === 'proof_required') c.paired = false;
        await read(c); // it may have arrived although no answer came
        if (c.uploads.includes(u)) tell(c, `${u.name} was not added. ${u.why}`);
      } finally {
        clearTimeout(timer);
        paint(c);
      }
    }
    c.sending = false;
    paint(c);
  }

  function again(c, id) {
    const u = c.uploads.find((x) => x.id === id);
    if (u) u.why = '';
    paint(c);
    send(c);
  }

  function drop(c, id) {
    const u = c.uploads.find((x) => x.id === id);
    c.uploads = c.uploads.filter((x) => x !== u);
    u?.stop?.abort();
    paint(c);
  }

  async function remove(c, n) {
    Object.assign(c, { busy: 'file', fileProblem: '' });
    paint(c);
    const name = c.plan.added.find((f) => f.n === n)?.name;
    try {
      take(c, await call(path(c, '/' + n), null, { method: 'DELETE' }), n);
      tell(c, name + ' was removed.');
    } catch (e) {
      if (e.code === 'proof_required') c.paired = false;
      c.fileProblem = `${name} was not removed. ${reason(e, host())}`;
      await read(c, n);
      if (!c.plan.added?.some((f) => f.n === n)) c.fileProblem = '';
    }
    c.busy = '';
    paint(c);
  }

  /** The page was closed: what is still on its way is not added. Returns those names. */
  function close(c) {
    const cut = c.uploads.filter((u) => !u.why);
    c.uploads = [];
    for (const u of cut) u.stop?.abort();
    return cut.map((u) => u.name);
  }

  function pressed(c, act, n) {
    if (c.busy) return;
    if (act === 'again') again(c, n);
    else if (act === 'drop') drop(c, n);
    else if (act === 'remove') remove(c, n);
  }
  return { add, pressed, close };
}
