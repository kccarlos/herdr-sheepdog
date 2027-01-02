package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/edit"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

const editPane = "w5:p1"

// editor is a Claude Code at work in a folder of its own, with its record and its
// screen.
type editor struct {
	*harness
	t     *testing.T
	dir   string
	notes *fakeNotifier
	calls []editCall
}

type editCall struct {
	id, file, old, with string
	at                  time.Time
	done                bool
}

func newEditor(t *testing.T, opts ...func(*Config)) *editor {
	t.Helper()
	fn := &fakeNotifier{}
	dir := t.TempDir()
	short := func(c *Config) { c.DataDir, c.editReadFor = dir, 200*time.Millisecond }
	e := &editor{harness: newHarness(t, append([]func(*Config){withNotifier(fn), withWorkerLog(t.TempDir()), short}, opts...)...), t: t, dir: t.TempDir(), notes: fn}
	e.file("webhook.ts", "import a\nconst limit = 3\nconst wait = 1\n")
	e.addAgent(editPane, "auth", "claude", herdr.StateWorking)
	if _, err := e.store.Update(editPane, func(a *state.Agent) {
		a.Cwd, a.SessionSource, a.SessionKind, a.SessionValue = e.dir, "herdr:claude", herdr.SessionKindPath, filepath.Join(e.harness.dir, "s.jsonl")
	}); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *editor) file(name, text string) {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.dir, name), []byte(text), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

// call puts a waiting edit into the record.
func (e *editor) call(id, file, old, with string) {
	e.calls = append(e.calls, editCall{id: id, file: file, old: old, with: with, at: e.clock.Now()})
	e.record()
}

// answerA writes the result of the call a.
func (e *editor) answerA() {
	for i := range e.calls {
		e.calls[i].done = e.calls[i].done || e.calls[i].id == "a"
	}
	e.record()
}

