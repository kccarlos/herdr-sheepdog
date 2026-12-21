package factory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
)

// Engine-level tests for the worker watch (design.md 4.4, O38). Turn ends
// come from hc status events (R8/R17 working, then idle past
// idle_grace_seconds: R20), never from setting LastTurnEnd by hand. Ids,
// paths and texts are invented; only the timings, rule ids and refusal codes
// follow the two stalls of 2026-12-08.

// watchRig is the landing task with one clock the test owns and the worker
// tokens the engine hands out at each launch.
type watchRig struct {
	*landing
	day  time.Time
	now  time.Time
	mu   sync.Mutex
	toks map[string]string // worker terminal address -> SHEEPDOG_RUN_TOKEN
}

// newWatchRig starts the landing at hh:mm. With engineWorker the fixture's
// adopted worker (it has no run id) is gone before the first pass, so every
// worker run in the test is one the engine launched.
func newWatchRig(t *testing.T, hh, mm int, engineWorker bool) *watchRig {
	t.Helper()
	l := newLanding(t).withTokens()
	day := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	r := &watchRig{landing: l, day: day, now: day.Add(time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute), toks: map[string]string{}}
	prev := l.srv.OnRun
	l.srv.OnRun = func(term hc.Terminal, p hc.RunParams) {
		prev(term, p)
		if p.Labels["sheepdog.role"] == flow.RoleWorker {
			r.mu.Lock()
			r.toks[term.Address] = p.Env["SHEEPDOG_RUN_TOKEN"]
			r.mu.Unlock()
		}
	}
	l.eng.Now = func() time.Time { return r.now }
	l.edit(func(s *flow.State) { s.Settings.BuildHours = flow.BuildHoursMax }) // N14 is not this test's business
	if engineWorker {
		l.srv.Finish(l.worker, "killed")
		l.edit(func(s *flow.State) { s.Tasks[0].Attempts[0].RunID, s.Tasks[0].Attempts[0].Run = "", nil })
	}
	return r
}

func (r *watchRig) token(addr string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.toks[addr]
}

func (r *watchRig) attempt() flow.Attempt { return r.state().Tasks[0].Attempts[0] }

// passAt moves the clock to hh:mm (never back) and runs one pass.
func (r *watchRig) passAt(hh, mm int) {
	r.t.Helper()
	at := r.day.Add(time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute)
	if at.Before(r.now) {
		r.t.Fatalf("setup: clock would go back from %s to %s", r.now.Format("15:04:05"), at.Format("15:04:05"))
	}
	r.now = at
	r.pass()
}

// turn is one worker turn told by hc: status working (a pass), what the
// worker does in the turn, its screen, then status idle and a pass after
// idle_grace_seconds, where R20 ends the turn.
func (r *watchRig) turn(screen string, during func()) {
	r.t.Helper()
	w := r.attempt().RunID
	if w == "" {
		r.t.Fatal("setup: no worker run for a turn")
	}
	r.now = r.now.Add(5 * time.Second)
	setTerminalStatusAt(r.t, r.srv, r.client, w, "working", r.now)
	r.pass()
	if during != nil {
		during()
	}
	if screen != "" {
		r.srv.SetScreen(w, screen)
	}
	r.now = r.now.Add(5 * time.Second)
	setTerminalStatusAt(r.t, r.srv, r.client, w, "idle", r.now)
	r.pass()
	r.now = r.now.Add(time.Duration(r.state().Settings.IdleGraceSeconds+5) * time.Second)
	r.pass()
}

// idleTurn is a turn that must end with the run idle and a turn end
// recorded by R20 at the current clock.
func (r *watchRig) idleTurn(screen string, during func()) {
	r.t.Helper()
	r.turn(screen, during)
	if run := r.attempt().Run; run == nil || run.State != flow.PhaseIdle || !run.LastTurnEnd.Equal(r.now) {
		r.t.Fatalf("setup: turn at %s did not end through R20: run=%+v", r.now.Format("15:04:05"), run)
	}
}

// watchActs are the open attempt's done acts whose key starts with prefix.
func (r *watchRig) watchActs(prefix string) []string {
	var out []string
	for _, a := range r.attempt().Acts {
		if a.Result == "done" && strings.HasPrefix(a.Key, prefix) {
			out = append(out, a.Key)
		}
	}
	return out
}

