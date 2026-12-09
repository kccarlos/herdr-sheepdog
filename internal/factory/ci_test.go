package factory

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

func checkRollup(conclusion, runID, jobID string) string {
	return `[{"__typename":"CheckRun","name":"check","workflowName":"ci","status":"COMPLETED","conclusion":"` + conclusion + `","detailsUrl":"https://github.com/acme/demo/actions/runs/` + runID + `/job/` + jobID + `"}]`
}

// TestCIRedRerunThenGreenNoRound verifies N33: a red check below flake_reruns
// is re-run once via gh run rerun --failed, turns green, and merges with no
// review round spent.
func TestCIRedRerunThenGreenNoRound(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "44714", "13621"))
	l.pass()
	reruns := ghCalls(t, l.gh, "run rerun")
	if len(reruns) != 1 || reruns[0] != "run rerun 44714 --failed --repo acme/demo" {
		t.Fatalf("rerun calls = %q", reruns)
	}
	// Stale red snapshot on next pass waits instead of telling the worker prematurely.
	l.pass()
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 0 {
		t.Fatalf("worker told while rerun pending: %q", sends)
	}
	// Re-run passes -> N42 merges with the original 2 rounds (no round spent).
	writePRJSON(t, l.gh, "view.json", l.c1, greenRollup)
	l.pass()
	a := l.state().Tasks[0].Attempts[0]
	if len(a.Rounds) != 2 || len(ghCalls(t, l.gh, "pr merge")) != 1 {
		t.Fatalf("after green rerun: rounds=%d merges=%q", len(a.Rounds), ghCalls(t, l.gh, "pr merge"))
	}
}

// TestCIRedAgainTellsWorkerOnceKBGIT14 verifies N33: after a re-run fails
// again, the worker is told once per failing run (no "pull first" when tip == H),
// and a repeat ready at the same commit does not re-tell (KB-GIT-14). When H is
// ahead of tip (engine updated branch), the message starts with "Pull first".
func TestCIRedAgainTellsWorkerOnceKBGIT14(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "44714", "100"))
	l.pass() // re-run
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "44714", "200"))
	l.pass() // tell worker once
	l.pass() // still red: not told again
	l.edit(func(s *flow.State) {
		s.Tasks[0].Attempts[0].Ready = append(s.Tasks[0].Attempts[0].Ready, flow.Ready{Head: l.c1})
	})
	l.pass() // KB-GIT-14: ready again at same commit still does not re-tell
	sends := sendsTo(t, l.srv.Requests(), l.worker)
	if len(sends) != 1 || !strings.Contains(sends[0], "44714") || strings.Contains(strings.ToLower(sends[0]), "pull first") {
		t.Fatalf("worker sends = %q, want 1 mentioning 44714 without pull first", sends)
	}
	a := l.state().Tasks[0].Attempts[0]
	if !flow.Done(a.Acts, "tell_worker_ci@44714@"+l.c1) {
		t.Fatalf("acts = %+v, want tell_worker_ci@44714@%s", a.Acts, l.c1)
	}

	// Engine updated branch (TipRel == RelBehind): execTellCI adds "Pull first".
	l.finishWorkerTurn()
	l.pass()
	s := l.state()
	dec, _, err := l.eng.execTellCI(context.Background(), l.id, &s, 0, flow.Facts{
		TipRel: flow.RelBehind,
		Ask:    "tell_worker_ci@99999@" + l.c1,
		PR:     flow.PR{Number: 7, Failed: []flow.Failure{{Run: "99999", Name: "check"}}},
	})
	if err != nil || !strings.Contains(dec, "99999") {
		t.Fatalf("execTellCI(behind) = %q, %v", dec, err)
	}
	sends = sendsTo(t, l.srv.Requests(), l.worker)
	if len(sends) != 2 || !strings.HasPrefix(sends[1], "Pull first") {
		t.Fatalf("behind worker msg = %q, want Pull first prefix", sends[len(sends)-1])
	}
}

// TestCIStoppedExternalAndTimeout verifies N34: an externally cancelled check
// is re-run once then wakes the coordinator once; a job time limit, or a
// cancel whose cause cannot be read, wakes once without re-running.
func TestCIStoppedExternalAndTimeout(t *testing.T) {
	t.Parallel()
	t.Run("external cancel", func(t *testing.T) {
		l := newLanding(t)
		writeGHFile(t, l.gh, "annotations.json", `[{"message":"The run was canceled by @example-user."}]`)
		writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("CANCELLED", "55001", "10"))
		l.pass() // re-run
		if len(ghCalls(t, l.gh, "run rerun")) != 1 {
			t.Fatalf("external cancel rerun calls = %q", ghCalls(t, l.gh, "run rerun"))
		}
		writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("CANCELLED", "55001", "20"))
		l.pass() // no re-runs left -> wake once
		l.pass()
		if w := l.state().Project.Wakes; len(w) != 1 || w[0].Key != "checks_stopped@external@"+l.c1 {
			t.Fatalf("wakes = %+v, want 1 external wake", w)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		l := newLanding(t)
		if err := os.WriteFile(filepath.Join(l.gh, "annotations.json"), []byte(`[{"message":"The job has exceeded the maximum execution time of 1m0s"}]`), 0o600); err != nil {
			t.Fatal(err)
		}
		writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("CANCELLED", "55002", "30"))
		l.pass()
		l.pass()
		if len(ghCalls(t, l.gh, "run rerun")) != 0 {
			t.Fatalf("timeout must not re-run: %q", ghCalls(t, l.gh, "run rerun"))
		}
		if w := l.state().Project.Wakes; len(w) != 1 || w[0].Key != "checks_stopped@limit@"+l.c1 {
			t.Fatalf("wakes = %+v, want 1 timeout wake", w)
		}
	})
	t.Run("cause unread", func(t *testing.T) {
		l := newLanding(t)
		if err := os.WriteFile(filepath.Join(l.gh, "annotations_fail"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("CANCELLED", "55003", "40"))
		l.pass()
		l.pass()
		if len(ghCalls(t, l.gh, "run rerun")) != 0 {
			t.Fatalf("unread cause must not re-run: %q", ghCalls(t, l.gh, "run rerun"))
		}
		if w := l.state().Project.Wakes; len(w) != 1 || w[0].Key != "checks_stopped@limit@"+l.c1 {
			t.Fatalf("wakes = %+v, want 1 unknown wake", w)
		}
	})
}

