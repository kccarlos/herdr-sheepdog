package projects

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// The owner writes to a thread that ended, and it works again (design 6.6).
// The words are in the record before anything opens or is typed. From then on
// one rule holds: they wait exactly while the phase is PhaseOpening, or while
// the delivery with their number is being typed. Whoever ends one ends the
// other in the same write.

// swap exchanges what the thread was with what it is while it opens.
func (r *Run) swap() {
	o := r.Opening
	r.Phase, o.Phase = o.Phase, r.Phase
	r.Why, o.Why = o.Why, r.Why
	r.EndedBy, o.EndedBy = o.EndedBy, r.EndedBy
	r.Ended, o.Ended = o.Ended, r.Ended
	r.Nudged, o.Nudged = o.Nudged, r.Nudged
	r.Pane, o.Pane = o.Pane, r.Pane
	r.FirstSeen, o.FirstSeen = o.FirstSeen, r.FirstSeen
	r.Session, o.Session = o.Session, r.Session
}

// disk is the record as the file has it: a thread that is being opened stands
// there as it was, and Opening has the rest.
func (p *Project) disk() *Project {
	if !slices.ContainsFunc(p.Runs, func(r Run) bool { return r.Opening != nil }) {
		return p
	}
	out := *p
	out.Runs = slices.Clone(p.Runs)
	for i := range out.Runs {
		if r := &out.Runs[i]; r.Opening != nil {
			o := *r.Opening
			r.Opening = &o
			r.swap()
		}
	}
	return &out
}

// fromDisk is the other way.
func (p *Project) fromDisk() {
	for i := range p.Runs {
		r := &p.Runs[i]
		if r.Opening == nil {
			continue
		}
		if r.Opening.Phase != PhaseOpening { // not written by disk
			r.Opening = nil
			continue
		}
		r.swap()
	}
}

// waiting are the words that wait or are being typed, nil for none.
func (r *Run) waiting() *ThreadWords {
	for i := range r.Said {
		if r.Said[i].State == WordsWaits {
			return &r.Said[i]
		}
	}
	return nil
}

// wentLast are the last words that went, or may have; nil for none.
func (r *Run) wentLast() *ThreadWords {
	for i := len(r.Said) - 1; i >= 0; i-- {
		if s := r.Said[i].State; s == WordsSent || s == WordsUnsure {
			return &r.Said[i]
		}
	}
	return nil
}

// after is Result.After of a result that comes now. Words that are being typed
// count: the thread can be faster than Deliver.
func (r *Run) after() int64 {
	n := int64(0)
	for _, w := range r.Said {
		if w.State != WordsFailed && (w.State != WordsWaits || w.Delivery != 0) {
			n = w.N
		}
	}
	return n
}

// earlier: the result is from before the owner's last words that went.
func (r *Run) earlier() bool {
	w := r.wentLast()
	return r.Result != nil && w != nil && w.N > r.Result.After
}

// reports takes what the agent of r says of itself: its phase from now on. While
// r is being opened this is what it was, and the words still go.
func (r *Run) reports(phase, why string) {
	if r.Phase == PhaseOpening && r.Opening != nil {
		o := r.Opening
		// Its key is good, so its agent runs, and a thread that runs is not closed.
		o.Phase, o.Why, o.EndedBy, o.Nudged, o.Ended = phase, why, "", false, nil
		return
	}
	r.Phase, r.Why, r.EndedBy, r.Nudged = phase, why, "", false
}

// fails ends the owner's words that did not go.
func (w *ThreadWords) fails(code, why string) {
	w.State, w.Code, w.Why, w.Delivery = WordsFailed, code, why, 0
}

// unopen makes a thread that is being opened what it was, and says why its
// words did not go. Nothing was typed. It returns the agent that the message
// opened, nil for none: the caller ends it with undo, outside the mutex.
func (p *Project) unopen(r *Run, code, why string) *Run {
	if r.Phase != PhaseOpening || r.Opening == nil {
		return nil
	}
	var left *Run
	if r.Opening.Fresh && r.Pane != "" {
		own := *r
		left = &own
	}
	session := r.Session
	r.swap()
	r.Opening = nil
	if left == nil { // the same agent, which may have begun another
		r.Session = session
	}
	if w := r.waiting(); w != nil {
		w.fails(code, why)
	}
	if r.Phase == PhaseClosed || r.Phase == PhaseFailed { // nothing would take them from the queue
		p.drop(r.ID, ItemTell, ItemRemind)
	}
	return left
}

