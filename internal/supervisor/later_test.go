package supervisor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// laterWorld is auth, asking to run a command, with the marks and the store of
// moved rows.
type laterWorld struct {
	*harness
	marks *fakeMarker
	rows  *attention.Rows
	fn    *fakeNotifier
}

func newLaterWorld(t *testing.T) *laterWorld {
	t.Helper()
	rows, err := attention.OpenRows("")
	if err != nil {
		t.Fatal(err)
	}
	w := &laterWorld{marks: newFakeMarker(), rows: rows, fn: &fakeNotifier{}}
	w.marks.marks[authPane] = herdr.Marks{Turn: 3, Seen: u64(3), Word: herdr.StateWorking}
	w.harness = newHarness(t, withNotifier(w.fn), func(c *Config) { c.Chattiness, c.Marker, c.Rows = string(Quiet), w.marks, rows })
	w.addAgent(authPane, "auth", "codex", herdr.StateWorking)
	return w
}

func (w *laterWorld) ask() state.PendingAction {
	w.t.Helper()
	w.block(authPane, "codex-approval-prompt.screen.txt")
	return w.question()
}

func (w *laterWorld) question() state.PendingAction {
	w.t.Helper()
	qs := w.store.Questions()
	if len(qs) != 1 {
		w.t.Fatalf("questions = %+v, want one", qs)
	}
	return qs[0]
}

// later puts q off for an hour and returns the undo.
func (w *laterWorld) later(q state.PendingAction) LaterChange {
	w.t.Helper()
	until := w.clock.Now().Add(time.Hour)
	_, undo, err := w.sup.SetLater(context.Background(), authPane, LaterChange{PendingID: q.ID, Until: &until}, ViaPhone)
	if err != nil {
		w.t.Fatal(err)
	}
	return undo
}

func (w *laterWorld) attention() (AgentAttention, AttentionCounts) {
	st := w.sup.AttentionState(context.Background(), w.store.List())
	return st.Agents[authPane], st.Counts
}

// tick lets d pass and waits for what it announces.
func (w *laterWorld) tick(d time.Duration) {
	w.clock.Advance(d)
	w.sup.rowsTick(context.Background())
	w.sup.replies.Wait()
}

func TestLaterHidesTheQuestionUntilItsTime(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	w.later(q)
	a, counts := w.attention()
	if a.Group != attention.GroupNeedsYou || a.Later == nil || a.Later.PendingID != q.ID || counts != (AttentionCounts{Later: 1}) {
		t.Fatalf("put off: %+v, counts %+v", a, counts)
	}
	if got := w.sup.openDecisions(); len(got) != 0 {
		t.Errorf("the voice is still told of it: %v", got)
	}
	if b, _ := w.sup.briefingText(); strings.Contains(b, q.Question) || strings.Contains(b, "put") {
		t.Errorf("briefing = %q, want what it says of a muted space's question: nothing", b)
	}
	if said := w.sup.noBrain().Spoken; strings.Contains(said, q.Question) || !strings.HasSuffix(said, "You put one question off.") {
		t.Errorf("without the orchestrator: %q", said)
	}
	before := len(w.fn.all())
	w.tick(59 * time.Minute)
	if n := len(w.fn.all()); n != before {
		t.Fatalf("%d notifications before its time", n-before)
	}
	w.tick(time.Minute)
	w.tick(time.Second)
	if n := len(w.fn.all()); n != before+1 {
		t.Fatalf("%d notifications at its time, want one", n-before)
	}
	if n := w.fn.all()[before]; n.PendingID != q.ID || n.EventID == w.fn.all()[before-1].EventID {
		t.Errorf("notification = %+v: a known event id is not sent again", n)
	}
	a, counts = w.attention()
	if a.Later != nil || !a.BackFromLater || counts != (AttentionCounts{NeedsYou: 1}) || w.question().ID != q.ID {
		t.Fatalf("back: %+v, counts %+v", a, counts)
	}
	if p, ok := w.pending(); !ok || p.ID != q.ID {
		t.Errorf("the announced question is not the voice's: %+v", p)
	}
	if n := w.keysTo(authPane); n != 0 {
		t.Fatalf("%d keys sent", n)
	}
}

