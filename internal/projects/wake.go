package projects

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// draft is one text for a run, made under the mutex.
type draft struct {
	text  string
	items []int64
	wake  bool
	brief bool // it has the first text
	said  bool // it has the owner's words to a thread
	// answers is the card the owner answers with it; only to a lead.
	answers int64
	// back undoes what the draft did to the run when nothing was typed. It
	// returns what Project.unopen does.
	back func(p *Project, r *Run) *Run
	// done goes into the record with a text that went, or may have.
	done func(p *Project, r *Run)
}

// sendTries is how often in a row a text may fail for a reason nobody knows.
const sendTries = 3

// errNothing: there is nothing to send, or it may not go now.
var errNothing = errors.New("projects: nothing to send")

// send types one text to a run whose gate the caller holds. build decides
// under the mutex whether it may go at all, so that a stop that was written
// before wins. The delivery stands in the record as sending before a letter is
// typed: whatever happens then, it is never typed twice.
func (e *Engine) send(ctx context.Context, id, run string, owner bool, build func(en *entry, p *Project, r *Run, n int64) (draft, error)) error {
	var d draft
	var to Run
	var n, answers, cut, by int64 // the last three: what the lead's turn had before
	began := e.clock()
	err := e.change(id, must|quiet, func(en *entry, p *Project) error {
		r := p.run(run)
		if r == nil || r.Phase == PhaseClosed || r.Pane == "" || p.Archived {
			return errNothing
		}
		n = p.Last.Delivery + 1
		var err error
		if d, err = build(en, p, r, n); err != nil {
			return err
		}
		if r.Role == RoleLead { // before it is typed: its first command may come before Deliver returns
			answers, cut, by = en.answers, en.cut, en.by
			en.answers, en.cut, en.by = d.answers, p.Last.Card, n
		}
		p.Last.Delivery = n
		p.Deliveries = append(p.Deliveries, Delivery{N: n, To: run, At: e.now(), Wake: d.wake, State: DeliverySending, Items: list(d.items)})
		for i := range p.Queue {
			if slices.Contains(d.items, p.Queue[i].N) {
				p.Queue[i].Sent = n
			}
		}
		to = *r
		return nil
	})
	if err != nil {
		return err
	}

	err = e.host.Deliver(ctx, to, d.text, owner)
	state, code := DeliverySent, ""
	var wait ErrWait
	switch {
	case err == nil:
	case errors.Is(err, ErrUnsure):
		state, code = DeliveryUnsure, "unsure"
	case errors.As(err, &wait):
		state, code = "", wait.Code
	case errors.Is(err, ErrGone):
		state, code = "", "gone"
	case errors.Is(err, ErrSession):
		state, code = "", "session"
	default:
		state, code = "", "error"
	}

	how := 0
	if state == "" {
		how = quiet
	}
	var ended []Run
	var tell []Notice
	var left *Run
	undone := false // words of the owner to a thread did not go
	_ = e.change(id, how, func(en *entry, p *Project) error {
		now := e.now()
		p.settle(n, state, now)
		r := p.run(run)
		if r == nil {
			return nil
		}
		if state == "" {
			if r.Role == RoleLead && en.by == n { // the turn that runs, if one does, is still the one before
				en.answers, en.cut, en.by = answers, cut, by
			}
			if d.back != nil {
				left = d.back(p, r)
			}
			defer func() { undone = d.said && r.Phase != PhaseOpening }()
			if l := en.live(run); code != "error" || ctx.Err() != nil {
				l.failed = 0
			} else if l.failed++; l.failed >= sendTries && !owner {
				l.failed = 0
				why := "A text could not be sent to it: " + sentence(err)
				if d.said {
					if r.Phase == PhaseOpening {
						left = p.unopen(r, CodeStartFailed, "It could not be typed: "+sentence(err))
					}
				} else if r.Role == RoleThread {
					p.fail(r, why, now)
				} else if p.Hold == "" {
					say := "A text could not be sent to the lead: " + sentence(err)
					tell = append(tell, p.notice(say, p.hold(HoldUnsure, say, now)))
				}
			}
			return nil
		}
		en.live(run).sent, en.live(run).failed = began, 0
		en.live(run).stopBy = "" // it goes on
		if r.Role == RoleLead {
			en.wake = d.wake && state == DeliverySent
			if c := p.openCard(); c != nil && c.N <= en.cut {
				p.closeCard(now)
			}
		}
		if d.brief {
			r.Suggest = r.Role == RoleLead
			ended = p.briefed(r, now)
		}
		if d.done != nil {
			d.done(p, r)
		}
		if d.wake && state == DeliveryUnsure && p.Hold == "" {
			tell = append(tell, p.notice(sayUnsure, p.hold(HoldUnsure, sayUnsure, now)))
		}
		return nil
	})
	e.log.Log(logSource, LogDelivery, to.Pane, map[string]any{
		"project": id, "run": run, "n": n, "items": len(d.items), "state": state, "error": code})
	e.notify(tell...)
	if undone {
		e.undo(ctx, id, run, left)
		e.changed(id)
	}
	for _, r := range ended {
		e.removeMail(id, r.ID)
		if r.Pane != "" {
			e.spawn(func(ctx context.Context) { _ = e.host.Close(ctx, r) })
		}
	}
	return err
}

