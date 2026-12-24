package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
)

// The files below are as 0.2.26 and 0.2.27 write them. A renamed key or a
// changed format would lose what the person chose at the update; the restart
// tests write and read with the same code, so they cannot see that.
func TestChoicesSavedByOlderVersionsAreRead(t *testing.T) {
	cfg := testConfig(t)
	muted := t.TempDir()
	for name, body := range map[string]string{
		"config.toml":       "[voice]\nname = \"Rover\"\n", // 0.2.26 has no voice.enabled
		"state.json":        `{"agents": {}, "session": {"voice_connected": true, "chattiness": "quiet", "languages": ["de", "en"], "brain_provider": "fake2", "brain_model": "gemini-3.8-flash", "voice_provider": "openai", "voice_models": {"gemini": "studio-pick", "openai": "openai-pick"}}}`,
		"devices.json":      `[{"id": "d1", "name": "Old phone", "kind": "ios", "public_key": "made-up", "hardware": true, "created": "2026-12-20T10:00:00Z", "last_seen": "2026-12-23T10:00:00Z", "last_network": "lan"}]`,
		"push_devices.json": `[{"relay_token": "made-up-relay-token", "content_key": "made-up-key", "environment": "production", "device": "Old phone", "device_id": "d1", "registered_at": "2026-12-20T10:00:00Z"}]`,
		"space_mutes.json":  fmt.Sprintf(`{"version": 1, "spaces": {%q: {"muted_at": "2026-12-23T10:00:00Z", "via": "phone"}}}`, muted),
	} {
		if err := os.WriteFile(filepath.Join(cfg.DataDir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := config.LoadSaved(filepath.Join(cfg.DataDir, "config.toml"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Voice.Enabled || saved.Voice.Name != "Rover" {
		t.Errorf("voice enabled %v, name %q; want on, Rover", saved.Voice.Enabled, saved.Voice.Name)
	}

	a, err := Build(cfg, Options{Voice: VoiceOff, Herdr: HerdrMock, Brain: BrainFake, Drain: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	}()

	var settings struct {
		Chattiness string
		Languages  []string
	}
	getJSON(t, a.URL()+"/api/settings", &settings)
	if settings.Chattiness != "quiet" || !slices.Equal(settings.Languages, []string{"de", "en"}) {
		t.Errorf("settings = %+v", settings)
	}
	var state struct {
		Brain struct{ Provider, Model string }
	}
	getJSON(t, a.URL()+"/api/state", &state)
	if state.Brain.Provider != FakeBrainProvider2 || state.Brain.Model != "gemini-3.8-flash" {
		t.Errorf("brain = %+v", state.Brain)
	}
	var devices struct {
		Devices []struct {
			Name string
			Key  string `json:"public_key"`
		}
	}
	getJSON(t, a.URL()+"/api/devices", &devices)
	if len(devices.Devices) != 1 || devices.Devices[0].Name != "Old phone" || devices.Devices[0].Key != "made-up" {
		b, _ := json.Marshal(devices)
		t.Errorf("devices = %s", b)
	}
	if s := a.store.Snapshot().Session; s.VoiceProvider != "openai" || s.VoiceModels["gemini"] != "studio-pick" || s.VoiceModels["openai"] != "openai-pick" {
		t.Errorf("voice provider %q, models %v", s.VoiceProvider, s.VoiceModels)
	}
	// The same phone registers again: an unchanged record keeps its key and date.
	phone, err := a.push.RegisterDevice(push.Registration{RelayToken: "made-up-relay-token", Environment: push.EnvProduction, Name: "Old phone", DeviceID: "d1"})
	if err != nil || phone.ContentKey != "made-up-key" || !phone.RegisteredAt.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("push device = %+v, %v", phone, err)
	}
	if !a.mutes.Muted(muted) {
		t.Error("the muted space is not muted")
	}
}
