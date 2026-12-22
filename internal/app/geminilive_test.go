package app

import (
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

func TestGeminiLive(t *testing.T) {
	key, v, missing := GeminiLive(config.Gemini{Backend: "aistudio", APIKey: "a"})
	if key != "a" || v != nil || missing != "" || geminiLabel(v) != "Gemini Live" {
		t.Errorf("aistudio = %v %v %q", key, v, missing)
	}
	if _, _, missing := GeminiLive(config.Gemini{Backend: "aistudio"}); missing != "GEMINI_API_KEY" {
		t.Errorf("aistudio without a key: missing = %q", missing)
	}
	// Vertex ignores the AI Studio key: its own key, project and location.
	key, v, missing = GeminiLive(config.Gemini{Backend: "vertex", APIKey: "a", Vertex: config.GeminiVertex{APIKey: "vk", Project: "p", Location: "us-central1"}})
	if key != "vk" || v == nil || v.Project != "p" || v.Location != "us-central1" || missing != "" || geminiLabel(v) != "Gemini Live (Vertex)" {
		t.Errorf("vertex = %v %+v %q", key, v, missing)
	}
	if _, _, missing := GeminiLive(config.Gemini{Backend: "vertex", APIKey: "a", Vertex: config.GeminiVertex{APIKey: "vk", Location: "us-central1"}}); missing != "VERTEX_PROJECT" {
		t.Errorf("vertex without project: missing = %q", missing)
	}
	if _, _, missing := GeminiLive(config.Gemini{Backend: "vertex", Vertex: config.GeminiVertex{Project: "p", Location: "us-central1"}}); missing != "VERTEX_API_KEY" {
		t.Errorf("vertex without key: missing = %q", missing)
	}
}
