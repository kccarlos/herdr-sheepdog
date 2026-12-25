package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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
// what a start added: whole new spaces, or panes (tabs) in an open one.
type planBackend struct {
	herdr  supervisor.Herdr
	opened func() (spaces, joined int)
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
	return planBackend{herdrcore.New(hc.NewClient(srv.Path), nil), func() (spaces, joined int) {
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
	}}
}

// TestAPlanInTheHomeFolderGetsItsOwnSpace: on both herdrs, a plan whose folder
// is the home folder (or a link to it) opens a new space instead of a tab in the
// one already there, and the card says so; a project folder joins its space as
// before; a home folder that nothing has open is still refused.
//
// slow: each of its 6 starts waits out the daemon's 200 ms shell settle, on two herdrs.
func TestAPlanInTheHomeFolderGetsItsOwnSpace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks and the fake claude on PATH need a Unix")
	}
	const note = "This is your home folder, not a project. The agent gets a space of its own."
	for name, mk := range map[string]func(*testing.T, []string) planBackend{"herdr-tui": tuiPlanBackend, "herdr-core": corePlanBackend} {
		for _, c := range []struct {
			name           string
			folder         string // home, link or project
			notOpen        bool
			spaces, joined int
		}{
			{name: "home", folder: "home", spaces: 1},
			{name: "link to home", folder: "link", spaces: 1},
			{name: "project", folder: "project", joined: 1},
			{name: "home not open", folder: "home", notOpen: true},
		} {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				root, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				dirs := map[string]string{"home": filepath.Join(root, "home"), "link": filepath.Join(root, "link"), "project": filepath.Join(root, "app")}
				bin := filepath.Join(root, "bin")
				for _, d := range []string{dirs["home"], dirs["project"], bin} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(dirs["home"], dirs["link"]); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv("HOME", dirs["home"])
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				open := []string{dirs["home"], dirs["project"]}
				if c.notOpen {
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
				sup, err := supervisor.New(st, backend.herdr, nil, inject.SkippedPusher{Log: log}, log, supervisor.Config{})
				if err != nil {
					t.Fatal(err)
				}
				h := newHarness(t, harnessOpts{wrap: func(*supervisor.Supervisor) Supervisor { return sup }})
				folder := dirs[c.folder]

				res, err := h.srv.runPlan(plans.Plan{ID: "pln-1", Draft: plans.Draft{Folder: folder, Title: "t", Text: "x"}}, plans.Choice{As: plans.AsAgent, Kind: "claude"})
				if c.notOpen {
					if err == nil || !strings.Contains(err.Error(), "neither") {
						t.Fatalf("start = %+v, %v, want the folder refused", res, err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if spaces, joined := backend.opened(); spaces != c.spaces || joined != c.joined {
					t.Errorf("opened %d new spaces and %d tabs, want %d and %d", spaces, joined, c.spaces, c.joined)
				}

				w := httptest.NewRecorder()
				h.srv.deps.Factory = &trapFactory{Engine: factory.New(factory.Paths{DataDir: t.TempDir()}, nil), t: t}
				h.srv.checkPlan(w, plans.Plan{Draft: plans.Draft{Folder: folder}})
				if got := strings.Contains(w.Body.String(), note); got != (c.folder != "project") {
					t.Errorf("check = %s, has the home note: %v", w.Body.String(), got)
				}
			})
		}
	}
}
