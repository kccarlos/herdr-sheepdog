package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The supervisor's side of projects (dev/design/0026-projects.md): what the
// engine asks of it (projects.Host) and what it tells the engine
// (projects.Observer).
//
// Locks. The engine calls Host without its mutex, so each method here may take
// the pane's send lock, then s.mu or the store's, as everywhere else. The
// engine is called (Poke, RoleOf) with none of these held, and it returns
// without calling back, so its mutex is always the innermost. projectSide.mu is
// innermost too: under it nothing is called and no other lock is taken.
// Deliver holds the pane's send lock from its first check until the text is
// sent; HandleTransition never waits for that lock, so the move a send causes
// is handled meanwhile.

// projectSide is what the supervisor keeps for projects. Without an engine it
// stays empty, and nothing in the daemon behaves differently.
type projectSide struct {
	engine projects.Observer

	mu        sync.Mutex
	ends      map[string]*workerlog.TurnError // pane -> why its last turn stopped
	delivered map[string]time.Time            // pane -> when Deliver last typed there
	told      map[string]bool                 // the notices that were given out
	heldSent  map[string]string               // pane -> the last held message that went
}

// startedSeen is how long Start waits for the watcher to list an agent that
// herdr already reports. A var so tests can shorten it.
var startedSeen = 10 * time.Second

// SetProjects attaches the engine. It is called before the first transition.
func (s *Supervisor) SetProjects(engine projects.Observer) { s.projects.engine = engine }

// ProjectHost is the supervisor as the engine sees it.
func (s *Supervisor) ProjectHost() projects.Host { return projectHost{s} }

type projectHost struct{ s *Supervisor }

func (s *Supervisor) poke(pane string) {
	if e := s.projects.engine; e != nil {
		e.Poke(pane)
	}
}

// projectRole is the role of the agent in pane, when it is of a project.
func (s *Supervisor) projectRole(pane string) (role string, ok bool) {
	if s.projects.engine == nil {
		return "", false
	}
	tag, ok := s.projects.engine.RoleOf(pane)
	return tag.Role, ok
}

// noteTurnEnd keeps why the turn in pane stopped, nil when it did not.
func (s *Supervisor) noteTurnEnd(pane string, stop *workerlog.TurnError) {
	p := &s.projects
	if p.engine == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if stop == nil {
		delete(p.ends, pane)
		return
	}
	if p.ends == nil {
		p.ends = map[string]*workerlog.TurnError{}
	}
	p.ends[pane] = stop
}

func (s *Supervisor) turnEnd(pane string) *workerlog.TurnError {
	s.projects.mu.Lock()
	defer s.projects.mu.Unlock()
	return s.projects.ends[pane]
}

func (s *Supervisor) noteDelivered(pane string) {
	p := &s.projects
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.delivered == nil {
		p.delivered = map[string]time.Time{}
	}
	p.delivered[pane] = s.cfg.Now()
}

// justDelivered: a delivery went to the agent so lately that it can still be
// listed as at rest. Its row does not say so, for it is no instruction of the
// user's.
func (s *Supervisor) justDelivered(pane string) bool {
	s.projects.mu.Lock()
	at, ok := s.projects.delivered[pane]
	s.projects.mu.Unlock()
	return ok && s.cfg.Now().Sub(at) < s.cfg.Debounce
}

// Agent implements projects.Host.
func (h projectHost) Agent(pane string) (projects.AgentNow, bool) {
	s := h.s
	row, ok := s.store.Get(pane)
	if !ok || row.Kind == "" {
		return projects.AgentNow{}, false
	}
	now := projects.AgentNow{
		Kind: row.Kind, State: row.State, Since: row.StateSince,
		Session: plainSession(row.SessionKind, row.SessionValue), Stop: s.turnEnd(pane), FirstSeen: row.FirstSeen,
	}
	for _, q := range s.store.Questions() {
		if q.PaneID == pane {
			now.Question = q.ID
			break
		}
	}
	held := s.store.HeldMessages()[pane]
	now.Held, now.HeldStays, now.HeldGoes = held.ID, held.Manual, held.Sending
	s.projects.mu.Lock()
	now.HeldSent = s.projects.heldSent[pane]
	s.projects.mu.Unlock()
	return now, true
}

// isRun: the agent in the run's terminal is the run's own. The user may have
// left it and started another there.
func isRun(row state.Agent, r projects.Run) bool {
	return row.Kind == r.Kind && (r.FirstSeen.IsZero() || row.FirstSeen.Equal(r.FirstSeen))
}

