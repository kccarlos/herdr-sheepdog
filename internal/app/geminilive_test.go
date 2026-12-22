package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/gemini"
)

// A used-up or refused key names the way to use one of the keys left
// over; another failure, provider or backend does not.
func TestVoiceIssueNamesTheUnusedKeys(t *testing.T) {
	old := config.Gemini{APIKey: "a", OldKeys: []string{"b"}}
	quota, badKey := errors.New("429: You exceeded your current quota"), errors.New("close 1007: API key not valid")
	refused := fmt.Errorf("%w: websocket: bad handshake", gemini.ErrRateLimited)
	for _, tc := range []struct {
		provider string
		err      error
		g        config.Gemini
		want     bool
	}{
		{VoiceGemini, quota, old, true},
		{VoiceGemini, badKey, old, true},
		{VoiceGemini, refused, old, true},
		{VoiceGemini, errors.New("no route to host"), old, false},
		{VoiceGemini, quota, config.Gemini{APIKey: "a"}, false},
		{VoiceGemini, refused, config.Gemini{Backend: "vertex", OldKeys: old.OldKeys}, false},
		{VoiceOpenAI, badKey, old, false},
	} {
		got := voiceIssueText(tc.provider, tc.err, time.Second, tc.g.OldKeysNote())
		if strings.Contains(got, "sheepdog keys set gemini") != tc.want {
			t.Errorf("%s, %v: %q, want the command: %v", tc.provider, tc.err, got, tc.want)
		}
	}
}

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
