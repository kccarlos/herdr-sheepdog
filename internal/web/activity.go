package web

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// The voice session's Live Activity, kept current while the app is away
// (dev/reference/push.md "Live Activity updates"). The app registers its
// activity's push token; while the device holds a connection the app
// updates the banner itself, and once it has had none for activityGrace
// the daemon pushes each change of the waiting agents and the counts.

const (
	// activityGrace is how long a device must be away before the daemon
	// pushes: a reconnect or a short background trip is the app's own.
	activityGrace = 30 * time.Second
	// activityTick is how often the daemon looks for changes.
	activityTick = 5 * time.Second
	// activityStale is when a pushed banner dims as out of date.
	activityStale = 30 * time.Minute
	// activityEarly is how long before a limit of iOS the daemon acts: it
	// sends an unchanged banner again before it goes stale, and ends one
	// before ActivityLifetime.
	activityEarly = 5 * time.Minute
	// activityEndRetry spaces the tries of an end that fails.
	activityEndRetry = time.Minute
	// The cuts the app makes too (LiveActivityContent).
	activityQuestionLimit = 90
	activityNameLimit     = 32
)

// pushActivityRequest is the body of POST /api/push/activity.
type pushActivityRequest struct {
	Token       string `json:"token"`
	Environment string `json:"environment"`
	// WaitingOnly: a banner the daemon started and no voice took over.
	WaitingOnly bool `json:"waiting_only"`
}

// handlePushActivity stores the device's Live Activity push token.
func (s *Server) handlePushActivity(w http.ResponseWriter, r *http.Request) {
	s.storeActivity(w, r, func(dev string, req pushActivityRequest) error {
		err := s.deps.Push.RegisterActivity(dev, req.Token, req.Environment, req.WaitingOnly)
		if err == nil && !req.WaitingOnly { // that one shows what the start said
			s.activityWatch.reset(dev)
		}
		return err
	})
}

func (s *Server) storeActivity(w http.ResponseWriter, r *http.Request, store func(dev string, req pushActivityRequest) error) {
	if s.deps.Push == nil {
		writeError(w, http.StatusServiceUnavailable, "push not available")
		return
	}
	var req pushActivityRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad body: "+err.Error())
		return
	}
	dev := deviceOf(r)
	if dev == localDevice {
		dev = ""
	}
	if err := store(dev, req); err != nil {
		if errors.Is(err, push.ErrNoDevice) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writePushError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handlePushActivityEnd forgets the device's Live Activity (it ended).
func (s *Server) handlePushActivityEnd(w http.ResponseWriter, r *http.Request) {
	if s.deps.Push == nil {
		writeError(w, http.StatusServiceUnavailable, "push not available")
		return
	}
	s.deps.Push.ForgetActivity(deviceOf(r))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// activityWatch is what the daemon last knew each device's banner to
// show, and when the device was last connected.
type activityWatch struct {
	mu    sync.Mutex
	seen  map[string]time.Time
	known map[string]push.ActivityState
	// waits is waitingPanes as each device's banner last showed them.
	waits map[string]map[string]bool
	// told and left are activityStartStep's.
	told, left map[string]time.Time
	// pushed is when a banner was last sent, endTried when its end was.
	pushed, endTried map[string]time.Time
}

// init makes the maps; w.mu is held.
func (w *activityWatch) init() {
	if w.seen == nil {
		w.seen, w.known, w.waits = map[string]time.Time{}, map[string]push.ActivityState{}, map[string]map[string]bool{}
		w.told, w.left = map[string]time.Time{}, map[string]time.Time{}
		w.pushed, w.endTried = map[string]time.Time{}, map[string]time.Time{}
	}
}

func (w *activityWatch) reset(dev string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.seen, dev)
	delete(w.known, dev)
	delete(w.waits, dev)
	delete(w.endTried, dev)
}

// watchActivities pushes Live Activity updates until ctx ends.
func (s *Server) watchActivities(ctx context.Context) {
	if s.deps.Push == nil {
		return
	}
	t := time.NewTicker(activityTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.activityStep(ctx)
			s.activityStartStep(ctx)
		}
	}
}

// activityStep looks at every registered activity once and pushes what
// changed for devices that have been away long enough.
func (s *Server) activityStep(ctx context.Context) {
	acts := s.deps.Push.Activities()
	if len(acts) == 0 {
		return
	}
	now := s.deps.Now()
	snap := s.activityState()
	waits, loud := s.waitingPanes()
	w := &s.activityWatch
	for _, a := range acts {
		if now.Sub(a.At) > push.ActivityLifetime {
			s.deps.Push.ForgetActivity(a.DeviceID)
			w.reset(a.DeviceID)
			continue
		}
		w.mu.Lock()
		w.init()
		if s.deviceConnected(a.DeviceID) {
			// The app updates the banner itself.
			w.seen[a.DeviceID], w.known[a.DeviceID], w.waits[a.DeviceID] = now, snap, waits
			delete(w.pushed, a.DeviceID) // the app's own stale date is shorter
			w.mu.Unlock()
			continue
		}
		began := a.StartedAt
		if began.IsZero() {
			began = a.At
		}
		if a.WaitingOnly && (!loud || now.Sub(began) >= push.ActivityLifetime-activityEarly) {
			// Nobody waits any more, or iOS would soon leave it on the
			// Lock Screen without updates: the banner goes.
			due := now.Sub(w.endTried[a.DeviceID]) >= activityEndRetry
			if due {
				w.endTried[a.DeviceID] = now
			}
			w.mu.Unlock()
			if due {
				pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				err := s.deps.Push.UpdateActivity(pctx, a.DeviceID, push.ActivityUpdate{State: snap, End: true, Dismissal: now, Urgent: true})
				cancel()
				if err == nil {
					w.reset(a.DeviceID)
				}
			}
			continue
		}
		seen, ok := w.seen[a.DeviceID]
		if !ok {
			seen = a.At
		}
		known, had := w.known[a.DeviceID]
		same := had && reflect.DeepEqual(known, snap)
		if same {
			w.waits[a.DeviceID] = waits // a space was muted or unmuted since
		}
		fresh := !a.WaitingOnly || now.Sub(w.pushed[a.DeviceID]) < activityStale-activityEarly
		if now.Sub(seen) < activityGrace || (same && fresh) {
			w.mu.Unlock()
			continue
		}
		w.known[a.DeviceID], w.pushed[a.DeviceID] = snap, now
		was := w.waits[a.DeviceID]
		w.waits[a.DeviceID] = waits
		w.mu.Unlock()
		// A new waiting agent and an answered one go at priority 10, unless
		// the space is muted: that update goes at priority 5, which iOS may
		// hold back for minutes, and does not wake the phone.
		u := push.ActivityUpdate{State: snap, Stale: now.Add(activityStale), Urgent: activityUrgent(was, waits)}
		pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		_ = s.deps.Push.UpdateActivity(pctx, a.DeviceID, u)
		cancel()
	}
}

