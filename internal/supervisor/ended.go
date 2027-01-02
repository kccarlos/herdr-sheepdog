package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// Agents that ended, to open again with their conversation
// (dev/reference/ws-contract.md "Open again"). Only the user's own tap opens
// one: no model gets the list, and brain.SpawnRequest has no session.

// EndedAgent is an agent Sheepdog saw end. It is kept in
// <data_dir>/ended_agents.json and holds nothing of the conversation.
type EndedAgent struct {
	// ID is the program's own session id: it matched sessionUUID.
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Name is what the agent was called; Given is the name the user gave it,
	// which it gets back.
	Name    string    `json:"name"`
	Given   string    `json:"given,omitempty"`
	Cwd     string    `json:"cwd"`
	EndedAt time.Time `json:"ended_at"`
	// PhoneShell: it ran in a phone shell, so the shell's switch covers it.
	PhoneShell bool `json:"phone_shell,omitempty"`
}

const (
	endedMax  = 20
	endedKept = 14 * 24 * time.Hour
	// endedFlush is how long a program may still write to its record after its
	// terminal was closed.
	endedFlush = 10 * time.Second
)

// ErrNoSuchEnded is an id that is not in the list (a 404).
var ErrNoSuchEnded = errors.New("this agent is no longer in the list")

// resumeArgs are the arguments that open session id again, nil for a kind
// that has no option we know, or an id that is not one:
//
//   - claude --resume <id>: code.claude.com/docs/en/sessions;
//   - codex resume <id>: ResumeCommand in codex-rs/cli/src/main.rs of
//     github.com/openai/codex.
func resumeArgs(kind, id string) []string {
	if !sessionUUID.MatchString(id) {
		return nil
	}
	switch kind {
	case brain.SpawnClaude:
		return []string{"--resume", id}
	case brain.SpawnCodex:
		return []string{"resume", id}
	}
	return nil
}

// plainSession is the session id of a herdr session: itself, or the end of
// the name of its transcript.
func plainSession(kind, value string) string {
	if kind == herdr.SessionKindPath {
		stem := strings.TrimSuffix(filepath.Base(value), ".jsonl")
		return stem[max(0, len(stem)-36):]
	}
	return value
}

// SetPhoneShells tells the supervisor which panes are phone shells. It is
// called before the first transition.
func (s *Supervisor) SetPhoneShells(is func(paneID string) bool) { s.phoneShell = is }

// markPhoneShell notes on the row that its pane is a phone shell, while that
// can still be known.
func (s *Supervisor) markPhoneShell(row state.Agent) {
	if row.PaneID != "" && !row.PhoneShell && s.phoneShell != nil && s.phoneShell(row.PaneID) {
		_, _ = s.store.Update(row.PaneID, func(a *state.Agent) { a.PhoneShell = true })
	}
}

// rememberEnded lists the agent of row, which t ended, when it can be opened
// again: its session id and folder are known and its program kept a record.
// The factory's agents never get here (herdr.IsFactoryQuiet), and one on
// another computer has no folder here (hc.LocalCwd).
func (s *Supervisor) rememberEnded(row state.Agent, t herdr.Transition) {
	if row.Synthetic || row.Cwd == "" {
		return
	}
	kind, value := row.SessionKind, row.SessionValue
	if r := t.Session; r != nil && r.Value != "" && (value == "" || row.ReportedSession != "" && r.Value != row.ReportedSession) {
		kind, value = r.Kind, r.Value // reported since the row last changed
	}
	id := plainSession(kind, value)
	if resumeArgs(row.Kind, id) == nil {
		return
	}
	if _, err := s.cfg.WorkerLog.Resolve(workerlog.Session{Agent: row.Kind, Kind: herdr.SessionKindID, Value: id, Cwd: row.Cwd}); err != nil {
		return // nothing was said in it, so the program has nothing to open
	}
	e := EndedAgent{ID: id, Kind: row.Kind, Name: aliasOr(state.Say(row)), Given: row.Name, Cwd: row.Cwd, EndedAt: s.cfg.Now(), PhoneShell: row.PhoneShell}
	s.endedMu.Lock()
	err := s.writeEndedLocked(append([]EndedAgent{e}, without(s.readEndedLocked(), id)...))
	s.endedMu.Unlock()
	if err != nil {
		s.log.Log(logSource, "supervisor.ended_error", row.PaneID, map[string]any{"error": err.Error()})
		return
	}
	s.log.Log(logSource, "agent.ended", row.PaneID, map[string]any{"kind": row.Kind})
}

