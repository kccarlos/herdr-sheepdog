package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// The API contract the iOS app builds against: GET /api/voice/providers,
// PUT /api/voice/provider, voice_provider/voice_model on /api/hello and
// /api/state, provider on the /ws status message.
func TestVoiceProviderEndpoints(t *testing.T) {
	h := newHarness(t, harnessOpts{voice: true, switcher: true})
	var got VoiceProvidersResponse
	if code := h.getJSON("/api/voice/providers", &got); code != http.StatusOK || got.Provider != "gemini" || got.Model != "gemini-3.8-live" || len(got.Providers) != 3 {
		t.Fatalf("GET = %d %+v", code, got)
	}
	if p := got.Providers[1]; p.ID != "openai" || p.Label != "GPT-Live" || p.Model != "gpt-live-1" || !p.Available || p.Billing != voice.BillingPerMinute {
		t.Errorf("openai = %+v", p)
	}
	if p := got.Providers[2]; p.Available || p.Reason != "no OTHER_KEY" {
		t.Errorf("other = %+v", p)
	}
	// The raw JSON shape: reason only when unavailable, billing only when
	// per minute.
	_, raw := h.sendJSON(http.MethodGet, "/api/voice/providers", nil, nil)
	if !strings.Contains(raw, `"billing": "per_minute"`) || strings.Count(raw, `"reason"`) != 1 {
		t.Errorf("raw = %s", raw)
	}

	c := dialWS(t, h)
	st := c.expect(wsproto.TypeStatus)
	if st.Provider != "gemini" {
		t.Errorf("ws status provider = %q", st.Provider)
	}
	waitUntil(t, "client attached", h.session.isAttached)

	var e map[string]string
	if code, _ := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "other"}, &e); code != http.StatusBadRequest || !strings.Contains(e["error"], "no OTHER_KEY") {
		t.Errorf("PUT other = %d %v", code, e)
	}
	if code, _ := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "nope"}, &e); code != http.StatusBadRequest || !strings.Contains(e["error"], "unknown provider") {
		t.Errorf("PUT nope = %d %v", code, e)
	}
	if code, raw := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "OpenAI"}, &got); code != http.StatusOK || got.Provider != "openai" || got.Model != "gpt-live-1" {
		t.Fatalf("PUT openai = %d %s", code, raw)
	}
	if ss := h.store.Snapshot().Session; ss.VoiceProvider != "openai" {
		t.Errorf("session.voice_provider = %q", ss.VoiceProvider)
	}
	// The new provider's session got the client state.
	if !h.session2.isAttached() {
		t.Error("client state not replayed onto the new provider")
	}
	var hello HelloResponse
	if h.getJSON("/api/hello", &hello); hello.VoiceProvider != "openai" || hello.VoiceModel != "gpt-live-1" {
		t.Errorf("hello = %+v", hello)
	}
	var state StateResponse
	if h.getJSON("/api/state", &state); state.VoiceProvider != "openai" || state.VoiceModel != "gpt-live-1" {
		t.Errorf("state = %s/%s", state.VoiceProvider, state.VoiceModel)
	}
	// A status from the new session reaches the client with its provider.
	h.session2.emit(voice.EventStatus{Status: voice.StatusConnected, Reason: "standby"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		m := c.expect(wsproto.TypeStatus)
		if m.Provider == "openai" && m.Reason == "standby" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no openai status: %+v", m)
		}
	}
	var changed []string
	for _, ev := range h.log.Tail(0) {
		if ev.Type == "voice.provider_changed" {
			var p struct{ From, To, Via string }
			_ = json.Unmarshal(ev.Payload, &p)
			changed = append(changed, p.From+">"+p.To+"/"+p.Via)
		}
	}
	if strings.Join(changed, " ") != "gemini>openai/api" {
		t.Errorf("voice.provider_changed = %v", changed)
	}
	_ = c.conn.CloseNow()
	waitUntil(t, "client detached", func() bool { return !h.session2.isAttached() })
}

