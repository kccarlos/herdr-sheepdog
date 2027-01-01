// What the overlays (Settings, pairing, agent details, New conversation) do
// when pressed. Each handler changes the form on `host` at once, with the
// handler's own `cx`, and does anything that waits (a request, a program)
// through `later`, using only the context that gives it, so no handler
// touches a `cx` after an `await`. `host` is the view: it has `http`,
// `settingsForm`, `pairForm`, `agentForm`, `agentName`, `resetForm`,
// `resetKey`, `newResetKey()`, `closeOverlaySelf()`, `exec`, `platform()` and
// `base` (the daemon address). Pure of herdr imports, so node tests it
// (model/overlay-actions.test.mjs).

import { agentDetails } from "./agents.js";
import { later } from "./later.js";
import {
  addLanguage as withLanguage,
  PHONE_ASK,
  askToRemoveDevice,
  beginSettingsAction,
  brainCatalogFailed,
  brainCatalogLoaded,
  brainCatalogLoading,
  brainNeedsCatalog,
  brainSelectionMatches,
  cancelDeviceRemoval,
  deviceLine,
  finishSettingsAction,
  moveLanguage as withMovedLanguage,
  removeLanguage as withoutLanguage,
  settingsFailed,
  settingsLoadFinished,
  settingsLoaded,
  sectionOpen,
  toggleBrainProvider,
  toggleSection,
  voiceModelMatches,
  voiceUse,
} from "./settings.js";

export const words = (error) => error?.message || String(error || "It did not answer.");

// A refusal's reason without a file path (the part after the last colon), and
// a refused change in plain words.
const reasonOf = (error) => {
  const m = String(error?.message || "");
  return error?.kind === "http" && m.includes("/") && m.includes(": ") ? m.slice(m.lastIndexOf(": ") + 2) : words(error);
};
const refused = (error) => (error?.kind === "http" ? `Sheepdog could not save that: ${reasonOf(error)}` : words(error));

export function setSettings(host, form, cx) {
  host.settingsForm = form;
  cx.notify();
}

export function loadSettings(host, cx) {
  setSettings(host, { ...host.settingsForm, loading: true, notice: "", alert: "" }, cx);
  if (sectionOpen(host.settingsForm, "checks")) loadChecks(host, cx);
  return later(cx, async (cx) => {
    const { http } = host;
    const [state, voice, brain, settings, devices, setup, stats, billed] = await Promise.allSettled([
      http.state(),
      http.voiceProviders(),
      http.brainModels(),
      http.settings(),
      http.devices(),
      http.setupState(),
      http.recentEvents("web.client.stats"),
      http.recentEvents("voice.billed_seconds"),
    ]);
    let form = host.settingsForm;
    // Off is a normal state, not a failure; ui/settings.js says below it how to add a key.
    const off = brain.reason?.status === 503 && { providers: [], notice: "Off on this computer." };
    for (const [part, result] of [["state", state], ["voice", voice], ["brain", off ? { status: "fulfilled", value: off } : brain], ["settings", settings], ["devices", devices], ["setup", setup]]) {
      form = result.status === "fulfilled" ? settingsLoaded(form, part, result.value) : settingsFailed(form, part, words(result.reason));
    }
    const use = [stats, billed].find((r) => r.status === "rejected");
    form = use ? settingsFailed(form, "use", words(use.reason)) : settingsLoaded(form, "use", voiceUse({ stats: stats.value, billed: billed.value }, form.voice?.provider));
    setSettings(host, settingsLoadFinished(form), cx);
  });
}

// Keys and checks: the doctor's results, asked only while the section is open
// (it tries each key live, so it can take seconds).
export function loadChecks(host, cx) {
  setSettings(host, { ...host.settingsForm, checks: "loading" }, cx);
  return later(cx, async (cx) => {
    const [res] = await Promise.allSettled([host.http.setupChecks()]);
    const ok = res.status === "fulfilled";
    const form = host.settingsForm;
    setSettings(host, { ...form, checks: ok ? res.value.checks ?? [] : null, errors: { ...form.errors, checks: ok ? "" : words(res.reason) } }, cx);
  });
}

