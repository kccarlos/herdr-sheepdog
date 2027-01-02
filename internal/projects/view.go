package projects

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// Heads implements API.
func (e *Engine) Heads() []Head {
	e.mu.Lock()
	all := make(map[string]*Project, len(e.all))
	for id, en := range e.all {
		all[id] = en.p
	}
	e.mu.Unlock()
	out := make([]Head, 0, len(all))
	created := map[string]time.Time{}
	for id, p := range all {
		if p == nil {
			out = append(out, Head{ID: id, Name: id, Unreadable: true, Line: "Its record could not be read", LineKind: LineFailed, QuestionIDs: []string{}})
			continue
		}
		created[id] = p.Created
		out = append(out, e.view(id, p, e.look(p)).Head)
	}
	slices.SortFunc(out, func(a, b Head) int {
		return cmp.Or(created[b.ID].Compare(created[a.ID]), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// View implements API.
func (e *Engine) View(id string) (View, error) {
	p, err := e.get(id)
	if err != nil {
		return View{}, err
	}
	return e.view(id, p, e.look(p)), nil
}

// status is a thread's phase, or that it waits for an answer on its screen.
func status(r *Run, s seen) string {
	if s.ok && s.Question != "" && (r.Phase == PhaseStarting || r.Phase == PhaseWorking) {
		return StatusWaiting
	}
	return r.Phase
}

// view makes what a client sees of a record and the live agents.
func (e *Engine) view(id string, p *Project, at map[string]seen) View {
	now := e.now()
	v := View{
		Head:      Head{ID: p.ID, Name: p.Name, Folder: p.Folder, Archived: p.Archived, Hold: p.Hold, LastAt: p.Created, QuestionIDs: []string{}},
		Goal:      p.Goal,
		AtOnce:    p.AtOnce,
		Limits:    Limits{AtOnceMax: MaxAtOnce, PerDay: StartsPerDay, Today: len(since(p.Starts, now, 24*time.Hour))},
		StateNote: p.StateNote,
		Runs:      []RunView{},
		Decisions: []OpenDecision{},
		Notes:     list(p.Notes),
		Events:    list(p.Events),
		Stop:      p.Stop,
		Leads:     []LeadView{},
	}
	if n := len(p.Events); n > 0 {
		v.LastAt = p.Events[n-1].At
	}
	if p.StateNote != nil {
		v.Say = firstSentence(p.StateNote.Text)
	}
	wrote := p.wrote()
	var asked time.Time // of v.Asks
	lead := p.lead()
	v.Lead = HeadLead{Run: lead.ID, PaneID: lead.Pane, Kind: lead.Kind, State: e.leadState(id, lead, at[lead.ID]), Number: leadNumber(lead.ID)}
	if p.notStarted() {
		if e.begins(id) {
			v.Goal, v.Lead.State = p.Draft, LeadStarting
		} else {
			v.NotStarted, v.Draft, v.Lead.State = true, p.Draft, LeadIdle
		}
	}
	for i := range p.Runs {
		r := &p.Runs[i]
		s := at[r.ID]
		if s.ok && s.Question != "" && !p.Archived { // an archived project's agents are ordinary ones
			v.QuestionIDs = append(v.QuestionIDs, s.Question)
			if v.Asks == nil || s.Since.Before(asked) { // it asks since it stopped
				asked, v.Asks = s.Since, &Asks{Run: r.ID, Title: r.Title, Role: r.Role, QuestionID: s.Question}
			}
		}
		if r.Role == RoleLead {
			if !v.NotStarted {
				v.Leads = append(v.Leads, LeadView{Run: r.ID, Number: leadNumber(r.ID), Started: r.Started, Ended: r.Ended})
			}
			continue
		}
		rv := runView(r, s)
		switch rv.Status {
		case PhaseStarting, PhaseWorking:
			v.Threads.Working++
		case StatusWaiting, PhaseAsked, PhaseBlocked:
			v.Threads.Waiting++
		case PhaseReturned:
			v.Threads.Returned++
		}
		if isOpen(r.Phase) && rv.Of > 0 {
			if v.Steps == nil {
				v.Steps = &HeadSteps{}
			}
			v.Steps.Done += rv.Done
			v.Steps.Of += rv.Of
		}
		if r.Result != nil {
			v.Results++
			if !r.Result.At.Before(wrote) {
				v.LeftOut += len(r.Result.NotDone)
			}
		}
		v.Runs = append(v.Runs, rv)
	}
	for _, d := range p.Decisions {
		if !d.Closed {
			v.Decisions = append(v.Decisions, OpenDecision{N: d.N, At: d.At, Text: d.Text, Options: list(d.Options), Reason: d.Reason, Answer: p.answerOf(d.N)})
		}
	}
	unanswered := 0
	for _, d := range v.Decisions {
		if d.Answer != "" {
			continue
		}
		if unanswered++; unanswered == 1 {
			v.OpenDecision = &d
		}
	}
	if d := v.OpenDecision; d != nil && (v.Asks == nil || d.At.Before(asked)) {
		v.Asks = &Asks{Run: lead.ID, Role: RoleLead}
	}
	if p.Hold == HoldQuota {
		v.HoldUntil = p.HoldUntil
	}
	v.NeedsYou = len(v.QuestionIDs) + unanswered
	wakes := since(p.Wakes, now, time.Hour)
	unsent := at[lead.ID].ok && at[lead.ID].HeldStays
	v.Waiting = Waiting{Reports: len(p.reports())}
	if v.Waiting.Reports > 0 {
		switch {
		case p.Hold != "":
			v.Waiting.Why = WhyHold
		case v.Lead.State == LeadGone:
			v.Waiting.Why = WhyLeadGone
		case unsent:
			v.Waiting.Why = WhyMessage
		case p.WakesAlone >= WakesAlone:
			v.Waiting.Why = WhyOwner
		case len(wakes) >= WakesPerHour:
			v.Waiting.Why = WhyHour
		}
	}
	if p.nothingOpen() && v.NeedsYou == 0 && at[lead.ID].Held == "" && v.Lead.State == LeadIdle {
		v.ReadyAt = p.ReadyAt
		v.Opened = p.ReadyAt != nil && p.Opened != nil && p.Opened.Equal(*p.ReadyAt)
	}
	v.Line, v.LineKind, v.LineRun = e.line(p, &v, wakes, unsent)
	return v
}

// line is the status line of design 5.1, the first that applies, what it is
// about, and the one thread it names.
func (e *Engine) line(p *Project, v *View, wakes []time.Time, unsent bool) (line, kind, run string) {
	wait := count(v.Waiting.Reports, "result waits", "results wait")
	also := func(s, more string) string {
		if more != "" {
			s += " · " + more
		}
		return s
	}
	working := ""
	if v.Threads.Working > 0 {
		working = count(v.Threads.Working, "working", "working")
	}
	message := ""
	if unsent {
		message = "a message of yours was not sent"
	}
	said := func() string { return strings.TrimSuffix(p.lastHold().Say, ".") }
	failed, which := p.failedSince()
	switch {
	case p.Archived:
		return "Archived", LineStopped, ""
	case v.NotStarted:
		return "Not started", LineReady, ""
	case v.NeedsYou == 1:
		if v.Asks.Role == RoleThread {
			return also(v.Asks.Title+" needs you", working), LineNeedsYou, v.Asks.Run
		}
		return also("The lead needs you", working), LineNeedsYou, ""
	case v.NeedsYou > 1:
		return also(count(v.NeedsYou, "", "things need you"), working), LineNeedsYou, ""
	case p.Hold == HoldStopped:
		return also("Stopped", message), LineStopped, ""
	case p.Hold == HoldRestart:
		return also("Waiting since a restart", message), LineHeld, ""
	case p.Hold == HoldQuota:
		return also(said(), message), LineHeld, ""
	case v.Lead.State == LeadGone && v.Waiting.Reports > 0:
		return also("The lead is not running", wait), LineGone, ""
	case v.Lead.State == LeadGone:
		return "The lead is not running", LineGone, ""
	case unsent:
		return also("A message of yours was not sent", working), LineHeld, ""
	case failed == 1 && which.Phase == PhaseSilent:
		return also(which.Title+" went quiet", working), LineFailed, which.ID
	case failed == 1:
		return also(which.Title+" stopped with an error", working), LineFailed, which.ID
	case failed > 1:
		return also(count(failed, "", "threads did not finish"), working), LineFailed, ""
	case p.Hold == HoldUnsure:
		return said(), LineHeld, ""
	case len(p.unsure(v.Lead.Run)) > 0:
		return strings.TrimSuffix(sayUnsure, "."), LineHeld, ""
	case v.Waiting.Why == WhyHour:
		return wait + " until " + e.time(slices.MinFunc(wakes, time.Time.Compare).Add(time.Hour)), LineHeld, ""
	case p.WakesAlone >= WakesAlone:
		return "Waits for you", LineHeld, ""
	case p.nothingOpen() && v.Lead.State == LeadIdle:
		if v.Results == 0 {
			return "Ready", LineReady, ""
		}
		return also("Ready", count(v.Results, "result", "results")), LineReady, ""
	case p.openThreads() == 0 && v.Lead.State == LeadStarting:
		return "The lead is starting", LineWorking, ""
	case p.openThreads() == 0:
		return "The lead is working", LineWorking, ""
	}
	var parts []string
	for _, c := range []struct {
		n    int
		what string
	}{{v.Threads.Working, "working"}, {v.Threads.Waiting, "waiting"}, {v.Threads.Returned, "returned"}} {
		if c.n > 0 {
			parts = append(parts, count(c.n, c.what, c.what))
		}
	}
	return strings.Join(parts, " · "), LineWorking, ""
}

// begins: the first message of a project is starting its lead.
func (e *Engine) begins(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	en := e.all[id]
	return en != nil && en.begins
}

// wrote is when the owner last wrote.
func (p *Project) wrote() time.Time {
	if len(p.Words) == 0 {
		return p.Created
	}
	return p.Words[len(p.Words)-1].At
}

// failedSince counts the threads that failed or went quiet since the owner last
// wrote, and have not gone on since.
func (p *Project) failedSince() (n int, which *Run) {
	wrote := p.wrote()
	for i := range p.Runs {
		r := &p.Runs[i]
		if r.Phase != PhaseFailed && r.Phase != PhaseSilent {
			continue
		}
		if slices.ContainsFunc(p.Events, func(ev Event) bool {
			return ev.Run == r.ID && (ev.Kind == EventFailed || ev.Kind == EventSilent) && !ev.At.Before(wrote)
		}) {
			n, which = n+1, r
		}
	}
	return n, which
}

func (e *Engine) leadState(id string, r *Run, s seen) string {
	e.mu.Lock()
	l := e.liveLocked(id, r.ID)
	launching, sent := l.launching(e.clock()), l.sent
	var lifted time.Time
	if en := e.all[id]; en != nil {
		lifted = en.lifted
	}
	e.mu.Unlock()
	switch {
	case !s.ok && (launching || r.Phase == PhaseStarting && r.Pane == "" && e.now().Sub(r.Started) < launchWait):
		return LeadStarting
	case !s.ok:
		return LeadGone
	case s.Question != "" || s.State == herdr.StateBlocked:
		return LeadWaiting
	case r.Phase == PhaseStarting:
		return LeadStarting
	case !s.rests(), !s.Since.After(sent) && e.clock().Sub(sent) < settleWait: // or it just got a text
		return LeadWorking
	case s.Stop != nil && s.Stop.Kind == workerlog.StopQuota && s.Since.After(lifted) && s.Since.After(sent):
		return LeadOutOfQuota
	}
	return LeadIdle
}

func runView(r *Run, s seen) RunView {
	v := RunView{
		ID: r.ID, Title: r.Title, Kind: r.Kind, PaneID: r.Pane, Status: status(r, s), Write: r.Write, Branch: r.Branch,
		Points: []string{}, Files: []string{}, Steps: list(r.Steps), Of: len(r.Steps), Why: r.Why,
		Started: r.Started, Ended: r.Ended, Result: r.Result, Checked: r.Checked,
	}
	if s.ok {
		v.QuestionID = s.Question
	}
	if r.Brief != nil {
		v.Brief, v.Points, v.Files = r.Brief.Text, list(r.Brief.Points), list(r.Brief.Files)
	}
	for _, st := range r.Steps {
		if st.Done {
			v.Done++
		} else if v.Now == "" {
			v.Now = st.Text
		}
	}
	return v
}

// nothingOpen: no work, no question of the lead and no report waits, and there
// is no hold.
func (p *Project) nothingOpen() bool {
	return !p.Archived && p.Hold == "" && p.openThreads() == 0 && len(p.reports()) == 0 &&
		!slices.ContainsFunc(p.Decisions, func(d Decision) bool { return !d.Closed })
}

// noteReady keeps when everything was done, from the first look that finds it
// so until something begins again.
func (p *Project) noteReady(en *entry, at map[string]seen) (changed bool) {
	lead := p.lead()
	s := at[lead.ID]
	ready := p.nothingOpen() && lead.Phase == PhaseReady && s.Held == "" && en.live(lead.ID).over(s)
	if ready == (p.ReadyAt != nil) {
		return false
	}
	if !ready {
		p.ReadyAt = nil
		return true
	}
	done := s.Since.UTC().Truncate(time.Second)
	for _, ev := range p.Events {
		switch ev.Kind {
		case EventReturned, EventFailed, EventSilent, EventStopped:
			if ev.At.After(done) {
				done = ev.At
			}
		}
	}
	p.ReadyAt = &done
	return true
}

// firstSentence is the first sentence of a text, at most MaxHeadSay characters.
// It is cut between words, and between characters where words have no spaces.
func firstSentence(text string) string {
	r := []rune(text)
	for i, c := range r {
		if strings.ContainsRune("。！？", c) || strings.ContainsRune(".!?…", c) && (i+1 == len(r) || r[i+1] == ' ') {
			r = r[:i+1]
			break
		}
	}
	if len(r) <= MaxHeadSay {
		return string(r)
	}
	cut := MaxHeadSay - 1 // one for the mark
	for i := cut; i > 0; i-- {
		if r[i] == ' ' || wide(r[i]) || wide(r[i-1]) {
			cut = i
			break
		}
	}
	return strings.TrimRight(string(r[:cut]), " ,;:，、；：") + "…"
}

// wide is a character of a script that is written without spaces.
func wide(c rune) bool {
	return unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana) || c >= 0x3000 && c <= 0x303f || c >= 0xff00 && c <= 0xffef
}

var (
	reClock = regexp.MustCompile(`(?i)^(?:at )?(\d{1,2})(?::(\d{2}))? ?([ap]m)?$`)
	reZone  = regexp.MustCompile(`\(([A-Za-z_]+(?:/[A-Za-z0-9_+-]+)*)\)`)
)

func (e *Engine) resets(s seen) *time.Time { return LimitReset(s.Stop, s.Since.In(e.zone)) }

// LimitReset is when the quota of an agent whose turn stopped at from starts
// again, nil when its program gave no time that can be read. A clock without a
// date is the next one after from, in from's zone unless the program names one.
func LimitReset(stop *workerlog.TurnError, from time.Time) *time.Time {
	at := world.ParseLimitReset(stop.Message, from)
	if at.IsZero() && stop.ResetAfter > 0 {
		at = from.Add(stop.ResetAfter)
	}
	if m := reClock.FindStringSubmatch(strings.TrimSpace(stop.ResetsAt)); at.IsZero() && m != nil {
		if z := reZone.FindStringSubmatch(stop.Message); z != nil {
			loc, err := time.LoadLocation(z[1])
			if err != nil {
				return nil
			}
			from = from.In(loc)
		}
		layout, clock := "15:04", m[1]+":"+cmp.Or(m[2], "00")
		if m[3] != "" {
			layout, clock = "3:04pm", clock+strings.ToLower(m[3])
		} else if m[2] == "" {
			return nil // a number alone is no time
		}
		t, err := time.Parse(layout, clock)
		if err != nil {
			return nil
		}
		at = time.Date(from.Year(), from.Month(), from.Day(), t.Hour(), t.Minute(), 0, 0, from.Location())
		if !at.After(from) {
			at = time.Date(from.Year(), from.Month(), from.Day()+1, t.Hour(), t.Minute(), 0, 0, from.Location())
		}
	}
	if at.IsZero() {
		return nil
	}
	at = at.UTC().Truncate(time.Second)
	return &at
}
