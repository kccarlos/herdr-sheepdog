// The HTML of the /voice app's screens. Every value is escaped here. Pure, so
// node --test covers it (screens.test.mjs); ui.js puts it on the page.

import { esc, renderMarkdown } from '../static/markdown.js';
import { askerOf, askOf, labelOf, optionsHTML, ownWordsHTML, summaryOf, waitingQuestions } from './approvals.js';
import { letterOf } from './call.js';
import { commandHTML } from './command.js';
import { editHTML, isReading, notSentHTML } from './edit.js';
import { lineParts } from '../projects/view.js';
import { failedWords, runShort, runWords } from './background.js';
import { limitLook } from './limit.js';
import { ago, findAgents, nameOf, nobodyAnswers, nowGroups, progress, stateFor, stillRuns, WAITS_SAYS, waitsElsewhere } from './model.js';
import { SAYS, unreadSays } from './misread.js';
import { planWords } from './plan.js';
import { sorted } from '../projects/parts.js';

const PATHS = {
  ask: '<path d="M9 9.2a3 3 0 115 2.2c-1.200 1-2 1.500-2 3M12 18.200v.1"/>',
  work: '<path d="M20 12a8 8 0 11-3-6.2"/>',
  still: '<path d="M20 12a8 8 0 11-3-6.2"/>', // the working sign of an agent whose own turn is over: it stands still
  gauge: '<path d="M5.800 18a8.500 8.500 0 1112.400 0M12 13.500l3.500-4"/>',
  check: '<path d="M5 12.5l4.500 4.500L19 7.5"/>',
  fac: '<circle cx="6" cy="6" r="2.5"/><circle cx="18" cy="6" r="2.5"/><circle cx="12" cy="18" r="2.5"/><path d="M8.500 6h7M7.200 8.200l3.600 7.500M16.800 8.200l-3.600 7.500"/>',
  left: '<path d="M15 5l-7 7 7 7"/>',
  right: '<path d="M9 5l7 7-7 7"/>',
  chev: '<path d="M6 9l6 6 6-6"/>',
  re: '<path d="M20 12a8 8 0 11-2.500-5.800M20 4v4.500h-4.500"/>',
  doc: '<path d="M7 3.500h7l4 4V20a.5.5 0 01-.5.5h-10A.5.5 0 016.500 20V4a.5.5 0 01.5-.5zM14 3.500V8h4"/>',
  off: '<path d="M7 12h10"/>',
  dir: '<path d="M3.500 18.500v-12a1 1 0 011-1h4.500l2 2.500h8.500a1 1 0 011 1v9.500a1 1 0 01-1 1h-15a1 1 0 01-1-1z"/>',
  wave: '<path d="M4 10v4M8 7v10M12 4v16M16 7v10M20 10v4"/>',
  up: '<path d="M6 15l6-6 6 6"/>',
  later: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.500V12l3 2"/>',
  away: '<path d="M4 13.500l2.500-7.500h11l2.500 7.500v4.500a1 1 0 01-1 1h-14a1 1 0 01-1-1zM4 13.500h4.500l1 2.500h5l1-2.500h4.500"/>',
  dots: '<path d="M5 12h.01M12 12h.01M19 12h.01" stroke-width="3"/>',
  moon: '<path d="M19.500 14.500A8 8 0 019.500 4.500a8 8 0 1010 10z"/>',
};
export const icon = (name, cls = '') => `<svg class="i ${cls}" viewBox="0 0 24 24" aria-hidden="true">${PATHS[name]}</svg>`;
export const avatar = (look, name) => `<span class="av ${look}">${name === 'dog' ? '<span class="logo"></span>' : icon(name, name === 'work' ? 'spin' : '')}</span>`;
export const h2 = (text, cls = '') => `<h2 class="${cls}">${text}</h2>`;

/** The one question card. `at` and `of` give it a pager. mark: a sign before who
 * asks, whose name then stands in the question too. In a voice call `say` is who
 * hears what is said; `over`, { at, of }: it is opened over the call. */
