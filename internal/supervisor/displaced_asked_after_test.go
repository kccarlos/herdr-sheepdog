package supervisor

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// askedAfter is auth finished at a prompt that was spoken, then docs at one
// that was spoken after it; auth's pane then goes to st. Idle: the user
// looked at it.
type askedAfter struct {
	*harness
	t          *testing.T
	auth, docs state.PendingAction
}

func newAskedAfter(t *testing.T, st herdr.State) *askedAfter {
	t.Helper()
	w := newAuthAsked(t, st)
	w.askDocs()
	return w
}

func newAuthAsked(t *testing.T, st herdr.State) *askedAfter {
	t.Helper()
	w := &askedAfter{harness: newHarness(t), t: t}
	w.addAgent(authPane, "auth", "codex", herdr.StateWorking)
	w.addAgent(docsPane, "docs", "codex", herdr.StateWorking)
	w.srv.SetScreen(authPane, fixture(t, "claude-permission-prompt.screen.txt"))
	if st == herdr.StateBlocked {
		w.transition(authPane, herdr.StateWorking, st)
	} else {
		w.transition(authPane, herdr.StateWorking, herdr.StateDone)
	}
	w.auth, _ = w.pending()
	if w.auth.PaneID != authPane {
		t.Fatalf("pending = %+v, want auth", w.auth)
	}
	w.speak(w.lastPushText())
	if st == herdr.StateIdle {
		w.transition(authPane, herdr.StateDone, st)
	}
	w.clock.Advance(time.Second)
	return w
}

func (w *askedAfter) askDocs() {
	w.t.Helper()
	w.docs, _ = w.pendingAfterDocsBlocked()
	w.speak(w.lastPushText())
	w.clock.Advance(time.Second)
}

func (w *askedAfter) pendingAfterDocsBlocked() (state.PendingAction, bool) {
	w.t.Helper()
	blockDocs(w.t, w.harness)
	return w.pending()
}

// answer has the orchestrator send p's yes on the user's words.
func (w *askedAfter) answer(p state.PendingAction, words string) error {
	w.t.Helper()
	w.hear(words)
	return w.send(p)
}

func (w *askedAfter) send(p state.PendingAction) error {
	_, err := (brainHost{w.sup}).AnswerPrompt(context.Background(), p.PaneID, p.YesKeys)
	w.clock.Advance(time.Second)
	return err
}

// refused answers auth with a plain yes and wants auth asked again; it returns
// that line, not spoken yet.
func (w *askedAfter) refused() string {
	w.t.Helper()
	before := len(w.pushTexts())
	if err := w.answer(w.auth, "Yes."); err == nil || w.keysTo(authPane) != 0 {
		w.t.Fatalf("a plain yes approved auth's prompt, though docs asked after it (%v)", err)
	}
	if len(w.pushTexts()) != before+1 {
		w.t.Fatalf("pushes after the refusal = %q, want auth's question once more", w.pushTexts()[before:])
	}
	return w.lastPushText()
}

func (w *askedAfter) approved(p state.PendingAction, words string) {
	w.t.Helper()
	if err := w.answer(p, words); err != nil || w.keysTo(p.PaneID) != 1 {
		w.t.Fatalf("%q to %s: %d key presses, %v; want 1", words, p.PaneID, w.keysTo(p.PaneID), err)
	}
}

// The user heard auth's question, then docs', and looked at auth's window. A
// plain yes is about docs: it does not approve auth, whose question is asked
// again. After that, or with auth named, a yes does.
func TestPlainYesIsNotForAnIdlePaneAskedEarlier(t *testing.T) {
	w := newAskedAfter(t, herdr.StateIdle)
	line := w.refused()
	for _, want := range []string{"did not send that to auth", "docs asked after it", w.auth.Question, "say auth in your answer"} {
		if !strings.Contains(line, want) {
			t.Errorf("the refusal says %q, want %q in it", line, want)
		}
	}
	w.speak(line)
	w.clock.Advance(time.Second)
	w.approved(w.auth, "Yes.")
}

