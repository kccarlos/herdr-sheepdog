import assert from "node:assert/strict";
import test from "node:test";
import { freshFolder, phoneCount, projectFolder, refusalFor, setupCall, setupChoice, setupMessage, showWelcome, spaceArgs, trackSetup } from "./welcome.js";

const fresh = { voice: { setup_needed: true }, factory: [] };

test("Welcome goes once there is a project, a key or a phone; an unknown phone count does not hide it", () => {
  assert.equal(showWelcome(fresh, 0), true);
  assert.equal(showWelcome(fresh, null), true);
  assert.equal(showWelcome({ ...fresh, factory: [{ id: "p" }] }, 0), false);
  assert.equal(showWelcome({ ...fresh, voice: {} }, 0), false);
  assert.equal(showWelcome(fresh, 1), false);
  assert.equal(showWelcome(null, 0), false);
  assert.equal(phoneCount([{ kind: "macos" }, { kind: "browser" }]), 0);
  assert.equal(phoneCount([{ kind: "ipados" }]), 1);
  assert.equal(phoneCount(undefined), null);
});

const daemon = [
  { cli: "claude", name: "Claude Code", known: true, installed: true, signed_in: false },
  { cli: "codex", name: "Codex", known: true, installed: false },
  { cli: "agy", name: "Antigravity CLI", known: true, installed: true, signed_in: true, prompt_flag: "-i=" },
];
// herdr-app's own list: it knows more agents than the factory can use.
const herdr = [
  { key: "gemini", run: ["gemini"], installed: true },
  { key: "cursor", run: ["cursor-agent"], installed: true },
  { key: "codex", run: ["codex"], installed: true },
  { key: "claude-code", run: ["/opt/bin/claude"], installed: true },
];

test("only an installed agent the daemon lists is offered, signed in first", () => {
  const { choice, install } = setupChoice(daemon, herdr);
  assert.equal(choice.cli, "agy");
  assert.equal(install.length, 0);
  const claudeOnly = daemon.map((a) => (a.cli === "claude" ? a : { ...a, installed: false }));
  assert.deepEqual(setupChoice(claudeOnly, herdr).choice.run, ["/opt/bin/claude"]);
  // herdr-app says codex is installed, the daemon does not: never offered.
  const codexOnly = daemon.map((a) => (a.cli === "codex" ? a : { ...a, installed: false }));
  assert.equal(setupChoice(codexOnly, herdr).choice, null);
});

test("no installed agent, or no answer from the daemon: the install list, nothing to open", () => {
  const none = daemon.map((a) => ({ ...a, installed: false }));
  const { choice, install } = setupChoice(none, herdr);
  assert.equal(choice, null);
  assert.deepEqual(install.map((a) => a.name), ["Claude Code", "Codex", "Antigravity CLI"]);
  assert.deepEqual(setupChoice(undefined, herdr), { choice: null, install: [] });
  // A probe that could not tell is not "not installed": no install list yet.
  assert.deepEqual(setupChoice(none.map((a, i) => (i === 0 ? { ...a, known: false } : a)), herdr).install, []);
});

test("the space is always on this Mac, in the folder it was given", () => {
  const claude = setupChoice(daemon.map((a) => ({ ...a, signed_in: false })), herdr).choice;
  const here = spaceArgs(claude, { folder: "/Users/me/notes", fresh: false }, "/Users/me/.local/bin/sheepdog");
  assert.deepEqual(here, { name: "New project", argv: ["/opt/bin/claude"], task: setupMessage("/Users/me/.local/bin/sheepdog", "here", "/Users/me/notes"), machine: "", folder: "/Users/me/notes" });
  assert.match(here.task, /Run `\/Users\/me\/\.local\/bin\/sheepdog factory --skill`/);
  assert.match(spaceArgs(claude, { folder: "/Users/me/new-project", fresh: true }).task, /new and empty/);
  // A repository the user had open is asked about, never assumed.
  assert.match(here.task, /Ask me whether to use \/Users\/me\/notes for the project/);
  assert.equal("folder" in spaceArgs(claude, null), false);
  const agy = spaceArgs(setupChoice(daemon, herdr).choice, null);
  assert.deepEqual(agy.argv, ["agy", "-i=" + setupMessage()]);
  assert.equal("task" in agy, false);
  // Said before anything is built: the start refuses a folder without GitHub (trial row 14).
  for (const where of ["fresh", "here", null]) assert.match(setupMessage("sheepdog", where), /GitHub repository with CI/);
});

// Claude Code's trust prompt in the home folder defaults to "No, exit" (trial row 9).
test("the agent opens in the focused terminal's repository, else in a new empty folder, never the home folder", () => {
  const repo = { local: true, cwd: "/Users/me/notes", branch: "main" };
  assert.equal(projectFolder(repo, "/Users/me"), "/Users/me/notes");
  assert.equal(projectFolder({ ...repo, cwd: "/Users/me" }, "/Users/me"), null);
  assert.equal(projectFolder({ ...repo, branch: null }, "/Users/me"), null);
  assert.equal(projectFolder({ ...repo, local: false }, "/Users/me"), null);
  assert.equal(projectFolder(null, "/Users/me"), null);
  assert.equal(freshFolder("/Users/me", []), "/Users/me/new-project");
  assert.equal(freshFolder("/Users/me/", ["/Users/me/new-project", "/Users/me/new-project-2"]), "/Users/me/new-project-3");
  // No home folder: nothing, never "/new-project".
  assert.equal(freshFolder("", []), null);
});

const space = (id, tabs = []) => ({ id, tabs: tabs.map((tab) => ({ id: tab })) });
const pane = (tab, shell) => ({ tab, program: { shell, agent: !shell } });

