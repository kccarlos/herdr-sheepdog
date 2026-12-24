// The panel: the one block, docked in the sidebar or opened as a window over
// the layout (dev/design/0012-desktop-client.md, sections 6.1 and 6.4). Top to
// bottom: the status header (the voice and who holds it, how many agents need
// you), a banner for the states that qualify it (daemon down, setup needed,
// live updates paused, "put me in the sidebar"), the voice controls, the
// floating question card, the composer with the suggested replies, and the
// timeline, newest first, filling the rest; a card or the questions can open
// over the timeline. Settings, pairing, agent details and New conversation
// have their own overlays.

import { div, list } from "gpui-kit";
import { h_flex, v_flex, Scrollbar } from "gpui-base";
import { cardSheet } from "./cards.js";
import { composerView } from "./composer.js";
import { questionBar, questionSheet, questionStack } from "./questions.js";
import { notice, rowView } from "./rows.js";
import { paused } from "./rail.js";
import { shortcutsSheet } from "./shortcuts.js";
import { voiceBar } from "./voice.js";
import { missingView } from "./missing.js";
import { welcomeView } from "./welcome.js";
import { button, command, dot, logo, toneColor } from "./widgets.js";
import { tabs } from "./factory.js";
import { showsNotice } from "../model/panel-update.js";

// What a window opens at.
export const WINDOW = { width: 420, height: 640 };

// The header: the logo, the needs-you count, the menu and the window's close
// control on the first line; the voice (and who holds it) and Technical on the
// second. A press the mod does not stop drags a window, so the controls stop it.
function header(t, status, { title = "Sheepdog", voiceLine = true, technical, onToggleTechnical, onShortcuts, onMenu, onClose }) {
  const stop = (_e, cx) => cx.stop_propagation();
  const control = (id, label, onClick) =>
    div().id(id).px(8).h(24).flex().items_center().rounded(6).cursor_pointer().text_size(11.5).text_color(t.muted).hover((s) => s.bg(t.hover)).on_mouse_down("left", stop).on_click(onClick).child(label);
  const ok = status.phase === "ok";
  return v_flex()
    .w_full()
    .px(12)
    .py(10)
    .gap(6)
    .border_b(1)
    .border_color(t.border)
    .child(
      h_flex()
        .w_full()
        .gap(8)
        .items_center()
        .child(logo(20))
        .child(div().flex_1().min_w(0).text_size(13).font_semibold().text_color(t.foreground).child(title))
        .when((ok || status.phase === "setup") && status.needsYou > 0, (el) =>
          el.child(div().flex_none().px(8).h(20).flex().items_center().rounded(10).bg(t.blocked).text_size(11).font_semibold().text_color(t.solid_foreground).child(`${status.needsYou} need${status.needsYou === 1 ? "s" : ""} you`)),
        )
        .when(Boolean(onShortcuts), (el) => el.child(control("shortcuts", "?", onShortcuts)))
        .child(control("menu", "⋯", onMenu))
        .when(Boolean(onClose), (el) => el.child(control("close", "✕", onClose))),
    )
    .child(
      h_flex()
        .w_full()
        .gap(6)
        .items_center()
        .when(ok && voiceLine, (el) =>
          el.child(
            h_flex()
              .flex_1()
              .min_w(0)
              .gap(6)
              .items_center()
              .child(dot(toneColor(t, status.voice.tone), 7))
              .child(div().truncate().text_size(11.5).text_color(t.muted).child(status.voice.label)),
          ),
        )
        .when(!ok || !voiceLine, (el) => el.child(div().flex_1()))
        .when(Boolean(onToggleTechnical), (el) => el.child(control("technical", technical ? "Hide technical" : "Technical", onToggleTechnical))),
    )
    // The agents per group, one quiet line; the badge above stays needs-you only.
    .when(ok && status.agentLine !== "", (el) =>
      el.child(div().w_full().truncate().text_size(11).text_color(t.dim).child(status.agentLine)),
    );
}

