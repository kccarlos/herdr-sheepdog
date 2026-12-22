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
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr/herdrtest"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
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
}

func (f viewFake) status() (mcp.Status, string) {
	v := &assistantView{identity.Computer{ID: "id", Name: "Studio Mac"}, []string{"/people/CANARY-account"}, redact.New("CANARY-secret").String,
		func() []state.Agent { return f.rows },
		func() []state.PendingAction { return f.questions },
		func(context.Context) (herdr.Snapshot, error) { return f.snap, f.snapErr },
		func() []factory.ProjectHead { return f.heads },
		func(open bool) []flow.Ask {
			if !open {
				return append(f.asks, flow.Ask{Project: "shop"}) // an answered one too
			}
			return f.asks
		}}
	st, _ := v.Status(context.Background(), mcp.Local)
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

// Without herdr's spaces the agents are still listed, each in its own folder.
func TestAssistantStatusWithoutSpaces(t *testing.T) {
	f := viewFake{rows: []state.Agent{{PaneID: "p1", Kind: "codex", AliasAuto: true, State: "idle", Cwd: "/CANARY/notes-app"}}, snapErr: errors.New("CANARY")}
	if st, body := f.status(); strings.Contains(body, "CANARY") || len(st.Agents) != 1 || st.Agents[0].Name != "notes-app, Codex, 1" {
		t.Errorf("status = %s", body)
	}
}

// The running daemon connects the redactor, both names of the home folder, herdr's spaces and the route.
func TestAssistantStatusIsWired(t *testing.T) {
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
	if err == nil {
		err = a.Listen()
	}
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = a.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	body := ""
	waitFor(t, 5*time.Second, func() bool {
		req, _ := http.NewRequest("POST", a.URL()+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"status"}}`))
		req.Header = http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"}}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		body = string(b)
		return resp.StatusCode != http.StatusOK || strings.Contains(body, "Claude Code, 1") && strings.Contains(body, "Codex, 1")
	}, "both agents are listed")
	for _, want := range []string{"home folder, Claude Code, 1", "home folder, Codex, 1", "notes-[REDACTED]"} {
		if !strings.Contains(body, want) || strings.Contains(body, "CANARY") {
			t.Fatalf("want %q and no CANARY in %s", want, body)
		}
	}
}
