// The overlays' handlers never use a click's cx after it returned:
// `make test-panel`. herdr reports "cx is no longer valid" when a handler
// keeps its cx across an await; the fake below does the same.
import { test } from "node:test";
import assert from "node:assert/strict";
import * as actions from "./overlay-actions.js";
import { brainProviderGroups, emptySettingsForm, phoneAccess, phoneQuestion, sectionSummary, settingsLoaded, updateNotice } from "./settings.js";

// A cx for one host call: valid until the call returns. `spawn` hands its
// body an async context that stays valid across awaits.
function clickCx(log) {
  const cx = {
    valid: true,
    notify() {
      if (!cx.valid) throw new Error("cx is no longer valid: it was captured during an earlier call and used later.");
      log.notifies++;
    },
    spawn(body) {
      const acx = { notify: () => { log.notifies++; log.async++; }, sleep: async () => {}, spawn: (b) => b(acx) };
      const task = Promise.resolve().then(() => body(acx));
      log.tasks.push(task);
      return task;
    },
  };
  return cx;
}

// Runs a handler the way herdr does: with a fresh cx, then the call returns
// and that cx is stale; waits for every task it started.
async function click(log, handler) {
  const cx = clickCx(log);
  try {
    handler(cx);
  } finally {
    cx.valid = false;
  }
  await Promise.all(log.tasks);
  // Tasks that started tasks.
  await new Promise((r) => setTimeout(r, 0));
  await Promise.all(log.tasks);
}

const brain = {
  provider: "gemini",
  model: "g-2",
  models_provider: "gemini",
  models: [{ name: "g-1" }, { name: "g-2" }],
  providers: [{ id: "gemini", label: "Gemini", available: true }, { id: "claude", label: "Claude", available: true }],
};

function fakeHost() {
  const calls = [];
  let setup = { boot: "b0", phone: { enabled: true } };
  const ok = (name, value) => async (...args) => {
    calls.push([name, ...args]);
    await new Promise((r) => setTimeout(r, 1));
    return typeof value === "function" ? value(...args) : value;
  };
  const host = {
    http: {
      state: ok("state", {}),
      voiceProviders: ok("voiceProviders", { provider: "a", providers: [{ id: "a" }, { id: "b" }] }),
      brainModels: ok("brainModels", (id) => ({ ...brain, models_provider: id || "gemini", models: [{ name: "c-1" }] })),
      settings: ok("settings", { languages: ["en"], chattiness: "normal", levels: ["quiet", "normal"], language_options: [{ code: "en" }, { code: "de" }] }),
      devices: ok("devices", [{ id: "d1", name: "Phone" }]),
      setVoiceProvider: ok("setVoiceProvider", (id) => ({ provider: id, providers: [{ id }] })),
      setBrainModel: ok("setBrainModel", (provider, model) => ({ ...brain, provider, model, models_provider: provider })),
      setSettings: ok("setSettings", (patch) => ({ language_options: [], levels: [], chattiness: "normal", languages: [], ...patch })),
      removeDevice: ok("removeDevice", {}),
      pair: ok("pair", { link: "sheepdog://x" }),
      pairQR: ok("pairQR", { rows: [] }),
      agents: ok("agents", []),
      reset: ok("reset", {}),
      renameDevice: ok("renameDevice", (id, name) => ({ id, name })),
      setupState: ok("setupState", () => setup),
      setPhone: ok("setPhone", (enabled) => ((setup = { boot: "b1", phone: { enabled } }), { ok: true, restarting: true })),
      installUpdate: ok("installUpdate", { current: "0.1.46", latest: "0.1.47", state: "installing" }),
      recentEvents: ok("recentEvents", []),
      setupChecks: ok("setupChecks", { checks: [{ name: "gemini key", status: "fail", detail: "rejected", fix: "run: sheepdog setup --terminal" }, { name: "herdr", status: "ok", detail: "" }] }),
    },
    settingsForm: settingsLoaded(settingsLoaded(emptySettingsForm(), "brain", brain), "devices", [{ id: "d1", name: "Phone" }]),
    pairForm: { loading: true, error: "", link: "", matrix: null },
    agentForm: { loading: true, error: "", agent: null },
    agentName: "x",
    resetForm: { busy: false, error: "" },
    resetKey: "k1",
    newResetKey: () => "k2",
    closed: 0,
    closeOverlaySelf() { this.closed++; },
    exec: async () => ({ code: 0, stdout: "", stderr: "" }),
    platform: () => "macos",
    base: "http://127.0.0.1:7777",
  };
  host.settingsForm = { ...host.settingsForm, settings: { languages: ["en"], chattiness: "quiet", levels: ["quiet", "normal"], language_options: [{ code: "en" }, { code: "de" }] }, voice: { provider: "a", providers: [{ id: "a" }, { id: "b" }] } };
  return { host, calls };
}