// The window opened without the docked block: where the panel belongs. The
// mod cannot dock itself (herdr-app changes a layout only through a layout you
// own), so this says what to do, and the button does the one step it can: copy
// the shown layout, which makes it yours.
function dockHint(t, { note, onCopyLayout }, compact) {
  if (compact) {
    return h_flex()
      .w_full()
      .h(40)
      .px(12)
      .gap(8)
      .items_center()
      .border_b(1)
      .border_color(t.border)
      .child(div().flex_1().min_w(0).truncate().text_size(12).text_color(t.foreground).child("Put Sheepdog in the sidebar"))
      .child(button(t, "dock-copy-layout", "Copy layout", onCopyLayout));
  }
  return v_flex()
    .w_full()
    .p(12)
    .gap(6)
    .border_b(1)
    .border_color(t.border)
    .child(div().text_size(12.5).font_semibold().text_color(t.foreground).child("Put Sheepdog in the sidebar"))
    .child(div().text_size(12).text_color(t.muted).child("This window is the fallback. Docked, Sheepdog is this panel in your sidebar, and a narrow sidebar shrinks it to a small rail."))
    .child(div().text_size(12).text_color(t.muted).child("A layout that came with herdr-app cannot be changed. Copy it to make it yours (herdr-app switches to the copy and closes this window), then add the block for the mod sheepdog on its right side (herdr-app docks a mod the first time it sees the folder, into a layout you own)."))
    .child(h_flex().child(button(t, "dock-copy-layout", "Copy my layout", onCopyLayout)))
    .when(Boolean(note), (el) => el.child(div().text_size(11.5).text_color(t.blocked).child(note)));
}

// Daemon down: the whole body is the explanation.
function down(t, status, retryMs, { onStart, onSetup, note }) {
  return v_flex()
    .p(16)
    .gap(10)
    .child(div().text_size(14).font_semibold().text_color(t.foreground).child("The Sheepdog daemon isn't running"))
    .child(div().text_size(12.5).text_color(t.muted).child(status.detail || "Sheepdog is the daemon that lets you manage your Herdr agent swarm by voice. Nothing answered on this computer."))
    .child(div().text_size(12.5).text_color(t.muted).child("Start it, or run setup if this is the first time. In a terminal:"))
    .child(command(t, "sheepdog start"))
    .child(h_flex().gap(8).child(button(t, "start-sheepdog", "Start Sheepdog", onStart, true)).child(button(t, "run-setup", "Run setup", onSetup)))
    .when(Boolean(note), (el) => el.child(div().text_size(12).text_color(t.blocked).child(note)))
    .child(div().text_size(11.5).text_color(t.dim).child(`Looking again every ${retryMs / 1000} seconds.`));
}

// The daemon's words, less the heading and the command Add a key runs.
const keyWords = (d) => String(d ?? "").replace(/^Setup needed:\s*/, "").replace(/\s*Run `sheepdog setup`\.?$/, "");
// Setup needed: the daemon's own words.
function setup(t, status, onSetup, compact) {
  if (compact) {
    return h_flex()
      .w_full()
      .h(40)
      .px(12)
      .gap(8)
      .items_center()
      .border_b(1)
      .border_color(t.border)
      .child(div().flex_1().min_w(0).truncate().text_size(12).text_color(t.muted).child(`Setup needed: ${keyWords(status.detail)}`))
      .child(button(t, "run-setup", "Add a key", onSetup, true));
  }
  return v_flex()
    .w_full()
    .p(12)
    .gap(8)
    .border_b(1)
    .border_color(t.border)
    .child(div().text_size(13).font_semibold().text_color(t.blocked).child("Setup needed"))
    .child(div().text_size(12.5).text_color(t.muted).child(keyWords(status.detail)))
    .child(h_flex().child(button(t, "run-setup", "Add a key", onSetup, true)));
}

