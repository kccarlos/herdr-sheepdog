package supervisor

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// Plain finishes on the phone (dev/reference/push.md "Plain finishes"): a
// finish nobody is owed, for the phones that asked for every one. It waits
// here first, so that a pause between two turns is no news and several
// finishes close together become one notification.
const (
	// finishSettle is how long an agent must stay at rest.
	finishSettle = 10 * time.Second
	// finishLongest is how long the first one waits for others that follow it.
	finishLongest = 30 * time.Second
	// finishApart is how soon after a finish the same agent's next is no news.
	finishApart = time.Minute
	// finishMinLife: a finish of an agent that lived shorter is no news.
	finishMinLife = 20 * time.Second
)

// finishNews holds the finishes that wait. s.mu is never taken under
// its mutex.
type finishNews struct {
	mu      sync.Mutex
	waiting []waitingFinish // oldest first, one for each pane
	told    map[string]time.Time
	// late are the agents whose finish was told while something they started ran.
	// A turn that only tells how that ended is no news then.
	late map[string]bool
}

type waitingFinish struct {
	at time.Time
	n  push.Notification
	// held: its agent had something running at the time at. waited: it was held
	// once, so that the user may have seen it by now.
	held, waited bool
}

// noteFinish keeps a plain finish until sendDueFinishes. text is the line
// Sheepdog made for it, heard or not. An error was told already, and a turn
// the user stopped is no news.
func (s *Supervisor) noteFinish(a announcement, text string) {
	if s.cfg.Notifier == nil || a.event != brain.PromiseEventDone || a.pending != "" || a.failed || a.userStop {
		return
	}
	if a.row.StateSince.Sub(a.row.FirstSeen) < finishMinLife {
		return
	}
	pane, now := a.row.PaneID, s.cfg.Now()
	_, w := s.backgroundOf(pane)
	f := &s.finishes
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.late[pane] && w.Woken {
		return
	}
	delete(f.late, pane)
	if at, ok := f.told[pane]; ok && now.Sub(at) < finishApart {
		return
	}
	// It may have started again while the orchestrator wrote its line.
	if row, ok := s.store.Get(pane); !ok || row.State != herdr.StateDone && row.State != herdr.StateIdle {
		return
	}
	f.drop(pane)
	f.waiting = append(f.waiting, waitingFinish{at: now, n: push.Notification{
		EventID: a.eventID, PaneID: pane, Kind: push.KindDone, Finish: true, Since: restsSince(a.row, w),
		Agent: s.cfg.Redactor.String(a.row.Alias), Text: s.cfg.Redactor.String(text),
	}})
}

// sendDueFinishes sends the finishes that stayed at rest: one in its own
// words, several as a number, whose tap opens the last. One of an agent that
// still has something running (running.go) waits for that, until runningHolds
// after the end of its turn.
func (s *Supervisor) sendDueFinishes() {
	f, now := &s.finishes, s.cfg.Now()
	s.holdRunning(now)
	f.mu.Lock()
	rest := slices.DeleteFunc(slices.Clone(f.waiting), func(w waitingFinish) bool { return w.held })
	if len(rest) == 0 || now.Sub(rest[len(rest)-1].at) < finishSettle && now.Sub(rest[0].at) < finishLongest {
		f.mu.Unlock()
		return
	}
	var due []push.Notification
	var seen []string // held ones that nobody need hear of any more
	for _, w := range f.waiting {
		if w.waited && !w.held {
			seen = append(seen, w.n.PaneID)
		}
	}
	f.mu.Unlock()
	seen = slices.DeleteFunc(seen, func(pane string) bool { return s.PushFinishStands(context.Background(), pane) })
	f.mu.Lock()
	f.waiting = slices.DeleteFunc(f.waiting, func(w waitingFinish) bool {
		if w.held || now.Sub(w.at) < finishSettle {
			return false
		}
		if !s.paneMutedCached(w.n.PaneID) && !slices.Contains(seen, w.n.PaneID) {
			due = append(due, w.n)
			f.tell(w.n.PaneID, w.at)
		}
		return true
	})
	f.mu.Unlock()
	if len(due) == 0 {
		return
	}
	n := due[len(due)-1]
	if len(due) > 1 {
		n.EventID, n.Agent, n.Text = "", "", fmt.Sprintf("%d agents finished.", len(due))
		for _, d := range due[:len(due)-1] {
			n.AlsoPanes = append(n.AlsoPanes, d.PaneID)
			if d.Since.Before(n.Since) {
				n.Since = d.Since
			}
		}
	}
	s.cfg.Notifier.Notify(n)
}

