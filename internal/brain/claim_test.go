package brain_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"google.golang.org/genai"

	. "github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
)

func claimReply(spoken string, actedOn ...string) string {
	b, _ := json.Marshal(Reply{Spoken: spoken, SaysActedOn: actedOn})
	return string(b)
}

// The private daemon's log of 2026-12-23: gemini-helium answered 504, the
// backup said it had told all eight workers and had called no tool. The user
// must hear that nothing went out, and the next turn must read that too.
func TestBackupClaimsWorkItDidNotDo(t *testing.T) {
	eight := []string{"site", "lines", "motion", "data", "phone", "speed", "tests", "docs"}
	text, _ := json.Marshal(claimReply("I've told all eight workers to put your runs from this year on one page.", eight...))
	b, host, log := geminiOnly(t, &fakeGemini{busy: highDemand, answers: []string{`{"text":` + string(text) + `}`}})
	for _, a := range eight {
		host.SetAgent(AgentInfo{PaneID: "m:" + a, Alias: a, Kind: "claude", State: "idle"})
	}
	rep, err := b.Turn(context.Background(), Request{Kind: KindUtterance, Question: "Tell everyone: all my runs on one page. Each of you take your part."})
	if err != nil {
		t.Fatal(err)
	}
	want := "Nothing went to site, lines, motion, data, phone, speed, tests, docs just now. Please say it again if it should."
	if rep.Spoken != want || !rep.NeedsUser || rep.Acted {
		t.Errorf("reply = %+v", rep)
	}
	if log.count("brain.failover") != 1 || log.count("brain.claim_unbacked") != 1 {
		t.Errorf("failover %d, claim_unbacked %d", log.count("brain.failover"), log.count("brain.claim_unbacked"))
	}
	msgs := b.Transcript().Messages()
	if last := msgs[len(msgs)-1].Content; !strings.Contains(last, want) || strings.Contains(last, "I've told") {
		t.Errorf("the next turn would read %q", last)
	}
}

// unsureHost cannot confirm its sends to docs.
type unsureHost struct{ *braintest.Host }

func (h unsureHost) Prompt(ctx context.Context, pane, text string) (string, error) {
	if pane == "w6:p1" {
		Unconfirmed(ctx)
	}
	return h.Host.Prompt(ctx, pane, text)
}

