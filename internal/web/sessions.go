package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// The Claude Code sessions that share one terminal, as agents to look at
// (dev/reference/ws-contract.md "Sessions in one terminal").

// viewOnlySays is the whole answer to somebody who tries more.
const viewOnlySays = "Sheepdog can only show this session: it has no terminal of its own. Write to it where you started it."

// viewOnlyRoutes are the routes of an agent that serve a session too. Any
// other refuses it.
var viewOnlyRoutes = []string{
	"GET /api/agents/{pane_id}/message",
	"GET /api/agents/{pane_id}/chat",
	"GET /api/agents/{pane_id}/chat/image",
	"GET /api/agents/{pane_id}/changes",
	"GET /api/agents/{pane_id}/changes/{path...}",
	"GET /api/agents/{pane_id}/files",
	"GET /api/agents/{pane_id}/files/{path...}",
}

// sessionHost is the supervisor's half that knows the sessions.
type sessionHost interface {
	Sessions() []supervisor.AgentSession
	Session(ctx context.Context, id string) (supervisor.AgentSession, bool)
	LookForSessions(ctx context.Context)
}

// agentRow is the row of an agent, or of a session.
func (s *Server) agentRow(ctx context.Context, id string) (state.Agent, bool) {
	if row, ok := s.deps.Store.Get(id); ok {
		return row, true
	}
	c, ok := s.session(ctx, id)
	return c.Agent, ok
}

// session is the session with this id, never an agent.
func (s *Server) session(ctx context.Context, id string) (supervisor.AgentSession, bool) {
	h, ok := s.deps.Supervisor.(sessionHost)
	if !ok {
		return supervisor.AgentSession{}, false
	}
	if _, agent := s.deps.Store.Get(id); agent {
		return supervisor.AgentSession{}, false
	}
	return h.Session(ctx, id)
}

// guardSessions stands in front of the routes of an agent: viewOnlyRoutes are
// all that a session has. What was said in one that a phone shell carries needs
// the shell switch, as for an agent there; changes and files do not (web.shell).
func (s *Server) guardSessions(rt route) http.HandlerFunc {
	if !strings.Contains(rt.pattern, "{pane_id}") {
		return rt.h
	}
	view := slices.Contains(viewOnlyRoutes, rt.pattern)
	said := strings.Contains(rt.pattern, "{pane_id}/chat") || strings.HasSuffix(rt.pattern, "{pane_id}/message")
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := s.session(r.Context(), r.PathValue("pane_id"))
		switch {
		case ok && !view:
			writeJSON(w, http.StatusForbidden, map[string]string{"error": viewOnlySays, "reason": "view_only"})
		case ok && said && s.shellShut(c.Terminal):
			writeError(w, http.StatusForbidden, shellOffWords)
		default:
			rt.h(w, r)
		}
	}
}

// watchSessions looks at the sessions while ctx lasts: no event of herdr says
// that one began, ended or finished its turn.
func (s *Server) watchSessions(ctx context.Context) {
	h, ok := s.deps.Supervisor.(sessionHost)
	if !ok {
		return
	}
	tick := time.NewTicker(s.deps.SessionsTick)
	defer tick.Stop()
	for {
		h.LookForSessions(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
