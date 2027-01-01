package web

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The step of a working agent is in /api/state only while it is live; the list
// goes to a paired device. None of it is logged.
func TestAgentPlan(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	if !slices.Contains(h.srv.features(), wsproto.FeatureAgentPlan) {
		t.Error("the app is not told that there are plans")
	}
	trackWorking(t, h, "fake:1", "auth", "working")
	recorded, err := os.ReadFile("../workerlog/testdata/claudeplan/main.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(recorded, []byte("\n"))
	record := filepath.Join(t.TempDir(), "record.jsonl")
	write := func(parts ...[]byte) {
		t.Helper()
		if err := os.WriteFile(record, bytes.Join(parts, nil), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	begun := bytes.Join(lines[:13], nil) // one of three done, the second begun
	write(begun)
	if _, err := h.store.Update("fake:1", func(a *state.Agent) {
		a.Kind, a.SessionSource, a.SessionKind, a.SessionValue = "claude", "herdr:claude", herdr.SessionKindPath, record
	}); err != nil {
		t.Fatal(err)
	}
	dev := h.pairDevice()
	h.asRemote()
	if code, _ := h.do(h.authedRequest("GET", windowPath("fake:1", "plan"), "", nil, nil), nil); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	look := func() (*AgentPlan, AgentPlanFull) {
		t.Helper()
		var st struct{ Agents []AgentView }
		var full AgentPlanFull
		if code, _ := h.do(h.authedRequest("GET", "/api/state", dev.ticket, nil, nil), &st); code != http.StatusOK || len(st.Agents) != 1 {
			t.Fatalf("state = %d %+v", code, st)
		}
		if code, _ := h.do(h.authedRequest("GET", windowPath("fake:1", "plan"), dev.ticket, nil, nil), &full); code != http.StatusOK {
			t.Fatalf("plan = %d", code)
		}
		return st.Agents[0].Plan, full
	}
	steps := func(second string) []AgentPlanStep {
		return []AgentPlanStep{{"Read the webhook code", StepDone}, {"Write the tests for three tries", second}, {"Update the docs", StepOpen}}
	}
	line, full := look()
	if line == nil || *line != (AgentPlan{Step: 2, Total: 3, Text: "Write the tests for three tries"}) || !reflect.DeepEqual(full, AgentPlanFull{State: PlanLive, Steps: steps(StepNow)}) {
		t.Errorf("working: %+v, %+v", line, full)
	}
	set := func(to herdr.State) {
		t.Helper()
		if _, err := h.store.Update("fake:1", func(a *state.Agent) { a.State = to }); err != nil {
			t.Fatal(err)
		}
	}
	set(herdr.StateIdle)
	if line, full = look(); line != nil || !reflect.DeepEqual(full, AgentPlanFull{State: PlanStopped, Steps: steps(StepOpen)}) {
		t.Errorf("stopped: %+v, %+v", line, full)
	}
	set(herdr.StateWorking)
	write(begun, []byte(`{"type":"user","message":{"role":"user","content":"Now something else."}}`+"\n"))
	if line, full = look(); line != nil || full.State != PlanNone || full.Steps == nil || len(full.Steps) != 0 {
		t.Errorf("after the user's message: %+v, %+v", line, full)
	}
	for _, ev := range h.log.Tail(0) {
		if strings.Contains(string(ev.Payload), "webhook") {
			t.Errorf("%s has a step: %s", ev.Type, ev.Payload)
		}
	}
}

// Catches "2 of 3" on a row under Needs you: herdr marked a working agent with
// an error.
func TestAgentPlanFollowsTheGroup(t *testing.T) {
	h, stub := stubHarness(t)
	trackWorking(t, h, "w1:p2", "auth", "working")
	recorded, err := filepath.Abs("../workerlog/testdata/claudeplan/main.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update("w1:p2", func(a *state.Agent) {
		a.Kind, a.SessionSource, a.SessionKind, a.SessionValue = "claude", "herdr:claude", herdr.SessionKindPath, recorded
	}); err != nil {
		t.Fatal(err)
	}
	for _, group := range []attention.Group{attention.GroupWorking, attention.GroupNeedsYou} {
		stub.state = supervisor.AttentionState{Available: true, Agents: map[string]supervisor.AgentAttention{"w1:p2": {Group: group}}}
		var st struct{ Agents []AgentView }
		h.getJSON("/api/state", &st)
		if len(st.Agents) != 1 || (st.Agents[0].Plan != nil) != (group == attention.GroupWorking) {
			t.Errorf("%s: %+v", group, st.Agents)
		}
	}
}

func TestPlanLine(t *testing.T) {
	step := func(state, text string) workerlog.PlanStep { return workerlog.PlanStep{Text: text, State: state} }
	long := strings.Repeat("ä", planText+1)
	for _, c := range []struct {
		name  string
		steps []workerlog.PlanStep
		want  AgentPlan
	}{
		{"none begun", []workerlog.PlanStep{step("open", "a"), step("open", "b")}, AgentPlan{1, 2, "a"}},
		{"between two", []workerlog.PlanStep{step("done", "a"), step("open", "b"), step("open", "c")}, AgentPlan{2, 3, "b"}},
		{"out of order, two at once", []workerlog.PlanStep{step("open", "a"), step("now", "b"), step("done", "c"), step("now", "d")}, AgentPlan{2, 4, "b"}},
		{"long", []workerlog.PlanStep{step("now", long)}, AgentPlan{1, 1, long[:2*(planText-1)] + "…"}},
	} {
		if got := *planLine(c.steps); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
