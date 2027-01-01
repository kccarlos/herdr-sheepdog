// The panel's Settings form: daemon-owned choices, devices, the voice's
// billed time and updates. The views replace one part at a time, so a route that is
// missing or off does not hide the rest. Pure, so node tests it. No herdr
// imports.

const EMPTY_ERRORS = {
  state: "",
  voice: "",
  brain: "",
  settings: "",
  devices: "",
  setup: "",
  use: "",
  checks: "",
};

// The form's sections, in order. `part` is the daemon route a section reads
// (where its error lands); `open` is whether it starts open. The common
// choices (which voice, which devices are paired) start open and the rest
// start folded to their title and current choice.
export const SECTIONS = [
  { id: "voice", title: "Voice", part: "voice", open: true },
  { id: "devices", title: "Devices", part: "devices", open: true },
  { id: "brain", title: "Orchestrator", part: "brain", open: false },
  { id: "languages", title: "Languages", part: "settings", open: false },
  { id: "replies", title: "Replies", part: "settings", open: false },
  { id: "awake", title: "Keep awake", part: "settings", open: false },
  { id: "checks", title: "Keys and checks", part: "checks", open: false },
  { id: "use", title: "Voice use", part: "use", open: false },
  { id: "updates", title: "Updates", part: "state", open: null },
];

// The shared value (herdr's `shared`) that remembers which sections are open.
export const SETTINGS_OPEN_KEY = "sheepdog.settings.open";

// Which sections are open: the defaults, changed by what was saved (`saved`
// is { id: boolean }; anything else in it is ignored).
export function openSections(saved) {
  const open = {};
  for (const section of SECTIONS) open[section.id] = typeof saved?.[section.id] === "boolean" ? saved[section.id] : section.open;
  return open;
}

// A section with an error is shown open, so the error is not hidden; Updates
// opens by itself while it has a notice, until it is folded.
export function sectionOpen(form, id) {
  const section = SECTIONS.find((s) => s.id === id);
  const open = form.open[id] ?? (id === "updates" && updateNotice(form.state?.update));
  return Boolean(open) || Boolean(section && form.errors[section.part]);
}

export function toggleSection(form, id) {
  return { ...form, open: { ...form.open, [id]: !sectionOpen(form, id) } };
}

// What a folded section shows beside its title: the current choice.
export function sectionSummary(form, id) {
  switch (id) {
    case "voice": {
      const voice = form.voice;
      const current = voice?.providers?.find((p) => p.id === voice.provider);
      return current ? String(current.label || current.id) : "";
    }
    case "brain": {
      const brain = form.brain;
      if (!brain?.model) return "";
      const model = brain.models?.find((m) => m.name === brain.model);
      return String(model?.display_name || brain.model);
    }
    case "languages": {
      if (!form.settings) return "";
      const { chosen } = languageChoices(form.settings);
      return chosen.length ? chosen.map((o) => o.native || o.name || o.code).join(", ") : "Follows what you speak";
    }
    case "replies":
      return form.settings ? String(form.settings.chattiness || "") : "";
    case "awake":
      return typeof form.settings?.keep_awake !== "boolean" ? "" : form.settings.keep_awake ? "On" : "Off";
    case "devices":
      return form.devices.length === 0 ? "None paired" : `${form.devices.length} paired`;
    case "checks": {
      const bad = checksToFix(form).length;
      return form.checks === "loading" ? "Checking…" : !Array.isArray(form.checks) ? "" : bad ? `${bad} ${bad === 1 ? "needs" : "need"} a fix` : "All working";
    }
    case "use":
      return form.use || "Nothing billed per minute";
    case "updates":
      return updateSummary(form.state?.update);
    default:
      return "";
  }
}

// Every part of the form before any request answers. `saved` is the open
// state remembered from the last time (see openSections).
export function emptySettingsForm(saved) {
  return {
    open: openSections(saved),
    state: null,
    voice: null,
    brain: null,
    settings: null,
    devices: [],
    setup: null, // /api/setup/state: phone access
    use: "", // the voice's billed time, in the phone's words
    checks: null, // the doctor's results once asked, "loading" while asked
    renaming: "",
    loading: true,
    busy: "",
    errors: { ...EMPTY_ERRORS },
    notice: "",
    alert: "",
    deviceToRemove: "",
    // Orchestrator: the one provider whose models show, and the model lists
    // fetched for providers other than the daemon's current one.
    brainOpen: "",
    brainCatalogs: {},
  };
}

