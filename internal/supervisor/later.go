package supervisor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// Later and Put away (dev/reference/ws-contract.md "Later and Put away"): the
// user moves a row out of the way. Nothing here answers, stops or closes an
// agent, and nothing makes an answer easier: a question that was put off is
// held like one of a muted space (attention.go), so no bare yes reaches it,
// and a tap on its card answers it as always.
//
// Later belongs to one question: it ends at its time, and as soon as that
// question is no longer open, whatever asks next. Put away belongs to one
// finished turn. The store (attention.Rows) only remembers what was asked
// for; rowOf reads it against the agent as it is now.

// ErrRowMoved: the agent is no longer where the client showed it.
var ErrRowMoved = errors.New("the agent has gone on since")

// HasLater reports whether rows can be put off and put away.
func (s *Supervisor) HasLater() bool { return s != nil && s.cfg.Rows != nil && s.cfg.Marker != nil }

// terminalOf is the key of the pane's terminal in the store of moved rows.
func (s *Supervisor) terminalOf(paneID string) string {
	if k, ok := s.cfg.Marker.(interface{ TerminalKey(string) string }); ok {
		return k.TerminalKey(paneID)
	}
	return paneID // a backend with labels: the pane is the terminal
}

// rowOf is what was moved of the pane, with a Later only while its question is
// open.
func (s *Supervisor) rowOf(paneID string) attention.Row {
	if !s.HasLater() {
		return attention.Row{}
	}
	r := s.cfg.Rows.Get(s.terminalOf(paneID), paneID)
	if r.Later != nil && !s.openOn(paneID, r.Later.PendingID) {
		r.Later = nil
	}
	return r
}

// openOn reports whether id is the open question of the pane.
func (s *Supervisor) openOn(paneID, id string) bool {
	q, _, ok := s.questionByID(id)
	return ok && q.PaneID == paneID
}

func (s *Supervisor) changeRow(paneID string, change func(*attention.Row)) error {
	err := s.cfg.Rows.Update(s.terminalOf(paneID), paneID, change)
	if err != nil {
		s.log.Log(logSource, "supervisor.attention_error", paneID, map[string]any{"stage": "row", "error": err.Error()})
	}
	return err
}

// putOff reports whether the question id of the pane is put off now.
func (s *Supervisor) putOff(paneID, id string) bool {
	if id == "" || !s.HasLater() {
		return false
	}
	l := s.rowOf(paneID).Later
	return l != nil && !l.Back && l.PendingID == id
}

// QuestionPutOff reports whether the agent waits with a question that the user
// put off: it is then in no count and no list of those who need the user.
func (s *Supervisor) QuestionPutOff(paneID string) bool {
	l := s.rowOf(paneID).Later
	return l != nil && !l.Back
}

// cameBack reports whether q's time came.
func (s *Supervisor) cameBack(q state.PendingAction) bool {
	l := s.rowOf(q.PaneID).Later
	return l != nil && l.Back && l.PendingID == q.ID
}

// attentionNow is attentionOf with what the user moved.
func (s *Supervisor) attentionNow(row state.Agent, m herdr.Marks, muted bool) AgentAttention {
	a := attentionOf(row, m, muted)
	r := s.rowOf(row.PaneID)
	a.PutAway = r.Away != nil && s.stillAway(row.PaneID, *r.Away, a)
	if l := r.Later; l != nil { // whatever the group: agy says done at its questions
		if a.BackFromLater = l.Back; !l.Back {
			a.Later = &LaterMark{PendingID: l.PendingID, Until: l.Until}
		}
	}
	a.Running, a.Failed = s.Background(row.PaneID)
	// At a usage limit it does not go on, whatever runs.
	a.StillRunning = a.Running.Any() && a.Group == attention.GroupDone && !a.PutAway && row.UsageLimit == nil
	return a
}