// runIsThere is isRun for the table as it is now.
func (s *Supervisor) runIsThere(r projects.Run) bool {
	row, ok := s.store.Get(r.Pane)
	return ok && isRun(row, r)
}

// noteHeldSent keeps which held message went, for the engine, which is poked
// once the message is gone too.
func (s *Supervisor) noteHeldSent(pane, id string) {
	p := &s.projects
	if p.engine == nil {
		return
	}
	p.mu.Lock()
	if p.heldSent == nil {
		p.heldSent = map[string]string{}
	}
	p.heldSent[pane] = id
	p.mu.Unlock()
}

// Deliver implements projects.Host: the checks of design 7.2, then the send of
// windowPrompt.
func (h projectHost) Deliver(ctx context.Context, r projects.Run, text string, owner bool) error {
	s := h.s
	text = strings.TrimSpace(text)
	if text == "" || len(text) > WindowMaxText {
		return fmt.Errorf("%w: the text must be 1 to %d bytes", ErrWindowInput, WindowMaxText)
	}
	ps := s.paneSend(r.Pane)
	if err := ps.LockCtx(ctx); err != nil {
		return err
	}
	row, err := s.mayDeliver(ctx, r)
	if err == nil {
		err = ctx.Err() // ended between the checks: nothing was typed yet
	}
	if err != nil {
		ps.Unlock()
		return err
	}
	note := ""
	if owner {
		note = clipNote(s.cfg.Redactor.String(ownersPart(text)))
	}
	s.noteDelivered(r.Pane)
	err = s.typePrompt(ctx, row, text, note)
	ps.Unlock()
	switch {
	case err == nil:
		if owner {
			s.tellTyped(aliasOr(state.Say(row)), note)
		}
		return nil
	case nothingTyped(err):
		return waitError(err)
	}
	return fmt.Errorf("%w: %w", projects.ErrUnsure, err)
}

// ownersPart is what the owner wrote of a delivery: reports may stand below it,
// from a line of Sheepdog's own on. The first text of a lead has that line on
// top, and only the goal in it is the owner's.
func ownersPart(text string) string {
	const mark = "[sheepdog "
	if strings.HasPrefix(text, mark) {
		return "the goal of its project"
	}
	own, _, _ := strings.Cut(text, "\n"+mark)
	return strings.TrimSpace(own)
}

// waitError is the ErrWait of a refusal (nothingTyped).
func waitError(err error) error {
	switch {
	case errors.Is(err, ErrTerminalTyping):
		return projects.ErrWait{Code: projects.WaitTyping}
	case errors.Is(err, herdr.ErrAgentBlocked):
		return projects.ErrWait{Code: projects.WaitAsks}
	}
	return projects.ErrWait{Code: projects.WaitMenu}
}

// mayDeliver makes the checks of design 7.2 in their order and returns the
// agent's row, or the error that says what it waits for. Nobody waits beside a
// delivery, so it is stricter than windowPrompt: herdr is asked anew, and a
// screen that cannot be read or has no input line is not typed into. The caller
// holds the pane's send lock.
func (s *Supervisor) mayDeliver(ctx context.Context, r projects.Run) (state.Agent, error) {
	wait := func(code string) (state.Agent, error) { return state.Agent{}, projects.ErrWait{Code: code} }

	row, tracked := s.store.Get(r.Pane)
	if _, coordinator, ok := s.windowAgent(r.Pane, false); tracked && (!ok || coordinator) {
		return state.Agent{}, projects.ErrGone // the factory's
	}
	// The table is behind herdr by the watcher's pause, and a shell that the
	// agent left must get no text. down is told last, as the design has it.
	agents, err := s.herdr.ListAgents(ctx)
	down := err != nil
	i := slices.IndexFunc(agents, func(a herdr.AgentInfo) bool { return a.PaneID == r.Pane })
	var live herdr.State
	if down {
		if !tracked || !isRun(row, r) {
			return state.Agent{}, projects.ErrGone
		}
		live = row.State
	} else {
		if i < 0 || agents[i].Agent != "" && agents[i].Agent != r.Kind {
			return state.Agent{}, projects.ErrGone
		}
		live = agents[i].Status
	}
	if tracked && row.Kind == r.Kind && !isRun(row, r) {
		return state.Agent{}, projects.ErrGone // another one, of the same program
	}
	if !tracked || row.Kind != r.Kind || i >= 0 && agents[i].Agent == "" {
		return wait(projects.WaitBusy) // it starts, and the table will have it soon
	}

	if r.Session != "" {
		row = s.sessionNow(ctx, row)
		if is := plainSession(row.SessionKind, row.SessionValue); is != "" && is != r.Session {
			return state.Agent{}, projects.ErrSession
		}
	}
	if row.State == herdr.StateBlocked || live == herdr.StateBlocked {
		return wait(projects.WaitAsks)
	}
	if !s.rested(row) || !resting(state.Agent{State: live}) || s.justDelivered(r.Pane) {
		return wait(projects.WaitBusy)
	}
	if s.asks(r.Pane) || waitsUnread(row) {
		return wait(projects.WaitAsks)
	}
	if !down {
		if _, _, err := s.openMenu(ctx, row); err != nil {
			return state.Agent{}, waitError(err)
		}
		typed, line, err := s.inputNow(ctx, row)
		switch {
		case err != nil:
			down = true
		case !line:
			return wait(projects.WaitMenu)
		case typed:
			return wait(projects.WaitTyping)
		}
	}
	if _, held := s.store.HeldMessages()[r.Pane]; held {
		return wait(projects.WaitOwnerFirst)
	}
	if down || row.Unreachable {
		return wait(projects.WaitUnreachable)
	}
	return row, nil
}

