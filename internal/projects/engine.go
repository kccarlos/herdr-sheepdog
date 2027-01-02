package projects

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

const (
	logSource = "projects"
	// goneWait is how long an agent is not seen before it has ended: one look
	// that finds nothing is no proof.
	goneWait = 30 * time.Second
	// launchWait is how long an agent may take to show up in its terminal.
	launchWait = time.Minute
	// settleWait is how long an agent may seem at rest after it got a text.
	settleWait = 10 * time.Second
	// stopSeen is how late an agent may end after a stop that nobody saw it obey.
	stopSeen = time.Minute
	// gateWait bounds the wait for a delivery that is on its way.
	gateWait = 15 * time.Second
	// endWait bounds, twice, the wait for open work when the daemon ends: first
	// what runs may finish, since a text that is cut off is unsure, then it is
	// cut off. Together it is below the daemon's own 5 seconds.
	endWait = 2 * time.Second
)

// Options are what an Engine is made of.
type Options struct {
	Dir  string // <data_dir>/projects
	Bin  string // the absolute path of sheepdog, which the agents run
	Host Host
	// Blocked refuses a folder where a factory project runs
	// (factory.Engine.PlanBlocked); nil: none does.
	Blocked func(folder string) error
	// Device is the name of a paired device, "" when it has none; nil: no names.
	Device func(id string) string
	Log    logging.Logger
	Now    func() time.Time
	// Zone is the time zone of the times in a text; nil: this computer's.
	Zone *time.Location
}

// Engine is the one writer of the records. It implements API.
type Engine struct {
	dir, bin string
	host     Host
	blocked  func(string) error
	device   func(string) string
	log      logging.Logger
	clock    func() time.Time
	zone     *time.Location
	gateWait time.Duration // tests shorten it

	poke chan struct{}
	tags atomic.Pointer[map[string]Tag]

	ctx context.Context // of the work in the background
	end context.CancelFunc
	wg  sync.WaitGroup

	// mu guards what is below. It is never held during a call to host.
	mu    sync.Mutex
	all   map[string]*entry
	usage map[string]usageSeen
	// places are the looks at the folders of threads that ended, by project/run.
	places map[string]*placeSeen
	mail   map[string]bool // mailboxes that are being read
}

type usageSeen struct {
	at      time.Time
	windows []cli.UsageWindow
}

var _ API = (*Engine)(nil)

// New reads the records. Work that was open is held until the owner goes on.
func New(o Options) (*Engine, error) {
	e := &Engine{
		dir: o.Dir, bin: o.Bin, host: o.Host, blocked: o.Blocked, device: o.Device, log: o.Log, clock: o.Now, zone: o.Zone,
		poke: make(chan struct{}, 1), all: map[string]*entry{}, usage: map[string]usageSeen{}, places: map[string]*placeSeen{}, gateWait: gateWait, mail: map[string]bool{},
	}
	if e.blocked == nil {
		e.blocked = func(string) error { return nil }
	}
	if e.device == nil {
		e.device = func(string) string { return "" }
	}
	if e.log == nil {
		e.log = logging.NopLogger{}
	}
	if e.clock == nil {
		e.clock = time.Now
	}
	if e.zone == nil {
		e.zone = time.Local
	}
	e.tags.Store(&map[string]Tag{})
	e.ctx, e.end = context.WithCancel(context.Background())
	return e, e.load()
}

// now is the time of a record.
func (e *Engine) now() time.Time { return e.clock().UTC().Truncate(time.Second) }

// Run is the loop, until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	tick, look := time.NewTicker(Tick), time.NewTicker(MailLook)
	defer tick.Stop()
	defer look.Stop()
	e.step()
	for {
		select {
		case <-ctx.Done():
			done := make(chan struct{})
			go func() { e.wg.Wait(); close(done) }()
			for range 2 {
				select {
				case <-done:
				case <-time.After(endWait):
				}
				e.end()
			}
			return
		case <-tick.C:
			e.step()
		case <-e.poke:
			e.step()
		case <-look.C:
			e.readMail()
		}
	}
}

