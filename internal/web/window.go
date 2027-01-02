package web

import (
	"errors"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// ScreenResponse is the body of GET /api/agents/{pane_id}/screen. With
// ?hash= equal to the current hash, Unchanged is set and Text is empty
// (omitted).
type ScreenResponse struct {
	supervisor.Screen
	Text      string `json:"text,omitempty"`
	Unchanged bool   `json:"unchanged"`
}

// shellOffWords refuses the window of an agent in a phone shell while the
// shell's switch is off.
const shellOffWords = "the shell is off on this computer"

// shellShut reports whether pane is behind the switched-off gate: nobody
// reads or types to it, nor attaches to it over /term. That is a phone
// shell, and with the switch off any pane until herdr's pane list has been
// read, since it may be one.
func (s *Server) shellShut(pane string) bool {
	t := s.term
	if t == nil || t.deps.Shells == nil {
		return false
	}
	if !s.shellOn.Load() && !t.shells.Read() {
		return true
	}
	return t.isShell(pane) && !t.shellAllowed()
}

// handleAgentScreen answers a tracked agent's current window
// (dev/reference/ws-contract.md "Agent window: screen and input").
func (s *Server) handleAgentScreen(w http.ResponseWriter, r *http.Request) {
	if s.deps.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return
	}
	pane := r.PathValue("pane_id")
	if s.shellShut(pane) {
		writeError(w, http.StatusForbidden, shellOffWords)
		return
	}
	lines := 0
	if v := r.URL.Query().Get("lines"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "lines must be a positive number")
			return
		}
		lines = n
	}
	var (
		scr supervisor.Screen
		err error
	)
	if r.URL.Query().Get("ansi") == "1" {
		scr, err = s.deps.Supervisor.ScreenANSI(r.Context(), pane)
	} else {
		scr, err = s.deps.Supervisor.Screen(r.Context(), pane, lines)
	}
	if err != nil {
		writeError(w, windowStatus(err), err.Error())
		return
	}
	resp := ScreenResponse{Screen: scr, Text: scr.Text}
	if h := r.URL.Query().Get("hash"); h != "" && h == scr.Hash {
		resp.Text, resp.Unchanged = "", true
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleAgentMisread answers the text a person pastes into an issue when
// Sheepdog read this screen wrong (dev/reference/ws-contract.md "Agent window:
// screen and input"). It goes to whoever may see the window and nowhere else:
// nothing of it is logged or kept.
func (s *Server) handleAgentMisread(w http.ResponseWriter, r *http.Request) {
	if s.deps.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return
	}
	pane := r.PathValue("pane_id")
	if s.shellShut(pane) {
		writeError(w, http.StatusForbidden, shellOffWords)
		return
	}
	about := supervisor.MisreadAbout{
		Sheepdog: s.deps.Version + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")",
		Me:       redact.Here(s.deps.Computer.Name),
	}
	if t := s.deps.Term; t != nil {
		about.Herdr = map[string]string{config.HerdrBackendHC: "herdr-core", config.HerdrBackendHerdr: "herdr-tui"}[s.deps.HerdrBackend]
		if t.Version != nil {
			if v, err := t.Version(r.Context()); err == nil {
				about.Herdr = strings.TrimSpace(about.Herdr + " " + v)
			}
		}
		if t.Size != nil {
			if cols, rows, err := t.Size(r.Context(), pane); err == nil {
				about.Cols, about.Rows = cols, rows
			}
		}
	}
	text, err := s.deps.Supervisor.Misread(r.Context(), pane, about)
	if err != nil {
		writeError(w, windowStatus(err), err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"text": text})
}

// agentInputRequest is the body of POST /api/agents/{pane_id}/input:
// exactly one of Text (with Submit, default true) or Keys. FirstSeen, with
// Text, is the agent the words are for.
type agentInputRequest struct {
	Text   *string  `json:"text"`
	Submit *bool    `json:"submit"`
	Keys   []string `json:"keys"`

	FirstSeen time.Time `json:"first_seen"`
}

// handleAgentInput is the user operating a tracked agent's window: a
// prompt or allow-listed keys, logged as web.agent_input (a prompt's
// length, never its text). It does not pass the one rail: the tap is his.
func (s *Server) handleAgentInput(w http.ResponseWriter, r *http.Request) {
	if s.deps.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return
	}
	var req agentInputRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	pane := r.PathValue("pane_id")
	if s.shellShut(pane) {
		writeError(w, http.StatusForbidden, shellOffWords)
		return
	}
	ctx, cancel := s.toolCtx()
	defer cancel()
	var (
		res supervisor.WindowResult
		err error
	)
	switch {
	case req.Text != nil && req.Keys != nil, req.Text == nil && req.Keys == nil:
		writeError(w, http.StatusBadRequest, "send either text or keys")
		return
	case req.Text != nil:
		if req.Submit != nil && !*req.Submit {
			writeError(w, http.StatusBadRequest, "submit:false is not supported; a prompt is always submitted")
			return
		}
		s.log.Log(logSource, "web.agent_input", pane, map[string]any{"kind": "prompt", "len": len(strings.TrimSpace(*req.Text))})
		if req.FirstSeen.IsZero() {
			res, err = s.deps.Supervisor.WindowPrompt(ctx, pane, *req.Text)
		} else {
			res, err = s.deps.Supervisor.WindowPromptTo(ctx, pane, *req.Text, req.FirstSeen)
		}
	default:
		s.log.Log(logSource, "web.agent_input", pane, map[string]any{"kind": "keys", "keys": req.Keys})
		res, err = s.deps.Supervisor.WindowKeys(ctx, pane, req.Keys)
	}
	if err != nil {
		msg := err.Error()
		if res.Spoken != "" {
			msg = res.Spoken
		}
		writeError(w, windowStatus(err), msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "kind": res.Kind, "spoken": res.Spoken})
}

// windowStatus maps a window error to its HTTP status.
func windowStatus(err error) int {
	var held supervisor.HeldError
	switch {
	case errors.As(err, &held):
		return http.StatusConflict
	case errors.Is(err, supervisor.ErrNoSuchAgent):
		return http.StatusNotFound
	case errors.Is(err, supervisor.ErrWindowInput), errors.Is(err, supervisor.ErrNoSuchOption):
		return http.StatusBadRequest
	case errors.Is(err, herdr.ErrAgentBlocked), errors.Is(err, supervisor.ErrPendingGone), errors.Is(err, supervisor.ErrTerminalTyping), errors.Is(err, supervisor.ErrMenuOnScreen), errors.Is(err, supervisor.ErrNoInputLine), errors.Is(err, supervisor.ErrOtherAgent):
		return http.StatusConflict
	case errors.Is(err, supervisor.ErrNotSent):
		return http.StatusBadGateway
	case errors.Is(err, supervisor.ErrWindowRefused):
		return http.StatusForbidden
	default:
		return http.StatusBadGateway
	}
}
