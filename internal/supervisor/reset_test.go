package supervisor

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// The voice phrase asks a confirming question and sends nothing yet.
func TestResetPhraseAsksForConfirmation(t *testing.T) {
	h := newHarness(t)
	res := h.say("start over")
	if res.Spoken != `Start a new conversation? Say "yes, start over" to confirm.` {
		t.Fatalf("result = %+v", res)
	}
	if got := h.log.ofType("conversation.reset"); len(got) != 0 {
		t.Fatalf("reset already happened: %v", got)
	}
	if got := h.pusher.allResets(); len(got) != 0 {
		t.Fatalf("voice reset already happened: %v", got)
	}
}

// "yes, start over" within the window performs the reset and the fresh
// session speaks one short line.
func TestResetPhraseThenConfirmResets(t *testing.T) {
	h := newHarness(t)
	h.say("new conversation")
	res := h.say("yes, start over")
	if res.Spoken != "Fresh start. What's next?" {
		t.Fatalf("result = %+v", res)
	}
	got := h.log.ofType("conversation.reset")
	if len(got) != 1 || payload(got[0])["via"] != "voice" {
		t.Fatalf("conversation.reset = %v", got)
	}
	if resets := h.pusher.allResets(); len(resets) != 1 || resets[0] != "voice" {
		t.Fatalf("voice resets = %v", resets)
	}
}

// A plain "yes" never confirms the reset — with no open worker prompt it
// falls through to the orchestrator (or, with none, the roster fallback) like
// any other utterance, and no reset happens.
func TestResetPhrasePlainYesDoesNotConfirm(t *testing.T) {
	h := newHarness(t)
	h.say("start over")
	h.say("yes")
	if got := h.log.ofType("conversation.reset"); len(got) != 0 {
		t.Fatalf("plain yes must not confirm a reset: %v", got)
	}
}

// A plain "yes" while a worker prompt is open keeps answering that
// prompt, not the pending reset confirmation.
func TestResetPhrasePlainYesStillAnswersOpenPrompt(t *testing.T) {
	h := newHarness(t)
	blockedAuth(t, h)
	h.say("start over")
	res := h.say("yes")
	if res.Spoken != "Told auth yes." {
		t.Fatalf("result = %+v, want the prompt answered", res)
	}
	if got := h.sendKeysRequests(); len(got) != 1 {
		t.Fatalf("keys sent = %v, want the prompt's yes keys", got)
	}
	if got := h.log.ofType("conversation.reset"); len(got) != 0 {
		t.Fatalf("must not have reset: %v", got)
	}
}

// The confirmation expires after 20 s.
func TestResetConfirmationExpires(t *testing.T) {
	h := newHarness(t)
	h.say("start over")
	h.clock.Advance(21 * time.Second)
	h.say("yes, start over")
	if got := h.log.ofType("conversation.reset"); len(got) != 0 {
		t.Fatalf("expired confirmation must not reset: %v", got)
	}
	if got := h.log.ofType("supervisor.reset_confirm"); len(got) == 0 {
		t.Fatal("expected supervisor.reset_confirm to be logged")
	}
}

// Only a real user input can confirm: a to_supervisor relay with
// nothing fresh behind it (the voice model's own initiative) neither
// asks nor confirms.
func TestResetPhraseNeedsShepherdInput(t *testing.T) {
	h := newHarness(t)
	res := h.relay("start over") // relayed with no hear() behind it
	if !noFreshWords(res) {
		t.Fatalf("result = %+v, want the voice-initiative silent result", res)
	}
	if got := h.log.ofType("supervisor.reset_confirm"); len(got) != 0 {
		t.Fatalf("must not have asked: %v", got)
	}
}

// ResetConversation (the API path) resets with no orchestrator attached: it
// still drops the voice session's memory, logs conversation.reset and
// moves conversation_started_at.
func TestResetConversationAPIPathNoBrain(t *testing.T) {
	h := newHarness(t)
	before := h.sup.ConversationStartedAt()
	h.clock.Advance(5 * time.Minute)

	id, at, err := h.sup.ResetConversation(context.Background(), "app")
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("expected a reset id")
	}
	if !at.Equal(h.clock.Now()) {
		t.Fatalf("at = %v, want %v", at, h.clock.Now())
	}
	if got := h.sup.ConversationStartedAt(); !got.After(before) {
		t.Fatalf("conversation_started_at = %v, want after %v", got, before)
	}
	if resets := h.pusher.allResets(); len(resets) != 1 || resets[0] != "app" {
		t.Fatalf("voice resets = %v", resets)
	}
	got := h.log.ofType("conversation.reset")
	if len(got) != 1 || payload(got[0])["via"] != "app" || payload(got[0])["reset_id"] != id {
		t.Fatalf("conversation.reset = %v", got)
	}
}