// nudgeSends are the messages to any worker run that name report ask: the
// nudges (no tell names it).
func (r *watchRig) nudgeSends(addrs ...string) []string {
	var out []string
	for _, a := range addrs {
		for _, s := range sendsTo(r.t, r.srv.Requests(), a) {
			if strings.Contains(s, "report ask") {
				out = append(out, s)
			}
		}
	}
	return out
}

func (r *watchRig) wake(key string) *flow.Wake {
	for _, w := range r.state().Project.Wakes {
		if w.Task == "T1" && w.Key == key {
			return &w
		}
	}
	return nil
}

func watchKeys(verb, tip, run string, n int) string {
	return fmt.Sprintf("%s@%s@%s@%d", verb, tip, run, n)
}

// expectWatch checks the nudge and wake acts so far, in order.
func (r *watchRig) expectWatch(when string, nudges, wakes []string) {
	r.t.Helper()
	if got := r.watchActs("nudge_worker@"); !slices.Equal(got, nudges) {
		r.t.Errorf("%s: nudge acts = %v, want %v", when, got, nudges)
	}
	if got := r.watchActs("wake_coordinator@worker_ignored@"); !slices.Equal(got, wakes) {
		r.t.Errorf("%s: worker_ignored wake acts = %v, want %v", when, got, wakes)
	}
}

// checkWake checks the held wake for key: its why names the row and the ways
// out, and its facts carry the worker's last screen lines (LastChat).
func (r *watchRig) checkWake(key, row, screen string) {
	r.t.Helper()
	w := r.wake(strings.TrimPrefix(key, "wake_coordinator@"))
	if w == nil {
		r.t.Errorf("no held wake %s; wakes = %+v", key, r.state().Project.Wakes)
		return
	}
	if n := strings.Count(w.Why, row); n != 1 {
		r.t.Errorf("wake %s why %q names %s %d times, want once", key, w.Why, row, n)
	}
	for _, s := range []string{"idle", "say", "send-back", "plan amend", "park", "drop"} {
		if !strings.Contains(w.Why, s) {
			r.t.Errorf("wake %s why %q does not name %q", key, w.Why, s)
		}
	}
	if !strings.Contains(w.Facts, screen) {
		r.t.Errorf("wake %s facts %q do not carry the worker's screen line %q", key, w.Facts, screen)
	}
}

// checkNudge checks the newest nudge text: the report command, report ask,
// that a question in the reply reaches nobody, and the row's own needles.
func (r *watchRig) checkNudge(addr string, needles ...string) {
	r.t.Helper()
	ns := r.nudgeSends(addr)
	if len(ns) == 0 {
		r.t.Errorf("no nudge sent to worker %s", addr)
		return
	}
	last := ns[len(ns)-1]
	for _, s := range append([]string{"factory report ready", "factory report ask", "reaches nobody"}, needles...) {
		if !strings.Contains(last, s) {
			r.t.Errorf("nudge %q does not name %q", last, s)
		}
	}
}

// TestWorkerWatchNudgeHeldDuringHCOutage: nudge_worker is an hc verb, held
// (not counted as a failure) while hc is unavailable, like the tells
// (section 8, O38: actOutage's list).
func TestWorkerWatchNudgeHeldDuringHCOutage(t *testing.T) {
	t.Parallel()
	if !actOutage("nudge_worker", flow.Facts{HCUnavailable: true}, errors.New("terminal.send: connection refused")) {
		t.Error("actOutage(nudge_worker, hc unavailable) = false, want held")
	}
	if actOutage("nudge_worker", flow.Facts{}, errors.New("terminal.send: connection refused")) {
		t.Error("actOutage(nudge_worker, hc available) = true, want a counted failure")
	}
}

