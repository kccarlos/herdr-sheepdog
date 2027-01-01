// Settings, opened from the panel's header menu. It uses the same daemon
// routes as the phone's Settings: voice and orchestrator models, languages,
// chattiness, keep awake, devices (the setup page's), the voice's billed time and
// updates. AI-service consent is phone-local today, so there is no daemon
// control to show here.

import { div } from "gpui-kit";
import { h_flex, Input, v_flex } from "gpui-base";
import {
  brainProviderGroups,
  checksToFix,
  deviceLine,
  languageChoices,
  phoneAccess,
  phoneQuestion,
  SECTIONS,
  sectionOpen,
  sectionSummary,
  updateNotice,
  voiceModelChoices,
  voiceProviderDetail,
} from "../model/settings.js";
import {
  choice,
  errorText,
  foldSection,
  mutedText,
  overlayButton,
  overlayFrame,
  smallButton,
} from "./overlay-widgets.js";

// What a section holds when it is open: its rows, and the help and error
// under them.
const body = (rows, { footer = "", error = "" } = {}) => ({ rows, footer, error });

// Which function builds each section of model/settings.js.
const BODIES = { voice: voiceBody, brain: brainBody, languages: languagesBody, replies: repliesBody, awake: awakeBody, devices: devicesBody, checks: checksBody, use: useBody, updates: updatesBody };

function updateBlock(t, form, actions) {
  const notice = updateNotice(form.state?.update);
  if (!notice) return null;
  return v_flex()
    .w_full()
    .gap(6)
    .p(10)
    .rounded(8)
    .border(1)
    .border_color(t.working)
    .bg(t.raised)
    .child(div().text_size(12).text_color(t.foreground).child(notice.text))
    .when(Boolean(notice.command), (el) => el.child(div().px(8).py(6).rounded(6).bg(t.input).font_family("monospace").text_size(11).selectable().child(notice.command)))
    .when(Boolean(notice.after), (el) => el.child(mutedText(t, notice.after)))
    .when(form.state.update.state === "installing", (el) => el.child(mutedText(t, "Press Refresh in a minute to see it finish.")))
    .when(Boolean(notice.action), (el) => el.child(h_flex().child(smallButton(t, "settings-update", notice.action, (_e, cx) => actions.update(cx), { disabled: Boolean(form.busy) }))));
}

// A provider that cannot be chosen: greyed out with the daemon's reason, and a
// button that opens the daemon's setup page, where its key is added. The
// button sits outside the greyed part so it stays readable.
function unavailableRow(t, id, { title, detail, onSetup, busy }) {
  return h_flex()
    .id(id)
    .w_full()
    .min_h(36)
    .px(9)
    .py(6)
    .gap(8)
    .items_center()
    .rounded(7)
    .border(1)
    .border_color(t.border)
    .bg(t.raised)
    .child(
      v_flex()
        .flex_1()
        .min_w(0)
        .gap(1)
        .opacity(0.52)
        .child(div().text_size(12.5).text_color(t.muted).child(title))
        .when(Boolean(detail), (el) => el.child(div().text_size(11).text_color(t.muted).child(detail))),
    )
    .child(smallButton(t, `${id}-setup`, "Add a key", (_e, cx) => onSetup(cx), { disabled: Boolean(busy) }));
}

