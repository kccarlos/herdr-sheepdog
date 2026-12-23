package supervisor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// boardFake is fakeFactory with the project rows the orchestrator sees.
type boardFake struct{ *fakeFactory }

func (boardFake) ProjectHeads() []factory.ProjectHead {
	return []factory.ProjectHead{
		{ID: "demo", Name: "demo", Folder: "/work/demo", Goal: "ship", State: "running"},
		{ID: "recipes", Name: "recipes", Folder: "/work/recipes", Goal: "cook", State: "running"},
	}
}
func (boardFake) Graph(string) (factory.GraphView, error) { return factory.GraphView{}, nil }
func (boardFake) ProjectLogPath(string) string            { return "" }
func (boardFake) LogLines(string, int, string, bool) ([]factory.LogEntry, error) {
	return nil, nil
}

type spokenRig struct {
	*harness
	eng *fakeFactory
	m   *braintest.Model
}

func spokenAsk(id, task, kind string) flow.Ask {
	return flow.Ask{ID: id, Project: "demo", Task: task, Kind: kind, Gated: true, Question: "Start with this plan " + id + "?", Options: []string{"Start", "Change the plan"}, Recommend: "Start", At: t0}
}

func keysCall(project, key string) *genai.FunctionCall {
	return braintest.FC(brain.ToolSendKeys, map[string]any{"agent": "the " + project + " factory", "keys": []any{key}})
}

func newSpokenRig(t *testing.T, asks ...flow.Ask) *spokenRig {
	t.Helper()
	r := &spokenRig{eng: newDemoFactory(), m: braintest.NewModel()}
	r.harness = newBrainHarness(t, r.m, func(c *Config) { c.Factory, c.bareAnswers = boardFake{r.eng}, false })
	for _, a := range asks {
		r.eng.openAsk(a)
	}
	r.sup.syncFactoryAsks()
	return r
}

// readOut is the voice reading the question out.
func (r *spokenRig) readOut(t *testing.T, ids ...string) {
	t.Helper()
	for _, id := range ids {
		p, _ := waitFactoryPush(t, r.harness, factoryAskPrefix+id)
		deliverFactoryPush(r.harness, factoryAskPrefix+id, p.Text)
	}
}

func (r *spokenRig) script(fc *genai.FunctionCall) {
	r.m.Add(braintest.Step{Calls: []*genai.FunctionCall{fc}}, braintest.Step{Text: braintest.Reply("Done.", "")})
}

// An OK in the user's own words answers the open question with the option the
// orchestrator read in them, and the record says what was heard.
func TestSpokenWordsAnswerAFactoryQuestion(t *testing.T) {
	for _, tc := range []struct {
		name, words, key, want string
		asks                   []flow.Ask
	}{
		{"english", "yeah, go ahead", "1", "Start", []flow.Ask{spokenAsk("a1", "", flow.KindGate)}},
		{"chinese", "可以", "1", "Start", []flow.Ask{spokenAsk("a1", "", flow.KindGate)}},
		{"other option", "not like this, I want something else in it", "2", "Change the plan", []flow.Ask{spokenAsk("a1", "", flow.KindGate)}},
		{"named of two", "for T1, yeah, go ahead", "1", "Start", []flow.Ask{spokenAsk("a1", "T1", flow.KindGate), spokenAsk("a2", "T2", flow.KindGate)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newSpokenRig(t, tc.asks...)
			for _, a := range tc.asks {
				r.readOut(t, a.ID)
			}
			r.script(keysCall("demo", tc.key))
			r.say(tc.words)
			if got := r.eng.askByID("a1"); got.Answer != tc.want {
				t.Fatalf("answer = %q (%s), want %q; refused: %v", got.Answer, got.Status, tc.want, r.log.ofType("brain.rail_blocked"))
			}
			if got := r.eng.askByID("a2"); got.Status == flow.AskStatusAnswered {
				t.Fatalf("the other question was answered too: %+v", got)
			}
			if text := r.m.Calls()[0].Text(); !strings.Contains(text, `1 "Start" -> keys [1]`) {
				t.Errorf("the orchestrator was not shown the options:\n%s", text)
			}
			done := r.log.ofType("pending.confirmed")
			if len(done) != 1 {
				t.Fatalf("pending.confirmed = %+v", done)
			}
			if pl := payload(done[0]); pl["heard"] != tc.words || pl["via"] != factory.ProofInputVoice {
				t.Errorf("record = %+v", pl)
			}
			if !slices.ContainsFunc(r.sup.brain.Transcript().Messages(), func(m brain.Message) bool {
				return m.Kind == brain.KindToolResult && strings.Contains(m.Content, tc.want)
			}) {
				t.Error("the orchestrator was not told which option was taken, so the user cannot hear it")
			}
		})
	}
}

// The host checks the option itself: the orchestrator's own check of the keys
// reads a roster that may be older than the answer.
func TestSpokenAnswerTakesOnlyAnOption(t *testing.T) {
	r := newSpokenRig(t, spokenAsk("a1", "", flow.KindGate))
	r.readOut(t, "a1")
	r.hear("yeah, go ahead")
	in := r.sup.inputs[len(r.sup.inputs)-1]
	ctx := context.WithValue(context.Background(), utteranceKey{}, &inflightUtterance{text: in.text, start: in.at, ins: []*shepherdInput{in}})
	for _, keys := range [][]string{{"3"}, {"1", "2"}, {"enter"}, nil} {
		if res, err := (brainHost{r.sup}).AnswerPrompt(ctx, factoryPanePrefix+"demo", keys); !errors.Is(err, brain.ErrNotPermitted) || r.eng.askByID("a1").Status != flow.AskStatusOpen {
			t.Errorf("keys %v: %q, %v", keys, res, err)
		}
	}
	if _, err := (brainHost{r.sup}).AnswerPrompt(ctx, factoryPanePrefix+"demo", []string{"2"}); err != nil || r.eng.askByID("a1").Answer != "Change the plan" {
		t.Errorf("a real option: %v, %+v", err, r.eng.askByID("a1"))
	}
}

