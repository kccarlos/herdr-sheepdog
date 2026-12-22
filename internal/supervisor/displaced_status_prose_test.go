package supervisor

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// The user heard auth's question. Docs then blocks on "git push origin main"
// and its announcement is still queued when a status reply about docs is
// delivered. A sentence that only talks about git push did not tell the user
// that docs is waiting for a yes, so the yes they give next (to auth) must not
// reach docs. bareAnswers is off, as in a daemon with an orchestrator: every
// answer goes through the orchestrator's send_keys and its rail.
func statusReplyThenYes(t *testing.T, reply, words, agent string, wait time.Duration) (*harness, voice.ToolResult) {
	t.Helper()
	m := braintest.NewModel()
	h := newBrainHarness(t, m, func(c *Config) { c.bareAnswers = false })
	h.addAgent(authPane, "auth", "codex", herdr.StateWorking)
	h.addAgent(docsPane, "docs", "codex", herdr.StateWorking)
	h.block(authPane, "codex-approval-prompt.screen.txt")
	ap, _ := h.pending()
	m.Add(braintest.Step{Text: braintest.Reply(ap.SpokenSummary+" Should it go ahead?", "")})
	h.say("What is waiting?")
	h.sup.mu.Lock()
	heard := h.sup.toldOpenLocked(ap)
	h.sup.mu.Unlock()
	if !heard {
		t.Fatal("setup: auth's question was not told")
	}
	h.clock.Advance(2 * time.Second)

	h.srv.SetScreen(docsPane, gitPushPromptScreen)
	h.transition(docsPane, herdr.StateWorking, herdr.StateBlocked)
	if p, ok := h.pending(); !ok || p.PaneID != docsPane {
		t.Fatalf("pending = %+v, want docs", p)
	}

	if reply != "" {
		m.Add(braintest.Step{Text: braintest.Reply(reply, "")})
		h.say("How is it going?")
	}
	h.clock.Advance(wait)
	m.Add(braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(brain.ToolSendKeys, map[string]any{"agent": agent, "keys": []any{"y"}})}})
	m.Add(braintest.Step{Text: braintest.Reply("Done.", "")})
	return h, h.say(words)
}

func TestStatusProseDoesNotTellAnUnheardPrompt(t *testing.T) {
	for _, reply := range []string{
		"", // no reply about docs at all: refused before the fix too
		"Docs needs more tests for git push.",
		"Docs should finish the git push notes today.",
		"Docs may need another hour on the git push guide.",
		"Docs wants more time for the git push section.",
	} {
		t.Run(reply, func(t *testing.T) {
			h, _ := statusReplyThenYes(t, reply, "Yes, approve it.", "docs", time.Second)
			if n := h.keysTo(docsPane); n != 0 {
				t.Fatalf("the user's yes approved docs' git push origin main, which they never heard (%d key presses)", n)
			}
			if h.displacedBlocks() != 1 {
				t.Fatalf("rail_blocked = %v", h.log.ofType("brain.rail_blocked"))
			}
			// The refusal asks docs' question; a yes after that goes through.
			// It is true whichever question the user meant.
			if line := h.lastPushText(); !strings.Contains(line, "I could not tell it was for docs. docs asks to run git push") {
				t.Fatalf("refusal = %q", line)
			}
			h.speak(h.lastPushText())
			h.clock.Advance(time.Second)
			h.hear("Yes.")
			p, _ := h.pending()
			if _, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), docsPane, p.YesKeys); err != nil {
				t.Fatalf("yes after the re-ask: %v", err)
			}
			if n := h.keysTo(docsPane); n != 1 {
				t.Fatalf("keys to docs after the re-ask = %d, want 1", n)
			}
		})
	}
}