test("is setting it up: while its new space is there and no project was added", () => {
  const pressed = { cli: "claude", name: "Claude Code", before: ["s1"], projects: 0, at: 0 };
  // herdr-app has not drawn the new space yet: keep looking.
  assert.deepEqual(trackSetup(pressed, [space("s1")], [], 0, 1000), pressed);
  const found = trackSetup(pressed, [space("s1"), space("s2", ["t2"])], [], 0, 1000);
  assert.equal(found.space, "s2");
  assert.equal(trackSetup(found, [space("s1"), space("s2", ["t2"])], [], 0, 99_000), found);
  assert.equal(trackSetup(found, [space("s1"), space("s2")], [], 1, 99_000), null);
  assert.equal(trackSetup(null, [space("s1")], [], 0, 0), null);
});

// Feeds readings, every 250 ms like the panel, from `at`; returns the last record.
function readings(record, spaces, panes, from, to) {
  for (let now = from; now <= to; now += 250) record = trackSetup(record, spaces, panes, 0, now);
  return record;
}

// "Claude Code is setting it up" stayed after the agent quit and after its space closed (trial row 10).
test("setting it up ends once a closed space or a quit agent lasts, not on one reading", () => {
  const pressed = { cli: "claude", name: "Claude Code", before: ["s1"], projects: 0, at: 0 };
  assert.equal(trackSetup(pressed, [space("s1")], [], 0, 30_000).ended, "none");
  const spaces = [space("s1", ["t1"]), space("s2", ["t2"])];
  const found = { ...pressed, space: "s2" };
  // The space is missing for one second (a reload), then back: still setting it up.
  let r = readings(found, [space("s1")], [], 1000, 2000);
  assert.equal(r.ended, undefined);
  r = readings(r, spaces, [], 2250, 2250);
  assert.equal(r.ended, undefined);
  assert.equal(readings(r, [space("s1")], [], 3000, 6000).ended, "closed");
  // The agent shows, then a shell is in front for one second (a restart): no quit.
  const seen = readings(found, spaces, [pane("t2", false)], 1000, 1000);
  assert.equal(seen.agentSeen, true);
  r = readings(seen, spaces, [pane("t2", true)], 1250, 2250);
  assert.equal(r.ended, undefined);
  r = readings(r, spaces, [pane("t2", false)], 2500, 2500);
  // A shell for good: quit; the agent started again in that tab clears it.
  r = readings(r, spaces, [pane("t2", true), pane("t1", false)], 3000, 6500);
  assert.equal(r.ended, "quit");
  assert.equal(readings(r, spaces, [pane("t2", false)], 6750, 6750).ended, undefined);
});

// herdr-app's program.agent is an agent's own report (OSC 7501); one that does not report
// shows as its programs.json key, which knownAgents gave the press (`key`).
test("the launched agent's program key counts as the agent", () => {
  const found = { cli: "claude", key: "claude", name: "Claude Code", before: [], projects: 0, at: 0, space: "s2" };
  const spaces = [space("s2", ["t2"])];
  const seen = readings(found, spaces, [{ tab: "t2", program: { key: "claude", shell: false, agent: false } }], 0, 500);
  assert.equal(seen.agentSeen, true);
  assert.equal(readings(seen, spaces, [pane("t2", true)], 750, 5000).ended, "quit");
  // The choice carries herdr-app's key for the agent it runs.
  const { choice } = setupChoice([{ cli: "agy", installed: true }], [{ key: "antigravity", run: ["agy"], installed: true }]);
  assert.equal(choice.key, "antigravity");
});

// herdr-app shows a wrapper's shell (zsh -c claude), or an older herdr-app no program.agent.
test("an agent never read as one is never a quit", () => {
  const found = { cli: "claude", name: "Claude Code", before: [], projects: 0, at: 0, space: "s2" };
  const spaces = [space("s2", ["t2"])];
  assert.equal(readings(found, spaces, [pane("t2", true)], 0, 10_000).ended, undefined);
  // A program that is not a shell and not an agent (a git or an ls in its tab) is not the agent.
  const other = readings(found, spaces, [{ tab: "t2", program: { shell: false, agent: false } }], 0, 1000);
  assert.equal(readings(other, spaces, [pane("t2", true)], 1250, 10_000).ended, undefined);
});

// A refused start was only in the agent's terminal (trial row 15).
test("a start the daemon refused after the press is shown, with its failed checks", () => {
  const record = { space: "s2", at: Date.parse("2026-12-12T08:00:00Z") };
  const refused = { at: Date.parse("2026-12-12T08:05:00Z"), error: "not starting; fix these first (sheepdog factory doctor /x shows every check):\nFAIL  github remote      no GitHub remote named origin" };
  assert.deepEqual(refusalFor(record, { ...refused, folder: "/x" }), { folder: "/x", lines: ["FAIL  github remote      no GitHub remote named origin"] });
  assert.equal(refusalFor(record, { ...refused, at: record.at - 1 }), null);
  assert.equal(refusalFor(null, refused), null);
  assert.deepEqual(refusalFor(record, { at: refused.at, error: "folder and goal are required" }).lines, ["folder and goal are required"]);
});

test("setup runs on this computer: in a tab, or in a new space when none is open or a remote one is in front", () => {
  const argv = ["sheepdog", "setup", "--layout"];
  const here = { machine: null }, far = { machine: "server" };
  const space = ["space.new", { name: "Sheepdog setup", argv, machine: "" }];
  assert.deepEqual(setupCall(argv, [far, { ...here, active: true }]), ["terminal.open", { argv, place: "tab" }]);
  assert.deepEqual(setupCall(argv, [here, { ...far, active: true }]), space);
  assert.deepEqual(setupCall(argv, []), space);
});
