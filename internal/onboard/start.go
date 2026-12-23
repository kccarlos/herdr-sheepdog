package onboard

// The starting-point cards of the Models step and the summary line under
// them. The setup page gets this table from /api/setup/state (start) and
// the terminal setup prints the same text; neither keeps its own copy.

import (
	"os"
	"slices"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
)

// Starting-point card ids.
const (
	CardNone        = "none"
	CardRecommended = "recommended"
	CardOpus        = "opus"
	CardFree        = "free"
	CardCustom      = "custom"
	// cardCostAlias is the old Cost-effective card, now part of
	// Recommended; `--card cost` still selects it.
	cardCostAlias = "cost"
)

// VoiceNone is the voice id of "No voice for now" (voice.enabled = false).
const VoiceNone = "none"

// StartCard is one starting point. Voice and Orch are the voice card and
// the orchestrator preset it selects ("" for Custom, which changes
// nothing).
type StartCard struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Voice string `json:"voice"`
	Orch  string `json:"orch"`
	Note  string `json:"note"`
	Need  string `json:"need"`
	// Short, Price and Use are the setup page's words: it asks for the keys
	// inside the choice. Use says what the companies may do with your words.
	Short string `json:"short"`
	Price string `json:"price"`
	Use   string `json:"use"`
	// Model is the one model Label and Note are about ("": any).
	Model string `json:"model,omitempty"`
}

// StartCards are the starting points, in the order shown: no voice (no key),
// the trial, then two equal choices for daily use. A card stays at two short lines on a
// phone (TestCardWords); docs/models.md has the detail and the sources.
func StartCards() []StartCard {
	return []StartCard{
		{ID: CardNone, Label: "No voice for now", Voice: VoiceNone,
			Note:  "No key. You answer your agents with a click. Add a voice later.",
			Short: "You answer your agents with a click. Add a voice later.", Price: "no key"},
		{ID: CardFree, Label: "Free trial", Voice: VoiceGemini, Orch: brain.ProviderGemini,
			Note:  "One free Gemini key. To try Sheepdog, not for daily or confidential work.",
			Short: "To try it. Not for daily or confidential work.", Price: "one free key",
			Use: useGemini},
		{ID: CardRecommended, Label: "DeepSeek", Voice: VoiceGemini, Orch: brain.ProviderDeepSeek,
			Note: "For daily use. Under $1 per 100 questions. Company in China.", Need: "Paid DeepSeek key + Gemini key.",
			Short: "For daily use. Company in China.", Price: "under $1 per 100 questions",
			Use: useDeepSeek + " " + useVoice},
		{ID: CardOpus, Label: "Claude Sonnet 5.6", Voice: VoiceGemini, Orch: brain.ProviderAnthropic,
			Note: "For daily use. About $3 per 100 questions. Company in the US.", Need: "Paid Anthropic key + Gemini key.",
			Short: "For daily use. Company in the US.", Price: "about $3 per 100 questions", Use: useVoice,
			Model: brain.DefaultAnthropicModel},
		{ID: CardCustom, Label: "Custom", Note: "Pick each part yourself.", Short: "Pick the voice, the model and the company yourself."},
	}
}

// DataUse is what the companies may do with your words, for a voice and an
// orchestrator; the page's dataUse (start.js) says the same.
func DataUse(voice, orch string) string {
	line := useVoice
	switch orch {
	case brain.ProviderGemini:
		return useGemini
	case brain.ProviderDeepSeek:
		line = useDeepSeek + " " + useVoice
	}
	if voice != VoiceGemini {
		line = strings.TrimSpace(strings.TrimSuffix(line, useVoice))
	}
	return line
}

// CardByID finds a card.
func CardByID(id string) (StartCard, bool) {
	if id == cardCostAlias {
		id = CardRecommended
	}
	for _, c := range StartCards() {
		if c.ID == id {
			return c, true
		}
	}
	return StartCard{}, false
}

// CardFor is the card matching a voice and orchestrator choice, or
// custom. The models inside a choice stay editable, but a card about one
// model does not match another orchModel.
func CardFor(voice, orch, orchModel string) string {
	if voice == VoiceNone {
		return CardNone
	}
	for _, c := range StartCards() {
		if c.Voice != "" && c.Voice == voice && c.Orch == orch && (c.Model == "" || orchModel == "" || c.Model == orchModel) {
			return c.ID
		}
	}
	return CardCustom
}

