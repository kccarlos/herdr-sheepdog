package projects

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// Guards against more agents than allowed: both commands pass the first look,
// and only the check in the same step as the write can refuse the second.
func TestTwoStartsForTheLastPlace(t *testing.T) {
	for _, limit := range []string{CodeLimitAtOnce, CodeLimitComputer} {
		t.Run(limit, func(t *testing.T) {
			r := newRig(t)
			ids := []string{r.id, r.id}
			if limit == CodeLimitAtOnce {
				r.act(Act{Verb: ActSettings, N: 1})
			} else {
				ids[1] = r.create("Second")
				third := r.create("Third")
				for id, n := range map[string]int{ids[0]: 3, ids[1]: 2, third: 2} {
					_ = r.e.change(id, 0, func(_ *entry, p *Project) error {
						p.AtOnce = MaxAtOnce
						for i := range n {
							p.Runs = append(p.Runs, Run{ID: fmt.Sprintf("t%d", i+50), Role: RoleThread, Phase: PhaseAsked})
						}
						return nil
					})
				}
			}
			var both sync.WaitGroup
			both.Add(2)
			r.onReady = func() { both.Done(); both.Wait() }
			replies := make([]Reply, 2)
			var wg sync.WaitGroup
			for i, id := range ids {
				p, _ := r.e.get(id)
				c := Command{ID: fmt.Sprintf("s-%d", i), Key: p.run("l1").Key, Verb: VerbStart, Text: "Links", Flags: map[string][]string{"brief": {"Check them"}}}
				wg.Go(func() { replies[i], _ = r.e.Report(t.Context(), c) })
			}
			wg.Wait()
			r.e.wg.Wait()
			if replies[0].OK == replies[1].OK || replies[0].Code+replies[1].Code != limit {
				t.Fatalf("replies %+v", replies)
			}
		})
	}
}

// Guards against a stop that does not stop: a new thread, a wake, a task for a
// thread that was still starting, or a page that says all is quiet.
func TestStopAll(t *testing.T) {
	r := newRig(t)
	works, done := r.thread("Goes on"), r.thread("Is done")
	r.ok(done, VerbResult, "", found)
	r.rest(done)
	started, goOn := make(chan struct{}), make(chan struct{})
	r.set(r.pane("l1"), func(a *AgentNow) { a.State = herdr.StateWorking })
	r.onStart = func(StartSpec) error { close(started); <-goOn; return nil }
	r.ok("l1", VerbStart, "", "Comes up late", "brief", "Do it")
	<-started
	r.onInterrupt = func(pane string) bool {
		if p := r.onDisk(); p.Hold != HoldStopped {
			t.Errorf("interrupted before the stop was written: hold %q", p.Hold)
		} else if p.Stop.Of != 3 || p.Stop.Done < 1 || p.Stop.Done == 3 {
			t.Errorf("while it stops, a client reads %d of %d", p.Stop.Done, p.Stop.Of)
		}
		return pane != r.pane(works)
	}
	v := r.act(Act{Verb: ActStop})
	close(goOn)
	r.e.wg.Wait()
	r.sent("l1")
	r.sent("t3")
	r.tick(time.Hour)
	want := &StopResult{Stopped: []string{"l1", "t3"}, NotStopped: []NotStopped{{Run: works, Say: "Goes on is still working."}},
		Roles: map[string]string{"l1": RoleLead, "t3": RoleThread, works: RoleThread}, Done: 3, Of: 3}
	if !reflect.DeepEqual(v.Stop, want) || v.Hold != HoldStopped || v.Line != "Stopped" {
		t.Fatalf("stop %+v, hold %q, line %q", v.Stop, v.Hold, v.Line)
	}
	r.refused(CodeHeld, "l1", VerbStart, "", "Another", "brief", "Do it")
	r.refused(CodeHeld, "l1", VerbTell, done, "Go on with the blog")
	if got := append(r.sent("l1"), r.sent("t3")...); len(got) > 0 {
		t.Fatalf("typed after Stop all: %q", got)
	}
	r.rest(works) // its turn ends later
	r.tick(0)
	if v := r.view(); len(v.Stop.NotStopped) != 0 || v.Runs[0].Status != PhaseStopped || v.Waiting != (Waiting{1, WhyHold}) {
		t.Fatalf("after its end: %+v, %s, %+v", v.Stop, v.Runs[0].Status, v.Waiting)
	}
	if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "What is done?"}); err != nil || r.project().Hold != HoldStopped {
		t.Fatalf("say = %v, hold %q: a question is no permission to go on", err, r.project().Hold)
	}
	if v := r.act(Act{Verb: ActContinue}); v.Hold != "" || v.Stop != nil {
		t.Fatalf("continue left %q %+v", v.Hold, v.Stop)
	}
	r.tick(time.Hour)
	if got := r.sent("t3"); len(got) != 0 || r.project().run("t3").Phase != PhaseStopped {
		t.Fatalf("a thread that was stopped while it started began after Continue: %q", got)
	}
}

// Guards against a place that a thread keeps although it never comes up, and
// against giving up while the owner has not answered its first question.
func TestThreadThatDoesNotGetItsTask(t *testing.T) {
	r := newRig(t)
	r.ok("l1", VerbStart, "", "Links", "brief", "Check them")
	r.e.wg.Wait()
	r.set(r.pane("t1"), func(a *AgentNow) { a.Question = "act-1" })
	r.tick(0)
	r.tick(time.Hour)
	if got := r.project().run("t1").Phase; got != PhaseStarting {
		t.Fatalf("at a question it is %s", got)
	}
	r.set(r.pane("t1"), func(a *AgentNow) { a.Question, a.State = "", herdr.StateWorking })
	r.tick(0)
	r.tick(BriefWait)
	r.tick(WakeDelay)
	if got := r.sent("l1"); r.project().run("t1").Phase != PhaseFailed || len(got) != 1 || !strings.Contains(got[0], "failed: It was not ready") {
		t.Fatalf("phase %s, the lead got %q", r.project().run("t1").Phase, got)
	}
}

