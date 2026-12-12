// A factory project's settings, in its own window from the board's Project
// settings (docs/dev/design/herdr-app.md, section 4). The words and places
// are the phone's (model/projset.js). A change is only proposed: the engine
// opens a card, answered in the panel, on a phone or by voice.

import { div } from "gpui-kit";
import { h_flex, Input, v_flex } from "gpui-base";
import { EFFORTS, layout, openAsk, rowView } from "../model/projset.js";
import { errorText, foldSection, mutedText, overlayButton, overlayFrame, smallButton } from "./overlay-widgets.js";

const chip = (t, label, color) => div().px(7).rounded(8).bg(t.raised).border(1).border_color(color).text_size(10.5).font_semibold().text_color(color).child(label);
const pick = (t, id, label, on, onClick, disabled) =>
  div().id(id).h(24).px(8).flex().items_center().rounded(6).border(1).border_color(on ? t.accent : t.border).bg(on ? t.selected : t.chrome).text_size(11.5).text_color(t.foreground)
    .when(disabled, (el) => el.opacity(0.45)).when(!disabled, (el) => el.cursor_pointer().hover((s) => s.bg(t.hover)).on_click(onClick)).child(label);

// The candidate editor (the phone's FactoryModelsEditor), under its row.
function modelsEditor(t, r, ed, a, input) {
  const c = ed.list[ed.sel], known = c ? r.models?.[c.cli] ?? [] : [];
  return v_flex().gap(6).p(8).rounded(8).border(1).border_color(t.border)
    .child(mutedText(t, "The CLI, model and effort each role uses. In order: the engine uses the first one it can start."))
    .children(ed.list.map((x, i) => h_flex().gap(6).items_center()
      .child(pick(t, `cand-${i}`, `${i + 1}. ${x.cli} · ${x.model || "(no model)"} · ${x.effort}`, i === ed.sel, (_e, cx) => a.edit({ sel: i }, cx)))
      .when(i > 0, (el) => el.child(smallButton(t, `cand-up-${i}`, "Move up", (_e, cx) => a.edit({ up: i }, cx))))
      .child(smallButton(t, `cand-remove-${i}`, "Remove", (_e, cx) => a.edit({ remove: i }, cx)))))
    .when(Boolean(c), (el) => el
      .child(h_flex().gap(4).flex_wrap().child(mutedText(t, "CLI")).children(r.clis.map((x) => pick(t, `cli-${x}`, x, x === c.cli, (_e, cx) => a.edit({ cli: x }, cx)))))
      .child(h_flex().gap(4).flex_wrap().child(mutedText(t, "model")).children(known.map((m) => pick(t, `model-${m}`, m, m === c.model, (_e, cx) => a.edit({ model: m }, cx)))))
      .child(div().text_size(12.5).child(Input.new(input)))
      .child(mutedText(t, known.length ? `Model names ${c.cli} offers on this account: ${known.join(" · ")}. The field also takes a typed name.` : `sheepdog cannot list the models ${c.cli} offers. This name is checked when an agent starts.`))
      .child(h_flex().gap(4).child(mutedText(t, "effort")).children(EFFORTS.map((e) => pick(t, `effort-${e}`, e, e === c.effort, (_e, cx) => a.edit({ effort: e }, cx))))))
    .child(h_flex().gap(6).child(smallButton(t, "cand-add", "Add a model", (_e, cx) => a.edit({ add: true }, cx))).child(smallButton(t, "cand-default", "Back to the default", (_e, cx) => a.edit({ reset: true }, cx))))
    .child(mutedText(t, "Nothing changes yet: the new list is read back to you, and saved when you answer Save."));
}

function control(t, r, v, s, a, input) {
  const busy = s.busy === r.name, off = v.locked || busy;
  if (v.kind === "models") return v.locked || s.editor?.name === r.name ? div() : smallButton(t, `edit-${r.name}`, "Edit", (_e, cx) => a.open(r, cx), { disabled: busy });
  if (v.kind === "number") {
    const n = Number(v.draft), step = (d) => (_e, cx) => a.draft(r.name, String(Math.max(r.min, Math.min(r.max, (Number.isFinite(n) ? n : r.min) + d))), cx);
    return h_flex().gap(4).items_center().child(smallButton(t, `dec-${r.name}`, "−", step(-1), { disabled: off })).child(div().min_w(28).text_size(12.5).font_semibold().text_color(t.foreground).child(v.draft)).child(smallButton(t, `inc-${r.name}`, "+", step(1), { disabled: off }));
  }
  if (v.kind === "choice") return h_flex().gap(4).flex_wrap().children((r.allowed.includes(v.draft) ? r.allowed : [v.draft, ...r.allowed]).map((o) => pick(t, `opt-${r.name}-${o}`, o || "not set", o === v.draft, (_e, cx) => a.draft(r.name, o, cx), off)));
  if (s.editor?.name === r.name && input) return div().w(180).child(Input.new(input));
  return h_flex().gap(6).items_center().child(div().text_size(12.5).text_color(t.foreground).child(v.shownDraft)).when(!off, (el) => el.child(smallButton(t, `edit-${r.name}`, "Edit", (_e, cx) => a.open(r, cx))));
}

