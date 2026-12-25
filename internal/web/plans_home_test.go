package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/eventlog"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr/herdrtest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdrcore"
	"github.com/kccarlos/herdr-sheepdog/internal/inject"
	"github.com/kccarlos/herdr-sheepdog/internal/plans"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
)

// planBackend is one herdr with a terminal open in each folder, and opened says
// what a start added: whole new spaces, or panes (tabs) in an open one, and
// label is what the herdr calls the new space.
type planBackend struct {
	herdr  supervisor.Herdr
	opened func() (spaces, joined int)
	label  func(*testing.T) (workspace, label string)
}

func tuiPlanBackend(t *testing.T, folders []string) planBackend {
	srv := herdrtest.New(t)
	for i, f := range folders {
		n := string(rune('1' + i))
		srv.SetPane(herdr.PaneInfo{PaneID: "w" + n + ":p1", WorkspaceID: "w" + n, Cwd: f, Status: herdr.StateUnknown})
	}
	open := func(p json.RawMessage) herdr.PaneInfo {
		var params struct {
			Cwd string `json:"cwd"`
		}
		_ = json.Unmarshal(p, &params)
		pane := herdr.PaneInfo{PaneID: "w20:p1", WorkspaceID: "w20", Cwd: params.Cwd, Status: herdr.StateUnknown}
		srv.SetPane(pane)
		srv.SetScreen(pane.PaneID, "$ ")
		return pane
	}
	srv.Handle("workspace.create", func(p json.RawMessage) (any, error) {
		return map[string]any{"type": "workspace_created", "root_pane": open(p)}, nil
	})
	srv.Handle("pane.split", func(p json.RawMessage) (any, error) {
		return map[string]any{"type": "pane_info", "pane": open(p)}, nil
	})
	srv.Handle("pane.process_info", func(json.RawMessage) (any, error) {
		return map[string]any{"type": "pane_process_info", "process_info": map[string]any{"pane_id": "w20:p1", "shell_pid": 100, "foreground_process_group_id": 100,
			"foreground_processes": []map[string]any{{"pid": 100, "name": "zsh"}}}}, nil
	})
	srv.Handle("agent.start", func(json.RawMessage) (any, error) {
		srv.SetAgent(herdr.AgentInfo{PaneID: "w20:p1", WorkspaceID: "w20", Agent: "claude", Status: herdr.StateIdle})
		return map[string]any{"type": "agent_started", "agent": map[string]any{"pane_id": "w20:p1"}}, nil
	})
	srv.Handle("server.agent_manifests", func(json.RawMessage) (any, error) {
		return map[string]any{"type": "agent_manifest_status", "manifests": []map[string]any{{"agent": "claude"}}}, nil
	})
	return planBackend{herdr.NewClient(srv.Path), func() (int, int) {
		return len(srv.RequestsFor("workspace.create")), len(srv.RequestsFor("pane.split"))
	}, func(t *testing.T) (string, string) {
		var p struct {
			Label string `json:"label"`
		}
		for _, r := range srv.RequestsFor("workspace.create") {
			if err := json.Unmarshal(r.Params, &p); err != nil {
				t.Fatal(err)
			}
		}
		return "w20", p.Label
	}}
}

func corePlanBackend(t *testing.T, folders []string) planBackend {
	srv := hctest.New(t)
	open := map[string]bool{}
	for i, f := range folders {
		space := "s-open" + string(rune('1'+i))
		open[space] = true
		srv.Add(hc.Terminal{Address: "t" + string(rune('1'+i)), State: "live", Cwd: f, Argv: []string{"zsh"}, Labels: map[string]string{"herdr.space": space, "herdr.tab": "k" + space}})
	}
	srv.OnRun = func(term hc.Terminal, _ hc.RunParams) {
		pid := 100
		term.PID, term.Foreground = &pid, &hc.Foreground{PID: pid, Name: "zsh"}
		term.Reported, term.Status = true, &hc.Status{State: "idle", App: "claude-code"}
		srv.Add(term)
		srv.SetScreen(term.Address, "$ ")
	}
	backend := herdrcore.New(hc.NewClient(srv.Path), nil)
	return planBackend{backend, func() (spaces, joined int) {
		for _, r := range srv.Requests() {
			var p hc.RunParams
			if r.Method != "terminal.run" || json.Unmarshal(r.Params, &p) != nil {
				continue
			}
			if open[p.Labels["herdr.space"]] {
				joined++
			} else {
				spaces++
			}
		}
		return spaces, joined
	}, func(t *testing.T) (string, string) {
		snap, err := backend.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, ws := range snap.Workspaces {
			if !open[ws.WorkspaceID] {
				return ws.WorkspaceID, ws.Label
			}
		}
		return "", ""
	}}
}

