package factory

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// TestSetupAgentsAreTheFactoryCLIs: the panel's Set up with an agent learns of
// only the agent programs the factory itself can launch, each as its probe
// found it, and a second ask within the cache time probes nothing.
func TestSetupAgentsAreTheFactoryCLIs(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	var asked [][]string
	e := &Engine{Now: func() time.Time { return now }}
	e.probeLaunch = func(_ context.Context, clis []string) flow.ResolveFacts {
		asked = append(asked, slices.Clone(clis))
		return flow.ResolveFacts{CLIs: map[string]flow.CLIFacts{
			"claude": {Installed: true},
			"codex":  {},
			"agy":    {Installed: true, SignedIn: true},
			"gemini": {Installed: true, SignedIn: true},
		}}
	}
	got := e.SetupAgents(context.Background())
	var cli []string
	for _, a := range got {
		cli = append(cli, fmt.Sprintf("%s %v %v %s", a.CLI, a.Installed, a.SignedIn, a.PromptFlag))
	}
	if want := []string{"claude true false ", "codex false false ", "agy true true -i="}; !slices.Equal(cli, want) {
		t.Fatalf("agents = %q, want %q", cli, want)
	}
	if len(asked) != 1 || !slices.Equal(asked[0], []string{"claude", "codex", "agy"}) {
		t.Fatalf("probed %v, want the factory's three CLIs once", asked)
	}
	now = now.Add(time.Minute)
	e.SetupAgents(context.Background())
	if len(asked) != 1 {
		t.Fatalf("probed again within the cache time: %v", asked)
	}
	now = now.Add(2 * time.Minute)
	e.SetupAgents(context.Background())
	if len(asked) != 2 {
		t.Fatalf("not probed again after the cache time: %v", asked)
	}
}
