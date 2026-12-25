package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr/herdrtest"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

type viewFake struct {
	rows      []state.Agent
	questions []state.PendingAction
	snap      herdr.Snapshot
	snapErr   error
	heads     []factory.ProjectHead
	asks      []flow.Ask
	inbox     plans.Inbox
	progress  func(project, plan string) (string, []factory.PlanTask, error)
}

func (f viewFake) view() *assistantView {
	return &assistantView{identity.Computer{ID: "id", Name: "Studio Mac"}, []string{"/people/CANARY-account"}, redact.New("CANARY-secret").String,
		func() []state.Agent { return f.rows },
		func() []state.PendingAction { return f.questions },
		func(context.Context) (herdr.Snapshot, error) { return f.snap, f.snapErr },
		func() []factory.ProjectHead { return f.heads },
		func(open bool) []flow.Ask {
			if !open {
				return append(f.asks, flow.Ask{Project: "shop"}) // an answered one too
			}
			return f.asks
		}, f.inbox, f.progress, plans.NewRepos([]string{"/people/CANARY-account/code"}).Folder}
}

func (f viewFake) status() (mcp.Status, string) {
	st, _ := f.view().Status(context.Background(), mcp.Local)
	b, _ := json.Marshal(st)
	return st, string(b)
}

// Everything status returns goes to another company. Every text field of its
// sources that is not allowed out holds a CANARY.
func TestAssistantStatusLeaksNothing(t *testing.T) {
	const c = "CANARY words"
	since := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	row := func(pane string) state.Agent {
		return state.Agent{PaneID: pane, Kind: "claude", State: "working", StateSince: since, Alias: c, AliasAuto: true, Name: c,
			Title: c, Spoken: c, SpokenWas: c, Workspace: "w1", WorkspaceLabel: c, CurrentTask: c, LastTask: c, SessionValue: c,
			LastBlock: &state.Block{Question: c, Answer: c}, LastResult: &state.Result{Spoken: c, Detail: c, StopReason: c},
			Journal: []state.JournalEntry{{LastAssistant: c, Instruction: c, FilesTouched: []string{c}, Error: c}}, Cwd: "/CANARY/notes-app"}
	}
	rows := []state.Agent{row("p1"), row("p2"), row("p3"), row("p4"), row("p5")}
	rows[0].Cwd = ""                                      // not known: its space's folder
	rows[1].State, rows[1].Cwd = "blocked", "/CANARY/api" // not the space's folder
	rows[1].Kind = "codex"                                // its title must stay out too
	rows[2].Alias, rows[2].AliasAuto = "docs", false      // named by the person
	rows[3].Labels, rows[3].AliasAuto, rows[3].State = map[string]string{"sheepdog.project": "shop", "sheepdog.role": "worker"}, false, "blocked"
	rows[4].Kind = "" // a shell
	f := viewFake{
		rows:      rows,
		questions: []state.PendingAction{{PaneID: "p3", Question: c, Command: c, SpokenSummary: c, PayloadText: c, Options: []state.Option{{Label: c}}}},
		snap: herdr.Snapshot{
			Workspaces: []herdr.WorkspaceInfo{
				{WorkspaceID: "w1", Label: c, Worktree: &herdr.WorkspaceWorktree{RepoName: c, RepoRoot: c, CheckoutPath: "/CANARY/notes-app"}},
				{WorkspaceID: "w2", Label: c}, {WorkspaceID: "w3", Label: c}, {WorkspaceID: "w4", Label: c},
			},
			Panes: []herdr.PaneInfo{
				{PaneID: "p1", WorkspaceID: "w1", Label: c, TerminalTitle: c, Cwd: "/CANARY/elsewhere"},
				{PaneID: "p6", WorkspaceID: "w2", Cwd: "/people/CANARY-account/"},
				{PaneID: "p7", WorkspaceID: "w3", Cwd: "/CANARY/x-CANARY-sec" + string(rune(0x200b)) + "ret"}, // a zero-width space splits the secret
				{PaneID: "other/p8", WorkspaceID: "w4", Cwd: "/CANARY/on-another-computer"},
			},
		},
		heads: []factory.ProjectHead{{ID: "blog", Name: c, Folder: "/CANARY/blog", State: "stopped"}, {ID: "shop", Name: c, Folder: "/CANARY/shop", State: "running", Goal: c, Alert: &factory.ProjectAlert{Cause: c, Fix: c}}},
		// A waiting task's WhyWaiting is this question, word for word.
		asks: []flow.Ask{{Project: "shop", Folder: "/CANARY/shop", Kind: flow.KindGate, Gated: true, Question: c, Options: []string{c}, Recommend: c, Task: c, Why: c}},
	}
	st, body := f.status()
	if strings.Contains(body, "CANARY") {
		t.Errorf("status leaks: %s", body)
	}
	got, folder := st.Computer+"\n", map[string]string{}
	for _, p := range st.Places {
		folder[p.ID] = p.Name
		got += fmt.Sprintln("place", p.Name, p.ProjectRunning)
	}
	for _, a := range st.Agents {
		got += fmt.Sprintln("agent", a.Name, "|", folder[a.Place], a.State, a.Since.Equal(since))
	}
	for _, w := range st.Waiting {
		got += fmt.Sprintln("waits", w.Kind, "|", folder[w.Place])
		if !strings.Contains(w.Answer, "Sheepdog shows the person the question") {
			t.Errorf("an assistant would think the person cannot see it: %q", w.Answer)
		}
	}
	if want := `Studio Mac
place blog false
place shop true
place notes-app false
place home folder false
place x-[REDACTED] false
place api false
agent notes-app, Claude Code, 1 | notes-app working true
agent api, Codex, 1 | api blocked true
agent docs | notes-app working true
agent shop, Claude Code, 1 | shop blocked true
waits an agent's question or approval | api
waits an agent's question or approval | notes-app
waits a factory approval | shop
`; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A plan waits in the inbox under the caller's name and nothing more; what comes back
// about it holds no path, no goal and no other connection's plan.
func TestAssistantPlans(t *testing.T) {
	ctx, home := context.Background(), "/people/CANARY-account"
	store, err := plans.Open("", func(folder string) error {
		if folder == home {
			return &factory.Refusal{Code: "project_running", Why: "CANARY-account already has a project. Finish it."}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := viewFake{inbox: store, rows: []state.Agent{
		{PaneID: "p1", Kind: "codex", State: "working", Cwd: "/CANARY/notes-app"}, {PaneID: "p2", Kind: "codex", State: "idle", Cwd: home}, {PaneID: "used again", Kind: "codex", State: "working", Cwd: home, FirstSeen: time.Now().Add(time.Hour)}}}
	f.progress = func(state, id string) (string, []factory.PlanTask, error) {
		if !strings.HasPrefix(id, "pln-") {
			t.Errorf("progress of no plan: %q", id)
		}
		return state, []factory.PlanTask{{Title: "Add CANARY-secret", Stage: "owner_answer", PR: "https://github.com/a/b/pull/7"}, {Title: "Two", Stage: "working"}}, nil
	}
	v := f.view()
	st, _ := v.Status(ctx, mcp.Local)
	propose := func(place, title string) (string, string) {
		p, err := v.ProposePlan(ctx, mcp.Local, mcp.Proposal{Place: place, Title: title, Plan: "Do it", DoneWhen: []string{"done"}, Files: []mcp.File{{Name: "a.zip", Bytes: 3, SHA256: strings.Repeat("0", 64), Note: "n"}}})
		return p.ID, fmt.Sprint(p.State, err)
	}
	for _, c := range [][3]string{{"/CANARY/notes-app", "x", "no such place"}, {st.Places[0].ID, "", "needs a title"}, {st.Places[1].ID, "x", "home folder already has a project. Finish it."}} {
		if _, got := propose(c[0], c[1]); !strings.Contains(got, c[2]) || strings.Contains(got, "CANARY") {
			t.Errorf("propose = %s, want %s", got, c[2])
		}
	}
	for _, c := range [][3]string{{"", "", "not both"}, {st.Places[0].ID, "octocat/x", "not both"}, {"", "https://github.com/octocat/x", "no address, path or branch"}, {"", "octocat/hello", "<nil>"}} {
		p, err := v.ProposePlan(ctx, mcp.Local, mcp.Proposal{Place: c[0], Repo: c[1], Title: "x", Plan: "Do it", DoneWhen: []string{"done"}})
		if !strings.Contains(fmt.Sprint(err), c[2]) || strings.Contains(fmt.Sprint(err), "CANARY") {
			t.Errorf("place %q, repo %q = %v, want %s", c[0], c[1], err, c[2])
		}
		if kept, _ := store.Get(p.ID); err == nil && (kept.Repo != c[1] || kept.Folder != home+"/code/hello") {
			t.Errorf("kept %s in %s", kept.Repo, kept.Folder)
		} else if err == nil {
			_, _ = store.Decline(p.ID)
		}
	}
	read := func(by mcp.Caller, id string) string {
		p, err := v.ReadPlan(ctx, by, id)
		b, _ := json.Marshal(p)
		return string(b) + fmt.Sprint(err)
	}
	for _, c := range []struct {
		end  plans.Result
		want string
	}{
		{want: `{"state":"declined"}`},
		{plans.Result{PaneID: "p1"}, `{"state":"started","agent_state":"working"}`},
		{plans.Result{PaneID: "gone"}, `{"state":"ended"}`},
		{plans.Result{PaneID: "used again"}, `{"state":"ended"}`},
		{plans.Result{Project: "finished"}, `{"state":"done","counts":{"waiting for the person's answer":1,"working":1},"tasks":[{"title":"Add [REDACTED]","step":"waiting for the person's answer","pull_request":"https://github.com/a/b/pull/7"},{"title":"Two","step":"working"}]}`},
	} {
		id, got := propose(st.Places[0].ID, "Dark mode")
		p, err := store.Get(id)
		if err != nil || got != "waiting for you in Sheepdog<nil>" || p.Source != "a program on this computer" || p.Connection != "local" || p.Folder != "/CANARY/notes-app" || !slices.Equal(p.Files, []plans.Listed{{Name: "a.zip", Bytes: 3, SHA256: strings.Repeat("0", 64), Note: "n"}}) || read(mcp.Local, id) != `{"state":"waiting"}<nil>` {
			t.Fatalf("proposed %s, kept %+v, %v", got, p, err)
		}
		if c.end == (plans.Result{}) {
			_, err = store.Decline(id)
		} else {
			_, err = store.Start(id, plans.Choice{Fingerprint: p.Fingerprint(), As: plans.AsFactory}, func(plans.Plan) (plans.Result, error) { return c.end, nil })
		}
		if got := read(mcp.Local, id); err != nil || got != c.want+"<nil>" {
			t.Errorf("read_plan = %s, %v, want %s", got, err, c.want)
		}
		if got := read(mcp.Caller{Connection: "c2"}, id); !strings.Contains(got, "No such plan") {
			t.Errorf("another connection read %s", got)
		}
	}
	for want, p := range map[string]plans.Plan{
		`{"state":"ended"}`:           {State: plans.Expired},
		`{"state":"waiting"}`:         {State: plans.Starting, Result: plans.Result{PaneID: "p1"}}, // cut off
		`{"state":"ended","counts":{`: {State: plans.Started, ID: "pln-1", Result: plans.Result{Project: "stopped"}},
	} {
		v.inbox = onePlan(p)
		if got := read(mcp.Local, "pln-1"); !strings.HasPrefix(got, want) {
			t.Errorf("a plan that is %s %s reads %s, want %s", p.State, p.Project, got, want)
		}
	}
}

// onePlan is an inbox that holds p, in any state.
type onePlan plans.Plan

func (p onePlan) Read(string, string) (plans.Plan, error)   { return plans.Plan(p), nil }
func (onePlan) Propose(plans.Draft) (p plans.Plan, _ error) { return p, nil }

// Without herdr's spaces the agents are still listed, each in its own folder.
func TestAssistantStatusWithoutSpaces(t *testing.T) {
	f := viewFake{rows: []state.Agent{{PaneID: "p1", Kind: "codex", AliasAuto: true, State: "idle", Cwd: "/CANARY/notes-app"}}, snapErr: errors.New("CANARY")}
	if st, body := f.status(); strings.Contains(body, "CANARY") || len(st.Agents) != 1 || st.Agents[0].Name != "notes-app, Codex, 1" {
		t.Errorf("status = %s", body)
	}
}

// The running daemon connects the redactor, both names of the home folder, herdr's spaces and the route.
// A plan proposed there waits on the list the app reads, and touches no agent, no project and no log.
func TestAssistantIsWired(t *testing.T) {
	real, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(t.TempDir(), "CANARY-link")
	if err := os.Symlink(real, home); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	cfg := testConfig(t)
	srv := herdrtest.New(t)
	cfg.DeepSeek.APIKey, cfg.Herdr.Socket = "CANARY-plain-words", srv.Path
	srv.SetAgent(herdr.AgentInfo{PaneID: "w1:p1", WorkspaceID: "w1", Agent: "claude", Status: herdr.StateWorking, Cwd: home})
	srv.SetAgent(herdr.AgentInfo{PaneID: "w2:p1", WorkspaceID: "w2", Agent: "codex", Status: herdr.StateWorking, Cwd: real})
	srv.SetWorkspace(herdr.WorkspaceInfo{WorkspaceID: "w3"})
	srv.SetPane(herdr.PaneInfo{PaneID: "w3:p1", WorkspaceID: "w3", Cwd: "/work/notes-CANARY-plain-words"})
	a, err := Build(cfg, Options{Voice: VoiceOff, Herdr: HerdrSocket, Brain: BrainOff, Drain: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	stop := runApp(t, a)
	defer func() { _ = stop() }()
	ask := func(tool, args string) string {
		req, _ := http.NewRequest("POST", a.URL()+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+args+`}}`))
		req.Header = http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"}}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return strings.ReplaceAll(string(b), "\\", "")
	}
	body := ""
	waitFor(t, 5*time.Second, func() bool {
		body = ask("status", "{}")
		return strings.Contains(body, "Claude Code, 1") && strings.Contains(body, "Codex, 1")
	}, "both agents are listed")
	for _, want := range []string{"home folder, Claude Code, 1", "home folder, Codex, 1", "notes-[REDACTED]"} {
		if !strings.Contains(body, want) || strings.Contains(body, "CANARY") {
			t.Fatalf("want %q and no CANARY in %s", want, body)
		}
	}

	const canary = "zanzibarquokka"
	place := regexp.MustCompile(`(place-[0-9a-f]+)","name":"notes`).FindStringSubmatch(body)
	if len(place) != 2 {
		t.Fatalf("no place in %s", body)
	}
	for range 2 { // the same plan sent again is the same card, and no second event
		body = ask("propose_plan", `{"place":"`+place[1]+`","title":"`+canary+`","plan":"Start now.","done_when":["done"]}`)
	}
	id := regexp.MustCompile("pln-[a-z0-9]+").FindString(body)
	if got := ask("read_plan", `{"id":"`+id+`"}`); id == "" || !strings.Contains(got, `{"state":"waiting"}`) {
		t.Fatalf("proposed %s, read %s", body, got)
	}
	var list struct{ Plans []plans.Plan }
	var hello struct{ Features []string }
	getJSON(t, a.URL()+"/api/plans", &list)
	getJSON(t, a.URL()+"/api/hello", &hello)
	if len(list.Plans) != 1 || list.Plans[0].ID != id || list.Plans[0].Title != canary || !slices.Contains(hello.Features, "plans") {
		t.Errorf("the app sees %+v, features %v", list.Plans, hello.Features)
	}
	for _, r := range srv.Requests() {
		if regexp.MustCompile("create|split|start|prompt|send|close|rename").MatchString(r.Method) {
			t.Errorf("a waiting plan called %s", r.Method)
		}
	}
	log, _ := json.Marshal(a.elog.Tail(0))
	if n := strings.Count(string(log), `"payload":{"action":"propose","plan":"`+id+`"}`); n != 1 { // the app reads the list again on web.plan
		t.Errorf("%d events say that a plan arrived, want 1: %s", n, log)
	}
	if n := len(a.factory.ProjectHeads()); n != 0 || strings.Contains(string(log), canary) {
		t.Errorf("a waiting plan made %d projects, or is in the event log", n)
	}
	// A plans.json that cannot be read turns plans off, and the tool says where to look.
	_ = stop()
	_ = os.WriteFile(filepath.Join(cfg.DataDir, "plans.json"), []byte("[{"), 0o600) // else the read below works
	if a, err = Build(cfg, Options{Voice: VoiceOff, Herdr: HerdrMock, Brain: BrainOff}); err != nil {
		t.Fatal(err)
	}
	stop = runApp(t, a)
	if got := ask("read_plan", `{"id":"`+id+`"}`); !strings.Contains(got, "sheepdog doctor") {
		t.Errorf("read_plan = %s", got)
	}
}
