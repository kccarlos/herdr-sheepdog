// The task graph window (docs/dev/design/task-graph.md, herdr-app.md section 4;
// board HerdrAppGraphDark): the filter, Fit, the boxes and lines, and the bar of
// the highlighted task. What it draws is model/graph.js's; main.js holds the
// state, asks the daemon and runs Open task.

import * as kit from "gpui-kit";
import * as base from "gpui-base";
import { h_flex, v_flex } from "gpui-base";
import { buildGraph, fewTasks, FILTERS, highlight, layOut, METRICS, notice, fitScale } from "../model/graph.js";
import { button, dot, stopDrag } from "./widgets.js";

const PAD = 24;
const painter = () => globalThis.window;
// The graph needs PathBuilder and paint_path for its lines and ScrollHandle for its scroll area (herdr-app 0.1.21;
// 0.1.12 has no ScrollHandle). Read here, never imported by name: one missing import stops the whole mod.
export const canDraw = () => Boolean(kit.PathBuilder && base.ScrollHandle) && typeof painter()?.paint_path === "function";
export const scrollHandle = () => base.ScrollHandle.new();

// What the window shows for its data, filter, hold and size; `index` of a box is its place among the scroll area's children.
export function scene(d, filter, held, view, fit) {
  const graph = buildGraph(d.tasks, filter, d.asks, held);
  const lay = layOut(graph, Math.max(METRICS.w, (view?.width ?? 900) - 2 * PAD));
  const s = fit && view ? fitScale({ width: lay.width + 2 * PAD, height: lay.height + 2 * PAD }, view) : 1;
  const folds = graph.boxes.filter((b) => b.kind !== "task");
  return { graph, lay, s, folds, index: (id) => folds.length + graph.boxes.findIndex((b) => b.id === id) };
}

function paths(t, routes, hl, s) {
  const style = (r) => (!hl ? t.dim : hl.lines.has(r.from + ">" + r.to) ? t.foreground : t.border);
  const out = [];
  for (const color of [t.border, t.dim, t.foreground]) {
    const mine = routes.filter((r) => style(r) === color);
    if (!mine.length) continue;
    const line = kit.PathBuilder.stroke(1.25), head = kit.PathBuilder.fill(), tips = new Set();
    for (const r of mine) {
      const p = r.points.map(([x, y]) => [(x + PAD) * s, (y + PAD) * s]);
      line.move_to(...p[0]);
      // Between columns a curve; through a column it passes, straight. The last one stops at the arrowhead's base.
      for (let i = 1; i < p.length; i++) {
        const [[ax, ay], [bx, by]] = [p[i - 1], p[i]], ex = i === p.length - 1 ? bx - 7 : bx;
        if (i % 2) line.cubic_bezier_to(ex, by, (ax + bx) / 2, ay, (ax + bx) / 2, by);
        else line.line_to(ex, by);
      }
      const [x, y] = p[p.length - 1];
      // One arrowhead per end: two in one fill cancel out (even-odd) and look hollow.
      if (!tips.has(x + "," + y) && tips.add(x + "," + y)) head.move_to(x, y).line_to(x - 7, y - 4).line_to(x - 7, y + 4).close();
    }
    for (const b of [line, head]) out.push(painter().paint_path(b.build(), color).absolute().top(0).left(0).size_full());
  }
  return out;
}

function box(t, b, f, g) {
  const { x, y, w, h } = f.frame, s = f.s, fold = b.kind !== "task";
  const color = b.needsYou ? t.blocked : b.working ? t.ansi4 ?? t.working : b.kind === "doneFold" ? t.ansi2 ?? t.done : t.dim;
  const lit = g.held === b.id;
  const el = v_flex().id(`gbox-${b.id}`).absolute().left((x + PAD) * s).top((y + PAD) * s).w(w * s).h(h * s).px(10 * s).py(7 * s).gap(1 * s)
    .rounded(8 * s).bg(t.background).border(b.needsYou || lit ? 1.5 : 1).border_color(b.needsYou ? t.blocked : lit ? t.ansi4 ?? t.foreground : t.border)
    .when(b.dashed, (e) => e.border_dashed())
    .when(Boolean(g.hl) && !g.hl.boxes.has(b.id) && !b.needsYou, (e) => e.opacity(0.4))
    .cursor_pointer()
    .on_hover((on, cx) => on && g.onHover(b.id, cx))
    .on_mouse_down("left", stopDrag)
    .on_click((_e, cx) => { cx.stop_propagation(); g.onBox(b, cx); })
    .child(h_flex().gap(6 * s).items_center().child(dot(color, 7 * s))
      .child(kit.div().text_size(12 * s).font_semibold().text_color(t.foreground).child(fold ? b.word : b.id)));
  if (fold) return el.child(kit.div().text_size(11.5 * s).text_color(t.muted).child("folded; press to show"));
  return el.child(kit.div().text_size(12.5 * s).text_color(t.foreground).truncate().child(String(b.task.title || b.id)))
    .child(kit.div().text_size(11.5 * s).text_color(b.needsYou ? t.blocked : t.muted).truncate().child(b.word));
}

