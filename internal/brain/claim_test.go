package brain_test

import (
	"context"
	"encoding/json"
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
	if log.count("brain.failover") != 1 || log.count("brain.claim_corrected") != 1 {
		t.Errorf("failover %d, claim_corrected %d", log.count("brain.failover"), log.count("brain.claim_corrected"))
	}
	msgs := b.Transcript().Messages()
	if last := msgs[len(msgs)-1].Content; !strings.Contains(last, want) || strings.Contains(last, "I've told") {
		t.Errorf("the next turn would read %q", last)
	}
}

// What the user hears about actions follows from what the turn did, whatever
// the model. The host has auth, docs (which has had work before) and web.
func TestClaimsFollowWhatTheTurnDid(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sent    []string
		spoken  string
		claims  []string
		chinese bool
		want    string
	}{
		{"true claim", []string{"auth"}, "I told auth to run the tests.", []string{"auth"}, false, "I told auth to run the tests."},
		{"everyone, and it was", []string{"auth", "docs", "web"}, "I told everyone.", []string{"auth", "docs", "web"}, false, "I told everyone."},
		{"one agent, not named", []string{"auth"}, "It is on it.", []string{"auth"}, false, "It is on it."},
		{"status", nil, "Auth is running the tests.", nil, false, "Auth is running the tests."},
		{"earlier work", nil, "I told docs to write the readme.", []string{"docs"}, false, "Nothing went to docs just now. Please say it again if it should. The last task on record for docs is: write the readme."},
		{"partly done", []string{"auth"}, "I told both.", []string{"auth", "web"}, false, "That went to auth. Nothing went to web just now. Please say it again if it should."},
		{"partly done, listed honestly", []string{"auth", "web"}, "I told everyone.", []string{"auth", "web"}, false, "I told everyone. That went to auth, web."},
		{"Chinese", []string{"auth"}, "都通知了。", []string{"auth", "web"}, true, "发给了auth。 刚才没有发给web。需要的话请再说一遍。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []*genai.FunctionCall
			for _, a := range tc.sent {
				calls = append(calls, braintest.FC(ToolPrompt, map[string]any{"agent": a, "text": "run the tests"}))
			}
			m := braintest.NewModel()
			if len(calls) > 0 {
				m.Add(braintest.Step{Calls: calls})
			}
			m.Add(braintest.Step{Text: claimReply(tc.spoken, tc.claims...)})
			h := newHarness(t, m, nil)
			h.host.SetAgent(AgentInfo{PaneID: "w6:p1", Alias: "docs", Kind: "claude", State: "idle", LastTask: "write the readme"})
			h.host.SetAgent(AgentInfo{PaneID: "w7:p1", Alias: "web", Kind: "claude", State: "idle"})
			req := Request{Kind: KindUtterance, Question: "go"}
			if tc.chinese {
				req.Facts = func() EventFacts { return EventFacts{Language: LanguageChinese} }
			}
			rep, err := h.brain.Turn(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Spoken != tc.want {
				t.Errorf("heard %q, want %q", rep.Spoken, tc.want)
			}
			if len(h.host.Prompts) != len(tc.sent) {
				t.Errorf("prompts = %v", h.host.Prompts)
			}
		})
	}
}
