// The Factory tab (dev/design/0018-herdr-app.md, section 4; boards
// HerdrAppProject and HerdrAppStates): the projects, then one project's board.
// What it says is model/factory.js's; main.js holds the state and the actions.

import { div } from "gpui-kit";
import { h_flex, Textarea, v_flex } from "gpui-base";
import { actions, barNote, countsLine, statusLine } from "../model/factory.js";
import { button, command, dot, stopDrag } from "./widgets.js";
import { taskView } from "./task.js";
import { needsLine, newProjectCard } from "./welcome.js";

// The board's dots: amber when the project needs you, blue running, gray stopped, green finished.
const dotColor = (t, item) => (statusLine(item).amber ? t.blocked : { running: t.ansi4 ?? t.working, finished: t.done }[item.head.state] ?? t.dim);
const small = (t, words, color = t.muted) => div().text_size(12).text_color(color).child(words);
const clip = (s, n) => (s.length > n ? s.slice(0, n - 1) + "…" : s);

// Conversation | Factory, under the header.
// `jumps`: Factory opens the software factory mod's tab (model/factory.js factoryJump).
export function tabs(t, tab, onTab, jumps = false) {
  const one = (id, label) =>
    div().id(`tab-${id}`).flex_1().h(24).flex().items_center().justify_center().rounded(6).cursor_pointer().text_size(12).font_medium()
      .text_color(tab === id ? t.foreground : t.muted)
      .when(tab === id, (el) => el.bg(t.background).shadow_sm())
      .on_mouse_down("left", stopDrag)
      .on_click((_e, cx) => onTab(id, cx))
      .child(label);
  return h_flex().mx(12).my(8).p(2).rounded(8).bg(t.raised).child(one("conversation", "Conversation")).child(one("factory", jumps ? "Factory ↗" : "Factory"));
}

function projectCard(t, item, onOpen) {
  const line = statusLine(item);
  return v_flex().id(`project-${item.id}`).w_full().p(12).gap(4).rounded(10).bg(t.background).border(1).border_color(t.border).cursor_pointer().hover((s) => s.bg(t.hover))
    .on_mouse_down("left", stopDrag)
    .on_click((_e, cx) => onOpen(item.id, cx))
    .child(h_flex().gap(8).items_center()
      .child(dot(dotColor(t, item)))
      .child(div().flex_1().min_w(0).truncate().text_size(13).font_semibold().text_color(t.foreground).child(item.name))
      .child(small(t, item.head.state || "unknown", t.dim)))
    .child(small(t, line.text, line.amber ? t.blocked : t.muted))
    .when(Boolean(line.fix), (el) => el.child(small(t, line.fix)))
    .when(line.amber, (el) => el.child(small(t, countsLine(item))))
    .when(Boolean(item.head.goal), (el) => el.child(div().truncate().text_size(12).text_color(t.dim).child(item.head.goal)));
}

// `setup`: Welcome's new-project facts and actions (ui/welcome.js), or null.
function projectList(t, items, setup) {
  if (!items.length) {
    // Boards HerdrAppNewProject and HerdrAppStates: the agent setting it up and what comes next.
    const next = ["The project shows up here.", "Press it. Its coordinator takes over and says what it understood.", "It asks to start. Nothing is built before that."];
    const active = Boolean(setup?.settingUp) && !setup.settingUp.ended;
    return v_flex().gap(8)
      .child(div().text_size(14).font_semibold().text_color(t.foreground).child(setup ? "New project" : "No factory projects yet"))
      .when(!active, (el) => el.child(small(t, "A factory project plans, writes, reviews and merges work toward one goal in a folder.")).when(!setup, (e) => e.child(needsLine(t, null))))
      .when(Boolean(setup), (el) => el.child(newProjectCard(t, setup)))
      .when(active, (el) => el.child(small(t, "What happens next", t.dim)).children(next.map((s, i) => small(t, `${i + 1}  ${s}`))))
      .when(!active, (el) => el
        .child(small(t, setup ? "Or run this in the project's folder:" : "To start one, run this in the project's folder:"))
        .child(command(t, 'sheepdog factory start . --goal "What you want built"'))
        .child(small(t, "It shows up here by itself.", t.dim)));
  }
  return v_flex().gap(8)
    .child(h_flex().items_center()
      .child(div().flex_1().text_size(14).font_semibold().text_color(t.foreground).child("Projects"))
      .when(Boolean(setup?.choice) && !setup?.settingUp, (el) => el.child(button(t, "new-project", "New project", setup.onSetUp))))
    .when(Boolean(setup?.settingUp || setup?.note), (el) => el.child(newProjectCard(t, setup)))
    .children(items.map((item) => projectCard(t, item, items.onOpen)));
}

