package supervisor

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// The panel builds a card from pending.created before it reads /api/state;
// without the factory field a factory ask would get answer buttons the
// daemon refuses (mods/sheepdog/model/fragments.js, foldQuestions).
func TestPendingCreatedCarriesTheFactoryAsk(t *testing.T) {
	h := newHarness(t)
	p := state.PendingAction{ID: factoryAskPrefix + "ask-1", PaneID: factoryPanePrefix + "p1", Kind: state.PendingAnswerPrompt,
		Question: "Start?", Options: []state.Option{{Label: "Start"}}, Factory: &state.FactoryAsk{Project: "p1", Kind: "gate", ProjectName: "notes"}}
	b, err := json.Marshal(h.sup.pendingCreated(p))
	if err != nil {
		t.Fatal(err)
	}
	if want := `"factory":{"project":"p1","kind":"gate"}`; !strings.Contains(string(b), want) {
		t.Errorf("pending.created = %s, want %s", b, want)
	}
	p.Factory.Task, p.Factory.AskedBy = "T3", "worker"
	if got := factoryAskLine("notes, T3", p, false); got != "notes, T3, the worker asks: Start? Options: 1, Start." {
		t.Errorf("a worker's ask is spoken as %q", got)
	}
	p.Factory = nil
	if b, _ := json.Marshal(h.sup.pendingCreated(p)); strings.Contains(string(b), "factory") {
		t.Errorf("an agent's question carries factory: %s", b)
	}
}
