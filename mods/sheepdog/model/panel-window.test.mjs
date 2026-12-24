// The panel's window and the docked block share one outbox; the window keeps it
// while it is open. And what the panel draws without a voice, and without
// sheepdog. It runs the real main.js on stand-ins for herdr-app's modules:
// `make test-panel`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { register } from "node:module";
import { INSTALLING_KEY, SETUP_PROMPT } from "./missing.js";
import { OUTBOX_KEY, PANEL_WINDOW_FRESH_MS } from "./outbox.js";
import { createStore } from "./store.js";

const host = (globalThis.herdrHost = { props: {}, shared: new Map(), ran: [], execs: [], execCode: () => 1, spaces: [] });

// What is drawn: an element keeps its id, its press, its tooltip and its
// children, and takes every other call.
host.el = (...kids) => {
  const own = { kids };
  const el = new Proxy(own, {
    get: (_o, name) => name in own ? own[name] : (...args) => {
      if (name === "id") own.key = args[0];
      else if (name === "on_click") own.press = args[0];
      else if (name === "tooltip") own.tip = args[0];
      else if (name === "child") kids.push(args[0]);
      else if (name === "children") kids.push(...args[0]);
      else if (name === "when" && args[0]) args[1](el);
      return el;
    },
  });
  return el;
};

// Every element under `el`, and the words among them.
const all = (el) => [el, ...(el?.kids ?? []).flatMap(all)];
const words = (el) => all(el).filter((x) => typeof x === "string").join("\n");
const find = (el, id) => all(el).find((x) => x?.key === id);

// Every named import of these modules must exist, so each stand-in lists them.
const inert = (names) => names.map((n) => `export const ${n} = () => ({});`).join("\n");
const drawn = (names) => names.map((n) => `export const ${n} = () => globalThis.herdrHost.el();`).join("\n");
const STAND_INS = {
  "gpui-kit": `export class View {}\n${inert(["Background", "PathBuilder"])}\n${drawn(["div", "image", "list", "svg", "uniform_list"])}`,
  "gpui-base": `const field = { new: () => ({ set_auto_grow() {}, set_value() {}, value: () => "", on() {}, focus() {}, release() {} }) };
    export const TextareaState = field, InputState = field;
    export const Textarea = { new: () => globalThis.herdrHost.el("the message box") }, Scrollbar = { vertical: () => globalThis.herdrHost.el() };
    ${inert(["Input", "TextView"])}
    ${drawn(["h_flex", "v_flex"])}`,
  herdr: `const host = globalThis.herdrHost;
    export const props = () => host.props;
    export const shared = (key) => host.shared.get(key);
    export const setShared = (key, value) => { host.shared.set(key, value); };
    export const exec = async (command, args) => (host.execs.push([command, ...args].join(" ")), { code: host.execCode(command), stdout: "", stderr: "" });
    export const run = (name, args) => { host.ran.push([name, args]); };
    export const theme = () => ({ chrome: "#ffffff" }), spaces = () => host.spaces, panes = () => [];
    export const home = () => "/nowhere";
    ${inert(["closeOverlay", "focused", "knownAgents", "layout", "nextCommand", "notify", "openOverlay", "window"])}`,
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

// Buttons that do nothing, and a message box whose sends the daemon refuses.
test("without a voice there is nothing to talk with, one line offers a voice, and typing needs an orchestrator", async () => {
  const { view } = open({});
  view.size = { width: 340, height: 1050 }; // a docked panel of a 1080p screen: the card is inline
  const state = view.store.getState();
  const draw = (voice, brain) => {
    view.store.getState = () => ({ ...state, daemon: "up", app: { voice, brain, questions: [{ id: "q", kind: "answer_prompt", options: [{ index: 1, label: "Yes" }] }] } });
    const els = all(view.render());
    return { els, talk: els.some((e) => e?.key === "voice-talk"), hold: els.some((e) => e?.key === "voice-ptt"), box: els.includes("the message box"), add: els.find((e) => e?.key === "voice-add") };
  };
  const shows = ({ talk, hold, box, add }) => [talk, hold, box, Boolean(add)];
  const none = { mode: "off", no_voice: true };
  assert.deepEqual(shows(draw({ mode: "gemini", status: "connected" }, { provider: "deepseek" })), [true, true, true, false]);
  assert.deepEqual(shows(draw(none, { provider: "deepseek" })), [false, false, true, true]);
  assert.deepEqual(shows(draw({ mode: "off" })), [false, false, false, false], "--voice=off: setup cannot change it");
  const quiet = draw(none);
  assert.deepEqual(shows(quiet), [false, false, false, true]);
  assert.ok(quiet.els.includes("You can also talk to Sheepdog."));
  assert.ok(quiet.els.includes("Yes"), "the question still has its buttons");

  // Enter has no box to go to.
  view.composer = { focus: () => assert.fail("focused a message box that is not there") };
  view.panelFocus = { is_focused: () => true };
  view.onKey({ key: "enter" }, { stop_propagation() {}, notify() {} });

  let done;
  quiet.add.press({}, { spawn: (fn) => { done = fn({ notify() {} }); }, notify() {} });
  await done;
  assert.match(JSON.stringify(host.ran), /"setup"\]/, "Setup itself, not the key prompt");
});

