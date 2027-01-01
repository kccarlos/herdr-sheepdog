package supervisor

import (
	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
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
	switch {
	case a.pending != "":
		n.Kind = push.KindApproval
		n.PendingID = a.pending
		if p, _, ok := s.questionByID(a.pending); ok && !p.Unread && p.Button == "" { // no buttons for what nobody can read, or for several answers
			n.Options = s.pushOptions(p)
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

func (s *Supervisor) pushOptions(p state.PendingAction) []push.Option {
	out := make([]push.Option, 0, len(p.Options))
	for i, o := range p.Options {
		if !o.Meta {
			out = append(out, push.Option{Index: p.Num(i), Label: s.cfg.Redactor.String(o.Label)})
		}
	}
	return out
}
