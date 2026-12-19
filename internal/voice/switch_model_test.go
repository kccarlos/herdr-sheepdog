package voice

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The picker's list: default first, then the running model, then the
// rest, never a repeat or an empty id. Catches the selected (remembered
// or configured) model missing from the list, which would leave the
// picker showing nothing selected and the PUT refusing the running model.
func TestModelChoices(t *testing.T) {
	got := ModelChoices("live-1", "picked", "configured", "live-1", "", "picked", "old")
	var ids []string
	for _, m := range got {
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "live-1,picked,configured,old" || !got[0].Default || got[1].Default {
		t.Errorf("choices = %+v", got)
	}
	if got := ModelChoices("", ""); got == nil || len(got) != 0 {
		t.Errorf("empty = %#v, want an empty non-nil list", got)
	}
}

// modelSwitcher is a gemini/openai Switcher whose New records the model
// it was asked for and can be made to fail.
type modelSwitcher struct {
	sw    *Switcher
	asked []string
	fail  error
	gate  chan struct{} // when set, New waits for it
	inNew chan struct{}
}

func newModelSwitcher(t *testing.T) *modelSwitcher {
	t.Helper()
	m := &modelSwitcher{}
	mk := func(name string) func(string) (Session, error) {
		return func(model string) (Session, error) {
			if m.inNew != nil {
				m.inNew <- struct{}{}
			}
			if m.gate != nil {
				<-m.gate
			}
			m.asked = append(m.asked, name+"/"+model)
			if m.fail != nil {
				return nil, m.fail
			}
			return newFake(name + "/" + model), nil
		}
	}
	sw, err := NewSwitcher([]Provider{
		{ProviderInfo: ProviderInfo{ID: "gemini", Available: true, Model: "g-conf", DefaultModel: "g-def", Builtin: []string{"g-def", "g-old"}, ModelsSource: "builtin"}, New: mk("gemini")},
		{ProviderInfo: ProviderInfo{ID: "openai", Available: true, Model: "o-def", DefaultModel: "o-def", Builtin: []string{"o-def"}, ModelsSource: "builtin"}, New: mk("openai")},
	}, "gemini", nil)
	if err != nil {
		t.Fatal(err)
	}
	m.sw = sw
	t.Cleanup(func() { _ = sw.Close() })
	return m
}

func (m *modelSwitcher) model(id string) string {
	for _, p := range m.sw.Providers() {
		if p.ID == id {
			return p.Model
		}
	}
	return "?"
}

// A model change on the running provider builds a new session with that
// model; each provider keeps its own model across provider switches; a
// failed start keeps the old session and model; the same model is a
// no-op. Catches today's same-id short-circuit (a model change that
// does nothing) and a failed switch that still records the new model.
func TestSwitcherSetVoiceModel(t *testing.T) {
	m := newModelSwitcher(t)
	if err := m.sw.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := m.sw.SetVoice("gemini", "g-old", "test"); err != nil {
		t.Fatal(err)
	}
	if m.sw.Model() != "g-old" || m.sw.Current().(*fakeSess).name != "gemini/g-old" {
		t.Fatalf("model %q, session %q", m.sw.Model(), m.sw.Current().(*fakeSess).name)
	}
	if err := m.sw.SetVoice("gemini", "g-old", "test"); err != nil || len(m.asked) != 2 {
		t.Fatalf("same model: %v, New calls %v", err, m.asked)
	}
	if err := m.sw.SetProvider("openai", "test"); err != nil {
		t.Fatal(err)
	}
	if err := m.sw.SetProvider("gemini", "test"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.asked, " "); got != "gemini/g-conf gemini/g-old openai/o-def gemini/g-old" {
		t.Fatalf("New calls = %s", got)
	}
	m.fail = errors.New("dial refused")
	before := m.sw.Current()
	if err := m.sw.SetVoice("gemini", "g-def", "test"); err == nil {
		t.Fatal("failed start: no error")
	}
	if m.sw.Current() != before || m.sw.Model() != "g-old" || m.model("gemini") != "g-old" {
		t.Fatalf("after a failed switch: model %q", m.sw.Model())
	}
}

// Before Start (the daemon's degraded voice, retrying a failed connect)
// a new model is recorded, Changed fires so the retry need not wait out
// its backoff, and the next Start uses the model. Catches a recovery
// from a bad stored model that waits up to 5 minutes or keeps the bad
// model.
func TestSwitcherSetVoiceBeforeStart(t *testing.T) {
	m := newModelSwitcher(t)
	if err := m.sw.SetVoice("gemini", "g-old", "test"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-m.sw.Changed():
	default:
		t.Fatal("Changed did not fire")
	}
	if err := m.sw.RememberModel("openai", "o-x"); err != nil || m.model("openai") != "o-x" {
		t.Fatalf("remember: %v %q", err, m.model("openai"))
	}
	if err := m.sw.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Join(m.asked, " ") != "gemini/g-old" {
		t.Fatalf("New calls = %v", m.asked)
	}
	if err := m.sw.RememberModel("gemini", "g-def"); err == nil {
		t.Error("RememberModel changed the running provider's model without a switch")
	}
}

// CheckVoice: the provider first, then the model against that
// provider's own list (so an OpenAI model is refused for Gemini and the
// reverse); a start in progress is ErrBusy. Catches a cross-provider
// model reaching a session and a busy switch reported as a 502.
func TestSwitcherCheckVoice(t *testing.T) {
	m := newModelSwitcher(t)
	if err := m.sw.CheckVoice("nope", "g-def"); !errors.Is(err, ErrUnknownProvider) {
		t.Errorf("unknown provider: %v", err)
	}
	if err := m.sw.CheckVoice("openai", "g-def"); !errors.Is(err, ErrUnknownModel) || !strings.Contains(err.Error(), "choose one of: o-def") {
		t.Errorf("gemini model on openai: %v", err)
	}
	for _, ok := range []string{"", "g-def", "g-conf", "g-old"} {
		if err := m.sw.CheckVoice("gemini", ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	m.inNew, m.gate = make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- m.sw.Start(context.Background()) }()
	<-m.inNew
	if err := m.sw.SetVoice("gemini", "g-old", "test"); !errors.Is(err, ErrBusy) {
		t.Errorf("during a start: %v", err)
	}
	close(m.gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// SpeakCheck checks the model a switch would run, and only then: a model
// change or a provider change (on that provider's remembered model), not
// a no-op, and a failure says which model. Catches a save that skips the
// check (a bad model then fails only at the next voice session) and a
// check on every no-op save (each one a billed session).
func TestSwitcherSpeakCheck(t *testing.T) {
	var checked []string
	fail := map[string]bool{"g-bad": true}
	check := func(id string) func(context.Context, string) error {
		return func(_ context.Context, model string) error {
			checked = append(checked, id+"/"+model)
			if fail[model] {
				return errors.New("closed 1008")
			}
			return nil
		}
	}
	newS := func(string) (Session, error) { return newFake("s"), nil }
	sw, err := NewSwitcher([]Provider{
		{ProviderInfo: ProviderInfo{ID: "gemini", Available: true, Model: "g-conf", DefaultModel: "g-def"}, New: newS, Check: check("gemini")},
		{ProviderInfo: ProviderInfo{ID: "openai", Available: true, Model: "o-def", DefaultModel: "o-def"}, New: newS, Check: check("openai")},
		{ProviderInfo: ProviderInfo{ID: "plain", Available: true, Model: "p", DefaultModel: "p"}, New: newS},
	}, "gemini", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sw.Close() })
	ctx := context.Background()
	for _, c := range []struct{ id, model string }{{"gemini", ""}, {"gemini", "g-conf"}, {"plain", "p2"}} {
		if err := sw.SpeakCheck(ctx, c.id, c.model); err != nil {
			t.Errorf("%s/%s: %v", c.id, c.model, err)
		}
	}
	if len(checked) != 0 {
		t.Errorf("no-op or uncheckable switch was checked: %v", checked)
	}
	if err := sw.SpeakCheck(ctx, "gemini", "g-def"); err != nil {
		t.Errorf("new model: %v", err)
	}
	if err := sw.SpeakCheck(ctx, "openai", ""); err != nil {
		t.Errorf("provider switch: %v", err)
	}
	err = sw.SpeakCheck(ctx, "gemini", "g-bad")
	if !errors.Is(err, ErrModelCheck) || !strings.Contains(err.Error(), "g-bad") || !strings.Contains(err.Error(), "closed 1008") {
		t.Errorf("failing model: %v", err)
	}
	if strings.Join(checked, ",") != "gemini/g-def,openai/o-def,gemini/g-bad" {
		t.Errorf("checked = %v", checked)
	}
	if sw.Model() != "g-conf" {
		t.Errorf("a check changed the model: %s", sw.Model())
	}
}