// spawn does work that nobody waits for.
func (e *Engine) spawn(fn func(ctx context.Context)) {
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		fn(e.ctx)
	}()
}

// step looks at every project, each on its own, so that a slow terminal holds
// up no other project.
func (e *Engine) step() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, en := range e.all {
		if en.p == nil || en.p.Archived {
			continue
		}
		if en.working {
			en.again = true
			continue
		}
		en.working = true
		e.spawn(func(ctx context.Context) {
			for {
				e.work(ctx, id)
				e.mu.Lock()
				again := en.again && ctx.Err() == nil
				en.again, en.working = false, again
				e.mu.Unlock()
				if !again {
					return
				}
			}
		})
	}
}

func (e *Engine) work(ctx context.Context, id string) {
	p, err := e.get(id)
	if err != nil || p.Archived {
		return
	}
	e.mu.Lock()
	looks := e.all[id].looks
	e.mu.Unlock()
	at := e.look(p)
	e.observe(id, at, looks)
	e.sendAll(ctx, id, at)
	e.finished(id, at)
	e.note(id, at)
}

// wake makes the loop look now.
func (e *Engine) wake() {
	select {
	case e.poke <- struct{}{}:
	default:
	}
}

// Poke implements Observer.
func (e *Engine) Poke(pane string) {
	if _, ok := e.RoleOf(pane); ok {
		e.wake()
	}
}

// RoleOf implements Observer.
func (e *Engine) RoleOf(pane string) (Tag, bool) {
	t, ok := (*e.tags.Load())[pane]
	return t, ok
}

// seen is the live row of a run's agent; ok is false when it is not there, or
// another program is.
type seen struct {
	AgentNow
	ok    bool
	other bool // somebody else's agent is there
}

// rests: no turn, and nothing on the screen that waits for a person.
func (s seen) rests() bool {
	return s.ok && s.Question == "" && (s.State == herdr.StateIdle || s.State == herdr.StateDone)
}

func (e *Engine) agent(r *Run) seen {
	if r.Pane == "" || r.Phase == PhaseClosed {
		return seen{}
	}
	now, there := e.host.Agent(r.Pane)
	ok := there && now.Kind == r.Kind && (r.FirstSeen.IsZero() || now.FirstSeen.Equal(r.FirstSeen))
	return seen{now, ok, there && !ok}
}

// opened puts a run into its new terminal. The agent there now is the run's
// own; a later one in that terminal is not.
func (e *Engine) opened(en *entry, r *Run, got Started, first time.Time) {
	r.Pane, r.Cwd, r.FirstSeen = got.Pane, got.Cwd, first
	l := en.live(r.ID)
	l.launched, l.seen, l.foreign, l.gone = e.clock(), false, false, time.Time{}
}

// firstSeen is when the agent that was just started appeared, zero while it
// does not show yet: then the first look finds out.
func (e *Engine) firstSeen(pane, kind string) time.Time {
	if now, ok := e.host.Agent(pane); ok && now.Kind == kind {
		return now.FirstSeen
	}
	return time.Time{}
}

func (e *Engine) look(p *Project) map[string]seen {
	out := map[string]seen{}
	for i := range p.Runs {
		out[p.Runs[i].ID] = e.agent(&p.Runs[i])
	}
	return out
}

// over: the turn that began with the last delivery has ended.
func (l *live) over(s seen) bool { return s.rests() && s.Since.After(l.sent) }

// over: the lead's turn has ended, and it is not one that herdr does not tell
// of yet.
func (en *entry) over(l *live, s seen, now time.Time) bool {
	return l.over(s) && (s.Since.After(en.turn) || now.Sub(en.turn) >= settleWait)
}

// ended: the agent was not seen for so long that it is gone.
func (l *live) ended(s seen, now time.Time) bool {
	if s.ok {
		l.seen, l.gone = true, time.Time{}
		return false
	}
	if l.gone.IsZero() {
		l.gone = now
	}
	if !l.seen { // since the daemon started: herdr may still be connecting
		return now.Sub(l.gone) >= RestWait
	}
	return now.Sub(l.gone) >= goneWait
}