function voiceBody(t, form, actions) {
  const list = form.voice;
  const rows = [];
  if (!list) {
    rows.push(mutedText(t, form.errors.voice || "Loading voice models…"));
  } else if (!Array.isArray(list.providers) || list.providers.length === 0) {
    rows.push(mutedText(t, "This daemon offers no voice provider choices."));
  } else {
    for (const provider of list.providers) {
      const id = String(provider.id || "");
      if (provider.available === false) {
        rows.push(unavailableRow(t, `settings-voice-${id}`, { title: provider.label || id, detail: voiceProviderDetail(provider), onSetup: actions.addKey }));
        continue;
      }
      rows.push(
        choice(t, `settings-voice-${id}`, {
          title: provider.label || id,
          detail: voiceProviderDetail(provider),
          selected: id === list.provider,
          disabled: Boolean(form.busy),
          onClick: (_e, cx) => actions.voice(id, cx),
        }),
      );
      const choices = id === list.provider ? voiceModelChoices(list) : null;
      if (!choices) continue;
      for (const model of choices.models) {
        rows.push(
          div().pl(21).w_full().child(
            choice(t, `settings-voice-model-${id}-${model.id}`, {
              title: model.id,
              detail: model.isDefault ? "Default" : "",
              selected: model.selected,
              disabled: Boolean(form.busy),
              onClick: (_e, cx) => actions.voiceModel(id, model.id, cx),
            }),
          ),
        );
      }
      if (choices.note) rows.push(div().pl(21).child(mutedText(t, choices.note)));
    }
  }
  return body(rows, {
    footer: "Which model the voice talks with. The conversation and your agents carry over. A new voice model first says one test sentence; one that cannot run is refused.",
    error: form.errors.voice,
  });
}

// One provider, collapsed to its name and a summary (the chosen model, or
// whether it is available); pressing it lists only that provider's models.
function brainProviderRow(t, form, group, actions) {
  if (!group.available) {
    return unavailableRow(t, `settings-brain-provider-${group.id}`, { title: group.label, detail: group.summary, onSetup: actions.addKey });
  }
  return h_flex()
    .id(`settings-brain-provider-${group.id}`)
    .w_full()
    .min_h(36)
    .px(9)
    .py(6)
    .gap(8)
    .items_center()
    .rounded(7)
    .bg(group.current ? t.selected : t.raised)
    .border(1)
    .border_color(group.current ? t.accent : t.border)
    .cursor_pointer()
    .hover((s) => s.bg(t.hover))
    .on_mouse_down("left", (_e, cx) => cx.stop_propagation())
    .on_click((_e, cx) => actions.brainRow(group.id, cx))
    .child(div().w(12).flex_none().text_size(11).text_color(t.muted).child(group.expanded ? "▾" : "▸"))
    .child(
      v_flex()
        .flex_1()
        .min_w(0)
        .gap(1)
        .child(div().text_size(12.5).font_semibold().text_color(t.foreground).child(group.label))
        .child(div().text_size(11).text_color(group.current ? t.accent : t.muted).truncate().child(group.summary)),
    );
}

function brainBody(t, form, actions) {
  const brain = form.brain;
  const rows = [];
  if (!brain) {
    rows.push(mutedText(t, form.errors.brain || "Loading orchestrator models…"));
  } else {
    for (const group of brainProviderGroups(brain, form.brainCatalogs, form.brainOpen)) {
      rows.push(brainProviderRow(t, form, group, actions));
      if (group.loading) rows.push(div().pl(21).child(mutedText(t, "Loading models…")));
      if (group.error) rows.push(div().pl(21).child(mutedText(t, `No model list: ${group.error}`)));
      for (const model of group.models) {
        const name = String(model.name || "");
        rows.push(
          div().pl(21).w_full().child(
            choice(t, `settings-brain-model-${group.id}-${name}`, {
              title: model.display_name || name,
              detail: model.recommended ? "Recommended" : "",
              selected: model.selected,
              disabled: Boolean(form.busy),
              onClick: (_e, cx) => actions.brainModel(group.id, name, cx),
            }),
          ),
        );
      }
      if (group.expanded && group.models.length === 0 && !group.loading && !group.error) {
        rows.push(div().pl(21).child(mutedText(t, "No models were discovered for this provider.")));
      }
    }
    if (brain.error) rows.push(mutedText(t, `Model list not fresh: ${brain.error}`));
    if (brain.notice) rows.push(mutedText(t, brain.notice));
  }
  rows.push(
    h_flex()
      .w_full()
      .gap(8)
      .items_center()
      .child(div().flex_1().min_w(0).text_size(11).text_color(t.dim).child("API keys are added with sheepdog setup --terminal, in a new tab."))
      .child(smallButton(t, "settings-open-setup", "Add a key", (_e, cx) => actions.addKey(cx))),
  );
  return body(rows, {
    footer: "The model that decides what the voice says and does. It takes effect on the next turn.",
    error: form.errors.brain,
  });
}

