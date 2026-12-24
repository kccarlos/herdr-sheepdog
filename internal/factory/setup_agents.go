package factory

import (
	"context"
	"slices"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
)

// SetupAgent is a CLI the factory launches, as probed (GET /api/factory/agents).
// Known false: no probe could tell yet. PromptFlag takes the first message
// (agy -i=); empty means the last argument. Install is its maker's page.
type SetupAgent struct {
	CLI        string `json:"cli"`
	Name       string `json:"name"`
	Known      bool   `json:"known"`
	Installed  bool   `json:"installed"`
	SignedIn   bool   `json:"signed_in"`
	PromptFlag string `json:"prompt_flag,omitempty"`
	Install    string `json:"install"`
}

// The CLIs of cliProbeArgv, in the order the panel lists them.
var setupAgentNames = []SetupAgent{
	{CLI: "claude", Name: "Claude Code", Install: "https://code.claude.com/docs/en/setup"},
	{CLI: world.CodexCLI, Name: "Codex", Install: "https://github.com/openai/codex"},
	{CLI: world.AgyCLI, Name: "Antigravity CLI", PromptFlag: "-i=", Install: "https://antigravity.google/docs/getting-started/?tab=cli"},
}

// SetupAgents reads the launches' cache (e.cliProbes) and probes the CLIs with
// no fresh answer, outside e.mu (the cache has its own lock) and past a cancelled request; only answers are
// cached, so a failed probe is asked again next time.
func (e *Engine) SetupAgents(ctx context.Context) []SetupAgent {
	ctx = context.WithoutCancel(ctx)
	e.setupMu.Lock()
	defer e.setupMu.Unlock()
	fresh := func() (out []SetupAgent, stale []string) {
		e.probeMu.Lock()
		defer e.probeMu.Unlock()
		now := e.now()
		out = slices.Clone(setupAgentNames)
		for i, a := range out {
			p, ok := e.cliProbes[a.CLI]
			if !ok || !p.known || now.Before(p.at) || now.Sub(p.at) >= cliProbeTTL {
				stale = append(stale, a.CLI)
			}
			if ok && p.known {
				out[i].Known, out[i].Installed, out[i].SignedIn = true, p.facts.Installed, p.facts.SignedIn
			}
		}
		return out, stale
	}
	out, stale := fresh()
	if len(stale) > 0 {
		e.probeSetup(ctx, stale)
		out, _ = fresh()
	}
	return out
}

func (e *Engine) probeSetup(ctx context.Context, stale []string) {
	var probed flow.ResolveFacts
	switch {
	case e.probeLaunch != nil:
		probed = e.probeLaunch(ctx, stale)
	case e.HC != nil && e.HC.Socket != "":
		probed = probeResolveFacts(ctx, stale, hcExecRunner(e.HC.Socket))
	}
	e.probeMu.Lock()
	for _, cli := range stale {
		if f, ok := probed.CLIs[cli]; ok {
			if e.cliProbes == nil {
				e.cliProbes = make(map[string]cachedCLIProbe)
			}
			e.cliProbes[cli] = cachedCLIProbe{at: e.now(), facts: f, known: true}
		}
	}
	e.probeMu.Unlock()
}
