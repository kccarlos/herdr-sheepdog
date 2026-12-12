// A factory project's settings, for the project settings window: the phone's
// FactorySettingsView words and places (ios/Sources/SheepdogKit/Factory.swift),
// what may be proposed, and what a closed card did. The panel only proposes:
// the engine opens a "Save … ?" card and only the owner's answer saves
// (docs/dev/design/herdr-app.md, section 5). Pure, so node tests it.

import { ANSWER_APP_VERSION } from "./host-app.js";

export const EFFORTS = ["low", "medium", "high"];
// The reason the engine logs with a proposal made here.
export const WHY = "asked from the Sheepdog panel in herdr-app";

const isModels = (r) => Array.isArray(r?.clis) && r.clis.length > 0;
const isChoice = (r) => !isModels(r) && Array.isArray(r?.allowed) && r.allowed.length > 0;
const isNumber = (r) => !isModels(r) && !isChoice(r) && Number.isFinite(r?.max) && Number.isFinite(r?.min) && r.max >= r.min && (r.min !== 0 || r.max !== 0);
export const kindOf = (r) => (isModels(r) ? "models" : isChoice(r) ? "choice" : isNumber(r) ? "number" : "text");
const text = (v) => (typeof v === "string" ? v.trim() : "");

// "cli/model/effort,…", as the phone and the engine read it.
export function parseCandidates(raw) {
  return String(raw || "").split(",").map((p) => p.trim()).filter(Boolean).flatMap((p) => {
    const i = p.indexOf("/"), j = p.lastIndexOf("/");
    return i > 0 && j > i ? [{ cli: p.slice(0, i).trim(), model: p.slice(i + 1, j).trim(), effort: p.slice(j + 1).trim() }] : [];
  });
}
export const formatCandidates = (list) => list.map((c) => `${c.cli}/${c.model.trim()}/${c.effort}`).join(",");
const shown = (list, sep) => list.map((c) => `${c.cli} · ${c.model} · ${c.effort}`).join(sep);

// "1 minute", "5 minutes": the unit the daemon reads back.
export function withUnit(r, n) {
  const unit = text(r.unit);
  if (!isNumber(r) || !unit) return n;
  return `${n} ${n === "1" && unit.endsWith("s") ? unit.slice(0, -1) : unit}`;
}
export const display = (r, v) => (isModels(r) ? shown(parseCandidates(v), ", ") : text(v)) || "not set";
const changed = (r) => r.value !== r.default && !r.problem;

export function metaLine(r) {
  if (isModels(r)) return `default ${shown(parseCandidates(r.default), " then ") || "not set"}`;
  if (isNumber(r)) return `default ${display(r, r.default)} · allowed ${r.min}–${r.max}`;
  if (isChoice(r)) return `default ${display(r, r.default)} · allowed ${r.allowed.map((a) => a || "not set").join(", ")}`;
  return `default ${display(r, r.default)}`;
}
export const changedLine = (r) => (changed(r) ? `Changed. Default ${withUnit(r, display(r, r.default))}.` : "");
export const rangeLine = (r) => (isNumber(r) ? `From ${r.min} to ${withUnit(r, String(r.max))}` : "");
export function storedProblem(r) {
  if (!text(r.problem)) return "";
  return `${isNumber(r) ? `The stored value ${text(r.value) || "not set"} is not allowed (allowed ${r.min}–${r.max})` : text(r.problem)}. Change it before the next start.`;
}
const keptNotice = (r, was) => `Kept at ${isModels(r) ? shown(parseCandidates(was), " then ") || "not set" : text(was) || "not set"}. Nothing changed.`;
const savedNotice = (r) => (isModels(r) ? "Saved. The next agent started for this role uses it. Running agents keep their model." : "Saved. The engine uses it from now on.");

// Where each row shows (FactorySettingsLayout). The panel ships inside the
// daemon it talks to, so every row has its help and group.
export function layout(rows) {
  const main = [], more = [], engine = [];
  const add = (list, title, r) => (list.find((s) => s.title === title) ?? (list.push({ title, rows: [] }), list.at(-1))).rows.push(r);
  for (const r of rows) {
    const g = r.group ?? "";
    if (g === "main") main.push(r);
    else if (g === "" || g === "Engine") add(engine, null, r);
    else if (g.startsWith("Engine: ")) add(engine, g.slice(8), r);
    else add(more, g, r);
  }
  const count = (l) => l.reduce((n, s) => n + s.rows.length, 0);
  return { numbers: main.filter((r) => !isModels(r)), models: main.filter(isModels), more, engine, engineTitle: `Engine (${count(engine)})` };
}

export const openAsk = (asks, project, name) => (asks || []).find((a) => a.status === "open" && a.project === project && a.set?.name === name) ?? null;

// One row as the window draws it. The value is always the stored one; an open
// card's value is only "proposed".
export function rowView(r, { ask = null, draft, note = "", error = "" } = {}) {
  const value = draft ?? r.value;
  return {
    kind: kindOf(r),
    value: withUnit(r, display(r, r.value)),
    draft: value,
    shownDraft: withUnit(r, display(r, value)),
    proposed: ask ? withUnit(r, display(r, ask.set.value)) : "",
    locked: Boolean(ask),
    dirty: !ask && draft !== undefined && draft !== r.value,
    meta: metaLine(r),
    changed: changedLine(r),
    range: rangeLine(r),
    note: ask ? "" : error || note || storedProblem(r),
    bad: Boolean(!ask && (error || (!note && r.problem))),
  };
}