// A question told only in the orchestrator's own words still protects itself:
// the yes after it may be about it, so it must not reach a question that
// blocked since.
func TestMentionedQuestionStillCountsAgainstAnother(t *testing.T) {
	h := newHarness(t)
	h.addAgent(authPane, "auth", "codex", herdr.StateWorking)
	h.addAgent(docsPane, "docs", "codex", herdr.StateWorking)
	h.srv.SetScreen(authPane, gitPushPromptScreen)
	h.transition(authPane, herdr.StateWorking, herdr.StateBlocked)
	h.sup.toldInReply("Auth wants to git push its branch. Okay?")
	h.clock.Advance(time.Second)
	blockDocs(t, h)
	h.clock.Advance(500 * time.Millisecond)
	h.say("Yes.")
	if n := h.keysTo(docsPane); n != 0 {
		t.Fatalf("a yes to the question the reply mentioned sent docs %d key presses", n)
	}
	if h.displacedBlocks() != 1 {
		t.Fatalf("rail_blocked = %v", h.log.ofType("brain.rail_blocked"))
	}
}

// A mentioned question that is then announced is told; when that line turns
// out unheard it is a mention again, not forgotten.
func TestUnheardAnnouncementLeavesTheMention(t *testing.T) {
	h := toldAuth(t)
	line := blockDocs(t, h)
	h.sup.toldInReply("Docs needs a decision on printf.")
	p, _ := h.pending()
	told := func() bool {
		h.sup.mu.Lock()
		defer h.sup.mu.Unlock()
		return h.sup.toldOpenLocked(p)
	}
	if told() {
		t.Fatal("a mention told docs' question")
	}
	h.sup.OnVoiceEvent(voice.EventPush{Text: line, Urgency: voice.UrgencyInterrupt, PendingID: p.ID})
	if !told() {
		t.Fatal("docs' announcement did not tell its question")
	}
	h.sup.OnVoiceEvent(voice.EventPushUnheard{Push: voice.UnheardPush{Text: line, Reason: voice.UnheardNotVoiced}})
	h.sup.mu.Lock()
	e := h.sup.told.told[keyOf(p)]
	h.sup.mu.Unlock()
	if e == nil || !e.mention {
		t.Fatalf("telling after the unheard line = %+v, want the mention kept", e)
	}
}

const gitPushProse = "Docs needs more tests for git push."

// unheardGitPush is docs blocked on git push, not announced yet, with auth's
// question told.
func unheardGitPush(t *testing.T) (*harness, state.PendingAction) {
	t.Helper()
	h := toldAuth(t)
	h.srv.SetScreen(docsPane, gitPushPromptScreen)
	h.transition(docsPane, herdr.StateWorking, herdr.StateBlocked)
	p, ok := h.pending()
	if !ok || p.PaneID != docsPane {
		t.Fatalf("pending = %+v, want docs", p)
	}
	return h, p
}

// tellingOf is "told", "mention" or "" (neither).
func (h *harness) tellingOf(p state.PendingAction) string {
	h.sup.mu.Lock()
	defer h.sup.mu.Unlock()
	switch e := h.sup.told.told[keyOf(p)]; {
	case h.sup.toldOpenLocked(p):
		return "told"
	case e != nil && e.closedAt.IsZero():
		return "mention"
	}
	return ""
}

// lateReply delivers res as the reply of utterance u1 that outlived its tool
// call, which the voice reports cancelled before the line goes out, and
// returns the line.
func (h *harness) lateReply(t *testing.T, res voice.ToolResult) string {
	t.Helper()
	u := &inflightUtterance{id: "u1", callID: "c1", text: "How is it going?", cancel: func() {}}
	h.sup.mu.Lock()
	u.accepted = h.sup.acceptedSeq
	h.sup.mu.Unlock()
	h.sup.deliverLate(context.Background(), u, utteranceOutcome{ok: true, res: res}, h.clock.Now())
	h.sup.OnVoiceEvent(voice.EventToolResult{Call: voice.ToolCall{ID: "c1"}, Result: voice.ToolResult{UtteranceID: "u1"}, Cancelled: true})
	line := h.lastPushText()
	if !strings.Contains(line, res.Spoken) {
		t.Fatalf("late line = %q, want %q in it", line, res.Spoken)
	}
	h.sup.OnVoiceEvent(voice.EventPush{Text: line, Urgency: voice.UrgencyIdle})
	return line
}

