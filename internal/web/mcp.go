package web

import "net/http"

const mcpNotLocal = "Sheepdog answers this address only to a program on the same computer, directly: not to a web page, a proxy or Tailscale Funnel."

// handleMCP is POST /mcp, the local way in for assistants. accessSetup has checked that
// the caller is on this computer, and its Host and Origin.
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if s.deps.MCP == nil {
		writeError(w, http.StatusServiceUnavailable, "assistants are not available")
		return
	}
	s.deps.MCP.ServeHTTP(w, r)
}
