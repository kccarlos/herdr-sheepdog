// Package awake keeps the computer from falling asleep while agents work:
// the setting keep_awake, off by default. It holds one child process that
// asks the system not to sleep from being idle (caffeinate on a Mac,
// systemd-inhibit on Linux). The child ends with the daemon, also after a
// crash, so normal sleep always comes back. No system setting is changed.
package awake

import (
	"context"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

const (
	// every is how often the keeper looks at the setting and the agents.
	every = 10 * time.Second
	// linger is how long the computer stays awake after the last agent
	// stopped working, so a short pause does not end the hold.
	linger = 2 * time.Minute
	// recheck is how often a computer that could not do it is tried again.
	recheck = 5 * time.Minute
)

// runner is the system's side; tests have their own.
type runner interface {
	// check says why this computer cannot be kept awake, "" when it can.
	check(ctx context.Context) string
	// start keeps the computer awake until stop. ended is closed once the
	// process is gone, whoever ended it.
	start() (stop func(), ended <-chan struct{}, err error)
}

// Keeper holds the computer awake while the setting is on and an agent works.
type Keeper struct {
	on      func() bool
	working func(context.Context) bool
	log     logging.Logger
	run     runner

	// Only Run's goroutine uses these.
	stop    func() // nil while nothing is held
	ended   <-chan struct{}
	last    time.Time // when an agent was last seen working
	checked time.Time

	mu      sync.Mutex
	holding bool
	problem string
}

// New makes a Keeper. on reads the setting; working says whether an agent on
// this computer works now, and is asked only while the setting is on.
func New(on func() bool, working func(context.Context) bool, log logging.Logger) *Keeper {
	return &Keeper{on: on, working: working, log: log, run: system{}}
}

// Status says whether the computer is held awake now, and why this computer
// cannot do it ("" when it can).
func (k *Keeper) Status() (holding bool, problem string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.holding, k.problem
}

// Run looks again every few seconds until ctx ends, then lets go.
func (k *Keeper) Run(ctx context.Context) {
	defer k.release()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		k.step(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (k *Keeper) step(ctx context.Context, now time.Time) {
	if k.stop != nil {
		select {
		case <-k.ended: // not by us: look at the computer again
			k.release()
			k.checked = time.Time{}
		default:
		}
	}
	_, problem := k.Status()
	if k.checked.IsZero() || problem != "" && now.Sub(k.checked) >= recheck {
		problem = k.run.check(ctx)
		k.checked = now
		k.set(k.stop != nil, problem)
	}
	switch {
	case !k.on() || problem != "":
		k.last = time.Time{}
	case k.working(ctx):
		k.last = now
	}
	if k.last.IsZero() || now.Sub(k.last) >= linger {
		k.release()
		return
	}
	if k.stop != nil || ctx.Err() != nil {
		return
	}
	stop, ended, err := k.run.start()
	if err != nil {
		k.set(false, err.Error())
		k.checked = now
		k.log.Log("daemon", "daemon.awake_error", "", map[string]any{"error": err.Error()})
		return
	}
	k.stop, k.ended = stop, ended
	k.set(true, "")
	k.log.Log("daemon", "daemon.awake", "", map[string]any{"holding": true})
}

func (k *Keeper) release() {
	if k.stop == nil {
		return
	}
	k.stop()
	k.stop = nil
	_, problem := k.Status()
	k.set(false, problem)
	k.log.Log("daemon", "daemon.awake", "", map[string]any{"holding": false})
}

func (k *Keeper) set(holding bool, problem string) {
	k.mu.Lock()
	k.holding, k.problem = holding, problem
	k.mu.Unlock()
}
