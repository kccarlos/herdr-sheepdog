package projects

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

func (r *rig) lastEvent(kind string) Event {
	r.Helper()
	all := r.view().Events
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Kind == kind {
			return all[i]
		}
	}
	r.Fatalf("no event %s in %+v", kind, all)
	return Event{}
}

// Guards against an answer without its words, and against later words of the
// lead that look like the answer to a question.
func TestToldHasTheWords(t *testing.T) {
	r := newRig(t)
	id := r.thread("Contact form")
	r.ok(id, VerbAsk, "", "May I send one message?")
	r.rest(id)
	r.ok("l1", VerbTell, id, "Yes, one.")
	r.ok("l1", VerbTell, id, "Then stop.")
	// The next question may come before the delivery of the answer returns.
	r.onDeliver = func(run Run, _ string) error {
		if run.ID == id {
			r.ok(id, VerbAsk, "", "And a second one?")
		}
		return nil
	}
	asked := r.lastEvent(EventAsked).N
	r.tick(time.Second)
	r.onDeliver = nil
	if ev := r.lastEvent(EventTold); ev.Text != "Yes, one.\nThen stop." || ev.Answers != asked || ev.Say != "The lead answered Contact form." {
		t.Fatalf("the answer is %+v, want one to %d", ev, asked)
	}
	r.ok(id, VerbResult, "", found)
	r.rest(id)
	r.ok("l1", VerbTell, id, strings.Repeat("x", MaxTell))
	r.ok("l1", VerbTell, id, "More")
	r.tick(time.Second)
	if ev := r.lastEvent(EventTold); ev.Answers != 0 || len([]rune(ev.Text)) != MaxTell {
		t.Fatalf("words nobody asked for: answers %d, %d characters", ev.Answers, len([]rune(ev.Text)))
	}
}

// Guards against a row that cannot say who ended a thread, also when the loop
// sees the end of its turn before the stop returns.
func TestWhoEndedAThread(t *testing.T) {
	r := newRig(t)
	aborted := func(pane string) {
		r.set(pane, func(a *AgentNow) {
			a.State, a.Since, a.Stop = herdr.StateIdle, r.now.Add(time.Second), &workerlog.TurnError{Kind: workerlog.StopAborted}
		})
		r.tick(2 * time.Second)
	}
	by := func(what, kind, run, want string) {
		t.Helper()
		if ev := r.lastEvent(kind); ev.Run != run || ev.By != want {
			t.Errorf("%s: %+v, want by %q", what, ev, want)
		}
	}

	for _, seen := range []bool{false, true} {
		r.onInterrupt = nil
		if seen {
			r.onInterrupt = func(pane string) bool { aborted(pane); return true }
		}
		id := r.thread("Links")
		r.ok("l1", VerbStop, id, "")
		by("the lead", EventStopped, id, "l1")
		r.tick(settleWait)
		r.ok("l1", VerbClose, id, "")
		by("the lead", EventClosed, id, "l1")
		id = r.thread("Pictures")
		r.act(Act{Verb: ActThreadStop, Target: id})
		by("the owner", EventStopped, id, ByOwner)
		r.tick(settleWait)
		r.act(Act{Verb: ActThreadClose, Target: id})
		by("the owner", EventClosed, id, ByOwner)
	}

	// A stop that was not seen to work is still the reason when the turn ends.
	r.onInterrupt = func(string) bool { return false }
	id := r.thread("Late")
	r.refused(CodeStillWorking, "l1", VerbStop, id, "")
	r.tick(time.Second)
	aborted(r.pane(id))
	by("the lead, late", EventStopped, id, "l1")

	// It went on, so what stops it now is another stop: one in its terminal.
	r.ok("l1", VerbTell, id, "Go on")
	r.tick(time.Second)
	aborted(r.pane(id))
	by("its terminal", EventStopped, id, "")
	r.set(r.pane(id), func(a *AgentNow) { a.Kind = "" })
	r.tick(time.Second)
	r.tick(goneWait)
	by("itself", EventClosed, id, id)

	// Much later it is no longer the stop that nobody saw it obey.
	r.onInterrupt = func(string) bool { return false }
	id = r.thread("Much later")
	r.refused(CodeStillWorking, "l1", VerbStop, id, "")
	r.tick(stopSeen + time.Second)
	aborted(r.pane(id))
	by("its terminal, much later", EventStopped, id, "")

	r.onInterrupt = nil
	id = r.thread("Forms")
	r.act(Act{Verb: ActStop})
	by("Stop all", EventStopped, id, ByOwner)
}

