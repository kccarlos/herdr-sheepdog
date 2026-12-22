package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

var (
	_ factorySettings  = (*factory.Engine)(nil)
	_ http.HandlerFunc = (&Server{}).handleFactorySettings
)

// TestFactorySettingsRoutes verifies GET /api/factory/settings, GET/POST
// /api/factory/projects/{id}/settings, proof_required, and paired propose + Save.
func TestFactorySettingsRoutes(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	s0 := flow.DefaultSettings()
	s0.MaxRunning = 1
	coordHash := sha256.Sum256([]byte("tok-coord"))
	if err := factory.SaveState(f.paths.State("proj-demo"), flow.State{
		Seq: 1, Settings: s0, Project: flow.Project{ID: "proj-demo", RunTokenHash: hex.EncodeToString(coordHash[:]), Folder: filepath.Join(f.dir, "repo"), Goal: "demo", Started: true},
	}); err != nil {
		t.Fatal(err)
	}
	for _, req := range [][2]string{{http.MethodGet, "/api/factory/settings"}, {http.MethodGet, "/api/factory/projects/proj-demo/settings"}, {http.MethodPost, "/api/factory/projects/proj-demo/settings"}} {
		if w := f.doRemote(req[0], req[1], nil, ""); w.Code != http.StatusUnauthorized {
			t.Fatalf("remote %s %s = %d, want 401", req[0], req[1], w.Code)
		}
	}
	wDef := f.doLoopback(http.MethodGet, "/api/factory/settings", nil, "")
	var rowsResp struct {
		Protocol int               `json:"protocol"`
		Rows     []flow.SettingRow `json:"rows"`
	}
	if wDef.Code != http.StatusOK || json.Unmarshal(wDef.Body.Bytes(), &rowsResp) != nil ||
		rowsResp.Protocol != 1 || len(rowsResp.Rows) != len(flow.DefaultSettings().Rows()) {
		t.Fatalf("GET /api/factory/settings = %d %s", wDef.Code, wDef.Body.String())
	}
	if w := f.doLoopback(http.MethodGet, "/api/factory/projects/missing/settings", nil, ""); w.Code != http.StatusNotFound {
		t.Fatalf("unknown project GET settings = %d, want 404", w.Code)
	}
	if w := f.doLoopback(http.MethodGet, "/api/factory/projects/proj-demo/settings", nil, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"max_running"`) {
		t.Fatalf("project GET settings = %d %s", w.Code, w.Body.String())
	}
	wNoTicket := f.doLoopback(http.MethodPost, "/api/factory/projects/proj-demo/settings", map[string]string{"name": "max_running", "value": "2"}, "")
	if wNoTicket.Code != http.StatusForbidden || !strings.Contains(wNoTicket.Body.String(), "proof_required") || len(f.eng.Asks(true)) != 0 {
		t.Fatalf("ticketless POST = %d %s (asks=%d), want 403 proof_required", wNoTicket.Code, wNoTicket.Body.String(), len(f.eng.Asks(true)))
	}
	// The command line's route: a run's token goes to the engine's acceptance
	// step; without one it opens the same card, saves nothing, and a program
	// with no ticket cannot answer it.
	args := map[string]string{"name": "max_running", "value": "4", "why": "x"}
	if w := f.doLoopback(http.MethodPost, "/api/factory/setting", map[string]any{"project": "proj-demo", "token": "tok-x", "args": args}, ""); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_token") || len(f.eng.Asks(true)) != 0 {
		t.Fatalf("setting with an unknown token = %d %s, want 400 invalid_token", w.Code, w.Body.String())
	}
	if w := f.doLoopback(http.MethodPost, "/api/factory/setting", map[string]any{"project": "proj-demo", "args": args}, ""); w.Code != http.StatusOK || len(f.eng.Asks(true)) != 1 {
		t.Fatalf("owner's terminal setting = %d %s, want 200 and one card", w.Code, w.Body.String())
	}
	if w := f.doLoopback(http.MethodPost, "/api/factory/asks/"+f.eng.Asks(true)[0].ID+"/answer", map[string]string{"option": flow.RuleOptionSave}, ""); w.Code != http.StatusForbidden {
		t.Fatalf("ticketless answer = %d %s, want 403", w.Code, w.Body.String())
	}
	if st, err := factory.LoadState(f.paths.State("proj-demo")); err != nil || st.Settings.MaxRunning != 1 {
		t.Fatalf("a proposal saved MaxRunning = %d (err=%v), want 1", st.Settings.MaxRunning, err)
	}
	// The coordinator's token names the project and carries the proposal.
	args["value"] = "5"
	if w := f.doLoopback(http.MethodPost, "/api/factory/setting", map[string]any{"token": "tok-coord", "args": args}, ""); w.Code != http.StatusOK || len(f.eng.Asks(true)) != 1 || f.eng.Asks(true)[0].Set.Value != "5" {
		t.Fatalf("coordinator's setting = %d %s, want 200 and one card for 5", w.Code, w.Body.String())
	}
	_, ticket := f.enrollAndSignInApp("Test Browser", DeviceBrowser)
	// The page words its buttons and hints from these.
	for tk, paired := range map[string]bool{"": false, ticket: true} {
		w := f.doLoopback(http.MethodGet, "/api/factory/asks", nil, tk)
		var got struct {
			OS     string `json:"os"`
			Paired bool   `json:"paired"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.OS != runtime.GOOS || got.Paired != paired {
			t.Fatalf("asks (paired %v) = %d %s", paired, w.Code, w.Body.String())
		}
	}
	if w := f.doLoopback(http.MethodPost, "/api/factory/projects/proj-demo/settings", map[string]string{"name": "review_rounds", "value": "0"}, ticket); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Reviews before a merge 0: allowed 1–5") {
		t.Fatalf("bad value POST = %d %s, want 400 Reviews before a merge 0: allowed 1–5", w.Code, w.Body.String())
	}
	if w := f.doLoopback(http.MethodPost, "/api/factory/projects/proj-demo/settings", map[string]string{"name": "max_running", "value": "2"}, ticket); w.Code != http.StatusOK {
		t.Fatalf("paired POST = %d %s, want 200", w.Code, w.Body.String())
	}
	asks := f.eng.Asks(true)
	if len(asks) != 1 || asks[0].Question != "This project: Tasks at once 2 (now 1). Save?" || asks[0].Set == nil {
		t.Fatalf("opened setting ask = %+v", asks)
	}
	if w := f.doLoopback(http.MethodPost, "/api/factory/asks/"+asks[0].ID+"/answer", map[string]string{"option": flow.RuleOptionSave}, ticket); w.Code != http.StatusOK {
		t.Fatalf("POST answer Save = %d %s, want 200", w.Code, w.Body.String())
	}
	if st, err := factory.LoadState(f.paths.State("proj-demo")); err != nil || st.Settings.MaxRunning != 2 {
		t.Fatalf("saved MaxRunning = %d (err=%v), want 2", st.Settings.MaxRunning, err)
	}
}