const handlers = {
  loadSettings: (h, cx) => actions.loadSettings(h, cx),
  chooseVoiceProvider: (h, cx) => actions.chooseVoiceProvider(h, "b", cx),
  chooseVoiceModel: (h, cx) => actions.chooseVoiceModel(h, "a", "a-2", cx),
  chooseBrainModel: (h, cx) => actions.chooseBrainModel(h, "gemini", "g-1", cx),
  chooseBrainModelOtherProvider: (h, cx) => actions.chooseBrainModel(h, "claude", "c-1", cx),
  toggleBrainRow: (h, cx) => actions.toggleBrainRow(h, "claude", cx),
  chooseChattiness: (h, cx) => actions.chooseChattiness(h, "normal", cx),
  setLanguages: (h, cx) => actions.setLanguages(h, ["en", "de"], cx),
  addLanguage: (h, cx) => actions.addLanguage(h, "de", cx),
  removeLanguage: (h, cx) => actions.removeLanguage(h, "en", cx),
  moveLanguage: (h, cx) => actions.moveLanguage(h, "en", 1, cx),
  askRemoveDevice: (h, cx) => actions.askRemoveDevice(h, "d1", cx),
  cancelRemoveDevice: (h, cx) => actions.cancelRemoveDevice(h, cx),
  removeDevice: (h, cx) => actions.removeDevice(h, "d1", cx),
  toggleSettingsSection: (h, cx) => actions.toggleSettingsSection(h, "brain", cx),
  loadPair: (h, cx) => actions.loadPair(h, cx, true),
  turnOnPhone: (h, cx) => actions.turnOnPhone(h, cx),
  loadAgent: (h, cx) => actions.loadAgent(h, cx),
  resetConversation: (h, cx) => actions.resetConversation(h, cx),
  startRename: (h, cx) => actions.startRename(h, "d1", cx),
  cancelRename: (h, cx) => actions.cancelRename(h, cx),
  saveRename: (h, cx) => actions.saveRename(h, "d1", "Kitchen", cx),
  setPhoneAccess: (h, cx) => actions.setPhoneAccess(h, false, cx),
  askPhoneAccess: (h, cx) => actions.askPhoneAccess(h, cx),
  installUpdate: (h, cx) => actions.installUpdate(h, cx),
  loadChecks: (h, cx) => actions.loadChecks(h, cx),
};

test("every exported handler is covered below", () => {
  const exported = Object.keys(actions).filter((n) => !["words", "setSettings"].includes(n)).sort();
  const covered = new Set(Object.keys(handlers).map((n) => n.replace(/OtherProvider$/, "")));
  assert.deepEqual(exported.filter((n) => !covered.has(n)), []);
});

for (const [name, handler] of Object.entries(handlers)) {
  test(`${name} never touches a click's cx after the call returned`, async () => {
    const { host } = fakeHost();
    const log = { notifies: 0, async: 0, tasks: [] };
    // A stale cx throws inside the task, which would reject it.
    await click(log, (cx) => handler(host, cx));
    assert.ok(log.notifies > 0, "the view was told to redraw");
  });
}