// stoppedWords: by is Run.EndedBy.
func stoppedWords(by string) string {
	switch by {
	case ByOwner:
		return "You stopped it before it got your message."
	case ByLead:
		return "The lead stopped it before it got your message."
	}
	return "It was stopped before it got your message."
}

// undo ends what a message opened that did not go: its terminal, and the
// mailbox of a thread that is closed again. The caller holds the gate of the
// run. left may be nil.
func (e *Engine) undo(ctx context.Context, id, run string, left *Run) {
	p, err := e.get(id)
	if err != nil {
		return
	}
	r := p.run(run)
	// A new message may have been faster, and the thread be open there.
	if left != nil && (r == nil || !isOpen(r.Phase) || r.Pane != left.Pane) {
		_ = e.host.Close(ctx, *left)
	}
	if r == nil || r.Phase == PhaseClosed {
		e.removeMail(id, run)
	}
}

// undoLater is undo for who does not hold the gate.
func (e *Engine) undoLater(id, run string, left *Run) {
	e.spawn(func(ctx context.Context) {
		release, err := e.take(ctx, id, run, false)
		if err != nil {
			return
		}
		defer release()
		e.undo(ctx, id, run, left)
	})
}

// settleSaid is settle for the owner's words that went with a delivery, or may
// have. They are found by its number, whatever the thread did since.
func (p *Project) settleSaid(d *Delivery, now time.Time) {
	r := p.run(d.To)
	if r == nil {
		return
	}
	for i := range r.Said {
		w := &r.Said[i]
		if w.Delivery != d.N || w.State != WordsWaits {
			continue
		}
		w.State = WordsSent
		if d.State == DeliveryUnsure {
			w.State = WordsUnsure
		}
		p.event(EventReopened, r.ID, "You wrote to "+ended(r.Title), now)
		ev := &p.Events[len(p.Events)-1]
		ev.By, ev.Device, ev.Text = ByOwner, w.Device, w.Text
	}
}

// recoverSaid is recover for a thread: the deliveries are settled already. It
// says whether something changed.
func (e *Engine) recoverSaid(p *Project, r *Run) bool {
	changed := false
	if r.Phase == PhaseOpening {
		if r.Pane != "" && r.waiting() != nil { // it stays, and the words go after Continue
			if w := r.waiting(); w.Delivery != 0 {
				w.Delivery, changed = 0, true
			}
			return changed
		}
		p.unopen(r, "", "Sheepdog stopped while it was opening.")
		changed = true
	}
	if w := r.waiting(); w != nil { // nobody would send them
		w.fails("", "Sheepdog stopped before it was sent.")
		changed = true
	}
	if changed && r.Phase == PhaseClosed {
		e.removeMail(p.ID, r.ID)
	}
	return changed
}

// mayBeWritten: r ended, so the owner can write to it here. A thread that the
// lead is writing to goes on by itself.
func (p *Project) mayBeWritten(r *Run) bool { return hasEnded(r) && !p.takesPlace(r) }

func hasEnded(r *Run) bool {
	switch r.Phase {
	case PhaseReturned, PhaseSilent, PhaseStopped, PhaseFailed, PhaseClosed:
		return r.Role == RoleThread && !r.Void
	}
	return false
}

// there: the agent of a thread that ended is still in its terminal. A closed
// one is looked at more strictly: nobody has watched its terminal since.
func (e *Engine) there(r *Run) bool {
	if r.Phase != PhaseClosed {
		return e.agent(r).ok
	}
	if r.Pane == "" || r.FirstSeen.IsZero() {
		return false
	}
	now, ok := e.host.Agent(r.Pane)
	return ok && now.Kind == r.Kind && now.FirstSeen.Equal(r.FirstSeen) && (now.Session == "" || now.Session == r.Session)
}

const (
	sayContinue = "Continue first."
	fixPlace    = "Wait for one to return, or stop one."
)

