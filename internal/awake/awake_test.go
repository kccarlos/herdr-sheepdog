package awake

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// fake is a computer that counts its holds and never sleeps for real.
type fake struct {
	problem string
	starts  int
	held    chan struct{} // gets one value for each start
	ended   chan struct{} // closed when the hold ends
}

func (f *fake) check(context.Context) string { return f.problem }

func (f *fake) start() (func(), <-chan struct{}, error) {
	f.starts++
	ended := make(chan struct{})
	f.ended = ended
	f.held <- struct{}{}
	return func() {
		select {
		case <-ended:
		default:
			close(ended)
		}
	}, ended, nil
}

func keeper(on, working *bool, problem string) (*Keeper, *fake) {
	f := &fake{problem: problem, held: make(chan struct{}, 9)}
	k := New(func() bool { return *on }, func(context.Context) bool { return *working }, logging.NopLogger{})
	k.run = f
	return k, f
}

func TestAwakeOnlyWhileOnAndAgentsWork(t *testing.T) {
	on, working := false, true
	k, f := keeper(&on, &working, "")
	now := time.Now()
	look := func(after time.Duration, want bool, why string) {
		t.Helper()
		now = now.Add(after)
		k.step(t.Context(), now)
		if got, _ := k.Status(); got != want {
			t.Fatalf("awake = %v, want %v: %s", got, want, why)
		}
	}
	look(0, false, "the setting is off")
	on = true
	look(every, true, "on, and an agent works")
	working = false
	look(linger-time.Second, true, "a short pause")
	working = true
	look(every, true, "it works again")
	working = false
	look(linger-time.Second, true, "the pause counts from the last work")
	if f.starts != 1 {
		t.Fatalf("%d starts, want the one hold to go on", f.starts)
	}
	look(time.Second, false, "no agent has worked for the whole time")
	select {
	case <-f.ended:
	default:
		t.Fatal("the process still runs")
	}
	working = true
	look(every, true, "an agent works again")
	close(f.ended)
	look(every, true, "the process was ended from outside: a new one")
	if f.starts != 3 {
		t.Fatalf("%d starts, want 3", f.starts)
	}
	on = false
	look(every, false, "turned off while an agent works")
}

func TestAwakeEndsWithTheDaemon(t *testing.T) {
	yes := true
	k, f := keeper(&yes, &yes, "")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { k.Run(ctx); close(done) }()
	<-f.held
	cancel()
	<-done
	select {
	case <-f.ended:
	default:
		t.Fatal("the process outlived the daemon")
	}

	// A crash runs no code of ours: caffeinate itself watches the daemon.
	if args := holdArgs("darwin", 4711); !slices.Equal(args, []string{"/usr/bin/caffeinate", "-i", "-w", "4711"}) {
		t.Errorf("on a Mac: %q", args)
	}
}

func TestAwakeNeverStartsWhereItCannot(t *testing.T) {
	yes := true
	k, f := keeper(&yes, &yes, "no helper")
	now := time.Now()
	k.step(t.Context(), now)
	if held, problem := k.Status(); held || problem != "no helper" || f.starts != 0 {
		t.Fatalf("held %v, problem %q, %d starts", held, problem, f.starts)
	}
	f.problem = "" // the helper was installed
	k.step(t.Context(), now.Add(recheck))
	if held, problem := k.Status(); !held || problem != "" {
		t.Fatalf("after the fix: held %v, problem %q", held, problem)
	}
}
