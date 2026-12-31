package supervisor

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The Claude Code sessions that share one terminal
// (dev/design/0025-sessions-in-one-terminal.md). They are for the user's own
// screens, to look at. They never enter the state table, so nothing that
// speaks of agents, notifies or acts on them can meet one.

const (
	// sessionsFresh is how long a look counts (Config.SessionsFresh), and
	// sessionsTimeout the most that one takes, herdr and the processes together.
	sessionsFresh   = 2 * time.Second
	sessionsTimeout = time.Second
	// sessionsStale is the age at which the last look is too old to hand out:
	// nobody was listening, so it can be days old.
	sessionsStale = 30 * time.Second

	sessionNameRunes = 40
)

// AgentSession is one session as a row beside the agents'. Its PaneID is its
// own id, and no terminal's.
type AgentSession struct {
	state.Agent
	// Terminal is the pane id of the terminal that carries it.
	Terminal string
	pid      int
	// waits: it asks the user something where it was started.
	waits bool
	// words are the user's first ones; final: they are not read again.
	words string
	final bool
}

// Group is where a list has the session. That it runs is known also when what
// it does is not.
func (c AgentSession) Group() attention.Group {
	if c.waits {
		return attention.GroupNeedsYou
	}
	if c.State == herdr.StateUnknown {
		return attention.GroupRunning
	}
	return attention.Classify(c.State, false, herdr.Marks{}).Group
}

// sessionList is the last look.
type sessionList struct {
	mu      sync.Mutex // never held during a look
	at      time.Time  // when it ended
	list    []AgentSession
	looking chan struct{} // closed when the look under way ends; nil without one
}

// Sessions lists the sessions of every terminal that only carries them, as of
// the last look. When that is getting old the next one begins and nobody
// waits; when it is stale, or there is none, the look is waited for.
func (s *Supervisor) Sessions() []AgentSession {
	s.freshen(context.Background())
	l := &s.sessions
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.looking == nil && time.Since(l.at) > s.cfg.SessionsFresh && s.track() {
		go func() {
			defer s.replies.Done()
			s.LookForSessions(context.Background())
		}()
	}
	return slices.Clone(l.list)
}

// Session is the one with this id, if it still runs.
func (s *Supervisor) Session(ctx context.Context, id string) (AgentSession, bool) {
	s.freshen(ctx)
	return findSession(s.Sessions(), id)
}

// freshen looks now when the last look is stale. A look takes at most
// sessionsTimeout.
func (s *Supervisor) freshen(ctx context.Context) {
	s.sessions.mu.Lock()
	stale := time.Since(s.sessions.at) > sessionsStale
	s.sessions.mu.Unlock()
	if stale {
		s.LookForSessions(ctx)
	}
}

func findSession(list []AgentSession, id string) (AgentSession, bool) {
	if i := slices.IndexFunc(list, func(c AgentSession) bool { return c.PaneID == id }); i >= 0 {
		return list[i], true
	}
	return AgentSession{}, false
}

// LookForSessions looks at the terminals now, unless somebody just did, and
// returns when the look has ended. What changed is logged as agent.attention.
func (s *Supervisor) LookForSessions(ctx context.Context) {
	l := &s.sessions
	l.mu.Lock()
	if under := l.looking; under != nil {
		l.mu.Unlock()
		select {
		case <-under:
		case <-ctx.Done():
		}
		return
	}
	if time.Since(l.at) <= s.cfg.SessionsFresh {
		l.mu.Unlock()
		return
	}
	done, was := make(chan struct{}), l.list
	l.looking = done
	l.mu.Unlock()

	// Others wait for this one, whoever asked first: only its own time ends it.
	lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sessionsTimeout)
	now := s.lookForSessions(lctx, was)
	cancel()

	l.mu.Lock()
	l.list, l.at, l.looking = now, time.Now(), nil
	l.mu.Unlock()
	s.noteSessions(was, now)
	close(done)
}

