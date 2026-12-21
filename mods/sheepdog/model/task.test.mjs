import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { badgeStep, badgeText, logView, taskPage, TOAST_KEEP, TOAST_KEY, toastPlan } from "./task.js";

// The cases the phone runs too (ios/Tests/SheepdogKitTests/FactoryTaskFixtureTests.swift).
const fixture = JSON.parse(readFileSync(new URL("../../../ios/Tests/Fixtures/factory-task.json", import.meta.url), "utf8"));

for (const c of fixture.cases) {
  test(`shared task case: ${c.name}`, () => {
    const p = taskPage(c.task, c.state, Date.parse(c.now));
    const e = c.expect;
    assert.deepEqual(
      { stage: p.stage, after: p.after, rounds: p.rounds, run: p.run, brief: p.brief, steps: p.steps.map((s) => [s.name, s.word]), last: p.last && { actor: p.last.actor, decision: p.last.decision, why: p.last.why, at: p.last.at } },
      e,
    );
  });
}

// Copies of the panel on one herdr-app: they share one store (herdr's shared()).
function sharedStore() {
  const map = new Map();
  return { get: (k) => map.get(k), set: (k, v) => map.set(k, structuredClone(v)) };
}
// One tick of one copy, as main.js alerts() runs it: what it would toast, with the store it shares.
function tick(store, app) {
  const { toasts, seen, save } = toastPlan(app, store.get(TOAST_KEY));
  if (save) store.set(TOAST_KEY, seen);
  return toasts;
}
const ask = (id, project = "p1") => ({ id, kind: "answer_prompt", options: ["Yes", "No"], summary: `Merge ${id}?`, factory: { project } });
const appWith = (...questions) => ({ factory: [{ id: "p1", name: "notes" }], questions });

// Regression: every copy (docked, window, a hidden one) toasting the same question.
test("one toast per question, not one per copy of the panel", () => {
  const store = sharedStore();
  assert.deepEqual(tick(store, appWith()), [], "first run");
  const docked = tick(store, appWith(ask("fask-1")));
  const windowCopy = tick(store, appWith(ask("fask-1")));
  assert.deepEqual(docked, [{ id: "fask-1", title: "notes asks", body: "Merge fask-1?" }]);
  assert.deepEqual(windowCopy, []);
  // A copy whose /api/state does not have it yet must not make the others toast it again.
  assert.deepEqual(tick(store, appWith()), []);
  assert.deepEqual(tick(store, appWith(ask("fask-1"))), []);
});

test("questions open before the first run are marked, not toasted; an agent's own question is herdr-app's", () => {
  const store = sharedStore();
  assert.deepEqual(tick(store, appWith(ask("fask-1"))), []);
  assert.deepEqual(tick(store, appWith(ask("fask-1"), { id: "q-2", kind: "answer_prompt", options: ["1"], question: "Run it?" })), []);
  assert.deepEqual(tick(store, appWith(ask("fask-1"), ask("fask-3", "gone"))).map((t) => t.title), ["A factory project asks"]);
});

test("the saved ids keep the newest 100, and an open question among them however old", () => {
  const old = Array.from({ length: TOAST_KEEP }, (_, i) => `gone-${i}`);
  const plan = toastPlan(appWith(ask("fask-1"), ask("fask-2")), ["fask-1", ...old]);
  assert.deepEqual(plan.toasts.map((t) => t.id), ["fask-2"]);
  assert.equal(plan.seen.length, TOAST_KEEP);
  assert.ok(plan.seen.includes("fask-1") && plan.seen.includes("fask-2") && !plan.seen.includes("gone-0"));
  assert.deepEqual(toastPlan(appWith(ask("fask-1")), plan.seen).toasts, [], "still open: no second toast");
  assert.equal(toastPlan(appWith(ask("fask-1")), plan.seen).save, false, "nothing new: nothing written");
});

// Copies of the panel sharing one Dock badge: the docked one and the palette's.
test("the badge: no back and forth between copies, and closing one copy does not clear it", () => {
  const store = sharedStore();
  const dock = []; // what reached herdr-app's setBadge
  const copy = (self) => {
    let shown;
    const step = (now, opts) => {
      const s = badgeStep({ shown, copies: store.get("copies"), self, now, ...opts });
      if (s.copies) store.set("copies", s.copies);
      if (s.set !== null) dock.push(`${self}:${(shown = s.set)}`);
    };
    return { tick: (now, count) => step(now, { count }), close: (now) => step(now, { closing: true }) };
  };
  const docked = copy("docked");
  const palette = copy("palette");
  docked.tick(0, "2");
  palette.tick(100, "3"); // a poll ahead
  for (let now = 250; now < 2000; now += 250) {
    docked.tick(now, "2");
    palette.tick(now + 100, "3");
  }
  docked.tick(2000, "3");
  assert.deepEqual(dock, ["docked:2", "palette:3", "docked:3"], "each copy sets it once per change of its own count");
  palette.close(2100);
  assert.deepEqual(dock.slice(3), [], "the docked copy still runs");
  docked.close(2200);
  assert.deepEqual(dock.slice(3), ["docked:"], "the last copy clears it");
});

