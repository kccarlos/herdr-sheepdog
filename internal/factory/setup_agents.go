package factory

import (
	"context"
	"slices"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
)

// SetupAgent is an agent program the factory can launch, and what its probe
// found: the herdr-app panel's Set up with an agent opens an installed one
// (GET /api/factory/agents). PromptFlag is how it takes a first message: empty
// for its last argument, else this flag joined to the message (agy -i=).
// Install is its maker's install page.
type SetupAgent struct {
	CLI        string `json:"cli"`
	Name       string `json:"name"`
	Installed  bool   `json:"installed"`
	SignedIn   bool   `json:"signed_in"`
	PromptFlag string `json:"prompt_flag,omitempty"`
	Install    string `json:"install"`
}

var setupAgentNames = []SetupAgent{
	{CLI: "claude", Name: "Claude Code", Install: "https://code.claude.com/docs/en/setup"},
	{CLI: world.CodexCLI, Name: "Codex", Install: "https://github.com/openai/codex"},
	{CLI: world.AgyCLI, Name: "Antigravity CLI", PromptFlag: "-i=", Install: "https://antigravity.google/cli"},
}

// SetupAgents probes the factory's CLIs in herdr-core's shell, where the
// factory launches them, at most once per cliProbeTTL; a probe that could not
// tell counts as not installed. It does not take e.mu, so a slow probe never
// holds a pass.
func (e *Engine) SetupAgents(ctx context.Context) []SetupAgent {
	e.setupMu.Lock()
	defer e.setupMu.Unlock()
	if now := e.now(); e.setupAt.IsZero() || now.Before(e.setupAt) || now.Sub(e.setupAt) >= cliProbeTTL {
		clis := make([]string, len(setupAgentNames))
		for i, a := range setupAgentNames {
			clis[i] = a.CLI
		}
		var probed map[string]flow.CLIFacts
		switch {
		case e.probeLaunch != nil:
			probed = e.probeLaunch(ctx, clis).CLIs
		case e.HC != nil && e.HC.Socket != "":
			probed = probeResolveFacts(ctx, clis, hcExecRunner(e.HC.Socket)).CLIs
		}
		e.setupAgents, e.setupAt = slices.Clone(setupAgentNames), now
		for i := range e.setupAgents {
			f := probed[e.setupAgents[i].CLI]
			e.setupAgents[i].Installed, e.setupAgents[i].SignedIn = f.Installed, f.SignedIn
		}
	}
	return slices.Clone(e.setupAgents)
}
