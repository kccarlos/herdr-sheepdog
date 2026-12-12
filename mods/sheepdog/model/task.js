// A factory task's page, the project's log (History), and the Dock badge and
// toast for questions (docs/dev/design/herdr-app.md, sections 4 and 7, PR 11).
// The task's words are the phone's FactoryTaskDetail (cases shared through
// ios/Tests/Fixtures/factory-task.json); the log's are the web's
// (web/factory/log.js, board FactoryWebLog). No herdr imports: node tests it.

import { stageLabel } from "./factory.js";
import { openQuestions, summaryOf } from "./questions.js";
import { DAYS, dayTitle, localTime, MONTHS, pad } from "./timeline.js";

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
  const at = Date.parse(d?.at);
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
    last: text(d?.decision) ? { actor: d.by === "owner" ? "you" : d.by, decision: text(d.decision), why: text(d.why) ? `Why: ${text(d.why)}` : null, at: text(d.at) || null, when: Number.isFinite(at) ? `${dayTitle(localTime.startOfDay(at), now)}, ${localTime.formatTime(at)}` : null } : null,
    terminal: text(task.terminal) || null,
  };
}

const dayKey = (d) => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
const MARKS = { merged: "merged", needs_decision: "held up", asked_you: "asked you", yours: "you" };

// The log as the web shows it: `body` is /log's answer (oldest first), or null
// with `error`. Rows are day headings ({ day }) and lines, newest first. A
// failed read keeps `last`, the last good view, with the error above it.
export function logView(body, { now = Date.now(), observations = false, forTask = false, error = "", last = null } = {}) {
  if (error) return { ...(last ?? { rows: [] }), error: `Can't load the log. Trying again. ${error}` };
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

// One copy's step for the Dock badge, which every copy of the panel shares.
// A copy sets it only when its own count changes, so two copies a poll apart
// never set it back and forth. `copies` (COPIES_KEY) is when each running copy
// last ticked; a copy that closes clears the badge only when no other copy has
// ticked lately, so closing the palette's copy does not blank the docked one's.
// Returns { set (the badge to set, or null), copies (to save, or null) }.
export const COPIES_KEY = "sheepdog.copies";
const LIVE_MS = 3000;
export function badgeStep({ count, shown, copies, self, now, closing = false }) {
  const others = Object.fromEntries(Object.entries(copies && typeof copies === "object" ? copies : {}).filter(([id, at]) => id !== self && now - at < LIVE_MS));
  if (closing) return { set: Object.keys(others).length ? null : "", copies: others };
  // A copy that was not ticking (pruned by one that closed and cleared) sets it again.
  const mine = copies?.[self];
  const pruned = typeof mine !== "number";
  return { set: count !== shown || pruned ? count : null, copies: pruned || now - mine >= LIVE_MS / 3 ? { ...others, [self]: now } : null };
}

// The toast for a new factory question. herdr-app toasts an agent's own
// question itself. The ids already toasted are shared by every copy of the
// panel (TOAST_KEY), never trimmed to one copy's view: a copy behind on
// /api/state must not make another toast again. The newest 100 are kept, and
// the open questions always among them, so an open question never toasts
// twice. With nothing shared yet (the first run), the open questions are
// marked, not toasted. `save` says whether `seen` must be written back.
// No race between copies: herdr-app runs every mod copy in one JavaScript
// runtime, shared() and setShared() are synchronous, and main.js reads, plans
// and writes with no await between, so no other copy runs in the middle
// (checked with two live copies on herdr-app 0.1.12 and 0.1.21).
export const TOAST_KEY = "sheepdog.toasted";
export const TOAST_KEEP = 100;
export function toastPlan(app, saved) {
  const asks = openQuestions(app).filter((q) => q.factory && text(q.id));
  const seen = Array.isArray(saved) ? saved : null;
  const fresh = seen ? asks.filter((q) => !seen.includes(q.id)) : [];
  const open = new Set(asks.map((q) => q.id));
  const name = (q) => text(list(app?.factory).find((h) => h?.id === q.factory.project)?.name);
  return {
    toasts: fresh.map((q) => ({ id: q.id, title: name(q) ? `${name(q)} asks` : "A factory project asks", body: summaryOf(q) })),
    seen: [...(seen ?? []).filter((id) => !open.has(id)), ...open].slice(-TOAST_KEEP),
    save: !seen || fresh.length > 0,
  };
}