function languagesBody(t, form, actions) {
  const settings = form.settings;
  if (!settings) {
    return body([mutedText(t, form.errors.settings || "Loading languages…")], { error: form.errors.settings });
  }
  if (!Array.isArray(settings.language_options) || settings.language_options.length === 0) {
    return body([mutedText(t, "This daemon does not offer language choices.")]);
  }
  const { chosen, others } = languageChoices(settings);
  const rows = [];
  if (chosen.length === 0) rows.push(mutedText(t, "None chosen: the voice follows whatever you speak."));
  chosen.forEach((option, index) => {
    rows.push(
      h_flex()
        .w_full()
        .min_h(36)
        .px(9)
        .gap(6)
        .items_center()
        .rounded(7)
        .bg(t.raised)
        .border(1)
        .border_color(t.border)
        .child(div().w(20).flex_none().text_size(11).text_color(t.dim).child(`${index + 1}.`))
        .child(
          v_flex()
            .flex_1()
            .min_w(0)
            .child(div().text_size(12.5).text_color(t.foreground).child(option.native || option.name || option.code))
            .when(Boolean(option.name && option.name !== option.native), (el) => el.child(div().text_size(10.5).text_color(t.muted).child(option.name))),
        )
        .child(smallButton(t, `language-up-${option.code}`, "↑", (_e, cx) => actions.languageMove(option.code, -1, cx), { disabled: index === 0 || Boolean(form.busy) }))
        .child(smallButton(t, `language-down-${option.code}`, "↓", (_e, cx) => actions.languageMove(option.code, 1, cx), { disabled: index === chosen.length - 1 || Boolean(form.busy) }))
        .child(smallButton(t, `language-remove-${option.code}`, "Remove", (_e, cx) => actions.languageRemove(option.code, cx), { disabled: Boolean(form.busy) })),
    );
  });
  if (others.length > 0) {
    rows.push(div().pt(5).text_size(11).font_semibold().text_color(t.dim).child("Add a language"));
    for (const option of others) {
      rows.push(
        choice(t, `language-add-${option.code}`, {
          title: `${option.native || option.name || option.code}${option.name && option.name !== option.native ? ` · ${option.name}` : ""}`,
          right: "Add",
          disabled: Boolean(form.busy),
          onClick: (_e, cx) => actions.languageAdd(option.code, cx),
        }),
      );
    }
  }
  return body(rows, {
    footer: "Most preferred first. The voice and orchestrator answer in the language you use.",
    error: form.errors.settings,
  });
}

function repliesBody(t, form, actions) {
  const settings = form.settings;
  const rows = [];
  if (!settings) {
    rows.push(mutedText(t, "Reply style is unavailable until the daemon's settings load."));
  } else {
    for (const level of settings.levels || []) {
      rows.push(
        choice(t, `settings-chattiness-${level}`, {
          title: String(level),
          selected: level === settings.chattiness,
          disabled: Boolean(form.busy),
          onClick: (_e, cx) => actions.chattiness(level, cx),
        }),
      );
    }
  }
  return body(rows, {
    footer: "How often Sheepdog speaks up about what your agents are doing.",
    error: settings ? "" : form.errors.settings,
  });
}

function awakeBody(t, form, actions) {
  const settings = form.settings;
  if (typeof settings?.keep_awake !== "boolean") return body([mutedText(t, "This is unavailable until the daemon's settings load.")], { error: form.errors.settings });
  const on = settings.keep_awake, cannot = settings.keep_awake_problem;
  const rows = cannot ? [mutedText(t, `This computer cannot do it: ${cannot}`)] : [];
  if (!cannot || on) {
    for (const to of [false, true]) {
      rows.push(choice(t, `settings-awake-${to}`, { title: to ? "On" : "Off", selected: to === on, disabled: Boolean(form.busy), onClick: (_e, cx) => actions.keepAwake(to, cx) }));
    }
  }
  return body(rows, {
    footer: "Keeps the computer awake while agents work, until about 2 minutes after the last one stops. The screen may turn off. A laptop still sleeps when you close the lid. It uses more battery.",
    error: form.errors.settings,
  });
}

