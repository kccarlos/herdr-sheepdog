package supervisor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/fsaccess"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The conversations that Claude Code and Codex had on this computer without
// Sheepdog, to go on with in herdr (dev/reference/ws-contract.md "Earlier
// conversations"). They are for the user's own screens: no model gets them,
// and no text of one is logged.

const (
	earlierMax = 30
	// earlierQuiet is how long nothing was written to a record before its
	// conversation is offered: it may be open in a terminal outside herdr,
	// and two programs must not write to one.
	earlierQuiet = 5 * time.Minute
)

// EarlierAgents lists the conversations that can be opened with UserReopen,
// the one written last first, as ended agents: Name is what it was about, and
// EndedAt when it was written last. Left out are those that an agent has open
// or Ended lists, and those in a folder where New agent would not start one.
func (s *Supervisor) EarlierAgents(ctx context.Context) ([]EndedAgent, error) {
	sp, ok := s.herdr.(Spawner)
	if !ok {
		return nil, errors.New("earlier conversations are not available here")
	}
	snap, err := sp.Snapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not list herdr's agents: %w", err)
	}
	open := s.sessionsInHerdr(ctx, snap)
	s.endedMu.Lock()
	for _, e := range s.readEndedLocked() {
		open.ids[e.ID] = true
	}
	s.endedMu.Unlock()
	access := fsaccess.NewSet()
	dirs, data := s.spawnDirsIn(snap, access), herdr.RealDir(s.cfg.DataDir)
	allowed := map[string]bool{}
	mayStart := func(cwd string) bool {
		may, known := allowed[cwd]
		if !known {
			if access.OK(cwd) {
				d, _, err := resolveSpawnDir(cwd, dirs, s.cfg.ProjectRoots)
				may = err == nil && (data == "" || !inside(d.Path, data)) // the factory's worktrees are there
			}
			allowed[cwd] = may
		}
		return may
	}
	list := s.cfg.WorkerLog.Earlier(ctx, workerlog.EarlierQuery{
		Before: s.cfg.Now().Add(-earlierQuiet), Max: earlierMax, Mask: s.cfg.Redactor.String,
		Keep: func(e workerlog.Earlier) bool {
			return resumeArgs(string(e.Format), e.ID) != nil && mayStart(e.Cwd) && !open.has(e) && !s.openElsewhere(e)
		},
	})
	out := make([]EndedAgent, 0, len(list))
	for _, e := range list {
		out = append(out, endedOf(e, e.Title))
	}
	return out, ctx.Err()
}

func endedOf(e workerlog.Earlier, name string) EndedAgent {
	return EndedAgent{ID: e.ID, Kind: string(e.Format), Name: name, Cwd: e.Cwd, EndedAt: e.Written}
}

// earlierToOpen finds the earlier conversation id anew, so that what it takes
// does not come from a client, and refuses one that may be open. It is called
// name, for what it was about must not get into the log.
func (s *Supervisor) earlierToOpen(ctx context.Context, id, name string) (EndedAgent, error) {
	if !sessionUUID.MatchString(id) {
		return EndedAgent{}, ErrNoSuchEnded
	}
	found := s.cfg.WorkerLog.Earlier(ctx, workerlog.EarlierQuery{ID: id, Max: 1, Mask: s.cfg.Redactor.String})
	if len(found) == 0 {
		return EndedAgent{}, ErrNoSuchEnded
	}
	sp, ok := s.herdr.(Spawner)
	if !ok {
		return EndedAgent{}, errors.New("starting an agent is not available here")
	}
	snap, err := sp.Snapshot(ctx)
	if err != nil {
		return EndedAgent{}, fmt.Errorf("could not list herdr's agents: %w", err)
	}
	e := found[0]
	switch {
	case s.sessionsInHerdr(ctx, snap).has(e) || s.openElsewhere(e):
		return EndedAgent{}, &ReasonError{Reason: ReasonRunning, Err: fmt.Errorf("%s is open already", name)}
	case !e.Written.Before(s.cfg.Now().Add(-earlierQuiet)):
		return EndedAgent{}, &ReasonError{Reason: ReasonRunning, Err: fmt.Errorf("%s was written to in the last %d minutes, so it may be open in a terminal. Close it there, wait %[2]d minutes and try again", name, int(earlierQuiet.Minutes()))}
	}
	return endedOf(e, name), nil
}