// Guards against an answer that stands at another question after a reload, and
// a device that is lost while the answer waits for the lead.
func TestDecidedNamesQuestionAndDevice(t *testing.T) {
	r := newRig(t)
	r.e.device = func(id string) string { return map[string]string{"phone": "iPhone\n of mine"}[id] }
	r.ok("l1", VerbDecide, "", "Keep the blog?", "option", "Keep", "option", "Drop")
	r.ok("l1", VerbDecide, "", "Drop the map?")
	r.ok("l1", VerbDecide, "", "A third?")
	if ev := r.lastEvent(EventDecision); ev.Decision != 3 {
		t.Fatalf("the question is %+v", ev)
	}
	want := func(decision int64, device string) {
		t.Helper()
		if ev := r.lastEvent(EventDecided); ev.Decision != decision || ev.Device != device {
			t.Fatalf("decided %+v, want %d on %q", ev, decision, device)
		}
	}
	r.act(Act{Verb: ActDecide, N: 2, On: true})
	want(2, "iPhone of mine")
	if _, err := r.e.Act(t.Context(), DevVoice, r.id, Act{Verb: ActDecide, N: 3, Text: "Later"}); err != nil {
		t.Fatal(err)
	}
	want(3, "")
	option := 0
	r.act(Act{Verb: ActDecide, N: 1, Option: &option}) // the lead works: it is held
	r.tick(0)
	r.restart()
	r.tick(0)
	r.heldGoes(r.pane("l1"))
	r.tick(0)
	want(1, "iPhone of mine")
}

// Guards against a result that looks new on the owner's other device, and
// against one that looks read and was never on a screen.
func TestOpened(t *testing.T) {
	r := newRig(t)
	ready := func() time.Time {
		t.Helper()
		id := r.thread("Links")
		r.ok(id, VerbResult, "", found)
		r.rest(id)
		r.tick(WakeDelay)
		r.rest("l1")
		r.tick(time.Minute)
		at := r.view().ReadyAt
		if at == nil {
			t.Fatal("not ready")
		}
		return *at
	}
	first := ready()
	if r.view().Opened {
		t.Fatal("opened by nobody")
	}
	r.act(Act{Verb: ActOpened, At: first.Add(-time.Second)})
	if r.view().Opened {
		t.Fatal("another result was on the screen")
	}
	before := r.view().LastAt
	if v := r.act(Act{Verb: ActOpened, At: first}); !v.Opened || !v.LastAt.Equal(before) {
		t.Fatalf("opened %v, last at %s", v.Opened, v.LastAt)
	}
	r.restart()
	r.tick(time.Minute)
	if !r.view().Opened {
		t.Fatal("forgotten after a restart")
	}
	second := ready()
	if r.view().Opened {
		t.Fatal("ready again is new again")
	}
	r.act(Act{Verb: ActOpened, At: first}) // a device that was asleep
	if r.view().Opened || second.Equal(first) {
		t.Fatal("the new result looks read by an old look")
	}
	r.onDeliver = func(Run, string) error { return errors.New("not now") }
	r.ok("l1", VerbStart, "", "More", "brief", "Do it")
	if v := r.act(Act{Verb: ActOpened, At: second}); v.Opened || v.ReadyAt != nil {
		t.Fatalf("something is open: %+v", v.Head)
	}
}

// The route behind it takes any paired device's word: it must not be a way to do
// anything else to a project.
func TestOpenedChangesNothingElse(t *testing.T) {
	r := newRig(t)
	ready := e0
	if err := r.e.change(r.id, 0, func(_ *entry, p *Project) error { p.ReadyAt = &ready; p.Hold = HoldRestart; return nil }); err != nil {
		t.Fatal(err)
	}
	was := *r.project()
	r.act(Act{Verb: ActOpened, At: ready, Text: "Go on.", On: true, N: 1, Target: "l1"})
	now := *r.project()
	if now.Opened == nil || !now.Opened.Equal(ready) {
		t.Fatalf("opened at %v", now.Opened)
	}
	if now.Opened = was.Opened; !reflect.DeepEqual(was, now) {
		t.Errorf("more changed than that:\n%+v\n%+v", was, now)
	}
	if len(r.sent("l1")) != 0 || len(r.notices) != 0 {
		t.Errorf("sent %v, told %+v", r.sent("l1"), r.notices)
	}
}
