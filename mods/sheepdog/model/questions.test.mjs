// The open questions and what a tap on an option does: `make test-panel`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { DaemonError } from "../net/http.js";
import { answersInApp, APP_DID_NOT_OPEN, coordinatorPane, whereToAnswer, createAnswers, GONE, labelOf, LINGER_MS, openQuestions, summaryOf } from "./questions.js";
import { deriveStatus } from "./status.js";

const option = (index, label, extra = {}) => ({ index, label, keys: [String(index)], default: index === 1, ...extra });
const question = (id, extra = {}) => ({ id, kind: "answer_prompt", agent: "Codex", summary: "Allow it?", options: [option(1, "Yes"), option(2, "No")], ...extra });

function harness(outcomes, exec = null) {
  let clock = 1000;
  const calls = [];
  let refreshed = 0;
  let n = 0;
  const http = {
    async answer(id, index, key) {
      calls.push({ id, index, key });
      const outcome = outcomes.shift();
      if (outcome instanceof Error) throw outcome;
      return outcome;
    },
  };
  const answers = createAnswers({ http, newKey: () => `k${++n}`, exec, now: () => clock, refresh: async () => { refreshed++; } });
  return { answers, calls, advance: (ms) => { clock += ms; }, refreshed: () => refreshed };
}

test("the open questions are the state's, oldest first; without any, the voice's own", () => {
  const a = question("a");
  const b = question("b");
  assert.deepEqual(openQuestions({ questions: [a, b], pending_action: b }).map((q) => q.id), ["a", "b"]);
  assert.deepEqual(openQuestions({ questions: [], pending_action: b }).map((q) => q.id), ["b"]);
  assert.deepEqual(openQuestions({ questions: [], pending_action: null }), []);
  assert.deepEqual(openQuestions(null), []);
});

test("only a worker's prompt with options is a card", () => {
  const state = { questions: [question("a"), question("b", { kind: "send_instruction" }), question("c", { options: [] }), question("d", { options: undefined })] };
  assert.deepEqual(openQuestions(state).map((q) => q.id), ["a"]);
});

test("its words: the summary, else the spoken summary, else the question", () => {
  assert.equal(summaryOf({ summary: " S ", spoken_summary: "x", question: "y" }), "S");
  assert.equal(summaryOf({ summary: "", spoken_summary: "Spoken", question: "y" }), "Spoken");
  assert.equal(summaryOf({ question: "Q" }), "Q");
  assert.equal(summaryOf({}), "An agent is waiting for your answer.");
  assert.equal(labelOf({ label: "Yes (Recommended)", title: "Yes" }), "Yes");
  assert.equal(labelOf({ label: "No" }), "No");
});

test("a tap posts the option's index and the question's id, with a key, and the card says what was chosen", async () => {
  const h = harness([{ ok: true, spoken: "Sent." }]);
  const q = question("a");
  await h.answers.answer(q, q.options[1]);
  assert.deepEqual(h.calls, [{ id: "a", index: 2, key: "k1" }]);
  const [card] = h.answers.cards({ questions: [q] });
  assert.deepEqual([card.phase, card.outcome, card.spoken], ["answered", "You chose No", "Sent."]);
  assert.equal(h.refreshed(), 1, "the state is asked again");
});

test("while a tap is in flight nothing else sends", async () => {
  const h = harness([{ ok: true }]);
  const [a, b] = [question("a"), question("b")];
  const first = h.answers.answer(a, a.options[0]);
  assert.equal(h.answers.cards({ questions: [a, b] })[0].phase, "sending");
  await h.answers.answer(b, b.options[0]);
  await first;
  assert.deepEqual(h.calls.map((c) => c.id), ["a"]);
});

test("an answered question does not send again", async () => {
  const h = harness([{ ok: true }, { ok: true }]);
  const q = question("a");
  await h.answers.answer(q, q.options[0]);
  await h.answers.answer(q, q.options[1]);
  assert.equal(h.calls.length, 1);
});