// Guards against a text that arrives after the stop looked: the interrupt has
// to wait for a task that is being typed.
func TestStopWaitsForATextOnItsWay(t *testing.T) {
	r := newRig(t)
	r.ok("l1", VerbStart, "", "Links", "brief", "Check them")
	r.e.wg.Wait()
	typing, goOn, stop := make(chan struct{}), make(chan struct{}), make(chan struct{})
	r.onDeliver = func(Run, string) error { close(typing); <-goOn; return nil }
	var interrupted []string
	r.onInterrupt = func(pane string) bool { interrupted = append(interrupted, pane); return true }
	r.e.step()
	<-typing
	go func() { r.act(Act{Verb: ActStop}); close(stop) }()
	for r.project().Hold != HoldStopped { // until the stop is written
		time.Sleep(time.Millisecond) // sleep-ok: polls a state that lasts
	}
	close(goOn)
	<-stop
	r.e.wg.Wait()
	if p := r.project(); p.run("t1").Phase != PhaseStopped || !reflect.DeepEqual(interrupted, []string{r.pane("t1")}) {
		t.Fatalf("phase %s, interrupted %v", p.run("t1").Phase, interrupted)
	}
}

// Guards against typing into a question or the owner's words, and against a
// report that is lost when it could not go.
func TestWakeThatMayNotGoKeepsItsItems(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	r.ok(id, VerbResult, "", found, "not-done", "The blog.")
	r.tick(WakeDelay - time.Second)
	if got := r.sent("l1"); len(got) > 0 {
		t.Fatalf("woken before %s: %q", WakeDelay, got)
	}
	refusals := []error{ErrGone, ErrSession, errors.New("other")}
	for _, c := range []string{WaitBusy, WaitAsks, WaitMenu, WaitTyping, WaitOwnerFirst, WaitUnreachable} {
		refusals = append(refusals, ErrWait{c})
	}
	tries := 0
	for _, refusal := range refusals {
		r.onDeliver = func(Run, string) error { tries++; return refusal }
		r.tick(Tick)
		p := r.project()
		if len(p.Queue) != 1 || p.Queue[0].Sent != 0 || len(p.Wakes) != 0 || p.Hold != "" {
			t.Fatalf("%v: queue %+v, wakes %v, hold %q", refusal, p.Queue, p.Wakes, p.Hold)
		}
	}
	if tries != len(refusals) {
		t.Fatalf("%d tries of %d", tries, len(refusals))
	}
	r.onDeliver = func(Run, string) error {
		if p := r.onDisk(); p.Deliveries[len(p.Deliveries)-1].State != DeliverySending {
			t.Error("typed before the record said sending")
		}
		return nil
	}
	r.tick(Tick)
	r.rest("l1")
	r.tick(time.Minute)
	got := r.sent("l1")
	if len(got) != 1 || len(r.project().Queue) != 0 {
		t.Fatalf("sent %q, queue %+v", got, r.project().Queue)
	}
	has(t, got[0], "] 1 report. ", `> t1 "Links" returned: `+found, "Not done: The blog. Question: none.", r.project().run("l1").Key+" status")
}

// Guards against work done twice: a text that may have arrived never goes
// again, whether Deliver says so or the daemon died while it typed.
func TestUnsureIsNeverSentAgain(t *testing.T) {
	for _, died := range []bool{false, true} {
		t.Run(fmt.Sprintf("died=%v", died), func(t *testing.T) {
			r := newRig(t)
			r.ok(r.thread("Links"), VerbResult, "", found)
			var disk []byte
			r.onDeliver = func(Run, string) error {
				disk, _ = os.ReadFile(filepath.Join(r.dir, r.id, recordFile))
				return ErrUnsure
			}
			r.tick(WakeDelay)
			if got := r.sent("l1"); len(got) != 1 {
				t.Fatalf("sent %q", got)
			}
			want := HoldUnsure
			if died { // the record as it was while it typed
				if err := os.WriteFile(filepath.Join(r.dir, r.id, recordFile), disk, 0o600); err != nil {
					t.Fatal(err)
				}
				r.restart()
			}
			if p := r.project(); p.Hold != want || len(p.Queue) != 0 || p.Deliveries[len(p.Deliveries)-1].State != DeliveryUnsure || p.WakesAlone != 1 {
				t.Fatalf("hold %q, queue %+v, deliveries %+v", p.Hold, p.Queue, p.Deliveries)
			}
			r.onDeliver = nil
			r.tick(time.Hour)
			r.act(Act{Verb: ActContinue})
			r.tick(time.Hour)
			if got := r.sent("l1"); len(got) != 0 {
				t.Fatalf("sent again: %q", got)
			}
			if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "How far are we?"}); err != nil {
				t.Fatal(err)
			}
			got := r.sent("l1")
			if len(got) != 1 || !strings.HasPrefix(got[0], "How far are we?\n\n[sheepdog "+r.id) {
				t.Fatalf("sent %q", got)
			}
			has(t, got[0], "may not have reached you. Run status.")
		})
	}
}

