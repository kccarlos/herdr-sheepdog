// The HTML of the projects page. Every value is escaped here. Pure, so
// node --test covers it (view.test.mjs); app.js puts it on the page.

import { esc } from '../static/markdown.js';
import { itemHTML } from '../voice/chat.js';
import { ago, clock, dayOf } from '../voice/model.js';
import { AGENT, glyph, isNew, isOpen, lineSign, projectHref, pullsOf, runSays, runSign, sentence, short, sign, sorted, threadHref, voiceHref } from './parts.js';
import { underHTML, wordsOf } from './say.js';

export { sentence, short, sorted } from './parts.js';

const MIN = 60_000;
const count = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const at = (t) => clock(Date.parse(t));
const upper = (s) => String(s).replace(/^\p{Ll}/u, (c) => c.toUpperCase());
const act = (name, words, cls = 'pill', more = '') => `<button class="${cls}" data-act="${name}"${more}>${words}</button>`;
const link = (to, words, cls = 'pill') => `<a class="${cls}" href="${to}" data-k="${to}">${words}</a>`;
const last = (path) => String(path || '').split('/').filter(Boolean).at(-1) || '';

// ---------------------------------------------------------------- the line

// An older computer says "out of quota".
const LEAD_OUT = /^The lead is (?:out of quota|at its usage limit)/;
const limitWords = (line) => line.replace(LEAD_OUT, 'Usage limit').replace(/ is out of quota(?=$| until | · )/, ' is at its usage limit');
/** The line of a project in two parts: what it says, and what goes with it. */
export function lineParts(head) {
  const line = head.hold === 'quota' ? limitWords(String(head.line || '')) : String(head.line || ''), i = line.indexOf(' · ');
  return head.line_kind === 'working' || i < 0 ? [line, ''] : [line.slice(0, i), line.slice(i)];
}

/** The words of the line. stopping: Stop all was pressed here. */
export function lineHTML(head, stopping = false) {
  const stop = head.stop;
  if (stopping || (stop && stop.done < stop.of)) return `<b>Stopping…</b>${stop?.of ? `<span class="mu"> ${stop.done} of ${stop.of}</span>` : ''}`;
  const [what, more] = lineParts(head);
  return head.line_kind === 'working' ? `<span>${esc(what)}</span>` : `<b>${esc(what)}</b><span class="mu">${esc(more)}</span>`;
}

// ---------------------------------------------------------------- the list

/** When it was ready, in little room: "10:52", "yesterday", "2 Jan". */
function since(t, now) {
  const day = dayOf(Date.parse(t), now);
  return day === 'Today' ? at(t) : day === 'Yesterday' ? 'yesterday' : new Date(t).toLocaleDateString([], { day: 'numeric', month: 'short' });
}

const onDay = (head, now) => (head.archived || dayOf(Date.parse(head.last_at), now) === 'Today' ? '' : ' · ' + since(head.last_at, now));

function listRow(head, { on, opened, now }) {
  const [what] = lineParts(head), mine = head.line_kind === 'needs_you', seen = opened(head);
  const ready = head.suggested ? `Ready · ${head.suggested} suggested` : head.ready_at && seen ? 'Ready · ' + since(head.ready_at, now) : head.line;
  const line = { working: head.line, ready, stopped: what + onDay(head, now) }[head.line_kind] || what;
  return `<a class="prow" href="${projectHref(head.id)}" data-k="${esc(head.id)}"${head.id === on ? ' aria-current="page"' : ''}>${lineSign(head, { opened: seen })}<span class="grow"><b class="cut">${esc(head.name)}</b>`
    + (head.say ? `<span class="cut stands">${esc(head.say)}</span>` : '') + `<span class="cut${mine ? ' warn' : ''}">${esc(line)}</span></span>${glyph('right')}</a>`;
}

/** The projects of the list. cards: as the list of a narrow window has it, where
 * what needs you can be answered in its place. */
