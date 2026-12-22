package app

import (
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/gemini"
)

// GeminiLive resolves the [gemini] backend into the Live connection
// fields of gemini.Config: the AI Studio key, or on backend "vertex"
// the Vertex key with its project and location. missing names what is
// unset when the Live voice cannot run ("" when it can). The orchestrator keeps
// using the AI Studio key either way.
func GeminiLive(g config.Gemini) (key string, vertex *gemini.Vertex, missing string) {
	if g.Backend != "vertex" {
		if g.APIKey == "" {
			return "", nil, "GEMINI_API_KEY"
		}
		return g.APIKey, nil, ""
	}
	v := g.Vertex
	switch {
	case v.APIKey == "":
		missing = "VERTEX_API_KEY"
	case v.Project == "":
		missing = "VERTEX_PROJECT"
	}
	return v.APIKey, &gemini.Vertex{Project: v.Project, Location: v.Location}, missing
}

// geminiLabel is the voice picker label: which backend Gemini Live runs on.
func geminiLabel(vertex *gemini.Vertex) string {
	if vertex != nil {
		return "Gemini Live (Vertex)"
	}
	return "Gemini Live"
}