func (e *editor) record() {
	e.t.Helper()
	var out strings.Builder
	for _, c := range e.calls {
		in, _ := json.Marshal(map[string]any{"file_path": filepath.Join(e.dir, c.file), "old_string": c.old, "new_string": c.with, "replace_all": false})
		fmt.Fprintf(&out, `{"type":"assistant","timestamp":%q,"message":{"id":"m1","content":[{"type":"tool_use","id":%q,"name":"Edit","input":%s}]}}`+"\n", c.at.Format(time.RFC3339Nano), c.id, in)
		if c.done {
			fmt.Fprintf(&out, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":"ok"}]}}`+"\n", c.id)
		}
	}
	if err := os.WriteFile(filepath.Join(e.harness.dir, "s.jsonl"), []byte(out.String()), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

// shows puts the question about file, with these rows in its box, on the screen.
func (e *editor) shows(file string, rows ...string) {
	rule, dashes := strings.Repeat("─", 60), strings.Repeat("╌", 60)
	e.srv.SetScreen(editPane, strings.Join(append(append([]string{rule, " Edit file", " " + file, "", dashes}, rows...), dashes, "",
		" Do you want to make this edit to "+file+"?", " ❯ 1. Yes", "   2. Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)", "   3. No", "", " tab to amend · esc to cancel"), "\n"))
}

func (e *editor) question() state.PendingAction {
	e.t.Helper()
	p, ok := e.pending()
	if !ok {
		e.t.Fatal("no question")
	}
	return p
}

// asksA is one edit on the screen, known and told; asksB puts another of the same
// file in its place, in the same words: A was answered at the computer, and herdr
// saw no change of state.
func (e *editor) asksA() state.PendingAction {
	e.t.Helper()
	e.call("a", "webhook.ts", "const limit = 3", "const limit = 5")
	e.shows("webhook.ts", " 2 -const limit = 3", " 2 +const limit = 5")
	e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
	p := e.question()
	if p.Edit == nil || p.Edit.View.State != edit.Shown || p.Edit.View.Hash == "" {
		e.t.Fatalf("A = %+v", p.Edit)
	}
	e.speak(e.lastPushText())
	e.clock.Advance(time.Second)
	return p
}

func (e *editor) asksB() {
	e.answerA()
	e.call("b", "webhook.ts", "const wait = 1", "const wait = 900")
	e.shows("webhook.ts", " 3 -const wait = 1", " 3 +const wait = 900")
	e.clock.Advance(time.Second)
}

func (e *editor) noKeys(what string) {
	e.t.Helper()
	if keys := e.sendKeysRequests(); len(keys) != 0 {
		e.t.Errorf("%s: send_keys = %v, want none", what, keys)
	}
}

// settled waits until the daemon's own turns are over.
func (e *editor) settled(ok func() bool) {
	e.t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); {
		if time.Now().After(end) {
			e.t.Fatal("it did not come")
		}
		time.Sleep(2 * time.Millisecond) // sleep-ok: waits for a state
	}
}

// Regression (M1): two edits of one file are asked for in the same words, and an
// answer meant for the first one, from an old app or the button on its
// notification, approves the second, which nobody saw.
func TestAnswerForAnEditNeverReachesTheNext(t *testing.T) {
	for name, tc := range map[string]struct {
		ctx  context.Context
		want error
		seen bool // the daemon saw B before the answer came
	}{
		"old app":                {context.Background(), ErrPendingGone, false},
		"old app, B is open":     {context.Background(), ErrPendingGone, true},
		"new app":                {nil, ErrEditChanged, false},
		"new app, B is open":     {nil, ErrPendingGone, true},
		"new app, could not see": {WithEditSeen(context.Background(), EditSeen{Unknown: true}), ErrEditChanged, false},
	} {
		e := newEditor(t)
		a := e.asksA()
		if n := e.notes.all(); len(n) != 1 || len(n[0].Options) != 3 || n[0].PendingID != a.ID || n[0].Text != "auth wants to edit webhook.ts, 1 added, 1 removed." {
			t.Errorf("%s: A's notification = %+v", name, n)
		}
		if tc.ctx == nil {
			tc.ctx = WithEditSeen(context.Background(), EditSeen{Hash: a.Edit.View.Hash})
		}
		e.asksB()
		if tc.seen {
			e.sup.reconcileReprompts(context.Background())
		}
		if _, err := e.sup.AnswerTap(tc.ctx, a.ID, 1); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
		e.noKeys(name)
		e.settled(func() bool { p, ok := e.pending(); return ok && p.ID != a.ID && len(e.notes.all()) == 2 })
		b := e.question()
		if b.Edit.View.Hash == "" || b.Edit.View.Hash == a.Edit.View.Hash || !strings.Contains(b.Edit.View.Head, "+const wait = 900") {
			t.Errorf("%s: B = %+v", name, b.Edit.View)
		}
		if n := e.notes.all()[1]; n.PendingID != b.ID || n.CollapseID() != a.ID {
			t.Errorf("%s: B's notification %q takes the place of %q, want %q", name, n.PendingID, n.CollapseID(), a.ID)
		}
		if got := e.log.ofType("pending.cancelled"); len(got) != 1 || got[0].Payload.(map[string]any)["id"] != a.ID {
			if r := e.log.ofType("pending.replaced"); len(r) != 1 || r[0].Payload.(map[string]any)["old_id"] != a.ID {
				t.Errorf("%s: A did not end: %+v %+v", name, got, r)
			}
		}
		if _, err := e.sup.AnswerTap(WithEditSeen(context.Background(), EditSeen{Hash: b.Edit.View.Hash}), b.ID, 1); err != nil || len(e.sendKeysRequests()) != 1 {
			t.Errorf("%s: a tap on B's own card: %v", name, err)
		}
	}
}

// Regression (M1): a yes that the user said about the first edit approves the
// second, on the fast path or through the orchestrator.
func TestYesForAnEditNeverReachesTheNext(t *testing.T) {
	for _, seen := range []bool{true, false} {
		for _, orchestrator := range []bool{true, false} {
			e := newEditor(t)
			a := e.asksA()
			if orchestrator {
				e.hear("yes")
			}
			e.asksB()
			if seen {
				e.sup.reconcileReprompts(context.Background())
			}
			if orchestrator {
				if _, err := (brainHost{e.sup}).AnswerPrompt(context.Background(), editPane, []string{"1"}); err == nil {
					t.Errorf("seen=%v: the orchestrator answered", seen)
				}
			} else if !seen {
				if res := e.say("yes"); !strings.Contains(res.Spoken, "nothing") {
					t.Errorf("the fast path: %+v", res)
				}
			}
			e.noKeys(fmt.Sprintf("seen=%v orchestrator=%v", seen, orchestrator))
			e.settled(func() bool { p, ok := e.pending(); return ok && p.ID != a.ID })
		}
	}
}

// Control: each way answers A while A waits.
func TestEditIsAnswered(t *testing.T) {
	for name, answer := range map[string]func(e *editor, a state.PendingAction) error{
		"old app": func(e *editor, a state.PendingAction) error {
			_, err := e.sup.AnswerTap(context.Background(), a.ID, 1)
			return err
		},
		"new app": func(e *editor, a state.PendingAction) error {
			_, err := e.sup.AnswerTap(WithEditSeen(context.Background(), EditSeen{Hash: a.Edit.View.Hash}), a.ID, 1)
			return err
		},
		"yes": func(e *editor, _ state.PendingAction) error { e.say("yes"); return nil },
		"orchestrator": func(e *editor, _ state.PendingAction) error {
			e.hear("yes")
			_, err := (brainHost{e.sup}).AnswerPrompt(context.Background(), editPane, []string{"1"})
			return err
		},
	} {
		e := newEditor(t)
		a := e.asksA()
		if err := answer(e, a); err != nil || len(e.sendKeysRequests()) != 1 {
			t.Errorf("%s: %v, keys %v", name, err, e.sendKeysRequests())
		}
	}
}

// Regression: an answer goes out though the change is another one than the card
// showed, cannot be read at that moment, or is still being read.
func TestEditAnswerIsChecked(t *testing.T) {
	type with = func(e *editor, a state.PendingAction) EditSeen
	hash := func(_ *editor, a state.PendingAction) EditSeen { return EditSeen{Hash: a.Edit.View.Hash} }
	half := (*editor).half
	for name, tc := range map[string]struct {
		seen   with
		before func(e *editor)
		want   error
		keeps  bool // the question stays as it is
	}{
		"another hash":              {func(*editor, state.PendingAction) EditSeen { return EditSeen{Hash: "0000"} }, nil, ErrEditChanged, true},
		"unknown, though known":     {func(*editor, state.PendingAction) EditSeen { return EditSeen{Unknown: true} }, nil, ErrEditChanged, true},
		"cannot be read":            {hash, half, ErrEditChanged, true},
		"cannot be read, old app":   {nil, half, ErrEditChanged, true},
		"the call has run":          {hash, func(e *editor) { e.answerA() }, ErrEditChanged, false},
		"its text is gone":          {hash, func(e *editor) { e.file("webhook.ts", "nothing\n") }, ErrEditChanged, false},
		"its text is gone, old app": {nil, func(e *editor) { e.file("webhook.ts", "nothing\n") }, ErrPendingGone, false},
		"only the file moved":       {hash, func(e *editor) { e.file("webhook.ts", "one more\nimport a\nconst limit = 3\nconst wait = 1\n") }, nil, false},
	} {
		e := newEditor(t)
		a := e.asksA()
		ctx := context.Background()
		if tc.seen != nil {
			ctx = WithEditSeen(ctx, tc.seen(e, a))
		}
		if tc.before != nil {
			tc.before(e)
		}
		_, err := e.sup.AnswerTap(ctx, a.ID, 1)
		if !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
		if tc.want == nil {
			if len(e.sendKeysRequests()) != 1 {
				t.Errorf("%s: no key", name)
			}
			continue
		}
		e.noKeys(name)
		if _, ok := e.store.Question(a.ID); ok != tc.keeps {
			t.Errorf("%s: question stays = %v, want %v", name, ok, tc.keeps)
		}
	}
}

// Regression: the change that is read a moment later makes a new question, or the
// answers and the notification do not wait for it, or wait for ever.
func TestEditIsReadOnce(t *testing.T) {
	for _, comes := range []bool{true, false} {
		e := newEditor(t, func(c *Config) { c.editReadFor = 600 * time.Millisecond })
		e.record() // empty
		e.shows("webhook.ts", " 2 -const limit = 3", " 2 +const limit = 5")
		over := make(chan struct{})
		go func() { defer close(over); e.transition(editPane, herdr.StateWorking, herdr.StateBlocked) }()
		e.settled(func() bool { _, ok := e.pending(); return ok })
		p := e.question()
		if p.Edit.View.State != edit.Reading || p.Edit.View.Hash != "" {
			t.Errorf("comes=%v: at first %+v", comes, p.Edit.View)
		}
		if _, err := e.sup.AnswerTap(WithEditSeen(context.Background(), EditSeen{Unknown: true}), p.ID, 1); !errors.Is(err, ErrEditReading) {
			t.Errorf("comes=%v: an answer while it is read: %v", comes, err)
		}
		e.hear("no")
		if _, err := (brainHost{e.sup}).AnswerPrompt(context.Background(), editPane, []string{"3"}); err == nil {
			t.Errorf("comes=%v: a word while it is read was taken", comes)
		}
		if n := e.notes.all(); len(n) != 0 {
			t.Errorf("comes=%v: the notification did not wait: %+v", comes, n)
		}
		e.noKeys("reading")
		if comes {
			e.call("a", "webhook.ts", "const limit = 3", "const limit = 5")
		}
		<-over
		now, n := e.question(), e.notes.all()
		if now.ID != p.ID || len(n) != 1 {
			t.Fatalf("comes=%v: id %q, was %q; %d notifications", comes, now.ID, p.ID, len(n))
		}
		if comes && (now.Edit.View.State != edit.Shown || len(n[0].Options) != 3) {
			t.Errorf("read: %+v, %+v", now.Edit.View, n[0])
		}
		if !comes && (now.Edit.View.State != edit.Unknown || len(n[0].Options) != 3 || n[0].Text != "auth wants to edit webhook.ts.") {
			t.Errorf("not read: %+v, %+v", now.Edit.View, n[0])
		}
		for _, l := range append(e.log.ofType("pending.created"), e.log.ofType("pending.edit")...) {
			if b, _ := json.Marshal(l.Payload); strings.Contains(string(b), "const limit") || strings.Contains(string(b), e.dir) {
				t.Errorf("the log has a line or a path: %s", b)
			}
		}
	}
}

// Regression: after a restart the same edit is a new question, or the one that
// took its place while the daemon was down is not.
func TestEditOverARestart(t *testing.T) {
	for _, another := range []bool{false, true} {
		e := newEditor(t)
		a := e.asksA()
		if b, err := os.ReadFile(filepath.Join(e.harness.dir, "state.json")); err != nil || strings.Contains(string(b), "const limit") || strings.Contains(string(b), e.dir+"/") {
			t.Errorf("state.json keeps the change (%v)", err)
		}
		if another {
			e.asksB()
		}
		e.restart()
		e.sup.reconcileReprompts(context.Background())
		p := e.question()
		if (p.ID == a.ID) == another || p.Edit == nil || p.Edit.View.State != edit.Shown || (p.Edit.View.Hash == a.Edit.View.Hash) == another {
			t.Errorf("another=%v: %q was %q, %+v", another, p.ID, a.ID, p.Edit)
		}
	}
}

// restart is the daemon stopped and started again over the same state.
func (e *editor) restart() {
	e.t.Helper()
	store, err := state.Open(filepath.Join(e.harness.dir, "state.json"), state.Options{})
	if err != nil {
		e.t.Fatal(err)
	}
	cfg := e.sup.cfg
	e.sup.shutdown()
	e.clock.Advance(time.Second) // ids have the second in them
	if e.sup, err = New(store, e.client, nil, e.pusher, e.log, cfg); err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(e.sup.shutdown)
	e.store = store
}

// half leaves a line in the record that is not written to its end.
func (e *editor) half() {
	f, err := os.OpenFile(filepath.Join(e.harness.dir, "s.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = f.WriteString(`{"type":`)
	_ = f.Close()
}

// unknownAfter waits for the open question that took the place of a, and cannot be seen.
func (e *editor) unknownAfter(a state.PendingAction) state.PendingAction {
	e.t.Helper()
	e.settled(func() bool {
		p, ok := e.pending()
		return ok && p.ID != a.ID && p.Edit != nil && p.Edit.View.State == edit.Unknown
	})
	return e.question()
}

// Regression (M1): a change that was known and cannot be told any more keeps its
// question, so that only the first tap is refused, and the next one, from A's
// notification or an old app, approves what nobody saw.
//
// slow: four cases, each waits out the time in which a change is read.
func TestAChangeThatCannotBeToldIsAnotherQuestion(t *testing.T) {
	for name, goes := range map[string]func(e *editor){
		"its text is gone": func(e *editor) { e.file("webhook.ts", "nothing\n") },
		"B does not match": func(e *editor) {
			e.answerA()
			e.call("b", "webhook.ts", "const nowhere = 1", "const nowhere = 2")
			e.shows("webhook.ts", " 3 -const wait = 1", " 3 +const wait = 900")
			e.clock.Advance(time.Second)
		},
	} {
		for _, seen := range []bool{true, false} {
			e := newEditor(t)
			a := e.asksA()
			goes(e)
			if seen {
				e.sup.reconcileReprompts(context.Background())
			}
			for tap := range 2 {
				if _, err := e.sup.AnswerTap(context.Background(), a.ID, 1); !errors.Is(err, ErrPendingGone) {
					t.Errorf("%s, seen=%v: tap %d: %v", name, seen, tap, err)
				}
			}
			b := e.unknownAfter(a)
			e.settled(func() bool { return len(e.notes.all()) == 2 })
			if n := e.notes.all()[1]; n.PendingID != b.ID || n.CollapseID() != a.ID {
				t.Errorf("%s, seen=%v: the notification %q takes the place of %q, want %q", name, seen, n.PendingID, n.CollapseID(), a.ID)
			}
			e.noKeys(name)
			if _, err := e.sup.AnswerTap(WithEditSeen(context.Background(), EditSeen{Unknown: true}), b.ID, 1); err != nil {
				t.Errorf("%s, seen=%v: a tap on its own card: %v", name, seen, err)
			}
		}
	}
}

// Regression (M2): after a restart an edit that is not found, or whose record is
// half written, has no change for ever: the card does not say that it cannot be
// seen, a tap is not checked, and no word is taken, also no No.
//
// slow: four cases, two with a restart, each waits out the time in which a change is read.
func TestAnEditThatIsNotFoundAfterARestart(t *testing.T) {
	for name, goes := range map[string]func(e *editor){
		"not found":    func(e *editor) { e.calls = nil; e.record() },
		"half written": (*editor).half,
	} {
		for _, known := range []bool{true, false} {
			e := newEditor(t)
			var a state.PendingAction
			if known {
				a = e.asksA()
				goes(e)
			} else {
				e.record()
				goes(e)
				e.shows("webhook.ts", " 2 -const limit = 3", " 2 +const limit = 5")
				e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
				a = e.question()
			}
			e.restart()
			if known { // the first thing that comes is a tap on the old card
				if _, err := e.sup.AnswerTap(context.Background(), a.ID, 1); err == nil {
					t.Errorf("%s: the old card's tap was sent", name)
				}
				e.noKeys(name)
				a = e.unknownAfter(a)
			} else {
				e.sup.reconcileReprompts(context.Background())
				if p := e.question(); p.ID != a.ID || p.Edit == nil || p.Edit.View.State != edit.Unknown {
					t.Errorf("%s: %q was %q, %+v", name, p.ID, a.ID, p.Edit)
				}
			}
			e.clock.Advance(time.Second)
			e.hear("no")
			if _, err := (brainHost{e.sup}).AnswerPrompt(context.Background(), editPane, []string{"3"}); err != nil || len(e.sendKeysRequests()) != 1 {
				t.Errorf("%s, known=%v: a No: %v", name, known, err)
			}
		}
	}
}

// Regression: a question whose change could not be read from the start can never be
// answered while its record stays unreadable.
func TestAnUnreadableRecordLeavesATap(t *testing.T) {
	e := newEditor(t)
	e.record()
	e.half()
	e.shows("webhook.ts", " 2 -const limit = 3", " 2 +const limit = 5")
	e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
	p := e.question()
	if _, err := e.sup.AnswerTap(WithEditSeen(context.Background(), EditSeen{Unknown: true}), p.ID, 1); err != nil || len(e.sendKeysRequests()) != 1 {
		t.Errorf("a tap: %v", err)
	}
}

// Regression (S7): of two edits that were written together the second takes the id of
// the first, which was answered while the daemon was down; or an unseen one's.
func TestTwoEditsOverARestart(t *testing.T) {
	for _, known := range []bool{true, false} {
		e := newEditor(t)
		e.call("b", "webhook.ts", "const wait = 1", "const wait = 900")
		var a state.PendingAction
		if known {
			a = e.asksA()
		} else {
			e.call("a", "webhook.ts", "const limit = 3", "const limit = 5")
			e.shows("webhook.ts", " 9 -not there")
			e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
			a = e.question()
		}
		e.answerA()
		e.shows("webhook.ts", " 3 -const wait = 1", " 3 +const wait = 900")
		e.restart()
		if _, err := e.sup.AnswerTap(context.Background(), a.ID, 1); !errors.Is(err, ErrPendingGone) {
			t.Errorf("known=%v: A's answer: %v", known, err)
		}
		e.noKeys("the second edit")
		e.settled(func() bool {
			p, ok := e.pending()
			return ok && p.ID != a.ID && p.Edit != nil && p.Edit.View.State == edit.Shown
		})
	}
}

// Regression (C2): two edits that cannot be seen, one after the other, are one
// question, though their calls prove that they are two.
func TestTwoUnseenEditsAreTwoQuestions(t *testing.T) {
	e := newEditor(t)
	e.call("a", "webhook.ts", "const nowhere = 1", "const nowhere = 2")
	e.shows("webhook.ts", " 9 -const nowhere = 1")
	e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
	a := e.question()
	e.sup.reconcileReprompts(context.Background())
	if p := e.question(); p.ID != a.ID || a.Edit.View.State != edit.Unknown {
		t.Fatalf("the same one: %q was %q, %+v", p.ID, a.ID, a.Edit)
	}
	e.answerA()
	e.call("b", "webhook.ts", "const nowhere = 3", "const nowhere = 4")
	if _, err := e.sup.AnswerTap(WithEditSeen(context.Background(), EditSeen{Unknown: true}), a.ID, 1); !errors.Is(err, ErrEditChanged) {
		t.Errorf("A's answer: %v", err)
	}
	e.noKeys("the second edit")
	e.unknownAfter(a)
}

// Regression (S6): a read that never ends holds the question, its notification and
// everything that waits for them.
func TestAReadThatHangsIsOver(t *testing.T) {
	e := newEditor(t)
	sub := filepath.Join(e.harness.dir, "s", "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(sub, "x.jsonl"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.record()
	e.shows("webhook.ts", " 2 -const limit = 3", " 2 +const limit = 5")
	over := make(chan struct{})
	go func() { defer close(over); e.transition(editPane, herdr.StateWorking, herdr.StateBlocked) }()
	select {
	case <-over:
	case <-time.After(5 * time.Second):
		t.Fatal("the supervisor hangs")
	}
	if p := e.question(); p.Edit.View.State != edit.Unknown {
		t.Errorf("%+v", p.Edit.View)
	}
}

// Regression: of two edits that wait side by side the wrong one is shown, or the
// second keeps the id of the first.
func TestTwoEditsSideBySide(t *testing.T) {
	e := newEditor(t)
	e.call("b", "webhook.ts", "const wait = 1", "const wait = 900")
	a := e.asksA()
	if !strings.Contains(a.Edit.View.Head, "+const limit = 5") || strings.Contains(a.Edit.View.Head, "900") {
		t.Errorf("shown: %s", a.Edit.View.Head)
	}
	e.answerA()
	e.shows("webhook.ts", " 3 -const wait = 1", " 3 +const wait = 900")
	e.sup.reconcileReprompts(context.Background())
	if b := e.question(); b.ID == a.ID || !strings.Contains(b.Edit.View.Head, "900") {
		t.Errorf("then: %q was %q\n%s", b.ID, a.ID, b.Edit.View.Head)
	}
}

// Regression: words, or a button on a notification, approve a change that the user
// was not shown whole; or a tap does not.
func TestUnseenEditNeedsATap(t *testing.T) {
	const key = "sk-abcdefghijklmnopqrstuvwx"
	for name, tc := range map[string]struct {
		file, text, with string
		state            string
		said             string
	}{
		".env":    {".env", "A=1\n", "A=hunter2", edit.Partly, "auth wants to edit .env. Open it to answer."},
		"a key":   {"pay.ts", "A=1\n", "A='" + key + "'", edit.Partly, "auth wants to edit pay.ts. Open it to answer."},
		"no text": {"pay.ts", "A=1\n\x00", "A=2", edit.Partly, "auth wants to edit pay.ts. Open it to answer."},
	} {
		e := newEditor(t)
		e.file(tc.file, tc.text)
		e.call("a", tc.file, "A=1", tc.with)
		e.shows(tc.file, " 1 -A=1", " 1 +"+tc.with)
		e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
		p := e.question()
		if p.Edit.View.State != tc.state {
			t.Errorf("%s: %+v", name, p.Edit.View)
		}
		if n := e.notes.all(); len(n) != 1 || len(n[0].Options) != 0 || n[0].Text != tc.said {
			t.Errorf("%s: notifications = %+v", name, n)
		}
		e.speak(e.lastPushText())
		for _, words := range []string{"yes", "option one", "go for it"} {
			e.clock.Advance(time.Second)
			if words == "yes" {
				if res := e.say(words); res.Spoken != tc.said {
					t.Errorf("%s: %q: %+v", name, words, res)
				}
			}
			e.hear(words)
			if _, err := (brainHost{e.sup}).AnswerPrompt(context.Background(), editPane, []string{"1"}); err == nil || !strings.Contains(err.Error(), "tap it") {
				t.Errorf("%s: %q through the orchestrator: %v", name, words, err)
			}
		}
		e.noKeys(name)
		for _, typ := range []string{"pending.created", "pending.edit", "supervisor.push_skipped", "brain.rail_blocked"} {
			for _, l := range e.log.ofType(typ) {
				if b, _ := json.Marshal(l.Payload); strings.Contains(string(b), "hunter2") || strings.Contains(string(b), key) {
					t.Errorf("%s: %s has it: %s", name, typ, b)
				}
			}
		}
		if _, err := e.sup.AnswerTap(WithEditSeen(context.Background(), EditSeen{Hash: p.Edit.View.Hash, Unknown: p.Edit.View.Hash == ""}), p.ID, 1); err != nil || len(e.sendKeysRequests()) != 1 {
			t.Errorf("%s: a tap: %v", name, err)
		}
	}
}

// Nothing of an edit that Sheepdog cannot see is known to be hidden, so it is answered
// as before edits were read: by a button on the notification, by a yes, by a tap.
// Regression: agy's and Codex's edits took only a tap on the card.
func TestUnknownEditIsAnsweredAsAnyQuestion(t *testing.T) {
	for name, answer := range map[string]func(h *harness, p state.PendingAction) error{
		"a button": func(h *harness, p state.PendingAction) error {
			_, err := h.sup.AnswerTap(context.Background(), p.ID, 1)
			return err
		},
		"a yes": func(h *harness, _ state.PendingAction) error {
			h.say("yes")
			return nil
		},
		"a yes through the orchestrator": func(h *harness, _ state.PendingAction) error {
			h.hear("yes")
			_, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), editPane, []string{"1"})
			return err
		},
	} {
		check := func(agent string, h *harness, fn *fakeNotifier, options int, said string) {
			t.Helper()
			p, _ := h.pending()
			if p.Edit == nil || p.Edit.View.State != edit.Unknown || p.SpokenSummary != said {
				t.Fatalf("%s, %s: question = %+v", agent, name, p)
			}
			if n := fn.all(); len(n) != 1 || len(n[0].Options) != options || n[0].Text != said {
				t.Errorf("%s, %s: notifications = %+v", agent, name, n)
			}
			h.speak(h.lastPushText())
			h.clock.Advance(time.Second)
			if err := answer(h, p); err != nil || !slices.Equal(h.sendKeysRequests(), [][2]string{{editPane, "1"}}) {
				t.Errorf("%s, %s: %v, keys %v", agent, name, err, h.sendKeysRequests())
			}
		}
		fn := &fakeNotifier{}
		h := newHarness(t, withNotifier(fn))
		h.addAgent(editPane, "auth", "agy", herdr.StateWorking)
		h.block(editPane, "agy-edit-prompt.screen.txt")
		check("agy", h, fn, 2, "auth wants to edit a file.")

		e := newEditor(t)
		e.call("a", "webhook.ts", "const nowhere = 1", "const nowhere = 2")
		e.shows("webhook.ts", " 9 -const nowhere = 1")
		e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
		check("claude", e.harness, e.notes, 3, "auth wants to edit webhook.ts.")
	}
}

// Regression: the secret changes with each start, so that every open edit asks again,
// or one that others can read is used.
func TestEditSecretIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, editSecretName)
	first := editSecretIn(dir)
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("the file: %v %v", st, err)
	}
	if !slices.Equal(editSecretIn(dir), first) {
		t.Error("another one after a restart")
	}
	if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // what the test is about
		t.Fatal(err)
	}
	if next := editSecretIn(dir); slices.Equal(next, first) || !slices.Equal(editSecretIn(dir), next) {
		t.Error("one that others could read is used, or the new one is not kept")
	}
}

