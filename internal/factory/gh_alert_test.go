package factory

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// TestGitHubUnavailableRaisedOnceWhileChecksDenied is the VM finding of
// 2026-12-11: with a token that cannot read check runs, the base read works
// and the PR read is denied on every pass. The alert must be raised once and
// cleared only when the PR read works again (it flapped 48 times in 12
// minutes), and it must not stay forever once no task has a PR to read.
func TestGitHubUnavailableRaisedOnceWhileChecksDenied(t *testing.T) {
	ctx := context.Background()
	repo, base := initGitRepoWithRemote(t)
	githubOrigin(t, repo)
	gh := bindRepoFakeGH(t, repo)
	paths := testPaths(t)
	eng := newGitTestEngine(t, paths, nil)
	if err := eng.Start(repo, "Goal", 0); err != nil {
		t.Fatal(err)
	}
	id, s, err := eng.findProjectLocked(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "commit", "--allow-empty", "-m", "feat: x")
	c1 := gitIn(t, repo, "rev-parse", "HEAD")
	// t2's PR #8 is merged: its read never reaches the check runs, so it
	// works while t1's is denied, and must not clear t1's alert.
	s.Tasks = []flow.Task{
		{ID: "t1", Title: "feat: x", EstimateLines: 50, Attempts: []flow.Attempt{{SizeCap: 100, BaseCommit: base, Branch: "task/t1", Worktree: repo, Ready: []flow.Ready{{Head: c1}}}}},
		{ID: "t2", Title: "feat: y", EstimateLines: 50, Attempts: []flow.Attempt{{SizeCap: 100, BaseCommit: base, Branch: "task/t2", Worktree: t.TempDir(), PR: 8, Ready: []flow.Ready{{Head: c1}}}}},
	}
	writePRJSON(t, gh, "view.json", c1, `[{"__typename":"CheckRun","name":"check","status":"COMPLETED","conclusion":"SUCCESS"}]`)
	writeGHFile(t, gh, "view-8.json", `{"number":8,"state":"MERGED","headRefOid":"`+c1+`","mergeable":"UNKNOWN","statusCheckRollup":[],"baseRefName":"main","mergeCommit":{"oid":"`+c1+`"}}`)
	pass := func() { // the order of one engine pass: the base, then each task's PR
		eng.mu.Lock()
		defer eng.mu.Unlock()
		eng.observeBaseLocked(ctx, id, &s)
		for i := range s.Tasks {
			if a := flow.OpenAttempt(s.Tasks[i]); a != nil && len(a.Ready) > 0 {
				eng.readPRLocked(ctx, id, &s, i)
			}
		}
	}
	episodes := func() (raised, cleared int) {
		for _, l := range alertEpisodeLogs(t, paths, repo, flow.AlertGitHubUnavailable) {
			switch l.Decision {
			case "alert raised: " + flow.AlertGitHubUnavailable:
				raised++
			case "alert cleared: " + flow.AlertGitHubUnavailable:
				cleared++
			}
		}
		return raised, cleared
	}

	for _, f := range []string{"view_denied", "check_runs_denied"} {
		writeGHFile(t, gh, f, "")
	}
	for range 4 {
		pass()
	}
	if r, c := episodes(); r != 1 || c != 0 || !s.Project.HasAlert(flow.AlertGitHubUnavailable) {
		t.Fatalf("checks denied for 4 passes: raised %d, cleared %d, active %t; want raised once and still active", r, c, s.Project.HasAlert(flow.AlertGitHubUnavailable))
	}

	// The PR read works again: the alert clears, once.
	for _, f := range []string{"view_denied", "check_runs_denied"} {
		_ = os.Remove(filepath.Join(gh, f))
	}
	pass()
	if r, c := episodes(); r != 1 || c != 1 || s.Project.HasAlert(flow.AlertGitHubUnavailable) || eng.ghUnavail[id] {
		t.Fatalf("PR read works again: raised %d, cleared %d, active %t, flag %t; want one clear", r, c, s.Project.HasAlert(flow.AlertGitHubUnavailable), eng.ghUnavail[id])
	}

	// Raised by the PR read again, then the task ends without a PR read
	// working: a good base read clears it, since nothing reads a PR any more.
	for _, f := range []string{"view_denied", "check_runs_denied"} {
		writeGHFile(t, gh, f, "")
	}
	pass()
	s.Tasks[0].Attempts[0].Ready = nil // t1 has no PR to read any more; t2's read still works
	pass()
	if r, c := episodes(); r != 2 || c != 2 || s.Project.HasAlert(flow.AlertGitHubUnavailable) {
		t.Fatalf("no PR left to read: raised %d, cleared %d, active %t; want the second episode cleared", r, c, s.Project.HasAlert(flow.AlertGitHubUnavailable))
	}

	// Raised by the base read: good PR reads do not clear it; a good base read does.
	for _, f := range []string{"view_denied", "check_runs_denied"} {
		_ = os.Remove(filepath.Join(gh, f))
	}
	s.Tasks[0].Attempts[0].Ready = []flow.Ready{{Head: c1}}
	writeGHFile(t, gh, "base_outage", "")
	pass()
	pass()
	if r, c := episodes(); r != 3 || c != 2 || !s.Project.HasAlert(flow.AlertGitHubUnavailable) {
		t.Fatalf("base unreachable, PR reads work: raised %d, cleared %d, active %t; want the third episode still active", r, c, s.Project.HasAlert(flow.AlertGitHubUnavailable))
	}
	_ = os.Remove(filepath.Join(gh, "base_outage"))
	pass()
	if r, c := episodes(); r != 3 || c != 3 || s.Project.HasAlert(flow.AlertGitHubUnavailable) {
		t.Fatalf("base read works again: raised %d, cleared %d, active %t; want it cleared", r, c, s.Project.HasAlert(flow.AlertGitHubUnavailable))
	}
}