// sessionNow looks which conversation the agent's program has open and returns
// the row with it: after /clear the table learns of it only at the next turn.
func (s *Supervisor) sessionNow(ctx context.Context, row state.Agent) state.Agent {
	if roots := s.paneRoots(ctx, row); roots.HasPID() {
		if _, err := s.cfg.WorkerLog.Resolve(workerSessionWithRoots(row, roots)); err == nil {
			s.syncDiscoveredSession(row.PaneID)
		}
	}
	if now, ok := s.store.Get(row.PaneID); ok {
		return now
	}
	return row
}

// inputNow reads whether the agent's screen has an input line, and unsent words
// in it. A herdr that gives no colours cannot tell words from a suggestion;
// herdr-core then waits for a pause in the typing itself (checkTypedInput).
func (s *Supervisor) inputNow(ctx context.Context, row state.Agent) (typed, line bool, err error) {
	read, err := s.herdr.Read(ctx, row.PaneID, herdr.SourceRecentUnwrapped, s.cfg.ReadLines)
	if err != nil {
		return false, false, err
	}
	line = herdr.Screens(row.Kind).TakesText(read.Text)
	r, ok := s.herdr.(ANSIReader)
	if !ok {
		return false, line, nil
	}
	read, err = r.ReadANSI(ctx, row.PaneID, herdr.SourceVisible, 0)
	if errors.Is(err, ErrANSIUnavailable) {
		return false, line, nil
	}
	if err != nil {
		return false, false, err
	}
	typed, seen := herdr.UnsentInput(read.Text)
	return typed, line || seen, nil
}

// Interrupt implements projects.Host. An agent at rest gets no key: there a
// Ctrl-C is the first half of "exit".
func (h projectHost) Interrupt(ctx context.Context, r projects.Run) (bool, error) {
	s, pane := h.s, r.Pane
	if !s.runIsThere(r) {
		return false, projects.ErrGone
	}
	s.keepHeld(ctx, pane)
	// A text on its way goes first: its turn is the one to stop.
	ps := s.paneSend(pane)
	if err := ps.LockCtx(ctx); err != nil {
		return false, err
	}
	ps.Unlock()
	row, ok := s.store.Get(pane)
	if !ok || !isRun(row, r) {
		return false, projects.ErrGone
	}
	over, err := s.waitTurnOver(ctx, pane, func(over bool) bool { return !over })
	if over || err != nil {
		return over, err
	}
	if resting, err := s.turnOver(ctx, pane); resting || err != nil {
		return false, err // text went to it, and no turn was seen
	}
	if !s.runIsThere(r) {
		return false, projects.ErrGone
	}
	echo, err := brainHost{s}.Interrupt(ctx, pane)
	if err != nil {
		return false, err
	}
	s.tellBrain(fmt.Sprintf("%s's turn was stopped for its project: %s", aliasOr(state.Say(row)), echo))
	// The echo is not enough: for an agent at a question it says "stopped" as
	// soon as the key is sent.
	return s.waitTurnOver(ctx, pane, func(bool) bool { return false })
}