export function questionCard(card, { busy = false, at = 0, of = 1, now, here = false, report = false, mark = '', say = '', over = null, later = false } = {}) {
  const q = card.pending;
  const who = esc(askerOf(q));
  if (card.phase === 'answered') {
    return `<section class="q ok" tabindex="-1"><p class="h">${icon('check')}<b>Answered</b></p><p class="t approval-outcome">${esc(card.outcome)}</p><p class="mu sm">${esc(card.spoken || `${askerOf(q)} has your answer.`)}</p></section>`;
  }
  const pager = over ? `<span class="pg">${over.of > 1 ? `<button class="next" data-vc="next" aria-label="Show the next question">${over.at + 1} of ${over.of}${icon('right')}</button>` : ''}<button class="ib" data-vc="close" aria-label="Close, answer later">${icon('up')}</button></span>`
    : of > 1
      ? `<span class="pg"><button class="ib" data-q="-1" aria-label="Previous question">${icon('left')}</button>${at + 1} of ${of}<button class="ib" data-q="1" aria-label="Next question">${icon('right')}</button></span>`
      : `<time>${q.back ? 'Back from Later, ' : ''}${ago(q.created_at, now)}</time>`;
  const dots = later && card.phase === 'open' ? `<button class="ib move" data-move="later" data-pane="${esc(q.pane_id)}" aria-haspopup="menu" aria-label="${esc('Later: ' + askerOf(q))}">${icon('dots')}</button>` : '';
  return `<section class="q" tabindex="-1" aria-label="Question from ${who}"><div class="h">${mark}<span class="grow">${q.pane_id && !q.factory && !here && !over ? `<button data-agent="${esc(q.pane_id)}"><b>${who}</b></button>` : `<b>${who}</b>`}${mark ? '' : ' asks'}</span>${pager}${dots}</div>${q.back && of > 1 && !over ? '<p class="mu sm">Back from Later</p>' : ''}<p class="t">${esc(mark && !q.edit ? summaryOf(q) : askOf(q))}</p>${q.project && q.reason ? `<p class="why">${esc(q.reason)}</p>` : ''}${say ? `<p class="hears">${esc(say)}</p>` : ''}`
    + notSentHTML(card) + (q.edit ? editHTML(q) : q.command ? commandHTML(q.id, q.command) : '')
    + `<div class="opts">${optionsHTML(card, busy)}${ownWordsHTML(card, busy || isReading(q), Boolean(say))}</div>${card.message ? `<p class="mu">${esc(card.message)}</p>` : ''}${card.error ? `<p class="bad approval-error" role="alert">${esc(card.error)}</p>` : ''}${report && q.pane_id && !q.factory ? misreadButton(q.pane_id) : ''}${q.project ? decisionActs(card, busy) : ''}</section>`;
}

/** Under a project's decision in a call, where nobody hears you: its page, which takes your own words, and the way not to answer. */
const decisionActs = ({ pending: q, phase }, busy) => `<div class="also"><a href="/projects#${esc(encodeURIComponent(q.project))}" target="projects">Write something else</a><button data-dismiss="${esc(q.id)}"${phase !== 'open' || busy ? ' disabled' : ''}>Dismiss</button></div>`;

export const misreadButton = (pane) => `<button class="misread" data-misread="${esc(pane)}">${esc(SAYS.button)}</button>`;

/** `sheepdog demo` without a voice key: what to tap, then what comes next. */
export function demoNote(app) {
  if (!app?.demo) return '';
  const [q] = waitingQuestions(app);
  if (q) return `<b>${esc(askerOf(q))} asks you something.</b><span>Tap “${esc(labelOf(q.options[0]))}” on its card.</span>`;
  const a = app.agents?.find((x) => x.last_block?.answered);
  if (a) return `<b>${esc(nameOf(a))} has your answer.</b><span>Next, run <code>sheepdog setup</code> in a terminal to do this with your own agents.</span>`;
  return '<b>This is a demo. The agents are not real.</b><span>In a few seconds one of them asks you something, on a card.</span>';
}