// A question that was put off is no easier to answer: a bare yes does not reach
// it, a tap on its own id does.
func TestLaterQuestionTakesOnlyATap(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	w.later(q)
	w.clock.Advance(time.Second)
	if res := w.say("yes"); w.keysTo(authPane) != 0 || !strings.Contains(res.Spoken, "You put off the question of auth") {
		t.Fatalf("a yes: %q, keys %d", res.Spoken, w.keysTo(authPane))
	}
	if _, err := (brainHost{w.sup}).AnswerPrompt(context.Background(), authPane, []string{"y"}); err == nil || w.keysTo(authPane) != 0 {
		t.Fatalf("send_keys: %v, keys %d", err, w.keysTo(authPane))
	}
	if _, err := w.sup.AnswerTap(context.Background(), q.ID, 1); err != nil || w.keysTo(authPane) != 1 {
		t.Fatalf("tap: %v, keys %d", err, w.keysTo(authPane))
	}
	if a, counts := w.attention(); a.Later != nil || counts.Later != 0 {
		t.Errorf("answered, and still put off: %+v", a)
	}
}

// Answered at the computer and asked again in the same words: that is a new
// question, and it needs the user at once.
func TestLaterEndsWhenTheAgentGoesOn(t *testing.T) {
	w := newLaterWorld(t)
	w.later(w.ask())
	w.transition(authPane, herdr.StateBlocked, herdr.StateWorking)
	w.clock.Advance(time.Minute)
	before := len(w.fn.all())
	w.ask()
	if a, counts := w.attention(); a.Later != nil || a.BackFromLater || counts.NeedsYou != 1 {
		t.Fatalf("the same words again: %+v, counts %+v", a, counts)
	}
	if n := len(w.fn.all()); n != before+1 {
		t.Errorf("%d notifications, want one", n-before)
	}
	w.tick(2 * time.Hour)
	if n := len(w.fn.all()); n != before+1 {
		t.Errorf("the old time still counted: %d notifications", n-before)
	}
}

// Another prompt on the same screen, with no working in between, is not put off
// and is announced.
func TestAnotherPromptEndsLater(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	w.later(q)
	before := len(w.fn.all())
	w.srv.SetScreen(authPane, fixture(t, "codex-git-prompt.screen.txt"))
	w.sup.reconcileReprompts(context.Background())
	now := w.question()
	if a, counts := w.attention(); now.ID == q.ID || a.Later != nil || counts.NeedsYou != 1 || w.sup.heldQuestion(now.ID) {
		t.Fatalf("new prompt: %+v, counts %+v, held %v", a, counts, w.sup.heldQuestion(now.ID))
	}
	if n := len(w.fn.all()); n != before+1 {
		t.Errorf("%d notifications, want one", n-before)
	}
}

func TestLaterUndoPutsBackWhatWasThere(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	before := len(w.fn.all())
	undo := w.later(q)
	a, again, err := w.sup.SetLater(context.Background(), authPane, undo, ViaPhone)
	if err != nil || a.Later != nil || again.Until == nil {
		t.Fatalf("undo: %+v, %+v, %v", a, again, err)
	}
	if p, ok := w.pending(); !ok || p.ID != q.ID || p.Held || w.sup.heldQuestion(q.ID) {
		t.Errorf("the voice's question: %+v", p)
	}
	if n := len(w.fn.all()); n != before {
		t.Errorf("undo sent %d notifications", n-before)
	}

	// A second Later: its undo is the first one, with its own time.
	w.later(q)
	first, _ := w.attention()
	w.clock.Advance(time.Minute)
	if a, _, err = w.sup.SetLater(context.Background(), authPane, w.later(q), ViaPhone); err != nil || !sameRow(a, first) {
		t.Errorf("undo of a second Later: %+v, want %+v (%v)", a.Later, first.Later, err)
	}

	// Put off again after it had come back: the undo is "back" again.
	w.tick(time.Hour)
	if a, _, err = w.sup.SetLater(context.Background(), authPane, w.later(q), ViaPhone); err != nil || !a.BackFromLater || a.Later != nil {
		t.Errorf("undo after it came back: %+v (%v)", a, err)
	}
}