export function settingsLoaded(form, part, value) {
  return {
    ...form,
    [part]: value,
    loading: false,
    errors: { ...form.errors, [part]: "" },
  };
}

export function settingsFailed(form, part, message) {
  return {
    ...form,
    loading: false,
    errors: { ...form.errors, [part]: String(message || "It did not answer.") },
  };
}

export function settingsLoadFinished(form) {
  return { ...form, loading: false };
}

export function beginSettingsAction(form, name) {
  return { ...form, busy: name, notice: "", alert: "" };
}

export function finishSettingsAction(form, name, { error = "", notice = "" } = {}) {
  return {
    ...form,
    busy: form.busy === name ? "" : form.busy,
    notice: error ? "" : notice,
    errors: { ...form.errors, [name]: error ? String(error) : "" },
  };
}

// Removing a device is two presses: Remove asks, then Remove confirms.
export function askToRemoveDevice(form, id) {
  return { ...form, deviceToRemove: id };
}

export function cancelDeviceRemoval(form) {
  return { ...form, deviceToRemove: "" };
}

export function addLanguage(codes, code) {
  return codes.includes(code) ? [...codes] : [...codes, code];
}

export function removeLanguage(codes, code) {
  return codes.filter((candidate) => candidate !== code);
}

// Move one preference, keeping the order the voice and orchestrator receive.
export function moveLanguage(codes, code, delta) {
  const from = codes.indexOf(code);
  const to = from + delta;
  if (from < 0 || to < 0 || to >= codes.length) return [...codes];
  const next = [...codes];
  [next[from], next[to]] = [next[to], next[from]];
  return next;
}

// The chosen and remaining languages in the daemon's catalog order.
export function languageChoices(settings) {
  const options = Array.isArray(settings?.language_options) ? settings.language_options : [];
  const codes = Array.isArray(settings?.languages) ? settings.languages : [];
  return {
    chosen: codes.map((code) => options.find((option) => option.code === code)).filter(Boolean),
    others: options.filter((option) => !codes.includes(option.code)),
  };
}

// Recommended models first, then the rest. Keep the current model even when
// a stale catalog no longer lists it.
export function orderedBrainModels(brain) {
  const models = Array.isArray(brain?.models) ? brain.models : [];
  const recommended = models.filter((model) => model.recommended === true);
  const rest = models.filter((model) => model.recommended !== true);
  const current = brain?.model && !models.some((model) => model.name === brain.model)
    ? [{ name: brain.model, display_name: brain.model }]
    : [];
  return [...recommended, ...current, ...rest];
}

// One row per orchestrator provider, collapsed to its name and a summary:
// the chosen model for the current provider, else its availability. Only the
// provider in `open` lists models. The daemon sends one provider's catalog at
// a time (`models_provider`); the others are fetched when their row opens
// (`form.brainCatalogs`). Only the daemon's exact current pair is checked.
export function brainProviderGroups(brain, catalogs = {}, open = "") {
  const currentProvider = String(brain?.provider || "");
  const catalogProvider = String(brain?.models_provider || "");
  let providers = Array.isArray(brain?.providers) ? brain.providers : [];
  if (currentProvider && !providers.some((provider) => String(provider?.id || "") === currentProvider)) {
    providers = [...providers, { id: currentProvider, label: currentProvider, available: true }];
  }
  return providers.map((provider) => {
    const id = String(provider?.id || "");
    const available = provider?.available !== false;
    const current = id === currentProvider;
    const expanded = available && id === open;
    const own = id === catalogProvider ? brain : catalogs[id];
    const catalog = own ? { models: own.models, model: current ? brain.model : "", error: own.error, loading: own.loading } : null;
    const models = available && catalog && !catalog.loading
      ? orderedBrainModels(catalog).map((model) => ({
        ...model,
        provider: id,
        selected: brainSelectionMatches(brain, id, model?.name),
      }))
      : [];
    const reason = String(provider?.reason || "");
    return {
      id,
      label: String(provider?.label || id),
      available,
      selectable: available,
      reason,
      current,
      expanded,
      summary: brainRowSummary({ available, current, reason, brain, models }),
      loading: Boolean(expanded && (!catalog || catalog.loading)),
      error: expanded && catalog && !catalog.loading && catalog.error && models.length === 0 ? String(catalog.error) : "",
      models: expanded ? models : [],
    };
  });
}