// Guards against a daemon that goes on by itself after it was started again.
func TestRestartHoldsOpenWork(t *testing.T) {
	r := newRig(t)
	r.restart()
	if hold := r.project().Hold; hold != "" {
		t.Fatalf("nothing is open, and the hold is %q", hold)
	}
	id, other := r.thread("Links"), r.thread("Pictures")
	r.ok(id, VerbResult, "", found)
	r.sent(other)
	r.rest(other)
	r.restart()
	r.tick(time.Hour)
	r.tick(time.Hour)
	if got := append(r.sent("l1"), r.sent(other)...); len(got) != 0 || r.project().Hold != HoldRestart {
		t.Fatalf("hold %q, sent %q", r.project().Hold, got)
	}
	r.refused(CodeHeld, "l1", VerbStart, "", "Another", "brief", "Do it")
	said, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "Go on."})
	if ev := r.project().Events; ev[len(ev)-1].Kind != EventIncluded || ev[len(ev)-1].Count != 1 {
		t.Fatalf("last event %+v", ev[len(ev)-1])
	}
	if err != nil || said != (Said{Kind: SaidSent, Included: 1}) || r.project().Hold != "" {
		t.Fatalf("say = %+v %v, hold %q", said, err, r.project().Hold)
	}
	got := r.sent("l1")
	if len(got) != 1 || !strings.HasPrefix(got[0], "Go on.\n\n[sheepdog ") {
		t.Fatalf("the owner's words go first: %q", got)
	}
}

// Guards against a project that wakes its lead without end, or floods it.
func TestWakeLimits(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	wakes := func(n int) (got int) {
		for range n {
			r.ok(id, VerbAsk, "", "Which page is next?")
			r.tick(WakeDelay)
			r.rest("l1")
			got += len(r.sent("l1"))
		}
		return got
	}
	if n := wakes(WakesPerHour + 2); n != WakesPerHour {
		t.Fatalf("%d wakes in an hour", n)
	}
	if v := r.view(); v.Waiting != (Waiting{1, WhyHour}) { // the newer question took the older one's place
		t.Fatalf("waiting %+v", v.Waiting)
	}
	for r.project().WakesAlone < WakesAlone {
		r.tick(time.Hour)
		r.rest("l1")
		wakes(1)
	}
	r.sent("l1")
	r.tick(2 * time.Hour)
	wakes(1)
	if v := r.view(); len(r.sent("l1")) != 0 || v.Waiting.Why != WhyOwner || v.Line != "Waits for you" || v.LineKind != LineHeld {
		t.Fatalf("waiting %+v, line %q", v.Waiting, v.Line)
	}
	r.act(Act{Verb: ActContinue})
	r.tick(0)
	if got := r.sent("l1"); len(got) != 1 {
		t.Fatalf("after Continue: %q", got)
	}
}

// Guards against a batch that cuts off or drops reports.
func TestLongReportsGoInTurns(t *testing.T) {
	r := newRig(t)
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error {
		for i := range 14 {
			size := 10
			if i == 12 {
				size = 2 * WakeChars
			}
			p.queue("l1", ItemResult, fmt.Sprintf("t%d", i+1), fmt.Sprintf("<%d>", i)+strings.Repeat("x", size), e0)
		}
		return nil
	})
	all := ""
	for range 4 {
		r.tick(WakeDelay)
		for _, text := range r.sent("l1") {
			if n := strings.Count(text, "\n> <"); n > WakeItems || len([]rune(text)) > WakeChars+1000 {
				t.Fatalf("%d reports, %d characters", n, len(text))
			}
			all += text
		}
		r.rest("l1")
	}
	for i := range 14 {
		if n := strings.Count(all, fmt.Sprintf("> <%d>", i)); n != 1 {
			t.Errorf("report %d went %d times", i, n)
		}
	}
}

var e0 = time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)

// Guards against a thread that is lost when it says nothing, and against
// reminding it without end.
func TestSilentThread(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	r.sent(id)
	r.rest(id)
	r.tick(RestWait - time.Second)
	if got := r.sent(id); len(got) != 0 {
		t.Fatalf("reminded too early: %q", got)
	}
	r.tick(time.Second)
	got := r.sent(id)
	if len(got) != 1 || !strings.Contains(got[0], "You ended your turn without a report.") {
		t.Fatalf("reminder %q", got)
	}
	r.rest(id)
	r.set(r.pane(id), func(a *AgentNow) { a.Question = "act-1" })
	r.tick(time.Hour)
	if v := r.view(); v.Runs[0].Status != StatusWaiting || v.NeedsYou != 1 {
		t.Fatalf("a thread at a question is not silent: %s", v.Runs[0].Status)
	}
	r.set(r.pane(id), func(a *AgentNow) { a.Question = "" })
	r.tick(0)
	r.tick(time.Hour)
	if p := r.project(); p.run(id).Phase != PhaseSilent || len(r.sent(id)) != 0 || len(r.sent("l1")) != 1 {
		t.Fatalf("phase %s, queue %+v", p.run(id).Phase, p.Queue)
	}
	r.ok(id, VerbResult, "", found)
	if p := r.project(); p.run(id).Phase != PhaseReturned {
		t.Fatalf("a late result leaves it %s", p.run(id).Phase)
	}
}

