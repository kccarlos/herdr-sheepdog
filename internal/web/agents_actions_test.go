package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// agentActions returns the payloads of the web.agent_action events.
func agentActionEvents(t *testing.T, h *harness) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, ev := range h.log.Tail(0) {
		if ev.Type != "web.agent_action" {
			continue
		}
		var pl map[string]any
		if err := json.Unmarshal(ev.Payload, &pl); err != nil {
			t.Fatal(err)
		}
		pl["pane"] = ev.PaneID
		out = append(out, pl)
	}
	return out
}

// The user's own actions: rename and stop a tracked agent, refusals in
// plain words with their status, metadata-only logging, a line for the
// orchestrator, and the feature in bot-ready.
func TestAgentActions(t *testing.T) {
	h := newHarness(t, harnessOpts{brain: true})
	trackWorking(t, h, "w1:p2", "auth", "• Working (3s • esc to interrupt)")

	var renamed struct {
		OK     bool   `json:"ok"`
		Spoken string `json:"spoken"`
	}
	if code, body := h.postJSON(windowPath("w1:p2", "rename"), map[string]any{"name": "login fix"}, &renamed); code != http.StatusOK || !renamed.OK || !strings.Contains(renamed.Spoken, "login fix") {
		t.Fatalf("rename = %d %s %+v", code, body, renamed)
	}
	if code, _ := h.postJSON(windowPath("w1:p2", "rename"), map[string]any{"name": " "}, nil); code != http.StatusBadRequest {
		t.Errorf("empty name = %d, want 400", code)
	}
	if code, _ := h.postJSON(windowPath("w9:p9", "close"), map[string]any{}, nil); code != http.StatusNotFound {
		t.Errorf("close of an untracked pane = %d, want 404", code)
	}
	// Mock herdr cannot start agents: a plain refusal, not a crash.
	secret := "a prompt that must not be logged"
	if code, body := h.postJSON("/api/agents", map[string]any{"kind": "claude", "dir": "bench", "text": secret}, nil); code < 400 || !strings.Contains(body, "cannot start agents") {
		t.Errorf("new agent on mock herdr = %d %s", code, body)
	}
	if code, _ := h.postJSON("/api/agents", map[string]any{"kind": "claude"}, nil); code != http.StatusBadRequest {
		t.Errorf("new agent without dir = %d, want 400", code)
	}

	ev := agentActionEvents(t, h)
	actions := []string{}
	for _, e := range ev {
		actions = append(actions, e["action"].(string))
	}
	if !slices.Equal(actions, []string{"rename", "rename", "close", "new"}) {
		t.Errorf("web.agent_action actions = %v", actions)
	}
	if ev[3]["text_len"] != float64(len(secret)) {
		t.Errorf("new agent event = %v", ev[3])
	}
	for _, e := range h.log.Tail(0) {
		if strings.Contains(string(e.Payload), secret) {
			t.Errorf("%s logged the prompt: %s", e.Type, e.Payload)
		}
	}
	if lines := brainLines(h); !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "renamed an agent from the phone") }) {
		t.Errorf("orchestrator lines = %q", lines)
	}

	if !slices.Contains(h.srv.features(), "agent-actions") {
		t.Errorf("features %v lack agent-actions", h.srv.features())
	}
}

// Catches: POST /api/agents dropping "model" or "effort" on the way to the supervisor.
func TestNewAgentPassesTheModel(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	agents := &fakeAgents{}
	h.srv.deps.Supervisor = agents
	if code, body := h.postJSON("/api/agents", map[string]any{"kind": "claude", "dir": "bench", "model": " opus ", "effort": " high "}, nil); code != http.StatusOK || agents.got.Model != "opus" || agents.got.Effort != "high" {
		t.Errorf("new agent = %d %s, model %q, effort %q", code, body, agents.got.Model, agents.got.Effort)
	}
}

func (f *fakeAgents) EndedAgents(shells bool) []supervisor.EndedAgent {
	if !shells {
		return nil
	}
	return []supervisor.EndedAgent{{ID: "a-1", Kind: "claude", Name: "Login fix"}}
}

func (f *fakeAgents) UserReopen(_ context.Context, id string, shells bool) (supervisor.NewAgentResult, error) {
	f.reopened = append(f.reopened, fmt.Sprintf("%s %v", id, shells))
	if f.refuse != nil {
		return supervisor.NewAgentResult{}, f.refuse
	}
	return supervisor.NewAgentResult{PaneID: "w1:p1", Spoken: "Claude is ready."}, nil
}