// The panel from herdr.dev on a computer without sheepdog, drawn whole, with the
// daemon refusing connections and a remote space in front.
async function withoutSheepdog() {
  Object.assign(host, { ran: [], execs: [], execCode: (command) => (command === "mkdir" ? 0 : 1), spaces: [{ id: "far", machine: "server", active: true, tabs: [] }] });
  host.shared.clear();
  const { view } = open({});
  const refused = async () => {
    throw Object.assign(new Error("refused"), { kind: "down" });
  };
  view.store = createStore({ http: { state: refused, conversation: refused } });
  await view.store.refresh();
  let tasks = [];
  const cx = { notify() {}, spawn: (fn) => tasks.push(fn(cx)) };
  const settle = async () => {
    while (tasks.length) await Promise.all(tasks.splice(0));
  };
  const press = (id) => find(view.render(), id).press({}, cx);
  assert.match(words(view.render()), /Looking for Sheepdog…/);
  view.trackMissing(cx);
  await settle();
  view.welcome.herdr = ["claude", "codex"].map((cli) => ({ key: cli, run: [cli], installed: true }));
  return { view, cx, press, settle };
}

test("without sheepdog nothing runs before a press; then the picked agent opens, once, with the prompt", async () => {
  const { view, cx, press, settle } = await withoutSheepdog();
  assert.match(words(view.render()), /Sheepdog isn't installed on this computer[^]*~\/new-project/);
  assert.ok(find(view.render(), "start-sheepdog") && find(view.render(), "run-setup"), "the way back, if the look was wrong");
  assert.deepEqual([host.ran, host.execs], [[], ["sh -c command -v sheepdog"]]);

  press("missing-change");
  const setUp = find(view.render(), "missing-setup").press;
  setUp({}, cx);
  setUp({}, cx); // a double press
  await settle();
  assert.deepEqual(host.ran, [["space.new", { name: "Sheepdog setup", argv: ["codex"], task: SETUP_PROMPT, machine: "", folder: "/nowhere/new-project" }]]);
  assert.match(words(view.render()), /Codex is setting it up/);

  host.shared.set(INSTALLING_KEY, { ...host.shared.get(INSTALLING_KEY), space: "s", ended: "quit" });
  press("missing-show");
  assert.deepEqual(host.ran.at(-1), ["space.select", { id: "s" }]);
  view.size = { ...view.size, width: 44 };
  assert.equal(find(view.render(), "rail").tip, "Sheepdog isn't installed");
});

test("Install Sheepdog runs on this computer, and the panel follows it until the daemon answers", async () => {
  const { view, cx, press } = await withoutSheepdog();
  press("missing-install");
  const [[name, args]] = host.ran;
  assert.deepEqual([name, args.machine, args.argv[0]], ["space.new", "", "sh"], "never the remote space in front");
  host.spaces = [...host.spaces, { id: "new", machine: null, tabs: [] }];
  view.trackMissing(cx);
  // The program landed; the installer still asks its questions.
  view.missing.missing = false;
  view.trackMissing(cx);
  assert.match(words(view.render()), /Setting up Sheepdog[^]*The installer is in its own space/);
  assert.equal(find(view.render(), "missing-install"), undefined, "no second install");
  press("missing-show");
  assert.deepEqual(host.ran.at(-1), ["space.select", { id: "new" }]);
  view.store = { getState: () => ({ daemon: "up" }) };
  view.trackMissing(cx);
  assert.equal(host.shared.get(INSTALLING_KEY), null);
});

test("Run setup opens on this computer, and an address on another computer keeps the old screen", async () => {
  const { view, cx, press, settle } = await withoutSheepdog();
  press("run-setup");
  await settle();
  assert.deepEqual(host.ran.map(([name, args]) => [name, args.machine]), [["space.new", ""]], "never the remote space in front");
  view.url = "http://studio:7777";
  view.missing.at = 0;
  view.trackMissing(cx);
  await settle();
  assert.match(words(view.render()), /The Sheepdog daemon isn't running/);
});

test("a second press on Install Claude Code shows the first installer", async () => {
  const { view, cx, press } = await withoutSheepdog();
  view.welcome.herdr = [];
  press("missing-install-claude");
  press("missing-install-claude"); // before its space shows
  host.spaces = [...host.spaces, { id: "new", machine: null, tabs: [] }];
  view.trackMissing(cx);
  press("missing-install-claude");
  assert.deepEqual(host.ran.map(([name]) => name), ["space.new", "space.select"]);
  assert.deepEqual(host.ran[1][1], { id: "new" });
});
