import { test } from "node:test";
import assert from "node:assert/strict";
import { answerWhere, checkValue, confirmLine, editModels, formatCandidates, layout, parseCandidates, proposeRow, readProject, refusalWords, rowView, WHY } from "./projset.js";

const num = { name: "max_running", label: "Agents at once", value: "3", default: "3", min: 1, max: 8, unit: "agents", help: "How many run together.", group: "main" };
const models = { name: "models.worker", label: "Worker", value: "claude/opus/high", default: "claude/opus/high", clis: ["claude", "codex"], models: { codex: ["gpt-6"] }, help: "Writes the code.", group: "main" };
const ask = (name, value, was, status = "open") => ({ id: "a1", project: "p1", status, set: { name, value, was } });

// Row 10: a proposed value never shows as saved. The row keeps the stored
// value until a read of the rows says it changed; the card's value is only
// "Proposed". Catches the view taking ask.set.value as the value, and a
// "Saved" decided before the rows were read again.
test("a proposed value never shows as saved", async () => {
  const open = rowView(num, { ask: ask("max_running", "5", "3") });
  assert.equal(open.value, "3 agents");
  assert.equal(open.proposed, "5 agents");
  assert.ok(open.locked);
  assert.doesNotMatch(open.note, /Saved/);

  // The ask is open, then gone; the rows are read after the asks, in one load.
  const calls = [];
  const http = (asks, rows) => ({
    factoryAsks: async () => (calls.push("asks"), { asks }),
    projectSettings: async () => (calls.push("rows"), { rows }),
  });
  const first = await readProject(http([ask("max_running", "5", "3")], [num]), "p1", null);
  assert.deepEqual(first.notes, {});
  const kept = await readProject(http([], [num]), "p1", first);
  assert.deepEqual(calls.slice(-2), ["asks", "rows"]);
  assert.equal(kept.notes.max_running, "Kept at 3. Nothing changed.");
  const saved = await readProject(http([], [{ ...num, value: "5" }]), "p1", first);
  assert.equal(saved.notes.max_running, "Saved. The engine uses it from now on.");
  assert.equal(rowView(saved.rows[0], {}).value, "5 agents");
  // Still open on the next read: nothing is said yet.
  assert.deepEqual((await readProject(http([ask("max_running", "5", "3")], [num]), "p1", first)).notes, {});
  // A models change says what it changes.
  const m = await readProject(http([], [{ ...models, value: "codex/gpt-6/low" }]), "p1", { ...first, asks: [ask("models.worker", "codex/gpt-6/low", "claude/opus/high")] });
  assert.match(m.notes["models.worker"], /^Saved. The next agent started for this role uses it/);
});

// Catches a value the engine would refuse being sent at all.
test("only a value the row allows is proposed", () => {
  assert.equal(checkValue(num, "5"), "");
  assert.match(checkValue(num, "9"), /From 1 to 8 agents/);
  assert.match(checkValue(num, "two"), /From 1 to 8/);
  const choice = { name: "merge", label: "Merge", value: "pr", default: "pr", allowed: ["pr", "direct", ""] };
  assert.equal(checkValue(choice, ""), "");
  assert.match(checkValue(choice, "push"), /Choose one of/);
  const c = (cli, model, effort = "high") => ({ cli, model, effort });
  assert.equal(checkValue(models, [c("codex", "gpt-6", "low"), c("claude", "opus")]), "");
  assert.match(checkValue(models, [c("agy", "x")]), /cannot use agy/);
  assert.match(checkValue(models, [c("claude", " ")]), /Type a model name/);
  assert.match(checkValue(models, [c("claude", "a,b")]), /cannot hold a comma/);
  assert.equal(checkValue(models, [c("claude", "org/opus")]), ""); // the engine splits on the first and last "/"
  assert.match(checkValue(models, [c("claude", "opus 4")]), /cannot hold spaces/);
  assert.match(checkValue(models, [c("claude", "opus", "max")]), /low, medium or high/);
  assert.match(checkValue(models, []), /at least one/);
});

test("models are written as the engine parses them", () => {
  const list = parseCandidates(" claude/opus/high , codex/gpt-6/low ");
  assert.deepEqual(list, [{ cli: "claude", model: "opus", effort: "high" }, { cli: "codex", model: "gpt-6", effort: "low" }]);
  assert.equal(formatCandidates(list), "claude/opus/high,codex/gpt-6/low");
  assert.equal(rowView(models, {}).value, "claude · opus · high");
  // The editor's presses keep the order the engine tries them in.
  let ed = editModels({ list, sel: 0 }, { up: 1 }, models);
  assert.equal(formatCandidates(ed.list), "codex/gpt-6/low,claude/opus/high");
  ed = editModels(editModels(ed, { remove: 0 }, models), { add: true }, models);
  assert.deepEqual([ed.sel, ed.list.at(-1)], [1, { cli: "claude", model: "", effort: "medium" }]);
});

