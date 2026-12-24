import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { agentsBeforeInstall, installArgv, SETUP_AGENTS, SETUP_PROMPT, SHEEPDOG_INSTALLER, sheepdogMissing } from "./missing.js";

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
  // A sheepdog the panel cannot see (a custom folder, a short PATH) that was set up before; Homebrew on Linux.
  for (const sign of ["/h/.config/sheepdog/config.toml", "/h/.config/sheepdog/.env", "/home/linuxbrew/.linuxbrew/bin/sheepdog"])
    assert.equal((await look(async (p) => p === sign, 127)).missing, false, sign);
  assert.equal((await look(async () => { throw new Error("outside every granted read root"); }, null)).missing, false);
});

test("a path that cannot be looked at is not missing, though the PATH has no sheepdog", async () => {
  const exists = async () => { throw new Error("outside every granted read root"); };
  const exec = async (command) => ({ code: command === "test" ? 2 : 127 });
  assert.equal(await sheepdogMissing({ exists, exec, home: "/h" }), false);
});

test("the person's own address on another computer is not missing; one on this computer says nothing", async () => {
  const look = (url) => sheepdogMissing({ exists: async () => false, exec: async () => ({ code: 127 }), home: "/h", url });
  for (const url of ["http://studio:7777", "http://192.0.2.4:7777", "https://sheepdog.example", "http://127.0.0.1.example"]) assert.equal(await look(url), false, url);
  for (const url of [undefined, "http://127.0.0.1:7801", "http://localhost:7777/", "http://[::1]:7777"]) assert.equal(await look(url), true, String(url));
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

// `curl | sh` ends well when the download fails; install.sh ends well on a link, also a broken one.
test("the installer's terminal says how it ended: finished, stopped, or a broken link in the way", () => {
  const dir = mkdtempSync(join(tmpdir(), "sheepdog-installer-"));
  try {
    const run = (curl) => {
      writeFileSync(join(dir, "curl"), `#!/bin/sh\n${curl}\n`);
      chmodSync(join(dir, "curl"), 0o755);
      const [command, ...args] = installArgv(SHEEPDOG_INSTALLER);
      return spawnSync(command, args, { input: "\n", encoding: "utf8", env: { PATH: `${dir}:/usr/bin:/bin`, HOME: dir, SHELL: "/bin/sh" } }).stdout;
    };
    assert.match(run("echo 'echo RAN'"), /RAN\n\nThe installer has finished\./);
    for (const bad of ["exit 22", "echo 'exit 1'"]) assert.match(run(bad), /The installer stopped\. The lines above say why\./, bad);
    mkdirSync(join(dir, ".local/bin"), { recursive: true });
    symlinkSync(join(dir, "gone"), join(dir, ".local/bin/sheepdog"));
    const broken = run("echo 'echo RAN'");
    assert.match(broken, /Not installed: .*\/\.local\/bin\/sheepdog is a link to a file that is gone/);
    assert.ok(!broken.includes("RAN"));
  } finally {
    rmSync(dir, { recursive: true });
  }
});

test("the prompt, the installer and the agents are the ones the docs and the daemon have", () => {
  const repo = (path) => readFileSync(new URL(`../../../${path}`, import.meta.url), "utf8");
  assert.ok(repo("README.md").split("\n").includes(SETUP_PROMPT));
  assert.ok(repo("docs/install.md").split("\n").includes(`curl -fsSL ${SHEEPDOG_INSTALLER.url} | ${SHEEPDOG_INSTALLER.shell}`));
  const rows = [...repo("internal/factory/setup_agents.go").matchAll(/^\t\{CLI: .*Name: "([^"]+)",(?: PromptFlag: "([^"]+)",)? Install: "([^"]+)"\},$/gm)];
  assert.deepEqual(SETUP_AGENTS.map((a) => [a.name, a.prompt_flag, a.install]), rows.map((r) => r.slice(1, 4)));
});
