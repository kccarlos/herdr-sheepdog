// Open approval questions on /voice: mirrors mods/sheepdog/model/questions.js
// and ApprovalFlow in SheepdogKit. Every tap goes through POST /api/pending/answer
// (the supervisor's AnswerTap rail) with an Idempotency-Key. Pure logic + safe
// escaped HTML so node --test covers it without DOM globals.

import { isReading, seenOf } from './edit.js';
import { movedTo, nameOf } from './model.js';
import { b64url } from './pairing.js';

export const LINGER_MS = 4000;
export const GONE = 'That question was already answered or has gone.';
const KEPT = "Your words are in the agent's message field.";

const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

/** /api/state with the questions that take several answers among the others. The
 * daemon lists them apart: a page that does not know them must not show one choice. */
export const withTicks = (app) => (app.tick_questions?.length ? { ...app, questions: [...(app.questions || []), ...app.tick_questions] } : app);

const answerable = (q) => q && q.kind === 'answer_prompt' && Array.isArray(q.options) && q.options.length > 0;

/** Open answerable questions from /api/state, oldest first. */
export function openQuestions(app) {
  const list = app && Array.isArray(app.questions) && app.questions.length
    ? app.questions
    : app && app.pending_action ? [app.pending_action] : [];
  // The daemon lists a factory's questions after the agents': one order everywhere, by age.
  return list.filter(answerable).sort((a, b) => askedAt(a) - askedAt(b)).map((q) => named(q, app.agents));
}
const askedAt = (q) => Date.parse(q.created_at) || 8e15; // without a time it stays behind, in the order it came

/** Those that wait for the user now: not what they put off (Later), which its
 * agent's page still shows and takes an answer to. named says what is put off, for
 * the cards, their number, the title, "1 of 3" and the line after an answer. */
export const waitingQuestions = (app) => openQuestions(app).filter((q) => !q.put_off);

/** A question names its agent by alias ("claude-2"); the list and the agent's
 * page say the name people know ("Claude"), and so does the question. */
function named(q, agents) {
  const a = !q.factory && agents?.find((x) => x.pane_id === q.pane_id);
  if (movedTo(a) === 'later' && a.attention.later.pending_id === q.id) q = { ...q, put_off: true };
  if (a?.attention?.back_from_later) q = { ...q, back: true };
  const was = askerOf(q), name = a && nameOf(a);
  if (!name || name === 'An agent' || name === was) return q;
  const summary = summaryOf(q);
  return { ...q, agent: name, summary: summary.startsWith(was + ' ') ? name + summary.slice(was.length) : summary };
}

export function summaryOf(q) {
  for (const text of [q && q.summary, q && q.spoken_summary, q && q.question]) {
    if (text && String(text).trim()) return String(text).trim();
  }
  return 'An agent is waiting for your answer.';
}

export const labelOf = (option) => String((option && option.title && String(option.title).trim()) || (option && option.label) || '').replaceAll('`', '');

export const askerOf = (q) => (q && q.agent && String(q.agent).trim()) || 'An agent';

/** What it asks, under a line that already says who: "Run npm test.", "Do you want to go on?" */
export function askOf(q) {
  const text = summaryOf(q), who = askerOf(q);
  if (q.edit && q.question) return q.question[0].toUpperCase() + q.question.slice(1).replace(/\??$/, '?'); // its summary counts the lines, which stand below
  const from = (lead) => text[lead.length].toUpperCase() + text.slice(lead.length + 1);
  if (text.startsWith(who + ' asks to ')) return from(who + ' asks to ');
  const asks = who + ' is asking ';
  return q.question && text.startsWith(asks + q.question) ? from(asks).replace(/\.$/, '?') : text;
}

/** What stands on the screen: the question, how far it is, where, and the change
 * it is about, as it is drawn. Another of them, and the answers start to settle again. */
export const standing = (card, place) => {
  const e = card?.pending.edit;
  return card ? [card.pending.id, card.phase, place, e?.state, e?.hash, e?.head].join() : '';
};