func TestAnswersTheIdleRuleLetsThrough(t *testing.T) {
	t.Run("auth named", func(t *testing.T) {
		w := newAskedAfter(t, herdr.StateIdle)
		w.approved(w.auth, "Yes, auth can go ahead.")
	})
	t.Run("the newer question", func(t *testing.T) {
		w := newAskedAfter(t, herdr.StateIdle)
		w.approved(w.docs, "Yes.")
	})
	t.Run("the newer question, idle too", func(t *testing.T) {
		w := newAuthAsked(t, herdr.StateIdle)
		w.srv.SetScreen(docsPane, fixture(t, "codex-approval-prompt.screen.txt"))
		w.transition(docsPane, herdr.StateWorking, herdr.StateDone)
		w.docs, _ = w.pending()
		w.speak(w.lastPushText())
		w.transition(docsPane, herdr.StateDone, herdr.StateIdle)
		w.clock.Advance(time.Second)
		w.approved(w.docs, "Yes.")
	})
	t.Run("auth's is the only question", func(t *testing.T) {
		w := newAuthAsked(t, herdr.StateIdle)
		w.approved(w.auth, "Yes.")
	})
	t.Run("the newer question was answered", func(t *testing.T) {
		w := newAskedAfter(t, herdr.StateIdle)
		w.approved(w.docs, "Yes.")
		w.transition(docsPane, herdr.StateBlocked, herdr.StateWorking)
		w.approved(w.auth, "Yes.")
	})
	t.Run("the newer question was only mentioned", func(t *testing.T) {
		w := newAuthAsked(t, herdr.StateIdle)
		w.docs, _ = w.pendingAfterDocsBlocked()
		w.sup.toldInReply("Docs needs a decision on printf.")
		if got := w.tellingOf(w.docs); got != "mention" {
			t.Fatalf("setup: docs' question = %q, want a mention", got)
		}
		w.clock.Advance(time.Second)
		w.approved(w.auth, "Yes.")
	})
	t.Run("one reply read both out", func(t *testing.T) {
		w := newAuthAsked(t, herdr.StateIdle)
		w.docs, _ = w.pendingAfterDocsBlocked()
		w.sup.toldInReply(w.auth.SpokenSummary + " " + w.docs.SpokenSummary)
		w.clock.Advance(time.Second)
		w.approved(w.auth, "Yes.")
	})
	for _, st := range []herdr.State{herdr.StateBlocked, herdr.StateDone} {
		t.Run("auth is "+string(st), func(t *testing.T) {
			w := newAskedAfter(t, st)
			w.approved(w.auth, "Yes.")
		})
	}
}

// Asking auth's question again counts only once the user heard it, and only
// for words begun after it.
func TestRepeatedQuestionCountsOnceHeard(t *testing.T) {
	push := func(w *askedAfter, line string) {
		w.sup.OnVoiceEvent(voice.EventPush{Text: line, Urgency: voice.UrgencyInterrupt, PendingID: w.auth.ID})
	}
	cut := func(w *askedAfter, full, heard, uttID string) {
		w.sup.OnVoiceEvent(voice.EventInterrupted{})
		w.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirOut, Text: heard, Final: true, Cut: &voice.TranscriptCut{Full: full, HeardMs: 400, UtteranceID: uttID}})
	}
	for name, again := range map[string]func(w *askedAfter, line string){
		"line not voiced": func(w *askedAfter, line string) {
			push(w, line)
			w.sup.OnVoiceEvent(voice.EventPushUnheard{Push: voice.UnheardPush{Text: line, Reason: voice.UnheardNotVoiced}})
		},
		"line cut before the question": func(w *askedAfter, line string) {
			push(w, line)
			cut(w, line, "I did not send", "")
		},
		"reply cut before the question": func(w *askedAfter, _ string) {
			w.sup.toldInReplyFor(w.auth.SpokenSummary, "", "u1")
			cut(w, w.auth.SpokenSummary, "Okay.", "u1")
		},
		"reply cancelled": func(w *askedAfter, _ string) {
			w.sup.toldInReplyFor(w.auth.SpokenSummary, "", "u1")
			w.sup.OnVoiceEvent(voice.EventToolResult{Result: voice.ToolResult{UtteranceID: "u1"}, Cancelled: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newAskedAfter(t, herdr.StateIdle)
			again(w, w.refused())
			w.clock.Advance(time.Second)
			w.refused()
		})
	}
	t.Run("the same words sent again", func(t *testing.T) {
		w := newAskedAfter(t, herdr.StateIdle)
		push(w, w.refused())
		if err := w.send(w.auth); err == nil || w.keysTo(authPane) != 0 {
			t.Fatalf("the refused words approved auth once it was asked again (%v)", err)
		}
	})
	t.Run("words begun before it", func(t *testing.T) {
		w := newAskedAfter(t, herdr.StateIdle)
		line := w.refused()
		w.hear("Yes.")
		push(w, line)
		if err := w.send(w.auth); err == nil || w.keysTo(authPane) != 0 {
			t.Fatalf("words begun before auth was asked again approved it (%v)", err)
		}
	})
}