// Guards against going on by itself after the quota ran out, and against a
// Continue that the same old stop undoes at once.
func TestQuotaHold(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	r.rest(id)
	r.set(r.pane(id), func(a *AgentNow) { a.Stop = &workerlog.TurnError{Kind: workerlog.StopQuota, ResetsAt: "14:10"} })
	r.tick(time.Hour)
	if v := r.view(); v.Hold != HoldQuota || v.Line != "Links is at its usage limit until 14:10" || v.HoldUntil == nil || v.HoldUntil.Format("15:04") != "14:10" || v.Runs[0].Status != PhaseFailed || len(r.sent("l1")) != 0 {
		t.Fatalf("hold %q, line %q, %s", v.Hold, v.Line, v.Runs[0].Status)
	}
	if len(r.notices) != 1 || !r.notices[0].NeedsYou {
		t.Fatalf("notices %+v", r.notices)
	}
	r.act(Act{Verb: ActContinue})
	r.tick(time.Minute)
	if v := r.view(); v.Hold != "" || len(r.sent("l1")) != 1 {
		t.Fatalf("after Continue: hold %q", v.Hold)
	}
	r.restart() // the old stop still stands in the agent's record
	r.tick(time.Minute)
	if len(r.notices) != 1 || r.project().Hold != "" {
		t.Fatalf("told again after a restart: hold %q, %+v", r.project().Hold, r.notices)
	}

	// The supervisor is quiet about it, so the lead's stop is told under another hold too.
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error { p.hold(HoldUnsure, sayUnsure, e0); return nil })
	r.tick(0)
	r.rest("l1")
	r.set(r.pane("l1"), func(a *AgentNow) { a.Stop = &workerlog.TurnError{Kind: workerlog.StopQuota} })
	r.tick(0)
	if v := r.view(); v.Line != "The lead is at its usage limit" || len(r.notices) != 2 {
		t.Fatalf("line %q, notices %+v", v.Line, r.notices)
	}
	r.rest("l1")
	r.act(Act{Verb: ActContinue})
	r.windows = []cli.UsageWindow{{Left: 9}}
	r.refused(CodeQuota, "l1", VerbStart, "", "Another", "brief", "Do it")
	r.tick(UsageKept)
	r.windows = []cli.UsageWindow{{Left: 9, Model: "Opus"}, {Left: 50}}
	r.ok("l1", VerbStart, "", "Another", "brief", "Do it", "model", "sonnet")
}

// Guards against a push for each thread, or the same one twice.
func TestOnePushWhenAllIsDone(t *testing.T) {
	r := newRig(t)
	a, b, c := r.thread("Links"), r.thread("Pictures"), r.thread("Forms")
	r.rest(c)
	r.set(r.pane(c), func(a *AgentNow) { a.Stop = &workerlog.TurnError{Kind: workerlog.StopServerError} })
	r.tick(0)
	if v := r.view(); v.Line != "Forms stopped with an error · 2 working" || v.LineKind != LineFailed {
		t.Fatalf("line %q, %s", v.Line, v.LineKind)
	}
	turn := func(id string) {
		r.ok(id, VerbResult, "", found, "not-done", "The blog")
		r.rest(id)
		r.tick(WakeDelay)
		r.rest("l1")
		r.tick(0)
	}
	turn(a)
	if len(r.notices) != 0 {
		t.Fatalf("a thread is open: %+v", r.notices)
	}
	r.ok(b, VerbResult, "", found, "not-done", "The blog")
	r.rest(b)
	r.tick(WakeDelay)
	r.restart() // while the lead is in that turn: the push is neither lost nor repeated
	r.rest("l1")
	r.tick(0)
	r.restart()
	r.tick(time.Hour)
	if len(r.notices) != 1 || r.notices[0].Text != "Garden site is ready. Two things were left out. 1 thread did not finish." {
		t.Fatalf("notices %+v", r.notices)
	}
}

// Guards against a list that says "done" while something is open, or whose time
// jumps when the owner only looks or writes a note.
func TestReadyAt(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	r.ok(id, VerbResult, "", found)
	r.rest(id)
	for range 2 { // the report waits, then the lead works on it
		if at := r.view().ReadyAt; at != nil {
			t.Fatalf("ready at %s", at)
		}
		r.tick(WakeDelay)
	}
	r.rest("l1")
	want := r.clock().UTC()
	r.tick(time.Minute)
	same := func(what string) {
		t.Helper()
		if at := r.view().ReadyAt; at == nil || !at.Equal(want) {
			t.Fatalf("%s: ready at %v, want %s", what, at, want)
		}
	}
	same("done")
	r.act(Act{Verb: ActNote, Text: "The old site stays up."})
	r.set(r.pane("l1"), func(a *AgentNow) { a.State, a.Since = herdr.StateDone, r.now })
	r.tick(time.Hour)
	same("after a note and a look")
	r.restart()
	r.tick(time.Minute)
	same("after a restart")
	r.ok("l1", VerbTell, id, "Go on with the blog")
	if at := r.view().ReadyAt; at != nil {
		t.Fatalf("a thread goes on, and it is ready at %s", at)
	}
}