// observe takes what the agents did into the record (design 7.1).
func (e *Engine) observe(id string, at map[string]seen, looks int) {
	var ended []string
	undone := map[string]*Run{} // threads whose words did not go
	e.mu.Lock()
	var tell []Notice
	if en := e.all[id]; en != nil {
		tell, en.late = en.late, nil
	}
	e.mu.Unlock()
	_ = e.change(id, 0, func(en *entry, p *Project) error {
		changed, over := false, false // over: the lead's turn
		now := e.clock()
		for i := range p.Runs {
			r := &p.Runs[i]
			s, looked := at[r.ID]
			if !looked || r.Phase == PhaseClosed {
				continue
			}
			l := en.live(r.ID)
			if l.foreign != s.other { // the tags change with it
				l.foreign, changed = s.other, true
			}
			if s.ok && r.FirstSeen.IsZero() && !s.FirstSeen.IsZero() {
				r.FirstSeen, changed = s.FirstSeen, true
			}
			if s.ok && s.Session != "" && s.Session != r.Session {
				r.inSession(s.Session)
				changed = true
			}
			if s.ok {
				l.seen = true
				l.moved = l.moved || !s.rests()
			}
			quota := ""
			if s.rests() && s.Stop != nil && s.Stop.Kind == workerlog.StopQuota && l.over(s) && s.Since.After(en.lifted) &&
				(l.moved || !p.toldQuota(r.ID)) {
				quota = r.Title
				if r.Role == RoleLead {
					quota = "The lead"
				}
			}
			if r.Phase == PhaseOpening {
				if code, why := l.opening(p, r, s, now); why != "" {
					undone[r.ID], changed = p.unopen(r, code, why), true
				}
			} else if r.Role == RoleThread {
				was := r.Phase
				if e.observeThread(p, r, l, s, now) {
					changed = true
				}
				if was != PhaseClosed && r.Phase == PhaseClosed {
					ended = append(ended, r.ID)
				}
			} else if r.Phase == PhaseStarting && p.hasOlderLead(r) && r.Pane != "" && !l.launching(now) && l.ended(s, now) {
				// The fresh lead is gone before it took over: the old one stays.
				done := e.now()
				r.Phase, r.Ended = PhaseClosed, &done
				ended = append(ended, r.ID)
				changed = true
			}
			if r.Role == RoleLead && p.Stop.misses(r.ID) && l.over(s) {
				p.Stop.seenToEnd(r.ID)
				changed = true
			}
			if r.Role == RoleLead && r.ID == p.lead().ID && !p.typing(r.ID) &&
				(en.over(l, s, now) || !s.ok && !l.launching(now) && l.ended(s, now)) {
				over = true
			}
			// The supervisor leaves it to this hold to tell the owner, so it also
			// takes the place of a hold that goes the same way.
			if quota != "" && p.Hold != HoldStopped && p.Hold != HoldQuota {
				say := quota + " is at its usage limit"
				if until := flow.CapRunes(flow.CleanText(s.Stop.ResetsAt), 40); until != "" {
					say += " until " + until
				}
				n := p.hold(HoldQuota, say+".", e.now())
				p.Events[len(p.Events)-1].Run = r.ID
				p.HoldUntil = e.resets(s)
				l.moved = false
				tell = append(tell, p.notice(say+".", n))
				changed = true
			}
		}
		if lead := p.lead(); en.looks == looks && len(p.Held) > 0 {
			s, l := at[lead.ID], en.live(lead.ID)
			if p.settleHeld(en, s, !l.launching(now) && l.ended(s, now), e.now(), now) {
				changed, over = true, over && en.turn != now // those words began another turn
			}
		}
		if over {
			en.answers = 0
		}
		if c := p.openCard(); c != nil && (over || c.Lead != p.lead().ID) {
			p.closeCard(e.now())
			changed = true
		}
		if p.Hold == HoldQuota && p.HoldUntil != nil && !now.Before(*p.HoldUntil) && p.lastHold().Run != "" {
			// The event names no agent, so that this is said once.
			n := p.event(EventHold, "", "The limit is over. You can let the project go on.", e.now())
			tell = append(tell, Notice{Project: p.ID, Name: p.Name, Pane: p.lead().Pane, Text: p.Name + " can go on.", Event: n})
			changed = true
		}
		if p.noteReady(en, at) {
			changed = true
		}
		if !changed {
			return errSame
		}
		return nil
	})
	for _, run := range ended {
		e.removeMail(id, run)
	}
	for run, left := range undone {
		e.undoLater(id, run, left)
	}
	e.notify(tell...)
}