function brainRowSummary({ available, current, reason, brain, models }) {
  if (!available) return reason ? `Unavailable — ${reason}` : "Unavailable";
  if (!current) return "Available";
  const name = String(brain?.model || "");
  if (!name) return "No model chosen";
  const model = models.find((m) => m.name === name) || (brain.models || []).find((m) => m.name === name);
  return String(model?.display_name || name);
}

// A press on a provider's row: it opens (closing any other), or closes. An
// unavailable provider has nothing to show.
export function toggleBrainProvider(form, id) {
  const provider = form.brain?.providers?.find((p) => String(p?.id || "") === id);
  if (provider?.available === false) return form;
  return { ...form, brainOpen: form.brainOpen === id ? "" : id };
}

// Does opening `id` need its model list fetched? The current catalog is the
// daemon's own; a failed fetch is tried again on the next opening.
export function brainNeedsCatalog(form, id) {
  if (!form.brain || String(form.brain.models_provider || "") === id) return false;
  const cached = form.brainCatalogs[id];
  return !cached || Boolean(cached.error);
}

export function brainCatalogLoading(form, id) {
  return { ...form, brainCatalogs: { ...form.brainCatalogs, [id]: { models: [], error: "", loading: true } } };
}

export function brainCatalogLoaded(form, id, catalog) {
  return { ...form, brainCatalogs: { ...form.brainCatalogs, [id]: { models: catalog?.models || [], error: String(catalog?.error || ""), loading: false } } };
}

export function brainCatalogFailed(form, id, message) {
  return { ...form, brainCatalogs: { ...form.brainCatalogs, [id]: { models: [], error: String(message || "It did not answer."), loading: false } } };
}

export function brainSelectionMatches(brain, provider, model) {
  return String(brain?.provider || "") === String(provider || "") &&
    String(brain?.model || "") === String(model || "");
}

// The voice provider in use, and its model.
export function voiceModelMatches(voice, id, model) {
  return String(voice?.provider || "") === String(id || "") && String(voice?.model || "") === String(model || "");
}

// The models of the voice provider in use, when the daemon offers a choice
// (GET /api/voice/providers `models`): one model is no choice.
export function voiceModelChoices(voice) {
  const current = (voice?.providers || []).find((p) => p?.id === voice?.provider);
  const models = Array.isArray(current?.models) ? current.models.filter((m) => m && m.id) : [];
  if (!current || current.available === false || models.length < 2) return null;
  return {
    provider: String(current.id),
    models: models.map((m) => ({ id: String(m.id), isDefault: Boolean(m.default), selected: m.id === current.model })),
    note: voiceModelsNote(current),
  };
}

// Says when the list is not Google's or OpenAI's own, as the phone does
// (VoiceProviderOption.modelsNote).
export function voiceModelsNote(provider) {
  const company = provider?.id === "openai" ? "OpenAI" : "Google";
  if (provider?.models_source === "stale") return `Couldn't reach ${company} for the latest models; showing the last known list.`;
  if (provider?.models_source === "builtin" && provider?.models_error) return `Couldn't reach ${company} for the latest models; showing the built-in list.`;
  if (provider?.models_source === "fixed" && provider?.available !== false && provider?.id === "gemini") return "Vertex AI models are a fixed list.";
  return "";
}

export function voiceProviderDetail(provider) {
  const parts = [];
  if (provider?.model) parts.push(provider.model);
  if (provider?.available === false) parts.push(provider.reason ? `Unavailable — ${provider.reason}` : "Unavailable");
  else if (provider?.billing === "per_minute") parts.push("Billed per minute");
  return parts.join(" · ");
}