// Guards against a fresh lead that knows nothing, an old one that still acts,
// and a project without a lead when the start fails.
func TestFreshLead(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	r.ok("l1", VerbState, "", "Theme is in.")
	r.ok(id, VerbResult, "", found)
	old := r.project().run("l1")
	r.onStart = func(StartSpec) error { return errors.New("The terminal did not open.") } //nolint:staticcheck // a sentence for a person
	if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActLead, Target: HowFresh}); codeOf(err) != CodeStartFailed || r.project().lead().ID != "l1" {
		t.Fatalf("a failed start: %v, lead %s", err, r.project().lead().ID)
	}
	r.onStart = nil
	r.set(old.Pane, func(a *AgentNow) { a.State = herdr.StateWorking })
	if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActLead, Target: HowFresh}); codeOf(err) != CodeLeadBusy {
		t.Fatalf("while it works: %v", err)
	}
	r.rest("l1")
	r.act(Act{Verb: ActLead, Target: HowFresh})
	r.tick(0)
	got := r.sent("l2")
	if len(got) != 1 || len(r.sent("l1")) != 0 || !reflect.DeepEqual(r.closed, []string{old.Pane}) {
		t.Fatalf("handover %q, closed %v", got, r.closed)
	}
	has(t, got[0], "You take over from an earlier lead.", "> Theme is in.", `> t1 "Links", returned 09:00, not checked: `+found)
	c := Command{ID: "old", Key: old.Key, Verb: VerbStatus}
	if reply, _ := r.e.Report(t.Context(), c); reply.Code != CodeBadKey {
		t.Fatalf("the old lead's key: %+v", reply)
	}
	r.rest("l2")
	r.tick(WakeDelay)
	if got := r.sent("l2"); len(got) != 1 || !strings.Contains(got[0], found) {
		t.Fatalf("the report that waited: %q", got)
	}
	r.rest("l2")
	if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "/clear"}); err != nil {
		t.Fatal(err)
	}
	r.sent("l2")
	r.rest("l2")
	r.set(r.pane("l2"), func(a *AgentNow) { a.Session = "another" })
	if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "And now?"}); err != nil {
		t.Fatal(err)
	}
	if got := r.sent("l2"); len(got) != 1 || !strings.Contains(got[0], "You take over") || strings.Contains(got[0], "> /clear") {
		t.Fatalf("after /clear: %q", got)
	}
}

// Guards against a lead that after Open again has to ask for its own command,
// and against a second one from a second tap.
func TestOpenAgain(t *testing.T) {
	r := newRig(t)
	r.mu.Lock()
	delete(r.agents, r.e.all[r.id].p.lead().Pane)
	r.mu.Unlock()
	if v := r.view(); v.Lead.State != LeadGone || v.Line != "The lead is not running" {
		t.Fatalf("lead %s, line %q", v.Lead.State, v.Line)
	}
	r.act(Act{Verb: ActLead, Target: HowReopen})
	r.act(Act{Verb: ActLead, Target: HowReopen})
	if len(r.reopens) != 1 || !reflect.DeepEqual(r.reopens[0].Args, r.starts[0].Args) || len(r.starts[0].Args) == 0 {
		t.Fatalf("reopened with %+v, started with %q", r.reopens, r.starts[0].Args)
	}
}

// Guards against a note that stands there twice because its answer was lost.
func TestSameNoteTwice(t *testing.T) {
	r := newRig(t)
	note := Act{Verb: ActNote, Text: "The old site stays up."}
	r.act(note)
	if v := r.act(note); len(v.Notes) != 1 {
		t.Fatalf("notes %+v", v.Notes)
	}
	r.tick(noteAgain)
	if v := r.act(note); len(v.Notes) != 2 {
		t.Fatalf("a minute later it is meant: %+v", v.Notes)
	}
}

// Guards against a project that forgets or changes what the owner said, and
// against words for a lead that cannot take them.
func TestSay(t *testing.T) {
	r := newRig(t)
	w := Words{Text: "The old site stays up.", Heard: voiceHeard}
	if _, err := r.e.Say(t.Context(), DevVoice, r.id, w); err != nil {
		t.Fatal(err)
	}
	want := w.Text + "\n(heard: \"" + voiceHeard + "\")\n" + saidAloud
	if got := r.sent("l1"); len(got) != 1 || got[0] != want {
		t.Fatalf("sent %q", got)
	}
	p := r.project()
	if m := p.Words[len(p.Words)-1]; m.Text != w.Text || m.Heard != w.Heard {
		t.Fatalf("kept %+v", m)
	}
	r.ok(r.thread("Links"), VerbResult, "", found)
	said, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "Wait."}) // the lead works
	if err != nil || said != (Said{Kind: SaidHeld}) || !reflect.DeepEqual(r.holds, []string{"Wait."}) || len(r.project().Queue) != 1 {
		t.Fatalf("held: %+v %v %q", said, err, r.holds)
	}
	kept := len(r.project().Words)
	r.rest("l1")
	r.tick(0)
	if p := r.project(); len(p.Words) != kept || len(p.Held) != 1 {
		t.Fatalf("held words count as said: %+v", p.Words)
	}
	r.heldGoes(r.pane("l1"))
	r.tick(0)
	if p := r.project(); len(p.Words) != kept+1 || p.Words[kept].Text != "Wait." || len(p.Held) != 0 {
		t.Fatalf("held words that went: %+v, %+v", p.Words, p.Held)
	}
	kept++
	r.rest("l1")
	r.sent("l1")
	for code, refusal := range map[string]error{CodeLeadAsks: ErrWait{WaitMenu}, CodeTyping: ErrWait{WaitTyping}, CodeUnreachable: ErrWait{WaitUnreachable}, CodeLeadGone: ErrGone} {
		r.onDeliver = func(Run, string) error { return refusal }
		if _, err := r.e.Say(t.Context(), "phone", r.id, w); codeOf(err) != code {
			t.Errorf("%v: %v, want %s", refusal, err, code)
		}
	}
	if p := r.project(); len(p.Words) != kept || len(p.Queue) != 1 || p.Queue[0].Sent != 0 {
		t.Fatalf("words that were refused are kept: %+v, queue %+v", p.Words, p.Queue)
	}
	r.onDeliver = nil
	// A command of the program takes what stands below it with it.
	for _, text := range []string{"/compact", "# remember this", "& fix it"} {
		if _, err := r.e.Say(t.Context(), DevVoice, r.id, Words{Text: text, Heard: "x"}); err != nil {
			t.Fatal(err)
		}
		if got := r.sent("l1"); len(got) != 1 || got[0] != text {
			t.Fatalf("it goes alone: %q", got)
		}
		r.rest("l1")
	}
	// And one that begins with ! is run in a shell at once, past any permission question.
	for _, state := range []herdr.State{herdr.StateIdle, herdr.StateWorking} {
		r.set(r.pane("l1"), func(a *AgentNow) { a.State = state })
		if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: " !git status"}); codeOf(err) != CodeBadInput {
			t.Errorf("%s: say = %v", state, err)
		}
	}
	if got := r.sent("l1"); len(got) != 0 || slices.Contains(r.holds, "!git status") {
		t.Errorf("sent %q, held %q", got, r.holds)
	}
}

