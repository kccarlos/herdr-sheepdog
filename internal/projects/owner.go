package projects

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// noteAgain is how long the same note of the owner is a repeat.
const noteAgain = time.Minute

func errInput(why, fix string) error { return refuse(CodeBadInput, why, fix) }

func errArchived() error {
	return refuse(CodeArchived, "This project is archived.", "Take it out of the archive first.")
}

func errLeadGone() error {
	return refuse(CodeLeadGone, "The lead is not running.", "Open it again or start a fresh one.")
}

func errLeadAsks() error {
	return refuse(CodeLeadAsks, "The lead waits for your answer to its question first.", "")
}

func errUnreachable() error {
	return refuse(CodeUnreachable, "herdr does not answer.", "Try again in a moment.")
}

// reModel keeps a name from being read as an argument of the program.
var reModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/\[\]-]{0,79}$`)

func checkProgram(kind, model, effort string) error {
	if kind != KindClaude && kind != KindCodex {
		return refuse(CodeNotKind, "A project works with Claude Code and Codex only.", "")
	}
	for _, s := range []string{model, effort} {
		if s != "" && !reModel.MatchString(s) {
			return errInput("That is no name of a model or an effort.", "Leave it out for the program's own.")
		}
	}
	return nil
}

// plain is a text of the owner: their lines stay.
func plain(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r\n", "\n"))
}

// Create implements API.
func (e *Engine) Create(ctx context.Context, _ string, in Create) (Head, error) {
	ctx = context.WithoutCancel(ctx) // a client that goes away leaves no half project
	goal, heard, name := plain(in.Goal), flow.CleanText(in.Heard), flow.CleanText(in.Name)
	kind := in.Kind
	if kind == "" {
		kind = KindClaude
	}
	switch {
	case utf8.RuneCountInString(goal) > MaxWordsText:
		return Head{}, errInput(fmt.Sprintf("A goal has at most %d characters.", MaxWordsText), "Make it shorter.")
	case utf8.RuneCountInString(name) > MaxName:
		return Head{}, errInput(fmt.Sprintf("A name has at most %d characters.", MaxName), "Make it shorter.")
	case strings.TrimSpace(in.Folder) == "":
		return Head{}, errInput("A project needs a folder.", "Choose one.")
	}
	if err := checkProgram(kind, in.Model, in.Effort); err != nil {
		return Head{}, err
	}
	folder, err := e.host.Ready(ctx, StartSpec{Kind: kind, Model: in.Model, Effort: in.Effort, Folder: in.Folder, Name: name})
	if err != nil {
		return Head{}, passed(err, CodeUnreachable, "herdr does not answer.", "Try again in a moment.")
	}
	if name == "" {
		name = flow.CapRunes(flow.CleanText(filepath.Base(folder)), MaxName)
	}
	if err := e.factoryRuns(folder); err != nil {
		return Head{}, err
	}

	now := e.now()
	p := &Project{V: RecordVersion, Name: name, Folder: folder, Goal: goal, Created: now, AtOnce: AtOnce}
	e.mu.Lock()
	err = e.roomLocked("", folder)
	for p.ID == "" || e.all[p.ID] != nil || exists(e.path(p.ID)) {
		p.ID = "p" + random(4)
	}
	p.Runs = []Run{{ID: "l1", Role: RoleLead, Kind: kind, Model: in.Model, Effort: in.Effort, Key: newKey(p.ID, "l1"), Cwd: folder, Phase: PhaseStarting, Started: now}}
	if goal != "" {
		p.said(HeldWords{At: now, Text: goal, Heard: flow.CapRunes(heard, MaxWordsText)})
		p.event(EventLead, "l1", "The lead started.", now)
	}
	if err == nil {
		e.all[p.ID] = newEntry(p)
	}
	e.mu.Unlock()
	if err != nil {
		return Head{}, err
	}
	forget := func() {
		e.mu.Lock()
		delete(e.all, p.ID)
		e.publishLocked()
		e.mu.Unlock()
		_ = os.RemoveAll(e.path(p.ID)) // nothing started, so there is nothing to keep
	}
	if err := e.change(p.ID, must, func(*entry, *Project) error { return nil }); err != nil {
		forget()
		return Head{}, err
	}
	if goal == "" { // nothing runs before the first message (begin)
		v, err := e.View(p.ID)
		return v.Head, err
	}
	got, err := e.start(ctx, StartSpec{Project: p.ID, Run: "l1", Kind: kind, Model: in.Model, Effort: in.Effort,
		Folder: folder, Name: name, Args: e.args(p.ID, "l1", kind)})
	if err != nil {
		forget()
		return Head{}, passed(err, CodeStartFailed, sentence(err), "")
	}
	first := e.firstSeen(got.Pane, kind)
	_ = e.change(p.ID, 0, func(en *entry, p *Project) error {
		e.opened(en, p.run("l1"), got, first)
		return nil
	})
	e.wake()
	v, err := e.View(p.ID)
	return v.Head, err
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (e *Engine) factoryRuns(folder string) error {
	if err := e.blocked(folder); err != nil {
		return refuse(CodeFactoryRunning, sentence(err), "")
	}
	return nil
}

// roomLocked: may a project other than id be open in folder?
func (e *Engine) roomLocked(id, folder string) error {
	open := 0
	for other, en := range e.all {
		if other == id || en.p == nil || en.p.Archived {
			continue
		}
		if en.p.Folder == folder {
			return refuse(CodeFolderTaken, en.p.Name+" already works in this folder.", "")
		}
		open++
	}
	if open >= MaxProjects {
		return refuse(CodeTooManyProjects, "Ten projects are open.", "Archive one first.")
	}
	return nil
}

// Say implements API.
func (e *Engine) Say(ctx context.Context, dev, id string, w Words) (Said, error) {
	return e.say(ctx, dev, id, HeldWords{Text: w.Text, Heard: w.Heard})
}

// isCommand: the program takes a text that begins like this for a command of
// its own. Nothing of Sheepdog's may stand below it. What begins with ! is a
// shell command, and say refuses it.
func isCommand(text string) bool { return text != "" && strings.ContainsRune("/#&", rune(text[0])) }

// sayable refuses what cannot be typed to a lead.
func sayable(text, heard string) error {
	switch {
	case strings.HasPrefix(text, "!"):
		// Claude Code would run it at once, past its own permission question.
		return errInput("The lead's program runs what starts with ! as a shell command, so this was not sent.", "Start with a word, or type it in the lead's terminal.")
	case len(text)+len(heard) > MaxSayBytes:
		return errInput("A message has at most 60 KB.", "Make it shorter, or put it into a file.")
	}
	return nil
}

// begin makes the first message of a project its goal and starts the lead, as
// Create does with a goal. The caller holds the lead's gate, so that one
// message begins and the others follow it. The words are in the record before
// anything starts, and become the goal only with the lead: when it cannot be
// started, or the daemon ends, the project has not started and keeps them.
func (e *Engine) begin(ctx context.Context, id, text, heard string) (Said, error) {
	if utf8.RuneCountInString(text) > MaxWordsText {
		return Said{}, errInput(fmt.Sprintf("The first message is the project's goal and has at most %d characters.", MaxWordsText), "Make it shorter.")
	}
	begins := func(on bool) {
		e.mu.Lock()
		if en := e.all[id]; en != nil {
			en.begins = on
		}
		e.mu.Unlock()
	}
	begins(true)
	var p Project
	var lead Run
	now := e.now()
	err := e.change(id, must, func(_ *entry, next *Project) error {
		if next.Archived {
			return errArchived()
		}
		next.Draft = text
		r := next.lead()
		r.Started = now
		p, lead = *next, *r
		return nil
	})
	if err != nil {
		begins(false)
		return Said{}, err
	}
	got, err := e.startFirst(ctx, &p, &lead)
	if err != nil {
		e.removeMail(id, lead.ID)
		_ = e.change(id, 0, func(en *entry, p *Project) error {
			en.begins = false
			p.Hold, p.HoldSince, p.Stop = "", nil, nil // a Stop all meanwhile had nothing to stop
			return nil
		})
		return Said{}, err
	}
	first := e.firstSeen(got.Pane, lead.Kind)
	_ = e.change(id, 0, func(en *entry, p *Project) error {
		en.begins = false
		p.Goal, p.Draft = text, ""
		p.said(HeldWords{At: now, Text: text, Heard: flow.CapRunes(heard, MaxWordsText)})
		p.event(EventLead, lead.ID, "The lead started.", now)
		e.opened(en, p.run(lead.ID), got, first)
		return nil
	})
	e.wake()
	return Said{Kind: SaidHeld, Started: true}, nil
}

// startFirst starts the lead of a project that was made without a goal. What
// Create looked at then may have changed since.
func (e *Engine) startFirst(ctx context.Context, p *Project, lead *Run) (Started, error) {
	spec := StartSpec{Project: p.ID, Run: lead.ID, Kind: lead.Kind, Model: lead.Model, Effort: lead.Effort,
		Folder: p.Folder, Name: p.Name, Args: e.args(p.ID, lead.ID, lead.Kind)}
	if _, err := e.host.Ready(ctx, spec); err != nil {
		return Started{}, passed(err, CodeUnreachable, "herdr does not answer.", "Try again in a moment.")
	}
	if err := e.factoryRuns(p.Folder); err != nil {
		return Started{}, err
	}
	got, err := e.start(ctx, spec)
	if err != nil {
		return Started{}, passed(err, CodeStartFailed, sentence(err), "Send the message again.")
	}
	return got, nil
}

// again: these words are the goal, and the lead has not got it yet. A client that
// heard no answer sends them once more, also to a daemon that started anew and
// knows no key of before.
func (p *Project) again(text string) bool {
	return len(p.Words) == 1 && p.Goal == text && p.lead().Phase == PhaseStarting
}

// say brings the owner's words to the lead (design 7.4). With Decision they
// answer it.
func (e *Engine) say(ctx context.Context, dev, id string, w HeldWords) (Said, error) {
	ctx = context.WithoutCancel(ctx)
	text, heard := plain(w.Text), flow.CleanText(w.Heard)
	if text == "" {
		return Said{}, errInput("A message needs words.", "Write something first.")
	}
	p, err := e.get(id)
	if err == nil && !p.notStarted() && !p.again(text) { // what starts a project is its goal, which is never typed as a command
		if err := sayable(text, heard); err != nil {
			return Said{}, err
		}
	}
	if err != nil {
		return Said{}, err
	}
	if p.Archived {
		return Said{}, errArchived()
	}
	lead := p.lead().ID
	release, err := e.take(ctx, id, lead, true)
	if err != nil {
		return Said{}, errUnreachable()
	}
	defer func() { release() }()        // it may be the gate of a later lead by then
	if p, err = e.get(id); err != nil { // the gate may have been long
		return Said{}, err
	}
	if p.notStarted() {
		return e.begin(ctx, id, text, heard)
	}
	if p.again(text) {
		if r := p.lead(); e.leadState(id, r, e.agent(r)) == LeadGone {
			return Said{}, errLeadGone()
		}
		err := e.change(id, 0, func(en *entry, p *Project) error { // after a restart the lead waits for its owner
			if p.Hold == "" || p.Hold == HoldStopped {
				return errSame
			}
			p.heardOut(en, HeldWords{}, e.now(), e.clock())
			return nil
		})
		if err != nil {
			return Said{}, err
		}
		e.wake()
		return Said{Kind: SaidHeld, Started: true}, nil
	}
	if err := sayable(text, heard); err != nil { // another message was the first, or the goal went meanwhile
		return Said{}, err
	}

	w.At, w.Text, w.Heard = e.now(), flow.CapRunes(text, MaxWordsText), flow.CapRunes(heard, MaxWordsText)
	alone := isCommand(text)
	full := text
	if !alone {
		full = spoken(text, heard, dev == DevVoice)
	}
	// hold makes them the lead's held message, or the end of it. They count
	// once it went (settleHeld).
	hold := func(pane, before string) (Said, error) {
		held, err := e.host.Hold(ctx, pane, full)
		if err != nil {
			return Said{}, passed(err, CodeUnreachable, "herdr does not answer.", "Try again in a moment.")
		}
		err = e.change(id, 0, func(en *entry, p *Project) error {
			en.looks++
			for i := range p.Held {
				if p.Held[i].ID == before { // the whole has another id now
					p.Held[i].ID = held
				}
			}
			w.ID = held
			if !alone {
				w.Card = p.seenCard()
			}
			p.Held = append(p.Held, w)
			return nil
		})
		if isCode(err, CodeRecord) {
			err = nil // the words are with the lead
		}
		e.wake()
		return Said{Kind: SaidHeld}, err
	}

	for try := 0; ; try++ {
		if p, err = e.get(id); err != nil {
			return Said{}, err
		}
		r := p.run(lead)
		if r == nil || r.Ended != nil { // a fresh lead took over while this waited
			release()
			release = func() {}
			lead = p.lead().ID
			next, err := e.take(ctx, id, lead, true)
			if err != nil {
				return Said{}, errUnreachable()
			}
			release = next
			continue
		}
		s := e.agent(r)
		switch {
		case !s.ok && e.leadState(id, r, s) == LeadStarting && r.Pane != "":
			return hold(r.Pane, s.Held)
		case !s.ok:
			return Said{}, errLeadGone()
		case s.Question != "":
			return Said{}, errLeadAsks()
		case !s.rests() || s.Held != "":
			return hold(r.Pane, s.Held)
		}
		included, words := 0, int64(0)
		err = e.send(ctx, id, lead, true, func(_ *entry, p *Project, r *Run, n int64) (draft, error) {
			if s.Session != "" && r.Session != s.Session {
				r.inSession(s.Session)
			}
			d := draft{text: full}
			if alone {
				words = p.said(w)
				return d, nil
			}
			// The owner's words go whole. What does not fit beside them waits.
			head, tail := "\n\n"+p.headLine(r, n), "\nCommand: "+e.cmd(r)+" status"
			room := MaxTextBytes - len(full) - len(head) - len(tail)
			d.answers = p.seenCard()
			words = p.said(w)
			if r.needsBrief() {
				if brief, told := e.briefNote(p, r, room); len(brief) <= room {
					d.brief, d.done = true, told
					d.text += head + brief + tail
				}
				return d, nil
			}
			before, note, told := e.notes(p, r, false)
			room -= len(before) + 1 + len(note)
			reports, items, _ := p.batch(room)
			if len(items) == 0 && (len(p.unsure(r.ID)) == 0 && before == "" && note == "" || room < 0) {
				return d, nil
			}
			if before != "" && len(items) > 0 {
				before += "\n"
			}
			if before == "" && len(items) == 0 { // it follows the head line
				note = strings.TrimPrefix(note, "\n")
			}
			d.items, included = items, len(items)
			d.text += strings.TrimRight(head+before+reports+note, " ") + tail
			d.done = func(p *Project, r *Run) {
				told(p, r)
				if included > 0 {
					p.event(EventIncluded, r.ID, count(included, "result", "results")+" included.", e.now())
					p.Events[len(p.Events)-1].Count = included
				}
			}
			return d, nil
		})
		var wait ErrWait
		switch {
		case err == nil:
			_ = e.change(id, 0, func(en *entry, p *Project) error {
				p.heardOut(en, w, e.now(), e.clock())
				return nil
			})
			e.wake()
			return Said{Kind: SaidSent, Included: included}, nil
		case errors.Is(err, ErrUnsure): // the record keeps the words
			return Said{}, refuse(CodeUnsure, "This may have reached the lead.", "Look at its terminal before you send it again.")
		case errors.Is(err, errNothing):
			return Said{}, errLeadGone()
		case isCode(err, CodeRecord), isCode(err, CodeUnknownProject):
			return Said{}, err
		}
		// Nothing was typed: these words were not said.
		_ = e.change(id, quiet, func(_ *entry, p *Project) error {
			p.Words = slices.DeleteFunc(p.Words, func(m Message) bool { return m.N == words })
			return nil
		})
		switch {
		case errors.Is(err, ErrSession) && try == 0:
			continue
		case errors.Is(err, ErrGone):
			return Said{}, errLeadGone()
		case errors.Is(err, ErrSession):
			return Said{}, errUnreachable()
		case !errors.As(err, &wait):
			return Said{}, refuse(CodeUnreachable, "The message could not be sent: "+sentence(err), "Look at the lead's terminal.")
		}
		switch wait.Code {
		case WaitBusy, WaitOwnerFirst:
			return hold(r.Pane, s.Held)
		case WaitAsks, WaitMenu:
			return Said{}, errLeadAsks()
		case WaitTyping:
			again := "send your message again"
			if w.Decision != 0 {
				again = "answer again"
			}
			return Said{}, refuse(CodeTyping, "There is unfinished text in the lead's terminal.", "Send or clear it there, then "+again+".")
		}
		return Said{}, errUnreachable()
	}
}

// Act implements API.
func (e *Engine) Act(ctx context.Context, dev, id string, a Act) (View, error) {
	ctx = context.WithoutCancel(ctx)
	p, err := e.get(id)
	if err != nil {
		return View{}, err
	}
	if p.Archived && a.Verb != ActArchive {
		return View{}, errArchived()
	}
	switch a.Verb {
	case ActStop:
		err = e.stopAll(ctx, id)
	case ActContinue:
		err = e.change(id, must, func(en *entry, p *Project) error {
			if p.Hold == "" && p.WakesAlone == 0 {
				return errSame
			}
			p.Hold, p.HoldSince, p.Stop, p.WakesAlone = "", nil, nil, 0
			en.lifted = e.clock()
			p.event(EventHold, "", "You let the project go on.", e.now())
			return nil
		})
		e.wake()
	case ActLead:
		err = e.actLead(ctx, id, a.Target)
	case ActSettings:
		err = e.change(id, must, func(_ *entry, p *Project) error { return settings(p, a) })
	case ActArchive:
		err = e.archive(id, a.On)
	case ActDecide:
		err = e.decide(ctx, dev, id, a)
	case ActSuggestStart:
		err = e.startSuggested(ctx, dev, id, a)
	case ActThreadSay:
		err = e.sayToThread(ctx, dev, id, a)
	case ActNote:
		err = e.change(id, must, func(_ *entry, p *Project) error {
			// A client whose connection broke sends the same note again.
			text, now := flow.CleanText(a.Text), e.now()
			if slices.ContainsFunc(p.Notes, func(n Note) bool {
				return n.By == ByOwner && n.Text == text && now.Sub(n.At) < noteAgain
			}) {
				return errSame
			}
			return p.addNote(ByOwner, a.Text, a.On, now)
		})
	case ActNotePin:
		err = e.change(id, must, func(_ *entry, p *Project) error { return p.pinNote(a.N, a.On) })
	case ActNoteDelete:
		err = e.change(id, must, func(_ *entry, p *Project) error {
			p.Notes = slices.DeleteFunc(p.Notes, func(n Note) bool { return n.N == a.N })
			return nil
		})
	case ActOpened:
		err = e.change(id, must, func(_ *entry, p *Project) error {
			// What began or ended since was not on the screen.
			if p.ReadyAt == nil || !p.ReadyAt.Equal(a.At) || p.Opened != nil && p.Opened.Equal(a.At) {
				return errSame
			}
			p.Opened = p.ReadyAt
			return nil
		})
	case ActThreadStop, ActThreadClose:
		r := p.run(a.Target)
		if r == nil || r.Role != RoleThread || r.Phase == PhaseClosed {
			return View{}, refuse(CodeUnknownThread, "That thread is not here any more.", "")
		}
		if a.Verb == ActThreadStop {
			if p.takesPlace(r) && !e.stopThread(ctx, id, r.ID, ByOwner) {
				err = refuse(CodeStillWorking, r.Title+" is still working.", "Look at its terminal.")
			}
		} else if err = e.closeThread(ctx, id, r.ID, ByOwner); isCode(err, CodeStillWorking) {
			err = refuse(CodeStillWorking, r.Title+" is still working.", "Stop it first.")
		}
	default:
		err = errInput("Sheepdog does not know this act.", "")
	}
	if err != nil {
		return View{}, err
	}
	return e.View(id)
}

func settings(p *Project, a Act) error {
	name := flow.CleanText(a.Text)
	if utf8.RuneCountInString(name) > MaxName {
		return errInput(fmt.Sprintf("A name has at most %d characters.", MaxName), "Make it shorter.")
	}
	if a.N != 0 && (a.N < 1 || a.N > MaxAtOnce) {
		return errInput(fmt.Sprintf("Between 1 and %d threads can work at once.", MaxAtOnce), "")
	}
	if name != "" {
		p.Name = name
	}
	if a.N != 0 {
		p.AtOnce = int(a.N)
	}
	return nil
}

func (e *Engine) archive(id string, on bool) error {
	p, err := e.get(id)
	if err != nil {
		return err
	}
	if !on && p.Archived {
		if err := e.factoryRuns(p.Folder); err != nil {
			return err
		}
	}
	return e.change(id, must, func(en *entry, p *Project) error {
		if p.Archived == on {
			return errSame
		}
		if on && en.begins {
			return refuse(CodeLeadBusy, "The lead is starting.", "Wait a moment.")
		}
		if n := p.openThreads(); on && n == 1 {
			return refuse(CodeThreadOpen, "One thread is still open.", "Stop it first.")
		} else if on && n > 1 {
			return refuse(CodeThreadOpen, word(n)+" threads are still open.", "Stop them first.")
		}
		if !on {
			if err := e.roomLocked(id, p.Folder); err != nil {
				return err
			}
		}
		p.Archived = on
		return nil
	})
}

func (e *Engine) decide(ctx context.Context, dev, id string, a Act) error {
	gone := refuse(CodeUnknownItem, "That is not here any more.", "")
	var d Decision
	e.mu.Lock()
	en := e.all[id]
	if en != nil && en.p != nil {
		for _, o := range en.p.Decisions {
			if o.N == a.N && !o.Closed && !en.answering[a.N] && en.p.answerOf(a.N) == "" {
				d = o
			}
		}
	}
	if d.N == 0 {
		e.mu.Unlock()
		return gone
	}
	en.answering[a.N] = true // two taps are one answer
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		delete(en.answering, a.N)
		e.mu.Unlock()
	}()

	device := flow.CapRunes(flow.CleanText(e.device(dev)), MaxName)
	answer, say := flow.CleanText(a.Text), "You answered: "
	switch {
	case a.Option != nil:
		if *a.Option < 0 || *a.Option >= len(d.Options) {
			return errInput("That is no option of this question.", "Choose one of its options.")
		}
		answer, say = d.Options[*a.Option], "You chose "
	case answer != "":
		if utf8.RuneCountInString(answer) > MaxWordsText {
			return errInput(fmt.Sprintf("An answer has at most %d characters.", MaxWordsText), "Make it shorter.")
		}
	case a.On:
		return e.change(id, must, func(_ *entry, p *Project) error {
			for i := range p.Decisions {
				if p.Decisions[i].N == a.N {
					p.Decisions[i].Closed = true
				}
			}
			p.decided(a.N, "You dismissed the question: "+d.Text, device, e.now())
			return nil
		})
	default:
		return errInput("An answer needs words.", "Choose an option, or write something.")
	}
	_, err := e.say(ctx, dev, id, HeldWords{Text: `About "` + d.Text + `": ` + answer, Decision: a.N, Answer: answer, Say: ended(say + answer), Device: device})
	return err
}

func (p *Project) addNote(by, text string, pin bool, now time.Time) error {
	text = flow.CleanText(text)
	switch {
	case text == "":
		return errInput("A note needs words.", "Write something first.")
	case utf8.RuneCountInString(text) > MaxNoteText:
		return errInput(fmt.Sprintf("A note has at most %d characters.", MaxNoteText), "Make it shorter.")
	case len(p.Notes) >= MaxNotes:
		return errInput(fmt.Sprintf("A project has at most %d notes.", MaxNotes), "Delete one first.")
	case pin && p.pinned() >= MaxPinned:
		return errPinned()
	}
	p.Last.Note++
	p.Notes = append(p.Notes, Note{N: p.Last.Note, At: now, By: by, Text: text, Pinned: pin})
	who, run := "You", ""
	if by != ByOwner {
		who, run = "The lead", by
		if r := p.run(by); r.Role == RoleThread {
			who = r.Title
		}
	}
	p.event(EventNote, run, who+" added a note.", now)
	return nil
}

func (p *Project) pinned() int {
	n := 0
	for _, o := range p.Notes {
		if o.Pinned {
			n++
		}
	}
	return n
}

func errPinned() error {
	return errInput(fmt.Sprintf("At most %d notes are pinned.", MaxPinned), "Delete or unpin one first.")
}

func (p *Project) pinNote(n int64, on bool) error {
	for i := range p.Notes {
		if p.Notes[i].N != n {
			continue
		}
		if on && !p.Notes[i].Pinned && p.pinned() >= MaxPinned {
			return errPinned()
		}
		p.Notes[i].Pinned = on
		return nil
	}
	return refuse(CodeUnknownItem, "That is not here any more.", "")
}

// stopAll sets the hold before anything else, so that from here on no thread
// starts and no text goes, and then ends every turn.
func (e *Engine) stopAll(ctx context.Context, id string) error {
	var runs []string
	undone := map[string]*Run{}
	written := e.change(id, 0, func(en *entry, p *Project) error {
		if p.notStarted() && !en.begins {
			return errSame // a hold would only keep the first message from starting it
		}
		now := e.now()
		if p.Hold != HoldStopped {
			p.hold(HoldStopped, "You stopped the project.", now)
		}
		if p.Stop == nil {
			p.Stop = &StopResult{}
		}
		p.Stop.Stopped, p.Stop.NotStopped, p.Stop.Roles = list(p.Stop.Stopped), []NotStopped{}, map[string]string{}
		for i := range p.Runs {
			r := &p.Runs[i]
			switch {
			case en.begins: // no agent is there yet, and the hold keeps its first text
			case r.Role == RoleLead && r.Ended == nil:
				runs = append(runs, r.ID)
			case r.Role == RoleThread && r.Phase == PhaseStarting:
				p.stopped(r, ByOwner, now) // its agent gets no task
				p.Stop.Stopped = append(p.Stop.Stopped, r.ID)
			case r.Phase == PhaseOpening: // nor these the owner's words
				undone[r.ID] = p.unopen(r, "", stoppedWords(ByOwner))
				p.Stop.Stopped = append(p.Stop.Stopped, r.ID)
			case r.Role == RoleThread && isOpen(r.Phase):
				runs = append(runs, r.ID)
			}
		}
		p.Stop.Done = len(p.Stop.Stopped)
		p.Stop.Of = p.Stop.Done
		for _, run := range runs {
			if !slices.Contains(p.Stop.Stopped, run) {
				p.Stop.Of++
			}
		}
		p.Stop.roles(p)
		return nil
	})
	if written != nil && !isCode(written, CodeRecord) {
		return written
	}
	for run, left := range undone {
		e.undoLater(id, run, left)
	}
	ok := make([]bool, len(runs))
	var wg sync.WaitGroup
	for i, run := range runs {
		wg.Go(func() {
			ok[i] = e.stopThread(ctx, id, run, ByOwner)
			_ = e.change(id, 0, func(_ *entry, p *Project) error {
				if p.Stop == nil || p.Stop.Done >= p.Stop.Of {
					return errSame
				}
				p.Stop.Done++
				return nil
			})
		})
	}
	wg.Wait()
	err := e.change(id, 0, func(_ *entry, p *Project) error {
		if p.Stop == nil { // the owner went on meanwhile
			return errSame
		}
		for i, run := range runs {
			r := p.run(run)
			if r == nil {
				continue
			}
			if ok[i] {
				if !slices.Contains(p.Stop.Stopped, run) {
					p.Stop.Stopped = append(p.Stop.Stopped, run)
				}
				continue
			}
			who := r.Title
			if r.Role == RoleLead {
				who = "The lead"
			}
			p.Stop.Stopped = slices.DeleteFunc(p.Stop.Stopped, func(s string) bool { return s == run })
			p.Stop.NotStopped = append(p.Stop.NotStopped, NotStopped{Run: run, Say: who + " is still working."})
		}
		order := func(a, b string) int {
			at := func(id string) int { return slices.IndexFunc(p.Runs, func(r Run) bool { return r.ID == id }) }
			if a[0] != b[0] { // the lead first
				return strings.Compare(a[:1], b[:1])
			}
			return at(a) - at(b)
		}
		slices.SortStableFunc(p.Stop.Stopped, order)
		p.Stop.Done = p.Stop.Of
		p.Stop.roles(p)
		return nil
	})
	return errors.Join(written, err)
}

// roles fills Roles for the runs in the lists.
func (s *StopResult) roles(p *Project) {
	runs := slices.Clone(s.Stopped)
	for _, n := range s.NotStopped {
		runs = append(runs, n.Run)
	}
	for _, run := range runs {
		if r := p.run(run); r != nil {
			s.Roles[run] = r.Role
		}
	}
}

// stopThread ends the turn of a run, and says whether it was seen to end. A
// thread is stopped only then. The gate is held throughout, so that a text on
// its way arrives before the interrupt and none after it. by is Event.By.
func (e *Engine) stopThread(ctx context.Context, id, run, by string) bool {
	if e.stopOpening(id, run, by) { // at once: Reopen can hold the gate for a minute
		return true
	}
	wait, cancel := context.WithTimeout(ctx, e.gateWait)
	release, err := e.take(wait, id, run, false)
	cancel()
	if err == nil {
		defer release()
	}
	if e.stopOpening(id, run, by) { // a text on its way did not go after all
		return true
	}
	p, err := e.get(id)
	if err != nil {
		return false
	}
	r := p.run(run)
	if r == nil || r.Ended != nil {
		return true
	}
	e.mu.Lock()
	l := e.liveLocked(id, run)
	l.stopBy, l.stopAt = by, e.now()
	e.mu.Unlock()
	// Also for an agent at rest: a held message must not start it again.
	if s := e.agent(r); s.ok {
		if stopped, err := e.host.Interrupt(ctx, *r); err != nil && !errors.Is(err, ErrGone) || err == nil && !stopped {
			if err != nil {
				e.mu.Lock()
				e.liveLocked(id, run).stopBy = "" // no key was pressed
				e.mu.Unlock()
			}
			return false
		}
	}
	_ = e.change(id, 0, func(_ *entry, p *Project) error {
		r := p.run(run)
		if r == nil || r.Role != RoleThread || !p.takesPlace(r) {
			return errSame
		}
		if isOpen(r.Phase) {
			p.stopped(r, by, e.now())
		}
		if p.Hold != HoldStopped { // what waits behind Stop all goes after Continue
			p.drop(run, ItemTell)
		}
		return nil
	})
	return true
}

// stopOpening stops a thread that is being opened, and says whether it was one.
// It needs no gate: in this phase nothing is being typed.
func (e *Engine) stopOpening(id, run, by string) bool {
	stopped := false
	var left *Run
	_ = e.change(id, 0, func(_ *entry, p *Project) error {
		r := p.run(run)
		if r == nil || r.Phase != PhaseOpening {
			return errSame
		}
		left, stopped = p.unopen(r, "", stoppedWords(endedBy(r, by))), true
		if p.Hold != HoldStopped {
			p.drop(run, ItemTell)
		}
		return nil
	})
	if stopped {
		e.undoLater(id, run, left)
	}
	return stopped
}

// atRest: there is no turn to end. An agent that just got a text may still
// look as if it rests.
func (e *Engine) atRest(id string, r *Run) bool {
	s := e.agent(r)
	e.mu.Lock()
	l := e.liveLocked(id, r.ID)
	fresh := !l.over(s) && e.clock().Sub(l.sent) < settleWait
	e.mu.Unlock()
	return !s.ok || s.rests() && !fresh
}

// closeThread ends the agent of a thread that does not work. by is Event.By.
func (e *Engine) closeThread(ctx context.Context, id, run, by string) error {
	working := func(r *Run) error {
		return refuse(CodeStillWorking, threadName(r)+" is still working.", "Stop it first.")
	}
	if p, err := e.get(id); err != nil {
		return err
	} else if r := p.run(run); r != nil && r.Phase == PhaseOpening { // Reopen can hold the gate for a minute
		return working(r)
	}
	wait, cancel := context.WithTimeout(ctx, e.gateWait)
	defer cancel()
	release, err := e.take(wait, id, run, false)
	if err != nil {
		return errUnreachable()
	}
	defer release()
	p, err := e.get(id)
	if err != nil {
		return err
	}
	r := p.run(run)
	if r == nil || r.Phase == PhaseClosed {
		return nil
	}
	s := e.agent(r)
	if r.Phase == PhaseStarting || r.Phase == PhaseOpening || r.Phase == PhaseWorking || s.ok && !e.atRest(id, r) {
		return working(r)
	}
	if r.Pane != "" && !s.other {
		if err := e.host.Close(ctx, *r); err != nil && s.ok {
			return passed(err, CodeUnreachable, "herdr does not answer.", "Try again in a moment.")
		}
	}
	err = e.change(id, 0, func(_ *entry, p *Project) error {
		if r := p.run(run); r != nil && r.Phase != PhaseClosed {
			if s.ok && s.Session != "" && s.Session != r.Session { // no look comes after this one
				r.inSession(s.Session)
			}
			p.closed(r, by, e.now())
			return nil
		}
		return errSame
	})
	e.removeMail(id, run)
	return err
}

func (e *Engine) actLead(ctx context.Context, id, how string) error {
	p, err := e.get(id)
	if err != nil {
		return err
	}
	old := *p.lead()
	release, err := e.take(ctx, id, old.ID, true)
	if err != nil {
		return errUnreachable()
	}
	defer release()
	if p.notStarted() { // or it was, before the gate was free
		if p, err = e.get(id); err != nil {
			return err
		}
		if p.notStarted() {
			return refuse(CodeNotStarted, "This project has not started.", "Send its first message.")
		}
		old = *p.lead()
	}
	s := e.agent(&old)
	state := e.leadState(id, &old, s)
	switch how {
	case HowReopen:
		if state != LeadGone {
			return nil
		}
		old.Args = e.args(id, old.ID, old.Kind)
		if err := e.makeMail(StartSpec{Project: id, Run: old.ID, Kind: old.Kind}); err != nil {
			return refuse(CodeStartFailed, "Its mailbox could not be made.", "Start a fresh lead.")
		}
		got, err := e.host.Reopen(ctx, old)
		if err != nil {
			return passed(err, CodeStartFailed, sentence(err), "Start a fresh lead.")
		}
		first := e.firstSeen(got.Pane, old.Kind)
		err = e.change(id, 0, func(en *entry, p *Project) error {
			e.opened(en, p.run(old.ID), got, first)
			return nil
		})
		e.wake()
		return err
	case HowFresh:
	default:
		return errInput("The lead can be opened again or be a fresh one.", "")
	}

	switch state {
	case LeadWorking, LeadStarting:
		return refuse(CodeLeadBusy, "The lead is working.", "Stop it, or let it finish first.")
	case LeadWaiting:
		return errLeadAsks()
	}
	run := Run{Role: RoleLead, Kind: old.Kind, Model: old.Model, Effort: old.Effort, Cwd: p.Folder, Phase: PhaseStarting, Started: e.now()}
	err = e.change(id, must, func(en *entry, p *Project) error {
		if en.fresh || p.lead().ID != old.ID {
			return refuse(CodeLeadBusy, "A fresh lead is starting.", "Wait a moment.")
		}
		most := 0
		for _, r := range p.Runs {
			if r.Role == RoleLead {
				most = max(most, leadNumber(r.ID))
			}
		}
		run.ID = fmt.Sprintf("l%d", most+1)
		run.Key = newKey(id, run.ID)
		p.Runs = append(p.Runs, run)
		en.fresh = true
		return nil
	})
	if err != nil {
		return err
	}
	got, err := e.start(ctx, StartSpec{Project: id, Run: run.ID, Kind: run.Kind, Model: run.Model, Effort: run.Effort,
		Folder: p.Folder, Name: p.Name, Args: e.args(id, run.ID, run.Kind)})
	first := time.Time{}
	if err == nil {
		first = e.firstSeen(got.Pane, run.Kind)
	}
	written := e.change(id, 0, func(en *entry, p *Project) error {
		en.fresh = false
		if err != nil { // the old one stays the lead
			p.Runs = slices.DeleteFunc(p.Runs, func(r Run) bool { return r.ID == run.ID })
			return nil
		}
		e.opened(en, p.run(run.ID), got, first)
		return nil
	})
	if err != nil {
		e.removeMail(id, run.ID)
		return passed(err, CodeStartFailed, sentence(err), "")
	}
	e.wake()
	return written
}
