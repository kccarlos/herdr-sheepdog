import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { boxAction, buildGraph, fitScale, highlight, layOut, notice, openingBox, readFilter } from "./graph.js";

// The cases the phone runs too (ios/Tests/SheepdogKitTests/FactoryGraphFixtureTests.swift).
const fixture = JSON.parse(readFileSync(new URL("../../../ios/Tests/Fixtures/factory-graph.json", import.meta.url), "utf8"));

// Daemon tasks from a case's specs, as GraphFixtures.tasks on the phone: layer is
// the longest path to a root over the dependencies that exist, unless given.
function tasks(specs) {
  const first = new Map();
  for (const s of specs) if (!first.has(s.ref)) first.set(s.ref, s);
  const memo = new Map();
  const layer = (ref, seen) => {
    if (memo.has(ref)) return memo.get(ref);
    const s = first.get(ref);
    if (!s || seen.has(ref)) return 0;
    const deps = (s.after ?? []).filter((d) => first.has(d) && !seen.has(d) && d !== ref);
    const l = s.layer ?? Math.max(-1, ...deps.map((d) => layer(d, new Set([...seen, ref])))) + 1;
    memo.set(ref, l);
    return l;
  };
  return specs.map((s) => ({
    ref: s.ref, title: s.title ?? `Title of ${s.ref}`, stage: s.stage, after: s.after ?? [], layer: s.layer ?? layer(s.ref, new Set()),
    steps: s.ended ? [{ name: s.ended, state: "ended" }] : [],
  }));
}
const name = (l) => `${l.from}>${l.to}`;

for (const c of fixture.cases) {
  test(`shared case: ${c.name}`, () => {
    const g = buildGraph(tasks(c.tasks), c.filter, c.asks ?? [], c.held ?? null);
    const e = c.expect;
    const box = (id) => g.boxes.find((b) => b.id === id);
    if (e.ids) assert.deepEqual(g.boxes.map((b) => b.id), e.ids);
    if (e.lines) assert.deepEqual(g.lines.map(name).sort(), [...e.lines].sort());
    for (const l of e.has_lines ?? []) assert.ok(g.lines.map(name).includes(l), l);
    for (const [id, refs] of Object.entries(e.folds ?? {})) assert.deepEqual(box(id)?.refs, refs, id);
    for (const [id, want] of Object.entries(e.boxes ?? {})) {
      const b = box(id);
      assert.ok(b, `no box ${id}`);
      for (const [k, v] of Object.entries(want)) assert.equal(b[k], v, `${id}.${k}`);
    }
    if ("message" in e) assert.equal(g.message, { everyTaskDone: "Every task is done.", nothingWorking: "Nothing is being worked on." }[e.message] ?? null);
    if ("shown" in e) assert.equal(g.shown, e.shown);
    if ("folded" in e) assert.equal(g.folded, e.folded);
    if ("columns" in e) assert.equal(g.columns, e.columns);
    const l = layOut(g, c.width ?? 1000);
    for (const [id, [col, row]] of Object.entries(e.cells ?? {})) assert.deepEqual([l.frames.get(id).x / 176, l.frames.get(id).y / 92], [col, row], id);
    for (const [line, n] of Object.entries(e.points ?? {})) assert.equal(l.routes.find((r) => name(r) === line)?.points.length, n, line);
  });
}