// Guards against two taps on a card that give the lead two answers, and a card
// that is gone although the answer did not arrive.
func TestDecision(t *testing.T) {
	r := newRig(t)
	r.ok("l1", VerbDecide, "", "Keep the blog?", "option", "Keep", "option", "Drop", "reason", "It has no new posts.")
	r.refused(CodeBadInput, "l1", VerbDecide, "", "And this?", "reason", strings.Repeat("x", MaxReason+1))
	r.ok("l1", VerbDecide, "", "A later one?")
	if d := r.view().OpenDecision; d == nil || d.N != 1 || d.Reason != "It has no new posts." {
		t.Fatalf("the oldest open decision is %+v", d)
	}
	has(t, r.ok("l1", VerbStatus, "", "").Say, "> Keep the blog? (Keep / Drop) Reason: It has no new posts.")
	if _, err := r.e.Act(t.Context(), "phone", r.id, Act{Verb: ActDecide, N: 2, On: true}); err != nil {
		t.Fatal(err)
	}
	r.e.wg.Wait()
	if len(r.notices) != 2 || !slices.ContainsFunc(r.notices, func(n Notice) bool { return n.Text == "Garden site asks: Keep the blog?" }) {
		t.Fatalf("notices %+v", r.notices)
	}
	option := 0
	answer := Act{Verb: ActDecide, N: 1, Option: &option}
	r.onDeliver = func(Run, string) error { return ErrWait{WaitTyping} }
	_, err := r.e.Act(t.Context(), "phone", r.id, answer)
	if codeOf(err) != CodeTyping || len(r.view().Decisions) != 1 {
		t.Fatalf("an answer that did not go: %v", err)
	}
	// What to do is about the answer, not about a message.
	if ref := (*factory.Refusal)(nil); !errors.As(err, &ref) || !strings.HasSuffix(ref.Fix, "then answer again.") {
		t.Errorf("fix %+v", ref)
	}
	var second error
	r.onDeliver = func(Run, string) error { // the other tap comes while the first answer is typed
		_, second = r.e.Act(t.Context(), "phone", r.id, answer)
		return nil
	}
	r.act(answer)
	got := append(r.sent("l1"), r.holds...)
	if len(got) != 1 || got[0] != `About "Keep the blog?": Keep` || codeOf(second) != CodeUnknownItem {
		t.Fatalf("sent %q, the second tap %v", got, second)
	}
	v := r.view()
	if last := v.Events[len(v.Events)-1]; len(v.Decisions) != 0 || last.Say != "You chose Keep." {
		t.Fatalf("decisions %+v, last event %+v", v.Decisions, last)
	}
}

// Guards against an answer that counts although it never went, and against a
// question that is asked again while the answer is on its way.
func TestAnswerInTheHeldMessage(t *testing.T) {
	r := newRig(t)
	r.ok("l1", VerbDecide, "", "Keep the blog?", "option", "Keep", "option", "Drop")
	r.set(r.pane("l1"), func(a *AgentNow) { a.State = herdr.StateWorking })
	option := 1
	answer := Act{Verb: ActDecide, N: 1, Option: &option}
	v := r.act(answer)
	if len(v.Decisions) != 1 || v.Decisions[0].Answer != "Drop" || v.OpenDecision != nil || v.NeedsYou != 0 {
		t.Fatalf("while it waits: %+v, needs %d", v.Decisions, v.NeedsYou)
	}
	if _, err := r.e.Act(t.Context(), "phone", r.id, answer); codeOf(err) != CodeUnknownItem {
		t.Fatalf("answered twice: %v", err)
	}
	r.tick(0)
	r.heldBack(r.pane("l1"))
	r.tick(0)
	if v := r.view(); v.OpenDecision == nil || v.OpenDecision.Answer != "" || v.NeedsYou != 1 || v.Line != "The lead needs you" {
		t.Fatalf("taken back: %+v, line %q", v.OpenDecision, v.Line)
	}
	r.act(answer)
	if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "And hurry."}); err != nil { // the whole has another id now
		t.Fatal(err)
	}
	r.tick(0)
	r.heldGoes(r.pane("l1"))
	r.tick(0)
	p := r.project()
	if d := p.Decisions[0]; !d.Closed || d.Answer != "Drop" || len(p.Words) != 3 || p.Events[len(p.Events)-1].Say != "You chose Drop." {
		t.Fatalf("gone: %+v, words %+v", d, p.Words)
	}
}