// opening looks whether the agent of a thread that is being opened can still get
// the owner's words, and why not.
func (l *live) opening(p *Project, r *Run, s seen, now time.Time) (code, why string) {
	if r.Pane == "" {
		return "", "" // Reopen still runs, and says itself how it went
	}
	if !l.looked.IsZero() && threadsMayGo(p.Hold) && s.Question == "" {
		l.waited += now.Sub(l.looked)
	}
	l.looked = now
	switch {
	case !l.launching(now) && l.ended(s, now) && (l.seen || l.launched.IsZero()):
		return CodeStartFailed, "Its agent ended before it got your message."
	case l.waited >= BriefWait:
		return CodeStartFailed, "It was not ready in ten minutes."
	}
	return "", ""
}

func (l *live) launching(now time.Time) bool {
	return !l.seen && !l.launched.IsZero() && now.Sub(l.launched) < launchWait
}

func (p *Project) hasOlderLead(r *Run) bool {
	for _, o := range p.Runs {
		if o.Role == RoleLead && o.ID != r.ID && o.Ended == nil {
			return true
		}
	}
	return false
}

// threadsMayGo: a hold that says "do not go on by yourself" also keeps texts
// from the threads, so that none begins another turn.
func threadsMayGo(hold string) bool { return hold == "" || hold == HoldUnsure }

func (e *Engine) observeThread(p *Project, r *Run, l *live, s seen, now time.Time) (changed bool) {
	ended := r.Pane != "" && !l.launching(now) && l.ended(s, now)
	switch r.Phase {
	case PhaseStarting:
		if !l.looked.IsZero() && threadsMayGo(p.Hold) && s.Question == "" {
			l.waited += now.Sub(l.looked)
		}
		l.looked = now
		switch {
		case ended && l.seen:
			p.neverBegan(r, "Its agent ended before it got its task.", e.now())
		case r.Pane != "" && l.waited >= BriefWait:
			p.fail(r, "It was not ready for its task in ten minutes.", e.now())
		default:
			return false
		}
		return true
	case PhaseWorking, PhaseAsked, PhaseBlocked:
		if ended {
			p.fail(r, "Its agent ended.", e.now())
			return true
		}
		if r.Phase != PhaseWorking || !s.rests() {
			return false
		}
		if l.over(s) {
			if p.Hold == HoldStopped {
				p.stopped(r, cmp.Or(l.stopper(e.now()), ByOwner), e.now())
				p.Stop.seenToEnd(r.ID)
				return true
			}
			if s.Stop != nil {
				if s.Stop.Kind == workerlog.StopAborted { // somebody stopped it in its terminal
					p.stopped(r, l.stopper(e.now()), e.now())
				} else {
					p.fail(r, "It "+strings.TrimSuffix(flow.CleanErr(s.Stop.Summary()), ".")+".", e.now())
				}
				return true
			}
		}
		from := s.Since
		if l.sent.After(from) {
			from = l.sent
		}
		if p.Hold != "" || s.Held != "" || now.Sub(from) < RestWait || p.waits(r.ID) {
			return false
		}
		if !r.Nudged {
			p.queue(r.ID, ItemRemind, "", "", e.now())
			return true
		}
		r.Phase = PhaseSilent
		p.event(EventSilent, r.ID, r.Title+" ended its turn without a result.", e.now())
		p.queue(p.lead().ID, ItemSilent, r.ID, threadName(r)+" ended its turn twice without a report. Look at what it did, then tell it what is missing or close it.", e.now())
		return true
	case PhaseReturned, PhaseSilent, PhaseStopped:
		if ended {
			p.closed(r, r.ID, e.now())
			return true
		}
	}
	return false
}

