// The task graph (docs/dev/design/task-graph.md): the phone's FactoryGraph.swift and FactoryGraphLayout.swift,
// ported; ios/Tests/Fixtures/factory-graph.json holds the cases both must draw the same. No herdr imports.

import { stageLabel } from "./factory.js";

export const FILTERS = [["notDone", "Not done"], ["working", "Working"], ["all", "All"]];
export const FILTER_KEY = "sheepdog.graphFilter";
// One value for all projects; anything else reads as Not done.
export const readFilter = (v) => (FILTERS.some(([f]) => f === v) ? v : "notDone");

const list = (v) => (Array.isArray(v) ? v : []);
const unique = (items) => [...new Set(items)];
const endedStep = (t) => {
  const s = list(t.steps).find((x) => x.state === "ended");
  return s ? String(s.name ?? "").trim() || "ended" : null;
};
const isDone = (t) => t.stage === "done";

// Section 2, for a task alone (the dropped and split rule needs the graph).
export function keeps(filter, task, hasAsk) {
  if (hasAsk || filter === "all") return true;
  if (isDone(task)) return false;
  return ["queued", "waiting_on_dep"].includes(task.stage) ? filter === "notDone" : true;
}

// `tasks`: the graph endpoint's; `asks`: refs of tasks with an open question;
// `held`: the highlighted ref (F8). Boxes: { id, kind (task, doneFold,
// notStartedFold), refs, word, needsYou, working, dashed, column (null: no line) }.
export function buildGraph(input, filter, asks = [], held = null) {
  const seen = new Set();
  const tasks = list(input).filter((t) => t?.ref).reverse().filter((t) => !seen.has(t.ref) && seen.add(t.ref)).reverse();
  const byRef = new Map(tasks.map((t) => [t.ref, t]));
  const layer = (ref) => (byRef.has(ref) ? Number(byRef.get(ref).layer) || 0 : Infinity);
  const asked = new Set(asks);
  const folding = filter !== "all";
  const awaited = new Set(tasks.filter((t) => !isDone(t)).flatMap((t) => list(t.after)));
  const kept = new Set(tasks.filter((t) => keeps(filter, t, asked.has(t.ref)) || (isDone(t) && awaited.has(t.ref) && ["dropped", "split"].includes(endedStep(t)))).map((t) => t.ref));
  const doneAway = () => tasks.filter((t) => isDone(t) && !kept.has(t.ref)).map((t) => t.ref);
  if (held && byRef.has(held) && doneAway().join("\n") !== held) kept.add(held);

  // F4 and F5: what each task waits for (only a lower layer, so no circle), and what waits for it.
  const before = new Map(), after = new Map();
  const push = (m, k, v) => (m.get(k) ?? m.set(k, []).get(k)).push(v);
  for (const t of tasks) {
    if (folding && isDone(t)) continue;
    for (const dep of unique(list(t.after))) if (layer(dep) < layer(t.ref)) { push(before, t.ref, dep); push(after, dep, t.ref); }
  }
  const reach = (order, next) => {
    const found = new Map();
    for (const t of order) {
      const refs = new Set();
      for (const n of next.get(t.ref) ?? []) { for (const r of found.get(n) ?? []) refs.add(r); if (kept.has(n)) refs.add(n); }
      found.set(t.ref, refs);
    }
    return found;
  };
  const byLayer = [...tasks].sort((a, b) => layer(a.ref) - layer(b.ref));
  const behind = reach(byLayer, before), ahead = reach([...byLayer].reverse(), after);

  // F1 to F3: the box of each task.
  const loneDone = doneAway().length === 1;
  const boxOf = new Map(), members = new Map(), kinds = new Map();
  for (const t of tasks) {
    const kind = kept.has(t.ref) || (isDone(t) && loneDone) ? "task" : isDone(t) ? "doneFold" : "notStartedFold";
    const id = kind === "task" ? t.ref : kind === "doneFold" ? "fold:done" : "fold:" + [behind, ahead].map((m) => [...m.get(t.ref)].sort().join(",")).join("|");
    boxOf.set(t.ref, id);
    kinds.set(id, kind);
    push(members, id, t);
  }

  // F4: one line between two boxes. F6: a line at a fold goes when others join its boxes the long way.
  const keyed = new Map();
  for (const t of tasks) for (const dep of before.get(t.ref) ?? []) {
    const line = { from: boxOf.get(dep), to: boxOf.get(t.ref) };
    if (line.from !== line.to) keyed.set(line.from + ">" + line.to, line);
  }
  const joined = [...keyed.values()];
  const next = new Map();
  for (const l of joined) push(next, l.from, l.to);
  const longWay = (line) => {
    const stack = (next.get(line.from) ?? []).filter((id) => id !== line.to), visited = new Set();
    while (stack.length) {
      const id = stack.pop();
      if (id === line.to) return true;
      if (!visited.has(id)) { visited.add(id); stack.push(...(next.get(id) ?? [])); }
    }
    return false;
  };
  const lines = joined.filter((l) => (kinds.get(l.from) === "task" && kinds.get(l.to) === "task") || !longWay(l));

  // A box sits one column after the last box it waits for.
  const column = new Map();
  for (const l of lines) { column.set(l.from, 0); column.set(l.to, 0); }
  for (let i = 0, moved = true; moved && i < members.size; i++) {
    moved = false;
    for (const l of lines) if (column.get(l.from) + 1 > column.get(l.to)) { column.set(l.to, column.get(l.from) + 1); moved = true; }
  }

  const boxes = [...members].map(([id, inside]) => {
    const kind = kinds.get(id), t = inside[0], task = kind === "task";
    return {
      id, kind, refs: inside.map((x) => x.ref), task: task ? t : null,
      word: task ? endedStep(t) ?? (stageLabel(t.stage) || "unknown") : kind === "doneFold" ? `${inside.length} done` : `${inside.length} not started`,
      needsYou: task && (asked.has(t.ref) || ["owner_gate", "owner_answer"].includes(t.stage)),
      working: task && ["working", "ci"].includes(t.stage),
      dashed: task && (endedStep(t) !== null || ["queued", "waiting_on_dep"].includes(t.stage)),
      column: column.has(id) ? column.get(id) : null,
    };
  });
  const shown = boxes.filter((b) => b.kind === "task").length;
  return {
    boxes, lines, shown, folded: tasks.length - shown,
    columns: column.size ? Math.max(...column.values()) + 1 : 0,
    message: !tasks.length || kept.size ? null : tasks.every(isDone) ? "Every task is done." : "Nothing is being worked on.",
  };
}

