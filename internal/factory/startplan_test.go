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
		_, err := h.eng.StartPlan("pln-1", h.repo, "a plan", false)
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
		id, err := h.eng.StartPlan("pln-1", h.repo, "a plan"+again, false)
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
		if id, err := h.eng.StartPlan("pln-1", h.repo, "a plan", false); id != "" || refusalCode(err) != flow.RefuseClosed {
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
	if _, err := eng.StartPlan("pln-1", initGitRepo(t), "a plan", false); !errors.As(err, &failed) || len(eng.projectDirs()) != 0 {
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
				_, err := eng.StartPlan("pln-"+goal, repo, goal, false)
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
			_, errA = eng.StartPlan("pln-a", repo, "plan A", false)
		}
		return nil
	}
	_, errB := eng.StartPlan("pln-b", repo, "plan B", false)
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
	if _, err := h.eng.StartPlan("pln-1", h.repo, goal, false); err != nil {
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
	_, startErr := h.eng.StartPlan("pln-1", h.repo, "Goal 2", false)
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
	if _, err := h.eng.StartPlan("pln-1", h.repo, goal, false); err != nil || GoalLine(goal) != "Title" {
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

// claudeTrusts writes a record of Claude's that trusts folders, as after the owner's own answers.
func claudeTrusts(t *testing.T, p Paths, folders ...string) {
	t.Helper()
	projects := map[string]any{}
	for _, f := range folders {
		projects[f] = map[string]any{"hasTrustDialogAccepted": true}
	}
	b, err := json.Marshal(map[string]any{"projects": projects})
	if err != nil || os.WriteFile(p.ClaudeConfig, b, 0o600) != nil {
		t.Fatal(err)
	}
}

// A repository that an assistant named: nothing of the factory runs or writes there before the owner
// answered Claude's trust question for it, also after a restart; for other starts nothing changes.
func TestPlanWithARepositoryNeedsTheOwnersTrust(t *testing.T) {
	t.Parallel()
	repo, paths := initGitRepo(t), testPaths(t)
	repo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	checks := 0
	engine := func() *Engine {
		eng := newGitTestEngine(t, paths, nil)
		eng.StartCheck = func(context.Context, DoctorOptions) []onboard.Result { checks++; return nil }
		return eng
	}
	refused := func(why string) {
		t.Helper()
		for range 2 { // the second after a restart
			eng := engine()
			_, err := eng.StartPlan("pln-1", repo, "a plan", true)
			if refusalCode(err) != RefuseRepo || !strings.Contains(err.Error(), "answer its trust question") || !strings.Contains(err.Error(), "pick One agent") || checks != 0 || len(eng.projectDirs()) != 0 {
				t.Fatalf("%s: StartPlan = %v, %d checks, %d projects", why, err, checks, len(eng.projectDirs()))
			}
		}
	}
	refused("no record")
	if _, err := os.Stat(paths.ClaudeConfig); !os.IsNotExist(err) {
		t.Fatalf("the refusal wrote Claude's record: %v", err)
	}
	claudeTrusts(t, paths, repo+"-2", filepath.Join(repo, "sub"))
	refused("a folder beside it and one in it")
	if err := os.WriteFile(paths.ClaudeConfig, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused("a broken record")
	for name, trusted := range map[string]string{"itself": repo, "above": filepath.Dir(repo)} {
		claudeTrusts(t, paths, trusted)
		if silent, err := engine().ClaudeTrust(repo); err != nil || silent != (name == "above") {
			t.Errorf("%s: silent %v, %v", name, silent, err)
		}
		if silent, _ := engine().ClaudeTrust(filepath.Join(repo, "new")); !silent {
			t.Errorf("%s: a folder below it that is not there yet: Claude will not ask, but the card is not told", name)
		}
	}
	eng := engine()
	eng.StartCheck = func(context.Context, DoctorOptions) []onboard.Result {
		return []onboard.Result{resWarn(PushCheck, "gh timed out", "run: gh")}
	}
	if _, err := eng.StartPlan("pln-1", repo, "a plan", true); refusalCode(err) != RefuseRepo || !strings.Contains(err.Error(), "gh timed out") || len(eng.projectDirs()) != 0 {
		t.Fatalf("the push check could not run: %v, %d projects", err, len(eng.projectDirs()))
	}
	if _, err := engine().StartPlan("pln-1", repo, "a plan", true); err != nil {
		t.Fatalf("trusted: %v", err)
	}
	// The next plan for the same repository, when that project is finished.
	h := &projectHarness{t: t, paths: paths, id: engine().projectDirs()[0].Name()}
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	claudeTrusts(t, paths, repo)
	if _, err := engine().StartPlan("pln-2", repo, "another", true); err != nil {
		t.Fatalf("trusted by the owner before the factory came: %v", err)
	}
}

// The factory writes Claude's record itself for a project the owner started. That is not the owner's
// answer: not for the folder, not for one below it, and not after a restart.
func TestTheFactorysOwnTrustDoesNotCount(t *testing.T) {
	h := newProjectHarness(t, "Goal 1")
	h.pass() // starts the coordinator
	root := h.state().Project.Folder
	if b, err := os.ReadFile(h.paths.ClaudeConfig); err != nil || !strings.Contains(string(b), "hasTrustDialogAccepted") {
		t.Fatalf("the factory wrote no trust (%v): this test proves nothing: %s", err, b)
	}
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	h.eng = newTestEngine(t, h.paths, h.client)
	silent, below := h.eng.ClaudeTrust(filepath.Join(root, "below"))
	if _, err := h.eng.StartPlan("pln-1", h.repo, "a plan", true); refusalCode(err) != RefuseRepo || !strings.Contains(err.Error(), "the factory's own entry") || !silent || below == nil {
		t.Fatalf("StartPlan = %v; below it: silent %v, %v", err, silent, below)
	}
	if _, err := h.eng.StartPlan("pln-1", h.repo, "a plan", false); err != nil {
		t.Fatalf("a plan for a folder of the owner's = %v", err)
	}
}

// Codex gets its trust with each run, so with Codex alone the owner's answer to Claude counts too.
func TestPlanWithARepositoryAndOnlyCodex(t *testing.T) {
	h := newProjectHarness(t, "Goal 1")
	h.edit(func(s *flow.State) {
		s.Project.Finished, s.Settings.Models = true, map[string][]flow.Candidate{}
		for _, role := range []string{flow.RoleCoordinator, flow.RoleWorker, flow.RoleReviewer} {
			s.Settings.Models[role] = []flow.Candidate{{CLI: world.CodexCLI, Model: "gpt", Effort: "high"}}
		}
	})
	if _, err := h.eng.StartPlan("pln-1", h.repo, "a plan", true); refusalCode(err) != RefuseRepo || !strings.Contains(err.Error(), "Without Claude, look at it") {
		t.Fatalf("StartPlan = %v", err)
	}
}

// A project can move, but the entry the factory wrote for its old folder stays in Claude's record. What
// lands there later was seen by nobody. old: that entry is from a release that kept no list.
func TestAMovedProjectsOldFolderIsNotTrusted(t *testing.T) {
	for _, old := range []bool{false, true} {
		h := newProjectHarness(t, "Goal 1")
		h.pass()
		root := h.state().Project.Folder
		h.edit(func(s *flow.State) { s.Project.Finished = true })
		if old {
			if err := os.Remove(filepath.Join(h.paths.DataDir, "factory", "trust-written.json")); err != nil {
				t.Fatal(err)
			}
		}
		h.eng = newTestEngine(t, h.paths, h.client)
		if err := os.Rename(root, root+"-old"); err != nil {
			t.Fatal(err)
		}
		if err := h.eng.Start(root+"-old", "Goal 2", 0); err != nil || h.state().Project.Folder != root+"-old" {
			t.Fatalf("the project did not move: %v, %s", err, h.state().Project.Folder)
		}
		if err := os.Rename(initGitRepo(t), root); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if len(world.ClaudeTrusted(h.paths.ClaudeConfig, root)) == 0 {
				t.Fatal("Claude's record does not have the old folder: this test proves nothing")
			}
			if _, err := h.eng.StartPlan("pln-1", root, "a plan", true); refusalCode(err) != RefuseRepo {
				t.Fatalf("old %v: a new repository in the old folder = %v", old, err)
			}
			h.eng = newTestEngine(t, h.paths, h.client) // after a restart
		}
	}
}

// The engine of a new release lists the folders of the projects there are when it starts.
func TestTheLoopMakesTheFirstTrustList(t *testing.T) {
	h := newProjectHarness(t, "Goal 1")
	list := filepath.Join(h.paths.DataDir, "factory", "trust-written.json")
	if err := os.Remove(list); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop() // no pass, only the start
	h.eng.Run(ctx)
	if b, err := os.ReadFile(list); err != nil || !strings.Contains(string(b), h.state().Project.Folder) {
		t.Errorf("the list = %s, %v", b, err)
	}
}

// The other way: the person trusted a project's folder, and the project moves to one they did not.
func TestAMovedProjectTakesNoTrustAlong(t *testing.T) {
	h := newProjectHarness(t, "Goal 1")
	root := h.state().Project.Folder
	claudeTrusts(t, h.paths, root)
	h.pass()
	h.edit(func(s *flow.State) { s.Project.Finished, s.Project.Run, s.Project.RunID = true, nil, "" })
	moved := root + "-moved"
	h.eng = newTestEngine(t, h.paths, hc.NewClient(hctest.New(t).Path)) // without the first coordinator's terminal
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := h.eng.Start(moved, "Goal 2", 0); err != nil {
		t.Fatal(err)
	}
	h.pass()
	if len(world.ClaudeTrusted(h.paths.ClaudeConfig, moved)) == 0 {
		t.Fatal("the factory did not write the new folder into Claude's record: this test proves nothing")
	}
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	h.eng = newTestEngine(t, h.paths, h.client)
	if _, err := h.eng.StartPlan("pln-1", moved, "a plan", true); refusalCode(err) != RefuseRepo {
		t.Errorf("the folder it moved to = %v", err)
	}
	if err := os.Rename(initGitRepo(t), root); err != nil {
		t.Fatal(err)
	}
	if _, err := h.eng.StartPlan("pln-1", root, "a plan", true); err != nil {
		t.Errorf("the folder the person trusted before the factory wrote anything = %v", err)
	}
}

// Without its list the factory cannot tell its own entries from the person's: none counts, and it
// neither replaces the list nor writes an entry that is not on it.
func TestAnUnreadableTrustList(t *testing.T) {
	h := newProjectHarness(t, "Goal 1")
	root, list := h.state().Project.Folder, filepath.Join(h.paths.DataDir, "factory", "trust-written.json")
	if err := os.WriteFile(list, []byte("[\"/a"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.pass()
	if len(h.runs) == 0 || len(world.ClaudeTrusted(h.paths.ClaudeConfig, root)) != 0 {
		t.Errorf("%d runs, Claude's record trusts %v", len(h.runs), world.ClaudeTrusted(h.paths.ClaudeConfig, root))
	}
	claudeTrusts(t, h.paths, root)
	h.edit(func(s *flow.State) { s.Project.Finished = true })
	h.eng = newTestEngine(t, h.paths, h.client)
	if _, err := h.eng.StartPlan("pln-1", h.repo, "a plan", true); refusalCode(err) != RefuseRepo {
		t.Errorf("StartPlan = %v", err)
	}
	if b, err := os.ReadFile(list); err != nil || string(b) != "[\"/a" {
		t.Errorf("the list is now %q, %v", b, err)
	}
}