func TestLaterRefuses(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	at := func(d time.Duration) *time.Time { t := w.clock.Now().Add(d); return &t }
	for name, tc := range map[string]struct {
		c    LaterChange
		want error
	}{
		"no time":          {LaterChange{PendingID: q.ID}, ErrUserAction},
		"past":             {LaterChange{PendingID: q.ID, Until: at(0)}, ErrUserAction},
		"too far":          {LaterChange{PendingID: q.ID, Until: at(7*24*time.Hour + time.Second)}, ErrUserAction},
		"another question": {LaterChange{PendingID: "ap-gone", Until: at(time.Hour)}, ErrRowMoved},
		"nothing to undo":  {LaterChange{PendingID: "ap-gone", Off: true}, ErrRowMoved},
	} {
		if _, _, err := w.sup.SetLater(context.Background(), authPane, tc.c, ViaPhone); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if a, _ := w.attention(); a.Later != nil {
		t.Errorf("a refused change was kept: %+v", a.Later)
	}
}

// The daemon stopped while a question was put off, and its time passed: it comes
// back with its one notification.
func TestLaterComesBackAfterARestart(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	w.later(q)
	store, err := state.Open(w.store.Path(), state.Options{})
	if err != nil {
		t.Fatal(err)
	}
	fn := &fakeNotifier{}
	w.sup, err = New(store, w.client, nil, w.pusher, w.log, Config{Now: w.clock.Now, Marker: w.marks, Rows: w.rows, Notifier: fn})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.sup.shutdown)
	w.store = store
	if a, _ := w.attention(); a.Later == nil {
		t.Fatalf("lost on restart: %+v", a)
	}
	w.tick(2 * time.Hour)
	if a, _ := w.attention(); !a.BackFromLater || len(fn.all()) != 1 || fn.all()[0].PendingID != q.ID {
		t.Fatalf("after its time: %+v, notifications %+v", a, fn.all())
	}
}

func (w *laterWorld) finish(turn, seen uint64) {
	w.t.Helper()
	w.marks.mu.Lock()
	w.marks.marks[authPane] = herdr.Marks{Turn: turn, Seen: &seen, Word: herdr.StateDone}
	w.marks.mu.Unlock()
	doneAuth(w.harness)
}

func (w *laterWorld) away(c PutAwayChange) (AgentAttention, PutAwayChange) {
	w.t.Helper()
	a, undo, err := w.sup.SetPutAway(context.Background(), authPane, c, ViaPhone)
	if err != nil {
		w.t.Fatal(err)
	}
	return a, undo
}

// Put away marks the agent as seen; Undo brings back the unread mark with it,
// and Bring back does not.
func TestPutAwayAndUndo(t *testing.T) {
	w := newLaterWorld(t)
	w.finish(4, 3)
	a, undo := w.away(PutAwayChange{On: true, Turn: u64(4)})
	_, counts := w.attention()
	if !a.PutAway || a.Unread || counts != (AttentionCounts{PutAway: 1}) {
		t.Fatalf("put away: %+v, counts %+v", a, counts)
	}
	if a, _ = w.away(undo); a.PutAway || !a.Unread {
		t.Fatalf("undo: %+v, want it unread as before", a)
	}
	w.away(PutAwayChange{On: true, Turn: u64(4)})
	if a, _ = w.away(PutAwayChange{}); a.PutAway || a.Unread {
		t.Fatalf("bring back: %+v", a)
	}
	if _, _, err := w.sup.SetPutAway(context.Background(), authPane, PutAwayChange{On: true, Turn: u64(3)}, ViaPhone); !errors.Is(err, ErrRowMoved) {
		t.Errorf("an old turn: %v", err)
	}
	if _, _, err := w.sup.SetPutAway(context.Background(), authPane, PutAwayChange{On: true}, ViaPhone); !errors.Is(err, ErrUserAction) {
		t.Errorf("no turn: %v", err)
	}
}