export function listHTML(heads, { on = '', opened = () => false, now = Date.now(), cards = false, answer } = {}) {
  const all = sorted(heads), asks = cards ? all.filter((h) => h.line_kind === 'needs_you') : [];
  const rest = all.filter((h) => !asks.includes(h));
  return (asks.length ? `<h2 class="sec warn">Needs you <span>${asks.length}</span></h2>` + asks.map((h) => listCard(h, answer?.(h), now)).join('') : '')
    + (cards && rest.length ? `<h2 class="sec">Projects <span>${rest.length}</span></h2>` : '')
    + (rest.length ? `<div class="rows">${rest.map((h) => listRow(h, { on, opened, now })).join('')}</div>` : '');
}

/** Above this many answers the list shows none: a part of them would hide the rest. */
const MOST = 3;

function listCard(head, answer, now) {
  const d = head.open_decision, [, more] = lineParts(head), to = projectHref(head.id);
  const own = d && (!head.asks || !head.asks.question_id);
  const body = !own ? `<p class="t">${esc(head.asks?.title || 'The lead')} waits for your answer.</p>` + link(to, 'See the question')
    : `<p class="t">${esc(d.text)}</p>${d.reason ? `<p class="why">${esc(d.reason)}</p>` : ''}` + (d.options.length > MOST ? link(to, `See ${d.options.length} answers`) : options(head.id, d, answer)) + trouble(answer);
  return `<section class="ask" data-card="${esc(head.id)}/${own ? d.n : ''}" aria-label="${esc(head.name)} needs you"><div class="h">${sign('needs_you')}<a class="who" href="${to}" data-k="c-${esc(head.id)}"><b class="cut">${esc(head.name)}</b><span class="mu">${esc(more)}</span>${glyph('right')}</a>${own ? `<time>${ago(d.at, now)}</time>` : ''}</div>${body}</section>`;
}

// ---------------------------------------------------------------- a decision

/** Why an answer was not taken. terminal: it may have gone, and that is where to look. */
const trouble = (answer) => (!answer?.error ? '' : `<p${answer.terminal ? '' : ' class="bad"'} role="alert">${esc(answer.error)}${answer.terminal && answer.text ? ` You wrote: ${esc(answer.text)}` : ''}</p>`
  + (answer.terminal ? `<a class="act" href="${voiceHref(answer.terminal, 'term')}" data-k="look">Open its terminal</a>` : ''));

/** The answers, none of them pushed. answer: what was pressed here: { option, slow, error }. */
function options(id, d, answer) {
  const busy = answer && !answer.error;
  return `<div class="opts">${d.options.map((words, i) => {
    const mine = busy && answer.option === i;
    return `<button class="opt${mine ? ' go' : ''}" data-decide="${esc(id)}/${Number(d.n)}" data-option="${i}"${busy ? ' disabled' : ''}>${mine && answer.slow ? 'Sending…' : esc(words)}</button>`;
  }).join('')}</div>`;
}

const pager = (i, of) => (of > 1 ? `<span class="pg"><button class="ib" data-q="-1" aria-label="Show the question before">${glyph('back')}</button>${i + 1} of ${of}<button class="ib" data-q="1" aria-label="Show the next question">${glyph('right')}</button></span>` : '');

const hearsHTML = (words) => (words ? `<p class="hears">${esc(words)}</p>` : '');
/** The card of a decision above the field. own: you answer it in your own words;
 * locked: this browser is not paired. hears: in a voice call, who hears what you say. */
export function decisionCard(id, d, { answer, at: i = 0, of = 1, now = Date.now(), own = false, locked = false, hears = '' } = {}) {
  const key = ` data-card="${esc(id)}/${Number(d.n)}"`;
  if (own) return `<section class="ask folded"${key} aria-label="Your answer"><div class="h">${sign('needs_you')}<b class="grow">Your answer to</b><button class="ib" data-act="options" aria-label="Back to the answers">${glyph('x')}</button></div><p>${esc(d.text)}</p>${hearsHTML(hears)}${trouble(answer)}</section>`;
  if (locked) return `<section class="ask locked"${key} aria-label="Needs you"><p class="t">The lead asks: ${esc(d.text)}</p><div class="opts">${d.options.map((words) => `<button class="opt" disabled>${esc(words)}</button>`).join('')}</div></section>`;
  const busy = answer && !answer.error;
  return `<section class="ask"${key} tabindex="-1" aria-label="Needs you"><div class="h">${sign('needs_you')}<b class="grow">The lead asks you</b>${pager(i, of) || `<time>${ago(d.at, now)}</time>`}</div><p class="t">${esc(d.text)}</p>`
    + (d.reason ? `<p class="why">${esc(d.reason)}</p>` : '') + hearsHTML(hears) + options(id, d, answer) + trouble(answer)
    + `<div class="foot">${act('own', hears ? 'Write something else' : 'Say something else', 'act', busy ? ' disabled' : '')}${act('dismiss', 'Dismiss', 'act mu', ` data-n="${Number(d.n)}"${busy ? ' disabled' : ''}`)}</div></section>`;
}

