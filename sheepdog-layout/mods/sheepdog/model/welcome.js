// Welcome, for someone who installed sheepdog today, and Set up with an agent
// (docs/dev/design/herdr-app.md, section 3). The agents come from the daemon's
// GET /api/factory/agents, the only ones the factory can launch; herdr-app's
// knownAgents() only says how to run one. No herdr imports.

// The agent's first message. `program` is sheepdog's path as the panel found
// it: a new space's shell may not have ~/.local/bin on its PATH.
export const setupMessage = (program = "sheepdog") =>
  `Help me set up a Sheepdog factory. Run \`${program} factory --skill\` and follow it. Ask me which folder, and what I want built. When it runs, tell me to press the project in the panel.`;
export const SETTING_UP_KEY = "sheepdog.settingUp";
export const SKIPPED_KEY = "sheepdog.welcomeSkipped";
// How often the agents are asked again while a card that needs them shows.
export const AGENTS_MS = 30_000;
// How long herdr-app may take to show the space it was asked for.
const FIND_SPACE_MS = 15_000;

// Paired phones and iPads among /api/devices' devices, or null while not known.
export function phoneCount(devices) {
  if (!Array.isArray(devices)) return null;
  return devices.filter((d) => d?.kind === "ios" || d?.kind === "ipados").length;
}

// Welcome shows until there is a project, a voice key or a paired phone.
export function showWelcome(app, phones) {
  if (!app?.voice) return false;
  return (app.factory?.length ?? 0) === 0 && app.voice.setup_needed === true && !(phones > 0);
}

const base = (path) => String(path).split("/").pop();

// What Set up with an agent opens: `choice`, the first installed agent the
// daemon lists, a signed in one first, with `run` from herdr-app's entry for
// that program; else `install` (every agent, to install one), but only once
// every probe could tell (`known`): until then, nothing (still looking).
export function setupChoice(agents, herdr) {
  const listed = (Array.isArray(agents) ? agents : []).filter((a) => typeof a?.cli === "string" && a.cli);
  const offered = listed.filter((a) => a.installed);
  const picked = offered.find((a) => a.signed_in) ?? offered[0];
  if (!picked) return { choice: null, install: listed.length && listed.every((a) => a.known !== false) ? listed : [] };
  const known = (Array.isArray(herdr) ? herdr : []).find((p) => p?.installed && Array.isArray(p.run) && p.run.length && base(p.run[0]) === picked.cli);
  return { choice: { ...picked, run: known ? [...known.run] : [picked.cli] }, install: [] };
}

// herdr-app's space.new: always this Mac (`machine: ""`), in the focused
// terminal's folder when that terminal is on this Mac; the message as the
// agent's first one (its task), or behind its flag.
export function spaceArgs(choice, focus, program) {
  const flag = choice.prompt_flag;
  const message = setupMessage(program);
  const args = { name: "New project", argv: flag ? [...choice.run, flag + message] : [...choice.run] };
  if (!flag) args.task = message;
  args.machine = "";
  if (focus?.local && focus.cwd) args.folder = focus.cwd;
  return args;
}

// The record of a press ({ cli, name, before, projects, at }, kept in shared
// state) against what is there now: it gains the new space's id, and goes
// when that space closes, a project is added, or no space came.
export function trackSetup(record, spaceIds, projects, now) {
  if (!record || projects > record.projects) return null;
  if (record.space) return spaceIds.includes(record.space) ? record : null;
  const space = spaceIds.find((id) => !record.before.includes(id));
  if (space) return { ...record, space };
  return now - record.at < FIND_SPACE_MS ? record : null;
}

// How the panel runs `sheepdog setup …`: in a tab, or in a new space when
// none is open, since herdr-app opens no terminal without a space.
export function setupCall(argv, spaceCount) {
  return spaceCount === 0 ? ["space.new", { name: "Sheepdog setup", argv, machine: "" }] : ["terminal.open", { argv, place: "tab" }];
}
