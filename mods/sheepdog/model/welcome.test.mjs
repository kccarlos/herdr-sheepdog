import assert from "node:assert/strict";
import test from "node:test";
import { phoneCount, SETUP_MESSAGE, setupChoice, showWelcome, spaceArgs, trackSetup } from "./welcome.js";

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
  { cli: "claude", name: "Claude Code", installed: true, signed_in: false },
  { cli: "codex", name: "Codex", installed: false },
  { cli: "agy", name: "Antigravity CLI", installed: true, signed_in: true, prompt_flag: "-i=" },
];
// herdr-app's own list: it knows more agents than the factory can use.
const herdr = [
  { key: "gemini", run: ["gemini"], installed: true },
  { key: "cursor", run: ["cursor-agent"], installed: true },
  { key: "codex", run: ["codex"], installed: true },
  { key: "claude", run: ["/opt/bin/claude"], installed: true },
];

test("only an installed agent the daemon lists is offered, signed in first", () => {
  const { choice, next, install } = setupChoice(daemon, herdr, null);
  assert.equal(choice.cli, "agy");
  assert.equal(next, "claude");
  assert.equal(install.length, 0);
  assert.deepEqual(setupChoice(daemon, herdr, "claude").choice.run, ["/opt/bin/claude"]);
  // herdr-app says codex is installed, the daemon does not: never offered.
  assert.equal(setupChoice(daemon, herdr, "codex").choice.cli, "agy");
  for (const remembered of ["gemini", "cursor", "codex", "gone"]) {
    assert.ok(["agy", "claude"].includes(setupChoice(daemon, herdr, remembered).choice.cli));
  }
});

test("no installed agent, or no answer from the daemon: the install list, nothing to open", () => {
  const none = daemon.map((a) => ({ ...a, installed: false }));
  const { choice, install } = setupChoice(none, herdr, "claude");
  assert.equal(choice, null);
  assert.deepEqual(install.map((a) => a.name), ["Claude Code", "Codex", "Antigravity CLI"]);
  assert.equal(setupChoice(undefined, herdr, null).choice, null);
});

test("the space is always on this Mac; a folder only from a space of this Mac", () => {
  const claude = setupChoice(daemon, herdr, "claude").choice;
  const here = spaceArgs(claude, { cwd: "/Users/me/notes", local: true });
  assert.deepEqual(here, { name: "New project", argv: ["/opt/bin/claude"], task: SETUP_MESSAGE, machine: "", folder: "/Users/me/notes" });
  assert.deepEqual(spaceArgs(claude, { cwd: "/home/me", local: false }).machine, "");
  assert.equal("folder" in spaceArgs(claude, { cwd: "/home/me", local: false }), false);
  assert.equal("folder" in spaceArgs(claude, null), false);
  const agy = spaceArgs(setupChoice(daemon, herdr, null).choice, null);
  assert.deepEqual(agy.argv, ["agy", "-i=" + SETUP_MESSAGE]);
  assert.equal("task" in agy, false);
});

test("is setting it up: while its new space is there and no project was added", () => {
  const pressed = { cli: "claude", name: "Claude Code", before: ["s1"], projects: 0, at: 0 };
  // herdr-app has not drawn the new space yet: keep looking, then give up.
  assert.deepEqual(trackSetup(pressed, ["s1"], 0, 1000), pressed);
  assert.equal(trackSetup(pressed, ["s1"], 0, 30_000), null);
  const found = trackSetup(pressed, ["s1", "s2"], 0, 1000);
  assert.equal(found.space, "s2");
  assert.equal(trackSetup(found, ["s1", "s2"], 0, 99_000), found);
  assert.equal(trackSetup(found, ["s1"], 0, 99_000), null);
  assert.equal(trackSetup(found, ["s1", "s2"], 1, 99_000), null);
  assert.equal(trackSetup(null, ["s1"], 0, 0), null);
});