// What brings an agent back by itself. It must not go away again when it is
// read or rests afterwards.
func TestPutAwayEnds(t *testing.T) {
	for name, back := range map[string]func(w *laterWorld){
		"it works":  func(w *laterWorld) { w.transition(authPane, herdr.StateDone, herdr.StateWorking) },
		"it asks":   func(w *laterWorld) { w.ask() },
		"new turn":  func(w *laterWorld) { w.finish(5, 4) },
		"is unread": func(w *laterWorld) { _, _ = w.sup.MarkSeen(context.Background(), authPane, nil, true, ViaPhone) },
		"is unread elsewhere": func(w *laterWorld) {
			_, _ = w.marks.MarkUnread(context.Background(), authPane)
			w.sup.attentionChanged(context.Background(), authPane)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaterWorld(t)
			w.finish(4, 4)
			w.away(PutAwayChange{On: true, Turn: u64(4)})
			back(w)
			if a, counts := w.attention(); a.PutAway || counts.PutAway != 0 {
				t.Fatalf("still away: %+v", a)
			}
			w.marks.mu.Lock()
			w.marks.marks[authPane] = herdr.Marks{Turn: 4, Seen: u64(4), Word: herdr.StateIdle}
			w.marks.mu.Unlock()
			if _, err := w.store.Update(authPane, func(a *state.Agent) { a.State = herdr.StateIdle }); err != nil {
				t.Fatal(err)
			}
			if a, _ := w.attention(); name != "new turn" && a.PutAway {
				t.Errorf("went away again by itself: %+v", a)
			}
		})
	}
}

// A working agent, and one that waits without a question Sheepdog can show, has
// nothing to move.
func TestOnlyDoneIsPutAway(t *testing.T) {
	w := newLaterWorld(t)
	if _, _, err := w.sup.SetPutAway(context.Background(), authPane, PutAwayChange{On: true, Turn: u64(3)}, ViaPhone); !errors.Is(err, ErrRowMoved) {
		t.Errorf("working: %v", err)
	}
	w.ask()
	if _, _, err := w.sup.SetPutAway(context.Background(), authPane, PutAwayChange{On: true, Turn: u64(3)}, ViaPhone); !errors.Is(err, ErrRowMoved) {
		t.Errorf("waiting: %v", err)
	}
}

// Every client hears of a move by agent.attention.
func TestMovedRowsAreTold(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	n := w.log.count("agent.attention")
	w.later(q)
	w.tick(time.Hour)
	es := w.log.ofType("agent.attention")[n:]
	if len(es) != 2 || payload(es[0])["later"] == nil || payload(es[1])["back_from_later"] != true {
		t.Fatalf("events = %+v", es)
	}
}

// agy says done at its approval prompts. Regression: the row took Put away,
// which hid an agent that waited for an answer, and Later did not show.
func TestAQuestionOfAFinishedAgentIsPutOffNotAway(t *testing.T) {
	w := newLaterWorld(t)
	w.addAgent("w5:p9", "box", "agy", herdr.StateWorking)
	w.marks.marks["w5:p9"] = herdr.Marks{Turn: 2, Seen: u64(2), Word: herdr.StateDone}
	w.srv.SetScreen("w5:p9", fixture(t, "agy-screens/quota-limit.screen.txt"))
	w.transition("w5:p9", herdr.StateWorking, herdr.StateDone)
	q, until := w.question(), w.clock.Now().Add(time.Hour)
	if _, _, err := w.sup.SetPutAway(context.Background(), "w5:p9", PutAwayChange{On: true, Turn: u64(2)}, ViaPhone); !errors.Is(err, ErrRowMoved) {
		t.Errorf("put away with an open question: %v", err)
	}
	a, _, err := w.sup.SetLater(context.Background(), "w5:p9", LaterChange{PendingID: q.ID, Until: &until}, ViaPhone)
	_, counts := w.attention()
	if err != nil || a.Group != attention.GroupDone || a.Later == nil || counts.Later != 1 {
		t.Errorf("put off: %+v, counts %+v, %v", a, counts, err)
	}
	w.tick(time.Hour)
	if a := w.sup.AttentionState(context.Background(), w.store.List()).Agents["w5:p9"]; !a.BackFromLater {
		t.Errorf("its time came: %+v", a)
	}
}

// Regression: a question that opens on an agent that was put away, with no change
// of its state, stayed hidden.
func TestAQuestionEndsPutAway(t *testing.T) {
	w := newLaterWorld(t)
	w.finish(4, 4)
	w.away(PutAwayChange{On: true, Turn: u64(4)})
	w.sup.mu.Lock()
	p := state.PendingAction{ID: "ap-new", Kind: state.PendingAnswerPrompt, PaneID: authPane, Question: "Go on?", CreatedAt: w.clock.Now()}
	w.sup.setPendingMuted(p, false)
	w.sup.mu.Unlock()
	if a, _ := w.attention(); a.PutAway {
		t.Fatalf("it asks, and is away: %+v", a)
	}
	w.sup.mu.Lock()
	w.sup.promptGoneLocked(p, true)
	w.sup.mu.Unlock()
	if a, _ := w.attention(); a.PutAway {
		t.Errorf("away again by itself: %+v", a)
	}
}

