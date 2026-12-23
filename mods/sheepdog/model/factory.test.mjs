import { test } from "node:test";
import assert from "node:assert/strict";
import { actions, barNote, board, boardDue, emptyNote, factoryJump, failureNote, projects, startArgs, statusLine, stopArgs, timedOut } from "./factory.js";

const head = (over = {}) => ({ id: "notes", name: "notes", goal: "Make notes fast.", state: "running", counts: { working: 2, done: 1 }, folder: "/Users/me/notes", coordinator_pane: "t9", ...over });

// Which words win when two states are true (dev/design/0018-herdr-app.md, PR 6):
// the phone's order is a question, then a coordinator stuck at a prompt, then the alert, then the counts.
test("the status line: a question beats a stuck coordinator, which beats the alert, which beats the counts", () => {
  const alert = { kind: "quota", cause: "Out of quota until 3:04 PM.", fix: "" };
  const app = (over) => ({ factory: [head({ alert })], agents: [{ pane_id: "t9", state: "blocked" }], questions: [], ...over });
  const line = (a) => statusLine(projects(a)[0]);
  const ask = { id: "fask-1", factory: { project: "notes", kind: "gate" } };
  assert.deepEqual(line(app({ questions: [ask] })), { text: "1 question for you", amber: true });
  assert.deepEqual(line(app({})), { text: "The coordinator is waiting at a prompt. Answer it with the keys.", amber: true });
  // A stopped project's pane is not its coordinator any more: never stuck.
  assert.deepEqual(statusLine(projects({ factory: [head({ alert, state: "stopped" })], agents: [{ pane_id: "t9", state: "blocked" }] })[0]), { text: "Out of quota until 3:04 PM.", amber: false, fix: null });
  assert.deepEqual(line(app({ agents: [] })), { text: "Out of quota until 3:04 PM.", amber: false, fix: null });
  // An alert with a fix is amber and says the fix, as the phone's "Fix: …".
  assert.deepEqual(line(app({ agents: [], factory: [head({ alert: { kind: "disk", cause: "The disk is full.", fix: "free 5 GB" } })] })), { text: "The disk is full.", amber: true, fix: "Fix: free 5 GB" });
  assert.deepEqual(line(app({ agents: [], factory: [head()] })), { text: "2 working · 1 of 3 done", amber: false });
  assert.deepEqual(line(app({ agents: [], factory: [head({ counts: {} })] })), { text: "No plan yet", amber: false });
});

test("a running project with no tasks asks for start, unless a plan already was the start", () => {
  assert.equal(emptyNote(head()), "The coordinator plans when you say start.");
  assert.equal(emptyNote(head({ goal: "Search the docs", plan: "pln-1" })), "The coordinator plans from your plan. You do not need to say start.");
  assert.equal(emptyNote(head({ blocked: true })), "It goes on by itself when this is solved.");
  assert.equal(emptyNote(head({ plan: "pln-1", state: "stopped" })), "The coordinator has not planned this project yet.");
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

// The phone's words and buttons per state (FactoryProjectBoard barNote, canStop, canChangeGoal).
test("the board's note and buttons: stopped, finished with and without a live agent, starting, no folder", () => {
  const item = (over, pane = "") => ({ ...projects({ factory: [head(over)] })[0], pane });
  const row = (it, live) => [barNote(it, live), actions(it, live)];
  assert.deepEqual(row(item({ state: "stopped" }), false), ["Stopped. No agent is running. Resume goes on with the same goal.", { stop: false, resume: true, goal: true }]);
  assert.deepEqual(row(item({ state: "finished" }), false), ["Finished. To go on, reopen it with a new goal.", { stop: false, resume: false, goal: true }]);
  assert.deepEqual(row(item({ state: "finished" }), true), ["Finished. An agent is still running.", { stop: true, resume: false, goal: true }]);
  assert.deepEqual(row(item({}), false), ["The coordinator is starting. Its terminal opens on the project's page.", { stop: true, resume: false, goal: true }]);
  assert.equal(barNote(item({ alert: { kind: "disk", cause: "full" } })), null, "an alert that stops the coordinator says why instead");
  assert.equal(barNote(item({ goal_undelivered: true }, "t9")), "The coordinator did not get the new goal. Give it the goal again.");
  assert.equal(barNote(item({}, "t9")), null);
  assert.deepEqual(actions(item({ folder: "" })), { stop: false, resume: false, goal: false });
});

test("a refused start shows every failed check, not only the last", () => {
  const out = "sheepdog factory start: not starting; fix these first:\nFAIL github remote — fix: add one\nFAIL tests — fix: add a test\n";
  assert.equal(failureNote(out, "Resume"), "Not started: a start check failed. Fix it, then press Resume again.\nFAIL github remote — fix: add one\nFAIL tests — fix: add a test");
  assert.equal(failureNote("sheepdog factory stop: no such project\n", "Stop"), "sheepdog factory stop: no such project");
  // A Stop that prints two lines is not a refused start.
  assert.equal(failureNote("sheepdog factory stop: failed\nhc: socket gone\n", "Stop"), "sheepdog factory stop: failed\nhc: socket gone");
});

// herdr-app 0.1.21's own words for an exec that ran out of time (its binary's strings).
test("an exec timeout is told from a missing program", () => {
  assert.equal(timedOut(new Error("/Users/me/.local/bin/sheepdog took longer than 180 s and was stopped")), true);
  assert.equal(timedOut(new Error("sheepdog took longer than 180 s on mini and was stopped")), true);
  assert.equal(timedOut(new Error("No such file or directory (os error 2)")), false);
});

test("the board is asked again for another project, 2 s after a state change, else every 15 s", () => {
  const app = {};
  const d = { id: "notes", at: 1000, app };
  assert.equal(boardDue(d, "blog", app, 1001), true);
  assert.equal(boardDue(d, "notes", app, 15999), false);
  assert.equal(boardDue(d, "notes", app, 16000), true);
  assert.equal(boardDue(d, "notes", {}, 2500), false, "a burst of changes waits");
  assert.equal(boardDue(d, "notes", {}, 3001), true);
});

// With both mods installed the Factory tab is a jump: a second press must show
// the factory tab already open, not stack another one.
test("the Factory tab jump: an open factory pane is shown again, else one new tab", () => {
  const terminal = { pane: "p1", terminal: "t1", tab: "a" };
  assert.deepEqual(factoryJump([terminal]), { name: "tab.new", args: { mod: "sheepdog-factory", name: "Factory" } });
  assert.deepEqual(factoryJump([terminal, { pane: "p2", terminal: null, mod: "sheepdog-factory", tab: "b" }]), { name: "pane.focus", args: { pane: "p2" } });
});
