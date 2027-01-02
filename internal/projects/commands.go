package projects

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// verb is one row of design 6.2. flags names the flags it takes, with the most
// values of each.
type verb struct {
	role  string // "" for both
	flags map[string]int
	run   func(e *Engine, ctx context.Context, c call) (string, error)
}

// call is a command whose key is good. run is as it was when it came.
type call struct {
	Command
	project string
	run     Run
}

var verbs map[string]verb

func init() { // status prints the verbs, so the map cannot be a plain value
	verbs = map[string]verb{
		VerbStatus:  {run: (*Engine).cmdStatus},
		VerbNote:    {flags: map[string]int{"pin": 1}, run: (*Engine).cmdNote},
		VerbStart:   {role: RoleLead, flags: map[string]int{"brief": 1, "point": MaxPoints, "file": MaxFiles, "write": 1, "agent": 1, "model": 1}, run: (*Engine).cmdStart},
		VerbTell:    {role: RoleLead, run: (*Engine).cmdTell},
		VerbAccept:  {role: RoleLead, run: (*Engine).cmdAccept},
		VerbStop:    {role: RoleLead, run: (*Engine).cmdStop},
		VerbClose:   {role: RoleLead, run: (*Engine).cmdClose},
		VerbDecide:  {role: RoleLead, flags: map[string]int{"option": MaxOptions, "reason": 1}, run: (*Engine).cmdDecide},
		VerbState:   {role: RoleLead, run: (*Engine).cmdState},
		VerbSteps:   {role: RoleThread, flags: map[string]int{"step": MaxSteps}, run: (*Engine).cmdSteps},
		VerbStep:    {role: RoleThread, run: (*Engine).cmdStep},
		VerbAsk:     {role: RoleThread, run: (*Engine).cmdAsk},
		VerbBlocked: {role: RoleThread, run: (*Engine).cmdBlocked},
		VerbResult:  {role: RoleThread, flags: map[string]int{"point": MaxPoints, "path": MaxPaths, "link": MaxLinks, "not-done": MaxNotDone, "question": 1}, run: (*Engine).cmdResult},
	}
}

func replyOf(err error) Reply {
	var r *factory.Refusal
	switch {
	case err == nil:
		return Reply{OK: true}
	case errors.As(err, &r):
		return Reply{Code: r.Code, Why: r.Why, Fix: r.Fix}
	}
	return Reply{Code: CodeRecord, Why: "Sheepdog could not do this.", Fix: "Tell the user."}
}

func errKey() error { return refuse(CodeBadKey, "This run has ended.", "Stop and tell the user.") }

// Report implements API. It returns an error only when ctx ends before the
// first try of the same command does.
func (e *Engine) Report(ctx context.Context, c Command) (Reply, error) {
	project, run, ok := e.byKey(c.Key)
	if !ok {
		e.logCommand("", "", c.Verb, CodeBadKey)
		return replyOf(errKey()), nil
	}
	if c.ID == "" || len(c.ID) > 64 {
		return replyOf(errInput("The command has no id.", "Run it again.")), nil
	}
	kept, release, err := e.once(ctx, project, run.ID, c.ID)
	if err != nil || kept != nil {
		if err != nil {
			return Reply{}, err
		}
		return *kept, nil
	}
	defer release()
	say, err := e.command(context.WithoutCancel(ctx), call{Command: c, project: project, run: run})
	reply := replyOf(err)
	reply.Say = say
	if reply.Code == CodeRecord && reply.Fix == "" {
		reply.Fix = "Tell the user."
	}
	if reply.Code == CodeUnknownProject {
		reply = replyOf(errKey())
	}
	e.logCommand(project, run.ID, c.Verb, reply.Code)
	return reply, nil
}

func (e *Engine) logCommand(project, run, name, code string) {
	if _, ok := verbs[name]; !ok {
		name = "unknown" // an agent's text does not go into the log
	}
	e.log.Log(logSource, LogCommand, "", map[string]any{"project": project, "run": run, "verb": name, "code": code})
}

// keptID is a command's id in Replies. The run is part of it: an id of one
// agent never gets the reply of another.
func keptID(run, id string) string { return run + ":" + id }