// Places the boxes and routes the lines (FactoryGraphLayout.swift). A node is a
// box or the place a long line takes in a column it passes, so no line runs
// through a box. Frames: { x, y, w, h }; a route's points go right.
export const METRICS = { w: 132, h: 78, gapX: 44, gapY: 14 };
export function layOut(graph, width, m = METRICS) {
  const stepX = m.w + m.gapX, stepY = m.h + m.gapY;
  const index = new Map(graph.boxes.map((b, i) => [b.id, i]));
  const columns = Array.from({ length: graph.columns }, () => []);
  const parents = graph.boxes.map(() => []), children = graph.boxes.map(() => []);
  graph.boxes.forEach((b, i) => b.column !== null && columns[b.column].push(i));
  const paths = graph.lines.map((l) => {
    const from = index.get(l.from), to = index.get(l.to), path = [from];
    for (let c = graph.boxes[from].column + 1; c < graph.boxes[to].column; c++) {
      path.push(parents.length);
      columns[c].push(parents.length);
      parents.push([]);
      children.push([]);
    }
    path.push(to);
    for (let i = 1; i < path.length; i++) { children[path[i - 1]].push(path[i]); parents[path[i]].push(path[i - 1]); }
    return path;
  });

  // Order: at the average place of what it waits for, then of what waits for it.
  const place = parents.map(() => 0), row = parents.map(() => 0);
  const average = (nodes, value) => nodes.reduce((a, n) => a + value[n], 0) / nodes.length;
  const number = (c) => columns[c].forEach((n, i) => (place[n] = i));
  const order = (c, near) => {
    const key = new Map(columns[c].map((n) => [n, near[n].length ? average(near[n], place) : place[n]]));
    columns[c].sort((a, b) => key.get(a) - key.get(b) || place[a] - place[b]);
    number(c);
  };
  columns.forEach((_, c) => number(c));
  const right = () => { for (let c = 1; c < columns.length; c++) order(c, parents); };
  for (let pass = 0; pass < 2; pass++) { right(); for (let c = columns.length - 2; c >= 0; c--) order(c, children); }
  right();

  // Rows: at or below what it waits for, then down towards what waits for it; empty rows close up.
  for (const col of columns) {
    let free = 0;
    for (const n of col) { row[n] = Math.max(free, parents[n].length ? Math.round(average(parents[n], row)) : 0); free = row[n] + 1; }
  }
  for (const col of columns.slice(0, -1).reverse()) {
    let limit = Infinity;
    for (const n of [...col].reverse()) {
      const wanted = children[n].length ? Math.round(average(children[n], row)) : row[n];
      row[n] = Math.max(row[n], Math.min(limit - 1, wanted));
      limit = row[n];
    }
  }
  const used = unique(columns.flat().map((n) => row[n])).sort((a, b) => a - b);
  const cell = (c, r) => ({ x: c * stepX, y: r * stepY, w: m.w, h: m.h });
  const cells = new Map();
  columns.forEach((col, c) => col.forEach((n) => cells.set(n, cell(c, used.indexOf(row[n])))));
  const loose = graph.boxes.map((b, i) => i).filter((i) => graph.boxes[i].column === null);
  const inOrder = [...loose.filter((i) => graph.boxes[i].kind === "task"), ...loose.filter((i) => graph.boxes[i].kind !== "task")];
  const perRow = Math.max(Math.floor(Math.min((width + m.gapX) / stepX, loose.length)), graph.columns, 1);
  inOrder.forEach((n, i) => cells.set(n, cell(i % perRow, used.length + Math.floor(i / perRow))));

  const frames = new Map(graph.boxes.map((b, i) => [b.id, cells.get(i)]));
  const routes = graph.lines.map((l, i) => ({ ...l, points: paths[i].flatMap((n) => { const f = cells.get(n); return [[f.x, f.y + f.h / 2], [f.x + f.w, f.y + f.h / 2]]; }).slice(1, -1) }));
  const all = [...frames.values()];
  return { frames, routes, width: Math.max(0, ...all.map((f) => f.x + f.w)), height: Math.max(0, ...all.map((f) => f.y + f.h)) };
}