// What the user hears about actions follows from what the turn did, whatever
// the model. The host has auth, docs and web.
func TestClaimsFollowWhatTheTurnDid(t *testing.T) {
	const nothing, deny = " Nothing new is confirmed as sent just now.", "Nothing went to docs just now. Please say it again if it should."
	send := func(a string) *genai.FunctionCall {
		return braintest.FC(ToolPrompt, map[string]any{"agent": a, "text": "run the tests"})
	}
	for _, tc := range []struct {
		name   string
		calls  []*genai.FunctionCall
		spoken string
		claims []string
		want   string
		tweak  func(*harness, *Request)
	}{
		{"true claim", []*genai.FunctionCall{send("auth")}, "I told auth.", []string{"auth"}, "I told auth.", nil},
		{"lists no work", nil, "Docs is idle.", nil, "Docs is idle.", nil},
		{"nothing done", nil, "I told docs.", []string{"docs"}, deny, nil},
		{"partly done", []*genai.FunctionCall{send("auth")}, "I told both.", []string{"auth", "web"}, "I told both. Only auth is confirmed just now.", nil},
		{"unknown name", []*genai.FunctionCall{send("auth")}, "I told both.", []string{"auth", "ghost"}, "I told both. Only auth is confirmed just now.", nil},
		{"in Chinese", []*genai.FunctionCall{send("auth")}, "都通知了。", []string{"auth", "web"}, "都通知了。 刚才只有 auth 得到确认。",
			func(_ *harness, r *Request) {
				r.Facts = func() EventFacts { return EventFacts{Language: LanguageChinese} }
			}},
		{"started an agent", []*genai.FunctionCall{braintest.FC(ToolPrompt, map[string]any{"new_agent_dir": "/w/docs", "text": "go"})},
			"I started docs.", []string{"docs"}, "I started docs.", nil},
		{"closed an agent", []*genai.FunctionCall{braintest.FC(ToolInterrupt, map[string]any{"agent": "docs", "close": true})},
			"I closed docs.", []string{"docs"}, "I closed docs.", nil},
		{"only a promise", []*genai.FunctionCall{braintest.FC(ToolPromise, map[string]any{"agent": "docs", "text": "say when done", "event": "done"})},
			"I told docs.", []string{"docs"}, "I told docs. Nothing was sent just now.", nil},
		{"the send failed", []*genai.FunctionCall{send("docs")}, "I could not reach docs, it shows a menu.", []string{"docs"},
			"I could not reach docs, it shows a menu." + nothing, func(h *harness, _ *Request) { h.host.PromptErr = errors.New("menu") }},
		{"unconfirmed", []*genai.FunctionCall{send("docs")}, "I told docs.", []string{"docs"}, "I told docs." + nothing,
			func(h *harness, _ *Request) { h.brain.SetHost(unsureHost{h.host}) }},
		{"one confirmed, one not", []*genai.FunctionCall{send("auth"), send("docs")}, "I told both.", []string{"auth", "docs"}, "I told both. Only auth is confirmed just now.",
			func(h *harness, _ *Request) { h.brain.SetHost(unsureHost{h.host}) }},
		{"two confirmed", []*genai.FunctionCall{send("auth"), send("docs")}, "I told all three.", []string{"auth", "docs", "web"}, "I told all three. Only auth and docs are confirmed just now.", nil},
		{"spoken names", []*genai.FunctionCall{send("auth")}, "I told both.", []string{"auth", "web"}, "I told both. Only Auth Codex is confirmed just now.",
			func(h *harness, _ *Request) {
				h.host.SetAgent(AgentInfo{PaneID: "w5:p1", Alias: "auth", Spoken: "Auth Codex", Kind: "codex", State: "idle"})
			}},
		{"spoken name, replaced", nil, "I told web.", []string{"web"}, "Nothing went to README Claude just now. Please say it again if it should.",
			func(h *harness, _ *Request) {
				h.host.SetAgent(AgentInfo{PaneID: "w7:p1", Alias: "web", Spoken: "README Claude", Kind: "claude", State: "idle"})
			}},
		{"an event reports earlier work", nil, "Docs did what I told it.", []string{"docs"}, "Docs did what I told it.",
			func(_ *harness, r *Request) { r.Kind, r.Trigger = KindAnnounce, TriggerEvent }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := braintest.NewModel()
			if tc.calls != nil {
				m.Add(braintest.Step{Calls: tc.calls})
			}
			m.Add(braintest.Step{Text: claimReply(tc.spoken, tc.claims...)})
			h := newHarness(t, m, nil)
			h.host.SetAgent(AgentInfo{PaneID: "w7:p1", Alias: "web", Kind: "claude", State: "idle"})
			req := Request{Kind: KindUtterance, Question: "go"}
			if tc.tweak != nil {
				tc.tweak(h, &req)
			}
			rep, err := h.brain.Turn(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Spoken != tc.want {
				t.Errorf("heard %q, want %q", rep.Spoken, tc.want)
			}
		})
	}
}

// closingHost forgets a closed agent, as the daemon does.
type closingHost struct {
	*braintest.Host
	closed bool
}

func (h *closingHost) CloseAgent(ctx context.Context, req CloseRequest) (string, error) {
	h.closed = true
	return h.Host.CloseAgent(ctx, req)
}

func (h *closingHost) Resolve(name string) (AgentInfo, bool) {
	if h.closed && name == "docs-claude" {
		name = "docs-claude-2" // the only alias left that starts so
	}
	return h.Host.Resolve(name)
}

