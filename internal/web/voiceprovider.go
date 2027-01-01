package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// VoiceSwitcher is the runtime voice provider switch (voice.Switcher).
type VoiceSwitcher interface {
	Provider() string
	Model() string
	Providers() []voice.ProviderInfo
	MemoryKey(id string) string
	CheckVoice(id, model string) error
	SpeakCheck(ctx context.Context, id, model string) error
	SetVoice(id, model, via string) error
	SetLiveModels(id string, models []string)
}

// voiceCheckTimeout bounds the voice check of a PUT /api/voice/provider:
// one Live session that must say one sentence. Clients wait longer than
// this for the PUT.
const voiceCheckTimeout = 15 * time.Second

// VoiceProvidersResponse is the body of GET /api/voice/providers and PUT
// /api/voice/provider: the current provider and model, and every
// provider, unavailable ones with the reason.
type VoiceProvidersResponse struct {
	Provider  string               `json:"provider"`
	Model     string               `json:"model"`
	Providers []voice.ProviderInfo `json:"providers"`
}

// SetVoiceProviderRequest is the body of PUT /api/voice/provider. Model
// is optional: empty means the provider's remembered model.
type SetVoiceProviderRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
}

// voiceProvider is the current provider id, "off" without a voice.
func (s *Server) voiceProvider() string {
	if s.deps.VoiceSwitch == nil {
		return "off"
	}
	return s.deps.VoiceSwitch.Provider()
}

// voiceModel is the current provider's model, "" without a voice.
func (s *Server) voiceModel() string {
	if s.deps.VoiceSwitch == nil {
		return ""
	}
	return s.deps.VoiceSwitch.Model()
}

// voiceProvidersResponse is the GET shape. A provider whose live model
// list is due gets a background fetch; with wait (GET ?refresh=1) the
// answer waits for it a little (withLiveModels).
func (s *Server) voiceProvidersResponse(ctx context.Context, wait bool) VoiceProvidersResponse {
	resp := VoiceProvidersResponse{Provider: s.voiceProvider(), Model: s.voiceModel(), Providers: []voice.ProviderInfo{}}
	if s.deps.VoiceSwitch != nil {
		resp.Providers = s.withLiveModels(ctx, s.deps.VoiceSwitch.Providers(), wait)
	}
	return resp
}

// handleVoiceProviders answers the voice providers and the current one.
// It never waits on a provider's API, except with ?refresh=1 (at most
// voiceModelsRefreshWait).
func (s *Server) handleVoiceProviders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.voiceProvidersResponse(r.Context(), r.URL.Query().Get("refresh") == "1"))
}

// handleSetVoiceProvider switches the voice provider and, with a model,
// the model: the current voice session closes and the new one opens
// (GPT-Live: on the next speech or push). The choice is kept in the state
// file (session.voice_provider, and session.voice_models under the
// provider's backend key when a model was given) and wins over the
// configuration on restart. Before anything changes, the model the
// switch would run is checked for real (voice.Switcher.SpeakCheck: one
// session that must say one sentence), so a model that cannot run fails
// here instead of at the next voice session. An unknown or unavailable
// provider, or a model not in the provider's list, is a 400 with the
// reason; a start or switch in progress a 409; a model that fails the
// check, or a new session that fails to start, a 502 (the old one keeps
// running and nothing is kept).
func (s *Server) handleSetVoiceProvider(w http.ResponseWriter, r *http.Request) {
	if s.deps.VoiceSwitch == nil {
		msg := "the voice is off (--voice=off)"
		if s.deps.NoVoice {
			msg = "no voice is set up; run sheepdog setup on the computer to add one"
		}
		writeError(w, http.StatusServiceUnavailable, msg)
		return
	}
	var req SetVoiceProviderRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	if s.hub.inCall() {
		writeError(w, http.StatusConflict, "a call to an agent is on; change the voice when it is over")
		return
	}
	id := strings.ToLower(strings.TrimSpace(req.Provider))
	model := strings.TrimSpace(req.Model)
	err := s.deps.VoiceSwitch.CheckVoice(id, model)
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), voiceCheckTimeout)
		err = s.deps.VoiceSwitch.SpeakCheck(ctx, id, model)
		cancel()
	}
	if err == nil {
		err = s.deps.VoiceSwitch.SetVoice(id, model, "api")
	}
	if err != nil {
		status := http.StatusBadGateway
		switch {
		case errors.Is(err, voice.ErrUnknownProvider), errors.Is(err, voice.ErrUnavailableProvider), errors.Is(err, voice.ErrUnknownModel):
			status = http.StatusBadRequest
		case errors.Is(err, voice.ErrBusy):
			status = http.StatusConflict
		}
		msg := "provider " + strconv.Quote(id) + ": " + err.Error()
		if errors.Is(err, voice.ErrModelCheck) {
			msg += "; pick another model"
		}
		writeError(w, status, msg)
		return
	}
	provider := s.deps.VoiceSwitch.Provider()
	key := s.deps.VoiceSwitch.MemoryKey(provider)
	if err := s.deps.Store.UpdateSession(func(ss *state.Session) {
		ss.VoiceProvider = provider
		if model != "" && key != "" {
			if ss.VoiceModels == nil {
				ss.VoiceModels = map[string]string{}
			}
			ss.VoiceModels[key] = model
		}
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "persist: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.voiceProvidersResponse(r.Context(), false))
}
