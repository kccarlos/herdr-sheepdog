// Settings shows the daemon's line about the orchestrator (Google's free limit
// was reached). It builds the real ui/settings.js on stand-ins for herdr-app's
// modules: `make test-panel`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { register } from "node:module";
import { emptySettingsForm } from "./settings.js";

// An element that takes any style call and keeps its children.
globalThis.fakeElement = () => {
  const children = [];
  const el = new Proxy({ children }, {
    get: (own, name) => {
      if (name === "kids") return children;
      if (name === "child") return (c) => (children.push(c), el);
      if (name === "children") return (list) => (children.push(...list), el);
      if (name === "when") return (on, then) => (on ? then(el) : el);
      return () => el;
    },
  });
  return el;
};
const make = (names) => names.map((n) => `export const ${n} = globalThis.fakeElement;`).join("\n");
const STAND_INS = { "gpui-kit": make(["div", "image"]), "gpui-base": make(["h_flex", "v_flex", "Input"]) };
register(`data:text/javascript,${encodeURIComponent(`
  const urls = ${JSON.stringify(Object.fromEntries(Object.entries(STAND_INS).map(([name, src]) => [name, `data:text/javascript,${encodeURIComponent(src)}`])))};
  export const resolve = (name, context, next) => (urls[name] ? { url: urls[name], shortCircuit: true } : next(name, context));
`)}`);
const { settingsOverlay } = await import("../ui/settings.js");

const texts = (el) => (typeof el === "string" ? [el] : (el?.kids || []).flatMap(texts));

test("the orchestrator section shows the daemon's notice, and nothing without one", () => {
  const shown = (notice) => {
    const brain = { provider: "gemini", model: "g-1", models_provider: "gemini", models: [{ name: "g-1" }], providers: [{ id: "gemini", label: "Gemini", available: true }], notice };
    const form = { ...emptySettingsForm({ brain: true }), brain };
    return texts(settingsOverlay({}, { form, actions: {} }));
  };
  const notice = "Google's free limit was reached.";
  assert.equal(shown(notice).filter((s) => s === notice).length, 1);
  assert.deepEqual(shown(notice).filter((s) => s !== notice), shown(undefined));
});