// sendAll sends what waits, when its agent rests.
func (e *Engine) sendAll(ctx context.Context, id string, at map[string]seen) {
	p, err := e.get(id)
	if err != nil {
		return
	}
	lead := p.lead().ID
	for _, r := range p.Runs {
		s := at[r.ID]
		if r.Role == RoleLead && r.ID != lead || !s.rests() || s.Held != "" {
			continue
		}
		build := e.leadDraft
		if r.Role == RoleThread {
			build = e.threadDraft
			if r.Phase == PhaseOpening {
				build = e.sayDraft // also while words of the lead wait
			} else if r.Phase != PhaseStarting && !p.waits(r.ID) {
				continue
			}
		} else if r.Phase != PhaseStarting && len(p.reports()) == 0 {
			continue
		}
		release, ok := e.tryTake(id, r.ID)
		if !ok {
			continue
		}
		_ = e.send(ctx, id, r.ID, false, build)
		release()
	}
}

// leadDraft is the first text of a lead, or a wake by the rules of 7.3.
func (e *Engine) leadDraft(en *entry, p *Project, r *Run, n int64) (draft, error) {
	if en.live(r.ID).owners > 0 || p.lead().ID != r.ID {
		return draft{}, errNothing
	}
	head := p.headLine(r, n)
	if r.Phase == PhaseStarting {
		if p.Hold == HoldUnsure { // it was tried often enough
			return draft{}, errNothing
		}
		// Only a lead the owner started after Stop all begins while it holds.
		if p.Hold == HoldStopped && p.HoldSince != nil && !r.Started.After(*p.HoldSince) {
			return draft{}, errNothing
		}
		text, told := e.briefNote(p, r, MaxTextBytes-len(head))
		return draft{text: head + text, brief: true, done: told}, nil
	}
	now := e.now()
	if p.Hold != "" || len(since(p.Wakes, now, time.Hour)) >= WakesPerHour || p.WakesAlone >= WakesAlone {
		return draft{}, errNothing
	}
	tail := "\nIf nothing here matters to the user, say so in one short line. Command: " + e.cmd(r) + " status"
	if r.needsBrief() {
		// The reports come after it, when it has read this.
		if _, items, oldest := p.batch(MaxTextBytes); len(items) == 0 || now.Sub(oldest) < WakeDelay {
			return draft{}, errNothing
		}
		text, told := e.briefNote(p, r, MaxTextBytes-len(head))
		return draft{wake: true, brief: true, text: head + text, done: told}, nil
	}
	before, note, told := e.notes(p, r, false)
	if before != "" {
		before += "\n"
	}
	text, items, oldest := p.batch(MaxTextBytes - len(head) - len(before) - len(note) - len(tail))
	if len(items) == 0 || now.Sub(oldest) < WakeDelay {
		return draft{}, errNothing
	}
	return draft{wake: true, items: items, text: head + before + text + note + tail, done: told}, nil
}

