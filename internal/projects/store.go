package projects

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
)

const (
	recordFile = "project.json"
	idLetters  = "abcdefghijklmnopqrstuvwxyz23456789"
	keyLength  = 12
	// closedDecisions are kept so that status can repeat the last answers.
	closedDecisions = 20
)

var reProject = regexp.MustCompile(`^p[a-z2-9]{4}$`)

// entry is a project in memory. p is replaced by each change and never changed
// in place, so a reader may keep it without the mutex. nil: unreadable.
type entry struct {
	p    *Project
	runs map[string]*live
	// lifted is when the owner last lifted a hold: an agent that stopped for the
	// quota before that does not set the hold again.
	lifted time.Time
	// wake: the lead's present turn began with a wake.
	wake bool
	// late are notices found while the records were read; the first look sends them.
	late      []Notice
	fresh     bool // a fresh lead is being started
	begins    bool // the first message is starting the lead
	answering map[int64]bool
	doing     map[string]chan struct{} // commands that run now
	working   bool
	again     bool
	sig       string
	// looks counts the changes of Held: a look from before one says nothing
	// about it.
	looks int
	// answers is the card that the words of the owner which began the lead's
	// present turn can answer, 0 for none. Only such a turn may start a
	// suggestion. What is open of the cards up to cut is of an earlier turn.
	answers, cut int64
	// by is the delivery that set these two, 0 for a held message.
	by int64
	// turn is the last proof that a turn of the lead runs. herdr tells of a new
	// turn a little later.
	turn time.Time
}

// live is what is known of a run only while the daemon runs.
type live struct {
	gate     chan struct{} // one delivery, stop or close at a time
	owners   int           // messages of the owner that wait for the gate
	sent     time.Time     // when the last delivery began
	launched time.Time
	seen     bool // the agent was there
	moved    bool // it was in a turn since the owner was last told of its quota
	gone     time.Time
	looked   time.Time     // the last look while it starts
	waited   time.Duration // of BriefWait
	foreign  bool          // another agent is in its terminal
	failed   int           // texts in a row that failed for no known reason
	stopBy   string        // who ends its turn: a look may see the end first
	stopAt   time.Time
}

func newEntry(p *Project) *entry {
	return &entry{p: p, runs: map[string]*live{}, answering: map[int64]bool{}, doing: map[string]chan struct{}{}}
}

// stopper is who ended the turn, "" when their stop is so long ago that somebody
// else did, in the terminal.
func (l *live) stopper(now time.Time) string {
	if now.Sub(l.stopAt) > stopSeen {
		return ""
	}
	return l.stopBy
}

func (en *entry) live(run string) *live {
	l := en.runs[run]
	if l == nil {
		l = &live{gate: make(chan struct{}, 1)}
		en.runs[run] = l
	}
	return l
}

// How a change is written.
const (
	// must: without the file there is no change.
	must = 1 << iota
	// quiet: no client sees a difference.
	quiet
)

// errSame ends a change that changes nothing.
var errSame = errors.New("projects: nothing to change")

// change is the one way to change a record. fn gets a copy. Without must the
// change also counts when the file cannot be written: what was typed was
// typed, and a stop is a stop.
func (e *Engine) change(id string, how int, fn func(en *entry, p *Project) error) error {
	e.mu.Lock()
	en := e.all[id]
	if en == nil {
		e.mu.Unlock()
		return refuse(CodeUnknownProject, "That project is not here any more.", "")
	}
	if en.p == nil {
		e.mu.Unlock()
		return errRecord()
	}
	next, err := clone(en.p)
	if err == nil {
		err = fn(en, next)
	}
	if err != nil {
		e.mu.Unlock()
		if errors.Is(err, errSame) {
			return nil
		}
		return err
	}
	next.tidy(e.now())
	err = factory.WriteJSON(e.path(id, recordFile), next.disk())
	if err != nil {
		err = refuse(CodeRecord, "The project's record could not be written.", "")
		if how&must != 0 {
			e.mu.Unlock()
			return err
		}
	}
	en.p = next
	e.publishLocked()
	e.mu.Unlock()
	if how&quiet == 0 {
		e.changed(id)
	}
	return err
}

func (e *Engine) changed(id string) {
	e.log.Log(logSource, LogChanged, "", map[string]any{"project": id})
}

// get is the record as it is now.
func (e *Engine) get(id string) (*Project, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	en := e.all[id]
	switch {
	case en == nil:
		return nil, refuse(CodeUnknownProject, "That project is not here any more.", "")
	case en.p == nil:
		return nil, errRecord()
	}
	return en.p, nil
}