// One request that changes a part of the form: `call` makes it, `part` is the
// form part its answer replaces, and `notice` (or `notice(value)`) is shown
// when it worked. A refusal changes nothing but the error (and `failed`, for a
// change whose refusal has its own words). `call` gets the spawned `cx`.
// `after(cx, value)` runs once the
// answer is shown, for what the answer left out (it uses only the spawned
// `cx`; a failure there changes nothing).
function change(host, cx, { name, part, notice, call, done = (form) => form, failed = (form) => form, plain = words, after = null }) {
  setSettings(host, beginSettingsAction(host.settingsForm, name), cx);
  return later(cx, async (cx) => {
    let value;
    try {
      value = await call(cx);
      let form = finishSettingsAction(host.settingsForm, name, { notice: typeof notice === "function" ? notice(value) : notice });
      if (part) form = settingsLoaded(form, part, value);
      setSettings(host, done(form, value), cx);
    } catch (error) {
      setSettings(host, failed(finishSettingsAction(host.settingsForm, name, { error: plain(error) }), plain(error)), cx);
      return;
    }
    if (after) await after(cx, value);
  });
}

export function chooseVoiceProvider(host, id, cx) {
  if (host.settingsForm.busy || id === host.settingsForm.voice?.provider) return;
  return change(host, cx, { name: "voice", part: "voice", notice: "Voice model changed.", call: () => host.http.setVoiceProvider(id) });
}

// A model of the voice provider in use (GET /api/voice/providers lists
// them). The daemon has the model say one test sentence before it saves, so
// a model that cannot run comes back as the error, and the list stays.
export function chooseVoiceModel(host, id, model, cx) {
  if (host.settingsForm.busy || voiceModelMatches(host.settingsForm.voice, id, model)) return;
  return change(host, cx, { name: "voice", part: "voice", notice: "Voice model changed.", call: () => host.http.setVoiceProvider(id, model) });
}

export function chooseBrainModel(host, provider, model, cx) {
  if (host.settingsForm.busy || brainSelectionMatches(host.settingsForm.brain, provider, model)) return;
  return change(host, cx, {
    name: "brain",
    part: "brain",
    notice: "Orchestrator changed.",
    call: () => host.http.setBrainModel(provider, model),
    // The answer is the new provider's catalog as the daemon has it cached, so
    // a list fetched before is not kept beside it.
    done: (form) => ({ ...form, brainOpen: "", brainCatalogs: withoutKey(form.brainCatalogs, provider) }),
    after: (cx) => reloadBrain(host, cx, provider, model),
  });
}

const withoutKey = (object, key) => Object.fromEntries(Object.entries(object || {}).filter(([k]) => k !== key));

// The change's own answer lists only what the daemon had cached for the new
// provider (nothing, the first time), so ask for the catalog again: the rows,
// the summary beside the section title and the open row then show the new
// provider's models. Dropped when the selection has changed again meanwhile.
async function reloadBrain(host, cx, provider, model) {
  try {
    const brain = await host.http.brainModels();
    if (!brainSelectionMatches(host.settingsForm.brain, provider, model) || !brainSelectionMatches(brain, provider, model)) return;
    setSettings(host, settingsLoaded(host.settingsForm, "brain", brain), cx);
  } catch {
    // The answer of the change stays; opening the row asks again.
  }
}

// A press on a provider's row: open it (fetching its models if the daemon has
// not sent them), or close it.
export function toggleBrainRow(host, id, cx) {
  const was = host.settingsForm.brainOpen;
  const form = toggleBrainProvider(host.settingsForm, id);
  if (form === host.settingsForm) return;
  const fetchCatalog = form.brainOpen === id && was !== id && brainNeedsCatalog(form, id);
  setSettings(host, fetchCatalog ? brainCatalogLoading(form, id) : form, cx);
  if (!fetchCatalog) return;
  return later(cx, async (cx) => {
    try {
      const catalog = await host.http.brainModels(id);
      setSettings(host, brainCatalogLoaded(host.settingsForm, id, catalog), cx);
    } catch (error) {
      setSettings(host, brainCatalogFailed(host.settingsForm, id, words(error)), cx);
    }
  });
}

