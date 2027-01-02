package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/kccarlos/herdr-sheepdog/internal/edit"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// The change a question is about (dev/reference/ws-contract.md "The edit",
// feature pending-edit).

// pendingEdits is the optional half of Supervisor behind it.
type pendingEdits interface {
	PendingEdit(id string) (edit.Full, error)
}

// handlePendingEdit is GET /api/pending/{id}/edit: the whole change. The log has
// its size only.
func (s *Server) handlePendingEdit(w http.ResponseWriter, r *http.Request) {
	h, ok := s.deps.Supervisor.(pendingEdits)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "changes are not available here")
		return
	}
	full, err := h.PendingEdit(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, supervisor.ErrPendingGone.Error())
		return
	}
	if full.Files == nil {
		full.Files = []edit.File{}
	}
	size := 0
	for _, f := range full.Files {
		size += len(f.Diff)
	}
	s.log.Log(logSource, "web.pending.edit", "", map[string]any{"id": r.PathValue("id"), "files": len(full.Files), "bytes": size})
	writeJSON(w, http.StatusOK, full)
}

// withEditSeen gives ctx what the client says it showed of the change; ok is
// false when it says nothing known.
func withEditSeen(ctx context.Context, req pendingAnswerRequest) (_ context.Context, ok bool) {
	unknown := req.EditSeen == supervisor.EditSeenUnknown
	if req.EditSeen != "" && !unknown || unknown && req.EditHash != "" {
		return ctx, false
	}
	if req.EditHash == "" && !unknown {
		return ctx, true // an app that does not know it: the id decides
	}
	return supervisor.WithEditSeen(ctx, supervisor.EditSeen{Hash: req.EditHash, Unknown: unknown}), true
}

// refuseEdit answers an answer that was not sent because of its change.
func refuseEdit(w http.ResponseWriter, err error) bool {
	body := map[string]string{}
	switch {
	case errors.Is(err, supervisor.ErrEditChanged):
		body["error"], body["reason"] = "The change is not the one you saw.", "edit_changed"
	case errors.Is(err, supervisor.ErrEditReading):
		body["error"], body["reason"] = "The change is still being read.", "edit_reading"
	default:
		return false
	}
	writeJSON(w, http.StatusConflict, body)
	return true
}
