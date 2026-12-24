package supervisor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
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

// mergeAsk recommends the option a no means.
func mergeAsk() flow.Ask {
	a := spokenAsk("a1", "T1", flow.KindGate)
	a.Question, a.Options, a.Recommend = "Merge T1 now?", []string{"Merge", "Continue without it"}, "Continue without it"
	return a
}

// midTurn is a model step that runs do, then calls fc.
func midTurn(do func(), fc *genai.FunctionCall) braintest.Step {
	return braintest.Step{Fn: func(braintest.Call) (*genai.GenerateContentResponse, error) {
		do()
		return &genai.GenerateContentResponse{Candidates: []*genai.Candidate{{Content: &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{{FunctionCall: fc}}}}}}, nil
	}}
}

func keysCall(project, key string) *genai.FunctionCall {
	return braintest.FC(brain.ToolSendKeys, map[string]any{"agent": "the " + project + " factory", "keys": []any{key}})
}

func newSpokenRig(t *testing.T, asks ...flow.Ask) *spokenRig {
	t.Helper()
	r := &spokenRig{eng: newDemoFactory(), m: braintest.NewModel()}
	r.harness = newBrainHarness(t, r.m, func(c *Config) { c.Factory, c.bareAnswers = boardFake{r.eng}, false })
	if err := r.sup.brain.AddProvider(brain.ProviderDeepSeek, r.m); err != nil {
		t.Fatal(err)
	}
	r.use(t, brain.ProviderDeepSeek, config.DefaultModelFor(brain.ProviderDeepSeek))
	for _, a := range asks {
		r.eng.openAsk(a)
	}
	r.sup.syncFactoryAsks()
	return r
}

// use picks the orchestrator's model; the script answers for each.
func (r *spokenRig) use(t *testing.T, provider, model string) {
	t.Helper()
	if err := r.sup.brain.SetModel(provider, model, "test"); err != nil {
		t.Fatal(err)
	}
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
		{"a no takes the safe option", "no, leave it out", "2", "Continue without it", []flow.Ask{mergeAsk()}},
		{"named of two", "for T1, yeah, go ahead", "1", "Start", []flow.Ask{spokenAsk("a1", "T1", flow.KindGate), spokenAsk("a2", "T2", flow.KindGate)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newSpokenRig(t, tc.asks...)
			for _, a := range tc.asks {
				r.readOut(t, a.ID)
			}
			r.script(keysCall("demo", tc.key))
			res := r.say(tc.words)
			if got := r.eng.askByID("a1"); got.Answer != tc.want {
				t.Fatalf("answer = %q (%s), want %q; refused: %v", got.Answer, got.Status, tc.want, r.log.ofType("brain.rail_blocked"))
			}
			if got := r.eng.askByID("a2"); got.Status == flow.AskStatusAnswered {
				t.Fatalf("the other question was answered too: %+v", got)
			}
			if text := r.m.Calls()[0].Text(); !strings.Contains(text, `1 "`+tc.asks[0].Options[0]+`" -> keys [1]`) {
				t.Errorf("the orchestrator was not shown the options:\n%s", text)
			}
			done := r.log.ofType("pending.confirmed")
			if len(done) != 1 {
				t.Fatalf("pending.confirmed = %+v", done)
			}
			if pl := payload(done[0]); pl["heard"] != tc.words || pl["via"] != factory.ProofInputVoice {
				t.Errorf("record = %+v", pl)
			}
			// The daemon says which option was taken, whatever the orchestrator replies.
			if strings.Count(res.Spoken, tc.want) != 1 || !strings.HasSuffix(res.Spoken, "Done.") {
				t.Errorf("the user hears %q, want the option once, then the reply", res.Spoken)
			}
		})
	}
}

