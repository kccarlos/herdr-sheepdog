// The factory in the panel: the projects of /api/state's `factory`, the one
// line about each, the board's tasks and the commands behind Stop, Resume and
// New goal (dev/design/0018-herdr-app.md, section 4). The words and their
// order are the phone's (ios/Sources/SheepdogKit: FactoryStatusLine,
// FactoryAgentsList, FactoryProjectBoard; dev/design/0016-factory-ui.md). No
// herdr imports: node tests it.

const text = (v) => (typeof v === "string" ? v.trim() : "");
const num = (counts, key) => Number(counts?.[key]) || 0;
const list = (v) => (Array.isArray(v) ? v : []);

// Each project with what its line needs: its running coordinator's pane, its
// open questions, and whether that coordinator is stuck at a prompt (its
// agent is blocked, or an ordinary question sits on its pane).
export function projects(app) {
  const questions = list(app?.questions);
  const blocked = new Set(list(app?.agents).filter((a) => a?.state === "blocked").map((a) => text(a.pane_id)));
  return list(app?.factory)
    .filter((h) => text(h?.id))
    .map((head) => {
      const pane = head.state === "running" ? text(head.coordinator_pane) : "";
      const asks = questions.filter((q) => q?.factory?.project === head.id).length;
      const stuck = Boolean(pane) && (blocked.has(pane) || questions.some((q) => !q?.factory && text(q?.pane_id) === pane));
      return { id: head.id, name: text(head.name) || head.id, head, pane, asks, stuck };
    });
}

const STAGES = [
  ["owner_gate", "needs your approval", true], ["owner_answer", "waiting on you", true], ["blocked_or_failed", "blocked", false],
  ["ci", "waiting on CI", false], ["working", "working", false], ["waiting_on_dep", "waiting on others", false], ["queued", "queued", false],
];
export const stageLabel = (stage) => (stage === "done" ? "done" : STAGES.find(([s]) => s === stage)?.[1] ?? String(stage || "").replaceAll("_", " "));

// "2 working · 1 waiting on you · 2 not started · 9 of 14 done", zeros left out.
export function countsLine(item) {
  const c = item.head.counts ?? {};
  const total = Object.values(c).reduce((a, n) => a + (Number(n) || 0), 0);
  const part = (n, label) => (n > 0 ? `${n} ${label}` : null);
  const named = ["working", "owner_answer", "owner_gate", "queued", "waiting_on_dep", "done"];
  const others = Object.keys(c).filter((k) => !named.includes(k)).map((k) => [k, stageLabel(k)]).sort((a, b) => a[1].localeCompare(b[1])).map(([k, l]) => part(num(c, k), l));
  const waiting = Math.max(item.asks, num(c, "owner_answer") + num(c, "owner_gate"));
  return [part(num(c, "working"), "working"), ...others, part(waiting, "waiting on you"), part(num(c, "queued") + num(c, "waiting_on_dep"), "not started"), total > 0 ? `${num(c, "done")} of ${total} done` : "no tasks yet"]
    .filter(Boolean)
    .join(" · ");
}

// The one line about a project: the first that fits. Amber means the owner has
// something to do.
export function statusLine(item) {
  if (item.asks > 0) return { text: item.asks === 1 ? "1 question for you" : `${item.asks} questions for you`, amber: true };
  if (item.stuck) return { text: "The coordinator is waiting at a prompt. Answer it with the keys.", amber: true };
  const alert = item.head.alert;
  if (text(alert?.cause)) {
    const words = alert.kind === "agents_down" && !item.pane ? `The ${item.name} coordinator is not running: ${alert.cause}` : alert.cause;
    return { text: words, amber: Boolean(text(alert.fix)), fix: text(alert.fix) ? `Fix: ${text(alert.fix)}` : null };
  }
  const hasTasks = Object.values(item.head.counts ?? {}).some((n) => n > 0);
  return { text: hasTasks ? countsLine(item) : "No plan yet", amber: false };
}

// The alerts that keep a coordinator from starting (flow.Alert.IsStopping, and agents_down).
const STOPPING = ["no_pool", "disk", "consent_prompt", "agents_down"];

// What the board says above its tasks, for a project without a terminal.
// `live`: an agent of the project still runs (its coordinator or a task's run).
export function barNote(item, live = false) {
  const state = item.head.state;
  if (state === "stopped") return "Stopped. No agent is running. Resume goes on with the same goal.";
  if (state === "finished") return live ? "Finished. An agent is still running." : "Finished. To go on, reopen it with a new goal.";
  if (state === "running" && item.head.goal_undelivered) return "The coordinator did not get the new goal. Give it the goal again.";
  if (state === "running" && !item.pane && !STOPPING.includes(item.head.alert?.kind)) return "The coordinator is starting. Its terminal opens on the project's page.";
  return null;
}

// Which buttons the board has, as the phone's: Stop while running or while a
// finished project's agent still runs; Resume when stopped; New goal (Reopen
// when finished). None without a folder: the commands name the folder.
export function actions(item, live = false) {
  const { state } = item.head;
  const folder = Boolean(text(item.head.folder));
  return { stop: folder && (state === "running" || (state === "finished" && live)), resume: folder && state === "stopped", goal: folder && state !== "unknown" };
}