// waitTurnOver waits up to Config.interruptCheck until pane's turn is over. An
// agent at rest whose turn for the last text was not seen yet may be about to
// begin it. enough ends the wait early, by what herdr says now.
func (s *Supervisor) waitTurnOver(ctx context.Context, pane string, enough func(over bool) bool) (bool, error) {
	for deadline := time.Now().Add(s.cfg.interruptCheck); ; {
		over, err := s.turnOver(ctx, pane)
		if err != nil {
			return false, err
		}
		if over && !s.turnToCome(pane) {
			return true, nil
		}
		if enough(over) || time.Now().After(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(interruptPoll):
		}
	}
}

// turnToCome: text went to the agent within the pause against flicker, and it
// has not moved since.
func (s *Supervisor) turnToCome(pane string) bool {
	row, ok := s.store.Get(pane)
	if !ok {
		return false
	}
	s.projects.mu.Lock()
	sent := s.projects.delivered[pane]
	s.projects.mu.Unlock()
	if row.CurrentTask != "" && row.LastInteraction != nil && row.LastInteraction.After(sent) {
		sent = *row.LastInteraction
	}
	return s.cfg.Now().Sub(sent) < s.cfg.Debounce && !row.StateSince.After(sent)
}

// turnOver asks herdr whether no turn runs in pane: its agent is at rest, or
// gone.
func (s *Supervisor) turnOver(ctx context.Context, pane string) (bool, error) {
	agents, err := s.herdr.ListAgents(ctx)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(agents, func(a herdr.AgentInfo) bool { return a.PaneID == pane })
	return i < 0 || resting(state.Agent{State: agents[i].Status}), nil
}

// Close implements projects.Host. An agent that is gone is closed already; what
// runs in its terminal since is not the project's.
func (h projectHost) Close(ctx context.Context, r projects.Run) error {
	if !h.s.runIsThere(r) {
		return nil
	}
	name, err := h.s.closePane(ctx, r.Pane, "project")
	if errors.Is(err, herdr.ErrPaneNotFound) {
		return nil
	}
	if err == nil {
		h.s.tellBrain(fmt.Sprintf("%s was closed for its project", name))
	}
	return err
}

// Ready implements projects.Host.
func (h projectHost) Ready(ctx context.Context, spec projects.StartSpec) (string, error) {
	s := h.s
	unreachable := &factory.Refusal{Code: projects.CodeUnreachable, Why: "herdr does not answer.", Fix: "Try again in a moment."}
	sp, ok := s.herdr.(Spawner)
	if !ok {
		return "", unreachable
	}
	if spec.Model != "" && !spawnModel.MatchString(spec.Model) {
		return "", &factory.Refusal{Code: projects.CodeBadInput, Why: fmt.Sprintf("%q is not a model name.", spec.Model), Fix: "Use letters, digits and . _ : / - only."}
	}
	if spec.Effort != "" && !slices.Contains(effortChoices[spec.Kind], spec.Effort) {
		return "", &factory.Refusal{Code: projects.CodeBadInput, Why: fmt.Sprintf("%q is not an effort level of %s.", spec.Effort, state.KindWord(spec.Kind))}
	}
	kinds, err := s.InstalledKinds(ctx)
	if err != nil {
		return "", unreachable
	}
	if !slices.Contains(brain.SpawnKinds, spec.Kind) || !slices.Contains(kinds, spec.Kind) {
		return "", &factory.Refusal{Code: projects.CodeNotKind, Why: state.KindWord(spec.Kind) + " is not installed on this computer.", Fix: "Install it, or choose another program."}
	}
	snap, err := sp.Snapshot(ctx)
	if err != nil {
		return "", unreachable
	}
	dir, reason, err := resolveSpawnDir(spec.Folder, s.spawnDirs(snap), s.cfg.ProjectRoots)
	if err != nil {
		return "", &factory.Refusal{Code: projects.CodeFolder, Why: plainWhy(s.userDirError(reason, spec.Folder, err))}
	}
	if spec.Branch == "" {
		return dir.Path, nil
	}
	_, can := s.herdr.(WorktreeCreator)
	if c, ok := s.herdr.(interface{ CanWorktree() bool }); ok {
		can = c.CanWorktree()
	}
	if !can {
		err = errors.New("This herdr cannot make worktrees.") //nolint:staticcheck // a sentence for a person
	} else {
		_, err = worktreeRefusal(ctx, dir, spec.Branch)
	}
	if err != nil {
		return "", &factory.Refusal{Code: projects.CodeNoWorktree, Why: plainWhy(err)}
	}
	return dir.Path, nil
}