// An utterance heard just before a reset is not relayed by the daemon,
// nor by the voice, into the new conversation: not while the reset is
// still under way, and not by a watch that had already fired (relay.go;
// audit "Reset leftovers").
func TestResetDisarmsTheDaemonRelay(t *testing.T) {
	for _, fired := range []bool{false, true} {
		t.Run(fmt.Sprintf("fired=%t", fired), func(t *testing.T) {
			m := braintest.NewModel()
			h := newBrainHarness(t, m, relayAfter(time.Hour))
			h.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
			h.hear("what's auth doing")
			h.sup.mu.Lock()
			timer, gen := h.sup.relay.timer, h.sup.relay.gen
			h.sup.mu.Unlock()
			if fired && !timer.Stop() {
				t.Fatal("the watch was not armed")
			}
			var during voice.ToolResult
			h.pusher.onReset = func() {
				if fired {
					h.sup.relayUnanswered(gen) // it was waiting for s.mu
				} else {
					h.fireRelay()
				}
				during = h.relay("what's auth doing")
			}

			if _, _, err := h.sup.ResetConversation(context.Background(), "app"); err != nil {
				t.Fatal(err)
			}
			if n := h.log.count("supervisor.relay_by_daemon"); n != 0 {
				t.Errorf("relay_by_daemon = %d around a reset, want 0", n)
			}
			if !noFreshWords(during) {
				t.Errorf("the voice's relay during the reset = %+v", during)
			}
		})
	}
}

// A relay that claimed the words just before the reset, and had not yet
// started its turn, starts none.
func TestResetDropsAClaimedRelay(t *testing.T) {
	m := braintest.NewModel(braintest.Step{Text: braintest.Reply("should not run", "")})
	h := newBrainHarness(t, m, relayAfter(time.Hour))
	h.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
	h.hear("what's auth doing")
	h.log.on = func(typ string) {
		if typ != "supervisor.relay_by_daemon" {
			return
		}
		if _, _, err := h.sup.ResetConversation(context.Background(), "app"); err != nil {
			t.Error(err)
		}
	}
	h.fireRelay()

	if n := len(m.Calls()); n != 0 {
		t.Errorf("model calls = %d after the reset, want 0", n)
	}
	if pushes, _ := utterancePushes(h); len(pushes) != 0 {
		t.Errorf("pushed into the new conversation: %v", pushes)
	}
}

// Words said after a reset are a new input, even when the one before it
// was still open: claimed or not, the old words stay behind.
func TestResetClosesTheOpenInput(t *testing.T) {
	for _, claimed := range []bool{false, true} {
		t.Run(fmt.Sprintf("claimed=%t", claimed), func(t *testing.T) {
			m := braintest.NewModel()
			h := newBrainHarness(t, m, relayAfter(time.Hour))
			h.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirIn, Text: "what's auth doing"})
			if claimed {
				h.relay("what's auth doing")
			}
			if _, _, err := h.sup.ResetConversation(context.Background(), "app"); err != nil {
				t.Fatal(err)
			}
			h.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirIn, Text: "start the tests"})
			h.fireRelay()

			got := h.log.ofType("supervisor.relay_by_daemon")
			if len(got) != 1 || payload(got[0])["text"] != "start the tests" {
				t.Errorf("relay_by_daemon = %v, want only the new words", got)
			}
		})
	}
}

// A typed turn a reset drops, before it started or while it ran, says
// nothing to the fresh voice session.
func TestResetDropsATypedTurnSilently(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprintf("running=%t", running), func(t *testing.T) {
			release := make(chan struct{})
			defer close(release)
			m := braintest.NewModel(braintest.Step{Block: release, Text: braintest.Reply("should not run", "")})
			h := newBrainHarness(t, m)
			reset := func() {
				if _, _, err := h.sup.ResetConversation(context.Background(), "app"); err != nil {
					t.Error(err)
				}
			}
			if !running {
				h.log.on = func(typ string) {
					if typ == "supervisor.relay" {
						reset()
					}
				}
			}
			h.sup.ShepherdInput(InputTyped, "what's auth doing")
			done := make(chan TypedReply)
			go func() {
				reply, err := h.sup.TypedTurn(context.Background())
				if err != nil {
					t.Error(err)
				}
				done <- reply
			}()
			if running {
				waitFor(t, func() bool { return len(m.Calls()) == 1 }, "the turn to start")
				reset()
			}

			if reply := <-done; reply.Text != "" {
				t.Errorf("reply = %q, want none", reply.Text)
			}
			if pushes, _ := utterancePushes(h); len(pushes) != 0 {
				t.Errorf("pushed into the new conversation: %v", pushes)
			}
		})
	}
}

