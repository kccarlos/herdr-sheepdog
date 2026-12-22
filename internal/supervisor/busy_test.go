package supervisor

import (
	"context"
	"net/url"
	"testing"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/prose"
)

// A turn that failed because the provider is busy or did not answer says
// so; another failure does not blame the provider.
func TestFallbackSaysTheProviderIsBusy(t *testing.T) {
	for _, tc := range []struct {
		name, words string
		err         error
		want        string
	}{
		{"503", "what is auth doing?", genai.APIError{Code: 503, Status: "UNAVAILABLE"}, providerBusyLine.English},
		{"no answer in time", "what is auth doing?", &url.Error{Op: "Post", URL: "https://example.test", Err: context.DeadlineExceeded}, providerBusyLine.English},
		{"503 from another provider", "what is auth doing?", &brain.APIError{Status: 503}, providerBusyLine.English},
		{"Chinese", "认证在做什么？", genai.APIError{Code: 503, Status: "UNAVAILABLE"}, providerBusyLine.Chinese},
		{"our own request", "what is auth doing?", genai.APIError{Code: 400, Status: "INVALID_ARGUMENT"}, brainFailedLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Twice: a busy provider may be retried once within the turn.
			h := newBrainHarness(t, braintest.NewModel(braintest.Step{Err: tc.err}, braintest.Step{Err: tc.err}))
			if res := h.say(tc.words); res.Spoken != tc.want {
				t.Errorf("spoken = %q, want %q", res.Spoken, tc.want)
			}
		})
	}
	if spoken, overflow := prose.EarLine(providerBusyLine.English, ""); spoken != providerBusyLine.English || overflow != "" {
		t.Errorf("EarLine cut the line: %q, %q", spoken, overflow)
	}
}
