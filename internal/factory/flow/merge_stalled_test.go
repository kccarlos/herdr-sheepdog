package flow

import (
	"slices"
	"testing"
	"time"
)

// A merge GitHub accepted that leaves the PR open wakes the coordinator once,
// and once more if it happens again after a retry.
func TestN41MergedButStillOpenWakesCoordinator(t *testing.T) {
	grace := time.Duration(DefaultSettings().ChecksGraceMinutes) * time.Minute
	in := landing()
	in.Task.ID = "T1"
	a := a0(&in)
	a.Acts = []Act{{Key: "record_accept@c1", Result: "done", At: now}, {Key: "merge@c1", Result: "done", At: now}}
	check := func(step string, want []string) {
		t.Helper()
		if r, d := FirstMatch(TaskRows, in); r.ID != "N41" || !slices.Equal(d.Asked, want) {
			t.Fatalf("%s: %s %v, want N41 %v", step, r.ID, d.Asked, want)
		}
	}
	wake := []string{"wake_coordinator@merge_open@c1"}
	in.Now = now.Add(grace - time.Second)
	check("just asked", nil)
	in.Now = now.Add(grace)
	check("still open", wake)
	a.Acts = append(a.Acts, Act{Key: wake[0], Result: "done", At: in.Now})
	check("already woken", nil)
	a.Acts = append(a.Acts, Act{Key: AskRetry, Result: "done", At: in.Now}, Act{Key: "merge@c1", Result: "done", At: in.Now})
	in.Now = in.Now.Add(grace)
	check("still open after a retry", wake)
}