// `g`: { name, d (tasks, asks, rows by ref) or null, error, filter, held, fit, view, scroll, and the handlers }.
export function graphWindow(t, g) {
  const head = h_flex().w_full().px(16).h(48).gap(10).items_center().border_b(1).border_color(t.border)
    .child(kit.div().flex_1().min_w(0).truncate().text_size(14).font_semibold().text_color(t.foreground).child(`${g.name} graph`))
    .child(h_flex().p(2).rounded(8).bg(t.raised).children(FILTERS.map(([id, label]) =>
      kit.div().id(`filter-${id}`).px(12).h(24).flex().items_center().rounded(6).cursor_pointer().text_size(12).font_medium()
        .text_color(g.filter === id ? t.foreground : t.muted).when(g.filter === id, (e) => e.bg(t.background).shadow_sm())
        .on_mouse_down("left", stopDrag).on_click((_e, cx) => g.onFilter(id, cx)).child(label))))
    .child(kit.div().flex_1())
    .child(button(t, "graph-fit", g.fit ? "Full size" : "Fit", g.onFit))
    .child(button(t, "graph-close", "×", g.onClose));
  const say = (words, color = t.muted) => kit.div().px(16).py(8).text_size(12.5).text_color(color).child(words);
  const frame = v_flex().size_full().bg(t.background).child(head);
  if (!g.d) {
    if (!g.error) return frame.child(say(`Loading ${g.name}…`));
    return frame.child(say(`Can't load the ${g.name} graph. Check that Sheepdog is running, then try again.`, t.blocked)).child(h_flex().px(16).child(button(t, "graph-retry", "Try again", g.onRetry)));
  }
  const sc = scene(g.d, g.filter, g.held, g.view, g.fit);
  const words = [g.note, notice(g.d.tasks, sc.graph, Boolean(g.error))].filter(Boolean).join(" ");
  if (fewTasks(g.d.tasks)) return frame.child(say(words));
  const hl = highlight(sc.graph, g.held);
  const ctx = { ...g, hl };
  const area = kit.div().id("graph-scroll").relative().flex_1().min_h(0).overflow_scroll().track_scroll(g.scroll)
    .on_size_change((size, cx) => g.onSize(size, cx))
    .on_click((_e, cx) => g.onBackground(cx))
    // A fold has a doubled edge: a second card behind it.
    .children(sc.folds.map((b) => { const f = sc.lay.frames.get(b.id); return kit.div().absolute().left((f.x + PAD + 4) * sc.s).top((f.y + PAD + 4) * sc.s).w(f.w * sc.s).h(f.h * sc.s).rounded(8 * sc.s).bg(t.background).border(1).border_color(t.border); }))
    .children(sc.graph.boxes.map((b) => box(t, b, { frame: sc.lay.frames.get(b.id), s: sc.s }, ctx)))
    .child(kit.div().w((sc.lay.width + 2 * PAD) * sc.s).h((sc.lay.height + 2 * PAD) * sc.s))
    .children(paths(t, sc.lay.routes, hl, sc.s));
  const held = sc.graph.boxes.find((b) => b.id === g.held && b.kind === "task");
  const row = held && g.d.rows.get(held.id);
  const bar = held && h_flex().w(440).my(12).px(14).py(10).gap(12).items_center().rounded(10).bg(t.raised).border(1).border_color(t.border)
    .child(v_flex().flex_1().min_w(0)
      .child(h_flex().gap(6).child(kit.div().text_size(12).text_color(t.dim).child(held.id)).child(kit.div().truncate().text_size(13).font_semibold().text_color(t.foreground).child(String(held.task.title || held.id))))
      .child(kit.div().truncate().text_size(12).text_color(t.muted).child([held.word, row?.reason !== held.word ? row?.reason : null].filter(Boolean).join(" · "))))
    .child(row?.terminal ? button(t, "graph-open", "Open task", (_e, cx) => g.onOpen(row.terminal, cx), true) : kit.div().text_size(12).text_color(t.dim).child("No agent is working on it now."));
  return frame.when(Boolean(words), (e) => e.child(say(words, g.error ? t.blocked : t.muted))).child(area).when(Boolean(bar), (e) => e.child(h_flex().justify_center().child(bar)));
}