// What a reply tells, inline or late, and what is left of it when the user
// cuts it short.
func TestReplyTellsWhatWasHeardOfIt(t *testing.T) {
	options := []string{"Approve docs' git push origin main", "Hold docs"}
	const apiDocs = "api-docs asks to run git push origin main."
	for _, tc := range []struct {
		name    string
		spoken  string // SUMMARY is the daemon's own sentence for the question
		options []string
		heard   string // "" when it was heard in full
		want    string
	}{
		{"status prose", gitPushProse, nil, "", "mention"},
		{"read out", "SUMMARY", nil, "", "told"},
		{"offered", gitPushProse, options, "", "told"},
		{"read out, spaced and quoted", "Docs asks to  run `git push`, origin main. Okay?", nil, "", "told"},
		{"offered without the whole command", gitPushProse, []string{"Approve docs' git push", "Hold docs"}, "", "mention"},
		{"an option about other work", gitPushProse, []string{"Approve auth", "Ask docs for more tests before git push"}, "", "mention"},
		{"another agent's option, docs named after it", gitPushProse, []string{"Approve auth's git push origin main before docs", "Hold auth"}, "", "mention"},
		{"another agent's option, docs asked to wait", gitPushProse, []string{"Approve auth's git push origin main, ask docs to wait with git push", "Hold auth"}, "", "mention"},
		{"command and agent in two options", gitPushProse, []string{"Approve git push origin main", "Check docs first"}, "", "mention"},
		{"another agent's question", gitPushProse + " " + apiDocs, nil, "", "mention"},
		{"another agent's question in one clause", "Docs waits while " + apiDocs, nil, "", "mention"},
		{"cut after another agent's question", gitPushProse + " " + apiDocs + " SUMMARY", nil, gitPushProse + " " + apiDocs, "mention"},
		{"cut inside the question", "Docs is still on the git push guide. SUMMARY", nil, "Docs is still on the git push guide. Docs asks", "mention"},
		{"cut inside the options", "Docs is still on the git push guide.", options, "Docs is still on the git push guide. Approve", "mention"},
		{"cut before it was read out", gitPushProse + " SUMMARY", nil, gitPushProse, "mention"},
		{"cut after it was read out", gitPushProse + " SUMMARY Should it go ahead?", nil, gitPushProse + " SUMMARY", "told"},
		{"cut before the options", gitPushProse, options, gitPushProse, "mention"},
		{"cut before all of it", gitPushProse + " SUMMARY", nil, "Docs", ""},
		// The transcript of the voice's speech need not match to the letter.
		{"cut after it was read out in other words, after another agent's news", "Auth updated the docstrings. SUMMARY Okay?", nil, "Auth updated the docstrings. Docs wants to run git push, origin main.", "told"},
		{"cut after it was read out in other words", "SUMMARY Should it go ahead?", nil, "Docs wants to run git push, origin main.", "told"},
	} {
		for _, late := range []bool{false, true} {
			name := tc.name + ", inline"
			if late {
				name = tc.name + ", late"
			}
			t.Run(name, func(t *testing.T) {
				h, p := unheardGitPush(t)
				h.addAgent("w7:p1", "api-docs", "codex", herdr.StateWorking)
				if err := h.store.SetName("w7:p1", "api-docs"); err != nil {
					t.Fatal(err)
				}
				res := voice.ToolResult{Spoken: strings.ReplaceAll(tc.spoken, "SUMMARY", p.SpokenSummary), Options: tc.options}
				cut := &voice.TranscriptCut{HeardMs: 900}
				if late {
					cut.Full = h.lateReply(t, res)
				} else {
					cut.Full, cut.UtteranceID = replyText(res), "u1"
					h.sup.toldInReplyFor(cut.Full, optionsText(res), "u1")
				}
				if tc.heard != "" {
					h.sup.OnVoiceEvent(voice.EventInterrupted{})
					h.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirOut, Text: strings.ReplaceAll(tc.heard, "SUMMARY", p.SpokenSummary), Final: true, Cut: cut})
				}
				if got := h.tellingOf(p); got != tc.want {
					t.Fatalf("docs' question = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

// A question that is not open while the user hears about it, and opens
// again, keeps what the replies told of it.
func TestRevivedQuestionKeepsWhatRepliesTold(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply func(h *harness, p state.PendingAction)
		keys  int
	}{
		{"mentioned", func(h *harness, _ state.PendingAction) { h.sup.toldInReply(gitPushProse) }, 0},
		{"read out, then mentioned", func(h *harness, p state.PendingAction) {
			h.sup.toldInReply(p.SpokenSummary)
			h.sup.toldInReply(gitPushProse)
		}, 1},
		{"cut after the mention", func(h *harness, p state.PendingAction) {
			full := gitPushProse + " " + p.SpokenSummary
			h.sup.toldInReplyFor(full, "", "u1")
			h.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirOut, Text: gitPushProse, Final: true, Cut: &voice.TranscriptCut{Full: full, HeardMs: 900, UtteranceID: "u1"}})
		}, 0},
	} {
		for _, reopened := range []bool{false, true} {
			name := tc.name + ", revived by send_keys"
			if reopened {
				name = tc.name + ", open again before the yes"
			}
			t.Run(name, func(t *testing.T) {
				h, p := unheardGitPush(t)
				h.srv.SetScreen(docsPane, "loading")
				h.sup.reconcileReprompts(context.Background())
				if firstQuestionOf(h, docsPane) != "" {
					t.Fatal("setup: docs' question was not dropped")
				}
				h.srv.SetScreen(docsPane, gitPushPromptScreen)
				tc.reply(h, p)
				if reopened {
					h.transition(docsPane, herdr.StateBlocked, herdr.StateIdle)
					h.transition(docsPane, herdr.StateIdle, herdr.StateBlocked)
					if firstQuestionOf(h, docsPane) == "" {
						t.Fatal("setup: docs' question did not open again")
					}
				}
				h.clock.Advance(time.Second)
				h.hear("Yes, approve it.")
				_, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), docsPane, p.YesKeys)
				if n := h.keysTo(docsPane); n != tc.keys {
					t.Fatalf("keys to docs = %d, want %d (%v)", n, tc.keys, err)
				}
			})
		}
	}
}

