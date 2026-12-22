package factory

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// TestStartPlanNeverReplacesAProject: a running or stopped project keeps its goal,
// a finished one takes the plan, and the same plan again changes nothing and is
// called started only while it runs.
func TestStartPlanNeverReplacesAProject(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	root := h.state().Project.Folder
	for _, state := range []string{"running", "stopped"} {
		h.edit(func(s *flow.State) { s.Project.Started = state == "running" })
		_, err := h.eng.StartPlan(h.repo, "a plan")
		if early := h.eng.PlanBlocked(filepath.Join(root, "cmd", "app")); refusalCode(err) != "project_running" || refusalCode(early) != "project_running" || h.eng.PlanBlocked(root+"-2") != nil || h.state().Project.Goal != "Goal 1" {
			t.Fatalf("%s: StartPlan = %v, PlanBlocked = %v, goal %q", state, err, early, h.state().Project.Goal)
		}
	}
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	if err := h.eng.PlanBlocked(root); err != nil {
		t.Fatalf("PlanBlocked(finished) = %v", err)
	}
	log, err := os.OpenFile(h.paths.Log(h.id), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = log.WriteString(`{"seq":100,"why":"torn`)
	_ = log.Close()
	h.eng = newTestEngine(t, h.paths, h.client) // a daemon that died while it wrote the log
	gen := h.state().Project.GoalGen
	for range 2 { // the second is a press after a crash
		id, err := h.eng.StartPlan(h.repo, "a plan")
		if p := h.state().Project; err != nil || id != h.id || p.Goal != "a plan" || !p.Started || p.GoalGen != gen+1 {
			t.Fatalf("StartPlan = %q %v, project %+v", id, err, p)
		}
	}
	if raw, err := os.ReadFile(h.paths.Log(h.id)); err != nil || strings.Contains(string(raw), "torn") {
		t.Fatalf("the log keeps a line that was never committed (%v):\n%s", err, raw)
	}
	for _, finished := range []bool{false, true} {
		h.edit(func(s *flow.State) { s.Project.Started, s.Project.Finished = finished, finished })
		if id, err := h.eng.StartPlan(h.repo, "a plan"); id != "" || refusalCode(err) != flow.RefuseClosed {
			t.Fatalf("the same plan, not running (finished %v) = %q, %v", finished, id, err)
		}
	}
}

// The nearest project above a folder decides, whichever is found first.
func TestPlanBlockedLooksAtTheNearestProject(t *testing.T) {
	t.Parallel()
	for _, ids := range [][2]string{{"proj-a", "proj-b"}, {"proj-b", "proj-a"}} {
		eng := newTestEngine(t, testPaths(t), nil)
		for i, p := range []flow.Project{{Folder: "/code", Goal: "outer", Started: true}, {Folder: "/code/app", Goal: "inner", Finished: true}} {
			p.ID = ids[i]
			if err := SaveState(eng.Paths.State(p.ID), flow.State{Project: p}); err != nil {
				t.Fatal(err)
			}
		}
		if in, out := eng.PlanBlocked("/code/app/cmd"), eng.PlanBlocked("/code/cmd"); in != nil || refusalCode(out) != "project_running" {
			t.Errorf("%v: in the finished inner project = %v, beside it = %v", ids, in, out)
		}
	}
}

func TestStartPlanNeedsItsChecks(t *testing.T) {
	t.Parallel()
	eng := newGitTestEngine(t, testPaths(t), nil)
	eng.StartCheck = func(context.Context, DoctorOptions) []onboard.Result {
		return []onboard.Result{{Name: "github", Status: onboard.Fail}}
	}
	var failed *StartChecksError
	if _, err := eng.StartPlan(initGitRepo(t), "a plan"); !errors.As(err, &failed) || len(eng.projectDirs()) != 0 {
		t.Fatalf("StartPlan with a failed check = %v, %d projects", err, len(eng.projectDirs()))
	}
}

// TestStartPlanRaceKeepsTheFirst: both plans pass their checks on a free folder;
// the one that comes second to the lock is refused.
func TestStartPlanRaceKeepsTheFirst(t *testing.T) {
	t.Parallel()
	repo, paths := initGitRepo(t), testPaths(t)
	eng := newGitTestEngine(t, paths, nil)
	var errA error
	nested := false
	eng.StartCheck = func(context.Context, DoctorOptions) []onboard.Result {
		if !nested { // B's checks run; A starts and commits meanwhile
			nested = true
			_, errA = eng.StartPlan(repo, "plan A")
		}
		return nil
	}
	_, errB := eng.StartPlan(repo, "plan B")
	st, err := LoadState(paths.State(eng.projectDirs()[0].Name()))
	if errA != nil || refusalCode(errB) != "project_running" || err != nil || st.Project.Goal != "plan A" {
		t.Fatalf("A = %v, B = %v, goal %q (%v); want A started and B refused", errA, errB, st.Project.Goal, err)
	}
}

// An assistant reads the project only while it still runs the plan's own goal, and of a
// task the title, the stage and the newest pull request.
func TestPlanProgress(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	h.edit(func(s *flow.State) {
		s.Project.RepoURL = "https://github.com/a/b"
		s.Tasks = []flow.Task{{ID: "T-1", Title: "One", Brief: "secret", Attempts: []flow.Attempt{{PR: 7}, {PR: 9}, {}}}, {ID: "T-2", Title: "Two", Closed: &flow.Closed{Why: "secret"}}}
	})
	state, tasks, err := h.eng.PlanProgress(h.id, "Goal 1\n")
	if err != nil || state != "running" || len(tasks) != 2 || tasks[0] != (PlanTask{"One", "working", "https://github.com/a/b/pull/9"}) || tasks[1] != (PlanTask{"Two", "done", ""}) {
		t.Fatalf("progress = %s, %+v, %v", state, tasks, err)
	}
	for id, goal := range map[string]string{h.id: "Goal 2", "gone": "Goal 1"} {
		if state, tasks, err := h.eng.PlanProgress(id, goal); err != nil || state != "ended" || tasks != nil {
			t.Errorf("%s, %s: %s, %+v, %v", id, goal, state, tasks, err)
		}
	}
}
