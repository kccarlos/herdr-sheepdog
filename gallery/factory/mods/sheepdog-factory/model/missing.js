// Sheepdog isn't installed on this computer: someone added the panel from
// herdr.dev first. The panel says so and offers two ways in, each only on a press: an agent installs it, or its installer
// runs in a tab. There is no daemon yet, so the agents come from herdr-app's
// knownAgents(). No herdr imports.

import { pathExists, sheepdogPaths } from "./host-app.js";
import { setupChoice, trackSetup } from "./welcome.js";

// The prompt of README.md: the website's guide, rebuilt from each release.
export const SETUP_PROMPT = "Set up Sheepdog on this computer for me: https://kccarlos.github.io/herdr-sheepdog/docs/agent-setup.md";
// The agents the factory can use too, as internal/factory/setup_agents.go has
// them. `installer` is the maker's own published one-line install, where we
// vouch for one; the others get their page.
export const SETUP_AGENTS = [
  { cli: "claude", name: "Claude Code", install: "https://code.claude.com/docs/en/setup", installer: { url: "https://claude.ai/install.sh", shell: "bash" } },
  { cli: "codex", name: "Codex", install: "https://github.com/openai/codex" },
  { cli: "agy", name: "Antigravity CLI", prompt_flag: "-i=", install: "https://antigravity.google/cli" },
];
// docs/install.md's one-line installer (the latest release).
export const SHEEPDOG_INSTALLER = { url: "https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh", shell: "sh" };
// The press being followed, in shared state: an agent's (model/welcome.js
// trackSetup's record) or the installer's tab ({ tab: true, before, terminal?, ended? }).
export const INSTALLING_KEY = "sheepdog.installing";

// Is there no sheepdog program here? Only when every install place and the
// PATH say no: what cannot be told is not "missing". It runs no sheepdog.
export async function sheepdogMissing({ exists, exec, home }) {
  for (const path of sheepdogPaths(home)) {
    if ((await pathExists(path, { exists, exec })) !== false) return false;
  }
  try {
    const res = await exec("sh", ["-c", "command -v sheepdog"]);
    return typeof res?.code === "number" && res.code !== 0;
  } catch {
    return false;
  }
}

// As setupChoice, from herdr-app's list alone (null: not known yet). `pick` is
// the agent the person changed to, `next` the one "change" goes to, or null.
export function agentsBeforeInstall(herdr, pick) {
  const known = Array.isArray(herdr);
  const has = (cli) => known && herdr.some((p) => p?.installed && Array.isArray(p.run) && String(p.run[0]).split("/").pop() === cli);
  const agents = SETUP_AGENTS.map((a) => ({ ...a, known, installed: has(a.cli) }));
  const offered = agents.filter((a) => a.installed);
  const picked = offered.filter((a) => a.cli === pick);
  const { choice, install } = setupChoice(picked.length ? picked : agents, herdr);
  const at = offered.findIndex((a) => a.cli === choice?.cli);
  return { choice, install, next: offered.length > 1 ? offered[(at + 1) % offered.length].cli : null };
}

const titleOf = (name) => ({ running: `Installing ${name}`, stopped: `${name} install stopped` });

// An installer in a terminal tab. The script is downloaded whole before it
// runs (`curl | sh` calls a failed download a success), a failure stays on
// screen and in the tab's title, and a shell stays open after it.
export function installArgv({ url, shell }, name) {
  const { running, stopped } = titleOf(name);
  return ["sh", "-c", [
    `printf '\\033]0;${running}\\007'`,
    `if script=$(curl -fsSL ${url}) && printf '%s\\n' "$script" | ${shell}; then :; else`,
    `  printf '\\033]0;${stopped}\\007\\n${stopped}. The lines above say why. Press Enter for a shell.\\n'`,
    "  read -r _",
    "fi",
    'exec "${SHELL:-/bin/sh}"',
  ].join("\n")];
}

// The record of a press against what herdr-app shows now. A tab is found by
// its title (not one of `before`: an earlier try's) and has `ended` when its
// title says it stopped or its terminal is gone.
export function trackInstalling(record, spaces, panes, now) {
  if (!record?.tab) return trackSetup(record, spaces, panes, 0, now);
  const { running, stopped } = titleOf("Sheepdog");
  const pane = record.terminal
    ? panes.find((p) => p.terminal === record.terminal)
    : panes.find((p) => p.terminal && (p.title === running || p.title === stopped) && !record.before.includes(p.terminal));
  if (!pane && !record.terminal) return record;
  const ended = !pane || pane.title === stopped || (record.ended === true && pane.title !== running);
  const terminal = record.terminal ?? pane.terminal;
  return record.terminal === terminal && record.ended === ended ? record : { ...record, terminal, ended };
}