// Once docs-claude is closed its name resolves to docs-claude-2, which is
// another agent: it lends neither its spoken name nor its lack of a send.
func TestClaimAboutAClosedAgentIsNotAboutItsNamesake(t *testing.T) {
	m := braintest.NewModel(
		braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(ToolInterrupt, map[string]any{"agent": "docs-claude", "close": true})}},
		braintest.Step{Text: claimReply("I closed docs-claude.", "docs-claude")},
		braintest.Step{Text: claimReply("I closed docs-claude.", "docs-claude")},
		braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(ToolInterrupt, map[string]any{"agent": "docs-claude", "close": true})}},
		braintest.Step{Text: claimReply("I closed both.", "docs-claude", "auth")},
	)
	h := newHarness(t, m, nil)
	h.host.SetAgent(AgentInfo{PaneID: "w8:p1", Alias: "docs-claude", Spoken: "Docs Claude", Kind: "claude", State: "idle"})
	h.host.SetAgent(AgentInfo{PaneID: "w9:p1", Alias: "docs-claude-2", Spoken: "Second Docs Claude", Kind: "claude", State: "idle"})
	host := &closingHost{Host: h.host}
	h.brain.SetHost(host)
	for i, want := range []string{
		"I closed docs-claude.",
		"I closed docs-claude. Nothing was sent just now.",
		"I closed both. Only docs-claude is confirmed just now.",
	} {
		if i == 2 {
			host.closed = false // a new agent took the name
		}
		rep, err := h.ask("close docs-claude", "")
		if err != nil {
			t.Fatal(err)
		}
		if rep.Spoken != want {
			t.Errorf("turn %d: heard %q, want %q", i+1, rep.Spoken, want)
		}
	}
}

// An answer about work of an earlier turn stands word for word, with one true
// sentence after it, which is as true when the reply is a false claim. After
// a new conversation nothing speaks for the claim any more.
func TestClaimAboutAnEarlierTurnStands(t *testing.T) {
	const told = "I told auth to run the tests."
	m := braintest.NewModel(
		braintest.Step{Calls: []*genai.FunctionCall{braintest.FC(ToolPrompt, map[string]any{"agent": "auth", "text": "run the tests"})}},
		braintest.Step{Text: claimReply(told, "auth")},
		braintest.Step{Text: claimReply(told, "auth")},
		braintest.Step{Text: claimReply(told, "Auth Codex")}, // by its spoken name
		braintest.Step{Text: claimReply(told, "auth")},
	)
	h := newHarness(t, m, nil)
	h.host.SetAgent(AgentInfo{PaneID: "w5:p1", Alias: "auth", Spoken: "Auth Codex", Kind: "codex", State: "idle"})
	hear := func(want string) {
		t.Helper()
		rep, err := h.ask("what did you tell auth?", "")
		if err != nil {
			t.Fatal(err)
		}
		if rep.Spoken != want {
			t.Errorf("heard %q, want %q", rep.Spoken, want)
		}
	}
	hear(told)
	hear(told + " Nothing was sent just now.")
	hear(told + " Nothing was sent just now.")
	if _, err := h.brain.Reset(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
	hear("Nothing went to Auth Codex just now. Please say it again if it should.")
}

type claimEarlierHost struct {
	*braintest.Host
	settled []string
}

func (h *claimEarlierHost) Unanswered() []UnansweredInfo { return nil }
func (h *claimEarlierHost) AnsweredEarlier(ids []string) { h.settled = append(h.settled, ids...) }

// A replaced reply keeps its question and options and settles no earlier one:
// the words that answered it were not said.
func TestReplacedClaimKeepsTheOpenQuestions(t *testing.T) {
	text, _ := json.Marshal(Reply{Spoken: "I told docs.", Ask: "Shall web go too?", Options: []string{"Yes", "No"}, AnswersEarlier: []string{"utt-7"}, SaysActedOn: []string{"docs"}})
	h := newHarness(t, braintest.NewModel(braintest.Step{Text: string(text)}), nil)
	host := &claimEarlierHost{Host: h.host}
	h.brain.SetHost(host)
	rep, err := h.ask("tell docs", "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Ask != "Shall web go too?" || len(rep.Options) != 2 || strings.Contains(rep.Spoken, "I told") {
		t.Errorf("reply = %+v", rep)
	}
	if len(host.settled) != 0 {
		t.Errorf("settled %v", host.settled)
	}
}

// Without these two places in the prompt no model fills in acted_on, and the
// check is off with every other test green.
func TestPromptAsksForActedOn(t *testing.T) {
	rules, err := os.ReadFile("../../prompts/svp/RULES.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"acted_on": []}`, "`acted_on` lists every agent `spoken` says you"} {
		if !strings.Contains(string(rules), want) {
			t.Errorf("RULES.md lacks %q", want)
		}
	}
}