// TestWorkerWatchReplayFindingsIgnored replays stall 1: round 1 findings told
// and rejected at one H; round 3 findings told at the same H at 03:10; the
// worker ends its turn idle on a plain-text question. One nudge, then one
// wake carrying its screen lines, both within two ignored turns of 03:10 and
// not used up by round 1; each later coordinator say that is ignored for two
// turns wakes the coordinator once more (O38).
func TestWorkerWatchReplayFindingsIgnored(t *testing.T) {
	t.Parallel()
	r := newWatchRig(t, 1, 0, true)
	c1 := r.c1
	r.edit(func(s *flow.State) {
		s.Tasks[0].Attempts[0].Rounds = []flow.Round{{N: 1, Kind: flow.RoundFull, Head: c1, Verdict: flow.VerdictChanges, Majors: 2, ReportPath: "/r/T1-round-1.md"}}
	})
	r.pass() // 01:00 N22: run A starts; round 1 findings held on the starting run (R26)
	a := r.attempt()
	runA, addrA := "", a.RunID
	if a.Run != nil {
		runA = a.Run.ID
	}
	tokA := r.token(addrA)
	if runA == "" || addrA == "" || tokA == "" || !flow.Done(a.Acts, "tell_worker_findings@1") {
		t.Fatalf("setup: after 01:00 run=%+v acts=%+v token set=%v, want run A started and round 1 told", a.Run, a.Acts, tokA != "")
	}
	r.turn("", nil) // first idle: R18 delivers round 1, the run works again

	// 01:05 the worker rejects round 1 and goes idle. Rounds 2 (pass) and 3
	// (changes, same H) come from reviewers in between: seeded, they are not
	// the watch's business, so no pass runs until 03:10.
	r.now = r.day.Add(time.Hour + 5*time.Minute)
	setTerminalStatusAt(t, r.srv, r.client, addrA, "working", r.now)
	r.pass()
	r.report(tokA, "ready", `{"head":"`+c1+`","reject":"finding 1 is about code this task does not touch"}`, "")
	r.now = r.now.Add(time.Minute)
	setTerminalStatusAt(t, r.srv, r.client, addrA, "idle", r.now)
	r.edit(func(s *flow.State) {
		at := &s.Tasks[0].Attempts[0]
		at.Rounds = append(at.Rounds,
			flow.Round{N: 2, Kind: flow.RoundFull, Head: c1, Verdict: flow.VerdictPass},
			flow.Round{N: 3, Kind: flow.RoundFull, Head: c1, Verdict: flow.VerdictChanges, Majors: 1, ReportPath: "/r/T1-round-3.md"})
		at.Review = nil
	})
	r.passAt(3, 10) // N22 tells round 3 at the same H
	if !slices.ContainsFunc(sendsTo(t, r.srv.Requests(), addrA), func(s string) bool { return strings.Contains(s, "/r/T1-round-3.md") }) {
		r.now = r.now.Add(30 * time.Second)
		r.pass() // a tell held while the run still read working goes at the idle tick (R18)
	}
	if !flow.Done(r.attempt().Acts, "tell_worker_findings@3") ||
		!slices.ContainsFunc(sendsTo(t, r.srv.Requests(), addrA), func(s string) bool { return strings.Contains(s, "/r/T1-round-3.md") }) {
		t.Fatalf("setup: round 3 findings not delivered at 03:10: acts=%+v", r.attempt().Acts)
	}

	question := "Should I keep the old parse name as an alias too?"
	r.idleTurn("Round 3 asks to split parse().\n"+question+"\n> ", nil) // ignored turn 1 ends ~03:10
	r.passAt(3, 21)
	r.expectWatch("03:21, inside quiet_minutes", nil, nil)
	r.passAt(3, 32)
	n2 := watchKeys("nudge_worker", c1, runA, 2)
	r.expectWatch("03:32, first ignored turn of round 3", []string{n2}, nil)
	r.checkNudge(addrA, "/r/T1-round-3.md")

	reply := "I will wait for an answer about the alias."
	r.idleTurn(reply+"\n> ", nil) // ignored turn 2 (after the nudge)
	r.passAt(3, 43)
	r.expectWatch("03:43, reply inside quiet_minutes", []string{n2}, nil)
	r.passAt(3, 54)
	w2 := watchKeys("wake_coordinator@worker_ignored", c1, runA, 2)
	r.expectWatch("03:54, second ignored turn", []string{n2}, []string{w2})
	r.checkWake(w2, "N22", reply)

	// More idle turns and passes in the same episode: nothing repeats.
	r.now = r.day.Add(4*time.Hour + 30*time.Minute)
	r.idleTurn("Still waiting.\n> ", nil)
	r.passAt(5, 0)
	r.passAt(6, 30)
	r.expectWatch("06:30, same episode", []string{n2}, []string{w2})
	if got := len(r.nudgeSends(addrA)); got != 1 {
		t.Errorf("06:30: %d nudges sent, want 1", got)
	}

	// 07:19 and 13:09: each coordinator say starts an episode; ignored for
	// two turns, each wakes the coordinator once more.
	nudges, wakes := []string{n2}, []string{w2}
	for i, at := range [][2]int{{7, 19}, {13, 9}} {
		r.now = r.day.Add(time.Duration(at[0])*time.Hour + time.Duration(at[1])*time.Minute)
		r.report("tok-coord", "task", `{"action":"say","task":"T1","why":"Keep the old name as an alias, commit and report ready."}`, "")
		r.idleTurn(fmt.Sprintf("Noted (%d). Waiting.\n> ", i+1), nil)
		r.passAt(at[0], at[1]+22)
		n := watchKeys("nudge_worker", c1, runA, 3+i)
		nudges = append(nudges, n)
		r.expectWatch(fmt.Sprintf("say %d, first ignored turn", i+1), nudges, wakes)
		last := fmt.Sprintf("Still waiting after say %d.", i+1)
		r.idleTurn(last+"\n> ", nil)
		r.passAt(at[0], at[1]+45)
		w := watchKeys("wake_coordinator@worker_ignored", c1, runA, 3+i)
		wakes = append(wakes, w)
		r.expectWatch(fmt.Sprintf("say %d, second ignored turn", i+1), nudges, wakes)
		r.checkWake(w, "N22", last)
	}
	if got := len(r.nudgeSends(addrA)); got != 3 {
		t.Errorf("end: %d nudges sent, want 3 (one per episode)", got)
	}
}

