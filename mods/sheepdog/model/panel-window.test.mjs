// The panel's window and the docked block share one outbox; the window keeps it
// while it is open. It runs the real main.js on stand-ins for herdr-app's
// modules: `make test-panel`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { register } from "node:module";
import { INSTALLING_KEY, SETUP_PROMPT } from "./missing.js";
import { OUTBOX_KEY, PANEL_WINDOW_FRESH_MS } from "./outbox.js";

const host = (globalThis.herdrHost = { props: {}, shared: new Map(), ran: [], execs: [], execCode: () => 1 });

// Every named import of these modules must exist, so each stand-in lists them.
const inert = (names) => names.map((n) => `export const ${n} = () => ({});`).join("\n");
const STAND_INS = {
  "gpui-kit": `export class View {}\n${inert(["Background", "PathBuilder", "div", "image", "list", "svg", "uniform_list"])}`,
  "gpui-base": `const field = { new: () => ({ set_auto_grow() {}, set_value() {}, value: () => "", on() {}, focus() {}, release() {} }) };
    export const TextareaState = field, InputState = field;
    ${inert(["Input", "Scrollbar", "TextView", "Textarea", "h_flex", "v_flex"])}`,
  herdr: `const host = globalThis.herdrHost;
    export const props = () => host.props;
    export const shared = (key) => host.shared.get(key);
    export const setShared = (key, value) => { host.shared.set(key, value); };
    export const exec = async (command, args) => (host.execs.push([command, ...args].join(" ")), { code: host.execCode(command), stdout: "", stderr: "" });
    export const run = (name, args) => { host.ran.push([name, args]); };
    export const spaces = () => [], panes = () => [];
    export const home = () => "/nowhere";
    ${inert(["closeOverlay", "focused", "knownAgents", "layout", "nextCommand", "notify", "openOverlay", "theme", "window"])}`,
  "fs/promises": "export const exists = async () => false;",
  net: inert(["connect"]),
};
register(`data:text/javascript,${encodeURIComponent(`
  const urls = ${JSON.stringify(Object.fromEntries(Object.entries(STAND_INS).map(([name, src]) => [name, `data:text/javascript,${encodeURIComponent(src)}`])))};
  export const resolve = (name, context, next) => (urls[name] ? { url: urls[name], shortCircuit: true } : next(name, context));
`)}`);
const { default: Sheepdog } = await import("../main.js");

// One copy of the panel, with its 250 ms timer in the test's hands. Its tasks
// (the live stream, checks) never start.
function open(props) {
  host.props = props;
  const ticks = [];
  const cx = { timer: { every: (_ms, fn) => ticks.push(fn) }, focus_handle: () => ({ focus() {}, is_focused: () => false }), spawn() {}, notify() {} };
  const view = new Sheepdog();
  view.init({}, cx);
  return { view, tick: () => ticks.forEach((fn) => fn(cx)) };
}

test("the docked block leaves the outbox to the panel's window for as long as it is open", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: 1_000_000 });
  host.shared.set(OUTBOX_KEY, { entries: [{ key: "k", text: "deploy", at: 1_000_000_000, phase: "queued", error: null, reuseKey: true }] });
  const panel = open({ role: "panel", overlay: "w1", docked: true });
  const { view: block } = open({});
  block.sized = true;
  assert.equal(block.isOutboxOwner(), false, "just opened");
  for (let passed = 0; passed <= 2 * PANEL_WINDOW_FRESH_MS; passed += 250) {
    t.mock.timers.tick(250);
    panel.tick();
    assert.equal(block.isOutboxOwner(), false, `${passed + 250} ms later`);
  }
  await panel.view.close();
  assert.equal(block.isOutboxOwner(), true, "closed");
});

// The panel from herdr.dev on a computer without sheepdog: looking is all it does by itself.
test("without sheepdog nothing runs before a press; then the picked agent opens with the prompt", async () => {
  const { view } = open({});
  const tasks = [];
  const cx = { notify() {}, spawn: (fn) => tasks.push(fn(cx)) };
  Object.assign(host, { ran: [], execs: [], execCode: (command) => (command === "mkdir" ? 0 : 1) });
  assert.deepEqual(view.missingProps(true), { looking: true });
  view.trackMissing(cx);
  await Promise.all(tasks);
  view.welcome.herdr = ["claude", "codex"].map((cli) => ({ key: cli, run: [cli], installed: true }));
  assert.equal(view.missingProps(true).missing, true);
  assert.deepEqual([host.ran, host.execs], [[], ["sh -c command -v sheepdog"]]);

  view.missingProps(true).onChange({}, cx);
  view.missingProps(true).onSetUp({}, cx);
  await Promise.all(tasks);
  assert.deepEqual(host.ran, [["space.new", { name: "Sheepdog setup", argv: ["codex"], task: SETUP_PROMPT, machine: "", folder: "/nowhere/new-project" }]]);
  assert.equal(view.missingProps(true).agent.name, "Codex");

  // Installed, the daemon not up yet: the agent is still at it, so no "isn't running".
  view.missing.missing = false;
  assert.equal(view.missingProps(true).agent.name, "Codex");
  view.store = { getState: () => ({ daemon: "up" }) };
  view.trackMissing(cx);
  assert.equal(host.shared.get(INSTALLING_KEY), null);
  assert.equal(view.missingProps(false), null);
});
