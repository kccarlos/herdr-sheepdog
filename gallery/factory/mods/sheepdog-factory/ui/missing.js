// The panel before Sheepdog is installed (board SetupPanelMissing): set up with
// an agent the person picks, or run the installer in a tab. What to show is
// model/missing.js's; nothing runs before a press.

import { div } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { button, stopDrag } from "./widgets.js";
import { card } from "./welcome.js";
import { SETUP_PROMPT } from "../model/missing.js";

const dim = (t, words) => div().text_size(11.5).text_color(t.dim).child(words);
const link = (t, id, words, onClick) => div().id(id).text_size(11.5).text_color(t.muted).underline().cursor_pointer().on_mouse_down("left", stopDrag).on_click(onClick).child(words);
const problem = (t, words) => div().text_size(12).text_color(t.blocked).child(words);

const ENDED = {
  none: (name) => `herdr-app did not open ${name}.`,
  closed: (name) => `The ${name} space closed before Sheepdog was set up.`,
  quit: (name) => `${name} quit before Sheepdog was set up. Its space is still open.`,
};

function agentCard(t, m) {
  const a = m.agent;
  if (a && !a.ended) {
    return card(t, "missing-setting-up", `${a.name} is setting it up`,
      `Answer it in its terminal${a.folder ? `, in ${a.folder}` : ""}. If it asks whether you trust the folder, choose Yes. If it asks you to sign in, do that there first.`,
      h_flex().gap(8)
        .when(Boolean(a.space), (el) => el.child(button(t, "missing-show", "Show it", m.onShowAgent, true)))
        .child(button(t, "missing-over", "Start over", m.onDismiss)),
      dim(t, `If it sits there with nothing to do, send it: ${SETUP_PROMPT}`),
      h_flex().child(button(t, "missing-copy", m.copied ? "Copied" : "Copy", m.onCopy)));
  }
  const notes = [a?.ended && ENDED[a.ended]?.(a.name), m.note].filter(Boolean).map((words) => problem(t, words));
  if (m.choice) {
    return card(t, "missing-agent", "Set up with an agent", `${m.choice.name} installs it and walks you through setup in a new space. You type keys yourself; it never sees them.`,
      ...notes,
      h_flex().gap(8).items_center().flex_wrap()
        .child(button(t, "missing-setup", "Set up with an agent", m.onSetUp, true))
        .child(dim(t, `opens ${m.choice.name}`))
        .when(Boolean(m.next), (el) => el.child(link(t, "missing-change", "change", m.onChange))),
      link(t, "missing-sends", m.sends ? "Hide what it sends" : "What it sends", m.onSends),
      ...(m.sends ? [dim(t, SETUP_PROMPT)] : []));
  }
  if (!m.install.length) return card(t, "missing-agent", "Set up with an agent", "Looking for the coding agents on this computer…", ...notes);
  return card(t, "missing-agents", "Set up with an agent", "No Claude Code, Codex or Antigravity CLI found. Any one of these is enough.",
    ...notes,
    ...m.install.map((agent) =>
      v_flex().w_full().gap(4).pt(8).border_t(1).border_color(t.border)
        .child(h_flex().w_full().items_center()
          .child(div().flex_1().text_size(12.5).text_color(t.foreground).child(agent.name))
          .child(button(t, `missing-install-${agent.cli}`, agent.installer ? `Install ${agent.name}` : "How to install", (_e, cx) => m.onInstallAgent(agent, cx))))
        .when(Boolean(agent.installer), (el) => el.child(dim(t, "Runs its maker's installer in a new tab.")))),
    dim(t, "Installed one? This page notices by itself, within a minute or two."));
}

function installCard(t, m) {
  const words = "Runs the installer in a new tab, then sheepdog setup, which ends here in the panel.";
  if (!m.tab) return card(t, "missing-myself", "Install it myself", words, h_flex().child(button(t, "missing-install", "Install Sheepdog", m.onInstall)));
  return card(t, "missing-myself", "Install it myself", m.tab.ended ? "Install stopped." : "Installing in its tab. Answer it there.",
    h_flex().gap(8)
      .when(m.tab.open, (el) => el.child(button(t, "missing-show-tab", "Show it", m.onShowTab)))
      .child(button(t, "missing-again", "Try again", m.onInstall)));
}

// `m`: main.js missingProps.
export function missingView(t, m) {
  return v_flex().id("sheepdog-missing").flex_1().min_h(0).w_full().p(14).gap(12).overflow_y_scroll()
    .child(div().text_size(17).font_semibold().text_color(t.foreground).child(m.missing ? "Sheepdog isn't installed on this computer" : "Setting up Sheepdog"))
    .child(div().text_size(12.5).text_color(t.muted).child("It listens to the agents in herdr-app and lets you talk to them by voice, here or on your phone."))
    .child(agentCard(t, m))
    .when(m.missing && !(m.agent && !m.agent.ended), (el) => el.child(installCard(t, m)))
    .when(m.missing, (el) => el.child(dim(t, "Looking for sheepdog every 3 seconds. It must run on this computer, where herdr runs. Already installed somewhere else? Run sheepdog start in a terminal.")));
}