export function chooseChattiness(host, level, cx) {
  if (host.settingsForm.busy || level === host.settingsForm.settings?.chattiness) return;
  return change(host, cx, { name: "settings", part: "settings", notice: "Reply style changed.", call: () => host.http.setSettings({ chattiness: level }) });
}

export function setKeepAwake(host, on, cx) {
  if (host.settingsForm.busy || on === host.settingsForm.settings?.keep_awake) return;
  return change(host, cx, { name: "settings", part: "settings", notice: on ? "The computer stays awake while agents work." : "The computer sleeps as usual.", call: () => host.http.setSettings({ keep_awake: on }) });
}

export function setLanguages(host, codes, cx) {
  if (host.settingsForm.busy) return;
  return change(host, cx, { name: "settings", part: "settings", notice: "Languages changed.", call: () => host.http.setSettings({ languages: codes }) });
}

const chosenLanguages = (host) => host.settingsForm.settings?.languages || [];

export function addLanguage(host, code, cx) {
  return setLanguages(host, withLanguage(chosenLanguages(host), code), cx);
}

export function removeLanguage(host, code, cx) {
  return setLanguages(host, withoutLanguage(chosenLanguages(host), code), cx);
}

export function moveLanguage(host, code, delta, cx) {
  return setLanguages(host, withMovedLanguage(chosenLanguages(host), code, delta), cx);
}

export function askRemoveDevice(host, id, cx) {
  setSettings(host, askToRemoveDevice(host.settingsForm, id), cx);
}

export function cancelRemoveDevice(host, cx) {
  setSettings(host, cancelDeviceRemoval(host.settingsForm), cx);
}

export function removeDevice(host, id, cx) {
  if (host.settingsForm.busy) return;
  const device = host.settingsForm.devices.find((d) => d.id === id);
  const name = device ? deviceLine(device, 0).title : "The device";
  return change(host, cx, {
    name: "devices",
    notice: `${name} was removed.`,
    plain: deviceWords,
    call: () => host.http.removeDevice(id),
    done: (form) => cancelDeviceRemoval(settingsLoaded(form, "devices", form.devices.filter((device) => device.id !== id))),
  });
}

// Rename: the input is the view's (a herdr object); the form knows which row.
export function startRename(host, id, cx) {
  setSettings(host, { ...host.settingsForm, renaming: id, errors: { ...host.settingsForm.errors, devices: "" } }, cx);
}

export function cancelRename(host, cx) {
  setSettings(host, { ...host.settingsForm, renaming: "" }, cx);
}

const deviceWords = (error) => (error?.status === 404 ? "That device is no longer paired. Press Refresh." : refused(error));

export function saveRename(host, id, typed, cx) {
  const name = String(typed || "").trim();
  if (host.settingsForm.busy) return;
  if (!name) return setSettings(host, finishSettingsAction(host.settingsForm, "devices", { error: "Type a name first." }), cx);
  return change(host, cx, {
    name: "devices",
    notice: "Renamed.",
    plain: deviceWords,
    call: () => host.http.renameDevice(id, name),
    done: (form, device) => ({ ...form, renaming: "", devices: form.devices.map((d) => (d.id === id ? { ...d, name: device?.name || name } : d)) }),
  });
}

// Let phones connect: asked first (model/settings.js phoneQuestion); the
// daemon saves it and restarts.
export function askPhoneAccess(host, cx) {
  setSettings(host, askToRemoveDevice(host.settingsForm, PHONE_ASK), cx);
}

// Has Sheepdog save phone access and restart. Resolves with its state
// (/api/setup/state) once it is back and says phone access is as asked, or with
// null when it cannot restart itself. A SHEEPDOG_WEB_BIND in its environment
// wins over what it saves: then it comes back as it was, which is the error.
async function savePhoneAccess(host, on, cx) {
  const { boot } = await host.http.setupState();
  if (!(await host.http.setPhone(on)).restarting) return null;
  for (let i = 0; i < 15; i++) {
    await cx.sleep(2000);
    const setup = await host.http.setupState().catch(() => null); // restarting
    if (!setup || setup.boot === boot) continue;
    if (setup.phone?.enabled === on) return setup;
    throw new Error(`Phone access is still ${on ? "off" : "on"}: your choice was saved, but a SHEEPDOG_WEB_BIND set where Sheepdog is started wins over it. Remove it there (your shell or a service file), then run: sheepdog restart`);
  }
  throw new Error("Sheepdog did not come back. Run sheepdog status in a terminal.");
}