// The panel on this computer is older than the daemon's and was not replaced,
// or the layout was not built again (model/panel-update.js): say so, and
// offer the setup that fixes it; a layout notice can be put away.
function panelUpdate(t, notice, onNotice, compact) {
  const label = notice.action ?? (compact ? "Setup" : "Run sheepdog setup");
  const buttons = h_flex()
    .gap(6)
    .when(Boolean(notice.action || notice.command), (el) => el.child(button(t, "run-setup-panel", label, onNotice(true), true)))
    .when(Boolean(notice.seen), (el) => el.child(button(t, "notice-later", notice.action ? "Not now" : "OK", onNotice(false))));
  if (compact) {
    return h_flex()
      .w_full()
      .h(40)
      .px(12)
      .gap(8)
      .items_center()
      .border_b(1)
      .border_color(t.border)
      .child(div().flex_1().min_w(0).truncate().text_size(12).text_color(t.muted).child(notice.command ? `${notice.title}: run ${notice.command}` : notice.title))
      .child(buttons);
  }
  return v_flex()
    .w_full()
    .p(12)
    .gap(6)
    .border_b(1)
    .border_color(t.border)
    .child(div().text_size(13).font_semibold().text_color(t.foreground).child(notice.title))
    .child(div().text_size(12).text_color(t.muted).child(notice.text))
    .child(buttons);
}

// The list, newest first (model/timeline.js says why): the rows, then a last
// row that says whether older history is coming. `list()` draws only what is
// on screen and asks each row by index, so drawing that last row means the
// bottom was reached: the panel pages back. A press on a row is the list's
// `on_item_click`, with the row's key.
function timeline(t, { entries, canLoadOlder, atMemoryLimit, loadingOlder, minHeight, onEndShown, onOpenRow }) {
  const end = () => {
    onEndShown();
    return div().w_full().px(12).py(12).child(notice(t, loadingOlder ? "Loading earlier…" : canLoadOlder ? "Earlier messages" : atMemoryLimit ? "Earlier messages aren't shown here" : "This is the start of the conversation"));
  };
  return v_flex()
    .relative()
    .flex_1()
    .min_h(0)
    .min_h(minHeight)
    .w_full()
    .child(
      list(
        "timeline",
        entries.length + 1,
        (i) => (i === entries.length ? "end" : entries[i].row.id),
        (i) => (i === entries.length ? end() : rowView(t, entries[i])),
      )
        .size_full()
        .on_item_click(onOpenRow),
    )
    .child(Scrollbar.vertical("timeline").absolute().inset_0());
}

// An empty conversation, or one that is still loading.
function empty(t, text, minHeight = 0) {
  return div().flex_1().min_h(minHeight).flex().items_center().justify_center().px(24).text_size(12.5).text_color(t.dim).child(text);
}