// TestCINoChecksDispatchAndWake verifies N35: past checks_grace_minutes, a
// workflow_dispatch workflow is dispatched once, waits within grace, then wakes
// the coordinator once naming the ways out; without workflow_dispatch it skips
// directly to the wake; absent checks never merge.
func TestCINoChecksDispatchAndWake(t *testing.T) {
	t.Parallel()
	agePR := func(l *landing) {
		l.eng.mu.Lock()
		p := l.eng.prs[l.wt]
		p.HeadSince = time.Now().Add(-10 * time.Minute)
		l.eng.prs[l.wt] = p
		l.eng.mu.Unlock()
	}
	t.Run("named workflow", func(t *testing.T) {
		l := newLanding(t)
		wfDir := filepath.Join(l.wt, ".github", "workflows")
		if err := os.MkdirAll(wfDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wfDir, "ci.yml"), []byte("on:\n  pull_request:\n  workflow_dispatch:\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		gitIn(t, l.wt, "add", ".github/workflows/ci.yml")
		gitIn(t, l.wt, "commit", "-m", "ci: add dispatch")
		c2 := gitIn(t, l.wt, "rev-parse", "HEAD")
		l.edit(func(s *flow.State) {
			s.Settings.DispatchWorkflow = "ci.yml"
			a := &s.Tasks[0].Attempts[0]
			a.Ready = []flow.Ready{{Head: c2}}
			a.Rounds = []flow.Round{{N: 1, Kind: flow.RoundFull, Head: c2, Verdict: flow.VerdictPass}, {N: 2, Kind: flow.RoundFull, Head: c2, Verdict: flow.VerdictPass}}
		})
		writePRJSON(t, l.gh, "view.json", c2, `[]`)
		l.pass() // within grace -> N36 waits
		agePR(l)
		l.pass() // past grace -> N35 dispatches once
		dispatches := ghCalls(t, l.gh, "api repos/acme/demo/actions/workflows/")
		if len(dispatches) != 1 || dispatches[0] != "api repos/acme/demo/actions/workflows/ci.yml/dispatches -X POST -f ref="+l.branch {
			t.Fatalf("dispatches = %q", dispatches)
		}
		l.pass() // dispatched < grace ago -> wait, no wake yet
		if len(l.state().Project.Wakes) != 0 {
			t.Fatalf("woke before dispatch grace elapsed: %+v", l.state().Project.Wakes)
		}
		// Age the dispatch act past grace -> wakes coordinator once naming ways out.
		l.edit(func(s *flow.State) {
			for i := range s.Tasks[0].Attempts[0].Acts {
				if s.Tasks[0].Attempts[0].Acts[i].Key == "dispatch_ci@"+c2 {
					s.Tasks[0].Attempts[0].Acts[i].At = time.Now().Add(-10 * time.Minute)
				}
			}
		})
		l.pass()
		l.pass()
		w := l.state().Project.Wakes
		if len(w) != 1 || w[0].Key != "no_checks@"+c2 || !strings.Contains(w[0].Why, "override") || !strings.Contains(w[0].Why, "drop") {
			t.Fatalf("wakes = %+v", w)
		}
		if len(ghCalls(t, l.gh, "pr merge")) != 0 {
			t.Fatal("PR with absent checks was merged")
		}
	})
	t.Run("empty dispatch_workflow skips to wake", func(t *testing.T) {
		l := newLanding(t)
		writePRJSON(t, l.gh, "view.json", l.c1, `[]`)
		l.pass()
		agePR(l)
		l.pass() // records skipped dispatch
		l.pass() // wakes coordinator immediately without waiting grace
		if len(ghCalls(t, l.gh, "workflow run")) != 0 || len(ghCalls(t, l.gh, "pr merge")) != 0 {
			t.Fatalf("unexpected gh calls: dispatch=%q merge=%q", ghCalls(t, l.gh, "workflow run"), ghCalls(t, l.gh, "pr merge"))
		}
		a := l.state().Tasks[0].Attempts[0]
		if act := flow.LastAct(a.Acts, "dispatch_ci@"+l.c1); act == nil || act.Result != "skipped" {
			t.Fatalf("dispatch act = %+v, want skipped", act)
		}
		if w := l.state().Project.Wakes; len(w) != 1 || w[0].Key != "no_checks@"+l.c1 {
			t.Fatalf("wakes = %+v, want 1 no_checks wake", w)
		}
	})
}

// TestCIExecutorFailuresRecordedOnce verifies failed rerun and dispatch calls
// are recorded as acts and not retried on every pass.
func TestCIExecutorFailuresRecordedOnce(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	if err := os.WriteFile(filepath.Join(l.gh, "rerun_fail"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	setIdle(t, l.srv, l.client, l.worker, "idle")
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "44714", "100"))
	l.pass() // rerun fails, recorded once
	l.pass() // does not re-run again; tells worker once
	l.pass()
	if len(ghCalls(t, l.gh, "run rerun")) != 1 {
		t.Fatalf("failed rerun called %d times, want 1", len(ghCalls(t, l.gh, "run rerun")))
	}
	a := l.state().Tasks[0].Attempts[0]
	if act := flow.LastAct(a.Acts, "rerun_ci@44714@100@"+l.c1); act == nil || act.Result != "failed" {
		t.Fatalf("rerun act = %+v, want failed", act)
	}
}

// ciCheck is one rollup check of a workflow run and job.
func ciCheck(name, status, conclusion, runID, jobID string) string {
	return `{"__typename":"CheckRun","name":"` + name + `","workflowName":"ci","status":"` + status + `","conclusion":"` + conclusion +
		`","detailsUrl":"https://github.com/acme/demo/actions/runs/` + runID + `/job/` + jobID + `"}`
}

func writeGHFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestCIWaitsForUnfinishedChecks: a red job beside an unfinished one is not
// re-run and not told until every check has finished.
func TestCIWaitsForUnfinishedChecks(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "61", "610")+","+ciCheck("b", "IN_PROGRESS", "", "61", "611")+"]")
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 0 {
		t.Fatalf("acted while a check runs: reruns %q", got)
	}
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "61", "610")+","+ciCheck("b", "COMPLETED", "SUCCESS", "61", "611")+"]")
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 1 || got[0] != "run rerun 61 --failed --repo acme/demo" {
		t.Fatalf("reruns after the run finished = %q", got)
	}
}

