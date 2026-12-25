package herdrcore_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
)

// agy reports itself as "antigravity" (recorded). It must have the kind it has
// before its first report, in the list and in the events.
func TestAgyKindIsAgy(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "factory", "testdata", "agy-working.get.json"))
	if err != nil {
		t.Fatal(err)
	}
	var term hc.Terminal
	if err := json.Unmarshal(raw, &term); err != nil {
		t.Fatal(err)
	}
	b, srv := newBackend(t)
	srv.Add(term)
	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()
	agents, err := b.ListAgents(ctx)
	if err != nil || len(agents) != 1 || agents[0].Agent != "agy" {
		t.Errorf("agents = %+v, %v, want one agy", agents, err)
	}
	ch := b.Subscribe(ctx, term.Address)
	awaitSubscribers(t, srv, 1)
	srv.SetStatus(term.Address, &hc.Status{App: term.Status.App, State: "done"})
	if ev := receive(t, ch); ev.Agent != "agy" {
		t.Errorf("event = %+v, want agy", ev)
	}
}