/** The questions behind the first one, small; a tap brings one up. */
export const otherQuestions = (cards, wrap = (row) => row) => cards.map(({ pending: q }) => wrap(`<button class="q min" data-pick="${esc(q.id)}"${q.pane_id && !q.factory ? ` data-pane="${esc(q.pane_id)}"` : ''}>${avatar('b', q.factory ? 'fac' : 'ask')}<span class="grow"><b>${esc(askerOf(q))} asks</b><span class="two">${esc(askOf(q))}</span></span>${icon('chev')}</button>`, q.factory ? '' : q.pane_id)).join('');

const LOOK = { needs_you: ['b', 'ask'], working: ['w', 'work'], running: ['', 'doc'], done: ['d', 'check'], not_running: ['', 'off'], later: ['b', 'ask'], put_away: ['d', 'check'] };
/** In place of the time: where a search finds what the user moved. */
const MOVED = { later: 'Later', put_away: 'Put away' };

/** In place of its time: that something still runs, or its usage limit. Little words to look at,
 * whole ones to hear and in the largest text. */
function standsFor(a, group, now) {
  const words = (cls, short, full, shows = true) => `<span class="${shows ? 'in-short ' : ''}${cls}" aria-hidden="true">${esc(short)}</span><span class="${shows ? 'in-full ' + cls : 'sr'}">${esc(full)}<span class="sr">.</span></span>`;
  if (group === 'working' && stillRuns(a)) return { look: ['w', 'still'], words: words('runs', 'Done, ' + runShort(a.running, true), 'Done, ' + runWords(a.running, true)) };
  const limit = group === 'done' && limitLook(a, now);
  return limit ? { look: ['', 'gauge'], limit, words: words(limit.over ? 'over' : 'limited', limit.short, limit.full) } : null;
}

/** talks: an agent with a voice of its own has a button for it. */
function agentRow(a, group, now, on, talks = false) {
  // Here only when no card asks for it: Sheepdog cannot send this answer.
  const asks = a.last_block?.unread && (group === 'needs_you' || !a.last_block.question) ? unreadSays(a.last_block)
    : group === 'needs_you' && a.state === 'blocked' && `Answer in its terminal${a.last_block?.question && !a.last_block.answered ? `: ${a.last_block.question}` : ''}`;
  const what = [a.unreachable && `Can't reach ${a.computer} right now`, waitsElsewhere(a) && WAITS_SAYS, asks, a.current_task, a.last_task, a.last_result?.spoken].map((s) => String(s || '').trim()).find(Boolean);
  const stands = standsFor(a, group, now);
  const unread = (group === 'done' || stands) && a.attention?.unread;
  const runs = stands?.limit ? runWords(a.running, true) : group === 'working' && !stands && (planWords(a.plan) || runWords(a.running, false));
  const failed = group === 'done' ? failedWords(a) : '';
  const code = (failed && `<span class="sm cut">${esc(failed)}</span>`) + [runs, a.code_state, a.pull_request?.line].filter(Boolean).map((s) => `<span class="mu sm cut">${esc(s)}</span>`).join('');
  const row = `<button class="row${unread ? ' new' : ''}" data-agent="${esc(a.pane_id)}"${a.pane_id === on ? ' aria-current="page"' : ''}>${avatar(...(stands?.look || LOOK[group]))}<span class="grow"><span class="l1"><b class="cut">${esc(nameOf(a))}</b>${unread ? '<span class="sr">New.</span>' : ''}<time>${MOVED[group] || stands?.words || (group === 'needs_you' && a.attention?.back_from_later ? 'Back from Later, ' : '') + stateFor(a.state_since, now)}</time></span><span class="mu cut">${esc(what || a.workspace_label || '')}</span>${code}</span></button>`;
  return talks && a.call?.can ? `<div class="talks">${row}<button class="ib" data-talk="${esc(a.pane_id)}" aria-label="${esc('Talk to ' + nameOf(a))}">${icon('wave')}</button></div>` : row;
}