// TestCITellsOncePerRun: with re-runs off, run 42 is told once; when run 55
// also fails while 42 stays red, only 55 is told.
func TestCITellsOncePerRun(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	l.edit(func(s *flow.State) { s.Settings.FlakeReruns = 0 })
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "42", "420")+"]")
	l.pass()
	l.finishWorkerTurn()
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "42", "420")+","+ciCheck("b", "COMPLETED", "FAILURE", "55", "550")+"]")
	l.pass()
	l.pass()
	sends := sendsTo(t, l.srv.Requests(), l.worker)
	if len(sends) != 2 || !strings.Contains(sends[0], "42") || !strings.Contains(sends[1], "55") || strings.Contains(sends[1], "run 42") {
		t.Fatalf("worker sends = %q, want one about 42, then one about 55 only", sends)
	}
}

// TestCIRerunBudgetPerRun: each run id gets its own re-run request and
// budget; a failed request for run 55 is spent, never sent again for the
// same job once run 42 clears.
func TestCIRerunBudgetPerRun(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	l.edit(func(s *flow.State) { s.Settings.FlakeReruns = 2 })
	writeGHFile(t, l.gh, "rerun_fail_55", "")
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "42", "420")+","+ciCheck("b", "COMPLETED", "FAILURE", "55", "550")+"]")
	l.pass()
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "SUCCESS", "42", "421")+","+ciCheck("b", "COMPLETED", "FAILURE", "55", "550")+"]")
	l.pass()
	l.pass()
	var for55 []string
	for _, c := range ghCalls(t, l.gh, "run rerun") {
		if strings.HasPrefix(c, "run rerun 55 ") {
			for55 = append(for55, c)
		}
	}
	if len(for55) != 1 {
		t.Fatalf("re-runs of 55 = %q, want 1 (the failed request is spent)", for55)
	}
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 1 || !strings.Contains(sends[0], "55") {
		t.Fatalf("worker sends = %q, want one about 55", sends)
	}
}

// TestCICancelNeedsEvidence: a cancel with no time-limit and no
// canceled-by annotation is an unknown stop: one wake, never a re-run; a
// later read that finds the time limit does not wake again.
func TestCICancelNeedsEvidence(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("CANCELLED", "57001", "10"))
	l.pass()
	writeGHFile(t, l.gh, "annotations.json", `[{"message":"The job has exceeded the maximum execution time of 1m0s"}]`)
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 {
		t.Fatalf("cancel without evidence re-ran: %q", got)
	}
	if w := l.state().Project.Wakes; len(w) != 1 {
		t.Fatalf("wakes = %+v, want exactly 1", w)
	}
}

// TestCIStaleRerunWaitIsBounded: an accepted re-run whose job never
// changes waits at most checks_grace_minutes, then the worker is told once
// and nothing is re-run again.
func TestCIStaleRerunWaitIsBounded(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "44714", "100"))
	l.pass() // re-run
	l.pass() // stale: wait
	l.edit(func(s *flow.State) {
		for i := range s.Tasks[0].Attempts[0].Acts {
			s.Tasks[0].Attempts[0].Acts[i].At = time.Now().Add(-10 * time.Minute)
		}
	})
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 1 {
		t.Fatalf("reruns = %q, want 1", got)
	}
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 1 || !strings.Contains(sends[0], "44714") {
		t.Fatalf("worker sends = %q, want one about 44714", sends)
	}
}

// TestCIRerunNotRepeatedAfterFailedCommit: when the commit after a re-run
// fails, the intent saved before the call keeps the next pass from sending
// it again.
func TestCIRerunNotRepeatedAfterFailedCommit(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "44714", "100"))
	l.eng.writeLog = func(path string, line LogLine) error {
		if line.Rule == "N33" {
			return os.ErrPermission
		}
		return AppendLog(path, line)
	}
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 1 {
		t.Fatalf("reruns = %q, want 1", got)
	}
}

