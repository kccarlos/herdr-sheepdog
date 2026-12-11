package onboard

import "strings"

// KeyProvider is one API key that `sheepdog keys set` can take: the
// name typed on the command line, the variable it is saved under in the
// env file, and where a person gets one.
type KeyProvider struct {
	ID      string // gemini, deepseek, anthropic, openai, openrouter
	Env     string // GEMINI_API_KEY …
	Label   string // Gemini (Google AI Studio) …
	Console string // where to create a key
	// Kind is the ValidateRequest kind that checks this key live.
	Kind   string
	Preset string // for Kind compat: the preset it names
}

// KeyProviders lists the keys `sheepdog keys set` knows, in the order
// help prints them.
func KeyProviders() []KeyProvider {
	return []KeyProvider{
		{ID: "gemini", Env: "GEMINI_API_KEY", Label: "Gemini (Google AI Studio)", Console: GeminiKeyURL, Kind: "gemini"},
		{ID: "deepseek", Env: "DEEPSEEK_API_KEY", Label: "DeepSeek", Console: "https://platform.deepseek.com/api_keys", Kind: "deepseek"},
		{ID: "anthropic", Env: anthropicService.KeyVar, Label: "Anthropic (Claude)", Console: anthropicService.Console, Kind: "anthropic"},
		{ID: "openai", Env: "OPENAI_API_KEY", Label: "OpenAI", Console: "https://platform.openai.com/api-keys", Kind: "openai"},
		{ID: "openrouter", Env: "OPENROUTER_API_KEY", Label: "OpenRouter", Console: "https://openrouter.ai/keys", Kind: "compat", Preset: "openrouter"},
	}
}

// KeyProviderByID finds a provider by the name typed (case ignored).
func KeyProviderByID(id string) (KeyProvider, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range KeyProviders() {
		if p.ID == id {
			return p, true
		}
	}
	return KeyProvider{}, false
}

// KeyProviderByEnv finds the provider whose key lives in env.
func KeyProviderByEnv(env string) (KeyProvider, bool) {
	for _, p := range KeyProviders() {
		if p.Env == env {
			return p, true
		}
	}
	return KeyProvider{}, false
}

// KeyProviderIDs is the list help and errors print.
func KeyProviderIDs() string {
	var ids []string
	for _, p := range KeyProviders() {
		ids = append(ids, p.ID)
	}
	return strings.Join(ids, ", ")
}