// The reset is counted before the running turn is cut off, so a claim
// that begins its turn just then is dropped too.
func TestResetCountsBeforeItAbandons(t *testing.T) {
	h := newBrainHarness(t, braintest.NewModel())
	var late *inflightUtterance
	h.sup.utterance = &inflightUtterance{cancel: func() {
		_, late = h.sup.beginUtterance(context.Background(), "old words", "", "", 0)
	}}
	if _, _, err := h.sup.ResetConversation(context.Background(), "app"); err != nil {
		t.Fatal(err)
	}
	if late == nil || !h.sup.utteranceDropped(late) {
		t.Errorf("a turn begun while the old one was cut off = %+v, want dropped", late)
	}
}

// A failed turn from before a reset is not retried after it.
func TestResetForgetsTheFailedTurn(t *testing.T) {
	m := braintest.NewModel(braintest.Step{Err: braintest.ErrBoom}, braintest.Step{Text: braintest.Reply("should not run", "")})
	h := newBrainHarness(t, m)
	h.say("what's auth doing")
	if _, _, err := h.sup.ResetConversation(context.Background(), "app"); err != nil {
		t.Fatal(err)
	}
	if res := h.relay("what's auth doing"); !noFreshWords(res) || len(m.Calls()) != 1 {
		t.Errorf("relay after the reset = %+v, model calls = %d, want no retry", res, len(m.Calls()))
	}
}

// A user turn still detached from its tool call (awaitReply, past
// Config.ReplyWait) when "New conversation" happens must not deliver its
// reply as a push into the fresh conversation — it is marked dropped
// exactly like a stop would (audit "Reset leftovers").
func TestResetDropsADetachedUtteranceReply(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	m := braintest.NewModel(braintest.Step{Block: release, Text: braintest.Reply("The tests are green.", "")})
	h := newBrainHarness(t, m, replyWait(20*time.Millisecond))
	h.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)

	assertPending(t, h.say("how is auth doing"))
	waitFor(t, func() bool {
		h.sup.mu.Lock()
		defer h.sup.mu.Unlock()
		return h.sup.utterance != nil && h.sup.utterance.detached
	}, "the reply to detach")

	if _, _, err := h.sup.ResetConversation(context.Background(), "voice"); err != nil {
		t.Fatal(err)
	}
	h.sup.replies.Wait()

	if pushes, _ := utterancePushes(h); len(pushes) != 0 {
		t.Errorf("a reset-dropped reply was pushed: %v", pushes)
	}
	if n := h.log.count("brain.reply_delivered") + h.log.count("brain.reply_stale"); n != 0 {
		t.Errorf("%d reply events for a reset-dropped turn, want none", n)
	}
	h.sup.mu.Lock()
	defer h.sup.mu.Unlock()
	if h.sup.utterance != nil {
		t.Error("the slot outlived the reset")
	}
}

// No user input recorded before a reset may authorise a
// to_supervisor call in the fresh conversation: the voice relaying an
// old, unclaimed input's words on its own initiative after the reset
// gets nothing, exactly as it would with no input behind it at all
// (audit "Reset leftovers": the relay counters are bumped past every
// pre-reset input).
func TestResetPreventsPreResetInputFromAuthorising(t *testing.T) {
	h := newHarness(t)
	h.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
	h.hear("tell auth to run the tests") // recorded, never claimed by a relay

	if _, _, err := h.sup.ResetConversation(context.Background(), "app"); err != nil {
		t.Fatal(err)
	}

	res := h.relay("tell auth to run the tests") // relayed with no hear() behind it
	if !noFreshWords(res) {
		t.Fatalf("result = %+v, want the voice-initiative silent result", res)
	}
	if h.log.count("supervisor.voice_initiative_ignored") != 1 {
		t.Errorf("voice_initiative_ignored = %d, want 1", h.log.count("supervisor.voice_initiative_ignored"))
	}
}

// A orchestrator's ResetConversation runs Brain.Reset and reports its id.
func TestResetConversationWithBrainUsesBrainID(t *testing.T) {
	h := newBrainHarness(t, braintest.NewModel())
	h.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
	id, _, err := h.sup.ResetConversation(context.Background(), "debug")
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("expected a reset id")
	}
	if got := h.sup.Brain().TranscriptPath(); got == "" || !strings.Contains(got, id) {
		t.Fatalf("transcript path %s does not name reset id %s", got, id)
	}
}