// TestCIDispatchOptInAndFailureOnce: N35 never dispatches a workflow the
// owner did not name, however dispatchable; with dispatch_workflow = ci.yml
// a failed dispatch is recorded once, sent once, and wakes once.
func TestCIDispatchOptInAndFailureOnce(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	wfDir := filepath.Join(l.wt, ".github", "workflows")
	if err := os.MkdirAll(wfDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeGHFile(t, wfDir, "a-deploy.yml", "on:\n  pull_request:\n  workflow_dispatch:\njobs: {}\n")
	writeGHFile(t, wfDir, "ci.yml", "on:\n  pull_request:\n  workflow_dispatch:\njobs: {}\n")
	writeGHFile(t, l.gh, "dispatch_fail", "")
	gitIn(t, l.wt, "add", ".github")
	gitIn(t, l.wt, "commit", "-m", "ci: workflows")
	c2 := gitIn(t, l.wt, "rev-parse", "HEAD")
	l.edit(func(s *flow.State) {
		s.Settings.DispatchWorkflow = "ci.yml"
		a := &s.Tasks[0].Attempts[0]
		a.Ready = []flow.Ready{{Head: c2}}
		a.Rounds = []flow.Round{{N: 1, Kind: flow.RoundFull, Head: c2, Verdict: flow.VerdictPass}, {N: 2, Kind: flow.RoundFull, Head: c2, Verdict: flow.VerdictPass}}
	})
	writePRJSON(t, l.gh, "view.json", c2, `[]`)
	l.pass()
	l.eng.mu.Lock()
	p := l.eng.prs[l.wt]
	p.HeadSince = time.Now().Add(-10 * time.Minute)
	l.eng.prs[l.wt] = p
	l.eng.mu.Unlock()
	l.pass()
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "api repos/acme/demo/actions/workflows/"); len(got) != 1 || got[0] != "api repos/acme/demo/actions/workflows/ci.yml/dispatches -X POST -f ref="+l.branch {
		t.Fatalf("dispatches = %q, want one of ci.yml", got)
	}
	if act := flow.LastAct(l.state().Tasks[0].Attempts[0].Acts, "dispatch_ci@"+c2); act == nil || act.Result != "failed" {
		t.Fatalf("dispatch act = %+v, want failed", act)
	}
	if w := l.state().Project.Wakes; len(w) != 1 || w[0].Key != "no_checks@"+c2 {
		t.Fatalf("wakes = %+v, want 1 no_checks", w)
	}
}

// TestCIWaitsForPendingStatus: a pending commit status beside a red job
// holds the re-run and the tell, like an unfinished check run.
func TestCIWaitsForPendingStatus(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "62", "620")+`,{"__typename":"StatusContext","context":"ci/jenkins","state":"PENDING"}]`)
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 0 {
		t.Fatalf("acted while a status is pending: reruns %q", got)
	}
}

// TestCIRerunOnlyActionsRunsOfThisRepo: a run id comes only from a GitHub
// Actions check run whose URL is this repository's actions run; an external
// check linking to a run, or an Actions URL of another repository, is told,
// never re-run.
func TestCIRerunOnlyActionsRunsOfThisRepo(t *testing.T) {
	t.Parallel()
	for name, rollup := range map[string]string{
		"external check": `[{"__typename":"CheckRun","name":"ext","status":"COMPLETED","conclusion":"FAILURE","detailsUrl":"https://github.com/acme/demo/actions/runs/999/job/1"}]`,
		"other repo":     `[{"__typename":"CheckRun","name":"a","workflowName":"ci","status":"COMPLETED","conclusion":"FAILURE","detailsUrl":"https://github.com/other/repo/actions/runs/998/job/1"}]`,
	} {
		l := newLanding(t)
		writePRJSON(t, l.gh, "view.json", l.c1, rollup)
		l.pass()
		l.pass()
		if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 1 {
			t.Errorf("%s: reruns %q, sends %d; want none and one tell", name, got, len(sendsTo(t, l.srv.Requests(), l.worker)))
		}
	}
}

// TestCIRunListGatesReruns: the head's workflow runs decide. A failed job
// whose run is still in progress (its other jobs not in the rollup yet)
// waits; a same-repo run id that is not a run of H is never re-run; an
// unreadable run list never re-runs and tells after checks_grace_minutes.
func TestCIRunListGatesReruns(t *testing.T) {
	t.Parallel()
	t.Run("run in progress", func(t *testing.T) {
		l := newLanding(t)
		writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "70", "700")+"]")
		writeGHFile(t, l.gh, "workflow-runs.json", `{"total_count":1,"workflow_runs":[{"id":70,"status":"in_progress","conclusion":null}]}`)
		l.pass()
		l.pass()
		if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 0 {
			t.Fatalf("acted while run 70 runs: reruns %q", got)
		}
	})
	t.Run("stale run id", func(t *testing.T) {
		l := newLanding(t)
		writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "71", "710")+"]")
		writeGHFile(t, l.gh, "workflow-runs.json", `{"total_count":1,"workflow_runs":[{"id":72,"status":"completed","conclusion":"failure"}]}`)
		l.pass()
		l.pass()
		if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 1 {
			t.Fatalf("stale run 71: reruns %q, sends %d; want none and one tell", got, len(sendsTo(t, l.srv.Requests(), l.worker)))
		}
	})
	t.Run("run list unreadable", func(t *testing.T) {
		l := newLanding(t)
		writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("a", "COMPLETED", "FAILURE", "73", "730")+"]")
		writeGHFile(t, l.gh, "workflow_runs_fail", "")
		l.pass()
		l.pass()
		if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 0 {
			t.Fatalf("unreadable run list inside the grace: reruns %q", got)
		}
		l.eng.mu.Lock()
		p := l.eng.prs[l.wt]
		p.HeadSince = time.Now().Add(-10 * time.Minute)
		l.eng.prs[l.wt] = p
		l.eng.mu.Unlock()
		l.pass()
		l.pass()
		if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 1 {
			t.Fatalf("unreadable run list past the grace: reruns %q, sends %d; want none and one tell", got, len(sendsTo(t, l.srv.Requests(), l.worker)))
		}
	})
}

// TestCINoRerunOfARunWithATimeLimit: gh run rerun --failed also re-runs
// dependents, so a run holding a job stopped by its own time limit (here an
// always() job after a failed build) is never re-run; the worker is told.
func TestCINoRerunOfARunWithATimeLimit(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writeGHFile(t, l.gh, "annotations.json", `[{"message":"The job has exceeded the maximum execution time of 1m0s"}]`)
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("build", "COMPLETED", "FAILURE", "80", "800")+","+ciCheck("report", "COMPLETED", "CANCELLED", "80", "801")+"]")
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 1 {
		t.Fatalf("run 80 with a timed-out job: reruns %q, sends %d; want none and one tell", got, len(sendsTo(t, l.srv.Requests(), l.worker)))
	}
}

