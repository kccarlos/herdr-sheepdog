package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

type viewFake struct {
	rows      []state.Agent
	questions []state.PendingAction
	spaces    []supervisor.Space
	spacesErr error
	heads     []factory.ProjectHead
	asks      []flow.Ask
}

func (f viewFake) status() (mcp.Status, string) {
	v := &assistantView{identity.Computer{ID: "id", Name: "Studio Mac"}, "/people/CANARY-account", redact.New("CANARY-secret").String,
		func() []state.Agent { return f.rows },
		func() []state.PendingAction { return f.questions },
		func(context.Context) (supervisor.SpacesView, error) {
			return supervisor.SpacesView{Spaces: f.spaces}, f.spacesErr
		},
		func() []factory.ProjectHead { return f.heads },
		func(bool) []flow.Ask { return f.asks }}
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
			Title: c, Spoken: c, SpokenWas: c, Workspace: c, WorkspaceLabel: c, CurrentTask: c, LastTask: c, SessionValue: c,
			LastBlock: &state.Block{Question: c, Answer: c}, LastResult: &state.Result{Spoken: c, Detail: c, StopReason: c},
			Journal: []state.JournalEntry{{LastAssistant: c, Instruction: c, FilesTouched: []string{c}, Error: c}}, Cwd: "/CANARY/" + pane}
	}
	rows := []state.Agent{row("p1"), row("p2"), row("p3"), row("p4"), row("p5")}
	rows[1].State = "blocked"
	rows[2].Alias, rows[2].AliasAuto = "docs", false // named by the person
	rows[3].Labels, rows[3].AliasAuto, rows[3].State = map[string]string{"sheepdog.project": "shop", "sheepdog.role": "worker"}, false, "blocked"
	rows[4].Kind = "" // a shell
	f := viewFake{
		rows:      rows,
		questions: []state.PendingAction{{PaneID: "p2", Question: c, Command: c, SpokenSummary: c, PayloadText: c, Options: []state.Option{{Label: c}}}},
		spaces: []supervisor.Space{
			{ID: c, Name: c, Path: "/CANARY/notes-app", Repo: c, Branch: c, Shells: []string{c}, Commands: []supervisor.WrapUp{{Name: c, Command: c}},
				Agents: []supervisor.SpaceAgent{{PaneID: "p1", Title: c}, {PaneID: "p2"}, {PaneID: "p3"}}},
			{ID: c, Name: c, Path: "/people/CANARY-account"},
			{ID: c, Name: c, Path: "/CANARY/x-CANARY-sec" + string(rune(0x200b)) + "ret"}, // a zero-width space splits the secret
		},
		heads: []factory.ProjectHead{{ID: "shop", Name: c, Folder: "/CANARY/shop", State: "running", Goal: c, Alert: &factory.ProjectAlert{Cause: c, Fix: c}}},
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
place shop true
place notes-app false
place home folder false
place x-[REDACTED] false
agent notes-app, Claude Code, 1 | notes-app working true
agent notes-app, Claude Code, 2 | notes-app blocked true
agent docs | notes-app working true
agent shop, Claude Code, 1 | shop blocked true
waits an agent's question or approval | notes-app
waits a factory approval | shop
`; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Without herdr's spaces the agents are still listed, each in its own folder.
func TestAssistantStatusWithoutSpaces(t *testing.T) {
	f := viewFake{rows: []state.Agent{{PaneID: "p1", Kind: "codex", AliasAuto: true, State: "idle", Cwd: "/CANARY/notes-app"}}, spacesErr: errors.New("CANARY")}
	if st, body := f.status(); strings.Contains(body, "CANARY") || len(st.Agents) != 1 || st.Agents[0].Name != "notes-app, Codex, 1" {
		t.Errorf("status = %s", body)
	}
}
