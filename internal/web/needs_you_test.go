package web

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/presence"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// The number on the icon is what stands under Needs you: not the agents of a
// factory, and not the plain state of a session's terminal.
func TestNeedsYouCountsWhatIsListed(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	for pane, st := range map[string]herdr.State{"w1:p1": herdr.StateBlocked, "w1:p2": herdr.StateBlocked, "w1:p3": herdr.StateWorking, "w1:p4": herdr.StateDone} {
		addAgent(t, h, pane, "claude", st, time.Now())
	}
	if n := h.srv.NeedsYou(context.Background()); n != 2 {
		t.Fatalf("NeedsYou = %d, want 2", n)
	}
	if _, err := h.store.Update("w1:p2", func(a *state.Agent) { a.Labels = map[string]string{"sheepdog.project": "shop"} }); err != nil {
		t.Fatal(err)
	}
	if n := h.srv.NeedsYou(context.Background()); n != 1 {
		t.Errorf("with a factory's agent NeedsYou = %d, want 1", n)
	}
}

// While its alert waits, the banner does not start either; it starts when the
// user leaves, or after two minutes, and a running one is not touched.
func TestBannerStartWaitsWithItsAlert(t *testing.T) {
	for _, leaves := range []bool{true, false} {
		r := newStartRig(t)
		here, since := presence.Here, r.now
		r.rec.holds = func(dev string, at time.Time) bool {
			if dev != r.dev.id {
				t.Errorf("asked about %q", dev)
			}
			since = at
			return here == presence.Here && r.now.Sub(at) < 2*time.Minute
		}
		r.set("w1:p1", herdr.StateBlocked)
		asked := r.now
		r.step(activityTick, 0)
		r.step(activityTick, 0)
		if !since.Equal(asked) {
			t.Errorf("it waits since %v, want %v", since, asked)
		}
		if leaves {
			here = presence.Away
			r.step(activityTick, 1)
		} else {
			r.step(2*time.Minute, 1)
		}
	}
}

// The two new fields reach the sender, and the status offers the choice.
func TestPushRegisterTakesTheChoice(t *testing.T) {
	r := newStartRig(t)
	r.call(http.MethodPost, "/api/push/register", map[string]any{"token": r.token(), "environment": "sandbox", "silent": true, "when": "away"})
	if d := r.rec.Devices(); len(d) != 1 || d[0].When != push.WhenAway || !d[0].Silent {
		t.Errorf("devices = %+v", d)
	}
	var st push.Status
	r.do(r.authedRequest(http.MethodGet, "/api/push/status", r.dev.ticket, nil, nil), &st)
	if !st.AwayChoice || st.Presence != "unknown" {
		t.Errorf("status = %+v", st)
	}
}