// ---------------------------------------------------------------- the grey notice

/** Why it does not go on, and the one button that changes it; or ''. */
export function noticeHTML(view, { now = Date.now(), busy = '' } = {}) {
  const off = busy ? ' disabled' : '';
  const box = (look, title, words, ...buttons) => `<section class="note"><div class="h">${sign(look)}<div><p class="t">${esc(title)}</p>${words.filter(Boolean).map((w) => `<p>${esc(w)}</p>`).join('')}</div></div>${buttons.join('')}</section>`;
  const goOn = (cls = 'pill pri') => act('continue', busy === 'continue' ? 'Continuing…' : 'Continue', cls, off);
  const lead = () => link(voiceHref(view.lead.pane_id, 'term'), glyph('term') + 'The lead’s terminal');
  if (view.archived) return box('idle', 'This project is archived.', ['Its conversation and its results are kept.'], act('unarchive', 'Take it out of the archive', 'pill', off));
  if (view.hold === 'stopped') {
    const stop = view.stop;
    if (stop && stop.done < stop.of) return '';
    const leads = (stop?.stopped || []).filter((r) => stop.roles?.[r] === 'lead').length, threads = (stop?.stopped.length || 0) - leads;
    const did = [leads && 'the lead', threads && count(threads, 'thread', 'threads')].filter(Boolean).join(' and ');
    const rest = stop?.not_stopped || [];
    const title = did ? `Stopped ${did}.` : rest.length ? 'Nothing has stopped yet.' : 'This project is stopped.';
    const pane = (run) => (run === view.lead.run ? view.lead.pane_id : view.runs.find((r) => r.id === run)?.pane_id);
    const name = (run) => (run === view.lead.run ? 'the lead’s terminal' : `the terminal of ${esc(view.runs.find((r) => r.id === run)?.title || run)}`);
    return box('stopped', title, [...rest.map((r) => sentence(r.say)), rest.length ? '' : 'Nothing starts again until you continue.'],
      ...rest.filter((r) => pane(r.run)).map((r) => link(voiceHref(pane(r.run), 'term'), glyph('term') + (rest.length === 1 ? 'Open its terminal' : 'Open ' + name(r.run)))), goOn());
  }
  if (view.lead.state === 'gone') {
    const waits = view.waiting.reports;
    return box('gone', 'The lead is not running.', [['Its conversation is kept.', waits && count(waits, 'result waits.', 'results wait.'), view.threads.working && 'The threads keep working.'].filter(Boolean).join(' ')],
      act('reopen', busy === 'reopen' ? 'Opening…' : 'Open it again', 'pill pri', off), act('fresh', 'Start a fresh lead instead', 'act', off));
  }
  if (view.hold === 'restart') {
    const open = view.runs.filter((r) => !['returned', 'silent', 'stopped', 'failed', 'closed'].includes(r.status)).length, waits = view.waiting.reports;
    const kept = [open && count(open, 'thread', 'threads'), waits && count(waits, 'result', 'results')].filter(Boolean).join(' and ');
    return box('stopped', 'This computer was restarted.', [['Nothing goes on by itself.', kept && `${kept} ${open + waits === 1 ? 'is' : 'are'} kept.`, 'A message also continues it.'].filter(Boolean).join(' ')], goOn());
  }
  if (view.hold === 'quota') {
    const until = Date.parse(view.hold_until), waits = until > now;
    if (until <= now) return box('quiet', 'The limit is over.', ['You can let the project go on.'], goOn());
    return box('quiet', sentence(lineParts(view)[0].replace(/^Usage limit/, (AGENT[view.lead.kind] || 'The lead') + ' is at its usage limit')), [waits ? `Nothing is lost. At ${at(view.hold_until)} Continue appears here. Writing to the lead then also continues it.` : 'Nothing is lost. Continue when the limit is over.'], ...(waits ? [] : [goOn()]));
  }
  if (view.hold === 'unsure') return box('quiet', sentence(lineParts(view)[0]) || 'A message may not have arrived.', ['Look at the lead’s terminal first, so that nothing is done twice.'], lead(), goOn('act'));
  if (view.waiting.why === 'owner') return box('quiet', 'It waits for you.', ['The lead and its threads went on for a long time without a word from you. A message also continues it.'], goOn());
  return '';
}