func without(list []EndedAgent, id string) []EndedAgent {
	return slices.DeleteFunc(slices.Clone(list), func(e EndedAgent) bool { return e.ID == id })
}

func (s *Supervisor) endedPath() string {
	if s.cfg.DataDir == "" {
		return ""
	}
	return filepath.Join(s.cfg.DataDir, "ended_agents.json")
}

// readEndedLocked is the list within its limits, newest first. Caller holds
// s.endedMu.
func (s *Supervisor) readEndedLocked() []EndedAgent {
	if p := s.endedPath(); p != "" && !s.endedRead {
		b, err := os.ReadFile(p)
		if err == nil {
			err = json.Unmarshal(b, &s.ended)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			s.ended = nil
			s.log.Log(logSource, "supervisor.ended_error", "", map[string]any{"error": err.Error()})
		}
	}
	s.endedRead = true
	s.ended = slices.DeleteFunc(s.ended, func(e EndedAgent) bool { return s.cfg.Now().Sub(e.EndedAt) > endedKept })
	s.ended = s.ended[:min(len(s.ended), endedMax)]
	return s.ended
}

func (s *Supervisor) writeEndedLocked(list []EndedAgent) error {
	s.ended = list[:min(len(list), endedMax)]
	p := s.endedPath()
	if p == "" {
		return nil
	}
	b, err := json.MarshalIndent(s.ended, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// EndedAgents lists the agents that can be opened again, newest first. One
// whose session runs in herdr is left out, and without shells (the phone
// shell's switch is off) one that ran in a phone shell, as its chat was.
func (s *Supervisor) EndedAgents(shells bool) []EndedAgent {
	s.endedMu.Lock()
	list := slices.Clone(s.readEndedLocked())
	s.endedMu.Unlock()
	if len(list) == 0 {
		return nil
	}
	runs := s.openSessions()
	return slices.DeleteFunc(list, func(e EndedAgent) bool { return runs[e.ID] || e.PhoneShell && !shells })
}

// openSessions are the sessions of the agents in herdr, and of those that
// share a terminal as of the last look.
func (s *Supervisor) openSessions() map[string]bool {
	runs := map[string]bool{}
	for _, a := range s.store.List() {
		runs[plainSession(a.SessionKind, a.SessionValue)] = true
	}
	s.sessions.mu.Lock()
	defer s.sessions.mu.Unlock()
	for _, c := range s.sessions.list {
		runs[c.SessionValue] = true
	}
	return runs
}

// UserReopen starts the program of an ended agent, or of an earlier
// conversation (earlier.go), again in its folder, with its conversation, as
// UserNewAgent starts a new one. A start that fails leaves it in the list.
// shells is as for EndedAgents.
func (s *Supervisor) UserReopen(ctx context.Context, id string, shells bool) (NewAgentResult, error) {
	return s.reopen(ctx, id, shells, nil)
}

// errOtherFolder: the conversation of a thread began in another folder than the
// thread, so its program would read and write there.
var errOtherFolder = errors.New("its conversation belongs to another folder")

// errOneUnknown: an agent of the same program is open in the thread's folder, and
// nobody can tell which conversation it has.
var errOneUnknown = errors.New("an agent in this folder does not say which conversation it has")

// reopen is UserReopen; project is set for the agent of one. With a Folder in it
// (a thread, threadSpec) the conversation must be of that program and folder, and
// the agent gets its name, model and effort again.
func (s *Supervisor) reopen(ctx context.Context, id string, shells bool, project *projects.StartSpec) (NewAgentResult, error) {
	s.endedMu.Lock()
	i := slices.IndexFunc(s.readEndedLocked(), func(e EndedAgent) bool { return e.ID == id })
	listed := i >= 0
	if listed && s.ended[i].PhoneShell && !shells {
		s.endedMu.Unlock()
		return NewAgentResult{}, ErrNoSuchEnded
	}
	e := EndedAgent{Name: "this conversation"}
	if listed {
		e = s.ended[i]
	}
	opening := s.reopening[id]
	if !opening {
		if s.reopening == nil {
			s.reopening = map[string]bool{}
		}
		s.reopening[id] = true
		defer func() {
			s.endedMu.Lock()
			delete(s.reopening, id)
			s.endedMu.Unlock()
		}()
	}
	s.endedMu.Unlock()

	if !listed && !opening {
		var err error
		if e, err = s.earlierToOpen(ctx, id, e.Name); err != nil {
			return NewAgentResult{}, err
		}
	}
	req := NewAgentRequest{Kind: e.Kind, Dir: e.Cwd, Name: e.Given, session: id, project: project}
	if project != nil && project.Folder != "" && !opening {
		if err := s.threadMayReopen(ctx, e, listed, project); err != nil {
			return NewAgentResult{}, err
		}
		req.Dir, req.Name, req.Model, req.Effort = project.Folder, project.Name, project.Model, project.Effort
	}
	if opening || s.openSessions()[id] || e.Kind == brain.SpawnClaude && s.cfg.WorkerLog.ClaudeRuns(id) {
		return NewAgentResult{}, &ReasonError{Reason: ReasonRunning, Err: fmt.Errorf("%s is open already", e.Name)}
	}
	if herdr.RealDir(e.Cwd) == "" {
		return NewAgentResult{}, &ReasonError{Reason: ReasonFolderGone, Err: fmt.Errorf("%w: the folder of %s is gone: %s", ErrUserAction, e.Name, e.Cwd)}
	}
	res, err := s.UserNewAgent(ctx, req)
	var re *ReasonError
	if errors.As(err, &re) && re.Reason == ReasonNotInstalled {
		kind := state.KindWord(e.Kind)
		return res, &ReasonError{Reason: ReasonNotInstalled, Err: fmt.Errorf("%w: %s is not installed on this computer. Install it, then open %s again", ErrUserAction, kind, e.Name)}
	}
	if err != nil {
		return res, err
	}
	s.endedMu.Lock()
	defer s.endedMu.Unlock()
	if !listed {
		if s.openedEarlier == nil {
			s.openedEarlier = map[string]time.Time{}
		}
		s.openedEarlier[id] = s.cfg.Now()
		return res, nil
	}
	if err := s.writeEndedLocked(without(s.readEndedLocked(), id)); err != nil {
		s.log.Log(logSource, "supervisor.ended_error", res.PaneID, map[string]any{"error": err.Error()})
	}
	return res, nil
}

// threadMayReopen refuses the conversation e for a thread when it is not the
// thread's, or when a second agent could write to it. The table is not
// enough for that: after a restart of Sheepdog a row may have no session. listed:
// e is in the list of ended agents.
func (s *Supervisor) threadMayReopen(ctx context.Context, e EndedAgent, listed bool, thread *projects.StartSpec) error {
	if e.Kind != thread.Kind {
		return ErrNoSuchEnded
	}
	if !sameDir(e.Cwd, thread.Folder) {
		return errOtherFolder
	}
	sp, ok := s.herdr.(Spawner)
	if !ok {
		return errors.New("starting an agent is not available here")
	}
	snap, err := sp.Snapshot(ctx)
	if err != nil {
		return fmt.Errorf("could not list herdr's agents: %w", err)
	}
	open := s.sessionsInHerdr(ctx, snap)
	running := open.ids[e.ID] || open.named[strings.ToLower(e.ID)]
	for _, rec := range s.cfg.WorkerLog.Earlier(ctx, workerlog.EarlierQuery{ID: e.ID, Max: 1, Mask: s.cfg.Redactor.String}) {
		if string(rec.Format) != thread.Kind || !sameDir(rec.Cwd, thread.Folder) {
			return errOtherFolder
		}
		// Somebody goes on with it in a terminal outside herdr.
		running = running || listed && rec.Written.After(e.EndedAt.Add(endedFlush)) && !rec.Written.Before(s.cfg.Now().Add(-earlierQuiet))
	}
	if running {
		return &ReasonError{Reason: ReasonRunning, Err: fmt.Errorf("%s is open already", e.Name)}
	}
	if isIn(open.unknown, e.Kind, thread.Folder) || isIn(open.silent, e.Kind, thread.Folder) {
		return &ReasonError{Reason: ReasonRunning, Err: errOneUnknown}
	}
	if _, err := s.cfg.WorkerLog.Resolve(workerlog.Session{Agent: e.Kind, Kind: herdr.SessionKindID, Value: e.ID, Cwd: e.Cwd}); err != nil {
		return ErrNoSuchEnded // it was in the list, and the program deleted it since
	}
	return nil
}

// noteResumed puts the session a start opened again on the agent's row, so
// that it is known also when the agent ends before its program reports it.
func (s *Supervisor) noteResumed(row state.Agent, kind, session string) {
	if session == "" || row.Kind != kind || row.SessionValue != "" {
		return
	}
	_, _ = s.store.Update(row.PaneID, func(a *state.Agent) {
		if a.SessionValue == "" {
			a.SessionSource, a.SessionKind, a.SessionValue = "sheepdog:"+kind, herdr.SessionKindID, session
		}
	})
}
