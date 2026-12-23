package web

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"net"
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

// mcpURL is what a program on this computer asks (POST /mcp), for an address the daemon
// listens on: over an SSH tunnel the page has another port. Any bind but another
// loopback address is reached on 127.0.0.1 too (Listen).
func mcpURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/mcp"
}

// inviteEnded is the file in the data directory that says the web app's invitation to connect
// an assistant was answered. It is about the computer: no browser shows it again.
const inviteEnded = "assistant-invite-ended"

func (s *Server) mayInvite() bool {
	_, err := os.Stat(filepath.Join(s.deps.DataDir, inviteEnded))
	return errors.Is(err, fs.ErrNotExist)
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
		id := r.PathValue("id")
		if err = l.Disconnect(ctx, id); s.deps.Plans != nil && !errors.Is(err, gateway.ErrUnknown) {
			ended, perr := s.deps.Plans.DeclineFrom(id)
			err = cmp.Or(err, perr)
			for _, p := range ended {
				s.log.Log(logSource, "web.plan", "", map[string]any{"action": "decline", "plan": p, "device_id": deviceOf(r)})
			}
		}
	}
	fields := map[string]any{"action": action, "device_id": deviceOf(r)}
	if err != nil {
		fields["error"] = err.Error()
	}
	s.log.Log(logSource, "web.assistants", "", fields)
	for why, as := range map[error]struct {
		status int
		code   string
	}{gateway.ErrAway: {503, "gateway_away"}, gateway.ErrRefused: {503, "gateway_refused"}, gateway.ErrKey: {503, "key_refused"}, gateway.ErrUnknown: {404, "not_found"}, gateway.ErrTooMany: {429, "too_many"}} {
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
