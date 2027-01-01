package supervisor

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// notices are the notifications sent so far, a plain finish marked "plain".
func (w *muteWorld) notices() []string {
	out := []string{}
	for _, n := range w.fn.all() {
		line := n.Kind + " " + n.PaneID + ": " + n.Text
		if n.Finish {
			line = "plain " + line
		}
		out = append(out, line)
	}
	return out
}

// aged makes the panes' agents an hour old, so that their finishes count.
func (w *muteWorld) aged(t *testing.T, panes ...string) {
	t.Helper()
	for _, pane := range panes {
		if _, err := w.store.Update(pane, func(a *state.Agent) { a.FirstSeen = w.clock.Now().Add(-time.Hour) }); err != nil {
			t.Fatal(err)
		}
	}
}

func wantNotices(t *testing.T, w *muteWorld, want ...string) {
	t.Helper()
	got := w.notices()
	if len(got) != len(want) {
		t.Fatalf("notifications = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("notification %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// An agent that stopped on an error or exited at work looked like one that
// works, with the app closed. What the user stopped or closed is no news.
func TestNotifyAgentThatStoppedOrExited(t *testing.T) {
	const pane = "w5:p1"
	quota := func(t *testing.T, w *muteWorld) {
		setSessionLines(t, w.harness, pane, "codex",
			`{"type":"event_msg","payload":{"type":"user_message","message":"Write release notes."}}`,
			`{"type":"event_msg","payload":{"type":"error","message":"You've hit your usage limit. Try again in 2 hours.","codex_error_info":"usage_limit_exceeded"}}`)
		doneAuth(w.harness)
	}
	gone := func(w *muteWorld, tr herdr.Transition) {
		tr.PaneID, tr.From, tr.To, tr.At = pane, herdr.StateWorking, herdr.StateUnknown, w.clock.Now()
		w.srv.RemoveAgent(pane)
		w.sup.HandleTransition(context.Background(), tr)
	}
	const limit = "failed w5:p1: auth stopped because it hit its usage limit, resets in 2 hours."
	const exit = "failed w5:p1: auth has exited while it was busy."
	for _, c := range []struct {
		name  string
		skips bool // an orchestrator that says nothing
		do    func(t *testing.T, w *muteWorld)
		want  []string
	}{
		{"usage limit, which the orchestrator says nothing about", true, quota, []string{limit}},
		{"usage limit of an agent with a promise", false, func(t *testing.T, w *muteWorld) {
			if _, err := w.sup.createPromise(pane, brain.PromiseRequest{Text: "tell me when it's done", Event: "done"}); err != nil {
				t.Fatal(err)
			}
			quota(t, w)
		}, []string{limit}},
		{"usage limit in a muted space", false, func(t *testing.T, w *muteWorld) { w.mute(t); quota(t, w) }, nil},
		{"Esc in its terminal", false, func(t *testing.T, w *muteWorld) {
			w.send(pane, "write the notes")
			setSessionLines(t, w.harness, pane, "codex", `{"type":"event_msg","payload":{"type":"turn_aborted","reason":"interrupted"}}`)
			doneAuth(w.harness)
		}, nil},
		{"Esc in the app, with no transcript", false, func(t *testing.T, w *muteWorld) {
			if _, err := w.sup.WindowKeys(context.Background(), pane, []string{"esc"}); err != nil {
				t.Fatal(err)
			}
			doneAuth(w.harness)
		}, nil},
		{"state unknown, then released", false, func(_ *testing.T, w *muteWorld) {
			w.exit(pane, herdr.StateWorking)
			w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: pane, From: herdr.StateUnknown, To: herdr.StateUnknown, At: w.clock.Now(), Released: true})
		}, []string{exit}},
		{"its pane ended with it", false, func(_ *testing.T, w *muteWorld) { gone(w, herdr.Transition{Closed: true, Source: "pane_exited"}) }, []string{exit}},
		{"exit in a muted space", false, func(t *testing.T, w *muteWorld) { w.mute(t); gone(w, herdr.Transition{Released: true}) }, nil},
		{"closed in herdr", false, func(_ *testing.T, w *muteWorld) { gone(w, herdr.Transition{Closed: true, Source: "pane_closed"}) }, nil},
		{"closed in the app", false, func(t *testing.T, w *muteWorld) {
			w.srv.Handle("pane.close", func(json.RawMessage) (any, error) { return map[string]any{"type": "ok"}, nil })
			if _, err := w.sup.UserClose(context.Background(), pane); err != nil {
				t.Fatal(err)
			}
			gone(w, herdr.Transition{Closed: true, Source: "pane_exited"}) // herdr-core says this for both
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var m *braintest.Model // without one every line is decided in code
			if c.skips {
				m = braintest.NewModel()
			}
			w := newMuteWorld(t, m, Quiet)
			w.aged(t, pane)
			c.do(t, w)
			w.clock.Advance(finishLongest)
			w.sup.sendDueFinishes()
			wantNotices(t, w, c.want...)
		})
	}
}

// A plain finish waits until the agent is at rest, and what would be a false
// alarm or the same news twice is not sent.
func TestNotifyPlainFinish(t *testing.T) {
	const auth, docs, shop = "w5:p1", "w6:p1", "w7:p1"
	finish := func(w *muteWorld, pane string) { w.transition(pane, herdr.StateWorking, herdr.StateDone) }
	work := func(w *muteWorld, pane string) { w.transition(pane, herdr.StateDone, herdr.StateWorking) }
	tick := func(w *muteWorld, d time.Duration) { w.clock.Advance(d); w.sup.sendDueFinishes() }
	said := braintest.NewModel()
	said.EventDefault = announceReply("Auth fixed the login.", "idle", "", "", false)
	for _, c := range []struct {
		name  string
		model *braintest.Model
		do    func(t *testing.T, w *muteWorld)
		want  []string
	}{
		{"once it stays at rest", nil, func(t *testing.T, w *muteWorld) {
			finish(w, auth)
			tick(w, finishSettle-time.Second)
			wantNotices(t, w)
			tick(w, time.Second)
			tick(w, time.Minute)
		}, []string{"plain done w5:p1: auth finished."}},
		{"in the orchestrator's words", said, func(_ *testing.T, w *muteWorld) {
			w.sup.touch(auth)
			finish(w, auth)
			tick(w, finishSettle)
		}, []string{"plain done w5:p1: Auth fixed the login."}},
		{"which the orchestrator skips", braintest.NewModel(), func(_ *testing.T, w *muteWorld) {
			w.sup.touch(auth)
			finish(w, auth)
			tick(w, finishSettle)
		}, []string{"plain done w5:p1: auth finished."}},
		{"which the chattiness level silences", braintest.NewModel(), func(_ *testing.T, w *muteWorld) {
			finish(w, docs)
			tick(w, finishSettle)
		}, []string{"plain done w6:p1: docs finished."}},
		{"a pause between two turns", nil, func(_ *testing.T, w *muteWorld) {
			finish(w, auth)
			w.clock.Advance(3 * time.Second)
			work(w, auth)
			tick(w, time.Minute)
		}, nil},
		{"the second within a minute", nil, func(_ *testing.T, w *muteWorld) {
			for range 2 {
				finish(w, auth)
				tick(w, finishSettle)
				work(w, auth)
			}
			w.clock.Advance(time.Minute)
			finish(w, auth)
			tick(w, finishSettle)
		}, []string{"plain done w5:p1: auth finished.", "plain done w5:p1: auth finished."}},
		{"an agent of a few seconds", nil, func(t *testing.T, w *muteWorld) {
			if _, err := w.store.Update(auth, func(a *state.Agent) { a.FirstSeen = w.clock.Now().Add(-finishMinLife + time.Second) }); err != nil {
				t.Fatal(err)
			}
			finish(w, auth)
			tick(w, finishSettle)
		}, nil},
		{"several close together", nil, func(_ *testing.T, w *muteWorld) {
			for _, pane := range []string{auth, docs, shop} {
				finish(w, pane)
				tick(w, 6*time.Second)
			}
			tick(w, finishSettle)
		}, []string{"plain done w7:p1: 3 agents finished."}},
		{"one that keeps its promise too", nil, func(t *testing.T, w *muteWorld) {
			if _, err := w.sup.createPromise(auth, brain.PromiseRequest{Text: "tell me when it's done", Event: "done"}); err != nil {
				t.Fatal(err)
			}
			finish(w, auth)
			tick(w, finishSettle)
			work(w, auth)
			finish(w, auth)
			tick(w, finishSettle)
		}, []string{"done w5:p1: As you asked: auth finished."}},
		{"of the user's own instruction", nil, func(_ *testing.T, w *muteWorld) {
			w.send(auth, "run the tests")
			finish(w, auth)
			tick(w, finishSettle)
		}, []string{"done w5:p1: auth finished."}},
		{"a space muted meanwhile", nil, func(t *testing.T, w *muteWorld) {
			finish(w, auth)
			w.mute(t)
			w.sup.WarmFolders(context.Background())
			tick(w, finishSettle)
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newMuteWorld(t, c.model, Normal)
			w.addAgent(docs, "docs", "codex", herdr.StateWorking)
			w.addAgent(shop, "shop", "codex", herdr.StateWorking)
			w.aged(t, auth, docs, shop)
			c.do(t, w)
			wantNotices(t, w, c.want...)
			for _, n := range w.fn.all() {
				if n.NeedsYou || n.Kind != push.KindDone {
					t.Errorf("notification = %+v, want a done that needs nobody", n)
				}
			}
		})
	}
}