// TestWorkerWatchReplayConflictRestarts replays stall 2: the N32 tell is held
// at R36 for a stopped worker at 08:33, run A starts at 08:34 with it, and its
// ready is refused nothing_new (the tip does not move). Run A gets one nudge
// and one wake within two ignored turns; later refusals, and one N38 pass,
// repeat nothing; after a slot-yield stop at a ci row, run B (a new episode)
// may wake the coordinator once more (accepted, 4.4).
func TestWorkerWatchReplayConflictRestarts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newWatchRig(t, 8, 0, false)
	c1 := r.c1
	conflictView := `{"number":7,"state":"OPEN","headRefOid":"` + c1 + `","mergeable":"CONFLICTING","statusCheckRollup":` + greenRollup + `,"baseRefName":"main"}`
	writeGHFile(t, r.gh, "view.json", conflictView)
	r.srv.Finish(r.worker, "killed") // the earlier worker is gone: the tell must be held

	r.passAt(8, 33) // R33 ends it; N32 tells; R36 holds the tell on the task
	if a := r.attempt(); !flow.Done(a.Acts, "tell_worker_conflict@"+c1) || len(a.Held) != 1 || !strings.Contains(a.Held[0], "conflicts with the base") ||
		len(logRules(t, r.paths.Log(r.id), "R36")) == 0 {
		t.Fatalf("setup: 08:33 acts=%+v held=%q, want the conflict tell done and held at R36", a.Acts, a.Held)
	}
	r.passAt(8, 34) // back-off over: run A starts with the held tell
	a := r.attempt()
	runA, addrA, restarts := "", a.RunID, a.Restarts
	if a.Run != nil {
		runA = a.Run.ID
	}
	tokA := r.token(addrA)
	if runA == "" || addrA == "" || tokA == "" || len(a.Held) != 0 {
		t.Fatalf("setup: 08:34 run=%+v held=%q, want run A started with the held tell", a.Run, a.Held)
	}
	refused := "Refused (nothing_new): The worktree has no commit ahead of the current head."
	refuse := func(tok string) func() {
		return func() {
			r.report(tok, "ready", `{"head":"`+c1+`","touched":"x.go","skipped":""}`, "nothing_new")
		}
	}

	r.now = r.day.Add(8*time.Hour + 35*time.Minute + 50*time.Second)
	r.idleTurn(refused+"\n> ", refuse(tokA)) // 08:36 ignored turn 1
	r.passAt(8, 46)
	r.expectWatch("08:46, inside quiet_minutes", nil, nil)
	r.passAt(8, 57)
	nA := watchKeys("nudge_worker", c1, runA, 1)
	r.expectWatch("08:57, run A first ignored turn", []string{nA}, nil)
	r.checkNudge(addrA, "git fetch origin && git merge --no-edit origin/main")

	r.idleTurn(refused+"\n> ", refuse(tokA)) // ignored turn 2
	r.passAt(9, 8)
	r.expectWatch("09:08, reply inside quiet_minutes", []string{nA}, nil)
	r.passAt(9, 19)
	wA := watchKeys("wake_coordinator@worker_ignored", c1, runA, 1)
	r.expectWatch("09:19, run A second ignored turn", []string{nA}, []string{wA})
	r.checkWake(wA, "N32", "nothing_new")

	for _, at := range [][2]int{{11, 54}, {12, 12}} {
		r.now = r.day.Add(time.Duration(at[0])*time.Hour + time.Duration(at[1])*time.Minute)
		r.idleTurn(refused+"\n> ", refuse(tokA))
		r.passAt(at[0], at[1]+25)
	}
	r.expectWatch("12:37, later refusals of run A", []string{nA}, []string{wA})

	// 12:40 one pass at N38 (base red under main_red_minutes: holds, asks
	// nothing). The base observer's red spell is simulated in state.json.
	writeGHFile(t, r.gh, "view.json", `{"number":7,"state":"OPEN","headRefOid":"`+c1+`","mergeable":"MERGEABLE","statusCheckRollup":`+greenRollup+`,"baseRefName":"main"}`)
	writeGHFile(t, r.gh, "compare.json", `{"behind_by":1}`)
	r.edit(func(s *flow.State) { s.Project.Base = &flow.BaseState{Red: true, Since: r.now} })
	r.passAt(12, 40)
	if row := r.state().Tasks[0].LastRow; row != "N38" {
		t.Fatalf("setup: 12:40 row %s, want one N38 pass", row)
	}
	writeGHFile(t, r.gh, "view.json", conflictView)
	writeGHFile(t, r.gh, "compare.json", `{"behind_by":0}`)
	r.edit(func(s *flow.State) { s.Project.Base = nil })
	r.passAt(12, 41)
	if row := r.state().Tasks[0].LastRow; row != "N32" {
		t.Fatalf("setup: 12:41 row %s, want N32 again", row)
	}
	r.now = r.day.Add(13*time.Hour + 10*time.Minute)
	r.idleTurn(refused+"\n> ", refuse(tokA)) // 13:11
	r.passAt(13, 25)
	r.expectWatch("13:25, after the N38 pass", []string{nA}, []string{wA})

	// 13:26 slot yield at a ci row: mergeable unknown for one pass (N36),
	// max_running 1, and T2 needs its worker restarted: T1's idle worker is
	// stopped (stopped, not counted).
	wt2, br2, c2 := makeSlotWorktree(t, ctx, r.paths, r.repo, r.id, "T2", "t2.go")
	writeOpenPRView(t, r.gh, 8, c2, greenRollup)
	writeGHFile(t, r.gh, "view.json", `{"number":7,"state":"OPEN","headRefOid":"`+c1+`","mergeable":"UNKNOWN","statusCheckRollup":`+greenRollup+`,"baseRefName":"main"}`)
	ended := r.now.Add(-time.Hour)
	r.edit(func(s *flow.State) {
		s.Settings.MaxRunning = 1
		s.Tasks = append(s.Tasks, flow.Task{ID: "T2", Title: "feat: t2", EstimateLines: 50, Attempts: []flow.Attempt{{
			SizeCap: 100, BaseCommit: s.Tasks[0].Attempts[0].BaseCommit, Branch: br2, Worktree: wt2, PR: 8,
			Run:     &flow.RunRecord{Role: flow.RoleWorker, CLI: "claude", Address: "worker-t2-gone", State: flow.PhaseEnded, Result: flow.EndExited, EndedAt: ended},
			Ready:   []flow.Ready{{Head: c2}},
			Rounds:  []flow.Round{{N: 1, Kind: flow.RoundFull, Head: c2, Verdict: flow.VerdictChanges, Majors: 1, ReportPath: "/r/T2-round-1.md"}},
			Accepts: []flow.Accept{},
			Acts:    []flow.Act{{Key: flow.AskStartWorker, Result: "done", At: ended.Add(-time.Minute)}, {Key: "tell_worker_findings@1", Result: "done", At: ended.Add(-time.Minute)}},
		}}})
	})
	r.passAt(13, 26)
	if a := r.attempt(); a.Run == nil || a.Run.State != flow.PhaseEnded || a.Run.Result != flow.EndStopped || r.state().Tasks[0].LastRow != "N36" {
		t.Fatalf("setup: 13:26 T1 row %s run %+v, want N36 with the worker stopped by the slot yield", r.state().Tasks[0].LastRow, a.Run)
	}
	r.now = r.now.Add(15 * time.Second)
	r.pass() // T2 gets the slot
	r.report("tok-coord", "task", `{"action":"park","task":"T2","why":"make room for T1"}`, "")
	writeGHFile(t, r.gh, "view.json", conflictView)
	for i := 0; i < 4 && r.attempt().RunID == ""; i++ {
		r.now = r.now.Add(10 * time.Second)
		r.pass() // T2's runs stop (N3); T1 at N32 resumes as run B on the freed slot
	}
	a = r.attempt()
	runB, addrB := "", a.RunID
	if a.Run != nil {
		runB = a.Run.ID
	}
	tokB := r.token(addrB)
	if runB == "" || runB == runA || addrB == "" || tokB == "" || a.Restarts != restarts {
		t.Fatalf("setup: 13:27 run=%+v restarts %d (was %d), want run B, a new id, restarts unchanged", a.Run, a.Restarts, restarts)
	}
	if row := r.state().Tasks[0].LastRow; row != "N32" {
		t.Fatalf("setup: 13:27 row %s, want N32", row)
	}

	r.idleTurn(refused+"\n> ", refuse(tokB)) // 13:27 run B ignored turn 1
	r.passAt(13, 38)
	r.expectWatch("13:38, run B inside quiet_minutes", []string{nA}, []string{wA})
	r.passAt(13, 49)
	nB := watchKeys("nudge_worker", c1, runB, 1)
	r.expectWatch("13:49, run B first ignored turn", []string{nA, nB}, []string{wA})
	r.checkNudge(addrB, "git fetch origin && git merge --no-edit origin/main")
	r.idleTurn(refused+"\n> ", refuse(tokB))
	r.passAt(14, 11)
	wB := watchKeys("wake_coordinator@worker_ignored", c1, runB, 1)
	r.expectWatch("14:11, run B second ignored turn", []string{nA, nB}, []string{wA, wB})
	r.passAt(15, 30)
	r.expectWatch("15:30, end", []string{nA, nB}, []string{wA, wB})
	if got := len(r.nudgeSends(addrA, addrB)); got != 2 {
		t.Errorf("end: %d nudges sent, want 2 (one per run)", got)
	}
}

