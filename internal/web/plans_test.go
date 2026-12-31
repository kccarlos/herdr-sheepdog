package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

func planDraft(folder, title string) plans.Draft {
	return plans.Draft{Connection: "c1", Source: "claude.ai", Folder: folder, Title: title, Text: "Do " + title, DoneWhen: []string{title + " is done", "tests pass"}}
}

// trapFactory fails the test when a waiting plan reaches the factory.
type trapFactory struct {
	*factory.Engine
	t      *testing.T
	checks int
}

func (f *trapFactory) trap(way string) error {
	f.t.Errorf("a waiting plan called %s", way)
	return fmt.Errorf("trap")
}
func (f *trapFactory) Start(string, string, int) error                  { return f.trap("Start") }
func (f *trapFactory) StartSet(string, string, map[string]string) error { return f.trap("StartSet") }
func (f *trapFactory) StartSetWarnings(string, string, map[string]string) ([]onboard.Result, error) {
	return nil, f.trap("StartSetWarnings")
}
func (f *trapFactory) StartPlan(string, string, string, bool) (string, error) {
	return "", f.trap("StartPlan")
}
func (f *trapFactory) SayByID(context.Context, string, string, string) (factory.ProjectHead, error) {
	return factory.ProjectHead{}, f.trap("SayByID")
}
func (f *trapFactory) CheckStart(string, map[string]string) ([]onboard.Result, error) {
	f.checks++
	return nil, nil
}

// TestWaitingPlanGoesNowhere: a plan that is proposed, listed, read, checked,
// refused and declined, with a turn, a worker's question and a notification in
// between, uses none of the four ways in, and its words are in no event, model
// call, voice push or notification.
func TestWaitingPlanGoesNowhere(t *testing.T) {
	const canary = "zanzibarquokka"
	trap := &trapFactory{Engine: factory.New(factory.Paths{DataDir: t.TempDir()}, nil), t: t}
	notes := &recPush{}
	h := newHarness(t, harnessOpts{voice: true, brain: true, factory: trap, notifier: notes})
	store, err := plans.Open(t.TempDir(), trap.PlanBlocked)
	if err != nil {
		t.Fatal(err)
	}
	h.srv.deps.Factory, h.srv.deps.Plans = trap, store
	p, err := store.Propose(planDraft("/code/notes-app", canary))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Propose(planDraft("/code/notes-app", strings.Repeat(canary, 9))); err == nil || strings.Contains(err.Error(), canary) {
		t.Errorf("refusal = %v, want one without the plan's words", err)
	}
	path := "/api/plans/" + p.ID
	var list struct{ Plans []planView }
	var card planView
	if h.getJSON("/api/plans", &list) != 200 || len(list.Plans) != 1 || list.Plans[0].Text != "" || h.getJSON(path, &card) != 200 || !strings.Contains(card.Text, canary) || card.Fingerprint != p.Fingerprint() {
		t.Fatalf("list = %+v, card = %+v", list, card)
	}
	if trap.checks != 0 {
		t.Error("the start checks ran before the person opened the card")
	}
	var advice plans.Advice
	if code, body := h.postJSON(path+"/check", nil, &advice); code != 200 || advice.Recommend != plans.AsFactory || trap.checks != 1 {
		t.Errorf("check = %d %s, %d checks", code, body, trap.checks)
	}
	for _, action := range []string{"/start", "/decline"} {
		if code, body := h.postJSON(path+action, plans.Choice{Fingerprint: card.Fingerprint, As: plans.AsFactory}, nil); code != 403 || !strings.Contains(body, "proof_required") {
			t.Errorf("%s from this computer = %d %s, want 403 proof_required", action, code, body)
		}
	}
	h.postJSON("/api/inject/blocked", map[string]any{"pane_id": "fake:1", "alias": "auth", "screen": codexScreen(t)}, nil)
	h.brain.Quiesce()
	if code, body := h.postJSON("/api/turn", map[string]any{"text": "what is new"}, nil); code != 200 {
		t.Fatalf("turn = %d %s", code, body)
	}
	if _, err := store.Decline(p.ID); err != nil {
		t.Error(err)
	}
	h.brain.Quiesce()
	notes.mu.Lock()
	defer notes.mu.Unlock()
	for sink, v := range map[string]any{"events": h.log.Tail(0), "model calls": h.model.Calls(), "voice": h.session.pushed(), "notifications": notes.notified} {
		b, err := json.Marshal(v)
		if err != nil || len(b) < 10 || strings.Contains(string(b), canary) {
			t.Errorf("%s: %d bytes, %v, has the plan's words: %v", sink, len(b), err, strings.Contains(string(b), canary))
		}
	}
	for _, typ := range h.types() {
		if strings.HasPrefix(typ, "supervisor.spawn") { // UserNewAgent and spawn.go log every start and refusal
			t.Errorf("a waiting plan tried to start an agent: %s", typ)
		}
	}
}

type fakeAgents struct {
	Supervisor
	AgentActions
	got supervisor.NewAgentRequest
	// reopened are UserReopen's calls, refuse its answer.
	reopened []string
	refuse   error
}