// Random graphs with every awkward input (missing and repeated refs, unknown
// stages, dropped, split, closed, asks on done tasks, a held ref that may not
// exist): no task lost or doubled, no circle, no line through a box. Catches a
// port that draws the shared cases right and breaks on a real project.
function random(seed) {
  let s = seed * 2654435761 + 1;
  const rnd = (n) => ((s = (s * 1103515245 + 12345) % 2147483648) % n);
  const stages = ["done", "done", "working", "queued", "waiting_on_dep", "ci", "owner_gate", "owner_answer", "blocked_or_failed", "mystery"];
  const n = 1 + rnd(30);
  const specs = Array.from({ length: n }, (_, i) => {
    const spec = { ref: `T${i}`, stage: stages[rnd(stages.length)], after: [] };
    if (spec.stage === "done" && rnd(10) < 3) spec.ended = ["dropped", "split", "closed"][rnd(3)];
    for (let j = 0; j < i; j++) if (rnd(100) < 15) spec.after.push(`T${j}`);
    if (spec.after.length && rnd(10) === 0) spec.after.push(spec.after[0]);
    if (rnd(100) < 8) spec.after.push(`GONE${i}`);
    return spec;
  });
  return { specs, asks: specs.filter(() => rnd(10) === 0).map((x) => x.ref), held: [null, `T${rnd(n)}`, "NOPE"][rnd(3)] };
}
const crosses = ([ax, ay], [bx, by], f) => {
  // Liang-Barsky against the box shrunk by half a point: touching an edge is fine.
  const r = { x0: f.x + 0.5, y0: f.y + 0.5, x1: f.x + f.w - 0.5, y1: f.y + f.h - 0.5 };
  let t0 = 0, t1 = 1;
  for (const [p, q] of [[-(bx - ax), ax - r.x0], [bx - ax, r.x1 - ax], [-(by - ay), ay - r.y0], [by - ay, r.y1 - ay]]) {
    if (p === 0) { if (q < 0) return false; continue; }
    const t = q / p;
    if (p < 0) { if (t > t1) return false; t0 = Math.max(t0, t); } else { if (t < t0) return false; t1 = Math.min(t1, t); }
  }
  return t0 < t1;
};

test("random graphs keep every task, make no circle and draw no line through a box", () => {
  let routes = 0;
  for (let seed = 0; seed < 300; seed++) {
    const { specs, asks, held } = random(seed);
    const ts = tasks(specs);
    for (const f of ["notDone", "working", "all"]) {
      const why = `seed ${seed} ${f}`;
      const g = buildGraph(ts, f, asks, held);
      assert.deepEqual(g.boxes.flatMap((b) => b.refs).sort(), ts.map((t) => t.ref).sort(), why);
      assert.equal(g.shown + g.folded, ts.length, why);
      for (const t of ts) if (["owner_gate", "owner_answer"].includes(t.stage) || asks.includes(t.ref)) assert.ok(g.boxes.find((b) => b.id === t.ref)?.needsYou, `needs you ${t.ref} ${why}`);
      const col = new Map(g.boxes.map((b) => [b.id, b.column]));
      for (const l of g.lines) assert.ok(col.get(l.from) < col.get(l.to), `circle or back line ${name(l)} ${why}`);
      const lay = layOut(g, 700);
      routes += lay.routes.length;
      for (const r of lay.routes) {
        for (let i = 1; i < r.points.length; i++) {
          for (const [id, frame] of lay.frames) assert.ok(!crosses(r.points[i - 1], r.points[i], frame), `${name(r)} runs through ${id} ${why}`);
        }
      }
    }
  }
  assert.ok(routes > 100);
});

test("the window's small rules", () => {
  assert.equal(readFilter("working"), "working");
  for (const bad of [undefined, null, "", "bogus", 3]) assert.equal(readFilter(bad), "notDone");
  const g = buildGraph(tasks(fixture.cases[0].tasks), "notDone", ["T6"]);
  // A click: F7 moves the filter one step; a task opens its terminal, or with none stays highlighted.
  assert.deepEqual(boxAction(g.boxes[0], "p1"), { filter: "all" });
  assert.deepEqual(boxAction({ kind: "notStartedFold" }, null), { filter: "notDone" });
  assert.deepEqual(boxAction({ kind: "task", id: "T5" }, "p1"), { open: "p1" });
  assert.deepEqual(boxAction({ kind: "task", id: "T5" }, undefined), { hold: "T5" });
  assert.equal(openingBox(g, layOut(g, 800).frames), "T6");
  assert.deepEqual([...highlight(g, "T5").boxes].sort(), ["T5", "T7", "fold:done"]);
  assert.equal(highlight(g, "GONE"), null);
  assert.equal(notice([{ ref: "A" }], null, true), "Can't reach Sheepdog. This graph may be out of date. Nothing to draw yet. The graph needs two tasks.");
  assert.equal(fitScale({ width: 2000, height: 500 }, { width: 1000, height: 1000 }), 0.5);
  assert.equal(fitScale({ width: 100, height: 100 }, { width: 1000, height: 1000 }), 1);
});
