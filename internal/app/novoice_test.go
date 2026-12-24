package app

import (
	"context"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

// "No voice for now" is what the person saved. --voice=off alone is a mode of
// one run and says nothing about it, and --voice=gemini wins over it.
func TestNoVoiceIsTheSavedChoice(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool // the saved voice.enabled
		flag    string
		mode    string
		noVoice bool
	}{
		{"saved", false, VoiceOn, VoiceOff, true},
		{"only --voice=off", true, VoiceOff, VoiceOff, false},
		{"--voice=gemini over the saved choice", false, VoiceGemini, VoiceGemini, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.Gemini.APIKey = "AIza-test-not-used"
			cfg.Brain.Enabled = false
			cfg.Voice.Enabled = tc.enabled
			a, err := Build(cfg, Options{Voice: tc.flag, Herdr: HerdrMock, Drain: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			if err := a.Listen(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- a.Run(ctx) }()
			var st web.StateResponse
			getJSON(t, a.URL()+"/api/state", &st)
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if st.Voice.Mode != tc.mode || st.Voice.NoVoice != tc.noVoice {
				t.Errorf("mode %q, no_voice %v; want %q, %v", st.Voice.Mode, st.Voice.NoVoice, tc.mode, tc.noVoice)
			}
		})
	}
}