// mayReopen: may this thread work again? It is the one check of the view and of
// the message, in the owner's words, and is made before the phase changes: else
// the thread would count itself. There is no limit of the day: only the owner
// does this. The caller holds e.mu.
func (e *Engine) mayReopen(p *Project, r *Run) error {
	if !threadsMayGo(p.Hold) {
		return refuse(CodeHeld, sayContinue, "")
	}
	var files []string
	if r.Brief != nil {
		files = r.Brief.Files
	}
	err := e.room(p, r.ID, r.Write, files)
	switch code := replyOf(err).Code; {
	case err == nil:
		return nil
	case code == CodeSameFiles:
		if o, _ := p.writes(r.ID, files); o != nil {
			return refuse(code, o.Title+" works on the same files.", "Wait for it, or stop it.")
		}
		return err
	default:
		return refuse(code, replyOf(err).Why, fixPlace)
	}
}

func errNotKept() error { return refuse(CodeStartFailed, SayNotKept, fixNewThread) }

// sayView is RunView.Say without the look at the folder, which View makes.
// lead is HeadLead.State.
func (e *Engine) sayView(p *Project, r *Run, lead string) *SayView {
	if !hasEnded(r) {
		return nil
	}
	v := &SayView{}
	if p.Archived { // the page says it already
		return v
	}
	if r.Session == "" && !e.there(r) {
		v.Why = SayNotKept + " " + fixNewThread
		return v
	}
	v.Can = true
	e.mu.Lock()
	defer e.mu.Unlock()
	u := e.usage[r.Kind]
	switch {
	case lead == LeadGone:
		v.Blocked = sayLeadGone
	case lead == LeadStarting:
		v.Blocked = sayLeadStarts
	case !threadsMayGo(p.Hold):
		v.Blocked = sayContinue
	case !p.mayBeWritten(r):
		v.Blocked = "The lead is writing to it already."
	default:
		err := e.mayReopen(p, r)
		if err == nil && e.clock().Sub(u.at) < UsageKept {
			err = u.low(r.Kind, r.Model, e.clock())
		}
		if err != nil {
			v.Blocked = replyOf(err).Why
		}
	}
	return v
}

// placeSeen is the last answer of Host.Place. done is closed with it.
type placeSeen struct {
	at   time.Time
	err  error // a refusal, nil for nothing against it
	done chan struct{}
}

// place asks Host for the folder of a run, or takes the last answer. The look
// goes on when the caller does not wait for it: a folder on a network may hang,
// and nobody asks twice meanwhile.
func (e *Engine) place(id string, r Run, fresh bool) *placeSeen {
	key := id + "/" + r.ID
	e.mu.Lock()
	defer e.mu.Unlock()
	if s := e.places[key]; s != nil {
		select {
		case <-s.done:
			if !fresh && e.clock().Sub(s.at) < PlaceKept {
				return s
			}
		default:
			return s
		}
	}
	s := &placeSeen{done: make(chan struct{})}
	e.places[key] = s
	go func() { // not spawn: the daemon does not wait for it either
		err := e.host.Place(e.ctx, r)
		s.at = e.clock()
		if isCode(err, CodeFolder) {
			s.err = err
		}
		close(s.done)
	}()
	return s
}

// lookAtPlaces puts what is known of the folders into a View. All of them
// together get PlaceWait; the rest is asked again when the owner sends.
func (e *Engine) lookAtPlaces(p *Project, v *View) {
	asked := map[int]*placeSeen{}
	for i := range v.Runs {
		if s := v.Runs[i].Say; s != nil && s.Can {
			asked[i] = e.place(p.ID, *p.run(v.Runs[i].ID), false)
		}
	}
	over := time.NewTimer(PlaceWait)
	defer over.Stop()
	late := false
	for i, s := range asked {
		if !late {
			select {
			case <-s.done:
			case <-over.C:
				late = true
			}
		}
		select {
		case <-s.done:
			if s.err != nil {
				r := replyOf(s.err)
				v.Runs[i].Say = &SayView{Why: strings.TrimSpace(r.Why + " " + r.Fix)}
			}
		default: // not known
		}
	}
}

func errUnknownThread() error {
	return refuse(CodeUnknownThread, "That thread is not here any more.", "")
}