function rowCard(t, r, s, a, input) {
  const ask = openAsk(s.d.asks, s.id, r.name), editing = s.editor?.name === r.name;
  const v = rowView(r, { ask, draft: s.drafts[r.name], note: s.notes[r.name], error: s.errors[r.name] });
  const busy = s.busy === r.name, help = r.help?.trim();
  const dirty = v.dirty || editing;
  return v_flex().id(`row-${r.name}`).w_full().p(10).gap(5).rounded(8).bg(t.raised).border(1).border_color(ask ? t.blocked : t.border)
    .child(h_flex().gap(8).items_center()
      .child(v_flex().flex_1().min_w(0)
        .child(div().text_size(12.5).font_semibold().text_color(t.foreground).child(r.label))
        .when(v.kind === "models" || !help, (el) => el.child(div().text_size(11).text_color(t.muted).child(v.kind === "models" ? v.value : v.meta))))
      .child(control(t, r, v, s, a, input)))
    .when(Boolean(help), (el) => el.child(mutedText(t, help)))
    .when(Boolean(help) && v.kind === "models", (el) => el.child(div().text_size(11).text_color(t.dim).child(v.meta)))
    .when(dirty && Boolean(v.range), (el) => el.child(mutedText(t, v.range)))
    .when(Boolean(r.problem || r.note || (!help && v.changed)), (el) => el.child(h_flex().gap(6)
      .when(Boolean(r.problem), (e) => e.child(chip(t, "not allowed", t.blocked)))
      .when(!r.problem && !help && Boolean(v.changed), (e) => e.child(chip(t, "changed", t.working)))
      .when(Boolean(r.note), (e) => e.child(chip(t, "not used", t.muted)))))
    .when(Boolean(r.note), (el) => el.child(mutedText(t, r.note)))
    .when(editing && v.kind === "models", (el) => el.child(modelsEditor(t, r, s.editor, a, input)))
    .when(!ask && (dirty || Boolean(v.changed)), (el) => el.child(h_flex().gap(6).items_center().flex_wrap()
      .when(dirty, (e) => e.child(overlayButton(t, `change-${r.name}`, busy ? "Asking…" : "Change", (_e, cx) => a.change(r, cx), { primary: true, disabled: busy })))
      .when(editing, (e) => e.child(overlayButton(t, `cancel-${r.name}`, "Cancel", (_e, cx) => a.cancel(cx))))
      .when(Boolean(help && v.changed), (e) => e.child(div().text_size(11.5).font_semibold().text_color(t.foreground).child(v.changed)))
      .when(Boolean(v.changed) && v.kind !== "models" && !dirty, (e) => e.child(smallButton(t, `default-${r.name}`, busy ? "Asking…" : "Back to the default", (_e, cx) => a.propose(r, r.default, cx), { disabled: busy })))))
    .when(Boolean(ask), (el) => el.child(v_flex().gap(3).p(8).rounded(6).bg(t.chrome)
      .child(div().text_size(12).font_semibold().text_color(t.foreground).child(`Proposed: ${v.proposed}`))
      .child(mutedText(t, "Waiting for your answer. The same question is in the Sheepdog panel, on your phone and by voice. Until you answer Save, the value above stays."))))
    .when(Boolean(v.note), (el) => el.child(v.bad ? errorText(t, v.note) : div().text_size(11.5).font_semibold().text_color(t.done).child(v.note)));
}

// `s`: model/projset.js's window state (id, name, d, error, drafts, notes,
// errors, busy, editor, more, engine); `a`: its actions.
export function projsetWindow(t, s, a, input) {
  const parts = [];
  if (s.error) parts.push(errorText(t, s.d ? `Can't load the settings. Trying again. ${s.error}` : `Can't load the settings. Trying again. ${s.error} The rest of the panel still works.`), h_flex().child(smallButton(t, "projset-retry", "Try again", a.retry)));
  if (!s.d && !s.error) parts.push(mutedText(t, "Loading the settings…"));
  else if (s.d && !s.d.rows.length) parts.push(mutedText(t, "No settings available."));
  else if (s.d) {
    const l = layout(s.d.rows), card = (r) => rowCard(t, r, s, a, input);
    const sections = (list) => list.flatMap((sec) => [...(sec.title ? [div().pt(6).text_size(12.5).font_semibold().text_color(t.foreground).child(sec.title)] : []), ...sec.rows.map(card)]);
    parts.push(mutedText(t, l.usesWords ? "For this project only. You confirm every change." : "For this project only. A change is read back to you and saved when you confirm."));
    parts.push(...(l.usesWords ? l.numbers : l.main).map(card));
    if (l.usesWords && l.models.length) parts.push(div().pt(6).text_size(13).font_semibold().text_color(t.foreground).child("Models"), mutedText(t, "In order: the first one that can start."), ...l.models.map(card));
    if (l.more.length || l.engine.length) {
      const engine = l.engine.length ? [foldSection(t, "projset-engine", { title: l.engineTitle, summary: "", open: s.engine, onToggle: (_e, cx) => a.fold("engine", cx), content: s.engine ? { rows: [mutedText(t, "How the factory runs its agents. You rarely need these."), ...sections(l.engine)] } : null })] : [];
      parts.push(foldSection(t, "projset-more", { title: l.moreTitle, summary: "", open: s.more, onToggle: (_e, cx) => a.fold("more", cx), content: s.more ? { rows: [...sections(l.more), ...engine] } : null }));
    }
  }
  const body = v_flex().id("projset-body").flex_1().min_h(0).w_full().overflow_y_scrollbar().p(14).gap(10).children(parts);
  const footer = h_flex().w_full().px(14).py(8).gap(8).items_center().border_t(1).border_color(t.border)
    .when(Boolean(s.folder), (el) => el.child(overlayButton(t, "projset-doctor", "Run the factory checks", a.doctor)))
    .child(div().flex_1())
    .child(overlayButton(t, "projset-done", "Done", a.close, { primary: true }));
  return overlayFrame(t, { id: "projset", title: `${s.name} settings`, subtitle: s.folder || "", onClose: a.close, body, footer });
}