// stillAway: the agent works again, asks or needs the user, finished another
// turn, or somebody marked it unread, and it is back.
func (s *Supervisor) stillAway(paneID string, w attention.RowAway, a AgentAttention) bool {
	return a.Group == attention.GroupDone && !a.Unread && a.Turn == w.Turn && !s.asksNow(paneID)
}

// asksNow reports whether the pane has an open question.
func (s *Supervisor) asksNow(paneID string) bool {
	return slices.ContainsFunc(s.store.Questions(), func(q state.PendingAction) bool { return q.PaneID == paneID })
}

// endPutAway forgets that the agent was put away once it is back, so that it
// does not go away again by itself when it is seen.
func (s *Supervisor) endPutAway(row state.Agent, m herdr.Marks) {
	if w := s.rowOf(row.PaneID).Away; w != nil && !s.stillAway(row.PaneID, *w, attentionOf(row, m, false)) {
		s.forgetPutAway(row.PaneID)
	}
}

func (s *Supervisor) forgetPutAway(paneID string) {
	if s.HasLater() {
		_ = s.changeRow(paneID, func(r *attention.Row) { r.Away = nil })
	}
}

// rowFields adds what was moved to an agent.attention event.
func (a AgentAttention) rowFields(f map[string]any) {
	if a.PutAway {
		f["put_away"] = true
	}
	if a.Later != nil {
		f["later"] = a.Later
	}
	if a.BackFromLater {
		f["back_from_later"] = true
	}
}

func sameRow(a, b AgentAttention) bool {
	if a.PutAway != b.PutAway || a.BackFromLater != b.BackFromLater || (a.Later == nil) != (b.Later == nil) {
		return false
	}
	return a.Later == nil || a.Later.PendingID == b.Later.PendingID && a.Later.Until.Equal(b.Later.Until)
}

// PutAwayChange and LaterChange are what a route asks for, and what puts the old
// state back.
type PutAwayChange struct {
	On bool
	// Turn is the one the client showed. Off without it is Bring back: the
	// agent stays read. Off with it is Undo: it is unread again if it was.
	Turn *uint64
}

// LaterChange puts the question off until Until, or takes that back with Off.
type LaterChange struct {
	PendingID string
	Until     *time.Time
	Off       bool
}

// rowWrite is the agent a change is about, and its marks.
func (s *Supervisor) rowWrite(ctx context.Context, paneID string) (state.Agent, herdr.Marks, error) {
	row, err := s.attentionRow(paneID)
	if err != nil {
		return row, herdr.Marks{}, err
	}
	if !s.HasLater() {
		return row, herdr.Marks{}, errors.New("putting rows off and away is not available here")
	}
	s.seedAttention(ctx, row)
	all, err := s.cfg.Marker.AllMarks(ctx)
	if err != nil {
		return row, herdr.Marks{}, err
	}
	return row, marksOf(all, row), nil
}

// rowTold says the agent's attention after a change and returns it.
func (s *Supervisor) rowTold(row state.Agent, m herdr.Marks, via string) AgentAttention {
	a := s.attentionNow(row, m, s.paneMutedCached(row.PaneID))
	s.noteAttention(row.PaneID, a, via)
	return a
}