// Regression: an old button, or a yes, for an edit that could not be seen approves the
// next one of the same file, which can be.
func TestAnswerForAnUnseenEditNeverReachesTheNext(t *testing.T) {
	for _, seen := range []bool{false, true} { // the daemon saw B before the answer came
		e := newEditor(t)
		e.call("a", "webhook.ts", "const nowhere = 1", "const nowhere = 2")
		e.shows("webhook.ts", " 9 -const nowhere = 1")
		e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
		a := e.question()
		if a.Edit.View.State != edit.Unknown {
			t.Fatalf("A = %+v", a.Edit.View)
		}
		e.speak(e.lastPushText())
		e.clock.Advance(time.Second)
		e.hear("yes")
		e.asksB()
		if seen {
			e.sup.reconcileReprompts(context.Background())
		}
		if _, err := e.sup.AnswerTap(context.Background(), a.ID, 1); !errors.Is(err, ErrPendingGone) {
			t.Errorf("seen=%v: A's button: %v", seen, err)
		}
		e.settled(func() bool {
			p, ok := e.pending()
			return ok && p.ID != a.ID && p.Edit != nil && p.Edit.View.State == edit.Shown
		})
		if _, err := (brainHost{e.sup}).AnswerPrompt(context.Background(), editPane, []string{"1"}); err == nil {
			t.Errorf("seen=%v: the yes for A answered B", seen)
		}
		e.noKeys("the next edit")
	}
}