// The box the window opens on: the first that needs you, else the first that works (top, then left).
export function openingBox(graph, frames) {
  const pick = graph.boxes.some((b) => b.needsYou) ? graph.boxes.filter((b) => b.needsYou) : graph.boxes.filter((b) => b.working);
  const at = (b) => frames.get(b.id);
  return pick.sort((a, b) => at(a).y - at(b).y || at(a).x - at(b).x)[0]?.id ?? null;
}

// What a highlighted box keeps strong: itself, its lines and the boxes at their other ends.
export function highlight(graph, id) {
  if (!id || !graph.boxes.some((b) => b.id === id)) return null;
  const near = graph.lines.filter((l) => l.from === id || l.to === id);
  return { boxes: new Set([id, ...near.flatMap((l) => [l.from, l.to])]), lines: new Set(near.map((l) => l.from + ">" + l.to)) };
}

// A click on a box: a fold moves the filter one step (F7), a task with a terminal opens it, any other task stays highlighted.
export const boxAction = (box, terminal) => (box.kind !== "task" ? { filter: box.kind === "doneFold" ? "all" : "notDone" } : terminal ? { open: terminal } : { hold: box.id });
export const fewTasks = (tasks) => new Set(list(tasks).map((t) => t?.ref)).size < 2;

// The words above the graph: stale, then too few tasks or F11.
export function notice(tasks, graph, stale) {
  return [stale ? "Can't reach Sheepdog. This graph may be out of date." : null, fewTasks(tasks) ? "Nothing to draw yet. The graph needs two tasks." : graph?.message].filter(Boolean).join(" ") || null;
}

// Fit: the scale at which everything is on screen, at most 1.
export const fitScale = (content, view) => (Math.min(content.width, content.height, view.width, view.height) > 0 ? Math.min(1, view.width / content.width, view.height / content.height) : 1);