// waits: a text for this run is on its way.
func (p *Project) waits(run string) bool {
	for _, it := range p.Queue {
		if it.To == run {
			return true
		}
	}
	return false
}

// misses: Stop all did not see this run's turn end.
func (s *StopResult) misses(run string) bool {
	return s != nil && slices.ContainsFunc(s.NotStopped, func(n NotStopped) bool { return n.Run == run })
}

// seenToEnd moves a run that ended its turn later than Stop all.
func (s *StopResult) seenToEnd(run string) {
	if !s.misses(run) {
		return
	}
	left := []NotStopped{}
	for _, n := range s.NotStopped {
		if n.Run == run {
			s.Stopped = append(s.Stopped, run)
			continue
		}
		left = append(left, n)
	}
	s.NotStopped = left
}

// finished says once that everything is done: the lead ended the turn of a
// wake and no thread is open (design 7.6). It is in the record before it is
// told, so that a restart does not repeat it.
func (e *Engine) finished(id string, at map[string]seen) {
	e.mu.Lock()
	en := e.all[id]
	if en == nil || en.p == nil {
		e.mu.Unlock()
		return
	}
	lead := en.p.lead().ID
	s := at[lead]
	// The owner's held message goes now, and its turn is the one to tell of.
	over := en.wake && en.live(lead).over(s) && (s.Held == "" || s.HeldStays)
	if over {
		en.wake = false
	}
	e.mu.Unlock()
	if !over {
		return
	}
	var tell []Notice
	err := e.change(id, must|quiet, func(_ *entry, p *Project) error {
		if p.Hold != "" || p.openThreads() > 0 || len(p.reports()) > 0 {
			return errSame
		}
		text, n := p.outcome(p.Told)
		if text == "" {
			return errSame
		}
		p.Told = n
		tell = append(tell, Notice{Project: p.ID, Name: p.Name, Pane: p.lead().Pane, Text: p.Name + " " + text, Event: n})
		return nil
	})
	if err == nil {
		e.notify(tell...)
	}
}

// outcome is what to say of the threads that ended after an event, "" when
// none did.
func (p *Project) outcome(after int64) (string, int64) {
	how, n, left := map[string]string{}, int64(0), 0
	for _, ev := range p.Events {
		switch ev.Kind {
		case EventReturned, EventFailed, EventSilent:
			if ev.N > after {
				how[ev.Run], n = ev.Kind, ev.N
			}
		}
	}
	if len(how) == 0 {
		return "", 0
	}
	unfinished := 0
	for run, kind := range how {
		if kind != EventReturned {
			unfinished++
		} else if r := p.run(run); r != nil && r.Result != nil {
			left += len(r.Result.NotDone)
		}
	}
	text := "is ready."
	if left == 1 {
		text += " 1 thing was left out."
	} else if left > 1 {
		text += " " + word(left) + " things were left out."
	}
	if unfinished > 0 {
		text += " " + count(unfinished, "thread", "threads") + " did not finish."
	}
	return text, n
}

// notice is something the owner has to act on.
func (p *Project) notice(text string, event int64) Notice {
	return Notice{Project: p.ID, Name: p.Name, Pane: p.lead().Pane, Text: p.Name + ": " + text, Event: event, NeedsYou: true}
}

func (e *Engine) notify(all ...Notice) {
	for _, n := range all {
		e.spawn(func(ctx context.Context) { e.host.Notify(ctx, n) })
	}
}