// The transcript finds or loses the command of an unread approval: the same
// question under a new id. Regression: it came back at once. Another command is
// another question.
func TestLaterStaysWithItsQuestion(t *testing.T) {
	for name, tc := range map[string]struct {
		before, after string
		stays         bool
	}{
		"found":   {"", tallCommand("steps.txt"), true},
		"lost":    {tallCommand("steps.txt"), "go test ./...", true},
		"another": {tallCommand("steps.txt"), tallCommand("other.txt"), false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaterWorld(t)
			withWorkerLog(t.TempDir())(&w.sup.cfg)
			blockTall(t, w.harness, tc.before)
			q, until := w.question(), w.clock.Now().Add(time.Hour)
			if _, _, err := w.sup.SetLater(context.Background(), "w5:p1", LaterChange{PendingID: q.ID, Until: &until}, ViaPhone); err != nil {
				t.Fatal(err)
			}
			said := len(w.fn.all())
			w.clock.Advance(time.Second)
			writeAsked(t, w.harness, "w5:p1", tc.after)
			w.sup.reconcileReprompts(context.Background())
			w.sup.rowsTick(context.Background())
			w.sup.replies.Wait()
			now := w.question()
			a := w.sup.AttentionState(context.Background(), w.store.List()).Agents["w5:p1"]
			if now.ID == q.ID {
				t.Fatal("control: the question has its old id")
			}
			if stays := a.Later != nil && a.Later.PendingID == now.ID && a.Later.Until.Equal(until) && w.sup.heldQuestion(now.ID); stays != tc.stays {
				t.Errorf("stays off = %v: %+v", stays, a)
			}
			if n := len(w.fn.all()) - said; (n == 0) != tc.stays {
				t.Errorf("%d notifications", n)
			}
			// Undo still has the id the client put off. Regression: it was refused.
			a, _, err := w.sup.SetLater(context.Background(), "w5:p1", LaterChange{PendingID: q.ID, Off: true}, ViaPhone)
			if tc.stays && (err != nil || a.Later != nil) || !tc.stays && !errors.Is(err, ErrRowMoved) {
				t.Errorf("undo: %+v, %v", a, err)
			}
		})
	}
}

// Try again after a save that was only slow sends the same change twice.
// Regression: the second undo said "put it off until then", so Undo did nothing.
func TestTheSameLaterTwiceHasTheFirstUndo(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	first, second := w.clock.Now().Add(time.Hour), w.clock.Now().Add(2*time.Hour)
	put := func(c LaterChange) (AgentAttention, LaterChange) {
		t.Helper()
		a, undo, err := w.sup.SetLater(context.Background(), authPane, c, ViaPhone)
		if err != nil {
			t.Fatal(err)
		}
		return a, undo
	}
	put(LaterChange{PendingID: q.ID, Until: &first})
	if _, undo := put(LaterChange{PendingID: q.ID, Until: &first}); !undo.Off {
		t.Errorf("undo of a repeat = %+v, want off", undo)
	}
	put(LaterChange{PendingID: q.ID, Until: &second})
	_, undo := put(LaterChange{PendingID: q.ID, Until: &second})
	if a, _ := put(undo); a.Later == nil || !a.Later.Until.Equal(first) {
		t.Errorf("undo of a repeated second Later: %+v, want %v", a.Later, first)
	}
}

func TestStatusNamesWhatWaitsAndWhatWasPutOff(t *testing.T) {
	w := newLaterWorld(t)
	w.later(w.ask())
	w.addAgent("w5:p9", "docs", "codex", herdr.StateWorking)
	w.block("w5:p9", "codex-git-prompt.screen.txt")
	if said := w.sup.noBrain().Spoken; !strings.HasSuffix(said, " One thing, and one you put off.") {
		t.Errorf("status = %q", said)
	}
}
