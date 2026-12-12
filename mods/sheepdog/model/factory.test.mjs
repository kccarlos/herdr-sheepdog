import { test } from "node:test";
import assert from "node:assert/strict";
import { board, projects, startArgs, statusLine, stopArgs } from "./factory.js";

const head = (over = {}) => ({ id: "notes", name: "notes", goal: "Make notes fast.", state: "running", counts: { working: 2, done: 1 }, folder: "/Users/me/notes", coordinator_pane: "t9", ...over });

// Which words win when two states are true (docs/dev/design/herdr-app.md, PR 6):
// the phone's order is a question, then a coordinator stuck at a prompt, then the alert, then the counts.
test("the status line: a question beats a stuck coordinator, which beats the alert, which beats the counts", () => {
  const alert = { kind: "quota", cause: "Out of quota until 3:04 PM.", fix: "" };
  const app = (over) => ({ factory: [head({ alert })], agents: [{ pane_id: "t9", state: "blocked" }], questions: [], ...over });
  const line = (a) => statusLine(projects(a)[0]);
  const ask = { id: "fask-1", factory: { project: "notes", kind: "gate" } };
  assert.deepEqual(line(app({ questions: [ask] })), { text: "1 question for you", amber: true });
  assert.deepEqual(line(app({})), { text: "The coordinator is waiting at a prompt. Answer it with the keys.", amber: true });
  // A stopped project's pane is not its coordinator any more: never stuck.
  assert.deepEqual(statusLine(projects({ factory: [head({ alert, state: "stopped" })], agents: [{ pane_id: "t9", state: "blocked" }] })[0]), { text: "Out of quota until 3:04 PM.", amber: false });
  assert.deepEqual(line(app({ agents: [] })), { text: "Out of quota until 3:04 PM.", amber: false });
  assert.deepEqual(line(app({ agents: [], factory: [head()] })), { text: "2 working · 1 of 3 done", amber: false });
  assert.deepEqual(line(app({ agents: [], factory: [head({ counts: {} })] })), { text: "No plan yet", amber: false });
});

// Resume keeps the goal: the stored goal goes to sheepdog factory start byte for byte.
test("Resume starts the folder with the stored goal unchanged; Stop names the folder", () => {
  const goal = 'Ship "offline" edits;\n  then -sync, then $HOME search.  ';
  assert.deepEqual(startArgs(head({ goal, state: "stopped" })), ["factory", "start", "/Users/me/notes", "--goal", goal]);
  assert.deepEqual(stopArgs(head()), ["factory", "stop", "/Users/me/notes"]);
  assert.equal(startArgs(head({ folder: "" })), null);
  assert.equal(startArgs(head({ goal: " " })), null);
});

test("the board: a reviewed queued task is not 'not started'; done is newest first", () => {
  const b = board([
    { ref: "T1", title: "A", stage: "queued", layer: 0, steps: [{ name: "review", state: "done", text: "round 1" }] },
    { ref: "T2", title: "B", stage: "queued", layer: 1, steps: [] },
    { ref: "T3", title: "C", stage: "done", layer: 0, ended_at: "2026-12-10T10:00:00Z", steps: [] },
    { ref: "T4", title: "D", stage: "done", layer: 0, ended_at: "2026-12-11T10:00:00Z", steps: [] },
  ], head());
  assert.deepEqual(b.groups.map((g) => [g.label, g.rows.map((r) => r.ref)]), [["queued", ["T1"]]]);
  assert.deepEqual(b.notStarted.map((r) => r.ref), ["T2"]);
  assert.deepEqual(b.done.map((r) => r.ref), ["T4", "T3"]);
});