// lookForSessions is one look. What cannot be known now stays as it was.
func (s *Supervisor) lookForSessions(ctx context.Context, was []AgentSession) []AgentSession {
	pi, ok := s.herdr.(ProcessInspector)
	if !ok || s.noProcessInfo.Load() || !s.cfg.WorkerLog.MayCarrySessions() {
		return nil
	}
	var out []AgentSession
	keep := func(pane string) {
		for _, c := range was {
			if c.Terminal == pane {
				out = append(out, c)
			}
		}
	}
	var rows []state.Agent
	var roots []workerlog.ProcessRoots
	for _, row := range s.store.List() {
		if row.Kind != "" && row.Kind != string(workerlog.FormatClaude) || hc.IsRemote(row.PaneID) || row.Labels["sheepdog.project"] != "" {
			continue
		}
		info, err := pi.ProcessInfo(ctx, row.PaneID)
		if err != nil {
			keep(row.PaneID)
		} else if t := rootsFromProcessInfo(info); t.RemoteControl {
			rows, roots = append(rows, row), append(roots, t)
		}
	}
	carried, err := s.cfg.WorkerLog.Sessions(ctx, roots)
	for i, row := range rows {
		if err != nil {
			keep(row.PaneID)
			continue
		}
		for _, live := range carried[i] {
			if !live.Unread {
				c := s.sessionRow(row, live)
				if old, ok := findSession(was, c.PaneID); ok {
					c.words, c.final = old.words, old.final
				}
				if c.Title == "" {
					if !c.final {
						c.words, c.final = s.cfg.WorkerLog.FirstWords(live.ID, live.Cwd, s.cfg.Redactor.String)
						c.words = clipName(state.CleanTitle(c.words))
					}
					c.Title = c.words
				}
				out = append(out, c)
			} else if j := slices.IndexFunc(was, func(c AgentSession) bool { return c.Terminal == row.PaneID && c.pid == live.PID }); j >= 0 {
				out = append(out, was[j])
			}
		}
	}
	// Two processes can have one session open: one card, of the one that did something last.
	slices.SortStableFunc(out, func(a, b AgentSession) int {
		return cmp.Or(cmp.Compare(a.PaneID, b.PaneID), b.StateSince.Compare(a.StateSince))
	})
	out = slices.CompactFunc(out, func(a, b AgentSession) bool { return a.PaneID == b.PaneID })
	slices.SortStableFunc(out, func(a, b AgentSession) int {
		return cmp.Or(cmp.Compare(a.Terminal, b.Terminal), a.FirstSeen.Compare(b.FirstSeen), cmp.Compare(a.PaneID, b.PaneID))
	})
	names := map[string]int{}
	for _, c := range out {
		names[c.Title]++
	}
	for i := range out {
		c := &out[i]
		if c.Title == "" {
			c.Spoken = filepath.Base(cmp.Or(c.Cwd, "Claude")) + " " + shortID(c.SessionValue)
		} else if c.Spoken = c.Title; names[c.Title] > 1 {
			c.Spoken += " " + shortID(c.SessionValue)
		}
		c.Alias = c.Spoken
	}
	return out
}

// clipName cuts first words to what a card has room for.
func clipName(s string) string {
	if r := []rune(s); len(r) > sessionNameRunes {
		return strings.TrimSpace(string(r[:sessionNameRunes-1])) + "…"
	}
	return s
}

func shortID(id string) string { return id[:min(4, len(id))] }

// sessionStates are the words of Claude Code for what a session does. Its
// third, "waiting", is not one of them (AgentSession.waits).
var sessionStates = map[string]herdr.State{"busy": herdr.StateWorking, "idle": herdr.StateIdle}

func (s *Supervisor) sessionRow(row state.Agent, live workerlog.LiveSession) AgentSession {
	st, ok := sessionStates[live.Status]
	if !ok {
		st = herdr.StateUnknown
	}
	since := live.Since
	if since.IsZero() {
		since = live.Started
	}
	return AgentSession{Terminal: row.PaneID, pid: live.PID, waits: live.Status == "waiting", Agent: state.Agent{
		PaneID: row.PaneID + "." + live.ID, Kind: string(workerlog.FormatClaude),
		Workspace: row.Workspace, WorkspaceLabel: row.WorkspaceLabel,
		Title: state.CleanTitle(s.cfg.Redactor.String(live.Name)), Cwd: live.Cwd,
		State: st, StateSince: since, FirstSeen: live.Started,
		SessionSource: "pid:claude", SessionKind: herdr.SessionKindID, SessionValue: live.ID,
	}}
}

// noteSessions tells the clients to read the state again, by the event they
// know, for each session that began, ended or changed.
func (s *Supervisor) noteSessions(was, now []AgentSession) {
	note := func(id string, g attention.Group) {
		s.log.Log(logSource, "agent.attention", id, map[string]any{"group": g, "unread": false, "pinned": false, "turn": 0, "via": ViaSession})
	}
	for _, c := range now {
		if old, ok := findSession(was, c.PaneID); !ok || old.Group() != c.Group() || old.Spoken != c.Spoken {
			note(c.PaneID, c.Group())
		}
	}
	for _, c := range was {
		if _, ok := findSession(now, c.PaneID); !ok {
			note(c.PaneID, attention.GroupNotRunning)
		}
	}
}
