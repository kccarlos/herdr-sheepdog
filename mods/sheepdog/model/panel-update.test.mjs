import assert from "node:assert/strict";
import test from "node:test";
import { layoutNotice, panelUpdateNotice, showsNotice } from "./panel-update.js";

const base = { installed: true, version: "v1.0.0", modified: false, update_available: true, auto_update: true };

test("nothing without panel state, a panel, or a newer one", () => {
  assert.equal(panelUpdateNotice(undefined), null);
  assert.equal(panelUpdateNotice(null), null);
  assert.equal(panelUpdateNotice({ ...base, installed: false }), null);
  assert.equal(panelUpdateNotice({ ...base, update_available: false, modified: true }), null);
});

test("an unchanged panel is updated by the daemon: no notice", () => {
  assert.equal(panelUpdateNotice(base), null);
});

test("a changed panel gets the notice with the setup command", () => {
  const n = panelUpdateNotice({ ...base, modified: true });
  assert.equal(n.title, "A newer panel is available");
  assert.equal(n.command, "sheepdog setup");
  assert.match(n.text, /left as it is/);
  assert.match(n.text, /Run sheepdog setup/);
});

test("with auto update off the notice shows for an unchanged panel too", () => {
  const n = panelUpdateNotice({ ...base, auto_update: false });
  assert.match(n.text, /panel\.auto_update/);
});

test("an older daemon that does not say auto_update counts as on", () => {
  assert.equal(panelUpdateNotice({ installed: true, modified: false, update_available: true }), null);
});

// herdr-app's window changed under an edited Sheepdog layout: said once per
// window, and Use it runs `sheepdog setup --layout`.
test("layoutNotice: once per herdr-app window", () => {
  const panel = { ...base, update_available: false, layout: "newer", layout_base: "abc" };
  const n = layoutNotice(panel, null);
  assert.equal(n.title, "herdr-app has a newer window");
  assert.deepEqual([n.action, n.args, n.seen], ["Use it", ["--layout"], "abc"]);
  assert.equal(layoutNotice(panel, "abc"), null);
  assert.notEqual(layoutNotice({ ...panel, layout_base: "def" }, "abc"), null);
  assert.equal(layoutNotice({ ...base }, null), null);
  assert.equal(layoutNotice({ ...panel, layout: "no_place" }, null).action, undefined);
});

test("notices show to a first-time user too (no voice key yet), not while Sheepdog is down", () => {
  assert.deepEqual(["ok", "setup", "down", "loading"].map(showsNotice), [true, true, false, false]);
});
