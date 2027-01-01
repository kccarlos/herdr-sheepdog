package projects

import (
	"cmp"
	"slices"
	"strings"
	"time"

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
			out = append(out, Head{ID: id, Name: id, Unreadable: true, Line: "Its record could not be read"})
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
		Head:        Head{ID: p.ID, Name: p.Name, Folder: p.Folder, Archived: p.Archived, Hold: p.Hold, LastAt: p.Created},
		Goal:        p.Goal,
		AtOnce:      p.AtOnce,
		Limits:      Limits{AtOnceMax: MaxAtOnce, PerDay: StartsPerDay, Today: len(since(p.Starts, now, 24*time.Hour))},
		StateNote:   p.StateNote,
		Runs:        []RunView{},
		QuestionIDs: []string{},
		Decisions:   []OpenDecision{},
		Notes:       list(p.Notes),
		Events:      list(p.Events),
		Stop:        p.Stop,
		Leads:       []LeadView{},
	}
	if n := len(p.Events); n > 0 {
		v.LastAt = p.Events[n-1].At
	}
	lead := p.lead()
	v.Lead = HeadLead{Run: lead.ID, PaneID: lead.Pane, Kind: lead.Kind, State: e.leadState(id, lead, at[lead.ID]), Number: leadNumber(lead.ID)}
	for i := range p.Runs {
		r := &p.Runs[i]
		s := at[r.ID]
		if s.ok && s.Question != "" && !p.Archived { // an archived project's agents are ordinary ones
			v.QuestionIDs = append(v.QuestionIDs, s.Question)
		}
		if r.Role == RoleLead {
			v.Leads = append(v.Leads, LeadView{Run: r.ID, Number: leadNumber(r.ID), Started: r.Started, Ended: r.Ended})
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
		v.Runs = append(v.Runs, rv)
	}
	for _, d := range p.Decisions {
		if !d.Closed {
			v.Decisions = append(v.Decisions, OpenDecision{N: d.N, At: d.At, Text: d.Text, Options: list(d.Options)})
		}
	}
	v.NeedsYou = len(v.QuestionIDs) + len(v.Decisions)
	wakes := since(p.Wakes, now, time.Hour)
	v.Waiting = Waiting{Reports: len(p.reports())}
	if v.Waiting.Reports > 0 {
		switch {
		case p.Hold != "":
			v.Waiting.Why = WhyHold
		case v.Lead.State == LeadGone:
			v.Waiting.Why = WhyLeadGone
		case p.WakesAlone >= WakesAlone:
			v.Waiting.Why = WhyOwner
		case len(wakes) >= WakesPerHour:
			v.Waiting.Why = WhyHour
		}
	}
	v.Line = e.line(p, &v, wakes)
	return v
}

// line is the status line of design 5.1: the first that applies.
func (e *Engine) line(p *Project, v *View, wakes []time.Time) string {
	wait := count(v.Waiting.Reports, "report waits", "reports wait")
	switch {
	case v.NeedsYou == 1:
		return "1 needs you"
	case v.NeedsYou > 1:
		return count(v.NeedsYou, "", "need you")
	case p.Hold == HoldStopped:
		return "Stopped"
	case p.Hold == HoldRestart:
		return "Waiting since a restart"
	case p.Hold == HoldQuota:
		for i := len(p.Events) - 1; i >= 0; i-- { // who, and until when
			if p.Events[i].Kind == EventHold {
				return strings.TrimSuffix(p.Events[i].Say, ".")
			}
		}
		return "Out of quota"
	case v.Lead.State == LeadGone && v.Waiting.Reports > 0:
		return "The lead is not running · " + wait
	case v.Lead.State == LeadGone:
		return "The lead is not running"
	case p.Hold == HoldUnsure || len(p.unsure(v.Lead.Run)) > 0:
		return strings.TrimSuffix(sayUnsure, ".")
	case v.Waiting.Why == WhyHour:
		return wait + " until " + e.time(slices.MinFunc(wakes, time.Time.Compare).Add(time.Hour))
	case p.WakesAlone >= WakesAlone:
		return "Waits for you"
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
	if len(parts) == 0 {
		return "Ready"
	}
	return strings.Join(parts, " · ")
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
	case !s.rests():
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