// SetPutAway puts a finished agent away, which marks it as seen, or brings it
// back.
func (s *Supervisor) SetPutAway(ctx context.Context, paneID string, c PutAwayChange, via string) (AgentAttention, PutAwayChange, error) {
	none := PutAwayChange{}
	if c.On && c.Turn == nil {
		return AgentAttention{}, none, fmt.Errorf("%w: give the turn the client showed", ErrUserAction)
	}
	row, m, err := s.rowWrite(ctx, paneID)
	if err != nil {
		return AgentAttention{}, none, err
	}
	a := s.attentionNow(row, m, false)
	if c.Turn != nil && *c.Turn != m.Turn || c.On && (a.Group != attention.GroupDone || s.asksNow(paneID)) {
		return AgentAttention{}, none, ErrRowMoved
	}
	turn := m.Turn
	undo := PutAwayChange{On: !c.On, Turn: &turn}
	if a.PutAway == c.On {
		return s.rowTold(row, m, via), undo, nil
	}
	if c.On {
		was := a.Unread
		if was {
			if m, err = s.cfg.Marker.MarkSeen(ctx, paneID, turn); err != nil {
				_, err = s.afterMarkWrite(row, m, err, via)
				return AgentAttention{}, none, err
			}
		}
		s.mu.Lock() // a question opens under it, and ends what was put away
		err = ErrRowMoved
		if !s.asksNow(paneID) {
			err = s.changeRow(paneID, func(r *attention.Row) { r.Away = &attention.RowAway{Turn: turn, Unread: was} })
		}
		s.mu.Unlock()
		if err != nil {
			if was {
				_, _ = s.cfg.Marker.MarkUnread(ctx, paneID)
			}
			return AgentAttention{}, none, err
		}
		return s.rowTold(row, m, via), undo, nil
	}
	away := s.rowOf(paneID).Away
	if err := s.changeRow(paneID, func(r *attention.Row) { r.Away = nil }); err != nil {
		return AgentAttention{}, none, err
	}
	if c.Turn != nil && away != nil && away.Unread {
		if m, err = s.cfg.Marker.MarkUnread(ctx, paneID); err != nil {
			_, err = s.afterMarkWrite(row, m, err, via)
			return AgentAttention{}, none, err
		}
	}
	return s.rowTold(row, m, via), undo, nil
}

// SetLater puts the agent's open question off until a time, or takes that back.
// It sends no key and the question stays open.
func (s *Supervisor) SetLater(ctx context.Context, paneID string, c LaterChange, via string) (AgentAttention, LaterChange, error) {
	none := LaterChange{}
	if !c.Off {
		now := s.cfg.Now()
		switch {
		case c.Until == nil:
			return AgentAttention{}, none, fmt.Errorf("%w: give the time the question comes back", ErrUserAction)
		case !c.Until.After(now):
			return AgentAttention{}, none, fmt.Errorf("%w: until is in the past", ErrUserAction)
		case c.Until.Sub(now) > attention.LaterMax:
			return AgentAttention{}, none, fmt.Errorf("%w: until is more than 7 days away", ErrUserAction)
		}
	}
	row, m, err := s.rowWrite(ctx, paneID)
	if err != nil {
		return AgentAttention{}, none, err
	}
	muted := s.paneMuted(ctx, paneID) // outside s.mu: it may read herdr
	s.mu.Lock()
	undo, err := s.setLaterLocked(paneID, c, muted)
	s.mu.Unlock()
	if err != nil {
		return AgentAttention{}, none, err
	}
	return s.rowTold(row, m, via), undo, nil
}

func (s *Supervisor) setLaterLocked(paneID string, c LaterChange, muted bool) (undo LaterChange, err error) {
	was := s.rowOf(paneID).Later
	if was != nil && slices.Contains(was.Old, c.PendingID) { // the same question, under its id before
		c.PendingID = was.PendingID
	}
	q, slot, open := s.questionByID(c.PendingID)
	if !open || q.PaneID != paneID {
		return undo, ErrRowMoved
	}
	isOff := was != nil && !was.Back
	undo = LaterChange{PendingID: q.ID, Off: true}
	if isOff {
		until := was.Until
		if !c.Off && until.Equal(*c.Until) { // the same again (Try again): the first undo
			return LaterChange{PendingID: q.ID, Until: was.Before, Off: was.Before == nil}, nil
		}
		undo = LaterChange{PendingID: q.ID, Until: &until}
	}
	if c.Off {
		if !isOff {
			return undo, nil
		}
		err = s.changeRow(paneID, func(r *attention.Row) {
			r.Later = nil
			if was.WasBack {
				r.Later = &attention.RowLater{PendingID: q.ID, Until: was.Until, Back: true}
			}
		})
		if err == nil && !muted {
			s.letGoLocked(q.ID, was.Slot)
		}
		return undo, err
	}
	next := attention.RowLater{PendingID: q.ID, Until: c.Until.UTC(), Slot: slot, WasBack: was != nil && was.Back}
	if isOff {
		next.Slot, next.WasBack, next.Before = was.Slot, was.WasBack, undo.Until
		next.Old = was.Old
	}
	if err := s.changeRow(paneID, func(r *attention.Row) { r.Later = &next }); err != nil {
		return undo, err
	}
	s.holdQuestionsLocked("put_off", func(row state.Agent) bool { return row.PaneID == paneID })
	s.invalidateBriefingLocked()
	return undo, nil
}