function taskRows(t, rows, onTask) {
  return rows.map((r) =>
    v_flex().id(`task-${r.ref}`).px(12).py(4)
      .cursor_pointer().hover((s) => s.bg(t.hover)).on_mouse_down("left", stopDrag).on_click((_e, cx) => onTask(r, cx))
      .child(h_flex().gap(6).child(div().text_size(11.5).text_color(t.dim).child(r.ref)).child(div().flex_1().min_w(0).truncate().text_size(12.5).text_color(t.foreground).child(r.title)))
      .child(div().text_size(11.5).text_color(t.muted).child(r.reason)));
}

function tasks(t, f) {
  const { data } = f;
  if (data.phase === "loading") return small(t, `Loading ${f.item.name}…`, t.dim);
  const stale = data.error && data.board ? small(t, `Can't load ${f.item.name}. Trying again. ${data.error}`, t.blocked) : null;
  if (data.phase === "error") return v_flex().gap(6).child(small(t, `Can't load ${f.item.name}. ${data.error}`, t.blocked)).child(h_flex().child(button(t, "board-retry", "Try again", f.onRetry)));
  const b = data.board;
  if (!b.groups.length && !b.notStarted.length && !b.done.length) {
    return v_flex().gap(2).child(small(t, "no tasks yet", t.foreground)).child(small(t, f.item.head.state === "running" ? (String(f.item.head.goal ?? "").startsWith("Plan title, written by an assistant: ") ? "The coordinator plans from your plan. You do not need to say start." : "The coordinator plans when you say start.") : "The coordinator has not planned this project yet."));
  }
  const head = (id, label, n, color, fold) =>
    h_flex().id(`group-${id.replace(" ", "-")}`).px(12).pt(8).gap(6).text_size(11.5)
      .when(Boolean(fold), (el) => el.cursor_pointer().on_mouse_down("left", stopDrag).on_click((_e, cx) => f.onFold(id, cx)))
      .when(Boolean(fold), (el) => el.child(div().text_color(t.dim).child(fold === "open" ? "⌄" : "›")))
      .child(div().font_semibold().text_color(color).child(label)).child(div().text_color(t.dim).child(String(n)));
  const parts = b.groups.flatMap((g) => [head(g.stage, g.label, g.rows.length, g.amber ? t.blocked : t.muted), ...taskRows(t, g.rows, f.onTask)]);
  for (const [id, rows] of [["not started", b.notStarted], ["done", b.done]]) {
    if (!rows.length) continue;
    const open = f.folds[id] ?? (id === "not started" && !b.groups.length);
    parts.push(head(id, id, rows.length, t.muted, open ? "open" : "shut"), ...(open ? taskRows(t, rows, f.onTask) : []));
  }
  const card = v_flex().w_full().pb(8).rounded(10).bg(t.background).border(1).border_color(t.border).children(parts);
  return stale ? v_flex().gap(6).child(stale).child(card) : card;
}