// The Devices section: each paired device with Rename and Remove (asked
// twice), Let phones connect and Pair a phone.
function deviceRow(t, form, device, actions, input) {
  const id = String(device.id || "");
  const line = deviceLine(device, Date.now());
  const asking = form.deviceToRemove === id;
  const renaming = form.renaming === id && input;
  const busy = { disabled: Boolean(form.busy) };
  return h_flex()
    .w_full()
    .min_h(38)
    .px(9)
    .py(6)
    .gap(8)
    .items_center()
    .rounded(7)
    .bg(t.raised)
    .border(1)
    .border_color(asking ? t.blocked : t.border)
    .child(
      renaming
        ? div().flex_1().min_w(0).child(Input.new(input))
        : v_flex()
          .flex_1()
          .min_w(0)
          .child(div().text_size(12.5).text_color(t.foreground).child(line.title))
          .child(div().text_size(10.5).text_color(asking ? t.blocked : t.muted).child(asking ? line.removing : line.detail)),
    )
    .when(Boolean(renaming), (el) =>
      el
        .child(smallButton(t, `device-rename-save-${id}`, "Save", (_e, cx) => actions.renameSave(id, cx), busy))
        .child(smallButton(t, `device-rename-cancel-${id}`, "Cancel", (_e, cx) => actions.renameCancel(cx))))
    .when(!renaming && asking, (el) =>
      el
        .child(smallButton(t, `device-keep-${id}`, "Keep", (_e, cx) => actions.cancelRemove(cx)))
        .child(smallButton(t, `device-remove-confirm-${id}`, "Remove", (_e, cx) => actions.remove(id, cx), busy)))
    .when(!renaming && !asking, (el) =>
      el
        .when(line.renamable, (e) => e.child(smallButton(t, `device-rename-${id}`, "Rename", (_e, cx) => actions.rename(id, String(device.name || ""), cx), busy)))
        .child(smallButton(t, `device-remove-${id}`, "Remove", (_e, cx) => actions.askRemove(id, cx), busy)));
}

// A switch drawn with boxes (herdr-app 0.1.12 has no settled Switch props).
// A press asks first (phoneQuestion), with Keep and Turn on or Turn off.
function phoneRow(t, form, actions) {
  const on = phoneAccess(form);
  if (on === null) return form.errors.setup ? mutedText(t, `Whether phones can connect is unknown: ${form.errors.setup}`) : null;
  const question = phoneQuestion(form);
  return h_flex()
    .id("settings-phone-access")
    .w_full()
    .px(9)
    .py(6)
    .gap(8)
    .items_center()
    .rounded(7)
    .bg(t.raised)
    .border(1)
    .border_color(question ? t.blocked : t.border)
    .when(!form.busy && !question, (el) => el.cursor_pointer().on_click((_e, cx) => actions.askPhone(cx)))
    .child(
      v_flex()
        .flex_1()
        .min_w(0)
        .child(div().text_size(12.5).text_color(t.foreground).child("Let phones connect"))
        .child(div().text_size(10.5).text_color(question ? t.blocked : t.muted).child(question || (on ? "Your phone can reach this Mac" : "Only this computer can reach Sheepdog"))),
    )
    .when(Boolean(question), (el) => el.child(smallButton(t, "phone-keep", "Keep", (_e, cx) => actions.cancelRemove(cx))))
    .when(Boolean(question), (el) => el.child(smallButton(t, "phone-confirm", on ? "Turn off" : "Turn on", (_e, cx) => actions.phone(!on, cx), { disabled: Boolean(form.busy) })))
    .child(
      h_flex()
        .w(34)
        .h(20)
        .p(2)
        .rounded(10)
        .bg(on ? t.done : t.border)
        .when(on, (el) => el.justify_end())
        .child(div().w(16).h(16).rounded(8).bg(t.chrome)),
    );
}

