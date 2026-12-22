package web

import (
	"context"
	"net/http"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
)

// Starting the banner while the app is closed
// (dev/design/0021-waiting-banner.md). Off for a device until its app
// registers a push-to-start token.

// bannerLongest is how long iOS can keep a banner nobody ends on the Lock
// Screen: push.ActivityLifetime, and four hours after it.
const bannerLongest = push.ActivityLifetime + 4*time.Hour

// handlePushActivityStart stores the device's push-to-start token.
func (s *Server) handlePushActivityStart(w http.ResponseWriter, r *http.Request) {
	s.storeActivity(w, r, func(dev string, req pushActivityRequest) error {
		return s.deps.Push.RegisterActivityStart(dev, req.Token, req.Environment)
	})
}

// handlePushActivityStartEnd forgets it (the setting was turned off).
func (s *Server) handlePushActivityStartEnd(w http.ResponseWriter, r *http.Request) {
	if s.deps.Push == nil {
		writeError(w, http.StatusServiceUnavailable, "push not available")
		return
	}
	s.deps.Push.ForgetActivityStart(deviceOf(r))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// activityStartStep starts the banner on each device that has none and has
// been away for activityGrace, when an agent began to wait since the last
// time a banner was up. So a question starts one banner at most: a banner
// the user swiped away does not come back for it. What waited before the
// daemon started does not count.
func (s *Server) activityStartStep(ctx context.Context) {
	starts := s.deps.Push.ActivityStarts()
	if len(starts) == 0 {
		return
	}
	now := s.deps.Now()
	registered := map[string]bool{}
	for _, a := range s.deps.Push.Activities() {
		registered[a.DeviceID] = true
	}
	w := &s.activityWatch
	for _, a := range starts {
		dev := a.DeviceID
		connected := s.deviceConnected(dev)
		if (connected || registered[dev]) && !a.StartedAt.IsZero() {
			s.deps.Push.ActivityStartSettled(a)
			a.StartedAt = time.Time{}
		}
		// Started, and the app has not sent the banner's token (yet).
		up := registered[dev] || now.Sub(a.StartedAt) < bannerLongest
		w.mu.Lock()
		w.init()
		if connected {
			w.left[dev] = now
		}
		if _, ok := w.told[dev]; !ok || up {
			w.told[dev] = now // the banner shows whoever waits now
		}
		start := now.Sub(w.left[dev]) >= activityGrace && s.waitingSince(w.told[dev])
		if start {
			w.told[dev] = now // also when the start fails: the notification has told the user
		}
		w.mu.Unlock()
		if start {
			pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			snap, loud := s.activityState(), s.loudWaiting()
			err := s.deps.Push.StartActivity(pctx, a, snap, now.Add(activityStale))
			cancel()
			if err == nil {
				w.mu.Lock()
				w.known[dev], w.loud[dev], w.pushed[dev] = snap, loud, now
				w.mu.Unlock()
			}
		}
	}
}

// waitingSince reports whether an agent of a space that is not muted began
// to wait after t.
func (s *Server) waitingSince(t time.Time) bool {
	host, _ := s.attentionHost()
	for _, a := range s.deps.Store.List() {
		if a.State == herdr.StateBlocked && a.StateSince.After(t) && (host == nil || !host.PaneMuted(a.PaneID)) {
			return true
		}
	}
	return false
}