// activityUrgent reports whether a banner that showed was must show now at
// once: an agent began to wait, or one no longer does. Neither counts in a
// muted space, and muting or unmuting one is neither.
func activityUrgent(was, now map[string]bool) bool {
	for id, loud := range now {
		if _, shown := was[id]; loud && !shown {
			return true
		}
	}
	for id, loud := range was {
		if _, waits := now[id]; loud && !waits {
			return true
		}
	}
	return false
}

// waitingPanes is the pane of every agent waiting at something, true unless
// its space is muted, and whether any is true.
func (s *Server) waitingPanes() (panes map[string]bool, loud bool) {
	host, _ := s.attentionHost()
	panes = map[string]bool{}
	for _, a := range s.deps.Store.List() {
		if a.State == herdr.StateBlocked && !s.putOff(a.PaneID) {
			panes[a.PaneID] = host == nil || !host.PaneMuted(a.PaneID)
			loud = loud || panes[a.PaneID]
		}
	}
	return panes, loud
}

// deviceConnected reports whether the paired device holds a live
// connection (/ws, /term, /events).
func (s *Server) deviceConnected(dev string) bool {
	s.live.mu.Lock()
	defer s.live.mu.Unlock()
	return len(s.live.conns[dev]) > 0
}

// activityState is what the banner should show with the app away: the
// voice is not listening, up to three waiting agents with their questions
// (the open questions' order first, then by how long they have been
// blocked), and the counts.
func (s *Server) activityState() push.ActivityState {
	agents := s.deps.Store.List()
	questions := s.deps.Store.Questions()
	st := push.ActivityState{Phase: push.PhaseAway, Rows: []push.ActivityRow{}}
	var blocked []state.Agent
	for _, a := range agents {
		switch a.State {
		case herdr.StateBlocked:
			if s.putOff(a.PaneID) {
				continue
			}
			st.Waiting++
			blocked = append(blocked, a)
		case herdr.StateWorking:
			st.Working++
		case herdr.StateDone:
			st.Done++
		}
	}
	order := map[string]int{}
	for i, q := range questions {
		if _, ok := order[q.PaneID]; !ok {
			order[q.PaneID] = i
		}
	}
	sortBlocked(blocked, order)
	for _, a := range blocked {
		if len(st.Rows) == push.ActivityRowLimit {
			break
		}
		var q *state.PendingAction
		for i := range questions {
			if questions[i].PaneID == a.PaneID {
				q = &questions[i]
				break
			}
		}
		text := ""
		if q != nil {
			text = firstLine(q.Question, q.SpokenSummary, q.Command)
		}
		if text == "" && a.LastBlock != nil && !a.LastBlock.Answered {
			text = firstLine(a.LastBlock.Question)
		}
		if text == "" {
			text = "Needs you"
		}
		name := clipLine(a.Alias, activityNameLimit)
		if name == "" {
			name = a.PaneID
		}
		st.Rows = append(st.Rows, push.ActivityRow{Pane: a.PaneID, Agent: name, Question: clipLine(text, activityQuestionLimit)})
	}
	return st
}

// sortBlocked orders blocked agents: those with an open question in its
// order, then by how long they have been blocked, then by alias.
func sortBlocked(agents []state.Agent, order map[string]int) {
	less := func(a, b state.Agent) bool {
		x, xok := order[a.PaneID]
		y, yok := order[b.PaneID]
		switch {
		case xok && yok:
			return x < y
		case xok != yok:
			return xok
		case !a.StateSince.Equal(b.StateSince):
			return a.StateSince.Before(b.StateSince)
		default:
			return a.Alias < b.Alias
		}
	}
	for i := 1; i < len(agents); i++ {
		for j := i; j > 0 && less(agents[j], agents[j-1]); j-- {
			agents[j], agents[j-1] = agents[j-1], agents[j]
		}
	}
}

// firstLine is the first non-empty text, whitespace folded.
func firstLine(texts ...string) string {
	for _, t := range texts {
		if f := strings.Join(strings.Fields(t), " "); f != "" {
			return f
		}
	}
	return ""
}

// clipLine folds whitespace and cuts to limit characters, the last one an
// ellipsis.
func clipLine(text string, limit int) string {
	f := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(f) <= limit {
		return f
	}
	r := []rune(f)
	return strings.TrimRight(string(r[:limit-1]), " ") + "…"
}