/** The agent of the voice call, on the ground of the call. */
function callRow(a, on) {
  const what = [a.current_task, a.last_task, a.last_result?.spoken, a.workspace_label].map((s) => String(s || '').trim()).find(Boolean) || '';
  return h2('On a call') + `<button class="row on-call" data-agent="${esc(a.pane_id)}"${a.pane_id === on ? ' aria-current="page"' : ''}><span class="tile" aria-hidden="true">${esc(letterOf(nameOf(a)))}</span><span class="grow"><b class="cut">${esc(nameOf(a))}</b><span class="mu cut">${esc(what)}</span></span></button>`;
}

export function projectRow(p) {
  const { done, total } = progress(p);
  const note = p.alert?.cause ? `<span class="${p.blocked ? '' : 'cut '}warn">${esc(p.alert.cause)}</span>` : `<span class="bar"><i style="width:${total ? Math.round(done / total * 100) : 0}%"></i></span>`;
  return `<button class="row" data-project="${esc(p.id)}">${avatar('', 'fac')}<span class="grow"><span class="l1"><b class="cut">${esc(p.name || p.id)}</b><time>${p.blocked ? "Can't start, " : { stopped: 'Stopped, ', finished: 'Finished, ' }[p.state] || ''}${done} of ${total} done</time></span>${note}</span></button>`;
}

const WORK = { needs_you: ['b', 'ask'], working: ['w', 'work'], ready: ['d', 'check'] };
/** A project with a lead, which has a page of its own. That page keeps one tab, and a call here goes on. */
function leadRow(p) {
  const needs = p.line_kind === 'needs_you';
  return `<a class="row" href="/projects#${esc(encodeURIComponent(p.id))}" target="projects" data-lead="${esc(p.id)}">${avatar(...((!p.not_started && WORK[p.line_kind]) || ['', 'off']))}<span class="grow"><b class="cut">${esc(p.name)}</b><span class="cut ${needs ? 'warn' : 'mu'}">${esc(lineParts(p).join(''))}</span></span></a>`;
}
/** What the lead of a project wants to know, for which no card is here. */
const asksYou = (p) => p.line_kind === 'needs_you' && Boolean(p.open_decision);

const LAST = { needs_you: 'Needs you', working: 'Working', running: 'Running', done: 'Done' };
/** The agents as they were when the computer last answered: to look at. A press opens the chat; there is
 * nothing else to press, and no time, which would go on. now: when that was, for a usage limit. */
export function keptList(app, on, now) {
  const groups = nowGroups(app);
  const row = (a, group) => {
    const limit = group === 'done' && limitLook(a, now);
    const word = group === 'working' && stillRuns(a) ? 'Done, ' + runShort(a.running, true) : limit ? limit.short : group === 'done' && a.state === 'idle' ? 'Idle' : LAST[group];
    const what = [group === 'needs_you' && !a.last_block?.answered && a.last_block?.question, a.current_task, a.last_task, a.workspace_label].map((s) => String(s || '').trim()).find(Boolean) || '';
    const kind = String(a.kind || '');
    return `<button class="row kept" data-agent="${esc(a.pane_id)}"${a.pane_id === on ? ' aria-current="page"' : ''}><span class="sr">Offline. </span><i class="hollow" aria-hidden="true"></i><span class="grow"><span class="l1"><b class="cut">${esc(nameOf(a))}</b><small>${esc(kind && kind[0].toUpperCase() + kind.slice(1))}</small><span class="was">${esc(word)}</span></span><span class="cut">${esc(what)}</span></span></button>`;
  };
  return Object.keys(LAST).flatMap((group) => groups[group].map((a) => row(a, group))).join('');
}

/** The projects with a lead, when this computer has them. */
function leadList(app) {
  if (!app.projects || (app.demo && !app.projects.length)) return '';
  return h2('Projects') + sorted(app.projects.filter((p) => !asksYou(p))).map(leadRow).join('')
    + `<a class="row" href="/projects${app.projects.length ? '' : '#new'}" target="projects" data-lead="">${avatar('', 'doc')}<span class="grow"><b class="cut">${app.projects.length ? 'All projects' : 'New project'}</b>${app.projects.length ? '' : '<span class="mu cut">One agent splits the work and brings the results back</span>'}</span></a>`;
}