// The phone's UpdateInfo.notice, word for word: a sentence, a command to
// run, a sentence after it, and the button that sends POST /api/update.
export function updateNotice(update) {
  const trimmed = (value) => (typeof value === "string" && value.trim() ? value.trim() : "");
  if (!update) return null;
  const version = trimmed(update.restart_to) || trimmed(update.latest);
  const to = version ? `sheepdog ${version}` : "A new sheepdog";
  const notice = (text, { command = "", after = "", action = "" } = {}) => ({ text, command, after, action });
  if (update.state === "installing") return notice(`Installing ${to}… Sheepdog restarts when it is done.`);
  if (update.state === "failed") return notice(`The update to ${to} did not finish: ${trimmed(update.error) || "no reason given"}.`, { action: "Try again" });
  if (update.restart_pending) return notice(`${to} is installed.`, { action: "Restart now" });
  const latest = trimmed(update.latest);
  if (!update.available || !latest) return null;
  if (update.can_install) return notice(`sheepdog ${latest} is available.`, { action: "Update" });
  const after = update.auto_restart ? "It then restarts itself when idle." : "";
  if (trimmed(update.how)) return notice(`sheepdog ${latest} is available. To update, run this on your computer:`, { command: trimmed(update.how), after });
  return notice(`sheepdog ${latest} is available. Update it on your computer.`, { after });
}

// Beside the Updates title: the running version, and a short word while a
// notice waits, so a folded section never hides an update.
function updateSummary(update) {
  const notice = updateNotice(update);
  const word = update?.state === "installing" ? "updating" : notice?.action === "Try again" ? "update did not finish" : notice?.action === "Restart now" ? "restart to finish" : "update available";
  if (!update?.current) return notice ? `Version unknown · ${word}` : "Version unknown";
  return notice ? `${update.current} · ${word}` : `${update.current}, up to date`;
}

// The voice's billed time as the phone's Health says it, or "" when the phone
// shows no row: web.client.stats (the switcher's total) wins over
// voice.billed_seconds (the order loadHealth folds them), shown when something
// was billed or the voice is GPT-Live. `events` holds the newest of each.
export function voiceUse({ stats = [], billed = [] } = {}, provider = "") {
  const num = (v) => (typeof v === "number" && Number.isFinite(v) ? v : null);
  const seconds = num(stats.at(-1)?.payload?.voice_billed_seconds) ?? num(billed.at(-1)?.payload?.total_s);
  if (seconds == null || (seconds <= 0 && provider !== "openai")) return "";
  const s = Math.round(seconds);
  return `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, "0")} s · ≈ $${((seconds / 60) * 0.05).toFixed(2)}`;
}

// Keys and checks: the doctor's failing and warning checks (no key in them).
export const checksToFix = (form) => (Array.isArray(form.checks) ? form.checks.filter((c) => c.status === "fail" || c.status === "warn") : []);

// Whether phones may connect (/api/setup/state), or null when unknown.
export const phoneAccess = (form) => (typeof form.setup?.phone?.enabled === "boolean" ? form.setup.phone.enabled : null);

// Changing it is asked for like a removal, with this id, and says what follows.
export const PHONE_ASK = "*phone";
export function phoneQuestion(form) {
  if (form.deviceToRemove !== PHONE_ASK) return "";
  return phoneAccess(form)
    ? "Turn off phone access? Your phones lose Sheepdog until you turn it on again. Sheepdog restarts."
    : "Let phones on your network reach Sheepdog? Only paired devices can use it. Sheepdog restarts.";
}

// One device's row: the setup page's words (web/setup/phone.js). Sheepdog.app
// on this Mac comes in over loopback; its name is the computer's, so it is
// named for what it does and is not renamed.
export function deviceLine(device, now) {
  if (device?.kind === "macos" && device.last_network === "loopback") return { title: "Sheepdog.app on this Mac", detail: "Takes your answers", renamable: false, removing: "This Mac's Sheepdog.app stops taking your answers until you pair it again." };
  const kind = { ios: "iPhone", ipados: "iPad", macos: "Mac", browser: "Browser" }[device?.kind] || "Device";
  return { title: String(device?.name || kind), detail: `${kind} · ${lastSeen(device, now)}`, renamable: true, removing: "It disconnects now and needs a new code to come back." };
}

function lastSeen(d, now) {
  if (!d?.last_seen) return "Not seen yet";
  const net = { tailscale: "Tailscale", lan: "Wi-Fi", loopback: "this computer", proxy: "proxy" }[d.last_network] || "";
  const s = Math.max(0, Math.floor((Number(now) - Date.parse(d.last_seen)) / 1000));
  const ago = s < 60 ? "just now" : s < 3600 ? `${Math.floor(s / 60)} min ago` : s < 86400 ? `${Math.floor(s / 3600)} h ago` : `${Math.floor(s / 86400)} d ago`;
  return net ? `${net} · ${ago}` : ago;
}
