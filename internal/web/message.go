package web

import (
	"net/http"
)

// handleAgentMessage answers what the agent wrote last, whole, read from its
// own record now (dev/reference/ws-contract.md "Agent window: the last
// message"). It goes to whoever may see the window and nowhere else: nothing
// of it is logged or kept.
func (s *Server) handleAgentMessage(w http.ResponseWriter, r *http.Request) {
	if s.deps.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return
	}
	pane := r.PathValue("pane_id")
	if s.term.isShell(pane) && !s.term.shellAllowed() {
		writeError(w, http.StatusForbidden, "the shell is off on this computer")
		return
	}
	m, err := s.deps.Supervisor.LastMessage(r.Context(), pane)
	if err != nil {
		writeJSON(w, http.StatusNotFound, actionErrorBody(err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, m)
}
