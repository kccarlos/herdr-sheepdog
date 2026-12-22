// Welcome (board HerdrAppFirst), for someone who installed sheepdog today:
// build something, talk to your agents, use your iPhone, answer on this Mac.
// With no agent the factory can use, the first card lists them to install
// (HerdrAppStates); after a press, "<agent> is setting it up"
// (HerdrAppNewProject). What to show is model/welcome.js's.

import { div } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { button, stopDrag } from "./widgets.js";
import { NEEDS } from "../model/welcome.js";

const title = (t, text) => div().text_size(13.5).font_semibold().text_color(t.foreground).child(text);
const text = (t, words) => div().text_size(12.5).text_color(t.muted).child(words);

export function card(t, id, heading, words, ...rest) {
  return v_flex().id(id).w_full().p(14).gap(8).rounded(10).bg(t.raised).border(1).border_color(t.border).child(title(t, heading)).child(text(t, words)).children(rest);
}

// What a factory project needs, with the docs' link when `onNeeds` is there.
export function needsLine(t, w, color = t.muted) {
  return v_flex().w_full().gap(2).child(div().w_full().text_size(12).text_color(color).child(NEEDS))
    .when(Boolean(w?.onNeeds), (el) => el.child(div().id("welcome-needs").text_size(12).text_color(t.accent ?? t.foreground).underline().cursor_pointer().on_mouse_down("left", stopDrag).on_click(w.onNeeds).child("What it needs")));
}

const ENDED = {
  none: (name) => `herdr-app did not open ${name}.`,
  closed: (name) => `The ${name} space closed before a project was made.`,
  quit: (name) => `${name} quit before a project was made. Its space is still open.`,
};

// The first card: Set up with an agent, the agent setting it up (or how that
// stopped), or the agents to install. The Factory tab shows it too.
export function newProjectCard(t, w) {
  const s = w.settingUp;
  if (s?.ended) {
    return card(t, "welcome-setup-ended", "Setup stopped", ENDED[s.ended]?.(s.name) ?? ENDED.closed(s.name),
      h_flex().gap(8).flex_wrap()
        .when(Boolean(w.choice), (el) => el.child(button(t, "welcome-setup-again", "Set up again", w.onSetUp, true)))
        .when(s.ended === "quit", (el) => el.child(button(t, "welcome-show", "Show it", w.onShow)))
        .child(button(t, "welcome-setup-dismiss", "Not now", w.onDismiss)),
      ...(w.note ? [div().text_size(12).text_color(t.blocked).child(w.note)] : []));
  }
  if (s) {
    return card(t, "welcome-setting-up", `${s.name} is setting it up`,
      `Answer it in its terminal${s.folder ? `, in ${s.folder}` : ""}. If it asks whether you trust the folder, choose Yes. It asks what you want built, and fixes what is missing.`,
      ...(w.refused ? [v_flex().gap(4)
        .child(div().text_size(12).text_color(t.blocked).child(w.refused.folder ? `The start in ${w.refused.folder} was refused:` : "The start was refused:"))
        .children(w.refused.lines.map((line) => div().text_size(11.5).text_color(t.blocked).child(line)))
        .child(needsLine(t, w))] : []),
      h_flex().child(button(t, "welcome-show", "Show it", w.onShow)),
      div().text_size(11.5).text_color(t.dim).child(`If it asked you to sign in first, then send it: ${w.message}`),
      h_flex().child(button(t, "welcome-copy", w.copied ? "Copied" : "Copy", w.onCopy)));
  }
  if (w.choice) {
    return card(t, "welcome-build", "Build something", "You give the goal. Agents plan it, write it, check each other and merge. An agent sets it up with you.",
      needsLine(t, w),
      h_flex().gap(8).items_center().flex_wrap()
        .child(button(t, "welcome-setup", "Set up with an agent", w.onSetUp, true))
        .child(div().text_size(11.5).text_color(t.dim).child(`opens ${w.choice.name}`)),
      ...(w.note ? [div().text_size(12).text_color(t.blocked).child(w.note)] : []));
  }
  if (!w.install.length) return card(t, "welcome-build", "Build something", `Looking for the coding agents on ${w.here}…`);
  return card(t, "welcome-install", "First, install a coding agent", "It sets the project up with you and does the work. Any one of these is enough.",
    ...w.install.map((a) =>
      h_flex().w_full().items_center().pt(8).border_t(1).border_color(t.border)
        .child(div().flex_1().text_size(12.5).text_color(t.foreground).child(a.name))
        .child(button(t, `welcome-install-${a.cli}`, "How to install", (_e, cx) => w.onInstall(a.install, cx)))),
    div().text_size(11.5).text_color(t.dim).child("Installed one? This page notices by itself."));
}

// `w`: { choice, next, install, settingUp, note, appMissing, on… }.
export function welcomeView(t, w) {
  return v_flex()
    .id("sheepdog-welcome")
    .flex_1()
    .min_h(0)
    .w_full()
    .p(14)
    .gap(12)
    .overflow_y_scroll()
    .child(h_flex().items_center()
      .child(div().flex_1().text_size(17).font_semibold().text_color(t.foreground).child("Welcome"))
      .child(div().id("welcome-skip").text_size(12).text_color(t.muted).cursor_pointer().on_mouse_down("left", stopDrag).on_click(w.onSkip).child("Skip")))
    .child(text(t, "Sheepdog looks after your coding agents. Start with any of these."))
    .child(newProjectCard(t, w))
    .child(card(t, "welcome-talk", "Talk to your agents", "Ask what is going on and say what to do. Needs a key from a voice service.", h_flex().child(button(t, "welcome-key", "Add a key", w.onKey))))
    .child(card(t, "welcome-phone", "Use your iPhone", "Follow your agents and answer them when you are away.", h_flex().child(button(t, "welcome-pair", "Show a code", w.onPair))))
    .when(w.appMissing, (el) =>
      el.child(card(t, "welcome-app", "Answer on this Mac", "The small Sheepdog app takes your answers when the factory asks, and gives your voice a microphone.", h_flex().child(button(t, "welcome-app-get", "Get Sheepdog.app", w.onGetApp)))))
    .child(div().text_size(11.5).text_color(t.dim).child("Nothing here is needed to use herdr-app. Agents you start yourself appear on the left."));
}