test("a stale question is gone (409), the state is asked again and the card says so", async () => {
  const h = harness([new DaemonError("http", "that question is no longer open", 409)]);
  const q = question("a");
  await h.answers.answer(q, q.options[0]);
  const [card] = h.answers.cards({ questions: [] });
  assert.deepEqual([card.phase, card.message], ["gone", GONE]);
  assert.equal(h.refreshed(), 1);
});

test("an error leaves the card open with the reason; nothing answering says to try again", async () => {
  const h = harness([new DaemonError("http", "could not send the keys", 502), new DaemonError("down", "nothing answered"), { ok: true }]);
  const q = question("a");
  await h.answers.answer(q, q.options[0]);
  assert.deepEqual([h.answers.cards({ questions: [q] })[0].phase, h.answers.cards({ questions: [q] })[0].error], ["open", "could not send the keys"]);
  await h.answers.answer(q, q.options[0]);
  assert.match(h.answers.cards({ questions: [q] })[0].error, /did not answer/);
  await h.answers.answer(q, q.options[0]);
  assert.equal(h.answers.cards({ questions: [q] })[0].phase, "answered", "open again, so a retry works");
  assert.equal(new Set(h.calls.map((c) => c.key)).size, 3, "every tap has its own key");
});

test("a settled card stays a moment after the daemon stops listing it, then goes", async () => {
  const h = harness([{ ok: true }]);
  const q = question("a");
  await h.answers.answer(q, q.options[0]);
  const gone = { questions: [] };
  assert.deepEqual(h.answers.cards(gone).map((c) => c.phase), ["answered"]);
  h.advance(LINGER_MS - 1);
  h.answers.prune(gone);
  assert.equal(h.answers.cards(gone).length, 1);
  h.advance(2);
  h.answers.prune(gone);
  assert.deepEqual(h.answers.cards(gone), []);
});

test("the settled card is in front of the questions that are still open", async () => {
  const h = harness([{ ok: true }]);
  const [a, b] = [question("a"), question("b")];
  await h.answers.answer(a, a.options[0]);
  assert.deepEqual(h.answers.cards({ questions: [b] }).map((c) => [c.pending.id, c.phase]), [["a", "answered"], ["b", "open"]]);
});

test("a phase for a question that left while open is forgotten", async () => {
  const h = harness([new DaemonError("http", "x", 502)]);
  const q = question("a");
  await h.answers.answer(q, q.options[0]);
  h.answers.prune({ questions: [] });
  assert.deepEqual(h.answers.getState().phases, {});
});

// A factory question needs the owner's proof, which the panel cannot give: the
// daemon refuses its tap, so the panel must not send one.
test("a factory question sends nothing and stays open", async () => {
  const h = harness([{ ok: true }]);
  const q = question("f", { factory: { project: "p1", kind: "gate" } });
  await h.answers.answer(q, q.options[0]);
  assert.equal(h.calls.length, 0);
  assert.equal(h.answers.cards({ questions: [q] })[0].phase, "open");
});