func (f *fakeAgents) EarlierAgents(context.Context) ([]supervisor.EndedAgent, error) {
	return []supervisor.EndedAgent{{ID: "a-2", Kind: "codex", Name: "Mend the moon"}}, nil
}

// Catches: what people said before open to a stranger, its text in the log, and a demo that offers it.
func TestEarlier(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.Supervisor = &fakeAgents{Supervisor: h.sup}
	for mode, want := range map[string]bool{"mock": false, "socket": true} {
		h.srv.deps.HerdrMode = mode
		if got := slices.Contains(h.srv.features(), wsproto.FeatureAgentEarlier); got != want {
			t.Errorf("herdr %s: offered %v", mode, got)
		}
	}
	ticket := h.pairDevice().ticket
	h.asRemote()
	if code, _ := h.do(h.authedRequest("GET", "/api/agents/earlier", "", nil, nil), nil); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	var body struct {
		Earlier []supervisor.EndedAgent `json:"earlier_agents"`
	}
	code, _ := h.do(h.authedRequest("GET", "/api/agents/earlier", ticket, nil, nil), &body)
	if code != http.StatusOK || len(body.Earlier) != 1 || body.Earlier[0].Name != "Mend the moon" {
		t.Errorf("earlier = %d %+v", code, body)
	}
	for _, e := range h.log.Tail(0) {
		if strings.Contains(string(e.Payload), "moon") {
			t.Errorf("%s logged what was said: %s", e.Type, e.Payload)
		}
	}
}

// Catches: the route open without a device, a repeat that opens a second
// agent, the shell's switch left out, and a refusal without its reason.
func TestReopen(t *testing.T) {
	h := newHarness(t, harnessOpts{term: &TermDeps{Shells: carrierShells{}, Check: func(context.Context) error { return nil }}})
	agents := &fakeAgents{Supervisor: h.sup}
	h.srv.deps.Supervisor = agents
	if !slices.Contains(h.srv.features(), wsproto.FeatureAgentReopen) {
		t.Error("the app is not told")
	}
	ticket := h.pairDevice().ticket
	h.asRemote()
	reopen := func(ticket, key string) (int, map[string]any) {
		t.Helper()
		req := h.authedRequest("POST", "/api/agents/reopen", ticket, nil, map[string]string{"id": "a-1"})
		req.Header.Set(idemHeader, key)
		var body map[string]any
		code, _ := h.do(req, &body)
		return code, body
	}
	if code, _ := reopen("", "k0"); code != http.StatusUnauthorized || len(agents.reopened) != 0 {
		t.Errorf("without a device = %d, %v", code, agents.reopened)
	}
	h.srv.shellOn.Store(true)
	for range 2 {
		if code, body := reopen(ticket, "k1"); code != http.StatusOK || body["pane_id"] != "w1:p1" {
			t.Errorf("reopen = %d %v", code, body)
		}
	}
	h.srv.shellOn.Store(false)
	agents.refuse = &supervisor.ReasonError{Reason: supervisor.ReasonRunning, Err: errors.New("Login fix is open already")}
	if code, body := reopen(ticket, "k2"); code != http.StatusConflict || body["reason"] != "running" {
		t.Errorf("open already = %d %v", code, body)
	}
	agents.refuse = supervisor.ErrNoSuchEnded
	if code, _ := reopen(ticket, "k3"); code != http.StatusNotFound {
		t.Errorf("not in the list = %d", code)
	}
	if want := []string{"a-1 true", "a-1 false", "a-1 false"}; !slices.Equal(agents.reopened, want) {
		t.Errorf("asked the supervisor %q, want %q", agents.reopened, want)
	}
	for on, want := range map[bool]int{true: 1, false: 0} {
		h.srv.shellOn.Store(on)
		var st struct {
			Ended []supervisor.EndedAgent `json:"ended_agents"`
		}
		if code, _ := h.do(h.authedRequest("GET", "/api/state", ticket, nil, nil), &st); code != http.StatusOK || len(st.Ended) != want {
			t.Errorf("shell %v: state = %d %v", on, code, st.Ended)
		}
	}
}