// Gemini's reading of the user's own words answers nothing, also when it stands
// in for another provider, and it is not invited to: it sees neither the
// option's keys nor the tool's words about a factory's question. The option's
// name still answers.
func TestSpokenWordsNeedAnotherModelThanGemini(t *testing.T) {
	const custom, customModel, tuned = "openrouter", "google/Gemini-3.8-flash", "tuned-1"
	deepseek, gemini := config.DefaultModelFor(brain.ProviderDeepSeek), config.DefaultModelFor(brain.ProviderGemini)
	down := braintest.Step{Err: genai.APIError{Code: 504, Status: "DEADLINE_EXCEEDED"}}
	refused := braintest.Step{Err: genai.APIError{Code: 401, Status: "UNAUTHENTICATED"}}
	for _, tc := range []struct {
		name, provider, model string
		before                []braintest.Step // failed calls; then the backup takes over
		by                    string           // the model that answers
		answers               bool
	}{
		{"a tuned gemini", brain.ProviderGemini, tuned, nil, tuned, false},
		{"a tuned gemini on vertex", brain.ProviderVertex, tuned, nil, tuned, false},
		{"gemini on another provider", custom, customModel, nil, customModel, false},
		{"gemini as the backup", brain.ProviderDeepSeek, deepseek, []braintest.Step{down}, gemini, false},
		{"gemini on another provider as the backup", brain.ProviderDeepSeek, deepseek, []braintest.Step{refused, refused}, customModel, false},
		{"a backup for gemini", brain.ProviderGemini, gemini, []braintest.Step{down}, deepseek, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newSpokenRig(t, spokenAsk("a1", "", flow.KindGate))
			for _, id := range []string{custom, tc.provider} {
				if err := r.sup.brain.AddProvider(id, r.m); err != nil {
					t.Fatal(err)
				}
			}
			r.use(t, custom, customModel) // the model a failover to it runs
			r.use(t, brain.ProviderDeepSeek, deepseek)
			r.say("how is it going?") // DeepSeek answered the turn before
			r.use(t, tc.provider, tc.model)
			r.readOut(t, "a1")
			first := len(r.m.Calls())
			r.m.Add(tc.before...)
			r.script(keysCall("demo", "1"))
			r.say("yeah, go ahead")
			calls := r.m.Calls()[first+len(tc.before):]
			call := calls[0]
			if call.Model != tc.by || len(calls) != 2 {
				t.Fatalf("%d calls, the first on %s, want 2 on %s", len(calls), call.Model, tc.by)
			}
			if got := strings.Contains(call.State(), "keys [1]"); got != tc.answers {
				t.Errorf("%s was shown the option's keys: %v", call.Model, got)
			}
			for i, call := range calls { // the step after the tool call too
				for _, d := range call.Config.Tools[0].FunctionDeclarations {
					if got := strings.Contains(d.Description, "factory's question"); d.Name == brain.ToolSendKeys && got != tc.answers {
						t.Errorf("step %d: %s was told send_keys answers a factory's question: %v", i+1, call.Model, got)
					}
				}
			}
			if got := r.eng.askByID("a1").Status == flow.AskStatusAnswered; got != tc.answers {
				t.Fatalf("answered = %v on %s", got, call.Model)
			}
			if tc.answers {
				return
			}
			blocked := r.log.ofType("brain.rail_blocked")
			if len(blocked) != 1 || !strings.Contains(payload(blocked[0])["reason"].(string), `say "start" or "change the plan"`) {
				t.Errorf("rail_blocked = %+v", blocked)
			}
			r.say("Start")
			if got := r.eng.askByID("a1"); got.Answer != "Start" {
				t.Errorf("the option's name did not answer: %+v", got)
			}
		})
	}
}

