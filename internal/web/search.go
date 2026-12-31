package web

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The search in the agents' chats (dev/reference/ws-contract.md "Search in the
// chats", feature search). What is looked for is in the body, not the address,
// so that no proxy's log has it, and it is not logged here either.

const (
	// searchTime is how long one search may take.
	searchTime = 4 * time.Second
	searchMin  = 2
	searchMax  = 200
)

// searchResponse is the body of POST /api/agents/search.
type searchResponse struct {
	Hits []supervisor.ChatHit `json:"hits"`
	// Partial: not every chat was read, or not to its start.
	Partial bool `json:"partial,omitempty"`
}

func (s *Server) handleChatSearch(w http.ResponseWriter, r *http.Request) {
	if s.deps.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "no supervisor")
		return
	}
	var req struct {
		Q string `json:"q"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "the body must be JSON with q")
		return
	}
	words := workerlog.SearchWords(req.Q)
	if n := utf8.RuneCountInString(words); n < searchMin || n > searchMax {
		writeError(w, http.StatusBadRequest, "q must have 2 to 200 characters")
		return
	}
	mine, end := s.searches.begin(r.Context(), deviceOf(r))
	defer end()
	ctx, cancel := context.WithTimeout(mine, s.searchTime)
	defer cancel()
	open := s.openChats()
	hits, partial := s.deps.Supervisor.SearchChats(ctx, open, words)
	if mine.Err() != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a newer search took the place of this one", "reason": "superseded"})
		return
	}
	// The shell can have been switched off meanwhile.
	open = s.openChats()
	hits = slices.DeleteFunc(hits, func(h supervisor.ChatHit) bool { return !slices.Contains(open, h.PaneID) })
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, searchResponse{Hits: hits, Partial: partial})
}

// openChats are the agents and sessions of /api/state whose chat a paired
// device may read now: the rule of chatRefused and guardSessions.
func (s *Server) openChats() []string {
	var panes []string
	for _, a := range s.deps.Store.List() {
		if !s.shellShut(a.PaneID) {
			panes = append(panes, a.PaneID)
		}
	}
	if h, ok := s.deps.Supervisor.(sessionHost); ok {
		for _, c := range h.Sessions() {
			if !s.shellShut(c.PaneID) && !s.shellShut(c.Terminal) {
				panes = append(panes, c.PaneID)
			}
		}
	}
	return panes
}

// chatSearches holds the search under way of each device.
type chatSearches struct {
	mu      sync.Mutex
	running map[string]*chatSearch
}

type chatSearch struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// begin ends the search that device has under way, waits until it has stopped,
// and gives the new one its context. The caller calls end when it is through.
func (c *chatSearches) begin(ctx context.Context, device string) (_ context.Context, end func()) {
	ctx, cancel := context.WithCancel(ctx)
	mine := &chatSearch{cancel: cancel, done: make(chan struct{})}
	c.mu.Lock()
	older := c.running[device]
	if c.running == nil {
		c.running = map[string]*chatSearch{}
	}
	c.running[device] = mine
	c.mu.Unlock()
	if older != nil {
		older.cancel()
		<-older.done
	}
	return ctx, func() {
		cancel()
		c.mu.Lock()
		if c.running[device] == mine {
			delete(c.running, device)
		}
		c.mu.Unlock()
		close(mine.done)
	}
}
