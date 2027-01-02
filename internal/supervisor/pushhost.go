package supervisor

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// What the phone notifications ask about what they sent or still hold back
// (push.Host): none of it changes anything.

// PushAsks reports whether the question the notification n is about is still
// open. A question that was put off or muted is open too: only an answer
// settles one.
func (s *Supervisor) PushAsks(n push.Notification) bool {
	switch {
	case strings.HasPrefix(n.PendingID, factoryAskPrefix):
		// The ids as kept over a restart, until the factory was asked again.
		return slices.Contains(s.store.Snapshot().Session.FactoryAsks, n.PendingID)
	case n.PendingID != "":
		_, _, ok := s.questionByID(n.PendingID)
		return ok
	}
	return s.standsAtPrompt(n.PaneID)
}

// standsAtPrompt: the agent waits at something, and nobody answered it.
func (s *Supervisor) standsAtPrompt(pane string) bool {
	row, ok := s.store.Get(pane)
	if !ok {
		return false
	}
	b := row.LastBlock
	switch row.State {
	case herdr.StateBlocked:
		// A screen that gave no question counts as answered too (recordUnread),
		// and an answer from before it came here says nothing.
		return b == nil || !b.Answered || b.Unread || b.SeenAt.Before(row.StateSince)
	case herdr.StateDone, herdr.StateIdle:
		return b != nil && b.Unread
	}
	return false
}

// PushQuestion is the notification for an open question in the daemon's own
// words, by its pending id, or by "pane:<id>" for what that agent asks now.
func (s *Supervisor) PushQuestion(key string) (n push.Notification, since time.Time, ok bool) {
	pane, byPane := strings.CutPrefix(key, "pane:")
	if !byPane {
		if strings.HasPrefix(key, factoryAskPrefix) {
			return s.pushFactoryQuestion(key)
		}
		p, _, found := s.questionByID(key)
		if !found {
			return n, since, false
		}
		return s.pushQuestion(p), p.CreatedAt, true
	}
	for _, p := range s.store.Questions() {
		if p.PaneID != pane {
			continue
		}
		if s.heldQuestion(p.ID) || s.putOff(pane, p.ID) || s.paneMutedCached(pane) {
			return n, since, false
		}
		return s.pushQuestion(p), p.CreatedAt, true
	}
	if !s.standsAtPrompt(pane) || s.paneMutedCached(pane) {
		return n, since, false
	}
	row, _ := s.store.Get(pane)
	return push.Notification{
		PaneID: pane, Kind: push.KindBlocked, NeedsYou: true, Agent: s.cfg.Redactor.String(row.Alias),
		Text: s.cfg.Redactor.String(aliasOr(state.Say(row)) + " is waiting at a prompt."),
	}, row.StateSince, true
}

func (s *Supervisor) pushQuestion(p state.PendingAction) push.Notification {
	n := push.Notification{
		PendingID: p.ID, PaneID: p.PaneID, Kind: push.KindApproval, NeedsYou: true,
		Agent: s.cfg.Redactor.String(s.aliasOf(p.PaneID)), Text: s.cfg.Redactor.String(p.SpokenSummary),
	}
	s.noteQuestion(&n, p)
	return n
}

func (s *Supervisor) pushFactoryQuestion(id string) (n push.Notification, since time.Time, ok bool) {
	for _, p := range s.FactoryQuestions() {
		if p.ID == id {
			return s.factoryNote(p), p.CreatedAt, true
		}
	}
	return n, since, false
}

// factoryNote is the notification of an open factory question.
func (s *Supervisor) factoryNote(p state.PendingAction) push.Notification {
	return push.Notification{EventID: "fask:" + p.ID, PendingID: p.ID, PaneID: p.PaneID, Kind: push.KindBlocked, Agent: s.cfg.Redactor.String(s.aliasOf(p.PaneID)), Text: s.cfg.Redactor.String(p.Question), NeedsYou: true}
}

// PushFinishStands reports whether the pane's agent is still at rest after its
// finish and nobody has seen it since. A factory's finish has no agent. One that
// works only to tell how something it started ended counts as at rest.
func (s *Supervisor) PushFinishStands(ctx context.Context, pane string) bool {
	if strings.HasPrefix(pane, factoryPanePrefix) {
		return true
	}
	row, ok := s.store.Get(pane)
	if !ok || row.State != herdr.StateDone && row.State != herdr.StateIdle {
		return ok && s.finishHolds(row)
	}
	if a, ok := s.AttentionState(ctx, []state.Agent{row}).Agents[pane]; ok {
		return a.Group == attention.GroupDone && a.Unread && !a.PutAway
	}
	return true // without marks nobody knows who saw it
}