// The phone's FactorySettingsLayout: main, Models, More settings, Engine.
test("rows are placed as the phone places them", () => {
  const rows = [num, models, { name: "a", label: "A", value: "", default: "", help: "x", group: "Reviews" }, { name: "b", label: "B", value: "", default: "", help: "y", group: "Engine: Timing" }];
  const l = layout(rows);
  assert.deepEqual([l.numbers.map((r) => r.name), l.models.map((r) => r.name)], [["max_running"], ["models.worker"]]);
  assert.deepEqual(l.more.map((s) => [s.title, s.rows.length]), [["Reviews", 1]]);
  assert.deepEqual(l.engine.map((s) => [s.title, s.rows.length]), [["Timing", 1]]);
});

// The engine's refusal in its words and fix; a value already on a card is no
// error. Catches a refusal shown as a bare code, or its fix dropped.
test("a refusal reads as words", () => {
  assert.equal(refusalWords({ code: "unchanged", message: "Tasks at once 6 is already on a card, waiting for the owner's answer." }), "");
  assert.equal(refusalWords({ code: "unchanged", message: "Worker models is already claude/sonnet/medium" }), "Not changed: Worker models is already claude/sonnet/medium");
  assert.equal(refusalWords({ code: "not_launchable", message: "Worker models: codex is not signed in", fix: "codex login" }), "Not changed: Worker models: codex is not signed in Fix: codex login");
});

// A change is proposed, never saved: the engine's card opens or it refuses.
// Catches a draft dropped on a refusal (the typed value lost) or kept after
// the engine took it, and a call to anything but proposeSetting.
test("a refusal keeps the typed value, a proposal clears it", async () => {
  const calls = [];
  const http = (fail) => ({ proposeSetting: async (...args) => { calls.push(args); if (fail) throw Object.assign(new Error("Tasks at once 9: allowed 1–8"), { code: "out_of_range" }); } });
  const ps = { id: "p1", drafts: { max_running: "9" }, errors: {}, editor: null };
  assert.equal(await proposeRow(http(true), ps, num, "9"), false);
  assert.deepEqual([ps.drafts.max_running, ps.errors.max_running], ["9", "Not changed: Tasks at once 9: allowed 1–8"]);
  ps.drafts.max_running = "5";
  assert.equal(await proposeRow(http(false), ps, num, "5"), true);
  assert.equal(ps.drafts.max_running, undefined);
  assert.deepEqual(calls.at(-1), ["p1", "max_running", "5", WHY]);
});

// Under a card: Answer… where Sheepdog.app can take it; "pair a phone or add a
// voice key" only when it is known that nothing can answer.
test("a card says who can answer it", () => {
  const noKey = { keys: { gemini: false }, voice: { provider: "gemini" } };
  assert.equal(answerWhere("answer", { devices: [], setup: noKey }), "app");
  assert.equal(answerWhere(null, { devices: [], setup: noKey }), "none");
  assert.equal(answerWhere(null, { devices: [{ id: "phone" }], setup: noKey }), "elsewhere");
  assert.equal(answerWhere(null, { devices: [], setup: { ...noKey, keys: { gemini: true } } }), "elsewhere");
  assert.equal(answerWhere(null, { devices: [], setup: { ...noKey, voice: { provider: "off" } } }), "none");
  assert.equal(answerWhere(null, { devices: undefined, setup: noKey }), "elsewhere");
  assert.equal(answerWhere("update", {}), "elsewhere");
});

// Trial 2, finding 7: before Change, the window says what confirms a change.
// It names only what can answer a setting card (the owner's proof): never the
// panel or the coordinator, and Sheepdog.app only where it can answer.
test("before Change, the window says what will confirm it", () => {
  const app = confirmLine("app"), elsewhere = confirmLine("elsewhere"), none = confirmLine("none");
  assert.match(app, /Answer… in Sheepdog\.app/);
  for (const line of [app, elsewhere]) assert.match(line, /phone.*voice.*\/factory in a paired browser/);
  // It may show with no phone paired (devices not read yet, or a voice key
  // only), so it never claims one: "a paired phone", not "your".
  for (const line of [app, elsewhere]) assert.doesNotMatch(line, /your/);
  assert.doesNotMatch(elsewhere, /Sheepdog\.app/);
  assert.match(none, /Nothing can confirm it yet/);
  assert.match(none, /Pair a phone or add a voice key/);
  for (const line of [app, elsewhere, none]) assert.doesNotMatch(line, /coordinator|this panel can/i);
  // Trial 2's own case: a Mac with an older Sheepdog.app, no phone and no key.
  assert.match(confirmLine("none", "update"), /get the latest Sheepdog\.app \(brew upgrade --cask kccarlos\/tap\/sheepdog-app\)/);
  assert.doesNotMatch(none, /Sheepdog\.app/, "Linux or a Mac without the app is not told about it");
});
