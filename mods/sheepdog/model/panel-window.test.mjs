// The panel's window and the docked block share one outbox; the window keeps it
// while it is open. And what the panel draws without a voice. It runs the real
// main.js on stand-ins for herdr-app's modules: `make test-panel`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { register } from "node:module";
import { OUTBOX_KEY, PANEL_WINDOW_FRESH_MS } from "./outbox.js";

const host = (globalThis.herdrHost = { props: {}, shared: new Map() });

// What is drawn: an element keeps its id, its press and its children, and takes
// every other call.
host.el = (...kids) => {
  const own = { kids };
  const el = new Proxy(own, {
    get: (_o, name) => name in own ? own[name] : (...args) => {
      if (name === "id") own.key = args[0];
      else if (name === "on_click") own.press = args[0];
      else if (name === "child") kids.push(args[0]);
      else if (name === "children") kids.push(...args[0]);
      else if (name === "when" && args[0]) args[1](el);
      return el;
    },
  });
  return el;
};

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
    export const exec = async () => ({ code: 1, stdout: "", stderr: "" });
    export const home = () => "/nowhere";
    export const run = (...call) => { host.ran = call; };
    ${inert(["closeOverlay", "focused", "knownAgents", "layout", "nextCommand", "notify", "openOverlay", "panes", "spaces", "theme", "window"])}`,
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

// Every element under `el`, and the words among them.
const all = (el) => [el, ...(el?.kids ?? []).flatMap(all)];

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
