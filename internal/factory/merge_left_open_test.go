package factory

import (
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// A merge GitHub accepted that leaves the PR open wakes the coordinator, and
// the retry the wake names is accepted and asks for the merge again, for the
// normal merge (N41) and for one under an owner override (N19).
func TestMergeLeftOpenWakeCanBeRetried(t *testing.T) {
	for _, c := range []struct {
		row      string
		override bool
	}{{"N41", false}, {"N19", true}} {
		t.Run(c.row, func(t *testing.T) {
			l := newLanding(t).withTokens()
			if c.override {
				l.edit(func(s *flow.State) {
					s.Tasks[0].Attempts[0].Overrides = []flow.Override{{Head: l.c1, ChecksShown: flow.ChecksPending}}
				})
			}
			now := time.Now()
			l.eng.Now = func() time.Time { return now }
			wait := time.Duration(l.state().Settings.ChecksGraceMinutes) * time.Minute
			merges := func() int { return len(ghCalls(t, l.gh, "pr merge")) }
			wakes := func() (n int) {
				for _, w := range l.state().Project.Wakes {
					if strings.HasPrefix(w.Key, "merge_open@") {
						if !strings.Contains(w.Why, "task retry T1 --why") || !strings.Contains(w.Why, "merge queue") {
							t.Fatalf("wake = %q", w.Why)
						}
						n++
					}
				}
				return n
			}
			l.pass() // the merge is accepted; GitHub still reads open
			l.pass()
			// A wake left from an earlier commit does not allow a retry of this one.
			l.edit(func(s *flow.State) {
				a := &s.Tasks[0].Attempts[0]
				a.Acts = append(a.Acts, flow.Act{Key: flow.AskWake + "@merge_open@0ld", Result: "done", At: now})
			})
			l.report("tok-coord", "task", `{"action":"retry","task":"T1","why":"early"}`, "nothing_to_retry")
			now = now.Add(wait)
			l.pass()
			if row := l.state().Tasks[0].LastRow; row != c.row || merges() != 1 || wakes() != 1 {
				t.Fatalf("still open: row=%s merges=%d wakes=%d, want %s 1 1", row, merges(), wakes(), c.row)
			}
			l.report("tok-coord", "task", `{"action":"retry","task":"T1","why":"still open"}`, "")
			l.report("tok-coord", "task", `{"action":"retry","task":"T1","why":"again"}`, "nothing_to_retry")
			l.pass()
			if merges() != 2 {
				t.Fatalf("merge calls after retry = %d, want 2", merges())
			}
		})
	}
}