// Guards against Stop all that a held message undoes, and against an unsent
// message that blocks the project without a word.
func TestUnsentMessage(t *testing.T) {
	r := newRig(t)
	r.ok(r.thread("Links"), VerbResult, "", found)
	r.set(r.pane("l1"), func(a *AgentNow) { a.State = herdr.StateWorking })
	if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "And lint."}); err != nil {
		t.Fatal(err)
	}
	r.rest("l1") // the message would go in a moment
	if v := r.act(Act{Verb: ActStop}); v.Line != "Stopped · a message of yours was not sent" {
		t.Fatalf("line %q: the held message still goes", v.Line)
	}
	r.act(Act{Verb: ActContinue})
	r.tick(time.Minute)
	if v := r.view(); v.Line != "A message of yours was not sent" || v.LineKind != LineHeld || v.Waiting != (Waiting{1, WhyMessage}) {
		t.Fatalf("line %q %s, waiting %+v", v.Line, v.LineKind, v.Waiting)
	}
	_, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "More."})
	if codeOf(err) != CodeMessageWaits || !strings.Contains(err.Error(), "Send, edit or delete it first.") {
		t.Fatalf("say = %v", err)
	}
}

// Guards against typing into, stopping or closing an agent that the owner
// started in the terminal of one that is gone.
func TestAnotherAgentInTheTerminal(t *testing.T) {
	r := newRig(t)
	id := r.thread("Links")
	r.restart() // what is known of them has to outlive the daemon
	r.act(Act{Verb: ActContinue})
	r.tick(0)
	r.sent("l1")
	r.sent(id)
	for _, run := range []string{"l1", id} {
		r.set(r.pane(run), func(a *AgentNow) {
			a.FirstSeen, a.Session, a.State, a.Since = r.now, "own", herdr.StateIdle, r.now
		})
	}
	r.tick(0)
	if _, ok := r.e.RoleOf(r.pane("l1")); ok {
		t.Error("the owner's agent is marked as the project's")
	}
	if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "Go on."}); codeOf(err) != CodeLeadGone {
		t.Errorf("say = %v", err)
	}
	r.act(Act{Verb: ActStop})
	r.act(Act{Verb: ActContinue})
	r.act(Act{Verb: ActThreadClose, Target: id})
	r.tick(goneWait)
	r.tick(time.Hour)
	if got := append(r.sent("l1"), r.sent(id)...); len(got) != 0 {
		t.Errorf("typed %q", got)
	}
	if v := r.view(); v.Lead.State != LeadGone {
		t.Errorf("lead %s", v.Lead.State)
	}
	if len(r.closed) != 0 {
		t.Errorf("closed %v", r.closed)
	}
	r.act(Act{Verb: ActLead, Target: HowReopen})
	r.tick(0)
	if v := r.view(); v.Lead.State != LeadIdle {
		t.Errorf("after Open again: lead %s", v.Lead.State)
	}
}

// Guards against a text that is over the limit in bytes, and so tried for ever:
// a character can have four.
// slow: fills a project to every limit it checks, and each command writes that record of some megabytes.
func TestTextsFitInBytes(t *testing.T) {
	r := newRig(t)
	wide := func(n int) string { return strings.Repeat("🌱", n) }
	r.onDeliver = func(_ Run, text string) error {
		if len(text) > MaxTextBytes {
			t.Errorf("%d bytes", len(text))
			return errors.New("too long")
		}
		return nil
	}
	files := []string{"brief", wide(MaxBrief)}
	for range MaxPoints {
		files = append(files, "point", wide(MaxPart))
	}
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error {
		p.Goal = wide(MaxWordsText)
		p.StateNote = &StateNote{Text: wide(MaxState)}
		for i := range MaxWords - 1 {
			p.Words = append(p.Words, Message{N: int64(i + 2), Text: wide(MaxWordsText), Heard: wide(MaxWordsText)})
		}
		for range MaxPinned {
			p.Notes = append(p.Notes, Note{Text: wide(MaxNoteText), Pinned: true})
		}
		for range MaxDecisions {
			p.Decisions = append(p.Decisions, Decision{Text: wide(MaxDecide), Reason: wide(MaxReason), Options: []string{wide(MaxOptionText)}})
		}
		for i := range 12 {
			p.Runs = append(p.Runs, Run{ID: fmt.Sprintf("t%d", i+50), Role: RoleThread, Phase: PhaseReturned, Title: wide(MaxTitle), Result: &Result{Text: wide(MaxResult)}})
		}
		return nil
	})
	id := ""
	r.ok("l1", VerbStart, "", wide(MaxTitle), files...)
	r.e.wg.Wait()
	r.tick(0)
	id = r.project().Runs[len(r.project().Runs)-1].ID
	if got := r.sent(id); len(got) != 1 {
		t.Fatalf("%d texts for the thread", len(got))
	}
	const tells = 9 // together over the limit
	for range tells {
		r.ok("l1", VerbTell, id, wide(MaxTell))
	}
	told := 0
	for range 3 {
		r.rest(id)
		r.tick(0)
		for _, text := range r.sent(id) {
			told += strings.Count(text, "\n> ")
		}
	}
	if told != tells {
		t.Errorf("%d of %d messages arrived", told, tells)
	}
	r.ok(id, VerbResult, "", found+" "+wide(1900), "point", wide(MaxPart))
	r.rest("l1")
	r.set(r.pane("l1"), func(a *AgentNow) { a.Session = "cleared" })
	r.tick(WakeDelay)
	r.rest("l1")
	r.tick(time.Minute)
	if got := r.sent("l1"); len(got) != 2 || !strings.Contains(got[0], "You take over") || !strings.Contains(got[1], found) {
		t.Errorf("the lead got %d texts", len(got))
	}
	r.rest("l1")
	r.ok(id, VerbResult, "", found+" "+wide(1900))
	if said, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: strings.Repeat("x", MaxSayBytes)}); err != nil || said.Included != 0 || len(r.project().Queue) != 1 {
		t.Errorf("say = %+v %v, queue %d: what does not fit waits", said, err, len(r.project().Queue))
	}
}