// Answer… only where a new enough Sheepdog.app runs; an older one ignores the
// link, so its card says to update. On Linux, or before the look, the card
// stays as PR 1 left it. The link names the question and nothing else, and
// the panel sends no answer itself.
test("Answer… opens a new enough Sheepdog.app with the question's id only", async () => {
  const mac = (installed, appVersion) => answersInApp({ platform: "macos", installed, appVersion });
  assert.equal(mac(true, "0.1.42"), "update");
  assert.equal(mac(true, "0.2.25"), "update");
  assert.equal(mac(true, "0.2.26"), "answer"); // the first release after 0.1.42
  assert.equal(mac(true, "0.10.0"), "answer");
  assert.equal(mac(true, null), null);
  assert.equal(mac(null, "0.3.0"), null);
  assert.equal(answersInApp({ platform: "linux", installed: true, appVersion: "0.3.0" }), null);
  // No update is promised: the cask may not have one yet (trial 2, finding 4).
  assert.match(whereToAnswer("update"), /^Get the latest Sheepdog\.app \(brew upgrade --cask kccarlos\/tap\/sheepdog-app\) to answer here/);
  assert.doesNotMatch(whereToAnswer("update"), /Update/);

  const runs = [];
  const h = harness([], async (...args) => { runs.push(args); return { code: 0 }; });
  const q = question("fask-ask 1/x", { factory: { project: "p1", kind: "gate" } });
  await h.answers.openApp(q);
  await h.answers.openApp(question("plain"));
  assert.deepEqual(runs, [["open", ["sheepdog://answer/fask-ask%201%2Fx"]]]);
  assert.equal(h.calls.length, 0);
  assert.equal(h.answers.cards({ questions: [q] })[0].phase, "open");
});

test("when Sheepdog.app does not open, the card says so", async () => {
  const h = harness([], async () => ({ code: 1, stderr: "no app" }));
  const q = question("f", { factory: { project: "p1", kind: "gate" } });
  await h.answers.openApp(q);
  assert.equal(h.answers.cards({ questions: [q] })[0].error, APP_DID_NOT_OPEN);
});

// Trial 2, finding 4: a panel-only user had no route on the start card. Only
// the start card (a project's gate with no task) offers the coordinator's
// terminal, since only "start" counts when typed there; a setting card or a
// task's gate must not. The pane is the running coordinator's, else none, and
// with none the card does not send the user to a terminal that is not there.
test("the start card offers the coordinator's terminal, and no other card does", () => {
  const start = question("s", { factory: { project: "p1", kind: "gate" } });
  const taskGate = question("g", { factory: { project: "p1", kind: "gate", task: "T2" } });
  const setting = question("r", { factory: { project: "p1", kind: "rule" } });
  const stopped = question("s2", { factory: { project: "p2", kind: "gate" } });
  const app = { factory: [{ id: "p1", state: "running", coordinator_pane: "t9" }, { id: "p2", state: "stopped", coordinator_pane: "t4" }] };
  for (const mode of [null, "answer", "update"]) {
    assert.match(whereToAnswer(mode, coordinatorPane(start, app)), /say start in the coordinator's terminal/, String(mode));
    for (const q of [taskGate, setting, stopped]) assert.doesNotMatch(whereToAnswer(mode, coordinatorPane(q, app)), /coordinator/, `${mode} ${q.id}`);
  }
  assert.equal(coordinatorPane(start, app), "t9");
  assert.equal(coordinatorPane(taskGate, app), "");
  assert.equal(coordinatorPane(setting, app), "");
  assert.equal(coordinatorPane(question("s2", { factory: { project: "p2", kind: "gate" } }), app), "", "a stopped project's pane is not shown");
});

test("a question that was put off is not in the panel; the same agent's next one is", () => {
  const q = (id) => ({ id, kind: "answer_prompt", pane_id: "w1:p1", options: [{ index: 1, label: "Yes" }] });
  const agents = [{ pane_id: "w1:p1", state: "blocked", attention: { group: "needs_you", later: { pending_id: "a", until: "2027-01-02T08:00:00Z" } } }];
  assert.deepEqual(openQuestions({ agents, questions: [q("a"), q("b")] }).map((x) => x.id), ["b"]);
  assert.deepEqual(openQuestions({ agents, questions: [q("a")], pending_action: null }), []);
  const away = [{ state: "done", attention: { group: "done", put_away: true } }];
  const up = { daemon: "ok", stream: "up" };
  const status = (app) => deriveStatus({ ...up, app }, undefined);
  assert.deepEqual([status({ agents, questions: [q("a")] }).needsYou, status({ agents: [...agents, ...away], questions: [] }).agentLine], [0, ""]);
});