// StartChoice is the card, voice and orchestrator selected at the start.
type StartChoice struct {
	Card  string `json:"card"`
	Voice string `json:"voice"`
	Orch  string `json:"orch"`
}

// InitialChoice is what the setup starts on: the saved voice and
// orchestrator and the card that matches them. Callers pass VoiceNone when
// the voice is off and on a new install (NewInstall), so Enter needs no key.
func InitialChoice(savedVoice, savedOrch, savedModel string) StartChoice {
	return StartChoice{Card: CardFor(savedVoice, savedOrch, savedModel), Voice: savedVoice, Orch: savedOrch}
}

var choiceVars = []string{"SHEEPDOG_VOICE_ENABLED", "SHEEPDOG_VOICE_PROVIDER", "SHEEPDOG_GEMINI_BACKEND", "SHEEPDOG_BRAIN_PROVIDER", "SHEEPDOG_BRAIN_MODEL"}

// setsModels reports whether an env file has a key or a choice of models.
func setsModels(envFile map[string]string) bool {
	for k, v := range envFile {
		if v != "" && (strings.Contains(k, "_API_KEY") || slices.Contains(choiceVars, k)) {
			return true
		}
	}
	return false
}

// NewInstall reports whether nobody chose a voice or an orchestrator here yet
// and there is no key to use: the setup then starts on "No voice for now".
// envFile is the env file as read; the daemon has it in its environment too.
// The last daemon may have read another one, with the keys; what cannot be
// read counts as set up, so that nobody loses a voice.
func NewInstall(cfg config.Config, envFile map[string]string, configPath string) bool {
	last, err := daemon.LoadEnvRecord(cfg.DataDir)
	if err != nil || last.HadKeys {
		return false
	}
	lastFile := map[string]string{}
	if last.Path != "" {
		if lastFile, err = ReadEnvFile(last.Path); err != nil {
			return false
		}
	}
	if setsModels(envFile) || setsModels(lastFile) || slices.ContainsFunc(choiceVars, func(k string) bool { return os.Getenv(k) != "" }) {
		return false
	}
	for _, c := range cfg.Brain.OpenAICompat {
		if c.APIKey != "" {
			return false
		}
	}
	return cfg.Gemini.APIKey+cfg.Gemini.Vertex.APIKey+cfg.Voice.OpenAI.APIKey+cfg.DeepSeek.APIKey+cfg.Anthropic.APIKey == "" &&
		!config.FileSetsModels(configPath)
}

// CostRule says a model id containing Contains costs Cost.
type CostRule struct {
	Contains string `json:"contains"`
	Cost     string `json:"cost"`
}

// StartInfo is the table the setup page reads (/api/setup/state, start):
// the cards, the summary template and the cost and provider lines.
type StartInfo struct {
	Cards          []StartCard       `json:"cards"`
	VoiceProviders map[string]string `json:"voice_providers"`
	VoiceCosts     map[string]string `json:"voice_costs"`
	// Anthropic prices per million input/output tokens (docs/models.md).
	AnthropicCosts []CostRule `json:"anthropic_costs"`
	PayPerUse      string     `json:"pay_per_use"`
	FreeLocal      string     `json:"free_local"`
	FreeDaily      string     `json:"free_daily"`
	Billed         string     `json:"billed"`
	// Template has {voice_model} {voice_provider} {orch_model}
	// {orch_provider} {voice_cost} {orch_cost}.
	Template string `json:"template"`
	// DataNote and CompareURL are the one line shown with the cards; Trial
	// ends a setup on Gemini.
	DataNote   string `json:"data_note"`
	CompareURL string `json:"compare_url"`
	Trial      string `json:"trial"`
	// Fallbacks while a model or a name is not chosen yet.
	VoiceModelFallback string `json:"voice_model_fallback"`
	OrchModelFallback  string `json:"orch_model_fallback"`
	OtherFallback      string `json:"other_fallback"`
}