const RESTART_YOURSELF = "Saved. Restart Sheepdog to use it: sheepdog restart";

export function setPhoneAccess(host, on, cx) {
  if (host.settingsForm.busy) return;
  return change(host, cx, {
    name: "devices",
    notice: (setup) => (!setup ? RESTART_YOURSELF : on ? "Phones can connect now." : "Only this computer can reach Sheepdog now."),
    plain: refused,
    call: (cx) => {
      setSettings(host, { ...cancelDeviceRemoval(host.settingsForm), notice: "Saving, then restarting Sheepdog…" }, cx);
      return savePhoneAccess(host, on, cx);
    },
    done: (form, setup) => cancelDeviceRemoval(setup ? settingsLoaded(form, "setup", setup) : form),
    failed: cancelDeviceRemoval,
  });
}

// Update, Restart now or Try again: POST /api/update. Its progress is in
// /api/state (Refresh). A refusal is the phone's "did not finish" with its
// reason.
export function installUpdate(host, cx) {
  if (host.settingsForm.busy) return;
  const withUpdate = (form, update) => ({ ...form, state: { ...form.state, update } });
  return change(host, cx, {
    name: "update",
    plain: reasonOf,
    call: () => host.http.installUpdate(),
    done: (form, update) => withUpdate(form, update),
    failed: (form, reason) => ({ ...withUpdate(form, { ...form.state?.update, state: "failed", error: reason }), errors: { ...form.errors, update: "" } }),
  });
}

export function toggleSettingsSection(host, id, cx) {
  setSettings(host, toggleSection(host.settingsForm, id), cx);
  if (id === "checks" && sectionOpen(host.settingsForm, "checks") && host.settingsForm.checks === null) loadChecks(host, cx);
}

export function loadPair(host, cx, fresh) {
  host.pairForm = { ...host.pairForm, loading: true, error: "" };
  cx.notify();
  return later(cx, async (cx) => {
    try {
      // The first request may mint the code; the matrix request reuses it.
      const pair = await host.http.pair(fresh);
      if (pair.phone_access_off) {
        host.pairForm = { loading: false, error: "", link: "", matrix: null, phoneOff: true };
        return cx.notify();
      }
      const matrix = await host.http.pairQR();
      host.pairForm = { loading: false, error: "", link: String(pair.link || ""), matrix };
    } catch (error) {
      host.pairForm = { loading: false, error: words(error), link: "", matrix: null };
    }
    cx.notify();
  });
}

// Turn on phone access (the setup page's step), then ask for the code again.
export function turnOnPhone(host, cx) {
  host.pairForm = { ...host.pairForm, busy: true, error: "" };
  cx.notify();
  return later(cx, async (cx) => {
    try {
      if (!(await savePhoneAccess(host, true, cx))) throw new Error(RESTART_YOURSELF);
      const pair = await host.http.pair(false);
      if (!pair.link) throw new Error(pair.error || "Sheepdog gave no code. Press Refresh.");
      host.pairForm = { loading: false, error: "", link: pair.link, matrix: await host.http.pairQR() };
      cx.notify();
    } catch (error) {
      host.pairForm = { ...host.pairForm, busy: false, error: words(error) };
      cx.notify();
    }
  });
}

export function loadAgent(host, cx) {
  return later(cx, async (cx) => {
    try {
      const agents = await host.http.agents();
      host.agentForm = { loading: false, error: "", agent: agentDetails(agents, host.agentName) };
    } catch (error) {
      host.agentForm = { loading: false, error: words(error), agent: null };
    }
    cx.notify();
  });
}

export function resetConversation(host, cx) {
  if (host.resetForm.busy) return;
  host.resetForm = { busy: true, error: "" };
  cx.notify();
  return later(cx, async (cx) => {
    let answered = false;
    try {
      await host.http.reset(host.resetKey);
      host.closeOverlaySelf();
      return;
    } catch (error) {
      answered = error?.kind !== "down";
      host.resetForm = { busy: false, error: words(error) };
    }
    if (answered) host.resetKey = host.newResetKey();
    cx.notify();
  });
}
