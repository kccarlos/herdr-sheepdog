// Welcome, for someone who installed sheepdog today, and Set up with an agent
// (docs/dev/design/herdr-app.md, section 3). The agents come from the daemon's
// GET /api/factory/agents, the only ones the factory can launch; herdr-app's
// knownAgents() only says how to run one. No herdr imports.

// Where docs say what a factory project needs (a GitHub repository with CI).
export const NEEDS_URL = "https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/factory.md#what-you-need";
export const NEEDS = "A factory project needs a GitHub repository with CI (tests that run on each pull request).";
const FOLDER = { fresh: "This folder is new and empty: use it for the project unless I name another one.", here: "Use this folder for the project unless I name another one." };

// The agent's first message. `program` is sheepdog's path as the panel found
// it: a new space's shell may not have ~/.local/bin on its PATH. `where`: the
// space's folder is "fresh" (made for it) or "here" (a repository), else unknown.
export const setupMessage = (program = "sheepdog", where = null) =>
  `Help me set up a Sheepdog factory. Run \`${program} factory --skill\` and follow it. ${NEEDS} ${FOLDER[where] ?? "Ask me which folder."} Ask me what I want built. When it runs, tell me to press the project in the panel.`;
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

// The focused terminal's folder when it is a repository on this Mac and not
// the home folder (an agent's trust prompt there is about everything), else null.
export function projectFolder(focus, homeDir) {
  const trim = (p) => String(p ?? "").replace(/\/+$/, "");
  return focus?.local && focus.cwd && focus.branch && trim(focus.cwd) !== trim(homeDir) ? focus.cwd : null;
}

// A new folder's path under the home folder: new-project, new-project-2, … not in `taken`.
export function freshFolder(homeDir, taken) {
  const base = String(homeDir).replace(/\/+$/, "") + "/new-project";
  for (let n = 1; ; n++) if (!taken.includes(n === 1 ? base : `${base}-${n}`)) return n === 1 ? base : `${base}-${n}`;
}

// herdr-app's space.new: always this Mac (`machine: ""`), in `at.folder` (a
// repository, or `fresh`: made for it); the message as the agent's first one
// (its task), or behind its flag.
export const whereOf = (at) => (at?.folder ? (at.fresh ? "fresh" : "here") : null);
export function spaceArgs(choice, at, program) {
  const flag = choice.prompt_flag;
  const message = setupMessage(program, whereOf(at));
  const args = { name: "New project", argv: flag ? [...choice.run, flag + message] : [...choice.run] };
  if (!flag) args.task = message;
  args.machine = "";
  if (at?.folder) args.folder = at.folder;
  return args;
}

// The record of a press ({ cli, name, before, projects, at }, kept in shared
// state) against herdr-app's spaces() and panes(): it gains the new space's id,
// goes when a project is added, and `ended` says why it stopped short: no
// space came ("none"), the space closed ("closed"), or every terminal in it is
// a shell again after the agent showed ("quit"). An ended record stays until
// a project, another press or Not now.
export function trackSetup(record, spaces, panes, projects, now) {
  if (!record || projects > record.projects) return null;
  if (record.ended) return record;
  if (!record.space) {
    const space = spaces.find((s) => !record.before.includes(s.id));
    if (space) return { ...record, space: space.id };
    return now - record.at < FIND_SPACE_MS ? record : { ...record, ended: "none" };
  }
  const space = spaces.find((s) => s.id === record.space);
  if (!space) return { ...record, space: null, ended: "closed" };
  const tabs = (space.tabs ?? []).map((t) => t.id);
  const mine = panes.filter((p) => tabs.includes(p.tab) && p.program);
  if (mine.some((p) => !p.program.shell)) return record.agentSeen ? record : { ...record, agentSeen: true };
  return record.agentSeen && mine.length ? { ...record, ended: "quit" } : record;
}

// The checks a start refused after the press (`refused`: the stream's
// web.factory.start_refused, model/store.js), one per line, or null.
export function refusalFor(record, refused) {
  if (!record || !refused || !(refused.at >= record.at)) return null;
  const lines = String(refused.error ?? "").split("\n").map((l) => l.trim()).filter(Boolean);
  return lines.length > 1 ? lines.slice(1) : lines;
}

// How the panel runs `sheepdog setup …`: in a tab, or in a new space when
// none is open, since herdr-app opens no terminal without a space.
export function setupCall(argv, spaceCount) {
  return spaceCount === 0 ? ["space.new", { name: "Sheepdog setup", argv, machine: "" }] : ["terminal.open", { argv, place: "tab" }];
}
