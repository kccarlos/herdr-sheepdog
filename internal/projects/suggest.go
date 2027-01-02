package projects

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// Threads that the lead suggests and the owner starts with one tap (design
// 6.5). A suggestion becomes a thread in one place, addThread, and only in the
// write that finds it without one.

var reSuggestion = regexp.MustCompile(`^s\d{1,9}$`)

// task is what a thread is started with.
type task struct {
	title       string
	brief       Brief
	write       bool
	kind, model string
}

func (s *Suggestion) task() task {
	return task{title: s.Title, brief: s.Brief, write: s.Write, kind: s.Kind, model: s.Model}
}

func (s *Suggestion) name() string { return s.ID + ` "` + s.Title + `"` }

// card is a card the owner can see, nil for none.
func (p *Project) card(n int64) *Card {
	for i := range p.Cards {
		if p.Cards[i].N == n && p.Cards[i].Closed != nil {
			return &p.Cards[i]
		}
	}
	return nil
}

func (p *Project) openCard() *Card {
	if n := len(p.Cards); n > 0 && p.Cards[n-1].Closed == nil {
		return &p.Cards[n-1]
	}
	return nil
}

// seenCard is the newest card the owner can see, 0 for none.
func (p *Project) seenCard() int64 {
	for i := len(p.Cards) - 1; i >= 0; i-- {
		if p.Cards[i].Closed != nil {
			return p.Cards[i].N
		}
	}
	return 0
}

// closeCard shows the owner what the lead suggested in the turn that ended.
func (p *Project) closeCard(now time.Time) {
	c := p.openCard()
	if c == nil {
		return
	}
	c.Closed = &now
	titles := make([]string, len(c.Items))
	for i, it := range c.Items {
		titles[i] = it.Title
	}
	p.event(EventSuggested, c.Lead, "The lead suggests: "+ended(strings.Join(titles, "; ")), now)
	p.Events[len(p.Events)-1].Card = c.N
}

// old: the card is only to read. Nothing makes it new again.
func (p *Project) old(c *Card, now time.Time) bool {
	return p.Archived || c.Lead != p.lead().ID || c.Closed != nil && (c.N != p.seenCard() || now.Sub(*c.Closed) >= CardKept)
}

func (p *Project) suggestion(id string) (*Card, *Suggestion) {
	for i := range p.Cards {
		for j := range p.Cards[i].Items {
			if p.Cards[i].Items[j].ID == id {
				return &p.Cards[i], &p.Cards[i].Items[j]
			}
		}
	}
	return nil, nil
}

// typing: a text for this run is on its way, and its turn may have begun.
func (p *Project) typing(run string) bool {
	return slices.ContainsFunc(p.Deliveries, func(d Delivery) bool { return d.To == run && d.State == DeliverySending })
}

// alive: r has or had work, and words to it still reach it.
func alive(r *Run) bool { return r != nil && (isOpen(r.Phase) || r.Phase == PhaseReturned) }