// letGoLocked ends the hold of a question without announcing it. slot says that
// the voice was on it: it is so again, unless the voice went on to another. It
// does not count as told, so the displacement rail is no easier than before.
// Caller holds s.mu.
func (s *Supervisor) letGoLocked(id string, slot bool) {
	q, _, open := s.questionByID(id)
	if !open || !q.Held && !s.heldQuestion(id) {
		return
	}
	q.Held = false
	err := s.store.SetQuestion(q)
	if _, has := s.store.Pending(); err == nil && slot && !has {
		err = s.store.SetPending(q)
	}
	if err != nil {
		s.log.Log(logSource, "supervisor.state_error", q.PaneID, map[string]any{"error": err.Error()})
		return
	}
	s.attMu.Lock()
	delete(s.held, id)
	s.attMu.Unlock()
	s.invalidateBriefingLocked()
}

// letGoAfterLater ends the hold of a question whose time came and that no line
// announced (the user talks with that agent). A muted space goes on holding it.
func (s *Supervisor) letGoAfterLater(q state.PendingAction) {
	if !s.cameBack(q) || s.paneMutedCached(q.PaneID) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.letGoLocked(q.ID, false)
}

// replacePutOffLocked puts now in the place of the unread question q. When only
// its command was found or lost it is the same question, and what was put off, or
// came back, stays so under the new id. Any other change ends Later, and then only
// a muted space still holds the question. Caller holds s.mu.
func (s *Supervisor) replacePutOffLocked(row state.Agent, q state.PendingAction, now herdr.Prompt, slot bool) {
	l, off, same := s.rowOf(row.PaneID).Later, s.putOff(q.PaneID, q.ID), s.completionOnly(q, now)
	p := s.replaceQuestionLocked(row, q, now, off && (same || s.paneMutedCached(row.PaneID)), slot)
	if l != nil && same {
		again := *l
		again.PendingID, again.Old = p.ID, append(slices.Clone(l.Old), q.ID)
		_ = s.changeRow(row.PaneID, func(r *attention.Row) { r.Later = &again })
	}
}

// asksAnother raises a new prompt on the pane of a question that was put off,
// with its own announcement: only the old question was to wait.
func (s *Supervisor) asksAnother(ctx context.Context, row state.Agent, q state.PendingAction, prompt herdr.Prompt) bool {
	if row.State != herdr.StateBlocked || s.sameQuestion(q, prompt) || s.completionOnly(q, prompt) {
		return false
	}
	sig, prev, claimed := s.claimPrompt(row.PaneID, prompt)
	if claimed && !s.raiseReprompt(ctx, row, prompt, "reconcile", 0) {
		s.releasePromptClaim(row.PaneID, sig, prev)
	}
	return true
}

// restoreRows brings back again what came back just before the daemon stopped
// and was not announced (New).
func (s *Supervisor) restoreRows() {
	if !s.HasLater() {
		return
	}
	for _, paneID := range s.cfg.Rows.Panes() {
		l := s.rowOf(paneID).Later
		if l == nil || !l.Back || !s.heldQuestion(l.PendingID) {
			continue
		}
		again := *l
		again.Back = false
		_ = s.changeRow(paneID, func(r *attention.Row) { r.Later = &again })
	}
}