const HERDR_DOC = 'https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/install.md#first-herdr';

/** Now without agents: what is missing first, with one next step. local: the
 * browser is on the computer itself, the only place that opens Setup. */
function noAgents(app, host, local) {
  const hero = (title, text, link = '') => `<div class="hero"><h1>${title}</h1><p class="mu">${text}</p>${link}</div>`;
  const v = app.voice || {};
  if (app.herdr === 'socket' && !app.herdr_backends?.length) return hero('herdr is not running', `Your agents run in herdr. Install it or start it on ${esc(host)}.`, `<a class="pill2" href="${HERDR_DOC}" target="_blank" rel="noopener">Get herdr</a>`);
  if (v.mode !== 'off' && (v.setup_needed || v.problem)) return hero(v.setup_needed ? 'The voice has no key' : 'The voice is not connected', local ? 'Setup shows what it needs.' : `Open Setup on ${esc(host)}. It shows what the voice needs.`, local ? '<a class="pill2" href="/setup" target="_blank" rel="noopener">Open Setup</a>' : '');
  if (nobodyAnswers(app)) return hero('No agents yet', 'Start one here or in herdr. When it asks something, you answer it here with a click.', '<button class="pill2" data-space="agent">Start an agent</button>');
  return hero('No agents yet', (v.mode === 'off' ? 'Type' : 'Say or type') + ' what you want done, and in which folder. Sheepdog starts an agent for it.', '<button class="pill2" data-space="agent">Start an agent</button>');
}

/** Now, below the questions: the conversation, then the agents by group. wrap
 * puts a row in its frame (later.js movable); foot: what the user moved away. */
export function nowList({ app, asked, last, others = '', now, on, host = 'your computer', local = false, earlier = null, call = '', talks = false, wrap = (row) => row, foot = '' }) {
  if (!app) return '<div class="row"><span class="av"></span><div class="grow"><div class="sk"></div><div class="sk long"></div></div></div>'.repeat(5);
  const called = call && (app.agents || []).find((a) => a.pane_id === call);
  const groups = nowGroups(app, called ? [...asked, { pane_id: call }] : asked); // it has its own place
  const section = (title, group, first = '') => (first || groups[group].length ? h2(title) + first + groups[group].map((a) => wrap(agentRow(a, group, now, on, talks), a.pane_id)).join('') : '');
  const projects = (app.factory || []).filter((p) => p.state !== 'finished');
  const down = app.herdr_backends?.length && app.herdr_backend && !app.herdr_backends.includes(app.herdr_backend);
  const names = app.herdr_backend === 'hc' ? ['herdr-core', 'herdr-tui'] : ['herdr-tui', 'herdr-core'];
  const empty = !(app.agents || []).length && !(app.factory || []).length;
  return (down ? `<p class="bad sm">${names[0]} is not running on ${esc(host)}. Agents in ${names[1]} do not show here: Sheepdog is set up for ${names[0]}.</p>` : '') + others
    + section('Needs you', 'needs_you', (app.projects || []).filter(asksYou).map(leadRow).join(''))
    + `<button class="row first" data-go="chat">${avatar('s', 'dog')}<span class="grow"><span class="l1"><b>Conversation</b><time>${last ? esc(last.time || 'now') : ''}</time></span><span class="mu cut">${esc(last ? last.text : nobodyAnswers(app) ? 'What your agents did' : 'Ask what is going on')}</span></span></button>`
    + (called ? callRow(called, on) : '') + leadList(app) + section('Working', 'working')
    + (app.demo ? '' : h2('Factory') + projects.map(projectRow).join('')
    + `<button class="row" data-go="factory">${avatar('', 'fac')}<span class="grow"><b class="cut">${app.factory?.length ? 'All projects' : 'Start a project'}</b>${app.factory?.length ? '' : '<span class="mu cut">You give a goal, agents build it</span>'}</span></button>`)
    + section('Running', 'running') + section('Done', 'done') + section('Not running', 'not_running') + foot
    + (empty && !down ? noAgents(app, host, local) : '')
    + endedList(app.ended_agents, now) + earlierList(earlier, now);
}

