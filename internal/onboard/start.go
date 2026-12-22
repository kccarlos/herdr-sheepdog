package onboard

// The starting-point cards of the Models step and the summary line under
// them. The setup page gets this table from /api/setup/state (start) and
// the terminal setup prints the same text; neither keeps its own copy.

import (
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
)

// Starting-point card ids.
const (
	CardRecommended = "recommended"
	CardOpus        = "opus"
	CardFree        = "free"
	CardCustom      = "custom"
	// cardCostAlias is the old Cost-effective card, now part of
	// Recommended; `--card cost` still selects it.
	cardCostAlias = "cost"
)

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
}

// StartCards are the four starting points, in the order shown: the trial,
// then two equal choices for daily use. A note gives quality or speed only
// for a model we measured (TestCardWords).
func StartCards() []StartCard {
	return []StartCard{
		{ID: CardFree, Label: "Free trial", Voice: VoiceGemini, Orch: brain.ProviderGemini,
			Note: "One free Gemini key for both: enough to try Sheepdog, not for daily use. Google may use what you send, including your agents' screens, to improve its products, and people may read it, so do not use it for confidential work. Can be slow or busy."},
		{ID: CardRecommended, Label: "DeepSeek", Voice: VoiceGemini, Orch: brain.ProviderDeepSeek,
			Note: "For daily use. Small test, October 2026: 30 of 33 requests understood, replies in about 2.8 s, at most $0.17 per 100 questions. A company in China; its privacy policy says it stores personal data there.", Need: "Needs a paid DeepSeek key, and a Gemini key for the voice."},
		{ID: CardOpus, Label: "Claude Sonnet 5.6", Voice: VoiceGemini, Orch: brain.ProviderAnthropic,
			Note: "For daily use. Small test, December 2026: 31 of 32 requests understood, replies in about 2.5 s, about $3.40 per 100 questions. From Anthropic, a company in the United States.", Need: "Needs a paid Anthropic key, and a Gemini key for the voice."},
		{ID: CardCustom, Label: "Custom", Note: "Pick each part yourself."},
	}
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
// custom. The models inside a choice do not matter: they stay editable.
func CardFor(voice, orch string) string {
	for _, c := range StartCards() {
		if c.Voice != "" && c.Voice == voice && c.Orch == orch {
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
// orchestrator and the card that matches them. With nothing saved both are
// Gemini, so a fresh install starts on the free trial and Enter never
// leads to a paid key.
func InitialChoice(savedVoice, savedOrch string) StartChoice {
	return StartChoice{Card: CardFor(savedVoice, savedOrch), Voice: savedVoice, Orch: savedOrch}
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
	// PaidGemini is the third way to daily use, shown with the cards;
	// Trial ends a setup on Gemini.
	PaidGemini string `json:"paid_gemini"`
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

	paidGemini = "Or keep one key for daily use: turn on billing for your Gemini key in Google AI Studio. The free limits then no longer apply, and Google says it does not use what you send to improve its products."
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
		Template:   "You talk to {voice_model} ({voice_provider}). Your agents are handled by {orch_model} ({orch_provider}). Cost: {voice_cost} · {orch_cost}",
		PaidGemini: paidGemini, Trial: TrialLine,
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
	return strings.NewReplacer(
		"{voice_model}", OrDefault(in.VoiceModel, st.VoiceModelFallback),
		"{voice_provider}", voiceProv,
		"{orch_model}", OrDefault(in.OrchModel, st.OrchModelFallback),
		"{orch_provider}", provider,
		"{voice_cost}", VoiceCost(in.Voice),
		"{orch_cost}", OrchCost(in.Preset, in.OrchModel),
	).Replace(st.Template)
}
