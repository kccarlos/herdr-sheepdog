// The open questions as the panel floats them, and what a tap on an option
// does (dev/design/0010-conversation-timeline.md, section 15; ports
// ApprovalFlow, ios/Sources/SheepdogKit). Each question, by the daemon's id,
// is open, sending, answered or gone:
//
//   open --tap--> sending --200--> answered
//     ^              |--409--> gone (and the state is asked again)
//     '----error-----'  (open again, with the error under the buttons)
//
// A settled card stays LINGER_MS after the daemon stopped listing it, so the
// answer can be read. It asks the daemon through `http` and tells subscribers
// when something changed; it never draws. No herdr imports: node tests it.

import { canAnswerApp } from "./host-app.js";
import { projects } from "./factory.js";

// How long an answered or gone question stays once /api/state no longer has it.
export const LINGER_MS = 4000;

export const GONE = "That question was already answered or has gone.";

// A worker's approval prompt the user can answer by tap.
const answerable = (q) => q?.kind === "answer_prompt" && Array.isArray(q.options) && q.options.length > 0;

// The questions of /api/state that wait for the user: not those they put off
// (Later, `attention.later`), which the agent's own window still answers.
export const waiting = (app) => {
  const off = new Set((Array.isArray(app?.agents) ? app.agents : []).map((a) => a?.attention?.later?.pending_id).filter(Boolean));
  return (app?.questions ?? []).filter((q) => !off.has(q?.id));
};

// The open questions, oldest first: `questions`, else the voice's
// `pending_action`.
export function openQuestions(app) {
  const list = app?.questions?.length ? waiting(app) : app?.pending_action ? [app.pending_action] : [];
  return list.filter(answerable);
}

// A factory question needs the owner's proof (a paired device or live voice,
// docs/safety.md); the daemon refuses the panel's tap, so its card has no
// buttons and says where to answer instead.
export const ownerOnly = (q) => Boolean(q?.factory);
export const ANSWER_ELSEWHERE = "Answer it in the Sheepdog app on your phone, by voice, or at /factory in a paired browser.";

// Where Sheepdog.app runs (macOS, the app installed) a factory card has
// Answer…, which opens the app with the question's id and nothing else: the
// app reads the question from the daemon and answers as this Mac's paired
// device (dev/design/0018-herdr-app.md section 5). "answer", "update" (an
// app too old to open the link), or null: anything not known yet keeps the
// card as it is.
export function answersInApp({ platform, installed, appVersion } = {}) {
  if (platform !== "macos" || installed !== true || appVersion == null) return null;
  return canAnswerApp(appVersion) ? "answer" : "update";
}
export const answerLink = (id) => "sheepdog://answer/" + encodeURIComponent(id);
export const ANSWER_IN_APP = "Answer… opens Sheepdog.app. You can also answer on your phone or by voice.";
// Names no version: the user can only get the latest release.
export const UPDATE_TO_ANSWER = `Get the latest Sheepdog.app (brew upgrade --cask kccarlos/tap/sheepdog-app) to answer here. Until then, answer on your phone, by voice, or at /factory in a paired browser.`;
// The start card: the project's gate with no task, the one the first plan
// cancels (internal/factory/report.go cancelStartAsks). "start" typed in the
// coordinator's terminal counts for it (internal/factory/greeting.md), and
// for no other card.
export const isStartCard = (q) => q?.factory?.kind === "gate" && !q.factory.task;
export const SAY_START = "Or say start in the coordinator's terminal.";
// What a factory card says under its options, for answersInApp's mode; the
// start card adds SAY_START only with its coordinator's terminal (coordinatorPane).
export const whereToAnswer = (mode, coordinator = "") =>
  (mode === "answer" ? ANSWER_IN_APP : mode === "update" ? UPDATE_TO_ANSWER : ANSWER_ELSEWHERE) + (coordinator ? " " + SAY_START : "");
