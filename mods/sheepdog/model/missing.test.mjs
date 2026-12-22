import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { agentsBeforeInstall, installArgv, SETUP_AGENTS, SETUP_PROMPT, SHEEPDOG_INSTALLER, sheepdogMissing, trackInstalling } from "./missing.js";

test("missing only when every place and the PATH say no; what cannot be told is not missing", async () => {
  const look = (exists, code) => {
    const ran = [];
    const exec = async (command, args) => {
      ran.push([command, ...args].join(" "));
      if (code === null) throw new Error("cannot run");
      return { code };
    };
    return sheepdogMissing({ exists, exec, home: "/h" }).then((missing) => ({ missing, ran }));
  };
  const gone = await look(async () => false, 127);
  assert.equal(gone.missing, true);
  assert.deepEqual(gone.ran, ["sh -c command -v sheepdog"], "it runs no sheepdog");
  assert.equal((await look(async () => false, 1)).missing, true);
  assert.equal((await look(async () => false, 0)).missing, false, "elsewhere on the PATH");
  assert.equal((await look(async (p) => p === "/usr/local/bin/sheepdog", 127)).missing, false);
  assert.equal((await look(async () => false, null)).missing, false);
  assert.equal((await look(async () => { throw new Error("outside every granted read root"); }, null)).missing, false);
});

test("the agents come from herdr-app's list, and change goes round the installed ones", () => {
  const herdr = [
    { key: "gemini", run: ["gemini"], installed: true },
    { key: "claude", run: ["/opt/bin/claude"], installed: true },
    { key: "codex", run: ["codex"], installed: false },
    { key: "agy", run: ["agy"], installed: true },
  ];
  const first = agentsBeforeInstall(herdr, null);
  assert.deepEqual([first.choice.cli, first.choice.run, first.next], ["claude", ["/opt/bin/claude"], "agy"]);
  const second = agentsBeforeInstall(herdr, first.next);
  assert.deepEqual([second.choice.cli, second.choice.prompt_flag, second.next], ["agy", "-i=", "claude"]);
  assert.equal(agentsBeforeInstall(herdr.slice(0, 2), "agy").next, null, "one agent: nothing to change to");
  const none = agentsBeforeInstall(herdr.slice(0, 1), null);
  assert.equal(none.choice, null);
  assert.deepEqual(none.install.map((a) => a.cli), ["claude", "codex", "agy"]);
  assert.deepEqual(agentsBeforeInstall(null, null), { choice: null, install: [], next: null }, "not known yet is not none");
});

// `curl | sh` ends well when the download fails; the tab would close, or say nothing.
test("the installer's tab says it stopped when the download or the script fails, and leaves a shell", () => {
  const dir = mkdtempSync(join(tmpdir(), "sheepdog-installer-"));
  try {
    const program = (name, body) => (writeFileSync(join(dir, name), `#!/bin/sh\n${body}\n`), chmodSync(join(dir, name), 0o755));
    program("shell", "echo SHELL-OPEN");
    const run = (curl) => {
      program("curl", curl);
      const [command, ...args] = installArgv(SHEEPDOG_INSTALLER, "Sheepdog");
      return spawnSync(command, args, { input: "\n", encoding: "utf8", env: { PATH: `${dir}:/usr/bin:/bin`, SHELL: join(dir, "shell") } }).stdout;
    };
    const stopped = "\x1b]0;Sheepdog install stopped\x07";
    const good = run("echo 'echo INSTALLED'");
    assert.ok(good.startsWith("\x1b]0;Installing Sheepdog\x07"));
    assert.match(good, /INSTALLED\nSHELL-OPEN/);
    assert.ok(!good.includes(stopped));
    for (const bad of ["exit 22", "echo 'exit 1'"]) {
      const out = run(bad);
      assert.ok(out.includes(stopped), bad);
      assert.match(out, /SHELL-OPEN/);
    }
  } finally {
    rmSync(dir, { recursive: true });
  }
});

test("the install tab is followed by its title: running, stopped, closed", () => {
  const pane = (terminal, title) => ({ terminal, title, tab: "t" });
  const old = pane("old", "Sheepdog install stopped");
  const pressed = { tab: true, before: ["old"] };
  assert.equal(trackInstalling(pressed, [], [old], 0), pressed, "an earlier try's tab is not this one");
  const running = trackInstalling(pressed, [], [old, pane("new", "Installing Sheepdog")], 0);
  assert.deepEqual([running.terminal, running.ended], ["new", false]);
  assert.equal(trackInstalling(running, [], [pane("new", "Installing Sheepdog")], 0), running);
  assert.equal(trackInstalling(running, [], [pane("new", "Sheepdog install stopped")], 0).ended, true);
  const closed = trackInstalling(running, [], [old], 0);
  assert.equal(closed.ended, true);
  assert.equal(trackInstalling(closed, [], [pane("new", "zsh")], 0).ended, true, "the shell after it is not the installer");
  assert.equal(trackInstalling({ before: [], projects: 0, at: 0, name: "Codex" }, [], [], 30_000).ended, "none", "an agent's press is trackSetup's");
});

test("the prompt, the installer and the agents are the ones the docs and the daemon have", () => {
  const repo = (path) => readFileSync(new URL(`../../../${path}`, import.meta.url), "utf8");
  assert.ok(repo("README.md").split("\n").includes(SETUP_PROMPT));
  assert.ok(repo("docs/install.md").split("\n").includes(`curl -fsSL ${SHEEPDOG_INSTALLER.url} | ${SHEEPDOG_INSTALLER.shell}`));
  const rows = [...repo("internal/factory/setup_agents.go").matchAll(/^\t\{CLI: .*Name: "([^"]+)",(?: PromptFlag: "([^"]+)",)? Install: "([^"]+)"\},$/gm)];
  assert.deepEqual(SETUP_AGENTS.map((a) => [a.name, a.prompt_flag, a.install]), rows.map((r) => r.slice(1, 4)));
});