// TestCINoRerunWhenATimeLimitIsDeduped: run 80's timed-out report job is
// hidden from the rollup by a newer same-named report of run 81 (two
// workflows with display name ci); run 80 is still never re-run, because
// eligibility reads every check of H, not the deduped ones.
func TestCINoRerunWhenATimeLimitIsDeduped(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writeGHFile(t, l.gh, "annotations.json", `[{"message":"The job has exceeded the maximum execution time of 1m0s"}]`)
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("build", "COMPLETED", "FAILURE", "80", "800")+","+
		ciCheck("report", "COMPLETED", "CANCELLED", "80", "801")+","+ciCheck("report", "COMPLETED", "SUCCESS", "81", "811")+"]")
	l.pass()
	l.pass()
	if got := ghCalls(t, l.gh, "run rerun"); len(got) != 0 || len(sendsTo(t, l.srv.Requests(), l.worker)) != 1 {
		t.Fatalf("run 80 with a hidden timed-out job: reruns %q, sends %d; want none and one tell", got, len(sendsTo(t, l.srv.Requests(), l.worker)))
	}
}

// TestN13CIRecapAndWindowReset verifies N13 end to end: two failing jobs on one
// commit count once; three distinct failing commits within the hour open a ci
// recap and wake the coordinator once (and tell the worker once to stop); a
// recap decision (continue) resets the window without changing size_cap; three
// more failing commits open a second recap without continue.
func TestN13CIRecapAndWindowReset(t *testing.T) {
	t.Parallel()
	l := newLanding(t).withTokens()
	l.edit(func(s *flow.State) { s.Tasks[0].Attempts[0].Rounds = []flow.Round{} })
	pushFail := func(file, rollup string) string {
		c := commitFile(t, l.wt, file, file+"\n")
		gitIn(t, l.wt, "push", "origin", c+":refs/heads/"+l.branch)
		l.edit(func(s *flow.State) {
			a := &s.Tasks[0].Attempts[0]
			a.Ready = append(a.Ready, flow.Ready{Head: c})
			a.Review = nil // keep reviewer out of the way
		})
		writePRJSON(t, l.gh, "view.json", c, rollup)
		l.pass()
		return c
	}
	// Commit 1 with two failing jobs: counts once.
	writePRJSON(t, l.gh, "view.json", l.c1, "["+ciCheck("lint", "COMPLETED", "FAILURE", "91", "910")+","+ciCheck("test", "COMPLETED", "FAILURE", "91", "911")+"]")
	l.pass()
	if got := l.state().Tasks[0]; len(got.Attempts[0].CIFails) != 1 || len(got.Recaps) != 0 {
		t.Fatalf("after 2 failing jobs on c1: fails=%d recaps=%d, want 1 and 0", len(got.Attempts[0].CIFails), len(got.Recaps))
	}
	// Commit 2 fails: count 2, no recap yet.
	c2 := pushFail("f2.txt", checkRollup("FAILURE", "92", "920"))
	if got := l.state().Tasks[0]; len(got.Attempts[0].CIFails) != 2 || len(got.Recaps) != 0 {
		t.Fatalf("after c2 fail: fails=%d recaps=%d, want 2 and 0", len(got.Attempts[0].CIFails), len(got.Recaps))
	}
	// Commit 3 fails: reaches ci_fails_per_hour (3) -> N13 opens ci recap, N6 wakes once and tells worker once.
	c3 := pushFail("f3.txt", checkRollup("FAILURE", "93", "930"))
	l.pass() // N6: wake and tell stop
	l.pass() // repeat pass: no second wake or tell
	st := l.state()
	rc := st.Tasks[0].Recaps
	if len(rc) != 1 || rc[0].Trigger != flow.TriggerCI || !slices.Equal(rc[0].Allowed, []string{"continue", "split", "new", "drop"}) {
		t.Fatalf("recaps = %+v, want 1 ci recap with continue", rc)
	}
	if w := st.Project.Wakes; len(w) != 1 || w[0].Key != "recap@1" || !strings.Contains(w[0].Facts, "recap trigger ci") ||
		!strings.Contains(w[0].Facts, "3 failing CI commit(s): ") ||
		!strings.Contains(w[0].Facts, l.c1[:7]) || !strings.Contains(w[0].Facts, c2[:7]) || !strings.Contains(w[0].Facts, c3[:7]) {
		t.Fatalf("wakes = %+v, want 1 ci recap wake with count and short heads", w)
	}
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 1 || !strings.Contains(sends[0], "failing CI commits") {
		t.Fatalf("worker sends = %q, want 1 stop at CI limit", sends)
	}

	// Coordinator decides continue: resets window, keeps SizeCap (100), tells worker to continue.
	l.report("tok-coord", "recap decide", `{"task":"T1","choice":"continue","why":"fix the workflow"}`, "")
	st = l.state()
	if st.Tasks[0].Attempts[0].SizeCap != 100 || flow.OpenRecap(st.Tasks[0]) != nil || st.Tasks[0].Recaps[0].Decided.At.IsZero() {
		t.Fatalf("after continue: cap=%d open=%+v decided=%+v", st.Tasks[0].Attempts[0].SizeCap, flow.OpenRecap(st.Tasks[0]), st.Tasks[0].Recaps[0].Decided)
	}
	// Next pass still seeing c3 red does not reopen a recap.
	writePRJSON(t, l.gh, "view.json", c3, checkRollup("FAILURE", "93", "930"))
	l.pass()
	if flow.OpenRecap(l.state().Tasks[0]) != nil {
		t.Fatalf("stale red c3 reopened recap: %+v", l.state().Tasks[0].Recaps)
	}
	// Three new failing commits open a second ci recap without continue.
	pushFail("f4.txt", checkRollup("FAILURE", "94", "940"))
	pushFail("f5.txt", checkRollup("FAILURE", "95", "950"))
	pushFail("f6.txt", checkRollup("FAILURE", "96", "960"))
	rc = l.state().Tasks[0].Recaps
	if len(rc) != 2 || rc[1].Trigger != flow.TriggerCI || slices.Contains(rc[1].Allowed, flow.ChoiceContinue) {
		t.Fatalf("second ci recap = %+v, want no continue", rc)
	}
}