test("a handler that waits finishes its work with the spawned context", async () => {
  const { host, calls } = fakeHost();
  const log = { notifies: 0, async: 0, tasks: [] };
  await click(log, (cx) => actions.chooseBrainModel(host, "claude", "c-1", cx));
  assert.deepEqual(calls[0], ["setBrainModel", "claude", "c-1"]);
  assert.ok(log.async > 0, "the answer was drawn through the spawned cx");
  assert.equal(host.settingsForm.brain.provider, "claude");
  assert.equal(host.settingsForm.brainOpen, "");
  assert.equal(host.settingsForm.busy, "");
  assert.equal(host.settingsForm.notice, "Orchestrator changed.");
});

test("a failed request shows its words through the spawned context too", async () => {
  const { host } = fakeHost();
  host.http.setVoiceProvider = async () => { throw new Error("no key"); };
  const log = { notifies: 0, async: 0, tasks: [] };
  await click(log, (cx) => actions.chooseVoiceProvider(host, "b", cx));
  assert.equal(host.settingsForm.errors.voice, "no key");
  assert.equal(host.settingsForm.busy, "");
});

// Catches a picked voice model left out of the PUT (the daemon then keeps
// the old one), the current model sent again (a needless test sentence) and
// a refused model losing the list.
test("a voice model goes into the PUT; the current one is not sent again", async () => {
  const { host, calls } = fakeHost();
  const voice = { provider: "a", model: "a-1", providers: [{ id: "a", model: "a-1", models: [{ id: "a-1", default: true }, { id: "a-2" }] }, { id: "b" }] };
  host.settingsForm = { ...host.settingsForm, voice };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.chooseVoiceModel(host, "a", "a-1", cx));
  assert.deepEqual(calls.filter((c) => c[0] === "setVoiceProvider"), [], "the model in use is not sent again");

  host.http.setVoiceProvider = async () => { throw new Error("gemini/a-2 did not say a test sentence; pick another model"); };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.chooseVoiceModel(host, "a", "a-2", cx));
  assert.match(host.settingsForm.errors.voice, /pick another model/);
  assert.equal(host.settingsForm.voice, voice, "a refused model leaves the list as it was");

  const sent = [];
  host.http.setVoiceProvider = async (...args) => { sent.push(args); return { ...voice, model: "a-2" }; };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.chooseVoiceModel(host, "a", "a-2", cx));
  assert.deepEqual(sent, [["a", "a-2"]]);
  assert.equal(host.settingsForm.voice.model, "a-2");
  assert.equal(host.settingsForm.notice, "Voice model changed.");
});

test("opening another provider's row fetches its models once", async () => {
  const { host, calls } = fakeHost();
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.toggleBrainRow(host, "claude", cx));
  assert.equal(host.settingsForm.brainOpen, "claude");
  assert.deepEqual(calls.filter((c) => c[0] === "brainModels"), [["brainModels", "claude"]]);
  assert.equal(host.settingsForm.brainCatalogs.claude.models[0].name, "c-1");
  // Close, then open again: the list is already here.
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.toggleBrainRow(host, "claude", cx));
  assert.equal(host.settingsForm.brainOpen, "");
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.toggleBrainRow(host, "claude", cx));
  assert.equal(calls.filter((c) => c[0] === "brainModels").length, 1);
});

test("New conversation closes its window when it worked, and a failed key is replaced", async () => {
  const { host } = fakeHost();
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.resetConversation(host, cx));
  assert.equal(host.closed, 1);
  host.resetForm = { busy: false, error: "" };
  host.http.reset = async () => { throw new Error("busy"); };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.resetConversation(host, cx));
  assert.equal(host.resetForm.error, "busy");
  assert.equal(host.resetKey, "k2");
});

