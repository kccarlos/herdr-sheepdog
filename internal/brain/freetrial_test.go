package brain_test

import (
	"testing"
	"time"

	"google.golang.org/genai"

	. "github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
)

// The free-limit notice goes away by itself: after a day, or as soon as Gemini
// answers again (the limit reset, or billing was turned on). A stale one would
// tell a paying user to pay.
func TestFreeLimitNoticeEnds(t *testing.T) {
	refused := braintest.Step{Err: genai.APIError{Code: 429, Message: "quotaId:GenerateRequestsPerDayPerProjectPerModel-FreeTier", Status: "RESOURCE_EXHAUSTED"}}
	start := func() (*harness, *fakeClock) {
		clock := &fakeClock{now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)}
		gm := answering("Fine.")
		gm.Add(refused)
		h := newHarness(t, gm, func(c *Config) { c.Provider, c.Model, c.Now = ProviderGemini, DefaultModel, clock.Now })
		_ = h.brain.AddProvider(ProviderDeepSeek, answering("Fine."))
		if _, err := h.ask("how is auth?", "auth"); err != nil {
			t.Fatal(err)
		}
		if h.brain.FreeTrial() != FreeTrialNotice {
			t.Fatal("no notice after the refusal")
		}
		return h, clock
	}

	h, clock := start()
	clock.Add(24*time.Hour - time.Second)
	if h.brain.FreeTrial() == "" {
		t.Error("the notice went away within the day")
	}
	clock.Add(time.Second)
	if n := h.brain.FreeTrial(); n != "" {
		t.Errorf("a day later: %q", n)
	}

	h, clock = start()
	if _, err := h.ask("how is auth?", "auth"); err != nil {
		t.Fatal(err)
	}
	if h.brain.FreeTrial() == "" {
		t.Error("DeepSeek's answer took Gemini's notice away")
	}
	clock.Add(time.Hour) // Gemini is tried again
	if _, err := h.ask("how is auth?", "auth"); err != nil {
		t.Fatal(err)
	}
	if n := h.brain.FreeTrial(); n != "" {
		t.Errorf("after Gemini answered: %q", n)
	}
}