// TestN32ConflictTellsWorkerOnce verifies N32: a conflicted PR tells the worker
// once per H to merge the base (never rebase), resolve, commit, and report ready;
// repeat passes do not tell again; TipRel == RelBehind prefixes "Pull first".
func TestN32ConflictTellsWorkerOnce(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writeGHFile(t, l.gh, "view.json", `{"number":7,"state":"OPEN","headRefOid":"`+l.c1+`","mergeable":"CONFLICTING","statusCheckRollup":`+greenRollup+`,"baseRefName":"main"}`)
	l.pass()
	l.pass()
	sends := sendsTo(t, l.srv.Requests(), l.worker)
	if len(sends) != 1 || !strings.Contains(sends[0], "merge the base into your branch (never rebase)") || !strings.Contains(sends[0], "report ready") {
		t.Fatalf("worker sends = %q, want 1 conflict instruction", sends)
	}
	if !strings.Contains(sends[0], "git fetch origin && git merge --no-edit origin/main") {
		t.Fatalf("conflict msg = %q, want the fetch-and-merge command for base main", sends[0])
	}
	if len(ghCalls(t, l.gh, "pr merge")) != 0 {
		t.Fatal("conflicted PR was merged")
	}
	// Engine updated branch (TipRel == RelBehind): execTellConflict adds "Pull first".
	l.finishWorkerTurn()
	l.pass()
	s := l.state()
	if _, _, err := l.eng.execTellConflict(context.Background(), l.id, &s, 0, flow.Facts{TipRel: flow.RelBehind, PR: flow.PR{Number: 7}}); err != nil {
		t.Fatalf("execTellConflict(behind): %v", err)
	}
	sends = sendsTo(t, l.srv.Requests(), l.worker)
	if len(sends) != 2 || !strings.HasPrefix(sends[1], "Pull first") {
		t.Fatalf("behind conflict msg = %q, want Pull first prefix", sends[len(sends)-1])
	}
	// A non-main base names that base, not main.
	if _, _, err := l.eng.execTellConflict(context.Background(), l.id, &s, 0, flow.Facts{PR: flow.PR{Number: 7, Base: "release-9"}}); err != nil {
		t.Fatalf("execTellConflict(release-9): %v", err)
	}
	sends = sendsTo(t, l.srv.Requests(), l.worker)
	if last := sends[len(sends)-1]; !strings.Contains(last, "git fetch origin && git merge --no-edit origin/release-9") {
		t.Fatalf("conflict msg = %q, want the command for base release-9", last)
	}
}

// TestN37ReviewRequiredWakesOnce verifies N37: a PR whose reviewDecision is
// REVIEW_REQUIRED wakes the coordinator once per H with facts naming the repo
// setting and stating nobody in the factory can approve, and never merges.
func TestN37ReviewRequiredWakesOnce(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writeGHFile(t, l.gh, "view.json", `{"number":7,"state":"OPEN","headRefOid":"`+l.c1+`","mergeable":"MERGEABLE","reviewDecision":"REVIEW_REQUIRED","statusCheckRollup":`+greenRollup+`,"baseRefName":"main"}`)
	l.pass()
	l.pass()
	w := l.state().Project.Wakes
	if len(w) != 1 || w[0].Key != "review_required@"+l.c1 ||
		!strings.Contains(w[0].Facts, "nobody in the factory can approve") ||
		!strings.Contains(w[0].Facts, "branch protection") {
		t.Fatalf("wakes = %+v, want 1 review_required wake naming repo setting", w)
	}
	if len(ghCalls(t, l.gh, "pr merge")) != 0 {
		t.Fatal("review_required PR was merged")
	}
}

// TestN13OldAttemptCIFailsDoNotCarryOver verifies item 5 end to end: failing
// CI commits recorded on a closed attempt do not count toward N13 on a new
// attempt.
func TestN13OldAttemptCIFailsDoNotCarryOver(t *testing.T) {
	t.Parallel()
	l := newLanding(t).withTokens()
	l.edit(func(s *flow.State) { s.Tasks[0].Attempts[0].Rounds = []flow.Round{} })
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "91", "910"))
	l.pass()
	c2 := commitFile(t, l.wt, "f2.txt", "f2\n")
	gitIn(t, l.wt, "push", "origin", c2+":refs/heads/"+l.branch)
	l.edit(func(s *flow.State) {
		a := &s.Tasks[0].Attempts[0]
		a.Ready = append(a.Ready, flow.Ready{Head: c2})
		a.Review = nil
	})
	writePRJSON(t, l.gh, "view.json", c2, checkRollup("FAILURE", "92", "920"))
	l.pass()
	if n := len(l.state().Tasks[0].Attempts[0].CIFails); n != 2 {
		t.Fatalf("attempt 1 CIFails = %d, want 2", n)
	}

	// Close attempt 1 via PR closed + retry, then open attempt 2 with 1 failing CI commit.
	writeGHFile(t, l.gh, "view.json", `{"number":7,"state":"CLOSED","headRefOid":"`+c2+`","mergeable":"MERGEABLE","statusCheckRollup":[],"baseRefName":"main"}`)
	l.pass()
	l.report("tok-coord", "task", `{"action":"retry","task":"T1","why":"reopen on new branch"}`, "")
	l.pass() // N11 creates attempt 2
	st := l.state()
	if len(st.Tasks[0].Attempts) != 2 {
		t.Fatalf("attempts = %d, want 2", len(st.Tasks[0].Attempts))
	}
	a2 := st.Tasks[0].Attempts[1]
	c3 := commitFile(t, a2.Worktree, "f3.txt", "f3\n")
	gitIn(t, a2.Worktree, "push", "origin", c3+":refs/heads/"+a2.Branch)
	l.edit(func(s *flow.State) {
		s.Tasks[0].Attempts[1].Ready = []flow.Ready{{Head: c3}}
		s.Tasks[0].Attempts[1].PR = 8
	})
	writeGHFile(t, l.gh, "view.json", `{"number":8,"state":"OPEN","headRefOid":"`+c3+`","mergeable":"MERGEABLE","statusCheckRollup":`+checkRollup("FAILURE", "93", "930")+`,"baseRefName":"main"}`)
	l.pass()
	if got := l.state().Tasks[0]; len(got.Recaps) != 0 || len(got.Attempts[1].CIFails) != 1 {
		t.Fatalf("attempt 2 after 1 fail: recaps=%d ci_fails=%d, want 0 and 1", len(got.Recaps), len(got.Attempts[1].CIFails))
	}
}