/** Generates an ASCII Idempotency-Key for POST /api/pending/answer. */
export function newIdempotencyKey() {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  return b64url(bytes);
}

/** Browser tab title with waiting-question count when > 0. */
export function pageTitle(waitingCount, name = 'sheepdog voice') {
  return waitingCount > 0 ? `(${waitingCount}) ${name}` : name;
}

/**
 * Maps keys '1'–'9' to an option on the first open question when the user is
 * not typing in a field or viewing a modal card.
 */
export function approvalDigitOption(cards, key, { inField, metaKey, ctrlKey, altKey, dialogOpen } = {}) {
  if (inField || metaKey || ctrlKey || altKey || dialogOpen) return null;
  if (typeof key !== 'string' || key.length !== 1 || key < '1' || key > '9') return null;
  const idx = Number(key);
  const firstOpen = (cards || []).find((c) => c && c.phase === 'open');
  if (!firstOpen || !firstOpen.pending || !Array.isArray(firstOpen.pending.options) || firstOpen.pending.button || isReading(firstOpen.pending)) return null;
  const option = firstOpen.pending.options.find((o) => o.index === idx);
  return option ? { question: firstOpen.pending, option } : null;
}

export function createApprovals({
  postAnswer,
  newKey = newIdempotencyKey,
  now = Date.now,
  signIn = async () => false,
  canSay = () => false, // the voice is set up and this is the only open question
  refresh = async () => {},
  onChange = () => {},
  left = () => {}, // words written on a card that went before they were sent
}) {
  let phases = {};
  let ticks = {}; // what the user ticked here, by question; until then the screen's own

  const ticksOf = (q) => ticks[q.id] || q.options.filter((o) => o.ticked).map((o) => o.index);

  /** Ticks or unticks an option; nothing is sent before the button (chosen). */
  function toggle(q, index) {
    if (phaseOf(q.id).phase !== 'open' || busy()) return;
    const now = ticksOf(q);
    ticks = { ...ticks, [q.id]: now.includes(index) ? now.filter((i) => i !== index) : [...now, index].sort((a, b) => a - b) };
    notify();
  }

  let words = {}; // what the user writes on a card (own_words), by question
  const written = (id) => words[id]?.text || '';
  const write = (q, text) => { words[q.id] = { q, text }; };

  /** Sends the words on the card; its index is the text. */
  async function send(q) {
    const index = written(q.id).trim();
    if (index) await answer(q, { index, label: index });
  }

  /** All ticked options as one answer; its index is the list. */
  function chosen(q) {
    const index = ticksOf(q);
    return index.length ? { index, label: q.options.filter((o) => index.includes(o.index)).map(labelOf).join(', ') } : null;
  }

  const drawn = {}; // the change that stands on the screen, by question
  let notSent = {}; // the question, and its change, whose answer was not taken, by agent

  /** card is on the screen now: an answer is about its change, not about one read since. */
  const saw = ({ pending: q }) => { if (q.edit) drawn[q.id] = q.edit; };

  const notify = () => onChange();
  const phaseOf = (id) => phases[id] || { phase: 'open', error: null };
  const busy = () => Object.values(phases).some((p) => p.phase === 'sending');

  async function answer(q, option) {
    if (!q || !option || busy() || phaseOf(q.id).phase !== 'open' || isReading(q)) return;
    const seen = seenOf(q.edit && (drawn[q.id] || q.edit));
    delete notSent[q.pane_id];
    phases = { ...phases, [q.id]: { phase: 'sending', option, pending: q, at: now() } };
    notify();
    try {
      let res = await postAnswer(q.id, option.index, newKey(), seen);
      // A factory answer needs a paired browser, also on the computer itself:
      // sign in with the saved key before saying it has none.
      if (res.status === 403 && /^proof_required/.test((res.body && res.body.error) || '')) {
        // The daemon matches "option 1" to "option 3" only.
        const say = canSay() && option.index <= 3 ? `With the voice connected, say "option ${option.index}". Or answer` : 'Answer';
        res = (await signIn())
          ? await postAnswer(q.id, option.index, newKey(), seen)
          : { status: 403, body: { error: `Not sent: this browser is not paired. ${say} on the factory page, which pairs it.` } };
      }
      const own = typeof option.index === 'string';
      if (res.status >= 200 && res.status < 300) {
        if (own) delete words[q.id];
        phases = {
          ...phases,
          [q.id]: {
            phase: 'answered',
            option,
            outcome: own ? `You ${q.own_words === 'decline' ? 'declined' : 'answered'}: ${option.label}` : `You chose ${labelOf(option)}`,
            spoken: (res.body && res.body.spoken) || null,
            pending: q,
            at: now(),
          },
        };
      } else if (res.status === 409 && res.body?.reason === 'edit_reading') {
        phases = { ...phases, [q.id]: { phase: 'open', error: res.body.error } };
      } else if (res.status === 409) {
        if (q.edit) notSent = { ...notSent, [q.pane_id]: { id: q.id, hash: seen.edit_hash, at: now() } };
        // The same question can stay, with another change or none that can be read now.
        phases = { ...phases, [q.id]: res.body?.reason === 'edit_changed' ? { phase: 'open', error: null } : { phase: 'gone', message: own ? `${GONE} ${KEPT}` : GONE, pending: q, at: now() } };
      } else {
        const msg = (res.body && res.body.error) || `Sheepdog refused (${res.status}).`;
        phases = { ...phases, [q.id]: { phase: 'open', error: msg } };
      }
    } catch (_) {
      phases = { ...phases, [q.id]: { phase: 'open', error: 'Sheepdog did not answer. Try again.' } };
    }
    notify();
    await refresh();
  }

  function cards(app) {
    const open = openQuestions(app);
    const ids = new Set(open.map((q) => q.id));
    // One read missed it: it was not answered elsewhere after all.
    phases = Object.fromEntries(Object.entries(phases).filter(([id, p]) => !(p.elsewhere && ids.has(id))));
    // Another change of the same agent takes the place of the one that was answered.
    const next = ({ pending: q }) => q?.edit && notSent[q.pane_id]?.id === q.id && open.some((o) => o.edit && o.pane_id === q.pane_id);
    const lingering = Object.entries(phases)
      .filter(([id, p]) => !ids.has(id) && !(p.phase === 'gone' && next(p)) && (p.phase === 'answered' || p.phase === 'gone' || p.phase === 'sending'))
      .map(([, p]) => p.pending);
    return [...lingering, ...open].map((pending) => {
      const card = { pending, ...(pending.button && { ticks: ticksOf(pending) }), ...phaseOf(pending.id) };
      const was = ids.has(pending.id) && pending.edit && card.phase === 'open' && notSent[pending.pane_id];
      return was ? { ...card, notSent: was.id === pending.id && was.hash && was.hash === pending.edit.hash ? 'unread' : 'changed' } : card;
    });
  }

  /** A question that was on the screen and is not open any more: it stays a
   * moment without its options, so the next one never comes under a finger. */
  function settle(q) {
    if (phaseOf(q.id).phase === 'open') phases = { ...phases, [q.id]: { phase: 'gone', message: notSent[q.pane_id]?.id === q.id ? 'Nothing was sent. The change is not the one you saw.' : GONE, pending: q, at: now(), elsewhere: true } };
  }

  function prune(app) {
    const ids = new Set(openQuestions(app).map((q) => q.id));
    ticks = Object.fromEntries(Object.entries(ticks).filter(([id]) => ids.has(id) || phaseOf(id).phase === 'sending'));
    for (const [id, { q, text }] of Object.entries(words)) {
      if (ids.has(id) || phaseOf(id).phase === 'sending') continue;
      delete words[id];
      if (text.trim()) left(q, text.trim());
    }
    for (const id of Object.keys(drawn)) if (!ids.has(id) && phaseOf(id).phase !== 'sending') delete drawn[id];
    const t = now();
    // One read can come between the question that goes and the one with the new change.
    for (const pane of Object.keys(notSent)) if (t - notSent[pane].at >= LINGER_MS && !openQuestions(app).some((q) => q.pane_id === pane) && !phases[notSent[pane].id]) delete notSent[pane];
    const kept = Object.entries(phases).filter(([id, p]) => {
      if (p.phase === 'sending') return true;
      if (p.phase === 'open') return ids.has(id);
      return ids.has(id) || t - p.at < LINGER_MS;
    });
    if (kept.length === Object.keys(phases).length) return;
    phases = Object.fromEntries(kept);
    notify();
  }

  return { answer, toggle, chosen, cards, prune, settle, busy, write, written, send, saw };
}

