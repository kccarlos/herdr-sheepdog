package web

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/gateway"
)

// Assistants is the link to assistants on the web (dev/reference/ws-contract.md
// "Assistants"). The log gets the action only: never a sign-in link or a number.
type Assistants interface {
	State() gateway.State
	Open(ctx context.Context, assistant string) (string, error)
	Numbers(ctx context.Context) (bool, error)
	Number(ctx context.Context, number string) (string, error)
	Disconnect(ctx context.Context, id string) error
}

// handleAssistants serves a paired device, and this computer only through the setup
// page's own check: another website open here must not connect anything.
func (s *Server) handleAssistants(action string) http.HandlerFunc {
	h := func(w http.ResponseWriter, r *http.Request) { s.assistants(w, r, action) }
	return func(w http.ResponseWriter, r *http.Request) {
		if deviceOf(r) == localDevice {
			s.localOnly(h)(w, r)
			return
		}
		h(w, r)
	}
}

// inviteEnded is the file in the data directory that says the invitation to ask from
// Claude Code was answered. It is about the computer: no browser shows it again.
const inviteEnded = "claude-code-invite-ended"

// mcpURL is what a program on this computer asks (POST /mcp), and whether to invite the
// person to it. The port is the daemon's: over an SSH tunnel the page has another.
func (s *Server) mcpURL() (string, bool) {
	if s.deps.MCP == nil || s.Port() == 0 {
		return "", false
	}
	_, err := os.Stat(filepath.Join(s.deps.DataDir, inviteEnded))
	return fmt.Sprintf("http://127.0.0.1:%d/mcp", s.Port()), errors.Is(err, fs.ErrNotExist)
}

func (s *Server) assistants(w http.ResponseWriter, r *http.Request, action string) {
	if action == "not-now" {
		if err := os.WriteFile(filepath.Join(s.deps.DataDir, inviteEnded), nil, 0o600); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	l := s.deps.Assistants
	if l == nil && s.deps.AssistantsDamaged {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"code": "files_damaged", "error": "the key or the list of your assistants on this computer cannot be read or written: see the log"})
		return
	}
	if l == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"code": "off", "error": "assistants on the web are off (assistants.gateway_url)"})
		return
	}
	if action == "read" {
		writeJSON(w, http.StatusOK, struct {
			Protocol int `json:"protocol"`
			gateway.State
		}{1, l.State()})
		return
	}
	var in struct{ Assistant, Number string }
	if action == "open" || action == "number" {
		if err := readJSON(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, `want {"assistant": "claude"} or {"number": "…"}`)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second) // a dial included
	defer cancel()
	out, err := map[string]any{}, error(nil)
	switch action {
	case "open":
		out["link"], err = l.Open(ctx, in.Assistant)
	case "numbers":
		out["open"], err = l.Numbers(ctx)
	case "number":
		out["result"], err = l.Number(ctx, in.Number)
	case "disconnect":
		err = l.Disconnect(ctx, r.PathValue("id"))
	}
	fields := map[string]any{"action": action, "device_id": deviceOf(r)}
	if err != nil {
		fields["error"] = err.Error()
	}
	s.log.Log(logSource, "web.assistants", "", fields)
	for why, as := range map[error]struct {
		status int
		code   string
	}{gateway.ErrAway: {503, "gateway_away"}, gateway.ErrRefused: {503, "gateway_refused"}, gateway.ErrKey: {503, "key_refused"}, gateway.ErrUnknown: {404, "not_found"}} {
		if errors.Is(err, why) {
			writeJSON(w, as.status, map[string]string{"code": as.code, "error": err.Error()})
			return
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}