// TestCIRedBehindUpdatesBranchNoRerun verifies finding 9 (seq 139: run
// 45337206494, checks red, behind base, base green): N33 does not re-run
// failed jobs on a behind PR (which would re-use the old merge and workflow
// files); the task falls to N40 to update the branch once without telling the
// worker.
func TestCIRedBehindUpdatesBranchNoRerun(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "45337206494", "100"))
	writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)
	l.pass()
	updates := ghCalls(t, l.gh, "api -X PUT")
	wantUpdate := "api -X PUT repos/acme/demo/pulls/7/update-branch -f expected_head_sha=" + l.c1
	if len(updates) != 1 || updates[0] != wantUpdate {
		t.Fatalf("update calls = %q, want [%q]", updates, wantUpdate)
	}
	if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
		t.Fatalf("behind red PR must not re-run: %q", reruns)
	}
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 0 {
		t.Fatalf("behind red PR must not tell worker before update: %q", sends)
	}
	st := l.state()
	if st.Tasks[0].LastRow != "N40" || !flow.Done(st.Tasks[0].Attempts[0].Acts, flow.AskUpdateBranch+"@"+l.c1) {
		t.Fatalf("task row=%s acts=%+v, want N40 with %s@%s done", st.Tasks[0].LastRow, st.Tasks[0].Attempts[0].Acts, flow.AskUpdateBranch, l.c1)
	}
}

// TestCIRedBehindAgainAfterUpdateTellsWorker verifies the one-update-per-head
// bound for finding 9: after N40 updates a red, behind PR and N20 moves H to
// the clean merge-only head m1, if m1 is red and behind again (base kept
// moving), N33 tells the worker once ("Pull first") with no second update and
// no re-run.
func TestCIRedBehindAgainAfterUpdateTellsWorker(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	if err := os.WriteFile(filepath.Join(l.repo, "base.go"), []byte("package demo\nvar Base = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, l.repo, "add", "base.go")
	gitIn(t, l.repo, "commit", "-m", "feat: base moves")
	gitIn(t, l.repo, "push", "origin", "main")
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "45337206494", "100"))
	writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)

	// Pass 1: N40 updates branch for c1, no re-run, no worker tell.
	l.pass()
	if updates := ghCalls(t, l.gh, "api -X PUT"); len(updates) != 1 {
		t.Fatalf("pass 1 update calls = %q, want 1", updates)
	}
	if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
		t.Fatalf("pass 1 reruns = %q, want none", reruns)
	}

	// Simulate GitHub creating a clean merge commit m1 on origin/<branch>
	// without touching the worker worktree l.wt.
	sim := t.TempDir()
	rawURL := gitIn(t, l.repo, "remote", "get-url", "--push", "origin")
	gitIn(t, sim, "clone", rawURL, "repo")
	simRepo := filepath.Join(sim, "repo")
	gitIn(t, simRepo, "config", "user.name", "GitHub")
	gitIn(t, simRepo, "config", "user.email", "noreply@example.com")
	gitIn(t, simRepo, "checkout", l.branch)
	gitIn(t, simRepo, "merge", "--no-edit", "origin/main")
	m1 := gitIn(t, simRepo, "rev-parse", "HEAD")
	gitIn(t, simRepo, "push", "origin", m1+":refs/heads/"+l.branch)

	// New head m1 is red and behind again (base moved again).
	writePRJSON(t, l.gh, "view.json", m1, checkRollup("FAILURE", "45337206500", "200"))
	writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)

	l.pass() // N20 moves H to merge-only m1 (records move_h_merge_only@m1)
	l.pass() // N33 at updated head m1: skips rerunOrWait, tells worker once
	l.pass() // repeat pass: no second tell, no second update, no re-run

	a := l.state().Tasks[0].Attempts[0]
	if flow.H(a) != m1 || !flow.Done(a.Acts, flow.AskMergeOnly+"@"+m1) {
		t.Fatalf("after merge-only move: H=%s acts=%+v, want %s with move_h_merge_only done", flow.H(a), a.Acts, m1)
	}
	if updates := ghCalls(t, l.gh, "api -X PUT"); len(updates) != 1 {
		t.Fatalf("total update calls = %q, want 1 (no second update at updated head)", updates)
	}
	if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
		t.Fatalf("total reruns = %q, want none (never re-run a behind PR)", reruns)
	}
	sends := sendsTo(t, l.srv.Requests(), l.worker)
	if len(sends) != 1 || !strings.Contains(sends[0], "45337206500") || !strings.HasPrefix(sends[0], "Pull first") {
		t.Fatalf("worker sends = %q, want 1 mentioning 45337206500 with Pull first prefix", sends)
	}
	if !flow.Done(a.Acts, flow.AskTellCI+"@45337206500@"+m1) {
		t.Fatalf("acts = %+v, want %s@45337206500@%s done", a.Acts, flow.AskTellCI, m1)
	}
}