// openElsewhere reports whether a Claude Code outside herdr has e open, or a
// tap just opened it and its agent does not say so yet.
func (s *Supervisor) openElsewhere(e workerlog.Earlier) bool {
	s.endedMu.Lock()
	at, tapped := s.openedEarlier[e.ID]
	s.endedMu.Unlock()
	return tapped && s.cfg.Now().Sub(at) < earlierQuiet || e.Format == workerlog.FormatClaude && s.cfg.WorkerLog.ClaudeRuns(e.ID)
}

// herdrSessions is what the agents in herdr have open.
type herdrSessions struct {
	ids map[string]bool
	// unknown are the programs, each with its folder, whose session nobody can
	// tell: any of theirs there may be the one.
	unknown []programIn
	// silent are those whose process is known and does not tell: as a rule
	// nothing was said there yet, or what it resumed is not written to yet.
	silent []programIn
	// named are the sessions in the command lines of both, in any folder.
	named map[string]bool
}

type programIn struct{ kind, dir string }

func isIn(all []programIn, kind, dir string) bool {
	return slices.ContainsFunc(all, func(p programIn) bool { return p.kind == kind && sameDir(p.dir, dir) })
}

func (h herdrSessions) has(e workerlog.Earlier) bool {
	return h.ids[e.ID] || isIn(h.unknown, string(e.Format), e.Cwd)
}

// claudeSays is the session in the file of a Claude Code's process, "" when there
// is none, it cannot be read, or the program is another one.
func (s *Supervisor) claudeSays(kind string, roots workerlog.ProcessRoots) string {
	if kind != brain.SpawnClaude {
		return ""
	}
	return s.cfg.WorkerLog.ClaudeSession(roots)
}

// sessionsInHerdr is openSessions with the agents that have no row, which are
// the factory's, and with those that did not report a session: their processes
// tell.
func (s *Supervisor) sessionsInHerdr(ctx context.Context, snap herdr.Snapshot) herdrSessions {
	h := herdrSessions{ids: s.openSessions(), named: map[string]bool{}}
	for _, p := range snap.Panes {
		if p.Session != nil && p.Session.Value != "" {
			h.ids[plainSession(p.Session.Kind, p.Session.Value)] = true
			continue
		}
		row, ok := s.store.Get(p.PaneID)
		if ok && row.SessionValue != "" || hc.IsRemote(p.PaneID) || !slices.Contains(brain.SpawnKinds, p.Agent) {
			continue
		}
		row = state.Agent{PaneID: p.PaneID, Kind: p.Agent, Cwd: p.Cwd}
		info := s.paneProcess(ctx, row)
		roots := rootsFromProcessInfo(info)
		if roots.HasPID() {
			if res, err := s.cfg.WorkerLog.Resolve(workerSessionWithRoots(row, roots)); err == nil {
				h.ids[res.ID] = true
				continue
			}
			if id := s.claudeSays(p.Agent, roots); id != "" { // nothing was said in it yet
				h.ids[id] = true
				continue
			}
			h.silent = append(h.silent, programIn{p.Agent, p.Cwd})
		} else {
			h.unknown = append(h.unknown, programIn{p.Agent, p.Cwd})
		}
		for _, f := range info.ForegroundProcesses {
			for _, arg := range f.Argv {
				if sessionUUID.MatchString(arg) {
					h.named[strings.ToLower(arg)] = true
				}
			}
		}
	}
	return h
}
