package flow

import (
	"slices"
	"testing"
	"time"
)

// A merge GitHub accepted that leaves the PR open wakes the coordinator once,
// after checks_grace_minutes and not before.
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
	a.Acts = append(a.Acts, Act{Key: AskRetry, Result: "done", At: in.Now})
	// Neither the merge from before the retry nor a failed one since is left open.
	quiet := func(step string) {
		t.Helper()
		if d := mergeLeftOpen(in, "wait"); len(d.Asked) != 0 {
			t.Fatalf("%s: asked %v, want nothing", step, d.Asked)
		}
	}
	quiet("retried, not asked again yet")
	n := len(a.Acts)
	a.Acts = append(a.Acts, Act{Key: "merge@c1", Result: "failed", At: in.Now})
	in.Now = in.Now.Add(grace)
	quiet("the second ask failed")
	a.Acts = append(a.Acts[:n], Act{Key: "merge@c1", Result: "done", At: in.Now})
	in.Now = in.Now.Add(grace)
	check("still open after a retry", wake)
}
