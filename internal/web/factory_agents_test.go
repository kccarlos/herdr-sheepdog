package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

type agentsFactory struct{ stubFactory }

func (agentsFactory) SetupAgents(context.Context) []factory.SetupAgent {
	return []factory.SetupAgent{{CLI: "codex", Name: "Codex", Installed: true, SignedIn: true}}
}

// TestFactoryAgentsRoute: the herdr-app panel on this computer, with no
// ticket, reads the agents the factory can launch.
func TestFactoryAgentsRoute(t *testing.T) {
	dir := t.TempDir()
	elog, err := eventlog.Open(dir, eventlog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = elog.Close() })
	st, err := state.Open(filepath.Join(dir, "state.json"), state.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv, err := New(Deps{Log: elog, Store: st, DataDir: dir, Factory: &agentsFactory{}})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/factory/agents", nil)
	r.RemoteAddr, r.Host = "127.0.0.1:5000", "127.0.0.1:7777"
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	var body struct{ Agents []factory.SetupAgent }
	if err := json.Unmarshal(w.Body.Bytes(), &body); w.Code != http.StatusOK || err != nil || len(body.Agents) != 1 || body.Agents[0].CLI != "codex" || !body.Agents[0].SignedIn {
		t.Fatalf("GET /api/factory/agents = %d %s", w.Code, w.Body)
	}
}
