package supervisor

import (
	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// Notifier sends a phone notification (internal/push.Sender). Notify
// must not block: the sender works in the background and dedupes by the
// notification's event id.
type Notifier interface {
	Notify(push.Notification)
}

// notify hands the phone the line an announcement speaks, when the event
// needs the user or is owed to them: a block (with or without an answerable
// prompt), an agent that stopped on an error, a promise they asked for or the
// finish of their own instruction. A plain finish waits for the phones that
// asked for it (finishes.go); status chatter is the voice's alone. It is called at each place an announcement's line is
// decided (codePath, applyResult, dropLate) — before the chattiness gate
// and the voice session, so a closed app still hears of a blocked agent —
// and the sender's dedupe by event id keeps it to one notification per
// event (dropLate's later line about an event already notified is
// dropped there).
func (s *Supervisor) notify(a announcement, kept []state.Promise, text string) {
	if s.cfg.Notifier == nil || text == "" || a.notified {
		return
	}
	blocked := a.event == brain.PromiseEventBlocked || a.pending != ""
	if !blocked && len(kept) == 0 && !a.failed && (!a.owed || a.userStop) {
		s.noteFinish(a, text)
		return
	}
	if a.event == brain.PromiseEventDone && !a.failed {
		s.finishTold(a.row.PaneID)
	}
	n := push.Notification{
		EventID:  a.eventID,
		PaneID:   a.row.PaneID,
		Agent:    s.cfg.Redactor.String(a.row.Alias),
		Text:     s.cfg.Redactor.String(text),
		NeedsYou: blocked,
	}
	if a.event == brain.PromiseEventDone && !a.failed {
		_, w := s.backgroundOf(a.row.PaneID)
		n.Since = restsSince(a.row, w)
	}
	switch {
	case a.pending != "":
		n.Kind = push.KindApproval
		n.PendingID = a.pending
		if p, _, ok := s.questionByID(a.pending); ok {
			s.noteQuestion(&n, p)
		}
	case a.event == brain.PromiseEventBlocked:
		n.Kind = push.KindBlocked
	case a.failed:
		n.Kind = push.KindFailed
	default:
		n.Kind = a.event
	}
	s.cfg.Notifier.Notify(n)
}

// noteQuestion fills in what the notification n about the open question p
// offers to answer it.
func (s *Supervisor) noteQuestion(n *push.Notification, p state.PendingAction) {
	if !p.Unread && !p.Edit.Unseen() && p.Button == "" { // no buttons for what nobody can read, or for several answers
		n.Options = s.pushOptions(p)
	}
	if p.Edit != nil {
		n.Text, n.Replaces = p.SpokenSummary, s.editNote(p) // what is asked, in the daemon's own words
	}
}

// projectQuiet: a is the end of a turn that the agent's project tells the user
// about itself, or not at all (dev/design/0026-projects.md, 7.6). That is every
// end of a thread's turn, and of a lead's one that was no failure; a usage limit
// is told once for the project, as its hold. A question is never quiet, nor is
// what the user asked for themselves: a promise, or the end of their own
// instruction.
func (s *Supervisor) projectQuiet(a announcement, kept []state.Promise) bool {
	if a.event != brain.PromiseEventDone || a.pending != "" || len(kept) > 0 {
		return false
	}
	role, ok := s.projectRole(a.row.PaneID)
	if !ok {
		return false
	}
	if stop := s.turnEnd(a.row.PaneID); a.failed && stop != nil && stop.Kind == workerlog.StopQuota {
		return true
	}
	return !a.owed && (role == projects.RoleThread || !a.failed)
}

func (s *Supervisor) pushOptions(p state.PendingAction) []push.Option {
	out := make([]push.Option, 0, len(p.Options))
	for i, o := range p.Options {
		if !o.Meta {
			out = append(out, push.Option{Index: p.Num(i), Label: s.cfg.Redactor.String(o.Label)})
		}
	}
	return out
}
