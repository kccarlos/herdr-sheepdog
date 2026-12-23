// Pure helpers of the setup page's four choices and summary bar (no DOM):
// `make test-web`. Nothing is saved until Start or Save.

// The cards, the cost lines and the summary template come from the daemon
// (/api/setup/state, start; internal/onboard/start.go), the same table the
// terminal setup prints, so the two never disagree. `info` below is that
// object.

// cardRadios is the voice and orchestrator a card selects, or null for
// Custom (and unknown ids).
export function cardRadios(info, id) {
  const c = info.cards.find((x) => x.id === id);
  return c && c.voice ? { voice: c.voice, orch: c.orch, ...(c.model && { model: c.model }) } : null;
}

// cardFor is the card matching a voice and orchestrator choice, or
// 'custom'. The models inside a choice stay editable, but a card about one
// model does not match another orchModel.
export function cardFor(info, voice, orch, orchModel) {
  if (voice === 'none') return 'none';
  const c = info.cards.find((x) => x.voice && x.voice === voice && x.orch === orch
    && (!x.model || !orchModel || x.model === orchModel));
  return c ? c.id : 'custom';
}

// initialChoice is what the page selects on load: the saved voice and
// orchestrator and the card that matches them. The voice is 'none' when it is
// off and on a new install (voiceChoice).
export function initialChoice(info, savedVoice, savedOrch, savedModel) {
  return { card: cardFor(info, savedVoice, savedOrch, savedModel), voice: savedVoice, orch: savedOrch };
}

// dataUse says what the companies may do with your words: the line of the
// choice with this orchestrator, without its part about a Gemini voice when
// the voice is another one. The terminal says the same (onboard.DataUse).
export function dataUse(info, voice, orch) {
  if (voice === 'none') return '';
  const use = (id) => info.cards.find((c) => c.id === id).use;
  if (orch === 'gemini') return use('free');
  const line = use(orch === 'deepseek' ? 'recommended' : 'opus');
  return voice === 'gemini' ? line : line.replace(use('opus'), '').trim();
}

// voiceCost is the voice's cost line.
export function voiceCost(info, voice) {
  return info.voice_costs[voice] || info.pay_per_use;
}

// orchCost is the orchestrator's cost line for a preset and model.
export function orchCost(info, preset, model) {
  if (!preset) return info.pay_per_use;
  if (preset.local) return info.free_local;
  if (preset.id === 'gemini') return info.free_daily;
  if (preset.id === 'vertex') return info.billed;
  if (preset.id === 'anthropic') {
    const hit = info.anthropic_costs.find((r) => (model || '').includes(r.contains));
    if (hit) return hit.cost;
  }
  return info.pay_per_use;
}

// summary is the bar's text. f: voice, voiceModel, preset (the preset
// object or null), orchModel, otherName (the typed name for Other URL).
export function summary(info, f) {
  if (f.voice === 'none') return '';
  const p = f.preset;
  const provider = p && p.kind === 'other' ? (f.otherName || info.other_fallback) : (p ? p.label : 'Gemini');
  const vals = {
    voice_model: f.voiceModel || info.voice_model_fallback,
    voice_provider: info.voice_providers[f.voice] || info.voice_providers.gemini,
    orch_model: f.orchModel || info.orch_model_fallback,
    orch_provider: provider,
    voice_cost: voiceCost(info, f.voice),
    orch_cost: orchCost(info, p, f.orchModel),
  };
  // The same cost for both is said once.
  const template = vals.orch_cost === vals.voice_cost ? info.template.replace(' · {orch_cost}', '') : info.template;
  return template.replace(/\{(\w+)\}/g, (_, k) => vals[k]);
}
