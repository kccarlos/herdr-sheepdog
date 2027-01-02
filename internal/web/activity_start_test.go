package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// startPush records the starts instead of sending them, and remembers that
// one is under way as the real sender does; the rest is the real one.
type startPush struct {
	actPush
	starts []push.ActivityState
	at     time.Time
	err    error
	began  time.Time // of the banner that is up, once set
	holds  func(dev string, since time.Time) bool
}

func (p *startPush) HoldsStart(_ context.Context, dev string, since time.Time) bool {
	return p.holds != nil && p.holds(dev, since)
}

func (p *startPush) Activities() []push.Activity {
	list := p.Sender.Activities()
	for i := range list {
		list[i].StartedAt = p.began
	}
	return list
}

func (p *startPush) StartActivity(_ context.Context, a push.Activity, st push.ActivityState, stale time.Time) error {
	p.starts = append(p.starts, st)
	if p.err == nil {
		p.at = stale.Add(-activityStale)
	}
	return p.err
}

func (p *startPush) ActivityStarts() []push.Activity {
	list := p.Sender.ActivityStarts()
	for i := range list {
		list[i].StartedAt = p.at
	}
	return list
}

func (p *startPush) ActivityStartSettled(push.Activity) { p.at = time.Time{} }

type startRig struct {
	*harness
	t   *testing.T
	rec *startPush
	dev testDevice
	now time.Time
}