// Regression: a yes said for an edit that cannot be seen approves the next one that
// cannot be seen either, also over a restart.
//
// slow: four cases, two with a restart, each waits out the time in which a change is read.
func TestYesForAnUnseenEditNeverReachesTheNext(t *testing.T) {
	for _, restart := range []bool{false, true} {
		for _, noticed := range []bool{false, true} { // the daemon saw B before the yes is used
			name := fmt.Sprintf("restart=%v noticed=%v", restart, noticed)
			e := newEditor(t)
			e.call("a", "webhook.ts", "const nowhere = 1", "const nowhere = 2")
			e.shows("webhook.ts", " 9 -const nowhere = 1")
			e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
			a := e.question()
			e.speak(e.lastPushText())
			e.clock.Advance(time.Second)
			e.hear("yes")
			e.answerA()
			e.call("b", "webhook.ts", "const nowhere = 3", "const nowhere = 4")
			e.clock.Advance(time.Second)
			if restart {
				e.restart()
			}
			if noticed {
				e.sup.reconcileReprompts(context.Background())
				e.sup.replies.Wait()
				if b := e.question(); b.ID == a.ID || b.Edit.View.State != edit.Unknown {
					t.Errorf("%s: B = %q (A was %q), %+v", name, b.ID, a.ID, b.Edit.View)
				}
			}
			if _, err := (brainHost{e.sup}).AnswerPrompt(context.Background(), editPane, []string{"1"}); err == nil {
				t.Errorf("%s: the yes for A answered B", name)
			}
			e.noKeys(name)
		}
	}
}

