package factory

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// TestSetupAgentsAreTheFactoryCLIs: the panel's Set up with an agent learns of
// only the agent programs the factory itself can launch, each as its probe
// found it; answers are shared with the launches' cache, a CLI the probe could
// not tell about is "not known" and asked again, and a cancelled request does
// not cancel the probe.
func TestSetupAgentsAreTheFactoryCLIs(t *testing.T) {
	if want := slices.Sorted(maps.Keys(cliProbeArgv)); !slices.Equal(slices.Sorted(slices.Values(setupCLIs())), want) {
		t.Fatalf("setup agents %v, want the probed CLIs %v", setupCLIs(), want)
	}
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	var asked [][]string
	e := &Engine{Now: func() time.Time { return now }}
	e.probeLaunch = func(ctx context.Context, clis []string) flow.ResolveFacts {
		if ctx.Err() != nil {
			t.Errorf("probe ran with a cancelled context")
		}
		asked = append(asked, slices.Clone(clis))
		return flow.ResolveFacts{CLIs: map[string]flow.CLIFacts{ // codex: the probe could not tell
			"claude": {Installed: true},
			"agy":    {Installed: true, SignedIn: true},
			"gemini": {Installed: true, SignedIn: true},
		}}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := e.SetupAgents(ctx)
	var cli []string
	for _, a := range got {
		cli = append(cli, fmt.Sprintf("%s %v %v %v %s", a.CLI, a.Known, a.Installed, a.SignedIn, a.PromptFlag))
	}
	if want := []string{"claude true true false ", "codex false false false ", "agy true true true -i="}; !slices.Equal(cli, want) {
		t.Fatalf("agents = %q, want %q", cli, want)
	}
	if len(asked) != 1 || !slices.Equal(asked[0], []string{"claude", "codex", "agy"}) {
		t.Fatalf("probed %v, want the factory's three CLIs once", asked)
	}
	if p := e.cliProbes["claude"]; !p.known || !p.facts.Installed {
		t.Fatalf("launch cache has claude %+v, want the answer", p)
	}
	now = now.Add(time.Minute)
	e.SetupAgents(context.Background())
	if len(asked) != 2 || !slices.Equal(asked[1], []string{"codex"}) {
		t.Fatalf("within the cache time probed %v, want only the unknown codex again", asked)
	}
	now = now.Add(2 * time.Minute)
	e.SetupAgents(context.Background())
	if len(asked) != 3 || len(asked[2]) != 3 {
		t.Fatalf("not probed again after the cache time: %v", asked)
	}
}

func setupCLIs() []string {
	var out []string
	for _, a := range setupAgentNames {
		out = append(out, a.CLI)
	}
	return out
}