func sameTitle(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func errRuns(what, run string) error {
	return refuse(CodeThreadOpen, what+" runs already as "+run+".", "Use tell "+run+".")
}

// suggestedAs refuses a start under the title of a suggestion: the owner has
// not said yes to it, or it runs already.
func (p *Project) suggestedAs(title string, now time.Time) error {
	for i := range p.Cards {
		c := &p.Cards[i]
		for j := range c.Items {
			it := &c.Items[j]
			switch {
			case !sameTitle(it.Title, title):
			case it.Run != "" && alive(p.run(it.Run)):
				return errRuns("That", it.Run)
			case it.Run == "" && !p.old(c, now):
				return refuse(CodeSuggested, "That is suggested as "+it.ID+".", "Use start "+it.ID+" when the user says yes.")
			}
		}
	}
	return nil
}

// heldWent looks whether held words of the owner have begun the lead's turn:
// they go without the engine, and the lead's first command may come before the
// next look. Words that are just being typed are waited for: the lead can be
// faster than herdr's answer that it has them.
func (e *Engine) heldWent(ctx context.Context, id string) {
	var looks int
	var lead *Run
	var s seen
	for end := time.Now().Add(heldWait); ; {
		e.mu.Lock()
		if en := e.all[id]; en != nil {
			looks = en.looks
		}
		e.mu.Unlock()
		p, err := e.get(id)
		if err != nil || len(p.Held) == 0 {
			return
		}
		lead = p.lead()
		s = e.agent(lead)
		if !s.HeldGoes || !time.Now().Before(end) {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(heldPoll):
		}
	}
	_ = e.change(id, 0, func(en *entry, p *Project) error {
		if en.looks != looks || p.lead().ID != lead.ID || !p.settleHeld(en, s, false, e.now(), e.clock()) {
			return errSame
		}
		return nil
	})
}

const (
	heldWait = 5 * time.Second
	heldPoll = 50 * time.Millisecond
)

func (e *Engine) cmdSuggest(ctx context.Context, c call) (string, error) {
	p, err := e.get(c.project)
	if err != nil {
		return "", err
	}
	t, err := c.task(p)
	if err != nil {
		return "", err
	}
	line := c.one("line")
	if line == "" {
		return "", errInput("A suggestion needs a --line.", "Say in one or two lines what the user gets.")
	}
	if err := short("A --line", line, MaxLine); err != nil {
		return "", err
	}
	separate := false
	if t.write {
		separate, _, _ = repository(ctx, p.Folder)
	}
	e.heldWent(ctx, c.project)
	return e.apply(c, func(en *entry, p *Project, lead *Run) (string, error) {
		now := e.now()
		// What an earlier turn or an earlier lead suggested is not added to.
		if o := p.openCard(); o != nil && (o.Lead != lead.ID || o.N <= en.cut) {
			p.closeCard(now)
		}
		card := p.openCard()
		if card != nil {
			if len(card.Items) >= MaxSuggest {
				return "", refuse(CodeLimitSuggest, fmt.Sprintf("%d threads are suggested already, the most at a time.", MaxSuggest), "End your turn now.")
			}
			for _, it := range card.Items {
				if sameTitle(it.Title, t.title) {
					return "", refuse(CodeSuggested, "That is suggested as "+it.ID+".", "Use another title for other work.")
				}
			}
		}
		for i := range p.Runs {
			if r := &p.Runs[i]; r.Role == RoleThread && alive(r) && sameTitle(r.Title, t.title) {
				return "", errRuns("That", r.ID)
			}
		}
		if card != nil && t.write {
			for _, it := range card.Items {
				if _, same := shared(t.brief.Files, it.Brief.Files); same && it.Write {
					return "", refuse(CodeSameFiles, it.ID+" would write the same files.", "Make one thread of both, or ask with decide which one.")
				}
			}
		}
		if card == nil {
			p.Last.Card++
			p.Cards = append(p.Cards, Card{N: p.Last.Card, Lead: lead.ID})
			card = p.openCard()
		}
		p.Last.Suggestion++
		it := Suggestion{ID: "s" + strconv.FormatInt(p.Last.Suggestion, 10), Title: t.title, Line: line, Brief: t.brief,
			Write: t.write, Copy: separate, Begin: c.one("begin") != "", Kind: t.kind, Model: t.model}
		card.At, card.Items = now, append(card.Items, it)
		en.turn = e.clock()
		return it.ID + " is noted. The user sees it when your turn ends.", nil
	})
}

// mayAnswer: may the lead start this suggestion in its present turn? What the
// owner meant is the lead's to judge. That they wrote, after they could see
// the card, and that their words began this turn, is checked here.
func (p *Project) mayAnswer(en *entry, id string, now time.Time) error {
	c, it := p.suggestion(id)
	switch {
	case it == nil:
		return refuse(CodeNoSuggestion, "There is no "+id+".", "Run status.")
	case it.Run != "" && alive(p.run(it.Run)):
		return refuse(CodeStarted, id+" runs already as "+it.Run+".", "Use tell "+it.Run+".")
	case it.Run != "":
		return refuse(CodeStarted, id+" was started as "+it.Run+", which has ended.", "If the user asks for it again, start it with its own brief.")
	case p.old(c, now):
		return refuse(CodeCardOld, id+" is from an older card.", "If the user asks for it now, suggest it again or start it with its own brief.")
	case c.Closed == nil || en.answers != c.N:
		return refuse(CodeNotAnswered, "The user has not answered this card.", "End your turn. They press Start, or answer on the project's page.")
	}
	return nil
}

// cmdStartSuggested is `start s4`.
func (e *Engine) cmdStartSuggested(ctx context.Context, c call) (string, error) {
	if len(c.Flags) > 0 {
		return "", errInput(c.Text+" has its own brief.", "Leave out the flags.")
	}
	e.heldWent(ctx, c.project)
	var t task
	err := e.change(c.project, quiet, func(en *entry, p *Project) error {
		if err := p.mayAnswer(en, c.Text, e.now()); err != nil {
			return err
		}
		_, it := p.suggestion(c.Text)
		t, en.turn = it.task(), e.clock()
		return errSame
	})
	if err != nil {
		return "", err
	}
	return e.startByLead(ctx, c, t, c.Text)
}

// startSuggested is the owner's tap on Start. The rows go one after the other,
// and one that cannot start holds up no other.
func (e *Engine) startSuggested(ctx context.Context, dev, id string, a Act) error {
	if dev == "" || dev == DevVoice { // web asks for the device; nothing else may come here
		return refuse(CodeProofRequired, "Only a paired device can start this.", "")
	}
	if len(a.Items) == 0 || len(a.Items) > MaxSuggest {
		return errInput(fmt.Sprintf("Between 1 and %d suggestions start at once.", MaxSuggest), "")
	}
	p, err := e.get(id)
	if err != nil {
		return err
	}
	if p.notStarted() {
		return refuse(CodeNotStarted, "This project has not started.", "Send its first message.")
	}
	card := p.card(a.N)
	for _, item := range a.Items {
		if card == nil || !slices.ContainsFunc(card.Items, func(it Suggestion) bool { return it.ID == item }) {
			return refuse(CodeUnknownItem, "That is not here any more.", "")
		}
	}
	if p.old(card, e.now()) {
		return refuse(CodeCardOld, "This is from an older card.", "Ask for it again.")
	}
	for _, it := range card.Items {
		if !slices.Contains(a.Items, it.ID) {
			continue
		}
		err := e.startItem(ctx, id, it.ID)
		switch code := replyOf(err).Code; code {
		case CodeRecord, CodeUnknownProject, CodeArchived:
			return err
		case "", CodeHeld, CodeLimitAtOnce, CodeLimitComputer, CodeLimitDay, CodeSameFiles, CodeQuota, CodeLeadGone, CodeLeadBusy, CodeCardOld:
			// The View says these as long as they are true.
		default:
			_ = e.change(id, 0, func(_ *entry, p *Project) error {
				_, it := p.suggestion(it.ID)
				if it == nil || it.Run != "" {
					return errSame
				}
				it.Failed = &StartFailed{At: e.now(), Code: code, Why: sentence(err)}
				return nil
			})
		}
	}
	return nil
}

// startItem makes a thread of one suggestion, or finds that it is one.
func (e *Engine) startItem(ctx context.Context, id, item string) error {
	p, err := e.get(id)
	if err != nil {
		return err
	}
	_, it := p.suggestion(item)
	if it == nil || it.Run != "" {
		return nil
	}
	if err := e.leadRuns(p); err != nil {
		return err
	}
	t := it.task()
	spec, _, err := e.canStart(ctx, p, p.lead(), t)
	if err != nil {
		return err
	}
	started := false
	err = e.change(id, must, func(_ *entry, p *Project) error {
		c, it := p.suggestion(item)
		switch {
		case p.Archived:
			return errArchived()
		case it == nil || it.Run != "": // another device, or the lead
			return errSame
		case p.old(c, e.now()):
			return refuse(CodeCardOld, "This is from an older card.", "Ask for it again.")
		}
		if _, err := e.addThread(p, p.lead(), t, &spec, item, ByOwner); err != nil {
			return err
		}
		p.WakesAlone, started = 0, true // the owner is there
		return nil
	})
	if err != nil || !started {
		return err
	}
	e.launch(id, spec.Run, spec)
	return nil
}

// leadRuns: a thread without a lead would report to nobody.
func (e *Engine) leadRuns(p *Project) error {
	lead := p.lead()
	switch e.leadState(p.ID, lead, e.agent(lead)) {
	case LeadGone:
		return refuse(CodeLeadGone, sayLeadGone, "")
	case LeadStarting:
		return refuse(CodeLeadBusy, sayLeadStarts, "")
	}
	return nil
}

const (
	sayLeadGone   = "The lead is not running. Open it again first."
	sayLeadStarts = "The lead is starting. Try again in a moment."
)

// neverBegan ends a thread whose agent is not there and never got its task. One
// from a card was no thread yet: its row can be started again. It returns who
// started that, and "" for any other thread.
func (p *Project) neverBegan(r *Run, why string, now time.Time) (by string) {
	_, it := p.suggestion(r.Suggestion)
	if it == nil || it.Run != r.ID || r.Briefed != "" {
		p.fail(r, why, now)
		return ""
	}
	by = it.By
	r.Phase, r.Ended, r.Void = PhaseClosed, &now, true
	p.drop(r.ID, ItemTell, ItemRemind)
	it.Run, it.By, it.Failed = "", "", &StartFailed{At: now, Code: CodeStartFailed, Why: why}
	p.event(EventUnstarted, r.ID, it.Title+" did not start: "+why, now)
	p.Events[len(p.Events)-1].Suggestion = it.ID
	if by == ByLead { // it told the user that it runs
		it.Told = ""
		p.queue(p.lead().ID, ItemFailed, r.ID, it.name()+" did not start: "+why, now)
	}
	return by
}

// startedNote tells the lead in its next text what the owner started without
// it, and once how to suggest when its first text did not say so. told keeps
// that it was said. The note begins with a new line; brief: the text has the
// whole introduction.
func (e *Engine) startedNote(p *Project, lead *Run, brief bool) (note string, told func(*Project, *Run)) {
	var started, not []string
	said := map[string]string{}
	for _, c := range p.Cards {
		for _, it := range c.Items {
			switch {
			case it.Run == it.Told:
				continue
			case it.Run == "":
				not = append(not, it.Told)
			default:
				started = append(started, it.ID+" as "+it.Run+` "`+it.Title+`"`)
			}
			said[it.ID] = it.Run
		}
	}
	if len(started) > 0 {
		reports := "Its report comes to you by itself."
		if len(started) > 1 {
			reports = "Their reports come to you by themselves."
		}
		note = "\nThe user started " + and(started) + ". " + reports
	}
	if len(not) > 0 {
		note += "\n" + and(not) + " did not begin after all. The user sees it and can start it again."
	}
	hint := !brief && !lead.Suggest
	if hint {
		note += "\nNew: " + e.cmd(lead) + suggestHint
	}
	return note, func(p *Project, r *Run) {
		for id, run := range said {
			if _, it := p.suggestion(id); it != nil {
				it.Told = run
			}
		}
		r.Suggest = r.Suggest || hint
	}
}

func and(all []string) string {
	if n := len(all); n > 1 {
		return strings.Join(all[:n-1], ", ") + " and " + all[n-1]
	}
	return strings.Join(all, "")
}

// suggestedLines are the rows of the newest card, for status.
func (p *Project) suggestedLines(now time.Time) []string {
	if len(p.Cards) == 0 || p.old(&p.Cards[len(p.Cards)-1], now) {
		return nil
	}
	var out []string
	for _, it := range p.Cards[len(p.Cards)-1].Items {
		say := "not started"
		switch {
		case it.Run != "" && it.By == ByOwner:
			say = "started by the user as " + it.Run
		case it.Run != "":
			say = "started as " + it.Run
		case it.Failed != nil:
			say = "did not start: " + it.Failed.Why
		}
		out = append(out, it.name()+", "+say)
	}
	return out
}

// task is what start and suggest say of a thread.
func (c call) task(p *Project) (task, error) {
	for _, err := range []error{c.words("A title", MaxTitle), short("A --brief", c.one("brief"), MaxBrief), c.parts(MaxPart, "point", "file")} {
		if err != nil {
			return task{}, err
		}
	}
	if c.one("brief") == "" {
		return task{}, errInput("A thread needs a --brief.", "Say what to do and when it is done.")
	}
	t := task{title: c.Text, write: c.one("write") != "", model: c.one("model"), kind: c.one("agent")}
	if t.kind == "" {
		t.kind = c.run.Kind
	}
	if t.kind != KindClaude && t.kind != KindCodex {
		return task{}, refuse(CodeNotKind, "A thread is claude or codex.", "Use --agent claude or --agent codex.")
	}
	if err := checkProgram(t.kind, t.model, ""); err != nil {
		return task{}, err
	}
	files := []string{}
	for _, f := range c.Flags["file"] {
		f = filepath.ToSlash(inFolder(p.Folder, f))
		if t.write && (f == ".." || strings.HasPrefix(f, "../") || filepath.IsAbs(f)) {
			return task{}, errInput("A --file of a thread that writes is inside the project's folder.", "Name it as seen from "+flow.CleanText(p.Folder)+".")
		}
		files = append(files, f)
	}
	if t.write && len(files) == 0 {
		return task{}, refuse(CodeNoFiles, "A thread that writes needs its files.", "Name them with --file.")
	}
	t.brief = Brief{Text: c.one("brief"), Points: list(c.Flags["point"]), Files: files}
	return t, nil
}

// canStart makes the checks of a start that ask Host. addThread makes the
// others again: here they only spare those calls.
func (e *Engine) canStart(ctx context.Context, p *Project, lead *Run, t task) (spec StartSpec, dirty bool, err error) {
	e.mu.Lock()
	err = e.mayStart(p, t.write, t.brief.Files)
	e.mu.Unlock()
	if err != nil {
		return StartSpec{}, false, err
	}
	spec = StartSpec{Project: p.ID, Kind: t.kind, Model: t.model, Folder: p.Folder, Name: flow.CapRunes(t.title, MaxName)}
	if t.write {
		is, head, changes := repository(ctx, p.Folder)
		if is && head == "" {
			return StartSpec{}, false, refuse(CodeNoWorktree, "Git has no commit here that a branch can begin at.", "Start it without --write, or do the work yourself.")
		}
		if is {
			spec.base, dirty = head, changes
			spec.Branch = "sheepdog/" + p.ID + "/new" // the run has no number yet
		}
	}
	if spec.Branch == "" {
		spec.Beside = lead.Pane
	}
	if _, err := e.host.Ready(ctx, spec); err != nil {
		if isCode(err, CodeNotKind) {
			other := map[string]string{KindClaude: KindCodex, KindCodex: KindClaude}[t.kind]
			return StartSpec{}, false, refuse(CodeNotKind, sentence(err), "Use --agent "+other+".")
		}
		if isCode(err, CodeNoWorktree) {
			return StartSpec{}, false, refuse(CodeNoWorktree, sentence(err), "Start it without --write, or do the work yourself.")
		}
		return StartSpec{}, false, passed(err, CodeUnreachable, "herdr does not answer.", "Try again in a moment.")
	}
	return spec, dirty, e.quota(ctx, t.kind, t.model)
}

// addThread puts a new thread into the record and completes its spec. It is the
// one place where a thread begins, in the same write as the checks. item is its
// suggestion, "" for none, and by who starts that.
func (e *Engine) addThread(p *Project, lead *Run, t task, spec *StartSpec, item, by string) (*Run, error) {
	if err := e.mayStart(p, t.write, t.brief.Files); err != nil {
		return nil, err
	}
	now := e.now()
	p.Last.Thread++
	brief := t.brief
	r := Run{ID: "t" + strconv.Itoa(p.Last.Thread), Role: RoleThread, Kind: t.kind, Model: t.model, Cwd: p.Folder, Phase: PhaseStarting, Started: now,
		Title: t.title, Write: t.write, Base: spec.base, Brief: &brief, Suggestion: item}
	r.Key = newKey(p.ID, r.ID)
	if spec.Branch != "" {
		spec.Branch = "sheepdog/" + p.ID + "/" + r.ID
		r.Branch = spec.Branch
	} else {
		spec.Beside = lead.Pane
	}
	spec.Run, spec.Args = r.ID, e.args(p.ID, r.ID, t.kind)
	p.Runs = append(p.Runs, r)
	p.Starts = append(p.Starts, now)
	p.event(EventStarted, r.ID, r.Title+" started.", now)
	if _, it := p.suggestion(item); it != nil {
		it.Run, it.By, it.Failed = r.ID, by, nil
		ev := &p.Events[len(p.Events)-1]
		ev.Suggestion, ev.By = item, by
		if by == ByLead {
			it.Told, ev.By = r.ID, lead.ID
		}
	}
	return &p.Runs[len(p.Runs)-1], nil
}

// startByLead starts a thread for the lead's command; item is its suggestion,
// "" for none.
func (e *Engine) startByLead(ctx context.Context, c call, t task, item string) (string, error) {
	p, err := e.get(c.project)
	if err != nil {
		return "", err
	}
	spec, dirty, err := e.canStart(ctx, p, &c.run, t)
	if err != nil {
		return "", err
	}
	say, err := e.apply(c, func(en *entry, p *Project, lead *Run) (string, error) {
		err := p.suggestedAs(t.title, e.now())
		if item != "" {
			err = p.mayAnswer(en, item, e.now())
		}
		if err != nil {
			return "", err
		}
		r, err := e.addThread(p, lead, t, &spec, item, ByLead)
		if err != nil {
			return "", err
		}
		say := threadName(r) + " starts."
		if item != "" {
			say = item + " starts as " + threadName(r) + "."
		}
		say += " Its report comes to you by itself."
		if r.Branch != "" {
			say += " It works on the branch " + r.Branch + "."
			if dirty {
				say += " Changes in the folder that are not committed are not in it."
			}
		}
		return say, nil
	})
	if err != nil {
		return "", err
	}
	e.launch(c.project, spec.Run, spec)
	return say, nil
}

// cards are the cards for a client. Nothing here asks Host.
func (e *Engine) cards(p *Project, lead string, now time.Time) []CardView {
	out := []CardView{}
	for i := range p.Cards {
		c := &p.Cards[i]
		if c.Closed == nil {
			continue
		}
		v := CardView{N: c.N, At: c.At, Closed: *c.Closed, Old: p.old(c, now), Items: []SuggestionView{}}
		left := 0
		for _, it := range c.Items {
			v.Items = append(v.Items, SuggestionView{ID: it.ID, Title: it.Title, Line: it.Line, Brief: it.Brief.Text, Points: list(it.Brief.Points),
				Files: list(it.Brief.Files), Write: it.Write, Copy: it.Copy, Kind: it.Kind, Model: it.Model, Begin: it.Begin, Run: it.Run, By: it.By, Failed: it.Failed})
			if it.Run == "" {
				left++
			}
		}
		if !v.Old && left > 0 {
			e.mayTap(p, c, &v, lead, left)
		}
		out = append(out, v)
	}
	return out
}

// mayTap says what of a card can start now, in the words of the refusals.
func (e *Engine) mayTap(p *Project, c *Card, v *CardView, lead string, left int) {
	switch {
	case lead == LeadGone:
		v.Blocked = sayLeadGone
		return
	case lead == LeadStarting:
		v.Blocked = sayLeadStarts
		return
	case p.Hold != "":
		v.Blocked = "Continue first."
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.mayStart(p, false, nil); err != nil {
		v.Blocked = replyOf(err).Why
		return
	}
	v.Room = min(MaxSuggest, p.AtOnce-p.openThreads(), MaxOpenThreads-e.allOpen(p), StartsPerDay-len(since(p.Starts, e.now(), 24*time.Hour)))
	if v.Room < left {
		v.RoomSay = fmt.Sprintf("Only %d more can run now.", v.Room)
	}
	for i := range c.Items {
		it := &c.Items[i]
		if it.Run != "" {
			continue
		}
		if o, _ := p.writes("", it.Brief.Files); it.Write && o != nil {
			v.Items[i].Blocked = o.Title + " works on the same files."
		} else if u := e.usage[it.Kind]; e.clock().Sub(u.at) < UsageKept {
			if err := u.low(it.Kind, it.Model, e.clock()); err != nil {
				v.Items[i].Blocked = replyOf(err).Why
			}
		}
	}
}
