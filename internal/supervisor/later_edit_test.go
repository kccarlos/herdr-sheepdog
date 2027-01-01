package supervisor

import (
	"context"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// newLaterEditor is an editor whose questions can be put off.
func newLaterEditor(t *testing.T) *editor {
	t.Helper()
	rows, err := attention.OpenRows("")
	if err != nil {
		t.Fatal(err)
	}
	marks := newFakeMarker()
	marks.marks[editPane] = herdr.Marks{Turn: 1, Seen: u64(1), Word: herdr.StateWorking}
	return newEditor(t, func(c *Config) { c.Marker, c.Rows = marks, rows })
}

func (e *editor) putOff(q state.PendingAction) {
	e.t.Helper()
	until := e.clock.Now().Add(time.Hour)
	if _, _, err := e.sup.SetLater(context.Background(), editPane, LaterChange{PendingID: q.ID, Until: &until}, ViaPhone); err != nil {
		e.t.Fatal(err)
	}
}

func (e *editor) row() (AgentAttention, AttentionCounts) {
	st := e.sup.AttentionState(context.Background(), e.store.List())
	return st.Agents[editPane], st.Counts
}

func (e *editor) only() state.PendingAction {
	e.t.Helper()
	qs := e.store.Questions()
	if len(qs) != 1 {
		e.t.Fatalf("questions = %+v, want one", qs)
	}
	return qs[0]
}

// Later compared only the words of a question, and the next edit of the same file
// has the same words: it stayed out of sight until the time of the one before.
func TestLaterEndsWithAnotherEdit(t *testing.T) {
	e := newLaterEditor(t)
	a := e.asksA()
	e.putOff(a)
	e.sup.reconcileReprompts(context.Background())
	if at, counts := e.row(); e.only().ID != a.ID || at.Later == nil || counts != (AttentionCounts{Later: 1}) {
		t.Fatalf("the same edit still waits: %+v, counts %+v", at, counts)
	}
	before := len(e.notes.all())
	e.asksB()
	e.sup.reconcileReprompts(context.Background())
	e.sup.replies.Wait()
	b := e.only()
	if at, counts := e.row(); b.ID == a.ID || at.Later != nil || at.BackFromLater || counts != (AttentionCounts{NeedsYou: 1}) || e.sup.heldQuestion(b.ID) {
		t.Fatalf("another edit in the same words: id %q (was %q), %+v, counts %+v", b.ID, a.ID, at, counts)
	}
	if got := e.notes.all()[before:]; len(got) != 1 || got[0].PendingID != b.ID {
		t.Errorf("notifications = %+v, want one about the new edit", got)
	}
	e.noKeys("another edit")
}

// A tap on the card of an edit that was put off, while another one stands on the
// screen: nothing is sent, and the other one needs the user at once.
func TestTapOnALaterEditRaisesTheNext(t *testing.T) {
	e := newLaterEditor(t)
	a := e.asksA()
	e.putOff(a)
	e.asksB()
	ctx := WithEditSeen(context.Background(), EditSeen{Hash: a.Edit.View.Hash})
	if _, err := e.sup.AnswerTap(ctx, a.ID, 1); err == nil {
		t.Error("the tap was taken")
	}
	e.sup.replies.Wait()
	b := e.only()
	if at, counts := e.row(); b.ID == a.ID || at.Later != nil || counts.NeedsYou != 1 || e.sup.heldQuestion(b.ID) {
		t.Fatalf("after the tap: id %q (was %q), %+v, counts %+v", b.ID, a.ID, at, counts)
	}
	e.noKeys("a tap on the edit before")
}

// An edit whose lines are not shown has no buttons on its notification, and none
// either when its time has come.
func TestUnseenEditBackFromLaterHasNoButtons(t *testing.T) {
	e := newLaterEditor(t)
	e.file(".env", "KEY=one\n")
	e.call("a", ".env", "KEY=one", "KEY=two")
	e.shows(".env", " 1 -KEY=one", " 1 +KEY=two")
	e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
	q := e.question()
	if !q.Edit.Unseen() {
		t.Fatalf("edit = %+v, want one that is not shown", q.Edit.View)
	}
	e.putOff(q)
	before := len(e.notes.all())
	e.clock.Advance(time.Hour)
	e.sup.rowsTick(context.Background())
	e.sup.replies.Wait()
	got := e.notes.all()[before:]
	if len(got) != 1 || got[0].PendingID != q.ID || len(got[0].Options) != 0 || got[0].Text != "auth wants to edit .env. Open it to answer." {
		t.Fatalf("back from Later: %+v, want one notification without buttons", got)
	}
}
