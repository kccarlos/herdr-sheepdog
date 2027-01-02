package web

import (
	"net/http"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// What an agent still has running after its turn (dev/reference/ws-contract.md
// "What still runs", feature agent-running).

// AgentRunning is the body of GET /api/agents/{pane_id}/running.
type AgentRunning struct {
	Items []supervisor.AgentJob `json:"items"`
}

// RunningSource is the half of Supervisor that knows what agents have running.
type RunningSource interface {
	Background(paneID string) (runs, failed supervisor.Running)
	RunningJobs(paneID, id string) []supervisor.AgentJob
}

// noteBackground fills in "running" and "failed" of an agent of /api/state. att is
// its attention, which has the numbers, nil in a daemon without it.
func (s *Server) noteBackground(v *AgentView, att *supervisor.AgentAttention) {
	src, ok := s.deps.Supervisor.(RunningSource)
	if !ok || s.shellShut(v.PaneID) {
		if att != nil {
			att.StillRunning = false
		}
		return
	}
	var runs, failed supervisor.Running
	if att != nil {
		runs, failed = att.Running, att.Failed
	} else {
		runs, failed = src.Background(v.PaneID)
	}
	if runs.Any() {
		v.Running = &runs
	}
	if failed.Any() {
		v.Failed = &failed
	}
}

// handleAgentRunning is GET /api/agents/{pane_id}/running, with ?id= one thing
// alone. Like the agent's
// messages none of it is logged or kept.
func (s *Server) handleAgentRunning(w http.ResponseWriter, r *http.Request) {
	src, ok := s.deps.Supervisor.(RunningSource)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return
	}
	pane := r.PathValue("pane_id")
	if s.shellShut(pane) {
		writeError(w, http.StatusForbidden, shellOffWords)
		return
	}
	body := AgentRunning{Items: src.RunningJobs(pane, r.URL.Query().Get("id"))}
	if body.Items == nil {
		body.Items = []supervisor.AgentJob{}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, body)
}