// holdRunning holds each finish whose agent has something running. Its wait
// begins when that is over: the agent may go on then, and finish once more.
func (s *Supervisor) holdRunning(now time.Time) {
	f := &s.finishes
	f.mu.Lock()
	waiting := slices.Clone(f.waiting)
	f.mu.Unlock()
	for _, w := range waiting {
		if w.held && now.Sub(w.at) < runningEvery && now.Sub(w.n.Since) < runningHolds {
			continue // looked at just now
		}
		runs := s.StillRuns(w.n.PaneID).Any()
		if !runs && !w.held {
			continue
		}
		over := now.Sub(w.n.Since) >= runningHolds
		f.mu.Lock()
		if runs && over {
			f.tellLate(w.n.PaneID)
		}
		if i := slices.IndexFunc(f.waiting, func(o waitingFinish) bool { return o.n.EventID == w.n.EventID && o.n.PaneID == w.n.PaneID }); i >= 0 {
			w.waited = true
			if w.held, w.at = runs && !over, now; over {
				w.at = now.Add(-finishSettle) // it goes now
			}
			f.waiting = append(slices.Delete(f.waiting, i, i+1), w)
		}
		f.mu.Unlock()
	}
}

// dropFinish forgets the pane's waiting finish: it works again, asks or is gone.
// Once it asked, which was told too, the end of its turn is news.
func (s *Supervisor) dropFinish(pane string, works bool) {
	s.finishes.mu.Lock()
	defer s.finishes.mu.Unlock()
	s.finishes.drop(pane)
	if !works {
		delete(s.finishes.late, pane)
	}
}

// finishHolds reports whether the finish of an agent that works still stands: it
// was told while something ran, and now a turn of Claude Code's own tells how that
// ended, which makes no finish of its own (noteFinish). Until that turn is in the
// record, the record still rests.
func (s *Supervisor) finishHolds(row state.Agent) bool {
	s.finishes.mu.Lock()
	late := s.finishes.late[row.PaneID]
	s.finishes.mu.Unlock()
	if !late || row.State != herdr.StateWorking {
		return false
	}
	w := s.work(row)
	return w.Woken || !w.Ended.IsZero()
}

// finishTold is a finish that was pushed at once, as owed to the user.
func (s *Supervisor) finishTold(pane string) {
	runs := s.StillRuns(pane).Any()
	s.finishes.mu.Lock()
	defer s.finishes.mu.Unlock()
	delete(s.finishes.late, pane)
	if runs {
		s.finishes.tellLate(pane)
	}
	s.finishes.drop(pane)
	s.finishes.tell(pane, s.cfg.Now())
}

func (f *finishNews) drop(pane string) {
	f.waiting = slices.DeleteFunc(f.waiting, func(w waitingFinish) bool { return w.n.PaneID == pane })
}

func (f *finishNews) tellLate(pane string) {
	if f.late == nil {
		f.late = map[string]bool{}
	}
	f.late[pane] = true
}

func (f *finishNews) tell(pane string, at time.Time) {
	if f.told == nil {
		f.told = map[string]time.Time{}
	}
	maps.DeleteFunc(f.told, func(_ string, was time.Time) bool { return at.Sub(was) >= finishApart })
	f.told[pane] = at
}

// notifyExit tells the phones that a busy agent ended, unless the user ended
// it or its space is muted. row is the agent as it was.
func (s *Supervisor) notifyExit(row state.Agent, muted bool) {
	if s.cfg.Notifier == nil || muted || s.stoppedByUser(row.PaneID) {
		return
	}
	s.cfg.Notifier.Notify(push.Notification{
		EventID: s.eventIDOf(row.PaneID), PaneID: row.PaneID, Kind: push.KindFailed,
		Agent: s.cfg.Redactor.String(row.Alias), Text: s.cfg.Redactor.String(exitLine(aliasOr(state.Say(row)))),
	})
}

func exitLine(alias string) string { return alias + " has exited while it was busy." }

// mutedBeforeExit is paneMuted for an agent that is about to leave the state
// table. The index as it was still has a space that closed with the agent.
func (s *Supervisor) mutedBeforeExit(ctx context.Context, pane string) bool {
	return s.paneMutedCached(pane) || s.paneMuted(ctx, pane)
}

// noteUserStop remembers that the user closed the agent or pressed a key that
// stops it, so that what follows is no news on the phone.
func (s *Supervisor) noteUserStop(pane string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.cfg.Now()
	maps.DeleteFunc(s.userStops, func(_ string, at time.Time) bool { return now.Sub(at) > interruptGrace })
	s.userStops[pane] = now
}

// stoppedByUser reports whether the user stopped the agent within
// interruptGrace, by noteUserStop or by an interrupt.
func (s *Supervisor) stoppedByUser(pane string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.cfg.Now()
	for _, marks := range []map[string]time.Time{s.userStops, s.interrupted} {
		if at, ok := marks[pane]; ok && now.Sub(at) <= interruptGrace {
			return true
		}
	}
	return false
}