// Guards against a text that is tried every five seconds for ever, unseen.
func TestTextThatNeverGoes(t *testing.T) {
	r := newRig(t)
	a, b := r.thread("Links"), r.thread("Pictures")
	r.ok(a, VerbResult, "", found)
	tries := map[string]int{}
	r.onDeliver = func(to Run, _ string) error { tries[to.ID]++; return errors.New("no such thing") }
	r.ok("l1", VerbTell, b, "Go on")
	r.rest(b)
	for range 20 {
		r.tick(WakeDelay)
	}
	v := r.view()
	if tries["l1"] != sendTries || tries[b] != sendTries || v.Hold != HoldUnsure || v.Runs[1].Status != PhaseFailed {
		t.Fatalf("tries %v, hold %q, %s", tries, v.Hold, v.Runs[1].Status)
	}
	if len(r.notices) != 1 || !strings.Contains(r.notices[0].Text, "no such thing") || v.Waiting.Reports != 2 {
		t.Fatalf("notices %+v, waiting %+v", r.notices, v.Waiting)
	}
	r.onDeliver = nil
	r.act(Act{Verb: ActContinue})
	r.tick(0)
	if len(r.sent("l1")) != 1 {
		t.Fatal("Continue tries again")
	}
}

// Guards against an owner who is never told that the quota is there again, or
// who is told at each look.
func TestQuotaIsThereAgain(t *testing.T) {
	r := newRig(t)
	r.set(r.pane("l1"), func(a *AgentNow) { a.State = herdr.StateWorking })
	r.tick(0)
	r.rest("l1")
	r.set(r.pane("l1"), func(a *AgentNow) { a.Stop = &workerlog.TurnError{Kind: workerlog.StopQuota, ResetsAt: "10am"} })
	r.tick(0)
	r.tick(50 * time.Minute)
	if len(r.notices) != 1 {
		t.Fatalf("too early: %+v", r.notices)
	}
	r.tick(time.Hour)
	r.restart()
	r.tick(time.Hour)
	if v := r.view(); len(r.notices) != 2 || r.notices[1].Text != "Garden site can go on." || r.notices[1].NeedsYou || v.Hold != HoldQuota {
		t.Fatalf("notices %+v, hold %q", r.notices, v.Hold)
	}
}

// Guards against a line that says "Ready" while the lead works.
func TestLineOfAProject(t *testing.T) {
	r := newRig(t)
	line := func(want, kind string) {
		t.Helper()
		if v := r.view(); v.Line != want || v.LineKind != kind {
			t.Errorf("line %q (%s), want %q (%s)", v.Line, v.LineKind, want, kind)
		}
	}
	line("Ready", LineReady)
	a, b := r.thread("Links"), r.thread("New header")
	line("2 working", LineWorking)
	r.set(r.pane(b), func(a *AgentNow) { a.Question = "act-1" })
	line("New header needs you · 1 working", LineNeedsYou)
	if v := r.view(); v.LineRun != b || v.Asks == nil || *v.Asks != (Asks{b, "New header", RoleThread, "act-1"}) {
		t.Errorf("names %q, asks %+v", v.LineRun, v.Asks)
	}
	r.tick(time.Minute)
	r.ok("l1", VerbDecide, "", "Keep the blog?")
	line("2 things need you · 1 working", LineNeedsYou)
	if v := r.view(); v.LineRun != "" || v.Asks.Run != b { // the older one
		t.Errorf("names %q, asks %+v", v.LineRun, v.Asks)
	}
	r.act(Act{Verb: ActDecide, N: 1, On: true})
	r.set(r.pane(b), func(a *AgentNow) { a.Question = "" })
	_ = r.e.change(r.id, 0, func(_ *entry, p *Project) error {
		p.run(b).Phase = PhaseSilent
		p.event(EventSilent, b, "x", r.e.now())
		return nil
	})
	line("New header went quiet · 1 working", LineFailed)
	r.ok(a, VerbSteps, "", "", "step", "Build", "step", "Crawl")
	r.ok(a, VerbStep, "", "1")
	if v := r.view(); v.LineRun != b || v.Steps == nil || *v.Steps != (HeadSteps{1, 2}) {
		t.Errorf("names %q, steps %+v", v.LineRun, v.Steps)
	}
	r.ok(b, VerbResult, "", found, "not-done", "The blog", "not-done", "The shop")
	r.ok(a, VerbResult, "", found)
	r.tick(WakeDelay)
	line("The lead is working", LineWorking)
	r.rest("l1")
	r.tick(0)
	line("Ready · 2 results", LineReady)
	if v := r.view(); v.LeftOut != 2 || v.Results != 2 || v.Steps != nil {
		t.Errorf("left out %d, results %d, steps %+v", v.LeftOut, v.Results, v.Steps)
	}
	r.tick(time.Second)
	rested := *r.agents[r.pane("l1")]
	if _, err := r.e.Say(t.Context(), "phone", r.id, Words{Text: "Leave them."}); err != nil || r.view().LeftOut != 0 {
		t.Errorf("after the owner wrote: %v, left out %d", err, r.view().LeftOut)
	}
	r.set(r.pane("l1"), func(a *AgentNow) { *a = rested }) // herdr tells of the new turn a little later
	line("The lead is working", LineWorking)
}