/** The agents that ended, folded: a button on each opens it again. */
function endedList(ended, now) {
  if (!ended?.length) return '';
  return `<details class="fold" data-d="ended"><summary class="ev" data-f="ended"><b class="grow">Ended (${ended.length})</b>${icon('chev')}</summary>${ended.map((e) => endedRow(e, `<span class="l1"><b class="cut">${esc(e.name)}</b><time>${esc(ago(e.ended_at, now))}</time></span><span class="mu cut">${esc(folderOf(e))}</span>`)).join('')}</details>`;
}

const folderOf = (e) => e.cwd.split('/').filter(Boolean).at(-1) || e.cwd;
const endedRow = (e, words) => `<div class="row">${avatar('', 'off')}<span class="grow">${words}</span><button class="pill2 quiet" data-space="reopen" data-id="${esc(e.id)}" aria-label="${esc('Open ' + e.name + ' again')}">Open again</button></div>`;

/** The conversations from before, folded; they are read when it opens. got:
 * {list}, {failed}, {} while they are read, or null on a computer without them. */
function earlierList(got, now) {
  if (!got) return '';
  const note = (text) => `<p class="mu sm">${text}</p>`;
  const rows = got.failed ? note('The earlier conversations could not be read.') + '<button class="pill2 quiet" data-space="earlier">Try again</button>'
    : !got.list ? note('Reading')
      : got.list.map((e) => endedRow(e, `<b class="two">${esc(e.name)}</b><span class="mu">${e.kind === 'codex' ? 'Codex' : 'Claude Code'}, ${esc(folderOf(e))}, <time>${esc(ago(e.ended_at, now))}</time></span>`)).join('') || note('None found. Claude Code and Codex conversations in your project folders show here, once nothing was written in them for 5 minutes.');
  return `<details class="fold" data-d="earlier"><summary class="ev" data-f="earlier" data-space="earlier"><b class="grow">Earlier conversations</b>${icon('chev')}</summary>${rows}</details>`;
}

/** The list while something is looked for: the agents by name, then those whose
 * chat has the words. chats: null on a computer that cannot look there. */
export function searchList({ app, words, chats, now, on }) {
  const named = findAgents(app, words);
  const listed = new Map(findAgents(app, '').map(([a, group]) => [a.pane_id, [a, group]]));
  const note = (text) => `<p class="mu sm" role="status">${text}</p>`;
  const hits = (chats?.hits || []).filter((h) => listed.has(h.pane_id));
  const hit = ({ pane_id, text }) => {
    const [a, group] = listed.get(pane_id);
    return `<button class="row" data-agent="${esc(pane_id)}" data-tab="chat"${pane_id === on ? ' aria-current="page"' : ''}>${avatar(...(standsFor(a, group, now)?.look || LOOK[group]))}<span class="grow"><b class="cut">${esc(nameOf(a))}</b><span class="mu cut">${esc(text)}</span></span></button>`;
  };
  return h2('Agents') + (named.map(([a, group]) => agentRow(a, group, now, on)).join('') || note('No agent has this in its name, title, space or folder.'))
    + (!chats ? '' : h2('In chats') + hits.map(hit).join('')
      + (chats.failed ? note('The chats could not be searched. Press Enter in the search field to try again.')
        : chats.busy ? note('Searching')
          : (hits.length ? '' : note('No chat has these words.')) + (chats.partial ? note('Not everything was searched: a chat is very long, or it took too long.') : '')));
}

