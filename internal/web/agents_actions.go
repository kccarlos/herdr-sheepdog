package web

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// The user's own agent actions from the app (dev/reference/ws-contract.md
// "Agent actions", feature agent-actions): New agent, Rename, Stop and
// Close. A tap is the user's, so these do not pass the words rail
// (dev/reference/roles.md "The user's own actions"); the supervisor keeps the
// rails that are not about who asked. Each is logged as web.agent_action
// with metadata only (never a prompt's text).

func (s *Server) agentActions(w http.ResponseWriter) (AgentActions, bool) {
	a, ok := s.deps.Supervisor.(AgentActions)
	if !ok || s.deps.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "agent actions are not available here")
		return nil, false
	}
	return a, true
}

// actionStatus maps an action's error to its HTTP status.
func actionStatus(err error) int {
	var re *supervisor.ReasonError
	switch {
	case errors.As(err, &re) && re.Reason == supervisor.ReasonOpenWorktrees:
		return http.StatusConflict
	case errors.Is(err, supervisor.ErrUserAction):
		return http.StatusBadRequest
	case errors.As(err, &re) && re.Reason == supervisor.ReasonRunning:
		return http.StatusConflict
	case errors.Is(err, supervisor.ErrNoSuchSpace), errors.Is(err, supervisor.ErrNoSuchCommand), errors.Is(err, supervisor.ErrNoSuchEnded):
		return http.StatusNotFound
	case errors.Is(err, supervisor.ErrSpaceBusy), errors.Is(err, supervisor.ErrDirtyWorktree):
		return http.StatusConflict
	case errors.Is(err, brain.ErrNotPermitted):
		return http.StatusForbidden
	default:
		return windowStatus(err)
	}
}

// actionErrorBody is {"error"}, plus "reason" when the app has its own
// screen for it (supervisor.ReasonError).
func actionErrorBody(err error) map[string]string {
	body := map[string]string{"error": err.Error()}
	var re *supervisor.ReasonError
	if errors.As(err, &re) {
		body["reason"] = re.Reason
	}
	return body
}

// newAgentRequest is the body of POST /api/agents: an open space, or
// the folder of a new space (with an optional fresh worktree).
type newAgentRequest struct {
	Kind     string `json:"kind"`
	Space    string `json:"space"`
	Dir      string `json:"dir"`
	Worktree *struct {
		Branch string `json:"branch"`
	} `json:"worktree"`
	Text   string `json:"text"`
	Name   string `json:"name"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// handleNewAgent is POST /api/agents: it answers once the agent is ready.
func (s *Server) handleNewAgent(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentActions(w)
	if !ok {
		return
	}
	var req newAgentRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	in := supervisor.NewAgentRequest{Kind: req.Kind, Space: strings.TrimSpace(req.Space), Dir: strings.TrimSpace(req.Dir), Text: strings.TrimSpace(req.Text), Name: req.Name, Model: strings.TrimSpace(req.Model), Effort: strings.TrimSpace(req.Effort)}
	if req.Worktree != nil {
		in.Worktree = strings.TrimSpace(req.Worktree.Branch)
		if in.Worktree == "" {
			writeError(w, http.StatusBadRequest, "a new worktree needs a branch")
			return
		}
	}
	if (in.Space == "") == (in.Dir == "") {
		writeError(w, http.StatusBadRequest, "give a space, or the dir of a new space")
		return
	}
	ctx, cancel := s.toolCtx()
	defer cancel()
	res, err := a.UserNewAgent(ctx, in)
	fields := map[string]any{"action": "new", "kind": req.Kind, "space": in.Space, "dir": filepath.Base(in.Dir), "worktree": in.Worktree != "", "text_len": len(in.Text)}
	s.answerStart(w, fields, res, err)
}

// answerStart logs a start and answers it.
func (s *Server) answerStart(w http.ResponseWriter, fields map[string]any, res supervisor.NewAgentResult, err error) {
	if err != nil {
		fields["error"] = err.Error()
		var se *supervisor.StartError
		if errors.As(err, &se) {
			// The pane is left at its shell prompt: the app offers
			// "Open the pane".
			s.log.Log(logSource, "web.agent_action", se.PaneID, fields)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error(), "pane_id": se.PaneID, "reason": se.Reason})
			return
		}
		s.log.Log(logSource, "web.agent_action", "", fields)
		writeJSON(w, actionStatus(err), actionErrorBody(err))
		return
	}
	s.log.Log(logSource, "web.agent_action", res.PaneID, fields)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pane_id": res.PaneID, "spoken": res.Spoken, "blocked": res.Blocked})
}

// earlierTime is how long one look for earlier conversations may take.
const earlierTime = 10 * time.Second

// handleEarlier is GET /api/agents/earlier: the conversations from before that
// handleReopen opens. They are read now and not logged.
func (s *Server) handleEarlier(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentActions(w)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), earlierTime)
	defer cancel()
	list, err := a.EarlierAgents(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"earlier_agents": list})
}

// handleReopen is POST /api/agents/reopen {"id"}: an ended agent starts again
// with its conversation, or an earlier conversation goes on. It answers as
// handleNewAgent.
func (s *Server) handleReopen(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentActions(w)
	if !ok {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	ctx, cancel := s.toolCtx()
	defer cancel()
	res, err := a.UserReopen(ctx, req.ID, s.term.shellAllowed())
	s.answerStart(w, map[string]any{"action": "reopen"}, res, err)
}

// handleAgentRename is POST /api/agents/{pane_id}/rename {"name"}.
func (s *Server) handleAgentRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	s.agentAction(w, r, "rename", func(a AgentActions, pane string) (string, error) {
		ctx, cancel := s.toolCtx()
		defer cancel()
		return a.UserRename(ctx, pane, req.Name)
	})
}

// handleAgentInterrupt is POST /api/agents/{pane_id}/interrupt: stop
// the current turn.
func (s *Server) handleAgentInterrupt(w http.ResponseWriter, r *http.Request) {
	s.agentAction(w, r, "interrupt", func(a AgentActions, pane string) (string, error) {
		ctx, cancel := s.toolCtx()
		defer cancel()
		return a.UserInterrupt(ctx, pane)
	})
}

// handleAgentClose is POST /api/agents/{pane_id}/close: end the agent's
// pane (the app confirmed it with the agent's name).
func (s *Server) handleAgentClose(w http.ResponseWriter, r *http.Request) {
	s.agentAction(w, r, "close", func(a AgentActions, pane string) (string, error) {
		ctx, cancel := s.toolCtx()
		defer cancel()
		return a.UserClose(ctx, pane)
	})
}

func (s *Server) agentAction(w http.ResponseWriter, r *http.Request, action string, do func(AgentActions, string) (string, error)) {
	a, ok := s.agentActions(w)
	if !ok {
		return
	}
	pane := r.PathValue("pane_id")
	spoken, err := do(a, pane)
	fields := map[string]any{"action": action}
	if err != nil {
		fields["error"] = err.Error()
		s.log.Log(logSource, "web.agent_action", pane, fields)
		writeError(w, actionStatus(err), err.Error())
		return
	}
	s.log.Log(logSource, "web.agent_action", pane, fields)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "spoken": spoken})
}