// Words begun between the mention and the announcement are not an answer to
// the announcement.
func TestYesBegunAfterTheMentionDoesNotAnswerTheAnnouncement(t *testing.T) {
	h, p := unheardGitPush(t)
	line := h.lastPushText()
	h.sup.toldInReply(gitPushProse)
	h.clock.Advance(time.Second)
	h.hear("Yes.")
	h.sup.OnVoiceEvent(voice.EventPush{Text: line, Urgency: voice.UrgencyInterrupt, PendingID: p.ID})
	if got := h.tellingOf(p); got != "told" {
		t.Fatalf("setup: docs' question = %q after its announcement, want told", got)
	}
	_, err := (brainHost{h.sup}).AnswerPrompt(context.Background(), docsPane, p.YesKeys)
	if n := h.keysTo(docsPane); n != 0 || err == nil || !strings.Contains(err.Error(), "was told to them") {
		t.Fatalf("a yes begun before the announcement sent docs %d key presses (%v), want a refusal", n, err)
	}
}

// A daemon restart does not turn a mention into a telling.
func TestMentionStaysAMentionAfterARestart(t *testing.T) {
	h, _ := unheardGitPush(t)
	h.sup.toldInReply(gitPushProse)
	store, err := state.Open(h.store.Path(), state.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sup, err := New(store, h.client, nil, h.pusher, h.log, Config{PendingTTL: 120 * time.Second, Now: h.clock.Now, DataDir: h.dir, inputGrace: -1, relayAfter: -1, bareAnswers: true})
	if err != nil {
		t.Fatal(err)
	}
	defer sup.shutdown()
	sup.reconcileReprompts(context.Background())
	sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirIn, Text: "Yes.", Final: true})
	res, err := sup.Handler()(context.Background(), voice.ToolCall{ID: "c1", Name: ToolToSupervisor, Args: map[string]any{"text": "Yes."}})
	if err != nil {
		t.Fatal(err)
	}
	if n := h.keysTo(docsPane); n != 0 || !strings.Contains(res.Spoken, "did not send that") {
		t.Fatalf("after the restart a yes sent docs %d key presses, reply %+v; want a refusal that asks again", n, res)
	}
}