// once lets a command run once: a repeat gets the first reply, also when the
// first is still running.
func (e *Engine) once(ctx context.Context, project, run, id string) (kept *Reply, release func(), err error) {
	key := keptID(run, id)
	for {
		e.mu.Lock()
		en := e.all[project]
		if en == nil || en.p == nil {
			e.mu.Unlock()
			r := replyOf(errKey())
			return &r, nil, nil
		}
		for _, k := range en.p.Replies {
			if k.ID == key {
				e.mu.Unlock()
				return &k.Reply, nil, nil
			}
		}
		first := en.doing[key]
		if first == nil {
			done := make(chan struct{})
			en.doing[key] = done
			e.mu.Unlock()
			return nil, func() {
				e.mu.Lock()
				delete(en.doing, key)
				e.mu.Unlock()
				close(done)
			}, nil
		}
		e.mu.Unlock()
		select {
		case <-first:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

func (e *Engine) command(ctx context.Context, c call) (string, error) {
	v, ok := verbs[c.Verb]
	if !ok {
		return "", errInput("There is no such command.", "Use one of: "+strings.Join(verbsOf(c.run.Role), ", ")+".")
	}
	if v.role != "" && v.role != c.run.Role {
		switch {
		case c.Verb == VerbStart:
			return "", refuse(CodeWrongRole, "Only the lead can start a thread.", "Use ask to tell the lead what is needed.")
		case v.role == RoleLead:
			return "", refuse(CodeWrongRole, "Only the lead can use "+c.Verb+".", "Use ask to tell the lead what is needed.")
		}
		return "", refuse(CodeWrongRole, "Only a thread can use "+c.Verb+".", "Use one of: "+strings.Join(verbsOf(RoleLead), ", ")+".")
	}
	c.Text = flow.CleanText(c.Text)
	flags := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(c.Flags)) {
		most, ok := v.flags[name]
		if !ok {
			return "", errInput(c.Verb+" does not take one of these flags.", "Run status for your task, and look at the first message for the form.")
		}
		if len(c.Flags[name]) > most {
			return "", errInput(fmt.Sprintf("%s takes --%s at most %s.", c.Verb, name, count(most, "time", "times")), "Leave some out.")
		}
		for _, s := range c.Flags[name] {
			if s = flow.CleanText(s); s == "" {
				return "", errInput("--"+name+" needs a value.", "Write it behind the flag.")
			}
			flags[name] = append(flags[name], s)
		}
	}
	c.Flags = flags
	return v.run(e, ctx, c)
}

func verbsOf(role string) []string {
	var out []string
	for name, v := range verbs {
		if v.role == "" || v.role == role {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// apply changes the record for a command and keeps its reply in the same
// write, so that a repeat after a crash finds both or neither. The key is
// checked again: the run may have ended since.
func (e *Engine) apply(c call, fn func(en *entry, p *Project, r *Run) (string, error)) (string, error) {
	say := ""
	err := e.change(c.project, must, func(en *entry, p *Project) error {
		r := p.run(c.run.ID)
		if r == nil || !p.holds(r, c.Key) {
			return errKey()
		}
		var err error
		if say, err = fn(en, p, r); err != nil {
			return err
		}
		p.Replies = append(p.Replies, Kept{ID: keptID(c.run.ID, c.ID), Reply: Reply{OK: true, Say: say}})
		return nil
	})
	if err != nil {
		return "", err
	}
	e.wake()
	return say, nil
}

// words checks the text of a command.
func (c call) words(what string, most int) error {
	if c.Text == "" {
		return errInput(what+" needs words.", "Write them in quotes behind "+c.Verb+".")
	}
	return short(what, c.Text, most)
}

func short(what, text string, most int) error {
	if n := utf8.RuneCountInString(text); n > most {
		return errInput(fmt.Sprintf("%s has at most %d characters, this one has %d.", what, most, n), "Make it shorter.")
	}
	return nil
}

func (c call) parts(most int, names ...string) error {
	for _, name := range names {
		for _, s := range c.Flags[name] {
			if err := short("A --"+name, s, most); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c call) one(name string) string {
	if v := c.Flags[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// thread is the target of a command.
func (c call) thread(p *Project) (*Run, error) {
	if c.Target == "" {
		return nil, errInput(c.Verb+" needs a thread.", "Name it, such as t2.")
	}
	r := p.run(c.Target)
	if r == nil || r.Role != RoleThread || r.Phase == PhaseClosed {
		return nil, refuse(CodeUnknownThread, "There is no open thread "+flow.CapRunes(flow.CleanText(c.Target), 20)+".", "Run status for the list.")
	}
	return r, nil
}

func held(hold string) error {
	why := map[string]string{
		HoldStopped: "The owner stopped this project.",
		HoldRestart: "Waits for the owner since a restart.",
		HoldQuota:   "The subscription ran out, and the project waits for the owner.",
		HoldUnsure:  "A message may not have arrived, and the project waits for the owner.",
	}[hold]
	return refuse(CodeHeld, why, "Wait for the owner.")
}

// room: may one more thread work? files are what it writes, seen from the
// project's folder. self is the thread that goes on, "" for a new one.
func (e *Engine) room(p *Project, self string, writes bool, files []string) error {
	if n := p.openThreads(); n >= p.AtOnce {
		return refuse(CodeLimitAtOnce, count(n, "thread is", "threads are")+" open, the most for this project.", "Wait for one to return, or stop one.")
	}
	all := p.openThreads()
	for id, en := range e.all {
		if id != p.ID && en.p != nil && !en.p.Archived {
			all += en.p.openThreads()
		}
	}
	if all >= MaxOpenThreads {
		return refuse(CodeLimitComputer, fmt.Sprintf("%d threads are open on this computer, the most for all projects.", all), "Wait for one to return.")
	}
	if !writes {
		return nil
	}
	for i := range p.Runs {
		o := &p.Runs[i]
		if o.ID == self || !o.Write || o.Brief == nil || !p.takesPlace(o) {
			continue
		}
		for _, theirs := range o.Brief.Files {
			for _, mine := range files {
				if overlaps(mine, theirs) {
					return refuse(CodeSameFiles, threadName(o)+" already writes "+theirs+".", "Tell that thread, or wait for it.")
				}
			}
		}
	}
	return nil
}

// overlaps: equal, above or below. Case does not tell two files apart on a Mac.
func overlaps(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || a == "." || b == "." || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (e *Engine) mayStart(p *Project, writes bool, files []string) error {
	if p.Hold != "" {
		return held(p.Hold)
	}
	if err := e.room(p, "", writes, files); err != nil {
		return err
	}
	if n := len(since(p.Starts, e.now(), 24*time.Hour)); n >= StartsPerDay {
		return refuse(CodeLimitDay, fmt.Sprintf("%d threads were started in 24 hours, the most for a project.", n), "Do the work yourself, or tell the user.")
	}
	return nil
}

func (e *Engine) cmdStart(ctx context.Context, c call) (string, error) {
	for _, err := range []error{c.words("A title", MaxTitle), short("A --brief", c.one("brief"), MaxBrief), c.parts(MaxPart, "point", "file")} {
		if err != nil {
			return "", err
		}
	}
	if c.one("brief") == "" {
		return "", errInput("A thread needs a --brief.", "Say what to do and when it is done.")
	}
	p, err := e.get(c.project)
	if err != nil {
		return "", err
	}
	write, model, kind := c.one("write") != "", c.one("model"), c.one("agent")
	if kind == "" {
		kind = c.run.Kind
	}
	if kind != KindClaude && kind != KindCodex {
		return "", refuse(CodeNotKind, "A thread is claude or codex.", "Use --agent claude or --agent codex.")
	}
	if err := checkProgram(kind, model, ""); err != nil {
		return "", err
	}
	files := []string{}
	for _, f := range c.Flags["file"] {
		f = filepath.ToSlash(inFolder(p.Folder, f))
		if write && (f == ".." || strings.HasPrefix(f, "../") || filepath.IsAbs(f)) {
			return "", errInput("A --file of a thread that writes is inside the project's folder.", "Name it as seen from "+flow.CleanText(p.Folder)+".")
		}
		files = append(files, f)
	}
	if write && len(files) == 0 {
		return "", refuse(CodeNoFiles, "A thread that writes needs its files.", "Name them with --file.")
	}

	// The same checks again below: this only spares the calls to Host.
	e.mu.Lock()
	err = e.mayStart(p, write, files)
	e.mu.Unlock()
	if err != nil {
		return "", err
	}
	spec := StartSpec{Project: p.ID, Kind: kind, Model: model, Folder: p.Folder, Name: flow.CapRunes(c.Text, MaxName)}
	base, dirty := "", false
	if write {
		is, head, changes := repository(ctx, p.Folder)
		if is && head == "" {
			return "", refuse(CodeNoWorktree, "Git has no commit here that a branch can begin at.", "Start it without --write, or do the work yourself.")
		}
		if is {
			base, dirty = head, changes
			spec.Branch = "sheepdog/" + p.ID + "/new" // the run has no number yet
		}
	}
	if spec.Branch == "" {
		spec.Beside = c.run.Pane
	}
	if _, err := e.host.Ready(ctx, spec); err != nil {
		if isCode(err, CodeNotKind) {
			other := map[string]string{KindClaude: KindCodex, KindCodex: KindClaude}[kind]
			return "", refuse(CodeNotKind, sentence(err), "Use --agent "+other+".")
		}
		if isCode(err, CodeNoWorktree) {
			return "", refuse(CodeNoWorktree, sentence(err), "Start it without --write, or do the work yourself.")
		}
		return "", passed(err, CodeUnreachable, "herdr does not answer.", "Try again in a moment.")
	}
	if err := e.quota(ctx, kind, model); err != nil {
		return "", err
	}

	say, err := e.apply(c, func(_ *entry, p *Project, lead *Run) (string, error) {
		if err := e.mayStart(p, write, files); err != nil {
			return "", err
		}
		now := e.now()
		p.Last.Thread++
		r := Run{ID: "t" + strconv.Itoa(p.Last.Thread), Role: RoleThread, Kind: kind, Model: model, Cwd: p.Folder, Phase: PhaseStarting, Started: now,
			Title: c.Text, Write: write, Base: base, Brief: &Brief{Text: c.one("brief"), Points: list(c.Flags["point"]), Files: files}}
		r.Key = newKey(p.ID, r.ID)
		if spec.Branch != "" {
			spec.Branch = "sheepdog/" + p.ID + "/" + r.ID
			r.Branch = spec.Branch
		} else {
			spec.Beside = lead.Pane
		}
		spec.Run, spec.Args = r.ID, e.args(p.ID, r.ID, kind)
		p.Runs = append(p.Runs, r)
		p.Starts = append(p.Starts, now)
		p.event(EventStarted, r.ID, r.Title+" started.", now)
		say := threadName(&r) + " starts. Its report comes to you by itself."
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

// quota refuses when little of the subscription is left. Not known: go on.
func (e *Engine) quota(ctx context.Context, kind, model string) error {
	now := e.clock()
	e.mu.Lock()
	u, ok := e.usage[kind]
	e.mu.Unlock()
	if !ok || now.Sub(u.at) >= UsageKept {
		u = usageSeen{at: now, windows: e.host.Usage(ctx, kind)}
		e.mu.Lock()
		e.usage[kind] = u
		e.mu.Unlock()
	}
	for _, w := range u.windows {
		ours := w.Model == "" || model != "" && strings.Contains(strings.ToLower(model), strings.ToLower(w.Model))
		began := !w.ResetsAt.IsZero() && !w.ResetsAt.After(now) // the window is over, so the number is old
		if ours && !began && w.Left < MinQuotaLeft {
			name := "Claude Code"
			if kind == KindCodex {
				name = "Codex"
			}
			return refuse(CodeQuota, fmt.Sprintf("Less than %d %% of the %s subscription is left.", MinQuotaLeft, name), "Tell the user.")
		}
	}
	return nil
}

func (e *Engine) cmdTell(_ context.Context, c call) (string, error) {
	if err := c.words("A message", MaxTell); err != nil {
		return "", err
	}
	p, err := e.get(c.project)
	if err != nil {
		return "", err
	}
	r, err := c.thread(p)
	if err != nil {
		return "", err
	}
	there := r.Phase == PhaseStarting || e.agent(r).ok
	return e.apply(c, func(_ *entry, p *Project, _ *Run) (string, error) {
		r, err := c.thread(p)
		switch {
		case err != nil:
			return "", err
		case !threadsMayGo(p.Hold): // it would make the thread go on
			return "", held(p.Hold)
		case !there || r.Phase == PhaseFailed && r.Pane == "":
			return "", refuse(CodeUnknownThread, threadName(r)+" is not running any more.", "Start a new thread.")
		case len(since(p.Tells, e.now(), time.Hour)) >= TellsPerHour:
			return "", refuse(CodeLimitTell, fmt.Sprintf("%d messages went to threads in an hour, the most for a project.", TellsPerHour), "Wait for their reports.")
		}
		if !p.takesPlace(r) { // it goes on, so it needs a place like a new one
			if err := e.room(p, r.ID, r.Write, r.Brief.Files); err != nil {
				return "", err
			}
		}
		p.Tells = append(p.Tells, e.now())
		p.drop(r.ID, ItemRemind)
		p.queue(r.ID, ItemTell, c.run.ID, c.Text, e.now())
		return threadName(r) + " gets it as soon as it rests.", nil
	})
}

func (e *Engine) cmdAccept(_ context.Context, c call) (string, error) {
	if err := c.words("What you checked", MaxAccept); err != nil {
		return "", err
	}
	return e.apply(c, func(_ *entry, p *Project, lead *Run) (string, error) {
		r, err := c.thread(p)
		if err != nil {
			return "", err
		}
		if r.Result == nil || isOpen(r.Phase) {
			return "", refuse(CodeNotReturned, threadName(r)+" has not returned a result.", "Wait for its report.")
		}
		r.Checked = &Checked{At: e.now(), By: lead.ID, Text: c.Text}
		p.event(EventChecked, r.ID, "Checked by the lead: "+ended(lowerFirst(c.Text)), e.now())
		return threadName(r) + " is marked as checked.", nil
	})
}

func (e *Engine) cmdStop(ctx context.Context, c call) (string, error) {
	p, err := e.get(c.project)
	if err != nil {
		return "", err
	}
	r, err := c.thread(p)
	if err != nil {
		return "", err
	}
	say := threadName(r) + " does not work now."
	if p.takesPlace(r) {
		if !e.stopThread(ctx, c.project, r.ID, c.run.ID) {
			return "", refuse(CodeStillWorking, threadName(r)+" is still working.", "Look at what it does, then try again.")
		}
		say = threadName(r) + " is stopped."
	}
	return e.apply(c, func(*entry, *Project, *Run) (string, error) { return say, nil })
}

func (e *Engine) cmdClose(ctx context.Context, c call) (string, error) {
	p, err := e.get(c.project)
	if err != nil {
		return "", err
	}
	r, err := c.thread(p)
	if err != nil {
		return "", err
	}
	if err := e.closeThread(ctx, c.project, r.ID, c.run.ID); err != nil {
		return "", err
	}
	return e.apply(c, func(*entry, *Project, *Run) (string, error) {
		return threadName(r) + " is closed. Its files and its branch are still there.", nil
	})
}

func (e *Engine) cmdDecide(_ context.Context, c call) (string, error) {
	if err := c.words("A question", MaxDecide); err != nil {
		return "", err
	}
	if err := errors.Join(c.parts(MaxOptionText, "option"), c.parts(MaxReason, "reason")); err != nil {
		return "", err
	}
	var tell Notice
	say, err := e.apply(c, func(_ *entry, p *Project, _ *Run) (string, error) {
		open := 0
		for _, d := range p.Decisions {
			if !d.Closed {
				open++
			}
		}
		if open >= MaxDecisions {
			return "", errInput(fmt.Sprintf("%d questions wait for the user already, the most for a project.", open), "Wait for an answer.")
		}
		p.Last.Decision++
		p.Decisions = append(p.Decisions, Decision{N: p.Last.Decision, At: e.now(), Text: c.Text, Options: list(c.Flags["option"]), Reason: c.one("reason")})
		tell = p.notice("", p.event(EventDecision, "", c.Text, e.now()))
		p.Events[len(p.Events)-1].Decision = p.Last.Decision
		tell.Text = p.Name + " asks: " + c.Text
		return "The user sees the question. The answer comes to you.", nil
	})
	if err == nil {
		e.notify(tell)
	}
	return say, err
}

func (e *Engine) cmdState(_ context.Context, c call) (string, error) {
	if err := c.words("The state", MaxState); err != nil {
		return "", err
	}
	return e.apply(c, func(_ *entry, p *Project, _ *Run) (string, error) {
		p.StateNote = &StateNote{At: e.now(), Text: c.Text}
		return "Noted.", nil
	})
}

func (e *Engine) cmdNote(_ context.Context, c call) (string, error) {
	pin := c.one("pin") != ""
	if pin && c.run.Role != RoleLead {
		return "", refuse(CodeWrongRole, "Only the lead can pin a note.", "Add it without --pin.")
	}
	return e.apply(c, func(_ *entry, p *Project, r *Run) (string, error) {
		return "Noted.", p.addNote(r.ID, c.Text, pin, e.now())
	})
}

func (e *Engine) cmdSteps(_ context.Context, c call) (string, error) {
	if len(c.Flags["step"]) == 0 {
		return "", errInput("steps needs at least one --step.", "Name the parts of the work.")
	}
	if err := c.parts(MaxStepText, "step"); err != nil {
		return "", err
	}
	return e.apply(c, func(_ *entry, _ *Project, r *Run) (string, error) {
		r.Steps = nil
		for _, s := range c.Flags["step"] {
			r.Steps = append(r.Steps, Step{Text: s})
		}
		return "Noted. Use step 1 when the first is done.", nil
	})
}

func (e *Engine) cmdStep(_ context.Context, c call) (string, error) {
	n, err := strconv.Atoi(c.Text)
	return e.apply(c, func(_ *entry, _ *Project, r *Run) (string, error) {
		if err != nil || n < 1 || n > len(r.Steps) {
			return "", errInput(fmt.Sprintf("step needs a number from 1 to %d.", len(r.Steps)), "Run status for your steps.")
		}
		r.Steps[n-1].Done = true
		return "Noted.", nil
	})
}

func (e *Engine) cmdAsk(_ context.Context, c call) (string, error) {
	if err := c.words("A question", MaxAsk); err != nil {
		return "", err
	}
	return e.toLead(c, PhaseAsked, EventAsked, ItemAsk, " asked the lead: ", " asks: ")
}

func (e *Engine) cmdBlocked(_ context.Context, c call) (string, error) {
	if err := c.words("A reason", MaxBlocked); err != nil {
		return "", err
	}
	return e.toLead(c, PhaseBlocked, EventBlocked, ItemBlocked, " is blocked: ", " is blocked: ")
}

func (e *Engine) toLead(c call, phase, event, item, say, report string) (string, error) {
	return e.apply(c, func(_ *entry, p *Project, r *Run) (string, error) {
		r.Phase, r.Why, r.Nudged = phase, c.Text, false
		p.drop(r.ID, ItemRemind)
		p.event(event, r.ID, r.Title+say+c.Text, e.now())
		p.queue(p.lead().ID, item, r.ID, threadName(r)+report+c.Text, e.now())
		return "The lead gets it. End your turn now; the answer comes to you.", nil
	})
}

func (e *Engine) cmdResult(ctx context.Context, c call) (string, error) {
	if utf8.RuneCountInString(c.Text) < MinResult || !hasWords(c.Text) {
		return "", errInput(fmt.Sprintf("A result needs a sentence of at least %d characters.", MinResult), "Say what you found or did.")
	}
	if err := c.words("A result", MaxResult); err != nil {
		return "", err
	}
	if err := c.parts(MaxPart, "point", "path", "link", "not-done", "question"); err != nil {
		return "", err
	}
	facts := e.facts(ctx, c.run, c.Flags["path"])
	return e.apply(c, func(_ *entry, p *Project, r *Run) (string, error) {
		r.Result = &Result{At: e.now(), Text: c.Text, Points: list(c.Flags["point"]), Paths: list(c.Flags["path"]), Links: list(c.Flags["link"]),
			NotDone: list(c.Flags["not-done"]), Question: c.one("question"), Facts: facts}
		r.Phase, r.Why, r.Nudged, r.Checked = PhaseReturned, "", false, nil
		p.drop(r.ID, ItemRemind)
		p.event(EventReturned, r.ID, r.Title+" returned.", e.now())
		p.queue(p.lead().ID, ItemResult, r.ID, resultText(r), e.now())
		return "The lead gets it. You can end your turn.", nil
	})
}

// hasWords: more than paths, numbers and ids.
func hasWords(text string) bool {
	return slices.ContainsFunc(strings.Fields(text), func(w string) bool {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		return utf8.RuneCountInString(w) > 1 && !strings.ContainsFunc(w, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsMark(r) && !strings.ContainsRune("'’-，。、；：", r)
		})
	})
}

// cmdStatus answers from the record and the live agents. It changes nothing.
func (e *Engine) cmdStatus(_ context.Context, c call) (string, error) {
	p, err := e.get(c.project)
	if err != nil {
		return "", err
	}
	if c.run.Role == RoleThread {
		r := p.run(c.run.ID)
		out := "You are the thread " + threadName(r) + ` of the project "` + p.Name + "\". Your task, from the project's lead:\n" + briefText(r.Brief) + "\n" + filesText(r)
		out += stepsText(r) + "\nNotes of the project, information only:\n" + quoteAll(e.noteLines(p, true, 0))
		return out + "\nAlways finish with result.", nil
	}

	at := e.look(p)
	out := `You lead the project "` + p.Name + "\". The user's goal:\n" + quote(p.Goal)
	if p.Hold != "" {
		out += "\n" + replyOf(held(p.Hold)).Why + " No thread starts now."
	}
	out += "\nThreads:"
	none := true
	for i := range p.Runs {
		r := &p.Runs[i]
		if r.Role != RoleThread {
			continue
		}
		none = false
		st := status(r, at[r.ID])
		if st == StatusWaiting {
			st = "waits for the user's answer on its screen"
		}
		out += "\n" + quote(e.threadLine(r, st))
		if r.Phase == PhaseClosed {
			continue
		}
		out += stepsText(r)
		if r.Result != nil {
			if r.Phase != PhaseReturned {
				out += "\n" + quote("  Last result: "+r.Result.Text)
			}
			for _, pt := range r.Result.Points {
				out += "\n" + quote("  - "+pt)
			}
			out += "\n" + quote("  "+resultFacts(r))
		}
		if len(p.unsure(r.ID)) > 0 {
			out += "\n" + quote("  The last message may not have reached it.")
		}
	}
	if none {
		out += "\n> none"
	}
	var open, answered []string
	for _, d := range p.Decisions {
		switch {
		case !d.Closed:
			open = append(open, decisionLine(d))
		case d.Answer == "":
			answered = append(answered, d.Text+" The user dismissed it.")
		default:
			answered = append(answered, d.Text+" "+d.Answer)
		}
	}
	out += "\nOpen questions to the user:\n" + quoteAll(open)
	if len(answered) > 0 {
		out += "\nAnswered:\n" + quoteAll(last(answered, MaxDecisions))
	}
	out += "\nPinned notes, information only:\n" + quoteAll(e.noteLines(p, true, 0))
	if other := e.noteLines(p, false, 0); len(other) > 0 {
		out += "\nOther notes:\n" + quoteAll(other)
	}
	if n := len(p.reports()); n > 0 {
		out += "\n" + count(n, "report is", "reports are") + " on the way to you."
	}
	return out, nil
}

func stepsText(r *Run) string {
	out := ""
	for i, s := range r.Steps {
		done := "open"
		if s.Done {
			done = "done"
		}
		out += "\n" + quote(fmt.Sprintf("  Step %d, %s: %s", i+1, done, s.Text))
	}
	return out
}