// TestCICancelledBehindUpdatesBranch verifies N34 does not act on a behind PR
// whose head is not an updated head: both an external cancel and a time-limit
// cancel fall through to N40 (update_branch@H), with no re-run and no wake.
func TestCICancelledBehindUpdatesBranch(t *testing.T) {
	t.Parallel()
	t.Run("external cancel", func(t *testing.T) {
		l := newLanding(t)
		writeGHFile(t, l.gh, "annotations.json", `[{"message":"The run was canceled by @example-user."}]`)
		writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("CANCELLED", "55001", "10"))
		writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)
		l.pass()
		updates := ghCalls(t, l.gh, "api -X PUT")
		wantUpdate := "api -X PUT repos/acme/demo/pulls/7/update-branch -f expected_head_sha=" + l.c1
		if len(updates) != 1 || updates[0] != wantUpdate {
			t.Fatalf("update calls = %q, want [%q]", updates, wantUpdate)
		}
		if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
			t.Fatalf("behind external cancel must not re-run: %q", reruns)
		}
		if wakes := l.state().Project.Wakes; len(wakes) != 0 {
			t.Fatalf("behind external cancel must not wake: %+v", wakes)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		l := newLanding(t)
		writeGHFile(t, l.gh, "annotations.json", `[{"message":"The job has exceeded the maximum execution time of 1m0s"}]`)
		writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("CANCELLED", "55002", "30"))
		writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)
		l.pass()
		updates := ghCalls(t, l.gh, "api -X PUT")
		wantUpdate := "api -X PUT repos/acme/demo/pulls/7/update-branch -f expected_head_sha=" + l.c1
		if len(updates) != 1 || updates[0] != wantUpdate {
			t.Fatalf("update calls = %q, want [%q]", updates, wantUpdate)
		}
		if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
			t.Fatalf("behind timeout must not re-run: %q", reruns)
		}
		if wakes := l.state().Project.Wakes; len(wakes) != 0 {
			t.Fatalf("behind timeout must not wake before update: %+v", wakes)
		}
	})
}

// TestCIRedBehindBaseRedHolds verifies that a red, behind PR when the base
// branch is red holds at N38 without re-running, updating, or telling the
// worker.
func TestCIRedBehindBaseRedHolds(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "45337206494", "100"))
	writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)
	redHead := commitBaseHead(t, l.repo, l.gh, "red")
	writeCountedBaseRun(t, l.gh, 101, redHead, "failure")
	l.pass()
	l.pass()
	if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
		t.Fatalf("red behind PR with red base must not re-run: %q", reruns)
	}
	if updates := ghCalls(t, l.gh, "api -X PUT"); len(updates) != 0 {
		t.Fatalf("red behind PR with red base must not update: %q", updates)
	}
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 0 {
		t.Fatalf("red behind PR with red base must not tell worker: %q", sends)
	}
	if row := l.state().Tasks[0].LastRow; row != "N38" {
		t.Fatalf("LastRow = %q, want N38", row)
	}
}

// TestCIRedBehindUpdatedHeadBaseRedHolds verifies round-2 review correction:
// a red, behind PR at an updated head (done move_h_merge_only@H) when the base
// is red still holds at N38 instead of telling the worker or re-running.
func TestCIRedBehindUpdatedHeadBaseRedHolds(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	l.edit(func(s *flow.State) {
		s.Tasks[0].Attempts[0].Acts = append(s.Tasks[0].Attempts[0].Acts, flow.Act{
			Key:    flow.AskMergeOnly + "@" + l.c1,
			Result: "done",
			At:     time.Now(),
		})
	})
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "45337206494", "100"))
	writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)
	redHead := commitBaseHead(t, l.repo, l.gh, "red")
	writeCountedBaseRun(t, l.gh, 101, redHead, "failure")
	l.pass()
	l.pass()
	if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
		t.Fatalf("updated-head red behind PR with red base must not re-run: %q", reruns)
	}
	if updates := ghCalls(t, l.gh, "api -X PUT"); len(updates) != 0 {
		t.Fatalf("updated-head red behind PR with red base must not update: %q", updates)
	}
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 0 {
		t.Fatalf("updated-head red behind PR with red base must not tell worker: %q", sends)
	}
	if row := l.state().Tasks[0].LastRow; row != "N38" {
		t.Fatalf("LastRow = %q, want N38", row)
	}
}

// TestCIRedBehindUpdateRefusedEndsAtN5 verifies that when GitHub refuses
// update-branch ensure_failures times on a red, behind PR, the task ends at N5
// waking the coordinator once for failed@update_branch@H with no re-run.
func TestCIRedBehindUpdateRefusedEndsAtN5(t *testing.T) {
	t.Parallel()
	l := newLanding(t)
	now := time.Now()
	l.eng.Now = func() time.Time { return now }
	writePRJSON(t, l.gh, "view.json", l.c1, checkRollup("FAILURE", "45337206494", "100"))
	writeGHFile(t, l.gh, "compare.json", `{"behind_by":1}`)
	writeGHFile(t, l.gh, "update_branch_fail", "")

	// Three transient failures (EnsureFailures = 3) with doubling backoff (1m, 2m).
	l.pass()
	now = now.Add(time.Minute)
	l.pass()
	now = now.Add(2 * time.Minute)
	l.pass()
	l.pass() // N5 fires wake_coordinator@failed@update_branch@c1
	l.pass() // repeat pass: no second wake

	if reruns := ghCalls(t, l.gh, "run rerun"); len(reruns) != 0 {
		t.Fatalf("refused update on red behind PR must not re-run: %q", reruns)
	}
	if sends := sendsTo(t, l.srv.Requests(), l.worker); len(sends) != 0 {
		t.Fatalf("refused update on red behind PR must not tell worker: %q", sends)
	}
	if updates := ghCalls(t, l.gh, "api -X PUT"); len(updates) != 3 {
		t.Fatalf("update calls = %d (%q), want 3 (ensure_failures)", len(updates), updates)
	}
	st := l.state()
	if st.Tasks[0].LastRow != "N5" {
		t.Fatalf("LastRow = %q, want N5", st.Tasks[0].LastRow)
	}
	wantWake := "failed@" + flow.AskUpdateBranch + "@" + l.c1
	if w := st.Project.Wakes; len(w) != 1 || w[0].Key != wantWake {
		t.Fatalf("wakes = %+v, want 1 with key %q", w, wantWake)
	}
}