// The candidate editor's list after one press: select, cli, model, effort,
// up (move line i up), remove, add, reset (the default list).
export function editModels(ed, op, r) {
  const list = ed.list.map((c) => ({ ...c }));
  let sel = Math.max(0, Math.min(ed.sel, list.length - 1));
  const c = list[sel];
  if (op.sel !== undefined) sel = op.sel;
  else if (op.cli && c) c.cli = op.cli;
  else if (op.model !== undefined && c) c.model = op.model;
  else if (op.effort && c) c.effort = op.effort;
  else if (op.up) [list[op.up - 1], list[op.up], sel] = [list[op.up], list[op.up - 1], op.up - 1];
  else if (op.remove !== undefined) (list.splice(op.remove, 1), (sel = Math.max(0, Math.min(sel, list.length - 1))));
  else if (op.add) (list.push({ cli: r.clis[0], model: "", effort: "medium" }), (sel = list.length - 1));
  else if (op.reset) (list.splice(0, list.length, ...parseCandidates(r.default)), (sel = 0));
  return { ...ed, list, sel };
}

// "" when `value` may be proposed; else what to fix, in words. Models take the
// editor's list. The engine checks again (it knows which CLIs are signed in).
export function checkValue(r, value) {
  if (isNumber(r)) return /^-?\d+$/.test(String(value).trim()) && +value >= r.min && +value <= r.max ? "" : `${rangeLine(r)}.`;
  if (isChoice(r)) return r.allowed.includes(value) ? "" : `Choose one of: ${r.allowed.map((a) => a || "not set").join(", ")}.`;
  if (!isModels(r)) return "";
  if (!value.length) return "List at least one model.";
  for (const c of value) {
    if (!r.clis.includes(c.cli)) return `${r.label} cannot use ${c.cli}.`;
    if (!c.model.trim()) return "Type a model name.";
    if (c.model.includes(",")) return "A model name cannot hold a comma.";
    if (/\s/.test(c.model.trim())) return "A model name cannot hold spaces.";
    if (!EFFORTS.includes(c.effort)) return "The effort is low, medium or high.";
  }
  return "";
}

// One read: the open cards first, then the rows, so rows read after a card
// is seen gone say whether its value was saved. A card open in `prev` and gone
// now leaves a note on its row.
export async function readProject(http, project, prev) {
  const { asks = [] } = await http.factoryAsks();
  const { rows = [] } = await http.projectSettings(project);
  const notes = {};
  for (const a of prev?.asks ?? []) {
    const r = rows.find((x) => x.name === a.set?.name);
    if (!r || a.project !== project || openAsk(asks, project, r.name)) continue;
    notes[r.name] = r.value === a.set.value ? savedNotice(r) : keptNotice(r, a.set.was);
  }
  return { rows, asks: asks.filter((a) => a.status === "open" && a.project === project), notes };
}

// A refusal in the engine's words, with its fix; "already on a card" is no error.
export function refusalWords(e) {
  if (e?.code === "unchanged" && /on a card/.test(e.message)) return "";
  const fix = text(e?.fix);
  return `Not changed: ${e?.message || "Sheepdog did not answer."}${fix ? ` Fix: ${fix}` : ""}`;
}

// Proposes `value` for row `r` of window state `ps`. The typed value goes
// only when the engine took it (its card is open); a refusal keeps it.
export async function proposeRow(http, ps, r, value) {
  try {
    await http.proposeSetting(ps.id, r.name, value, WHY);
    delete ps.drafts[r.name];
    if (ps.editor?.name === r.name) ps.editor = null;
    return true;
  } catch (e) {
    ps.errors = { ...ps.errors, [r.name]: refusalWords(e) };
    return false;
  }
}

// Under an open card: where it is answered. `mode` is answersInApp's; with no
// paired device and no voice key nothing can answer it yet.
export const WAITING = "Waiting for your answer. The same question is under questions for you, on your phone and by voice.";
// Before Change: what will confirm it. Only the owner's proof answers a
// setting card (internal/factory/asks.go answerAskLocked): a paired device
// (Sheepdog.app, a phone, /factory in a paired browser) or live voice; never
// this panel or the coordinator.
// "a paired phone": the line can show while none is paired (devices not read yet, or a voice key only).
const ELSEWHERE = "on a paired phone, by voice, or at /factory in a paired browser";
// `mode` "update": this Mac has a Sheepdog.app too old to answer, so it is named.
export function confirmLine(where, mode = null) {
  if (where === "app") return `Change opens a Save question. Answer… in Sheepdog.app confirms it, or confirm it ${ELSEWHERE}.`;
  if (where === "none") return `Change opens a Save question. Nothing can confirm it yet: Pair a phone or add a voice key${mode === "update" ? `, or get Sheepdog.app ${ANSWER_APP_VERSION} or newer` : ""}. Until then the old value stays.`;
  return `Change opens a Save question. Confirm it ${ELSEWHERE}.`;
}
export function answerWhere(mode, { devices, setup } = {}) {
  if (mode === "answer") return "app";
  // Unknown (a read failed) keeps the usual words; a voice that is off has no key.
  if (!Array.isArray(devices) || !setup) return "elsewhere";
  return devices.length === 0 && setup.keys?.[setup.voice?.provider] !== true ? "none" : "elsewhere";
}