func TestFactorySettingsBlankProjectIDReturns404(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	if w := f.doLoopback(http.MethodGet, "/api/factory/projects/%20/settings", nil, ""); w.Code != http.StatusNotFound {
		t.Fatalf("GET /api/factory/projects/%%20/settings = %d %s, want 404", w.Code, w.Body.String())
	}
}

func TestFactorySettingsModelsRouteRefusesUnlaunchable(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	if err := factory.SaveState(f.paths.State("proj-demo"), flow.State{
		Seq: 1, Settings: flow.DefaultSettings(), Project: flow.Project{ID: "proj-demo", Folder: filepath.Join(f.dir, "repo"), Goal: "demo", Started: true},
	}); err != nil {
		t.Fatal(err)
	}
	wDef := f.doLoopback(http.MethodGet, "/api/factory/settings", nil, "")
	if wDef.Code != http.StatusOK || !strings.Contains(wDef.Body.String(), `"models.worker"`) || !strings.Contains(wDef.Body.String(), `"clis"`) {
		t.Fatalf("GET /api/factory/settings = %d %s, want models.worker with clis", wDef.Code, wDef.Body.String())
	}
	_, ticket := f.enrollAndSignInApp("Test Browser", DeviceBrowser)
	wBad := f.doLoopback(http.MethodPost, "/api/factory/projects/proj-demo/settings", map[string]string{"name": "models.retro", "value": "codex/gpt-6.2-sol/medium"}, ticket)
	if wBad.Code != http.StatusBadRequest || !strings.Contains(wBad.Body.String(), `"not_launchable"`) || !strings.Contains(wBad.Body.String(), "Second look models: cannot use codex yet") {
		t.Fatalf("POST models.retro=codex = %d %s, want 400 not_launchable", wBad.Code, wBad.Body.String())
	}
	// The terminal's route (the panel's) sends the same refusal: its code, its
	// words and its fix, not one "code: why" string.
	wTerm := f.doLoopback(http.MethodPost, "/api/factory/setting", map[string]any{"project": "proj-demo", "args": map[string]string{"name": "models.retro", "value": "codex/gpt-6.2-sol/medium", "why": "x"}}, "")
	var ref struct{ Code, Error, Fix string }
	if wTerm.Code != http.StatusBadRequest || json.Unmarshal(wTerm.Body.Bytes(), &ref) != nil || ref.Code != "not_launchable" || !strings.HasPrefix(ref.Error, "Second look models: cannot use codex yet") {
		t.Fatalf("terminal POST models.retro=codex = %d %s, want code not_launchable and its words", wTerm.Code, wTerm.Body.String())
	}
}

// TestFactorySettingsRoutesSendWords: both GET routes send every row with its
// name, explanation and group, the model rows included (they are decorated on the way).
func TestFactorySettingsRoutesSendWords(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	if err := factory.SaveState(f.paths.State("proj-demo"), flow.State{
		Seq: 1, Settings: flow.DefaultSettings(), Project: flow.Project{ID: "proj-demo", Folder: filepath.Join(f.dir, "repo"), Goal: "demo", Started: true},
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/factory/settings", "/api/factory/projects/proj-demo/settings"} {
		w := f.doLoopback(http.MethodGet, path, nil, "")
		var resp struct {
			Rows []struct{ Name, Label, Help, Group string }
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &resp) != nil || len(resp.Rows) != len(flow.DefaultSettings().Rows()) {
			t.Fatalf("GET %s = %d %s", path, w.Code, w.Body.String())
		}
		for _, r := range resp.Rows {
			if r.Label == "" || r.Help == "" || r.Group == "" {
				t.Errorf("GET %s: row %s has no words: %+v", path, r.Name, r)
			}
		}
	}
}