/** What a press sends as your first message, in the words of the app. */
export const STARTERS = [
  ['clock', 'Pick up recent work', 'Look at the recent work in this folder and change nothing. Tell me where it stands, then suggest up to three things; start nothing yet.'],
  ['list', 'Make a plan', 'Help me plan this project. Look at the folder and change nothing, then ask me what you need to know, one question at a time.'],
];
/** In the place of the conversation, before there is one. */
export const emptyHTML = (view, host) => `<h2>What should be done first?</h2><p>Your first message starts an agent in ${esc(last(view.folder))} on ${esc(host)}. Nothing runs until then.</p>`
  + `<div class="starters">${STARTERS.map(([icon, words], n) => `<button class="pill" data-act="starter" data-n="${n}">${glyph(icon)}${words}</button>`).join('')}</div>`;

/** What the field says, and whether it takes words. */
export function fieldOf(view, { asksLead = false } = {}) {
  const shut = (words) => ({ words, shut: true });
  if (view.not_started && !view.archived) return { words: 'Message', shut: false };
  if (view.archived) return shut('Take it out of the archive first');
  if (view.hold === 'stopped') return shut('Continue first, then write');
  if (view.lead.state === 'gone') return shut('Open the lead first, then write');
  if (asksLead) return shut('Answer the question first');
  return { words: 'Message the lead', shut: false };
}

// ---------------------------------------------------------------- the threads

/** Every thread: what is open, then the newest results. */
export function threadRows(view) {
  const ended = (r) => Date.parse((isNew(r) && r.result.at) || r.ended || r.said?.at || r.started);
  const runs = [...view.runs.filter(isOpen), ...view.runs.filter((r) => !isOpen(r)).sort((a, b) => ended(b) - ended(a))];
  return runs.map((r) => `<a class="trow" href="${threadHref(view.id, r.id)}" data-k="r-${esc(r.id)}">${runSign(r)}<span class="grow"><b class="cut">${esc(r.title)}</b><span class="cut${r.status === 'waiting' ? ' warn' : ''}">${esc(runSays(r))}</span></span>${glyph('right')}</a>`).join('');
}

/** What the line opens in a narrow window. */
export const dropHTML = (view) => (threadRows(view) || '<p class="mu none">No threads yet. The lead starts them when the work can be split.</p>')
  + `<a class="trow more" href="${projectHref(view.id)}/results" data-k="results">${glyph('doc')}<span class="grow">Results and notes</span>${glyph('right')}</a>`;

const section = (title, body, more = '') => (body ? `<section class="part"><div class="ph"><h2>${title}</h2>${more}</div>${body}</section>` : '');
const para = (words, cls = '') => (words ? `<p${cls && ` class="${cls}"`}>${esc(words)}</p>` : '');
const bullets = (list) => (list?.length ? `<ul class="dots">${list.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>` : '');
const long = (from, to) => { const m = Math.max(1, Math.round((Date.parse(to) - Date.parse(from)) / MIN)); return m < 90 ? `${m} min` : `${Math.round(m / 60)} h`; };

/** Since when it is at this work: its start, or your last words to it that went. */
function begunAt(run, events) {
  const before = (t) => t && !(isNew(run) && Date.parse(t) > Date.parse(run.result.at)) && t;
  return (/^(sent|unsure)$/.test(run.said?.state) && before(run.said.at)) || events.findLast((e) => e.kind === 'reopened' && before(e.at))?.at || run.started;
}