// TestWorkerWatchPlanAmendStartsEpisode: a plan amend delivered to the
// worker after the wake writes a said act, so a worker that ignores it is
// nudged and wakes the coordinator again (4.4; review r1 major 4).
func TestWorkerWatchPlanAmendStartsEpisode(t *testing.T) {
	t.Parallel()
	r := newWatchRig(t, 10, 0, true)
	c1 := r.c1
	r.edit(func(s *flow.State) {
		s.Tasks[0].Attempts[0].Rounds = []flow.Round{{N: 1, Kind: flow.RoundFull, Head: c1, Verdict: flow.VerdictChanges, Majors: 1, ReportPath: "/r/T1-round-1.md"}}
	})
	r.pass() // N22: run A starts with round 1 held
	a := r.attempt()
	runA, addrA := "", a.RunID
	if a.Run != nil {
		runA = a.Run.ID
	}
	if runA == "" || addrA == "" {
		t.Fatalf("setup: run=%+v, want run A", a.Run)
	}
	r.turn("", nil)                                // R18 delivers round 1
	r.idleTurn("What does round 1 mean?\n> ", nil) // ignored turn 1
	r.passAt(10, 22)                               // nudge
	r.idleTurn("I still do not know.\n> ", nil)    // ignored turn 2
	r.passAt(10, 44)                               // wake
	n1, w1 := watchKeys("nudge_worker", c1, runA, 1), watchKeys("wake_coordinator@worker_ignored", c1, runA, 1)
	r.expectWatch("10:44", []string{n1}, []string{w1})

	r.now = r.day.Add(11 * time.Hour)
	r.report("tok-coord", "plan amend", `{"why":"clearer title","tasks":[{"id":"T1","title":"feat: x, keep the old name"}]}`, "")
	if !slices.ContainsFunc(sendsTo(t, r.srv.Requests(), addrA), func(s string) bool { return strings.Contains(s, "The plan changed") }) {
		t.Fatalf("setup: the amend was not delivered to run A")
	}
	r.idleTurn("Okay.\n> ", nil)
	r.passAt(11, 21)
	n2 := watchKeys("nudge_worker", c1, runA, 2)
	r.expectWatch("11:21, after the amend", []string{n1, n2}, []string{w1})
	r.idleTurn("Waiting.\n> ", nil)
	r.passAt(11, 42)
	r.expectWatch("11:42, amend ignored twice", []string{n1, n2}, []string{w1, watchKeys("wake_coordinator@worker_ignored", c1, runA, 2)})
}