const (
	costFreeDaily = "free with daily limits"
	costBilled    = "billed to your Google Cloud project"
	costLocal     = "free on this computer"
	costPayPerUse = "pay per use"

	useGemini   = "Google may use what you say and what your agents show, and people may read it, unless billing is on for this key."
	useDeepSeek = "DeepSeek may train on what it reads, unless you opt out by email."
	dataNote    = "What you say and what your agents show goes to the companies you choose. Keys are saved only on this computer."
	useVoice    = "With a free Gemini key, Google may use what the voice hears, and people may read it."
	compareURL  = "https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/models.md#starting-points-on-the-setup-page"
	// TrialLine: the key does not show whether billing is on, so it says so.
	TrialLine = "You are on the free trial, unless billing is on for your Gemini key. For daily use, add a DeepSeek or Anthropic key"
)

// Start is the StartInfo.
func Start() StartInfo {
	return StartInfo{
		Cards:          StartCards(),
		VoiceProviders: map[string]string{VoiceGemini: "Google AI Studio", VoiceVertex: "Google Vertex AI", VoiceOpenAI: "OpenAI"},
		VoiceCosts:     map[string]string{VoiceGemini: costFreeDaily, VoiceVertex: costBilled, VoiceOpenAI: "$0.05/min of open session"},
		AnthropicCosts: []CostRule{
			{"opus-5-5", "$4/$20 per million tokens"},
			{"opus-5-6", "$4/$20 per million tokens"},
			{"sonnet-5-6", "$2/$10 per million tokens"},
			{"sonnet-5-5", "$2/$10 per million tokens"},
			{"haiku-5-5", "$0.10/$0.50 per million tokens"},
		},
		PayPerUse: costPayPerUse, FreeLocal: costLocal, FreeDaily: costFreeDaily, Billed: costBilled,
		Template: "You talk to {voice_model} ({voice_provider}). Your agents are handled by {orch_model} ({orch_provider}). Cost: {voice_cost} · {orch_cost}",
		DataNote: dataNote, CompareURL: compareURL, Trial: TrialLine,
		VoiceModelFallback: "a Live model", OrchModelFallback: "a model of your choice", OtherFallback: "your server",
	}
}

// VoiceCost is the voice's cost line.
func VoiceCost(voice string) string {
	if c, ok := Start().VoiceCosts[voice]; ok {
		return c
	}
	return costPayPerUse
}

// OrchCost is the orchestrator's cost line for a preset and model.
func OrchCost(p *Preset, model string) string {
	switch {
	case p == nil:
		return costPayPerUse
	case p.Local:
		return costLocal
	case p.ID == brain.ProviderGemini:
		return costFreeDaily
	case p.ID == brain.ProviderVertex:
		return costBilled
	case p.ID == brain.ProviderAnthropic:
		for _, r := range Start().AnthropicCosts {
			if strings.Contains(model, r.Contains) {
				return r.Cost
			}
		}
	}
	return costPayPerUse
}

// SummaryInput is what the summary line says: the voice card, its model,
// the orchestrator preset (nil: Gemini), its model and, for Other URL,
// the name typed.
type SummaryInput struct {
	Voice, VoiceModel string
	Preset            *Preset
	OrchModel         string
	OtherName         string
}

// Summary is the one-line summary of the choice, shown above Save on the
// page and before saving in the terminal.
func Summary(in SummaryInput) string {
	st := Start()
	voiceProv := st.VoiceProviders[in.Voice]
	if voiceProv == "" {
		voiceProv = st.VoiceProviders[VoiceGemini]
	}
	provider := "Gemini"
	if p := in.Preset; p != nil {
		provider = p.Label
		if p.Kind == PresetOther {
			provider = OrDefault(in.OtherName, st.OtherFallback)
		}
	}
	voiceCost, orchCost := VoiceCost(in.Voice), OrchCost(in.Preset, in.OrchModel)
	if orchCost == voiceCost { // say it once
		st.Template = strings.Replace(st.Template, " · {orch_cost}", "", 1)
	}
	return strings.NewReplacer(
		"{voice_model}", OrDefault(in.VoiceModel, st.VoiceModelFallback),
		"{voice_provider}", voiceProv,
		"{orch_model}", OrDefault(in.OrchModel, st.OrchModelFallback),
		"{orch_provider}", provider,
		"{voice_cost}", voiceCost,
		"{orch_cost}", orchCost,
	).Replace(st.Template)
}