// `paging`: { synced, canLoadOlder, atMemoryLimit, loadingOlder } of the history. `compose`:
// what ui/composer.js draws, or null when nobody reads a typed line. `questions`: { cards, presentation, busy,
// onAnswer, onOpen } for the floating questions (ui/questions.js). `voice`:
// { controls, state, on } for the voice bar (ui/voice.js). `dock`: the
// "put Sheepdog in the sidebar" hint of a window that is not the docked
// block's, { note, onCopyLayout }, else null. `sheet`: what is open over the
// list, or null: { type: "card", card, note, onFocus, onClose } or { type:
// "questions", onClose } or { type: "shortcuts", platform, onClose }.
// `tab`: "conversation" or "factory"; `factory`: the Factory tab's body (ui/factory.js), drawn in place of the composer and the list.
// `factoryOnly`: the software factory mod, the board alone: no tabs and no voice bar.
export function panelView(t, { factoryOnly = false, factoryJumps = false, status, entries, paging, technical, retryMs, compose, questions, voice, layout, dock, panelNotice, sheet, onSetup, onNotice, onStart, downNote, onToggleTechnical, onShortcuts, onMenu, onClose, onEndShown, onOpenRow, tab, onTab, factory, welcome, missing, onAddKey }) {
  const up = status.phase === "ok" || status.phase === "setup";
  const head = header(t, status, { title: factoryOnly ? "Software factory" : "Sheepdog", voiceLine: !factoryOnly, technical, onToggleTechnical: factoryOnly ? null : onToggleTechnical, onShortcuts, onMenu, onClose }).flex_none();
  // Welcome (ui/welcome.js) is the whole panel until it goes.
  if (welcome && up && !sheet) {
    return v_flex().id("sheepdog-panel").size_full().min_h(0).bg(t.chrome).child(head).when(Boolean(dock), (el) => el.child(dockHint(t, dock, layout.compactBanners)))
      .when(Boolean(panelNotice), (el) => el.child(panelUpdate(t, panelNotice, onNotice, false)))
      .child(welcomeView(t, welcome));
  }
  let body;
  if (sheet?.type === "shortcuts") body = shortcutsSheet(t, sheet);
  else if (status.phase === "loading") body = empty(t, "Looking for Sheepdog…");
  else if (status.phase === "down" && missing) body = missing.looking ? empty(t, "Looking for Sheepdog…") : missingView(t, { ...missing, onStart, onSetup, downNote });
  else if (status.phase === "down") body = down(t, status, retryMs, { onStart, onSetup, note: downNote });
  else if (sheet?.type === "card") body = cardSheet(t, sheet.card, sheet);
  else if (factory && !sheet) body = factory;
  else if (sheet?.type === "questions") body = questionSheet(t, questions.cards, { ...questions, onClose: sheet.onClose });
  else if (!paging.synced) body = empty(t, "Loading the conversation…");
  else if (entries.length === 0) body = empty(t, "Nothing has been said yet.", layout.timelineMinHeight);
  else body = timeline(t, { entries, ...paging, minHeight: layout.timelineMinHeight, onEndShown, onOpenRow });
  const floating = up && sheet?.type !== "questions" && questions.cards.length > 0;
  const showVoice = status.phase === "ok" && !factoryOnly && (!voice.controls.gone || voice.controls.addVoice);
  const showPanelNotice = Boolean(panelNotice) && showsNotice(status.phase);
  const topVisible = up && sheet?.type !== "shortcuts" && (dock || showPanelNotice || status.phase === "setup" || status.paused || showVoice || floating);
  const top = v_flex()
    .w_full()
    .min_h(0)
    .max_h(layout.detailsHeight)
    // The heights are estimates: what does not fit scrolls, never overlaps.
    .overflow_y_scroll()
    .when(Boolean(dock), (el) => el.child(dockHint(t, dock, layout.compactBanners)))
    .when(showPanelNotice, (el) => el.child(panelUpdate(t, panelNotice, onNotice, layout.compactBanners)))
    .when(status.phase === "setup", (el) => el.child(setup(t, status, onAddKey, layout.compactBanners)))
    .when(status.paused && status.phase !== "down", (el) => el.child(div().w_full().px(12).pt(8).child(paused(t))))
    .when(showVoice, (el) => el.child(voiceBar(t, voice.controls, voice.state, voice.on)))
    // The question floats at the top, where it cannot be missed.
    .when(floating && questions.presentation === "inline", (el) => el.child(div().w_full().pt(8).child(questionStack(t, questions.cards, questions))))
    .when(floating && questions.presentation === "compact", (el) => el.child(div().w_full().pt(8).child(questionBar(t, questions.cards, questions))));
  return v_flex()
    .id("sheepdog-panel")
    .size_full()
    .min_h(0)
    .bg(t.chrome)
    .child(head)
    .when(up && sheet?.type !== "shortcuts" && !factoryOnly, (el) => el.child(tabs(t, tab, onTab, factoryJumps).flex_none()))
    .when(topVisible, (el) => el.child(top.flex_none()))
    .when(up && sheet?.type !== "shortcuts" && !factory && Boolean(compose), (el) => el.child(composerView(t, compose)))
    .child(body);
}