/** What a thread is at: [the words, what goes with them]. hold: of its project. */
function stateOf(run, events, hold) {
  const over = run.ended || (!isOpen(run) && events.findLast((e) => /^(silent|stopped|failed|closed)$/.test(e.kind))?.at) || '', from = begunAt(run, events);
  const worked = over ? `worked ${long(from, over)}` : AGENT[run.kind] || run.kind, ended = over ? ' ' + at(over) : '', says = runSays(run);
  if (isNew(run) && /^(returned|closed)$/.test(run.status)) return [`${run.checked ? 'Done' : 'Returned'} ${at(run.result.at)}`, 'took ' + long(from, run.result.at)];
  if (run.status === 'starting' && run.said?.state === 'waits') return [hold && hold !== 'unsure' ? 'Continue first.' : 'Opening it again', ''];
  switch (run.status) {
    case 'working': return run.of ? [`${run.done} of ${run.of}`, 'working since ' + at(from)] : ['Working since ' + at(from), AGENT[run.kind] || run.kind];
    case 'waiting': return [says, run.of ? `step ${Math.min(run.done + 1, run.of)} of ${run.of}` : ''];
    case 'silent': return over ? ['Quiet since' + ended, 'no result'] : [says, worked];
    case 'failed': case 'stopped': case 'closed': return [says + ended, worked];
    default: return [says, AGENT[run.kind] || run.kind];
  }
}

/** What a result brought, under the state: its files and its pull requests. open:
 * whose list is open, 'files' or 'pulls'. */
function pillsHTML(r, files, open) {
  const paths = [...new Set(r.paths)], { pulls } = pullsOf(r.links), [one] = pulls;
  if (!paths.length && !one) return '';
  const spoken = (p) => `PR #${p.number}, ${p.repo}, ${p.host}`; // the host also where the pill does not say it
  const pill = (kind, icon, words) => `<button class="tag" data-act="unfold" data-of="${kind}" aria-expanded="${open === kind}" aria-controls="tag-list"><span>${glyph(icon)}<b>${words}</b>${glyph('down')}</span></button>`;
  const out = (p, cls, words) => `<a class="${cls}" href="${esc(p.address)}" target="_blank" rel="noopener noreferrer" data-k="${esc(p.address)}" title="${esc(spoken(p))}" aria-label="${esc(spoken(p))}">${words}</a>`;
  const list = open === 'files' && paths.length ? paths.map((p) => fileRow(p, r.facts?.paths || [], files)).join('')
    : open === 'pulls' && pulls.length > 1 ? pulls.map((p) => out(p, 'file', `${glyph('pull')}<span class="grow">${esc(p.words.replace(/^PR #\d+/, `$& in ${p.repo}`))}</span>${glyph('out')}`)).join('') : '';
  return `<div class="tags">${paths.length ? pill('files', 'doc', count(paths.length, 'file', 'files')) : ''}${pulls.length > 1 ? pill('pulls', 'pull', pulls.length + ' pull requests') : one ? out(one, 'tag', `<span>${glyph('pull')}<b>${esc(one.words)}</b>${glyph('out')}</span>`) : ''}</div><div id="tag-list"${list ? '' : ' hidden'}>${list}</div>`;
}