// The start card's project's running coordinator terminal (the board's own
// rule, model/factory.js), for Show the coordinator; "" for any other card.
export const coordinatorPane = (q, app) => (isStartCard(q) ? projects(app).find((p) => p.id === q.factory.project)?.pane ?? "" : "");
export const APP_DID_NOT_OPEN = "Sheepdog.app did not open. Answer on your phone or by voice.";


// What a card says, in plain words.
export function summaryOf(q) {
  for (const text of [q.summary, q.spoken_summary, q.question]) if (text?.trim()) return text.trim();
  return "An agent is waiting for your answer.";
}

// The label to show: without the recommendation marker when the daemon split
// it off (the card shows a "Recommended" tag instead).
export const labelOf = (option) => option.title?.trim() || option.label;

export function createAnswers({ http, newKey, exec = null, now = Date.now, refresh = async () => {} }) {
  // phases: id -> { phase: "sending" | "answered" | "gone", option, outcome, spoken, message, pending, at } or { phase: "open", error }
  let snapshot = { phases: {} };
  const listeners = new Set();

  const set = (id, phase) => {
    snapshot = { phases: { ...snapshot.phases, [id]: phase } };
    for (const listener of listeners) listener(snapshot);
  };
  const phaseOf = (id) => snapshot.phases[id] ?? { phase: "open", error: null };
  const busy = () => Object.values(snapshot.phases).some((p) => p.phase === "sending");

  // Taps `option` (an entry of the question's `options`) of question `q`.
  // One tap at a time; a tap on a question that is not open sends nothing.
  async function answer(q, option) {
    if (busy() || ownerOnly(q) || phaseOf(q.id).phase !== "open") return;
    set(q.id, { phase: "sending", option, pending: q, at: now() });
    try {
      const res = await http.answer(q.id, option.index, newKey());
      set(q.id, { phase: "answered", option, outcome: `You chose ${labelOf(option)}`, spoken: res.spoken ?? null, pending: q, at: now() });
    } catch (err) {
      if (err.status === 409) set(q.id, { phase: "gone", message: GONE, pending: q, at: now() });
      else set(q.id, { phase: "open", error: err.status ? err.message : "Sheepdog did not answer. Try again." });
    }
    // The question is settled either way; the state says what is still open.
    await refresh();
  }

  // Answer…: opens Sheepdog.app on factory question `q`. Nothing goes to the
  // daemon from here; when the app did not open, the card says so.
  async function openApp(q) {
    if (!ownerOnly(q) || !exec) return;
    let opened = false;
    try {
      opened = (await exec("open", [answerLink(q.id)]))?.code === 0;
    } catch {}
    set(q.id, { phase: "open", error: opened ? null : APP_DID_NOT_OPEN });
  }

  // The cards to float: the open questions with their phases, and in front of
  // them the settled ones the daemon no longer lists (until they have lingered).
  function cards(app) {
    const open = openQuestions(app);
    const ids = new Set(open.map((q) => q.id));
    const lingering = Object.entries(snapshot.phases)
      .filter(([id, p]) => !ids.has(id) && (p.phase === "answered" || p.phase === "gone" || p.phase === "sending"))
      .map(([, p]) => p.pending);
    return [...lingering, ...open].map((pending) => ({ pending, ...phaseOf(pending.id) }));
  }

  // Forgets a settled question that has lingered, and a phase of a question
  // that went away while open. `app` is the state as it is now.
  function prune(app) {
    const ids = new Set(openQuestions(app).map((q) => q.id));
    const t = now();
    const kept = Object.entries(snapshot.phases).filter(([id, p]) => {
      if (p.phase === "sending") return true;
      if (p.phase === "open") return ids.has(id);
      return ids.has(id) || t - p.at < LINGER_MS;
    });
    if (kept.length === Object.keys(snapshot.phases).length) return;
    snapshot = { phases: Object.fromEntries(kept) };
    for (const listener of listeners) listener(snapshot);
  }

  return {
    getState: () => snapshot,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    answer,
    openApp,
    cards,
    prune,
    busy,
  };
}