// plainWhy is err without the words that only sort it.
func plainWhy(err error) string {
	why := err.Error()
	for _, sort := range []error{brain.ErrNotPermitted, ErrUserAction} {
		why = strings.TrimPrefix(why, sort.Error()+": ")
	}
	return why
}

// startError is a failed start in words for a person.
type startError struct{ error }

func (e startError) Error() string { return plainWhy(e.error) }
func (e startError) Unwrap() error { return e.error }

// Start implements projects.Host. It returns when the agent is ready, or asks
// its first question.
func (h projectHost) Start(ctx context.Context, spec projects.StartSpec) (projects.Started, error) {
	spec.Name = projectName(spec.Name)
	res, err := h.s.UserNewAgent(ctx, NewAgentRequest{
		Kind: spec.Kind, Model: spec.Model, Effort: spec.Effort, Dir: spec.Folder, NewSpace: true,
		Worktree: spec.Branch, Name: spec.Name, project: &spec,
	})
	return h.started(ctx, res, err)
}

// Reopen implements projects.Host. A lead opens by the rules of Open again. A
// thread opens in its own folder only, with the arguments of its first start:
// its model, its effort and the Args of the engine, which are not in the record.
func (h projectHost) Reopen(ctx context.Context, r projects.Run) (projects.Started, error) {
	spec := threadSpec(r)
	thread := r.Role == projects.RoleThread
	if !thread {
		spec = projects.StartSpec{Project: spec.Project, Run: r.ID, Args: r.Args}
	}
	res, err := NewAgentResult{}, error(nil)
	if thread {
		_, err = threadDir(ctx, spec)
	}
	if err == nil {
		res, err = h.s.reopen(ctx, r.Session, false, &spec)
	}
	got, err := h.started(ctx, res, err)
	if err != nil {
		return got, reopenError(r.Kind, err)
	}
	return got, nil
}

// reopenError gives a failed Reopen its code and its words for a thread. The
// lead's Open again shows those of err.
func reopenError(kind string, err error) error {
	out := projects.ErrReopen{Code: projects.CodeStartFailed, Err: err}
	var refused *factory.Refusal
	var reason *ReasonError
	why := ""
	if errors.As(err, &reason) {
		why = reason.Reason
	}
	switch {
	case errors.As(err, &refused):
		out.Code, out.Why = refused.Code, refused.Why
	case errors.Is(err, errOtherFolder):
		out.Code, out.Why = projects.CodeFolder, projects.SayOtherFolder
	case errors.Is(err, ErrNoSuchEnded):
		out.Why = projects.SayNotKept
	case why == ReasonFolderGone:
		out.Code, out.Why = projects.CodeFolder, projects.PlaceGone(projects.Run{}).Why
	case why == ReasonNotInstalled:
		out.Code, out.Why = projects.CodeNotKind, state.KindWord(kind)+" is not installed on this computer."
	case errors.Is(err, errOneUnknown):
		out.Code = projects.CodeThreadOpen
		out.Why = "Another " + state.KindWord(kind) + " is open in this folder, and its conversation is not known. Close it and try again."
	case why == ReasonRunning:
		out.Code, out.Why = projects.CodeThreadOpen, projects.SayMayBeOpen
	default:
		out.Why = flow.CleanErr(err.Error())
		if r := []rune(out.Why); len(r) > 0 {
			out.Why = strings.ToUpper(string(r[:1])) + strings.TrimRight(string(r[1:]), ".") + "."
		}
	}
	return out
}

// started waits until the table has the new agent, so that Agent knows it when
// the engine asks next.
func (h projectHost) started(ctx context.Context, res NewAgentResult, err error) (projects.Started, error) {
	if err != nil {
		h.closeFailed(ctx, err)
		return projects.Started{}, startError{err}
	}
	for deadline := time.Now().Add(startedSeen); ; {
		row, ok := h.s.store.Get(res.PaneID)
		if ok && row.Kind != "" || ctx.Err() != nil || time.Now().After(deadline) {
			return projects.Started{Pane: res.PaneID, Cwd: cmp.Or(res.cwd, row.Cwd)}, nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(spawnPoll / 4):
		}
	}
}

// closeFailed closes the terminal a failed start left open: an agent that comes
// up there after all would work for no run and count against no limit.
func (h projectHost) closeFailed(ctx context.Context, err error) {
	var se *StartError
	c, ok := h.s.herdr.(Closer)
	if !ok || !errors.As(err, &se) || se.PaneID == "" {
		return
	}
	if err := c.ClosePane(ctx, se.PaneID); err != nil && !errors.Is(err, herdr.ErrPaneNotFound) {
		h.s.log.Log(logSource, "supervisor.close_error", se.PaneID, map[string]any{"via": "project", "error": err.Error()})
	}
}