// The model picker's contract: GET lists each provider's models (the
// unavailable one too, as a fixed list), and PUT checks a model against
// that provider's own list before anything switches or is written, then
// keeps an explicit model under the provider's backend key. Catches a
// Gemini model accepted for GPT-Live (decision d), a refused PUT that
// still switches or persists, and a model kept under the wrong key.
func TestVoiceModelPut(t *testing.T) {
	h := newHarness(t, harnessOpts{voice: true, switcher: true})
	var got VoiceProvidersResponse
	h.getJSON("/api/voice/providers", &got)
	if g := got.Providers[0]; g.DefaultModel != "gemini-live-1" || g.ModelsSource != "builtin" || len(g.Models) != 2 || g.Models[0] != (voice.ModelChoice{ID: "gemini-live-1", Default: true}) || g.Models[1].ID != "gemini-3.8-live" {
		t.Errorf("gemini = %+v", g)
	}
	if o := got.Providers[2]; o.ModelsSource != "fixed" || o.Models == nil {
		t.Errorf("unavailable = %+v", o)
	}
	var e map[string]string
	for _, body := range []map[string]any{
		{"provider": "openai", "model": "gemini-live-1"},
		{"provider": "gemini", "model": "gpt-live-1"},
		{"provider": "gemini", "model": "gemini-9-live"},
	} {
		if code, raw := h.sendJSON(http.MethodPut, "/api/voice/provider", body, &e); code != http.StatusBadRequest || !strings.Contains(e["error"], "choose one of") {
			t.Fatalf("PUT %v = %d %s", body, code, raw)
		}
	}
	h.getJSON("/api/voice/providers", &got)
	if ss := h.store.Snapshot().Session; got.Provider != "gemini" || got.Model != "gemini-3.8-live" || ss.VoiceProvider != "" || ss.VoiceModels != nil {
		t.Fatalf("a refused PUT changed something: %s/%s %+v", got.Provider, got.Model, ss)
	}
	if code, raw := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "openai", "model": "gpt-live-1"}, &got); code != http.StatusOK || got.Model != "gpt-live-1" {
		t.Fatalf("PUT openai = %d %s", code, raw)
	}
	if ss := h.store.Snapshot().Session; ss.VoiceProvider != "openai" || len(ss.VoiceModels) != 1 || ss.VoiceModels["openai"] != "gpt-live-1" {
		t.Errorf("session = %+v", ss)
	}
}

// busySwitch is a switcher in the middle of a start or switch.
type busySwitch struct{ VoiceSwitcher }

func (busySwitch) SetVoice(string, string, string) error { return voice.ErrBusy }

// A PUT while the voice is connecting is a 409 the app can retry, and
// keeps nothing. Catches the busy case answered as a 502 (a failed
// switch) or persisted as if it had switched.
func TestVoiceModelPutBusy(t *testing.T) {
	h := newHarness(t, harnessOpts{voice: true, switcher: true, wrapVoice: func(s VoiceSwitcher) VoiceSwitcher { return busySwitch{s} }})
	var e map[string]string
	if code, raw := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "openai", "model": "gpt-live-1"}, &e); code != http.StatusConflict || !strings.Contains(e["error"], "try again") {
		t.Errorf("PUT = %d %s", code, raw)
	}
	if ss := h.store.Snapshot().Session; ss.VoiceProvider != "" || ss.VoiceModels != nil {
		t.Errorf("session = %+v", ss)
	}
}

func TestVoiceProviderEndpointsVoiceOff(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	var got VoiceProvidersResponse
	if code := h.getJSON("/api/voice/providers", &got); code != http.StatusOK || got.Provider != "off" || got.Providers == nil {
		t.Fatalf("GET = %d %+v", code, got)
	}
	if code, _ := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "openai"}, nil); code != http.StatusServiceUnavailable {
		t.Errorf("PUT = %d", code)
	}
	var hello HelloResponse
	if h.getJSON("/api/hello", &hello); hello.VoiceProvider != "off" {
		t.Errorf("hello = %+v", hello)
	}
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestVoiceModelPutChecked: a PUT runs the model it would switch to
// through the speak check first; a model that fails it is a 502 naming a
// fix, and nothing changes or is kept; a no-op PUT is not checked.
// Catches the check being skipped, or a failed check still persisting
// the model.
func TestVoiceModelPutChecked(t *testing.T) {
	var checked []string
	h := newHarness(t, harnessOpts{voice: true, switcher: true, voiceCheck: func(_ context.Context, model string) error {
		checked = append(checked, model)
		return errors.New("websocket: close 1008")
	}})
	var e map[string]string
	code, raw := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "gemini", "model": "gemini-live-1"}, &e)
	if code != http.StatusBadGateway || !strings.Contains(e["error"], "did not say a test sentence") || !strings.Contains(e["error"], "pick another model") {
		t.Fatalf("failing model = %d %s", code, raw)
	}
	var got VoiceProvidersResponse
	h.getJSON("/api/voice/providers", &got)
	if ss := h.store.Snapshot().Session; got.Model != "gemini-3.8-live" || ss.VoiceProvider != "" || ss.VoiceModels != nil {
		t.Errorf("a failed check changed something: %s %+v", got.Model, ss)
	}
	if code, raw := h.sendJSON(http.MethodPut, "/api/voice/provider", map[string]any{"provider": "gemini", "model": "gemini-3.8-live"}, &got); code != http.StatusOK {
		t.Errorf("same model = %d %s", code, raw)
	}
	if strings.Join(checked, ",") != "gemini-live-1" {
		t.Errorf("checked = %v", checked)
	}
}
