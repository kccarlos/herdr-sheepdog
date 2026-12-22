package web

import (
	"context"
	"errors"
	"net/http"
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

// gatewayWait is how long a person waits for the gateway, a dial included.
const gatewayWait = 20 * time.Second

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

func (s *Server) assistants(w http.ResponseWriter, r *http.Request, action string) {
	l := s.deps.Assistants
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
	ctx, cancel := context.WithTimeout(r.Context(), gatewayWait)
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
	switch {
	case errors.Is(err, gateway.ErrAway):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"code": "gateway_away", "error": err.Error()})
	case errors.Is(err, gateway.ErrUnknown):
		writeJSON(w, http.StatusNotFound, map[string]string{"code": "not_found", "error": err.Error()})
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
	default:
		writeJSON(w, http.StatusOK, out)
	}
}