// Regression: after a restart, or when two wait side by side, an edit that cannot be
// seen takes the id of the one before it, so that A's old button approves B.
//
// slow: eight cases, four with a restart, each waits out the time in which a change is read.
func TestAnUnseenEditDoesNotTakeTheIdOfAnother(t *testing.T) {
	for _, restart := range []bool{false, true} {
		for _, together := range []bool{false, true} { // B was written with A
			for _, same := range []bool{false, true} { // control: A still waits
				name := fmt.Sprintf("restart=%v together=%v same=%v", restart, together, same)
				e := newEditor(t)
				e.call("a", "webhook.ts", "const nowhere = 1", "const nowhere = 2")
				if together {
					e.call("b", "webhook.ts", "const nowhere = 3", "const nowhere = 4")
				}
				e.shows("webhook.ts", " 9 -const nowhere = 1")
				e.transition(editPane, herdr.StateWorking, herdr.StateBlocked)
				a := e.question()
				if !same {
					e.answerA()
					if !together {
						e.call("b", "webhook.ts", "const nowhere = 3", "const nowhere = 4")
					}
				}
				if restart {
					e.restart()
				}
				_, err := e.sup.AnswerTap(context.Background(), a.ID, 1)
				if same {
					if err != nil || len(e.sendKeysRequests()) != 1 {
						t.Errorf("%s: A's own answer: %v", name, err)
					}
					continue
				}
				if !errors.Is(err, ErrPendingGone) {
					t.Errorf("%s: A's button: %v", name, err)
				}
				e.noKeys(name)
			}
		}
	}
}
