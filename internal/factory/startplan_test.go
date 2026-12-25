package factory

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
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
		_, err := h.eng.StartPlan("pln-1", h.repo, "a plan")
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
	again := ""
	for range 2 { // the second is a press after a crash
		id, err := h.eng.StartPlan("pln-1", h.repo, "a plan"+again)
		again = ", in the frame of a later release"
		if p := h.state().Project; err != nil || id != h.id || p.Goal != "a plan" || !p.Started || p.GoalGen != gen+1 {
			t.Fatalf("StartPlan = %q %v, project %+v", id, err, p)
		}
	}
	if raw, err := os.ReadFile(h.paths.Log(h.id)); err != nil || strings.Contains(string(raw), "torn") {
		t.Fatalf("the log keeps a line that was never committed (%v):\n%s", err, raw)
	}
	for _, finished := range []bool{false, true} {
		h.edit(func(s *flow.State) { s.Project.Started, s.Project.Finished = finished, finished })
		if id, err := h.eng.StartPlan("pln-1", h.repo, "a plan"); id != "" || refusalCode(err) != flow.RefuseClosed {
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
	if _, err := eng.StartPlan("pln-1", initGitRepo(t), "a plan"); !errors.As(err, &failed) || len(eng.projectDirs()) != 0 {
		t.Fatalf("StartPlan with a failed check = %v, %d projects", err, len(eng.projectDirs()))
	}
}

// Two starts at once in a new folder share one project. The first is held where it has read
// that the folder has no id and is about to write one; only idMu keeps the second out there.
func TestStartsAtOnceMakeOneProject(t *testing.T) {
	t.Parallel()
	for _, plan := range []bool{true, false} {
		repo, paths := initGitRepo(t), testPaths(t)
		eng := newGitTestEngine(t, paths, nil)
		start := func(goal string) error {
			if plan {
				_, err := eng.StartPlan("pln-"+goal, repo, goal)
				return err
			}
			return eng.Start(repo, goal, 0)
		}
		second := make(chan error, 1)
		var held atomic.Bool
		srv := hctest.New(t)
		srv.OnExec = func(p hc.ExecParams) (hc.ExecResult, error) {
			if slices.Contains(p.Argv, "sheepdog.projectId") && !slices.Contains(p.Argv, "--get") && held.CompareAndSwap(false, true) {
				if eng.idMu.TryLock() { // nothing keeps the second out: it runs to its end here
					eng.idMu.Unlock()
					second <- start("B")
				} else {
					go func() { second <- start("B") }()
				}
			}
			return hctest.GitExec(p)
		}
		eng.git = world.NewGit(hc.NewClient(srv.Path), nil, nil)
		errA := start("A")
		errB := <-second
		if n := len(eng.projectDirs()); n != 1 {
			t.Fatalf("plan %v: %d projects in one folder (A %v, B %v)", plan, n, errA, errB)
		}
		if ok := (errA == nil) != (errB == nil) && refusalCode(errors.Join(errA, errB)) == "project_running"; ok != plan || !plan && (errA != nil || errB != nil) {
			t.Fatalf("plan %v: A = %v, B = %v; of two plans one is refused, of two goals none", plan, errA, errB)
		}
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
			_, errA = eng.StartPlan("pln-a", repo, "plan A")
		}
		return nil
	}
	_, errB := eng.StartPlan("pln-b", repo, "plan B")
	st, err := LoadState(paths.State(eng.projectDirs()[0].Name()))
	if errA != nil || refusalCode(errB) != "project_running" || err != nil || st.Project.Goal != "plan A" {
		t.Fatalf("A = %v, B = %v, goal %q (%v); want A started and B refused", errA, errB, st.Project.Goal, err)
	}
}

