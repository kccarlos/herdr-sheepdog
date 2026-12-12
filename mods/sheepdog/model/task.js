// A factory task's page, the project's log (History), and the Dock badge and
// toast for questions (docs/dev/design/herdr-app.md, sections 4 and 7, PR 11).
// The task's words are the phone's FactoryTaskDetail (cases shared through
// ios/Tests/Fixtures/factory-task.json); the log's are the web's
// (web/factory/log.js, board FactoryWebLog). No herdr imports: node tests it.

import { stageLabel } from "./factory.js";
import { openQuestions, summaryOf } from "./questions.js";

const text = (v) => (typeof v === "string" ? v.trim() : "");
const list = (v) => (Array.isArray(v) ? v : []);

// How long a run has gone, as the phone's Agent.duration.
export function duration(ms) {
  const m = Math.floor(Math.max(0, ms) / 60000);
  if (m < 1) return "just now";
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h >= 48) return `${Math.floor(h / 24)} days`;
  return m % 60 ? `${h} h ${m % 60} min` : `${h} h`;
}

// The page of one task: `state` is its project's (the run line shows only while it runs).
export function taskPage(task, state, now) {
  const started = Date.parse(task.run_started_at);
  const run = state === "running" ? [text(task.run_role), text(task.run_cli), text(task.model), Number.isFinite(started) ? duration(now - started) : ""].filter(Boolean).join(" · ") : "";
  const d = task.last_actor_decision;
  const rounds = Number(task.rounds) || 0;
  return {
    ref: task.ref,
    title: text(task.title) || task.ref,
    stage: stageLabel(task.stage),
    after: list(task.after).length ? `after ${task.after.join(", ")}` : null,
    rounds: rounds > 0 ? `${rounds} review ${rounds === 1 ? "round" : "rounds"}` : null,
    run: run || null,
    brief: text(task.brief) || null,
    steps: list(task.steps).map((s) => ({ name: s.name, state: s.state, word: s.state === "todo" ? "to come" : s.state, text: text(s.text) || null })),
    last: text(d?.decision) ? { actor: d.by === "owner" ? "you" : d.by, decision: text(d.decision), why: text(d.why) ? `Why: ${text(d.why)}` : null, at: d.at } : null,
    terminal: text(task.terminal) || null,
  };
}

// Without Intl: the mod runtime may have no locale data (model/timeline.js).
const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const pad = (n) => String(n).padStart(2, "0");
const dayKey = (d) => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
const MARKS = { merged: "merged", needs_decision: "held up", asked_you: "asked you", yours: "you" };

// The log as the web shows it: `body` is /log's answer (oldest first), or null
// with `error`. Rows are day headings ({ day }) and lines, newest first.
export function logView(body, { now = Date.now(), observations = false, forTask = false, error = "" } = {}) {
  if (error) return { error: `Can't load the log. Trying again. ${error}`, rows: [] };
  const lines = list(body?.lines);
  if (!lines.length) {
    const routine = !observations && Boolean(body?.has_observations);
    return { rows: [], showRoutine: routine, empty: routine ? "Nothing but routine checks yet." : forTask ? "Nothing logged for this task yet." : "Nothing logged yet." };
  }
  const today = new Date(now);
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  const rows = [];
  let shown = "";
  for (const l of [...lines].reverse()) {
    const d = new Date(l.at);
    const ok = !Number.isNaN(d.getTime());
    if (ok && dayKey(d) !== shown) {
      shown = dayKey(d);
      const label = `${DAYS[d.getDay()]} ${d.getDate()} ${MONTHS[d.getMonth()]}`;
      rows.push({ day: shown === dayKey(today) ? `Today, ${label}` : shown === dayKey(yesterday) ? `Yesterday, ${label}` : label });
    }
    rows.push({
      time: ok ? `${pad(d.getHours())}:${pad(d.getMinutes())}` : "",
      mark: MARKS[l.kind] ?? null,
      by: l.kind === "yours" ? null : l.by === "owner" ? "you" : text(l.by) || null,
      task: forTask ? null : text(l.task) || null,
      decision: text(l.decision) || null,
      why: text(l.why) || null,
    });
  }
  return { rows, more: lines.length >= 100 ? "The newest 100 lines." : null };
}

// The Dock badge: how many questions are open, "" (cleared) at none.
export const badgeText = (app) => (openQuestions(app).length ? String(openQuestions(app).length) : "");

// The toast for a new factory question. herdr-app toasts an agent's own
// question itself. The ids already toasted are shared by every copy of the
// panel (TOAST_KEY), the newest 100, never trimmed to one copy's view: a copy
// behind on /api/state must not make another toast again. With nothing
// shared yet (the first run), the open questions are marked, not toasted.
export const TOAST_KEY = "sheepdog.toasted";
export function toastPlan(app, saved) {
  const asks = openQuestions(app).filter((q) => q.factory && text(q.id));
  const seen = Array.isArray(saved) ? saved : null;
  const fresh = seen ? asks.filter((q) => !seen.includes(q.id)) : [];
  const name = (q) => text(list(app?.factory).find((h) => h?.id === q.factory.project)?.name);
  return {
    toasts: fresh.map((q) => ({ id: q.id, title: name(q) ? `${name(q)} asks` : "A factory project asks", body: summaryOf(q) })),
    seen: [...(seen ?? []), ...(seen ? fresh : asks).map((q) => q.id)].slice(-100),
  };
}