/** What a button of a question card does: a tick, the button that goes on, the
 * words, or one answer. */
export function pressCard(approvals, app, { pendingId, optionIndex, tick, go, sendWords }) {
  const q = approvals.cards(app).find((c) => c.pending?.id === pendingId)?.pending;
  if (!q) return;
  if (tick) return approvals.toggle(q, Number(tick));
  if (sendWords) return void approvals.send(q);
  if (go) return void approvals.answer(q, approvals.chosen(q));
  const opt = (q.options || []).find((o) => o.index === Number(optionIndex));
  if (opt) approvals.answer(q, opt);
}

/** Puts back what was written on the card when it was drawn anew. was: the field
 * that had the keyboard before, if it was one of the card's. */
export function keepWords(box, approvals, was) {
  const field = box.querySelector('[data-words]');
  if (!field || field === was) return;
  field.value = approvals.written(field.dataset.words);
  if (was?.dataset.words === field.dataset.words) { field.focus({ preventScroll: true }); field.setSelectionRange(was.selectionStart, was.selectionEnd); }
}

/** The answers of a question, one below the other, each as the agent says it. */
export function optionsHTML(card, busy) {
  const q = card.pending;
  if (q.button) return ticksHTML(card, busy);
  const sent = card.phase !== 'open' || isReading(q); // gone too: the card keeps its size, so nothing moves under a finger
  return q.options.map((o) => {
    const mine = card.phase === 'sending' && card.option?.index === o.index;
    const more = [o.recommended && 'Recommended', o.description].filter(Boolean).join('. ');
    const no = /^no\b/i.test(labelOf(o)) ? ' no' : ''; // in a call it stays in sight (call.css)
    return `<button class="o approval-opt${no}${mine ? ' go' : sent ? ' dim' : o.recommended ? ' rec' : ''}" data-pending-id="${esc(q.id)}" data-option-index="${Number(o.index)}"${sent || busy ? ' disabled' : ''}>`
      + `<span class="grow">${esc(labelOf(o))}${more ? `<small>${esc(more)}</small>` : ''}</span>${mine ? '<span class="sm">Sending</span>' : `<kbd>${Number(o.index)}</kbd>`}</button>`;
  }).join('');
}

