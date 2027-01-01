package web

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/kccarlos/herdr-sheepdog/internal/files"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The chat of an agent (dev/reference/ws-contract.md "Agent window: the
// chat", feature chat): its own session record as a conversation, read only.
// As the whole last message (message.go), nothing of it is logged or kept.

func (s *Server) chatRefused(w http.ResponseWriter, pane string) bool {
	switch {
	case s.deps.Supervisor == nil:
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
	case s.shellShut(pane):
		writeError(w, http.StatusForbidden, shellOffWords)
	default:
		return false
	}
	return true
}

// handleAgentChat is GET /api/agents/{pane_id}/chat?rev=&from=&before=.
func (s *Server) handleAgentChat(w http.ResponseWriter, r *http.Request) {
	pane := r.PathValue("pane_id")
	if s.chatRefused(w, pane) {
		return
	}
	q, ok := chatQuery(w, r)
	if !ok {
		return
	}
	page, err := s.deps.Supervisor.Chat(r.Context(), pane, q)
	writeChat(w, page, err)
}

// chatQuery reads ?rev=&from=&before=; ok is false when it answered a bad one.
func chatQuery(w http.ResponseWriter, r *http.Request) (q workerlog.ChatQuery, ok bool) {
	in := r.URL.Query()
	q = workerlog.ChatQuery{Rev: in.Get("rev")}
	for name, to := range map[string]**int64{"from": &q.From, "before": &q.Before} {
		if v := in.Get(name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				writeError(w, http.StatusBadRequest, name+" must be a line")
				return q, false
			}
			*to = &n
		}
	}
	return q, true
}

func writeChat(w http.ResponseWriter, page workerlog.ChatPage, err error) {
	if err != nil {
		writeJSON(w, http.StatusNotFound, actionErrorBody(err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, page)
}

// handleChatImage is GET /api/agents/{pane_id}/chat/image?ref=: a picture the
// conversation holds, or a file that it names. A client gives only the ref, so
// it cannot name a file itself; files.OpenPicture keeps the other rails.
func (s *Server) handleChatImage(w http.ResponseWriter, r *http.Request) {
	pane := r.PathValue("pane_id")
	if s.chatRefused(w, pane) {
		return
	}
	pic, err := s.deps.Supervisor.ChatPicture(r.Context(), pane, r.URL.Query().Get("ref"))
	s.writePicture(w, pic, err)
}

func (s *Server) writePicture(w http.ResponseWriter, pic workerlog.Picture, err error) {
	switch {
	case errors.Is(err, workerlog.ErrPictureGone):
		pictureError(w, files.ErrNotFound)
		return
	case err != nil:
		writeJSON(w, http.StatusNotFound, actionErrorBody(err))
		return
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if pic.Path == "" {
		ctype := files.PictureType(pic.Data)
		if ctype == "" {
			pictureError(w, files.ErrNotImage)
			return
		}
		sendPicture(w, ctype, int64(len(pic.Data)))
		_, _ = w.Write(pic.Data)
		return
	}
	if !s.deps.Files {
		writeJSON(w, http.StatusForbidden, map[string]string{"reason": "files_off", "error": "File browsing is off on this computer, so files that the agent names are not shown."})
		return
	}
	f, size, ctype, err := files.OpenPicture(pic.Path, s.deps.DataDir, s.attachmentsRoot())
	if err != nil {
		pictureError(w, err)
		return
	}
	defer func() { _ = f.Close() }()
	sendPicture(w, ctype, size)
	_, _ = io.CopyN(w, f, size)
}

func sendPicture(w http.ResponseWriter, ctype string, size int64) {
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

// pictureError is filesError in words for the chat.
func pictureError(w http.ResponseWriter, err error) {
	status, reason, _ := filesStatus(err)
	why := "This picture could not be read."
	switch reason {
	case "not_found":
		reason, why = "gone", "This picture is no longer there."
	case "too_large":
		why = "This picture is too large to show."
	case "not_image":
		why = "This file is not a picture."
	case "sensitive", "private_root":
		reason = "sensitive"
		why = "This picture is in a folder that Sheepdog hides for safety."
	}
	writeJSON(w, status, map[string]string{"error": why, "reason": reason})
}