// Which question was asked last survives a daemon restart.
func TestAskedAfterSurvivesARestart(t *testing.T) {
	for _, askedAgain := range []bool{false, true} {
		w := newAskedAfter(t, herdr.StateIdle)
		if askedAgain {
			w.speak(w.refused())
		}
		store, err := state.Open(w.store.Path(), state.Options{})
		if err != nil {
			t.Fatal(err)
		}
		w.sup, err = New(store, w.client, nil, w.pusher, w.log, Config{PendingTTL: 120 * time.Second, Now: w.clock.Now, DataDir: w.dir, inputGrace: -1, relayAfter: -1, namesDebounce: namesNever})
		if err != nil {
			t.Fatal(err)
		}
		defer w.sup.shutdown()
		w.clock.Advance(time.Second)
		if askedAgain {
			w.approved(w.auth, "Yes.")
		} else {
			w.refused()
		}
	}
}

// A question told while it was not open was told then, not when it opens again.
func TestRevivedIdleQuestionIsNotTheNewest(t *testing.T) {
	for _, reopened := range []bool{false, true} {
		w := newAuthAsked(t, herdr.StateIdle)
		w.srv.SetScreen(authPane, "loading")
		w.sup.mu.Lock()
		w.sup.dropPendingFor(authPane, "prompt_gone", state.PendingAnswerPrompt)
		w.sup.dropQuestionLocked(w.auth)
		w.sup.mu.Unlock()
		if firstQuestionOf(w.harness, authPane) != "" {
			t.Fatal("setup: auth's question is still open")
		}
		w.srv.SetScreen(authPane, fixture(t, "claude-permission-prompt.screen.txt"))
		w.sup.toldInReply(w.auth.SpokenSummary)
		w.askDocs()
		if reopened {
			w.sup.mu.Lock()
			w.sup.installedLocked(w.auth)
			err := w.store.SetQuestion(w.auth)
			w.sup.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
		}
		w.refused()
	}
}

// With several later questions the newest is the one named, each time the
// rule is read: the refusal is recognised as such and auth is asked again.
func TestIdleRuleNamesTheNewestQuestion(t *testing.T) {
	w := newAskedAfter(t, herdr.StateIdle)
	for _, a := range [][2]string{{"w7:p1", "site"}, {"w8:p1", "tools"}, {"w9:p1", "api"}} {
		w.addAgent(a[0], a[1], "codex", herdr.StateWorking)
		w.block(a[0], "codex-approval-prompt.screen.txt")
		w.speak(w.lastPushText())
		w.clock.Advance(time.Second)
	}
	for range 20 { // the questions are kept in a map
		if line := w.refused(); !strings.Contains(line, "did not send that to auth: api Codex asked after it") {
			t.Fatalf("refusal = %q, want api named", line)
		}
	}
}

// A part of the idle agent's name is enough when it can only mean that agent.
func TestPartOfTheIdleAgentsName(t *testing.T) {
	for _, tc := range []struct {
		auth, docs, words string
		sent              bool
	}{
		{"cache-worker", "docs-worker", "The cache one.", true},
		{"cache-worker", "docs-worker", "The worker one.", false},     // both have it
		{"printf-worker", "docs", "Yes, run printf.", false},          // docs' question has it
		{"cache-worker", "docs", "Docs, after the cache one.", false}, // docs is named
		{"yes-worker", "docs", "Yes.", false},                         // an answer, not a name
	} {
		t.Run(tc.auth+" "+tc.docs+" "+tc.words, func(t *testing.T) {
			w := newAskedAfter(t, herdr.StateIdle)
			for pane, name := range map[string]string{authPane: tc.auth, docsPane: tc.docs} {
				if err := w.store.SetName(pane, name); err != nil {
					t.Fatal(err)
				}
			}
			err := w.answer(w.auth, tc.words)
			if n := w.keysTo(authPane); (n == 1) != tc.sent {
				t.Fatalf("%q sent auth %d key presses (%v), want sent = %v", tc.words, n, err, tc.sent)
			}
		})
	}
}