/** What a thread brought back, and what the lead said to it. */
const resultHTML = (run, files, open) => { const r = run.result; return pillsHTML(r, files, open) + section('It says', `${para(r.text, 'big')}${bullets(r.points)}`) + section('It did not do', r.not_done.length === 1 ? para(sentence(r.not_done[0])) : bullets(r.not_done.map(upper))) + section('It asks the lead', para(r.question))
  + section('Checked by the lead', run.checked && para(run.checked.text || 'Yes'))
  + section('Links', pullsOf(r.links).rest.map((l) => (/^https?:\/\//i.test(l) ? `<p><a class="act" href="${esc(l)}" target="_blank" rel="noopener noreferrer">${esc(l)}</a></p>` : para(l))).join('')); };

/** The result from before your words: one row that opens. */
function earlierHTML(run, files, open) {
  const r = run.result, n = new Set(r.paths).size, { pulls } = pullsOf(r.links);
  const brought = [n && count(n, 'file', 'files'), pulls.length > 1 ? pulls.length + ' pull requests' : pulls[0]?.words].filter(Boolean).join(', ');
  return `<details class="before" data-d="before"><summary data-f="before"><span class="grow"><b>Earlier result</b><small>${esc([at(r.at), run.checked ? 'checked by the lead' : 'not checked', brought].filter(Boolean).join(' · '))}</small></span>${glyph('down')}</summary><div>${resultHTML(run, files, open)}</div></details>`;
}

/** One thread. alive: its agent still runs; files: the agent in whose folder they
 * are, or ''; events: its own, for when it ended and what it asked the lead; question:
 * { at, there }, its open question, there: whose card stands in the conversation beside
 * it; open: which list of its result is open; hold: of its project. */
export function threadHTML(run, { alive = true, files = '', events = [], question = null, open = '', hold = '', now = Date.now() } = {}) {
  const words = wordsOf(run), r = words && run.said.state !== 'failed' ? null : isNew(run) && run.result, [what, more] = stateOf(run, events, hold), mine = run.status === 'waiting';
  const line = `${mine ? `<b class="warn">${esc(what)}</b>` : esc(what)}${more && `<span class="mu"> · ${esc(more)}</span>`}${mine && question?.at ? `<span class="mu"> · <time>${ago(question.at, now)}</time></span>` : ''}`;
  const state = `<p class="state">${runSign(run)}<span>${line}</span></p>${question?.there ? act('to-question', 'Answer it in the conversation', 'act to-question') : ''}`;
  const brief = section('What the lead asked for', `${para(run.brief)}${bullets(run.points)}`);
  const steps = section('Steps', run.steps.length && !r ? `<ol class="steps-of">${run.steps.map((s) => { const now = !s.done && s.text === run.now; return `<li class="${s.done ? '' : now ? 'now' : 'mu'}">${sign(s.done ? 'checked' : now && mine ? 'needs_you' : 'idle')}<span><span class="sr">${s.done ? 'Done: ' : now ? 'Now: ' : 'To come: '}</span>${esc(s.text)}</span></li>`; }).join('')}</ol>` : '');
  const asks = events.filter((e) => e.kind === 'asked' || e.kind === 'told'), questions = asks.flatMap((e, i) => (e.kind === 'asked' ? [[e.say.slice(e.say.indexOf(' asked the lead: ') + 17), asks.slice(i + 1).some((x) => x.kind === 'told')]] : []));
  const asked = section('It asked the lead', questions.map(([words, answered]) => para(words) + para(answered ? 'The lead answered.' : 'No answer yet.', 'mu')).join(''))
    + (run.why && /^(blocked|failed)$/.test(run.status) ? section(run.status === 'blocked' ? 'Why it is stuck' : 'What happened', para(run.why)) : '');
  const own = run.branch ? section('Works on its own copy', `<p class="branch">${glyph('branch')}<code>${esc(run.branch)}</code></p>${gitHTML(run.result?.facts?.git)}`) : '';
  const closed = alive || run.status === 'starting' || run.say ? '' : para('Its terminal is closed.', 'mu closed'); // the foot says what can be done
  const yours = words ? `<div class="yours"><div class="it user">${itemHTML({ kind: 'user', text: words.text })}</div>${underHTML(run, words, alive)}</div>` : '';
  if (r) return state + yours + resultHTML(run, files, open) + asked + brief + own + closed;
  return state + yours + (run.result ? earlierHTML(run, files, open) : '') + brief + steps + asked + own + closed;
}

function gitHTML(git) {
  if (!git) return '';
  return para(`${count(git.commits, 'commit', 'commits')}${git.uncommitted ? ', and changes that are not committed' : ''}.`, 'mu')
    + (git.outside?.length ? para('It also changed: ' + git.outside.join(', ') + '.', 'mu') : '');
}

/** A file of a result. Only an agent that still runs can read it; without one it is its name. */
function fileRow(path, facts, pane) {
  const found = facts.find((f) => f.path === path)?.found, name = `${glyph('doc')}<span class="grow mono">${esc(path)}</span>`;
  const open = pane && found && !path.startsWith('/') && !path.split('/').includes('..');
  return open ? `<a class="file" href="${voiceHref(pane, 'file')}/${esc(path.split('/').map(encodeURIComponent).join('/'))}" data-k="f-${esc(path)}">${name}${glyph('right')}</a>` : `<p class="file mu">${name}${found === false ? '<span class="bad">not found</span>' : ''}</p>`;
}

/** What is missing at a thread that ended, and its buttons. archived: nothing starts or stops. */
export function threadFoot(run, { alive = true, busy = '', archived = false } = {}) {
  if (run.say && !isOpen(run)) return ''; // the field, and "…"
  const off = busy ? ' disabled' : '', soon = !alive && run.said?.state === 'waits'; // its terminal comes
  const lacks = isOpen(run) || run.checked ? '' : run.result ? 'The lead has not checked this yet.' : run.status === 'silent' ? 'It ended its turn and said nothing.' : 'It has no result.';
  return para(lacks) + (alive ? link(voiceHref(run.pane_id), glyph('speech') + 'Chat') + link(voiceHref(run.pane_id, 'term'), glyph('term') + 'Terminal')
    : soon ? `<button class="pill" disabled>${glyph('speech')}Chat</button><button class="pill" disabled>${glyph('term')}Terminal</button>` : '')
    + (archived ? '' : isOpen(run) ? act('thread-stop', glyph('stop') + (busy === 'thread-stop' ? 'Stopping…' : 'Stop'), 'pill', ` data-run="${esc(run.id)}"${off}`)
      : alive && run.status !== 'closed' ? act('thread-close', glyph('stop') + 'End agent', 'pill', ` data-run="${esc(run.id)}"${off} title="Its work and its files stay."`) : '');
}

// ---------------------------------------------------------------- results and notes

/** Who wrote it. */
const by = (view, run) => (run === 'owner' ? 'You' : view.runs.find((r) => r.id === run)?.title || 'The lead');

export function notesHTML(view) {
  const notes = [...view.notes].sort((a, b) => b.pinned - a.pinned || a.n - b.n);
  return notes.map((n) => `<details class="nt${n.pinned ? ' pinned' : ''}" data-d="n${Number(n.n)}"><summary data-f="n${Number(n.n)}">${glyph(n.pinned ? 'pin' : 'speech')}<span class="grow"><span>${esc(n.text)}</span><small>${esc(by(view, n.by))}, ${esc(at(n.at))}${n.pinned ? ' · pinned' : ''}</small></span></summary>`
    + `<div>${act(n.pinned ? 'unpin' : 'pin', n.pinned ? 'Unpin' : 'Pin', 'act', ` data-n="${Number(n.n)}"`)}${act('forget', 'Delete', 'act bad', ` data-n="${Number(n.n)}"`)}</div></details>`).join('') || '<p class="mu">No notes yet. A note is a fact that every thread gets.</p>';
}

const addNote = (view) => `<a class="act" href="${projectHref(view.id)}/note" data-k="note">${glyph('plus')}Add</a>`;
const stands = (view, signed) => view.state_note && section('Where it stands', para(view.state_note.text, signed ? 'big' : '') + (signed ? `<p class="mu sm">The lead, ${esc(at(view.state_note.at))}</p>` : ''));

/** The side column of a wide window. */
export const asideHTML = (view) => (stands(view, false) || '') + section('Threads', `<div>${threadRows(view)}</div>`.replace('<div></div>', '') || '<p class="mu">None yet. The lead starts them when the work can be split.</p>')
  + section('Notes every thread gets', notesHTML(view), `<a class="ib" href="${projectHref(view.id)}/note" data-k="note" aria-label="Add a note">${glyph('plus')}</a>`);

export function resultsHTML(view) {
  const done = view.runs.filter((r) => r.result).sort((a, b) => Date.parse(b.result.at) - Date.parse(a.result.at));
  return (stands(view, true) || '')
    + section('Results', done.map((r) => `<a class="rrow" href="${threadHref(view.id, r.id)}" data-k="r-${esc(r.id)}"><span class="rh">${sign(r.checked ? 'checked' : 'returned')}<b class="grow">${esc(r.title)}</b><time>${esc(at(r.result.at))}</time></span><span class="rb">${esc(r.result.text)}</span>${r.checked ? '' : '<small class="rb">Not checked yet</small>'}</a>`).join('') || '<p class="mu">No results yet.</p>')
    + section('Notes every thread gets', notesHTML(view), addNote(view));
}

// ---------------------------------------------------------------- the menu, the folders

export function menuHTML(view) {
  const item = (name, icon, words, more = '') => `<button data-act="${name}">${glyph(icon)}<span class="grow">${words}</span>${more && `<span class="mu sm">${more}</span>`}</button>`;
  const n = view.threads.working + (['working', 'starting'].includes(view.lead.state) ? 1 : 0);
  const results = `<a href="${projectHref(view.id)}/results">${glyph('doc')}<span class="grow">Results and notes</span></a>`;
  if (view.archived) return `<div>${results}</div><div>${item('unarchive', 'box', 'Take it out of the archive')}</div>`;
  return (view.hold === 'stopped' || view.not_started ? '' : `<div>${item('stop', 'stop', 'Stop all', n ? n + ' working' : '')}</div>`)
    + `<div>${results}${view.lead.state === 'gone' || !view.lead.pane_id ? '' : `<a href="${voiceHref(view.lead.pane_id, 'term')}">${glyph('term')}<span class="grow">The lead’s terminal</span></a>`}</div>`
    + `<div>${view.not_started ? '' : item('fresh', 'restart', 'Start a fresh lead')}<a href="${projectHref(view.id)}/settings">${glyph('sliders')}<span class="grow">Project settings</span></a>${item('archive', 'box', 'Archive')}</div>`;
}

/** The folders a project can start in, as options: what is open in herdr first. */
export function folderOptions(places) {
  const option = ({ path, why }) => `<option value="${esc(path)}"${why ? ' disabled' : ''}>${esc(short(path) + (why ? ` (${why})` : ''))}</option>`;
  return '<option value="">Choose a folder</option>' + places.filter((p) => !p.why).map(option).join('') + '<option value="/">Another folder…</option>' + places.filter((p) => p.why).map(option).join('');
}
/** The folders of /api/spaces, each with why no project can start there. */
export function foldersOf(got, heads = [], factory = []) {
  const why = new Map([...factory.filter((f) => f.state !== 'finished').map((f) => [f.folder, 'Already a factory project']), ...heads.map((h) => [h.folder, `${h.name} works here`])]);
  return [...new Set([...(got?.spaces || []), ...(got?.folders || [])].map((f) => f.path).filter(Boolean))].map((path) => ({ path, why: why.get(path) || '' }));
}
/** The folder nobody chose yet: a free one with the name that was typed, or the one used last when it is free. */
export function guessFolder(places, name, used) {
  const plain = (s) => s.toLowerCase().replace(/[\s_-]+/g, ''), free = places.filter((p) => !p.why);
  return (plain(name) && free.find((p) => plain(last(p.path)) === plain(name)) || free.find((p) => p.path === used))?.path || '';
}

/** At which field of the form a refusal stands. */
export const fieldOfRefusal = (code) => ({ folder: 'folder', folder_taken: 'folder', factory_running: 'folder', not_kind: 'more' }[code] || 'goal');

/** A refusal with its way out. lost: no answer came, and error begins with the
 * computer's name, as it is written. heads: to open the project that has the folder. */
export function refusalHTML({ code, error, fix, lost }, folder, heads = []) {
  const there = code === 'folder_taken' && heads.find((h) => h.folder === folder);
  return `${sign('failed')}<div><p class="t">${esc(code === 'factory_running' ? 'Already a factory project.' : lost ? error : sentence(error))}</p>${code === 'factory_running' ? para(sentence(error)) : ''}${code === 'folder_taken' ? '<p>Two leads in one folder would undo each other’s work.</p>' : ''}${para(fix && sentence(fix))}`
    + (there ? link(projectHref(there.id), 'Open ' + esc(there.name), 'act') : code === 'too_many_projects' ? link('/projects', 'Show the projects', 'act') : '') + '</div>';
}

/** The name a project gets when none is given. */
export const nameFor = (folder) => (folder === '/' ? '' : last(folder));
