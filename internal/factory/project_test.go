package factory

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/hc/hctest"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

func testCoordLabels(id, run string) map[string]string {
	return map[string]string{"sheepdog.project": id, "sheepdog.role": flow.RoleCoordinator, "sheepdog.run": run}
}

type projectHarness struct {
	t      *testing.T
	srv    *hctest.Server
	client *hc.Client
	paths  Paths
	repo   string
	gh     string
	eng    *Engine
	logBuf *bytes.Buffer
	id     string
	now    time.Time
	runs   []hc.RunParams
}

func newProjectHarness(t *testing.T, goal string) *projectHarness {
	t.Helper()
	return newProjectHarnessIn(t, initGitRepo(t), "", goal)
}

func newGitProjectHarness(t *testing.T, goal string) *projectHarness {
	t.Helper()
	repo, _ := initGitRepoWithRemote(t)
	githubOrigin(t, repo)
	gh := bindRepoFakeGH(t, repo)
	return newProjectHarnessIn(t, repo, gh, goal)
}

func newProjectHarnessIn(t *testing.T, repo, gh, goal string) *projectHarness {
	t.Helper()
	parallel(t)
	srv := hctest.New(t)
	h := &projectHarness{
		t: t, srv: srv, client: hc.NewClient(srv.Path),
		paths: testPaths(t), repo: repo, gh: gh,
		logBuf: &bytes.Buffer{},
		now:    time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC),
	}
	srv.OnRun = func(_ hc.Terminal, p hc.RunParams) { h.runs = append(h.runs, p) }
	h.eng = newTestEngine(t, h.paths, h.client)
	h.eng.Log = logging.NewJSONLLogger(h.logBuf)
	h.eng.Now = func() time.Time { return h.now }
	if err := h.eng.Start(h.repo, goal, 2); err != nil {
		t.Fatal(err)
	}
	h.id = h.eng.projectDirs()[0].Name()
	return h
}

func (h *projectHarness) pass() { h.eng.passProject(context.Background(), h.id, false) }

