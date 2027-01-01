package web

import (
	"context"
	"net/http"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// HeldMessages is the optional half of Supervisor that keeps what the user
// wrote while an agent works until it is done (feature held-message,
// dev/reference/ws-contract.md "Held message").
type HeldMessages interface {
	HeldMessages() map[string]supervisor.HeldMessage
	HoldMessage(paneID, text string) error
	TakeHeld(paneID, id string) (text string, err error)
	SendHeld(ctx context.Context, paneID, id string) (supervisor.WindowResult, error)
	SetTypingShut(shut func(paneID string) bool)
}

func (s *Server) heldMessages() map[string]supervisor.HeldMessage {
	if h, ok := s.deps.Supervisor.(HeldMessages); ok {
		return h.HeldMessages()
	}
	return nil
}

// heldRoute reads a request about the held message of an agent.
func (s *Server) heldRoute(w http.ResponseWriter, r *http.Request, body any) (h HeldMessages, pane string, ok bool) {
	h, ok = s.deps.Supervisor.(HeldMessages)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return nil, "", false
	}
	if err := readJSON(r, body); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return nil, "", false
	}
	pane = r.PathValue("pane_id")
	if s.shellShut(pane) {
		writeError(w, http.StatusForbidden, shellOffWords)
		return nil, "", false
	}
	return h, pane, true
}

type heldID struct {
	ID string `json:"id"`
}

func (s *Server) handleHold(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	h, pane, ok := s.heldRoute(w, r, &req)
	if !ok {
		return
	}
	if err := h.HoldMessage(pane, req.Text); err != nil {
		writeError(w, windowStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleHeldTake drops the message and answers its words: Edit and Delete.
func (s *Server) handleHeldTake(w http.ResponseWriter, r *http.Request) {
	var req heldID
	h, pane, ok := s.heldRoute(w, r, &req)
	if !ok {
		return
	}
	text, err := h.TakeHeld(pane, req.ID)
	if err != nil {
		writeError(w, windowStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "text": text})
}

func (s *Server) handleHeldSend(w http.ResponseWriter, r *http.Request) {
	var req heldID
	h, pane, ok := s.heldRoute(w, r, &req)
	if !ok {
		return
	}
	ctx, cancel := s.toolCtx()
	defer cancel()
	res, err := h.SendHeld(ctx, pane, req.ID)
	if err != nil {
		msg := err.Error()
		if res.Spoken != "" {
			msg = res.Spoken
		}
		writeError(w, windowStatus(err), msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "spoken": res.Spoken})
}