// notes are what the lead is told beside the reports, and never for their sake:
// what the owner wrote to threads, which stands before the reports, and what
// they started, which begins with a new line.
func (e *Engine) notes(p *Project, lead *Run, brief bool) (before, behind string, told func(*Project, *Run)) {
	before, said := p.saidNote()
	behind, started := e.startedNote(p, lead, brief)
	return before, behind, func(p *Project, r *Run) {
		said(p)
		started(p, r)
	}
}

// briefNote is the first text of a lead with these notes, in most bytes. What
// the owner wrote to threads is told the next time when it does not fit.
func (e *Engine) briefNote(p *Project, lead *Run, most int) (text string, told func(*Project, *Run)) {
	text = e.leadText(p, lead)
	before, note, told := e.notes(p, lead, true)
	if before != "" && len(text)+len(before)+len(note)+1 <= most {
		return text + "\n" + before + note, told
	}
	note, told = e.startedNote(p, lead, true)
	return text + note, told
}

// batch are the reports that go together in most bytes, the oldest first.
func (p *Project) batch(most int) (text string, items []int64, oldest time.Time) {
	var parts []string
	room := WakeChars
	for _, it := range p.reports() {
		if it.Sent != 0 {
			continue
		}
		part := quote(it.Text)
		if utf8.RuneCountInString(part) > WakeChars { // status has the whole
			part = string([]rune(part)[:WakeChars-100]) + "…\n> (Cut. Run status for the rest.)"
		}
		size := utf8.RuneCountInString(part) + 1
		if len(items) == WakeItems || len(items) > 0 && size > room || len(reportsText(append(parts, part))) > most {
			break
		}
		if len(items) == 0 || it.At.Before(oldest) {
			oldest = it.At
		}
		room -= size
		parts, items = append(parts, part), append(items, it.N)
	}
	if len(items) == 0 {
		return "", nil, time.Time{}
	}
	return reportsText(parts), items, oldest
}

// threadDraft is a thread's task, words of the lead or the reminder.
func (e *Engine) threadDraft(_ *entry, p *Project, r *Run, n int64) (draft, error) {
	if !threadsMayGo(p.Hold) || r.Phase == PhaseOpening {
		return draft{}, errNothing
	}
	var items []int64
	var tells []string
	remind := false
	text := p.headLine(r, n)
	brief := r.Phase == PhaseStarting || r.needsBrief()
	if brief {
		text += e.threadText(p, r)
	}
	for _, it := range p.Queue {
		if it.To != r.ID || it.Sent != 0 {
			continue
		}
		if it.Kind == ItemTell && len(text)+len(e.tellText(r, append(tells, it.Text)))+2 > MaxTextBytes {
			break // the rest goes with the next text
		}
		items = append(items, it.N)
		if it.Kind == ItemTell {
			tells = append(tells, it.Text)
		} else {
			remind = true
		}
	}
	if r.Phase != PhaseStarting && len(items) == 0 {
		return draft{}, errNothing
	}
	d := draft{items: items, text: text, brief: brief}
	switch {
	case len(tells) > 0:
		if d.brief {
			d.text += "\n\n"
		}
		d.text += e.tellText(r, tells)
	case remind && !d.brief:
		d.text += e.remindText(r)
	}
	was, asked := *r, int64(0)
	if was.Phase == PhaseAsked {
		asked = p.asked(r.ID)
	}
	// It works from now on: its own report may come before Deliver returns.
	r.Phase, r.Why, r.EndedBy, r.Nudged = PhaseWorking, "", "", remind && len(tells) == 0
	d.back = func(_ *Project, r *Run) *Run {
		if r.Phase == PhaseWorking {
			r.Phase, r.Why, r.EndedBy, r.Nudged = was.Phase, was.Why, was.EndedBy, was.Nudged
		}
		return nil
	}
	if len(tells) > 0 {
		d.done = func(p *Project, r *Run) {
			say := "The lead wrote to " + r.Title + "."
			if was.Phase == PhaseAsked {
				say = "The lead answered " + r.Title + "."
			}
			p.event(EventTold, r.ID, say, e.now())
			ev := &p.Events[len(p.Events)-1]
			ev.Text, ev.Answers = flow.CapRunes(strings.Join(tells, "\n"), MaxTell), asked
		}
	}
	return d, nil
}
