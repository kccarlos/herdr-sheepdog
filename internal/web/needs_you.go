package web

import (
	"context"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// NeedsYou is the number on the app's icon for this computer: what the app
// lists under Needs you, counted as it does from /api/state (SheepdogKit,
// FactoryAgentsList.needsYouCount). A project or a factory counts as itself,
// not as its agents; what was put off or put away does not count.
func (s *Server) NeedsYou(ctx context.Context) int {
	n := 0
	for _, h := range s.projectHeads() {
		if h.NeedsYou > 0 {
			n++
		}
	}
	coordinators := map[string]bool{}
	if f, ok := s.deps.Factory.(interface{ ProjectHeads() []factory.ProjectHead }); ok {
		asks := map[string]bool{}
		for _, q := range s.deps.Store.Questions() {
			asks[q.PaneID] = true
		}
		for _, h := range f.ProjectHeads() {
			if h.CoordinatorPane == "" {
				continue
			}
			coordinators[h.CoordinatorPane] = true
			row, _ := s.deps.Store.Get(h.CoordinatorPane)
			if h.State == "running" && (asks[h.CoordinatorPane] || row.State == herdr.StateBlocked) {
				n++
			}
		}
	}
	if s.deps.Supervisor != nil {
		n += len(s.deps.Supervisor.FactoryQuestions())
	}
	var agents []state.Agent
	for _, a := range s.deps.Store.List() {
		if s.projectTag(a.PaneID) == nil && a.Labels["sheepdog.project"] == "" && !coordinators[a.PaneID] {
			agents = append(agents, a)
		}
	}
	host, ok := s.attentionHost()
	if !ok || !host.HasAttention() {
		for _, a := range agents {
			if a.State == herdr.StateBlocked && !s.putOff(a.PaneID) {
				n++
			}
		}
		return n
	}
	n += host.AttentionState(ctx, agents).Counts.NeedsYou
	if h, ok := s.deps.Supervisor.(sessionHost); ok {
		for _, c := range h.Sessions() {
			if c.Group() == attention.GroupNeedsYou {
				n++
			}
		}
	}
	return n
}