func (h *projectHarness) state() flow.State {
	h.t.Helper()
	s, err := LoadState(h.paths.State(h.id))
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

func (h *projectHarness) edit(fn func(*flow.State)) {
	h.t.Helper()
	s := h.state()
	fn(&s)
	if err := SaveState(h.paths.State(h.id), s); err != nil {
		h.t.Fatal(err)
	}
}

func (h *projectHarness) coordIdleWithStatus(addr, status string) {
	h.srv.SetStatus(addr, &hc.Status{App: "claude-code", State: status})
	h.now = h.now.Add(5 * time.Second)
	h.pass() // R9/R17 records StatusSince
	h.now = h.now.Add(25 * time.Second)
	h.pass() // R20 -> PhaseIdle
}

func (h *projectHarness) setCoordWorking(addr string) {
	h.srv.SetStatus(addr, &hc.Status{App: "claude-code", State: "working"})
	h.srv.SetScreen(addr, "working "+h.now.Format(time.RFC3339Nano))
	h.now = h.now.Add(5 * time.Second)
	h.pass()
}

func (h *projectHarness) completeWakeTurn(addr string) {
	h.t.Helper()
	cli := "claude"
	if r := h.state().Project.Run; r != nil && r.CLI != "" {
		cli = r.CLI
	}
	sent := lastSendTo(h.t, h.srv.Requests(), addr)
	h.setCoordWorking(addr)
	h.srv.SetScreen(addr, completedWakeScreen(cli, sent, "Handled wake."))
}

func (h *projectHarness) finishThroughJ4(coord string) {
	h.t.Helper()
	h.coordIdleWithStatus(coord, "idle") // J4 asks final journal
	h.setCoordWorking(coord)
	h.coordIdleWithStatus(coord, "idle") // J4 stops coordinator
	h.now = h.now.Add(15 * time.Second)
	h.pass() // J4 logs finished
}

// TestJ4NoRestartAfterLastTaskEnds verifies J4: once a plan exists and every
// task has ended, an idle coordinator is asked for a final journal line, then
// stopped and never restarted; a coordinator already gone is not restarted; and
// a new owner goal resumes J7.
func TestJ4NoRestartAfterLastTaskEnds(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	h.pass() // J7 starts coord 1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: done", Done: &flow.Merged{MergedCommit: "m1"}}}
	})

	// Idle coordinator -> J4 asks for final journal line.
	h.coordIdleWithStatus(coord1, "idle")
	sends := sendsTo(t, h.srv.Requests(), coord1)
	if len(sends) != 1 || !strings.Contains(strings.ToLower(sends[0]), "final journal") {
		t.Fatalf("J4 final journal send = %q, want 1 prompt asking for final journal line", sends)
	}
	if _, err := h.client.Get(context.Background(), coord1); err != nil {
		t.Fatalf("coordinator stopped before finishing final journal turn: %v", err)
	}

	// Coordinator finishes its final journal turn and goes idle -> J4 stops it.
	h.srv.SetStatus(coord1, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(5 * time.Second)
	h.pass()
	h.coordIdleWithStatus(coord1, "idle")
	if _, err := h.client.Get(context.Background(), coord1); !errors.Is(err, hc.ErrNotFound) {
		t.Fatalf("coordinator not stopped after final journal line: err = %v", err)
	}

	// Even well past coordinator_gap_minutes, J4 never restarts the coordinator.
	h.now = h.now.Add(2 * time.Hour)
	for range 3 {
		h.pass()
	}
	if len(h.runs) != 1 || h.state().Project.RunID != "" {
		t.Fatalf("J4 restarted coordinator after all tasks ended: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}
	if j4 := logRules(t, h.paths.Log(h.id), "J4"); len(j4) != 3 || j4[2].Decision != "finished" {
		t.Fatalf("J4 log lines = %+v, want 3 (ask final journal, stop, finished)", j4)
	}

	// New owner goal clears J4's finished hold and J7 starts a coordinator.
	if err := h.eng.Start(h.repo, "Goal 2", 2); err != nil {
		t.Fatal(err)
	}
	h.pass()
	if len(h.runs) != 2 || h.state().Project.RunID == "" {
		t.Fatalf("new goal did not start coordinator: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}
}

// TestJ6WaitsForGapAndHourlyCap verifies J6: a restart waits for
// coordinator_gap_minutes since the last start, and waits when
// coordinator_starts_per_hour is reached until the oldest start leaves the hour.
func TestJ6WaitsForGapAndHourlyCap(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J6 goal")
	h.pass() // start #1 at t=0
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open"}}
	})

	// Kill start #1 at t=2m; before 10m gap elapses, J6 waits.
	h.srv.Finish(h.state().Project.RunID, "killed")
	h.now = h.now.Add(2 * time.Minute)
	h.pass()                                          // R33 -> ended, J6 waits
	h.now = h.now.Add(7*time.Minute + 59*time.Second) // t=9m59s
	h.pass()
	if len(h.runs) != 1 || h.state().Project.RunID != "" {
		t.Fatalf("restarted before coordinator_gap_minutes: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}

	// At t=10m, J7 starts #2.
	h.now = h.now.Add(time.Second)
	h.pass()
	if len(h.runs) != 2 || h.state().Project.RunID == "" {
		t.Fatalf("did not restart at coordinator_gap_minutes: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}

	// Kill #2 at t=12m -> waits until t=20m -> J7 starts #3.
	h.srv.Finish(h.state().Project.RunID, "killed")
	h.now = h.now.Add(2 * time.Minute)
	h.pass()
	h.now = h.now.Add(8 * time.Minute) // t=20m
	h.pass()
	if len(h.runs) != 3 {
		t.Fatalf("expected 3 starts at t=20m, got %d", len(h.runs))
	}

	// Kill #3 at t=35m (gap 15m >= 10m, but 3 starts in last hour = coordinator_starts_per_hour).
	h.srv.Finish(h.state().Project.RunID, "killed")
	h.now = h.now.Add(15 * time.Minute) // t=35m
	h.pass()
	h.now = h.now.Add(24*time.Minute + 59*time.Second) // t=59m59s
	h.pass()
	if len(h.runs) != 3 || h.state().Project.RunID != "" {
		t.Fatalf("restarted while at coordinator_starts_per_hour cap: runs=%d", len(h.runs))
	}

	// At t=60m, start #1 leaves the 1h window -> J7 starts #4.
	h.now = h.now.Add(time.Second) // t=60m
	h.pass()
	if len(h.runs) != 4 || h.state().Project.RunID == "" {
		t.Fatalf("did not restart after hourly window cleared: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}
}

// TestJ8ErrorTellThenStopAndRestart verifies J8: a turn-end error tells the
// coordinator to go on the first time, does not re-fire on the same turn, and
// stops it on a second error within quiet_minutes so J7 restarts it.
func TestJ8ErrorTellThenStopAndRestart(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J8 goal")
	h.pass() // J7 start #1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) { s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open"}} })

	// Turn 1 ends with error -> J8 tells coordinator to go on.
	h.srv.SetStatus(coord1, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(5 * time.Second)
	h.pass()
	h.coordIdleWithStatus(coord1, "error")
	sends := sendsTo(t, h.srv.Requests(), coord1)
	if len(sends) != 1 || !strings.Contains(strings.ToLower(sends[0]), "go on") {
		t.Fatalf("J8 1st error sends = %q, want 1 go-on tell", sends)
	}
	if h.state().Project.RunID != coord1 {
		t.Fatalf("J8 stopped coordinator on first error")
	}

	// Another pass with no new turn must not treat the same error as a second error.
	h.now = h.now.Add(30 * time.Second)
	h.pass()
	if h.state().Project.RunID != coord1 || len(sendsTo(t, h.srv.Requests(), coord1)) != 1 {
		t.Fatalf("J8 re-fired on same error turn: runID=%q sends=%d", h.state().Project.RunID, len(sendsTo(t, h.srv.Requests(), coord1)))
	}

	// Turn 2 ends with error within quiet_minutes (5m later) -> J8 stops coordinator.
	h.now = h.now.Add(5 * time.Minute)
	h.srv.SetStatus(coord1, &hc.Status{App: "claude-code", State: "working"})
	h.pass()
	h.coordIdleWithStatus(coord1, "error")
	if h.state().Project.RunID != "" {
		t.Fatalf("J8 did not stop coordinator on second error within quiet_minutes")
	}
	if _, err := h.client.Get(context.Background(), coord1); !errors.Is(err, hc.ErrNotFound) {
		t.Fatalf("stopped coordinator terminal still present: err = %v", err)
	}
	if j8 := logRules(t, h.paths.Log(h.id), "J8"); len(j8) != 2 {
		t.Fatalf("J8 log lines = %+v, want 2 (tell, stop)", j8)
	}

	// Past coordinator_gap_minutes -> J7 restarts coordinator.
	h.now = h.now.Add(10 * time.Minute)
	h.pass()
	if len(h.runs) != 2 || h.state().Project.RunID == "" || h.state().Project.RunID == coord1 {
		t.Fatalf("J7 did not restart after J8 stop: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}
}

// TestJ9SilenceStopsAndJ7Restarts verifies J9: delivered wakes with no turn
// while the coordinator remains idle for coordinator_silent_minutes stop the
// coordinator so J7 restarts it.
func TestJ9SilenceStopsAndJ7Restarts(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J9 wakes")
	h.pass() // J7 start #1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open"}}
		s.Project.Wakes = []flow.Wake{{Key: "worker_failed", Task: "T1", Why: "N23", Facts: "title x", At: h.now}}
	})
	h.coordIdleWithStatus(coord1, "idle") // J12 delivers wake, records CoordWakeAt
	if len(sendsTo(t, h.srv.Requests(), coord1)) != 1 || h.state().Project.CoordWakeAt.IsZero() {
		t.Fatalf("J12 did not deliver wake and arm J9: wakeAt=%v", h.state().Project.CoordWakeAt)
	}
	// Coordinator stays idle in hc (never starts working) until 30m elapses.
	h.now = h.now.Add(15 * time.Minute)
	h.pass() // R17 sees idle status
	h.now = h.now.Add(14*time.Minute + 59*time.Second)
	h.pass() // R20 -> PhaseIdle, 29m59s < 30m
	if h.state().Project.RunID != coord1 {
		t.Fatalf("J9 stopped coordinator before coordinator_silent_minutes")
	}
	h.now = h.now.Add(time.Second) // 30m since wake delivered
	h.pass()                       // J9 stops coordinator
	if h.state().Project.RunID != "" || len(logRules(t, h.paths.Log(h.id), "J9")) != 1 {
		t.Fatalf("J9 did not stop silent coordinator: runID=%q j9=%+v", h.state().Project.RunID, logRules(t, h.paths.Log(h.id), "J9"))
	}
	h.pass() // 30m >= gap 10m -> J7 restarts immediately
	if len(h.runs) != 2 || h.state().Project.RunID == "" {
		t.Fatalf("J7 did not restart after J9: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}
}

// TestJ10DialogStuckRestartThenPlainLogSecondTime verifies J10: R29 dialog-stuck
// ends are restarted by J7; the second time in a row writes a plain owner log
// line (daemon event + log.jsonl); a normal exit resets the streak.
func TestJ10DialogStuckRestartThenPlainLogSecondTime(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J10 goal")
	h.pass() // J7 start #1
	h.edit(func(s *flow.State) { s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open"}} })

	perm := "permission"
	// 1st R29 dialog stuck -> J10 notes count=1, J7 restarts (gap 10m == blocked_minutes 10m).
	c1 := h.state().Project.RunID
	h.srv.SetStatus(c1, &hc.Status{App: "claude-code", State: "blocked", Kind: &perm, Msg: "Allow tool?"})
	h.now = h.now.Add(5 * time.Second)
	h.pass() // R15 -> PhaseBlocked
	h.now = h.now.Add(10 * time.Minute)
	h.pass() // R29 -> ended(stuck) -> J10 (1st) -> J7 starts #2
	if len(h.runs) != 2 || h.state().Project.CoordDialogStucks != 1 {
		t.Fatalf("after 1st R29: runs=%d stucks=%d", len(h.runs), h.state().Project.CoordDialogStucks)
	}
	if strings.Contains(h.logBuf.String(), "factory.coordinator_stuck") {
		t.Fatalf("logged owner alert on 1st R29: %s", h.logBuf.String())
	}

	// 2nd R29 dialog stuck in a row -> J10 logs plainly for owner, J7 restarts #3.
	c2 := h.state().Project.RunID
	h.srv.SetStatus(c2, &hc.Status{App: "claude-code", State: "blocked", Kind: &perm, Msg: "Allow tool again?"})
	h.now = h.now.Add(5 * time.Second)
	h.pass()
	h.now = h.now.Add(10 * time.Minute)
	h.pass() // R29 -> J10 (2nd: plain owner log) -> J7 starts #3
	if len(h.runs) != 3 || h.state().Project.CoordDialogStucks != 2 {
		t.Fatalf("after 2nd R29: runs=%d stucks=%d", len(h.runs), h.state().Project.CoordDialogStucks)
	}
	if !strings.Contains(h.logBuf.String(), "factory.coordinator_stuck") {
		t.Fatalf("missing plain owner log on 2nd R29: %s", h.logBuf.String())
	}
	j10 := logRules(t, h.paths.Log(h.id), "J10")
	if len(j10) != 2 || !strings.Contains(j10[1].Why, "twice in a row") {
		t.Fatalf("J10 log lines = %+v, want 2 with 2nd naming twice in a row", j10)
	}

	// A non-R29 exit resets the consecutive dialog-stuck counter.
	h.srv.Finish(h.state().Project.RunID, "exited")
	h.now = h.now.Add(time.Minute)
	h.pass()
	if h.state().Project.CoordDialogStucks != 0 {
		t.Fatalf("CoordDialogStucks not reset after non-R29 exit: %d", h.state().Project.CoordDialogStucks)
	}
}

// TestJ13HeartbeatAfterIntervalOnlyWhenIdle verifies J13: no heartbeat fires
// while the coordinator is working or before heartbeat_minutes; once idle past
// heartbeat_minutes, a heartbeat wake carries open task status and non-default settings.
func TestJ13HeartbeatAfterIntervalOnlyWhenIdle(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J13 goal")
	h.pass() // J7 start #1 at t=0
	coord := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Settings.HeartbeatMinutes = 60
		s.Settings.ReviewRounds = 3
		s.Tasks = []flow.Task{
			{ID: "T0", Title: "feat: already merged", Done: &flow.Merged{MergedCommit: "m0"}},
			{ID: "T1", Title: "feat: in progress", LastRow: "N23", Attempts: []flow.Attempt{{BaseCommit: "b0", RunID: "w1"}}},
		}
	})

	// Working past heartbeat_minutes -> no heartbeat.
	h.srv.SetStatus(coord, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(70 * time.Minute)
	h.pass()
	if got := sendsTo(t, h.srv.Requests(), coord); len(got) != 0 {
		t.Fatalf("heartbeat sent while coordinator working: %q", got)
	}

	// Goes idle -> J13 fires with open task status and non-default setting.
	h.coordIdleWithStatus(coord, "idle")
	sends := sendsTo(t, h.srv.Requests(), coord)
	if len(sends) != 1 {
		t.Fatalf("sends after idle past heartbeat_minutes = %q, want 1", sends)
	}
	for _, want := range []string{"heartbeat", "1 open, 1 ended", "T1", "N23", "review_rounds 3"} {
		if !strings.Contains(sends[0], want) {
			t.Errorf("heartbeat wake missing %q:\n%s", want, sends[0])
		}
	}
	if strings.Contains(sends[0], "- T0") {
		t.Errorf("heartbeat listed ended task T0 as open:\n%s", sends[0])
	}

	// Take a turn (clears J9 silence), stay idle 59m -> no second heartbeat; at 60m -> second heartbeat.
	h.srv.SetStatus(coord, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(time.Minute)
	h.pass()
	h.coordIdleWithStatus(coord, "idle")
	h.now = h.now.Add(58 * time.Minute) // < 60m since last heartbeat
	h.pass()
	if len(sendsTo(t, h.srv.Requests(), coord)) != 1 {
		t.Fatalf("second heartbeat fired early: %d", len(sendsTo(t, h.srv.Requests(), coord)))
	}
	h.now = h.now.Add(2 * time.Minute) // >= 60m since last heartbeat
	h.pass()
	if len(sendsTo(t, h.srv.Requests(), coord)) != 2 || len(logRules(t, h.paths.Log(h.id), "J13")) != 2 {
		t.Fatalf("second heartbeat did not fire at interval: sends=%d j13=%d", len(sendsTo(t, h.srv.Requests(), coord)), len(logRules(t, h.paths.Log(h.id), "J13")))
	}
}

// TestOneCoordinatorAndOldProcessGroupGoneBeforeRestart verifies KB-COO-1,
// KB-COO-4, and KB-COO-12: a project never has two live coordinators, a
// replacement starts in the repo folder with live workers named in its handoff,
// and the old coordinator's whole process group is gone before the new one starts.
func TestOneCoordinatorAndOldProcessGroupGoneBeforeRestart(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newProjectHarness(t, "KB-COO-1/4/12 goal")
	h.pass() // J7 start #1
	coord1 := h.state().Project.RunID

	// Spawn a real process group (leader + background child) and bind its PGID to coord1 in hctest.
	cmd := exec.Command("sh", "-c", "sleep 60 & sleep 60 & wait")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	oldPGID := cmd.Process.Pid
	t.Cleanup(func() {
		_ = syscall.Kill(-oldPGID, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	// Reap the leader asynchronously so its zombie clears when killed.
	go func() { _ = cmd.Wait() }()

	// Attach oldPGID to coord1 and also inject a stray second coordinator terminal for the same project.
	cur, err := h.client.Get(ctx, coord1)
	if err != nil {
		t.Fatal(err)
	}
	cur.PID = &oldPGID
	h.srv.Add(cur)
	h.srv.Add(hc.Terminal{
		Address: "w1", Name: "w1", State: "live",
		Status: &hc.Status{App: "claude-code", State: "idle"},
		Labels: map[string]string{"sheepdog.project": h.id, "sheepdog.role": flow.RoleWorker, "sheepdog.task": "SHOP-1"},
	})
	h.srv.Add(hc.Terminal{
		Address: "coord-stray", Name: "coord-stray", State: "live",
		Labels: testCoordLabels(h.id, "run-stray"),
	})
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{
			ID: "SHOP-1", Title: "feat: auth",
			Attempts: []flow.Attempt{{BaseCommit: "b0", RunID: "w1"}},
		}}
		s.Project.Wakes = []flow.Wake{{Key: "worker_failed", Task: "SHOP-1", Why: "N23", Facts: "title auth", At: h.now}}
	})

	// Check KB-COO-12 and KB-COO-1 at the exact moment the replacement starts!
	realRepo, _ := filepath.EvalSymlinks(h.repo)
	var checkedReplacement bool
	h.srv.OnRun = func(term hc.Terminal, p hc.RunParams) {
		h.runs = append(h.runs, p)
		checkedReplacement = true
		if syscall.Kill(-oldPGID, 0) == nil {
			t.Errorf("KB-COO-12: old process group %d still alive when replacement coordinator started", oldPGID)
		}
		if p.Cwd != realRepo {
			t.Errorf("KB-COO-4: replacement cwd = %q, want repo folder %q", p.Cwd, realRepo)
		}
		if prompt := p.Argv[len(p.Argv)-1]; !strings.Contains(prompt, "w1 (SHOP-1 feat: auth)") {
			t.Errorf("KB-COO-4: replacement handoff missing live worker:\n%s", prompt)
		}
		list, lerr := h.client.List(ctx, false)
		var coords []string
		for _, lt := range list.Terminals {
			if lt.Labels["sheepdog.role"] == flow.RoleCoordinator {
				coords = append(coords, lt.Address)
			}
		}
		if lerr != nil || len(coords) != 1 || coords[0] != term.Address {
			t.Errorf("KB-COO-1: live coordinators at replacement start = %v (err=%v), want only [%s]", coords, lerr, term.Address)
		}
	}

	// Trigger J9 silence -> stops coord1 (and its whole process group + stray) -> next pass J7 starts replacement.
	h.coordIdleWithStatus(coord1, "idle") // J12 delivers wake
	h.now = h.now.Add(time.Minute)
	h.pass() // R17 sees idle status
	h.now = h.now.Add(29 * time.Minute)
	h.pass() // R20 -> PhaseIdle; J9 stops old coordinator & process group & stray
	if syscall.Kill(-oldPGID, 0) == nil {
		t.Fatalf("KB-COO-12: old process group %d survived J9 stop", oldPGID)
	}
	h.pass() // J7 starts replacement
	if !checkedReplacement {
		t.Fatal("replacement coordinator did not start")
	}
	// Owner kills coordinator -> past gap, exactly one replacement starts in repo folder.
	coord2 := h.state().Project.RunID
	if _, err := h.client.Kill(ctx, coord2); err != nil {
		t.Fatal(err)
	}
	checkedReplacement = false
	h.now = h.now.Add(10 * time.Minute)
	h.pass() // R33 + J7 replacement
	if !checkedReplacement || h.state().Project.RunID == "" || h.state().Project.RunID == coord2 {
		t.Fatalf("owner-killed coordinator not replaced cleanly: checked=%v runID=%q", checkedReplacement, h.state().Project.RunID)
	}
}

// TestJ9NeverStopsWorkingCoordinator verifies that once hc reports working
// after wake delivery, the J9 silence clock is cleared and neither a long
// working turn nor a machine sleep stops the coordinator.
func TestJ9NeverStopsWorkingCoordinator(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J9 working")
	h.pass() // J7 start #1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open"}}
		s.Project.Wakes = []flow.Wake{{Key: "worker_failed", Task: "T1", Why: "N23", Facts: "title x", At: h.now}}
	})
	h.coordIdleWithStatus(coord1, "idle") // J12 delivers wake, arms CoordWakeAt
	if h.state().Project.CoordWakeAt.IsZero() {
		t.Fatal("J12 did not arm CoordWakeAt")
	}

	// Coordinator starts a turn: hctest reports working -> clears CoordWakeAt.
	h.srv.SetStatus(coord1, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(15 * time.Second)
	h.pass()
	if !h.state().Project.CoordWakeAt.IsZero() {
		t.Fatalf("CoordWakeAt not cleared after coordinator reported working: %v", h.state().Project.CoordWakeAt)
	}

	// Long working turn past coordinator_silent_minutes (45m > 30m) with screen activity.
	for _, screen := range []string{"reading repo...", "running tests...", "writing plan..."} {
		h.now = h.now.Add(15 * time.Minute)
		h.srv.SetScreen(coord1, screen)
		h.pass()
	}
	if h.state().Project.RunID != coord1 || len(logRules(t, h.paths.Log(h.id), "J9")) != 0 || len(h.runs) != 1 {
		t.Fatalf("J9 stopped working coordinator: runID=%q runs=%d j9=%+v", h.state().Project.RunID, len(h.runs), logRules(t, h.paths.Log(h.id), "J9"))
	}

	// Machine sleep jump while working must not trigger J9 either.
	h.now = h.now.Add(2 * time.Hour)
	h.srv.SetScreen(coord1, "resumed after sleep")
	h.pass()
	if h.state().Project.RunID != coord1 || len(logRules(t, h.paths.Log(h.id), "J9")) != 0 {
		t.Fatalf("J9 stopped coordinator after machine sleep: runID=%q j9=%+v", h.state().Project.RunID, logRules(t, h.paths.Log(h.id), "J9"))
	}
}

// TestJ9DoesNotStopPlanlessCoordinatorWithoutWake verifies that a coordinator
// with no plan yet that finished a turn (e.g. waiting on the owner) is never
// stopped and restarted in a loop by J9 when no wakes were delivered.
func TestJ9DoesNotStopPlanlessCoordinatorWithoutWake(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J9 planless")
	h.pass() // J7 start #1 (no tasks yet)
	c1 := h.state().Project.RunID
	h.srv.SetStatus(c1, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(5 * time.Second)
	h.pass()
	h.coordIdleWithStatus(c1, "idle") // asked owner a question, waiting

	h.now = h.now.Add(30 * time.Minute)
	h.pass()
	h.now = h.now.Add(15 * time.Minute)
	h.pass()
	if h.state().Project.RunID != c1 || len(h.runs) != 1 || len(logRules(t, h.paths.Log(h.id), "J9")) != 0 {
		t.Fatalf("J9 stopped plan-less coordinator without delivered wake: runID=%q runs=%d j9=%+v", h.state().Project.RunID, len(h.runs), logRules(t, h.paths.Log(h.id), "J9"))
	}
}

// TestCoordinatorGreetsUntilThePlan: the greeting is in the prompt of every
// coordinator started before a plan is applied, and in none after it.
func TestCoordinatorGreetsUntilThePlan(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Add a greeting.")
	for i, want := range []bool{true, true, false} { // first start, restart without a plan, handoff with one
		if i > 0 {
			h.srv.Finish(h.state().Project.RunID, "killed")
			h.pass()
			h.now = h.now.Add(11 * time.Minute)
		}
		if i == 2 {
			h.edit(func(s *flow.State) { s.Tasks = []flow.Task{{ID: "T1", Title: "feat: greet"}} })
		}
		h.pass()
		if len(h.runs) != i+1 {
			t.Fatalf("start %d: %d coordinator runs", i+1, len(h.runs))
		}
		prompt := strings.Join(h.runs[i].Argv, "\n")
		if !strings.Contains(prompt, "Goal:\nAdd a greeting.") {
			t.Fatalf("start %d has no coordinator prompt:\n%s", i+1, prompt)
		}
		if got := strings.Contains(prompt, "Until the owner says start"); got != want {
			t.Errorf("start %d greets = %v, want %v:\n%s", i+1, got, want, prompt)
		}
	}
}

// TestNewGoalBeforeThePlanReachesTheCoordinator: a live coordinator that waits
// for the owner's start hears of a new goal, only of the newest one, and a
// stopped project hears of it in its next coordinator's prompt instead.
func TestNewGoalBeforeThePlanReachesTheCoordinator(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal one")
	h.pass() // J7
	coord := h.state().Project.RunID
	h.setCoordWorking(coord)
	start := func(goal string) {
		t.Helper()
		if err := h.eng.Start(h.repo, goal, 0); err != nil {
			t.Fatal(err)
		}
	}
	start("Goal two")
	h.coordIdleWithStatus(coord, "idle")
	if sends := sendsTo(t, h.srv.Requests(), coord); len(sends) != 1 || !strings.Contains(sends[0], "owner gave a new goal") || !strings.Contains(sends[0], "Goal two") {
		t.Fatalf("waiting coordinator got %q, want the new goal", sends)
	}
	h.completeWakeTurn(coord)
	h.coordIdleWithStatus(coord, "idle")
	if p := h.state().Project; p.NewGoal || len(p.Wakes)+len(p.CoordWakesInFlight) != 0 || p.RunID != coord {
		t.Fatalf("new goal not settled by the reply: %+v", p)
	}

	h.setCoordWorking(coord)
	start("Goal three")
	if err := h.eng.Stop(h.id); err != nil {
		t.Fatal(err)
	}
	start("Goal four") // the wake held for goal three must not outlive it
	if p := h.state().Project; len(p.Wakes) != 1 || !strings.Contains(p.Wakes[0].Facts, "Goal four") {
		t.Fatalf("held wakes after stop and start = %+v, want goal four's", p.Wakes)
	}
	if err := h.eng.Stop(h.id); err != nil {
		t.Fatal(err)
	}
	h.edit(func(s *flow.State) { s.Project.Wakes = nil })
	start("Goal five")
	if p := h.state().Project; p.NewGoal || len(p.Wakes) != 0 {
		t.Fatalf("stopped project with nothing held = %+v, want the goal in its next prompt only", p)
	}
}

// TestJ4KeepsNewGoalWhileTasksOpenUntilPlanApplied verifies that giving a new
// goal while tasks are still open keeps NewGoal until a new task is added, so
// J4 never finishes the project when the old tasks end.
func TestJ4KeepsNewGoalWhileTasksOpenUntilPlanApplied(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Goal 1")
	h.pass() // J7 start #1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: goal 1"}}
	})
	h.srv.SetStatus(coord1, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(5 * time.Second)
	h.pass()

	// Owner gives Goal 2 while T1 is still open.
	if err := h.eng.Start(h.repo, "Goal 2", 2); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(15 * time.Second)
	h.pass()
	if !h.state().Project.NewGoal {
		t.Fatal("NewGoal cleared while old task T1 was still open and no new plan was applied")
	}

	// T1 finishes -> J4 must NOT finish the project while Goal 2 is unplanned,
	// and the live coordinator receives the new_goal wake.
	h.edit(func(s *flow.State) {
		s.Tasks[0].Done = &flow.Merged{MergedCommit: "m1"}
	})
	h.coordIdleWithStatus(coord1, "idle")
	if j4 := logRules(t, h.paths.Log(h.id), "J4"); len(j4) != 0 || h.state().Project.RunID != coord1 || !h.state().Project.NewGoal {
		t.Fatalf("J4 finished project despite pending new goal: j4=%+v runID=%q newGoal=%v", j4, h.state().Project.RunID, h.state().Project.NewGoal)
	}
	if sends := sendsTo(t, h.srv.Requests(), coord1); len(sends) != 1 || !strings.Contains(sends[0], "Goal 2") {
		t.Fatalf("live coordinator wakes = %q, want 1 new_goal wake naming Goal 2", sends)
	}

	// Coordinator adds a task for Goal 2 -> clears NewGoal.
	h.edit(func(s *flow.State) {
		s.Tasks = append(s.Tasks, flow.Task{ID: "T2", Title: "feat: goal 2"})
	})
	h.now = h.now.Add(15 * time.Second)
	h.pass()
	if h.state().Project.NewGoal {
		t.Fatal("NewGoal still set after new task T2 was added")
	}

	// Once T2 also ends and coordinator finishes its wake turn and final journal, J4 finishes.
	h.edit(func(s *flow.State) {
		s.Tasks[1].Done = &flow.Merged{MergedCommit: "m2"}
	})
	h.completeWakeTurn(coord1)
	h.coordIdleWithStatus(coord1, "idle") // J4 asks final journal
	h.srv.SetStatus(coord1, &hc.Status{App: "claude-code", State: "working"})
	h.now = h.now.Add(5 * time.Second)
	h.pass()
	h.coordIdleWithStatus(coord1, "idle") // J4 stops coordinator
	h.now = h.now.Add(15 * time.Second)
	h.pass() // J4 logs finished
	if h.state().Project.RunID != "" || len(logRules(t, h.paths.Log(h.id), "J4")) != 3 {
		t.Fatalf("J4 did not finish after Goal 2 tasks ended: runID=%q j4=%+v", h.state().Project.RunID, logRules(t, h.paths.Log(h.id), "J4"))
	}
}

// TestJ6AndJ4LogOncePerChange verifies that J6 logs once when holding (gap or
// hourly cap, naming the allow time) and J4 logs once when finishing a project.
func TestJ6AndJ4LogOncePerChange(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "J6 log goal")
	h.pass() // start #1 at 10:00:00Z
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open"}}
	})

	// Gap hold: kill #1 at 10:02 -> 3 passes before 10:10 log J6 exactly once naming 10:10:00Z.
	h.srv.Finish(h.state().Project.RunID, "killed")
	h.now = h.now.Add(2 * time.Minute)
	h.pass()
	h.now = h.now.Add(time.Minute)
	h.pass()
	h.now = h.now.Add(time.Minute)
	h.pass()
	j6 := logRules(t, h.paths.Log(h.id), "J6")
	if len(j6) != 1 || j6[0].Decision != "waiting" || !strings.Contains(j6[0].Why, h.now.Add(6*time.Minute).Local().Format(time.RFC3339)) {
		t.Fatalf("J6 gap log = %+v, want 1 waiting line naming 10:10Z in local time", j6)
	}

	// Start #2 at 10:10, kill at 10:12, start #3 at 10:20, kill at 10:35 -> hourly cap until 11:00:00Z.
	h.now = h.now.Add(6 * time.Minute) // 10:10
	h.pass()                           // start #2
	h.srv.Finish(h.state().Project.RunID, "killed")
	h.now = h.now.Add(10 * time.Minute) // 10:20
	h.pass()                            // start #3
	h.srv.Finish(h.state().Project.RunID, "killed")
	h.now = h.now.Add(15 * time.Minute) // 10:35
	h.pass()
	h.now = h.now.Add(5 * time.Minute)
	h.pass()
	h.now = h.now.Add(5 * time.Minute)
	h.pass()
	j6 = logRules(t, h.paths.Log(h.id), "J6")
	if len(j6) != 2 || j6[1].Decision != "waiting" || !strings.Contains(j6[1].Why, h.now.Add(15*time.Minute).Local().Format(time.RFC3339)) {
		t.Fatalf("J6 hourly cap log = %+v, want 2nd waiting line naming 11:00Z in local time", j6)
	}

	// J4 finished when coordinator is already gone logs once across multiple passes.
	h2 := newProjectHarness(t, "J4 silent finish")
	h2.pass() // start #1
	h2.srv.Finish(h2.state().Project.RunID, "exited")
	h2.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: done", Done: &flow.Merged{MergedCommit: "m1"}}}
	})
	for range 3 {
		h2.now = h2.now.Add(time.Minute)
		h2.pass()
	}
	j4 := logRules(t, h2.paths.Log(h2.id), "J4")
	if len(j4) != 1 || j4[0].Decision != "finished" || !strings.Contains(j4[0].Why, "Finished") {
		t.Fatalf("J4 finished log = %+v, want 1 finished line", j4)
	}
}

// TestFinishedProjectWakesStartNoCoordinator verifies finding 11 (seq 236-238):
// after finishing through J4, base_red then base_green on new heads record no
// wake_coordinator@base_... act and hold no wake; a sweep notice holds a wake;
// passing for 2 * heartbeat_minutes keeps one run ever, empty RunID, no second
// J7 line, no heartbeat act, and J4 still "finished" logged once.
func TestFinishedProjectWakesStartNoCoordinator(t *testing.T) {
	t.Parallel()
	h := newGitProjectHarness(t, "Goal 1")
	h.pass() // J7 starts coord 1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: done", Done: &flow.Merged{MergedCommit: "m1"}}}
	})
	h.finishThroughJ4(coord1)
	if j4 := logRules(t, h.paths.Log(h.id), "J4"); len(j4) != 3 || j4[2].Decision != "finished" {
		t.Fatalf("J4 log lines at finish = %+v, want 3 ending in finished", j4)
	}

	// Base turns red, then green on a new head: no wake_coordinator@base_... act and no wake.
	redHead := commitBaseHead(t, h.repo, h.gh, "red1")
	writeCountedBaseRun(t, h.gh, 101, redHead, "failure")
	h.now = h.now.Add(15 * time.Second)
	h.pass()

	greenHead := commitBaseHead(t, h.repo, h.gh, "green1")
	writeCountedBaseRun(t, h.gh, 102, greenHead, "success")
	h.now = h.now.Add(15 * time.Second)
	h.pass()

	st := h.state()
	for _, a := range st.Project.Acts {
		if strings.HasPrefix(a.Key, flow.AskWake+"@base_") {
			t.Fatalf("base observer recorded wake act on finished project: %+v", a)
		}
	}
	if len(st.Project.Wakes) != 0 {
		t.Fatalf("base red/green on finished project held wakes: %+v", st.Project.Wakes)
	}

	// A sweep notice holds a wake after the finish; passing for 2 * heartbeat_minutes
	// must never start a coordinator or fire a heartbeat.
	gitIn(t, h.repo, "branch", "task/orphan-after-finish")
	h.now = h.now.Add(time.Duration(st.Settings.SweepMinutes+1) * time.Minute)
	h.pass()

	hasSweepWake := false
	for _, w := range h.state().Project.Wakes {
		if strings.HasPrefix(w.Key, "sweep@") {
			hasSweepWake = true
		}
	}
	if !hasSweepWake {
		t.Fatalf("expected sweep notice to hold a wake: %+v", h.state().Project.Wakes)
	}

	hb := time.Duration(st.Settings.HeartbeatMinutes) * time.Minute
	for range 2 {
		h.now = h.now.Add(hb)
		h.pass()
	}

	st = h.state()
	if len(h.runs) != 1 || st.Project.RunID != "" {
		t.Fatalf("finished project restarted coordinator: runs=%d runID=%q", len(h.runs), st.Project.RunID)
	}
	if j7 := logRules(t, h.paths.Log(h.id), "J7"); len(j7) != 1 {
		t.Fatalf("J7 log lines = %+v, want only the initial start", j7)
	}
	for _, a := range st.Project.Acts {
		if a.Key == flow.AskHeartbeat || strings.HasPrefix(a.Key, flow.AskHeartbeat+"@") {
			t.Fatalf("finished project recorded heartbeat act: %+v", a)
		}
	}
	if j13 := logRules(t, h.paths.Log(h.id), "J13"); len(j13) != 0 {
		t.Fatalf("J13 log lines on finished project = %+v, want none", j13)
	}
	if j4 := logRules(t, h.paths.Log(h.id), "J4"); len(j4) != 3 || j4[2].Decision != "finished" || !strings.Contains(j4[2].Why, "Finished") {
		t.Fatalf("J4 log lines after wakes = %+v, want 3 ending in single Finished line", j4)
	}
}

// TestFinishedSurvivesStoppingAlert verifies finding 11 (round 1 probe 4 and
// round 3 note): the finished fact survives a stopping alert (J3 clears
// WaitKey) and subsequent base_green / held wakes still start no coordinator;
// "finished" is logged once before the alert and once after the alert clears
// (not repeated per pass, and not suppressed across an alert episode).
func TestFinishedSurvivesStoppingAlert(t *testing.T) {
	t.Parallel()
	h := newGitProjectHarness(t, "Goal 1")
	diskPct := 20
	h.eng.diskRead = func(context.Context, string) DiskReading {
		return DiskReading{Volume: "/test", UsedPercent: diskPct, Known: true}
	}
	h.pass() // J7 starts coord 1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: done", Done: &flow.Merged{MergedCommit: "m1"}}}
	})
	h.finishThroughJ4(coord1)

	countFinished := func() int {
		n := 0
		for _, l := range logRules(t, h.paths.Log(h.id), "J4") {
			if l.Decision == "finished" {
				n++
			}
		}
		return n
	}
	if got := countFinished(); got != 1 {
		t.Fatalf("finished log lines before alert = %d, want 1", got)
	}

	// Hold a sweep wake and raise a stopping alert (disk full -> J3 clears WaitKey).
	gitIn(t, h.repo, "branch", "task/orphan-during-alert")
	diskPct = 99
	h.now = h.now.Add(time.Duration(h.state().Settings.SweepMinutes+1) * time.Minute)
	h.pass()
	if !h.state().Project.HasAlert(flow.AlertDisk) {
		t.Fatalf("expected stopping disk alert to be raised: %+v", h.state().Project.Alerts)
	}

	// Clear the stopping alert, then observe base_red -> base_green and pass twice.
	diskPct = 20
	h.now = h.now.Add(time.Minute)
	h.pass()
	if h.state().Project.HasAlert(flow.AlertDisk) {
		t.Fatalf("disk alert did not clear: %+v", h.state().Project.Alerts)
	}

	redHead := commitBaseHead(t, h.repo, h.gh, "red1")
	writeCountedBaseRun(t, h.gh, 101, redHead, "failure")
	h.now = h.now.Add(time.Minute)
	h.pass()
	greenHead := commitBaseHead(t, h.repo, h.gh, "green1")
	writeCountedBaseRun(t, h.gh, 102, greenHead, "success")
	h.now = h.now.Add(time.Duration(h.state().Settings.CoordinatorGapMinutes+1) * time.Minute)
	h.pass()
	h.pass()

	if len(h.runs) != 1 || h.state().Project.RunID != "" {
		t.Fatalf("finished project restarted after stopping alert cleared: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
	}
	if j7 := logRules(t, h.paths.Log(h.id), "J7"); len(j7) != 1 {
		t.Fatalf("J7 log lines after stopping alert = %+v, want 1", j7)
	}
	if got := countFinished(); got != 2 {
		t.Fatalf("finished log lines across 1 alert episode = %d, want 2 (once before alert, once after alert cleared)", got)
	}
}

// TestQuotaEndedCoordinatorRestartsBeforeFinish pins finding 11 (round 1 probe 1):
// when the coordinator ends by EndQuota with a wake put back while the last task
// is still open and that task then merges, J7 restarts the coordinator, J12
// delivers the wake, and J4 asks for the final journal line before finishing.
func TestQuotaEndedCoordinatorRestartsBeforeFinish(t *testing.T) {
	t.Parallel()
	h := newProjectHarness(t, "Quota before finish")
	h.pass() // J7 starts coord 1
	coord1 := h.state().Project.RunID
	h.edit(func(s *flow.State) {
		s.Tasks = []flow.Task{{ID: "T1", Title: "feat: open", Parked: true}}
		s.Project.Wakes = []flow.Wake{{Key: "worker_note", Task: "T1", Why: "review note", Facts: "note body", At: h.now}}
	})

	// J12 delivers the wake to coord 1 (moving it to CoordWakesInFlight).
	h.coordIdleWithStatus(coord1, "idle")

	// Coord 1 ends by quota; reconcileCoordWakes puts the wake back.
	h.srv.Finish(coord1, "exited")
	h.edit(func(s *flow.State) {
		s.Project.Run.State = flow.PhaseEnded
		s.Project.Run.Result = flow.EndQuota
	})
	h.now = h.now.Add(15 * time.Second)
	h.pass()
	if st := h.state(); st.Project.RunID != "" || len(st.Project.Wakes) != 1 || st.Project.Wakes[0].Key != "worker_note" {
		t.Fatalf("after quota end: runID=%q wakes=%+v, want empty runID and put-back worker_note wake", st.Project.RunID, st.Project.Wakes)
	}

	// The last task merges before the restart gap expires.
	h.edit(func(s *flow.State) {
		s.Tasks[0].Done = &flow.Merged{MergedCommit: "m1"}
	})
	h.now = h.now.Add(time.Duration(h.state().Settings.CoordinatorGapMinutes+1) * time.Minute)
	h.pass() // J7 starts coord 2

	coord2 := h.state().Project.RunID
	if len(h.runs) != 2 || coord2 == "" || coord2 == coord1 {
		t.Fatalf("quota-ended coordinator with put-back wake did not restart: runs=%d runID=%q", len(h.runs), coord2)
	}

	// Coord 2 goes idle -> J12 delivers the put-back wake -> completes it -> J4 asks final_journal.
	h.coordIdleWithStatus(coord2, "idle")
	h.completeWakeTurn(coord2)
	h.coordIdleWithStatus(coord2, "idle")

	sends := sendsTo(t, h.srv.Requests(), coord2)
	if len(sends) != 2 || !strings.Contains(sends[0], "note body") || !strings.Contains(strings.ToLower(sends[1]), "final journal") {
		t.Fatalf("coord2 sends = %q, want put-back wake then final journal", sends)
	}
	if j7 := logRules(t, h.paths.Log(h.id), "J7"); len(j7) != 2 {
		t.Fatalf("J7 log lines = %+v, want 2", j7)
	}
	if j12 := logRules(t, h.paths.Log(h.id), "J12"); len(j12) < 2 {
		t.Fatalf("J12 log lines = %+v, want >= 2 (deliver to coord1 and coord2)", j12)
	}
	if j4 := logRules(t, h.paths.Log(h.id), "J4"); len(j4) != 1 || j4[0].Decision != "asked coordinator for final journal line" {
		t.Fatalf("J4 log lines = %+v, want 1 final_journal line", j4)
	}
}

// TestFinishedProjectReopen pins finding 11's reopen contract:
// Start with a different goal launches one coordinator and delivers a wake held
// since the finish; Start with the same goal and a held wake launches one
// coordinator then finishes again; Start with the same goal and no wake starts
// no coordinator.
func TestFinishedProjectReopen(t *testing.T) {
	t.Parallel()

	t.Run("different_goal_delivers_held_wake", func(t *testing.T) {
		t.Parallel()
		h := newProjectHarness(t, "Goal 1")
		h.pass() // J7 starts coord 1
		coord1 := h.state().Project.RunID
		h.edit(func(s *flow.State) {
			s.Tasks = []flow.Task{{ID: "T1", Title: "feat: done", Done: &flow.Merged{MergedCommit: "m1"}}}
		})
		h.finishThroughJ4(coord1)

		// Record a wake held since the finish, then reopen with a different goal.
		h.edit(func(s *flow.State) {
			s.Project.Wakes = []flow.Wake{{Key: "sweep@leftover", Why: "leftover branch", Facts: "branch task/leftover", At: h.now}}
		})
		if err := h.eng.Start(h.repo, "Goal 2", 2); err != nil {
			t.Fatal(err)
		}
		h.now = h.now.Add(15 * time.Second)
		h.pass() // J7 starts coord 2

		coord2 := h.state().Project.RunID
		if len(h.runs) != 2 || coord2 == "" || coord2 == coord1 {
			t.Fatalf("different goal did not start coordinator: runs=%d runID=%q", len(h.runs), coord2)
		}
		h.coordIdleWithStatus(coord2, "idle") // J12 delivers held wake in first batch
		sends := sendsTo(t, h.srv.Requests(), coord2)
		if len(sends) != 1 || !strings.Contains(sends[0], "branch task/leftover") {
			t.Fatalf("coord2 first batch = %q, want 1 send containing held wake", sends)
		}
	})

	t.Run("same_goal_with_held_wake", func(t *testing.T) {
		t.Parallel()
		h := newProjectHarness(t, "Goal 1")
		h.pass() // J7 starts coord 1
		coord1 := h.state().Project.RunID
		h.edit(func(s *flow.State) {
			s.Tasks = []flow.Task{{ID: "T1", Title: "feat: done", Done: &flow.Merged{MergedCommit: "m1"}}}
		})
		h.finishThroughJ4(coord1)

		h.edit(func(s *flow.State) {
			s.Project.Wakes = []flow.Wake{{Key: "sweep@leftover", Why: "leftover branch", Facts: "branch task/leftover", At: h.now}}
		})
		if err := h.eng.Start(h.repo, "Goal 1", 2); err != nil {
			t.Fatal(err)
		}
		h.now = h.now.Add(15 * time.Second)
		h.pass() // J7 starts coord 2

		coord2 := h.state().Project.RunID
		if len(h.runs) != 2 || coord2 == "" || coord2 == coord1 {
			t.Fatalf("same goal with held wake did not start coordinator: runs=%d runID=%q", len(h.runs), coord2)
		}
		h.coordIdleWithStatus(coord2, "idle") // J12 delivers held wake
		h.completeWakeTurn(coord2)
		h.finishThroughJ4(coord2)
		if len(h.runs) != 2 || h.state().Project.RunID != "" {
			t.Fatalf("same goal with held wake did not finish again: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
		}
	})

	t.Run("same_goal_no_held_wake", func(t *testing.T) {
		t.Parallel()
		h := newProjectHarness(t, "Goal 1")
		h.pass() // J7 starts coord 1
		coord1 := h.state().Project.RunID
		h.edit(func(s *flow.State) {
			s.Tasks = []flow.Task{{ID: "T1", Title: "feat: done", Done: &flow.Merged{MergedCommit: "m1"}}}
		})
		h.finishThroughJ4(coord1)

		// 14.4 (design.md 6): a same-goal start on a finished project with no held wake is refused.
		if err := h.eng.Start(h.repo, "Goal 1", 2); err == nil {
			t.Fatal("same-goal start on a finished project was accepted, want a refusal")
		}
		h.now = h.now.Add(15 * time.Second)
		h.pass()
		h.now = h.now.Add(15 * time.Second)
		h.pass()
		if len(h.runs) != 1 || h.state().Project.RunID != "" {
			t.Fatalf("same goal with no held wake started a coordinator: runs=%d runID=%q", len(h.runs), h.state().Project.RunID)
		}
	})
}