function devicesBody(t, form, actions, input) {
  const rows = [];
  if (form.devices.length === 0 && !form.loading && !form.errors.devices) rows.push(mutedText(t, "No phones or browsers are paired. Press Pair a phone to show a code."));
  for (const device of form.devices) rows.push(deviceRow(t, form, device, actions, input));
  const phone = phoneRow(t, form, actions);
  if (phone) rows.push(phone);
  rows.push(h_flex().child(smallButton(t, "settings-pair", "Pair a phone", (_e, cx) => actions.pair(cx))));
  return body(rows, {
    footer: "Removing a device takes away its access. You can pair it again with a new code. Disconnect all and Reset pairing are on the setup page.",
    error: form.errors.devices,
  });
}

// Keys and checks: what the doctor says to fix, and the terminal commands
// that change keys or run every check. No key enters the panel.
function checksBody(t, form, actions) {
  const all = Array.isArray(form.checks) ? form.checks : [], fix = checksToFix(form), rows = [];
  if (form.checks === "loading") rows.push(mutedText(t, "Running the checks…"));
  else if (fix.length) for (const c of fix) rows.push(v_flex().gap(1).child(div().text_size(12).text_color(c.status === "fail" ? t.blocked : t.foreground).child(`${c.name}: ${c.detail}`)).when(Boolean(c.fix), (el) => el.child(mutedText(t, `Fix: ${c.fix}`))));
  else if (all.length) rows.push(mutedText(t, `All ${all.length} checks pass.`));
  rows.push(h_flex().gap(6).child(smallButton(t, "settings-keys", "Add or change a key", (_e, cx) => actions.addKey(cx))).child(smallButton(t, "settings-doctor", "Run the checks in a tab", (_e, cx) => actions.doctor(cx))));
  return body(rows, { footer: "Keys are typed in the terminal, never in this panel. A project's factory checks are in its Project settings.", error: form.errors.checks });
}

function useBody(t, form) {
  const rows = [mutedText(t, form.use ? `GPT-Live billed: ${form.use}` : "Nothing was billed per minute in this daemon run.")];
  return body(rows, { footer: "GPT-Live bills every second a session is open, this daemon run so far.", error: form.errors.use });
}

function updatesBody(t, form, actions) {
  const current = form.state?.update?.current;
  const words = form.errors.state ? `Sheepdog did not say its version: ${form.errors.state}` : current ? `Sheepdog ${current} is up to date.` : "This Sheepdog does not report updates.";
  return body([updateBlock(t, form, actions) || mutedText(t, words)]);
}

export function settingsOverlay(t, { form, onClose, onReload, actions, renameInput }) {
  const sections = [];
  if (form.loading) sections.push(mutedText(t, "Loading settings from Sheepdog…"));
  // Each section is folded to its title and current choice until it is
  // opened; a folded section builds none of its rows.
  for (const { id, title } of SECTIONS) {
    const open = sectionOpen(form, id);
    sections.push(
      foldSection(t, id, {
        title,
        summary: sectionSummary(form, id),
        open,
        onToggle: (_e, cx) => actions.toggleSection(id, cx),
        content: open ? BODIES[id](t, form, actions, renameInput) : null,
      }),
    );
  }
  const body = v_flex()
    .id("sheepdog-settings")
    .flex_1()
    .min_h(0)
    .w_full()
    .overflow_y_scrollbar()
    .p(14)
    .gap(16)
    .when(Boolean(form.notice), (el) => el.child(div().text_size(11.5).text_color(t.done).child(form.notice)))
    .when(Boolean(form.alert), (el) => el.child(errorText(t, form.alert)))
    .children(sections);
  return overlayFrame(t, {
    id: "sheepdog-settings",
    title: "Settings",
    subtitle: "Saved on your computer",
    onClose,
    body,
    footer: h_flex()
      .w_full()
      .px(14)
      .py(8)
      .gap(8)
      .justify_end()
      .border_t(1)
      .border_color(t.border)
      .child(overlayButton(t, "settings-refresh", form.loading ? "Refreshing…" : "Refresh", onReload, { disabled: form.loading }))
      .child(overlayButton(t, "settings-done", "Done", onClose, { primary: true })),
  });
}
