package supervisor

import (
	"context"
	"errors"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// computerTransition handles the loss and the return of herdr's connection
// to another computer. The loss is said once, for the computer; the return
// only when one of its agents still waits for an answer.
func (s *Supervisor) computerTransition(ctx context.Context, t herdr.Transition) {
	agents, err := s.store.SetUnreachable(t.Computer, t.Unreachable)
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", "", map[string]any{"error": err.Error()})
	}
	s.log.Log(logSource, "agent.computer", "", map[string]any{"computer": t.Computer, "unreachable": t.Unreachable, "agents": len(agents)})
	s.invalidateBriefing()
	heard := map[string]bool{}
	for _, a := range agents {
		if !s.paneMuted(ctx, a.PaneID) {
			heard[a.PaneID] = true
		}
	}
	if t.Unreachable {
		if len(heard) > 0 {
			s.push("", "I can't reach "+t.Computer+" right now.", voice.UrgencyIdle)
		}
		return
	}
	var waiting []string
	for _, q := range s.store.Questions() {
		if heard[q.PaneID] && !s.heldQuestion(q.ID) {
			if asking, known := s.stillAsking(ctx, q); asking || !known {
				waiting = append(waiting, aliasOr(s.sayOf(q.PaneID)))
			}
		}
	}
	if len(waiting) > 0 {
		s.push("", t.Computer+" is back. Still waiting for your answer: "+joinSpoken(waiting)+".", voice.UrgencyIdle)
	}
}

// notSentLine is otherwise, or that the agent's computer cannot be reached
// when that is why nothing was sent.
func notSentLine(err error, otherwise string) string {
	if lost := (*herdr.UnreachableError)(nil); errors.As(err, &lost) {
		return lost.Error() + ", so nothing was sent."
	}
	return otherwise
}