func (e *Engine) path(id string, more ...string) string {
	return filepath.Join(append([]string{e.dir, id}, more...)...)
}

// publishLocked makes the tags anew. RoleOf reads them without the mutex,
// since it may be called with a lock of the supervisor held.
func (e *Engine) publishLocked() {
	tags := map[string]Tag{}
	for id, en := range e.all {
		if en.p == nil || en.p.Archived {
			continue
		}
		for _, r := range en.p.Runs {
			if r.Pane == "" || r.Phase == PhaseClosed || en.live(r.ID).foreign {
				continue
			}
			t := Tag{ID: id, Role: r.Role}
			if r.Role == RoleThread {
				t.Thread = r.ID
			}
			tags[r.Pane] = t
		}
	}
	e.tags.Store(&tags)
}

func clone(p *Project) (*Project, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var out Project
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// load reads every record. What cannot be read stays as it is on the disk.
func (e *Engine) load() error {
	entries, err := os.ReadDir(e.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range entries {
		id := d.Name()
		if !d.IsDir() || !reProject.MatchString(id) {
			continue
		}
		var p Project
		err := factory.ReadJSON(e.path(id, recordFile), &p)
		if errors.Is(err, os.ErrNotExist) {
			continue // it never got a record
		}
		if err != nil || p.V < 1 || p.V > RecordVersion || p.ID != id || p.lead() == nil {
			e.all[id] = newEntry(nil)
			continue
		}
		p.fromDisk()
		e.all[id] = newEntry(&p)
	}
	for id, en := range e.all {
		if en.p != nil {
			_ = e.change(id, quiet, e.recover)
		}
	}
	e.publishLocked()
	return nil
}

// recover is the first look at a record after a start of the daemon: what was
// being sent may have arrived, and open work waits for the owner.
func (e *Engine) recover(en *entry, p *Project) error {
	changed, unsureWake := false, false
	for _, d := range slices.Clone(p.Deliveries) {
		if d.State == DeliverySending {
			changed = true
			unsureWake = unsureWake || d.Wake
			p.settle(d.N, DeliveryUnsure, e.now())
			if r := p.run(d.To); r != nil && r.Briefed == "" {
				p.briefed(r, e.now())
			}
		}
	}
	if p.notStarted() && p.Hold != "" { // the owner stopped a start that the end of the daemon undid
		p.Hold, p.HoldSince, p.Stop, changed = "", nil, nil, true
	}
	work := false
	for i := range p.Runs {
		r := &p.Runs[i]
		if r.Role == RoleThread && r.Phase == PhaseStarting && r.Pane == "" {
			changed = true
			if p.neverBegan(r, "Sheepdog stopped while it was starting.", e.now()) != ByOwner {
				work = true
			} // else its row can be started again, and nothing is open
		}
		changed = e.recoverSaid(p, r) || changed
		if isOpen(r.Phase) && !p.notStarted() {
			work = true
		}
	}
	work = work || len(p.Queue) > 0
	// The lead's last turn may have been that of a wake whose end nobody was told of.
	for _, d := range p.Deliveries {
		if r := p.run(d.To); r != nil && r.Role == RoleLead {
			en.wake = d.Wake && d.State == DeliverySent && !p.wrote().After(d.At)
		}
	}
	if p.Stop != nil && p.Stop.Done < p.Stop.Of { // nobody goes on with it
		p.Stop.Done, changed = p.Stop.Of, true
	}
	switch {
	case p.Archived || p.Hold == HoldStopped:
	case work && p.Hold != HoldRestart:
		p.hold(HoldRestart, "Waiting since a restart.", e.now())
		changed = true
	case unsureWake && p.Hold == "":
		en.late = append(en.late, p.notice(sayUnsure, p.hold(HoldUnsure, sayUnsure, e.now())))
		changed = true
	}
	if !changed {
		return errSame
	}
	return nil
}

// tidy keeps the lists within their limits, and none of them null.
func (p *Project) tidy(now time.Time) {
	if n := len(p.Words); n > MaxWords { // the first is the goal
		p.Words = append(p.Words[:1:1], p.Words[n-MaxWords+1:]...)
	}
	for i := 0; len(p.Runs) > MaxRuns && i < len(p.Runs); {
		r := p.Runs[i]
		waits := slices.ContainsFunc(p.Queue, func(it Item) bool { return it.From == r.ID || it.To == r.ID })
		if r.Role == RoleThread && r.Phase == PhaseClosed && !waits {
			p.Runs = slices.Delete(p.Runs, i, i+1)
			continue
		}
		i++
	}
	closed := 0
	for i := len(p.Decisions) - 1; i >= 0; i-- {
		if p.Decisions[i].Closed {
			if closed++; closed > closedDecisions {
				p.Decisions = slices.Delete(p.Decisions, i, i+1)
			}
		}
	}
	for i := 0; len(p.Deliveries) > MaxDeliveries && i < len(p.Deliveries); {
		if p.Deliveries[i].State != DeliverySending {
			p.Deliveries = slices.Delete(p.Deliveries, i, i+1)
			continue
		}
		i++
	}
	if len(p.Cards) > MaxCards {
		p.Cards = last(p.Cards, MaxCards)
	}
	p.Events = last(p.Events, MaxEvents)
	p.Replies = last(p.Replies, MaxReplies)
	p.Starts = since(p.Starts, now, 24*time.Hour)
	p.Tells = since(p.Tells, now, time.Hour)
	p.Wakes = since(p.Wakes, now, time.Hour)
	p.Words, p.Runs, p.Notes, p.Decisions = list(p.Words), list(p.Runs), list(p.Notes), list(p.Decisions)
	p.Queue, p.Deliveries, p.Events, p.Replies = list(p.Queue), list(p.Deliveries), list(p.Events), list(p.Replies)
}

func list[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func last[T any](s []T, most int) []T { return s[max(0, len(s)-most):] }

// since are the times of the last d.
func since(at []time.Time, now time.Time, d time.Duration) []time.Time {
	out := []time.Time{}
	for _, t := range at {
		if now.Sub(t) < d {
			out = append(out, t)
		}
	}
	return out
}

func (p *Project) run(id string) *Run {
	for i := range p.Runs {
		if p.Runs[i].ID == id {
			return &p.Runs[i]
		}
	}
	return nil
}

// lead is the present lead. A fresh one is it as soon as it has a terminal:
// its first question is the owner's to see.
func (p *Project) lead() *Run {
	var out *Run
	for i := range p.Runs {
		r := &p.Runs[i]
		if r.Role == RoleLead && r.Ended == nil && (out == nil || r.Pane != "") {
			out = r
		}
	}
	return out
}

// notStarted: the owner has said nothing yet. The lead is in the record, without
// a terminal.
func (p *Project) notStarted() bool { return len(p.Words) == 0 && p.Goal == "" }

func leadNumber(run string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(run, "l"))
	return n
}

func isOpen(phase string) bool {
	return phase == PhaseStarting || phase == PhaseOpening || phase == PhaseWorking || phase == PhaseAsked || phase == PhaseBlocked
}

// takesPlace: r counts against the limits. A thread that will work again as
// soon as its message arrives counts too.
func (p *Project) takesPlace(r *Run) bool {
	return r.Role == RoleThread && (isOpen(r.Phase) || r.Phase != PhaseClosed &&
		slices.ContainsFunc(p.Queue, func(it Item) bool { return it.To == r.ID && it.Kind == ItemTell }))
}

func (p *Project) openThreads() int {
	n := 0
	for i := range p.Runs {
		if p.takesPlace(&p.Runs[i]) {
			n++
		}
	}
	return n
}

func (p *Project) event(kind, run, say string, at time.Time) int64 {
	p.Last.Event++
	p.Events = append(p.Events, Event{N: p.Last.Event, At: at, Kind: kind, Run: run, Say: say})
	return p.Last.Event
}

func (p *Project) hold(hold, say string, at time.Time) int64 {
	p.Hold, p.HoldSince, p.HoldUntil = hold, &at, nil
	return p.event(EventHold, "", say, at)
}

// lastHold is the newest event of a hold, empty when there is none.
func (p *Project) lastHold() Event {
	for i := len(p.Events) - 1; i >= 0; i-- {
		if p.Events[i].Kind == EventHold {
			return p.Events[i]
		}
	}
	return Event{}
}

// asked is the newest question of a thread to the lead, 0 for none.
func (p *Project) asked(run string) int64 {
	for i := len(p.Events) - 1; i >= 0; i-- {
		if ev := p.Events[i]; ev.Kind == EventAsked && ev.Run == run {
			return ev.N
		}
	}
	return 0
}

// toldQuota: the owner knows that this run stopped for the quota, and it got
// nothing since.
func (p *Project) toldQuota(run string) bool {
	var told, sent time.Time
	for _, ev := range p.Events {
		if ev.Kind == EventHold && ev.Run == run {
			told = ev.At
		}
	}
	for _, d := range p.Deliveries {
		if d.To == run {
			sent = d.At
		}
	}
	return !told.IsZero() && !told.Before(sent)
}

// queue adds an item. A report takes the place of an older one of the same
// thread and kind that has not gone, and keeps its time, so that a thread that
// reports often cannot keep the lead from being woken. Words to a thread are
// all kept.
func (p *Project) queue(to, kind, from, text string, at time.Time) {
	p.Last.Item++
	it := Item{N: p.Last.Item, To: to, Kind: kind, From: from, At: at, Text: text}
	if kind != ItemTell {
		if i := slices.IndexFunc(p.Queue, func(o Item) bool {
			return o.Sent == 0 && o.Kind == kind && o.From == from && (from != "" || o.To == to)
		}); i >= 0 {
			it.At = p.Queue[i].At
			p.Queue = slices.Delete(p.Queue, i, i+1)
		}
	}
	p.Queue = append(p.Queue, it)
}

// drop takes items to a run back that have not gone.
func (p *Project) drop(to string, kinds ...string) {
	p.Queue = slices.DeleteFunc(p.Queue, func(it Item) bool {
		return it.To == to && it.Sent == 0 && slices.Contains(kinds, it.Kind)
	})
}

// reports are the items that wait for the lead, whichever lead it was.
func (p *Project) reports() []Item {
	var out []Item
	for _, it := range p.Queue {
		if r := p.run(it.To); r != nil && r.Role == RoleLead {
			out = append(out, it)
		}
	}
	return out
}

func (p *Project) delivery(n int64) *Delivery {
	for i := range p.Deliveries {
		if p.Deliveries[i].N == n {
			return &p.Deliveries[i]
		}
	}
	return nil
}

// settle ends a delivery. state "" says that nothing was typed: its items wait
// again. Otherwise they are gone, also when nobody knows whether they arrived.
func (p *Project) settle(n int64, state string, now time.Time) {
	d := p.delivery(n)
	if d == nil {
		return
	}
	if state == "" {
		for i := range p.Queue {
			if p.Queue[i].Sent == n {
				p.Queue[i].Sent = 0
			}
		}
		p.Deliveries = slices.DeleteFunc(p.Deliveries, func(d Delivery) bool { return d.N == n })
		return
	}
	d.State = state
	p.settleSaid(d, now)
	p.Queue = slices.DeleteFunc(p.Queue, func(it Item) bool { return it.Sent == n })
	if d.Wake {
		p.Wakes = append(p.Wakes, now)
		p.WakesAlone++
	}
}

// unsure are the deliveries to a run since the last that surely arrived.
func (p *Project) unsure(run string) []int64 {
	var out []int64
	for _, d := range p.Deliveries {
		if d.To != run {
			continue
		}
		switch d.State {
		case DeliverySent:
			out = nil
		case DeliveryUnsure:
			out = append(out, d.N)
		}
	}
	return out
}

// briefedUnknown is Run.Briefed while the session that has the text has no id
// yet.
const briefedUnknown = "?"

// inSession notes which session the run is in now.
func (r *Run) inSession(id string) {
	if r.Role == RoleLead && r.Session != "" && r.Phase != PhaseStarting {
		// Back in an earlier one it is not earlier any more.
		r.Earlier = append(slices.DeleteFunc(r.Earlier, func(s string) bool { return s == id }), r.Session)
	}
	r.Session = id
	if r.Briefed == briefedUnknown {
		r.Briefed = id
	}
}

func (r *Run) needsBrief() bool {
	return r.Briefed == "" || r.Briefed != briefedUnknown && r.Session != r.Briefed
}

// briefed notes that r has its first text. A lead is ready with it, takes what
// waits for the lead before it, and ends that one. It returns the runs it ended.
func (p *Project) briefed(r *Run, now time.Time) []Run {
	r.Briefed = r.Session
	if r.Briefed == "" {
		r.Briefed = briefedUnknown
	}
	if r.Role != RoleLead || r.Phase != PhaseStarting {
		return nil
	}
	r.Phase = PhaseReady
	var ended []Run
	for i := range p.Runs {
		o := &p.Runs[i]
		if o.Role == RoleLead && o.ID != r.ID && o.Ended == nil {
			ended = append(ended, *o)
			o.Phase, o.Ended = PhaseClosed, &now
		}
	}
	for i := range p.Queue {
		if to := p.run(p.Queue[i].To); to != nil && to.Role == RoleLead {
			p.Queue[i].To = r.ID
		}
	}
	if len(ended) > 0 {
		p.event(EventLead, r.ID, "New lead from here.", now)
	}
	return ended
}

// said keeps words of the owner.
func (p *Project) said(w HeldWords) int64 {
	p.Last.Words++
	p.Words = append(p.Words, Message{N: p.Last.Words, At: w.At, Text: w.Text, Heard: w.Heard})
	return p.Last.Words
}

// heardOut is what follows when words of the owner surely went: what waited for
// them goes on, but not what they stopped.
func (p *Project) heardOut(en *entry, w HeldWords, now, clock time.Time) {
	if p.Hold != "" && p.Hold != HoldStopped {
		p.Hold, p.HoldSince = "", nil
	}
	p.WakesAlone, en.lifted = 0, clock
	for i := range p.Decisions {
		if d := &p.Decisions[i]; w.Decision != 0 && d.N == w.Decision && !d.Closed {
			d.Answer, d.Closed = w.Answer, true
			p.decided(w.Decision, w.Say, w.Device, now)
		}
	}
}

func (p *Project) decided(decision int64, say, device string, now time.Time) {
	p.event(EventDecided, "", say, now)
	ev := &p.Events[len(p.Events)-1]
	ev.Decision, ev.Device = decision, device
}

// settleHeld looks what became of the owner's words in the lead's held message.
func (p *Project) settleHeld(en *entry, lead seen, gone bool, now, clock time.Time) (changed bool) {
	left := []HeldWords{}
	for _, w := range p.Held {
		switch {
		case lead.HeldSent == w.ID:
			p.closeCard(now) // of the turn before, whose end nobody saw
			p.said(w)
			p.heardOut(en, w, now, clock)
			en.wake = false // this turn is the owner's, and its end is told as theirs
			en.answers, en.by, en.turn = w.Card, 0, clock
		case lead.ok && lead.Held == w.ID, !lead.ok && !gone:
			left = append(left, w)
		} // else the owner took it back or changed it, or it left with the lead
	}
	if len(left) == len(p.Held) {
		return false
	}
	p.Held = left
	return true
}

// answerOf is an answer that waits in the lead's held message.
func (p *Project) answerOf(decision int64) string {
	for _, w := range p.Held {
		if w.Decision == decision {
			return w.Answer
		}
	}
	return ""
}

// fail ends a thread that cannot go on, and tells the lead.
func (p *Project) fail(r *Run, why string, now time.Time) {
	r.Phase, r.Why = PhaseFailed, why
	p.drop(r.ID, ItemTell, ItemRemind)
	p.event(EventFailed, r.ID, r.Title+" failed: "+why, now)
	p.queue(p.lead().ID, ItemFailed, r.ID, threadName(r)+" failed: "+why, now)
}

// endedBy is Run.EndedBy for an Event.By.
func endedBy(r *Run, by string) string {
	switch by {
	case ByOwner:
		return ByOwner
	case "", r.ID:
		return ""
	}
	return ByLead
}

// stopped and closed: by is Event.By.
func (p *Project) stopped(r *Run, by string, now time.Time) {
	r.Phase, r.Why, r.EndedBy = PhaseStopped, "", endedBy(r, by)
	p.drop(r.ID, ItemRemind)
	p.event(EventStopped, r.ID, r.Title+" was stopped.", now)
	p.Events[len(p.Events)-1].By = by
}

func (p *Project) closed(r *Run, by string, now time.Time) {
	r.Phase, r.Ended, r.EndedBy = PhaseClosed, &now, endedBy(r, by)
	p.drop(r.ID, ItemTell, ItemRemind)
	p.event(EventClosed, r.ID, r.Title+" was closed.", now)
	p.Events[len(p.Events)-1].By = by
}

// random is n letters nobody can guess.
func random(n int) string {
	out := make([]byte, 0, n)
	for b := make([]byte, 1); len(out) < n; {
		_, _ = rand.Read(b) // it never fails
		if int(b[0]) < 256/len(idLetters)*len(idLetters) {
			out = append(out, idLetters[int(b[0])%len(idLetters)])
		}
	}
	return string(out)
}

func newKey(project, run string) string { return project + "." + run + "." + random(keyLength) }

// byKey finds the run of a key that may still act.
func (e *Engine) byKey(key string) (project string, run Run, ok bool) {
	parts := strings.Split(key, ".")
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(parts) != 3 || e.all[parts[0]] == nil || e.all[parts[0]].p == nil {
		return "", Run{}, false
	}
	p := e.all[parts[0]].p
	r := p.run(parts[1])
	if r == nil || !p.holds(r, key) {
		return "", Run{}, false
	}
	return p.ID, *r, true
}

// holds says whether key is r's and r may act.
func (p *Project) holds(r *Run, key string) bool {
	same := subtle.ConstantTimeCompare([]byte(r.Key), []byte(key)) == 1
	return same && r.Key != "" && !p.Archived && r.Ended == nil && r.Phase != PhaseClosed
}