// One project: its state, the one line, the goal, what can be done, the tasks.
function projectBoard(t, f) {
  const { item } = f;
  const state = item.head.state;
  const line = statusLine(item);
  // A finished project's coordinator can still run: its head keeps the pane.
  const live = Boolean(item.head.coordinator_pane) || Boolean(f.data.board?.live);
  const note = barNote(item, live);
  const can = actions(item, live);
  const buttons = h_flex().gap(6).flex_wrap()
    .when(Boolean(f.onGraph), (el) => el.child(button(t, "graph", "Graph", f.onGraph)))
    .child(button(t, "project-settings", "Project settings", f.onSettings))
    .child(button(t, "history", "History", f.onHistory))
    .when(Boolean(item.pane), (el) => el.child(button(t, "show-coordinator", "Show the coordinator", f.onShow)))
    .when(can.resume, (el) => el.child(button(t, "resume", f.busy === "resume" ? "Resuming…" : "Resume", f.onResume, true)))
    .when(can.goal, (el) => el.child(button(t, "new-goal", f.busy === "goal" ? "Starting…" : state === "finished" ? "Reopen with a new goal" : "New goal", f.onGoal)))
    .when(can.stop, (el) => el.child(button(t, "stop", f.busy === "stop" ? "Stopping…" : "Stop", f.onStop)));
  const confirm = v_flex().gap(6).p(10).rounded(8).border(1).border_color(t.border)
    .child(div().text_size(12.5).font_semibold().text_color(t.foreground).child("Stop this project?"))
    .child(small(t, state === "finished" ? "Its last running agent ends now. The project stays finished." : "Its running agents end now. Resume goes on with the same goal."))
    .child(h_flex().gap(6).child(button(t, "stop-keep", "Keep it running", f.onCancel)).child(button(t, "stop-confirm", "Stop the project", f.onStopConfirmed, true)));
  const goalForm = v_flex().gap(6)
    .child(div().px(10).py(6).rounded(8).bg(t.background).border(1).border_color(t.border).text_size(12.5).on_mouse_down("left", stopDrag).child(Textarea.new(f.goalState).w_full()))
    .child(small(t, "The folder and the settings stay as they are. Starting runs agents on your model accounts.", t.dim))
    .child(h_flex().gap(6).child(button(t, "goal-cancel", "Cancel", f.onCancel)).child(button(t, "goal-submit", state === "stopped" ? "Start with this goal" : state === "finished" ? "Reopen with this goal" : "Give it this goal", f.onGoalSubmit, true)));
  return v_flex().gap(8)
    .child(h_flex().gap(8).items_center()
      .when(Boolean(f.onBack), (el) => el.child(div().id("board-back").cursor_pointer().text_size(14).text_color(t.dim).on_mouse_down("left", stopDrag).on_click(f.onBack).child("‹")))
      .child(div().text_size(16).font_semibold().text_color(t.foreground).child(item.name))
      .child(h_flex().gap(5).px(8).h(20).items_center().rounded(10).bg(t.raised).child(dot(dotColor(t, item), 6)).child(div().text_size(11).text_color(t.muted).child(state || "unknown"))))
    .when(Boolean(note), (el) => el.child(small(t, note)))
    .child(small(t, line.text, line.amber ? t.blocked : t.muted))
    .when(Boolean(line.fix), (el) => el.child(small(t, line.fix)))
    .when(line.amber, (el) => el.child(small(t, countsLine(item))))
    .when(Boolean(item.head.goal), (el) => el.child(div().text_size(12.5).text_color(t.foreground).child(clip(item.head.goal, 180))))
    .when(!item.head.folder, (el) => el.child(small(t, "This project has no folder on record, so it cannot be stopped or started here. Use sheepdog factory in a terminal.", t.dim)))
    .child(f.panel === "stop" ? confirm : f.panel === "goal" ? goalForm : buttons)
    .when(Boolean(f.note), (el) => el.children(String(f.note).split("\n").map((l) => small(t, l, t.blocked))))
    .child(tasks(t, f));
}

// `f`: { items, item (the open project or null), onOpen, and the board's state and handlers }.
export function factoryView(t, f) {
  const body = f.task ? taskView(t, f.task) : f.item ? projectBoard(t, f) : projectList(t, Object.assign([...f.items], { onOpen: f.onOpen }), f.setup);
  return v_flex().id("factory").flex_1().min_h(0).w_full().px(12).pb(12).overflow_y_scroll().child(body);
}