test("a copy a closing one took for gone sets the badge again", () => {
  assert.deepEqual(badgeStep({ copies: { a: 0 }, self: "b", now: 5000, closing: true }), { set: "", copies: {} });
  assert.equal(badgeStep({ count: "2", shown: "2", copies: {}, self: "a", now: 5100 }).set, "2");
  assert.equal(badgeStep({ count: "2", shown: "2", copies: { a: 5100 }, self: "a", now: 5350 }).set, null);
  assert.equal(badgeStep({ count: "2", shown: "2", copies: { a: 5100 }, self: "a", now: 5350 }).copies, null, "no write every tick");
});

test("the badge counts the open questions and clears at none", () => {
  assert.equal(badgeText(appWith(ask("fask-1"), { id: "q-2", kind: "answer_prompt", options: ["1"] })), "2");
  assert.equal(badgeText(appWith()), "");
  assert.equal(badgeText(null), "");
});

// The web's log words (web/factory/log.js, board FactoryWebLog): the daemon sends the oldest
// first; the log shows the newest first, a heading per day, the mark's word, and "you" for the owner.
test("the log: newest first, a heading per day, marks and you", () => {
  const at = (d, h, m) => new Date(2026, 10, d, h, m).toISOString();
  const now = new Date(2026, 10, 24, 15, 0).getTime();
  const lines = [
    { at: at(22, 9, 5), by: "engine", decision: "planned 8 tasks" },
    { at: at(23, 21, 30), by: "owner", kind: "yours", decision: "started", why: "A notes page" },
    { at: at(24, 12, 50), by: "coordinator", task: "T5", kind: "needs_decision", decision: "opened a recap" },
    { at: at(24, 13, 41), by: "owner", task: "T6", decision: "answered", why: "Keep it" },
    { at: at(24, 13, 58), by: "engine", task: "T2", kind: "merged", decision: "merged PR #7" },
  ];
  const row = (r) => r.day ?? [r.time, r.mark, r.by, r.task, r.decision, r.why].map((x) => x ?? "·").join(" ");
  assert.deepEqual(logView({ lines }, { now }).rows.map(row), [
    "Today, Tuesday 24 November",
    "13:58 merged engine T2 merged PR #7 ·",
    "13:41 · you T6 answered Keep it",
    "12:50 held up coordinator T5 opened a recap ·",
    "Yesterday, Monday 23 November",
    "21:30 you · · started A notes page",
    "Sunday 22 November",
    "09:05 · engine · planned 8 tasks ·",
  ]);
  assert.equal(logView({ lines }, { now, forTask: true }).rows[1].task, null, "the task page leaves the task out");
});

test("the last decision says when, as the phone's page does", () => {
  const now = new Date(2026, 10, 25, 15, 0).getTime();
  const page = (at) => taskPage({ ref: "T1", last_actor_decision: { by: "coordinator", decision: "sent back", at } }, "running", now).last.when;
  assert.equal(page(new Date(2026, 10, 25, 11, 5).toISOString()), "Today, 11:05");
  assert.equal(page(new Date(2026, 10, 22, 9, 30).toISOString()), "Sunday 22 November, 09:30");
  assert.equal(page(undefined), null);
});

test("a failed read keeps the last good log, with the error above it", () => {
  const good = logView({ lines: [{ at: "2026-11-24T10:00:00Z", by: "engine", decision: "d" }] }, {});
  const failed = logView(null, { error: "nothing answered", last: good });
  assert.deepEqual(failed.rows, good.rows);
  assert.equal(failed.error, "Can't load the log. Trying again. nothing answered");
  assert.deepEqual(logView(null, { error: "again", last: failed }).rows, good.rows, "a second failure still keeps it");
});

test("the log's empty and error words", () => {
  assert.equal(logView({ lines: [] }, {}).empty, "Nothing logged yet.");
  assert.equal(logView({ lines: [] }, { forTask: true }).empty, "Nothing logged for this task yet.");
  assert.equal(logView({ lines: [], has_observations: true }, {}).empty, "Nothing but routine checks yet.");
  assert.equal(logView({ lines: [], has_observations: true }, {}).showRoutine, true);
  assert.equal(logView({ lines: [], has_observations: true }, { observations: true }).empty, "Nothing logged yet.");
  assert.equal(logView(null, { error: "nothing answered" }).error, "Can't load the log. Trying again. nothing answered");
  assert.equal(logView({ lines: Array.from({ length: 100 }, () => ({ at: "x", by: "engine", decision: "d" })) }, {}).more, "The newest 100 lines.");
});
