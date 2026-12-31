package web

import "net/http"

// handleAgentCommands is GET /api/agents/{pane_id}/commands: the slash commands
// to offer while the user types to the agent (dev/reference/ws-contract.md
// "Slash commands"). The user's own come out of files, so not with web.files
// off. Nothing of it is logged or kept.
func (s *Server) handleAgentCommands(w http.ResponseWriter, r *http.Request) {
	pane := r.PathValue("pane_id")
	if s.chatRefused(w, pane) {
		return
	}
	list, err := s.deps.Supervisor.AgentCommands(r.Context(), pane, s.deps.Files)
	if err != nil {
		writeJSON(w, http.StatusNotFound, actionErrorBody(err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"commands": list})
}