// On both herdrs, a plan whose folder is the home folder, reached through a link
// on either side, opens a new space instead of a tab in the one already there,
// the card says so, and neither the space, the agent's name nor the title of its
// notifications carries the account's name; a project folder joins its space as
// before; a home folder that nothing has open is still refused, and one with a
// factory project is not called "not a project".
func TestAPlanInTheHomeFolderGetsItsOwnSpaceOnHerdrTUI(t *testing.T) {
	testAPlanInTheHomeFolder(t, tuiPlanBackend)
}

func TestAPlanInTheHomeFolderGetsItsOwnSpaceOnHerdrCore(t *testing.T) {
	testAPlanInTheHomeFolder(t, corePlanBackend)
}

func testAPlanInTheHomeFolder(t *testing.T, mk func(*testing.T, []string) planBackend) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks and the fake claude on PATH need a Unix")
	}
	const note = "This is your home folder, not a project. The agent gets a space of its own."
	const account = "zqaccount"
	for _, c := range []struct {
		name            string
		linked          string // "HOME" or "folder": the side that is a link to the home folder
		project, closed bool   // the plan is for the project; nothing has the home folder open
		spaces, joined  int
	}{
		{name: "HOME is a link", linked: "HOME", spaces: 1},
		{name: "folder is a link to home", linked: "folder", spaces: 1},
		{name: "project", project: true, joined: 1},
		{name: "home not open", closed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			home, link, project, bin := filepath.Join(root, account), filepath.Join(root, "link"), filepath.Join(root, "app"), filepath.Join(root, "bin")
			for _, d := range []string{home, project, bin} {
				if err := os.Mkdir(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(home, link); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			envHome, folder := home, home
			switch {
			case c.linked == "HOME":
				envHome = link
			case c.linked == "folder":
				folder = link
			case c.project:
				folder = project
			}
			t.Setenv("HOME", envHome)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			open := []string{home, project}
			if c.closed {
				open = open[1:]
			}
			backend := mk(t, open)
			log, err := eventlog.Open("", eventlog.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = log.Close() })
			st, err := state.Open("", state.Options{})
			if err != nil {
				t.Fatal(err)
			}
			notes := &recPush{}
			sup, err := supervisor.New(st, backend.herdr, nil, inject.SkippedPusher{Log: log}, log, supervisor.Config{Notifier: notes})
			if err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, harnessOpts{wrap: func(*supervisor.Supervisor) Supervisor { return sup }})

			res, err := h.srv.runPlan(plans.Plan{ID: "pln-1", Draft: plans.Draft{Folder: folder, Title: "t", Text: "x"}}, plans.Choice{As: plans.AsAgent, Kind: "claude"})
			if c.closed {
				if err == nil || !strings.Contains(err.Error(), "neither") {
					t.Fatalf("start = %+v, %v, want the folder refused", res, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if spaces, joined := backend.opened(); spaces != c.spaces || joined != c.joined {
				t.Errorf("opened %d new spaces and %d tabs, want %d and %d", spaces, joined, c.spaces, c.joined)
			}
			if c.spaces > 0 {
				workspace, label := backend.label(t)
				if label != herdr.HomeName {
					t.Errorf("the new space is called %q, want %q", label, herdr.HomeName)
				}
				sup.HandleTransition(context.Background(), herdr.Transition{PaneID: res.PaneID, To: herdr.StateBlocked, At: time.Now(), Agent: "claude", WorkspaceID: workspace, WorkspaceLabel: label})
				row, _ := st.Get(res.PaneID)
				notes.mu.Lock()
				defer notes.mu.Unlock()
				if len(notes.notified) == 0 {
					t.Fatal("no notification of the blocked agent")
				}
				if title := notes.notified[0].Agent; row.Alias != "home-folder-claude" || title != row.Alias || strings.Contains(fmt.Sprint(notes.notified), account) {
					t.Errorf("alias %q, notifications %+v: want home-folder-claude and no account name", row.Alias, notes.notified)
				}
			}

			eng := factory.New(factory.Paths{DataDir: t.TempDir()}, nil)
			h.srv.deps.Factory = &trapFactory{Engine: eng, t: t}
			check := func(want bool) {
				w := httptest.NewRecorder()
				h.srv.checkPlan(w, plans.Plan{Draft: plans.Draft{Folder: folder}})
				if got := strings.Contains(w.Body.String(), note); got != want {
					t.Errorf("check = %s, has the home note: %v, want %v", w.Body.String(), got, want)
				}
			}
			check(!c.project)
			h.srv.deps.Factory = &takenFactory{trapFactory{Engine: eng, t: t}}
			check(false)
		})
	}
}

// takenFactory has a project in every folder.
type takenFactory struct{ trapFactory }

func (*takenFactory) PlanBlocked(string) error {
	return &factory.Refusal{Code: "project_running", Why: "app already has a project."}
}