func newStartRig(t *testing.T) *startRig {
	sender, err := push.New(push.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := &startPush{actPush: actPush{Sender: sender}}
	r := &startRig{harness: newHarness(t, harnessOpts{push: rec}), t: t, rec: rec, now: time.Now()}
	r.dev = r.pairDevice()
	r.asRemote()
	r.srv.deps.Now = func() time.Time { return r.now }
	r.call(http.MethodPost, "/api/push/activity-start", map[string]any{"token": strings.Repeat("0e", 32), "environment": "sandbox"})
	r.step(0, 0) // the first look: nothing waits
	return r
}

func (r *startRig) token() string { return strings.Repeat("0a", 32) }

func (r *startRig) call(method, path string, body any) {
	r.t.Helper()
	if code, _ := r.do(r.authedRequest(method, path, r.dev.ticket, nil, body), nil); code != http.StatusOK {
		r.t.Fatalf("%s %s = %d", method, path, code)
	}
}

// claim is the app sending the banner's own token.
func (r *startRig) claim(waitingOnly bool) {
	r.t.Helper()
	r.call(http.MethodPost, "/api/push/activity", map[string]any{"token": strings.Repeat("0f", 32), "environment": "sandbox", "waiting_only": waitingOnly})
}

// started is a rig with a banner up for w1:p1, its token registered.
func started(t *testing.T) *startRig {
	r := newStartRig(t)
	r.set("w1:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	r.claim(true)
	return r
}

// step lets d pass, looks once and wants that many starts so far.
func (r *startRig) step(d time.Duration, starts int) {
	r.t.Helper()
	r.now = r.now.Add(d)
	r.srv.activityStep(context.Background())
	r.srv.activityStartStep(context.Background())
	if len(r.rec.starts) != starts {
		r.t.Fatalf("starts = %d, want %d", len(r.rec.starts), starts)
	}
}

// connect plays the app's connection to the daemon opening and closing.
func (r *startRig) connect(on bool) {
	r.srv.live.mu.Lock()
	defer r.srv.live.mu.Unlock()
	r.srv.live.conns = map[string]map[int]func(){}
	if on {
		r.srv.live.conns[r.dev.id] = map[int]func(){1: func() {}}
	}
}

func (r *startRig) set(pane string, to herdr.State) {
	r.t.Helper()
	r.now = r.now.Add(time.Second)
	addAgent(r.t, r.harness, pane, "claude", to, r.now)
}

// The first agent that waits starts the banner, the next one updates it, and
// it ends when nobody waits. Only then can a new question start another.
func TestWaitingAgentStartsOneBanner(t *testing.T) {
	r := newStartRig(t)
	r.set("w1:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	if st := r.rec.starts[0]; st.Phase != push.PhaseAway || st.Waiting != 1 || len(st.Rows) != 1 {
		t.Errorf("state = %+v", st)
	}
	r.step(activityTick, 1)
	r.claim(true)
	r.step(activityGrace+activityTick, 1)
	if s := r.rec.sent(); len(s) != 0 {
		t.Fatalf("pushed what the start showed: %+v", s)
	}
	r.set("w2:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	if s := r.rec.sent(); len(s) != 1 || s[0].State.Waiting != 2 || s[0].End {
		t.Fatalf("updates = %+v", s)
	}
	r.set("w1:p1", herdr.StateWorking)
	r.set("w2:p1", herdr.StateWorking)
	r.step(activityTick, 1)
	if s := r.rec.sent(); len(s) != 2 || !s[1].End || s[1].Dismissal.After(r.now) {
		t.Fatalf("no end: %+v", s)
	}
	r.rec.ForgetActivity(r.dev.id) // what the real sender does after an end
	r.set("w1:p1", herdr.StateBlocked)
	r.step(activityTick, 2)
	r.claim(true)
	r.set("w1:p1", herdr.StateWorking)
	r.step(activityTick, 2)
	if s := r.rec.sent(); len(s) != 3 || !s[2].End {
		t.Errorf("the second banner did not end: %+v", s)
	}
}

// iOS held a priority 5 update back for minutes, so the banner went on
// showing an agent that was answered: that is urgent too, also when another
// asks in the same look and the count stays. In a muted space it is not, also
// when the mute came after the question.
func TestAnAnsweredAgentLeavesTheBannerAtOnce(t *testing.T) {
	r := started(t)
	stub := &stubAttention{Supervisor: r.srv.deps.Supervisor.(*supervisor.Supervisor)}
	r.srv.deps.Supervisor = stub
	r.set("w2:p1", herdr.StateBlocked)
	r.set("w3:p1", herdr.StateBlocked)
	r.step(activityGrace+activityTick, 1)
	r.set("w2:p1", herdr.StateWorking)
	r.step(activityTick, 1)
	if s := r.rec.sent(); len(s) != 2 || s[1].State.Waiting != 2 || !s[1].Urgent {
		t.Fatalf("after an answer: %+v", s)
	}
	r.set("w1:p1", herdr.StateWorking)
	r.set("w4:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	if s := r.rec.sent(); len(s) != 3 || s[2].State.Waiting != 2 || !s[2].Urgent {
		t.Fatalf("after an answer and a new question: %+v", s)
	}
	stub.muted = map[string]bool{"w3:p1": true}
	r.step(activityTick, 1)
	r.set("w3:p1", herdr.StateWorking)
	r.step(activityTick, 1)
	if s := r.rec.sent(); len(s) != 4 || s[3].State.Waiting != 1 || s[3].Urgent {
		t.Errorf("after an answer in a muted space: %+v", s)
	}
}

// Swiped away: gone for the questions it showed, back for a new one.
func TestSwipedBannerStaysAwayForTheSameQuestion(t *testing.T) {
	r := newStartRig(t)
	r.set("w1:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	r.claim(true)
	r.set("w2:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	r.call(http.MethodDelete, "/api/push/activity", nil)
	r.step(time.Hour, 1)
	r.set("w3:p1", herdr.StateBlocked)
	r.step(activityTick, 2)
}

// A relay that cannot start a banner is asked once for each question.
func TestAFailedStartIsNotRepeated(t *testing.T) {
	r := newStartRig(t)
	r.rec.err = errors.New("relay: HTTP 400")
	r.set("w1:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	r.step(time.Hour, 1)
	r.set("w2:p1", herdr.StateBlocked)
	r.step(activityTick, 2)
}

// Until the app has sent a started banner's token, a second start would be a
// second banner. Opening the app settles it.
func TestNoSecondStartBeforeTheBannersToken(t *testing.T) {
	r := newStartRig(t)
	r.set("w1:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	r.set("w2:p1", herdr.StateBlocked)
	r.step(20*time.Minute, 1)
	r.connect(true)
	r.step(activityTick, 1)
	r.connect(false)
	r.set("w3:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	r.step(activityGrace, 2)
}

// With the app open it shows the question itself; the banner comes once the
// app has been away for the grace time and the question is still open.
func TestNoStartWhileTheAppIsOpen(t *testing.T) {
	r := newStartRig(t)
	r.connect(true)
	r.set("w1:p1", herdr.StateBlocked)
	r.step(time.Hour, 0)
	r.connect(false)
	r.step(activityTick, 0)
	r.step(activityGrace, 1)
}

func TestNoStart(t *testing.T) {
	for name, prepare := range map[string]func(*startRig){
		"the setting is off": func(r *startRig) { r.call(http.MethodDelete, "/api/push/activity-start", nil) },
		"the space is muted": func(r *startRig) { r.srv.deps.Supervisor = &stubAttention{muted: map[string]bool{"w1:p1": true}} },
	} {
		t.Run(name, func(t *testing.T) {
			r := newStartRig(t)
			prepare(r)
			r.set("w1:p1", herdr.StateBlocked)
			r.step(time.Hour, 0)
		})
	}
}

// A banner that is still right is sent again before iOS calls it out of
// date, outside Apple's budget, and ended before iOS would keep a dead one.
func TestLongWait(t *testing.T) {
	r := started(t)
	last := r.now
	for r.now.Sub(last) < 24*time.Minute {
		r.step(activityTick, 1)
	}
	if s := r.rec.sent(); len(s) != 0 {
		t.Fatalf("sent too early: %+v", s)
	}
	for len(r.rec.sent()) < 14 {
		r.step(activityTick, 1)
		if r.now.Sub(last) > activityStale {
			t.Fatal("the banner went out of date")
		}
		if s := r.rec.sent(); len(s) > 0 && s[len(s)-1].Stale.Equal(r.now.Add(activityStale)) {
			last = r.now
			if s[len(s)-1].Urgent || s[len(s)-1].End {
				t.Fatalf("not a quiet update: %+v", s[len(s)-1])
			}
		}
	}
	r.now = r.srv.deps.Push.Activities()[0].At.Add(push.ActivityLifetime - time.Minute)
	r.step(0, 1)
	if s := r.rec.sent(); !s[len(s)-1].End {
		t.Error("not ended before the limit")
	}
}

// The app's updates go stale sooner than the daemon's: once it is gone, the
// daemon sends the banner again though nothing changed.
func TestBannerIsSentAgainWhenTheAppLeaves(t *testing.T) {
	r := started(t)
	r.connect(true)
	r.step(activityTick, 1)
	r.connect(false)
	r.step(activityGrace, 1)
	if s := r.rec.sent(); len(s) != 1 || s[0].End || s[0].Urgent {
		t.Errorf("updates = %+v", s)
	}
}

// A failed end is tried again once a minute, not at every look.
func TestFailedEndIsNotHammered(t *testing.T) {
	r := started(t)
	r.rec.fail = errors.New("relay: HTTP 502")
	r.set("w1:p1", herdr.StateWorking)
	for range int(time.Hour / activityTick) {
		r.step(activityTick, 1)
	}
	if n := len(r.rec.sent()); n < 55 || n > 60 {
		t.Errorf("%d pushes in an hour", n)
	}
}

// Who keeps a banner up, and who ends it.
func TestWhenTheBannerEnds(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*startRig)
		ends   bool
	}{
		"voice took it over":     {func(r *startRig) { r.claim(false); r.set("w1:p1", herdr.StateWorking) }, false},
		"the app is open":        {func(r *startRig) { r.connect(true); r.set("w1:p1", herdr.StateWorking) }, false},
		"only a muted one waits": {func(r *startRig) { r.srv.deps.Supervisor = &stubAttention{muted: map[string]bool{"w1:p1": true}} }, true},
		"somebody still waits":   {func(*startRig) {}, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := started(t)
			c.change(r)
			r.step(activityTick, 1)
			s := r.rec.sent()
			if ended := len(s) > 0 && s[len(s)-1].End; ended != c.ends {
				t.Errorf("ended = %v, updates %+v", ended, s)
			}
		})
	}
}

// What waited before the daemon started does not start a banner.
func TestRestartStartsNothingForOldQuestions(t *testing.T) {
	r := newStartRig(t)
	r.set("w1:p1", herdr.StateBlocked)
	r.srv.activityWatch = activityWatch{}
	r.step(activityTick, 0)
	r.step(time.Hour, 0)
}

// A start whose token never came holds off a second one until iOS calls that
// banner out of date.
func TestAStartWithoutATokenHoldsUntilItIsStale(t *testing.T) {
	r := newStartRig(t)
	r.set("w1:p1", herdr.StateBlocked)
	r.step(activityTick, 1)
	r.set("w2:p1", herdr.StateBlocked)
	r.step(activityStale-time.Minute, 1)
	r.step(2*time.Minute, 1)
	r.set("w3:p1", herdr.StateBlocked)
	r.step(activityTick, 2)
}

// The end before iOS's limit counts from the start, not from a late token.
func TestALateTokenDoesNotMoveTheEnd(t *testing.T) {
	r := started(t)
	r.rec.began = r.rec.Sender.Activities()[0].At.Add(-time.Hour)
	r.now = r.rec.began.Add(push.ActivityLifetime - time.Minute)
	r.step(0, 1)
	if s := r.rec.sent(); len(s) != 1 || !s[0].End {
		t.Errorf("updates = %+v", s)
	}
}