// Whatever the orchestrator reads in the words, these limits are code. Each
// case tries to answer and names the limit that must stop it.
func TestSpokenAnswerLimits(t *testing.T) {
	gate := spokenAsk("a1", "", flow.KindGate)
	const words, notNow, unread, unnamed = "yeah, go ahead", "newest words, said by live voice", "had not been read out", "more than one question is open"
	type limit struct {
		name, why string
		asks      []flow.Ask
		do        func(t *testing.T, r *spokenRig)
	}
	say := func(ids ...string) func(*testing.T, *spokenRig) {
		return func(t *testing.T, r *spokenRig) {
			r.readOut(t, ids...)
			r.script(keysCall("demo", "1"))
			r.say(words)
		}
	}
	limits := []limit{
		{"typed", notNow, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.script(keysCall("demo", "1"))
			r.sup.ShepherdInput(InputTyped, words)
			r.relay(words)
		}},
		{"no live voice", notNow, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.script(keysCall("demo", "1"))
			r.hear(words)
			r.sup.SetVoiceConnected(false)
			r.relay(words)
		}},
		{"maybe an echo", notNow, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirOut, Text: "Yeah, go ahead, or change it?", Final: true})
			r.script(keysCall("demo", "1"))
			r.say(words)
		}},
		{"newer words", notNow, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.m.Add(braintest.Step{Fn: func(braintest.Call) (*genai.GenerateContentResponse, error) {
				r.hear("hmm, one moment")
				return &genai.GenerateContentResponse{Candidates: []*genai.Candidate{{Content: &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{{FunctionCall: keysCall("demo", "1")}}}}}}, nil
			}}, braintest.Step{Text: braintest.Reply("Okay.", "")})
			r.say(words)
		}},
		{"never read out", unread, []flow.Ask{gate}, say()},
		{"begun before it was read out", unread, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			p, _ := waitFactoryPush(t, r.harness, factoryAskPrefix+"a1")
			r.hear(words)
			r.sup.OnVoiceEvent(voice.EventPush{Text: p.Text, Urgency: voice.UrgencyIdle, PendingID: factoryAskPrefix + "a1"})
			r.script(keysCall("demo", "1"))
			r.relay(words)
		}},
		{"words too old", "authorise_window_s", []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.hear(words)
			r.clock.Advance(r.sup.cfg.AuthoriseWindow + time.Second)
			r.script(keysCall("demo", "1"))
			r.relay(words)
		}},
		{"two open, none named", unnamed, []flow.Ask{spokenAsk("a1", "T1", flow.KindGate), spokenAsk("a2", "T2", flow.KindGate)}, say("a1", "a2")},
		{"the other one closed meanwhile", unnamed, []flow.Ask{gate, spokenAsk("a2", "T2", flow.KindGate)}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1", "a2")
			r.hear(words)
			r.eng.closeAsk("a2")
			r.sup.syncFactoryAsks()
			r.script(keysCall("demo", "1"))
			r.relay(words)
		}},
		{"an agent asked too", unnamed, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
			r.block("w5:p1", "codex-approval-prompt.screen.txt")
			p, _ := r.pending()
			r.sup.OnVoiceEvent(voice.EventPush{Text: p.SpokenSummary, Urgency: voice.UrgencyIdle, PendingID: p.ID})
			say("a1")(t, r)
		}},
		{"another project", "not about this project", []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.script(keysCall("recipes", "1"))
			r.say(words)
		}},
		{"not an option", "option set", []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.script(keysCall("demo", "3"))
			r.say(words)
		}},
		{"a no", "a no cannot", []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.script(keysCall("demo", "1"))
			r.say("no, please leave it")
		}},
	}
	for _, kind := range []string{flow.KindRelease, flow.KindPaidKey, flow.KindDelete, flow.KindInstall, flow.KindReset, flow.KindOverride, flow.KindRule} {
		limits = append(limits, limit{kind, "a " + kind + ` question is answered only with the words of one of its options; ask the user to say "start" or "change the plan"`, []flow.Ask{spokenAsk("a1", "", kind)}, say("a1")})
	}
	for _, tc := range limits {
		t.Run(tc.name, func(t *testing.T) {
			r := newSpokenRig(t, tc.asks...)
			tc.do(t, r)
			for _, a := range tc.asks {
				if got := r.eng.askByID(a.ID); got.Status == flow.AskStatusAnswered {
					t.Errorf("%s was answered %q", a.ID, got.Answer)
				}
			}
			if n := len(r.eng.mintedProofs()); n != 0 {
				t.Errorf("minted %d proofs", n)
			}
			blocked := r.log.ofType("brain.rail_blocked")
			if len(blocked) != 1 {
				t.Fatalf("rail_blocked = %+v, want one", blocked)
			}
			if why, _ := payload(blocked[0])["reason"].(string); !strings.Contains(why, tc.why) {
				t.Errorf("refused because %q, want %q", why, tc.why)
			}
		})
	}
}