/** The conversation's rows as HTML. */
export function conversationList(rows, { thinking = false, older = false, steps = [], nobody = false, hold = false } = {}) {
  const held = hold ? '<p class="ev hold"><span class="logo"></span>Sheepdog is on hold and hears nothing.</p>' : '';
  if (!rows.length && !thinking && !hold) return `<p class="hero mu">${nobody ? 'What your agents did shows here.' : 'Ask what is going on, or say what you want done.'}</p>`;
  const caret = '<span class="caret"></span>';
  const row = (r) => {
    const text = esc(r.text) + (r.live ? caret : '');
    switch (r.k) {
      case 'day': return `<p class="day">${text}</p>`;
      case 'me': return `<p class="me"><span class="sr">You: </span>${text}</p>${r.failed || r.late ? `<div class="unsent"><p class="bad sm">${r.failed ? `Not sent. ${esc(r.failed)}` : 'Not sent yet.'}</p><button class="pill2 quiet" data-retry="${Number(r.line)}">Try again</button></div>` : ''}`;
      case 'dog': return `<div class="dogsay"><p class="who"><span class="logo"></span>Sheepdog</p><p>${text}</p>${r.detail ? `<details data-d="d${Number(r.id)}"><summary class="more" data-f="d${Number(r.id)}">Details</summary><div class="card-body">${renderMarkdown(r.detail)}</div></details>` : ''}</div>`;
      case 'fold': return `<details class="fold" data-d="f${Number(r.id)}"><summary class="ev ${r.icon}" data-f="f${Number(r.id)}">${icon(r.icon)}<span class="grow">${text.replace(/^\d+ (agent )?updates/, '<b>$&</b>')}${(r.peek || []).map((line) => `<span class="peek">${esc(line)}</span>`).join('')}</span><time>${esc(r.time)}</time></summary>${r.rows.map(row).join('')}</details>`;
      case 'card': return `<button class="pick" data-card="${Number(r.id)}">${avatar('', 'doc')}<b class="grow">${text}</b>${icon('right')}</button>`;
      default: return `<p class="ev ${r.icon}">${icon(r.icon)}<span class="grow">${text}</span><time>${esc(r.time)}</time></p>`;
    }
  };
  return (older ? '<button class="pill2 quiet mid" data-older>Show earlier</button>' : '') + rows.map(row).join('')
    + (steps.length ? `<div class="steps">${steps.map((x) => `<button class="pill2 quiet" data-say="${esc(x.text)}">${esc(x.label)}</button>`).join('')}</div>` : '')
    + (thinking ? `<p class="ev" role="status">Thinking${caret}</p>` : '') + held;
}

const TIMES = /<time>(.*?)<\/time>/g;

/** Puts what make returns into el when it changed. A screen that breaks says
 * so in its own place: it must never end the call. When only times changed,
 * the rest stays as it is, for the finger and the screen reader. Keeps the
 * keyboard's place; when that is gone, the card on the screen gets it. */
export function put(el, make) {
  let html;
  try {
    html = make();
  } catch (e) {
    console.error('[voice] a screen broke', e);
    html = '<p class="hero mu">This part could not be shown. Reload the page after the call.</p>';
  }
  if (el.shown === html) return false;
  if (el.shown?.replace(TIMES, '') === html.replace(TIMES, '')) {
    const times = [...html.matchAll(TIMES)];
    el.querySelectorAll('time').forEach((t, i) => { t.innerHTML = times[i][1]; });
    el.shown = html;
    return false;
  }
  const focused = globalThis.document?.activeElement;
  const at = focused && el.contains?.(focused) ? Object.entries(focused.dataset) : null;
  const open = [...(el.querySelectorAll?.('details[open]') || [])].map((d) => d.dataset.d);
  const top = el.scrollTop; // Safari starts again at the top
  el.shown = html;
  el.innerHTML = html;
  for (const id of open) el.querySelector(`details[data-d="${id}"]`)?.setAttribute('open', '');
  if (top) el.scrollTop = top;
  if (at) {
    const same = [...el.querySelectorAll('button, summary, select, a')].find((b) => at.length && !b.disabled && at.every(([k, v]) => b.dataset[k] === v));
    (same || el.querySelector('[tabindex="-1"]'))?.focus({ preventScroll: true });
  }
  return true;
}