// People see a plan's title wherever the daemon hands out its goal, the coordinator keeps the
// whole goal, and a client that sends the title back (Resume, New goal) means the same goal.
func TestPlanGoalForPeople(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	const title = "Search the docs"
	plan := func(want string) { // the field "plan" of the head and of the project view, absent when no plan gave the goal
		t.Helper()
		for _, v := range []any{h.eng.ProjectHeads()[0], h.eng.Projects()[0]} {
			var got map[string]any
			if b, err := json.Marshal(v); err != nil || json.Unmarshal(b, &got) != nil {
				t.Fatal(err)
			}
			if id, ok := got["plan"]; ok != (want != "") || ok && id != want {
				t.Errorf("%T: plan = %v, want %q", v, id, want)
			}
		}
	}
	plan("")
	goal := PlanGoal("pln-1", title, "Add a search box.")
	if _, err := h.eng.StartPlan("pln-1", h.repo, goal); err != nil {
		t.Fatal(err)
	}
	lines, err := h.eng.LogLines(h.id, 1, "", false)
	if head, view := h.eng.ProjectHeads()[0].Goal, h.eng.Projects()[0].Goal; head != title || view != title || err != nil || len(lines) != 1 || lines[0].Why != title {
		t.Errorf("head %q, project %q, log %+v (%v), want the title alone", head, view, lines, err)
	}
	plan("pln-1")
	gen := h.state().Project.GoalGen
	h.edit(func(s *flow.State) { s.Project.Started = false })
	err = h.eng.Start(h.repo, title, 0)
	plan("pln-1")
	if p := h.state().Project; err != nil || p.Goal != goal || p.Plan != "pln-1" || p.GoalGen != gen || !p.Started {
		t.Errorf("resume with the title = %v, project %+v, want the plan's own goal", err, p)
	}
	h.edit(func(s *flow.State) { s.Project.Finished, s.Project.Wakes = true, nil })
	if err := h.eng.Start(h.repo, title, 0); refusalCode(err) != flow.RefuseClosed {
		t.Errorf("the title again when finished = %v, want a refusal", err)
	}
	if err := h.eng.Start(h.repo, "Goal 3", 0); err != nil || h.state().Project.Goal != "Goal 3" || h.state().Project.Plan != "" {
		t.Errorf("another goal = %v, project %+v", err, h.state().Project)
	}
	plan("")
}

// An assistant reads the project only while it still has the plan's own goal, only the tasks
// added since Start, and of a task the title, the stage and the newest pull request.
func TestPlanProgress(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	h.edit(func(s *flow.State) {
		s.Project.Finished, s.Tasks = true, []flow.Task{{ID: "T-0", Title: "Older", Closed: &flow.Closed{Why: "secret"}}}
	})
	_, startErr := h.eng.StartPlan("pln-1", h.repo, "Goal 2")
	h.edit(func(s *flow.State) {
		s.Project.RepoURL = "https://github.com/a/b"
		s.Tasks = append(s.Tasks, []flow.Task{{ID: "T-1", Title: "One", Brief: "secret", Attempts: []flow.Attempt{{PR: 7}, {PR: 9}, {}}}, {ID: "T-2", Title: "Two", Closed: &flow.Closed{Why: "secret"}}}...)
	})
	state, tasks, err := h.eng.PlanProgress(h.id, "pln-1")
	if startErr != nil || err != nil || state != "running" || len(tasks) != 2 || tasks[0] != (PlanTask{"One", "working", "https://github.com/a/b/pull/9"}) || tasks[1] != (PlanTask{"Two", "done", ""}) {
		t.Fatalf("progress = %s, %+v, %v", state, tasks, err)
	}
	startErr = h.eng.Start(h.repo, "Goal 3", 0) // the person's own goal replaces the plan
	for _, id := range []string{h.id, "gone"} {
		if state, tasks, err := h.eng.PlanProgress(id, "pln-1"); startErr != nil || err != nil || state != "ended" || tasks != nil {
			t.Errorf("%s: %s, %+v, %v", id, state, tasks, err)
		}
	}
}

// A release from before the plan link rewrites state.json without it; the goal
// still names the plan. No goal generation proves which tasks are older, so the
// ones there are stay hidden.
func TestPlanLinkSurvivesADowngrade(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	goal := PlanGoal("pln-1", "Title", "body") + "\nFrom Sheepdog: files\n- /data/plan-files/pln-1/1-a.zip\n" // as plans.Plan.Goal ends when there are files
	if _, err := h.eng.StartPlan("pln-1", h.repo, goal); err != nil || GoalLine(goal) != "Title" {
		t.Fatal(err, GoalLine(goal))
	}
	for _, gen := range []uint64{0, 1} { // 0: a release without goal_gen
		h.edit(func(s *flow.State) {
			s.Project.Plan, s.Project.PlanTasks, s.Project.GoalGen = "", 0, gen
			s.Tasks = []flow.Task{{ID: "T-1", Title: "One"}}
		})
		state, tasks, err := h.eng.PlanProgress(h.id, "pln-1")
		if err != nil || state != "running" || len(tasks) != 0 {
			t.Errorf("goal generation %d: %s, %+v, %v", gen, state, tasks, err)
		}
	}
}
