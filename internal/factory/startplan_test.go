package factory

import (
	"context"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// TestStartPlanNeverReplacesAProject: a running or stopped project keeps its goal,
// a finished one takes the plan, and the same plan again changes nothing.
func TestStartPlanNeverReplacesAProject(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	root := h.state().Project.Folder
	for _, state := range []string{"running", "stopped"} {
		h.edit(func(s *flow.State) { s.Project.Started = state == "running" })
		_, err := h.eng.StartPlan(h.repo, "a plan")
		if early := h.eng.PlanBlocked(root); refusalCode(err) != "project_running" || refusalCode(early) != "project_running" || h.state().Project.Goal != "Goal 1" {
			t.Fatalf("%s: StartPlan = %v, PlanBlocked = %v, goal %q", state, err, early, h.state().Project.Goal)
		}
	}
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	if err := h.eng.PlanBlocked(root); err != nil {
		t.Fatalf("PlanBlocked(finished) = %v", err)
	}
	gen := h.state().Project.GoalGen
	for range 2 { // the second is a press after a crash
		id, err := h.eng.StartPlan(h.repo, "a plan")
		if p := h.state().Project; err != nil || id != h.id || p.Goal != "a plan" || !p.Started || p.GoalGen != gen+1 {
			t.Fatalf("StartPlan = %q %v, project %+v", id, err, p)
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
