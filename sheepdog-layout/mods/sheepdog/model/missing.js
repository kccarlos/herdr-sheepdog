// Sheepdog isn't installed on this computer: someone added the panel from
// herdr.dev first. The panel says so and offers two ways in, each only on a
// press: an agent installs it, or its installer runs in a space of its own.
// There is no daemon yet, so the agents come from herdr-app's knownAgents().
// No herdr imports.

import { pathExists, sheepdogPaths } from "./host-app.js";
import { setupChoice } from "./welcome.js";

const LOOPBACK = /^http:\/\/(localhost|127(\.\d+){3}|\[::1\])(:\d+)?\/*$/i;

// The prompt of README.md: the website's guide, rebuilt from each release.
export const SETUP_PROMPT = "Set up Sheepdog on this computer for me: https://sheepdog.top/docs/agent-setup.md";
// The agents the factory can use too, as internal/factory/setup_agents.go has
// them. `installer` is the maker's own published one-line install, where we
// vouch for one; the others get their page.
export const SETUP_AGENTS = [
  { cli: "claude", name: "Claude Code", install: "https://code.claude.com/docs/en/setup", installer: { url: "https://claude.ai/install.sh", shell: "bash" } },
  { cli: "codex", name: "Codex", install: "https://github.com/openai/codex" },
  { cli: "agy", name: "Antigravity CLI", prompt_flag: "-i=", install: "https://antigravity.google/docs/getting-started/?tab=cli" },
];
// docs/install.md's one-line installer (the latest release), and the link it
// leaves alone, saying all is well, even when the link is broken.
export const SHEEPDOG_INSTALLER = { url: "https://raw.githubusercontent.com/kccarlos/herdr-sheepdog/main/scripts/install.sh", shell: "sh", link: "$HOME/.local/bin/sheepdog" };
// The press being followed, in shared state: model/welcome.js trackSetup's
// record, with `installer: true` for the installer's space.
export const INSTALLING_KEY = "sheepdog.installing";
// The same for an agent's installer, only so that a second press opens no second one.
export const INSTALLING_AGENT_KEY = "sheepdog.installingAgent";

// Is there no sheepdog here? Only when every install place and the PATH say no
// and it was never set up (its config or key file: looked for, never read; or
// `url`, the person's own address for it, on another computer).
// Any doubt is "not missing": a wrong "not installed" is the worse error.
export async function sheepdogMissing({ exists, exec, home, url }) {
  if (url && !LOOPBACK.test(String(url).trim())) return false;
  const config = `${String(home).replace(/\/+$/, "")}/.config/sheepdog`;
  for (const path of [...sheepdogPaths(home), `${config}/config.toml`, `${config}/.env`]) {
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

// An installer in a terminal. The script is downloaded whole before it runs
// (`curl | sh` calls a failed download a success), and how it ended stays on
// screen until the person has read it.
export function installArgv({ url, shell, link }) {
  const broken = link ? `if [ -L "${link}" ] && [ ! -e "${link}" ]; then end="Not installed: ${link} is a link to a file that is gone. Remove it (rm ${link}), then install again from the panel."\nel` : "";
  return ["sh", "-c", [
    `${broken}if script=$(curl -fsSL ${url}) && printf '%s\\n' "$script" | ${shell}; then end="The installer has finished."`,
    'else end="The installer stopped. The lines above say why."; fi',
    "printf '\\n%s Press Enter to go on.\\n' \"$end\"; read -r _",
  ].join("\n")];
}