test("switching provider reloads the catalog: the answer lists nothing cached, so rows and summary follow the refetch", async () => {
  const { host, calls } = fakeHost();
  host.settingsForm = { ...host.settingsForm, brainOpen: "claude", brainCatalogs: { claude: { models: [{ name: "stale" }], error: "", loading: false } } };
  // What the daemon answers: the new provider's cache is empty the first time.
  host.http.setBrainModel = async (provider, model) => (calls.push(["setBrainModel", provider, model]), { ...brain, provider, model, models_provider: provider, models: [] });
  host.http.brainModels = async (id) => {
    calls.push(["brainModels", id]);
    return { ...brain, provider: "claude", model: "c-1", models_provider: "claude", models: [{ name: "c-1", display_name: "Claude One" }, { name: "c-2", display_name: "Claude Two" }], providers: [{ id: "gemini", label: "Gemini", available: true }, { id: "claude", label: "Claude", available: true }] };
  };
  const log = { notifies: 0, async: 0, tasks: [] };
  await click(log, (cx) => actions.chooseBrainModel(host, "claude", "c-1", cx));
  assert.deepEqual(calls.map((c) => c[0]), ["setBrainModel", "brainModels"], "the catalog is asked for again, for the current provider");
  assert.equal(calls[1][1], undefined);
  assert.deepEqual(host.settingsForm.brain.models.map((m) => m.name), ["c-1", "c-2"]);
  assert.equal(host.settingsForm.brainOpen, "");
  assert.deepEqual(host.settingsForm.brainCatalogs, {}, "a list fetched earlier is not kept beside the daemon's");
  assert.equal(sectionSummary(host.settingsForm, "brain"), "Claude One");
  const groups = brainProviderGroups(host.settingsForm.brain, host.settingsForm.brainCatalogs, "claude");
  assert.deepEqual(groups.map((g) => [g.id, g.current, g.summary]), [["gemini", false, "Available"], ["claude", true, "Claude One"]]);
  assert.deepEqual(groups[1].models.map((m) => [m.name, m.selected]), [["c-1", true], ["c-2", false]]);
  assert.equal(host.settingsForm.busy, "");
  assert.equal(host.settingsForm.notice, "Orchestrator changed.");
});

test("the catalog refetch is dropped when it fails or the choice has moved on", async () => {
  const failing = fakeHost();
  failing.host.http.brainModels = async () => { throw new Error("offline"); };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.chooseBrainModel(failing.host, "claude", "c-1", cx));
  assert.equal(failing.host.settingsForm.brain.provider, "claude", "the change's own answer stays");
  assert.equal(failing.host.settingsForm.errors.brain, "");

  const moved = fakeHost();
  moved.host.http.brainModels = async () => {
    moved.host.settingsForm = settingsLoaded(moved.host.settingsForm, "brain", { ...brain, provider: "gemini", model: "g-1" });
    return { ...brain, provider: "claude", model: "c-1", models_provider: "claude", models: [{ name: "c-1" }] };
  };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.chooseBrainModel(moved.host, "claude", "c-1", cx));
  assert.equal(moved.host.settingsForm.brain.provider, "gemini", "a late answer for the old choice is not shown");
});

test("phone access off: no code is asked; Turn on phone access posts once, then shows the code", async () => {
  const { host, calls } = fakeHost();
  let on = false;
  host.http.pair = async () => (calls.push(["pair"]), on ? { link: "sheepdog://y" } : { addresses: [], error: "loopback only", phone_access_off: true });
  const save = host.http.setPhone;
  host.http.setPhone = async (enable) => ((on = enable), save(enable));
  const cx = { notify() {}, sleep: async () => {}, spawn: (body) => body(cx) };
  await actions.loadPair(host, cx, false);
  assert.equal(host.pairForm.phoneOff, true);
  assert.equal(calls.some((c) => c[0] === "pairQR"), false);
  await actions.turnOnPhone(host, cx);
  assert.equal(calls.filter((c) => c[0] === "setPhone").length, 1);
  assert.equal(host.pairForm.link, "sheepdog://y");
  assert.deepEqual(host.pairForm.matrix, { rows: [] });
});