// rowsTick forgets the rows of agents and questions that are gone, and brings
// back the questions whose time came, each with one announcement. Run calls it
// every second.
func (s *Supervisor) rowsTick(ctx context.Context) {
	if !s.HasLater() {
		return
	}
	now, back := s.cfg.Now(), map[string]bool{}
	for _, paneID := range s.cfg.Rows.Panes() {
		if _, ok := s.store.Get(paneID); !ok {
			_ = s.changeRow(paneID, func(r *attention.Row) { r.Away, r.Later = nil, nil })
			continue
		}
		s.mu.Lock() // a Later and a question change only under it
		changed, came := s.rowTickLocked(paneID, now)
		s.mu.Unlock()
		if came != "" {
			back[came] = true
		}
		if changed {
			s.rowChanged(ctx, paneID)
		}
	}
	if len(back) > 0 {
		s.announceQuestions(func(_ *folderIndex, _ state.Agent, q state.PendingAction) bool { return back[q.ID] })
	}
}

// rowTickLocked is rowsTick for one pane. came is the question whose time came.
// Caller holds s.mu.
func (s *Supervisor) rowTickLocked(paneID string, now time.Time) (changed bool, came string) {
	asks := s.asksNow(paneID)
	err := s.changeRow(paneID, func(r *attention.Row) {
		if r.Away != nil && asks {
			r.Away, changed = nil, true
		}
		l := r.Later
		switch {
		case l == nil:
		case !s.openOn(paneID, l.PendingID):
			r.Later, changed = nil, true
		case !l.Back && !now.Before(l.Until):
			over := *l
			over.Back = true
			r.Later, changed, came = &over, true, l.PendingID
		}
	})
	if err != nil {
		// The next tick tries again: told twice would be worse than told late.
		return false, ""
	}
	if came != "" {
		// Held, also if the voice read it out when asked: the announcement is
		// what makes it the voice's again.
		s.holdQuestionsLocked("later_over", func(row state.Agent) bool { return row.PaneID == paneID })
	}
	if changed {
		s.invalidateBriefingLocked()
	}
	return changed, came
}

// rowChanged tells every client of a row that moved by itself.
func (s *Supervisor) rowChanged(ctx context.Context, paneID string) {
	row, ok := s.store.Get(paneID)
	if !ok {
		return
	}
	if all, err := s.cfg.Marker.AllMarks(ctx); err == nil {
		s.rowTold(row, marksOf(all, row), ViaExpired)
	}
}

// putOffLine is heldQuestionsLine when one of the held questions was put off.
func (s *Supervisor) putOffLine(held []state.PendingAction) string {
	n := s.countPutOff(held)
	switch {
	case n == 0:
		return ""
	case len(held) == 1:
		return "Nothing is waiting for an answer here. You put off the question of " + aliasOr(s.sayOf(held[0].PaneID)) + "; you can answer it on its page."
	case n == len(held):
		return fmt.Sprintf("Nothing is waiting for an answer here. You put off %d questions; you can answer them on their pages.", n)
	}
	return fmt.Sprintf("Nothing is waiting for an answer here. %d questions are put off or in muted spaces; you can answer them on your phone.", len(held))
}

// putOffTrailer is the count of what was put off beside what waits, "One thing, and
// one you put off.", after the roster where the daemon answers by itself (noBrain).
// The orchestrator is not told: a new line in its prompt needs eval evidence
// (dev/eval/README.md).
func (s *Supervisor) putOffTrailer() string {
	qs := s.store.Questions()
	n := s.countPutOff(qs)
	waits := len(qs) - len(s.heldQuestions())
	switch {
	case n == 0:
		return ""
	case waits == 1:
		return fmt.Sprintf("One thing, and %s you put off.", strings.ToLower(countWord(n)))
	case waits > 1:
		return fmt.Sprintf("%s things, and %s you put off.", countWord(waits), strings.ToLower(countWord(n)))
	case n == 1:
		return "You put one question off."
	}
	return fmt.Sprintf("You put %d questions off.", n)
}

func (s *Supervisor) countPutOff(qs []state.PendingAction) (n int) {
	for _, q := range qs {
		if s.putOff(q.PaneID, q.ID) {
			n++
		}
	}
	return n
}
