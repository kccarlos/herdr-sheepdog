package flow

import (
	"slices"
	"testing"
	"time"
)

// TestLostGitHubOutcomeIsNeverADeadEnd: a daemon restart (an update) can
// cut a re-run, a dispatch or a branch update after its intent was saved
// ("asked") and before its outcome was. Merges retry (N42 test above);
// a re-run and a dispatch are never sent twice, and a branch update is
// sent again only after a failed try (pinned to H). The task must still
// move on: tell the worker, wake the coordinator, or count a failed try.
func TestLostGitHubOutcomeIsNeverADeadEnd(t *testing.T) {
	grace := time.Duration(DefaultSettings().ChecksGraceMinutes) * time.Minute
	asked := func(k string) func(*In) {
		return func(in *In) { a0(in).Acts = append(a0(in).Acts, Act{Key: k, Result: "asked", At: now}) }
	}
	for _, c := range []struct {
		name, row string
		in        In
		want      []string
	}{
		{"re-run", "N33", with(func(in *In) {
			in.Facts.PR.Checks, in.Facts.PR.Failed = ChecksRed, []Failure{{Run: "42", Job: "100"}}
			in.Settings.FlakeReruns = 2 // budget left: only the asked act stops a second re-run
			in.Now = now.Add(grace)
		}, asked("rerun_ci@42@100@c1")), []string{"tell_worker_ci@42@c1"}},
		{"dispatch", "N35", with(func(in *In) {
			in.Facts.PR.Checks = ChecksAbsent
			in.Now = now.Add(grace)
		}, asked("dispatch_ci@c1")), []string{"wake_coordinator@no_checks@c1"}},
		{"branch update", "N40", with(behind, asked("update_branch@c1"), func(in *In) { in.Now = now.Add(grace) }), []string{"fail_update_branch@c1"}},
	} {
		if r, d := FirstMatch(TaskRows, c.in); r.ID != c.row || !slices.Equal(d.Asked, c.want) {
			t.Errorf("%s with a lost outcome = %s %v, want %s %v", c.name, r.ID, d.Asked, c.row, c.want)
		}
	}
}