// Row 9 of dev/design/0018-herdr-app.md: a change the daemon refuses keeps what
// was there and says why, in plain words. Catches a change shown before the daemon
// took it, a reason that is dropped, and a file path shown to the person.
test("a refused change shows the reason and the old value", async () => {
  const refuse = (message, status = 400) => async () => {
    throw Object.assign(new Error(message), { kind: "http", status });
  };
  const cases = [
    {
      http: { renameDevice: refuse("the name is too long") },
      run: (h, cx) => actions.saveRename(h, "d1", "Kitchen", cx),
      reason: (f) => f.errors.devices,
      want: "Sheepdog could not save that: the name is too long",
      old: (f) => [f.devices[0].name, f.renaming],
      was: ["Phone", "d1"],
    },
    {
      http: { removeDevice: refuse("could not write devices.json", 500) },
      run: (h, cx) => actions.removeDevice(h, "d1", cx),
      reason: (f) => f.errors.devices,
      want: "Sheepdog could not save that: could not write devices.json",
      old: (f) => f.devices.map((d) => d.name),
      was: ["Phone"],
    },
    {
      http: { setPhone: refuse("open /Users/someone/.config/sheepdog/.env-1: permission denied", 500) },
      run: (h, cx) => actions.setPhoneAccess(h, false, cx),
      reason: (f) => f.errors.devices,
      want: "Sheepdog could not save that: permission denied",
      old: (f) => phoneAccess(f),
      was: true,
    },
    {
      http: { setPhone: refuse("bad body: unexpected EOF") },
      run: (h, cx) => actions.setPhoneAccess(h, true, cx),
      before: { setup: { phone: { enabled: false } } },
      reason: (f) => f.errors.devices,
      want: "Sheepdog could not save that: bad body: unexpected EOF",
      old: (f) => phoneAccess(f),
      was: false,
    },
    {
      http: { installUpdate: refuse("no newer release", 409) },
      run: (h, cx) => actions.installUpdate(h, cx),
      reason: (f) => updateNotice(f.state.update).text,
      want: "The update to sheepdog 0.1.47 did not finish: no newer release.",
      old: (f) => sectionSummary(f, "updates"),
      was: "0.1.46 · update did not finish",
    },
  ];
  for (const c of cases) {
    const { host } = fakeHost();
    Object.assign(host.http, c.http);
    host.settingsForm = {
      ...host.settingsForm,
      renaming: "d1",
      setup: { phone: { enabled: true } },
      state: { update: { current: "0.1.46", latest: "0.1.47", available: true, can_install: true } },
      ...c.before,
    };
    await click({ notifies: 0, async: 0, tasks: [] }, (cx) => c.run(host, cx));
    assert.equal(c.reason(host.settingsForm), c.want);
    assert.deepEqual(c.old(host.settingsForm), c.was, c.want);
    assert.equal(host.settingsForm.busy, "");
  }
});

// Let phones connect restarts Sheepdog and opens or closes it to the network, so
// it asks first, as Remove does. Catches a single press changing it.
test("Let phones connect asks first, in plain words, both ways", async () => {
  for (const on of [true, false]) {
    const { host, calls } = fakeHost();
    host.settingsForm = { ...host.settingsForm, setup: { phone: { enabled: !on } } };
    await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.askPhoneAccess(host, cx));
    assert.equal(calls.length, 0);
    assert.match(phoneQuestion(host.settingsForm), on ? /network.*paired devices.*restarts/ : /phones.*lose Sheepdog.*restarts/);
    await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.setPhoneAccess(host, on, cx));
    assert.deepEqual(calls.filter((c) => c[0] === "setPhone"), [["setPhone", on]]);
    assert.equal(phoneQuestion(host.settingsForm), "");
    assert.equal(phoneAccess(host.settingsForm), on);
    assert.equal(host.settingsForm.notice, on ? "Phones can connect now." : "Only this computer can reach Sheepdog now.");
  }
});