// What is left of a question that was mentioned: later events about the
// mention or the lost line do not change it, and it is what a restart loads.
func TestMentionOutlivesLateEvents(t *testing.T) {
	cancel := func(h *harness, uttID string) {
		h.sup.OnVoiceEvent(voice.EventToolResult{Result: voice.ToolResult{UtteranceID: uttID}, Cancelled: true})
	}
	announce := func(h *harness, p state.PendingAction) string {
		line := h.lastPushText()
		h.sup.OnVoiceEvent(voice.EventPush{Text: line, Urgency: voice.UrgencyInterrupt, PendingID: p.ID})
		return line
	}
	for _, tc := range []struct {
		name string
		do   func(h *harness, p state.PendingAction)
		want string
	}{
		{"announcement unheard twice", func(h *harness, p state.PendingAction) {
			h.sup.toldInReply(gitPushProse)
			line := announce(h, p)
			for range 2 {
				h.sup.OnVoiceEvent(voice.EventPushUnheard{Push: voice.UnheardPush{Text: line, Reason: voice.UnheardNotVoiced}})
			}
		}, "mention"},
		{"mentioning reply cancelled after the announcement", func(h *harness, p state.PendingAction) {
			h.sup.toldInReplyFor(gitPushProse, "", "u1")
			announce(h, p)
			cancel(h, "u1")
		}, "told"},
		{"reply cut to the mention, then cancelled", func(h *harness, p state.PendingAction) {
			full := gitPushProse + " " + p.SpokenSummary
			h.sup.toldInReplyFor(full, "", "u1")
			h.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirOut, Text: gitPushProse, Final: true, Cut: &voice.TranscriptCut{Full: full, HeardMs: 900, UtteranceID: "u1"}})
			cancel(h, "u1")
		}, "mention"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, p := unheardGitPush(t)
			tc.do(h, p)
			if got := h.tellingOf(p); got != tc.want {
				t.Fatalf("docs' question = %q, want %q", got, tc.want)
			}
			saved := ""
			for _, tp := range h.store.Snapshot().Session.ToldPrompts {
				if tp.PaneID == docsPane {
					saved = "told"
					if tp.Mention {
						saved = "mention"
					}
				}
			}
			if saved != tc.want {
				t.Fatalf("saved as %q, want %q: a restart changes it", saved, tc.want)
			}
		})
	}
}

// Another agent's question, whose name ends in this one's, does not bring a
// muted space's question to the voice.
func TestOtherAgentsQuestionDoesNotPromoteAHeldOne(t *testing.T) {
	w := newMuteWorld(t, nil, Quiet)
	w.addAgent("w7:p1", "api-auth", "codex", herdr.StateWorking)
	if err := w.store.SetName("w7:p1", "api-auth"); err != nil {
		t.Fatal(err)
	}
	w.mute(t)
	w.srv.SetScreen("w5:p1", gitPushPromptScreen)
	w.transition("w5:p1", herdr.StateWorking, herdr.StateBlocked)
	qs := w.store.Questions()
	if len(qs) != 1 || !w.sup.heldQuestion(qs[0].ID) {
		t.Fatalf("setup: question not held: %+v", qs)
	}
	w.sup.toldInReply("Auth needs more tests for git push. api-" + qs[0].SpokenSummary)
	if p, ok := w.pending(); ok || !w.sup.heldQuestion(qs[0].ID) {
		t.Fatalf("the held question became the voice's: %+v", p)
	}
}
