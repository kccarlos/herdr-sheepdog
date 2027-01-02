package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// Later and Put away (dev/reference/ws-contract.md "Later and Put away",
// feature agent-later).

// PutAwayRequest is the body of POST /api/agents/{pane_id}/put-away.
type PutAwayRequest struct {
	On   bool    `json:"on"`
	Turn *uint64 `json:"turn,omitempty"` // the turn the client showed
}

// LaterRequest is the body of POST /api/agents/{pane_id}/later: until when, or
// Off.
type LaterRequest struct {
	PendingID string     `json:"pending_id"`
	Until     *time.Time `json:"until,omitempty"`
	Off       bool       `json:"off,omitempty"`
}

// RowMoved is the answer of both routes: Undo is the body that puts back what
// was there (a PutAwayRequest or a LaterRequest).
type RowMoved struct {
	OK        bool                      `json:"ok"`
	Attention supervisor.AgentAttention `json:"attention"`
	Undo      any                       `json:"undo"`
}

// laterHost is the optional half of Supervisor that puts rows off and away.
type laterHost interface {
	HasLater() bool
	QuestionPutOff(paneID string) bool
	SetPutAway(ctx context.Context, paneID string, c supervisor.PutAwayChange, via string) (supervisor.AgentAttention, supervisor.PutAwayChange, error)
	SetLater(ctx context.Context, paneID string, c supervisor.LaterChange, via string) (supervisor.AgentAttention, supervisor.LaterChange, error)
}

func (s *Server) laterHost() (laterHost, bool) {
	h, ok := s.deps.Supervisor.(laterHost)
	return h, ok && s.deps.Supervisor != nil && h.HasLater()
}

// putOff reports whether the agent's question is put off: the banner and its
// counts leave it out.
func (s *Server) putOff(paneID string) bool {
	h, ok := s.laterHost()
	return ok && h.QuestionPutOff(paneID)
}

// handlePutAway is POST /api/agents/{pane_id}/put-away.
func (s *Server) handlePutAway(w http.ResponseWriter, r *http.Request) {
	var req PutAwayRequest
	s.moveRow(w, r, &req, func(ctx context.Context, h laterHost, pane string) (string, supervisor.AgentAttention, any, error) {
		action := "bring_back"
		if req.On {
			action = "put_away"
		}
		att, undo, err := h.SetPutAway(ctx, pane, supervisor.PutAwayChange(req), via(r))
		return action, att, PutAwayRequest(undo), err
	})
}

// handleLater is POST /api/agents/{pane_id}/later. It answers nothing: the
// question stays open.
func (s *Server) handleLater(w http.ResponseWriter, r *http.Request) {
	var req LaterRequest
	s.moveRow(w, r, &req, func(ctx context.Context, h laterHost, pane string) (string, supervisor.AgentAttention, any, error) {
		action := "later"
		if req.Off {
			action = "later_off"
		}
		att, undo, err := h.SetLater(ctx, pane, supervisor.LaterChange(req), via(r))
		return action, att, LaterRequest(undo), err
	})
}

// moveRow is what both routes share. It logs metadata only.
func (s *Server) moveRow(w http.ResponseWriter, r *http.Request, req any, move func(context.Context, laterHost, string) (string, supervisor.AgentAttention, any, error)) {
	h, ok := s.laterHost()
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Later and Put away are not available here")
		return
	}
	if err := readJSON(r, req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	pane := r.PathValue("pane_id")
	ctx, cancel := s.toolCtx()
	defer cancel()
	action, att, undo, err := move(ctx, h, pane)
	if err != nil {
		s.log.Log(logSource, "web.agent_action", pane, map[string]any{"action": action, "error": err.Error()})
		status := attentionStatus(err)
		if errors.Is(err, supervisor.ErrRowMoved) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	s.log.Log(logSource, "web.agent_action", pane, map[string]any{"action": action})
	writeJSON(w, http.StatusOK, RowMoved{OK: true, Attention: att, Undo: undo})
}