// TestWorkerWatchNudgeToEndedRunDropped: a nudge whose run ended between the
// pass's observation and the executor is dropped, not held for the next run,
// and does not fail the act (4.4: the next run is a new episode).
func TestWorkerWatchNudgeToEndedRunDropped(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	before := len(sendsTo(t, l.srv.Requests(), l.worker))
	s := l.state()
	a := &s.Tasks[0].Attempts[0]
	a.RunID, a.Run = l.worker, &flow.RunRecord{ID: "run-x9", Role: flow.RoleWorker, Address: l.worker, State: flow.PhaseEnded, Result: flow.EndExited}
	dec, abort, err := l.eng.execNudgeWorker(context.Background(), l.id, &s, 0, flow.Facts{Ask: "nudge_worker@" + l.c1 + "@run-x9@1"})
	if err != nil || abort || !strings.Contains(dec, "dropped") {
		t.Fatalf("execNudgeWorker on an ended run = (%q, %v, %v), want dropped with no error", dec, abort, err)
	}
	if len(s.Tasks[0].Attempts[0].Held) != 0 {
		t.Errorf("held = %q, want the nudge dropped, not held", s.Tasks[0].Attempts[0].Held)
	}
	if got := len(sendsTo(t, l.srv.Requests(), l.worker)); got != before {
		t.Errorf("worker sends %d, want %d (nothing sent)", got, before)
	}
}