// The host checks the option itself: the orchestrator's own check of the keys
// reads a roster that may be older than the answer.
func TestSpokenAnswerTakesOnlyAnOption(t *testing.T) {
	r := newSpokenRig(t, spokenAsk("a1", "", flow.KindGate))
	r.say("how is it going?") // a turn, so that DeepSeek is the model answering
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

// The user hears the option taken also when the turn fails after it, or when
// its reply is not spoken because they stopped it or asked for something else.
func TestSpokenAnswerIsAlwaysSaid(t *testing.T) {
	const line = "Answered the demo factory: Start."
	for _, tc := range []struct {
		name string
		last func(r *spokenRig) braintest.Step
		push bool
	}{
		{"the turn fails", func(*spokenRig) braintest.Step { return braintest.Step{Err: errors.New("boom")} }, false},
		{"the reply repeats it", func(*spokenRig) braintest.Step { return braintest.Step{Text: braintest.Reply(line, "")} }, false},
		{"stopped", func(r *spokenRig) braintest.Step {
			return midTurn(r.sup.abandonUtterance, keysCall("demo", "1"))
		}, true},
		{"another request came first", func(r *spokenRig) braintest.Step {
			r.sup.cfg.ReplyWait = time.Minute
			return midTurn(func() {
				r.sup.mu.Lock()
				r.sup.acceptedSeq++
				r.sup.mu.Unlock()
			}, keysCall("demo", "1"))
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newSpokenRig(t, spokenAsk("a1", "", flow.KindGate))
			r.readOut(t, "a1")
			r.m.Add(braintest.Step{Calls: []*genai.FunctionCall{keysCall("demo", "1")}}, tc.last(r))
			res := r.say("yeah, go ahead")
			r.sup.replies.Wait()
			said := strings.Count(res.Spoken, line)
			for _, p := range r.pusher.all() {
				if p.Text == line {
					said++
				}
			}
			if said != 1 || tc.push == strings.Contains(res.Spoken, line) {
				t.Errorf("said %d times; result %q", said, res.Spoken)
			}
		})
	}
}

// A question the user answered no longer stands in the way of the next one,
// but the words that answered it answer nothing else.
func TestSpokenAnswerThenTheNextQuestion(t *testing.T) {
	r := newSpokenRig(t, spokenAsk("a1", "T1", flow.KindGate), spokenAsk("a2", "T2", flow.KindGate))
	r.readOut(t, "a1", "a2")
	r.m.Add(braintest.Step{Calls: []*genai.FunctionCall{keysCall("demo", "1")}}, braintest.Step{Calls: []*genai.FunctionCall{keysCall("demo", "1")}}, braintest.Step{Text: braintest.Reply("Done.", "")})
	r.say("for T1 in the demo factory, yeah, go ahead")
	blocked := r.log.ofType("brain.rail_blocked")
	if a2 := r.eng.askByID("a2"); r.eng.askByID("a1").Answer != "Start" || a2.Status != flow.AskStatusOpen || len(blocked) != 1 || !strings.Contains(payload(blocked[0])["reason"].(string), "already answered") {
		t.Fatalf("one OK answered twice: %+v, blocked %+v", a2, blocked)
	}
	r.clock.Advance(5 * time.Second)
	r.script(keysCall("demo", "1"))
	r.say("yeah, go ahead")
	if a2 := r.eng.askByID("a2"); a2.Answer != "Start" {
		t.Fatalf("the next question was not answered: %+v, blocked %+v", a2, r.log.ofType("brain.rail_blocked"))
	}
}

// Nor does an agent's question they answered.
func TestSpokenAnswerAfterAnAgentsAnswer(t *testing.T) {
	r := newSpokenRig(t, spokenAsk("a1", "", flow.KindGate))
	r.readOut(t, "a1")
	r.addAgent("w5:p1", "auth", "codex", herdr.StateWorking)
	r.block("w5:p1", "codex-approval-prompt.screen.txt")
	p, _ := r.pending()
	deliverFactoryPush(r.harness, p.ID, p.SpokenSummary)
	keys := []any{}
	for _, k := range p.Options[0].Keys {
		keys = append(keys, k)
	}
	r.script(braintest.FC(brain.ToolSendKeys, map[string]any{"agent": "auth", "keys": keys}))
	r.say("yes, auth may run it")
	if sent := r.log.ofType("pending.confirmed"); len(sent) != 1 {
		t.Fatalf("the agent's question was not answered: %+v, blocked %+v", sent, r.log.ofType("brain.rail_blocked"))
	}
	r.clock.Advance(5 * time.Second)
	r.script(keysCall("demo", "1"))
	r.say("yeah, go ahead")
	if a := r.eng.askByID("a1"); a.Answer != "Start" {
		t.Fatalf("the factory's question was not answered: %+v, blocked %+v", a, r.log.ofType("brain.rail_blocked"))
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
		{"maybe an echo", "may be its echo", []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirOut, Text: "Yeah, go ahead, or change it?", Final: true})
			r.script(keysCall("demo", "1"))
			r.say(words)
		}},
		{"newer words", notNow, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.m.Add(midTurn(func() { r.hear("hmm, one moment") }, keysCall("demo", "1")), braintest.Step{Text: braintest.Reply("Okay.", "")})
			r.say(words)
		}},
		{"never read out", unread, []flow.Ask{gate}, say()},
		{"only mentioned", unread, []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			waitFactoryPush(t, r.harness, factoryAskPrefix+"a1")
			r.sup.mu.Lock()
			r.sup.tellLocked(keyOf(r.sup.FactoryQuestions()[0]), "", "", telling{mention: true})
			r.sup.mu.Unlock()
			say()(t, r)
		}},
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
		{"the other one closed meanwhile", "has closed", []flow.Ask{gate, spokenAsk("a2", "T2", flow.KindGate)}, func(t *testing.T, r *spokenRig) {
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
	}
	// A fragment that comes in after the turn took the words, also one that ends in them.
	for _, w := range [][2]string{{"okay", ", and what about the tests? don't start yet"}, {"go ahead", "? no, don't go ahead"}, {"可以", "吗？我觉得不可以"}} {
		limits = append(limits, limit{"went on speaking after " + w[0], w[0] + w[1], []flow.Ask{gate}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a1")
			r.m.Add(midTurn(func() {
				r.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirIn, Text: w[1], Final: true})
			}, keysCall("demo", "1")), braintest.Step{Text: braintest.Reply("Okay.", "")})
			r.sup.OnVoiceEvent(voice.EventTranscript{Dir: voice.DirIn, Text: w[0]})
			r.relay(w[0])
		}})
	}
	// T1 closed just before: only T2's own name says they mean T2.
	for _, w := range []string{words, "for T1 in the demo factory, go ahead", "tell the demo factory to go ahead"} {
		limits = append(limits, limit{"the other one closed just before: " + w, `"Start with this plan a1?" has closed and "Start with this plan a2?" is still open`, []flow.Ask{spokenAsk("a1", "T1", flow.KindGate), spokenAsk("a2", "T2", flow.KindGate)}, func(t *testing.T, r *spokenRig) {
			r.readOut(t, "a2", "a1")
			r.eng.closeAsk("a1")
			r.sup.syncFactoryAsks()
			r.clock.Advance(time.Second)
			r.script(keysCall("demo", "1"))
			r.say(w)
		}})
	}
	drop := spokenAsk("a1", "T3", flow.KindGate)
	drop.AskedBy, drop.Options, drop.Recommend = flow.AskedByN24, []string{flow.N24OptionDrop, flow.N24OptionContinue}, flow.N24OptionDrop
	limits = append(limits, limit{"drop or continue", `say "drop" or "continue"`, []flow.Ask{drop}, say("a1")})
	yes := spokenAsk("a1", "", flow.KindRelease)
	yes.Options, yes.Recommend = []string{"Go ahead", "Not yet"}, "Not yet"
	limits = append(limits, limit{"a label that is a bare yes", `say "option 1" or "not yet"`, []flow.Ask{yes}, say("a1")})
	for _, kind := range []string{flow.KindRelease, flow.KindPaidKey, flow.KindDelete, flow.KindInstall, flow.KindReset, flow.KindOverride, flow.KindRule} {
		limits = append(limits, limit{kind, `this question is answered only with the words of one of its options; ask the user to say "start" or "change the plan"`, []flow.Ask{spokenAsk("a1", "", kind)}, say("a1")})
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