// knownWords looks for a message that came before. known: it is here, and there
// is nothing to do. One that failed may go again: nothing of it was typed.
func (r *Run) knownWords(id, text string) (known bool, err error) {
	for _, w := range r.Said {
		if w.ID != id || w.State == WordsFailed {
			continue
		}
		if w.Text != text {
			return true, errInput("This message was sent with other words.", "Send it again as a new message.")
		}
		return true, nil
	}
	return false, nil
}

func checkWords(id, text string) error {
	switch n := utf8.RuneCountInString(text); {
	case text == "":
		return errInput("A message needs words.", "Write something first.")
	case n > MaxTell:
		return errInput(fmt.Sprintf("A message has at most %d characters, this one has %d.", MaxTell, n), "Make it shorter.")
	case id == "" || len(id) > 64 || strings.ContainsFunc(id, func(c rune) bool { return c <= ' ' || c > '~' }):
		return errInput("The message has no id.", "Send it again.")
	}
	return nil
}

// sayToThread is the owner's message to a thread that ended.
func (e *Engine) sayToThread(ctx context.Context, dev, id string, a Act) error {
	if dev == "" || dev == DevVoice { // web asks for the device; nothing else may come here
		return refuse(CodeProofRequired, "Only a paired device can write to a thread.", "")
	}
	text := plain(a.Text)
	if err := checkWords(a.ID, text); err != nil {
		return err
	}
	// may says whether there is something to do, and is asked before the gate and
	// behind it: Reopen can hold the gate for a minute.
	may := func(p *Project) (*Run, bool, error) {
		if p.Archived {
			return nil, false, errArchived()
		}
		r := p.run(a.Target)
		if r == nil || r.Role != RoleThread || r.Void {
			return nil, false, errUnknownThread()
		}
		if known, err := r.knownWords(a.ID, text); known || err != nil {
			return r, false, err
		}
		if !p.mayBeWritten(r) {
			return r, false, refuse(CodeThreadOpen, r.Title+" works already.", "Write to it in its chat.")
		}
		return r, true, nil
	}
	p, err := e.get(id)
	if err != nil {
		return err
	}
	if _, goes, err := may(p); err != nil || !goes {
		return err
	}
	wait, cancel := context.WithTimeout(ctx, e.gateWait)
	release, err := e.take(wait, id, a.Target, false)
	cancel()
	if err != nil {
		return errUnreachable()
	}
	held := true
	defer func() {
		if held {
			release()
		}
	}()
	if p, err = e.get(id); err != nil {
		return err
	}
	r, goes, err := may(p)
	if err != nil || !goes {
		return err
	}
	there, err := e.canReopen(ctx, p, r)
	if err != nil {
		return err
	}

	device := flow.CapRunes(flow.CleanText(e.device(dev)), MaxName)
	var n int64
	done := false
	err = e.change(id, must, func(en *entry, p *Project) error {
		r, goes, err := may(p)
		if err != nil {
			return err
		}
		if !goes {
			done = true
			return errSame
		}
		if err := e.mayReopen(p, r); err != nil {
			return err
		}
		n = p.opens(r, ThreadWords{ID: a.ID, At: e.now(), Text: text, Device: device}, there)
		l := en.live(r.ID)
		// What was counted when it started says nothing about this time.
		l.waited, l.looked, l.gone, l.failed = 0, time.Time{}, time.Time{}, 0
		return nil
	})
	if err != nil || done {
		return err
	}
	if there {
		e.wake()
		return nil
	}
	held = false // reopen has the gate now
	e.reopen(id, a.Target, n, release)
	return nil
}

// canReopen makes the checks of a message that ask Host. there: its agent is
// still in its terminal.
func (e *Engine) canReopen(ctx context.Context, p *Project, r *Run) (there bool, err error) {
	if err := e.leadRuns(p); err != nil {
		return false, err
	}
	there = e.there(r)
	if r.Session == "" && !there {
		return false, errNotKept()
	}
	place := e.place(p.ID, *r, true)
	select {
	case <-place.done:
		if place.err != nil {
			return false, place.err
		}
	case <-time.After(FactWait): // not known, and Reopen looks again
	}
	e.mu.Lock()
	err = e.mayReopen(p, r)
	e.mu.Unlock()
	if err != nil {
		return false, err
	}
	if err := e.quota(ctx, r.Kind, r.Model); err != nil {
		return false, refuse(replyOf(err).Code, replyOf(err).Why, "")
	}
	return there, nil
}