// Hold implements projects.Host.
func (h projectHost) Hold(_ context.Context, pane, text string) (string, error) {
	id, err := h.s.hold(pane, text, false)
	var held HeldError
	switch {
	case errors.As(err, &held):
		err = &factory.Refusal{Code: projects.CodeMessageWaits, Why: held.Error()}
	case errors.Is(err, ErrWindowInput):
		err = &factory.Refusal{Code: projects.CodeBadInput, Why: "With what waits already the message is too long.", Fix: "Make it shorter."}
	case errors.Is(err, ErrNoSuchAgent):
		err = &factory.Refusal{Code: projects.CodeLeadGone, Why: "The lead is not running.", Fix: "Open it again or start a fresh one."}
	}
	return id, err
}

// Chat implements projects.Host.
func (h projectHost) Chat(ctx context.Context, r projects.Run, q workerlog.ChatQuery) (workerlog.ChatPage, error) {
	sess, err := h.recordOf(ctx, r)
	if err != nil {
		return workerlog.ChatPage{}, err
	}
	return h.s.chatOf(sess, q)
}

// Picture implements projects.Host.
func (h projectHost) Picture(ctx context.Context, r projects.Run, ref string) (workerlog.Picture, error) {
	sess, err := h.recordOf(ctx, r)
	if err != nil {
		return workerlog.Picture{}, err
	}
	return h.s.pictureOf(ctx, sess, ref)
}

// recordOf is the run's own session, whatever its terminal shows now. Only a
// run whose session is not known yet is looked for there.
func (h projectHost) recordOf(ctx context.Context, r projects.Run) (workerlog.Session, error) {
	if r.Session == "" {
		if !h.s.runIsThere(r) {
			return workerlog.Session{}, noMessage(reasonNoAgent)
		}
		return h.s.recordOf(ctx, r.Pane)
	}
	return workerlog.Session{Agent: r.Kind, Kind: herdr.SessionKindID, Value: r.Session, Cwd: r.Cwd}, nil
}

// Usage implements projects.Host. A window that has begun again since it was
// read says nothing about now.
func (h projectHost) Usage(ctx context.Context, kind string) []cli.UsageWindow {
	u, ok := h.s.querier.(interface {
		Usage(ctx context.Context, backend cli.Backend) ([]cli.UsageWindow, error)
	})
	if !ok || cli.Backend(kind) == cli.Agy { // whose limits are for groups of models
		return nil
	}
	now := h.s.cfg.Now()
	var out []cli.UsageWindow
	windows, _ := u.Usage(ctx, cli.Backend(kind)) // a failed run: not known
	for _, w := range windows {
		if w.ResetsAt.IsZero() || w.ResetsAt.After(now) {
			out = append(out, w)
		}
	}
	return out
}

// Notify implements projects.Host. It follows the mute of the lead's space and
// the chattiness, as the line of an agent does.
func (h projectHost) Notify(ctx context.Context, n projects.Notice) {
	s := h.s
	id := ""
	if n.Event != 0 {
		id = "project:" + n.Project + ":" + strconv.FormatInt(n.Event, 10)
		p := &s.projects
		p.mu.Lock()
		again := p.told[id]
		if p.told == nil {
			p.told = map[string]bool{}
		}
		p.told[id] = true
		p.mu.Unlock()
		if again {
			return
		}
	}
	text := s.cfg.Redactor.String(n.Text)
	if s.paneMuted(ctx, n.Pane) {
		s.log.Log(logSource, "supervisor.push_quiet", n.Pane, map[string]any{"project": n.Project, "event": n.Event, "reason": "space_muted"})
		return
	}
	if s.cfg.Notifier != nil {
		s.cfg.Notifier.Notify(push.Notification{
			EventID: id, PaneID: n.Pane, ProjectID: n.Project, Kind: push.KindProject,
			Agent: s.cfg.Redactor.String(n.Name), Text: text, NeedsYou: n.NeedsYou,
		})
	}
	kind, tags := pushDoneInvolved, map[string]any{"project": n.Project}
	if n.NeedsYou {
		kind, tags["needs_user"] = pushQuestion, true
	}
	s.pushIfTagged(kind, n.Pane, text, fromDaemon(tags))
}