// Catches "Only this computer can reach Sheepdog" said before the restarted
// daemon reports it: its old self and the gap are waited out, and a bind in its
// environment that keeps access as it was is the reason shown, here and in Pair.
test("phone access that Sheepdog comes back without is said, with the reason", async () => {
  const run = async (enabled, act) => {
    const { host } = fakeHost();
    const before = { boot: "b0", phone: { enabled } };
    const answers = [before, before, null, { boot: "b1", phone: { enabled } }];
    host.http.setupState = async () => answers.shift() ?? Promise.reject(new Error("restarting"));
    host.settingsForm = { ...host.settingsForm, setup: before };
    await click({ notifies: 0, async: 0, tasks: [] }, (cx) => act(host, cx));
    assert.equal(answers.length, 0);
    return host;
  };
  const off = await run(true, (h, cx) => actions.setPhoneAccess(h, false, cx));
  assert.match(off.settingsForm.errors.devices, /still on.*SHEEPDOG_WEB_BIND/);
  assert.equal(phoneAccess(off.settingsForm), true);
  assert.equal(off.settingsForm.notice, "");
  const pair = await run(false, (h, cx) => actions.turnOnPhone(h, cx));
  assert.match(pair.pairForm.error, /still off.*SHEEPDOG_WEB_BIND/);
});

test("an empty name is not sent; a refused device that is gone says so plainly", async () => {
  const { host, calls } = fakeHost();
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.saveRename(host, "d1", "  ", cx));
  assert.equal(calls.length, 0);
  assert.equal(host.settingsForm.errors.devices, "Type a name first.");
  host.http.renameDevice = async () => { throw Object.assign(new Error("no such device"), { kind: "http", status: 404 }); };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.saveRename(host, "d1", "Kitchen", cx));
  assert.equal(host.settingsForm.errors.devices, "That device is no longer paired. Press Refresh.");
});

// The daemon answers restarting: false when it has no way to restart itself.
test("Let phones connect says to restart when Sheepdog cannot restart itself", async () => {
  const { host } = fakeHost();
  host.http.setPhone = async () => ({ ok: true, restarting: false });
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.setPhoneAccess(host, true, cx));
  assert.equal(host.settingsForm.notice, "Saved. Restart Sheepdog to use it: sheepdog restart");
  assert.equal(phoneAccess(host.settingsForm), null, "nothing is claimed that Sheepdog did not say");
});

// The notice after removing this Mac's app names it as the row did, not by the
// computer's name.
test("removing this Mac's app says so in the notice", async () => {
  const { host } = fakeHost();
  host.settingsForm = { ...host.settingsForm, devices: [{ id: "m1", name: "Work Mac", kind: "macos", last_network: "loopback" }] };
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.removeDevice(host, "m1", cx));
  assert.equal(host.settingsForm.notice, "Sheepdog.app on this Mac was removed.");
});

// Catches the daemon's own words in red, and the section held open, for someone who chose no key.
test("an orchestrator that is off is a quiet line, not an error", async () => {
  for (const [key, says] of [["GEMINI_API_KEY", "Off on this computer. To add one, run sheepdog setup."], [undefined, "Off on this computer."]]) {
    const { host } = fakeHost();
    host.http.brainModels = async () => { throw Object.assign(new Error("the orchestrator is off (no Gemini key)"), { status: 503, key }); };
    await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.loadSettings(host, cx));
    const { brain, errors } = host.settingsForm;
    assert.deepEqual([errors.brain, brain.notice, brainProviderGroups(brain)], ["", says, []]);
  }
});

// The doctor tries each key live, so it can take seconds: Settings asks it only
// while Keys and checks is open. Catches a Settings window that waits on it.
test("Keys and checks asks the doctor only when its section opens", async () => {
  const { host, calls } = fakeHost();
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.loadSettings(host, cx));
  assert.equal(calls.filter((c) => c[0] === "setupChecks").length, 0);
  assert.equal(sectionSummary(host.settingsForm, "checks"), "");
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.toggleSettingsSection(host, "checks", cx));
  assert.equal(calls.filter((c) => c[0] === "setupChecks").length, 1);
  assert.equal(sectionSummary(host.settingsForm, "checks"), "1 needs a fix");
  // Open: Refresh asks again.
  await click({ notifies: 0, async: 0, tasks: [] }, (cx) => actions.loadSettings(host, cx));
  assert.equal(calls.filter((c) => c[0] === "setupChecks").length, 2);
});