/** The options of a question that takes several answers, and the button that goes on. */
export function ticksHTML({ pending: q, phase, ticks }, busy) {
  const off = phase !== 'open' || busy;
  const rows = q.options.map((o) => {
    const on = ticks.includes(o.index);
    const more = [o.recommended && 'Recommended', o.description].filter(Boolean).join('. ');
    return `<button type="button" class="o approval-opt" role="checkbox" aria-checked="${on}" data-pending-id="${esc(q.id)}" data-tick="${Number(o.index)}"${off ? ' disabled' : ''}>`
      + `<span class="box" aria-hidden="true">${on ? '✓' : ''}</span><span class="grow">${esc(labelOf(o))}${more ? `<small>${esc(more)}</small>` : ''}</span></button>`;
  }).join('');
  return rows + `<button type="button" class="o approval-opt rec" data-pending-id="${esc(q.id)}" data-go="1"${off || !ticks.length ? ' disabled' : ''}><span class="grow">${esc(q.button)}</span>${phase === 'sending' ? '<span class="sm">Sending</span>' : ''}</button>`;
}

/** The field for the user's own words, under the options. What is in it is not part
 * of the page's text: drawing it again would take the cursor out of it. unheard: in a
 * voice call, where what is said does not reach the one who asks. */
export function ownWordsHTML({ pending: q, phase }, busy, unheard = false) {
  if (q.own_words !== 'answer' && q.own_words !== 'decline') return '';
  const no = q.own_words === 'decline', off = phase !== 'open' || busy ? ' disabled' : '';
  return `<label class="own">${no ? `${unheard ? 'Write' : 'Say'} what to do instead` : 'Your own answer'}<textarea rows="1" data-words="${esc(q.id)}"${off}></textarea></label>`
    + `<button type="button" class="o approval-opt" data-pending-id="${esc(q.id)}" data-send-words="1"${off}><span class="grow">${no ? 'Decline and send<small>Answers No. Then your words go as its next message.</small>' : 'Send'}</span></button>`;
}

