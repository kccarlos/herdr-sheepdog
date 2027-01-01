package web

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
)

// What is left of the user's own subscription, for the line on New agent
// (dev/reference/ws-contract.md "Subscription left", feature plan-usage). It is
// read only when a client asks, and the numbers go nowhere but to that client:
// not to the log, a model or the voice.

// usageFresh is how long an answer, also "not known", is used again.
const usageFresh = 5 * time.Minute

// planUsage keeps Claude Code's last answer. mu is held while it runs, so that
// only one does: who asks meanwhile waits for the same answer.
type planUsage struct {
	mu      sync.Mutex
	at      time.Time
	windows []cli.UsageWindow
}

func (u *planUsage) get(now func() time.Time, read func() []cli.UsageWindow) []cli.UsageWindow {
	u.mu.Lock()
	defer u.mu.Unlock()
	if age := now().Sub(u.at); u.at.IsZero() || age < 0 || age >= usageFresh {
		u.windows = read()
		u.at = now()
	}
	return u.windows
}

// handleUsage is POST /api/usage/{kind}. A kind whose usage is not known gets
// no windows and no error. POST, as it starts a program: a page of another site
// cannot make this computer do it.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.agentActions(w); !ok {
		return
	}
	windows := []cli.UsageWindow{}
	if s.deps.PlanUsage != nil {
		switch kind := cli.Backend(r.PathValue("kind")); kind {
		case cli.Claude:
			// The run goes on when the sheet closes: its answer is kept.
			ctx := context.WithoutCancel(r.Context())
			windows = append(windows, s.usage.get(s.deps.Now, func() []cli.UsageWindow { return s.deps.PlanUsage(ctx, kind) })...)
		case cli.Codex: // a look at some files, so nothing is kept
			windows = append(windows, s.deps.PlanUsage(r.Context(), kind)...)
		}
		now := s.deps.Now()
		windows = slices.DeleteFunc(windows, func(u cli.UsageWindow) bool { return !u.ResetsAt.After(now) })
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"windows": windows})
}