// opens puts the words into the record and the thread into PhaseOpening. It
// returns their number.
func (p *Project) opens(r *Run, w ThreadWords, there bool) int64 {
	r.Opening = &Opening{Phase: r.Phase, Why: r.Why, EndedBy: r.EndedBy, Ended: r.Ended, Nudged: r.Nudged,
		Pane: r.Pane, FirstSeen: r.FirstSeen, Session: r.Session}
	r.Phase, r.Why, r.EndedBy, r.Ended, r.Nudged = PhaseOpening, "", "", nil, false
	if !there {
		r.Pane, r.FirstSeen = "", time.Time{}
	}
	p.Last.Said++
	w.N, w.State = p.Last.Said, WordsWaits
	r.Said = slices.DeleteFunc(r.Said, func(o ThreadWords) bool { return o.ID == w.ID }) // it failed
	r.Said = last(append(r.Said, w), MaxSaid)
	p.drop(r.ID, ItemRemind)
	p.WakesAlone = 0 // the owner is there
	return w.N
}

// reopen opens the conversation of a thread again, for the words n. It gives the
// gate back when the record has the terminal, or the terminal is closed.
func (e *Engine) reopen(id, run string, n int64, release func()) {
	e.spawn(func(ctx context.Context) {
		defer release()
		p, err := e.get(id)
		if err != nil {
			return
		}
		r := p.run(run)
		if !r.opensFor(n) { // stopped already
			e.undo(ctx, id, run, nil)
			return
		}
		to := *r
		to.Args = e.args(id, run, r.Kind)
		if r.Branch == "" {
			to.Beside = p.lead().Pane
		}
		var got Started
		if e.makeMail(StartSpec{Project: id, Run: run, Kind: r.Kind}) != nil {
			err = ErrReopen{Code: CodeStartFailed, Why: "Its mailbox could not be made."}
		} else {
			got, err = e.host.Reopen(ctx, to)
		}
		if err != nil && ctx.Err() != nil {
			return // the daemon ends; the next one says so
		}
		var first time.Time
		if err == nil {
			first = e.firstSeen(got.Pane, to.Kind)
			got.Cwd = r.Cwd // it opens nowhere else
		}
		var left *Run
		_ = e.change(id, 0, func(en *entry, p *Project) error {
			r := p.run(run)
			switch ours := r.opensFor(n); {
			case err != nil && ours:
				p.unopen(r, reopenCode(err), reopenWhy(err))
			case ours:
				e.opened(en, r, got, first)
				r.Opening.Fresh = true
			case err == nil: // it was stopped meanwhile
				own := to
				own.Pane, own.FirstSeen = got.Pane, first
				left = &own
				return errSame
			default:
				return errSame
			}
			return nil
		})
		// Before the gate is free: the next message must not meet a terminal that
		// is about to close.
		e.undo(ctx, id, run, left)
		e.wake()
	})
}

// opensFor: r still waits for a terminal, for the words n.
func (r *Run) opensFor(n int64) bool {
	if r == nil || r.Phase != PhaseOpening || r.Pane != "" {
		return false
	}
	w := r.waiting()
	return w != nil && w.N == n
}

func reopenCode(err error) string {
	var r ErrReopen
	if errors.As(err, &r) {
		return cmp.Or(r.Code, CodeStartFailed)
	}
	return CodeStartFailed
}

func reopenWhy(err error) string {
	var r ErrReopen
	if errors.As(err, &r) && r.Why != "" {
		return r.Why
	}
	return sentence(err)
}

