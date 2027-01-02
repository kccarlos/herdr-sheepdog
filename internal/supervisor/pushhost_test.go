package supervisor

import (
	"context"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// A question that waits for the phone is settled by an answer, not by Later.
func TestPushAsksUntilTheAnswer(t *testing.T) {
	w := newLaterWorld(t)
	q := w.ask()
	sent := w.fn.all()[0]
	w.later(q)
	if !w.sup.PushAsks(sent) {
		t.Error("putting it off settled it")
	}
	if _, _, ok := w.sup.PushQuestion("pane:" + authPane); ok {
		t.Error("a question that was put off is pushed in place of another")
	}
	again, since, ok := w.sup.PushQuestion(q.ID)
	if !ok || again.Text != sent.Text || again.Kind != sent.Kind || len(again.Options) != len(sent.Options) || again.PendingID != q.ID || !since.Equal(q.CreatedAt) {
		t.Errorf("after a restart = %+v, %v, %v, want what was sent: %+v", again, since, ok, sent)
	}
	w.transition(authPane, herdr.StateBlocked, herdr.StateWorking)
	if w.sup.PushAsks(sent) {
		t.Error("the agent went on, and the question is still open")
	}
	if _, _, ok := w.sup.PushQuestion(q.ID); ok {
		t.Error("an answered question would be sent after a restart")
	}
}

// A prompt that could not be read has no id: it is open while the agent stands there.
func TestPushAsksAboutAnUnreadPrompt(t *testing.T) {
	w := newLaterWorld(t)
	w.block(authPane, "codex-after-ctrl-c.screen.txt")
	sent := w.fn.all()[0]
	if sent.PendingID != "" || !w.sup.PushAsks(sent) {
		t.Fatalf("%+v is not open", sent)
	}
	if n, _, ok := w.sup.PushQuestion("pane:" + authPane); !ok || n.Kind != push.KindBlocked || n.Text != "auth is waiting at a prompt." {
		t.Errorf("after a restart = %+v, %v", n, ok)
	}
	w.transition(authPane, herdr.StateBlocked, herdr.StateWorking)
	if w.sup.PushAsks(sent) {
		t.Error("still open after the agent went on")
	}
}

func TestPushFinishStandsUntilSeen(t *testing.T) {
	w := newLaterWorld(t)
	ctx := context.Background()
	stands := func(turn, seen uint64, to herdr.State) bool {
		t.Helper()
		w.marks.marks[authPane] = herdr.Marks{Turn: turn, Seen: u64(seen), Word: to}
		if _, err := w.store.Update(authPane, func(a *state.Agent) { a.State = to }); err != nil {
			t.Fatal(err)
		}
		return w.sup.PushFinishStands(ctx, authPane)
	}
	if !stands(4, 3, herdr.StateDone) {
		t.Error("a finish nobody saw does not stand")
	}
	if stands(4, 4, herdr.StateIdle) {
		t.Error("a finish that was seen stands")
	}
	if stands(4, 3, herdr.StateWorking) {
		t.Error("it stands although the agent works again")
	}
	if w.sup.PushFinishStands(ctx, "w9:gone") || !w.sup.PushFinishStands(ctx, factoryPanePrefix+"shop") {
		t.Error("a closed agent's finish stands, or a factory's does not")
	}
}

// After a restart the factory is asked only later: its question is open until then.
func TestPushAsksAboutAFactoryQuestionRightAfterAStart(t *testing.T) {
	w := newLaterWorld(t)
	n := push.Notification{PendingID: factoryAskPrefix + "a1", PaneID: factoryPanePrefix + "shop", Kind: push.KindBlocked}
	if w.sup.PushAsks(n) {
		t.Error("an unknown one is open")
	}
	if err := w.store.UpdateSession(func(s *state.Session) { s.FactoryAsks = []string{n.PendingID} }); err != nil {
		t.Fatal(err)
	}
	if !w.sup.PushAsks(n) {
		t.Error("taken for answered before the factory said anything")
	}
}