// TestWorkerWatchNudgeTexts: the nudge names what the row waits on: the
// failing CI for N33, the send-back's why, and for a retro round the bounded
// fix with no --reject (the engine refuses it there, KB-RET-4).
func TestWorkerWatchNudgeTexts(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, row string
		round     *flow.Round
		want      []string
		not       string
	}{
		{"N33", "N33", nil, []string{"PR #7", "CI failed"}, ""},
		{"send-back", "N22", &flow.Round{N: 2, Kind: flow.RoundSendBack, Verdict: flow.VerdictChanges, Why: "rename the flag to --dry"}, []string{"rename the flag to --dry"}, ""},
		{"retro", "N22", &flow.Round{N: 2, Kind: flow.RoundRetro, Verdict: flow.VerdictFix, Majors: 1, ReportPath: "/r/T1-r2.md"}, []string{"bounded fix", "/r/T1-r2.md", "size cap"}, "--reject"},
	} {
		l := newLanding(t)
		s := l.state()
		s.Tasks[0].LastRow = c.row
		a := &s.Tasks[0].Attempts[0]
		a.RunID, a.Run = l.worker, &flow.RunRecord{ID: "run-x9", Role: flow.RoleWorker, CLI: "claude", Address: l.worker, State: flow.PhaseIdle, LastTurnEnd: time.Now().Add(-time.Hour)}
		if c.round != nil {
			c.round.Head = flow.H(*a)
			a.Rounds = append(a.Rounds, *c.round)
		}
		dec, _, err := l.eng.execNudgeWorker(context.Background(), l.id, &s, 0, flow.Facts{Ask: "nudge_worker@x@run-x9@1", PR: flow.PR{Number: 7, Base: "main"}})
		sends := sendsTo(t, l.srv.Requests(), l.worker)
		if err != nil || len(sends) == 0 {
			t.Fatalf("%s: execNudgeWorker = (%q, %v), sends %q, want one nudge", c.name, dec, err, sends)
		}
		last := sends[len(sends)-1]
		for _, w := range c.want {
			if !strings.Contains(last, w) {
				t.Errorf("%s: nudge %q does not name %q", c.name, last, w)
			}
		}
		if c.not != "" && strings.Contains(last, c.not) {
			t.Errorf("%s: nudge %q offers %q", c.name, last, c.not)
		}
	}
}