// sayDraft is the owner's words to a thread that is being opened. Nothing else
// goes to it before.
func (e *Engine) sayDraft(_ *entry, p *Project, r *Run, n int64) (draft, error) {
	w := r.waiting()
	if !threadsMayGo(p.Hold) || r.Phase != PhaseOpening || r.Opening == nil || w == nil {
		return draft{}, errNothing
	}
	head, words := p.headLine(r, n), e.sayText(r, w.Text)
	d := draft{text: head + words, said: true}
	if r.needsBrief() { // its program began another session
		if brief := head + e.threadText(p, r) + "\n\n" + words; len(brief) <= MaxTextBytes {
			d.text, d.brief = brief, true
		} // else status has the task, and the next text says it
	}
	was := *r
	was.Steps = slices.Clone(r.Steps)
	w.Delivery = n
	// It works from now on: its own report may come before Deliver returns.
	r.Phase, r.Opening = PhaseWorking, nil
	if !slices.ContainsFunc(r.Steps, func(s Step) bool { return !s.Done }) {
		r.Steps = nil // those of the work before
	}
	d.back = func(p *Project, r *Run) *Run {
		i := slices.IndexFunc(r.Said, func(w ThreadWords) bool { return w.Delivery == n })
		if i < 0 {
			return nil
		}
		w := &r.Said[i]
		w.Delivery = 0
		if len(r.Steps) == 0 {
			r.Steps = was.Steps
		}
		by := r.EndedBy
		if r.Phase != PhaseWorking && r.Phase != PhaseStopped { // its own report came
			w.fails("", "It was not sent.")
			return nil
		}
		if p.Hold == HoldStopped { // also when its turn was not seen to end
			by = ByOwner
		}
		stopped := r.Phase == PhaseStopped || p.Hold == HoldStopped
		r.Phase, r.Why, r.EndedBy, r.Ended, r.Nudged = was.Phase, was.Why, was.EndedBy, was.Ended, was.Nudged
		r.Opening = was.Opening
		if stopped { // while this was on its way
			return p.unopen(r, "", stoppedWords(by))
		}
		return nil
	}
	return d, nil
}

func (e *Engine) sayText(r *Run, words string) string {
	return "The user says:\n" + quote(words) +
		"\nThis goes on from what you did before. Your task and its limits stay. If you do not know them any more, run: " + e.cmd(r) +
		" status. Report with: " + e.cmd(r) + ` result "…"`
}

// oneLine is the owner's words to a thread as the lead gets them.
func oneLine(words string) string {
	words = flow.CleanText(words)
	if utf8.RuneCountInString(words) > SaidNoteChars {
		words = flow.CapRunes(words, SaidNoteChars-1) + "…"
	}
	return words
}

// saidNote tells the lead in its next text what the owner wrote to threads, the
// oldest first. It is no report and wakes nobody. told keeps that it was said.
// The note has no line break at its ends.
func (p *Project) saidNote() (note string, told func(*Project)) {
	type said struct {
		r *Run
		w ThreadWords
	}
	var all []said
	for i := range p.Runs {
		r := &p.Runs[i]
		for _, w := range r.Said {
			if (w.State == WordsSent || w.State == WordsUnsure) && !w.Told {
				all = append(all, said{r, w})
			}
		}
	}
	slices.SortFunc(all, func(a, b said) int { return cmp.Compare(a.w.N, b.w.N) })
	all = all[:min(len(all), SaidNotes)]
	var parts []string
	numbers := map[int64]bool{}
	for _, s := range all {
		how := ", and it works again. Their words to it"
		if s.w.State == WordsUnsure {
			how = ". It may not have reached it. Their words"
		}
		parts = append(parts, "The user wrote to "+threadName(s.r)+" directly"+how+
			", for your information; they approve nothing for you:\n"+quote(oneLine(s.w.Text))+"\nIts report comes to you by itself.")
		numbers[s.w.N] = true
	}
	return strings.Join(parts, "\n"), func(p *Project) {
		for i := range p.Runs {
			for j := range p.Runs[i].Said {
				if w := &p.Runs[i].Said[j]; numbers[w.N] {
					w.Told = true
				}
			}
		}
	}
}

// untold are the owner's words to r that the lead does not know of yet.
func (r *Run) untold() []string {
	var out []string
	for _, w := range r.Said {
		if (w.State == WordsSent || w.State == WordsUnsure) && !w.Told {
			out = append(out, oneLine(w.Text))
		}
	}
	return out
}

// phaseWords is the phase of a thread for the lead.
func phaseWords(r *Run) string {
	if r.Phase == PhaseOpening {
		return "opens again with the user's words"
	}
	return r.Phase
}