func (f *fakeAgents) UserNewAgent(_ context.Context, req supervisor.NewAgentRequest) (supervisor.NewAgentResult, error) {
	f.got = req
	return supervisor.NewAgentResult{PaneID: "w1:p1"}, nil
}

// TestPlanStartNeedsAPairedDevice: the network and this computer are refused, a
// paired device starts the words it was shown, and a running project is kept.
func TestPlanStartNeedsAPairedDevice(t *testing.T) {
	f, _, repo := setupWebFactory(t)
	repo, _ = filepath.EvalSymlinks(repo)
	agents := &fakeAgents{}
	f.srv.deps.Supervisor = agents
	store, err := plans.Open(f.dir, f.eng.PlanBlocked)
	if err != nil {
		t.Fatal(err)
	}
	f.srv.deps.Plans = store
	first, _ := store.Propose(planDraft(repo, "one"))
	second, _ := store.Propose(planDraft(repo, "two"))
	dev, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	start := func(p plans.Plan, as, print, ticket string, want int, has string) {
		t.Helper()
		kind := map[string]string{plans.AsAgent: "claude"}[as]
		w := f.doLoopback(http.MethodPost, "/api/plans/"+p.ID+"/start", plans.Choice{Fingerprint: print, As: as, Kind: kind}, ticket)
		if w.Code != want || !strings.Contains(w.Body.String(), has) {
			t.Fatalf("start = %d %s, want %d %s", w.Code, w.Body.String(), want, has)
		}
	}
	if w := f.doRemote(http.MethodPost, "/api/plans/"+first.ID+"/start", plans.Choice{}, ""); w.Code != 401 {
		t.Fatalf("start from the network = %d, want 401", w.Code)
	}
	start(first, plans.AsFactory, first.Fingerprint(), "", 403, "proof_required")
	start(first, plans.AsFactory, second.Fingerprint(), ticket, 409, "plan_changed")
	if n := len(f.eng.Projects()); n != 0 {
		t.Fatalf("%d projects before Start", n)
	}
	start(first, plans.AsFactory, first.Fingerprint(), ticket, 200, `"state": "started"`)
	start(second, plans.AsFactory, second.Fingerprint(), ticket, 409, "project_running")
	if ps := f.eng.Projects(); len(ps) != 1 || ps[0].Goal != first.Title {
		t.Fatalf("projects = %+v, want the first plan's title as the goal", ps)
	}
	if w := f.doLoopback(http.MethodPost, "/api/plans/"+second.ID+"/check", nil, ticket); !strings.Contains(w.Body.String(), "already has a project") {
		t.Fatalf("check with a running project = %s", w.Body.String())
	}
	start(second, plans.AsAgent, second.Fingerprint(), ticket, 200, "w1:p1")
	if agents.got.Text != second.Goal() || agents.got.Dir != repo || agents.got.Kind != "claude" {
		t.Fatalf("agent = %+v", agents.got)
	}
	var logged []string
	for _, ev := range f.log.Tail(0) {
		if ev.Type == "web.plan" {
			b, _ := json.Marshal(ev.Payload)
			logged = append(logged, string(b))
		}
	}
	want := fmt.Sprintf(`{"action":"start","as":"factory","device_id":%q,"plan":%q}`, dev, first.ID)
	if len(logged) != 4 || logged[1] != want { // exactly these fields: none for the plan's words
		t.Errorf("web.plan events = %v, want 4 with %s second", logged, want)
	}
}

// TestPlanStartAfterACutOffStart: the person is told to look, and only a press that
// says they did starts the plan; a paired device can also decline.
func TestPlanStartAfterACutOffStart(t *testing.T) {
	f := newBrowserEnrolFixture(t, nil)
	f.srv.deps.Supervisor = &fakeAgents{}
	free := func(string) error { return nil }
	store, err := plans.Open(f.dir, free)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := store.Propose(planDraft("/code/a", "one"))
	other, _ := store.Propose(planDraft("/code/b", "two"))
	c := plans.Choice{Fingerprint: p.Fingerprint(), As: plans.AsAgent, Kind: "claude"}
	_, _ = store.Start(p.ID, c, func(plans.Plan) (plans.Result, error) {
		f.srv.deps.Plans, err = plans.Open(f.dir, free) // what a daemon that died here finds
		return plans.Result{}, err
	})
	_, ticket := f.enrollAndSignInApp("Test Phone", DeviceIOS)
	post := func(id, action string, want int, has string) {
		t.Helper()
		if w := f.doLoopback(http.MethodPost, "/api/plans/"+id+"/"+action, c, ticket); w.Code != want || !strings.Contains(w.Body.String(), has) {
			t.Fatalf("%s = %d %s, want %d %s", action, w.Code, w.Body.String(), want, has)
		}
	}
	post(p.ID, "start", 409, "start_unclear")
	c.Again = true
	post(p.ID, "start", 200, "w1:p1")
	post(other.ID, "decline", 200, "declined")
}
