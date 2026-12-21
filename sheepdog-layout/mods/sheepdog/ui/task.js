// A task's page in the Factory tab (board FactoryTask, as on the phone) and the
// project's History window (board FactoryWebLog). What they say is
// model/task.js's; main.js holds the state and the actions.

import { div } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { button, stopDrag } from "./widgets.js";
import { overlayButton } from "./overlay-widgets.js";

const small = (t, words, color = t.muted) => div().text_size(12).text_color(color).child(words);
const card = (t, heading, body) => v_flex().w_full().p(12).gap(6).rounded(10).bg(t.background).border(1).border_color(t.border).child(small(t, heading, t.dim)).children(body);
const STEP = { done: "✓", now: "●", skipped: "–", ended: "×" };

// The log's rows (model/task.js logView): day headings, then time, mark, who, task, what and why.
export function logRows(t, v, onRoutine) {
  const error = v.error ? [small(t, v.error, t.blocked)] : [];
  if (v.empty) return [...error, small(t, v.empty), ...(v.showRoutine ? [h_flex().child(button(t, "log-show", "Show them", onRoutine))] : [])];
  return [...error, ...v.rows.map((r) => r.day
    ? div().pt(6).text_size(12).font_semibold().text_color(t.foreground).child(r.day)
    : h_flex().gap(8).items_start().text_size(12)
      .child(div().w(38).flex_none().text_color(t.dim).child(r.time))
      .when(Boolean(r.mark), (e) => e.child(div().flex_none().px(5).rounded(4).bg(t.raised).text_color(r.mark === "merged" || r.mark === "you" ? t.muted : t.blocked).child(r.mark)))
      // The web's line: who muted, the decision bold, why muted under it (wrapped, never cut); a routine check all muted.
      .child(v_flex().flex_1().min_w(0)
        // The decision takes the rest of the line and wraps in it, as the why does, instead of running off the edge (trial 2, finding 10).
        .child(h_flex().items_start().gap_x(6).children([[r.by], [r.task], [r.decision, true]].filter(([s]) => s).map(([s, b]) => div().text_color(r.decision && b ? t.foreground : t.muted).when(Boolean(b), (e) => e.flex_1().min_w(0).font_semibold()).when(!b, (e) => e.flex_none()).child(s))))
        .when(Boolean(r.why), (e) => e.child(div().w_full().text_color(r.decision ? t.muted : t.dim).child(r.why))))),
    ...(v.more ? [small(t, v.more, t.dim)] : [])];
}

// `f`: { page (taskPage), log (logView or null while loading), onBack, onShow (null without a terminal) }.
export function taskView(t, f) {
  const p = f.page;
  const chips = [p.stage, p.after, p.rounds].filter(Boolean).join(" · ");
  return v_flex().gap(8)
    .child(h_flex().gap(8).items_center()
      .child(div().id("task-back").cursor_pointer().text_size(14).text_color(t.dim).on_mouse_down("left", stopDrag).on_click(f.onBack).child("‹"))
      .child(div().text_size(12).text_color(t.dim).child(p.ref))
      .child(div().flex_1().min_w(0).text_size(15).font_semibold().text_color(t.foreground).child(p.title)))
    .child(small(t, chips))
    .when(Boolean(p.run), (el) => el.child(small(t, p.run)))
    .when(Boolean(f.onShow), (el) => el.child(h_flex().child(button(t, "task-show", "Show the worker", f.onShow))))
    .child(card(t, "Steps", p.steps.length ? p.steps.map((s) => h_flex().gap(8).items_start().text_size(12.5)
      .child(div().w(12).flex_none().text_color(s.state === "now" ? t.working : t.dim).child(STEP[s.state] ?? "○"))
      .child(v_flex().flex_1().min_w(0)
        .child(h_flex().gap(6).child(div().text_color(t.foreground).when(s.state === "now", (e) => e.font_semibold()).child(s.name)).child(small(t, s.word, t.dim)))
        .when(Boolean(s.text), (e) => e.child(small(t, s.text))))) : [small(t, "No steps recorded yet.")]))
    .when(Boolean(p.last), (el) => el.child(card(t, "Last decision", [div().text_size(12.5).font_semibold().text_color(t.foreground).child(`${p.last.actor}: ${p.last.decision}`), ...(p.last.when ? [small(t, p.last.when, t.dim)] : []), ...(p.last.why ? [small(t, p.last.why, t.foreground)] : [])])))
    .when(Boolean(p.brief), (el) => el.child(card(t, "Brief", [div().text_size(12.5).text_color(t.foreground).child(p.brief)])))
    .child(card(t, "Log for this task", f.log ? logRows(t, f.log) : [small(t, "Loading the log…", t.dim)]));
}

// `h`: { name, view (logView or null while loading), observations, onRoutine, onClose }. Close or Escape closes it (trial 2, finding 9: a mouse needs a button).
export function historyWindow(t, h) {
  const head = h_flex().w_full().px(16).h(48).gap(10).items_center().border_b(1).border_color(t.border)
    .child(div().flex_1().min_w(0).truncate().text_size(14).font_semibold().text_color(t.foreground).child(`${h.name} history`))
    .child(button(t, "log-routine", h.observations ? "Hide routine checks" : "Show routine checks", h.onRoutine))
    .child(overlayButton(t, "log-close", "Close", h.onClose));
  return v_flex().size_full().bg(t.background).child(head)
    .child(v_flex().id("log-scroll").flex_1().min_h(0).px(16).py(8).gap(4).overflow_y_scroll()
      .children(h.view ? logRows(t, h.view, h.onRoutine) : [small(t, `Loading the ${h.name} log…`, t.dim)]));
}
