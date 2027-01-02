package web

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
)

// What is left of the user's own subscriptions, for the page Usage, the line on
// New agent and `sheepdog usage` (dev/reference/ws-contract.md "Subscription
// left", features plan-usage and usage-page). It is read only when a client
// asks, and the numbers go nowhere but to that client: not to the log, a model
// or the voice.

// usageFresh is how long an answer, also "not known" and a failure, is used again.
const usageFresh = 5 * time.Minute

// usageNames are the kinds the page shows, with their long names.
var usageNames = map[cli.Backend]string{cli.Claude: "Claude Code", cli.Codex: "Codex", cli.Agy: "Antigravity"}

// planUsage keeps a program's last answer. mu is held while it runs, so that
// only one does: who asks meanwhile waits for the same answer.
type planUsage struct {
	mu      sync.Mutex
	at      time.Time
	windows []cli.UsageWindow
	failed  bool
}

func (u *planUsage) get(now func() time.Time, read func() ([]cli.UsageWindow, error)) (windows []cli.UsageWindow, failed bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	age := now().Sub(u.at)
	if !u.at.IsZero() && age >= 0 && age < usageFresh {
		return u.windows, u.failed
	}
	got, err := read()
	if err != nil && len(u.windows) > 0 {
		// The numbers from before stay, and say how old they are.
		kept := make([]cli.UsageWindow, len(u.windows))
		for i, w := range u.windows {
			if w.AsOf.IsZero() {
				w.AsOf = u.at.UTC()
			}
			kept[i] = w
		}
		u.windows = kept
	} else {
		u.windows, u.failed = got, err != nil
	}
	u.at = now()
	return u.windows, u.failed
}

// usageAnswer is what POST /api/usage/{kind} answers.
type usageAnswer struct {
	Windows []cli.UsageWindow `json:"windows"`
	// Failed: the program was asked and did not say it, and no numbers from
	// before are left.
	Failed bool `json:"failed,omitempty"`
}

// handleUsage is POST /api/usage/{kind}. A kind whose usage is not known gets
// no windows and no error. A limit whose time has come is among them: its
// number says nothing any more, and every client leaves it out. POST, as it
// starts a program: a page of another site cannot make this computer do it.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.agentActions(w); !ok {
		return
	}
	got := usageAnswer{Windows: []cli.UsageWindow{}}
	if s.deps.PlanUsage != nil {
		kind := cli.Backend(r.PathValue("kind"))
		var windows []cli.UsageWindow
		switch kind {
		case cli.Claude, cli.Agy:
			kept := &s.usage
			if kind == cli.Agy {
				kept = &s.agyUsage
			}
			// The run goes on when the page closes: its answer is kept.
			ctx := context.WithoutCancel(r.Context())
			windows, got.Failed = kept.get(s.deps.Now, func() ([]cli.UsageWindow, error) { return s.deps.PlanUsage(ctx, kind) })
		case cli.Codex: // a look at some files, so nothing is kept
			var err error
			windows, err = s.deps.PlanUsage(r.Context(), kind)
			got.Failed = err != nil
		}
		got.Windows = append(got.Windows, windows...)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, got)
}

// usageKind is a program of GET /api/usage/kinds.
type usageKind struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// handleUsageKinds is GET /api/usage/kinds: the programs found on this
// computer, in the page's order. It starts none.
func (s *Server) handleUsageKinds(w http.ResponseWriter, _ *http.Request) {
	if _, ok := s.agentActions(w); !ok {
		return
	}
	kinds := []usageKind{}
	if s.deps.UsageKinds != nil {
		for _, k := range s.deps.UsageKinds() {
			if name := usageNames[k]; name != "" {
				kinds = append(kinds, usageKind{string(k), name})
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"kinds": kinds})
}