// What a failed `sheepdog factory start|stop` says: a refused start (Resume,
// New goal) prints one line, then one line per failed check; show every
// check. A failed Stop says its own words.
export function failureNote(output, verb) {
  const lines = String(output || "").trim().split("\n").map((l) => l.trim()).filter(Boolean);
  if (verb !== "Stop" && lines.length > 1) return [`Not started: a start check failed. Fix it, then press ${verb} again.`, ...lines.slice(1)].join("\n");
  return lines.join("\n") || `sheepdog factory did not ${verb === "Stop" ? "stop" : "start"} it.`;
}
// herdr-app 0.1.21's exec rejects a timeout with "<cmd> took longer than <n> s
// and was stopped" ("… s on <machine> and was stopped" elsewhere).
export const timedOut = (error) => /took longer than .* and was stopped/.test(String(error?.message ?? error));

// Whether the board's tasks are asked again: another project, nothing yet, or
// the state changed (a factory.changed event) at least 2 s ago, else every 15 s.
export function boardDue(data, id, app, now) {
  if (data?.id !== id) return true;
  const age = now - (data.at ?? 0);
  return age >= 15000 || (data.app !== app && age > 2000);
}

// The line under "no tasks yet". A project from a plan (head.plan) already has the owner's start.
export function emptyNote(head) {
  if (head.state !== "running") return "The coordinator has not planned this project yet.";
  if (head.blocked) return "It goes on by itself when this is solved.";
  return head.plan ? "The coordinator plans from your plan. You do not need to say start." : "The coordinator plans when you say start.";
}

// `sheepdog factory …` arguments: start the folder with `goal` (Resume passes
// the stored goal, unchanged), or stop it. Null when the project has no folder
// or the goal is empty.
export function startArgs(head, goal = head.goal) {
  const folder = text(head.folder);
  return folder && text(goal) ? ["factory", "start", folder, "--goal", goal] : null;
}
export const stopArgs = (head) => (text(head.folder) ? ["factory", "stop", text(head.folder)] : null);

// A task's one line under its title: the run while it works, else what it
// waits for, else its step.
function stepSummary(task) {
  const steps = list(task.steps);
  let i = steps.findIndex((s) => s.state === "now");
  if (i < 0) i = steps.findLastIndex((s) => s.state !== "todo");
  if (i < 0) i = steps.length ? 0 : -1;
  if (i < 0) return stageLabel(task.stage);
  const step = steps[i];
  if (step.name === "review" && step.text) return step.text;
  const skipped = steps.find((s) => s.name === "review" && s.state === "skipped");
  if (step.name === "CI" && skipped) return `CI, review ${skipped.text || "skipped"}`;
  const detail = step.name === "implementing" ? text(step.text).split("; ")[0] : text(step.text);
  return detail ? `${step.name}, ${detail}` : step.name;
}

const minutes = (ms) => (ms < 60000 ? "<1 min" : ms < 3600000 ? `${Math.floor(ms / 60000)} min` : `${Math.floor(ms / 3600000)} h ${Math.floor((ms % 3600000) / 60000)} min`);

function row(task, head, now) {
  const started = Date.parse(task.run_started_at);
  const run = head.state === "running" && task.stage === "working" && text(task.run_role) ? [task.run_role, Number.isFinite(started) ? minutes(now - started) : null].filter(Boolean).join(", ") : null;
  const reason = run ? `${stepSummary(task)} · ${run}` : text(task.why_waiting) || stepSummary(task);
  return { ref: task.ref, title: text(task.title) || task.ref, reason, terminal: text(task.terminal) || null, task };
}

// The tasks by stage, in the phone's order; "not started" (queued or waiting
// on others, never reviewed) and "done" (newest first) are folds.
export function board(tasks, head, now = Date.now()) {
  const rows = [...list(tasks)].sort((a, b) => (a.layer ?? 0) - (b.layer ?? 0)).map((t) => row(t, head, now));
  const notStartedRow = (r) => ["queued", "waiting_on_dep"].includes(r.task.stage) && !list(r.task.steps).some((s) => s.name === "review" && s.state !== "todo");
  const active = rows.filter((r) => !notStartedRow(r) && r.task.stage !== "done");
  const known = STAGES.map(([s, label, amber]) => ({ stage: s, label, amber }));
  const extra = [...new Set(active.map((r) => r.task.stage))].filter((s) => !STAGES.some(([k]) => k === s)).sort().map((s) => ({ stage: s, label: stageLabel(s), amber: false }));
  const groups = [...known, ...extra].map((g) => ({ ...g, rows: active.filter((r) => r.task.stage === g.stage) })).filter((g) => g.rows.length);
  const done = rows.filter((r) => r.task.stage === "done").sort((a, b) => (Date.parse(b.task.ended_at) || 0) - (Date.parse(a.task.ended_at) || 0));
  return { groups, notStarted: rows.filter(notStartedRow), done, live: rows.some((r) => text(r.task.run_role)) };
}

// The software factory mod (gallery/factory): the same board in its own tab.
export const FACTORY_MOD = "sheepdog-factory";

// With that mod installed, the voice panel's Factory tab goes there instead of
// drawing the board a second time: to its pane if one is open (pane.focus
// shows that tab too), else to a new tab with it. `panes` is herdr's panes().
export function factoryJump(panes, mod = FACTORY_MOD) {
  const open = (Array.isArray(panes) ? panes : []).find((p) => p?.mod === mod && p.pane);
  return open ? { name: "pane.focus", args: { pane: open.pane } } : { name: "tab.new", args: { mod, name: "Factory" } };
}