/** Renders the stack of open / lingering question cards as escaped HTML. */
export function renderApprovalCardsHTML(cards, busy) {
  if (!Array.isArray(cards) || cards.length === 0) return '';
  let primaryOpenAssigned = false;
  return cards.map((card) => {
    const q = card.pending;
    const settled = card.phase === 'answered' || card.phase === 'gone';
    const isPrimary = !settled && !primaryOpenAssigned;
    if (isPrimary) primaryOpenAssigned = true;
    const who = esc(askerOf(q));
    const heading = settled ? `${who} asked` : `${who} needs your answer`;
    const dotCls = settled ? 'open' : 'connecting';
    const cardCls = `card approval-card${card.phase === 'answered' ? ' answered' : isPrimary ? ' primary' : ''}`;

    let body = `<div class="approval-head"><span class="dot ${dotCls}" aria-hidden="true"></span><strong>${heading}</strong></div>`;
    body += `<p class="approval-summary">${esc(summaryOf(q))}</p>`;
    if (q.command && String(q.command).trim()) {
      body += `<pre class="code approval-cmd"><code>${esc(String(q.command).trim())}</code></pre>`;
    }
    if (card.phase === 'answered') {
      body += `<p class="approval-outcome">✓ ${esc(card.outcome)}</p>`;
      if (card.spoken) body += `<p class="muted small">${esc(card.spoken)}</p>`;
    } else if (card.phase === 'gone') {
      body += `<p class="muted small">${esc(card.message)}</p>`;
    } else {
      const enabled = card.phase === 'open' && !busy;
      const buttons = q.button ? ticksHTML(card, busy) : (q.options || []).map((opt) => {
        const sending = card.phase === 'sending' && card.option && card.option.index === opt.index;
        const lbl = esc(labelOf(opt));
        const keyHint = isPrimary && opt.index >= 1 && opt.index <= 9 ? `<kbd aria-hidden="true">${opt.index}</kbd> ` : '';
        const rec = opt.recommended ? ' <span class="approval-rec">Recommended</span>' : '';
        const desc = opt.description && String(opt.description).trim()
          ? `<span class="approval-opt-desc muted small">${esc(String(opt.description).trim())}</span>`
          : '';
        const sendingTag = sending ? '<span class="muted small">Sending…</span>' : '';
        const aria = esc(`${askerOf(q)}: ${keyHint ? `option ${opt.index}, ` : ''}${labelOf(opt)}${opt.recommended ? ' (Recommended)' : ''}`);
        return `<button type="button" class="approval-opt${sending ? ' sending' : ''}" data-pending-id="${esc(q.id)}" data-option-index="${Number(opt.index)}" aria-label="${aria}"${enabled ? '' : ' disabled'}>` +
          `<span class="approval-opt-main"><span>${keyHint}${lbl}${rec}</span>${desc}</span>${sendingTag}</button>`;
      }).join('');
      body += `<div class="approval-options">${buttons}</div>`;
    }
    if (card.error) {
      body += `<p class="error approval-error">${esc(card.error)}</p>`;
    }
    return `<article class="${cardCls}" data-card-id="${esc(q.id)}">${body}</article>`;
  }).join('');
}