// note says in the event log that a run looks different to a client.
func (e *Engine) note(id string, at map[string]seen) {
	p, err := e.get(id)
	if err != nil {
		return
	}
	v := e.view(id, p, at)
	sig := []any{v.Head}
	for _, r := range v.Runs {
		sig = append(sig, r.Status, r.QuestionID)
		if r.Say != nil { // so does whether a thread that ended may work again
			sig = append(sig, r.Say.Blocked)
		}
	}
	if n := len(v.Suggestions); n > 0 { // what may start changes with other projects, the quota and the time
		c := v.Suggestions[n-1]
		sig = append(sig, c.Old, c.Room, c.Blocked)
		for _, it := range c.Items {
			sig = append(sig, it.Blocked)
		}
	}
	b, _ := json.Marshal(sig)
	e.mu.Lock()
	en := e.all[id]
	if en == nil {
		e.mu.Unlock()
		return
	}
	moved := en.sig != "" && en.sig != string(b)
	en.sig = string(b)
	e.mu.Unlock()
	if moved {
		e.changed(id)
	}
}

func (e *Engine) liveLocked(id, run string) *live {
	if en := e.all[id]; en != nil {
		return en.live(run)
	}
	return newEntry(nil).live(run)
}

// take waits for the gate of a run: a delivery, a stop and a close never
// overlap. owner: no report may go before these words.
func (e *Engine) take(ctx context.Context, id, run string, owner bool) (release func(), err error) {
	e.mu.Lock()
	l := e.liveLocked(id, run)
	if owner {
		l.owners++
	}
	e.mu.Unlock()
	if owner {
		defer func() {
			e.mu.Lock()
			l.owners--
			e.mu.Unlock()
		}()
	}
	select {
	case l.gate <- struct{}{}:
		return func() { <-l.gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (e *Engine) tryTake(id, run string) (release func(), ok bool) {
	e.mu.Lock()
	l := e.liveLocked(id, run)
	e.mu.Unlock()
	select {
	case l.gate <- struct{}{}:
		return func() { <-l.gate }, true
	default:
		return nil, false
	}
}

// launch starts the agent of a thread that is in the record already.
func (e *Engine) launch(id, run string, spec StartSpec) {
	e.spawn(func(ctx context.Context) {
		got, err := e.start(ctx, spec)
		if err != nil && ctx.Err() != nil {
			return // the daemon ends; the next one says so
		}
		first := e.firstSeen(got.Pane, spec.Kind)
		_ = e.change(id, 0, func(en *entry, p *Project) error {
			r := p.run(run)
			switch {
			case r == nil:
				return errSame
			case err == nil:
				e.opened(en, r, got, first)
			case r.Phase == PhaseStarting:
				p.neverBegan(r, sentence(err), e.now())
			default: // it was stopped meanwhile, and there is nothing to go on with
				p.closed(r, r.ID, e.now())
			}
			return nil
		})
		if err != nil {
			e.removeMail(id, run)
		}
		e.wake()
	})
}

func (e *Engine) start(ctx context.Context, spec StartSpec) (Started, error) {
	if err := e.makeMail(spec); err != nil {
		return Started{}, refuse(CodeStartFailed, "Its mailbox could not be made.", "")
	}
	return e.host.Start(ctx, spec)
}

// args are the arguments of design 8.3.
func (e *Engine) args(id, run, kind string) []string {
	if kind == KindCodex {
		return []string{"--add-dir", e.path(id, mailDir, run)}
	}
	return []string{"--allowedTools=Bash(" + quoted(e.bin) + " project:*)"}
}

func refuse(code, why, fix string) error { return &factory.Refusal{Code: code, Why: why, Fix: fix} }

func errRecord() error { return refuse(CodeRecord, "Its record could not be read.", "") }

// sentence is an error of Host for a person.
func sentence(err error) string {
	var r *factory.Refusal
	s := err.Error()
	if errors.As(err, &r) {
		s = r.Why
	}
	if s = flow.CleanErr(s); s != "" && !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}

// passed gives a refusal of Host on, and words for any other error.
func passed(err error, code, why, fix string) error {
	var r *factory.Refusal
	if errors.As(err, &r) {
		return r
	}
	return refuse(code, why, fix)
}

func isCode(err error, code string) bool {
	var r *factory.Refusal
	return errors.As(err, &r) && r.Code == code
}
